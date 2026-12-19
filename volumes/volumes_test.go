package volumes_test

// Volumes-domain tests (issue #17), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They assert the
// decoded shapes of the captured volume endpoints and the error paths,
// including the password-protected delete.

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/validate"
	"github.com/lareira/ugreen-go/volumes"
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

	vols, err := volumes.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(vols) != 1 {
		t.Fatalf("len = %d, want 1", len(vols))
	}
	v := vols[0]
	// The default volume, as captured from the real NAS.
	if v.Name != "volume1" || v.Label != "Volume 1" {
		t.Errorf("name/label = %q/%q, want volume1/Volume 1", v.Name, v.Label)
	}
	if v.PoolName != "pool1" || v.Filesystem != "ext4" {
		t.Errorf("pool/filesystem = %q/%q, want pool1/ext4", v.PoolName, v.Filesystem)
	}
	if v.MountPath != "/volume1" {
		t.Errorf("mntpath = %q, want /volume1", v.MountPath)
	}
	if v.Total <= 0 || v.Used < 0 || v.Available <= 0 {
		t.Errorf("sizes = %d/%d/%d, want total/available > 0", v.Total, v.Used, v.Available)
	}
	if !v.ReadyToUse {
		t.Error("ready_to_use = false, want true")
	}
}

func TestListError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetVolumeListError(client.CodeAuthExpired, "auth expired")

	_, err := volumes.List(context.Background(), c)
	if err == nil {
		t.Fatal("List: nil error, want *client.AuthError")
	}
	var authErr *client.AuthError
	if !errors.As(err, &authErr) {
		t.Fatalf("List error = %v, want *client.AuthError", err)
	}
}

func TestNextName(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	name, err := volumes.NextName(context.Background(), c)
	if err != nil {
		t.Fatalf("NextName: %v", err)
	}
	if name != "Volume 2" {
		t.Errorf("name = %q, want Volume 2", name)
	}
}

func TestCreate(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	req := volumes.CreateRequest{}
	req.Pool = "pool1"
	req.Storage.Size = "17GB"
	req.Storage.Filesystem = "ext4"
	if err := volumes.Create(context.Background(), c, req); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got := s.VolumeCreateCount(); got != 1 {
		t.Errorf("create count = %d, want 1", got)
	}
	if got := s.VolumeCount(); got != 2 {
		t.Errorf("volume count = %d, want 2", got)
	}
	// The created volume appears in the list.
	vols, err := volumes.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var created *volumes.Volume
	for i := range vols {
		if vols[i].Name == "volume2" {
			created = &vols[i]
		}
	}
	if created == nil {
		t.Fatal("created volume volume2 not in list")
	}
	if created.Filesystem != "ext4" || created.PoolName != "pool1" {
		t.Errorf("created = %+v, want ext4 on pool1", created)
	}
}

func TestCreateValidates(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	// Empty pool: no request is sent (issue #8).
	err := volumes.Create(context.Background(), c, volumes.CreateRequest{})
	var verr *validate.Error
	if !errors.As(err, &verr) {
		t.Fatalf("Create error = %v, want *validate.Error", err)
	}
	if got := s.VolumeCreateCount(); got != 0 {
		t.Errorf("create count = %d, want 0 (no request sent)", got)
	}
}

func TestCreateError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetVolumeCreateError(client.CodeValidation, "Parameter error!")

	req := volumes.CreateRequest{}
	req.Pool = "pool1"
	req.Storage.Size = "17GB"
	req.Storage.Filesystem = "ext4"
	err := volumes.Create(context.Background(), c, req)
	var verr *client.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("Create error = %v, want *client.ValidationError", err)
	}
}

