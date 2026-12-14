// Package groups is the resource package for the groups domain of the UGOS
// Pro API: local user groups on a UGOS NAS — create, read, update, delete,
// and list them, with membership that references users. See docs/api.md
// for the endpoint inventory and docs/domains/groups.md for the per-domain
// documentation.
package groups

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// Member is one group member: a local user referenced by name, with the
// numeric uid the list reports (0 when the endpoint reports only names).
type Member struct {
	Name string `json:"name"`
	UID  int    `json:"uid,omitempty"`
}

// Group is one local user group, the shape of GET /v1/group/list and GET
// /v1/group/info/{gid}: gid, groupname, description, members, and the last
// update time. Only administrator-created groups are listed; the built-in
// admin/users/ughomeusers groups are not.
type Group struct {
	GID         int      `json:"gid"`
	Name        string   `json:"groupname"`
	Description string   `json:"description"`
	Members     []Member `json:"users"`
	UpdateTime  int64    `json:"utime"`
}

// MemberNames returns the group's member names in order.
func (g Group) MemberNames() []string {
	names := make([]string, len(g.Members))
	for i, m := range g.Members {
		names[i] = m.Name
	}
	return names
}

// List fetches the administrator-created groups (GET /v1/group/list), the
// Control Panel's User Group list.
func List(ctx context.Context, c *client.Client) ([]Group, error) {
	var out struct {
		List []Group `json:"list"`
	}
	query := url.Values{"reverse": {"false"}}
	if err := c.Get(ctx, "/v1/group/list", query, &out); err != nil {
		return nil, err
	}
	return out.List, nil
}

// Get fetches one group by gid (GET /v1/group/info/{gid}). A gid <= 0
// fails with a *validate.Error before any request is sent; an unknown gid
// answers *client.NotFoundError.
func Get(ctx context.Context, c *client.Client, gid int) (*Group, error) {
	if err := gidError(gid); err != nil {
		return nil, err
	}
	var out Group
	if err := c.Get(ctx, fmt.Sprintf("/v1/group/info/%d", gid), nil, &out); err != nil {
		return nil, err
	}
	out.GID = gid
	return &out, nil
}

// Reserved group names the web UI refuses, in any case.
var reservedNames = map[string]bool{
	"root":          true,
	"admin":         true,
	"administrator": true,
	"none":          true,
}

// gidError returns the typed validation error for a non-positive gid, or
// nil.
func gidError(gid int) error {
	if gid > 0 {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: "gid", Msg: "must be a positive integer"},
	}}
}

// nameError returns the typed validation error for an invalid group name,
// or nil. The validator's Required handles the empty case.
func nameError(name string) error {
	if name == "" {
		return nil
	}
	fields := make([]validate.FieldError, 0, 1)
	add := func(msg string) {
		fields = append(fields, validate.FieldError{Field: "groupname", Msg: msg})
	}
	if len([]rune(name)) > 64 {
		add("must be at most 64 characters")
	}
	if name != strings.TrimSpace(name) {
		add("must not start or end with a space")
	}
	if strings.HasPrefix(name, "-") {
		add("must not start with '-'")
	}
	if reservedNames[strings.ToLower(name)] {
		add("is reserved")
	}
	if strings.Trim(name, "0123456789") == "" {
		add("must not be only digits")
	}
	if len(fields) == 0 {
		return nil
	}
	return &validate.Error{Fields: fields}
}

// descriptionError returns the typed validation error for a description
// over 64 characters, or nil.
func descriptionError(description string) error {
	if len([]rune(description)) <= 64 {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: "description", Msg: "must be at most 64 characters"},
	}}
}

// memberWire is the member object the create/edit body carries: only the
// name, as the web UI does.
type memberWire struct {
	Name string `json:"name"`
}

// membersWire converts member names to the wire objects. A nil list
// becomes an empty JSON array, clearing the members.
func membersWire(names []string) []memberWire {
	out := make([]memberWire, len(names))
	for i, name := range names {
		out[i] = memberWire{Name: name}
	}
	return out
}

