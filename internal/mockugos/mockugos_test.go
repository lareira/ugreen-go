package mockugos_test

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/internal/testclient"
)

// echoHandler is a protected test endpoint.
func echoHandler(s *mockugos.Server) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"ok": true})
	}
}

func TestEnvelopeShape(t *testing.T) {
	s := mockugos.New(t)
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodPost, "/verify/check", map[string]any{"username": "admin"}, nil))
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
	pubKey := testclient.Check(t, s)

	// /verify/login accepts an RSA-PKCS1v1.5-encrypted password and issues
	// a session.
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodPost, "/verify/login", map[string]any{
		"username":  "admin",
		"password":  testclient.RSAEncrypt(t, pubKey, "hunter2"),
		"keepalive": false,
		"otp":       true,
		"is_simple": true,
	}, nil))
	if env.Code != 200 {
		t.Fatalf("login: code = %d, msg %q", env.Code, env.Msg)
	}
	var data struct {
		Token     string `json:"token"`
		TokenID   string `json:"token_id"`
		PublicKey string `json:"public_key"`
		AuthType  string `json:"auth_type"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode login data: %v", err)
	}
	if data.Token == "" {
		t.Error("token empty")
	}
	// The spec (docs/api.md) pins token_id as the 32-hex MD5 of the token.
	sum := md5.Sum([]byte(data.Token))
	if want := hex.EncodeToString(sum[:]); data.TokenID != want {
		t.Errorf("token_id = %q, want md5 hex of token (%q)", data.TokenID, want)
	}
	if data.PublicKey != pubKey {
		t.Error("public_key differs from the X-Rsa-Token header")
	}
	if data.AuthType != "header" {
		t.Errorf("auth_type = %q, want header", data.AuthType)
	}
}

func TestLoginBadCredentials(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	pubKey := testclient.Check(t, s)
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodPost, "/verify/login", map[string]any{
		"username":  "admin",
		"password":  testclient.RSAEncrypt(t, pubKey, "wrong-password"),
		"keepalive": false,
		"otp":       true,
		"is_simple": true,
	}, nil))
	if env.Code != 1003 {
		t.Fatalf("code = %d, want 1003 (bad credentials)", env.Code)
	}
}

func TestTokenEmpty(t *testing.T) {
	s := mockugos.New(t)
	s.Handle("/test/echo", echoHandler(s))
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/echo", nil, nil))
	if env.Code != 1010 {
		t.Fatalf("code = %d, want 1010 (token empty)", env.Code)
	}
}

func TestAuthExpired(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/echo", echoHandler(s))
	pubKey := testclient.Check(t, s)

	// A token that does not unseal → 1024.
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/echo", nil, map[string]string{
		"x-ugreen-token":        base64.StdEncoding.EncodeToString([]byte("garbage")),
		"x-ugreen-security-key": "00000000000000000000000000000000",
	}))
	if env.Code != 1024 {
		t.Fatalf("unsealable token: code = %d, want 1024", env.Code)
	}

	// A valid session with the wrong security key → 1024.
	sess := testclient.Login(t, s, "admin", "hunter2")
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/echo", nil, map[string]string{
		"x-ugreen-token":        testclient.RSAEncrypt(t, pubKey, sess.Token),
		"x-ugreen-security-key": "00000000000000000000000000000000",
	}))
	if env.Code != 1024 {
		t.Fatalf("wrong security key: code = %d, want 1024", env.Code)
	}

	// An expired session → 1024.
	s.ExpireSessions()
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/echo", nil, testclient.AuthHeaders(t, s, sess)))
	if env.Code != 1024 {
		t.Fatalf("expired session: code = %d, want 1024", env.Code)
	}
}

func TestAuthenticatedRequest(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/echo", echoHandler(s))
	sess := testclient.Login(t, s, "admin", "hunter2")
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/echo", nil, testclient.AuthHeaders(t, s, sess)))
	if env.Code != 200 {
		t.Fatalf("code = %d, want 200 (msg %q)", env.Code, env.Msg)
	}
}

func TestErrorDebug(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/debug", func(w http.ResponseWriter, r *http.Request) {
		s.ErrorDebug(w, 1003, "bad credentials", "detail from the server")
	})
	sess := testclient.Login(t, s, "admin", "hunter2")
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/debug", nil, testclient.AuthHeaders(t, s, sess)))
	if env.Code != 1003 {
		t.Fatalf("code = %d, want 1003", env.Code)
	}
	if env.Debug != "detail from the server" {
		t.Errorf("debug = %q, want detail from the server", env.Debug)
	}
}

func TestPagination(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	sess := testclient.Login(t, s, "admin", "hunter2")
	h := testclient.AuthHeaders(t, s, sess)
	s.SetPaginatedData("/test/paginated", []any{"a", "b", "c", "d", "e"})

	// page 1, page_size 2 → first two items, total 5.
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/paginated?page=1&page_size=2", nil, h))
	if env.Code != 200 {
		t.Fatalf("code = %d, want 200", env.Code)
	}
	var data struct {
		List  []string `json:"list"`
		Total int      `json:"total"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode paginated data: %v", err)
	}
	if data.Total != 5 {
		t.Errorf("total = %d, want 5", data.Total)
	}
	if len(data.List) != 2 || data.List[0] != "a" || data.List[1] != "b" {
		t.Errorf("list = %v, want [a b]", data.List)
	}

	// page 3, page_size 2 → the last item.
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/paginated?page=3&page_size=2", nil, h))
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode paginated data: %v", err)
	}
	if len(data.List) != 1 || data.List[0] != "e" {
		t.Errorf("list = %v, want [e]", data.List)
	}

	// Out-of-range page → empty list, total unchanged.
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/paginated?page=99&page_size=2", nil, h))
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode paginated data: %v", err)
	}
	if len(data.List) != 0 {
		t.Errorf("list = %v, want empty", data.List)
	}
	if data.Total != 5 {
		t.Errorf("total = %d, want 5", data.Total)
	}

	// No params → page 1, page_size 20 → everything.
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/paginated", nil, h))
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode paginated data: %v", err)
	}
	if len(data.List) != 5 {
		t.Errorf("list = %v, want all 5 items", data.List)
	}
}

