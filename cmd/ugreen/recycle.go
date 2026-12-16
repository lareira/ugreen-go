package main

// Recycle Bin CLI commands (issue #25): the settings switches, the share and
// user bins, the files in a bin, restore, permanent delete, empty, and the
// scheduled cleanup plans. The destructive actions require --force.

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/lareira/ugreen-go/recyclebin"
	"github.com/spf13/cobra"
)

func newRecycleCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "recycle",
		Short: "Recycle Bin: bins, files, restore, empty, and cleanup plans",
	}
	cmd.AddCommand(
		newRecycleStatusCmd(a),
		newRecycleConfigCmd(a),
		newRecycleListCmd(a),
		newRecycleFilesCmd(a),
		newRecycleRestoreCmd(a),
		newRecycleEmptyCmd(a),
		newRecycleDeleteCmd(a),
		newRecycleSwitchCmd(a, true),
		newRecycleSwitchCmd(a, false),
		newRecyclePlanCmd(a),
	)
	return cmd
}

func recycleReadOnlyErr(command string) error {
	return fmt.Errorf("--dry-run applies to mutating commands only; '%s' sends no request", command)
}

// recycleConfigResult is the output of "ugreen recycle status".
type recycleConfigResult struct {
	Desktop bool `json:"desktop_recycle"`
	Folder  bool `json:"dir_recycle"`
}

func (r recycleConfigResult) String() string {
	return fmt.Sprintf("desktop recycle: %t\nfolder recycle: %t", r.Desktop, r.Folder)
}

func newRecycleStatusCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the recycle bin switches",
		Long:  `Shows the desktop and folder recycle bin switches (GET /v1/filemgr/getRecycleConf).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return recycleReadOnlyErr("recycle status")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			cfg, err := recyclebin.Config(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(recycleConfigResult{Desktop: cfg.DesktopRecycle, Folder: cfg.DirRecycle})
		},
	}
}

func newRecycleConfigCmd(a *app) *cobra.Command {
	var desktop, folder int
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Change the recycle bin switches",
		Long: `Changes the desktop and/or folder recycle bin switches (POST
/v1/filemgr/setRecycleConf). --desktop and --folder are 1 (on) or 0
(off); omit one to leave it unchanged.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			var desktopPtr, folderPtr *bool
			if cmd.Flags().Changed("desktop") {
				if desktop != 0 && desktop != 1 {
					return fmt.Errorf("--desktop must be 0 or 1, got %d", desktop)
				}
				v := desktop != 0
				desktopPtr = &v
			}
			if cmd.Flags().Changed("folder") {
				if folder != 0 && folder != 1 {
					return fmt.Errorf("--folder must be 0 or 1, got %d", folder)
				}
				v := folder != 0
				folderPtr = &v
			}
			if desktopPtr == nil && folderPtr == nil {
				return errors.New("name --desktop or --folder to change")
			}
			if a.dryRun {
				requests := make([]requestPreview, 0, 2)
				if desktopPtr != nil {
					requests = append(requests, requestPreview{
						Method: http.MethodPost, Path: "/v1/filemgr/setRecycleConf",
						Body: map[string]any{"desktop_recycle": *desktopPtr},
					})
				}
				if folderPtr != nil {
					requests = append(requests, requestPreview{
						Method: http.MethodPost, Path: "/v1/filemgr/setRecycleConf",
						Body: map[string]any{"dir_recycle": *folderPtr},
					})
				}
				return a.previewRequests(requests)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			cfg, err := recyclebin.SetConfig(cmd.Context(), c, desktopPtr, folderPtr)
			if err != nil {
				return err
			}
			return a.printResult(recycleConfigResult{Desktop: cfg.DesktopRecycle, Folder: cfg.DirRecycle})
		},
	}
	cmd.Flags().IntVar(&desktop, "desktop", -1, "desktop recycle bin: 1 on, 0 off")
	cmd.Flags().IntVar(&folder, "folder", -1, "folder recycle bin: 1 on, 0 off")
	return cmd
}

// recycleBinsResult is the output of "ugreen recycle list".
type recycleBinsResult struct {
	Shares []recyclebin.Bin `json:"shares"`
	Users  []recyclebin.Bin `json:"users"`
}

