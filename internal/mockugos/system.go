package mockugos

import (
	"net/http"
)

// systemVersion is the UGOS version the mock emulates, mirroring
// system.SupportedVersion (the SDK's tested version, issue #12).
const systemVersion = "1.17.0.0095"

// machineCommonData returns the data of GET /sysinfo/machine/common with
// the given system version, the shape captured from the real NAS (UGOS
// Pro 1.17.0.0095).
func machineCommonData(version string) map[string]any {
	return map[string]any{
		"common": map[string]any{
			"nas_name":               "UGreen-NAS",
			"model":                  "DXP4800 Plus",
			"serial":                 "EC752JJ36253CF6C",
			"color":                  "gray",
			"mac":                    []string{"6c:1f:f7:a5:ab:5e"},
			"system_version":         version,
			"run_time":               346064,
			"last_turn_on_time":      "2026-08-28 13:52:47",
			"last_turn_on_timestamp": 1787917967,
			"repair_start_time":      0,
			"repair_end_time":        0,
			"beta":                   false,
			"product_series":         "nasync",
			"model_series":           "dxp",
		},
		"hardware": map[string]any{
			"cpu": []map[string]any{{
				"model":       "Intel(R) Pentium(R) Gold 8505",
				"ghz":         4400,
				"core":        5,
				"thread":      6,
				"temperature": 42,
			}},
			"mem": []map[string]any{{
				"manufacturer": "Samsung",
				"model":        "M425R1GB4BB0-CWMOL",
				"size":         8589934592,
				"mhz":          "5600 MHz",
				"is_ecc":       false,
			}},
			"net": []map[string]any{{
				"model":  "eth0",
				"ip":     "192.168.20.20",
				"mac":    "6c:1f:f7:a5:ab:5e",
				"speed":  10000,
				"duplex": "full",
				"mtu":    1500,
				"mask":   "255.255.255.0",
			}},
			"ups": nil,
			"usb": nil,
			"gpu": nil,
		},
	}
}

// firmwareVersionData is the data of GET /firmware/version/is_new,
// captured from the real NAS (UGOS Pro 1.17.0.0095): the current version
// (117000095 = 1.17.0.0095) and the published update (119010126 =
// 1.19.1.0126).
var firmwareVersionData = map[string]any{
	"current_version": 117000095,
	"publish_version": 119010126,
	"has_version":     true,
}

// firmwareStatusData returns the data of GET /firmware/status with the
// given system version, the shape captured from the real NAS (UGOS Pro
// 1.17.0.0095). The remote_base's localized description list is trimmed
// to the en-US desc.
func firmwareStatusData(version string) map[string]any {
	return map[string]any{
		"current_version":       version,
		"beta":                  false,
		"running":               false,
		"operate_type":          5,
		"prev_check_timestamp":  1788253504,
		"last_check_interval":   74907,
		"current_stat":          2,
		"request_failed_reason": 0,
		"remote_base": map[string]any{
			"modelName":   "DXP4800 Plus",
			"name":        "",
			"versionNo":   119010126,
			"versionName": "1.19.1.0126",
			"beta":        false,
			"size":        1277740032,
			"byteSize":    1277740032,
			"status":      "3",
			"desc":        "Upgraded the system kernel to version 6.18.",
			"remark":      "",
			"pubtime":     1787656971000,
			"versionType": 0,
		},
		"event_type":    0,
		"current_stage": "",
		"retry":         0,
		"process":       0,
		"error_code":    0,
		"error_msg":     "",
	}
}

// liveStatsData is the data of GET /taskmgr/stat/get_all, captured from
// the real NAS (UGOS Pro 1.17.0.0095). The per-category history series
// (series/max/avg) are trimmed; the client models the overview and the
// memory structure.
var liveStatsData = map[string]any{
	"overview": map[string]any{
		"cpu": []map[string]any{{
			"time":         1788264344,
			"used_percent": 9.68,
			"temp":         46,
		}},
		"gpu": []map[string]any{{
			"time":           1788264344,
			"used_percent":   0,
			"order_num":      0,
			"is_external":    false,
			"gpu_name":       "",
			"driver_version": "",
			"temp":           0,
			"mem_used":       0,
			"mem_free":       0,
			"power_usage":    0,
			"power_max":      0,
			"fan_speed":      0,
		}},
		"mem": []map[string]any{{
			"time":         1788264344,
			"used_percent": 13.12,
		}},
		"net": []map[string]any{{
			"time":      1788264344,
			"send_rate": 0,
			"recv_rate": 0,
		}},
		"disk": []map[string]any{{
			"time":         1788264344,
			"read_rate":    0,
			"write_rate":   0,
			"used_percent": 1,
		}},
		"volume": []map[string]any{{
			"time":         1788264344,
			"read_rate":    0,
			"write_rate":   0,
			"used_percent": 1,
		}},
		"cpu_fan": []map[string]any{{
			"speed":  367,
			"status": 1,
		}},
		"device_fan": []map[string]any{{
			"speed":  504,
			"status": 1,
		}},
	},
	"mem": map[string]any{
		"structure": map[string]any{
			"total": 8087216128,
			"used":  1166258176,
			"free":  1009569792,
			"share": 92880896,
			"cache": 5911388160,
		},
	},
	"timestamp": 1788264344,
	"empty":     false,
	"duration":  5,
}

// handleMachineCommon serves GET /sysinfo/machine/common, the device
// identity and hardware inventory. SetMachineInfoError makes it fail
// with a UGOS error envelope; SetSystemVersion overrides the reported
// version.
func (s *Server) handleMachineCommon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.machineInfoErrCode, s.machineInfoErrMsg
	version := s.systemVersion
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", machineCommonData(version), s.elapsed())
}

// handleFirmwareVersion serves GET /firmware/version/is_new, the
// firmware version check. SetFirmwareVersionError makes it fail with a
// UGOS error envelope; SetFirmwareVersion overrides the data.
func (s *Server) handleFirmwareVersion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.firmwareVersionErrCode, s.firmwareVersionErrMsg
	data := s.firmwareVersion
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", data, s.elapsed())
}

// handleFirmwareStatus serves GET /firmware/status, the firmware update
// state. SetFirmwareStatusError makes it fail with a UGOS error
// envelope; SetSystemVersion overrides the reported version.
func (s *Server) handleFirmwareStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.firmwareStatusErrCode, s.firmwareStatusErrMsg
	version := s.systemVersion
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", firmwareStatusData(version), s.elapsed())
}

// handleLiveStats serves GET /taskmgr/stat/get_all, the live system
// readings. SetLiveStatsError makes it fail with a UGOS error envelope.
func (s *Server) handleLiveStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.liveStatsErrCode, s.liveStatsErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", liveStatsData, s.elapsed())
}
