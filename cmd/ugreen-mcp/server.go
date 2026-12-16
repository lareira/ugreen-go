package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/lareira/ugreen-go/apps"
	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/files"
	"github.com/lareira/ugreen-go/system"
	"github.com/lareira/ugreen-go/volumes"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// serverName and serverVersion identify the MCP server in the initialize
// handshake. serverVersion is the MCP server's own version, independent of
// the SDK's client.Version: the SDK version is a dependency, not the
// consumer's version. The CLI and the MCP server are separate products and
// version themselves separately.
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
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_files_list",
		Description: "List the files and folders in a directory: name, type, and size.",
	}, u.filesList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_files_create",
		Description: "Create a folder. The parent must exist.",
	}, u.filesCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_files_move",
		Description: "Move one or more paths into a destination directory. The operation is asynchronous; the tool waits for the task to complete.",
	}, u.filesMove)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_files_copy",
		Description: "Copy one or more paths into a destination directory. The operation is asynchronous; the tool waits for the task to complete.",
	}, u.filesCopy)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_files_delete",
		Description: "Delete one or more paths. Without forever the paths go to the recycle bin.",
	}, u.filesDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_files_rename",
		Description: "Rename a file or folder. name is the new name, not a path.",
	}, u.filesRename)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_files_upload",
		Description: "Upload a file. The file bytes are sent raw with the upload parameters in the ug-param header, as the web UI does. mode is overwrite (default), skip, or keep.",
	}, u.filesUpload)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_files_download",
		Description: "Download a file. The final request carries no auth headers — the download is token-authenticated.",
	}, u.filesDownload)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_apps_list",
		Description: "List the App Center apps: name, app id, version, and running state. By default only installed apps are listed; all lists the full catalog.",
	}, u.appsList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_apps_install",
		Description: "Install an app. The operation is asynchronous; the tool waits for the install to complete.",
	}, u.appsInstall)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_apps_uninstall",
		Description: "Uninstall an app, removing its user data. The operation is asynchronous; the tool waits for the uninstall to complete.",
	}, u.appsUninstall)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_apps_start",
		Description: "Start an app.",
	}, u.appsStart)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_apps_stop",
		Description: "Stop an app.",
	}, u.appsStop)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_apps_status",
		Description: "Report the live service state of one or more apps: version, installed, and running state.",
	}, u.appsStatus)
	addSyncBackupTools(s, u)
	addLogsTools(s, u)
	addUserTools(s, u)
	addGroupTools(s, u)
	addShareTools(s, u)
	addISCSITools(s, u)
	addNetworkTools(s, u)
	addSnapshotTools(s, u)
	addDownloadTools(s, u)
	addPhotosTools(s, u)
	addTheaterTools(s, u)
	addRecycleTools(s, u)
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

// filesListArgs are the arguments of ugreen_files_list.
type filesListArgs struct {
	Path string `json:"path" jsonschema:"Directory to list, e.g. /volume1/ugtest16"`
}

// filesList reports the children of a directory.
func (u *ugreenServer) filesList(ctx context.Context, _ *mcp.CallToolRequest, args filesListArgs) (*mcp.CallToolResult, any, error) {
	entries, err := files.List(ctx, u.c, args.Path)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"path": args.Path, "entries": entries}), nil, nil
}

// filesCreateArgs are the arguments of ugreen_files_create.
type filesCreateArgs struct {
	Path string `json:"path" jsonschema:"Full path of the new folder, e.g. /volume1/ugtest16/newdir"`
}

// filesCreate creates a folder.
func (u *ugreenServer) filesCreate(ctx context.Context, _ *mcp.CallToolRequest, args filesCreateArgs) (*mcp.CallToolResult, any, error) {
	entry, err := files.CreateFolder(ctx, u.c, args.Path)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(entry), nil, nil
}

// filesMoveArgs are the arguments of ugreen_files_move and
// ugreen_files_copy.
type filesMoveArgs struct {
	Src []string `json:"src" jsonschema:"Source paths"`
	Dst string   `json:"dst" jsonschema:"Destination directory"`
}

