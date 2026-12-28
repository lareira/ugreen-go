package theater_test

// Theater tests (issue #25), run against the mock UGOS server — the single
// test seam of the SDK (docs/testing.md). They assert the decoded shapes of
// the Theater app's endpoints, media-library CRUD, the scan task's Wait,
// collection and recently-played operations, and validation before requests.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/theater"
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

func TestRequiresAuth(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)

	_, err := theater.Libraries(context.Background(), c)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeTokenEmpty {
		t.Fatalf("Libraries without a session = %v, want UGOS 1010 token empty", err)
	}
}

func TestLibraries(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	libs, err := theater.Libraries(context.Background(), c)
	if err != nil {
		t.Fatalf("Libraries: %v", err)
	}
	if len(libs) != 1 || libs[0].Name != "Movies" || libs[0].ID != 1 {
		t.Fatalf("libraries = %+v, want Movies", libs)
	}
	if libs[0].ScanStatus != theater.ScanFinished || libs[0].ContentNum != 3 {
		t.Errorf("library = %+v, want finished with three videos", libs[0])
	}
}

func TestLibrary(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	detail, err := theater.Library(context.Background(), c, 1)
	if err != nil {
		t.Fatalf("Library: %v", err)
	}
	if detail.Library.ID != 1 || detail.Library.Name != "Movies" {
		t.Errorf("detail = %+v, want Movies", detail.Library)
	}
	if len(detail.Permissions) != 2 || detail.Permissions[0].UID != 1000 {
		t.Errorf("permissions = %+v, want two users", detail.Permissions)
	}
}

func TestLibraryCRUD(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	created, err := theater.CreateLibrary(context.Background(), c, theater.LibraryCreateRequest{
		Name: "Shows", Language: "en-US", Folders: []string{"/volume1/media/shows"},
	})
	if err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	if created.ID != 2 {
		t.Fatalf("created id = %d, want 2", created.ID)
	}
	if body := s.LastTheaterBody("media_lib_create"); !strings.Contains(body, `"media_name":"Shows"`) {
		t.Errorf("create body = %s, want the name", body)
	}

	renamed, err := theater.RenameLibrary(context.Background(), c, 2, "Series")
	if err != nil {
		t.Fatalf("RenameLibrary: %v", err)
	}
	if renamed.InvalidPaths != nil {
		t.Errorf("rename result = %+v", renamed)
	}
	detail, err := theater.Library(context.Background(), c, 2)
	if err != nil {
		t.Fatalf("Library after rename: %v", err)
	}
	if detail.Library.Name != "Series" {
		t.Errorf("name = %q, want Series", detail.Library.Name)
	}

	if err := theater.SortLibraries(context.Background(), c, []int{2, 1}); err != nil {
		t.Fatalf("SortLibraries: %v", err)
	}
	if err := theater.DeleteLibrary(context.Background(), c, 2); err != nil {
		t.Fatalf("DeleteLibrary: %v", err)
	}
	if n := s.TheaterLibraryCount(); n != 1 {
		t.Errorf("library count = %d, want 1", n)
	}
}

func TestLibraryBodyPreservesFields(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if _, err := theater.ModifyLibrary(context.Background(), c, theater.LibraryCreateRequest{
		ID: 1, Name: "Movies", Language: "en-US", Folders: []string{"/volume1/media/movies"},
		CustomCover: "/cover.jpg", ScanNotUseAI: true, TVRuleID: 7,
	}); err != nil {
		t.Fatalf("ModifyLibrary: %v", err)
	}
	body := s.LastTheaterBody("media_lib_modify")
	for _, want := range []string{`"custom_cover":"/cover.jpg"`, `"scan_not_use_ai":true`, `"tv_rule_id":7`} {
		if !strings.Contains(body, want) {
			t.Errorf("modify body = %s, missing %s", body, want)
		}
	}
	if _, err := theater.RenameLibraryBody(1, "  "); err == nil {
		t.Error("RenameLibraryBody with an empty name = nil, want a validation error")
	}
}

func TestLibraryValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := theater.CreateLibrary(context.Background(), c, theater.LibraryCreateRequest{Name: "", Language: "en-US", Folders: []string{"/x"}})
	var verr *validate.Error
	if !errors.As(err, &verr) {
		t.Fatalf("CreateLibrary without a name = %v, want a validation error", err)
	}
	_, err = theater.CreateLibrary(context.Background(), c, theater.LibraryCreateRequest{Name: "X", Language: "en-US"})
	if !errors.As(err, &verr) || !strings.Contains(verr.Error(), "media_lib_folder_arr") {
		t.Fatalf("CreateLibrary without folders = %v, want a folder validation error", err)
	}
	if _, err := theater.Library(context.Background(), c, 0); !errors.As(err, &verr) {
		t.Errorf("Library(0) = %v, want a validation error", err)
	}
}

