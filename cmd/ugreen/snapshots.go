package main

// Filesystem-snapshots CLI commands (issue #22): list the folders that can
// hold snapshots, list a folder's snapshots, and create, edit, delete, and
// clone them. list and folders are read-only, so --dry-run is rejected; the
// rest are mutating and preview their request. edit follows
// read-modify-write: it reads the current snapshot and overlays only the
// flags passed.

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lareira/ugreen-go/snapshots"
	"github.com/spf13/cobra"
)

// newSnapshotCmd builds the snapshot domain.
func newSnapshotCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "snapshot",
		Short: "Filesystem snapshots: folders, list, create, edit, delete, and clone",
		Long: `Manages btrfs snapshots of shared folders and user home directories
(the snapshot app, unrelated to VM snapshots). The folder argument is a
folder name as shown by "snapshot folders".`,
	}
	cmd.AddCommand(
		newSnapshotFoldersCmd(a),
		newSnapshotListCmd(a),
		newSnapshotCreateCmd(a),
		newSnapshotEditCmd(a),
		newSnapshotDeleteCmd(a),
		newSnapshotCloneCmd(a),
	)
	return cmd
}

// snapshotFoldersResult is the output of "ugreen snapshot folders".
type snapshotFoldersResult struct {
	Folders []snapshots.Folder `json:"folders"`
}

func (r snapshotFoldersResult) String() string {
	if len(r.Folders) == 0 {
		return "no snapshot folders"
	}
	var b strings.Builder
	for _, f := range r.Folders {
		fmt.Fprintf(&b, "%d\t%s\t%s\t%d\t%s\n", f.ID, f.Type, f.FolderName, f.SnapshotNumber, formatSnapshotTime(f.LatestSnapshotTimestamp))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newSnapshotFoldersCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "folders",
		Short: "List the folders that can hold snapshots",
		Long: `Lists the home directories and shared folders that can hold
snapshots (GET /v1/snapshot/folder/home and .../share): id, type, name,
snapshot count, and the newest snapshot's time.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'snapshot folders' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			list, err := snapshots.AllFolders(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(snapshotFoldersResult{Folders: list})
		},
	}
}

// snapshotListResult is the output of "ugreen snapshot list".
type snapshotListResult struct {
	Folder    string               `json:"folder"`
	FolderID  int                  `json:"folder_id"`
	Snapshots []snapshots.Snapshot `json:"snapshots"`
}

func (r snapshotListResult) String() string {
	if len(r.Snapshots) == 0 {
		return fmt.Sprintf("no snapshots in %s", r.Folder)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (id %d):\n", r.Folder, r.FolderID)
	for _, s := range r.Snapshots {
		lock := "unlocked"
		if s.IsLocked {
			lock = "locked"
		}
		access := "accessible"
		if !s.Accessible {
			access = "inaccessible"
		}
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\t%s\t%s\n", s.ID, s.Name, formatSnapshotTime(s.CreateTimestamp), lock, access, s.Desc)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newSnapshotListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "list <folder>",
		Short: "List a folder's snapshots",
		Long: `Lists the snapshots of one folder (GET /v1/snapshot/snapshot):
id, generated name, creation time, lock and accessibility, and description.
The folder is a name shown by "snapshot folders".`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'snapshot list' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			folder, err := snapshots.FindFolder(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			list, err := snapshots.List(cmd.Context(), c, folder.ID, folder.Type)
			if err != nil {
				return err
			}
			return a.printResult(snapshotListResult{
				Folder: folder.FolderName, FolderID: folder.ID, Snapshots: list.List,
			})
		},
	}
}

// snapshotCreateResult is the output of "ugreen snapshot create".
type snapshotCreateResult struct {
	Folder  string `json:"folder"`
	Created bool   `json:"created"`
}

func (r snapshotCreateResult) String() string {
	return fmt.Sprintf("created snapshot of %s", r.Folder)
}

func newSnapshotCreateCmd(a *app) *cobra.Command {
	var desc string
	var lock bool
	cmd := &cobra.Command{
		Use:   "create <folder>",
		Short: "Take a snapshot of a folder",
		Long: `Takes a snapshot of one folder (POST /v1/snapshot/snapshot).
UGOS names the snapshot itself, after the creation time. --lock sets the
lock flag; the web UI then refuses to delete it, but the API does not
enforce it. The folder is a name shown by "snapshot folders". With
--dry-run the request is previewed without sending it (the folder is still
resolved).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			folder, err := snapshots.FindFolder(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/snapshot/snapshot",
					snapshotCreatePreview(folder, desc, lock))
			}
			if err := snapshots.Create(cmd.Context(), c, folder.ID, folder.Type, desc, lock); err != nil {
				return err
			}
			return a.printResult(snapshotCreateResult{Folder: folder.FolderName, Created: true})
		},
	}
	cmd.Flags().StringVar(&desc, "desc", "", "description stored with the snapshot")
	cmd.Flags().BoolVar(&lock, "lock", false, "mark the snapshot locked (the web UI then refuses to delete it)")
	return cmd
}

