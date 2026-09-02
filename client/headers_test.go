package client_test

// SealPassword and DoWithHeaders tests (issue #17): the sealed-password
// headers of password-protected operations (e.g. volume deletion) and the
// extra-headers request path, including the automatic re-auth retry.

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestSealPasswordNoSession(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)

	if _, err := c.SealPassword(context.Background(), "hunter2"); err == nil {
		t.Fatal("SealPassword: nil error, want no-session error")
	}
}

func TestSealPasswordRoundTrip(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	sealed, err := c.SealPassword(context.Background(), "hunter2")
	if err != nil {
		t.Fatalf("SealPassword: %v", err)
	}
	if sealed == "" {
		t.Fatal("SealPassword: empty seal")
	}
	// The mock decrypts the seal with its private key; the round trip
	// proves the seal carries the plaintext.
	if got := s.Decrypt(sealed); got != "hunter2" {
		t.Errorf("decrypted = %q, want hunter2", got)
	}
}

func TestDoWithHeaders(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// The handler echoes the request headers back, so the test can assert
	// the extra headers arrived (all values of a multi-value header) and
	// the standard ones are still there.
	s.Handle("/test/headers", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]string{
			"x-cur-pass-token": r.Header.Get("X-CurPass-Token"),
			"client-id":        r.Header.Get("client-id"),
			"x-multi":          strings.Join(r.Header.Values("X-Multi"), ","),
		})
	})
	var out struct {
		CurPassToken string `json:"x-cur-pass-token"`
		ClientID     string `json:"client-id"`
		Multi        string `json:"x-multi"`
	}
	extra := http.Header{
		"X-CurPass-Token": {"sealed-password"},
		"X-Multi":         {"a", "b"},
	}
	if err := c.DoWithHeaders(context.Background(), http.MethodPost, "/v1/test/headers", nil, nil, extra, &out); err != nil {
		t.Fatalf("DoWithHeaders: %v", err)
	}
	if out.CurPassToken != "sealed-password" {
		t.Errorf("x-cur-pass-token = %q, want sealed-password", out.CurPassToken)
	}
	if out.ClientID != "ugreen-go" {
		t.Errorf("client-id = %q, want ugreen-go", out.ClientID)
	}
	if out.Multi != "a,b" {
		t.Errorf("x-multi = %q, want a,b (all values preserved)", out.Multi)
	}
}

func TestDoWithHeadersReauthRetriesWithHeaders(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()

	// The first attempt hits 1024; the client re-logins and retries. The
	// retry must carry the same extra headers.
	s.Handle("/test/headers", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]string{
			"x-cur-pass-token": r.Header.Get("X-CurPass-Token"),
		})
	})
	var out struct {
		CurPassToken string `json:"x-cur-pass-token"`
	}
	extra := http.Header{"X-CurPass-Token": {"sealed-password"}}
	if err := c.DoWithHeaders(context.Background(), http.MethodPost, "/v1/test/headers", nil, nil, extra, &out); err != nil {
		t.Fatalf("DoWithHeaders after expiry: %v", err)
	}
	if out.CurPassToken != "sealed-password" {
		t.Errorf("x-cur-pass-token = %q, want sealed-password on the retry", out.CurPassToken)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one re-login)", got)
	}
}
