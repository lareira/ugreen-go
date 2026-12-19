package client_test

// Auth tests for the client package's login handshake and per-request token
// sealing (issue #5), run against the mock UGOS server — the single test
// seam of the SDK (docs/testing.md). The mock validates the seal internally
// (requireAuth decrypts x-ugreen-token with its private key), so a request
// reaching a protected route proves the client sealed with the right key.

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
)

// echoOK registers a protected route that responds with {"ok": true}.
func echoOK(s *mockugos.Server) {
	s.Handle("/test/echo", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"ok": true})
	})
}

func TestLogin(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	sess, err := c.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if sess.Token == "" {
		t.Error("Token empty")
	}
	// The spec (docs/api.md) pins token_id as the 32-hex MD5 of the token.
	sum := md5.Sum([]byte(sess.Token))
	if want := hex.EncodeToString(sum[:]); sess.TokenID != want {
		t.Errorf("TokenID = %q, want md5 hex of token (%q)", sess.TokenID, want)
	}
	if sess.PublicKey == "" {
		t.Error("PublicKey empty")
	}
	if sess.AuthType != "header" {
		t.Errorf("AuthType = %q, want header", sess.AuthType)
	}
}

func TestLoginBadCredentials(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	_, err := c.Login(context.Background(), "admin", "wrong-password")
	if err == nil {
		t.Fatal("Login: want error, got nil")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeBadCredentials {
		t.Errorf("Code = %d, want %d (bad credentials)", ugosErr.Code, client.CodeBadCredentials)
	}
}

func TestLoginUnsupportedAuthType(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.SetAuthType("cookie")
	c := newTestClient(t, s)

	// The client only speaks header auth; a different auth type must fail
	// loudly instead of silently sending headers the server ignores.
	_, err := c.Login(context.Background(), "admin", "hunter2")
	if err == nil {
		t.Fatal("Login: want error, got nil")
	}
	if !strings.Contains(err.Error(), "unsupported auth type") {
		t.Errorf("error = %q, want unsupported auth type", err)
	}
}

func TestLoginReturnsIndependentSession(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	sess, err := c.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	// Mutating the returned session must not corrupt the client's internal
	// copy: the next request still seals with the real token and token_id.
	sess.Token = ""
	sess.TokenID = ""
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err != nil {
		t.Fatalf("Get after mutating returned session: %v", err)
	}
}

func TestFailedLoginWithoutSession(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "wrong-password"); err == nil {
		t.Fatal("Login: want error, got nil")
	}
	// A failed login must not leave a session behind: the next request
	// still goes out unsealed.
	err := c.Get(context.Background(), "/v1/test/echo", nil, nil)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeTokenEmpty {
		t.Errorf("Code = %d, want %d (token empty)", ugosErr.Code, client.CodeTokenEmpty)
	}
}

func TestFailedReloginKeepsSession(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	// A failed re-login must not destroy the working session.
	if _, err := c.Login(context.Background(), "admin", "wrong-password"); err == nil {
		t.Fatal("second Login: want error, got nil")
	}
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err != nil {
		t.Fatalf("Get after failed re-login: %v", err)
	}
}

func TestAuthenticatedRequest(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	// The route is protected: reaching it proves the sealed token passed
	// the mock's auth validation.
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err != nil {
		t.Fatalf("Get: %v", err)
	}
}

func TestSealedHeaders(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	var tokens, keys []string
	s.Handle("/test/seal", func(w http.ResponseWriter, r *http.Request) {
		tokens = append(tokens, r.Header.Get("x-ugreen-token"))
		keys = append(keys, r.Header.Get("x-ugreen-security-key"))
		s.Success(w, map[string]any{"ok": true})
	})
	c := newTestClient(t, s)

	sess, err := c.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := c.Get(context.Background(), "/v1/test/seal", nil, nil); err != nil {
			t.Fatalf("Get %d: %v", i, err)
		}
	}
	if len(tokens) != 2 || len(keys) != 2 {
		t.Fatalf("captured %d tokens / %d keys, want 2/2", len(tokens), len(keys))
	}
	for i, key := range keys {
		if key != sess.TokenID {
			t.Errorf("security-key %d = %q, want %q", i, key, sess.TokenID)
		}
	}
	// PKCS1v1.5 is randomized: every request must carry a fresh seal.
	if tokens[0] == tokens[1] {
		t.Error("x-ugreen-token identical across requests, want a fresh seal per request")
	}
}

func TestRequestWithoutLogin(t *testing.T) {
	s := mockugos.New(t)
	echoOK(s)
	c := newTestClient(t, s)

	err := c.Get(context.Background(), "/v1/test/echo", nil, nil)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeTokenEmpty {
		t.Errorf("Code = %d, want %d (token empty)", ugosErr.Code, client.CodeTokenEmpty)
	}
}

