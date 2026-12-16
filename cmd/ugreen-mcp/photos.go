package main

// Photos MCP tools (issue #24): the library timeline, albums and their CRUD,
// the folder range, the general settings, and the thumbnail-regeneration
// RPC. The tools are named ugreen_photos_<action> and mirror the CLI. reindex
// is asynchronous: the tool blocks on the task handle via Wait.

import (
	"context"
	"errors"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/photos"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// addPhotosTools registers the Photos tools on s.
func addPhotosTools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_timeline",
		Description: "List a page of the photo library's timeline: picture id, file name, path, size, dimensions, and timestamps. storage selects personal (default), shared, or all.",
	}, u.photosTimeline)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_timeline_nodes",
		Description: "List the photo timeline's day markers: year, month, day, and photo count.",
	}, u.photosTimelineNodes)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_browse",
		Description: "List one photo folder's subfolders and pictures. Without a path it lists the storage type's roots.",
	}, u.photosBrowse)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_tree",
		Description: "List the photo folder tree under one storage type.",
	}, u.photosTree)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_picture",
		Description: "Show one picture by id: name, path, size, dimensions, and timestamps.",
	}, u.photosPicture)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_albums",
		Description: "List photo albums: uuid, name, type, permission, cover, and picture count.",
	}, u.photosAlbums)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_album_get",
		Description: "Show one album by uuid: name, type, permission, cover, and timestamps.",
	}, u.photosAlbumGet)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_album_create",
		Description: "Create a normal album and return its uuid.",
	}, u.photosAlbumCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_album_rename",
		Description: "Rename an album.",
	}, u.photosAlbumRename)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_album_delete",
		Description: "Delete one or more albums by uuid. Their pictures stay in the library.",
	}, u.photosAlbumDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_album_pictures",
		Description: "List a page of one album's pictures.",
	}, u.photosAlbumPictures)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_album_add",
		Description: "Add one or more pictures to an album.",
	}, u.photosAlbumAdd)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_folders",
		Description: "List the Photos app's indexed folder range, with each folder's scan state, the default folder, and the library reindex state.",
	}, u.photosFolders)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_folder_add",
		Description: "Add paths to the photo folder range. Paths already covered by a parent folder are reported in merged_list.",
	}, u.photosFolderAdd)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_folder_remove",
		Description: "Remove paths from the photo folder range.",
	}, u.photosFolderRemove)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_folder_default",
		Description: "Make one photo folder the default destination.",
	}, u.photosFolderDefault)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_settings",
		Description: "Report the Photos app's service state and general settings.",
	}, u.photosSettings)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_status",
		Description: "Report the folder-range readiness of the personal and shared photo libraries.",
	}, u.photosStatus)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_reindex",
		Description: "Regenerate thumbnails by rescanning the photo folders. The operation is asynchronous; the tool waits for the scan to complete by polling the folder settings' reindex status and progress.",
	}, u.photosReindex)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_photos_reindex_cancel",
		Description: "Cancel an in-flight thumbnail-regeneration scan.",
	}, u.photosReindexCancel)
}

// photosTimelineArgs are the arguments of ugreen_photos_timeline.
type photosTimelineArgs struct {
	Storage string `json:"storage,omitempty" jsonschema:"Library: personal (default), shared, or all"`
	Offset  int    `json:"offset,omitempty" jsonschema:"Page offset"`
	Limit   int    `json:"limit,omitempty" jsonschema:"Page size (default 1000)"`
}

func (u *ugreenServer) photosTimeline(ctx context.Context, _ *mcp.CallToolRequest, args photosTimelineArgs) (*mcp.CallToolResult, any, error) {
	st, err := photos.ParseStorageType(args.Storage)
	if err != nil {
		return nil, nil, err
	}
	list, err := photos.Timeline(ctx, u.c, photos.TimelineOptions{
		Offset: args.Offset, Limit: args.Limit, Storage: st,
	})
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"pictures": list.Pictures, "total": list.Total}), nil, nil
}

// photosStorageArgs are the arguments of the storage-only read tools.
type photosStorageArgs struct {
	Storage string `json:"storage,omitempty" jsonschema:"Library: personal (default), shared, or all"`
}

func (u *ugreenServer) photosTimelineNodes(ctx context.Context, _ *mcp.CallToolRequest, args photosStorageArgs) (*mcp.CallToolResult, any, error) {
	st, err := photos.ParseStorageType(args.Storage)
	if err != nil {
		return nil, nil, err
	}
	nodes, err := photos.TimelineNodes(ctx, u.c, st)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"nodes": nodes}), nil, nil
}

// photosBrowseArgs are the arguments of ugreen_photos_browse.
type photosBrowseArgs struct {
	Storage string `json:"storage,omitempty" jsonschema:"Library: personal (default), shared, or all"`
	Path    string `json:"path,omitempty" jsonschema:"Folder path; empty lists the roots"`
	Offset  int    `json:"offset,omitempty" jsonschema:"Page offset"`
	Limit   int    `json:"limit,omitempty" jsonschema:"Page size (default 500)"`
}

