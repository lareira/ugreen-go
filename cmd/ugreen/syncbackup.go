package main

// Sync & Backup CLI commands (issue #26): settings and warnings, remote
// connections, tasks (list, detail, start/stop/delete, name and path
// checks), transfer/operation logs, storage pools, and the Syncthing
// device settings. Read-only commands reject --dry-run; task control
// commands preview their request.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/syncbackup"
	"github.com/spf13/cobra"
)

// newSyncBackupCmd builds the syncbackup domain.
func newSyncBackupCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "syncbackup",
		Short: "Sync & Backup: settings, tasks, connections, logs, and device settings",
	}
	cmd.AddCommand(
		newSyncBackupStatusCmd(a),
		newSyncBackupConnectionsCmd(a),
		newSyncBackupTasksCmd(a),
		newSyncBackupLogsCmd(a),
		newSyncBackupPoolsCmd(a),
		newSyncBackupDeviceCmd(a),
		newSyncBackupAPIKeyCmd(a),
	)
	return cmd
}

// syncBackupStatusResult is the output of "ugreen syncbackup status": the
// app's global settings and warnings.
type syncBackupStatusResult struct {
	General  *syncbackup.General  `json:"general"`
	Warnings *syncbackup.Warnings `json:"warnings"`
}

func (r syncBackupStatusResult) String() string {
	admin := "disabled"
	if r.General.AdministratorModeEnable != 0 {
		admin = "enabled"
	}
	versioning := "disabled"
	if r.General.VersionEnable != 0 {
		versioning = "enabled"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "administrator mode: %s\n", admin)
	fmt.Fprintf(&b, "versioning: %s\n", versioning)
	fmt.Fprintf(&b, "warnings: %d\n", len(r.Warnings.List))
	fmt.Fprintf(&b, "log level: %d", r.Warnings.LogLevel)
	return b.String()
}

func newSyncBackupStatusCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Report Sync & Backup settings and warnings",
		Long: `Reports the Sync & Backup app's global settings (GET
/v1/web/sync/general/get) and home-status warnings (GET
/v1/web/sync/warn/list).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup status' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			general, err := syncbackup.GetGeneral(cmd.Context(), c)
			if err != nil {
				return err
			}
			warnings, err := syncbackup.GetWarnings(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(syncBackupStatusResult{General: general, Warnings: warnings})
		},
	}
}

// syncBackupConnectionsResult is the output of
// "ugreen syncbackup connections list".
type syncBackupConnectionsResult struct {
	Connections []syncbackup.Connection `json:"connections"`
}

func (r syncBackupConnectionsResult) String() string {
	if len(r.Connections) == 0 {
		return "no connections"
	}
	var b strings.Builder
	for _, cn := range r.Connections {
		name := cn.DisplayName
		if name == "" {
			name = cn.Name
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\tstate=%d\n", name, cn.Protocol, cn.IP, cn.State)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newSyncBackupConnectionsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "connections",
		Short: "Remote sync/backup connections",
	}
	cmd.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List remote sync/backup connections",
			Long: `Lists the configured remote sync/backup connections (GET
/v1/web/sync/connection/list).`,
			RunE: func(cmd *cobra.Command, args []string) error {
				if a.dryRun {
					return errors.New("--dry-run applies to mutating commands only; 'syncbackup connections list' sends no request")
				}
				c, _, err := a.clientWithSession()
				if err != nil {
					return err
				}
				conns, err := syncbackup.ListConnections(cmd.Context(), c)
				if err != nil {
					return err
				}
				return a.printResult(syncBackupConnectionsResult{Connections: conns})
			},
		},
		newSyncBackupConnectionsCreateCmd(a),
	)
	return cmd
}

// syncBackupConnectionCreateResult is the output of
// "ugreen syncbackup connections create".
type syncBackupConnectionCreateResult struct {
	Protocol string `json:"protocol"`
	Name     string `json:"name"`
}

func (r syncBackupConnectionCreateResult) String() string {
	return fmt.Sprintf("created %s connection %s", r.Protocol, r.Name)
}

func newSyncBackupConnectionsCreateCmd(a *app) *cobra.Command {
	var protocol, name, ip, user, password string
	var port int
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a remote sync/backup connection",
		Long: `Creates a remote sync/backup connection (POST
/v1/web/sync/<protocol>/connection/create). Protocol selects the endpoint
segment, e.g. rsync, nas, syncthing, or webdav. With --dry-run the
request is previewed without sending it (the remote password is
redacted).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			req := syncbackup.ConnectionRequest{
				Name: name, Protocol: protocol, IP: ip,
				RemoteUser: user, RemotePassword: password, Port: port,
			}
			path, err := syncbackup.ConnectionCreatePath(protocol)
			if err != nil {
				return err
			}
			if a.dryRun {
				preview := req
				if preview.RemotePassword != "" {
					preview.RemotePassword = "<redacted>"
				}
				return a.previewRequest(http.MethodPost, path, preview)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := syncbackup.CreateConnection(cmd.Context(), c, protocol, req); err != nil {
				return err
			}
			return a.printResult(syncBackupConnectionCreateResult{Protocol: protocol, Name: name})
		},
	}
	cmd.Flags().StringVar(&protocol, "protocol", "", "connection protocol, e.g. rsync or nas (required)")
	cmd.Flags().StringVar(&name, "name", "", "connection name (required)")
	cmd.Flags().StringVar(&ip, "ip", "", "remote host address")
	cmd.Flags().StringVar(&user, "user", "", "remote username")
	cmd.Flags().StringVar(&password, "password", "", "remote password")
	cmd.Flags().IntVar(&port, "port", 0, "remote port")
	_ = cmd.MarkFlagRequired("protocol")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

