package mockugos

// User-management endpoints of the mock (issue #13), mirroring the shapes
// captured from the real NAS (UGOS Pro 1.17.0.0095): the Control Panel's
// user list, detail, create, edit, delete, and the name/password
// validators the web UI calls before submitting.
//
// The wire shape matches the captured traffic: the list wraps the users
// in data.list, the detail is the user object in data, create answers
// {result: uid}, and delete takes the uids in a data array with the
// current password RSA-sealed in X-CurPass-Token.

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
)

// userErr is one user endpoint's failure knob.
type userErr struct {
	code int
	msg  string
}

// defaultUsers returns the mock's user list in the captured shape: an
// administrator and a standard user. The administrator has the built-in
// system groups the NAS reports (admin, users); the standard user is in
// users only.
func defaultUsers() map[int]map[string]any {
	return map[int]map[string]any{
		1000: userEntry(1000, "agent", "admin", "",
			[]map[string]any{{"gid": 10, "name": "admin"}, {"gid": 100, "name": "users"}}, true, 10, 1),
		1001: userEntry(1001, "alice", "users", "alice@example.com",
			[]map[string]any{{"gid": 100, "name": "users"}}, true, 0, 0),
	}
}

// userEntry builds one user in the captured shape. groupList is the
// user's groups; the rest mirrors the fields the SDK models.
func userEntry(uid int, username, role, email string, groups []map[string]any, home bool, quota int64, unit int) map[string]any {
	otp := map[string]any{
		"issuer": "", "account": "", "secret": "",
		"create_time": "0001-01-01T00:00:00Z", "verify_time": "0001-01-01T00:00:00Z",
		"status": 0, "urgent_email": "",
	}
	return map[string]any{
		"uid": uid, "ugreen_no": 0, "icon_modify_time_sec": 0, "invite": false,
		"account_type": 0, "fullname": "", "otp_info": otp, "is_domain": false,
		"sex": 0, "cloud_backup": false, "role": role, "auth_list": nil,
		"enable_change_pwd": false, "deny_change_pwd": false, "enable_home_dir": home,
		"username": username, "password": "", "nickname": "", "phone": "",
		"email": email, "description": "", "expire_time": -1, "expire_date": "",
		"is_expired": false, "groups": groups, "mobile_guide": false,
		"dir_quota": quota, "unit": unit,
	}
}

// UserCount returns how many users the mock currently holds.
func (s *Server) UserCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.userEntries)
}

// UserCountFor returns how many times a user endpoint was requested.
func (s *Server) UserCountFor(endpoint string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.userCounts[endpoint]
}

// UserEmail returns the stored raw email of a user, for tests asserting
// that a masked read-modify-write preserved it.
func (s *Server) UserEmail(uid int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	email, _ := s.userEntries[uid]["email"].(string)
	return email
}

// LastUserBody returns the last request body served for a user endpoint.
func (s *Server) LastUserBody(endpoint string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.userLastBody[endpoint]
}

// SetUserError makes a user endpoint fail with the given UGOS error code
// and message. Pass code 0 to restore success.
func (s *Server) SetUserError(endpoint string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.userErrors[endpoint] = userErr{code: code, msg: msg}
}

// userEndpoint records one user endpoint request and returns its failure
// knob. body is stored for tests that assert the wire request.
func (s *Server) userEndpoint(endpoint, body string) (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.userCounts[endpoint]++
	s.userLastBody[endpoint] = body
	e := s.userErrors[endpoint]
	return e.code, e.msg
}

// handleUserList serves GET /v1/user/list?reverse=...: the users wrapped
// in data.list, as captured from the Control Panel.
func (s *Server) handleUserList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	code, msg := s.userEndpoint("list", "")
	if s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	list := make([]map[string]any, 0, len(s.userEntries))
	for _, u := range s.userEntries {
		list = append(list, userResponse(u))
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"list": list}, s.elapsed())
}

// handleUserGet serves GET /v1/user/uid/{uid}: one user in data, or a 404
// envelope when the uid is unknown.
func (s *Server) handleUserGet(w http.ResponseWriter, r *http.Request, path string) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	code, msg := s.userEndpoint("get", "")
	if s.failIfSet(w, code, msg) {
		return
	}
	raw := strings.TrimPrefix(path, "user/uid/")
	uid, err := strconv.Atoi(raw)
	if err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	u, ok := s.userEntries[uid]
	var out map[string]any
	if ok {
		out = userResponse(u)
	}
	s.mu.Unlock()
	if !ok {
		s.Error(w, client.CodeNotFound, "User not found")
		return
	}
	writeEnvelope(w, 200, "success", out, s.elapsed())
}

