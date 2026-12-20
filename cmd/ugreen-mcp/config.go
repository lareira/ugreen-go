package main

import (
	"fmt"
	"net"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/credentials"
)

// config holds the ugreen-mcp server configuration, resolved from the
// shared credential resolver (internal/credentials) plus the MCP-specific
// knobs. The NAS credentials follow the CLI's precedence exactly:
// flags (none here) > UGREEN_* env > UGREEN_PASSWORD_FILE > auth.json.
// UGREEN_CONFIG_DIR is honored, so a per-NAS config directory works for
// the MCP server too.
type config struct {
	// Auth carries Host, Username, Password, Insecure, and Fingerprint.
	*credentials.Auth
	Token    string   // optional bearer token for the MCP endpoint; empty = no auth
	Addr     string   // listen address (default ":8080")
	Warnings []string // non-fatal credential warnings, logged at startup
}

// clientOptions translates the credential TLS trust settings into client
// options. A fingerprint wins over insecure; there is no automatic
// fallback to insecure.
func (c *config) clientOptions() ([]client.Option, error) {
	return c.ClientOptions()
}

// loadConfig reads the server configuration from the shared credential
// resolver: UGREEN_HOST, UGREEN_USER, UGREEN_PASSWORD,
// UGREEN_PASSWORD_FILE, UGREEN_INSECURE, UGREEN_CERT_FINGERPRINT,
// auth.json, UGREEN_MCP_TOKEN, UGREEN_MCP_TOKEN_FILE, mcp-token,
// UGREEN_CONFIG_DIR, and UGREEN_MCP_ADDR. The getenv parameter keeps the
// function testable without touching the process environment.
func loadConfig(getenv func(string) string) (*config, error) {
	// The config directory is optional when every credential and the
	// token come from the environment or a _FILE. A missing HOME in a
	// minimal container must not block env-only deployments.
	dir, _ := credentials.DirFor(getenv)
	res := credentials.Resolver{Getenv: getenv, Dir: dir}
	auth, warnings, err := res.Resolve(credentials.Flags{})
	if err != nil {
		return nil, err
	}
	token, err := credentials.ResolveToken(getenv, dir)
	if err != nil {
		return nil, err
	}
	addr := getenv("UGREEN_MCP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	return &config{Auth: auth, Token: token, Addr: addr, Warnings: warnings}, nil
}

// unauthenticatedWarning reports a non-loopback bind without a bearer
// token: the MCP endpoint would be open to anyone who can reach it. It is
// a warning, never a startup failure, so existing trusted-network
// deployments keep working while the operator gets a loud signal.
func unauthenticatedWarning(addr, token string) string {
	if token != "" || isLoopbackAddr(addr) {
		return ""
	}
	return fmt.Sprintf("UGREEN_MCP_ADDR %q is not loopback and no MCP token is configured; the MCP endpoint is unauthenticated (run 'ugreen mcp token --write' or set UGREEN_MCP_TOKEN)", addr)
}

// isLoopbackAddr reports whether addr binds only the loopback interface.
// An empty host (":8080", "0.0.0.0:8080", "[::]:8080") binds all
// interfaces and is not loopback.
func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
