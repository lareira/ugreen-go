//go:build integration

package iscsi_test

// Integration tests against a real NAS, gated by the UGREEN_TEST_ISCSI env
// flag for the mutating test (docs/testing.md). Run manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	UGREEN_TEST_ISCSI=1 \
//	go test -tags=integration ./iscsi/ -run TestISCSIIntegration
//
// The mutating test creates a uniquely-prefixed group, LUN, and target
// (tfis<ts>), exercises read/update/delete, and cleans them up in a
// t.Cleanup registered before creation. Cleanup resolves each resource by
// its unique name prefix, so a create whose response was lost is still
// removed. The read-only test lists the resources and settings.

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/iscsi"
	"github.com/lareira/ugreen-go/volumes"
)

func iscsiTestEnabled() bool {
	return os.Getenv("UGREEN_TEST_ISCSI") == "1"
}

func iscsiIntegrationClient(t *testing.T) *client.Client {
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

// waitForLUN polls the list until the named LUN appears and is ready
// (not creating/editing/expanding), so a target can be mapped to it.
func waitForLUN(t *testing.T, c *client.Client, name string) *iscsi.LUN {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		list, err := iscsi.ListLUNs(context.Background(), c, 200)
		if err != nil {
			t.Fatalf("ListLUNs: %v", err)
		}
		for i := range list {
			switch list[i].Status {
			case iscsi.LUNStatusCreating, iscsi.LUNStatusEditing, iscsi.LUNStatusRemove, iscsi.LUNStatusExpanding:
				continue
			}
			if list[i].Name == name {
				return &list[i]
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil
}

// waitForTarget polls the list until the named target appears.
func waitForTarget(t *testing.T, c *client.Client, name string) *iscsi.Target {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) {
		list, err := iscsi.ListTargets(context.Background(), c, 200)
		if err != nil {
			t.Fatalf("ListTargets: %v", err)
		}
		for i := range list {
			if list[i].Name == name {
				return &list[i]
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	return nil
}

// cleanupISCSI removes any resources whose names start with prefix. It
// runs target cleanup first (which removes the mapped LUN), then any LUN
// left behind, then the group.
func cleanupISCSI(t *testing.T, c *client.Client, prefix, password string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if targets, err := iscsi.ListTargets(ctx, c, 200); err != nil {
		t.Errorf("cleanup list targets %s: %v", prefix, err)
	} else {
		for _, target := range targets {
			if strings.HasPrefix(target.Name, prefix) {
				if err := iscsi.DeleteTargetWithLUNs(ctx, c, target.ID, password); err != nil {
					t.Errorf("cleanup delete target %d: %v", target.ID, err)
				}
			}
		}
	}
	if luns, err := iscsi.ListLUNs(ctx, c, 200); err != nil {
		t.Errorf("cleanup list LUNs %s: %v", prefix, err)
	} else {
		for _, lun := range luns {
			if strings.HasPrefix(lun.Name, prefix) {
				if err := iscsi.DeleteLUN(ctx, c, lun.ID, password); err != nil {
					t.Errorf("cleanup delete LUN %d: %v", lun.ID, err)
				}
			}
		}
	}
	if groups, err := iscsi.ListGroups(ctx, c, 200); err != nil {
		t.Errorf("cleanup list groups %s: %v", prefix, err)
	} else {
		for _, group := range groups {
			if strings.HasPrefix(group.Name, prefix) {
				if err := iscsi.DeleteGroup(ctx, c, group.ID); err != nil {
					t.Errorf("cleanup delete group %d: %v", group.ID, err)
				}
			}
		}
	}
}

// TestISCSIIntegrationReadOnly lists the iSCSI resources and reads the
// settings. It runs whenever the NAS env vars are set.
func TestISCSIIntegrationReadOnly(t *testing.T) {
	c := iscsiIntegrationClient(t)
	ctx := context.Background()
	if _, err := iscsi.ListLUNs(ctx, c, 200); err != nil {
		t.Fatalf("ListLUNs: %v", err)
	}
	if _, err := iscsi.ListGroups(ctx, c, 200); err != nil {
		t.Fatalf("ListGroups: %v", err)
	}
	if _, err := iscsi.ListTargets(ctx, c, 200); err != nil {
		t.Fatalf("ListTargets: %v", err)
	}
	settings, err := iscsi.GetSettings(ctx, c)
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if settings.Port == 0 || settings.IQNPrefix == "" {
		t.Errorf("settings = %+v, want a port and IQN prefix", settings)
	}
	if _, err := iscsi.CheckPort(ctx, c, settings.Port); err != nil {
		t.Fatalf("CheckPort(%d): %v", settings.Port, err)
	}
}

// TestISCSIIntegration exercises create → list → update → delete for a
// group, a LUN backed by a volume, and a target mapping the LUN.
func TestISCSIIntegration(t *testing.T) {
	if !iscsiTestEnabled() {
		t.Skip("set UGREEN_TEST_ISCSI=1 to run iSCSI integration tests")
	}
	c := iscsiIntegrationClient(t)
	ctx := context.Background()
	password := os.Getenv("UGREEN_PASSWORD")

	stamp := time.Now().UnixNano()
	prefix := fmt.Sprintf("tfis%d", stamp)
	groupName := prefix + "-g"
	lunName := prefix + "-l"
	targetName := prefix + "-t"
	iqn := fmt.Sprintf("iqn.1994-05.com.redhat:%s", prefix)

	// Cleanup is registered before creation.
	t.Cleanup(func() { cleanupISCSI(t, c, prefix, password) })

	// Pick a ready volume with free space for the LUN.
	vols, err := volumes.List(ctx, c)
	if err != nil {
		t.Fatalf("volumes.List: %v", err)
	}
	var volume *volumes.Volume
	for i := range vols {
		if vols[i].ReadyToUse && vols[i].Available > 1024*1024*1024 {
			volume = &vols[i]
			break
		}
	}
	if volume == nil {
		t.Fatal("no ready volume with free space for the LUN")
	}

	// Create the initiator group.
	if err := iscsi.CreateGroup(ctx, c, iscsi.CreateGroupRequest{
		Name: groupName, Description: "integration group",
		InitiatorIQNs: []string{iqn},
	}); err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	var group *iscsi.Group
	deadline := time.Now().Add(45 * time.Second)
	for time.Now().Before(deadline) && group == nil {
		groups, err := iscsi.ListGroups(ctx, c, 200)
		if err != nil {
			t.Fatalf("ListGroups: %v", err)
		}
		for i := range groups {
			if groups[i].Name == groupName {
				group = &groups[i]
			}
		}
		if group == nil {
			time.Sleep(500 * time.Millisecond)
		}
	}
	if group == nil {
		t.Fatal("created group did not appear in the list")
	}
	if len(group.InitiatorIQNs) != 1 || group.InitiatorIQNs[0] != iqn {
		t.Errorf("group IQNs = %v, want %s", group.InitiatorIQNs, iqn)
	}

	// Update the group read-modify-write.
	groupReq := iscsi.UpdateGroupRequestFromGroup(*group)
	groupReq.Description = "integration group updated"
	if err := iscsi.UpdateGroup(ctx, c, group.ID, groupReq); err != nil {
		t.Fatalf("UpdateGroup: %v", err)
	}

	// Create the LUN.
	if err := iscsi.CreateLUN(ctx, c, iscsi.CreateLUNRequest{
		Name: lunName, Description: "integration LUN", Size: 1, SizeType: "GB",
		VolumeName: volume.Name, Type: "thin",
	}); err != nil {
		t.Fatalf("CreateLUN: %v", err)
	}
	lun := waitForLUN(t, c, lunName)
	if lun == nil {
		t.Fatal("created LUN did not appear in the list")
	}
	if lun.VolumeName != volume.Name || lun.Size != 1024*1024*1024 {
		t.Errorf("LUN = %+v, want 1 GiB on %s", lun, volume.Name)
	}

	// Update the LUN read-modify-write.
	lunReq := iscsi.UpdateLUNRequestFromLUN(*lun)
	lunReq.Description = "integration LUN updated"
	if err := iscsi.UpdateLUN(ctx, c, lun.ID, lunReq); err != nil {
		t.Fatalf("UpdateLUN: %v", err)
	}

	// Create the target mapping the LUN.
	if err := iscsi.CreateTarget(ctx, c, iscsi.CreateTargetRequest{
		Name: targetName, IQN: iqn, LUNID: lun.ID,
		CHAPType: iscsi.CHAPClose,
	}); err != nil {
		t.Fatalf("CreateTarget: %v", err)
	}
	target := waitForTarget(t, c, targetName)
	if target == nil {
		t.Fatal("created target did not appear in the list")
	}
	if len(target.LUNs) != 1 || target.LUNs[0].LUNID != lun.ID {
		t.Errorf("target LUNs = %+v, want LUN %d", target.LUNs, lun.ID)
	}

	// The LUN now reports the target mapping.
	luns, err := iscsi.ListLUNs(ctx, c, 200)
	if err != nil {
		t.Fatalf("ListLUNs: %v", err)
	}
	for i := range luns {
		if luns[i].ID == lun.ID {
			if len(luns[i].Targets) != 1 || luns[i].Targets[0].TargetID != target.ID {
				t.Errorf("LUN targets = %+v, want target %d", luns[i].Targets, target.ID)
			}
		}
	}

	// Delete the target and its LUN (password-protected), then the group.
	if err := iscsi.DeleteTargetWithLUNs(ctx, c, target.ID, password); err != nil {
		t.Fatalf("DeleteTargetWithLUNs: %v", err)
	}
	if err := iscsi.DeleteGroup(ctx, c, group.ID); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}

	// Mutations answer success before the NAS finishes removing the
	// resource, so poll until each disappears.
	deadline = time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		targets, err := iscsi.ListTargets(ctx, c, 200)
		if err != nil {
			t.Fatalf("ListTargets after delete: %v", err)
		}
		luns, err := iscsi.ListLUNs(ctx, c, 200)
		if err != nil {
			t.Fatalf("ListLUNs after delete: %v", err)
		}
		groups, err := iscsi.ListGroups(ctx, c, 200)
		if err != nil {
			t.Fatalf("ListGroups after delete: %v", err)
		}
		if !containsTarget(targets, target.ID) && !containsLUN(luns, lun.ID) && !containsGroup(groups, group.ID) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Errorf("deleted target %d, LUN %d, or group %d still listed", target.ID, lun.ID, group.ID)
}

func containsTarget(list []iscsi.Target, id int) bool {
	for _, t := range list {
		if t.ID == id {
			return true
		}
	}
	return false
}

func containsLUN(list []iscsi.LUN, id int) bool {
	for _, l := range list {
		if l.ID == id {
			return true
		}
	}
	return false
}

func containsGroup(list []iscsi.Group, id int) bool {
	for _, g := range list {
		if g.ID == id {
			return true
		}
	}
	return false
}
