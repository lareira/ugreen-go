package validate

import "strings"

// FieldError is one failed validation check on a request field. Field is
// the request's field name as the caller names it (e.g. the JSON field
// name) and Msg is the human-readable reason, e.g. "is required".
type FieldError struct {
	Field string
	Msg   string
}

// Error is the typed SDK-side validation error: one or more request fields
// failed validation before the request was sent. Match with errors.As;
// Fields lists every failed field in check order. It is distinct from
// *client.ValidationError, which is a server-side rejection (envelope
// 1005).
type Error struct {
	Fields []FieldError
}

// Error implements the error interface: a single line listing every
// failed field, e.g.
// "validation failed: username: is required; password: is required".
func (e *Error) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Msg
	}
	return "validation failed: " + strings.Join(parts, "; ")
}

// Validator collects the failed checks of one request's validation. The
// zero value is ready to use; Required and When append failures and Err
// returns them all.
type Validator struct {
	fields []FieldError
}

// Required requires a non-empty string value: one that is not empty after
// trimming whitespace, so whitespace-only input fails as structurally
// empty. The check does not modify the value — the caller sends it
// verbatim; padding is the server's business, absence is the SDK's.
func (v *Validator) Required(field string, value string) {
	if strings.TrimSpace(value) == "" {
		v.fields = append(v.fields, FieldError{Field: field, Msg: "is required"})
	}
}

// When runs the checks only if cond holds — the field-dependency
// primitive: fields that are required or forbidden depending on another
// field's value. Nil checks are ignored. No delivered operation has
// conditional fields yet; the first domain slice that does wires When in
// and exercises this path in production.
func (v *Validator) When(cond bool, checks ...func(*Validator)) {
	if !cond {
		return
	}
	for _, check := range checks {
		if check != nil {
			check(v)
		}
	}
}

// Err returns the aggregated validation error, or nil when every check
// passed. The returned error is a fresh *Error; later checks on v do not
// mutate it.
func (v *Validator) Err() error {
	if len(v.fields) == 0 {
		return nil
	}
	fields := make([]FieldError, len(v.fields))
	copy(fields, v.fields)
	return &Error{Fields: fields}
}
