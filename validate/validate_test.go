package validate_test

// Tests for the SDK-side validation layer (issue #8): required-field and
// field-dependency (conditional) checks that run before a request is sent.
// This is pure logic with no network seam — the public API of the
// `validate` package is the seam under test. The client-side integration
// (Login refuses to send a request on validation failure) is covered in
// client/validate_test.go against the mock UGOS server.

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/validate"
)

// failedFields returns the names of the failed fields of a *validate.Error,
// failing the test if err is not one.
func failedFields(t *testing.T, err error) []string {
	t.Helper()
	var vErr *validate.Error
	if !errors.As(err, &vErr) {
		t.Fatalf("error = %T (%v), want *validate.Error", err, err)
	}
	names := make([]string, len(vErr.Fields))
	for i, f := range vErr.Fields {
		names[i] = f.Field
	}
	return names
}

func TestRequiredRejectsEmpty(t *testing.T) {
	var v validate.Validator
	v.Required("username", "")

	err := v.Err()
	if err == nil {
		t.Fatal("Err() = nil, want validation error")
	}
	if got, want := failedFields(t, err), []string{"username"}; !reflect.DeepEqual(got, want) {
		t.Errorf("failed fields = %v, want %v", got, want)
	}
}

func TestRequiredRejectsWhitespaceOnly(t *testing.T) {
	var v validate.Validator
	v.Required("password", " \t\n")

	if err := v.Err(); err == nil {
		t.Fatal("Err() = nil, want validation error for whitespace-only value")
	}
}

func TestRequiredAcceptsNonEmpty(t *testing.T) {
	var v validate.Validator
	v.Required("username", "agent")

	if err := v.Err(); err != nil {
		t.Fatalf("Err() = %v, want nil", err)
	}
}

func TestAggregatesFailuresInOrder(t *testing.T) {
	var v validate.Validator
	v.Required("username", "")
	v.Required("password", "")

	if got, want := failedFields(t, v.Err()), []string{"username", "password"}; !reflect.DeepEqual(got, want) {
		t.Errorf("failed fields = %v, want %v", got, want)
	}
}

func TestWhenRunsChecksOnlyWhenConditionHolds(t *testing.T) {
	check := func(v *validate.Validator) {
		v.Required("target", "")
	}

	var skip validate.Validator
	skip.When(false, check)
	if err := skip.Err(); err != nil {
		t.Fatalf("Err() with false condition = %v, want nil", err)
	}

	var run validate.Validator
	run.When(true, check)
	if got, want := failedFields(t, run.Err()), []string{"target"}; !reflect.DeepEqual(got, want) {
		t.Errorf("failed fields with true condition = %v, want %v", got, want)
	}
}

func TestWhenIgnoresNilChecks(t *testing.T) {
	var v validate.Validator
	v.When(true, nil)

	if err := v.Err(); err != nil {
		t.Fatalf("Err() with nil check = %v, want nil", err)
	}
}

func TestErrorMessageListsFields(t *testing.T) {
	var v validate.Validator
	v.Required("username", "")
	v.Required("password", "")

	want := "validation failed: username: is required; password: is required"
	if got := v.Err().Error(); got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestErrorsAsMatchesTypedError(t *testing.T) {
	var v validate.Validator
	v.Required("name", "")
	err := v.Err()

	var vErr *validate.Error
	if !errors.As(err, &vErr) {
		t.Fatalf("errors.As(*validate.Error) = false, want true")
	}
	if len(vErr.Fields) != 1 || vErr.Fields[0].Field != "name" || vErr.Fields[0].Msg != "is required" {
		t.Errorf("Fields = %+v, want [{name is required}]", vErr.Fields)
	}
}

// The message is the clear, human-readable part of the error contract: it
// must name every failed field, not just the first one.
func TestErrorMessageIsSingleLine(t *testing.T) {
	var v validate.Validator
	v.Required("a", "")
	v.Required("b", "")

	if got := v.Err().Error(); strings.Contains(got, "\n") {
		t.Errorf("Error() = %q, want single line", got)
	}
}
