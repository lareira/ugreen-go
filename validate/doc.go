// Package validate implements SDK-side request validation: required-field
// and field-dependency (conditional) checks that run before a request is
// sent, producing a typed *Error instead of an opaque server failure
// (issue #8).
//
// Domain packages run one Validator per operation before calling the
// client. The client itself uses it in New (host conditionally required:
// only when WithBaseURL is absent) and Login (username/password required).
// Required and conditional checks only apply to string fields for
// now — the delivered operations so far take strings (host, username,
// password). When a domain slice needs non-string checks (non-empty
// slices, positive numbers), they extend this package together with that
// slice.
//
// This is not the same failure class as *client.ValidationError: that is a
// server-side rejection (envelope 1005 "Parameter error!"), returned after
// the request was sent; *Error here means the request was never sent.
//
// Where the web UI performs validator calls (e.g. checking that a
// username is taken before submission), the domain package replicates that
// call through the client and maps its failure to a typed error, so
// server-side validation errors are caught before submission. No validator
// endpoints have been captured yet; the first one captured lands here with
// its domain slice (docs/api.md, "SDK-side validation").
package validate
