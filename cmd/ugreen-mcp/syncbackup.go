package main

// Sync & Backup MCP tools (issue #26): settings, connections, tasks, task
// control, logs, storage pools, and Syncthing device settings. The tools
// are named ugreen_syncbackup_<action> and mirror the CLI.

import (
	"context"
	"errors"
	"fmt"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/syncbackup"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// addSyncBackupTools registers the Sync & Backup tools on s.
func addSyncBackupTools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_status",
		Description: "Report the Sync & Backup app's global settings and home-status warnings.",
	}, u.syncbackupStatus)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_connections_list",
		Description: "List the configured remote sync/backup connections.",
	}, u.syncbackupConnectionsList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_connections_create",
		Description: "Create a remote sync/backup connection.",
	}, u.syncbackupConnectionsCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_tasks_list",
		Description: "List the sync and backup tasks, one page at a time.",
	}, u.syncbackupTasksList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_tasks_create",
		Description: "Create a sync or backup task. The NAS requires a configured connection id.",
	}, u.syncbackupTasksCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_tasks_update",
		Description: "Update a sync or backup task. The full task is required: name and both path lists.",
	}, u.syncbackupTasksUpdate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_tasks_get",
		Description: "Report one task's live progress.",
	}, u.syncbackupTasksGet)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_tasks_start",
		Description: "Start a task.",
	}, u.syncbackupTasksStart)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_tasks_stop",
		Description: "Stop a running task.",
	}, u.syncbackupTasksStop)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_tasks_delete",
		Description: "Delete a task.",
	}, u.syncbackupTasksDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_tasks_check_name",
		Description: "Report whether a task name is already taken.",
	}, u.syncbackupTasksCheckName)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_tasks_check_paths",
		Description: "Check that NAS paths are readable for a task.",
	}, u.syncbackupTasksCheckPaths)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_logs_summary",
		Description: "Report the Transfer log summary counters.",
	}, u.syncbackupLogsSummary)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_logs_tasks",
		Description: "List the task entries used by the log filters.",
	}, u.syncbackupLogsTasks)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_logs_transfers",
		Description: "List the Transfer log.",
	}, u.syncbackupLogsTransfers)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_logs_operations",
		Description: "List the Operation log.",
	}, u.syncbackupLogsOperations)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_pools",
		Description: "List the storage pools available as backup targets.",
	}, u.syncbackupPools)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_device",
		Description: "Report the Syncthing device settings: serial number and relay configuration.",
	}, u.syncbackupDevice)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_syncbackup_api_key",
		Description: "Report the Syncthing API key.",
	}, u.syncbackupAPIKey)
}

// syncbackupStatus reports the app's settings and warnings.
func (u *ugreenServer) syncbackupStatus(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	general, err := syncbackup.GetGeneral(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	warnings, err := syncbackup.GetWarnings(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"general": general, "warnings": warnings}), nil, nil
}

// syncbackupConnectionsList lists the remote connections.
func (u *ugreenServer) syncbackupConnectionsList(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	conns, err := syncbackup.ListConnections(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"result": conns}), nil, nil
}

// syncbackupPageArgs are the page/size arguments shared by the paginated
// Sync & Backup tools.
type syncbackupPageArgs struct {
	Page int `json:"page,omitempty" jsonschema:"Page number (default 1)"`
	Size int `json:"size,omitempty" jsonschema:"Page size (default 100)"`
}

// syncbackupConnectionCreateArgs are the arguments of
// ugreen_syncbackup_connections_create.
type syncbackupConnectionCreateArgs struct {
	Protocol string `json:"protocol" jsonschema:"Connection protocol, e.g. rsync or nas"`
	Name     string `json:"name" jsonschema:"Connection name"`
	IP       string `json:"ip,omitempty" jsonschema:"Remote host address"`
	User     string `json:"user,omitempty" jsonschema:"Remote username"`
	Password string `json:"password,omitempty" jsonschema:"Remote password"`
	Port     int    `json:"port,omitempty" jsonschema:"Remote port"`
}

// syncbackupConnectionsCreate creates a remote connection.
func (u *ugreenServer) syncbackupConnectionsCreate(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupConnectionCreateArgs) (*mcp.CallToolResult, any, error) {
	req := syncbackup.ConnectionRequest{
		Name: args.Name, Protocol: args.Protocol, IP: args.IP,
		RemoteUser: args.User, RemotePassword: args.Password, Port: args.Port,
	}
	if err := syncbackup.CreateConnection(ctx, u.c, args.Protocol, req); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"created": true, "protocol": args.Protocol, "name": args.Name}), nil, nil
}

