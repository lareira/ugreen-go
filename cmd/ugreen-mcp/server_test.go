package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

// newTestClient builds a client pointed at the mock, mirroring the CLI
// test setup (cmd/ugreen/auth_test.go).
func newTestClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return c
}

// connectClient starts an httptest server for h and connects an MCP
// client to it. The session is closed before the server, so the client's
// standalone SSE stream terminates first.
func connectClient(t *testing.T, h http.Handler) *mcp.ClientSession {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1"}, nil)
	cs, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: ts.URL}, nil)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// callTool invokes a tool and returns its text content.
func callTool(t *testing.T, cs *mcp.ClientSession, name string) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name})
	if err != nil {
		t.Fatalf("CallTool(%s): %v", name, err)
	}
	if res.IsError {
		t.Fatalf("CallTool(%s): unexpected tool error: %v", name, res.Content)
	}
	if len(res.Content) != 1 {
		t.Fatalf("CallTool(%s): got %d content blocks, want 1", name, len(res.Content))
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("CallTool(%s): content is %T, want *TextContent", name, res.Content[0])
	}
	return tc.Text
}

// TestToolRegistration verifies the tools are named ugreen_<domain>_<action>
// and that the auth domain's four operations are registered.
func TestToolRegistration(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	got := make(map[string]bool, len(res.Tools))
	for _, tool := range res.Tools {
		got[tool.Name] = true
	}
	want := []string{
		"ugreen_auth_login",
		"ugreen_auth_logout",
		"ugreen_auth_status",
		"ugreen_auth_heartbeat",
		"ugreen_system_info",
		"ugreen_system_firmware",
		"ugreen_system_stats",
		"ugreen_volumes_list",
		"ugreen_volumes_create",
		"ugreen_volumes_delete",
		"ugreen_volumes_usage",
	}
	for _, name := range want {
		if !got[name] {
			t.Errorf("tool %q not registered; got %v", name, got)
		}
	}
	if len(res.Tools) != len(want) {
		t.Errorf("got %d tools, want %d: %v", len(res.Tools), len(want), got)
	}
}

// TestToolInvocation drives every tool through the MCP client against the
// mock, asserting the JSON text results.
func TestToolInvocation(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	if got := callTool(t, cs, "ugreen_auth_status"); got != `{"logged_in":true}` {
		t.Errorf("status = %q, want %q", got, `{"logged_in":true}`)
	}
	if got := callTool(t, cs, "ugreen_auth_heartbeat"); got != `{"ok":true}` {
		t.Errorf("heartbeat = %q, want %q", got, `{"ok":true}`)
	}
	// Login while already logged in must not issue a new session: re-login
	// does not invalidate the previous one, so it would accumulate
	// sessions on the NAS.
	if got := callTool(t, cs, "ugreen_auth_login"); got != `{"logged_in":true}` {
		t.Errorf("login = %q, want %q", got, `{"logged_in":true}`)
	}
	if got := s.LoginCount(); got != 1 {
		t.Errorf("LoginCount after no-op login = %d, want 1", got)
	}
	if got := callTool(t, cs, "ugreen_auth_logout"); got != `{"logged_in":false}` {
		t.Errorf("logout = %q, want %q", got, `{"logged_in":false}`)
	}
	if got := callTool(t, cs, "ugreen_auth_status"); got != `{"logged_in":false}` {
		t.Errorf("status after logout = %q, want %q", got, `{"logged_in":false}`)
	}
	if got := callTool(t, cs, "ugreen_auth_login"); got != `{"logged_in":true}` {
		t.Errorf("login = %q, want %q", got, `{"logged_in":true}`)
	}
	if got := callTool(t, cs, "ugreen_auth_status"); got != `{"logged_in":true}` {
		t.Errorf("status after login = %q, want %q", got, `{"logged_in":true}`)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount after re-login = %d, want 2", got)
	}
}

