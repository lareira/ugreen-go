package main

// Theater MCP tools (issue #25): media libraries and their scan, users,
// videos, collections, recently played/updated lists, and the app's
// preferences and data sources. The tools are named ugreen_theater_<action>
// and mirror the CLI. scan is asynchronous: the tool blocks on the task
// handle via Wait.

import (
	"context"
	"errors"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/theater"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func addTheaterTools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_libraries",
		Description: "List the Theater media libraries the signed-in user can see: id, name, folders, scan state, and video count.",
	}, u.theaterLibraries)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_library",
		Description: "Show one media library and its per-user permissions.",
	}, u.theaterLibrary)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_library_create",
		Description: "Create a media library pointing at one or more folders.",
	}, u.theaterLibraryCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_library_rename",
		Description: "Rename a media library.",
	}, u.theaterLibraryRename)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_library_delete",
		Description: "Delete a media library. The media files stay on disk.",
	}, u.theaterLibraryDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_scan",
		Description: "Start a media-library scan and wait for it to finish. library_id 0 scans every library; type is add, additional, or override.",
	}, u.theaterScan)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_scan_status",
		Description: "Show each media library's live scan state.",
	}, u.theaterScanStatus)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_users",
		Description: "List the NAS users that can be granted media-library access.",
	}, u.theaterUsers)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_videos",
		Description: "List one page of a media library's videos.",
	}, u.theaterVideos)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_library_sort",
		Description: "Reorder the media libraries.",
	}, u.theaterLibrarySort)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_search",
		Description: "Search the Theater library for collections, movies, and TV.",
	}, u.theaterSearch)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_collections",
		Description: "List the collections of a media library.",
	}, u.theaterCollections)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_collection_create",
		Description: "Create a collection in a media library.",
	}, u.theaterCollectionCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_collection_rename",
		Description: "Rename a collection.",
	}, u.theaterCollectionRename)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_collection_delete",
		Description: "Delete a collection. Its videos stay in the library.",
	}, u.theaterCollectionDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_recent_played",
		Description: "List the recently played videos.",
	}, u.theaterRecentPlayed)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_recent_updated",
		Description: "List the recently updated videos.",
	}, u.theaterRecentUpdated)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_preferences",
		Description: "Show the Theater card, home-page, and menu preferences.",
	}, u.theaterPreferences)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_theater_data_source",
		Description: "Show the metadata data-source configuration, the TMDB key state, and the host override.",
	}, u.theaterDataSource)
}

func theaterErr(err error) error { return errors.New(client.ErrorString(err)) }

func (u *ugreenServer) theaterLibraries(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	libs, err := theater.Libraries(ctx, u.c)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"libraries": libs}), nil, nil
}

type theaterIDArgs struct {
	ID int `json:"id" jsonschema:"Media library id"`
}

func (u *ugreenServer) theaterLibrary(ctx context.Context, _ *mcp.CallToolRequest, args theaterIDArgs) (*mcp.CallToolResult, any, error) {
	detail, err := theater.Library(ctx, u.c, args.ID)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"library": detail}), nil, nil
}

type theaterLibraryCreateArgs struct {
	Name     string   `json:"name" jsonschema:"Media library name"`
	Language string   `json:"language,omitempty" jsonschema:"Metadata language (default en-US)"`
	Folders  []string `json:"folders" jsonschema:"Folder paths to include"`
	TV       bool     `json:"tv,omitempty" jsonschema:"Show the TV tab"`
}

func (u *ugreenServer) theaterLibraryCreate(ctx context.Context, _ *mcp.CallToolRequest, args theaterLibraryCreateArgs) (*mcp.CallToolResult, any, error) {
	language := args.Language
	if strings.TrimSpace(language) == "" {
		language = "en-US"
	}
	out, err := theater.CreateLibrary(ctx, u.c, theater.LibraryCreateRequest{
		Name: args.Name, Language: language, Folders: args.Folders, TVVisible: args.TV,
		MetadataScrapers: []theater.MetadataScraper{{ID: 1, Enabled: true}},
	})
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"id": out.ID, "invalid_paths": out.InvalidPaths, "created": true}), nil, nil
}

