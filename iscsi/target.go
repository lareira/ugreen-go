package iscsi

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// ListTargets fetches the targets (GET /v1/iscsi/target), the SAN
// Manager's Target list. The NAS returns null results when no target
// exists; ListTargets returns an empty slice instead.
func ListTargets(ctx context.Context, c *client.Client, size int) ([]Target, error) {
	var out struct {
		Results []Target `json:"results"`
		Total   int      `json:"total"`
	}
	query := url.Values{
		"name":      {""},
		"sort_by":   {""},
		"order":     {""},
		"page":      {"1"},
		"page_size": {strconv.Itoa(pageSize(size))},
	}
	if err := c.Get(ctx, "/v1/iscsi/target", query, &out); err != nil {
		return nil, err
	}
	if out.Results == nil {
		out.Results = []Target{}
	}
	return out.Results, nil
}

// CreateTargetRequest is the body of POST /v1/iscsi/target: the target
// name and IQN, the LUN it maps, and its CHAP configuration.
type CreateTargetRequest struct {
	Name     string
	IQN      string
	LUNID    int
	CHAPType string
	CHAP     CHAPInfo
}

// Validate checks the request's required fields and CHAP dependencies.
func (r CreateTargetRequest) Validate() error {
	fields := make([]validate.FieldError, 0)
	if err := nameError("name", r.Name); err != nil {
		return err
	}
	if err := nameError("iqn", r.IQN); err != nil {
		return err
	}
	if r.LUNID <= 0 {
		fields = append(fields, validate.FieldError{Field: "lun_id", Msg: "must be a positive integer"})
	}
	fields = append(fields, chapFields(r.CHAPType, r.CHAP)...)
	if len(fields) > 0 {
		return &validate.Error{Fields: fields}
	}
	return nil
}

// chapFields validates a CHAP type and its credentials.
func chapFields(chapType string, info CHAPInfo) []validate.FieldError {
	var fields []validate.FieldError
	add := func(field, msg string) {
		fields = append(fields, validate.FieldError{Field: field, Msg: msg})
	}
	switch chapType {
	case CHAPClose, CHAPDefault:
		if info.Type != 0 || info.UserID != "" || info.Password != "" || info.MutualUserID != "" || info.MutualPassword != "" {
			add("chap_info", "is only valid with custom CHAP")
		}
	case CHAPCustom:
		if info.Type != CHAPTypeOneWay && info.Type != CHAPTypeMutual {
			add("chap_info.type", "must be 1 (one-way) or 2 (mutual) for custom CHAP")
		}
		if info.UserID == "" {
			add("chap_info.userid", "is required")
		}
		if info.Password == "" {
			add("chap_info.password", "is required")
		}
		if info.Type == CHAPTypeMutual {
			if info.MutualUserID == "" {
				add("chap_info.mutual_userid", "is required")
			}
			if info.MutualPassword == "" {
				add("chap_info.mutual_password", "is required")
			}
		}
	default:
		add("chap_type", "must be close, default, or custom")
	}
	return fields
}

// createTargetBody is the wire shape of CreateTargetRequest.
type createTargetBody struct {
	Name     string   `json:"name"`
	IQN      string   `json:"iqn"`
	LUNID    int      `json:"lun_id"`
	CHAPType string   `json:"chap_type"`
	CHAPInfo CHAPInfo `json:"chap_info"`
}

// sealCHAP seals the CHAP passwords with a fresh key from
// POST /v1/verify/check, as the web UI does. Empty passwords stay empty
// (an update leaves the stored password untouched).
func sealCHAP(ctx context.Context, c *client.Client, info CHAPInfo) (CHAPInfo, error) {
	if info.Password != "" {
		sealed, err := c.SealPassword(ctx, info.Password)
		if err != nil {
			return info, err
		}
		info.Password = sealed
	}
	if info.MutualPassword != "" {
		sealed, err := c.SealPassword(ctx, info.MutualPassword)
		if err != nil {
			return info, err
		}
		info.MutualPassword = sealed
	}
	return info, nil
}

// createCHAP normalizes the CHAP section of a create body: CHAP disabled
// or the global default carries only the type.
func createCHAP(chapType string, info CHAPInfo) CHAPInfo {
	switch chapType {
	case CHAPClose, CHAPDefault:
		return CHAPInfo{Type: CHAPTypeDisabled}
	default:
		return info
	}
}

