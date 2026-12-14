package mockugos

// Sync & Backup endpoints of the mock (issue #26), mirroring the shapes
// captured from the Sync & Backup app's web bundle and verified against a
// real NAS (UGOS Pro 1.17.0.0095, Sync & Backup 1.19.0.0058): global
// settings, warnings, connections, tasks (v2 list and v1 detail), task
// control, task-name/path checks, storage pools, transfer/operation logs,
// and the Syncthing device settings.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// syncBackupErr is an injected failure for one Sync & Backup endpoint.
type syncBackupErr struct {
	code int
	msg  string
}

// defaultSyncBackupGeneral mirrors GET /v1/web/sync/general/get on a
// default NAS.
func defaultSyncBackupGeneral() map[string]any {
	return map[string]any{
		"administrator_mode_enable":   0,
		"db_migration_path":           "/volume1/@appstore/com.ugreen.syncbackup/db",
		"def_save_num":                0,
		"default_speed":               0,
		"id":                          0,
		"is_admin":                    false,
		"speed_limit_enable":          0,
		"transfer_log_reserved_items": 0,
		"transfer_log_reserved_time":  0,
		"uid":                         0,
		"user":                        "",
		"version_enable":              0,
	}
}

// defaultSyncBackupConnections mirrors GET /v1/web/sync/connection/list
// with one configured rsync connection.
func defaultSyncBackupConnections() []map[string]any {
	return []map[string]any{{
		"connect_id":         1,
		"connect_uuid":       "tf-syncbackup-conn",
		"v1_conn_id":         nil,
		"connect_name":       "tf-rsync",
		"display_name":       "tf-rsync (192.0.2.10)",
		"protocol":           "rsync",
		"sync_protocol":      "rsync",
		"ip":                 "192.0.2.10",
		"connect_state":      1,
		"version":            "1.19.0.0058",
		"speed_limit_enable": 0,
		"speed_limit":        0,
		"note":               "",
		"device_type":        "nas",
		"api_version":        "v1",
	}}
}

// defaultSyncBackupTasks mirrors GET /v2/web/syncbackup/task/list with
// one stopped sync task.
func defaultSyncBackupTasks() []map[string]any {
	return []map[string]any{{
		"id":                    1,
		"task_id":               1,
		"task_name":             "tf-syncbackup-demo",
		"task_type":             "sync",
		"protocol":              "rsync",
		"backup_dest":           1,
		"connect_id":            1,
		"connect_name":          "tf-rsync",
		"local_paths":           []any{"/volume1/ugtest16/src"},
		"remote_paths":          []any{"/volume1/ugtest16/dst"},
		"file_backup_type":      1,
		"sync_mode":             "increment",
		"status":                0,
		"progress":              0,
		"is_schedule":           0,
		"start_backup_schedule": false,
		"start_backup_policy":   false,
		"save_versions":         0,
		"limit_size":            0,
	}}
}

// defaultSyncBackupDetail mirrors GET /v1/web/sync/task/detail for the
// default task.
func defaultSyncBackupDetail() map[int]map[string]any {
	return map[int]map[string]any{1: {
		"avg_download_speed": 0,
		"avg_speed":          0,
		"avg_upload_speed":   0,
		"backup_type":        "backup",
		"completed":          12,
		"done":               12,
		"download_completed": 0,
		"download_total":     0,
		"end_time":           1797243600,
		"error_files":        "",
		"error_str":          "",
		"failed":             0,
		"filter_file_count":  0,
		"filter_file_list":   nil,
		"is_schedule":        0,
		"need_total_items":   0,
		"progress":           100,
		"protocol":           "rsync",
		"start_time":         1797243500,
		"status":             0,
		"task_detail_id":     "tf-detail-1",
		"task_id":            1,
		"task_name":          "tf-syncbackup-demo",
		"task_name_stamp":    "tf-syncbackup-demo",
		"total":              12,
		"transfer_size":      1048576,
		"transfer_type":      1,
		"uid":                1008,
		"upload_completed":   0,
		"upload_total":       0,
		"user":               "agent",
	}}
}

