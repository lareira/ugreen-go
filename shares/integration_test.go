//go:build integration

package shares_test

// Integration tests against a real NAS (issue #15), gated by the
// UGREEN_TEST_SHARES env flag for the mutating test (docs/testing.md). Run
// manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	UGREEN_TEST_SHARES=1 \
//	go test -tags=integration ./shares/ -run TestSharesIntegration
//
// The mutating test creates a uniquely-prefixed share (tfshare<ts>) on the
// first volume, exercises list/get/update, the access rules that reference
// the configured account, and delete, and deletes it in a t.Cleanup
// registered before creation that resolves the share by its unique name if
// the create response was lost, so a failed or interrupted run cannot
// leave a share behind. Deleting a share destroys its contents, which is
// why the mutating test is explicitly gated.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/shares"
	"github.com/lareira/ugreen-go/users"
	"github.com/lareira/ugreen-go/volumes"
)

// sharesTestEnabled reports whether the mutating shares integration test
// should run (UGREEN_TEST_SHARES=1).
func sharesTestEnabled() bool {
	return os.Getenv("UGREEN_TEST_SHARES") == "1"
}

// sharesIntegrationClient returns a logged-in client for the env-configured
// NAS, or skips the test when the env vars are absent.
func sharesIntegrationClient(t *testing.T) *client.Client {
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

// findShareByName returns the share whose name is name, or nil.
func findShareByName(list []shares.Share, name string) *shares.Share {
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	return nil
}

// cleanupShare deletes the share by its path. When path is empty, the share
// is resolved by its unique name prefix first, so a create whose response
// was lost is still cleaned up.
func cleanupShare(t *testing.T, c *client.Client, path, prefix, password string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if path == "" {
		list, err := shares.List(ctx, c)
		if err != nil {
			t.Errorf("cleanup list %s: %v", prefix, err)
			return
		}
		for i := range list {
			if strings.HasPrefix(list[i].Name, prefix) {
				path = list[i].Path
				break
			}
		}
	}
	if path == "" {
		t.Logf("cleanup: %s was not created; nothing to delete", prefix)
		return
	}
	if err := shares.Delete(ctx, c, path, password); err != nil {
		t.Errorf("cleanup delete share %s: %v", path, err)
	}
}

// TestSharesIntegrationReadOnly is the read-only shares integration test:
// list the shares and read the first one's settings. It runs whenever the
// NAS env vars are set.
func TestSharesIntegrationReadOnly(t *testing.T) {
	c := sharesIntegrationClient(t)
	ctx := context.Background()

	list, err := shares.List(ctx, c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) == 0 {
		t.Skip("the NAS reports no shared folders")
	}
	if _, err := shares.Get(ctx, c, list[0].ID); err != nil {
		t.Fatalf("Get(%d): %v", list[0].ID, err)
	}
}

// TestSharesIntegration exercises create → list → get → update → permissions
// → delete against the real NAS. The share is uniquely prefixed and cleanup
// is registered before creation.
func TestSharesIntegration(t *testing.T) {
	if !sharesTestEnabled() {
		t.Skip("set UGREEN_TEST_SHARES=1 to run shares integration tests")
	}
	c := sharesIntegrationClient(t)
	ctx := context.Background()
	user := os.Getenv("UGREEN_USER")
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

	usersList, err := users.List(ctx, c)
	if err != nil {
		t.Fatalf("users.List: %v", err)
	}
	isAdmin := false
	foundUser := false
	for _, u := range usersList {
		if u.Username == user {
			isAdmin = u.Role == users.RoleAdmin
			foundUser = true
			break
		}
	}
	if !foundUser {
		t.Fatalf("configured user %q missing from the user list", user)
	}

	stamp := time.Now().UnixNano()
	name := fmt.Sprintf("tfshare%d", stamp)

	path := ""
	deleted := false
	t.Cleanup(func() {
		if deleted {
			return
		}
		cleanupShare(t, c, path, name, password)
	})

	req := shares.NewCreateRequest(volume, name)
	req.Quota = 1
	req.Unit = shares.UnitGB
	req.Permissions = []shares.Permission{
		{Type: shares.PrincipalUser, Name: user, Mask: shares.AccessReadWrite, IsAdmin: isAdmin},
		{Type: shares.PrincipalGroup, Name: "users", Mask: shares.AccessRead},
	}
	created, err := shares.Create(ctx, c, req)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID == 0 || created.Path == "" {
		t.Fatalf("Create = %+v, want an id and path", created)
	}
	path = created.Path

	// List includes the created share.
	list, err := shares.List(ctx, c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if findShareByName(list, name) == nil {
		t.Fatalf("created share %s (id %d) missing from list", name, created.ID)
	}

	// Read the created settings.
	info, err := shares.Get(ctx, c, created.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if info.Name != name || info.Path != created.Path {
		t.Errorf("Get = %+v, want name/path", info)
	}
	if info.Quota != 1 || info.Unit != shares.UnitGB {
		t.Errorf("Get quota = %d %d, want 1 GB", info.Quota, info.Unit)
	}

	// Read-modify-write update: toggle the network visibility and keep the
	// rest of the settings.
	update := shares.UpdateRequestFromInfo(*info)
	update.NetworkPlacesHide = !info.NetworkPlacesHide
	if err := shares.Update(ctx, c, created.ID, update); err != nil {
		t.Fatalf("Update: %v", err)
	}
	updated, err := shares.Get(ctx, c, created.ID)
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}
	if updated.NetworkPlacesHide != update.NetworkPlacesHide {
		t.Errorf("updated network_places_hide = %t, want %t", updated.NetworkPlacesHide, update.NetworkPlacesHide)
	}
	if updated.Quota != info.Quota || updated.Name != name {
		t.Errorf("updated settings = %+v, want quota/name preserved", updated)
	}

	// The access rules reference the configured account. Read them, then
	// set the account to read/write and read them back.
	acl, err := shares.GetACL(ctx, c, created.Path)
	if err != nil {
		t.Fatalf("GetACL: %v", err)
	}
	if acl == nil || len(acl.Groups) == 0 {
		t.Errorf("GetACL = %+v, want at least the administrators group", acl)
	}
	if err := shares.SetPermissions(ctx, c, created.Path, []shares.Permission{
		{Type: shares.PrincipalUser, Name: user, Mask: shares.AccessReadWrite, IsAdmin: isAdmin},
		{Type: shares.PrincipalGroup, Name: "users", Mask: shares.AccessRead},
	}); err != nil {
		t.Fatalf("SetPermissions: %v", err)
	}
	acl, err = shares.GetACL(ctx, c, created.Path)
	if err != nil {
		t.Fatalf("GetACL after set: %v", err)
	}
	if user == "" {
		t.Fatal("UGREEN_USER is empty")
	}
	if !hasUser(acl, user) {
		t.Errorf("ACL after set does not list the configured user %q: %+v", user, acl.Groups)
	}
	if !hasGroup(acl, "users") {
		t.Errorf("ACL after set does not list the users group: %+v", acl.Groups)
	}

	// Delete and confirm it is gone.
	if err := shares.Delete(ctx, c, created.Path, password); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	deleted = true
	list, err = shares.List(ctx, c)
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	if findShareByName(list, name) != nil {
		t.Errorf("deleted share %s still in the list", name)
	}
	_, err = shares.Get(ctx, c, created.ID)
	if err == nil {
		t.Fatal("Get after delete: nil error, want not found")
	}
	var nf *client.NotFoundError
	if !errors.As(err, &nf) && !strings.Contains(strings.ToLower(err.Error()), "not found") {
		t.Errorf("Get after delete error = %T %v, want not found", err, err)
	}
}

// hasUser reports whether the configured user appears anywhere in the ACL.
func hasUser(acl *shares.ACL, username string) bool {
	return acl.User(username) != nil
}

// hasGroup reports whether the ACL lists the named group.
func hasGroup(acl *shares.ACL, name string) bool {
	for _, group := range acl.Groups {
		if group.Name == name {
			return true
		}
	}
	return false
}
