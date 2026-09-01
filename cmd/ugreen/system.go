package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lareira/ugreen-go/system"
	"github.com/spf13/cobra"
)

// newSystemCmd builds the system domain: info, firmware, and stats. It
// is the first domain slice (issue #12) and the first tracer bullet
// through the SDK, CLI, and MCP layers. All commands are read-only, so
// --dry-run is rejected like 'auth status'.
func newSystemCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "system",
		Short: "System: hardware info, firmware, and live readings",
	}
	cmd.AddCommand(newInfoCmd(a), newFirmwareCmd(a), newStatsCmd(a))
	return cmd
}

// infoResult is the output of "ugreen system info". It embeds the SDK's
// MachineInfo so the -o json form is the wire shape.
type infoResult struct {
	system.MachineInfo
}

func (r infoResult) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s, SN %s)\n", r.Common.NASName, r.Common.Model, r.Common.Serial)
	fmt.Fprintf(&b, "UGOS %s, up %s\n", r.Common.SystemVersion, formatUptime(r.Common.RunTime))
	for _, c := range r.Hardware.CPU {
		fmt.Fprintf(&b, "CPU: %s (%d cores/%d threads, %d°C)\n", c.Model, c.Core, c.Thread, c.Temperature)
	}
	for _, m := range r.Hardware.Mem {
		fmt.Fprintf(&b, "Mem: %s %s (%s)\n", formatBytes(m.Size), m.Model, m.Manufacturer)
	}
	for _, n := range r.Hardware.Net {
		fmt.Fprintf(&b, "Net: %s %s (%d Mbps)\n", n.Model, n.IP, n.Speed)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newInfoCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "info",
		Short: "Show hardware and system information",
		Long: `Shows the device identity (name, model, serial, firmware version,
uptime) and the hardware inventory (CPU, memory, network) from
GET /sysinfo/machine/common. When the NAS runs a UGOS version other
than the tested one, a warning is printed to stderr (issue #12).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'system info' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			info, err := system.GetMachineInfo(cmd.Context(), c)
			if err != nil {
				return err
			}
			a.warnVersion(info.Common.SystemVersion)
			return a.printResult(infoResult{MachineInfo: *info})
		},
	}
}

// firmwareResult is the output of "ugreen system firmware", merging the
// version check (GET /firmware/version/is_new) and the update state
// (GET /firmware/status).
type firmwareResult struct {
	CurrentVersion  string `json:"current_version"`
	UpdateAvailable bool   `json:"update_available"`
	PublishVersion  string `json:"publish_version,omitempty"`
	Running         bool   `json:"running"`
	Process         int    `json:"process"`
	CurrentStat     int    `json:"current_stat"`
	ErrorCode       int    `json:"error_code"`
	ErrorMsg        string `json:"error_msg,omitempty"`
}

func (r firmwareResult) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "current version: %s\n", r.CurrentVersion)
	if r.UpdateAvailable {
		fmt.Fprintf(&b, "update available: yes (%s)\n", r.PublishVersion)
	} else {
		b.WriteString("update available: no\n")
	}
	fmt.Fprintf(&b, "update running: %t\n", r.Running)
	if r.Running {
		fmt.Fprintf(&b, "progress: %d%%\n", r.Process)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newFirmwareCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "firmware",
		Short: "Show the firmware version and update status",
		Long: `Shows the current firmware version, whether an update is available,
and the state of the update process, from GET /firmware/version/is_new
and GET /firmware/status. When the NAS runs a UGOS version other than
the tested one, a warning is printed to stderr (issue #12).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'system firmware' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			ver, err := system.GetFirmwareVersion(cmd.Context(), c)
			if err != nil {
				return err
			}
			st, err := system.GetFirmwareStatus(cmd.Context(), c)
			if err != nil {
				return err
			}
			a.warnVersion(st.CurrentVersion)
			res := firmwareResult{
				CurrentVersion:  st.CurrentVersion,
				UpdateAvailable: ver.HasVersion,
				Running:         st.Running,
				Process:         st.Process,
				CurrentStat:     st.CurrentStat,
				ErrorCode:       st.ErrorCode,
				ErrorMsg:        st.ErrorMsg,
			}
			// A publish version of 0 means "no update known": omit it
			// rather than report a fabricated "0.0.0.0000" (mirrors the
			// MCP layer, cmd/ugreen-mcp/server.go).
			if ver.HasVersion {
				res.PublishVersion = system.VersionString(ver.PublishVersion)
			}
			return a.printResult(res)
		},
	}
}

// statsResult is the output of "ugreen system stats". It embeds the
// SDK's LiveStats so the -o json form is the wire shape.
type statsResult struct {
	system.LiveStats
}

func (r statsResult) String() string {
	var b strings.Builder
	for _, c := range r.Overview.CPU {
		fmt.Fprintf(&b, "cpu: %.2f%% (%d°C)\n", c.UsedPercent, c.Temp)
	}
	for _, m := range r.Overview.Mem {
		fmt.Fprintf(&b, "mem: %.2f%%\n", m.UsedPercent)
	}
	if s := r.Mem.Structure; s.Total > 0 {
		fmt.Fprintf(&b, "mem: %s used of %s\n", formatBytes(s.Used), formatBytes(s.Total))
	}
	for _, n := range r.Overview.Net {
		fmt.Fprintf(&b, "net: send %s/s, recv %s/s\n", formatBytes(n.SendRate), formatBytes(n.RecvRate))
	}
	for _, d := range r.Overview.Disk {
		fmt.Fprintf(&b, "disk: %.2f%% used\n", d.UsedPercent)
	}
	for _, v := range r.Overview.Volume {
		fmt.Fprintf(&b, "volume: %.2f%% used\n", v.UsedPercent)
	}
	for _, f := range r.Overview.CPUFan {
		fmt.Fprintf(&b, "cpu fan: %d rpm\n", f.Speed)
	}
	for _, f := range r.Overview.DeviceFan {
		fmt.Fprintf(&b, "device fan: %d rpm\n", f.Speed)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newStatsCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "stats",
		Short: "Show live system readings",
		Long: `Shows the live system readings — CPU, memory, network, disk,
volume, and fan usage — from GET /taskmgr/stat/get_all.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'system stats' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			stats, err := system.GetLiveStats(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(statsResult{LiveStats: *stats})
		},
	}
}

// warnVersion prints the version-contract warning to stderr when the NAS
// runs a UGOS version other than the tested one (issue #12). The warning
// never fails the command: a version mismatch is a warning, not an
// error.
func (a *app) warnVersion(reported string) {
	if w := system.CheckVersion(reported); w != "" {
		// Nothing meaningful to do if stderr itself is broken; the
		// warning is best-effort by design (it never fails the command).
		_, _ = fmt.Fprintf(a.errOut, "ugreen: warning: %s\n", w)
	}
}

// formatUptime renders a seconds-since-boot value as "Nd Nh Nm".
func formatUptime(seconds int64) string {
	d := time.Duration(seconds) * time.Second
	days := int64(d.Hours()) / 24
	hours := int64(d.Hours()) % 24
	mins := int64(d.Minutes()) % 60
	return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
}

// formatBytes renders a byte count with a binary unit, e.g. "8.0 GiB".
func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
