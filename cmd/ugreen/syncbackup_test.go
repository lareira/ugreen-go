package main

// CLI syncbackup-command tests (issue #26), run against the mock UGOS
// server — the single test seam of the SDK (docs/testing.md). They drive
// the CLI through run() and assert external behavior: exit codes, stdout,
// --dry-run previews, and -o json output.

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// syncBackupArgs are the flags that point the CLI at the mock, after a
// cached session exists (see loginCLI).
func syncBackupArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestSyncBackupStatus(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "status"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("syncbackup status exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"administrator mode: disabled", "warnings: 0", "log level: 1"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestSyncBackupStatusJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "syncbackup", "status"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("syncbackup status -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		General struct {
			IsAdmin     bool   `json:"is_admin"`
			DBMigration string `json:"db_migration_path"`
		} `json:"general"`
		Warnings struct {
			LogLevel int `json:"log_level"`
		} `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.General.DBMigration == "" || got.Warnings.LogLevel != 1 {
		t.Errorf("status = %+v", got)
	}
}

func TestSyncBackupConnectionsList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "connections", "list"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("connections list exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "tf-rsync") || !strings.Contains(stdout, "rsync") {
		t.Errorf("stdout = %q, want the rsync connection", stdout)
	}
}

func TestSyncBackupTasksList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "tasks", "list"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks list exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "tf-syncbackup-demo") || !strings.Contains(stdout, "sync") {
		t.Errorf("stdout = %q, want the demo task", stdout)
	}
}

func TestSyncBackupTasksListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "syncbackup", "tasks", "list"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks list -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		AllCount int `json:"all_count"`
		Tasks    []struct {
			ID   int    `json:"id"`
			Name string `json:"task_name"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.AllCount != 1 || len(got.Tasks) != 1 || got.Tasks[0].Name != "tf-syncbackup-demo" {
		t.Errorf("tasks = %+v", got)
	}
}

func TestSyncBackupTasksGet(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "tasks", "get", "1"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks get exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "task 1: tf-syncbackup-demo") || !strings.Contains(stdout, "progress: 100%") {
		t.Errorf("stdout = %q, want the task detail", stdout)
	}
}

func TestSyncBackupTasksStart(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "tasks", "start", "1"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks start exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "started task 1") {
		t.Errorf("stdout = %q, want the start confirmation", stdout)
	}
	if got := s.SyncBackupCount("web/syncbackup/task/action/start"); got != 1 {
		t.Errorf("start count = %d, want 1", got)
	}
}

func TestSyncBackupTasksStartDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "tasks", "start", "1", "--dry-run"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks start --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v2/web/syncbackup/task/action/start") || !strings.Contains(stdout, `"id": 1`) {
		t.Errorf("stdout = %q, want the preview", stdout)
	}
	if got := s.SyncBackupCount("web/syncbackup/task/action/start"); got != 0 {
		t.Errorf("start count = %d, want 0 on dry-run", got)
	}
}

func TestSyncBackupTasksStop(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// The mock's default task is stopped; stopping is still a valid call.
	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "tasks", "stop", "1"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks stop exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "stopped task 1") {
		t.Errorf("stdout = %q, want the stop confirmation", stdout)
	}
}

func TestSyncBackupTasksDelete(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "tasks", "delete", "1"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted task 1") {
		t.Errorf("stdout = %q, want the delete confirmation", stdout)
	}
	if _, ok := s.SyncBackupTask(1); ok {
		t.Error("task 1 still exists after delete")
	}
}

func TestSyncBackupTasksDeleteDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "tasks", "delete", "1", "--dry-run"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks delete --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "DELETE /v2/web/syncbackup/task/delete?id=1") {
		t.Errorf("stdout = %q, want the delete preview", stdout)
	}
}

