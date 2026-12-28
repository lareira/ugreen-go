package files_test

// Files-domain tests (issue #16), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They assert the decoded
// shapes of the captured filemgr endpoints, the async move/copy task
// flow, and the error paths.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/files"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/validate"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

// newTestClient builds a client pointed at the mock, mirroring the CLI
// and MCP test setup.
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

func TestList(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	entries, err := files.List(context.Background(), c, "/volume1/ugtest16")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len = %d, want 1", len(entries))
	}
	e := entries[0]
	if e.Name != "hello.txt" || e.Path != "/volume1/ugtest16/hello.txt" {
		t.Errorf("name/path = %q/%q, want hello.txt//volume1/ugtest16/hello.txt", e.Name, e.Path)
	}
	if e.FileType != 0 || e.IsDir() {
		t.Errorf("file_type = %d, want 0 (file)", e.FileType)
	}
	if e.Size != 13 {
		t.Errorf("size = %d, want 13", e.Size)
	}
	if e.Ext != "txt" {
		t.Errorf("ext = %q, want txt", e.Ext)
	}
}

// TestListNumericIcon covers issue #84 end to end: a listing whose entries
// carry numeric icon/is_net_mount_point values decodes instead of failing.
func TestListNumericIcon(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetFileNumericIcon(true)

	entries, err := files.List(context.Background(), c, "/volume1/ugtest16")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len = %d, want 1", len(entries))
	}
	if entries[0].Icon != "0" {
		t.Errorf("icon = %q, want \"0\"", entries[0].Icon)
	}
	if entries[0].IsNetMountPoint {
		t.Errorf("is_net_mount_point = true, want false")
	}
}

// TestFileEntryScalarVariants covers issue #84: the real NAS sends a
// numeric icon and a numeric is_net_mount_point, which used to fail the
// whole listing decode. Numbers are normalized (icon to decimal text,
// flags to booleans), and the usual string/boolean forms are unchanged.
func TestFileEntryScalarVariants(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantIcon string
		wantNet  bool
	}{
		{"numeric", `{"name":"folder","icon":7,"is_net_mount_point":1}`, "7", true},
		{"strings and bools", `{"name":"hello.txt","icon":"file","is_net_mount_point":false}`, "file", false},
		{"numeric zero", `{"name":"hello.txt","icon":0,"is_net_mount_point":0}`, "0", false},
		{"null", `{"name":"hello.txt","icon":null,"is_net_mount_point":null}`, "", false},
		{"absent", `{"name":"hello.txt"}`, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var entry files.FileEntry
			if err := json.Unmarshal([]byte(tc.raw), &entry); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			if entry.Name == "" {
				t.Errorf("entry name is empty; the rest of the entry did not decode")
			}
			if entry.Icon != tc.wantIcon {
				t.Errorf("icon = %q, want %q", entry.Icon, tc.wantIcon)
			}
			if entry.IsNetMountPoint != tc.wantNet {
				t.Errorf("is_net_mount_point = %v, want %v", entry.IsNetMountPoint, tc.wantNet)
			}
		})
	}
}

func TestListFolder(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	entries, err := files.List(context.Background(), c, "/volume1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("len = %d, want 1", len(entries))
	}
	if !entries[0].IsDir() || entries[0].Name != "ugtest16" {
		t.Errorf("entry = %+v, want the ugtest16 folder", entries[0])
	}
}

func TestListError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetFileListError(client.CodeAuthExpired, "auth expired")

	_, err := files.List(context.Background(), c, "/volume1")
	if err == nil {
		t.Fatal("List: nil error, want *client.AuthError")
	}
	var authErr *client.AuthError
	if !errors.As(err, &authErr) {
		t.Fatalf("List error = %v, want *client.AuthError", err)
	}
}

func TestListValidates(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := files.List(context.Background(), c, "  ")
	if err == nil {
		t.Fatal("List: nil error, want *validate.Error")
	}
	var valErr *validate.Error
	if !errors.As(err, &valErr) {
		t.Fatalf("List error = %v, want *validate.Error", err)
	}
	if got := s.RequestCount(); got != 2 { // login handshake only
		t.Errorf("request count = %d, want 2 (validation sends nothing)", got)
	}
}

