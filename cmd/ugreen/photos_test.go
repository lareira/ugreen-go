package main

// Photos CLI-command tests (issue #24), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They drive the CLI
// through run() and assert external behavior: exit codes, text and -o json
// output, --dry-run previews, album CRUD, the folder range, and the
// thumbnail-regeneration task's Wait.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

func photosArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestPhotosTimeline(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "timeline"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("photos timeline exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"beach.jpg", "sunset.jpg", "/home/agent/Photos/beach.jpg", "2 photos"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestPhotosTimelineJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "photos", "timeline", "--storage", "shared"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("photos timeline -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Pictures []struct {
			PictureID int    `json:"picture_id"`
			FileName  string `json:"file_name"`
		} `json:"pictures"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Total != 2 || len(got.Pictures) != 2 || got.Pictures[1].FileName != "sunset.jpg" {
		t.Errorf("timeline = %+v, want two pictures", got)
	}
	if q := s.LastPhotoQuery("timeline"); q != nil {
		t.Errorf("unexpected query %v", q)
	}
}

func TestPhotosTimelineDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "photos", "timeline"}, photosArgs(s)...)...)
	if code == 0 {
		t.Fatal("photos timeline --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}

func TestPhotosTimelineBadStorage(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"photos", "timeline", "--storage", "cloud"}, photosArgs(s)...)...)
	if code == 0 {
		t.Fatal("photos timeline --storage cloud exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "unknown storage type") {
		t.Errorf("stderr = %q, want the storage validation", stderr)
	}
}

func TestPhotosAlbums(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "albums"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("photos albums exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "album-1\tFavorites\t2 photos") {
		t.Errorf("stdout = %q, want the default album", stdout)
	}
}

func TestPhotosAlbumCRUD(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "album", "create", "Trip"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("album create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created album Trip (album-2)") {
		t.Fatalf("stdout = %q, want the created album", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"photos", "album", "get", "album-2"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("album get exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "name: Trip") {
		t.Errorf("stdout = %q, want the album name", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"photos", "album", "rename", "album-2", "Holiday"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("album rename exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "renamed album album-2 to Holiday") {
		t.Errorf("stdout = %q, want the rename confirmation", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"photos", "album", "delete", "album-2"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("album delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted 1 albums") {
		t.Errorf("stdout = %q, want the delete confirmation", stdout)
	}
}

func TestPhotosAlbumCreateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "-o", "json", "photos", "album", "create", "Trip"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("album create --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Method string         `json:"method"`
		Path   string         `json:"path"`
		Body   map[string]any `json:"body"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Method != "POST" || got.Path != "/v5/photo/album/create" || got.Body["album_name"] != "Trip" {
		t.Errorf("preview = %+v, want the create request", got)
	}
	if s.PhotoRequestCount("album/create") != 0 {
		t.Error("dry-run sent the create request")
	}
}

func TestPhotosFolders(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "folders"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("photos folders exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"/home/agent/Photos", "completed", "(default)", "reindex completed (100%)"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestPhotosFolderAddRemove(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "folder", "add", "/volume1/photos", "--storage", "shared"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("folder add exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "added 1 folders to shared") {
		t.Errorf("stdout = %q, want the add confirmation", stdout)
	}
	if body := s.LastPhotoBody("folder/add"); !strings.Contains(body, `"/volume1/photos"`) {
		t.Errorf("add body = %s, want the path", body)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"photos", "folder", "remove", "/volume1/photos", "--storage", "shared"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("folder remove exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "removed 1 folders from shared") {
		t.Errorf("stdout = %q, want the remove confirmation", stdout)
	}
}

func TestPhotosFolderAddDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "-o", "json", "photos", "folder", "add", "/volume1/photos"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("folder add --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Body struct {
			StorageType int      `json:"storage_type"`
			FolderPaths []string `json:"folder_paths"`
		} `json:"body"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Body.StorageType != 1 || len(got.Body.FolderPaths) != 1 {
		t.Errorf("preview = %+v, want personal with the path", got)
	}
	if s.PhotoRequestCount("folder/add") != 0 {
		t.Error("dry-run sent the add request")
	}
}

func TestPhotosSettings(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "settings"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("photos settings exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"app: Photos", "allow_user_share: 1", "show_folder_view: 1"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestPhotosStatus(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "status"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("photos status exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "personal folders: 1") || !strings.Contains(stdout, "shared folders: 1") {
		t.Errorf("stdout = %q, want both ranges ready", stdout)
	}
}

func TestPhotosReindexWaits(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)
	s.SetPhotoReindexPolls(1, 1)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "reindex"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("photos reindex exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "rescanned personal photos (100%)") {
		t.Errorf("stdout = %q, want the reindex confirmation", stdout)
	}
	if body := s.LastPhotoBody("folder/reindex"); !strings.Contains(body, `"reindex":true`) {
		t.Errorf("reindex body = %s, want reindex true", body)
	}
}

func TestPhotosReindexDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "-o", "json", "photos", "reindex", "--storage", "shared"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("reindex --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Body map[string]any `json:"body"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Body["storage_type"] != float64(2) || got.Body["reindex"] != true {
		t.Errorf("preview = %+v, want shared reindex true", got.Body)
	}
	if s.PhotoRequestCount("folder/reindex") != 0 {
		t.Error("dry-run sent the reindex request")
	}
}

func TestPhotosTimelineNodes(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "nodes"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("photos nodes exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "2026-12-15\t2 photos") {
		t.Errorf("stdout = %q, want the timeline marker", stdout)
	}
}

func TestPhotosBrowse(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "browse"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("photos browse exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"Photos/", "beach.jpg", "sunset.jpg"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestPhotosTree(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "tree"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("photos tree exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "/home/agent/Photos") {
		t.Errorf("stdout = %q, want the folder tree", stdout)
	}
}

func TestPhotosPicture(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "picture", "2"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("photos picture exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"id: 2", "name: sunset.jpg", "dimensions: 1920x1080"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestPhotosAlbumAdd(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "album", "add", "album-1", "1", "2"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("album add exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "added 2 pictures to album album-1") {
		t.Errorf("stdout = %q, want the add confirmation", stdout)
	}
	body := s.LastPhotoBody("album/item/add")
	if !strings.Contains(body, `"picture_ids":[1,2]`) || !strings.Contains(body, `"album_uuids":["album-1"]`) {
		t.Errorf("add body = %s, want the pictures and album", body)
	}
}

func TestPhotosReindexCancel(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"photos", "reindex", "--cancel"}, photosArgs(s)...)...)
	if code != 0 {
		t.Fatalf("reindex --cancel exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "canceled the personal photo scan") {
		t.Errorf("stdout = %q, want the cancel confirmation", stdout)
	}
	if body := s.LastPhotoBody("folder/reindex"); !strings.Contains(body, `"reindex":false`) {
		t.Errorf("cancel body = %s, want reindex false", body)
	}
}
