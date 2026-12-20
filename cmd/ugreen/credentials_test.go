package main

// Credential-management tests (issue #82): shared precedence, secret
// files, stdin passwords, atomic writes, certificate pinning, and the MCP
// token/client-config helpers. They drive the CLI through run/runWithInput
// against the mock UGOS server.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runCLIWithInput is runCLI with an injectable stdin for --password-stdin.
func runCLIWithInput(t *testing.T, dir, input string, args ...string) (string, string, int) {
	t.Helper()
	t.Setenv("UGREEN_CONFIG_DIR", dir)
	var out, errOut bytes.Buffer
	code := runWithInput(args, strings.NewReader(input), &out, &errOut)
	return out.String(), errOut.String(), code
}

func TestLoginPasswordStdin(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	_, stderr, code := runCLIWithInput(t, dir, testPassword+"\n", "auth", "login",
		"--password-stdin", "--host", s.URL(), "--user", testUser, "--insecure")
	if code != 0 {
		t.Fatalf("login --password-stdin exit code = %d, stderr = %q", code, stderr)
	}
	auth, err := loadAuthFile(dir)
	if err != nil || auth == nil {
		t.Fatalf("loadAuthFile: %v, %v", auth, err)
	}
	if auth.Password != testPassword {
		t.Errorf("persisted password = %q, want the stdin value", auth.Password)
	}
}

