package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/credentials"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

// newTestClient builds a client pointed at the mock, mirroring the CLI
// test setup (cmd/ugreen/auth_test.go).
func newTestClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return c
}

// connectClient starts an httptest server for h and connects an MCP
// client to it. The session is closed before the server, so the client's
// standalone SSE stream terminates first.
func connectClient(t *testing.T, h http.Handler) *mcp.ClientSession {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1"}, nil)
	cs, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: ts.URL}, nil)
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// callTool invokes a tool and returns its text content.
func callTool(t *testing.T, cs *mcp.ClientSession, name string) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name})
	if err != nil {
		t.Fatalf("CallTool(%s): %v", name, err)
	}
	if res.IsError {
		t.Fatalf("CallTool(%s): unexpected tool error: %v", name, res.Content)
	}
	if len(res.Content) != 1 {
		t.Fatalf("CallTool(%s): got %d content blocks, want 1", name, len(res.Content))
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("CallTool(%s): content is %T, want *TextContent", name, res.Content[0])
	}
	return tc.Text
}

// TestToolRegistration verifies the tools are named ugreen_<domain>_<action>
// and that the auth domain's four operations are registered.
func TestToolRegistration(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	got := make(map[string]bool, len(res.Tools))
	for _, tool := range res.Tools {
		got[tool.Name] = true
	}
	want := []string{
		"ugreen_auth_login",
		"ugreen_auth_logout",
		"ugreen_auth_status",
		"ugreen_auth_heartbeat",
		"ugreen_system_info",
		"ugreen_system_firmware",
		"ugreen_system_stats",
		"ugreen_volumes_list",
		"ugreen_volumes_create",
		"ugreen_volumes_delete",
		"ugreen_volumes_usage",
		"ugreen_files_list",
		"ugreen_files_create",
		"ugreen_files_move",
		"ugreen_files_copy",
		"ugreen_files_delete",
		"ugreen_files_rename",
		"ugreen_files_upload",
		"ugreen_files_download",
		"ugreen_apps_list",
		"ugreen_apps_install",
		"ugreen_apps_uninstall",
		"ugreen_apps_start",
		"ugreen_apps_stop",
		"ugreen_apps_status",
		"ugreen_logs_list",
		"ugreen_logs_filters",
		"ugreen_logs_export",
		"ugreen_syncbackup_status",
		"ugreen_syncbackup_connections_list",
		"ugreen_syncbackup_connections_create",
		"ugreen_syncbackup_tasks_list",
		"ugreen_syncbackup_tasks_create",
		"ugreen_syncbackup_tasks_update",
		"ugreen_syncbackup_tasks_get",
		"ugreen_syncbackup_tasks_start",
		"ugreen_syncbackup_tasks_stop",
		"ugreen_syncbackup_tasks_delete",
		"ugreen_syncbackup_tasks_check_name",
		"ugreen_syncbackup_tasks_check_paths",
		"ugreen_syncbackup_logs_summary",
		"ugreen_syncbackup_logs_tasks",
		"ugreen_syncbackup_logs_transfers",
		"ugreen_syncbackup_logs_operations",
		"ugreen_syncbackup_pools",
		"ugreen_syncbackup_device",
		"ugreen_syncbackup_api_key",
		"ugreen_user_list",
		"ugreen_user_get",
		"ugreen_user_create",
		"ugreen_user_update",
		"ugreen_user_delete",
		"ugreen_group_list",
		"ugreen_group_get",
		"ugreen_group_create",
		"ugreen_group_update",
		"ugreen_group_delete",
		"ugreen_shares_list",
		"ugreen_shares_get",
		"ugreen_shares_create",
		"ugreen_shares_update",
		"ugreen_shares_delete",
		"ugreen_shares_permissions",
		"ugreen_shares_set_permissions",
		"ugreen_iscsi_lun_list",
		"ugreen_iscsi_lun_create",
		"ugreen_iscsi_lun_update",
		"ugreen_iscsi_lun_delete",
		"ugreen_iscsi_target_list",
		"ugreen_iscsi_target_create",
		"ugreen_iscsi_target_update",
		"ugreen_iscsi_target_delete",
		"ugreen_iscsi_target_enable",
		"ugreen_iscsi_target_connections",
		"ugreen_iscsi_group_list",
		"ugreen_iscsi_group_create",
		"ugreen_iscsi_group_update",
		"ugreen_iscsi_group_delete",
		"ugreen_iscsi_setting_get",
		"ugreen_iscsi_setting_set",
		"ugreen_iscsi_setting_port_check",
		"ugreen_network_interface_list",
		"ugreen_network_interface_get",
		"ugreen_network_interface_update",
		"ugreen_network_general_get",
		"ugreen_network_general_update",
		"ugreen_network_gateway_list",
		"ugreen_network_gateway_set",
		"ugreen_network_ipv6",
		"ugreen_snapshots_folders",
		"ugreen_snapshots_list",
		"ugreen_snapshots_create",
		"ugreen_snapshots_edit",
		"ugreen_snapshots_delete",
		"ugreen_snapshots_clone",
		"ugreen_downloads_list",
		"ugreen_downloads_status",
		"ugreen_downloads_add",
		"ugreen_downloads_remove",
		"ugreen_photos_timeline",
		"ugreen_photos_timeline_nodes",
		"ugreen_photos_browse",
		"ugreen_photos_tree",
		"ugreen_photos_picture",
		"ugreen_photos_albums",
		"ugreen_photos_album_get",
		"ugreen_photos_album_create",
		"ugreen_photos_album_rename",
		"ugreen_photos_album_delete",
		"ugreen_photos_album_pictures",
		"ugreen_photos_album_add",
		"ugreen_photos_folders",
		"ugreen_photos_folder_add",
		"ugreen_photos_folder_remove",
		"ugreen_photos_folder_default",
		"ugreen_photos_settings",
		"ugreen_photos_status",
		"ugreen_photos_reindex",
		"ugreen_photos_reindex_cancel",
		"ugreen_theater_libraries",
		"ugreen_theater_library",
		"ugreen_theater_library_create",
		"ugreen_theater_library_rename",
		"ugreen_theater_library_delete",
		"ugreen_theater_library_sort",
		"ugreen_theater_search",
		"ugreen_theater_scan",
		"ugreen_theater_scan_status",
		"ugreen_theater_users",
		"ugreen_theater_videos",
		"ugreen_theater_collections",
		"ugreen_theater_collection_create",
		"ugreen_theater_collection_rename",
		"ugreen_theater_collection_delete",
		"ugreen_theater_recent_played",
		"ugreen_theater_recent_updated",
		"ugreen_theater_preferences",
		"ugreen_theater_data_source",
		"ugreen_recycle_status",
		"ugreen_recycle_config",
		"ugreen_recycle_bins",
		"ugreen_recycle_files",
		"ugreen_recycle_restore",
		"ugreen_recycle_empty",
		"ugreen_recycle_delete",
		"ugreen_recycle_switch",
		"ugreen_recycle_plans",
		"ugreen_recycle_plan_choices",
		"ugreen_recycle_plan_add",
		"ugreen_recycle_plan_edit",
		"ugreen_recycle_plan_remove",
	}
	for _, name := range want {
		if !got[name] {
			t.Errorf("tool %q not registered; got %v", name, got)
		}
	}
	if len(res.Tools) != len(want) {
		t.Errorf("got %d tools, want %d: %v", len(res.Tools), len(want), got)
	}
}

