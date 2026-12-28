package snapshots

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// notFoundHint adds the snapshot prerequisite to a 404. The snapshot
// folder and listing endpoints answer a bare 404 when the NAS has no
// snapshot-capable volume (UGOS snapshots require btrfs; an ext4-only NAS
// answers 404 for every snapshot route), which is otherwise
// indistinguishable from a wrong route (issue #86). The wrapped error
// keeps *client.NotFoundError reachable through errors.As.
func notFoundHint(err error) error {
	var nf *client.NotFoundError
	if errors.As(err, &nf) {
		return fmt.Errorf("snapshots: this NAS has no snapshot-capable volume (snapshots require btrfs) or the snapshot feature is unavailable: %w", err)
	}
	return err
}

// FolderType names the class of folder a snapshot belongs to: a user's
// home directory ("home") or a shared folder ("share").
type FolderType string

const (
	FolderHome  FolderType = "home"
	FolderShare FolderType = "share"
)

// String returns the wire value of the folder type.
func (t FolderType) String() string { return string(t) }

// Folder is one folder that can hold snapshots, as GET
// /v1/snapshot/folder/{home|share} lists it. Type is the class the folder
// was listed under; it is not a wire field.
type Folder struct {
	ID                      int        `json:"id"`
	FolderName              string     `json:"folder_name"`
	SnapshotNumber          int        `json:"snapshot_number"`
	SnapshotScheduleStatus  int        `json:"snapshot_schedule_status"`
	LatestSnapshotTimestamp int64      `json:"latest_snapshot_timestamp"`
	AllowOperations         bool       `json:"allow_operations"`
	Type                    FolderType `json:"type"`
}

// Snapshot is one filesystem snapshot. UGOS names it itself (after the
// creation time), so Name is generated and Desc is the free-text
// description given at creation.
type Snapshot struct {
	ID                 int        `json:"id"`
	Name               string     `json:"name"`
	CreateTimestamp    int64      `json:"create_timestamp"`
	Desc               string     `json:"desc"`
	IsLocked           bool       `json:"is_locked"`
	AbsPath            string     `json:"abs_path"`
	Accessible         bool       `json:"accessible"`
	InaccessibleReason string     `json:"inaccessible_reason"`
	FolderID           int        `json:"folder_id"`
	FolderType         FolderType `json:"folder_type"`
	FolderName         string     `json:"folder_name"`
}

// SnapshotList is the data of GET /v1/snapshot/snapshot: the snapshots of
// one folder, the folder's identity, and its schedule state. List holds
// every snapshot across the pages List fetched.
type SnapshotList struct {
	List                   []Snapshot `json:"list"`
	Total                  int        `json:"total"`
	FolderID               int        `json:"folder_id"`
	FolderName             string     `json:"folder_name"`
	SnapshotScheduleStatus int        `json:"snapshot_schedule_status"`
}

// pageSize is the page size the SDK requests. UGOS requires both paging
// parameters on every listing and rejects the call outright when either is
// zero; the SDK fetches every page, so the size only bounds each request.
const pageSize = 500

// folderPage is the data of one folder-list page.
type folderPage struct {
	Folders     []Folder `json:"folders"`
	TotalNumber int      `json:"total_number"`
}

// folderTypeError returns the typed validation error for an unknown folder
// type, or nil.
func folderTypeError(kind FolderType) error {
	if kind == FolderHome || kind == FolderShare {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: "folder_type", Msg: "must be home or share"},
	}}
}

// idError returns the typed validation error for a non-positive id, or nil.
func idError(field string, id int) error {
	if id > 0 {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: field, Msg: "must be a positive integer"},
	}}
}

// folderRefError checks the folder id and type together.
func folderRefError(folderID int, kind FolderType) error {
	if err := idError("folder_id", folderID); err != nil {
		return err
	}
	return folderTypeError(kind)
}

