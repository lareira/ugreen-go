package main

// CLI iSCSI-command tests (issue #18), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They drive the CLI
// through run() and assert exit codes, stdout, --dry-run previews, and the
// read-modify-write updates.

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/internal/mockugos"
)

// iscsiArgs point the CLI at the mock after a cached session exists.
func iscsiArgs(s *mockugos.Server) []string {
	return []string{"--host", s.URL(), "--insecure"}
}

func TestISCSILUNList(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"iscsi", "lun", "list"}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	for _, want := range []string{"data-lun", "volume1", "thin", "normal"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout missing %q:\n%s", want, stdout)
		}
	}
}

func TestISCSILUNListJSON(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"-o", "json", "iscsi", "lun", "list"}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	var got struct {
		LUNs []struct {
			ID     int    `json:"id"`
			Name   string `json:"name"`
			Size   int64  `json:"size"`
			Volume string `json:"volume_name"`
			Type   string `json:"type"`
		} `json:"luns"`
	}
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v (%q)", err, stdout)
	}
	if len(got.LUNs) != 1 || got.LUNs[0].ID != 1 || got.LUNs[0].Name != "data-lun" {
		t.Errorf("luns = %+v, want data-lun", got.LUNs)
	}
}

func TestISCSILUNCreateDryRun(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "iscsi", "lun", "create", "--name", "new", "--size", "2",
		"--volume", "volume1",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, `"name": "new"`) || !strings.Contains(stdout, `"volume_name": "volume1"`) {
		t.Errorf("preview = %q, want the request body", stdout)
	}
	if got := s.ISCSICountFor("lun/create"); got != 0 {
		t.Errorf("create calls = %d, want 0 (dry run)", got)
	}
}

func TestISCSILUNCreateAndDelete(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "lun", "create", "--name", "new", "--size", "2",
		"--volume", "volume1", "--type", "thick",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created LUN new") {
		t.Errorf("stdout = %q, want the created message", stdout)
	}
	if got := s.ISCSILUNCount(); got != 2 {
		t.Fatalf("LUNs = %d, want 2", got)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"iscsi", "lun", "delete", "1"}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted LUN 1") {
		t.Errorf("stdout = %q, want the deleted message", stdout)
	}
	if got := s.ISCSILUNCount(); got != 1 {
		t.Errorf("LUNs after delete = %d, want 1", got)
	}
}

func TestISCSILUNUpdate(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "lun", "update", "1", "--description", "changed", "--enable-fua",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "updated LUN 1") {
		t.Errorf("stdout = %q, want the updated message", stdout)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastISCSIBody("lun/update")), &raw); err != nil {
		t.Fatalf("update body is not JSON: %v", err)
	}
	if raw["desc"] != "changed" || raw["enable_fua"] != true || raw["name"] != "data-lun" {
		t.Errorf("update body = %v, want the overlaid fields", raw)
	}
}

func TestISCSILUNUpdateGroupAccess(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "lun", "update", "1", "--group-access", "1:rw",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "updated LUN 1") {
		t.Errorf("stdout = %q, want the updated message", stdout)
	}
	var raw struct {
		GroupAccess []struct {
			GroupID    int    `json:"group_id"`
			GroupName  string `json:"group_name"`
			AccessMode string `json:"access_mode"`
		} `json:"group_access"`
	}
	if err := json.Unmarshal([]byte(s.LastISCSIBody("lun/update")), &raw); err != nil {
		t.Fatalf("update body is not JSON: %v", err)
	}
	if len(raw.GroupAccess) != 1 || raw.GroupAccess[0].GroupID != 1 || raw.GroupAccess[0].GroupName != "workstations" || raw.GroupAccess[0].AccessMode != "rw" {
		t.Errorf("group_access = %+v, want group 1 rw", raw.GroupAccess)
	}

	_, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "lun", "update", "1", "--clear-group-access",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("clear exit code = %d, stderr = %q", code, stderr)
	}
	if err := json.Unmarshal([]byte(s.LastISCSIBody("lun/update")), &raw); err != nil {
		t.Fatalf("clear body is not JSON: %v", err)
	}
	if raw.GroupAccess == nil || len(raw.GroupAccess) != 0 {
		t.Errorf("group_access = %v, want an empty list", raw.GroupAccess)
	}
}

func TestISCSITargetCreateMutualCHAPBody(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "target", "create", "--name", "chap-target",
		"--iqn", "iqn.2025-03.com.ugreen:chap-target", "--lun-id", "1",
		"--chap-type", "custom", "--chap-user", "user", "--chap-password", "supersecret123",
		"--mutual", "--mutual-user", "muser", "--mutual-password", "supersecret456",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	var raw struct {
		CHAPType string `json:"chap_type"`
		CHAPInfo struct {
			Type           int    `json:"type"`
			Password       string `json:"password"`
			MutualPassword string `json:"mutual_password"`
		} `json:"chap_info"`
	}
	if err := json.Unmarshal([]byte(s.LastISCSIBody("target/create")), &raw); err != nil {
		t.Fatalf("create body is not JSON: %v", err)
	}
	if raw.CHAPType != "custom" || raw.CHAPInfo.Type != 2 {
		t.Errorf("chap = %+v, want custom type 2", raw)
	}
	if raw.CHAPInfo.Password == "" || raw.CHAPInfo.Password == "supersecret123" {
		t.Errorf("password = %q, want a sealed value", raw.CHAPInfo.Password)
	}
	if raw.CHAPInfo.MutualPassword == "" || raw.CHAPInfo.MutualPassword == "supersecret456" {
		t.Errorf("mutual password = %q, want a sealed value", raw.CHAPInfo.MutualPassword)
	}
}

