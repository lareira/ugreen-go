package main

// iSCSI MCP tools (issue #18): the SAN Manager's LUNs, targets, initiator
// groups, and global settings. The tools mirror the CLI; update tools are
// read-modify-write, overlaying only the provided fields. LUN deletion and
// target-with-LUN deletion use the configured NAS password, sealed by the
// client.

import (
	"context"
	"errors"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/iscsi"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// addISCSITools registers the iSCSI tools on s.
func addISCSITools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_lun_list",
		Description: "List the iSCSI LUNs: id, name, backing volume, size, type, and status.",
	}, u.iscsiLUNList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_lun_create",
		Description: "Create a LUN from a storage volume. The NAS creates it asynchronously.",
	}, u.iscsiLUNCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_lun_update",
		Description: "Update a LUN. Only id is required; the provided fields are overlaid on the current LUN (read-modify-write).",
	}, u.iscsiLUNUpdate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_lun_delete",
		Description: "Delete a LUN. Password-protected with the configured NAS password.",
	}, u.iscsiLUNDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_target_list",
		Description: "List the iSCSI targets: id, name, IQN, mapped LUNs, and CHAP type.",
	}, u.iscsiTargetList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_target_create",
		Description: "Create a target mapping one LUN. CHAP passwords are sealed before sending.",
	}, u.iscsiTargetCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_target_update",
		Description: "Update a target. Only id is required; the provided fields are overlaid on the current target (read-modify-write).",
	}, u.iscsiTargetUpdate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_target_delete",
		Description: "Delete a target. With with_luns the mapped LUNs are deleted too; that path is password-protected with the configured NAS password.",
	}, u.iscsiTargetDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_target_enable",
		Description: "Enable or disable a target.",
	}, u.iscsiTargetEnable)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_target_connections",
		Description: "List initiator connections to targets. An empty target name lists all.",
	}, u.iscsiTargetConnections)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_group_list",
		Description: "List the initiator groups: id, name, IQNs, and description.",
	}, u.iscsiGroupList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_group_create",
		Description: "Create an initiator group.",
	}, u.iscsiGroupCreate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_group_update",
		Description: "Update an initiator group. Only id is required; the provided fields are overlaid on the current group (read-modify-write).",
	}, u.iscsiGroupUpdate)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_group_delete",
		Description: "Delete an initiator group by id.",
	}, u.iscsiGroupDelete)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_setting_get",
		Description: "Report the global iSCSI settings: IQN prefix, service port, and CHAP state.",
	}, u.iscsiSettingGet)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_setting_set",
		Description: "Update the global iSCSI settings read-modify-write. Changing CHAP requires the matching password fields.",
	}, u.iscsiSettingSet)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_iscsi_setting_port_check",
		Description: "Check whether a port is available for the iSCSI service.",
	}, u.iscsiSettingPortCheck)
}

// --- LUNs ---

func (u *ugreenServer) iscsiLUNList(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	list, err := iscsi.ListLUNs(ctx, u.c, 200)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"luns": list}), nil, nil
}

// iscsiLUNCreateArgs are the arguments of ugreen_iscsi_lun_create.
type iscsiLUNCreateArgs struct {
	Name        string  `json:"name" jsonschema:"LUN name"`
	Description string  `json:"description,omitempty" jsonschema:"Description"`
	Size        float64 `json:"size" jsonschema:"Size in size_type units"`
	SizeType    string  `json:"size_type,omitempty" jsonschema:"Size unit: GB or TB (default GB)"`
	Volume      string  `json:"volume" jsonschema:"Backing volume name"`
	Type        string  `json:"type,omitempty" jsonschema:"LUN type: thin or thick (default thin)"`
}

