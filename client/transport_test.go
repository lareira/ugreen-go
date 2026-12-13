package client_test

// Transport tests for the client package's HTTP boundary, run against the
// mock UGOS server (internal/mockugos) — the single test seam of the SDK
// (docs/testing.md). These cover issue #4: base URL handling, the standard
// request headers, envelope parsing, TLS options, and pagination. Auth
// (login, token sealing) is covered by auth_test.go (issue #5).

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
)

// newTestClient returns a client pointed at the mock with TLS verification
// skipped (the mock's certificate is self-signed).
func newTestClient(t *testing.T, s *mockugos.Server, opts ...client.Option) *client.Client {
	t.Helper()
	opts = append([]client.Option{client.WithBaseURL(s.URL()), client.WithInsecureSkipVerify()}, opts...)
	c, err := client.New("", opts...)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return c
}

// newSelfSignedServer starts a TLS server with a freshly generated
// self-signed certificate. httptest's default TLS servers all share one
// hardcoded certificate, so a second mock would have the same fingerprint as
// the first; this helper exists for pin-mismatch tests.
func newSelfSignedServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	srv := httptest.NewUnstartedServer(h)
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

// publicOK registers a public route that responds with {"ok": true}.
func publicOK(s *mockugos.Server, path string) {
	s.HandlePublic(path, func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"ok": true})
	})
}

func TestNewBaseURL(t *testing.T) {
	tests := []struct {
		name string
		host string
		opts []client.Option
		want string
	}{
		{"host only", "192.168.20.20", nil, "https://192.168.20.20:9443/ugreen/"},
		{"host with scheme", "https://nas.local", nil, "https://nas.local:9443/ugreen/"},
		{"host with port", "https://nas.local:9443", nil, "https://nas.local:9443/ugreen/"},
		{"ipv6 host", "https://[::1]", nil, "https://[::1]:9443/ugreen/"},
		{"host with prefix", "https://nas.local/ugreen", nil, "https://nas.local:9443/ugreen/"},
		{"host with prefix and trailing slash", "https://nas.local/ugreen/", nil, "https://nas.local:9443/ugreen/"},
		{"explicit base URL", "", []client.Option{client.WithBaseURL("https://127.0.0.1:1234/ugreen/")}, "https://127.0.0.1:1234/ugreen/"},
		{"explicit base URL without prefix", "", []client.Option{client.WithBaseURL("https://proxy:8080")}, "https://proxy:8080/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := client.New(tt.host, tt.opts...)
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			if got := c.BaseURL(); got != tt.want {
				t.Errorf("BaseURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewInvalidHost(t *testing.T) {
	for _, host := range []string{"", "://bad"} {
		if _, err := client.New(host); err == nil {
			t.Errorf("New(%q): want error, got nil", host)
		}
	}
}

func TestRequestReachesMock(t *testing.T) {
	s := mockugos.New(t)
	publicOK(s, "/test/public")
	c := newTestClient(t, s)

	// A successful round trip proves the client hit the mock under its base
	// URL: the mock 404s any path without the /ugreen/ prefix plus a
	// version prefix.
	if err := c.Get(context.Background(), "/v1/test/public", nil, nil); err != nil {
		t.Fatalf("Get: %v", err)
	}
}

func TestStandardHeaders(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("/test/headers", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("client-id"); got != "ugreen-go" {
			t.Errorf("client-id = %q, want ugreen-go", got)
		}
		if got := r.Header.Get("client-version"); got != client.DefaultClientVersion {
			t.Errorf("client-version = %q, want %q", got, client.DefaultClientVersion)
		}
		if got := r.Header.Get("ug-agent"); got != "PC/WEB" {
			t.Errorf("ug-agent = %q, want PC/WEB", got)
		}
		if got := r.Header.Get("x-specify-language"); got != "en-US" {
			t.Errorf("x-specify-language = %q, want en-US", got)
		}
		s.Success(w, map[string]any{"ok": true})
	})
	c := newTestClient(t, s)
	if err := c.Get(context.Background(), "/v1/test/headers", nil, nil); err != nil {
		t.Fatalf("Get: %v", err)
	}
}

func TestStandardHeadersOverrides(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("/test/headers", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("client-id"); got != "my-app" {
			t.Errorf("client-id = %q, want my-app", got)
		}
		if got := r.Header.Get("client-version"); got != "9.9.9" {
			t.Errorf("client-version = %q, want 9.9.9", got)
		}
		if got := r.Header.Get("ug-agent"); got != "CLI" {
			t.Errorf("ug-agent = %q, want CLI", got)
		}
		if got := r.Header.Get("x-specify-language"); got != "pt-PT" {
			t.Errorf("x-specify-language = %q, want pt-PT", got)
		}
		s.Success(w, map[string]any{"ok": true})
	})
	c := newTestClient(t, s,
		client.WithClientID("my-app"),
		client.WithClientVersion("9.9.9"),
		client.WithUAgent("CLI"),
		client.WithLanguage("pt-PT"),
	)
	if err := c.Get(context.Background(), "/v1/test/headers", nil, nil); err != nil {
		t.Fatalf("Get: %v", err)
	}
}

func TestPostBodyAndHeaders(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("/test/echo", func(w http.ResponseWriter, r *http.Request) {
		// The standard headers and JSON content type apply to POST too.
		if got := r.Header.Get("client-id"); got != "ugreen-go" {
			t.Errorf("client-id = %q, want ugreen-go", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}
		var body struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body.Name != "admin" {
			t.Errorf("body.name = %q, want admin", body.Name)
		}
		s.Success(w, map[string]any{"created": true})
	})
	c := newTestClient(t, s)

	var out struct {
		Created bool `json:"created"`
	}
	if err := c.Post(context.Background(), "/v1/test/echo", map[string]any{"name": "admin"}, &out); err != nil {
		t.Fatalf("Post: %v", err)
	}
	if !out.Created {
		t.Error("out.Created = false, want true")
	}
}

func TestEnvelopeSuccess(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("/test/echo", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"name": "admin", "enabled": true})
	})
	c := newTestClient(t, s)

	var out struct {
		Name    string `json:"name"`
		Enabled bool   `json:"enabled"`
	}
	if err := c.Get(context.Background(), "/v1/test/echo", nil, &out); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if out.Name != "admin" || !out.Enabled {
		t.Errorf("out = %+v, want {admin true}", out)
	}
}

