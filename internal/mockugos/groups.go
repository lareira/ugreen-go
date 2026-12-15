package mockugos

// User-group endpoints of the mock (issue #14), mirroring the Control
// Panel's group list, detail, create, edit, and delete. The wire shape
// follows the web UI: the list wraps the groups in data.list, the detail is
// the group object in data, create answers {result: gid}, and delete takes
// the gids in a data array.
//
// A group references its members by user: the list reports them as
// [{name, uid}] and create/edit take the whole member list as [{name}].
// The built-in admin/users/ughomeusers groups are not listed, matching the
// NAS.

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
)

// groupErr is one group endpoint's failure knob.
type groupErr struct {
	code int
	msg  string
}

// defaultGroups returns the mock's administrator-created groups in the
// captured shape: a group with one member and one with two. Members are
// stored as uids and resolved to users when served.
func defaultGroups() map[int]map[string]any {
	return map[int]map[string]any{
		1000: groupEntry(1000, "family", "household accounts", []int{1001}),
		1001: groupEntry(1001, "ops", "operations staff", []int{1000, 1001}),
	}
}

// groupEntry builds one group; members are the member uids.
func groupEntry(gid int, name, description string, members []int) map[string]any {
	return map[string]any{
		"gid": gid, "groupname": name, "description": description,
		"users": members, "utime": int64(1700000000),
	}
}

// GroupCount returns how many groups the mock currently holds.
func (s *Server) GroupCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.groupEntries)
}

// GroupCountFor returns how many times a group endpoint was requested.
func (s *Server) GroupCountFor(endpoint string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.groupCounts[endpoint]
}

// LastGroupBody returns the last request body served for a group endpoint.
func (s *Server) LastGroupBody(endpoint string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.groupLastBody[endpoint]
}

// SetGroupError makes a group endpoint fail with the given UGOS error code
// and message. Pass code 0 to restore success.
func (s *Server) SetGroupError(endpoint string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.groupErrors[endpoint] = groupErr{code: code, msg: msg}
}

// groupEndpoint records one group endpoint request and returns its failure
// knob. body is stored for tests that assert the wire request.
func (s *Server) groupEndpoint(endpoint, body string) (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.groupCounts[endpoint]++
	s.groupLastBody[endpoint] = body
	e := s.groupErrors[endpoint]
	return e.code, e.msg
}

// handleGroupList serves GET /v1/group/list?reverse=...: the
// administrator-created groups wrapped in data.list.
func (s *Server) handleGroupList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	code, msg := s.groupEndpoint("list", "")
	if s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	list := make([]map[string]any, 0, len(s.groupEntries))
	for _, g := range s.groupEntries {
		list = append(list, s.groupListResponse(g))
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"list": list}, s.elapsed())
}

// handleGroupGet serves GET /v1/group/info/{gid}: one group in data, or a
// 404 envelope when the gid is unknown. The detail reports members by name,
// as the web UI's edit dialog reads them.
func (s *Server) handleGroupGet(w http.ResponseWriter, r *http.Request, path string) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	code, msg := s.groupEndpoint("get", "")
	if s.failIfSet(w, code, msg) {
		return
	}
	raw := strings.TrimPrefix(path, "group/info/")
	gid, err := strconv.Atoi(raw)
	if err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	g, ok := s.groupEntries[gid]
	var out map[string]any
	if ok {
		out = s.groupDetailResponse(g)
	}
	s.mu.Unlock()
	if !ok {
		s.Error(w, client.CodeNotFound, "Group not found")
		return
	}
	writeEnvelope(w, 200, "success", out, s.elapsed())
}

// groupMember is one member named in a create/edit body.
type groupMember struct {
	Name string `json:"name"`
}

// groupRequest is the decoded create/edit body: groupname, description, and
// the whole member list, members by name.
type groupRequest struct {
	GID         int           `json:"gid"`
	Name        string        `json:"groupname"`
	Description string        `json:"description"`
	Users       []groupMember `json:"users"`
}

