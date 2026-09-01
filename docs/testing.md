# Testing

> **Status: auth + system landed (S1).** The mock UGOS server in
> `internal/mockugos` is in place and exercised end-to-end by
> `client/mock_test.go`. The client package's transport — base URL, standard
> headers, envelope parsing, TLS options, pagination — landed with issue #4
> and is covered by `client/transport_test.go`. Auth — the RSA login
> handshake and per-request token sealing — landed with issue #5 and is
> covered by `client/auth_test.go`. The heartbeat connectivity probe landed
> with issue #50 and is covered by `client/heartbeat_test.go`. The auth
> lifecycle — logout and session check — landed with issue #49 and is
> covered by `client/auth_test.go`. Typed errors and automatic single-flight
> re-auth landed with issue #6 and are covered by `client/errors_test.go`
> and `client/reauth_test.go`. The async task machinery — the `Task` handle
> with `Wait` and `Status` — landed with issue #7 and is covered by
> `client/task_test.go`. The SDK-side validation layer — the `validate`
> package and its `Login` integration — landed with issue #8 and is covered
> by `validate/validate_test.go` and `client/validate_test.go`. The CLI
> skeleton — the `ugreen <domain> <action>` structure, `-o json`, `--dry-run`,
> session caching, and error-code decoration — landed with issue #9 and is
> covered by `cmd/ugreen/*_test.go`; the session-restore client API
> (`RestoreSession`, `Session`, `CodeName`) is covered by
> `client/session_test.go`. The MCP server — streamable HTTP, the
> `ugreen_<domain>_<action>` tool set, bearer-token endpoint auth, and
> env-var configuration — landed with issue #11 and is covered by
> `cmd/ugreen-mcp/server_test.go`. The system domain — hardware, firmware,
> live readings, and the version contract — landed with issue #12 and is
> covered by `system/system_test.go`, `system/version_test.go`,
> `cmd/ugreen/system_test.go`, and the system tools in
> `cmd/ugreen-mcp/server_test.go`; the build-tagged integration tests live
> in `system/integration_test.go`.

## Single test seam

All unit tests — SDK, CLI, and MCP — go through **one seam**: the `client`
package's HTTP boundary. Nothing else in the codebase talks to the network.

Unit tests run against a **mock UGOS server** built on `httptest` that emulates
the real API semantics:

- the `{code, msg, data, time}` response envelope;
- `x-ugreen-token` / `x-ugreen-security-key` header validation;
- the RSA login handshake (`/verify/check` → `/verify/login`);
- the public heartbeat probe (`/verify/heartbeat`, no auth);
- the session check (`/verify/is_login`) and logout (`/verify/logout`);
- error codes (1003 bad credentials, 1024 auth expired, 1010 token empty);
- pagination (`page` / `page_size`);
- async task endpoints.

The mock server is the single source of wire-protocol truth, mirroring how the
real NAS was captured. Tests assert **external behavior only** (request /
response semantics through the client seam), not implementation details.

## Mock server

The mock lives in `internal/mockugos` and is the only network seam used by
unit tests. It emulates the envelope, the RSA login handshake, header
validation, error codes 1003/1010/1024, pagination, and async tasks. Its
built-in test endpoints are:

| Method | Path | Purpose |
| --- | --- | --- |
| POST | `/verify/check` | RSA public key handshake (`X-Rsa-Token` header) |
| POST | `/verify/login` | credential check, issues a session |
| GET | `/verify/heartbeat` | public connectivity probe (no auth) |
| GET | `/verify/is_login` | session check (auth required) |
| PUT | `/verify/logout` | ends the session (auth required) |
| GET | `/sysinfo/machine/common` | device identity + hardware (auth required) |
| GET | `/firmware/version/is_new` | firmware version check (auth required) |
| GET | `/firmware/status` | firmware update state (auth required) |
| GET | `/taskmgr/stat/get_all` | live system readings (auth required) |
| GET | `/test/paginated` | paginated dataset (see `SetPaginatedData`) |
| POST | `/test/task` | creates an async task |
| GET | `/test/task/status` | polls a task's status |

Tests register additional endpoints with `Handle` (auth required) or
`HandlePublic` (no auth — for transport tests that don't need a session,
such as TLS and header tests) and respond with `Success` or `Error`. The
paginated and task response shapes are the mock's contract, provisional
until the real shapes are captured and verified (S1+). See the package docs
for the full API.

The mock's own tests (`internal/mockugos/mockugos_test.go`) are the one
exception to the single seam: a few cases the client cannot express (raw
envelope access, custom auth headers) use a local `doRaw` helper against the
mock directly. Everything else goes through the client.

The `validate` package's tests (`validate/validate_test.go`) are a second
exception of a different kind: validation is pure logic with no network
involvement, so its public API is the seam under test, with no mock at all.
The client-side proof that validation runs before requests are sent
(`client/validate_test.go`) goes through the mock like everything else.

The CLI's session-store tests (`cmd/ugreen/session_test.go`) are a third
exception of the same kind: auth.json / session.json are pure file I/O
(modes, missing/corrupt files) with no network involvement, so they are
tested directly. The CLI's command tests (`cmd/ugreen/auth_test.go`,
`cmd/ugreen/root_test.go`) go through the mock like everything else.

`client/errors_test.go`'s `TestRetryableNetworkErrors` is a fourth, narrow
exception: the mock cannot produce network-level failures (connection
refused, timeouts), so that test exercises `Retryable` against a real
closed port and hand-built `net.Error` values. Everything else in the
client tests goes through the mock.

The MCP server's endpoint-auth tests (`cmd/ugreen-mcp/server_test.go`) are
a fifth, narrow exception of the mock's kind: the bearer-token middleware
is the MCP server's own HTTP boundary, so `TestBearerToken` posts raw
initialize requests at it to assert the 401s. Everything else in the MCP
tests — tool registration and invocation — goes through the client seam
against the mock.

## What is tested

| Module | Coverage |
| --- | --- |
| `client` | transport, envelope, pagination, TLS (issue #4); auth, login handshake, token sealing (issue #5); typed errors, re-auth (issue #6); async task machinery (issue #7); SDK-side validation of Login and New's conditional host (issue #8); session restore, session getter, error-code names, auth-expired classification, login system-version capture (issues #9, #12) |
| `validate` | required-field and conditional checks, error aggregation (issue #8) |
| `system` | machine info, firmware version/status, live readings, error paths, version contract (CheckVersion/VersionString) (issue #12) |
| Domain packages | per-domain request/response semantics |
| `cmd/ugreen` | command structure, auth commands (login/logout/status), system commands (info/firmware/stats) with the version warning, `-o json`, `--dry-run`, session caching with chmod 600, re-login on expiry, error-code decoration — all against the mock (issues #9, #12) |
| `cmd/ugreen-mcp` | tool registration and invocation (auth + system), bearer-token endpoint auth, env-var configuration — all against the mock (issues #11, #12) |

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

The system domain's integration tests (`system/integration_test.go`,
issue #12) are read-only: they fetch machine info, firmware state, and
live readings, cross-check the encoded firmware version against the
machine's system_version, and exercise the version contract against the
reported UGOS version (logging the warning, never failing).

### Integration hygiene

- Resources are uniquely prefixed: `tf-<resource>-<timestamp>`.
- Cleanup is guaranteed via `t.Cleanup`.
- Only revertible operations are tested.
- Volume-creation tests are gated behind `UGREEN_TEST_VOLUMES=1` (the riskiest
  tests only run when explicitly enabled).
- Up to 50 GB free space is available on the test NAS.