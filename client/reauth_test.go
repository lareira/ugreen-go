package client_test

// Re-auth tests (issue #6): on auth expiry (1024) the client re-logins
// automatically with the credentials from the last Login — single-flight,
// so concurrent requests share one re-login — and retries the request
// once. Run against the mock UGOS server, the single test seam of the SDK
// (docs/testing.md).

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
)

func TestReauthOnExpiredSession(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()

	// The request fails with 1024 server-side; the client re-logins with
	// the stored credentials and the retry succeeds — transparently.
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err != nil {
		t.Fatalf("Get after expiry: %v", err)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one re-login)", got)
	}
}

func TestIsLoggedInThenOperateRecovers(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()

	// The "check then operate" flow: IsLoggedIn reports the expiry, then
	// the caller proceeds with an operation. The operation must recover
	// via the automatic re-auth — not fail with 1010 because IsLoggedIn
	// dropped the session.
	ok, err := c.IsLoggedIn(context.Background())
	if err != nil {
		t.Fatalf("IsLoggedIn: %v", err)
	}
	if ok {
		t.Error("IsLoggedIn = true, want false for an expired session")
	}
	if err := c.Get(context.Background(), "/v1/test/echo", nil, nil); err != nil {
		t.Fatalf("Get after IsLoggedIn: %v", err)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one re-login)", got)
	}
}

func TestReauthTimeout(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	s.SetLoginDelay(500 * time.Millisecond)
	c := newTestClient(t, s, client.WithReauthTimeout(100*time.Millisecond))

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()

	// The re-login hangs server-side; the bounded re-auth must give up
	// instead of blocking the caller indefinitely.
	start := time.Now()
	err := c.Get(context.Background(), "/v1/test/echo", nil, nil)
	if err == nil {
		t.Fatal("Get: want error, got nil")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Get took %v, want the re-auth bound to fire promptly", elapsed)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one timed-out re-login)", got)
	}
}

func TestReauthRetriesWithBody(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	var bodies []string
	s.Handle("/test/echo-body", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		s.Success(w, map[string]any{"ok": true})
	})
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()

	if err := c.Post(context.Background(), "/v1/test/echo-body", map[string]any{"name": "reindex"}, nil); err != nil {
		t.Fatalf("Post after expiry: %v", err)
	}
	// The first attempt died on auth before reaching the route; the retry
	// carried the body.
	if len(bodies) != 1 || !strings.Contains(bodies[0], "reindex") {
		t.Errorf("bodies = %v, want one retried request with the body", bodies)
	}
}

func TestReauthSingleFlight(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	// Hold the re-login in flight deterministically: the login handler
	// blocks on release, then sleeps loginDelay before responding, so the
	// flight stays in-flight well past the waiters' reauth calls. The
	// initial login above must not wait, so the block is set after it.
	release := make(chan struct{})
	s.SetLoginBlock(release)
	s.SetLoginDelay(100 * time.Millisecond)
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })
	s.ExpireSessions()

	// The first request becomes the flight leader; its re-login blocks in
	// the mock. Wait until the re-login is in flight, then start the rest:
	// they all join the flight instead of racing to become a second leader
	// (a timing-window race that a plain delay would leave open).
	const n = 10
	var wg sync.WaitGroup
	errs := make(chan error, n)
	wg.Add(1)
	go func() {
		defer wg.Done()
		errs <- c.Get(context.Background(), "/v1/test/echo", nil, nil)
	}()
	waitLoginCount(t, s, 2) // initial login + the blocked re-login

	for i := 1; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- c.Get(context.Background(), "/v1/test/echo", nil, nil)
		}()
	}
	// Every request has been rejected with 1024: each goroutine is past
	// its HTTP round trip and about to call reauth, which joins the still
	// in-flight login. Only then release it.
	waitAuthExpired(t, s, n)
	releaseOnce.Do(func() { close(release) })
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("Get: %v", err)
		}
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one shared re-login)", got)
	}
}

// TestReauthExplicit verifies the exported Reauth: it re-authenticates
// with the stored credentials and leaves a valid session behind.
func TestReauthExplicit(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()

	if err := c.Reauth(context.Background()); err != nil {
		t.Fatalf("Reauth: %v", err)
	}
	ok, err := c.IsLoggedIn(context.Background())
	if err != nil {
		t.Fatalf("IsLoggedIn: %v", err)
	}
	if !ok {
		t.Error("IsLoggedIn = false after Reauth, want true")
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one re-login)", got)
	}
}

// TestReauthNoCredentials verifies that Reauth fails with
// ErrNoCredentials when nothing was stored: Login was never called, or a
// successful Logout cleared the credentials.
func TestReauthNoCredentials(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	// Never logged in.
	if err := c.Reauth(context.Background()); !errors.Is(err, client.ErrNoCredentials) {
		t.Errorf("Reauth without login = %v, want ErrNoCredentials", err)
	}

	// Logged in, then logged out: Logout clears the credentials.
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if err := c.Logout(context.Background()); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if err := c.Reauth(context.Background()); !errors.Is(err, client.ErrNoCredentials) {
		t.Errorf("Reauth after logout = %v, want ErrNoCredentials", err)
	}
	if got := s.LoginCount(); got != 1 {
		t.Errorf("LoginCount = %d, want 1 (no re-login without credentials)", got)
	}
}