func TestISCSISettingsCHAPRequiresPasswords(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "setting", "set", "--chap-type", "1", "--chap-user", "user",
	}, iscsiArgs(s)...)...)
	if code == 0 {
		t.Fatal("enabling CHAP without a password: exit code 0, want failure")
	}
	if !strings.Contains(stderr, "chap-password is required") {
		t.Errorf("stderr = %q, want the password requirement", stderr)
	}

	if _, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "setting", "set", "--chap-type", "1", "--chap-user", "user",
		"--chap-password", "supersecret123",
	}, iscsiArgs(s)...)...); code != 0 {
		t.Fatalf("enable CHAP exit code = %d, stderr = %q", code, stderr)
	}

	_, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "setting", "set", "--chap-type", "2", "--mutual-user", "muser",
	}, iscsiArgs(s)...)...)
	if code == 0 {
		t.Fatal("switching to mutual CHAP without a mutual password: exit code 0, want failure")
	}
	if !strings.Contains(stderr, "mutual-password is required") {
		t.Errorf("stderr = %q, want the mutual password requirement", stderr)
	}
}

func TestISCSITargetUpdateCHAPFlagsRequireCustom(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	for _, args := range [][]string{
		{"iscsi", "target", "update", "1", "--chap-user", "user"},
		{"iscsi", "target", "update", "1", "--chap-type", "close", "--mutual"},
	} {
		_, stderr, code := runCLI(t, dir, append(args, iscsiArgs(s)...)...)
		if code == 0 {
			t.Fatalf("%v: exit code 0, want failure", args)
		}
		if !strings.Contains(stderr, "CHAP flags require --chap-type custom") {
			t.Errorf("%v: stderr = %q, want the CHAP flag requirement", args, stderr)
		}
	}
}

func TestISCSITargetUpdateSwitchingToMutualRequiresPassword(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	// Turn CHAP on as one-way first.
	if _, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "target", "update", "1", "--chap-type", "custom",
		"--chap-user", "user", "--chap-password", "supersecret123",
	}, iscsiArgs(s)...)...); code != 0 {
		t.Fatalf("enable one-way CHAP exit code = %d, stderr = %q", code, stderr)
	}

	_, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "target", "update", "1", "--mutual", "--mutual-user", "muser",
	}, iscsiArgs(s)...)...)
	if code == 0 {
		t.Fatal("switching to mutual CHAP without a mutual password: exit code 0, want failure")
	}
	if !strings.Contains(stderr, "mutual-password is required") {
		t.Errorf("stderr = %q, want the mutual password requirement", stderr)
	}
}

func TestISCSILUNUpdateSizeTypeKeepsBytes(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "lun", "update", "1", "--size-type", "TB",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	var raw struct {
		Size     float64 `json:"size"`
		SizeType string  `json:"size_type"`
	}
	if err := json.Unmarshal([]byte(s.LastISCSIBody("lun/update")), &raw); err != nil {
		t.Fatalf("update body is not JSON: %v", err)
	}
	if raw.SizeType != "TB" || math.Abs(raw.Size-10.0/1024) > 1e-9 {
		t.Errorf("size = %v %s, want 10 GB expressed as TB", raw.Size, raw.SizeType)
	}
}

func TestISCSILUNUpdateClearGroupAccessFalse(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	if _, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "lun", "update", "1", "--group-access", "1:rw",
	}, iscsiArgs(s)...)...); code != 0 {
		t.Fatalf("set group access exit code = %d, stderr = %q", code, stderr)
	}

	_, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "lun", "update", "1", "--clear-group-access=false",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	var raw struct {
		GroupAccess []struct {
			GroupID int `json:"group_id"`
		} `json:"group_access"`
	}
	if err := json.Unmarshal([]byte(s.LastISCSIBody("lun/update")), &raw); err != nil {
		t.Fatalf("update body is not JSON: %v", err)
	}
	if len(raw.GroupAccess) != 1 || raw.GroupAccess[0].GroupID != 1 {
		t.Errorf("group_access = %v, want the existing rule kept", raw.GroupAccess)
	}
}

