package mockugos

// Filesystem-snapshot endpoints of the mock (issue #22), following the
// snapshot app's REST-shaped API: one path, snapshot/snapshot, that lists
// on GET, creates on POST, edits on PUT and deletes on DELETE with the ids
// in the body, plus the folder listings under snapshot/folder/{home|share}
// and the clone endpoint.
//
// Both listings require page_number and page_size; omitting either (or
// passing zero) fails with 9999, as on the real NAS. The response shape
// follows the reconstructed wire contract: the folder list answers
// {folders, total_number} and the snapshot list {list, total, folder_id,
// folder_name, snapshot_schedule_status}.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lareira/ugreen-go/client"
)

// snapshotErr is one snapshot endpoint's failure knob.
type snapshotErr struct {
	code int
	msg  string
}

// defaultSnapshotFolders returns the folders that can hold snapshots: one
// home directory and two shares.
func defaultSnapshotFolders() map[string][]map[string]any {
	return map[string][]map[string]any{
		"home": {
			snapshotFolder(1, "alice", 1, 1766182462),
		},
		"share": {
			snapshotFolder(7, "media", 2, 1792357980),
			snapshotFolder(8, "family", 0, -1),
		},
	}
}

// snapshotFolder builds one folder entry.
func snapshotFolder(id int, name string, count int, latest int64) map[string]any {
	return map[string]any{
		"id": id, "folder_name": name, "snapshot_number": count,
		"snapshot_schedule_status": 2, "latest_snapshot_timestamp": latest,
		"allow_operations": true,
	}
}

// defaultSnapshots returns the mock's snapshots, keyed by folder id.
func defaultSnapshots() map[int]map[int]map[string]any {
	return map[int]map[int]map[string]any{
		1: {
			11: snapshotEntry(11, 1, "home", "alice", "GMT+01_2026-03-01_084041", "", false, 1766182462),
		},
		7: {
			101: snapshotEntry(101, 7, "share", "media", "GMT+01_2026-03-02_101500", "before-upgrade", false, 1766182462),
			102: snapshotEntry(102, 7, "share", "media", "GMT+01_2026-03-03_090000", "keep", true, 1792357980),
		},
	}
}

// snapshotEntry builds one snapshot as the listing reports it.
func snapshotEntry(id, folderID int, folderType, folderName, name, desc string, locked bool, created int64) map[string]any {
	return map[string]any{
		"id": id, "name": name, "create_timestamp": created, "desc": desc,
		"is_locked": locked, "abs_path": "/volume1/@snapshot/" + name,
		"accessible": true, "inaccessible_reason": "",
		"folder_id": folderID, "folder_type": folderType, "folder_name": folderName,
	}
}

// SnapshotCount returns how many snapshots the mock currently holds.
func (s *Server) SnapshotCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, snapshots := range s.snapshotEntries {
		total += len(snapshots)
	}
	return total
}

// SnapshotCountFor returns how many times a snapshot endpoint was
// requested.
func (s *Server) SnapshotCountFor(endpoint string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotCounts[endpoint]
}

// LastSnapshotBody returns the last request body served for a snapshot
// endpoint.
func (s *Server) LastSnapshotBody(endpoint string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLastBody[endpoint]
}

// LastSnapshotQuery returns the last query parameters served for a
// snapshot endpoint.
func (s *Server) LastSnapshotQuery(endpoint string) url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLastQuery[endpoint].Clone()
}

// SetSnapshotError makes a snapshot endpoint fail with the given UGOS error
// code and message. Pass code 0 to restore success.
func (s *Server) SetSnapshotError(endpoint string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshotErrors[endpoint] = snapshotErr{code: code, msg: msg}
}

// snapshotEndpoint records one snapshot endpoint request and returns its
// failure knob.
func (s *Server) snapshotEndpoint(endpoint, body string, query url.Values) (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.snapshotCounts[endpoint]++
	s.snapshotLastBody[endpoint] = body
	s.snapshotLastQuery[endpoint] = query
	e := s.snapshotErrors[endpoint]
	return e.code, e.msg
}

