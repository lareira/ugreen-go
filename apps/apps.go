// Package apps is the resource package for the apps domain of the UGOS
// Pro API: applications in the App Center — list, install, uninstall,
// start, stop, and inspect them. See doc.go for the domain overview and
// docs/api.md for the endpoint inventory.
package apps

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sync/atomic"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// App is one application in the App Center, the shape of the app
// endpoints captured from UGOS Pro 1.17.0.0095. Install is 0 when the app
// is not installed, 1 when installed, and 2 when installed with an update
// available; the status section (attached by the list when attach_status
// is set) reports the live service state.
type App struct {
	AppID                        string     `json:"appId"`
	ParentAppID                  string     `json:"parentAppID"`
	Icon                         string     `json:"icon"`
	AppType                      int        `json:"appType"`
	Arch                         string     `json:"arch"`
	Version                      AppVersion `json:"version"`      // published version
	LocalVersion                 AppVersion `json:"localVersion"` // installed version
	Install                      int        `json:"install"`      // 0 = not installed, 1 = installed, 2 = installed with an update available
	InstallPath                  string     `json:"installPath"`
	InstallationTime             int64      `json:"installation_time"`
	IsRunning                    bool       `json:"isRunning"`
	Daemon                       bool       `json:"daemon"`
	Exception                    bool       `json:"exception"`
	ExceptionReason              int        `json:"exceptionReason"`
	RepairCode                   int        `json:"repairCode"`
	Route                        string     `json:"route"`
	OpenPath                     bool       `json:"open_path"`
	ServiceName                  string     `json:"serviceName"`
	ManagerType                  int        `json:"managerType"`
	RemoveAble                   bool       `json:"removeAble"`
	AloneModule                  bool       `json:"aloneModule"`
	IsDockerApp                  bool       `json:"isDockerApp"`
	Category                     string     `json:"category"`
	I18n                         []AppI18n  `json:"i18n"`
	URL                          string     `json:"url"`
	Downloads                    int64      `json:"downloads"`
	ReleaseTime                  int64      `json:"releaseTime"`
	IsNew                        bool       `json:"isNew"`
	RecommendedForGettingStarted int        `json:"recommendedForGettingStarted"`
	PartName                     string     `json:"partName"`
	Part                         string     `json:"part"`
	UninstallRisk                bool       `json:"uninstallRisk"`
	Status                       AppStatus  `json:"status"`
}

// App install states (the App.Install field), captured from UGOS Pro
// 1.17.0.0095. A catalog entry is install 0 when it is not installed, 1
// when it is installed, and 2 when it is installed but a newer published
// version is available (the web UI's update badge).
const (
	AppNotInstalled             = 0
	AppInstalled                = 1
	AppInstalledUpdateAvailable = 2
)

// IsInstalled reports whether the app is installed. Install 2 (installed
// with an update available) counts as installed; use UpdateAvailable to
// distinguish it.
func (a App) IsInstalled() bool { return a.Install != AppNotInstalled }

// UpdateAvailable reports whether the app is installed and a newer
// published version is available (install == 2).
func (a App) UpdateAvailable() bool { return a.Install == AppInstalledUpdateAvailable }

// Name returns the app's display name in the given language (e.g.
// "en-US"), falling back to the first available translation, then to the
// app id.
func (a App) Name(lang string) string {
	for _, i := range a.I18n {
		if i.LangName == lang && i.Name != "" {
			return i.Name
		}
	}
	if len(a.I18n) > 0 && a.I18n[0].Name != "" {
		return a.I18n[0].Name
	}
	return a.AppID
}

// AppVersion is the version section of an App: the published version
// (version) and the installed one (localVersion), captured from UGOS Pro
// 1.17.0.0095.
type AppVersion struct {
	Models           []any  `json:"models"`
	BuildTime        int64  `json:"buildTime"`
	Size             int64  `json:"size"`
	LowVersion       string `json:"lowVersion"`
	Beta             bool   `json:"beta"`
	Recommend        bool   `json:"recommend"`
	ImportantVersion int    `json:"importantVersion"`
	Version          string `json:"version"`
	VersionNum       int64  `json:"versionNum"`
	Gray             bool   `json:"gray"`
	DependList       []any  `json:"dependList"`
	FromType         int    `json:"FromType"`
}

