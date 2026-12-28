// Package theater is the resource package for the Theater app (the UGOS Pro
// media library) domain of the UGOS Pro API: browse and manage media
// libraries, collections, recently played and updated videos, the app's
// preferences and metadata data sources, and start a library scan. See
// docs/api.md for the endpoint inventory and docs/domains/theater.md for the
// per-domain documentation.
//
// The Theater app is optional; when it is not installed its endpoints answer
// 404. The wire contract was captured from UGOS Pro 1.17.0.0095 (Theater
// 1.17.0.0028) by reading the app's web bundle and probing the live NAS.
package theater

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// AppID is the Theater module id ("Theater" in the App Center).
const AppID = "com.ugreen.videomgr"

// SupportedVersion is the Theater app version the wire contract was captured
// from.
const SupportedVersion = "1.17.0.0028"

// AppName is the app_name the web UI sends with the preference endpoints.
const AppName = "web"

// Scan state of a media library. The web UI treats 0 and 4 as idle/finished,
// 3 as scanning, 5 as optimizing the scan result, and -1 as the local
// "starting" state it shows before the server reports.
type ScanStatus int

const (
	ScanStarting   ScanStatus = -1
	ScanIdle       ScanStatus = 0
	ScanScanning   ScanStatus = 3
	ScanFinished   ScanStatus = 4
	ScanOptimizing ScanStatus = 5
)

// Busy reports whether the scan is still running.
func (s ScanStatus) Busy() bool {
	switch s {
	case ScanIdle, ScanFinished:
		return false
	default:
		return true
	}
}

// String returns the scan state's name.
func (s ScanStatus) String() string {
	switch s {
	case ScanStarting:
		return "starting"
	case ScanIdle:
		return "idle"
	case ScanScanning:
		return "scanning"
	case ScanFinished:
		return "finished"
	case ScanOptimizing:
		return "optimizing"
	default:
		return fmt.Sprintf("scan_status(%d)", int(s))
	}
}

// ScanType selects what a scan does: add new files, add files not yet seen,
// or rebuild the whole library. It is the web UI's three scan actions.
type ScanType int

const (
	ScanAdd        ScanType = 1
	ScanAdditional ScanType = 2
	ScanOverride   ScanType = 3
)

// String returns the scan type's name.
func (s ScanType) String() string {
	switch s {
	case ScanAdd:
		return "add"
	case ScanAdditional:
		return "additional"
	case ScanOverride:
		return "override"
	default:
		return fmt.Sprintf("scan_type(%d)", int(s))
	}
}

// MetadataScraper toggles one metadata provider of a media library (1 and 2
// are the captured providers).
type MetadataScraper struct {
	ID      int  `json:"metadata_scraper_id"`
	Enabled bool `json:"enable"`
}

// LibraryPermission grants one user access to a media library.
type LibraryPermission struct {
	UID       int  `json:"uid"`
	CanView   bool `json:"can_view"`
	CanManage bool `json:"can_manage"`
}

// User is a NAS user that can be given access to a media library.
type User struct {
	UID      int    `json:"uid"`
	Username string `json:"username"`
	HeadPic  string `json:"head_pic"`
	IsAdmin  bool   `json:"is_admin"`
	IsActive bool   `json:"is_active"`
}

// UserPermission is one user's access to one media library (GET
// /v1/video/user_manage/get and the permission list of the library detail).
type UserPermission struct {
	UID          int  `json:"uid"`
	LibraryID    int  `json:"media_lib_set_id"`
	CanView      bool `json:"can_view"`
	CanManage    bool `json:"can_manage"`
	PermissionID int  `json:"user_media_lib_permission_id"`
}

// MediaLibrary is one media library as the listing reports it.
type MediaLibrary struct {
	ID                   int               `json:"media_lib_set_id"`
	Name                 string            `json:"media_name"`
	Language             string            `json:"language"`
	Folders              []string          `json:"media_lib_folder_arr"`
	MountShowPathMap     string            `json:"mnt_show_path_map"`
	MetadataScrapers     []MetadataScraper `json:"metadata_scraper_struct_arr"`
	ReadLocalInfoFirst   bool              `json:"read_local_info_first"`
	NFOSaveToLocal       bool              `json:"nfo_info_save_to_local"`
	AutoAddToCollection  bool              `json:"auto_add_to_collection"`
	PicResSaveToMediaDir bool              `json:"pic_res_save_to_media_dir"`
	FilterSwitch         bool              `json:"filter_switch"`
	FilterSize           int               `json:"filter_size"`
	TVVisible            bool              `json:"tv_visible"`
	ScanStatus           ScanStatus        `json:"scan_status"`
	ScannedFiles         int               `json:"scanned_files"`
	SuccessFiles         int               `json:"success_files"`
	TotalFiles           int               `json:"total_files"`
	ContentNum           int               `json:"media_lib_content_num"`
	Progress             int               `json:"progress"`
	OrderSN              int               `json:"order_sn"`
	UID                  int               `json:"uid"`
	CanManage            bool              `json:"can_manage"`
	CanView              bool              `json:"can_view"`
	CustomCover          string            `json:"custom_cover"`
	ScanNotUseAI         bool              `json:"scan_not_use_ai"`
	TVRuleID             int               `json:"tv_rule_id"`
	Users                []User            `json:"user_info_arr"`
	Permissions          []UserPermission  `json:"user_media_lib_permission_arr"`
}