// paging parses the mandatory page_number/page_size parameters. The real
// NAS accepts them silently but fails the whole call when either is
// missing or zero.
func paging(r *http.Request) (page, size int, ok bool) {
	page, err := strconv.Atoi(r.URL.Query().Get("page_number"))
	if err != nil || page <= 0 {
		return 0, 0, false
	}
	size, err = strconv.Atoi(r.URL.Query().Get("page_size"))
	if err != nil || size <= 0 {
		return 0, 0, false
	}
	return page, size, true
}

// pageBounds returns the slice bounds of one page over n items.
func pageBounds(page, size, n int) (int, int) {
	start := (page - 1) * size
	if start > n {
		start = n
	}
	end := start + size
	if end > n {
		end = n
	}
	return start, end
}

// validSnapshotKind reports whether kind is a folder class the snapshot app
// accepts.
func validSnapshotKind(kind string) bool {
	return kind == "home" || kind == "share"
}

// snapshotFolderByID returns one folder entry of a class. The caller must
// hold s.mu.
func (s *Server) snapshotFolderByID(kind string, id int) (map[string]any, bool) {
	for _, folder := range s.snapshotFolders[kind] {
		if folder["id"] == id {
			return folder, true
		}
	}
	return nil, false
}

// SeedSnapshotFolders appends n folders to one class. It exists for the
// paging tests, which need more folders than one page holds.
func (s *Server) SeedSnapshotFolders(kind string, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := 0; i < n; i++ {
		id := s.snapshotSeq
		s.snapshotSeq++
		name := fmt.Sprintf("seed-%s-%d", kind, i)
		s.snapshotFolders[kind] = append(s.snapshotFolders[kind], snapshotFolder(id, name, 0, -1))
	}
}

// SeedSnapshots appends n snapshots to a folder. It exists for the paging
// tests, which need more snapshots than one page holds.
func (s *Server) SeedSnapshots(folderID, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kind, folderName := "", ""
	for _, candidate := range []string{"home", "share"} {
		if folder, ok := s.snapshotFolderByID(candidate, folderID); ok {
			kind = candidate
			folderName, _ = folder["folder_name"].(string)
			break
		}
	}
	if kind == "" {
		return
	}
	if s.snapshotEntries[folderID] == nil {
		s.snapshotEntries[folderID] = make(map[int]map[string]any)
	}
	for i := 0; i < n; i++ {
		id := s.snapshotSeq
		s.snapshotSeq++
		s.snapshotEntries[folderID][id] = snapshotEntry(id, folderID, kind, folderName,
			fmt.Sprintf("seed-%d", id), "", false, int64(id))
	}
	if folder, ok := s.snapshotFolderByID(kind, folderID); ok {
		folder["snapshot_number"] = len(s.snapshotEntries[folderID])
	}
}

// handleSnapshotFolders serves GET /v1/snapshot/folder/{home|share}.
func (s *Server) handleSnapshotFolders(w http.ResponseWriter, r *http.Request, kind string) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	if !validSnapshotKind(kind) {
		s.Error(w, client.CodeOperationFailed, "unknown folder type: "+kind)
		return
	}
	code, msg := s.snapshotEndpoint("folders/"+kind, "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	page, size, ok := paging(r)
	if !ok {
		s.Error(w, client.CodeOperationFailed, "Failed to operate")
		return
	}
	s.mu.Lock()
	folders := s.snapshotFolders[kind]
	out := make([]map[string]any, 0, len(folders))
	for _, folder := range folders {
		out = append(out, cloneMap(folder))
	}
	s.mu.Unlock()
	start, end := pageBounds(page, size, len(out))
	writeEnvelope(w, 200, "success", map[string]any{
		"folders": out[start:end], "total_number": len(out),
	}, s.elapsed())
}

