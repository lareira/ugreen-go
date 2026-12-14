package main

// Apps CLI commands (issue #19): list, install, uninstall, start, stop,
// and status. list and status are read-only, so --dry-run is rejected
// like 'auth status'; the rest are mutating and preview their request
// with --dry-run. install and uninstall are asynchronous: the CLI blocks
// on the returned task handle via Wait.

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/lareira/ugreen-go/apps"
	"github.com/spf13/cobra"
)

// newAppsCmd builds the apps domain.
func newAppsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "apps",
		Short: "Apps: list, install, uninstall, start, stop, and inspect App Center apps",
	}
	cmd.AddCommand(
		newAppsListCmd(a),
		newAppsInstallCmd(a),
		newAppsUninstallCmd(a),
		newAppsStartCmd(a),
		newAppsStopCmd(a),
		newAppsStatusCmd(a),
	)
	return cmd
}

// appsListResult is the output of "ugreen apps list". It embeds the SDK's
// App so the -o json form is the wire shape.
type appsListResult struct {
	Apps []apps.App `json:"apps"`
}

func (r appsListResult) String() string {
	if len(r.Apps) == 0 {
		return "no apps"
	}
	var b strings.Builder
	for _, a := range r.Apps {
		state := "stopped"
		if a.IsRunning {
			state = "running"
		}
		version := a.LocalVersion.Version
		if version == "" {
			version = a.Version.Version
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\n", a.Name("en-US"), a.AppID, version, state)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newAppsListCmd(a *app) *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List App Center apps",
		Long: `Lists the App Center apps (POST /v1/app/list): name, app id,
version, and running state. By default only installed apps are listed;
--all lists the full catalog.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'apps list' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			var opts []apps.ListOption
			if all {
				opts = append(opts, apps.WithInstalledOnly(false))
			}
			list, err := apps.List(cmd.Context(), c, opts...)
			if err != nil {
				return err
			}
			sort.Slice(list, func(i, j int) bool { return list[i].AppID < list[j].AppID })
			return a.printResult(appsListResult{Apps: list})
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "list the full catalog, not just installed apps")
	return cmd
}

// appsInstallResult is the output of "ugreen apps install".
type appsInstallResult struct {
	AppID  string `json:"appId"`
	Volume string `json:"volume"`
}

func (r appsInstallResult) String() string {
	return fmt.Sprintf("installed %s on %s", r.AppID, r.Volume)
}

func newAppsInstallCmd(a *app) *cobra.Command {
	var volume string
	cmd := &cobra.Command{
		Use:   "install <appID>",
		Short: "Install an app",
		Long: `Installs an app (POST /v1/app/preCheckInstall then POST
/v1/app/install). The operation is asynchronous: the CLI waits for the
install to complete. With --dry-run the request is previewed without
sending it.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			appID := args[0]
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/app/install", map[string]any{
					"installPath": volume, "ids": []string{appID}, "as_default": false, "version": 1,
				})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			task, err := apps.Install(cmd.Context(), c, appID, volume)
			if err != nil {
				return err
			}
			if _, err := task.Wait(cmd.Context()); err != nil {
				return err
			}
			return a.printResult(appsInstallResult{AppID: appID, Volume: volume})
		},
	}
	cmd.Flags().StringVar(&volume, "volume", "/volume1", "install path, e.g. /volume1")
	return cmd
}

// appsUninstallResult is the output of "ugreen apps uninstall".
type appsUninstallResult struct {
	AppID string `json:"appId"`
}

func (r appsUninstallResult) String() string {
	return fmt.Sprintf("uninstalled %s", r.AppID)
}

func newAppsUninstallCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "uninstall <appID>",
		Short: "Uninstall an app",
		Long: `Uninstalls an app (POST /v1/app/uninstall), removing its user
data (clean: true, as the web UI does). The operation is asynchronous:
the CLI waits for the uninstall to complete. With --dry-run the request
is previewed without sending it.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			appID := args[0]
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/app/uninstall", map[string]any{
					"ids": []string{appID}, "clean": true, "user_data_keys": []string{},
				})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			task, err := apps.Uninstall(cmd.Context(), c, appID)
			if err != nil {
				return err
			}
			if _, err := task.Wait(cmd.Context()); err != nil {
				return err
			}
			return a.printResult(appsUninstallResult{AppID: appID})
		},
	}
	return cmd
}

// appsCtlResult is the output of "ugreen apps start" and "ugreen apps
// stop".
type appsCtlResult struct {
	AppID  string `json:"appId"`
	Action string `json:"action"`
}

func (r appsCtlResult) String() string {
	return fmt.Sprintf("%s %s", r.Action, r.AppID)
}

// newAppsStartCmd builds "ugreen apps start".
func newAppsStartCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "start <appID>",
		Short: "Start an app",
		Long: `Starts an app (POST /v1/app/ctl with status "start"). The
operation is synchronous. With --dry-run the request is previewed
without sending it.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAppsCtl(cmd, args[0], "start")
		},
	}
}

// newAppsStopCmd builds "ugreen apps stop".
func newAppsStopCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "stop <appID>",
		Short: "Stop an app",
		Long: `Stops an app (POST /v1/app/ctl with status "stop"). The
operation is synchronous. With --dry-run the request is previewed
without sending it.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.runAppsCtl(cmd, args[0], "stop")
		},
	}
}

// runAppsCtl runs a start or stop: it performs the SDK operation and
// prints the result. The two commands share it — only the wire status and
// the action word differ.
func (a *app) runAppsCtl(cmd *cobra.Command, appID, action string) error {
	if a.dryRun {
		return a.previewRequest(http.MethodPost, "/v1/app/ctl", map[string]any{"id": appID, "status": action})
	}
	c, _, err := a.clientWithSession()
	if err != nil {
		return err
	}
	if action == "start" {
		err = apps.Start(cmd.Context(), c, appID)
	} else {
		err = apps.Stop(cmd.Context(), c, appID)
	}
	if err != nil {
		return err
	}
	return a.printResult(appsCtlResult{AppID: appID, Action: action})
}

// appsStatusResult is the output of "ugreen apps status".
type appsStatusResult struct {
	Statuses map[string]apps.AppStatus `json:"statuses"`
}

func (r appsStatusResult) String() string {
	if len(r.Statuses) == 0 {
		return "no apps"
	}
	var b strings.Builder
	ids := make([]string, 0, len(r.Statuses))
	for id := range r.Statuses {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		st := r.Statuses[id]
		state := "stopped"
		if st.IsRunning {
			state = "running"
		}
		if !st.IsInstalled {
			state = "not installed"
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\n", id, st.Version, state)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newAppsStatusCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "status <appID>...",
		Short: "Report the live service state of apps",
		Long: `Reports the live service state of one or more apps (POST
/v1/app/service/status): version, installed, and running state.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'apps status' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			statuses, err := apps.Status(cmd.Context(), c, args...)
			if err != nil {
				return err
			}
			return a.printResult(appsStatusResult{Statuses: statuses})
		},
	}
}
