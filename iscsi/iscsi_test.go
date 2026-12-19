package iscsi_test

// iSCSI-domain tests, run against the mock UGOS server — the single test
// seam of the SDK (docs/testing.md). They assert the decoded shapes of the
// SAN Manager's LUN, group, target, and settings endpoints, the
// read-modify-write bodies, the password-protected deletes, and the
// validation paths.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/iscsi"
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

func TestListLUNs(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	list, err := iscsi.ListLUNs(context.Background(), c, 20)
	if err != nil {
		t.Fatalf("ListLUNs: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("len(list) = %d, want 1", len(list))
	}
	l := list[0]
	if l.ID != 1 || l.Name != "data-lun" || l.VolumeName != "volume1" || l.SizeType != "GB" {
		t.Errorf("LUN = %+v, want data-lun on volume1", l)
	}
	if l.Size != 10*1024*1024*1024 {
		t.Errorf("size = %d, want 10 GiB", l.Size)
	}
	if len(l.Targets) != 1 || l.Targets[0].TargetName != "target1" {
		t.Errorf("targets = %+v, want target1", l.Targets)
	}
}

func TestCreateLUN(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	err := iscsi.CreateLUN(context.Background(), c, iscsi.CreateLUNRequest{
		Name: "new-lun", Description: "test", Size: 2, SizeType: "GB",
		VolumeName: "volume1", Type: "thick",
	})
	if err != nil {
		t.Fatalf("CreateLUN: %v", err)
	}
	if got := s.ISCSICountFor("lun/create"); got != 1 {
		t.Errorf("create calls = %d, want 1", got)
	}
	body := s.LastISCSIBody("lun/create")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v (%q)", err, body)
	}
	if raw["name"] != "new-lun" || raw["desc"] != "test" || raw["type"] != "thick" {
		t.Errorf("create body = %v, want the request fields", raw)
	}
	if raw["size"] != float64(2) || raw["size_type"] != "GB" || raw["volume_name"] != "volume1" {
		t.Errorf("create body = %v, want size/volume fields", raw)
	}
	if got := s.ISCSILUNCount(); got != 2 {
		t.Errorf("LUNs = %d, want 2", got)
	}
	list, err := iscsi.ListLUNs(context.Background(), c, 20)
	if err != nil {
		t.Fatalf("ListLUNs: %v", err)
	}
	var found *iscsi.LUN
	for i := range list {
		if list[i].Name == "new-lun" {
			found = &list[i]
		}
	}
	if found == nil {
		t.Fatalf("created LUN missing from list: %+v", list)
	}
	if found.Size != 2*1024*1024*1024 {
		t.Errorf("created size = %d, want 2 GiB", found.Size)
	}
}

func TestCreateLUNValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	cases := []iscsi.CreateLUNRequest{
		{},
		{Name: "x", Size: 0, SizeType: "GB", VolumeName: "volume1", Type: "thin"},
		{Name: "x", Size: 1, SizeType: "MB", VolumeName: "volume1", Type: "thin"},
		{Name: "x", Size: 1, SizeType: "GB", Type: "thin"},
		{Name: "x", Size: 1, SizeType: "GB", VolumeName: "volume1", Type: "fat"},
	}
	for i, req := range cases {
		if err := iscsi.CreateLUN(context.Background(), c, req); err == nil {
			t.Errorf("case %d: nil error, want validation error", i)
		}
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}