// TestToolInvocation drives every tool through the MCP client against the
// mock, asserting the JSON text results.
func TestToolInvocation(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	if got := callTool(t, cs, "ugreen_auth_status"); got != `{"logged_in":true}` {
		t.Errorf("status = %q, want %q", got, `{"logged_in":true}`)
	}
	if got := callTool(t, cs, "ugreen_auth_heartbeat"); got != `{"ok":true}` {
		t.Errorf("heartbeat = %q, want %q", got, `{"ok":true}`)
	}
	// Login while already logged in must not issue a new session: re-login
	// does not invalidate the previous one, so it would accumulate
	// sessions on the NAS.
	if got := callTool(t, cs, "ugreen_auth_login"); got != `{"logged_in":true}` {
		t.Errorf("login = %q, want %q", got, `{"logged_in":true}`)
	}
	if got := s.LoginCount(); got != 1 {
		t.Errorf("LoginCount after no-op login = %d, want 1", got)
	}
	if got := callTool(t, cs, "ugreen_auth_logout"); got != `{"logged_in":false}` {
		t.Errorf("logout = %q, want %q", got, `{"logged_in":false}`)
	}
	if got := callTool(t, cs, "ugreen_auth_status"); got != `{"logged_in":false}` {
		t.Errorf("status after logout = %q, want %q", got, `{"logged_in":false}`)
	}
	if got := callTool(t, cs, "ugreen_auth_login"); got != `{"logged_in":true}` {
		t.Errorf("login = %q, want %q", got, `{"logged_in":true}`)
	}
	if got := callTool(t, cs, "ugreen_auth_status"); got != `{"logged_in":true}` {
		t.Errorf("status after login = %q, want %q", got, `{"logged_in":true}`)
	}
	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount after re-login = %d, want 2", got)
	}
}

