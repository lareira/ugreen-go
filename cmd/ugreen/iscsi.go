package main

// iSCSI CLI commands (issue #18): the SAN Manager's LUNs, targets,
// initiator groups, and global settings. list commands are read-only and
// reject --dry-run; the mutating commands preview their request. update
// follows read-modify-write: it re-reads the resource and overlays only the
// flags passed.

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/iscsi"
	"github.com/spf13/cobra"
)

func newISCSICmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "iscsi",
		Short: "iSCSI SAN Manager: LUNs, targets, groups, and settings",
	}
	cmd.AddCommand(
		newISCSILUNCmd(a),
		newISCSITargetCmd(a),
		newISCSIGroupCmd(a),
		newISCSISettingCmd(a),
	)
	return cmd
}

// parseResourceID parses a positive numeric resource id.
func parseResourceID(s string) (int, error) {
	id, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id %q (want a positive integer)", s)
	}
	return id, nil
}

// readOnlyDryRun rejects --dry-run on a command that sends no mutation.
func readOnlyDryRun(a *app, name string) error {
	if a.dryRun {
		return fmt.Errorf("--dry-run applies to mutating commands only; %q sends no request", name)
	}
	return nil
}

// --- LUNs ---

func newISCSILUNCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{Use: "lun", Short: "iSCSI LUNs backed by storage volumes"}
	cmd.AddCommand(newISCSILUNListCmd(a), newISCSILUNCreateCmd(a), newISCSILUNUpdateCmd(a), newISCSILUNDeleteCmd(a))
	return cmd
}

type iscsiLUNListResult struct {
	LUNs []iscsi.LUN `json:"luns"`
}

func (r iscsiLUNListResult) String() string {
	if len(r.LUNs) == 0 {
		return "no LUNs"
	}
	var b strings.Builder
	for _, l := range r.LUNs {
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\t%s\t%s\n", l.ID, l.Name, l.VolumeName, formatBytes(l.Size), l.Type, iscsiLUNStatus(l.Status))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func iscsiLUNStatus(status int) string {
	switch status {
	case iscsi.LUNStatusNormal:
		return "normal"
	case iscsi.LUNStatusDamage:
		return "damaged"
	case iscsi.LUNStatusReadOnly:
		return "read-only"
	case iscsi.LUNStatusNoEnough:
		return "no-space"
	case iscsi.LUNStatusProtect:
		return "protected"
	case iscsi.LUNStatusCreating:
		return "creating"
	case iscsi.LUNStatusEditing:
		return "editing"
	case iscsi.LUNStatusRemove:
		return "removing"
	case iscsi.LUNStatusExpanding:
		return "expanding"
	default:
		return strconv.Itoa(status)
	}
}

func newISCSILUNListCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List iSCSI LUNs",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := readOnlyDryRun(a, "iscsi lun list"); err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := iscsi.ListLUNs(cmd.Context(), c, 200)
			if err != nil {
				return err
			}
			sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
			return a.printResult(iscsiLUNListResult{LUNs: list})
		},
	}
	return cmd
}

type iscsiLUNCreateFlags struct {
	name        string
	description string
	size        float64
	sizeType    string
	volume      string
	lunType     string
}

func (f *iscsiLUNCreateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.name, "name", "", "LUN name (required)")
	cmd.Flags().StringVar(&f.description, "description", "", "description")
	cmd.Flags().Float64Var(&f.size, "size", 0, "size in --size-type units (required)")
	cmd.Flags().StringVar(&f.sizeType, "size-type", iscsi.SizeGB, "size unit: GB or TB")
	cmd.Flags().StringVar(&f.volume, "volume", "", "backing volume name (required)")
	cmd.Flags().StringVar(&f.lunType, "type", iscsi.LUNTypeThin, "LUN type: thin or thick")
}

func (f *iscsiLUNCreateFlags) request() iscsi.CreateLUNRequest {
	return iscsi.CreateLUNRequest{
		Name: f.name, Description: f.description, Size: f.size,
		SizeType: f.sizeType, VolumeName: f.volume, Type: f.lunType,
	}
}

type iscsiLUNCreateResult struct {
	Created bool   `json:"created"`
	Name    string `json:"name"`
}

func (r iscsiLUNCreateResult) String() string { return "created LUN " + r.Name }

func newISCSILUNCreateCmd(a *app) *cobra.Command {
	f := &iscsiLUNCreateFlags{}
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a LUN from a volume",
		RunE: func(cmd *cobra.Command, args []string) error {
			req := f.request()
			if err := req.Validate(); err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/iscsi/lun", map[string]any{
					"name": req.Name, "desc": req.Description, "size": req.Size,
					"size_type": req.SizeType, "volume_name": req.VolumeName, "type": req.Type,
				})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := iscsi.CreateLUN(cmd.Context(), c, req); err != nil {
				return err
			}
			return a.printResult(iscsiLUNCreateResult{Created: true, Name: req.Name})
		},
	}
	f.add(cmd)
	return cmd
}

