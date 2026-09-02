package main

// Files CLI commands (issue #16): list, create, move, copy, delete,
// rename, upload, and download. list and download are read-only, so
// --dry-run is rejected like 'auth status'; the rest are mutating and
// preview their request with --dry-run. move and copy are asynchronous:
// the CLI blocks on the returned task handle via Wait.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/files"
	"github.com/spf13/cobra"
)

// newFilesCmd builds the files domain.
func newFilesCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "files",
		Short: "Files: list, create, move, copy, delete, rename, upload, and download files",
	}
	cmd.AddCommand(
		newFilesListCmd(a),
		newFilesCreateCmd(a),
		newFilesMoveCmd(a),
		newFilesCopyCmd(a),
		newFilesDeleteCmd(a),
		newFilesRenameCmd(a),
		newFilesUploadCmd(a),
		newFilesDownloadCmd(a),
	)
	return cmd
}

// filesListResult is the output of "ugreen files list". It embeds the
// SDK's FileEntry so the -o json form is the wire shape.
type filesListResult struct {
	Path    string            `json:"path"`
	Entries []files.FileEntry `json:"entries"`
}

func (r filesListResult) String() string {
	if len(r.Entries) == 0 {
		return fmt.Sprintf("%s: no files", r.Path)
	}
	var b strings.Builder
	for _, e := range r.Entries {
		kind := "file"
		if e.IsDir() {
			kind = "dir"
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\n", kind, e.Name, formatBytes(e.Size))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newFilesListCmd(a *app) *cobra.Command {
	var path string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the files and folders in a directory",
		Long: `Lists the children of a directory (POST
/v2/filemgr/getDirFileListV2): name, type, and size.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'files list' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			entries, err := files.List(cmd.Context(), c, path)
			if err != nil {
				return err
			}
			return a.printResult(filesListResult{Path: path, Entries: entries})
		},
	}
	cmd.Flags().StringVar(&path, "path", "", "directory to list, e.g. /volume1/ugtest16 (required)")
	return cmd
}

// filesCreateResult is the output of "ugreen files create".
type filesCreateResult struct {
	Path string `json:"path"`
}

func (r filesCreateResult) String() string {
	return fmt.Sprintf("created folder %s", r.Path)
}

func newFilesCreateCmd(a *app) *cobra.Command {
	var path string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a folder",
		Long: `Creates a folder (POST /v2/filemgr/createFolder). The parent
must exist. With --dry-run the request is previewed without sending it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v2/filemgr/createFolder", map[string]any{"path": path, "no_recursive_creation": true})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			entry, err := files.CreateFolder(cmd.Context(), c, path)
			if err != nil {
				return err
			}
			return a.printResult(filesCreateResult{Path: entry.Path})
		},
	}
	cmd.Flags().StringVar(&path, "path", "", "full path of the new folder, e.g. /volume1/ugtest16/newdir (required)")
	return cmd
}

// moveCopyBody is the request body of a move/copy, shared by the command
// and its --dry-run preview.
func moveCopyBody(src []string, dst string, move bool) map[string]any {
	return map[string]any{
		"dst": dst, "src": src, "action_type": 0, "type": move, "intranet_share_id": 0,
	}
}

// filesMoveResult is the output of "ugreen files move" and "ugreen files
// copy".
type filesMoveResult struct {
	Action string   `json:"action"`
	Src    []string `json:"src"`
	Dst    string   `json:"dst"`
}

func (r filesMoveResult) String() string {
	return fmt.Sprintf("%s %d path(s) to %s", r.Action, len(r.Src), r.Dst)
}

// runMoveCopy runs a move or copy: it performs the SDK operation, blocks
// on the returned task handle via Wait, and prints the result. The two
// commands share it — only the SDK call, the wire flag, and the action
// word differ.
func (a *app) runMoveCopy(ctx context.Context, c *client.Client, src []string, dst string, move bool, action string) error {
	var task *client.Task
	var err error
	if move {
		task, err = files.Move(ctx, c, src, dst)
	} else {
		task, err = files.Copy(ctx, c, src, dst)
	}
	if err != nil {
		return err
	}
	if _, err := task.Wait(ctx); err != nil {
		return err
	}
	return a.printResult(filesMoveResult{Action: action, Src: src, Dst: dst})
}

func newFilesMoveCmd(a *app) *cobra.Command {
	var src []string
	var dst string
	cmd := &cobra.Command{
		Use:   "move",
		Short: "Move files or folders into a directory",
		Long: `Moves one or more paths into a destination directory (POST
/v2/filemgr/cpOrMvPath). The operation is asynchronous: the CLI waits for
the task to complete. With --dry-run the request is previewed without
sending it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v2/filemgr/cpOrMvPath", moveCopyBody(src, dst, true))
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			return a.runMoveCopy(cmd.Context(), c, src, dst, true, "moved")
		},
	}
	cmd.Flags().StringArrayVar(&src, "src", nil, "source path (repeatable, required)")
	cmd.Flags().StringVar(&dst, "dst", "", "destination directory (required)")
	return cmd
}

func newFilesCopyCmd(a *app) *cobra.Command {
	var src []string
	var dst string
	cmd := &cobra.Command{
		Use:   "copy",
		Short: "Copy files or folders into a directory",
		Long: `Copies one or more paths into a destination directory (POST
/v2/filemgr/cpOrMvPath). The operation is asynchronous: the CLI waits for
the task to complete. With --dry-run the request is previewed without
sending it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v2/filemgr/cpOrMvPath", moveCopyBody(src, dst, false))
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			return a.runMoveCopy(cmd.Context(), c, src, dst, false, "copied")
		},
	}
	cmd.Flags().StringArrayVar(&src, "src", nil, "source path (repeatable, required)")
	cmd.Flags().StringVar(&dst, "dst", "", "destination directory (required)")
	return cmd
}