// runFilesMoveCopy runs a move or copy, waiting for the async task to
// complete. The two tools share it — only the SDK call and the result
// word differ.
func (u *ugreenServer) runFilesMoveCopy(ctx context.Context, args filesMoveArgs, move bool, done string) (*mcp.CallToolResult, any, error) {
	var task *client.Task
	var err error
	if move {
		task, err = files.Move(ctx, u.c, args.Src, args.Dst)
	} else {
		task, err = files.Copy(ctx, u.c, args.Src, args.Dst)
	}
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	if _, err := task.Wait(ctx); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{done: true, "src": args.Src, "dst": args.Dst}), nil, nil
}

// filesMove moves paths into a destination directory, waiting for the
// async task to complete.
func (u *ugreenServer) filesMove(ctx context.Context, _ *mcp.CallToolRequest, args filesMoveArgs) (*mcp.CallToolResult, any, error) {
	return u.runFilesMoveCopy(ctx, args, true, "moved")
}

// filesCopy copies paths into a destination directory, waiting for the
// async task to complete.
func (u *ugreenServer) filesCopy(ctx context.Context, _ *mcp.CallToolRequest, args filesMoveArgs) (*mcp.CallToolResult, any, error) {
	return u.runFilesMoveCopy(ctx, args, false, "copied")
}

// filesDeleteArgs are the arguments of ugreen_files_delete.
type filesDeleteArgs struct {
	Paths   []string `json:"paths" jsonschema:"Paths to delete"`
	Forever bool     `json:"forever,omitempty" jsonschema:"Delete permanently instead of to the recycle bin"`
}

// filesDelete deletes paths.
func (u *ugreenServer) filesDelete(ctx context.Context, _ *mcp.CallToolRequest, args filesDeleteArgs) (*mcp.CallToolResult, any, error) {
	if err := files.Delete(ctx, u.c, args.Paths, args.Forever); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"deleted": true, "paths": args.Paths, "forever": args.Forever}), nil, nil
}

// filesRenameArgs are the arguments of ugreen_files_rename.
type filesRenameArgs struct {
	Path string `json:"path" jsonschema:"Path to rename"`
	Name string `json:"name" jsonschema:"New name, not a path"`
}

// filesRename renames a path.
func (u *ugreenServer) filesRename(ctx context.Context, _ *mcp.CallToolRequest, args filesRenameArgs) (*mcp.CallToolResult, any, error) {
	entry, err := files.Rename(ctx, u.c, args.Path, args.Name)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(entry), nil, nil
}

// filesUploadArgs are the arguments of ugreen_files_upload.
type filesUploadArgs struct {
	Dir  string `json:"dir" jsonschema:"Destination directory, e.g. /volume1/ugtest16"`
	Name string `json:"name" jsonschema:"File name"`
	Data string `json:"data" jsonschema:"File contents (base64-encoded)"`
	Mode string `json:"mode,omitempty" jsonschema:"Conflict mode: overwrite (default), skip, or keep"`
}

// filesUpload uploads a file. The contents arrive base64-encoded (MCP
// arguments are JSON strings); the tool decodes them and sends the raw
// bytes, as the web UI does.
func (u *ugreenServer) filesUpload(ctx context.Context, _ *mcp.CallToolRequest, args filesUploadArgs) (*mcp.CallToolResult, any, error) {
	mode, err := files.ParseUploadMode(args.Mode)
	if err != nil {
		return nil, nil, err
	}
	data, err := base64.StdEncoding.DecodeString(args.Data)
	if err != nil {
		return nil, nil, fmt.Errorf("data is not base64: %w", err)
	}
	if err := files.Upload(ctx, u.c, args.Dir, args.Name, data, mode); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"uploaded": true, "dir": args.Dir, "name": args.Name, "size": len(data)}), nil, nil
}

// filesDownloadArgs are the arguments of ugreen_files_download.
type filesDownloadArgs struct {
	Path string `json:"path" jsonschema:"Path to download"`
}

