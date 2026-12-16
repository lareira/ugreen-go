package main

// Theater CLI-command tests (issue #25), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They drive the CLI
// through run() and assert text and -o json output, --dry-run previews, and
// the library create/rename/delete flow.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

func theaterArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestTheaterLibraries(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"theater", "libraries"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("theater libraries exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"Movies", "3 videos", "finished", "/volume1/media/movies"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestTheaterLibrariesJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "theater", "libraries"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("theater libraries -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Libraries []struct {
			ID   int    `json:"media_lib_set_id"`
			Name string `json:"media_name"`
		} `json:"libraries"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got.Libraries) != 1 || got.Libraries[0].ID != 1 || got.Libraries[0].Name != "Movies" {
		t.Errorf("libraries = %+v", got.Libraries)
	}
}

func TestTheaterLibraryCRUD(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"theater", "library", "create", "--name", "Shows", "--folder", "/volume1/media/shows", "--tv",
	}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("library create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created media library 2") {
		t.Fatalf("stdout = %q, want the created library", stdout)
	}
	if body := s.LastTheaterBody("media_lib_create"); !strings.Contains(body, `"media_name":"Shows"`) {
		t.Errorf("create body = %s, want the name", body)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"theater", "library", "get", "2"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("library get exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "name: Shows") || !strings.Contains(stdout, "folders: /volume1/media/shows") {
		t.Errorf("stdout = %q, want the library", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"theater", "library", "rename", "2", "Series"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("library rename exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "renamed media library 2") {
		t.Errorf("stdout = %q, want the rename confirmation", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"theater", "library", "delete", "2"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("library delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted media library 2") {
		t.Errorf("stdout = %q, want the delete confirmation", stdout)
	}
	if n := s.TheaterLibraryCount(); n != 1 {
		t.Errorf("library count = %d, want 1", n)
	}
}

func TestTheaterLibraryCreateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "-o", "json", "theater", "library", "create", "--name", "Shows", "--folder", "/volume1/media/shows",
	}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("library create --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Method string `json:"method"`
		Path   string `json:"path"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Method != "POST" || got.Path != "/v1/video/media_lib/create" {
		t.Errorf("preview = %+v", got)
	}
	if s.TheaterRequestCount("media_lib_create") != 0 {
		t.Error("dry-run sent the create request")
	}
}

func TestTheaterScanStatus(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"theater", "scan-status"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("scan-status exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "Movies\tfinished\t3/3") {
		t.Errorf("stdout = %q, want the library scan state", stdout)
	}
}

func TestTheaterCollectionsAndRecent(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"theater", "collections", "--library", "1"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("collections exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "Favorites") {
		t.Errorf("stdout = %q, want the default collection", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"theater", "collection", "create", "--library", "1", "Sci-Fi"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("collection create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created collection Sci-Fi") {
		t.Errorf("stdout = %q, want the created collection", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"theater", "collection", "delete", "--library", "1", "11"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("collection delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted collection 11") {
		t.Errorf("stdout = %q, want the delete confirmation", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"theater", "collection", "rename", "--library", "1", "10", "Best"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("collection rename exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "renamed collection 10 to Best") {
		t.Errorf("stdout = %q, want the rename confirmation", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"theater", "search", "arr"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("search exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "video\t101\tArrival") {
		t.Errorf("stdout = %q, want the movie result", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"theater", "library", "sort", "1"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("library sort exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "reordered 1 media libraries") {
		t.Errorf("stdout = %q, want the sort confirmation", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"theater", "recent", "played"}, theaterArgs(s)...)...)
	if code != 0 {
		t.Fatalf("recent played exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "Arrival") {
		t.Errorf("stdout = %q, want the recently played video", stdout)
	}
}

func TestTheaterScanDryRunRejectsNegativeID(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "theater", "library", "scan", "--id", "-1"}, theaterArgs(s)...)...)
	if code == 0 || !strings.Contains(stderr, "must not be negative") {
		t.Fatalf("scan --id -1 = code %d, stderr %q; want the id guard", code, stderr)
	}
}

func TestTheaterReadOnlyDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "theater", "libraries"}, theaterArgs(s)...)...)
	if code == 0 {
		t.Fatal("theater libraries --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}
