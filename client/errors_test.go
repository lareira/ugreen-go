package client_test

// Typed error tests (issue #6): the client maps UGOS envelope codes to
// typed errors that preserve the raw code and are matchable with
// errors.As, surfaces the debug field, and classifies retryable failures
// (auth expiry, network errors). Run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md).

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
)

// errorRoute registers a protected route that fails with the given UGOS
// code, message, and debug field.
func errorRoute(s *mockugos.Server, code int, msg, debug string) {
	s.Handle("/test/error", func(w http.ResponseWriter, r *http.Request) {
		if debug != "" {
			s.ErrorDebug(w, code, msg, debug)
			return
		}
		s.Error(w, code, msg)
	})
}

// assertTyped asserts err is a typed UGOS error: it matches T via
// errors.As, and the raw code is preserved and reachable through the
// generic *client.Error.
func assertTyped[T error](t *testing.T, err error, code int) {
	t.Helper()
	if err == nil {
		t.Fatal("want error, got nil")
	}
	var typed T
	if !errors.As(err, &typed) {
		t.Fatalf("error = %T (%v), want errors.As match for %T", err, err, typed)
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T (%v), want errors.As match for *client.Error", err, err)
	}
	if ugosErr.Code != code {
		t.Errorf("Code = %d, want %d", ugosErr.Code, code)
	}
}

func TestTypedErrors(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	// 1003 bad credentials → *AuthError.
	_, err := c.Login(context.Background(), "admin", "wrong-password")
	assertTyped[*client.AuthError](t, err, client.CodeBadCredentials)

	// 1010 token empty → *AuthError.
	err = c.Get(context.Background(), "/v1/test/error", nil, nil)
	assertTyped[*client.AuthError](t, err, client.CodeTokenEmpty)

	// 404 not found → *NotFoundError.
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	err = c.Get(context.Background(), "/v1/no/such/route", nil, nil)
	assertTyped[*client.NotFoundError](t, err, client.CodeNotFound)

	// 400 validation → *ValidationError.
	errorRoute(s, client.CodeValidation, "invalid input", "")
	err = c.Get(context.Background(), "/v1/test/error", nil, nil)
	assertTyped[*client.ValidationError](t, err, client.CodeValidation)

	// 5000 task failed → *TaskFailedError.
	errorRoute(s, client.CodeTaskFailed, "task failed", "")
	err = c.Get(context.Background(), "/v1/test/error", nil, nil)
	assertTyped[*client.TaskFailedError](t, err, client.CodeTaskFailed)

	// Unknown code → plain *Error.
	errorRoute(s, 500, "internal error", "")
	err = c.Get(context.Background(), "/v1/test/error", nil, nil)
	assertTyped[*client.Error](t, err, 500)

	// 1024 auth expired → *AuthError. Logout does not re-authenticate, so
	// the raw 1024 surfaces.
	s.ExpireSessions()
	err = c.Logout(context.Background())
	assertTyped[*client.AuthError](t, err, client.CodeAuthExpired)
}

func TestHTTPErrorStatusWithEnvelope(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/http-error", func(w http.ResponseWriter, r *http.Request) {
		s.ErrorWithStatus(w, http.StatusBadRequest, client.CodeValidation, "Parameter error!")
	})
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	// An HTTP error status that still carries an error envelope must
	// surface the envelope's typed error, not a generic *Error with the
	// HTTP status as code.
	err := c.Get(context.Background(), "/v1/test/http-error", nil, nil)
	var ve *client.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("error = %T (%v), want *client.ValidationError", err, err)
	}
	if ve.Code != client.CodeValidation {
		t.Errorf("Code = %d, want %d", ve.Code, client.CodeValidation)
	}
}

func TestHTTPErrorStatusWithoutEnvelope(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	s.Handle("/test/http-error", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	})
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	// A non-envelope body falls back to the bare HTTP status.
	err := c.Get(context.Background(), "/v1/test/http-error", nil, nil)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Code != http.StatusInternalServerError {
		t.Errorf("Code = %d, want %d", ugosErr.Code, http.StatusInternalServerError)
	}
}

func TestErrorDebugField(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	errorRoute(s, client.CodeValidation, "invalid input", "field 'name' is required")
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	err := c.Get(context.Background(), "/v1/test/error", nil, nil)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %T, want *client.Error", err)
	}
	if ugosErr.Debug != "field 'name' is required" {
		t.Errorf("Debug = %q, want the envelope's debug field", ugosErr.Debug)
	}
	if !strings.Contains(err.Error(), "field 'name' is required") {
		t.Errorf("Error() = %q, want the debug field surfaced", err)
	}
}

