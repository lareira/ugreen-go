package main

// CLI users-command tests (issue #13), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They drive the CLI
// through run() and assert external behavior: exit codes, stdout,
// --dry-run previews, -o json output, and the read-modify-write update.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// userArgs are the flags that point the CLI at the mock, after a cached
// session exists (see loginCLI).
func userArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestUserList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"user", "list"}, userArgs(s)...)...)
	if code != 0 {
		t.Fatalf("user list exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"agent", "alice", "admin", "a****e@example.com"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestUserListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "user", "list"}, userArgs(s)...)...)
	if code != 0 {
		t.Fatalf("user list -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Users []struct {
			UID      int    `json:"uid"`
			Username string `json:"username"`
			Role     string `json:"role"`
		} `json:"users"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got.Users) != 2 {
		t.Fatalf("len(users) = %d, want 2", len(got.Users))
	}
	if got.Users[0].UID != 1000 || got.Users[0].Username != "agent" || got.Users[0].Role != "admin" {
		t.Errorf("first user = %+v, want uid 1000 agent admin", got.Users[0])
	}
}

func TestUserListDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "user", "list"}, userArgs(s)...)...)
	if code == 0 {
		t.Fatal("user list --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}

func TestUserGet(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"user", "get", "1000"}, userArgs(s)...)...)
	if code != 0 {
		t.Fatalf("user get exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"agent", "uid 1000", "admin"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestUserGetJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "user", "get", "1001"}, userArgs(s)...)...)
	if code != 0 {
		t.Fatalf("user get -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		UID      int    `json:"uid"`
		Username string `json:"username"`
		Email    string `json:"email"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.UID != 1001 || got.Username != "alice" || got.Email != "a****e@example.com" {
		t.Errorf("user = %+v, want uid 1001 alice", got)
	}
}

func TestUserCreate(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"user", "create", "--username", "bob", "--initial-password", "Hunter2!",
		"--email", "bob@example.com", "--description", "created by CLI",
		"--group", "users", "--quota", "5",
	}, userArgs(s)...)...)
	if code != 0 {
		t.Fatalf("user create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created user bob (uid 1002)") {
		t.Errorf("stdout = %q, want the create confirmation", stdout)
	}
	if got := s.UserCountFor("create"); got != 1 {
		t.Errorf("create calls = %d, want 1", got)
	}
	body := s.LastUserBody("create")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v (%q)", err, body)
	}
	if raw["username"] != "bob" || raw["role"] != "users" || raw["description"] != "created by CLI" {
		t.Errorf("create body = %v, want the flag values", raw)
	}
	if raw["unit"] != float64(1) {
		t.Errorf("unit = %v, want 1 (GB default)", raw["unit"])
	}
	if raw["password"] == "Hunter2!" || raw["password"] == "" {
		t.Errorf("create password = %v, want a sealed value", raw["password"])
	}
}

func TestUserCreateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "user", "create", "--username", "bob", "--initial-password", "Hunter2!",
	}, userArgs(s)...)...)
	if code != 0 {
		t.Fatalf("user create --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/user/create") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if !strings.Contains(stdout, "<sealed-on-send>") {
		t.Errorf("stdout missing the redacted password:\n%s", stdout)
	}
	if strings.Contains(stdout, "Hunter2!") {
		t.Errorf("stdout leaks the password:\n%s", stdout)
	}
	if got := s.UserCountFor("create"); got != 0 {
		t.Errorf("create calls = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestUserUpdateReadModifyWrite(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"user", "update", "1000", "--description", "changed", "--add-group", "family",
	}, userArgs(s)...)...)
	if code != 0 {
		t.Fatalf("user update exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "updated user 1000") {
		t.Errorf("stdout = %q, want the update confirmation", stdout)
	}
	if got := s.UserCountFor("get"); got != 1 {
		t.Errorf("get calls = %d, want 1 (read-modify-write)", got)
	}
	if got := s.UserCountFor("edit"); got != 1 {
		t.Errorf("edit calls = %d, want 1", got)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastUserBody("edit")), &raw); err != nil {
		t.Fatalf("edit body is not JSON: %v", err)
	}
	if raw["uid"] != float64(1000) || raw["username"] != "agent" || raw["description"] != "changed" {
		t.Errorf("edit body = %v, want the overlaid fields", raw)
	}
	if raw["email"] != "" || raw["enable_home_dir"] != true || raw["dir_quota"] != float64(10) {
		t.Errorf("edit body = %v, want unexposed fields preserved", raw)
	}
	groups, ok := raw["groups"].([]any)
	if !ok || len(groups) != 3 {
		t.Fatalf("edit groups = %v, want three groups", raw["groups"])
	}
	if g := groups[2].(map[string]any); g["name"] != "family" {
		t.Errorf("edit groups = %v, want family appended", groups)
	}
}

