// Package users is the resource package for the users domain of the UGOS
// Pro API: local accounts on a UGOS NAS — create, read, update, delete,
// and list them. See docs/api.md for the endpoint inventory and
// docs/domains/users.md for the per-domain documentation.
package users

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// Group is one group membership reported on a User, captured from the
// real NAS (UGOS Pro 1.17.0.0095): the group id and its name.
type Group struct {
	GID  int    `json:"gid"`
	Name string `json:"name"`
}

// Unit is the quota unit of a user's personal folder: MB, GB, or TB.
type Unit int

const (
	UnitMB Unit = 1
	UnitGB Unit = 2
	UnitTB Unit = 3
)

// OTPInfo is the user's two-factor authentication state, the otp_info
// section of the captured user shape.
type OTPInfo struct {
	Issuer      string `json:"issuer"`
	Account     string `json:"account"`
	Secret      string `json:"secret"`
	CreateTime  string `json:"create_time"`
	VerifyTime  string `json:"verify_time"`
	Status      int    `json:"status"`
	UrgentEmail string `json:"urgent_email"`
}

// User is one local account, the shape of GET /v1/user/list and GET
// /v1/user/uid/{uid} captured from the Control Panel (UGOS Pro
// 1.17.0.0095).
type User struct {
	UID             int     `json:"uid"`
	UGreenNo        int     `json:"ugreen_no"`
	IconModifyTime  int64   `json:"icon_modify_time_sec"`
	Invite          bool    `json:"invite"`
	AccountType     int     `json:"account_type"`
	Fullname        string  `json:"fullname"`
	OTPInfo         OTPInfo `json:"otp_info"`
	IsDomain        bool    `json:"is_domain"`
	EmailEncrypted  string  `json:"email_encrypted,omitempty"`
	Sex             int     `json:"sex"`
	CloudBackup     bool    `json:"cloud_backup"`
	Role            string  `json:"role"`
	AuthList        any     `json:"auth_list"`
	EnableChangePwd bool    `json:"enable_change_pwd"`
	DenyChangePwd   bool    `json:"deny_change_pwd"`
	EnableHomeDir   bool    `json:"enable_home_dir"`
	Username        string  `json:"username"`
	Nickname        string  `json:"nickname"`
	Phone           string  `json:"phone"`
	Email           string  `json:"email"`
	Description     string  `json:"description"`
	ExpireTime      int64   `json:"expire_time"`
	ExpireDate      string  `json:"expire_date"`
	IsExpired       bool    `json:"is_expired"`
	Groups          []Group `json:"groups"`
	MobileGuide     bool    `json:"mobile_guide"`
	DirQuota        int64   `json:"dir_quota"`
	Unit            Unit    `json:"unit"`
}

// GroupNames returns the user's group names in order.
func (u User) GroupNames() []string {
	names := make([]string, len(u.Groups))
	for i, g := range u.Groups {
		names[i] = g.Name
	}
	return names
}

// List fetches the local users (GET /v1/user/list), the Control Panel's
// User Management list. The response wraps the users in data.list.
func List(ctx context.Context, c *client.Client) ([]User, error) {
	var out struct {
		List []User `json:"list"`
	}
	query := url.Values{"reverse": {"false"}}
	if err := c.DoWithHeaders(ctx, http.MethodGet, "/v1/user/list", nil, query,
		http.Header{"api-version": {"2"}}, &out); err != nil {
		return nil, err
	}
	return out.List, nil
}

