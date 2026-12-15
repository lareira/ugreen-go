//go:build integration

package downloads_test

// Integration tests against a real NAS (issue #23). The read-only test runs
// whenever the NAS env vars are set; the mutating test is gated by
// UGREEN_TEST_DOWNLOADS=1 (docs/testing.md). Run manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	UGREEN_TEST_DOWNLOADS=1 \
//	go test -tags=integration ./downloads/ -run TestDownloadsIntegration
//
// The mutating test queues a small public URL, waits for the task (a download
// failure is tolerated: the queue/list/remove wire is what is under test),
// finds it in the listings, and removes it with its file. Cleanup is
// registered before the add and removes every task whose URL carries the
// test prefix, so an interrupted run cannot leave a task behind.
//
// The download center is an optional app (com.ugreen.downloadmgr); when it is
// not installed the endpoints answer 404 and the tests skip.

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/downloads"
)

// downloadsTestEnabled reports whether the mutating downloads integration
// test should run (UGREEN_TEST_DOWNLOADS=1).
func downloadsTestEnabled() bool {
	return os.Getenv("UGREEN_TEST_DOWNLOADS") == "1"
}

// downloadsIntegrationClient returns a logged-in client for the
// env-configured NAS, or skips the test when the env vars are absent.
func downloadsIntegrationClient(t *testing.T) *client.Client {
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

// skipIfDownloadCenterMissing skips when the download center app is not
// installed: the real NAS answers 404 for its endpoints in that case.
func skipIfDownloadCenterMissing(t *testing.T, err error) {
	t.Helper()
	var ugosErr *client.Error
	if errors.As(err, &ugosErr) && ugosErr.Code == client.CodeNotFound {
		t.Skip("download center (com.ugreen.downloadmgr) is not installed on this NAS")
	}
}

// findDownload returns the task whose URL starts with prefix, or nil.
func findDownload(t *testing.T, c *client.Client, prefix string) *downloads.Task {
	t.Helper()
	tasks, err := downloads.All(context.Background(), c)
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	for i := range tasks {
		if strings.HasPrefix(tasks[i].DownloadURL, prefix) {
			return &tasks[i]
		}
	}
	return nil
}

// cleanupDownloads removes every task whose URL carries the prefix.
func cleanupDownloads(t *testing.T, c *client.Client, prefix string) {
	t.Helper()
	tasks, err := downloads.All(context.Background(), c)
	if err != nil {
		// The download center is optional: when it is not installed, a 404
		// here is the same skip condition the tests use. Returning quietly
		// keeps a skipped test skipped instead of turning it into a failure.
		var ugosErr *client.Error
		if errors.As(err, &ugosErr) && ugosErr.Code == client.CodeNotFound {
			return
		}
		t.Errorf("cleanup list downloads: %v", err)
		return
	}
	for _, task := range tasks {
		if !strings.HasPrefix(task.DownloadURL, prefix) {
			continue
		}
		running := !task.Done() && !task.Failed()
		if err := downloads.Remove(context.Background(), c, task.ID, true, running); err != nil {
			t.Errorf("cleanup remove download %d: %v", task.ID, err)
		}
	}
}

// TestDownloadsIntegrationReadOnly is the read-only downloads integration
// test: the target directory, the global speed, and both listings.
func TestDownloadsIntegrationReadOnly(t *testing.T) {
	c := downloadsIntegrationClient(t)
	ctx := context.Background()

	target, err := downloads.Target(ctx, c)
	skipIfDownloadCenterMissing(t, err)
	if err != nil {
		t.Fatalf("Target: %v", err)
	}
	if target.Path == "" {
		t.Error("target path is empty")
	}

	if _, err := downloads.GlobalSpeed(ctx, c); err != nil {
		t.Fatalf("GlobalSpeed: %v", err)
	}
	if _, err := downloads.List(ctx, c); err != nil {
		t.Fatalf("List: %v", err)
	}
	if _, err := downloads.Completed(ctx, c); err != nil {
		t.Fatalf("Completed: %v", err)
	}
}

// TestDownloadsIntegration runs the mutating download flow: queue a small
// URL, wait for the task, find it in the listings, and remove it.
func TestDownloadsIntegration(t *testing.T) {
	if !downloadsTestEnabled() {
		t.Skip("set UGREEN_TEST_DOWNLOADS=1 to run the mutating downloads test")
	}
	c := downloadsIntegrationClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	// A unique query keeps cleanup precise; example.com serves a small, stable
	// page regardless of the query.
	downloadURL := "https://example.com/?tf-download-" + time.Now().Format("20060102-150405")
	t.Cleanup(func() { cleanupDownloads(t, c, downloadURL) })

	task, err := downloads.Add(ctx, c, downloadURL, "")
	skipIfDownloadCenterMissing(t, err)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	// The download itself may fail if the NAS cannot reach the host; the
	// queue/list/remove wire is what is under test, so a task failure is
	// tolerated while transport and protocol errors are not.
	if _, err := task.Wait(ctx); err != nil {
		var failed *client.TaskFailedError
		if !errors.As(err, &failed) {
			t.Fatalf("Wait: %v", err)
		}
		t.Logf("download task failed as tolerated: %v", err)
	}

	got := findDownload(t, c, downloadURL)
	if got == nil {
		t.Fatalf("queued download %s not found in the listings", downloadURL)
	}
	running := !got.Done() && !got.Failed()
	if err := downloads.Remove(context.Background(), c, got.ID, true, running); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if after := findDownload(t, c, downloadURL); after != nil {
		t.Errorf("download %s still present after remove", downloadURL)
	}
}