type iscsiLUNUpdateFlags struct {
	name             string
	description      string
	size             float64
	sizeType         string
	enableFUA        bool
	accessType       string
	groupAccess      []string
	clearGroupAccess bool
}

func (f *iscsiLUNUpdateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.name, "name", "", "LUN name")
	cmd.Flags().StringVar(&f.description, "description", "", "description")
	cmd.Flags().Float64Var(&f.size, "size", 0, "size in --size-type units")
	cmd.Flags().StringVar(&f.sizeType, "size-type", "", "size unit: GB or TB")
	cmd.Flags().BoolVar(&f.enableFUA, "enable-fua", false, "enable FUA")
	cmd.Flags().StringVar(&f.accessType, "access-type", "", "access type (default or custom)")
	cmd.Flags().StringArrayVar(&f.groupAccess, "group-access", nil, "group access rule id[:mode[:name]] (repeatable)")
	cmd.Flags().BoolVar(&f.clearGroupAccess, "clear-group-access", false, "clear all group access rules")
}

func (f *iscsiLUNUpdateFlags) overlay(cmd *cobra.Command, req *iscsi.UpdateLUNRequest) {
	overlayString(cmd, "name", &req.Name, f.name)
	overlayString(cmd, "description", &req.Description, f.description)
	overlayFloat64(cmd, "size", &req.Size, f.size)
	overlayString(cmd, "size-type", &req.SizeType, f.sizeType)
	overlayBool(cmd, "enable-fua", &req.EnableFUA, f.enableFUA)
	overlayString(cmd, "access-type", &req.AccessType, f.accessType)
}

// overlayFloat64 sets dst to value when the named flag was passed.
func overlayFloat64(cmd *cobra.Command, flag string, dst *float64, value float64) {
	if cmd.Flags().Changed(flag) {
		*dst = value
	}
}

// parseGroupAccess parses --group-access values of the form
// id[:mode[:name]]. The default mode is rw; the group name is resolved
// from the group list when omitted.
func parseGroupAccess(values []string, groups []iscsi.Group) ([]iscsi.GroupAccess, error) {
	out := make([]iscsi.GroupAccess, 0, len(values))
	for _, raw := range values {
		parts := strings.SplitN(raw, ":", 3)
		id, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("invalid group access %q (want id[:mode[:name]])", raw)
		}
		mode := "rw"
		if len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
			mode = strings.TrimSpace(parts[1])
		}
		name := ""
		if len(parts) > 2 {
			name = strings.TrimSpace(parts[2])
		}
		if name == "" {
			found := false
			for _, g := range groups {
				if g.ID == id {
					name = g.Name
					found = true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("group %d not found; pass its name explicitly as id:mode:name", id)
			}
		}
		out = append(out, iscsi.GroupAccess{
			GroupID: id, GroupName: name, AccessMode: mode,
		})
	}
	return out, nil
}

// findLUN returns the LUN with the given id, or nil.
func findLUN(list []iscsi.LUN, id int) *iscsi.LUN {
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

type iscsiLUNUpdateResult struct {
	Updated bool `json:"updated"`
	ID      int  `json:"id"`
}

func (r iscsiLUNUpdateResult) String() string { return fmt.Sprintf("updated LUN %d", r.ID) }

func newISCSILUNUpdateCmd(a *app) *cobra.Command {
	f := &iscsiLUNUpdateFlags{}
	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "Update a LUN (read-modify-write)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseResourceID(args[0])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := iscsi.ListLUNs(cmd.Context(), c, 200)
			if err != nil {
				return err
			}
			current := findLUN(list, id)
			if current == nil {
				return fmt.Errorf("LUN %d not found", id)
			}
			req := iscsi.UpdateLUNRequestFromLUN(*current)
			f.overlay(cmd, &req)
			if cmd.Flags().Changed("size-type") && !cmd.Flags().Changed("size") {
				oldType := current.SizeType
				if oldType == "" {
					oldType = iscsi.SizeGB
				}
				req.Size = iscsi.ConvertSize(req.Size, oldType, req.SizeType)
			}
			if f.clearGroupAccess && cmd.Flags().Changed("group-access") {
				return errors.New("use only one of --group-access and --clear-group-access")
			}
			if f.clearGroupAccess {
				req.GroupAccess = []iscsi.GroupAccess{}
			}
			if cmd.Flags().Changed("group-access") {
				groups, err := iscsi.ListGroups(cmd.Context(), c, 200)
				if err != nil {
					return err
				}
				req.GroupAccess, err = parseGroupAccess(f.groupAccess, groups)
				if err != nil {
					return err
				}
			}
			if err := req.Validate(id); err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPut, "/v1/iscsi/lun?id="+strconv.Itoa(id), map[string]any{
					"name": req.Name, "desc": req.Description, "size": req.Size,
					"size_type": req.SizeType, "enable_fua": req.EnableFUA,
					"access_type": req.AccessType, "group_access": req.GroupAccess,
				})
			}
			if err := iscsi.UpdateLUN(cmd.Context(), c, id, req); err != nil {
				return err
			}
			return a.printResult(iscsiLUNUpdateResult{Updated: true, ID: id})
		},
	}
	f.add(cmd)
	return cmd
}

