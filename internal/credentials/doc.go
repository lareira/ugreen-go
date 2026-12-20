// Package credentials resolves UGOS credentials for the ugreen CLI and the
// ugreen-mcp server from one place.
//
// The precedence is per field, highest first:
//
//  1. CLI flag
//  2. UGREEN_HOST / UGREEN_USER / UGREEN_PASSWORD / UGREEN_INSECURE /
//     UGREEN_CERT_FINGERPRINT
//  3. UGREEN_PASSWORD_FILE / UGREEN_MCP_TOKEN_FILE
//  4. auth.json in the config directory (UGREEN_CONFIG_DIR, else the
//     user config directory)
//  5. an actionable error
//
// auth.json is the durable credential store written by "ugreen auth login";
// the MCP bearer token has a separate lifecycle and lives in "mcp-token".
// Neither file is ever written by the MCP server.
package credentials