// snapshotEditResult is the output of "ugreen snapshot edit".
type snapshotEditResult struct {
	Folder  string `json:"folder"`
	ID      int    `json:"id"`
	Updated bool   `json:"updated"`
}

func (r snapshotEditResult) String() string {
	return fmt.Sprintf("updated snapshot %d in %s", r.ID, r.Folder)
}

func newSnapshotEditCmd(a *app) *cobra.Command {
	var desc string
	var lock bool
	cmd := &cobra.Command{
		Use:   "edit <folder> <id>",
		Short: "Change a snapshot's description or lock",
		Long: `Changes a snapshot's description or lock state (PUT
/v1/snapshot/snapshot). The command reads the current snapshot and overlays
only the flags you pass (read-modify-write), so --desc and --lock are
independent. The folder is a name shown by "snapshot folders". With
--dry-run the request is previewed without sending it (the current
snapshot is still read).`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseSnapshotID(args[1])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			folder, err := snapshots.FindFolder(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			current, err := snapshots.List(cmd.Context(), c, folder.ID, folder.Type)
			if err != nil {
				return err
			}
			snapshot, err := findSnapshot(current.List, id)
			if err != nil {
				return err
			}
			newDesc := snapshot.Desc
			if cmd.Flags().Changed("desc") {
				newDesc = desc
			}
			newLock := snapshot.IsLocked
			if cmd.Flags().Changed("lock") {
				newLock = lock
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPut, "/v1/snapshot/snapshot",
					snapshotEditPreview(folder, id, newDesc, newLock))
			}
			if err := snapshots.Edit(cmd.Context(), c, folder.ID, folder.Type, id, newDesc, newLock); err != nil {
				return err
			}
			return a.printResult(snapshotEditResult{Folder: folder.FolderName, ID: id, Updated: true})
		},
	}
	cmd.Flags().StringVar(&desc, "desc", "", "new description")
	cmd.Flags().BoolVar(&lock, "lock", false, "mark the snapshot locked (the web UI then refuses to delete it)")
	return cmd
}

// snapshotDeleteResult is the output of "ugreen snapshot delete".
type snapshotDeleteResult struct {
	Folder  string `json:"folder"`
	Deleted []int  `json:"deleted"`
}

func (r snapshotDeleteResult) String() string {
	return fmt.Sprintf("deleted %d snapshot(s) from %s", len(r.Deleted), r.Folder)
}

func newSnapshotDeleteCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "delete <folder> <id>...",
		Short: "Delete one or more snapshots",
		Long: `Deletes one or more snapshots (DELETE /v1/snapshot/snapshot, with
the ids in the body). A locked snapshot is deleted just the same: the lock
is a hint the web UI honours, not protection the API enforces. The folder is
a name shown by "snapshot folders". With --dry-run the request is previewed
without sending it (the folder is still resolved).`,
		Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			ids, err := parseSnapshotIDs(args[1:])
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			folder, err := snapshots.FindFolder(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodDelete, "/v1/snapshot/snapshot",
					snapshotDeletePreview(folder, ids))
			}
			if err := snapshots.Delete(cmd.Context(), c, folder.ID, folder.Type, ids); err != nil {
				return err
			}
			return a.printResult(snapshotDeleteResult{Folder: folder.FolderName, Deleted: ids})
		},
	}
	return cmd
}

