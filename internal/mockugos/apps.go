package mockugos

// App-management endpoints of the mock (issue #19), mirroring the shapes
// captured from the real NAS (UGOS Pro 1.17.0.0095): the App Center's
// list, info, pre-check, install, uninstall, start/stop (ctl), and
// service-status endpoints.
//
// Install and uninstall are asynchronous: they answer with a per-app
// result and create a task through the mock's task machinery; the task's
// completion hook flips the app's installed state, so the effect becomes
// visible exactly when the task completes (the client's Wait polls
// GET /v1/app/states).

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/lareira/ugreen-go/client"
)

// defaultApps returns the mock's app catalog: two installed apps and two
// installable ones, in the captured shape (UGOS Pro 1.17.0.0095).
func defaultApps() map[string]map[string]any {
	apps := map[string]map[string]any{}
	apps["com.ugreen.filemgr"] = appEntry("com.ugreen.filemgr", "Files", "category.system.manage", true)
	apps["com.ugreen.photo"] = appEntry("com.ugreen.photo", "Photos", "category.media.manage", true)
	apps["com.ugreen.iscsi"] = appEntry("com.ugreen.iscsi", "SAN Manager", "category.system.tools", true)
	apps["com.ugreen.editor"] = appEntry("com.ugreen.editor", "TextEdit", "category.system.tools", false)
	apps["com.ugreen.docker"] = appEntry("com.ugreen.docker", "Docker", "category.system.tools", false)
	return apps
}

// appEntry builds one app in the captured shape. installed controls the
// install flag, the install path, and the running state.
func appEntry(appID, name, category string, installed bool) map[string]any {
	install := 0
	installPath := ""
	if installed {
		install = 1
		installPath = "/volume1/@appstore"
	}
	return map[string]any{
		"appId": appID, "parentAppID": "", "icon": "/ugreen/static/icons/" + appID + ".png",
		"appType": 1, "arch": "amd64",
		"version": map[string]any{
			"models": []any{}, "buildTime": 1782787298, "size": 9241529,
			"lowVersion": "1.17.0.0020", "beta": false, "recommend": false,
			"importantVersion": 0, "version": "1.11.0.0034", "versionNum": 111000034,
			"gray": false, "dependList": nil, "FromType": 0,
		},
		"localVersion": map[string]any{
			"models": []any{}, "buildTime": 1782787298, "size": 0,
			"lowVersion": "1.17.0.0020", "beta": false, "recommend": false,
			"importantVersion": 0, "version": "1.11.0.0034", "versionNum": 111000034,
			"gray": false, "dependList": nil, "FromType": 1,
		},
		"install": install, "installPath": installPath, "installation_time": 1788271943,
		"isRunning": installed, "daemon": true, "exception": false, "exceptionReason": 0,
		"repairCode": 0, "route": "/" + appID, "open_path": false,
		"serviceName": appID + "_serv.service", "managerType": 0, "removeAble": true,
		"aloneModule": true, "isDockerApp": false, "category": category,
		"i18n": []any{map[string]any{
			"name": name, "description": name + " description", "author": "UGREEN",
			"publisher": "UGREEN", "publisherLink": "https://nas.ugreen.com/",
			"langName": "en-US", "tags": []string{"Utility"},
			"official": "https://nas.ugreen.com/", "help": "", "protocol": "",
			"releaseNote": "", "thumbs": []any{}, "thumbs_app": []any{}, "slogan": "",
		}},
		"dependList": nil, "beDependList": nil,
		"url":       "https://api-eur.ugnas.com/api/system/v2/sa/oss/download/ugreen-eupro/applicationMgr/pkg/" + appID,
		"downloads": 563222, "releaseTime": 1783155122, "isNew": false,
		"recommendedForGettingStarted": 1, "partName": "Official", "part": "ugos",
		"uninstallRisk": false,
		"status":        appStatus(appID, install, installed),
	}
}

// appStatus builds the status section of an app, the shape of
// POST /v1/app/service/status (and of the list's attach_status section).
// install is the catalog install flag (0 = not installed, 1 = installed,
// 2 = installed with an update available), so install 2 reports installed.
func appStatus(appID string, install int, running bool) map[string]any {
	runStatus := 0
	status := 0
	if install != 0 {
		status = 1
	}
	if running {
		runStatus = 2
	}
	return map[string]any{
		"app_id": appID, "version": "1.11.0.0034", "versionNum": 111000034,
		"is_installed": install != 0, "is_running": running, "is_enable": install != 0,
		"is_app_starting": false, "is_exception": false, "is_path_exception": false,
		"run_status": runStatus, "install": install, "exception_reason": 0,
		"status": status, "run_type": 0, "run_state": nil,
	}
}

