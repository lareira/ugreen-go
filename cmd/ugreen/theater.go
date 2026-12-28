package main

// Theater CLI commands (issue #25): media libraries and their scan, the
// users and permissions, videos and collections, the recently played and
// updated lists, and the app's preferences and metadata data sources. The
// scan is asynchronous: the command blocks on the returned task handle.

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/theater"
	"github.com/lareira/ugreen-go/validate"
	"github.com/spf13/cobra"
)

func newTheaterCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "theater",
		Short: "Theater: media libraries, videos, collections, and settings",
	}
	cmd.AddCommand(
		newTheaterLibrariesCmd(a),
		newTheaterLibraryCmd(a),
		newTheaterScanStatusCmd(a),
		newTheaterUsersCmd(a),
		newTheaterVideosCmd(a),
		newTheaterSearchCmd(a),
		newTheaterCollectionsCmd(a),
		newTheaterCollectionCmd(a),
		newTheaterRecentCmd(a),
		newTheaterPreferencesCmd(a),
		newTheaterDataSourceCmd(a),
	)
	return cmd
}

func theaterReadOnlyErr(command string) error {
	return fmt.Errorf("--dry-run applies to mutating commands only; '%s' sends no request", command)
}

// theaterLibrariesResult is the output of "ugreen theater libraries".
type theaterLibrariesResult struct {
	Libraries []theater.MediaLibrary `json:"libraries"`
}

func (r theaterLibrariesResult) String() string {
	if len(r.Libraries) == 0 {
		return "no media libraries"
	}
	var b strings.Builder
	for _, lib := range r.Libraries {
		fmt.Fprintf(&b, "%d\t%s\t%d videos\t%s\t%s\n",
			lib.ID, lib.Name, lib.ContentNum, lib.ScanStatus, strings.Join(lib.Folders, ","))
	}
	fmt.Fprintf(&b, "%d media libraries", len(r.Libraries))
	return b.String()
}

func newTheaterLibrariesCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "libraries",
		Short: "List the media libraries",
		Long:  `Lists the Theater media libraries the signed-in user can see (GET /v1/video/media_lib/get_all).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return theaterReadOnlyErr("theater libraries")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			libs, err := theater.Libraries(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(theaterLibrariesResult{Libraries: libs})
		},
	}
}

// theaterLibraryResult is the output of "ugreen theater library get".
type theaterLibraryResult struct {
	Library *theater.MediaLibraryDetail `json:"library"`
}

func (r theaterLibraryResult) String() string {
	lib := r.Library.Library
	var b strings.Builder
	fmt.Fprintf(&b, "id: %d\n", lib.ID)
	fmt.Fprintf(&b, "name: %s\n", lib.Name)
	fmt.Fprintf(&b, "language: %s\n", lib.Language)
	fmt.Fprintf(&b, "folders: %s\n", strings.Join(lib.Folders, ", "))
	fmt.Fprintf(&b, "videos: %d\n", lib.ContentNum)
	fmt.Fprintf(&b, "scan: %s\n", lib.ScanStatus)
	fmt.Fprintf(&b, "users: %d", len(r.Library.Permissions))
	return b.String()
}

func newTheaterLibraryCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "library",
		Short: "Inspect, create, rename, delete, and scan media libraries",
	}
	cmd.AddCommand(
		newTheaterLibraryGetCmd(a),
		newTheaterLibraryCreateCmd(a),
		newTheaterLibraryRenameCmd(a),
		newTheaterLibraryDeleteCmd(a),
		newTheaterLibraryScanCmd(a),
		newTheaterLibrarySortCmd(a),
	)
	return cmd
}

func newTheaterLibraryGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "get <id>",
		Short: "Show one media library",
		Long:  `Fetches one media library and its permissions (GET /v1/video/media_lib/get).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return theaterReadOnlyErr("theater library get")
			}
			id, err := parsePositiveInt(args[0], "id")
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			detail, err := theater.Library(cmd.Context(), c, id)
			if err != nil {
				return err
			}
			return a.printResult(theaterLibraryResult{Library: detail})
		},
	}
}

