package main

// Photos CLI commands (issue #24): the library timeline, albums and their
// CRUD, the folder range, the general settings, and the
// thumbnail-regeneration RPC. The RPC is asynchronous: the CLI blocks on the
// returned task handle via Wait, polling the folder settings until the scan
// completes. Read-only commands reject --dry-run; mutating ones preview the
// request body.

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lareira/ugreen-go/photos"
	"github.com/spf13/cobra"
)

func newPhotosCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "photos",
		Short: "Photos: timeline, albums, folders, settings, and rescan",
	}
	cmd.AddCommand(
		newPhotosTimelineCmd(a),
		newPhotosTimelineNodesCmd(a),
		newPhotosBrowseCmd(a),
		newPhotosTreeCmd(a),
		newPhotosPictureCmd(a),
		newPhotosAlbumsCmd(a),
		newPhotosAlbumCmd(a),
		newPhotosFoldersCmd(a),
		newPhotosFolderCmd(a),
		newPhotosSettingsCmd(a),
		newPhotosStatusCmd(a),
		newPhotosReindexCmd(a),
	)
	return cmd
}

// photosTime renders a Unix timestamp in the CLI's text output.
func photosTime(sec int64) string {
	if sec == 0 {
		return "-"
	}
	return time.Unix(sec, 0).Format("2006-01-02 15:04")
}

// photosTimelineResult is the output of "ugreen photos timeline".
type photosTimelineResult struct {
	Pictures []photos.Picture `json:"pictures"`
	Total    int              `json:"total"`
}

func (r photosTimelineResult) String() string {
	if len(r.Pictures) == 0 {
		return "no photos"
	}
	var b strings.Builder
	for _, p := range r.Pictures {
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\t%s\n",
			p.Key(), p.FileName, formatBytes(p.Size), photosTime(p.UploadTime), p.FilePath)
	}
	fmt.Fprintf(&b, "%d photos", r.Total)
	return b.String()
}

func newPhotosTimelineCmd(a *app) *cobra.Command {
	var storage string
	var offset, limit int
	cmd := &cobra.Command{
		Use:   "timeline",
		Short: "List the photo library's timeline",
		Long: `Lists a page of the photo library's timeline (POST
/v5/photo/picture/timeline/list). --storage selects the personal (default),
shared, or combined library; --offset and --limit page through it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'photos timeline' sends no request")
			}
			st, err := photos.ParseStorageType(storage)
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := photos.Timeline(cmd.Context(), c, photos.TimelineOptions{
				Offset: offset, Limit: limit, Storage: st,
			})
			if err != nil {
				return err
			}
			return a.printResult(photosTimelineResult{Pictures: list.Pictures, Total: list.Total})
		},
	}
	cmd.Flags().StringVar(&storage, "storage", "personal", "library: personal, shared, or all")
	cmd.Flags().IntVar(&offset, "offset", 0, "page offset")
	cmd.Flags().IntVar(&limit, "limit", 0, "page size (default 1000)")
	return cmd
}

// photosAlbumsResult is the output of "ugreen photos albums".
type photosAlbumsResult struct {
	Albums []photos.AlbumInfo `json:"albums"`
	Total  int                `json:"total"`
}

func (r photosAlbumsResult) String() string {
	if len(r.Albums) == 0 {
		return "no albums"
	}
	var b strings.Builder
	for _, al := range r.Albums {
		fmt.Fprintf(&b, "%s\t%s\t%d photos\n", al.AlbumUUID, al.AlbumName, al.Total)
	}
	fmt.Fprintf(&b, "%d albums", r.Total)
	return b.String()
}

func newPhotosAlbumsCmd(a *app) *cobra.Command {
	var storage string
	var offset, limit int
	cmd := &cobra.Command{
		Use:   "albums",
		Short: "List photo albums",
		Long: `Lists the albums of one library (POST /v5/photo/album/list).
--storage selects the personal (default), shared, or combined library.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'photos albums' sends no request")
			}
			st, err := photos.ParseStorageType(storage)
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := photos.Albums(cmd.Context(), c, photos.AlbumOptions{
				Offset: offset, Limit: limit, Storage: st,
			})
			if err != nil {
				return err
			}
			return a.printResult(photosAlbumsResult{Albums: list.Albums, Total: list.Total})
		},
	}
	cmd.Flags().StringVar(&storage, "storage", "personal", "library: personal, shared, or all")
	cmd.Flags().IntVar(&offset, "offset", 0, "page offset")
	cmd.Flags().IntVar(&limit, "limit", 0, "page size (default 100)")
	return cmd
}

func newPhotosAlbumCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "album",
		Short: "Inspect, create, rename, and delete albums",
	}
	cmd.AddCommand(
		newPhotosAlbumGetCmd(a),
		newPhotosAlbumCreateCmd(a),
		newPhotosAlbumRenameCmd(a),
		newPhotosAlbumDeleteCmd(a),
		newPhotosAlbumPicturesCmd(a),
		newPhotosAlbumAddCmd(a),
	)
	return cmd
}

// photosAlbumResult is the output of "ugreen photos album get".
type photosAlbumResult struct {
	Album photos.AlbumInfo `json:"album"`
}

func (r photosAlbumResult) String() string {
	al := r.Album
	var b strings.Builder
	fmt.Fprintf(&b, "uuid: %s\n", al.AlbumUUID)
	fmt.Fprintf(&b, "name: %s\n", al.AlbumName)
	fmt.Fprintf(&b, "type: %d\n", al.AlbumType)
	fmt.Fprintf(&b, "photos: %d\n", al.Total)
	fmt.Fprintf(&b, "created: %s\n", photosTime(al.CreateTime))
	fmt.Fprintf(&b, "updated: %s", photosTime(al.UpdateTime))
	return b.String()
}

func newPhotosAlbumGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "get <uuid>",
		Short: "Show one album",
		Long:  `Fetches one album by uuid (GET /v5/photo/album/info).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'photos album get' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			album, err := photos.Album(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			return a.printResult(photosAlbumResult{Album: *album})
		},
	}
}

// photosAlbumCreateResult is the output of "ugreen photos album create".
type photosAlbumCreateResult struct {
	AlbumUUID string `json:"album_uuid"`
	AlbumName string `json:"album_name"`
}

func (r photosAlbumCreateResult) String() string {
	return fmt.Sprintf("created album %s (%s)", r.AlbumName, r.AlbumUUID)
}

func newPhotosAlbumCreateCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "create <name>",
		Short: "Create an album",
		Long: `Creates a normal album (POST /v5/photo/album/create) and prints
its uuid.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			if name == "" {
				return errors.New("album name is required")
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v5/photo/album/create",
					map[string]any{"album_type": photos.AlbumTypeNormal, "album_name": name})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			created, err := photos.CreateAlbum(cmd.Context(), c, name)
			if err != nil {
				return err
			}
			return a.printResult(photosAlbumCreateResult{AlbumUUID: created.AlbumUUID, AlbumName: name})
		},
	}
}

// photosAlbumRenameResult is the output of "ugreen photos album rename".
type photosAlbumRenameResult struct {
	AlbumUUID string `json:"album_uuid"`
	AlbumName string `json:"album_name"`
	Renamed   bool   `json:"renamed"`
}

func (r photosAlbumRenameResult) String() string {
	return fmt.Sprintf("renamed album %s to %s", r.AlbumUUID, r.AlbumName)
}

func newPhotosAlbumRenameCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "rename <uuid> <name>",
		Short: "Rename an album",
		Long:  `Renames an album (POST /v5/photo/album/rename).`,
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			uuid := strings.TrimSpace(args[0])
			name := strings.TrimSpace(args[1])
			if uuid == "" || name == "" {
				return errors.New("album uuid and name are required")
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v5/photo/album/rename",
					map[string]any{"album_uuid": uuid, "album_name": name})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := photos.RenameAlbum(cmd.Context(), c, uuid, name); err != nil {
				return err
			}
			return a.printResult(photosAlbumRenameResult{AlbumUUID: uuid, AlbumName: name, Renamed: true})
		},
	}
}