// TestConcurrentLogin verifies that concurrent ugreen_auth_login calls
// after a logout issue exactly one re-login: the check-then-act is
// serialized by the server's mutex, so the callers that lose the race see
// the fresh session and skip.
func TestConcurrentLogin(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))
	if got := callTool(t, cs, "ugreen_auth_logout"); got != `{"logged_in":false}` {
		t.Fatalf("logout = %q, want %q", got, `{"logged_in":false}`)
	}

	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "ugreen_auth_login"})
			if err != nil {
				t.Errorf("CallTool(ugreen_auth_login): %v", err)
				return
			}
			if res.IsError {
				t.Errorf("CallTool(ugreen_auth_login): unexpected tool error: %v", res.Content)
				return
			}
			if got := res.Content[0].(*mcp.TextContent).Text; got != `{"logged_in":true}` {
				t.Errorf("login = %q, want %q", got, `{"logged_in":true}`)
			}
		}()
	}
	wg.Wait()

	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount after concurrent logins = %d, want 2", got)
	}
}

// TestSystemTools drives the system tools through the MCP client against
// the mock, asserting the JSON text results carry the captured shapes
// (issue #12).
func TestSystemTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_system_info: the machine identity and hardware.
	info := callToolJSON(t, cs, "ugreen_system_info")
	common, ok := info["common"].(map[string]any)
	if !ok {
		t.Fatalf("system_info missing common: %v", info)
	}
	if common["model"] != "DXP4800 Plus" || common["serial"] != "0123456789ABCDEF" {
		t.Errorf("common = %v, want model and serial", common)
	}
	if common["system_version"] != "1.17.0.0095" {
		t.Errorf("system_version = %v, want 1.17.0.0095", common["system_version"])
	}

	// ugreen_system_firmware: the version check merged with the update
	// state.
	fw := callToolJSON(t, cs, "ugreen_system_firmware")
	if fw["current_version"] != "1.17.0.0095" || fw["update_available"] != true {
		t.Errorf("firmware = %v, want current_version and update_available", fw)
	}
	if fw["publish_version"] != "1.19.1.0126" {
		t.Errorf("publish_version = %v, want 1.19.1.0126", fw["publish_version"])
	}
	status, ok := fw["status"].(map[string]any)
	if !ok {
		t.Fatalf("firmware missing status: %v", fw)
	}
	if status["running"] != false {
		t.Errorf("status.running = %v, want false", status["running"])
	}

	// No update available: publish_version must be omitted, not reported
	// as a fabricated "0.0.0.0000".
	s.SetFirmwareVersion(117000095, 0, false)
	fw = callToolJSON(t, cs, "ugreen_system_firmware")
	if fw["update_available"] != false {
		t.Errorf("update_available = %v, want false", fw["update_available"])
	}
	if _, has := fw["publish_version"]; has {
		t.Errorf("publish_version = %v, want omitted when no update is available", fw["publish_version"])
	}

	// ugreen_system_stats: the live readings overview.
	stats := callToolJSON(t, cs, "ugreen_system_stats")
	overview, ok := stats["overview"].(map[string]any)
	if !ok {
		t.Fatalf("system_stats missing overview: %v", stats)
	}
	cpu, ok := overview["cpu"].([]any)
	if !ok || len(cpu) != 1 {
		t.Fatalf("overview.cpu = %v, want one sample", overview["cpu"])
	}
	if cpu[0].(map[string]any)["used_percent"] != 9.68 {
		t.Errorf("cpu sample = %v, want used_percent 9.68", cpu[0])
	}
}

// callToolJSON invokes a tool and parses its text content as JSON.
func callToolJSON(t *testing.T, cs *mcp.ClientSession, name string) map[string]any {
	t.Helper()
	text := callTool(t, cs, name)
	var got map[string]any
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("CallTool(%s): result is not JSON: %v (%q)", name, err, text)
	}
	return got
}

// callToolArgs invokes a tool with JSON arguments and returns its text
// content.
func callToolArgs(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool(%s): %v", name, err)
	}
	if res.IsError {
		t.Fatalf("CallTool(%s): unexpected tool error: %v", name, res.Content)
	}
	if len(res.Content) != 1 {
		t.Fatalf("CallTool(%s): got %d content blocks, want 1", name, len(res.Content))
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("CallTool(%s): content is %T, want *TextContent", name, res.Content[0])
	}
	return tc.Text
}