// TestConcurrentLogin verifies that concurrent ugreen_auth_login calls
// after a logout issue exactly one re-login: the check-then-act is
// serialized by the server's mutex, so the callers that lose the race see
// the fresh session and skip.
func TestConcurrentLogin(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))
	if got := callTool(t, cs, "ugreen_auth_logout"); got != `{"logged_in":false}` {
		t.Fatalf("logout = %q, want %q", got, `{"logged_in":false}`)
	}

	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "ugreen_auth_login"})
			if err != nil {
				t.Errorf("CallTool(ugreen_auth_login): %v", err)
				return
			}
			if res.IsError {
				t.Errorf("CallTool(ugreen_auth_login): unexpected tool error: %v", res.Content)
				return
			}
			if got := res.Content[0].(*mcp.TextContent).Text; got != `{"logged_in":true}` {
				t.Errorf("login = %q, want %q", got, `{"logged_in":true}`)
			}
		}()
	}
	wg.Wait()

	if got := s.LoginCount(); got != 2 {
		t.Errorf("LoginCount after concurrent logins = %d, want 2", got)
	}
}

// TestSystemTools drives the system tools through the MCP client against
// the mock, asserting the JSON text results carry the captured shapes
// (issue #12).
func TestSystemTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_system_info: the machine identity and hardware.
	info := callToolJSON(t, cs, "ugreen_system_info")
	common, ok := info["common"].(map[string]any)
	if !ok {
		t.Fatalf("system_info missing common: %v", info)
	}
	if common["model"] != "DXP4800 Plus" || common["serial"] != "0123456789ABCDEF" {
		t.Errorf("common = %v, want model and serial", common)
	}
	if common["system_version"] != "1.17.0.0095" {
		t.Errorf("system_version = %v, want 1.17.0.0095", common["system_version"])
	}

	// ugreen_system_firmware: the version check merged with the update
	// state.
	fw := callToolJSON(t, cs, "ugreen_system_firmware")
	if fw["current_version"] != "1.17.0.0095" || fw["update_available"] != true {
		t.Errorf("firmware = %v, want current_version and update_available", fw)
	}
	if fw["publish_version"] != "1.19.1.0126" {
		t.Errorf("publish_version = %v, want 1.19.1.0126", fw["publish_version"])
	}
	status, ok := fw["status"].(map[string]any)
	if !ok {
		t.Fatalf("firmware missing status: %v", fw)
	}
	if status["running"] != false {
		t.Errorf("status.running = %v, want false", status["running"])
	}

	// No update available: publish_version must be omitted, not reported
	// as a fabricated "0.0.0.0000".
	s.SetFirmwareVersion(117000095, 0, false)
	fw = callToolJSON(t, cs, "ugreen_system_firmware")
	if fw["update_available"] != false {
		t.Errorf("update_available = %v, want false", fw["update_available"])
	}
	if _, has := fw["publish_version"]; has {
		t.Errorf("publish_version = %v, want omitted when no update is available", fw["publish_version"])
	}

	// ugreen_system_stats: the live readings overview.
	stats := callToolJSON(t, cs, "ugreen_system_stats")
	overview, ok := stats["overview"].(map[string]any)
	if !ok {
		t.Fatalf("system_stats missing overview: %v", stats)
	}
	cpu, ok := overview["cpu"].([]any)
	if !ok || len(cpu) != 1 {
		t.Fatalf("overview.cpu = %v, want one sample", overview["cpu"])
	}
	if cpu[0].(map[string]any)["used_percent"] != 9.68 {
		t.Errorf("cpu sample = %v, want used_percent 9.68", cpu[0])
	}
}

// callToolJSON invokes a tool and parses its text content as JSON.
func callToolJSON(t *testing.T, cs *mcp.ClientSession, name string) map[string]any {
	t.Helper()
	text := callTool(t, cs, name)
	var got map[string]any
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("CallTool(%s): result is not JSON: %v (%q)", name, err, text)
	}
	return got
}

// callToolArgs invokes a tool with JSON arguments and returns its text
// content.
func callToolArgs(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("CallTool(%s): %v", name, err)
	}
	if res.IsError {
		t.Fatalf("CallTool(%s): unexpected tool error: %v", name, res.Content)
	}
	if len(res.Content) != 1 {
		t.Fatalf("CallTool(%s): got %d content blocks, want 1", name, len(res.Content))
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("CallTool(%s): content is %T, want *TextContent", name, res.Content[0])
	}
	return tc.Text
}

// callToolJSONArgs invokes a tool with JSON arguments and parses its text
// content as JSON.
func callToolJSONArgs(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	text := callToolArgs(t, cs, name, args)
	var got map[string]any
	if err := json.Unmarshal([]byte(text), &got); err != nil {
		t.Fatalf("CallTool(%s): result is not JSON: %v (%q)", name, err, text)
	}
	return got
}

