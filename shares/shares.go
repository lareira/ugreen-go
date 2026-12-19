// Package shares is the resource package for the shared-folders domain of
// the UGOS Pro API: top-level folders on a volume published to the network
// — create, read, update, delete, and list them, plus their per-path access
// rules that reference local users and groups. See docs/api.md for the
// endpoint inventory and docs/domains/shares.md for the per-domain
// documentation.
package shares

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// Unit is the quota unit of a shared folder, the web UI's enum: MB = 0,
// GB = 1, TB = 2. A quota of 0 means no limit.
type Unit int

const (
	UnitMB Unit = 0
	UnitGB Unit = 1
	UnitTB Unit = 2
)

// Share is one shared folder as GET /v1/filemgr/getShareList lists it: the
// id the settings endpoints use, its name and absolute path, the volume's
// filesystem, the owner, and the Time Machine flag.
type Share struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Filesystem string `json:"filesystem"`
	Owner      string `json:"owner"`
	TimeBackup bool   `json:"time_backup"`
	Ctime      int64  `json:"ctime"`
	Mtime      int64  `json:"mtime"`
}

// Info is one share's settings, the data of
// GET /v1/filemgr/getShareFolderInfo: the share's identity, the volume it
// lives on, its quota and unit, the checksum and visibility flags, and its
// encryption state.
type Info struct {
	ID                int    `json:"id"`
	Name              string `json:"name"`
	Path              string `json:"path"`
	Volume            string `json:"volume"`
	Quota             int64  `json:"quota"`
	Unit              Unit   `json:"unit"`
	DataCheck         bool   `json:"data_check"`
	NetworkPlacesHide bool   `json:"network_places_hide"`
	NoPermissionHide  bool   `json:"no_permission_hide"`
	EncryptStatus     int    `json:"encrypt_status"`
	Owner             string `json:"owner"`
}

// PrincipalType names the kind of principal an access rule references.
type PrincipalType string

const (
	PrincipalUser  PrincipalType = "user"
	PrincipalGroup PrincipalType = "group"
)

// Permission masks accepted and reported by the path ACL. The web UI writes
// None, Read, ReadWrite (to set an entry) and Inherit (to clear it); the
// list may report 5 as read and 6 as read and write.
const (
	AccessInherit = -1
	AccessNone    = 0
	// AccessRead and AccessReadWrite are the masks the web UI writes.
	AccessRead      = 4
	AccessReadWrite = 7
	// AccessReadReported and AccessReadWriteReported are the equivalent
	// masks the ACL may report on read; they are not written back.
	AccessReadReported      = 5
	AccessReadWriteReported = 6
)

// Permission is one access rule that references a local user or group by
// name. IsAdmin is the flag the web UI sends alongside a user.
type Permission struct {
	Type    PrincipalType `json:"type"`
	Name    string        `json:"name"`
	Mask    int           `json:"permission_mask"`
	IsAdmin bool          `json:"is_admin,omitempty"`
}

// AccessName returns the human name of a permission mask: none, read, rw,
// inherit, or "mask <n>" for an unknown value.
func AccessName(mask int) string {
	switch mask {
	case AccessNone:
		return "none"
	case AccessRead, AccessReadReported:
		return "read"
	case AccessReadWrite, AccessReadWriteReported:
		return "rw"
	case AccessInherit:
		return "inherit"
	default:
		return fmt.Sprintf("mask %d", mask)
	}
}

// ParseAccess parses a permission name accepted by the CLI and MCP tools:
// none, read, rw, and inherit. It returns the mask the web UI writes.
func ParseAccess(text string) (int, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "none":
		return AccessNone, nil
	case "read":
		return AccessRead, nil
	case "rw":
		return AccessReadWrite, nil
	case "inherit":
		return AccessInherit, nil
	default:
		return 0, fmt.Errorf("unknown access %q (use none, read, rw, or inherit)", text)
	}
}

// ACL is the access list of one path, the data of
// GET /v2/filemgr/pathAcl: one entry per group, each listing its members.
// A group with no members is not listed.
type ACL struct {
	Groups           []ACLGroup `json:"acls"`
	NoPermissionHide bool       `json:"no_permission_hide"`
	TotalUsers       int        `json:"total_users"`
}