// handleAppList serves POST /v1/app/list: the app catalog, filtered by
// inst_only and with the status section attached when attach_status is
// set, as captured from the web UI. The Installed view includes apps with
// install 1 and 2 (2 = installed with an update available). SetAppListError
// makes it fail with a UGOS error envelope.
func (s *Server) handleAppList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	body, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	s.appListCount++
	s.appListLastBody = string(body)
	code, msg := s.appListErrCode, s.appListErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		InstOnly     bool `json:"inst_only"`
		AttachStatus bool `json:"attach_status"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	var result []map[string]any
	for _, app := range s.apps {
		if req.InstOnly && app["install"].(int) == 0 {
			continue
		}
		entry := cloneApp(app)
		if !req.AttachStatus {
			delete(entry, "status")
		}
		result = append(result, entry)
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"result": result}, s.elapsed())
}

// handleAppInfo serves GET /v1/app/info?id=...: one app's detail.
// SetAppInfoError makes it fail with a UGOS error envelope.
func (s *Server) handleAppInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.appInfoCount++
	code, msg := s.appInfoErrCode, s.appInfoErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	id := r.URL.Query().Get("id")
	s.mu.Lock()
	app, ok := s.apps[id]
	var entry map[string]any
	if ok {
		entry = cloneApp(app)
	}
	s.mu.Unlock()
	if !ok {
		s.Error(w, client.CodeNotFound, "app not found")
		return
	}
	writeEnvelope(w, 200, "success", entry, s.elapsed())
}

// handleAppPreCheckInstall serves POST /v1/app/preCheckInstall: the
// pre-install check, answering {result: [{appID, code, msg}]} with code 0
// for every known app. SetAppPreCheckError makes it fail with a UGOS
// error envelope.
func (s *Server) handleAppPreCheckInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.appPreCheckCount++
	code, msg := s.appPreCheckErrCode, s.appPreCheckErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		List []struct {
			AppID string `json:"appID"`
		} `json:"list"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	var result []map[string]any
	for _, e := range req.List {
		entry := map[string]any{"appID": e.AppID, "code": 0, "msg": ""}
		if _, ok := s.apps[e.AppID]; !ok {
			entry["code"] = client.CodeNotFound
			entry["msg"] = "app not found"
		}
		result = append(result, entry)
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{"result": result}, s.elapsed())
}

// handleAppInstall serves POST /v1/app/install: it creates an async task
// per app id, registers the workflow state (GET /v1/app/states), and
// answers with the per-app install state, as captured from the real NAS.
// The task's completion hook removes the workflow state and marks the app
// installed and running, so the effect becomes visible exactly when the
// task completes. SetAppInstallError makes it fail with a UGOS error
// envelope.
func (s *Server) handleAppInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.appInstallCount++
	code, msg := s.appInstallErrCode, s.appInstallErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		InstallPath string   `json:"installPath"`
		IDs         []string `json:"ids"`
		AsDefault   bool     `json:"as_default"`
		Version     int      `json:"version"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	result := map[string]any{}
	for _, id := range req.IDs {
		app, ok := s.apps[id]
		if !ok {
			s.mu.Unlock()
			s.Error(w, client.CodeNotFound, "app not found")
			return
		}
		t := &Task{s: s, id: s.newTaskID(), status: taskRunning}
		t.onDone = func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			delete(s.appStates, id)
			app["install"] = 1
			app["installPath"] = req.InstallPath
			app["isRunning"] = true
			app["status"] = appStatus(id, 1, true)
		}
		s.tasks[t.id] = t
		s.appStates[id] = appWorkflowState(id, 14, "packageHandling", 1, 1)
		result[id] = map[string]any{
			"appId": id, "process": 0, "globalProcess": 0, "type": 14,
			"operate": "packageHandling",
			"error":   map[string]any{"code": 0, "msg": "", "parameter": nil},
			"debug":   "", "stage": 1, "flow": 1, "isManual": false,
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", result, s.elapsed())
}

// handleAppUninstall serves POST /v1/app/uninstall: it creates an async
// task per app id and answers with the per-app result, as captured from
// the real NAS. The task's completion hook removes the app, so the effect
// becomes visible exactly when the task completes. SetAppUninstallError
// makes it fail with a UGOS error envelope.
func (s *Server) handleAppUninstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.appUninstallCount++
	code, msg := s.appUninstallErrCode, s.appUninstallErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		IDs          []string `json:"ids"`
		Clean        bool     `json:"clean"`
		UserDataKeys []string `json:"user_data_keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	result := map[string]any{}
	for _, id := range req.IDs {
		if _, ok := s.apps[id]; !ok {
			s.mu.Unlock()
			s.Error(w, client.CodeNotFound, "app not found")
			return
		}
		t := &Task{s: s, id: s.newTaskID(), status: taskRunning}
		t.onDone = func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			delete(s.appStates, id)
			delete(s.apps, id)
		}
		s.tasks[t.id] = t
		s.appStates[id] = appWorkflowState(id, 5, "uninstalling", 1, 1)
		result[id] = map[string]any{
			"error": map[string]any{"code": 0, "msg": "", "parameter": nil},
		}
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", result, s.elapsed())
}

