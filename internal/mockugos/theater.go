package mockugos

// Theater app endpoints of the mock (issue #25), following the wire contract
// captured from UGOS Pro 1.17.0.0095 (Theater 1.17.0.0028): media libraries
// and their scan state, users and permissions, preferences and metadata data
// sources, videos, collections, and recently played/updated lists.
//
// Scans are asynchronous in the app, but the mock completes them after a
// short number of status polls so the SDK's task Wait is exercised without a
// real scan.

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// theaterErr is one Theater endpoint's failure knob.
type theaterErr struct {
	code int
	msg  string
}

// theaterState is the mock's Theater app state.
type theaterState struct {
	libraries       []map[string]any
	librarySeq      int
	users           []map[string]any
	permissions     map[int][]map[string]any
	preferences     map[string]any
	dataSource      map[string]any
	tmdb            map[string]any
	host            string
	skipper         map[string]any
	videos          []map[string]any
	collections     []map[string]any
	collectionSeq   int
	recentlyPlayed  []map[string]any
	recentlyUpdated []map[string]any
	scanPolls       map[int]int
	counts          map[string]int
	lastBody        map[string]string
	lastQuery       map[string]url.Values
	errors          map[string]theaterErr
}

func defaultTheaterUsers() []map[string]any {
	return []map[string]any{
		{"uid": 1000, "username": "jose", "head_pic": "/ugreen/avatar/01.png", "is_admin": true, "is_active": true},
		{"uid": 1008, "username": "agent", "head_pic": "/ugreen/avatar/01.png", "is_admin": true, "is_active": true},
		{"uid": 1002, "username": "esther", "head_pic": "/ugreen/avatar/01.png", "is_admin": false, "is_active": true},
	}
}

func defaultTheaterLibraries() []map[string]any {
	return []map[string]any{
		{
			"media_lib_set_id": 1, "media_name": "Movies", "language": "en-US",
			"media_lib_folder_arr": []any{"/volume1/media/movies"},
			"metadata_scraper_struct_arr": []any{
				map[string]any{"metadata_scraper_id": 1, "enable": true},
				map[string]any{"metadata_scraper_id": 2, "enable": false},
			},
			"read_local_info_first": true, "nfo_info_save_to_local": false,
			"auto_add_to_collection": true, "pic_res_save_to_media_dir": false,
			"filter_switch": false, "filter_size": 0, "tv_visible": true,
			"scan_status": 4, "scanned_files": 3, "success_files": 3, "total_files": 3,
			"media_lib_content_num": 3, "progress": 0, "order_sn": 1, "uid": 1008,
			"can_manage": true, "can_view": true, "custom_cover": "",
			"scan_not_use_ai": false, "tv_rule_id": 0,
			"user_info_arr": []any{
				map[string]any{"uid": 1000, "username": "jose", "is_admin": true},
				map[string]any{"uid": 1008, "username": "agent", "is_admin": true},
			},
			"user_media_lib_permission_arr": []any{},
		},
	}
}

func defaultTheaterVideo(id, libraryID int, name string) map[string]any {
	return map[string]any{
		"ug_video_info_id": id, "category_id": id, "media_lib_set_id": libraryID,
		"name": name, "video_type": 1, "poster_path": "/poster/" + strconv.Itoa(id) + ".jpg",
		"backdrop_path": "/backdrop/" + strconv.Itoa(id) + ".jpg", "year": 2024,
		"release_date": "2024-01-01", "introduction": name + " introduction",
		"file_paths":   []any{"/volume1/media/movies/" + name + ".mkv"},
		"is_favorites": false, "local_count": 1, "episode": 0, "season": 0,
	}
}

func defaultTheaterCollections() []map[string]any {
	return []map[string]any{
		{"collection_id": 10, "name": "Favorites", "content_num": 1, "still_path": "/still/10.jpg", "media_lib_set_id": 1, "collection_removed": false},
	}
}