func TestScanStatusesAndScanTask(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	entries, err := theater.ScanStatuses(context.Background(), c, false)
	if err != nil {
		t.Fatalf("ScanStatuses: %v", err)
	}
	if len(entries) != 1 || entries[0].ID != 1 || entries[0].Status != theater.ScanFinished {
		t.Fatalf("entries = %+v, want library 1 finished", entries)
	}

	var verr *validate.Error
	task, err := theater.Scan(context.Background(), c, theater.ScanRequest{LibraryID: 1, Type: theater.ScanAdd},
		client.WithPollInterval(10*time.Millisecond))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if _, err := task.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if got := s.LastTheaterQuery("media_lib_scan").Get("op_type"); got != "2" {
		t.Errorf("op_type = %q, want 2", got)
	}
	if got := s.LastTheaterQuery("media_lib_scan").Get("media_lib_scan_type"); got != "1" {
		t.Errorf("media_lib_scan_type = %q, want 1", got)
	}
	if _, err := theater.Scan(context.Background(), c, theater.ScanRequest{Type: 9}); !errors.As(err, &verr) {
		t.Errorf("Scan with a bad type = %v, want a validation error", err)
	}
}

func TestCheckFolders(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := theater.CheckFolders(context.Background(), c, "/volume1/media/movies", 0); err != nil {
		t.Fatalf("CheckFolders: %v", err)
	}
	if got := s.LastTheaterQuery("media_lib_dir_valid_check").Get("media_lib_folder_arr"); got != "/volume1/media/movies" {
		t.Errorf("folder query = %q, want the path", got)
	}
}

func TestUsersAndPermissions(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	users, err := theater.Users(context.Background(), c)
	if err != nil {
		t.Fatalf("Users: %v", err)
	}
	if len(users) != 3 || users[1].Username != "agent" {
		t.Fatalf("users = %+v", users)
	}
	if err := theater.InitUserPermissions(context.Background(), c, []int{1008}); err != nil {
		t.Fatalf("InitUserPermissions: %v", err)
	}
	if err := theater.ModifyUserPermissions(context.Background(), c, 1008, []theater.UserPermission{{LibraryID: 1, CanView: true}}); err != nil {
		t.Fatalf("ModifyUserPermissions: %v", err)
	}
	perms, err := theater.UserPermissions(context.Background(), c, 1008)
	if err != nil {
		t.Fatalf("UserPermissions: %v", err)
	}
	if len(perms) != 1 || !perms[0].CanView {
		t.Errorf("perms = %+v, want one visible library", perms)
	}
}

func TestPreferencesAndDataSources(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	prefs, err := theater.Preferences(context.Background(), c)
	if err != nil {
		t.Fatalf("Preferences: %v", err)
	}
	if prefs.Card.DisplayRating != 1 {
		t.Errorf("preferences = %+v", prefs)
	}
	card := prefs.Card
	card.DisplayResolution = 0
	if err := theater.SetCard(context.Background(), c, card); err != nil {
		t.Fatalf("SetCard: %v", err)
	}
	prefs, _ = theater.Preferences(context.Background(), c)
	if prefs.Card.DisplayResolution != 0 {
		t.Errorf("card = %+v, want the changed resolution", prefs.Card)
	}

	cfg, err := theater.DataSourceConfig(context.Background(), c)
	if err != nil {
		t.Fatalf("DataSourceConfig: %v", err)
	}
	if cfg.DeviceCountry != "es" || cfg.VideoConfig.ID != 1 {
		t.Errorf("config = %+v", cfg)
	}
	if err := theater.SetDataSourceConfig(context.Background(), c, map[string]any{"video_config": map[string]any{"douban_recognize": true}}); err != nil {
		t.Fatalf("SetDataSourceConfig: %v", err)
	}
	if err := theater.SetTMDB(context.Background(), c, "secret"); err != nil {
		t.Fatalf("SetTMDB: %v", err)
	}
	tmdb, err := theater.TMDB(context.Background(), c)
	if err != nil || tmdb.APISecretKey != "secret" {
		t.Errorf("TMDB = %+v, %v", tmdb, err)
	}
	if err := theater.SetHost(context.Background(), c, "metadata.example"); err != nil {
		t.Fatalf("SetHost: %v", err)
	}
	host, _ := theater.Host(context.Background(), c)
	if host.Host != "metadata.example" {
		t.Errorf("host = %+v", host)
	}
	skipper, err := theater.SkipperStatus(context.Background(), c)
	if err != nil || skipper.Progress != 1 {
		t.Errorf("skipper = %+v, %v", skipper, err)
	}
}

func TestVideosAndRecently(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	videos, err := theater.Videos(context.Background(), c, theater.VideoOptions{LibraryID: 1, PageSize: 2})
	if err != nil {
		t.Fatalf("Videos: %v", err)
	}
	if videos.Total != 3 || len(videos.Videos) != 2 || videos.IsLastPage {
		t.Fatalf("videos = %+v, want page one of three", videos)
	}
	if got := s.LastTheaterQuery("all").Get("media_lib_set_id"); got != "1" {
		t.Errorf("library query = %q, want 1", got)
	}

	played, err := theater.RecentlyPlayed(context.Background(), c, 1, 200)
	if err != nil || len(played.Videos) != 1 || played.Videos[0].Name != "Arrival" {
		t.Fatalf("RecentlyPlayed = %+v, %v", played, err)
	}
	updated, err := theater.RecentlyUpdated(context.Background(), c, 0, 0)
	if err != nil || len(updated.Videos) != 1 || updated.Videos[0].Name != "Dune" {
		t.Fatalf("RecentlyUpdated = %+v, %v", updated, err)
	}
	if err := theater.MarkPlayed(context.Background(), c, map[string]any{"media_lib_set_id": 1}); err != nil {
		t.Fatalf("MarkPlayed: %v", err)
	}
	if err := theater.DeleteRecentlyPlayed(context.Background(), c, 1, []int{1}); err != nil {
		t.Fatalf("DeleteRecentlyPlayed: %v", err)
	}
}