// TestVolumeTools drives the volume tools through the MCP client against
// the mock, asserting the JSON text results (issue #17).
func TestVolumeTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_volumes_list: the default volume.
	list := callToolJSON(t, cs, "ugreen_volumes_list")
	vols, ok := list["result"].([]any)
	if !ok || len(vols) != 1 {
		t.Fatalf("volumes_list = %v, want one volume", list)
	}
	v := vols[0].(map[string]any)
	if v["name"] != "volume1" || v["filesystem"] != "ext4" || v["poolname"] != "pool1" {
		t.Errorf("volume = %v, want volume1/ext4/pool1", v)
	}

	// ugreen_volumes_create: creates a second volume. The filesystem is
	// omitted to pin the ext4 default (matching the CLI).
	var created map[string]any
	if err := json.Unmarshal([]byte(callToolArgs(t, cs, "ugreen_volumes_create", map[string]any{
		"pool": "pool1", "size": "17GB",
	})), &created); err != nil {
		t.Fatalf("volumes_create result is not JSON: %v", err)
	}
	if created["created"] != true {
		t.Errorf("volumes_create = %v, want created:true", created)
	}
	if got := s.VolumeCount(); got != 2 {
		t.Errorf("volume count = %d, want 2", got)
	}
	// The created volume must carry the defaulted filesystem.
	list = callToolJSON(t, cs, "ugreen_volumes_list")
	vols = list["result"].([]any)
	if len(vols) != 2 {
		t.Fatalf("volumes_list = %v, want two volumes", list)
	}
	if fs := vols[1].(map[string]any)["filesystem"]; fs != "ext4" {
		t.Errorf("created volume filesystem = %v, want ext4 (default)", fs)
	}

	// ugreen_volumes_usage: the space usage breakdown.
	var usage map[string]any
	if err := json.Unmarshal([]byte(callToolArgs(t, cs, "ugreen_volumes_usage", map[string]any{
		"pool": "pool1", "volume": "volume1",
	})), &usage); err != nil {
		t.Fatalf("volumes_usage result is not JSON: %v", err)
	}
	if usage["finished"] != true {
		t.Errorf("volumes_usage = %v, want finished:true", usage)
	}
	if usage["total"].(float64) <= 0 {
		t.Errorf("volumes_usage total = %v, want > 0", usage["total"])
	}

	// ugreen_volumes_delete: deletes the created volume with the
	// configured password.
	var deleted map[string]any
	if err := json.Unmarshal([]byte(callToolArgs(t, cs, "ugreen_volumes_delete", map[string]any{
		"device": "/dev/mapper/ug_A5AB5F_1765636904_pool1-volume2",
	})), &deleted); err != nil {
		t.Fatalf("volumes_delete result is not JSON: %v", err)
	}
	if deleted["deleted"] != true {
		t.Errorf("volumes_delete = %v, want deleted:true", deleted)
	}
	if got := s.VolumeCount(); got != 1 {
		t.Errorf("volume count = %d, want 1", got)
	}
}

// TestVolumeDeleteWrongPassword verifies that a wrong password surfaces
// as a tool error with the 1115 incorrect-password code.
func TestVolumeDeleteWrongPassword(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "ugreen_volumes_delete",
		Arguments: map[string]any{
			"device":   "/dev/mapper/ug_A5AB5F_1765636904_pool1-volume1",
			"password": "wrong-password",
		},
	})
	if err != nil {
		t.Fatalf("CallTool(ugreen_volumes_delete): %v", err)
	}
	if !res.IsError {
		t.Fatal("ugreen_volumes_delete with wrong password: want a tool error")
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "1115") {
		t.Errorf("error text = %q, want the 1115 incorrect-password code", text)
	}
	if got := s.VolumeCount(); got != 1 {
		t.Errorf("volume count = %d, want 1 (delete must not succeed)", got)
	}
}

// TestToolError verifies that a failed operation surfaces as a tool error
// (IsError) with the decorated UGOS error text.
func TestToolError(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)

	// The server holds the wrong password, so login fails with 1003.
	cs := connectClient(t, newHandler(c, testUser, "wrong", ""))
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "ugreen_auth_login"})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError {
		t.Fatalf("login with wrong password: got success %v, want tool error", res.Content)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "error 1003") || !strings.Contains(text, "bad credentials") {
		t.Errorf("error text = %q, want it to contain %q", text, "error 1003 (bad credentials)")
	}
}

