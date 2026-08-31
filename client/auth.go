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
)

// UGOS protocol error codes (docs/api.md). Match *Error.Code against these
// to branch on specific failures (e.g. re-auth on CodeAuthExpired).
const (
	CodeBadCredentials = 1003
	CodeTokenEmpty     = 1010
	CodeAuthExpired    = 1024
)

// Session is an issued login session, as returned by Login. PublicKey is the
// base64 PEM RSA public key from the login response, used to seal the token
// on every subsequent request.
type Session struct {
	Token     string
	TokenID   string
	PublicKey string
	AuthType  string
}

// checkRequest is the body of POST /verify/check, as captured from the web
// UI: only the username.
type checkRequest struct {
	Username string `json:"username"`
}

// loginRequest is the body of POST /verify/login, as captured from the web
// UI: only the username and the RSA-encrypted password.
type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"` // base64(RSA-PKCS1v1.5(password))
}

// loginResponse is the data of a successful POST /verify/login.
type loginResponse struct {
	Token     string `json:"token"`
	TokenID   string `json:"token_id"`
	PublicKey string `json:"public_key"`
	AuthType  string `json:"auth_type"`
}

// Login performs the RSA login handshake: POST /verify/check fetches the
// RSA-2048 public key from the X-Rsa-Token response header, then POST
// /verify/login submits the password base64-encoded after RSA-PKCS1v1.5
// encryption. On success the client stores the session and seals the token
// on every subsequent request (see sealRequest); the returned Session
// carries the token, token_id, public key, and auth type.
//
// A failed login (e.g. bad credentials, code 1003) returns *Error. An
// existing session is left untouched: a failed re-login keeps the previous
// session active.
func (c *Client) Login(ctx context.Context, username, password string) (*Session, error) {
	// 1. Fetch the RSA public key from the X-Rsa-Token response header.
	// The handshake is pre-auth: no session headers are attached.
	env, hdr, err := c.do(ctx, http.MethodPost, "/verify/check", checkRequest{Username: username}, nil, false)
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
	env, _, err = c.do(ctx, http.MethodPost, "/verify/login", loginRequest{
		Username: username,
		Password: sealed,
	}, nil, false)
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
	// the returned Session cannot corrupt the client's internal state.
	sess := &Session{Token: out.Token, TokenID: out.TokenID, PublicKey: out.PublicKey, AuthType: out.AuthType}
	cp := *sess
	c.authMu.Lock()
	c.session = &cp
	c.sealKey = sealKey
	c.authMu.Unlock()
	return sess, nil
}

// Logout ends the current session: PUT /verify/logout with the sealed
// token, then clears the client's session state (token, token_id, seal
// key). After a successful logout every request goes out unsealed and the
// server rejects it with 1010 (token empty) until the next Login.
//
// A failed logout (e.g. the session already expired, code 1024) returns
// *Error and keeps the session, so the caller can decide whether to retry
// or re-login. Logout without a session returns 1010 (token empty).
func (c *Client) Logout(ctx context.Context) error {
	env, _, err := c.do(ctx, http.MethodPut, "/verify/logout", nil, nil, true)
	if err != nil {
		return err
	}
	if err := envelopeError(env); err != nil {
		return err
	}
	c.authMu.Lock()
	c.session = nil
	c.sealKey = nil
	c.authMu.Unlock()
	return nil
}

// IsLoggedIn reports whether the current session is still valid, via GET
// /verify/is_login with the sealed token. It returns true for a valid
// session, and false with a nil error when the session is missing (1010
// token empty) or no longer valid (1024 auth expired) — the two states
// that mean "not logged in". An expired session is dropped: the client
// stops sealing with the revoked token, so the next request goes out
// unsealed. Any other envelope error is returned as *Error. The response's
// profile data (wallpaper, avatar, ...) is ignored; only the envelope code
// matters.
func (c *Client) IsLoggedIn(ctx context.Context) (bool, error) {
	env, _, err := c.do(ctx, http.MethodGet, "/verify/is_login", nil, nil, true)
	if err != nil {
		return false, err
	}
	switch env.Code {
	case 200:
		return true, nil
	case CodeTokenEmpty:
		return false, nil
	case CodeAuthExpired:
		// The session is dead server-side; drop it so the client does not
		// keep sealing with a revoked token.
		c.authMu.Lock()
		c.session = nil
		c.sealKey = nil
		c.authMu.Unlock()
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
