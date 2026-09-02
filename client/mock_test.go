package client_test

// End-to-end test of the mock UGOS server through the real client.
//
// The client package's HTTP boundary is the single test seam of the SDK
// (docs/testing.md): SDK, CLI, and MCP tests all run against the mock in
// internal/mockugos, and nothing else talks to the network. These tests
// drive the mock exactly as the S1 client does — RSA login handshake,
// per-request token sealing, envelope parsing — through the public client
// API (Login, Get, Post, Paginate).

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestMockLoginHandshake(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/echo", func(w http.ResponseWriter, r *http.Request) {
		s.Success(w, map[string]any{"path": r.URL.Path})
	})
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// An authenticated request with the sealed token reaches the route.
	var data struct {
		Path string `json:"path"`
	}
	if err := c.Get(context.Background(), "/v1/test/echo", nil, &data); err != nil {
		t.Fatalf("Get: %v", err)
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
	c := newTestClient(t, s)

	// 1003: bad credentials.
	if _, err := c.Login(context.Background(), "admin", "wrong-password"); err == nil {
		t.Fatal("Login: want error, got nil")
	} else {
		var ugosErr *client.Error
		if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeBadCredentials {
			t.Errorf("bad credentials: error = %v, want *client.Error with code %d", err, client.CodeBadCredentials)
		}
	}

	// 1010: token empty.
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err == nil {
		t.Fatal("Get: want error, got nil")
	} else {
		var ugosErr *client.Error
		if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeTokenEmpty {
			t.Errorf("token empty: error = %v, want *client.Error with code %d", err, client.CodeTokenEmpty)
		}
	}

	// 1024: expired session. The client re-authenticates automatically
	// (issue #6), so the operation succeeds; the raw 1024 surfaces via
	// Logout, which does not re-authenticate.
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err != nil {
		t.Fatalf("Get after expiry: %v", err)
	}
	// Three logins total: the failed 1003 attempt, the successful login,
	// and the automatic re-login.
	if got := s.LoginCount(); got != 3 {
		t.Errorf("LoginCount = %d, want 3 (failed attempt + login + re-login)", got)
	}
	s.ExpireSessions()
	if err := c.Logout(context.Background()); err == nil {
		t.Fatal("Logout: want error, got nil")
	} else {
		var ugosErr *client.Error
		if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeAuthExpired {
			t.Errorf("auth expired: error = %v, want *client.Error with code %d", err, client.CodeAuthExpired)
		}
	}
}

func TestMockPagination(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.SetPaginatedData("/test/paginated", []any{
		map[string]any{"id": 1, "name": "one"},
		map[string]any{"id": 2, "name": "two"},
		map[string]any{"id": 3, "name": "three"},
	})
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	type item struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	}
	var got []item
	var totals []int
	err := client.Paginate(context.Background(), c, "/v1/test/paginated", 2, func(p client.Page[item]) error {
		got = append(got, p.List...)
		totals = append(totals, p.Total)
		return nil
	})
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if len(got) != 3 || got[0].ID != 1 || got[1].ID != 2 || got[2].ID != 3 {
		t.Errorf("got %+v, want items 1..3", got)
	}
	if len(totals) != 2 || totals[0] != 3 || totals[1] != 3 {
		t.Errorf("totals = %v, want [3 3]", totals)
	}
}

func TestMockAsyncTask(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// Create a task and poll it to completion.
	var created struct {
		TaskID string `json:"task_id"`
	}
	if err := c.Post(context.Background(), "/v1/test/task", map[string]any{"name": "reindex"}, &created); err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.TaskID == "" {
		t.Fatal("task_id empty")
	}

	status := func() (string, int) {
		t.Helper()
		var st struct {
			Status   string `json:"status"`
			Progress int    `json:"progress"`
		}
		if err := c.Get(context.Background(), "/v1/test/task/status", map[string][]string{"task_id": {created.TaskID}}, &st); err != nil {
			t.Fatalf("status: %v", err)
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
	if err := c.Post(context.Background(), "/v1/test/task", nil, &created); err != nil {
		t.Fatalf("create: %v", err)
	}
	s.Task(created.TaskID).Fail("disk full")
	var failed struct {
		Status string `json:"status"`
		Msg    string `json:"msg"`
	}
	if err := c.Get(context.Background(), "/v1/test/task/status", map[string][]string{"task_id": {created.TaskID}}, &failed); err != nil {
		t.Fatalf("status: %v", err)
	}
	if failed.Status != "failed" || failed.Msg != "disk full" {
		t.Errorf("status = %q, msg = %q, want failed/disk full", failed.Status, failed.Msg)
	}
}