type iscsiLUNDeleteResult struct {
	Deleted bool `json:"deleted"`
	ID      int  `json:"id"`
}

func (r iscsiLUNDeleteResult) String() string { return fmt.Sprintf("deleted LUN %d", r.ID) }

func newISCSILUNDeleteCmd(a *app) *cobra.Command {
	var currentPassword string
	cmd := &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a LUN (password-protected)",
		Long: `Deletes a LUN (DELETE /v1/iscsi/lun). The operation is
password-protected: the configured NAS password is sealed with a fresh key
and sent in X-CurPass-Token. Use --current-password to override it.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseResourceID(args[0])
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodDelete, "/v1/iscsi/lun", map[string]any{
					"lun_ids": []int{id}, "exclude": false,
				})
			}
			c, creds, err := a.clientWithSession()
			if err != nil {
				return err
			}
			password := creds.Password
			if cmd.Flags().Changed("current-password") {
				password = currentPassword
			}
			if err := iscsi.DeleteLUN(cmd.Context(), c, id, password); err != nil {
				return err
			}
			return a.printResult(iscsiLUNDeleteResult{Deleted: true, ID: id})
		},
	}
	cmd.Flags().StringVar(&currentPassword, "current-password", "", "current user's password (defaults to the configured NAS password)")
	return cmd
}

// --- Targets ---

func newISCSITargetCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{Use: "target", Short: "iSCSI targets"}
	cmd.AddCommand(
		newISCSITargetListCmd(a), newISCSITargetCreateCmd(a), newISCSITargetUpdateCmd(a),
		newISCSITargetDeleteCmd(a), newISCSITargetEnableCmd(a), newISCSITargetConnectionsCmd(a),
	)
	return cmd
}

type iscsiTargetListResult struct {
	Targets []iscsi.Target `json:"targets"`
}

func (r iscsiTargetListResult) String() string {
	if len(r.Targets) == 0 {
		return "no targets"
	}
	var b strings.Builder
	for _, t := range r.Targets {
		luns := make([]string, len(t.LUNs))
		for i, l := range t.LUNs {
			luns[i] = strconv.Itoa(l.LUNID)
		}
		fmt.Fprintf(&b, "%d\t%s\t%s\tluns=%s\t%s\n", t.ID, t.Name, t.IQN, strings.Join(luns, ","), t.CHAPType)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newISCSITargetListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List iSCSI targets",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := readOnlyDryRun(a, "iscsi target list"); err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := iscsi.ListTargets(cmd.Context(), c, 200)
			if err != nil {
				return err
			}
			sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
			return a.printResult(iscsiTargetListResult{Targets: list})
		},
	}
}

type iscsiTargetCreateFlags struct {
	name           string
	iqn            string
	lunID          int
	chapType       string
	chapUser       string
	chapPassword   string
	mutualUser     string
	mutualPassword string
	mutual         bool
	chapInfoType   int
}

func (f *iscsiTargetCreateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.name, "name", "", "target name (required)")
	cmd.Flags().StringVar(&f.iqn, "iqn", "", "target IQN (required)")
	cmd.Flags().IntVar(&f.lunID, "lun-id", 0, "LUN id to map (required)")
	cmd.Flags().StringVar(&f.chapType, "chap-type", iscsi.CHAPClose, "CHAP type: close, default, or custom")
	cmd.Flags().StringVar(&f.chapUser, "chap-user", "", "CHAP user id")
	cmd.Flags().StringVar(&f.chapPassword, "chap-password", "", "CHAP password")
	cmd.Flags().StringVar(&f.mutualUser, "mutual-user", "", "mutual CHAP user id")
	cmd.Flags().StringVar(&f.mutualPassword, "mutual-password", "", "mutual CHAP password")
	cmd.Flags().BoolVar(&f.mutual, "mutual", false, "mutual CHAP (chap_info.type=2); one-way by default")
	cmd.Flags().IntVar(&f.chapInfoType, "chap-info-type", 0, "explicit chap_info.type: 1 one-way, 2 mutual (overrides --mutual)")
}

func (f *iscsiTargetCreateFlags) request() iscsi.CreateTargetRequest {
	chapInfoType := 0
	if f.chapType == iscsi.CHAPCustom {
		chapInfoType = iscsi.CHAPTypeOneWay
		if f.mutual {
			chapInfoType = iscsi.CHAPTypeMutual
		}
		if f.chapInfoType != 0 {
			chapInfoType = f.chapInfoType
		}
	}
	return iscsi.CreateTargetRequest{
		Name: f.name, IQN: f.iqn, LUNID: f.lunID, CHAPType: f.chapType,
		CHAP: iscsi.CHAPInfo{
			Type: chapInfoType, UserID: f.chapUser, Password: f.chapPassword,
			MutualUserID: f.mutualUser, MutualPassword: f.mutualPassword,
		},
	}
}

type iscsiTargetCreateResult struct {
	Created bool   `json:"created"`
	Name    string `json:"name"`
}

func (r iscsiTargetCreateResult) String() string { return "created target " + r.Name }

func newISCSITargetCreateCmd(a *app) *cobra.Command {
	f := &iscsiTargetCreateFlags{}
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a target mapping a LUN",
		RunE: func(cmd *cobra.Command, args []string) error {
			req := f.request()
			if req.CHAPType != iscsi.CHAPCustom && targetCHAPFlagsChanged(cmd) {
				return errors.New("CHAP flags require --chap-type custom")
			}
			if err := req.Validate(); err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/iscsi/target", map[string]any{
					"name": req.Name, "iqn": req.IQN, "lun_id": req.LUNID,
					"chap_type": req.CHAPType, "chap_info": previewCHAPForType(req.CHAPType, req.CHAP),
				})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := iscsi.CreateTarget(cmd.Context(), c, req); err != nil {
				return err
			}
			return a.printResult(iscsiTargetCreateResult{Created: true, Name: req.Name})
		},
	}
	f.add(cmd)
	return cmd
}

// previewCHAPForType is the previewed CHAP body with non-custom CHAP
// normalized to type 0, matching what the SDK sends.
func previewCHAPForType(chapType string, info iscsi.CHAPInfo) map[string]any {
	if chapType != iscsi.CHAPCustom {
		return map[string]any{"type": 0}
	}
	return previewCHAP(info)
}

// previewCHAP is the previewed CHAP body (passwords sealed on send).
func previewCHAP(info iscsi.CHAPInfo) map[string]any {
	out := map[string]any{"type": info.Type}
	if info.UserID != "" {
		out["userid"] = info.UserID
	}
	if info.Password != "" {
		out["password"] = "<sealed-on-send>"
	}
	if info.MutualUserID != "" {
		out["mutual_userid"] = info.MutualUserID
	}
	if info.MutualPassword != "" {
		out["mutual_password"] = "<sealed-on-send>"
	}
	return out
}

type iscsiTargetUpdateFlags struct {
	name           string
	iqn            string
	multiConn      bool
	chapType       string
	chapUser       string
	chapPassword   string
	mutualUser     string
	mutualPassword string
	mutual         bool
	chapInfoType   int
	enableHeadCRC  bool
	enableDataCRC  bool
}

func (f *iscsiTargetUpdateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.name, "name", "", "target name")
	cmd.Flags().StringVar(&f.iqn, "iqn", "", "target IQN")
	cmd.Flags().BoolVar(&f.multiConn, "multi-conn", false, "allow multiple connections")
	cmd.Flags().StringVar(&f.chapType, "chap-type", "", "CHAP type: close, default, or custom")
	cmd.Flags().StringVar(&f.chapUser, "chap-user", "", "CHAP user id")
	cmd.Flags().StringVar(&f.chapPassword, "chap-password", "", "CHAP password (empty keeps it)")
	cmd.Flags().StringVar(&f.mutualUser, "mutual-user", "", "mutual CHAP user id")
	cmd.Flags().StringVar(&f.mutualPassword, "mutual-password", "", "mutual CHAP password (empty keeps it)")
	cmd.Flags().BoolVar(&f.mutual, "mutual", false, "mutual CHAP (chap_info.type=2)")
	cmd.Flags().IntVar(&f.chapInfoType, "chap-info-type", 0, "explicit chap_info.type: 1 one-way, 2 mutual")
	cmd.Flags().BoolVar(&f.enableHeadCRC, "enable-head-crc", false, "enable header CRC")
	cmd.Flags().BoolVar(&f.enableDataCRC, "enable-data-crc", false, "enable data CRC")
}

func (f *iscsiTargetUpdateFlags) overlay(cmd *cobra.Command, req *iscsi.UpdateTargetRequest) {
	overlayString(cmd, "name", &req.Name, f.name)
	overlayString(cmd, "iqn", &req.IQN, f.iqn)
	overlayBool(cmd, "multi-conn", &req.MultiConn, f.multiConn)
	overlayBool(cmd, "enable-head-crc", &req.EnableHeadCRC, f.enableHeadCRC)
	overlayBool(cmd, "enable-data-crc", &req.EnableDataCRC, f.enableDataCRC)
	if cmd.Flags().Changed("chap-type") {
		req.CHAPType = f.chapType
		if req.CHAPType == iscsi.CHAPCustom && req.CHAP.Type == 0 {
			req.CHAP.Type = iscsi.CHAPTypeOneWay
		}
	}
	if cmd.Flags().Changed("mutual") {
		if f.mutual {
			req.CHAP.Type = iscsi.CHAPTypeMutual
		} else if req.CHAP.Type == iscsi.CHAPTypeMutual {
			req.CHAP.Type = iscsi.CHAPTypeOneWay
		}
	}
	if cmd.Flags().Changed("chap-info-type") {
		req.CHAP.Type = f.chapInfoType
	}
	if cmd.Flags().Changed("chap-user") {
		req.CHAP.UserID = f.chapUser
	}
	if cmd.Flags().Changed("chap-password") {
		req.CHAP.Password = f.chapPassword
	}
	if cmd.Flags().Changed("mutual-user") {
		req.CHAP.MutualUserID = f.mutualUser
	}
	if cmd.Flags().Changed("mutual-password") {
		req.CHAP.MutualPassword = f.mutualPassword
	}
}

// targetCHAPFlagsChanged reports whether any CHAP-specific update flag was
// passed (excluding --chap-type, which selects the mode itself).
func targetCHAPFlagsChanged(cmd *cobra.Command) bool {
	for _, name := range []string{"chap-info-type", "mutual", "chap-user", "chap-password", "mutual-user", "mutual-password"} {
		if cmd.Flags().Changed(name) {
			return true
		}
	}
	return false
}

// findTarget returns the target with the given id, or nil.
func findTarget(list []iscsi.Target, id int) *iscsi.Target {
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

type iscsiTargetUpdateResult struct {
	Updated bool `json:"updated"`
	ID      int  `json:"id"`
}

func (r iscsiTargetUpdateResult) String() string { return fmt.Sprintf("updated target %d", r.ID) }

func newISCSITargetUpdateCmd(a *app) *cobra.Command {
	f := &iscsiTargetUpdateFlags{}
	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "Update a target (read-modify-write)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseResourceID(args[0])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := iscsi.ListTargets(cmd.Context(), c, 200)
			if err != nil {
				return err
			}
			current := findTarget(list, id)
			if current == nil {
				return fmt.Errorf("target %d not found", id)
			}
			req := iscsi.UpdateTargetRequestFromTarget(*current)
			f.overlay(cmd, &req)
			if req.CHAPType != iscsi.CHAPCustom && targetCHAPFlagsChanged(cmd) {
				return errors.New("CHAP flags require --chap-type custom")
			}
			if req.CHAPType == iscsi.CHAPCustom {
				if current.CHAPType != iscsi.CHAPCustom && req.CHAP.Password == "" {
					return errors.New("--chap-password is required when enabling custom CHAP")
				}
				if req.CHAP.Type == iscsi.CHAPTypeMutual && current.CHAPInfo.Type != iscsi.CHAPTypeMutual && req.CHAP.MutualPassword == "" {
					return errors.New("--mutual-password is required when switching to mutual CHAP")
				}
			}
			if err := req.Validate(id); err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPut, "/v1/iscsi/target?id="+strconv.Itoa(id), map[string]any{
					"id": id, "name": req.Name, "iqn": req.IQN, "multi_conn": req.MultiConn,
					"chap_type": req.CHAPType, "chap_info": previewCHAPForType(req.CHAPType, req.CHAP),
					"crc_info": map[string]any{"enable_head_crc": req.EnableHeadCRC, "enable_data_crc": req.EnableDataCRC},
				})
			}
			if err := iscsi.UpdateTarget(cmd.Context(), c, id, req); err != nil {
				return err
			}
			return a.printResult(iscsiTargetUpdateResult{Updated: true, ID: id})
		},
	}
	f.add(cmd)
	return cmd
}

type iscsiTargetDeleteResult struct {
	Deleted bool `json:"deleted"`
	ID      int  `json:"id"`
}

func (r iscsiTargetDeleteResult) String() string { return fmt.Sprintf("deleted target %d", r.ID) }

func newISCSITargetDeleteCmd(a *app) *cobra.Command {
	var withLUNs bool
	var currentPassword string
	cmd := &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete a target",
		Long: `Deletes a target (DELETE /v1/iscsi/target). With --with-luns the
mapped LUNs are deleted too (POST /v1/iscsi/target/deleteWithLun); that
operation is password-protected and uses the configured NAS password.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseResourceID(args[0])
			if err != nil {
				return err
			}
			if a.dryRun {
				path := "/v1/iscsi/target"
				method := http.MethodDelete
				if withLUNs {
					path = "/v1/iscsi/target/deleteWithLun"
					method = http.MethodPost
				}
				return a.previewRequest(method, path, map[string]any{
					"target_ids": []int{id}, "exclude": false,
				})
			}
			c, creds, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if withLUNs {
				password := creds.Password
				if cmd.Flags().Changed("current-password") {
					password = currentPassword
				}
				err = iscsi.DeleteTargetWithLUNs(cmd.Context(), c, id, password)
			} else {
				err = iscsi.DeleteTarget(cmd.Context(), c, id)
			}
			if err != nil {
				return err
			}
			return a.printResult(iscsiTargetDeleteResult{Deleted: true, ID: id})
		},
	}
	cmd.Flags().BoolVar(&withLUNs, "with-luns", false, "delete the mapped LUNs too")
	cmd.Flags().StringVar(&currentPassword, "current-password", "", "current user's password (defaults to the configured NAS password)")
	return cmd
}

