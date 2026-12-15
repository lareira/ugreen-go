package main

// Shared-folders CLI commands (issue #15): list, get, create, update,
// delete, and the per-path access rules that reference users and groups.
// list, get, and permissions are read-only, so --dry-run is rejected; the
// rest are mutating and preview their request. update follows
// read-modify-write: it reads the current settings and overlays only the
// flags passed. Permissions are changed with the dedicated
// set-permissions command so an update never drops an access rule.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/shares"
	"github.com/lareira/ugreen-go/users"
	"github.com/spf13/cobra"
)

// newShareCmd builds the share domain.
func newShareCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "share",
		Short: "Shared folders: list, get, create, update, delete, and permissions",
	}
	cmd.AddCommand(
		newShareListCmd(a),
		newShareGetCmd(a),
		newShareCreateCmd(a),
		newShareUpdateCmd(a),
		newShareDeleteCmd(a),
		newSharePermissionsCmd(a),
		newShareSetPermissionsCmd(a),
	)
	return cmd
}

// shareListResult is the output of "ugreen share list".
type shareListResult struct {
	Shares []shares.Share `json:"shares"`
}

func (r shareListResult) String() string {
	if len(r.Shares) == 0 {
		return "no shares"
	}
	var b strings.Builder
	for _, s := range r.Shares {
		backup := "-"
		if s.TimeBackup {
			backup = "time-machine"
		}
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\t%s\n", s.ID, s.Name, s.Path, s.Filesystem, backup)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newShareListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List shared folders",
		Long: `Lists the shared folders (GET /v1/filemgr/getShareList): id,
name, path, filesystem, and whether the share is a Time Machine target.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'share list' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := shares.List(cmd.Context(), c)
			if err != nil {
				return err
			}
			sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
			return a.printResult(shareListResult{Shares: list})
		},
	}
}

// shareGetResult is the output of "ugreen share get".
type shareGetResult struct {
	shares.Info
}

func (r shareGetResult) String() string {
	return fmt.Sprintf("%s (id %d): %s; quota %d %s; hidden-in-network=%t; hidden-without-access=%t",
		r.Name, r.ID, r.Path, r.Quota, quotaUnit(r.Unit),
		r.NetworkPlacesHide, r.NoPermissionHide)
}

func newShareGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "get <id>",
		Short: "Show one shared folder's settings",
		Long:  `Shows one shared folder (GET /v1/filemgr/getShareFolderInfo?id=...).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'share get' sends no request")
			}
			id, err := parseShareID(args[0])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			info, err := shares.Get(cmd.Context(), c, id)
			if err != nil {
				return err
			}
			return a.printResult(shareGetResult{Info: *info})
		},
	}
}

// shareCreateFlags are the flags of "share create".
type shareCreateFlags struct {
	name               string
	volume             string
	quota              int64
	unit               int
	dataCheck          bool
	hideNetwork        bool
	showUnreadable     bool
	noRecycle          bool
	recycleForEveryone bool
	userPermissions    []string
	groupPermissions   []string
}

func (f *shareCreateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.name, "name", "", "share name (required)")
	cmd.Flags().StringVar(&f.volume, "volume", "", "volume to create the share on, e.g. /volume1 (required)")
	cmd.Flags().Int64Var(&f.quota, "quota", 0, "quota in --unit (0 = unlimited)")
	cmd.Flags().IntVar(&f.unit, "unit", 1, "quota unit: 0 MB, 1 GB, 2 TB")
	cmd.Flags().BoolVar(&f.dataCheck, "data-check", false, "keep data checksums (btrfs)")
	cmd.Flags().BoolVar(&f.hideNetwork, "hide-network", false, "hide the share from network browsing")
	cmd.Flags().BoolVar(&f.showUnreadable, "show-unreadable", false, "show the share to users without access")
	cmd.Flags().BoolVar(&f.noRecycle, "no-recycle", false, "do not keep a recycle bin")
	cmd.Flags().BoolVar(&f.recycleForEveryone, "recycle-for-everyone", false, "let all users empty the recycle bin, not only administrators")
	cmd.Flags().StringArrayVar(&f.userPermissions, "user", nil, "user access rule name=access, e.g. alice=read (repeatable)")
	cmd.Flags().StringArrayVar(&f.groupPermissions, "group", nil, "group access rule name=access, e.g. family=rw (repeatable)")
}