// theaterLibraryWriteResult is the output of a library create, rename, or
// delete.
type theaterLibraryWriteResult struct {
	ID      int      `json:"id,omitempty"`
	Action  string   `json:"action"`
	Invalid []string `json:"invalid_paths,omitempty"`
}

func (r theaterLibraryWriteResult) String() string {
	switch r.Action {
	case "created":
		return fmt.Sprintf("created media library %d", r.ID)
	case "renamed":
		return fmt.Sprintf("renamed media library %d", r.ID)
	case "deleted":
		return fmt.Sprintf("deleted media library %d", r.ID)
	default:
		return r.Action
	}
}

func newTheaterLibraryCreateCmd(a *app) *cobra.Command {
	var name, language string
	var folders []string
	var tv bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a media library",
		Long: `Creates a Theater media library (POST /v1/video/media_lib/create)
pointing at one or more folders. --name and at least one --folder are
required; --tv shows the library's TV tab.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			req := theater.LibraryCreateRequest{
				Name: name, Language: language, Folders: folders, TVVisible: tv,
				MetadataScrapers: []theater.MetadataScraper{{ID: 1, Enabled: true}},
			}
			if a.dryRun {
				body, err := theater.LibraryBody(req)
				if err != nil {
					return err
				}
				return a.previewRequest(http.MethodPost, "/v1/video/media_lib/create", body)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			out, err := theater.CreateLibrary(cmd.Context(), c, req)
			if err != nil {
				return err
			}
			return a.printResult(theaterLibraryWriteResult{ID: out.ID, Action: "created", Invalid: out.InvalidPaths})
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "media library name (required)")
	cmd.Flags().StringVar(&language, "language", "en-US", "metadata language")
	cmd.Flags().StringSliceVar(&folders, "folder", nil, "folder path to include (repeatable, required)")
	cmd.Flags().BoolVar(&tv, "tv", false, "show the TV tab")
	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("folder")
	return cmd
}

func newTheaterLibraryRenameCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "rename <id> <name>",
		Short: "Rename a media library",
		Long:  `Changes only a media library's name (POST /v2/video/media_lib/modify_name).`,
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parsePositiveInt(args[0], "id")
			if err != nil {
				return err
			}
			if a.dryRun {
				body, err := theater.RenameLibraryBody(id, args[1])
				if err != nil {
					return err
				}
				return a.previewRequest(http.MethodPost, "/v2/video/media_lib/modify_name", body)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if _, err := theater.RenameLibrary(cmd.Context(), c, id, args[1]); err != nil {
				return err
			}
			return a.printResult(theaterLibraryWriteResult{ID: id, Action: "renamed"})
		},
	}
}

func newTheaterLibraryDeleteCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a media library (the media files stay on disk)",
		Long:  `Deletes a Theater media library (POST /v1/video/media_lib/delete).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parsePositiveInt(args[0], "id")
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost,
					fmt.Sprintf("/v1/video/media_lib/delete?media_lib_set_id=%d", id), nil)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := theater.DeleteLibrary(cmd.Context(), c, id); err != nil {
				return err
			}
			return a.printResult(theaterLibraryWriteResult{ID: id, Action: "deleted"})
		},
	}
}

func newTheaterLibraryScanCmd(a *app) *cobra.Command {
	var id int
	var kind string
	cmd := &cobra.Command{
		Use:   "scan",
		Short: "Scan one or all media libraries",
		Long: `Starts a library scan (GET /v1/video/media_lib/scan) and waits for
