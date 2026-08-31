package client_test

// Heartbeat tests for the client's connectivity probe (issue #50), run
// against the mock UGOS server — the single test seam of the SDK
// (docs/testing.md). The mock's built-in /verify/heartbeat endpoint records
// the request headers (HeartbeatHeaders), so these tests can assert the
// probe goes out without auth headers and needs no prior login.

import (
	"context"
	"errors"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
)

// assertNoAuthHeaders fails the test if the recorded heartbeat request
// carried any auth headers. It also fails if no heartbeat request was
// recorded, so the check cannot pass vacuously.
func assertNoAuthHeaders(t *testing.T, s *mockugos.Server) {
	t.Helper()
	hdr := s.HeartbeatHeaders()
	if hdr == nil {
		t.Fatal("no heartbeat request recorded")
	}
	if got := hdr.Get("x-ugreen-token"); got != "" {
		t.Errorf("x-ugreen-token header sent on a public request: %q", got)
	}
	if got := hdr.Get("x-ugreen-security-key"); got != "" {
		t.Errorf("x-ugreen-security-key header sent on a public request: %q", got)
	}
}

func TestHeartbeat(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)

	// No Login: the probe must work without a session.
	if err := c.Heartbeat(context.Background()); err != nil {
		t.Fatalf("Heartbeat: %v", err)
	}
	assertNoAuthHeaders(t, s)
}

func TestHeartbeatWithSession(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// Even with a session, the probe goes out unsealed.
	if err := c.Heartbeat(context.Background()); err != nil {
		t.Fatalf("Heartbeat: %v", err)
	}
	assertNoAuthHeaders(t, s)
}

func TestHeartbeatSurfacesEnvelopeError(t *testing.T) {
	s := mockugos.New(t)
	s.SetHeartbeatError(500, "internal error")
	c := newTestClient(t, s)

	err := c.Heartbeat(context.Background())
	if err == nil {
		t.Fatal("Heartbeat: want error, got nil")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != 500 {
		t.Errorf("Code = %d, want 500", ugosErr.Code)
	}
	if ugosErr.Msg != "internal error" {
		t.Errorf("Msg = %q, want internal error", ugosErr.Msg)
	}
}
