package main

import (
	"io"

	"github.com/spf13/cobra"
)

// app carries the CLI's shared state: the output stream, resolved flags,
// and the effective credentials (flags > env > auth.json, see
// credentials). errOut receives warnings (e.g. the version-contract
// warning, issue #12) so stdout stays clean for -o json.
type app struct {
	out    io.Writer
	errOut io.Writer

	host        string
	user        string
	password    string
	insecure    bool
	fingerprint string
	// insecureSet records whether --insecure was passed explicitly (with
	// either value). A bool flag defaults to false, so "not passed" and
	// "--insecure=false" are otherwise indistinguishable; the persisted
	// auth.json value must only be inherited when the flag was not given
	// (see credentials).
	insecureSet bool
	output      string // "text" or "json"
	dryRun      bool

	// login-only options (issue #82): --password-stdin and --pin.
	passwordStdin bool
	pin           bool
	stdin         io.Reader
}

// newRootCmd builds the command tree: ugreen <domain> <action>.
func newRootCmd(a *app) *cobra.Command {
	root := &cobra.Command{
		Use:   "ugreen <domain> <action>",
		Short: "CLI for the UGOS Pro API",
		Long: `ugreen manages a UGOS Pro NAS through the undocumented HTTP API.

Commands are organized as <domain> <action> pairs, e.g. "ugreen auth
login". Credentials come from --host/--user/--password, the UGREEN_HOST /
UGREEN_USER / UGREEN_PASSWORD environment variables (or
UGREEN_PASSWORD_FILE), or ~/.config/ugreen/auth.json (whichever is set
first); "ugreen auth login" writes that file. Sessions are cached in
~/.config/ugreen/session.json and re-established automatically when they
expire. The config directory can be overridden with UGREEN_CONFIG_DIR.
TLS trust is system roots by default; use --cert-fingerprint (or
UGREEN_CERT_FINGERPRINT) to pin, or "ugreen auth login --pin" to record a
fingerprint trust-on-first-use.`,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	pf := root.PersistentFlags()
	pf.StringVar(&a.host, "host", "", "NAS host (overrides auth.json; env UGREEN_HOST)")
	pf.StringVar(&a.user, "user", "", "NAS username (overrides auth.json; env UGREEN_USER)")
	pf.StringVar(&a.password, "password", "", "NAS password (overrides auth.json; env UGREEN_PASSWORD or UGREEN_PASSWORD_FILE)")
	pf.BoolVar(&a.insecure, "insecure", false, "skip TLS certificate verification (overrides auth.json; self-signed NAS certificates)")
	pf.StringVar(&a.fingerprint, "cert-fingerprint", "", "pin the NAS certificate by SHA-256 fingerprint (overrides auth.json; env UGREEN_CERT_FINGERPRINT)")
	pf.StringVarP(&a.output, "output", "o", "text", "output format: text or json")
	pf.BoolVar(&a.dryRun, "dry-run", false, "preview the request body without sending (mutating commands)")
	// Record whether --insecure was passed explicitly: flag parsing has
	// happened by the time PreRun hooks run, so Changed is reliable here.
	// Without this, a persisted insecure:true could never be overridden
	// off (a bool flag defaults to false, so "not passed" and
	// "--insecure=false" look identical).
	root.PersistentPreRun = func(cmd *cobra.Command, args []string) {
		a.insecureSet = cmd.Flags().Changed("insecure")
	}
	root.AddCommand(newAuthCmd(a))
	root.AddCommand(newMCPCmd(a))
	root.AddCommand(newSystemCmd(a))
	root.AddCommand(newVolumesCmd(a))
	root.AddCommand(newFilesCmd(a))
	root.AddCommand(newAppsCmd(a))
	root.AddCommand(newSyncBackupCmd(a))
	root.AddCommand(newLogsCmd(a))
	root.AddCommand(newUserCmd(a))
	root.AddCommand(newGroupCmd(a))
	root.AddCommand(newShareCmd(a))
	root.AddCommand(newISCSICmd(a))
	root.AddCommand(newNetworkCmd(a))
	root.AddCommand(newSnapshotCmd(a))
	root.AddCommand(newDownloadsCmd(a))
	root.AddCommand(newPhotosCmd(a))
	root.AddCommand(newTheaterCmd(a))
	root.AddCommand(newRecycleCmd(a))
	return root
}
