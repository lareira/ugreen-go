package mockugos

// File-management endpoints of the mock (issue #16), mirroring the shapes
// captured from the real NAS (UGOS Pro 1.17.0.0095): the v2 filemgr
// endpoints (list, create folder, move/copy, delete, rename, download
// token flow), the v1 upload and validator endpoints, and the desktop
// task list/count endpoints that report file tasks (move/copy) with
// numeric statuses.
//
// Move and copy are asynchronous: cpOrMvPath answers with a task id and
// creates a task through the mock's task machinery; the task's completion
// hook applies the move/copy to the file tree, so the effect becomes
// visible exactly when the task completes (the client's Wait polls the
// desktop task list).

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"github.com/lareira/ugreen-go/client"
)

// fileEntry builds a file entry in the captured shape (UGOS Pro
// 1.17.0.0095). fileType is 1 for folders, 0 for files.
func fileEntry(path, name string, size int64, fileType int) map[string]any {
	return map[string]any{
		"path": path, "name": name, "size": size, "takes_space": true,
		"ext": extOf(name), "file_collation": "", "ctime": 0, "mtime": 0, "atime": 0,
		"file_type": fileType, "owner_type": 0, "owner": "admin", "owner_name": "admin",
		"uid": 0, "dtime": 0, "remaining_del_time": 0, "recycle_status": 0,
		"recycle_in_path": "", "recycle_open": false, "permission_mask": 0,
		"is_quick_access": false, "top_path": "", "type": 0, "icon": "",
		"icons": []any{}, "intranet_share_id": 0, "parent_permission_mask": 0,
		"mount_point_type": 0, "is_net_mount_point": false, "mount_type": 0,
		"mount":             map[string]any{"is_mount": false, "mount_path": ""},
		"support_uninstall": false, "is_livephoto": false, "alisa_name": "",
		"name_suffix_label": "", "name_suffix": "", "id": 0, "navigation_path": "",
		"error_state": 0, "network_icon": "", "tag_ids": []any{}, "tags_info": []any{},
		"cid": "", "net_disk_name": "",
	}
}

// extOf returns the extension of a file name, without the dot ("txt" for
// "hello.txt"), or "" when the name has no extension.
func extOf(name string) string {
	i := strings.LastIndex(name, ".")
	if i < 0 || i == len(name)-1 {
		return ""
	}
	return name[i+1:]
}

// parentDir returns the parent directory of a path, e.g. "/volume1" for
// "/volume1/ugtest16/hello.txt".
func parentDir(p string) string {
	i := strings.LastIndex(p, "/")
	if i <= 0 {
		return "/"
	}
	return p[:i]
}

// baseName returns the last path component of a path.
func baseName(p string) string {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return p
	}
	return p[i+1:]
}

// defaultFiles returns the mock's initial file tree: a shared folder
// "ugtest16" on volume1 with one file, mirroring the NAS test data used
// during capture.
func defaultFiles() map[string]map[string]any {
	tree := map[string]map[string]any{}
	tree["/volume1"] = fileEntry("/volume1", "volume1", 0, 1)
	tree["/volume1/ugtest16"] = fileEntry("/volume1/ugtest16", "ugtest16", 0, 1)
	tree["/volume1/ugtest16/hello.txt"] = fileEntry("/volume1/ugtest16/hello.txt", "hello.txt", 13, 0)
	return tree
}

// handleFileList serves POST /v2/filemgr/getDirFileListV2: the children
// of the requested path, in the captured shape
// {left_tree, right_files: {status, total, files}, status}. Folders sort
// before files, then by name. SetFileListError makes it fail with a UGOS
// error envelope.
func (s *Server) handleFileList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.fileListErrCode, s.fileListErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	var files []map[string]any
	for p, e := range s.files {
		if parentDir(p) != req.Path {
			continue
		}
		if s.fileNumericIcon {
			// The real NAS sends 0/1 numbers for these fields on some
			// entries; copy so the stored entry stays in its usual shape.
			cp := make(map[string]any, len(e))
			for k, v := range e {
				cp[k] = v
			}
			cp["icon"] = 0
			cp["is_net_mount_point"] = 0
			files = append(files, cp)
			continue
		}
		files = append(files, e)
	}
	s.mu.Unlock()
	sort.Slice(files, func(i, j int) bool {
		ti, tj := files[i]["file_type"].(int), files[j]["file_type"].(int)
		if ti != tj {
			return ti > tj // folders (1) before files (0)
		}
		return files[i]["name"].(string) < files[j]["name"].(string)
	})
	writeEnvelope(w, 200, "success", map[string]any{
		"left_tree": map[string]any{},
		"right_files": map[string]any{
			"status": 0,
			"total":  len(files),
			"files":  files,
		},
		"status": 0,
	}, s.elapsed())
}

