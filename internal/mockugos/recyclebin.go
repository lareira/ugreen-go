package mockugos

// Recycle Bin endpoints of the mock (issue #25), following the reconstructed
// wire contract: the two settings switches, the share/user bins, the bin
// listings through the file manager's v2 endpoint, restore/empty/permanent
// delete, and the scheduled cleanup plans.

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// recycleErr is one Recycle Bin endpoint's failure knob.
type recycleErr struct {
	code int
	msg  string
}

// recycleState is the mock's Recycle Bin state.
type recycleState struct {
	config   map[string]any
	bins     []map[string]any
	files    map[string][]map[string]any // "#recycle" path -> entries
	plans    []map[string]any
	planSeq  int
	counts   map[string]int
	lastBody map[string]string
	errors   map[string]recycleErr
}

func defaultRecycleBins() []map[string]any {
	return []map[string]any{
		{
			"name": "media", "path": "/volume1/media", "recycle_path": "/volume1/media/#recycle",
			"recycle_path_exist": true, "status": true, "share_id": 7, "user_id": 0,
			"allow_only_admin_recycle": true, "recycle_not_empty": true,
			"empty_recycle_task_id": "", "dynamic_cleaning_day": map[string]any{"interval": 30, "interval_unit": 4},
			"next_cleaning_time": "", "remaining_del_time": 0,
		},
		{
			"name": "agent", "path": "/home/agent", "recycle_path": "/home/agent/#recycle",
			"recycle_path_exist": true, "status": true, "share_id": 0, "user_id": 1008,
			"allow_only_admin_recycle": false, "recycle_not_empty": false,
			"empty_recycle_task_id": "", "dynamic_cleaning_day": map[string]any{"interval": 0, "interval_unit": 0},
			"next_cleaning_time": "", "remaining_del_time": 0,
		},
	}
}

func defaultRecycleFiles() map[string][]map[string]any {
	return map[string][]map[string]any{
		"/volume1/media/#recycle": {
			{
				"path": "/volume1/media/#recycle/old.txt", "name": "old.txt", "size": 38,
				"file_type": 0, "dtime": 1766182462, "remaining_del_time": 2500000,
				"owner": "agent", "uid": 1008, "mtime": 1766182400,
			},
			{
				"path": "/volume1/media/#recycle/keep.txt", "name": "keep.txt", "size": 12,
				"file_type": 0, "dtime": 1766182463, "remaining_del_time": 2500001,
				"owner": "agent", "uid": 1008, "mtime": 1766182401,
			},
		},
	}
}

func defaultRecyclePlans() []map[string]any {
	return []map[string]any{
		{
			"id": 1, "task_name": "", "default_task_name": "after 30 days",
			"cleaning_type": 1, "is_select_all": true, "shares": []any{}, "users": []any{},
			"first_run_time": 1766182462, "interval": 30, "interval_unit": 4,
			"dynamic_task_time": "12:00:00", "next_time": 1766268862,
		},
	}
}

func defaultRecycleState() recycleState {
	return recycleState{
		config:   map[string]any{"desktop_recycle": true, "dir_recycle": false},
		bins:     defaultRecycleBins(),
		files:    defaultRecycleFiles(),
		plans:    defaultRecyclePlans(),
		planSeq:  1,
		counts:   make(map[string]int),
		lastBody: make(map[string]string),
		errors:   make(map[string]recycleErr),
	}
}

// RecycleRequestCount returns the number of requests the mock served for one
// Recycle Bin endpoint key.
func (s *Server) RecycleRequestCount(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recycle.counts[name]
}

// LastRecycleBody returns the last request body the mock received for one
// Recycle Bin endpoint key.
func (s *Server) LastRecycleBody(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recycle.lastBody[name]
}

// SetRecycleError makes one Recycle Bin endpoint fail with the given UGOS
// error code and message. Pass code 0 to restore success.
func (s *Server) SetRecycleError(name string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if code == 0 {
		delete(s.recycle.errors, name)
		return
	}
	s.recycle.errors[name] = recycleErr{code: code, msg: msg}
}

// RecyclePlanCount returns how many cleanup plans the mock holds.
func (s *Server) RecyclePlanCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.recycle.plans)
}

// RecycleFileCount returns how many entries the named bin holds.
func (s *Server) RecycleFileCount(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.recycle.files[path])
}