// filesDownload downloads a file and returns its contents base64-encoded.
func (u *ugreenServer) filesDownload(ctx context.Context, _ *mcp.CallToolRequest, args filesDownloadArgs) (*mcp.CallToolResult, any, error) {
	data, err := files.Download(ctx, u.c, args.Path)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"path": args.Path,
		"size": len(data),
		"data": base64.StdEncoding.EncodeToString(data),
	}), nil, nil
}

// appsListArgs are the arguments of ugreen_apps_list.
type appsListArgs struct {
	All bool `json:"all,omitempty" jsonschema:"List the full catalog instead of only installed apps"`
}

// appsList reports the App Center apps.
func (u *ugreenServer) appsList(ctx context.Context, _ *mcp.CallToolRequest, args appsListArgs) (*mcp.CallToolResult, any, error) {
	var opts []apps.ListOption
	if args.All {
		opts = append(opts, apps.WithInstalledOnly(false))
	}
	list, err := apps.List(ctx, u.c, opts...)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"result": list}), nil, nil
}

// appsInstallArgs are the arguments of ugreen_apps_install.
type appsInstallArgs struct {
	AppID  string `json:"appId" jsonschema:"App id, e.g. com.ugreen.editor"`
	Volume string `json:"volume,omitempty" jsonschema:"Install path, e.g. /volume1 (defaults to /volume1)"`
}

// appsInstall installs an app, waiting for the async install to complete.
func (u *ugreenServer) appsInstall(ctx context.Context, _ *mcp.CallToolRequest, args appsInstallArgs) (*mcp.CallToolResult, any, error) {
	volume := args.Volume
	if volume == "" {
		volume = "/volume1"
	}
	task, err := apps.Install(ctx, u.c, args.AppID, volume)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	if _, err := task.Wait(ctx); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"installed": true, "appId": args.AppID, "volume": volume}), nil, nil
}

// appsUninstallArgs are the arguments of ugreen_apps_uninstall.
type appsUninstallArgs struct {
	AppID string `json:"appId" jsonschema:"App id, e.g. com.ugreen.editor"`
}

// appsUninstall uninstalls an app, waiting for the async uninstall to
// complete.
func (u *ugreenServer) appsUninstall(ctx context.Context, _ *mcp.CallToolRequest, args appsUninstallArgs) (*mcp.CallToolResult, any, error) {
	task, err := apps.Uninstall(ctx, u.c, args.AppID)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	if _, err := task.Wait(ctx); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"uninstalled": true, "appId": args.AppID}), nil, nil
}

// appsCtlArgs are the arguments of ugreen_apps_start and
// ugreen_apps_stop.
type appsCtlArgs struct {
	AppID string `json:"appId" jsonschema:"App id, e.g. com.ugreen.editor"`
}

// appsStart starts an app.
func (u *ugreenServer) appsStart(ctx context.Context, _ *mcp.CallToolRequest, args appsCtlArgs) (*mcp.CallToolResult, any, error) {
	if err := apps.Start(ctx, u.c, args.AppID); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"started": true, "appId": args.AppID}), nil, nil
}

// appsStop stops an app.
func (u *ugreenServer) appsStop(ctx context.Context, _ *mcp.CallToolRequest, args appsCtlArgs) (*mcp.CallToolResult, any, error) {
	if err := apps.Stop(ctx, u.c, args.AppID); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"stopped": true, "appId": args.AppID}), nil, nil
}

// appsStatusArgs are the arguments of ugreen_apps_status.
type appsStatusArgs struct {
	AppIDs []string `json:"appIds" jsonschema:"App ids to report, e.g. [com.ugreen.iscsi]"`
}

// appsStatus reports the live service state of the requested apps.
func (u *ugreenServer) appsStatus(ctx context.Context, _ *mcp.CallToolRequest, args appsStatusArgs) (*mcp.CallToolResult, any, error) {
	statuses, err := apps.Status(ctx, u.c, args.AppIDs...)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"statuses": statuses}), nil, nil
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