// handleGroupCreate serves POST /v1/group/create: it creates a group and
// answers {result: gid}. A taken name or an unknown member answers 9999.
func (s *Server) handleGroupCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.groupEndpoint("create", string(body))
	if s.failIfSet(w, code, msg) {
		return
	}
	var req groupRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Name == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, g := range s.groupEntries {
		if g["groupname"] == req.Name {
			s.mu.Unlock()
			s.Error(w, client.CodeOperationFailed, "Group name already exists")
			return
		}
	}
	members, missing := s.resolveMembers(req.Users)
	if missing != "" {
		s.mu.Unlock()
		s.Error(w, client.CodeOperationFailed, "Failed to operate")
		return
	}
	gid := s.groupSeq
	s.groupSeq++
	s.groupEntries[gid] = groupEntry(gid, req.Name, req.Description, members)
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"result": gid}, s.elapsed())
}

// handleGroupEdit serves POST /v1/group/edit: it replaces the group's name,
// description, and whole member list, and answers an empty data object.
func (s *Server) handleGroupEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.groupEndpoint("edit", string(body))
	if s.failIfSet(w, code, msg) {
		return
	}
	var req groupRequest
	if err := json.Unmarshal(body, &req); err != nil || req.GID == 0 || req.Name == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	g, ok := s.groupEntries[req.GID]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "Group not found")
		return
	}
	for gid, other := range s.groupEntries {
		if gid != req.GID && other["groupname"] == req.Name {
			s.mu.Unlock()
			s.Error(w, client.CodeOperationFailed, "Group name already exists")
			return
		}
	}
	members, missing := s.resolveMembers(req.Users)
	if missing != "" {
		s.mu.Unlock()
		s.Error(w, client.CodeOperationFailed, "Failed to operate")
		return
	}
	g["groupname"] = req.Name
	g["description"] = req.Description
	g["users"] = members
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// handleGroupDelete serves DELETE /v1/group/delete: it removes the groups
// named in the body's gid array.
func (s *Server) handleGroupDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.groupEndpoint("delete", string(body))
	if s.failIfSet(w, code, msg) {
		return
	}
	var gids []int
	if err := json.Unmarshal(body, &gids); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, gid := range gids {
		delete(s.groupEntries, gid)
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// groupListResponse renders a stored group as the list does: members with
// their uid and name, null when the group has none.
func (s *Server) groupListResponse(g map[string]any) map[string]any {
	return map[string]any{
		"gid":         g["gid"],
		"groupname":   g["groupname"],
		"description": g["description"],
		"users":       s.groupMembers(g, true),
		"utime":       g["utime"],
	}
}

// groupDetailResponse renders a stored group as the detail does: members by
// name only, as the edit dialog reads them.
func (s *Server) groupDetailResponse(g map[string]any) map[string]any {
	return map[string]any{
		"groupname":   g["groupname"],
		"description": g["description"],
		"users":       s.groupMembers(g, false),
	}
}

// groupMembers resolves a group's stored member uids to user entries. It
// returns nil when no member remains, matching the NAS's null users.
func (s *Server) groupMembers(g map[string]any, withUID bool) []map[string]any {
	uids, _ := g["users"].([]int)
	out := make([]map[string]any, 0, len(uids))
	for _, uid := range uids {
		u, ok := s.userEntries[uid]
		if !ok {
			continue
		}
		member := map[string]any{"name": u["username"]}
		if withUID {
			member["uid"] = uid
		}
		out = append(out, member)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// resolveMembers maps member names to uids. It returns the missing name
// when one does not exist. The caller must hold s.mu.
func (s *Server) resolveMembers(users []groupMember) ([]int, string) {
	uids := make([]int, 0, len(users))
	for _, m := range users {
		found := false
		for uid, u := range s.userEntries {
			if u["username"] == m.Name {
				uids = append(uids, uid)
				found = true
				break
			}
		}
		if !found {
			return nil, m.Name
		}
	}
	return uids, ""
}