func TestRetryable(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	// 1003 bad credentials is not retryable.
	_, err := c.Login(context.Background(), "admin", "wrong-password")
	if client.Retryable(err) {
		t.Errorf("Retryable(1003) = true, want false")
	}

	// 404 not found is not retryable.
	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	err = c.Get(context.Background(), "/v1/no/such/route", nil, nil)
	if client.Retryable(err) {
		t.Errorf("Retryable(404) = true, want false")
	}

	// 1024 auth expired is retryable.
	s.ExpireSessions()
	err = c.Logout(context.Background())
	if !client.Retryable(err) {
		t.Errorf("Retryable(1024) = false, want true")
	}

	// A plain error is not retryable.
	if client.Retryable(errors.New("plain error")) {
		t.Errorf("Retryable(plain error) = true, want false")
	}
}

func TestRetryableNetworkErrors(t *testing.T) {
	// A connection failure (refused) is retryable.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	c, err := client.New(fmt.Sprintf("https://127.0.0.1:%d", port), client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	err = c.Heartbeat(context.Background())
	if err == nil {
		t.Fatal("Heartbeat: want error, got nil")
	}
	if !client.Retryable(err) {
		t.Errorf("Retryable(connection refused) = false, want true")
	}

	// Explicit cancellation is not retryable.
	urlErr := &url.Error{Op: "Get", URL: "https://nas", Err: context.Canceled}
	if client.Retryable(urlErr) {
		t.Errorf("Retryable(context.Canceled) = true, want false")
	}

	// Deadline exceeded is retryable.
	urlErr = &url.Error{Op: "Get", URL: "https://nas", Err: context.DeadlineExceeded}
	if !client.Retryable(urlErr) {
		t.Errorf("Retryable(context.DeadlineExceeded) = false, want true")
	}

	// A bare connection failure (not wrapped in *url.Error) is retryable.
	opErr := &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
	if !client.Retryable(opErr) {
		t.Errorf("Retryable(bare ECONNREFUSED) = false, want true")
	}

	// A bare timeout is retryable.
	opErr = &net.OpError{Op: "dial", Net: "tcp", Err: context.DeadlineExceeded}
	if !client.Retryable(opErr) {
		t.Errorf("Retryable(bare timeout) = false, want true")
	}

	// A bare non-network error is not retryable.
	opErr = &net.OpError{Op: "read", Net: "tcp", Err: errors.New("protocol botch")}
	if client.Retryable(opErr) {
		t.Errorf("Retryable(bare protocol error) = true, want false")
	}

	// A certificate/pin mismatch is deterministic: retrying cannot fix it.
	urlErr = &url.Error{Op: "Get", URL: "https://nas", Err: &tls.CertificateVerificationError{Err: errors.New("pin mismatch")}}
	if client.Retryable(urlErr) {
		t.Errorf("Retryable(certificate/pin mismatch) = true, want false")
	}

	// A malformed-response protocol error is not retryable.
	urlErr = &url.Error{Op: "Get", URL: "https://nas", Err: errors.New("malformed HTTP response")}
	if client.Retryable(urlErr) {
		t.Errorf("Retryable(protocol error) = true, want false")
	}

	// DNS not-found is deterministic; a DNS timeout is transient.
	dnsErr := &net.DNSError{Err: "no such host", Name: "nas.local", IsNotFound: true}
	if client.Retryable(dnsErr) {
		t.Errorf("Retryable(DNS not-found) = true, want false")
	}
	dnsErr = &net.DNSError{Err: "i/o timeout", Name: "nas.local", IsTimeout: true}
	if !client.Retryable(dnsErr) {
		t.Errorf("Retryable(DNS timeout) = false, want true")
	}
}

// TestErrorStringPreservesWrapperContext covers issue #85: domain wrappers
// add a prerequisite hint in front of a typed UGOS error, and the CLI and
// MCP render errors through ErrorString, which must keep that context.
func TestErrorStringPreservesWrapperContext(t *testing.T) {
	base := &client.Error{Code: client.CodeNotFound, Msg: "Not Found"}
	wrapped := fmt.Errorf("downloads: the Download Center app is not installed: %w", base)

	got := client.ErrorString(wrapped)
	if !strings.HasPrefix(got, "downloads: the Download Center app is not installed: ") {
		t.Errorf("ErrorString(wrapped) = %q, want the wrapper prefix", got)
	}
	if !strings.Contains(got, "error 404 (not found): Not Found") {
		t.Errorf("ErrorString(wrapped) = %q, want the decorated code", got)
	}

	// An unwrapped error keeps the plain decoration.
	if got := client.ErrorString(base); got != "error 404 (not found): Not Found" {
		t.Errorf("ErrorString(base) = %q", got)
	}
}
