package config_test

import (
	"strings"
	"testing"

	"github.com/MaximIoan0411/plate-watch/internal/config"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name     string
		addr     string
		wantAddr string
		wantErr  bool
	}{
		{name: "default when unset", addr: "", wantAddr: ":8080"},
		{name: "custom port", addr: ":9090", wantAddr: ":9090"},
		{name: "custom host and port", addr: "127.0.0.1:8081", wantAddr: "127.0.0.1:8081"},
		{name: "missing port", addr: "localhost", wantErr: true},
		{name: "non-numeric port", addr: ":http", wantErr: true},
		{name: "port out of range", addr: ":65536", wantErr: true},
		{name: "port zero", addr: ":0", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ADDR", tt.addr)
			t.Setenv("DATABASE_URL", "")

			cfg, err := config.Load()

			if tt.wantErr {
				if err == nil {
					t.Fatalf("Load() error = nil, want error (cfg = %+v)", cfg)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v, want nil", err)
			}
			if cfg.Addr != tt.wantAddr {
				t.Errorf("Load().Addr = %q, want %q", cfg.Addr, tt.wantAddr)
			}
		})
	}
}

func TestLoadDatabaseURL(t *testing.T) {
	const secret = "s3cr3t-pw"
	tests := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{name: "unset means memory store", url: ""},
		{name: "postgres scheme", url: "postgres://app:" + secret + "@db:5432/platewatch?sslmode=disable"},
		{name: "postgresql scheme", url: "postgresql://app:" + secret + "@localhost/platewatch"},
		{name: "no password", url: "postgres://app@localhost/platewatch"},
		{name: "uppercase scheme", url: "POSTGRES://app:" + secret + "@localhost/platewatch", wantErr: true},
		{name: "other scheme", url: "mysql://app:" + secret + "@localhost/platewatch", wantErr: true},
		{name: "no scheme", url: "app:" + secret + "@localhost/platewatch", wantErr: true},
		{name: "key=value form", url: "host=localhost password=" + secret, wantErr: true},
		{name: "unparsable", url: "postgres://app:" + secret + "@local host:%zz/db", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ADDR", "")
			t.Setenv("DATABASE_URL", tt.url)

			cfg, err := config.Load()

			if tt.wantErr {
				if err == nil {
					t.Fatal("Load() error = nil, want error")
				}
				if msg := err.Error(); strings.Contains(msg, secret) || !strings.Contains(msg, "DATABASE_URL") {
					t.Errorf("Load() error = %q, want it to name DATABASE_URL and not contain the password", msg)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v, want nil", err)
			}
			if cfg.DatabaseURL != tt.url {
				t.Errorf("Load().DatabaseURL = %q, want %q", cfg.DatabaseURL, tt.url)
			}
		})
	}
}
