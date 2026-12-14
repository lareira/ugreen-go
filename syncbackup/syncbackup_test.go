package syncbackup_test

// Sync & Backup domain tests (issue #26), run against the mock UGOS server
// — the single test seam of the SDK (docs/testing.md). They assert the
// decoded shapes of the captured Sync & Backup endpoints, the paginated
// requests, the task control operations, and the validation/error paths.

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/syncbackup"
	"github.com/lareira/ugreen-go/validate"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

// newTestClient builds a client pointed at the mock.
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

func TestGetGeneral(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	g, err := syncbackup.GetGeneral(context.Background(), c)
	if err != nil {
		t.Fatalf("GetGeneral: %v", err)
	}
	if g.DBMigrationPath != "/volume1/@appstore/com.ugreen.syncbackup/db" {
		t.Errorf("db_migration_path = %q", g.DBMigrationPath)
	}
	if g.IsAdmin {
		t.Error("is_admin = true, want false")
	}
	if g.VersionEnable != 0 {
		t.Errorf("version_enable = %d, want 0", g.VersionEnable)
	}
}

func TestGetWarnings(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	w, err := syncbackup.GetWarnings(context.Background(), c)
	if err != nil {
		t.Fatalf("GetWarnings: %v", err)
	}
	if w.LogLevel != 1 {
		t.Errorf("log_level = %d, want 1", w.LogLevel)
	}
	if len(w.List) != 0 {
		t.Errorf("len(list) = %d, want 0", len(w.List))
	}
}

func TestListConnections(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	conns, err := syncbackup.ListConnections(context.Background(), c)
	if err != nil {
		t.Fatalf("ListConnections: %v", err)
	}
	if len(conns) != 1 {
		t.Fatalf("len(connections) = %d, want 1", len(conns))
	}
	got := conns[0]
	if got.ConnectID != 1 || got.Name != "tf-rsync" || got.Protocol != "rsync" {
		t.Errorf("connection = %+v", got)
	}
	if got.IP != "192.0.2.10" || got.DeviceType != "nas" || got.APIVersion != "v1" {
		t.Errorf("connection = %+v", got)
	}
}

func TestListTasksPagination(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	page, err := syncbackup.ListTasks(ctx, c)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if page.AllCount != 1 || len(page.List) != 1 {
		t.Fatalf("tasks = %+v, want one task", page)
	}
	q := s.LastSyncBackupQuery("web/syncbackup/task/list")
	if got := q.Get("page"); got != "1" {
		t.Errorf("page = %q, want 1", got)
	}
	if got := q.Get("size"); got != "100" {
		t.Errorf("size = %q, want 100", got)
	}
	if got := page.List[0]; got.ID != 1 || got.Name != "tf-syncbackup-demo" || got.TaskType != "sync" {
		t.Errorf("task = %+v", got)
	}
	if got := page.List[0].LocalPaths; len(got) != 1 || got[0] != "/volume1/ugtest16/src" {
		t.Errorf("local_paths = %v", got)
	}

	if _, err := syncbackup.ListTasks(ctx, c, syncbackup.WithPage(2), syncbackup.WithSize(5)); err != nil {
		t.Fatalf("ListTasks page 2: %v", err)
	}
	q = s.LastSyncBackupQuery("web/syncbackup/task/list")
	if q.Get("page") != "2" || q.Get("size") != "5" {
		t.Errorf("page/size = %q/%q, want 2/5", q.Get("page"), q.Get("size"))
	}
}

func TestGetTaskDetail(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	d, err := syncbackup.GetTaskDetail(context.Background(), c, 1)
	if err != nil {
		t.Fatalf("GetTaskDetail: %v", err)
	}
	if d.TaskID != 1 || d.TaskName != "tf-syncbackup-demo" {
		t.Errorf("detail = %+v", d)
	}
	if d.Progress != 100 || d.Completed != 12 {
		t.Errorf("progress/completed = %v/%d, want 100/12", d.Progress, d.Completed)
	}
	if got := s.LastSyncBackupQuery("web/sync/task/detail").Get("task_id"); got != "1" {
		t.Errorf("task_id = %q, want 1", got)
	}
}

