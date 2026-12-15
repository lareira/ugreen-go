package mockugos

// iSCSI endpoints of the mock: LUNs, initiator groups, targets, and the
// global SAN Manager settings. The wire shapes follow the SAN Manager's
// web bundle: lists answer {results, total} (results null when empty),
// mutating calls answer an empty data object, and LUN deletion plus
// target-with-LUN deletion require the X-CurPass-Token header.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
)

// iscsiErr is one iSCSI endpoint's failure knob.
type iscsiErr struct {
	code int
	msg  string
}

const bytesPerGB = 1024 * 1024 * 1024

// iscsiLUNEntry builds one LUN entry. size is in bytes.
func iscsiLUNEntry(id int, name, desc string, size int64, sizeType, volume, lunType string) map[string]any {
	return map[string]any{
		"id": id, "name": name, "desc": desc,
		"used_size": int64(-1), "size": size, "size_type": sizeType,
		"type": lunType, "status": 0, "uuid": "mock-lun-uuid",
		"volume_name": volume, "volume_label": "Volume 1",
		"access_type": "default", "group_access": []map[string]any{}, "targets": []map[string]any{},
		"enable_fua": false, "broken_reason": 0,
	}
}

// defaultISCSILUNs returns the mock's initial LUN list: one thin 10 GB LUN
// on volume1.
func defaultISCSILUNs() map[int]map[string]any {
	lun := iscsiLUNEntry(1, "data-lun", "mock data LUN", 10*bytesPerGB, "GB", "volume1", "thin")
	lun["targets"] = []map[string]any{{
		"target_id": 1, "target_name": "target1", "target_iqn": "iqn.2025-03.com.ugreen:target-1.mock",
	}}
	return map[int]map[string]any{1: lun}
}

// defaultISCSIGroups returns the mock's initial initiator group.
func defaultISCSIGroups() map[int]map[string]any {
	return map[int]map[string]any{
		1: {
			"id": 1, "name": "workstations", "desc": "mock initiators",
			"initiator_iqns": []string{"iqn.1994-05.com.redhat:workstation1"},
			"status":         0,
		},
	}
}

// defaultISCSITargets returns the mock's initial target, mapped to the
// default LUN.
func defaultISCSITargets() map[int]map[string]any {
	return map[int]map[string]any{
		1: {
			"id": 1, "name": "target1", "iqn": "iqn.2025-03.com.ugreen:target-1.mock",
			"chap_type": "close", "luns": []map[string]any{{"lun_id": 1, "lun_name": "data-lun"}},
			"chap_info":       map[string]any{"type": 0, "userid": "", "mutual_userid": ""},
			"enable_head_crc": false, "enable_data_crc": false, "multi_conn": false,
			"status": 1, "ready_state": 0,
		},
	}
}

// defaultISCSISettings returns the captured default global settings.
func defaultISCSISettings() map[string]any {
	return map[string]any{
		"iqn_prefix": "iqn.2025-03.com.ugreen", "port": 3260,
		"type": 0, "userid": "", "mutual_userid": "",
	}
}

// ISCSILUNCount returns how many LUNs the mock holds.
func (s *Server) ISCSILUNCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.iscsiLUNs)
}

// ISCSIGroupCount returns how many initiator groups the mock holds.
func (s *Server) ISCSIGroupCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.iscsiGroups)
}

// ISCSITargetCount returns how many targets the mock holds.
func (s *Server) ISCSITargetCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.iscsiTargets)
}

// ISCSICountFor returns how many times an iSCSI endpoint was requested.
func (s *Server) ISCSICountFor(endpoint string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.iscsiCounts[endpoint]
}

// LastISCSIBody returns the last request body served for an iSCSI endpoint.
func (s *Server) LastISCSIBody(endpoint string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.iscsiLastBody[endpoint]
}

// LastISCSIQuery returns the last query parameters served for an iSCSI
// endpoint.
func (s *Server) LastISCSIQuery(endpoint string) url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.iscsiLastQuery[endpoint].Clone()
}

