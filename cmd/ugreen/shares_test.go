package main

// CLI shared-folder-command tests (issue #15), run against the mock UGOS
// server — the single test seam of the SDK (docs/testing.md). They drive
// the CLI through run() and assert external behavior: exit codes, stdout,
// --dry-run previews, -o json output, read-modify-write settings, and the
// access rules that reference users and groups.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// shareArgs are the flags that point the CLI at the mock, after a cached
// session exists (see loginCLI).
func shareArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestShareList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"share", "list"}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share list exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"media", "/volume1/media", "family", "time-machine"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestShareListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "share", "list"}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share list -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Shares []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"shares"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got.Shares) != 2 {
		t.Fatalf("len(shares) = %d, want 2", len(got.Shares))
	}
	if got.Shares[0].ID != 7 || got.Shares[0].Name != "media" || got.Shares[0].Path != "/volume1/media" {
		t.Errorf("first share = %+v, want id 7 media", got.Shares[0])
	}
}

func TestShareListDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "share", "list"}, shareArgs(s)...)...)
	if code == 0 {
		t.Fatal("share list --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}

func TestShareGet(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"share", "get", "7"}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share get exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"media", "id 7", "/volume1/media", "quota 0 GB"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestShareGetJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "share", "get", "8"}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share get -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		ID     int    `json:"id"`
		Name   string `json:"name"`
		Path   string `json:"path"`
		Volume string `json:"volume"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.ID != 8 || got.Name != "family" || got.Path != "/volume1/family" || got.Volume != "/volume1" {
		t.Errorf("share = %+v, want id 8 family on /volume1", got)
	}
}

func TestShareCreate(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"share", "create", "--name", "scratch", "--volume", "/volume1",
		"--quota", "5", "--data-check", "--hide-network",
		"--user", "alice=read", "--group", "family=rw",
	}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created share scratch (id 9) at /volume1/scratch") {
		t.Errorf("stdout = %q, want the create confirmation", stdout)
	}
	if got := s.ShareCountFor("create"); got != 1 {
		t.Errorf("create calls = %d, want 1", got)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastShareBody("create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw["volume"] != "/volume1" || raw["name"] != "scratch" || raw["quota"] != float64(5) {
		t.Errorf("create body = %v, want the flag values", raw)
	}
	if raw["data_check"] != true || raw["network_places_hide"] != true {
		t.Errorf("create body = %v, want the visibility flags", raw)
	}
	perms, ok := raw["permissions"].([]any)
	if !ok || len(perms) != 2 {
		t.Fatalf("create permissions = %v, want two rules", raw["permissions"])
	}
	first := perms[0].(map[string]any)
	if first["type"] != "user" || first["name"] != "alice" || first["permission_mask"] != float64(4) {
		t.Errorf("create permission = %v, want user alice read", first)
	}
	if first["is_admin"] != false {
		t.Errorf("alice is_admin = %v, want false", first["is_admin"])
	}
	if got := s.UserCountFor("list"); got != 1 {
		t.Errorf("user list calls = %d, want 1 (resolve is_admin)", got)
	}
}

func TestShareCreateResolvesAdmin(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"share", "create", "--name", "scratch", "--volume", "/volume1",
		"--user", "agent=read",
	}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share create exit code = %d, stderr = %q", code, stderr)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastShareBody("create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	perms, ok := raw["permissions"].([]any)
	if !ok || len(perms) != 1 {
		t.Fatalf("create permissions = %v, want one rule", raw["permissions"])
	}
	admin := perms[0].(map[string]any)
	if admin["name"] != "agent" || admin["is_admin"] != true {
		t.Errorf("admin permission = %v, want agent is_admin true", admin)
	}
}

func TestShareCreateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "share", "create", "--name", "scratch", "--volume", "/volume1",
		"--user", "alice=read",
	}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share create --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v2/filemgr/createShareFolder") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if !strings.Contains(stdout, `"name": "scratch"`) {
		t.Errorf("stdout missing the previewed name:\n%s", stdout)
	}
	if got := s.ShareCountFor("create"); got != 0 {
		t.Errorf("create calls = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestShareCreateValidation(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	cases := [][]string{
		{"share", "create", "--name", "scratch"},
		{"share", "create", "--volume", "/volume1"},
		{"share", "create", "--name", "homes", "--volume", "/volume1"},
		{"share", "create", "--name", "scratch", "--volume", "/volume1", "--user", "alice=sometimes"},
	}
	for _, args := range cases {
		_, stderr, code := runCLI(t, dir, append(args, shareArgs(s)...)...)
		if code == 0 {
			t.Errorf("%v: exit code = 0, want failure", args)
		}
		if stderr == "" {
			t.Errorf("%v: empty stderr, want a validation error", args)
		}
	}
	if got := s.ShareCountFor("create"); got != 0 {
		t.Errorf("create calls = %d, want 0", got)
	}
}

func TestShareUpdateReadModifyWrite(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"share", "update", "7", "--quota", "5", "--unit", "2", "--hide-network",
	}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share update exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "updated share 7") {
		t.Errorf("stdout = %q, want the update confirmation", stdout)
	}
	if got := s.ShareCountFor("get"); got != 1 {
		t.Errorf("get calls = %d, want 1 (read-modify-write)", got)
	}
	if got := s.ShareCountFor("update"); got != 1 {
		t.Errorf("update calls = %d, want 1", got)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastShareBody("update")), &raw); err != nil {
		t.Fatalf("update body is not JSON: %v", err)
	}
	if raw["id"] != float64(7) || raw["no_permission_hide"] != true {
		t.Errorf("update body = %v, want id and the preserved hide flag", raw)
	}
	nested, ok := raw["set_share_folder_info"].(map[string]any)
	if !ok {
		t.Fatalf("update body missing nested settings: %v", raw)
	}
	if nested["name"] != "media" || nested["volume"] != "/volume1" {
		t.Errorf("nested settings = %v, want the unexposed fields preserved", nested)
	}
	if nested["quota"] != float64(5) || nested["unit"] != float64(2) || nested["network_places_hide"] != true {
		t.Errorf("nested settings = %v, want the overlaid fields", nested)
	}
}

func TestShareUpdateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "share", "update", "7", "--quota", "5",
	}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share update --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/filemgr/updateShareFolderInfo") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if !strings.Contains(stdout, `"quota": 5`) {
		t.Errorf("stdout missing the overlaid quota:\n%s", stdout)
	}
	if got := s.ShareCountFor("update"); got != 0 {
		t.Errorf("update calls = %d, want 0 (dry-run sends nothing)", got)
	}
	if got := s.ShareCountFor("get"); got != 1 {
		t.Errorf("get calls = %d, want 1 (dry-run still reads)", got)
	}
}

func TestShareDeleteByID(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"share", "delete", "7"}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted share /volume1/media") {
		t.Errorf("stdout = %q, want the delete confirmation", stdout)
	}
	if got := s.ShareCountFor("delete"); got != 1 {
		t.Errorf("delete calls = %d, want 1", got)
	}
	if got := s.LastShareQuery("delete").Get("path"); got != "/volume1/media" {
		t.Errorf("delete path = %q, want the resolved share path", got)
	}
	if got := s.ShareCount(); got != 1 {
		t.Errorf("shares = %d, want 1", got)
	}
}

func TestShareDeleteByPath(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"share", "delete", "/volume1/family"}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share delete by path exit code = %d, stderr = %q", code, stderr)
	}
	if got := s.LastShareQuery("delete").Get("path"); got != "/volume1/family" {
		t.Errorf("delete path = %q, want /volume1/family", got)
	}
}

func TestShareDeleteWrongPassword(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// Simulate a stale password in auth.json while the cached session is
	// still valid (e.g. the password changed on the NAS): the delete seals
	// the stored password and the NAS answers 1115.
	if err := saveAuthFile(dir, &authFile{
		Host: s.URL(), Username: testUser, Password: "wrong", Insecure: true,
	}); err != nil {
		t.Fatalf("saveAuthFile: %v", err)
	}

	_, stderr, code := runCLI(t, dir, append([]string{"share", "delete", "7"}, shareArgs(s)...)...)
	if code == 0 {
		t.Fatal("share delete wrong password exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "1115") {
		t.Errorf("stderr = %q, want the incorrect-password code", stderr)
	}
	if got := s.ShareCount(); got != 2 {
		t.Errorf("shares = %d, want 2 (nothing deleted)", got)
	}
}

func TestShareDeleteDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "share", "delete", "7",
	}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share delete --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "DELETE /v2/filemgr/delSharedFolder?path=%2Fvolume1%2Fmedia") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if got := s.ShareCountFor("delete"); got != 0 {
		t.Errorf("delete calls = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestSharePermissions(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"share", "permissions", "7"}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share permissions exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"group admin", "rw", "group family", "read", "alice"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestSharePermissionsJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "share", "permissions", "/volume1/media"}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share permissions -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Path string `json:"path"`
		ACL  struct {
			Groups []struct {
				Name  string `json:"name"`
				Users []struct {
					Username string `json:"username"`
				} `json:"users"`
			} `json:"acls"`
		} `json:"acl"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Path != "/volume1/media" || len(got.ACL.Groups) != 2 {
		t.Errorf("permissions = %+v, want /volume1/media with two groups", got)
	}
}

