package main

// Download-center CLI commands (issue #23): list running and finished
// downloads, show the target directory and rates, queue a URL, and remove a
// task. list and status are read-only, so --dry-run is rejected; add and
// remove are mutating and preview their request. add is asynchronous: the CLI
// blocks on the returned task handle via Wait.

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/downloads"
	"github.com/spf13/cobra"
)

// newDownloadsCmd builds the download-center domain.
func newDownloadsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "downloads",
		Short: "Download center: list, status, add, and remove downloads",
	}
	cmd.AddCommand(
		newDownloadsListCmd(a),
		newDownloadsStatusCmd(a),
		newDownloadsAddCmd(a),
		newDownloadsRemoveCmd(a),
	)
	return cmd
}

// downloadsListResult is the output of "ugreen downloads list".
type downloadsListResult struct {
	Tasks []downloads.Task `json:"tasks"`
}

func (r downloadsListResult) String() string {
	if len(r.Tasks) == 0 {
		return "no downloads"
	}
	var b strings.Builder
	for _, t := range r.Tasks {
		fmt.Fprintf(&b, "%d\t%s\t%s\t%s\t%s\t%s\n",
			t.ID, downloadState(t), downloadProgress(t), t.DownloadFileName, t.SaveDir, t.DownloadURL)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// downloadState renders one task's state in the web UI's terms.
func downloadState(t downloads.Task) string {
	switch {
	case t.Failed():
		return fmt.Sprintf("failed (%d)", t.ErrorCode)
	case t.Done():
		return "done"
	default:
		return "running"
	}
}

// downloadProgress renders a task's progress: its percentage, or "waiting"
// while UGOS has not reported a size yet.
func downloadProgress(t downloads.Task) string {
	if t.Failed() || t.Done() {
		return "-"
	}
	if t.TotalSize == 0 && t.Plan == 0 {
		return "waiting"
	}
	return fmt.Sprintf("%d%%", t.Percent())
}

func newDownloadsListCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List running and finished downloads",
		Long: `Lists the download center's tasks: the running ones (GET
/v1/downloadCenter/download/getListV3) followed by the finished ones (GET
/v1/downloadCenter/complete/getListV2).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'downloads list' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			tasks, err := downloads.All(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(downloadsListResult{Tasks: tasks})
		},
	}
}

// downloadsStatusResult is the output of "ugreen downloads status".
type downloadsStatusResult struct {
	Path  downloads.Path  `json:"path"`
	Speed downloads.Speed `json:"speed"`
}

func (r downloadsStatusResult) String() string {
	var b strings.Builder
	validity := ""
	if !r.Path.PathIsValidity {
		validity = " (missing)"
	}
	fmt.Fprintf(&b, "target: %s (%s)%s\n", r.Path.Path, r.Path.PathDisplay, validity)
	fmt.Fprintf(&b, "free: %s\n", formatBytes(r.Path.AvailableSize))
	fmt.Fprintf(&b, "tasks: %d running, %d finished\n", r.Speed.DownloadingNum, r.Speed.CompletedNum)
	fmt.Fprintf(&b, "rate: %s/s down, %s/s up\n", formatBytes(r.Speed.DownloadSpeed), formatBytes(r.Speed.UploadSpeed))
	return strings.TrimSuffix(b.String(), "\n")
}

func newDownloadsStatusCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the target directory, free space, and transfer rates",
		Long: `Reports the download center's configured target directory and free
space (GET /v1/downloadCenter/download/getPath), and the current aggregate
rates and task counts (GET /v1/downloadCenter/download/globalSpeed).`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'downloads status' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			state, err := downloads.Status(cmd.Context(), c)
			if err != nil {
				return err
			}
			return a.printResult(downloadsStatusResult{Path: state.Path, Speed: state.Speed})
		},
	}
}

// downloadsAddResult is the output of "ugreen downloads add".
type downloadsAddResult struct {
	URL      string `json:"url"`
	SaveDir  string `json:"save_dir"`
	TaskID   string `json:"task_id"`
	Finished bool   `json:"finished"`
}

func (r downloadsAddResult) String() string {
	return fmt.Sprintf("downloaded %s to %s", r.URL, r.SaveDir)
}

// downloadsAddPreview is the previewed add request: the download endpoint
// takes multipart/form-data, shown here as its fields.
func downloadsAddPreview(downloadURL, saveDir string) map[string]any {
	return map[string]any{
		"is_batch": "false", "save_dir": saveDir, "download_url": downloadURL,
	}
}

func newDownloadsAddCmd(a *app) *cobra.Command {
	var saveDir string
	cmd := &cobra.Command{
		Use:   "add <url>",
		Short: "Queue a URL for the NAS to fetch",
		Long: `Queues a URL for the NAS to download (POST
/v1/downloadCenter/download/add, multipart/form-data). The operation is
asynchronous: the CLI waits for the task to finish by polling the download
listings. --dir sets the target directory; without it the download center's
configured path is used. With --dry-run the request is previewed without
sending it (the target directory is still resolved when --dir is omitted).`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			downloadURL := strings.TrimSpace(args[0])
			if downloadURL == "" {
				return errors.New("url is required")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			dir := strings.TrimSpace(saveDir)
			if dir == "" {
				target, err := downloads.Target(cmd.Context(), c)
				if err != nil {
					return err
				}
				dir = target.Path
			}
			if a.dryRun {
				return a.previewRequest(http.MethodPost, "/v1/downloadCenter/download/add",
					downloadsAddPreview(downloadURL, dir))
			}
			task, err := downloads.Add(cmd.Context(), c, downloadURL, dir)
			if err != nil {
				return err
			}
			if _, err := task.Wait(cmd.Context()); err != nil {
				return err
			}
			return a.printResult(downloadsAddResult{
				URL: downloadURL, SaveDir: dir, TaskID: task.ID(), Finished: true,
			})
		},
	}
	cmd.Flags().StringVar(&saveDir, "dir", "", "target directory (defaults to the download center's configured path)")
	return cmd
}

// downloadsRemoveResult is the output of "ugreen downloads remove".
type downloadsRemoveResult struct {
	ID      int  `json:"id"`
	Deleted bool `json:"deleted"`
}

func (r downloadsRemoveResult) String() string {
	return fmt.Sprintf("removed download %d", r.ID)
}

func newDownloadsRemoveCmd(a *app) *cobra.Command {
	var deleteFile bool
	var running bool
	cmd := &cobra.Command{
		Use:   "remove <id>",
		Short: "Remove a download task",
		Long: `Removes a download task (DELETE
/v1/downloadCenter/download/deleteTask). The id is the numeric id from
"downloads list", not the task_id string, which the endpoint rejects.
--delete-file also removes what the task already fetched; --running marks
the task as still in flight rather than finished.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			id, err := strconv.Atoi(args[0])
			if err != nil || id <= 0 {
				return fmt.Errorf("invalid download id %q: must be a positive integer", args[0])
			}
			query := url.Values{
				"ids":         {strconv.Itoa(id)},
				"delete_file": {strconv.FormatBool(deleteFile)},
				"is_download": {strconv.FormatBool(running)},
			}
			if a.dryRun {
				return a.previewRequest(http.MethodDelete,
					"/v1/downloadCenter/download/deleteTask?"+query.Encode(), nil)
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			if err := downloads.Remove(cmd.Context(), c, id, deleteFile, running); err != nil {
				return err
			}
			return a.printResult(downloadsRemoveResult{ID: id, Deleted: true})
		},
	}
	cmd.Flags().BoolVar(&deleteFile, "delete-file", false, "also delete the downloaded file")
	cmd.Flags().BoolVar(&running, "running", false, "mark the task as still in flight rather than finished")
	return cmd
}