func defaultTheaterState() theaterState {
	return theaterState{
		libraries:   defaultTheaterLibraries(),
		librarySeq:  1,
		users:       defaultTheaterUsers(),
		permissions: map[int][]map[string]any{1008: {}},
		preferences: map[string]any{
			"card": map[string]any{"display_rating": 1, "display_resolution": 1},
			"homepage": map[string]any{
				"module": []any{}, "recommend_viewable": 1,
				"recommend": map[string]any{"recommend_media_libs": []any{}, "recommend_setting": -8},
			},
			"menu": map[string]any{"class": []any{}, "media_lib": []any{}, "module": []any{}},
		},
		dataSource: map[string]any{
			"device_country": "es", "device_region": "galicia",
			"video_config": map[string]any{
				"video_config_id": 1, "create_time": 0, "douban_recognize": false,
				"guide_init": false, "tv_password": "",
			},
		},
		tmdb: map[string]any{"tmdb_set": map[string]any{"api_secret_key": ""}},
		host: "",
		skipper: map[string]any{
			"analysis_video_info": map[string]any{"episode": 0, "name": "", "season": 0, "video_type": 0},
			"last_analysis_time":  0,
			"process_detail":      map[string]any{"processed_count": 0, "total_count": 0},
			"progress":            1, "status": 3,
		},
		videos: []map[string]any{
			defaultTheaterVideo(101, 1, "Arrival"),
			defaultTheaterVideo(102, 1, "Dune"),
			defaultTheaterVideo(103, 1, "Interstellar"),
		},
		collections:     defaultTheaterCollections(),
		collectionSeq:   10,
		recentlyPlayed:  []map[string]any{defaultTheaterVideo(101, 1, "Arrival")},
		recentlyUpdated: []map[string]any{defaultTheaterVideo(102, 1, "Dune")},
		scanPolls:       map[int]int{},
		counts:          make(map[string]int),
		lastBody:        make(map[string]string),
		lastQuery:       make(map[string]url.Values),
		errors:          make(map[string]theaterErr),
	}
}

// countTheater records one endpoint hit. The caller holds s.mu.
func (s *Server) countTheater(name string) { s.theater.counts[name]++ }

// TheaterRequestCount returns the number of requests the mock served for one
// Theater endpoint key (e.g. "media_lib/create").
func (s *Server) TheaterRequestCount(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.theater.counts[name]
}

// LastTheaterBody returns the last request body the mock received for one
// Theater endpoint key.
func (s *Server) LastTheaterBody(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.theater.lastBody[name]
}

// LastTheaterQuery returns the last query the mock received for one Theater
// endpoint key.
func (s *Server) LastTheaterQuery(name string) url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.theater.lastQuery[name].Clone()
}

// SetTheaterError makes one Theater endpoint fail with the given UGOS error
// code and message. Pass code 0 to restore success.
func (s *Server) SetTheaterError(name string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if code == 0 {
		delete(s.theater.errors, name)
		return
	}
	s.theater.errors[name] = theaterErr{code: code, msg: msg}
}

// TheaterLibraryCount returns how many media libraries the mock holds.
func (s *Server) TheaterLibraryCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.theater.libraries)
}

// TheaterCollectionCount returns how many collections the mock holds.
func (s *Server) TheaterCollectionCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.theater.collections)
}

