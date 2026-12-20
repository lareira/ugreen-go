package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/credentials"
	"github.com/spf13/cobra"
)

// newAuthCmd builds the auth domain: login, logout, and status. It is the
// first CLI domain (issue #9); domain commands arrive with their delivery
// slices.
func newAuthCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "auth",
		Short: "Authentication: login, logout, and session status",
	}
	cmd.AddCommand(newLoginCmd(a), newLogoutCmd(a), newStatusCmd(a))
	return cmd
}

// loginResult is the output of "ugreen auth login". The session itself is
// cached in session.json, not printed: the token is a secret. The
// fingerprint is printed only after --pin so the user can verify it
// out-of-band.
type loginResult struct {
	Host        string `json:"host"`
	Username    string `json:"username"`
	Fingerprint string `json:"fingerprint,omitempty"`
}

func (r loginResult) String() string {
	s := fmt.Sprintf("logged in as %s on %s", r.Username, r.Host)
	if r.Fingerprint != "" {
		s += fmt.Sprintf(" (certificate fingerprint %s)", r.Fingerprint)
	}
	return s
}

// loginPreview is the request body previewed by "ugreen auth login
// --dry-run". The password is RSA-sealed by the client at send time, so
// the preview shows the body shape with a placeholder.
type loginPreview struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// checkPreview is the first request of the login handshake, previewed by
// "ugreen auth login --dry-run".
type checkPreview struct {
	Username string `json:"username"`
}

func newLoginCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Log in and cache the session",
		Long: `Logs in to the NAS and caches the credentials (auth.json) and the
session (session.json) under the config directory, both chmod 600.
Credentials come from --host/--user/--password, the UGREEN_HOST /
UGREEN_USER / UGREEN_PASSWORD environment variables, UGREEN_PASSWORD_FILE,
or an existing auth.json. Use --password-stdin to keep the password out of
shell history and ps. With --pin, the NAS certificate fingerprint is
recorded trust-on-first-use and printed for out-of-band verification.
With --dry-run the login requests are previewed without sending them.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.passwordStdin {
				if a.password != "" {
					return errors.New("ugreen: cannot combine --password with --password-stdin")
				}
				pw, err := a.readPassword()
				if err != nil {
					return err
				}
				a.password = pw
			}
			creds, err := a.credentials()
			if err != nil {
				return err
			}
			if a.dryRun {
				if a.pin {
					return errors.New("ugreen: --pin needs a connection and cannot be combined with --dry-run")
				}
				// The login handshake is two requests: the RSA key
				// exchange, then the sealed credentials. The password is
				// sealed by the client at send time, so the preview shows
				// the body shape with a placeholder.
				if err := a.previewRequest(http.MethodPost, "/v1/verify/check", checkPreview{Username: creds.Username}); err != nil {
					return err
				}
				return a.previewRequest(http.MethodPost, "/v1/verify/login", loginPreview{
					Username: creds.Username,
					Password: "<sealed-on-send>",
				})
			}
			var c *client.Client
			if a.pin {
				// Trust on first use when nothing is pinned yet; otherwise
				// verify the existing pin instead of silently replacing it.
				if creds.Fingerprint != "" {
					c, err = client.New(creds.Host, client.WithPinnedFingerprint(creds.Fingerprint))
				} else {
					c, err = client.New(creds.Host, client.WithCertPin())
				}
			} else {
				c, err = a.newClient(creds)
			}
			if err != nil {
				return err
			}
			sess, err := c.Login(cmd.Context(), creds.Username, creds.Password)
			if err != nil {
				return err
			}
			if a.pin {
				fp := c.PinnedFingerprint()
				if fp == "" {
					return errors.New("ugreen: login succeeded but no certificate fingerprint was recorded")
				}
				creds.Fingerprint = fp
				creds.Insecure = false
			}
			dir, err := configDir()
			if err != nil {
				return err
			}
			if err := saveAuthFile(dir, creds); err != nil {
				return err
			}
			if err := saveSessionFile(dir, sess); err != nil {
				// Keep the persisted state consistent: credentials without
				// a session would leave the cache half-written.
				_ = os.Remove(filepath.Join(dir, authFileName))
				return err
			}
			result := loginResult{Host: creds.Host, Username: creds.Username}
			if a.pin {
				result.Fingerprint = credentials.FormatFingerprint(creds.Fingerprint)
			}
			return a.printResult(result)
		},
	}
	cmd.Flags().BoolVar(&a.passwordStdin, "password-stdin", false, "read the NAS password from stdin")
	cmd.Flags().BoolVar(&a.pin, "pin", false, "record the NAS certificate fingerprint (trust on first use) in auth.json")
	return cmd
}

// readPassword reads a password from stdin, trimming trailing CR/LF only.
// An empty password is rejected before any request is sent.
func (a *app) readPassword() (string, error) {
	if a.stdin == nil {
		return "", errors.New("ugreen: --password-stdin needs stdin")
	}
	b, err := io.ReadAll(a.stdin)
	if err != nil {
		return "", fmt.Errorf("ugreen: read password from stdin: %w", err)
	}
	pw := credentials.TrimSecret(string(b))
	if pw == "" {
		return "", errors.New("ugreen: --password-stdin: empty password")
	}
	return pw, nil
}

// logoutResult is the output of "ugreen auth logout".
type logoutResult struct {
	Host string `json:"host"`
}

func (r logoutResult) String() string {
	return "logged out"
}

func newLogoutCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "End the session and clear the cache",
		Long: `Ends the session on the NAS (PUT /v1/verify/logout) and removes
session.json. An expired session is re-established first (re-login on
expiry, issue #9); no session at all is reported as already logged out.
With --dry-run the request is previewed without sending it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return a.previewRequest(http.MethodPut, "/v1/verify/logout", nil)
			}
			c, creds, err := a.clientWithSession()
			if err != nil {
				return err
			}
			err = a.runWithReauth(cmd.Context(), c, creds, func() error {
				return c.Logout(cmd.Context())
			})
			// No session to end (1010 token empty) means already logged
			// out: the cache is cleared and the command succeeds.
			if isTokenEmpty(err) {
				err = nil
			}
			if err != nil {
				return err
			}
			dir, err := configDir()
			if err != nil {
				return err
			}
			if err := deleteSessionFile(dir); err != nil {
				return err
			}
			return a.printResult(logoutResult{Host: creds.Host})
		},
	}
}

// statusResult is the output of "ugreen auth status".
type statusResult struct {
	Host     string `json:"host"`
	LoggedIn bool   `json:"logged_in"`
	Username string `json:"username"`
}

func (r statusResult) String() string {
	if r.LoggedIn {
		return fmt.Sprintf("logged in: yes (%s)", r.Username)
	}
	return "logged in: no"
}

func newStatusCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Report whether the cached session is valid",
		Long: `Checks the cached session against the NAS (GET /v1/verify/is_login)
and reports whether it is still valid. The session is not re-established
here: an expired session is reported as logged out, and the next command
that needs the NAS re-logs in automatically.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'auth status' sends no request")
			}
			c, creds, err := a.clientWithSession()
			if err != nil {
				return err
			}
			ok, err := c.IsLoggedIn(cmd.Context())
			if err != nil {
				return err
			}
			return a.printResult(statusResult{Host: creds.Host, LoggedIn: ok, Username: creds.Username})
		},
	}
}