// Folders fetches every folder of one class (GET
// /v1/snapshot/folder/{home|share}), following the pages until the
// reported total is reached. Each returned folder carries its Type.
func Folders(ctx context.Context, c *client.Client, kind FolderType) ([]Folder, error) {
	if err := folderTypeError(kind); err != nil {
		return nil, err
	}
	var all []Folder
	for page := 1; ; page++ {
		var out folderPage
		query := url.Values{
			"page_number": {strconv.Itoa(page)},
			"page_size":   {strconv.Itoa(pageSize)},
		}
		if err := c.Get(ctx, "/v1/snapshot/folder/"+kind.String(), query, &out); err != nil {
			return nil, notFoundHint(err)
		}
		for i := range out.Folders {
			out.Folders[i].Type = kind
		}
		all = append(all, out.Folders...)
		if len(out.Folders) == 0 || len(all) >= out.TotalNumber {
			break
		}
	}
	return all, nil
}

// AllFolders fetches every folder that can hold snapshots: the home
// directories first, then the shared folders.
func AllFolders(ctx context.Context, c *client.Client) ([]Folder, error) {
	var all []Folder
	for _, kind := range []FolderType{FolderHome, FolderShare} {
		folders, err := Folders(ctx, c, kind)
		if err != nil {
			return nil, err
		}
		all = append(all, folders...)
	}
	return all, nil
}

// FindFolder resolves a folder name to its id and class, searching the
// shared folders first and the home directories second. A name a share and
// a home directory both use resolves to the share. An empty name fails with
// a *validate.Error before any request is sent; an unknown name answers an
// error naming the folder.
func FindFolder(ctx context.Context, c *client.Client, name string) (*Folder, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, &validate.Error{Fields: []validate.FieldError{
			{Field: "folder", Msg: "is required"},
		}}
	}
	for _, kind := range []FolderType{FolderShare, FolderHome} {
		folders, err := Folders(ctx, c, kind)
		if err != nil {
			return nil, err
		}
		for i := range folders {
			if folders[i].FolderName == name {
				found := folders[i]
				return &found, nil
			}
		}
	}
	return nil, fmt.Errorf("snapshot folder %q not found (list them with the folders action)", name)
}

// List fetches every snapshot of one folder (GET /v1/snapshot/snapshot),
// following the pages until the reported total is reached. The folder id
// and type are required; a missing or unknown value fails with a
// *validate.Error before any request is sent.
func List(ctx context.Context, c *client.Client, folderID int, kind FolderType) (*SnapshotList, error) {
	if err := folderRefError(folderID, kind); err != nil {
		return nil, err
	}
	out := SnapshotList{FolderID: folderID}
	for page := 1; ; page++ {
		var pageData SnapshotList
		query := url.Values{
			"folder_id":   {strconv.Itoa(folderID)},
			"folder_type": {kind.String()},
			"page_number": {strconv.Itoa(page)},
			"page_size":   {strconv.Itoa(pageSize)},
		}
		if err := c.Get(ctx, "/v1/snapshot/snapshot", query, &pageData); err != nil {
			return nil, notFoundHint(err)
		}
		out.List = append(out.List, pageData.List...)
		out.Total = pageData.Total
		if pageData.FolderID != 0 {
			out.FolderID = pageData.FolderID
		}
		if pageData.FolderName != "" {
			out.FolderName = pageData.FolderName
		}
		out.SnapshotScheduleStatus = pageData.SnapshotScheduleStatus
		if len(pageData.List) == 0 || len(out.List) >= pageData.Total {
			break
		}
	}
	return &out, nil
}

// snapshotBody is the create and edit wire body. Edit adds SnapshotID.
type snapshotBody struct {
	FolderID   int        `json:"folder_id"`
	FolderType FolderType `json:"folder_type"`
	SnapshotID int        `json:"snapshot_id,omitempty"`
	Desc       string     `json:"desc"`
	IsLocked   bool       `json:"is_locked"`
}