// handleAppCtl serves POST /v1/app/ctl: it starts or stops an app
// synchronously, flipping its running state, and answers with an empty
// data object, as captured from the real NAS. SetAppCtlError makes it
// fail with a UGOS error envelope.
func (s *Server) handleAppCtl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.appCtlCount++
	code, msg := s.appCtlErrCode, s.appCtlErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	app, ok := s.apps[req.ID]
	if !ok {
		s.mu.Unlock()
		s.Error(w, client.CodeNotFound, "app not found")
		return
	}
	running := req.Status == "start"
	app["isRunning"] = running
	app["status"] = appStatus(req.ID, app["install"].(int), running)
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// handleAppServiceStatus serves POST /v1/app/service/status: the live
// service state of the requested apps, keyed by app id, plus a "list"
// array duplicating the entries (as captured from the real NAS).
// SetAppStatusError makes it fail with a UGOS error envelope.
func (s *Server) handleAppServiceStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.appStatusCount++
	code, msg := s.appStatusErrCode, s.appStatusErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	data := map[string]any{}
	list := []any{}
	for _, id := range req.IDs {
		app, ok := s.apps[id]
		if !ok {
			continue
		}
		st := appStatus(id, app["install"].(int), app["isRunning"].(bool))
		if app["exception"].(bool) {
			st["is_exception"] = true
			st["exception_reason"] = app["exceptionReason"]
		}
		data[id] = st
		list = append(list, st)
	}
	if len(list) > 0 {
		data["list"] = list
	}
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", data, s.elapsed())
}

// appWorkflowState builds one entry of GET /v1/app/states in the captured
// shape (UGOS Pro 1.17.0.0095): the workflow stage (type), the progress,
// and the error section (code 0 while the workflow proceeds).
func appWorkflowState(appID string, typ int, operate string, stage, flow int) map[string]any {
	return map[string]any{
		"appId": appID, "process": 0, "globalProcess": 0, "type": typ,
		"operate": operate,
		"error":   map[string]any{"code": 0, "msg": "", "parameter": nil},
		"debug":   "", "stage": stage, "flow": flow, "isManual": false,
	}
}

// handleAppStates serves GET /v1/app/states: the current app workflows,
// keyed by app id, empty when no install/uninstall/update is running, as
// captured from the real NAS. SetAppStatesError makes it fail with a UGOS
// error envelope.
func (s *Server) handleAppStates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.appStatesCount++
	code, msg := s.appStatesErrCode, s.appStatesErrMsg
	states := make(map[string]map[string]any, len(s.appStates))
	for id, st := range s.appStates {
		m := make(map[string]any, len(st))
		for k, v := range st {
			m[k] = v
		}
		states[id] = m
	}
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", states, s.elapsed())
}

// cloneApp returns a deep-enough copy of an app entry that handlers can
// mutate and marshal without racing the catalog. Nested maps (version,
// localVersion, status) and slices are copied one level, which covers the
// fields setters and task completion update.
func cloneApp(app map[string]any) map[string]any {
	entry := make(map[string]any, len(app))
	for k, v := range app {
		switch vv := v.(type) {
		case map[string]any:
			m := make(map[string]any, len(vv))
			for kk, x := range vv {
				m[kk] = x
			}
			entry[k] = m
		case []any:
			s := make([]any, len(vv))
			copy(s, vv)
			entry[k] = s
		default:
			entry[k] = v
		}
	}
	return entry
}

// SetAppInstall sets the catalog install flag of the app with the given
// id: 0 = not installed, 1 = installed, 2 = installed with an update
// available. Tests use it to pin the Installed-view filter.
func (s *Server) SetAppInstall(appID string, install int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	app, ok := s.apps[appID]
	if !ok {
		return
	}
	app["install"] = install
	if st, ok := app["status"].(map[string]any); ok {
		st["install"] = install
		st["is_installed"] = install != 0
		st["is_enable"] = install != 0
		if install != 0 {
			st["status"] = 1
		} else {
			st["status"] = 0
		}
	}
}

// AppInstalled reports whether the app with the given id is installed in
// the mock's catalog. Tests use it to assert install/uninstall effects.
func (s *Server) AppInstalled(appID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	app, ok := s.apps[appID]
	return ok && app["install"].(int) != 0
}

