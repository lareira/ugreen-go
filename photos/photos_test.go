package photos_test

// Photos tests (issue #24), run against the mock UGOS server — the single
// test seam of the SDK (docs/testing.md). They assert the decoded shapes of
// the Photos app's v5 endpoints, the album and folder writes, the
// thumbnail-regeneration task handle's Wait over the folder settings, and
// validation before requests.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/photos"
	"github.com/lareira/ugreen-go/validate"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

func newTestClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return c
}

func loggedInClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	return c
}

func TestPhotosRequiresAuth(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)

	_, err := photos.General(context.Background(), c)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeTokenEmpty {
		t.Fatalf("General without a session = %v, want UGOS 1010 token empty", err)
	}
}

func TestGeneral(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	settings, err := photos.General(context.Background(), c)
	if err != nil {
		t.Fatalf("General: %v", err)
	}
	if settings.AllowUserShare != 1 || settings.ShowFolderView != 1 || settings.DupOpt != 0 {
		t.Errorf("settings = %+v, want the captured general settings", settings)
	}
}

func TestAppStatus(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	app, err := photos.AppStatus(context.Background(), c, photos.AppID)
	if err != nil {
		t.Fatalf("AppStatus: %v", err)
	}
	if app.Name != "Photos" || app.Status != 3 {
		t.Errorf("app = %+v, want Photos running", app)
	}
}

func TestFolders(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	settings, err := photos.Folders(context.Background(), c, photos.StoragePersonal)
	if err != nil {
		t.Fatalf("Folders: %v", err)
	}
	if settings.DefaultFolderPath != "/home/agent/Photos" || len(settings.Folders) != 1 {
		t.Fatalf("folders = %+v, want the default personal folder", settings)
	}
	if settings.Folders[0].ScanStatus != photos.ScanCompleted {
		t.Errorf("scan status = %v, want completed", settings.Folders[0].ScanStatus)
	}
	if got := s.LastPhotoQuery("setting/folder").Get("storage_type"); got != "1" {
		t.Errorf("storage_type query = %q, want 1", got)
	}
}

func TestFoldersValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := photos.Folders(context.Background(), c, 9)
	if err == nil {
		t.Fatal("Folders with storage 9: want validation error")
	}
	var ve *validate.Error
	if !errors.As(err, &ve) {
		t.Fatalf("error = %v, want *validate.Error", err)
	}
	if got := s.PhotoRequestCount("folders"); got != 0 {
		t.Errorf("folder requests = %d, want 0 before validation", got)
	}
}

func TestFolderStatus(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	status, err := photos.FolderStatus(context.Background(), c)
	if err != nil {
		t.Fatalf("FolderStatus: %v", err)
	}
	if status.PersonalFolderStatus != 1 || status.SharedFolderStatus != 1 {
		t.Errorf("status = %+v, want both ranges ready", status)
	}
}

func TestAddAndRemoveFolders(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	added, err := photos.AddFolders(context.Background(), c, photos.StorageShared, []string{"  /volume1/photos  ", ""})
	if err != nil {
		t.Fatalf("AddFolders: %v", err)
	}
	if added.MergedList == nil {
		t.Errorf("merged list = %v, want an empty (non-nil) list", added.MergedList)
	}
	var body struct {
		StorageType int      `json:"storage_type"`
		FolderPaths []string `json:"folder_paths"`
	}
	if err := json.Unmarshal([]byte(s.LastPhotoBody("folder/add")), &body); err != nil {
		t.Fatalf("last add body: %v", err)
	}
	if body.StorageType != 2 || len(body.FolderPaths) != 1 || body.FolderPaths[0] != "/volume1/photos" {
		t.Errorf("add body = %+v, want the trimmed path and shared storage", body)
	}

	shared, err := photos.Folders(context.Background(), c, photos.StorageShared)
	if err != nil {
		t.Fatalf("Folders after add: %v", err)
	}
	if len(shared.Folders) != 1 || shared.Folders[0].FolderPath != "/volume1/photos" {
		t.Errorf("shared folders = %+v, want the added path", shared.Folders)
	}

	if err := photos.RemoveFolders(context.Background(), c, photos.StorageShared, []string{"/volume1/photos"}); err != nil {
		t.Fatalf("RemoveFolders: %v", err)
	}
	shared, err = photos.Folders(context.Background(), c, photos.StorageShared)
	if err != nil {
		t.Fatalf("Folders after remove: %v", err)
	}
	if len(shared.Folders) != 0 {
		t.Errorf("shared folders = %+v, want none", shared.Folders)
	}
}