func TestUpdateLUN(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	current, err := iscsi.ListLUNs(context.Background(), c, 20)
	if err != nil {
		t.Fatalf("ListLUNs: %v", err)
	}
	req := iscsi.UpdateLUNRequestFromLUN(current[0])
	req.Description = "changed"
	req.EnableFUA = true
	if req.Size != 10 || req.SizeType != "GB" {
		t.Fatalf("UpdateLUNRequestFromLUN size = %v %s, want 10 GB", req.Size, req.SizeType)
	}
	if err := iscsi.UpdateLUN(context.Background(), c, 1, req); err != nil {
		t.Fatalf("UpdateLUN: %v", err)
	}
	body := s.LastISCSIBody("lun/update")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("update body is not JSON: %v (%q)", err, body)
	}
	if raw["name"] != "data-lun" || raw["desc"] != "changed" || raw["enable_fua"] != true {
		t.Errorf("update body = %v, want the overlaid fields", raw)
	}
	if q := s.LastISCSIQuery("lun/update"); q.Get("id") != "1" {
		t.Errorf("update query id = %q, want 1", q.Get("id"))
	}
	list, err := iscsi.ListLUNs(context.Background(), c, 20)
	if err != nil {
		t.Fatalf("ListLUNs: %v", err)
	}
	if list[0].Description != "changed" || !list[0].EnableFUA {
		t.Errorf("updated LUN = %+v, want changed/description+fua", list[0])
	}
}

func TestConvertSize(t *testing.T) {
	cases := []struct {
		value    float64
		from, to string
		want     float64
	}{
		{10, iscsi.SizeGB, iscsi.SizeTB, 10.0 / 1024},
		{1, iscsi.SizeTB, iscsi.SizeGB, 1024},
		{10, iscsi.SizeGB, iscsi.SizeGB, 10},
	}
	for _, tc := range cases {
		if got := iscsi.ConvertSize(tc.value, tc.from, tc.to); got != tc.want {
			t.Errorf("ConvertSize(%v, %s, %s) = %v, want %v", tc.value, tc.from, tc.to, got, tc.want)
		}
	}
}

func TestUpdateLUNGroupAccessAndRename(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	current, err := iscsi.ListLUNs(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListLUNs: %v", err)
	}
	req := iscsi.UpdateLUNRequestFromLUN(current[0])
	req.Name = "renamed-lun"
	req.GroupAccess = []iscsi.GroupAccess{{GroupID: 1, GroupName: "workstations", AccessMode: "rw"}}
	if err := iscsi.UpdateLUN(ctx, c, current[0].ID, req); err != nil {
		t.Fatalf("UpdateLUN: %v", err)
	}

	list, err := iscsi.ListLUNs(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListLUNs after update: %v", err)
	}
	if list[0].Name != "renamed-lun" || len(list[0].GroupAccess) != 1 || list[0].GroupAccess[0].GroupID != 1 {
		t.Errorf("LUN = %+v, want renamed with group 1 access", list[0])
	}
	if got := list[0].Targets[0].TargetName; got != "target1" {
		t.Errorf("target name = %q, want target1", got)
	}

	bindings, err := iscsi.GroupBindings(ctx, c, 1)
	if err != nil {
		t.Fatalf("GroupBindings: %v", err)
	}
	if len(bindings) != 1 || bindings[0].ID != current[0].ID {
		t.Errorf("bindings = %+v, want the updated LUN", bindings)
	}

	// Rename the target and check both sides of the mapping.
	targets, err := iscsi.ListTargets(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListTargets: %v", err)
	}
	treq := iscsi.UpdateTargetRequestFromTarget(targets[0])
	treq.Name = "renamed-target"
	treq.IQN = "iqn.2025-03.com.ugreen:renamed"
	if err := iscsi.UpdateTarget(ctx, c, targets[0].ID, treq); err != nil {
		t.Fatalf("UpdateTarget: %v", err)
	}
	list, err = iscsi.ListLUNs(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListLUNs after target update: %v", err)
	}
	if got := list[0].Targets[0].TargetName; got != "renamed-target" {
		t.Errorf("target name = %q, want renamed-target", got)
	}
	targets, err = iscsi.ListTargets(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListTargets after update: %v", err)
	}
	if got := targets[0].LUNs[0].LUNName; got != "renamed-lun" {
		t.Errorf("LUN name = %q, want renamed-lun", got)
	}

	// Renaming the group updates the LUN's access rule; deleting the group
	// removes it.
	groups, err := iscsi.ListGroups(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListGroups: %v", err)
	}
	greq := iscsi.UpdateGroupRequestFromGroup(groups[0])
	greq.Name = "renamed-group"
	if err := iscsi.UpdateGroup(ctx, c, groups[0].ID, greq); err != nil {
		t.Fatalf("UpdateGroup: %v", err)
	}
	list, err = iscsi.ListLUNs(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListLUNs after group update: %v", err)
	}
	if got := list[0].GroupAccess[0].GroupName; got != "renamed-group" {
		t.Errorf("group name = %q, want renamed-group", got)
	}
	if err := iscsi.DeleteGroup(ctx, c, groups[0].ID); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}
	list, err = iscsi.ListLUNs(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListLUNs after group delete: %v", err)
	}
	if len(list[0].GroupAccess) != 0 {
		t.Errorf("group access = %+v, want cleared after group delete", list[0].GroupAccess)
	}
}

