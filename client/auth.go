package client

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"

	"github.com/lareira/ugreen-go/validate"
)

// Session is an issued login session, as returned by Login. PublicKey is the
// base64 PEM RSA public key from the login response, used to seal the token
// on every subsequent request. SystemVersion is the NAS's UGOS version
// (e.g. "1.17.0.0095"), reported by the login response; it feeds the
// version-support contract (system.CheckVersion, issue #12). The json tags
// make the session directly serializable, e.g. for the CLI's session cache
// (issue #9).
type Session struct {
	Token         string `json:"token"`
	TokenID       string `json:"token_id"`
	PublicKey     string `json:"public_key"`
	AuthType      string `json:"auth_type"`
	SystemVersion string `json:"system_version,omitempty"`
}

// checkRequest is the body of POST /v1/verify/check, as captured from the
// web UI: only the username.
type checkRequest struct {
	Username string `json:"username"`
}

// loginRequest is the body of POST /v1/verify/login, as captured from the
// web UI: only the username and the RSA-encrypted password.
type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"` // base64(RSA-PKCS1v1.5(password))
}

// loginResponse is the data of a successful POST /v1/verify/login. The
// real NAS sends many more fields (model, network info, flags); the
// client decodes the ones it needs.
type loginResponse struct {
	Token         string `json:"token"`
	TokenID       string `json:"token_id"`
	PublicKey     string `json:"public_key"`
	AuthType      string `json:"auth_type"`
	SystemVersion string `json:"system_version"`
}

// Login performs the RSA login handshake: POST /v1/verify/check fetches
// the RSA-2048 public key from the X-Rsa-Token response header, then POST
// /v1/verify/login submits the password base64-encoded after
// RSA-PKCS1v1.5 encryption. On success the client stores the session and
// seals the token on every subsequent request (see sealRequest); the
// returned Session carries the token, token_id, public key, and auth
// type.
//
// Username and password are required: empty or whitespace-only values
// return a *validate.Error before any request is sent (issue #8).
//
// A failed login (e.g. bad credentials, code 1003) returns *Error. An
// existing session is left untouched: a failed re-login keeps the previous
// session active.
//
// The credentials are retained on the client for the automatic re-auth on
// auth expiry (1024, see reauth) and cleared by a successful Logout.
func (c *Client) Login(ctx context.Context, username, password string) (*Session, error) {
	var v validate.Validator
	v.Required("username", username)
	v.Required("password", password)
	if err := v.Err(); err != nil {
		return nil, err
	}
	// 1. Fetch the RSA public key from the X-Rsa-Token response header.
	// The handshake is pre-auth: no session headers are attached.
	env, hdr, err := c.do(ctx, http.MethodPost, "/v1/verify/check", checkRequest{Username: username}, nil, false, nil)
	if err != nil {
		return nil, err
	}
	if err := envelopeError(env); err != nil {
		return nil, err
	}
	pubKey := hdr.Get("X-Rsa-Token")
	if pubKey == "" {
		return nil, errors.New("client: login: missing X-Rsa-Token header")
	}
	key, err := parsePublicKey(pubKey)
	if err != nil {
		return nil, fmt.Errorf("client: login: parse public key: %w", err)
	}

	// 2. Submit the RSA-encrypted password.
	sealed, err := rsaSeal(key, password)
	if err != nil {
		return nil, fmt.Errorf("client: login: encrypt password: %w", err)
	}
	env, _, err = c.do(ctx, http.MethodPost, "/v1/verify/login", loginRequest{
		Username: username,
		Password: sealed,
	}, nil, false, nil)
	if err != nil {
		return nil, err
	}
	if err := envelopeError(env); err != nil {
		return nil, err
	}
	var out loginResponse
	if err := json.Unmarshal(env.Data, &out); err != nil {
		return nil, fmt.Errorf("client: login: decode response: %w", err)
	}
	if out.Token == "" || out.TokenID == "" || out.PublicKey == "" {
		return nil, errors.New("client: login: incomplete session in response")
	}
	// The client seals the token into headers; any other auth type would
	// silently send headers the server ignores. Fail loudly instead.
	if out.AuthType != "" && out.AuthType != "header" {
		return nil, fmt.Errorf("client: login: unsupported auth type %q", out.AuthType)
	}
	sealKey, err := parsePublicKey(out.PublicKey)
	if err != nil {
		return nil, fmt.Errorf("client: login: parse session public key: %w", err)
	}

	// 3. Store the session; every request from now on carries the seal. The
	// stored copy is independent of the returned one, so callers mutating
	// the returned Session cannot corrupt the client's internal state. The
	// credentials are kept for the automatic re-auth on auth expiry (1024,
	// see reauth).
	sess := &Session{Token: out.Token, TokenID: out.TokenID, PublicKey: out.PublicKey, AuthType: out.AuthType, SystemVersion: out.SystemVersion}
	c.storeSession(sess, sealKey, username, password)
	return sess, nil
}

