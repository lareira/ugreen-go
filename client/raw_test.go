package client_test

// DoRaw, GetRaw, and version-prefix routing tests (issue #16): the
// raw-body request path (file upload), the token-authenticated raw GET
// (file download), and the strict /v1/, /v2/, and /v5/ version-prefix routing
// of the client's version-less base URL.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestV2Routing(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("v2probe", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]string{"path": r.URL.Path})
	})
	c := newTestClient(t, s)

	// A /v2/ path keeps its version prefix on the wire: the mock sees
	// /ugreen/v2/v2probe under the version-less base.
	var out struct {
		Path string `json:"path"`
	}
	if err := c.Get(context.Background(), "/v2/v2probe", nil, &out); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if out.Path != "/ugreen/v2/v2probe" {
		t.Errorf("path = %q, want /ugreen/v2/v2probe", out.Path)
	}
}

func TestV1PrefixRouting(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("v1probe", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]string{"path": r.URL.Path})
	})
	c := newTestClient(t, s)

	// An explicit /v1/ path keeps its version prefix on the wire: the
	// mock sees /ugreen/v1/v1probe under the version-less base.
	var out struct {
		Path string `json:"path"`
	}
	if err := c.Get(context.Background(), "/v1/v1probe", nil, &out); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if out.Path != "/ugreen/v1/v1probe" {
		t.Errorf("path = %q, want /ugreen/v1/v1probe", out.Path)
	}
}

func TestV5Routing(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("v5probe", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]string{"path": r.URL.Path})
	})
	c := newTestClient(t, s)

	// The Photos app's API is versioned v5; the client accepts it alongside
	// v1 and v2 and keeps the prefix on the wire.
	var out struct {
		Path string `json:"path"`
	}
	if err := c.Get(context.Background(), "/v5/v5probe", nil, &out); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if out.Path != "/ugreen/v5/v5probe" {
		t.Errorf("path = %q, want /ugreen/v5/v5probe", out.Path)
	}
}

func TestMissingVersionPrefixFails(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("probe", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"ok": true})
	})
	c := newTestClient(t, s)

	// A path without a version prefix fails before any request is built:
	// the version is a property of each endpoint, so a forgotten prefix
	// is caught immediately instead of 404ing against the NAS.
	if err := c.Get(context.Background(), "/probe", nil, nil); err == nil {
		t.Fatal("Get: want error, got nil")
	}
	if got := s.RequestCount(); got != 0 {
		t.Errorf("RequestCount() = %d, want 0 (no request reached the mock)", got)
	}
}

func TestInvalidVersionPrefixFails(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("probe", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"ok": true})
	})
	c := newTestClient(t, s)

	// A path with an unknown version prefix (e.g. v3) fails before any
	// request is built, so a typo'd version is caught client-side.
	if err := c.Get(context.Background(), "/v3/probe", nil, nil); err == nil {
		t.Fatal("Get: want error, got nil")
	}
	if got := s.RequestCount(); got != 0 {
		t.Errorf("RequestCount() = %d, want 0 (no request reached the mock)", got)
	}
}

func TestDoRaw(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// The handler echoes the raw body and the caller's headers, proving
	// the body went out verbatim (not JSON-marshalled) and the extra
	// headers arrived.
	s.Handle("/test/raw", func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 1024)
		n, _ := r.Body.Read(body)
		s.Success(w, map[string]string{
			"body":           string(body[:n]),
			"content-type":   r.Header.Get("Content-Type"),
			"content-length": r.Header.Get("Content-Length"),
		})
	})
	var out struct {
		Body          string `json:"body"`
		ContentType   string `json:"content-type"`
		ContentLength string `json:"content-length"`
	}
	extra := http.Header{
		"Content-Type":        {"application/octet-stream"},
		"Content-Disposition": {`attachment; filename="x.txt"`},
	}
	if err := c.DoRaw(context.Background(), http.MethodPost, "/v1/test/raw", []byte("raw bytes"), nil, extra, &out); err != nil {
		t.Fatalf("DoRaw: %v", err)
	}
	if out.Body != "raw bytes" {
		t.Errorf("body = %q, want raw bytes (verbatim)", out.Body)
	}
	if out.ContentType != "application/octet-stream" {
		t.Errorf("content-type = %q, want application/octet-stream", out.ContentType)
	}
	if out.ContentLength != "9" {
		t.Errorf("content-length = %q, want 9", out.ContentLength)
	}
}