type iscsiTargetEnableResult struct {
	ID      int  `json:"id"`
	Enabled bool `json:"enabled"`
}

func (r iscsiTargetEnableResult) String() string {
	state := "disabled"
	if r.Enabled {
		state = "enabled"
	}
	return fmt.Sprintf("%s target %d", state, r.ID)
}

func newISCSITargetEnableCmd(a *app) *cobra.Command {
	var disable bool
	cmd := &cobra.Command{
		Use:   "enable <id>",
		Short: "Enable or disable a target",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseResourceID(args[0])
			if err != nil {
				return err
			}
			enabled := !disable
			if a.dryRun {
				action := "enable"
				if disable {
					action = "disable"
				}
				return a.previewRequest(http.MethodPost, "/v1/iscsi/target/"+action+"?id="+strconv.Itoa(id), nil)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := iscsi.SetTargetEnabled(cmd.Context(), c, id, enabled); err != nil {
				return err
			}
			return a.printResult(iscsiTargetEnableResult{ID: id, Enabled: enabled})
		},
	}
	cmd.Flags().BoolVar(&disable, "disable", false, "disable instead of enable")
	return cmd
}

type iscsiConnectionsResult struct {
	Connections []iscsi.Connection `json:"connections"`
}

func (r iscsiConnectionsResult) String() string {
	if len(r.Connections) == 0 {
		return "no connections"
	}
	var b strings.Builder
	for _, c := range r.Connections {
		fmt.Fprintf(&b, "%s\t%s\t%d\n", c.IQN, c.IP, c.Status)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newISCSITargetConnectionsCmd(a *app) *cobra.Command {
	var targetName string
	cmd := &cobra.Command{
		Use:   "connections",
		Short: "List initiator connections to targets",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := readOnlyDryRun(a, "iscsi target connections"); err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := iscsi.TargetConnections(cmd.Context(), c, targetName)
			if err != nil {
				return err
			}
			return a.printResult(iscsiConnectionsResult{Connections: list})
		},
	}
	cmd.Flags().StringVar(&targetName, "target", "", "target name (empty = all)")
	return cmd
}

// --- Groups ---

func newISCSIGroupCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{Use: "group", Short: "iSCSI initiator groups"}
	cmd.AddCommand(newISCSIGroupListCmd(a), newISCSIGroupCreateCmd(a), newISCSIGroupUpdateCmd(a), newISCSIGroupDeleteCmd(a))
	return cmd
}

