//go:build integration

package system_test

// Integration tests against a real NAS (issue #12), gated by the
// integration build tag and configured via env vars (docs/testing.md).
// Run manually, never in CI:
//
//	UGREEN_HOST=https://nas.local:9443 \
//	UGREEN_USER=agent \
//	UGREEN_PASSWORD=... \
//	go test -tags=integration ./system/
//
// The tests are read-only: they fetch system info, firmware state, and
// live readings, and cross-check the version contract against the
// reported UGOS version.

import (
	"context"
	"os"
	"testing"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/system"
)

// integrationClient returns a logged-in client for the env-configured
// NAS, or skips the test when the env vars are absent.
func integrationClient(t *testing.T) *client.Client {
	t.Helper()
	host := os.Getenv("UGREEN_HOST")
	user := os.Getenv("UGREEN_USER")
	pass := os.Getenv("UGREEN_PASSWORD")
	if host == "" || user == "" || pass == "" {
		t.Skip("set UGREEN_HOST/UGREEN_USER/UGREEN_PASSWORD to run integration tests")
	}
	c, err := client.New(host, client.WithInsecureSkipVerify())
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	if _, err := c.Login(context.Background(), user, pass); err != nil {
		t.Fatalf("Login: %v", err)
	}
	return c
}

func TestMachineInfoIntegration(t *testing.T) {
	c := integrationClient(t)
	info, err := system.GetMachineInfo(context.Background(), c)
	if err != nil {
		t.Fatalf("GetMachineInfo: %v", err)
	}
	if info.Common.Model == "" || info.Common.Serial == "" || info.Common.NASName == "" {
		t.Errorf("identity incomplete: %+v", info.Common)
	}
	if info.Common.SystemVersion == "" {
		t.Error("system_version empty")
	}
	if len(info.Hardware.CPU) == 0 || len(info.Hardware.Mem) == 0 || len(info.Hardware.Net) == 0 {
		t.Errorf("hardware inventory incomplete: %+v", info.Hardware)
	}
	// The version contract warns, never fails: log the warning so the
	// operator sees it, but the test passes either way.
	if w := system.CheckVersion(info.Common.SystemVersion); w != "" {
		t.Logf("version warning: %s", w)
	}
}

func TestFirmwareIntegration(t *testing.T) {
	c := integrationClient(t)
	ctx := context.Background()

	ver, err := system.GetFirmwareVersion(ctx, c)
	if err != nil {
		t.Fatalf("GetFirmwareVersion: %v", err)
	}
	if ver.CurrentVersion == 0 {
		t.Error("current_version = 0")
	}
	// The encoded version must format back to the dotted string the
	// machine info reports — a cross-check of the encoding.
	info, err := system.GetMachineInfo(ctx, c)
	if err != nil {
		t.Fatalf("GetMachineInfo: %v", err)
	}
	if got := system.VersionString(ver.CurrentVersion); got != info.Common.SystemVersion {
		t.Errorf("VersionString(%d) = %q, want %q (machine system_version)",
			ver.CurrentVersion, got, info.Common.SystemVersion)
	}

	st, err := system.GetFirmwareStatus(ctx, c)
	if err != nil {
		t.Fatalf("GetFirmwareStatus: %v", err)
	}
	if st.CurrentVersion == "" {
		t.Error("status current_version empty")
	}
	if st.CurrentVersion != info.Common.SystemVersion {
		t.Errorf("status current_version = %q, want %q", st.CurrentVersion, info.Common.SystemVersion)
	}
}

func TestLiveStatsIntegration(t *testing.T) {
	c := integrationClient(t)
	stats, err := system.GetLiveStats(context.Background(), c)
	if err != nil {
		t.Fatalf("GetLiveStats: %v", err)
	}
	if len(stats.Overview.CPU) == 0 {
		t.Error("no CPU sample")
	} else if p := stats.Overview.CPU[0].UsedPercent; p < 0 || p > 100 {
		t.Errorf("cpu used_percent = %v, want 0..100", p)
	}
	if len(stats.Overview.Mem) == 0 {
		t.Error("no memory sample")
	}
	if s := stats.Mem.Structure; s.Total == 0 {
		t.Errorf("mem structure incomplete: %+v", s)
	}
	if stats.Timestamp == 0 {
		t.Error("timestamp = 0")
	}
}

// TestVersionContractIntegration pins the contract against the live NAS:
// CheckVersion never errors, and the supported version is the one the
// NAS reports (or the warning names the difference).
func TestVersionContractIntegration(t *testing.T) {
	c := integrationClient(t)
	info, err := system.GetMachineInfo(context.Background(), c)
	if err != nil {
		t.Fatalf("GetMachineInfo: %v", err)
	}
	if w := system.CheckVersion(info.Common.SystemVersion); w != "" {
		t.Logf("NAS version %q differs from supported %q: %s",
			info.Common.SystemVersion, system.SupportedVersion, w)
	}
	// The login session carries the same version the machine info
	// reports.
	if got := c.Session().SystemVersion; got != "" && got != info.Common.SystemVersion {
		t.Errorf("session system_version = %q, want %q", got, info.Common.SystemVersion)
	}
}
