// Package config loads the application configuration from command-line flags
// and environment variables.
package config

import (
	"flag"
	"fmt"
	"net/url"
	"time"

	"github.com/caarlos0/env/v11"
)

const (
	defaultDeleteBatchSize     = 100
	defaultDeleteFlushInterval = time.Second
	defaultDeleteMaxWorkers    = 10
)

// Config holds the application settings.
type Config struct {
	// ServerAddr is the address the HTTP server listens on.
	ServerAddr string `env:"SERVER_ADDRESS"`
	// BaseURL is the prefix of generated short URLs.
	BaseURL string `env:"BASE_URL"`
	// FileStoragePath is the path to the storage file. It is used if
	// DatabaseDSN is empty; if both are empty, URLs are kept in memory.
	FileStoragePath string `env:"FILE_STORAGE_PATH"`
	// DatabaseDSN is the PostgreSQL connection string.
	DatabaseDSN string `env:"DATABASE_DSN"`
	// SecretKey signs user tokens.
	SecretKey string `env:"SECRET_KEY"`
	// DeleteBatchSize is the maximum number of URLs deleted at once.
	DeleteBatchSize int `env:"DELETE_BATCH_SIZE"`
	// DeleteFlushInterval is how often an incomplete delete batch is flushed.
	DeleteFlushInterval time.Duration `env:"DELETE_FLUSH_INTERVAL"`
	// DeleteMaxWorkers limits the number of delete requests queued concurrently.
	DeleteMaxWorkers int `env:"DELETE_MAX_WORKERS"`
	// AuditFile is the path to the audit log; empty disables audit to a file.
	AuditFile string `env:"AUDIT_FILE"`
	// AuditURL is the address of the remote audit receiver; empty disables
	// remote audit.
	AuditURL string `env:"AUDIT_URL"`
	// PprofAddr is the address of the pprof server; empty disables it.
	PprofAddr string `env:"PPROF_ADDR"`
}

// Load parses flags and environment variables and validates the result.
// Environment variables take precedence over flags.
func Load() (*Config, error) {
	var cfg Config
	flag.StringVar(&cfg.ServerAddr, "a", ":8080", "address and port to run server")
	flag.StringVar(&cfg.BaseURL, "b", "http://localhost:8080/", "baseURL of shortened url")
	flag.StringVar(&cfg.FileStoragePath, "f", "", "path to file storage")
	flag.StringVar(&cfg.DatabaseDSN, "d", "", "database connection string")
	flag.StringVar(&cfg.SecretKey, "k", "dev-secret", "secret key for auth tokens")
	flag.IntVar(&cfg.DeleteBatchSize, "delete-batch-size", defaultDeleteBatchSize, "max urls in one delete batch")
	flag.DurationVar(&cfg.DeleteFlushInterval, "delete-flush-interval", defaultDeleteFlushInterval, "how often to flush a partial delete batch")
	flag.IntVar(&cfg.DeleteMaxWorkers, "delete-max-workers", defaultDeleteMaxWorkers, "max concurrent delete writer goroutines")
	flag.StringVar(&cfg.AuditFile, "audit-file", "", "path to audit log file; audit to file is disabled if empty")
	flag.StringVar(&cfg.AuditURL, "audit-url", "", "url of remote audit receiver; remote audit is disabled if empty")
	flag.StringVar(&cfg.PprofAddr, "pprof-addr", "", "address of pprof server; pprof is disabled if empty")
	flag.Parse()
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parse env: %w", err)
	}
	if cfg.SecretKey == "" {
		return nil, fmt.Errorf("secret key must not be empty")
	}
	if cfg.DeleteBatchSize <= 0 {
		return nil, fmt.Errorf("delete batch size must be positive, got %d", cfg.DeleteBatchSize)
	}
	if cfg.DeleteFlushInterval <= 0 {
		return nil, fmt.Errorf("delete flush interval must be positive, got %s", cfg.DeleteFlushInterval)
	}
	if cfg.DeleteMaxWorkers <= 0 {
		return nil, fmt.Errorf("delete max workers must be positive, got %d", cfg.DeleteMaxWorkers)
	}
	if err := validateAuditURL(cfg.AuditURL); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func validateAuditURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return fmt.Errorf("invalid audit url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("invalid audit url: scheme must be http or https, got %q", u.Scheme)
	}
	if u.Host == "" {
		return fmt.Errorf("invalid audit url: host must not be empty")
	}
	return nil
}