// defaultSyncBackupPools mirrors GET
// /v2/web/syncbackup/depend/storage/pool.
func defaultSyncBackupPools() []map[string]any {
	return []map[string]any{{
		"label": "Storage Pool 1",
		"name":  "pool1",
		"volumes": []any{map[string]any{
			"device":   "/dev/mapper/ug_A5AB5F_1765636904_pool1-volume1",
			"label":    "Volume 1",
			"name":     "volume1",
			"poolname": "ug_A5AB5F_1765636904_pool1",
			"status":   0,
		}},
	}}
}

// defaultSyncBackupTaskLogs mirrors GET /v1/web/sync/log/task/list.
func defaultSyncBackupTaskLogs() []map[string]any {
	return []map[string]any{{"label": "tf-syncbackup-demo", "conn": "tf-rsync", "value": "1"}}
}

// defaultSyncBackupTransferLogs mirrors GET
// /v1/web/sync/log/transfer/search.
func defaultSyncBackupTransferLogs() []map[string]any { return []map[string]any{} }

// defaultSyncBackupOperationLogs mirrors GET
// /v1/web/sync/log/operation/search.
func defaultSyncBackupOperationLogs() []map[string]any { return []map[string]any{} }

// beginSyncBackup records a request and returns the injected failure, if
// any. It reads the body so POST handlers can decode it after the record.
func (s *Server) beginSyncBackup(path string, r *http.Request) (string, syncBackupErr, bool) {
	var body string
	if r.Body != nil {
		b, _ := io.ReadAll(r.Body)
		body = string(b)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncbackupCounts[path]++
	s.syncbackupLastQuery[path] = r.URL.Query()
	s.syncbackupLastBody[path] = body
	e, ok := s.syncbackupErrors[path]
	return body, e, ok
}

// failSyncBackup writes an injected failure when one is configured.
func (s *Server) failSyncBackup(w http.ResponseWriter, path string) bool {
	s.mu.Lock()
	e, ok := s.syncbackupErrors[path]
	s.mu.Unlock()
	if ok {
		s.Error(w, e.code, e.msg)
		return true
	}
	return false
}

// SyncBackupCount returns how many requests a Sync & Backup endpoint
// served, e.g. "web/sync/taskname/check".
func (s *Server) SyncBackupCount(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.syncbackupCounts[path]
}

// LastSyncBackupQuery returns the query parameters of the last request to
// a Sync & Backup endpoint.
func (s *Server) LastSyncBackupQuery(path string) url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.syncbackupLastQuery[path]
}

// LastSyncBackupBody returns the body of the last request to a Sync &
// Backup endpoint.
func (s *Server) LastSyncBackupBody(path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.syncbackupLastBody[path]
}

// SetSyncBackupError makes one Sync & Backup endpoint fail with a UGOS
// error envelope. An empty msg is allowed.
func (s *Server) SetSyncBackupError(path string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncbackupErrors[path] = syncBackupErr{code: code, msg: msg}
}

// SetSyncBackupTasks replaces the task list returned by GET
// /v2/web/syncbackup/task/list.
func (s *Server) SetSyncBackupTasks(tasks []map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncbackupTasks = tasks
}

// SyncBackupTask returns a copy of a task by id.
func (s *Server) SyncBackupTask(id int) (map[string]any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.syncbackupTasks {
		if taskID(t) == id {
			out := make(map[string]any, len(t))
			for k, v := range t {
				out[k] = v
			}
			return out, true
		}
	}
	return nil, false
}

// taskID reads a task's id, preferring "id" then "task_id".
func taskID(t map[string]any) int {
	if v, ok := t["id"].(int); ok {
		return v
	}
	if v, ok := t["id"].(float64); ok {
		return int(v)
	}
	if v, ok := t["task_id"].(int); ok {
		return v
	}
	if v, ok := t["task_id"].(float64); ok {
		return int(v)
	}
	return 0
}