func (r recycleBinsResult) String() string {
	if len(r.Shares)+len(r.Users) == 0 {
		return "no recycle bins"
	}
	var b strings.Builder
	for _, bin := range append(append([]recyclebin.Bin{}, r.Shares...), r.Users...) {
		state := "on"
		if !bin.Status {
			state = "off"
		}
		files := "empty"
		if bin.RecycleNotEmpty {
			files = "files"
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\n", bin.Name, bin.Path, state, files)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newRecycleListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the share and user recycle bins",
		Long:  `Lists the recycle bins of every share and user (GET /v2/filemgr/getRecycleList).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return recycleReadOnlyErr("recycle list")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			bins, err := recyclebin.Bins(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(recycleBinsResult{Shares: bins.Shares, Users: bins.Users})
		},
	}
}

// recycleFilesResult is the output of "ugreen recycle files".
type recycleFilesResult struct {
	Path  string            `json:"path"`
	Files []recyclebin.File `json:"files"`
}

func (r recycleFilesResult) String() string {
	if len(r.Files) == 0 {
		return "no files in the recycle bin"
	}
	var b strings.Builder
	for _, f := range r.Files {
		kind := "file"
		if f.IsDir() {
			kind = "folder"
		}
		fmt.Fprintf(&b, "%s\t%s\t%d\t%s\n", f.Name, kind, f.Size, f.Path)
	}
	fmt.Fprintf(&b, "%d entries", len(r.Files))
	return b.String()
}

func newRecycleFilesCmd(a *app) *cobra.Command {
	var place string
	cmd := &cobra.Command{
		Use:   "files [path]",
		Short: "List a recycle bin's files",
		Long: `Lists a folder inside a bin (POST /v2/filemgr/getDirFileListV2
with is_access_recycle) or, without a path, the bins of a root selected by
--place (personal, common, or users).`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return recycleReadOnlyErr("recycle files")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if len(args) == 1 {
				files, err := recyclebin.ListAt(cmd.Context(), c, args[0])
				if err != nil {
					return err
				}
				return a.printResult(recycleFilesResult{Path: args[0], Files: files})
			}
			p, err := recyclebin.ParsePlace(place)
			if err != nil {
				return err
			}
			files, err := recyclebin.List(cmd.Context(), c, p)
			if err != nil {
				return err
			}
			return a.printResult(recycleFilesResult{Path: p.String(), Files: files})
		},
	}
	cmd.Flags().StringVar(&place, "place", "common", "root without a path: personal, common, or users")
	return cmd
}

// recycleActionResult is the output of a recycle destructive action.
type recycleActionResult struct {
	Action string   `json:"action"`
	Paths  []string `json:"paths,omitempty"`
	Done   bool     `json:"done"`
}

func (r recycleActionResult) String() string {
	if len(r.Paths) == 0 {
		return r.Action
	}
	return fmt.Sprintf("%s %d path(s)", r.Action, len(r.Paths))
}

func newRecycleRestoreCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "restore <path>...",
		Short: "Restore files to where they were deleted from",
		Long:  `Restores files inside a recycle bin (POST /v1/filemgr/restoreRecycle).`,
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				body, err := recyclebin.RestoreBody(args)
				if err != nil {
					return err
				}
				return a.previewRequest(http.MethodPost, "/v1/filemgr/restoreRecycle", body)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := recyclebin.Restore(cmd.Context(), c, args); err != nil {
				return err
			}
			return a.printResult(recycleActionResult{Action: "restored", Paths: args, Done: true})
		},
	}
}

func newRecycleEmptyCmd(a *app) *cobra.Command {
	var place string
	var force bool
	cmd := &cobra.Command{
		Use:   "empty [path]...",
		Short: "Empty recycle bins for good",
		Long: `Empties the named #recycle folders, or a whole root with --place
(POST /v1/filemgr/emptyRecycleBin). The files are deleted for good, so
--force is required.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !force {
				return errors.New("emptying a recycle bin deletes its files for good; pass --force")
			}
			if a.dryRun {
				var (
					body map[string]any
					err  error
				)
				if len(args) > 0 {
					body, err = recyclebin.EmptyBody(args)
				} else {
					p, parseErr := recyclebin.ParsePlace(place)
					if parseErr != nil {
						return parseErr
					}
					body, err = recyclebin.EmptyPlaceBody(p)
				}
				if err != nil {
					return err
				}
				return a.previewRequest(http.MethodPost, "/v1/filemgr/emptyRecycleBin", body)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if len(args) > 0 {
				err = recyclebin.Empty(cmd.Context(), c, args, true)
			} else {
				p, parseErr := recyclebin.ParsePlace(place)
				if parseErr != nil {
					return parseErr
				}
				err = recyclebin.EmptyPlace(cmd.Context(), c, p, true)
			}
			if err != nil {
				return err
			}
			return a.printResult(recycleActionResult{Action: "emptied", Paths: args, Done: true})
		},
	}
	cmd.Flags().StringVar(&place, "place", "common", "root to empty without paths: personal, common, or users")
	cmd.Flags().BoolVar(&force, "force", false, "confirm the permanent deletion")
	return cmd
}

func newRecycleDeleteCmd(a *app) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "delete <path>...",
		Short: "Delete files in a recycle bin for good",
		Long: `Deletes files inside a #recycle folder for good (POST
/v2/filemgr/delPaths with forever). --force is required.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !force {
				return errors.New("deleting from a recycle bin cannot be undone; pass --force")
			}
			if a.dryRun {
				body, err := recyclebin.DeleteForeverBody(args)
				if err != nil {
					return err
				}
				return a.previewRequest(http.MethodPost, "/v2/filemgr/delPaths", body)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := recyclebin.DeleteForever(cmd.Context(), c, args, true); err != nil {
				return err
			}
			return a.printResult(recycleActionResult{Action: "deleted", Paths: args, Done: true})
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "confirm the permanent deletion")
	return cmd
}

func newRecycleSwitchCmd(a *app, on bool) *cobra.Command {
	var adminOnly, force bool
	action := "enable"
	if !on {
		action = "disable"
	}
	cmd := &cobra.Command{
		Use:   action + " <name>",
		Short: action + " a recycle bin",
		Long:  fmt.Sprintf(`Switches a share's or user's recycle bin %s (POST /v1/filemgr/switchRecycle).`, action),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				body := map[string]any{"path": args[0], "status": on}
				if cmd.Flags().Changed("admin-only") {
					body["allow_only_admin_recycle"] = adminOnly
				}
				return a.previewRequest(http.MethodPost, "/v1/filemgr/switchRecycle", body)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			var admin *bool
			if cmd.Flags().Changed("admin-only") {
				admin = &adminOnly
			}
			bin, err := recyclebin.Switch(cmd.Context(), c, args[0], on, admin, force)
			if err != nil {
				return err
			}
			return a.printResult(recycleBinsResult{Shares: []recyclebin.Bin{*bin}})
		},
	}
	cmd.Flags().BoolVar(&adminOnly, "admin-only", false, "only administrators may see a share's deleted files")
	cmd.Flags().BoolVar(&force, "force", false, "switch off even if the bin holds files")
	return cmd
}

func newRecyclePlanCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "List, add, edit, and remove cleanup plans",
	}
	cmd.AddCommand(
		newRecyclePlanListCmd(a),
		newRecyclePlanChoicesCmd(a),
		newRecyclePlanAddCmd(a, false),
		newRecyclePlanAddCmd(a, true),
		newRecyclePlanRemoveCmd(a),
	)
	return cmd
}

// recyclePlansResult is the output of "ugreen recycle plan list".
type recyclePlansResult struct {
	Plans []recyclebin.Plan `json:"plans"`
}

func (r recyclePlansResult) String() string {
	if len(r.Plans) == 0 {
		return "no cleanup plans"
	}
	var b strings.Builder
	for _, p := range r.Plans {
		scope := "selected bins"
		if p.IsSelectAll {
			scope = "every bin"
		}
		fmt.Fprintf(&b, "%d\t%s\ttype %d\tevery %d/%d\t%s\n", p.ID, p.TaskName, p.CleaningType, p.Interval, p.IntervalUnit, scope)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newRecyclePlanListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the cleanup plans",
		Long:  `Lists the scheduled cleanup plans (GET /v1/filemgr/taskPlanList).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return recycleReadOnlyErr("recycle plan list")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			plans, err := recyclebin.Plans(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(recyclePlansResult{Plans: plans})
		},
	}
}

