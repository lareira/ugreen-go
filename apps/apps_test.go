package apps_test

// Apps-domain tests (issue #19), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They assert the decoded
// shapes of the captured App Center endpoints and the error paths,
// including the async install/uninstall task machinery.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/apps"
	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/validate"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

// newTestClient builds a client pointed at the mock, mirroring the CLI
// and MCP test setup.
func newTestClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return c
}

// loggedInClient returns a client with a session on the mock.
func loggedInClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	return c
}

// waitFor polls f until it returns true or the timeout elapses. Task
// polling tests use it to wait for the first status poll before driving
// the mock task to completion, keeping the test deterministic.
func waitFor(t *testing.T, timeout time.Duration, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("waitFor: condition not met before timeout")
}

// TestAppInstallStates pins the captured install flags: 0 = not
// installed, 1 = installed, 2 = installed with an update available. The
// live NAS reports 2 for an app with a pending update, so only 0 counts
// as not installed.
func TestAppInstallStates(t *testing.T) {
	cases := []struct {
		install   int
		installed bool
		update    bool
	}{
		{apps.AppNotInstalled, false, false},
		{apps.AppInstalled, true, false},
		{apps.AppInstalledUpdateAvailable, true, true},
	}
	for _, c := range cases {
		a := apps.App{Install: c.install}
		if got := a.IsInstalled(); got != c.installed {
			t.Errorf("install %d: IsInstalled() = %v, want %v", c.install, got, c.installed)
		}
		if got := a.UpdateAvailable(); got != c.update {
			t.Errorf("install %d: UpdateAvailable() = %v, want %v", c.install, got, c.update)
		}
	}
}

// TestListRequestBodies pins the captured /v1/app/list request bodies:
// the Installed view sends five fields with inst_only true, and the All
// view sends ignore_inst/online_only/parts with sort_type 1.
func TestListRequestBodies(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	decode := func() map[string]any {
		t.Helper()
		var body map[string]any
		if err := json.Unmarshal([]byte(s.LastAppListBody()), &body); err != nil {
			t.Fatalf("last app list body: %v", err)
		}
		return body
	}

	if _, err := apps.List(ctx, c); err != nil {
		t.Fatalf("List: %v", err)
	}
	installed := decode()
	wantInstalled := map[string]any{
		"inst_only": true, "attach_status": true, "fast": false,
		"sort_type": float64(4), "attach_container_parameter": true,
	}
	if len(installed) != len(wantInstalled) {
		t.Errorf("installed body fields = %v, want %v", installed, wantInstalled)
	}
	for k, want := range wantInstalled {
		if installed[k] != want {
			t.Errorf("installed body %s = %v, want %v", k, installed[k], want)
		}
	}

	if _, err := apps.List(ctx, c, apps.WithInstalledOnly(false)); err != nil {
		t.Fatalf("List all: %v", err)
	}
	catalog := decode()
	wantCatalog := map[string]any{
		"ignore_inst": false, "attach_status": true, "sort_type": float64(1),
		"online_only": true, "fast": false, "attach_container_parameter": true,
	}
	if len(catalog) != len(wantCatalog)+1 { // + parts
		t.Errorf("catalog body fields = %v, want the All view body", catalog)
	}
	for k, want := range wantCatalog {
		if catalog[k] != want {
			t.Errorf("catalog body %s = %v, want %v", k, catalog[k], want)
		}
	}
	parts, ok := catalog["parts"].([]any)
	if !ok || len(parts) != 3 || parts[0] != "ugos" || parts[1] != "opensource" || parts[2] != "contributor" {
		t.Errorf("catalog body parts = %v, want [ugos opensource contributor]", catalog["parts"])
	}
}