func (f *shareCreateFlags) request() (shares.CreateRequest, error) {
	req := shares.NewCreateRequest(f.volume, f.name)
	req.Quota = f.quota
	req.Unit = shares.Unit(f.unit)
	req.DataCheck = f.dataCheck
	req.NetworkPlacesHide = f.hideNetwork
	req.NoPermissionHide = !f.showUnreadable
	req.EnableRecycle = !f.noRecycle
	req.AllowOnlyAdminRecycle = !f.recycleForEveryone
	perms, err := parsePermissionFlags(f.userPermissions, f.groupPermissions)
	if err != nil {
		return shares.CreateRequest{}, err
	}
	req.Permissions = perms
	return req, nil
}

// shareCreateResult is the output of "ugreen share create".
type shareCreateResult struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

func (r shareCreateResult) String() string {
	return fmt.Sprintf("created share %s (id %d) at %s", r.Name, r.ID, r.Path)
}

func newShareCreateCmd(a *app) *cobra.Command {
	f := &shareCreateFlags{}
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a shared folder",
		Long: `Creates a shared folder (POST /v2/filemgr/createShareFolder).
Access rules reference existing local users and groups with --user and
--group. With --dry-run the request is previewed without sending it; when
--user rules are present, the preview still reads the user list to resolve
their is_admin flag, so credentials and network are needed.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			req, err := f.request()
			if err != nil {
				return err
			}
			if err := req.Validate(); err != nil {
				return err
			}
			// User rules carry the web UI's is_admin flag. Resolve it from
			// the user list when rules are present; a dry-run with no user
			// rules still needs no client or network.
			var c *client.Client
			if hasShareUserRules(req.Permissions) {
				c, _, err = a.clientWithSession()
				if err != nil {
					return err
				}
				if err := resolveShareUserAdmins(cmd.Context(), c, req.Permissions); err != nil {
					return err
				}
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v2/filemgr/createShareFolder", shareCreatePreview(req))
			}
			if c == nil {
				c, _, err = a.clientWithSession()
				if err != nil {
					return err
				}
			}
			created, err := shares.Create(cmd.Context(), c, req)
			if err != nil {
				return err
			}
			return a.printResult(shareCreateResult{ID: created.ID, Name: created.Name, Path: created.Path})
		},
	}
	f.add(cmd)
	return cmd
}

// shareUpdateFlags are the flags of "share update".
type shareUpdateFlags struct {
	name           string
	volume         string
	quota          int64
	unit           int
	dataCheck      bool
	hideNetwork    bool
	showUnreadable bool
}

func (f *shareUpdateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.name, "name", "", "share name")
	cmd.Flags().StringVar(&f.volume, "volume", "", "volume the share lives on")
	cmd.Flags().Int64Var(&f.quota, "quota", 0, "quota in --unit (0 = unlimited)")
	cmd.Flags().IntVar(&f.unit, "unit", 0, "quota unit: 0 MB, 1 GB, 2 TB")
	cmd.Flags().BoolVar(&f.dataCheck, "data-check", false, "keep data checksums (btrfs)")
	cmd.Flags().BoolVar(&f.hideNetwork, "hide-network", false, "hide the share from network browsing")
	cmd.Flags().BoolVar(&f.showUnreadable, "show-unreadable", false, "show the share to users without access")
}

// overlay applies only the flags the user passed to req, preserving the
// current values of the rest.
func (f *shareUpdateFlags) overlay(cmd *cobra.Command, req *shares.UpdateRequest) {
	overlayString(cmd, "name", &req.Name, f.name)
	overlayString(cmd, "volume", &req.Volume, f.volume)
	overlayInt64(cmd, "quota", &req.Quota, f.quota)
	if cmd.Flags().Changed("unit") {
		req.Unit = shares.Unit(f.unit)
	}
	overlayBool(cmd, "data-check", &req.DataCheck, f.dataCheck)
	overlayBool(cmd, "hide-network", &req.NetworkPlacesHide, f.hideNetwork)
	if cmd.Flags().Changed("show-unreadable") {
		req.NoPermissionHide = !f.showUnreadable
	}
}

// shareUpdateResult is the output of "ugreen share update".
type shareUpdateResult struct {
	ID int `json:"id"`
}

func (r shareUpdateResult) String() string {
	return fmt.Sprintf("updated share %d", r.ID)
}

func newShareUpdateCmd(a *app) *cobra.Command {
	f := &shareUpdateFlags{}
	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "Update a shared folder's settings",
		Long: `Updates a shared folder (POST
/v1/filemgr/updateShareFolderInfo). The command reads the current settings
and overlays only the flags you pass (read-modify-write). Access rules are
changed with 'share set-permissions'. With --dry-run the request is
previewed without sending it (the current share is still read).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseShareID(args[0])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			current, err := shares.Get(cmd.Context(), c, id)
			if err != nil {
				return err
			}
			req := shares.UpdateRequestFromInfo(*current)
			f.overlay(cmd, &req)
			if err := req.Validate(id); err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/filemgr/updateShareFolderInfo", shareUpdatePreview(id, req))
			}
			if err := shares.Update(cmd.Context(), c, id, req); err != nil {
				return err
			}
			return a.printResult(shareUpdateResult{ID: id})
		},
	}
	f.add(cmd)
	return cmd
}

