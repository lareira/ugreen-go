package client

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
)

// Page is one page of a paginated response: {list, total}. The shape is the
// mock's contract, provisional until the real shape is captured and verified
// (S1+).
type Page[T any] struct {
	List  []T `json:"list"`
	Total int `json:"total"`
}

// Paginate fetches every page of a paginated endpoint, calling fn for each
// page in order. Pages are requested with page = 1, 2, ... and the given
// page_size until the server reports no more items: a page shorter than
// page_size, or total exhausted when the server reports a total.
//
// A server that omits total (0) is handled by the short-page rule, so
// iteration never truncates early; a server that always returns full pages
// without a total would loop, but no known endpoint behaves that way.
func Paginate[T any](ctx context.Context, c *Client, path string, pageSize int, fn func(Page[T]) error) error {
	if pageSize <= 0 {
		return fmt.Errorf("client: pageSize must be positive, got %d", pageSize)
	}
	for page := 1; ; page++ {
		var p Page[T]
		if err := c.Get(ctx, path, url.Values{
			"page":      {strconv.Itoa(page)},
			"page_size": {strconv.Itoa(pageSize)},
		}, &p); err != nil {
			return err
		}
		if err := fn(p); err != nil {
			return err
		}
		if len(p.List) < pageSize || (p.Total > 0 && page*pageSize >= p.Total) {
			return nil
		}
	}
}
