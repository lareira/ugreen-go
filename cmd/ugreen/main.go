// Command ugreen is the CLI for the UGOS Pro API.
//
// Usage: ugreen <domain> <action> [flags]
//
// The CLI is a thin consumer of the SDK: it reads credentials from
// ~/.config/ugreen/auth.json, caches sessions in ~/.config/ugreen/session.json,
// and prints domain resources as human-readable text or JSON (-o json).
//
// This is scaffolding; subcommands arrive with their delivery slices.
package main

import "fmt"

func main() {
	fmt.Println("ugreen: CLI scaffolding in place; subcommands land with delivery slices S1+")
}