// handleRecycle serves the Recycle Bin endpoints. The caller has validated
// auth and stripped the version prefix.
func (s *Server) handleRecycle(w http.ResponseWriter, r *http.Request, name string) bool {
	key := strings.ReplaceAll(name, "/", "_")
	sw, ok := recycleRoutes[name]
	if !ok {
		return false
	}
	s.mu.Lock()
	s.recycle.counts[key]++
	if r.Body != nil {
		body, _ := readAll(r)
		s.recycle.lastBody[key] = string(body)
		r.Body = newBody(body)
	}
	errValue, fail := s.recycle.errors[key]
	s.mu.Unlock()
	if fail {
		s.Error(w, errValue.code, errValue.msg)
		return true
	}
	sw(s, w, r)
	return true
}

// recycleRoutes maps a route to its handler.
var recycleRoutes = map[string]func(*Server, http.ResponseWriter, *http.Request){
	"filemgr/getRecycleConf":    (*Server).handleRecycleConfig,
	"filemgr/setRecycleConf":    (*Server).handleRecycleSetConfig,
	"filemgr/getRecycleList":    (*Server).handleRecycleBins,
	"filemgr/switchRecycle":     (*Server).handleRecycleSwitch,
	"filemgr/restoreRecycle":    (*Server).handleRecycleRestore,
	"filemgr/emptyRecycleBin":   (*Server).handleRecycleEmpty,
	"filemgr/taskPlanList":      (*Server).handleRecyclePlans,
	"filemgr/shares":            (*Server).handleRecycleChoices,
	"filemgr/addPlan":           (*Server).handleRecyclePlanAdd,
	"filemgr/editScheduledTask": (*Server).handleRecyclePlanEdit,
	"filemgr/rmPlan":            (*Server).handleRecyclePlanRemove,
	"filemgr/delPaths":          (*Server).handleRecycleDeletePaths,
}

func (s *Server) handleRecycleConfig(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	cfg := s.recycle.config
	s.mu.Unlock()
	s.writeOK(w, cfg)
}

func (s *Server) handleRecycleSetConfig(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	for k, v := range body {
		s.recycle.config[k] = v
	}
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

func (s *Server) handleRecycleBins(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	shares := []map[string]any{}
	users := []map[string]any{}
	for _, b := range s.recycle.bins {
		if b["share_id"].(int) != 0 {
			shares = append(shares, b)
		} else {
			users = append(users, b)
		}
	}
	s.mu.Unlock()
	s.writeOK(w, map[string]any{"recycle_shares": shares, "recycle_users": users})
}

func (s *Server) handleRecycleSwitch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path      string `json:"path"`
		Status    bool   `json:"status"`
		AdminOnly *bool  `json:"allow_only_admin_recycle"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, b := range s.recycle.bins {
		if b["path"] == body.Path {
			b["status"] = body.Status
			if body.AdminOnly != nil {
				b["allow_only_admin_recycle"] = *body.AdminOnly
			}
			s.writeOK(w, map[string]any{})
			return
		}
	}
	s.Error(w, 1508, "Resource does not exist")
}

func (s *Server) handleRecycleRestore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, path := range body.Paths {
		for binPath, files := range s.recycle.files {
			kept := files[:0]
			for _, f := range files {
				if f["path"] != path {
					kept = append(kept, f)
				}
			}
			s.recycle.files[binPath] = kept
		}
	}
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

func (s *Server) handleRecycleEmpty(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Paths    []string `json:"paths"`
		RootType int      `json:"root_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(body.Paths) == 0 {
		for path := range s.recycle.files {
			s.recycle.files[path] = nil
		}
	} else {
		for _, path := range body.Paths {
			s.recycle.files[path] = nil
		}
	}
	for _, b := range s.recycle.bins {
		b["recycle_not_empty"] = false
	}
	s.writeOK(w, map[string]any{})
}

func (s *Server) handleRecyclePlans(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	plans := append([]map[string]any(nil), s.recycle.plans...)
	s.mu.Unlock()
	s.writeOK(w, map[string]any{"result": plans})
}

func (s *Server) handleRecycleChoices(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	shares := []map[string]any{}
	users := []map[string]any{}
	for _, b := range s.recycle.bins {
		target := map[string]any{"id": b["share_id"], "name": b["name"]}
		if b["share_id"].(int) != 0 {
			shares = append(shares, target)
		} else {
			target["id"] = b["user_id"]
			users = append(users, target)
		}
	}
	s.writeOK(w, map[string]any{"share": shares, "user": users})
}

