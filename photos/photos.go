package photos

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// AppID is the Photos module id, as reported by the desktop module list and
// accepted by the setting/app endpoint. (The SPA's internal id is
// com.ugreen.albummgr.)
const AppID = "com.ugreen.photo"

// AlbumTypeNormal is the album type of a user-created album (the web UI's
// "normal" album; 3 is a baby album).
const AlbumTypeNormal = 1

// StorageType selects the photo library a request operates on. The web UI
// tabs map to Personal and Shared; PersonalAndShared is the combined view.
type StorageType int

const (
	StoragePersonal          StorageType = 1
	StorageShared            StorageType = 2
	StoragePersonalAndShared StorageType = 3
)

// Valid reports whether s is one of the storage types the NAS accepts.
func (s StorageType) Valid() bool { return s >= StoragePersonal && s <= StoragePersonalAndShared }

// String returns the storage type's name, as used by the CLI and MCP tools.
func (s StorageType) String() string {
	switch s {
	case StoragePersonal:
		return "personal"
	case StorageShared:
		return "shared"
	case StoragePersonalAndShared:
		return "all"
	default:
		return fmt.Sprintf("storage_type(%d)", int(s))
	}
}

// ParseStorageType maps a storage type name to its value. The empty string
// means personal, the web UI's default tab.
func ParseStorageType(name string) (StorageType, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "personal":
		return StoragePersonal, nil
	case "shared":
		return StorageShared, nil
	case "all", "personal-and-shared", "personal_and_shared":
		return StoragePersonalAndShared, nil
	default:
		return 0, fmt.Errorf("unknown storage type %q (use personal, shared, or all)", name)
	}
}

// ScanStatus is the folder scan/reindex state reported by the Photos app:
// None 0, WaitingToScan 1, Scanning 2, Completed 3, WaitingToDelete 4,
// Deleting 5.
type ScanStatus int

const (
	ScanNone            ScanStatus = 0
	ScanWaiting         ScanStatus = 1
	ScanScanning        ScanStatus = 2
	ScanCompleted       ScanStatus = 3
	ScanWaitingToDelete ScanStatus = 4
	ScanDeleting        ScanStatus = 5
)

// Busy reports whether the status is non-terminal.
func (s ScanStatus) Busy() bool {
	switch s {
	case ScanWaiting, ScanScanning, ScanWaitingToDelete, ScanDeleting:
		return true
	default:
		return false
	}
}

// String returns the status's name.
func (s ScanStatus) String() string {
	switch s {
	case ScanNone:
		return "none"
	case ScanWaiting:
		return "waiting"
	case ScanScanning:
		return "scanning"
	case ScanCompleted:
		return "completed"
	case ScanWaitingToDelete:
		return "waiting-to-delete"
	case ScanDeleting:
		return "deleting"
	default:
		return fmt.Sprintf("scan_status(%d)", int(s))
	}
}

// SortBy is the timeline's sort key: capture time 0 or upload time 1.
type SortBy int

const (
	SortCaptureTime SortBy = 0
	SortUploadTime  SortBy = 1
)

// SortOrder is the sort direction: descending 0 or ascending 1.
type SortOrder int

const (
	SortDescending SortOrder = 0
	SortAscending  SortOrder = 1
)

// GeneralSettings is the Photos app's general settings (GET
// /v5/photo/setting/general). The flags are the wire's 0/1 switches.
type GeneralSettings struct {
	AllowUserShare    int `json:"allow_user_share"`
	PhotoView         int `json:"photo_view"`
	DupOpt            int `json:"dup_opt"`
	ShowFolderView    int `json:"show_folder_view"`
	ShowPhotoSource   int `json:"show_photo_source"`
	AutoLivePhotoPlay int `json:"auto_live_photo_play"`
	PhotoLocationInfo int `json:"photo_location_info"`
}

// AppInfo is the Photos app's service state (GET /v5/photo/setting/app).
type AppInfo struct {
	Name   string `json:"name"`
	Status int    `json:"status"`
}

