// Package syncbackup is the resource package for the syncbackup domain of
// the UGOS Pro API: the Sync & Backup app's remote connections, sync and
// backup tasks, task control, transfer/operation logs, and the app's
// Syncthing device settings. See doc.go for the domain overview and
// docs/api.md for the endpoint inventory.
package syncbackup

import (
	"context"
	"net/url"
	"strconv"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// General is the Sync & Backup app's global settings, the shape of
// GET /v1/web/sync/general/get captured from UGOS Pro 1.17.0.0095.
type General struct {
	AdministratorModeEnable  int    `json:"administrator_mode_enable"`
	DBMigrationPath          string `json:"db_migration_path"`
	DefSaveNum               int    `json:"def_save_num"`
	DefaultSpeed             int    `json:"default_speed"`
	ID                       int    `json:"id"`
	IsAdmin                  bool   `json:"is_admin"`
	SpeedLimitEnable         int    `json:"speed_limit_enable"`
	TransferLogReservedItems int    `json:"transfer_log_reserved_items"`
	TransferLogReservedTime  int    `json:"transfer_log_reserved_time"`
	UID                      int    `json:"uid"`
	User                     string `json:"user"`
	VersionEnable            int    `json:"version_enable"`
}

// GetGeneral fetches the Sync & Backup app's global settings (GET
// /v1/web/sync/general/get).
func GetGeneral(ctx context.Context, c *client.Client) (*General, error) {
	var out General
	if err := c.Get(ctx, "/v1/web/sync/general/get", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Warning is one home-status warning of the Sync & Backup app, the shape
// of an entry of GET /v1/web/sync/warn/list (captured from UGOS Pro
// 1.17.0.0095; the list is empty on a NAS with no active warnings, so the
// entry shape is provisional).
type Warning struct {
	ID       int    `json:"id"`
	TaskID   int    `json:"task_id"`
	TaskName string `json:"task_name"`
	Type     string `json:"type"`
	Level    int    `json:"level"`
	Message  string `json:"message"`
	Time     int64  `json:"time"`
	Read     bool   `json:"read"`
}

// Warnings is the home-status warning list, the shape of GET
// /v1/web/sync/warn/list: the warnings and the app's log level.
type Warnings struct {
	List     []Warning `json:"list"`
	LogLevel int       `json:"log_level"`
}

// GetWarnings fetches the Sync & Backup home-status warnings (GET
// /v1/web/sync/warn/list).
func GetWarnings(ctx context.Context, c *client.Client) (*Warnings, error) {
	var out Warnings
	if err := c.Get(ctx, "/v1/web/sync/warn/list", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Connection is one remote sync/backup connection (a NAS, rsync target,
// WebDAV server, or similar), the shape of GET
// /v1/web/sync/connection/list captured from UGOS Pro 1.17.0.0095. The
// list is empty on a NAS with no configured connections, so the entry
// shape is provisional.
type Connection struct {
	ConnectID        int    `json:"connect_id"`
	ConnectUUID      string `json:"connect_uuid"`
	V1ConnID         int    `json:"v1_conn_id"`
	Name             string `json:"connect_name"`
	DisplayName      string `json:"display_name"`
	Protocol         string `json:"protocol"`
	SyncProtocol     string `json:"sync_protocol"`
	IP               string `json:"ip"`
	State            int    `json:"connect_state"`
	Version          string `json:"version"`
	SpeedLimitEnable int    `json:"speed_limit_enable"`
	SpeedLimit       int    `json:"speed_limit"`
	Note             string `json:"note"`
	DeviceType       string `json:"device_type"`
	APIVersion       string `json:"api_version"`
}

// ListConnections fetches the configured remote sync/backup connections
// (GET /v1/web/sync/connection/list).
func ListConnections(ctx context.Context, c *client.Client) ([]Connection, error) {
	var out struct {
		Result []Connection `json:"result"`
	}
	if err := c.Get(ctx, "/v1/web/sync/connection/list", nil, &out); err != nil {
		return nil, err
	}
	return out.Result, nil
}

// PageOptions configures a paginated list request (page / size query
// parameters).
type PageOptions struct {
	Page int
	Size int
}

// PageOption sets a PageOptions field.
type PageOption func(*PageOptions)

// WithPage sets the page number (default 1).
func WithPage(n int) PageOption { return func(o *PageOptions) { o.Page = n } }

// WithSize sets the page size (default 100).
func WithSize(n int) PageOption { return func(o *PageOptions) { o.Size = n } }

// pageQuery returns the page/size query parameters, defaulting to page 1
// and size 100.
func pageQuery(opts []PageOption) url.Values {
	o := PageOptions{Page: 1, Size: 100}
	for _, opt := range opts {
		opt(&o)
	}
	if o.Page <= 0 {
		o.Page = 1
	}
	if o.Size <= 0 {
		o.Size = 100
	}
	return url.Values{
		"page": {strconv.Itoa(o.Page)},
		"size": {strconv.Itoa(o.Size)},
	}
}

// Task is one sync or backup task, the shape of an entry of GET
// /v2/web/syncbackup/task/list (the current Sync & Backup API, captured
// from the app's web bundle). The list is empty on a NAS with no tasks, so
// the entry shape is provisional; the v1 fields (backup_dest, the backup_*
// paths) are included because the app's older API uses them.
type Task struct {
	ID                  int      `json:"id"`
	TaskID              int      `json:"task_id"`
	Name                string   `json:"task_name"`
	TaskType            string   `json:"task_type"`
	Protocol            string   `json:"protocol"`
	BackupType          string   `json:"backup_type"`
	BackupDest          int      `json:"backup_dest"`
	SyncDest            int      `json:"sync_dest"`
	ConnectID           int      `json:"connect_id"`
	ConnectName         string   `json:"connect_name"`
	LocalPaths          []string `json:"local_paths"`
	RemotePaths         []string `json:"remote_paths"`
	BackupLocalPaths    []string `json:"backup_local_paths"`
	BackupRemotePaths   []string `json:"backup_remote_paths"`
	FileBackupType      int      `json:"file_backup_type"`
	SyncMode            string   `json:"sync_mode"`
	Status              int      `json:"status"`
	Progress            int      `json:"progress"`
	IsSchedule          int      `json:"is_schedule"`
	IntervalType        int      `json:"interval_type"`
	IntervalUnit        string   `json:"interval_unit"`
	WeekList            []int    `json:"week_list"`
	Hour                string   `json:"hour"`
	Minute              string   `json:"minute"`
	StartBackupSchedule bool     `json:"start_backup_schedule"`
	StartBackupPolicy   bool     `json:"start_backup_policy"`
	SaveVersions        int      `json:"save_versions"`
	LimitSize           int64    `json:"limit_size"`
	BackupMode          int      `json:"backup_mode"`
	InsertExtBackup     bool     `json:"insert_ext_backup"`
	CreatedAt           int64    `json:"created_at"`
	UpdatedAt           int64    `json:"updated_at"`
}

// TaskPage is one page of sync/backup tasks, the shape of GET
// /v2/web/syncbackup/task/list.
type TaskPage struct {
	AllCount int    `json:"all_count"`
	Count    int    `json:"count"`
	List     []Task `json:"list"`
}

// ListTasks fetches a page of sync/backup tasks (GET
// /v2/web/syncbackup/task/list). The default page is 1 and the default
// size 100.
func ListTasks(ctx context.Context, c *client.Client, opts ...PageOption) (*TaskPage, error) {
	var out TaskPage
	if err := c.Get(ctx, "/v2/web/syncbackup/task/list", pageQuery(opts), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// FindTask finds a task by id, paging through the list so a task beyond
// the first page is still found. It returns nil, nil when the task does
// not exist.
func FindTask(ctx context.Context, c *client.Client, taskID int) (*Task, error) {
	if err := requireTaskID(taskID); err != nil {
		return nil, err
	}
	const pageSize = 100
	for page := 1; ; page++ {
		p, err := ListTasks(ctx, c, WithPage(page), WithSize(pageSize))
		if err != nil {
			return nil, err
		}
		for i := range p.List {
			if p.List[i].ID == taskID || p.List[i].TaskID == taskID {
				return &p.List[i], nil
			}
		}
		if len(p.List) == 0 || page*pageSize >= p.AllCount {
			return nil, nil
		}
	}
}

// TaskRequest is the body of the v2 task create/update endpoints: the task
// name, the local and remote paths, the connection, and the optional
// schedule and backup-mode fields. The server requires the name and both
// path lists; the rest are optional. Task creation additionally needs a
// configured connection (connect_id): without one the NAS answers 1014
// "Connection error. Please recreate the connection".
type TaskRequest struct {
	TaskName            string   `json:"task_name"`
	TaskType            string   `json:"task_type,omitempty"`
	Protocol            string   `json:"protocol,omitempty"`
	BackupDest          int      `json:"backup_dest,omitempty"`
	SyncDest            int      `json:"sync_dest,omitempty"`
	ConnectID           int      `json:"connect_id,omitempty"`
	LocalPaths          []string `json:"local_paths"`
	RemotePaths         []string `json:"remote_paths"`
	FileBackupType      int      `json:"file_backup_type,omitempty"`
	SyncMode            string   `json:"sync_mode,omitempty"`
	StartBackupSchedule bool     `json:"start_backup_schedule,omitempty"`
	IsSchedule          int      `json:"is_schedule"`
	IntervalType        int      `json:"interval_type,omitempty"`
	IntervalUnit        string   `json:"interval_unit,omitempty"`
	WeekList            []int    `json:"week_list,omitempty"`
	Hour                string   `json:"hour,omitempty"`
	Minute              string   `json:"minute,omitempty"`
	StartBackupPolicy   bool     `json:"start_backup_policy,omitempty"`
	SaveVersions        int      `json:"save_versions,omitempty"`
	LimitSize           int64    `json:"limit_size,omitempty"`
	ExecuteNow          int      `json:"execute_now,omitempty"`
	BackupMode          int      `json:"backup_mode,omitempty"`
	InsertExtBackup     bool     `json:"insert_ext_backup,omitempty"`
}

// Validate checks the fields the server requires on both create and
// update: a non-empty name and non-empty local and remote path lists with
// no blank paths. Creation additionally requires a connection id; see
// validateCreate.
func (r TaskRequest) Validate() error {
	return r.validate(false)
}

// validate checks the common fields and, when requireConnection is set,
// a positive connection id (creation requires one; update accepts a task
// whose stored connection id is 0).
func (r TaskRequest) validate(requireConnection bool) error {
	var v validate.Validator
	v.Required("name", r.TaskName)
	if requireConnection && r.ConnectID <= 0 {
		v.Required("connectID", "")
	}
	if len(r.LocalPaths) == 0 {
		v.Required("localPaths", "")
	}
	for _, p := range r.LocalPaths {
		v.Required("localPaths", p)
	}
	if len(r.RemotePaths) == 0 {
		v.Required("remotePaths", "")
	}
	for _, p := range r.RemotePaths {
		v.Required("remotePaths", p)
	}
	return v.Err()
}

// TaskRequestFromTask builds a TaskRequest from a listed Task, so an
// update can start from the current values and overlay only the changed
// fields (the API is a full replacement, not a patch).
func TaskRequestFromTask(t Task) TaskRequest {
	local := t.LocalPaths
	if len(local) == 0 {
		local = t.BackupLocalPaths
	}
	remote := t.RemotePaths
	if len(remote) == 0 {
		remote = t.BackupRemotePaths
	}
	return TaskRequest{
		TaskName:            t.Name,
		TaskType:            t.TaskType,
		Protocol:            t.Protocol,
		BackupDest:          t.BackupDest,
		SyncDest:            t.SyncDest,
		ConnectID:           t.ConnectID,
		LocalPaths:          local,
		RemotePaths:         remote,
		FileBackupType:      t.FileBackupType,
		SyncMode:            t.SyncMode,
		StartBackupSchedule: t.StartBackupSchedule,
		IsSchedule:          t.IsSchedule,
		IntervalType:        t.IntervalType,
		IntervalUnit:        t.IntervalUnit,
		WeekList:            t.WeekList,
		Hour:                t.Hour,
		Minute:              t.Minute,
		StartBackupPolicy:   t.StartBackupPolicy,
		SaveVersions:        t.SaveVersions,
		LimitSize:           t.LimitSize,
		BackupMode:          t.BackupMode,
		InsertExtBackup:     t.InsertExtBackup,
	}
}

// CreateTask creates a sync or backup task (POST
// /v2/web/syncbackup/task/create) and returns its id. The request must
// carry a connection id for the NAS to accept it; without one the server
// answers 1014 "Connection error. Please recreate the connection".
func CreateTask(ctx context.Context, c *client.Client, req TaskRequest) (int, error) {
	if err := req.validate(true); err != nil {
		return 0, err
	}
	var out struct {
		TaskID int `json:"task_id"`
	}
	if err := c.Post(ctx, "/v2/web/syncbackup/task/create", req, &out); err != nil {
		return 0, err
	}
	return out.TaskID, nil
}

// updateTaskRequest is the body of POST
// /v2/web/syncbackup/task/update: the TaskRequest fields plus the task id.
type updateTaskRequest struct {
	ID int `json:"id"`
	TaskRequest
}

// UpdateTask updates a task (POST /v2/web/syncbackup/task/update). The
// server requires the id, name, and both path lists, so the request is a
// full replacement, not a partial patch: an optional field left empty is
// omitted from the body and therefore cleared.
func UpdateTask(ctx context.Context, c *client.Client, taskID int, req TaskRequest) error {
	if err := requireTaskID(taskID); err != nil {
		return err
	}
	if err := req.Validate(); err != nil {
		return err
	}
	return c.Post(ctx, "/v2/web/syncbackup/task/update", updateTaskRequest{ID: taskID, TaskRequest: req}, nil)
}

// ConnectionRequest is the body of the v1 connection-create endpoint: a
// remote sync/backup target. The exact required fields depend on the
// protocol; the name is required and the rest are optional.
type ConnectionRequest struct {
	Name             string `json:"connect_name"`
	Protocol         string `json:"protocol,omitempty"`
	IP               string `json:"ip,omitempty"`
	RemoteUser       string `json:"remote_user,omitempty"`
	RemotePassword   string `json:"remote_password,omitempty"`
	Port             int    `json:"port,omitempty"`
	Note             string `json:"note,omitempty"`
	SpeedLimitEnable int    `json:"speed_limit_enable,omitempty"`
	SpeedLimit       int    `json:"speed_limit,omitempty"`
}

// CreateConnection creates a remote sync/backup connection (POST
// /v1/web/sync/<protocol>/connection/create). Protocol selects the
// endpoint segment (e.g. "rsync", "nas", "syncthing", "webdav"); it is
// copied into the body when the request does not set it.
func CreateConnection(ctx context.Context, c *client.Client, protocol string, req ConnectionRequest) error {
	var v validate.Validator
	v.Required("protocol", protocol)
	v.Required("name", req.Name)
	if err := v.Err(); err != nil {
		return err
	}
	if req.Protocol == "" {
		req.Protocol = protocol
	}
	path, err := ConnectionCreatePath(protocol)
	if err != nil {
		return err
	}
	return c.Post(ctx, path, req, nil)
}

// ConnectionCreatePath validates a protocol and returns the connection
// create path for it, e.g. /v1/web/sync/rsync/connection/create. It is
// exported so callers that preview the request (the CLI's --dry-run) use
// the same validation and escaping as the real call.
func ConnectionCreatePath(protocol string) (string, error) {
	if !validProtocolSegment(protocol) {
		return "", &validate.Error{Fields: []validate.FieldError{{
			Field: "protocol", Msg: "must be a lowercase protocol name",
		}}}
	}
	return "/v1/web/sync/" + url.PathEscape(protocol) + "/connection/create", nil
}

// validProtocolSegment reports whether p is safe as one URL path segment:
// lowercase letters, digits, hyphen, and underscore only. It rejects
// path separators and reserved characters that could change the request
// target.
func validProtocolSegment(p string) bool {
	if p == "" {
		return false
	}
	for _, r := range p {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

// /v1/web/sync/task/detail captured from UGOS Pro 1.17.0.0095.
type TaskDetail struct {
	AvgDownloadSpeed  float64 `json:"avg_download_speed"`
	AvgSpeed          float64 `json:"avg_speed"`
	AvgUploadSpeed    float64 `json:"avg_upload_speed"`
	BackupType        string  `json:"backup_type"`
	Completed         int64   `json:"completed"`
	Done              int64   `json:"done"`
	DownloadCompleted int64   `json:"download_completed"`
	DownloadTotal     int64   `json:"download_total"`
	EndTime           int64   `json:"end_time"`
	ErrorFiles        string  `json:"error_files"`
	ErrorStr          string  `json:"error_str"`
	Failed            int64   `json:"failed"`
	FilterFileCount   int     `json:"filter_file_count"`
	FilterFileList    []any   `json:"filter_file_list"`
	IsSchedule        int     `json:"is_schedule"`
	NeedTotalItems    int64   `json:"need_total_items"`
	Progress          float64 `json:"progress"`
	Protocol          string  `json:"protocol"`
	StartTime         int64   `json:"start_time"`
	Status            int     `json:"status"`
	TaskDetailID      string  `json:"task_detail_id"`
	TaskID            int     `json:"task_id"`
	TaskName          string  `json:"task_name"`
	TaskNameStamp     string  `json:"task_name_stamp"`
	Total             int64   `json:"total"`
	TransferSize      int64   `json:"transfer_size"`
	TransferType      int     `json:"transfer_type"`
	UID               int     `json:"uid"`
	UploadCompleted   int64   `json:"upload_completed"`
	UploadTotal       int64   `json:"upload_total"`
	User              string  `json:"user"`
}

// GetTaskDetail fetches one task's live progress (GET
// /v1/web/sync/task/detail?task_id=...).
func GetTaskDetail(ctx context.Context, c *client.Client, taskID int) (*TaskDetail, error) {
	if err := requireTaskID(taskID); err != nil {
		return nil, err
	}
	var out TaskDetail
	query := url.Values{"task_id": {strconv.Itoa(taskID)}}
	if err := c.Get(ctx, "/v1/web/sync/task/detail", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// taskActionRequest is the body of the v2 task action endpoints: the task
// id.
type taskActionRequest struct {
	ID int `json:"id"`
}

// StartTask starts a task (POST
// /v2/web/syncbackup/task/action/start).
func StartTask(ctx context.Context, c *client.Client, taskID int) error {
	if err := requireTaskID(taskID); err != nil {
		return err
	}
	return c.Post(ctx, "/v2/web/syncbackup/task/action/start", taskActionRequest{ID: taskID}, nil)
}

// StopTask stops a running task (POST
// /v2/web/syncbackup/task/action/stop).
func StopTask(ctx context.Context, c *client.Client, taskID int) error {
	if err := requireTaskID(taskID); err != nil {
		return err
	}
	return c.Post(ctx, "/v2/web/syncbackup/task/action/stop", taskActionRequest{ID: taskID}, nil)
}

// DeleteTask deletes a task (DELETE /v2/web/syncbackup/task/delete?id=...).
func DeleteTask(ctx context.Context, c *client.Client, taskID int) error {
	if err := requireTaskID(taskID); err != nil {
		return err
	}
	query := url.Values{"id": {strconv.Itoa(taskID)}}
	return c.Delete(ctx, "/v2/web/syncbackup/task/delete", query, nil)
}

// requireTaskID rejects a missing or non-positive task id with a typed
// validation error.
func requireTaskID(taskID int) error {
	if taskID > 0 {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{{
		Field: "taskID", Msg: "must be a positive integer",
	}}}
}

// TaskNameExists reports whether a task name is already taken (GET
// /v1/web/sync/taskname/check). The web UI uses it to reject duplicate
// names before creating a task.
func TaskNameExists(ctx context.Context, c *client.Client, name string) (bool, error) {
	var v validate.Validator
	v.Required("name", name)
	if err := v.Err(); err != nil {
		return false, err
	}
	var out struct {
		Result bool `json:"result"`
	}
	query := url.Values{"task_name": {name}}
	if err := c.Get(ctx, "/v1/web/sync/taskname/check", query, &out); err != nil {
		return false, err
	}
	return out.Result, nil
}

// PathPermissionRead is the permission checked by CheckTaskPaths: read
// access to the path (the value the web UI sends, perm: 1).
const PathPermissionRead = 1

// PathStatus is one path-check result (POST
// /v2/web/syncbackup/task/path/check): the checked path and its status.
// Status 0 is healthy (the web UI treats non-zero entries as invalid).
type PathStatus struct {
	Path   string `json:"path"`
	Status int    `json:"status"`
}

// pathCheckRequest is the body of POST
// /v2/web/syncbackup/task/path/check, as the web UI sends it: the
// connection (0 for local NAS paths), the permission to check, and the
// paths.
type pathCheckRequest struct {
	ConnectID int      `json:"connect_id"`
	Perm      int      `json:"perm"`
	Paths     []string `json:"paths"`
}

// CheckTaskPaths checks that NAS paths are readable for a task (POST
// /v2/web/syncbackup/task/path/check). An empty result means every path
// is healthy; entries are the failed paths.
func CheckTaskPaths(ctx context.Context, c *client.Client, paths []string) ([]PathStatus, error) {
	var v validate.Validator
	if len(paths) == 0 {
		v.Required("paths", "")
	}
	for _, p := range paths {
		v.Required("paths", p)
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	req := pathCheckRequest{ConnectID: 0, Perm: PathPermissionRead, Paths: paths}
	var out struct {
		Result []PathStatus `json:"result"`
	}
	if err := c.Post(ctx, "/v2/web/syncbackup/task/path/check", req, &out); err != nil {
		return nil, err
	}
	return out.Result, nil
}

// StoragePool is one storage pool available as a backup target, the shape
// of GET /v2/web/syncbackup/depend/storage/pool captured from UGOS Pro
// 1.17.0.0095.
type StoragePool struct {
	Label   string              `json:"label"`
	Name    string              `json:"name"`
	Volumes []StoragePoolVolume `json:"volumes"`
}

// StoragePoolVolume is one volume of a StoragePool.
type StoragePoolVolume struct {
	Device   string `json:"device"`
	Label    string `json:"label"`
	Name     string `json:"name"`
	PoolName string `json:"poolname"`
	Status   int    `json:"status"`
}

// StoragePools fetches the storage pools available as backup targets (GET
// /v2/web/syncbackup/depend/storage/pool).
func StoragePools(ctx context.Context, c *client.Client) ([]StoragePool, error) {
	var out struct {
		Result []StoragePool `json:"result"`
	}
	if err := c.Get(ctx, "/v2/web/syncbackup/depend/storage/pool", nil, &out); err != nil {
		return nil, err
	}
	return out.Result, nil
}

// LogSummary is the Transfer log's summary counters, the shape of GET
// /v1/web/sync/log/task/summary.
type LogSummary struct {
	TransferringCount int `json:"transferringCount"`
}

// TaskLogSummary fetches the Transfer log's summary counters (GET
// /v1/web/sync/log/task/summary).
func TaskLogSummary(ctx context.Context, c *client.Client) (*LogSummary, error) {
	var out LogSummary
	if err := c.Get(ctx, "/v1/web/sync/log/task/summary", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TaskLog is one task entry used by the log filters (GET
// /v1/web/sync/log/task/list): the label shown in the UI, the connection
// name, and the task id.
type TaskLog struct {
	Label string `json:"label"`
	Conn  string `json:"conn"`
	Value string `json:"value"`
}

// TaskLogPage is one page of GET /v1/web/sync/log/task/list.
type TaskLogPage struct {
	AllCount int       `json:"all_count"`
	Count    int       `json:"count"`
	List     []TaskLog `json:"list"`
}

// TaskLogs fetches the task entries used by the log filters (GET
// /v1/web/sync/log/task/list).
func TaskLogs(ctx context.Context, c *client.Client, opts ...PageOption) (*TaskLogPage, error) {
	var out TaskLogPage
	if err := c.Get(ctx, "/v1/web/sync/log/task/list", pageQuery(opts), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TransferLog is one entry of the Transfer log (GET
// /v1/web/sync/log/transfer/search). The shape is provisional: the log is
// empty on a NAS with no transfers.
type TransferLog struct {
	ID         int    `json:"id"`
	TaskID     int    `json:"task_id"`
	TaskName   string `json:"task_name"`
	FilePath   string `json:"file_path"`
	FileType   int    `json:"file_type"`
	EventType  int    `json:"event_type"`
	SyncClient int    `json:"sync_client"`
	Error      string `json:"error"`
	Level      int    `json:"level"`
	Time       int64  `json:"time"`
	Size       int64  `json:"size"`
	Status     int    `json:"status"`
}

// TransferLogPage is one page of GET /v1/web/sync/log/transfer/search.
type TransferLogPage struct {
	AllCount          int           `json:"all_count"`
	Count             int           `json:"count"`
	TransferringCount int           `json:"transferringCount"`
	List              []TransferLog `json:"list"`
}

// TransferLogs fetches a page of the Transfer log (GET
// /v1/web/sync/log/transfer/search).
func TransferLogs(ctx context.Context, c *client.Client, opts ...PageOption) (*TransferLogPage, error) {
	var out TransferLogPage
	if err := c.Get(ctx, "/v1/web/sync/log/transfer/search", pageQuery(opts), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// OperationLog is one entry of the Operation log (GET
// /v1/web/sync/log/operation/search). The shape is provisional: the log is
// empty on a NAS with no recorded operations.
type OperationLog struct {
	ID            int    `json:"id"`
	TaskID        int    `json:"task_id"`
	TaskName      string `json:"task_name"`
	EventMainType string `json:"event_main_type"`
	Level         int    `json:"level"`
	Operator      string `json:"operator"`
	FilePath      string `json:"file_path"`
	Error         string `json:"error"`
	Time          int64  `json:"time"`
}

// OperationLogPage is one page of GET
// /v1/web/sync/log/operation/search.
type OperationLogPage struct {
	AllCount int            `json:"all_count"`
	Count    int            `json:"count"`
	List     []OperationLog `json:"list"`
}

// OperationLogs fetches a page of the Operation log (GET
// /v1/web/sync/log/operation/search).
func OperationLogs(ctx context.Context, c *client.Client, opts ...PageOption) (*OperationLogPage, error) {
	var out OperationLogPage
	if err := c.Get(ctx, "/v1/web/sync/log/operation/search", pageQuery(opts), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeviceSN fetches the NAS serial number used by Syncthing (GET
// /v1/web/sync/syncthing/device/sn).
func DeviceSN(ctx context.Context, c *client.Client) (string, error) {
	var out struct {
		SN string `json:"sn"`
	}
	if err := c.Get(ctx, "/v1/web/sync/syncthing/device/sn", nil, &out); err != nil {
		return "", err
	}
	return out.SN, nil
}

// APIKey fetches the Syncthing API key (GET /v1/sync/syncthing/apiKey).
func APIKey(ctx context.Context, c *client.Client) (string, error) {
	var out struct {
		Result string `json:"result"`
	}
	if err := c.Get(ctx, "/v1/sync/syncthing/apiKey", nil, &out); err != nil {
		return "", err
	}
	return out.Result, nil
}

// RelayConfig is the Syncthing relay configuration, the shape of GET
// /v1/web/sync/syncthing/connection/config captured from UGOS Pro
// 1.17.0.0095.
type RelayConfig struct {
	Server string `json:"server"`
	Tips   string `json:"tips"`
}

// GetRelayConfig fetches the Syncthing relay configuration (GET
// /v1/web/sync/syncthing/connection/config).
func GetRelayConfig(ctx context.Context, c *client.Client) (*RelayConfig, error) {
	var out RelayConfig
	if err := c.Get(ctx, "/v1/web/sync/syncthing/connection/config", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