// syncBackupTasksResult is the output of "ugreen syncbackup tasks list".
type syncBackupTasksResult struct {
	AllCount int               `json:"all_count"`
	Tasks    []syncbackup.Task `json:"tasks"`
}

func (r syncBackupTasksResult) String() string {
	if len(r.Tasks) == 0 {
		return "no tasks"
	}
	var b strings.Builder
	for _, t := range r.Tasks {
		id := t.ID
		if id == 0 {
			id = t.TaskID
		}
		fmt.Fprintf(&b, "%d\t%s\t%s\tstatus=%d\t%d%%\n", id, t.Name, t.TaskType, t.Status, t.Progress)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// syncBackupTaskResult is the output of "ugreen syncbackup tasks get".
type syncBackupTaskResult struct {
	Task *syncbackup.TaskDetail `json:"task"`
}

func (r syncBackupTaskResult) String() string {
	t := r.Task
	var b strings.Builder
	fmt.Fprintf(&b, "task %d: %s\n", t.TaskID, t.TaskName)
	fmt.Fprintf(&b, "status: %d\n", t.Status)
	fmt.Fprintf(&b, "progress: %v%%\n", t.Progress)
	fmt.Fprintf(&b, "items: %d/%d (failed %d)\n", t.Done, t.Total, t.Failed)
	fmt.Fprintf(&b, "transferred: %d bytes", t.TransferSize)
	return b.String()
}

// syncBackupTaskActionResult is the output of the task control commands.
type syncBackupTaskActionResult struct {
	TaskID int    `json:"task_id"`
	Action string `json:"action"`
}

func (r syncBackupTaskActionResult) String() string {
	return fmt.Sprintf("%s task %d", r.Action, r.TaskID)
}

// syncBackupTaskNameResult is the output of
// "ugreen syncbackup tasks check-name".
type syncBackupTaskNameResult struct {
	Name   string `json:"name"`
	Exists bool   `json:"exists"`
}

func (r syncBackupTaskNameResult) String() string {
	if r.Exists {
		return fmt.Sprintf("%s: name is taken", r.Name)
	}
	return fmt.Sprintf("%s: name is free", r.Name)
}

// syncBackupPathsResult is the output of
// "ugreen syncbackup tasks check-paths".
type syncBackupPathsResult struct {
	Invalid []syncbackup.PathStatus `json:"invalid"`
}

func (r syncBackupPathsResult) String() string {
	if len(r.Invalid) == 0 {
		return "all paths are readable"
	}
	var b strings.Builder
	for _, p := range r.Invalid {
		fmt.Fprintf(&b, "%s\tstatus=%d\n", p.Path, p.Status)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newSyncBackupTasksCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "tasks",
		Short: "Sync and backup tasks",
	}
	cmd.AddCommand(
		newSyncBackupTasksListCmd(a),
		newSyncBackupTasksCreateCmd(a),
		newSyncBackupTasksUpdateCmd(a),
		newSyncBackupTasksGetCmd(a),
		newSyncBackupTasksStartCmd(a),
		newSyncBackupTasksStopCmd(a),
		newSyncBackupTasksDeleteCmd(a),
		newSyncBackupTasksCheckNameCmd(a),
		newSyncBackupTasksCheckPathsCmd(a),
	)
	return cmd
}

func newSyncBackupTasksListCmd(a *app) *cobra.Command {
	var page, size int
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List sync and backup tasks",
		Long: `Lists the sync and backup tasks (GET
/v2/web/syncbackup/task/list), one page at a time.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup tasks list' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			p, err := syncbackup.ListTasks(cmd.Context(), c, syncbackup.WithPage(page), syncbackup.WithSize(size))
			if err != nil {
				return err
			}
			return a.printResult(syncBackupTasksResult{AllCount: p.AllCount, Tasks: p.List})
		},
	}
	cmd.Flags().IntVar(&page, "page", 1, "page number")
	cmd.Flags().IntVar(&size, "size", 100, "page size")
	return cmd
}

// taskRequestFlags are the flags shared by "tasks create" and "tasks
// update". The create command sets whole values; the update command also
// registers incremental list edits for the fields that are lists.
type taskRequestFlags struct {
	name           string
	protocol       string
	localPaths     []string
	remotePaths    []string
	connectID      int
	fileBackupType int
	syncMode       string
	executeNow     int

	localPathEdits  listFlags
	remotePathEdits listFlags
	weekEdits       listFlags
}

func (f *taskRequestFlags) add(cmd *cobra.Command, required bool) {
	cmd.Flags().StringVar(&f.name, "name", "", "task name (required)")
	cmd.Flags().StringVar(&f.protocol, "protocol", "", "connection protocol, e.g. rsync or nas")
	cmd.Flags().StringArrayVar(&f.localPaths, "local-path", nil, "local path (repeatable, required)")
	cmd.Flags().StringArrayVar(&f.remotePaths, "remote-path", nil, "remote path (repeatable, required)")
	cmd.Flags().IntVar(&f.connectID, "connect-id", 0, "connection id (required by the NAS)")
	cmd.Flags().IntVar(&f.fileBackupType, "file-backup-type", 0, "file backup type (1 incremental, 2 mirror, 3 multiversion)")
	cmd.Flags().StringVar(&f.syncMode, "sync-mode", "", "sync mode: increment, mirror, or version")
	cmd.Flags().IntVar(&f.executeNow, "execute-now", 0, "run immediately (1) or not (0)")
	if required {
		_ = cmd.MarkFlagRequired("name")
		_ = cmd.MarkFlagRequired("local-path")
		_ = cmd.MarkFlagRequired("remote-path")
		_ = cmd.MarkFlagRequired("connect-id")
		return
	}
	// Update only: --local-path / --remote-path remain as the legacy whole-list
	// setters; --set-local-path / --set-remote-path are the generic aliases.
	f.localPathEdits.register(cmd, "local-path", "local path")
	f.remotePathEdits.register(cmd, "remote-path", "remote path")
	f.weekEdits.register(cmd, "week", "scheduled week day")
}

func (f *taskRequestFlags) request() syncbackup.TaskRequest {
	return syncbackup.TaskRequest{
		TaskName:       f.name,
		Protocol:       f.protocol,
		ConnectID:      f.connectID,
		LocalPaths:     f.localPaths,
		RemotePaths:    f.remotePaths,
		FileBackupType: f.fileBackupType,
		SyncMode:       f.syncMode,
		ExecuteNow:     f.executeNow,
	}
}

// syncBackupTaskCreateResult is the output of "ugreen syncbackup tasks
// create".
type syncBackupTaskCreateResult struct {
	TaskID int `json:"task_id"`
}

func (r syncBackupTaskCreateResult) String() string {
	return fmt.Sprintf("created task %d", r.TaskID)
}

func newSyncBackupTasksCreateCmd(a *app) *cobra.Command {
	f := &taskRequestFlags{}
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a sync or backup task",
		Long: `Creates a sync or backup task (POST
/v2/web/syncbackup/task/create). The NAS requires a configured connection
(--connect-id). With --dry-run the request is previewed without sending
it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			req := f.request()
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v2/web/syncbackup/task/create", req)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			id, err := syncbackup.CreateTask(cmd.Context(), c, req)
			if err != nil {
				return err
			}
			return a.printResult(syncBackupTaskCreateResult{TaskID: id})
		},
	}
	f.add(cmd, true)
	return cmd
}