func TestSyncBackupTasksCheckName(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "tasks", "check-name", "tf-syncbackup-demo"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("check-name exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "name is taken") {
		t.Errorf("stdout = %q, want taken", stdout)
	}

	stdout, _, code = runCLI(t, dir, append([]string{"syncbackup", "tasks", "check-name", "tf-free"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("check-name free exit code = %d", code)
	}
	if !strings.Contains(stdout, "name is free") {
		t.Errorf("stdout = %q, want free", stdout)
	}
}

func TestSyncBackupTasksCheckPaths(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "tasks", "check-paths", "/volume1/ugtest16/src"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("check-paths exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "all paths are readable") {
		t.Errorf("stdout = %q, want all paths readable", stdout)
	}
}

func TestSyncBackupLogs(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "logs", "summary"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs summary exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "transferring: 0") {
		t.Errorf("summary stdout = %q", stdout)
	}

	stdout, _, code = runCLI(t, dir, append([]string{"syncbackup", "logs", "tasks"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs tasks exit code = %d", code)
	}
	if !strings.Contains(stdout, "tf-syncbackup-demo") {
		t.Errorf("tasks stdout = %q", stdout)
	}

	stdout, _, code = runCLI(t, dir, append([]string{"syncbackup", "logs", "transfers"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs transfers exit code = %d", code)
	}
	if !strings.Contains(stdout, "no transfer logs") {
		t.Errorf("transfers stdout = %q", stdout)
	}

	stdout, _, code = runCLI(t, dir, append([]string{"syncbackup", "logs", "operations"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs operations exit code = %d", code)
	}
	if !strings.Contains(stdout, "no operation logs") {
		t.Errorf("operations stdout = %q", stdout)
	}
}

func TestSyncBackupPools(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "pools"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("pools exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"pool1", "volume1"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestSyncBackupDevice(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "device"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("device exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "serial: 0123456789ABCDEF") {
		t.Errorf("stdout = %q, want the serial", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"syncbackup", "api-key"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("api-key exit code = %d, stderr = %q", code, stderr)
	}
	if strings.TrimSpace(stdout) != "test-syncthing-api-key" {
		t.Errorf("api-key stdout = %q", stdout)
	}
}

func TestSyncBackupReadOnlyRejectsDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "status", "--dry-run"}, syncBackupArgs(s)...)...)
	if code == 0 {
		t.Fatal("status --dry-run succeeded, want an error")
	}
	if !strings.Contains(stderr, "applies to mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}

func TestSyncBackupTasksGetInvalidID(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	for _, id := range []string{"abc", "1abc", "0"} {
		_, stderr, code := runCLI(t, dir, append([]string{"syncbackup", "tasks", "get", id}, syncBackupArgs(s)...)...)
		if code == 0 {
			t.Fatalf("tasks get %q succeeded, want an error", id)
		}
		if !strings.Contains(stderr, "invalid task id") {
			t.Errorf("tasks get %q stderr = %q, want the invalid id error", id, stderr)
		}
	}
}

func TestSyncBackupTasksCreate(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "create",
		"--name", "tf-new-task",
		"--local-path", "/volume1/ugtest16/src",
		"--remote-path", "/volume1/ugtest16/dst",
		"--connect-id", "1",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created task 2") {
		t.Errorf("stdout = %q, want the create confirmation", stdout)
	}
	if _, ok := s.SyncBackupTask(2); !ok {
		t.Error("task 2 missing after create")
	}
}

func TestSyncBackupTasksCreateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "create",
		"--name", "tf-new-task",
		"--local-path", "/volume1/ugtest16/src",
		"--remote-path", "/volume1/ugtest16/dst",
		"--connect-id", "1", "--dry-run",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks create --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v2/web/syncbackup/task/create") || !strings.Contains(stdout, `"task_name": "tf-new-task"`) {
		t.Errorf("stdout = %q, want the create preview", stdout)
	}
	if _, ok := s.SyncBackupTask(2); ok {
		t.Error("dry-run created a task")
	}
}

func TestSyncBackupTasksUpdate(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// Only --name is passed: the command reads the current task and
	// overlays the flag, preserving the unexposed fields (read-modify-write
	// under the full-replacement API).
	stdout, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "update", "1", "--name", "tf-renamed",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks update exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "updated task 1") {
		t.Errorf("stdout = %q, want the update confirmation", stdout)
	}
	task, _ := s.SyncBackupTask(1)
	if task["task_name"] != "tf-renamed" {
		t.Errorf("task name = %v, want tf-renamed", task["task_name"])
	}
	if paths, _ := task["local_paths"].([]any); len(paths) != 1 || paths[0] != "/volume1/ugtest16/src" {
		t.Errorf("local_paths = %v, want the current paths preserved", task["local_paths"])
	}
	if task["connect_id"] != float64(1) && task["connect_id"] != 1 {
		t.Errorf("connect_id = %v, want the current connection preserved", task["connect_id"])
	}
	if task["task_type"] != "sync" {
		t.Errorf("task_type = %v, want sync preserved", task["task_type"])
	}
}

// taskStrings reads a JSON-decoded string list from a mock task.
func taskStrings(t *testing.T, task map[string]any, key string) []string {
	t.Helper()
	raw, ok := task[key].([]any)
	if !ok {
		t.Fatalf("%s = %v, want a list", key, task[key])
	}
	out := make([]string, len(raw))
	for i, v := range raw {
		s, ok := v.(string)
		if !ok {
			t.Fatalf("%s[%d] = %v, want a string", key, i, v)
		}
		out[i] = s
	}
	return out
}

// taskInts reads a JSON-decoded number list from a mock task.
func taskInts(t *testing.T, task map[string]any, key string) []int {
	t.Helper()
	raw, ok := task[key].([]any)
	if !ok {
		t.Fatalf("%s = %v, want a list", key, task[key])
	}
	out := make([]int, len(raw))
	for i, v := range raw {
		f, ok := v.(float64)
		if !ok {
			t.Fatalf("%s[%d] = %v, want a number", key, i, v)
		}
		out[i] = int(f)
	}
	return out
}

func TestSyncBackupTasksUpdateListEdits(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// --add-* / --rm-* edit the current path lists in place; unrelated
	// fields stay untouched.
	stdout, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "update", "1",
		"--add-local-path", "/volume1/ugtest16/src2",
		"--rm-local-path", "/volume1/ugtest16/src",
		"--add-remote-path", "/volume1/ugtest16/dst2",
		"--rm-remote-path", "/volume1/ugtest16/dst",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks update exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "updated task 1") {
		t.Errorf("stdout = %q, want the update confirmation", stdout)
	}
	task, _ := s.SyncBackupTask(1)
	if got, want := taskStrings(t, task, "local_paths"), []string{"/volume1/ugtest16/src2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("local_paths = %v, want %v", got, want)
	}
	if got, want := taskStrings(t, task, "remote_paths"), []string{"/volume1/ugtest16/dst2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("remote_paths = %v, want %v", got, want)
	}
	if task["task_name"] != "tf-syncbackup-demo" {
		t.Errorf("task name = %v, want it preserved", task["task_name"])
	}
	if task["connect_id"] != float64(1) {
		t.Errorf("connect_id = %v, want the current connection preserved", task["connect_id"])
	}
}

func TestSyncBackupTasksUpdateSetPaths(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// --set-local-path replaces the whole local list; the remote list is
	// preserved (read-modify-write per field).
	_, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "update", "1",
		"--set-local-path", "/volume1/new/src",
		"--set-local-path", "/volume1/new/src2",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks update exit code = %d, stderr = %q", code, stderr)
	}
	task, _ := s.SyncBackupTask(1)
	if got, want := taskStrings(t, task, "local_paths"), []string{"/volume1/new/src", "/volume1/new/src2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("local_paths = %v, want %v", got, want)
	}
	if got, want := taskStrings(t, task, "remote_paths"), []string{"/volume1/ugtest16/dst"}; !reflect.DeepEqual(got, want) {
		t.Errorf("remote_paths = %v, want the current value %v", got, want)
	}
}

