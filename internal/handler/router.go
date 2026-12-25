package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/rs/zerolog"

	"github.com/uzarra/url-shortener/internal/auth"
	"github.com/uzarra/url-shortener/internal/middleware"
)

// NewRouter returns the HTTP handler of the service with logging, gzip and
// authentication middleware. It serves the following endpoints:
//
//   - POST / — [Handler.Shorten]
//   - GET /{id} — [Handler.Expand]
//   - POST /api/shorten — [Handler.ShortenInBody]
//   - POST /api/shorten/batch — [Handler.ShortenBatch]
//   - GET /api/user/urls — [Handler.GetUserURLs]
//   - DELETE /api/user/urls — [Handler.DeleteUserURLs]
//   - GET /ping — [Handler.Ping]
func NewRouter(h *Handler, log zerolog.Logger, m *auth.Manager) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Logger(log))
	r.Use(middleware.Gzip)
	r.Use(middleware.Auth(m))
	r.Post("/", h.Shorten)
	r.Get("/{id}", h.Expand)
	r.Post("/api/shorten", h.ShortenInBody)
	r.Post("/api/shorten/batch", h.ShortenBatch)
	r.Get("/api/user/urls", h.GetUserURLs)
	r.Delete("/api/user/urls", h.DeleteUserURLs)
	r.Get("/ping", h.Ping)
	return r
}