func newSyncBackupTasksUpdateCmd(a *app) *cobra.Command {
	f := &taskRequestFlags{}
	cmd := &cobra.Command{
		Use:   "update <taskID>",
		Short: "Update a sync or backup task",
		Long: `Updates a task (POST /v2/web/syncbackup/task/update). The
API is a full replacement, so the command reads the current task and
overlays only the flags you pass (read-modify-write); unexposed fields
are preserved. With --dry-run the request is previewed without sending
the update (the current task is still read, so credentials and network
are needed).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseTaskID(args[0])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			req, err := a.currentTaskRequest(cmd, c, id, f)
			if err != nil {
				return err
			}
			if a.dryRun {
				preview := struct {
					ID int `json:"id"`
					syncbackup.TaskRequest
				}{ID: id, TaskRequest: req}
				return a.previewRequest(http.MethodPost, "/v2/web/syncbackup/task/update", preview)
			}
			if err := syncbackup.UpdateTask(cmd.Context(), c, id, req); err != nil {
				return err
			}
			return a.printResult(syncBackupTaskActionResult{TaskID: id, Action: "updated"})
		},
	}
	f.add(cmd, false)
	return cmd
}

// currentTaskRequest reads the task and overlays only the flags the user
// passed, so a full-replacement update does not clobber unexposed fields.
func (a *app) currentTaskRequest(cmd *cobra.Command, c *client.Client, id int, f *taskRequestFlags) (syncbackup.TaskRequest, error) {
	current, err := syncbackup.FindTask(cmd.Context(), c, id)
	if err != nil {
		return syncbackup.TaskRequest{}, err
	}
	if current == nil {
		return syncbackup.TaskRequest{}, fmt.Errorf("task %d not found", id)
	}
	req := syncbackup.TaskRequestFromTask(*current)
	overlayString(cmd, "name", &req.TaskName, f.name)
	overlayString(cmd, "protocol", &req.Protocol, f.protocol)
	overlayInt(cmd, "connect-id", &req.ConnectID, f.connectID)
	overlayInt(cmd, "file-backup-type", &req.FileBackupType, f.fileBackupType)
	overlayString(cmd, "sync-mode", &req.SyncMode, f.syncMode)
	overlayInt(cmd, "execute-now", &req.ExecuteNow, f.executeNow)

	// Paths and weeks are lists: --local-path / --remote-path (and the
	// generic --set-* aliases) replace the whole list, while --add-* /
	// --rm-* edit the current entries.
	if cmd.Flags().Changed("local-path") || f.localPathEdits.changed(cmd, "local-path") {
		req.LocalPaths, err = f.localPathEdits.applyStrings(cmd, "local-path", "local-path", req.LocalPaths, f.localPaths)
		if err != nil {
			return syncbackup.TaskRequest{}, err
		}
	}
	if cmd.Flags().Changed("remote-path") || f.remotePathEdits.changed(cmd, "remote-path") {
		req.RemotePaths, err = f.remotePathEdits.applyStrings(cmd, "remote-path", "remote-path", req.RemotePaths, f.remotePaths)
		if err != nil {
			return syncbackup.TaskRequest{}, err
		}
	}
	if f.weekEdits.changed(cmd, "week") {
		req.WeekList, err = f.weekEdits.applyInts(cmd, "week", req.WeekList)
		if err != nil {
			return syncbackup.TaskRequest{}, err
		}
	}
	if err := req.Validate(); err != nil {
		return syncbackup.TaskRequest{}, err
	}
	return req, nil
}

func newSyncBackupTasksGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "get <taskID>",
		Short: "Report a task's live progress",
		Long: `Reports one task's live progress (GET
/v1/web/sync/task/detail?task_id=...).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup tasks get' sends no request")
			}
			id, err := parseTaskID(args[0])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			detail, err := syncbackup.GetTaskDetail(cmd.Context(), c, id)
			if err != nil {
				return err
			}
			return a.printResult(syncBackupTaskResult{Task: detail})
		},
	}
}

