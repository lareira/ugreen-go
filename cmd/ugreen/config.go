package main

import (
	"fmt"
	"os"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/credentials"
)

// credentials resolves the effective host, username, password, and TLS
// trust settings through the shared resolver (internal/credentials):
// command-line flags, then the UGREEN_* environment variables, then
// UGREEN_PASSWORD_FILE, then the persisted auth.json (issue #82). The
// insecure flag falls back to auth.json only when it was not passed
// explicitly: a bool flag defaults to false, so an explicit
// --insecure=false must override a persisted insecure:true — otherwise
// there would be no way to turn verification back on (silent TLS
// downgrade).
func (a *app) credentials() (*authFile, error) {
	flags := credentials.Flags{
		Host:        a.host,
		User:        a.user,
		Password:    a.password,
		Fingerprint: a.fingerprint,
	}
	if a.insecureSet {
		flags.Insecure = &a.insecure
	}
	res := credentials.Resolver{Getenv: os.Getenv}
	creds, warnings, err := res.Resolve(flags)
	for _, w := range warnings {
		if a.errOut != nil {
			_, _ = fmt.Fprintf(a.errOut, "ugreen: warning: %s\n", w)
		}
	}
	if err != nil {
		return nil, err
	}
	return creds, nil
}

// newClient builds a client for the given credentials with their TLS
// options: an explicit certificate fingerprint wins over insecure, and
// neither falls back to the other.
func (a *app) newClient(creds *authFile) (*client.Client, error) {
	opts, err := creds.ClientOptions()
	if err != nil {
		return nil, err
	}
	return client.New(creds.Host, opts...)
}

// clientWithSession resolves credentials, builds a client, and restores
// the cached session (if any) so commands don't re-login on every run. A
// session that expired server-side recovers via the client's automatic
// re-auth (issue #6). It returns the resolved credentials for result
// output and re-login.
func (a *app) clientWithSession() (*client.Client, *authFile, error) {
	creds, err := a.credentials()
	if err != nil {
		return nil, nil, err
	}
	dir, err := configDir()
	if err != nil {
		return nil, nil, err
	}
	c, err := a.newClient(creds)
	if err != nil {
		return nil, nil, err
	}
	sess, err := loadSessionFile(dir)
	if err != nil {
		return nil, nil, err
	}
	if sess != nil {
		if err := c.RestoreSession(sess, creds.Username, creds.Password); err != nil {
			return nil, nil, err
		}
	}
	return c, creds, nil
}