func TestTaskControl(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	if err := syncbackup.StartTask(ctx, c, 1); err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	if got := s.SyncBackupCount("web/syncbackup/task/action/start"); got != 1 {
		t.Errorf("start count = %d, want 1", got)
	}
	task, ok := s.SyncBackupTask(1)
	if !ok || task["status"] != 1 {
		t.Errorf("task after start = %+v, want status 1", task)
	}

	if err := syncbackup.StopTask(ctx, c, 1); err != nil {
		t.Fatalf("StopTask: %v", err)
	}
	task, _ = s.SyncBackupTask(1)
	if task["status"] != 0 {
		t.Errorf("task after stop = %+v, want status 0", task)
	}

	if err := syncbackup.DeleteTask(ctx, c, 1); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}
	if got := s.LastSyncBackupQuery("web/syncbackup/task/delete").Get("id"); got != "1" {
		t.Errorf("delete id = %q, want 1", got)
	}
	if _, ok := s.SyncBackupTask(1); ok {
		t.Error("task 1 still exists after delete")
	}

	// A second delete is a not-found error from the NAS.
	err := syncbackup.DeleteTask(ctx, c, 1)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != 20240 {
		t.Fatalf("second delete error = %v, want ugos error 20240", err)
	}
}

func TestTaskNameExists(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	exists, err := syncbackup.TaskNameExists(ctx, c, "tf-syncbackup-demo")
	if err != nil {
		t.Fatalf("TaskNameExists: %v", err)
	}
	if !exists {
		t.Error("existing task name reported as free")
	}
	exists, err = syncbackup.TaskNameExists(ctx, c, "tf-free-name")
	if err != nil {
		t.Fatalf("TaskNameExists free: %v", err)
	}
	if exists {
		t.Error("free task name reported as taken")
	}
	if _, err := syncbackup.TaskNameExists(ctx, c, "  "); err == nil {
		t.Error("empty name accepted")
	} else {
		var verr *validate.Error
		if !errors.As(err, &verr) {
			t.Errorf("error = %T, want *validate.Error", err)
		}
	}
}

func TestCheckTaskPaths(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	bad, err := syncbackup.CheckTaskPaths(ctx, c, []string{"/volume1/ugtest16/src"})
	if err != nil {
		t.Fatalf("CheckTaskPaths: %v", err)
	}
	if len(bad) != 0 {
		t.Errorf("bad paths = %v, want none", bad)
	}
	var body struct {
		ConnectID int      `json:"connect_id"`
		Perm      int      `json:"perm"`
		Paths     []string `json:"paths"`
	}
	if err := json.Unmarshal([]byte(s.LastSyncBackupBody("web/syncbackup/task/path/check")), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Perm != syncbackup.PathPermissionRead || len(body.Paths) != 1 {
		t.Errorf("body = %+v", body)
	}
	if _, err := syncbackup.CheckTaskPaths(ctx, c, nil); err == nil {
		t.Error("empty paths accepted")
	}
}

func TestStoragePools(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	pools, err := syncbackup.StoragePools(context.Background(), c)
	if err != nil {
		t.Fatalf("StoragePools: %v", err)
	}
	if len(pools) != 1 || pools[0].Name != "pool1" {
		t.Fatalf("pools = %+v", pools)
	}
	if len(pools[0].Volumes) != 1 || pools[0].Volumes[0].Name != "volume1" {
		t.Errorf("volumes = %+v", pools[0].Volumes)
	}
}

func TestLogs(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	summary, err := syncbackup.TaskLogSummary(ctx, c)
	if err != nil {
		t.Fatalf("TaskLogSummary: %v", err)
	}
	if summary.TransferringCount != 0 {
		t.Errorf("transferringCount = %d, want 0", summary.TransferringCount)
	}

	tasks, err := syncbackup.TaskLogs(ctx, c)
	if err != nil {
		t.Fatalf("TaskLogs: %v", err)
	}
	if tasks.AllCount != 1 || len(tasks.List) != 1 || tasks.List[0].Value != "1" {
		t.Errorf("task logs = %+v", tasks)
	}

	transfers, err := syncbackup.TransferLogs(ctx, c, syncbackup.WithPage(1), syncbackup.WithSize(10))
	if err != nil {
		t.Fatalf("TransferLogs: %v", err)
	}
	if transfers.AllCount != 0 || transfers.TransferringCount != 0 {
		t.Errorf("transfer logs = %+v", transfers)
	}

	ops, err := syncbackup.OperationLogs(ctx, c)
	if err != nil {
		t.Fatalf("OperationLogs: %v", err)
	}
	if ops.AllCount != 0 {
		t.Errorf("operation logs = %+v", ops)
	}
}

func TestDeviceSettings(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	sn, err := syncbackup.DeviceSN(ctx, c)
	if err != nil {
		t.Fatalf("DeviceSN: %v", err)
	}
	if sn != "EC752JJ36253CF6C" {
		t.Errorf("sn = %q", sn)
	}

	key, err := syncbackup.APIKey(ctx, c)
	if err != nil {
		t.Fatalf("APIKey: %v", err)
	}
	if key != "test-syncthing-api-key" {
		t.Errorf("api key = %q", key)
	}

	relay, err := syncbackup.GetRelayConfig(ctx, c)
	if err != nil {
		t.Fatalf("GetRelayConfig: %v", err)
	}
	if relay.Server != "relay.example" || relay.Tips == "" {
		t.Errorf("relay = %+v", relay)
	}
}

func TestTaskValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	checks := []struct {
		name string
		call func() error
	}{
		{"GetTaskDetail", func() error { _, err := syncbackup.GetTaskDetail(ctx, c, 0); return err }},
		{"StartTask", func() error { return syncbackup.StartTask(ctx, c, 0) }},
		{"StopTask", func() error { return syncbackup.StopTask(ctx, c, -1) }},
		{"DeleteTask", func() error { return syncbackup.DeleteTask(ctx, c, 0) }},
	}
	for _, ck := range checks {
		err := ck.call()
		var verr *validate.Error
		if !errors.As(err, &verr) {
			t.Errorf("%s: error = %v, want *validate.Error", ck.name, err)
		}
	}
}