// MediaLibraryList is the data of GET /v1/video/media_lib/get_all.
type MediaLibraryList struct {
	Libraries       []MediaLibrary `json:"media_lib_set_arr"`
	DoubanRecognize bool           `json:"douban_recognize"`
}

// MediaLibraryDetail is the data of GET /v1/video/media_lib/get: the
// library, the display-path map, and its per-user permissions.
type MediaLibraryDetail struct {
	Library     MediaLibrary      `json:"media_lib_set"`
	FolderMaps  map[string]string `json:"media_lib_folder_maps"`
	Permissions []UserPermission  `json:"user_media_lib_permission_arr"`
}

// LibraryCreateRequest is the body of a media-library create or modify. The
// web UI sends the whole library, so Modify uses the same shape with ID set.
type LibraryCreateRequest struct {
	ID                   int
	Name                 string
	Language             string
	Folders              []string
	ShowPaths            map[string]string
	MetadataScrapers     []MetadataScraper
	ReadLocalInfoFirst   bool
	NFOSaveToLocal       bool
	AutoAddToCollection  bool
	PicResSaveToMediaDir bool
	FilterSwitch         bool
	FilterSize           int
	TVVisible            bool
	CustomCover          string
	ScanNotUseAI         bool
	TVRuleID             int
	Permissions          []LibraryPermission
}

// LibraryWriteResult is the data of a library create or modify: the library id
// and the paths UGOS refused.
type LibraryWriteResult struct {
	ID           int      `json:"media_lib_set_id"`
	InvalidPaths []string `json:"invalid_paths"`
}

// ScanStatusEntry is one library's live scan state.
type ScanStatusEntry struct {
	ID                   int        `json:"media_lib_set_id"`
	Name                 string     `json:"media_name"`
	Status               ScanStatus `json:"scan_status"`
	ScannedFiles         int        `json:"scanned_files"`
	SuccessFiles         int        `json:"success_files"`
	TotalFiles           int        `json:"total_files"`
	VideoCount           int        `json:"video_count"`
	VideoScrapedCount    int        `json:"video_scraped_count"`
	StandaloneVideoCount int        `json:"standalone_video_count"`
	CanView              bool       `json:"could_view"`
	CustomCover          string     `json:"custom_cover"`
}

// CardPreferences is the card display settings.
type CardPreferences struct {
	DisplayRating     int `json:"display_rating"`
	DisplayResolution int `json:"display_resolution"`
}

// HomepagePreferences is the home-page configuration.
type HomepagePreferences struct {
	Module            []map[string]any     `json:"module"`
	Recommend         RecommendPreferences `json:"recommend"`
	RecommendViewable int                  `json:"recommend_viewable"`
}

// RecommendPreferences is the home-page recommendation settings.
type RecommendPreferences struct {
	RecommendMediaLibs []int `json:"recommend_media_libs"`
	RecommendSetting   int   `json:"recommend_setting"`
}

// MenuPreferences is the left menu configuration.
type MenuPreferences struct {
	Class    []map[string]any `json:"class"`
	MediaLib []map[string]any `json:"media_lib"`
	Module   []map[string]any `json:"module"`
}

// Settings is the data of GET /v1/video/preferences/all.
type Settings struct {
	Card     CardPreferences     `json:"card"`
	Homepage HomepagePreferences `json:"homepage"`
	Menu     MenuPreferences     `json:"menu"`
}

// VideoConfig is the app-level video configuration.
type VideoConfig struct {
	ID              int    `json:"video_config_id"`
	CreateTime      int64  `json:"create_time"`
	DoubanRecognize bool   `json:"douban_recognize"`
	GuideInit       bool   `json:"guide_init"`
	TVPassword      string `json:"tv_password"`
}

// DataSource is the data of GET /v1/video/data_source/get_config.
type DataSource struct {
	DeviceCountry string      `json:"device_country"`
	DeviceRegion  string      `json:"device_region"`
	VideoConfig   VideoConfig `json:"video_config"`
}

// TMDBConfig is the configured TMDB API secret (GET
// /v1/video/data_source/tmdb/get).
type TMDBConfig struct {
	APISecretKey string `json:"api_secret_key"`
}

// tmdbEnvelope is the wire wrapper of the TMDB settings.
type tmdbEnvelope struct {
	Set TMDBConfig `json:"tmdb_set"`
}

// HostConfig is the metadata host override (GET
// /v1/video/data_source/get_host).
type HostConfig struct {
	Host string `json:"host"`
}

// SkipperState is the intro-skipper analysis status (GET
// /v1/video/skipper/status).
type SkipperState struct {
	Status            int            `json:"status"`
	Progress          int            `json:"progress"`
	LastAnalysisTime  int64          `json:"last_analysis_time"`
	AnalysisVideoInfo map[string]any `json:"analysis_video_info"`
	ProcessDetail     map[string]any `json:"process_detail"`
}

