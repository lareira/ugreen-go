package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/system"
	"github.com/lareira/ugreen-go/volumes"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// serverName and serverVersion identify the MCP server in the initialize
// handshake. serverVersion is the MCP server's own version, independent of
// the SDK's client.Version: the SDK version is a dependency (sent to the
// NAS as the client-version header), not the consumer's version. The CLI
// and the MCP server are separate products and version themselves
// separately.
const (
	serverName    = "ugreen-mcp"
	serverVersion = "0.1.0"
)

// ugreenServer binds the UGOS client to the MCP tools. Tool handlers are
// methods so they can reach the client and the configured credentials.
type ugreenServer struct {
	c    *client.Client
	user string
	pass string

	// loginMu serializes the login tool's check-then-act: two concurrent
	// calls could both observe a logged-out session and both hit
	// /verify/login, defeating the guard. The client's own re-auth
	// single-flight (issue #6) only covers automatic 1024 recovery, not
	// explicit logins.
	loginMu sync.Mutex
}

// newMCPServer builds the MCP server with the ugreen_<domain>_<action>
// tool set. The auth domain (issue #11) and the system domain (issue
// #12) exist in the captured inventory; domain tools land with their
// delivery slices (docs/api.md).
func newMCPServer(c *client.Client, user, pass string) *mcp.Server {
	u := &ugreenServer{c: c, user: user, pass: pass}
	s := mcp.NewServer(&mcp.Implementation{Name: serverName, Version: serverVersion}, nil)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_auth_login",
		Description: "Log in to the UGOS Pro NAS with the configured credentials.",
	}, u.login)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_auth_logout",
		Description: "Log out of the UGOS Pro NAS, ending the current session.",
	}, u.logout)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_auth_status",
		Description: "Report whether the NAS session is currently logged in.",
	}, u.status)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_auth_heartbeat",
		Description: "Probe NAS connectivity with the public heartbeat endpoint.",
	}, u.heartbeat)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_system_info",
		Description: "Report the NAS hardware and system information: model, serial, firmware version, CPU, memory, and network.",
	}, u.systemInfo)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_system_firmware",
		Description: "Report the firmware version, whether an update is available, and the update process state.",
	}, u.systemFirmware)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_system_stats",
		Description: "Report live system readings: CPU, memory, network, disk, volume, and fan usage.",
	}, u.systemStats)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_volumes_list",
		Description: "List the storage volumes: name, filesystem, mount path, and usage.",
	}, u.volumesList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_volumes_create",
		Description: "Create a volume on a storage pool. The operation is synchronous; the volume appears in the list once formatting completes.",
	}, u.volumesCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_volumes_delete",
		Description: "Delete a volume. Password-protected: the current user's password is RSA-sealed and sent in the X-CurPass-Token and X-Cloud-Token headers, as the web UI does. A wrong password fails with error 1115.",
	}, u.volumesDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_volumes_usage",
		Description: "Report a volume's space usage breakdown: total, available, and the space consumed by shared folders, LUNs, snapshots, and system directories.",
	}, u.volumesUsage)
	return s
}

// login logs in with the configured credentials. The server logs in at
// startup, so this is for re-establishing a session after an explicit
// logout or a server-side revocation. When a session is already valid it
// is left alone: re-login issues a new session without invalidating the
// old one, so unconditional re-login would accumulate sessions on the NAS.
// The mutex makes the check-then-act atomic against concurrent calls.
//
// The re-login joins the client's single-flight re-auth (client.Reauth),
// so an explicit login never races the automatic 1024 recovery — both
// would otherwise hit /verify/login and accumulate two sessions. After a
// logout the stored credentials are gone (Logout clears them), so Reauth
// fails with ErrNoCredentials and the tool falls back to a full Login
// with the configured credentials.
func (u *ugreenServer) login(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	u.loginMu.Lock()
	defer u.loginMu.Unlock()
	ok, err := u.c.IsLoggedIn(ctx)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	if ok {
		return textResult(`{"logged_in":true}`), nil, nil
	}
	if err := u.c.Reauth(ctx); err != nil {
		if !errors.Is(err, client.ErrNoCredentials) {
			return nil, nil, errors.New(client.ErrorString(err))
		}
		if _, lerr := u.c.Login(ctx, u.user, u.pass); lerr != nil {
			return nil, nil, errors.New(client.ErrorString(lerr))
		}
	}
	return textResult(`{"logged_in":true}`), nil, nil
}

// logout ends the NAS session. A session that already expired answers
// 1024, which Logout surfaces raw (client/auth.go); the caller can
// re-login with ugreen_auth_login.
func (u *ugreenServer) logout(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	if err := u.c.Logout(ctx); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return textResult(`{"logged_in":false}`), nil, nil
}

// status reports whether the NAS session is currently logged in.
func (u *ugreenServer) status(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	ok, err := u.c.IsLoggedIn(ctx)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return textResult(fmt.Sprintf(`{"logged_in":%t}`, ok)), nil, nil
}

// heartbeat probes NAS connectivity with the public heartbeat endpoint.
func (u *ugreenServer) heartbeat(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	if err := u.c.Heartbeat(ctx); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return textResult(`{"ok":true}`), nil, nil
}