// syncbackupTaskCreateArgs are the arguments of
// ugreen_syncbackup_tasks_create.
type syncbackupTaskCreateArgs struct {
	Name           string   `json:"name" jsonschema:"Task name"`
	Protocol       string   `json:"protocol,omitempty" jsonschema:"Connection protocol, e.g. rsync or nas"`
	LocalPaths     []string `json:"localPaths" jsonschema:"Local paths"`
	RemotePaths    []string `json:"remotePaths" jsonschema:"Remote paths"`
	ConnectID      int      `json:"connectId" jsonschema:"Connection id (required by the NAS)"`
	FileBackupType int      `json:"fileBackupType,omitempty" jsonschema:"File backup type: 1 incremental, 2 mirror, 3 multiversion"`
	SyncMode       string   `json:"syncMode,omitempty" jsonschema:"Sync mode: increment, mirror, or version"`
	ExecuteNow     int      `json:"executeNow,omitempty" jsonschema:"Run immediately (1) or not (0)"`
}

func (a syncbackupTaskCreateArgs) request() syncbackup.TaskRequest {
	return syncbackup.TaskRequest{
		TaskName:       a.Name,
		Protocol:       a.Protocol,
		ConnectID:      a.ConnectID,
		LocalPaths:     a.LocalPaths,
		RemotePaths:    a.RemotePaths,
		FileBackupType: a.FileBackupType,
		SyncMode:       a.SyncMode,
		ExecuteNow:     a.ExecuteNow,
	}
}

// syncbackupTaskUpdateArgs are the arguments of
// ugreen_syncbackup_tasks_update. Only taskId is required; the rest are
// optional and overlaid on the current task (read-modify-write).
type syncbackupTaskUpdateArgs struct {
	TaskID         int      `json:"taskId" jsonschema:"Task id"`
	Name           string   `json:"name,omitempty" jsonschema:"Task name"`
	Protocol       string   `json:"protocol,omitempty" jsonschema:"Connection protocol, e.g. rsync or nas"`
	LocalPaths     []string `json:"localPaths,omitempty" jsonschema:"Local paths"`
	RemotePaths    []string `json:"remotePaths,omitempty" jsonschema:"Remote paths"`
	ConnectID      int      `json:"connectId,omitempty" jsonschema:"Connection id"`
	FileBackupType int      `json:"fileBackupType,omitempty" jsonschema:"File backup type: 1 incremental, 2 mirror, 3 multiversion"`
	SyncMode       string   `json:"syncMode,omitempty" jsonschema:"Sync mode: increment, mirror, or version"`
	ExecuteNow     int      `json:"executeNow,omitempty" jsonschema:"Run immediately (1) or not (0)"`
}

// syncbackupTasksCreate creates a task.
func (u *ugreenServer) syncbackupTasksCreate(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupTaskCreateArgs) (*mcp.CallToolResult, any, error) {
	id, err := syncbackup.CreateTask(ctx, u.c, args.request())
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"created": true, "taskId": id}), nil, nil
}

// syncbackupTasksUpdate updates a task. The API is a full replacement, so
// the handler reads the current task and overlays the provided fields,
// preserving the ones the caller did not set (read-modify-write).
func (u *ugreenServer) syncbackupTasksUpdate(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupTaskUpdateArgs) (*mcp.CallToolResult, any, error) {
	if args.TaskID <= 0 {
		return nil, nil, fmt.Errorf("syncbackup: taskId is required")
	}
	page, err := syncbackup.ListTasks(ctx, u.c, syncbackup.WithPage(1), syncbackup.WithSize(1000))
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	var current *syncbackup.Task
	for i := range page.List {
		t := &page.List[i]
		if t.ID == args.TaskID || t.TaskID == args.TaskID {
			current = t
			break
		}
	}
	if current == nil {
		return nil, nil, fmt.Errorf("syncbackup: task %d not found", args.TaskID)
	}
	req := syncbackup.TaskRequestFromTask(*current)
	if args.Name != "" {
		req.TaskName = args.Name
	}
	if args.Protocol != "" {
		req.Protocol = args.Protocol
	}
	if len(args.LocalPaths) > 0 {
		req.LocalPaths = args.LocalPaths
	}
	if len(args.RemotePaths) > 0 {
		req.RemotePaths = args.RemotePaths
	}
	if args.ConnectID > 0 {
		req.ConnectID = args.ConnectID
	}
	if args.FileBackupType != 0 {
		req.FileBackupType = args.FileBackupType
	}
	if args.SyncMode != "" {
		req.SyncMode = args.SyncMode
	}
	if args.ExecuteNow != 0 {
		req.ExecuteNow = args.ExecuteNow
	}
	if err := syncbackup.UpdateTask(ctx, u.c, args.TaskID, req); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"updated": true, "taskId": args.TaskID}), nil, nil
}

// syncbackupTasksList lists a page of tasks.
func (u *ugreenServer) syncbackupTasksList(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupPageArgs) (*mcp.CallToolResult, any, error) {
	page, err := syncbackup.ListTasks(ctx, u.c, syncbackup.WithPage(args.Page), syncbackup.WithSize(args.Size))
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(page), nil, nil
}

