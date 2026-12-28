package downloads_test

// Download-center tests (issue #23), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They assert the decoded
// shapes of the download app's endpoints, the multipart add, the listing
// pagination and null result, the task handle's Wait over both listings, the
// query-string delete, and validation before requests.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/downloads"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/validate"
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

func TestTarget(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	target, err := downloads.Target(context.Background(), c)
	if err != nil {
		t.Fatalf("Target: %v", err)
	}
	if target.Path != "/volume1/download" || target.PathDisplay != "Shared Folder/download" {
		t.Errorf("target = %+v, want the configured download folder", target)
	}
	if !target.PathIsValidity || target.AvailableSize != 15396562034688 {
		t.Errorf("target flags = %+v, want valid with free space", target)
	}
}

// TestTargetNotFoundHint covers issue #85: without the Download Center
// app the endpoint answers 404, and the error names the prerequisite while
// staying a *client.NotFoundError.
func TestTargetNotFoundHint(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetDownloadError("path", client.CodeNotFound, "Not Found")

	_, err := downloads.Target(context.Background(), c)
	if err == nil {
		t.Fatal("Target: nil error, want a not-found hint")
	}
	var nf *client.NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("Target error = %v, want *client.NotFoundError", err)
	}
	if !strings.Contains(err.Error(), "Download Center") {
		t.Errorf("Target error = %v, want the Download Center prerequisite", err)
	}
}

// TestListNotFoundHint covers the listing path of issue #85.
func TestListNotFoundHint(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.SetDownloadError("running", client.CodeNotFound, "Not Found")

	_, err := downloads.List(context.Background(), c)
	if err == nil {
		t.Fatal("List: nil error, want a not-found hint")
	}
	var nf *client.NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("List error = %v, want *client.NotFoundError", err)
	}
	if !strings.Contains(err.Error(), "Download Center") {
		t.Errorf("List error = %v, want the Download Center prerequisite", err)
	}
}

func TestGlobalSpeed(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	speed, err := downloads.GlobalSpeed(context.Background(), c)
	if err != nil {
		t.Fatalf("GlobalSpeed: %v", err)
	}
	if speed.DownloadSpeed != 1048576 || speed.DownloadingNum != 1 || speed.CompletedNum != 1 {
		t.Errorf("speed = %+v, want one running and one finished", speed)
	}
}

func TestStatus(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	status, err := downloads.Status(context.Background(), c)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Path.Path != "/volume1/download" || status.Speed.DownloadingNum != 1 {
		t.Errorf("status = %+v, want path and counts", status)
	}
}

func TestListRunning(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	tasks, err := downloads.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("len(tasks) = %d, want 1", len(tasks))
	}
	got := tasks[0]
	if got.ID != 1 || got.TaskID != "task-1" || got.DownloadFileName != "big.iso" {
		t.Errorf("task = %+v, want id 1 big.iso", got)
	}
	if got.DownloadURL != "https://example.org/big.iso" || got.SaveDir != "/volume1/download" {
		t.Errorf("task = %+v, want url and save dir", got)
	}
	if got.Failed() || got.Done() {
		t.Errorf("task = %+v, want running", got)
	}
	if q := s.LastDownloadQuery("running"); q.Get("page") != "1" || q.Get("limit") != "500" {
		t.Errorf("running query = %v, want page/limit", q)
	}
}

func TestCompleted(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	tasks, err := downloads.Completed(context.Background(), c)
	if err != nil {
		t.Fatalf("Completed: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("len(tasks) = %d, want 1", len(tasks))
	}
	if !tasks[0].Done() || tasks[0].DownloadCompletedTime == 0 {
		t.Errorf("task = %+v, want finished", tasks[0])
	}
	if q := s.LastDownloadQuery("completed"); q.Get("page") != "1" || q.Get("limit") != "500" {
		t.Errorf("completed query = %v, want page/limit", q)
	}
}

func TestAll(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	all, err := downloads.All(context.Background(), c)
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("len(all) = %d, want 2", len(all))
	}
	if all[0].ID != 1 || all[1].ID != 2 {
		t.Errorf("all = %+v, want running then finished", all)
	}
}

func TestListPaginates(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.ClearDownloads()
	s.SeedRunningDownloads(501)

	tasks, err := downloads.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != 501 {
		t.Fatalf("len(tasks) = %d, want 501 across two pages", len(tasks))
	}
	if got := s.DownloadRequestCount("running"); got != 2 {
		t.Errorf("running requests = %d, want 2", got)
	}
}

func TestListWithoutTotalUsesShortPageRule(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.ClearDownloads()
	s.SeedRunningDownloads(501)
	s.SetDownloadOmitTotal(true)

	tasks, err := downloads.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != 501 {
		t.Fatalf("len(tasks) = %d, want 501 even without a total", len(tasks))
	}
	if got := s.DownloadRequestCount("running"); got != 2 {
		t.Errorf("running requests = %d, want 2", got)
	}
}

func TestListEmpty(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.ClearDownloads()

	tasks, err := downloads.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != 0 {
		t.Errorf("len(tasks) = %d, want 0 from a null result", len(tasks))
	}
}

