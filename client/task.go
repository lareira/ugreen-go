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

// Desktop task list statuses (GET /v1/desktop/task/list), captured from
// UGOS Pro 1.17.0.0095: 3 = completed (is_completed: true); 0/1/2/4 are
// inferred as pending/running/paused/failed.
const (
	TaskListPending   = 0
	TaskListRunning   = 1
	TaskListPaused    = 2
	TaskListCompleted = 3
	TaskListFailed    = 4
)

// defaultTaskListTypes is the type filter of the desktop task list the web
// UI polls, captured from UGOS Pro 1.17.0.0095. File tasks are types 1
// (copy) and 2 (move).
const defaultTaskListTypes = "1,2,3,4,5,22,27,28"

// TaskListStatus maps a numeric desktop-task-list status to the string
// status constants (TaskRunning/TaskSuccess/TaskFailed). Unknown values
// map to TaskRunning: they are non-terminal, so Wait keeps polling.
func TaskListStatus(status int) string {
	switch status {
	case TaskListCompleted:
		return TaskSuccess
	case TaskListFailed:
		return TaskFailed
	default:
		return TaskRunning
	}
}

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
// (e.g. a file move/copy, an app install/uninstall) return a *Task
// instead of blocking; callers either block on completion with Wait or
// poll explicitly with Status.
type Task struct {
	c    *Client
	id   string
	path string // status endpoint path, e.g. "/test/task/status"
	poll time.Duration

	// pollFn, when set, fetches the task's current status. Domain
	// packages use it when the status endpoint is not a simple
	// GET ?task_id= (e.g. app install/uninstall, which poll
	// POST /v1/app/service/status).
	pollFn func(ctx context.Context) (TaskStatus, error)

	// list, when true, polls the desktop task list endpoint (path) and
	// finds the task by id, mapping the numeric status to the string
	// constants (TaskListStatus). The real NAS's file tasks (move/copy)
	// are only observable through the list; the single-status path is the
	// mock's contract (issue #7).
	list  bool
	types string // desktop task list type filter, e.g. "1,2,3,4,5,22,27,28"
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

// NewTaskList returns a handle for the task with the given id, polled via
// the desktop task list endpoint (GET /v1/desktop/task/list). The real
// NAS's file tasks (move/copy) are only observable through the list —
// there is no per-task status endpoint — so domain packages use this for
// long-running file operations. The list is filtered by type (see
// WithTaskTypes); the task is found by id and its numeric status is mapped
// to the string constants (TaskListStatus).
func NewTaskList(c *Client, id string, opts ...TaskOption) *Task {
	o := taskOptions{poll: defaultTaskPollInterval, types: defaultTaskListTypes}
	for _, opt := range opts {
		opt(&o)
	}
	if o.poll <= 0 {
		o.poll = defaultTaskPollInterval
	}
	return &Task{c: c, id: id, path: "/v1/desktop/task/list", poll: o.poll, list: true, types: o.types}
}

// NewTaskFunc returns a handle for the task with the given id, polled via
// the given function. The function fetches the task's current status;
// domain packages use it when the status endpoint is not a simple
// GET ?task_id= — e.g. app install/uninstall, which poll
// POST /v1/app/service/status (issue #19). The function must return a
// TaskStatus with a terminal Status (TaskSuccess/TaskFailed) when the
// operation is done; Wait blocks until then.
func NewTaskFunc(c *Client, id string, poll func(ctx context.Context) (TaskStatus, error), opts ...TaskOption) *Task {
	o := taskOptions{poll: defaultTaskPollInterval}
	for _, opt := range opts {
		opt(&o)
	}
	if o.poll <= 0 {
		o.poll = defaultTaskPollInterval
	}
	return &Task{c: c, id: id, poll: o.poll, pollFn: poll}
}

// ID returns the task's id, as reported by the operation that created it
// (e.g. the task_id of a file move/copy). Callers use it to correlate the
// handle with other sources (logs, the mock, the desktop task list).
func (t *Task) ID() string { return t.id }

// TaskOption configures a Task.
type TaskOption func(*taskOptions)

type taskOptions struct {
	poll  time.Duration
	types string
}

// WithPollInterval sets how often Wait polls the status endpoint. The
// default is 1s; values <= 0 fall back to the default.
func WithPollInterval(d time.Duration) TaskOption {
	return func(o *taskOptions) { o.poll = d }
}

// WithTaskTypes sets the type filter of the desktop task list polling
// (GET /v1/desktop/task/list?type=...). The default is the captured value
// "1,2,3,4,5,22,27,28"; file tasks are types 1 (copy) and 2 (move).
func WithTaskTypes(types string) TaskOption {
	return func(o *taskOptions) { o.types = types }
}

// Status fetches the task's current status. Callers that want to poll
// explicitly can call it in their own loop; Wait blocks until the task
// reaches a terminal state.
func (t *Task) Status(ctx context.Context) (TaskStatus, error) {
	if t.pollFn != nil {
		return t.pollFn(ctx)
	}
	if t.list {
		return t.statusList(ctx)
	}
	var st TaskStatus
	err := t.c.Get(ctx, t.path, url.Values{"task_id": {t.id}}, &st)
	return st, err
}

// statusList polls the desktop task list and finds the task by id. A task
// missing from the list is reported as running: the first poll can race
// the task's appearance in the list, so a missing id is not a failure —
// Wait keeps polling until the task shows up (or the caller's context
// expires).
func (t *Task) statusList(ctx context.Context) (TaskStatus, error) {
	var out struct {
		Result []desktopTask `json:"result"`
	}
	query := url.Values{"type": {t.types}}
	if err := t.c.Get(ctx, t.path, query, &out); err != nil {
		return TaskStatus{}, err
	}
	for _, dt := range out.Result {
		if dt.ID != t.id {
			continue
		}
		st := TaskStatus{
			ID:       dt.ID,
			Status:   TaskListStatus(dt.Status),
			Progress: dt.Progress.Percent,
			Msg:      dt.ErrorMsg,
		}
		if dt.IsCompleted {
			st.Result = dt.CompleteInfo
		}
		return st, nil
	}
	return TaskStatus{ID: t.id, Status: TaskRunning}, nil
}

// desktopTask is the wire shape of one entry of the desktop task list
// (GET /v1/desktop/task/list), captured from UGOS Pro 1.17.0.0095.
type desktopTask struct {
	ID           string          `json:"id"`
	Status       int             `json:"status"`
	IsRunning    bool            `json:"is_running"`
	IsCompleted  bool            `json:"is_completed"`
	ErrorMsg     string          `json:"error_msg"`
	Progress     desktopProgress `json:"progress"`
	CompleteInfo json.RawMessage `json:"complete_info"`
}

// desktopProgress is the progress section of a desktop task list entry.
type desktopProgress struct {
	Percent int `json:"percent"`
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
