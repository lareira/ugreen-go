package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/lareira/ugreen-go/internal/credentials"
	"github.com/spf13/cobra"
)

// newMCPCmd builds the MCP helper commands (issue #82): token bootstrap
// and the client registration snippet. The server itself is the separate
// ugreen-mcp binary.
func newMCPCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "MCP server helpers: bearer token and client registration",
	}
	cmd.AddCommand(newMCPTokenCmd(a), newMCPConfigCmd(a))
	return cmd
}

// tokenResult is the output of "ugreen mcp token". The token is printed
// once by design: it is a secret, and there is no later command that
// reveals it.
type tokenResult struct {
	Token   string `json:"token"`
	Written bool   `json:"written"`
	Path    string `json:"path,omitempty"`
}

func (r tokenResult) String() string {
	return r.Token
}

func newMCPTokenCmd(a *app) *cobra.Command {
	var write bool
	cmd := &cobra.Command{
		Use:   "token",
		Short: "Generate an MCP bearer token",
		Long: `Generates a 32-byte random bearer token, stores it atomically in
mcp-token (mode 600) under the config directory, and prints it once.
ugreen-mcp reads that file without any UGREEN_MCP_TOKEN environment
variable. The token is never written to auth.json: it has a different
lifecycle. --write is required because a token that is printed but not
stored cannot be recovered later.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !write {
				return errors.New("ugreen: pass --write to store the token in mcp-token")
			}
			token, err := credentials.NewToken()
			if err != nil {
				return err
			}
			result := tokenResult{Token: token}
			dir, err := configDir()
			if err != nil {
				return err
			}
			if err := credentials.SaveTokenFile(dir, token); err != nil {
				return err
			}
			result.Written = true
			result.Path = filepath.Join(dir, credentials.TokenFileName)
			return a.printResult(result)
		},
	}
	cmd.Flags().BoolVar(&write, "write", false, "write the token to mcp-token in the config directory")
	return cmd
}

// mcpConfigResult is the output of "ugreen mcp config".
type mcpConfigResult struct {
	Client string `json:"client"`
	URL    string `json:"url"`
	Config string `json:"config"`
}

func (r mcpConfigResult) String() string {
	return r.Config
}

func newMCPConfigCmd(a *app) *cobra.Command {
	var client, addr string
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Print the MCP client registration for the local server",
		Long: `Prints the exact registration command or configuration snippet for
an MCP client, resolving the server URL from --addr or UGREEN_MCP_ADDR
(default :8080) and the bearer token from UGREEN_MCP_TOKEN,
UGREEN_MCP_TOKEN_FILE, or mcp-token in the config directory. Run
"ugreen mcp token --write" first to bootstrap the token.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if client == "" {
				return errors.New("ugreen: --client is required (opencode, claude, or codex)")
			}
			if addr == "" {
				addr = os.Getenv("UGREEN_MCP_ADDR")
			}
			url, err := mcpEndpoint(addr)
			if err != nil {
				return err
			}
			token, err := credentials.ResolveToken(os.Getenv, "")
			if err != nil {
				return err
			}
			if token == "" {
				// Env-only deployments may have no config directory at all;
				// resolve it only when the token must come from mcp-token.
				dir, derr := configDir()
				if derr != nil {
					return derr
				}
				token, err = credentials.ResolveToken(os.Getenv, dir)
				if err != nil {
					return err
				}
			}
			if token == "" {
				return errors.New("ugreen: no MCP token configured: run 'ugreen mcp token --write' or set UGREEN_MCP_TOKEN/UGREEN_MCP_TOKEN_FILE")
			}
			snippet, err := mcpClientConfig(client, url, token)
			if err != nil {
				return err
			}
			return a.printResult(mcpConfigResult{Client: client, URL: url, Config: snippet})
		},
	}
	cmd.Flags().StringVar(&client, "client", "", "MCP client: opencode, claude, or codex")
	cmd.Flags().StringVar(&addr, "addr", "", "MCP server listen address (default $UGREEN_MCP_ADDR or :8080)")
	return cmd
}

// mcpEndpoint turns a listen address into the URL an MCP client should
// use. A wildcard bind (:8080, 0.0.0.0:8080, [::]:8080) is reached through
// localhost on the same machine.
func mcpEndpoint(addr string) (string, error) {
	if addr == "" {
		addr = ":8080"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("ugreen: invalid MCP address %q: %w", addr, err)
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port) + "/", nil
}

// mcpClientConfig renders the registration for one client. The URL and
// token are embedded where the client expects them; the token is the same
// secret the server reads, not a new one.
func mcpClientConfig(client, url, token string) (string, error) {
	switch strings.ToLower(client) {
	case "opencode":
		cfg := map[string]any{
			"mcp": map[string]any{
				"ugreen": map[string]any{
					"type":    "remote",
					"url":     url,
					"enabled": true,
					"headers": map[string]string{"Authorization": "Bearer " + token},
				},
			},
		}
		b, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return "", fmt.Errorf("ugreen: encode opencode config: %w", err)
		}
		return string(b), nil
	case "claude":
		return fmt.Sprintf("claude mcp add --transport http ugreen %s --header %q", url, "Authorization: Bearer "+token), nil
	case "codex":
		return fmt.Sprintf("[mcp_servers.ugreen]\nurl = %q\nhttp_headers = { Authorization = %q }\n", url, "Bearer "+token), nil
	default:
		return "", fmt.Errorf("ugreen: unknown MCP client %q (use opencode, claude, or codex)", client)
	}
}
