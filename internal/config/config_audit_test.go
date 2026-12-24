package config

import "testing"

func TestLoad_AuditSettings(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		args     []string
		wantFile string
		wantURL  string
	}{
		{
			name: "audit disabled by default",
		},
		{
			name:     "from flags",
			args:     []string{"-audit-file", "audit.log", "-audit-url", "http://audit.local/events"},
			wantFile: "audit.log",
			wantURL:  "http://audit.local/events",
		},
		{
			name:     "from double-dash flags",
			args:     []string{"--audit-file", "audit.log", "--audit-url", "https://audit.local/events"},
			wantFile: "audit.log",
			wantURL:  "https://audit.local/events",
		},
		{
			name: "from env",
			env: map[string]string{
				"AUDIT_FILE": "env_audit.log",
				"AUDIT_URL":  "http://env-audit.local/",
			},
			wantFile: "env_audit.log",
			wantURL:  "http://env-audit.local/",
		},
		{
			name: "env wins over flags",
			env: map[string]string{
				"AUDIT_FILE": "env_audit.log",
				"AUDIT_URL":  "http://env-audit.local/",
			},
			args:     []string{"-audit-file", "flag_audit.log", "-audit-url", "http://flag-audit.local/"},
			wantFile: "env_audit.log",
			wantURL:  "http://env-audit.local/",
		},
		{
			name:     "only file",
			args:     []string{"-audit-file", "audit.log"},
			wantFile: "audit.log",
		},
		{
			name:    "only url",
			env:     map[string]string{"AUDIT_URL": "http://localhost:9000/audit"},
			wantURL: "http://localhost:9000/audit",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t, envKeys...)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			resetCLI(t, tt.args...)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() returned error: %v", err)
			}
			if cfg.AuditFile != tt.wantFile {
				t.Errorf("AuditFile = %q, want %q", cfg.AuditFile, tt.wantFile)
			}
			if cfg.AuditURL != tt.wantURL {
				t.Errorf("AuditURL = %q, want %q", cfg.AuditURL, tt.wantURL)
			}
		})
	}
}

func TestLoad_InvalidAuditURL(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "not a url", url: "not a url"},
		{name: "relative path", url: "/audit"},
		{name: "unsupported scheme", url: "ftp://audit.local/"},
		{name: "missing host", url: "http:///audit"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearEnv(t, envKeys...)
			resetCLI(t, "-audit-url", tt.url)
			cfg, err := Load()
			if err == nil {
				t.Fatalf("Load() error = nil, want error for audit url %q (cfg = %+v)", tt.url, cfg)
			}
		})
	}
}