type iscsiGroupListResult struct {
	Groups []iscsi.Group `json:"groups"`
}

func (r iscsiGroupListResult) String() string {
	if len(r.Groups) == 0 {
		return "no groups"
	}
	var b strings.Builder
	for _, g := range r.Groups {
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\n", g.ID, g.Name, strings.Join(g.InitiatorIQNs, ","), g.Description)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newISCSIGroupListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List initiator groups",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := readOnlyDryRun(a, "iscsi group list"); err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := iscsi.ListGroups(cmd.Context(), c, 200)
			if err != nil {
				return err
			}
			sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
			return a.printResult(iscsiGroupListResult{Groups: list})
		},
	}
}

type iscsiGroupCreateFlags struct {
	name        string
	description string
	iqns        []string
}

func (f *iscsiGroupCreateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.name, "name", "", "group name (required)")
	cmd.Flags().StringVar(&f.description, "description", "", "description")
	cmd.Flags().StringArrayVar(&f.iqns, "iqn", nil, "initiator IQN (repeatable)")
}

type iscsiGroupCreateResult struct {
	Created bool   `json:"created"`
	Name    string `json:"name"`
}

func (r iscsiGroupCreateResult) String() string { return "created group " + r.Name }

func newISCSIGroupCreateCmd(a *app) *cobra.Command {
	f := &iscsiGroupCreateFlags{}
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create an initiator group",
		RunE: func(cmd *cobra.Command, args []string) error {
			req := iscsi.CreateGroupRequest{Name: f.name, Description: f.description, InitiatorIQNs: f.iqns}
			if err := req.Validate(); err != nil {
				return err
			}
			if a.dryRun {
				iqns := req.InitiatorIQNs
				if iqns == nil {
					iqns = []string{}
				}
				return a.previewRequest(http.MethodPost, "/v1/iscsi/group", map[string]any{
					"name": req.Name, "desc": req.Description, "iqns": iqns,
				})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := iscsi.CreateGroup(cmd.Context(), c, req); err != nil {
				return err
			}
			return a.printResult(iscsiGroupCreateResult{Created: true, Name: req.Name})
		},
	}
	f.add(cmd)
	return cmd
}

