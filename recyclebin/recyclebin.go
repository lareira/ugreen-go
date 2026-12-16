// Package recyclebin is the resource package for the UGOS Pro recycle bin
// domain: the per-share and per-user bins, the files they hold, restore,
// permanent deletion, emptying, and the scheduled cleanup plans. See
// docs/api.md for the endpoint inventory and docs/domains/recyclebin.md for
// the per-domain documentation.
//
// A bin is a #recycle folder inside a shared folder (/volume1/docs/#recycle)
// or a home directory (/home/name/#recycle). Every operation that deletes for
// good, or empties a bin, refuses a path that is not inside one: the same call
// with a live path would delete live files.
package recyclebin

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// Settings are the two switches of the Recycle Bin settings page (GET
// /v1/filemgr/getRecycleConf).
type Settings struct {
	DesktopRecycle bool `json:"desktop_recycle"`
	DirRecycle     bool `json:"dir_recycle"`
}

// CleaningDay is the retention of a bin's automatic cleanup.
type CleaningDay struct {
	Interval     int `json:"interval"`
	IntervalUnit int `json:"interval_unit"`
}

// Bin is one share's or user's recycle bin (GET
// /v2/filemgr/getRecycleList). ShareID is set for a share, UserID for a user.
type Bin struct {
	Name                  string      `json:"name"`
	Path                  string      `json:"path"`
	RecyclePath           string      `json:"recycle_path"`
	RecyclePathExist      bool        `json:"recycle_path_exist"`
	Status                bool        `json:"status"`
	ShareID               int         `json:"share_id"`
	UserID                int         `json:"user_id"`
	AllowOnlyAdminRecycle bool        `json:"allow_only_admin_recycle"`
	RecycleNotEmpty       bool        `json:"recycle_not_empty"`
	EmptyRecycleTaskID    string      `json:"empty_recycle_task_id"`
	DynamicCleaningDay    CleaningDay `json:"dynamic_cleaning_day"`
	NextCleaningTime      string      `json:"next_cleaning_time"`
	RemainingDelTime      int64       `json:"remaining_del_time"`
}

// BinList is the data of GET /v2/filemgr/getRecycleList.
type BinList struct {
	Shares []Bin `json:"recycle_shares"`
	Users  []Bin `json:"recycle_users"`
}

// All returns the share bins followed by the user bins.
func (l BinList) All() []Bin {
	all := make([]Bin, 0, len(l.Shares)+len(l.Users))
	all = append(all, l.Shares...)
	all = append(all, l.Users...)
	return all
}

// File is one entry in a recycle bin. DeletedAt is the wire's dtime;
// RemainingDelTime is the seconds until the automatic cleanup removes it.
type File struct {
	Path             string `json:"path"`
	Name             string `json:"name"`
	Size             int64  `json:"size"`
	FileType         int    `json:"file_type"`
	DeletedAt        int64  `json:"dtime"`
	RemainingDelTime int64  `json:"remaining_del_time"`
	Owner            string `json:"owner"`
	UID              int    `json:"uid"`
	MTime            int64  `json:"mtime"`
}

// IsDir reports whether the entry is a folder.
func (f File) IsDir() bool { return f.FileType == 1 }

// Place selects where List looks: one of the three roots of the Recycle Bin
// app, or a folder inside a bin.
type Place int

const (
	PlacePersonal Place = 2 // the signed-in account's own bin
	PlaceCommon   Place = 3 // the bins of the shared folders
	PlaceUsers    Place = 4 // the bins of the user folders
)

// String returns the place's name.
func (p Place) String() string {
	switch p {
	case PlacePersonal:
		return "personal"
	case PlaceCommon:
		return "common"
	case PlaceUsers:
		return "users"
	default:
		return fmt.Sprintf("place(%d)", int(p))
	}
}

// ParsePlace maps a place name to its root type. The empty string means the
// shared folders' bins, the app's default view.
func ParsePlace(name string) (Place, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "common", "shares":
		return PlaceCommon, nil
	case "personal", "mine":
		return PlacePersonal, nil
	case "users", "home":
		return PlaceUsers, nil
	default:
		return 0, fmt.Errorf("unknown recycle place %q (use personal, common, or users)", name)
	}
}

