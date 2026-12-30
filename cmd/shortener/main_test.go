package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/uzarra/url-shortener/internal/audit"
	"github.com/uzarra/url-shortener/internal/config"
)

func TestNewAuditor_Disabled(t *testing.T) {
	auditor, closeFn, err := newAuditor(&config.Config{}, zerolog.Nop())
	require.NoError(t, err)
	assert.Nil(t, auditor)
	require.NotNil(t, closeFn)
	assert.NotPanics(t, closeFn)
}

func TestNewAuditor_File(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	auditor, closeFn, err := newAuditor(&config.Config{AuditFile: path}, zerolog.Nop())
	require.NoError(t, err)
	require.NotNil(t, auditor)

	e := audit.Event{TS: 1, Action: audit.ActionShorten, UserID: "u1", URL: "https://a.kz"}
	auditor.Publish(e)
	closeFn()

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	require.Len(t, lines, 1)
	var got audit.Event
	require.NoError(t, json.Unmarshal([]byte(lines[0]), &got))
	assert.Equal(t, e, got)
}

func TestNewAuditor_InvalidFilePath(t *testing.T) {
	_, _, err := newAuditor(&config.Config{AuditFile: filepath.Join(t.TempDir(), "missing", "audit.log")}, zerolog.Nop())
	assert.Error(t, err)
}

func TestNewAuditor_InvalidURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.log")
	_, _, err := newAuditor(&config.Config{AuditFile: path, AuditURL: "ftp://audit.local/"}, zerolog.Nop())
	require.Error(t, err)
	assert.NoFileExists(t, path)
}

func TestNewAuditor_FileAndURL(t *testing.T) {
	received := make(chan []byte, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- body
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "audit.log")
	auditor, closeFn, err := newAuditor(&config.Config{AuditFile: path, AuditURL: srv.URL}, zerolog.Nop())
	require.NoError(t, err)

	e := audit.Event{TS: 1, Action: audit.ActionFollow, URL: "https://a.kz"}
	auditor.Publish(e)
	closeFn()

	var remote audit.Event
	require.NoError(t, json.Unmarshal(<-received, &remote))
	assert.Equal(t, e, remote)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"action":"follow"`)
}

func TestRedactURL(t *testing.T) {
	u := url.URL{
		Scheme:   "https",
		User:     url.UserPassword("placeholder-user", "placeholder-pass"),
		Host:     "audit.local:8443",
		Path:     "/placeholder-path",
		RawQuery: "key=placeholder-query",
		Fragment: "placeholder-fragment",
	}
	assert.Equal(t, "https://audit.local:8443", redactURL(u.String()))
	assert.Equal(t, "http://audit.local", redactURL("http://audit.local"))
	assert.Empty(t, redactURL("http://audit.local:bad/"))
}