type iscsiGroupUpdateFlags struct {
	name        string
	description string
	iqns        []string
	iqnEdits    listFlags
}

func (f *iscsiGroupUpdateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.name, "name", "", "group name")
	cmd.Flags().StringVar(&f.description, "description", "", "description")
	cmd.Flags().StringArrayVar(&f.iqns, "iqn", nil, "replace the initiator IQN list (repeatable)")
	f.iqnEdits.register(cmd, "iqn", "IQN")
}

func (f *iscsiGroupUpdateFlags) overlay(cmd *cobra.Command, req *iscsi.UpdateGroupRequest) error {
	overlayString(cmd, "name", &req.Name, f.name)
	overlayString(cmd, "description", &req.Description, f.description)
	if cmd.Flags().Changed("iqn") || f.iqnEdits.changed(cmd, "iqn") {
		iqns, err := f.iqnEdits.applyStrings(cmd, "iqn", "iqn", req.InitiatorIQNs, f.iqns)
		if err != nil {
			return err
		}
		req.InitiatorIQNs = iqns
	}
	return nil
}

// findGroup returns the group with the given id, or nil.
func findGroup(list []iscsi.Group, id int) *iscsi.Group {
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

type iscsiGroupUpdateResult struct {
	Updated bool `json:"updated"`
	ID      int  `json:"id"`
}

func (r iscsiGroupUpdateResult) String() string { return fmt.Sprintf("updated group %d", r.ID) }

func newISCSIGroupUpdateCmd(a *app) *cobra.Command {
	f := &iscsiGroupUpdateFlags{}
	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "Update an initiator group (read-modify-write)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseResourceID(args[0])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := iscsi.ListGroups(cmd.Context(), c, 200)
			if err != nil {
				return err
			}
			current := findGroup(list, id)
			if current == nil {
				return fmt.Errorf("group %d not found", id)
			}
			req := iscsi.UpdateGroupRequestFromGroup(*current)
			if err := f.overlay(cmd, &req); err != nil {
				return err
			}
			if err := req.Validate(id); err != nil {
				return err
			}
			if a.dryRun {
				iqns := req.InitiatorIQNs
				if iqns == nil {
					iqns = []string{}
				}
				return a.previewRequest(http.MethodPut, "/v1/iscsi/group?id="+strconv.Itoa(id), map[string]any{
					"name": req.Name, "desc": req.Description, "iqns": iqns,
				})
			}
			if err := iscsi.UpdateGroup(cmd.Context(), c, id, req); err != nil {
				return err
			}
			return a.printResult(iscsiGroupUpdateResult{Updated: true, ID: id})
		},
	}
	f.add(cmd)
	return cmd
}

