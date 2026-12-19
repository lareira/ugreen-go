package main

// Users MCP-tool tests (issue #13), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They drive the tools
// through an MCP client and assert their JSON text results and the wire
// requests they make.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestUserTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_user_list: the default users.
	list := callToolJSON(t, cs, "ugreen_user_list")
	users, ok := list["users"].([]any)
	if !ok || len(users) != 2 {
		t.Fatalf("user_list = %v, want two users", list)
	}
	var agent map[string]any
	for _, raw := range users {
		entry := raw.(map[string]any)
		if entry["username"] == "agent" {
			agent = entry
		}
	}
	if agent == nil || agent["uid"] != float64(1000) || agent["role"] != "admin" {
		t.Errorf("user_list agent = %v, want uid 1000 role admin", agent)
	}

	// ugreen_user_get: one user by uid.
	got := callToolJSONArgs(t, cs, "ugreen_user_get", map[string]any{"uid": 1001})
	if got["username"] != "alice" || got["email"] != "a****e@example.com" {
		t.Errorf("user_get = %v, want alice", got)
	}

	// ugreen_user_create: creates a user and returns its uid.
	created := callToolJSONArgs(t, cs, "ugreen_user_create", map[string]any{
		"username": "bob", "password": "Hunter2!", "role": "users",
		"email": "bob@example.com", "description": "created by MCP",
		"groups": []any{"users"}, "dirQuota": 5,
	})
	if created["created"] != true || created["uid"] != float64(1002) {
		t.Errorf("user_create = %v, want created uid 1002", created)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastUserBody("create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw["username"] != "bob" || raw["description"] != "created by MCP" {
		t.Errorf("create body = %v, want the tool arguments", raw)
	}
	if raw["unit"] != float64(1) {
		t.Errorf("unit = %v, want 1 (GB default)", raw["unit"])
	}

	// ugreen_user_update: overlays only the provided fields
	// (read-modify-write), preserving groups and home settings.
	updated := callToolJSONArgs(t, cs, "ugreen_user_update", map[string]any{
		"uid": 1000, "description": "changed by MCP",
	})
	if updated["updated"] != true {
		t.Errorf("user_update = %v, want updated:true", updated)
	}
	if err := json.Unmarshal([]byte(s.LastUserBody("edit")), &raw); err != nil {
		t.Fatalf("edit body is not JSON: %v", err)
	}
	if raw["uid"] != float64(1000) || raw["username"] != "agent" || raw["description"] != "changed by MCP" {
		t.Errorf("edit body = %v, want the overlaid fields", raw)
	}
	if raw["enable_home_dir"] != true || raw["dir_quota"] != float64(10) {
		t.Errorf("edit body = %v, want unexposed fields preserved", raw)
	}
	groups, ok := raw["groups"].([]any)
	if !ok || len(groups) != 2 {
		t.Errorf("edit groups = %v, want the two current groups", raw["groups"])
	}

	// ugreen_user_delete: takes no password; the SDK seals the configured
	// login password.
	deleted := callToolJSONArgs(t, cs, "ugreen_user_delete", map[string]any{"uid": 1001})
	if deleted["deleted"] != true {
		t.Errorf("user_delete = %v, want deleted:true", deleted)
	}
	if got := s.UserCount(); got != 2 {
		t.Errorf("users = %d, want 2 (alice deleted, bob created)", got)
	}
}
