package client_test

// DoRaw, GetRaw, and v2-routing tests (issue #16): the raw-body request
// path (file upload), the token-authenticated raw GET (file download),
// and the /v1/ + /v2/ path routing of the client's base URLs.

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

	// A /v2/ path routes to the v2 base URL (/ugreen/v2/), not the v1
	// base with a doubled prefix.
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

	// An explicit /v1/ path routes to the v1 base URL without doubling
	// the prefix.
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
	if err := c.DoRaw(context.Background(), http.MethodPost, "/test/raw", []byte("raw bytes"), nil, extra, &out); err != nil {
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
	raw, err := c.GetRaw(context.Background(), "/test/rawget", url.Values{"token": {"abc"}}, nil)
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
	_, err := c.GetRaw(context.Background(), "/test/rawerr", nil, nil)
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
