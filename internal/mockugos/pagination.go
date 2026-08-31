package mockugos

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

// SetPaginatedData serves items at path with page / page_size slicing. The
// response data is {"list": [...], "total": N}; out-of-range pages return an
// empty list with the total unchanged.
func (s *Server) SetPaginatedData(path string, items []any) {
	s.setDataset(s.datasets, path, items)
}

// SetPublicPaginatedData serves items at path with page / page_size slicing,
// skipping auth validation (see HandlePublic).
func (s *Server) SetPublicPaginatedData(path string, items []any) {
	s.setDataset(s.publicDatasets, path, items)
}

// setDataset stores items for a paginated dataset in the given map.
func (s *Server) setDataset(dst map[string][]json.RawMessage, path string, items []any) {
	raw := make([]json.RawMessage, len(items))
	for i, item := range items {
		b, err := json.Marshal(item)
		if err != nil {
			s.t.Fatalf("mockugos: marshal paginated item: %v", err)
		}
		raw[i] = b
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dst[strings.TrimPrefix(path, "/")] = raw
}

// handlePaginated serves a paginated dataset. Defaults: page 1, page_size 20.
func (s *Server) handlePaginated(w http.ResponseWriter, r *http.Request, path string) {
	if r.Method != http.MethodGet {
		s.Error(w, codeMethodNotAllowed, "method not allowed")
		return
	}
	page, pageSize := parsePagination(r)
	s.mu.Lock()
	items := s.datasets[path]
	if items == nil {
		items = s.publicDatasets[path]
	}
	s.mu.Unlock()
	total := len(items)
	// Guard against int overflow: (page-1)*pageSize and start+pageSize can
	// wrap negative for extreme query values, which would panic on slicing.
	// Such pages are just out-of-range → empty list, total unchanged.
	start := (page - 1) * pageSize
	if start < 0 || start > total {
		start = total
	}
	end := start + pageSize
	if end < start || end > total {
		end = total
	}
	writeEnvelope(w, 200, "success", map[string]any{
		"list":  items[start:end],
		"total": total,
	}, s.elapsed())
}

// parsePagination reads the page / page_size query params, defaulting to
// page 1 and page_size 20. Invalid values fall back to the defaults.
func parsePagination(r *http.Request) (page, pageSize int) {
	page, pageSize = 1, 20
	if v := r.URL.Query().Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			page = n
		}
	}
	if v := r.URL.Query().Get("page_size"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			pageSize = n
		}
	}
	return page, pageSize
}
