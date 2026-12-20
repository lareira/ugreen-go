package credentials

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
)

const (
	// AuthFileName is the durable credential store written by
	// "ugreen auth login".
	AuthFileName = "auth.json"
	// TokenFileName is the MCP bearer token written by
	// "ugreen mcp token --write".
	TokenFileName = "mcp-token"
	// AuthVersion is the current auth.json schema version. A file without
	// a version field is v1 and still loads.
	AuthVersion = 2
)

// ErrNoCredentials is returned when no source supplies the required
// host/username/password. Callers can match it with errors.Is.
var ErrNoCredentials = errors.New("no credentials: set UGREEN_HOST/UGREEN_USER/UGREEN_PASSWORD (or UGREEN_PASSWORD_FILE), pass --host/--user/--password, or run 'ugreen auth login' first")

// Auth is both the persisted auth.json shape and the resolved
// credentials. The zero Version on load means the v1 file before the
// version field existed.
type Auth struct {
	Version     int    `json:"version,omitempty"`
	Host        string `json:"host"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	Insecure    bool   `json:"insecure,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

// ClientOptions translates the resolved TLS trust settings into client
// options. An explicit certificate fingerprint wins; otherwise insecure
// skips verification; otherwise system roots are used. There is no silent
// fallback from a configured fingerprint to insecure.
func (a *Auth) ClientOptions() ([]client.Option, error) {
	if a.Fingerprint != "" {
		fp, err := NormalizeFingerprint(a.Fingerprint)
		if err != nil {
			return nil, fmt.Errorf("certificate fingerprint: %w", err)
		}
		return []client.Option{client.WithPinnedFingerprint(fp)}, nil
	}
	if a.Insecure {
		return []client.Option{client.WithInsecureSkipVerify()}, nil
	}
	return nil, nil
}

// Flags are the command-line overrides. A nil Insecure means the flag was
// not passed; a bool flag cannot otherwise distinguish "not passed" from
// an explicit false, which must override a persisted insecure:true.
type Flags struct {
	Host        string
	User        string
	Password    string
	Fingerprint string
	Insecure    *bool
}

// Resolver resolves credentials per field. Getenv is injectable for tests;
// nil uses os.Getenv. Dir overrides the config directory; empty resolves
// from UGREEN_CONFIG_DIR or the user config directory.
type Resolver struct {
	Getenv func(string) string
	Dir    string
}

// Resolve applies the documented precedence and returns the effective
// credentials plus non-fatal warnings (a loose auth.json mode, or an
// unreadable auth.json that only supplied TLS knobs). A missing auth.json
// is normal. If required credentials are missing, auth.json errors are
// fatal; when the environment already supplies host/username/password, an
// unreadable file is reported as a warning so env-only deployments keep
// working.
func (r Resolver) Resolve(f Flags) (*Auth, []string, error) {
	getenv := r.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	auth := &Auth{
		Host:        f.Host,
		Username:    f.User,
		Password:    f.Password,
		Fingerprint: f.Fingerprint,
	}

	if auth.Host == "" {
		auth.Host = getenv("UGREEN_HOST")
	}
	if auth.Username == "" {
		auth.Username = getenv("UGREEN_USER")
	}
	if auth.Password == "" {
		auth.Password = getenv("UGREEN_PASSWORD")
	}
	if auth.Password == "" {
		if path := getenv("UGREEN_PASSWORD_FILE"); path != "" {
			pw, err := ReadSecretFile(path)
			if err != nil {
				return nil, nil, err
			}
			auth.Password = pw
		}
	}
	if auth.Fingerprint == "" {
		auth.Fingerprint = getenv("UGREEN_CERT_FINGERPRINT")
	}

	insecureSet := false
	if f.Insecure != nil {
		auth.Insecure = *f.Insecure
		insecureSet = true
	} else if v := getenv("UGREEN_INSECURE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return nil, nil, fmt.Errorf("UGREEN_INSECURE: %w", err)
		}
		auth.Insecure = b
		insecureSet = true
	}

	var warnings []string
	requiredMissing := auth.Host == "" || auth.Username == "" || auth.Password == ""
	needFile := requiredMissing || !insecureSet || auth.Fingerprint == ""
	// Resolve the directory even when auth.json is not needed, so a loose
	// existing credential file is reported either way. A failure is only
	// fatal when the file is actually required.
	dir, derr := r.configDir(getenv)
	if derr != nil {
		if requiredMissing {
			return nil, nil, derr
		}
		// The credentials are complete; only the persisted TLS knobs are
		// unavailable. Surface the failure without breaking the env-only
		// deployment.
		warnings = append(warnings, fmt.Sprintf("ignoring %s: %v", AuthFileName, derr))
	} else if w := LoosePermissionWarning(dir); w != "" {
		warnings = append(warnings, w)
	}
	if needFile && derr == nil {
		file, err := LoadAuthFile(dir)
		if err != nil {
			if requiredMissing {
				return nil, nil, err
			}
			// The credentials are already complete; a bad auth.json only
			// costs the persisted TLS knobs. Surface it without breaking
			// the env-only deployment.
			warnings = append(warnings, fmt.Sprintf("ignoring %s: %v", AuthFileName, err))
			file = nil
		}
		if file != nil {
			if auth.Host == "" {
				auth.Host = file.Host
			}
			if auth.Username == "" {
				auth.Username = file.Username
			}
			if auth.Password == "" {
				auth.Password = file.Password
			}
			// TLS trust is host-specific: an explicit --host or
			// UGREEN_HOST for a different NAS must not inherit the
			// persisted pin or insecure setting and apply it to the wrong
			// certificate.
			if file.Host == auth.Host {
				if !insecureSet {
					auth.Insecure = file.Insecure
				}
				if auth.Fingerprint == "" {
					auth.Fingerprint = file.Fingerprint
				}
			}
		}
	}

	if auth.Fingerprint != "" {
		fp, err := NormalizeFingerprint(auth.Fingerprint)
		if err != nil {
			return nil, warnings, fmt.Errorf("certificate fingerprint: %w", err)
		}
		auth.Fingerprint = fp
	}
	if auth.Host == "" || auth.Username == "" || auth.Password == "" {
		return nil, warnings, ErrNoCredentials
	}
	return auth, warnings, nil
}