it to finish. --id selects one library (0 scans every library); --type is
add (default), additional, or override.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if id < 0 {
				return fmt.Errorf("--id must not be negative, got %d", id)
			}
			scanType, err := parseScanType(kind)
			if err != nil {
				return err
			}
			if a.dryRun {
				path := fmt.Sprintf("/v1/video/media_lib/scan?op_type=1&media_lib_scan_type=%d", scanType)
				if id > 0 {
					path = fmt.Sprintf("/v1/video/media_lib/scan?op_type=2&media_lib_set_id=%d&media_lib_scan_type=%d", id, scanType)
				}
				return a.previewRequest(http.MethodGet, path, nil)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			task, err := theater.Scan(cmd.Context(), c, theater.ScanRequest{LibraryID: id, Type: scanType})
			if err != nil {
				return err
			}
			if _, err := task.Wait(cmd.Context()); err != nil {
				return err
			}
			return a.printResult(theaterScanResult{ID: id, Type: scanType.String(), Progress: 100, Status: "success"})
		},
	}
	cmd.Flags().IntVar(&id, "id", 0, "media library id (0 scans every library)")
	cmd.Flags().StringVar(&kind, "type", "add", "scan type: add, additional, or override")
	return cmd
}

// parseScanType maps a scan type name to its value.
func parseScanType(name string) (theater.ScanType, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "add":
		return theater.ScanAdd, nil
	case "additional":
		return theater.ScanAdditional, nil
	case "override":
		return theater.ScanOverride, nil
	default:
		return 0, fmt.Errorf("unknown scan type %q (use add, additional, or override)", name)
	}
}

// theaterScanResult is the output of "ugreen theater library scan".
type theaterScanResult struct {
	ID       int    `json:"id"`
	Type     string `json:"type"`
	Progress int    `json:"progress"`
	Status   string `json:"status"`
}

func (r theaterScanResult) String() string {
	target := "all media libraries"
	if r.ID > 0 {
		target = fmt.Sprintf("media library %d", r.ID)
	}
	return fmt.Sprintf("scanned %s (%s) at %d%%, %s", target, r.Type, r.Progress, r.Status)
}

// theaterScanStatusResult is the output of "ugreen theater scan-status".
type theaterScanStatusResult struct {
	Entries []theater.ScanStatusEntry `json:"entries"`
}

