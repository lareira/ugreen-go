# Testing

> **Status: scaffolding (S0).** The strategy below is the agreed contract; the
> mock server and the first tests land with delivery slice S1 (auth +
> transport), when the `client` package gets its HTTP boundary.

## Single test seam

All unit tests — SDK, CLI, and MCP — go through **one seam**: the `client`
package's HTTP boundary. Nothing else in the codebase talks to the network.

Unit tests run against a **mock UGOS server** built on `httptest` that emulates
the real API semantics:

- the `{code, msg, data, time}` response envelope;
- `x-ugreen-token` / `x-ugreen-security-key` header validation;
- the RSA login handshake (`/verify/check` → `/verify/login`);
- error codes (1003 bad credentials, 1024 auth expired, 1010 token empty);
- pagination (`page` / `page_size`);
- async task endpoints.

The mock server is the single source of wire-protocol truth, mirroring how the
real NAS was captured. Tests assert **external behavior only** (request /
response semantics through the client seam), not implementation details.

## What is tested

| Module | Coverage |
| --- | --- |
| `client` | auth, envelope, errors, re-auth, task polling |
| Domain packages | per-domain request/response semantics |
| `cmd/ugreen` | command output against the mock |
| `cmd/ugreen-mcp` | tool registration and invocation against the mock |

## Running unit tests

```sh
go test ./...
```

## Integration tests (real NAS)

The same `client` interface pointed at a real NAS via env vars, gated by a
build tag. Run manually against the owner's NAS, **never in CI**.

```sh
UGREEN_HOST=https://nas.local:9443 \
UGREEN_USER=agent \
UGREEN_PASSWORD=... \
go test -tags=integration ./...
```

### Integration hygiene

- Resources are uniquely prefixed: `tf-<resource>-<timestamp>`.
- Cleanup is guaranteed via `t.Cleanup`.
- Only revertible operations are tested.
- Volume-creation tests are gated behind `UGREEN_TEST_VOLUMES=1` (the riskiest
  tests only run when explicitly enabled).
- Up to 50 GB free space is available on the test NAS.