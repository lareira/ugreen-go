//go:build integration

package theater_test

// Integration tests against a real NAS (issue #25). The read-only test runs
// whenever the NAS env vars are set; the mutating library test is gated by
// UGREEN_TEST_THEATER=1 and names a folder in UGREEN_THEATER_FOLDER. Run
// manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	go test -tags=integration ./theater/ -run TestTheaterIntegration
//
//	UGREEN_TEST_THEATER=1 UGREEN_THEATER_FOLDER=/volume1/media \
//	go test -tags=integration ./theater/ -run TestTheaterLifecycleIntegration
//
// The Theater app is optional (com.ugreen.videomgr); when it is not
// installed its endpoints answer 404 and the tests skip.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/theater"
)

func theaterTestEnabled() bool { return os.Getenv("UGREEN_TEST_THEATER") == "1" }

func theaterIntegrationClient(t *testing.T) *client.Client {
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

func skipIfTheaterMissing(t *testing.T, err error) {
	t.Helper()
	var ugosErr *client.Error
	if errors.As(err, &ugosErr) && ugosErr.Code == client.CodeNotFound {
		t.Skip("Theater (com.ugreen.videomgr) is not installed on this NAS")
	}
}

// TestTheaterIntegration verifies the Theater app's read endpoints.
func TestTheaterIntegration(t *testing.T) {
	c := theaterIntegrationClient(t)
	ctx := context.Background()

	libs, err := theater.Libraries(ctx, c)
	skipIfTheaterMissing(t, err)
	if err != nil {
		t.Fatalf("Libraries: %v", err)
	}
	if _, err := theater.ScanStatuses(ctx, c, false); err != nil {
		t.Fatalf("ScanStatuses: %v", err)
	}
	if _, err := theater.Users(ctx, c); err != nil {
		t.Fatalf("Users: %v", err)
	}
	if _, err := theater.Preferences(ctx, c); err != nil {
		t.Fatalf("Preferences: %v", err)
	}
	if _, err := theater.DataSourceConfig(ctx, c); err != nil {
		t.Fatalf("DataSourceConfig: %v", err)
	}
	if _, err := theater.TMDB(ctx, c); err != nil {
		t.Fatalf("TMDB: %v", err)
	}
	if _, err := theater.Host(ctx, c); err != nil {
		t.Fatalf("Host: %v", err)
	}
	if _, err := theater.SkipperStatus(ctx, c); err != nil {
		t.Fatalf("SkipperStatus: %v", err)
	}
	if _, err := theater.RecentlyPlayed(ctx, c, 0, 0); err != nil {
		t.Fatalf("RecentlyPlayed: %v", err)
	}
	if _, err := theater.RecentlyUpdated(ctx, c, 0, 0); err != nil {
		t.Fatalf("RecentlyUpdated: %v", err)
	}

	if len(libs) == 0 {
		t.Skip("no media library configured")
	}
	lib := libs[0]
	detail, err := theater.Library(ctx, c, lib.ID)
	if err != nil {
		t.Fatalf("Library(%d): %v", lib.ID, err)
	}
	if detail.Library.Name != lib.Name {
		t.Errorf("detail name = %q, want %q", detail.Library.Name, lib.Name)
	}
	if _, err := theater.Videos(ctx, c, theater.VideoOptions{LibraryID: lib.ID, PageSize: 10}); err != nil {
		t.Fatalf("Videos: %v", err)
	}
	if _, err := theater.Collections(ctx, c, lib.ID, 1, ""); err != nil {
		t.Fatalf("Collections: %v", err)
	}
}

// TestTheaterLifecycleIntegration creates, renames, scans, and deletes a
// uniquely named media library. It is opt-in because it configures a real
// folder and may scan it.
func TestTheaterLifecycleIntegration(t *testing.T) {
	if !theaterTestEnabled() {
		t.Skip("set UGREEN_TEST_THEATER=1 to run the Theater lifecycle test")
	}
	folder := os.Getenv("UGREEN_THEATER_FOLDER")
	if folder == "" {
		t.Skip("set UGREEN_THEATER_FOLDER to a folder to index")
	}
	c := theaterIntegrationClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	name := fmt.Sprintf("tf-theater-%d", time.Now().Unix())
	created, err := theater.CreateLibrary(ctx, c, theater.LibraryCreateRequest{
		Name: name, Language: "en-US", Folders: []string{folder},
	})
	skipIfTheaterMissing(t, err)
	if err != nil {
		t.Fatalf("CreateLibrary: %v", err)
	}
	t.Cleanup(func() {
		if err := theater.DeleteLibrary(context.Background(), c, created.ID); err != nil {
			t.Errorf("cleanup DeleteLibrary: %v", err)
		}
	})
	task, err := theater.Scan(ctx, c, theater.ScanRequest{LibraryID: created.ID, Type: theater.ScanAdd},
		client.WithPollInterval(2*time.Second))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if _, err := task.Wait(ctx); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	// The NAS refuses a rename while a scan is still running.
	if _, err := theater.RenameLibrary(ctx, c, created.ID, name+"-renamed"); err != nil {
		t.Fatalf("RenameLibrary: %v", err)
	}
}
