package client

import (
	"context"
	"encoding/json"
	"net/url"
	"time"
)

// Task statuses reported by the status endpoint. The status strings are the
// mock's contract, provisional until the real shapes are captured and
// verified (S1+).
const (
	TaskRunning = "running"
	TaskSuccess = "success"
	TaskFailed  = "failed"
)

// defaultTaskPollInterval is how often Wait polls the status endpoint when
// no WithPollInterval option is given.
const defaultTaskPollInterval = time.Second

// TaskStatus is the current state of an async task, as reported by the
// status endpoint: {task_id, status, progress}, plus "result" on success
// and "msg" on failure. The shape is the mock's contract, provisional
// until the real shape is captured and verified (S1+).
type TaskStatus struct {
	ID       string          `json:"task_id"`
	Status   string          `json:"status"`
	Progress int             `json:"progress"`
	Result   json.RawMessage `json:"result,omitempty"`
	Msg      string          `json:"msg,omitempty"`
}

// Task is a handle to a long-running operation. Long-running operations
// (e.g. volume creation) return a *Task instead of blocking; callers
// either block on completion with Wait or poll explicitly with Status.
type Task struct {
	c    *Client
	id   string
	path string // status endpoint path, e.g. "/test/task/status"
	poll time.Duration
}

// NewTask returns a handle for the task with the given id, polled via the
// given status path. The status path is the endpoint that answers
// ?task_id=<id> with a TaskStatus; domain packages pass their own (the
// mock's is "/test/task/status", provisional until the real shapes are
// captured).
func NewTask(c *Client, id, path string, opts ...TaskOption) *Task {
	o := taskOptions{poll: defaultTaskPollInterval}
	for _, opt := range opts {
		opt(&o)
	}
	if o.poll <= 0 {
		o.poll = defaultTaskPollInterval
	}
	return &Task{c: c, id: id, path: path, poll: o.poll}
}

// TaskOption configures a Task.
type TaskOption func(*taskOptions)

type taskOptions struct {
	poll time.Duration
}

// WithPollInterval sets how often Wait polls the status endpoint. The
// default is 1s; values <= 0 fall back to the default.
func WithPollInterval(d time.Duration) TaskOption {
	return func(o *taskOptions) { o.poll = d }
}

// Status fetches the task's current status. Callers that want to poll
// explicitly can call it in their own loop; Wait blocks until the task
// reaches a terminal state.
func (t *Task) Status(ctx context.Context) (TaskStatus, error) {
	var st TaskStatus
	err := t.c.Get(ctx, t.path, url.Values{"task_id": {t.id}}, &st)
	return st, err
}

// Wait blocks until the task reaches a terminal state, polling the status
// endpoint every poll interval. On success it returns the task's result;
// on failure it returns a *TaskFailedError carrying the task's message
// (see errors.go). It honours ctx cancellation: when ctx is done, it
// returns ctx.Err().
func (t *Task) Wait(ctx context.Context) (json.RawMessage, error) {
	for {
		st, err := t.Status(ctx)
		if err != nil {
			return nil, err
		}
		switch st.Status {
		case TaskSuccess:
			return st.Result, nil
		case TaskFailed:
			// The status endpoint reports failure in its data (status:
			// "failed", msg: ...) with a 200 envelope, so the task-failed
			// error (5000) is synthesized here. If the real NAS instead
			// reports failure through the envelope, Do already maps 5000
			// via classifyError — both wire shapes surface the same
			// *TaskFailedError.
			return nil, classifyError(CodeTaskFailed, st.Msg, "")
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(t.poll):
		}
	}
}
