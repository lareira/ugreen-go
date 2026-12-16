package main

// Theater MCP-tool tests (issue #25), run against the mock UGOS server. They
// drive the tools through an MCP client and assert their JSON text results,
// the library and collection writes, and the scan task's Wait.

import (
	"context"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestTheaterTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	libraries := callToolJSONArgs(t, cs, "ugreen_theater_libraries", map[string]any{})
	libs, _ := libraries["libraries"].([]any)
	if len(libs) != 1 || libs[0].(map[string]any)["media_name"] != "Movies" {
		t.Fatalf("theater_libraries = %v, want Movies", libraries)
	}

	one := callToolJSONArgs(t, cs, "ugreen_theater_library", map[string]any{"id": 1})
	lib, _ := one["library"].(map[string]any)
	if lib["media_lib_set"].(map[string]any)["media_name"] != "Movies" {
		t.Errorf("theater_library = %v, want Movies", one)
	}

	created := callToolJSONArgs(t, cs, "ugreen_theater_library_create", map[string]any{
		"name": "Shows", "folders": []string{"/volume1/media/shows"}, "tv": true,
	})
	if created["id"] != float64(2) || created["created"] != true {
		t.Fatalf("library_create = %v, want id 2", created)
	}
	renamed := callToolJSONArgs(t, cs, "ugreen_theater_library_rename", map[string]any{"id": 2, "name": "Series"})
	if renamed["renamed"] != true || renamed["name"] != "Series" {
		t.Errorf("library_rename = %v", renamed)
	}
	deleted := callToolJSONArgs(t, cs, "ugreen_theater_library_delete", map[string]any{"id": 2})
	if deleted["deleted"] != true {
		t.Errorf("library_delete = %v", deleted)
	}

	scan := callToolJSONArgs(t, cs, "ugreen_theater_scan", map[string]any{"library_id": 1, "type": "add"})
	if scan["status"] != "success" || scan["type"] != "add" {
		t.Errorf("scan = %v, want success", scan)
	}

	status := callToolJSONArgs(t, cs, "ugreen_theater_scan_status", map[string]any{})
	entries, _ := status["entries"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["media_name"] != "Movies" {
		t.Errorf("scan_status = %v", status)
	}

	users := callToolJSONArgs(t, cs, "ugreen_theater_users", map[string]any{})
	userList, _ := users["users"].([]any)
	if len(userList) != 3 {
		t.Errorf("users = %v, want three", users)
	}

	videos := callToolJSONArgs(t, cs, "ugreen_theater_videos", map[string]any{"library_id": 1, "page_size": 2})
	if videos["total"] != float64(3) {
		t.Errorf("videos = %v, want three total", videos)
	}

	search := callToolJSONArgs(t, cs, "ugreen_theater_search", map[string]any{"keyword": "arr"})
	if movies, _ := search["movies"].([]any); len(movies) != 3 {
		t.Errorf("search = %v, want three movies", search)
	}
	sorted := callToolJSONArgs(t, cs, "ugreen_theater_library_sort", map[string]any{"ids": []int{1}})
	if sorted["sorted"] != true {
		t.Errorf("library_sort = %v", sorted)
	}

	collections := callToolJSONArgs(t, cs, "ugreen_theater_collections", map[string]any{"library_id": 1})
	cols, _ := collections["collections"].([]any)
	if len(cols) != 1 || cols[0].(map[string]any)["name"] != "Favorites" {
		t.Errorf("collections = %v", collections)
	}
	colCreated := callToolJSONArgs(t, cs, "ugreen_theater_collection_create", map[string]any{"library_id": 1, "name": "Sci-Fi"})
	if colCreated["id"] != float64(11) {
		t.Errorf("collection_create = %v, want id 11", colCreated)
	}
	colRenamed := callToolJSONArgs(t, cs, "ugreen_theater_collection_rename", map[string]any{"library_id": 1, "collection_id": 11, "name": "Space"})
	if colRenamed["renamed"] != true || colRenamed["name"] != "Space" {
		t.Errorf("collection_rename = %v", colRenamed)
	}
	colDeleted := callToolJSONArgs(t, cs, "ugreen_theater_collection_delete", map[string]any{"library_id": 1, "collection_id": 11})
	if colDeleted["deleted"] != true {
		t.Errorf("collection_delete = %v", colDeleted)
	}

	played := callToolJSONArgs(t, cs, "ugreen_theater_recent_played", map[string]any{})
	if played["total"] != float64(1) {
		t.Errorf("recent_played = %v, want one", played)
	}
	updated := callToolJSONArgs(t, cs, "ugreen_theater_recent_updated", map[string]any{})
	if updated["total"] != float64(1) {
		t.Errorf("recent_updated = %v, want one", updated)
	}

	prefs := callToolJSONArgs(t, cs, "ugreen_theater_preferences", map[string]any{})
	card, _ := prefs["preferences"].(map[string]any)["card"].(map[string]any)
	if card["display_rating"] != float64(1) {
		t.Errorf("preferences = %v", prefs)
	}
	ds := callToolJSONArgs(t, cs, "ugreen_theater_data_source", map[string]any{})
	if ds["tmdb_key_set"] != false {
		t.Errorf("data_source = %v", ds)
	}
}