func TestCreateFolder(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	entry, err := files.CreateFolder(context.Background(), c, "/volume1/ugtest16/newdir")
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	if entry.Name != "newdir" || !entry.IsDir() {
		t.Errorf("entry = %+v, want the newdir folder", entry)
	}
	if got := s.FileCreateCount(); got != 1 {
		t.Errorf("create count = %d, want 1", got)
	}
	// The folder is visible in the list.
	entries, err := files.List(context.Background(), c, "/volume1/ugtest16")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 2 {
		t.Errorf("len = %d, want 2 (hello.txt + newdir)", len(entries))
	}
}

func TestCreateFolderValidates(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := files.CreateFolder(context.Background(), c, "")
	if err == nil {
		t.Fatal("CreateFolder: nil error, want *validate.Error")
	}
	var valErr *validate.Error
	if !errors.As(err, &valErr) {
		t.Fatalf("CreateFolder error = %v, want *validate.Error", err)
	}
}

func TestMove(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	task, err := files.Move(context.Background(), c, []string{"/volume1/ugtest16/hello.txt"}, "/volume1/ugtest16/sub1")
	if err != nil {
		t.Fatalf("Move: %v", err)
	}
	if got := s.FileMoveCount(); got != 1 {
		t.Errorf("move count = %d, want 1", got)
	}
	// The move is async: the file is still in place until the task
	// completes.
	exists, err := files.PathExists(context.Background(), c, "/volume1/ugtest16/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("hello.txt gone before the task completed, want still present")
	}

	// Completing the task applies the move.
	s.Task(task.ID()).Complete(map[string]any{"done": true})
	if _, err := task.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	exists, err = files.PathExists(context.Background(), c, "/volume1/ugtest16/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if exists {
		t.Error("hello.txt still present after the move, want gone")
	}
	exists, err = files.PathExists(context.Background(), c, "/volume1/ugtest16/sub1/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("hello.txt not at the destination after the move")
	}
}

