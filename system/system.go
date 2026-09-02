package system

import (
	"context"
	"net/url"

	"github.com/lareira/ugreen-go/client"
)

// MachineInfo is the data of GET /v1/sysinfo/machine/common?basic=1: the
// device's identity (name, model, serial, firmware version) and its
// hardware inventory (CPU, memory, network). The response shape is
// captured from UGOS Pro 1.17.0.0095.
type MachineInfo struct {
	Common   CommonInfo   `json:"common"`
	Hardware HardwareInfo `json:"hardware"`
}

// CommonInfo is the identity section of MachineInfo.
type CommonInfo struct {
	NASName             string   `json:"nas_name"`
	Model               string   `json:"model"`
	Serial              string   `json:"serial"`
	Color               string   `json:"color"`
	MAC                 []string `json:"mac"`
	SystemVersion       string   `json:"system_version"`
	RunTime             int64    `json:"run_time"` // seconds since boot
	LastTurnOnTime      string   `json:"last_turn_on_time"`
	LastTurnOnTimestamp int64    `json:"last_turn_on_timestamp"`
	Beta                bool     `json:"beta"`
	ProductSeries       string   `json:"product_series"`
	ModelSeries         string   `json:"model_series"`
}

// HardwareInfo is the hardware inventory section of MachineInfo. The
// capture shows ups, usb, and gpu as null on the test NAS; they are not
// modeled.
type HardwareInfo struct {
	CPU []CPUInfo `json:"cpu"`
	Mem []MemInfo `json:"mem"`
	Net []NetInfo `json:"net"`
}

// CPUInfo describes one CPU.
type CPUInfo struct {
	Model       string `json:"model"`
	GHz         int    `json:"ghz"` // clock speed in MHz despite the field name (captured)
	Core        int    `json:"core"`
	Thread      int    `json:"thread"`
	Temperature int    `json:"temperature"` // °C
}

// MemInfo describes one memory module.
type MemInfo struct {
	Manufacturer string `json:"manufacturer"`
	Model        string `json:"model"`
	Size         int64  `json:"size"` // bytes
	MHz          string `json:"mhz"`
	IsECC        bool   `json:"is_ecc"`
}

// NetInfo describes one network interface.
type NetInfo struct {
	Model  string `json:"model"`
	IP     string `json:"ip"`
	MAC    string `json:"mac"`
	Speed  int    `json:"speed"` // Mbps
	Duplex string `json:"duplex"`
	MTU    int    `json:"mtu"`
	Mask   string `json:"mask"`
}