// snapshotCloneResult is the output of "ugreen snapshot clone".
type snapshotCloneResult struct {
	Folder  string `json:"folder"`
	ID      int    `json:"id"`
	NewName string `json:"new_name"`
	Cloned  bool   `json:"cloned"`
}

func (r snapshotCloneResult) String() string {
	return fmt.Sprintf("cloned snapshot %d in %s to %s", r.ID, r.Folder, r.NewName)
}

func newSnapshotCloneCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "clone <folder> <id> <new-name>",
		Short: "Copy a snapshot into a new folder",
		Long: `Copies a snapshot's contents into a new shared folder beside the
original (POST /v1/snapshot/snapshot/clone), leaving the original
untouched. The new folder is an ordinary share; remove it with "share
delete". The folder is a name shown by "snapshot folders". With --dry-run
the request is previewed without sending it (the folder is still resolved).`,
		Args: cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := parseSnapshotID(args[1])
			if err != nil {
				return err
			}
			newName := strings.TrimSpace(args[2])
			if newName == "" {
				return errors.New("the new folder name must not be empty")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			folder, err := snapshots.FindFolder(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/snapshot/snapshot/clone",
					snapshotClonePreview(folder, id, newName))
			}
			if err := snapshots.Clone(cmd.Context(), c, folder.ID, folder.Type, id, newName); err != nil {
				return err
			}
			return a.printResult(snapshotCloneResult{Folder: folder.FolderName, ID: id, NewName: newName, Cloned: true})
		},
	}
	return cmd
}

// parseSnapshotID parses a positive snapshot id.
func parseSnapshotID(s string) (int, error) {
	id, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid snapshot id %q (want a positive integer)", s)
	}
	return id, nil
}

// parseSnapshotIDs parses one or more positive snapshot ids.
func parseSnapshotIDs(args []string) ([]int, error) {
	ids := make([]int, len(args))
	for i, arg := range args {
		id, err := parseSnapshotID(arg)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	return ids, nil
}

// findSnapshot returns the snapshot with the given id, or an error.
func findSnapshot(list []snapshots.Snapshot, id int) (*snapshots.Snapshot, error) {
	for i := range list {
		if list[i].ID == id {
			return &list[i], nil
		}
	}
	return nil, fmt.Errorf("snapshot %d not found in the folder", id)
}

// formatSnapshotTime renders a Unix timestamp, or "-" when unset (-1).
func formatSnapshotTime(ts int64) string {
	if ts < 0 {
		return "-"
	}
	return time.Unix(ts, 0).Format("2006-01-02 15:04:05")
}

// snapshotCreatePreview is the previewed create body.
func snapshotCreatePreview(folder *snapshots.Folder, desc string, lock bool) map[string]any {
	return map[string]any{
		"folder_id": folder.ID, "folder_type": folder.Type,
		"desc": desc, "is_locked": lock,
	}
}

// snapshotEditPreview is the previewed edit body.
func snapshotEditPreview(folder *snapshots.Folder, id int, desc string, lock bool) map[string]any {
	return map[string]any{
		"folder_id": folder.ID, "folder_type": folder.Type,
		"snapshot_id": id, "desc": desc, "is_locked": lock,
	}
}

// snapshotDeletePreview is the previewed delete body.
func snapshotDeletePreview(folder *snapshots.Folder, ids []int) map[string]any {
	return map[string]any{
		"folder_id": folder.ID, "folder_type": folder.Type, "snapshot_ids": ids,
	}
}

// snapshotClonePreview is the previewed clone body.
func snapshotClonePreview(folder *snapshots.Folder, id int, newName string) map[string]any {
	return map[string]any{
		"folder_id": folder.ID, "folder_type": folder.Type,
		"snapshot_id": id, "new_name": newName,
	}
}