func (u *ugreenServer) iscsiLUNCreate(ctx context.Context, _ *mcp.CallToolRequest, args iscsiLUNCreateArgs) (*mcp.CallToolResult, any, error) {
	sizeType := args.SizeType
	if sizeType == "" {
		sizeType = iscsi.SizeGB
	}
	lunType := args.Type
	if lunType == "" {
		lunType = iscsi.LUNTypeThin
	}
	err := iscsi.CreateLUN(ctx, u.c, iscsi.CreateLUNRequest{
		Name: args.Name, Description: args.Description, Size: args.Size,
		SizeType: sizeType, VolumeName: args.Volume, Type: lunType,
	})
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"created": true, "name": args.Name}), nil, nil
}

// iscsiLUNUpdateArgs are the arguments of ugreen_iscsi_lun_update.
type iscsiLUNUpdateArgs struct {
	ID          int                  `json:"id" jsonschema:"LUN id"`
	Name        *string              `json:"name,omitempty" jsonschema:"LUN name"`
	Description *string              `json:"description,omitempty" jsonschema:"Description"`
	Size        *float64             `json:"size,omitempty" jsonschema:"Size in size_type units"`
	SizeType    *string              `json:"size_type,omitempty" jsonschema:"Size unit: GB or TB"`
	EnableFUA   *bool                `json:"enable_fua,omitempty" jsonschema:"Enable FUA"`
	AccessType  *string              `json:"access_type,omitempty" jsonschema:"Access type"`
	GroupAccess *[]iscsi.GroupAccess `json:"group_access,omitempty" jsonschema:"Group access rules (replaces the list; empty clears)"`
}

func (u *ugreenServer) iscsiLUNUpdate(ctx context.Context, _ *mcp.CallToolRequest, args iscsiLUNUpdateArgs) (*mcp.CallToolResult, any, error) {
	list, err := iscsi.ListLUNs(ctx, u.c, 200)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	current := findByID(list, args.ID, func(l iscsi.LUN) int { return l.ID })
	if current == nil {
		return nil, nil, errors.New("LUN not found")
	}
	req := iscsi.UpdateLUNRequestFromLUN(*current)
	if args.Name != nil {
		req.Name = *args.Name
	}
	if args.Description != nil {
		req.Description = *args.Description
	}
	if args.Size != nil {
		req.Size = *args.Size
	}
	if args.SizeType != nil {
		if args.Size == nil {
			oldType := current.SizeType
			if oldType == "" {
				oldType = iscsi.SizeGB
			}
			req.Size = iscsi.ConvertSize(req.Size, oldType, *args.SizeType)
		}
		req.SizeType = *args.SizeType
	}
	if args.EnableFUA != nil {
		req.EnableFUA = *args.EnableFUA
	}
	if args.AccessType != nil {
		req.AccessType = *args.AccessType
	}
	if args.GroupAccess != nil {
		req.GroupAccess = *args.GroupAccess
	}
	if err := iscsi.UpdateLUN(ctx, u.c, args.ID, req); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"updated": true, "id": args.ID}), nil, nil
}

// iscsiLUNDeleteArgs are the arguments of ugreen_iscsi_lun_delete.
type iscsiLUNDeleteArgs struct {
	ID       int    `json:"id" jsonschema:"LUN id"`
	Password string `json:"password,omitempty" jsonschema:"Current user's password (defaults to the server password)"`
}

func (u *ugreenServer) iscsiLUNDelete(ctx context.Context, _ *mcp.CallToolRequest, args iscsiLUNDeleteArgs) (*mcp.CallToolResult, any, error) {
	password := u.pass
	if args.Password != "" {
		password = args.Password
	}
	if err := iscsi.DeleteLUN(ctx, u.c, args.ID, password); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"deleted": true, "id": args.ID}), nil, nil
}

// --- Targets ---

func (u *ugreenServer) iscsiTargetList(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	list, err := iscsi.ListTargets(ctx, u.c, 200)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"targets": list}), nil, nil
}