type iscsiGroupDeleteResult struct {
	Deleted bool `json:"deleted"`
	ID      int  `json:"id"`
}

func (r iscsiGroupDeleteResult) String() string { return fmt.Sprintf("deleted group %d", r.ID) }

func newISCSIGroupDeleteCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <id>",
		Short: "Delete an initiator group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseResourceID(args[0])
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodDelete, "/v1/iscsi/group", map[string]any{
					"group_ids": []int{id}, "exclude": false,
				})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := iscsi.DeleteGroup(cmd.Context(), c, id); err != nil {
				return err
			}
			return a.printResult(iscsiGroupDeleteResult{Deleted: true, ID: id})
		},
	}
}

// --- Settings ---

func newISCSISettingCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{Use: "setting", Short: "Global iSCSI settings"}
	cmd.AddCommand(newISCSISettingGetCmd(a), newISCSISettingSetCmd(a), newISCSISettingPortCheckCmd(a))
	return cmd
}

type iscsiSettingResult struct {
	*iscsi.Settings
}

func (r iscsiSettingResult) String() string {
	return fmt.Sprintf("%s port=%d chap=%d user=%s mutual-user=%s",
		r.IQNPrefix, r.Port, r.Type, r.UserID, r.MutualUserID)
}

func newISCSISettingGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "get",
		Short: "Show the global iSCSI settings",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := readOnlyDryRun(a, "iscsi setting get"); err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			settings, err := iscsi.GetSettings(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(iscsiSettingResult{Settings: settings})
		},
	}
}

