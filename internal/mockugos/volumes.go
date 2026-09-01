package mockugos

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/lareira/ugreen-go/client"
)

// defaultVolumes returns the mock's initial volume list: one volume
// ("volume1" on pool "pool1"), the shape captured from the real NAS
// (UGOS Pro 1.17.0.0095).
func defaultVolumes() []map[string]any {
	return []map[string]any{{
		"name":                "volume1",
		"label":               "Volume 1",
		"device":              "/dev/mapper/ug_A5AB5F_1765636904_pool1-volume1",
		"filesystem":          "ext4",
		"uuid":                "34phf7-4Cfx-7aJm-vqIG-b1zD-NcHq-CqXZ05",
		"health":              0,
		"hostname":            "UGreen-NAS",
		"total":               527295578112,
		"used":                2121965568,
		"available":           525173612544,
		"hascache":            false,
		"cachename":           "",
		"mntpath":             "/volume1",
		"mntpaths":            []string{"/volume1"},
		"poolname":            "pool1",
		"status":              0,
		"describe":            "Personal Data",
		"space_alert_percent": 10,
		"ready_to_use":        true,
		"is_home":             false,
		"cache_mode":          "",
	}}
}

// handleVolumeList serves GET /storage/volume/list, the volume list.
// SetVolumeListError makes it fail with a UGOS error envelope.
func (s *Server) handleVolumeList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.volumeListErrCode, s.volumeListErrMsg
	vols := s.volumes
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{"result": vols}, s.elapsed())
}

// handleVolumeName serves GET /storage/volume/name, the next
// auto-generated volume name (e.g. "Volume 2"). SetVolumeNameError makes
// it fail with a UGOS error envelope.
func (s *Server) handleVolumeName(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.volumeNameErrCode, s.volumeNameErrMsg
	seq := s.volumeSeq
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{"result": fmt.Sprintf("Volume %d", seq)}, s.elapsed())
}

