package client

import (
	"context"
	"net/http"
)

// Heartbeat probes the NAS with GET /v1/verify/heartbeat, the no-auth
// connectivity endpoint of the API (docs/api.md). It answers "is the NAS
// reachable?" before any login, for CLI/MCP connectivity diagnostics.
//
// The request carries no auth headers and needs no prior Login: a nil
// return means the NAS answered with a success envelope. Envelope errors
// (e.g. a gateway answering with a UGOS error) are surfaced as *Error.
func (c *Client) Heartbeat(ctx context.Context) error {
	env, _, err := c.do(ctx, http.MethodGet, "/v1/verify/heartbeat", nil, nil, false, nil)
	if err != nil {
		return err
	}
	return envelopeError(env)
}