// handleFileCreateFolder serves POST /v2/filemgr/createFolder: it creates
// a folder entry and answers with the created entry, as captured from the
// real NAS. SetFileCreateError makes it fail with a UGOS error envelope.
func (s *Server) handleFileCreateFolder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.fileCreateCount++
	code, msg := s.fileCreateErrCode, s.fileCreateErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	if _, exists := s.files[req.Path]; exists {
		s.mu.Unlock()
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	entry := fileEntry(req.Path, baseName(req.Path), 0, 1)
	s.files[req.Path] = entry
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", entry, s.elapsed())
}

// handleFileMoveCopy serves POST /v2/filemgr/cpOrMvPath: it creates an
// async task (type 1 = copy, 2 = move) and answers with
// {path: "", task_id}, as captured from the real NAS. The task's
// completion hook applies the move/copy to the file tree, so the effect
// becomes visible exactly when the task completes. Moving a path onto
// itself answers 1321 "File source and destination cannot be the same"
// (captured). SetFileMoveError makes it fail with a UGOS error envelope.
func (s *Server) handleFileMoveCopy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.fileMoveCount++
	code, msg := s.fileMoveErrCode, s.fileMoveErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Dst  string   `json:"dst"`
		Src  []string `json:"src"`
		Type bool     `json:"type"` // true = move, false = copy
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	if len(req.Src) == 1 && req.Src[0] == req.Dst {
		s.ErrorDebug(w, client.CodeSamePath, "File source and destination cannot be the same", "src and dst are the same")
		return
	}
	s.mu.Lock()
	id := s.newTaskID()
	taskType := 2 // move
	if !req.Type {
		taskType = 1 // copy
	}
	t := &Task{s: s, id: id, status: taskRunning, taskType: taskType}
	t.onDone = func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, src := range req.Src {
			entry, ok := s.files[src]
			if !ok {
				continue
			}
			dst := req.Dst + "/" + entry["name"].(string)
			if req.Type {
				delete(s.files, src)
			}
			entry["path"] = dst
			s.files[dst] = entry
		}
	}
	s.tasks[id] = t
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"path": "", "task_id": id}, s.elapsed())
}

// handleFileDelete serves POST /v2/filemgr/delPaths: it removes the
// requested paths synchronously and answers {result: ""}, as captured
// from the real NAS. SetFileDeleteError makes it fail with a UGOS error
// envelope.
func (s *Server) handleFileDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.fileDeleteCount++
	code, msg := s.fileDeleteErrCode, s.fileDeleteErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, p := range req.Paths {
		delete(s.files, p)
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"result": ""}, s.elapsed())
}