// Get fetches one user by uid (GET /v1/user/uid/{uid}). A uid <= 0 fails
// with a *validate.Error before any request is sent; an unknown uid
// answers *client.NotFoundError.
func Get(ctx context.Context, c *client.Client, uid int) (*User, error) {
	if err := uidError(uid); err != nil {
		return nil, err
	}
	var out User
	if err := c.DoWithHeaders(ctx, http.MethodGet, fmt.Sprintf("/v1/user/uid/%d", uid), nil, nil,
		http.Header{"api-version": {"2"}}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Roles accepted by the NAS user manager, as reported by the captured
// web UI: a standard user or an administrator.
const (
	RoleAdmin = "admin"
	RoleUser  = "users"
)

// groupWire is the group object the user create/edit body carries: only
// the name, as captured from the web UI.
type groupWire struct {
	Name string `json:"name"`
}

// groupsWire converts group names to the wire objects. A nil list becomes
// an empty JSON array, matching the form's empty group selection.
func groupsWire(names []string) []groupWire {
	out := make([]groupWire, len(names))
	for i, name := range names {
		out[i] = groupWire{Name: name}
	}
	return out
}

// roleError returns the typed validation error for an invalid role, or
// nil. The validator's Required handles the empty case, so this only
// covers a non-empty unknown value.
func roleError(role string) error {
	if role == "" || role == RoleAdmin || role == RoleUser {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: "role", Msg: "must be one of admin, users"},
	}}
}

// quotaError returns the typed validation error for a negative directory
// quota, or nil.
func quotaError(quota int64) error {
	if quota >= 0 {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: "dir_quota", Msg: "must not be negative"},
	}}
}

// unitError returns the typed validation error for an unknown quota unit.
// allowUnset permits 0, which the NAS uses when no quota is set.
func unitError(unit Unit, allowUnset bool) error {
	if unit >= UnitMB && unit <= UnitTB {
		return nil
	}
	if allowUnset && unit == 0 {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: "unit", Msg: "must be 1 (MB), 2 (GB), or 3 (TB)"},
	}}
}

// uidError returns the typed validation error for a non-positive uid, or
// nil.
func uidError(uid int) error {
	if uid > 0 {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: "uid", Msg: "must be a positive integer"},
	}}
}

// CreateRequest is the body of POST /v1/user/create, as captured from the
// web UI: the account fields, the selected group names, the personal
// folder flag, and the password. The NAS assigns the uid and defaults the
// expiry (unlimited), so CreateRequest carries no expiry fields.
type CreateRequest struct {
	Username      string
	Password      string
	Email         string
	Description   string
	Role          string
	Groups        []string
	EnableHomeDir bool
	DenyChangePwd bool
	DirQuota      int64
	Unit          Unit
}

// Validate checks the request's required fields and dependencies.
func (r CreateRequest) Validate() error {
	var v validate.Validator
	v.Required("username", r.Username)
	v.Required("password", r.Password)
	v.Required("role", r.Role)
	if err := v.Err(); err != nil {
		return err
	}
	if err := roleError(r.Role); err != nil {
		return err
	}
	if err := quotaError(r.DirQuota); err != nil {
		return err
	}
	return unitError(r.Unit, true)
}

// createBody is the wire shape of CreateRequest. The password is
// RSA-sealed before sending, as the web UI does.
type createBody struct {
	Username      string      `json:"username"`
	Password      string      `json:"password"`
	Email         string      `json:"email"`
	Description   string      `json:"description"`
	Role          string      `json:"role"`
	Groups        []groupWire `json:"groups"`
	EnableHomeDir bool        `json:"enable_home_dir"`
	DenyChangePwd bool        `json:"deny_change_pwd"`
	DirQuota      int64       `json:"dir_quota"`
	Unit          Unit        `json:"unit"`
}