// serveTheater routes /v1/video/... and /v2/video/... calls. The caller has
// already validated auth.
func (s *Server) serveTheater(w http.ResponseWriter, r *http.Request, path string) {
	path = strings.TrimPrefix(path, "video/")
	key := strings.ReplaceAll(path, "/", "_")
	s.mu.Lock()
	s.countTheater(key)
	if r.Body != nil {
		body, _ := readAll(r)
		s.theater.lastBody[key] = string(body)
		r.Body = newBody(body)
	}
	s.theater.lastQuery[key] = r.URL.Query()
	err, fail := s.theater.errors[key]
	s.mu.Unlock()
	if fail {
		s.Error(w, err.code, err.msg)
		return
	}
	switch path {
	case "media_lib/get_all":
		s.handleTheaterLibraries(w, r)
	case "media_lib/get":
		s.handleTheaterLibrary(w, r)
	case "media_lib/create":
		s.handleTheaterLibraryCreate(w, r, false)
	case "media_lib/modify":
		s.handleTheaterLibraryCreate(w, r, true)
	case "media_lib/modify_name":
		s.handleTheaterLibraryRename(w, r)
	case "media_lib/delete":
		s.handleTheaterLibraryDelete(w, r)
	case "media_lib/sort":
		s.writeOK(w, map[string]any{})
	case "media_lib/scan":
		s.handleTheaterScan(w, r)
	case "media_lib/scan/status":
		s.handleTheaterScanStatus(w, r)
	case "media_lib/dir_valid/check":
		s.writeOK(w, map[string]any{})
	case "media_lib/get_user_list":
		s.mu.Lock()
		users := s.theater.users
		s.mu.Unlock()
		s.writeOK(w, map[string]any{"user_info_arr": users})
	case "media_lib/init_user_permission":
		s.writeOK(w, map[string]any{})
	case "user_manage/get":
		uid, _ := strconv.Atoi(r.URL.Query().Get("uid"))
		s.mu.Lock()
		perms := s.theater.permissions[uid]
		s.mu.Unlock()
		s.writeOK(w, map[string]any{"user_media_lib_permission_arr": perms})
	case "user_manage/modify":
		s.handleTheaterUserModify(w, r)
	case "preferences/all":
		s.mu.Lock()
		prefs := s.theater.preferences
		s.mu.Unlock()
		s.writeOK(w, prefs)
	case "preferences/menus", "preferences/homepage", "preferences/card":
		s.handleTheaterPreferences(w, r, strings.TrimPrefix(path, "preferences/"))
	case "data_source/get_config":
		s.mu.Lock()
		cfg := s.theater.dataSource
		s.mu.Unlock()
		s.writeOK(w, cfg)
	case "data_source/modify_config":
		s.handleTheaterDataSource(w, r)
	case "data_source/get_host":
		s.mu.Lock()
		host := s.theater.host
		s.mu.Unlock()
		s.writeOK(w, map[string]any{"host": host})
	case "data_source/set_host":
		s.handleTheaterHost(w, r)
	case "data_source/tmdb/get":
		s.mu.Lock()
		tmdb := s.theater.tmdb
		s.mu.Unlock()
		s.writeOK(w, tmdb)
	case "data_source/tmdb/modify":
		s.handleTheaterTMDB(w, r)
	case "data_source/tmdb/del_key":
		s.mu.Lock()
		s.theater.tmdb = map[string]any{"tmdb_set": map[string]any{"api_secret_key": ""}}
		s.mu.Unlock()
		s.writeOK(w, map[string]any{})
	case "skipper/status":
		s.mu.Lock()
		sk := s.theater.skipper
		s.mu.Unlock()
		s.writeOK(w, sk)
	case "all":
		s.handleTheaterVideos(w, r, s.theaterVideoSnapshot(func(st *theaterState) []map[string]any { return st.videos }))
	case "recently_played/get":
		s.handleTheaterVideos(w, r, s.theaterVideoSnapshot(func(st *theaterState) []map[string]any { return st.recentlyPlayed }))
	case "recently_update/get":
		s.handleTheaterVideos(w, r, s.theaterVideoSnapshot(func(st *theaterState) []map[string]any { return st.recentlyUpdated }))
	case "recently_played/delete":
		s.mu.Lock()
		s.theater.recentlyPlayed = []map[string]any{}
		s.mu.Unlock()
		s.writeOK(w, map[string]any{})
	case "recently_played/mark":
		s.writeOK(w, map[string]any{})
	case "collection/getCollectionList":
		s.handleTheaterCollectionList(w, r)
	case "collection/getCollectionContent":
		s.handleTheaterVideos(w, r, s.theaterVideoSnapshot(func(st *theaterState) []map[string]any { return st.videos }))
	case "collection/createCollection":
		s.handleTheaterCollectionCreate(w, r)
	case "collection/renameCollection":
		s.handleTheaterCollectionRename(w, r)
	case "collection/deleteCollection":
		s.handleTheaterCollectionDelete(w, r)
	case "collection/empty":
		s.mu.Lock()
		s.theater.collections = nil
		s.mu.Unlock()
		s.writeOK(w, map[string]any{})
	case "collection/addToCollection", "collection/bulkAddToCollection",
		"collection/removeFromCollection", "collection/modifyCollection":
		s.writeOK(w, map[string]any{})
	case "search":
		s.handleTheaterSearch(w, r)
	default:
		s.Error(w, 404, "not found")
	}
}

// writeOK writes a success envelope with data.
func (s *Server) writeOK(w http.ResponseWriter, data any) {
	writeEnvelope(w, 200, "success", data, s.elapsed())
}

// decodeBody decodes the request body into out.
func decodeBody(r *http.Request, out any) error {
	return json.NewDecoder(r.Body).Decode(out)
}

func (s *Server) handleTheaterLibraries(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	libs := append([]map[string]any(nil), s.theater.libraries...)
	s.mu.Unlock()
	s.writeOK(w, map[string]any{"douban_recognize": false, "media_lib_set_arr": libs})
}

