package main

// Logs MCP tools (issue #21): query the event or transfer log, list the
// users and modules that appear in it, and export it as CSV or HTML. The
// tools are named ugreen_logs_<action> and mirror the CLI.

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/lareira/ugreen-go/client"
	"github.com/lareira/ugreen-go/logs"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// addLogsTools registers the Log Center tools on s.
func addLogsTools(s *mcp.Server, u *ugreenServer) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_logs_list",
		Description: "Query the Log Center, one page at a time, newest first by default. Repeated module, level, and operator filters match any value; transfer reads the transfer log instead of the event log.",
	}, u.logsList)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_logs_filters",
		Description: "List the users and modules that appear in the log, for use as list filters. transfer reads the transfer log's modules.",
	}, u.logsFilters)
	mcp.AddTool(s, &mcp.Tool{
		Name:        "ugreen_logs_export",
		Description: "Export the log as CSV (with a byte order mark) or HTML, returned base64-encoded. Honors the transfer flag and time range.",
	}, u.logsExport)
}

// logsListArgs are the arguments of ugreen_logs_list.
type logsListArgs struct {
	Page      int      `json:"page,omitempty" jsonschema:"Page number (default 1)"`
	Size      int      `json:"size,omitempty" jsonschema:"Page size (default 20)"`
	Modules   []string `json:"modules,omitempty" jsonschema:"Filter by module; several match as an OR"`
	Levels    []string `json:"levels,omitempty" jsonschema:"Filter by level: info, warning, or critical"`
	Operators []string `json:"operators,omitempty" jsonschema:"Filter by account"`
	Keyword   string   `json:"keyword,omitempty" jsonschema:"Free-text search"`
	FromTime  int64    `json:"fromTime,omitempty" jsonschema:"Only entries at or after this Unix time"`
	ToTime    int64    `json:"toTime,omitempty" jsonschema:"Only entries at or before this Unix time"`
	Ascending bool     `json:"ascending,omitempty" jsonschema:"Oldest first instead of newest first"`
	Transfer  bool     `json:"transfer,omitempty" jsonschema:"Read the transfer log instead of the event log"`
}

// logsList queries the log and returns the page as JSON.
func (u *ugreenServer) logsList(ctx context.Context, _ *mcp.CallToolRequest, args logsListArgs) (*mcp.CallToolResult, any, error) {
	p, err := logs.Query(ctx, u.c,
		logs.WithPage(args.Page), logs.WithSize(args.Size),
		logs.WithModules(args.Modules...), logs.WithLevels(args.Levels...),
		logs.WithOperators(args.Operators...), logs.WithKeyword(args.Keyword),
		logs.WithTimeRange(args.FromTime, args.ToTime), logs.WithAscending(args.Ascending),
		logs.WithTransferLog(args.Transfer))
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"entries": p.Entries(),
		"total":   p.Total,
		"page":    p.CurPage,
	}), nil, nil
}

// logsFiltersArgs are the arguments of ugreen_logs_filters.
type logsFiltersArgs struct {
	Transfer bool `json:"transfer,omitempty" jsonschema:"Read the transfer log's modules instead of the event log's"`
}

// logsFilters lists the users and modules that appear in the log.
func (u *ugreenServer) logsFilters(ctx context.Context, _ *mcp.CallToolRequest, args logsFiltersArgs) (*mcp.CallToolResult, any, error) {
	um, err := logs.UsersAndModules(ctx, u.c, args.Transfer)
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{"users": um.Users, "modules": um.Modules}), nil, nil
}

// logsExportArgs are the arguments of ugreen_logs_export.
type logsExportArgs struct {
	Format   string `json:"format,omitempty" jsonschema:"Export format: csv (default) or html"`
	Transfer bool   `json:"transfer,omitempty" jsonschema:"Export the transfer log instead of the event log"`
	FromTime int64  `json:"fromTime,omitempty" jsonschema:"Only entries at or after this Unix time"`
	ToTime   int64  `json:"toTime,omitempty" jsonschema:"Only entries at or before this Unix time"`
	Lang     string `json:"lang,omitempty" jsonschema:"Export language (default en-US)"`
}

// logsExport downloads the log and returns the file base64-encoded.
func (u *ugreenServer) logsExport(ctx context.Context, _ *mcp.CallToolRequest, args logsExportArgs) (*mcp.CallToolResult, any, error) {
	format, err := logs.ParseExportFormat(args.Format)
	if err != nil {
		return nil, nil, err
	}
	data, err := logs.Export(ctx, u.c,
		logs.WithExportFormat(format), logs.WithExportTransfer(args.Transfer),
		logs.WithExportTimeRange(args.FromTime, args.ToTime), logs.WithExportLang(args.Lang))
	if err != nil {
		return nil, nil, errors.New(client.ErrorString(err))
	}
	return jsonResult(map[string]any{
		"format": string(format),
		"size":   len(data),
		"data":   base64.StdEncoding.EncodeToString(data),
	}), nil, nil
}
