package mockugos

// Log Center endpoints of the mock (issue #21), mirroring the shapes
// documented from the Log Center (UGOS Pro 1.17.0.0095): the event and
// transfer log query, the users-and-modules filter metadata, and the
// CSV/HTML export.
//
// The query takes page and size (not page_size), repeated module / level /
// operator filters, keyword, from_time / to_time in Unix seconds, order
// (up/down), visualizer, and log_type (1 = transfer log). The export
// answers the file itself, not the response envelope.

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// defaultEventLogs returns the mock's event log entries, in the captured
// shape. They cover several modules, levels, operators, and times so the
// filter tests have something to distinguish.
func defaultEventLogs() []map[string]any {
	return []map[string]any{
		logEntry("log-1", "User admin logged in", "info", "login", "admin", 1700000000),
		logEntry("log-2", "Volume 1 created", "info", "storage_manager", "admin", 1700000100),
		logEntry("log-3", "App update failed", "warning", "app_center", "system", 1700000200),
		logEntry("log-4", "Snapshot replication error", "critical", "snapshot", "admin", 1700000300),
		logEntry("log-5", "File deleted by user", "info", "file_manager", "agent", 1700000400),
	}
}

// defaultTransferLogs returns the mock's transfer log entries.
func defaultTransferLogs() []map[string]any {
	return []map[string]any{
		logEntry("log-t1", "Samba read /share/a.txt", "info", "samba", "admin", 1700000500),
	}
}

// logEntry builds one log entry in the documented shape.
func logEntry(logID, content, level, module, operator string, createTime int64) map[string]any {
	return map[string]any{
		"content":     content,
		"level":       level,
		"module":      module,
		"operator":    operator,
		"create_time": createTime,
		"log_id":      logID,
	}
}

// SetLogQueryError makes /v1/log/query fail with the given UGOS error code
// and message. Pass code 0 to restore success.
func (s *Server) SetLogQueryError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logQueryErrCode = code
	s.logQueryErrMsg = msg
}

// SetLogFiltersError makes /v1/log/usersandmodules fail with the given UGOS
// error code and message. Pass code 0 to restore success.
func (s *Server) SetLogFiltersError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logFiltersErrCode = code
	s.logFiltersErrMsg = msg
}

// SetLogExportError makes /v1/log/export fail with the given UGOS error
// code and message. Pass code 0 to restore success.
func (s *Server) SetLogExportError(code int, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logExportErrCode = code
	s.logExportErrMsg = msg
}

// LogQueryCount returns how many /v1/log/query requests the mock served.
func (s *Server) LogQueryCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logQueryCount
}

// LastLogQuery returns the query parameters of the last /v1/log/query
// request.
func (s *Server) LastLogQuery() url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logLastQuery.Clone()
}

// LogFiltersCount returns how many /v1/log/usersandmodules requests the
// mock served.
func (s *Server) LogFiltersCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logFiltersCount
}

// LastLogFiltersQuery returns the query parameters of the last
// /v1/log/usersandmodules request.
func (s *Server) LastLogFiltersQuery() url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logFiltersLastQuery.Clone()
}

// LogExportCount returns how many /v1/log/export requests the mock served.
func (s *Server) LogExportCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logExportCount
}

// LastLogExportQuery returns the query parameters of the last
// /v1/log/export request.
func (s *Server) LastLogExportQuery() url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logExportLastQuery.Clone()
}

// handleLogQuery serves GET /v1/log/query: the event or transfer log,
// filtered, sorted, and paginated. SetLogQueryError makes it fail with a
// UGOS error envelope.
func (s *Server) handleLogQuery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	s.mu.Lock()
	s.logQueryCount++
	s.logLastQuery = q.Clone()
	code, msg := s.logQueryErrCode, s.logQueryErrMsg
	entries := s.eventLogs
	if isTransferLog(q) {
		entries = s.transferLogs
	}
	entries = cloneSlice(entries)
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}

	entries = filterLogEntries(entries, q)
	sortLogEntries(entries, q.Get("order") == "up")

	page := atoiDefault(q.Get("page"), 1)
	if page <= 0 {
		page = 1
	}
	size := atoiDefault(q.Get("size"), 20)
	if size <= 0 {
		size = 20
	}
	total := len(entries)
	start := (page - 1) * size
	if start < 0 || start > total {
		start = total
	}
	end := start + size
	if end < start || end > total {
		end = total
	}
	var result []map[string]any
	if start < total {
		result = entries[start:end]
	}
	writeEnvelope(w, 200, "success", map[string]any{
		"log_list": result,
		"total":    total,
		"cur_page": page,
	}, s.elapsed())
}

// isTransferLog reports whether the query selects the transfer log
// (log_type=1). Absent or 0 selects the event log.
func isTransferLog(q url.Values) bool {
	return q.Get("log_type") == "1"
}

