// Package mockugos provides an httptest-based mock of the UGOS Pro API.
//
// It is the single test seam of the SDK: unit tests for the client, domain
// packages, CLI, and MCP server all run against this mock, and nothing else
// talks to the network.
//
// The mock emulates the wire protocol captured from UGOS Pro 1.17.0.0095
// (see docs/api.md and ADR-0001):
//
//   - the {code, msg, data, time} response envelope (HTTP status is always
//     200; the code lives in the envelope);
//   - the RSA login handshake: POST /verify/check returns the RSA-2048 public
//     key in the X-Rsa-Token header (base64 PEM), POST /verify/login accepts
//     an RSA-PKCS1v1.5-encrypted password and returns {token, token_id,
//     public_key, auth_type: "header"};
//   - x-ugreen-token / x-ugreen-security-key header validation on every
//     endpoint except the verify routes;
//   - error codes 1003 (bad credentials), 1010 (token empty), 1024 (auth
//     expired);
//   - pagination via page / page_size query params;
//   - async task endpoints.
//
// Built-in endpoints (paths are relative to the base URL, which ends in
// /ugreen/; every endpoint path carries its API version prefix, /v1/...
// or /v2/..., matching the client's base URL contract):
//
//	POST /v1/verify/check       RSA public key handshake
//	POST /v1/verify/login       credential check, issues a session
//	GET  /v1/verify/heartbeat   public connectivity probe (no auth)
//	GET  /v1/verify/is_login    session check (auth required)
//	PUT  /v1/verify/logout      ends the session (auth required)
//	GET  /v1/sysinfo/machine/common   device identity and hardware (auth required)
//	GET  /v1/firmware/version/is_new  firmware version check (auth required)
//	GET  /v1/firmware/status          firmware update state (auth required)
//	GET  /v1/taskmgr/stat/get_all     live system readings (auth required)
//	GET  /v1/log/query                event/transfer log query (auth required)
//	GET  /v1/log/usersandmodules      log filter metadata (auth required)
//	GET  /v1/log/export               CSV/HTML log export, raw body (auth required)
//	GET  /v1/test/paginated     paginated dataset (see SetPaginatedData)
//	POST /v1/test/task          creates an async task
//	GET  /v1/test/task/status   polls a task's status
//
// Tests register additional endpoints with Handle (auth required) or
// HandlePublic (no auth — for transport tests that don't need a session,
// such as TLS and header tests). The response shapes of the paginated and
// task endpoints are the mock's contract — they are provisional until the
// real shapes are captured and verified (S1+), at which point the mock is
// updated as the single source of wire-protocol truth.
package mockugos

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// basePath is the version-less API prefix of the real NAS:
// https://<host>:9443/ugreen/. Every endpoint path carries its version
// prefix (/v1/..., /v2/..., or the Photos app's /v5/...), matching the client's base URL contract.
const basePath = "/ugreen/"

// v2BasePath is the v2 API prefix of the real NAS:
// https://<host>:9443/ugreen/v2/. The filemgr endpoints (list, create,
// move/copy, delete, rename, download) live under v2; the upload and the
// validator endpoints stay under v1.
const v2BasePath = "/ugreen/v2/"

// v5BasePath is the Photos app's API prefix, https://<host>:9443/ugreen/v5/.
// The Photos library, album, folder, and settings endpoints live under it.
const v5BasePath = "/ugreen/v5/"

// The mock's own code for wrong methods. The UGOS protocol error codes
// (1003, 1010, 1024, 404) are the client package's exported constants
// (client.CodeBadCredentials, client.CodeTokenEmpty,
// client.CodeAuthExpired, client.CodeNotFound).
const codeMethodNotAllowed = 405

