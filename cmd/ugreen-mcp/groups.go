package main

// Groups MCP tools (issue #14): list, get, create, update, and delete local
// user groups. The tools are named ugreen_group_<action> and mirror the CLI;
// update is read-modify-write, overlaying only the provided fields on the
// current group. Members reference local users by name.

import (
	"context"
	"errors"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/groups"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// addGroupTools registers the groups tools on s.
func addGroupTools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_group_list",
		Description: "List the administrator-created local user groups: gid, name, members, and description.",
	}, u.groupList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_group_get",
		Description: "Report one local user group by gid.",
	}, u.groupGet)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_group_create",
		Description: "Create a local user group. Members reference existing local users by name.",
	}, u.groupCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_group_update",
		Description: "Update a local user group. Only gid is required; the provided fields are overlaid on the current group (read-modify-write).",
	}, u.groupUpdate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_group_delete",
		Description: "Delete a local user group by gid.",
	}, u.groupDelete)
}

// groupList reports the administrator-created groups.
func (u *ugreenServer) groupList(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	list, err := groups.List(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"groups": list}), nil, nil
}

// groupGetArgs are the arguments of ugreen_group_get.
type groupGetArgs struct {
	GID int `json:"gid" jsonschema:"Group id"`
}

// groupGet reports one group by gid.
func (u *ugreenServer) groupGet(ctx context.Context, _ *mcp.CallToolRequest, args groupGetArgs) (*mcp.CallToolResult, any, error) {
	group, err := groups.Get(ctx, u.c, args.GID)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(group), nil, nil
}

// groupCreateArgs are the arguments of ugreen_group_create.
type groupCreateArgs struct {
	Name        string   `json:"name" jsonschema:"Group name"`
	Description string   `json:"description,omitempty" jsonschema:"Description"`
	Members     []string `json:"members,omitempty" jsonschema:"Member usernames"`
}

// groupCreate creates a group.
func (u *ugreenServer) groupCreate(ctx context.Context, _ *mcp.CallToolRequest, args groupCreateArgs) (*mcp.CallToolResult, any, error) {
	gid, err := groups.Create(ctx, u.c, groups.CreateRequest{
		Name: args.Name, Description: args.Description, Members: args.Members,
	})
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"created": true, "gid": gid, "groupname": args.Name}), nil, nil
}

// groupUpdateArgs are the arguments of ugreen_group_update. Only GID is
// required; pointer fields distinguish "absent" from an explicit empty
// value, so a caller can clear the description or the member list.
type groupUpdateArgs struct {
	GID         int       `json:"gid" jsonschema:"Group id"`
	Name        *string   `json:"name,omitempty" jsonschema:"Group name"`
	Description *string   `json:"description,omitempty" jsonschema:"Description"`
	Members     *[]string `json:"members,omitempty" jsonschema:"Member usernames (replaces the list)"`
}

// groupUpdate updates a group read-modify-write.
func (u *ugreenServer) groupUpdate(ctx context.Context, _ *mcp.CallToolRequest, args groupUpdateArgs) (*mcp.CallToolResult, any, error) {
	current, err := groups.Get(ctx, u.c, args.GID)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	req := groups.UpdateRequestFromGroup(*current)
	if args.Name != nil {
		req.Name = *args.Name
	}
	if args.Description != nil {
		req.Description = *args.Description
	}
	if args.Members != nil {
		req.Members = *args.Members
	}
	if err := groups.Update(ctx, u.c, args.GID, req); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"updated": true, "gid": args.GID}), nil, nil
}

// groupDeleteArgs are the arguments of ugreen_group_delete.
type groupDeleteArgs struct {
	GID int `json:"gid" jsonschema:"Group id"`
}

// groupDelete deletes a group.
func (u *ugreenServer) groupDelete(ctx context.Context, _ *mcp.CallToolRequest, args groupDeleteArgs) (*mcp.CallToolResult, any, error) {
	if err := groups.Delete(ctx, u.c, args.GID); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"deleted": true, "gid": args.GID}), nil, nil
}
