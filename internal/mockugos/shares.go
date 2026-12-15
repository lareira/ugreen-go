package mockugos

// Shared-folder endpoints of the mock (issue #15), following the file
// manager's share API: the share list and settings, create/update/delete,
// and the per-path access list. Shares reference users and groups by name.
//
// Wire shape: the list answers {result: [Share]}, the settings and the
// created share are the object in data, update answers {result: ""}, and
// delete is password-protected with the current password RSA-sealed in
// X-CurPass-Token.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
)

// shareErr is one share endpoint's failure knob.
type shareErr struct {
	code int
	msg  string
}

// defaultShares returns the mock's shares in the captured shape: one plain
// share and one Time Machine target.
func defaultShares() map[int]map[string]any {
	return map[int]map[string]any{
		7: shareEntry(7, "media", "/volume1/media", "/volume1", false),
		8: shareEntry(8, "family", "/volume1/family", "/volume1", true),
	}
}

// shareEntry builds one share, with both the list and the settings fields.
func shareEntry(id int, name, path, volume string, timeBackup bool) map[string]any {
	return map[string]any{
		"id": id, "name": name, "path": path, "volume": volume,
		"filesystem": "btrfs", "owner": "root", "time_backup": timeBackup,
		"ctime": int64(1766182462), "mtime": int64(1792357980),
		"quota": int64(0), "unit": 1, "data_check": false,
		"network_places_hide": false, "no_permission_hide": true,
		"encrypt_status": 0,
	}
}

// defaultShareACLs returns the default access masks per share path. The
// administrator group keeps read/write; the household group has read.
func defaultShareACLs() map[string]map[string]int {
	return map[string]map[string]int{
		"/volume1/media":  {"group:admin": 7, "group:family": 4},
		"/volume1/family": {"group:admin": 7},
	}
}

// shareCount returns how many shares the mock currently holds.
func (s *Server) ShareCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.shareEntries)
}

// ShareCountFor returns how many times a share endpoint was requested.
func (s *Server) ShareCountFor(endpoint string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shareCounts[endpoint]
}

// LastShareBody returns the last request body served for a share endpoint.
func (s *Server) LastShareBody(endpoint string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shareLastBody[endpoint]
}

// LastShareQuery returns the last query parameters served for a share
// endpoint.
func (s *Server) LastShareQuery(endpoint string) url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shareLastQuery[endpoint].Clone()
}

// SetShareError makes a share endpoint fail with the given UGOS error code
// and message. Pass code 0 to restore success.
func (s *Server) SetShareError(endpoint string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shareErrors[endpoint] = shareErr{code: code, msg: msg}
}

// shareEndpoint records one share endpoint request and returns its failure
// knob.
func (s *Server) shareEndpoint(endpoint, body string, query url.Values) (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shareCounts[endpoint]++
	s.shareLastBody[endpoint] = body
	s.shareLastQuery[endpoint] = query
	e := s.shareErrors[endpoint]
	return e.code, e.msg
}

// shareByPath returns the share with the given path. The caller must hold
// s.mu.
func (s *Server) shareByPath(path string) (int, map[string]any, bool) {
	for id, share := range s.shareEntries {
		if share["path"] == path {
			return id, share, true
		}
	}
	return 0, nil, false
}

// shareByName reports whether a share of the given name exists. The caller
// must hold s.mu.
func (s *Server) shareByName(name string) bool {
	for _, share := range s.shareEntries {
		if strings.EqualFold(share["name"].(string), name) {
			return true
		}
	}
	return false
}

// hasUser reports whether a local user of the given name exists. The
// caller must hold s.mu.
func (s *Server) hasUser(name string) bool {
	for _, user := range s.userEntries {
		if user["username"] == name {
			return true
		}
	}
	return false
}