// Server is an httptest-based mock of the UGOS Pro API.
type Server struct {
	t   *testing.T
	srv *httptest.Server

	mu              sync.Mutex
	started         time.Time
	key             *rsa.PrivateKey
	checkKey        *rsa.PrivateKey   // /verify/check key override, nil = key
	users           map[string]string // username -> password
	sessions        map[string]*session
	authType        string // login response auth_type, "header" by default
	ttl             time.Duration
	routes          map[string]http.HandlerFunc
	publicRoutes    map[string]http.HandlerFunc
	datasets        map[string][]json.RawMessage
	publicDatasets  map[string][]json.RawMessage
	tasks           map[string]*Task
	taskSeq         int
	taskStatusCount int // /test/task/status requests served
	taskListCount   int // /v1/desktop/task/list requests served

	systemVersion string // UGOS version reported by the system endpoints, default "1.17.0.0095"

	firmwareVersion map[string]any // /firmware/version/is_new data, default the captured shape

	machineInfoErrCode     int // when != 0, /sysinfo/machine/common fails with this code
	machineInfoErrMsg      string
	firmwareVersionErrCode int // when != 0, /firmware/version/is_new fails with this code
	firmwareVersionErrMsg  string
	firmwareStatusErrCode  int // when != 0, /firmware/status fails with this code
	firmwareStatusErrMsg   string
	liveStatsErrCode       int // when != 0, /taskmgr/stat/get_all fails with this code
	liveStatsErrMsg        string

	heartbeatHdr     http.Header // headers of the last /verify/heartbeat request
	heartbeatErrCode int         // when != 0, /verify/heartbeat fails with this code
	heartbeatErrMsg  string

	isLoginErrCode int // when != 0, /verify/is_login fails with this code
	isLoginErrMsg  string
	logoutErrCode  int // when != 0, /verify/logout fails with this code
	logoutErrMsg   string

	loginCount int             // /verify/login requests served
	loginDelay time.Duration   // /verify/login response delay
	loginBlock <-chan struct{} // when != nil, /verify/login waits on it before responding

	authExpiredCount int // requests rejected with 1024

	requestCount int // all requests served, counting prefix-less ones

	volumes           []map[string]any // /storage/volume/list data, default one volume
	volumeSeq         int              // next auto-generated volume number ("Volume N")
	volumeCreateCount int              // /storage/volume/createWithPool requests served
	volumeDeleteCount int              // /storage/volume/delete requests served

	volumeListErrCode   int // when != 0, /storage/volume/list fails with this code
	volumeListErrMsg    string
	volumeNameErrCode   int // when != 0, /storage/volume/name fails with this code
	volumeNameErrMsg    string
	volumeCreateErrCode int // when != 0, /storage/volume/createWithPool fails with this code
	volumeCreateErrMsg  string
	volumeDeleteErrCode int // when != 0, /storage/volume/delete fails with this code
	volumeDeleteErrMsg  string
	volumeUsageErrCode  int // when != 0, /storage/volume/spaceUsage fails with this code
	volumeUsageErrMsg   string

	files        map[string]map[string]any // path -> file entry (filemgr)
	fileContents map[string][]byte         // path -> file bytes (upload/download)
	downloads    map[string]string         // addPathsTask task_uuid -> path
	dlSeq        int
	dlTokens     map[string]string // download token -> path
	dlTokenSeq   int

	apps map[string]map[string]any // appId -> app entry (App Center)

	userEntries  map[int]map[string]any // uid -> user entry (Control Panel User Management)
	userSeq      int                    // next uid assigned by user/create
	userCounts   map[string]int         // user endpoint request counts, for tests
	userLastBody map[string]string      // last request body per user endpoint, for tests
	userErrors   map[string]userErr     // per-endpoint failure knobs, for tests

	groupEntries  map[int]map[string]any // gid -> group entry (Control Panel User Groups)
	groupSeq      int                    // next gid assigned by group/create
	groupCounts   map[string]int         // group endpoint request counts, for tests
	groupLastBody map[string]string      // last request body per group endpoint, for tests
	groupErrors   map[string]groupErr    // per-endpoint failure knobs, for tests

	iscsiLUNs      map[int]map[string]any // id -> LUN entry (SAN Manager)
	iscsiLUNSeq    int                    // next id assigned by a LUN create
	iscsiGroups    map[int]map[string]any // id -> initiator group entry
	iscsiGroupSeq  int                    // next id assigned by a group create
	iscsiTargets   map[int]map[string]any // id -> target entry
	iscsiTargetSeq int                    // next id assigned by a target create
	iscsiSettings  map[string]any         // /iscsi/setting data
	iscsiCounts    map[string]int         // endpoint request counts, for tests
	iscsiLastBody  map[string]string      // last request body per endpoint, for tests
	iscsiLastQuery map[string]url.Values  // last query per endpoint, for tests
	iscsiErrors    map[string]iscsiErr    // per-endpoint failure knobs, for tests

	networkIfaces    map[string]map[string]any // interface name -> interface (control panel Network)
	networkSettings  map[string]any            // /network/general/get data
	networkGateways  map[string]any            // /network/general/gateway_get data
	networkIPv6      map[string]any            // /network/ipv6/nominate data
	networkCounts    map[string]int            // endpoint request counts, for tests
	networkLastBody  map[string]string         // last request body per endpoint, for tests
	networkLastQuery map[string]url.Values     // last query per endpoint, for tests
	networkErrors    map[string]networkErr     // per-endpoint failure knobs, for tests

	shareEntries   map[int]map[string]any    // id -> share entry (file manager)
	shareSeq       int                       // next id assigned by createShareFolder
	shareACLs      map[string]map[string]int // path -> "type:name" -> permission mask
	shareCounts    map[string]int            // share endpoint request counts, for tests
	shareLastBody  map[string]string         // last request body per share endpoint, for tests
	shareLastQuery map[string]url.Values     // last query per share endpoint, for tests
	shareErrors    map[string]shareErr       // per-endpoint failure knobs, for tests

	snapshotFolders   map[string][]map[string]any    // "home"/"share" -> folders
	snapshotEntries   map[int]map[int]map[string]any // folder id -> snapshot id -> entry
	snapshotSeq       int                            // next snapshot id assigned by create
	snapshotCounts    map[string]int                 // snapshot endpoint request counts, for tests
	snapshotLastBody  map[string]string              // last request body per snapshot endpoint, for tests
	snapshotLastQuery map[string]url.Values          // last query per snapshot endpoint, for tests
	snapshotErrors    map[string]snapshotErr         // per-endpoint failure knobs, for tests

	downloadRunning   []map[string]any       // running download tasks (getListV3)
	downloadCompleted []map[string]any       // finished download tasks (complete/getListV2)
	downloadPath      map[string]any         // download/getPath data
	downloadSpeed     map[string]any         // download/globalSpeed data
	downloadSeq       int                    // next numeric download id assigned by add
	downloadCounts    map[string]int         // endpoint request counts, for tests
	downloadLastForm  map[string]url.Values  // last multipart form per endpoint, for tests
	downloadLastQuery map[string]url.Values  // last query per endpoint, for tests
	downloadErrors    map[string]downloadErr // per-endpoint failure knobs, for tests
	downloadOmitTotal bool                   // omit the listings' total field, for tests
	downloadOmitAddID bool                   // omit the add response id/task_id, for tests
	downloadHideAdded bool                   // keep a newly added task out of the listings, for tests
	downloadHidden    []map[string]any       // tasks added but not yet listed, for tests

	photos photoState // Photos app state

	theater theaterState // Theater app state
	recycle recycleState // Recycle Bin state

	syncbackupGeneral       map[string]any
	syncbackupWarnings      []map[string]any
	syncbackupLogLevel      int
	syncbackupConnections   []map[string]any
	syncbackupTasks         []map[string]any
	syncbackupDetails       map[int]map[string]any
	syncbackupPools         []map[string]any
	syncbackupPathResults   []map[string]any
	syncbackupTaskLogs      []map[string]any
	syncbackupTransferLogs  []map[string]any
	syncbackupOperationLogs []map[string]any
	syncbackupDeviceSN      string
	syncbackupAPIKey        string
	syncbackupRelay         map[string]any
	syncbackupCounts        map[string]int
	syncbackupLastQuery     map[string]url.Values
	syncbackupLastBody      map[string]string
	syncbackupErrors        map[string]syncBackupErr

	appStates map[string]map[string]any // appId -> workflow state (app/states)

	appListCount      int    // /v1/app/list requests served
	appListLastBody   string // last /v1/app/list request body, for tests
	appInfoCount      int    // /v1/app/info requests served
	appPreCheckCount  int    // /v1/app/preCheckInstall requests served
	appInstallCount   int    // /v1/app/install requests served
	appUninstallCount int    // /v1/app/uninstall requests served
	appCtlCount       int    // /v1/app/ctl requests served
	appStatusCount    int    // /v1/app/service/status requests served
	appStatesCount    int    // /v1/app/states requests served

	appListErrCode      int // when != 0, /v1/app/list fails with this code
	appListErrMsg       string
	appInfoErrCode      int // when != 0, /v1/app/info fails with this code
	appInfoErrMsg       string
	appPreCheckErrCode  int // when != 0, /v1/app/preCheckInstall fails with this code
	appPreCheckErrMsg   string
	appInstallErrCode   int // when != 0, /v1/app/install fails with this code
	appInstallErrMsg    string
	appUninstallErrCode int // when != 0, /v1/app/uninstall fails with this code
	appUninstallErrMsg  string
	appCtlErrCode       int // when != 0, /v1/app/ctl fails with this code
	appCtlErrMsg        string
	appStatusErrCode    int // when != 0, /v1/app/service/status fails with this code
	appStatusErrMsg     string
	appStatesErrCode    int // when != 0, /v1/app/states fails with this code
	appStatesErrMsg     string

	eventLogs           []map[string]any // event log entries (log_type absent/0)
	transferLogs        []map[string]any // transfer log entries (log_type 1)
	logUsers            []string         // /v1/log/usersandmodules users
	logModules          []string         // /v1/log/usersandmodules event modules
	logTransferModules  []string         // /v1/log/usersandmodules transfer modules
	logQueryCount       int              // /v1/log/query requests served
	logLastQuery        url.Values       // last /v1/log/query query params, for tests
	logFiltersCount     int              // /v1/log/usersandmodules requests served
	logFiltersLastQuery url.Values       // last /v1/log/usersandmodules query params, for tests
	logExportCount      int              // /v1/log/export requests served
	logExportLastQuery  url.Values       // last /v1/log/export query params, for tests
	logQueryErrCode     int              // when != 0, /v1/log/query fails with this code
	logQueryErrMsg      string
	logFiltersErrCode   int // when != 0, /v1/log/usersandmodules fails with this code
	logFiltersErrMsg    string
	logExportErrCode    int // when != 0, /v1/log/export fails with this code
	logExportErrMsg     string

	fileUploadCount   int // /v1/filemgr/fileUploadV2 requests served
	fileDeleteCount   int // /v2/filemgr/delPaths requests served
	fileCreateCount   int // /v2/filemgr/createFolder requests served
	fileMoveCount     int // /v2/filemgr/cpOrMvPath requests served
	fileDownloadCount int // /v2/filemgr/downloadFile requests served

	fileListErrCode       int // when != 0, /v2/filemgr/getDirFileListV2 fails with this code
	fileListErrMsg        string
	fileNumericIcon       bool // when true, listings send numeric icon/is_net_mount_point values
	fileCreateErrCode     int  // when != 0, /v2/filemgr/createFolder fails with this code
	fileCreateErrMsg      string
	fileMoveErrCode       int // when != 0, /v2/filemgr/cpOrMvPath fails with this code
	fileMoveErrMsg        string
	fileDeleteErrCode     int // when != 0, /v2/filemgr/delPaths fails with this code
	fileDeleteErrMsg      string
	fileRenameErrCode     int // when != 0, /v2/filemgr/rename fails with this code
	fileRenameErrMsg      string
	fileUploadErrCode     int // when != 0, /v1/filemgr/fileUploadV2 fails with this code
	fileUploadErrMsg      string
	fileDlTokenErrCode    int // when != 0, addPathsTask/getDownloadToken fail with this code
	fileDlTokenErrMsg     string
	fileDownloadErrCode   int // when != 0, /v2/filemgr/downloadFile fails with this code
	fileDownloadErrMsg    string
	filePathExistErrCode  int // when != 0, /v1/filemgr/pathExist fails with this code
	filePathExistErrMsg   string
	fileGetVolumesErrCode int // when != 0, /v1/filemgr/getVolumes fails with this code
	fileGetVolumesErrMsg  string
	fileFreeSizeErrCode   int // when != 0, /v1/filemgr/getPathFreeSize fails with this code
	fileFreeSizeErrMsg    string
	fileDetermineErrCode  int // when != 0, /v1/filemgr/determinePath fails with this code
	fileDetermineErrMsg   string
	taskListErrCode       int // when != 0, /v1/desktop/task/list fails with this code
	taskListErrMsg        string
	taskCountErrCode      int // when != 0, /v1/desktop/task/count fails with this code
	taskCountErrMsg       string
}