// InRecycle reports whether a path is a bin or inside one: it must be an
// absolute, clean path and one of its components must be exactly #recycle.
// A traversal such as /volume1/media/#recycle/../live.txt cleans to a live
// path, so it is rejected: the destructive calls would otherwise delete a
// live file.
func InRecycle(p string) bool {
	p = strings.TrimSpace(p)
	if p == "" || !strings.HasPrefix(p, "/") {
		return false
	}
	clean := path.Clean(p)
	if clean != p && clean != strings.TrimSuffix(p, "/") {
		return false
	}
	for _, part := range strings.Split(clean, "/") {
		if part == "#recycle" {
			return true
		}
	}
	return false
}

// Config fetches the two Recycle Bin switches.
func Config(ctx context.Context, c *client.Client) (*Settings, error) {
	var out Settings
	if err := c.Get(ctx, "/v1/filemgr/getRecycleConf", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetConfig changes one or both switches and reads them back. UGOS takes one
// key per call, so the SDK sends one request per changed switch.
func SetConfig(ctx context.Context, c *client.Client, desktop, folder *bool) (*Settings, error) {
	if desktop == nil && folder == nil {
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "config", Msg: "name desktop or folder to change"}}}
	}
	if desktop != nil {
		if err := c.Post(ctx, "/v1/filemgr/setRecycleConf", map[string]any{"desktop_recycle": *desktop}, nil); err != nil {
			return nil, err
		}
	}
	if folder != nil {
		if err := c.Post(ctx, "/v1/filemgr/setRecycleConf", map[string]any{"dir_recycle": *folder}, nil); err != nil {
			return nil, err
		}
	}
	after, err := Config(ctx, c)
	if err != nil {
		return nil, err
	}
	if desktop != nil && after.DesktopRecycle != *desktop {
		return nil, fmt.Errorf("recyclebin: UGOS accepted the request but desktop_recycle did not change")
	}
	if folder != nil && after.DirRecycle != *folder {
		return nil, fmt.Errorf("recyclebin: UGOS accepted the request but dir_recycle did not change")
	}
	return after, nil
}

// Bins lists every share and user recycle bin.
func Bins(ctx context.Context, c *client.Client) (*BinList, error) {
	var out BinList
	if err := c.Get(ctx, "/v2/filemgr/getRecycleList", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Find resolves a bin by the name of its share or user, or by its folder or
// #recycle path. Shares are searched before users.
func Find(ctx context.Context, c *client.Client, name string) (*Bin, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "name", Msg: "is required"}}}
	}
	bins, err := Bins(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, bin := range bins.All() {
		if bin.Name == name || bin.Path == name || bin.RecyclePath == name {
			b := bin
			return &b, nil
		}
	}
	return nil, fmt.Errorf("recyclebin: there is no recycle bin %q", name)
}

// Switch turns a bin on or off. adminOnly restricts a share's bin to
// administrators; it is ignored for a user's own bin. Turning off a bin that
// holds files needs force because what UGOS does to them is not known.
func Switch(ctx context.Context, c *client.Client, name string, on bool, adminOnly *bool, force bool) (*Bin, error) {
	bin, err := Find(ctx, c, name)
	if err != nil {
		return nil, err
	}
	if !on && bin.RecycleNotEmpty && !force {
		return nil, fmt.Errorf("recyclebin: the bin %q holds files; pass force to switch it off", bin.Name)
	}
	body := map[string]any{"path": bin.Path, "status": on}
	if adminOnly != nil && bin.UserID == 0 {
		body["allow_only_admin_recycle"] = *adminOnly
	}
	if err := c.Post(ctx, "/v1/filemgr/switchRecycle", body, nil); err != nil {
		return nil, err
	}
	after, err := Find(ctx, c, bin.Path)
	if err != nil {
		return nil, err
	}
	if after.Status != on {
		return nil, fmt.Errorf("recyclebin: UGOS accepted the request but the bin did not change")
	}
	return after, nil
}

// List lists one place. The personal/common/users roots list the bins; ListAt
// lists the entries of one folder inside a bin.
func List(ctx context.Context, c *client.Client, place Place) ([]File, error) {
	switch place {
	case PlacePersonal, PlaceCommon, PlaceUsers:
	default:
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "place", Msg: "must be 2 (personal), 3 (common), or 4 (users)"}}}
	}
	body := recycleListBody()
	body["root_type"] = int(place)
	permission := 0
	if place == PlaceCommon {
		permission = 4
	}
	body["permission"] = permission
	return recycleFileList(ctx, c, body)
}

// ListAt lists one folder inside a recycle bin. The path must contain a
// #recycle component.
func ListAt(ctx context.Context, c *client.Client, path string) ([]File, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "path", Msg: "is required"}}}
	}
	if !InRecycle(path) {
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "path", Msg: "must be inside a recycle bin (a #recycle component)"}}}
	}
	body := recycleListBody()
	body["path"] = path
	return recycleFileList(ctx, c, body)
}

