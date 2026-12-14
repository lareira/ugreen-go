// Package logs is the resource package for the logs domain of the UGOS
// Pro API: the Log Center's event and transfer logs — querying them with
// filters and pagination, listing the users and modules that appear in
// them, and exporting them as CSV or HTML. See doc.go for the domain
// overview and docs/api.md for the endpoint inventory.
package logs

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/lareira/ugreen-go/client"
)

// Log levels, as UGOS reports them in an entry's level field and accepts
// in the query's level filter.
const (
	LevelInfo     = "info"
	LevelWarning  = "warning"
	LevelCritical = "critical"
)

// Entry is one log entry, the shape of an entry of GET /v1/log/query,
// captured from the Log Center (UGOS Pro 1.17.0.0095). CreateTime is Unix
// seconds; LogID is the stable identifier.
type Entry struct {
	Content    string `json:"content"`
	Level      string `json:"level"`
	Module     string `json:"module"`
	Operator   string `json:"operator"`
	CreateTime int64  `json:"create_time"`
	LogID      string `json:"log_id"`
}

// Page is one page of log entries, the shape of GET /v1/log/query. LogList
// is null when no entry matches the filter, as the NAS answers; Total is
// the number of matching entries across all pages. CurPage is the page the
// response covers.
type Page struct {
	LogList []Entry `json:"log_list"`
	Total   int     `json:"total"`
	CurPage int     `json:"cur_page"`
}

// Entries returns the page's entries, treating a null log_list as empty.
func (p Page) Entries() []Entry {
	return p.LogList
}

// UsersModules is the users and modules that appear in a log, the shape of
// GET /v1/log/usersandmodules. Modules are the filter values to pass as a
// query's module parameter.
type UsersModules struct {
	Users   []string `json:"users"`
	Modules []string `json:"modules"`
}

// QueryOptions configures Query. The zero value is the first page (20
// entries, newest first) of the event log.
type QueryOptions struct {
	Page      int
	Size      int
	Modules   []string // module filter; repeated on the wire
	Levels    []string // level filter; repeated on the wire
	Operators []string // operator filter; repeated on the wire
	Keyword   string   // free-text search
	FromTime  int64    // only entries at or after this Unix time
	ToTime    int64    // only entries at or before this Unix time
	Ascending bool     // oldest first (order=up); default newest first
	Transfer  bool     // query the transfer log (log_type=1)
}

// QueryOption sets a QueryOptions field.
type QueryOption func(*QueryOptions)

// WithPage sets the page number (default 1).
func WithPage(n int) QueryOption { return func(o *QueryOptions) { o.Page = n } }

// WithSize sets the page size (default 20). The wire parameter is size;
// UGOS silently ignores limit, page_size, and pageSize.
func WithSize(n int) QueryOption { return func(o *QueryOptions) { o.Size = n } }

// WithModules limits the query to the given modules. The values are
// repeated on the wire, so several modules filter as an OR.
func WithModules(modules ...string) QueryOption {
	return func(o *QueryOptions) { o.Modules = append([]string(nil), modules...) }
}

// WithLevels limits the query to the given levels (LevelInfo,
// LevelWarning, LevelCritical). The values are repeated on the wire.
func WithLevels(levels ...string) QueryOption {
	return func(o *QueryOptions) { o.Levels = append([]string(nil), levels...) }
}

// WithOperators limits the query to entries triggered by the given
// accounts. The values are repeated on the wire.
func WithOperators(operators ...string) QueryOption {
	return func(o *QueryOptions) { o.Operators = append([]string(nil), operators...) }
}

// WithKeyword sets the free-text search. UGOS accepts logical statements
// with parentheses; the grammar is not documented.
func WithKeyword(keyword string) QueryOption {
	return func(o *QueryOptions) { o.Keyword = keyword }
}

// WithTimeRange limits the query to entries in [from, to], in Unix
// seconds. A zero bound is omitted.
func WithTimeRange(from, to int64) QueryOption {
	return func(o *QueryOptions) {
		o.FromTime = from
		o.ToTime = to
	}
}

// WithAscending orders the entries oldest first (order=up). The default is
// newest first (order=down).
func WithAscending(v bool) QueryOption {
	return func(o *QueryOptions) { o.Ascending = v }
}

// WithTransferLog queries the transfer log (Samba, FTP, WebDAV, and file
// manager operations) instead of the event log (log_type=1).
func WithTransferLog(v bool) QueryOption {
	return func(o *QueryOptions) { o.Transfer = v }
}

