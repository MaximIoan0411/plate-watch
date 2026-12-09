// Package config loads and validates the Plate Watch runtime configuration
// from environment variables.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// DefaultAddr is the listen address used when ADDR is unset or empty.
const DefaultAddr = ":8080"

// Config is the validated runtime configuration of the service. A Config
// returned by Load without error is safe to use as is.
type Config struct {
	// Addr is the TCP address the HTTP server listens on, in host:port form.
	// The host may be empty to listen on all interfaces.
	Addr string

	// DatabaseURL is the PostgreSQL connection URL (postgres:// or
	// postgresql://). Empty means the service keeps reads in memory. It may
	// contain a password: never log it.
	DatabaseURL string
}

// Load reads the configuration from the environment once and validates it.
// Unset or empty variables take their defaults. It returns an error naming
// the offending variable if any value is invalid; the returned Config is
// then the zero value. Errors about DATABASE_URL never contain its value, so
// they are safe to log.
func Load() (Config, error) {
	cfg := Config{
		Addr:        envOr("ADDR", DefaultAddr),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if err := validateAddr(cfg.Addr); err != nil {
		return Config{}, fmt.Errorf("config: invalid ADDR %q: %w", cfg.Addr, err)
	}
	if cfg.DatabaseURL != "" {
		if err := validateDatabaseURL(cfg.DatabaseURL); err != nil {
			return Config{}, fmt.Errorf("config: invalid DATABASE_URL: %w", err)
		}
	}
	return cfg, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func validateAddr(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return fmt.Errorf("port %q is not a number in 1-65535", port)
	}
	// Port 0 asks the kernel for a random port, which a deployed service
	// cannot advertise to its clients.
	if n == 0 {
		return fmt.Errorf("port must not be 0")
	}
	return nil
}

// validateDatabaseURL accepts what pgx parses as a URL: the scheme prefix is
// matched case-sensitively, as pgx does; anything else pgx would read as a
// key=value string. Errors have fixed messages because the URL may hold a
// password and url.Parse's own error would quote it.
func validateDatabaseURL(raw string) error {
	if !strings.HasPrefix(raw, "postgres://") && !strings.HasPrefix(raw, "postgresql://") {
		return errors.New("must start with postgres:// or postgresql://")
	}
	if _, err := url.Parse(raw); err != nil {
		return errors.New("must be a valid URL")
	}
	return nil
}