// handleFileRename serves POST /v2/filemgr/rename: it renames a path and
// answers with the new entry, as captured from the real NAS.
// SetFileRenameError makes it fail with a UGOS error envelope.
func (s *Server) handleFileRename(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.fileRenameErrCode, s.fileRenameErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Path    string `json:"path"`
		NewName string `json:"new_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	entry, ok := s.files[req.Path]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "file not found")
		return
	}
	delete(s.files, req.Path)
	newPath := parentDir(req.Path) + "/" + req.NewName
	entry["path"] = newPath
	entry["name"] = req.NewName
	s.files[newPath] = entry
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", entry, s.elapsed())
}

// handleFileUpload serves POST /v1/filemgr/fileUploadV2: the raw file
// bytes with the ug-param header carrying {file_name, dir, size, ...}.
// It stores the file and answers {result: ""}, as captured from the real
// NAS. SetFileUploadError makes it fail with a UGOS error envelope.
func (s *Server) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.fileUploadCount++
	code, msg := s.fileUploadErrCode, s.fileUploadErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	param := r.Header.Get("ug-param")
	if param == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	var p struct {
		FileName string `json:"file_name"`
		Dir      string `json:"dir"`
	}
	if err := json.Unmarshal([]byte(param), &p); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	path := p.Dir + "/" + p.FileName
	s.files[path] = fileEntry(path, p.FileName, int64(len(body)), 0)
	s.fileContents[path] = body
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"result": ""}, s.elapsed())
}

// handleFileAddPathsTask serves POST /v2/filemgr/addPathsTask, the first
// step of the download flow: it registers the requested path under a task
// uuid and answers {result: task_uuid}, as captured from the real NAS.
// SetFileDlTokenError makes it fail with a UGOS error envelope.
func (s *Server) handleFileAddPathsTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.fileDlTokenErrCode, s.fileDlTokenErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Paths []struct {
			Path string `json:"path"`
		} `json:"paths"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	if len(req.Paths) == 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	path := req.Paths[0].Path
	if _, ok := s.files[path]; !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "file not found")
		return
	}
	s.dlSeq++
	taskUUID := fmt.Sprintf("dl-task-%d", s.dlSeq)
	s.downloads[taskUUID] = path
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"result": taskUUID}, s.elapsed())
}

// handleFileGetDownloadToken serves GET /v2/filemgr/getDownloadToken, the
// second step of the download flow: it issues a download token for the
// task uuid and answers {dl_token, dl_url}, as captured from the real
// NAS. An unknown task uuid answers 1301 "Access not allowed" (captured).
// SetFileDlTokenError makes it fail with a UGOS error envelope.
func (s *Server) handleFileGetDownloadToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.fileDlTokenErrCode, s.fileDlTokenErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	taskUUID := r.URL.Query().Get("task_uuid")
	s.mu.Lock()
	path, ok := s.downloads[taskUUID]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeAccessNotAllowed, "Access not allowed")
		return
	}
	s.dlTokenSeq++
	token := fmt.Sprintf("dl-token-%d", s.dlTokenSeq)
	s.dlTokens[token] = path
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{
		"dl_token": token,
		"dl_url":   "/v2/filemgr/downloadFile?token=" + token,
	}, s.elapsed())
}

// handleFileDownload serves GET /v2/filemgr/downloadFile, the third step
// of the download flow: it returns the file bytes raw — no envelope, no
// auth headers — authenticated by the query token, as captured from the
// real NAS (the token-based download needs no session headers). An
// unknown token answers 1301 "Access not allowed". SetFileDownloadError
// makes it fail with a UGOS error envelope.
func (s *Server) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.fileDownloadCount++
	code, msg := s.fileDownloadErrCode, s.fileDownloadErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	token := r.URL.Query().Get("token")
	s.mu.Lock()
	path, ok := s.dlTokens[token]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeAccessNotAllowed, "Access not allowed")
		return
	}
	content, ok := s.fileContents[path]
	s.mu.Unlock()
	if !ok {
		s.Error(w, client.CodeNotFound, "file not found")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

// handleFilePathExist serves POST /v1/filemgr/pathExist: it answers
// {result: bool, is_hide: false} for the requested path. SetFilePathExistError
// makes it fail with a UGOS error envelope.
func (s *Server) handleFilePathExist(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.filePathExistErrCode, s.filePathExistErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	_, ok := s.files[req.Path]
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"result": ok, "is_hide": false}, s.elapsed())
}

// handleFileGetVolumes serves GET /v1/filemgr/getVolumes: the volumes the
// file manager can browse, in the captured shape. SetFileGetVolumesError
// makes it fail with a UGOS error envelope.
func (s *Server) handleFileGetVolumes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.fileGetVolumesErrCode, s.fileGetVolumesErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{"result": []map[string]any{{
		"name": "volume1", "path": "/volume1", "fs_type": "ext4",
		"free": 525173612544, "used": 2121965568, "all": 527295578112, "describe": "Personal Data",
	}}}, s.elapsed())
}

