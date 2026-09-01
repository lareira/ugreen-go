package client

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/lareira/ugreen-go/validate"
)

// Version is the SDK version, sent as the client-version request header.
const Version = "0.1.0"

// Defaults for the standard request headers (docs/api.md). ug-agent is the
// value captured from the web UI; the others are the SDK's own identifiers
// and can be overridden with options.
const (
	defaultClientID      = "ugreen-go"
	defaultUAgent        = "PC/WEB"
	defaultLanguage      = "en-US"
	defaultPort          = "9443"
	defaultReauthTimeout = 30 * time.Second
)

// Client is a UGOS Pro API client: base URL handling, the standard request
// headers, the response envelope, pagination, and authentication (login,
// per-request token sealing).
type Client struct {
	baseURL string
	http    *http.Client

	clientID      string
	clientVersion string
	ugAgent       string
	language      string

	pinMu sync.Mutex
	pin   string // hex SHA-256 fingerprint of the pinned cert, "" = unpinned

	authMu   sync.Mutex
	session  *Session       // current login session, nil until Login
	sealKey  *rsa.PublicKey // parsed session public key, used to seal the token
	username string         // last login username, kept for automatic re-auth
	password string         // last login password, kept for automatic re-auth

	// reauthMu guards the single-flight re-login state (see reauth in
	// auth.go).
	reauthMu      sync.Mutex
	flight        *reauthFlight // in-flight re-login, nil when idle
	reauthTimeout time.Duration // bound for the automatic re-login
}

// Option configures a Client.
type Option func(*options)

type options struct {
	baseURL            string
	insecureSkipVerify bool
	pinEnabled         bool
	pin                string
	clientID           string
	clientVersion      string
	ugAgent            string
	language           string
	reauthTimeout      time.Duration
}

// WithBaseURL sets the base URL verbatim (scheme, host, port, and path).
// New builds https://<host>:9443/ugreen/v1/ by default; this option is for
// tests and proxies.
func WithBaseURL(baseURL string) Option {
	return func(o *options) { o.baseURL = baseURL }
}

// WithInsecureSkipVerify disables TLS certificate verification. The default
// is off: self-signed NAS certificates fail verification unless pinned.
func WithInsecureSkipVerify() Option {
	return func(o *options) { o.insecureSkipVerify = true }
}

// WithCertPin enables trust-on-first-use certificate pinning: the first
// connection records the server's leaf-certificate fingerprint (hex SHA-256)
// and later connections fail if it changes. Chain verification is skipped,
// as NAS certificates are self-signed.
//
// Trust-on-first-use accepts whatever certificate the server presents on the
// first connection — a man-in-the-middle could be pinned. Verify the
// recorded fingerprint (PinnedFingerprint) out-of-band before relying on it,
// and persist it (e.g. in the CLI's config) to pass back via
// WithPinnedFingerprint on later runs.
func WithCertPin() Option {
	return func(o *options) { o.pinEnabled = true }
}

// WithPinnedFingerprint pins the client to a known certificate fingerprint
// (hex SHA-256 of the leaf certificate's DER, as recorded by
// PinnedFingerprint). Chain verification is skipped; connections fail if the
// server's certificate does not match. This is the durable form of pinning:
// persist the fingerprint from a WithCertPin session and pass it here on
// later runs.
func WithPinnedFingerprint(fp string) Option {
	return func(o *options) { o.pinEnabled = true; o.pin = fp }
}

// WithClientID overrides the client-id request header (default "ugreen-go").
func WithClientID(id string) Option {
	return func(o *options) { o.clientID = id }
}

// WithClientVersion overrides the client-version request header (default
// Version).
func WithClientVersion(v string) Option {
	return func(o *options) { o.clientVersion = v }
}

// WithUAgent overrides the ug-agent request header (default "PC/WEB", the
// value captured from the web UI).
func WithUAgent(agent string) Option {
	return func(o *options) { o.ugAgent = agent }
}

// WithLanguage overrides the x-specify-language request header (default
// "en-US").
func WithLanguage(lang string) Option {
	return func(o *options) { o.language = lang }
}

// WithReauthTimeout bounds the automatic re-login on auth expiry (1024,
// see reauth in auth.go). The re-login runs detached from the caller's
// context, so without a bound a hung login endpoint would block the caller
// that triggered it indefinitely. The default is 30s; values <= 0 fall
// back to the default.
func WithReauthTimeout(d time.Duration) Option {
	return func(o *options) { o.reauthTimeout = d }
}