// handleSnapshot dispatches the REST-shaped snapshot/snapshot path by
// method: GET lists, POST creates, PUT edits, DELETE removes.
func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleSnapshotList(w, r)
	case http.MethodPost:
		s.handleSnapshotCreate(w, r)
	case http.MethodPut:
		s.handleSnapshotEdit(w, r)
	case http.MethodDelete:
		s.handleSnapshotDelete(w, r)
	default:
		s.Error(w, codeMethodNotAllowed, "method not allowed")
	}
}

// handleSnapshotList serves GET /v1/snapshot/snapshot.
func (s *Server) handleSnapshotList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	code, msg := s.snapshotEndpoint("list", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	folderID, err := strconv.Atoi(r.URL.Query().Get("folder_id"))
	if err != nil || folderID <= 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	kind := r.URL.Query().Get("folder_type")
	if !validSnapshotKind(kind) {
		s.Error(w, client.CodeOperationFailed, "unknown folder type: "+kind)
		return
	}
	page, size, ok := paging(r)
	if !ok {
		s.Error(w, client.CodeOperationFailed, "Failed to operate")
		return
	}
	s.mu.Lock()
	folder, found := s.snapshotFolderByID(kind, folderID)
	var list []map[string]any
	for _, snapshot := range s.snapshotEntries[folderID] {
		list = append(list, cloneMap(snapshot))
	}
	s.mu.Unlock()
	if !found {
		s.Error(w, client.CodeNotFound, "Folder not found")
		return
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["id"].(int) < list[j]["id"].(int) })
	start, end := pageBounds(page, size, len(list))
	writeEnvelope(w, 200, "success", map[string]any{
		"list": list[start:end], "total": len(list),
		"folder_id": folderID, "folder_name": folder["folder_name"],
		"snapshot_schedule_status": folder["snapshot_schedule_status"],
	}, s.elapsed())
}

// snapshotCreateRequest is the decoded body of a create.
type snapshotCreateRequest struct {
	FolderID   int    `json:"folder_id"`
	FolderType string `json:"folder_type"`
	Desc       string `json:"desc"`
	IsLocked   bool   `json:"is_locked"`
}

// handleSnapshotCreate serves POST /v1/snapshot/snapshot.
func (s *Server) handleSnapshotCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.snapshotEndpoint("create", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req snapshotCreateRequest
	if err := json.Unmarshal(body, &req); err != nil || req.FolderID <= 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	if !validSnapshotKind(req.FolderType) {
		s.Error(w, client.CodeOperationFailed, "unknown folder type: "+req.FolderType)
		return
	}
	s.mu.Lock()
	folder, found := s.snapshotFolderByID(req.FolderType, req.FolderID)
	if !found {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "Folder not found")
		return
	}
	id := s.snapshotSeq
	s.snapshotSeq++
	name := fmt.Sprintf("GMT+00_%s_%d", time.Now().Format("2006-01-02_150405"), id)
	created := time.Now().Unix()
	snapshot := snapshotEntry(id, req.FolderID, req.FolderType, folder["folder_name"].(string), name, req.Desc, req.IsLocked, created)
	if s.snapshotEntries[req.FolderID] == nil {
		s.snapshotEntries[req.FolderID] = make(map[int]map[string]any)
	}
	s.snapshotEntries[req.FolderID][id] = snapshot
	folder["snapshot_number"] = len(s.snapshotEntries[req.FolderID])
	folder["latest_snapshot_timestamp"] = created
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// snapshotEditRequest is the decoded body of an edit.
type snapshotEditRequest struct {
	FolderID   int    `json:"folder_id"`
	FolderType string `json:"folder_type"`
	SnapshotID int    `json:"snapshot_id"`
	Desc       string `json:"desc"`
	IsLocked   bool   `json:"is_locked"`
}

