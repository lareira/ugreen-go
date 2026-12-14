package main

// Sync & Backup MCP tool tests (issue #26), run against the mock UGOS
// server — the single test seam of the SDK (docs/testing.md).

import (
	"context"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSyncBackupTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	status := callToolJSON(t, cs, "ugreen_syncbackup_status")
	if _, ok := status["general"].(map[string]any); !ok {
		t.Fatalf("status missing general: %v", status)
	}
	if _, ok := status["warnings"].(map[string]any); !ok {
		t.Fatalf("status missing warnings: %v", status)
	}

	conns := callToolJSON(t, cs, "ugreen_syncbackup_connections_list")
	if result, _ := conns["result"].([]any); len(result) != 1 {
		t.Errorf("connections result = %v, want one", conns["result"])
	}

	tasks := callToolJSON(t, cs, "ugreen_syncbackup_tasks_list")
	if tasks["all_count"] != float64(1) {
		t.Errorf("tasks all_count = %v, want 1", tasks["all_count"])
	}

	detail := callToolJSONArgs(t, cs, "ugreen_syncbackup_tasks_get", map[string]any{"taskId": 1})
	task, _ := detail["task"].(map[string]any)
	if task["task_id"] != float64(1) || task["task_name"] != "tf-syncbackup-demo" {
		t.Errorf("task = %v", task)
	}

	taken := callToolJSONArgs(t, cs, "ugreen_syncbackup_tasks_check_name", map[string]any{"name": "tf-syncbackup-demo"})
	if taken["exists"] != true {
		t.Errorf("check_name = %v, want exists true", taken)
	}
	free := callToolJSONArgs(t, cs, "ugreen_syncbackup_tasks_check_name", map[string]any{"name": "tf-free"})
	if free["exists"] != false {
		t.Errorf("check_name = %v, want exists false", free)
	}

	paths := callToolJSONArgs(t, cs, "ugreen_syncbackup_tasks_check_paths", map[string]any{
		"paths": []string{"/volume1/ugtest16/src"},
	})
	if invalid, _ := paths["invalid"].([]any); len(invalid) != 0 {
		t.Errorf("check_paths invalid = %v, want none", paths["invalid"])
	}

	summary := callToolJSON(t, cs, "ugreen_syncbackup_logs_summary")
	if got, _ := summary["summary"].(map[string]any); got["transferringCount"] != float64(0) {
		t.Errorf("summary = %v", summary)
	}
	if got := callToolJSON(t, cs, "ugreen_syncbackup_logs_tasks"); got["all_count"] != float64(1) {
		t.Errorf("logs_tasks = %v", got)
	}
	if got := callToolJSON(t, cs, "ugreen_syncbackup_logs_transfers"); got["all_count"] != float64(0) {
		t.Errorf("logs_transfers = %v", got)
	}
	if got := callToolJSON(t, cs, "ugreen_syncbackup_logs_operations"); got["all_count"] != float64(0) {
		t.Errorf("logs_operations = %v", got)
	}

	pools := callToolJSON(t, cs, "ugreen_syncbackup_pools")
	if result, _ := pools["result"].([]any); len(result) != 1 {
		t.Errorf("pools = %v, want one", pools["result"])
	}

	device := callToolJSON(t, cs, "ugreen_syncbackup_device")
	if device["sn"] != "EC752JJ36253CF6C" {
		t.Errorf("device sn = %v", device["sn"])
	}

	key := callToolJSON(t, cs, "ugreen_syncbackup_api_key")
	if key["apiKey"] != "test-syncthing-api-key" {
		t.Errorf("api key = %v", key["apiKey"])
	}

	started := callToolJSONArgs(t, cs, "ugreen_syncbackup_tasks_start", map[string]any{"taskId": 1})
	if started["started"] != true {
		t.Errorf("start = %v", started)
	}
	stopped := callToolJSONArgs(t, cs, "ugreen_syncbackup_tasks_stop", map[string]any{"taskId": 1})
	if stopped["stopped"] != true {
		t.Errorf("stop = %v", stopped)
	}
	deleted := callToolJSONArgs(t, cs, "ugreen_syncbackup_tasks_delete", map[string]any{"taskId": 1})
	if deleted["deleted"] != true {
		t.Errorf("delete = %v", deleted)
	}
	if got := callToolJSON(t, cs, "ugreen_syncbackup_tasks_list"); got["all_count"] != float64(0) {
		t.Errorf("tasks after delete = %v, want 0", got)
	}
}

func TestSyncBackupToolValidation(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// A missing task id is a typed validation error surfaced as a tool
	// error.
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "ugreen_syncbackup_tasks_start",
		Arguments: map[string]any{"taskId": 0},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError {
		t.Error("tasks_start with taskId 0 did not fail")
	}
}

func TestSyncBackupWriteTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	created := callToolJSONArgs(t, cs, "ugreen_syncbackup_tasks_create", map[string]any{
		"name":        "tf-new-task",
		"localPaths":  []string{"/volume1/ugtest16/src"},
		"remotePaths": []string{"/volume1/ugtest16/dst"},
		"connectId":   1,
	})
	if created["created"] != true || created["taskId"] != float64(2) {
		t.Errorf("tasks_create = %v", created)
	}

	updated := callToolJSONArgs(t, cs, "ugreen_syncbackup_tasks_update", map[string]any{
		"taskId":      2,
		"name":        "tf-renamed",
		"localPaths":  []string{"/volume1/ugtest16/src"},
		"remotePaths": []string{"/volume1/ugtest16/dst"},
	})
	if updated["updated"] != true {
		t.Errorf("tasks_update = %v", updated)
	}
	// The read-modify-write update preserves the fields not supplied.
	list := callToolJSON(t, cs, "ugreen_syncbackup_tasks_list")
	tasks, _ := list["list"].([]any)
	var updatedTask map[string]any
	for _, raw := range tasks {
		t, _ := raw.(map[string]any)
		if t["id"] == float64(2) {
			updatedTask = t
		}
	}
	if updatedTask == nil {
		t.Fatalf("updated task 2 missing from the list: %v", list)
	}
	if updatedTask["task_name"] != "tf-renamed" || updatedTask["task_type"] != "sync" {
		t.Errorf("updated task = %v, want name changed and task_type preserved", updatedTask)
	}

	conn := callToolJSONArgs(t, cs, "ugreen_syncbackup_connections_create", map[string]any{
		"protocol": "rsync",
		"name":     "tf-rsync-2",
		"ip":       "192.0.2.11",
	})
	if conn["created"] != true || conn["name"] != "tf-rsync-2" {
		t.Errorf("connections_create = %v", conn)
	}

	// The update tool requires taskId; a call without one is a tool error.
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "ugreen_syncbackup_tasks_update",
		Arguments: map[string]any{"name": "x"},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError {
		t.Error("tasks_update without taskId did not fail")
	}
}
