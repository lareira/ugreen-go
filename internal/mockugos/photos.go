package mockugos

// Photos app endpoints of the mock (issue #24), following the wire contract
// captured from UGOS Pro 1.17.0.0095 (Photos 2.3.0.0235): the library timeline
// and folder tree, album CRUD, the settings/folder range, and the
// thumbnail-regeneration (folder reindex) RPC polled through the folder
// settings' reindex_status/reindex_progress.
//
// The reindex RPC answers an empty data body and is asynchronous; tests drive
// it to completion with SetPhotoReindexPolls or CompletePhotoReindex, mirroring
// how the real web UI polls the folder settings while it scans.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// photoErr is one Photos endpoint's failure knob.
type photoErr struct {
	code int
	msg  string
}

// photoState is the mock's Photos app state.
type photoState struct {
	general           map[string]any
	folders           map[int][]map[string]any
	defaultFolderID   map[int]int
	defaultFolderPath map[int]string
	reindexStatus     map[int]int
	reindexProgress   map[int]int
	reindexPolls      map[int]int
	albums            []map[string]any
	albumSeq          int
	pictures          []map[string]any
	timelineNodes     []map[string]any
	counts            map[string]int
	lastBody          map[string]string
	lastQuery         map[string]url.Values
	errors            map[string]photoErr
}

func defaultPhotoGeneral() map[string]any {
	return map[string]any{
		"allow_user_share":     1,
		"photo_view":           0,
		"dup_opt":              0,
		"show_folder_view":     1,
		"show_photo_source":    1,
		"auto_live_photo_play": 1,
		"photo_location_info":  0,
	}
}

func defaultPhotoFolders() map[int][]map[string]any {
	return map[int][]map[string]any{
		1: {
			{
				"absent": false, "encrypt_status": 0, "exist_sub_folder": false,
				"external": false, "folder_id": 2, "folder_path": "/home/agent/Photos",
				"hidden": 0, "id": 1, "perm": 8, "perms": []any{}, "remove": false,
				"scan_progress": 0, "scan_status": 3, "storage_type": 1,
				"sync_id": "", "sync_progress": 0, "sync_status": 0, "sync_type": 0,
			},
		},
		2: {},
	}
}

func defaultPhotoAlbums() []map[string]any {
	return []map[string]any{
		{
			"album_uuid": "album-1", "album_name": "Favorites", "album_type": 1,
			"album_perm": 8, "create_time": int64(1766182462), "update_time": int64(1766182462),
			"uid": 1008, "total": 2, "share_status": 1, "scan_status": 3,
			"cover": map[string]any{
				"picture_id": 1, "real_ext_name": "jpg", "sensitivity": 0, "upload_time": int64(1766182462),
			},
			"folder_info": map[string]any{"folder_id": 2, "path": "/home/agent/Photos"},
		},
	}
}

func defaultPhotoPictures() []map[string]any {
	return []map[string]any{
		photoPicture(1, "beach.jpg", "/home/agent/Photos/beach.jpg", 1766182462),
		photoPicture(2, "sunset.jpg", "/home/agent/Photos/sunset.jpg", 1766182463),
	}
}

func photoPicture(id int, name, path string, upload int64) map[string]any {
	return map[string]any{
		"id": id, "picture_id": id, "file_name": name, "file_path": path,
		"size": int64(123456), "width": 1920, "height": 1080,
		"create_time_utc": upload - 60, "upload_time": upload,
		"real_ext_name": "jpg", "duration": "", "show_type": 0,
		"sensitivity": 0, "perm": 8, "folder_id": 2,
		"album_uuid": "album-1", "album_type": 1,
		"source_album_uuid": "", "source_album_type": 0,
	}
}

func defaultPhotoTimelineNodes() []map[string]any {
	return []map[string]any{
		{"year": 2026, "month": 12, "day": 15, "total": 2},
	}
}

func defaultPhotoState() photoState {
	return photoState{
		general:           defaultPhotoGeneral(),
		folders:           defaultPhotoFolders(),
		defaultFolderID:   map[int]int{1: 2, 2: 0},
		defaultFolderPath: map[int]string{1: "/home/agent/Photos", 2: ""},
		reindexStatus:     map[int]int{1: 3, 2: 3},
		reindexProgress:   map[int]int{1: 100, 2: 100},
		reindexPolls:      map[int]int{1: 0, 2: 0},
		albums:            defaultPhotoAlbums(),
		albumSeq:          1,
		pictures:          defaultPhotoPictures(),
		timelineNodes:     defaultPhotoTimelineNodes(),
		counts:            make(map[string]int),
		lastBody:          make(map[string]string),
		lastQuery:         make(map[string]url.Values),
		errors:            make(map[string]photoErr),
	}
}

