package main

// Groups MCP-tool tests (issue #14), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They drive the tools
// through an MCP client and assert their JSON text results and the wire
// requests they make.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestGroupTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_group_list: the default groups.
	list := callToolJSON(t, cs, "ugreen_group_list")
	entries, ok := list["groups"].([]any)
	if !ok || len(entries) != 2 {
		t.Fatalf("group_list = %v, want two groups", list)
	}
	var family map[string]any
	for _, raw := range entries {
		group := raw.(map[string]any)
		if group["groupname"] == "family" {
			family = group
		}
	}
	if family == nil || family["gid"] != float64(1000) {
		t.Errorf("group_list family = %v, want gid 1000", family)
	}

	// ugreen_group_get: one group by gid.
	got := callToolJSONArgs(t, cs, "ugreen_group_get", map[string]any{"gid": 1001})
	if got["groupname"] != "ops" || got["gid"] != float64(1001) {
		t.Errorf("group_get = %v, want ops", got)
	}

	// ugreen_group_create: creates a group and returns its gid.
	created := callToolJSONArgs(t, cs, "ugreen_group_create", map[string]any{
		"name": "devs", "description": "engineers",
		"members": []any{"agent", "alice"},
	})
	if created["created"] != true || created["gid"] != float64(1002) {
		t.Errorf("group_create = %v, want created gid 1002", created)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastGroupBody("create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw["groupname"] != "devs" || raw["description"] != "engineers" {
		t.Errorf("create body = %v, want the tool arguments", raw)
	}

	// ugreen_group_update: overlays only the provided fields
	// (read-modify-write), preserving the group's name unless changed.
	updated := callToolJSONArgs(t, cs, "ugreen_group_update", map[string]any{
		"gid": 1000, "description": "changed", "members": []any{"agent"},
	})
	if updated["updated"] != true {
		t.Errorf("group_update = %v, want updated:true", updated)
	}
	if err := json.Unmarshal([]byte(s.LastGroupBody("edit")), &raw); err != nil {
		t.Fatalf("edit body is not JSON: %v", err)
	}
	if raw["gid"] != float64(1000) || raw["groupname"] != "family" || raw["description"] != "changed" {
		t.Errorf("edit body = %v, want the overlaid fields", raw)
	}
	users, ok := raw["users"].([]any)
	if !ok || len(users) != 1 || users[0].(map[string]any)["name"] != "agent" {
		t.Errorf("edit users = %v, want agent", raw["users"])
	}

	// ugreen_group_delete: removes the group.
	deleted := callToolJSONArgs(t, cs, "ugreen_group_delete", map[string]any{"gid": 1001})
	if deleted["deleted"] != true {
		t.Errorf("group_delete = %v, want deleted:true", deleted)
	}
	if got := s.GroupCount(); got != 2 {
		t.Errorf("groups = %d, want 2 (ops deleted, devs created)", got)
	}
}