// handleFilePathFreeSize serves POST /v1/filemgr/getPathFreeSize: the
// free bytes of the requested path. SetFileFreeSizeError makes it fail
// with a UGOS error envelope.
func (s *Server) handleFilePathFreeSize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.fileFreeSizeErrCode, s.fileFreeSizeErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{"result": 525173612544}, s.elapsed())
}

// handleFileDeterminePath serves GET /v1/filemgr/determinePath: the
// canonical path of the requested path (the web UI calls it to resolve
// aliases). SetFileDetermineError makes it fail with a UGOS error
// envelope.
func (s *Server) handleFileDeterminePath(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.fileDetermineErrCode, s.fileDetermineErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{"result": ""}, s.elapsed())
}

// handleTaskList serves GET /v1/desktop/task/list: the desktop task list
// with numeric statuses (3 = completed, 4 = failed), in the captured
// shape. File tasks carry type 1 (copy) or 2 (move). SetTaskListError
// makes it fail with a UGOS error envelope.
func (s *Server) handleTaskList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.taskListCount++
	code, msg := s.taskListErrCode, s.taskListErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	result := make([]map[string]any, 0, len(s.tasks))
	for _, t := range s.tasks {
		result = append(result, s.desktopTask(t))
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"result": result}, s.elapsed())
}

// handleTaskCount serves GET /v1/desktop/task/count: the task counts by
// state, in the captured shape.
func (s *Server) handleTaskCount(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.taskCountErrCode, s.taskCountErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	done, fail, running := 0, 0, 0
	for _, t := range s.tasks {
		switch t.status {
		case taskSuccess:
			done++
		case taskFailed:
			fail++
		default:
			running++
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{
		"done": done, "fail": fail, "part_done": 0, "paused": 0,
		"running": running, "total": done + fail + running,
	}, s.elapsed())
}

// desktopTask renders a Task in the desktop task list shape, mapping the
// mock's string status to the captured numeric status (3 = completed,
// 4 = failed).
func (s *Server) desktopTask(t *Task) map[string]any {
	status := 1 // running
	switch t.status {
	case taskSuccess:
		status = 3
	case taskFailed:
		status = 4
	}
	progress := map[string]any{
		"speed": 0, "finished": 0, "finished_show": "", "total": 0, "total_show": "",
		"sub_finished_show": "", "sub_total_show": "", "percent": t.progress, "state_show": "",
	}
	return map[string]any{
		"id": t.id, "app_id": "com.ugreen.filemgr", "app_name": "Files",
		"icon": "", "title": "", "name": "", "is_running": t.status == taskRunning,
		"is_completed": t.status == taskSuccess, "is_ctl": false, "has_process": true,
		"support_cancel": true, "support_retry": t.status == taskFailed,
		"progress": progress, "create_time": 0, "create_time_milli": 0,
		"type": t.taskType, "status": status, "complete_info": t.result,
		"error_msg": t.errMsg, "jump_target": "", "sub_task_count": 0,
		"through_param": "", "err_item_count": 0,
	}
}

// FileCount returns how many file entries the mock currently has.
func (s *Server) FileCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.files)
}

// PathExists reports whether a path exists in the mock's file tree. Tests
// use it to assert the effect of file operations (move, copy, delete,
// rename) without going through the client.
func (s *Server) PathExists(path string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.files[path]
	return ok, nil
}

// FileUploadCount returns how many /v1/filemgr/fileUploadV2 requests the
// mock has served.
func (s *Server) FileUploadCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fileUploadCount
}

// FileDeleteCount returns how many /v2/filemgr/delPaths requests the mock
// has served.
func (s *Server) FileDeleteCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fileDeleteCount
}

// FileCreateCount returns how many /v2/filemgr/createFolder requests the
// mock has served.
func (s *Server) FileCreateCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fileCreateCount
}

// FileMoveCount returns how many /v2/filemgr/cpOrMvPath requests the mock
// has served.
func (s *Server) FileMoveCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fileMoveCount
}