func TestSyncBackupErrorSurface(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetSyncBackupError("web/syncbackup/task/list", 9999, "Operation failed")

	_, err := syncbackup.ListTasks(context.Background(), c)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("error = %v, want *client.Error", err)
	}
	if ugosErr.Code != 9999 || ugosErr.Msg != "Operation failed" {
		t.Errorf("error = %+v", ugosErr)
	}
}

func TestCreateTask(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	id, err := syncbackup.CreateTask(ctx, c, syncbackup.TaskRequest{
		TaskName:       "tf-new-task",
		Protocol:       "rsync",
		ConnectID:      1,
		LocalPaths:     []string{"/volume1/ugtest16/src"},
		RemotePaths:    []string{"/volume1/ugtest16/dst"},
		FileBackupType: 1,
		SyncMode:       "increment",
	})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if id != 2 {
		t.Errorf("task id = %d, want 2", id)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(s.LastSyncBackupBody("web/syncbackup/task/create")), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["task_name"] != "tf-new-task" || body["connect_id"] != float64(1) || body["sync_mode"] != "increment" {
		t.Errorf("create body = %v", body)
	}
	page, err := syncbackup.ListTasks(ctx, c)
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if page.AllCount != 2 {
		t.Errorf("all_count = %d, want 2", page.AllCount)
	}
	if _, ok := s.SyncBackupTask(2); !ok {
		t.Error("created task 2 missing")
	}
}

func TestCreateTaskRequiresConnection(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := syncbackup.CreateTask(context.Background(), c, syncbackup.TaskRequest{
		TaskName:    "tf-new-task",
		LocalPaths:  []string{"/volume1/ugtest16/src"},
		RemotePaths: []string{"/volume1/ugtest16/dst"},
	})
	var verr *validate.Error
	if !errors.As(err, &verr) {
		t.Fatalf("error = %v, want *validate.Error", err)
	}
	if got := s.SyncBackupCount("web/syncbackup/task/create"); got != 0 {
		t.Errorf("create count = %d, want 0 (validated before send)", got)
	}
}

func TestCreateTaskValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	checks := []syncbackup.TaskRequest{
		{LocalPaths: []string{"/a"}, RemotePaths: []string{"/b"}, ConnectID: 1},
		{TaskName: "x", RemotePaths: []string{"/b"}, ConnectID: 1},
		{TaskName: "x", LocalPaths: []string{"/a"}, ConnectID: 1},
		{TaskName: "x", LocalPaths: []string{"  "}, RemotePaths: []string{"/b"}, ConnectID: 1},
	}
	for i, req := range checks {
		if _, err := syncbackup.CreateTask(ctx, c, req); err == nil {
			t.Errorf("case %d: invalid request accepted", i)
		} else {
			var verr *validate.Error
			if !errors.As(err, &verr) {
				t.Errorf("case %d: error = %T, want *validate.Error", i, err)
			}
		}
	}
}