// shareDeleteResult is the output of "ugreen share delete".
type shareDeleteResult struct {
	Path string `json:"path"`
}

func (r shareDeleteResult) String() string {
	return fmt.Sprintf("deleted share %s", r.Path)
}

func newShareDeleteCmd(a *app) *cobra.Command {
	var password string
	cmd := &cobra.Command{
		Use:   "delete <id|path>",
		Short: "Delete a shared folder and its contents",
		Long: `Deletes a shared folder and everything in it (DELETE
/v2/filemgr/delSharedFolder?path=...). The operation is password-protected:
the current user's password is RSA-sealed and sent in X-CurPass-Token.
--current-password defaults to the login password. The argument is a share
id or its absolute path. With --dry-run the request is previewed without
sending it.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, creds, err := a.clientWithSession()
			if err != nil {
				return err
			}
			path, err := shares.ResolvePath(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodDelete,
					"/v2/filemgr/delSharedFolder?path="+url.QueryEscape(path), nil)
			}
			pw := password
			if pw == "" {
				pw = creds.Password
			}
			if err := shares.Delete(cmd.Context(), c, path, pw); err != nil {
				return err
			}
			return a.printResult(shareDeleteResult{Path: path})
		},
	}
	cmd.Flags().StringVar(&password, "current-password", "", "current NAS password for the operation (defaults to the login password)")
	return cmd
}

// sharePermissionsResult is the output of "ugreen share permissions".
type sharePermissionsResult struct {
	Path string      `json:"path"`
	ACL  *shares.ACL `json:"acl"`
}

func (r sharePermissionsResult) String() string {
	if len(r.ACL.Groups) == 0 {
		return "no permissions"
	}
	var b strings.Builder
	for _, g := range r.ACL.Groups {
		fmt.Fprintf(&b, "group %s (%d): %s\n", g.Name, g.GID, shares.AccessName(g.SelectPermissions))
		for _, u := range g.Users {
			fmt.Fprintf(&b, "  user %s (%d): %s\n", u.Username, u.UID, shares.AccessName(u.SelectPermissions))
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newSharePermissionsCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "permissions <id|path>",
		Short: "Show a shared folder's access rules",
		Long: `Shows a shared folder's access rules (GET
/v2/filemgr/pathAcl?path=...). Each group and user carries the mask set on
the path; -1 (inherit) means nothing is set there. The argument is a share
id or its absolute path.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'share permissions' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			path, err := shares.ResolvePath(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			acl, err := shares.GetACL(cmd.Context(), c, path)
			if err != nil {
				return err
			}
			return a.printResult(sharePermissionsResult{Path: path, ACL: acl})
		},
	}
}

// shareSetPermissionsResult is the output of "ugreen share
// set-permissions".
type shareSetPermissionsResult struct {
	Path        string `json:"path"`
	Permissions int    `json:"permissions"`
}

func (r shareSetPermissionsResult) String() string {
	return fmt.Sprintf("set %d permission rule(s) on %s", r.Permissions, r.Path)
}

