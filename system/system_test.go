package system_test

// System-domain tests (issue #12), run against the mock UGOS server —
// the single test seam of the SDK (docs/testing.md). They assert the
// decoded shapes of the captured system endpoints and the error paths.

import (
	"context"
	"errors"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/internal/mockugos"
	"github.com/lareira/ugreen-go/system"
)

const (
	testUser     = "agent"
	testPassword = "Gy4nQerN"
)

// newTestClient builds a client pointed at the mock, mirroring the CLI
// and MCP test setup.
func newTestClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	c, err := client.New("", client.WithBaseURL(s.URL()), client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return c
}

// loggedInClient returns a client with a session on the mock.
func loggedInClient(t *testing.T, s *mockugos.Server) *client.Client {
	t.Helper()
	s.SetUser(testUser, testPassword)
	c := newTestClient(t, s)
	if _, err := c.Login(context.Background(), testUser, testPassword); err != nil {
		t.Fatalf("Login: %v", err)
	}
	return c
}

func TestGetMachineInfo(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	info, err := system.GetMachineInfo(context.Background(), c)
	if err != nil {
		t.Fatalf("GetMachineInfo: %v", err)
	}
	// The identity section, as captured from the real NAS.
	if info.Common.NASName != "UGreen-NAS" || info.Common.Model != "DXP4800 Plus" {
		t.Errorf("identity = %+v, want UGreen-NAS / DXP4800 Plus", info.Common)
	}
	if info.Common.Serial != "0123456789ABCDEF" {
		t.Errorf("serial = %q, want 0123456789ABCDEF", info.Common.Serial)
	}
	if info.Common.SystemVersion != system.SupportedVersion {
		t.Errorf("system_version = %q, want %q", info.Common.SystemVersion, system.SupportedVersion)
	}
	if info.Common.RunTime <= 0 {
		t.Errorf("run_time = %d, want > 0", info.Common.RunTime)
	}
	// The hardware inventory.
	if len(info.Hardware.CPU) != 1 || info.Hardware.CPU[0].Model == "" || info.Hardware.CPU[0].Core == 0 {
		t.Errorf("cpu = %+v, want one populated CPU", info.Hardware.CPU)
	}
	if len(info.Hardware.Mem) != 1 || info.Hardware.Mem[0].Size == 0 {
		t.Errorf("mem = %+v, want one populated module", info.Hardware.Mem)
	}
	if len(info.Hardware.Net) != 1 || info.Hardware.Net[0].IP == "" {
		t.Errorf("net = %+v, want one populated interface", info.Hardware.Net)
	}
}

func TestGetFirmwareVersion(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	ver, err := system.GetFirmwareVersion(context.Background(), c)
	if err != nil {
		t.Fatalf("GetFirmwareVersion: %v", err)
	}
	if ver.CurrentVersion != 117000095 {
		t.Errorf("current_version = %d, want 117000095", ver.CurrentVersion)
	}
	if ver.PublishVersion != 119010126 {
		t.Errorf("publish_version = %d, want 119010126", ver.PublishVersion)
	}
	if !ver.HasVersion {
		t.Error("has_version = false, want true")
	}
	// The encoded versions format back to the dotted strings.
	if got := system.VersionString(ver.CurrentVersion); got != "1.17.0.0095" {
		t.Errorf("VersionString(current) = %q, want 1.17.0.0095", got)
	}
	if got := system.VersionString(ver.PublishVersion); got != "1.19.1.0126" {
		t.Errorf("VersionString(publish) = %q, want 1.19.1.0126", got)
	}
}

func TestGetFirmwareStatus(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	st, err := system.GetFirmwareStatus(context.Background(), c)
	if err != nil {
		t.Fatalf("GetFirmwareStatus: %v", err)
	}
	if st.CurrentVersion != system.SupportedVersion {
		t.Errorf("current_version = %q, want %q", st.CurrentVersion, system.SupportedVersion)
	}
	if st.Running {
		t.Error("running = true, want false")
	}
	if st.RemoteBase == nil {
		t.Fatal("remote_base = nil, want the available update")
	}
	if st.RemoteBase.VersionName != "1.19.1.0126" || st.RemoteBase.Size == 0 {
		t.Errorf("remote_base = %+v, want version 1.19.1.0126 with a size", st.RemoteBase)
	}
}

