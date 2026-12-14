package main

// Users MCP tools (issue #13): list, get, create, update, and delete
// local accounts. The tools are named ugreen_user_<action> and mirror the
// CLI; update is read-modify-write, overlaying only the provided fields on
// the current user.

import (
	"context"
	"errors"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/users"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// addUserTools registers the users tools on s.
func addUserTools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_user_list",
		Description: "List the local users: uid, username, role, groups, and email.",
	}, u.userList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_user_get",
		Description: "Report one local user by uid.",
	}, u.userGet)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_user_create",
		Description: "Create a local user. The password is validated against the NAS policy and RSA-sealed before sending.",
	}, u.userCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_user_update",
		Description: "Update a local user. Only uid is required; the provided fields are overlaid on the current user (read-modify-write).",
	}, u.userUpdate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_user_delete",
		Description: "Delete a local user. Password-protected: the current user's password is sealed into the X-CurPass-Token header.",
	}, u.userDelete)
}

// userList reports the local users.
func (u *ugreenServer) userList(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	list, err := users.List(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"users": list}), nil, nil
}

// userGetArgs are the arguments of ugreen_user_get.
type userGetArgs struct {
	UID int `json:"uid" jsonschema:"User id"`
}

// userGet reports one user by uid.
func (u *ugreenServer) userGet(ctx context.Context, _ *mcp.CallToolRequest, args userGetArgs) (*mcp.CallToolResult, any, error) {
	user, err := users.Get(ctx, u.c, args.UID)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(user), nil, nil
}

// userCreateArgs are the arguments of ugreen_user_create.
type userCreateArgs struct {
	Username      string   `json:"username" jsonschema:"Login name"`
	Password      string   `json:"password" jsonschema:"Initial password"`
	Role          string   `json:"role,omitempty" jsonschema:"Role: admin or users (defaults to users)"`
	Email         string   `json:"email,omitempty" jsonschema:"Email address"`
	Description   string   `json:"description,omitempty" jsonschema:"Description"`
	Groups        []string `json:"groups,omitempty" jsonschema:"Group names (built-in groups are assigned by role)"`
	EnableHomeDir bool     `json:"enableHomeDir,omitempty" jsonschema:"Create the user's personal folder"`
	DenyChangePwd bool     `json:"denyChangePwd,omitempty" jsonschema:"Forbid the user from changing their password"`
	DirQuota      int64    `json:"dirQuota,omitempty" jsonschema:"Personal folder quota (0 = unlimited)"`
	Unit          *int     `json:"unit,omitempty" jsonschema:"Quota unit: 0 MB, 1 GB, 2 TB (defaults to GB)"`
}

// userCreate creates a user.
func (u *ugreenServer) userCreate(ctx context.Context, _ *mcp.CallToolRequest, args userCreateArgs) (*mcp.CallToolResult, any, error) {
	role := args.Role
	if role == "" {
		role = users.RoleUser
	}
	unit := users.UnitGB
	if args.Unit != nil {
		unit = users.Unit(*args.Unit)
	}
	uid, err := users.Create(ctx, u.c, users.CreateRequest{
		Username: args.Username, Password: args.Password, Email: args.Email,
		Description: args.Description, Role: role, Groups: args.Groups,
		EnableHomeDir: args.EnableHomeDir, DenyChangePwd: args.DenyChangePwd,
		DirQuota: args.DirQuota, Unit: unit,
	})
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"created": true, "uid": uid, "username": args.Username}), nil, nil
}

// userUpdateArgs are the arguments of ugreen_user_update. Only UID is
// required; pointer fields distinguish "absent" from an explicit empty
// value, so a caller can clear an email or description.
type userUpdateArgs struct {
	UID           int       `json:"uid" jsonschema:"User id"`
	Username      *string   `json:"username,omitempty" jsonschema:"Login name"`
	Password      *string   `json:"password,omitempty" jsonschema:"New password (sealed on send)"`
	Email         *string   `json:"email,omitempty" jsonschema:"Email address"`
	Description   *string   `json:"description,omitempty" jsonschema:"Description"`
	Role          *string   `json:"role,omitempty" jsonschema:"Role: admin or users"`
	Groups        *[]string `json:"groups,omitempty" jsonschema:"Group names (replaces the list)"`
	EnableHomeDir *bool     `json:"enableHomeDir,omitempty" jsonschema:"Create or keep the personal folder"`
	DenyChangePwd *bool     `json:"denyChangePwd,omitempty" jsonschema:"Forbid the user from changing their password"`
	DirQuota      *int64    `json:"dirQuota,omitempty" jsonschema:"Personal folder quota (0 = unlimited)"`
	Unit          *int      `json:"unit,omitempty" jsonschema:"Quota unit: 0 MB, 1 GB, 2 TB"`
	ExpireTime    *int64    `json:"expireTime,omitempty" jsonschema:"Expiry as a Unix timestamp (-1 = never)"`
	ExpireDate    *string   `json:"expireDate,omitempty" jsonschema:"Expiry date"`
}

// userUpdate updates a user read-modify-write.
func (u *ugreenServer) userUpdate(ctx context.Context, _ *mcp.CallToolRequest, args userUpdateArgs) (*mcp.CallToolResult, any, error) {
	current, err := users.Get(ctx, u.c, args.UID)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	req := users.UpdateRequestFromUser(*current)
	if args.Username != nil {
		req.Username = *args.Username
	}
	if args.Password != nil {
		req.Password = *args.Password
	}
	if args.Email != nil {
		req.Email = *args.Email
	}
	if args.Description != nil {
		req.Description = *args.Description
	}
	if args.Role != nil {
		req.Role = *args.Role
	}
	if args.Groups != nil {
		req.Groups = *args.Groups
	}
	if args.EnableHomeDir != nil {
		req.EnableHomeDir = *args.EnableHomeDir
	}
	if args.DenyChangePwd != nil {
		req.DenyChangePwd = *args.DenyChangePwd
	}
	if args.DirQuota != nil {
		req.DirQuota = *args.DirQuota
	}
	if args.Unit != nil {
		req.Unit = users.Unit(*args.Unit)
	}
	if args.ExpireTime != nil {
		req.ExpireTime = *args.ExpireTime
	}
	if args.ExpireDate != nil {
		req.ExpireDate = *args.ExpireDate
	}
	if err := users.Update(ctx, u.c, args.UID, req); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"updated": true, "uid": args.UID}), nil, nil
}

// userDeleteArgs are the arguments of ugreen_user_delete.
type userDeleteArgs struct {
	UID      int    `json:"uid" jsonschema:"User id"`
	Password string `json:"password,omitempty" jsonschema:"NAS password for the operation (defaults to the configured login password)"`
}

// userDelete deletes a user, sealing the password into X-CurPass-Token.
func (u *ugreenServer) userDelete(ctx context.Context, _ *mcp.CallToolRequest, args userDeleteArgs) (*mcp.CallToolResult, any, error) {
	password := args.Password
	if password == "" {
		password = u.pass
	}
	if err := users.Delete(ctx, u.c, args.UID, password); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"deleted": true, "uid": args.UID}), nil, nil
}