// Video is one movie or TV episode in a library, collection, or history.
type Video struct {
	ID           int      `json:"ug_video_info_id"`
	CategoryID   int      `json:"category_id"`
	LibraryID    int      `json:"media_lib_set_id"`
	Name         string   `json:"name"`
	VideoType    int      `json:"video_type"`
	PosterPath   string   `json:"poster_path"`
	BackdropPath string   `json:"backdrop_path"`
	Year         int      `json:"year"`
	ReleaseDate  string   `json:"release_date"`
	Introduction string   `json:"introduction"`
	FilePaths    []string `json:"file_paths"`
	IsFavorite   bool     `json:"is_favorites"`
	LocalCount   int      `json:"local_count"`
	Episode      int      `json:"episode"`
	Season       int      `json:"season"`
	CollectionID int      `json:"collection_id"`
}

// VideoList is a page of videos from /v1/video/all, recently played, recently
// updated, or a collection.
type VideoList struct {
	Videos     []Video `json:"video_arr"`
	Total      int     `json:"total_num"`
	IsLastPage bool    `json:"is_last_page"`
	IsNull     bool    `json:"is_null"`
}

// VideoOptions configures the library video listing (GET /v1/video/all).
type VideoOptions struct {
	LibraryID      int
	Page           int
	PageSize       int
	SortType       int
	OrderType      int
	VideoType      int
	Classification int
	Clarity        int
}

// Collection is one collection (a hand-made group of videos).
type Collection struct {
	ID         int    `json:"collection_id"`
	Name       string `json:"name"`
	ContentNum int    `json:"content_num"`
	StillPath  string `json:"still_path"`
	LibraryID  int    `json:"media_lib_set_id"`
	Removed    bool   `json:"collection_removed"`
}

// CollectionList is a page of collections.
type CollectionList struct {
	Collections []Collection `json:"collection_arr"`
	Total       int          `json:"total_num"`
	IsLastPage  bool         `json:"is_last_page"`
}

// CollectionPage is the paged collection list from getCollectionList.
type CollectionPage struct {
	Collections []Collection `json:"collection_list"`
	Total       int          `json:"total"`
	Page        int          `json:"page"`
}

// SearchCollections is the collection part of a search result.
type SearchCollections struct {
	Collections []Collection `json:"collection_arr"`
	Total       int          `json:"total_num"`
	IsLastPage  bool         `json:"is_last_page"`
}

// SearchResult is the data of GET /v1/video/search.
type SearchResult struct {
	Collections SearchCollections `json:"collection_list"`
	Movies      VideoList         `json:"movies_list"`
	TV          VideoList         `json:"tv_list"`
}

// pageDefaults applies the web UI's list defaults.
func pageArgs(page, size, defaultSize int) (int, int, error) {
	if page < 0 {
		return 0, 0, &validate.Error{Fields: []validate.FieldError{{Field: "page", Msg: "must not be negative"}}}
	}
	if page == 0 {
		page = 1
	}
	if size <= 0 {
		size = defaultSize
	}
	return page, size, nil
}

