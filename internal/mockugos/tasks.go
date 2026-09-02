package mockugos

import (
	"encoding/json"
	"net/http"

	"github.com/lareira/ugreen-go/client"
)

// Task statuses.
const (
	taskRunning = "running"
	taskSuccess = "success"
	taskFailed  = "failed"
)

// Task is a handle to an async task in the mock. Tasks start in the
// "running" state; tests drive them to a terminal state with Complete or
// Fail.
type Task struct {
	s        *Server
	id       string
	status   string
	progress int
	result   json.RawMessage
	errMsg   string
	taskType int    // desktop task list type: 1 = copy, 2 = move
	onDone   func() // applied when the task completes (Complete)
}

// Complete marks the task as successful with the given result. When the
// task carries a completion hook (e.g. a file move/copy that must be
// applied), the hook runs after the status is set.
func (t *Task) Complete(result any) {
	b, err := json.Marshal(result)
	if err != nil {
		t.s.t.Fatalf("mockugos: marshal task result: %v", err)
	}
	t.s.mu.Lock()
	t.status = taskSuccess
	t.progress = 100
	t.result = b
	onDone := t.onDone
	t.s.mu.Unlock()
	if onDone != nil {
		onDone()
	}
}

// Fail marks the task as failed with the given message.
func (t *Task) Fail(msg string) {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	t.status = taskFailed
	t.errMsg = msg
}

// IsRunning reports whether the task is still in the running state.
func (t *Task) IsRunning() bool {
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	return t.status == taskRunning
}

// handleTaskCreate serves POST /test/task: it creates a task in the
// "running" state and returns {"task_id": "task-N"}.
func (s *Server) handleTaskCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	id := s.newTaskID()
	t := &Task{s: s, id: id, status: taskRunning}
	s.tasks[id] = t
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"task_id": id}, s.elapsed())
}

// handleTaskStatus serves GET /test/task/status?task_id=...: it returns
// {"task_id", "status", "progress"}, plus "result" on success and "msg" on
// failure.
func (s *Server) handleTaskStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	id := r.URL.Query().Get("task_id")
	s.mu.Lock()
	t, ok := s.tasks[id]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "task not found")
		return
	}
	s.taskStatusCount++
	data := map[string]any{
		"task_id":  t.id,
		"status":   t.status,
		"progress": t.progress,
	}
	if t.status == taskSuccess {
		data["result"] = t.result
	}
	if t.status == taskFailed {
		data["msg"] = t.errMsg
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", data, s.elapsed())
}