// session is an issued login session. user is the session's username,
// needed by password-protected operations (e.g. volume deletion, which
// validates the submitted password against the session's user).
type session struct {
	token   string
	tokenID string
	user    string
	expires time.Time
}

// New starts a mock server. The server is closed automatically when the
// test finishes.
func New(t *testing.T) *Server {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("mockugos: generate RSA key: %v", err)
	}
	s := &Server{
		t:               t,
		started:         time.Now(),
		key:             key,
		users:           make(map[string]string),
		sessions:        make(map[string]*session),
		ttl:             time.Hour,
		routes:          make(map[string]http.HandlerFunc),
		publicRoutes:    make(map[string]http.HandlerFunc),
		datasets:        make(map[string][]json.RawMessage),
		publicDatasets:  make(map[string][]json.RawMessage),
		tasks:           make(map[string]*Task),
		systemVersion:   systemVersion,
		firmwareVersion: firmwareVersionData,
		volumes:         defaultVolumes(),
		volumeSeq:       2, // the default volume is "Volume 1", so the next is "Volume 2"
		files:           defaultFiles(),
		fileContents:    map[string][]byte{"/volume1/ugtest16/hello.txt": []byte("hello ugreen\n")},
		downloads:       make(map[string]string),
		dlTokens:        make(map[string]string),
		apps:            defaultApps(),
		appStates:       map[string]map[string]any{},

		userEntries:  defaultUsers(),
		userSeq:      1002,
		userCounts:   make(map[string]int),
		userLastBody: make(map[string]string),
		userErrors:   make(map[string]userErr),

		groupEntries:  defaultGroups(),
		groupSeq:      1002,
		groupCounts:   make(map[string]int),
		groupLastBody: make(map[string]string),
		groupErrors:   make(map[string]groupErr),

		iscsiLUNs:      defaultISCSILUNs(),
		iscsiLUNSeq:    2,
		iscsiGroups:    defaultISCSIGroups(),
		iscsiGroupSeq:  2,
		iscsiTargets:   defaultISCSITargets(),
		iscsiTargetSeq: 2,
		iscsiSettings:  defaultISCSISettings(),
		iscsiCounts:    make(map[string]int),
		iscsiLastBody:  make(map[string]string),
		iscsiLastQuery: make(map[string]url.Values),
		iscsiErrors:    make(map[string]iscsiErr),

		networkIfaces:    defaultNetworkInterfaces(),
		networkSettings:  defaultNetworkSettings(),
		networkGateways:  defaultNetworkGateways(),
		networkIPv6:      defaultNetworkIPv6(),
		networkCounts:    make(map[string]int),
		networkLastBody:  make(map[string]string),
		networkLastQuery: make(map[string]url.Values),
		networkErrors:    make(map[string]networkErr),

		shareEntries:   defaultShares(),
		shareSeq:       9,
		shareACLs:      defaultShareACLs(),
		shareCounts:    make(map[string]int),
		shareLastBody:  make(map[string]string),
		shareLastQuery: make(map[string]url.Values),
		shareErrors:    make(map[string]shareErr),

		snapshotFolders:   defaultSnapshotFolders(),
		snapshotEntries:   defaultSnapshots(),
		snapshotSeq:       1000,
		snapshotCounts:    make(map[string]int),
		snapshotLastBody:  make(map[string]string),
		snapshotLastQuery: make(map[string]url.Values),
		snapshotErrors:    make(map[string]snapshotErr),

		downloadRunning:   defaultRunningDownloads(),
		downloadHidden:    []map[string]any{},
		downloadCompleted: defaultCompletedDownloads(),
		downloadPath:      defaultDownloadPath(),
		downloadSpeed:     defaultDownloadSpeed(),
		downloadSeq:       2, // the default tasks are 1 and 2, so the next is 3
		downloadCounts:    make(map[string]int),
		downloadLastForm:  make(map[string]url.Values),
		downloadLastQuery: make(map[string]url.Values),
		downloadErrors:    make(map[string]downloadErr),

		photos: defaultPhotoState(),

		theater: defaultTheaterState(),
		recycle: defaultRecycleState(),

		syncbackupGeneral:       defaultSyncBackupGeneral(),
		syncbackupWarnings:      []map[string]any{},
		syncbackupLogLevel:      1,
		syncbackupConnections:   defaultSyncBackupConnections(),
		syncbackupTasks:         defaultSyncBackupTasks(),
		syncbackupDetails:       defaultSyncBackupDetail(),
		syncbackupPools:         defaultSyncBackupPools(),
		syncbackupTaskLogs:      defaultSyncBackupTaskLogs(),
		syncbackupTransferLogs:  defaultSyncBackupTransferLogs(),
		syncbackupOperationLogs: defaultSyncBackupOperationLogs(),
		syncbackupDeviceSN:      "0123456789ABCDEF",
		syncbackupAPIKey:        "test-syncthing-api-key",
		syncbackupRelay:         map[string]any{"server": "relay.example", "tips": "ba908e9895097b0b640a181e1b3150c1"},
		syncbackupCounts:        make(map[string]int),
		syncbackupLastQuery:     make(map[string]url.Values),
		syncbackupLastBody:      make(map[string]string),
		syncbackupErrors:        make(map[string]syncBackupErr),

		eventLogs:          defaultEventLogs(),
		transferLogs:       defaultTransferLogs(),
		logUsers:           []string{"admin", "agent"},
		logModules:         []string{"login", "storage_manager", "app_center", "snapshot", "file_manager"},
		logTransferModules: []string{"samba", "ftp", "webdav"},
	}
	s.srv = httptest.NewTLSServer(http.HandlerFunc(s.serveHTTP))
	t.Cleanup(s.Close)
	return s
}

