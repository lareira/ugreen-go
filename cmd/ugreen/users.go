package main

// Users CLI commands (issue #13): list, get, create, update, and delete
// local accounts. list and get are read-only, so --dry-run is rejected;
// the rest are mutating and preview their request. update follows
// read-modify-write: it reads the current user and overlays only the flags
// passed, so unexposed fields are preserved. Group memberships are a
// list: --group (and --set-group) replace them, while --add-group /
// --rm-group edit them incrementally (issue #10).

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/users"
	"github.com/spf13/cobra"
)

// newUserCmd builds the user domain.
func newUserCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "user",
		Short: "Users: list, get, create, update, and delete local accounts",
	}
	cmd.AddCommand(
		newUserListCmd(a),
		newUserGetCmd(a),
		newUserCreateCmd(a),
		newUserUpdateCmd(a),
		newUserDeleteCmd(a),
	)
	return cmd
}

// userListResult is the output of "ugreen user list". It embeds the SDK's
// User so the -o json form is the wire shape.
type userListResult struct {
	Users []users.User `json:"users"`
}

func (r userListResult) String() string {
	if len(r.Users) == 0 {
		return "no users"
	}
	var b strings.Builder
	for _, u := range r.Users {
		email := u.Email
		if email == "" {
			email = "-"
		}
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\t%s\n", u.UID, u.Username, u.Role, strings.Join(u.GroupNames(), ","), email)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newUserListCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List local users",
		Long: `Lists the local users (GET /v1/user/list): uid, username,
role, groups, and email.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'user list' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := users.List(cmd.Context(), c)
			if err != nil {
				return err
			}
			sort.Slice(list, func(i, j int) bool { return list[i].UID < list[j].UID })
			return a.printResult(userListResult{Users: list})
		},
	}
	return cmd
}

// userGetResult is the output of "ugreen user get". It embeds the SDK's
// User so the -o json form is the wire shape.
type userGetResult struct {
	users.User
}

func (r userGetResult) String() string {
	email := r.Email
	if email == "" {
		email = "-"
	}
	return fmt.Sprintf("%s (uid %d): %s; groups: %s; email: %s",
		r.Username, r.UID, r.Role, strings.Join(r.GroupNames(), ","), email)
}

func newUserGetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "get <uid>",
		Short: "Show one local user",
		Long:  `Shows one local user (GET /v1/user/uid/{uid}).`,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'user get' sends no request")
			}
			uid, err := parseUID(args[0])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			u, err := users.Get(cmd.Context(), c, uid)
			if err != nil {
				return err
			}
			return a.printResult(userGetResult{User: *u})
		},
	}
}

// userCreateFlags are the flags of "user create".
type userCreateFlags struct {
	username      string
	password      string
	email         string
	description   string
	role          string
	groups        []string
	enableHomeDir bool
	denyChangePwd bool
	quota         int64
	unit          int
}

func (f *userCreateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.username, "username", "", "login name (required)")
	cmd.Flags().StringVar(&f.password, "initial-password", "", "initial user password (required; sealed on send)")
	cmd.Flags().StringVar(&f.email, "email", "", "email address")
	cmd.Flags().StringVar(&f.description, "description", "", "description")
	cmd.Flags().StringVar(&f.role, "role", users.RoleUser, "role: admin or users")
	cmd.Flags().StringArrayVar(&f.groups, "group", nil, "group name (repeatable; built-in groups are assigned by role)")
	cmd.Flags().BoolVar(&f.enableHomeDir, "enable-home", false, "create the user's personal folder")
	cmd.Flags().BoolVar(&f.denyChangePwd, "deny-change-password", false, "forbid the user from changing their password")
	cmd.Flags().Int64Var(&f.quota, "quota", 0, "personal folder quota (0 = unlimited)")
	cmd.Flags().IntVar(&f.unit, "unit", 1, "quota unit: 0 MB, 1 GB, 2 TB")
}

func (f *userCreateFlags) request() users.CreateRequest {
	return users.CreateRequest{
		Username: f.username, Password: f.password, Email: f.email,
		Description: f.description, Role: f.role, Groups: f.groups,
		EnableHomeDir: f.enableHomeDir, DenyChangePwd: f.denyChangePwd,
		DirQuota: f.quota, Unit: users.Unit(f.unit),
	}
}

// userCreateResult is the output of "ugreen user create".
type userCreateResult struct {
	UID      int    `json:"uid"`
	Username string `json:"username"`
}

func (r userCreateResult) String() string {
	return fmt.Sprintf("created user %s (uid %d)", r.Username, r.UID)
}

func newUserCreateCmd(a *app) *cobra.Command {
	f := &userCreateFlags{}
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a local user",
		Long: `Creates a local user (POST /v1/user/create). The password is
validated against the NAS password policy and RSA-sealed before sending,
as the web UI does. With --dry-run the request is previewed without
sending it (the password is redacted).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			req := f.request()
			if err := req.Validate(); err != nil {
				return err
			}
			if a.dryRun {
				preview := userPreviewBody(req)
				preview["password"] = "<sealed-on-send>"
				return a.previewRequest(http.MethodPost, "/v1/user/create", preview)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			uid, err := users.Create(cmd.Context(), c, req)
			if err != nil {
				return err
			}
			return a.printResult(userCreateResult{UID: uid, Username: req.Username})
		},
	}
	f.add(cmd)
	return cmd
}

