package main

// CLI structure tests (issue #9): the ugreen <domain> <action> shape,
// global flags, and error handling.

import (
	"strings"
	"testing"
)

func TestHelpListsDomainsAndFlags(t *testing.T) {
	stdout, stderr, code := runCLI(t, t.TempDir(), "--help")
	if code != 0 {
		t.Fatalf("--help exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"auth", "login", "logout", "status", "--dry-run", "-o", "--insecure"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help output missing %q", want)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	_, stderr, code := runCLI(t, t.TempDir(), "frobnicate")
	if code == 0 {
		t.Fatal("unknown command exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr, "unknown command") {
		t.Errorf("stderr = %q, want unknown-command error", stderr)
	}
}

func TestNoCredentials(t *testing.T) {
	_, stderr, code := runCLI(t, t.TempDir(), "auth", "status")
	if code == 0 {
		t.Fatal("status without credentials exit code = 0, want non-zero")
	}
	if !strings.Contains(stderr, "no credentials") {
		t.Errorf("stderr = %q, want no-credentials error", stderr)
	}
}