// configDir returns the Resolver's directory: explicit Dir, else
// UGREEN_CONFIG_DIR, else the user config directory.
func (r Resolver) configDir(getenv func(string) string) (string, error) {
	if r.Dir != "" {
		return r.Dir, nil
	}
	return DirFor(getenv)
}

// Dir returns the config directory for the current process:
// UGREEN_CONFIG_DIR when set, otherwise os.UserConfigDir()/ugreen.
func Dir() (string, error) {
	return DirFor(os.Getenv)
}

// DirFor is Dir with an injectable environment, used by the MCP server so
// it honors UGREEN_CONFIG_DIR from the same source as the rest of its
// configuration.
func DirFor(getenv func(string) string) (string, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	if dir := getenv("UGREEN_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("ugreen: user config dir: %w", err)
	}
	return filepath.Join(base, "ugreen"), nil
}

// ResolveToken resolves the MCP bearer token:
// UGREEN_MCP_TOKEN, then UGREEN_MCP_TOKEN_FILE, then dir/mcp-token. An
// absent token file means "no token"; an empty one is an error.
func ResolveToken(getenv func(string) string, dir string) (string, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	if tok := getenv("UGREEN_MCP_TOKEN"); tok != "" {
		return tok, nil
	}
	if path := getenv("UGREEN_MCP_TOKEN_FILE"); path != "" {
		return ReadSecretFile(path)
	}
	// An empty dir means the config directory is unavailable; the token
	// is optional, so treat it as "not configured" rather than reading a
	// relative path from the working directory.
	if dir == "" {
		return "", nil
	}
	return LoadTokenFile(dir)
}

// NewToken generates a 32-byte random hex bearer token.
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("ugreen: generate token: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// TrimSecret removes trailing CR/LF bytes from a secret file or stdin
// value. Rejecting an empty result is the caller's job.
func TrimSecret(s string) string {
	return strings.TrimRight(s, "\r\n")
}