// CreateRequest is the body of POST /v1/group/create: the group name, its
// description, and the member usernames. Members may be empty.
type CreateRequest struct {
	Name        string
	Description string
	Members     []string
}

// Validate checks the request's required fields and dependencies.
func (r CreateRequest) Validate() error {
	var v validate.Validator
	v.Required("groupname", r.Name)
	if err := v.Err(); err != nil {
		return err
	}
	if err := nameError(r.Name); err != nil {
		return err
	}
	return descriptionError(r.Description)
}

// createBody is the wire shape of CreateRequest.
type createBody struct {
	Name        string       `json:"groupname"`
	Description string       `json:"description"`
	Members     []memberWire `json:"users"`
}

// Create creates a local user group (POST /v1/group/create) and returns
// the NAS-assigned gid. Groupname is required and must follow the web UI's
// rules: at most 64 characters, not only digits, not a reserved name, and
// no leading '-' or surrounding spaces; the description is at most 64
// characters. Failures return a *validate.Error before any request is
// sent. An unknown member name returns the server's *client.Error with
// code 9999 (client.CodeOperationFailed).
func Create(ctx context.Context, c *client.Client, req CreateRequest) (int, error) {
	if err := req.Validate(); err != nil {
		return 0, err
	}
	body := createBody{
		Name:        req.Name,
		Description: req.Description,
		Members:     membersWire(req.Members),
	}
	var out struct {
		Result int `json:"result"`
	}
	if err := c.Post(ctx, "/v1/group/create", body, &out); err != nil {
		return 0, err
	}
	return out.Result, nil
}

// UpdateRequest carries the editable fields of a group: its name,
// description, and complete member list. It is the write half of
// read-modify-write: read the current group with Get,
// UpdateRequestFromGroup, change only the named fields, and send it back
// via Update.
type UpdateRequest struct {
	Name        string
	Description string
	Members     []string
}

// UpdateRequestFromGroup builds an UpdateRequest from the current group,
// so a caller can overlay only the fields it means to change.
func UpdateRequestFromGroup(g Group) UpdateRequest {
	return UpdateRequest{
		Name:        g.Name,
		Description: g.Description,
		Members:     g.MemberNames(),
	}
}

// Validate checks the request's required fields and dependencies. gid is
// the group being updated.
func (r UpdateRequest) Validate(gid int) error {
	if err := gidError(gid); err != nil {
		return err
	}
	var v validate.Validator
	v.Required("groupname", r.Name)
	if err := v.Err(); err != nil {
		return err
	}
	if err := nameError(r.Name); err != nil {
		return err
	}
	return descriptionError(r.Description)
}

// updateBody is the wire shape of UpdateRequest. The member list is the
// whole list, not a patch.
type updateBody struct {
	GID         int          `json:"gid"`
	Name        string       `json:"groupname"`
	Description string       `json:"description"`
	Members     []memberWire `json:"users"`
}

// Update updates a group (POST /v1/group/edit). The member list is the
// whole list, so read the current group and overlay only the fields you
// mean to change (UpdateRequestFromGroup). A group can be renamed. An
// unknown gid answers *client.NotFoundError; an unknown member name
// answers code 9999 (client.CodeOperationFailed).
func Update(ctx context.Context, c *client.Client, gid int, req UpdateRequest) error {
	if err := req.Validate(gid); err != nil {
		return err
	}
	body := updateBody{
		GID:         gid,
		Name:        req.Name,
		Description: req.Description,
		Members:     membersWire(req.Members),
	}
	return c.Post(ctx, "/v1/group/edit", body, nil)
}

// Delete deletes a group (DELETE /v1/group/delete). The body is the gid
// array the web UI sends, e.g. [1000]. A gid <= 0 returns a *validate.Error
// before any request is sent.
func Delete(ctx context.Context, c *client.Client, gid int) error {
	if err := gidError(gid); err != nil {
		return err
	}
	return c.Do(ctx, http.MethodDelete, "/v1/group/delete", []int{gid}, nil, nil)
}