// TestListInstalledIncludesUpdateAvailable verifies the Installed view
// includes an app with install 2 (installed with an update available),
// as the live NAS does. Only install 0 is excluded.
func TestListInstalledIncludesUpdateAvailable(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetAppInstall("com.ugreen.photo", apps.AppInstalledUpdateAvailable)

	list, err := apps.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("len = %d, want 3 installed apps", len(list))
	}
	found := false
	for _, a := range list {
		if a.AppID == "com.ugreen.photo" {
			found = true
			if !a.IsInstalled() || !a.UpdateAvailable() {
				t.Errorf("photo: install = %d, want installed with an update available", a.Install)
			}
		}
	}
	if !found {
		t.Error("com.ugreen.photo missing from the installed list")
	}
}

func TestList(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	appsList, err := apps.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	// The default list is the Installed view: only installed apps, with
	// the status section attached.
	if len(appsList) != 3 {
		t.Fatalf("len = %d, want 3 installed apps", len(appsList))
	}
	for _, a := range appsList {
		if !a.IsInstalled() {
			t.Errorf("%s: install = %d, want 1", a.AppID, a.Install)
		}
		if a.Status.AppID != a.AppID {
			t.Errorf("%s: status.app_id = %q, want %q", a.AppID, a.Status.AppID, a.AppID)
		}
		if !a.Status.IsInstalled {
			t.Errorf("%s: status.is_installed = false, want true", a.AppID)
		}
	}
	// The captured shape: name from the en-US i18n, version, category.
	found := false
	for _, a := range appsList {
		if a.AppID == "com.ugreen.filemgr" {
			found = true
			if a.Name("en-US") != "Files" {
				t.Errorf("Name(en-US) = %q, want Files", a.Name("en-US"))
			}
			if a.Version.Version == "" || a.LocalVersion.Version == "" {
				t.Error("version/localVersion empty, want the captured versions")
			}
			if a.Category == "" {
				t.Error("category empty")
			}
		}
	}
	if !found {
		t.Error("com.ugreen.filemgr missing from the installed list")
	}
}

func TestListAll(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	appsList, err := apps.List(context.Background(), c, apps.WithInstalledOnly(false))
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	// The full catalog: installed and installable apps.
	if len(appsList) != 5 {
		t.Fatalf("len = %d, want 5 catalog apps", len(appsList))
	}
	installed := 0
	for _, a := range appsList {
		if a.IsInstalled() {
			installed++
		}
	}
	if installed != 3 {
		t.Errorf("installed = %d, want 3", installed)
	}
}

func TestListError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetAppListError(client.CodeNotFound, "app list unavailable")

	_, err := apps.List(context.Background(), c)
	if err == nil {
		t.Fatal("List: nil error, want *client.Error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("List error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeNotFound)
	}
}

func TestInfo(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	app, err := apps.Info(context.Background(), c, "com.ugreen.editor")
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if app.AppID != "com.ugreen.editor" {
		t.Errorf("AppID = %q, want com.ugreen.editor", app.AppID)
	}
	if app.Name("en-US") != "TextEdit" {
		t.Errorf("Name(en-US) = %q, want TextEdit", app.Name("en-US"))
	}
	if app.IsInstalled() {
		t.Error("install = 1, want 0 (TextEdit is not installed by default)")
	}
}

func TestInfoError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetAppInfoError(client.CodeNotFound, "app not found")

	_, err := apps.Info(context.Background(), c, "com.ugreen.nope")
	if err == nil {
		t.Fatal("Info: nil error, want *client.Error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("Info error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeNotFound)
	}
}

func TestInstall(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	task, err := apps.Install(context.Background(), c, "com.ugreen.editor", "/volume1")
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if got := s.AppInstallCount(); got != 1 {
		t.Errorf("install count = %d, want 1", got)
	}
	// The install is async: the app is not installed until the task
	// completes.
	if s.AppInstalled("com.ugreen.editor") {
		t.Error("editor installed before the task completed, want not installed")
	}

	// Observe the running workflow before completing it: absence before the
	// workflow has been seen is not a terminal signal.
	if st, err := task.Status(context.Background()); err != nil || st.Status != client.TaskRunning {
		t.Fatalf("Status before completion = %+v, %v; want running", st, err)
	}

	// Completing the task applies the install.
	s.Task(s.LastTaskID()).Complete(nil)
	if _, err := task.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if !s.AppInstalled("com.ugreen.editor") {
		t.Error("editor not installed after the task completed")
	}
	if !s.AppRunning("com.ugreen.editor") {
		t.Error("editor not running after the install, want running")
	}
}