// FileDownloadCount returns how many /v2/filemgr/downloadFile requests
// the mock has served.
func (s *Server) FileDownloadCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fileDownloadCount
}

// SetFileListError makes /v2/filemgr/getDirFileListV2 fail with the given
// UGOS error code and message; code 0 clears the failure.
func (s *Server) SetFileListError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileListErrCode = code
	s.fileListErrMsg = msg
}

// SetFileNumericIcon makes the listing send numeric icon and
// is_net_mount_point values (0), as the real NAS does for some entries
// (issue #84). Pass false to restore the usual string/boolean shape.
func (s *Server) SetFileNumericIcon(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileNumericIcon = on
}

// SetFileCreateError makes /v2/filemgr/createFolder fail with the given
// UGOS error code and message; code 0 clears the failure.
func (s *Server) SetFileCreateError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileCreateErrCode = code
	s.fileCreateErrMsg = msg
}

// SetFileMoveError makes /v2/filemgr/cpOrMvPath fail with the given UGOS
// error code and message; code 0 clears the failure.
func (s *Server) SetFileMoveError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileMoveErrCode = code
	s.fileMoveErrMsg = msg
}

// SetFileDeleteError makes /v2/filemgr/delPaths fail with the given UGOS
// error code and message; code 0 clears the failure.
func (s *Server) SetFileDeleteError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileDeleteErrCode = code
	s.fileDeleteErrMsg = msg
}

// SetFileRenameError makes /v2/filemgr/rename fail with the given UGOS
// error code and message; code 0 clears the failure.
func (s *Server) SetFileRenameError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileRenameErrCode = code
	s.fileRenameErrMsg = msg
}

// SetFileUploadError makes /v1/filemgr/fileUploadV2 fail with the given
// UGOS error code and message; code 0 clears the failure.
func (s *Server) SetFileUploadError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileUploadErrCode = code
	s.fileUploadErrMsg = msg
}

// SetFileDlTokenError makes /v2/filemgr/addPathsTask and
// /v2/filemgr/getDownloadToken fail with the given UGOS error code and
// message; code 0 clears the failure.
func (s *Server) SetFileDlTokenError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileDlTokenErrCode = code
	s.fileDlTokenErrMsg = msg
}

// SetFileDownloadError makes /v2/filemgr/downloadFile fail with the given
// UGOS error code and message; code 0 clears the failure.
func (s *Server) SetFileDownloadError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileDownloadErrCode = code
	s.fileDownloadErrMsg = msg
}

// SetFilePathExistError makes /v1/filemgr/pathExist fail with the given
// UGOS error code and message; code 0 clears the failure.
func (s *Server) SetFilePathExistError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.filePathExistErrCode = code
	s.filePathExistErrMsg = msg
}

// SetFileGetVolumesError makes /v1/filemgr/getVolumes fail with the given
// UGOS error code and message; code 0 clears the failure.
func (s *Server) SetFileGetVolumesError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileGetVolumesErrCode = code
	s.fileGetVolumesErrMsg = msg
}

// SetFileFreeSizeError makes /v1/filemgr/getPathFreeSize fail with the
// given UGOS error code and message; code 0 clears the failure.
func (s *Server) SetFileFreeSizeError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileFreeSizeErrCode = code
	s.fileFreeSizeErrMsg = msg
}

// SetFileDetermineError makes /v1/filemgr/determinePath fail with the
// given UGOS error code and message; code 0 clears the failure.
func (s *Server) SetFileDetermineError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fileDetermineErrCode = code
	s.fileDetermineErrMsg = msg
}

// SetTaskListError makes /v1/desktop/task/list fail with the given UGOS
// error code and message; code 0 clears the failure.
func (s *Server) SetTaskListError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.taskListErrCode = code
	s.taskListErrMsg = msg
}

// SetTaskCountError makes /v1/desktop/task/count fail with the given UGOS
// error code and message; code 0 clears the failure.
func (s *Server) SetTaskCountError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.taskCountErrCode = code
	s.taskCountErrMsg = msg
}
