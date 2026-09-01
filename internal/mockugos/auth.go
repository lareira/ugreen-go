package mockugos

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"time"

	"github.com/lareira/ugreen-go/client"
)

// loginRequest is the body of POST /verify/login, as captured from the web
// UI: only the username and the RSA-encrypted password.
type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"` // base64(RSA-PKCS1v1.5(password))
}

// handleCheck serves POST /verify/check: it returns the RSA-2048 public key
// in the X-Rsa-Token header (base64 PEM). SetCheckKey overrides the key,
// for tests that simulate a password sealed with a stale key.
func (s *Server) handleCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	w.Header().Set("X-Rsa-Token", s.checkKeyPEM())
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// SetCheckKey overrides the RSA key returned by /verify/check. Tests use
// it to simulate a password sealed with a stale key: the client seals
// with the check key, but the mock decrypts with its own key, so
// password-protected operations answer 1006 "Password decryption
// failed!", as the real NAS does.
func (s *Server) SetCheckKey(key *rsa.PrivateKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.checkKey = key
}

// checkKeyPEM returns the base64-encoded PEM of the /verify/check key
// (the override when set, the server's own key otherwise).
func (s *Server) checkKeyPEM() string {
	s.mu.Lock()
	key := s.checkKey
	s.mu.Unlock()
	if key == nil {
		key = s.key
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		panic(err)
	}
	block := pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: der})
	return base64.StdEncoding.EncodeToString(block)
}

// handleHeartbeat serves GET /verify/heartbeat, the no-auth connectivity
// endpoint of the API: it answers "is the NAS reachable?" before any login.
// The response data is empty; clients only check the envelope code. The
// request headers are recorded (see HeartbeatHeaders) so tests can assert
// the probe goes out without auth headers. SetHeartbeatError makes the
// probe fail with a UGOS error envelope.
func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.heartbeatHdr = r.Header.Clone()
	code, msg := s.heartbeatErrCode, s.heartbeatErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// handleLogin serves POST /verify/login: it decrypts the RSA-encrypted
// password, checks it against the registered users, and issues a session.
// SetLoginDelay makes the handshake take the given time, for re-auth
// single-flight tests.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.loginCount++
	delay := s.loginDelay
	block := s.loginBlock
	s.mu.Unlock()
	if block != nil {
		<-block
	}
	if delay > 0 {
		time.Sleep(delay)
	}
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		// The real NAS answers a malformed login body with 1005 "Parameter
		// error!" (captured from UGOS Pro 1.17.0.0095).
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	password, err := s.rsaDecrypt(req.Password)
	if err != nil {
		s.Error(w, client.CodeBadCredentials, "bad credentials")
		return
	}
	s.mu.Lock()
	want, ok := s.users[req.Username]
	s.mu.Unlock()
	if !ok || password != want {
		s.Error(w, client.CodeBadCredentials, "bad credentials")
		return
	}
	token := randomHex(16)
	s.mu.Lock()
	sess := &session{
		token:   token,
		tokenID: md5Hex(token),
		user:    req.Username,
		expires: time.Now().Add(s.ttl),
	}
	s.sessions[token] = sess
	authType := s.authType
	s.mu.Unlock()
	if authType == "" {
		authType = "header"
	}
	s.mu.Lock()
	version := s.systemVersion
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{
		"token":          token,
		"token_id":       sess.tokenID,
		"public_key":     s.publicKeyPEM(),
		"auth_type":      authType,
		"system_version": version,
	}, s.elapsed())
}

// handleIsLogin serves GET /verify/is_login, the session check: it answers
// "is the current session still valid?" with the user's profile data —
// wallpaper, avatar, need_bind, support_biometric — the shape captured
// from the real NAS (UGOS Pro 1.17.0.0095). Clients only check the
// envelope code; the data is informational. requireAuth rejects missing
// or expired sessions with 1010/1024, matching the real NAS.
// SetIsLoginError makes the check fail with a UGOS error envelope.
func (s *Server) handleIsLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	s.mu.Lock()
	code, msg := s.isLoginErrCode, s.isLoginErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{
		"wallpaper":         "4bcb3c629c7df7323c47e59a84c39207",
		"avatar":            "02342e8b92cb162a058046b48e67469a",
		"need_bind":         false,
		"support_biometric": true,
	}, s.elapsed())
}

// handleLogout serves PUT /verify/logout: it ends the session server-side
// (the token is revoked) and responds with an empty data object, as
// captured from the real NAS. Subsequent requests with the revoked token
// fail with 1024 (auth expired). SetLogoutError makes the logout fail
// with a UGOS error envelope without revoking the session.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	sess, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	code, msg := s.logoutErrCode, s.logoutErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	s.mu.Lock()
	delete(s.sessions, sess.token)
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// authExpired writes the 1024 error envelope and records the rejection
// (see AuthExpiredCount).
func (s *Server) authExpired(w http.ResponseWriter) {
	s.mu.Lock()
	s.authExpiredCount++
	s.mu.Unlock()
	s.Error(w, client.CodeAuthExpired, "auth expired")
}

// requireAuth validates the x-ugreen-token / x-ugreen-security-key headers
// and returns the session, or writes the error envelope and returns false.
func (s *Server) requireAuth(w http.ResponseWriter, r *http.Request) (*session, bool) {
	sealed := r.Header.Get("x-ugreen-token")
	if sealed == "" {
		s.Error(w, client.CodeTokenEmpty, "token empty")
		return nil, false
	}
	// The token is sealed exactly like the login password: base64 of an
	// RSA-PKCS1v1.5 encryption of the session token.
	token, err := s.rsaDecrypt(sealed)
	if err != nil {
		// The real NAS's code for an unsealable token is unverified; 1024
		// is the pragmatic choice because it triggers client re-login.
		// Provisional until captured.
		s.authExpired(w)
		return nil, false
	}
	s.mu.Lock()
	sess, ok := s.sessions[token]
	s.mu.Unlock()
	if !ok {
		s.authExpired(w)
		return nil, false
	}
	if r.Header.Get("x-ugreen-security-key") != sess.tokenID {
		s.authExpired(w)
		return nil, false
	}
	if time.Now().After(sess.expires) {
		s.authExpired(w)
		return nil, false
	}
	return sess, true
}

// publicKeyPEM returns the base64-encoded PEM of the mock's RSA public key,
// as carried by the X-Rsa-Token header and the login response. The PEM
// label is "RSA PUBLIC KEY" with PKIX DER inside, matching the real NAS
// (captured from UGOS Pro 1.17.0.0095).
func (s *Server) publicKeyPEM() string {
	der, err := x509.MarshalPKIXPublicKey(&s.key.PublicKey)
	if err != nil {
		panic(err)
	}
	block := pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: der})
	return base64.StdEncoding.EncodeToString(block)
}

// rsaDecrypt base64-decodes and RSA-decrypts an encrypted password or
// sealed token.
func (s *Server) rsaDecrypt(encrypted string) (string, error) {
	ciphertext, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", err
	}
	plaintext, err := rsa.DecryptPKCS1v15(rand.Reader, s.key, ciphertext)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

// Decrypt base64-decodes and RSA-decrypts a value sealed with the mock's
// public key (e.g. a client.SealPassword output), returning the
// plaintext. Tests use it to assert the round trip.
func (s *Server) Decrypt(encrypted string) string {
	plaintext, err := s.rsaDecrypt(encrypted)
	if err != nil {
		panic(err)
	}
	return plaintext
}

// randomHex returns n random bytes hex-encoded.
func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// md5Hex returns the 32-hex MD5 of s, the token_id derivation.
func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}
