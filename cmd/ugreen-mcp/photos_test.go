package main

// Photos MCP-tool tests (issue #24), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They drive the tools through
// an MCP client and assert their JSON text results, the album and folder
// writes, and the thumbnail-regeneration task's Wait.

import (
	"context"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestPhotosTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// Timeline: the mock's two pictures.
	timeline := callToolJSONArgs(t, cs, "ugreen_photos_timeline", map[string]any{"storage": "personal"})
	pictures, ok := timeline["pictures"].([]any)
	if !ok || len(pictures) != 2 || timeline["total"] != float64(2) {
		t.Fatalf("photos_timeline = %v, want two pictures", timeline)
	}
	if pictures[0].(map[string]any)["file_name"] != "beach.jpg" {
		t.Errorf("first picture = %v, want beach.jpg", pictures[0])
	}

	// Timeline markers, folder browser, tree, and one picture.
	nodes := callToolJSONArgs(t, cs, "ugreen_photos_timeline_nodes", map[string]any{})
	nodesList, _ := nodes["nodes"].([]any)
	if len(nodesList) != 1 || nodesList[0].(map[string]any)["day"] != float64(15) {
		t.Errorf("timeline_nodes = %v, want the 2026-12-15 marker", nodes)
	}
	browse := callToolJSONArgs(t, cs, "ugreen_photos_browse", map[string]any{})
	foldersList, _ := browse["folders"].([]any)
	filesList, _ := browse["files"].([]any)
	if len(foldersList) != 1 || len(filesList) != 2 {
		t.Errorf("browse = %v, want one folder and two files", browse)
	}
	tree := callToolJSONArgs(t, cs, "ugreen_photos_tree", map[string]any{})
	treeList, _ := tree["folders"].([]any)
	if len(treeList) != 1 || treeList[0].(map[string]any)["path"] != "/home/agent/Photos" {
		t.Errorf("tree = %v, want the personal folder", tree)
	}
	picture := callToolJSONArgs(t, cs, "ugreen_photos_picture", map[string]any{"id": 2})
	pic, _ := picture["picture"].(map[string]any)
	if pic["file_name"] != "sunset.jpg" {
		t.Errorf("picture = %v, want sunset.jpg", picture)
	}

	// Albums and one album.
	albums := callToolJSONArgs(t, cs, "ugreen_photos_albums", map[string]any{})
	if albums["total"] != float64(1) {
		t.Fatalf("photos_albums = %v, want one album", albums)
	}
	album := callToolJSONArgs(t, cs, "ugreen_photos_album_get", map[string]any{"uuid": "album-1"})
	al, _ := album["album"].(map[string]any)
	if al["album_name"] != "Favorites" {
		t.Errorf("album = %v, want Favorites", album)
	}

	// Album CRUD.
	created := callToolJSONArgs(t, cs, "ugreen_photos_album_create", map[string]any{"name": "Trip"})
	if created["uuid"] != "album-2" || created["created"] != true {
		t.Fatalf("album_create = %v, want album-2", created)
	}
	renamed := callToolJSONArgs(t, cs, "ugreen_photos_album_rename", map[string]any{"uuid": "album-2", "name": "Holiday"})
	if renamed["renamed"] != true || renamed["name"] != "Holiday" {
		t.Errorf("album_rename = %v, want renamed Holiday", renamed)
	}
	deleted := callToolJSONArgs(t, cs, "ugreen_photos_album_delete", map[string]any{"uuids": []string{"album-2"}})
	if deleted["deleted"] != true {
		t.Errorf("album_delete = %v, want deleted", deleted)
	}

	// Album pictures and adding pictures.
	addedToAlbum := callToolJSONArgs(t, cs, "ugreen_photos_album_add", map[string]any{
		"uuid": "album-1", "picture_ids": []int{1, 2},
	})
	if addedToAlbum["added"] != true {
		t.Errorf("album_add = %v, want added", addedToAlbum)
	}
	if body := s.LastPhotoBody("album/item/add"); !strings.Contains(body, `"picture_ids":[1,2]`) {
		t.Errorf("album_add body = %s, want the picture ids", body)
	}

	// Album pictures.
	albumPictures := callToolJSONArgs(t, cs, "ugreen_photos_album_pictures", map[string]any{"uuid": "album-1"})
	if albumPictures["total"] != float64(2) {
		t.Errorf("album_pictures = %v, want two", albumPictures)
	}

	// Folder range.
	folders := callToolJSONArgs(t, cs, "ugreen_photos_folders", map[string]any{})
	if folders["default_folder_path"] != "/home/agent/Photos" {
		t.Errorf("folders = %v, want the personal default", folders)
	}
	added := callToolJSONArgs(t, cs, "ugreen_photos_folder_add", map[string]any{
		"storage": "shared", "paths": []string{"/volume1/photos"},
	})
	if added["storage"] != "shared" {
		t.Errorf("folder_add = %v, want shared", added)
	}
	if body := s.LastPhotoBody("folder/add"); !strings.Contains(body, `"/volume1/photos"`) {
		t.Errorf("folder_add body = %s, want the path", body)
	}
	removed := callToolJSONArgs(t, cs, "ugreen_photos_folder_remove", map[string]any{
		"storage": "shared", "paths": []string{"/volume1/photos"},
	})
	if removed["storage"] != "shared" {
		t.Errorf("folder_remove = %v, want shared", removed)
	}
	defaulted := callToolJSONArgs(t, cs, "ugreen_photos_folder_default", map[string]any{"path": "/home/agent/Photos"})
	if defaulted["default"] != true {
		t.Errorf("folder_default = %v, want default true", defaulted)
	}

	// Settings and readiness.
	settings := callToolJSONArgs(t, cs, "ugreen_photos_settings", map[string]any{})
	if general, _ := settings["general"].(map[string]any); general["allow_user_share"] != float64(1) {
		t.Errorf("settings = %v, want the general settings", settings)
	}
	status := callToolJSONArgs(t, cs, "ugreen_photos_status", map[string]any{})
	if status["personal_folder_status"] != float64(1) {
		t.Errorf("status = %v, want both ranges ready", status)
	}

	// Reindex: start, then Wait over the folder settings.
	s.SetPhotoReindexPolls(1, 1)
	reindex := callToolJSONArgs(t, cs, "ugreen_photos_reindex", map[string]any{"storage": "personal"})
	if reindex["finished"] != true || reindex["task_id"] != "photos-reindex-1" {
		t.Errorf("reindex = %v, want finished photos-reindex-1", reindex)
	}
	if body := s.LastPhotoBody("folder/reindex"); !strings.Contains(body, `"reindex":true`) {
		t.Errorf("reindex body = %s, want reindex true", body)
	}

	// Cancel an in-flight scan.
	canceled := callToolJSONArgs(t, cs, "ugreen_photos_reindex_cancel", map[string]any{"storage": "personal"})
	if canceled["canceled"] != true {
		t.Errorf("reindex_cancel = %v, want canceled", canceled)
	}
	if body := s.LastPhotoBody("folder/reindex"); !strings.Contains(body, `"reindex":false`) {
		t.Errorf("reindex_cancel body = %s, want reindex false", body)
	}
}
