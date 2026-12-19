package main

// Shared-folders MCP-tool tests (issue #15), run against the mock UGOS
// server — the single test seam of the SDK (docs/testing.md). They drive
// the tools through an MCP client and assert their JSON text results and the
// wire requests they make, including the access rules that reference users
// and groups.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestShareTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_shares_list: the default shares.
	list := callToolJSON(t, cs, "ugreen_shares_list")
	entries, ok := list["shares"].([]any)
	if !ok || len(entries) != 2 {
		t.Fatalf("shares_list = %v, want two shares", list)
	}
	var media map[string]any
	for _, raw := range entries {
		share := raw.(map[string]any)
		if share["name"] == "media" {
			media = share
		}
	}
	if media == nil || media["id"] != float64(7) || media["path"] != "/volume1/media" {
		t.Errorf("shares_list media = %v, want id 7 /volume1/media", media)
	}

	// ugreen_shares_get: one share's settings by id.
	got := callToolJSONArgs(t, cs, "ugreen_shares_get", map[string]any{"id": 7})
	if got["name"] != "media" || got["path"] != "/volume1/media" || got["volume"] != "/volume1" {
		t.Errorf("shares_get = %v, want media on /volume1", got)
	}

	// ugreen_shares_create: creates a share with access rules that
	// reference a user and a group.
	created := callToolJSONArgs(t, cs, "ugreen_shares_create", map[string]any{
		"name": "scratch", "volume": "/volume1", "quota": 5, "unit": 1,
		"permissions": []any{
			map[string]any{"type": "user", "name": "alice", "permission_mask": 4},
			map[string]any{"type": "group", "name": "family", "permission_mask": 7},
		},
	})
	if created["created"] != true || created["id"] != float64(9) {
		t.Errorf("shares_create = %v, want created id 9", created)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastShareBody("create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw["name"] != "scratch" || raw["volume"] != "/volume1" || raw["quota"] != float64(5) {
		t.Errorf("create body = %v, want the tool arguments", raw)
	}
	perms, ok := raw["permissions"].([]any)
	if !ok || len(perms) != 2 {
		t.Fatalf("create permissions = %v, want two rules", raw["permissions"])
	}
	if p := perms[0].(map[string]any); p["type"] != "user" || p["name"] != "alice" || p["permission_mask"] != float64(4) {
		t.Errorf("create permission = %v, want user alice read", p)
	}
	if p := perms[0].(map[string]any); p["is_admin"] != false {
		t.Errorf("alice is_admin = %v, want false", p["is_admin"])
	}

	// ugreen_shares_update: overlays only the provided fields
	// (read-modify-write), preserving the name and volume.
	updated := callToolJSONArgs(t, cs, "ugreen_shares_update", map[string]any{
		"id": 7, "quota": 5, "unit": 2, "network_places_hide": true,
	})
	if updated["updated"] != true {
		t.Errorf("shares_update = %v, want updated:true", updated)
	}
	if err := json.Unmarshal([]byte(s.LastShareBody("update")), &raw); err != nil {
		t.Fatalf("update body is not JSON: %v", err)
	}
	nested, ok := raw["set_share_folder_info"].(map[string]any)
	if !ok {
		t.Fatalf("update body missing nested settings: %v", raw)
	}
	if nested["name"] != "media" || nested["volume"] != "/volume1" {
		t.Errorf("nested settings = %v, want unexposed fields preserved", nested)
	}
	if nested["quota"] != float64(5) || nested["unit"] != float64(2) || nested["network_places_hide"] != true {
		t.Errorf("nested settings = %v, want the overlaid fields", nested)
	}

	// ugreen_shares_permissions: the ACL references users and groups.
	permsResult := callToolJSONArgs(t, cs, "ugreen_shares_permissions", map[string]any{"id": 7})
	if permsResult["path"] != "/volume1/media" {
		t.Errorf("shares_permissions = %v, want /volume1/media", permsResult)
	}
	acl, ok := permsResult["acl"].(map[string]any)
	if !ok {
		t.Fatalf("shares_permissions missing acl: %v", permsResult)
	}
	groups, ok := acl["acls"].([]any)
	if !ok || len(groups) != 2 {
		t.Fatalf("acl groups = %v, want two groups", acl["acls"])
	}

	// ugreen_shares_set_permissions: changes only the rules passed.
	set := callToolJSONArgs(t, cs, "ugreen_shares_set_permissions", map[string]any{
		"id": 7,
		"permissions": []any{
			map[string]any{"type": "group", "name": "family", "permission_mask": 7},
			map[string]any{"type": "user", "name": "alice", "permission_mask": 0},
		},
	})
	if set["updated"] != true || set["permissions"] != float64(2) {
		t.Errorf("shares_set_permissions = %v, want two rules updated", set)
	}
	if err := json.Unmarshal([]byte(s.LastShareBody("acl/set")), &raw); err != nil {
		t.Fatalf("acl set body is not JSON: %v", err)
	}
	if raw["path"] != "/volume1/media" {
		t.Errorf("acl set path = %v, want /volume1/media", raw["path"])
	}

	// ugreen_shares_delete: removes the share. The tool takes no password;
	// the SDK seals the configured login password.
	deleted := callToolJSONArgs(t, cs, "ugreen_shares_delete", map[string]any{"id": 7})
	if deleted["deleted"] != true || deleted["path"] != "/volume1/media" {
		t.Errorf("shares_delete = %v, want /volume1/media deleted", deleted)
	}
	if got := s.ShareCount(); got != 2 {
		t.Errorf("shares = %d, want 2 (media deleted, scratch created)", got)
	}
}