// ACLGroup is one group in an access list. SelectPermissions is the mask
// set on this path (-1 when none is set); PermissionMask is the effective
// access.
type ACLGroup struct {
	Name              string    `json:"name"`
	FullName          string    `json:"full_name"`
	GID               int       `json:"gid"`
	PermissionMask    int       `json:"permission_mask"`
	SelectPermissions int       `json:"select_permissions"`
	ParentPermissions int       `json:"parent_permissions"`
	Users             []ACLUser `json:"users"`
}

// ACLUser is one user in an access list, with the same three masks as a
// group.
type ACLUser struct {
	Username          string `json:"username"`
	FullName          string `json:"full_name"`
	UID               int    `json:"uid"`
	IsAdmin           bool   `json:"is_admin"`
	PermissionMask    int    `json:"permission_mask"`
	SelectPermissions int    `json:"select_permissions"`
	ParentPermissions int    `json:"parent_permissions"`
}

// User returns the named user from anywhere in the ACL, or nil.
func (a ACL) User(name string) *ACLUser {
	for _, group := range a.Groups {
		for i := range group.Users {
			if group.Users[i].Username == name {
				return &group.Users[i]
			}
		}
	}
	return nil
}

// ResolveIsAdmin copies each user rule's administrator flag from the ACL, so
// a SetPermissions call sends the is_admin value the web UI sends. Rules for
// users the ACL does not list keep whatever flag they carry.
func (a ACL) ResolveIsAdmin(changes []Permission) {
	for i := range changes {
		if changes[i].Type != PrincipalUser {
			continue
		}
		if user := a.User(changes[i].Name); user != nil {
			changes[i].IsAdmin = user.IsAdmin
		}
	}
}

// ResolveUserAdmins sets each user rule's administrator flag from a
// username-to-administrator map, so a create body carries the is_admin value
// the web UI sends. A user the map does not name is marked non-administrator.
// Group rules are left alone.
func ResolveUserAdmins(changes []Permission, admins map[string]bool) {
	for i := range changes {
		if changes[i].Type == PrincipalUser {
			changes[i].IsAdmin = admins[changes[i].Name]
		}
	}
}

// List fetches the shared folders (GET /v1/filemgr/getShareList), the
// response's result array.
func List(ctx context.Context, c *client.Client) ([]Share, error) {
	var out struct {
		Result []Share `json:"result"`
	}
	if err := c.Get(ctx, "/v1/filemgr/getShareList", nil, &out); err != nil {
		return nil, err
	}
	return out.Result, nil
}

// Get fetches one share's settings (GET /v1/filemgr/getShareFolderInfo).
// An id <= 0 fails with a *validate.Error before any request is sent; an
// unknown id answers *client.NotFoundError.
func Get(ctx context.Context, c *client.Client, id int) (*Info, error) {
	if err := idError(id); err != nil {
		return nil, err
	}
	var out Info
	query := url.Values{"id": {strconv.Itoa(id)}}
	if err := c.Get(ctx, "/v1/filemgr/getShareFolderInfo", query, &out); err != nil {
		return nil, err
	}
	if out.ID == 0 {
		out.ID = id
	}
	return &out, nil
}

// ResolvePath turns a share id or an absolute path into the path the ACL
// and delete endpoints take. A target that starts with "/" is a path; any
// other target is parsed as an id and looked up with Get.
func ResolvePath(ctx context.Context, c *client.Client, target string) (string, error) {
	if strings.HasPrefix(target, "/") {
		return target, nil
	}
	id, err := strconv.Atoi(strings.TrimSpace(target))
	if err != nil || id <= 0 {
		return "", fmt.Errorf("invalid share %q (want a positive id or an absolute path)", target)
	}
	info, err := Get(ctx, c, id)
	if err != nil {
		return "", err
	}
	return info.Path, nil
}

// NameLimit is the longest share name the web UI accepts.
const NameLimit = 80

// reservedNames are the folder names UGOS keeps for its own use; a share
// may not take them in any case.
var reservedNames = map[string]bool{
	"personal_folder": true,
	"homes":           true,
	"home":            true,
}

