package main

// Logs MCP tool tests (issue #21), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They drive the tools
// through an MCP client and assert the JSON text results.

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// TestLogsTools drives the Log Center tools through the MCP client against
// the mock, asserting the JSON text results.
func TestLogsTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_logs_list: the default page, newest first.
	page := callToolJSONArgs(t, cs, "ugreen_logs_list", nil)
	if page["total"] != float64(5) || page["page"] != float64(1) {
		t.Errorf("list page = %v, want total 5 and page 1", page)
	}
	entries, ok := page["entries"].([]any)
	if !ok || len(entries) != 5 {
		t.Fatalf("entries = %v, want 5", page["entries"])
	}
	first := entries[0].(map[string]any)
	if first["log_id"] != "log-5" {
		t.Errorf("first log_id = %v, want log-5", first["log_id"])
	}

	// Filtered list: repeated modules and levels, ascending.
	page = callToolJSONArgs(t, cs, "ugreen_logs_list", map[string]any{
		"modules":   []any{"login", "snapshot"},
		"levels":    []any{"info", "critical"},
		"operators": []any{"admin"},
		"ascending": true,
	})
	if page["total"] != float64(2) {
		t.Errorf("filtered total = %v, want 2", page["total"])
	}
	entries = page["entries"].([]any)
	if entries[0].(map[string]any)["log_id"] != "log-1" {
		t.Errorf("filtered first log_id = %v, want log-1", entries[0].(map[string]any)["log_id"])
	}

	// Transfer log.
	page = callToolJSONArgs(t, cs, "ugreen_logs_list", map[string]any{"transfer": true})
	if page["total"] != float64(1) {
		t.Errorf("transfer total = %v, want 1", page["total"])
	}
	entries = page["entries"].([]any)
	if entries[0].(map[string]any)["log_id"] != "log-t1" {
		t.Errorf("transfer entry = %v, want log-t1", entries[0])
	}

	// ugreen_logs_filters: event users and modules.
	filters := callToolJSONArgs(t, cs, "ugreen_logs_filters", nil)
	users, ok := filters["users"].([]any)
	if !ok || len(users) != 2 || users[0] != "admin" {
		t.Errorf("users = %v, want [admin agent]", filters["users"])
	}
	modules, ok := filters["modules"].([]any)
	if !ok || len(modules) != 5 || modules[0] != "login" {
		t.Errorf("modules = %v, want the event modules", filters["modules"])
	}

	// Transfer modules.
	filters = callToolJSONArgs(t, cs, "ugreen_logs_filters", map[string]any{"transfer": true})
	modules = filters["modules"].([]any)
	if len(modules) != 3 || modules[0] != "samba" {
		t.Errorf("transfer modules = %v, want [samba ftp webdav]", modules)
	}

	// ugreen_logs_export: the CSV file, base64-encoded.
	exp := callToolJSONArgs(t, cs, "ugreen_logs_export", nil)
	data, err := base64.StdEncoding.DecodeString(exp["data"].(string))
	if err != nil {
		t.Fatalf("export data is not base64: %v", err)
	}
	if !strings.HasPrefix(string(data), "\ufeff") {
		t.Errorf("export does not start with a byte order mark: %q", data[:min(len(data), 8)])
	}
	if !strings.Contains(string(data), "Time,Level,Module,Operator,Content") {
		t.Errorf("export missing the CSV header:\n%s", data)
	}
	if exp["format"] != "csv" || exp["size"] != float64(len(data)) {
		t.Errorf("export metadata = %v, want csv and size %d", exp, len(data))
	}
}