type iscsiSettingSetFlags struct {
	iqnPrefix      string
	port           int
	chapType       int
	chapUser       string
	chapPassword   string
	mutualUser     string
	mutualPassword string
}

func (f *iscsiSettingSetFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.iqnPrefix, "iqn-prefix", "", "IQN prefix")
	cmd.Flags().IntVar(&f.port, "port", 0, "service port")
	cmd.Flags().IntVar(&f.chapType, "chap-type", 0, "CHAP type: 0 disabled, 1 one-way, 2 mutual")
	cmd.Flags().StringVar(&f.chapUser, "chap-user", "", "CHAP user id")
	cmd.Flags().StringVar(&f.chapPassword, "chap-password", "", "CHAP password")
	cmd.Flags().StringVar(&f.mutualUser, "mutual-user", "", "mutual CHAP user id")
	cmd.Flags().StringVar(&f.mutualPassword, "mutual-password", "", "mutual CHAP password")
}

func (f *iscsiSettingSetFlags) overlay(cmd *cobra.Command, req *iscsi.SettingsRequest) {
	overlayString(cmd, "iqn-prefix", &req.IQNPrefix, f.iqnPrefix)
	overlayInt(cmd, "port", &req.Port, f.port)
	overlayInt(cmd, "chap-type", &req.CHAP.Type, f.chapType)
	overlayString(cmd, "chap-user", &req.CHAP.UserID, f.chapUser)
	overlayString(cmd, "chap-password", &req.CHAP.Password, f.chapPassword)
	overlayString(cmd, "mutual-user", &req.CHAP.MutualUserID, f.mutualUser)
	overlayString(cmd, "mutual-password", &req.CHAP.MutualPassword, f.mutualPassword)
}

type iscsiSettingSetResult struct {
	Updated bool `json:"updated"`
}

func (r iscsiSettingSetResult) String() string { return "updated iSCSI settings" }

func newISCSISettingSetCmd(a *app) *cobra.Command {
	f := &iscsiSettingSetFlags{}
	cmd := &cobra.Command{
		Use:   "set",
		Short: "Update the global iSCSI settings (read-modify-write)",
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			current, err := iscsi.GetSettings(cmd.Context(), c)
			if err != nil {
				return err
			}
			req := iscsi.SettingsRequestFromSettings(*current)
			f.overlay(cmd, &req)
			if req.CHAP.Type != iscsi.CHAPTypeDisabled && current.Type == iscsi.CHAPTypeDisabled && req.CHAP.Password == "" {
				return errors.New("--chap-password is required when enabling CHAP")
			}
			if req.CHAP.Type == iscsi.CHAPTypeMutual && current.Type != iscsi.CHAPTypeMutual && req.CHAP.MutualPassword == "" {
				return errors.New("--mutual-password is required when switching to mutual CHAP")
			}
			if err := req.Validate(); err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/iscsi/setting", map[string]any{
					"iqn_prefix": req.IQNPrefix, "port": req.Port, "chap_info": previewCHAP(req.CHAP),
				})
			}
			if err := iscsi.SetSettings(cmd.Context(), c, req); err != nil {
				return err
			}
			return a.printResult(iscsiSettingSetResult{Updated: true})
		},
	}
	f.add(cmd)
	return cmd
}

type iscsiPortCheckResult struct {
	*iscsi.PortCheck
}

func (r iscsiPortCheckResult) String() string {
	return fmt.Sprintf("available=%t system-reserved=%t", r.IsAvailable, r.IsSystemReserved)
}

func newISCSISettingPortCheckCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "port-check <port>",
		Short: "Check whether a port is available for iSCSI",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := readOnlyDryRun(a, "iscsi setting port-check"); err != nil {
				return err
			}
			port, err := strconv.Atoi(strings.TrimSpace(args[0]))
			if err != nil {
				return fmt.Errorf("invalid port %q", args[0])
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			check, err := iscsi.CheckPort(cmd.Context(), c, port)
			if err != nil {
				return err
			}
			return a.printResult(iscsiPortCheckResult{PortCheck: check})
		},
	}
}