// AppI18n is one localized description of an App, captured from UGOS Pro
// 1.17.0.0095.
type AppI18n struct {
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Author        string   `json:"author"`
	Publisher     string   `json:"publisher"`
	PublisherLink string   `json:"publisherLink"`
	LangName      string   `json:"langName"`
	Tags          []string `json:"tags"`
	Official      string   `json:"official"`
	Help          string   `json:"help"`
	Protocol      string   `json:"protocol"`
	ReleaseNote   string   `json:"releaseNote"`
	Thumbs        []string `json:"thumbs"`
	ThumbsApp     []string `json:"thumbs_app"`
	Slogan        string   `json:"slogan"`
}

// AppStatus is the live service state of an app, the shape of
// POST /v1/app/service/status (and of the status section attached to the
// list), captured from UGOS Pro 1.17.0.0095.
type AppStatus struct {
	AppID           string `json:"app_id"`
	Version         string `json:"version"`
	VersionNum      int64  `json:"versionNum"`
	IsInstalled     bool   `json:"is_installed"`
	IsRunning       bool   `json:"is_running"`
	IsEnable        bool   `json:"is_enable"`
	IsAppStarting   bool   `json:"is_app_starting"`
	IsException     bool   `json:"is_exception"`
	IsPathException bool   `json:"is_path_exception"`
	RunStatus       int    `json:"run_status"`
	Install         int    `json:"install"`
	ExceptionReason int    `json:"exception_reason"`
	Status          int    `json:"status"`
	RunType         int    `json:"run_type"`
	RunState        any    `json:"run_state"`
}

// installedListRequest is the body of POST /v1/app/list for the App
// Center's Installed view, as captured from the web UI: exactly these
// five fields, with inst_only true.
type installedListRequest struct {
	InstOnly                 bool `json:"inst_only"`
	AttachStatus             bool `json:"attach_status"`
	Fast                     bool `json:"fast"`
	SortType                 int  `json:"sort_type"`
	AttachContainerParameter bool `json:"attach_container_parameter"`
}

// catalogListRequest is the body of POST /v1/app/list for the App
// Center's All view, as captured from the web UI: ignore_inst,
// online_only, and parts replace inst_only, and the sort order is 1.
type catalogListRequest struct {
	IgnoreInst               bool     `json:"ignore_inst"`
	AttachStatus             bool     `json:"attach_status"`
	SortType                 int      `json:"sort_type"`
	OnlineOnly               bool     `json:"online_only"`
	Fast                     bool     `json:"fast"`
	Parts                    []string `json:"parts"`
	AttachContainerParameter bool     `json:"attach_container_parameter"`
}

// defaultCatalogParts is the parts filter the web UI's All view sends.
var defaultCatalogParts = []string{"ugos", "opensource", "contributor"}

// ListOptions configures List.
type ListOptions struct {
	InstalledOnly bool     // only installed apps (inst_only)
	AttachStatus  bool     // attach the status section (attach_status)
	Fast          bool     // fast list mode (fast)
	SortType      int      // sort order (sort_type); 0 = the view's default
	OnlineOnly    bool     // online catalog only (online_only, All view)
	Parts         []string // catalog parts (parts, All view)
	IgnoreInst    bool     // ignore installed apps (ignore_inst, All view)
}

// ListOption sets a List option.
type ListOption func(*ListOptions)

// WithInstalledOnly limits the list to installed apps (inst_only). The
// default is true — the App Center's Installed view.
func WithInstalledOnly(v bool) ListOption {
	return func(o *ListOptions) { o.InstalledOnly = v }
}

// WithAttachStatus attaches the status section to each app
// (attach_status). The default is true.
func WithAttachStatus(v bool) ListOption {
	return func(o *ListOptions) { o.AttachStatus = v }
}

// WithFast requests the fast list mode (fast). The default is false.
func WithFast(v bool) ListOption {
	return func(o *ListOptions) { o.Fast = v }
}

// WithSortType sets the sort order (sort_type). The default is 4 for the
// installed view and 1 for the full catalog.
func WithSortType(v int) ListOption {
	return func(o *ListOptions) { o.SortType = v }
}

// WithOnlineOnly limits the full catalog to online apps (online_only).
// The default is true, the App Center's All view.
func WithOnlineOnly(v bool) ListOption {
	return func(o *ListOptions) { o.OnlineOnly = v }
}

// WithParts sets the catalog parts filter (parts). The default is the App
// Center's All view: ugos, opensource, and contributor.
func WithParts(parts ...string) ListOption {
	return func(o *ListOptions) {
		if parts != nil {
			o.Parts = append([]string(nil), parts...)
		}
	}
}

// WithIgnoreInst requests that installed apps be ignored (ignore_inst).
// The default is false, as the App Center's All view sends it.
func WithIgnoreInst(v bool) ListOption {
	return func(o *ListOptions) { o.IgnoreInst = v }
}