// Cover is an album's cover picture, as reported by the album listings.
type Cover struct {
	PictureID   int    `json:"picture_id"`
	RealExtName string `json:"real_ext_name"`
	Sensitivity int    `json:"sensitivity"`
	UploadTime  int64  `json:"upload_time"`
}

// Folder is one folder in the photo library's folder range (GET
// /v5/photo/setting/folder).
type Folder struct {
	ID             int         `json:"id"`
	FolderID       int         `json:"folder_id"`
	FolderPath     string      `json:"folder_path"`
	StorageType    StorageType `json:"storage_type"`
	Perm           int         `json:"perm"`
	ScanStatus     ScanStatus  `json:"scan_status"`
	ScanProgress   int         `json:"scan_progress"`
	SyncStatus     int         `json:"sync_status"`
	SyncProgress   int         `json:"sync_progress"`
	SyncType       int         `json:"sync_type"`
	EncryptStatus  int         `json:"encrypt_status"`
	Absent         bool        `json:"absent"`
	External       bool        `json:"external"`
	ExistSubFolder bool        `json:"exist_sub_folder"`
	Hidden         int         `json:"hidden"`
	Remove         bool        `json:"remove"`
}

// FolderSettings is the photo folder range and its scan/reindex state (GET
// /v5/photo/setting/folder).
type FolderSettings struct {
	DefaultFolderID   int        `json:"default_folder_id"`
	DefaultFolderPath string     `json:"default_folder_path"`
	DefaultID         int        `json:"default_id"`
	Folders           []Folder   `json:"folders"`
	MaxFolderCount    int        `json:"max_folder_cnt"`
	ReindexStatus     ScanStatus `json:"reindex_status"`
	ReindexProgress   int        `json:"reindex_progress"`
	SyncStatus        int        `json:"sync_status"`
	SyncProgress      int        `json:"sync_progress"`
	SyncType          int        `json:"sync_type"`
}

// FolderRangeStatus is the folder-range readiness of both libraries (GET
// /v5/photo/setting/folder/status).
type FolderRangeStatus struct {
	PersonalFolderStatus int `json:"personal_folder_status"`
	SharedFolderStatus   int `json:"shared_folder_status"`
}

// FolderAddResult is the response of adding paths to the photo folder range.
// MergedList names paths that were already covered by a parent folder.
type FolderAddResult struct {
	MergedList []string `json:"merged_list"`
	ErrorInfo  any      `json:"error_info"`
}

// FolderNode is one entry of the photo folder tree (POST
// /v5/photo/picture/folder/tree).
type FolderNode struct {
	FolderID   int    `json:"folder_id"`
	FolderName string `json:"folder_name"`
	Path       string `json:"path"`
	HasSubdir  bool   `json:"has_subdir"`
}

// BrowseFolder is a folder entry in the web UI's folder browser.
type BrowseFolder struct {
	FolderID    int         `json:"folder_id"`
	FolderName  string      `json:"folder_name"`
	Path        string      `json:"path"`
	HasSubdir   bool        `json:"has_subdir"`
	StorageType StorageType `json:"storage_type"`
	Perm        int         `json:"perm"`
	ItemCount   int         `json:"item_count"`
	Covers      []Cover     `json:"covers"`
}

// BrowseResult is one folder's contents (POST
// /v5/photo/picture/folder/list).
type BrowseResult struct {
	CurrentFolder struct {
		FolderID int `json:"folder_id"`
		Perm     int `json:"perm"`
	} `json:"current_folder"`
	Folders []BrowseFolder `json:"folders"`
	Files   []Picture      `json:"files"`
}

// Picture is one photo (or video) in the library. The timeline, folder
// browser, album listing, and picture info all answer this shape; the
// fields the endpoint omits default.
type Picture struct {
	ID              int    `json:"id"`
	PictureID       int    `json:"picture_id"`
	FileName        string `json:"file_name"`
	FilePath        string `json:"file_path"`
	Size            int64  `json:"size"`
	Width           int    `json:"width"`
	Height          int    `json:"height"`
	CreateTimeUTC   int64  `json:"create_time_utc"`
	UploadTime      int64  `json:"upload_time"`
	RealExtName     string `json:"real_ext_name"`
	Duration        string `json:"duration"`
	ShowType        int    `json:"show_type"`
	Sensitivity     int    `json:"sensitivity"`
	Perm            int    `json:"perm"`
	FolderID        int    `json:"folder_id"`
	AlbumUUID       string `json:"album_uuid"`
	AlbumType       int    `json:"album_type"`
	SourceAlbumUUID string `json:"source_album_uuid"`
	SourceAlbumType int    `json:"source_album_type"`
}