// TestVolumeTools drives the volume tools through the MCP client against
// the mock, asserting the JSON text results (issue #17).
func TestVolumeTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_volumes_list: the default volume.
	list := callToolJSON(t, cs, "ugreen_volumes_list")
	vols, ok := list["result"].([]any)
	if !ok || len(vols) != 1 {
		t.Fatalf("volumes_list = %v, want one volume", list)
	}
	v := vols[0].(map[string]any)
	if v["name"] != "volume1" || v["filesystem"] != "ext4" || v["poolname"] != "pool1" {
		t.Errorf("volume = %v, want volume1/ext4/pool1", v)
	}

	// ugreen_volumes_create: creates a second volume. The filesystem is
	// omitted to pin the ext4 default (matching the CLI).
	var created map[string]any
	if err := json.Unmarshal([]byte(callToolArgs(t, cs, "ugreen_volumes_create", map[string]any{
		"pool": "pool1", "size": "17GB",
	})), &created); err != nil {
		t.Fatalf("volumes_create result is not JSON: %v", err)
	}
	if created["created"] != true {
		t.Errorf("volumes_create = %v, want created:true", created)
	}
	if got := s.VolumeCount(); got != 2 {
		t.Errorf("volume count = %d, want 2", got)
	}
	// The created volume must carry the defaulted filesystem.
	list = callToolJSON(t, cs, "ugreen_volumes_list")
	vols = list["result"].([]any)
	if len(vols) != 2 {
		t.Fatalf("volumes_list = %v, want two volumes", list)
	}
	if fs := vols[1].(map[string]any)["filesystem"]; fs != "ext4" {
		t.Errorf("created volume filesystem = %v, want ext4 (default)", fs)
	}

	// ugreen_volumes_usage: the space usage breakdown.
	var usage map[string]any
	if err := json.Unmarshal([]byte(callToolArgs(t, cs, "ugreen_volumes_usage", map[string]any{
		"pool": "pool1", "volume": "volume1",
	})), &usage); err != nil {
		t.Fatalf("volumes_usage result is not JSON: %v", err)
	}
	if usage["finished"] != true {
		t.Errorf("volumes_usage = %v, want finished:true", usage)
	}
	if usage["total"].(float64) <= 0 {
		t.Errorf("volumes_usage total = %v, want > 0", usage["total"])
	}

	// ugreen_volumes_delete: deletes the created volume; the tool takes no
	// password and the SDK seals the login password.
	var deleted map[string]any
	if err := json.Unmarshal([]byte(callToolArgs(t, cs, "ugreen_volumes_delete", map[string]any{
		"device": "/dev/mapper/ug_A5AB5F_1765636904_pool1-volume2",
	})), &deleted); err != nil {
		t.Fatalf("volumes_delete result is not JSON: %v", err)
	}
	if deleted["deleted"] != true {
		t.Errorf("volumes_delete = %v, want deleted:true", deleted)
	}
	if got := s.VolumeCount(); got != 1 {
		t.Errorf("volume count = %d, want 1", got)
	}
}