func (r theaterScanStatusResult) String() string {
	if len(r.Entries) == 0 {
		return "no library scan state"
	}
	var b strings.Builder
	for _, e := range r.Entries {
		fmt.Fprintf(&b, "%d\t%s\t%s\t%d/%d\n", e.ID, e.Name, e.Status, e.ScannedFiles, e.TotalFiles)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newTheaterScanStatusCmd(a *app) *cobra.Command {
	var brief bool
	cmd := &cobra.Command{
		Use:   "scan-status",
		Short: "Show each media library's scan state",
		Long:  `Lists each media library's live scan state (GET /v1/video/media_lib/scan/status).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return theaterReadOnlyErr("theater scan-status")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			entries, err := theater.ScanStatuses(cmd.Context(), c, brief)
			if err != nil {
				return err
			}
			return a.printResult(theaterScanStatusResult{Entries: entries})
		},
	}
	cmd.Flags().BoolVar(&brief, "brief", false, "ask for the short shape")
	return cmd
}

// theaterUsersResult is the output of "ugreen theater users".
type theaterUsersResult struct {
	Users []theater.User `json:"users"`
}

func (r theaterUsersResult) String() string {
	if len(r.Users) == 0 {
		return "no users"
	}
	var b strings.Builder
	for _, u := range r.Users {
		admin := ""
		if u.IsAdmin {
			admin = " (admin)"
		}
		fmt.Fprintf(&b, "%d\t%s%s\n", u.UID, u.Username, admin)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newTheaterUsersCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "users",
		Short: "List the users that can get library access",
		Long:  `Lists the NAS users that can be granted Theater library access (GET /v1/video/media_lib/get_user_list).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return theaterReadOnlyErr("theater users")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			users, err := theater.Users(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(theaterUsersResult{Users: users})
		},
	}
}

// theaterVideosResult is the output of "ugreen theater videos".
type theaterVideosResult struct {
	LibraryID int             `json:"media_lib_set_id"`
	Videos    []theater.Video `json:"videos"`
	Total     int             `json:"total"`
}

func (r theaterVideosResult) String() string {
	if len(r.Videos) == 0 {
		return "no videos"
	}
	var b strings.Builder
	for _, v := range r.Videos {
		fmt.Fprintf(&b, "%d\t%s\t%d\n", v.ID, v.Name, v.Year)
	}
	fmt.Fprintf(&b, "%d videos", r.Total)
	return b.String()
}

func newTheaterVideosCmd(a *app) *cobra.Command {
	var library, page, size int
	cmd := &cobra.Command{
		Use:   "videos",
		Short: "List a media library's videos",
		Long:  `Lists one page of a media library's videos (GET /v1/video/all).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return theaterReadOnlyErr("theater videos")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := theater.Videos(cmd.Context(), c, theater.VideoOptions{LibraryID: library, Page: page, PageSize: size})
			if err != nil {
				return err
			}
			return a.printResult(theaterVideosResult{LibraryID: library, Videos: list.Videos, Total: list.Total})
		},
	}
	cmd.Flags().IntVar(&library, "library", 0, "media library id (0 lists every library)")
	cmd.Flags().IntVar(&page, "page", 1, "page number")
	cmd.Flags().IntVar(&size, "page-size", 100, "page size")
	return cmd
}

// theaterSearchResult is the output of "ugreen theater search".
type theaterSearchResult struct {
	Keyword     string               `json:"keyword"`
	Movies      []theater.Video      `json:"movies"`
	TV          []theater.Video      `json:"tv"`
	Collections []theater.Collection `json:"collections"`
}

func (r theaterSearchResult) String() string {
	var b strings.Builder
	for _, v := range append(append([]theater.Video{}, r.Movies...), r.TV...) {
		fmt.Fprintf(&b, "video\t%d\t%s\n", v.ID, v.Name)
	}
	for _, col := range r.Collections {
		fmt.Fprintf(&b, "collection\t%d\t%s\n", col.ID, col.Name)
	}
	if b.Len() == 0 {
		return "no results"
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newTheaterSearchCmd(a *app) *cobra.Command {
	var offset, limit int
	cmd := &cobra.Command{
		Use:   "search <keyword>",
		Short: "Search videos and collections",
		Long:  `Searches the Theater library for collections, movies, and TV (GET /v1/video/search).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return theaterReadOnlyErr("theater search")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			result, err := theater.Search(cmd.Context(), c, args[0], offset, limit)
			if err != nil {
				return err
			}
			return a.printResult(theaterSearchResult{
				Keyword: args[0], Movies: result.Movies.Videos, TV: result.TV.Videos,
				Collections: result.Collections.Collections,
			})
		},
	}
	cmd.Flags().IntVar(&offset, "offset", 0, "result offset")
	cmd.Flags().IntVar(&limit, "limit", 200, "result limit")
	return cmd
}

// theaterLibrarySortResult is the output of "ugreen theater library sort".
type theaterLibrarySortResult struct {
	IDs []int `json:"ids"`
}

func (r theaterLibrarySortResult) String() string {
	return fmt.Sprintf("reordered %d media libraries", len(r.IDs))
}

func newTheaterLibrarySortCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "sort <id>...",
		Short: "Reorder the media libraries",
		Long:  `Sets the display order of the media libraries (POST /v1/video/media_lib/sort).`,
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ids := make([]int, 0, len(args))
			for _, arg := range args {
				id, err := parsePositiveInt(arg, "id")
				if err != nil {
					return err
				}
				ids = append(ids, id)
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/video/media_lib/sort", map[string]any{"media_lib_set_id_arr": ids})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := theater.SortLibraries(cmd.Context(), c, ids); err != nil {
				return err
			}
			return a.printResult(theaterLibrarySortResult{IDs: ids})
		},
	}
}

// theaterCollectionsResult is the output of "ugreen theater collections".
type theaterCollectionsResult struct {
	LibraryID   int                  `json:"media_lib_set_id"`
	Collections []theater.Collection `json:"collections"`
	Total       int                  `json:"total"`
}