func TestAddSendsMultipartAndWaits(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	task, err := downloads.Add(context.Background(), c, "https://example.org/new.iso", "/volume1/download",
		client.WithPollInterval(time.Millisecond))
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if task.ID() != "task-3" {
		t.Errorf("task.ID() = %q, want the task_id from the add response", task.ID())
	}
	s.CompleteDownload(s.LastDownloadID())
	form := s.LastDownloadForm("add")
	if form.Get("download_url") != "https://example.org/new.iso" {
		t.Errorf("add form = %v, want the URL", form)
	}
	if form.Get("save_dir") != "/volume1/download" || form.Get("is_batch") != "false" {
		t.Errorf("add form = %v, want save_dir and is_batch", form)
	}
	if _, err := task.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
}

func TestAddUsesConfiguredSaveDir(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	task, err := downloads.Add(context.Background(), c, "https://example.org/new.iso", "",
		client.WithPollInterval(time.Millisecond))
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if got := s.LastDownloadForm("add").Get("save_dir"); got != "/volume1/download" {
		t.Errorf("save_dir = %q, want the configured path", got)
	}
	s.CompleteDownload(s.LastDownloadID())
	if _, err := task.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
}

func TestAddURLFallbackExcludesOlderTask(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	s.ClearDownloads()
	s.SetDownloadAddOmitsID(true)
	s.SetDownloadHideAdded(true)
	const sameURL = "https://example.org/same.iso"
	s.SeedCompletedDownload(sameURL)

	task, err := downloads.Add(context.Background(), c, sameURL, "/volume1/download",
		client.WithPollInterval(time.Millisecond))
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	// The older task with this URL is already done. The new task is not in the
	// listings yet, so Status must report running rather than that older task.
	status, err := task.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Status != client.TaskRunning {
		t.Fatalf("Status = %q, want running rather than the older task's state", status.Status)
	}

	s.ShowHiddenDownloads()
	s.CompleteDownload(s.LastDownloadID())
	if _, err := task.Wait(context.Background()); err != nil {
		t.Fatalf("Wait: %v", err)
	}
}

func TestAddRequiresURL(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	_, err := downloads.Add(context.Background(), c, "  ", "/volume1/download")
	var verr *validate.Error
	if !errors.As(err, &verr) {
		t.Fatalf("Add error = %v, want *validate.Error", err)
	}
	if got := s.DownloadRequestCount("add"); got != 0 {
		t.Errorf("add requests = %d, want 0 before validation", got)
	}
}

func TestAddFailureSurfacesTaskError(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	task, err := downloads.Add(context.Background(), c, "https://unreachable.invalid/big.iso", "/volume1/download",
		client.WithPollInterval(time.Millisecond))
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	s.FailDownload(s.LastDownloadID(), 9)
	_, err = task.Wait(context.Background())
	var failed *client.TaskFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("Wait error = %v, want *client.TaskFailedError", err)
	}
	if got := client.ErrorString(err); got == "" {
		t.Error("failed task error is empty")
	}
}

func TestRemove(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := downloads.Remove(context.Background(), c, 1, true, true); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	q := s.LastDownloadQuery("remove")
	if q.Get("ids") != "1" || q.Get("delete_file") != "true" || q.Get("is_download") != "true" {
		t.Errorf("remove query = %v, want ids/delete_file/is_download", q)
	}
	tasks, err := downloads.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(tasks) != 0 {
		t.Errorf("running tasks = %+v, want the removed task gone", tasks)
	}
}

func TestRemoveUsesRunningFlag(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	// The default finished task is id 2. Removing it with running=false must
	// touch the finished listing, not the running one.
	if err := downloads.Remove(context.Background(), c, 2, false, false); err != nil {
		t.Fatalf("Remove(completed): %v", err)
	}
	running, err := downloads.List(context.Background(), c)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	completed, err := downloads.Completed(context.Background(), c)
	if err != nil {
		t.Fatalf("Completed: %v", err)
	}
	if len(running) != 1 || running[0].ID != 1 {
		t.Errorf("running = %+v, want the untouched running task", running)
	}
	if len(completed) != 0 {
		t.Errorf("completed = %+v, want the finished task removed", completed)
	}
}

func TestRemoveRequiresID(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	err := downloads.Remove(context.Background(), c, 0, false, false)
	var verr *validate.Error
	if !errors.As(err, &verr) {
		t.Fatalf("Remove error = %v, want *validate.Error", err)
	}
	if got := s.DownloadRequestCount("remove"); got != 0 {
		t.Errorf("remove requests = %d, want 0 before validation", got)
	}
}

func TestDownloadErrorPaths(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)
	ctx := context.Background()

	for _, tc := range []struct {
		name     string
		endpoint string
		fn       func() error
	}{
		{"path", "path", func() error { _, err := downloads.Target(ctx, c); return err }},
		{"speed", "speed", func() error { _, err := downloads.GlobalSpeed(ctx, c); return err }},
		{"running", "running", func() error { _, err := downloads.List(ctx, c); return err }},
		{"completed", "completed", func() error { _, err := downloads.Completed(ctx, c); return err }},
		{"add", "add", func() error {
			_, err := downloads.Add(ctx, c, "https://example.org/x.iso", "/volume1/download")
			return err
		}},
		{"remove", "remove", func() error { return downloads.Remove(ctx, c, 1, false, false) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.SetDownloadError(tc.endpoint, 9999, "operation failed")
			err := tc.fn()
			s.SetDownloadError(tc.endpoint, 0, "")
			var ugosErr *client.Error
			if !errors.As(err, &ugosErr) || ugosErr.Code != 9999 {
				t.Fatalf("error = %v, want UGOS 9999", err)
			}
		})
	}
}