// TestCollectionsRequiresLibrary covers issue #87: a zero library id is
// rejected by the NAS with 1300 (misleading "no permission", even for an
// admin), so it is validated before any request is sent.
func TestCollectionsRequiresLibrary(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	_, err := theater.Collections(context.Background(), c, 0, 1, "")
	if err == nil {
		t.Fatal("Collections: nil error, want *validate.Error")
	}
	var valErr *validate.Error
	if !errors.As(err, &valErr) {
		t.Fatalf("Collections error = %v, want *validate.Error", err)
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("request count = %d, want %d (validation sends nothing)", got, before)
	}
}

func TestCollections(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	list, err := theater.Collections(context.Background(), c, 1, 1, "")
	if err != nil {
		t.Fatalf("Collections: %v", err)
	}
	if len(list.Collections) != 1 || list.Collections[0].Name != "Favorites" {
		t.Fatalf("collections = %+v", list)
	}

	created, err := theater.CreateCollection(context.Background(), c, 1, "Sci-Fi")
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	if created.ID != 11 || created.Name != "Sci-Fi" {
		t.Errorf("created = %+v, want Sci-Fi", created)
	}
	if err := theater.RenameCollection(context.Background(), c, 11, 1, "Space"); err != nil {
		t.Fatalf("RenameCollection: %v", err)
	}
	if err := theater.AddToCollection(context.Background(), c, 1, 11, 101); err != nil {
		t.Fatalf("AddToCollection: %v", err)
	}
	if err := theater.AddCategoriesToCollection(context.Background(), c, 1, 11, []int{101, 102}); err != nil {
		t.Fatalf("AddCategoriesToCollection: %v", err)
	}
	if err := theater.RemoveFromCollection(context.Background(), c, 1, 11, 101); err != nil {
		t.Fatalf("RemoveFromCollection: %v", err)
	}
	if _, err := theater.CollectionContent(context.Background(), c, 11, 1, 0, 0); err != nil {
		t.Fatalf("CollectionContent: %v", err)
	}
	if err := theater.DeleteCollection(context.Background(), c, 11, 1); err != nil {
		t.Fatalf("DeleteCollection: %v", err)
	}
	if n := s.TheaterCollectionCount(); n != 1 {
		t.Errorf("collection count = %d, want 1", n)
	}
	if err := theater.EmptyCollections(context.Background(), c); err != nil {
		t.Fatalf("EmptyCollections: %v", err)
	}
	if n := s.TheaterCollectionCount(); n != 0 {
		t.Errorf("collection count after empty = %d, want 0", n)
	}
}

func TestCollectionValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	var verr *validate.Error
	if _, err := theater.CreateCollection(context.Background(), c, 0, "X"); !errors.As(err, &verr) {
		t.Errorf("CreateCollection(library 0) = %v, want a validation error", err)
	}
	if err := theater.RenameCollection(context.Background(), c, 1, 0, "X"); !errors.As(err, &verr) {
		t.Errorf("RenameCollection(library 0) = %v, want a validation error", err)
	}
	if err := theater.DeleteCollection(context.Background(), c, 1, 0); !errors.As(err, &verr) {
		t.Errorf("DeleteCollection(library 0) = %v, want a validation error", err)
	}
	if err := theater.AddCategoriesToCollection(context.Background(), c, 1, 1, []int{0}); !errors.As(err, &verr) {
		t.Errorf("AddCategoriesToCollection with id 0 = %v, want a validation error", err)
	}
	if err := theater.DeleteRecentlyPlayed(context.Background(), c, 1, []int{0}); !errors.As(err, &verr) {
		t.Errorf("DeleteRecentlyPlayed with id 0 = %v, want a validation error", err)
	}
	if err := theater.ModifyUserPermissions(context.Background(), c, 1008, []theater.UserPermission{{LibraryID: 0}}); !errors.As(err, &verr) {
		t.Errorf("ModifyUserPermissions with library 0 = %v, want a validation error", err)
	}
}

func TestSearch(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	result, err := theater.Search(context.Background(), c, "ar", 0, 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	var verr *validate.Error
	if len(result.Movies.Videos) != 3 || len(result.Collections.Collections) != 1 {
		t.Errorf("search = %+v", result)
	}
	if _, err := theater.Search(context.Background(), c, "  ", 0, 0); !errors.As(err, &verr) {
		t.Errorf("Search with an empty keyword = %v, want a validation error", err)
	}
}