func (r theaterCollectionsResult) String() string {
	if len(r.Collections) == 0 {
		return "no collections"
	}
	var b strings.Builder
	for _, col := range r.Collections {
		fmt.Fprintf(&b, "%d\t%s\t%d videos\n", col.ID, col.Name, col.ContentNum)
	}
	fmt.Fprintf(&b, "%d collections", r.Total)
	return b.String()
}

func newTheaterCollectionsCmd(a *app) *cobra.Command {
	var library int
	var keyword string
	cmd := &cobra.Command{
		Use:   "collections",
		Short: "List the collections of a media library",
		Long:  `Lists the collections of a media library (GET /v1/video/collection/getCollectionList).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return theaterReadOnlyErr("theater collections")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			page, err := theater.Collections(cmd.Context(), c, library, 1, keyword)
			if err != nil {
				return err
			}
			return a.printResult(theaterCollectionsResult{LibraryID: library, Collections: page.Collections, Total: page.Total})
		},
	}
	cmd.Flags().IntVar(&library, "library", 0, "media library id (required)")
	cmd.Flags().StringVar(&keyword, "keyword", "", "name filter")
	_ = cmd.MarkFlagRequired("library")
	return cmd
}

func newTheaterCollectionCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "collection",
		Short: "Create and delete collections",
	}
	cmd.AddCommand(newTheaterCollectionCreateCmd(a), newTheaterCollectionRenameCmd(a), newTheaterCollectionDeleteCmd(a))
	return cmd
}

func newTheaterCollectionCreateCmd(a *app) *cobra.Command {
	var library int
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a collection",
		Long:  `Creates a collection in a media library (POST /v1/video/collection/createCollection).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				body, err := theater.CreateCollectionBody(library, args[0])
				if err != nil {
					return err
				}
				return a.previewRequest(http.MethodPost, "/v1/video/collection/createCollection", body)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			col, err := theater.CreateCollection(cmd.Context(), c, library, args[0])
			if err != nil {
				return err
			}
			return a.printResult(theaterCollectionWriteResult{ID: col.ID, Name: col.Name, Action: "created"})
		},
	}
	cmd.Flags().IntVar(&library, "library", 0, "media library id (required)")
	_ = cmd.MarkFlagRequired("library")
	return cmd
}

func newTheaterCollectionRenameCmd(a *app) *cobra.Command {
	var library int
	cmd := &cobra.Command{
		Use:   "rename <id> <name>",
		Short: "Rename a collection",
		Long:  `Renames a collection (POST /v1/video/collection/renameCollection).`,
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parsePositiveInt(args[0], "id")
			if err != nil {
				return err
			}
			if a.dryRun {
				body, err := theater.RenameCollectionBody(id, library, args[1])
				if err != nil {
					return err
				}
				return a.previewRequest(http.MethodPost, "/v1/video/collection/renameCollection", body)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := theater.RenameCollection(cmd.Context(), c, id, library, args[1]); err != nil {
				return err
			}
			return a.printResult(theaterCollectionWriteResult{ID: id, Name: strings.TrimSpace(args[1]), Action: "renamed"})
		},
	}
	cmd.Flags().IntVar(&library, "library", 0, "media library id (required)")
	_ = cmd.MarkFlagRequired("library")
	return cmd
}

