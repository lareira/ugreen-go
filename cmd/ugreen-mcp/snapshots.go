package main

// Filesystem-snapshot MCP tools (issue #22): the snapshot app's folders,
// listing, create, edit, delete, and clone. The tools are named
// ugreen_snapshots_<action> and mirror the CLI. edit is read-modify-write,
// overlaying only the provided fields on the current snapshot.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/snapshots"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// addSnapshotTools registers the filesystem-snapshot tools on s.
func addSnapshotTools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_snapshots_folders",
		Description: "List the folders that can hold snapshots: home directories and shared folders, with their snapshot counts.",
	}, u.snapshotsFolders)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_snapshots_list",
		Description: "List one folder's snapshots by folder name: id, generated name, creation time, lock, accessibility, and description.",
	}, u.snapshotsList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_snapshots_create",
		Description: "Take a snapshot of a folder by folder name. UGOS names it itself; desc is stored as given and is_locked sets the lock flag (a hint the web UI honours, not protection the API enforces).",
	}, u.snapshotsCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_snapshots_edit",
		Description: "Change a snapshot's description or lock by folder name and id. Only the provided fields change (read-modify-write).",
	}, u.snapshotsEdit)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_snapshots_delete",
		Description: "Delete one or more snapshots by folder name and ids. A locked snapshot is deleted just the same.",
	}, u.snapshotsDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_snapshots_clone",
		Description: "Copy a snapshot into a new shared folder beside the original by folder name, snapshot id, and new folder name. The original is left untouched.",
	}, u.snapshotsClone)
}

// snapshotsFolders lists every folder that can hold snapshots.
func (u *ugreenServer) snapshotsFolders(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	list, err := snapshots.AllFolders(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"folders": list}), nil, nil
}

// snapshotFolderArgs identify a folder by the name "snapshots_folders"
// reports.
type snapshotFolderArgs struct {
	Folder string `json:"folder" jsonschema:"Folder name, as shown by ugreen_snapshots_folders"`
}

// snapshotsList reports one folder's snapshots.
func (u *ugreenServer) snapshotsList(ctx context.Context, _ *mcp.CallToolRequest, args snapshotFolderArgs) (*mcp.CallToolResult, any, error) {
	folder, err := snapshots.FindFolder(ctx, u.c, args.Folder)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	list, err := snapshots.List(ctx, u.c, folder.ID, folder.Type)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"folder": folder.FolderName, "folder_id": folder.ID, "snapshots": list.List,
	}), nil, nil
}

// snapshotsCreateArgs are the arguments of ugreen_snapshots_create.
type snapshotsCreateArgs struct {
	snapshotFolderArgs
	Desc     string `json:"desc,omitempty" jsonschema:"Description stored with the snapshot"`
	IsLocked bool   `json:"is_locked,omitempty" jsonschema:"Mark the snapshot locked (the web UI then refuses to delete it)"`
}

// snapshotsCreate takes a snapshot.
func (u *ugreenServer) snapshotsCreate(ctx context.Context, _ *mcp.CallToolRequest, args snapshotsCreateArgs) (*mcp.CallToolResult, any, error) {
	folder, err := snapshots.FindFolder(ctx, u.c, args.Folder)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	if err := snapshots.Create(ctx, u.c, folder.ID, folder.Type, args.Desc, args.IsLocked); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"created": true, "folder": folder.FolderName, "folder_id": folder.ID,
	}), nil, nil
}

// snapshotsEditArgs are the arguments of ugreen_snapshots_edit. Pointer
// fields distinguish "absent" from an explicit value.
type snapshotsEditArgs struct {
	snapshotFolderArgs
	ID       int     `json:"id" jsonschema:"Snapshot id"`
	Desc     *string `json:"desc,omitempty" jsonschema:"New description"`
	IsLocked *bool   `json:"is_locked,omitempty" jsonschema:"New lock state"`
}

// requireSnapshotID validates a snapshot id before any request is sent.
func requireSnapshotID(id int) error {
	if id <= 0 {
		return fmt.Errorf("snapshot id must be a positive integer")
	}
	return nil
}

// snapshotsEdit changes a snapshot read-modify-write.
func (u *ugreenServer) snapshotsEdit(ctx context.Context, _ *mcp.CallToolRequest, args snapshotsEditArgs) (*mcp.CallToolResult, any, error) {
	if err := requireSnapshotID(args.ID); err != nil {
		return nil, nil, err
	}
	folder, err := snapshots.FindFolder(ctx, u.c, args.Folder)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	current, err := snapshots.List(ctx, u.c, folder.ID, folder.Type)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	snapshot := findByID(current.List, args.ID, func(s snapshots.Snapshot) int { return s.ID })
	if snapshot == nil {
		return nil, nil, fmt.Errorf("snapshot %d not found in the folder", args.ID)
	}
	desc := snapshot.Desc
	if args.Desc != nil {
		desc = *args.Desc
	}
	locked := snapshot.IsLocked
	if args.IsLocked != nil {
		locked = *args.IsLocked
	}
	if err := snapshots.Edit(ctx, u.c, folder.ID, folder.Type, args.ID, desc, locked); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"updated": true, "folder": folder.FolderName, "id": args.ID,
	}), nil, nil
}

// snapshotsDeleteArgs are the arguments of ugreen_snapshots_delete.
type snapshotsDeleteArgs struct {
	snapshotFolderArgs
	IDs []int `json:"ids" jsonschema:"Snapshot ids to delete"`
}

// snapshotsDelete removes one or more snapshots.
func (u *ugreenServer) snapshotsDelete(ctx context.Context, _ *mcp.CallToolRequest, args snapshotsDeleteArgs) (*mcp.CallToolResult, any, error) {
	if len(args.IDs) == 0 {
		return nil, nil, errors.New("give at least one snapshot id")
	}
	for _, id := range args.IDs {
		if err := requireSnapshotID(id); err != nil {
			return nil, nil, err
		}
	}
	folder, err := snapshots.FindFolder(ctx, u.c, args.Folder)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	if err := snapshots.Delete(ctx, u.c, folder.ID, folder.Type, args.IDs); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"deleted": true, "folder": folder.FolderName, "ids": args.IDs,
	}), nil, nil
}

// snapshotsCloneArgs are the arguments of ugreen_snapshots_clone.
type snapshotsCloneArgs struct {
	snapshotFolderArgs
	ID      int    `json:"id" jsonschema:"Snapshot id to clone"`
	NewName string `json:"new_name" jsonschema:"Name for the new shared folder"`
}

// snapshotsClone copies a snapshot into a new folder.
func (u *ugreenServer) snapshotsClone(ctx context.Context, _ *mcp.CallToolRequest, args snapshotsCloneArgs) (*mcp.CallToolResult, any, error) {
	if err := requireSnapshotID(args.ID); err != nil {
		return nil, nil, err
	}
	newName := strings.TrimSpace(args.NewName)
	if newName == "" {
		return nil, nil, errors.New("new_name must not be empty")
	}
	folder, err := snapshots.FindFolder(ctx, u.c, args.Folder)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	if err := snapshots.Clone(ctx, u.c, folder.ID, folder.Type, args.ID, newName); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"cloned": true, "folder": folder.FolderName, "id": args.ID, "new_name": newName,
	}), nil, nil
}