func TestShareToolsTargetValidation(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "ugreen_shares_delete"})
	if err != nil {
		t.Fatalf("CallTool(ugreen_shares_delete): %v", err)
	}
	if !res.IsError {
		t.Error("shares_delete without id or path: no tool error, want failure")
	}
}

func TestShareToolsResolveAdmin(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	created := callToolJSONArgs(t, cs, "ugreen_shares_create", map[string]any{
		"name": "scratch", "volume": "/volume1",
		"permissions": []any{
			map[string]any{"type": "user", "name": "agent", "permission_mask": 4},
		},
	})
	if created["created"] != true {
		t.Errorf("shares_create = %v, want created", created)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastShareBody("create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	perms, ok := raw["permissions"].([]any)
	if !ok || len(perms) != 1 {
		t.Fatalf("create permissions = %v, want one rule", raw["permissions"])
	}
	admin := perms[0].(map[string]any)
	if admin["name"] != "agent" || admin["is_admin"] != true {
		t.Errorf("admin permission = %v, want agent is_admin true", admin)
	}
}

func TestShareToolsValidateBeforeLookup(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// An invalid create must fail validation before the user-list lookup.
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "ugreen_shares_create",
		Arguments: map[string]any{
			"name": "homes", "volume": "/volume1",
			"permissions": []any{
				map[string]any{"type": "user", "name": "agent", "permission_mask": 4},
			},
		},
	})
	if err != nil {
		t.Fatalf("CallTool(ugreen_shares_create): %v", err)
	}
	if !res.IsError {
		t.Error("shares_create with a reserved name: no tool error, want failure")
	}
	if got := s.UserCountFor("list"); got != 0 {
		t.Errorf("user list calls = %d, want 0 (validation before lookup)", got)
	}
	if got := s.ShareCountFor("create"); got != 0 {
		t.Errorf("create calls = %d, want 0", got)
	}

	// An invalid permission must fail validation before resolving the share
	// path or reading its ACL.
	res, err = cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "ugreen_shares_set_permissions",
		Arguments: map[string]any{
			"id": 7,
			"permissions": []any{
				map[string]any{"type": "user", "name": "alice", "permission_mask": 3},
			},
		},
	})
	if err != nil {
		t.Fatalf("CallTool(ugreen_shares_set_permissions): %v", err)
	}
	if !res.IsError {
		t.Error("shares_set_permissions with a bad mask: no tool error, want failure")
	}
	if got := s.ShareCountFor("get"); got != 0 {
		t.Errorf("share get calls = %d, want 0 (validation before lookup)", got)
	}
	if got := s.ShareCountFor("acl"); got != 0 {
		t.Errorf("acl calls = %d, want 0 (validation before lookup)", got)
	}
	if got := s.ShareCountFor("acl/set"); got != 0 {
		t.Errorf("acl set calls = %d, want 0", got)
	}
}