// handleSnapshotEdit serves PUT /v1/snapshot/snapshot.
func (s *Server) handleSnapshotEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.snapshotEndpoint("edit", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req snapshotEditRequest
	if err := json.Unmarshal(body, &req); err != nil || req.FolderID <= 0 || req.SnapshotID <= 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	if !validSnapshotKind(req.FolderType) {
		s.Error(w, client.CodeOperationFailed, "unknown folder type: "+req.FolderType)
		return
	}
	s.mu.Lock()
	_, folderOK := s.snapshotFolderByID(req.FolderType, req.FolderID)
	var snapshot map[string]any
	found := false
	if folderOK {
		snapshot, found = s.snapshotEntries[req.FolderID][req.SnapshotID]
	}
	if found {
		snapshot["desc"] = req.Desc
		snapshot["is_locked"] = req.IsLocked
	}
	s.mu.Unlock()
	if !folderOK {
		s.Error(w, client.CodeNotFound, "Folder not found")
		return
	}
	if !found {
		s.Error(w, client.CodeNotFound, "Snapshot not found")
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// snapshotDeleteRequest is the decoded DELETE body.
type snapshotDeleteRequest struct {
	FolderID    int    `json:"folder_id"`
	FolderType  string `json:"folder_type"`
	SnapshotIDs []int  `json:"snapshot_ids"`
}

// handleSnapshotDelete serves DELETE /v1/snapshot/snapshot, with the ids in
// the body. Locked snapshots are removed just the same.
func (s *Server) handleSnapshotDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.snapshotEndpoint("delete", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req snapshotDeleteRequest
	if err := json.Unmarshal(body, &req); err != nil || req.FolderID <= 0 || len(req.SnapshotIDs) == 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	if !validSnapshotKind(req.FolderType) {
		s.Error(w, client.CodeOperationFailed, "unknown folder type: "+req.FolderType)
		return
	}
	s.mu.Lock()
	folder, folderOK := s.snapshotFolderByID(req.FolderType, req.FolderID)
	if folderOK {
		for _, id := range req.SnapshotIDs {
			delete(s.snapshotEntries[req.FolderID], id)
		}
		folder["snapshot_number"] = len(s.snapshotEntries[req.FolderID])
	}
	s.mu.Unlock()
	if !folderOK {
		s.Error(w, client.CodeNotFound, "Folder not found")
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// snapshotCloneRequest is the decoded body of a clone.
type snapshotCloneRequest struct {
	FolderID   int    `json:"folder_id"`
	FolderType string `json:"folder_type"`
	SnapshotID int    `json:"snapshot_id"`
	NewName    string `json:"new_name"`
}

// handleSnapshotClone serves POST /v1/snapshot/snapshot/clone. The clone
// materialises as an ordinary shared folder beside the original, so the
// mock creates one, matching the real app.
func (s *Server) handleSnapshotClone(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.snapshotEndpoint("clone", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req snapshotCloneRequest
	if err := json.Unmarshal(body, &req); err != nil || req.FolderID <= 0 || req.SnapshotID <= 0 || strings.TrimSpace(req.NewName) == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	if !validSnapshotKind(req.FolderType) {
		s.Error(w, client.CodeOperationFailed, "unknown folder type: "+req.FolderType)
		return
	}
	s.mu.Lock()
	_, folderOK := s.snapshotFolderByID(req.FolderType, req.FolderID)
	found := false
	if folderOK {
		_, found = s.snapshotEntries[req.FolderID][req.SnapshotID]
	}
	if !folderOK {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "Folder not found")
		return
	}
	if !found {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "Snapshot not found")
		return
	}
	if s.shareByName(req.NewName) {
		s.mu.Unlock()
		s.Error(w, client.CodeOperationFailed, "Share already exists")
		return
	}
	path := "/volume1/" + req.NewName
	id := s.shareSeq
	s.shareSeq++
	share := shareEntry(id, req.NewName, path, "/volume1", false)
	s.shareEntries[id] = share
	s.shareACLs[path] = map[string]int{"group:admin": 7}
	s.snapshotFolders["share"] = append(s.snapshotFolders["share"], snapshotFolder(id, req.NewName, 0, -1))
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}
