// Package handler implements the HTTP API of the URL shortener.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"github.com/uzarra/url-shortener/internal/api"
	"github.com/uzarra/url-shortener/internal/audit"
	"github.com/uzarra/url-shortener/internal/auth"
	"github.com/uzarra/url-shortener/internal/model"
	"github.com/uzarra/url-shortener/internal/service"
)

const maxBodyBytes = 1 << 20
const headerContentType = "Content-Type"

// Shortener is the URL shortening logic used by Handler.
type Shortener interface {
	// Shorten returns the short URL for url. If url has already been shortened,
	// it returns the existing short URL and service.ErrConflict.
	Shorten(ctx context.Context, url string, userID string) (string, error)
	// Expand returns the original URL for a short ID, or service.ErrDeleted if
	// the URL has been deleted.
	Expand(ctx context.Context, id string) (string, error)
	// ShortenBatch shortens several URLs. The bool result reports whether any of
	// them had already been shortened.
	ShortenBatch(ctx context.Context, batchItems []model.BatchItem, userID string) ([]model.BatchResult, bool, error)
	// GetUserURLs returns the URLs shortened by the user.
	GetUserURLs(ctx context.Context, userID string) ([]model.UserURL, error)
}

// Pinger checks the database connection. It is implemented by *sql.DB.
type Pinger interface {
	// PingContext returns an error if the database is unavailable.
	PingContext(ctx context.Context) error
}

// Deleter accepts requests to delete URLs of a user.
type Deleter interface {
	// Delete schedules deletion of the user's URLs with the given short IDs.
	Delete(ctx context.Context, userID string, ids []string) error
}

// Auditor receives events about user actions.
type Auditor interface {
	// Publish accepts an event. It is called while the request is being
	// handled, so it should not block.
	Publish(e audit.Event)
}

type nopAuditor struct{}

func (nopAuditor) Publish(audit.Event) {}

// Handler serves the endpoints of the HTTP API. Use NewRouter to bind its methods
// to routes.
type Handler struct {
	svc  Shortener
	del  Deleter
	pngr Pinger
	aud  Auditor
	log  zerolog.Logger
}

// New returns a Handler. A nil aud disables audit; with a nil pngr the Ping
// endpoint always fails.
func New(svc Shortener, del Deleter, pngr Pinger, aud Auditor, log zerolog.Logger) *Handler {
	if aud == nil {
		aud = nopAuditor{}
	}
	return &Handler{
		svc:  svc,
		del:  del,
		pngr: pngr,
		aud:  aud,
		log:  log,
	}
}

func (h *Handler) serverError(w http.ResponseWriter, r *http.Request, status int, msg string, err error) {
	h.log.Error().
		Err(err).
		Str("method", r.Method).
		Str("path", r.URL.Path).
		Int("status", status).
		Msg(msg)
	http.Error(w, msg, status)
}

// Shorten handles POST /. The request body is the original URL in plain text, the
// response body is the short URL.
//
// It responds with 201 if the URL is shortened, 409 and the existing short URL if
// it was shortened before, 400 if the body is empty or unreadable, and 500 on an
// internal error.
func (h *Handler) Shorten(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	defer r.Body.Close()
	if err != nil {
		http.Error(w, "incorrect request body", http.StatusBadRequest)
		return
	}
	original := strings.TrimSpace(string(body))
	if original == "" {
		http.Error(w, "empty request body", http.StatusBadRequest)
		return
	}
	userID := userIDFromRequest(r)
	shortURL, err := h.svc.Shorten(r.Context(), original, userID)
	status := http.StatusCreated
	switch {
	case errors.Is(err, service.ErrConflict):
		status = http.StatusConflict
	case err != nil:
		h.serverError(w, r, http.StatusInternalServerError, "failed to shorten url", err)
		return
	}
	w.Header().Set(headerContentType, "text/plain")
	w.WriteHeader(status)
	w.Write([]byte(shortURL))
	if status == http.StatusCreated {
		h.aud.Publish(audit.NewEvent(audit.ActionShorten, userID, original))
	}
}