// TestFileTools drives the file tools through the MCP client against the
// mock, asserting the JSON text results (issue #16). The move and copy
// tools wait on the async task, so the task is completed from a goroutine
// once the mock has created it.
func TestFileTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_files_list: the default file tree.
	list := callToolJSONArgs(t, cs, "ugreen_files_list", map[string]any{"path": "/volume1/ugtest16"})
	entries, ok := list["entries"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("files_list = %v, want one entry", list)
	}
	e := entries[0].(map[string]any)
	if e["name"] != "hello.txt" || e["file_type"] != float64(0) {
		t.Errorf("entry = %v, want hello.txt (file)", e)
	}

	// ugreen_files_create: creates a folder.
	created := callToolJSONArgs(t, cs, "ugreen_files_create", map[string]any{
		"path": "/volume1/ugtest16/newdir",
	})
	if created["name"] != "newdir" || created["file_type"] != float64(1) {
		t.Errorf("files_create = %v, want the newdir folder", created)
	}

	// ugreen_files_rename: renames hello.txt.
	renamed := callToolJSONArgs(t, cs, "ugreen_files_rename", map[string]any{
		"path": "/volume1/ugtest16/hello.txt", "name": "renamed.txt",
	})
	if renamed["name"] != "renamed.txt" {
		t.Errorf("files_rename = %v, want renamed.txt", renamed)
	}

	// ugreen_files_upload: uploads a file (base64 contents).
	uploaded := callToolJSONArgs(t, cs, "ugreen_files_upload", map[string]any{
		"dir": "/volume1/ugtest16", "name": "upload-test.txt",
		"data": base64.StdEncoding.EncodeToString([]byte("ugreen-go upload test\n")),
	})
	if uploaded["uploaded"] != true || uploaded["size"] != float64(22) {
		t.Errorf("files_upload = %v, want uploaded:true size 22", uploaded)
	}

	// ugreen_files_download: downloads the uploaded file.
	downloaded := callToolJSONArgs(t, cs, "ugreen_files_download", map[string]any{
		"path": "/volume1/ugtest16/upload-test.txt",
	})
	got, err := base64.StdEncoding.DecodeString(downloaded["data"].(string))
	if err != nil {
		t.Fatalf("files_download data is not base64: %v", err)
	}
	if string(got) != "ugreen-go upload test\n" {
		t.Errorf("files_download data = %q, want the uploaded bytes", got)
	}

	// ugreen_files_move: moves renamed.txt into sub1, waiting for the
	// task.
	go completeLastTask(s)
	moved := callToolJSONArgs(t, cs, "ugreen_files_move", map[string]any{
		"src": []string{"/volume1/ugtest16/renamed.txt"}, "dst": "/volume1/ugtest16/sub1",
	})
	if moved["moved"] != true {
		t.Errorf("files_move = %v, want moved:true", moved)
	}
	exists, err := s.PathExists("/volume1/ugtest16/sub1/renamed.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("renamed.txt not at the destination after the move")
	}

	// ugreen_files_copy: copies the moved file back, waiting for the
	// task.
	go completeLastTask(s)
	copied := callToolJSONArgs(t, cs, "ugreen_files_copy", map[string]any{
		"src": []string{"/volume1/ugtest16/sub1/renamed.txt"}, "dst": "/volume1/ugtest16",
	})
	if copied["copied"] != true {
		t.Errorf("files_copy = %v, want copied:true", copied)
	}
	exists, err = s.PathExists("/volume1/ugtest16/renamed.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if !exists {
		t.Error("renamed.txt not at the copy destination")
	}

	// ugreen_files_delete: deletes the copied file.
	deleted := callToolJSONArgs(t, cs, "ugreen_files_delete", map[string]any{
		"paths": []string{"/volume1/ugtest16/renamed.txt"},
	})
	if deleted["deleted"] != true {
		t.Errorf("files_delete = %v, want deleted:true", deleted)
	}
	exists, err = s.PathExists("/volume1/ugtest16/renamed.txt")
	if err != nil {
		t.Fatalf("PathExists: %v", err)
	}
	if exists {
		t.Error("renamed.txt still present after delete")
	}
}

// TestAppsTools drives the apps tools through the MCP client against the
// mock: list, install (waiting for the task), start, stop, status, and
// uninstall (waiting for the task).
func TestAppsTools(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))

	// ugreen_apps_list: the installed view by default.
	list := callToolJSON(t, cs, "ugreen_apps_list")
	var apps []struct {
		AppID   string `json:"appId"`
		Install int    `json:"install"`
	}
	if err := json.Unmarshal([]byte(mustJSON(t, list["result"])), &apps); err != nil {
		t.Fatalf("apps_list result: %v", err)
	}
	if len(apps) != 3 {
		t.Fatalf("apps_list = %d apps, want 3 installed", len(apps))
	}
	for _, a := range apps {
		if a.Install != 1 {
			t.Errorf("%s: install = %d, want 1", a.AppID, a.Install)
		}
	}

	// ugreen_apps_list with all: the full catalog.
	all := callToolJSONArgs(t, cs, "ugreen_apps_list", map[string]any{"all": true})
	if err := json.Unmarshal([]byte(mustJSON(t, all["result"])), &apps); err != nil {
		t.Fatalf("apps_list all result: %v", err)
	}
	if len(apps) != 5 {
		t.Fatalf("apps_list all = %d apps, want 5", len(apps))
	}

	// ugreen_apps_install: installs TextEdit, waiting for the task.
	go completeLastAppTask(s)
	installed := callToolJSONArgs(t, cs, "ugreen_apps_install", map[string]any{
		"appId": "com.ugreen.editor", "volume": "/volume1",
	})
	if installed["installed"] != true {
		t.Errorf("apps_install = %v, want installed:true", installed)
	}
	if !s.AppInstalled("com.ugreen.editor") {
		t.Error("editor not installed after apps_install")
	}

	// ugreen_apps_start / ugreen_apps_stop.
	stopped := callToolJSONArgs(t, cs, "ugreen_apps_stop", map[string]any{"appId": "com.ugreen.editor"})
	if stopped["stopped"] != true {
		t.Errorf("apps_stop = %v, want stopped:true", stopped)
	}
	if s.AppRunning("com.ugreen.editor") {
		t.Error("editor still running after apps_stop")
	}
	started := callToolJSONArgs(t, cs, "ugreen_apps_start", map[string]any{"appId": "com.ugreen.editor"})
	if started["started"] != true {
		t.Errorf("apps_start = %v, want started:true", started)
	}
	if !s.AppRunning("com.ugreen.editor") {
		t.Error("editor not running after apps_start")
	}

	// ugreen_apps_status.
	status := callToolJSONArgs(t, cs, "ugreen_apps_status", map[string]any{
		"appIds": []string{"com.ugreen.editor"},
	})
	var statuses map[string]struct {
		IsInstalled bool `json:"is_installed"`
		IsRunning   bool `json:"is_running"`
	}
	if err := json.Unmarshal([]byte(mustJSON(t, status["statuses"])), &statuses); err != nil {
		t.Fatalf("apps_status statuses: %v", err)
	}
	ed, ok := statuses["com.ugreen.editor"]
	if !ok {
		t.Fatal("com.ugreen.editor missing from apps_status")
	}
	if !ed.IsInstalled || !ed.IsRunning {
		t.Errorf("editor status = %+v, want installed+running", ed)
	}

	// ugreen_apps_uninstall: uninstalls TextEdit, waiting for the task.
	go completeLastAppTask(s)
	uninstalled := callToolJSONArgs(t, cs, "ugreen_apps_uninstall", map[string]any{"appId": "com.ugreen.editor"})
	if uninstalled["uninstalled"] != true {
		t.Errorf("apps_uninstall = %v, want uninstalled:true", uninstalled)
	}
	if s.AppInstalled("com.ugreen.editor") {
		t.Error("editor still installed after apps_uninstall")
	}
}

