package main

// CLI volumes-command tests (issue #17), run against the mock UGOS
// server — the single test seam of the SDK (docs/testing.md). They drive
// the CLI through run() and assert external behavior: exit codes,
// stdout, --dry-run previews, and -o json output.

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// volumesArgs are the flags that point the CLI at the mock, after a
// cached session exists (see loginCLI).
func volumesArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestVolumesList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"volumes", "list"}, volumesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("volumes list exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"Volume 1", "ext4", "/volume1"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestVolumesListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "volumes", "list"}, volumesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("volumes list -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Volumes []struct {
			Name       string `json:"name"`
			Filesystem string `json:"filesystem"`
			PoolName   string `json:"poolname"`
		} `json:"volumes"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got.Volumes) != 1 {
		t.Fatalf("volumes = %+v, want 1", got.Volumes)
	}
	if got.Volumes[0].Name != "volume1" || got.Volumes[0].Filesystem != "ext4" || got.Volumes[0].PoolName != "pool1" {
		t.Errorf("volume = %+v, want volume1/ext4/pool1", got.Volumes[0])
	}
}

func TestVolumesListDryRunRejected(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{"--dry-run", "volumes", "list"}, volumesArgs(s)...)...)
	if code == 0 {
		t.Fatal("volumes list --dry-run exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "mutating commands only") {
		t.Errorf("stderr = %q, want the dry-run rejection", stderr)
	}
}

func TestVolumesCreate(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"volumes", "create", "--pool", "pool1", "--size", "17GB", "--filesystem", "ext4",
	}, volumesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("volumes create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created volume 17GB on pool1") {
		t.Errorf("stdout = %q, want the create confirmation", stdout)
	}
	if got := s.VolumeCount(); got != 2 {
		t.Errorf("volume count = %d, want 2", got)
	}
}

func TestVolumesCreateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "volumes", "create", "--pool", "pool1", "--size", "17GB", "--filesystem", "ext4",
	}, volumesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("volumes create --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/storage/volume/createWithPool") {
		t.Errorf("stdout = %q, want the request preview", stdout)
	}
	if !strings.Contains(stdout, `"pool": "pool1"`) {
		t.Errorf("stdout = %q, want the previewed body", stdout)
	}
	if got := s.VolumeCount(); got != 1 {
		t.Errorf("volume count = %d, want 1 (dry-run sends nothing)", got)
	}
}

func TestVolumesCreateValidates(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"volumes", "create", "--pool", "pool1", "--size", "", "--filesystem", "ext4",
	}, volumesArgs(s)...)...)
	if code == 0 {
		t.Fatal("volumes create with empty size exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "size") {
		t.Errorf("stderr = %q, want the validation error naming size", stderr)
	}
	if got := s.VolumeCreateCount(); got != 0 {
		t.Errorf("create count = %d, want 0 (no request sent)", got)
	}
}

func TestVolumesDelete(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// Create a second volume so there is something to delete.
	runCLI(t, dir, append([]string{
		"volumes", "create", "--pool", "pool1", "--size", "17GB", "--filesystem", "ext4",
	}, volumesArgs(s)...)...)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"volumes", "delete", "--device", "/dev/mapper/ug_A5AB5F_1765636904_pool1-volume2",
	}, volumesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("volumes delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted volume") {
		t.Errorf("stdout = %q, want the delete confirmation", stdout)
	}
	if got := s.VolumeCount(); got != 1 {
		t.Errorf("volume count = %d, want 1", got)
	}
}

func TestVolumesDeleteWrongPassword(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// Simulate a stale password in auth.json while the cached session is
	// still valid (e.g. the password changed on the NAS).
	if err := saveAuthFile(dir, &authFile{
		Host: s.URL(), Username: testUser, Password: "wrong", Insecure: true,
	}); err != nil {
		t.Fatalf("saveAuthFile: %v", err)
	}

	_, stderr, code := runCLI(t, dir, append([]string{
		"volumes", "delete", "--device", "/dev/mapper/ug_A5AB5F_1765636904_pool1-volume1",
	}, volumesArgs(s)...)...)
	if code == 0 {
		t.Fatal("volumes delete with wrong password exit code = 0, want failure")
	}
	if !strings.Contains(stderr, "1115") {
		t.Errorf("stderr = %q, want the 1115 incorrect-password error", stderr)
	}
	if got := s.VolumeCount(); got != 1 {
		t.Errorf("volume count = %d, want 1 (delete must not succeed)", got)
	}
}

func TestVolumesDeleteDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "volumes", "delete", "--device", "/dev/mapper/ug_A5AB5F_1765636904_pool1-volume1",
	}, volumesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("volumes delete --dry-run exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "POST /v1/storage/volume/delete") {
		t.Errorf("stdout = %q, want the request preview", stdout)
	}
	if got := s.VolumeDeleteCount(); got != 0 {
		t.Errorf("delete count = %d, want 0 (dry-run sends nothing)", got)
	}
}

func TestVolumesUsage(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"volumes", "usage", "--pool", "pool1", "--volume", "volume1",
	}, volumesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("volumes usage exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "total") || !strings.Contains(stdout, "available") {
		t.Errorf("stdout = %q, want the usage breakdown", stdout)
	}
}

func TestVolumesUsageJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"-o", "json", "volumes", "usage", "--pool", "pool1", "--volume", "volume1",
	}, volumesArgs(s)...)...)
	if code != 0 {
		t.Fatalf("volumes usage -o json exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		Total     int64 `json:"total"`
		Available int64 `json:"available"`
		Finished  bool  `json:"finished"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if got.Total <= 0 || got.Available <= 0 || !got.Finished {
		t.Errorf("usage = %+v, want total/available > 0 and finished", got)
	}
}
