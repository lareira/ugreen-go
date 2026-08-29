// Package testclient provides client-side wire-protocol helpers for tests
// that drive the mock UGOS server (internal/mockugos) exactly as the real
// client will: the RSA login handshake, per-request token sealing, and
// envelope parsing.
//
// It is test-only. When the client's auth slice lands (issue #5: login, RSA
// seal, session), the auth helpers are replaced by the real client and this
// package is deleted.
package testclient

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// Envelope mirrors the wire contract: {code, msg, data, time} with an
// optional debug field on errors.
type Envelope struct {
	Code  int             `json:"code"`
	Msg   string          `json:"msg"`
	Data  json.RawMessage `json:"data"`
	Time  int64           `json:"time"`
	Debug string          `json:"debug,omitempty"`
}

// Session is an issued login session. PublicKey is the base64 PEM public
// key from the login response, used to seal the token for AuthHeaders.
type Session struct {
	Token     string
	TokenID   string
	PublicKey string
}

// Check performs the /verify/check handshake and returns the base64 PEM
// public key from the X-Rsa-Token header.
func Check(t *testing.T, s *mockugos.Server) string {
	t.Helper()
	resp := DoJSON(t, s, http.MethodPost, "/verify/check", map[string]any{"username": "admin"}, nil)
	pubKey := resp.Header.Get("X-Rsa-Token")
	if pubKey == "" {
		t.Fatal("missing X-Rsa-Token header")
	}
	if env := DecodeEnvelope(t, resp); env.Code != 200 {
		t.Fatalf("check: code = %d, want 200", env.Code)
	}
	return pubKey
}

// Login performs the full handshake — /verify/check then /verify/login with
// the RSA-encrypted password — and returns the issued session, including
// the public key from the login response.
func Login(t *testing.T, s *mockugos.Server, user, pass string) Session {
	t.Helper()
	pubKey := Check(t, s)
	resp := DoJSON(t, s, http.MethodPost, "/verify/login", map[string]any{
		"username":  user,
		"password":  RSAEncrypt(t, pubKey, pass),
		"keepalive": false,
		"otp":       true,
		"is_simple": true,
	}, nil)
	env := DecodeEnvelope(t, resp)
	if env.Code != 200 {
		t.Fatalf("login: code = %d, msg %q", env.Code, env.Msg)
	}
	var data struct {
		Token     string `json:"token"`
		TokenID   string `json:"token_id"`
		PublicKey string `json:"public_key"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatalf("decode login data: %v", err)
	}
	return Session{Token: data.Token, TokenID: data.TokenID, PublicKey: data.PublicKey}
}

// AuthHeaders returns the x-ugreen-token / x-ugreen-security-key headers for
// a session, with the token RSA-sealed per request using the session's
// public key.
func AuthHeaders(t *testing.T, s *mockugos.Server, sess Session) map[string]string {
	t.Helper()
	return map[string]string{
		"x-ugreen-token":        RSAEncrypt(t, sess.PublicKey, sess.Token),
		"x-ugreen-security-key": sess.TokenID,
	}
}

// RSAEncrypt encrypts plaintext with the base64 PEM public key from
// /verify/check, as the client does for the login password and the
// per-request token seal.
func RSAEncrypt(t *testing.T, pubKeyB64, plaintext string) string {
	t.Helper()
	der, err := base64.StdEncoding.DecodeString(pubKeyB64)
	if err != nil {
		t.Fatalf("decode public key: %v", err)
	}
	block, _ := pem.Decode(der)
	if block == nil {
		t.Fatal("public key is not PEM")
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatalf("parse public key: %v", err)
	}
	rsaPub, ok := pub.(*rsa.PublicKey)
	if !ok {
		t.Fatalf("public key is %T, want *rsa.PublicKey", pub)
	}
	ciphertext, err := rsa.EncryptPKCS1v15(rand.Reader, rsaPub, []byte(plaintext))
	if err != nil {
		t.Fatalf("rsa encrypt: %v", err)
	}
	return base64.StdEncoding.EncodeToString(ciphertext)
}

// DoJSON performs a request against the mock and returns the response.
func DoJSON(t *testing.T, s *mockugos.Server, method, path string, body any, headers map[string]string) *http.Response {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, s.URL()+strings.TrimPrefix(path, "/"), rdr)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := s.Client().Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	return resp
}

// DecodeEnvelope decodes the response body as an envelope and closes it.
func DecodeEnvelope(t *testing.T, resp *http.Response) Envelope {
	t.Helper()
	defer resp.Body.Close()
	var env Envelope
	if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	return env
}