// TestReauthJoinsAutomaticFlight verifies that an explicit Reauth shares
// the automatic re-auth's single-flight: a Do-based call recovering from
// 1024 and a concurrent Reauth must produce exactly one re-login.
func TestReauthJoinsAutomaticFlight(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	release := make(chan struct{})
	s.SetLoginBlock(release)
	s.SetLoginDelay(100 * time.Millisecond)
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })
	s.ExpireSessions()

	// The Get becomes the flight leader; its re-login blocks in the mock.
	// The Reauth callers join the same flight instead of starting a second
	// login.
	const n = 5
	var wg sync.WaitGroup
	errs := make(chan error, n+1) // 1 leader + n Reauth callers
	wg.Add(1)
	go func() {
		defer wg.Done()
		errs <- c.Get(context.Background(), "/v1/test/echo", nil, nil)
	}()
	waitLoginCount(t, s, 2) // initial login + the blocked re-login

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- c.Reauth(context.Background())
		}()
	}
	// The leader's request has been rejected with 1024 and the Reauth
	// callers are about to join the in-flight login. Only then release it.
	waitAuthExpired(t, s, 1)
	releaseOnce.Do(func() { close(release) })
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("call: %v", err)
		}
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one shared re-login)", got)
	}
}

// waitLoginCount polls until the mock has served want login requests,
// failing the test after a timeout.
func waitLoginCount(t *testing.T, s *mockugos.Server, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if s.LoginCount() >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("LoginCount never reached %d (got %d)", want, s.LoginCount())
}

// waitAuthExpired polls until the mock has rejected want requests with
// 1024, failing the test after a timeout.
func waitAuthExpired(t *testing.T, s *mockugos.Server, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if s.AuthExpiredCount() >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("AuthExpiredCount never reached %d (got %d)", want, s.AuthExpiredCount())
}

func TestReauthFailure(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	echoOK(s)
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	// The password changes server-side: the re-login fails with 1003.
	s.SetUser("admin", "new-password")
	s.ExpireSessions()

	err := c.Get(context.Background(), "/v1/test/echo", nil, nil)
	var authErr *client.AuthError
	if !errors.As(err, &authErr) {
		t.Fatalf("error = %T (%v), want *client.AuthError from the failed re-login", err, err)
	}
	if authErr.Code != client.CodeBadCredentials {
		t.Errorf("Code = %d, want %d (bad credentials)", authErr.Code, client.CodeBadCredentials)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (initial + one failed re-login)", got)
	}
}

func TestReauthRetriesOnce(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/flaky", func(w http.ResponseWriter, r *http.Request) {
		s.Error(w, 500, "internal error")
	})
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()

	// The first attempt dies on auth (1024), the retry reaches the route
	// and fails with 500. The client must not loop.
	err := c.Get(context.Background(), "/v1/test/flaky", nil, nil)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != 500 {
		t.Errorf("Code = %d, want 500", ugosErr.Code)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount = %d, want 2 (no retry loop)", got)
	}
}

func TestReauthNotTriggeredByOtherErrors(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/error", func(w http.ResponseWriter, r *http.Request) {
		s.Error(w, 500, "internal error")
	})
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	err := c.Get(context.Background(), "/v1/test/error", nil, nil)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != 500 {
		t.Fatalf("error = %v, want code 500", err)
	}
	if got := s.LoginCount(); got != 1 {
		t.Errorf("LoginCount = %d, want 1 (no re-login on non-auth errors)", got)
	}
}

func TestReauthNotTriggeredWithoutSession(t *testing.T) {
	s := mockugos.New(t)
	echoOK(s)
	c := newTestClient(t, s)

	// No session: the request goes out unsealed and fails with 1010, which
	// is not an expiry — no re-login (there are no credentials anyway).
	err := c.Get(context.Background(), "/v1/test/echo", nil, nil)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeTokenEmpty {
		t.Fatalf("error = %v, want code 1010", err)
	}
	if got := s.LoginCount(); got != 0 {
		t.Errorf("LoginCount = %d, want 0", got)
	}
}

func TestIsLoggedInDoesNotReauth(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	s.ExpireSessions()

	// IsLoggedIn is a session check, not an operation: it must report the
	// expiry without re-logging in.
	ok, err := c.IsLoggedIn(context.Background())
	if err != nil {
		t.Fatalf("IsLoggedIn: %v", err)
	}
	if ok {
		t.Error("IsLoggedIn = true, want false for an expired session")
	}
	if got := s.LoginCount(); got != 1 {
		t.Errorf("LoginCount = %d, want 1 (no re-login from IsLoggedIn)", got)
	}
}