// SetISCSIError makes an iSCSI endpoint fail with the given UGOS error code
// and message. Pass code 0 to restore success.
func (s *Server) SetISCSIError(endpoint string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.iscsiErrors[endpoint] = iscsiErr{code: code, msg: msg}
}

// SetISCSISettings overrides the global settings data.
func (s *Server) SetISCSISettings(settings map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.iscsiSettings = settings
}

// iscsiEndpoint records one iSCSI endpoint request and returns its failure
// knob.
func (s *Server) iscsiEndpoint(endpoint, body string, query url.Values) (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.iscsiCounts[endpoint]++
	s.iscsiLastBody[endpoint] = body
	s.iscsiLastQuery[endpoint] = query
	e := s.iscsiErrors[endpoint]
	return e.code, e.msg
}

func (s *Server) iscsiBody(r *http.Request) ([]byte, bool) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, false
	}
	return body, true
}

// verifyISCSIPassword checks the sealed X-CurPass-Token against the
// authenticated user's password, answering 1101 on any failure, as the
// real NAS does for iSCSI deletion.
func (s *Server) verifyISCSIPassword(w http.ResponseWriter, r *http.Request) bool {
	sealed := r.Header.Get("X-CurPass-Token")
	if sealed == "" {
		s.Error(w, client.CodePasswordVerify, "Password verification failed!")
		return false
	}
	password, err := s.rsaDecrypt(sealed)
	if err != nil {
		s.Error(w, client.CodePasswordVerify, "Password verification failed!")
		return false
	}
	sess, ok := s.requireAuth(w, r)
	if !ok {
		return false
	}
	s.mu.Lock()
	want, hasUser := s.users[sess.user]
	s.mu.Unlock()
	if !hasUser || password != want {
		s.Error(w, client.CodePasswordVerify, "Password verification failed!")
		return false
	}
	return true
}

// stripCHAPSecrets removes the sealed password fields from a chap_info
// object before it is stored and served, matching the real responses.
func stripCHAPSecrets(info map[string]any) map[string]any {
	if info == nil {
		return map[string]any{"type": 0}
	}
	out := make(map[string]any, len(info))
	for k, v := range info {
		if k == "password" || k == "mutual_password" {
			continue
		}
		out[k] = v
	}
	return out
}

