package snapshots_test

// Filesystem-snapshots-domain tests (issue #22), run against the mock UGOS
// server — the single test seam of the SDK (docs/testing.md). They assert
// the decoded shapes of the snapshot app's REST-shaped endpoints, the
// mandatory paging parameters, the body-carrying DELETE, validation before
// requests, and the error paths.

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/snapshots"
	"github.com/lareira/ugreen-go/validate"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

// newTestClient builds a client pointed at the mock, mirroring the CLI and
// MCP test setup.
func newTestClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return c
}

// loggedInClient returns a client with a session on the mock.
func loggedInClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	return c
}

func TestFolders(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	shares, err := snapshots.Folders(context.Background(), c, snapshots.FolderShare)
	if err != nil {
		t.Fatalf("Folders(share): %v", err)
	}
	if len(shares) != 2 {
		t.Fatalf("len(shares) = %d, want 2", len(shares))
	}
	sort.Slice(shares, func(i, j int) bool { return shares[i].ID < shares[j].ID })
	if shares[0].ID != 7 || shares[0].FolderName != "media" || shares[0].SnapshotNumber != 2 {
		t.Errorf("media = %+v, want id 7 with two snapshots", shares[0])
	}
	if shares[0].Type != snapshots.FolderShare {
		t.Errorf("media type = %q, want share", shares[0].Type)
	}
	if !shares[0].AllowOperations || shares[0].LatestSnapshotTimestamp != 1792357980 {
		t.Errorf("media flags = %+v, want operations allowed and latest set", shares[0])
	}

	homes, err := snapshots.Folders(context.Background(), c, snapshots.FolderHome)
	if err != nil {
		t.Fatalf("Folders(home): %v", err)
	}
	if len(homes) != 1 || homes[0].FolderName != "alice" || homes[0].Type != snapshots.FolderHome {
		t.Errorf("homes = %+v, want alice home", homes)
	}

	// The listing requires both paging parameters, as the real NAS does.
	q := s.LastSnapshotQuery("folders/share")
	if q.Get("page_number") != "1" || q.Get("page_size") != "500" {
		t.Errorf("folder query = %v, want page_number/page_size", q)
	}
}

// TestFoldersNotFoundHint covers issue #86: a NAS without a
// snapshot-capable volume answers 404 on the folder endpoints, and the
// error names the prerequisite while staying a *client.NotFoundError.
func TestFoldersNotFoundHint(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetSnapshotError("folders/home", client.CodeNotFound, "Not Found")

	_, err := snapshots.Folders(context.Background(), c, snapshots.FolderHome)
	if err == nil {
		t.Fatal("Folders: nil error, want a not-found hint")
	}
	var nf *client.NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("Folders error = %v, want *client.NotFoundError", err)
	}
	if !strings.Contains(err.Error(), "snapshot-capable volume") {
		t.Errorf("Folders error = %v, want the snapshot-capable volume prerequisite", err)
	}
}

// TestListNotFoundHint covers the listing path of issue #86.
func TestListNotFoundHint(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetSnapshotError("list", client.CodeNotFound, "Not Found")

	_, err := snapshots.List(context.Background(), c, 1, snapshots.FolderHome)
	if err == nil {
		t.Fatal("List: nil error, want a not-found hint")
	}
	var nf *client.NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("List error = %v, want *client.NotFoundError", err)
	}
	if !strings.Contains(err.Error(), "snapshot-capable volume") {
		t.Errorf("List error = %v, want the snapshot-capable volume prerequisite", err)
	}
}