// storeSession installs a session and its seal key, keeping the
// credentials for the automatic re-auth on auth expiry (1024, see reauth).
// The stored copy is independent of the passed one, so callers mutating
// their Session cannot corrupt the client's internal state. Login and
// RestoreSession share this path.
func (c *Client) storeSession(s *Session, sealKey *rsa.PublicKey, username, password string) {
	cp := *s
	c.authMu.Lock()
	c.session = &cp
	c.sealKey = sealKey
	c.username = username
	c.password = password
	c.authMu.Unlock()
}

// RestoreSession installs a previously cached session — e.g. loaded from
// the CLI's session file — together with the credentials for the automatic
// re-auth on auth expiry (1024, see reauth). It is the counterpart of
// Login for callers that persist sessions across runs: the session is
// validated (token, token_id, and public key must be present and the
// public key must parse) and stored exactly as Login would store it, so
// subsequent requests carry the seal and re-auth works when the session
// expires.
//
// The session is not verified against the server: a revoked or expired
// session surfaces as 1024 on the next request and recovers via the
// automatic re-auth.
func (c *Client) RestoreSession(s *Session, username, password string) error {
	if s == nil {
		return errors.New("client: restore session: nil session")
	}
	if s.Token == "" || s.TokenID == "" || s.PublicKey == "" {
		return errors.New("client: restore session: incomplete session")
	}
	sealKey, err := parsePublicKey(s.PublicKey)
	if err != nil {
		return fmt.Errorf("client: restore session: parse public key: %w", err)
	}
	c.storeSession(s, sealKey, username, password)
	return nil
}

// Session returns a copy of the current session, or nil when not logged
// in. The copy is independent of the client's internal state: mutating it
// cannot corrupt the client. Callers that persist sessions (e.g. the
// CLI's session cache) use it to save the session after a re-auth.
func (c *Client) Session() *Session {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	if c.session == nil {
		return nil
	}
	cp := *c.session
	return &cp
}

// ErrNoCredentials is returned by Reauth and SealCurrentPassword when no
// credentials are stored: Login was never called, or a successful Logout
// cleared them. Callers that hold their own credentials (e.g. the MCP
// server's configured credentials) fall back to a full Login in that case.
var ErrNoCredentials = errors.New("client: no credentials, call Login first")

// SealPassword RSA-encrypts a password and base64-encodes it — the same
// sealing the login handshake applies to the password. Operations whose
// password is resource data (a new user's password, iSCSI CHAP secrets)
// use it. Operations that confirm the logged-in user's own password use
// SealCurrentPassword instead.
//
// The password is sealed with a fresh key from POST /v1/verify/check, not
// the session's public key: the web UI re-fetches the key per operation,
// and the NAS rejects a password sealed with the session key (1006
// "Password decryption failed!", captured from UGOS Pro 1.17.0.0095).
// The check is pre-auth (no session headers), like the login handshake.
// ctx bounds the check round trip. Returns an error when the client has
// no stored username (Login was never called, or a successful Logout
// cleared it).
func (c *Client) SealPassword(ctx context.Context, password string) (string, error) {
	c.authMu.Lock()
	username := c.username
	c.authMu.Unlock()
	if username == "" {
		return "", errors.New("client: seal password: no session, call Login first")
	}
	return c.sealPasswordWith(ctx, username, password)
}