// handleUserNameCheck serves POST /v1/user/name/check: code 200 when the
// name is free, 1007 "Username already exists" when taken, as captured
// from the real NAS.
func (s *Server) handleUserNameCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.userEndpoint("name/check", string(body))
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	taken := false
	for _, u := range s.userEntries {
		if u["username"] == req.Name {
			taken = true
			break
		}
	}
	s.mu.Unlock()
	if taken {
		s.Error(w, client.CodeUsernameExists, "Username already exists, please enter another name!")
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// handleUserPasswordRule serves POST /v1/user/rule/password, the password
// policy validator the web UI calls before moving to the next create
// step. The mock accepts any non-empty password.
func (s *Server) handleUserPasswordRule(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.userEndpoint("rule/password", string(body))
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Username == "" || req.Password == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// userRequest is the decoded create/edit body. The SDK sends the fields
// the web UI sends; groups are objects with a name, as on the wire.
type userRequest struct {
	UID           int              `json:"uid"`
	Username      string           `json:"username"`
	Password      string           `json:"password"`
	Email         string           `json:"email"`
	Description   string           `json:"description"`
	Role          string           `json:"role"`
	Groups        []map[string]any `json:"groups"`
	EnableHomeDir bool             `json:"enable_home_dir"`
	DenyChangePwd bool             `json:"deny_change_pwd"`
	DirQuota      int64            `json:"dir_quota"`
	Unit          int              `json:"unit"`
	ExpireTime    int64            `json:"expire_time"`
	ExpireDate    string           `json:"expire_date"`
}

// handleUserCreate serves POST /v1/user/create: it creates a user and
// answers {result: uid}, as captured from the web UI. A duplicate name
// answers 1007.
func (s *Server) handleUserCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.userEndpoint("create", string(body))
	if s.failIfSet(w, code, msg) {
		return
	}
	var req userRequest
	if err := json.Unmarshal(body, &req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	if req.Username == "" || req.Password == "" || req.Role == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, u := range s.userEntries {
		if u["username"] == req.Username {
			s.Error(w, client.CodeUsernameExists, "Username already exists, please enter another name!")
			return
		}
	}
	uid := s.userSeq
	s.userSeq++
	s.userEntries[uid] = userEntry(uid, req.Username, req.Role, req.Email, userGroups(req.Role, req.Groups), req.EnableHomeDir, req.DirQuota, req.Unit)
	s.userEntries[uid]["description"] = req.Description
	s.userEntries[uid]["deny_change_pwd"] = req.DenyChangePwd
	s.userEntries[uid]["expire_time"] = int64(-1)
	writeEnvelope(w, 200, "success", map[string]any{"result": uid}, s.elapsed())
}

// handleUserEdit serves POST /v1/user/edit: it replaces the user's
// editable fields and answers an empty data object.
func (s *Server) handleUserEdit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.userEndpoint("edit", string(body))
	if s.failIfSet(w, code, msg) {
		return
	}
	var req userRequest
	if err := json.Unmarshal(body, &req); err != nil || req.UID == 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	u, ok := s.userEntries[req.UID]
	if ok {
		// A masked email sent back unchanged means "leave it alone", as the
		// web UI does for another user's form; an explicitly new address
		// replaces it.
		email := req.Email
		if current, _ := u["email"].(string); current != "" && req.Email == maskEmail(current) {
			email = current
		}
		u["username"] = req.Username
		u["email"] = email
		u["description"] = req.Description
		u["role"] = req.Role
		u["groups"] = userGroups(req.Role, req.Groups)
		u["enable_home_dir"] = req.EnableHomeDir
		u["deny_change_pwd"] = req.DenyChangePwd
		u["dir_quota"] = req.DirQuota
		u["unit"] = req.Unit
		u["expire_time"] = req.ExpireTime
		u["expire_date"] = req.ExpireDate
	}
	s.mu.Unlock()
	if !ok {
		s.Error(w, client.CodeNotFound, "User not found")
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// handleUserDelete serves DELETE /v1/user/delete: it validates the
// current user's password sealed in X-CurPass-Token (the web UI sends
// only that header for user deletion) and removes the users named in the
// body's data array.
func (s *Server) handleUserDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	sess, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	body, _ := io.ReadAll(r.Body)
	code, msg := s.userEndpoint("delete", string(body))
	sealed := r.Header.Get("X-CurPass-Token")
	if sealed == "" {
		s.Error(w, client.CodeBadPassword, "Incorrect password. Operation failed")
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
	var uids []int
	if err := json.Unmarshal(body, &uids); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, uid := range uids {
		delete(s.userEntries, uid)
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// userGroups returns the group memberships of a created user: the built-in
// system groups the NAS assigns by role, merged (deduped by name) with the
// explicit groups the request names. Names the mock does not know keep gid
// 0, mirroring a user-created group it does not model.
func userGroups(role string, groups []map[string]any) []map[string]any {
	known := map[string]int{"admin": 10, "users": 100, "ughomeusers": 133}
	builtins := []string{"users"}
	if role == "admin" {
		builtins = []string{"admin", "users"}
	}
	out := make([]map[string]any, 0, len(builtins)+len(groups))
	seen := make(map[string]bool, len(builtins)+len(groups))
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, map[string]any{"gid": known[name], "name": name})
	}
	for _, name := range builtins {
		add(name)
	}
	for _, g := range groups {
		name, _ := g["name"].(string)
		add(name)
	}
	return out
}

// userResponse returns a copy of a stored user as the NAS reports it: the
// email is masked on read (e.g. "s****e@example.com").
func userResponse(u map[string]any) map[string]any {
	out := cloneMap(u)
	if email, _ := out["email"].(string); email != "" {
		out["email"] = maskEmail(email)
	}
	return out
}

// maskEmail masks an email address the way the NAS does on read: the
// first and last local-part characters remain, the middle becomes "****".
func maskEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at <= 0 {
		return email
	}
	local, domain := email[:at], email[at:]
	if len(local) <= 1 {
		return local + "****" + domain
	}
	if len(local) == 2 {
		return local[:1] + "****" + local[1:] + domain
	}
	return local[:1] + "****" + local[len(local)-1:] + domain
}