// TestBearerToken verifies the optional endpoint auth: without a token
// configured every request passes; with a token, requests without it (or
// with a wrong one) are rejected with 401, and the full MCP flow works
// with the right token.
func TestBearerToken(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// No token configured: requests pass through.
	open := httptest.NewServer(newHandler(c, testUser, testPassword, ""))
	t.Cleanup(open.Close)
	if code := postInitialize(t, open.URL, ""); code != http.StatusOK {
		t.Errorf("no-token handler: status = %d, want 200", code)
	}

	// Token configured: missing or wrong token is rejected.
	secured := httptest.NewServer(newHandler(c, testUser, testPassword, "secret"))
	t.Cleanup(secured.Close)
	if code := postInitialize(t, secured.URL, ""); code != http.StatusUnauthorized {
		t.Errorf("missing token: status = %d, want 401", code)
	}
	if code := postInitialize(t, secured.URL, "Bearer wrong"); code != http.StatusUnauthorized {
		t.Errorf("wrong token: status = %d, want 401", code)
	}

	// The right token drives the full MCP flow.
	ts := httptest.NewServer(newHandler(c, testUser, testPassword, "secret"))
	t.Cleanup(ts.Close)
	cc := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1"}, nil)
	cs, err := cc.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   ts.URL,
		HTTPClient: &http.Client{Transport: &bearerTransport{token: "secret"}},
	}, nil)
	if err != nil {
		t.Fatalf("Connect with token: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	if got := callTool(t, cs, "ugreen_auth_status"); got != `{"logged_in":true}` {
		t.Errorf("status = %q, want %q", got, `{"logged_in":true}`)
	}
}

// bearerTransport injects an Authorization header into every request.
type bearerTransport struct {
	token string
}

func (b *bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(req)
}

// postInitialize sends a minimal initialize request and returns the
// response status.
func postInitialize(t *testing.T, url, authHeader string) int {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

// TestLoadConfig verifies environment parsing: defaults, overrides, and
// validation failures.
func TestLoadConfig(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}

	t.Run("defaults", func(t *testing.T) {
		cfg, err := loadConfig(env(map[string]string{
			"UGREEN_HOST":     "nas.local",
			"UGREEN_USER":     "admin",
			"UGREEN_PASSWORD": "hunter2",
		}))
		if err != nil {
			t.Fatalf("loadConfig: %v", err)
		}
		if cfg.Addr != ":8080" {
			t.Errorf("Addr = %q, want %q", cfg.Addr, ":8080")
		}
		if cfg.Insecure {
			t.Error("Insecure = true, want false")
		}
		if cfg.Token != "" {
			t.Errorf("Token = %q, want empty", cfg.Token)
		}
	})

	t.Run("overrides", func(t *testing.T) {
		cfg, err := loadConfig(env(map[string]string{
			"UGREEN_HOST":      "nas.local",
			"UGREEN_USER":      "admin",
			"UGREEN_PASSWORD":  "hunter2",
			"UGREEN_INSECURE":  "true",
			"UGREEN_MCP_TOKEN": "secret",
			"UGREEN_MCP_ADDR":  "127.0.0.1:9000",
		}))
		if err != nil {
			t.Fatalf("loadConfig: %v", err)
		}
		if !cfg.Insecure || cfg.Token != "secret" || cfg.Addr != "127.0.0.1:9000" {
			t.Errorf("overrides not applied: %+v", cfg)
		}
	})

	t.Run("missing required", func(t *testing.T) {
		_, err := loadConfig(env(map[string]string{"UGREEN_USER": "admin"}))
		if err == nil {
			t.Fatal("loadConfig: want error for missing host/password")
		}
		if !strings.Contains(err.Error(), "UGREEN_HOST") || !strings.Contains(err.Error(), "UGREEN_PASSWORD") {
			t.Errorf("error = %q, want it to name the missing vars", err)
		}
	})

	t.Run("invalid insecure", func(t *testing.T) {
		_, err := loadConfig(env(map[string]string{
			"UGREEN_HOST":     "nas.local",
			"UGREEN_USER":     "admin",
			"UGREEN_PASSWORD": "hunter2",
			"UGREEN_INSECURE": "maybe",
		}))
		if err == nil {
			t.Fatal("loadConfig: want error for invalid UGREEN_INSECURE")
		}
	})
}