// hasGroup reports whether a group of the given name exists. The caller
// must hold s.mu.
func (s *Server) hasGroup(name string) bool {
	switch name {
	case "admin", "users", "ughomeusers":
		return true
	}
	for _, group := range s.groupEntries {
		if group["groupname"] == name {
			return true
		}
	}
	return false
}

// handleShareList serves GET /v1/filemgr/getShareList: the shares wrapped
// in data.result.
func (s *Server) handleShareList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	code, msg := s.shareEndpoint("list", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	list := make([]map[string]any, 0, len(s.shareEntries))
	for _, share := range s.shareEntries {
		list = append(list, map[string]any{
			"id": share["id"], "name": share["name"], "path": share["path"],
			"filesystem": share["filesystem"], "owner": share["owner"],
			"time_backup": share["time_backup"], "ctime": share["ctime"],
			"mtime": share["mtime"],
		})
	}
	s.mu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i]["id"].(int) < list[j]["id"].(int) })
	writeEnvelope(w, 200, "success", map[string]any{"result": list}, s.elapsed())
}

// handleShareGet serves GET /v1/filemgr/getShareFolderInfo?id=<id>: one
// share's settings, or a 404 envelope.
func (s *Server) handleShareGet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	code, msg := s.shareEndpoint("get", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || id <= 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	share, ok := s.shareEntries[id]
	var out map[string]any
	if ok {
		out = cloneMap(share)
	}
	s.mu.Unlock()
	if !ok {
		s.Error(w, client.CodeNotFound, "Share not found")
		return
	}
	writeEnvelope(w, 200, "success", out, s.elapsed())
}

// sharePermission is one entry of a create body or an ACL change.
type sharePermission struct {
	Type string `json:"type"`
	Name string `json:"name"`
	Mask int    `json:"permission_mask"`
}

// shareCreateRequest is the decoded create body.
type shareCreateRequest struct {
	Volume                string            `json:"volume"`
	Name                  string            `json:"name"`
	Quota                 int64             `json:"quota"`
	Unit                  int               `json:"unit"`
	DataCheck             bool              `json:"data_check"`
	NetworkPlacesHide     bool              `json:"network_places_hide"`
	NoPermissionHide      bool              `json:"no_permission_hide"`
	Permissions           []sharePermission `json:"permissions"`
	EnableRecycle         bool              `json:"enable_recycle"`
	AllowOnlyAdminRecycle bool              `json:"allow_only_admin_recycle"`
	OpenEncrypt           bool              `json:"open_encrypt"`
	EncryptSessionID      string            `json:"encrypt_session_id"`
}

// applySharePermissions checks each principal against the mock's users and
// groups, then records its mask. It returns the first missing name. The
// caller must hold s.mu.
func (s *Server) applySharePermissions(path string, perms []sharePermission) string {
	for _, p := range perms {
		switch p.Type {
		case "user":
			if !s.hasUser(p.Name) {
				return p.Name
			}
		case "group":
			if !s.hasGroup(p.Name) {
				return p.Name
			}
		default:
			return p.Name
		}
	}
	if s.shareACLs[path] == nil {
		s.shareACLs[path] = map[string]int{"group:admin": 7}
	}
	for _, p := range perms {
		s.shareACLs[path][p.Type+":"+p.Name] = p.Mask
	}
	return ""
}

// handleShareCreate serves POST /v2/filemgr/createShareFolder: it creates
// a share and answers the new object. An unknown principal or a taken name
// answers 9999.
func (s *Server) handleShareCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.shareEndpoint("create", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req shareCreateRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Volume == "" || req.Name == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	if s.shareByName(req.Name) {
		s.mu.Unlock()
		s.Error(w, client.CodeOperationFailed, "Share already exists")
		return
	}
	path := strings.TrimSuffix(req.Volume, "/") + "/" + req.Name
	if missing := s.applySharePermissions(path, req.Permissions); missing != "" {
		s.mu.Unlock()
		s.Error(w, client.CodeOperationFailed, "Failed to operate")
		return
	}
	id := s.shareSeq
	s.shareSeq++
	share := shareEntry(id, req.Name, path, req.Volume, false)
	share["quota"] = req.Quota
	share["unit"] = req.Unit
	share["data_check"] = req.DataCheck
	share["network_places_hide"] = req.NetworkPlacesHide
	share["no_permission_hide"] = req.NoPermissionHide
	s.shareEntries[id] = share
	out := cloneMap(share)
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", out, s.elapsed())
}