// filesDeleteResult is the output of "ugreen files delete".
type filesDeleteResult struct {
	Paths   []string `json:"paths"`
	Forever bool     `json:"forever"`
}

func (r filesDeleteResult) String() string {
	dest := "recycle bin"
	if r.Forever {
		dest = "permanently"
	}
	return fmt.Sprintf("deleted %d path(s) to the %s", len(r.Paths), dest)
}

func newFilesDeleteCmd(a *app) *cobra.Command {
	var paths []string
	var forever bool
	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Delete files or folders",
		Long: `Deletes one or more paths (POST /v2/filemgr/delPaths). The
operation is synchronous. Without --forever the paths go to the recycle
bin. With --dry-run the request is previewed without sending it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v2/filemgr/delPaths", map[string]any{"paths": paths, "forever": forever})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := files.Delete(cmd.Context(), c, paths, forever); err != nil {
				return err
			}
			return a.printResult(filesDeleteResult{Paths: paths, Forever: forever})
		},
	}
	cmd.Flags().StringArrayVar(&paths, "path", nil, "path to delete (repeatable, required)")
	cmd.Flags().BoolVar(&forever, "forever", false, "delete permanently instead of to the recycle bin")
	return cmd
}

// filesRenameResult is the output of "ugreen files rename".
type filesRenameResult struct {
	Path string `json:"path"`
}

func (r filesRenameResult) String() string {
	return fmt.Sprintf("renamed to %s", r.Path)
}

func newFilesRenameCmd(a *app) *cobra.Command {
	var path, name string
	cmd := &cobra.Command{
		Use:   "rename",
		Short: "Rename a file or folder",
		Long: `Renames a path (POST /v2/filemgr/rename). Name is the new
name, not a path. With --dry-run the request is previewed without sending
it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v2/filemgr/rename", map[string]any{"path": path, "new_name": name})
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			entry, err := files.Rename(cmd.Context(), c, path, name)
			if err != nil {
				return err
			}
			return a.printResult(filesRenameResult{Path: entry.Path})
		},
	}
	cmd.Flags().StringVar(&path, "path", "", "path to rename (required)")
	cmd.Flags().StringVar(&name, "name", "", "new name (required)")
	return cmd
}

// filesUploadResult is the output of "ugreen files upload".
type filesUploadResult struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
	Size int    `json:"size"`
}

func (r filesUploadResult) String() string {
	return fmt.Sprintf("uploaded %s (%s) to %s", r.Name, formatBytes(int64(r.Size)), r.Dir)
}

func newFilesUploadCmd(a *app) *cobra.Command {
	var dir, file, mode string
	cmd := &cobra.Command{
		Use:   "upload",
		Short: "Upload a local file",
		Long: `Uploads a local file (POST /v1/filemgr/fileUploadV2). The
file bytes are sent raw with the upload parameters in the ug-param
header, as the web UI does. --mode is overwrite (default), skip, or
keep. With --dry-run the request is previewed without sending it.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := files.ParseUploadMode(mode)
			if err != nil {
				return fmt.Errorf("ugreen: %w", err)
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/filemgr/fileUploadV2", map[string]any{
					"dir": dir, "file": file, "mode": mode,
				})
			}
			data, err := os.ReadFile(file)
			if err != nil {
				return fmt.Errorf("ugreen: read %s: %w", file, err)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			name := filepath.Base(file)
			if err := files.Upload(cmd.Context(), c, dir, name, data, m); err != nil {
				return err
			}
			return a.printResult(filesUploadResult{Dir: dir, Name: name, Size: len(data)})
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "", "destination directory, e.g. /volume1/ugtest16 (required)")
	cmd.Flags().StringVar(&file, "file", "", "local file to upload (required)")
	cmd.Flags().StringVar(&mode, "mode", "overwrite", "conflict mode: overwrite, skip, or keep")
	return cmd
}

// filesDownloadResult is the output of "ugreen files download" with
// --out.
type filesDownloadResult struct {
	Path string `json:"path"`
	Out  string `json:"out"`
	Size int    `json:"size"`
}

func (r filesDownloadResult) String() string {
	return fmt.Sprintf("downloaded %s (%s) to %s", r.Path, formatBytes(int64(r.Size)), r.Out)
}

func newFilesDownloadCmd(a *app) *cobra.Command {
	var path, out string
	cmd := &cobra.Command{
		Use:   "download",
		Short: "Download a file",
		Long: `Downloads a file in three steps (addPathsTask,
getDownloadToken, downloadFile). The final request carries no auth
headers — the download is token-authenticated. --out writes the file
locally; without it the bytes go to stdout.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'files download' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			data, err := files.Download(cmd.Context(), c, path)
			if err != nil {
				return err
			}
			if out == "" {
				if _, err := a.out.Write(data); err != nil {
					return fmt.Errorf("ugreen: write output: %w", err)
				}
				return nil
			}
			if err := os.WriteFile(out, data, 0o644); err != nil {
				return fmt.Errorf("ugreen: write %s: %w", out, err)
			}
			return a.printResult(filesDownloadResult{Path: path, Out: out, Size: len(data)})
		},
	}
	cmd.Flags().StringVar(&path, "path", "", "path to download (required)")
	cmd.Flags().StringVar(&out, "out", "", "local file to write (defaults to stdout)")
	return cmd
}