func (s *Server) handleTheaterLibrary(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.URL.Query().Get("media_lib_set_id"))
	s.mu.Lock()
	var lib map[string]any
	for _, l := range s.theater.libraries {
		if l["media_lib_set_id"] == id {
			lib = l
			break
		}
	}
	s.mu.Unlock()
	if lib == nil {
		s.Error(w, 1508, "Resource does not exist")
		return
	}
	permissions := []map[string]any{
		{"uid": 1000, "media_lib_set_id": id, "can_view": true, "can_manage": true, "user_media_lib_permission_id": 1},
		{"uid": 1008, "media_lib_set_id": id, "can_view": true, "can_manage": true, "user_media_lib_permission_id": 2},
	}
	s.writeOK(w, map[string]any{
		"media_lib_set":                 lib,
		"media_lib_folder_maps":         map[string]any{},
		"user_media_lib_permission_arr": permissions,
	})
}

func (s *Server) handleTheaterLibraryCreate(w http.ResponseWriter, r *http.Request, modify bool) {
	var req struct {
		MediaLibSet struct {
			ID       int      `json:"media_lib_set_id"`
			Name     string   `json:"media_name"`
			Language string   `json:"language"`
			Folders  []string `json:"media_lib_folder_arr"`
		} `json:"media_lib_set"`
	}
	if err := decodeBody(r, &req); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if modify {
		for _, lib := range s.theater.libraries {
			if lib["media_lib_set_id"] == req.MediaLibSet.ID {
				lib["media_name"] = req.MediaLibSet.Name
				lib["language"] = req.MediaLibSet.Language
				lib["media_lib_folder_arr"] = req.MediaLibSet.Folders
				s.writeOK(w, map[string]any{"media_lib_set_id": req.MediaLibSet.ID, "invalid_paths": nil})
				return
			}
		}
		s.Error(w, 1508, "Resource does not exist")
		return
	}
	s.theater.librarySeq++
	id := s.theater.librarySeq
	lib := map[string]any{
		"media_lib_set_id": id, "media_name": req.MediaLibSet.Name,
		"language":             req.MediaLibSet.Language,
		"media_lib_folder_arr": req.MediaLibSet.Folders,
		"scan_status":          4, "media_lib_content_num": 0, "order_sn": len(s.theater.libraries) + 1,
	}
	s.theater.libraries = append(s.theater.libraries, lib)
	s.writeOK(w, map[string]any{"media_lib_set_id": id, "invalid_paths": nil})
}

func (s *Server) handleTheaterLibraryRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   int    `json:"media_lib_set_id"`
		Name string `json:"media_name"`
	}
	if err := decodeBody(r, &req); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, lib := range s.theater.libraries {
		if lib["media_lib_set_id"] == req.ID {
			lib["media_name"] = req.Name
			s.writeOK(w, map[string]any{"invalid_paths": nil})
			return
		}
	}
	s.Error(w, 1508, "Resource does not exist")
}

func (s *Server) handleTheaterLibraryDelete(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.URL.Query().Get("media_lib_set_id"))
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, lib := range s.theater.libraries {
		if lib["media_lib_set_id"] == id {
			s.theater.libraries = append(s.theater.libraries[:i], s.theater.libraries[i+1:]...)
			s.writeOK(w, map[string]any{})
			return
		}
	}
	s.Error(w, 1508, "Resource does not exist")
}

func (s *Server) handleTheaterScan(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.URL.Query().Get("media_lib_set_id"))
	s.mu.Lock()
	if id > 0 {
		s.theater.scanPolls[id] = 0
	} else {
		for _, lib := range s.theater.libraries {
			libID := lib["media_lib_set_id"].(int)
			s.theater.scanPolls[libID] = 0
		}
	}
	s.mu.Unlock()
	s.writeOK(w, nil)
}

func (s *Server) handleTheaterScanStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	entries := make([]map[string]any, 0, len(s.theater.libraries))
	for _, lib := range s.theater.libraries {
		id := lib["media_lib_set_id"].(int)
		status := 4
		if n, ok := s.theater.scanPolls[id]; ok {
			n++
			s.theater.scanPolls[id] = n
			if n < 2 {
				status = 3
			}
		}
		entries = append(entries, map[string]any{
			"media_lib_set_id": id, "media_name": lib["media_name"],
			"scan_status": status, "scanned_files": 3, "success_files": 3,
			"total_files": 3, "video_count": 3, "video_scraped_count": 3,
			"standalone_video_count": 0, "could_view": true, "custom_cover": "",
		})
	}
	s.mu.Unlock()
	s.writeOK(w, map[string]any{"media_lib_scan_status_arr": entries})
}

