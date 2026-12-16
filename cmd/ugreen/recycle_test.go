package main

// Recycle Bin CLI-command tests (issue #25), run against the mock UGOS
// server — the single test seam of the SDK (docs/testing.md). They drive the
// CLI through run() and assert the settings switches, bins, files, restore,
// the --force guards on destructive actions, and the cleanup plans.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

func recycleArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestRecycleStatusAndConfig(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"recycle", "status"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("recycle status exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "desktop recycle: true") || !strings.Contains(stdout, "folder recycle: false") {
		t.Errorf("stdout = %q, want the switches", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"recycle", "config", "--folder", "1"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("recycle config exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "folder recycle: true") {
		t.Errorf("stdout = %q, want the folder switch on", stdout)
	}
	if n := s.RecycleRequestCount("filemgr_setRecycleConf"); n != 1 {
		t.Errorf("set requests = %d, want 1", n)
	}
}

func TestRecycleConfigRejectsNonBooleanSwitch(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"recycle", "config", "--folder", "5"}, recycleArgs(s)...)...)
	if code == 0 || !strings.Contains(stderr, "must be 0 or 1") {
		t.Fatalf("recycle config --folder 5 = code %d, stderr %q; want the value guard", code, stderr)
	}
}

func TestRecycleConfigDryRunPreviewsPerSwitch(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "-o", "json", "recycle", "config", "--desktop", "1", "--folder", "0"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("recycle config --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	var got []struct {
		Method string         `json:"method"`
		Path   string         `json:"path"`
		Body   map[string]any `json:"body"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got) != 2 || got[0].Body["desktop_recycle"] != true || got[1].Body["dir_recycle"] != false {
		t.Errorf("previews = %+v, want one request per switch", got)
	}
}

func TestRecycleListAndFiles(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"recycle", "list"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("recycle list exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"media", "/volume1/media", "files", "agent"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"recycle", "files", "/volume1/media/#recycle"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("recycle files exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "old.txt") || !strings.Contains(stdout, "2 entries") {
		t.Errorf("stdout = %q, want the bin entry", stdout)
	}
}

func TestRecycleFilesJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "recycle", "files", "/volume1/media/#recycle"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("recycle files -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Path  string `json:"path"`
		Files []struct {
			Name      string `json:"name"`
			DeletedAt int64  `json:"dtime"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got.Files) != 2 || got.Files[0].Name != "old.txt" || got.Files[0].DeletedAt != 1766182462 {
		t.Errorf("files = %+v", got.Files)
	}
}

func TestRecycleRestore(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"recycle", "restore", "/volume1/media/#recycle/old.txt"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("recycle restore exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "restored 1 path(s)") {
		t.Errorf("stdout = %q, want the restore confirmation", stdout)
	}
	if n := s.RecycleFileCount("/volume1/media/#recycle"); n != 1 {
		t.Errorf("bin count = %d, want 1", n)
	}
}

func TestRecycleDestructiveForceGuards(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"recycle", "empty", "/volume1/media/#recycle"}, recycleArgs(s)...)...)
	if code == 0 || !strings.Contains(stderr, "--force") {
		t.Fatalf("recycle empty without --force = code %d, stderr %q; want the guard", code, stderr)
	}
	_, stderr, code = runCLI(t, dir, append([]string{"recycle", "delete", "/volume1/media/#recycle/old.txt"}, recycleArgs(s)...)...)
	if code == 0 || !strings.Contains(stderr, "--force") {
		t.Fatalf("recycle delete without --force = code %d, stderr %q; want the guard", code, stderr)
	}
}

func TestRecycleEmptyAndDeleteDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "-o", "json", "recycle", "empty", "--force", "--place", "common"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("recycle empty --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Method string         `json:"method"`
		Path   string         `json:"path"`
		Body   map[string]any `json:"body"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Method != "POST" || got.Path != "/v1/filemgr/emptyRecycleBin" || got.Body["root_type"] != float64(3) {
		t.Errorf("preview = %+v, want the root empty", got)
	}
	if s.RecycleRequestCount("filemgr_emptyRecycleBin") != 0 {
		t.Error("dry-run sent the empty request")
	}
}

func TestRecycleSwitch(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"recycle", "disable", "--force", "--admin-only", "media"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("recycle disable exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "media") || !strings.Contains(stdout, "off") {
		t.Errorf("stdout = %q, want the bin off", stdout)
	}
	if body := s.LastRecycleBody("filemgr_switchRecycle"); !strings.Contains(body, `"allow_only_admin_recycle":true`) {
		t.Errorf("switch body = %s, want the admin flag", body)
	}
}

func TestRecyclePlans(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"recycle", "plan", "list"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("plan list exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "every bin") || !strings.Contains(stdout, "30/4") {
		t.Errorf("stdout = %q, want the 30-day plan", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"recycle", "plan", "choices"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("plan choices exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "share\t7\tmedia") || !strings.Contains(stdout, "user\t1008\tagent") {
		t.Errorf("stdout = %q, want the plan targets", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"recycle", "plan", "edit", "1", "--kind", "retention", "--days", "31", "--all", "--time", "12:00:00",
	}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("plan edit exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "31/4") {
		t.Errorf("stdout = %q, want the edited plan", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"recycle", "plan", "remove", "1"}, recycleArgs(s)...)...)
	if code != 0 {
		t.Fatalf("plan remove exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "removed plan") {
		t.Errorf("stdout = %q, want the remove confirmation", stdout)
	}
	if n := s.RecyclePlanCount(); n != 0 {
		t.Errorf("plan count = %d, want 0", n)
	}
}
