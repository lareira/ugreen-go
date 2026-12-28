// Package downloads is the resource package for the download-center domain
// of the UGOS Pro API: queue a URL for the NAS to fetch, list running and
// finished tasks, read the target directory and transfer rates, and remove
// tasks. See docs/api.md for the endpoint inventory and
// docs/domains/downloads.md for the per-domain documentation.
package downloads

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// notFoundHint adds the Download Center prerequisite to a 404. A NAS
// without the Download Center app (com.ugreen.downloadmgr) answers every
// download endpoint with a bare 404, which is otherwise indistinguishable
// from a wrong route (issue #85). The wrapped error keeps *client.NotFoundError
// reachable through errors.As.
func notFoundHint(err error) error {
	var nf *client.NotFoundError
	if errors.As(err, &nf) {
		return fmt.Errorf("downloads: the Download Center app (com.ugreen.downloadmgr) is not installed or unavailable on this NAS: %w", err)
	}
	return err
}

// Path is the configured target directory (GET
// /v1/downloadCenter/download/getPath).
type Path struct {
	Path           string `json:"path"`
	PathDisplay    string `json:"path_display"`
	PathIsValidity bool   `json:"path_is_validity"`
	AvailableSize  int64  `json:"available_size"`
}

// Speed is the aggregate transfer rate and task counts (GET
// /v1/downloadCenter/download/globalSpeed).
type Speed struct {
	DownloadSpeed  int64 `json:"download_speed"`
	UploadSpeed    int64 `json:"upload_speed"`
	DownloadingNum int   `json:"downloading_num"`
	CompletedNum   int   `json:"completed_num"`
}

// State is the download center's global state: the target directory and the
// current rates and task counts.
type State struct {
	Path  Path  `json:"path"`
	Speed Speed `json:"speed"`
}

// Task is one download task, running or finished. A running task and a
// finished one report different keys, so every field defaults: a finished
// task omits DownloadedSize and the running-only fields, and a running task
// omits DownloadCompletedTime, UploadedSize, SeedingStatus, and IsZipMode.
type Task struct {
	ID                    int     `json:"id"`
	TaskID                string  `json:"task_id"`
	DownloadFileName      string  `json:"download_file_name"`
	DownloadURL           string  `json:"download_url"`
	SaveDir               string  `json:"save_dir"`
	TotalSize             int64   `json:"total_size"`
	DownloadedSize        int64   `json:"downloaded_size"`
	DownloadSpeed         int64   `json:"download_speed"`
	TaskStatus            int     `json:"task_status"`
	ErrorCode             int     `json:"error_code"`
	Plan                  float64 `json:"plan"`
	RemainingTime         int64   `json:"remaining_time"`
	CreatedAt             string  `json:"created_at"`
	DownloadCompletedTime int64   `json:"download_completed_time"`
	Uname                 string  `json:"uname"`
	LinkType              int     `json:"link_type"`
	UploadedSize          int64   `json:"uploaded_size"`
	SeedingStatus         int     `json:"seeding_status"`
	IsZipMode             bool    `json:"is_zip_mode"`
}

// Failed reports whether UGOS recorded a failure for the task. A non-zero
// error_code is the failure signal; error code 9 appears for a URL the NAS
// cannot reach.
func (t Task) Failed() bool { return t.ErrorCode != 0 }

// Done reports whether the task has finished successfully.
func (t Task) Done() bool {
	return t.ErrorCode == 0 && t.DownloadCompletedTime > 0
}

// Percent returns the task's progress in whole percent, preferring UGOS's
// own plan value and falling back to the byte counts.
func (t Task) Percent() int {
	if t.Plan > 0 {
		return int(t.Plan)
	}
	if t.TotalSize > 0 && t.DownloadedSize > 0 {
		return int(t.DownloadedSize * 100 / t.TotalSize)
	}
	return 0
}

// pageSize is the page size the SDK requests from the download listings. The
// SDK follows the pages until the reported total is reached.
const pageSize = 500

// listPage is the data of one download listing page. Result is null rather
// than [] when the page holds no tasks.
type listPage struct {
	Result []Task `json:"result"`
	Total  int    `json:"total"`
}

// Target fetches the configured target directory and its free space (GET
// /v1/downloadCenter/download/getPath).
func Target(ctx context.Context, c *client.Client) (*Path, error) {
	var out Path
	if err := c.Get(ctx, "/v1/downloadCenter/download/getPath", nil, &out); err != nil {
		return nil, notFoundHint(err)
	}
	return &out, nil
}