// handleSyncBackupGeneral serves GET /v1/web/sync/general/get.
func (s *Server) handleSyncBackupGeneral(w http.ResponseWriter, r *http.Request) {
	const path = "web/sync/general/get"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	data := cloneMap(s.syncbackupGeneral)
	s.mu.Unlock()
	s.Success(w, data)
}

// handleSyncBackupWarnings serves GET /v1/web/sync/warn/list.
func (s *Server) handleSyncBackupWarnings(w http.ResponseWriter, r *http.Request) {
	const path = "web/sync/warn/list"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	data := map[string]any{"list": cloneSlice(s.syncbackupWarnings), "log_level": s.syncbackupLogLevel}
	s.mu.Unlock()
	s.Success(w, data)
}

// handleSyncBackupConnections serves GET /v1/web/sync/connection/list.
func (s *Server) handleSyncBackupConnections(w http.ResponseWriter, r *http.Request) {
	const path = "web/sync/connection/list"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	data := map[string]any{"result": cloneSlice(s.syncbackupConnections)}
	s.mu.Unlock()
	s.Success(w, data)
}

// handleSyncBackupTaskList serves GET /v2/web/syncbackup/task/list.
func (s *Server) handleSyncBackupTaskList(w http.ResponseWriter, r *http.Request) {
	const path = "web/syncbackup/task/list"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	page, size := pageArgs(r.URL.Query())
	s.mu.Lock()
	all := append([]map[string]any(nil), s.syncbackupTasks...)
	s.mu.Unlock()
	list := paginate(all, page, size)
	s.Success(w, map[string]any{
		"all_count": len(all),
		"count":     len(list),
		"list":      list,
	})
}

// handleSyncBackupTaskDetail serves GET /v1/web/sync/task/detail.
func (s *Server) handleSyncBackupTaskDetail(w http.ResponseWriter, r *http.Request) {
	const path = "web/sync/task/detail"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	id, _ := strconv.Atoi(r.URL.Query().Get("task_id"))
	s.mu.Lock()
	detail, ok := s.syncbackupDetails[id]
	if ok {
		detail = cloneMap(detail)
	} else {
		detail = map[string]any{
			"completed": 0, "done": 0, "failed": 0, "progress": 0,
			"status": 0, "task_id": 0, "task_name": "", "total": 0,
		}
	}
	s.mu.Unlock()
	s.Success(w, detail)
}

// handleSyncBackupTaskAction serves POST
// /v2/web/syncbackup/task/action/start and .../stop.
func (s *Server) handleSyncBackupTaskAction(w http.ResponseWriter, r *http.Request, start bool) {
	path := "web/syncbackup/task/action/stop"
	status := 0
	if start {
		path = "web/syncbackup/task/action/start"
		status = 1
	}
	body, e, failed := s.beginSyncBackup(path, r)
	if failed {
		s.Error(w, e.code, e.msg)
		return
	}
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		ID int `json:"id"`
	}
	_ = json.Unmarshal([]byte(body), &req)
	s.mu.Lock()
	found := false
	for _, t := range s.syncbackupTasks {
		if taskID(t) == req.ID {
			t["status"] = status
			found = true
			break
		}
	}
	s.mu.Unlock()
	if !found {
		s.Error(w, 20240, "")
		return
	}
	s.Success(w, map[string]any{})
}

// handleSyncBackupTaskStart serves POST
// /v2/web/syncbackup/task/action/start.
func (s *Server) handleSyncBackupTaskStart(w http.ResponseWriter, r *http.Request) {
	s.handleSyncBackupTaskAction(w, r, true)
}

// handleSyncBackupTaskStop serves POST
// /v2/web/syncbackup/task/action/stop.
func (s *Server) handleSyncBackupTaskStop(w http.ResponseWriter, r *http.Request) {
	s.handleSyncBackupTaskAction(w, r, false)
}

