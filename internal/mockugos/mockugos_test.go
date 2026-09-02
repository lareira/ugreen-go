package mockugos_test

// Tests for the mock UGOS server itself. Most behavior is exercised through
// the client seam (the real client package against the mock), as
// docs/testing.md prescribes; doRaw exists for the few mock-internal cases
// the client cannot express (raw envelope access, custom auth headers).

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
)

// envelope mirrors the wire contract for raw requests.
type envelope struct {
	Code  int             `json:"code"`
	Msg   string          `json:"msg"`
	Data  json.RawMessage `json:"data"`
	Time  float64         `json:"time"`
	Debug string          `json:"debug,omitempty"`
}

// echoHandler is a protected test endpoint.
func echoHandler(s *mockugos.Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"ok": true})
	}
}

// newClient returns a client pointed at the mock with TLS verification
// skipped (the mock's certificate is self-signed).
func newClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return c
}

// doRaw performs a request with explicit headers and returns the decoded
// envelope and response headers. It exists for mock-internal tests the
// client cannot express (raw envelope access, custom auth headers).
func doRaw(t *testing.T, s *mockugos.Server, method, path string, body any, headers map[string]string) (envelope, http.Header) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, s.URL()+strings.TrimPrefix(path, "/"), rdr)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := s.Client().Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var env envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	return env, resp.Header
}

