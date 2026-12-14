package groups_test

// Groups-domain tests (issue #14), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They assert the decoded
// shapes of the Control Panel's group endpoints, membership that
// references users, and the error paths.

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/groups"
	"github.com/lareira/ugreen-go/internal/mockugos"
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

func TestList(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	list, err := groups.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("len(list) = %d, want 2", len(list))
	}
	sort.Slice(list, func(i, j int) bool { return list[i].GID < list[j].GID })
	family, ops := list[0], list[1]
	if family.GID != 1000 || family.Name != "family" || family.Description != "household accounts" {
		t.Errorf("family = %+v, want gid 1000 family", family)
	}
	if got := family.MemberNames(); strings.Join(got, ",") != "alice" {
		t.Errorf("family members = %v, want alice", got)
	}
	if family.Members[0].UID != 1001 {
		t.Errorf("family alice uid = %d, want 1001", family.Members[0].UID)
	}
	if ops.GID != 1001 || ops.Name != "ops" {
		t.Errorf("ops = %+v, want gid 1001 ops", ops)
	}
	if got := ops.MemberNames(); strings.Join(got, ",") != "agent,alice" {
		t.Errorf("ops members = %v, want agent,alice", got)
	}
}

func TestGet(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	g, err := groups.Get(context.Background(), c, 1000)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if g.GID != 1000 || g.Name != "family" || g.Description != "household accounts" {
		t.Errorf("Get = %+v, want gid 1000 family", g)
	}
	if got := g.MemberNames(); strings.Join(got, ",") != "alice" {
		t.Errorf("Get members = %v, want alice", got)
	}
}

func TestGetNotFound(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := groups.Get(context.Background(), c, 9999)
	if err == nil {
		t.Fatal("Get: nil error, want not found")
	}
	var nf *client.NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("Get error = %T %v, want *client.NotFoundError", err, err)
	}
}

func TestGetValidatesGID(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	_, err := groups.Get(context.Background(), c, 0)
	if err == nil {
		t.Fatal("Get(0): nil error, want validation error")
	}
	var ve *validate.Error
	if !errors.As(err, &ve) {
		t.Fatalf("Get(0) error = %T %v, want *validate.Error", err, err)
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before the request)", got, before)
	}
}

func TestCreate(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	gid, err := groups.Create(context.Background(), c, groups.CreateRequest{
		Name:        "devs",
		Description: "engineers",
		Members:     []string{"agent", "alice"},
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if gid != 1002 {
		t.Errorf("Create gid = %d, want 1002", gid)
	}
	if got := s.GroupCountFor("create"); got != 1 {
		t.Errorf("create calls = %d, want 1", got)
	}
	body := s.LastGroupBody("create")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v (%q)", err, body)
	}
	if raw["groupname"] != "devs" || raw["description"] != "engineers" {
		t.Errorf("create body = %v, want the request fields", raw)
	}
	users, ok := raw["users"].([]any)
	if !ok || len(users) != 2 {
		t.Fatalf("create users = %v, want two members", raw["users"])
	}
	if u := users[0].(map[string]any); u["name"] != "agent" {
		t.Errorf("create user = %v, want name agent", u)
	}

	list, err := groups.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List after create: %v", err)
	}
	created := findGroup(list, gid)
	if created == nil {
		t.Fatalf("created group %d missing from list: %+v", gid, list)
	}
	if created.Name != "devs" || created.Description != "engineers" {
		t.Errorf("created group = %+v, want the request fields", created)
	}
	if got := created.MemberNames(); strings.Join(got, ",") != "agent,alice" {
		t.Errorf("created members = %v, want agent,alice", got)
	}
	if created.Members[1].UID != 1001 {
		t.Errorf("created alice uid = %d, want 1001", created.Members[1].UID)
	}
}

