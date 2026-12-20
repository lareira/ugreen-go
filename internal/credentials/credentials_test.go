package credentials

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/client"
)

func envLookup(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func writeAuth(t *testing.T, dir string, a *Auth) {
	t.Helper()
	if err := SaveAuthFile(dir, a); err != nil {
		t.Fatalf("SaveAuthFile: %v", err)
	}
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %o, want %o", path, got, want)
	}
}

func TestResolvePrecedence(t *testing.T) {
	fp := strings.Repeat("ab", 32)
	tests := []struct {
		name       string
		flags      Flags
		env        map[string]string
		file       *Auth
		want       Auth
		wantErrIs  error
		wantErrHas string
	}{
		{
			name: "flags beat env and file",
			flags: Flags{
				Host: "flag-host", User: "flag-user", Password: "flag-pass",
				Fingerprint: "cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc:cc",
				Insecure:    boolPtr(false),
			},
			env: map[string]string{
				"UGREEN_HOST": "env-host", "UGREEN_USER": "env-user",
				"UGREEN_PASSWORD": "env-pass", "UGREEN_INSECURE": "true",
				"UGREEN_CERT_FINGERPRINT": fp,
			},
			file: &Auth{Host: "file-host", Username: "file-user", Password: "file-pass", Insecure: true},
			want: Auth{
				Host: "flag-host", Username: "flag-user", Password: "flag-pass",
				Fingerprint: strings.Repeat("cc", 32),
			},
		},
		{
			name: "env beats file",
			env: map[string]string{
				"UGREEN_HOST": "env-host", "UGREEN_USER": "env-user",
				"UGREEN_PASSWORD": "env-pass", "UGREEN_INSECURE": "false",
				"UGREEN_CERT_FINGERPRINT": fp,
			},
			file: &Auth{Host: "file-host", Username: "file-user", Password: "file-pass", Insecure: true},
			want: Auth{Host: "env-host", Username: "env-user", Password: "env-pass", Fingerprint: fp},
		},
		{
			name: "env wins over password file",
			env: map[string]string{
				"UGREEN_HOST": "nas", "UGREEN_USER": "admin",
				"UGREEN_PASSWORD": "env-pass", "UGREEN_PASSWORD_FILE": "/does/not/matter",
				"UGREEN_INSECURE": "true",
			},
			want: Auth{Host: "nas", Username: "admin", Password: "env-pass", Insecure: true},
		},
		{
			name:  "file fills missing fields per field",
			flags: Flags{Host: "flag-host"},
			env:   map[string]string{"UGREEN_USER": "env-user"},
			file: &Auth{
				Host: "flag-host", Username: "file-user", Password: "file-pass",
				Insecure: true, Fingerprint: fp,
			},
			want: Auth{
				Host: "flag-host", Username: "env-user", Password: "file-pass",
				Insecure: true, Fingerprint: fp,
			},
		},
		{
			name:  "explicit false insecure overrides persisted true",
			flags: Flags{Insecure: boolPtr(false)},
			env: map[string]string{
				"UGREEN_HOST": "nas", "UGREEN_USER": "admin", "UGREEN_PASSWORD": "pass",
			},
			file: &Auth{Host: "file-host", Username: "file-user", Password: "file-pass", Insecure: true},
			want: Auth{Host: "nas", Username: "admin", Password: "pass"},
		},
		{
			name: "env false insecure overrides persisted true",
			env: map[string]string{
				"UGREEN_HOST": "nas", "UGREEN_USER": "admin", "UGREEN_PASSWORD": "pass",
				"UGREEN_INSECURE": "false",
			},
			file: &Auth{Host: "file-host", Username: "file-user", Password: "file-pass", Insecure: true},
			want: Auth{Host: "nas", Username: "admin", Password: "pass"},
		},
		{
			name:      "missing credentials",
			env:       map[string]string{},
			wantErrIs: ErrNoCredentials,
		},
		{
			name: "invalid insecure",
			env: map[string]string{
				"UGREEN_HOST": "nas", "UGREEN_USER": "admin", "UGREEN_PASSWORD": "pass",
				"UGREEN_INSECURE": "maybe",
			},
			wantErrHas: "UGREEN_INSECURE",
		},
		{
			name: "invalid fingerprint",
			env: map[string]string{
				"UGREEN_HOST": "nas", "UGREEN_USER": "admin", "UGREEN_PASSWORD": "pass",
				"UGREEN_CERT_FINGERPRINT": "not-hex",
			},
			wantErrHas: "fingerprint",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.file != nil {
				writeAuth(t, dir, tt.file)
			}
			got, _, err := Resolver{Getenv: envLookup(tt.env), Dir: dir}.Resolve(tt.flags)
			if tt.wantErrIs != nil || tt.wantErrHas != "" {
				if err == nil {
					t.Fatalf("Resolve() = nil error, want %v", err)
				}
				if tt.wantErrIs != nil && !errors.Is(err, tt.wantErrIs) {
					t.Errorf("Resolve() error = %v, want errors.Is(%v)", err, tt.wantErrIs)
				}
				if tt.wantErrHas != "" && !strings.Contains(err.Error(), tt.wantErrHas) {
					t.Errorf("Resolve() error = %q, want it to contain %q", err, tt.wantErrHas)
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			if *got != tt.want {
				t.Errorf("Resolve() = %+v, want %+v", *got, tt.want)
			}
		})
	}
}

func TestResolvePasswordFile(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(secret, []byte("file-pass\n\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _, err := Resolver{
		Getenv: envLookup(map[string]string{
			"UGREEN_HOST": "nas", "UGREEN_USER": "admin",
			"UGREEN_PASSWORD_FILE": secret,
		}),
		Dir: dir,
	}.Resolve(Flags{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Password != "file-pass" {
		t.Errorf("Password = %q, want %q", got.Password, "file-pass")
	}
}

func TestResolvePasswordFileEmptyRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(path, []byte("\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := Resolver{
		Getenv: envLookup(map[string]string{
			"UGREEN_HOST": "nas", "UGREEN_USER": "admin",
			"UGREEN_PASSWORD_FILE": path,
		}),
		Dir: t.TempDir(),
	}.Resolve(Flags{})
	if err == nil {
		t.Fatal("Resolve: want error for empty password file")
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("error = %q, want it to name the path", err)
	}
}

func TestResolveSkipsUnneededAuthFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, AuthFileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := Resolver{
		Getenv: envLookup(map[string]string{
			"UGREEN_HOST": "nas", "UGREEN_USER": "admin", "UGREEN_PASSWORD": "pass",
			"UGREEN_INSECURE": "true", "UGREEN_CERT_FINGERPRINT": strings.Repeat("ab", 32),
		}),
		Dir: dir,
	}.Resolve(Flags{})
	if err != nil {
		t.Errorf("Resolve() with complete env credentials = %v, want corrupt auth.json ignored", err)
	}
}

func TestResolveCorruptAuthFileWithCompleteCredentialsWarns(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, AuthFileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, warnings, err := Resolver{
		Getenv: envLookup(map[string]string{
			"UGREEN_HOST": "nas", "UGREEN_USER": "admin", "UGREEN_PASSWORD": "pass",
		}),
		Dir: dir,
	}.Resolve(Flags{})
	if err != nil {
		t.Fatalf("Resolve() with complete env credentials = %v, want a warning, not a failure", err)
	}
	if got.Host != "nas" || got.Username != "admin" || got.Password != "pass" {
		t.Errorf("credentials = %+v, want the env values", *got)
	}
	if len(warnings) == 0 || !strings.Contains(warnings[0], "ignoring "+AuthFileName) {
		t.Errorf("warnings = %v, want a corrupt-auth-file warning", warnings)
	}
}

func TestResolveDoesNotInheritTLSForDifferentHost(t *testing.T) {
	dir := t.TempDir()
	fp := strings.Repeat("ab", 32)
	writeAuth(t, dir, &Auth{Host: "nas-a", Username: "file-user", Password: "file-pass", Insecure: true, Fingerprint: fp})
	got, _, err := Resolver{
		Getenv: envLookup(map[string]string{
			"UGREEN_HOST": "nas-b", "UGREEN_USER": "admin", "UGREEN_PASSWORD": "pass",
		}),
		Dir: dir,
	}.Resolve(Flags{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got.Host != "nas-b" || got.Username != "admin" || got.Password != "pass" {
		t.Errorf("credentials = %+v, want the env values", *got)
	}
	if got.Insecure || got.Fingerprint != "" {
		t.Errorf("TLS knobs = insecure:%t fingerprint:%q, want neither inherited from nas-a", got.Insecure, got.Fingerprint)
	}
}

func TestResolveWarnsOnLooseAuthFile(t *testing.T) {
	dir := t.TempDir()
	writeAuth(t, dir, &Auth{Host: "nas", Username: "admin", Password: "pass"})
	if err := os.Chmod(filepath.Join(dir, AuthFileName), 0o644); err != nil {
		t.Fatal(err)
	}
	_, warnings, err := Resolver{Getenv: envLookup(nil), Dir: dir}.Resolve(Flags{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "group/world-readable") {
		t.Errorf("warnings = %v, want one loose-permission warning", warnings)
	}
}

func TestResolveWarnsOnLooseAuthFileEvenWithCompleteEnv(t *testing.T) {
	dir := t.TempDir()
	writeAuth(t, dir, &Auth{Host: "nas", Username: "admin", Password: "pass"})
	if err := os.Chmod(filepath.Join(dir, AuthFileName), 0o644); err != nil {
		t.Fatal(err)
	}
	_, warnings, err := Resolver{
		Getenv: envLookup(map[string]string{
			"UGREEN_HOST": "nas", "UGREEN_USER": "admin", "UGREEN_PASSWORD": "pass",
			"UGREEN_INSECURE": "true", "UGREEN_CERT_FINGERPRINT": strings.Repeat("ab", 32),
		}),
		Dir: dir,
	}.Resolve(Flags{})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "group/world-readable") {
		t.Errorf("warnings = %v, want one loose-permission warning", warnings)
	}
}

func TestSaveAuthFile(t *testing.T) {
	dir := t.TempDir()
	want := Auth{Host: "nas.local", Username: "agent", Password: "secret", Insecure: true, Fingerprint: strings.Repeat("ab", 32)}
	if err := SaveAuthFile(dir, &want); err != nil {
		t.Fatalf("SaveAuthFile: %v", err)
	}
	got, err := LoadAuthFile(dir)
	if err != nil {
		t.Fatalf("LoadAuthFile: %v", err)
	}
	if got.Version != AuthVersion {
		t.Errorf("Version = %d, want %d", got.Version, AuthVersion)
	}
	got.Version = 0
	want.Version = 0
	if *got != want {
		t.Errorf("round trip = %+v, want %+v", *got, want)
	}
	assertMode(t, filepath.Join(dir, AuthFileName), 0o600)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != AuthFileName {
		t.Errorf("config dir contains %v, want only %s (no temp files)", entryNames(entries), AuthFileName)
	}
}

func TestLoadAuthFileMissingAndCorrupt(t *testing.T) {
	dir := t.TempDir()
	got, err := LoadAuthFile(dir)
	if err != nil || got != nil {
		t.Errorf("LoadAuthFile(missing) = %v, %v; want nil, nil", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, AuthFileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAuthFile(dir); err == nil {
		t.Error("LoadAuthFile(corrupt) = nil error, want error")
	}
}

func TestLoadAuthFileNewerVersionRejected(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, AuthFileName), []byte(`{"version":99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadAuthFile(dir); err == nil {
		t.Error("LoadAuthFile(v99) = nil error, want unsupported-version error")
	}
}

func TestSaveTokenAndResolveToken(t *testing.T) {
	dir := t.TempDir()
	tok, err := NewToken()
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	if len(tok) != 64 {
		t.Errorf("token length = %d, want 64", len(tok))
	}
	if err := SaveTokenFile(dir, tok); err != nil {
		t.Fatalf("SaveTokenFile: %v", err)
	}
	assertMode(t, filepath.Join(dir, TokenFileName), 0o600)

	got, err := ResolveToken(envLookup(nil), dir)
	if err != nil || got != tok {
		t.Errorf("ResolveToken(file) = %q, %v; want %q", got, err, tok)
	}
	got, err = ResolveToken(envLookup(map[string]string{"UGREEN_MCP_TOKEN": "env-token"}), dir)
	if err != nil || got != "env-token" {
		t.Errorf("ResolveToken(env) = %q, %v; want env-token", got, err)
	}

	secret := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(secret, []byte("file-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = ResolveToken(envLookup(map[string]string{"UGREEN_MCP_TOKEN_FILE": secret}), dir)
	if err != nil || got != "file-token" {
		t.Errorf("ResolveToken(_FILE) = %q, %v; want file-token", got, err)
	}
}

func TestResolveTokenMissingAndEmpty(t *testing.T) {
	dir := t.TempDir()
	got, err := ResolveToken(envLookup(nil), dir)
	if err != nil || got != "" {
		t.Errorf("ResolveToken(missing) = %q, %v; want empty, nil", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, TokenFileName), []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveToken(envLookup(nil), dir); err == nil {
		t.Error("ResolveToken(empty) = nil error, want error")
	}
}

func TestSaveTokenRejectsEmpty(t *testing.T) {
	if err := SaveTokenFile(t.TempDir(), " \n"); err == nil {
		t.Error("SaveTokenFile(empty) = nil error, want error")
	}
}

func TestFingerprintNormalization(t *testing.T) {
	hexFP := strings.Repeat("4d", 32)
	colonFP := strings.ToUpper(strings.Join(splitPairs(hexFP), ":"))
	got, err := NormalizeFingerprint(colonFP)
	if err != nil {
		t.Fatalf("NormalizeFingerprint: %v", err)
	}
	if got != hexFP {
		t.Errorf("NormalizeFingerprint = %q, want %q", got, hexFP)
	}
	if got := FormatFingerprint(hexFP); got != colonFP {
		t.Errorf("FormatFingerprint = %q, want %q", got, colonFP)
	}
	for _, bad := range []string{"", "abcd", strings.Repeat("zz", 32)} {
		if _, err := NormalizeFingerprint(bad); err == nil {
			t.Errorf("NormalizeFingerprint(%q) = nil error, want error", bad)
		}
	}
}

func TestClientOptionsPreferFingerprint(t *testing.T) {
	fp := strings.Repeat("ab", 32)
	a := &Auth{Insecure: true, Fingerprint: fp}
	opts, err := a.ClientOptions()
	if err != nil {
		t.Fatalf("ClientOptions: %v", err)
	}
	c, err := client.New("nas.local", opts...)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if got := c.PinnedFingerprint(); got != fp {
		t.Errorf("PinnedFingerprint = %q, want %q", got, fp)
	}

	opts, err = (&Auth{}).ClientOptions()
	if err != nil || len(opts) != 0 {
		t.Errorf("ClientOptions(zero) = %v, %v; want no options", opts, err)
	}
	if _, err := (&Auth{Fingerprint: "bad"}).ClientOptions(); err == nil {
		t.Error("ClientOptions(bad fingerprint) = nil error, want error")
	}
}

func TestResolveEnvOnlyWithoutConfigDir(t *testing.T) {
	t.Setenv("UGREEN_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	if _, err := DirFor(nil); err == nil {
		t.Skip("platform resolves a config directory without HOME")
	}
	got, warnings, err := Resolver{
		Getenv: envLookup(map[string]string{
			"UGREEN_HOST": "nas", "UGREEN_USER": "admin", "UGREEN_PASSWORD": "pass",
		}),
	}.Resolve(Flags{})
	if err != nil {
		t.Fatalf("Resolve() with complete env credentials = %v, want no config dir to be non-fatal", err)
	}
	if got.Host != "nas" || got.Username != "admin" || got.Password != "pass" {
		t.Errorf("credentials = %+v, want the env values", *got)
	}
	if len(warnings) == 0 {
		t.Error("warnings = nil, want a non-fatal config-dir warning")
	}
}

func TestLoosePermissionWarningMissing(t *testing.T) {
	if got := LoosePermissionWarning(t.TempDir()); got != "" {
		t.Errorf("LoosePermissionWarning(missing) = %q, want empty", got)
	}
}

func TestDirForNilGetenv(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("UGREEN_CONFIG_DIR", dir)
	got, err := DirFor(nil)
	if err != nil {
		t.Fatalf("DirFor(nil): %v", err)
	}
	if got != dir {
		t.Errorf("DirFor(nil) = %q, want %q", got, dir)
	}
}

func boolPtr(b bool) *bool { return &b }

func splitPairs(s string) []string {
	out := make([]string, 0, len(s)/2)
	for i := 0; i < len(s); i += 2 {
		out = append(out, s[i:i+2])
	}
	return out
}

func entryNames(entries []os.DirEntry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Name()
	}
	return out
}