// Query fetches a page of log entries (GET /v1/log/query). By default it
// returns the first page of the event log, newest first. Filters combine
// as AND across dimensions and OR within a dimension (repeated module,
// level, and operator parameters).
func Query(ctx context.Context, c *client.Client, opts ...QueryOption) (*Page, error) {
	o := QueryOptions{Page: 1, Size: 20}
	for _, opt := range opts {
		opt(&o)
	}
	if o.Page <= 0 {
		o.Page = 1
	}
	if o.Size <= 0 {
		o.Size = 20
	}
	q := url.Values{
		"page":       {strconv.Itoa(o.Page)},
		"size":       {strconv.Itoa(o.Size)},
		"visualizer": {"false"},
		"order":      {"down"},
	}
	if o.Ascending {
		q.Set("order", "up")
	}
	addRepeated(q, "module", o.Modules)
	addRepeated(q, "level", o.Levels)
	addRepeated(q, "operator", o.Operators)
	if o.Keyword != "" {
		q.Set("keyword", o.Keyword)
	}
	setTimeRange(q, o.FromTime, o.ToTime)
	if o.Transfer {
		q.Set("log_type", "1")
	}
	var out Page
	if err := c.Get(ctx, "/v1/log/query", q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// setTimeRange adds the non-zero from_time / to_time query parameters, in
// Unix seconds.
func setTimeRange(q url.Values, from, to int64) {
	if from > 0 {
		q.Set("from_time", strconv.FormatInt(from, 10))
	}
	if to > 0 {
		q.Set("to_time", strconv.FormatInt(to, 10))
	}
}

// addRepeated adds the non-empty values under key, repeated so the NAS
// filters several values as an OR.
func addRepeated(q url.Values, key string, values []string) {
	for _, v := range values {
		if v != "" {
			q.Add(key, v)
		}
	}
}

// UsersAndModules lists the users and modules that appear in the event log
// (GET /v1/log/usersandmodules), or in the transfer log when transfer is
// true. The modules are the values to pass to WithModules.
func UsersAndModules(ctx context.Context, c *client.Client, transfer bool) (*UsersModules, error) {
	logType := "0"
	if transfer {
		logType = "1"
	}
	q := url.Values{
		"visualizer": {"false"},
		"log_type":   {logType},
	}
	var out UsersModules
	if err := c.Get(ctx, "/v1/log/usersandmodules", q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ExportFormat is the export file type accepted by the Log Center.
type ExportFormat string

const (
	ExportCSV  ExportFormat = "csv"
	ExportHTML ExportFormat = "html"
)

// ParseExportFormat parses an export format name: csv or html.
func ParseExportFormat(s string) (ExportFormat, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "csv", "":
		return ExportCSV, nil
	case "html":
		return ExportHTML, nil
	default:
		return "", fmt.Errorf("logs: unknown export format %q (use csv or html)", s)
	}
}

// ExportOptions configures Export. The zero value exports the event log as
// CSV in en-US.
type ExportOptions struct {
	Format   ExportFormat
	Transfer bool
	FromTime int64 // only entries at or after this Unix time
	ToTime   int64 // only entries at or before this Unix time
	Lang     string
}

// ExportOption sets an ExportOptions field.
type ExportOption func(*ExportOptions)

// WithExportFormat sets the file type (CSV by default).
func WithExportFormat(f ExportFormat) ExportOption {
	return func(o *ExportOptions) { o.Format = f }
}

// WithExportTransfer exports the transfer log instead of the event log
// (log_type=1).
func WithExportTransfer(v bool) ExportOption {
	return func(o *ExportOptions) { o.Transfer = v }
}

// WithExportTimeRange limits the export to entries in [from, to], in Unix
// seconds. A zero bound is omitted.
func WithExportTimeRange(from, to int64) ExportOption {
	return func(o *ExportOptions) {
		o.FromTime = from
		o.ToTime = to
	}
}

// WithExportLang sets the export's language (default en-US).
func WithExportLang(lang string) ExportOption {
	return func(o *ExportOptions) { o.Lang = lang }
}

// Export downloads the log as a CSV (with a byte order mark) or HTML file
// (GET /v1/log/export). The file is returned as bytes; callers write it to
// disk or stream it. The export carries the same time-range and transfer
// filters as a query.
func Export(ctx context.Context, c *client.Client, opts ...ExportOption) ([]byte, error) {
	o := ExportOptions{Format: ExportCSV, Lang: "en-US"}
	for _, opt := range opts {
		opt(&o)
	}
	if o.Format == "" {
		o.Format = ExportCSV
	}
	if o.Format != ExportCSV && o.Format != ExportHTML {
		return nil, fmt.Errorf("logs: unknown export format %q (use csv or html)", o.Format)
	}
	if o.Lang == "" {
		o.Lang = "en-US"
	}
	q := url.Values{
		"visualizer":  {"false"},
		"export_type": {string(o.Format)},
		"lang":        {o.Lang},
	}
	if o.Transfer {
		q.Set("log_type", "1")
	}
	setTimeRange(q, o.FromTime, o.ToTime)
	return c.GetRawWithSession(ctx, "/v1/log/export", q)
}