// Create creates a local user (POST /v1/user/create). The username is
// validated with the web UI's availability endpoint, then the password is
// RSA-sealed with a fresh key from POST /v1/verify/check and validated
// against the password-policy endpoint before submission. Password,
// Username, and Role are required, Role must be admin or users, and
// DirQuota must not be negative — failures return a *validate.Error
// before any request is sent. A taken username returns the server's
// *client.Error with code 1007. The NAS assigns and returns the new uid.
func Create(ctx context.Context, c *client.Client, req CreateRequest) (int, error) {
	if err := req.Validate(); err != nil {
		return 0, err
	}
	if err := checkName(ctx, c, req.Username); err != nil {
		return 0, err
	}
	sealed, err := c.SealPassword(ctx, req.Password)
	if err != nil {
		return 0, err
	}
	if err := checkPasswordSealed(ctx, c, req.Username, sealed); err != nil {
		return 0, err
	}
	unit := req.Unit
	if unit == 0 {
		unit = UnitGB
	}
	body := createBody{
		Username: req.Username, Password: sealed, Email: req.Email,
		Description: req.Description, Role: req.Role,
		Groups:        groupsWire(req.Groups),
		EnableHomeDir: req.EnableHomeDir, DenyChangePwd: req.DenyChangePwd,
		DirQuota: req.DirQuota, Unit: unit,
	}
	var out struct {
		Result int `json:"result"`
	}
	if err := c.Post(ctx, "/v1/user/create", body, &out); err != nil {
		return 0, err
	}
	return out.Result, nil
}

// UpdateRequest carries the editable fields of a user. It is the write
// half of read-modify-write: read the current user with Get,
// UpdateRequestFromUser, change only the named fields, and send it back
// via Update. Password is optional; empty leaves it unchanged.
type UpdateRequest struct {
	Username      string
	Password      string
	Email         string
	Description   string
	Role          string
	Groups        []string
	EnableHomeDir bool
	DenyChangePwd bool
	DirQuota      int64
	Unit          Unit
	ExpireTime    int64
	ExpireDate    string
}

// UpdateRequestFromUser builds an UpdateRequest from the current user, so
// a caller can overlay only the fields it means to change.
func UpdateRequestFromUser(u User) UpdateRequest {
	return UpdateRequest{
		Username:      u.Username,
		Email:         u.Email,
		Description:   u.Description,
		Role:          u.Role,
		Groups:        u.GroupNames(),
		EnableHomeDir: u.EnableHomeDir,
		DenyChangePwd: u.DenyChangePwd,
		DirQuota:      u.DirQuota,
		Unit:          u.Unit,
		ExpireTime:    u.ExpireTime,
		ExpireDate:    u.ExpireDate,
	}
}

// Validate checks the request's required fields and dependencies. uid is
// the user being updated.
func (r UpdateRequest) Validate(uid int) error {
	if err := uidError(uid); err != nil {
		return err
	}
	var v validate.Validator
	v.Required("username", r.Username)
	v.Required("role", r.Role)
	if err := v.Err(); err != nil {
		return err
	}
	if err := roleError(r.Role); err != nil {
		return err
	}
	if err := quotaError(r.DirQuota); err != nil {
		return err
	}
	return unitError(r.Unit, true)
}

// updateBody is the wire shape of UpdateRequest, as captured from the web
// UI: the fields of the create body plus uid and the expiry, and a
// password only when it is being changed.
type updateBody struct {
	UID           int         `json:"uid"`
	Username      string      `json:"username"`
	Password      string      `json:"password,omitempty"`
	Email         string      `json:"email"`
	Description   string      `json:"description"`
	Role          string      `json:"role"`
	Groups        []groupWire `json:"groups"`
	EnableHomeDir bool        `json:"enable_home_dir"`
	DenyChangePwd bool        `json:"deny_change_pwd"`
	DirQuota      int64       `json:"dir_quota"`
	Unit          Unit        `json:"unit"`
	ExpireTime    int64       `json:"expire_time"`
	ExpireDate    string      `json:"expire_date"`
}

