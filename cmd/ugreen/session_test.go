package main

// Session-store tests (issue #9): auth.json and session.json are written
// with mode 0600 under the config directory ($UGREEN_CONFIG_DIR), missing
// files load as "no credentials / no session", and corrupt files are
// surfaced. Pure file I/O with no network — the second seam exception
// documented in docs/testing.md (like the validate package).

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/lareira/ugreen-go/client"
)

func TestSaveLoadAuthFile(t *testing.T) {
	dir := t.TempDir()
	auth := &authFile{Host: "nas.local", Username: "agent", Password: "secret", Insecure: true}
	if err := saveAuthFile(dir, auth); err != nil {
		t.Fatalf("saveAuthFile: %v", err)
	}
	got, err := loadAuthFile(dir)
	if err != nil {
		t.Fatalf("loadAuthFile: %v", err)
	}
	if *got != *auth {
		t.Errorf("loadAuthFile = %+v, want %+v", got, auth)
	}
	assertMode(t, filepath.Join(dir, authFileName), 0o600)
}

func TestLoadAuthFileMissing(t *testing.T) {
	got, err := loadAuthFile(t.TempDir())
	if err != nil {
		t.Fatalf("loadAuthFile: %v", err)
	}
	if got != nil {
		t.Errorf("loadAuthFile = %+v, want nil", got)
	}
}

func TestLoadAuthFileCorrupt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, authFileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAuthFile(dir); err == nil {
		t.Error("loadAuthFile(corrupt) = nil error, want error")
	}
}

func TestSaveLoadSessionFile(t *testing.T) {
	dir := t.TempDir()
	sess := &client.Session{Token: "tok", TokenID: "id", PublicKey: "key", AuthType: "header"}
	if err := saveSessionFile(dir, sess); err != nil {
		t.Fatalf("saveSessionFile: %v", err)
	}
	got, err := loadSessionFile(dir)
	if err != nil {
		t.Fatalf("loadSessionFile: %v", err)
	}
	if got == nil || *got != *sess {
		t.Errorf("loadSessionFile = %+v, want %+v", got, sess)
	}
	assertMode(t, filepath.Join(dir, sessionFileName), 0o600)
}

func TestLoadSessionFileMissingOrEmpty(t *testing.T) {
	dir := t.TempDir()
	got, err := loadSessionFile(dir)
	if err != nil || got != nil {
		t.Errorf("loadSessionFile(missing) = %v, %v; want nil, nil", got, err)
	}
	// A file without a usable session (empty token) also loads as none.
	if err := os.WriteFile(filepath.Join(dir, sessionFileName), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = loadSessionFile(dir)
	if err != nil || got != nil {
		t.Errorf("loadSessionFile(empty) = %v, %v; want nil, nil", got, err)
	}
}

func TestLoadSessionFileCorrupt(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, sessionFileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSessionFile(dir); err == nil {
		t.Error("loadSessionFile(corrupt) = nil error, want error")
	}
}

func TestDeleteSessionFile(t *testing.T) {
	dir := t.TempDir()
	if err := saveSessionFile(dir, &client.Session{Token: "t", TokenID: "i", PublicKey: "k"}); err != nil {
		t.Fatal(err)
	}
	if err := deleteSessionFile(dir); err != nil {
		t.Fatalf("deleteSessionFile: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, sessionFileName)); !os.IsNotExist(err) {
		t.Error("session.json still exists after delete")
	}
	// Deleting a missing file is not an error.
	if err := deleteSessionFile(dir); err != nil {
		t.Errorf("deleteSessionFile(missing): %v", err)
	}
}

func TestWriteFileEnforcesModeOnOverwrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, authFileName)
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := saveAuthFile(dir, &authFile{Host: "h"}); err != nil {
		t.Fatalf("saveAuthFile: %v", err)
	}
	assertMode(t, path, 0o600)
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Errorf("%s mode = %o, want %o", path, got, want)
	}
}
