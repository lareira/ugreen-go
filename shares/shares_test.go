package shares_test

// Shared-folders-domain tests (issue #15), run against the mock UGOS
// server — the single test seam of the SDK (docs/testing.md). They assert
// the decoded shapes of the file manager's share endpoints, the access
// rules that reference users and groups, and the error paths, including
// the password-protected delete.

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/shares"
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

	list, err := shares.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("len(list) = %d, want 2", len(list))
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	media, family := list[0], list[1]
	if media.ID != 7 || media.Name != "media" || media.Path != "/volume1/media" {
		t.Errorf("media = %+v, want id 7 /volume1/media", media)
	}
	if media.Filesystem != "btrfs" || media.TimeBackup {
		t.Errorf("media filesystem/time_backup = %q/%t, want btrfs/false", media.Filesystem, media.TimeBackup)
	}
	if family.ID != 8 || family.Name != "family" || !family.TimeBackup {
		t.Errorf("family = %+v, want id 8 time-backup", family)
	}
}

func TestGet(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	info, err := shares.Get(context.Background(), c, 7)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if info.ID != 7 || info.Name != "media" || info.Path != "/volume1/media" {
		t.Errorf("info = %+v, want id 7 media", info)
	}
	if info.Volume != "/volume1" || info.Quota != 0 || info.Unit != shares.UnitGB {
		t.Errorf("info settings = %+v, want /volume1 quota 0 unit GB", info)
	}
	if !info.NoPermissionHide {
		t.Error("no_permission_hide = false, want true")
	}
}

func TestGetNotFound(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := shares.Get(context.Background(), c, 9999)
	if err == nil {
		t.Fatal("Get: nil error, want not found")
	}
	var nf *client.NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("Get error = %T %v, want *client.NotFoundError", err, err)
	}
}

func TestGetValidatesID(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	_, err := shares.Get(context.Background(), c, 0)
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

	req := shares.NewCreateRequest("/volume1", "scratch")
	req.Quota = 5
	req.Unit = shares.UnitGB
	req.DataCheck = true
	req.Permissions = []shares.Permission{
		{Type: shares.PrincipalUser, Name: "alice", Mask: shares.AccessRead},
		{Type: shares.PrincipalGroup, Name: "family", Mask: shares.AccessReadWrite},
	}
	created, err := shares.Create(context.Background(), c, req)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID != 9 || created.Name != "scratch" || created.Path != "/volume1/scratch" {
		t.Errorf("created = %+v, want id 9 /volume1/scratch", created)
	}
	if got := s.ShareCountFor("create"); got != 1 {
		t.Errorf("create calls = %d, want 1", got)
	}

	body := s.LastShareBody("create")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v (%q)", err, body)
	}
	if raw["volume"] != "/volume1" || raw["name"] != "scratch" {
		t.Errorf("create body = %v, want volume/name", raw)
	}
	if raw["quota"] != float64(5) || raw["unit"] != float64(shares.UnitGB) || raw["data_check"] != true {
		t.Errorf("create body = %v, want quota/unit/data_check", raw)
	}
	if raw["no_permission_hide"] != true || raw["enable_recycle"] != true || raw["allow_only_admin_recycle"] != true {
		t.Errorf("create defaults = %v, want the web UI's flags", raw)
	}
	if raw["open_encrypt"] != false || raw["encrypt_session_id"] != "" {
		t.Errorf("create encryption = %v/%v, want off", raw["open_encrypt"], raw["encrypt_session_id"])
	}
	perms, ok := raw["permissions"].([]any)
	if !ok || len(perms) != 2 {
		t.Fatalf("create permissions = %v, want two rules", raw["permissions"])
	}
	first := perms[0].(map[string]any)
	if first["type"] != "user" || first["name"] != "alice" || first["permission_mask"] != float64(shares.AccessRead) {
		t.Errorf("create permission = %v, want user alice read", first)
	}

	// The created share is listed and its ACL references the named user
	// and group.
	list, err := shares.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List after create: %v", err)
	}
	var found *shares.Share
	for i := range list {
		if list[i].ID == created.ID {
			found = &list[i]
		}
	}
	if found == nil || found.Name != "scratch" {
		t.Fatalf("created share missing from list: %+v", list)
	}
	acl, err := shares.GetACL(context.Background(), c, created.Path)
	if err != nil {
		t.Fatalf("GetACL: %v", err)
	}
	if got := groupMask(acl, "family"); got != shares.AccessReadWrite {
		t.Errorf("family group mask = %d, want rw", got)
	}
	if got := userMask(acl, "alice"); got != shares.AccessRead {
		t.Errorf("alice user mask = %d, want read", got)
	}
	if got := groupMask(acl, "admin"); got != shares.AccessReadWrite {
		t.Errorf("admin group mask = %d, want rw", got)
	}
}

