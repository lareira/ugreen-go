package recyclebin_test

// Recycle-bin tests (issue #25), run against the mock UGOS server — the
// single test seam of the SDK (docs/testing.md). They assert the settings
// switches, the bin list and folder listing, restore/empty/permanent delete,
// the cleanup plans, and the path guards that keep destructive calls inside a
// #recycle folder.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/recyclebin"
	"github.com/lareira/ugreen-go/validate"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

func newTestClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return c
}

func loggedInClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	return c
}

func TestRequiresAuth(t *testing.T) {
	s := mockugos.New(t)
	c := newTestClient(t, s)

	_, err := recyclebin.Bins(context.Background(), c)
	var ugosErr *client.Error
	if !errors.As(err, &ugosErr) || ugosErr.Code != client.CodeTokenEmpty {
		t.Fatalf("Bins without a session = %v, want UGOS 1010 token empty", err)
	}
}

func TestConfig(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	cfg, err := recyclebin.Config(context.Background(), c)
	if err != nil {
		t.Fatalf("Config: %v", err)
	}
	if !cfg.DesktopRecycle || cfg.DirRecycle {
		t.Errorf("config = %+v, want desktop on and folder off", cfg)
	}
	off := false
	on := true
	cfg, err = recyclebin.SetConfig(context.Background(), c, &off, &on)
	if err != nil {
		t.Fatalf("SetConfig: %v", err)
	}
	if cfg.DesktopRecycle || !cfg.DirRecycle {
		t.Errorf("config after set = %+v", cfg)
	}
	if n := s.RecycleRequestCount("filemgr_setRecycleConf"); n != 2 {
		t.Errorf("set requests = %d, want two (one per switch)", n)
	}
	if _, err := recyclebin.SetConfig(context.Background(), c, nil, nil); err == nil {
		t.Error("SetConfig with no switches = nil, want a validation error")
	}
}

func TestBinsAndFind(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	bins, err := recyclebin.Bins(context.Background(), c)
	if err != nil {
		t.Fatalf("Bins: %v", err)
	}
	if len(bins.Shares) != 1 || len(bins.Users) != 1 {
		t.Fatalf("bins = %+v, want one share and one user bin", bins)
	}
	bin, err := recyclebin.Find(context.Background(), c, "media")
	if err != nil {
		t.Fatalf("Find(media): %v", err)
	}
	if bin.Path != "/volume1/media" || bin.RecyclePath != "/volume1/media/#recycle" {
		t.Errorf("bin = %+v", bin)
	}
	if _, err := recyclebin.Find(context.Background(), c, "agent"); err != nil {
		t.Errorf("Find(agent): %v", err)
	}
	if _, err := recyclebin.Find(context.Background(), c, "missing"); err == nil {
		t.Error("Find(missing) = nil, want an error")
	}
}

func TestSwitch(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	admin := false
	bin, err := recyclebin.Switch(context.Background(), c, "media", false, &admin, true)
	if err != nil {
		t.Fatalf("Switch off: %v", err)
	}
	if bin.Status {
		t.Error("bin status = true, want off")
	}
	if body := s.LastRecycleBody("filemgr_switchRecycle"); !strings.Contains(body, `"allow_only_admin_recycle":false`) {
		t.Errorf("switch body = %s, want the admin flag", body)
	}
	if _, err := recyclebin.Switch(context.Background(), c, "media", false, nil, false); err == nil {
		t.Error("Switch off a non-empty bin without force = nil, want the guard")
	}
}