// List fetches the App Center's app list (POST /v1/app/list). By default
// it returns the installed apps with their status attached — the App
// Center's Installed view; WithInstalledOnly(false) returns the full
// catalog with the All view's captured request body.
func List(ctx context.Context, c *client.Client, opts ...ListOption) ([]App, error) {
	o := ListOptions{
		InstalledOnly: true,
		AttachStatus:  true,
		OnlineOnly:    true,
		Parts:         defaultCatalogParts,
	}
	for _, opt := range opts {
		opt(&o)
	}
	var req any
	if o.InstalledOnly {
		sortType := o.SortType
		if sortType == 0 {
			sortType = 4
		}
		req = installedListRequest{
			InstOnly: true, AttachStatus: o.AttachStatus,
			Fast: o.Fast, SortType: sortType, AttachContainerParameter: true,
		}
	} else {
		sortType := o.SortType
		if sortType == 0 {
			sortType = 1
		}
		req = catalogListRequest{
			IgnoreInst: o.IgnoreInst, AttachStatus: o.AttachStatus,
			SortType: sortType, OnlineOnly: o.OnlineOnly, Fast: o.Fast,
			Parts: o.Parts, AttachContainerParameter: true,
		}
	}
	var out struct {
		Result []App `json:"result"`
	}
	if err := c.Post(ctx, "/v1/app/list", req, &out); err != nil {
		return nil, err
	}
	return out.Result, nil
}

// Info fetches one app's detail (GET /v1/app/info?id=...&uploadCache=true).
func Info(ctx context.Context, c *client.Client, appID string) (*App, error) {
	var v validate.Validator
	v.Required("appID", appID)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out App
	query := url.Values{"id": {appID}, "uploadCache": {"true"}}
	if err := c.Get(ctx, "/v1/app/info", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// preCheckInstallRequest is the body of POST /v1/app/preCheckInstall, as
// captured from the web UI: one entry per app, with the target volume and
// the local flag (false for the App Center catalog).
type preCheckInstallRequest struct {
	List []preCheckInstallEntry `json:"list"`
}

// preCheckInstallEntry is one entry of preCheckInstallRequest.
type preCheckInstallEntry struct {
	AppID  string `json:"appID"`
	Volume string `json:"volume"`
	Local  bool   `json:"local"`
}

// installRequest is the body of POST /v1/app/install, as captured from
// the web UI: the install path (volume), the app ids, the as_default
// flag, and the request version (1).
type installRequest struct {
	InstallPath string   `json:"installPath"`
	IDs         []string `json:"ids"`
	AsDefault   bool     `json:"as_default"`
	Version     int      `json:"version"`
}

// installResult is one entry of the install response, keyed by appId: the
// initial state of the async install. Error.Code is 0 while the install
// proceeds; a non-zero code is an immediate failure.
type installResult struct {
	AppID   string `json:"appId"`
	Process int    `json:"process"`
	Type    int    `json:"type"`
	Operate string `json:"operate"`
	Error   struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	} `json:"error"`
	Stage int `json:"stage"`
	Flow  int `json:"flow"`
}

// Install installs an app (POST /v1/app/preCheckInstall then POST
// /v1/app/install). The operation is asynchronous: Install returns a task
// handle polled via GET /v1/app/states; callers block on completion with
// Wait. Volume is the install path, e.g. "/volume1".
func Install(ctx context.Context, c *client.Client, appID, volume string, opts ...client.TaskOption) (*client.Task, error) {
	var v validate.Validator
	v.Required("appID", appID)
	v.Required("volume", volume)
	if err := v.Err(); err != nil {
		return nil, err
	}
	pre := preCheckInstallRequest{List: []preCheckInstallEntry{{AppID: appID, Volume: volume, Local: false}}}
	var preOut struct {
		Result []struct {
			AppID string `json:"appID"`
			Code  int    `json:"code"`
			Msg   string `json:"msg"`
		} `json:"result"`
	}
	if err := c.Post(ctx, "/v1/app/preCheckInstall", pre, &preOut); err != nil {
		return nil, err
	}
	for _, r := range preOut.Result {
		if r.AppID == appID && r.Code != 0 {
			return nil, fmt.Errorf("install %s: pre-check failed: %s", appID, r.Msg)
		}
	}
	req := installRequest{InstallPath: volume, IDs: []string{appID}, AsDefault: false, Version: 1}
	var out map[string]installResult
	if err := c.Post(ctx, "/v1/app/install", req, &out); err != nil {
		return nil, err
	}
	if r, ok := out[appID]; ok && r.Error.Code != 0 {
		return nil, fmt.Errorf("install %s: %s", appID, r.Error.Msg)
	}
	// The install response carries the workflow's initial type; when it is
	// non-zero, the workflow has started, so seed the task as observed.
	return installTask(c, appID, out[appID].Type != 0, opts...), nil
}

// uninstallRequest is the body of POST /v1/app/uninstall, as captured
// from the web UI: the app ids, the clean flag (remove user data), and
// the user data keys to keep (empty = keep nothing).
type uninstallRequest struct {
	IDs          []string `json:"ids"`
	Clean        bool     `json:"clean"`
	UserDataKeys []string `json:"user_data_keys"`
}

// uninstallResult is one entry of the uninstall response, keyed by appId.
// Error.Code is 0 when the uninstall proceeds; a non-zero code is an
// immediate failure (4 = uninstall failed, per the web UI).
type uninstallResult struct {
	Error struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	} `json:"error"`
}

