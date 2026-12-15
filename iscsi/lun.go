package iscsi

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// ListLUNs fetches the LUNs (GET /v1/iscsi/lun?page=1&page_size=N), the
// SAN Manager's LUN list. The NAS returns null results when no LUN exists;
// ListLUNs returns an empty slice instead.
func ListLUNs(ctx context.Context, c *client.Client, size int) ([]LUN, error) {
	var out struct {
		Results []LUN `json:"results"`
		Total   int   `json:"total"`
	}
	query := url.Values{
		"page":      {"1"},
		"page_size": {strconv.Itoa(pageSize(size))},
	}
	if err := c.Get(ctx, "/v1/iscsi/lun", query, &out); err != nil {
		return nil, err
	}
	if out.Results == nil {
		out.Results = []LUN{}
	}
	return out.Results, nil
}

// CreateLUNRequest is the body of POST /v1/iscsi/lun: the LUN name, an
// optional description, its size in SizeType units, the backing volume,
// and the LUN type ("thin" or "thick").
type CreateLUNRequest struct {
	Name        string
	Description string
	Size        float64
	SizeType    string
	VolumeName  string
	Type        string
}

// Validate checks the request's required fields and value domains.
func (r CreateLUNRequest) Validate() error {
	if err := nameError("name", r.Name); err != nil {
		return err
	}
	return validateLUN(r.Size, r.SizeType, r.VolumeName, r.Type)
}

// validateLUN checks the shared create fields.
func validateLUN(size float64, sizeType, volumeName, lunType string) error {
	fields := make([]validate.FieldError, 0)
	if size <= 0 {
		fields = append(fields, validate.FieldError{Field: "size", Msg: "must be greater than zero"})
	}
	switch sizeType {
	case SizeGB, SizeTB:
	default:
		fields = append(fields, validate.FieldError{Field: "size_type", Msg: "must be GB or TB"})
	}
	if volumeName == "" {
		fields = append(fields, validate.FieldError{Field: "volume_name", Msg: "is required"})
	}
	switch lunType {
	case LUNTypeThin, LUNTypeThick:
	default:
		fields = append(fields, validate.FieldError{Field: "type", Msg: "must be thin or thick"})
	}
	if len(fields) > 0 {
		return &validate.Error{Fields: fields}
	}
	return nil
}

// createLUNBody is the wire shape of CreateLUNRequest.
type createLUNBody struct {
	Name       string  `json:"name"`
	Desc       string  `json:"desc"`
	Size       float64 `json:"size"`
	SizeType   string  `json:"size_type"`
	VolumeName string  `json:"volume_name"`
	Type       string  `json:"type"`
}

// CreateLUN creates a LUN from a volume (POST /v1/iscsi/lun). The NAS
// answers an empty data object and the LUN appears in the list
// asynchronously with status LUNStatusCreating, so callers poll ListLUNs
// (or the web UI's task notifications) for completion.
func CreateLUN(ctx context.Context, c *client.Client, req CreateLUNRequest) error {
	if err := req.Validate(); err != nil {
		return err
	}
	return c.Post(ctx, "/v1/iscsi/lun", createLUNBody{
		Name:       req.Name,
		Desc:       req.Description,
		Size:       req.Size,
		SizeType:   req.SizeType,
		VolumeName: req.VolumeName,
		Type:       req.Type,
	}, nil)
}

// UpdateLUNRequest is the body of PUT /v1/iscsi/lun?id={id}: the editable
// LUN fields. The web UI sends the whole object, so read the current LUN
// and overlay only the fields you mean to change.
type UpdateLUNRequest struct {
	Name        string
	Description string
	Size        float64
	SizeType    string
	EnableFUA   bool
	AccessType  string
	GroupAccess []GroupAccess
}

// ConvertSize converts a size value between the GB and TB units, keeping
// the byte count unchanged. Unknown units are treated as GB.
func ConvertSize(value float64, from, to string) float64 {
	if from == to {
		return value
	}
	gb := value
	if from == SizeTB {
		gb = value * 1024
	}
	if to == SizeTB {
		return gb / 1024
	}
	return gb
}

// UpdateLUNRequestFromLUN builds an UpdateLUNRequest from the current LUN,
// converting its byte Size back to the requested unit. The value is kept
// as a float so an update that does not change the size cannot round it.
func UpdateLUNRequestFromLUN(l LUN) UpdateLUNRequest {
	size := float64(l.Size)
	sizeType := l.SizeType
	switch sizeType {
	case SizeTB:
		size /= 1024 * 1024 * 1024 * 1024
	default:
		sizeType = SizeGB
		size /= 1024 * 1024 * 1024
	}
	accessType := l.AccessType
	if accessType == "" {
		accessType = "default"
	}
	groups := make([]GroupAccess, len(l.GroupAccess))
	copy(groups, l.GroupAccess)
	return UpdateLUNRequest{
		Name:        l.Name,
		Description: l.Description,
		Size:        size,
		SizeType:    sizeType,
		EnableFUA:   l.EnableFUA,
		AccessType:  accessType,
		GroupAccess: groups,
	}
}