func TestAddFoldersRequiresPaths(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := photos.AddFolders(context.Background(), c, photos.StoragePersonal, []string{"  ", ""})
	if err == nil {
		t.Fatal("AddFolders with no paths: want validation error")
	}
	if got := s.PhotoRequestCount("folder/add"); got != 0 {
		t.Errorf("add requests = %d, want 0 before validation", got)
	}
}

func TestSetDefaultFolder(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := photos.SetDefaultFolder(context.Background(), c, "/home/agent/Photos"); err != nil {
		t.Fatalf("SetDefaultFolder: %v", err)
	}
	body := s.LastPhotoBody("folder/default")
	if !strings.Contains(body, `"folder_path":"/home/agent/Photos"`) {
		t.Errorf("default body = %s, want the folder path", body)
	}
}

func TestFolderTree(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	nodes, err := photos.FolderTree(context.Background(), c, photos.StoragePersonal, "")
	if err != nil {
		t.Fatalf("FolderTree: %v", err)
	}
	if len(nodes) != 1 || nodes[0].Path != "/home/agent/Photos" || nodes[0].FolderID != 2 {
		t.Errorf("nodes = %+v, want the personal folder", nodes)
	}
}

func TestBrowse(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	result, err := photos.Browse(context.Background(), c, photos.StoragePersonal, "", 0, 100)
	if err != nil {
		t.Fatalf("Browse: %v", err)
	}
	if len(result.Folders) != 1 || result.Folders[0].Path != "/home/agent/Photos" {
		t.Errorf("folders = %+v, want the personal folder", result.Folders)
	}
	if len(result.Files) != 2 || result.Files[0].FileName != "beach.jpg" {
		t.Errorf("files = %+v, want two pictures", result.Files)
	}
}

func TestTimeline(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	list, err := photos.Timeline(context.Background(), c, photos.TimelineOptions{
		Storage: photos.StoragePersonal, Limit: 100,
	})
	if err != nil {
		t.Fatalf("Timeline: %v", err)
	}
	if list.Total != 2 || len(list.Pictures) != 2 {
		t.Fatalf("timeline = %+v, want two pictures", list)
	}
	if list.Pictures[0].Key() != 1 || list.Pictures[0].RealExtName != "jpg" {
		t.Errorf("picture = %+v, want id 1 jpg", list.Pictures[0])
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(s.LastPhotoBody("timeline")), &body); err != nil {
		t.Fatalf("timeline body: %v", err)
	}
	if body["limit"] != float64(100) || body["total"] != float64(1) || body["sort_by"] != float64(0) {
		t.Errorf("timeline body = %v, want limit 100, total 1, capture-time sort", body)
	}
	rangeOption, _ := body["range_option"].(map[string]any)
	if rangeOption["personal"] != float64(1) || rangeOption["share"] != float64(0) {
		t.Errorf("range option = %v, want personal only", rangeOption)
	}
}

func TestTimelineNodes(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	nodes, err := photos.TimelineNodes(context.Background(), c, photos.StoragePersonal)
	if err != nil {
		t.Fatalf("TimelineNodes: %v", err)
	}
	if len(nodes) != 1 || nodes[0].Year != 2026 || nodes[0].Total != 2 {
		t.Errorf("nodes = %+v, want the 2026-12-15 marker", nodes)
	}
}

func TestPictureInfo(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	picture, err := photos.PictureInfo(context.Background(), c, 2)
	if err != nil {
		t.Fatalf("PictureInfo: %v", err)
	}
	if picture.Key() != 2 || picture.FileName != "sunset.jpg" || picture.Width != 1920 {
		t.Errorf("picture = %+v, want sunset.jpg", picture)
	}
}

func TestAlbums(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	list, err := photos.Albums(context.Background(), c, photos.AlbumOptions{Storage: photos.StoragePersonal})
	if err != nil {
		t.Fatalf("Albums: %v", err)
	}
	if list.Total != 1 || len(list.Albums) != 1 || list.Albums[0].AlbumUUID != "album-1" {
		t.Fatalf("albums = %+v, want the default album", list)
	}
	if list.Albums[0].Cover.PictureID != 1 || list.Albums[0].Total != 2 {
		t.Errorf("album = %+v, want cover and two pictures", list.Albums[0])
	}
}