func TestShareSetPermissions(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"share", "set-permissions", "7", "--group", "family=rw", "--user", "alice=none",
	}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share set-permissions exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "set 2 permission rule(s) on /volume1/media") {
		t.Errorf("stdout = %q, want the set confirmation", stdout)
	}
	if got := s.ShareCountFor("acl"); got != 1 {
		t.Errorf("acl calls = %d, want 1 (resolve administrators)", got)
	}
	if got := s.ShareCountFor("acl/set"); got != 1 {
		t.Errorf("acl set calls = %d, want 1", got)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastShareBody("acl/set")), &raw); err != nil {
		t.Fatalf("acl set body is not JSON: %v", err)
	}
	if raw["path"] != "/volume1/media" {
		t.Errorf("acl set path = %v, want /volume1/media", raw["path"])
	}
	perms, ok := raw["permissions"].([]any)
	if !ok || len(perms) != 2 {
		t.Fatalf("acl set permissions = %v, want two rules", raw["permissions"])
	}
	byName := map[string]map[string]any{}
	for _, rawPerm := range perms {
		p := rawPerm.(map[string]any)
		byName[p["type"].(string)+":"+p["name"].(string)] = p
	}
	group := byName["group:family"]
	if group == nil || group["permission_mask"] != float64(7) {
		t.Errorf("group permission = %v, want family rw", group)
	}
	user := byName["user:alice"]
	if user == nil || user["permission_mask"] != float64(0) {
		t.Errorf("user permission = %v, want alice none", user)
	}
	if user != nil && user["is_admin"] != false {
		t.Errorf("alice is_admin = %v, want false", user["is_admin"])
	}

	// Read the ACL back through the CLI: the new masks are visible.
	aclOut, stderr, code := runCLI(t, dir, append([]string{"share", "permissions", "7"}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share permissions after set exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(aclOut, "user alice (1001): none") {
		t.Errorf("permissions after set missing alice none:\n%s", aclOut)
	}
}

func TestShareSetPermissionsDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "share", "set-permissions", "7", "--user", "alice=read",
	}, shareArgs(s)...)...)
	if code != 0 {
		t.Fatalf("share set-permissions --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/filemgr/modifyPathAlc") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if got := s.ShareCountFor("acl/set"); got != 0 {
		t.Errorf("acl set calls = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestShareSetPermissionsValidation(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"share", "set-permissions", "7"}, shareArgs(s)...)...)
	if code == 0 {
		t.Fatal("share set-permissions without rules exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "at least one") {
		t.Errorf("stderr = %q, want the missing-rule error", stderr)
	}
	_, stderr, code = runCLI(t, dir, append([]string{
		"share", "set-permissions", "7", "--user", "alice=sometimes",
	}, shareArgs(s)...)...)
	if code == 0 {
		t.Fatal("share set-permissions bad access exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "unknown access") {
		t.Errorf("stderr = %q, want the access error", stderr)
	}
}
