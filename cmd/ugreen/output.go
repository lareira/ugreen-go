package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/lareira/ugreen-go/client"
)

// printResult writes v to stdout: indented JSON with -o json, or the
// value's String() method for text output. Result structs carry json tags
// for the machine-readable form and a String() method for humans.
func (a *app) printResult(v fmt.Stringer) error {
	switch a.output {
	case "json":
		return writeJSON(a.out, v)
	case "text":
		if _, err := fmt.Fprintln(a.out, v.String()); err != nil {
			return fmt.Errorf("ugreen: write output: %w", err)
		}
		return nil
	default:
		return fmt.Errorf("ugreen: unknown output format %q (use text or json)", a.output)
	}
}

// previewRequest prints a mutating request's method, path, and body
// without sending it (--dry-run). A nil body prints the request line only.
// With -o json the preview is a machine-readable object.
func (a *app) previewRequest(method, path string, body any) error {
	if a.output == "json" {
		return writeJSON(a.out, requestPreview{Method: method, Path: path, Body: body})
	}
	if _, err := fmt.Fprintf(a.out, "%s %s\n", method, path); err != nil {
		return fmt.Errorf("ugreen: write output: %w", err)
	}
	if body != nil {
		return writeJSON(a.out, body)
	}
	return nil
}

// requestPreview is the -o json form of a --dry-run preview.
type requestPreview struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Body   any    `json:"body,omitempty"`
}

// writeJSON writes v as indented JSON without HTML escaping (so values
// like "<sealed-on-send>" print literally).
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("ugreen: encode output: %w", err)
	}
	return nil
}

// decorateError renders an error for stderr: UGOS errors carry their code,
// a friendly code name (client.CodeName), the server message, and the
// debug field; auth errors get a re-login hint.
func decorateError(err error) string {
	var ugosErr *client.Error
	if errors.As(err, &ugosErr) {
		s := fmt.Sprintf("error %d", ugosErr.Code)
		if name := client.CodeName(ugosErr.Code); name != "" {
			s += fmt.Sprintf(" (%s)", name)
		}
		s += ": " + ugosErr.Msg
		if ugosErr.Debug != "" {
			s += fmt.Sprintf(" (debug: %s)", ugosErr.Debug)
		}
		switch ugosErr.Code {
		case client.CodeTokenEmpty, client.CodeAuthExpired:
			// A missing or expired session can be repaired by logging in;
			// bad credentials (1003) cannot.
			s += " (run 'ugreen auth login' to re-authenticate)"
		}
		return s
	}
	return err.Error()
}

// runWithReauth runs fn, and when it fails with an auth-expired error
// (1024) re-logs in with the resolved credentials, refreshes the session
// cache, and retries once. The client re-authenticates automatically for
// Do-based calls (issue #6); this covers the calls that surface the raw
// error instead — Logout is the carve-out (client/auth.go).
func (a *app) runWithReauth(ctx context.Context, c *client.Client, creds *authFile, fn func() error) error {
	err := fn()
	if !client.IsAuthExpired(err) {
		return err
	}
	if _, lerr := c.Login(ctx, creds.Username, creds.Password); lerr != nil {
		return fmt.Errorf("%v; re-login failed: %w", err, lerr)
	}
	// The re-login issued a fresh session: refresh the cache so the next
	// invocation doesn't re-login again.
	dir, derr := configDir()
	if derr != nil {
		return derr
	}
	if serr := persistSession(dir, c); serr != nil {
		return serr
	}
	return fn()
}

// isTokenEmpty reports whether err is a UGOS token-empty error (1010).
func isTokenEmpty(err error) bool {
	var ugosErr *client.Error
	return errors.As(err, &ugosErr) && ugosErr.Code == client.CodeTokenEmpty
}