func TestAlbumCRUD(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	created, err := photos.CreateAlbum(context.Background(), c, "  Trip  ")
	if err != nil {
		t.Fatalf("CreateAlbum: %v", err)
	}
	if created.AlbumUUID == "" {
		t.Fatal("created album uuid is empty")
	}
	album, err := photos.Album(context.Background(), c, created.AlbumUUID)
	if err != nil {
		t.Fatalf("Album: %v", err)
	}
	if album.AlbumName != "Trip" || album.AlbumType != 1 {
		t.Errorf("album = %+v, want the trimmed normal album", album)
	}

	if err := photos.RenameAlbum(context.Background(), c, created.AlbumUUID, "Holiday"); err != nil {
		t.Fatalf("RenameAlbum: %v", err)
	}
	album, err = photos.Album(context.Background(), c, created.AlbumUUID)
	if err != nil {
		t.Fatalf("Album after rename: %v", err)
	}
	if album.AlbumName != "Holiday" {
		t.Errorf("album name = %q, want Holiday", album.AlbumName)
	}

	if err := photos.DeleteAlbums(context.Background(), c, []string{created.AlbumUUID}); err != nil {
		t.Fatalf("DeleteAlbums: %v", err)
	}
	if _, err := photos.Album(context.Background(), c, created.AlbumUUID); err == nil {
		t.Error("Album after delete: want a not-found error")
	}
}

func TestAlbumValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if _, err := photos.CreateAlbum(context.Background(), c, "   "); err == nil {
		t.Error("CreateAlbum blank name: want validation error")
	}
	if err := photos.RenameAlbum(context.Background(), c, "", "name"); err == nil {
		t.Error("RenameAlbum blank uuid: want validation error")
	}
	if err := photos.DeleteAlbums(context.Background(), c, nil); err == nil {
		t.Error("DeleteAlbums empty: want validation error")
	}
	if got := s.PhotoRequestCount("album/create"); got != 0 {
		t.Errorf("create requests = %d, want 0 before validation", got)
	}
}

func TestAlbumPictures(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	list, err := photos.AlbumPictures(context.Background(), c, "album-1", 0, 50)
	if err != nil {
		t.Fatalf("AlbumPictures: %v", err)
	}
	if list.Total != 2 || len(list.Pictures) != 2 {
		t.Errorf("album pictures = %+v, want two", list)
	}
}

func TestAddToAlbums(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := photos.AddToAlbums(context.Background(), c, []int{1, 2}, []string{"album-1"}); err != nil {
		t.Fatalf("AddToAlbums: %v", err)
	}
	var body struct {
		PictureIDs []int    `json:"picture_ids"`
		AlbumUUIDs []string `json:"album_uuids"`
	}
	if err := json.Unmarshal([]byte(s.LastPhotoBody("album/item/add")), &body); err != nil {
		t.Fatalf("item add body: %v", err)
	}
	if len(body.PictureIDs) != 2 || len(body.AlbumUUIDs) != 1 || body.AlbumUUIDs[0] != "album-1" {
		t.Errorf("item add body = %+v, want two pictures into album-1", body)
	}
}

func TestAddToAlbumsValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := photos.AddToAlbums(context.Background(), c, nil, []string{"album-1"}); err == nil {
		t.Error("no pictures: want validation error")
	}
	if err := photos.AddToAlbums(context.Background(), c, []int{1}, nil); err == nil {
		t.Error("no albums: want validation error")
	}
	if got := s.PhotoRequestCount("album/item/add"); got != 0 {
		t.Errorf("item add requests = %d, want 0 before validation", got)
	}
}

func TestGeneralError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetPhotoError("general", 9999, "Operation failed")

	_, err := photos.General(context.Background(), c)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != 9999 {
		t.Fatalf("General error = %v, want UGOS 9999", err)
	}
}

func TestAlbumsError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetPhotoError("albums", 9405, "")

	_, err := photos.Albums(context.Background(), c, photos.AlbumOptions{Storage: photos.StoragePersonal})
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != 9405 {
		t.Fatalf("Albums error = %v, want UGOS 9405", err)
	}
}

func TestReindexError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetPhotoError("folder/reindex", 9999, "Operation failed")

	if _, err := photos.Reindex(context.Background(), c, photos.StoragePersonal); err == nil {
		t.Fatal("Reindex error: want a UGOS error")
	}
}

func TestAppStatusValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if _, err := photos.AppStatus(context.Background(), c, "  "); err == nil {
		t.Error("AppStatus blank id: want validation error")
	}
	if got := s.PhotoRequestCount("app"); got != 0 {
		t.Errorf("app requests = %d, want 0 before validation", got)
	}
}

func TestBrowseSharedRange(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if _, err := photos.Browse(context.Background(), c, photos.StorageShared, "", 0, 10); err != nil {
		t.Fatalf("Browse: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(s.LastPhotoBody("browse")), &body); err != nil {
		t.Fatalf("browse body: %v", err)
	}
	rangeOption, _ := body["range_option"].(map[string]any)
	if rangeOption["personal"] != float64(0) || rangeOption["share"] != float64(1) {
		t.Errorf("range option = %v, want shared only", rangeOption)
	}
}

func TestReindexWaits(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetPhotoReindexPolls(1, 1)

	task, err := photos.Reindex(context.Background(), c, photos.StoragePersonal,
		client.WithPollInterval(time.Millisecond))
	if err != nil {
		t.Fatalf("Reindex: %v", err)
	}
	if task.ID() != "photos-reindex-1" {
		t.Errorf("task id = %q, want photos-reindex-1", task.ID())
	}
	if _, err := task.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if got := s.PhotoRequestCount("folder/reindex"); got != 1 {
		t.Errorf("reindex requests = %d, want 1", got)
	}
	body := s.LastPhotoBody("folder/reindex")
	if !strings.Contains(body, `"reindex":true`) || !strings.Contains(body, `"storage_type":1`) {
		t.Errorf("reindex body = %s, want storage_type 1 and reindex true", body)
	}
	settings, err := photos.Folders(context.Background(), c, photos.StoragePersonal)
	if err != nil {
		t.Fatalf("Folders after reindex: %v", err)
	}
	if settings.ReindexStatus != photos.ScanCompleted || settings.ReindexProgress != 100 {
		t.Errorf("reindex state = %v/%d, want completed/100", settings.ReindexStatus, settings.ReindexProgress)
	}
}

func TestReindexCompletesImmediately(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	task, err := photos.Reindex(context.Background(), c, photos.StorageShared,
		client.WithPollInterval(time.Millisecond))
	if err != nil {
		t.Fatalf("Reindex: %v", err)
	}
	if _, err := task.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
}

func TestReindexValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if _, err := photos.Reindex(context.Background(), c, 9); err == nil {
		t.Error("Reindex storage 9: want validation error")
	}
	if got := s.PhotoRequestCount("folder/reindex"); got != 0 {
		t.Errorf("reindex requests = %d, want 0 before validation", got)
	}
}

func TestCancelReindex(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := photos.CancelReindex(context.Background(), c, photos.StoragePersonal); err != nil {
		t.Fatalf("CancelReindex: %v", err)
	}
	body := s.LastPhotoBody("folder/reindex")
	if !strings.Contains(body, `"reindex":false`) {
		t.Errorf("cancel body = %s, want reindex false", body)
	}
}

func TestTimelineSortValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if _, err := photos.Timeline(context.Background(), c, photos.TimelineOptions{
		Storage: photos.StoragePersonal, SortBy: 9,
	}); err == nil {
		t.Error("Timeline sort_by 9: want validation error")
	}
	if _, err := photos.Timeline(context.Background(), c, photos.TimelineOptions{
		Storage: photos.StoragePersonal, SortOrder: 9,
	}); err == nil {
		t.Error("Timeline sort_order 9: want validation error")
	}
	if got := s.PhotoRequestCount("timeline"); got != 0 {
		t.Errorf("timeline requests = %d, want 0 before validation", got)
	}
}

func TestMockRejectsWrongPhotoPathsAndMethods(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	var ugosErr *client.Error
	if err := c.Post(context.Background(), "/v5/album/list", map[string]any{}, nil); !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeNotFound {
		t.Errorf("missing /photo/ segment = %v, want UGOS 404", err)
	}
	if err := c.Get(context.Background(), "/v5/photo/album/list", nil, nil); !errors.As(err, &ugosErr) || ugosErr.Code != 405 {
		t.Errorf("GET album/list = %v, want UGOS 405", err)
	}
}