func TestMoveSamePath(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := files.Move(context.Background(), c, []string{"/volume1/ugtest16/hello.txt"}, "/volume1/ugtest16/hello.txt")
	if err == nil {
		t.Fatal("Move: nil error, want 1321")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("Move error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeSamePath {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeSamePath)
	}
}

func TestCopy(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	task, err := files.Copy(context.Background(), c, []string{"/volume1/ugtest16/hello.txt"}, "/volume1/ugtest16/sub1")
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	s.Task(task.ID()).Complete(map[string]any{"done": true})
	if _, err := task.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	// A copy keeps the source and adds the destination.
	exists, err := files.PathExists(context.Background(), c, "/volume1/ugtest16/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("hello.txt gone after the copy, want still present")
	}
	exists, err = files.PathExists(context.Background(), c, "/volume1/ugtest16/sub1/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("hello.txt not at the copy destination")
	}
}

func TestMoveValidates(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := files.Move(context.Background(), c, nil, "/volume1/ugtest16/sub1")
	if err == nil {
		t.Fatal("Move: nil error, want *validate.Error")
	}
	var valErr *validate.Error
	if !errors.As(err, &valErr) {
		t.Fatalf("Move error = %v, want *validate.Error", err)
	}
}

func TestDelete(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := files.Delete(context.Background(), c, []string{"/volume1/ugtest16/hello.txt"}, false); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := s.FileDeleteCount(); got != 1 {
		t.Errorf("delete count = %d, want 1", got)
	}
	exists, err := files.PathExists(context.Background(), c, "/volume1/ugtest16/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if exists {
		t.Error("hello.txt still present after delete")
	}
}

func TestDeleteValidates(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	err := files.Delete(context.Background(), c, nil, false)
	if err == nil {
		t.Fatal("Delete: nil error, want *validate.Error")
	}
	var valErr *validate.Error
	if !errors.As(err, &valErr) {
		t.Fatalf("Delete error = %v, want *validate.Error", err)
	}
}

func TestRename(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	entry, err := files.Rename(context.Background(), c, "/volume1/ugtest16/hello.txt", "renamed.txt")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if entry.Name != "renamed.txt" || entry.Path != "/volume1/ugtest16/renamed.txt" {
		t.Errorf("entry = %+v, want renamed.txt at the new path", entry)
	}
	exists, err := files.PathExists(context.Background(), c, "/volume1/ugtest16/renamed.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("renamed.txt not present after rename")
	}
}

func TestUpload(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	data := []byte("ugreen-go upload test\n")
	if err := files.Upload(context.Background(), c, "/volume1/ugtest16", "upload-test.txt", data, files.UploadOverwrite); err != nil {
		t.Fatalf("Upload: %v", err)
	}
	if got := s.FileUploadCount(); got != 1 {
		t.Errorf("upload count = %d, want 1", got)
	}
	// The uploaded file is visible in the list with the right size.
	entries, err := files.List(context.Background(), c, "/volume1/ugtest16")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var found *files.FileEntry
	for i := range entries {
		if entries[i].Name == "upload-test.txt" {
			found = &entries[i]
		}
	}
	if found == nil {
		t.Fatalf("upload-test.txt not in the list: %+v", entries)
	}
	if found.Size != int64(len(data)) {
		t.Errorf("size = %d, want %d", found.Size, len(data))
	}
}

func TestUploadValidates(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	err := files.Upload(context.Background(), c, "", "x.txt", []byte("x"), files.UploadOverwrite)
	if err == nil {
		t.Fatal("Upload: nil error, want *validate.Error")
	}
	var valErr *validate.Error
	if !errors.As(err, &valErr) {
		t.Fatalf("Upload error = %v, want *validate.Error", err)
	}
}

func TestUploadModes(t *testing.T) {
	// The wire action_type codes are captured from the web UI: 0 = skip,
	// 1 = overwrite (cover), 3 = keep (save). 2 is not a valid mode.
	if files.UploadSkip != 0 || files.UploadOverwrite != 1 || files.UploadKeep != 3 {
		t.Errorf("modes = %d/%d/%d, want 0/1/3", files.UploadSkip, files.UploadOverwrite, files.UploadKeep)
	}
	for _, tc := range []struct {
		name string
		want files.UploadMode
	}{
		{"", files.UploadOverwrite},
		{"overwrite", files.UploadOverwrite},
		{"skip", files.UploadSkip},
		{"keep", files.UploadKeep},
	} {
		got, err := files.ParseUploadMode(tc.name)
		if err != nil {
			t.Errorf("ParseUploadMode(%q): %v", tc.name, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseUploadMode(%q) = %d, want %d", tc.name, got, tc.want)
		}
	}
	if _, err := files.ParseUploadMode("bogus"); err == nil {
		t.Error("ParseUploadMode(bogus): nil error, want failure")
	}
}

func TestDownload(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	data, err := files.Download(context.Background(), c, "/volume1/ugtest16/hello.txt")
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if !bytes.Equal(data, []byte("hello ugreen\n")) {
		t.Errorf("data = %q, want %q", data, "hello ugreen\n")
	}
	if got := s.FileDownloadCount(); got != 1 {
		t.Errorf("download count = %d, want 1", got)
	}
}

func TestDownloadValidates(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := files.Download(context.Background(), c, "")
	if err == nil {
		t.Fatal("Download: nil error, want *validate.Error")
	}
	var valErr *validate.Error
	if !errors.As(err, &valErr) {
		t.Fatalf("Download error = %v, want *validate.Error", err)
	}
}

func TestPathExists(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	ok, err := files.PathExists(context.Background(), c, "/volume1/ugtest16/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !ok {
		t.Error("PathExists = false, want true")
	}
	ok, err = files.PathExists(context.Background(), c, "/volume1/ugtest16/nope.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if ok {
		t.Error("PathExists = true, want false")
	}
}

func TestVolumes(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	vols, err := files.Volumes(context.Background(), c)
	if err != nil {
		t.Fatalf("Volumes: %v", err)
	}
	if len(vols) != 1 {
		t.Fatalf("len = %d, want 1", len(vols))
	}
	if vols[0].Name != "volume1" || vols[0].Path != "/volume1" || vols[0].FSType != "ext4" {
		t.Errorf("volume = %+v, want volume1//volume1/ext4", vols[0])
	}
	if vols[0].Free <= 0 || vols[0].All <= 0 {
		t.Errorf("sizes = %+v, want free/all > 0", vols[0])
	}
}

func TestPathFreeSize(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	free, err := files.PathFreeSize(context.Background(), c, "/volume1/ugtest16")
	if err != nil {
		t.Fatalf("PathFreeSize: %v", err)
	}
	if free <= 0 {
		t.Errorf("free = %d, want > 0", free)
	}
}

func TestDeterminePath(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	got, err := files.DeterminePath(context.Background(), c, "/volume1/ugtest16")
	if err != nil {
		t.Fatalf("DeterminePath: %v", err)
	}
	if got != "" {
		t.Errorf("result = %q, want empty (captured shape)", got)
	}
}
