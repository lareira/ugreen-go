//go:build integration

package photos_test

// Integration tests against a real NAS (issue #24). The read-only test runs
// whenever the NAS env vars are set; the reindex test is gated by
// UGREEN_TEST_PHOTOS=1 (docs/testing.md). Run manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	go test -tags=integration ./photos/ -run TestPhotosIntegration
//
//	UGREEN_TEST_PHOTOS=1 go test -tags=integration ./photos/ -run TestPhotosReindexIntegration
//
// The read-only test verifies the captured wire shapes: the general settings,
// the app state, both libraries' folder-range readiness and folder range, the
// album listing, and a timeline page. The Photos app is optional
// (com.ugreen.photo); when it is not installed its endpoints answer 404
// and the tests skip.
//
// The reindex test starts the thumbnail-regeneration RPC, blocks on the task
// handle's Wait, and cancels any still-running scan on cleanup. It scans the
// NAS's real photo folders, so it is opt-in.

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/photos"
)

// photosTestEnabled reports whether the mutating reindex integration test
// should run (UGREEN_TEST_PHOTOS=1).
func photosTestEnabled() bool {
	return os.Getenv("UGREEN_TEST_PHOTOS") == "1"
}

// photosIntegrationClient returns a logged-in client for the env-configured
// NAS, or skips the test when the env vars are absent.
func photosIntegrationClient(t *testing.T) *client.Client {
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

// skipIfPhotosMissing skips when the Photos app is not installed: its
// endpoints answer 404 in that case.
func skipIfPhotosMissing(t *testing.T, err error) {
	t.Helper()
	var ugosErr *client.Error
	if errors.As(err, &ugosErr) && ugosErr.Code == client.CodeNotFound {
		t.Skip("Photos (com.ugreen.photo) is not installed on this NAS")
	}
}

// TestPhotosIntegrationReadOnly verifies the Photos app's read endpoints.
func TestPhotosIntegrationReadOnly(t *testing.T) {
	c := photosIntegrationClient(t)
	ctx := context.Background()

	general, err := photos.General(ctx, c)
	skipIfPhotosMissing(t, err)
	if err != nil {
		t.Fatalf("General: %v", err)
	}
	if general.ShowFolderView != 0 && general.ShowFolderView != 1 {
		t.Errorf("show_folder_view = %d, want a 0/1 switch", general.ShowFolderView)
	}

	app, err := photos.AppStatus(ctx, c, photos.AppID)
	skipIfPhotosMissing(t, err)
	if err != nil {
		t.Fatalf("AppStatus: %v", err)
	}
	if app.Status == 0 {
		t.Logf("Photos app reports status %d (not running); endpoint shape still verified", app.Status)
	}

	status, err := photos.FolderStatus(ctx, c)
	skipIfPhotosMissing(t, err)
	if err != nil {
		t.Fatalf("FolderStatus: %v", err)
	}
	if status.PersonalFolderStatus == 0 && status.SharedFolderStatus == 0 {
		t.Errorf("folder status = %+v, want at least one library configured", status)
	}

	for _, storage := range []photos.StorageType{photos.StoragePersonal, photos.StorageShared} {
		settings, err := photos.Folders(ctx, c, storage)
		skipIfPhotosMissing(t, err)
		if err != nil {
			t.Fatalf("Folders(%v): %v", storage, err)
		}
		if settings.ReindexStatus < photos.ScanNone || settings.ReindexStatus > photos.ScanDeleting {
			t.Errorf("Folders(%v) reindex status = %d, want a known scan status", storage, settings.ReindexStatus)
		}
	}

	albums, err := photos.Albums(ctx, c, photos.AlbumOptions{Storage: photos.StoragePersonal, Limit: 10})
	skipIfPhotosMissing(t, err)
	if err != nil {
		t.Fatalf("Albums: %v", err)
	}
	for _, album := range albums.Albums {
		if album.AlbumUUID == "" || album.AlbumName == "" {
			t.Errorf("album = %+v, want uuid and name", album)
		}
	}

	timeline, err := photos.Timeline(ctx, c, photos.TimelineOptions{
		Storage: photos.StoragePersonal, Limit: 10,
	})
	skipIfPhotosMissing(t, err)
	if err != nil {
		t.Fatalf("Timeline: %v", err)
	}
	for _, p := range timeline.Pictures {
		if p.Key() <= 0 || p.FileName == "" {
			t.Errorf("picture = %+v, want id and file name", p)
		}
	}
	if len(timeline.Pictures) > 0 {
		_, err := photos.PictureInfo(ctx, c, timeline.Pictures[0].Key())
		skipIfPhotosMissing(t, err)
		if err != nil {
			t.Errorf("PictureInfo: %v", err)
		}
	}
}

// TestPhotosReindexIntegration exercises the thumbnail-regeneration RPC and
// its task handle against the real NAS. It is opt-in because it scans the
// real photo folders.
func TestPhotosReindexIntegration(t *testing.T) {
	if !photosTestEnabled() {
		t.Skip("set UGREEN_TEST_PHOTOS=1 to run the reindex integration test")
	}
	c := photosIntegrationClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	task, err := photos.Reindex(ctx, c, photos.StoragePersonal, client.WithPollInterval(2*time.Second))
	skipIfPhotosMissing(t, err)
	if err != nil {
		t.Fatalf("Reindex: %v", err)
	}
	t.Cleanup(func() {
		if err := photos.CancelReindex(context.Background(), c, photos.StoragePersonal); err != nil {
			t.Logf("cleanup CancelReindex: %v", err)
		}
	})
	if _, err := task.Wait(ctx); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	settings, err := photos.Folders(context.Background(), c, photos.StoragePersonal)
	if err != nil {
		t.Fatalf("Folders after reindex: %v", err)
	}
	if settings.ReindexStatus.Busy() {
		t.Errorf("reindex status = %v after Wait, want a terminal state", settings.ReindexStatus)
	}
}