// photosAlbumDeleteResult is the output of "ugreen photos album delete".
type photosAlbumDeleteResult struct {
	AlbumUUIDs []string `json:"album_uuids"`
	Deleted    int      `json:"deleted"`
}

func (r photosAlbumDeleteResult) String() string {
	return fmt.Sprintf("deleted %d albums", r.Deleted)
}

func newPhotosAlbumDeleteCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <uuid>...",
		Short: "Delete albums (their pictures stay in the library)",
		Long:  `Deletes one or more albums by uuid (POST /v5/photo/album/delete).`,
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			uuids := make([]string, 0, len(args))
			for _, id := range args {
				if id = strings.TrimSpace(id); id != "" {
					uuids = append(uuids, id)
				}
			}
			if len(uuids) == 0 {
				return errors.New("at least one album uuid is required")
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v5/photo/album/delete",
					map[string]any{"album_uuids": uuids})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := photos.DeleteAlbums(cmd.Context(), c, uuids); err != nil {
				return err
			}
			return a.printResult(photosAlbumDeleteResult{AlbumUUIDs: uuids, Deleted: len(uuids)})
		},
	}
}

// photosAlbumPicturesResult is the output of "ugreen photos album pictures".
type photosAlbumPicturesResult struct {
	AlbumUUID string           `json:"album_uuid"`
	Pictures  []photos.Picture `json:"pictures"`
	Total     int              `json:"total"`
}

func (r photosAlbumPicturesResult) String() string {
	if len(r.Pictures) == 0 {
		return "album has no pictures"
	}
	var b strings.Builder
	for _, p := range r.Pictures {
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\n", p.Key(), p.FileName, formatBytes(p.Size), p.FilePath)
	}
	fmt.Fprintf(&b, "%d pictures", r.Total)
	return b.String()
}

func newPhotosAlbumPicturesCmd(a *app) *cobra.Command {
	var offset, limit int
	cmd := &cobra.Command{
		Use:   "pictures <uuid>",
		Short: "List one album's pictures",
		Long:  `Lists a page of one album's pictures (POST /v5/photo/album/picture/list).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'photos album pictures' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := photos.AlbumPictures(cmd.Context(), c, args[0], offset, limit)
			if err != nil {
				return err
			}
			return a.printResult(photosAlbumPicturesResult{
				AlbumUUID: args[0], Pictures: list.Pictures, Total: list.Total,
			})
		},
	}
	cmd.Flags().IntVar(&offset, "offset", 0, "page offset")
	cmd.Flags().IntVar(&limit, "limit", 0, "page size (default 100)")
	return cmd
}

// photosFoldersResult is the output of "ugreen photos folders".
type photosFoldersResult struct {
	Storage         string            `json:"storage"`
	DefaultFolderID int               `json:"default_folder_id"`
	DefaultPath     string            `json:"default_folder_path"`
	Folders         []photos.Folder   `json:"folders"`
	ReindexStatus   photos.ScanStatus `json:"reindex_status"`
	ReindexProgress int               `json:"reindex_progress"`
}

func (r photosFoldersResult) String() string {
	if len(r.Folders) == 0 {
		return fmt.Sprintf("no %s photo folders", r.Storage)
	}
	var b strings.Builder
	for _, f := range r.Folders {
		marker := ""
		if f.FolderPath == r.DefaultPath {
			marker = " (default)"
		}
		fmt.Fprintf(&b, "%s\t%s\t%d%s\n", f.FolderPath, f.ScanStatus, f.ScanProgress, marker)
	}
	fmt.Fprintf(&b, "reindex %s (%d%%)", r.ReindexStatus, r.ReindexProgress)
	return b.String()
}

func newPhotosFoldersCmd(a *app) *cobra.Command {
	var storage string
	cmd := &cobra.Command{
		Use:   "folders",
		Short: "List the photo folder range",
		Long: `Lists the folders the Photos app indexes for one library, with
their scan state (GET /v5/photo/setting/folder). --storage selects the
personal (default), shared, or combined library.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'photos folders' sends no request")
			}
			st, err := photos.ParseStorageType(storage)
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			settings, err := photos.Folders(cmd.Context(), c, st)
			if err != nil {
				return err
			}
			return a.printResult(photosFoldersResult{
				Storage: st.String(), DefaultFolderID: settings.DefaultFolderID,
				DefaultPath: settings.DefaultFolderPath, Folders: settings.Folders,
				ReindexStatus: settings.ReindexStatus, ReindexProgress: settings.ReindexProgress,
			})
		},
	}
	cmd.Flags().StringVar(&storage, "storage", "personal", "library: personal, shared, or all")
	return cmd
}

func newPhotosFolderCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "folder",
		Short: "Add, remove, and choose default photo folders",
	}
	cmd.AddCommand(
		newPhotosFolderAddCmd(a),
		newPhotosFolderRemoveCmd(a),
		newPhotosFolderDefaultCmd(a),
	)
	return cmd
}

// photosFolderAddResult is the output of "ugreen photos folder add".
type photosFolderAddResult struct {
	Storage    string   `json:"storage"`
	Added      []string `json:"added"`
	MergedList []string `json:"merged_list,omitempty"`
}

func (r photosFolderAddResult) String() string {
	if len(r.MergedList) > 0 {
		return fmt.Sprintf("added %d folders to %s (%d already covered by a parent)",
			len(r.Added), r.Storage, len(r.MergedList))
	}
	return fmt.Sprintf("added %d folders to %s", len(r.Added), r.Storage)
}

func newPhotosFolderAddCmd(a *app) *cobra.Command {
	var storage string
	cmd := &cobra.Command{
		Use:   "add <path>...",
		Short: "Add paths to the photo folder range",
		Long: `Adds paths to the Photos app's folder range (POST
/v5/photo/setting/folder/add). A path already covered by a parent folder is
reported in merged list. --storage selects personal (default) or shared.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := photos.ParseStorageType(storage)
			if err != nil {
				return err
			}
			paths := cleanPhotosArgs(args)
			if len(paths) == 0 {
				return errors.New("at least one folder path is required")
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v5/photo/setting/folder/add",
					map[string]any{"storage_type": int(st), "folder_paths": paths})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			result, err := photos.AddFolders(cmd.Context(), c, st, paths)
			if err != nil {
				return err
			}
			return a.printResult(photosFolderAddResult{
				Storage: st.String(), Added: paths, MergedList: result.MergedList,
			})
		},
	}
	cmd.Flags().StringVar(&storage, "storage", "personal", "library: personal or shared")
	return cmd
}

// photosFolderRemoveResult is the output of "ugreen photos folder remove".
type photosFolderRemoveResult struct {
	Storage string   `json:"storage"`
	Removed []string `json:"removed"`
}

func (r photosFolderRemoveResult) String() string {
	return fmt.Sprintf("removed %d folders from %s", len(r.Removed), r.Storage)
}

func newPhotosFolderRemoveCmd(a *app) *cobra.Command {
	var storage string
	cmd := &cobra.Command{
		Use:   "remove <path>...",
		Short: "Remove paths from the photo folder range",
		Long: `Removes paths from the Photos app's folder range (POST
/v5/photo/setting/folder/del). --storage selects personal (default) or shared.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := photos.ParseStorageType(storage)
			if err != nil {
				return err
			}
			paths := cleanPhotosArgs(args)
			if len(paths) == 0 {
				return errors.New("at least one folder path is required")
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v5/photo/setting/folder/del",
					map[string]any{"storage_type": int(st), "folder_paths": paths})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := photos.RemoveFolders(cmd.Context(), c, st, paths); err != nil {
				return err
			}
			return a.printResult(photosFolderRemoveResult{Storage: st.String(), Removed: paths})
		},
	}
	cmd.Flags().StringVar(&storage, "storage", "personal", "library: personal or shared")
	return cmd
}

// photosFolderDefaultResult is the output of "ugreen photos folder default".
type photosFolderDefaultResult struct {
	FolderPath string `json:"folder_path"`
	Default    bool   `json:"default"`
}

func (r photosFolderDefaultResult) String() string {
	return fmt.Sprintf("default photo folder is %s", r.FolderPath)
}

func newPhotosFolderDefaultCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "default <path>",
		Short: "Make one photo folder the default",
		Long:  `Sets the default destination folder (POST /v5/photo/setting/folder/default).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := strings.TrimSpace(args[0])
			if path == "" {
				return errors.New("folder path is required")
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v5/photo/setting/folder/default",
					map[string]any{"folder_path": path})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := photos.SetDefaultFolder(cmd.Context(), c, path); err != nil {
				return err
			}
			return a.printResult(photosFolderDefaultResult{FolderPath: path, Default: true})
		},
	}
}

// photosSettingsResult is the output of "ugreen photos settings".
type photosSettingsResult struct {
	General photos.GeneralSettings `json:"general"`
	App     photos.AppInfo         `json:"app"`
}

func (r photosSettingsResult) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "app: %s (status %d)\n", r.App.Name, r.App.Status)
	fmt.Fprintf(&b, "allow_user_share: %d\n", r.General.AllowUserShare)
	fmt.Fprintf(&b, "show_folder_view: %d\n", r.General.ShowFolderView)
	fmt.Fprintf(&b, "show_photo_source: %d\n", r.General.ShowPhotoSource)
	fmt.Fprintf(&b, "auto_live_photo_play: %d\n", r.General.AutoLivePhotoPlay)
	fmt.Fprintf(&b, "photo_location_info: %d", r.General.PhotoLocationInfo)
	return b.String()
}

func newPhotosSettingsCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "settings",
		Short: "Show the Photos app's general settings",
		Long: `Reports the Photos app's service state (GET
/v5/photo/setting/app) and general settings (GET /v5/photo/setting/general).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'photos settings' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			general, err := photos.General(cmd.Context(), c)
			if err != nil {
				return err
			}
			app, err := photos.AppStatus(cmd.Context(), c, photos.AppID)
			if err != nil {
				return err
			}
			return a.printResult(photosSettingsResult{General: *general, App: *app})
		},
	}
}

// photosStatusResult is the output of "ugreen photos status".
type photosStatusResult struct {
	Personal int `json:"personal_folder_status"`
	Shared   int `json:"shared_folder_status"`
}

func (r photosStatusResult) String() string {
	return fmt.Sprintf("personal folders: %d\nshared folders: %d", r.Personal, r.Shared)
}

func newPhotosStatusCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show both libraries' folder-range readiness",
		Long:  `Reports the folder-range readiness of the personal and shared libraries (GET /v5/photo/setting/folder/status).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'photos status' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			status, err := photos.FolderStatus(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(photosStatusResult{
				Personal: status.PersonalFolderStatus, Shared: status.SharedFolderStatus,
			})
		},
	}
}

// photosReindexResult is the output of "ugreen photos reindex".
type photosReindexResult struct {
	Storage  string `json:"storage"`
	TaskID   string `json:"task_id"`
	Finished bool   `json:"finished"`
	Progress int    `json:"progress"`
}

func (r photosReindexResult) String() string {
	return fmt.Sprintf("rescanned %s photos (%d%%)", r.Storage, r.Progress)
}

func newPhotosReindexCmd(a *app) *cobra.Command {
	var storage string
	var cancel bool
	cmd := &cobra.Command{
		Use:   "reindex",
		Short: "Regenerate thumbnails by rescanning the photo folders",
		Long: `Starts the Photos app's thumbnail-regeneration RPC (POST
/v5/photo/setting/folder/reindex with reindex: true). The scan is
asynchronous: the command waits for the returned task handle by polling the
folder settings' reindex_status and reindex_progress. --storage selects
personal (default), shared, or all.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			st, err := photos.ParseStorageType(storage)
			if err != nil {
				return err
			}
			reindex := !cancel
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v5/photo/setting/folder/reindex",
					map[string]any{"storage_type": int(st), "reindex": reindex})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if cancel {
				if err := photos.CancelReindex(cmd.Context(), c, st); err != nil {
					return err
				}
				return a.printResult(photosReindexCancelResult{Storage: st.String(), Canceled: true})
			}
			task, err := photos.Reindex(cmd.Context(), c, st)
			if err != nil {
				return err
			}
			result := photosReindexResult{Storage: st.String(), TaskID: task.ID()}
			if _, err := task.Wait(cmd.Context()); err != nil {
				return err
			}
			result.Finished = true
			result.Progress = 100
			return a.printResult(result)
		},
	}
	cmd.Flags().StringVar(&storage, "storage", "personal", "library: personal, shared, or all")
	cmd.Flags().BoolVar(&cancel, "cancel", false, "cancel an in-flight scan instead of starting one")
	return cmd
}

