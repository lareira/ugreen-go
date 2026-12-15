package main

// CLI filesystem-snapshot-command tests (issue #22), run against the mock
// UGOS server — the single test seam of the SDK (docs/testing.md). They
// drive the CLI through run() and assert external behavior: exit codes,
// stdout, --dry-run previews, -o json output, the read-modify-write edit,
// and the body-carrying delete.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// snapshotArgs are the flags that point the CLI at the mock, after a cached
// session exists (see loginCLI).
func snapshotArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestSnapshotFolders(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"snapshot", "folders"}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot folders exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"alice", "media", "family", "home", "share"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestSnapshotFoldersJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "snapshot", "folders"}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot folders -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Folders []struct {
			ID             int    `json:"id"`
			FolderName     string `json:"folder_name"`
			Type           string `json:"type"`
			SnapshotNumber int    `json:"snapshot_number"`
		} `json:"folders"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got.Folders) != 3 {
		t.Fatalf("len(folders) = %d, want 3", len(got.Folders))
	}
	if got.Folders[0].FolderName != "alice" || got.Folders[0].Type != "home" {
		t.Errorf("first folder = %+v, want alice home", got.Folders[0])
	}
}

func TestSnapshotFoldersDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "snapshot", "folders"}, snapshotArgs(s)...)...)
	if code == 0 {
		t.Fatal("snapshot folders --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}

func TestSnapshotList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"snapshot", "list", "media"}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot list exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"media", "before-upgrade", "keep", "locked", "accessible"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
	// The folder name is resolved to its id and type.
	q := s.LastSnapshotQuery("list")
	if q.Get("folder_id") != "7" || q.Get("folder_type") != "share" {
		t.Errorf("list query = %v, want folder 7 share", q)
	}
}

func TestSnapshotListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "snapshot", "list", "media"}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot list -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Folder    string `json:"folder"`
		FolderID  int    `json:"folder_id"`
		Snapshots []struct {
			ID       int    `json:"id"`
			Desc     string `json:"desc"`
			IsLocked bool   `json:"is_locked"`
		} `json:"snapshots"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Folder != "media" || got.FolderID != 7 || len(got.Snapshots) != 2 {
		t.Fatalf("snapshots = %+v, want media with two", got)
	}
	if got.Snapshots[0].ID != 101 || got.Snapshots[0].Desc != "before-upgrade" || got.Snapshots[0].IsLocked {
		t.Errorf("first snapshot = %+v, want id 101 unlocked", got.Snapshots[0])
	}
}

func TestSnapshotListDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "snapshot", "list", "media"}, snapshotArgs(s)...)...)
	if code == 0 {
		t.Fatal("snapshot list --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}

func TestSnapshotCreate(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"snapshot", "create", "media", "--desc", "before-upgrade", "--lock",
	}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created snapshot of media") {
		t.Errorf("stdout = %q, want the create confirmation", stdout)
	}
	if got := s.SnapshotCountFor("create"); got != 1 {
		t.Errorf("create calls = %d, want 1", got)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw["folder_id"] != float64(7) || raw["folder_type"] != "share" {
		t.Errorf("create body = %v, want folder 7 share", raw)
	}
	if raw["desc"] != "before-upgrade" || raw["is_locked"] != true {
		t.Errorf("create body = %v, want desc/lock", raw)
	}
}

func TestSnapshotCreateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "snapshot", "create", "media", "--desc", "x",
	}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot create --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/snapshot/snapshot") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if !strings.Contains(stdout, `"desc": "x"`) {
		t.Errorf("stdout missing the previewed description:\n%s", stdout)
	}
	if got := s.SnapshotCountFor("create"); got != 0 {
		t.Errorf("create calls = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestSnapshotEditReadModifyWrite(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// Change only the lock: the description is preserved.
	_, stderr, code := runCLI(t, dir, append([]string{
		"snapshot", "edit", "media", "101", "--lock",
	}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot edit --lock exit code = %d, stderr = %q", code, stderr)
	}
	if got := s.SnapshotCountFor("list"); got != 1 {
		t.Errorf("list calls = %d, want 1 (read-modify-write)", got)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("edit")), &raw); err != nil {
		t.Fatalf("edit body is not JSON: %v", err)
	}
	if raw["snapshot_id"] != float64(101) || raw["is_locked"] != true {
		t.Errorf("edit body = %v, want the lock", raw)
	}
	if raw["desc"] != "before-upgrade" {
		t.Errorf("edit desc = %v, want the current description preserved", raw["desc"])
	}

	// Change only the description: the lock is preserved.
	_, stderr, code = runCLI(t, dir, append([]string{
		"snapshot", "edit", "media", "101", "--desc", "renamed",
	}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot edit --desc exit code = %d, stderr = %q", code, stderr)
	}
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("edit")), &raw); err != nil {
		t.Fatalf("edit body is not JSON: %v", err)
	}
	if raw["desc"] != "renamed" || raw["is_locked"] != true {
		t.Errorf("edit body = %v, want the new description and the preserved lock", raw)
	}
}

func TestSnapshotEditDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "snapshot", "edit", "media", "101", "--desc", "renamed",
	}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot edit --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "PUT /v1/snapshot/snapshot") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if !strings.Contains(stdout, `"desc": "renamed"`) {
		t.Errorf("stdout missing the previewed description:\n%s", stdout)
	}
	if got := s.SnapshotCountFor("edit"); got != 0 {
		t.Errorf("edit calls = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestSnapshotDelete(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"snapshot", "delete", "media", "101", "102",
	}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted 2 snapshot(s) from media") {
		t.Errorf("stdout = %q, want the delete confirmation", stdout)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("delete")), &raw); err != nil {
		t.Fatalf("delete body is not JSON: %v", err)
	}
	ids, ok := raw["snapshot_ids"].([]any)
	if !ok || len(ids) != 2 || ids[0] != float64(101) || ids[1] != float64(102) {
		t.Errorf("delete ids = %v, want [101 102]", raw["snapshot_ids"])
	}
	if got := s.SnapshotCount(); got != 1 {
		t.Errorf("snapshots = %d, want 1 (only the home snapshot remains)", got)
	}
}

func TestSnapshotDeleteDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "snapshot", "delete", "media", "101",
	}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot delete --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "DELETE /v1/snapshot/snapshot") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if got := s.SnapshotCountFor("delete"); got != 0 {
		t.Errorf("delete calls = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestSnapshotClone(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"snapshot", "clone", "media", "101", "restored",
	}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot clone exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "cloned snapshot 101 in media to restored") {
		t.Errorf("stdout = %q, want the clone confirmation", stdout)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("clone")), &raw); err != nil {
		t.Fatalf("clone body is not JSON: %v", err)
	}
	if raw["folder_id"] != float64(7) || raw["snapshot_id"] != float64(101) || raw["new_name"] != "restored" {
		t.Errorf("clone body = %v, want folder/snapshot/new_name", raw)
	}
}

func TestSnapshotCloneDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "snapshot", "clone", "media", "101", "restored",
	}, snapshotArgs(s)...)...)
	if code != 0 {
		t.Fatalf("snapshot clone --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/snapshot/snapshot/clone") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if got := s.SnapshotCountFor("clone"); got != 0 {
		t.Errorf("clone calls = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestSnapshotUnknownFolder(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"snapshot", "list", "missing"}, snapshotArgs(s)...)...)
	if code == 0 {
		t.Fatal("snapshot list missing exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "missing") {
		t.Errorf("stderr = %q, want the folder name", stderr)
	}
}

func TestSnapshotMutatingJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	run := func(args ...string) map[string]any {
		t.Helper()
		stdout, stderr, code := runCLI(t, dir, append(append([]string{"-o", "json"}, args...), snapshotArgs(s)...)...)
		if code != 0 {
			t.Fatalf("%v exit code = %d, stderr = %q", args, code, stderr)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatalf("%v stdout is not JSON: %v (%q)", args, err, stdout)
		}
		return got
	}

	created := run("snapshot", "create", "media", "--desc", "x")
	if created["created"] != true || created["folder"] != "media" {
		t.Errorf("create json = %v, want created media", created)
	}
	updated := run("snapshot", "edit", "media", "101", "--lock")
	if updated["updated"] != true || updated["id"] != float64(101) {
		t.Errorf("edit json = %v, want updated id 101", updated)
	}
	cloned := run("snapshot", "clone", "media", "101", "restored")
	if cloned["cloned"] != true || cloned["new_name"] != "restored" {
		t.Errorf("clone json = %v, want cloned restored", cloned)
	}
	deleted := run("snapshot", "delete", "media", "101", "102")
	ids, ok := deleted["deleted"].([]any)
	if deleted["folder"] != "media" || !ok || len(ids) != 2 {
		t.Errorf("delete json = %v, want media with two ids", deleted)
	}
}
