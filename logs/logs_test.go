package logs_test

// Logs-domain tests (issue #21), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They assert the captured
// query parameters, filtering, pagination, the users-and-modules metadata,
// the CSV/HTML export, and the error paths.

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/logs"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

// newTestClient builds a client pointed at the mock, mirroring the CLI and
// MCP test setup.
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

// TestQueryDefaults pins the default query: page 1, size 20, newest first,
// the event log (no log_type), and visualizer false.
func TestQueryDefaults(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	p, err := logs.Query(context.Background(), c)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if p.Total != 5 || p.CurPage != 1 {
		t.Errorf("page = {total %d, cur_page %d}, want {5, 1}", p.Total, p.CurPage)
	}
	if len(p.LogList) != 5 {
		t.Fatalf("len(log_list) = %d, want 5", len(p.LogList))
	}
	// Newest first by default.
	if p.LogList[0].LogID != "log-5" {
		t.Errorf("first log_id = %q, want log-5 (newest)", p.LogList[0].LogID)
	}
	if p.LogList[4].LogID != "log-1" {
		t.Errorf("last log_id = %q, want log-1 (oldest)", p.LogList[4].LogID)
	}

	q := s.LastLogQuery()
	if got := q.Get("page"); got != "1" {
		t.Errorf("page = %q, want 1", got)
	}
	if got := q.Get("size"); got != "20" {
		t.Errorf("size = %q, want 20", got)
	}
	if got := q.Get("visualizer"); got != "false" {
		t.Errorf("visualizer = %q, want false", got)
	}
	if got := q.Get("order"); got != "down" {
		t.Errorf("order = %q, want down", got)
	}
	if got := q.Get("log_type"); got != "" {
		t.Errorf("log_type = %q, want absent for the event log", got)
	}
}

// TestQueryFilters pins the filter parameters and their OR semantics:
// repeated module / level / operator filters match any value, and the time
// range narrows the result.
func TestQueryFilters(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	p, err := logs.Query(context.Background(), c,
		logs.WithModules("login", "snapshot"),
		logs.WithLevels(logs.LevelInfo, logs.LevelCritical),
		logs.WithOperators("admin"),
		logs.WithTimeRange(1699999999, 1700000300),
		logs.WithAscending(true),
		logs.WithPage(1),
		logs.WithSize(10),
	)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	// login/info/admin (log-1) and snapshot/critical/admin (log-4); the
	// time range excludes nothing here, and ascending puts log-1 first.
	if p.Total != 2 || len(p.LogList) != 2 {
		t.Fatalf("total = %d, len = %d, want 2", p.Total, len(p.LogList))
	}
	if p.LogList[0].LogID != "log-1" || p.LogList[1].LogID != "log-4" {
		t.Errorf("entries = %v, want log-1 then log-4", []string{p.LogList[0].LogID, p.LogList[1].LogID})
	}

	q := s.LastLogQuery()
	if got := q["module"]; len(got) != 2 || got[0] != "login" || got[1] != "snapshot" {
		t.Errorf("module = %v, want [login snapshot]", got)
	}
	if got := q["level"]; len(got) != 2 || got[0] != "info" || got[1] != "critical" {
		t.Errorf("level = %v, want [info critical]", got)
	}
	if got := q["operator"]; len(got) != 1 || got[0] != "admin" {
		t.Errorf("operator = %v, want [admin]", got)
	}
	if got := q.Get("from_time"); got != "1699999999" {
		t.Errorf("from_time = %q, want 1699999999", got)
	}
	if got := q.Get("to_time"); got != "1700000300" {
		t.Errorf("to_time = %q, want 1700000300", got)
	}
	if got := q.Get("order"); got != "up" {
		t.Errorf("order = %q, want up", got)
	}
}

// TestQueryKeywordAndTime pins the keyword and time filters individually.
func TestQueryKeywordAndTime(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	p, err := logs.Query(context.Background(), c, logs.WithKeyword("volume"))
	if err != nil {
		t.Fatalf("Query keyword: %v", err)
	}
	if p.Total != 1 || len(p.LogList) != 1 || p.LogList[0].LogID != "log-2" {
		t.Errorf("keyword result = %+v, want only log-2", p)
	}
	if got := s.LastLogQuery().Get("keyword"); got != "volume" {
		t.Errorf("keyword = %q, want volume", got)
	}

	p, err = logs.Query(context.Background(), c, logs.WithTimeRange(1700000150, 1700000250))
	if err != nil {
		t.Fatalf("Query time range: %v", err)
	}
	if p.Total != 1 || len(p.LogList) != 1 || p.LogList[0].LogID != "log-3" {
		t.Errorf("time-range result = %+v, want only log-3", p)
	}
}