// idError returns the typed validation error for a non-positive id, or nil.
func idError(field string, id int) error {
	if id > 0 {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{{Field: field, Msg: "must be a positive integer"}}}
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

// Libraries lists the media libraries the signed-in user can see.
func Libraries(ctx context.Context, c *client.Client) ([]MediaLibrary, error) {
	var out MediaLibraryList
	query := url.Values{
		"mediaLib_get_all_req_type": {"1"},
		"language":                  {"en-US"},
	}
	if err := c.Get(ctx, "/v1/video/media_lib/get_all", query, &out); err != nil {
		return nil, err
	}
	return out.Libraries, nil
}

// Library fetches one media library and its permissions.
func Library(ctx context.Context, c *client.Client, id int) (*MediaLibraryDetail, error) {
	if err := idError("media_lib_set_id", id); err != nil {
		return nil, err
	}
	var out MediaLibraryDetail
	query := url.Values{"media_lib_set_id": {strconv.Itoa(id)}}
	if err := c.Get(ctx, "/v1/video/media_lib/get", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// libraryBody builds the nested media_lib_set body shared by create and
// modify.
func libraryBody(req LibraryCreateRequest) map[string]any {
	show := req.ShowPaths
	if show == nil {
		show = map[string]string{}
	}
	showJSON := "{}"
	if encoded, err := json.Marshal(show); err == nil {
		showJSON = string(encoded)
	}
	scrapers := req.MetadataScrapers
	if scrapers == nil {
		scrapers = []MetadataScraper{}
	}
	set := map[string]any{
		"media_name":                  strings.TrimSpace(req.Name),
		"language":                    req.Language,
		"media_lib_folder_arr":        cleanStrings(req.Folders),
		"mnt_show_path_map":           showJSON,
		"metadata_scraper_struct_arr": scrapers,
		"read_local_info_first":       req.ReadLocalInfoFirst,
		"nfo_info_save_to_local":      req.NFOSaveToLocal,
		"auto_add_to_collection":      req.AutoAddToCollection,
		"pic_res_save_to_media_dir":   req.PicResSaveToMediaDir,
		"filter_switch":               req.FilterSwitch,
		"filter_size":                 req.FilterSize,
		"tv_visible":                  req.TVVisible,
		"custom_cover":                req.CustomCover,
		"scan_not_use_ai":             req.ScanNotUseAI,
		"tv_rule_id":                  req.TVRuleID,
	}
	if req.ID > 0 {
		set["media_lib_set_id"] = req.ID
	}
	if req.Permissions != nil {
		perms := make([]map[string]any, 0, len(req.Permissions))
		for _, p := range req.Permissions {
			perms = append(perms, map[string]any{"uid": p.UID, "can_view": p.CanView, "can_manage": p.CanManage})
		}
		set["user_media_lib_permission_arr"] = perms
	}
	return map[string]any{"media_lib_set": set, "with_invalid_paths": true}
}

// validateLibrary checks the create/modify request before sending it.
func validateLibrary(req LibraryCreateRequest) error {
	var v validate.Validator
	v.Required("media_name", strings.TrimSpace(req.Name))
	v.Required("language", strings.TrimSpace(req.Language))
	if len(cleanStrings(req.Folders)) == 0 {
		return &validate.Error{Fields: []validate.FieldError{{Field: "media_lib_folder_arr", Msg: "must contain at least one path"}}}
	}
	return v.Err()
}

// LibraryBody builds and validates the body a library create or modify sends.
// CLI and MCP dry-runs use it so the preview and the live request cannot
// drift.
func LibraryBody(req LibraryCreateRequest) (map[string]any, error) {
	if err := validateLibrary(req); err != nil {
		return nil, err
	}
	return libraryBody(req), nil
}

// CreateLibrary creates a media library and returns its id and any refused
// paths.
func CreateLibrary(ctx context.Context, c *client.Client, req LibraryCreateRequest) (*LibraryWriteResult, error) {
	body, err := LibraryBody(req)
	if err != nil {
		return nil, err
	}
	var out LibraryWriteResult
	if err := c.Post(ctx, "/v1/video/media_lib/create", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ModifyLibrary replaces a media library's settings. The web UI sends the
// whole library, so callers read the current library and overlay the fields
// they change (read-modify-write).
func ModifyLibrary(ctx context.Context, c *client.Client, req LibraryCreateRequest) (*LibraryWriteResult, error) {
	if err := idError("media_lib_set_id", req.ID); err != nil {
		return nil, err
	}
	body, err := LibraryBody(req)
	if err != nil {
		return nil, err
	}
	var out LibraryWriteResult
	if err := c.Post(ctx, "/v1/video/media_lib/modify", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RenameLibraryBody validates the rename and builds its body. CLI and MCP
// dry-runs use it so the preview and the live request cannot drift.
func RenameLibraryBody(id int, name string) (map[string]any, error) {
	if err := idError("media_lib_set_id", id); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	var v validate.Validator
	v.Required("media_name", name)
	if err := v.Err(); err != nil {
		return nil, err
	}
	return map[string]any{"media_lib_set_id": id, "media_name": name}, nil
}

// RenameLibrary changes only a library's name.
func RenameLibrary(ctx context.Context, c *client.Client, id int, name string) (*LibraryWriteResult, error) {
	body, err := RenameLibraryBody(id, name)
	if err != nil {
		return nil, err
	}
	var out LibraryWriteResult
	if err := c.Post(ctx, "/v2/video/media_lib/modify_name", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteLibrary removes a media library. The media files stay on disk.
func DeleteLibrary(ctx context.Context, c *client.Client, id int) error {
	if err := idError("media_lib_set_id", id); err != nil {
		return err
	}
	path := "/v1/video/media_lib/delete?media_lib_set_id=" + strconv.Itoa(id)
	return c.Post(ctx, path, nil, nil)
}

// SortLibraries sets the display order of the media libraries.
func SortLibraries(ctx context.Context, c *client.Client, ids []int) error {
	if len(ids) == 0 {
		return &validate.Error{Fields: []validate.FieldError{{Field: "media_lib_set_id_arr", Msg: "must contain at least one id"}}}
	}
	for _, id := range ids {
		if err := idError("media_lib_set_id_arr", id); err != nil {
			return err
		}
	}
	body := map[string]any{"media_lib_set_id_arr": ids}
	return c.Post(ctx, "/v1/video/media_lib/sort", body, nil)
}

// CheckFolders asks whether a path can be added to a media library.
// An empty answer means the path is valid. The optional library id lets the
// check ignore the library being edited.
func CheckFolders(ctx context.Context, c *client.Client, path string, libraryID int) error {
	path = strings.TrimSpace(path)
	var v validate.Validator
	v.Required("media_lib_folder_arr", path)
	if err := v.Err(); err != nil {
		return err
	}
	query := url.Values{"media_lib_folder_arr": {path}}
	if libraryID > 0 {
		query.Set("media_lib_set_id", strconv.Itoa(libraryID))
	}
	return c.Get(ctx, "/v1/video/media_lib/dir_valid/check", query, nil)
}

// ScanStatuses fetches every library's live scan state. onlyBrief asks for
// the short shape.
func ScanStatuses(ctx context.Context, c *client.Client, onlyBrief bool) ([]ScanStatusEntry, error) {
	var out struct {
		Entries []ScanStatusEntry `json:"media_lib_scan_status_arr"`
	}
	query := url.Values{"only_brief": {strconv.FormatBool(onlyBrief)}}
	if err := c.Get(ctx, "/v1/video/media_lib/scan/status", query, &out); err != nil {
		return nil, err
	}
	return out.Entries, nil
}

// ScanRequest starts a scan of one library (ID > 0) or of every library
// (ID == 0).
type ScanRequest struct {
	LibraryID int
	Type      ScanType
}

// Scan starts a media-library scan and returns a task handle whose Wait polls
// the live scan status until every affected library leaves a busy state. CLI
// and MCP callers wait on it; SDK callers can poll Status instead.
func Scan(ctx context.Context, c *client.Client, req ScanRequest, opts ...client.TaskOption) (*client.Task, error) {
	if req.Type < ScanAdd || req.Type > ScanOverride {
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "media_lib_scan_type", Msg: "must be 1 (add), 2 (additional), or 3 (override)"}}}
	}
	if req.LibraryID < 0 {
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "media_lib_set_id", Msg: "must not be negative"}}}
	}
	baseline, baselineErr := ScanStatuses(ctx, c, false)
	query := url.Values{
		"media_lib_scan_type": {strconv.Itoa(int(req.Type))},
	}
	if req.LibraryID > 0 {
		query.Set("op_type", "2")
		query.Set("media_lib_set_id", strconv.Itoa(req.LibraryID))
	} else {
		query.Set("op_type", "1")
	}
	if err := c.Get(ctx, "/v1/video/media_lib/scan", query, nil); err != nil {
		return nil, err
	}
	id := "theater-scan"
	if req.LibraryID > 0 {
		id = fmt.Sprintf("theater-scan-%d", req.LibraryID)
	}
	var (
		mu            sync.Mutex
		terminalReads int
		started       bool
	)
	return client.NewTaskFunc(c, id, func(ctx context.Context) (client.TaskStatus, error) {
		entries, err := ScanStatuses(ctx, c, false)
		if err != nil {
			return client.TaskStatus{}, err
		}
		st := client.TaskStatus{ID: id, Status: client.TaskRunning}
		busy := false
		changed := false
		scanned, total := 0, 0
		for _, e := range entries {
			if req.LibraryID > 0 && e.ID != req.LibraryID {
				continue
			}
			if e.Status.Busy() {
				busy = true
			}
			scanned += e.ScannedFiles
			total += e.TotalFiles
			if baselineErr == nil && !sameScan(baseline, e) {
				changed = true
			}
		}
		if total > 0 {
			st.Progress = scanned * 100 / total
		}
		mu.Lock()
		defer mu.Unlock()
		if busy {
			started = true
			terminalReads = 0
			return st, nil
		}
		if started || changed {
			st.Status = client.TaskSuccess
			if st.Progress < 100 {
				st.Progress = 100
			}
			return st, nil
		}
		terminalReads++
		if terminalReads < 3 {
			return st, nil
		}
		st.Status = client.TaskSuccess
		if st.Progress < 100 {
			st.Progress = 100
		}
		return st, nil
	}, opts...), nil
}

// sameScan reports whether two status entries describe the same scan state.
func sameScan(all []ScanStatusEntry, e ScanStatusEntry) bool {
	for _, a := range all {
		if a.ID == e.ID {
			return a.Status == e.Status && a.ScannedFiles == e.ScannedFiles && a.TotalFiles == e.TotalFiles
		}
	}
	return false
}

// Users lists the NAS users that can be granted access to a library.
func Users(ctx context.Context, c *client.Client) ([]User, error) {
	var out struct {
		Users []User `json:"user_info_arr"`
	}
	query := url.Values{"need_sort": {"true"}}
	if err := c.Get(ctx, "/v1/video/media_lib/get_user_list", query, &out); err != nil {
		return nil, err
	}
	return out.Users, nil
}

// UserPermissions fetches one user's library permissions.
func UserPermissions(ctx context.Context, c *client.Client, uid int) ([]UserPermission, error) {
	if err := idError("uid", uid); err != nil {
		return nil, err
	}
	var out struct {
		Permissions []UserPermission `json:"user_media_lib_permission_arr"`
	}
	query := url.Values{"uid": {strconv.Itoa(uid)}}
	if err := c.Get(ctx, "/v1/video/user_manage/get", query, &out); err != nil {
		return nil, err
	}
	return out.Permissions, nil
}

// InitUserPermissions initialises the permission rows of one or more users.
// An empty list asks UGOS to initialise every user.
func InitUserPermissions(ctx context.Context, c *client.Client, uids []int) error {
	query := url.Values{}
	if len(uids) > 0 {
		parts := make([]string, 0, len(uids))
		for _, uid := range uids {
			if err := idError("uid_arr", uid); err != nil {
				return err
			}
			parts = append(parts, strconv.Itoa(uid))
		}
		query.Set("uid_arr", strings.Join(parts, ","))
	}
	return c.Get(ctx, "/v1/video/media_lib/init_user_permission", query, nil)
}

// ModifyUserPermissions updates one user's library permissions.
func ModifyUserPermissions(ctx context.Context, c *client.Client, uid int, perms []UserPermission) error {
	if err := idError("uid", uid); err != nil {
		return err
	}
	body := map[string]any{"uid": uid}
	if perms != nil {
		rows := make([]map[string]any, 0, len(perms))
		for _, p := range perms {
			if err := idError("user_media_lib_permission_arr.media_lib_set_id", p.LibraryID); err != nil {
				return err
			}
			rows = append(rows, map[string]any{
				"media_lib_set_id": p.LibraryID,
				"can_view":         p.CanView,
				"can_manage":       p.CanManage,
			})
		}
		body["user_media_lib_permission_arr"] = rows
	}
	return c.Post(ctx, "/v1/video/user_manage/modify", body, nil)
}

// Preferences fetches the app's card, home-page, and menu preferences.
func Preferences(ctx context.Context, c *client.Client) (*Settings, error) {
	var out Settings
	query := url.Values{"app_name": {AppName}}
	if err := c.Get(ctx, "/v1/video/preferences/all", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetMenus replaces the menu preferences.
func SetMenus(ctx context.Context, c *client.Client, menu MenuPreferences) error {
	body := map[string]any{
		"app_name":  AppName,
		"class":     menu.Class,
		"media_lib": menu.MediaLib,
		"module":    menu.Module,
	}
	return c.Post(ctx, "/v1/video/preferences/menus", body, nil)
}

// SetHomepage replaces the home-page preferences.
func SetHomepage(ctx context.Context, c *client.Client, homepage HomepagePreferences) error {
	body := map[string]any{
		"app_name":           AppName,
		"module":             homepage.Module,
		"recommend":          homepage.Recommend,
		"recommend_viewable": homepage.RecommendViewable,
	}
	return c.Post(ctx, "/v1/video/preferences/homepage", body, nil)
}

// SetCard replaces the card display preferences.
func SetCard(ctx context.Context, c *client.Client, card CardPreferences) error {
	body := map[string]any{
		"app_name":           AppName,
		"display_rating":     card.DisplayRating,
		"display_resolution": card.DisplayResolution,
	}
	return c.Post(ctx, "/v1/video/preferences/card", body, nil)
}

// DataSourceConfig fetches the app's metadata data-source configuration.
func DataSourceConfig(ctx context.Context, c *client.Client) (*DataSource, error) {
	var out DataSource
	if err := c.Get(ctx, "/v1/video/data_source/get_config", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetDataSourceConfig updates one or more data-source switches.
func SetDataSourceConfig(ctx context.Context, c *client.Client, body map[string]any) error {
	return c.Post(ctx, "/v1/video/data_source/modify_config", body, nil)
}

// TMDB fetches the configured TMDB API secret.
func TMDB(ctx context.Context, c *client.Client) (*TMDBConfig, error) {
	var out tmdbEnvelope
	if err := c.Get(ctx, "/v1/video/data_source/tmdb/get", nil, &out); err != nil {
		return nil, err
	}
	return &out.Set, nil
}

// SetTMDB sets the TMDB API secret.
func SetTMDB(ctx context.Context, c *client.Client, secret string) error {
	body := map[string]any{"tmdb_set": map[string]any{"api_secret_key": strings.TrimSpace(secret)}}
	return c.Post(ctx, "/v1/video/data_source/tmdb/modify", body, nil)
}

// DeleteTMDB clears the TMDB API secret.
func DeleteTMDB(ctx context.Context, c *client.Client) error {
	return c.Post(ctx, "/v1/video/data_source/tmdb/del_key", map[string]any{}, nil)
}

// Host fetches the metadata host override.
func Host(ctx context.Context, c *client.Client) (*HostConfig, error) {
	var out HostConfig
	if err := c.Get(ctx, "/v1/video/data_source/get_host", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetHost sets the metadata host override.
func SetHost(ctx context.Context, c *client.Client, host string) error {
	return c.Post(ctx, "/v1/video/data_source/set_host", map[string]any{"host": strings.TrimSpace(host)}, nil)
}

// SkipperStatus fetches the intro-skipper analysis status.
func SkipperStatus(ctx context.Context, c *client.Client) (*SkipperState, error) {
	var out SkipperState
	if err := c.Get(ctx, "/v1/video/skipper/status", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// videoQuery builds the shared listing query.
func videoQuery(opts VideoOptions) url.Values {
	page, size, _ := pageArgs(opts.Page, opts.PageSize, 100)
	q := url.Values{
		"page":       {strconv.Itoa(page)},
		"page_size":  {strconv.Itoa(size)},
		"language":   {"en-US"},
		"sort_type":  {strconv.Itoa(opts.SortType)},
		"order_type": {strconv.Itoa(opts.OrderType)},
		"video_type": {strconv.Itoa(opts.VideoType)},
		"clarity":    {strconv.Itoa(opts.Clarity)},
	}
	if opts.LibraryID > 0 {
		q.Set("media_lib_set_id", strconv.Itoa(opts.LibraryID))
	}
	if opts.Classification != 0 {
		q.Set("classification", strconv.Itoa(opts.Classification))
	}
	return q
}

// Videos lists one page of a library's videos.
func Videos(ctx context.Context, c *client.Client, opts VideoOptions) (*VideoList, error) {
	if opts.LibraryID < 0 {
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "media_lib_set_id", Msg: "must not be negative"}}}
	}
	if _, _, err := pageArgs(opts.Page, opts.PageSize, 100); err != nil {
		return nil, err
	}
	var out VideoList
	if err := c.Get(ctx, "/v1/video/all", videoQuery(opts), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RecentlyPlayed lists the recently played videos.
func RecentlyPlayed(ctx context.Context, c *client.Client, page, size int) (*VideoList, error) {
	p, s, err := pageArgs(page, size, 200)
	if err != nil {
		return nil, err
	}
	q := url.Values{
		"page": {strconv.Itoa(p)}, "page_size": {strconv.Itoa(s)},
		"language": {"en-US"}, "create_time_order": {"false"},
	}
	var out VideoList
	if err := c.Get(ctx, "/v1/video/recently_played/get", q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RecentlyUpdated lists the recently updated videos.
func RecentlyUpdated(ctx context.Context, c *client.Client, page, size int) (*VideoList, error) {
	p, s, err := pageArgs(page, size, 50)
	if err != nil {
		return nil, err
	}
	q := url.Values{
		"page": {strconv.Itoa(p)}, "page_size": {strconv.Itoa(s)},
		"language": {"en-US"}, "create_time_order": {"false"},
	}
	var out VideoList
	if err := c.Get(ctx, "/v1/video/recently_update/get", q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Collections lists the collections of a library. The library id is
// required: Theater answers 1300 "No access permission" for a zero id,
// which looks like a role problem even for an admin account (issue #87).
func Collections(ctx context.Context, c *client.Client, libraryID, pageNo int, keyword string) (*CollectionPage, error) {
	if err := idError("media_lib_set_id", libraryID); err != nil {
		return nil, err
	}
	if pageNo <= 0 {
		pageNo = 1
	}
	q := url.Values{
		"page":             {strconv.Itoa(pageNo)},
		"limit":            {"50"},
		"language":         {"en-US"},
		"keyword":          {strings.TrimSpace(keyword)},
		"reverse":          {"false"},
		"order":            {"1"},
		"media_lib_set_id": {strconv.Itoa(libraryID)},
	}
	var out CollectionPage
	if err := c.Get(ctx, "/v1/video/collection/getCollectionList", q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CollectionContent lists a page of one collection's videos.
func CollectionContent(ctx context.Context, c *client.Client, collectionID, libraryID, pageNo, size int) (*VideoList, error) {
	if err := idError("collection_id", collectionID); err != nil {
		return nil, err
	}
	if err := idError("media_lib_set_id", libraryID); err != nil {
		return nil, err
	}
	p, s, err := pageArgs(pageNo, size, 200)
	if err != nil {
		return nil, err
	}
	q := url.Values{
		"collection_id":    {strconv.Itoa(collectionID)},
		"media_lib_set_id": {strconv.Itoa(libraryID)},
		"sort_type":        {"0"},
		"order_type":       {"2"},
		"page":             {strconv.Itoa(p)},
		"page_size":        {strconv.Itoa(s)},
	}
	var out VideoList
	if err := c.Get(ctx, "/v1/video/collection/getCollectionContent", q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// CreateCollectionBody builds and validates the body a collection create
// sends.
func CreateCollectionBody(libraryID int, name string) (map[string]any, error) {
	if err := idError("media_lib_set_id", libraryID); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	var v validate.Validator
	v.Required("name", name)
	if err := v.Err(); err != nil {
		return nil, err
	}
	return map[string]any{"name": name, "media_lib_set_id": libraryID}, nil
}

// CreateCollection creates a collection in a library.
func CreateCollection(ctx context.Context, c *client.Client, libraryID int, name string) (*Collection, error) {
	body, err := CreateCollectionBody(libraryID, name)
	if err != nil {
		return nil, err
	}
	var out Collection
	if err := c.Post(ctx, "/v1/video/collection/createCollection", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RenameCollectionBody builds and validates the body a collection rename
// sends.
func RenameCollectionBody(collectionID, libraryID int, name string) (map[string]any, error) {
	if err := idError("collection_id", collectionID); err != nil {
		return nil, err
	}
	if err := idError("media_lib_set_id", libraryID); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	var v validate.Validator
	v.Required("name", name)
	if err := v.Err(); err != nil {
		return nil, err
	}
	return map[string]any{"collection_id": collectionID, "media_lib_set_id": libraryID, "name": name}, nil
}

// RenameCollection renames a collection.
func RenameCollection(ctx context.Context, c *client.Client, collectionID, libraryID int, name string) error {
	body, err := RenameCollectionBody(collectionID, libraryID, name)
	if err != nil {
		return err
	}
	return c.Post(ctx, "/v1/video/collection/renameCollection", body, nil)
}

// ModifyCollection updates a collection's editable fields. The body is passed
// through because the web UI's metadata form has many optional fields.
func ModifyCollection(ctx context.Context, c *client.Client, body map[string]any) error {
	return c.Post(ctx, "/v1/video/collection/modifyCollection", body, nil)
}

// DeleteCollectionBody builds and validates the body a collection delete
// sends.
func DeleteCollectionBody(collectionID, libraryID int) (map[string]any, error) {
	if err := idError("collection_id", collectionID); err != nil {
		return nil, err
	}
	if err := idError("media_lib_set_id", libraryID); err != nil {
		return nil, err
	}
	return map[string]any{"collection_id": collectionID, "media_lib_set_id": libraryID}, nil
}

// DeleteCollection deletes a collection. Its videos stay in the library.
func DeleteCollection(ctx context.Context, c *client.Client, collectionID, libraryID int) error {
	body, err := DeleteCollectionBody(collectionID, libraryID)
	if err != nil {
		return err
	}
	return c.DeleteWithBody(ctx, "/v1/video/collection/deleteCollection", body, nil)
}

// EmptyCollections removes every collection.
func EmptyCollections(ctx context.Context, c *client.Client) error {
	return c.Delete(ctx, "/v1/video/collection/empty", nil, nil)
}

// AddToCollection adds one video category to a collection.
func AddToCollection(ctx context.Context, c *client.Client, libraryID, collectionID, categoryID int) error {
	if err := idError("media_lib_set_id", libraryID); err != nil {
		return err
	}
	if err := idError("collection_id", collectionID); err != nil {
		return err
	}
	if err := idError("category_id", categoryID); err != nil {
		return err
	}
	body := map[string]any{"media_lib_set_id": libraryID, "collection_id": collectionID, "category_id": categoryID}
	return c.Post(ctx, "/v1/video/collection/addToCollection", body, nil)
}

// AddCategoriesToCollection adds several video categories to a collection.
func AddCategoriesToCollection(ctx context.Context, c *client.Client, libraryID, collectionID int, categoryIDs []int) error {
	if err := idError("media_lib_set_id", libraryID); err != nil {
		return err
	}
	if err := idError("collection_id", collectionID); err != nil {
		return err
	}
	if len(categoryIDs) == 0 {
		return &validate.Error{Fields: []validate.FieldError{{Field: "category_ids", Msg: "must contain at least one id"}}}
	}
	for _, id := range categoryIDs {
		if err := idError("category_ids", id); err != nil {
			return err
		}
	}
	body := map[string]any{"media_lib_set_id": libraryID, "collection_id": collectionID, "category_ids": categoryIDs}
	return c.Post(ctx, "/v1/video/collection/bulkAddToCollection", body, nil)
}

// RemoveFromCollection removes one video category from a collection.
func RemoveFromCollection(ctx context.Context, c *client.Client, libraryID, collectionID, categoryID int) error {
	if err := idError("media_lib_set_id", libraryID); err != nil {
		return err
	}
	if err := idError("collection_id", collectionID); err != nil {
		return err
	}
	if err := idError("category_id", categoryID); err != nil {
		return err
	}
	body := map[string]any{"media_lib_set_id": libraryID, "collection_id": collectionID, "category_id": categoryID}
	return c.Post(ctx, "/v1/video/collection/removeFromCollection", body, nil)
}

// Search searches the library for collections, movies, and TV.
func Search(ctx context.Context, c *client.Client, keyword string, offset, limit int) (*SearchResult, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "keyword", Msg: "is required"}}}
	}
	if offset < 0 {
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "offset", Msg: "must not be negative"}}}
	}
	if limit <= 0 {
		limit = 200
	}
	q := url.Values{
		"language":    {"en-US"},
		"search_type": {"1"},
		"offset":      {strconv.Itoa(offset)},
		"limit":       {strconv.Itoa(limit)},
		"keyword":     {keyword},
	}
	var out SearchResult
	if err := c.Get(ctx, "/v1/video/search", q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// MarkPlayed records a video as played at the given position.
func MarkPlayed(ctx context.Context, c *client.Client, body map[string]any) error {
	return c.Post(ctx, "/v1/video/recently_played/mark", body, nil)
}

// DeleteRecentlyPlayed removes recently played entries. delType is the web
// UI's del_type; ids are the recently_played ids.
func DeleteRecentlyPlayed(ctx context.Context, c *client.Client, delType int, ids []int) error {
	if len(ids) == 0 {
		return &validate.Error{Fields: []validate.FieldError{{Field: "recently_played_id_arr", Msg: "must contain at least one id"}}}
	}
	for _, id := range ids {
		if err := idError("recently_played_id_arr", id); err != nil {
			return err
		}
	}
	body := map[string]any{"del_type": delType, "recently_played_id_arr": ids}
	return c.Post(ctx, "/v1/video/recently_played/delete", body, nil)
}