// countPhoto records one endpoint hit. The caller holds s.mu.
func (s *Server) countPhoto(name string) { s.photos.counts[name]++ }

// photoFailure answers the endpoint's failure knob when set. The caller holds
// s.mu.
func (s *Server) photoFailure(w http.ResponseWriter, name string) bool {
	e, ok := s.photos.errors[name]
	if !ok {
		return false
	}
	s.Error(w, e.code, e.msg)
	return true
}

// PhotoRequestCount returns the number of requests the mock served for one
// Photos endpoint key (e.g. "timeline").
func (s *Server) PhotoRequestCount(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.photos.counts[name]
}

// LastPhotoBody returns the last request body the mock received for one
// Photos endpoint key.
func (s *Server) LastPhotoBody(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.photos.lastBody[name]
}

// LastPhotoQuery returns the last query params the mock received for one
// Photos endpoint key.
func (s *Server) LastPhotoQuery(name string) url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.photos.lastQuery[name].Clone()
}

// SetPhotoReindexPolls makes the next reindex of storageType stay running for
// polls folder-settings reads before completing. Zero completes on the next
// read (the default).
func (s *Server) SetPhotoReindexPolls(storageType, polls int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.photos.reindexPolls[storageType] = polls
}

// CompletePhotoReindex finishes an in-flight reindex of storageType.
func (s *Server) CompletePhotoReindex(storageType int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.photos.reindexStatus[storageType] = 3
	s.photos.reindexProgress[storageType] = 100
	s.photos.reindexPolls[storageType] = 0
}

// SetPhotoError makes one Photos endpoint fail with the given UGOS code.
func (s *Server) SetPhotoError(name string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.photos.errors[name] = photoErr{code: code, msg: msg}
}

// photoMethod is one Photos endpoint's required HTTP method.
var photoMethod = map[string]string{
	"setting/general":        http.MethodGet,
	"setting/app":            http.MethodGet,
	"setting/folder":         http.MethodGet,
	"setting/folder/status":  http.MethodGet,
	"setting/folder/reindex": http.MethodPost,
	"setting/folder/add":     http.MethodPost,
	"setting/folder/del":     http.MethodPost,
	"setting/folder/default": http.MethodPost,
	"album/list":             http.MethodPost,
	"album/info":             http.MethodGet,
	"album/create":           http.MethodPost,
	"album/rename":           http.MethodPost,
	"album/delete":           http.MethodPost,
	"album/picture/list":     http.MethodPost,
	"album/item/add":         http.MethodPost,
	"picture/timeline/list":  http.MethodPost,
	"picture/timeline/node":  http.MethodPost,
	"picture/folder/list":    http.MethodPost,
	"picture/folder/tree":    http.MethodPost,
	"picture/info":           http.MethodGet,
}