// CreateTarget creates a target mapped to one LUN (POST /v1/iscsi/target).
// The NAS answers an empty data object; the target appears in the list
// asynchronously. A custom CHAP password is sealed before sending.
func CreateTarget(ctx context.Context, c *client.Client, req CreateTargetRequest) error {
	if err := req.Validate(); err != nil {
		return err
	}
	info := createCHAP(req.CHAPType, req.CHAP)
	if req.CHAPType == CHAPCustom {
		sealed, err := sealCHAP(ctx, c, info)
		if err != nil {
			return err
		}
		info = sealed
	}
	body := createTargetBody{
		Name:     req.Name,
		IQN:      req.IQN,
		LUNID:    req.LUNID,
		CHAPType: req.CHAPType,
		CHAPInfo: info,
	}
	return c.Post(ctx, "/v1/iscsi/target", body, nil)
}

// UpdateTargetRequest is the body of PUT /v1/iscsi/target?id={id}: the
// whole target. Read the current target and overlay only the fields you
// mean to change. An empty CHAP password keeps the stored one.
type UpdateTargetRequest struct {
	Name          string
	IQN           string
	MultiConn     bool
	CHAPType      string
	CHAP          CHAPInfo
	EnableHeadCRC bool
	EnableDataCRC bool
}

// UpdateTargetRequestFromTarget builds an UpdateTargetRequest from the
// current target.
func UpdateTargetRequestFromTarget(t Target) UpdateTargetRequest {
	return UpdateTargetRequest{
		Name:          t.Name,
		IQN:           t.IQN,
		MultiConn:     t.MultiConn,
		CHAPType:      t.CHAPType,
		CHAP:          CHAPInfo{Type: t.CHAPInfo.Type, UserID: t.CHAPInfo.UserID, MutualUserID: t.CHAPInfo.MutualUserID},
		EnableHeadCRC: t.EnableHeadCRC,
		EnableDataCRC: t.EnableDataCRC,
	}
}

// Validate checks the request for the target being updated.
func (r UpdateTargetRequest) Validate(id int) error {
	if err := idError("id", id); err != nil {
		return err
	}
	fields := make([]validate.FieldError, 0)
	if err := nameError("name", r.Name); err != nil {
		return err
	}
	if err := nameError("iqn", r.IQN); err != nil {
		return err
	}
	// On update an empty custom password means "keep the stored one", so
	// only the user ids are validated here.
	switch r.CHAPType {
	case CHAPClose, CHAPDefault:
	case CHAPCustom:
		if r.CHAP.Type != CHAPTypeOneWay && r.CHAP.Type != CHAPTypeMutual {
			fields = append(fields, validate.FieldError{Field: "chap_info.type", Msg: "must be 1 (one-way) or 2 (mutual) for custom CHAP"})
		}
		if r.CHAP.UserID == "" {
			fields = append(fields, validate.FieldError{Field: "chap_info.userid", Msg: "is required"})
		}
		if r.CHAP.Type == CHAPTypeMutual && r.CHAP.MutualUserID == "" {
			fields = append(fields, validate.FieldError{Field: "chap_info.mutual_userid", Msg: "is required"})
		}
	default:
		fields = append(fields, validate.FieldError{Field: "chap_type", Msg: "must be close, default, or custom"})
	}
	if len(fields) > 0 {
		return &validate.Error{Fields: fields}
	}
	return nil
}

// updateTargetBody is the wire shape of UpdateTargetRequest.
type updateTargetBody struct {
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	IQN       string   `json:"iqn"`
	MultiConn bool     `json:"multi_conn"`
	CHAPType  string   `json:"chap_type"`
	CHAPInfo  CHAPInfo `json:"chap_info"`
	CRCInfo   CRCInfo  `json:"crc_info"`
}

// updateCHAP normalizes and seals the CHAP section of an update body.
func updateCHAP(ctx context.Context, c *client.Client, chapType string, info CHAPInfo) (CHAPInfo, error) {
	if chapType != CHAPCustom {
		return CHAPInfo{Type: CHAPTypeDisabled}, nil
	}
	return sealCHAP(ctx, c, info)
}

