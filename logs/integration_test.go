//go:build integration

package logs_test

// Integration tests against a real NAS (issue #21), gated by the
// integration build tag and configured via env vars (docs/testing.md).
// Run manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	go test -tags=integration ./logs/
//
// The tests are read-only: they query the event and transfer logs, read
// the users-and-modules filter metadata, and export the log as CSV and
// HTML. Nothing is cleared, archived, or otherwise mutated.

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/logs"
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

// TestLogsIntegration queries the event log, the filter metadata, and the
// transfer log against the real NAS.
func TestLogsIntegration(t *testing.T) {
	c := integrationClient(t)
	ctx := context.Background()

	p, err := logs.Query(ctx, c, logs.WithSize(5))
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if p.CurPage != 1 {
		t.Errorf("cur_page = %d, want 1", p.CurPage)
	}
	if len(p.Entries()) > 5 {
		t.Errorf("len(entries) = %d, want at most the page size", len(p.Entries()))
	}
	if len(p.Entries()) > 0 {
		for _, e := range p.Entries() {
			if e.LogID == "" || e.Level == "" || e.Module == "" {
				t.Errorf("incomplete entry: %+v", e)
			}
		}
		// Ascending must not be newer than descending.
		asc, err := logs.Query(ctx, c, logs.WithSize(5), logs.WithAscending(true))
		if err != nil {
			t.Fatalf("Query ascending: %v", err)
		}
		if len(asc.Entries()) > 0 && asc.Entries()[0].CreateTime > p.Entries()[0].CreateTime {
			t.Errorf("ascending first entry %d is newer than descending first entry %d",
				asc.Entries()[0].CreateTime, p.Entries()[0].CreateTime)
		}
	}

	um, err := logs.UsersAndModules(ctx, c, false)
	if err != nil {
		t.Fatalf("UsersAndModules: %v", err)
	}
	if len(um.Modules) == 0 {
		t.Error("event modules empty")
	}
	// Query with the first reported module: every entry must match it.
	if len(um.Modules) > 0 {
		module := um.Modules[0]
		filtered, err := logs.Query(ctx, c, logs.WithModules(module), logs.WithSize(5))
		if err != nil {
			t.Fatalf("Query module %q: %v", module, err)
		}
		for _, e := range filtered.Entries() {
			if e.Module != module {
				t.Errorf("module filter %q returned %q", module, e.Module)
			}
		}
	}

	// The transfer log answers too, even when it is empty; its module list
	// may legitimately be empty on a NAS with no transfers configured.
	if _, err := logs.Query(ctx, c, logs.WithTransferLog(true), logs.WithSize(5)); err != nil {
		t.Fatalf("Query transfer: %v", err)
	}
	if _, err := logs.UsersAndModules(ctx, c, true); err != nil {
		t.Fatalf("UsersAndModules transfer: %v", err)
	}
}

// TestLogsExportIntegration exports the event log as CSV and HTML.
func TestLogsExportIntegration(t *testing.T) {
	c := integrationClient(t)
	ctx := context.Background()

	csvData, err := logs.Export(ctx, c)
	if err != nil {
		t.Fatalf("Export CSV: %v", err)
	}
	if !bytes.HasPrefix(csvData, []byte("\xef\xbb\xbf")) {
		t.Errorf("CSV export does not start with a byte order mark: %q", csvData[:min(len(csvData), 16)])
	}
	if len(csvData) <= 3 {
		t.Error("CSV export is empty")
	}

	htmlData, err := logs.Export(ctx, c, logs.WithExportFormat(logs.ExportHTML))
	if err != nil {
		t.Fatalf("Export HTML: %v", err)
	}
	if !strings.Contains(strings.ToLower(string(htmlData)), "<html") {
		t.Errorf("HTML export does not look like HTML:\n%.200s", htmlData)
	}
}