// syncbackupTaskArgs are the arguments of the single-task tools.
type syncbackupTaskArgs struct {
	TaskID int `json:"taskId" jsonschema:"Task id"`
}

// syncbackupTasksGet reports one task's live progress.
func (u *ugreenServer) syncbackupTasksGet(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupTaskArgs) (*mcp.CallToolResult, any, error) {
	detail, err := syncbackup.GetTaskDetail(ctx, u.c, args.TaskID)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"task": detail}), nil, nil
}

// syncbackupTasksStart starts a task.
func (u *ugreenServer) syncbackupTasksStart(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupTaskArgs) (*mcp.CallToolResult, any, error) {
	if err := syncbackup.StartTask(ctx, u.c, args.TaskID); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"started": true, "taskId": args.TaskID}), nil, nil
}

// syncbackupTasksStop stops a task.
func (u *ugreenServer) syncbackupTasksStop(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupTaskArgs) (*mcp.CallToolResult, any, error) {
	if err := syncbackup.StopTask(ctx, u.c, args.TaskID); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"stopped": true, "taskId": args.TaskID}), nil, nil
}

// syncbackupTasksDelete deletes a task.
func (u *ugreenServer) syncbackupTasksDelete(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupTaskArgs) (*mcp.CallToolResult, any, error) {
	if err := syncbackup.DeleteTask(ctx, u.c, args.TaskID); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"deleted": true, "taskId": args.TaskID}), nil, nil
}

// syncbackupTaskNameArgs are the arguments of
// ugreen_syncbackup_tasks_check_name.
type syncbackupTaskNameArgs struct {
	Name string `json:"name" jsonschema:"Task name to check"`
}

// syncbackupTasksCheckName reports whether a task name is taken.
func (u *ugreenServer) syncbackupTasksCheckName(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupTaskNameArgs) (*mcp.CallToolResult, any, error) {
	exists, err := syncbackup.TaskNameExists(ctx, u.c, args.Name)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"name": args.Name, "exists": exists}), nil, nil
}

// syncbackupPathsArgs are the arguments of
// ugreen_syncbackup_tasks_check_paths.
type syncbackupPathsArgs struct {
	Paths []string `json:"paths" jsonschema:"NAS paths to check, e.g. [/volume1/ugtest16/src]"`
}

// syncbackupTasksCheckPaths checks that NAS paths are readable.
func (u *ugreenServer) syncbackupTasksCheckPaths(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupPathsArgs) (*mcp.CallToolResult, any, error) {
	invalid, err := syncbackup.CheckTaskPaths(ctx, u.c, args.Paths)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"invalid": invalid}), nil, nil
}

// syncbackupLogsSummary reports the Transfer log summary counters.
func (u *ugreenServer) syncbackupLogsSummary(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	summary, err := syncbackup.TaskLogSummary(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"summary": summary}), nil, nil
}

// syncbackupLogsTasks lists the task entries used by the log filters.
func (u *ugreenServer) syncbackupLogsTasks(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupPageArgs) (*mcp.CallToolResult, any, error) {
	page, err := syncbackup.TaskLogs(ctx, u.c, syncbackup.WithPage(args.Page), syncbackup.WithSize(args.Size))
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(page), nil, nil
}

// syncbackupLogsTransfers lists the Transfer log.
func (u *ugreenServer) syncbackupLogsTransfers(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupPageArgs) (*mcp.CallToolResult, any, error) {
	page, err := syncbackup.TransferLogs(ctx, u.c, syncbackup.WithPage(args.Page), syncbackup.WithSize(args.Size))
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(page), nil, nil
}

// syncbackupLogsOperations lists the Operation log.
func (u *ugreenServer) syncbackupLogsOperations(ctx context.Context, _ *mcp.CallToolRequest, args syncbackupPageArgs) (*mcp.CallToolResult, any, error) {
	page, err := syncbackup.OperationLogs(ctx, u.c, syncbackup.WithPage(args.Page), syncbackup.WithSize(args.Size))
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(page), nil, nil
}

// syncbackupPools lists the storage pools available as backup targets.
func (u *ugreenServer) syncbackupPools(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	pools, err := syncbackup.StoragePools(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"result": pools}), nil, nil
}

// syncbackupDevice reports the Syncthing device settings.
func (u *ugreenServer) syncbackupDevice(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	sn, err := syncbackup.DeviceSN(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	relay, err := syncbackup.GetRelayConfig(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"sn": sn, "relay": relay}), nil, nil
}

// syncbackupAPIKey reports the Syncthing API key.
func (u *ugreenServer) syncbackupAPIKey(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	key, err := syncbackup.APIKey(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"apiKey": key}), nil, nil
}
