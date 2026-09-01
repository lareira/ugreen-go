package client_test

// SDK-side validation tests (issue #8): Login validates its required fields
// before the RSA handshake, and a failed validation must not send any
// request to the server — the seam under test is the client HTTP boundary
// against the mock UGOS server (docs/testing.md). The mock's RequestCount
// is the observable for "no request was sent".

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/validate"
)

func TestLoginValidation(t *testing.T) {
	cases := []struct {
		name     string
		username string
		password string
		want     []string
	}{
		{"both empty", "", "", []string{"username", "password"}},
		{"empty username", "", "hunter2", []string{"username"}},
		{"empty password", "admin", "", []string{"password"}},
		{"whitespace username", " \t", "hunter2", []string{"username"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := mockugos.New(t)
			s.SetUser("admin", "hunter2")
			c := newTestClient(t, s)

			_, err := c.Login(context.Background(), tc.username, tc.password)
			if err == nil {
				t.Fatal("Login: want validation error, got nil")
			}
			var vErr *validate.Error
			if !errors.As(err, &vErr) {
				t.Fatalf("error = %T (%v), want *validate.Error", err, err)
			}
			got := make([]string, len(vErr.Fields))
			for i, f := range vErr.Fields {
				got[i] = f.Field
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("failed fields = %v, want %v", got, tc.want)
			}
			// The acceptance criterion: validation runs before any request
			// is sent — the server must not have seen a single request.
			if n := s.RequestCount(); n != 0 {
				t.Errorf("server saw %d requests, want 0 (validation must run before requests are sent)", n)
			}
		})
	}
}

// The counter side of the contract: a valid login goes through the
// documented two-request handshake (/verify/check + /verify/login), so
// RequestCount must reflect those.
func TestLoginValidationPassesForValidCredentials(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser("admin", "hunter2")
	c := newTestClient(t, s)

	if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if n := s.RequestCount(); n != 2 {
		t.Errorf("server saw %d requests, want 2 (check + login handshake)", n)
	}
}

// New has a genuine field dependency: host is required only when no
// explicit base URL is given (WithBaseURL). This is the production path
// that exercises the conditional (When) primitive of the validation layer,
// issue #8's field-dependency acceptance criterion.
func TestNewValidatesHostDependency(t *testing.T) {
	s := mockugos.New(t)

	if _, err := client.New(""); err == nil {
		t.Fatal(`New("") without base URL: want error, got nil`)
	}
	var vErr *validate.Error
	_, err := client.New("")
	if !errors.As(err, &vErr) {
		t.Fatalf(`New("") error = %T (%v), want *validate.Error`, err, err)
	}
	got := make([]string, len(vErr.Fields))
	for i, f := range vErr.Fields {
		got[i] = f.Field
	}
	if want := []string{"host"}; !reflect.DeepEqual(got, want) {
		t.Errorf("failed fields = %v, want %v", got, want)
	}

	// The condition holds only without a base URL: with one, an empty host
	// is fine.
	if _, err := client.New("", client.WithBaseURL(s.URL())); err != nil {
		t.Fatalf(`New("", WithBaseURL): %v`, err)
	}
}

// Validation errors must not be confused with server-side errors: they are
// *validate.Error, never an envelope error (*client.Error or one of its
// typed forms), because the request was never sent.
func TestLoginValidationErrorIsNotEnvelopeError(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)

	_, err := c.Login(context.Background(), "", "")
	if err == nil {
		t.Fatal("Login: want error, got nil")
	}
	var envErr *client.Error
	if errors.As(err, &envErr) {
		t.Errorf("error = %T, must not match *client.Error", err)
	}
	var valErr *client.ValidationError
	if errors.As(err, &valErr) {
		t.Errorf("error = %T, must not match *client.ValidationError (server-side 1005)", err)
	}
}
