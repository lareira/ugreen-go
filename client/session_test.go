package client_test

// Session restore tests (issue #9): RestoreSession installs a cached
// session with credentials for the automatic re-auth, Session returns an
// independent copy, and CodeName decorates error codes. Run against the
// mock UGOS server, the single test seam of the SDK (docs/testing.md).

import (
	"context"
	"errors"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestRestoreSession(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)

	// Log in with one client, then restore the session into a fresh one —
	// the CLI's session-cache flow (issue #9).
	first := newTestClient(t, s)
	sess, err := first.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	c := newTestClient(t, s)
	if err := c.RestoreSession(sess, "admin", "hunter2"); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	// A protected request must carry a valid seal: the mock's requireAuth
	// decrypts x-ugreen-token with its private key.
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err != nil {
		t.Fatalf("Get with restored session: %v", err)
	}
	if got := s.LoginCount(); got != 1 {
		t.Errorf("LoginCount = %d, want 1 (restore must not log in)", got)
	}
}

func TestRestoreSessionReauthOnExpiry(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)

	first := newTestClient(t, s)
	sess, err := first.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()

	// A restored session that expired server-side recovers via the
	// automatic re-auth, exactly like a session from Login.
	c := newTestClient(t, s)
	if err := c.RestoreSession(sess, "admin", "hunter2"); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err != nil {
		t.Fatalf("Get after expiry: %v", err)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one re-login)", got)
	}
}

func TestRestoreSessionInvalid(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)

	if err := c.RestoreSession(nil, "admin", "hunter2"); err == nil {
		t.Error("RestoreSession(nil) = nil, want error")
	}
	if err := c.RestoreSession(&client.Session{}, "admin", "hunter2"); err == nil {
		t.Error("RestoreSession(empty) = nil, want error")
	}
	if err := c.RestoreSession(&client.Session{Token: "t", TokenID: "i", PublicKey: "not a key"}, "admin", "hunter2"); err == nil {
		t.Error("RestoreSession(bad public key) = nil, want error")
	}
}

// TestLoginCapturesSystemVersion pins the version-contract feed (issue
// #12): the login response carries the NAS's UGOS version, and the
// session keeps it for system.CheckVersion. A session without the field
// (e.g. an older session.json) still restores — the field is optional.
func TestLoginCapturesSystemVersion(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	sess, err := c.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if sess.SystemVersion != "1.17.0.0095" {
		t.Errorf("SystemVersion = %q, want 1.17.0.0095", sess.SystemVersion)
	}
	if got := c.Session().SystemVersion; got != sess.SystemVersion {
		t.Errorf("Session().SystemVersion = %q, want %q", got, sess.SystemVersion)
	}

	legacy := &client.Session{Token: sess.Token, TokenID: sess.TokenID, PublicKey: sess.PublicKey, AuthType: sess.AuthType}
	fresh := newTestClient(t, s)
	if err := fresh.RestoreSession(legacy, "admin", "hunter2"); err != nil {
		t.Fatalf("RestoreSession(legacy): %v", err)
	}
	if got := fresh.Session().SystemVersion; got != "" {
		t.Errorf("restored SystemVersion = %q, want empty", got)
	}
}

func TestSessionGetter(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	if got := c.Session(); got != nil {
		t.Errorf("Session() before login = %v, want nil", got)
	}
	sess, err := c.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	got := c.Session()
	if got == nil {
		t.Fatal("Session() after login = nil")
	}
	if *got != *sess {
		t.Errorf("Session() = %+v, want %+v", got, sess)
	}
	// The returned copy is independent: mutating it must not corrupt the
	// client's internal state.
	got.Token = "tampered"
	if c.Session().Token != sess.Token {
		t.Error("mutating the returned Session corrupted the client")
	}
	if err := c.Logout(context.Background()); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if got := c.Session(); got != nil {
		t.Errorf("Session() after logout = %v, want nil", got)
	}
}

func TestCodeName(t *testing.T) {
	cases := []struct {
		code int
		want string
	}{
		{client.CodeBadCredentials, "bad credentials"},
		{client.CodeTokenEmpty, "token empty"},
		{client.CodeAuthExpired, "auth expired"},
		{client.CodeNotFound, "not found"},
		{client.CodeValidation, "parameter error"},
		{client.CodeTaskFailed, "task failed"},
		{0, ""},
		{7777, ""},
	}
	for _, tc := range cases {
		if got := client.CodeName(tc.code); got != tc.want {
			t.Errorf("CodeName(%d) = %q, want %q", tc.code, got, tc.want)
		}
	}
}

func TestErrorString(t *testing.T) {
	ugosErr := &client.Error{Code: client.CodeAuthExpired, Msg: "Login has expired, please login again!", Debug: "token format is invalid"}
	if got, want := client.ErrorString(ugosErr), "error 1024 (auth expired): Login has expired, please login again! (debug: token format is invalid)"; got != want {
		t.Errorf("ErrorString(UGOS error) = %q, want %q", got, want)
	}
	if got, want := client.ErrorString(&client.Error{Code: 7777, Msg: "mystery"}), "error 7777: mystery"; got != want {
		t.Errorf("ErrorString(unknown code) = %q, want %q", got, want)
	}
	if got, want := client.ErrorString(errors.New("boom")), "boom"; got != want {
		t.Errorf("ErrorString(non-UGOS error) = %q, want %q", got, want)
	}
}

func TestIsAuthExpired(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()
	// IsLoggedIn surfaces the expired session as (false, nil), so build
	// the error through a raw request instead: Logout does not re-auth
	// (the carve-out) and returns the 1024 error.
	err := c.Logout(context.Background())
	if err == nil {
		t.Fatal("Logout after expiry = nil, want 1024")
	}
	if !client.IsAuthExpired(err) {
		t.Errorf("IsAuthExpired(%v) = false, want true", err)
	}
	if client.IsAuthExpired(errors.New("boom")) {
		t.Error("IsAuthExpired(non-UGOS error) = true, want false")
	}
}