func TestUpdateTask(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	current, err := syncbackup.FindTask(context.Background(), c, 1)
	if err != nil || current == nil {
		t.Fatalf("FindTask: %v (task %v)", err, current)
	}
	req := syncbackup.TaskRequestFromTask(*current)
	req.TaskName = "tf-renamed"
	if err := syncbackup.UpdateTask(context.Background(), c, 1, req); err != nil {
		t.Fatalf("UpdateTask: %v", err)
	}
	task, ok := s.SyncBackupTask(1)
	if !ok || task["task_name"] != "tf-renamed" {
		t.Errorf("task after update = %+v", task)
	}
	if task["task_type"] != "sync" {
		t.Errorf("task_type = %v, want sync preserved by TaskRequestFromTask", task["task_type"])
	}
	if _, ok := task["is_schedule"]; !ok {
		t.Error("is_schedule dropped by the read-modify-write update")
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(s.LastSyncBackupBody("web/syncbackup/task/update")), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["id"] != float64(1) {
		t.Errorf("update body id = %v, want 1", body["id"])
	}
	if err := syncbackup.UpdateTask(context.Background(), c, 0, syncbackup.TaskRequest{
		TaskName: "x", ConnectID: 1, LocalPaths: []string{"/a"}, RemotePaths: []string{"/b"},
	}); err == nil {
		t.Error("UpdateTask with id 0 accepted")
	}
	// Update accepts a task whose stored connection id is 0; only create
	// requires a connection.
	if err := syncbackup.UpdateTask(context.Background(), c, 1, syncbackup.TaskRequest{
		TaskName: "tf-no-conn", LocalPaths: []string{"/a"}, RemotePaths: []string{"/b"},
	}); err != nil {
		t.Errorf("UpdateTask without connect id: %v", err)
	}
}

func TestCreateConnection(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := syncbackup.CreateConnection(context.Background(), c, "rsync", syncbackup.ConnectionRequest{
		Name: "tf-rsync-2",
		IP:   "192.0.2.11",
	}); err != nil {
		t.Fatalf("CreateConnection: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(s.LastSyncBackupBody("web/sync/rsync/connection/create")), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["connect_name"] != "tf-rsync-2" || body["protocol"] != "rsync" {
		t.Errorf("connection body = %v", body)
	}
	conns, err := syncbackup.ListConnections(context.Background(), c)
	if err != nil {
		t.Fatalf("ListConnections: %v", err)
	}
	if len(conns) != 2 {
		t.Errorf("len(connections) = %d, want 2", len(conns))
	}

	if err := syncbackup.CreateConnection(context.Background(), c, "", syncbackup.ConnectionRequest{Name: "x"}); err == nil {
		t.Error("empty protocol accepted")
	}
	if err := syncbackup.CreateConnection(context.Background(), c, "rsync", syncbackup.ConnectionRequest{}); err == nil {
		t.Error("empty name accepted")
	}
}

func TestCreateConnectionRejectsInvalidProtocol(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	for _, protocol := range []string{"rsync/../x", "rsync?x=1", "rsync#frag", "RSYNC"} {
		err := syncbackup.CreateConnection(context.Background(), c, protocol, syncbackup.ConnectionRequest{Name: "x"})
		var verr *validate.Error
		if !errors.As(err, &verr) {
			t.Errorf("protocol %q: error = %v, want *validate.Error", protocol, err)
		}
	}
}

func TestTaskRequestFromTask(t *testing.T) {
	got := syncbackup.TaskRequestFromTask(syncbackup.Task{
		ID:                  7,
		Name:                "tf-task",
		TaskType:            "backup",
		Protocol:            "rsync",
		ConnectID:           3,
		BackupLocalPaths:    []string{"/src"},
		BackupRemotePaths:   []string{"/dst"},
		FileBackupType:      2,
		SyncMode:            "mirror",
		StartBackupSchedule: true,
		IsSchedule:          2,
		IntervalType:        1,
		WeekList:            []int{1, 2},
		StartBackupPolicy:   true,
		SaveVersions:        5,
		LimitSize:           1024,
		BackupMode:          1,
		InsertExtBackup:     true,
	})
	want := syncbackup.TaskRequest{
		TaskName: "tf-task", TaskType: "backup", Protocol: "rsync", ConnectID: 3,
		LocalPaths: []string{"/src"}, RemotePaths: []string{"/dst"},
		FileBackupType: 2, SyncMode: "mirror", StartBackupSchedule: true,
		IsSchedule: 2, IntervalType: 1, WeekList: []int{1, 2}, StartBackupPolicy: true,
		SaveVersions: 5, LimitSize: 1024, BackupMode: 1, InsertExtBackup: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("TaskRequestFromTask = %+v, want %+v", got, want)
	}
}

func TestFindTaskPages(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	tasks := make([]map[string]any, 250)
	for i := range tasks {
		tasks[i] = map[string]any{"id": i + 1, "task_id": i + 1, "task_name": "task"}
	}
	s.SetSyncBackupTasks(tasks)

	got, err := syncbackup.FindTask(context.Background(), c, 250)
	if err != nil {
		t.Fatalf("FindTask: %v", err)
	}
	if got == nil || got.ID != 250 {
		t.Fatalf("FindTask(250) = %+v, want task 250", got)
	}
	missing, err := syncbackup.FindTask(context.Background(), c, 999)
	if err != nil {
		t.Fatalf("FindTask(999): %v", err)
	}
	if missing != nil {
		t.Errorf("FindTask(999) = %+v, want nil", missing)
	}
}