func newSyncBackupTasksStartCmd(a *app) *cobra.Command {
	return newSyncBackupTaskControlCmd(a, "start", "started", "Start a task", "Starts a task (POST /v2/web/syncbackup/task/action/start).", func(ctx context.Context, c *client.Client, id int) error {
		return syncbackup.StartTask(ctx, c, id)
	})
}

func newSyncBackupTasksStopCmd(a *app) *cobra.Command {
	return newSyncBackupTaskControlCmd(a, "stop", "stopped", "Stop a task", "Stops a running task (POST /v2/web/syncbackup/task/action/stop).", func(ctx context.Context, c *client.Client, id int) error {
		return syncbackup.StopTask(ctx, c, id)
	})
}

func newSyncBackupTasksDeleteCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete <taskID>",
		Short: "Delete a task",
		Long: `Deletes a task (DELETE /v2/web/syncbackup/task/delete?id=...).
With --dry-run the request is previewed without sending it.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseTaskID(args[0])
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodDelete, fmt.Sprintf("/v2/web/syncbackup/task/delete?id=%d", id), nil)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := syncbackup.DeleteTask(cmd.Context(), c, id); err != nil {
				return err
			}
			return a.printResult(syncBackupTaskActionResult{TaskID: id, Action: "deleted"})
		},
	}
	return cmd
}

// newSyncBackupTaskControlCmd builds a start/stop command. The wire path
// and action word differ; the rest is shared.
func newSyncBackupTaskControlCmd(a *app, action, past, short, long string, run func(context.Context, *client.Client, int) error) *cobra.Command {
	return &cobra.Command{
		Use:   action + " <taskID>",
		Short: short,
		Long:  long + " With --dry-run the request is previewed without sending it.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseTaskID(args[0])
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v2/web/syncbackup/task/action/"+action, map[string]any{"id": id})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := run(cmd.Context(), c, id); err != nil {
				return err
			}
			return a.printResult(syncBackupTaskActionResult{TaskID: id, Action: past})
		},
	}
}

func newSyncBackupTasksCheckNameCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "check-name <name>",
		Short: "Report whether a task name is taken",
		Long: `Reports whether a task name is already in use (GET
/v1/web/sync/taskname/check), as the web UI does before creating a task.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup tasks check-name' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			exists, err := syncbackup.TaskNameExists(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			return a.printResult(syncBackupTaskNameResult{Name: args[0], Exists: exists})
		},
	}
}

func newSyncBackupTasksCheckPathsCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "check-paths <path>...",
		Short: "Check that NAS paths are readable for a task",
		Long: `Checks that one or more NAS paths are readable (POST
/v2/web/syncbackup/task/path/check). An empty result means every path is
healthy; otherwise the failed paths are reported.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup tasks check-paths' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			invalid, err := syncbackup.CheckTaskPaths(cmd.Context(), c, args)
			if err != nil {
				return err
			}
			return a.printResult(syncBackupPathsResult{Invalid: invalid})
		},
	}
}

// syncBackupLogSummaryResult is the output of
// "ugreen syncbackup logs summary".
type syncBackupLogSummaryResult struct {
	Summary *syncbackup.LogSummary `json:"summary"`
}

func (r syncBackupLogSummaryResult) String() string {
	return fmt.Sprintf("transferring: %d", r.Summary.TransferringCount)
}

// syncBackupTaskLogsResult is the output of "ugreen syncbackup logs tasks".
type syncBackupTaskLogsResult struct {
	AllCount int                  `json:"all_count"`
	Logs     []syncbackup.TaskLog `json:"logs"`
}

func (r syncBackupTaskLogsResult) String() string {
	if len(r.Logs) == 0 {
		return "no task logs"
	}
	var b strings.Builder
	for _, l := range r.Logs {
		fmt.Fprintf(&b, "%s\t%s\t%s\n", l.Value, l.Label, l.Conn)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// syncBackupTransferLogsResult is the output of
// "ugreen syncbackup logs transfers".
type syncBackupTransferLogsResult struct {
	AllCount int                      `json:"all_count"`
	Logs     []syncbackup.TransferLog `json:"logs"`
}

func (r syncBackupTransferLogsResult) String() string {
	if len(r.Logs) == 0 {
		return "no transfer logs"
	}
	var b strings.Builder
	for _, l := range r.Logs {
		fmt.Fprintf(&b, "%d\t%s\t%s\n", l.TaskID, l.FilePath, l.Error)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// syncBackupOperationLogsResult is the output of
// "ugreen syncbackup logs operations".
type syncBackupOperationLogsResult struct {
	AllCount int                       `json:"all_count"`
	Logs     []syncbackup.OperationLog `json:"logs"`
}

func (r syncBackupOperationLogsResult) String() string {
	if len(r.Logs) == 0 {
		return "no operation logs"
	}
	var b strings.Builder
	for _, l := range r.Logs {
		fmt.Fprintf(&b, "%d\t%s\t%s\n", l.TaskID, l.EventMainType, l.Operator)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newSyncBackupLogsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Transfer and operation logs",
	}
	newPageFlags := func(c *cobra.Command, page, size *int) {
		c.Flags().IntVar(page, "page", 1, "page number")
		c.Flags().IntVar(size, "size", 100, "page size")
	}

	summary := &cobra.Command{
		Use:   "summary",
		Short: "Report the Transfer log summary counters",
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup logs summary' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			s, err := syncbackup.TaskLogSummary(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(syncBackupLogSummaryResult{Summary: s})
		},
	}

	var tp, ts int
	tasks := &cobra.Command{
		Use:   "tasks",
		Short: "List the task entries used by the log filters",
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup logs tasks' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			p, err := syncbackup.TaskLogs(cmd.Context(), c, syncbackup.WithPage(tp), syncbackup.WithSize(ts))
			if err != nil {
				return err
			}
			return a.printResult(syncBackupTaskLogsResult{AllCount: p.AllCount, Logs: p.List})
		},
	}
	newPageFlags(tasks, &tp, &ts)

	var xp, xs int
	transfers := &cobra.Command{
		Use:   "transfers",
		Short: "List the Transfer log",
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup logs transfers' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			p, err := syncbackup.TransferLogs(cmd.Context(), c, syncbackup.WithPage(xp), syncbackup.WithSize(xs))
			if err != nil {
				return err
			}
			return a.printResult(syncBackupTransferLogsResult{AllCount: p.AllCount, Logs: p.List})
		},
	}
	newPageFlags(transfers, &xp, &xs)

	var op, osize int
	operations := &cobra.Command{
		Use:   "operations",
		Short: "List the Operation log",
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup logs operations' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			p, err := syncbackup.OperationLogs(cmd.Context(), c, syncbackup.WithPage(op), syncbackup.WithSize(osize))
			if err != nil {
				return err
			}
			return a.printResult(syncBackupOperationLogsResult{AllCount: p.AllCount, Logs: p.List})
		},
	}
	newPageFlags(operations, &op, &osize)

	cmd.AddCommand(summary, tasks, transfers, operations)
	return cmd
}

// syncBackupPoolsResult is the output of "ugreen syncbackup pools".
type syncBackupPoolsResult struct {
	Pools []syncbackup.StoragePool `json:"pools"`
}

func (r syncBackupPoolsResult) String() string {
	if len(r.Pools) == 0 {
		return "no storage pools"
	}
	var b strings.Builder
	for _, p := range r.Pools {
		fmt.Fprintf(&b, "%s\t%s\n", p.Name, p.Label)
		for _, v := range p.Volumes {
			fmt.Fprintf(&b, "  %s\t%s\n", v.Name, v.Label)
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newSyncBackupPoolsCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "pools",
		Short: "List the storage pools available as backup targets",
		Long: `Lists the storage pools available as backup targets (GET
/v2/web/syncbackup/depend/storage/pool).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup pools' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			pools, err := syncbackup.StoragePools(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(syncBackupPoolsResult{Pools: pools})
		},
	}
}