// TestQueryPagination pins the size parameter (the wire name is size, not
// page_size) and the page slicing.
func TestQueryPagination(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	p, err := logs.Query(context.Background(), c, logs.WithPage(2), logs.WithSize(2))
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if p.Total != 5 || p.CurPage != 2 || len(p.LogList) != 2 {
		t.Fatalf("page = {total %d, cur_page %d, len %d}, want {5, 2, 2}", p.Total, p.CurPage, len(p.LogList))
	}
	// Default order is newest first: log-5, log-4 | log-3, log-2 | log-1.
	if p.LogList[0].LogID != "log-3" || p.LogList[1].LogID != "log-2" {
		t.Errorf("entries = %v, want log-3 then log-2", []string{p.LogList[0].LogID, p.LogList[1].LogID})
	}
	if got := s.LastLogQuery().Get("size"); got != "2" {
		t.Errorf("size = %q, want 2", got)
	}
}

// TestQueryEmpty pins the null log_list: an empty result reports nil
// entries, total 0, and Entries() returns nil.
func TestQueryEmpty(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	p, err := logs.Query(context.Background(), c, logs.WithKeyword("no-such-entry"))
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if p.Total != 0 {
		t.Errorf("total = %d, want 0", p.Total)
	}
	if p.LogList != nil {
		t.Errorf("log_list = %v, want nil (null)", p.LogList)
	}
	if p.Entries() != nil {
		t.Errorf("Entries() = %v, want nil", p.Entries())
	}
}

// TestQueryTransferLog pins log_type=1 and the transfer entries.
func TestQueryTransferLog(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	p, err := logs.Query(context.Background(), c, logs.WithTransferLog(true))
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if p.Total != 1 || len(p.LogList) != 1 || p.LogList[0].LogID != "log-t1" {
		t.Fatalf("transfer result = %+v, want only log-t1", p)
	}
	if got := s.LastLogQuery().Get("log_type"); got != "1" {
		t.Errorf("log_type = %q, want 1", got)
	}
}

// TestQueryError pins the error path.
func TestQueryError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetLogQueryError(client.CodeNotFound, "log unavailable")

	_, err := logs.Query(context.Background(), c)
	if err == nil {
		t.Fatal("Query: nil error, want *client.Error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("Query error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeNotFound)
	}
}

// TestUsersAndModules pins the filter metadata for the event and transfer
// logs, including the log_type parameter.
func TestUsersAndModules(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	um, err := logs.UsersAndModules(ctx, c, false)
	if err != nil {
		t.Fatalf("UsersAndModules: %v", err)
	}
	if len(um.Users) != 2 || um.Users[0] != "admin" {
		t.Errorf("users = %v, want [admin agent]", um.Users)
	}
	if len(um.Modules) != 5 || um.Modules[0] != "login" {
		t.Errorf("modules = %v, want the event modules", um.Modules)
	}
	if got := s.LastLogFiltersQuery().Get("log_type"); got != "0" {
		t.Errorf("log_type = %q, want 0", got)
	}
	if got := s.LastLogFiltersQuery().Get("visualizer"); got != "false" {
		t.Errorf("visualizer = %q, want false", got)
	}

	um, err = logs.UsersAndModules(ctx, c, true)
	if err != nil {
		t.Fatalf("UsersAndModules transfer: %v", err)
	}
	if len(um.Modules) != 3 || um.Modules[0] != "samba" {
		t.Errorf("transfer modules = %v, want [samba ftp webdav]", um.Modules)
	}
	if got := s.LastLogFiltersQuery().Get("log_type"); got != "1" {
		t.Errorf("log_type = %q, want 1", got)
	}
	if got := s.LogFiltersCount(); got != 2 {
		t.Errorf("filter requests = %d, want 2", got)
	}
}