// GlobalSpeed fetches the aggregate transfer rate and task counts (GET
// /v1/downloadCenter/download/globalSpeed).
func GlobalSpeed(ctx context.Context, c *client.Client) (*Speed, error) {
	var out Speed
	if err := c.Get(ctx, "/v1/downloadCenter/download/globalSpeed", nil, &out); err != nil {
		return nil, notFoundHint(err)
	}
	return &out, nil
}

// Status fetches the target directory and the current rates and counts.
func Status(ctx context.Context, c *client.Client) (*State, error) {
	path, err := Target(ctx, c)
	if err != nil {
		return nil, err
	}
	speed, err := GlobalSpeed(ctx, c)
	if err != nil {
		return nil, err
	}
	return &State{Path: *path, Speed: *speed}, nil
}

// List fetches every running download task (GET
// /v1/downloadCenter/download/getListV3), following the pages until the
// reported total is reached.
func List(ctx context.Context, c *client.Client) ([]Task, error) {
	return list(ctx, c, "/v1/downloadCenter/download/getListV3")
}

// Completed fetches every finished download task (GET
// /v1/downloadCenter/complete/getListV2), following the pages until the
// reported total is reached.
func Completed(ctx context.Context, c *client.Client) ([]Task, error) {
	return list(ctx, c, "/v1/downloadCenter/complete/getListV2")
}

// All fetches every running task and then every finished task.
func All(ctx context.Context, c *client.Client) ([]Task, error) {
	running, err := List(ctx, c)
	if err != nil {
		return nil, err
	}
	done, err := Completed(ctx, c)
	if err != nil {
		return nil, err
	}
	return append(running, done...), nil
}

// list fetches every page of one download listing.
func list(ctx context.Context, c *client.Client, path string) ([]Task, error) {
	var all []Task
	for page := 1; ; page++ {
		var out listPage
		query := url.Values{
			"page":  {strconv.Itoa(page)},
			"limit": {strconv.Itoa(pageSize)},
		}
		if err := c.Get(ctx, path, query, &out); err != nil {
			return nil, notFoundHint(err)
		}
		all = append(all, out.Result...)
		if len(out.Result) < pageSize || (out.Total > 0 && len(all) >= out.Total) {
			break
		}
	}
	return all, nil
}

// taskRef identifies the task a queued URL created. The add response may
// carry an id or task_id; when it carries neither, the task is found by its
// URL. The fields are matched in that order.
type taskRef struct {
	id      int
	taskID  string
	url     string
	exclude map[int]struct{} // ids that carried the URL before Add queued the task
}

// handleID is the id reported by the task handle.
func (r taskRef) handleID() string {
	if r.taskID != "" {
		return r.taskID
	}
	if r.id != 0 {
		return strconv.Itoa(r.id)
	}
	return r.url
}

// findTask resolves the task a ref names, preferring the numeric id, then the
// task id, then the URL. When several tasks share a URL the newest (highest
// id) wins.
func findTask(tasks []Task, ref taskRef) *Task {
	var best *Task
	for i := range tasks {
		t := &tasks[i]
		// Match on the strongest identifier only. OR-ing them would let an
		// older same-URL task satisfy the URL fallback while the newly queued
		// task (with a known id) has not appeared yet, and Wait could return
		// on that older task.
		match := false
		switch {
		case ref.id != 0:
			match = t.ID == ref.id
		case ref.taskID != "":
			match = t.TaskID == ref.taskID
		case ref.url != "":
			_, seen := ref.exclude[t.ID]
			match = t.DownloadURL == ref.url && !seen
		}
		if match && (best == nil || t.ID > best.ID) {
			best = t
		}
	}
	return best
}

// taskStatus polls both download listings and reports the referenced task's
// state. A task missing from both listings is still running: the first poll
// can race the task's appearance, so absence is not a failure.
func taskStatus(ctx context.Context, c *client.Client, ref taskRef) (client.TaskStatus, error) {
	running, err := List(ctx, c)
	if err != nil {
		return client.TaskStatus{}, err
	}
	done, err := Completed(ctx, c)
	if err != nil {
		return client.TaskStatus{}, err
	}
	t := findTask(append(running, done...), ref)
	if t == nil {
		return client.TaskStatus{ID: ref.handleID(), Status: client.TaskRunning}, nil
	}
	st := client.TaskStatus{ID: ref.handleID(), Status: client.TaskRunning, Progress: t.Percent()}
	switch {
	case t.Failed():
		st.Status = client.TaskFailed
		st.Msg = fmt.Sprintf("download failed with error code %d", t.ErrorCode)
	case t.Done():
		st.Status = client.TaskSuccess
	}
	return st, nil
}