func TestSyncBackupTasksUpdateLegacyLocalPath(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// --local-path remains the whole-list setter for the existing UX.
	_, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "update", "1", "--local-path", "/volume1/new/src",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks update exit code = %d, stderr = %q", code, stderr)
	}
	task, _ := s.SyncBackupTask(1)
	if got, want := taskStrings(t, task, "local_paths"), []string{"/volume1/new/src"}; !reflect.DeepEqual(got, want) {
		t.Errorf("local_paths = %v, want %v", got, want)
	}
}

func TestSyncBackupTasksUpdateConflictingSetters(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "update", "1",
		"--local-path", "/volume1/new/src",
		"--set-local-path", "/volume1/new/other",
	}, syncBackupArgs(s)...)...)
	if code == 0 {
		t.Fatal("tasks update accepted --local-path and --set-local-path together")
	}
	if !strings.Contains(stderr, "use only one of") {
		t.Errorf("stderr = %q, want the conflicting-setter error", stderr)
	}
}

func TestSyncBackupTasksUpdateWeeks(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "update", "1",
		"--set-week", "1", "--set-week", "3", "--add-week", "5", "--rm-week", "1",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks update exit code = %d, stderr = %q", code, stderr)
	}
	task, _ := s.SyncBackupTask(1)
	if got, want := taskInts(t, task, "week_list"), []int{3, 5}; !reflect.DeepEqual(got, want) {
		t.Errorf("week_list = %v, want %v", got, want)
	}
}