func TestDeleteLUN(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := iscsi.DeleteLUN(context.Background(), c, 1); err != nil {
		t.Fatalf("DeleteLUN: %v", err)
	}
	body := s.LastISCSIBody("lun/delete")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("delete body is not JSON: %v (%q)", err, body)
	}
	ids, ok := raw["lun_ids"].([]any)
	if !ok || len(ids) != 1 || ids[0] != float64(1) {
		t.Errorf("delete body = %v, want lun_ids [1]", raw)
	}
	if got := s.ISCSILUNCount(); got != 0 {
		t.Errorf("LUNs = %d, want 0", got)
	}
}

func TestDeleteLUNValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	if err := iscsi.DeleteLUN(context.Background(), c, 0); err == nil {
		t.Error("DeleteLUN(0): nil error, want validation error")
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}

func TestDeleteLUNNoCredentials(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)
	before := s.RequestCount()

	err := iscsi.DeleteLUN(context.Background(), c, 1)
	if !errors.Is(err, client.ErrNoCredentials) {
		t.Fatalf("DeleteLUN error = %v, want client.ErrNoCredentials", err)
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (no request sent)", got, before)
	}
}

func TestDeleteLUNWrongPassword(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	// Simulate a stale cached credential: the CLI restores the session with
	// the password from auth.json, which may no longer match the NAS.
	if err := c.RestoreSession(c.Session(), testUser, "wrong-password"); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	err := iscsi.DeleteLUN(context.Background(), c, 1)
	if err == nil {
		t.Fatal("DeleteLUN with wrong password: nil error, want 1101")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodePasswordVerify {
		t.Fatalf("error = %T %v, want code %d", err, err, client.CodePasswordVerify)
	}
	if got := s.ISCSILUNCount(); got != 1 {
		t.Errorf("LUNs = %d, want 1 (nothing deleted)", got)
	}
}

func TestLUNHelpers(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	exists, err := iscsi.LUNExists(ctx, c, "data-lun")
	if err != nil || !exists {
		t.Errorf("LUNExists(data-lun) = %v, %v; want true", exists, err)
	}
	exists, err = iscsi.LUNExists(ctx, c, "nope")
	if err != nil || exists {
		t.Errorf("LUNExists(nope) = %v, %v; want false", exists, err)
	}
	name, err := iscsi.PredictLUNName(ctx, c)
	if err != nil || name != "LUN-2" {
		t.Errorf("PredictLUNName = %q, %v; want LUN-2", name, err)
	}
	page, err := iscsi.LUNPageIndex(ctx, c, 1, 20)
	if err != nil || page != 1 {
		t.Errorf("LUNPageIndex = %d, %v; want 1", page, err)
	}
}

func TestGroups(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	list, err := iscsi.ListGroups(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListGroups: %v", err)
	}
	if len(list) != 1 || list[0].Name != "workstations" {
		t.Fatalf("groups = %+v, want workstations", list)
	}

	if err := iscsi.CreateGroup(ctx, c, iscsi.CreateGroupRequest{
		Name: "devs", Description: "engineers",
		InitiatorIQNs: []string{"iqn.1994-05.com.redhat:dev1"},
	}); err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastISCSIBody("group/create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw["name"] != "devs" || raw["desc"] != "engineers" {
		t.Errorf("create body = %v, want the request fields", raw)
	}
	if iqns, ok := raw["iqns"].([]any); !ok || len(iqns) != 1 || iqns[0] != "iqn.1994-05.com.redhat:dev1" {
		t.Errorf("create iqns = %v, want the initiator", raw["iqns"])
	}
	if got := s.ISCSIGroupCount(); got != 2 {
		t.Errorf("groups = %d, want 2", got)
	}

	// Update the seeded group read-modify-write.
	g := list[0]
	req := iscsi.UpdateGroupRequestFromGroup(g)
	req.Description = "changed"
	req.InitiatorIQNs = []string{"iqn.1994-05.com.redhat:dev2"}
	if err := iscsi.UpdateGroup(ctx, c, g.ID, req); err != nil {
		t.Fatalf("UpdateGroup: %v", err)
	}
	updated, err := iscsi.ListGroups(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListGroups after update: %v", err)
	}
	var found *iscsi.Group
	for i := range updated {
		if updated[i].ID == g.ID {
			found = &updated[i]
		}
	}
	if found == nil || found.Description != "changed" || len(found.InitiatorIQNs) != 1 {
		t.Errorf("updated group = %+v, want changed description and one IQN", found)
	}

	if err := iscsi.DeleteGroup(ctx, c, g.ID); err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}
	if got := s.ISCSIGroupCount(); got != 1 {
		t.Errorf("groups after delete = %d, want 1", got)
	}
}

