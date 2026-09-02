package main

// CLI auth-command tests (issue #9), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They drive the CLI
// through run() with UGREEN_CONFIG_DIR pointed at a temp dir and assert
// external behavior: exit codes, stdout/stderr, and the persisted
// auth.json / session.json files.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

// runCLI executes the CLI with args in the given config dir, returning
// stdout, stderr, and the exit code.
func runCLI(t *testing.T, dir string, args ...string) (string, string, int) {
	t.Helper()
	t.Setenv("UGREEN_CONFIG_DIR", dir)
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return out.String(), errOut.String(), code
}

// newMock starts a mock UGOS server with the test account registered.
func newMock(t *testing.T) *mockugos.Server {
	t.Helper()
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	return s
}

// loginArgs are the flags that point the CLI at the mock.
func loginArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--user", testUser, "--password", testPassword, "--insecure"}
}

func TestLoginWritesCache(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	stdout, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...)
	if code != 0 {
		t.Fatalf("login exit code = %d, stderr = %q", code, stderr)
	}
	if want := "logged in as agent on " + s.URL(); stdout != want+"\n" {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	// Credentials and session are persisted, both chmod 600.
	auth, err := loadAuthFile(dir)
	if err != nil {
		t.Fatalf("loadAuthFile: %v", err)
	}
	if auth == nil || auth.Host != s.URL() || auth.Username != testUser || auth.Password != testPassword || !auth.Insecure {
		t.Errorf("auth.json = %+v, want host/user/password/insecure", auth)
	}
	assertMode(t, filepath.Join(dir, authFileName), 0o600)
	sess, err := loadSessionFile(dir)
	if err != nil {
		t.Fatalf("loadSessionFile: %v", err)
	}
	if sess == nil || sess.Token == "" {
		t.Error("session.json missing or token empty")
	}
	assertMode(t, filepath.Join(dir, sessionFileName), 0o600)
	if got := s.LoginCount(); got != 1 {
		t.Errorf("LoginCount = %d, want 1", got)
	}
}

func TestLoginJSONOutput(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "auth", "login"}, loginArgs(s)...)...)
	if code != 0 {
		t.Fatalf("login exit code = %d, stderr = %q", code, stderr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got["host"] != s.URL() || got["username"] != testUser {
		t.Errorf("json output = %v, want host %q and username %q", got, s.URL(), testUser)
	}
	if _, hasToken := got["session"]; hasToken {
		t.Error("json output leaks the session")
	}
}

func TestLoginDryRun(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	stdout, stderr, code := runCLI(t, dir, append([]string{"auth", "login", "--dry-run"}, loginArgs(s)...)...)
	if code != 0 {
		t.Fatalf("login --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	// The handshake is two requests; both are previewed, and the sealed
	// password is shown as a placeholder.
	for _, want := range []string{
		"POST /v1/verify/check",
		`"username": "agent"`,
		"POST /v1/verify/login",
		`"password": "<sealed-on-send>"`,
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q (got %q)", want, stdout)
		}
	}
	if got := s.RequestCount(); got != 0 {
		t.Errorf("RequestCount = %d, want 0 (dry-run must not send)", got)
	}
	if _, err := os.Stat(filepath.Join(dir, authFileName)); !os.IsNotExist(err) {
		t.Error("dry-run wrote auth.json")
	}
	if _, err := os.Stat(filepath.Join(dir, sessionFileName)); !os.IsNotExist(err) {
		t.Error("dry-run wrote session.json")
	}
}

func TestLoginDryRunJSON(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "auth", "login", "--dry-run"}, loginArgs(s)...)...)
	if code != 0 {
		t.Fatalf("login --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	// The preview is a stream of one object per request.
	dec := json.NewDecoder(strings.NewReader(stdout))
	var got []map[string]any
	for {
		var obj map[string]any
		err := dec.Decode(&obj)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("stdout is not a JSON stream: %v (%q)", err, stdout)
		}
		got = append(got, obj)
	}
	if len(got) != 2 {
		t.Fatalf("preview has %d requests, want 2", len(got))
	}
	if got[0]["method"] != "POST" || got[0]["path"] != "/v1/verify/check" {
		t.Errorf("first preview = %v, want the check request", got[0])
	}
	if got[1]["method"] != "POST" || got[1]["path"] != "/v1/verify/login" {
		t.Errorf("second preview = %v, want the login request", got[1])
	}
	if got := s.RequestCount(); got != 0 {
		t.Errorf("RequestCount = %d, want 0 (dry-run must not send)", got)
	}
}