// URL returns the mock's base URL, e.g. https://127.0.0.1:PORT/ugreen/.
func (s *Server) URL() string {
	return s.srv.URL + basePath
}

// Client returns an *http.Client configured to trust the mock's TLS
// certificate.
func (s *Server) Client() *http.Client {
	return s.srv.Client()
}

// Close shuts the mock server down.
func (s *Server) Close() {
	s.srv.Close()
}

// SetUser registers a username/password pair accepted by /verify/login.
func (s *Server) SetUser(username, password string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users[username] = password
}

// SetAuthType overrides the auth_type field of the /verify/login response
// (default "header"). It exists to test how clients handle other auth
// types.
func (s *Server) SetAuthType(authType string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.authType = authType
}

// ExpireSessions invalidates all issued sessions immediately.
func (s *Server) ExpireSessions() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sess := range s.sessions {
		sess.expires = time.Now().Add(-time.Second)
	}
}

// Handle registers a handler for a path relative to the base URL, e.g.
// "/users". The handler runs after x-ugreen-token / x-ugreen-security-key
// validation; use Error to write error envelopes.
func (s *Server) Handle(path string, h http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes[strings.TrimPrefix(path, "/")] = h
}

// HandlePublic registers a handler for a path relative to the base URL that
// skips auth validation. It exists for transport tests that don't need a
// session (TLS, headers, envelope); the real NAS has no public routes
// beyond the verify endpoints.
func (s *Server) HandlePublic(path string, h http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.publicRoutes[strings.TrimPrefix(path, "/")] = h
}