// AppRunning reports whether the app with the given id is running in the
// mock's catalog. Tests use it to assert start/stop effects.
func (s *Server) AppRunning(appID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	app, ok := s.apps[appID]
	return ok && app["isRunning"].(bool)
}

// AppListCount returns how many /v1/app/list requests the mock has served.
func (s *Server) AppListCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appListCount
}

// LastAppListBody returns the body of the last /v1/app/list request the
// mock served. Tests use it to assert the wire request matches the
// captured App Center views.
func (s *Server) LastAppListBody() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appListLastBody
}

// AppInstallCount returns how many /v1/app/install requests the mock has
// served.
func (s *Server) AppInstallCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appInstallCount
}

// AppUninstallCount returns how many /v1/app/uninstall requests the mock
// has served.
func (s *Server) AppUninstallCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appUninstallCount
}

// AppCtlCount returns how many /v1/app/ctl requests the mock has served.
func (s *Server) AppCtlCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appCtlCount
}

// AppStatusCount returns how many /v1/app/service/status requests the
// mock has served. Task polling tests use it to assert Wait polls
// repeatedly.
func (s *Server) AppStatusCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appStatusCount
}

// SetAppListError makes /v1/app/list fail with the given UGOS error code
// and message. code 0 clears the failure.
func (s *Server) SetAppListError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appListErrCode, s.appListErrMsg = code, msg
}

// SetAppInfoError makes /v1/app/info fail with the given UGOS error code
// and message. code 0 clears the failure.
func (s *Server) SetAppInfoError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appInfoErrCode, s.appInfoErrMsg = code, msg
}

// SetAppPreCheckError makes /v1/app/preCheckInstall fail with the given
// UGOS error code and message. code 0 clears the failure.
func (s *Server) SetAppPreCheckError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appPreCheckErrCode, s.appPreCheckErrMsg = code, msg
}

// SetAppInstallError makes /v1/app/install fail with the given UGOS error
// code and message. code 0 clears the failure.
func (s *Server) SetAppInstallError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appInstallErrCode, s.appInstallErrMsg = code, msg
}

// SetAppUninstallError makes /v1/app/uninstall fail with the given UGOS
// error code and message. code 0 clears the failure.
func (s *Server) SetAppUninstallError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appUninstallErrCode, s.appUninstallErrMsg = code, msg
}

// SetAppCtlError makes /v1/app/ctl fail with the given UGOS error code
// and message. code 0 clears the failure.
func (s *Server) SetAppCtlError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appCtlErrCode, s.appCtlErrMsg = code, msg
}

// SetAppStatusError makes /v1/app/service/status fail with the given UGOS
// error code and message. code 0 clears the failure.
func (s *Server) SetAppStatusError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appStatusErrCode, s.appStatusErrMsg = code, msg
}

// SetAppStatesError makes GET /v1/app/states fail with the given UGOS
// error code and message. code 0 clears the failure.
func (s *Server) SetAppStatesError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appStatesErrCode, s.appStatesErrMsg = code, msg
}

// SetAppStateError marks the app's workflow state (GET /v1/app/states)
// with a failure: the state entry's error code and message. code 0 clears
// the failure. Tests use it to exercise the task-failed path of
// install/uninstall polling.
func (s *Server) SetAppStateError(appID string, code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.appStates[appID]
	if !ok {
		return
	}
	st["error"] = map[string]any{"code": code, "msg": msg, "parameter": nil}
}

// SetAppState creates or replaces the app's workflow entry with the given
// type and operate name. Tests use it to pin the async task's terminal
// detection (e.g. an absent entry or a lingering completed entry).
func (s *Server) SetAppState(appID string, typ int, operate string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appStates[appID] = appWorkflowState(appID, typ, operate, 1, 1)
}

// ClearAppStates removes every workflow entry. Tests use it to simulate a
// poll that arrives before the workflow registers.
func (s *Server) ClearAppStates() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.appStates = map[string]map[string]any{}
}

// AppStatesCount returns how many /v1/app/states requests the mock has
// served. Task polling tests use it to assert Wait polls repeatedly.
func (s *Server) AppStatesCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appStatesCount
}

// SetAppException marks the app with the given id as in an exception
// state (is_exception true, with the given reason), as a failed install
// would. reason 0 clears the exception. Tests use it to exercise the
// task-failed path of install/uninstall polling.
func (s *Server) SetAppException(appID string, reason int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	app, ok := s.apps[appID]
	if !ok {
		return
	}
	exception := reason != 0
	app["exception"] = exception
	app["exceptionReason"] = reason
	st := app["status"].(map[string]any)
	st["is_exception"] = exception
	st["exception_reason"] = reason
}
