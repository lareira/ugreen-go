package mockugos

// Download-center endpoints of the mock (issue #23), following the
// reconstructed wire contract of the download app (`com.ugreen.downloadmgr`)
// documented in docs/domains/downloads.md: the target directory and global
// speed reads, the running and completed listings, and the multipart add and
// query-string delete. The write side follows the reconstruction from
// metaneutrons/ugos-cli, verified there against a live NAS; this repo's
// env-gated integration tests are the live verification step.
//
// The listings answer {result, total}; result is null rather than [] when a
// page holds no tasks, as on the real NAS. Adding a URL creates a running
// task that tests drive to a terminal state with CompleteDownload or
// FailDownload, mirroring how the client's Wait polls the listing.

import (
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/lareira/ugreen-go/client"
)

// downloadErr is one download endpoint's failure knob.
type downloadErr struct {
	code int
	msg  string
}

// defaultDownloadPath returns the configured target directory.
func defaultDownloadPath() map[string]any {
	return map[string]any{
		"path":             "/volume1/download",
		"path_display":     "Shared Folder/download",
		"path_is_validity": true,
		"available_size":   int64(15396562034688),
	}
}

// defaultDownloadSpeed returns the initial rates and task counts.
func defaultDownloadSpeed() map[string]any {
	return map[string]any{
		"download_speed":  1048576,
		"upload_speed":    0,
		"downloading_num": 1,
		"completed_num":   1,
	}
}

// defaultRunningDownloads returns one task in flight.
func defaultRunningDownloads() []map[string]any {
	return []map[string]any{
		downloadEntry(1, "task-1", "https://example.org/big.iso", "/volume1/download"),
	}
}

// defaultCompletedDownloads returns one finished task.
func defaultCompletedDownloads() []map[string]any {
	t := downloadEntry(2, "task-2", "https://example.org/done.iso", "/volume1/download")
	t["downloaded_size"] = int64(5000)
	t["total_size"] = int64(5000)
	t["plan"] = 100.0
	t["download_completed_time"] = int64(1766182462)
	return []map[string]any{t}
}

// downloadEntry builds one running download task in the captured shape.
func downloadEntry(id int, taskID, downloadURL, saveDir string) map[string]any {
	name := path.Base(strings.TrimSuffix(downloadURL, "/"))
	if name == "." || name == "/" || name == "" {
		name = "download"
	}
	return map[string]any{
		"id": id, "task_id": taskID, "download_file_name": name,
		"download_url": downloadURL, "save_dir": saveDir,
		"total_size": int64(1048576), "downloaded_size": int64(0),
		"download_speed": int64(0), "task_status": 1, "error_code": 0,
		"plan": 0.0, "remaining_time": int64(0),
		"created_at": "2026-12-15T12:00:00Z", "uname": "agent", "link_type": 0,
	}
}

// completeDownloadLocked finishes a running download. The caller holds s.mu.
func (s *Server) completeDownloadLocked(id int) {
	for i, t := range s.downloadRunning {
		if t["id"] != id {
			continue
		}
		s.downloadRunning = append(s.downloadRunning[:i], s.downloadRunning[i+1:]...)
		total, _ := t["total_size"].(int64)
		t["downloaded_size"] = total
		t["download_speed"] = int64(0)
		t["plan"] = 100.0
		t["remaining_time"] = int64(0)
		t["download_completed_time"] = time.Now().Unix()
		s.downloadCompleted = append(s.downloadCompleted, t)
		return
	}
}

// failDownloadLocked fails a running download. The caller holds s.mu.
func (s *Server) failDownloadLocked(id, code int) {
	for i, t := range s.downloadRunning {
		if t["id"] != id {
			continue
		}
		s.downloadRunning = append(s.downloadRunning[:i], s.downloadRunning[i+1:]...)
		t["error_code"] = code
		t["total_size"] = int64(0)
		t["downloaded_size"] = int64(0)
		t["plan"] = 0.0
		t["task_status"] = 4
		s.downloadCompleted = append(s.downloadCompleted, t)
		return
	}
}

// LastDownloadID returns the id of the newest running download the mock
// created, or 0 when none is running. Tests use it to complete or fail a
// task while the CLI or MCP waits.
func (s *Server) LastDownloadID() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.downloadRunning) == 0 {
		return 0
	}
	return s.downloadRunning[len(s.downloadRunning)-1]["id"].(int)
}

// CompleteDownload finishes the download with the given id.
func (s *Server) CompleteDownload(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.completeDownloadLocked(id)
}

