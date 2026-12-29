package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPprofListenAddr(t *testing.T) {
	tests := []struct {
		addr string
		want string
	}{
		{addr: ":6060", want: "localhost:6060"},
		{addr: "localhost:6060", want: "localhost:6060"},
		{addr: "0.0.0.0:6060", want: "0.0.0.0:6060"},
		{addr: "[::]:6060", want: "[::]:6060"},
		{addr: "6060", want: "6060"},
	}
	for _, tt := range tests {
		t.Run(tt.addr, func(t *testing.T) {
			assert.Equal(t, tt.want, pprofListenAddr(tt.addr))
		})
	}
}

func TestPprofHandler(t *testing.T) {
	h := newPprofHandler()
	for _, path := range []string{"/debug/pprof/", "/debug/pprof/heap", "/debug/pprof/allocs", "/debug/pprof/cmdline", "/debug/pprof/symbol"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			assert.Equal(t, http.StatusOK, rec.Code)
		})
	}
}

func TestStartPprof_NotStarted(t *testing.T) {
	ln, err := net.Listen("tcp", "localhost:0")
	require.NoError(t, err)
	defer ln.Close()

	for name, addr := range map[string]string{"disabled": "", "invalid": "bad", "busy": ln.Addr().String()} {
		t.Run(name, func(t *testing.T) {
			stop := startPprof(addr, zerolog.Nop())
			require.NotNil(t, stop)
			assert.NotPanics(t, stop)
		})
	}
}

func TestServePprof_StopReleasesPort(t *testing.T) {
	ln, err := net.Listen("tcp", "localhost:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	stop := servePprof(ln, time.Second, zerolog.Nop())

	resp, err := http.Get("http://" + addr + "/debug/pprof/")
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	stop()
	_, err = net.DialTimeout("tcp", addr, time.Second)
	assert.Error(t, err)
}

func TestServePprof_StopInterruptsActiveProfile(t *testing.T) {
	ln, err := net.Listen("tcp", "localhost:0")
	require.NoError(t, err)
	stop := servePprof(ln, 50*time.Millisecond, zerolog.Nop())

	conn, err := net.Dial("tcp", ln.Addr().String())
	require.NoError(t, err)
	defer conn.Close()
	_, err = conn.Write([]byte("GET /debug/pprof/trace?seconds=30 HTTP/1.1\r\nHost: localhost\r\n\r\n"))
	require.NoError(t, err)
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	_, err = conn.Read(make([]byte, 1))
	require.NoError(t, err, "trace must be in progress")

	start := time.Now()
	stop()
	assert.Less(t, time.Since(start), 5*time.Second)
}
