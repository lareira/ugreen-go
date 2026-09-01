package main

import (
	"fmt"
	"os"

	"github.com/lareira/ugreen-go/client"
)

// credentials resolves the effective host, username, and password:
// command-line flags, then the UGREEN_HOST / UGREEN_USER / UGREEN_PASSWORD
// environment variables, then the persisted auth.json. The insecure flag
// falls back to auth.json only when it was not passed explicitly: a bool
// flag defaults to false, so an explicit --insecure=false must override a
// persisted insecure:true — otherwise there would be no way to turn
// verification back on (silent TLS downgrade). The result is an authFile —
// the same shape that gets persisted by "ugreen auth login".
func (a *app) credentials() (*authFile, error) {
	creds := &authFile{Host: a.host, Username: a.user, Password: a.password, Insecure: a.insecure}
	if creds.Host == "" {
		creds.Host = os.Getenv("UGREEN_HOST")
	}
	if creds.Username == "" {
		creds.Username = os.Getenv("UGREEN_USER")
	}
	if creds.Password == "" {
		creds.Password = os.Getenv("UGREEN_PASSWORD")
	}
	if creds.Host == "" || creds.Username == "" || creds.Password == "" {
		dir, err := configDir()
		if err != nil {
			return nil, err
		}
		auth, err := loadAuthFile(dir)
		if err != nil {
			return nil, err
		}
		if auth != nil {
			if creds.Host == "" {
				creds.Host = auth.Host
			}
			if creds.Username == "" {
				creds.Username = auth.Username
			}
			if creds.Password == "" {
				creds.Password = auth.Password
			}
			if !a.insecureSet && auth.Insecure {
				creds.Insecure = true
			}
		}
	}
	if creds.Host == "" || creds.Username == "" || creds.Password == "" {
		return nil, fmt.Errorf("no credentials: pass --host/--user/--password, set UGREEN_HOST/UGREEN_USER/UGREEN_PASSWORD, or run 'ugreen auth login' first")
	}
	return creds, nil
}

// newClient builds a client for the given credentials with their TLS
// options.
func (a *app) newClient(creds *authFile) (*client.Client, error) {
	var opts []client.Option
	if creds.Insecure {
		opts = append(opts, client.WithInsecureSkipVerify())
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
