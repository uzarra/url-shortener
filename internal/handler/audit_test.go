package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/uzarra/url-shortener/internal/audit"
	"github.com/uzarra/url-shortener/internal/auth"
	"github.com/uzarra/url-shortener/internal/service"
)

type recordingAuditor struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *recordingAuditor) Publish(e audit.Event) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, e)
}

func (a *recordingAuditor) snapshot() []audit.Event {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]audit.Event(nil), a.events...)
}

type deletedTestShortener struct {
	testShortener
}

func (t *deletedTestShortener) Expand(_ context.Context, _ string) (string, error) {
	return "", service.ErrDeleted
}

func withURLParam(r *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func TestHandler_Audit(t *testing.T) {
	tests := []struct {
		name       string
		svc        Shortener
		request    func() *http.Request
		call       func(h *Handler) http.HandlerFunc
		wantStatus int
		wantEvent  *audit.Event
	}{
		{
			name: "POST / created",
			svc:  newTestShortener(),
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodPost, "/", strings.NewReader("https://practicum.yandex.kz/long"))
			},
			call:       func(h *Handler) http.HandlerFunc { return h.Shorten },
			wantStatus: http.StatusCreated,
			wantEvent:  &audit.Event{Action: audit.ActionShorten, UserID: handlerTestUser, URL: "https://practicum.yandex.kz/long"},
		},
		{
			name: "POST /api/shorten created",
			svc:  newTestShortener(),
			request: func() *http.Request {
				r := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(`{"url":" https://practicum.yandex.kz/json "}`))
				r.Header.Set("Content-Type", "application/json")
				return r
			},
			call:       func(h *Handler) http.HandlerFunc { return h.ShortenInBody },
			wantStatus: http.StatusCreated,
			wantEvent:  &audit.Event{Action: audit.ActionShorten, UserID: handlerTestUser, URL: "https://practicum.yandex.kz/json"},
		},
		{
			name: "GET /{id} redirect",
			svc:  newTestShortener(),
			request: func() *http.Request {
				return withURLParam(httptest.NewRequest(http.MethodGet, "/qwe123qw", nil), "id", "qwe123qw")
			},
			call:       func(h *Handler) http.HandlerFunc { return h.Expand },
			wantStatus: http.StatusTemporaryRedirect,
			wantEvent:  &audit.Event{Action: audit.ActionFollow, UserID: handlerTestUser, URL: "https://yandex.ru"},
		},
		{
			name: "POST / conflict is not audited",
			svc:  &conflictTestShortener{},
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodPost, "/", strings.NewReader("https://practicum.yandex.kz/long"))
			},
			call:       func(h *Handler) http.HandlerFunc { return h.Shorten },
			wantStatus: http.StatusConflict,
		},
		{
			name: "POST /api/shorten conflict is not audited",
			svc:  &conflictTestShortener{},
			request: func() *http.Request {
				r := httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(`{"url":"https://practicum.yandex.kz/json"}`))
				r.Header.Set("Content-Type", "application/json")
				return r
			},
			call:       func(h *Handler) http.HandlerFunc { return h.ShortenInBody },
			wantStatus: http.StatusConflict,
		},
		{
			name: "POST / empty body is not audited",
			svc:  newTestShortener(),
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))
			},
			call:       func(h *Handler) http.HandlerFunc { return h.Shorten },
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "POST / service error is not audited",
			svc:  newBadTestShortener(),
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodPost, "/", strings.NewReader("https://practicum.yandex.kz/long"))
			},
			call:       func(h *Handler) http.HandlerFunc { return h.Shorten },
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "POST /api/shorten wrong content type is not audited",
			svc:  newTestShortener(),
			request: func() *http.Request {
				return httptest.NewRequest(http.MethodPost, "/api/shorten", strings.NewReader(`{"url":"https://practicum.yandex.kz/json"}`))
			},
			call:       func(h *Handler) http.HandlerFunc { return h.ShortenInBody },
			wantStatus: http.StatusBadRequest,
		},
		{
			name: "GET /{id} not found is not audited",
			svc:  newBadTestShortener(),
			request: func() *http.Request {
				return withURLParam(httptest.NewRequest(http.MethodGet, "/missing", nil), "id", "missing")
			},
			call:       func(h *Handler) http.HandlerFunc { return h.Expand },
			wantStatus: http.StatusNotFound,
		},
		{
			name: "GET /{id} deleted is not audited",
			svc:  &deletedTestShortener{},
			request: func() *http.Request {
				return withURLParam(httptest.NewRequest(http.MethodGet, "/deleted", nil), "id", "deleted")
			},
			call:       func(h *Handler) http.HandlerFunc { return h.Expand },
			wantStatus: http.StatusGone,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			aud := &recordingAuditor{}
			h := New(tt.svc, nil, &testPinger{}, aud, zerolog.Nop())
			rec := httptest.NewRecorder()

			before := time.Now().Unix()
			tt.call(h)(rec, withUser(tt.request(), handlerTestUser))
			after := time.Now().Unix()

			require.Equal(t, tt.wantStatus, rec.Code)
			events := aud.snapshot()
			if tt.wantEvent == nil {
				assert.Empty(t, events)
				return
			}
			require.Len(t, events, 1)
			got := events[0]
			assert.GreaterOrEqual(t, got.TS, before)
			assert.LessOrEqual(t, got.TS, after)
			got.TS = 0
			assert.Equal(t, *tt.wantEvent, got)
		})
	}
}

func TestHandler_Audit_ThroughRouter(t *testing.T) {
	aud := &recordingAuditor{}
	authManager := auth.NewManager([]byte("test"), auth.TokenTTL)
	router := NewRouter(New(newTestShortener(), nil, &testPinger{}, aud, zerolog.Nop()), zerolog.Nop(), authManager)

	shortenReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("https://practicum.yandex.kz/long"))
	shortenRec := httptest.NewRecorder()
	router.ServeHTTP(shortenRec, shortenReq)
	require.Equal(t, http.StatusCreated, shortenRec.Code)

	followReq := httptest.NewRequest(http.MethodGet, "/qwe123qw", nil)
	for _, c := range shortenRec.Result().Cookies() {
		followReq.AddCookie(c)
	}
	followRec := httptest.NewRecorder()
	router.ServeHTTP(followRec, followReq)
	require.Equal(t, http.StatusTemporaryRedirect, followRec.Code)

	events := aud.snapshot()
	require.Len(t, events, 2)
	assert.Equal(t, audit.ActionShorten, events[0].Action)
	assert.Equal(t, "https://practicum.yandex.kz/long", events[0].URL)
	assert.NotEmpty(t, events[0].UserID, "user id issued by auth middleware must be audited")
	assert.Equal(t, audit.ActionFollow, events[1].Action)
	assert.Equal(t, "https://yandex.ru", events[1].URL)
	assert.Equal(t, events[0].UserID, events[1].UserID, "same cookie must produce the same user id")
}
