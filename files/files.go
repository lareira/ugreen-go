// Package files is the resource package for the files domain of the UGOS
// Pro API: files and folders on a UGOS NAS — list, create, upload,
// download, move, copy, delete, and rename them. See doc.go for the
// domain overview and docs/api.md for the endpoint inventory.
package files

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// FileEntry is one file or folder, the shape of the filemgr endpoints
// captured from UGOS Pro 1.17.0.0095. FileType is 1 for folders and 0
// for files.
type FileEntry struct {
	Path            string `json:"path"`
	Name            string `json:"name"`
	Size            int64  `json:"size"`
	Ext             string `json:"ext"`
	FileType        int    `json:"file_type"`
	Mtime           int64  `json:"mtime"`
	Ctime           int64  `json:"ctime"`
	Atime           int64  `json:"atime"`
	Owner           string `json:"owner"`
	OwnerName       string `json:"owner_name"`
	UID             int    `json:"uid"`
	RecycleStatus   int    `json:"recycle_status"`
	PermissionMask  int    `json:"permission_mask"`
	IsQuickAccess   bool   `json:"is_quick_access"`
	Type            int    `json:"type"`
	Icon            string `json:"icon"`
	IntranetShareID int    `json:"intranet_share_id"`
	MountPointType  int    `json:"mount_point_type"`
	IsNetMountPoint bool   `json:"is_net_mount_point"`
	MountType       int    `json:"mount_type"`
	IsLivephoto     bool   `json:"is_livephoto"`
	AlisaName       string `json:"alisa_name"`
	NameSuffix      string `json:"name_suffix"`
	ID              int    `json:"id"`
	NavigationPath  string `json:"navigation_path"`
	ErrorState      int    `json:"error_state"`
	Cid             string `json:"cid"`
	NetDiskName     string `json:"net_disk_name"`
}