func TestLoginPasswordStdinRejectsEmptyAndCombinedPassword(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	_, stderr, code := runCLIWithInput(t, dir, "\n", "auth", "login",
		"--password-stdin", "--host", s.URL(), "--user", testUser, "--insecure")
	if code == 0 {
		t.Fatal("empty --password-stdin exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr, "empty password") {
		t.Errorf("stderr = %q, want empty-password error", stderr)
	}

	_, stderr, code = runCLIWithInput(t, dir, testPassword, "auth", "login",
		"--password-stdin", "--password", testPassword, "--host", s.URL(), "--user", testUser)
	if code == 0 {
		t.Fatal("--password with --password-stdin exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr, "cannot combine") {
		t.Errorf("stderr = %q, want a conflict error", stderr)
	}
}

func TestLoginUsesPasswordFile(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()
	path := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(path, []byte(testPassword+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UGREEN_PASSWORD", "")
	t.Setenv("UGREEN_PASSWORD_FILE", path)

	_, stderr, code := runCLI(t, dir, "auth", "login",
		"--host", s.URL(), "--user", testUser, "--insecure")
	if code != 0 {
		t.Fatalf("login with UGREEN_PASSWORD_FILE exit code = %d, stderr = %q", code, stderr)
	}
	auth, err := loadAuthFile(dir)
	if err != nil || auth == nil {
		t.Fatalf("loadAuthFile: %v, %v", auth, err)
	}
	if auth.Password != testPassword {
		t.Errorf("persisted password = %q, want the file value", auth.Password)
	}
}

func TestLoginPinRecordsAndReusesFingerprint(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	stdout, stderr, code := runCLI(t, dir, "auth", "login", "--pin",
		"--host", s.URL(), "--user", testUser, "--password", testPassword)
	if code != 0 {
		t.Fatalf("login --pin exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "certificate fingerprint") {
		t.Errorf("stdout = %q, want the recorded fingerprint", stdout)
	}
	auth, err := loadAuthFile(dir)
	if err != nil || auth == nil {
		t.Fatalf("loadAuthFile: %v, %v", auth, err)
	}
	if auth.Fingerprint == "" {
		t.Fatal("auth.json fingerprint is empty after --pin")
	}
	if auth.Insecure {
		t.Error("auth.json insecure = true after --pin, want false: the pin replaces insecure")
	}

	// A later command reuses the pin without --insecure.
	stdout, stderr, code = runCLI(t, dir, "auth", "status")
	if code != 0 {
		t.Fatalf("status with pinned certificate exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "logged in: yes") {
		t.Errorf("stdout = %q, want logged in", stdout)
	}
}

func TestLoginPinRejectsDryRun(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()
	_, stderr, code := runCLI(t, dir, "auth", "login", "--pin", "--dry-run",
		"--host", s.URL(), "--user", testUser, "--password", testPassword)
	if code == 0 {
		t.Fatal("login --pin --dry-run exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr, "--pin needs a connection") {
		t.Errorf("stderr = %q, want the dry-run/pin conflict", stderr)
	}
}

func TestLoginPinVerifiesExistingFingerprint(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()
	if _, stderr, code := runCLI(t, dir, "auth", "login", "--pin",
		"--host", s.URL(), "--user", testUser, "--password", testPassword); code != 0 {
		t.Fatalf("login --pin failed: %s", stderr)
	}
	auth, err := loadAuthFile(dir)
	if err != nil || auth == nil {
		t.Fatalf("loadAuthFile: %v, %v", auth, err)
	}
	auth.Fingerprint = strings.Repeat("00", 32)
	if err := saveAuthFile(dir, auth); err != nil {
		t.Fatal(err)
	}
	// --pin is trust-on-first-use, not trust-on-every-use: an existing pin
	// is verified, not silently replaced.
	_, stderr, code := runCLI(t, dir, "auth", "login", "--pin",
		"--host", s.URL(), "--user", testUser, "--password", testPassword)
	if code == 0 {
		t.Fatal("login --pin with a mismatched existing pin exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "fingerprint mismatch") {
		t.Errorf("stderr = %q, want a fingerprint-mismatch error", stderr)
	}
}

func TestDryRunDoesNotLeakPassword(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()
	stdout, stderr, code := runCLIWithInput(t, dir, testPassword+"\n", "auth", "login",
		"--dry-run", "--password-stdin", "--host", s.URL(), "--user", testUser, "--insecure")
	if code != 0 {
		t.Fatalf("login --dry-run --password-stdin exit code = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stdout+stderr, testPassword) {
		t.Errorf("dry-run output leaked the password: %q", stdout+stderr)
	}
	if !strings.Contains(stdout, "<sealed-on-send>") {
		t.Errorf("stdout = %q, want the sealed-password placeholder", stdout)
	}
}

func TestCertFingerprintEnvPinsWithoutInsecure(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	if _, stderr, code := runCLI(t, dir, "auth", "login", "--pin",
		"--host", s.URL(), "--user", testUser, "--password", testPassword); code != 0 {
		t.Fatalf("login --pin failed: %s", stderr)
	}
	auth, err := loadAuthFile(dir)
	if err != nil || auth == nil {
		t.Fatalf("loadAuthFile: %v, %v", auth, err)
	}
	fp := auth.Fingerprint
	// Drop the persisted fingerprint and insecure: only the environment
	// supplies the pin now.
	auth.Fingerprint = ""
	auth.Insecure = false
	if err := saveAuthFile(dir, auth); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UGREEN_CERT_FINGERPRINT", fp)

	if _, stderr, code := runCLI(t, dir, "auth", "status"); code != 0 {
		t.Fatalf("status with UGREEN_CERT_FINGERPRINT exit code = %d, stderr = %q", code, stderr)
	}
}

func TestFingerprintMismatchDoesNotFallBackToInsecure(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()
	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	t.Setenv("UGREEN_CERT_FINGERPRINT", strings.Repeat("00", 32))

	_, stderr, code := runCLI(t, dir, "auth", "status")
	if code == 0 {
		t.Fatal("status with a mismatched pin exit code = 0, want a TLS failure")
	}
	if !strings.Contains(stderr, "fingerprint mismatch") {
		t.Errorf("stderr = %q, want a fingerprint-mismatch error", stderr)
	}
}

func TestLooseAuthFileWarnsButWorks(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()
	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	if err := os.Chmod(filepath.Join(dir, authFileName), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, code := runCLI(t, dir, "auth", "status")
	if code != 0 {
		t.Fatalf("status exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "group/world-readable") {
		t.Errorf("stderr = %q, want a loose-permissions warning", stderr)
	}
}

func TestWarningsDoNotLeakSecrets(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()
	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	if err := os.Chmod(filepath.Join(dir, authFileName), 0o644); err != nil {
		t.Fatal(err)
	}
	sess, err := loadSessionFile(dir)
	if err != nil || sess == nil {
		t.Fatalf("loadSessionFile: %v, %v", sess, err)
	}
	_, stderr, code := runCLI(t, dir, "auth", "status")
	if code != 0 {
		t.Fatalf("status exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "group/world-readable") {
		t.Fatalf("stderr = %q, want a warning to inspect for secrets", stderr)
	}
	for name, secret := range map[string]string{"password": testPassword, "session token": sess.Token} {
		if strings.Contains(stderr, secret) {
			t.Errorf("stderr leaked the %s: %q", name, stderr)
		}
	}
}

func TestMCPTokenWrite(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runCLI(t, dir, "mcp", "token", "--write")
	if code != 0 {
		t.Fatalf("mcp token --write exit code = %d, stderr = %q", code, stderr)
	}
	token := strings.TrimSpace(stdout)
	if len(token) != 64 {
		t.Fatalf("token = %q, want 64 hex chars", token)
	}
	assertMode(t, filepath.Join(dir, "mcp-token"), 0o600)
	b, err := os.ReadFile(filepath.Join(dir, "mcp-token"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(b)) != token {
		t.Errorf("mcp-token = %q, want the printed token %q", b, token)
	}

	// Without --write the command refuses instead of printing a token that
	// cannot be recovered.
	dir2 := t.TempDir()
	_, stderr, code = runCLI(t, dir2, "mcp", "token")
	if code == 0 {
		t.Fatal("mcp token without --write exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr, "--write") {
		t.Errorf("stderr = %q, want a --write hint", stderr)
	}
	if _, err := os.Stat(filepath.Join(dir2, "mcp-token")); !os.IsNotExist(err) {
		t.Error("mcp token without --write wrote mcp-token")
	}
}

func TestMCPConfig(t *testing.T) {
	dir := t.TempDir()
	stdout, stderr, code := runCLI(t, dir, "mcp", "token", "--write")
	if code != 0 {
		t.Fatalf("mcp token --write failed: %s", stderr)
	}
	token := strings.TrimSpace(stdout)

	tests := []struct {
		client string
		wants  []string
	}{
		{"opencode", []string{`"type": "remote"`, `"url": "http://127.0.0.1:9000/"`, "Bearer " + token}},
		{"claude", []string{"claude mcp add --transport http ugreen", "http://127.0.0.1:9000/", "Bearer " + token}},
		{"codex", []string{"[mcp_servers.ugreen]", "http://127.0.0.1:9000/", "Bearer " + token}},
	}
	for _, tt := range tests {
		t.Run(tt.client, func(t *testing.T) {
			stdout, stderr, code := runCLI(t, dir, "mcp", "config", "--client", tt.client, "--addr", "127.0.0.1:9000")
			if code != 0 {
				t.Fatalf("mcp config --client %s exit code = %d, stderr = %q", tt.client, code, stderr)
			}
			for _, want := range tt.wants {
				if !strings.Contains(stdout, want) {
					t.Errorf("output missing %q:\n%s", want, stdout)
				}
			}
		})
	}

	t.Run("unknown client", func(t *testing.T) {
		_, stderr, code := runCLI(t, dir, "mcp", "config", "--client", "vim")
		if code == 0 {
			t.Fatal("unknown client exit code = 0, want non-zero")
		}
		if !strings.Contains(stderr, "unknown MCP client") {
			t.Errorf("stderr = %q, want unknown-client error", stderr)
		}
	})

	t.Run("missing token", func(t *testing.T) {
		_, stderr, code := runCLI(t, t.TempDir(), "mcp", "config", "--client", "opencode")
		if code == 0 {
			t.Fatal("missing token exit code = 0, want non-zero")
		}
		if !strings.Contains(stderr, "no MCP token") {
			t.Errorf("stderr = %q, want missing-token error", stderr)
		}
	})
}

func TestMCPConfigEnvTokenWithoutConfigDir(t *testing.T) {
	t.Setenv("UGREEN_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("UGREEN_MCP_TOKEN", "env-token")
	t.Setenv("UGREEN_MCP_TOKEN_FILE", "")
	if _, err := configDir(); err == nil {
		t.Skip("platform resolves a config directory without HOME")
	}
	var out, errOut bytes.Buffer
	code := runWithInput(
		[]string{"mcp", "config", "--client", "claude", "--addr", "127.0.0.1:9000"},
		strings.NewReader(""), &out, &errOut,
	)
	if code != 0 {
		t.Fatalf("mcp config with env token exit code = %d, stderr = %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Bearer env-token") {
		t.Errorf("output = %q, want the env token in the registration", out.String())
	}
}

func TestMCPEndpoint(t *testing.T) {
	tests := []struct {
		addr string
		want string
	}{
		{"", "http://localhost:8080/"},
		{":8080", "http://localhost:8080/"},
		{"0.0.0.0:9000", "http://localhost:9000/"},
		{"127.0.0.1:9000", "http://127.0.0.1:9000/"},
		{"[::1]:9000", "http://[::1]:9000/"},
	}
	for _, tt := range tests {
		got, err := mcpEndpoint(tt.addr)
		if err != nil {
			t.Errorf("mcpEndpoint(%q): %v", tt.addr, err)
			continue
		}
		if got != tt.want {
			t.Errorf("mcpEndpoint(%q) = %q, want %q", tt.addr, got, tt.want)
		}
	}
	if _, err := mcpEndpoint("nonsense"); err == nil {
		t.Error("mcpEndpoint(nonsense) = nil error, want error")
	}
}