// New returns a client for the given host, e.g. "192.168.20.20" or
// "https://nas.local:9443". The base URL is https://<host>:9443/ugreen/v1/.
// Host is conditionally required: only when WithBaseURL is not given, an
// empty host fails with a *validate.Error before anything is built
// (field-dependency validation, issue #8).
func New(host string, opts ...Option) (*Client, error) {
	o := options{
		clientID:      defaultClientID,
		clientVersion: Version,
		ugAgent:       defaultUAgent,
		language:      defaultLanguage,
	}
	for _, opt := range opts {
		opt(&o)
	}
	var v validate.Validator
	v.When(o.baseURL == "", func(v *validate.Validator) {
		v.Required("host", host)
	})
	if err := v.Err(); err != nil {
		return nil, err
	}
	base, err := buildBaseURL(o.baseURL, host)
	if err != nil {
		return nil, err
	}
	if o.pin != "" {
		if len(o.pin) != 64 {
			return nil, fmt.Errorf("client: pinned fingerprint must be 64 hex chars, got %d", len(o.pin))
		}
		if _, err := hex.DecodeString(o.pin); err != nil {
			return nil, fmt.Errorf("client: pinned fingerprint is not hex: %w", err)
		}
	}
	c := &Client{
		baseURL:       base,
		clientID:      o.clientID,
		clientVersion: o.clientVersion,
		ugAgent:       o.ugAgent,
		language:      o.language,
		pin:           o.pin,
		reauthTimeout: o.reauthTimeout,
	}
	if c.reauthTimeout <= 0 {
		c.reauthTimeout = defaultReauthTimeout
	}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if o.insecureSkipVerify || o.pinEnabled {
		tlsCfg.InsecureSkipVerify = true
	}
	if o.pinEnabled {
		tlsCfg.VerifyPeerCertificate = c.verifyPin
	}
	c.http = &http.Client{Transport: &http.Transport{TLSClientConfig: tlsCfg}}
	return c, nil
}

// BaseURL returns the client's base URL, e.g.
// https://192.168.20.20:9443/ugreen/v1/.
func (c *Client) BaseURL() string {
	return c.baseURL
}

// buildBaseURL returns the base URL for a host, or the explicit base URL
// (WithBaseURL) verbatim.
func buildBaseURL(explicit, host string) (string, error) {
	if explicit != "" {
		return normalizeBaseURL(explicit, false)
	}
	if host == "" {
		return "", errors.New("client: empty host")
	}
	if !strings.Contains(host, "://") {
		host = "https://" + host
	}
	return normalizeBaseURL(host, true)
}

// normalizeBaseURL validates the URL and ensures a trailing slash. When
// complete is true (host-derived URLs), it also defaults the port to 9443
// and appends the /ugreen/v1/ API prefix; explicit base URLs are used as-is.
func normalizeBaseURL(raw string, complete bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("client: parse base URL %q: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("client: base URL %q: scheme must be http or https", raw)
	}
	if u.Host == "" {
		return "", fmt.Errorf("client: base URL %q: missing host", raw)
	}
	if complete {
		if u.Port() == "" {
			u.Host = net.JoinHostPort(strings.Trim(u.Host, "[]"), defaultPort)
		}
		// Trim before the suffix check so a host that already carries the
		// prefix with a trailing slash (e.g. "https://nas.local/ugreen/v1/") is
		// not appended a second time.
		u.Path = strings.TrimRight(u.Path, "/")
		if !strings.HasSuffix(u.Path, "/ugreen/v1") {
			u.Path += "/ugreen/v1"
		}
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return u.String() + "/", nil
}

// Do performs a request against the base URL with the standard headers and
// the session's auth headers, and decodes the response envelope. On success
// (code 200) the envelope's data is decoded into out, which may be nil. On
// error the returned error is a typed *Error (see errors.go) carrying the
// envelope's code, msg, and debug.
//
// When the session expired (1024), Do re-authenticates automatically with
// the credentials from the last Login — single-flight, so concurrent
// requests share one re-login — and retries the request once. If the
// re-login fails, the returned error is the re-login's error wrapped with
// the request context.
func (c *Client) Do(ctx context.Context, method, path string, body any, query url.Values, out any) error {
	return c.DoWithHeaders(ctx, method, path, body, query, nil, out)
}

// DoWithHeaders is Do with extra request headers, e.g. the sealed-password
// headers of password-protected operations (X-CurPass-Token and
// X-Cloud-Token, as captured from the web UI's volume deletion). The extra
// headers are added after the standard and auth headers, so they can
// override them. The automatic re-auth on auth expiry (1024) applies
// exactly as in Do: the retried request carries the same extra headers.
func (c *Client) DoWithHeaders(ctx context.Context, method, path string, body any, query url.Values, extra http.Header, out any) error {
	env, err := c.doWithReauth(ctx, method, path, body, query, extra)
	if err != nil {
		return err
	}
	if out != nil {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return requestError(method, path, fmt.Errorf("decode data: %w", err))
		}
	}
	return nil
}

// doWithReauth performs a sealed request, retrying once after an automatic
// re-login when the session expired (1024). The retry is not repeated: a
// second 1024 is returned as-is, so a broken re-login cannot loop.
func (c *Client) doWithReauth(ctx context.Context, method, path string, body any, query url.Values, extra http.Header) (envelope, error) {
	env, _, err := c.do(ctx, method, path, body, query, true, extra)
	if err != nil {
		return envelope{}, err
	}
	if err := envelopeError(env); err != nil {
		if !IsAuthExpired(err) {
			return envelope{}, err
		}
		if rerr := c.reauth(ctx); rerr != nil {
			return envelope{}, requestError(method, path, fmt.Errorf("re-auth: %w", rerr))
		}
		env, _, err = c.do(ctx, method, path, body, query, true, extra)
		if err != nil {
			return envelope{}, err
		}
		if err := envelopeError(env); err != nil {
			return envelope{}, err
		}
	}
	return env, nil
}