// HeartbeatHeaders returns the request headers of the last
// /verify/heartbeat request, for tests asserting the probe carries no auth
// headers. Returns nil if no heartbeat request was made.
func (s *Server) HeartbeatHeaders() http.Header {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.heartbeatHdr.Clone()
}

// SetHeartbeatError makes /verify/heartbeat fail with the given UGOS error
// code and message. Pass code 0 to restore success.
func (s *Server) SetHeartbeatError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heartbeatErrCode = code
	s.heartbeatErrMsg = msg
}

// SetIsLoginError makes /verify/is_login fail with the given UGOS error
// code and message. Pass code 0 to restore success.
func (s *Server) SetIsLoginError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isLoginErrCode = code
	s.isLoginErrMsg = msg
}

// SetLogoutError makes /verify/logout fail with the given UGOS error code
// and message without revoking the session. Pass code 0 to restore
// success.
func (s *Server) SetLogoutError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logoutErrCode = code
	s.logoutErrMsg = msg
}

// SetSystemVersion overrides the UGOS version reported by the system
// endpoints (default "1.17.0.0095", mirroring system.SupportedVersion).
// Version-contract tests use it to simulate a NAS running a different
// build.
func (s *Server) SetSystemVersion(v string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.systemVersion = v
}

// SetFirmwareVersion overrides the /firmware/version/is_new data
// (default: the captured shape — current 117000095, publish 119010126,
// has_version true). Tests use it to simulate a NAS without an available
// update.
func (s *Server) SetFirmwareVersion(current, publish int, has bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.firmwareVersion = map[string]any{
		"current_version": current,
		"publish_version": publish,
		"has_version":     has,
	}
}

// SetMachineInfoError makes /sysinfo/machine/common fail with the given
// UGOS error code and message. Pass code 0 to restore success.
func (s *Server) SetMachineInfoError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.machineInfoErrCode = code
	s.machineInfoErrMsg = msg
}

// SetFirmwareVersionError makes /firmware/version/is_new fail with the
// given UGOS error code and message. Pass code 0 to restore success.
func (s *Server) SetFirmwareVersionError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.firmwareVersionErrCode = code
	s.firmwareVersionErrMsg = msg
}

// SetFirmwareStatusError makes /firmware/status fail with the given UGOS
// error code and message. Pass code 0 to restore success.
func (s *Server) SetFirmwareStatusError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.firmwareStatusErrCode = code
	s.firmwareStatusErrMsg = msg
}

// SetLiveStatsError makes /taskmgr/stat/get_all fail with the given UGOS
// error code and message. Pass code 0 to restore success.
func (s *Server) SetLiveStatsError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.liveStatsErrCode = code
	s.liveStatsErrMsg = msg
}

// LoginCount returns how many /verify/login requests the mock has served.
// Re-auth tests use it to assert single-flight: N concurrent requests
// after an expiry must share one re-login.
func (s *Server) LoginCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loginCount
}

// AuthExpiredCount returns how many requests were rejected with 1024 (auth
// expired). Re-auth single-flight tests use it to wait until every
// concurrent request has hit the expired session before releasing the
// held re-login.
func (s *Server) AuthExpiredCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.authExpiredCount
}

// RequestCount returns how many requests the mock has served in total,
// including the verify endpoints and prefix-less ones. Validation tests
// use it to assert a failed validation sent no request at all.
func (s *Server) RequestCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requestCount
}

// SetLoginDelay makes /verify/login take the given time before responding.
// Re-auth tests use it to keep a re-login in flight while concurrent
// requests arrive.
func (s *Server) SetLoginDelay(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loginDelay = d
}

