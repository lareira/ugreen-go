package main

// CLI logs-command tests (issue #21), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They drive the CLI
// through run() and assert external behavior: exit codes, stdout, -o json
// output, filters, and the CSV/HTML export.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// logsArgs are the flags that point the CLI at the mock, after a cached
// session exists (see loginCLI).
func logsArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestLogsList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"logs", "list"}, logsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs list exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"User admin logged in", "login", "admin", "File deleted by user"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
	// Newest first: log-5 (File deleted) before log-1 (logged in).
	if strings.Index(stdout, "File deleted by user") > strings.Index(stdout, "User admin logged in") {
		t.Errorf("stdout is not newest first:\n%s", stdout)
	}
}

func TestLogsListFilters(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"logs", "list",
		"--module", "login", "--module", "snapshot",
		"--level", "info", "--level", "critical",
		"--operator", "admin", "--asc",
	}, logsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs list filtered exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "User admin logged in") || !strings.Contains(stdout, "Snapshot replication error") {
		t.Errorf("stdout missing the filtered entries:\n%s", stdout)
	}
	if strings.Contains(stdout, "Volume 1 created") {
		t.Errorf("stdout contains a module that was filtered out:\n%s", stdout)
	}
	q := s.LastLogQuery()
	if got := q["module"]; len(got) != 2 || got[0] != "login" || got[1] != "snapshot" {
		t.Errorf("module = %v, want [login snapshot]", got)
	}
	if got := q.Get("order"); got != "up" {
		t.Errorf("order = %q, want up", got)
	}
}

func TestLogsListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "logs", "list"}, logsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs list -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Entries []struct {
			LogID  string `json:"log_id"`
			Module string `json:"module"`
		} `json:"entries"`
		Total int `json:"total"`
		Page  int `json:"page"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Total != 5 || len(got.Entries) != 5 || got.Page != 1 {
		t.Fatalf("result = {total %d, len %d, page %d}, want {5, 5, 1}", got.Total, len(got.Entries), got.Page)
	}
	if got.Entries[0].LogID != "log-5" || got.Entries[0].Module != "file_manager" {
		t.Errorf("first entry = %+v, want log-5/file_manager", got.Entries[0])
	}
}

func TestLogsListTransfer(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"logs", "list", "--transfer"}, logsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs list --transfer exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "Samba read") {
		t.Errorf("stdout missing the transfer entry:\n%s", stdout)
	}
	if strings.Contains(stdout, "User admin logged in") {
		t.Errorf("stdout contains an event entry:\n%s", stdout)
	}
	if got := s.LastLogQuery().Get("log_type"); got != "1" {
		t.Errorf("log_type = %q, want 1", got)
	}
}

func TestLogsFilters(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"logs", "filters"}, logsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs filters exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "users: admin, agent") {
		t.Errorf("stdout missing the users:\n%s", stdout)
	}
	if !strings.Contains(stdout, "modules: login,") {
		t.Errorf("stdout missing the modules:\n%s", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"logs", "filters", "--transfer"}, logsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs filters --transfer exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "modules: samba,") {
		t.Errorf("stdout missing the transfer modules:\n%s", stdout)
	}
}

func TestLogsExportFile(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)
	out := filepath.Join(t.TempDir(), "log.csv")

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"logs", "export", "--out", out,
	}, logsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs export exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "exported") || !strings.Contains(stdout, out) {
		t.Errorf("stdout = %q, want the export confirmation", stdout)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.HasPrefix(string(data), "\ufeff") {
		t.Errorf("export does not start with a byte order mark: %q", data[:min(len(data), 8)])
	}
	if !strings.Contains(string(data), "Time,Level,Module,Operator,Content") {
		t.Errorf("export missing the CSV header:\n%s", data)
	}
	if got := s.LogExportCount(); got != 1 {
		t.Errorf("export count = %d, want 1", got)
	}
}

func TestLogsExportStdout(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"logs", "export"}, logsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs export stdout exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "Time,Level,Module,Operator,Content") {
		t.Errorf("stdout missing the CSV header:\n%s", stdout)
	}
	if !strings.Contains(stdout, "User admin logged in") {
		t.Errorf("stdout missing a log entry:\n%s", stdout)
	}
}

func TestLogsExportHTML(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)
	out := filepath.Join(t.TempDir(), "log.html")

	_, stderr, code := runCLI(t, dir, append([]string{
		"logs", "export", "--format", "html", "--out", out,
	}, logsArgs(s)...)...)
	if code != 0 {
		t.Fatalf("logs export --format html exit code = %d, stderr = %q", code, stderr)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(data), "<table>") || !strings.Contains(string(data), "User admin logged in") {
		t.Errorf("HTML export missing the table or an entry:\n%s", data)
	}
	if got := s.LastLogExportQuery().Get("export_type"); got != "html" {
		t.Errorf("export_type = %q, want html", got)
	}
}

func TestLogsListDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"logs", "list", "--dry-run"}, logsArgs(s)...)...)
	if code != 1 {
		t.Fatalf("logs list --dry-run exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr, "--dry-run applies to mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
	if got := s.LogQueryCount(); got != 0 {
		t.Errorf("query count = %d, want 0 (dry-run sends nothing)", got)
	}
}
