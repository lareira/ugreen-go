// Package iscsi is the resource package for the iSCSI domain of the UGOS
// Pro API: LUNs backed by storage volumes, initiator groups, targets, and
// the SAN Manager's global settings. See docs/api.md for the endpoint
// inventory and docs/domains/iscsi.md for the per-domain documentation.
//
// The endpoint names and payloads follow the SAN Manager's web bundle.
// Mutating calls answer an empty data object, so
// the SDK re-reads the list to find the resource the NAS created; LUN
// deletion and target-with-LUN deletion are password-protected with the
// current user's password sealed in X-CurPass-Token, as the web UI does.
package iscsi

import (
	"encoding/json"
	"strings"

	"github.com/lareira/ugreen-go/validate"
)

// LUN status values reported by the NAS.
const (
	LUNStatusNormal    = 0
	LUNStatusDamage    = 1
	LUNStatusReadOnly  = 2
	LUNStatusNoEnough  = 3
	LUNStatusProtect   = 4
	LUNStatusCreating  = 5
	LUNStatusEditing   = 6
	LUNStatusRemove    = 7
	LUNStatusExpanding = 8
)

// LUN types.
const (
	LUNTypeThin  = "thin"
	LUNTypeThick = "thick"
)

// Size units accepted by the create/edit body.
const (
	SizeGB = "GB"
	SizeTB = "TB"
)

// CHAP types of a target or of the global settings.
const (
	CHAPClose   = "close"   // CHAP disabled
	CHAPDefault = "default" // CHAP uses the global credentials
	CHAPCustom  = "custom"  // target-specific CHAP credentials
)

// CHAP settings types reported by the settings endpoint.
const (
	CHAPTypeDisabled = 0
	CHAPTypeOneWay   = 1
	CHAPTypeMutual   = 2
)

// GroupAccess is one group's access rule on a LUN.
type GroupAccess struct {
	GroupID     int    `json:"group_id"`
	GroupName   string `json:"group_name"`
	AccessMode  string `json:"access_mode"`
	Description string `json:"desc,omitempty"`
}

// LUNTarget is one target a LUN is mapped to.
type LUNTarget struct {
	TargetID   int    `json:"target_id"`
	TargetName string `json:"target_name"`
	TargetIQN  string `json:"target_iqn"`
}

// LUN is one logical unit, the shape of GET /v1/iscsi/lun. Size is in
// bytes; SizeType is the unit the create/edit body uses ("GB" or "TB").
type LUN struct {
	ID           int           `json:"id"`
	Name         string        `json:"name"`
	Description  string        `json:"desc"`
	UsedSize     int64         `json:"used_size"`
	Size         int64         `json:"size"`
	SizeType     string        `json:"size_type"`
	Type         string        `json:"type"`
	Status       int           `json:"status"`
	UUID         string        `json:"uuid"`
	VolumeName   string        `json:"volume_name"`
	VolumeLabel  string        `json:"volume_label"`
	AccessType   string        `json:"access_type"`
	GroupAccess  []GroupAccess `json:"group_access"`
	Targets      []LUNTarget   `json:"targets"`
	EnableFUA    bool          `json:"enable_fua"`
	BrokenReason int           `json:"broken_reason"`
}

// UnmarshalJSON decodes a LUN, treating a null group_access/targets as
// empty slices so callers can range over them safely.
func (l *LUN) UnmarshalJSON(b []byte) error {
	type plain LUN
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*l = LUN(p)
	if l.GroupAccess == nil {
		l.GroupAccess = []GroupAccess{}
	}
	if l.Targets == nil {
		l.Targets = []LUNTarget{}
	}
	return nil
}

// Group is one initiator group, the shape of GET /v1/iscsi/group.
type Group struct {
	ID            int      `json:"id"`
	Name          string   `json:"name"`
	Description   string   `json:"desc"`
	InitiatorIQNs []string `json:"initiator_iqns"`
	Status        int      `json:"status"`
}