// numericID converts a JSON-decoded number to an int. JSON numbers decode
// as float64, while internally built maps use int.
func numericID(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

// handleISCSILUN serves GET/POST/PUT/DELETE /v1/iscsi/lun.
func (s *Server) handleISCSILUN(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleISCSILUNList(w, r)
	case http.MethodPost:
		s.handleISCSILUNCreate(w, r)
	case http.MethodPut:
		s.handleISCSILUNUpdate(w, r)
	case http.MethodDelete:
		s.handleISCSILUNDelete(w, r)
	default:
		s.Error(w, codeMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleISCSILUNList(w http.ResponseWriter, r *http.Request) {
	code, msg := s.iscsiEndpoint("lun/list", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	list := make([]map[string]any, 0, len(s.iscsiLUNs))
	for _, l := range s.iscsiLUNs {
		list = append(list, l)
	}
	s.mu.Unlock()
	var results any
	if len(list) > 0 {
		results = list
	}
	writeEnvelope(w, 200, "success", map[string]any{"results": results, "total": len(list)}, s.elapsed())
}

// iscsiLUNRequest is the create/edit body of a LUN.
type iscsiLUNRequest struct {
	Name        string           `json:"name"`
	Desc        string           `json:"desc"`
	Size        float64          `json:"size"`
	SizeType    string           `json:"size_type"`
	VolumeName  string           `json:"volume_name"`
	Type        string           `json:"type"`
	EnableFUA   bool             `json:"enable_fua"`
	AccessType  string           `json:"access_type"`
	GroupAccess []map[string]any `json:"group_access"`
}

// iscsiSizeBytes converts a request size in size_type units to bytes.
func iscsiSizeBytes(size float64, sizeType string) int64 {
	if strings.EqualFold(sizeType, "TB") {
		return int64(size * 1024 * bytesPerGB)
	}
	return int64(size * bytesPerGB)
}

func (s *Server) handleISCSILUNCreate(w http.ResponseWriter, r *http.Request) {
	body, ok := s.iscsiBody(r)
	if !ok {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	code, msg := s.iscsiEndpoint("lun/create", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req iscsiLUNRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Name == "" || req.VolumeName == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, l := range s.iscsiLUNs {
		if l["name"] == req.Name {
			s.mu.Unlock()
			s.Error(w, client.CodeOperationFailed, "LUN name already exists")
			return
		}
	}
	id := s.iscsiLUNSeq
	s.iscsiLUNSeq++
	entry := iscsiLUNEntry(id, req.Name, req.Desc, iscsiSizeBytes(req.Size, req.SizeType), req.SizeType, req.VolumeName, req.Type)
	s.iscsiLUNs[id] = entry
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

func (s *Server) handleISCSILUNUpdate(w http.ResponseWriter, r *http.Request) {
	body, ok := s.iscsiBody(r)
	if !ok {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	code, msg := s.iscsiEndpoint("lun/update", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || id <= 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	var req iscsiLUNRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Name == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	l, ok := s.iscsiLUNs[id]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "LUN not found")
		return
	}
	for otherID, other := range s.iscsiLUNs {
		if otherID != id && other["name"] == req.Name {
			s.mu.Unlock()
			s.Error(w, client.CodeOperationFailed, "LUN name already exists")
			return
		}
	}
	l["name"] = req.Name
	l["desc"] = req.Desc
	l["size"] = iscsiSizeBytes(req.Size, req.SizeType)
	l["size_type"] = req.SizeType
	l["enable_fua"] = req.EnableFUA
	if req.AccessType != "" {
		l["access_type"] = req.AccessType
	}
	if req.GroupAccess != nil {
		l["group_access"] = req.GroupAccess
	}
	for _, t := range s.iscsiTargets {
		for _, tl := range t["luns"].([]map[string]any) {
			if numericID(tl["lun_id"]) == id {
				tl["lun_name"] = req.Name
			}
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

func (s *Server) handleISCSILUNDelete(w http.ResponseWriter, r *http.Request) {
	body, ok := s.iscsiBody(r)
	if !ok {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	code, msg := s.iscsiEndpoint("lun/delete", string(body), r.URL.Query())
	if !s.verifyISCSIPassword(w, r) {
		return
	}
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		LUNIDs []int `json:"lun_ids"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, id := range req.LUNIDs {
		delete(s.iscsiLUNs, id)
		for _, t := range s.iscsiTargets {
			t["luns"] = removeTargetLUN(t["luns"], id)
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// removeTargetLUN filters a target's LUN list.
func removeTargetLUN(raw any, lunID int) []map[string]any {
	luns, _ := raw.([]map[string]any)
	out := make([]map[string]any, 0, len(luns))
	for _, l := range luns {
		if id, _ := l["lun_id"].(int); id != lunID {
			out = append(out, l)
		}
	}
	return out
}

func (s *Server) handleISCSILUNExist(w http.ResponseWriter, r *http.Request) {
	code, msg := s.iscsiEndpoint("lun/exist", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	name := r.URL.Query().Get("name")
	s.mu.Lock()
	exists := false
	for _, l := range s.iscsiLUNs {
		if l["name"] == name {
			exists = true
			break
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"is_exist": exists}, s.elapsed())
}

// handleISCSIPredict serves the next auto-generated name for a resource
// kind ("lun", "group", or "target").
func (s *Server) handleISCSIPredict(w http.ResponseWriter, r *http.Request, kind string) {
	code, msg := s.iscsiEndpoint(kind+"/predict", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	switch kind {
	case "lun":
		seq := s.iscsiLUNSeq
		s.mu.Unlock()
		writeEnvelope(w, 200, "success", map[string]any{"name": "LUN-" + strconv.Itoa(seq)}, s.elapsed())
	case "group":
		seq := s.iscsiGroupSeq
		s.mu.Unlock()
		writeEnvelope(w, 200, "success", map[string]any{"name": "Group-" + strconv.Itoa(seq)}, s.elapsed())
	default:
		seq := s.iscsiTargetSeq
		s.mu.Unlock()
		writeEnvelope(w, 200, "success", map[string]any{
			"name": "Target-" + strconv.Itoa(seq),
			"iqn":  "iqn.2025-03.com.ugreen:target-" + strconv.Itoa(seq) + ".mock",
		}, s.elapsed())
	}
}

// handleISCSIPage serves the page index of a LUN or target. The mock holds
// everything on page 1.
func (s *Server) handleISCSIPage(w http.ResponseWriter, r *http.Request) {
	endpoint := "lun/page"
	if strings.HasPrefix(r.URL.Path, "/ugreen/v1/iscsi/target/") {
		endpoint = "target/page"
	}
	code, msg := s.iscsiEndpoint(endpoint, "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{"page": 1}, s.elapsed())
}

// iscsiGroupRequest is the create/edit body of an initiator group.
type iscsiGroupRequest struct {
	Name string   `json:"name"`
	Desc string   `json:"desc"`
	IQNs []string `json:"iqns"`
}

func (s *Server) handleISCSIGroup(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleISCSIGroupList(w, r)
	case http.MethodPost:
		s.handleISCSIGroupCreate(w, r)
	case http.MethodPut:
		s.handleISCSIGroupUpdate(w, r)
	case http.MethodDelete:
		s.handleISCSIGroupDelete(w, r)
	default:
		s.Error(w, codeMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleISCSIGroupList(w http.ResponseWriter, r *http.Request) {
	code, msg := s.iscsiEndpoint("group/list", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	list := make([]map[string]any, 0, len(s.iscsiGroups))
	for _, g := range s.iscsiGroups {
		list = append(list, g)
	}
	s.mu.Unlock()
	var results any
	if len(list) > 0 {
		results = list
	}
	writeEnvelope(w, 200, "success", map[string]any{"results": results, "total": len(list)}, s.elapsed())
}

func (s *Server) handleISCSIGroupCreate(w http.ResponseWriter, r *http.Request) {
	body, ok := s.iscsiBody(r)
	if !ok {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	code, msg := s.iscsiEndpoint("group/create", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req iscsiGroupRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Name == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, g := range s.iscsiGroups {
		if g["name"] == req.Name {
			s.mu.Unlock()
			s.Error(w, client.CodeOperationFailed, "Group name already exists")
			return
		}
	}
	id := s.iscsiGroupSeq
	s.iscsiGroupSeq++
	s.iscsiGroups[id] = map[string]any{
		"id": id, "name": req.Name, "desc": req.Desc,
		"initiator_iqns": req.IQNs, "status": 0,
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

func (s *Server) handleISCSIGroupUpdate(w http.ResponseWriter, r *http.Request) {
	body, ok := s.iscsiBody(r)
	if !ok {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	code, msg := s.iscsiEndpoint("group/update", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || id <= 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	var req iscsiGroupRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Name == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	g, ok := s.iscsiGroups[id]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "Group not found")
		return
	}
	for otherID, other := range s.iscsiGroups {
		if otherID != id && other["name"] == req.Name {
			s.mu.Unlock()
			s.Error(w, client.CodeOperationFailed, "Group name already exists")
			return
		}
	}
	g["name"] = req.Name
	g["desc"] = req.Desc
	g["initiator_iqns"] = req.IQNs
	for _, l := range s.iscsiLUNs {
		for _, ga := range l["group_access"].([]map[string]any) {
			if numericID(ga["group_id"]) == id {
				ga["group_name"] = req.Name
			}
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

func (s *Server) handleISCSIGroupDelete(w http.ResponseWriter, r *http.Request) {
	body, ok := s.iscsiBody(r)
	if !ok {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	code, msg := s.iscsiEndpoint("group/delete", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		GroupIDs []int `json:"group_ids"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, id := range req.GroupIDs {
		delete(s.iscsiGroups, id)
		for _, l := range s.iscsiLUNs {
			l["group_access"] = removeLUNGroupAccess(l["group_access"], id)
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

func (s *Server) handleISCSIGroupExist(w http.ResponseWriter, r *http.Request) {
	code, msg := s.iscsiEndpoint("group/exist", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	name := r.URL.Query().Get("name")
	s.mu.Lock()
	exists := false
	for _, g := range s.iscsiGroups {
		if g["name"] == name {
			exists = true
			break
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"is_exist": exists}, s.elapsed())
}

func (s *Server) handleISCSIGroupBind(w http.ResponseWriter, r *http.Request) {
	code, msg := s.iscsiEndpoint("group/bind", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	id, _ := strconv.Atoi(r.URL.Query().Get("group_id"))
	s.mu.Lock()
	bound := make([]map[string]any, 0)
	for _, l := range s.iscsiLUNs {
		groups, _ := l["group_access"].([]map[string]any)
		for _, g := range groups {
			if numericID(g["group_id"]) == id {
				bound = append(bound, l)
				break
			}
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"result": bound}, s.elapsed())
}

func (s *Server) handleISCSIGroupCheck(w http.ResponseWriter, r *http.Request) {
	body, ok := s.iscsiBody(r)
	if !ok {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	code, msg := s.iscsiEndpoint("group/check", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		IQNs []string `json:"iqns"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	result := make([]map[string]any, 0, len(req.IQNs))
	for _, iqn := range req.IQNs {
		entry := map[string]any{"iqn": iqn, "is_exist": false, "group_name": ""}
		for _, g := range s.iscsiGroups {
			iqns, _ := g["initiator_iqns"].([]string)
			for _, existing := range iqns {
				if existing == iqn {
					entry["is_exist"] = true
					entry["group_name"] = g["name"]
				}
			}
		}
		result = append(result, entry)
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"result": result}, s.elapsed())
}

// iscsiTargetRequest is the create/edit body of a target.
type iscsiTargetRequest struct {
	ID        int            `json:"id"`
	Name      string         `json:"name"`
	IQN       string         `json:"iqn"`
	LUNID     int            `json:"lun_id"`
	MultiConn bool           `json:"multi_conn"`
	CHAPType  string         `json:"chap_type"`
	CHAPInfo  map[string]any `json:"chap_info"`
	CRCInfo   map[string]any `json:"crc_info"`
}

func (s *Server) handleISCSITarget(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleISCSITargetList(w, r)
	case http.MethodPost:
		s.handleISCSITargetCreate(w, r)
	case http.MethodPut:
		s.handleISCSITargetUpdate(w, r)
	case http.MethodDelete:
		s.handleISCSITargetDelete(w, r)
	default:
		s.Error(w, codeMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleISCSITargetList(w http.ResponseWriter, r *http.Request) {
	code, msg := s.iscsiEndpoint("target/list", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	list := make([]map[string]any, 0, len(s.iscsiTargets))
	for _, t := range s.iscsiTargets {
		list = append(list, t)
	}
	s.mu.Unlock()
	var results any
	if len(list) > 0 {
		results = list
	}
	writeEnvelope(w, 200, "success", map[string]any{"results": results, "total": len(list)}, s.elapsed())
}

func (s *Server) handleISCSITargetCreate(w http.ResponseWriter, r *http.Request) {
	body, ok := s.iscsiBody(r)
	if !ok {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	code, msg := s.iscsiEndpoint("target/create", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	var req iscsiTargetRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Name == "" || req.IQN == "" || req.LUNID <= 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	l, ok := s.iscsiLUNs[req.LUNID]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "LUN not found")
		return
	}
	for _, t := range s.iscsiTargets {
		if t["name"] == req.Name || t["iqn"] == req.IQN {
			s.mu.Unlock()
			s.Error(w, client.CodeOperationFailed, "Target already exists")
			return
		}
	}
	id := s.iscsiTargetSeq
	s.iscsiTargetSeq++
	chapInfo := stripCHAPSecrets(req.CHAPInfo)
	s.iscsiTargets[id] = map[string]any{
		"id": id, "name": req.Name, "iqn": req.IQN,
		"chap_type":       req.CHAPType,
		"luns":            []map[string]any{{"lun_id": req.LUNID, "lun_name": l["name"]}},
		"chap_info":       chapInfo,
		"enable_head_crc": false, "enable_data_crc": false, "multi_conn": req.MultiConn,
		"status": 1, "ready_state": 0,
	}
	l["targets"] = appendLUNTarget(l["targets"], map[string]any{
		"target_id": id, "target_name": req.Name, "target_iqn": req.IQN,
	})
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// appendLUNTarget appends a target reference to a LUN's targets list.
func appendLUNTarget(raw any, target map[string]any) []map[string]any {
	targets, _ := raw.([]map[string]any)
	return append(targets, target)
}

func (s *Server) handleISCSITargetUpdate(w http.ResponseWriter, r *http.Request) {
	body, ok := s.iscsiBody(r)
	if !ok {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	code, msg := s.iscsiEndpoint("target/update", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || id <= 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	var req iscsiTargetRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Name == "" || req.IQN == "" {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	t, ok := s.iscsiTargets[id]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "Target not found")
		return
	}
	for otherID, other := range s.iscsiTargets {
		if otherID != id && (other["name"] == req.Name || other["iqn"] == req.IQN) {
			s.mu.Unlock()
			s.Error(w, client.CodeOperationFailed, "Target already exists")
			return
		}
	}
	t["name"] = req.Name
	t["iqn"] = req.IQN
	t["chap_type"] = req.CHAPType
	t["multi_conn"] = req.MultiConn
	if req.CHAPInfo != nil {
		t["chap_info"] = stripCHAPSecrets(req.CHAPInfo)
	}
	if req.CRCInfo != nil {
		t["enable_head_crc"] = req.CRCInfo["enable_head_crc"]
		t["enable_data_crc"] = req.CRCInfo["enable_data_crc"]
	}
	for _, l := range s.iscsiLUNs {
		for _, tl := range l["targets"].([]map[string]any) {
			if numericID(tl["target_id"]) == id {
				tl["target_name"] = req.Name
				tl["target_iqn"] = req.IQN
			}
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

func (s *Server) handleISCSITargetDelete(w http.ResponseWriter, r *http.Request) {
	body, ok := s.iscsiBody(r)
	if !ok {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	code, msg := s.iscsiEndpoint("target/delete", string(body), r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	s.deleteTargets(w, body)
}

// deleteTargets removes targets named in the body and clears their
// references from the mapped LUNs.
func (s *Server) deleteTargets(w http.ResponseWriter, body []byte) {
	var req struct {
		TargetIDs []int `json:"target_ids"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, id := range req.TargetIDs {
		delete(s.iscsiTargets, id)
		for _, l := range s.iscsiLUNs {
			l["targets"] = removeLUNTarget(l["targets"], id)
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

func removeLUNTarget(raw any, targetID int) []map[string]any {
	targets, _ := raw.([]map[string]any)
	out := make([]map[string]any, 0, len(targets))
	for _, t := range targets {
		if id, _ := t["target_id"].(int); id != targetID {
			out = append(out, t)
		}
	}
	return out
}

// removeLUNGroupAccess filters a LUN's group access rules.
func removeLUNGroupAccess(raw any, groupID int) []map[string]any {
	groups, _ := raw.([]map[string]any)
	out := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		if numericID(g["group_id"]) != groupID {
			out = append(out, g)
		}
	}
	return out
}

func (s *Server) handleISCSITargetDeleteWithLUN(w http.ResponseWriter, r *http.Request) {
	body, ok := s.iscsiBody(r)
	if !ok {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	code, msg := s.iscsiEndpoint("target/deleteWithLun", string(body), r.URL.Query())
	if !s.verifyISCSIPassword(w, r) {
		return
	}
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		TargetIDs []int `json:"target_ids"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, id := range req.TargetIDs {
		if t, ok := s.iscsiTargets[id]; ok {
			luns, _ := t["luns"].([]map[string]any)
			for _, l := range luns {
				if lunID, _ := l["lun_id"].(int); lunID != 0 {
					delete(s.iscsiLUNs, lunID)
					for _, other := range s.iscsiTargets {
						other["luns"] = removeTargetLUN(other["luns"], lunID)
					}
				}
			}
		}
		delete(s.iscsiTargets, id)
		for _, l := range s.iscsiLUNs {
			l["targets"] = removeLUNTarget(l["targets"], id)
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

func (s *Server) handleISCSITargetEnable(w http.ResponseWriter, r *http.Request, enabled bool) {
	endpoint := "target/disable"
	if enabled {
		endpoint = "target/enable"
	}
	code, msg := s.iscsiEndpoint(endpoint, "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	id, err := strconv.Atoi(r.URL.Query().Get("id"))
	if err != nil || id <= 0 {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	t, ok := s.iscsiTargets[id]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "Target not found")
		return
	}
	if enabled {
		t["status"] = 1
	} else {
		t["status"] = 0
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

func (s *Server) handleISCSITargetConn(w http.ResponseWriter, r *http.Request) {
	code, msg := s.iscsiEndpoint("target/conn", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	// The mock has no live initiator connections.
	writeEnvelope(w, 200, "success", map[string]any{"results": nil}, s.elapsed())
}

func (s *Server) handleISCSITargetExist(w http.ResponseWriter, r *http.Request) {
	code, msg := s.iscsiEndpoint("target/exist", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	name := r.URL.Query().Get("target_name")
	iqn := r.URL.Query().Get("target_iqn")
	s.mu.Lock()
	nameExist, iqnExist := false, false
	for _, t := range s.iscsiTargets {
		if name != "" && t["name"] == name {
			nameExist = true
		}
		if iqn != "" && t["iqn"] == iqn {
			iqnExist = true
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{
		"name_exist": nameExist, "iqn_exist": iqnExist,
	}, s.elapsed())
}

func (s *Server) handleISCSISetting(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		code, msg := s.iscsiEndpoint("setting/get", "", r.URL.Query())
		if s.failIfSet(w, code, msg) {
			return
		}
		s.mu.Lock()
		out := cloneMap(s.iscsiSettings)
		s.mu.Unlock()
		writeEnvelope(w, 200, "success", out, s.elapsed())
	case http.MethodPost:
		body, ok := s.iscsiBody(r)
		if !ok {
			s.Error(w, client.CodeValidation, "Parameter error!")
			return
		}
		code, msg := s.iscsiEndpoint("setting/set", string(body), r.URL.Query())
		if s.failIfSet(w, code, msg) {
			return
		}
		var req struct {
			IQNPrefix string         `json:"iqn_prefix"`
			Port      int            `json:"port"`
			CHAPInfo  map[string]any `json:"chap_info"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			s.Error(w, client.CodeValidation, "Parameter error!")
			return
		}
		s.mu.Lock()
		s.iscsiSettings["iqn_prefix"] = req.IQNPrefix
		s.iscsiSettings["port"] = req.Port
		if req.CHAPInfo != nil {
			s.iscsiSettings["type"] = req.CHAPInfo["type"]
			s.iscsiSettings["userid"] = req.CHAPInfo["userid"]
			s.iscsiSettings["mutual_userid"] = req.CHAPInfo["mutual_userid"]
		}
		s.mu.Unlock()
		writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
	default:
		s.Error(w, codeMethodNotAllowed, "method not allowed")
	}
}

func (s *Server) handleISCSIPortCheck(w http.ResponseWriter, r *http.Request) {
	code, msg := s.iscsiEndpoint("setting/portCheck", "", r.URL.Query())
	if s.failIfSet(w, code, msg) {
		return
	}
	port, err := strconv.Atoi(r.URL.Query().Get("port"))
	if err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{
		"is_available":       port != 3260,
		"is_system_reserved": port < 1024,
	}, s.elapsed())
}