// TestUsersAndModulesError pins the error path.
func TestUsersAndModulesError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetLogFiltersError(client.CodeNotFound, "filters unavailable")

	_, err := logs.UsersAndModules(context.Background(), c, false)
	if err == nil {
		t.Fatal("UsersAndModules: nil error, want *client.Error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("UsersAndModules error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeNotFound)
	}
}

// TestExportCSV pins the CSV export: a byte order mark, the header, and the
// filtered rows. The export is authenticated (unlike the token download).
func TestExportCSV(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	data, err := logs.Export(context.Background(), c)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if !bytes.HasPrefix(data, []byte("\xef\xbb\xbf")) {
		t.Errorf("export does not start with a UTF-8 byte order mark: %q", data[:min(len(data), 16)])
	}
	if !bytes.Contains(data, []byte("Time,Level,Module,Operator,Content")) {
		t.Errorf("export missing the CSV header:\n%s", data)
	}
	if !bytes.Contains(data, []byte("User admin logged in")) {
		t.Errorf("export missing a log entry:\n%s", data)
	}
	if got := s.LogExportCount(); got != 1 {
		t.Errorf("export requests = %d, want 1", got)
	}
	q := s.LastLogExportQuery()
	if got := q.Get("export_type"); got != "csv" {
		t.Errorf("export_type = %q, want csv", got)
	}
	if got := q.Get("visualizer"); got != "false" {
		t.Errorf("visualizer = %q, want false", got)
	}
	if got := q.Get("lang"); got != "en-US" {
		t.Errorf("lang = %q, want en-US", got)
	}
}

// TestExportHTML pins the HTML export content type and body.
func TestExportHTML(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	data, err := logs.Export(context.Background(), c, logs.WithExportFormat(logs.ExportHTML))
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if !strings.Contains(string(data), "<table>") || !strings.Contains(string(data), "User admin logged in") {
		t.Errorf("HTML export missing the table or an entry:\n%s", data)
	}
	if got := s.LastLogExportQuery().Get("export_type"); got != "html" {
		t.Errorf("export_type = %q, want html", got)
	}
}

// TestExportFilters pins the transfer flag and time range on the export.
func TestExportFilters(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	data, err := logs.Export(context.Background(), c,
		logs.WithExportTransfer(true),
		logs.WithExportTimeRange(1700000500, 1700000600),
	)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if !strings.Contains(string(data), "Samba read") {
		t.Errorf("transfer export missing the transfer entry:\n%s", data)
	}
	if strings.Contains(string(data), "User admin logged in") {
		t.Errorf("transfer export contains an event entry:\n%s", data)
	}
	q := s.LastLogExportQuery()
	if got := q.Get("log_type"); got != "1" {
		t.Errorf("log_type = %q, want 1", got)
	}
	if got := q.Get("from_time"); got != "1700000500" {
		t.Errorf("from_time = %q, want 1700000500", got)
	}
	if got := q.Get("to_time"); got != "1700000600" {
		t.Errorf("to_time = %q, want 1700000600", got)
	}
}

// TestExportError pins the error path: an envelope on the file endpoint is
// a failed export, not file bytes.
func TestExportError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetLogExportError(client.CodeNotFound, "export failed")

	_, err := logs.Export(context.Background(), c)
	if err == nil {
		t.Fatal("Export: nil error, want *client.Error")
	}
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) {
		t.Fatalf("Export error = %v, want *client.Error", err)
	}
	if ugosErr.Code != client.CodeNotFound {
		t.Errorf("Code = %d, want %d", ugosErr.Code, client.CodeNotFound)
	}
}

// TestExportFormat pins the format parser.
func TestExportFormat(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want logs.ExportFormat
	}{
		{"", logs.ExportCSV},
		{"csv", logs.ExportCSV},
		{"CSV", logs.ExportCSV},
		{"html", logs.ExportHTML},
		{"HTML", logs.ExportHTML},
	} {
		got, err := logs.ParseExportFormat(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("ParseExportFormat(%q) = %q, %v; want %q, nil", tc.in, got, err, tc.want)
		}
	}
	if _, err := logs.ParseExportFormat("pdf"); err == nil {
		t.Error("ParseExportFormat(pdf): want error")
	}
	if _, err := logs.Export(context.Background(), nil, logs.WithExportFormat("pdf")); err == nil {
		t.Error("Export with an unknown format: want error before any request")
	}
}