// GetMachineInfo fetches the device identity and hardware inventory
// (GET /v1/sysinfo/machine/common?basic=1, the query the web UI sends).
func GetMachineInfo(ctx context.Context, c *client.Client) (*MachineInfo, error) {
	var out MachineInfo
	if err := c.Get(ctx, "/v1/sysinfo/machine/common", url.Values{"basic": {"1"}}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// FirmwareVersion is the data of GET /v1/firmware/version/is_new: the
// current firmware version and whether an update is available. Versions
// are encoded integers (e.g. 117000095 = 1.17.0.0095); VersionString
// formats them.
type FirmwareVersion struct {
	CurrentVersion int  `json:"current_version"`
	PublishVersion int  `json:"publish_version"`
	HasVersion     bool `json:"has_version"`
}

// GetFirmwareVersion fetches the current and published firmware versions
// (GET /v1/firmware/version/is_new).
func GetFirmwareVersion(ctx context.Context, c *client.Client) (*FirmwareVersion, error) {
	var out FirmwareVersion
	if err := c.Get(ctx, "/v1/firmware/version/is_new", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// FirmwareStatus is the data of GET /v1/firmware/status?check=0: the
// current firmware version and the state of the update process.
// RemoteBase describes the available update, nil when the NAS has none.
type FirmwareStatus struct {
	CurrentVersion string          `json:"current_version"`
	Beta           bool            `json:"beta"`
	Running        bool            `json:"running"` // an update is in progress
	OperateType    int             `json:"operate_type"`
	CurrentStat    int             `json:"current_stat"`
	CurrentStage   string          `json:"current_stage"`
	Retry          int             `json:"retry"`
	Process        int             `json:"process"` // update progress, percent
	ErrorCode      int             `json:"error_code"`
	ErrorMsg       string          `json:"error_msg"`
	RemoteBase     *RemoteFirmware `json:"remote_base"`
}

// RemoteFirmware describes an available firmware update.
type RemoteFirmware struct {
	ModelName   string `json:"modelName"`
	VersionNo   int    `json:"versionNo"`
	VersionName string `json:"versionName"`
	Beta        bool   `json:"beta"`
	Size        int64  `json:"size"`
	Status      string `json:"status"`
	Desc        string `json:"desc"`
	PubTime     int64  `json:"pubtime"`
	VersionType int    `json:"versionType"`
}

// GetFirmwareStatus fetches the firmware version and update state
// (GET /v1/firmware/status?check=0, the query the web UI sends).
func GetFirmwareStatus(ctx context.Context, c *client.Client) (*FirmwareStatus, error) {
	var out FirmwareStatus
	if err := c.Get(ctx, "/v1/firmware/status", url.Values{"check": {"0"}}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// LiveStats is the data of GET /v1/taskmgr/stat/get_all: the live system
// readings — CPU, memory, network, disk, volume, and fan usage. The
// response also carries per-category history series (series/max/avg)
// used by the web UI's charts; they are not modeled.
type LiveStats struct {
	Overview  Overview   `json:"overview"`
	Mem       MemSection `json:"mem"`
	Timestamp int64      `json:"timestamp"`
	Empty     bool       `json:"empty"`
	Duration  int        `json:"duration"`
}

// Overview is the live snapshot section of LiveStats.
type Overview struct {
	CPU       []CPUReading    `json:"cpu"`
	Mem       []MemReading    `json:"mem"`
	Net       []NetReading    `json:"net"`
	Disk      []DiskReading   `json:"disk"`
	Volume    []VolumeReading `json:"volume"`
	CPUFan    []FanReading    `json:"cpu_fan"`
	DeviceFan []FanReading    `json:"device_fan"`
}

// CPUReading is one CPU sample.
type CPUReading struct {
	Time        int64   `json:"time"`
	UsedPercent float64 `json:"used_percent"`
	Temp        int     `json:"temp"` // °C
}

// MemReading is one memory sample.
type MemReading struct {
	Time        int64   `json:"time"`
	UsedPercent float64 `json:"used_percent"`
}

// NetReading is one network sample; rates are in bytes per second.
type NetReading struct {
	Time     int64 `json:"time"`
	SendRate int64 `json:"send_rate"`
	RecvRate int64 `json:"recv_rate"`
}

// DiskReading is one disk sample; rates are in bytes per second.
type DiskReading struct {
	Time        int64   `json:"time"`
	ReadRate    int64   `json:"read_rate"`
	WriteRate   int64   `json:"write_rate"`
	UsedPercent float64 `json:"used_percent"`
}

// VolumeReading is one volume sample; rates are in bytes per second.
type VolumeReading struct {
	Time        int64   `json:"time"`
	ReadRate    int64   `json:"read_rate"`
	WriteRate   int64   `json:"write_rate"`
	UsedPercent float64 `json:"used_percent"`
}

// FanReading is one fan sample.
type FanReading struct {
	Speed  int `json:"speed"` // rpm
	Status int `json:"status"`
}

// MemSection is the memory section of LiveStats; only the structure
// (total/used/free/share/cache) is modeled.
type MemSection struct {
	Structure MemStructure `json:"structure"`
}

// MemStructure is the memory breakdown in bytes.
type MemStructure struct {
	Total int64 `json:"total"`
	Used  int64 `json:"used"`
	Free  int64 `json:"free"`
	Share int64 `json:"share"`
	Cache int64 `json:"cache"`
}

// GetLiveStats fetches the live system readings (GET /v1/taskmgr/stat/get_all).
func GetLiveStats(ctx context.Context, c *client.Client) (*LiveStats, error) {
	var out LiveStats
	if err := c.Get(ctx, "/v1/taskmgr/stat/get_all", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