func TestSyncBackupTasksUpdateClearWeeks(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	if _, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "update", "1", "--set-week", "1", "--set-week", "2",
	}, syncBackupArgs(s)...)...); code != 0 {
		t.Fatalf("tasks update seed exit code = %d, stderr = %q", code, stderr)
	}
	// An empty --set-week clears the optional list. The update is a full
	// replacement, so the empty list is omitted from the request (the
	// documented way a full replacement clears an optional field).
	stdout, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "update", "1", "--set-week", "", "--dry-run",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks update --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stdout, `"week_list"`) {
		t.Errorf("clear preview still sends week_list:\n%s", stdout)
	}
	if got := s.SyncBackupCount("web/syncbackup/task/update"); got != 1 {
		t.Errorf("update count = %d, want 1 (the seed only, dry-run sends nothing)", got)
	}

	_, stderr, code = runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "update", "1", "--set-week", "",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks update exit code = %d, stderr = %q", code, stderr)
	}
	task, _ := s.SyncBackupTask(1)
	if v, ok := task["week_list"]; ok {
		t.Errorf("week_list = %v, want the key dropped by the full-replacement clear", v)
	}
	if task["task_name"] != "tf-syncbackup-demo" {
		t.Errorf("task name = %v, want it preserved", task["task_name"])
	}
}

func TestSyncBackupTasksUpdateInvalidWeek(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "update", "1", "--add-week", "monday",
	}, syncBackupArgs(s)...)...)
	if code == 0 {
		t.Fatal("tasks update --add-week monday succeeded, want an error")
	}
	if !strings.Contains(stderr, "invalid integer") {
		t.Errorf("stderr = %q, want the invalid integer error", stderr)
	}
	if task, _ := s.SyncBackupTask(1); task["task_name"] != "tf-syncbackup-demo" {
		t.Errorf("task was updated despite the invalid week: %v", task)
	}
}

func TestSyncBackupTasksUpdateListEditsDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "tasks", "update", "1",
		"--add-local-path", "/volume1/ugtest16/src2",
		"--set-week", "2",
		"--dry-run",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("tasks update --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{
		"POST /v2/web/syncbackup/task/update",
		`"/volume1/ugtest16/src2"`,
		"\"week_list\": [\n    2\n  ]",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
	if got := s.SyncBackupCount("web/syncbackup/task/update"); got != 0 {
		t.Errorf("update count = %d, want 0 on dry-run", got)
	}
}

func TestSyncBackupConnectionsCreate(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "connections", "create",
		"--protocol", "rsync", "--name", "tf-rsync-2", "--ip", "192.0.2.11",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("connections create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created rsync connection tf-rsync-2") {
		t.Errorf("stdout = %q, want the create confirmation", stdout)
	}
	stdout, _, code = runCLI(t, dir, append([]string{"syncbackup", "connections", "list"}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("connections list exit code = %d", code)
	}
	if !strings.Contains(stdout, "tf-rsync-2") {
		t.Errorf("connections list = %q, want the new connection", stdout)
	}
}

func TestSyncBackupConnectionsCreateDryRunInvalidProtocol(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "connections", "create",
		"--protocol", "rsync/../x", "--name", "tf-rsync", "--dry-run",
	}, syncBackupArgs(s)...)...)
	if code == 0 {
		t.Fatal("connections create --dry-run with an invalid protocol succeeded")
	}
	if !strings.Contains(stderr, "protocol") {
		t.Errorf("stderr = %q, want a protocol validation error", stderr)
	}
}

func TestSyncBackupConnectionsCreateDryRunRedactsPassword(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"syncbackup", "connections", "create",
		"--protocol", "rsync", "--name", "tf-rsync", "--password", "hunter2", "--dry-run",
	}, syncBackupArgs(s)...)...)
	if code != 0 {
		t.Fatalf("connections create --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if strings.Contains(stdout, "hunter2") {
		t.Errorf("stdout leaks the remote password:\n%s", stdout)
	}
	if !strings.Contains(stdout, "<redacted>") {
		t.Errorf("stdout = %q, want the redacted password placeholder", stdout)
	}
}