func TestEnvelopeError(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("/test/error", func(w http.ResponseWriter, r *http.Request) {
		s.ErrorDebug(w, client.CodeBadCredentials, "bad credentials", "detail from the server")
	})
	c := newTestClient(t, s)

	err := c.Get(context.Background(), "/v1/test/error", nil, nil)
	if err == nil {
		t.Fatal("Get: want error, got nil")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeBadCredentials {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeBadCredentials)
	}
	if ugosErr.Msg != "bad credentials" {
		t.Errorf("Msg = %q, want bad credentials", ugosErr.Msg)
	}
	if ugosErr.Debug != "detail from the server" {
		t.Errorf("Debug = %q, want detail from the server", ugosErr.Debug)
	}
}

func TestEnvelopeNotFound(t *testing.T) {
	s := mockugos.New(t)
	// The mock requires auth before routing unknown paths, so the 404
	// envelope is served by a public route.
	s.HandlePublic("/no/such/route", func(w http.ResponseWriter, r *http.Request) {
		s.Error(w, 404, "not found")
	})
	c := newTestClient(t, s)

	err := c.Get(context.Background(), "/v1/no/such/route", nil, nil)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != 404 {
		t.Errorf("Code = %d, want 404", ugosErr.Code)
	}
}

func TestTLSDefaultRejectsSelfSigned(t *testing.T) {
	s := mockugos.New(t)
	publicOK(s, "/test/public")
	// No TLS options: the mock's self-signed certificate must be rejected.
	c, err := client.New("", client.WithBaseURL(s.URL()))
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if err := c.Get(context.Background(), "/v1/test/public", nil, nil); err == nil {
		t.Fatal("Get: want error, got nil")
	}
}

func TestTLSInsecureSkipVerify(t *testing.T) {
	s := mockugos.New(t)
	publicOK(s, "/test/public")
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if err := c.Get(context.Background(), "/v1/test/public", nil, nil); err != nil {
		t.Fatalf("Get: %v", err)
	}
}

func TestTLSCertPinTrustOnFirstUse(t *testing.T) {
	s := mockugos.New(t)
	publicOK(s, "/test/public")
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithCertPin())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}

	// First connection records the fingerprint and succeeds.
	if err := c.Get(context.Background(), "/v1/test/public", nil, nil); err != nil {
		t.Fatalf("first Get: %v", err)
	}
	fp := c.PinnedFingerprint()
	if len(fp) != 64 {
		t.Fatalf("PinnedFingerprint() = %q, want 64 hex chars", fp)
	}

	// Later connections against the same server keep working.
	if err := c.Get(context.Background(), "/v1/test/public", nil, nil); err != nil {
		t.Fatalf("second Get: %v", err)
	}
}

