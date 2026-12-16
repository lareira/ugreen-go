package main

// Download-center MCP tools (issue #23): list running and finished downloads,
// report the target directory and rates, queue a URL, and remove a task. The
// tools are named ugreen_downloads_<action> and mirror the CLI. add is
// asynchronous: the tool blocks on the task handle via Wait.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/downloads"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// addDownloadTools registers the download-center tools on s.
func addDownloadTools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_downloads_list",
		Description: "List the download center's tasks: the running ones followed by the finished ones, with id, file name, URL, save directory, size, plan, and numeric task_status.",
	}, u.downloadsList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_downloads_status",
		Description: "Report the download center's configured target directory and free space, plus the aggregate transfer rates and running/finished task counts.",
	}, u.downloadsStatus)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_downloads_add",
		Description: "Queue a URL for the NAS to download. The operation is asynchronous and the tool waits for the task to finish. save_dir defaults to the download center's configured path.",
	}, u.downloadsAdd)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_downloads_remove",
		Description: "Remove a download task by its numeric id (not the task_id string). delete_file also removes the fetched file; running marks the task as still in flight rather than finished.",
	}, u.downloadsRemove)
}

// downloadsList reports every running and finished download task.
func (u *ugreenServer) downloadsList(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	tasks, err := downloads.All(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"tasks": tasks}), nil, nil
}

// downloadsStatus reports the target directory and aggregate rates.
func (u *ugreenServer) downloadsStatus(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
	state, err := downloads.Status(ctx, u.c)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"path": state.Path, "speed": state.Speed}), nil, nil
}

// downloadsAddArgs are the arguments of ugreen_downloads_add.
type downloadsAddArgs struct {
	URL     string `json:"url" jsonschema:"URL for the NAS to download"`
	SaveDir string `json:"save_dir,omitempty" jsonschema:"Target directory (defaults to the download center's configured path)"`
}

// downloadsAdd queues a URL and blocks until the task finishes.
func (u *ugreenServer) downloadsAdd(ctx context.Context, _ *mcp.CallToolRequest, args downloadsAddArgs) (*mcp.CallToolResult, any, error) {
	downloadURL := strings.TrimSpace(args.URL)
	if downloadURL == "" {
		return nil, nil, errors.New("url must not be empty")
	}
	saveDir := strings.TrimSpace(args.SaveDir)
	if saveDir == "" {
		target, err := downloads.Target(ctx, u.c)
		if err != nil {
			return nil, nil, errors.New(client.ErrorString(err))
		}
		saveDir = target.Path
	}
	task, err := downloads.Add(ctx, u.c, downloadURL, saveDir)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	if _, err := task.Wait(ctx); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"finished": true, "url": downloadURL, "save_dir": saveDir, "task_id": task.ID(),
	}), nil, nil
}

// downloadsRemoveArgs are the arguments of ugreen_downloads_remove.
type downloadsRemoveArgs struct {
	ID         int  `json:"id" jsonschema:"Numeric download id from ugreen_downloads_list"`
	DeleteFile bool `json:"delete_file,omitempty" jsonschema:"Also delete the downloaded file"`
	Running    bool `json:"running,omitempty" jsonschema:"Mark the task as still in flight rather than finished"`
}

// downloadsRemove deletes a download task.
func (u *ugreenServer) downloadsRemove(ctx context.Context, _ *mcp.CallToolRequest, args downloadsRemoveArgs) (*mcp.CallToolResult, any, error) {
	if args.ID <= 0 {
		return nil, nil, fmt.Errorf("download id must be a positive integer")
	}
	if err := downloads.Remove(ctx, u.c, args.ID, args.DeleteFile, args.Running); err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"removed": true, "id": args.ID}), nil, nil
}