func TestAllFolders(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	all, err := snapshots.AllFolders(context.Background(), c)
	if err != nil {
		t.Fatalf("AllFolders: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("len(all) = %d, want 3 (one home, two shares)", len(all))
	}
	if all[0].Type != snapshots.FolderHome || all[0].FolderName != "alice" {
		t.Errorf("first folder = %+v, want the home directory first", all[0])
	}
	if all[1].Type != snapshots.FolderShare || all[2].Type != snapshots.FolderShare {
		t.Errorf("folders = %+v, want the shares after the homes", all)
	}
}

func TestFindFolder(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	media, err := snapshots.FindFolder(context.Background(), c, "media")
	if err != nil {
		t.Fatalf("FindFolder(media): %v", err)
	}
	if media.ID != 7 || media.Type != snapshots.FolderShare {
		t.Errorf("media = %+v, want share id 7", media)
	}

	alice, err := snapshots.FindFolder(context.Background(), c, "alice")
	if err != nil {
		t.Fatalf("FindFolder(alice): %v", err)
	}
	if alice.ID != 1 || alice.Type != snapshots.FolderHome {
		t.Errorf("alice = %+v, want home id 1", alice)
	}

	if _, err := snapshots.FindFolder(context.Background(), c, "missing"); err == nil {
		t.Fatal("FindFolder(missing): nil error, want not found")
	}
}

func TestFindFolderValidatesName(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	_, err := snapshots.FindFolder(context.Background(), c, "  ")
	if err == nil {
		t.Fatal("FindFolder(empty): nil error, want validation error")
	}
	var ve *validate.Error
	if !errors.As(err, &ve) {
		t.Fatalf("FindFolder(empty) error = %T %v, want *validate.Error", err, err)
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before the request)", got, before)
	}
}

func TestList(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	list, err := snapshots.List(context.Background(), c, 7, snapshots.FolderShare)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if list.Total != 2 || len(list.List) != 2 {
		t.Fatalf("list = %+v, want two snapshots", list)
	}
	if list.FolderID != 7 || list.FolderName != "media" {
		t.Errorf("list folder = %d %q, want 7 media", list.FolderID, list.FolderName)
	}
	sort.Slice(list.List, func(i, j int) bool { return list.List[i].ID < list.List[j].ID })
	if list.List[0].ID != 101 || list.List[0].Desc != "before-upgrade" || list.List[0].IsLocked {
		t.Errorf("first snapshot = %+v, want id 101 unlocked", list.List[0])
	}
	if !list.List[1].IsLocked || list.List[1].Desc != "keep" {
		t.Errorf("second snapshot = %+v, want locked keep", list.List[1])
	}
	if list.List[0].FolderType != snapshots.FolderShare || list.List[0].FolderName != "media" {
		t.Errorf("snapshot folder = %q %q, want share media", list.List[0].FolderType, list.List[0].FolderName)
	}
	if !list.List[0].Accessible || list.List[0].AbsPath == "" {
		t.Errorf("snapshot = %+v, want accessible with a path", list.List[0])
	}

	q := s.LastSnapshotQuery("list")
	if q.Get("folder_id") != "7" || q.Get("folder_type") != "share" || q.Get("page_number") != "1" || q.Get("page_size") != "500" {
		t.Errorf("list query = %v, want folder_id/folder_type/page_number/page_size", q)
	}
}

func TestListValidatesFolder(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	cases := []struct {
		name     string
		folderID int
		kind     snapshots.FolderType
	}{
		{"zero id", 0, snapshots.FolderShare},
		{"unknown type", 7, snapshots.FolderType("volume")},
	}
	for _, tc := range cases {
		before := s.RequestCount()
		_, err := snapshots.List(context.Background(), c, tc.folderID, tc.kind)
		if err == nil {
			t.Fatalf("%s: nil error, want validation error", tc.name)
		}
		var ve *validate.Error
		if !errors.As(err, &ve) {
			t.Errorf("%s error = %T %v, want *validate.Error", tc.name, err, err)
		}
		if got := s.RequestCount(); got != before {
			t.Errorf("%s: requests = %d, want %d", tc.name, got, before)
		}
	}
}

