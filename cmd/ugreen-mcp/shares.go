package main

// Shared-folders MCP tools (issue #15): list, get, create, update, delete,
// and the per-path access rules that reference users and groups. The tools
// are named ugreen_shares_<action> and mirror the CLI; update is
// read-modify-write, overlaying only the provided fields on the current
// settings, and permissions are changed with a dedicated tool so an update
// never drops an access rule.

import (
	"context"
	"errors"
	"strconv"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/shares"
	"github.com/lareira/ugreen-go/users"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// addShareTools registers the shared-folder tools on s.
func addShareTools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_shares_list",
		Description: "List the shared folders: id, name, path, filesystem, and Time Machine flag.",
	}, u.sharesList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_shares_get",
		Description: "Report one shared folder's settings by id.",
	}, u.sharesGet)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_shares_create",
		Description: "Create a shared folder on a volume. Access rules reference existing local users and groups by name.",
	}, u.sharesCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_shares_update",
		Description: "Update a shared folder's settings. Only id is required; the provided fields are overlaid on the current settings (read-modify-write).",
	}, u.sharesUpdate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_shares_delete",
		Description: "Delete a shared folder and its contents by id or absolute path. Password-protected; the password defaults to the configured login password.",
	}, u.sharesDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_shares_permissions",
		Description: "Report a shared folder's access rules by id or absolute path.",
	}, u.sharesPermissions)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_shares_set_permissions",
		Description: "Change a shared folder's access rules by id or absolute path. Only the rules passed are sent.",
	}, u.sharesSetPermissions)
}

// sharesList reports the shared folders.
func (u *ugreenServer) sharesList(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	list, err := shares.List(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"shares": list}), nil, nil
}

// sharesGetArgs are the arguments of ugreen_shares_get.
type sharesGetArgs struct {
	ID int `json:"id" jsonschema:"Share id"`
}

// sharesGet reports one share's settings.
func (u *ugreenServer) sharesGet(ctx context.Context, _ *mcp.CallToolRequest, args sharesGetArgs) (*mcp.CallToolResult, any, error) {
	info, err := shares.Get(ctx, u.c, args.ID)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(info), nil, nil
}

// sharesCreateArgs are the arguments of ugreen_shares_create. Pointer
// fields keep the web UI's defaults when the caller omits a flag.
type sharesCreateArgs struct {
	Name                  string              `json:"name" jsonschema:"Share name"`
	Volume                string              `json:"volume" jsonschema:"Volume to create the share on, e.g. /volume1"`
	Quota                 int64               `json:"quota,omitempty" jsonschema:"Quota in unit (0 = unlimited)"`
	Unit                  *int                `json:"unit,omitempty" jsonschema:"Quota unit: 0 MB, 1 GB, 2 TB"`
	DataCheck             *bool               `json:"data_check,omitempty" jsonschema:"Keep data checksums (btrfs)"`
	NetworkPlacesHide     *bool               `json:"network_places_hide,omitempty" jsonschema:"Hide the share from network browsing"`
	NoPermissionHide      *bool               `json:"no_permission_hide,omitempty" jsonschema:"Hide the share from users without access"`
	EnableRecycle         *bool               `json:"enable_recycle,omitempty" jsonschema:"Keep a recycle bin"`
	AllowOnlyAdminRecycle *bool               `json:"allow_only_admin_recycle,omitempty" jsonschema:"Only administrators may empty the recycle bin"`
	Permissions           []shares.Permission `json:"permissions,omitempty" jsonschema:"Initial access rules referencing users and groups"`
}

// sharesCreate creates a shared folder.
func (u *ugreenServer) sharesCreate(ctx context.Context, _ *mcp.CallToolRequest, args sharesCreateArgs) (*mcp.CallToolResult, any, error) {
	req := shares.NewCreateRequest(args.Volume, args.Name)
	req.Quota = args.Quota
	if args.Unit != nil {
		req.Unit = shares.Unit(*args.Unit)
	}
	if args.DataCheck != nil {
		req.DataCheck = *args.DataCheck
	}
	if args.NetworkPlacesHide != nil {
		req.NetworkPlacesHide = *args.NetworkPlacesHide
	}
	if args.NoPermissionHide != nil {
		req.NoPermissionHide = *args.NoPermissionHide
	}
	if args.EnableRecycle != nil {
		req.EnableRecycle = *args.EnableRecycle
	}
	if args.AllowOnlyAdminRecycle != nil {
		req.AllowOnlyAdminRecycle = *args.AllowOnlyAdminRecycle
	}
	req.Permissions = args.Permissions
	if err := req.Validate(); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	if hasShareUserRules(req.Permissions) {
		if err := resolveShareUserAdmins(ctx, u.c, req.Permissions); err != nil {
			return nil, nil, errors.New(client.ErrorString(err))
		}
	}
	created, err := shares.Create(ctx, u.c, req)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"created": true, "id": created.ID, "name": created.Name, "path": created.Path,
	}), nil, nil
}

// hasShareUserRules reports whether any rule references a user.
func hasShareUserRules(perms []shares.Permission) bool {
	for _, p := range perms {
		if p.Type == shares.PrincipalUser {
			return true
		}
	}
	return false
}