// iscsiTargetCreateArgs are the arguments of ugreen_iscsi_target_create.
type iscsiTargetCreateArgs struct {
	Name           string `json:"name" jsonschema:"Target name"`
	IQN            string `json:"iqn" jsonschema:"Target IQN"`
	LUNID          int    `json:"lun_id" jsonschema:"LUN id to map"`
	CHAPType       string `json:"chap_type,omitempty" jsonschema:"CHAP type: close, default, or custom"`
	CHAPUser       string `json:"chap_user,omitempty" jsonschema:"CHAP user id"`
	CHAPPassword   string `json:"chap_password,omitempty" jsonschema:"CHAP password"`
	MutualUser     string `json:"mutual_user,omitempty" jsonschema:"Mutual CHAP user id"`
	MutualPassword string `json:"mutual_password,omitempty" jsonschema:"Mutual CHAP password"`
	Mutual         bool   `json:"mutual,omitempty" jsonschema:"Mutual CHAP (chap_info.type=2); one-way by default"`
	CHAPInfoType   int    `json:"chap_info_type,omitempty" jsonschema:"Explicit chap_info.type: 1 one-way, 2 mutual (overrides mutual)"`
}

func (u *ugreenServer) iscsiTargetCreate(ctx context.Context, _ *mcp.CallToolRequest, args iscsiTargetCreateArgs) (*mcp.CallToolResult, any, error) {
	chapType := args.CHAPType
	if chapType == "" {
		chapType = iscsi.CHAPClose
	}
	if chapType != iscsi.CHAPCustom && (args.Mutual || args.CHAPInfoType != 0 || args.CHAPUser != "" || args.CHAPPassword != "" || args.MutualUser != "" || args.MutualPassword != "") {
		return nil, nil, errors.New("CHAP arguments require chap_type custom")
	}
	chapInfoType := 0
	if chapType == iscsi.CHAPCustom {
		chapInfoType = iscsi.CHAPTypeOneWay
		if args.Mutual {
			chapInfoType = iscsi.CHAPTypeMutual
		}
		if args.CHAPInfoType != 0 {
			chapInfoType = args.CHAPInfoType
		}
	}
	err := iscsi.CreateTarget(ctx, u.c, iscsi.CreateTargetRequest{
		Name: args.Name, IQN: args.IQN, LUNID: args.LUNID, CHAPType: chapType,
		CHAP: iscsi.CHAPInfo{
			Type: chapInfoType, UserID: args.CHAPUser, Password: args.CHAPPassword,
			MutualUserID: args.MutualUser, MutualPassword: args.MutualPassword,
		},
	})
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"created": true, "name": args.Name}), nil, nil
}

// iscsiTargetUpdateArgs are the arguments of ugreen_iscsi_target_update.
type iscsiTargetUpdateArgs struct {
	ID             int     `json:"id" jsonschema:"Target id"`
	Name           *string `json:"name,omitempty" jsonschema:"Target name"`
	IQN            *string `json:"iqn,omitempty" jsonschema:"Target IQN"`
	MultiConn      *bool   `json:"multi_conn,omitempty" jsonschema:"Allow multiple connections"`
	CHAPType       *string `json:"chap_type,omitempty" jsonschema:"CHAP type: close, default, or custom"`
	CHAPUser       *string `json:"chap_user,omitempty" jsonschema:"CHAP user id"`
	CHAPPassword   *string `json:"chap_password,omitempty" jsonschema:"CHAP password (empty keeps it)"`
	MutualUser     *string `json:"mutual_user,omitempty" jsonschema:"Mutual CHAP user id"`
	MutualPassword *string `json:"mutual_password,omitempty" jsonschema:"Mutual CHAP password (empty keeps it)"`
	Mutual         *bool   `json:"mutual,omitempty" jsonschema:"Mutual CHAP (chap_info.type=2)"`
	CHAPInfoType   *int    `json:"chap_info_type,omitempty" jsonschema:"Explicit chap_info.type: 1 one-way, 2 mutual"`
	EnableHeadCRC  *bool   `json:"enable_head_crc,omitempty" jsonschema:"Enable header CRC"`
	EnableDataCRC  *bool   `json:"enable_data_crc,omitempty" jsonschema:"Enable data CRC"`
}

