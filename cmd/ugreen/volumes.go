package main

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/lareira/ugreen-go/volumes"
	"github.com/spf13/cobra"
)

// newVolumesCmd builds the volumes domain: list, create, delete, and
// usage (issue #17). list and usage are read-only, so --dry-run is
// rejected like 'auth status'; create and delete are mutating and
// preview their request with --dry-run.
func newVolumesCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "volumes",
		Short: "Volumes: list, create, delete, and inspect storage volumes",
	}
	cmd.AddCommand(newVolumesListCmd(a), newVolumesCreateCmd(a), newVolumesDeleteCmd(a), newVolumesUsageCmd(a))
	return cmd
}

// volumesListResult is the output of "ugreen volumes list". It embeds the
// SDK's Volume so the -o json form is the wire shape.
type volumesListResult struct {
	Volumes []volumes.Volume `json:"volumes"`
}

func (r volumesListResult) String() string {
	if len(r.Volumes) == 0 {
		return "no volumes"
	}
	var b strings.Builder
	for _, v := range r.Volumes {
		fmt.Fprintf(&b, "%s (%s, %s, %s used of %s)\n",
			v.Label, v.Filesystem, v.MountPath, formatBytes(v.Used), formatBytes(v.Total))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newVolumesListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List storage volumes",
		Long: `Lists the storage volumes (GET /storage/volume/list): name,
filesystem, mount path, and usage.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'volumes list' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			vols, err := volumes.List(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(volumesListResult{Volumes: vols})
		},
	}
}

func newVolumesCreateCmd(a *app) *cobra.Command {
	var pool, size, filesystem string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a volume on a storage pool",
		Long: `Creates a volume on a storage pool (POST
/v1/storage/volume/createWithPool). The operation is synchronous: the
volume appears in 'ugreen volumes list' once formatting completes.
With --dry-run the request is previewed without sending it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			req := volumes.CreateRequest{}
			req.Pool = pool
			req.Storage.Size = size
			req.Storage.Filesystem = filesystem
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/storage/volume/createWithPool", req)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := volumes.Create(cmd.Context(), c, req); err != nil {
				return err
			}
			return a.printResult(createResult{Kind: "volume", Name: fmt.Sprintf("%s on %s", size, pool)})
		},
	}
	cmd.Flags().StringVar(&pool, "pool", "", "storage pool name (required)")
	cmd.Flags().StringVar(&size, "size", "", "volume size, e.g. 17GB or 1TB (required)")
	cmd.Flags().StringVar(&filesystem, "filesystem", "ext4", "filesystem: ext4 or btrfs")
	return cmd
}

func newVolumesDeleteCmd(a *app) *cobra.Command {
	var device, password string
	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Delete a volume",
		Long: `Deletes a volume (POST /v1/storage/volume/delete). The operation
is password-protected: the current user's password is RSA-sealed and
sent in the X-CurPass-Token and X-Cloud-Token headers, as the web UI
does. --password defaults to the login password; a wrong password
fails with error 1115 (incorrect password). With --dry-run the request
is previewed without sending it (the password headers are sealed on
send).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/storage/volume/delete", map[string]string{"name": device})
			}
			c, creds, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if password == "" {
				password = creds.Password
			}
			if err := volumes.Delete(cmd.Context(), c, device, password); err != nil {
				return err
			}
			return a.printResult(deleteResult{Kind: "volume", Device: device})
		},
	}
	cmd.Flags().StringVar(&device, "device", "", "volume device path, e.g. /dev/mapper/... (required)")
	cmd.Flags().StringVar(&password, "password", "", "NAS password for the operation (defaults to the login password)")
	return cmd
}

func newVolumesUsageCmd(a *app) *cobra.Command {
	var pool, volume string
	cmd := &cobra.Command{
		Use:   "usage",
		Short: "Show a volume's space usage breakdown",
		Long: `Shows the space usage breakdown of a volume (GET
/storage/volume/spaceUsage): total, available, and the space consumed
by shared folders, LUNs, snapshots, and system directories.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'volumes usage' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			usage, err := volumes.Usage(cmd.Context(), c, pool, volume)
			if err != nil {
				return err
			}
			return a.printResult(volumesUsageResult{SpaceUsage: *usage})
		},
	}
	cmd.Flags().StringVar(&pool, "pool", "", "storage pool name (required)")
	cmd.Flags().StringVar(&volume, "volume", "", "volume name, e.g. volume1 (required)")
	return cmd
}

// volumesUsageResult is the output of "ugreen volumes usage". It embeds
// the SDK's SpaceUsage so the -o json form is the wire shape.
type volumesUsageResult struct {
	volumes.SpaceUsage
}

func (r volumesUsageResult) String() string {
	return fmt.Sprintf("total %s, available %s\nshared folders %s, LUNs %s, snapshots %s, other %s",
		formatBytes(r.Total), formatBytes(r.Available),
		formatBytes(r.ShareSize), formatBytes(r.LUNSize), formatBytes(r.SnapshotSize), formatBytes(r.OtherSize))
}

// createResult is the output of a successful create command.
type createResult struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

func (r createResult) String() string {
	return fmt.Sprintf("created %s %s", r.Kind, r.Name)
}

// deleteResult is the output of a successful delete command.
type deleteResult struct {
	Kind   string `json:"kind"`
	Device string `json:"device"`
}

func (r deleteResult) String() string {
	return fmt.Sprintf("deleted %s %s", r.Kind, r.Device)
}