// FailDownload fails the download with the given id and error code.
func (s *Server) FailDownload(id, code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failDownloadLocked(id, code)
}

// DownloadRequestCount returns how many times a download endpoint was
// requested. The keys are "path", "speed", "running", "completed", "add",
// and "remove".
func (s *Server) DownloadRequestCount(endpoint string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.downloadCounts[endpoint]
}

// LastDownloadForm returns the multipart form of the last download add, or
// of the last form-bearing endpoint named.
func (s *Server) LastDownloadForm(endpoint string) url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.downloadLastForm[endpoint].Clone()
}

// LastDownloadQuery returns the last query parameters served for a download
// endpoint.
func (s *Server) LastDownloadQuery(endpoint string) url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.downloadLastQuery[endpoint].Clone()
}

// SetDownloadOmitTotal makes the download listings omit the total field, as a
// server that does not report it would. The client must then fall back to the
// short-page rule to know when to stop.
func (s *Server) SetDownloadOmitTotal(omit bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloadOmitTotal = omit
}

// SetDownloadError makes a download endpoint fail with the given UGOS error
// code and message. Pass code 0 to restore success.
func (s *Server) SetDownloadError(endpoint string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloadErrors[endpoint] = downloadErr{code: code, msg: msg}
}

// ClearDownloads empties both download listings.
func (s *Server) ClearDownloads() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloadRunning = []map[string]any{}
	s.downloadCompleted = []map[string]any{}
	s.downloadHidden = []map[string]any{}
}

// SetDownloadAddOmitsID makes the add endpoint answer with null instead of an
// id/task_id, forcing the client to find the queued task by its URL.
func (s *Server) SetDownloadAddOmitsID(omit bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloadOmitAddID = omit
}

// SetDownloadHideAdded makes the add endpoint create the task but leave it out
// of both listings until ShowHiddenDownloads, simulating a task that has not
// appeared yet.
func (s *Server) SetDownloadHideAdded(hide bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloadHideAdded = hide
}

// ShowHiddenDownloads moves the tasks hidden by SetDownloadHideAdded into the
// running listing.
func (s *Server) ShowHiddenDownloads() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloadRunning = append(s.downloadRunning, s.downloadHidden...)
	s.downloadHidden = []map[string]any{}
}

// SeedCompletedDownload adds a finished task with the given URL and returns its
// id, for tests of the URL fallback.
func (s *Server) SeedCompletedDownload(downloadURL string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloadSeq++
	id := s.downloadSeq
	t := downloadEntry(id, fmt.Sprintf("task-%d", id), downloadURL, "/volume1/download")
	t["downloaded_size"] = t["total_size"]
	t["plan"] = 100.0
	t["download_completed_time"] = time.Now().Unix()
	s.downloadCompleted = append(s.downloadCompleted, t)
	return id
}

// SeedRunningDownloads appends n minimal running tasks, for paging tests.
func (s *Server) SeedRunningDownloads(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i < n; i++ {
		s.downloadSeq++
		id := s.downloadSeq
		s.downloadRunning = append(s.downloadRunning,
			downloadEntry(id, fmt.Sprintf("seed-%d", id), fmt.Sprintf("https://example.org/seed-%d.iso", id), "/volume1/download"))
	}
}

// downloadEndpoint records one download endpoint request and returns its
// failure knob.
func (s *Server) downloadEndpoint(endpoint string, query url.Values) (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.downloadCounts[endpoint]++
	if query != nil {
		s.downloadLastQuery[endpoint] = query
	}
	e := s.downloadErrors[endpoint]
	return e.code, e.msg
}

// handleDownloadPath serves GET /v1/downloadCenter/download/getPath.
func (s *Server) handleDownloadPath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	if code, msg := s.downloadEndpoint("path", r.URL.Query()); s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	data := cloneMap(s.downloadPath)
	s.mu.Unlock()
	s.Success(w, data)
}

// handleDownloadGlobalSpeed serves GET /v1/downloadCenter/download/globalSpeed.
func (s *Server) handleDownloadGlobalSpeed(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	if code, msg := s.downloadEndpoint("speed", r.URL.Query()); s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	data := cloneMap(s.downloadSpeed)
	s.mu.Unlock()
	s.Success(w, data)
}

// handleDownloadRunning serves GET /v1/downloadCenter/download/getListV3.
func (s *Server) handleDownloadRunning(w http.ResponseWriter, r *http.Request) {
	s.handleDownloadList(w, r, "running", func() []map[string]any {
		return s.downloadRunning
	})
}