func TestGroupHelpers(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	exists, err := iscsi.GroupExists(ctx, c, "workstations")
	if err != nil || !exists {
		t.Errorf("GroupExists = %v, %v; want true", exists, err)
	}
	name, err := iscsi.PredictGroupName(ctx, c)
	if err != nil || name != "Group-2" {
		t.Errorf("PredictGroupName = %q, %v; want Group-2", name, err)
	}
	bindings, err := iscsi.GroupBindings(ctx, c, 1)
	if err != nil || len(bindings) != 0 {
		t.Errorf("GroupBindings = %+v, %v; want empty", bindings, err)
	}
	checks, err := iscsi.CheckInitiatorIQNs(ctx, c, []string{"iqn.1994-05.com.redhat:workstation1"})
	if err != nil {
		t.Fatalf("CheckInitiatorIQNs: %v", err)
	}
	if len(checks) != 1 || !checks[0].IsExist || checks[0].GroupName != "workstations" {
		t.Errorf("checks = %+v, want bound to workstations", checks)
	}
}

func TestTargets(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	list, err := iscsi.ListTargets(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListTargets: %v", err)
	}
	if len(list) != 1 || list[0].Name != "target1" {
		t.Fatalf("targets = %+v, want target1", list)
	}
	if len(list[0].LUNs) != 1 || list[0].LUNs[0].LUNID != 1 {
		t.Errorf("target LUNs = %+v, want LUN 1", list[0].LUNs)
	}

	if err := iscsi.CreateTarget(ctx, c, iscsi.CreateTargetRequest{
		Name: "target2", IQN: "iqn.2025-03.com.ugreen:target-2.mock", LUNID: 1,
		CHAPType: iscsi.CHAPClose,
	}); err != nil {
		t.Fatalf("CreateTarget: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastISCSIBody("target/create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw["name"] != "target2" || raw["iqn"] != "iqn.2025-03.com.ugreen:target-2.mock" || raw["lun_id"] != float64(1) {
		t.Errorf("create body = %v, want the request fields", raw)
	}
	if raw["chap_type"] != "close" {
		t.Errorf("chap_type = %v, want close", raw["chap_type"])
	}
	if got := s.ISCSITargetCount(); got != 2 {
		t.Errorf("targets = %d, want 2", got)
	}

	// Update the seeded target read-modify-write.
	target := list[0]
	ureq := iscsi.UpdateTargetRequestFromTarget(target)
	ureq.Name = "target1-renamed"
	ureq.EnableHeadCRC = true
	if err := iscsi.UpdateTarget(ctx, c, target.ID, ureq); err != nil {
		t.Fatalf("UpdateTarget: %v", err)
	}
	updated, err := iscsi.ListTargets(ctx, c, 20)
	if err != nil {
		t.Fatalf("ListTargets after update: %v", err)
	}
	var found *iscsi.Target
	for i := range updated {
		if updated[i].ID == target.ID {
			found = &updated[i]
		}
	}
	if found == nil || found.Name != "target1-renamed" || !found.EnableHeadCRC {
		t.Errorf("updated target = %+v, want renamed with head CRC", found)
	}

	// Disable and enable.
	if err := iscsi.SetTargetEnabled(ctx, c, target.ID, false); err != nil {
		t.Fatalf("SetTargetEnabled(false): %v", err)
	}
	if err := iscsi.SetTargetEnabled(ctx, c, target.ID, true); err != nil {
		t.Fatalf("SetTargetEnabled(true): %v", err)
	}

	if err := iscsi.DeleteTarget(ctx, c, target.ID); err != nil {
		t.Fatalf("DeleteTarget: %v", err)
	}
	if got := s.ISCSITargetCount(); got != 1 {
		t.Errorf("targets after delete = %d, want 1", got)
	}
}

func TestCreateTargetValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	cases := []iscsi.CreateTargetRequest{
		{},
		{Name: "t", IQN: "iqn.x", LUNID: 0, CHAPType: iscsi.CHAPClose},
		{Name: "t", IQN: "iqn.x", LUNID: 1, CHAPType: "bogus"},
		{Name: "t", IQN: "iqn.x", LUNID: 1, CHAPType: iscsi.CHAPCustom},
		{Name: "t", IQN: "iqn.x", LUNID: 1, CHAPType: iscsi.CHAPCustom, CHAP: iscsi.CHAPInfo{UserID: "u", Password: "p"}},
		{Name: "t", IQN: "iqn.x", LUNID: 1, CHAPType: iscsi.CHAPClose, CHAP: iscsi.CHAPInfo{UserID: "u", Password: "p"}},
	}
	for i, req := range cases {
		if err := iscsi.CreateTarget(context.Background(), c, req); err == nil {
			t.Errorf("case %d: nil error, want validation error", i)
		}
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}

func TestCreateTargetCustomCHAPSealsPassword(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := iscsi.CreateTarget(context.Background(), c, iscsi.CreateTargetRequest{
		Name: "target-chap", IQN: "iqn.2025-03.com.ugreen:target-chap.mock", LUNID: 1,
		CHAPType: iscsi.CHAPCustom,
		CHAP: iscsi.CHAPInfo{
			Type: iscsi.CHAPTypeOneWay, UserID: "user", Password: "supersecret123",
		},
	}); err != nil {
		t.Fatalf("CreateTarget: %v", err)
	}
	var raw struct {
		CHAPType string `json:"chap_type"`
		CHAPInfo struct {
			Type     int    `json:"type"`
			UserID   string `json:"userid"`
			Password string `json:"password"`
		} `json:"chap_info"`
	}
	if err := json.Unmarshal([]byte(s.LastISCSIBody("target/create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw.CHAPType != "custom" || raw.CHAPInfo.Type != 1 || raw.CHAPInfo.UserID != "user" {
		t.Errorf("chap = %+v, want custom one-way user", raw)
	}
	if raw.CHAPInfo.Password == "" || raw.CHAPInfo.Password == "supersecret123" {
		t.Errorf("password = %q, want a sealed value", raw.CHAPInfo.Password)
	}
	list, err := iscsi.ListTargets(context.Background(), c, 20)
	if err != nil {
		t.Fatalf("ListTargets: %v", err)
	}
	for _, target := range list {
		if target.Name == "target-chap" && (target.CHAPInfo.Password != "" || target.CHAPInfo.MutualPassword != "") {
			t.Errorf("target CHAP info = %+v, want no password fields", target.CHAPInfo)
		}
	}
}

func TestUpdateTargetDefaultsCustomCHAPType(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	current, err := iscsi.ListTargets(context.Background(), c, 20)
	if err != nil {
		t.Fatalf("ListTargets: %v", err)
	}
	req := iscsi.UpdateTargetRequestFromTarget(current[0])
	req.CHAPType = iscsi.CHAPCustom
	req.CHAP = iscsi.CHAPInfo{UserID: "user", Type: 0}
	if err := iscsi.UpdateTarget(context.Background(), c, current[0].ID, req); err != nil {
		t.Fatalf("UpdateTarget with type 0 custom CHAP: %v", err)
	}
}

func TestDeleteTargetWithLUNsWrongPassword(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	// Simulate a stale cached credential: the CLI restores the session with
	// the password from auth.json, which may no longer match the NAS.
	if err := c.RestoreSession(c.Session(), testUser, "wrong-password"); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	err := iscsi.DeleteTargetWithLUNs(context.Background(), c, 1)
	if err == nil {
		t.Fatal("DeleteTargetWithLUNs with wrong password: nil error, want 1101")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodePasswordVerify {
		t.Fatalf("error = %T %v, want code %d", err, err, client.CodePasswordVerify)
	}
	if got := s.ISCSITargetCount(); got != 1 {
		t.Errorf("targets = %d, want 1 (nothing deleted)", got)
	}
	if got := s.ISCSILUNCount(); got != 1 {
		t.Errorf("LUNs = %d, want 1 (nothing deleted)", got)
	}
}

func TestDeleteTargetWithLUNs(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := iscsi.DeleteTargetWithLUNs(context.Background(), c, 1); err != nil {
		t.Fatalf("DeleteTargetWithLUNs: %v", err)
	}
	if got := s.ISCSITargetCount(); got != 0 {
		t.Errorf("targets = %d, want 0", got)
	}
	if got := s.ISCSILUNCount(); got != 0 {
		t.Errorf("LUNs = %d, want 0 (deleted with the target)", got)
	}
}

func TestTargetHelpers(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	conns, err := iscsi.TargetConnections(ctx, c, "target1")
	if err != nil || len(conns) != 0 {
		t.Errorf("TargetConnections = %+v, %v; want empty", conns, err)
	}
	pred, err := iscsi.PredictTarget(ctx, c)
	if err != nil || pred.Name != "Target-2" || pred.IQN == "" {
		t.Errorf("PredictTarget = %+v, %v; want Target-2 with IQN", pred, err)
	}
	exists, err := iscsi.TargetExists(ctx, c, "target1", "iqn.2025-03.com.ugreen:target-1.mock")
	if err != nil || !exists.NameExist || !exists.IQNExist {
		t.Errorf("TargetExists = %+v, %v; want both true", exists, err)
	}
	page, err := iscsi.TargetPageIndex(ctx, c, 1, 20)
	if err != nil || page != 1 {
		t.Errorf("TargetPageIndex = %d, %v; want 1", page, err)
	}
}

func TestSettings(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	settings, err := iscsi.GetSettings(ctx, c)
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if settings.Port != 3260 || settings.IQNPrefix != "iqn.2025-03.com.ugreen" || settings.Type != 0 {
		t.Errorf("settings = %+v, want the captured defaults", settings)
	}

	if err := iscsi.SetSettings(ctx, c, iscsi.SettingsRequest{
		IQNPrefix: "iqn.2025-03.com.example", Port: 3261,
		CHAP: iscsi.CHAPInfo{Type: iscsi.CHAPTypeDisabled},
	}); err != nil {
		t.Fatalf("SetSettings: %v", err)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastISCSIBody("setting/set")), &raw); err != nil {
		t.Fatalf("set body is not JSON: %v", err)
	}
	if raw["iqn_prefix"] != "iqn.2025-03.com.example" || raw["port"] != float64(3261) {
		t.Errorf("set body = %v, want the request fields", raw)
	}
	updated, err := iscsi.GetSettings(ctx, c)
	if err != nil {
		t.Fatalf("GetSettings after set: %v", err)
	}
	if updated.Port != 3261 || updated.IQNPrefix != "iqn.2025-03.com.example" {
		t.Errorf("updated settings = %+v, want the new values", updated)
	}

	check, err := iscsi.CheckPort(ctx, c, 3261)
	if err != nil {
		t.Fatalf("CheckPort: %v", err)
	}
	if !check.IsAvailable || check.IsSystemReserved {
		t.Errorf("CheckPort = %+v, want available", check)
	}
}

func TestSettingsValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	cases := []iscsi.SettingsRequest{
		{},
		{IQNPrefix: "iqn.x", Port: 80},
		{IQNPrefix: "iqn.x", Port: 70000},
		{IQNPrefix: "iqn.x", Port: 3260, CHAP: iscsi.CHAPInfo{Type: 9}},
		{IQNPrefix: "iqn.x", Port: 3260, CHAP: iscsi.CHAPInfo{Type: iscsi.CHAPTypeOneWay}},
	}
	for i, req := range cases {
		if err := iscsi.SetSettings(context.Background(), c, req); err == nil {
			t.Errorf("case %d: nil error, want validation error", i)
		}
	}
	if _, err := iscsi.CheckPort(context.Background(), c, 0); err == nil {
		t.Error("CheckPort(0): nil error, want validation error")
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}

func TestSettingsReadModifyWriteKeepsCHAP(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	s.SetISCSISettings(map[string]any{
		"iqn_prefix": "iqn.2025-03.com.example", "port": 3260,
		"type": 1, "userid": "chapuser", "mutual_userid": "",
	})
	current, err := iscsi.GetSettings(ctx, c)
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	req := iscsi.SettingsRequestFromSettings(*current)
	req.Port = 3261
	if err := iscsi.SetSettings(ctx, c, req); err != nil {
		t.Fatalf("SetSettings port-only with CHAP on: %v", err)
	}
	updated, err := iscsi.GetSettings(ctx, c)
	if err != nil {
		t.Fatalf("GetSettings after set: %v", err)
	}
	if updated.Port != 3261 || updated.Type != 1 || updated.UserID != "chapuser" {
		t.Errorf("settings = %+v, want port change with CHAP preserved", updated)
	}
}

func TestServerErrors(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	cases := []struct {
		name     string
		endpoint string
		call     func() error
	}{
		{"lun list", "lun/list", func() error { _, err := iscsi.ListLUNs(ctx, c, 20); return err }},
		{"lun create", "lun/create", func() error {
			return iscsi.CreateLUN(ctx, c, iscsi.CreateLUNRequest{Name: "x", Size: 1, SizeType: "GB", VolumeName: "volume1", Type: "thin"})
		}},
		{"group list", "group/list", func() error { _, err := iscsi.ListGroups(ctx, c, 20); return err }},
		{"target list", "target/list", func() error { _, err := iscsi.ListTargets(ctx, c, 20); return err }},
		{"setting get", "setting/get", func() error { _, err := iscsi.GetSettings(ctx, c); return err }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s.SetISCSIError(tc.endpoint, client.CodeOperationFailed, "boom")
			defer s.SetISCSIError(tc.endpoint, 0, "")
			err := tc.call()
			if err == nil {
				t.Fatal("nil error, want the server error")
			}
			var ugosErr *client.Error
			if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeOperationFailed {
				t.Fatalf("error = %T %v, want code %d", err, err, client.CodeOperationFailed)
			}
		})
	}
}

func TestValidationErrorType(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	err := iscsi.CreateLUN(context.Background(), c, iscsi.CreateLUNRequest{})
	var ve *validate.Error
	if !errors.As(err, &ve) {
		t.Fatalf("error = %T %v, want *validate.Error", err, err)
	}
	if !strings.Contains(err.Error(), "name") {
		t.Errorf("error = %v, want the name field", err)
	}
}
