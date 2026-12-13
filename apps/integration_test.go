package apps_test

// Integration tests against a real NAS (issue #19), gated by the
// UGREEN_TEST_APPS env flag (docs/testing.md). Run manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	UGREEN_TEST_APPS=1 \
//	go test ./apps/ -run TestAppsIntegration
//
// The test installs and uninstalls TextEdit (com.ugreen.editor) — a small,
// safe app whose install/uninstall cycles were verified during capture.
// The resource is uniquely identified (the app id) and cleanup is
// registered up front, so a failed or interrupted run cannot leave the
// app installed.

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/apps"
	"github.com/lareira/ugreen-go/client"
)

// testAppID is the app the integration test installs and uninstalls:
// TextEdit, a small utility app verified against the real NAS during
// capture (2026-09-02).
const testAppID = "com.ugreen.editor"

// appsTestEnabled reports whether the apps integration tests should run
// (UGREEN_TEST_APPS=1).
func appsTestEnabled() bool {
	return os.Getenv("UGREEN_TEST_APPS") == "1"
}

// appsIntegrationClient returns a logged-in client for the env-configured
// NAS, or skips the test when the env vars are absent.
func appsIntegrationClient(t *testing.T) *client.Client {
	t.Helper()
	host := os.Getenv("UGREEN_HOST")
	user := os.Getenv("UGREEN_USER")
	pass := os.Getenv("UGREEN_PASSWORD")
	if host == "" || user == "" || pass == "" {
		t.Skip("set UGREEN_HOST/UGREEN_USER/UGREEN_PASSWORD to run integration tests")
	}
	c, err := client.New(host, client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if _, err := c.Login(context.Background(), user, pass); err != nil {
		t.Fatalf("Login: %v", err)
	}
	return c
}

// installed reports whether the app is currently installed on the NAS.
func installed(t *testing.T, c *client.Client, appID string) bool {
	t.Helper()
	st, err := apps.Status(context.Background(), c, appID)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	s, ok := st[appID]
	return ok && s.IsInstalled
}

// waitRunning polls the app's service status until is_running equals want,
// or fails after timeout. The real NAS's start/stop is eventually
// consistent: /v1/app/ctl answers success before the service state flips,
// so an immediate status check can still report the previous state.
func waitRunning(t *testing.T, c *client.Client, appID string, want bool, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	last := !want
	for time.Now().Before(deadline) {
		st, err := apps.Status(context.Background(), c, appID)
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		last = st[appID].IsRunning
		if last == want {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Errorf("%s: is_running = %v after %s, want %v", appID, last, timeout, want)
}

// TestAppsIntegration exercises list → install → stop → start → status →
// uninstall against the real NAS. The app is uniquely identified (its
// app id) and cleanup is registered up front: the test uninstalls the app
// at the end (and first, if a previous run left it installed), so a
// failed or interrupted run cannot leave the app behind.
func TestAppsIntegration(t *testing.T) {
	if !appsTestEnabled() {
		t.Skip("set UGREEN_TEST_APPS=1 to run apps integration tests")
	}
	c := appsIntegrationClient(t)
	ctx := context.Background()

	// Cleanup: the app must not be installed when the test ends.
	t.Cleanup(func() {
		if installed(t, c, testAppID) {
			task, err := apps.Uninstall(ctx, c, testAppID)
			if err != nil {
				t.Logf("cleanup uninstall: %v", err)
				return
			}
			if _, err := task.Wait(ctx); err != nil {
				t.Logf("cleanup uninstall wait: %v", err)
			}
		}
	})

	// A previous run may have left the app installed; uninstall it first
	// so the install below starts from a clean state.
	if installed(t, c, testAppID) {
		task, err := apps.Uninstall(ctx, c, testAppID)
		if err != nil {
			t.Fatalf("pre-uninstall: %v", err)
		}
		if _, err := task.Wait(ctx); err != nil {
			t.Fatalf("pre-uninstall wait: %v", err)
		}
	}

	// List: the installed apps include the system apps.
	list, err := apps.List(ctx, c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) == 0 {
		t.Fatal("List: no installed apps")
	}
	found := false
	for _, a := range list {
		if a.AppID == "com.ugreen.filemgr" {
			found = true
			if a.Name("en-US") == "" {
				t.Error("filemgr: empty name")
			}
		}
	}
	if !found {
		t.Error("com.ugreen.filemgr missing from the installed list")
	}

	// Install TextEdit, waiting for the async install to complete.
	task, err := apps.Install(ctx, c, testAppID, "/volume1")
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if _, err := task.Wait(ctx); err != nil {
		t.Fatalf("Install wait: %v", err)
	}
	if !installed(t, c, testAppID) {
		t.Fatal("app not installed after Install wait")
	}

	// Stop, then start, then check the status. Both are eventually
	// consistent on the real NAS, so poll until the state flips.
	if err := apps.Stop(ctx, c, testAppID); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	waitRunning(t, c, testAppID, false, 20*time.Second)
	if err := apps.Start(ctx, c, testAppID); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitRunning(t, c, testAppID, true, 20*time.Second)
	st, err := apps.Status(ctx, c, testAppID)
	if err != nil {
		t.Fatalf("Status after start: %v", err)
	}
	if s := st[testAppID]; !s.IsRunning {
		t.Error("app not running after Start")
	}

	// Uninstall, waiting for the async uninstall to complete.
	task, err = apps.Uninstall(ctx, c, testAppID)
	if err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if _, err := task.Wait(ctx); err != nil {
		t.Fatalf("Uninstall wait: %v", err)
	}
	if installed(t, c, testAppID) {
		t.Fatal("app still installed after Uninstall wait")
	}
}

// TestAppsIntegrationListAll exercises the full-catalog list against the
// real NAS: the catalog includes installable apps beyond the installed
// ones.
func TestAppsIntegrationListAll(t *testing.T) {
	if !appsTestEnabled() {
		t.Skip("set UGREEN_TEST_APPS=1 to run apps integration tests")
	}
	c := appsIntegrationClient(t)
	ctx := context.Background()

	all, err := apps.List(ctx, c, apps.WithInstalledOnly(false))
	if err != nil {
		t.Fatalf("List all: %v", err)
	}
	installedOnly, err := apps.List(ctx, c)
	if err != nil {
		t.Fatalf("List installed: %v", err)
	}
	if len(all) <= len(installedOnly) {
		t.Errorf("catalog (%d) not larger than installed (%d)", len(all), len(installedOnly))
	}
	// The catalog carries the published version for installable apps.
	for _, a := range all {
		if !a.IsInstalled() && a.Version.Version == "" {
			t.Errorf("%s: installable app with empty published version", a.AppID)
		}
	}
}
