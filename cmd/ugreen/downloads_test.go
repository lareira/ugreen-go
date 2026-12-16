package main

// Download-center CLI-command tests (issue #23), run against the mock UGOS
// server — the single test seam of the SDK (docs/testing.md). They drive the
// CLI through run() and assert external behavior: exit codes, stdout,
// --dry-run previews, -o json output, the multipart add, and the Wait over
// the download listings.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// downloadsArgs are the flags that point the CLI at the mock, after a cached
// session exists (see loginCLI).
func downloadsArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

// completeNextDownload completes the newest running download once it is not
// the default one, so the CLI's Wait returns. before is the id of the task
// already running when the CLI starts.
func completeNextDownload(s *mockugos.Server, before int) {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if id := s.LastDownloadID(); id != 0 && id != before {
			s.CompleteDownload(id)
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func TestDownloadsList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"downloads", "list"}, downloadsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("downloads list exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"big.iso", "done.iso", "running", "done", "/volume1/download"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestDownloadsListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "downloads", "list"}, downloadsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("downloads list -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Tasks []struct {
			ID               int     `json:"id"`
			DownloadFileName string  `json:"download_file_name"`
			DownloadURL      string  `json:"download_url"`
			Plan             float64 `json:"plan"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got.Tasks) != 2 {
		t.Fatalf("len(tasks) = %d, want 2", len(got.Tasks))
	}
	if got.Tasks[0].ID != 1 || got.Tasks[0].DownloadFileName != "big.iso" {
		t.Errorf("first task = %+v, want the running big.iso", got.Tasks[0])
	}
	if got.Tasks[1].Plan != 100 {
		t.Errorf("finished task = %+v, want 100 percent", got.Tasks[1])
	}
}

func TestDownloadsListDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "downloads", "list"}, downloadsArgs(s)...)...)
	if code == 0 {
		t.Fatal("downloads list --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}

func TestDownloadsStatus(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"downloads", "status"}, downloadsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("downloads status exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"target: /volume1/download", "Shared Folder/download", "free:", "1 running", "1 finished", "rate:"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestDownloadsStatusJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "downloads", "status"}, downloadsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("downloads status -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Path struct {
			Path string `json:"path"`
		} `json:"path"`
		Speed struct {
			DownloadingNum int `json:"downloading_num"`
		} `json:"speed"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Path.Path != "/volume1/download" || got.Speed.DownloadingNum != 1 {
		t.Errorf("status = %+v, want path and one running", got)
	}
}

func TestDownloadsStatusDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "downloads", "status"}, downloadsArgs(s)...)...)
	if code == 0 {
		t.Fatal("downloads status --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}

func TestDownloadsAddRequiresURL(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"downloads", "add", "   "}, downloadsArgs(s)...)...)
	if code == 0 {
		t.Fatal("downloads add blank URL exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "url is required") {
		t.Errorf("stderr = %q, want the URL validation", stderr)
	}
	if got := s.DownloadRequestCount("path"); got != 0 {
		t.Errorf("target requests = %d, want 0 before validation", got)
	}
	if got := s.DownloadRequestCount("add"); got != 0 {
		t.Errorf("add requests = %d, want 0 before validation", got)
	}
}

func TestDownloadsAdd(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)
	go completeNextDownload(s, s.LastDownloadID())

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"downloads", "add", "https://example.org/new.iso", "--dir", "/volume1/download",
	}, downloadsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("downloads add exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "downloaded https://example.org/new.iso to /volume1/download") {
		t.Errorf("stdout = %q, want the download confirmation", stdout)
	}
	form := s.LastDownloadForm("add")
	if form.Get("download_url") != "https://example.org/new.iso" || form.Get("save_dir") != "/volume1/download" {
		t.Errorf("add form = %v, want the URL and save dir", form)
	}
	if form.Get("is_batch") != "false" {
		t.Errorf("add form = %v, want is_batch=false", form)
	}
}

func TestDownloadsAddDefaultDir(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)
	go completeNextDownload(s, s.LastDownloadID())

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"downloads", "add", "https://example.org/new.iso",
	}, downloadsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("downloads add exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "to /volume1/download") {
		t.Errorf("stdout = %q, want the configured target directory", stdout)
	}
	if got := s.LastDownloadForm("add").Get("save_dir"); got != "/volume1/download" {
		t.Errorf("save_dir = %q, want the configured path", got)
	}
}

func TestDownloadsAddDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "downloads", "add", "https://example.org/new.iso", "--dir", "/volume1/download",
	}, downloadsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("downloads add --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/downloadCenter/download/add") {
		t.Errorf("stdout = %q, want the request preview", stdout)
	}
	if !strings.Contains(stdout, `"download_url": "https://example.org/new.iso"`) {
		t.Errorf("stdout = %q, want the URL in the preview", stdout)
	}
	if got := s.DownloadRequestCount("add"); got != 0 {
		t.Errorf("add requests = %d, want 0 from --dry-run", got)
	}
}

func TestDownloadsRemove(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"downloads", "remove", "1", "--delete-file", "--running",
	}, downloadsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("downloads remove exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "removed download 1") {
		t.Errorf("stdout = %q, want the removal confirmation", stdout)
	}
	q := s.LastDownloadQuery("remove")
	if q.Get("ids") != "1" || q.Get("delete_file") != "true" || q.Get("is_download") != "true" {
		t.Errorf("remove query = %v, want ids/delete_file/is_download", q)
	}
}

func TestDownloadsRemoveDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "downloads", "remove", "1",
	}, downloadsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("downloads remove --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "DELETE /v1/downloadCenter/download/deleteTask?") {
		t.Errorf("stdout = %q, want the request preview", stdout)
	}
	if !strings.Contains(stdout, "ids=1") {
		t.Errorf("stdout = %q, want the id in the query", stdout)
	}
	if got := s.DownloadRequestCount("remove"); got != 0 {
		t.Errorf("remove requests = %d, want 0 from --dry-run", got)
	}
}

func TestDownloadsRemoveInvalidID(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"downloads", "remove", "abc"}, downloadsArgs(s)...)...)
	if code == 0 {
		t.Fatal("downloads remove abc exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "must be a positive integer") {
		t.Errorf("stderr = %q, want the id validation", stderr)
	}
}