func (u *ugreenServer) iscsiTargetUpdate(ctx context.Context, _ *mcp.CallToolRequest, args iscsiTargetUpdateArgs) (*mcp.CallToolResult, any, error) {
	list, err := iscsi.ListTargets(ctx, u.c, 200)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	current := findByID(list, args.ID, func(t iscsi.Target) int { return t.ID })
	if current == nil {
		return nil, nil, errors.New("target not found")
	}
	req := iscsi.UpdateTargetRequestFromTarget(*current)
	if args.Name != nil {
		req.Name = *args.Name
	}
	if args.IQN != nil {
		req.IQN = *args.IQN
	}
	if args.MultiConn != nil {
		req.MultiConn = *args.MultiConn
	}
	if args.CHAPType != nil {
		req.CHAPType = *args.CHAPType
		if req.CHAPType == iscsi.CHAPCustom && req.CHAP.Type == 0 {
			req.CHAP.Type = iscsi.CHAPTypeOneWay
		}
	}
	if args.Mutual != nil {
		if *args.Mutual {
			req.CHAP.Type = iscsi.CHAPTypeMutual
		} else if req.CHAP.Type == iscsi.CHAPTypeMutual {
			req.CHAP.Type = iscsi.CHAPTypeOneWay
		}
	}
	if args.CHAPInfoType != nil {
		req.CHAP.Type = *args.CHAPInfoType
	}
	if args.CHAPUser != nil {
		req.CHAP.UserID = *args.CHAPUser
	}
	if args.CHAPPassword != nil {
		req.CHAP.Password = *args.CHAPPassword
	}
	if args.MutualUser != nil {
		req.CHAP.MutualUserID = *args.MutualUser
	}
	if args.MutualPassword != nil {
		req.CHAP.MutualPassword = *args.MutualPassword
	}
	if args.EnableHeadCRC != nil {
		req.EnableHeadCRC = *args.EnableHeadCRC
	}
	if args.EnableDataCRC != nil {
		req.EnableDataCRC = *args.EnableDataCRC
	}
	if req.CHAPType != iscsi.CHAPCustom && (args.Mutual != nil || args.CHAPInfoType != nil || args.CHAPUser != nil || args.CHAPPassword != nil || args.MutualUser != nil || args.MutualPassword != nil) {
		return nil, nil, errors.New("CHAP arguments require chap_type custom")
	}
	if req.CHAPType == iscsi.CHAPCustom {
		if current.CHAPType != iscsi.CHAPCustom && req.CHAP.Password == "" {
			return nil, nil, errors.New("chap_password is required when enabling custom CHAP")
		}
		if req.CHAP.Type == iscsi.CHAPTypeMutual && current.CHAPInfo.Type != iscsi.CHAPTypeMutual && req.CHAP.MutualPassword == "" {
			return nil, nil, errors.New("mutual_password is required when switching to mutual CHAP")
		}
	}
	if err := iscsi.UpdateTarget(ctx, u.c, args.ID, req); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"updated": true, "id": args.ID}), nil, nil
}

// iscsiTargetDeleteArgs are the arguments of ugreen_iscsi_target_delete.
type iscsiTargetDeleteArgs struct {
	ID       int    `json:"id" jsonschema:"Target id"`
	WithLUNs bool   `json:"with_luns,omitempty" jsonschema:"Delete the mapped LUNs too"`
	Password string `json:"password,omitempty" jsonschema:"Current user's password (defaults to the server password)"`
}