// handleSyncBackupTaskDelete serves DELETE
// /v2/web/syncbackup/task/delete?id=...
func (s *Server) handleSyncBackupTaskDelete(w http.ResponseWriter, r *http.Request) {
	const path = "web/syncbackup/task/delete"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodDelete {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	s.mu.Lock()
	idx := -1
	for i, t := range s.syncbackupTasks {
		if taskID(t) == id {
			idx = i
			break
		}
	}
	if idx >= 0 {
		s.syncbackupTasks = append(s.syncbackupTasks[:idx], s.syncbackupTasks[idx+1:]...)
		delete(s.syncbackupDetails, id)
	}
	s.mu.Unlock()
	if idx < 0 {
		s.Error(w, 20240, "")
		return
	}
	s.Success(w, map[string]any{})
}

// handleSyncBackupTaskNameCheck serves GET
// /v1/web/sync/taskname/check?task_name=...
func (s *Server) handleSyncBackupTaskNameCheck(w http.ResponseWriter, r *http.Request) {
	const path = "web/sync/taskname/check"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	name := r.URL.Query().Get("task_name")
	s.mu.Lock()
	exists := false
	for _, t := range s.syncbackupTasks {
		if t["task_name"] == name {
			exists = true
			break
		}
	}
	s.mu.Unlock()
	s.Success(w, map[string]any{"result": exists})
}

// handleSyncBackupPathCheck serves POST
// /v2/web/syncbackup/task/path/check.
func (s *Server) handleSyncBackupPathCheck(w http.ResponseWriter, r *http.Request) {
	const path = "web/syncbackup/task/path/check"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	result := cloneSlice(s.syncbackupPathResults)
	s.mu.Unlock()
	if result == nil {
		result = []map[string]any{}
	}
	s.Success(w, map[string]any{"result": result})
}

// handleSyncBackupPools serves GET
// /v2/web/syncbackup/depend/storage/pool.
func (s *Server) handleSyncBackupPools(w http.ResponseWriter, r *http.Request) {
	const path = "web/syncbackup/depend/storage/pool"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	data := map[string]any{"result": cloneSlice(s.syncbackupPools)}
	s.mu.Unlock()
	s.Success(w, data)
}

// handleSyncBackupLogSummary serves GET
// /v1/web/sync/log/task/summary.
func (s *Server) handleSyncBackupLogSummary(w http.ResponseWriter, r *http.Request) {
	const path = "web/sync/log/task/summary"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.Success(w, map[string]any{"transferringCount": 0})
}

// handleSyncBackupTaskLogs serves GET /v1/web/sync/log/task/list.
func (s *Server) handleSyncBackupTaskLogs(w http.ResponseWriter, r *http.Request) {
	const path = "web/sync/log/task/list"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.serveSyncBackupPage(w, r, s.syncbackupTaskLogs, false)
}

// handleSyncBackupTransferLogs serves GET
// /v1/web/sync/log/transfer/search.
func (s *Server) handleSyncBackupTransferLogs(w http.ResponseWriter, r *http.Request) {
	const path = "web/sync/log/transfer/search"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.serveSyncBackupPage(w, r, s.syncbackupTransferLogs, true)
}

// handleSyncBackupOperationLogs serves GET
// /v1/web/sync/log/operation/search.
func (s *Server) handleSyncBackupOperationLogs(w http.ResponseWriter, r *http.Request) {
	const path = "web/sync/log/operation/search"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.serveSyncBackupPage(w, r, s.syncbackupOperationLogs, false)
}

// serveSyncBackupPage writes a paginated log response. Transfer logs add
// the transferringCount field.
func (s *Server) serveSyncBackupPage(w http.ResponseWriter, r *http.Request, all []map[string]any, transfer bool) {
	page, size := pageArgs(r.URL.Query())
	s.mu.Lock()
	list := paginate(append([]map[string]any(nil), all...), page, size)
	total := len(all)
	s.mu.Unlock()
	data := map[string]any{"all_count": total, "count": len(list), "list": list}
	if transfer {
		data["transferringCount"] = 0
	}
	s.Success(w, data)
}

// handleSyncBackupDeviceSN serves GET
// /v1/web/sync/syncthing/device/sn.
func (s *Server) handleSyncBackupDeviceSN(w http.ResponseWriter, r *http.Request) {
	const path = "web/sync/syncthing/device/sn"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	sn := s.syncbackupDeviceSN
	s.mu.Unlock()
	s.Success(w, map[string]any{"sn": sn})
}

// handleSyncBackupAPIKey serves GET /v1/sync/syncthing/apiKey.
func (s *Server) handleSyncBackupAPIKey(w http.ResponseWriter, r *http.Request) {
	const path = "sync/syncthing/apiKey"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	key := s.syncbackupAPIKey
	s.mu.Unlock()
	s.Success(w, map[string]any{"result": key})
}

// handleSyncBackupRelayConfig serves GET
// /v1/web/sync/syncthing/connection/config.
func (s *Server) handleSyncBackupRelayConfig(w http.ResponseWriter, r *http.Request) {
	const path = "web/sync/syncthing/connection/config"
	if s.failSyncBackup(w, path) {
		return
	}
	s.beginSyncBackup(path, r)
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	data := cloneMap(s.syncbackupRelay)
	s.mu.Unlock()
	s.Success(w, data)
}

// pageArgs reads page and size from the query, defaulting to 1 and 100.
func pageArgs(q url.Values) (page, size int) {
	page, _ = strconv.Atoi(q.Get("page"))
	size, _ = strconv.Atoi(q.Get("size"))
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 100
	}
	return page, size
}