func (u *ugreenServer) photosBrowse(ctx context.Context, _ *mcp.CallToolRequest, args photosBrowseArgs) (*mcp.CallToolResult, any, error) {
	st, err := photos.ParseStorageType(args.Storage)
	if err != nil {
		return nil, nil, err
	}
	result, err := photos.Browse(ctx, u.c, st, args.Path, args.Offset, args.Limit)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"path": strings.TrimSpace(args.Path), "folders": result.Folders, "files": result.Files,
	}), nil, nil
}

// photosTreeArgs are the arguments of ugreen_photos_tree.
type photosTreeArgs struct {
	Storage string `json:"storage,omitempty" jsonschema:"Library: personal (default), shared, or all"`
	Path    string `json:"path,omitempty" jsonschema:"Folder path; empty lists the roots"`
}

func (u *ugreenServer) photosTree(ctx context.Context, _ *mcp.CallToolRequest, args photosTreeArgs) (*mcp.CallToolResult, any, error) {
	st, err := photos.ParseStorageType(args.Storage)
	if err != nil {
		return nil, nil, err
	}
	nodes, err := photos.FolderTree(ctx, u.c, st, args.Path)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"storage": st.String(), "folders": nodes}), nil, nil
}

// photosPictureArgs are the arguments of ugreen_photos_picture.
type photosPictureArgs struct {
	ID int `json:"id" jsonschema:"Picture id"`
}

func (u *ugreenServer) photosPicture(ctx context.Context, _ *mcp.CallToolRequest, args photosPictureArgs) (*mcp.CallToolResult, any, error) {
	picture, err := photos.PictureInfo(ctx, u.c, args.ID)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"picture": picture}), nil, nil
}

// photosAlbumAddArgs are the arguments of ugreen_photos_album_add.
type photosAlbumAddArgs struct {
	UUID       string `json:"uuid" jsonschema:"Album uuid"`
	PictureIDs []int  `json:"picture_ids" jsonschema:"Picture ids to add"`
}

func (u *ugreenServer) photosAlbumAdd(ctx context.Context, _ *mcp.CallToolRequest, args photosAlbumAddArgs) (*mcp.CallToolResult, any, error) {
	if err := photos.AddToAlbums(ctx, u.c, args.PictureIDs, []string{args.UUID}); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"added": true, "uuid": args.UUID, "picture_ids": args.PictureIDs}), nil, nil
}

// photosAlbumsArgs are the arguments of ugreen_photos_albums.
type photosAlbumsArgs struct {
	Storage string `json:"storage,omitempty" jsonschema:"Library: personal (default), shared, or all"`
	Offset  int    `json:"offset,omitempty" jsonschema:"Page offset"`
	Limit   int    `json:"limit,omitempty" jsonschema:"Page size (default 100)"`
}

func (u *ugreenServer) photosAlbums(ctx context.Context, _ *mcp.CallToolRequest, args photosAlbumsArgs) (*mcp.CallToolResult, any, error) {
	st, err := photos.ParseStorageType(args.Storage)
	if err != nil {
		return nil, nil, err
	}
	list, err := photos.Albums(ctx, u.c, photos.AlbumOptions{
		Offset: args.Offset, Limit: args.Limit, Storage: st,
	})
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"albums": list.Albums, "total": list.Total, "exist_album_types": list.ExistAlbumTypes}), nil, nil
}

// photosAlbumArgs are the arguments of ugreen_photos_album_get.
type photosAlbumArgs struct {
	UUID string `json:"uuid" jsonschema:"Album uuid"`
}

func (u *ugreenServer) photosAlbumGet(ctx context.Context, _ *mcp.CallToolRequest, args photosAlbumArgs) (*mcp.CallToolResult, any, error) {
	album, err := photos.Album(ctx, u.c, args.UUID)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"album": album}), nil, nil
}

// photosAlbumCreateArgs are the arguments of ugreen_photos_album_create.
type photosAlbumCreateArgs struct {
	Name string `json:"name" jsonschema:"Album name"`
}

func (u *ugreenServer) photosAlbumCreate(ctx context.Context, _ *mcp.CallToolRequest, args photosAlbumCreateArgs) (*mcp.CallToolResult, any, error) {
	name := strings.TrimSpace(args.Name)
	if name == "" {
		return nil, nil, errors.New("album name must not be empty")
	}
	created, err := photos.CreateAlbum(ctx, u.c, name)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"created": true, "uuid": created.AlbumUUID, "name": name}), nil, nil
}

// photosAlbumRenameArgs are the arguments of ugreen_photos_album_rename.
type photosAlbumRenameArgs struct {
	UUID string `json:"uuid" jsonschema:"Album uuid"`
	Name string `json:"name" jsonschema:"New album name"`
}

func (u *ugreenServer) photosAlbumRename(ctx context.Context, _ *mcp.CallToolRequest, args photosAlbumRenameArgs) (*mcp.CallToolResult, any, error) {
	if err := photos.RenameAlbum(ctx, u.c, args.UUID, args.Name); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"renamed": true, "uuid": args.UUID, "name": strings.TrimSpace(args.Name)}), nil, nil
}