func TestListAndListAt(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	bins, err := recyclebin.List(context.Background(), c, recyclebin.PlaceCommon)
	if err != nil {
		t.Fatalf("List(common): %v", err)
	}
	if len(bins) != 1 || bins[0].Name != "media" {
		t.Fatalf("bin list = %+v", bins)
	}
	personal, err := recyclebin.List(context.Background(), c, recyclebin.PlacePersonal)
	if err != nil {
		t.Fatalf("List(personal): %v", err)
	}
	if len(personal) != 1 || personal[0].Name != "agent" {
		t.Errorf("personal bin list = %+v, want the agent bin", personal)
	}
	files, err := recyclebin.ListAt(context.Background(), c, "/volume1/media/#recycle")
	if err != nil {
		t.Fatalf("ListAt: %v", err)
	}
	if len(files) != 2 || files[0].Name != "old.txt" || files[0].DeletedAt != 1766182462 {
		t.Errorf("files = %+v", files)
	}
	if body := s.LastRecycleBody("filemgr_getDirFileListV2"); !strings.Contains(body, `"is_access_recycle":true`) {
		t.Errorf("listing body = %s, want is_access_recycle", body)
	}
	_, err = recyclebin.ListAt(context.Background(), c, "/volume1/media/live.txt")
	var verr *validate.Error
	if !errors.As(err, &verr) || !strings.Contains(verr.Error(), "#recycle") {
		t.Errorf("ListAt on a live path = %v, want the path guard", err)
	}
}

func TestInRecycle(t *testing.T) {
	for _, path := range []string{"/volume1/docs/#recycle", "/volume1/docs/#recycle/a/b.txt", "/home/agent/#recycle/x"} {
		if !recyclebin.InRecycle(path) {
			t.Errorf("InRecycle(%q) = false, want true", path)
		}
	}
	for _, path := range []string{
		"/volume1/docs/a.txt", "/volume1/docs/#recycled/a", "/volume1/#recycle-notes/a",
		"relative/#recycle/a", "",
		"/volume1/docs/#recycle/../live.txt",
		"/volume1/docs/#recycle/../../live.txt",
		"/volume1/docs/#recycle/./live.txt",
		"/volume1/docs//#recycle/a",
	} {
		if recyclebin.InRecycle(path) {
			t.Errorf("InRecycle(%q) = true, want false", path)
		}
	}
	if !recyclebin.InRecycle("/volume1/docs/#recycle/") {
		t.Error("InRecycle(clean bin folder with a trailing slash) = false, want true")
	}
}

func TestRestoreEmptyDelete(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	if err := recyclebin.Restore(context.Background(), c, []string{"/volume1/media/#recycle/old.txt"}); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if n := s.RecycleFileCount("/volume1/media/#recycle"); n != 1 {
		t.Errorf("bin count after restore = %d, want 1", n)
	}
	if err := recyclebin.DeleteForever(context.Background(), c, []string{"/volume1/media/#recycle/keep.txt"}, true); err != nil {
		t.Fatalf("DeleteForever: %v", err)
	}
	if n := s.RecycleFileCount("/volume1/media/#recycle"); n != 0 {
		t.Errorf("bin count after permanent delete = %d, want 0", n)
	}
	var verr *validate.Error
	if err := recyclebin.Restore(context.Background(), c, []string{"/volume1/media/live.txt"}); !errors.As(err, &verr) {
		t.Errorf("Restore on a live path = %v, want a validation error", err)
	}
	if err := recyclebin.Empty(context.Background(), c, []string{"/volume1/media/#recycle"}, false); !errors.As(err, &verr) {
		t.Errorf("Empty without force = %v, want a validation error", err)
	}
	if err := recyclebin.Empty(context.Background(), c, []string{"/volume1/media/#recycle"}, true); err != nil {
		t.Fatalf("Empty: %v", err)
	}
	if err := recyclebin.DeleteForever(context.Background(), c, []string{"/volume1/media/#recycle/old.txt"}, false); !errors.As(err, &verr) {
		t.Errorf("DeleteForever without force = %v, want a validation error", err)
	}

	if err := recyclebin.EmptyPlace(context.Background(), c, recyclebin.PlaceCommon, true); err != nil {
		t.Fatalf("EmptyPlace: %v", err)
	}
}

