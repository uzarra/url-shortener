// Command shortener runs the URL shortening HTTP server.
package main

import (
	"context"
	"database/sql"
	"errors"
	stdlog "log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"

	"github.com/uzarra/url-shortener/internal/audit"
	"github.com/uzarra/url-shortener/internal/auth"
	"github.com/uzarra/url-shortener/internal/config"
	"github.com/uzarra/url-shortener/internal/handler"
	"github.com/uzarra/url-shortener/internal/logger"
	"github.com/uzarra/url-shortener/internal/repository"
	"github.com/uzarra/url-shortener/internal/service"
)

const (
	shutdownTimeout   = 10 * time.Second
	auditCloseTimeout = 5 * time.Second
	auditBufferSize   = 1024
)

type storage interface {
	service.Repository
	service.URLDeleter
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		stdlog.Fatalf("load config: %v", err)
	}
	log, err := logger.New("info")
	if err != nil {
		stdlog.Fatalf("init logger: %v", err)
	}
	repo, db, err := newRepository(cfg, log)
	if err != nil {
		log.Fatal().Err(err).Msg("init repository")
	}
	var pinger handler.Pinger
	if db != nil {
		defer db.Close()
		pinger = db
	}
	svc := service.NewShortener(repo, cfg.BaseURL)
	deleter := service.NewDeleter(repo, log, cfg.DeleteBatchSize, cfg.DeleteFlushInterval, cfg.DeleteMaxWorkers)
	auditor, closeAuditor, err := newAuditor(cfg, log)
	if err != nil {
		log.Fatal().Err(err).Msg("init audit")
	}
	h := handler.New(svc, deleter, pinger, auditor, log)
	authManager := auth.NewManager([]byte(cfg.SecretKey), auth.TokenTTL)
	router := handler.NewRouter(h, log, authManager)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	stopPprof := startPprof(cfg.PprofAddr, log)
	srv := &http.Server{
		Addr:    cfg.ServerAddr,
		Handler: router,
	}
	serverErr := make(chan error, 1)
	go func() {
		log.Info().Str("addr", cfg.ServerAddr).Msg("starting server")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
		close(serverErr)
	}()

	select {
	case <-ctx.Done():
		log.Info().Msg("shutdown signal received")
	case err := <-serverErr:
		if err != nil {
			log.Error().Err(err).Msg("server failed")
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("server shutdown")
	}
	stopPprof()
	deleter.Close()
	closeAuditor()
	log.Info().Msg("server stopped")
}

func newAuditor(cfg *config.Config, log zerolog.Logger) (handler.Auditor, func(), error) {
	if cfg.AuditFile == "" && cfg.AuditURL == "" {
		log.Info().Msg("audit disabled")
		return nil, func() {}, nil
	}
	var httpObserver *audit.HTTPObserver
	if cfg.AuditURL != "" {
		o, err := audit.NewHTTPObserver(cfg.AuditURL)
		if err != nil {
			return nil, nil, err
		}
		httpObserver = o
	}
	var fileObserver *audit.FileObserver
	if cfg.AuditFile != "" {
		o, err := audit.NewFileObserver(cfg.AuditFile)
		if err != nil {
			return nil, nil, err
		}
		fileObserver = o
	}
	publisher := audit.NewPublisher(log, auditBufferSize)
	if fileObserver != nil {
		publisher.Register(fileObserver)
		log.Info().Str("path", cfg.AuditFile).Msg("audit to file enabled")
	}
	if httpObserver != nil {
		publisher.Register(httpObserver)
		log.Info().Str("url", redactURL(cfg.AuditURL)).Msg("remote audit enabled")
	}
	closeFn := func() {
		ctx, cancel := context.WithTimeout(context.Background(), auditCloseTimeout)
		defer cancel()
		if err := publisher.Close(ctx); err != nil {
			log.Error().Err(err).Msg("close audit publisher")
		}
		if fileObserver != nil {
			if err := fileObserver.Close(); err != nil {
				log.Error().Err(err).Msg("close audit file")
			}
		}
	}
	return publisher, closeFn, nil
}

func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host}).String()
}

func newRepository(cfg *config.Config, log zerolog.Logger) (storage, *sql.DB, error) {
	if cfg.DatabaseDSN != "" {
		db, err := repository.OpenPostgres(cfg.DatabaseDSN)
		if err != nil {
			return nil, nil, err
		}
		repo, err := repository.NewPostgresStorage(db)
		if err != nil {
			db.Close()
			return nil, nil, err
		}
		log.Info().Msg("using postgres storage")
		return repo, db, nil
	}
	if cfg.FileStoragePath != "" {
		repo, err := repository.NewFileStorage(cfg.FileStoragePath)
		log.Info().Msg("using file storage")
		return repo, nil, err
	}
	log.Info().Msg("using in memory storage")
	return repository.NewStorage(), nil, nil
}
