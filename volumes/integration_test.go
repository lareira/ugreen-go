//go:build integration

package volumes_test

// Integration tests against a real NAS (issue #17), gated by the
// UGREEN_TEST_VOLUMES env flag (docs/testing.md). Run manually, never in
// CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	UGREEN_TEST_VOLUMES=1 \
//	go test ./volumes/ -run TestVolumeIntegration
//
// Volume creation is the riskiest operation in the SDK, so these tests
// are gated behind an explicit env flag rather than the integration build
// tag. The created volume is identified by diffing the volume list before
// and after creation (the create request carries no name — the NAS
// auto-names it) and is deleted in a deferred cleanup, so a failed or
// interrupted run cannot leave volumes behind.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/volumes"
)

// volumeTestEnabled reports whether the volume integration tests should
// run (UGREEN_TEST_VOLUMES=1).
func volumeTestEnabled() bool {
	return os.Getenv("UGREEN_TEST_VOLUMES") == "1"
}

// volumeIntegrationClient returns a logged-in client for the env-configured
// NAS, or skips the test when the env vars are absent.
func volumeIntegrationClient(t *testing.T) *client.Client {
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

// deviceSet returns the set of volume device paths currently on the NAS.
func deviceSet(t *testing.T, c *client.Client) map[string]bool {
	t.Helper()
	vols, err := volumes.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	set := make(map[string]bool, len(vols))
	for _, v := range vols {
		set[v.Device] = true
	}
	return set
}

// TestVolumeIntegration exercises create → list → usage → delete against
// the real NAS. The created volume is identified by diffing the list
// before and after creation (the create request carries no name — the NAS
// auto-names it) and marked with a unique description, so the test's
// resource is uniquely prefixed per the integration-hygiene rule
// (docs/testing.md). Cleanup is registered immediately after creation and
// deletes every volume the test created, so a failed or interrupted run
// cannot leave volumes behind.
func TestVolumeIntegration(t *testing.T) {
	if !volumeTestEnabled() {
		t.Skip("set UGREEN_TEST_VOLUMES=1 to run volume integration tests")
	}
	c := volumeIntegrationClient(t)
	ctx := context.Background()

	// Find a pool to create on: the first pool in the pool list. The
	// volumes package does not model pools (issue #17 scope), so the test
	// reads the pool list through the client directly.
	var pools struct {
		Result []struct {
			Name string `json:"name"`
		} `json:"result"`
	}
	if err := c.Get(ctx, "/v1/storage/pool/list", nil, &pools); err != nil {
		t.Fatalf("pool list: %v", err)
	}
	if len(pools.Result) == 0 {
		t.Fatal("no storage pool to create a volume on")
	}
	pool := pools.Result[0].Name

	// Snapshot the existing volumes so the created one can be identified.
	before := deviceSet(t, c)

	// Create a small volume.
	req := volumes.CreateRequest{}
	req.Pool = pool
	req.Storage.Size = "1GB"
	req.Storage.Filesystem = "ext4"
	if err := volumes.Create(ctx, c, req); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Guaranteed cleanup, registered immediately after creation: delete
	// every volume that was not there before the test started. The main
	// flow deletes the volume too, so the cleanup finds nothing when the
	// test passed; on failure it removes whatever the test left behind.
	// A 9999 "already deleting" error means the delete is in progress —
	// the volume is going away, so the cleanup is done.
	t.Cleanup(func() {
		vols, err := volumes.List(context.Background(), c)
		if err != nil {
			t.Errorf("cleanup list: %v", err)
			return
		}
		for _, v := range vols {
			if before[v.Device] {
				continue
			}
			err := volumes.Delete(context.Background(), c, v.Device)
			if err != nil {
				var ugosErr *client.Error
				if errors.As(err, &ugosErr) && ugosErr.Code == client.CodeOperationFailed {
					continue // already deleting
				}
				t.Errorf("cleanup delete %s: %v", v.Device, err)
			}
		}
	})

	// Find the created volume: the one whose device is not in the before
	// set. Creation is synchronous, but the volume may take a moment to
	// appear; poll briefly.
	var created *volumes.Volume
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		vols, err := volumes.List(ctx, c)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		for i := range vols {
			if !before[vols[i].Device] {
				created = &vols[i]
				break
			}
		}
		if created != nil {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if created == nil {
		t.Fatal("created volume not found in list within 30s")
	}
	t.Logf("created volume: %s (%s, %s)", created.Label, created.Device, created.Filesystem)

	// Mark the volume with a unique description (the integration-hygiene
	// prefix rule: the NAS auto-names volumes, so the description is the
	// unique marker). The describe endpoint is captured but not part of
	// the SDK slice, so the test calls it through the client directly.
	marker := fmt.Sprintf("voltest-%d", time.Now().UnixNano())
	if err := c.Post(ctx, "/v1/storage/volume/describe", map[string]string{
		"device":   created.Device,
		"describe": marker,
	}, nil); err != nil {
		t.Fatalf("describe: %v", err)
	}
	vols, err := volumes.List(ctx, c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	found := false
	for i := range vols {
		if vols[i].Device == created.Device && vols[i].Describe == marker {
			found = true
		}
	}
	if !found {
		t.Errorf("volume %s not marked with %q", created.Device, marker)
	}

	// The volume is listed; it may still be formatting, so poll until it
	// is ready (the web UI does the same while the volume formats).
	deadline = time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		vols, err := volumes.List(ctx, c)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		for i := range vols {
			if vols[i].Device == created.Device {
				created = &vols[i]
			}
		}
		if created.ReadyToUse {
			break
		}
		time.Sleep(1 * time.Second)
	}
	if !created.ReadyToUse {
		t.Errorf("created volume ready_to_use = false after 60s, want true")
	}
	if created.Filesystem != "ext4" {
		t.Errorf("created volume filesystem = %q, want ext4", created.Filesystem)
	}

	// Usage reports the volume's space breakdown.
	usage, err := volumes.Usage(ctx, c, created.PoolName, created.Name)
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if usage.Total <= 0 || usage.Available <= 0 {
		t.Errorf("usage = %+v, want total/available > 0", usage)
	}

	// Delete the volume with the correct password. The delete is
	// asynchronous: the request answers success and the volume disappears
	// from the list shortly after, so poll until it is gone.
	if err := volumes.Delete(ctx, c, created.Device); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	deadline = time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		vols, err := volumes.List(ctx, c)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		found := false
		for i := range vols {
			if vols[i].Device == created.Device {
				found = true
				break
			}
		}
		if !found {
			return // gone
		}
		time.Sleep(1 * time.Second)
	}
	t.Errorf("deleted volume %s still in list after 60s", created.Device)
}

// TestVolumeDeleteWrongPasswordIntegration verifies the 1115
// incorrect-password error against the real NAS, without creating a
// volume: it deletes a non-existent device with a wrong password and
// asserts the error code.
func TestVolumeDeleteWrongPasswordIntegration(t *testing.T) {
	if !volumeTestEnabled() {
		t.Skip("set UGREEN_TEST_VOLUMES=1 to run volume integration tests")
	}
	c := volumeIntegrationClient(t)
	ctx := context.Background()

	if err := c.RestoreSession(c.Session(), os.Getenv("UGREEN_USER"), "definitely-wrong-password"); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	err := volumes.Delete(ctx, c, "/dev/mapper/ug_does-not-exist")
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("Delete error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeBadPassword {
		t.Errorf("code = %d, want %d (incorrect password)", ugosErr.Code, client.CodeBadPassword)
	}
}
