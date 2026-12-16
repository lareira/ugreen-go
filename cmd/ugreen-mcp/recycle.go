package main

// Recycle Bin MCP tools (issue #25): the settings switches, bins, files,
// restore, permanent delete, empty, and the scheduled cleanup plans. The
// destructive tools require force. The tools are named ugreen_recycle_<action>
// and mirror the CLI.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/recyclebin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func addRecycleTools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_status",
		Description: "Show the desktop and folder recycle bin switches.",
	}, u.recycleStatus)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_config",
		Description: "Change the desktop and/or folder recycle bin switches.",
	}, u.recycleConfig)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_bins",
		Description: "List the recycle bins of every share and user.",
	}, u.recycleBins)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_files",
		Description: "List a folder inside a recycle bin, or the bins of a root (personal, common, users).",
	}, u.recycleFiles)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_restore",
		Description: "Restore files inside a recycle bin to where they were deleted from.",
	}, u.recycleRestore)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_empty",
		Description: "Empty recycle bins for good. name paths, or a whole root; force is required.",
	}, u.recycleEmpty)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_delete",
		Description: "Delete files inside a recycle bin for good. force is required.",
	}, u.recycleDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_switch",
		Description: "Turn a share's or user's recycle bin on or off. Turning off a non-empty bin needs force.",
	}, u.recycleSwitch)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_plans",
		Description: "List the scheduled cleanup plans.",
	}, u.recyclePlans)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_plan_choices",
		Description: "List the shares and users available as plan targets.",
	}, u.recyclePlanChoices)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_plan_add",
		Description: "Create a scheduled cleanup plan.",
	}, u.recyclePlanAdd)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_plan_edit",
		Description: "Replace a scheduled cleanup plan.",
	}, u.recyclePlanEdit)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_recycle_plan_remove",
		Description: "Delete a scheduled cleanup plan. The bins and their files stay.",
	}, u.recyclePlanRemove)
}

func (u *ugreenServer) recycleStatus(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	cfg, err := recyclebin.Config(ctx, u.c)
	if err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"desktop_recycle": cfg.DesktopRecycle, "dir_recycle": cfg.DirRecycle}), nil, nil
}

type recycleConfigArgs struct {
	Desktop *bool `json:"desktop,omitempty" jsonschema:"Desktop recycle bin switch"`
	Folder  *bool `json:"folder,omitempty" jsonschema:"Folder recycle bin switch"`
}

func (u *ugreenServer) recycleConfig(ctx context.Context, _ *mcp.CallToolRequest, args recycleConfigArgs) (*mcp.CallToolResult, any, error) {
	cfg, err := recyclebin.SetConfig(ctx, u.c, args.Desktop, args.Folder)
	if err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"desktop_recycle": cfg.DesktopRecycle, "dir_recycle": cfg.DirRecycle}), nil, nil
}

func (u *ugreenServer) recycleBins(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	bins, err := recyclebin.Bins(ctx, u.c)
	if err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"shares": bins.Shares, "users": bins.Users}), nil, nil
}

type recycleFilesArgs struct {
	Path  string `json:"path,omitempty" jsonschema:"Folder inside a recycle bin (must contain #recycle)"`
	Place string `json:"place,omitempty" jsonschema:"Root without a path: personal, common (default), or users"`
}

func (u *ugreenServer) recycleFiles(ctx context.Context, _ *mcp.CallToolRequest, args recycleFilesArgs) (*mcp.CallToolResult, any, error) {
	if strings.TrimSpace(args.Path) != "" {
		files, err := recyclebin.ListAt(ctx, u.c, args.Path)
		if err != nil {
			return nil, nil, recycleErr(err)
		}
		return jsonResult(map[string]any{"path": args.Path, "files": files}), nil, nil
	}
	p, err := recyclebin.ParsePlace(args.Place)
	if err != nil {
		return nil, nil, err
	}
	files, err := recyclebin.List(ctx, u.c, p)
	if err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"place": p.String(), "files": files}), nil, nil
}

type recyclePathsArgs struct {
	Paths []string `json:"paths" jsonschema:"Paths inside a recycle bin"`
}

func (u *ugreenServer) recycleRestore(ctx context.Context, _ *mcp.CallToolRequest, args recyclePathsArgs) (*mcp.CallToolResult, any, error) {
	if err := recyclebin.Restore(ctx, u.c, args.Paths); err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"paths": args.Paths, "restored": true}), nil, nil
}

type recycleEmptyArgs struct {
	Paths []string `json:"paths,omitempty" jsonschema:"#recycle folders to empty; empty to use place"`
	Place string   `json:"place,omitempty" jsonschema:"Root to empty: personal, common, or users"`
	Force bool     `json:"force" jsonschema:"Confirm the permanent deletion"`
}

func (u *ugreenServer) recycleEmpty(ctx context.Context, _ *mcp.CallToolRequest, args recycleEmptyArgs) (*mcp.CallToolResult, any, error) {
	if !args.Force {
		return nil, nil, errors.New("emptying a recycle bin deletes its files for good; pass force")
	}
	if len(args.Paths) > 0 {
		if err := recyclebin.Empty(ctx, u.c, args.Paths, true); err != nil {
			return nil, nil, recycleErr(err)
		}
		return jsonResult(map[string]any{"paths": args.Paths, "emptied": true}), nil, nil
	}
	p, err := recyclebin.ParsePlace(args.Place)
	if err != nil {
		return nil, nil, err
	}
	if err := recyclebin.EmptyPlace(ctx, u.c, p, true); err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"place": p.String(), "emptied": true}), nil, nil
}