func TestTLSCertPinMismatch(t *testing.T) {
	s1 := mockugos.New(t)
	publicOK(s1, "/test/public")
	// Record the fingerprint of server 1.
	recorder, err := client.New("", client.WithBaseURL(s1.URL()), client.WithCertPin())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if err := recorder.Get(context.Background(), "/v1/test/public", nil, nil); err != nil {
		t.Fatalf("record Get: %v", err)
	}
	fp := recorder.PinnedFingerprint()

	// A client pinned to server 1's certificate must reject server 2.
	// httptest servers all share one hardcoded certificate, so server 2 is
	// a plain TLS server with a freshly generated one.
	s2 := newSelfSignedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":200,"msg":"success","data":{},"time":0}`))
	}))
	c, err := client.New("", client.WithBaseURL(s2.URL+"/ugreen/"), client.WithPinnedFingerprint(fp))
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	// The request must reach the pinned transport: a versioned path passes
	// resolveURL's prefix check, so the failure below is the fingerprint
	// mismatch, not a routing error.
	if err := c.Get(context.Background(), "/v1/test/public", nil, nil); err == nil {
		t.Fatal("Get: want error (fingerprint mismatch), got nil")
	}
}

func TestTLSCertPinPreseeded(t *testing.T) {
	s := mockugos.New(t)
	publicOK(s, "/test/public")
	recorder, err := client.New("", client.WithBaseURL(s.URL()), client.WithCertPin())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if err := recorder.Get(context.Background(), "/v1/test/public", nil, nil); err != nil {
		t.Fatalf("record Get: %v", err)
	}
	fp := recorder.PinnedFingerprint()

	// A pre-seeded pin works on the first connection, no TOFU round needed.
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithPinnedFingerprint(fp))
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if err := c.Get(context.Background(), "/v1/test/public", nil, nil); err != nil {
		t.Fatalf("Get: %v", err)
	}
}

func TestPagination(t *testing.T) {
	s := mockugos.New(t)
	s.SetPublicPaginatedData("/test/public-paginated", []any{
		map[string]any{"id": 1, "name": "one"},
		map[string]any{"id": 2, "name": "two"},
		map[string]any{"id": 3, "name": "three"},
		map[string]any{"id": 4, "name": "four"},
		map[string]any{"id": 5, "name": "five"},
	})
	c := newTestClient(t, s)

	type item struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	var got []item
	var totals []int
	err := client.Paginate(context.Background(), c, "/v1/test/public-paginated", 2, func(p client.Page[item]) error {
		got = append(got, p.List...)
		totals = append(totals, p.Total)
		return nil
	})
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}

	// 5 items at page_size 2 → pages [1,2], [3,4], [5]; total 5 each time.
	if len(got) != 5 {
		t.Fatalf("got %d items, want 5: %+v", len(got), got)
	}
	for i, want := range []string{"one", "two", "three", "four", "five"} {
		if got[i].Name != want {
			t.Errorf("item %d = %q, want %q", i, got[i].Name, want)
		}
	}
	if len(totals) != 3 {
		t.Fatalf("got %d pages, want 3", len(totals))
	}
	for i, total := range totals {
		if total != 5 {
			t.Errorf("page %d total = %d, want 5", i+1, total)
		}
	}
}

func TestPaginationEmpty(t *testing.T) {
	s := mockugos.New(t)
	s.SetPublicPaginatedData("/test/public-paginated", nil)
	c := newTestClient(t, s)

	pages := 0
	err := client.Paginate(context.Background(), c, "/v1/test/public-paginated", 20, func(p client.Page[any]) error {
		pages++
		return nil
	})
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if pages != 1 {
		t.Errorf("pages = %d, want 1 (empty dataset still yields one page)", pages)
	}
}

func TestPaginationWithoutTotal(t *testing.T) {
	s := mockugos.New(t)
	// A server that omits the total field: iteration must not truncate
	// after the first full page.
	s.HandlePublic("/test/no-total", func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		pageSize, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
		all := []any{1, 2, 3}
		start := (page - 1) * pageSize
		if start >= len(all) {
			s.Success(w, map[string]any{"list": []any{}})
			return
		}
		s.Success(w, map[string]any{"list": all[start:min(start+pageSize, len(all))]})
	})
	c := newTestClient(t, s)

	var got []int
	err := client.Paginate(context.Background(), c, "/v1/test/no-total", 2, func(p client.Page[int]) error {
		got = append(got, p.List...)
		return nil
	})
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Errorf("got %v, want [1 2 3]", got)
	}
}

func TestPaginationInvalidPageSize(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)
	if err := client.Paginate(context.Background(), c, "/v1/test/public-paginated", 0, func(p client.Page[any]) error {
		return nil
	}); err == nil {
		t.Fatal("Paginate: want error for pageSize 0, got nil")
	}
}