// userUpdateFlags are the flags of "user update".
type userUpdateFlags struct {
	username      string
	password      string
	email         string
	description   string
	role          string
	groups        []string
	enableHome    bool
	denyChangePwd bool
	quota         int64
	unit          int
	expireTime    int64
	expireDate    string

	groupEdits listFlags
}

func (f *userUpdateFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVar(&f.username, "username", "", "login name")
	cmd.Flags().StringVar(&f.password, "new-password", "", "new user password (sealed on send; empty leaves it unchanged)")
	cmd.Flags().StringVar(&f.email, "email", "", "email address")
	cmd.Flags().StringVar(&f.description, "description", "", "description")
	cmd.Flags().StringVar(&f.role, "role", "", "role: admin or users")
	cmd.Flags().StringArrayVar(&f.groups, "group", nil, "replace the group list (repeatable)")
	f.groupEdits.register(cmd, "group", "group")
	cmd.Flags().BoolVar(&f.enableHome, "enable-home", false, "create or keep the personal folder")
	cmd.Flags().BoolVar(&f.denyChangePwd, "deny-change-password", false, "forbid the user from changing their password")
	cmd.Flags().Int64Var(&f.quota, "quota", 0, "personal folder quota (0 = unlimited)")
	cmd.Flags().IntVar(&f.unit, "unit", 0, "quota unit: 0 MB, 1 GB, 2 TB")
	cmd.Flags().Int64Var(&f.expireTime, "expire-time", 0, "expiry as a Unix timestamp (-1 = never)")
	cmd.Flags().StringVar(&f.expireDate, "expire-date", "", "expiry date, e.g. 2027-01-01")
}

// overlay applies only the flags the user passed to req, preserving the
// current values of the rest.
func (f *userUpdateFlags) overlay(cmd *cobra.Command, req *users.UpdateRequest) error {
	overlayString(cmd, "username", &req.Username, f.username)
	overlayString(cmd, "new-password", &req.Password, f.password)
	overlayString(cmd, "email", &req.Email, f.email)
	overlayString(cmd, "description", &req.Description, f.description)
	overlayString(cmd, "role", &req.Role, f.role)
	overlayBool(cmd, "enable-home", &req.EnableHomeDir, f.enableHome)
	overlayBool(cmd, "deny-change-password", &req.DenyChangePwd, f.denyChangePwd)
	overlayInt64(cmd, "quota", &req.DirQuota, f.quota)
	if cmd.Flags().Changed("unit") {
		req.Unit = users.Unit(f.unit)
	}
	overlayInt64(cmd, "expire-time", &req.ExpireTime, f.expireTime)
	overlayString(cmd, "expire-date", &req.ExpireDate, f.expireDate)

	if cmd.Flags().Changed("group") || f.groupEdits.changed(cmd, "group") {
		groups, err := f.groupEdits.applyStrings(cmd, "group", "group", req.Groups, f.groups)
		if err != nil {
			return err
		}
		req.Groups = groups
	}
	return nil
}