// recycleListBody is the file-manager listing body the Recycle Bin app uses.
func recycleListBody() map[string]any {
	return map[string]any{
		"limit": 2000, "page": 1, "dir_recycle": false, "data_type": 2,
		"left_no_page_show": false, "is_access_recycle": true, "left_count": 5000,
		"sort_type": 7, "reverse": true,
	}
}

// recycleFileList posts a listing body and returns its files.
func recycleFileList(ctx context.Context, c *client.Client, body map[string]any) ([]File, error) {
	var out struct {
		Right struct {
			Files []File `json:"files"`
			Total int    `json:"total"`
		} `json:"right_files"`
	}
	if err := c.Post(ctx, "/v2/filemgr/getDirFileListV2", body, &out); err != nil {
		return nil, err
	}
	return out.Right.Files, nil
}

// checkBins checks that a non-empty path list names entries inside bins.
func checkBins(paths []string) error {
	cleaned := cleanStrings(paths)
	if len(cleaned) == 0 {
		return &validate.Error{Fields: []validate.FieldError{{Field: "paths", Msg: "must contain at least one path"}}}
	}
	for _, path := range cleaned {
		if !InRecycle(path) {
			return &validate.Error{Fields: []validate.FieldError{{Field: "paths", Msg: fmt.Sprintf("%s is not inside a recycle bin", path)}}}
		}
	}
	return nil
}

// RestoreBody validates the paths and builds the restore body. CLI and MCP
// dry-runs use it so the preview and the live request cannot drift.
func RestoreBody(paths []string) (map[string]any, error) {
	if err := checkBins(paths); err != nil {
		return nil, err
	}
	return map[string]any{"paths": cleanStrings(paths)}, nil
}

// Restore puts files back where they were deleted from. UGOS takes no
// destination and no rule for a name that is taken.
func Restore(ctx context.Context, c *client.Client, paths []string) error {
	body, err := RestoreBody(paths)
	if err != nil {
		return err
	}
	return c.Post(ctx, "/v1/filemgr/restoreRecycle", body, nil)
}

// EmptyBody validates the paths and builds the empty body for named bins.
func EmptyBody(paths []string) (map[string]any, error) {
	if err := checkBins(paths); err != nil {
		return nil, err
	}
	return map[string]any{"paths": cleanStrings(paths)}, nil
}

// Empty empties the named #recycle folders. Use EmptyPlace to empty a whole
// root. The files are deleted for good, so force must be true.
func Empty(ctx context.Context, c *client.Client, paths []string, force bool) error {
	body, err := EmptyBody(paths)
	if err != nil {
		return err
	}
	if !force {
		return &validate.Error{Fields: []validate.FieldError{{Field: "force", Msg: "emptying a recycle bin deletes its files for good"}}}
	}
	return c.Post(ctx, "/v1/filemgr/emptyRecycleBin", body, nil)
}

// EmptyPlace empties a whole root. The files are deleted for good, so force
// must be true.
func EmptyPlace(ctx context.Context, c *client.Client, place Place, force bool) error {
	body, err := EmptyPlaceBody(place)
	if err != nil {
		return err
	}
	if !force {
		return &validate.Error{Fields: []validate.FieldError{{Field: "force", Msg: "emptying a recycle bin deletes its files for good"}}}
	}
	return c.Post(ctx, "/v1/filemgr/emptyRecycleBin", body, nil)
}

// EmptyPlaceBody validates a root and builds the whole-root empty body.
func EmptyPlaceBody(place Place) (map[string]any, error) {
	switch place {
	case PlacePersonal, PlaceCommon, PlaceUsers:
	default:
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "place", Msg: "must be 2 (personal), 3 (common), or 4 (users)"}}}
	}
	return map[string]any{"paths": []string{}, "root_type": int(place)}, nil
}

// DeleteForeverBody validates the paths and builds the permanent-delete
// body.
func DeleteForeverBody(paths []string) (map[string]any, error) {
	if err := checkBins(paths); err != nil {
		return nil, err
	}
	return map[string]any{"paths": cleanStrings(paths), "forever": true}, nil
}

// DeleteForever deletes files in a bin permanently. The paths must be inside
// a bin and force must be true: the same call on a live path deletes live
// files.
func DeleteForever(ctx context.Context, c *client.Client, paths []string, force bool) error {
	body, err := DeleteForeverBody(paths)
	if err != nil {
		return err
	}
	if !force {
		return &validate.Error{Fields: []validate.FieldError{{Field: "force", Msg: "deleting from a recycle bin cannot be undone"}}}
	}
	return c.Post(ctx, "/v2/filemgr/delPaths", body, nil)
}