// SetLoginBlock makes /verify/login wait on the given channel before
// responding. Re-auth single-flight tests use it to hold a re-login in
// flight deterministically — no timing window — and release it by closing
// the channel.
func (s *Server) SetLoginBlock(block <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loginBlock = block
}

// Error writes an error envelope with the given UGOS error code and message.
func (s *Server) Error(w http.ResponseWriter, code int, msg string) {
	writeEnvelope(w, code, msg, nil, s.elapsed())
}

// ErrorWithStatus writes an error envelope with the given HTTP status,
// code, and message. The real NAS normally answers HTTP 200 with the code
// in the envelope; this exists for the client's defensive handling of HTTP
// error statuses that still carry an envelope (e.g. HTTP 400 + code 1005).
func (s *Server) ErrorWithStatus(w http.ResponseWriter, httpStatus, code int, msg string) {
	writeEnvelopeStatus(w, httpStatus, code, msg, nil, "", s.elapsed())
}

// ErrorDebug writes an error envelope with the given UGOS error code,
// message, and debug field.
func (s *Server) ErrorDebug(w http.ResponseWriter, code int, msg, debug string) {
	writeEnvelopeDebug(w, code, msg, nil, debug, s.elapsed())
}

// Success writes a success envelope (code 200, msg "success") with the given
// data. Handlers registered with Handle use it to respond.
func (s *Server) Success(w http.ResponseWriter, data any) {
	writeEnvelope(w, 200, "success", data, s.elapsed())
}

// failIfSet writes the error envelope when a failure knob is set (code !=
// 0) and reports whether it did. The failure knobs (SetHeartbeatError,
// SetIsLoginError, SetLogoutError) share this shape.
func (s *Server) failIfSet(w http.ResponseWriter, code int, msg string) bool {
	if code == 0 {
		return false
	}
	s.Error(w, code, msg)
	return true
}

// elapsed returns the seconds since the server started, the mock's stand-in
// for the real NAS's per-request elapsed time (a float, as captured).
func (s *Server) elapsed() float64 {
	return time.Since(s.started).Seconds()
}