func TestInstallWait(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	task, err := apps.Install(context.Background(), c, "com.ugreen.editor", "/volume1")
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	// Wait polls app/states until the task completes; complete the task
	// after the first poll is served.
	done := make(chan error, 1)
	go func() {
		_, err := task.Wait(context.Background())
		done <- err
	}()
	waitFor(t, 5*time.Second, func() bool { return s.AppStatesCount() >= 1 })
	s.Task(s.LastTaskID()).Complete(nil)
	if err := <-done; err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if !s.AppInstalled("com.ugreen.editor") {
		t.Error("editor not installed after Wait")
	}
}

// TestUninstallTaskRequiresObservedWorkflow pins the first-poll race for an
// operation without a seeded response: a missing /v1/app/states entry
// before the workflow has been observed is still running, not success.
func TestUninstallTaskRequiresObservedWorkflow(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	task, err := apps.Uninstall(ctx, c, "com.ugreen.iscsi")
	if err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	// Simulate the workflow not being registered yet.
	s.ClearAppStates()
	st, err := task.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Status != client.TaskRunning {
		t.Fatalf("Status with no observed entry = %q, want %q", st.Status, client.TaskRunning)
	}

	// Register and observe the running workflow, then let it finish.
	s.SetAppState("com.ugreen.iscsi", 5, "uninstalling")
	if st, err := task.Status(ctx); err != nil || st.Status != client.TaskRunning {
		t.Fatalf("Status with a running entry = %+v, %v; want running", st, err)
	}
	s.Task(s.LastTaskID()).Complete(nil)
	if _, err := task.Wait(ctx); err != nil {
		t.Fatalf("Wait: %v", err)
	}
}

// TestInstallTaskSeededFromResponse pins the install-response seed: the
// install response carries the workflow's initial type, so a task whose
// workflow completes before the first poll still terminates instead of
// looping.
func TestInstallTaskSeededFromResponse(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	task, err := apps.Install(ctx, c, "com.ugreen.editor", "/volume1")
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	// Complete the task before Wait's first poll: the state is removed and
	// never observed, but the response seeded the task as started.
	s.Task(s.LastTaskID()).Complete(nil)
	if _, err := task.Wait(ctx); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if !s.AppInstalled("com.ugreen.editor") {
		t.Error("editor not installed after Wait")
	}
}

// TestInstallTaskIgnoresOtherCompletedState pins the stale-entry guard: a
// lingering completed uninstall entry (11) is not success for an install.
func TestInstallTaskIgnoresOtherCompletedState(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	task, err := apps.Install(ctx, c, "com.ugreen.editor", "/volume1")
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	// A previous uninstall's completed entry lingers while the install runs.
	s.SetAppState("com.ugreen.editor", apps.AppStateUninstallingCompleted, "uninstalling")
	st, err := task.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Status != client.TaskRunning {
		t.Fatalf("Status with a stale completed uninstall = %q, want %q", st.Status, client.TaskRunning)
	}
	// The install's completed type is terminal.
	s.SetAppState("com.ugreen.editor", apps.AppStateInstallingCompleted, "installing")
	st, err = task.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Status != client.TaskSuccess {
		t.Fatalf("Status with the install completed type = %q, want %q", st.Status, client.TaskSuccess)
	}
}