// Key returns the picture's id, preferring picture_id and falling back to
// id. It is the id the single-picture endpoints take.
func (p Picture) Key() int {
	if p.PictureID != 0 {
		return p.PictureID
	}
	return p.ID
}

// PictureList is a page of pictures: the timeline, album, or folder listing.
type PictureList struct {
	Pictures []Picture `json:"list"`
	Total    int       `json:"total"`
}

// TimelineNode is one day/month/year marker of the timeline (POST
// /v5/photo/picture/timeline/node).
type TimelineNode struct {
	Year  int `json:"year"`
	Month int `json:"month"`
	Day   int `json:"day"`
	Total int `json:"total"`
}

// AlbumInfo is one album. The list and info endpoints answer the same core
// shape; Total and FolderInfo appear in listings.
type AlbumInfo struct {
	AlbumUUID   string     `json:"album_uuid"`
	AlbumName   string     `json:"album_name"`
	AlbumType   int        `json:"album_type"`
	AlbumPerm   int        `json:"album_perm"`
	Cover       Cover      `json:"cover"`
	UID         int        `json:"uid"`
	Total       int        `json:"total"`
	ShareStatus int        `json:"share_status"`
	ScanStatus  ScanStatus `json:"scan_status"`
	CreateTime  int64      `json:"create_time"`
	UpdateTime  int64      `json:"update_time"`
	FolderInfo  struct {
		FolderID int    `json:"folder_id"`
		Path     string `json:"path"`
	} `json:"folder_info"`
}

// AlbumList is the album listing (POST /v5/photo/album/list).
type AlbumList struct {
	Albums          []AlbumInfo `json:"result"`
	Total           int         `json:"total"`
	ExistAlbumTypes []int       `json:"exist_album_types"`
}

// AlbumCreate is the response of creating an album: its new uuid.
type AlbumCreate struct {
	AlbumUUID  string   `json:"album_uuid"`
	MergedList []string `json:"merged_list"`
}

// TimelineOptions configures the library timeline listing.
type TimelineOptions struct {
	Offset    int
	Limit     int
	SortBy    SortBy
	SortOrder SortOrder
	Storage   StorageType
}

// AlbumOptions configures the album listing.
type AlbumOptions struct {
	Offset  int
	Limit   int
	Storage StorageType
}

// TimelineLimit is the page size the web UI requests for the library
// timeline.
const TimelineLimit = 1000

