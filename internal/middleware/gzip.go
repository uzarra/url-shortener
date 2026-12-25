package middleware

import (
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
)

const (
	contentEncoding = "Content-Encoding"
	contentLength   = "Content-Length"
)

var compressibleTypes = map[string]bool{
	"application/json": true,
	"text/html":        true,
}

var gzipWriterPool = sync.Pool{
	New: func() any {
		return gzip.NewWriter(io.Discard)
	},
}

// Gzip decompresses gzip request bodies and, if the client accepts gzip,
// compresses JSON and HTML responses. A malformed gzip body results in
// 400 Bad Request.
func Gzip(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hasGzip(r.Header.Get(contentEncoding)) {
			zr, err := gzip.NewReader(r.Body)
			if err != nil {
				http.Error(w, "incorrect gzip body", http.StatusBadRequest)
				return
			}
			defer zr.Close()
			r.Body = zr
			r.Header.Del(contentEncoding)
			r.Header.Del(contentLength)
			r.ContentLength = -1
		}

		if !hasGzip(r.Header.Get("Accept-Encoding")) {
			next.ServeHTTP(w, r)
			return
		}
		cw := &compressWriter{ResponseWriter: w}
		defer cw.Close()
		next.ServeHTTP(cw, r)
	})
}

func hasGzip(header string) bool {
	for _, enc := range strings.Split(header, ",") {
		if strings.TrimSpace(strings.SplitN(enc, ";", 2)[0]) == "gzip" {
			return true
		}
	}
	return false
}

type compressWriter struct {
	http.ResponseWriter
	zw          *gzip.Writer
	wroteHeader bool
}

func (c *compressWriter) WriteHeader(statusCode int) {
	if c.wroteHeader {
		return
	}
	c.wroteHeader = true
	mediaType, _, _ := mime.ParseMediaType(c.Header().Get("Content-Type"))
	if compressibleTypes[mediaType] && c.Header().Get(contentEncoding) == "" {
		c.Header().Set(contentEncoding, "gzip")
		c.Header().Del(contentLength)
		c.zw = gzipWriterPool.Get().(*gzip.Writer)
		c.zw.Reset(c.ResponseWriter)
	}
	c.ResponseWriter.WriteHeader(statusCode)
}

func (c *compressWriter) Write(p []byte) (int, error) {
	if !c.wroteHeader {
		c.WriteHeader(http.StatusOK)
	}
	if c.zw != nil {
		return c.zw.Write(p)
	}
	return c.ResponseWriter.Write(p)
}

func (c *compressWriter) Close() error {
	if c.zw == nil {
		return nil
	}
	err := c.zw.Close()
	c.zw.Reset(io.Discard)
	gzipWriterPool.Put(c.zw)
	c.zw = nil
	return err
}
