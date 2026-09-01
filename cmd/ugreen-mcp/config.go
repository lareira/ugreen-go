package main

import (
	"fmt"
	"strconv"

	"github.com/lareira/ugreen-go/validate"
)

// config holds the ugreen-mcp server configuration, resolved from
// environment variables. The NAS credentials follow the CLI's
// UGREEN_* convention (cmd/ugreen/config.go); the MCP-specific knobs are
// namespaced UGREEN_MCP_*.
type config struct {
	Host     string // NAS host (required)
	User     string // NAS username (required)
	Password string // NAS password (required)
	Insecure bool   // skip TLS certificate verification (default false)
	Token    string // optional bearer token for the MCP endpoint; empty = no auth
	Addr     string // listen address (default ":8080")
}

// loadConfig reads the server configuration from the environment:
// UGREEN_HOST, UGREEN_USER, UGREEN_PASSWORD, UGREEN_INSECURE,
// UGREEN_MCP_TOKEN, and UGREEN_MCP_ADDR. The getenv parameter keeps the
// function testable without touching the process environment.
func loadConfig(getenv func(string) string) (*config, error) {
	cfg := &config{
		Host:     getenv("UGREEN_HOST"),
		User:     getenv("UGREEN_USER"),
		Password: getenv("UGREEN_PASSWORD"),
		Token:    getenv("UGREEN_MCP_TOKEN"),
		Addr:     getenv("UGREEN_MCP_ADDR"),
	}
	if cfg.Addr == "" {
		cfg.Addr = ":8080"
	}
	if v := getenv("UGREEN_INSECURE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, fmt.Errorf("UGREEN_INSECURE: %w", err)
		}
		cfg.Insecure = b
	}
	var v validate.Validator
	v.Required("UGREEN_HOST", cfg.Host)
	v.Required("UGREEN_USER", cfg.User)
	v.Required("UGREEN_PASSWORD", cfg.Password)
	if err := v.Err(); err != nil {
		return nil, err
	}
	return cfg, nil
}