func newTheaterCollectionDeleteCmd(a *app) *cobra.Command {
	var library int
	cmd := &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a collection (its videos stay in the library)",
		Long:  `Deletes a collection (DELETE /v1/video/collection/deleteCollection).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parsePositiveInt(args[0], "id")
			if err != nil {
				return err
			}
			if a.dryRun {
				body, err := theater.DeleteCollectionBody(id, library)
				if err != nil {
					return err
				}
				return a.previewRequest(http.MethodDelete, "/v1/video/collection/deleteCollection", body)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := theater.DeleteCollection(cmd.Context(), c, id, library); err != nil {
				return err
			}
			return a.printResult(theaterCollectionWriteResult{ID: id, Action: "deleted"})
		},
	}
	cmd.Flags().IntVar(&library, "library", 0, "media library id (required)")
	_ = cmd.MarkFlagRequired("library")
	return cmd
}

// theaterCollectionWriteResult is the output of a collection create or
// delete.
type theaterCollectionWriteResult struct {
	ID     int    `json:"id"`
	Name   string `json:"name,omitempty"`
	Action string `json:"action"`
}

func (r theaterCollectionWriteResult) String() string {
	switch r.Action {
	case "created":
		return fmt.Sprintf("created collection %s (%d)", r.Name, r.ID)
	case "renamed":
		return fmt.Sprintf("renamed collection %d to %s", r.ID, r.Name)
	default:
		return fmt.Sprintf("deleted collection %d", r.ID)
	}
}

func newTheaterRecentCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "recent",
		Short: "List recently played and recently updated videos",
	}
	cmd.AddCommand(
		newTheaterRecentListCmd(a, "played", theater.RecentlyPlayed),
		newTheaterRecentListCmd(a, "updated", theater.RecentlyUpdated),
	)
	return cmd
}

func newTheaterRecentListCmd(a *app, name string, list func(context.Context, *client.Client, int, int) (*theater.VideoList, error)) *cobra.Command {
	var page, size int
	cmd := &cobra.Command{
		Use:   name,
		Short: "List recently " + name + " videos",
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return theaterReadOnlyErr("theater recent " + name)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			videos, err := list(cmd.Context(), c, page, size)
			if err != nil {
				return err
			}
			return a.printResult(theaterVideosResult{Videos: videos.Videos, Total: videos.Total})
		},
	}
	cmd.Flags().IntVar(&page, "page", 1, "page number")
	cmd.Flags().IntVar(&size, "page-size", 0, "page size (default 200 played, 50 updated)")
	return cmd
}

// theaterPreferencesResult is the output of "ugreen theater preferences".
type theaterPreferencesResult struct {
	Preferences *theater.Settings `json:"preferences"`
}

func (r theaterPreferencesResult) String() string {
	p := r.Preferences
	return fmt.Sprintf("rating: %d\nresolution: %d\nmenu modules: %d\nrecommend: %d",
		p.Card.DisplayRating, p.Card.DisplayResolution, len(p.Menu.Module), p.Homepage.Recommend.RecommendSetting)
}

func newTheaterPreferencesCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "preferences",
		Short: "Show the app preferences",
		Long:  `Fetches the Theater card, home-page, and menu preferences (GET /v1/video/preferences/all).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return theaterReadOnlyErr("theater preferences")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			prefs, err := theater.Preferences(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(theaterPreferencesResult{Preferences: prefs})
		},
	}
}

// theaterDataSourceResult is the output of "ugreen theater data-source".
type theaterDataSourceResult struct {
	Config  *theater.DataSource `json:"config"`
	TMDBKey bool                `json:"tmdb_key_set"`
	Host    string              `json:"host"`
}

func (r theaterDataSourceResult) String() string {
	key := "no"
	if r.TMDBKey {
		key = "yes"
	}
	return fmt.Sprintf("country: %s\nregion: %s\ndouban: %t\nTMDB key set: %s\nhost: %s",
		r.Config.DeviceCountry, r.Config.DeviceRegion, r.Config.VideoConfig.DoubanRecognize, key, r.Host)
}

func newTheaterDataSourceCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "data-source",
		Short: "Show the metadata data-source configuration",
		Long:  `Fetches the metadata data source, the TMDB key state, and the host override.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return theaterReadOnlyErr("theater data-source")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			cfg, err := theater.DataSourceConfig(cmd.Context(), c)
			if err != nil {
				return err
			}
			tmdb, err := theater.TMDB(cmd.Context(), c)
			if err != nil {
				return err
			}
			host, err := theater.Host(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(theaterDataSourceResult{Config: cfg, TMDBKey: tmdb.APISecretKey != "", Host: host.Host})
		},
	}
}

// parsePositiveInt parses a positive integer CLI argument.
func parsePositiveInt(value, field string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n <= 0 {
		return 0, &validate.Error{Fields: []validate.FieldError{{Field: field, Msg: "must be a positive integer"}}}
	}
	return n, nil
}