func (u *ugreenServer) iscsiTargetDelete(ctx context.Context, _ *mcp.CallToolRequest, args iscsiTargetDeleteArgs) (*mcp.CallToolResult, any, error) {
	var err error
	if args.WithLUNs {
		password := u.pass
		if args.Password != "" {
			password = args.Password
		}
		err = iscsi.DeleteTargetWithLUNs(ctx, u.c, args.ID, password)
	} else {
		err = iscsi.DeleteTarget(ctx, u.c, args.ID)
	}
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"deleted": true, "id": args.ID}), nil, nil
}

// iscsiTargetEnableArgs are the arguments of ugreen_iscsi_target_enable.
type iscsiTargetEnableArgs struct {
	ID      int  `json:"id" jsonschema:"Target id"`
	Enabled bool `json:"enabled" jsonschema:"Enable (true) or disable (false)"`
}

func (u *ugreenServer) iscsiTargetEnable(ctx context.Context, _ *mcp.CallToolRequest, args iscsiTargetEnableArgs) (*mcp.CallToolResult, any, error) {
	if err := iscsi.SetTargetEnabled(ctx, u.c, args.ID, args.Enabled); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"id": args.ID, "enabled": args.Enabled}), nil, nil
}

// iscsiTargetConnectionsArgs are the arguments of
// ugreen_iscsi_target_connections.
type iscsiTargetConnectionsArgs struct {
	Target string `json:"target,omitempty" jsonschema:"Target name (empty = all)"`
}

func (u *ugreenServer) iscsiTargetConnections(ctx context.Context, _ *mcp.CallToolRequest, args iscsiTargetConnectionsArgs) (*mcp.CallToolResult, any, error) {
	list, err := iscsi.TargetConnections(ctx, u.c, args.Target)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"connections": list}), nil, nil
}

// --- Groups ---

func (u *ugreenServer) iscsiGroupList(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	list, err := iscsi.ListGroups(ctx, u.c, 200)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"groups": list}), nil, nil
}

// iscsiGroupCreateArgs are the arguments of ugreen_iscsi_group_create.
type iscsiGroupCreateArgs struct {
	Name        string   `json:"name" jsonschema:"Group name"`
	Description string   `json:"description,omitempty" jsonschema:"Description"`
	IQNs        []string `json:"iqns,omitempty" jsonschema:"Initiator IQNs"`
}

func (u *ugreenServer) iscsiGroupCreate(ctx context.Context, _ *mcp.CallToolRequest, args iscsiGroupCreateArgs) (*mcp.CallToolResult, any, error) {
	err := iscsi.CreateGroup(ctx, u.c, iscsi.CreateGroupRequest{
		Name: args.Name, Description: args.Description, InitiatorIQNs: args.IQNs,
	})
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"created": true, "name": args.Name}), nil, nil
}

// iscsiGroupUpdateArgs are the arguments of ugreen_iscsi_group_update.
type iscsiGroupUpdateArgs struct {
	ID          int       `json:"id" jsonschema:"Group id"`
	Name        *string   `json:"name,omitempty" jsonschema:"Group name"`
	Description *string   `json:"description,omitempty" jsonschema:"Description"`
	IQNs        *[]string `json:"iqns,omitempty" jsonschema:"Initiator IQNs (replaces the list)"`
}

func (u *ugreenServer) iscsiGroupUpdate(ctx context.Context, _ *mcp.CallToolRequest, args iscsiGroupUpdateArgs) (*mcp.CallToolResult, any, error) {
	list, err := iscsi.ListGroups(ctx, u.c, 200)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	current := findByID(list, args.ID, func(g iscsi.Group) int { return g.ID })
	if current == nil {
		return nil, nil, errors.New("group not found")
	}
	req := iscsi.UpdateGroupRequestFromGroup(*current)
	if args.Name != nil {
		req.Name = *args.Name
	}
	if args.Description != nil {
		req.Description = *args.Description
	}
	if args.IQNs != nil {
		req.InitiatorIQNs = *args.IQNs
	}
	if err := iscsi.UpdateGroup(ctx, u.c, args.ID, req); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"updated": true, "id": args.ID}), nil, nil
}

