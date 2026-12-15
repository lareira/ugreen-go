package main

// CLI groups-command tests (issue #14), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They drive the CLI
// through run() and assert external behavior: exit codes, stdout, --dry-run
// previews, -o json output, and the read-modify-write update.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// groupArgs are the flags that point the CLI at the mock, after a cached
// session exists (see loginCLI).
func groupArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestGroupList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"group", "list"}, groupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("group list exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"family", "ops", "alice", "agent"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestGroupListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "group", "list"}, groupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("group list -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Groups []struct {
			GID   int    `json:"gid"`
			Name  string `json:"groupname"`
			Users []struct {
				Name string `json:"name"`
				UID  int    `json:"uid"`
			} `json:"users"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got.Groups) != 2 {
		t.Fatalf("len(groups) = %d, want 2", len(got.Groups))
	}
	if got.Groups[0].GID != 1000 || got.Groups[0].Name != "family" {
		t.Errorf("first group = %+v, want gid 1000 family", got.Groups[0])
	}
	if len(got.Groups[0].Users) != 1 || got.Groups[0].Users[0].Name != "alice" || got.Groups[0].Users[0].UID != 1001 {
		t.Errorf("family users = %+v, want alice uid 1001", got.Groups[0].Users)
	}
}

func TestGroupListDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "group", "list"}, groupArgs(s)...)...)
	if code == 0 {
		t.Fatal("group list --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}

func TestGroupGet(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"group", "get", "1000"}, groupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("group get exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"family", "gid 1000", "alice", "household accounts"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestGroupGetJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "group", "get", "1000"}, groupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("group get -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		GID     int    `json:"gid"`
		Name    string `json:"groupname"`
		Members []struct {
			Name string `json:"name"`
		} `json:"users"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.GID != 1000 || got.Name != "family" || len(got.Members) != 1 || got.Members[0].Name != "alice" {
		t.Errorf("group = %+v, want gid 1000 family with alice", got)
	}
}

func TestGroupCreate(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"group", "create", "--name", "devs", "--description", "engineers",
		"--member", "agent", "--member", "alice",
	}, groupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("group create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created group devs (gid 1002)") {
		t.Errorf("stdout = %q, want the create confirmation", stdout)
	}
	if got := s.GroupCountFor("create"); got != 1 {
		t.Errorf("create calls = %d, want 1", got)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastGroupBody("create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw["groupname"] != "devs" || raw["description"] != "engineers" {
		t.Errorf("create body = %v, want the flag values", raw)
	}
	users, ok := raw["users"].([]any)
	if !ok || len(users) != 2 {
		t.Fatalf("create users = %v, want two members", raw["users"])
	}
}

func TestGroupCreateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "group", "create", "--name", "devs", "--member", "agent",
	}, groupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("group create --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/group/create") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if !strings.Contains(stdout, `"groupname": "devs"`) {
		t.Errorf("stdout missing the previewed name:\n%s", stdout)
	}
	if got := s.GroupCountFor("create"); got != 0 {
		t.Errorf("create calls = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestGroupCreateValidation(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"group", "create"}, groupArgs(s)...)...)
	if code == 0 {
		t.Fatal("group create without name exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "groupname") {
		t.Errorf("stderr = %q, want a groupname validation error", stderr)
	}
	if got := s.GroupCountFor("create"); got != 0 {
		t.Errorf("create calls = %d, want 0", got)
	}
}

func TestGroupUpdateReadModifyWrite(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"group", "update", "1000", "--description", "changed", "--add-member", "agent",
	}, groupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("group update exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "updated group 1000") {
		t.Errorf("stdout = %q, want the update confirmation", stdout)
	}
	if got := s.GroupCountFor("get"); got != 1 {
		t.Errorf("info calls = %d, want 1 (read-modify-write)", got)
	}
	if got := s.GroupCountFor("edit"); got != 1 {
		t.Errorf("edit calls = %d, want 1", got)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastGroupBody("edit")), &raw); err != nil {
		t.Fatalf("edit body is not JSON: %v", err)
	}
	if raw["gid"] != float64(1000) || raw["groupname"] != "family" || raw["description"] != "changed" {
		t.Errorf("edit body = %v, want the overlaid fields", raw)
	}
	users, ok := raw["users"].([]any)
	if !ok || len(users) != 2 {
		t.Fatalf("edit users = %v, want two members", raw["users"])
	}
	if u := users[1].(map[string]any); u["name"] != "agent" {
		t.Errorf("edit users = %v, want agent appended", users)
	}
}

func TestGroupUpdateMemberSetAndRemove(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	run := func(flags ...string) []string {
		t.Helper()
		args := append([]string{"group", "update", "1000"}, flags...)
		_, stderr, code := runCLI(t, dir, append(args, groupArgs(s)...)...)
		if code != 0 {
			t.Fatalf("group update %v exit code = %d, stderr = %q", flags, code, stderr)
		}
		var raw map[string]any
		if err := json.Unmarshal([]byte(s.LastGroupBody("edit")), &raw); err != nil {
			t.Fatalf("edit body is not JSON: %v", err)
		}
		users, _ := raw["users"].([]any)
		names := make([]string, len(users))
		for i, u := range users {
			names[i] = u.(map[string]any)["name"].(string)
		}
		return names
	}

	if got := strings.Join(run("--set-member", "agent", "--add-member", "alice"), ","); got != "agent,alice" {
		t.Errorf("members after --set-member + --add-member = %q, want agent,alice", got)
	}
	if got := strings.Join(run("--rm-member", "alice"), ","); got != "agent" {
		t.Errorf("members after --rm-member = %q, want agent", got)
	}
}

func TestGroupUpdateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "group", "update", "1000", "--name", "team",
	}, groupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("group update --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/group/edit") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if !strings.Contains(stdout, `"groupname": "team"`) {
		t.Errorf("stdout missing the overlaid name:\n%s", stdout)
	}
	if got := s.GroupCountFor("edit"); got != 0 {
		t.Errorf("edit calls = %d, want 0 (dry-run sends nothing)", got)
	}
	if got := s.GroupCountFor("get"); got != 1 {
		t.Errorf("info calls = %d, want 1 (dry-run still reads)", got)
	}
}

func TestGroupDelete(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"group", "delete", "1000"}, groupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("group delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted group 1000") {
		t.Errorf("stdout = %q, want the delete confirmation", stdout)
	}
	if got := s.GroupCountFor("delete"); got != 1 {
		t.Errorf("delete calls = %d, want 1", got)
	}
	if got := s.GroupCount(); got != 1 {
		t.Errorf("groups = %d, want 1", got)
	}
}

func TestGroupDeleteDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "group", "delete", "1000",
	}, groupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("group delete --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "DELETE /v1/group/delete") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if !strings.Contains(stdout, "1000") {
		t.Errorf("stdout missing the gid:\n%s", stdout)
	}
	if got := s.GroupCountFor("delete"); got != 0 {
		t.Errorf("delete calls = %d, want 0 (dry-run sends nothing)", got)
	}
}