func TestPaginationOverflow(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	sess := testclient.Login(t, s, "admin", "hunter2")
	h := testclient.AuthHeaders(t, s, sess)
	s.SetPaginatedData("/test/paginated", []any{"a", "b"})

	// Extreme page/page_size values must not overflow into a panic; they
	// are just out-of-range pages → empty list, total unchanged.
	for _, q := range []string{
		"page=9223372036854775807&page_size=9223372036854775807", // (page-1)*page_size wraps negative
		"page=2&page_size=9223372036854775807",                   // start+page_size wraps negative
	} {
		env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/paginated?"+q, nil, h))
		if env.Code != 200 {
			t.Fatalf("%s: code = %d, want 200", q, env.Code)
		}
		var data struct {
			List  []string `json:"list"`
			Total int      `json:"total"`
		}
		if err := json.Unmarshal(env.Data, &data); err != nil {
			t.Fatalf("%s: decode paginated data: %v", q, err)
		}
		if len(data.List) != 0 {
			t.Errorf("%s: list = %v, want empty", q, data.List)
		}
		if data.Total != 2 {
			t.Errorf("%s: total = %d, want 2", q, data.Total)
		}
	}
}

func TestAsyncTasks(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	sess := testclient.Login(t, s, "admin", "hunter2")
	h := testclient.AuthHeaders(t, s, sess)

	// Creating a task returns its id.
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodPost, "/test/task", map[string]any{"name": "reindex"}, h))
	if env.Code != 200 {
		t.Fatalf("create: code = %d, want 200", env.Code)
	}
	var created struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(env.Data, &created); err != nil {
		t.Fatalf("decode task data: %v", err)
	}
	if created.TaskID == "" {
		t.Fatal("task_id empty")
	}

	// A fresh task is running.
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/task/status?task_id="+created.TaskID, nil, h))
	var status struct {
		TaskID   string `json:"task_id"`
		Status   string `json:"status"`
		Progress int    `json:"progress"`
	}
	if err := json.Unmarshal(env.Data, &status); err != nil {
		t.Fatalf("decode task status: %v", err)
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
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/task/status?task_id="+created.TaskID, nil, h))
	var done struct {
		TaskID   string          `json:"task_id"`
		Status   string          `json:"status"`
		Progress int             `json:"progress"`
		Result   json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(env.Data, &done); err != nil {
		t.Fatalf("decode task status: %v", err)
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
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodPost, "/test/task", nil, h))
	if err := json.Unmarshal(env.Data, &created); err != nil {
		t.Fatalf("decode task data: %v", err)
	}
	s.Task(created.TaskID).Fail("disk full")
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/task/status?task_id="+created.TaskID, nil, h))
	var failed struct {
		Status string `json:"status"`
		Msg    string `json:"msg"`
	}
	if err := json.Unmarshal(env.Data, &failed); err != nil {
		t.Fatalf("decode task status: %v", err)
	}
	if failed.Status != "failed" {
		t.Errorf("status = %q, want failed", failed.Status)
	}
	if failed.Msg != "disk full" {
		t.Errorf("msg = %q, want disk full", failed.Msg)
	}

	// Unknown task → 404.
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/task/status?task_id=nope", nil, h))
	if env.Code != 404 {
		t.Errorf("unknown task: code = %d, want 404", env.Code)
	}
}

func TestPublicRoutes(t *testing.T) {
	s := mockugos.New(t)
	s.HandlePublic("/test/public", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"ok": true})
	})

	// No auth headers needed: the route is reachable without a session.
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/public", nil, nil))
	if env.Code != 200 {
		t.Fatalf("code = %d, want 200 (msg %q)", env.Code, env.Msg)
	}
}

func TestPublicPaginatedData(t *testing.T) {
	s := mockugos.New(t)
	s.SetPublicPaginatedData("/test/public-paginated", []any{"a", "b", "c"})

	// No auth headers needed; page / page_size slicing works as usual.
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/public-paginated?page=2&page_size=2", nil, nil))
	if env.Code != 200 {
		t.Fatalf("code = %d, want 200", env.Code)
	}
	var data struct {
		List  []string `json:"list"`
		Total int      `json:"total"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode paginated data: %v", err)
	}
	if data.Total != 3 {
		t.Errorf("total = %d, want 3", data.Total)
	}
	if len(data.List) != 1 || data.List[0] != "c" {
		t.Errorf("list = %v, want [c]", data.List)
	}
}