// Validate checks the request for the LUN being updated.
func (r UpdateLUNRequest) Validate(id int) error {
	if err := idError("id", id); err != nil {
		return err
	}
	if err := nameError("name", r.Name); err != nil {
		return err
	}
	fields := make([]validate.FieldError, 0)
	if r.Size <= 0 {
		fields = append(fields, validate.FieldError{Field: "size", Msg: "must be greater than zero"})
	}
	switch r.SizeType {
	case SizeGB, SizeTB:
	default:
		fields = append(fields, validate.FieldError{Field: "size_type", Msg: "must be GB or TB"})
	}
	if len(fields) > 0 {
		return &validate.Error{Fields: fields}
	}
	return nil
}

// updateLUNBody is the wire shape of UpdateLUNRequest.
type updateLUNBody struct {
	Name        string        `json:"name"`
	Desc        string        `json:"desc"`
	Size        float64       `json:"size"`
	SizeType    string        `json:"size_type"`
	EnableFUA   bool          `json:"enable_fua"`
	AccessType  string        `json:"access_type"`
	GroupAccess []GroupAccess `json:"group_access"`
}

// UpdateLUN updates a LUN (PUT /v1/iscsi/lun?id={id}). The volume and type
// are fixed after creation; the size may grow. GroupAccess is the whole
// access list.
func UpdateLUN(ctx context.Context, c *client.Client, id int, req UpdateLUNRequest) error {
	if err := req.Validate(id); err != nil {
		return err
	}
	body := updateLUNBody{
		Name:        req.Name,
		Desc:        req.Description,
		Size:        req.Size,
		SizeType:    req.SizeType,
		EnableFUA:   req.EnableFUA,
		AccessType:  req.AccessType,
		GroupAccess: req.GroupAccess,
	}
	if body.AccessType == "" {
		body.AccessType = "default"
	}
	return c.Do(ctx, http.MethodPut, "/v1/iscsi/lun", body,
		url.Values{"id": {strconv.Itoa(id)}}, nil)
}

// deleteLUNBody is the body of DELETE /v1/iscsi/lun.
type deleteLUNBody struct {
	LUNIDs  []int `json:"lun_ids"`
	Exclude bool  `json:"exclude"`
}

// DeleteLUN deletes a LUN (DELETE /v1/iscsi/lun). The operation is
// password-protected: password is sealed with a fresh key from
// POST /v1/verify/check and sent in X-CurPass-Token. A wrong password
// answers 1101 (client.CodePasswordVerify). A LUN mapped to a target must be
// unmapped first (or the target deleted with DeleteTargetWithLUNs).
func DeleteLUN(ctx context.Context, c *client.Client, id int, password string) error {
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
	return c.DoWithHeaders(ctx, http.MethodDelete, "/v1/iscsi/lun",
		deleteLUNBody{LUNIDs: []int{id}}, nil, extra, nil)
}

// LUNExists reports whether a LUN name is taken (GET
// /v1/iscsi/lun/exist?name=...).
func LUNExists(ctx context.Context, c *client.Client, name string) (bool, error) {
	if err := nameError("name", name); err != nil {
		return false, err
	}
	var out struct {
		IsExist bool `json:"is_exist"`
	}
	query := url.Values{"name": {name}}
	if err := c.Get(ctx, "/v1/iscsi/lun/exist", query, &out); err != nil {
		return false, err
	}
	return out.IsExist, nil
}

// PredictLUNName returns the next auto-generated LUN name (GET
// /v1/iscsi/lun/predict), e.g. "LUN-1".
func PredictLUNName(ctx context.Context, c *client.Client) (string, error) {
	var out struct {
		Name string `json:"name"`
	}
	if err := c.Get(ctx, "/v1/iscsi/lun/predict", nil, &out); err != nil {
		return "", err
	}
	return out.Name, nil
}

// LUNPageIndex returns the page a LUN appears on (GET
// /v1/iscsi/lun/page?id=...&page_size=...). The web UI uses it to jump to
// a newly created LUN.
func LUNPageIndex(ctx context.Context, c *client.Client, id, size int) (int, error) {
	if err := idError("id", id); err != nil {
		return 0, err
	}
	var out LUNPage
	query := url.Values{
		"id":        {strconv.Itoa(id)},
		"page_size": {strconv.Itoa(pageSize(size))},
	}
	if err := c.Get(ctx, "/v1/iscsi/lun/page", query, &out); err != nil {
		return 0, err
	}
	return out.Page, nil
}
