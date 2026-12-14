//go:build integration

package syncbackup_test

// Integration tests against a real NAS (issue #26), gated by the
// integration build tag and configured via env vars (docs/testing.md).
// Run manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	go test -tags=integration ./syncbackup/
//
// The tests are read-only: they read the Sync & Backup app's settings,
// warnings, connections, tasks, storage pools, logs, and Syncthing device
// settings. Task control (start/stop/delete) is not exercised here — it
// mutates a real backup schedule — but is covered by the unit tests
// against the mock (syncbackup_test.go).

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/syncbackup"
)

// integrationClient returns a logged-in client for the env-configured NAS,
// or skips the test when the env vars are absent.
func integrationClient(t *testing.T) *client.Client {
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

func TestSyncBackupIntegration(t *testing.T) {
	c := integrationClient(t)
	ctx := context.Background()

	g, err := syncbackup.GetGeneral(ctx, c)
	if err != nil {
		t.Fatalf("GetGeneral: %v", err)
	}
	if g.DBMigrationPath == "" {
		t.Error("db_migration_path empty")
	}

	warnings, err := syncbackup.GetWarnings(ctx, c)
	if err != nil {
		t.Fatalf("GetWarnings: %v", err)
	}
	if warnings.LogLevel < 0 {
		t.Errorf("log_level = %d", warnings.LogLevel)
	}

	if _, err := syncbackup.ListConnections(ctx, c); err != nil {
		t.Fatalf("ListConnections: %v", err)
	}

	page, err := syncbackup.ListTasks(ctx, c, syncbackup.WithPage(1), syncbackup.WithSize(10))
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	if page.AllCount < len(page.List) {
		t.Errorf("all_count = %d, list = %d", page.AllCount, len(page.List))
	}

	// A configured task exposes a detail record; probe the first one when
	// the NAS has tasks, and the name check both ways.
	unique := fmt.Sprintf("tf-syncbackup-%d", time.Now().UnixNano())
	exists, err := syncbackup.TaskNameExists(ctx, c, unique)
	if err != nil {
		t.Fatalf("TaskNameExists: %v", err)
	}
	if exists {
		t.Errorf("fresh name %q reported as taken", unique)
	}
	if len(page.List) > 0 {
		id := page.List[0].ID
		if id == 0 {
			id = page.List[0].TaskID
		}
		if id > 0 {
			if _, err := syncbackup.GetTaskDetail(ctx, c, id); err != nil {
				t.Fatalf("GetTaskDetail(%d): %v", id, err)
			}
			exists, err = syncbackup.TaskNameExists(ctx, c, page.List[0].Name)
			if err != nil {
				t.Fatalf("TaskNameExists(existing): %v", err)
			}
			if !exists {
				t.Errorf("existing name %q reported as free", page.List[0].Name)
			}
		}
	}

	pools, err := syncbackup.StoragePools(ctx, c)
	if err != nil {
		t.Fatalf("StoragePools: %v", err)
	}
	if len(pools) == 0 {
		t.Error("no storage pools reported")
	}

	if _, err := syncbackup.TaskLogSummary(ctx, c); err != nil {
		t.Fatalf("TaskLogSummary: %v", err)
	}
	if _, err := syncbackup.TaskLogs(ctx, c); err != nil {
		t.Fatalf("TaskLogs: %v", err)
	}
	if _, err := syncbackup.TransferLogs(ctx, c); err != nil {
		t.Fatalf("TransferLogs: %v", err)
	}
	if _, err := syncbackup.OperationLogs(ctx, c); err != nil {
		t.Fatalf("OperationLogs: %v", err)
	}

	sn, err := syncbackup.DeviceSN(ctx, c)
	if err != nil {
		t.Fatalf("DeviceSN: %v", err)
	}
	if sn == "" {
		t.Error("device sn empty")
	}
	key, err := syncbackup.APIKey(ctx, c)
	if err != nil {
		t.Fatalf("APIKey: %v", err)
	}
	if key == "" {
		t.Error("api key empty")
	}
	relay, err := syncbackup.GetRelayConfig(ctx, c)
	if err != nil {
		t.Fatalf("GetRelayConfig: %v", err)
	}
	if relay.Tips == "" {
		t.Error("relay tips empty")
	}
}