func TestCreateUnknownPrincipal(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	req := shares.NewCreateRequest("/volume1", "scratch")
	req.Permissions = []shares.Permission{
		{Type: shares.PrincipalUser, Name: "ghost", Mask: shares.AccessRead},
	}
	_, err := shares.Create(context.Background(), c, req)
	if err == nil {
		t.Fatal("Create with unknown user: nil error, want 9999")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeOperationFailed {
		t.Fatalf("Create error = %T %v, want code %d", err, err, client.CodeOperationFailed)
	}
	if got := s.ShareCount(); got != 2 {
		t.Errorf("shares = %d, want 2 (nothing created)", got)
	}
}

func TestCreateDuplicateName(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := shares.Create(context.Background(), c, shares.NewCreateRequest("/volume1", "media"))
	if err == nil {
		t.Fatal("Create duplicate: nil error, want 9999")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeOperationFailed {
		t.Fatalf("Create error = %T %v, want code %d", err, err, client.CodeOperationFailed)
	}
}

func TestCreateValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	valid := func() shares.CreateRequest {
		return shares.NewCreateRequest("/volume1", "scratch")
	}
	cases := []struct {
		name string
		req  shares.CreateRequest
	}{
		{"missing volume", shares.CreateRequest{Name: "scratch", Unit: shares.UnitGB}},
		{"missing name", shares.CreateRequest{Volume: "/volume1", Unit: shares.UnitGB}},
		{"long name", func() shares.CreateRequest { r := valid(); r.Name = strings.Repeat("a", 81); return r }()},
		{"reserved name", func() shares.CreateRequest { r := valid(); r.Name = "Homes"; return r }()},
		{"leading at", func() shares.CreateRequest { r := valid(); r.Name = "@recycle"; return r }()},
		{"slash", func() shares.CreateRequest { r := valid(); r.Name = "a/b"; return r }()},
		{"negative quota", func() shares.CreateRequest { r := valid(); r.Quota = -1; return r }()},
		{"unknown unit", func() shares.CreateRequest { r := valid(); r.Unit = 3; return r }()},
		{"bad principal", func() shares.CreateRequest {
			r := valid()
			r.Permissions = []shares.Permission{{Type: "team", Name: "x", Mask: shares.AccessRead}}
			return r
		}()},
		{"bad mask", func() shares.CreateRequest {
			r := valid()
			r.Permissions = []shares.Permission{{Type: shares.PrincipalUser, Name: "alice", Mask: 3}}
			return r
		}()},
		{"read-reported mask is not written", func() shares.CreateRequest {
			r := valid()
			r.Permissions = []shares.Permission{{Type: shares.PrincipalUser, Name: "alice", Mask: shares.AccessReadReported}}
			return r
		}()},
	}
	for _, tc := range cases {
		if _, err := shares.Create(context.Background(), c, tc.req); err == nil {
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

	current, err := shares.Get(context.Background(), c, 7)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	req := shares.UpdateRequestFromInfo(*current)
	req.Quota = 5
	req.Unit = shares.UnitGB
	req.NetworkPlacesHide = true
	if err := shares.Update(context.Background(), c, 7, req); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := s.ShareCountFor("update"); got != 1 {
		t.Errorf("update calls = %d, want 1", got)
	}
	body := s.LastShareBody("update")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("update body is not JSON: %v (%q)", err, body)
	}
	if raw["id"] != float64(7) || raw["no_permission_hide"] != true {
		t.Errorf("update body = %v, want id and the top-level hide flag", raw)
	}
	if _, ok := raw["quota"]; ok {
		t.Errorf("update body has a top-level quota, want it nested: %v", raw)
	}
	nested, ok := raw["set_share_folder_info"].(map[string]any)
	if !ok {
		t.Fatalf("update body missing nested settings: %v", raw)
	}
	if nested["name"] != "media" || nested["volume"] != "/volume1" {
		t.Errorf("nested settings = %v, want name/volume preserved", nested)
	}
	if nested["quota"] != float64(5) || nested["unit"] != float64(shares.UnitGB) || nested["network_places_hide"] != true {
		t.Errorf("nested settings = %v, want the overlaid fields", nested)
	}
	if _, ok := nested["no_permission_hide"]; ok {
		t.Errorf("nested settings carry no_permission_hide, want it beside the settings")
	}

	updated, err := shares.Get(context.Background(), c, 7)
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}
	if updated.Quota != 5 || updated.Unit != shares.UnitGB || !updated.NetworkPlacesHide {
		t.Errorf("updated info = %+v, want the overlaid fields", updated)
	}
	// The update endpoint takes an empty permissions array; the access rules
	// must be left alone.
	acl, err := shares.GetACL(context.Background(), c, updated.Path)
	if err != nil {
		t.Fatalf("GetACL after update: %v", err)
	}
	if got := groupMask(acl, "family"); got != shares.AccessRead {
		t.Errorf("family group mask after update = %d, want read preserved", got)
	}
}

func TestUpdateValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	req := shares.UpdateRequest{Name: "media", Volume: "/volume1", Unit: shares.UnitGB}
	for _, id := range []int{0, -1} {
		if err := shares.Update(context.Background(), c, id, req); err == nil {
			t.Errorf("Update(%d): nil error, want validation error", id)
		}
	}
	if err := shares.Update(context.Background(), c, 7, shares.UpdateRequest{Volume: "/volume1", Unit: shares.UnitGB}); err == nil {
		t.Error("Update without name: nil error, want validation error")
	}
	if err := shares.Update(context.Background(), c, 7, shares.UpdateRequest{Name: "media", Unit: shares.UnitGB}); err == nil {
		t.Error("Update without volume: nil error, want validation error")
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}

func TestDelete(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := shares.Delete(context.Background(), c, "/volume1/media"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := s.ShareCountFor("delete"); got != 1 {
		t.Errorf("delete calls = %d, want 1", got)
	}
	if got := s.LastShareQuery("delete").Get("path"); got != "/volume1/media" {
		t.Errorf("delete path = %q, want /volume1/media", got)
	}
	if got := s.ShareCount(); got != 1 {
		t.Errorf("shares after delete = %d, want 1", got)
	}
	if _, err := shares.Get(context.Background(), c, 7); err == nil {
		t.Error("Get after delete: nil error, want not found")
	}
}

func TestDeleteWrongPassword(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	// Simulate a stale cached credential: the CLI restores the session with
	// the password from auth.json, which may no longer match the NAS.
	if err := c.RestoreSession(c.Session(), testUser, "wrong-password"); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	err := shares.Delete(context.Background(), c, "/volume1/media")
	if err == nil {
		t.Fatal("Delete wrong password: nil error, want 1115")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeBadPassword {
		t.Fatalf("Delete error = %T %v, want code %d", err, err, client.CodeBadPassword)
	}
	if got := s.ShareCount(); got != 2 {
		t.Errorf("shares = %d, want 2 (nothing deleted)", got)
	}
}

func TestDeleteValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	if err := shares.Delete(context.Background(), c, ""); err == nil {
		t.Error("Delete without path: nil error, want validation error")
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}

func TestDeleteNoCredentials(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)
	before := s.RequestCount()

	err := shares.Delete(context.Background(), c, "/volume1/media")
	if !errors.Is(err, client.ErrNoCredentials) {
		t.Fatalf("Delete error = %v, want client.ErrNoCredentials", err)
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (no request sent)", got, before)
	}
}

func TestGetACL(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	acl, err := shares.GetACL(context.Background(), c, "/volume1/media")
	if err != nil {
		t.Fatalf("GetACL: %v", err)
	}
	if got := s.LastShareQuery("acl").Get("path"); got != "/volume1/media" {
		t.Errorf("acl path = %q, want /volume1/media", got)
	}
	if got := groupMask(acl, "admin"); got != shares.AccessReadWrite {
		t.Errorf("admin mask = %d, want rw", got)
	}
	if got := groupMask(acl, "family"); got != shares.AccessRead {
		t.Errorf("family mask = %d, want read", got)
	}
	alice := findUser(acl, "alice")
	if alice == nil {
		t.Fatalf("alice missing from ACL: %+v", acl.Groups)
	}
	if alice.SelectPermissions != shares.AccessInherit || alice.PermissionMask != shares.AccessRead {
		t.Errorf("alice masks = select %d effective %d, want inherit/read", alice.SelectPermissions, alice.PermissionMask)
	}
	if acl.TotalUsers != 2 {
		t.Errorf("total_users = %d, want 2", acl.TotalUsers)
	}
	if !acl.NoPermissionHide {
		t.Error("no_permission_hide = false, want true")
	}
}

func TestSetPermissions(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	changes := []shares.Permission{
		{Type: shares.PrincipalGroup, Name: "family", Mask: shares.AccessReadWrite},
		{Type: shares.PrincipalUser, Name: "alice", Mask: shares.AccessNone},
	}
	if err := shares.SetPermissions(context.Background(), c, "/volume1/media", changes); err != nil {
		t.Fatalf("SetPermissions: %v", err)
	}
	if got := s.ShareCountFor("acl/set"); got != 1 {
		t.Errorf("acl set calls = %d, want 1", got)
	}
	body := s.LastShareBody("acl/set")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("acl set body is not JSON: %v (%q)", err, body)
	}
	if raw["path"] != "/volume1/media" {
		t.Errorf("acl set path = %v, want /volume1/media", raw["path"])
	}
	perms, ok := raw["permissions"].([]any)
	if !ok || len(perms) != 2 {
		t.Fatalf("acl set permissions = %v, want two rules", raw["permissions"])
	}
	if p := perms[1].(map[string]any); p["type"] != "user" || p["name"] != "alice" || p["permission_mask"] != float64(shares.AccessNone) {
		t.Errorf("acl set permission = %v, want user alice none", p)
	}

	acl, err := shares.GetACL(context.Background(), c, "/volume1/media")
	if err != nil {
		t.Fatalf("GetACL after set: %v", err)
	}
	if got := groupMask(acl, "family"); got != shares.AccessReadWrite {
		t.Errorf("family group mask = %d, want rw", got)
	}
	if got := userSelect(acl, "alice"); got != shares.AccessNone {
		t.Errorf("alice select mask = %d, want none", got)
	}
	if got := userMask(acl, "alice"); got != shares.AccessNone {
		t.Errorf("alice effective mask = %d, want none", got)
	}
}

func TestSetPermissionsValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	if err := shares.SetPermissions(context.Background(), c, "", []shares.Permission{
		{Type: shares.PrincipalUser, Name: "alice", Mask: shares.AccessRead},
	}); err == nil {
		t.Error("SetPermissions without path: nil error, want validation error")
	}
	if err := shares.SetPermissions(context.Background(), c, "/volume1/media", nil); err == nil {
		t.Error("SetPermissions without rules: nil error, want validation error")
	}
	if err := shares.SetPermissions(context.Background(), c, "/volume1/media", []shares.Permission{
		{Type: "team", Name: "x", Mask: shares.AccessRead},
	}); err == nil {
		t.Error("SetPermissions with a bad type: nil error, want validation error")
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
			_, err := shares.List(ctx, c)
			return err
		}},
		{"get", "get", func() error {
			_, err := shares.Get(ctx, c, 7)
			return err
		}},
		{"create", "create", func() error {
			_, err := shares.Create(ctx, c, shares.NewCreateRequest("/volume1", "scratch"))
			return err
		}},
		{"update", "update", func() error {
			return shares.Update(ctx, c, 7, shares.UpdateRequest{Name: "media", Volume: "/volume1", Unit: shares.UnitGB})
		}},
		{"delete", "delete", func() error {
			return shares.Delete(ctx, c, "/volume1/media")
		}},
		{"acl", "acl", func() error {
			_, err := shares.GetACL(ctx, c, "/volume1/media")
			return err
		}},
		{"acl set", "acl/set", func() error {
			return shares.SetPermissions(ctx, c, "/volume1/media", []shares.Permission{
				{Type: shares.PrincipalUser, Name: "alice", Mask: shares.AccessRead},
			})
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s.SetShareError(tc.endpoint, client.CodeOperationFailed, "boom")
			defer s.SetShareError(tc.endpoint, 0, "")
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

// groupMask returns the group's select mask, or -2 when the group is
// missing.
func groupMask(acl *shares.ACL, name string) int {
	for _, g := range acl.Groups {
		if g.Name == name {
			return g.SelectPermissions
		}
	}
	return -2
}

// findUser returns the named user from anywhere in the ACL, or nil.
func findUser(acl *shares.ACL, name string) *shares.ACLUser {
	return acl.User(name)
}

// userSelect returns the named user's select mask, or -2 when missing.
func userSelect(acl *shares.ACL, name string) int {
	if u := findUser(acl, name); u != nil {
		return u.SelectPermissions
	}
	return -2
}

// userMask returns the named user's effective mask, or -2 when missing.
func userMask(acl *shares.ACL, name string) int {
	if u := findUser(acl, name); u != nil {
		return u.PermissionMask
	}
	return -2
}
