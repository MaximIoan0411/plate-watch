package config_test

import (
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