// Update updates a user (POST /v1/user/edit). The API is a full
// replacement, so read the current user and overlay only the fields you
// mean to change (UpdateRequestFromUser). Username and Role are required;
// a non-empty Password is RSA-sealed and validated against the password
// policy, and an empty one leaves the password unchanged. An unknown uid
// answers *client.NotFoundError.
func Update(ctx context.Context, c *client.Client, uid int, req UpdateRequest) error {
	if err := req.Validate(uid); err != nil {
		return err
	}
	body := updateBody{
		UID: uid, Username: req.Username, Email: req.Email,
		Description: req.Description, Role: req.Role,
		Groups:        groupsWire(req.Groups),
		EnableHomeDir: req.EnableHomeDir, DenyChangePwd: req.DenyChangePwd,
		DirQuota: req.DirQuota, Unit: req.Unit,
		ExpireTime: req.ExpireTime, ExpireDate: req.ExpireDate,
	}
	if req.Password != "" {
		sealed, err := c.SealPassword(ctx, req.Password)
		if err != nil {
			return err
		}
		if err := checkPasswordSealed(ctx, c, req.Username, sealed); err != nil {
			return err
		}
		body.Password = sealed
	}
	return c.Post(ctx, "/v1/user/edit", body, nil)
}

// Delete deletes a user (DELETE /v1/user/delete). The operation is
// password-protected: the current user's password is RSA-sealed with a
// fresh key from POST /v1/verify/check and sent in the X-CurPass-Token
// header, as captured from the web UI. A wrong password answers 1115
// (client.CodeBadPassword); a password sealed with the wrong key answers
// 1006 (client.CodePasswordDecrypt). A uid <= 0 or an empty password
// returns a *validate.Error before any request is sent.
func Delete(ctx context.Context, c *client.Client, uid int, password string) error {
	if err := uidError(uid); err != nil {
		return err
	}
	var v validate.Validator
	v.Required("password", password)
	if err := v.Err(); err != nil {
		return err
	}
	sealed, err := c.SealPassword(ctx, password)
	if err != nil {
		return err
	}
	header := http.Header{"X-CurPass-Token": {sealed}}
	return c.DoWithHeaders(ctx, http.MethodDelete, "/v1/user/delete",
		[]int{uid}, nil, header, nil)
}

// CheckName reports whether a username is free (POST
// /v1/user/name/check), the validator the web UI calls on blur. A taken
// name answers 1007 (client.CodeUsernameExists), which CheckName maps to
// false without an error; other failures are returned.
func CheckName(ctx context.Context, c *client.Client, name string) (bool, error) {
	err := checkName(ctx, c, name)
	if err == nil {
		return true, nil
	}
	var ugosErr *client.Error
	if errors.As(err, &ugosErr) && ugosErr.Code == client.CodeUsernameExists {
		return false, nil
	}
	return false, err
}

// checkName runs the username availability validator and returns the raw
// typed error, so Create can surface the 1007 duplicate-name rejection.
func checkName(ctx context.Context, c *client.Client, name string) error {
	var v validate.Validator
	v.Required("name", name)
	if err := v.Err(); err != nil {
		return err
	}
	return c.Post(ctx, "/v1/user/name/check", map[string]string{"name": name}, nil)
}

// CheckPassword validates a password against the NAS password policy
// (POST /v1/user/rule/password), the validator the web UI calls before
// moving to the next create step. The password is RSA-sealed before
// sending, matching the captured request; a rejected password returns the
// server's typed error.
func CheckPassword(ctx context.Context, c *client.Client, username, password string) error {
	var v validate.Validator
	v.Required("username", username)
	v.Required("password", password)
	if err := v.Err(); err != nil {
		return err
	}
	sealed, err := c.SealPassword(ctx, password)
	if err != nil {
		return err
	}
	return checkPasswordSealed(ctx, c, username, sealed)
}

// checkPasswordSealed validates an already-sealed password against the
// NAS password policy. Create and Update seal once and reuse the value
// for both the policy check and the create/edit body, matching the web
// UI's two-step flow.
func checkPasswordSealed(ctx context.Context, c *client.Client, username, sealed string) error {
	return c.Post(ctx, "/v1/user/rule/password",
		map[string]string{"username": username, "password": sealed}, nil)
}
