package main

// Filesystem-snapshot MCP-tool tests (issue #22), run against the mock UGOS
// server — the single test seam of the SDK (docs/testing.md). They drive
// the tools through an MCP client and assert their JSON text results, the
// read-modify-write edit, and the body-carrying delete.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestSnapshotTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_snapshots_folders: the homes and shares.
	folders := callToolJSON(t, cs, "ugreen_snapshots_folders")
	entries, ok := folders["folders"].([]any)
	if !ok || len(entries) != 3 {
		t.Fatalf("snapshots_folders = %v, want three folders", folders)
	}
	if entries[0].(map[string]any)["folder_name"] != "alice" {
		t.Errorf("first folder = %v, want the home directory", entries[0])
	}

	// ugreen_snapshots_list: one folder's snapshots by name.
	list := callToolJSONArgs(t, cs, "ugreen_snapshots_list", map[string]any{"folder": "media"})
	if list["folder"] != "media" || list["folder_id"] != float64(7) {
		t.Errorf("snapshots_list = %v, want media id 7", list)
	}
	snaps, ok := list["snapshots"].([]any)
	if !ok || len(snaps) != 2 {
		t.Fatalf("snapshots = %v, want two", list["snapshots"])
	}
	if snaps[1].(map[string]any)["is_locked"] != true {
		t.Errorf("second snapshot = %v, want locked", snaps[1])
	}

	// ugreen_snapshots_create.
	created := callToolJSONArgs(t, cs, "ugreen_snapshots_create", map[string]any{
		"folder": "media", "desc": "before-upgrade", "is_locked": true,
	})
	if created["created"] != true || created["folder_id"] != float64(7) {
		t.Errorf("snapshots_create = %v, want created folder 7", created)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw["desc"] != "before-upgrade" || raw["is_locked"] != true {
		t.Errorf("create body = %v, want desc/lock", raw)
	}

	// ugreen_snapshots_edit: overlays only the provided fields.
	updated := callToolJSONArgs(t, cs, "ugreen_snapshots_edit", map[string]any{
		"folder": "media", "id": 101, "is_locked": true,
	})
	if updated["updated"] != true {
		t.Errorf("snapshots_edit = %v, want updated:true", updated)
	}
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("edit")), &raw); err != nil {
		t.Fatalf("edit body is not JSON: %v", err)
	}
	if raw["is_locked"] != true || raw["desc"] != "before-upgrade" {
		t.Errorf("edit body = %v, want the lock and the preserved description", raw)
	}

	// ugreen_snapshots_clone: creates a new shared folder.
	cloned := callToolJSONArgs(t, cs, "ugreen_snapshots_clone", map[string]any{
		"folder": "media", "id": 101, "new_name": " restored ",
	})
	if cloned["cloned"] != true || cloned["new_name"] != "restored" {
		t.Errorf("snapshots_clone = %v, want cloned with the trimmed name", cloned)
	}

	// ugreen_snapshots_delete: the ids travel in the body.
	deleted := callToolJSONArgs(t, cs, "ugreen_snapshots_delete", map[string]any{
		"folder": "media", "ids": []any{101, 102},
	})
	if deleted["deleted"] != true {
		t.Errorf("snapshots_delete = %v, want deleted:true", deleted)
	}
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("delete")), &raw); err != nil {
		t.Fatalf("delete body is not JSON: %v", err)
	}
	if ids, ok := raw["snapshot_ids"].([]any); !ok || len(ids) != 2 || ids[0] != float64(101) {
		t.Errorf("delete ids = %v, want [101 102]", raw["snapshot_ids"])
	}
	if got := s.SnapshotCount(); got != 2 {
		t.Errorf("snapshots = %d, want 2 (the home snapshot and the created one)", got)
	}
}

func TestSnapshotToolsValidateBeforeRequest(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	before := s.RequestCount()
	cases := []struct {
		name string
		args map[string]any
	}{
		{"ugreen_snapshots_edit", map[string]any{"folder": "media", "id": 0}},
		{"ugreen_snapshots_delete", map[string]any{"folder": "media", "ids": []any{}}},
		{"ugreen_snapshots_delete", map[string]any{"folder": "media", "ids": []any{0}}},
		{"ugreen_snapshots_clone", map[string]any{"folder": "media", "id": 0, "new_name": "x"}},
		{"ugreen_snapshots_clone", map[string]any{"folder": "media", "id": 101, "new_name": "  "}},
	}
	for _, tc := range cases {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
		if err != nil {
			t.Fatalf("CallTool(%s): %v", tc.name, err)
		}
		if !res.IsError {
			t.Errorf("%s(%v): no tool error, want failure", tc.name, tc.args)
		}
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}