// serveHTTP routes requests. Paths must carry the version-less /ugreen/
// prefix plus an API version prefix (/v1/..., /v2/..., or the Photos app's
// /v5/...), as the real NAS requires: captured traffic always carries one of
// those prefixes, and there are no version-less API requests on the wire.
// Unknown paths answer with a bare HTTP 404 and an empty body, mirroring
// the real NAS (captured from UGOS Pro 1.17.0.0095): the envelope is not
// used for routing failures.
func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requestCount++
	s.mu.Unlock()
	// The version prefix is part of the endpoint path: /ugreen/v1/... and
	// /ugreen/v2/... both route under the version-less base. A path
	// without a version prefix is not a real API request, so it 404s like
	// the real NAS.
	path := r.URL.Path
	isV5 := false
	switch {
	case strings.HasPrefix(path, basePath+"v1/"):
		path = strings.TrimPrefix(path, basePath+"v1/")
	case strings.HasPrefix(path, v2BasePath):
		path = strings.TrimPrefix(path, v2BasePath)
	case strings.HasPrefix(path, v5BasePath):
		path = strings.TrimPrefix(path, v5BasePath)
		isV5 = true
	default:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	switch path {
	case "verify/check":
		s.handleCheck(w, r)
		return
	case "verify/login":
		s.handleLogin(w, r)
		return
	case "verify/heartbeat":
		s.handleHeartbeat(w, r)
		return
	case "verify/is_login":
		s.handleIsLogin(w, r)
		return
	case "verify/logout":
		s.handleLogout(w, r)
		return
	}
	s.mu.Lock()
	pubH, pubOK := s.publicRoutes[path]
	_, pubData := s.publicDatasets[path]
	s.mu.Unlock()
	if pubOK {
		pubH(w, r)
		return
	}
	if pubData {
		s.handlePaginated(w, r, path)
		return
	}
	// The download endpoint is token-authenticated, not session-authenticated:
	// the real NAS serves the file bytes to a request carrying only the query
	// token (verified from UGOS Pro 1.17.0.0095), so it is routed before the
	// session check.
	if path == "filemgr/downloadFile" {
		s.handleFileDownload(w, r)
		return
	}
	if _, ok := s.requireAuth(w, r); !ok {
		return
	}
	if isV5 {
		s.servePhoto(w, r, path)
		return
	}
	if strings.HasPrefix(path, "video/") {
		s.serveTheater(w, r, path)
		return
	}
	if s.handleRecycle(w, r, path) {
		return
	}
	// Connection creation is protocol-scoped: /v1/web/sync/<protocol>/connection/create.
	if strings.HasPrefix(path, "web/sync/") && strings.HasSuffix(path, "/connection/create") {
		s.handleSyncBackupConnectionCreate(w, r, path)
		return
	}
	if strings.HasPrefix(path, "user/uid/") {
		s.handleUserGet(w, r, path)
		return
	}
	if strings.HasPrefix(path, "group/info/") {
		s.handleGroupGet(w, r, path)
		return
	}
	if strings.HasPrefix(path, "snapshot/folder/") {
		s.handleSnapshotFolders(w, r, strings.TrimPrefix(path, "snapshot/folder/"))
		return
	}
	switch path {
	case "test/task":
		s.handleTaskCreate(w, r)
		return
	case "test/task/status":
		s.handleTaskStatus(w, r)
		return
	case "sysinfo/machine/common":
		s.handleMachineCommon(w, r)
		return
	case "firmware/version/is_new":
		s.handleFirmwareVersion(w, r)
		return
	case "firmware/status":
		s.handleFirmwareStatus(w, r)
		return
	case "taskmgr/stat/get_all":
		s.handleLiveStats(w, r)
		return
	case "storage/volume/list":
		s.handleVolumeList(w, r)
		return
	case "storage/volume/name":
		s.handleVolumeName(w, r)
		return
	case "storage/volume/createWithPool":
		s.handleVolumeCreate(w, r)
		return
	case "storage/volume/delete":
		s.handleVolumeDelete(w, r)
		return
	case "storage/volume/spaceUsage":
		s.handleVolumeUsage(w, r)
		return
	case "filemgr/getDirFileListV2":
		s.handleDirFileList(w, r)
		return
	case "filemgr/createFolder":
		s.handleFileCreateFolder(w, r)
		return
	case "filemgr/cpOrMvPath":
		s.handleFileMoveCopy(w, r)
		return
	case "filemgr/delPaths":
		s.handleFileDelete(w, r)
		return
	case "filemgr/rename":
		s.handleFileRename(w, r)
		return
	case "filemgr/fileUploadV2":
		s.handleFileUpload(w, r)
		return
	case "filemgr/addPathsTask":
		s.handleFileAddPathsTask(w, r)
		return
	case "filemgr/getDownloadToken":
		s.handleFileGetDownloadToken(w, r)
		return
	case "filemgr/pathExist":
		s.handleFilePathExist(w, r)
		return
	case "filemgr/getVolumes":
		s.handleFileGetVolumes(w, r)
		return
	case "filemgr/getPathFreeSize":
		s.handleFilePathFreeSize(w, r)
		return
	case "filemgr/determinePath":
		s.handleFileDeterminePath(w, r)
		return
	case "desktop/task/list":
		s.handleTaskList(w, r)
		return
	case "desktop/task/count":
		s.handleTaskCount(w, r)
		return
	case "downloadCenter/download/getPath":
		s.handleDownloadPath(w, r)
		return
	case "downloadCenter/download/globalSpeed":
		s.handleDownloadGlobalSpeed(w, r)
		return
	case "downloadCenter/download/getListV3":
		s.handleDownloadRunning(w, r)
		return
	case "downloadCenter/complete/getListV2":
		s.handleDownloadCompleted(w, r)
		return
	case "downloadCenter/download/add":
		s.handleDownloadAdd(w, r)
		return
	case "downloadCenter/download/deleteTask":
		s.handleDownloadRemove(w, r)
		return
	case "user/list":
		s.handleUserList(w, r)
		return
	case "user/name/check":
		s.handleUserNameCheck(w, r)
		return
	case "user/rule/password":
		s.handleUserPasswordRule(w, r)
		return
	case "user/create":
		s.handleUserCreate(w, r)
		return
	case "user/edit":
		s.handleUserEdit(w, r)
		return
	case "user/delete":
		s.handleUserDelete(w, r)
		return
	case "group/list":
		s.handleGroupList(w, r)
		return
	case "group/create":
		s.handleGroupCreate(w, r)
		return
	case "group/edit":
		s.handleGroupEdit(w, r)
		return
	case "group/delete":
		s.handleGroupDelete(w, r)
		return
	case "iscsi/lun":
		s.handleISCSILUN(w, r)
		return
	case "iscsi/lun/exist":
		s.handleISCSILUNExist(w, r)
		return
	case "iscsi/lun/predict":
		s.handleISCSIPredict(w, r, "lun")
		return
	case "iscsi/lun/page":
		s.handleISCSIPage(w, r)
		return
	case "iscsi/group":
		s.handleISCSIGroup(w, r)
		return
	case "iscsi/group/exist":
		s.handleISCSIGroupExist(w, r)
		return
	case "iscsi/group/bind":
		s.handleISCSIGroupBind(w, r)
		return
	case "iscsi/group/check":
		s.handleISCSIGroupCheck(w, r)
		return
	case "iscsi/group/predict":
		s.handleISCSIPredict(w, r, "group")
		return
	case "iscsi/target":
		s.handleISCSITarget(w, r)
		return
	case "iscsi/target/conn":
		s.handleISCSITargetConn(w, r)
		return
	case "iscsi/target/predict":
		s.handleISCSIPredict(w, r, "target")
		return
	case "iscsi/target/exist":
		s.handleISCSITargetExist(w, r)
		return
	case "iscsi/target/page":
		s.handleISCSIPage(w, r)
		return
	case "iscsi/target/enable":
		s.handleISCSITargetEnable(w, r, true)
		return
	case "iscsi/target/disable":
		s.handleISCSITargetEnable(w, r, false)
		return
	case "iscsi/target/deleteWithLun":
		s.handleISCSITargetDeleteWithLUN(w, r)
		return
	case "iscsi/setting":
		s.handleISCSISetting(w, r)
		return
	case "iscsi/setting/portCheck":
		s.handleISCSIPortCheck(w, r)
		return
	case "network/iface/list":
		s.handleNetworkIfaceList(w, r)
		return
	case "network/iface/set":
		s.handleNetworkIfaceSet(w, r)
		return
	case "network/general/get":
		s.handleNetworkGeneral(w, r, false)
		return
	case "network/general/set":
		s.handleNetworkGeneral(w, r, true)
		return
	case "network/general/gateway_get":
		s.handleNetworkGateways(w, r, false)
		return
	case "network/general/gateway_set":
		s.handleNetworkGateways(w, r, true)
		return
	case "network/ipv6/nominate":
		s.handleNetworkIPv6(w, r)
		return
	case "filemgr/getShareList":
		s.handleShareList(w, r)
		return
	case "filemgr/getShareFolderInfo":
		s.handleShareGet(w, r)
		return
	case "filemgr/createShareFolder":
		s.handleShareCreate(w, r)
		return
	case "filemgr/updateShareFolderInfo":
		s.handleShareUpdate(w, r)
		return
	case "filemgr/pathAcl":
		s.handleShareACL(w, r)
		return
	case "filemgr/modifyPathAlc":
		s.handleShareACLSet(w, r)
		return
	case "filemgr/delSharedFolder":
		s.handleShareDelete(w, r)
		return
	case "snapshot/snapshot":
		s.handleSnapshot(w, r)
		return
	case "snapshot/snapshot/clone":
		s.handleSnapshotClone(w, r)
		return
	case "app/list":
		s.handleAppList(w, r)
		return
	case "app/info":
		s.handleAppInfo(w, r)
		return
	case "app/preCheckInstall":
		s.handleAppPreCheckInstall(w, r)
		return
	case "app/install":
		s.handleAppInstall(w, r)
		return
	case "app/uninstall":
		s.handleAppUninstall(w, r)
		return
	case "app/ctl":
		s.handleAppCtl(w, r)
		return
	case "app/service/status":
		s.handleAppServiceStatus(w, r)
		return
	case "app/states":
		s.handleAppStates(w, r)
		return
	case "log/query":
		s.handleLogQuery(w, r)
		return
	case "log/usersandmodules":
		s.handleLogUsersAndModules(w, r)
		return
	case "log/export":
		s.handleLogExport(w, r)
		return
	case "web/sync/general/get":
		s.handleSyncBackupGeneral(w, r)
		return
	case "web/sync/warn/list":
		s.handleSyncBackupWarnings(w, r)
		return
	case "web/sync/connection/list":
		s.handleSyncBackupConnections(w, r)
		return
	case "web/syncbackup/task/list":
		s.handleSyncBackupTaskList(w, r)
		return
	case "web/syncbackup/task/create":
		s.handleSyncBackupTaskCreate(w, r)
		return
	case "web/syncbackup/task/update":
		s.handleSyncBackupTaskUpdate(w, r)
		return
	case "web/sync/task/detail":
		s.handleSyncBackupTaskDetail(w, r)
		return
	case "web/syncbackup/task/action/start":
		s.handleSyncBackupTaskStart(w, r)
		return
	case "web/syncbackup/task/action/stop":
		s.handleSyncBackupTaskStop(w, r)
		return
	case "web/syncbackup/task/delete":
		s.handleSyncBackupTaskDelete(w, r)
		return
	case "web/sync/taskname/check":
		s.handleSyncBackupTaskNameCheck(w, r)
		return
	case "web/syncbackup/task/path/check":
		s.handleSyncBackupPathCheck(w, r)
		return
	case "web/syncbackup/depend/storage/pool":
		s.handleSyncBackupPools(w, r)
		return
	case "web/sync/log/task/summary":
		s.handleSyncBackupLogSummary(w, r)
		return
	case "web/sync/log/task/list":
		s.handleSyncBackupTaskLogs(w, r)
		return
	case "web/sync/log/transfer/search":
		s.handleSyncBackupTransferLogs(w, r)
		return
	case "web/sync/log/operation/search":
		s.handleSyncBackupOperationLogs(w, r)
		return
	case "web/sync/syncthing/device/sn":
		s.handleSyncBackupDeviceSN(w, r)
		return
	case "sync/syncthing/apiKey":
		s.handleSyncBackupAPIKey(w, r)
		return
	case "web/sync/syncthing/connection/config":
		s.handleSyncBackupRelayConfig(w, r)
		return
	}
	s.handleRoute(w, r, path)
}

