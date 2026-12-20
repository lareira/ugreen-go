package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/credentials"
)

// The CLI's persisted state under the config directory (issue #9):
// auth.json holds the credentials, session.json the cached session. Both
// are written with mode 0600 — they contain the NAS password and the
// session token. The credential store moved to internal/credentials with
// issue #82 so the MCP server can share it.
const (
	authFileName    = credentials.AuthFileName
	sessionFileName = "session.json"
)

// authFile is the persisted credentials file. It is an alias so the CLI
// and the shared resolver use one shape.
type authFile = credentials.Auth

// configDir returns the CLI's config directory: $UGREEN_CONFIG_DIR when
// set (tests use it), otherwise os.UserConfigDir()/ugreen.
func configDir() (string, error) {
	return credentials.Dir()
}

// loadAuthFile reads auth.json; a missing file yields (nil, nil).
func loadAuthFile(dir string) (*authFile, error) {
	return credentials.LoadAuthFile(dir)
}

// saveAuthFile writes auth.json with mode 0600, creating the config
// directory (0700) as needed.
func saveAuthFile(dir string, a *authFile) error {
	return credentials.SaveAuthFile(dir, a)
}

// loadSessionFile reads session.json; a missing file — or a file without
// a usable session (empty token) — yields (nil, nil), meaning "no cached
// session". A corrupt file is an error: it signals disk corruption or
// manual edits, and silently ignoring it would hide the problem.
func loadSessionFile(dir string) (*client.Session, error) {
	var s client.Session
	found, err := loadFile(dir, sessionFileName, &s)
	if err != nil || !found {
		return nil, err
	}
	if s.Token == "" {
		return nil, nil
	}
	return &s, nil
}

// saveSessionFile writes session.json with mode 0600, creating the config
// directory (0700) as needed.
func saveSessionFile(dir string, s *client.Session) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("ugreen: encode session file: %w", err)
	}
	return writeFile(dir, sessionFileName, b)
}

// persistSession refreshes the session cache with the client's current
// session, if any. Commands call it after a re-login so the cache never
// holds a dead token.
func persistSession(dir string, c *client.Client) error {
	sess := c.Session()
	if sess == nil {
		return nil
	}
	return saveSessionFile(dir, sess)
}

// deleteSessionFile removes session.json; a missing file is not an error.
func deleteSessionFile(dir string) error {
	if err := os.Remove(filepath.Join(dir, sessionFileName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ugreen: remove session file: %w", err)
	}
	return nil
}

// loadFile reads dir/name into v; a missing file yields (false, nil).
func loadFile(dir, name string, v any) (bool, error) {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("ugreen: read %s: %w", name, err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		return false, fmt.Errorf("ugreen: parse %s: %w", name, err)
	}
	return true, nil
}

// writeFile writes data to dir/name atomically with mode 0600, creating
// the config directory (0700) as needed.
func writeFile(dir, name string, data []byte) error {
	return credentials.WriteFile(dir, name, data)
}