// mustJSON re-encodes a decoded JSON value as a string, for unmarshalling
// into a typed struct.
func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}

// completeLastAppTask waits for an app tool's Wait to poll
// /v1/app/states before completing the running task. The task's terminal
// detection requires the workflow entry to be observed, so completing it
// before the first poll would leave Wait waiting.
func completeLastAppTask(s *mockugos.Server) {
	base := s.AppStatesCount()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if s.AppStatesCount() > base {
			if id := s.LastTaskID(); id != "" {
				if t := s.Task(id); t != nil && t.IsRunning() {
					t.Complete(map[string]any{"done": true})
					return
				}
			}
		}
		time.Sleep(time.Millisecond)
	}
}

// completeLastTask waits for the mock to create a task that is still
// running (a file move or copy) and completes it, so a tool's Wait
// returns. The move/copy effect applies when the task completes, mirroring
// the real NAS. It completes the running task, not merely the last-created
// one: consecutive operations (move then copy) create several tasks, and
// the earlier ones are already terminal.
func completeLastTask(s *mockugos.Server) {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if id := s.LastTaskID(); id != "" {
			if t := s.Task(id); t != nil && t.IsRunning() {
				t.Complete(map[string]any{"done": true})
				return
			}
		}
		time.Sleep(time.Millisecond)
	}
}

// TestVolumeDeleteWrongPassword verifies that a wrong password surfaces
// as a tool error with the 1115 incorrect-password code.
func TestVolumeDeleteWrongPassword(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// Simulate a stale cached credential: the delete seals the stored
	// password, which no longer matches the NAS.
	if err := c.RestoreSession(c.Session(), testUser, "wrong-password"); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	cs := connectClient(t, newHandler(c, testUser, testPassword, ""))
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "ugreen_volumes_delete",
		Arguments: map[string]any{
			"device": "/dev/mapper/ug_A5AB5F_1765636904_pool1-volume1",
		},
	})
	if err != nil {
		t.Fatalf("CallTool(ugreen_volumes_delete): %v", err)
	}
	if !res.IsError {
		t.Fatal("ugreen_volumes_delete with wrong password: want a tool error")
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "1115") {
		t.Errorf("error text = %q, want the 1115 incorrect-password code", text)
	}
	if got := s.VolumeCount(); got != 1 {
		t.Errorf("volume count = %d, want 1 (delete must not succeed)", got)
	}
}

// TestToolError verifies that a failed operation surfaces as a tool error
// (IsError) with the decorated UGOS error text.
func TestToolError(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)

	// The server holds the wrong password, so login fails with 1003.
	cs := connectClient(t, newHandler(c, testUser, "wrong", ""))
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "ugreen_auth_login"})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError {
		t.Fatalf("login with wrong password: got success %v, want tool error", res.Content)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "error 1003") || !strings.Contains(text, "bad credentials") {
		t.Errorf("error text = %q, want it to contain %q", text, "error 1003 (bad credentials)")
	}
}