// shareSettings is the nested settings of an update body.
type shareSettings struct {
	DataCheck         bool   `json:"data_check"`
	Name              string `json:"name"`
	NetworkPlacesHide bool   `json:"network_places_hide"`
	Quota             int64  `json:"quota"`
	Volume            string `json:"volume"`
	Unit              int    `json:"unit"`
}

// shareUpdateRequest is the decoded update body. no_permission_hide sits
// beside set_share_folder_info, not inside it.
type shareUpdateRequest struct {
	ID               int               `json:"id"`
	Set              *shareSettings    `json:"set_share_folder_info"`
	Permissions      []sharePermission `json:"permissions"`
	NoPermissionHide bool              `json:"no_permission_hide"`
}

// handleShareUpdate serves POST /v1/filemgr/updateShareFolderInfo: it
// replaces the nested settings and answers {result: ""}. A body with the
// settings at the top level is accepted and changes nothing, as on the
// real NAS.
func (s *Server) handleShareUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.shareEndpoint("update", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req shareUpdateRequest
	if err := json.Unmarshal(body, &req); err != nil || req.ID <= 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	share, ok := s.shareEntries[req.ID]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "Share not found")
		return
	}
	if req.Set != nil {
		oldPath, _ := share["path"].(string)
		if req.Set.Name != "" {
			share["name"] = req.Set.Name
		}
		volume, _ := share["volume"].(string)
		if req.Set.Volume != "" {
			volume = req.Set.Volume
			share["volume"] = volume
		}
		if name, _ := share["name"].(string); name != "" && volume != "" {
			path := strings.TrimSuffix(volume, "/") + "/" + name
			share["path"] = path
			if oldPath != path {
				s.shareACLs[path] = s.shareACLs[oldPath]
				delete(s.shareACLs, oldPath)
			}
		}
		share["data_check"] = req.Set.DataCheck
		share["network_places_hide"] = req.Set.NetworkPlacesHide
		share["quota"] = req.Set.Quota
		share["unit"] = req.Set.Unit
	}
	share["no_permission_hide"] = req.NoPermissionHide
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"result": ""}, s.elapsed())
}

