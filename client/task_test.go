package client_test

// Task tests for the client's async task machinery (issue #7), run against
// the mock UGOS server — the single test seam of the SDK (docs/testing.md).
// The mock's built-in /test/task and /test/task/status endpoints stand in
// for the real NAS's long-running operations, whose shapes are provisional
// until captured (S1+).

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestTaskStatus(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// Create a task and poll its status explicitly.
	var created struct {
		TaskID string `json:"task_id"`
	}
	if err := c.Post(context.Background(), "/v1/test/task", nil, &created); err != nil {
		t.Fatalf("create: %v", err)
	}
	task := client.NewTask(c, created.TaskID, "/v1/test/task/status")

	st, err := task.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.ID != created.TaskID {
		t.Errorf("ID = %q, want %q", st.ID, created.TaskID)
	}
	if st.Status != client.TaskRunning {
		t.Errorf("Status = %q, want %q", st.Status, client.TaskRunning)
	}

	// Completing the task surfaces success and the result.
	s.Task(created.TaskID).Complete(map[string]any{"done": true})
	st, err = task.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Status != client.TaskSuccess {
		t.Errorf("Status = %q, want %q", st.Status, client.TaskSuccess)
	}
	if st.Progress != 100 {
		t.Errorf("Progress = %d, want 100", st.Progress)
	}
	var result struct {
		Done bool `json:"done"`
	}
	if err := json.Unmarshal(st.Result, &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if !result.Done {
		t.Error("result.done = false, want true")
	}
}

// TestNewTaskFunc covers the function-backed status path (issue #19): a
// task whose status is fetched by a caller-supplied function, used by
// domain packages whose status endpoint is not a task_id query.
func TestNewTaskFunc(t *testing.T) {
	calls := 0
	task := client.NewTaskFunc(nil, "t1", func(context.Context) (client.TaskStatus, error) {
		calls++
		if calls < 3 {
			return client.TaskStatus{ID: "t1", Status: client.TaskRunning, Progress: 50}, nil
		}
		return client.TaskStatus{ID: "t1", Status: client.TaskSuccess, Progress: 100}, nil
	}, client.WithPollInterval(time.Millisecond))

	if got := task.ID(); got != "t1" {
		t.Errorf("ID = %q, want t1", got)
	}
	st, err := task.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Status != client.TaskRunning || st.Progress != 50 {
		t.Errorf("Status = %+v, want running at 50", st)
	}
	if _, err := task.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if calls != 3 {
		t.Errorf("poll calls = %d, want 3", calls)
	}
}

func TestTaskWait(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	var created struct {
		TaskID string `json:"task_id"`
	}
	if err := c.Post(context.Background(), "/v1/test/task", nil, &created); err != nil {
		t.Fatalf("create: %v", err)
	}
	task := client.NewTask(c, created.TaskID, "/v1/test/task/status", client.WithPollInterval(10*time.Millisecond))

	// Complete the task once Wait's first poll has been served: Wait must
	// keep polling until the task reaches a terminal state.
	go func() {
		deadline := time.Now().Add(2 * time.Second)
		for s.TaskStatusCount() < 1 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		s.Task(created.TaskID).Complete(map[string]any{"done": true})
	}()

	result, err := task.Wait(context.Background())
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	var res struct {
		Done bool `json:"done"`
	}
	if err := json.Unmarshal(result, &res); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if !res.Done {
		t.Error("result.done = false, want true")
	}
	if n := s.TaskStatusCount(); n < 2 {
		t.Errorf("status polls = %d, want >= 2 (Wait must poll repeatedly)", n)
	}
}

func TestTaskWaitAlreadyDone(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	var created struct {
		TaskID string `json:"task_id"`
	}
	if err := c.Post(context.Background(), "/v1/test/task", nil, &created); err != nil {
		t.Fatalf("create: %v", err)
	}
	s.Task(created.TaskID).Complete(map[string]any{"done": true})

	// A task that already finished returns on the first poll.
	task := client.NewTask(c, created.TaskID, "/v1/test/task/status", client.WithPollInterval(10*time.Millisecond))
	result, err := task.Wait(context.Background())
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	var res struct {
		Done bool `json:"done"`
	}
	if err := json.Unmarshal(result, &res); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if !res.Done {
		t.Error("result.done = false, want true")
	}
}

func TestTaskWaitFailed(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	var created struct {
		TaskID string `json:"task_id"`
	}
	if err := c.Post(context.Background(), "/v1/test/task", nil, &created); err != nil {
		t.Fatalf("create: %v", err)
	}
	s.Task(created.TaskID).Fail("disk full")

	// The context timeout bounds the red phase: without failed-task
	// handling, Wait would poll forever.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	task := client.NewTask(c, created.TaskID, "/v1/test/task/status", client.WithPollInterval(10*time.Millisecond))
	_, err := task.Wait(ctx)
	if err == nil {
		t.Fatal("Wait: want error, got nil")
	}
	var taskErr *client.TaskFailedError
	if !errors.As(err, &taskErr) {
		t.Fatalf("error = %T, want *client.TaskFailedError", err)
	}
	if taskErr.Code != client.CodeTaskFailed {
		t.Errorf("Code = %d, want %d", taskErr.Code, client.CodeTaskFailed)
	}
	if taskErr.Msg != "disk full" {
		t.Errorf("Msg = %q, want disk full", taskErr.Msg)
	}
	// The typed error unwraps to the generic *client.Error.
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
}

func TestTaskWaitContextCancel(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	var created struct {
		TaskID string `json:"task_id"`
	}
	if err := c.Post(context.Background(), "/v1/test/task", nil, &created); err != nil {
		t.Fatalf("create: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	task := client.NewTask(c, created.TaskID, "/v1/test/task/status", client.WithPollInterval(10*time.Millisecond))

	// Cancel while Wait is polling: Wait must return promptly.
	go func() {
		deadline := time.Now().Add(2 * time.Second)
		for s.TaskStatusCount() < 1 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		cancel()
	}()

	start := time.Now()
	_, err := task.Wait(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Wait: error = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Wait took %v after cancellation, want a prompt return", elapsed)
	}
}

func TestTaskWaitStatusError(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// An unknown task id: the status endpoint answers 404, and Wait must
	// surface it instead of polling forever.
	task := client.NewTask(c, "nope", "/v1/test/task/status", client.WithPollInterval(10*time.Millisecond))
	_, err := task.Wait(context.Background())
	if err == nil {
		t.Fatal("Wait: want error, got nil")
	}
	var notFound *client.NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("error = %T, want *client.NotFoundError", err)
	}
	if notFound.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", notFound.Code, client.CodeNotFound)
	}
}

// newFileTask creates a file task through the mock's cpOrMvPath — the
// realistic path for list-based polling, since the desktop task list is
// the only status source for file tasks — and returns its id.
func newFileTask(t *testing.T, c *client.Client) string {
	t.Helper()
	var created struct {
		TaskID string `json:"task_id"`
	}
	body := map[string]any{
		"dst":  "/volume1/ugtest16/sub1",
		"src":  []string{"/volume1/ugtest16/hello.txt"},
		"type": true, // move
	}
	if err := c.Post(context.Background(), "/v2/filemgr/cpOrMvPath", body, &created); err != nil {
		t.Fatalf("cpOrMvPath: %v", err)
	}
	return created.TaskID
}

func TestTaskListStatus(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	id := newFileTask(t, c)
	task := client.NewTaskList(c, id, client.WithPollInterval(10*time.Millisecond))

	st, err := task.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.ID != id {
		t.Errorf("ID = %q, want %q", st.ID, id)
	}
	if st.Status != client.TaskRunning {
		t.Errorf("Status = %q, want %q", st.Status, client.TaskRunning)
	}

	// Completing the task surfaces success and the result.
	s.Task(id).Complete(map[string]any{"done": true})
	st, err = task.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Status != client.TaskSuccess {
		t.Errorf("Status = %q, want %q", st.Status, client.TaskSuccess)
	}
	var result struct {
		Done bool `json:"done"`
	}
	if err := json.Unmarshal(st.Result, &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if !result.Done {
		t.Error("result.done = false, want true")
	}
}

func TestTaskListWait(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	id := newFileTask(t, c)
	task := client.NewTaskList(c, id, client.WithPollInterval(10*time.Millisecond))

	// Complete the task once Wait's first list poll has been served: Wait
	// must keep polling until the task reaches a terminal state.
	go func() {
		deadline := time.Now().Add(2 * time.Second)
		for s.TaskListCount() < 1 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		s.Task(id).Complete(map[string]any{"done": true})
	}()

	result, err := task.Wait(context.Background())
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	var res struct {
		Done bool `json:"done"`
	}
	if err := json.Unmarshal(result, &res); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if !res.Done {
		t.Error("result.done = false, want true")
	}
	if n := s.TaskListCount(); n < 2 {
		t.Errorf("list polls = %d, want >= 2 (Wait must poll repeatedly)", n)
	}
}

func TestTaskListWaitFailed(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	id := newFileTask(t, c)
	s.Task(id).Fail("disk full")

	// The context timeout bounds the red phase: without failed-task
	// handling, Wait would poll forever.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	task := client.NewTaskList(c, id, client.WithPollInterval(10*time.Millisecond))
	_, err := task.Wait(ctx)
	if err == nil {
		t.Fatal("Wait: want error, got nil")
	}
	var taskErr *client.TaskFailedError
	if !errors.As(err, &taskErr) {
		t.Fatalf("error = %T, want *client.TaskFailedError", err)
	}
	if taskErr.Code != client.CodeTaskFailed {
		t.Errorf("Code = %d, want %d", taskErr.Code, client.CodeTaskFailed)
	}
	if taskErr.Msg != "disk full" {
		t.Errorf("Msg = %q, want disk full", taskErr.Msg)
	}
}

func TestTaskListStatusMapping(t *testing.T) {
	cases := []struct {
		status int
		want   string
	}{
		{client.TaskListPending, client.TaskRunning},
		{client.TaskListRunning, client.TaskRunning},
		{client.TaskListPaused, client.TaskRunning},
		{client.TaskListCompleted, client.TaskSuccess},
		{client.TaskListFailed, client.TaskFailed},
		{99, client.TaskRunning}, // unknown = non-terminal, keep polling
	}
	for _, tc := range cases {
		if got := client.TaskListStatus(tc.status); got != tc.want {
			t.Errorf("TaskListStatus(%d) = %q, want %q", tc.status, got, tc.want)
		}
	}
}
