package main

import (
	"io"

	"github.com/spf13/cobra"
)

// app carries the CLI's shared state: the output stream, resolved flags,
// and the effective credentials (flags > env > auth.json, see
// credentials).
type app struct {
	out io.Writer

	host     string
	user     string
	password string
	insecure bool
	output   string // "text" or "json"
	dryRun   bool
}

// newRootCmd builds the command tree: ugreen <domain> <action>.
func newRootCmd(a *app) *cobra.Command {
	root := &cobra.Command{
		Use:   "ugreen <domain> <action>",
		Short: "CLI for the UGOS Pro API",
		Long: `ugreen manages a UGOS Pro NAS through the undocumented HTTP API.

Commands are organized as <domain> <action> pairs, e.g. "ugreen auth
login". Credentials come from --host/--user/--password, the UGREEN_HOST /
UGREEN_USER / UGREEN_PASSWORD environment variables, or
~/.config/ugreen/auth.json (whichever is set first); "ugreen auth login"
writes that file. Sessions are cached in ~/.config/ugreen/session.json
and re-established automatically when they expire. The config directory
can be overridden with UGREEN_CONFIG_DIR.`,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	pf := root.PersistentFlags()
	pf.StringVar(&a.host, "host", "", "NAS host (overrides auth.json; env UGREEN_HOST)")
	pf.StringVar(&a.user, "user", "", "NAS username (overrides auth.json; env UGREEN_USER)")
	pf.StringVar(&a.password, "password", "", "NAS password (overrides auth.json; env UGREEN_PASSWORD)")
	pf.BoolVar(&a.insecure, "insecure", false, "skip TLS certificate verification (self-signed NAS certificates)")
	pf.StringVarP(&a.output, "output", "o", "text", "output format: text or json")
	pf.BoolVar(&a.dryRun, "dry-run", false, "preview the request body without sending (mutating commands)")
	root.AddCommand(newAuthCmd(a))
	return root
}
