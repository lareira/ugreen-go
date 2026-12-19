package main

// iSCSI MCP-tool tests (issue #18), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They drive the tools
// through an MCP client and assert their JSON text results.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestISCSITools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// LUN list.
	luns := callToolJSON(t, cs, "ugreen_iscsi_lun_list")
	entries, ok := luns["luns"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("lun_list = %v, want one LUN", luns)
	}
	if entry := entries[0].(map[string]any); entry["name"] != "data-lun" {
		t.Errorf("lun_list = %v, want data-lun", entry)
	}

	// LUN create and update.
	created := callToolJSONArgs(t, cs, "ugreen_iscsi_lun_create", map[string]any{
		"name": "new-lun", "size": 2, "volume": "volume1", "type": "thick",
	})
	if created["created"] != true {
		t.Errorf("lun_create = %v, want created:true", created)
	}
	updated := callToolJSONArgs(t, cs, "ugreen_iscsi_lun_update", map[string]any{
		"id": 1, "description": "changed", "enable_fua": true,
		"group_access": []any{map[string]any{"group_id": 1, "group_name": "workstations", "access_mode": "rw"}},
	})
	if updated["updated"] != true {
		t.Errorf("lun_update = %v, want updated:true", updated)
	}

	// Target list and create.
	targets := callToolJSON(t, cs, "ugreen_iscsi_target_list")
	tentries, ok := targets["targets"].([]any)
	if !ok || len(tentries) != 1 {
		t.Fatalf("target_list = %v, want one target", targets)
	}
	tcreated := callToolJSONArgs(t, cs, "ugreen_iscsi_target_create", map[string]any{
		"name": "target2", "iqn": "iqn.2025-03.com.ugreen:target-2.mock", "lun_id": 1,
	})
	if tcreated["created"] != true {
		t.Errorf("target_create = %v, want created:true", tcreated)
	}
	tenabled := callToolJSONArgs(t, cs, "ugreen_iscsi_target_enable", map[string]any{
		"id": 1, "enabled": false,
	})
	if tenabled["enabled"] != false {
		t.Errorf("target_enable = %v, want enabled:false", tenabled)
	}
	tupdated := callToolJSONArgs(t, cs, "ugreen_iscsi_target_update", map[string]any{
		"id": 1, "name": "target1-renamed",
	})
	if tupdated["updated"] != true {
		t.Errorf("target_update = %v, want updated:true", tupdated)
	}
	conns := callToolJSONArgs(t, cs, "ugreen_iscsi_target_connections", map[string]any{
		"target": "target1",
	})
	if len(conns["connections"].([]any)) != 0 {
		t.Errorf("target_connections = %v, want empty", conns)
	}

	// Custom mutual CHAP threads chap_info.type=2.
	tchap := callToolJSONArgs(t, cs, "ugreen_iscsi_target_create", map[string]any{
		"name": "chap-target", "iqn": "iqn.2025-03.com.ugreen:chap-target", "lun_id": 1,
		"chap_type": "custom", "chap_user": "user", "chap_password": "secret123456",
		"mutual": true, "mutual_user": "muser", "mutual_password": "secret654321",
	})
	if tchap["created"] != true {
		t.Errorf("chap target_create = %v, want created:true", tchap)
	}
	var chapBody struct {
		CHAPInfo struct {
			Type           int    `json:"type"`
			Password       string `json:"password"`
			MutualPassword string `json:"mutual_password"`
		} `json:"chap_info"`
	}
	if err := json.Unmarshal([]byte(s.LastISCSIBody("target/create")), &chapBody); err != nil {
		t.Fatalf("chap create body is not JSON: %v", err)
	}
	if chapBody.CHAPInfo.Type != 2 {
		t.Errorf("chap_info.type = %d, want 2", chapBody.CHAPInfo.Type)
	}
	if chapBody.CHAPInfo.Password == "" || chapBody.CHAPInfo.Password == "secret123456" {
		t.Errorf("password = %q, want a sealed value", chapBody.CHAPInfo.Password)
	}
	if chapBody.CHAPInfo.MutualPassword == "" || chapBody.CHAPInfo.MutualPassword == "secret654321" {
		t.Errorf("mutual password = %q, want a sealed value", chapBody.CHAPInfo.MutualPassword)
	}

	// Group list and create.
	groups := callToolJSON(t, cs, "ugreen_iscsi_group_list")
	gentries, ok := groups["groups"].([]any)
	if !ok || len(gentries) != 1 {
		t.Fatalf("group_list = %v, want one group", groups)
	}
	gcreated := callToolJSONArgs(t, cs, "ugreen_iscsi_group_create", map[string]any{
		"name": "devs", "iqns": []any{"iqn.1994-05.com.redhat:dev"},
	})
	if gcreated["created"] != true {
		t.Errorf("group_create = %v, want created:true", gcreated)
	}
	gupdated := callToolJSONArgs(t, cs, "ugreen_iscsi_group_update", map[string]any{
		"id": 1, "description": "changed",
	})
	if gupdated["updated"] != true {
		t.Errorf("group_update = %v, want updated:true", gupdated)
	}

	// CHAP arguments require chap_type custom on update.
	bad, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "ugreen_iscsi_target_update",
		Arguments: map[string]any{"id": 1, "chap_user": "user"},
	})
	if err != nil {
		t.Fatalf("CallTool(target_update chap_user): %v", err)
	}
	if !bad.IsError {
		t.Error("target_update with chap_user but no custom chap_type: want tool error")
	}

	// Settings.
	settings := callToolJSON(t, cs, "ugreen_iscsi_setting_get")
	if settings["port"] != float64(3260) {
		t.Errorf("setting_get = %v, want port 3260", settings)
	}
	sset := callToolJSONArgs(t, cs, "ugreen_iscsi_setting_set", map[string]any{"port": 3261})
	if sset["updated"] != true {
		t.Errorf("setting_set = %v, want updated:true", sset)
	}
	check := callToolJSONArgs(t, cs, "ugreen_iscsi_setting_port_check", map[string]any{"port": 3261})
	if check["is_available"] != true {
		t.Errorf("port_check = %v, want available", check)
	}

	// Deletes: target (with LUN) and group.
	delt := callToolJSONArgs(t, cs, "ugreen_iscsi_target_delete", map[string]any{
		"id": 2, "with_luns": true,
	})
	if delt["deleted"] != true {
		t.Errorf("target_delete = %v, want deleted:true", delt)
	}
	// Simulate a stale cached credential: the delete seals the stored
	// password, which no longer matches the NAS.
	if err := c.RestoreSession(c.Session(), testUser, "wrong-password"); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	wrong, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "ugreen_iscsi_lun_delete",
		Arguments: map[string]any{"id": 2},
	})
	if err != nil {
		t.Fatalf("CallTool(lun_delete wrong password): %v", err)
	}
	if !wrong.IsError {
		t.Error("lun_delete with wrong password: want tool error")
	}
	if err := c.RestoreSession(c.Session(), testUser, testPassword); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	dell := callToolJSONArgs(t, cs, "ugreen_iscsi_lun_delete", map[string]any{"id": 2})
	if dell["deleted"] != true {
		t.Errorf("lun_delete = %v, want deleted:true", dell)
	}
	delg := callToolJSONArgs(t, cs, "ugreen_iscsi_group_delete", map[string]any{"id": 1})
	if delg["deleted"] != true {
		t.Errorf("group_delete = %v, want deleted:true", delg)
	}
}