// TestStatusInstalledWithUpdate pins the mock's install enum: an app with
// install 2 is installed (with an update available), and start/stop work.
func TestStatusInstalledWithUpdate(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()
	s.SetAppInstall("com.ugreen.photo", apps.AppInstalledUpdateAvailable)

	st, err := apps.Status(ctx, c, "com.ugreen.photo")
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	photo := st["com.ugreen.photo"]
	if !photo.IsInstalled || photo.Install != apps.AppInstalledUpdateAvailable {
		t.Fatalf("photo status = %+v, want installed with install 2", photo)
	}
	if err := apps.Stop(ctx, c, "com.ugreen.photo"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	st, err = apps.Status(ctx, c, "com.ugreen.photo")
	if err != nil {
		t.Fatalf("Status after stop: %v", err)
	}
	if st["com.ugreen.photo"].IsRunning {
		t.Error("photo still running after Stop")
	}
	if err := apps.Start(ctx, c, "com.ugreen.photo"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	st, err = apps.Status(ctx, c, "com.ugreen.photo")
	if err != nil {
		t.Fatalf("Status after start: %v", err)
	}
	if !st["com.ugreen.photo"].IsRunning {
		t.Error("photo not running after Start")
	}
}

func TestInstallError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetAppInstallError(client.CodeNotFound, "app not found")

	_, err := apps.Install(context.Background(), c, "com.ugreen.editor", "/volume1")
	if err == nil {
		t.Fatal("Install: nil error, want *client.Error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("Install error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeNotFound)
	}
}

func TestInstallPreCheckFail(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	// An unknown app fails the pre-check before the install request is
	// sent.
	_, err := apps.Install(context.Background(), c, "com.ugreen.nope", "/volume1")
	if err == nil {
		t.Fatal("Install: nil error, want a pre-check failure")
	}
	if got := s.AppInstallCount(); got != 0 {
		t.Errorf("install count = %d, want 0 (pre-check failed first)", got)
	}
}

func TestInstallValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := apps.Install(context.Background(), c, "", "/volume1")
	if err == nil {
		t.Fatal("Install: nil error, want *validate.Error")
	}
	var valErr *validate.Error
	if !errors.As(err, &valErr) {
		t.Fatalf("Install error = %v, want *validate.Error", err)
	}
	if got := s.AppInstallCount(); got != 0 {
		t.Errorf("install count = %d, want 0 (request never sent)", got)
	}

	_, err = apps.Install(context.Background(), c, "com.ugreen.editor", "")
	if err == nil {
		t.Fatal("Install: nil error for empty volume, want *validate.Error")
	}
	if !errors.As(err, &valErr) {
		t.Fatalf("Install error = %v, want *validate.Error", err)
	}
}

func TestInstallTaskFailed(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	task, err := apps.Install(context.Background(), c, "com.ugreen.editor", "/volume1")
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	// A failed install surfaces as a workflow-state error in the poll.
	done := make(chan error, 1)
	go func() {
		_, err := task.Wait(context.Background())
		done <- err
	}()
	waitFor(t, 5*time.Second, func() bool { return s.AppStatesCount() >= 1 })
	s.SetAppStateError("com.ugreen.editor", client.CodeTaskFailed, "install failed")
	err = <-done
	if err == nil {
		t.Fatal("Wait: nil error, want *client.TaskFailedError")
	}
	var taskErr *client.TaskFailedError
	if !errors.As(err, &taskErr) {
		t.Fatalf("Wait error = %v, want *client.TaskFailedError", err)
	}
}

func TestUninstall(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	task, err := apps.Uninstall(context.Background(), c, "com.ugreen.iscsi")
	if err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if got := s.AppUninstallCount(); got != 1 {
		t.Errorf("uninstall count = %d, want 1", got)
	}
	// The uninstall is async: the app is still installed until the task
	// completes.
	if !s.AppInstalled("com.ugreen.iscsi") {
		t.Error("iscsi gone before the task completed, want still installed")
	}

	// Observe the running workflow before completing it.
	if st, err := task.Status(context.Background()); err != nil || st.Status != client.TaskRunning {
		t.Fatalf("Status before completion = %+v, %v; want running", st, err)
	}

	// Completing the task applies the uninstall.
	s.Task(s.LastTaskID()).Complete(nil)
	if _, err := task.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if s.AppInstalled("com.ugreen.iscsi") {
		t.Error("iscsi still installed after the uninstall, want gone")
	}
}

func TestUninstallError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetAppUninstallError(client.CodeNotFound, "app not found")

	_, err := apps.Uninstall(context.Background(), c, "com.ugreen.nope")
	if err == nil {
		t.Fatal("Uninstall: nil error, want *client.Error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("Uninstall error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeNotFound)
	}
}