// resolveShareUserAdmins fills each user rule's is_admin flag from the
// account's role, as the web UI does when it builds a create body.
func resolveShareUserAdmins(ctx context.Context, c *client.Client, perms []shares.Permission) error {
	list, err := users.List(ctx, c)
	if err != nil {
		return err
	}
	admins := make(map[string]bool, len(list))
	for _, u := range list {
		admins[u.Username] = u.Role == users.RoleAdmin
	}
	shares.ResolveUserAdmins(perms, admins)
	return nil
}

// sharesUpdateArgs are the arguments of ugreen_shares_update. Only ID is
// required; pointer fields distinguish "absent" from an explicit value.
type sharesUpdateArgs struct {
	ID                int     `json:"id" jsonschema:"Share id"`
	Name              *string `json:"name,omitempty" jsonschema:"Share name"`
	Volume            *string `json:"volume,omitempty" jsonschema:"Volume the share lives on"`
	Quota             *int64  `json:"quota,omitempty" jsonschema:"Quota in unit (0 = unlimited)"`
	Unit              *int    `json:"unit,omitempty" jsonschema:"Quota unit: 0 MB, 1 GB, 2 TB"`
	DataCheck         *bool   `json:"data_check,omitempty" jsonschema:"Keep data checksums (btrfs)"`
	NetworkPlacesHide *bool   `json:"network_places_hide,omitempty" jsonschema:"Hide the share from network browsing"`
	NoPermissionHide  *bool   `json:"no_permission_hide,omitempty" jsonschema:"Hide the share from users without access"`
}

// sharesUpdate updates a share read-modify-write.
func (u *ugreenServer) sharesUpdate(ctx context.Context, _ *mcp.CallToolRequest, args sharesUpdateArgs) (*mcp.CallToolResult, any, error) {
	current, err := shares.Get(ctx, u.c, args.ID)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	req := shares.UpdateRequestFromInfo(*current)
	if args.Name != nil {
		req.Name = *args.Name
	}
	if args.Volume != nil {
		req.Volume = *args.Volume
	}
	if args.Quota != nil {
		req.Quota = *args.Quota
	}
	if args.Unit != nil {
		req.Unit = shares.Unit(*args.Unit)
	}
	if args.DataCheck != nil {
		req.DataCheck = *args.DataCheck
	}
	if args.NetworkPlacesHide != nil {
		req.NetworkPlacesHide = *args.NetworkPlacesHide
	}
	if args.NoPermissionHide != nil {
		req.NoPermissionHide = *args.NoPermissionHide
	}
	if err := shares.Update(ctx, u.c, args.ID, req); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"updated": true, "id": args.ID}), nil, nil
}

// sharesTargetArgs identify a share by id or absolute path.
type sharesTargetArgs struct {
	ID   int    `json:"id,omitempty" jsonschema:"Share id"`
	Path string `json:"path,omitempty" jsonschema:"Absolute share path, e.g. /volume1/media"`
}

// shareTarget turns a id-or-path argument into the target string
// shares.ResolvePath accepts.
func shareTarget(args sharesTargetArgs) (string, error) {
	if args.Path != "" {
		return args.Path, nil
	}
	if args.ID <= 0 {
		return "", errors.New("give a share id or an absolute path")
	}
	return strconv.Itoa(args.ID), nil
}

// sharesDeleteArgs are the arguments of ugreen_shares_delete.
type sharesDeleteArgs struct {
	sharesTargetArgs
	Password string `json:"password,omitempty" jsonschema:"Current NAS password (defaults to the configured login password)"`
}

// sharesDelete deletes a share and its contents.
func (u *ugreenServer) sharesDelete(ctx context.Context, _ *mcp.CallToolRequest, args sharesDeleteArgs) (*mcp.CallToolResult, any, error) {
	target, err := shareTarget(args.sharesTargetArgs)
	if err != nil {
		return nil, nil, err
	}
	path, err := shares.ResolvePath(ctx, u.c, target)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	password := args.Password
	if password == "" {
		password = u.pass
	}
	if err := shares.Delete(ctx, u.c, path, password); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"deleted": true, "path": path}), nil, nil
}

// sharesPermissions reports a share's access rules.
func (u *ugreenServer) sharesPermissions(ctx context.Context, _ *mcp.CallToolRequest, args sharesTargetArgs) (*mcp.CallToolResult, any, error) {
	target, err := shareTarget(args)
	if err != nil {
		return nil, nil, err
	}
	path, err := shares.ResolvePath(ctx, u.c, target)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	acl, err := shares.GetACL(ctx, u.c, path)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"path": path, "acl": acl}), nil, nil
}

// sharesSetPermissionsArgs are the arguments of
// ugreen_shares_set_permissions.
type sharesSetPermissionsArgs struct {
	sharesTargetArgs
	Permissions []shares.Permission `json:"permissions" jsonschema:"Access rules referencing users and groups; only these are changed"`
}

// sharesSetPermissions changes a share's access rules.
func (u *ugreenServer) sharesSetPermissions(ctx context.Context, _ *mcp.CallToolRequest, args sharesSetPermissionsArgs) (*mcp.CallToolResult, any, error) {
	if err := shares.ValidatePermissions(args.Permissions); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	target, err := shareTarget(args.sharesTargetArgs)
	if err != nil {
		return nil, nil, err
	}
	path, err := shares.ResolvePath(ctx, u.c, target)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	acl, err := shares.GetACL(ctx, u.c, path)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	acl.ResolveIsAdmin(args.Permissions)
	if err := shares.SetPermissions(ctx, u.c, path, args.Permissions); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"updated": true, "path": path, "permissions": len(args.Permissions),
	}), nil, nil
}