// sealPasswordWith seals password for username with a fresh key from POST
// /v1/verify/check. It takes the credential pair explicitly so callers that
// snapshot both under authMu (SealCurrentPassword) do not re-read the
// username under a second lock, where a concurrent Login or Logout could
// pair the sealed password with another user.
func (c *Client) sealPasswordWith(ctx context.Context, username, password string) (string, error) {
	env, hdr, err := c.do(ctx, http.MethodPost, "/v1/verify/check", checkRequest{Username: username}, nil, false, nil)
	if err != nil {
		return "", err
	}
	if err := envelopeError(env); err != nil {
		return "", err
	}
	pubKey := hdr.Get("X-Rsa-Token")
	if pubKey == "" {
		return "", errors.New("client: seal password: missing X-Rsa-Token header")
	}
	key, err := parsePublicKey(pubKey)
	if err != nil {
		return "", fmt.Errorf("client: seal password: parse public key: %w", err)
	}
	return rsaSeal(key, password)
}

// SealCurrentPassword seals the password retained by the last Login or
// RestoreSession with a fresh key from POST /v1/verify/check. It is the
// sealing behind password-protected operations that confirm the logged-in
// user's own password (volume, share, user, and iSCSI deletions), which
// send it in the X-CurPass-Token header, as captured from the web UI.
//
// It returns ErrNoCredentials when no credentials are stored, before any
// request is sent: Login was never called, or a successful Logout cleared
// them.
func (c *Client) SealCurrentPassword(ctx context.Context) (string, error) {
	c.authMu.Lock()
	username, password := c.username, c.password
	c.authMu.Unlock()
	if username == "" || password == "" {
		return "", ErrNoCredentials
	}
	return c.sealPasswordWith(ctx, username, password)
}

// reauthFlight is one in-flight re-login attempt. Waiters read err after
// done closes; the close happens-before the read, so the result is safe
// without a lock and is never confused with a later flight's result.
type reauthFlight struct {
	done chan struct{}
	err  error
}