// systemInfo reports the NAS hardware and system information.
func (u *ugreenServer) systemInfo(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	info, err := system.GetMachineInfo(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(info), nil, nil
}

// systemFirmware reports the firmware version check and the update
// process state.
func (u *ugreenServer) systemFirmware(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	ver, err := system.GetFirmwareVersion(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	st, err := system.GetFirmwareStatus(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	result := map[string]any{
		"current_version":  st.CurrentVersion,
		"update_available": ver.HasVersion,
		"status":           st,
	}
	// A publish version of 0 means "no update known": omit it rather
	// than report a fabricated "0.0.0.0000".
	if ver.HasVersion {
		result["publish_version"] = system.VersionString(ver.PublishVersion)
	}
	return jsonResult(result), nil, nil
}

// systemStats reports the live system readings.
func (u *ugreenServer) systemStats(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	stats, err := system.GetLiveStats(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(stats), nil, nil
}

// volumesList reports the storage volumes.
func (u *ugreenServer) volumesList(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	vols, err := volumes.List(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"result": vols}), nil, nil
}

// volumesCreateArgs are the arguments of ugreen_volumes_create.
type volumesCreateArgs struct {
	Pool       string `json:"pool" jsonschema:"Storage pool name"`
	Size       string `json:"size" jsonschema:"Volume size, e.g. 17GB or 1TB"`
	Filesystem string `json:"filesystem,omitempty" jsonschema:"Filesystem: ext4 or btrfs (defaults to ext4)"`
}

// volumesCreate creates a volume on a storage pool. An omitted filesystem
// defaults to ext4, matching the CLI (ugreen volumes create --filesystem).
func (u *ugreenServer) volumesCreate(ctx context.Context, _ *mcp.CallToolRequest, args volumesCreateArgs) (*mcp.CallToolResult, any, error) {
	req := volumes.CreateRequest{}
	req.Pool = args.Pool
	req.Storage.Size = args.Size
	req.Storage.Filesystem = args.Filesystem
	if req.Storage.Filesystem == "" {
		req.Storage.Filesystem = "ext4"
	}
	if err := volumes.Create(ctx, u.c, req); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"created": true, "pool": args.Pool, "size": args.Size}), nil, nil
}

// volumesDeleteArgs are the arguments of ugreen_volumes_delete.
type volumesDeleteArgs struct {
	Device   string `json:"device" jsonschema:"Volume device path, e.g. /dev/mapper/..."`
	Password string `json:"password,omitempty" jsonschema:"NAS password for the operation (defaults to the configured login password)"`
}

// volumesDelete deletes a volume, sealing the password into the
// X-CurPass-Token and X-Cloud-Token headers.
func (u *ugreenServer) volumesDelete(ctx context.Context, _ *mcp.CallToolRequest, args volumesDeleteArgs) (*mcp.CallToolResult, any, error) {
	password := args.Password
	if password == "" {
		password = u.pass
	}
	if err := volumes.Delete(ctx, u.c, args.Device, password); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"deleted": true, "device": args.Device}), nil, nil
}

// volumesUsageArgs are the arguments of ugreen_volumes_usage.
type volumesUsageArgs struct {
	Pool   string `json:"pool" jsonschema:"Storage pool name"`
	Volume string `json:"volume" jsonschema:"Volume name, e.g. volume1"`
}

// volumesUsage reports a volume's space usage breakdown.
func (u *ugreenServer) volumesUsage(ctx context.Context, _ *mcp.CallToolRequest, args volumesUsageArgs) (*mcp.CallToolResult, any, error) {
	usage, err := volumes.Usage(ctx, u.c, args.Pool, args.Volume)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(usage), nil, nil
}

// textResult returns a tool result carrying a single text content block.
func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}

// jsonResult returns a tool result carrying v as JSON text.
func jsonResult(v any) *mcp.CallToolResult {
	b, err := json.Marshal(v)
	if err != nil {
		return textResult(fmt.Sprintf(`{"error":%q}`, err.Error()))
	}
	return textResult(string(b))
}

// newHandler builds the streamable HTTP handler for the MCP server,
// wrapped in the optional bearer-token middleware. With an empty token
// the endpoint is unauthenticated (trusted network assumption).
func newHandler(c *client.Client, user, pass, token string) http.Handler {
	s := newMCPServer(c, user, pass)
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, nil)
	return bearerAuth(token)(h)
}

// bearerAuth returns middleware that requires the configured bearer token
// on every request, or the identity middleware when token is empty. The
// comparison is constant-time; the static token never expires, so
// AllowMissingExpiration is set.
func bearerAuth(token string) func(http.Handler) http.Handler {
	if token == "" {
		return func(h http.Handler) http.Handler { return h }
	}
	verifier := func(_ context.Context, got string, _ *http.Request) (*auth.TokenInfo, error) {
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			return nil, fmt.Errorf("%w: invalid token", auth.ErrInvalidToken)
		}
		return &auth.TokenInfo{}, nil
	}
	return auth.RequireBearerToken(verifier, &auth.RequireBearerTokenOptions{
		AllowMissingExpiration: true,
	})
}
