package credentials

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// LoadAuthFile reads dir/auth.json. A missing file yields (nil, nil); a
// corrupt file or a newer schema version is an error.
func LoadAuthFile(dir string) (*Auth, error) {
	path := filepath.Join(dir, AuthFileName)
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ugreen: read %s: %w", AuthFileName, err)
	}
	var a Auth
	if err := json.Unmarshal(b, &a); err != nil {
		return nil, fmt.Errorf("ugreen: parse %s: %w", AuthFileName, err)
	}
	if a.Version > AuthVersion {
		return nil, fmt.Errorf("ugreen: %s version %d is newer than this build supports (%d)", AuthFileName, a.Version, AuthVersion)
	}
	return &a, nil
}

// SaveAuthFile writes dir/auth.json atomically with mode 0600, stamping
// the current schema version and creating the config directory (0700) as
// needed.
func SaveAuthFile(dir string, a *Auth) error {
	a.Version = AuthVersion
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return fmt.Errorf("ugreen: encode auth file: %w", err)
	}
	return WriteFile(dir, AuthFileName, b)
}

// LoadTokenFile reads dir/mcp-token. A missing file yields ("", nil): no
// token is configured. An empty file is an error.
func LoadTokenFile(dir string) (string, error) {
	return readSecretFile(filepath.Join(dir, TokenFileName), true)
}

// SaveTokenFile writes dir/mcp-token atomically with mode 0600.
func SaveTokenFile(dir, token string) error {
	if strings.TrimSpace(token) == "" {
		return errors.New("ugreen: refusing to write an empty MCP token")
	}
	return WriteFile(dir, TokenFileName, []byte(token+"\n"))
}

// ReadSecretFile reads a secret from path, trims trailing CR/LF only, and
// rejects an empty secret. Errors name the path, never the contents.
func ReadSecretFile(path string) (string, error) {
	return readSecretFile(path, false)
}

// readSecretFile is ReadSecretFile with a missing-file policy: a required
// secret (a _FILE variable) must exist, while the token file is optional.
func readSecretFile(path string, missingOK bool) (string, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && missingOK {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("ugreen: read secret file %s: %w", path, err)
	}
	s := TrimSecret(string(b))
	if s == "" {
		return "", fmt.Errorf("ugreen: secret file %s is empty", path)
	}
	return s, nil
}

// LoosePermissionWarning reports an existing auth.json that is readable by
// group or world. It warns, never fails: the file still works, but the
// operator should know. Windows uses ACLs, which os.Chmod does not set, so
// the POSIX mode check is skipped there.
func LoosePermissionWarning(dir string) string {
	if runtime.GOOS == "windows" {
		return ""
	}
	path := filepath.Join(dir, AuthFileName)
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if mode := info.Mode().Perm(); mode&0o077 != 0 {
		return fmt.Sprintf("%s is group/world-readable (mode %o); run 'chmod 600 %s'", path, mode, path)
	}
	return ""
}

// WriteFile writes data to dir/name atomically with mode 0600, creating
// the config directory (0700) as needed. The data is written to a temp
// file in the same directory, fsynced, chmodded, and renamed; a crash
// cannot leave a truncated destination file.
func WriteFile(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("ugreen: create config dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+name+".tmp-*")
	if err != nil {
		return fmt.Errorf("ugreen: create temp file for %s: %w", name, err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("ugreen: chmod temp file for %s: %w", name, err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("ugreen: write %s: %w", name, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("ugreen: sync %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("ugreen: close %s: %w", name, err)
	}
	if err := os.Rename(tmpPath, filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("ugreen: rename %s into place: %w", name, err)
	}
	// Fsync the directory so the rename itself is durable. Not every
	// platform supports fsync on a directory; the write already succeeded,
	// so a failure here is not worth failing the command over.
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