func (s *Server) handleTheaterUserModify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UID   int              `json:"uid"`
		Perms []map[string]any `json:"user_media_lib_permission_arr"`
	}
	if err := decodeBody(r, &req); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	s.theater.permissions[req.UID] = req.Perms
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

func (s *Server) handleTheaterPreferences(w http.ResponseWriter, r *http.Request, kind string) {
	var body map[string]any
	if err := decodeBody(r, &body); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	stored := map[string]any{}
	for k, v := range body {
		if k != "app_name" {
			stored[k] = v
		}
	}
	s.theater.preferences[kind] = stored
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

func (s *Server) handleTheaterDataSource(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeBody(r, &body); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	for k, v := range body {
		s.theater.dataSource[k] = v
	}
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

func (s *Server) handleTheaterHost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Host string `json:"host"`
	}
	if err := decodeBody(r, &req); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	s.theater.host = req.Host
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

func (s *Server) handleTheaterTMDB(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Set struct {
			Key string `json:"api_secret_key"`
		} `json:"tmdb_set"`
	}
	if err := decodeBody(r, &req); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	s.theater.tmdb = map[string]any{"tmdb_set": map[string]any{"api_secret_key": req.Set.Key}}
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

// theaterVideoSnapshot copies one video list under the lock, so the handler
// does not read the state while a write mutates it.
func (s *Server) theaterVideoSnapshot(pick func(*theaterState) []map[string]any) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any(nil), pick(&s.theater)...)
}

func (s *Server) handleTheaterVideos(w http.ResponseWriter, r *http.Request, videos []map[string]any) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 200
	}
	start := (page - 1) * size
	if start > len(videos) {
		start = len(videos)
	}
	end := start + size
	if end > len(videos) {
		end = len(videos)
	}
	s.writeOK(w, map[string]any{
		"video_arr":    videos[start:end],
		"total_num":    len(videos),
		"is_last_page": end >= len(videos),
	})
}

func (s *Server) handleTheaterCollectionList(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	collections := append([]map[string]any(nil), s.theater.collections...)
	s.mu.Unlock()
	s.writeOK(w, map[string]any{"collection_list": collections, "total": len(collections), "page": 1})
}

func (s *Server) handleTheaterCollectionCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name      string `json:"name"`
		LibraryID int    `json:"media_lib_set_id"`
	}
	if err := decodeBody(r, &req); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	s.theater.collectionSeq++
	id := s.theater.collectionSeq
	collection := map[string]any{
		"collection_id": id, "name": req.Name, "content_num": 0,
		"still_path": "", "media_lib_set_id": req.LibraryID, "collection_removed": false,
	}
	s.theater.collections = append(s.theater.collections, collection)
	s.mu.Unlock()
	s.writeOK(w, map[string]any{"collection_id": id, "name": req.Name, "collection_removed": false})
}

func (s *Server) handleTheaterCollectionRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   int    `json:"collection_id"`
		Name string `json:"name"`
	}
	if err := decodeBody(r, &req); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	for _, c := range s.theater.collections {
		if c["collection_id"] == req.ID {
			c["name"] = req.Name
			break
		}
	}
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

func (s *Server) handleTheaterCollectionDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID int `json:"collection_id"`
	}
	if err := decodeBody(r, &req); err != nil {
		s.Error(w, 1005, "Parameter error!")
		return
	}
	s.mu.Lock()
	for i, c := range s.theater.collections {
		if c["collection_id"] == req.ID {
			s.theater.collections = append(s.theater.collections[:i], s.theater.collections[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
	s.writeOK(w, map[string]any{})
}

func (s *Server) handleTheaterSearch(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	videos := append([]map[string]any(nil), s.theater.videos...)
	collections := append([]map[string]any(nil), s.theater.collections...)
	s.mu.Unlock()
	s.writeOK(w, map[string]any{
		"movies_list":     map[string]any{"video_arr": videos, "total_num": len(videos), "is_last_page": true},
		"tv_list":         map[string]any{"video_arr": []any{}, "total_num": 0, "is_last_page": true},
		"collection_list": map[string]any{"collection_arr": collections, "total_num": len(collections), "is_last_page": true},
	})
}
