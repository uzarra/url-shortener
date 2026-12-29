package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/uzarra/url-shortener/internal/api"
	"github.com/uzarra/url-shortener/internal/model"
)

type failingWriter struct {
	remaining int
}

var errWriteFailed = errors.New("write failed")

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.remaining == 0 {
		return 0, errWriteFailed
	}
	w.remaining--
	return len(p), nil
}

func makeUserURLs(n int) []model.UserURL {
	userURLs := make([]model.UserURL, n)
	for i := range userURLs {
		userURLs[i] = model.UserURL{
			ShortURL:    fmt.Sprintf("http://localhost:8080/%08d", i),
			OriginalURL: fmt.Sprintf("https://example.com/batch/%d", i),
		}
	}
	return userURLs
}

func TestWriteUserURLs(t *testing.T) {
	for _, n := range []int{0, 1, 3} {
		t.Run(fmt.Sprintf("%d urls", n), func(t *testing.T) {
			userURLs := makeUserURLs(n)
			var buf bytes.Buffer
			require.NoError(t, writeUserURLs(&buf, userURLs))

			var got []api.UserURLResponseItem
			require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
			require.Len(t, got, n)
			for i, u := range userURLs {
				assert.Equal(t, api.UserURLResponseItem{ShortURL: u.ShortURL, OriginalURL: u.OriginalURL}, got[i])
			}
		})
	}
}

func TestWriteUserURLs_ReturnsWriteError(t *testing.T) {
	const writes = 5
	userURLs := makeUserURLs(2)
	for n := range writes {
		assert.ErrorIs(t, writeUserURLs(&failingWriter{remaining: n}, userURLs), errWriteFailed)
	}
	assert.NoError(t, writeUserURLs(&failingWriter{remaining: writes}, userURLs))
}

func BenchmarkWriteUserURLs(b *testing.B) {
	userURLs := makeUserURLs(6000)
	b.ReportAllocs()
	for b.Loop() {
		if err := writeUserURLs(io.Discard, userURLs); err != nil {
			b.Fatal(err)
		}
	}
}