// TargetLUN is one LUN mapped to a target.
type TargetLUN struct {
	LUNID   int    `json:"lun_id"`
	LUNName string `json:"lun_name"`
}

// CHAPInfo is the CHAP section of a target or of the settings. On a
// request, Password and MutualPassword are plaintext and the SDK seals
// them; on a response they are empty.
type CHAPInfo struct {
	Type           int    `json:"type"`
	UserID         string `json:"userid,omitempty"`
	Password       string `json:"password,omitempty"`
	MutualUserID   string `json:"mutual_userid,omitempty"`
	MutualPassword string `json:"mutual_password,omitempty"`
}

// CRCInfo is the CRC section of a target update.
type CRCInfo struct {
	EnableHeadCRC bool `json:"enable_head_crc"`
	EnableDataCRC bool `json:"enable_data_crc"`
}

// Target is one iSCSI target, the shape of GET /v1/iscsi/target.
type Target struct {
	ID            int         `json:"id"`
	Name          string      `json:"name"`
	IQN           string      `json:"iqn"`
	CHAPType      string      `json:"chap_type"`
	LUNs          []TargetLUN `json:"luns"`
	CHAPInfo      CHAPInfo    `json:"chap_info"`
	EnableHeadCRC bool        `json:"enable_head_crc"`
	EnableDataCRC bool        `json:"enable_data_crc"`
	MultiConn     bool        `json:"multi_conn"`
	Status        int         `json:"status"`
	ReadyState    int         `json:"ready_state"`
}

// Connection is one initiator connection to a target, the shape of
// GET /v1/iscsi/target/conn.
type Connection struct {
	IQN    string `json:"iqn"`
	IP     string `json:"ip"`
	Status int    `json:"status"`
}

// Settings is the global SAN Manager configuration, the data of
// GET /v1/iscsi/setting. Type is 0 (CHAP disabled), 1 (one-way CHAP), or
// 2 (mutual CHAP).
type Settings struct {
	IQNPrefix    string `json:"iqn_prefix"`
	Port         int    `json:"port"`
	Type         int    `json:"type"`
	UserID       string `json:"userid"`
	MutualUserID string `json:"mutual_userid"`
}

// PortCheck is the data of GET /v1/iscsi/setting/portCheck.
type PortCheck struct {
	IsAvailable      bool `json:"is_available"`
	IsSystemReserved bool `json:"is_system_reserved"`
}

// TargetPrediction is the data of GET /v1/iscsi/target/predict: the next
// target name and its IQN.
type TargetPrediction struct {
	Name string `json:"name"`
	IQN  string `json:"iqn"`
}

// TargetExistence is the data of GET /v1/iscsi/target/exist.
type TargetExistence struct {
	NameExist bool `json:"name_exist"`
	IQNExist  bool `json:"iqn_exist"`
}

// InitiatorBinding reports whether an initiator IQN is already bound and
// to which group.
type InitiatorBinding struct {
	IQN       string `json:"iqn"`
	IsExist   bool   `json:"is_exist"`
	GroupName string `json:"group_name"`
}

// LUNPage reports the page a LUN appears on, the data of
// GET /v1/iscsi/lun/page.
type LUNPage struct {
	Page int `json:"page"`
}

// TargetPage reports the page a target appears on, the data of
// GET /v1/iscsi/target/page.
type TargetPage struct {
	Page int `json:"page"`
}

// idError returns the typed validation error for a non-positive id.
func idError(field string, id int) error {
	if id > 0 {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: field, Msg: "must be a positive integer"},
	}}
}

// nameError returns the typed validation error for an empty name, or nil.
func nameError(field, name string) error {
	if strings.TrimSpace(name) != "" {
		return nil
	}
	return &validate.Error{Fields: []validate.FieldError{
		{Field: field, Msg: "is required"},
	}}
}

// pageSize returns a valid page size: the default 20 for values <= 0.
func pageSize(n int) int {
	if n <= 0 {
		return 20
	}
	return n
}
