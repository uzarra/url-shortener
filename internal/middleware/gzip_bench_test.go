package middleware

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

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

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		b.Fatalf("response is not compressed: Content-Encoding = %q", got)
	}

	b.ReportAllocs()
	for b.Loop() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
	}
}

func BenchmarkGzip_DecompressRequest(b *testing.B) {
	item := []byte(`{"correlation_id":"1","original_url":"https://example.com/page"},`)
	compressed := gzipBytes(b, bytes.Repeat(item, 50))
	h := Gzip(echoHandler("application/json"))

	b.ReportAllocs()
	for b.Loop() {
		req := httptest.NewRequest(http.MethodPost, "/api/shorten/batch", bytes.NewReader(compressed))
		req.Header.Set("Content-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			b.Fatalf("unexpected status: %d", rec.Code)
		}
	}
}