// reauth re-authenticates with the credentials from the last Login,
// single-flight: concurrent callers share one login attempt instead of
// stampeding /v1/verify/login. It returns nil on success, or the login
// error. A failed attempt is not cached: the next caller starts a fresh
// flight.
//
// The shared login runs with the first caller's context detached
// (context.WithoutCancel) and bounded by the client's re-auth timeout
// (WithReauthTimeout, default 30s): a caller canceling mid-flight must not
// kill the re-login the other callers are waiting on, and a hung login
// endpoint must not block the flight leader indefinitely.
func (c *Client) reauth(ctx context.Context) error {
	c.reauthMu.Lock()
	if c.flight != nil {
		f := c.flight
		c.reauthMu.Unlock()
		select {
		case <-f.done:
			return f.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f := &reauthFlight{done: make(chan struct{})}
	c.flight = f
	c.reauthMu.Unlock()

	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.reauthTimeout)
	f.err = c.relogin(rctx)
	cancel()
	close(f.done)

	c.reauthMu.Lock()
	c.flight = nil
	c.reauthMu.Unlock()
	return f.err
}

// Reauth re-authenticates with the credentials from the last Login,
// sharing the automatic re-auth's single-flight (see reauth): concurrent
// callers — automatic 1024 recovery and explicit re-logins — share one
// /v1/verify/login attempt instead of stampeding it. It returns nil on
// success, the login error, or ErrNoCredentials when no credentials are
// stored (Login was never called, or a successful Logout cleared them).
func (c *Client) Reauth(ctx context.Context) error {
	return c.reauth(ctx)
}

// relogin performs the re-login with the credentials stored by the last
// Login. It fails with ErrNoCredentials when Login was never called (or a
// successful Logout cleared the credentials): there is nothing to
// re-authenticate with.
func (c *Client) relogin(ctx context.Context) error {
	c.authMu.Lock()
	username, password := c.username, c.password
	c.authMu.Unlock()
	if username == "" || password == "" {
		return ErrNoCredentials
	}
	_, err := c.Login(ctx, username, password)
	return err
}

// Logout ends the current session: PUT /v1/verify/logout with the sealed
// token, then clears the client's session state (token, token_id, seal
// key) and the stored login credentials. After a successful logout every
// request goes out unsealed and the server rejects it with 1010 (token
// empty) until the next Login.
//
// A failed logout (e.g. the session already expired, code 1024) returns
// *Error and keeps the session and credentials, so the caller can decide
// whether to retry or re-login. Logout without a session returns 1010
// (token empty).
func (c *Client) Logout(ctx context.Context) error {
	env, _, err := c.do(ctx, http.MethodPut, "/v1/verify/logout", nil, nil, true, nil)
	if err != nil {
		return err
	}
	if err := envelopeError(env); err != nil {
		return err
	}
	c.authMu.Lock()
	c.session = nil
	c.sealKey = nil
	c.username = ""
	c.password = ""
	c.authMu.Unlock()
	return nil
}

// IsLoggedIn reports whether the current session is still valid, via GET
// /v1/verify/is_login with the sealed token. It returns true for a valid
// session, and false with a nil error when the session is missing (1010
// token empty) or no longer valid (1024 auth expired) — the two states
// that mean "not logged in". An expired session is kept: the next
// operation re-seals with the revoked token, hits 1024, and recovers via
// the automatic re-auth (see reauth). Any other envelope error is
// returned as *Error. The response's profile data (wallpaper, avatar,
// ...) is ignored; only the envelope code matters.
func (c *Client) IsLoggedIn(ctx context.Context) (bool, error) {
	env, _, err := c.do(ctx, http.MethodGet, "/v1/verify/is_login", nil, nil, true, nil)
	if err != nil {
		return false, err
	}
	switch env.Code {
	case 200:
		return true, nil
	case CodeTokenEmpty:
		return false, nil
	case CodeAuthExpired:
		// The session is dead server-side, but it is kept: dropping it
		// would make the next request go out unsealed and fail with 1010,
		// which does not trigger the automatic re-auth. Keeping it lets
		// the next operation re-seal, hit 1024, and recover.
		return false, nil
	}
	return false, envelopeError(env)
}

// sealRequest applies the session's auth headers to req: x-ugreen-token is
// the session token RSA-sealed with the login public key — freshly sealed
// per request, as PKCS1v1.5 encryption is randomized — and
// x-ugreen-security-key is the token_id. Without a session the request goes
// out unsealed.
func (c *Client) sealRequest(req *http.Request) error {
	c.authMu.Lock()
	defer c.authMu.Unlock()
	if c.session == nil {
		return nil
	}
	sealed, err := rsaSeal(c.sealKey, c.session.Token)
	if err != nil {
		return fmt.Errorf("client: seal token: %w", err)
	}
	req.Header.Set("x-ugreen-token", sealed)
	req.Header.Set("x-ugreen-security-key", c.session.TokenID)
	return nil
}

// rsaSeal encrypts plaintext with the RSA public key (PKCS1v1.5) and
// base64-encodes the ciphertext, as the wire protocol requires for the
// login password and the per-request token seal.
func rsaSeal(pub *rsa.PublicKey, plaintext string) (string, error) {
	ciphertext, err := rsa.EncryptPKCS1v15(rand.Reader, pub, []byte(plaintext))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// parsePublicKey decodes a base64 PEM RSA public key, the format of the
// X-Rsa-Token header and the login response's public_key field.
func parsePublicKey(b64PEM string) (*rsa.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(b64PEM)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(der)
	if block == nil {
		return nil, errors.New("not PEM")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok {
		return nil, fmt.Errorf("public key is %T, want *rsa.PublicKey", pub)
	}
	return rsaPub, nil
}