// photosTimelineNodesResult is the output of "ugreen photos nodes".
type photosTimelineNodesResult struct {
	Nodes []photos.TimelineNode `json:"nodes"`
}

func (r photosTimelineNodesResult) String() string {
	if len(r.Nodes) == 0 {
		return "no timeline nodes"
	}
	var b strings.Builder
	for _, n := range r.Nodes {
		fmt.Fprintf(&b, "%04d-%02d-%02d\t%d photos\n", n.Year, n.Month, n.Day, n.Total)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newPhotosTimelineNodesCmd(a *app) *cobra.Command {
	var storage string
	cmd := &cobra.Command{
		Use:   "nodes",
		Short: "List the timeline's day markers",
		Long:  `Lists the timeline's day markers (POST /v5/photo/picture/timeline/node).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'photos nodes' sends no request")
			}
			st, err := photos.ParseStorageType(storage)
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			nodes, err := photos.TimelineNodes(cmd.Context(), c, st)
			if err != nil {
				return err
			}
			return a.printResult(photosTimelineNodesResult{Nodes: nodes})
		},
	}
	cmd.Flags().StringVar(&storage, "storage", "personal", "library: personal, shared, or all")
	return cmd
}

// photosBrowseResult is the output of "ugreen photos browse".
type photosBrowseResult struct {
	Path    string                `json:"path"`
	Folders []photos.BrowseFolder `json:"folders"`
	Files   []photos.Picture      `json:"files"`
}

func (r photosBrowseResult) String() string {
	path := r.Path
	if path == "" {
		path = "/"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", path)
	for _, f := range r.Folders {
		fmt.Fprintf(&b, "%s/\t%d items\n", f.FolderName, f.ItemCount)
	}
	for _, p := range r.Files {
		fmt.Fprintf(&b, "%d\t%s\t%s\n", p.Key(), p.FileName, formatBytes(p.Size))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newPhotosBrowseCmd(a *app) *cobra.Command {
	var storage string
	var offset, limit int
	cmd := &cobra.Command{
		Use:   "browse [path]",
		Short: "Browse a photo folder's subfolders and pictures",
		Long: `Lists one photo folder's subfolders and pictures (POST
/v5/photo/picture/folder/list). Without a path it lists the storage type's
roots.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'photos browse' sends no request")
			}
			st, err := photos.ParseStorageType(storage)
			if err != nil {
				return err
			}
			path := ""
			if len(args) == 1 {
				path = strings.TrimSpace(args[0])
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			result, err := photos.Browse(cmd.Context(), c, st, path, offset, limit)
			if err != nil {
				return err
			}
			return a.printResult(photosBrowseResult{
				Path: path, Folders: result.Folders, Files: result.Files,
			})
		},
	}
	cmd.Flags().StringVar(&storage, "storage", "personal", "library: personal, shared, or all")
	cmd.Flags().IntVar(&offset, "offset", 0, "page offset")
	cmd.Flags().IntVar(&limit, "limit", 0, "page size (default 500)")
	return cmd
}

// photosTreeResult is the output of "ugreen photos tree".
type photosTreeResult struct {
	Storage string              `json:"storage"`
	Folders []photos.FolderNode `json:"folders"`
}