// servePhoto routes one Photos request. path is relative to /ugreen/v5/.
func (s *Server) servePhoto(w http.ResponseWriter, r *http.Request, path string) {
	if !strings.HasPrefix(path, "photo/") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	path = strings.TrimPrefix(path, "photo/")
	if want, ok := photoMethod[path]; ok && r.Method != want {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.photos.lastQuery[path] = r.URL.Query()
	h, ok := s.publicRoutes[path]
	_, dataset := s.publicDatasets[path]
	s.mu.Unlock()
	if ok {
		h(w, r)
		return
	}
	if dataset {
		s.handlePaginated(w, r, path)
		return
	}

	switch path {
	case "setting/general":
		s.handlePhotoGeneral(w, r)
	case "setting/app":
		s.handlePhotoApp(w, r)
	case "setting/folder":
		s.handlePhotoFolders(w, r)
	case "setting/folder/status":
		s.handlePhotoFolderStatus(w, r)
	case "setting/folder/reindex":
		s.handlePhotoReindex(w, r)
	case "setting/folder/add":
		s.handlePhotoFolderAdd(w, r)
	case "setting/folder/del":
		s.handlePhotoFolderDel(w, r)
	case "setting/folder/default":
		s.handlePhotoFolderDefault(w, r)
	case "album/list":
		s.handlePhotoAlbums(w, r)
	case "album/info":
		s.handlePhotoAlbumInfo(w, r)
	case "album/create":
		s.handlePhotoAlbumCreate(w, r)
	case "album/rename":
		s.handlePhotoAlbumRename(w, r)
	case "album/delete":
		s.handlePhotoAlbumDelete(w, r)
	case "album/picture/list":
		s.handlePhotoAlbumPictures(w, r)
	case "album/item/add":
		s.handlePhotoAlbumItemAdd(w, r)
	case "picture/timeline/list":
		s.handlePhotoTimeline(w, r)
	case "picture/timeline/node":
		s.handlePhotoTimelineNodes(w, r)
	case "picture/folder/list":
		s.handlePhotoBrowse(w, r)
	case "picture/folder/tree":
		s.handlePhotoFolderTree(w, r)
	case "picture/info":
		s.handlePhotoPictureInfo(w, r)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (s *Server) handlePhotoGeneral(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("general")
	if s.photoFailure(w, "general") {
		return
	}
	s.Success(w, s.photos.general)
}

func (s *Server) handlePhotoApp(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("app")
	if s.photoFailure(w, "app") {
		return
	}
	s.Success(w, map[string]any{"name": "Photos", "status": 3})
}

// photoStorage parses the storage_type query param, defaulting to personal.
func photoStorage(r *http.Request) int {
	raw := r.URL.Query().Get("storage_type")
	if raw == "" {
		return 1
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 3 {
		return 1
	}
	return n
}

func (s *Server) handlePhotoFolders(w http.ResponseWriter, r *http.Request) {
	storage := photoStorage(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("folders")
	if s.photoFailure(w, "folders") {
		return
	}
	// Each read advances an in-flight reindex by one poll.
	if status := s.photos.reindexStatus[storage]; status == 1 || status == 2 {
		if left := s.photos.reindexPolls[storage]; left > 0 {
			s.photos.reindexPolls[storage] = left - 1
			s.photos.reindexProgress[storage] += 50
			if s.photos.reindexProgress[storage] > 100 {
				s.photos.reindexProgress[storage] = 100
			}
		} else {
			s.photos.reindexStatus[storage] = 3
			s.photos.reindexProgress[storage] = 100
		}
	}
	folders := s.photos.folders[storage]
	if folders == nil {
		folders = []map[string]any{}
	}
	s.Success(w, map[string]any{
		"default_folder_id":   s.photos.defaultFolderID[storage],
		"default_folder_path": s.photos.defaultFolderPath[storage],
		"default_id":          1,
		"folders":             folders,
		"max_folder_cnt":      1000,
		"reindex_progress":    s.photos.reindexProgress[storage],
		"reindex_status":      s.photos.reindexStatus[storage],
		"sync_progress":       0,
		"sync_status":         0,
		"sync_type":           0,
	})
}

func (s *Server) handlePhotoFolderStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("folder/status")
	if s.photoFailure(w, "folder/status") {
		return
	}
	s.Success(w, map[string]any{
		"personal_folder_status": 1,
		"shared_folder_status":   1,
		"encrypt_info": map[string]any{
			"has_encrypting": false,
			"has_decrypting": false,
		},
	})
}

func (s *Server) handlePhotoReindex(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StorageType int  `json:"storage_type"`
		Reindex     bool `json:"reindex"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("folder/reindex")
	s.photos.lastBody["folder/reindex"] = string(raw)
	if s.photoFailure(w, "folder/reindex") {
		return
	}
	storage := body.StorageType
	if storage < 1 || storage > 3 {
		storage = 1
	}
	if !body.Reindex {
		s.photos.reindexStatus[storage] = 0
		s.photos.reindexProgress[storage] = 0
		s.Success(w, nil)
		return
	}
	if s.photos.reindexPolls[storage] > 0 {
		s.photos.reindexStatus[storage] = 1
		s.photos.reindexProgress[storage] = 0
	} else {
		s.photos.reindexStatus[storage] = 3
		s.photos.reindexProgress[storage] = 100
	}
	s.Success(w, nil)
}

func (s *Server) handlePhotoFolderAdd(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StorageType int      `json:"storage_type"`
		FolderPaths []string `json:"folder_paths"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("folder/add")
	s.photos.lastBody["folder/add"] = string(raw)
	if s.photoFailure(w, "folder/add") {
		return
	}
	for _, p := range body.FolderPaths {
		s.photos.folders[body.StorageType] = append(s.photos.folders[body.StorageType], map[string]any{
			"absent": false, "encrypt_status": 0, "exist_sub_folder": false,
			"external": false, "folder_id": len(s.photos.folders[body.StorageType]) + 10,
			"folder_path": p, "hidden": 0, "id": len(s.photos.folders[body.StorageType]) + 1,
			"perm": 8, "perms": []any{}, "remove": false,
			"scan_progress": 0, "scan_status": 3, "storage_type": body.StorageType,
			"sync_id": "", "sync_progress": 0, "sync_status": 0, "sync_type": 0,
		})
	}
	s.Success(w, map[string]any{"merged_list": []any{}, "error_info": map[string]any{}})
}

func (s *Server) handlePhotoFolderDel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StorageType int      `json:"storage_type"`
		FolderPaths []string `json:"folder_paths"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("folder/del")
	s.photos.lastBody["folder/del"] = string(raw)
	if s.photoFailure(w, "folder/del") {
		return
	}
	drop := make(map[string]struct{}, len(body.FolderPaths))
	for _, p := range body.FolderPaths {
		drop[p] = struct{}{}
	}
	kept := s.photos.folders[body.StorageType][:0]
	for _, f := range s.photos.folders[body.StorageType] {
		if _, ok := drop[f["folder_path"].(string)]; !ok {
			kept = append(kept, f)
		}
	}
	s.photos.folders[body.StorageType] = kept
	s.Success(w, map[string]any{})
}

func (s *Server) handlePhotoFolderDefault(w http.ResponseWriter, r *http.Request) {
	var body struct {
		FolderPath string `json:"folder_path"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("folder/default")
	s.photos.lastBody["folder/default"] = string(raw)
	if s.photoFailure(w, "folder/default") {
		return
	}
	for storage, folders := range s.photos.folders {
		for _, f := range folders {
			if f["folder_path"] == body.FolderPath {
				s.photos.defaultFolderID[storage] = f["folder_id"].(int)
				s.photos.defaultFolderPath[storage] = body.FolderPath
			}
		}
	}
	s.Success(w, map[string]any{})
}

func (s *Server) handlePhotoAlbums(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StorageType int `json:"storage_type"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("albums")
	s.photos.lastBody["albums"] = string(raw)
	if s.photoFailure(w, "albums") {
		return
	}
	s.Success(w, map[string]any{
		"result":            s.photos.albums,
		"total":             len(s.photos.albums),
		"exist_album_types": []int{1},
	})
}

func (s *Server) handlePhotoAlbumInfo(w http.ResponseWriter, r *http.Request) {
	uuid := r.URL.Query().Get("album_uuid")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("album/info")
	if s.photoFailure(w, "album/info") {
		return
	}
	for _, a := range s.photos.albums {
		if a["album_uuid"] == uuid {
			s.Success(w, a)
			return
		}
	}
	s.Error(w, 9402, "album does not exist")
}

func (s *Server) handlePhotoAlbumCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AlbumName string `json:"album_name"`
		AlbumType int    `json:"album_type"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("album/create")
	s.photos.lastBody["album/create"] = string(raw)
	if s.photoFailure(w, "album/create") {
		return
	}
	s.photos.albumSeq++
	uuid := fmt.Sprintf("album-%d", s.photos.albumSeq)
	now := time.Now().Unix()
	s.photos.albums = append(s.photos.albums, map[string]any{
		"album_uuid": uuid, "album_name": strings.TrimSpace(body.AlbumName),
		"album_type": body.AlbumType, "album_perm": 8, "create_time": now,
		"update_time": now, "uid": 1008, "total": 0, "share_status": 1,
		"scan_status": 3, "cover": map[string]any{},
		"folder_info": map[string]any{"folder_id": 0, "path": ""},
	})
	s.Success(w, map[string]any{"album_uuid": uuid})
}

func (s *Server) handlePhotoAlbumRename(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AlbumUUID string `json:"album_uuid"`
		AlbumName string `json:"album_name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("album/rename")
	s.photos.lastBody["album/rename"] = string(raw)
	if s.photoFailure(w, "album/rename") {
		return
	}
	for _, a := range s.photos.albums {
		if a["album_uuid"] == body.AlbumUUID {
			a["album_name"] = strings.TrimSpace(body.AlbumName)
		}
	}
	s.Success(w, map[string]any{})
}

func (s *Server) handlePhotoAlbumDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AlbumUUIDs []string `json:"album_uuids"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("album/delete")
	s.photos.lastBody["album/delete"] = string(raw)
	if s.photoFailure(w, "album/delete") {
		return
	}
	drop := make(map[string]struct{}, len(body.AlbumUUIDs))
	for _, id := range body.AlbumUUIDs {
		drop[id] = struct{}{}
	}
	kept := s.photos.albums[:0]
	for _, a := range s.photos.albums {
		if _, ok := drop[a["album_uuid"].(string)]; !ok {
			kept = append(kept, a)
		}
	}
	s.photos.albums = kept
	s.Success(w, map[string]any{})
}

func (s *Server) handlePhotoAlbumPictures(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AlbumUUID string `json:"album_uuid"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("album/pictures")
	s.photos.lastBody["album/pictures"] = string(raw)
	if s.photoFailure(w, "album/pictures") {
		return
	}
	var list []map[string]any
	for _, p := range s.photos.pictures {
		if p["album_uuid"] == body.AlbumUUID {
			list = append(list, p)
		}
	}
	if list == nil {
		list = []map[string]any{}
	}
	s.Success(w, map[string]any{"list": list, "total": len(list)})
}

func (s *Server) handlePhotoAlbumItemAdd(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("album/item/add")
	s.photos.lastBody["album/item/add"] = string(raw)
	if s.photoFailure(w, "album/item/add") {
		return
	}
	s.Success(w, map[string]any{"picture_ids": body["picture_ids"], "album_uuids": body["album_uuids"]})
}

func (s *Server) handlePhotoTimeline(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("timeline")
	s.photos.lastBody["timeline"] = string(raw)
	if s.photoFailure(w, "timeline") {
		return
	}
	s.Success(w, map[string]any{"list": s.photos.pictures, "total": len(s.photos.pictures)})
}

func (s *Server) handlePhotoTimelineNodes(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("timeline/nodes")
	s.photos.lastBody["timeline/nodes"] = string(raw)
	if s.photoFailure(w, "timeline/nodes") {
		return
	}
	s.Success(w, map[string]any{"list": s.photos.timelineNodes})
}

func (s *Server) handlePhotoBrowse(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("browse")
	s.photos.lastBody["browse"] = string(raw)
	if s.photoFailure(w, "browse") {
		return
	}
	storage := 1
	if n, ok := body["storage_type"].(float64); ok {
		storage = int(n)
	}
	var folders []map[string]any
	for _, f := range s.photos.folders[storage] {
		path, _ := f["folder_path"].(string)
		folders = append(folders, map[string]any{
			"folder_id":    f["folder_id"],
			"folder_name":  pathBase(path),
			"path":         path,
			"has_subdir":   f["exist_sub_folder"],
			"storage_type": f["storage_type"],
			"perm":         f["perm"],
			"item_count":   0,
			"covers":       []any{},
		})
	}
	if folders == nil {
		folders = []map[string]any{}
	}
	s.Success(w, map[string]any{
		"current_folder": map[string]any{"folder_id": 0, "perm": 0},
		"folders":        folders,
		"files":          s.photos.pictures,
	})
}

func (s *Server) handlePhotoFolderTree(w http.ResponseWriter, r *http.Request) {
	var body struct {
		StorageType int `json:"storage_type"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	raw, _ := json.Marshal(body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("tree")
	s.photos.lastBody["tree"] = string(raw)
	if s.photoFailure(w, "tree") {
		return
	}
	var nodes []map[string]any
	for _, f := range s.photos.folders[body.StorageType] {
		nodes = append(nodes, map[string]any{
			"folder_id": f["folder_id"], "folder_name": strings.TrimPrefix(f["folder_path"].(string), "/home/agent/"),
			"path": f["folder_path"], "has_subdir": false,
		})
	}
	if nodes == nil {
		nodes = []map[string]any{}
	}
	s.Success(w, map[string]any{"folders": nodes})
}

// pathBase returns the last path element, for the mock's folder names.
func pathBase(p string) string {
	p = strings.TrimSuffix(p, "/")
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[i+1:]
	}
	return p
}

func (s *Server) handlePhotoPictureInfo(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	s.mu.Lock()
	defer s.mu.Unlock()
	s.countPhoto("picture/info")
	if s.photoFailure(w, "picture/info") {
		return
	}
	for _, p := range s.photos.pictures {
		if p["picture_id"] == id {
			s.Success(w, p)
			return
		}
	}
	s.Error(w, 9403, "picture does not exist")
}