func TestLogoutExpiredSession(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()

	// Logout does not re-authenticate (issue #6 re-auth is for operations
	// via Do): an expired session surfaces the raw 1024.
	err := c.Logout(context.Background())
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeAuthExpired {
		t.Errorf("Code = %d, want %d (auth expired)", ugosErr.Code, client.CodeAuthExpired)
	}
}

func TestRelogin(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	var keys []string
	s.Handle("/test/seal", func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("x-ugreen-security-key"))
		s.Success(w, map[string]any{"ok": true})
	})
	c := newTestClient(t, s)

	first, err := c.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("first Login: %v", err)
	}
	second, err := c.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("second Login: %v", err)
	}
	// Each login issues a fresh session on the server.
	if first.TokenID == second.TokenID {
		t.Error("re-login returned the same token_id, want a fresh session")
	}
	// Subsequent requests seal with the new session.
	if err := c.Get(context.Background(), "/v1/test/seal", nil, nil); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(keys) != 1 || keys[0] != second.TokenID {
		t.Errorf("security-key = %v, want [%q]", keys, second.TokenID)
	}
}

func TestLogout(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if err := c.Logout(context.Background()); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	// The session is cleared: the next request goes out unsealed and the
	// mock rejects it with 1010 (token empty).
	err := c.Get(context.Background(), "/v1/test/echo", nil, nil)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeTokenEmpty {
		t.Errorf("Code = %d, want %d (token empty)", ugosErr.Code, client.CodeTokenEmpty)
	}
}

func TestLogoutWithoutSession(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)

	err := c.Logout(context.Background())
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeTokenEmpty {
		t.Errorf("Code = %d, want %d (token empty)", ugosErr.Code, client.CodeTokenEmpty)
	}
}

func TestLogoutFailureKeepsSession(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.SetLogoutError(500, "internal error")
	err := c.Logout(context.Background())
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != 500 {
		t.Errorf("Code = %d, want 500", ugosErr.Code)
	}
	// A failed logout must not destroy the working session.
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err != nil {
		t.Fatalf("Get after failed logout: %v", err)
	}
}

func TestIsLoggedIn(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	ok, err := c.IsLoggedIn(context.Background())
	if err != nil {
		t.Fatalf("IsLoggedIn: %v", err)
	}
	if !ok {
		t.Error("IsLoggedIn = false, want true for a valid session")
	}
}

func TestIsLoggedInExpired(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()
	ok, err := c.IsLoggedIn(context.Background())
	if err != nil {
		t.Fatalf("IsLoggedIn: %v", err)
	}
	if ok {
		t.Error("IsLoggedIn = true, want false for an expired session")
	}
	// The expired session is kept: the next request re-seals with the
	// revoked token, hits 1024, and recovers via the automatic re-auth.
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err != nil {
		t.Fatalf("Get after IsLoggedIn: %v", err)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one re-login)", got)
	}
}

func TestIsLoggedInWithoutSession(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)

	ok, err := c.IsLoggedIn(context.Background())
	if err != nil {
		t.Fatalf("IsLoggedIn: %v", err)
	}
	if ok {
		t.Error("IsLoggedIn = true, want false without a session")
	}
}

func TestIsLoggedInError(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.SetIsLoginError(500, "internal error")
	_, err := c.IsLoggedIn(context.Background())
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != 500 {
		t.Errorf("Code = %d, want 500", ugosErr.Code)
	}
	if ugosErr.Msg != "internal error" {
		t.Errorf("Msg = %q, want internal error", ugosErr.Msg)
	}
}

func TestSealCurrentPassword(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	sealed, err := c.SealCurrentPassword(context.Background())
	if err != nil {
		t.Fatalf("SealCurrentPassword: %v", err)
	}
	if sealed == "" {
		t.Error("sealed password is empty")
	}
	if sealed == "hunter2" {
		t.Error("sealed password equals the plaintext password")
	}
	if got := s.Decrypt(sealed); got != "hunter2" {
		t.Errorf("Decrypt(sealed) = %q, want the stored login password", got)
	}
}

func TestSealCurrentPasswordNoCredentials(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	if _, err := c.SealCurrentPassword(context.Background()); !errors.Is(err, client.ErrNoCredentials) {
		t.Fatalf("SealCurrentPassword without Login = %v, want client.ErrNoCredentials", err)
	}

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if err := c.Logout(context.Background()); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := c.SealCurrentPassword(context.Background()); !errors.Is(err, client.ErrNoCredentials) {
		t.Fatalf("SealCurrentPassword after Logout = %v, want client.ErrNoCredentials", err)
	}
}

func TestSealCurrentPasswordMissingUsername(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if err := c.RestoreSession(c.Session(), "", "hunter2"); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	if _, err := c.SealCurrentPassword(context.Background()); !errors.Is(err, client.ErrNoCredentials) {
		t.Fatalf("SealCurrentPassword without username = %v, want client.ErrNoCredentials", err)
	}
}
