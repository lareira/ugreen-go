package users_test

// Users-domain tests (issue #13), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They assert the decoded
// shapes of the captured User Management endpoints and the error paths,
// including the password-sealed delete and the web UI's name/password
// validators.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/users"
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

	list, err := users.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("len(list) = %d, want 2", len(list))
	}
	byName := map[string]users.User{}
	for _, u := range list {
		byName[u.Username] = u
	}
	agent, ok := byName["agent"]
	if !ok {
		t.Fatalf("list missing agent: %+v", list)
	}
	if agent.UID != 1000 || agent.Role != "admin" {
		t.Errorf("agent = uid %d role %q, want uid 1000 role admin", agent.UID, agent.Role)
	}
	if len(agent.Groups) != 2 || agent.Groups[0].Name != "admin" || agent.Groups[1].Name != "users" {
		t.Errorf("agent groups = %+v, want admin, users", agent.Groups)
	}
	alice, ok := byName["alice"]
	if !ok {
		t.Fatalf("list missing alice: %+v", list)
	}
	if alice.Role != "users" || alice.Email != "a****e@example.com" {
		t.Errorf("alice = role %q email %q, want users/a****e@example.com", alice.Role, alice.Email)
	}
}

func TestGet(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	u, err := users.Get(context.Background(), c, 1000)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if u.UID != 1000 || u.Username != "agent" || u.Role != "admin" {
		t.Errorf("Get = %+v, want uid 1000 agent admin", u)
	}
	if !u.EnableHomeDir || u.DirQuota != 10 || u.Unit != 1 {
		t.Errorf("Get home fields = %+v, want enabled quota 10 unit 1", u)
	}
}

func TestGetNotFound(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := users.Get(context.Background(), c, 9999)
	if err == nil {
		t.Fatal("Get: nil error, want not found")
	}
	var nf *client.NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("Get error = %T %v, want *client.NotFoundError", err, err)
	}
}

func TestGetValidatesUID(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	_, err := users.Get(context.Background(), c, 0)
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

	uid, err := users.Create(context.Background(), c, users.CreateRequest{
		Username:    "bob",
		Password:    "Hunter2!",
		Email:       "bob@example.com",
		Description: "created by test",
		Role:        "users",
		Groups:      []string{"users"},
		DirQuota:    5,
		Unit:        1,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if uid != 1002 {
		t.Errorf("Create uid = %d, want 1002", uid)
	}
	if got := s.UserCountFor("name/check"); got != 1 {
		t.Errorf("name check calls = %d, want 1", got)
	}
	if got := s.UserCountFor("rule/password"); got != 1 {
		t.Errorf("password rule calls = %d, want 1", got)
	}
	if got := s.UserCountFor("create"); got != 1 {
		t.Errorf("create calls = %d, want 1", got)
	}
	body := s.LastUserBody("create")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v (%q)", err, body)
	}
	if raw["username"] != "bob" || raw["role"] != "users" || raw["email"] != "bob@example.com" {
		t.Errorf("create body = %v, want the request fields", raw)
	}
	if raw["password"] == "Hunter2!" || raw["password"] == "" {
		t.Errorf("create password = %v, want a sealed value", raw["password"])
	}
	if _, ok := raw["expire_time"]; ok {
		t.Errorf("create body has expire_time, want it omitted as the web UI does")
	}
	groups, ok := raw["groups"].([]any)
	if !ok || len(groups) != 1 {
		t.Fatalf("create groups = %v, want one name object", raw["groups"])
	}
	if g := groups[0].(map[string]any); g["name"] != "users" {
		t.Errorf("create group = %v, want name users", g)
	}

	list, err := users.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List after create: %v", err)
	}
	var bob *users.User
	for i := range list {
		if list[i].Username == "bob" {
			bob = &list[i]
		}
	}
	if bob == nil {
		t.Fatalf("created user missing from list: %+v", list)
	}
	if bob.Email != "b****b@example.com" || bob.Description != "created by test" || bob.DirQuota != 5 || bob.Unit != 1 {
		t.Errorf("created user = %+v, want the request fields", bob)
	}
	if len(bob.Groups) != 1 || bob.Groups[0].GID != 100 || bob.Groups[0].Name != "users" {
		t.Errorf("created groups = %+v, want gid 100 users", bob.Groups)
	}
}