type recycleDeleteArgs struct {
	Paths []string `json:"paths" jsonschema:"Paths inside a recycle bin"`
	Force bool     `json:"force" jsonschema:"Confirm the permanent deletion"`
}

func (u *ugreenServer) recycleDelete(ctx context.Context, _ *mcp.CallToolRequest, args recycleDeleteArgs) (*mcp.CallToolResult, any, error) {
	if !args.Force {
		return nil, nil, errors.New("deleting from a recycle bin cannot be undone; pass force")
	}
	if err := recyclebin.DeleteForever(ctx, u.c, args.Paths, true); err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"paths": args.Paths, "deleted": true}), nil, nil
}

type recycleSwitchArgs struct {
	Name      string `json:"name" jsonschema:"Share or user name (or bin path)"`
	On        bool   `json:"on" jsonschema:"Turn the bin on or off"`
	AdminOnly *bool  `json:"admin_only,omitempty" jsonschema:"Only administrators see a share's deleted files"`
	Force     bool   `json:"force,omitempty" jsonschema:"Switch off even if the bin holds files"`
}

func (u *ugreenServer) recycleSwitch(ctx context.Context, _ *mcp.CallToolRequest, args recycleSwitchArgs) (*mcp.CallToolResult, any, error) {
	bin, err := recyclebin.Switch(ctx, u.c, args.Name, args.On, args.AdminOnly, args.Force)
	if err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"bin": bin}), nil, nil
}

func (u *ugreenServer) recyclePlans(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	plans, err := recyclebin.Plans(ctx, u.c)
	if err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"plans": plans}), nil, nil
}

func (u *ugreenServer) recyclePlanChoices(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	choices, err := recyclebin.PlanChoices(ctx, u.c)
	if err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"shares": choices.Shares, "users": choices.Users}), nil, nil
}

type recyclePlanArgs struct {
	ID       int    `json:"id,omitempty" jsonschema:"Plan id (edit and remove)"`
	Name     string `json:"name,omitempty" jsonschema:"Plan label"`
	Kind     string `json:"kind,omitempty" jsonschema:"retention (default) or timed"`
	Time     string `json:"time,omitempty" jsonschema:"Time of day, HH:MM:SS (default 12:00:00)"`
	Days     int    `json:"days,omitempty" jsonschema:"Retention days, 1 to 365"`
	Every    int    `json:"every,omitempty" jsonschema:"Timed interval, 1 to 365"`
	Unit     int    `json:"unit,omitempty" jsonschema:"Timed unit: 4 days or 5 months"`
	FirstRun int64  `json:"first_run,omitempty" jsonschema:"Timed first run, Unix seconds, in the future"`
	All      bool   `json:"all,omitempty" jsonschema:"Cover every bin"`
	Shares   []int  `json:"shares,omitempty" jsonschema:"Share ids to cover"`
	Users    []int  `json:"users,omitempty" jsonschema:"User ids to cover"`
}

func (a recyclePlanArgs) spec() (recyclebin.PlanSpec, error) {
	spec := recyclebin.PlanSpec{
		Name: a.Name, Time: a.Time, All: a.All, Shares: a.Shares, Users: a.Users,
		Days: a.Days, Every: a.Every, Unit: a.Unit, FirstRun: a.FirstRun,
	}
	if spec.Time == "" {
		spec.Time = "12:00:00"
	}
	switch strings.ToLower(strings.TrimSpace(a.Kind)) {
	case "", "retention":
		spec.Kind = recyclebin.KindRetention
		if spec.Days == 0 {
			spec.Days = 30
		}
	case "timed":
		spec.Kind = recyclebin.KindTimed
		if spec.Every == 0 {
			spec.Every = 1
		}
		if spec.Unit == 0 {
			spec.Unit = 4
		}
	default:
		return spec, errors.New("unknown plan kind (use retention or timed)")
	}
	return spec, nil
}

func (u *ugreenServer) recyclePlanAdd(ctx context.Context, _ *mcp.CallToolRequest, args recyclePlanArgs) (*mcp.CallToolResult, any, error) {
	spec, err := args.spec()
	if err != nil {
		return nil, nil, err
	}
	plan, err := recyclebin.AddPlan(ctx, u.c, spec, time.Now().Unix())
	if err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"plan": plan, "created": true}), nil, nil
}

func (u *ugreenServer) recyclePlanEdit(ctx context.Context, _ *mcp.CallToolRequest, args recyclePlanArgs) (*mcp.CallToolResult, any, error) {
	spec, err := args.spec()
	if err != nil {
		return nil, nil, err
	}
	plan, err := recyclebin.EditPlan(ctx, u.c, args.ID, spec, time.Now().Unix())
	if err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"plan": plan, "edited": true}), nil, nil
}

func (u *ugreenServer) recyclePlanRemove(ctx context.Context, _ *mcp.CallToolRequest, args recyclePlanArgs) (*mcp.CallToolResult, any, error) {
	if err := recyclebin.RemovePlan(ctx, u.c, args.ID); err != nil {
		return nil, nil, recycleErr(err)
	}
	return jsonResult(map[string]any{"id": args.ID, "removed": true}), nil, nil
}

func recycleErr(err error) error { return errors.New(client.ErrorString(err)) }