type theaterRenameArgs struct {
	ID   int    `json:"id" jsonschema:"Media library id"`
	Name string `json:"name" jsonschema:"New name"`
}

func (u *ugreenServer) theaterLibraryRename(ctx context.Context, _ *mcp.CallToolRequest, args theaterRenameArgs) (*mcp.CallToolResult, any, error) {
	if _, err := theater.RenameLibrary(ctx, u.c, args.ID, args.Name); err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"id": args.ID, "name": strings.TrimSpace(args.Name), "renamed": true}), nil, nil
}

func (u *ugreenServer) theaterLibraryDelete(ctx context.Context, _ *mcp.CallToolRequest, args theaterIDArgs) (*mcp.CallToolResult, any, error) {
	if err := theater.DeleteLibrary(ctx, u.c, args.ID); err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"id": args.ID, "deleted": true}), nil, nil
}

type theaterSortArgs struct {
	IDs []int `json:"ids" jsonschema:"Media library ids in display order"`
}

func (u *ugreenServer) theaterLibrarySort(ctx context.Context, _ *mcp.CallToolRequest, args theaterSortArgs) (*mcp.CallToolResult, any, error) {
	if err := theater.SortLibraries(ctx, u.c, args.IDs); err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"ids": args.IDs, "sorted": true}), nil, nil
}

type theaterSearchArgs struct {
	Keyword string `json:"keyword" jsonschema:"Search keyword"`
	Offset  int    `json:"offset,omitempty" jsonschema:"Result offset"`
	Limit   int    `json:"limit,omitempty" jsonschema:"Result limit (default 200)"`
}

func (u *ugreenServer) theaterSearch(ctx context.Context, _ *mcp.CallToolRequest, args theaterSearchArgs) (*mcp.CallToolResult, any, error) {
	result, err := theater.Search(ctx, u.c, args.Keyword, args.Offset, args.Limit)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{
		"keyword": args.Keyword, "movies": result.Movies.Videos,
		"tv": result.TV.Videos, "collections": result.Collections.Collections,
	}), nil, nil
}

type theaterScanArgs struct {
	LibraryID int    `json:"library_id,omitempty" jsonschema:"Media library id (0 scans every library)"`
	Type      string `json:"type,omitempty" jsonschema:"Scan type: add (default), additional, or override"`
}

func (u *ugreenServer) theaterScan(ctx context.Context, _ *mcp.CallToolRequest, args theaterScanArgs) (*mcp.CallToolResult, any, error) {
	scanType := theater.ScanAdd
	switch strings.ToLower(strings.TrimSpace(args.Type)) {
	case "", "add":
	case "additional":
		scanType = theater.ScanAdditional
	case "override":
		scanType = theater.ScanOverride
	default:
		return nil, nil, errors.New("unknown scan type (use add, additional, or override)")
	}
	task, err := theater.Scan(ctx, u.c, theater.ScanRequest{LibraryID: args.LibraryID, Type: scanType})
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	if _, err := task.Wait(ctx); err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"library_id": args.LibraryID, "type": scanType.String(), "status": "success", "progress": 100}), nil, nil
}

func (u *ugreenServer) theaterScanStatus(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	entries, err := theater.ScanStatuses(ctx, u.c, false)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"entries": entries}), nil, nil
}

func (u *ugreenServer) theaterUsers(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	users, err := theater.Users(ctx, u.c)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"users": users}), nil, nil
}

type theaterVideosArgs struct {
	LibraryID int `json:"library_id,omitempty" jsonschema:"Media library id (0 lists every library)"`
	Page      int `json:"page,omitempty" jsonschema:"Page number (default 1)"`
	PageSize  int `json:"page_size,omitempty" jsonschema:"Page size (default 100)"`
}

func (u *ugreenServer) theaterVideos(ctx context.Context, _ *mcp.CallToolRequest, args theaterVideosArgs) (*mcp.CallToolResult, any, error) {
	list, err := theater.Videos(ctx, u.c, theater.VideoOptions{LibraryID: args.LibraryID, Page: args.Page, PageSize: args.PageSize})
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"library_id": args.LibraryID, "videos": list.Videos, "total": list.Total}), nil, nil
}

