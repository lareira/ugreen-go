package mockugos

import (
	"bytes"
	"io"
	"net/http"
)

// readAll reads a request body.
func readAll(r *http.Request) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	return io.ReadAll(r.Body)
}

// newBody re-wraps bytes as a request body.
func newBody(b []byte) io.ReadCloser {
	return io.NopCloser(bytes.NewReader(b))
}
