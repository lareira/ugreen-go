package main

// CLI files-command tests (issue #16), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They drive the CLI
// through run() and assert external behavior: exit codes, stdout,
// --dry-run previews, -o json output, and the async move/copy Wait.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// filesArgs are the flags that point the CLI at the mock, after a cached
// session exists (see loginCLI).
func filesArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

// completeLastTask waits for the mock to create a task that is still
// running (the CLI's move or copy) and completes it, so the CLI's Wait
// returns. The move/copy effect applies when the task completes, mirroring
// the real NAS.
func completeLastTask(s *mockugos.Server) {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if id := s.LastTaskID(); id != "" {
			if t := s.Task(id); t != nil && t.IsRunning() {
				t.Complete(map[string]any{"done": true})
				return
			}
		}
		time.Sleep(time.Millisecond)
	}
}

func TestFilesList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"files", "list", "--path", "/volume1/ugtest16"}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files list exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "hello.txt") {
		t.Errorf("stdout missing hello.txt:\n%s", stdout)
	}
	if !strings.Contains(stdout, "file") {
		t.Errorf("stdout missing the file kind:\n%s", stdout)
	}
}

func TestFilesListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "files", "list", "--path", "/volume1/ugtest16"}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files list -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Path    string `json:"path"`
		Entries []struct {
			Name     string `json:"name"`
			FileType int    `json:"file_type"`
		} `json:"entries"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Path != "/volume1/ugtest16" {
		t.Errorf("path = %q, want /volume1/ugtest16", got.Path)
	}
	if len(got.Entries) != 1 || got.Entries[0].Name != "hello.txt" {
		t.Errorf("entries = %+v, want hello.txt", got.Entries)
	}
}

func TestFilesListDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "files", "list", "--path", "/volume1/ugtest16"}, filesArgs(s)...)...)
	if code == 0 {
		t.Fatal("files list --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}

func TestFilesCreate(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"files", "create", "--path", "/volume1/ugtest16/newdir",
	}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created folder /volume1/ugtest16/newdir") {
		t.Errorf("stdout = %q, want the create confirmation", stdout)
	}
	if got := s.FileCreateCount(); got != 1 {
		t.Errorf("create count = %d, want 1", got)
	}
}

func TestFilesCreateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "files", "create", "--path", "/volume1/ugtest16/newdir",
	}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files create --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v2/filemgr/createFolder") {
		t.Errorf("stdout = %q, want the request preview", stdout)
	}
	if !strings.Contains(stdout, `"path": "/volume1/ugtest16/newdir"`) {
		t.Errorf("stdout = %q, want the previewed body", stdout)
	}
	if got := s.FileCreateCount(); got != 0 {
		t.Errorf("create count = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestFilesMove(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// The CLI blocks on the task's Wait; complete the task once the mock
	// has created it (the move applies when the task completes).
	go completeLastTask(s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"files", "move", "--src", "/volume1/ugtest16/hello.txt", "--dst", "/volume1/ugtest16/sub1",
	}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files move exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "moved 1 path(s) to /volume1/ugtest16/sub1") {
		t.Errorf("stdout = %q, want the move confirmation", stdout)
	}
	if got := s.FileMoveCount(); got != 1 {
		t.Errorf("move count = %d, want 1", got)
	}
	// The CLI blocked on Wait: the task must have completed and applied
	// the move.
	exists, err := s.PathExists("/volume1/ugtest16/sub1/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("hello.txt not at the destination after the CLI move")
	}
}

func TestFilesMoveDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "files", "move", "--src", "/volume1/ugtest16/hello.txt", "--dst", "/volume1/ugtest16/sub1",
	}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files move --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v2/filemgr/cpOrMvPath") {
		t.Errorf("stdout = %q, want the request preview", stdout)
	}
	if !strings.Contains(stdout, `"type": true`) {
		t.Errorf("stdout = %q, want the move flag in the preview", stdout)
	}
	if got := s.FileMoveCount(); got != 0 {
		t.Errorf("move count = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestFilesCopy(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	go completeLastTask(s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"files", "copy", "--src", "/volume1/ugtest16/hello.txt", "--dst", "/volume1/ugtest16/sub1",
	}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files copy exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "copied 1 path(s) to /volume1/ugtest16/sub1") {
		t.Errorf("stdout = %q, want the copy confirmation", stdout)
	}
	// A copy keeps the source and adds the destination.
	exists, err := s.PathExists("/volume1/ugtest16/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("hello.txt gone after the CLI copy, want still present")
	}
	exists, err = s.PathExists("/volume1/ugtest16/sub1/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("hello.txt not at the copy destination")
	}
}

func TestFilesDelete(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"files", "delete", "--path", "/volume1/ugtest16/hello.txt",
	}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted 1 path(s) to the recycle bin") {
		t.Errorf("stdout = %q, want the delete confirmation", stdout)
	}
	if got := s.FileDeleteCount(); got != 1 {
		t.Errorf("delete count = %d, want 1", got)
	}
}

func TestFilesDeleteForever(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"files", "delete", "--path", "/volume1/ugtest16/hello.txt", "--forever",
	}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files delete --forever exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "permanently") {
		t.Errorf("stdout = %q, want the permanent-delete confirmation", stdout)
	}
}

func TestFilesRename(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"files", "rename", "--path", "/volume1/ugtest16/hello.txt", "--name", "renamed.txt",
	}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files rename exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "renamed to /volume1/ugtest16/renamed.txt") {
		t.Errorf("stdout = %q, want the rename confirmation", stdout)
	}
}

func TestFilesUpload(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)
	local := filepath.Join(t.TempDir(), "upload-test.txt")
	if err := os.WriteFile(local, []byte("ugreen-go upload test\n"), 0o644); err != nil {
		t.Fatalf("write local file: %v", err)
	}

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"files", "upload", "--dir", "/volume1/ugtest16", "--file", local,
	}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files upload exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "uploaded upload-test.txt") {
		t.Errorf("stdout = %q, want the upload confirmation", stdout)
	}
	if got := s.FileUploadCount(); got != 1 {
		t.Errorf("upload count = %d, want 1", got)
	}
}

func TestFilesUploadBadMode(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)
	local := filepath.Join(t.TempDir(), "x.txt")
	if err := os.WriteFile(local, []byte("x"), 0o644); err != nil {
		t.Fatalf("write local file: %v", err)
	}

	_, stderr, code := runCLI(t, dir, append([]string{
		"files", "upload", "--dir", "/volume1/ugtest16", "--file", local, "--mode", "bogus",
	}, filesArgs(s)...)...)
	if code == 0 {
		t.Fatal("files upload --mode bogus exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "unknown upload mode") {
		t.Errorf("stderr = %q, want the mode error", stderr)
	}
}

func TestFilesDownload(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)
	out := filepath.Join(t.TempDir(), "downloaded.txt")

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"files", "download", "--path", "/volume1/ugtest16/hello.txt", "--out", out,
	}, filesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("files download exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "downloaded /volume1/ugtest16/hello.txt") {
		t.Errorf("stdout = %q, want the download confirmation", stdout)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read downloaded file: %v", err)
	}
	if string(data) != "hello ugreen\n" {
		t.Errorf("downloaded = %q, want %q", data, "hello ugreen\n")
	}
}

func TestFilesDownloadDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "files", "download", "--path", "/volume1/ugtest16/hello.txt",
	}, filesArgs(s)...)...)
	if code == 0 {
		t.Fatal("files download --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}
