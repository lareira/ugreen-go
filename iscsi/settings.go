package iscsi

import (
	"context"
	"net/url"
	"strconv"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/validate"
)

// GetSettings fetches the global SAN Manager settings (GET
// /v1/iscsi/setting): the IQN prefix, the service port, and the CHAP
// configuration.
func GetSettings(ctx context.Context, c *client.Client) (*Settings, error) {
	var out Settings
	if err := c.Get(ctx, "/v1/iscsi/setting", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SettingsRequest is the body of POST /v1/iscsi/setting: the whole global
// configuration. CHAP passwords are plaintext and the SDK seals them; an
// empty password keeps the stored one (as the web UI does).
type SettingsRequest struct {
	IQNPrefix string
	Port      int
	CHAP      CHAPInfo
}

// SettingsRequestFromSettings builds a SettingsRequest from the current
// settings, so a caller can overlay only the fields it means to change.
// Response settings never carry passwords, so the result has empty
// passwords: they keep the stored values.
func SettingsRequestFromSettings(s Settings) SettingsRequest {
	return SettingsRequest{
		IQNPrefix: s.IQNPrefix,
		Port:      s.Port,
		CHAP: CHAPInfo{
			Type:         s.Type,
			UserID:       s.UserID,
			MutualUserID: s.MutualUserID,
		},
	}
}

// Validate checks the required fields and CHAP dependencies. Port must be
// in the range the web UI accepts (1001-65535).
func (r SettingsRequest) Validate() error {
	fields := make([]validate.FieldError, 0)
	if r.IQNPrefix == "" {
		fields = append(fields, validate.FieldError{Field: "iqn_prefix", Msg: "is required"})
	}
	if r.Port < 1001 || r.Port > 65535 {
		fields = append(fields, validate.FieldError{Field: "port", Msg: "must be between 1001 and 65535"})
	}
	switch r.CHAP.Type {
	case CHAPTypeDisabled:
	case CHAPTypeOneWay:
		if r.CHAP.UserID == "" {
			fields = append(fields, validate.FieldError{Field: "chap_info.userid", Msg: "is required"})
		}
	case CHAPTypeMutual:
		if r.CHAP.UserID == "" {
			fields = append(fields, validate.FieldError{Field: "chap_info.userid", Msg: "is required"})
		}
		if r.CHAP.MutualUserID == "" {
			fields = append(fields, validate.FieldError{Field: "chap_info.mutual_userid", Msg: "is required"})
		}
	default:
		fields = append(fields, validate.FieldError{Field: "chap_info.type", Msg: "must be 0, 1, or 2"})
	}
	if len(fields) > 0 {
		return &validate.Error{Fields: fields}
	}
	return nil
}

// settingsBody is the wire shape of SettingsRequest.
type settingsBody struct {
	IQNPrefix string   `json:"iqn_prefix"`
	Port      int      `json:"port"`
	CHAPInfo  CHAPInfo `json:"chap_info"`
}

// SetSettings updates the global SAN Manager settings (POST
// /v1/iscsi/setting). CHAP passwords are sealed with a fresh key from
// POST /v1/verify/check before sending.
func SetSettings(ctx context.Context, c *client.Client, req SettingsRequest) error {
	if err := req.Validate(); err != nil {
		return err
	}
	info, err := sealCHAP(ctx, c, req.CHAP)
	if err != nil {
		return err
	}
	body := settingsBody{
		IQNPrefix: req.IQNPrefix,
		Port:      req.Port,
		CHAPInfo:  info,
	}
	return c.Post(ctx, "/v1/iscsi/setting", body, nil)
}

// CheckPort reports whether a port is available for the iSCSI service
// (GET /v1/iscsi/setting/portCheck?port=...). IsSystemReserved reports a
// port the NAS reserves for another service.
func CheckPort(ctx context.Context, c *client.Client, port int) (*PortCheck, error) {
	if port < 1001 || port > 65535 {
		return nil, &validate.Error{Fields: []validate.FieldError{
			{Field: "port", Msg: "must be between 1001 and 65535"},
		}}
	}
	var out PortCheck
	query := url.Values{"port": {strconv.Itoa(port)}}
	if err := c.Get(ctx, "/v1/iscsi/setting/portCheck", query, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