// Expand handles GET /{id}. It responds with 307 and the original URL in the
// Location header, 410 if the URL has been deleted, and 404 if it cannot be found.
func (h *Handler) Expand(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "incorrect id", http.StatusBadRequest)
		return
	}
	originalURL, err := h.svc.Expand(r.Context(), id)
	switch {
	case errors.Is(err, service.ErrDeleted):
		http.Error(w, "url deleted", http.StatusGone)
		return
	case err != nil:
		http.Error(w, "no such id", http.StatusNotFound)
		return
	}
	w.Header().Set("Location", originalURL)
	w.WriteHeader(http.StatusTemporaryRedirect)
	h.aud.Publish(audit.NewEvent(audit.ActionFollow, userIDFromRequest(r), originalURL))
}

// ShortenInBody handles POST /api/shorten. It accepts api.ShortenRequest and
// responds with api.ShortenResponse, both in JSON.
//
// It responds with 201 if the URL is shortened, 409 and the existing short URL if
// it was shortened before, 400 if the request is incorrect, 413 if the body is
// larger than 1 MiB, and 500 on an internal error.
func (h *Handler) ShortenInBody(w http.ResponseWriter, r *http.Request) {
	contentType := r.Header.Get(headerContentType)
	if mediaType, _, err := mime.ParseMediaType(contentType); err != nil || mediaType != "application/json" {
		http.Error(w, "incorrect content-type", http.StatusBadRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var request api.ShortenRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			http.Error(w, "request entity too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "incorrect request body", http.StatusBadRequest)
		return
	}
	url := strings.TrimSpace(request.URL)
	if url == "" {
		http.Error(w, "empty url", http.StatusBadRequest)
		return
	}
	userID := userIDFromRequest(r)
	shortURL, err := h.svc.Shorten(r.Context(), url, userID)
	status := http.StatusCreated
	switch {
	case errors.Is(err, service.ErrConflict):
		status = http.StatusConflict
	case err != nil:
		h.serverError(w, r, http.StatusInternalServerError, "failed to shorten url", err)
		return
	}
	response := api.ShortenResponse{
		Result: shortURL,
	}
	jsonData, err := json.Marshal(response)
	if err != nil {
		h.serverError(w, r, http.StatusInternalServerError, "failed to marshal response", err)
		return
	}
	w.Header().Set(headerContentType, "application/json")
	w.WriteHeader(status)
	w.Write(jsonData)
	if status == http.StatusCreated {
		h.aud.Publish(audit.NewEvent(audit.ActionShorten, userID, url))
	}
}

// Ping handles GET /ping. It responds with 200 if the database is available and
// 500 if it is unavailable or not configured.
func (h *Handler) Ping(w http.ResponseWriter, r *http.Request) {
	if h.pngr == nil {
		h.serverError(w, r, http.StatusInternalServerError, "database is not configured", nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Second)
	defer cancel()
	if err := h.pngr.PingContext(ctx); err != nil {
		h.serverError(w, r, http.StatusInternalServerError, "database ping failed", err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// ShortenBatch handles POST /api/shorten/batch. It accepts an array of
// api.ShortenBatchRequestItem and responds with an array of
// api.ShortenBatchResponseItem, both in JSON.
//
// It responds with 201 if all URLs are new, 409 and the same body if any of them
// was shortened before, 400 if the request is incorrect or empty, 413 if the body
// is larger than 1 MiB, and 500 on an internal error.
func (h *Handler) ShortenBatch(w http.ResponseWriter, r *http.Request) {
	contentType := r.Header.Get(headerContentType)
	if mediaType, _, err := mime.ParseMediaType(contentType); err != nil || mediaType != "application/json" {
		http.Error(w, "incorrect content-type", http.StatusBadRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var request []api.ShortenBatchRequestItem
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			http.Error(w, "request entity too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "incorrect request body", http.StatusBadRequest)
		return
	}
	if len(request) == 0 {
		http.Error(w, "empty batch", http.StatusBadRequest)
		return
	}

	batchItems := make([]model.BatchItem, len(request))
	for i, requestItem := range request {
		url := strings.TrimSpace(requestItem.OriginalURL)
		if url == "" {
			http.Error(w, "empty url", http.StatusBadRequest)
			return
		}
		batchItems[i] = model.BatchItem{
			CorrelationID: requestItem.CorrelationID,
			OriginalURL:   url,
		}
	}
	batchResults, conflict, err := h.svc.ShortenBatch(r.Context(), batchItems, userIDFromRequest(r))
	if err != nil {
		h.serverError(w, r, http.StatusInternalServerError, "failed to shorten batch", err)
		return
	}
	results := make([]api.ShortenBatchResponseItem, len(batchResults))
	for i, batchItem := range batchResults {
		results[i] = api.ShortenBatchResponseItem{
			CorrelationID: batchItem.CorrelationID,
			ShortURL:      batchItem.ShortURL,
		}
	}
	jsonData, err := json.Marshal(results)
	if err != nil {
		h.serverError(w, r, http.StatusInternalServerError, "failed to marshal response", err)
		return
	}
	status := http.StatusCreated
	if conflict {
		status = http.StatusConflict
	}
	w.Header().Set(headerContentType, "application/json")
	w.WriteHeader(status)
	w.Write(jsonData)
}

func userIDFromRequest(r *http.Request) string {
	userID, _ := auth.UserIDFromContext(r.Context())
	return userID
}

func (h *Handler) requireUserID(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, err := auth.UserIDFromContext(r.Context())
	switch {
	case errors.Is(err, auth.ErrUserIDInvalidType):
		h.serverError(w, r, http.StatusInternalServerError, "internal error", err)
		return "", false
	case err != nil:
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return "", false
	}
	return userID, true
}

// GetUserURLs handles GET /api/user/urls. It responds with 200 and a JSON array of
// api.UserURLResponseItem, 204 if the user has no URLs, 401 if the user is unknown,
// and 500 on an internal error.
func (h *Handler) GetUserURLs(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}
	userURLs, err := h.svc.GetUserURLs(r.Context(), userID)
	if err != nil {
		h.serverError(w, r, http.StatusInternalServerError, "failed to get user urls", err)
		return
	}
	if len(userURLs) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set(headerContentType, "application/json")
	w.WriteHeader(http.StatusOK)
	if err := writeUserURLs(w, userURLs); err != nil {
		h.log.Error().Err(err).Msg("failed to write user urls")
	}
}

// writeUserURLs streams userURLs to w as a JSON array. All elements are encoded
// through a pointer to one item to avoid allocations per element.
func writeUserURLs(w io.Writer, userURLs []model.UserURL) error {
	if _, err := w.Write([]byte{'['}); err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	comma := []byte{','}
	var item api.UserURLResponseItem
	for i, u := range userURLs {
		if i > 0 {
			if _, err := w.Write(comma); err != nil {
				return err
			}
		}
		item.ShortURL = u.ShortURL
		item.OriginalURL = u.OriginalURL
		if err := enc.Encode(&item); err != nil {
			return err
		}
	}
	_, err := w.Write([]byte{']'})
	return err
}

// DeleteUserURLs handles DELETE /api/user/urls. It accepts a JSON array of short
// IDs and deletes the corresponding URLs of the user asynchronously.
//
// It responds with 202 if the request is accepted, 400 if it is incorrect or empty,
// 401 if the user is unknown, 413 if the body is larger than 1 MiB, and 503 if the
// request cannot be accepted.
func (h *Handler) DeleteUserURLs(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireUserID(w, r)
	if !ok {
		return
	}
	contentType := r.Header.Get(headerContentType)
	if mediaType, _, err := mime.ParseMediaType(contentType); err != nil || mediaType != "application/json" {
		http.Error(w, "incorrect content-type", http.StatusBadRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var ids []string
	if err := json.NewDecoder(r.Body).Decode(&ids); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			http.Error(w, "request entity too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "incorrect request body", http.StatusBadRequest)
		return
	}
	if len(ids) == 0 {
		http.Error(w, "empty batch", http.StatusBadRequest)
		return
	}
	err := h.del.Delete(r.Context(), userID, ids)
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		h.log.Debug().Err(err).Str("path", r.URL.Path).Msg("delete request abandoned by client")
		return
	case err != nil:
		h.serverError(w, r, http.StatusServiceUnavailable, "service unavailable", err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