// iscsiGroupDeleteArgs are the arguments of ugreen_iscsi_group_delete.
type iscsiGroupDeleteArgs struct {
	ID int `json:"id" jsonschema:"Group id"`
}

func (u *ugreenServer) iscsiGroupDelete(ctx context.Context, _ *mcp.CallToolRequest, args iscsiGroupDeleteArgs) (*mcp.CallToolResult, any, error) {
	if err := iscsi.DeleteGroup(ctx, u.c, args.ID); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"deleted": true, "id": args.ID}), nil, nil
}

// --- Settings ---

func (u *ugreenServer) iscsiSettingGet(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	settings, err := iscsi.GetSettings(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(settings), nil, nil
}

// iscsiSettingSetArgs are the arguments of ugreen_iscsi_setting_set.
type iscsiSettingSetArgs struct {
	IQNPrefix      *string `json:"iqn_prefix,omitempty" jsonschema:"IQN prefix"`
	Port           *int    `json:"port,omitempty" jsonschema:"Service port"`
	CHAPType       *int    `json:"chap_type,omitempty" jsonschema:"CHAP type: 0 disabled, 1 one-way, 2 mutual"`
	CHAPUser       *string `json:"chap_user,omitempty" jsonschema:"CHAP user id"`
	CHAPPassword   *string `json:"chap_password,omitempty" jsonschema:"CHAP password"`
	MutualUser     *string `json:"mutual_user,omitempty" jsonschema:"Mutual CHAP user id"`
	MutualPassword *string `json:"mutual_password,omitempty" jsonschema:"Mutual CHAP password"`
}

func (u *ugreenServer) iscsiSettingSet(ctx context.Context, _ *mcp.CallToolRequest, args iscsiSettingSetArgs) (*mcp.CallToolResult, any, error) {
	current, err := iscsi.GetSettings(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	req := iscsi.SettingsRequestFromSettings(*current)
	if args.IQNPrefix != nil {
		req.IQNPrefix = *args.IQNPrefix
	}
	if args.Port != nil {
		req.Port = *args.Port
	}
	if args.CHAPType != nil {
		req.CHAP.Type = *args.CHAPType
	}
	if args.CHAPUser != nil {
		req.CHAP.UserID = *args.CHAPUser
	}
	if args.CHAPPassword != nil {
		req.CHAP.Password = *args.CHAPPassword
	}
	if args.MutualUser != nil {
		req.CHAP.MutualUserID = *args.MutualUser
	}
	if args.MutualPassword != nil {
		req.CHAP.MutualPassword = *args.MutualPassword
	}
	if req.CHAP.Type != iscsi.CHAPTypeDisabled && current.Type == iscsi.CHAPTypeDisabled && req.CHAP.Password == "" {
		return nil, nil, errors.New("chap_password is required when enabling CHAP")
	}
	if req.CHAP.Type == iscsi.CHAPTypeMutual && current.Type != iscsi.CHAPTypeMutual && req.CHAP.MutualPassword == "" {
		return nil, nil, errors.New("mutual_password is required when switching to mutual CHAP")
	}
	if err := iscsi.SetSettings(ctx, u.c, req); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"updated": true}), nil, nil
}

// iscsiSettingPortCheckArgs are the arguments of
// ugreen_iscsi_setting_port_check.
type iscsiSettingPortCheckArgs struct {
	Port int `json:"port" jsonschema:"Port to check"`
}

func (u *ugreenServer) iscsiSettingPortCheck(ctx context.Context, _ *mcp.CallToolRequest, args iscsiSettingPortCheckArgs) (*mcp.CallToolResult, any, error) {
	check, err := iscsi.CheckPort(ctx, u.c, args.Port)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(check), nil, nil
}

// findByID returns a pointer to the item with the given id, or nil.
func findByID[T any](list []T, id int, idOf func(T) int) *T {
	for i := range list {
		if idOf(list[i]) == id {
			return &list[i]
		}
	}
	return nil
}
