package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/pprof"
	"time"

	"github.com/rs/zerolog"
)

const (
	pprofShutdownTimeout   = 2 * time.Second
	pprofReadHeaderTimeout = 5 * time.Second
)

// startPprof starts the pprof server on addr and returns a function that stops it.
// If addr is empty, the server is not started. A failure to start is only logged.
func startPprof(addr string, log zerolog.Logger) func() {
	if addr == "" {
		return func() {}
	}
	ln, err := net.Listen("tcp", pprofListenAddr(addr))
	if err != nil {
		log.Error().Err(err).Msg("pprof server failed")
		return func() {}
	}
	return servePprof(ln, pprofShutdownTimeout, log)
}

// servePprof serves pprof on ln. The returned function waits up to timeout for
// active requests and then closes their connections.
func servePprof(ln net.Listener, timeout time.Duration, log zerolog.Logger) func() {
	srv := &http.Server{
		Handler:           newPprofHandler(),
		ReadHeaderTimeout: pprofReadHeaderTimeout,
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		log.Info().Str("addr", ln.Addr().String()).Msg("starting pprof server")
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error().Err(err).Msg("pprof server failed")
		}
	}()
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Warn().Err(err).Msg("pprof server shutdown, closing active connections")
			if err := srv.Close(); err != nil {
				log.Error().Err(err).Msg("close pprof server")
			}
		}
		<-done
	}
}

func newPprofHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return mux
}

// pprofListenAddr replaces an empty host in addr with localhost, so that profiles
// are not exposed on all interfaces unless a host is given explicitly.
func pprofListenAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host != "" {
		return addr
	}
	return net.JoinHostPort("localhost", port)
}
