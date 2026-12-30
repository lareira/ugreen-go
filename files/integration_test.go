//go:build integration

package files_test

// Integration tests against a real NAS (issue #16), gated by the
// UGREEN_TEST_FILES env flag (docs/testing.md). Run manually, never in
// CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	UGREEN_TEST_FILES=1 \
//	go test ./files/ -run TestFilesIntegration
//
// The test creates a uniquely-prefixed shared folder (files-<ts>) on the
// first volume, exercises the file operations inside it, and deletes the
// folder in a deferred cleanup, so a failed or interrupted run cannot
// leave test data behind.

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/files"
)

// filesTestEnabled reports whether the files integration tests should run
// (UGREEN_TEST_FILES=1).
func filesTestEnabled() bool {
	return os.Getenv("UGREEN_TEST_FILES") == "1"
}

// filesIntegrationClient returns a logged-in client for the env-configured
// NAS, or skips the test when the env vars are absent.
func filesIntegrationClient(t *testing.T) *client.Client {
	t.Helper()
	host := os.Getenv("UGREEN_HOST")
	user := os.Getenv("UGREEN_USER")
	pass := os.Getenv("UGREEN_PASSWORD")
	if host == "" || user == "" || pass == "" {
		t.Skip("set UGREEN_HOST/UGREEN_USER/UGREEN_PASSWORD to run integration tests")
	}
	c, err := client.New(host, client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if _, err := c.Login(context.Background(), user, pass); err != nil {
		t.Fatalf("Login: %v", err)
	}
	return c
}

// TestFilesIntegration exercises the file operations against the real
// NAS: create folder → upload → list → download → move (async) → copy
// (async) → rename → delete. The test data lives in a uniquely-prefixed
// folder (files-<ts>) created directly under the first volume's root;
// cleanup is registered immediately after creation and deletes the
// folder, so a failed or interrupted run cannot leave test data behind.
func TestFilesIntegration(t *testing.T) {
	if !filesTestEnabled() {
		t.Skip("set UGREEN_TEST_FILES=1 to run files integration tests")
	}
	c := filesIntegrationClient(t)
	ctx := context.Background()

	// Find the first volume to work on.
	vols, err := files.Volumes(ctx, c)
	if err != nil {
		t.Fatalf("Volumes: %v", err)
	}
	if len(vols) == 0 {
		t.Fatal("no volume to run the files integration test on")
	}
	root := vols[0].Path

	// Create the uniquely-prefixed test folder directly under the volume
	// root (the filemgr's createFolder endpoint, as captured from the web
	// UI).
	dir := fmt.Sprintf("%s/files-%d", root, time.Now().UnixNano())
	if _, err := files.CreateFolder(ctx, c, dir); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}

	// Guaranteed cleanup, registered immediately after creation: delete
	// the test folder (and everything in it) when the test finishes.
	t.Cleanup(func() {
		if err := files.Delete(context.Background(), c, []string{dir}, true); err != nil {
			t.Errorf("cleanup delete %s: %v", dir, err)
		}
	})

	// Create a subfolder.
	sub := dir + "/sub1"
	if _, err := files.CreateFolder(ctx, c, sub); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}

	// Upload a file.
	content := []byte("ugreen-go files integration test\n")
	if err := files.Upload(ctx, c, dir, "hello.txt", content, files.UploadOverwrite); err != nil {
		t.Fatalf("Upload: %v", err)
	}

	// List: the folder and the file.
	entries, err := files.List(ctx, c, dir)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("List: got %d entries, want 2 (sub1 + hello.txt)", len(entries))
	}
	var fileEntry *files.FileEntry
	for i := range entries {
		if entries[i].Name == "hello.txt" {
			fileEntry = &entries[i]
		}
	}
	if fileEntry == nil {
		t.Fatalf("List: hello.txt missing from %v", entries)
	}
	if fileEntry.Size != int64(len(content)) {
		t.Errorf("hello.txt size = %d, want %d", fileEntry.Size, len(content))
	}

	// Download: the bytes round-trip.
	got, err := files.Download(ctx, c, fileEntry.Path)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("Download: got %q, want %q", got, content)
	}

	// Move (async): hello.txt into sub1.
	moveTask, err := files.Move(ctx, c, []string{fileEntry.Path}, sub)
	if err != nil {
		t.Fatalf("Move: %v", err)
	}
	if _, err := moveTask.Wait(ctx); err != nil {
		t.Fatalf("Move Wait: %v", err)
	}
	exists, err := files.PathExists(ctx, c, sub+"/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("hello.txt not at the move destination")
	}

	// Copy (async): hello.txt back to the root of the test folder.
	copyTask, err := files.Copy(ctx, c, []string{sub + "/hello.txt"}, dir)
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if _, err := copyTask.Wait(ctx); err != nil {
		t.Fatalf("Copy Wait: %v", err)
	}
	exists, err = files.PathExists(ctx, c, dir+"/hello.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("hello.txt not at the copy destination")
	}

	// Rename.
	renamed, err := files.Rename(ctx, c, dir+"/hello.txt", "renamed.txt")
	if err != nil {
		t.Fatalf("Rename: %v", err)
	}
	if renamed.Name != "renamed.txt" {
		t.Errorf("Rename: name = %q, want renamed.txt", renamed.Name)
	}

	// Delete (permanent).
	if err := files.Delete(ctx, c, []string{renamed.Path}, true); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	exists, err = files.PathExists(ctx, c, renamed.Path)
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if exists {
		t.Error("renamed.txt still present after delete")
	}
}
