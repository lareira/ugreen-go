package client_test

// End-to-end test of the mock UGOS server through the wire protocol.
//
// The client package's HTTP boundary is the single test seam of the SDK
// (docs/testing.md): SDK, CLI, and MCP tests all run against the mock in
// internal/mockugos, and nothing else talks to the network. This test drives
// the mock exactly as the S1 client will — RSA handshake, per-request token
// sealing, envelope parsing — using the shared wire-protocol helpers in
// internal/testclient.

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/internal/testclient"
)

func TestMockLoginHandshake(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/echo", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"path": r.URL.Path})
	})

	pubKey := testclient.Check(t, s)
	sess := testclient.Login(t, s, "admin", "hunter2")

	// An authenticated request with the sealed token reaches the route.
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/echo", nil, testclient.AuthHeaders(t, s, pubKey, sess)))
	if env.Code != 200 {
		t.Fatalf("code = %d, want 200 (msg %q)", env.Code, env.Msg)
	}
	var data struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode echo data: %v", err)
	}
	if data.Path != "/ugreen/v1/test/echo" {
		t.Errorf("path = %q, want /ugreen/v1/test/echo", data.Path)
	}
}

func TestMockErrorCodes(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/echo", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"ok": true})
	})

	// 1003: bad credentials.
	pubKey := testclient.Check(t, s)
	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodPost, "/verify/login", map[string]any{
		"username":  "admin",
		"password":  testclient.RSAEncrypt(t, pubKey, "wrong-password"),
		"keepalive": false,
		"otp":       true,
		"is_simple": true,
	}, nil))
	if env.Code != 1003 {
		t.Errorf("bad credentials: code = %d, want 1003", env.Code)
	}

	// 1010: token empty.
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/echo", nil, nil))
	if env.Code != 1010 {
		t.Errorf("token empty: code = %d, want 1010", env.Code)
	}

	// 1024: expired session.
	sess := testclient.Login(t, s, "admin", "hunter2")
	s.ExpireSessions()
	env = testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/echo", nil, testclient.AuthHeaders(t, s, pubKey, sess)))
	if env.Code != 1024 {
		t.Errorf("auth expired: code = %d, want 1024", env.Code)
	}
}

func TestMockPagination(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	pubKey := testclient.Check(t, s)
	sess := testclient.Login(t, s, "admin", "hunter2")
	h := testclient.AuthHeaders(t, s, pubKey, sess)

	s.SetPaginatedData("/test/paginated", []any{
		map[string]any{"id": 1, "name": "one"},
		map[string]any{"id": 2, "name": "two"},
		map[string]any{"id": 3, "name": "three"},
	})

	env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/paginated?page=2&page_size=2", nil, h))
	if env.Code != 200 {
		t.Fatalf("code = %d, want 200", env.Code)
	}
	var data struct {
		List []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"list"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode paginated data: %v", err)
	}
	if data.Total != 3 {
		t.Errorf("total = %d, want 3", data.Total)
	}
	if len(data.List) != 1 || data.List[0].ID != 3 || data.List[0].Name != "three" {
		t.Errorf("list = %+v, want [three]", data.List)
	}
}

func TestMockAsyncTask(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	pubKey := testclient.Check(t, s)
	sess := testclient.Login(t, s, "admin", "hunter2")
	h := testclient.AuthHeaders(t, s, pubKey, sess)

	// Create a task and poll it to completion.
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

	status := func() (string, int) {
		t.Helper()
		env := testclient.DecodeEnvelope(t, testclient.DoJSON(t, s, http.MethodGet, "/test/task/status?task_id="+created.TaskID, nil, h))
		if env.Code != 200 {
			t.Fatalf("status: code = %d, want 200", env.Code)
		}
		var st struct {
			Status   string `json:"status"`
			Progress int    `json:"progress"`
		}
		if err := json.Unmarshal(env.Data, &st); err != nil {
			t.Fatalf("decode task status: %v", err)
		}
		return st.Status, st.Progress
	}

	if st, _ := status(); st != "running" {
		t.Errorf("status = %q, want running", st)
	}

	task := s.Task(created.TaskID)
	if task == nil {
		t.Fatalf("task %q not found", created.TaskID)
	}
	task.Complete(map[string]any{"done": true})
	if st, progress := status(); st != "success" || progress != 100 {
		t.Errorf("status = %q, progress = %d, want success/100", st, progress)
	}

	// A failed task surfaces the failure message.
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
	if failed.Status != "failed" || failed.Msg != "disk full" {
		t.Errorf("status = %q, msg = %q, want failed/disk full", failed.Status, failed.Msg)
	}
}