// photosAlbumDeleteArgs are the arguments of ugreen_photos_album_delete.
type photosAlbumDeleteArgs struct {
	UUIDs []string `json:"uuids" jsonschema:"Album uuids to delete"`
}

func (u *ugreenServer) photosAlbumDelete(ctx context.Context, _ *mcp.CallToolRequest, args photosAlbumDeleteArgs) (*mcp.CallToolResult, any, error) {
	if err := photos.DeleteAlbums(ctx, u.c, args.UUIDs); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"deleted": true, "uuids": args.UUIDs}), nil, nil
}

// photosAlbumPicturesArgs are the arguments of ugreen_photos_album_pictures.
type photosAlbumPicturesArgs struct {
	UUID   string `json:"uuid" jsonschema:"Album uuid"`
	Offset int    `json:"offset,omitempty" jsonschema:"Page offset"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Page size (default 100)"`
}

func (u *ugreenServer) photosAlbumPictures(ctx context.Context, _ *mcp.CallToolRequest, args photosAlbumPicturesArgs) (*mcp.CallToolResult, any, error) {
	list, err := photos.AlbumPictures(ctx, u.c, args.UUID, args.Offset, args.Limit)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"uuid": args.UUID, "pictures": list.Pictures, "total": list.Total}), nil, nil
}

func (u *ugreenServer) photosFolders(ctx context.Context, _ *mcp.CallToolRequest, args photosStorageArgs) (*mcp.CallToolResult, any, error) {
	st, err := photos.ParseStorageType(args.Storage)
	if err != nil {
		return nil, nil, err
	}
	settings, err := photos.Folders(ctx, u.c, st)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"storage": st.String(), "default_folder_id": settings.DefaultFolderID,
		"default_folder_path": settings.DefaultFolderPath, "folders": settings.Folders,
		"reindex_status": settings.ReindexStatus, "reindex_progress": settings.ReindexProgress,
	}), nil, nil
}

// photosFolderPathsArgs are the arguments of the folder add/remove tools.
type photosFolderPathsArgs struct {
	Storage string   `json:"storage,omitempty" jsonschema:"Library: personal (default) or shared"`
	Paths   []string `json:"paths" jsonschema:"Folder paths"`
}

func (u *ugreenServer) photosFolderAdd(ctx context.Context, _ *mcp.CallToolRequest, args photosFolderPathsArgs) (*mcp.CallToolResult, any, error) {
	st, err := photos.ParseStorageType(args.Storage)
	if err != nil {
		return nil, nil, err
	}
	result, err := photos.AddFolders(ctx, u.c, st, args.Paths)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"storage": st.String(), "added": args.Paths, "merged_list": result.MergedList,
	}), nil, nil
}

func (u *ugreenServer) photosFolderRemove(ctx context.Context, _ *mcp.CallToolRequest, args photosFolderPathsArgs) (*mcp.CallToolResult, any, error) {
	st, err := photos.ParseStorageType(args.Storage)
	if err != nil {
		return nil, nil, err
	}
	if err := photos.RemoveFolders(ctx, u.c, st, args.Paths); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"storage": st.String(), "removed": args.Paths}), nil, nil
}

// photosFolderDefaultArgs are the arguments of ugreen_photos_folder_default.
type photosFolderDefaultArgs struct {
	Path string `json:"path" jsonschema:"Folder path to make the default destination"`
}

func (u *ugreenServer) photosFolderDefault(ctx context.Context, _ *mcp.CallToolRequest, args photosFolderDefaultArgs) (*mcp.CallToolResult, any, error) {
	if err := photos.SetDefaultFolder(ctx, u.c, args.Path); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"default": true, "path": strings.TrimSpace(args.Path)}), nil, nil
}

func (u *ugreenServer) photosSettings(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	general, err := photos.General(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	app, err := photos.AppStatus(ctx, u.c, photos.AppID)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"general": general, "app": app}), nil, nil
}

func (u *ugreenServer) photosStatus(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	status, err := photos.FolderStatus(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"personal_folder_status": status.PersonalFolderStatus,
		"shared_folder_status":   status.SharedFolderStatus,
	}), nil, nil
}

func (u *ugreenServer) photosReindex(ctx context.Context, _ *mcp.CallToolRequest, args photosStorageArgs) (*mcp.CallToolResult, any, error) {
	st, err := photos.ParseStorageType(args.Storage)
	if err != nil {
		return nil, nil, err
	}
	task, err := photos.Reindex(ctx, u.c, st)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	if _, err := task.Wait(ctx); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"finished": true, "storage": st.String(), "task_id": task.ID(), "progress": 100,
	}), nil, nil
}

func (u *ugreenServer) photosReindexCancel(ctx context.Context, _ *mcp.CallToolRequest, args photosStorageArgs) (*mcp.CallToolResult, any, error) {
	st, err := photos.ParseStorageType(args.Storage)
	if err != nil {
		return nil, nil, err
	}
	if err := photos.CancelReindex(ctx, u.c, st); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"canceled": true, "storage": st.String()}), nil, nil
}
