package main

// Recycle Bin MCP-tool tests (issue #25), run against the mock UGOS server.
// They drive the tools through an MCP client and assert the switches, bins,
// files, restore/empty/delete, and the cleanup plans.

import (
	"context"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestRecycleTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	status := callToolJSONArgs(t, cs, "ugreen_recycle_status", map[string]any{})
	if status["desktop_recycle"] != true || status["dir_recycle"] != false {
		t.Errorf("status = %v", status)
	}
	configured := callToolJSONArgs(t, cs, "ugreen_recycle_config", map[string]any{"folder": true})
	if configured["dir_recycle"] != true {
		t.Errorf("config = %v, want folder on", configured)
	}

	bins := callToolJSONArgs(t, cs, "ugreen_recycle_bins", map[string]any{})
	shares, _ := bins["shares"].([]any)
	users, _ := bins["users"].([]any)
	if len(shares) != 1 || len(users) != 1 {
		t.Fatalf("bins = %v, want one share and one user", bins)
	}

	files := callToolJSONArgs(t, cs, "ugreen_recycle_files", map[string]any{"path": "/volume1/media/#recycle"})
	fileList, _ := files["files"].([]any)
	if len(fileList) != 2 || fileList[0].(map[string]any)["name"] != "old.txt" {
		t.Errorf("files = %v", files)
	}

	restored := callToolJSONArgs(t, cs, "ugreen_recycle_restore", map[string]any{"paths": []string{"/volume1/media/#recycle/old.txt"}})
	if restored["restored"] != true {
		t.Errorf("restore = %v", restored)
	}
	emptied := callToolJSONArgs(t, cs, "ugreen_recycle_empty", map[string]any{"place": "common", "force": true})
	if emptied["emptied"] != true {
		t.Errorf("empty = %v", emptied)
	}
	deleted := callToolJSONArgs(t, cs, "ugreen_recycle_delete", map[string]any{
		"paths": []string{"/volume1/media/#recycle/old.txt"}, "force": true,
	})
	if deleted["deleted"] != true {
		t.Errorf("delete = %v", deleted)
	}
	switched := callToolJSONArgs(t, cs, "ugreen_recycle_switch", map[string]any{"name": "media", "on": false, "force": true, "admin_only": false})
	bin, _ := switched["bin"].(map[string]any)
	if bin["status"] != false {
		t.Errorf("switch = %v, want off", switched)
	}

	plans := callToolJSONArgs(t, cs, "ugreen_recycle_plans", map[string]any{})
	planList, _ := plans["plans"].([]any)
	if len(planList) != 1 || planList[0].(map[string]any)["is_select_all"] != true {
		t.Fatalf("plans = %v", plans)
	}
	choices := callToolJSONArgs(t, cs, "ugreen_recycle_plan_choices", map[string]any{})
	choiceShares, _ := choices["shares"].([]any)
	if len(choiceShares) != 1 {
		t.Errorf("choices = %v", choices)
	}

	edited := callToolJSONArgs(t, cs, "ugreen_recycle_plan_edit", map[string]any{
		"id": 1, "kind": "retention", "days": 31, "all": true, "time": "12:00:00",
	})
	plan, _ := edited["plan"].(map[string]any)
	if plan["interval"] != float64(31) {
		t.Errorf("plan_edit = %v, want 31 days", edited)
	}
	removed := callToolJSONArgs(t, cs, "ugreen_recycle_plan_remove", map[string]any{"id": 1})
	if removed["removed"] != true {
		t.Errorf("plan_remove = %v", removed)
	}
	if n := s.RecyclePlanCount(); n != 0 {
		t.Errorf("plan count = %d, want 0", n)
	}
}
