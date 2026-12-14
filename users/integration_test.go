//go:build integration

package users_test

// Integration tests against a real NAS (issue #13), gated by the
// UGREEN_TEST_USERS env flag for the mutating test (docs/testing.md). Run
// manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	UGREEN_TEST_USERS=1 \
//	go test -tags=integration ./users/ -run TestUsersIntegration
//
// The mutating test creates a uniquely-prefixed local user
// (tfuser<ts>), exercises read/update/delete, and deletes it in a
// t.Cleanup registered before creation, so a failed or
// interrupted run cannot leave an account behind. Cleanup is registered
// before creation and resolves the uniquely-prefixed name if the create
// response was lost. The read-only test only
// lists users and reads the configured account.

import (
	"context"
	"crypto/aes"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/users"
)

// usersTestEnabled reports whether the mutating users integration test
// should run (UGREEN_TEST_USERS=1).
func usersTestEnabled() bool {
	return os.Getenv("UGREEN_TEST_USERS") == "1"
}

// usersIntegrationClient returns a logged-in client for the env-configured
// NAS, or skips the test when the env vars are absent.
func usersIntegrationClient(t *testing.T) *client.Client {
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

// decryptEmail decrypts a user's email_encrypted field the way the web UI
// does: AES-ECB with the key carried in the last 16 bytes of the blob and
// PKCS#7 padding. The integration test uses it to prove that a masked
// email sent back by read-modify-write preserves the real address.
func decryptEmail(t *testing.T, encoded string) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode email_encrypted: %v", err)
	}
	if len(raw) < 16 || len(raw)%16 != 0 {
		t.Fatalf("email_encrypted is %d bytes, want a multiple of 16 at least 16", len(raw))
	}
	key, ciphertext := raw[len(raw)-16:], raw[:len(raw)-16]
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatalf("email cipher: %v", err)
	}
	out := make([]byte, len(ciphertext))
	for i := 0; i < len(ciphertext); i += aes.BlockSize {
		block.Decrypt(out[i:i+aes.BlockSize], ciphertext[i:i+aes.BlockSize])
	}
	pad := int(out[len(out)-1])
	if pad == 0 || pad > aes.BlockSize {
		t.Fatalf("email padding = %d, want 1..%d", pad, aes.BlockSize)
	}
	return string(out[:len(out)-pad])
}

// findUser returns the user with the given uid, or nil.
func findUser(list []users.User, uid int) *users.User {
	for i := range list {
		if list[i].UID == uid {
			return &list[i]
		}
	}
	return nil
}

// TestUsersIntegrationReadOnly is the read-only users integration test:
// list the accounts and read the configured account. It runs whenever the
// NAS env vars are set.
func TestUsersIntegrationReadOnly(t *testing.T) {
	c := usersIntegrationClient(t)
	ctx := context.Background()

	list, err := users.List(ctx, c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("List: no users")
	}
	want := os.Getenv("UGREEN_USER")
	var self *users.User
	for i := range list {
		if list[i].Username == want {
			self = &list[i]
		}
	}
	if self == nil {
		t.Fatalf("List: configured user %q missing", want)
	}
	got, err := users.Get(ctx, c, self.UID)
	if err != nil {
		t.Fatalf("Get(%d): %v", self.UID, err)
	}
	if got.Username != want {
		t.Errorf("Get(%d).Username = %q, want %q", self.UID, got.Username, want)
	}
}