// filterLogEntries applies the query's module, level, operator, keyword,
// and time filters. Repeated module / level / operator parameters match as
// an OR, as the web UI sends them.
func filterLogEntries(entries []map[string]any, q url.Values) []map[string]any {
	modules := q["module"]
	levels := q["level"]
	operators := q["operator"]
	keyword := strings.ToLower(q.Get("keyword"))
	from, hasFrom := parseLogTime(q.Get("from_time"))
	to, hasTo := parseLogTime(q.Get("to_time"))
	out := entries[:0]
	for _, e := range entries {
		if !matchesLogFilter(modules, logString(e, "module")) {
			continue
		}
		if !matchesLogFilter(levels, logString(e, "level")) {
			continue
		}
		if !matchesLogFilter(operators, logString(e, "operator")) {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(logString(e, "content")), keyword) {
			continue
		}
		t := logInt64(e, "create_time")
		if hasFrom && t < from {
			continue
		}
		if hasTo && t > to {
			continue
		}
		out = append(out, e)
	}
	return out
}

// matchesLogFilter reports whether value matches an empty filter list or one
// of its values.
func matchesLogFilter(filter []string, value string) bool {
	if len(filter) == 0 {
		return true
	}
	for _, v := range filter {
		if v == value {
			return true
		}
	}
	return false
}

// sortLogEntries sorts by create_time, newest first unless ascending is
// set. Ties break on log_id so the order is deterministic.
func sortLogEntries(entries []map[string]any, ascending bool) {
	sort.SliceStable(entries, func(i, j int) bool {
		ti, tj := logInt64(entries[i], "create_time"), logInt64(entries[j], "create_time")
		if ti == tj {
			li, lj := logString(entries[i], "log_id"), logString(entries[j], "log_id")
			if ascending {
				return li < lj
			}
			return li > lj
		}
		if ascending {
			return ti < tj
		}
		return ti > tj
	})
}

// parseLogTime parses a Unix-seconds query value. An empty or invalid value
// is reported as absent.
func parseLogTime(v string) (int64, bool) {
	if v == "" {
		return 0, false
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

// atoiDefault parses v, returning def when v is empty or invalid.
func atoiDefault(v string, def int) int {
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// logString reads a string field from a log entry.
func logString(e map[string]any, key string) string {
	v, _ := e[key].(string)
	return v
}

// logInt64 reads an integer field from a log entry.
func logInt64(e map[string]any, key string) int64 {
	switch v := e[key].(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	default:
		return 0
	}
}

// handleLogUsersAndModules serves GET /v1/log/usersandmodules: the users
// and modules that appear in the event log, or in the transfer log when
// log_type=1.
func (s *Server) handleLogUsersAndModules(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	s.mu.Lock()
	s.logFiltersCount++
	s.logFiltersLastQuery = q.Clone()
	code, msg := s.logFiltersErrCode, s.logFiltersErrMsg
	users := append([]string(nil), s.logUsers...)
	modules := append([]string(nil), s.logModules...)
	if isTransferLog(q) {
		modules = append([]string(nil), s.logTransferModules...)
	}
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}
	writeEnvelope(w, 200, "success", map[string]any{
		"users":   users,
		"modules": modules,
	}, s.elapsed())
}

// handleLogExport serves GET /v1/log/export: the log as a CSV file with a
// byte order mark, or as an HTML table. The response is the file itself,
// not the envelope. SetLogExportError makes it fail with a UGOS error
// envelope.
func (s *Server) handleLogExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	s.mu.Lock()
	s.logExportCount++
	s.logExportLastQuery = q.Clone()
	code, msg := s.logExportErrCode, s.logExportErrMsg
	entries := s.eventLogs
	if isTransferLog(q) {
		entries = s.transferLogs
	}
	entries = cloneSlice(entries)
	s.mu.Unlock()
	if s.failIfSet(w, code, msg) {
		return
	}

	// The export takes the same filters as the query; the SDK sends the
	// time range, and honouring any other filter here keeps the mock
	// faithful to the endpoint.
	filtered := filterLogEntries(entries, q)
	sortLogEntries(filtered, true)

	if q.Get("export_type") == "html" {
		s.writeLogHTML(w, filtered)
		return
	}
	s.writeLogCSV(w, filtered)
}

// writeLogCSV writes the filtered entries as a CSV file with a UTF-8 byte
// order mark, as the NAS does.
func (s *Server) writeLogCSV(w http.ResponseWriter, entries []map[string]any) {
	var buf bytes.Buffer
	buf.WriteString("\xef\xbb\xbf")
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"Time", "Level", "Module", "Operator", "Content"})
	for _, e := range entries {
		_ = cw.Write([]string{
			time.Unix(logInt64(e, "create_time"), 0).UTC().Format(time.RFC3339),
			logString(e, "level"),
			logString(e, "module"),
			logString(e, "operator"),
			logString(e, "content"),
		})
	}
	cw.Flush()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// writeLogHTML writes the filtered entries as a minimal HTML table.
func (s *Server) writeLogHTML(w http.ResponseWriter, entries []map[string]any) {
	var b strings.Builder
	b.WriteString("<!doctype html><html><body><table>")
	b.WriteString("<tr><th>Time</th><th>Level</th><th>Module</th><th>Operator</th><th>Content</th></tr>")
	for _, e := range entries {
		fmt.Fprintf(&b, "<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>",
			html.EscapeString(time.Unix(logInt64(e, "create_time"), 0).UTC().Format(time.RFC3339)),
			html.EscapeString(logString(e, "level")),
			html.EscapeString(logString(e, "module")),
			html.EscapeString(logString(e, "operator")),
			html.EscapeString(logString(e, "content")),
		)
	}
	b.WriteString("</table></body></html>")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}