func TestStartStop(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := apps.Stop(context.Background(), c, "com.ugreen.iscsi"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if s.AppRunning("com.ugreen.iscsi") {
		t.Error("iscsi still running after Stop, want stopped")
	}
	if got := s.AppCtlCount(); got != 1 {
		t.Errorf("ctl count = %d, want 1", got)
	}

	if err := apps.Start(context.Background(), c, "com.ugreen.iscsi"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !s.AppRunning("com.ugreen.iscsi") {
		t.Error("iscsi not running after Start, want running")
	}
	if got := s.AppCtlCount(); got != 2 {
		t.Errorf("ctl count = %d, want 2", got)
	}
}

func TestCtlError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetAppCtlError(client.CodeNotFound, "app not found")

	err := apps.Start(context.Background(), c, "com.ugreen.nope")
	if err == nil {
		t.Fatal("Start: nil error, want *client.Error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("Start error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeNotFound)
	}
}

func TestStatus(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	st, err := apps.Status(context.Background(), c, "com.ugreen.iscsi", "com.ugreen.editor")
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	iscsi, ok := st["com.ugreen.iscsi"]
	if !ok {
		t.Fatal("com.ugreen.iscsi missing from the status map")
	}
	if !iscsi.IsInstalled || !iscsi.IsRunning || !iscsi.IsEnable {
		t.Errorf("iscsi status = %+v, want installed+running+enabled", iscsi)
	}
	if iscsi.AppID != "com.ugreen.iscsi" {
		t.Errorf("AppID = %q, want com.ugreen.iscsi", iscsi.AppID)
	}
	// The uninstalled app is reported with is_installed false (the mock
	// reports every known app).
	editor, ok := st["com.ugreen.editor"]
	if !ok {
		t.Fatal("com.ugreen.editor missing from the status map")
	}
	if editor.IsInstalled {
		t.Error("editor is_installed = true, want false (not installed)")
	}
}

func TestStatusError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetAppStatusError(client.CodeNotFound, "status unavailable")

	_, err := apps.Status(context.Background(), c, "com.ugreen.iscsi")
	if err == nil {
		t.Fatal("Status: nil error, want *client.Error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("Status error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeNotFound)
	}
}

func TestStatusNoIDs(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := apps.Status(context.Background(), c)
	if err == nil {
		t.Fatal("Status: nil error, want an error for no app ids")
	}
	var verr *validate.Error
	if !errors.As(err, &verr) {
		t.Fatalf("Status error = %T, want *validate.Error", err)
	}
	if got := s.AppStatusCount(); got != 0 {
		t.Errorf("status count = %d, want 0 (request never sent)", got)
	}
}

func TestStates(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	// No workflow running: the states map is empty.
	states, err := apps.States(context.Background(), c)
	if err != nil {
		t.Fatalf("States: %v", err)
	}
	if len(states) != 0 {
		t.Fatalf("States = %v, want empty", states)
	}

	// An install registers a workflow state entry.
	if _, err := apps.Install(context.Background(), c, "com.ugreen.editor", "/volume1"); err != nil {
		t.Fatalf("Install: %v", err)
	}
	states, err = apps.States(context.Background(), c)
	if err != nil {
		t.Fatalf("States: %v", err)
	}
	st, ok := states["com.ugreen.editor"]
	if !ok {
		t.Fatal("com.ugreen.editor missing from the states map during install")
	}
	if st.Type != apps.AppStateInstallingCompleted && st.Type != 14 {
		t.Errorf("type = %d, want the install workflow type", st.Type)
	}
	if st.Error.Code != 0 {
		t.Errorf("error.code = %d, want 0 while the install proceeds", st.Error.Code)
	}
}

func TestStatesError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetAppStatesError(client.CodeNotFound, "states unavailable")

	_, err := apps.States(context.Background(), c)
	if err == nil {
		t.Fatal("States: nil error, want *client.Error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("States error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeNotFound)
	}
}
