package main

// Logs CLI commands (issue #21): query the event or transfer log, list the
// users and modules that appear in it, and export it as CSV or HTML. All
// three are read-only, so --dry-run is rejected like 'auth status'.

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/lareira/ugreen-go/logs"
	"github.com/spf13/cobra"
)

// newLogsCmd builds the logs domain.
func newLogsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Logs: query, filter, and export the Log Center's event and transfer logs",
	}
	cmd.AddCommand(
		newLogsListCmd(a),
		newLogsFiltersCmd(a),
		newLogsExportCmd(a),
	)
	return cmd
}

// logsListResult is the output of "ugreen logs list".
type logsListResult struct {
	Entries []logs.Entry `json:"entries"`
	Total   int          `json:"total"`
	Page    int          `json:"page"`
}

func (r logsListResult) String() string {
	if len(r.Entries) == 0 {
		return "no log entries"
	}
	var b strings.Builder
	for _, e := range r.Entries {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s\n",
			time.Unix(e.CreateTime, 0).Format(time.RFC3339),
			e.Level, e.Module, e.Operator, e.Content)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func newLogsListCmd(a *app) *cobra.Command {
	var (
		page      int
		size      int
		modules   []string
		levels    []string
		operators []string
		keyword   string
		from      int64
		to        int64
		asc       bool
		transfer  bool
	)
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Query log entries",
		Long: `Queries the Log Center (GET /v1/log/query), one page at a time,
newest first by default. Repeated --module, --level, and --operator flags
filter as an OR; the filters combine as an AND. --transfer reads the
transfer log (Samba, FTP, WebDAV, file manager) instead of the event log.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'logs list' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			opts := []logs.QueryOption{
				logs.WithPage(page), logs.WithSize(size),
				logs.WithModules(modules...), logs.WithLevels(levels...),
				logs.WithOperators(operators...), logs.WithKeyword(keyword),
				logs.WithTimeRange(from, to), logs.WithAscending(asc),
				logs.WithTransferLog(transfer),
			}
			p, err := logs.Query(cmd.Context(), c, opts...)
			if err != nil {
				return err
			}
			return a.printResult(logsListResult{Entries: p.Entries(), Total: p.Total, Page: p.CurPage})
		},
	}
	cmd.Flags().IntVar(&page, "page", 1, "page number")
	cmd.Flags().IntVar(&size, "size", 20, "page size")
	cmd.Flags().StringArrayVar(&modules, "module", nil, "filter by module (repeatable)")
	cmd.Flags().StringArrayVar(&levels, "level", nil, "filter by level: info, warning, or critical (repeatable)")
	cmd.Flags().StringArrayVar(&operators, "operator", nil, "filter by account (repeatable)")
	cmd.Flags().StringVar(&keyword, "keyword", "", "free-text search")
	cmd.Flags().Int64Var(&from, "from", 0, "only entries at or after this Unix time")
	cmd.Flags().Int64Var(&to, "to", 0, "only entries at or before this Unix time")
	cmd.Flags().BoolVar(&asc, "asc", false, "oldest first (default newest first)")
	cmd.Flags().BoolVar(&transfer, "transfer", false, "read the transfer log instead of the event log")
	return cmd
}

// logsFiltersResult is the output of "ugreen logs filters".
type logsFiltersResult struct {
	Users   []string `json:"users"`
	Modules []string `json:"modules"`
}

func (r logsFiltersResult) String() string {
	return fmt.Sprintf("users: %s\nmodules: %s",
		strings.Join(r.Users, ", "), strings.Join(r.Modules, ", "))
}

func newLogsFiltersCmd(a *app) *cobra.Command {
	var transfer bool
	cmd := &cobra.Command{
		Use:   "filters",
		Short: "List the users and modules that appear in the log",
		Long: `Lists the users and modules that appear in the Log Center
(GET /v1/log/usersandmodules). The modules are the values for --module;
--transfer reads the transfer log's modules instead of the event log's.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'logs filters' sends no request")
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			um, err := logs.UsersAndModules(cmd.Context(), c, transfer)
			if err != nil {
				return err
			}
			return a.printResult(logsFiltersResult{Users: um.Users, Modules: um.Modules})
		},
	}
	cmd.Flags().BoolVar(&transfer, "transfer", false, "read the transfer log's modules instead of the event log's")
	return cmd
}

// logsExportResult is the output of "ugreen logs export" with --out.
type logsExportResult struct {
	Path   string `json:"path"`
	Format string `json:"format"`
	Size   int    `json:"size"`
}

func (r logsExportResult) String() string {
	return fmt.Sprintf("exported %d bytes to %s", r.Size, r.Path)
}

func newLogsExportCmd(a *app) *cobra.Command {
	var (
		format   string
		out      string
		transfer bool
		from     int64
		to       int64
		lang     string
	)
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export the log as CSV or HTML",
		Long: `Downloads the Log Center's log as a file (GET /v1/log/export):
CSV with a byte order mark by default, or HTML. --out writes the file
locally; without it the bytes go to stdout. The export honours --transfer,
--from, and --to.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if a.dryRun {
				return errors.New("--dry-run applies to mutating commands only; 'logs export' sends no request")
			}
			f, err := logs.ParseExportFormat(format)
			if err != nil {
				return err
			}
			c, _, err := a.clientWithSession()
			if err != nil {
				return err
			}
			data, err := logs.Export(cmd.Context(), c,
				logs.WithExportFormat(f), logs.WithExportTransfer(transfer),
				logs.WithExportTimeRange(from, to), logs.WithExportLang(lang))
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
			return a.printResult(logsExportResult{Path: out, Format: string(f), Size: len(data)})
		},
	}
	cmd.Flags().StringVar(&format, "format", "csv", "export format: csv or html")
	cmd.Flags().StringVar(&out, "out", "", "local file to write (defaults to stdout)")
	cmd.Flags().BoolVar(&transfer, "transfer", false, "export the transfer log instead of the event log")
	cmd.Flags().Int64Var(&from, "from", 0, "only entries at or after this Unix time")
	cmd.Flags().Int64Var(&to, "to", 0, "only entries at or before this Unix time")
	cmd.Flags().StringVar(&lang, "lang", "en-US", "export language")
	return cmd
}