// handleShareACL serves GET /v2/filemgr/pathAcl?path=...: the access list
// grouped by group, with each group's members.
func (s *Server) handleShareACL(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	code, msg := s.shareEndpoint("acl", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	path := r.URL.Query().Get("path")
	s.mu.Lock()
	_, share, ok := s.shareByPath(path)
	var out map[string]any
	if ok {
		out = s.shareACLResponse(path, share)
	}
	s.mu.Unlock()
	if !ok {
		s.Error(w, client.CodeNotFound, "Share not found")
		return
	}
	writeEnvelope(w, 200, "success", out, s.elapsed())
}

// aclGroupSpec is a group and its member uids, for the ACL response.
type aclGroupSpec struct {
	name    string
	gid     int
	members []int
}

// shareACLGroups returns the groups the ACL reports: the built-in
// administrators group plus the mock's user-created groups. The caller
// must hold s.mu.
func (s *Server) shareACLGroups() []aclGroupSpec {
	specs := []aclGroupSpec{{name: "admin", gid: 10, members: []int{1000}}}
	gids := make([]int, 0, len(s.groupEntries))
	for gid := range s.groupEntries {
		gids = append(gids, gid)
	}
	sort.Ints(gids)
	for _, gid := range gids {
		group := s.groupEntries[gid]
		name, _ := group["groupname"].(string)
		members, _ := group["users"].([]int)
		specs = append(specs, aclGroupSpec{name: name, gid: gid, members: members})
	}
	return specs
}

// shareACLResponse renders one share's ACL. A user appears under the first
// group that lists them; a group with no remaining members is omitted, as
// on the real NAS. The caller must hold s.mu.
func (s *Server) shareACLResponse(path string, share map[string]any) map[string]any {
	masks := s.shareACLs[path]
	seen := make(map[int]bool)
	groups := make([]map[string]any, 0)
	total := 0
	for _, spec := range s.shareACLGroups() {
		groupMask, ok := masks["group:"+spec.name]
		if !ok {
			groupMask = -1
		}
		users := make([]map[string]any, 0, len(spec.members))
		for _, uid := range spec.members {
			if seen[uid] {
				continue
			}
			user, exists := s.userEntries[uid]
			if !exists {
				continue
			}
			seen[uid] = true
			username, _ := user["username"].(string)
			userMask, ok := masks["user:"+username]
			if !ok {
				userMask = -1
			}
			effective := userMask
			if effective == -1 {
				effective = groupMask
			}
			users = append(users, map[string]any{
				"username": username, "full_name": username, "uid": uid,
				"is_admin":        user["role"] == "admin",
				"permission_mask": effective, "select_permissions": userMask,
				"parent_permissions": -1,
			})
			total++
		}
		if len(users) == 0 {
			continue
		}
		groups = append(groups, map[string]any{
			"name": spec.name, "full_name": spec.name, "gid": spec.gid,
			"permission_mask": groupMask, "select_permissions": groupMask,
			"parent_permissions": -1, "users": users,
		})
	}
	return map[string]any{
		"acls": groups, "no_permission_hide": share["no_permission_hide"],
		"total_users": total,
	}
}

// aclChangeRequest is the decoded body of modifyPathAlc.
type aclChangeRequest struct {
	Path        string            `json:"path"`
	Permissions []sharePermission `json:"permissions"`
}

// handleShareACLSet serves POST /v1/filemgr/modifyPathAlc: it applies the
// named access changes and leaves every other entry alone. An unknown
// principal answers 9999.
func (s *Server) handleShareACLSet(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.shareEndpoint("acl/set", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req aclChangeRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Path == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	if _, _, ok := s.shareByPath(req.Path); !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "Share not found")
		return
	}
	if missing := s.applySharePermissions(req.Path, req.Permissions); missing != "" {
		s.mu.Unlock()
		s.Error(w, client.CodeOperationFailed, "Failed to operate")
		return
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// handleShareDelete serves DELETE /v2/filemgr/delSharedFolder?path=...:
// it validates the current user's password in X-CurPass-Token and removes
// the share and everything the mock keeps for it.
func (s *Server) handleShareDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	sess, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.shareEndpoint("delete", string(body), r.URL.Query())
	sealed := r.Header.Get("X-CurPass-Token")
	if sealed == "" {
		s.Error(w, client.CodeBadPassword, "Password verification failed")
		return
	}
	password, err := s.rsaDecrypt(sealed)
	if err != nil {
		s.Error(w, client.CodePasswordDecrypt, "Password decryption failed!")
		return
	}
	s.mu.Lock()
	want, hasUser := s.users[sess.user]
	s.mu.Unlock()
	if !hasUser || password != want {
		s.Error(w, client.CodeBadPassword, "Incorrect password. Operation failed")
		return
	}
	if s.failIfSet(w, code, msg) {
		return
	}
	path := r.URL.Query().Get("path")
	s.mu.Lock()
	id, _, ok := s.shareByPath(path)
	if ok {
		delete(s.shareEntries, id)
		delete(s.shareACLs, path)
	}
	s.mu.Unlock()
	if !ok {
		s.Error(w, client.CodeNotFound, "Share not found")
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{"result": ""}, s.elapsed())
}