func TestDelete(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	// Create a second volume, then delete it with the correct password.
	req := volumes.CreateRequest{}
	req.Pool = "pool1"
	req.Storage.Size = "17GB"
	req.Storage.Filesystem = "ext4"
	if err := volumes.Create(context.Background(), c, req); err != nil {
		t.Fatalf("Create: %v", err)
	}
	vols, err := volumes.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var target *volumes.Volume
	for i := range vols {
		if vols[i].Name == "volume2" {
			target = &vols[i]
		}
	}
	if target == nil {
		t.Fatal("volume2 not found")
	}

	if err := volumes.Delete(context.Background(), c, target.Device); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if got := s.VolumeDeleteCount(); got != 1 {
		t.Errorf("delete count = %d, want 1", got)
	}
	if got := s.VolumeCount(); got != 1 {
		t.Errorf("volume count = %d, want 1", got)
	}
}

func TestDeleteWrongPassword(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	vols, err := volumes.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	// Simulate a stale cached credential: the CLI restores the session with
	// the password from auth.json, which may no longer match the NAS.
	if err := c.RestoreSession(c.Session(), testUser, "wrong-password"); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	err = volumes.Delete(context.Background(), c, vols[0].Device)
	var badPass *client.Error
	if !errors.As(err, &badPass) {
		t.Fatalf("Delete error = %v, want *client.Error", err)
	}
	if badPass.Code != client.CodeBadPassword {
		t.Errorf("code = %d, want %d (incorrect password)", badPass.Code, client.CodeBadPassword)
	}
	// The volume is still there.
	if got := s.VolumeCount(); got != 1 {
		t.Errorf("volume count = %d, want 1 (delete must not succeed)", got)
	}
}

func TestDeleteStaleKey(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	// A password sealed with a stale key cannot be decrypted: the real
	// NAS answers 1006 "Password decryption failed!" (captured from UGOS
	// Pro 1.17.0.0095). The mock simulates it by serving a different
	// /verify/check key than its own.
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	s.SetCheckKey(other)

	vols, err := volumes.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	err = volumes.Delete(context.Background(), c, vols[0].Device)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("Delete error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodePasswordDecrypt {
		t.Errorf("code = %d, want %d (password decryption failed)", ugosErr.Code, client.CodePasswordDecrypt)
	}
	// The volume is still there.
	if got := s.VolumeCount(); got != 1 {
		t.Errorf("volume count = %d, want 1 (delete must not succeed)", got)
	}
}

func TestDeleteValidates(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	err := volumes.Delete(context.Background(), c, "")
	var verr *validate.Error
	if !errors.As(err, &verr) {
		t.Fatalf("Delete error = %v, want *validate.Error", err)
	}
	if got := s.VolumeDeleteCount(); got != 0 {
		t.Errorf("delete count = %d, want 0 (no request sent)", got)
	}
}

func TestDeleteNoSession(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)

	err := volumes.Delete(context.Background(), c, "/dev/mapper/foo")
	if !errors.Is(err, client.ErrNoCredentials) {
		t.Fatalf("Delete error = %v, want client.ErrNoCredentials", err)
	}
	if got := s.VolumeDeleteCount(); got != 0 {
		t.Errorf("delete count = %d, want 0 (no request sent)", got)
	}
}

func TestUsage(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	usage, err := volumes.Usage(context.Background(), c, "pool1", "volume1")
	if err != nil {
		t.Fatalf("Usage: %v", err)
	}
	if usage.Total <= 0 || usage.Available <= 0 {
		t.Errorf("sizes = %d/%d, want total/available > 0", usage.Total, usage.Available)
	}
	if !usage.Finished {
		t.Error("finished = false, want true")
	}
}

func TestUsageValidates(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := volumes.Usage(context.Background(), c, "", "")
	var verr *validate.Error
	if !errors.As(err, &verr) {
		t.Fatalf("Usage error = %v, want *validate.Error", err)
	}
}

func TestUsageError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetVolumeUsageError(client.CodeNotFound, "not found")

	_, err := volumes.Usage(context.Background(), c, "pool1", "volume1")
	var nfErr *client.NotFoundError
	if !errors.As(err, &nfErr) {
		t.Fatalf("Usage error = %v, want *client.NotFoundError", err)
	}
}
