package main

// CLI system-command tests (issue #12), run against the mock UGOS server
// — the single test seam of the SDK (docs/testing.md). They drive the
// CLI through run() and assert external behavior: exit codes, stdout,
// stderr (including the version-contract warning), and -o json output.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// systemArgs are the flags that point the CLI at the mock, after a
// cached session exists (see loginCLI).
func systemArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

// loginCLI logs in once so the session cache exists, returning the
// config dir.
func loginCLI(t *testing.T, s *mockugos.Server) string {
	t.Helper()
	dir := t.TempDir()
	stdout, stderr, code := runCLI(t, dir, append([]string{"auth", "login"}, loginArgs(s)...)...)
	if code != 0 {
		t.Fatalf("auth login exit code = %d, stderr = %q", code, stderr)
	}
	_ = stdout
	return dir
}

func TestSystemInfo(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"system", "info"}, systemArgs(s)...)...)
	if code != 0 {
		t.Fatalf("system info exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{
		"UGreen-NAS (DXP4800 Plus, SN EC752JJ36253CF6C)",
		"UGOS 1.17.0.0095",
		"Intel(R) Pentium(R) Gold 8505",
		"192.168.20.20",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
	// The mock reports the tested version: no warning.
	if stderr != "" {
		t.Errorf("stderr = %q, want empty (version matches)", stderr)
	}
}

func TestSystemInfoJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "system", "info"}, systemArgs(s)...)...)
	if code != 0 {
		t.Fatalf("system info -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	common, ok := got["common"].(map[string]any)
	if !ok {
		t.Fatalf("json output missing common: %v", got)
	}
	if common["model"] != "DXP4800 Plus" || common["system_version"] != "1.17.0.0095" {
		t.Errorf("common = %v, want model and system_version", common)
	}
}

// TestSystemInfoVersionWarning pins the version contract: a NAS running
// a different UGOS build prints a warning to stderr, and the command
// still succeeds (warn, not error — issue #12).
func TestSystemInfoVersionWarning(t *testing.T) {
	s := newMock(t)
	s.SetSystemVersion("1.18.0.0000")
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"system", "info"}, systemArgs(s)...)...)
	if code != 0 {
		t.Fatalf("system info exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stderr, "warning") || !strings.Contains(stderr, "1.18.0.0000") {
		t.Errorf("stderr = %q, want a version warning naming 1.18.0.0000", stderr)
	}
	if !strings.Contains(stdout, "UGOS 1.18.0.0000") {
		t.Errorf("stdout = %q, want the reported version", stdout)
	}
}

func TestSystemFirmware(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"system", "firmware"}, systemArgs(s)...)...)
	if code != 0 {
		t.Fatalf("system firmware exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{
		"current version: 1.17.0.0095",
		"update available: yes (1.19.1.0126)",
		"update running: false",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty (version matches)", stderr)
	}
}

// TestSystemFirmwareNoUpdate pins the no-update path: publish_version
// must be omitted from the -o json output, not reported as a fabricated
// "0.0.0.0000" (mirrors the MCP layer).
func TestSystemFirmwareNoUpdate(t *testing.T) {
	s := newMock(t)
	s.SetFirmwareVersion(117000095, 0, false)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "system", "firmware"}, systemArgs(s)...)...)
	if code != 0 {
		t.Fatalf("system firmware -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got["update_available"] != false {
		t.Errorf("update_available = %v, want false", got["update_available"])
	}
	if _, has := got["publish_version"]; has {
		t.Errorf("publish_version = %v, want omitted when no update is available", got["publish_version"])
	}
}

func TestSystemStats(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"system", "stats"}, systemArgs(s)...)...)
	if code != 0 {
		t.Fatalf("system stats exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{
		"cpu: 9.68% (46°C)",
		"mem: 13.12%",
		"cpu fan: 367 rpm",
		"device fan: 504 rpm",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

// TestSystemDryRunRejected pins that the read-only system commands
// reject --dry-run like 'auth status'.
func TestSystemDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	for _, action := range []string{"info", "firmware", "stats"} {
		_, stderr, code := runCLI(t, dir, append([]string{"system", action, "--dry-run"}, systemArgs(s)...)...)
		if code == 0 {
			t.Errorf("system %s --dry-run exit code = 0, want non-zero", action)
		}
		if !strings.Contains(stderr, "--dry-run applies to mutating commands only") {
			t.Errorf("system %s --dry-run stderr = %q, want the dry-run rejection", action, stderr)
		}
	}
}

// TestSystemError pins the error path: a failing endpoint surfaces the
// decorated error on stderr and a non-zero exit code.
func TestSystemError(t *testing.T) {
	s := newMock(t)
	s.SetMachineInfoError(404, "not found")
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"system", "info"}, systemArgs(s)...)...)
	if code == 0 {
		t.Fatal("system info with failing mock exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr, "404") || !strings.Contains(stderr, "not found") {
		t.Errorf("stderr = %q, want the decorated 404 error", stderr)
	}
}