// TestBearerToken verifies the optional endpoint auth: without a token
// configured every request passes; with a token, requests without it (or
// with a wrong one) are rejected with 401, and the full MCP flow works
// with the right token.
func TestBearerToken(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// No token configured: requests pass through.
	open := httptest.NewServer(newHandler(c, testUser, testPassword, ""))
	t.Cleanup(open.Close)
	if code := postInitialize(t, open.URL, ""); code != http.StatusOK {
		t.Errorf("no-token handler: status = %d, want 200", code)
	}

	// Token configured: missing or wrong token is rejected.
	secured := httptest.NewServer(newHandler(c, testUser, testPassword, "secret"))
	t.Cleanup(secured.Close)
	if code := postInitialize(t, secured.URL, ""); code != http.StatusUnauthorized {
		t.Errorf("missing token: status = %d, want 401", code)
	}
	if code := postInitialize(t, secured.URL, "Bearer wrong"); code != http.StatusUnauthorized {
		t.Errorf("wrong token: status = %d, want 401", code)
	}

	// The right token drives the full MCP flow.
	ts := httptest.NewServer(newHandler(c, testUser, testPassword, "secret"))
	t.Cleanup(ts.Close)
	cc := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1"}, nil)
	cs, err := cc.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   ts.URL,
		HTTPClient: &http.Client{Transport: &bearerTransport{token: "secret"}},
	}, nil)
	if err != nil {
		t.Fatalf("Connect with token: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	if got := callTool(t, cs, "ugreen_auth_status"); got != `{"logged_in":true}` {
		t.Errorf("status = %q, want %q", got, `{"logged_in":true}`)
	}
}

// bearerTransport injects an Authorization header into every request.
type bearerTransport struct {
	token string
}

func (b *bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(req)
}