func TestCreateUnknownMember(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := groups.Create(context.Background(), c, groups.CreateRequest{
		Name: "devs", Members: []string{"ghost"},
	})
	if err == nil {
		t.Fatal("Create with unknown member: nil error, want 9999")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeOperationFailed {
		t.Fatalf("Create error = %T %v, want code %d", err, err, client.CodeOperationFailed)
	}
	if got := s.GroupCount(); got != 2 {
		t.Errorf("groups = %d, want 2 (nothing created)", got)
	}
}

func TestCreateValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	cases := []struct {
		name string
		req  groups.CreateRequest
	}{
		{"missing name", groups.CreateRequest{}},
		{"long name", groups.CreateRequest{Name: strings.Repeat("a", 65)}},
		{"numeric name", groups.CreateRequest{Name: "1234"}},
		{"reserved name", groups.CreateRequest{Name: "Admin"}},
		{"leading dash", groups.CreateRequest{Name: "-devs"}},
		{"surrounding space", groups.CreateRequest{Name: "devs "}},
		{"long description", groups.CreateRequest{Name: "devs", Description: strings.Repeat("d", 65)}},
	}
	for _, tc := range cases {
		if _, err := groups.Create(context.Background(), c, tc.req); err == nil {
			t.Errorf("%s: nil error, want validation error", tc.name)
		}
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}

func TestUpdate(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	current, err := groups.Get(context.Background(), c, 1000)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	req := groups.UpdateRequestFromGroup(*current)
	req.Description = "changed"
	req.Members = []string{"agent", "alice"}
	if err := groups.Update(context.Background(), c, 1000, req); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := s.GroupCountFor("edit"); got != 1 {
		t.Errorf("edit calls = %d, want 1", got)
	}
	body := s.LastGroupBody("edit")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("edit body is not JSON: %v (%q)", err, body)
	}
	if raw["gid"] != float64(1000) || raw["groupname"] != "family" || raw["description"] != "changed" {
		t.Errorf("edit body = %v, want the overlaid fields", raw)
	}
	if users, ok := raw["users"].([]any); !ok || len(users) != 2 {
		t.Errorf("edit users = %v, want two members", raw["users"])
	}

	updated, err := groups.Get(context.Background(), c, 1000)
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}
	if updated.Description != "changed" {
		t.Errorf("updated description = %q, want changed", updated.Description)
	}
	if got := updated.MemberNames(); strings.Join(got, ",") != "agent,alice" {
		t.Errorf("updated members = %v, want agent,alice", got)
	}
}

func TestUpdateValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	req := groups.UpdateRequest{Name: "devs"}
	for _, gid := range []int{0, -1} {
		if err := groups.Update(context.Background(), c, gid, req); err == nil {
			t.Errorf("Update(%d): nil error, want validation error", gid)
		}
	}
	if err := groups.Update(context.Background(), c, 1000, groups.UpdateRequest{}); err == nil {
		t.Error("Update without name: nil error, want validation error")
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}

func TestDelete(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := groups.Delete(context.Background(), c, 1000); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := s.GroupCountFor("delete"); got != 1 {
		t.Errorf("delete calls = %d, want 1", got)
	}
	body := s.LastGroupBody("delete")
	var gids []int
	if err := json.Unmarshal([]byte(body), &gids); err != nil {
		t.Fatalf("delete body is not JSON: %v (%q)", err, body)
	}
	if len(gids) != 1 || gids[0] != 1000 {
		t.Errorf("delete body = %v, want [1000]", gids)
	}
	if got := s.GroupCount(); got != 1 {
		t.Errorf("groups after delete = %d, want 1", got)
	}
	if _, err := groups.Get(context.Background(), c, 1000); err == nil {
		t.Error("Get after delete: nil error, want not found")
	}
}

func TestDeleteValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	if err := groups.Delete(context.Background(), c, 0); err == nil {
		t.Error("Delete(0): nil error, want validation error")
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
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
		{"list", "list", func() error {
			_, err := groups.List(ctx, c)
			return err
		}},
		{"get", "get", func() error {
			_, err := groups.Get(ctx, c, 1000)
			return err
		}},
		{"create", "create", func() error {
			_, err := groups.Create(ctx, c, groups.CreateRequest{Name: "devs"})
			return err
		}},
		{"edit", "edit", func() error {
			return groups.Update(ctx, c, 1000, groups.UpdateRequest{Name: "family"})
		}},
		{"delete", "delete", func() error {
			return groups.Delete(ctx, c, 1000)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s.SetGroupError(tc.endpoint, client.CodeOperationFailed, "boom")
			defer s.SetGroupError(tc.endpoint, 0, "")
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

// findGroup returns the group with the given gid, or nil.
func findGroup(list []groups.Group, gid int) *groups.Group {
	for i := range list {
		if list[i].GID == gid {
			return &list[i]
		}
	}
	return nil
}