// Create takes a snapshot of one folder (POST /v1/snapshot/snapshot).
// UGOS names the snapshot itself, after the creation time; desc is stored
// as given and locked sets the lock flag. The lock is a hint the web UI
// honours, not protection the API enforces: a locked snapshot can still be
// deleted. The folder id and type are required.
func Create(ctx context.Context, c *client.Client, folderID int, kind FolderType, desc string, locked bool) error {
	if err := folderRefError(folderID, kind); err != nil {
		return err
	}
	return notFoundHint(c.Post(ctx, "/v1/snapshot/snapshot", snapshotBody{
		FolderID: folderID, FolderType: kind, Desc: desc, IsLocked: locked,
	}, nil))
}

// Edit changes a snapshot's description and lock state (PUT
// /v1/snapshot/snapshot). The body carries both values, so read the
// current snapshot first and overlay only what you mean to change. The
// folder id and type and the snapshot id are required.
func Edit(ctx context.Context, c *client.Client, folderID int, kind FolderType, snapshotID int, desc string, locked bool) error {
	if err := folderRefError(folderID, kind); err != nil {
		return err
	}
	if err := idError("snapshot_id", snapshotID); err != nil {
		return err
	}
	return notFoundHint(c.Put(ctx, "/v1/snapshot/snapshot", snapshotBody{
		FolderID: folderID, FolderType: kind, SnapshotID: snapshotID,
		Desc: desc, IsLocked: locked,
	}, nil))
}

// deleteBody is the DELETE wire body: the ids to remove travel in the body,
// which is unusual enough that the client needed DeleteWithBody.
type deleteBody struct {
	FolderID    int        `json:"folder_id"`
	FolderType  FolderType `json:"folder_type"`
	SnapshotIDs []int      `json:"snapshot_ids"`
}

// Delete removes one or more snapshots (DELETE /v1/snapshot/snapshot, with
// the ids in the body). UGOS deletes in bulk. A locked snapshot is deleted
// just the same: is_locked is a hint the web UI honours, not a rule the
// API enforces. The folder id and type are required, and ids may not be
// empty.
func Delete(ctx context.Context, c *client.Client, folderID int, kind FolderType, ids []int) error {
	if err := folderRefError(folderID, kind); err != nil {
		return err
	}
	if len(ids) == 0 {
		return &validate.Error{Fields: []validate.FieldError{
			{Field: "snapshot_ids", Msg: "must not be empty"},
		}}
	}
	fields := make([]validate.FieldError, 0)
	for i, id := range ids {
		if id <= 0 {
			fields = append(fields, validate.FieldError{
				Field: fmt.Sprintf("snapshot_ids[%d]", i), Msg: "must be a positive integer",
			})
		}
	}
	if len(fields) > 0 {
		return &validate.Error{Fields: fields}
	}
	return notFoundHint(c.DeleteWithBody(ctx, "/v1/snapshot/snapshot", deleteBody{
		FolderID: folderID, FolderType: kind, SnapshotIDs: ids,
	}, nil))
}

// cloneBody is the clone wire body.
type cloneBody struct {
	FolderID   int        `json:"folder_id"`
	FolderType FolderType `json:"folder_type"`
	SnapshotID int        `json:"snapshot_id"`
	NewName    string     `json:"new_name"`
}

// Clone copies a snapshot's contents into a new folder beside the original
// (POST /v1/snapshot/snapshot/clone), leaving the original untouched. It
// is the non-destructive way to reach a snapshot's files. The folder id
// and type, the snapshot id, and the new folder name are required; the
// name is trimmed of surrounding whitespace before it is sent, since a
// folder name may not begin or end with a space. The new folder is an
// ordinary shared folder; remove it through the shares domain.
func Clone(ctx context.Context, c *client.Client, folderID int, kind FolderType, snapshotID int, newName string) error {
	if err := folderRefError(folderID, kind); err != nil {
		return err
	}
	if err := idError("snapshot_id", snapshotID); err != nil {
		return err
	}
	newName = strings.TrimSpace(newName)
	var v validate.Validator
	v.Required("new_name", newName)
	if err := v.Err(); err != nil {
		return err
	}
	return notFoundHint(c.Post(ctx, "/v1/snapshot/snapshot/clone", cloneBody{
		FolderID: folderID, FolderType: kind, SnapshotID: snapshotID,
		NewName: newName,
	}, nil))
}