// paginate returns one page of a list. Extreme page/size values clamp to
// an empty out-of-range page instead of panicking on the slice bounds.
func paginate(all []map[string]any, page, size int) []map[string]any {
	start := (page - 1) * size
	if start < 0 || start > len(all) {
		start = len(all)
	}
	end := start + size
	if end < start || end > len(all) {
		end = len(all)
	}
	out := make([]map[string]any, 0, end-start)
	for _, v := range all[start:end] {
		out = append(out, cloneMap(v))
	}
	return out
}

// cloneMap returns a shallow copy of m.
func cloneMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// cloneSlice returns a shallow copy of a list of maps.
func cloneSlice(in []map[string]any) []map[string]any {
	if in == nil {
		return nil
	}
	out := make([]map[string]any, len(in))
	for i, v := range in {
		out[i] = cloneMap(v)
	}
	return out
}

// handleSyncBackupTaskCreate serves POST
// /v2/web/syncbackup/task/create. It requires the task name and both path
// lists, and a connection id (the real NAS answers 1014 without one).
func (s *Server) handleSyncBackupTaskCreate(w http.ResponseWriter, r *http.Request) {
	const path = "web/syncbackup/task/create"
	body, e, failed := s.beginSyncBackup(path, r)
	if failed {
		s.Error(w, e.code, e.msg)
		return
	}
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	var req map[string]any
	_ = json.Unmarshal([]byte(body), &req)
	if !hasTaskRequiredFields(req) {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	if toInt(req["connect_id"]) == 0 {
		s.Error(w, 1014, "Connection error. Please recreate the connection")
		return
	}
	s.mu.Lock()
	id := nextTaskID(s.syncbackupTasks)
	req["id"] = id
	req["task_id"] = id
	// Populate the server-derived fields a list response carries so the
	// created task is indistinguishable from a listed one.
	if _, ok := req["task_type"]; !ok {
		req["task_type"] = "sync"
	}
	if _, ok := req["status"]; !ok {
		req["status"] = 0
	}
	if _, ok := req["progress"]; !ok {
		req["progress"] = 0
	}
	if _, ok := req["connect_name"]; !ok {
		for _, conn := range s.syncbackupConnections {
			if toInt(conn["connect_id"]) == toInt(req["connect_id"]) {
				if name, ok := conn["connect_name"].(string); ok {
					req["connect_name"] = name
				}
				break
			}
		}
	}
	s.syncbackupTasks = append(s.syncbackupTasks, req)
	name, _ := req["task_name"].(string)
	s.syncbackupDetails[id] = map[string]any{
		"task_id": id, "task_name": name, "status": 0, "progress": 0,
	}
	s.mu.Unlock()
	s.Success(w, map[string]any{"task_id": id})
}

// handleSyncBackupTaskUpdate serves POST
// /v2/web/syncbackup/task/update. Only the id and the required fields are
// validated; the rest replace the stored task.
func (s *Server) handleSyncBackupTaskUpdate(w http.ResponseWriter, r *http.Request) {
	const path = "web/syncbackup/task/update"
	body, e, failed := s.beginSyncBackup(path, r)
	if failed {
		s.Error(w, e.code, e.msg)
		return
	}
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	var req map[string]any
	_ = json.Unmarshal([]byte(body), &req)
	id := toInt(req["id"])
	if id <= 0 || !hasTaskRequiredFields(req) {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	found := false
	for i, t := range s.syncbackupTasks {
		if taskID(t) != id {
			continue
		}
		// The API is a full replacement: start from the request, not the
		// stored task, so omitted fields are dropped rather than kept.
		replacement := make(map[string]any, len(req)+2)
		for k, v := range req {
			replacement[k] = v
		}
		replacement["id"] = id
		replacement["task_id"] = id
		s.syncbackupTasks[i] = replacement
		if d, ok := s.syncbackupDetails[id]; ok {
			name, _ := replacement["task_name"].(string)
			d["task_name"] = name
		}
		found = true
		break
	}
	s.mu.Unlock()
	if !found {
		s.Error(w, 20240, "")
		return
	}
	s.Success(w, map[string]any{})
}

// handleSyncBackupConnectionCreate serves POST
// /v1/web/sync/<protocol>/connection/create. It requires the connection
// name; protocol is taken from the endpoint segment when the body omits it.
func (s *Server) handleSyncBackupConnectionCreate(w http.ResponseWriter, r *http.Request, path string) {
	body, e, failed := s.beginSyncBackup(path, r)
	if failed {
		s.Error(w, e.code, e.msg)
		return
	}
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	var req map[string]any
	_ = json.Unmarshal([]byte(body), &req)
	name, _ := req["connect_name"].(string)
	if name == "" {
		s.Error(w, 20000, "param error")
		return
	}
	// path is "web/sync/<protocol>/connection/create".
	parts := strings.Split(path, "/")
	if len(parts) >= 3 && req["protocol"] == nil {
		req["protocol"] = parts[2]
	}
	s.mu.Lock()
	id := nextConnectionID(s.syncbackupConnections)
	req["connect_id"] = id
	s.syncbackupConnections = append(s.syncbackupConnections, req)
	s.mu.Unlock()
	s.Success(w, map[string]any{})
}

// hasTaskRequiredFields reports whether a task request carries the fields
// the server requires: a non-empty name and both path lists.
func hasTaskRequiredFields(req map[string]any) bool {
	name, _ := req["task_name"].(string)
	if name == "" {
		return false
	}
	local, _ := req["local_paths"].([]any)
	remote, _ := req["remote_paths"].([]any)
	return len(local) > 0 && len(remote) > 0
}

// toInt converts a JSON number (float64) or int to an int.
func toInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	default:
		return 0
	}
}

// nextTaskID returns one past the highest task id.
func nextTaskID(tasks []map[string]any) int {
	max := 0
	for _, t := range tasks {
		if id := taskID(t); id > max {
			max = id
		}
	}
	return max + 1
}

// nextConnectionID returns one past the highest connection id.
func nextConnectionID(conns []map[string]any) int {
	max := 0
	for _, c := range conns {
		if id := toInt(c["connect_id"]); id > max {
			max = id
		}
	}
	return max + 1
}
