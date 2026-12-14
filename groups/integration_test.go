//go:build integration

package groups_test

// Integration tests against a real NAS (issue #14), gated by the
// UGREEN_TEST_GROUPS env flag for the mutating test (docs/testing.md). Run
// manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	UGREEN_TEST_GROUPS=1 \
//	go test -tags=integration ./groups/ -run TestGroupsIntegration
//
// The mutating test creates a uniquely-prefixed group (tfgroup<ts>) whose
// members are the configured account, exercises read/update/delete, and
// deletes it in a t.Cleanup registered before creation that resolves the
// group by its unique name if the create response was lost, so a failed or
// interrupted run cannot leave a group behind. The read-only test only
// lists the groups.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/groups"
)

// groupsTestEnabled reports whether the mutating groups integration test
// should run (UGREEN_TEST_GROUPS=1).
func groupsTestEnabled() bool {
	return os.Getenv("UGREEN_TEST_GROUPS") == "1"
}

// groupsIntegrationClient returns a logged-in client for the env-configured
// NAS, or skips the test when the env vars are absent.
func groupsIntegrationClient(t *testing.T) *client.Client {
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

// findGroupByName returns the group whose name is name, or nil.
func findGroupByName(list []groups.Group, name string) *groups.Group {
	for i := range list {
		if list[i].Name == name {
			return &list[i]
		}
	}
	return nil
}

// cleanupGroup clears the group's members and deletes it. When gid is 0,
// the group is resolved by its unique name prefix first, so a create whose
// response was lost is still cleaned up.
func cleanupGroup(t *testing.T, c *client.Client, gid int, prefix string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if gid == 0 {
		list, err := groups.List(ctx, c)
		if err != nil {
			t.Errorf("cleanup list %s: %v", prefix, err)
			return
		}
		for i := range list {
			if strings.HasPrefix(list[i].Name, prefix) {
				gid = list[i].GID
				break
			}
		}
	}
	if gid == 0 {
		t.Logf("cleanup: %s was not created; nothing to delete", prefix)
		return
	}
	// Clear the members first so a member-carrying group cannot block the
	// delete.
	if g, err := groups.Get(ctx, c, gid); err == nil {
		req := groups.UpdateRequestFromGroup(*g)
		req.Members = nil
		if err := groups.Update(ctx, c, gid, req); err != nil {
			t.Logf("cleanup clear members %d: %v", gid, err)
		}
	}
	if err := groups.Delete(ctx, c, gid); err != nil {
		t.Errorf("cleanup delete group %d: %v", gid, err)
	}
}

// TestGroupsIntegrationReadOnly is the read-only groups integration test:
// list the groups. It runs whenever the NAS env vars are set.
func TestGroupsIntegrationReadOnly(t *testing.T) {
	c := groupsIntegrationClient(t)
	if _, err := groups.List(context.Background(), c); err != nil {
		t.Fatalf("List: %v", err)
	}
}

// TestGroupsIntegration exercises create → list → get → update → delete
// against the real NAS. The group is uniquely prefixed and cleanup is
// registered before creation.
func TestGroupsIntegration(t *testing.T) {
	if !groupsTestEnabled() {
		t.Skip("set UGREEN_TEST_GROUPS=1 to run groups integration tests")
	}
	c := groupsIntegrationClient(t)
	ctx := context.Background()
	user := os.Getenv("UGREEN_USER")

	stamp := time.Now().UnixNano()
	name := fmt.Sprintf("tfgroup%d", stamp)
	updatedName := name + "-updated"
	description := fmt.Sprintf("tf-group-%d", stamp)

	// Cleanup is registered before creation, so a group created NAS-side
	// whose response is lost is still removed: when gid is still 0, resolve
	// the group by its unique name prefix first.
	gid := 0
	deleted := false
	t.Cleanup(func() {
		if deleted {
			return
		}
		cleanupGroup(t, c, gid, name)
	})

	gid, err := groups.Create(ctx, c, groups.CreateRequest{
		Name: name, Description: description, Members: []string{user},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// List includes the created group, with the configured account as a
	// member.
	list, err := groups.List(ctx, c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	created := findGroupByName(list, name)
	if created == nil {
		t.Fatalf("created group %s (gid %d) missing from list", name, gid)
	}
	if !containsMember(created.Members, user) {
		t.Errorf("created group members = %v, want %s", created.Members, user)
	}

	// Read the created group.
	got, err := groups.Get(ctx, c, gid)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != name || got.Description != description {
		t.Errorf("Get = %+v, want name/description", got)
	}
	if !containsMember(got.Members, user) {
		t.Errorf("Get members = %v, want %s", got.Members, user)
	}

	// Read-modify-write update: rename the group and change only the
	// description, keeping the member list.
	req := groups.UpdateRequestFromGroup(*got)
	req.Name = updatedName
	req.Description = description + "-updated"
	if err := groups.Update(ctx, c, gid, req); err != nil {
		t.Fatalf("Update: %v", err)
	}
	updated, err := groups.Get(ctx, c, gid)
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}
	if updated.Name != updatedName || updated.Description != req.Description {
		t.Errorf("updated group = %+v, want the overlaid name/description", updated)
	}
	if !containsMember(updated.Members, user) {
		t.Errorf("updated members = %v, want %s preserved", updated.Members, user)
	}

	// Clear the members, then delete and confirm the group is gone.
	req = groups.UpdateRequestFromGroup(*updated)
	req.Members = nil
	if err := groups.Update(ctx, c, gid, req); err != nil {
		t.Fatalf("Update clear members: %v", err)
	}
	if err := groups.Delete(ctx, c, gid); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	deleted = true
	list, err = groups.List(ctx, c)
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	if findGroupByName(list, updatedName) != nil {
		t.Errorf("deleted group %s still in the list", updatedName)
	}
	_, err = groups.Get(ctx, c, gid)
	if err == nil {
		t.Fatal("Get after delete: nil error, want not found")
	}
	var nf *client.NotFoundError
	if !errors.As(err, &nf) && !strings.Contains(strings.ToLower(err.Error()), "not found") {
		t.Errorf("Get after delete error = %T %v, want not found", err, err)
	}
}

// containsMember reports whether members includes the named user.
func containsMember(members []groups.Member, name string) bool {
	for _, m := range members {
		if m.Name == name {
			return true
		}
	}
	return false
}