// TestUsersIntegration exercises create → list → get → update → delete
// against the real NAS. The account is uniquely prefixed and cleanup is
// registered before creation (bounded, and skipped once the
// test deletes the account itself).
func TestUsersIntegration(t *testing.T) {
	if !usersTestEnabled() {
		t.Skip("set UGREEN_TEST_USERS=1 to run users integration tests")
	}
	c := usersIntegrationClient(t)
	ctx := context.Background()
	password := os.Getenv("UGREEN_PASSWORD")

	stamp := time.Now().UnixNano()
	username := fmt.Sprintf("tfuser%d", stamp)
	newPassword := fmt.Sprintf("Tf-%d!Aa", stamp)
	email := fmt.Sprintf("tf-user-%d@example.com", stamp)
	description := fmt.Sprintf("tf-user-%d", stamp)

	// Cleanup is registered before creation, so an account created NAS-side
	// whose response is lost is still removed: when uid is still 0, resolve
	// the account by its unique username first.
	uid := 0
	deleted := false
	t.Cleanup(func() {
		if deleted {
			return
		}
		cctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		cleanupUID := uid
		if cleanupUID == 0 {
			list, err := users.List(cctx, c)
			if err != nil {
				t.Errorf("cleanup list %s: %v", username, err)
				return
			}
			for _, u := range list {
				if u.Username == username {
					cleanupUID = u.UID
					break
				}
			}
		}
		if cleanupUID == 0 {
			t.Logf("cleanup: %s was not created; nothing to delete", username)
			return
		}
		if err := users.Delete(cctx, c, cleanupUID, password); err != nil {
			t.Errorf("cleanup delete %s (uid %d): %v", username, cleanupUID, err)
		}
	})

	uid, err := users.Create(ctx, c, users.CreateRequest{
		Username: username, Password: newPassword,
		Email: email, Description: description, Role: users.RoleUser,
		Unit: users.UnitGB,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// List includes the created user.
	list, err := users.List(ctx, c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if findUser(list, uid) == nil {
		t.Fatalf("created user %s (uid %d) missing from list", username, uid)
	}

	// Read the created user.
	got, err := users.Get(ctx, c, uid)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Username != username || got.Description != description || got.Role != users.RoleUser {
		t.Errorf("Get = %+v, want username/description/role", got)
	}
	// The NAS masks email addresses on read (e.g. t****6@example.com).
	if !strings.Contains(got.Email, "@example.com") {
		t.Errorf("Get email = %q, want an example.com address", got.Email)
	}

	// The web UI's validators: the name is now taken, and the password
	// policy accepts the password used at creation.
	free, err := users.CheckName(ctx, c, username)
	if err != nil {
		t.Fatalf("CheckName(%s): %v", username, err)
	}
	if free {
		t.Errorf("CheckName(%s) = true, want false for an existing account", username)
	}
	if err := users.CheckPassword(ctx, c, username, newPassword); err != nil {
		t.Errorf("CheckPassword(%s): %v", username, err)
	}

	// Read-modify-write update: change only the description, sending the
	// masked email from Get back untouched. The server's encrypted email
	// must not change if it preserved the address.
	req := users.UpdateRequestFromUser(*got)
	req.Description = description + "-updated"
	if err := users.Update(ctx, c, uid, req); err != nil {
		t.Fatalf("Update: %v", err)
	}
	updated, err := users.Get(ctx, c, uid)
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}
	if updated.Description != req.Description {
		t.Errorf("updated user = %+v, want overlaid description", updated)
	}
	if updated.Email != got.Email {
		t.Errorf("masked email changed across a description-only update: %q -> %q", got.Email, updated.Email)
	}
	if got.EmailEncrypted == "" {
		t.Fatal("created user has no email_encrypted field")
	}
	if before, after := decryptEmail(t, got.EmailEncrypted), decryptEmail(t, updated.EmailEncrypted); after != before {
		t.Errorf("real email changed across a masked-email update: %q -> %q", before, after)
	} else if after != email {
		t.Errorf("real email = %q, want the created address %q", after, email)
	}
	if updated.Username != username || updated.Role != users.RoleUser {
		t.Errorf("updated user = %+v, want unexposed fields preserved", updated)
	}

	// A real email change still goes through.
	req = users.UpdateRequestFromUser(*updated)
	req.Email = fmt.Sprintf("tf-user-%d-updated@example.com", stamp)
	if err := users.Update(ctx, c, uid, req); err != nil {
		t.Fatalf("Update email: %v", err)
	}
	changed, err := users.Get(ctx, c, uid)
	if err != nil {
		t.Fatalf("Get after email update: %v", err)
	}
	if changed.Email == got.Email {
		t.Errorf("masked email = %q after an explicit change, want a different mask", changed.Email)
	}
	wantEmail := fmt.Sprintf("tf-user-%d-updated@example.com", stamp)
	if gotEmail := decryptEmail(t, changed.EmailEncrypted); gotEmail != wantEmail {
		t.Errorf("real email after explicit change = %q, want %q", gotEmail, wantEmail)
	}

	// Delete and confirm it is gone.
	if err := users.Delete(ctx, c, uid, password); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	deleted = true
	_, err = users.Get(ctx, c, uid)
	if err == nil {
		t.Fatal("Get after delete: nil error, want not found")
	}
	var nf *client.NotFoundError
	if !errors.As(err, &nf) && !strings.Contains(strings.ToLower(err.Error()), "not found") {
		t.Errorf("Get after delete error = %T %v, want not found", err, err)
	}
}