func TestCreateUnitZeroIsMB(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	uid, err := users.Create(context.Background(), c, users.CreateRequest{
		Username: "bob", Password: "Hunter2!", Role: "users",
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := users.Get(context.Background(), c, uid)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Unit != users.UnitMB {
		t.Errorf("unit = %d, want %d (MB, the enum zero value)", got.Unit, users.UnitMB)
	}
}

func TestCreateUsernameExists(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := users.Create(context.Background(), c, users.CreateRequest{
		Username: "agent", Password: "Hunter2!", Role: "users",
	})
	if err == nil {
		t.Fatal("Create duplicate: nil error, want 1007")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeUsernameExists {
		t.Fatalf("Create duplicate error = %T %v, want code %d", err, err, client.CodeUsernameExists)
	}
	if got := s.UserCount(); got != 2 {
		t.Errorf("users = %d, want 2 (nothing created)", got)
	}
}

func TestCreateValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	cases := []struct {
		name string
		req  users.CreateRequest
	}{
		{"missing username", users.CreateRequest{Password: "Hunter2!", Role: "users"}},
		{"missing password", users.CreateRequest{Username: "bob", Role: "users"}},
		{"missing role", users.CreateRequest{Username: "bob", Password: "Hunter2!"}},
		{"bad role", users.CreateRequest{Username: "bob", Password: "Hunter2!", Role: "root"}},
		{"negative quota", users.CreateRequest{Username: "bob", Password: "Hunter2!", Role: "users", DirQuota: -1}},
		{"unknown unit", users.CreateRequest{Username: "bob", Password: "Hunter2!", Role: "users", Unit: 3}},
	}
	for _, tc := range cases {
		if _, err := users.Create(context.Background(), c, tc.req); err == nil {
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

	current, err := users.Get(context.Background(), c, 1000)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	req := users.UpdateRequestFromUser(*current)
	req.Description = "changed"
	req.Email = "changed@example.com"
	if err := users.Update(context.Background(), c, 1000, req); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := s.UserCountFor("edit"); got != 1 {
		t.Errorf("edit calls = %d, want 1", got)
	}
	body := s.LastUserBody("edit")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("edit body is not JSON: %v (%q)", err, body)
	}
	if raw["uid"] != float64(1000) || raw["username"] != "agent" || raw["description"] != "changed" {
		t.Errorf("edit body = %v, want the overlaid fields", raw)
	}
	if _, ok := raw["password"]; ok {
		t.Errorf("edit body has password, want it omitted when unchanged")
	}
	if raw["enable_home_dir"] != true || raw["dir_quota"] != float64(10) || raw["unit"] != float64(1) {
		t.Errorf("edit body = %v, want the unexposed fields preserved", raw)
	}

	updated, err := users.Get(context.Background(), c, 1000)
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}
	if updated.Description != "changed" || updated.Email != "c****d@example.com" {
		t.Errorf("updated user = %+v, want changed fields and a masked email", updated)
	}
}

func TestUpdatePreservesMaskedEmail(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	current, err := users.Get(context.Background(), c, 1001)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if current.Email != "a****e@example.com" {
		t.Fatalf("Get email = %q, want masked", current.Email)
	}
	req := users.UpdateRequestFromUser(*current)
	req.Description = "kept email"
	if err := users.Update(context.Background(), c, 1001, req); err != nil {
		t.Fatalf("Update: %v", err)
	}
	updated, err := users.Get(context.Background(), c, 1001)
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}
	if updated.Email != current.Email {
		t.Errorf("updated email = %q, want the masked value preserved (%q)", updated.Email, current.Email)
	}
	if got := s.UserEmail(1001); got != "alice@example.com" {
		t.Errorf("stored email = %q, want the original raw email preserved", got)
	}
}

func TestUpdatePassword(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	current, err := users.Get(context.Background(), c, 1001)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	req := users.UpdateRequestFromUser(*current)
	req.Password = "NewHunter2!"
	if err := users.Update(context.Background(), c, 1001, req); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := s.UserCountFor("rule/password"); got != 1 {
		t.Errorf("password rule calls = %d, want 1", got)
	}
	body := s.LastUserBody("edit")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("edit body is not JSON: %v", err)
	}
	if p, _ := raw["password"].(string); p == "" || p == "NewHunter2!" {
		t.Errorf("edit password = %q, want a sealed value", p)
	}
}

func TestUpdateValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	req := users.UpdateRequest{Username: "bob", Role: "users"}
	for _, uid := range []int{0, -1} {
		if err := users.Update(context.Background(), c, uid, req); err == nil {
			t.Errorf("Update(%d): nil error, want validation error", uid)
		}
	}
	if err := users.Update(context.Background(), c, 1000, users.UpdateRequest{Role: "users"}); err == nil {
		t.Error("Update without username: nil error, want validation error")
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}

func TestDelete(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := users.Delete(context.Background(), c, 1001); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := s.UserCountFor("delete"); got != 1 {
		t.Errorf("delete calls = %d, want 1", got)
	}
	body := s.LastUserBody("delete")
	var uids []int
	if err := json.Unmarshal([]byte(body), &uids); err != nil {
		t.Fatalf("delete body is not JSON: %v (%q)", err, body)
	}
	if len(uids) != 1 || uids[0] != 1001 {
		t.Errorf("delete body = %v, want [1001]", uids)
	}
	if got := s.UserCount(); got != 1 {
		t.Errorf("users after delete = %d, want 1", got)
	}
	if _, err := users.Get(context.Background(), c, 1001); err == nil {
		t.Error("Get after delete: nil error, want not found")
	}
}

func TestDeleteWrongPassword(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	// Simulate a stale cached credential: the CLI restores the session with
	// the password from auth.json, which may no longer match the NAS. The
	// delete then seals the stored (wrong) password and the NAS answers 1115.
	if err := c.RestoreSession(c.Session(), testUser, "wrong-password"); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	err := users.Delete(context.Background(), c, 1001)
	if err == nil {
		t.Fatal("Delete wrong password: nil error, want 1115")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeBadPassword {
		t.Fatalf("Delete error = %T %v, want code %d", err, err, client.CodeBadPassword)
	}
	if got := s.UserCount(); got != 2 {
		t.Errorf("users = %d, want 2 (nothing deleted)", got)
	}
}

func TestDeleteValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	before := s.RequestCount()

	if err := users.Delete(context.Background(), c, 0); err == nil {
		t.Error("Delete(0): nil error, want validation error")
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (validation before any request)", got, before)
	}
}

func TestDeleteNoCredentials(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)
	before := s.RequestCount()

	err := users.Delete(context.Background(), c, 1001)
	if !errors.Is(err, client.ErrNoCredentials) {
		t.Fatalf("Delete error = %v, want client.ErrNoCredentials", err)
	}
	if got := s.RequestCount(); got != before {
		t.Errorf("requests = %d, want %d (no request sent)", got, before)
	}
}

func TestCheckName(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	free, err := users.CheckName(context.Background(), c, "bob")
	if err != nil {
		t.Fatalf("CheckName(bob): %v", err)
	}
	if !free {
		t.Error("CheckName(bob) = false, want true")
	}
	taken, err := users.CheckName(context.Background(), c, "agent")
	if err != nil {
		t.Fatalf("CheckName(agent): %v", err)
	}
	if taken {
		t.Error("CheckName(agent) = true, want false")
	}
	if _, err := users.CheckName(context.Background(), c, ""); err == nil {
		t.Error("CheckName(\"\"): nil error, want validation error")
	}
}

func TestCheckPassword(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := users.CheckPassword(context.Background(), c, "bob", "Hunter2!"); err != nil {
		t.Fatalf("CheckPassword: %v", err)
	}
	body := s.LastUserBody("rule/password")
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		t.Fatalf("rule body is not JSON: %v", err)
	}
	if raw["username"] != "bob" {
		t.Errorf("rule username = %v, want bob", raw["username"])
	}
	if p, _ := raw["password"].(string); p == "" || p == "Hunter2!" {
		t.Errorf("rule password = %q, want a sealed value", p)
	}

	s.SetUserError("rule/password", client.CodeValidation, "Password does not meet the policy")
	err := users.CheckPassword(context.Background(), c, "bob", "weak")
	if err == nil {
		t.Fatal("CheckPassword rejected: nil error, want validation error")
	}
	var ve *client.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("CheckPassword error = %T %v, want *client.ValidationError", err, err)
	}
}