// cleanStrings trims the values and drops the empty ones.
func cleanStrings(values []string) []string {
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			cleaned = append(cleaned, value)
		}
	}
	return cleaned
}

// PlanTarget is one share or user covered by a cleanup plan.
type PlanTarget struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Plan is one scheduled cleanup plan (GET /v1/filemgr/taskPlanList).
type Plan struct {
	ID              int          `json:"id"`
	TaskName        string       `json:"task_name"`
	DefaultTaskName string       `json:"default_task_name"`
	CleaningType    int          `json:"cleaning_type"`
	IsSelectAll     bool         `json:"is_select_all"`
	Shares          []PlanTarget `json:"shares"`
	Users           []PlanTarget `json:"users"`
	FirstRunTime    int64        `json:"first_run_time"`
	Interval        int          `json:"interval"`
	IntervalUnit    int          `json:"interval_unit"`
	DynamicTaskTime string       `json:"dynamic_task_time"`
	NextTime        int64        `json:"next_time"`
}

// Choices are the bins a plan can still take (GET /v1/filemgr/shares).
type Choices struct {
	Shares []PlanTarget `json:"share"`
	Users  []PlanTarget `json:"user"`
}

// Kind selects a plan's cleaning type.
type Kind int

const (
	// KindRetention deletes what is older than a number of days, every day at
	// the plan's time of day.
	KindRetention Kind = 1
	// KindTimed empties the bins on a fixed schedule.
	KindTimed Kind = 2
)

// PlanSpec is a plan to create or replace.
type PlanSpec struct {
	Name     string
	Kind     Kind
	Time     string // HH:MM:SS
	All      bool
	Shares   []int
	Users    []int
	Days     int   // KindRetention: 1 to 365
	FirstRun int64 // KindTimed: Unix seconds, in the future
	Every    int   // KindTimed: 1 to 365
	Unit     int   // KindTimed: 4 days or 5 months
}

// Plans lists the cleanup plans.
func Plans(ctx context.Context, c *client.Client) ([]Plan, error) {
	var out struct {
		Result []Plan `json:"result"`
	}
	if err := c.Get(ctx, "/v1/filemgr/taskPlanList", nil, &out); err != nil {
		return nil, err
	}
	return out.Result, nil
}

// PlanChoices fetches the bins a plan can still take.
func PlanChoices(ctx context.Context, c *client.Client) (*Choices, error) {
	var out Choices
	query := url.Values{"is_dynamic": {"false"}, "is_timer": {"false"}}
	if err := c.Get(ctx, "/v1/filemgr/shares", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// checkTime validates the HH:MM:SS time of day.
func checkTime(value string) error {
	parts := strings.Split(value, ":")
	if len(parts) != 3 {
		return &validate.Error{Fields: []validate.FieldError{{Field: "time", Msg: "must be HH:MM:SS"}}}
	}
	limits := []int{23, 59, 59}
	for i, part := range parts {
		if len(part) != 2 {
			return &validate.Error{Fields: []validate.FieldError{{Field: "time", Msg: "must be HH:MM:SS"}}}
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || n > limits[i] {
			return &validate.Error{Fields: []validate.FieldError{{Field: "time", Msg: "must be HH:MM:SS"}}}
		}
	}
	return nil
}

// planBody builds the plan body.
func planBody(spec PlanSpec, now int64, id int) (map[string]any, error) {
	if err := checkTime(spec.Time); err != nil {
		return nil, err
	}
	if !spec.All && len(spec.Shares) == 0 && len(spec.Users) == 0 {
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "targets", Msg: "a plan covers every bin or names shares or users"}}}
	}
	for _, id := range spec.Shares {
		if id <= 0 {
			return nil, &validate.Error{Fields: []validate.FieldError{{Field: "share_ids", Msg: "must contain positive ids"}}}
		}
	}
	for _, id := range spec.Users {
		if id <= 0 {
			return nil, &validate.Error{Fields: []validate.FieldError{{Field: "user_ids", Msg: "must contain positive ids"}}}
		}
	}
	cleaningType := int(spec.Kind)
	var interval, unit int
	var first int64
	switch spec.Kind {
	case KindRetention:
		if spec.Days < 1 || spec.Days > 365 {
			return nil, &validate.Error{Fields: []validate.FieldError{{Field: "days", Msg: "must be 1 to 365"}}}
		}
		interval, unit, first = spec.Days, 4, now+int64(spec.Days)*86400
	case KindTimed:
		if spec.FirstRun <= now {
			return nil, &validate.Error{Fields: []validate.FieldError{{Field: "first_run", Msg: "must be in the future"}}}
		}
		if spec.Unit != 4 && spec.Unit != 5 {
			return nil, &validate.Error{Fields: []validate.FieldError{{Field: "unit", Msg: "must be 4 (days) or 5 (months)"}}}
		}
		if spec.Every < 1 || spec.Every > 365 {
			return nil, &validate.Error{Fields: []validate.FieldError{{Field: "every", Msg: "must be 1 to 365"}}}
		}
		interval, unit, first = spec.Every, spec.Unit, spec.FirstRun
	default:
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "kind", Msg: "must be 1 (retention) or 2 (timed)"}}}
	}
	body := map[string]any{
		"task_name":         strings.TrimSpace(spec.Name),
		"cleaning_type":     cleaningType,
		"interval":          interval,
		"interval_unit":     unit,
		"dynamic_task_time": spec.Time,
		"first_run_time":    first,
		"is_select_all":     spec.All,
		"share_ids":         intsOrEmpty(spec.All, spec.Shares),
		"user_ids":          intsOrEmpty(spec.All, spec.Users),
	}
	if id > 0 {
		body["id"] = id
	}
	return body, nil
}