// idError returns the typed validation error for a non-positive id, or nil.
func idError(id int) error {
	if id > 0 {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: "id", Msg: "must be a positive integer"},
	}}
}

// nameError returns the typed validation error for an invalid share name,
// or nil. The validator's Required handles the empty case.
func nameError(name string) error {
	if name == "" {
		return nil
	}
	fields := make([]validate.FieldError, 0, 1)
	add := func(msg string) {
		fields = append(fields, validate.FieldError{Field: "name", Msg: msg})
	}
	if len([]rune(name)) > NameLimit {
		add(fmt.Sprintf("must be at most %d characters", NameLimit))
	}
	if name != strings.TrimSpace(name) {
		add("must not start or end with a space")
	}
	if strings.ContainsAny(name, `/\`) {
		add("must not contain a slash")
	}
	if strings.HasPrefix(name, "@") {
		add("must not start with '@'")
	}
	if reservedNames[strings.ToLower(name)] {
		add("is reserved")
	}
	if len(fields) == 0 {
		return nil
	}
	return &validate.Error{Fields: fields}
}

// quotaError returns the typed validation error for a negative quota, or
// nil.
func quotaError(quota int64) error {
	if quota >= 0 {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: "quota", Msg: "must not be negative"},
	}}
}

// unitError returns the typed validation error for an unknown quota unit.
func unitError(unit Unit) error {
	if unit >= UnitMB && unit <= UnitTB {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: "unit", Msg: "must be 0 (MB), 1 (GB), or 2 (TB)"},
	}}
}

// permissionErrors returns the typed validation errors for the access
// rules, or nil.
func permissionErrors(perms []Permission) error {
	fields := make([]validate.FieldError, 0, len(perms))
	for i, p := range perms {
		field := fmt.Sprintf("permissions[%d]", i)
		if p.Type != PrincipalUser && p.Type != PrincipalGroup {
			fields = append(fields, validate.FieldError{
				Field: field + ".type", Msg: "must be user or group",
			})
		}
		if strings.TrimSpace(p.Name) == "" {
			fields = append(fields, validate.FieldError{
				Field: field + ".name", Msg: "must not be empty",
			})
		}
		switch p.Mask {
		case AccessInherit, AccessNone, AccessRead, AccessReadWrite:
		default:
			fields = append(fields, validate.FieldError{
				Field: field + ".permission_mask",
				Msg:   "must be -1, 0, 4, or 7",
			})
		}
	}
	if len(fields) == 0 {
		return nil
	}
	return &validate.Error{Fields: fields}
}

// ValidatePermissions checks access rules before any request is sent. It
// rejects an empty list, an unknown principal type, an empty name, and a
// mask the web UI does not write.
func ValidatePermissions(perms []Permission) error {
	if len(perms) == 0 {
		return &validate.Error{Fields: []validate.FieldError{
			{Field: "permissions", Msg: "must not be empty"},
		}}
	}
	return permissionErrors(perms)
}

// CreateRequest is the body of POST /v2/filemgr/createShareFolder: the
// volume and name, the quota and unit, the checksum and visibility flags,
// the recycle-bin settings, and the initial access rules. NewCreateRequest
// fills the web UI's defaults.
type CreateRequest struct {
	Volume                string
	Name                  string
	Quota                 int64
	Unit                  Unit
	DataCheck             bool
	NetworkPlacesHide     bool
	NoPermissionHide      bool
	Permissions           []Permission
	EnableRecycle         bool
	AllowOnlyAdminRecycle bool
}

// NewCreateRequest returns a create request with the web UI's defaults: no
// quota, GB units, no checksums, visible in the network, hidden from users
// without access, and a recycle bin limited to administrators.
func NewCreateRequest(volume, name string) CreateRequest {
	return CreateRequest{
		Volume: volume, Name: name, Unit: UnitGB,
		NoPermissionHide: true, EnableRecycle: true,
		AllowOnlyAdminRecycle: true,
	}
}

// Validate checks the request's required fields and dependencies.
func (r CreateRequest) Validate() error {
	var v validate.Validator
	v.Required("volume", r.Volume)
	v.Required("name", r.Name)
	if err := v.Err(); err != nil {
		return err
	}
	if err := nameError(r.Name); err != nil {
		return err
	}
	if err := quotaError(r.Quota); err != nil {
		return err
	}
	if err := unitError(r.Unit); err != nil {
		return err
	}
	return permissionErrors(r.Permissions)
}

// permissionWire is the wire shape of Permission.
type permissionWire struct {
	Type    PrincipalType `json:"type"`
	Name    string        `json:"name"`
	Mask    int           `json:"permission_mask"`
	IsAdmin bool          `json:"is_admin"`
}

// permissionsWire converts permissions to the wire shape. A nil list
// becomes an empty JSON array.
func permissionsWire(perms []Permission) []permissionWire {
	out := make([]permissionWire, len(perms))
	for i, p := range perms {
		out[i] = permissionWire(p)
	}
	return out
}

// createBody is the wire shape of CreateRequest, matching the web UI's
// flat dialog body. Encryption is never requested.
type createBody struct {
	Volume                string           `json:"volume"`
	Name                  string           `json:"name"`
	Quota                 int64            `json:"quota"`
	Unit                  Unit             `json:"unit"`
	DataCheck             bool             `json:"data_check"`
	NetworkPlacesHide     bool             `json:"network_places_hide"`
	NoPermissionHide      bool             `json:"no_permission_hide"`
	Permissions           []permissionWire `json:"permissions"`
	EnableRecycle         bool             `json:"enable_recycle"`
	AllowOnlyAdminRecycle bool             `json:"allow_only_admin_recycle"`
	OpenEncrypt           bool             `json:"open_encrypt"`
	EncryptSessionID      string           `json:"encrypt_session_id"`
}

// Create creates a shared folder (POST /v2/filemgr/createShareFolder) and
// returns the new share. Volume and name are required; the name may not be
// empty, over 80 characters, only a reserved UGOS folder name, start with
// '@', or contain a slash. The quota may not be negative and the unit must
// be MB, GB, or TB. Access rules reference existing local users and groups.
// Failures return a *validate.Error before any request is sent.
func Create(ctx context.Context, c *client.Client, req CreateRequest) (*Share, error) {
	if err := req.Validate(); err != nil {
		return nil, err
	}
	body := createBody{
		Volume: req.Volume, Name: req.Name, Quota: req.Quota, Unit: req.Unit,
		DataCheck: req.DataCheck, NetworkPlacesHide: req.NetworkPlacesHide,
		NoPermissionHide: req.NoPermissionHide,
		Permissions:      permissionsWire(req.Permissions),
		EnableRecycle:    req.EnableRecycle, AllowOnlyAdminRecycle: req.AllowOnlyAdminRecycle,
	}
	var out Share
	if err := c.Post(ctx, "/v2/filemgr/createShareFolder", body, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateRequest carries the editable settings of a share. It is the write
// half of read-modify-write: read the current share with Get,
// UpdateRequestFromInfo, change only the named fields, and send it back
// via Update. Access rules are edited separately with GetACL and
// SetPermissions.
type UpdateRequest struct {
	Name              string
	Volume            string
	Quota             int64
	Unit              Unit
	DataCheck         bool
	NetworkPlacesHide bool
	NoPermissionHide  bool
}

// UpdateRequestFromInfo builds an UpdateRequest from the current settings,
// so a caller can overlay only the fields it means to change.
func UpdateRequestFromInfo(info Info) UpdateRequest {
	return UpdateRequest{
		Name: info.Name, Volume: info.Volume, Quota: info.Quota, Unit: info.Unit,
		DataCheck: info.DataCheck, NetworkPlacesHide: info.NetworkPlacesHide,
		NoPermissionHide: info.NoPermissionHide,
	}
}

// Validate checks the request's required fields and dependencies. id is
// the share being updated.
func (r UpdateRequest) Validate(id int) error {
	if err := idError(id); err != nil {
		return err
	}
	var v validate.Validator
	v.Required("name", r.Name)
	v.Required("volume", r.Volume)
	if err := v.Err(); err != nil {
		return err
	}
	if err := nameError(r.Name); err != nil {
		return err
	}
	if err := quotaError(r.Quota); err != nil {
		return err
	}
	return unitError(r.Unit)
}

// shareSettings is the nested settings object of the update body.
type shareSettings struct {
	DataCheck         bool   `json:"data_check"`
	Name              string `json:"name"`
	NetworkPlacesHide bool   `json:"network_places_hide"`
	Quota             int64  `json:"quota"`
	Volume            string `json:"volume"`
	Unit              Unit   `json:"unit"`
}

// updateBody is the wire shape of UpdateRequest. The settings sit inside
// set_share_folder_info; no_permission_hide travels beside it (a body with
// the settings at the top level is accepted by the NAS and changes
// nothing). Access rules are a separate call, so permissions stays empty.
type updateBody struct {
	ID               int              `json:"id"`
	Settings         shareSettings    `json:"set_share_folder_info"`
	Permissions      []permissionWire `json:"permissions"`
	NoPermissionHide bool             `json:"no_permission_hide"`
}

// Update updates a share's settings (POST
// /v1/filemgr/updateShareFolderInfo). Read the current settings and overlay
// only the fields you mean to change (UpdateRequestFromInfo). An unknown id
// answers *client.NotFoundError.
func Update(ctx context.Context, c *client.Client, id int, req UpdateRequest) error {
	if err := req.Validate(id); err != nil {
		return err
	}
	body := updateBody{
		ID: id,
		Settings: shareSettings{
			DataCheck: req.DataCheck, Name: req.Name,
			NetworkPlacesHide: req.NetworkPlacesHide, Quota: req.Quota,
			Volume: req.Volume, Unit: req.Unit,
		},
		Permissions:      permissionsWire(nil),
		NoPermissionHide: req.NoPermissionHide,
	}
	return c.Post(ctx, "/v1/filemgr/updateShareFolderInfo", body, nil)
}

// Delete deletes a shared folder and everything in it (DELETE
// /v2/filemgr/delSharedFolder). The operation is password-protected: the
// login password is RSA-sealed with a fresh key from POST /v1/verify/check
// and sent in the X-CurPass-Token header. A wrong password answers 1115
// (client.CodeBadPassword). Path is the share's absolute path
// (Share.Path / Info.Path). An empty path returns a *validate.Error before
// any request is sent; no stored login credentials returns
// client.ErrNoCredentials.
func Delete(ctx context.Context, c *client.Client, path string) error {
	var v validate.Validator
	v.Required("path", path)
	if err := v.Err(); err != nil {
		return err
	}
	sealed, err := c.SealCurrentPassword(ctx)
	if err != nil {
		return err
	}
	header := http.Header{"X-CurPass-Token": {sealed}}
	query := url.Values{"path": {path}}
	return c.DoWithHeaders(ctx, http.MethodDelete, "/v2/filemgr/delSharedFolder", nil, query, header, nil)
}

// GetACL fetches the access rules of a share path (GET
// /v2/filemgr/pathAcl). The result groups users under their groups; each
// entry carries the mask set on this path and the effective mask. An empty
// path returns a *validate.Error before any request is sent.
func GetACL(ctx context.Context, c *client.Client, path string) (*ACL, error) {
	var v validate.Validator
	v.Required("path", path)
	if err := v.Err(); err != nil {
		return nil, err
	}
	var out ACL
	query := url.Values{"path": {path}}
	if err := c.Get(ctx, "/v2/filemgr/pathAcl", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// aclBody is the wire shape of an access-rule update.
type aclBody struct {
	Path        string           `json:"path"`
	Permissions []permissionWire `json:"permissions"`
}

// SetPermissions changes access rules on a share path (POST
// /v1/filemgr/modifyPathAlc). Only the entries named are sent; every other
// entry keeps its access. Each rule references a local user or group by
// name. An empty path or rule list fails with a *validate.Error before any
// request is sent.
func SetPermissions(ctx context.Context, c *client.Client, path string, changes []Permission) error {
	var v validate.Validator
	v.Required("path", path)
	if err := v.Err(); err != nil {
		return err
	}
	if err := ValidatePermissions(changes); err != nil {
		return err
	}
	return c.Post(ctx, "/v1/filemgr/modifyPathAlc", aclBody{
		Path: path, Permissions: permissionsWire(changes),
	}, nil)
}
