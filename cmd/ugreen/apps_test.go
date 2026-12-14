package main

// CLI apps-command tests (issue #19), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They drive the CLI
// through run() and assert external behavior: exit codes, stdout,
// --dry-run previews, -o json output, and the async install/uninstall
// Wait.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// appsArgs are the flags that point the CLI at the mock, after a cached
// session exists (see loginCLI).
func appsArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

// completeLastAppTask waits for the mock to create an app task that is
// still running (the CLI's install or uninstall), waits for the CLI's Wait
// to poll /v1/app/states at least once, then completes it. The task's
// terminal detection requires the workflow entry to be observed, so
// completing it before the first poll would leave Wait waiting. The
// install/uninstall effect applies when the task completes, mirroring the
// real NAS.
func completeLastAppTask(s *mockugos.Server) {
	base := s.AppStatesCount()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if s.AppStatesCount() > base {
			if id := s.LastTaskID(); id != "" {
				if t := s.Task(id); t != nil && t.IsRunning() {
					t.Complete(map[string]any{"done": true})
					return
				}
			}
		}
		time.Sleep(time.Millisecond)
	}
}

func TestAppsList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"apps", "list"}, appsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("apps list exit code = %d, stderr = %q", code, stderr)
	}
	// The default list is the Installed view: the three installed apps.
	if !strings.Contains(stdout, "com.ugreen.filemgr") {
		t.Errorf("stdout missing com.ugreen.filemgr:\n%s", stdout)
	}
	if !strings.Contains(stdout, "Files") {
		t.Errorf("stdout missing the app name:\n%s", stdout)
	}
	if strings.Contains(stdout, "com.ugreen.editor") {
		t.Errorf("stdout contains com.ugreen.editor, want only installed apps:\n%s", stdout)
	}
}

func TestAppsListAll(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"apps", "list", "--all"}, appsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("apps list --all exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "com.ugreen.editor") {
		t.Errorf("stdout missing com.ugreen.editor (installable app):\n%s", stdout)
	}
}

func TestAppsListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "apps", "list"}, appsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("apps list -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Apps []struct {
			AppID   string `json:"appId"`
			Install int    `json:"install"`
		} `json:"apps"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got.Apps) != 3 {
		t.Fatalf("len(apps) = %d, want 3", len(got.Apps))
	}
	for _, a := range got.Apps {
		if a.Install != 1 {
			t.Errorf("%s: install = %d, want 1", a.AppID, a.Install)
		}
	}
}

func TestAppsInstall(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// The CLI blocks on the task's Wait; complete the task once the mock
	// has created it (the install applies when the task completes).
	go completeLastAppTask(s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"apps", "install", "com.ugreen.editor", "--volume", "/volume1",
	}, appsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("apps install exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "installed com.ugreen.editor on /volume1") {
		t.Errorf("stdout = %q, want the install confirmation", stdout)
	}
	if got := s.AppInstallCount(); got != 1 {
		t.Errorf("install count = %d, want 1", got)
	}
	if !s.AppInstalled("com.ugreen.editor") {
		t.Error("editor not installed after the CLI install")
	}
}

func TestAppsInstallDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"apps", "install", "com.ugreen.editor", "--volume", "/volume1", "--dry-run",
	}, appsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("apps install --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/app/install") {
		t.Errorf("stdout missing the previewed request:\n%s", stdout)
	}
	if got := s.AppInstallCount(); got != 0 {
		t.Errorf("install count = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestAppsUninstall(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	go completeLastAppTask(s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"apps", "uninstall", "com.ugreen.iscsi",
	}, appsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("apps uninstall exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "uninstalled com.ugreen.iscsi") {
		t.Errorf("stdout = %q, want the uninstall confirmation", stdout)
	}
	if got := s.AppUninstallCount(); got != 1 {
		t.Errorf("uninstall count = %d, want 1", got)
	}
	if s.AppInstalled("com.ugreen.iscsi") {
		t.Error("iscsi still installed after the CLI uninstall")
	}
}

func TestAppsStartStop(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"apps", "stop", "com.ugreen.iscsi",
	}, appsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("apps stop exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "stop com.ugreen.iscsi") {
		t.Errorf("stdout = %q, want the stop confirmation", stdout)
	}
	if s.AppRunning("com.ugreen.iscsi") {
		t.Error("iscsi still running after the CLI stop")
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"apps", "start", "com.ugreen.iscsi",
	}, appsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("apps start exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "start com.ugreen.iscsi") {
		t.Errorf("stdout = %q, want the start confirmation", stdout)
	}
	if !s.AppRunning("com.ugreen.iscsi") {
		t.Error("iscsi not running after the CLI start")
	}
}

func TestAppsStatus(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"apps", "status", "com.ugreen.iscsi",
	}, appsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("apps status exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "com.ugreen.iscsi") {
		t.Errorf("stdout missing com.ugreen.iscsi:\n%s", stdout)
	}
	if !strings.Contains(stdout, "running") {
		t.Errorf("stdout missing the running state:\n%s", stdout)
	}
}