// handleDownloadCompleted serves GET /v1/downloadCenter/complete/getListV2.
func (s *Server) handleDownloadCompleted(w http.ResponseWriter, r *http.Request) {
	s.handleDownloadList(w, r, "completed", func() []map[string]any {
		return s.downloadCompleted
	})
}

// handleDownloadList serves one paginated download listing. result is null
// rather than [] when a page is empty, as on the real NAS.
func (s *Server) handleDownloadList(w http.ResponseWriter, r *http.Request, endpoint string, tasks func() []map[string]any) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	query := r.URL.Query()
	if code, msg := s.downloadEndpoint(endpoint, query); s.failIfSet(w, code, msg) {
		return
	}
	page, _ := strconv.Atoi(query.Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(query.Get("limit"))
	if limit < 1 {
		limit = 20
	}
	s.mu.Lock()
	all := tasks()
	total := len(all)
	start, end := pageBounds(page, limit, total)
	pageTasks := make([]map[string]any, 0, end-start)
	for _, task := range all[start:end] {
		pageTasks = append(pageTasks, cloneMap(task))
	}
	omitTotal := s.downloadOmitTotal
	s.mu.Unlock()
	var result any
	if len(pageTasks) > 0 {
		result = pageTasks
	}
	data := map[string]any{"result": result}
	if !omitTotal {
		data["total"] = total
	}
	s.Success(w, data)
}

// handleDownloadAdd serves POST /v1/downloadCenter/download/add. The body is
// multipart/form-data, not JSON; the form carries is_batch, save_dir, and
// download_url.
func (s *Server) handleDownloadAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	if code, msg := s.downloadEndpoint("add", r.URL.Query()); s.failIfSet(w, code, msg) {
		return
	}
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	form := url.Values{}
	for k, vs := range r.MultipartForm.Value {
		if len(vs) > 0 {
			form.Set(k, vs[0])
		}
	}
	s.mu.Lock()
	s.downloadLastForm["add"] = form
	s.mu.Unlock()
	downloadURL := strings.TrimSpace(form.Get("download_url"))
	saveDir := strings.TrimSpace(form.Get("save_dir"))
	if downloadURL == "" {
		s.Error(w, client.CodeValidation, "download_url is required")
		return
	}
	if saveDir == "" {
		s.Error(w, client.CodeValidation, "save_dir is required")
		return
	}
	s.mu.Lock()
	s.downloadSeq++
	id := s.downloadSeq
	taskID := fmt.Sprintf("task-%d", id)
	entry := downloadEntry(id, taskID, downloadURL, saveDir)
	if s.downloadHideAdded {
		s.downloadHidden = append(s.downloadHidden, entry)
	} else {
		s.downloadRunning = append(s.downloadRunning, entry)
	}
	omitID := s.downloadOmitAddID
	s.mu.Unlock()
	if omitID {
		s.Success(w, nil)
		return
	}
	s.Success(w, map[string]any{"id": id, "task_id": taskID})
}

// handleDownloadRemove serves DELETE
// /v1/downloadCenter/download/deleteTask?ids=...&delete_file=...&is_download=...
func (s *Server) handleDownloadRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	query := r.URL.Query()
	if code, msg := s.downloadEndpoint("remove", query); s.failIfSet(w, code, msg) {
		return
	}
	ids := map[int]bool{}
	for _, raw := range strings.Split(query.Get("ids"), ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		id, err := strconv.Atoi(raw)
		if err != nil {
			s.Error(w, client.CodeValidation, "invalid task id")
			return
		}
		ids[id] = true
	}
	if len(ids) == 0 {
		s.Error(w, client.CodeValidation, "ids is required")
		return
	}
	remove := func(tasks []map[string]any) []map[string]any {
		kept := tasks[:0]
		for _, t := range tasks {
			if !ids[t["id"].(int)] {
				kept = append(kept, t)
			}
		}
		return kept
	}
	s.mu.Lock()
	// is_download selects the listing the task lives in: true while it is in
	// flight, false once it has finished. Wrong flags leave the task in place,
	// so tests catch a mismatched running/finished choice.
	if query.Get("is_download") == "true" {
		s.downloadRunning = remove(s.downloadRunning)
	} else {
		s.downloadCompleted = remove(s.downloadCompleted)
	}
	s.mu.Unlock()
	s.Success(w, map[string]any{"result": ""})
}