func TestUserUpdateGroupSetAndRemove(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	run := func(flags ...string) map[string]any {
		t.Helper()
		args := append([]string{"user", "update", "1000"}, flags...)
		stdout, stderr, code := runCLI(t, dir, append(args, userArgs(s)...)...)
		if code != 0 {
			t.Fatalf("user update %v exit code = %d, stderr = %q", flags, code, stderr)
		}
		_ = stdout
		var raw map[string]any
		if err := json.Unmarshal([]byte(s.LastUserBody("edit")), &raw); err != nil {
			t.Fatalf("edit body is not JSON: %v", err)
		}
		return raw
	}
	names := func(raw map[string]any) []string {
		groups, _ := raw["groups"].([]any)
		out := make([]string, len(groups))
		for i, g := range groups {
			out[i] = g.(map[string]any)["name"].(string)
		}
		return out
	}

	raw := run("--set-group", "users", "--add-group", "family")
	if got := strings.Join(names(raw), ","); got != "users,family" {
		t.Errorf("groups after --set-group + --add-group = %q, want users,family", got)
	}
	raw = run("--rm-group", "family")
	if got := strings.Join(names(raw), ","); got != "admin,users" {
		t.Errorf("groups after --rm-group = %q, want admin,users", got)
	}
}

func TestUserUpdateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "user", "update", "1001", "--email", "new@example.com",
	}, userArgs(s)...)...)
	if code != 0 {
		t.Fatalf("user update --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/user/edit") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if !strings.Contains(stdout, "new@example.com") {
		t.Errorf("stdout missing the overlaid email:\n%s", stdout)
	}
	if got := s.UserCountFor("edit"); got != 0 {
		t.Errorf("edit calls = %d, want 0 (dry-run sends nothing)", got)
	}
	if got := s.UserCountFor("get"); got != 1 {
		t.Errorf("get calls = %d, want 1 (dry-run still reads)", got)
	}
}

func TestUserDelete(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"user", "delete", "1001"}, userArgs(s)...)...)
	if code != 0 {
		t.Fatalf("user delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted user 1001") {
		t.Errorf("stdout = %q, want the delete confirmation", stdout)
	}
	if got := s.UserCountFor("delete"); got != 1 {
		t.Errorf("delete calls = %d, want 1", got)
	}
	if got := s.UserCount(); got != 1 {
		t.Errorf("users = %d, want 1", got)
	}
}

func TestUserDeleteDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "user", "delete", "1001",
	}, userArgs(s)...)...)
	if code != 0 {
		t.Fatalf("user delete --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "DELETE /v1/user/delete") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if !strings.Contains(stdout, "1001") {
		t.Errorf("stdout missing the uid:\n%s", stdout)
	}
	if got := s.UserCountFor("delete"); got != 0 {
		t.Errorf("delete calls = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestUserCreateDryRunValidates(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "user", "create", "--initial-password", "Hunter2!",
	}, userArgs(s)...)...)
	if code == 0 {
		t.Fatal("user create --dry-run without username exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "username") {
		t.Errorf("stderr = %q, want a username validation error", stderr)
	}
	if got := s.UserCountFor("create"); got != 0 {
		t.Errorf("create calls = %d, want 0", got)
	}
}

func TestUserCreateValidation(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"user", "create", "--initial-password", "Hunter2!",
	}, userArgs(s)...)...)
	if code == 0 {
		t.Fatal("user create without username exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "username") {
		t.Errorf("stderr = %q, want a username validation error", stderr)
	}
	if got := s.UserCountFor("create"); got != 0 {
		t.Errorf("create calls = %d, want 0 (validation before the request)", got)
	}
}
