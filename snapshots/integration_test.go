//go:build integration

package snapshots_test

// Integration tests against a real NAS (issue #22), gated by the
// UGREEN_TEST_SNAPSHOTS env flag for the mutating test (docs/testing.md).
// Run manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	UGREEN_TEST_SNAPSHOTS=1 \
//	go test -tags=integration ./snapshots/ -run TestSnapshotsIntegration
//
// The mutating test creates a uniquely-prefixed share (tf-snap-<ts>) as
// the snapshot target and a clone beside it, then exercises list/create/
// edit/clone/delete. Cleanup is registered before creation and deletes every
// share whose name carries the test's prefix, so a failed or interrupted
// run cannot leave a share or a clone behind.

import (
	"context"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/shares"
	"github.com/lareira/ugreen-go/snapshots"
	"github.com/lareira/ugreen-go/volumes"
)

// snapshotsTestEnabled reports whether the mutating snapshots integration
// test should run (UGREEN_TEST_SNAPSHOTS=1).
func snapshotsTestEnabled() bool {
	return os.Getenv("UGREEN_TEST_SNAPSHOTS") == "1"
}

// snapshotsIntegrationClient returns a logged-in client for the
// env-configured NAS, or skips the test when the env vars are absent.
func snapshotsIntegrationClient(t *testing.T) *client.Client {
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

// cleanupSnapshotShares deletes the test's snapshots and then every share
// whose name has the prefix, covering both the snapshot target and its
// clone. Snapshots are removed first so a failure while deleting a share
// cannot leave a uniquely named snapshot behind.
func cleanupSnapshotShares(t *testing.T, c *client.Client, sharePrefix, descPrefix, password string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	folders, err := snapshots.AllFolders(ctx, c)
	if err != nil {
		t.Errorf("cleanup list snapshot folders: %v", err)
	}
	for _, folder := range folders {
		if !strings.HasPrefix(folder.FolderName, sharePrefix) {
			continue
		}
		list, err := snapshots.List(ctx, c, folder.ID, folder.Type)
		if err != nil {
			t.Errorf("cleanup list snapshots of %s: %v", folder.FolderName, err)
			continue
		}
		ids := make([]int, 0, len(list.List))
		for _, snapshot := range list.List {
			if strings.HasPrefix(snapshot.Desc, descPrefix) {
				ids = append(ids, snapshot.ID)
			}
		}
		if len(ids) == 0 {
			continue
		}
		if err := snapshots.Delete(ctx, c, folder.ID, folder.Type, ids); err != nil {
			t.Errorf("cleanup delete snapshots of %s: %v", folder.FolderName, err)
		}
	}
	list, err := shares.List(ctx, c)
	if err != nil {
		t.Errorf("cleanup list shares: %v", err)
		return
	}
	for i := range list {
		if !strings.HasPrefix(list[i].Name, sharePrefix) {
			continue
		}
		if err := shares.Delete(ctx, c, list[i].Path, password); err != nil {
			t.Errorf("cleanup delete share %s: %v", list[i].Path, err)
		}
	}
}

// TestSnapshotsIntegrationReadOnly is the read-only snapshots integration
// test: list the snapshot folders and the first folder's snapshots. It
// runs whenever the NAS env vars are set.
func TestSnapshotsIntegrationReadOnly(t *testing.T) {
	c := snapshotsIntegrationClient(t)
	ctx := context.Background()

	folders, err := snapshots.AllFolders(ctx, c)
	if err != nil {
		t.Fatalf("AllFolders: %v", err)
	}
	for _, folder := range folders {
		if folder.SnapshotNumber > 0 {
			if _, err := snapshots.List(ctx, c, folder.ID, folder.Type); err != nil {
				t.Fatalf("List(%s): %v", folder.FolderName, err)
			}
			return
		}
	}
	t.Skip("the NAS reports no folder with snapshots")
}

// TestSnapshotsIntegration exercises create → list → edit → clone → delete
// against the real NAS. The share and its clone are uniquely prefixed and
// cleanup is registered before creation.
func TestSnapshotsIntegration(t *testing.T) {
	if !snapshotsTestEnabled() {
		t.Skip("set UGREEN_TEST_SNAPSHOTS=1 to run snapshots integration tests")
	}
	c := snapshotsIntegrationClient(t)
	ctx := context.Background()
	password := os.Getenv("UGREEN_PASSWORD")

	vols, err := volumes.List(ctx, c)
	if err != nil {
		t.Fatalf("volumes.List: %v", err)
	}
	if len(vols) == 0 {
		t.Fatal("volumes.List: the NAS reports no volume")
	}
	volume := vols[0].MountPath
	if volume == "" {
		volume = "/volume1"
	}

	stamp := time.Now().UnixNano()
	name := "tf-snap-" + strconv.FormatInt(stamp, 10)
	cloneName := name + "-clone"                     // the clone is a second share beside the original
	desc := "tfsnap-" + strconv.FormatInt(stamp, 10) // the snapshot's unique description

	t.Cleanup(func() {
		cleanupSnapshotShares(t, c, name, desc, password)
	})

	share, err := shares.Create(ctx, c, shares.NewCreateRequest(volume, name))
	if err != nil {
		t.Fatalf("Create share: %v", err)
	}
	if share.Path == "" {
		t.Fatalf("Create share = %+v, want a path", share)
	}

	folder := findFolderEventually(t, c, name)
	if folder.Type != snapshots.FolderShare {
		t.Errorf("folder type = %q, want share", folder.Type)
	}

	// Create and find the new snapshot by its unique description (UGOS
	// names it itself, after the creation time).
	if err := snapshots.Create(ctx, c, folder.ID, folder.Type, desc, false); err != nil {
		t.Fatalf("Create snapshot: %v", err)
	}
	created := snapshotByDesc(t, c, folder, desc)

	// Edit: change the description, leaving the lock alone.
	editedDesc := desc + "-edited"
	if err := snapshots.Edit(ctx, c, folder.ID, folder.Type, created.ID, editedDesc, created.IsLocked); err != nil {
		t.Fatalf("Edit: %v", err)
	}
	if got := snapshotByID(t, c, folder, created.ID); got.Desc != editedDesc {
		t.Errorf("desc after edit = %q, want %q", got.Desc, editedDesc)
	}

	// Clone into a new folder beside the original.
	if err := snapshots.Clone(ctx, c, folder.ID, folder.Type, created.ID, cloneName); err != nil {
		t.Fatalf("Clone: %v", err)
	}
	findFolderEventually(t, c, cloneName)

	// Delete the snapshot and confirm it is gone.
	if err := snapshots.Delete(ctx, c, folder.ID, folder.Type, []int{created.ID}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	list, err := snapshots.List(ctx, c, folder.ID, folder.Type)
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	for _, s := range list.List {
		if s.ID == created.ID {
			t.Errorf("deleted snapshot %d still listed", created.ID)
		}
	}
}

// findFolderEventually resolves a folder name, retrying briefly because a
// freshly created share can take a moment to appear in the snapshot app's
// folder listing.
func findFolderEventually(t *testing.T, c *client.Client, name string) *snapshots.Folder {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		folder, err := snapshots.FindFolder(context.Background(), c, name)
		if err == nil {
			return folder
		}
		if time.Now().After(deadline) {
			t.Fatalf("FindFolder(%s): %v", name, err)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// snapshotByDesc returns the snapshot whose description is desc, failing
// the test when it is absent.
func snapshotByDesc(t *testing.T, c *client.Client, folder *snapshots.Folder, desc string) snapshots.Snapshot {
	t.Helper()
	list, err := snapshots.List(context.Background(), c, folder.ID, folder.Type)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, s := range list.List {
		if s.Desc == desc {
			return s
		}
	}
	t.Fatalf("no snapshot with description %q in %s", desc, folder.FolderName)
	return snapshots.Snapshot{}
}

// snapshotByID returns the snapshot with the given id, failing the test
// when it is absent.
func snapshotByID(t *testing.T, c *client.Client, folder *snapshots.Folder, id int) snapshots.Snapshot {
	t.Helper()
	list, err := snapshots.List(context.Background(), c, folder.ID, folder.Type)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, s := range list.List {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("no snapshot %d in %s", id, folder.FolderName)
	return snapshots.Snapshot{}
}