func TestGetRawNoAuth(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// The handler echoes whether the auth headers arrived: GetRaw must
	// send none (the download is token-authenticated).
	s.HandlePublic("/test/rawget", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]string{
			"token":  r.URL.Query().Get("token"),
			"sealed": r.Header.Get("x-ugreen-token"),
		})
	})
	// GetRaw returns the raw body; decode it manually.
	raw, err := c.GetRaw(context.Background(), "/v1/test/rawget", url.Values{"token": {"abc"}}, nil)
	if err != nil {
		t.Fatalf("GetRaw: %v", err)
	}
	if !strings.Contains(string(raw), `"token":"abc"`) {
		t.Errorf("raw = %q, want the token echoed", raw)
	}
	if !strings.Contains(string(raw), `"sealed":""`) {
		t.Errorf("raw = %q, want no auth headers (sealed empty)", raw)
	}
}

func TestGetRawEnvelopeError(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// A raw endpoint that answers an error envelope (the mock's stand-in
	// for a failed download, e.g. 1301 for an unknown token) must surface
	// the envelope's error, not return the envelope as bytes.
	s.HandlePublic("/test/rawerr", func(w http.ResponseWriter, r *http.Request) {
		s.Error(w, client.CodeAccessNotAllowed, "Access not allowed")
	})
	_, err := c.GetRaw(context.Background(), "/v1/test/rawerr", nil, nil)
	if err == nil {
		t.Fatal("GetRaw: nil error, want the envelope's error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("GetRaw error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeAccessNotAllowed {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeAccessNotAllowed)
	}
}

func TestGetRawWithSession(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// The handler answers a file, not an envelope; the auth headers must
	// have arrived (the mock rejects the request otherwise).
	var gotToken, gotKey string
	s.Handle("/test/rawsession", func(w http.ResponseWriter, r *http.Request) {
		gotToken = r.Header.Get("x-ugreen-token")
		gotKey = r.Header.Get("x-ugreen-security-key")
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write([]byte("a,b\n1,2\n"))
	})
	raw, err := c.GetRawWithSession(context.Background(), "/v1/test/rawsession", url.Values{"q": {"x"}})
	if err != nil {
		t.Fatalf("GetRawWithSession: %v", err)
	}
	if string(raw) != "a,b\n1,2\n" {
		t.Errorf("raw = %q, want the file bytes", raw)
	}
	if gotToken == "" || gotKey == "" {
		t.Errorf("auth headers = token %q, key %q; want both present", gotToken, gotKey)
	}
}

func TestGetRawWithSessionEnvelopeError(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	s.Handle("/test/rawsessionerr", func(w http.ResponseWriter, r *http.Request) {
		s.Error(w, client.CodeNotFound, "no export")
	})
	_, err := c.GetRawWithSession(context.Background(), "/v1/test/rawsessionerr", nil)
	if err == nil {
		t.Fatal("GetRawWithSession: nil error, want the envelope's error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("GetRawWithSession error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeNotFound)
	}
}

func TestGetRawWithSessionReauth(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	s.Handle("/test/rawsessionreauth", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	s.ExpireSessions()
	raw, err := c.GetRawWithSession(context.Background(), "/v1/test/rawsessionreauth", nil)
	if err != nil {
		t.Fatalf("GetRawWithSession: %v", err)
	}
	if string(raw) != "ok" {
		t.Errorf("raw = %q, want ok", raw)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + re-auth)", got)
	}
}
