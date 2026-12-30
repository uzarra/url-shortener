package middleware

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// discardResponseWriter is a reusable http.ResponseWriter that drops the body, so
// that benchmarks measure the middleware and not the response recorder.
type discardResponseWriter struct {
	header http.Header
	status int
	size   int
}

func newDiscardResponseWriter() *discardResponseWriter {
	return &discardResponseWriter{header: make(http.Header)}
}

func (w *discardResponseWriter) Header() http.Header {
	return w.header
}

func (w *discardResponseWriter) WriteHeader(status int) {
	w.status = status
}

func (w *discardResponseWriter) Write(p []byte) (int, error) {
	w.size += len(p)
	return len(p), nil
}

func (w *discardResponseWriter) reset() {
	clear(w.header)
	w.status = 0
	w.size = 0
}

func BenchmarkGzip_CompressResponse(b *testing.B) {
	item := []byte(`{"short_url":"http://localhost:8080/abc12345","original_url":"https://example.com/page"},`)
	payload := bytes.Repeat(item, 50)

	h := Gzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write(payload)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/user/urls", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	w := newDiscardResponseWriter()

	b.ReportAllocs()
	for b.Loop() {
		w.reset()
		h.ServeHTTP(w, req)
		if w.size == 0 || w.size >= len(payload) {
			b.Fatalf("response is not compressed: %d bytes", w.size)
		}
	}
}

func BenchmarkGzip_DecompressRequest(b *testing.B) {
	item := []byte(`{"correlation_id":"1","original_url":"https://example.com/page"},`)
	payload := bytes.Repeat(item, 50)
	compressed := gzipBytes(b, payload)

	var received int64
	h := Gzip(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusCreated)
	}))

	reader := bytes.NewReader(compressed)
	body := io.NopCloser(reader)
	encoding := []string{"gzip"}
	req := httptest.NewRequest(http.MethodPost, "/api/shorten/batch", nil)
	w := newDiscardResponseWriter()

	b.ReportAllocs()
	for b.Loop() {
		w.reset()
		reader.Reset(compressed)
		req.Body = body
		req.Header["Content-Encoding"] = encoding
		h.ServeHTTP(w, req)
		if w.status != http.StatusCreated || received != int64(len(payload)) {
			b.Fatalf("unexpected result: status %d, %d bytes", w.status, received)
		}
	}
}