func (r photosTreeResult) String() string {
	if len(r.Folders) == 0 {
		return fmt.Sprintf("no %s photo folders", r.Storage)
	}
	var b strings.Builder
	for _, f := range r.Folders {
		fmt.Fprintf(&b, "%s\n", f.Path)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newPhotosTreeCmd(a *app) *cobra.Command {
	var storage string
	cmd := &cobra.Command{
		Use:   "tree [path]",
		Short: "List the photo folder tree",
		Long:  `Lists the photo folder tree under one library (POST /v5/photo/picture/folder/tree).`,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'photos tree' sends no request")
			}
			st, err := photos.ParseStorageType(storage)
			if err != nil {
				return err
			}
			path := ""
			if len(args) == 1 {
				path = strings.TrimSpace(args[0])
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			nodes, err := photos.FolderTree(cmd.Context(), c, st, path)
			if err != nil {
				return err
			}
			return a.printResult(photosTreeResult{Storage: st.String(), Folders: nodes})
		},
	}
	cmd.Flags().StringVar(&storage, "storage", "personal", "library: personal, shared, or all")
	return cmd
}

// photosPictureResult is the output of "ugreen photos picture".
type photosPictureResult struct {
	Picture photos.Picture `json:"picture"`
}

func (r photosPictureResult) String() string {
	p := r.Picture
	var b strings.Builder
	fmt.Fprintf(&b, "id: %d\n", p.Key())
	fmt.Fprintf(&b, "name: %s\n", p.FileName)
	fmt.Fprintf(&b, "path: %s\n", p.FilePath)
	fmt.Fprintf(&b, "size: %s\n", formatBytes(p.Size))
	fmt.Fprintf(&b, "dimensions: %dx%d\n", p.Width, p.Height)
	fmt.Fprintf(&b, "uploaded: %s", photosTime(p.UploadTime))
	return b.String()
}

func newPhotosPictureCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "picture <id>",
		Short: "Show one picture",
		Long:  `Fetches one picture by id (GET /v5/photo/picture/info).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'photos picture' sends no request")
			}
			id, err := strconv.Atoi(strings.TrimSpace(args[0]))
			if err != nil || id <= 0 {
				return fmt.Errorf("invalid picture id %q: must be a positive integer", args[0])
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			picture, err := photos.PictureInfo(cmd.Context(), c, id)
			if err != nil {
				return err
			}
			return a.printResult(photosPictureResult{Picture: *picture})
		},
	}
}

// photosAlbumAddResult is the output of "ugreen photos album add".
type photosAlbumAddResult struct {
	AlbumUUID  string `json:"album_uuid"`
	PictureIDs []int  `json:"picture_ids"`
	Added      bool   `json:"added"`
}

func (r photosAlbumAddResult) String() string {
	return fmt.Sprintf("added %d pictures to album %s", len(r.PictureIDs), r.AlbumUUID)
}

func newPhotosAlbumAddCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "add <uuid> <picture-id>...",
		Short: "Add pictures to an album",
		Long:  `Adds one or more pictures to an album (POST /v5/photo/album/item/add).`,
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			uuid := strings.TrimSpace(args[0])
			if uuid == "" {
				return errors.New("album uuid is required")
			}
			ids := make([]int, 0, len(args)-1)
			for _, arg := range args[1:] {
				id, err := strconv.Atoi(strings.TrimSpace(arg))
				if err != nil || id <= 0 {
					return fmt.Errorf("invalid picture id %q: must be a positive integer", arg)
				}
				ids = append(ids, id)
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v5/photo/album/item/add",
					map[string]any{"picture_ids": ids, "album_uuids": []string{uuid}, "folder_ids": []int{}})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := photos.AddToAlbums(cmd.Context(), c, ids, []string{uuid}); err != nil {
				return err
			}
			return a.printResult(photosAlbumAddResult{AlbumUUID: uuid, PictureIDs: ids, Added: true})
		},
	}
}

// photosReindexCancelResult is the output of "ugreen photos reindex --cancel".
type photosReindexCancelResult struct {
	Storage  string `json:"storage"`
	Canceled bool   `json:"canceled"`
}

func (r photosReindexCancelResult) String() string {
	return fmt.Sprintf("canceled the %s photo scan", r.Storage)
}

// cleanPhotosArgs trims positional path arguments and drops empty ones.
func cleanPhotosArgs(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if a = strings.TrimSpace(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}