// sealWith RSA-encrypts plaintext with a base64 PEM public key, as the
// client does for the login password and the per-request token seal.
func sealWith(t *testing.T, pubKeyB64, plaintext string) string {
	t.Helper()
	der, err := base64.StdEncoding.DecodeString(pubKeyB64)
	if err != nil {
		t.Fatalf("decode public key: %v", err)
	}
	block, _ := pem.Decode(der)
	if block == nil {
		t.Fatal("public key is not PEM")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatalf("parse public key: %v", err)
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok {
		t.Fatalf("public key is %T, want *rsa.PublicKey", pub)
	}
	ciphertext, err := rsa.EncryptPKCS1v15(rand.Reader, rsaPub, []byte(plaintext))
	if err != nil {
		t.Fatalf("rsa encrypt: %v", err)
	}
	return base64.StdEncoding.EncodeToString(ciphertext)
}

func TestEnvelopeShape(t *testing.T) {
	s := mockugos.New(t)
	env, _ := doRaw(t, s, http.MethodPost, "/v1/verify/check", map[string]any{"username": "admin"}, nil)
	if env.Code != 200 {
		t.Errorf("code = %d, want 200", env.Code)
	}
	if env.Msg != "success" {
		t.Errorf("msg = %q, want success", env.Msg)
	}
	if env.Time == 0 {
		t.Error("time = 0, want a timestamp")
	}
	if len(env.Data) == 0 {
		t.Error("data missing")
	}
}

func TestLoginHandshake(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")

	// /verify/check returns the RSA public key in the X-Rsa-Token header.
	env, hdr := doRaw(t, s, http.MethodPost, "/v1/verify/check", map[string]any{"username": "admin"}, nil)
	if env.Code != 200 {
		t.Fatalf("check: code = %d, want 200", env.Code)
	}
	pubKey := hdr.Get("X-Rsa-Token")
	if pubKey == "" {
		t.Fatal("missing X-Rsa-Token header")
	}

	// The client performs the full handshake — key fetch, RSA-encrypted
	// password, session issue.
	sess, err := newClient(t, s).Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if sess.Token == "" {
		t.Error("token empty")
	}
	// The spec (docs/api.md) pins token_id as the 32-hex MD5 of the token.
	sum := md5.Sum([]byte(sess.Token))
	if want := hex.EncodeToString(sum[:]); sess.TokenID != want {
		t.Errorf("token_id = %q, want md5 hex of token (%q)", sess.TokenID, want)
	}
	if sess.PublicKey != pubKey {
		t.Error("public_key differs from the X-Rsa-Token header")
	}
	if sess.AuthType != "header" {
		t.Errorf("auth_type = %q, want header", sess.AuthType)
	}
}

func TestLoginBadCredentials(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	_, err := newClient(t, s).Login(context.Background(), "admin", "wrong-password")
	if err == nil {
		t.Fatal("Login: want error, got nil")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeBadCredentials {
		t.Fatalf("code = %d, want %d (bad credentials)", ugosErr.Code, client.CodeBadCredentials)
	}
}

func TestTokenEmpty(t *testing.T) {
	s := mockugos.New(t)
	s.Handle("/test/echo", echoHandler(s))
	err := newClient(t, s).Get(context.Background(), "/v1/test/echo", nil, nil)
	if err == nil {
		t.Fatal("Get: want error, got nil")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeTokenEmpty {
		t.Fatalf("code = %d, want %d (token empty)", ugosErr.Code, client.CodeTokenEmpty)
	}
}

func TestHeartbeatMethodNotAllowed(t *testing.T) {
	s := mockugos.New(t)
	// The probe is GET-only; the client cannot express the wrong method, so
	// this is asserted raw.
	env, _ := doRaw(t, s, http.MethodPost, "/v1/verify/heartbeat", nil, nil)
	if env.Code != 405 {
		t.Fatalf("code = %d, want 405 (method not allowed)", env.Code)
	}
}

func TestIsLoginMethodNotAllowed(t *testing.T) {
	s := mockugos.New(t)
	// The session check is GET-only; the client cannot express the wrong
	// method, so this is asserted raw.
	env, _ := doRaw(t, s, http.MethodPost, "/v1/verify/is_login", nil, nil)
	if env.Code != 405 {
		t.Fatalf("code = %d, want 405 (method not allowed)", env.Code)
	}
}

func TestLogoutMethodNotAllowed(t *testing.T) {
	s := mockugos.New(t)
	// Logout is PUT-only; the client cannot express the wrong method, so
	// this is asserted raw.
	env, _ := doRaw(t, s, http.MethodGet, "/v1/verify/logout", nil, nil)
	if env.Code != 405 {
		t.Fatalf("code = %d, want 405 (method not allowed)", env.Code)
	}
}

// TestSystemEndpointsMethodNotAllowed pins the system endpoints' GET-only
// contract (issue #12): a wrong method answers 405. The endpoints are
// auth-required, so the raw request carries a sealed session.
func TestSystemEndpointsMethodNotAllowed(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	sess, err := newClient(t, s).Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	auth := map[string]string{
		"x-ugreen-token":        sealWith(t, sess.PublicKey, sess.Token),
		"x-ugreen-security-key": sess.TokenID,
	}
	for _, path := range []string{
		"/v1/sysinfo/machine/common",
		"/v1/firmware/version/is_new",
		"/v1/firmware/status",
		"/v1/taskmgr/stat/get_all",
	} {
		env, _ := doRaw(t, s, http.MethodPost, path, nil, auth)
		if env.Code != 405 {
			t.Errorf("POST %s: code = %d, want 405 (method not allowed)", path, env.Code)
		}
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newClient(t, s)
	sess, err := c.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	sealed := sealWith(t, sess.PublicKey, sess.Token)
	auth := map[string]string{
		"x-ugreen-token":        sealed,
		"x-ugreen-security-key": sess.TokenID,
	}

	// Logout via the raw seam with the sealed token.
	env, _ := doRaw(t, s, http.MethodPut, "/v1/verify/logout", nil, auth)
	if env.Code != 200 {
		t.Fatalf("logout: code = %d, want 200", env.Code)
	}

	// The revoked token is rejected afterwards, as on the real NAS (1024
	// auth expired).
	env, _ = doRaw(t, s, http.MethodGet, "/v1/verify/is_login", nil, auth)
	if env.Code != client.CodeAuthExpired {
		t.Fatalf("is_login after logout: code = %d, want %d (auth expired)", env.Code, client.CodeAuthExpired)
	}
}

func TestLogoutErrorRequiresAuth(t *testing.T) {
	s := mockugos.New(t)
	s.SetLogoutError(500, "internal error")
	// Auth semantics win over the failure knob: without a session the
	// request is rejected with 1010, not the knob's error.
	env, _ := doRaw(t, s, http.MethodPut, "/v1/verify/logout", nil, nil)
	if env.Code != client.CodeTokenEmpty {
		t.Fatalf("code = %d, want %d (token empty)", env.Code, client.CodeTokenEmpty)
	}
}

func TestAuthExpired(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/echo", echoHandler(s))

	// A token that does not unseal → 1024.
	env, _ := doRaw(t, s, http.MethodGet, "/v1/test/echo", nil, map[string]string{
		"x-ugreen-token":        base64.StdEncoding.EncodeToString([]byte("garbage")),
		"x-ugreen-security-key": "00000000000000000000000000000000",
	})
	if env.Code != client.CodeAuthExpired {
		t.Fatalf("unsealable token: code = %d, want %d", env.Code, client.CodeAuthExpired)
	}

	// A valid session with the wrong security key → 1024.
	c := newClient(t, s)
	sess, err := c.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	env, _ = doRaw(t, s, http.MethodGet, "/v1/test/echo", nil, map[string]string{
		"x-ugreen-token":        sealWith(t, sess.PublicKey, sess.Token),
		"x-ugreen-security-key": "00000000000000000000000000000000",
	})
	if env.Code != client.CodeAuthExpired {
		t.Fatalf("wrong security key: code = %d, want %d", env.Code, client.CodeAuthExpired)
	}

	// An expired session → 1024. Raw request: the client re-authenticates
	// automatically on 1024 (issue #6), so the envelope is asserted
	// directly.
	s.ExpireSessions()
	env, _ = doRaw(t, s, http.MethodGet, "/v1/test/echo", nil, map[string]string{
		"x-ugreen-token":        sealWith(t, sess.PublicKey, sess.Token),
		"x-ugreen-security-key": sess.TokenID,
	})
	if env.Code != client.CodeAuthExpired {
		t.Fatalf("expired session: code = %d, want %d", env.Code, client.CodeAuthExpired)
	}
}

func TestAuthenticatedRequest(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/echo", echoHandler(s))
	c := newClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err != nil {
		t.Fatalf("Get: %v", err)
	}
}

func TestErrorDebug(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/debug", func(w http.ResponseWriter, r *http.Request) {
		s.ErrorDebug(w, client.CodeBadCredentials, "bad credentials", "detail from the server")
	})
	c := newClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	err := c.Get(context.Background(), "/v1/test/debug", nil, nil)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeBadCredentials {
		t.Fatalf("code = %d, want %d", ugosErr.Code, client.CodeBadCredentials)
	}
	if ugosErr.Debug != "detail from the server" {
		t.Errorf("debug = %q, want detail from the server", ugosErr.Debug)
	}
}

func TestPagination(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.SetPaginatedData("/test/paginated", []any{"a", "b", "c", "d", "e"})
	c := newClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// page 1, page_size 2 → first two items, total 5.
	var data struct {
		List  []string `json:"list"`
		Total int      `json:"total"`
	}
	if err := c.Get(context.Background(), "/v1/test/paginated", url.Values{"page": {"1"}, "page_size": {"2"}}, &data); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if data.Total != 5 {
		t.Errorf("total = %d, want 5", data.Total)
	}
	if len(data.List) != 2 || data.List[0] != "a" || data.List[1] != "b" {
		t.Errorf("list = %v, want [a b]", data.List)
	}

	// page 3, page_size 2 → the last item.
	if err := c.Get(context.Background(), "/v1/test/paginated", url.Values{"page": {"3"}, "page_size": {"2"}}, &data); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(data.List) != 1 || data.List[0] != "e" {
		t.Errorf("list = %v, want [e]", data.List)
	}

	// Out-of-range page → empty list, total unchanged.
	if err := c.Get(context.Background(), "/v1/test/paginated", url.Values{"page": {"99"}, "page_size": {"2"}}, &data); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(data.List) != 0 {
		t.Errorf("list = %v, want empty", data.List)
	}
	if data.Total != 5 {
		t.Errorf("total = %d, want 5", data.Total)
	}

	// No params → page 1, page_size 20 → everything.
	if err := c.Get(context.Background(), "/v1/test/paginated", nil, &data); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if len(data.List) != 5 {
		t.Errorf("list = %v, want all 5 items", data.List)
	}
}

func TestPaginationOverflow(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.SetPaginatedData("/test/paginated", []any{"a", "b"})
	c := newClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// Extreme page/page_size values must not overflow into a panic; they
	// are just out-of-range pages → empty list, total unchanged.
	for _, q := range []url.Values{
		{"page": {"9223372036854775807"}, "page_size": {"9223372036854775807"}}, // (page-1)*page_size wraps negative
		{"page": {"2"}, "page_size": {"9223372036854775807"}},                   // start+page_size wraps negative
	} {
		var data struct {
			List  []string `json:"list"`
			Total int      `json:"total"`
		}
		if err := c.Get(context.Background(), "/v1/test/paginated", q, &data); err != nil {
			t.Fatalf("%v: Get: %v", q, err)
		}
		if len(data.List) != 0 {
			t.Errorf("%v: list = %v, want empty", q, data.List)
		}
		if data.Total != 2 {
			t.Errorf("%v: total = %d, want 2", q, data.Total)
		}
	}
}

func TestAsyncTasks(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// Creating a task returns its id.
	var created struct {
		TaskID string `json:"task_id"`
	}
	if err := c.Post(context.Background(), "/v1/test/task", map[string]any{"name": "reindex"}, &created); err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.TaskID == "" {
		t.Fatal("task_id empty")
	}

	// A fresh task is running.
	var status struct {
		TaskID   string `json:"task_id"`
		Status   string `json:"status"`
		Progress int    `json:"progress"`
	}
	if err := c.Get(context.Background(), "/v1/test/task/status", url.Values{"task_id": {created.TaskID}}, &status); err != nil {
		t.Fatalf("status: %v", err)
	}
	if status.TaskID != created.TaskID {
		t.Errorf("task_id = %q, want %q", status.TaskID, created.TaskID)
	}
	if status.Status != "running" {
		t.Errorf("status = %q, want running", status.Status)
	}

	// Completing the task surfaces success and the result.
	task := s.Task(created.TaskID)
	if task == nil {
		t.Fatalf("task %q not found", created.TaskID)
	}
	task.Complete(map[string]any{"done": true})
	var done struct {
		TaskID   string          `json:"task_id"`
		Status   string          `json:"status"`
		Progress int             `json:"progress"`
		Result   json.RawMessage `json:"result"`
	}
	if err := c.Get(context.Background(), "/v1/test/task/status", url.Values{"task_id": {created.TaskID}}, &done); err != nil {
		t.Fatalf("status: %v", err)
	}
	if done.Status != "success" {
		t.Errorf("status = %q, want success", done.Status)
	}
	if done.Progress != 100 {
		t.Errorf("progress = %d, want 100", done.Progress)
	}
	var result struct {
		Done bool `json:"done"`
	}
	if err := json.Unmarshal(done.Result, &result); err != nil {
		t.Fatalf("decode task result: %v", err)
	}
	if !result.Done {
		t.Error("result.done = false, want true")
	}

	// Failing a task surfaces failure and the message.
	if err := c.Post(context.Background(), "/v1/test/task", nil, &created); err != nil {
		t.Fatalf("create: %v", err)
	}
	s.Task(created.TaskID).Fail("disk full")
	var failed struct {
		Status string `json:"status"`
		Msg    string `json:"msg"`
	}
	if err := c.Get(context.Background(), "/v1/test/task/status", url.Values{"task_id": {created.TaskID}}, &failed); err != nil {
		t.Fatalf("status: %v", err)
	}
	if failed.Status != "failed" {
		t.Errorf("status = %q, want failed", failed.Status)
	}
	if failed.Msg != "disk full" {
		t.Errorf("msg = %q, want disk full", failed.Msg)
	}

	// Unknown task → 404.
	err := c.Get(context.Background(), "/v1/test/task/status", url.Values{"task_id": {"nope"}}, nil)
	if err == nil {
		t.Fatal("Get: want error, got nil")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != 404 {
		t.Errorf("unknown task: code = %d, want 404", ugosErr.Code)
	}
}

func TestUnknownRouteBareHTTP404(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newClient(t, s)
	sess, err := c.Login(context.Background(), "admin", "hunter2")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}

	// The real NAS answers unknown routes with a bare HTTP 404 and an
	// empty body — no envelope (captured from UGOS Pro 1.17.0.0095). The
	// mock mirrors that, so the client's HTTP-status mapping is exercised.
	// The mock requires auth before routing unknown paths, so the request
	// carries a valid seal.
	req, err := http.NewRequest(http.MethodGet, s.URL()+"no/such/route", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("x-ugreen-token", sealWith(t, sess.PublicKey, sess.Token))
	req.Header.Set("x-ugreen-security-key", sess.TokenID)
	resp, err := s.Client().Do(req)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if len(body) != 0 {
		t.Errorf("body = %q, want empty", body)
	}
}

func TestPublicRoutes(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("/test/public", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"ok": true})
	})

	// No auth headers needed: the route is reachable without a session.
	if err := newClient(t, s).Get(context.Background(), "/v1/test/public", nil, nil); err != nil {
		t.Fatalf("Get: %v", err)
	}
}

func TestPublicPaginatedData(t *testing.T) {
	s := mockugos.New(t)
	s.SetPublicPaginatedData("/test/public-paginated", []any{"a", "b", "c"})

	// No auth headers needed; page / page_size slicing works as usual.
	var data struct {
		List  []string `json:"list"`
		Total int      `json:"total"`
	}
	if err := newClient(t, s).Get(context.Background(), "/v1/test/public-paginated", url.Values{"page": {"2"}, "page_size": {"2"}}, &data); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if data.Total != 3 {
		t.Errorf("total = %d, want 3", data.Total)
	}
	if len(data.List) != 1 || data.List[0] != "c" {
		t.Errorf("list = %v, want [c]", data.List)
	}
}