func TestGetLiveStats(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	stats, err := system.GetLiveStats(context.Background(), c)
	if err != nil {
		t.Fatalf("GetLiveStats: %v", err)
	}
	if len(stats.Overview.CPU) != 1 || stats.Overview.CPU[0].UsedPercent <= 0 {
		t.Errorf("cpu = %+v, want one sample with usage", stats.Overview.CPU)
	}
	if len(stats.Overview.Mem) != 1 || stats.Overview.Mem[0].UsedPercent <= 0 {
		t.Errorf("mem = %+v, want one sample with usage", stats.Overview.Mem)
	}
	if len(stats.Overview.Net) != 1 {
		t.Errorf("net = %+v, want one sample", stats.Overview.Net)
	}
	if len(stats.Overview.Disk) != 1 || len(stats.Overview.Volume) != 1 {
		t.Errorf("disk/volume = %+v / %+v, want one sample each", stats.Overview.Disk, stats.Overview.Volume)
	}
	if len(stats.Overview.CPUFan) != 1 || stats.Overview.CPUFan[0].Speed == 0 {
		t.Errorf("cpu_fan = %+v, want one sample with speed", stats.Overview.CPUFan)
	}
	if s := stats.Mem.Structure; s.Total == 0 || s.Used == 0 {
		t.Errorf("mem structure = %+v, want total and used", s)
	}
	if stats.Timestamp == 0 {
		t.Error("timestamp = 0, want the sample time")
	}
}

// TestSystemErrors pins the error path: a failing endpoint surfaces the
// typed client error, and the operation does not fabricate data.
func TestSystemErrors(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	s.SetMachineInfoError(client.CodeNotFound, "not found")
	if _, err := system.GetMachineInfo(context.Background(), c); err == nil {
		t.Fatal("GetMachineInfo with failing mock: err = nil")
	} else {
		var nf *client.NotFoundError
		if !errors.As(err, &nf) {
			t.Errorf("err = %v, want *client.NotFoundError", err)
		}
	}
	s.SetMachineInfoError(0, "")

	s.SetFirmwareVersionError(client.CodeValidation, "parameter error")
	if _, err := system.GetFirmwareVersion(context.Background(), c); err == nil {
		t.Fatal("GetFirmwareVersion with failing mock: err = nil")
	} else {
		var ve *client.ValidationError
		if !errors.As(err, &ve) {
			t.Errorf("err = %v, want *client.ValidationError", err)
		}
	}
	s.SetFirmwareVersionError(0, "")

	s.SetFirmwareStatusError(0, "")

	// An expired session (1024) triggers the automatic re-auth: the
	// operation recovers with a fresh session. ExpireSessions is used
	// instead of the error knob because the knob would also fail the
	// retried request (the re-auth issues a new, valid session).
	s.ExpireSessions()
	if _, err := system.GetFirmwareStatus(context.Background(), c); err != nil {
		t.Errorf("GetFirmwareStatus after expiry: %v, want automatic re-auth", err)
	}

	s.SetLiveStatsError(client.CodeNotFound, "not found")
	if _, err := system.GetLiveStats(context.Background(), c); err == nil {
		t.Fatal("GetLiveStats with failing mock: err = nil")
	}
}

// TestSystemVersionKnob pins the mock's SetSystemVersion knob: the
// system endpoints report the overridden version, which CheckVersion
// flags.
func TestSystemVersionKnob(t *testing.T) {
	s := mockugos.New(t)
	c := loggedInClient(t, s)

	s.SetSystemVersion("1.18.0.0000")
	info, err := system.GetMachineInfo(context.Background(), c)
	if err != nil {
		t.Fatalf("GetMachineInfo: %v", err)
	}
	if info.Common.SystemVersion != "1.18.0.0000" {
		t.Errorf("system_version = %q, want 1.18.0.0000", info.Common.SystemVersion)
	}
	if w := system.CheckVersion(info.Common.SystemVersion); w == "" {
		t.Error("CheckVersion(1.18.0.0000) = \"\", want a warning")
	}
}