// UpdateTarget updates a target (PUT /v1/iscsi/target?id={id}). A new
// custom CHAP password is sealed before sending; an empty one keeps the
// stored password.
func UpdateTarget(ctx context.Context, c *client.Client, id int, req UpdateTargetRequest) error {
	if req.CHAPType == CHAPCustom && req.CHAP.Type == 0 {
		req.CHAP.Type = CHAPTypeOneWay
	}
	if err := req.Validate(id); err != nil {
		return err
	}
	info, err := updateCHAP(ctx, c, req.CHAPType, req.CHAP)
	if err != nil {
		return err
	}
	body := updateTargetBody{
		ID:        id,
		Name:      req.Name,
		IQN:       req.IQN,
		MultiConn: req.MultiConn,
		CHAPType:  req.CHAPType,
		CHAPInfo:  info,
		CRCInfo: CRCInfo{
			EnableHeadCRC: req.EnableHeadCRC,
			EnableDataCRC: req.EnableDataCRC,
		},
	}
	return c.Do(ctx, http.MethodPut, "/v1/iscsi/target", body,
		url.Values{"id": {strconv.Itoa(id)}}, nil)
}

// deleteTargetBody is the body of DELETE /v1/iscsi/target and POST
// /v1/iscsi/target/deleteWithLun.
type deleteTargetBody struct {
	TargetIDs []int `json:"target_ids"`
	Exclude   bool  `json:"exclude"`
}

// DeleteTarget deletes a target (DELETE /v1/iscsi/target). The target
// must be unmapped from its LUNs first, or use DeleteTargetWithLUNs.
func DeleteTarget(ctx context.Context, c *client.Client, id int) error {
	if err := idError("id", id); err != nil {
		return err
	}
	return c.Do(ctx, http.MethodDelete, "/v1/iscsi/target",
		deleteTargetBody{TargetIDs: []int{id}}, nil, nil)
}

// DeleteTargetWithLUNs deletes a target and the LUNs it maps (POST
// /v1/iscsi/target/deleteWithLun). The operation is password-protected:
// password is sealed with a fresh key and sent in X-CurPass-Token, as the
// web UI does. A wrong password answers 1101 (client.CodePasswordVerify).
func DeleteTargetWithLUNs(ctx context.Context, c *client.Client, id int, password string) error {
	if err := idError("id", id); err != nil {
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
	extra := http.Header{"X-CurPass-Token": {sealed}}
	return c.DoWithHeaders(ctx, http.MethodPost, "/v1/iscsi/target/deleteWithLun",
		deleteTargetBody{TargetIDs: []int{id}}, nil, extra, nil)
}

// SetTargetEnabled enables or disables a target (POST
// /v1/iscsi/target/enable?id=... or /disable?id=...).
func SetTargetEnabled(ctx context.Context, c *client.Client, id int, enabled bool) error {
	if err := idError("id", id); err != nil {
		return err
	}
	action := "disable"
	if enabled {
		action = "enable"
	}
	return c.Do(ctx, http.MethodPost, "/v1/iscsi/target/"+action, nil,
		url.Values{"id": {strconv.Itoa(id)}}, nil)
}

// TargetConnections lists the initiator connections to a target (GET
// /v1/iscsi/target/conn?target_name=...). An empty target name lists the
// connections of all targets.
func TargetConnections(ctx context.Context, c *client.Client, targetName string) ([]Connection, error) {
	var out struct {
		Results []Connection `json:"results"`
	}
	query := url.Values{"target_name": {targetName}}
	if err := c.Get(ctx, "/v1/iscsi/target/conn", query, &out); err != nil {
		return nil, err
	}
	if out.Results == nil {
		out.Results = []Connection{}
	}
	return out.Results, nil
}

// PredictTarget returns the next auto-generated target name and IQN (GET
// /v1/iscsi/target/predict).
func PredictTarget(ctx context.Context, c *client.Client) (*TargetPrediction, error) {
	var out TargetPrediction
	if err := c.Get(ctx, "/v1/iscsi/target/predict", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TargetExists reports whether a target name or IQN is taken (GET
// /v1/iscsi/target/exist). Pass an empty name or IQN to skip that check.
func TargetExists(ctx context.Context, c *client.Client, name, iqn string) (*TargetExistence, error) {
	var out TargetExistence
	query := url.Values{"target_name": {name}, "target_iqn": {iqn}}
	if err := c.Get(ctx, "/v1/iscsi/target/exist", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TargetPageIndex returns the page a target appears on (GET
// /v1/iscsi/target/page?id=...&page_size=...).
func TargetPageIndex(ctx context.Context, c *client.Client, id, size int) (int, error) {
	if err := idError("id", id); err != nil {
		return 0, err
	}
	var out TargetPage
	query := url.Values{
		"id":        {strconv.Itoa(id)},
		"page_size": {strconv.Itoa(pageSize(size))},
	}
	if err := c.Get(ctx, "/v1/iscsi/target/page", query, &out); err != nil {
		return 0, err
	}
	return out.Page, nil
}
