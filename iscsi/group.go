package iscsi

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/lareira/ugreen-go/client"
)

// ListGroups fetches the initiator groups (GET /v1/iscsi/group), the SAN
// Manager's Group list. The NAS returns null results when no group exists;
// ListGroups returns an empty slice instead.
func ListGroups(ctx context.Context, c *client.Client, size int) ([]Group, error) {
	var out struct {
		Results []Group `json:"results"`
		Total   int     `json:"total"`
	}
	query := url.Values{
		"page":      {"1"},
		"page_size": {strconv.Itoa(pageSize(size))},
	}
	if err := c.Get(ctx, "/v1/iscsi/group", query, &out); err != nil {
		return nil, err
	}
	if out.Results == nil {
		out.Results = []Group{}
	}
	return out.Results, nil
}

// CreateGroupRequest is the body of POST /v1/iscsi/group: the group name,
// an optional description, and its initiator IQNs.
type CreateGroupRequest struct {
	Name          string
	Description   string
	InitiatorIQNs []string
}

// Validate checks the request's required fields.
func (r CreateGroupRequest) Validate() error {
	return nameError("name", r.Name)
}

// groupBody is the wire shape of a group create/edit body.
type groupBody struct {
	Name          string   `json:"name"`
	Description   string   `json:"desc"`
	InitiatorIQNs []string `json:"iqns"`
}

// CreateGroup creates an initiator group (POST /v1/iscsi/group). The NAS
// answers an empty data object; the group appears in the list
// asynchronously.
func CreateGroup(ctx context.Context, c *client.Client, req CreateGroupRequest) error {
	if err := req.Validate(); err != nil {
		return err
	}
	iqns := req.InitiatorIQNs
	if iqns == nil {
		iqns = []string{}
	}
	return c.Post(ctx, "/v1/iscsi/group", groupBody{
		Name:          req.Name,
		Description:   req.Description,
		InitiatorIQNs: iqns,
	}, nil)
}

// UpdateGroupRequest is the body of PUT /v1/iscsi/group?id={id}: the whole
// group. Read the current group and overlay only the fields you mean to
// change.
type UpdateGroupRequest struct {
	Name          string
	Description   string
	InitiatorIQNs []string
}

// UpdateGroupRequestFromGroup builds an UpdateGroupRequest from the
// current group, so a caller can overlay only the fields it means to
// change.
func UpdateGroupRequestFromGroup(g Group) UpdateGroupRequest {
	iqns := make([]string, len(g.InitiatorIQNs))
	copy(iqns, g.InitiatorIQNs)
	return UpdateGroupRequest{
		Name:          g.Name,
		Description:   g.Description,
		InitiatorIQNs: iqns,
	}
}

// Validate checks the request for the group being updated.
func (r UpdateGroupRequest) Validate(id int) error {
	if err := idError("id", id); err != nil {
		return err
	}
	return nameError("name", r.Name)
}

// UpdateGroup updates an initiator group (PUT /v1/iscsi/group?id={id}).
// The initiator list is the whole list.
func UpdateGroup(ctx context.Context, c *client.Client, id int, req UpdateGroupRequest) error {
	if err := req.Validate(id); err != nil {
		return err
	}
	iqns := req.InitiatorIQNs
	if iqns == nil {
		iqns = []string{}
	}
	body := groupBody{
		Name:          req.Name,
		Description:   req.Description,
		InitiatorIQNs: iqns,
	}
	return c.Do(ctx, http.MethodPut, "/v1/iscsi/group", body,
		url.Values{"id": {strconv.Itoa(id)}}, nil)
}

// deleteGroupBody is the body of DELETE /v1/iscsi/group.
type deleteGroupBody struct {
	GroupIDs []int `json:"group_ids"`
	Exclude  bool  `json:"exclude"`
}

// DeleteGroup deletes an initiator group (DELETE /v1/iscsi/group). Unlike
// LUN deletion it is not password-protected. Deleting a group that is
// mapped to a LUN answers 9999 (client.CodeOperationFailed).
func DeleteGroup(ctx context.Context, c *client.Client, id int) error {
	if err := idError("id", id); err != nil {
		return err
	}
	return c.Do(ctx, http.MethodDelete, "/v1/iscsi/group",
		deleteGroupBody{GroupIDs: []int{id}}, nil, nil)
}

// GroupExists reports whether a group name is taken (GET
// /v1/iscsi/group/exist?name=...).
func GroupExists(ctx context.Context, c *client.Client, name string) (bool, error) {
	if err := nameError("name", name); err != nil {
		return false, err
	}
	var out struct {
		IsExist bool `json:"is_exist"`
	}
	query := url.Values{"name": {name}}
	if err := c.Get(ctx, "/v1/iscsi/group/exist", query, &out); err != nil {
		return false, err
	}
	return out.IsExist, nil
}

// PredictGroupName returns the next auto-generated group name (GET
// /v1/iscsi/group/predict), e.g. "Group-1".
func PredictGroupName(ctx context.Context, c *client.Client) (string, error) {
	var out struct {
		Name string `json:"name"`
	}
	if err := c.Get(ctx, "/v1/iscsi/group/predict", nil, &out); err != nil {
		return "", err
	}
	return out.Name, nil
}

// GroupBindings reports the LUNs a group is bound to (GET
// /v1/iscsi/group/bind?group_id=...). The web UI uses it before deleting a
// group to warn which LUNs would lose access.
func GroupBindings(ctx context.Context, c *client.Client, id int) ([]LUN, error) {
	if err := idError("id", id); err != nil {
		return nil, err
	}
	var out struct {
		Result []LUN `json:"result"`
	}
	query := url.Values{"group_id": {strconv.Itoa(id)}}
	if err := c.Get(ctx, "/v1/iscsi/group/bind", query, &out); err != nil {
		return nil, err
	}
	if out.Result == nil {
		out.Result = []LUN{}
	}
	return out.Result, nil
}

// CheckInitiatorIQNs checks whether initiator IQNs are already bound to a
// group (POST /v1/iscsi/group/check). The body is {iqns: [...]}, as the web
// UI's group form sends it.
func CheckInitiatorIQNs(ctx context.Context, c *client.Client, iqns []string) ([]InitiatorBinding, error) {
	var out struct {
		Result []InitiatorBinding `json:"result"`
	}
	body := map[string][]string{"iqns": iqns}
	if err := c.Post(ctx, "/v1/iscsi/group/check", body, &out); err != nil {
		return nil, err
	}
	if out.Result == nil {
		out.Result = []InitiatorBinding{}
	}
	return out.Result, nil
}