// handleVolumeCreate serves POST /storage/volume/createWithPool: it
// appends a volume to the list and answers with an empty data object, as
// captured from the real NAS (the operation is synchronous; the web UI
// polls the pool list while the volume formats). SetVolumeCreateError
// makes it fail with a UGOS error envelope.
func (s *Server) handleVolumeCreate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	s.volumeCreateCount++
	code, msg := s.volumeCreateErrCode, s.volumeCreateErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Pool    string `json:"pool"`
		Storage struct {
			Size       string `json:"size"`
			Filesystem string `json:"filesystem"`
		} `json:"storage"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	seq := s.volumeSeq
	s.volumeSeq++
	vol := map[string]any{
		"name":                fmt.Sprintf("volume%d", seq),
		"label":               fmt.Sprintf("Volume %d", seq),
		"device":              fmt.Sprintf("/dev/mapper/ug_A5AB5F_1765636904_pool1-volume%d", seq),
		"filesystem":          req.Storage.Filesystem,
		"uuid":                fmt.Sprintf("mock-uuid-%d", seq),
		"health":              0,
		"hostname":            "UGreen-NAS",
		"total":               18843648000,
		"used":                0,
		"available":           18843648000,
		"hascache":            false,
		"cachename":           "",
		"mntpath":             fmt.Sprintf("/volume%d", seq),
		"mntpaths":            []string{fmt.Sprintf("/volume%d", seq)},
		"poolname":            req.Pool,
		"status":              0,
		"describe":            "",
		"space_alert_percent": 10,
		"ready_to_use":        true,
		"is_home":             false,
		"cache_mode":          "",
	}
	s.volumes = append(s.volumes, vol)
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// handleVolumeDelete serves POST /storage/volume/delete: it validates the
// X-CurPass-Token header (the session user's password, RSA-sealed exactly
// like the login password) and removes the volume. A wrong password
// answers 1115 "Incorrect password. Operation failed", as captured from
// the real NAS. SetVolumeDeleteError makes it fail with a UGOS error
// envelope (after the password check).
func (s *Server) handleVolumeDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	sess, ok := s.requireAuth(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	s.volumeDeleteCount++
	code, msg := s.volumeDeleteErrCode, s.volumeDeleteErrMsg
	s.mu.Unlock()
	sealed := r.Header.Get("X-CurPass-Token")
	cloud := r.Header.Get("X-Cloud-Token")
	if sealed == "" || cloud == "" || sealed != cloud {
		// The web UI sends the same sealed password in both headers; a
		// missing or mismatched pair is a malformed request.
		s.Error(w, client.CodeBadPassword, "Incorrect password. Operation failed")
		return
	}
	password, err := s.rsaDecrypt(sealed)
	if err != nil {
		// A password sealed with a stale key cannot be decrypted: the
		// real NAS answers 1006 "Password decryption failed!" (captured
		// from UGOS Pro 1.17.0.0095).
		s.Error(w, client.CodePasswordDecrypt, "Password decryption failed!")
		return
	}
	s.mu.Lock()
	want, ok := s.users[sess.user]
	s.mu.Unlock()
	if !ok || password != want {
		s.Error(w, client.CodeBadPassword, "Incorrect password. Operation failed")
		return
	}
	if s.failIfSet(w, code, msg) {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.Error(w, client.CodeValidation, "Parameter error!")
		return
	}
	s.mu.Lock()
	kept := s.volumes[:0]
	for _, v := range s.volumes {
		if v["device"] != req.Name {
			kept = append(kept, v)
		}
	}
	s.volumes = kept
	s.mu.Unlock()
	writeEnvelope(w, 200, "success", map[string]any{}, s.elapsed())
}

// handleVolumeUsage serves GET /storage/volume/spaceUsage, the per-volume
// space-usage breakdown, with the shape captured from the real NAS (UGOS
// Pro 1.17.0.0095). SetVolumeUsageError makes it fail with a UGOS error
// envelope.
func (s *Server) handleVolumeUsage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	s.mu.Lock()
	code, msg := s.volumeUsageErrCode, s.volumeUsageErrMsg
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{
		"total":         17786748928,
		"available":     17769922560,
		"share_size":    0,
		"snapshot_size": 0,
		"lun_size":      0,
		"other_size":    16384,
		"finished":      true,
	}, s.elapsed())
}

// VolumeCount returns how many volumes the mock currently has.
func (s *Server) VolumeCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.volumes)
}

// VolumeCreateCount returns how many /storage/volume/createWithPool
// requests the mock has served.
func (s *Server) VolumeCreateCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.volumeCreateCount
}

// VolumeDeleteCount returns how many /storage/volume/delete requests the
// mock has served.
func (s *Server) VolumeDeleteCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.volumeDeleteCount
}

// SetVolumeListError makes /storage/volume/list fail with the given UGOS
// error code and message; code 0 clears the failure.
func (s *Server) SetVolumeListError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.volumeListErrCode, s.volumeListErrMsg = code, msg
}

// SetVolumeNameError makes /storage/volume/name fail with the given UGOS
// error code and message; code 0 clears the failure.
func (s *Server) SetVolumeNameError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.volumeNameErrCode, s.volumeNameErrMsg = code, msg
}

// SetVolumeCreateError makes /storage/volume/createWithPool fail with the
// given UGOS error code and message; code 0 clears the failure.
func (s *Server) SetVolumeCreateError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.volumeCreateErrCode, s.volumeCreateErrMsg = code, msg
}

// SetVolumeDeleteError makes /storage/volume/delete fail with the given
// UGOS error code and message (after the password check); code 0 clears
// the failure.
func (s *Server) SetVolumeDeleteError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.volumeDeleteErrCode, s.volumeDeleteErrMsg = code, msg
}

// SetVolumeUsageError makes /storage/volume/spaceUsage fail with the given
// UGOS error code and message; code 0 clears the failure.
func (s *Server) SetVolumeUsageError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.volumeUsageErrCode, s.volumeUsageErrMsg = code, msg
}