func (s *Server) handleRecyclePlanAdd(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	s.recycle.planSeq++
	id := s.recycle.planSeq
	body["id"] = id
	s.recycle.plans = append(s.recycle.plans, body)
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

func (s *Server) handleRecyclePlanEdit(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	for i, p := range s.recycle.plans {
		if p["id"] == recycleInt(body["id"]) {
			s.recycle.plans[i] = body
			break
		}
	}
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

func (s *Server) handleRecyclePlanRemove(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	s.mu.Lock()
	for i, p := range s.recycle.plans {
		if recycleInt(p["id"]) == id {
			s.recycle.plans = append(s.recycle.plans[:i], s.recycle.plans[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

// handleRecycleDirList serves the recycle-bin form of
// /v2/filemgr/getDirFileListV2 (is_access_recycle true).
func (s *Server) handleRecycleDirList(w http.ResponseWriter, raw []byte) {
	var body struct {
		Path     string `json:"path"`
		RootType int    `json:"root_type"`
	}
	_ = json.Unmarshal(raw, &body)
	s.mu.Lock()
	defer s.mu.Unlock()
	if body.Path != "" {
		files := s.recycle.files[body.Path]
		s.writeOK(w, map[string]any{
			"left_tree":   map[string]any{},
			"right_files": map[string]any{"status": 0, "total": len(files), "files": files},
			"status":      0,
		})
		return
	}
	// A root lists the bins themselves. root_type 2 is the signed-in
	// account's own bin, 3 the shares, 4 every user bin.
	selected := s.recycle.bins
	if body.RootType == 2 {
		selected = nil
		for _, b := range s.recycle.bins {
			if b["name"] == "agent" {
				selected = []map[string]any{b}
				break
			}
		}
		if selected == nil {
			for _, b := range s.recycle.bins {
				if b["user_id"].(int) != 0 {
					selected = []map[string]any{b}
					break
				}
			}
		}
	}
	bins := []map[string]any{}
	for _, b := range selected {
		if body.RootType == 3 && b["share_id"].(int) == 0 {
			continue
		}
		if body.RootType == 4 && b["user_id"].(int) == 0 {
			continue
		}
		bins = append(bins, map[string]any{
			"name": b["name"], "path": b["recycle_path"], "file_type": 1,
			"recycle_status": 0, "size": 0, "dtime": 0, "remaining_del_time": 0,
			"owner": "", "uid": 0, "mtime": 0,
		})
	}
	s.writeOK(w, map[string]any{
		"left_tree":   map[string]any{},
		"right_files": map[string]any{"status": 0, "total": len(bins), "files": bins},
		"status":      0,
	})
}

// handleDirFileList dispatches the two uses of the file-manager listing:
// the recycle-bin listing (is_access_recycle true) and the normal file list.
func (s *Server) handleDirFileList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	raw, err := readAll(r)
	if err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	s.recycle.lastBody["filemgr_getDirFileListV2"] = string(raw)
	s.mu.Unlock()
	var probe struct {
		IsAccessRecycle bool `json:"is_access_recycle"`
	}
	_ = json.Unmarshal(raw, &probe)
	if probe.IsAccessRecycle {
		s.handleRecycleDirList(w, raw)
		return
	}
	r.Body = newBody(raw)
	s.handleFileList(w, r)
}

// handleRecycleDeletePaths serves the permanent delete of files inside a bin
// and delegates every other delPaths call to the file manager's handler.
func (s *Server) handleRecycleDeletePaths(w http.ResponseWriter, r *http.Request) {
	raw, err := readAll(r)
	if err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	var body struct {
		Paths   []string `json:"paths"`
		Forever bool     `json:"forever"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	inBin := body.Forever && len(body.Paths) > 0
	for _, path := range body.Paths {
		if !strings.Contains(path, "/#recycle/") {
			inBin = false
			break
		}
	}
	if !inBin {
		r.Body = newBody(raw)
		s.handleFileDelete(w, r)
		return
	}
	s.mu.Lock()
	for _, path := range body.Paths {
		for binPath, files := range s.recycle.files {
			kept := files[:0]
			for _, f := range files {
				if f["path"] != path {
					kept = append(kept, f)
				}
			}
			s.recycle.files[binPath] = kept
		}
	}
	s.mu.Unlock()
	s.writeOK(w, map[string]any{"result": ""})
}

// toInt converts a JSON number to int.
func recycleInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	default:
		return 0
	}
}