// PlanBody builds the request body a plan create or edit sends, applying the
// same validation as AddPlan and EditPlan. CLI and MCP dry-runs use it so the
// preview and the live request cannot drift.
func PlanBody(spec PlanSpec, now int64, id int) (map[string]any, error) {
	return planBody(spec, now, id)
}

// intsOrEmpty returns the ids, or an empty list when the plan covers all.
func intsOrEmpty(all bool, ids []int) []int {
	if all {
		return []int{}
	}
	return ids
}

// AddPlan creates a plan and returns it. While a plan for every bin exists,
// UGOS refuses another plan (1359), so AddPlan checks for that first.
func AddPlan(ctx context.Context, c *client.Client, spec PlanSpec, now int64) (*Plan, error) {
	body, err := planBody(spec, now, 0)
	if err != nil {
		return nil, err
	}
	existing, err := Plans(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, plan := range existing {
		if plan.IsSelectAll {
			return nil, &validate.Error{Fields: []validate.FieldError{{Field: "plan", Msg: "a plan for every bin exists; edit that one instead"}}}
		}
	}
	before := make(map[int]struct{}, len(existing))
	for _, plan := range existing {
		before[plan.ID] = struct{}{}
	}
	if err := c.Post(ctx, "/v1/filemgr/addPlan", body, nil); err != nil {
		return nil, err
	}
	after, err := Plans(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, plan := range after {
		if _, ok := before[plan.ID]; !ok {
			p := plan
			return &p, nil
		}
	}
	return nil, fmt.Errorf("recyclebin: UGOS accepted the request but no plan was created")
}

// EditPlan replaces a plan.
func EditPlan(ctx context.Context, c *client.Client, id int, spec PlanSpec, now int64) (*Plan, error) {
	if id <= 0 {
		return nil, &validate.Error{Fields: []validate.FieldError{{Field: "id", Msg: "must be a positive integer"}}}
	}
	body, err := planBody(spec, now, id)
	if err != nil {
		return nil, err
	}
	existing, err := Plans(ctx, c)
	if err != nil {
		return nil, err
	}
	found := false
	for _, plan := range existing {
		if plan.ID == id {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("recyclebin: there is no plan %d", id)
	}
	if err := c.Post(ctx, "/v1/filemgr/editScheduledTask", body, nil); err != nil {
		return nil, err
	}
	after, err := Plans(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, plan := range after {
		if plan.ID == id {
			p := plan
			return &p, nil
		}
	}
	return nil, fmt.Errorf("recyclebin: UGOS accepted the request but the plan is gone")
}

// RemovePlan deletes a plan. The bins and their files stay.
func RemovePlan(ctx context.Context, c *client.Client, id int) error {
	if id <= 0 {
		return &validate.Error{Fields: []validate.FieldError{{Field: "id", Msg: "must be a positive integer"}}}
	}
	plans, err := Plans(ctx, c)
	if err != nil {
		return err
	}
	found := false
	for _, plan := range plans {
		if plan.ID == id {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("recyclebin: there is no plan %d", id)
	}
	path := fmt.Sprintf("/v1/filemgr/rmPlan?id=%d", id)
	return c.Delete(ctx, path, nil, nil)
}