// Uninstall uninstalls an app (POST /v1/app/uninstall). The operation is
// asynchronous: Uninstall returns a task handle polled via GET
// /v1/app/states; callers block on completion with Wait. User data is
// removed (clean: true), as the web UI does.
func Uninstall(ctx context.Context, c *client.Client, appID string, opts ...client.TaskOption) (*client.Task, error) {
	var v validate.Validator
	v.Required("appID", appID)
	if err := v.Err(); err != nil {
		return nil, err
	}
	req := uninstallRequest{IDs: []string{appID}, Clean: true, UserDataKeys: []string{}}
	var out map[string]uninstallResult
	if err := c.Post(ctx, "/v1/app/uninstall", req, &out); err != nil {
		return nil, err
	}
	if r, ok := out[appID]; ok && r.Error.Code != 0 {
		return nil, fmt.Errorf("uninstall %s: %s", appID, r.Error.Msg)
	}
	return uninstallTask(c, appID, false, opts...), nil
}

// ctlRequest is the body of POST /v1/app/ctl, as captured from the web
// UI: the app id and the target status ("start" or "stop").
type ctlRequest struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// Start starts an app (POST /v1/app/ctl with status "start"). The request
// is synchronous, but the service state is eventually consistent: poll
// Status until IsRunning is true to observe the effect.
func Start(ctx context.Context, c *client.Client, appID string) error {
	return ctl(ctx, c, appID, "start")
}

// Stop stops an app (POST /v1/app/ctl with status "stop"). The request is
// synchronous, but the service state is eventually consistent: poll Status
// until IsRunning is false to observe the effect.
func Stop(ctx context.Context, c *client.Client, appID string) error {
	return ctl(ctx, c, appID, "stop")
}

// ctl runs POST /v1/app/ctl with the given status.
func ctl(ctx context.Context, c *client.Client, appID, status string) error {
	var v validate.Validator
	v.Required("appID", appID)
	if err := v.Err(); err != nil {
		return err
	}
	return c.Post(ctx, "/v1/app/ctl", ctlRequest{ID: appID, Status: status}, nil)
}

// statusRequest is the body of POST /v1/app/service/status, as captured
// from the web UI: the app ids to report.
type statusRequest struct {
	IDs []string `json:"ids"`
}

// Status reports the live service state of one or more apps (POST
// /v1/app/service/status), keyed by app id. The response's "list" array
// (a duplicate of the map entries) is not modeled.
func Status(ctx context.Context, c *client.Client, appIDs ...string) (map[string]AppStatus, error) {
	var v validate.Validator
	if len(appIDs) == 0 {
		v.Required("appIDs", "")
	}
	for _, appID := range appIDs {
		v.Required("appIDs", appID)
	}
	if err := v.Err(); err != nil {
		return nil, err
	}
	var data map[string]json.RawMessage
	if err := c.Post(ctx, "/v1/app/service/status", statusRequest{IDs: appIDs}, &data); err != nil {
		return nil, err
	}
	statuses := make(map[string]AppStatus, len(data))
	for id, raw := range data {
		if id == "list" {
			continue
		}
		var st AppStatus
		if err := json.Unmarshal(raw, &st); err != nil {
			return nil, err
		}
		statuses[id] = st
	}
	return statuses, nil
}