// page validates a list page's offset and applies the endpoint's default
// limit when the caller did not choose one.
func page(offset, limit, defaultLimit int) (int, int, error) {
	if offset < 0 {
		return 0, 0, &validate.Error{Fields: []validate.FieldError{
			{Field: "offset", Msg: "must not be negative"},
		}}
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	return offset, limit, nil
}

// validateStorage checks the storage type before sending a request.
func validateStorage(s StorageType) error {
	if !s.Valid() {
		return &validate.Error{Fields: []validate.FieldError{
			{Field: "storage_type", Msg: "must be 1 (personal), 2 (shared), or 3 (all)"},
		}}
	}
	return nil
}

// General fetches the Photos app's general settings.
func General(ctx context.Context, c *client.Client) (*GeneralSettings, error) {
	var out GeneralSettings
	if err := c.Get(ctx, "/v5/photo/setting/general", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AppStatus fetches the service state of one Photos-related app. The id is
// required: the Photos app is "com.ugreen.photo" (the web UI also queries
// companion apps such as "com.ugreen.aiconsole").
func AppStatus(ctx context.Context, c *client.Client, appID string) (*AppInfo, error) {
	appID = strings.TrimSpace(appID)
	var v validate.Validator
	v.Required("id", appID)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out AppInfo
	query := url.Values{"id": {appID}}
	if err := c.Get(ctx, "/v5/photo/setting/app", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// FolderStatus fetches both libraries' folder-range readiness.
func FolderStatus(ctx context.Context, c *client.Client) (*FolderRangeStatus, error) {
	var out FolderRangeStatus
	if err := c.Get(ctx, "/v5/photo/setting/folder/status", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Folders fetches the configured photo folder range and its scan/reindex
// state for one storage type.
func Folders(ctx context.Context, c *client.Client, storage StorageType) (*FolderSettings, error) {
	if err := validateStorage(storage); err != nil {
		return nil, err
	}
	var out FolderSettings
	query := url.Values{"storage_type": {strconv.Itoa(int(storage))}}
	if err := c.Get(ctx, "/v5/photo/setting/folder", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddFolders adds paths to the photo folder range. The NAS silently drops
// paths already covered by a parent folder and reports them in MergedList.
func AddFolders(ctx context.Context, c *client.Client, storage StorageType, paths []string) (*FolderAddResult, error) {
	if err := validateStorage(storage); err != nil {
		return nil, err
	}
	cleaned, err := cleanPaths(paths)
	if err != nil {
		return nil, err
	}
	var out FolderAddResult
	body := folderPathsBody(storage, cleaned)
	if err := c.Post(ctx, "/v5/photo/setting/folder/add", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RemoveFolders removes paths from the photo folder range.
func RemoveFolders(ctx context.Context, c *client.Client, storage StorageType, paths []string) error {
	if err := validateStorage(storage); err != nil {
		return err
	}
	cleaned, err := cleanPaths(paths)
	if err != nil {
		return err
	}
	return c.Post(ctx, "/v5/photo/setting/folder/del", folderPathsBody(storage, cleaned), nil)
}

// SetDefaultFolder makes one folder the library's default destination.
func SetDefaultFolder(ctx context.Context, c *client.Client, path string) error {
	var v validate.Validator
	v.Required("folder_path", path)
	if err := v.Err(); err != nil {
		return err
	}
	body := map[string]any{"folder_path": strings.TrimSpace(path)}
	return c.Post(ctx, "/v5/photo/setting/folder/default", body, nil)
}

// cleanPaths trims the paths and rejects an empty list.
func cleanPaths(paths []string) ([]string, error) {
	cleaned := cleanStrings(paths)
	if len(cleaned) == 0 {
		return nil, &validate.Error{Fields: []validate.FieldError{
			{Field: "folder_paths", Msg: "must contain at least one path"},
		}}
	}
	return cleaned, nil
}

// cleanStrings trims the values and drops the empty ones.
func cleanStrings(values []string) []string {
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			cleaned = append(cleaned, value)
		}
	}
	return cleaned
}

// folderPathsBody builds the folder-range write body shared by add and del.
func folderPathsBody(storage StorageType, paths []string) map[string]any {
	return map[string]any{"storage_type": int(storage), "folder_paths": paths}
}

// FolderTree fetches the folder tree under one storage type. An empty path
// lists the roots; a non-empty one lists that folder's children.
func FolderTree(ctx context.Context, c *client.Client, storage StorageType, path string) ([]FolderNode, error) {
	if err := validateStorage(storage); err != nil {
		return nil, err
	}
	body := map[string]any{
		"offset":       0,
		"limit":        2000,
		"storage_type": int(storage),
	}
	if p := strings.TrimSpace(path); p != "" {
		body["path"] = p
	}
	var out struct {
		Folders []FolderNode `json:"folders"`
	}
	if err := c.Post(ctx, "/v5/photo/picture/folder/tree", body, &out); err != nil {
		return nil, err
	}
	return out.Folders, nil
}

// Browse lists one folder's subfolders and pictures (POST
// /v5/photo/picture/folder/list). An empty path lists the storage type's
// roots. limit defaults to 500; offset and the type options are fixed at the
// web UI's defaults.
func Browse(ctx context.Context, c *client.Client, storage StorageType, path string, offset, limit int) (*BrowseResult, error) {
	if err := validateStorage(storage); err != nil {
		return nil, err
	}
	offset, limit, err := page(offset, limit, 500)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"path":            strings.TrimSpace(path),
		"offset":          offset,
		"limit":           limit,
		"hide_file":       0,
		"hide_folder":     0,
		"storage_type":    int(storage),
		"sort_by":         int(SortCaptureTime),
		"sort_order":      int(SortDescending),
		"type_option":     allPhotosTypeOption(),
		"range_option":    rangeOption(storage),
		"advanced_option": emptyAdvancedOption(),
	}
	var out BrowseResult
	if err := c.Post(ctx, "/v5/photo/picture/folder/list", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Timeline fetches a page of the library timeline.
func Timeline(ctx context.Context, c *client.Client, opts TimelineOptions) (*PictureList, error) {
	if err := validateStorage(opts.Storage); err != nil {
		return nil, err
	}
	if opts.SortBy != SortCaptureTime && opts.SortBy != SortUploadTime {
		return nil, &validate.Error{Fields: []validate.FieldError{
			{Field: "sort_by", Msg: "must be 0 (capture time) or 1 (upload time)"},
		}}
	}
	if opts.SortOrder != SortDescending && opts.SortOrder != SortAscending {
		return nil, &validate.Error{Fields: []validate.FieldError{
			{Field: "sort_order", Msg: "must be 0 (descending) or 1 (ascending)"},
		}}
	}
	offset, limit, err := page(opts.Offset, opts.Limit, TimelineLimit)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"limit":           limit,
		"offset":          offset,
		"sort_by":         int(opts.SortBy),
		"sort_order":      int(opts.SortOrder),
		"type_option":     allPhotosTypeOption(),
		"range_option":    rangeOption(opts.Storage),
		"advanced_option": emptyAdvancedOption(),
		"total":           1,
	}
	var out PictureList
	if err := c.Post(ctx, "/v5/photo/picture/timeline/list", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TimelineNodes fetches the timeline's day/month/year markers.
func TimelineNodes(ctx context.Context, c *client.Client, storage StorageType) ([]TimelineNode, error) {
	if err := validateStorage(storage); err != nil {
		return nil, err
	}
	body := map[string]any{
		"type_option":     allPhotosTypeOption(),
		"range_option":    rangeOption(storage),
		"advanced_option": emptyAdvancedOption(),
		"level":           0,
	}
	var out struct {
		List []TimelineNode `json:"list"`
	}
	if err := c.Post(ctx, "/v5/photo/picture/timeline/node", body, &out); err != nil {
		return nil, err
	}
	return out.List, nil
}

// PictureInfo fetches one picture by its id.
func PictureInfo(ctx context.Context, c *client.Client, id int) (*Picture, error) {
	if id <= 0 {
		return nil, &validate.Error{Fields: []validate.FieldError{
			{Field: "id", Msg: "must be a positive integer"},
		}}
	}
	var out Picture
	query := url.Values{"id": {strconv.Itoa(id)}}
	if err := c.Get(ctx, "/v5/photo/picture/info", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Albums lists the albums of one storage type.
func Albums(ctx context.Context, c *client.Client, opts AlbumOptions) (*AlbumList, error) {
	if err := validateStorage(opts.Storage); err != nil {
		return nil, err
	}
	offset, limit, err := page(opts.Offset, opts.Limit, 100)
	if err != nil {
		return nil, err
	}
	body := map[string]any{
		"offset":       offset,
		"limit":        limit,
		"storage_type": int(opts.Storage),
	}
	var out AlbumList
	if err := c.Post(ctx, "/v5/photo/album/list", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Album fetches one album by uuid.
func Album(ctx context.Context, c *client.Client, uuid string) (*AlbumInfo, error) {
	uuid = strings.TrimSpace(uuid)
	var v validate.Validator
	v.Required("album_uuid", uuid)
	if err := v.Err(); err != nil {
		return nil, err
	}
	query := url.Values{
		"album_uuid":        {uuid},
		"get_type":          {"0"},
		"get_provider_list": {"1"},
	}
	var out AlbumInfo
	if err := c.Get(ctx, "/v5/photo/album/info", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateAlbum creates a normal album and returns its uuid.
func CreateAlbum(ctx context.Context, c *client.Client, name string) (*AlbumCreate, error) {
	name = strings.TrimSpace(name)
	var v validate.Validator
	v.Required("album_name", name)
	if err := v.Err(); err != nil {
		return nil, err
	}
	body := map[string]any{
		"album_type": AlbumTypeNormal,
		"album_name": name,
	}
	var out AlbumCreate
	if err := c.Post(ctx, "/v5/photo/album/create", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RenameAlbum renames an album.
func RenameAlbum(ctx context.Context, c *client.Client, uuid, name string) error {
	uuid = strings.TrimSpace(uuid)
	name = strings.TrimSpace(name)
	var v validate.Validator
	v.Required("album_uuid", uuid)
	v.Required("album_name", name)
	if err := v.Err(); err != nil {
		return err
	}
	body := map[string]any{"album_uuid": uuid, "album_name": name}
	return c.Post(ctx, "/v5/photo/album/rename", body, nil)
}

// DeleteAlbums deletes albums by uuid. The albums are removed; their pictures
// stay in the library.
func DeleteAlbums(ctx context.Context, c *client.Client, uuids []string) error {
	cleaned := cleanStrings(uuids)
	if len(cleaned) == 0 {
		return &validate.Error{Fields: []validate.FieldError{
			{Field: "album_uuids", Msg: "must contain at least one album uuid"},
		}}
	}
	body := map[string]any{"album_uuids": cleaned}
	return c.Post(ctx, "/v5/photo/album/delete", body, nil)
}

// AlbumPictures fetches a page of one album's pictures.
func AlbumPictures(ctx context.Context, c *client.Client, uuid string, offset, limit int) (*PictureList, error) {
	uuid = strings.TrimSpace(uuid)
	var v validate.Validator
	v.Required("album_uuid", uuid)
	if err := v.Err(); err != nil {
		return nil, err
	}
	offset, limit, err := page(offset, limit, 100)
	if err != nil {
		return nil, err
	}
	album, err := Album(ctx, c, uuid)
	if err != nil {
		return nil, err
	}
	albumType := album.AlbumType
	if albumType == 0 {
		albumType = AlbumTypeNormal
	}
	body := map[string]any{
		"album_uuid":      uuid,
		"album_type":      albumType,
		"limit":           limit,
		"offset":          offset,
		"sort_by":         int(SortCaptureTime),
		"sort_order":      int(SortDescending),
		"type_option":     allPhotosTypeOption(),
		"provider_option": map[string]any{},
		"total":           1,
	}
	var out PictureList
	if err := c.Post(ctx, "/v5/photo/album/picture/list", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AddToAlbums adds pictures to one or more albums (POST
// /v5/photo/album/item/add). The NAS reports partial permission failures in
// the envelope; callers see those as typed client errors.
func AddToAlbums(ctx context.Context, c *client.Client, pictureIDs []int, albumUUIDs []string) error {
	if len(pictureIDs) == 0 {
		return &validate.Error{Fields: []validate.FieldError{
			{Field: "picture_ids", Msg: "must contain at least one picture id"},
		}}
	}
	for _, id := range pictureIDs {
		if id <= 0 {
			return &validate.Error{Fields: []validate.FieldError{
				{Field: "picture_ids", Msg: "must contain positive picture ids"},
			}}
		}
	}
	cleaned := cleanStrings(albumUUIDs)
	if len(cleaned) == 0 {
		return &validate.Error{Fields: []validate.FieldError{
			{Field: "album_uuids", Msg: "must contain at least one album uuid"},
		}}
	}
	body := map[string]any{"picture_ids": pictureIDs, "album_uuids": cleaned, "folder_ids": []int{}}
	return c.Post(ctx, "/v5/photo/album/item/add", body, nil)
}

// Reindex starts the Photos app's thumbnail-regeneration RPC (POST
// /v5/photo/setting/folder/reindex with reindex: true). The NAS answers an
// empty data body and scans asynchronously; Reindex returns a task handle
// whose Wait polls the folder settings' reindex_status/reindex_progress until
// the scan completes. CLI and MCP callers block on Wait; SDK callers can poll
// Status instead.
func Reindex(ctx context.Context, c *client.Client, storage StorageType, opts ...client.TaskOption) (*client.Task, error) {
	if err := validateStorage(storage); err != nil {
		return nil, err
	}
	// Snapshot the current scan state first: a terminal status left over from
	// an earlier scan must not be mistaken for this one completing. When the
	// baseline read fails, the settle window below still applies.
	baseline, baselineErr := Folders(ctx, c, storage)
	body := map[string]any{"storage_type": int(storage), "reindex": true}
	if err := c.Post(ctx, "/v5/photo/setting/folder/reindex", body, nil); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("photos-reindex-%d", int(storage))
	var (
		mu            sync.Mutex
		terminalReads int
		started       bool
	)
	return client.NewTaskFunc(c, id, func(ctx context.Context) (client.TaskStatus, error) {
		settings, err := Folders(ctx, c, storage)
		if err != nil {
			return client.TaskStatus{}, err
		}
		st := client.TaskStatus{ID: id, Status: client.TaskRunning, Progress: settings.ReindexProgress}
		busy := settings.ReindexStatus.Busy()
		for _, f := range settings.Folders {
			if f.ScanStatus.Busy() {
				busy = true
				if f.ScanProgress > st.Progress {
					st.Progress = f.ScanProgress
				}
			}
		}
		mu.Lock()
		defer mu.Unlock()
		if busy {
			started = true
			terminalReads = 0
			return st, nil
		}
		changed := baselineErr == nil &&
			(settings.ReindexStatus != baseline.ReindexStatus ||
				settings.ReindexProgress != baseline.ReindexProgress)
		if started || changed {
			return successStatus(st)
		}
		// The scan's registration can trail the RPC, so a terminal read that
		// matches the pre-RPC baseline waits for a short settle window. This is
		// also the no-op case (nothing to scan), where the status never moves.
		terminalReads++
		if terminalReads < 3 {
			return st, nil
		}
		return successStatus(st)
	}, opts...), nil
}

// successStatus marks a reindex task complete with full progress.
func successStatus(st client.TaskStatus) (client.TaskStatus, error) {
	st.Status = client.TaskSuccess
	if st.Progress < 100 {
		st.Progress = 100
	}
	return st, nil
}

// CancelReindex asks the NAS to cancel an in-flight reindex.
func CancelReindex(ctx context.Context, c *client.Client, storage StorageType) error {
	if err := validateStorage(storage); err != nil {
		return err
	}
	body := map[string]any{"storage_type": int(storage), "reindex": false}
	return c.Post(ctx, "/v5/photo/setting/folder/reindex", body, nil)
}

// allPhotosTypeOption is the web UI's default type filter: every photo kind.
func allPhotosTypeOption() map[string]int {
	return map[string]int{"all": 1, "image": 0, "video": 0, "gif": 0, "live": 0}
}

// personalRangeOption is the combined personal-and-shared range filter the
// library timeline uses by default.
func personalRangeOption() map[string]int {
	return map[string]int{
		"personal": 1, "share": 1,
		"share_manage": 0, "share_download": 0, "share_view_only": 0,
	}
}

// rangeOption maps a storage type to the timeline's range filter. The
// personal-and-shared view enables both sources.
func rangeOption(storage StorageType) map[string]int {
	opt := personalRangeOption()
	switch storage {
	case StoragePersonal:
		opt["share"] = 0
	case StorageShared:
		opt["personal"] = 0
	}
	return opt
}

// emptyAdvancedOption is the web UI's empty advanced filter.
func emptyAdvancedOption() map[string][]string {
	return map[string][]string{
		"aperture": {}, "camera": {}, "lens": {},
		"focal": {}, "exposure": {}, "iso": {},
	}
}