// recycleChoicesResult is the output of "ugreen recycle plan choices".
type recycleChoicesResult struct {
	Shares []recyclebin.PlanTarget `json:"shares"`
	Users  []recyclebin.PlanTarget `json:"users"`
}

func (r recycleChoicesResult) String() string {
	var b strings.Builder
	for _, s := range r.Shares {
		fmt.Fprintf(&b, "share\t%d\t%s\n", s.ID, s.Name)
	}
	for _, u := range r.Users {
		fmt.Fprintf(&b, "user\t%d\t%s\n", u.ID, u.Name)
	}
	if b.Len() == 0 {
		return "no plan targets"
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newRecyclePlanChoicesCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "choices",
		Short: "List the bins a plan can take",
		Long:  `Lists the shares and users available as plan targets (GET /v1/filemgr/shares).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return recycleReadOnlyErr("recycle plan choices")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			choices, err := recyclebin.PlanChoices(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(recycleChoicesResult{Shares: choices.Shares, Users: choices.Users})
		},
	}
}

func newRecyclePlanAddCmd(a *app, edit bool) *cobra.Command {
	var name, timeOfDay, kind string
	var days, every, unit, id, firstRun int
	var all bool
	var shares, users []int
	use := "add"
	short := "Add a cleanup plan"
	if edit {
		use = "edit <id>"
		short = "Replace a cleanup plan"
	}
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Long: `Creates or replaces a scheduled cleanup plan. --kind retention
deletes files older than --days every day at --time; --kind timed empties
the bins every --every days (--unit 4) or months (--unit 5) starting at
--first-run. --all covers every bin; otherwise name --share/--user.`,
		Args: func(cmd *cobra.Command, args []string) error {
			if edit {
				return cobra.ExactArgs(1)(cmd, args)
			}
			return cobra.NoArgs(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if edit {
				n, err := parsePositiveInt(args[0], "id")
				if err != nil {
					return err
				}
				id = n
			}
			spec := recyclebin.PlanSpec{
				Name: name, Time: timeOfDay, All: all, Shares: shares, Users: users,
				Days: days, Every: every, Unit: unit,
			}
			switch strings.ToLower(strings.TrimSpace(kind)) {
			case "retention":
				spec.Kind = recyclebin.KindRetention
			case "timed":
				spec.Kind = recyclebin.KindTimed
				if firstRun > 0 {
					spec.FirstRun = int64(firstRun)
				}
			default:
				return fmt.Errorf("unknown plan kind %q (use retention or timed)", kind)
			}
			if a.dryRun {
				body, err := recyclebin.PlanBody(spec, time.Now().Unix(), id)
				if err != nil {
					return err
				}
				endpoint := "/v1/filemgr/addPlan"
				if edit {
					endpoint = "/v1/filemgr/editScheduledTask"
				}
				return a.previewRequest(http.MethodPost, endpoint, body)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			var plan *recyclebin.Plan
			if edit {
				plan, err = recyclebin.EditPlan(cmd.Context(), c, id, spec, time.Now().Unix())
			} else {
				plan, err = recyclebin.AddPlan(cmd.Context(), c, spec, time.Now().Unix())
			}
			if err != nil {
				return err
			}
			return a.printResult(recyclePlansResult{Plans: []recyclebin.Plan{*plan}})
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "plan label")
	cmd.Flags().StringVar(&kind, "kind", "retention", "plan kind: retention or timed")
	cmd.Flags().StringVar(&timeOfDay, "time", "12:00:00", "time of day, HH:MM:SS")
	cmd.Flags().IntVar(&days, "days", 30, "retention days (1 to 365)")
	cmd.Flags().IntVar(&every, "every", 1, "timed interval (1 to 365)")
	cmd.Flags().IntVar(&unit, "unit", 4, "timed unit: 4 days or 5 months")
	cmd.Flags().IntVar(&firstRun, "first-run", 0, "timed first run, Unix seconds")
	cmd.Flags().BoolVar(&all, "all", false, "cover every bin")
	cmd.Flags().IntSliceVar(&shares, "share", nil, "share id to cover (repeatable)")
	cmd.Flags().IntSliceVar(&users, "user", nil, "user id to cover (repeatable)")
	return cmd
}

func newRecyclePlanRemoveCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "remove <id>",
		Short: "Delete a cleanup plan",
		Long:  `Deletes a cleanup plan (DELETE /v1/filemgr/rmPlan). The bins and their files stay.`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parsePositiveInt(args[0], "id")
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodDelete, fmt.Sprintf("/v1/filemgr/rmPlan?id=%d", id), map[string]any{})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := recyclebin.RemovePlan(cmd.Context(), c, id); err != nil {
				return err
			}
			return a.printResult(recycleActionResult{Action: "removed plan", Done: true})
		},
	}
}
