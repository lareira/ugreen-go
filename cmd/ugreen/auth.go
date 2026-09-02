package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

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
// cached in session.json, not printed: the token is a secret.
type loginResult struct {
	Host     string `json:"host"`
	Username string `json:"username"`
}

func (r loginResult) String() string {
	return fmt.Sprintf("logged in as %s on %s", r.Username, r.Host)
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
	return &cobra.Command{
		Use:   "login",
		Short: "Log in and cache the session",
		Long: `Logs in to the NAS and caches the credentials (auth.json) and the
session (session.json) under the config directory, both chmod 600.
Credentials come from --host/--user/--password, the UGREEN_HOST /
UGREEN_USER / UGREEN_PASSWORD environment variables, or an existing
auth.json. With --dry-run the login requests are previewed without
sending them.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			creds, err := a.credentials()
			if err != nil {
				return err
			}
			if a.dryRun {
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
			c, err := a.newClient(creds)
			if err != nil {
				return err
			}
			sess, err := c.Login(cmd.Context(), creds.Username, creds.Password)
			if err != nil {
				return err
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
			return a.printResult(loginResult{Host: creds.Host, Username: creds.Username})
		},
	}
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
