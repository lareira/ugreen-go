// Command ugreen is the CLI for the UGOS Pro API.
//
// Usage: ugreen <domain> <action> [flags]
//
// The CLI is a thin consumer of the SDK: it reads credentials from
// ~/.config/ugreen/auth.json, caches sessions in ~/.config/ugreen/session.json
// (both chmod 600), and prints results as human-readable text or JSON
// (-o json). Mutating commands accept --dry-run to preview the request
// body without sending it.
//
// The command tree is built in root.go; the auth domain (login, logout,
// status) landed with issue #9, and domain commands arrive with their
// delivery slices.
package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the CLI with the given arguments, writing results to out
// and errors to errOut, and returns the process exit code. Tests drive
// the CLI through run against the mock UGOS server (docs/testing.md).
func run(args []string, out, errOut io.Writer) int {
	return runWithInput(args, os.Stdin, out, errOut)
}

// runWithInput is run with an injectable stdin, used by --password-stdin
// tests and by main.
func runWithInput(args []string, in io.Reader, out, errOut io.Writer) int {
	a := &app{out: out, errOut: errOut, stdin: in}
	root := newRootCmd(a)
	root.SetArgs(args)
	root.SetOut(out)
	root.SetErr(errOut)
	if err := root.Execute(); err != nil {
		// Nothing meaningful to do if stderr itself is broken; the exit
		// code still reports the failure.
		_, _ = fmt.Fprintf(errOut, "ugreen: %s\n", decorateError(err))
		return 1
	}
	return 0
}