func newShareSetPermissionsCmd(a *app) *cobra.Command {
	var users, groups []string
	cmd := &cobra.Command{
		Use:   "set-permissions <id|path>",
		Short: "Change a shared folder's access rules",
		Long: `Changes a shared folder's access rules (POST
/v1/filemgr/modifyPathAlc). Only the rules passed are sent; every other
entry keeps its access. Rules reference users and groups by name, e.g.
--user alice=read or --group family=rw. Accesses: none, read, rw, inherit.
The argument is a share id or its absolute path. With --dry-run the
request is previewed without sending it (the current ACL is still read).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			changes, err := parsePermissionFlags(users, groups)
			if err != nil {
				return err
			}
			if len(changes) == 0 {
				return errors.New("give at least one --user or --group rule")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			path, err := shares.ResolvePath(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			acl, err := shares.GetACL(cmd.Context(), c, path)
			if err != nil {
				return err
			}
			acl.ResolveIsAdmin(changes)
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/filemgr/modifyPathAlc", sharePermissionPreview(path, changes))
			}
			if err := shares.SetPermissions(cmd.Context(), c, path, changes); err != nil {
				return err
			}
			return a.printResult(shareSetPermissionsResult{Path: path, Permissions: len(changes)})
		},
	}
	cmd.Flags().StringArrayVar(&users, "user", nil, "user access rule name=access, e.g. alice=read (repeatable)")
	cmd.Flags().StringArrayVar(&groups, "group", nil, "group access rule name=access, e.g. family=rw (repeatable)")
	return cmd
}

// parseShareID parses a numeric share id.
func parseShareID(s string) (int, error) {
	id, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid share id %q (want a positive integer)", s)
	}
	return id, nil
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

// parsePermissionFlags parses --user/--group name=access rules.
func parsePermissionFlags(users, groups []string) ([]shares.Permission, error) {
	out := make([]shares.Permission, 0, len(users)+len(groups))
	add := func(kind shares.PrincipalType, values []string) error {
		for _, raw := range values {
			name, access, ok := strings.Cut(raw, "=")
			name = strings.TrimSpace(name)
			if !ok || name == "" {
				return fmt.Errorf("invalid %s rule %q (want name=access)", kind, raw)
			}
			mask, err := shares.ParseAccess(access)
			if err != nil {
				return err
			}
			out = append(out, shares.Permission{Type: kind, Name: name, Mask: mask})
		}
		return nil
	}
	if err := add(shares.PrincipalUser, users); err != nil {
		return nil, err
	}
	if err := add(shares.PrincipalGroup, groups); err != nil {
		return nil, err
	}
	return out, nil
}

// quotaUnit names a quota unit for text output.
func quotaUnit(unit shares.Unit) string {
	switch unit {
	case shares.UnitMB:
		return "MB"
	case shares.UnitGB:
		return "GB"
	case shares.UnitTB:
		return "TB"
	default:
		return fmt.Sprintf("unit %d", unit)
	}
}

// shareCreatePreview is the previewed wire body of a share create.
func shareCreatePreview(req shares.CreateRequest) map[string]any {
	return map[string]any{
		"volume": req.Volume, "name": req.Name, "quota": req.Quota,
		"unit": req.Unit, "data_check": req.DataCheck,
		"network_places_hide":      req.NetworkPlacesHide,
		"no_permission_hide":       req.NoPermissionHide,
		"permissions":              previewPermissions(req.Permissions),
		"enable_recycle":           req.EnableRecycle,
		"allow_only_admin_recycle": req.AllowOnlyAdminRecycle,
		"open_encrypt":             false,
		"encrypt_session_id":       "",
	}
}

// shareUpdatePreview is the previewed wire body of a share update.
func shareUpdatePreview(id int, req shares.UpdateRequest) map[string]any {
	return map[string]any{
		"id": id,
		"set_share_folder_info": map[string]any{
			"data_check": req.DataCheck, "name": req.Name,
			"network_places_hide": req.NetworkPlacesHide,
			"quota":               req.Quota, "volume": req.Volume, "unit": req.Unit,
		},
		"permissions":        []any{},
		"no_permission_hide": req.NoPermissionHide,
	}
}

// sharePermissionPreview is the previewed wire body of an access-rule
// change.
func sharePermissionPreview(path string, changes []shares.Permission) map[string]any {
	return map[string]any{"path": path, "permissions": previewPermissions(changes)}
}

// previewPermissions renders permissions as the wire's flat objects.
func previewPermissions(perms []shares.Permission) []map[string]any {
	out := make([]map[string]any, len(perms))
	for i, p := range perms {
		out[i] = map[string]any{
			"type": p.Type, "name": p.Name,
			"permission_mask": p.Mask, "is_admin": p.IsAdmin,
		}
	}
	return out
}