// postInitialize sends a minimal initialize request and returns the
// response status.
func postInitialize(t *testing.T, url, authHeader string) int {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

// TestLoadConfig verifies environment parsing: defaults, overrides, and
// validation failures.
func TestLoadConfig(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	dir := t.TempDir()

	t.Run("defaults", func(t *testing.T) {
		cfg, err := loadConfig(env(map[string]string{
			"UGREEN_CONFIG_DIR": dir,
			"UGREEN_HOST":       "nas.local",
			"UGREEN_USER":       "admin",
			"UGREEN_PASSWORD":   "hunter2",
		}))
		if err != nil {
			t.Fatalf("loadConfig: %v", err)
		}
		if cfg.Addr != ":8080" {
			t.Errorf("Addr = %q, want %q", cfg.Addr, ":8080")
		}
		if cfg.Insecure {
			t.Error("Insecure = true, want false")
		}
		if cfg.Token != "" {
			t.Errorf("Token = %q, want empty", cfg.Token)
		}
	})

	t.Run("overrides", func(t *testing.T) {
		cfg, err := loadConfig(env(map[string]string{
			"UGREEN_CONFIG_DIR": dir,
			"UGREEN_HOST":       "nas.local",
			"UGREEN_USER":       "admin",
			"UGREEN_PASSWORD":   "hunter2",
			"UGREEN_INSECURE":   "true",
			"UGREEN_MCP_TOKEN":  "secret",
			"UGREEN_MCP_ADDR":   "127.0.0.1:9000",
		}))
		if err != nil {
			t.Fatalf("loadConfig: %v", err)
		}
		if !cfg.Insecure || cfg.Token != "secret" || cfg.Addr != "127.0.0.1:9000" {
			t.Errorf("overrides not applied: %+v", cfg)
		}
	})

	t.Run("missing required", func(t *testing.T) {
		_, err := loadConfig(env(map[string]string{
			"UGREEN_CONFIG_DIR": dir,
			"UGREEN_USER":       "admin",
		}))
		if err == nil {
			t.Fatal("loadConfig: want error for missing host/password")
		}
		if !strings.Contains(err.Error(), "UGREEN_HOST") || !strings.Contains(err.Error(), "UGREEN_PASSWORD") {
			t.Errorf("error = %q, want it to name the missing vars", err)
		}
	})

	t.Run("invalid insecure", func(t *testing.T) {
		_, err := loadConfig(env(map[string]string{
			"UGREEN_CONFIG_DIR": dir,
			"UGREEN_HOST":       "nas.local",
			"UGREEN_USER":       "admin",
			"UGREEN_PASSWORD":   "hunter2",
			"UGREEN_INSECURE":   "maybe",
		}))
		if err == nil {
			t.Fatal("loadConfig: want error for invalid UGREEN_INSECURE")
		}
	})
}

// TestLoadConfigFromAuthFile proves the MCP is not the odd one out: with
// no credential environment variables at all, it resolves the auth.json
// written by "ugreen auth login", logs in, and serves tools.
func TestLoadConfigFromAuthFile(t *testing.T) {
	s := mockugos.New(t)
	s.SetUser(testUser, testPassword)
	dir := t.TempDir()
	if err := credentials.SaveAuthFile(dir, &credentials.Auth{
		Host: s.URL(), Username: testUser, Password: testPassword, Insecure: true,
	}); err != nil {
		t.Fatalf("SaveAuthFile: %v", err)
	}
	cfg, err := loadConfig(func(k string) string {
		if k == "UGREEN_CONFIG_DIR" {
			return dir
		}
		return ""
	})
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Host != s.URL() || cfg.Username != testUser || cfg.Password != testPassword || !cfg.Insecure {
		t.Errorf("config = %+v, want credentials from auth.json", cfg)
	}
	opts, err := cfg.clientOptions()
	if err != nil {
		t.Fatalf("clientOptions: %v", err)
	}
	c, err := client.New(cfg.Host, opts...)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if _, err := c.Login(context.Background(), cfg.Username, cfg.Password); err != nil {
		t.Fatalf("Login: %v", err)
	}
	cs := connectClient(t, newHandler(c, cfg.Username, cfg.Password, cfg.Token))
	if got := callTool(t, cs, "ugreen_auth_heartbeat"); !strings.Contains(got, `"ok":true`) {
		t.Errorf("heartbeat = %q, want ok", got)
	}
}

func TestLoadConfigEnvOnlyWithoutConfigDir(t *testing.T) {
	t.Setenv("UGREEN_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	if _, err := credentials.DirFor(nil); err == nil {
		t.Skip("platform resolves a config directory without HOME")
	}
	cfg, err := loadConfig(func(k string) string {
		return map[string]string{
			"UGREEN_HOST":      "nas.local",
			"UGREEN_USER":      "admin",
			"UGREEN_PASSWORD":  "pass",
			"UGREEN_MCP_TOKEN": "env-token",
		}[k]
	})
	if err != nil {
		t.Fatalf("loadConfig with env-only credentials/token = %v, want no failure without a config dir", err)
	}
	if cfg.Host != "nas.local" || cfg.Username != "admin" || cfg.Password != "pass" || cfg.Token != "env-token" {
		t.Errorf("config = %+v, want the env values", cfg)
	}
	if len(cfg.Warnings) == 0 {
		t.Error("Warnings = nil, want a non-fatal config-dir warning")
	}
}

func TestLoadConfigSecretFiles(t *testing.T) {
	dir := t.TempDir()
	pwPath := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(pwPath, []byte("file-pass\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tokPath := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(tokPath, []byte("file-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(func(k string) string {
		return map[string]string{
			"UGREEN_CONFIG_DIR":     dir,
			"UGREEN_HOST":           "nas.local",
			"UGREEN_USER":           "admin",
			"UGREEN_PASSWORD_FILE":  pwPath,
			"UGREEN_MCP_TOKEN_FILE": tokPath,
		}[k]
	})
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Password != "file-pass" || cfg.Token != "file-token" {
		t.Errorf("config = %+v, want password and token from files", cfg)
	}
}

func TestLoadConfigTokenFile(t *testing.T) {
	dir := t.TempDir()
	if err := credentials.SaveTokenFile(dir, "written-token"); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadConfig(func(k string) string {
		return map[string]string{
			"UGREEN_CONFIG_DIR": dir,
			"UGREEN_HOST":       "nas.local",
			"UGREEN_USER":       "admin",
			"UGREEN_PASSWORD":   "pass",
		}[k]
	})
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if cfg.Token != "written-token" {
		t.Errorf("Token = %q, want written-token", cfg.Token)
	}
}

func TestUnauthenticatedWarning(t *testing.T) {
	tests := []struct {
		name  string
		addr  string
		token string
		warn  bool
	}{
		{"wildcard no token", ":8080", "", true},
		{"all interfaces no token", "0.0.0.0:8080", "", true},
		{"public IP no token", "192.168.1.10:8080", "", true},
		{"loopback no token", "127.0.0.1:8080", "", false},
		{"localhost no token", "localhost:8080", "", false},
		{"ipv6 loopback no token", "[::1]:8080", "", false},
		{"wildcard with token", ":8080", "secret", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := unauthenticatedWarning(tt.addr, tt.token)
			if (got != "") != tt.warn {
				t.Errorf("unauthenticatedWarning(%q, %q) = %q, want warning=%t", tt.addr, tt.token, got, tt.warn)
			}
		})
	}
}