// handleRoute dispatches to a registered handler, a paginated dataset, or
// a bare HTTP 404 (mirroring the real NAS, which answers unknown routes
// with HTTP 404 and no envelope). All routes except the verify endpoints
// require a valid session.
func (s *Server) handleRoute(w http.ResponseWriter, r *http.Request, path string) {
	s.mu.Lock()
	h, ok := s.routes[path]
	s.mu.Unlock()
	if ok {
		h(w, r)
		return
	}
	s.mu.Lock()
	_, has := s.datasets[path]
	s.mu.Unlock()
	if has {
		s.handlePaginated(w, r, path)
		return
	}
	w.WriteHeader(http.StatusNotFound)
}

// Task returns the handle of a task created via POST /test/task, or nil if
// no such task exists. Task ids are sequential: "task-1", "task-2", ...
func (s *Server) Task(id string) *Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tasks[id]
}

// LastTaskID returns the id of the most recently created task, or "" when
// no task exists. Tests that create a task through an endpoint (e.g. the
// file move/copy) use it to drive the task to completion.
func (s *Server) LastTaskID() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.taskSeq == 0 {
		return ""
	}
	return fmt.Sprintf("task-%d", s.taskSeq)
}

// TaskStatusCount returns how many /test/task/status requests the mock has
// served. Task polling tests use it to assert Wait polls repeatedly.
func (s *Server) TaskStatusCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.taskStatusCount
}

// TaskListCount returns how many /v1/desktop/task/list requests the mock
// has served. List-based task polling tests use it to assert Wait polls
// repeatedly.
func (s *Server) TaskListCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.taskListCount
}

// newTaskID allocates the next sequential task id.
func (s *Server) newTaskID() string {
	s.taskSeq++
	return fmt.Sprintf("task-%d", s.taskSeq)
}