// syncBackupDeviceResult is the output of "ugreen syncbackup device".
type syncBackupDeviceResult struct {
	SN    string                  `json:"sn"`
	Relay *syncbackup.RelayConfig `json:"relay"`
}

func (r syncBackupDeviceResult) String() string {
	return fmt.Sprintf("serial: %s\nrelay: %s", r.SN, r.Relay.Server)
}

func newSyncBackupDeviceCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "device",
		Short: "Report the Syncthing device settings",
		Long: `Reports the Syncthing device settings: the NAS serial number
(GET /v1/web/sync/syncthing/device/sn) and the relay configuration (GET
/v1/web/sync/syncthing/connection/config).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup device' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			sn, err := syncbackup.DeviceSN(cmd.Context(), c)
			if err != nil {
				return err
			}
			relay, err := syncbackup.GetRelayConfig(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(syncBackupDeviceResult{SN: sn, Relay: relay})
		},
	}
}

// syncBackupAPIKeyResult is the output of "ugreen syncbackup api-key".
type syncBackupAPIKeyResult struct {
	APIKey string `json:"api_key"`
}

func (r syncBackupAPIKeyResult) String() string { return r.APIKey }

func newSyncBackupAPIKeyCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "api-key",
		Short: "Report the Syncthing API key",
		Long:  "Reports the Syncthing API key (GET /v1/sync/syncthing/apiKey).",
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'syncbackup api-key' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			key, err := syncbackup.APIKey(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(syncBackupAPIKeyResult{APIKey: key})
		},
	}
}

// parseTaskID parses a task id argument.
func parseTaskID(s string) (int, error) {
	id, err := strconv.Atoi(s)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid task id %q", s)
	}
	return id, nil
}
