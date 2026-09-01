package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/lareira/ugreen-go/client"
)

// The CLI's persisted state under the config directory (issue #9):
// auth.json holds the credentials, session.json the cached session. Both
// are written with mode 0600 — they contain the NAS password and the
// session token.
const (
	authFileName    = "auth.json"
	sessionFileName = "session.json"
)

// configDir returns the CLI's config directory: $UGREEN_CONFIG_DIR when
// set (tests use it), otherwise os.UserConfigDir()/ugreen.
func configDir() (string, error) {
	if dir := os.Getenv("UGREEN_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("ugreen: user config dir: %w", err)
	}
	return filepath.Join(base, "ugreen"), nil
}

// authFile is the persisted credentials file (auth.json).
type authFile struct {
	Host     string `json:"host"`
	Username string `json:"username"`
	Password string `json:"password"`
	Insecure bool   `json:"insecure,omitempty"`
}

// loadAuthFile reads auth.json; a missing file yields (nil, nil).
func loadAuthFile(dir string) (*authFile, error) {
	var a authFile
	found, err := loadFile(dir, authFileName, &a)
	if err != nil || !found {
		return nil, err
	}
	return &a, nil
}

// saveAuthFile writes auth.json with mode 0600, creating the config
// directory (0700) as needed.
func saveAuthFile(dir string, a *authFile) error {
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return fmt.Errorf("ugreen: encode auth file: %w", err)
	}
	return writeFile(dir, authFileName, b)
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

// writeFile writes data to dir/name with mode 0600, creating the config
// directory (0700) as needed. The mode is enforced with an explicit chmod
// so overwriting a pre-existing file cannot leave looser permissions.
func writeFile(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("ugreen: create config dir: %w", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("ugreen: write %s: %w", name, err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return fmt.Errorf("ugreen: chmod %s: %w", name, err)
	}
	return nil
}