// multipartForm encodes fields as a multipart/form-data body and returns it
// with the matching Content-Type. The download add endpoint takes a multipart
// body, not JSON.
func multipartForm(fields url.Values) ([]byte, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for key, values := range fields {
		for _, value := range values {
			if err := mw.WriteField(key, value); err != nil {
				return nil, "", fmt.Errorf("downloads: encode form field %q: %w", key, err)
			}
		}
	}
	if err := mw.Close(); err != nil {
		return nil, "", fmt.Errorf("downloads: close multipart body: %w", err)
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}

// urlTaskIDs returns the ids of the tasks already carrying the URL, across
// both listings. Add snapshots them before queueing so the URL fallback (used
// when the add response does not identify the task) cannot match an older
// task with the same URL.
func urlTaskIDs(ctx context.Context, c *client.Client, downloadURL string) (map[int]struct{}, error) {
	tasks, err := All(ctx, c)
	if err != nil {
		return nil, err
	}
	ids := make(map[int]struct{})
	for _, t := range tasks {
		if t.DownloadURL == downloadURL {
			ids[t.ID] = struct{}{}
		}
	}
	return ids, nil
}

// Add queues a URL for the NAS to fetch (POST
// /v1/downloadCenter/download/add, multipart/form-data). The operation is
// asynchronous: Add returns a task handle polled through both download
// listings; callers block on completion with Wait. A non-zero task error is
// reported by Wait as a *client.TaskFailedError. SaveDir is the target
// directory; an empty value uses the download center's configured path. The
// add response's shape is not pinned by a capture, and this write endpoint is
// not yet live-verified by this repo's tests.
func Add(ctx context.Context, c *client.Client, downloadURL, saveDir string, opts ...client.TaskOption) (*client.Task, error) {
	downloadURL = strings.TrimSpace(downloadURL)
	saveDir = strings.TrimSpace(saveDir)
	var v validate.Validator
	v.Required("download_url", downloadURL)
	if err := v.Err(); err != nil {
		return nil, err
	}
	if saveDir == "" {
		target, err := Target(ctx, c)
		if err != nil {
			return nil, err
		}
		saveDir = strings.TrimSpace(target.Path)
	}
	v.Required("save_dir", saveDir)
	if err := v.Err(); err != nil {
		return nil, err
	}
	// Snapshot the tasks that already carry this URL before queueing: the add
	// response may carry no id, and the URL fallback must not bind Wait to an
	// older task while the new one is still appearing.
	existing, err := urlTaskIDs(ctx, c, downloadURL)
	if err != nil {
		return nil, err
	}
	form := url.Values{
		"is_batch":     {"false"},
		"save_dir":     {saveDir},
		"download_url": {downloadURL},
	}
	body, contentType, err := multipartForm(form)
	if err != nil {
		return nil, err
	}
	var raw json.RawMessage
	headers := http.Header{"Content-Type": {contentType}}
	if err := c.DoRaw(ctx, http.MethodPost, "/v1/downloadCenter/download/add", body, nil, headers, &raw); err != nil {
		return nil, notFoundHint(err)
	}
	// The add response's shape is not pinned by a capture: it may carry an id
	// or task_id, and it may be null. Parse those two fields when they are
	// there and fall back to matching by URL in the listings.
	var created struct {
		ID     int    `json:"id"`
		TaskID string `json:"task_id"`
	}
	_ = json.Unmarshal(raw, &created)
	ref := taskRef{id: created.ID, taskID: created.TaskID, url: downloadURL, exclude: existing}
	return client.NewTaskFunc(c, ref.handleID(), func(ctx context.Context) (client.TaskStatus, error) {
		return taskStatus(ctx, c, ref)
	}, opts...), nil
}

// Remove deletes a download task (DELETE
// /v1/downloadCenter/download/deleteTask). ID is the numeric id from the
// listing, not the task_id string, which the endpoint rejects. deleteFile
// also removes what the task already fetched; running marks the task as still
// in flight rather than finished (the wire field is is_download).
func Remove(ctx context.Context, c *client.Client, id int, deleteFile, running bool) error {
	if id <= 0 {
		return &validate.Error{Fields: []validate.FieldError{
			{Field: "id", Msg: "must be a positive integer"},
		}}
	}
	query := url.Values{
		"ids":         {strconv.Itoa(id)},
		"delete_file": {strconv.FormatBool(deleteFile)},
		"is_download": {strconv.FormatBool(running)},
	}
	return notFoundHint(c.Delete(ctx, "/v1/downloadCenter/download/deleteTask", query, nil))
}