// do performs a request against the base URL with the standard headers and,
// when seal is true, the session's auth headers, and returns the decoded
// envelope and response headers. Envelope error codes are returned as-is;
// callers check env.Code (see envelopeError). The login handshake passes
// seal=false: it is pre-auth and carries no session headers, matching the
// web UI's wire traffic. extra headers are applied last, so they can
// override the standard and auth headers.
func (c *Client) do(ctx context.Context, method, path string, body any, query url.Values, seal bool, extra http.Header) (envelope, http.Header, error) {
	u, err := url.Parse(c.baseURL + strings.TrimPrefix(path, "/"))
	if err != nil {
		return envelope{}, nil, fmt.Errorf("client: parse request URL: %w", err)
	}
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return envelope{}, nil, fmt.Errorf("client: marshal request body: %w", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), rdr)
	if err != nil {
		return envelope{}, nil, fmt.Errorf("client: new request: %w", err)
	}
	c.setStandardHeaders(req)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if seal {
		if err := c.sealRequest(req); err != nil {
			return envelope{}, nil, err
		}
	}
	// Assign the slice directly: Set in a loop would keep only the last
	// value per key, dropping multi-value headers. The assignment still
	// overrides the standard and auth headers for the keys present in
	// extra, as documented on DoWithHeaders.
	for k, vs := range extra {
		req.Header[k] = vs
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return envelope{}, nil, requestError(method, u.Path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		// The real NAS answers unknown routes with a bare HTTP 404 and an
		// empty body — no envelope (captured from UGOS Pro 1.17.0.0095).
		// Other errors may pair an HTTP error status with an error
		// envelope (e.g. HTTP 400 + code 1005), so parse the body first
		// and fall back to the bare status when there is no envelope.
		if env, err := decodeEnvelope(resp.Body); err == nil && env.Code != 0 {
			if e := envelopeError(env); e != nil {
				return envelope{}, nil, requestError(method, u.Path, e)
			}
		}
		return envelope{}, nil, requestError(method, u.Path, classifyError(resp.StatusCode, http.StatusText(resp.StatusCode), ""))
	}
	env, err := decodeEnvelope(resp.Body)
	if err != nil {
		return envelope{}, nil, requestError(method, u.Path, fmt.Errorf("decode envelope (HTTP %d): %w", resp.StatusCode, err))
	}
	return env, resp.Header, nil
}

// requestError wraps err with the request context (method and path).
func requestError(method, path string, err error) error {
	return fmt.Errorf("client: %s %s: %w", method, path, err)
}

// setStandardHeaders applies the standard request headers (docs/api.md) to
// every request.
func (c *Client) setStandardHeaders(req *http.Request) {
	req.Header.Set("client-id", c.clientID)
	req.Header.Set("client-version", c.clientVersion)
	req.Header.Set("ug-agent", c.ugAgent)
	req.Header.Set("x-specify-language", c.language)
}

// Get performs a GET request. query is appended as query parameters.
func (c *Client) Get(ctx context.Context, path string, query url.Values, out any) error {
	return c.Do(ctx, http.MethodGet, path, nil, query, out)
}

// Post performs a POST request with a JSON body.
func (c *Client) Post(ctx context.Context, path string, body any, out any) error {
	return c.Do(ctx, http.MethodPost, path, body, nil, out)
}

// Put performs a PUT request with a JSON body.
func (c *Client) Put(ctx context.Context, path string, body any, out any) error {
	return c.Do(ctx, http.MethodPut, path, body, nil, out)
}

// Delete performs a DELETE request.
func (c *Client) Delete(ctx context.Context, path string, query url.Values, out any) error {
	return c.Do(ctx, http.MethodDelete, path, nil, query, out)
}

// envelope is the UGOS response envelope: {code, msg, data, time}, with an
// optional debug field on errors. The HTTP status is always 200; the code
// lives in the envelope. Time is the server's per-request elapsed time in
// seconds (a float, as captured from the real NAS).
type envelope struct {
	Code  int             `json:"code"`
	Msg   string          `json:"msg"`
	Data  json.RawMessage `json:"data"`
	Time  float64         `json:"time"`
	Debug string          `json:"debug,omitempty"`
}

// decodeEnvelope decodes a response body as an envelope. A missing data
// field is treated as null.
func decodeEnvelope(r io.Reader) (envelope, error) {
	var env envelope
	if err := json.NewDecoder(r).Decode(&env); err != nil {
		return env, err
	}
	if len(env.Data) == 0 {
		env.Data = json.RawMessage("null")
	}
	return env, nil
}