func TestBodyBuildersValidate(t *testing.T) {
	var verr *validate.Error
	if _, err := recyclebin.RestoreBody([]string{"/volume1/media/live.txt"}); !errors.As(err, &verr) {
		t.Errorf("RestoreBody on a live path = %v, want a validation error", err)
	}
	if _, err := recyclebin.EmptyBody(nil); !errors.As(err, &verr) {
		t.Errorf("EmptyBody with no paths = %v, want a validation error", err)
	}
	if _, err := recyclebin.DeleteForeverBody([]string{"/volume1/media/#recycle/../live.txt"}); !errors.As(err, &verr) {
		t.Errorf("DeleteForeverBody with traversal = %v, want a validation error", err)
	}
	body, err := recyclebin.RestoreBody([]string{" /volume1/media/#recycle/old.txt "})
	if err != nil {
		t.Fatalf("RestoreBody: %v", err)
	}
	paths, _ := body["paths"].([]string)
	if len(paths) != 1 || paths[0] != "/volume1/media/#recycle/old.txt" {
		t.Errorf("RestoreBody paths = %v, want the trimmed path", body["paths"])
	}
	if _, err := recyclebin.EmptyPlaceBody(recyclebin.Place(9)); !errors.As(err, &verr) {
		t.Errorf("EmptyPlaceBody(9) = %v, want a validation error", err)
	}
}

func TestPlans(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	plans, err := recyclebin.Plans(context.Background(), c)
	if err != nil {
		t.Fatalf("Plans: %v", err)
	}
	if len(plans) != 1 || !plans[0].IsSelectAll || plans[0].Interval != 30 {
		t.Fatalf("plans = %+v, want the 30-day plan", plans)
	}
	choices, err := recyclebin.PlanChoices(context.Background(), c)
	if err != nil {
		t.Fatalf("PlanChoices: %v", err)
	}
	if len(choices.Shares) != 1 || len(choices.Users) != 1 {
		t.Errorf("choices = %+v", choices)
	}

	now := int64(1000)
	_, err = recyclebin.AddPlan(context.Background(), c, recyclebin.PlanSpec{
		Kind: recyclebin.KindRetention, Days: 7, Time: "12:00:00", All: true,
	}, now)
	if err == nil {
		t.Fatal("AddPlan with an all-bin plan present = nil, want the refusal")
	}

	// Edit the existing all-bin plan.
	spec := recyclebin.PlanSpec{Name: "keep", Kind: recyclebin.KindRetention, Days: 31, Time: "12:00:00", All: true}
	edited, err := recyclebin.EditPlan(context.Background(), c, 1, spec, now)
	if err != nil {
		t.Fatalf("EditPlan: %v", err)
	}
	if edited.Interval != 31 || edited.TaskName != "keep" {
		t.Errorf("edited = %+v, want 31 days named keep", edited)
	}
	if body := s.LastRecycleBody("filemgr_editScheduledTask"); !strings.Contains(body, `"interval":31`) {
		t.Errorf("edit body = %s, want interval 31", body)
	}
	if err := recyclebin.RemovePlan(context.Background(), c, 1); err != nil {
		t.Fatalf("RemovePlan: %v", err)
	}
	if n := s.RecyclePlanCount(); n != 0 {
		t.Errorf("plan count = %d, want 0", n)
	}
	if err := recyclebin.RemovePlan(context.Background(), c, 9); err == nil {
		t.Error("RemovePlan(9) = nil, want an error")
	}
}

func TestPlanValidation(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	now := int64(1000)
	for _, spec := range []recyclebin.PlanSpec{
		{Kind: recyclebin.KindRetention, Days: 7, Time: "24:00:00", All: true},
		{Kind: recyclebin.KindRetention, Days: 7, Time: "12:00:00"},
		{Kind: recyclebin.KindRetention, Days: 0, Time: "12:00:00", All: true},
		{Kind: recyclebin.KindTimed, Time: "12:00:00", All: true, FirstRun: 900, Every: 2, Unit: 4},
		{Kind: recyclebin.KindTimed, Time: "12:00:00", All: true, FirstRun: 2000, Every: 2, Unit: 3},
		{Kind: recyclebin.KindRetention, Days: 7, Time: "12:00:00", Shares: []int{0}},
		{Kind: recyclebin.KindRetention, Days: 7, Time: "12:00:00", Users: []int{-1}},
	} {
		if _, err := recyclebin.AddPlan(context.Background(), c, spec, now); err == nil {
			t.Errorf("AddPlan(%+v) = nil, want a validation error", spec)
		}
	}
}
