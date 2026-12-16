package main

// Download-center MCP-tool tests (issue #23), run against the mock UGOS
// server — the single test seam of the SDK (docs/testing.md). They drive the
// tools through an MCP client and assert their JSON text results, the
// multipart add with its Wait, and the query-string remove.

import (
	"context"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// completeNextDownload completes the newest running download once it is not
// the default one, so the add tool's Wait returns.
func completeNextDownload(s *mockugos.Server, before int) {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if id := s.LastDownloadID(); id != 0 && id != before {
			s.CompleteDownload(id)
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func TestDownloadTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_downloads_list: running then finished.
	list := callToolJSON(t, cs, "ugreen_downloads_list")
	tasks, ok := list["tasks"].([]any)
	if !ok || len(tasks) != 2 {
		t.Fatalf("downloads_list = %v, want two tasks", list)
	}
	first := tasks[0].(map[string]any)
	if first["id"] != float64(1) || first["download_file_name"] != "big.iso" {
		t.Errorf("first task = %v, want the running big.iso", first)
	}

	// ugreen_downloads_status: target directory and counts.
	status := callToolJSON(t, cs, "ugreen_downloads_status")
	path, ok := status["path"].(map[string]any)
	if !ok || path["path"] != "/volume1/download" {
		t.Errorf("downloads_status path = %v, want /volume1/download", status["path"])
	}
	speed, ok := status["speed"].(map[string]any)
	if !ok || speed["downloading_num"] != float64(1) {
		t.Errorf("downloads_status speed = %v, want one running", status["speed"])
	}

	// ugreen_downloads_add: multipart, then Wait.
	before := s.LastDownloadID()
	go completeNextDownload(s, before)
	added := callToolJSONArgs(t, cs, "ugreen_downloads_add", map[string]any{
		"url": "https://example.org/new.iso", "save_dir": "/volume1/download",
	})
	if added["finished"] != true || added["task_id"] != "task-3" {
		t.Errorf("downloads_add = %v, want finished task-3", added)
	}
	if added["save_dir"] != "/volume1/download" {
		t.Errorf("downloads_add save_dir = %v, want the target", added["save_dir"])
	}
	form := s.LastDownloadForm("add")
	if form.Get("download_url") != "https://example.org/new.iso" || form.Get("is_batch") != "false" {
		t.Errorf("add form = %v, want the URL and is_batch", form)
	}

	// ugreen_downloads_remove: the numeric id travels in the query.
	removed := callToolJSONArgs(t, cs, "ugreen_downloads_remove", map[string]any{
		"id": 1, "delete_file": true, "running": true,
	})
	if removed["removed"] != true || removed["id"] != float64(1) {
		t.Errorf("downloads_remove = %v, want removed id 1", removed)
	}
	q := s.LastDownloadQuery("remove")
	if q.Get("ids") != "1" || q.Get("delete_file") != "true" || q.Get("is_download") != "true" {
		t.Errorf("remove query = %v, want ids/delete_file/is_download", q)
	}
}