func TestLoginBadCredentials(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	args := []string{"auth", "login", "--host", s.URL(), "--user", testUser, "--password", "wrong", "--insecure"}
	_, stderr, code := runCLI(t, dir, args...)
	if code == 0 {
		t.Fatal("login with bad credentials exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr, "error 1003 (bad credentials)") {
		t.Errorf("stderr = %q, want decorated 1003 error", stderr)
	}
	// The re-login hint is for missing/expired sessions (1010/1024); bad
	// credentials cannot be repaired by re-logging in.
	if strings.Contains(stderr, "ugreen auth login") {
		t.Errorf("stderr = %q, want no re-login hint for 1003", stderr)
	}
	// A failed login persists nothing.
	if _, err := os.Stat(filepath.Join(dir, authFileName)); !os.IsNotExist(err) {
		t.Error("failed login wrote auth.json")
	}
	if _, err := os.Stat(filepath.Join(dir, sessionFileName)); !os.IsNotExist(err) {
		t.Error("failed login wrote session.json")
	}
}

func TestStatusUsesCachedSession(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	// No flags: credentials and session come from the cache, and the
	// cached session is used — no re-login.
	stdout, stderr, code := runCLI(t, dir, "auth", "status")
	if code != 0 {
		t.Fatalf("status exit code = %d, stderr = %q", code, stderr)
	}
	if want := "logged in: yes (agent)"; stdout != want+"\n" {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if got := s.LoginCount(); got != 1 {
		t.Errorf("LoginCount = %d, want 1 (status must reuse the cached session)", got)
	}
}

func TestStatusJSONOutput(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	stdout, stderr, code := runCLI(t, dir, "-o", "json", "auth", "status")
	if code != 0 {
		t.Fatalf("status exit code = %d, stderr = %q", code, stderr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got["logged_in"] != true || got["username"] != testUser || got["host"] != s.URL() {
		t.Errorf("json output = %v, want logged_in=true, username, host", got)
	}
}

func TestStatusNotLoggedIn(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	// Drop the cached session: status must report logged out without
	// re-logging in (IsLoggedIn is a check, not a recovery).
	if err := os.Remove(filepath.Join(dir, sessionFileName)); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runCLI(t, dir, "auth", "status")
	if code != 0 {
		t.Fatalf("status exit code = %d, stderr = %q", code, stderr)
	}
	if want := "logged in: no"; stdout != want+"\n" {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if got := s.LoginCount(); got != 1 {
		t.Errorf("LoginCount = %d, want 1 (status must not re-login)", got)
	}
}

func TestLogoutClearsSession(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	stdout, stderr, code := runCLI(t, dir, "auth", "logout")
	if code != 0 {
		t.Fatalf("logout exit code = %d, stderr = %q", code, stderr)
	}
	if want := "logged out"; stdout != want+"\n" {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if _, err := os.Stat(filepath.Join(dir, sessionFileName)); !os.IsNotExist(err) {
		t.Error("session.json still exists after logout")
	}
	// Credentials stay: the next login can reuse them.
	if _, err := os.Stat(filepath.Join(dir, authFileName)); err != nil {
		t.Errorf("auth.json removed by logout: %v", err)
	}
	if got := s.LoginCount(); got != 1 {
		t.Errorf("LoginCount = %d, want 1 (logout must not re-login)", got)
	}
}

func TestLogoutReauthOnExpiry(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	s.ExpireSessions()

	// The cached session expired server-side: logout re-logs in (re-login
	// on expiry, issue #9) and then ends the session.
	stdout, stderr, code := runCLI(t, dir, "auth", "logout")
	if code != 0 {
		t.Fatalf("logout exit code = %d, stderr = %q", code, stderr)
	}
	if want := "logged out"; stdout != want+"\n" {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one re-login)", got)
	}
	if _, err := os.Stat(filepath.Join(dir, sessionFileName)); !os.IsNotExist(err) {
		t.Error("session.json still exists after logout")
	}
}

func TestLogoutNoSession(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	// Credentials without a session: logout reports already logged out
	// (1010 token empty) and sends nothing.
	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	if err := os.Remove(filepath.Join(dir, sessionFileName)); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code := runCLI(t, dir, "auth", "logout")
	if code != 0 {
		t.Fatalf("logout exit code = %d, stderr = %q", code, stderr)
	}
	if want := "logged out"; stdout != want+"\n" {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if got := s.LoginCount(); got != 1 {
		t.Errorf("LoginCount = %d, want 1 (no re-login without a session)", got)
	}
}

func TestLogoutDryRun(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	stdout, stderr, code := runCLI(t, dir, "auth", "logout", "--dry-run")
	if code != 0 {
		t.Fatalf("logout --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if want := "PUT /v1/verify/logout\n"; stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
	if got := s.RequestCount(); got != 0 {
		t.Errorf("RequestCount = %d, want 0 (dry-run must not send)", got)
	}
}

func TestStatusRejectsDryRun(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	// --dry-run applies to mutating commands; status is a read-only check.
	_, stderr, code := runCLI(t, dir, "auth", "status", "--dry-run")
	if code == 0 {
		t.Fatal("status --dry-run exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want dry-run rejection", stderr)
	}
	// Only the login handshake (check + login) was sent; the rejected
	// status --dry-run added nothing.
	if got := s.RequestCount(); got != 2 {
		t.Errorf("RequestCount = %d, want 2 (login handshake only)", got)
	}
}

func TestRunWithReauthRefreshesCache(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	old, err := loadSessionFile(dir)
	if err != nil || old == nil {
		t.Fatalf("loadSessionFile: %v, %v", old, err)
	}
	s.ExpireSessions()

	// The re-login path (runWithReauth) must refresh the cache: after an
	// expired session is re-established, session.json holds the fresh
	// token, not the dead one.
	a := &app{out: io.Discard}
	c, creds, err := a.clientWithSession()
	if err != nil {
		t.Fatalf("clientWithSession: %v", err)
	}
	if err := a.runWithReauth(context.Background(), c, creds, func() error {
		return c.Logout(context.Background())
	}); err != nil {
		t.Fatalf("runWithReauth: %v", err)
	}
	fresh, err := loadSessionFile(dir)
	if err != nil || fresh == nil {
		t.Fatalf("loadSessionFile after re-auth: %v, %v", fresh, err)
	}
	if fresh.Token == old.Token {
		t.Error("session cache not refreshed after re-login")
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one re-login)", got)
	}
}

func TestInsecureExplicitFalseOverridesPersisted(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	// Persist insecure:true via login --insecure.
	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	// An explicit --insecure=false must NOT inherit the persisted value:
	// TLS verification is back on, and the mock's self-signed certificate
	// is rejected.
	_, stderr, code := runCLI(t, dir, "auth", "status", "--insecure=false")
	if code == 0 {
		t.Fatal("status --insecure=false exit code = 0, want TLS verification failure")
	}
	if !strings.Contains(stderr, "certificate") {
		t.Errorf("stderr = %q, want a certificate verification error", stderr)
	}
}

func TestUnknownOutputFormat(t *testing.T) {
	s := newMock(t)
	dir := t.TempDir()

	if _, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...); code != 0 {
		t.Fatalf("login failed: %s", stderr)
	}
	_, stderr, code := runCLI(t, dir, "-o", "yaml", "auth", "status")
	if code == 0 {
		t.Fatal("unknown output format exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr, "unknown output format") {
		t.Errorf("stderr = %q, want unknown-output-format error", stderr)
	}
}