// AppState is one entry of GET /v1/app/states: the current workflow
// state of an app (install, uninstall, or update), captured from UGOS Pro
// 1.17.0.0095. The map is keyed by app id and is empty when no workflow
// is running. Type is the workflow stage (see the AppState*Completed
// constants); Error.Code is 0 while the workflow proceeds.
type AppState struct {
	AppID   string `json:"appId"`
	Process int    `json:"process"`
	Type    int    `json:"type"`
	Operate string `json:"operate"`
	Error   struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	} `json:"error"`
	Stage int `json:"stage"`
	Flow  int `json:"flow"`
}

// App workflow state types (GET /v1/app/states), captured from the web
// UI's App Center (UGOS Pro 1.17.0.0095). The completed types (11, 12,
// 13) mark the end of an uninstall, install, or update workflow; the
// entry lingers briefly after the operation and then disappears.
const (
	AppStateUninstallingCompleted = 11
	AppStateInstallingCompleted   = 12
	AppStateUpdatingCompleted     = 13
)

// States reports the current app workflows (GET /v1/app/states), keyed by
// app id. The map is empty when no install/uninstall/update workflow is
// running.
func States(ctx context.Context, c *client.Client) (map[string]AppState, error) {
	var out map[string]AppState
	if err := c.Get(ctx, "/v1/app/states", nil, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// installTask returns a task handle that polls the app's workflow state
// (GET /v1/app/states) until the install completes. It accepts the
// install- or update-completed type, or the workflow entry disappearing
// after being observed; a lingering completed uninstall entry is not a
// success. The install response's initial workflow type seeds the task as
// observed, so an install that completes before the first poll still
// terminates.
//
// The service status alone is not a reliable terminal signal — the real NAS
// reports the app installed while the install workflow is still finishing
// (error 7026 "App installation in progress"), so the workflow state is the
// authoritative tracker.
func installTask(c *client.Client, appID string, seed bool, opts ...client.TaskOption) *client.Task {
	var seen atomic.Bool
	seen.Store(seed)
	return client.NewTaskFunc(c, appID, func(ctx context.Context) (client.TaskStatus, error) {
		return appTaskStatus(ctx, c, appID, &seen,
			AppStateInstallingCompleted, AppStateUpdatingCompleted)
	}, opts...)
}

// uninstallTask is installTask for an uninstall: it accepts only the
// uninstall-completed type, or the workflow entry disappearing after being
// observed.
func uninstallTask(c *client.Client, appID string, seed bool, opts ...client.TaskOption) *client.Task {
	var seen atomic.Bool
	seen.Store(seed)
	return client.NewTaskFunc(c, appID, func(ctx context.Context) (client.TaskStatus, error) {
		return appTaskStatus(ctx, c, appID, &seen, AppStateUninstallingCompleted)
	}, opts...)
}

// completedAppState reports whether typ is a workflow-completed type
// (11 uninstall, 12 install, 13 update). The entries linger briefly after
// the operation, so a completed type is only terminal when it matches the
// operation in progress.
func completedAppState(typ int) bool {
	return typ == AppStateUninstallingCompleted ||
		typ == AppStateInstallingCompleted ||
		typ == AppStateUpdatingCompleted
}

// appTaskStatus polls the app's workflow state and maps it to a task
// status. expected is the set of completed types that terminate the
// operation in progress (install accepts install and update completions;
// uninstall accepts uninstall completion); seen is an atomic flag recording
// whether a relevant workflow entry has been observed, so concurrent
// Status/Wait calls are safe.
//
// A non-zero error code is a failure. An expected completed type is a
// success. A missing entry is a success only after a relevant entry was
// seen — before the workflow registers, absence is not proof the operation
// finished. Another operation's completed entry is stale, not a success.
// Any other entry is still running.
func appTaskStatus(ctx context.Context, c *client.Client, appID string, seen *atomic.Bool, expected ...int) (client.TaskStatus, error) {
	states, err := States(ctx, c)
	if err != nil {
		return client.TaskStatus{}, err
	}
	st, ok := states[appID]
	if !ok {
		if seen.Load() {
			return client.TaskStatus{ID: appID, Status: client.TaskSuccess}, nil
		}
		return client.TaskStatus{ID: appID, Status: client.TaskRunning}, nil
	}
	if st.Error.Code != 0 {
		return client.TaskStatus{ID: appID, Status: client.TaskFailed, Msg: st.Error.Msg}, nil
	}
	for _, want := range expected {
		if st.Type == want {
			seen.Store(true)
			return client.TaskStatus{ID: appID, Status: client.TaskSuccess}, nil
		}
	}
	if !completedAppState(st.Type) {
		seen.Store(true)
	}
	return client.TaskStatus{ID: appID, Status: client.TaskRunning}, nil
}