// UnmarshalJSON decodes a file entry, accepting the scalar variations the
// real NAS sends: icon as a string or a number, and the boolean flags as
// booleans or 0/1 numbers. UGOS Pro 1.17.0.0095 answers a captured listing
// with a numeric icon and a numeric is_net_mount_point, which used to fail
// the whole decode; a numeric icon is kept as its decimal text so Icon
// remains a string (issue #84).
func (e *FileEntry) UnmarshalJSON(data []byte) error {
	type entry FileEntry
	aux := struct {
		*entry
		Icon            json.RawMessage `json:"icon"`
		IsQuickAccess   json.RawMessage `json:"is_quick_access"`
		IsNetMountPoint json.RawMessage `json:"is_net_mount_point"`
		IsLivephoto     json.RawMessage `json:"is_livephoto"`
	}{entry: (*entry)(e)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	e.Icon = iconText(aux.Icon)
	e.IsQuickAccess = rawBool(aux.IsQuickAccess)
	e.IsNetMountPoint = rawBool(aux.IsNetMountPoint)
	e.IsLivephoto = rawBool(aux.IsLivephoto)
	return nil
}

// iconText normalizes an icon field that may be a JSON string, a number,
// or null. Absent and null become the empty string.
func iconText(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	if s[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err == nil {
			return text
		}
	}
	return s
}

// rawBool decodes a boolean that the NAS may send as 0/1. Absent and null
// become false.
func rawBool(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	switch s {
	case "true", "1", "1.0":
		return true
	case "", "null", "false", "0", "0.0":
		return false
	}
	var n float64
	if err := json.Unmarshal(raw, &n); err == nil {
		return n != 0
	}
	return false
}

// IsDir reports whether the entry is a folder (file_type 1).
func (e FileEntry) IsDir() bool { return e.FileType == 1 }

// listRequest is the body of POST /v2/filemgr/getDirFileListV2, as
// captured from the web UI.
type listRequest struct {
	Limit           int    `json:"limit"`
	Page            int    `json:"page"`
	IsShieldRecycle bool   `json:"is_shield_recycle"`
	DataType        int    `json:"data_type"`
	LeftNoPageShow  bool   `json:"left_no_page_show"`
	LeftCount       int    `json:"left_count"`
	SortType        int    `json:"sort_type"`
	Reverse         bool   `json:"reverse"`
	IntranetShareID int    `json:"intranet_share_id"`
	Permission      int    `json:"permission"`
	Path            string `json:"path"`
	Version         int    `json:"version"`
	Operate         int    `json:"operate"`
}

// List fetches the children of a directory (POST
// /v2/filemgr/getDirFileListV2). The request uses the captured defaults
// of the web UI (limit 2000, folders first, newest first); Path is
// required and must be a directory, e.g. "/volume1/ugtest16".
func List(ctx context.Context, c *client.Client, path string) ([]FileEntry, error) {
	var v validate.Validator
	v.Required("path", path)
	if err := v.Err(); err != nil {
		return nil, err
	}
	req := listRequest{
		Limit: 2000, Page: 1, IsShieldRecycle: false, DataType: 0,
		LeftNoPageShow: false, LeftCount: 5000, SortType: 2, Reverse: true,
		IntranetShareID: 0, Permission: 0, Path: path, Version: 1, Operate: 0,
	}
	var out struct {
		RightFiles struct {
			Status int         `json:"status"`
			Total  int         `json:"total"`
			Files  []FileEntry `json:"files"`
		} `json:"right_files"`
	}
	if err := c.Post(ctx, "/v2/filemgr/getDirFileListV2", req, &out); err != nil {
		return nil, err
	}
	return out.RightFiles.Files, nil
}

// createFolderRequest is the body of POST /v2/filemgr/createFolder, as
// captured from the web UI: the full path of the new folder and the
// no-recursive-creation flag (the parent must exist).
type createFolderRequest struct {
	Path                string `json:"path"`
	NoRecursiveCreation bool   `json:"no_recursive_creation"`
}

// CreateFolder creates a folder (POST /v2/filemgr/createFolder) and
// returns the created entry. Path is the full path of the new folder;
// the parent must exist (no_recursive_creation is true, as captured from
// the web UI).
func CreateFolder(ctx context.Context, c *client.Client, path string) (*FileEntry, error) {
	var v validate.Validator
	v.Required("path", path)
	if err := v.Err(); err != nil {
		return nil, err
	}
	req := createFolderRequest{Path: path, NoRecursiveCreation: true}
	var out FileEntry
	if err := c.Post(ctx, "/v2/filemgr/createFolder", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Move moves one or more paths into a destination directory (POST
// /v2/filemgr/cpOrMvPath, type: true). The operation is asynchronous: it
// returns a task handle polled via the desktop task list; callers block
// on completion with Wait. Moving a path onto itself fails with 1321
// (client.CodeSamePath).
func Move(ctx context.Context, c *client.Client, src []string, dst string) (*client.Task, error) {
	return moveCopy(ctx, c, src, dst, true)
}

// Copy copies one or more paths into a destination directory (POST
// /v2/filemgr/cpOrMvPath, type: false). The operation is asynchronous:
// it returns a task handle polled via the desktop task list; callers
// block on completion with Wait.
func Copy(ctx context.Context, c *client.Client, src []string, dst string) (*client.Task, error) {
	return moveCopy(ctx, c, src, dst, false)
}

// moveCopyRequest is the body of POST /v2/filemgr/cpOrMvPath, as
// captured from the web UI: the destination directory, the source paths,
// and the operation type (true = move, false = copy).
type moveCopyRequest struct {
	Dst             string   `json:"dst"`
	Src             []string `json:"src"`
	ActionType      int      `json:"action_type"`
	Type            bool     `json:"type"`
	IntranetShareID int      `json:"intranet_share_id"`
}

// moveCopy is the shared implementation of Move and Copy.
func moveCopy(ctx context.Context, c *client.Client, src []string, dst string, move bool) (*client.Task, error) {
	var v validate.Validator
	v.Required("dst", dst)
	v.When(len(src) == 0, func(v *validate.Validator) {
		v.Required("src", "")
	})
	if err := v.Err(); err != nil {
		return nil, err
	}
	req := moveCopyRequest{
		Dst: dst, Src: src, ActionType: 0, Type: move, IntranetShareID: 0,
	}
	var out struct {
		TaskID string `json:"task_id"`
	}
	if err := c.Post(ctx, "/v2/filemgr/cpOrMvPath", req, &out); err != nil {
		return nil, err
	}
	return client.NewTaskList(c, out.TaskID), nil
}

// deleteRequest is the body of POST /v2/filemgr/delPaths, as captured
// from the web UI: the paths to delete and whether to skip the recycle
// bin.
type deleteRequest struct {
	Paths   []string `json:"paths"`
	Forever bool     `json:"forever"`
}

// Delete deletes one or more paths (POST /v2/filemgr/delPaths). The
// operation is synchronous. When forever is false the paths go to the
// recycle bin, as captured from the web UI.
func Delete(ctx context.Context, c *client.Client, paths []string, forever bool) error {
	var v validate.Validator
	v.When(len(paths) == 0, func(v *validate.Validator) {
		v.Required("paths", "")
	})
	if err := v.Err(); err != nil {
		return err
	}
	req := deleteRequest{Paths: paths, Forever: forever}
	return c.Post(ctx, "/v2/filemgr/delPaths", req, nil)
}

// renameRequest is the body of POST /v2/filemgr/rename, as captured from
// the web UI: the path to rename and the new name (not a path).
type renameRequest struct {
	Path    string `json:"path"`
	NewName string `json:"new_name"`
}

// Rename renames a path (POST /v2/filemgr/rename) and returns the new
// entry. NewName is the new name, not a path.
func Rename(ctx context.Context, c *client.Client, path, newName string) (*FileEntry, error) {
	var v validate.Validator
	v.Required("path", path)
	v.Required("newName", newName)
	if err := v.Err(); err != nil {
		return nil, err
	}
	req := renameRequest{Path: path, NewName: newName}
	var out FileEntry
	if err := c.Post(ctx, "/v2/filemgr/rename", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UploadMode is the behavior when the target file already exists,
// captured from the web UI: skip, overwrite (cover), or keep (save). The
// values are the wire action_type codes (0, 1, 3) — 2 is not a valid
// mode.
type UploadMode int

const (
	// UploadSkip leaves an existing file untouched (action_type 0).
	UploadSkip UploadMode = 0
	// UploadOverwrite replaces an existing file (action_type 1).
	UploadOverwrite UploadMode = 1
	// UploadKeep saves the upload under a new name (action_type 3).
	UploadKeep UploadMode = 3
)

// ParseUploadMode maps a mode name to its UploadMode: "skip",
// "overwrite", or "keep". An empty name means overwrite (the default).
// It is the shared parser of the CLI's --mode flag and the MCP tool's
// mode argument.
func ParseUploadMode(s string) (UploadMode, error) {
	switch s {
	case "", "overwrite":
		return UploadOverwrite, nil
	case "skip":
		return UploadSkip, nil
	case "keep":
		return UploadKeep, nil
	default:
		return 0, fmt.Errorf("unknown upload mode %q (use overwrite, skip, or keep)", s)
	}
}

// Upload uploads a file (POST /v1/filemgr/fileUploadV2). The file bytes
// are sent raw with Content-Type application/octet-stream, the filename
// in Content-Disposition, and the upload parameters in the ug-param
// header, as captured from the web UI. Dir is the destination directory
// and name the file name. The upload uuid is derived from the name — any
// unique string works, verified against the real NAS.
func Upload(ctx context.Context, c *client.Client, dir, name string, data []byte, mode UploadMode) error {
	var v validate.Validator
	v.Required("dir", dir)
	v.Required("name", name)
	if err := v.Err(); err != nil {
		return err
	}
	uuid := fmt.Sprintf("ugreen-go-%d-%x", time.Now().UnixNano(), md5.Sum([]byte(name)))
	param, err := json.Marshal(map[string]any{
		"uuid": uuid, "file_name": name, "action_type": int(mode),
		"size": len(data), "current_size": len(data), "resume": true,
		"dir": dir, "change_time": 0, "is_live_photo": false,
		"first_request": true, "begin_size": 0,
	})
	if err != nil {
		return err
	}
	extra := http.Header{
		"Content-Type":        {"application/octet-stream"},
		"Content-Disposition": {fmt.Sprintf("attachment; filename=%q", encodeURIComponent(name))},
		"ug-param":            {string(param)},
	}
	return c.DoRaw(ctx, http.MethodPost, "/v1/filemgr/fileUploadV2", data, nil, extra, nil)
}

// encodeURIComponent percent-encodes a string like JavaScript's
// encodeURIComponent, which the web UI uses for the upload's
// Content-Disposition filename: everything except the unreserved
// characters A-Z a-z 0-9 - _ . ! ~ * ' ( ) is percent-encoded.
func encodeURIComponent(s string) string {
	const unreserved = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.!~*'()"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if strings.IndexByte(unreserved, c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// addPathsTaskRequest is the body of POST /v2/filemgr/addPathsTask, the
// first step of the download flow, as captured from the web UI: the
// paths to download with their intranet share id.
type addPathsTaskRequest struct {
	Paths []downloadPath `json:"paths"`
}

// downloadPath is one entry of addPathsTaskRequest.
type downloadPath struct {
	Path            string `json:"path"`
	IntranetShareID int    `json:"intranet_share_id"`
}

// Download downloads a file in three steps, as captured from the web UI:
// POST /v2/filemgr/addPathsTask registers the path and answers a task
// uuid; GET /v2/filemgr/getDownloadToken exchanges it for a download
// token; GET /v2/filemgr/downloadFile?token=... returns the file bytes.
// The last step carries no auth headers — the download is authenticated
// by the query token (verified against the real NAS, UGOS Pro
// 1.17.0.0095).
func Download(ctx context.Context, c *client.Client, path string) ([]byte, error) {
	var v validate.Validator
	v.Required("path", path)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var task struct {
		Result string `json:"result"`
	}
	req := addPathsTaskRequest{Paths: []downloadPath{{Path: path, IntranetShareID: 0}}}
	if err := c.Post(ctx, "/v2/filemgr/addPathsTask", req, &task); err != nil {
		return nil, err
	}
	var tok struct {
		DlToken string `json:"dl_token"`
		DlURL   string `json:"dl_url"`
	}
	query := url.Values{
		"task_uuid": {task.Result}, "intranet_share_id": {"0"},
		"coding": {"true"}, "is_livephoto": {"false"},
	}
	if err := c.Get(ctx, "/v2/filemgr/getDownloadToken", query, &tok); err != nil {
		return nil, err
	}
	return c.GetRaw(ctx, "/v2/filemgr/downloadFile", url.Values{"token": {tok.DlToken}}, nil)
}

// pathRequest is the body of the path validator endpoints (pathExist,
// getPathFreeSize), as captured from the web UI.
type pathRequest struct {
	Path string `json:"path"`
}

// PathExists reports whether a path exists (POST /v1/filemgr/pathExist).
func PathExists(ctx context.Context, c *client.Client, path string) (bool, error) {
	var v validate.Validator
	v.Required("path", path)
	if err := v.Err(); err != nil {
		return false, err
	}
	var out struct {
		Result bool `json:"result"`
	}
	if err := c.Post(ctx, "/v1/filemgr/pathExist", pathRequest{Path: path}, &out); err != nil {
		return false, err
	}
	return out.Result, nil
}

// Volume is a browsable volume of the file manager (GET
// /v1/filemgr/getVolumes), the shape captured from UGOS Pro 1.17.0.0095.
type Volume struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	FSType   string `json:"fs_type"`
	Free     int64  `json:"free"`
	Used     int64  `json:"used"`
	All      int64  `json:"all"`
	Describe string `json:"describe"`
}

// Volumes lists the volumes the file manager can browse (GET
// /v1/filemgr/getVolumes).
func Volumes(ctx context.Context, c *client.Client) ([]Volume, error) {
	var out struct {
		Result []Volume `json:"result"`
	}
	if err := c.Get(ctx, "/v1/filemgr/getVolumes", nil, &out); err != nil {
		return nil, err
	}
	return out.Result, nil
}

// PathFreeSize returns the free bytes of a path (POST
// /v1/filemgr/getPathFreeSize).
func PathFreeSize(ctx context.Context, c *client.Client, path string) (int64, error) {
	var v validate.Validator
	v.Required("path", path)
	if err := v.Err(); err != nil {
		return 0, err
	}
	var out struct {
		Result int64 `json:"result"`
	}
	if err := c.Post(ctx, "/v1/filemgr/getPathFreeSize", pathRequest{Path: path}, &out); err != nil {
		return 0, err
	}
	return out.Result, nil
}

// DeterminePath returns the canonical path of a path (GET
// /v1/filemgr/determinePath), which the web UI calls to resolve aliases.
func DeterminePath(ctx context.Context, c *client.Client, path string) (string, error) {
	var v validate.Validator
	v.Required("path", path)
	if err := v.Err(); err != nil {
		return "", err
	}
	var out struct {
		Result string `json:"result"`
	}
	query := url.Values{"path": {path}}
	if err := c.Get(ctx, "/v1/filemgr/determinePath", query, &out); err != nil {
		return "", err
	}
	return out.Result, nil
}