func TestISCSITargetUpdateCustomRequiresPassword(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "target", "update", "1", "--chap-type", "custom", "--chap-user", "user",
	}, iscsiArgs(s)...)...)
	if code == 0 {
		t.Fatal("target update enabling custom CHAP without a password: exit code 0, want failure")
	}
	if !strings.Contains(stderr, "chap-password is required") {
		t.Errorf("stderr = %q, want the password requirement", stderr)
	}
}

func TestISCSITargetCreateCHAPFlagsRequireCustom(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "target", "create", "--name", "t", "--iqn", "iqn.x", "--lun-id", "1", "--mutual",
	}, iscsiArgs(s)...)...)
	if code == 0 {
		t.Fatal("target create with --mutual but no custom CHAP: exit code 0, want failure")
	}
	if !strings.Contains(stderr, "CHAP flags require --chap-type custom") {
		t.Errorf("stderr = %q, want the CHAP flag requirement", stderr)
	}
}

func TestISCSILUNUpdateUnknownGroupAccess(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	_, stderr, code := runCLI(t, dir, append([]string{
		"iscsi", "lun", "update", "1", "--group-access", "999:rw",
	}, iscsiArgs(s)...)...)
	if code == 0 {
		t.Fatal("group access with unknown group: exit code 0, want failure")
	}
	if !strings.Contains(stderr, "group 999 not found") {
		t.Errorf("stderr = %q, want the unknown-group error", stderr)
	}
}

func TestISCSITargetTools(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"iscsi", "target", "list"}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("list exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "target1") || !strings.Contains(stdout, "luns=1") {
		t.Errorf("stdout = %q, want target1 with its LUN", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "target", "create", "--name", "target2",
		"--iqn", "iqn.2025-03.com.ugreen:target-2.mock", "--lun-id", "1",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created target target2") {
		t.Errorf("stdout = %q, want the created message", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "target", "update", "1", "--enable-head-crc",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("update exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "updated target 1") {
		t.Errorf("stdout = %q, want the updated message", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "target", "enable", "1", "--disable",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("enable exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "disabled target 1") {
		t.Errorf("stdout = %q, want disabled", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "target", "delete", "2", "--with-luns",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted target 2") {
		t.Errorf("stdout = %q, want the deleted message", stdout)
	}
	if got := s.ISCSITargetCount(); got != 1 {
		t.Errorf("targets = %d, want 1", got)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "target", "connections", "--target", "target1",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("connections exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "no connections") {
		t.Errorf("stdout = %q, want no connections", stdout)
	}
}

func TestISCSITargetCreateCHAPInfoTypePreview(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{
		"--dry-run", "iscsi", "target", "create", "--name", "chap-target",
		"--iqn", "iqn.2025-03.com.ugreen:chap-target", "--lun-id", "1",
		"--chap-type", "custom", "--chap-user", "user", "--chap-password", "secret123456",
		"--chap-info-type", "2", "--mutual-user", "muser", "--mutual-password", "secret654321",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, `"type": 2`) {
		t.Errorf("preview = %q, want chap_info.type 2", stdout)
	}
	if !strings.Contains(stdout, "<sealed-on-send>") {
		t.Errorf("preview = %q, want sealed password placeholders", stdout)
	}
}

func TestISCSIGroupTools(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"iscsi", "group", "list"}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("list exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "workstations") {
		t.Errorf("stdout = %q, want workstations", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "group", "create", "--name", "devs", "--iqn", "iqn.1994-05.com.redhat:dev",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("create exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "created group devs") {
		t.Errorf("stdout = %q, want the created message", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "group", "update", "1", "--add-iqn", "iqn.1994-05.com.redhat:extra",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("update exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "updated group 1") {
		t.Errorf("stdout = %q, want the updated message", stdout)
	}
	var raw map[string]any
	if err := json.Unmarshal([]byte(s.LastISCSIBody("group/update")), &raw); err != nil {
		t.Fatalf("update body is not JSON: %v", err)
	}
	iqns, ok := raw["iqns"].([]any)
	if !ok || len(iqns) != 2 {
		t.Errorf("update iqns = %v, want the seeded IQN plus the added one", raw["iqns"])
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{"iscsi", "group", "delete", "1"}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("delete exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "deleted group 1") {
		t.Errorf("stdout = %q, want the deleted message", stdout)
	}
}

func TestISCSISettings(t *testing.T) {
	s := newMock(t)
	dir := loginCLI(t, s)

	stdout, stderr, code := runCLI(t, dir, append([]string{"iscsi", "setting", "get"}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("get exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "port=3260") {
		t.Errorf("stdout = %q, want the default port", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "setting", "set", "--port", "3261",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("set exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "updated iSCSI settings") {
		t.Errorf("stdout = %q, want the updated message", stdout)
	}

	stdout, stderr, code = runCLI(t, dir, append([]string{
		"iscsi", "setting", "port-check", "3261",
	}, iscsiArgs(s)...)...)
	if code != 0 {
		t.Fatalf("port-check exit code = %d, stderr = %q", code, stderr)
	}
	if !strings.Contains(stdout, "available=true") {
		t.Errorf("stdout = %q, want available", stdout)
	}
}