func TestCreate(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := snapshots.Create(context.Background(), c, 7, snapshots.FolderShare, "before-upgrade", true); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got := s.SnapshotCountFor("create"); got != 1 {
		t.Errorf("create calls = %d, want 1", got)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw["folder_id"] != float64(7) || raw["folder_type"] != "share" {
		t.Errorf("create body = %v, want folder 7 share", raw)
	}
	if raw["desc"] != "before-upgrade" || raw["is_locked"] != true {
		t.Errorf("create body = %v, want desc/lock", raw)
	}

	list, err := snapshots.List(context.Background(), c, 7, snapshots.FolderShare)
	if err != nil {
		t.Fatalf("List after create: %v", err)
	}
	if list.Total != 3 {
		t.Errorf("total after create = %d, want 3", list.Total)
	}
}

func TestEdit(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := snapshots.Edit(context.Background(), c, 7, snapshots.FolderShare, 101, "renamed", true); err != nil {
		t.Fatalf("Edit: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("edit")), &raw); err != nil {
		t.Fatalf("edit body is not JSON: %v", err)
	}
	if raw["snapshot_id"] != float64(101) || raw["desc"] != "renamed" || raw["is_locked"] != true {
		t.Errorf("edit body = %v, want id/desc/lock", raw)
	}

	list, err := snapshots.List(context.Background(), c, 7, snapshots.FolderShare)
	if err != nil {
		t.Fatalf("List after edit: %v", err)
	}
	if list.List[0].Desc != "renamed" || !list.List[0].IsLocked {
		t.Errorf("snapshot after edit = %+v, want renamed locked", list.List[0])
	}
}

func TestDelete(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	// A locked snapshot is deleted just the same.
	if err := snapshots.Delete(context.Background(), c, 7, snapshots.FolderShare, []int{101, 102}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("delete")), &raw); err != nil {
		t.Fatalf("delete body is not JSON: %v", err)
	}
	if raw["folder_id"] != float64(7) || raw["folder_type"] != "share" {
		t.Errorf("delete body = %v, want folder 7 share", raw)
	}
	ids, ok := raw["snapshot_ids"].([]any)
	if !ok || len(ids) != 2 || ids[0] != float64(101) || ids[1] != float64(102) {
		t.Errorf("delete ids = %v, want [101 102]", raw["snapshot_ids"])
	}

	list, err := snapshots.List(context.Background(), c, 7, snapshots.FolderShare)
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	if list.Total != 0 || len(list.List) != 0 {
		t.Errorf("list after delete = %+v, want empty", list)
	}
}

func TestDeleteValidatesIDs(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	before := s.RequestCount()
	if err := snapshots.Delete(context.Background(), c, 7, snapshots.FolderShare, nil); err == nil {
		t.Fatal("Delete(nil): nil error, want validation error")
	}
	if err := snapshots.Delete(context.Background(), c, 7, snapshots.FolderShare, []int{0}); err == nil {
		t.Fatal("Delete([0]): nil error, want validation error")
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before the request)", got, before)
	}
}

func TestClone(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := snapshots.Clone(context.Background(), c, 7, snapshots.FolderShare, 101, " restored "); err != nil {
		t.Fatalf("Clone: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastSnapshotBody("clone")), &raw); err != nil {
		t.Fatalf("clone body is not JSON: %v", err)
	}
	if raw["folder_id"] != float64(7) || raw["snapshot_id"] != float64(101) || raw["new_name"] != "restored" {
		t.Errorf("clone body = %v, want the trimmed folder/snapshot/new_name", raw)
	}

	// The clone materialises as a shared folder, as on the real NAS.
	if _, err := snapshots.FindFolder(context.Background(), c, "restored"); err != nil {
		t.Errorf("FindFolder(restored) after clone: %v", err)
	}
}

func TestCloneValidatesName(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	if err := snapshots.Clone(context.Background(), c, 7, snapshots.FolderShare, 101, " "); err == nil {
		t.Fatal("Clone(empty name): nil error, want validation error")
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before the request)", got, before)
	}
}

func TestErrorPath(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetSnapshotError("create", client.CodeOperationFailed, "Failed to operate")

	err := snapshots.Create(context.Background(), c, 7, snapshots.FolderShare, "", false)
	if err == nil {
		t.Fatal("Create: nil error, want the server error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeOperationFailed {
		t.Fatalf("Create error = %T %v, want code 9999", err, err)
	}
}

func TestFoldersPaging(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SeedSnapshotFolders("share", 501) // more than one 500-folder page

	folders, err := snapshots.Folders(context.Background(), c, snapshots.FolderShare)
	if err != nil {
		t.Fatalf("Folders: %v", err)
	}
	if len(folders) != 503 {
		t.Errorf("len(folders) = %d, want 503 (two defaults + 501 seeded)", len(folders))
	}
	if got := s.LastSnapshotQuery("folders/share").Get("page_number"); got != "2" {
		t.Errorf("last folder page = %q, want 2", got)
	}
}

func TestListPaging(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SeedSnapshots(7, 501) // more than one 500-snapshot page

	list, err := snapshots.List(context.Background(), c, 7, snapshots.FolderShare)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if list.Total != 503 || len(list.List) != 503 {
		t.Errorf("list total/len = %d/%d, want 503 (two defaults + 501 seeded)", list.Total, len(list.List))
	}
	if got := s.LastSnapshotQuery("list").Get("page_number"); got != "2" {
		t.Errorf("last snapshot page = %q, want 2", got)
	}
}