type theaterCollectionsArgs struct {
	LibraryID int    `json:"library_id" jsonschema:"Media library id (required)"`
	Keyword   string `json:"keyword,omitempty" jsonschema:"Name filter"`
}

func (u *ugreenServer) theaterCollections(ctx context.Context, _ *mcp.CallToolRequest, args theaterCollectionsArgs) (*mcp.CallToolResult, any, error) {
	page, err := theater.Collections(ctx, u.c, args.LibraryID, 1, args.Keyword)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"library_id": args.LibraryID, "collections": page.Collections, "total": page.Total}), nil, nil
}

type theaterCollectionCreateArgs struct {
	LibraryID int    `json:"library_id" jsonschema:"Media library id (required)"`
	Name      string `json:"name" jsonschema:"Collection name"`
}

func (u *ugreenServer) theaterCollectionCreate(ctx context.Context, _ *mcp.CallToolRequest, args theaterCollectionCreateArgs) (*mcp.CallToolResult, any, error) {
	col, err := theater.CreateCollection(ctx, u.c, args.LibraryID, args.Name)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"id": col.ID, "name": col.Name, "created": true}), nil, nil
}

type theaterCollectionDeleteArgs struct {
	LibraryID    int `json:"library_id" jsonschema:"Media library id (required)"`
	CollectionID int `json:"collection_id" jsonschema:"Collection id"`
}

type theaterCollectionRenameArgs struct {
	LibraryID    int    `json:"library_id" jsonschema:"Media library id (required)"`
	CollectionID int    `json:"collection_id" jsonschema:"Collection id"`
	Name         string `json:"name" jsonschema:"New name"`
}

func (u *ugreenServer) theaterCollectionRename(ctx context.Context, _ *mcp.CallToolRequest, args theaterCollectionRenameArgs) (*mcp.CallToolResult, any, error) {
	if err := theater.RenameCollection(ctx, u.c, args.CollectionID, args.LibraryID, args.Name); err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"collection_id": args.CollectionID, "name": strings.TrimSpace(args.Name), "renamed": true}), nil, nil
}

func (u *ugreenServer) theaterCollectionDelete(ctx context.Context, _ *mcp.CallToolRequest, args theaterCollectionDeleteArgs) (*mcp.CallToolResult, any, error) {
	if err := theater.DeleteCollection(ctx, u.c, args.CollectionID, args.LibraryID); err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"collection_id": args.CollectionID, "deleted": true}), nil, nil
}

type theaterRecentArgs struct {
	Page int `json:"page,omitempty" jsonschema:"Page number (default 1)"`
	Size int `json:"size,omitempty" jsonschema:"Page size"`
}

func (u *ugreenServer) theaterRecentPlayed(ctx context.Context, _ *mcp.CallToolRequest, args theaterRecentArgs) (*mcp.CallToolResult, any, error) {
	list, err := theater.RecentlyPlayed(ctx, u.c, args.Page, args.Size)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"videos": list.Videos, "total": list.Total}), nil, nil
}

func (u *ugreenServer) theaterRecentUpdated(ctx context.Context, _ *mcp.CallToolRequest, args theaterRecentArgs) (*mcp.CallToolResult, any, error) {
	list, err := theater.RecentlyUpdated(ctx, u.c, args.Page, args.Size)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"videos": list.Videos, "total": list.Total}), nil, nil
}

func (u *ugreenServer) theaterPreferences(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	prefs, err := theater.Preferences(ctx, u.c)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"preferences": prefs}), nil, nil
}

func (u *ugreenServer) theaterDataSource(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	cfg, err := theater.DataSourceConfig(ctx, u.c)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	tmdb, err := theater.TMDB(ctx, u.c)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	host, err := theater.Host(ctx, u.c)
	if err != nil {
		return nil, nil, theaterErr(err)
	}
	return jsonResult(map[string]any{"config": cfg, "tmdb_key_set": tmdb.APISecretKey != "", "host": host.Host}), nil, nil
}