func newUserUpdateCmd(a *app) *cobra.Command {
	f := &userUpdateFlags{}
	cmd := &cobra.Command{
		Use:   "update <uid>",
		Short: "Update a local user",
		Long: `Updates a local user (POST /v1/user/edit). The API is a full
replacement, so the command reads the current user and overlays only the
flags you pass (read-modify-write); the current values of the fields the
edit endpoint carries are preserved. The
group list is edited incrementally with --add-group / --rm-group (or
replaced with --group / --set-group). With --dry-run the request is
previewed without sending it (the current user is still read, so
credentials and network are needed).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			uid, err := parseUID(args[0])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			current, err := users.Get(cmd.Context(), c, uid)
			if err != nil {
				return err
			}
			req := users.UpdateRequestFromUser(*current)
			if err := f.overlay(cmd, &req); err != nil {
				return err
			}
			if err := req.Validate(uid); err != nil {
				return err
			}
			if a.dryRun {
				preview := userPreviewBodyForUpdate(uid, req)
				if req.Password != "" {
					preview["password"] = "<sealed-on-send>"
				}
				return a.previewRequest(http.MethodPost, "/v1/user/edit", preview)
			}
			if err := users.Update(cmd.Context(), c, uid, req); err != nil {
				return err
			}
			return a.printResult(userUpdateResult{UID: uid})
		},
	}
	f.add(cmd)
	return cmd
}

// userUpdateResult is the output of "ugreen user update".
type userUpdateResult struct {
	UID int `json:"uid"`
}

func (r userUpdateResult) String() string {
	return fmt.Sprintf("updated user %d", r.UID)
}

// userDeleteResult is the output of "ugreen user delete".
type userDeleteResult struct {
	UID int `json:"uid"`
}

func (r userDeleteResult) String() string {
	return fmt.Sprintf("deleted user %d", r.UID)
}

func newUserDeleteCmd(a *app) *cobra.Command {
	var password string
	cmd := &cobra.Command{
		Use:   "delete <uid>",
		Short: "Delete a local user",
		Long: `Deletes a local user (DELETE /v1/user/delete). The operation is
password-protected: the current user's password is RSA-sealed and sent in
the X-CurPass-Token header, as the web UI does. --current-password
defaults to the login password; a wrong password fails with error 1115 (incorrect
password). With --dry-run the request is previewed without sending it
(the password header is sealed on send).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			uid, err := parseUID(args[0])
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodDelete, "/v1/user/delete", []int{uid})
			}
			c, creds, err := a.clientWithSession()
			if err != nil {
				return err
			}
			pw := password
			if pw == "" {
				pw = creds.Password
			}
			if err := users.Delete(cmd.Context(), c, uid, pw); err != nil {
				return err
			}
			return a.printResult(userDeleteResult{UID: uid})
		},
	}
	cmd.Flags().StringVar(&password, "current-password", "", "current NAS password for the operation (defaults to the login password)")
	return cmd
}

// parseUID parses a numeric user id.
func parseUID(s string) (int, error) {
	uid, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || uid <= 0 {
		return 0, fmt.Errorf("invalid uid %q (want a positive integer)", s)
	}
	return uid, nil
}

// userPreviewBody is the previewed wire body of a user create.
func userPreviewBody(req users.CreateRequest) map[string]any {
	return map[string]any{
		"username": req.Username, "password": req.Password,
		"email": req.Email, "description": req.Description,
		"role": req.Role, "groups": previewGroups(req.Groups),
		"enable_home_dir": req.EnableHomeDir, "deny_change_pwd": req.DenyChangePwd,
		"dir_quota": req.DirQuota, "unit": req.Unit,
	}
}

// userPreviewBodyForUpdate is the previewed wire body of a user update.
func userPreviewBodyForUpdate(uid int, req users.UpdateRequest) map[string]any {
	return map[string]any{
		"uid": uid, "username": req.Username,
		"email": req.Email, "description": req.Description,
		"role": req.Role, "groups": previewGroups(req.Groups),
		"enable_home_dir": req.EnableHomeDir, "deny_change_pwd": req.DenyChangePwd,
		"dir_quota": req.DirQuota, "unit": req.Unit,
		"expire_time": req.ExpireTime, "expire_date": req.ExpireDate,
	}
}

// previewGroups renders the group-name list as the wire's name objects.
func previewGroups(names []string) []map[string]string {
	out := make([]map[string]string, len(names))
	for i, name := range names {
		out[i] = map[string]string{"name": name}
	}
	return out
}
