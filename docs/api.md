# UGOS Pro API — Endpoint Inventory

Base URL: `https://<host>:9443/ugreen/v1/`

Response envelope: `{"code": 200, "msg": "success", "data": {...}, "time": ...}`,
with an optional `debug` field on errors. `time` is the server's per-request
elapsed time in **seconds** (a float, e.g. `0.000471424`), not a Unix
timestamp. Pagination via `page` / `page_size` query parameters.

> **Status: auth lifecycle captured (S1).** The auth endpoints below were
> captured from the web UI; `/verify/check`, `/verify/login`,
> `/verify/heartbeat`, `/verify/is_login`, and `/verify/logout` are
> additionally verified against a real NAS (UGOS Pro 1.17.0.0095) with the
> client's login handshake, heartbeat probe, session check, and logout. The
> rest of the inventory is populated as endpoints are captured and verified;
> each entry is added together with its delivery slice and its per-domain
> doc in [docs/domains/](domains/).

## Auth

| Method | Path | Slice | Notes |
| --- | --- | --- | --- |
| POST | `/verify/check` | S1 | Returns the RSA-2048 public key in the `X-Rsa-Token` response header (base64 PEM, label `RSA PUBLIC KEY` with PKIX DER) |
| POST | `/verify/login` | S1 | `{username, password: base64(RSA-PKCS1v1.5(password))}` → `{token, token_id, public_key, auth_type: "header", ...}` |
| GET | `/verify/is_login` | S1 | Session check; requires auth headers |
| GET | `/verify/heartbeat` | S1 | Public; no auth headers |
| PUT | `/verify/logout` | S1 | Ends the session; requires auth headers |

The login request body carries **only** `username` and `password` — the web
UI sends no other fields (captured from UGOS Pro 1.17.0.0095). The login
response's `data` carries many more fields than the four listed (model,
network info, flags); the client decodes the four it needs.

`GET /verify/is_login` answers with the user's profile data
(`wallpaper`, `avatar`, `need_bind`, `support_biometric`); clients only
check the envelope code. A revoked or expired session answers 1024
("Login has expired, please login again!"), a missing token 1010 ("Token
cannot be empty!"). `PUT /verify/logout` answers with an empty `data`
object and revokes the session: subsequent requests with the same token
fail with 1024.

## Request headers

| Header | Value | Notes |
| --- | --- | --- |
| `x-ugreen-token` | base64(RSA-seal(session token)) | Re-sealed per request (PKCS1v1.5 randomization) |
| `x-ugreen-security-key` | `token_id` | 32-hex, MD5 of token (verified against the real NAS) |
| `client-id` | — | |
| `client-version` | — | |
| `ug-agent` | `PC/WEB` | |
| `x-specify-language` | — | |

## Known error codes

| Code | Meaning |
| --- | --- |
| 1003 | Bad credentials |
| 1010 | Token empty |
| 1024 | Auth expired |
| 1005 | Parameter error (captured from UGOS Pro 1.17.0.0095) |
| 404 | Not found — the real NAS answers unknown routes with a **bare HTTP 404 and an empty body** (no envelope), captured from UGOS Pro 1.17.0.0095 |
| 5000 | Task failed (provisional — mock contract, not yet captured) |
| 3000 / 3002 / 3037 | VM-family errors |

`client.CodeName(code)` returns the friendly name of the known codes
("bad credentials", "auth expired", …) — the SDK's code→name decoration
table, used by the CLI's error output.

## Typed errors

The client maps envelope codes — and bare HTTP statuses, which the real
NAS uses for routing failures — to typed errors, all preserving the raw
code and matchable with `errors.As` (both the specific type and the
generic `*client.Error`):

| Type | Codes |
| --- | --- |
| `*client.AuthError` | 1003, 1010, 1024 |
| `*client.NotFoundError` | 404 (HTTP status) |
| `*client.ValidationError` | 1005 |
| `*client.TaskFailedError` | 5000 (provisional) |
| `*client.Error` | any other code |

Every error carries the envelope's `code`, `msg`, and optional `debug`
field. `client.Retryable(err)` reports whether an error is worth retrying:
auth expiry (1024) or a transient network failure — timeouts and
connection-level failures (connection refused, reset, unreachable). DNS
timeouts are retryable; deterministic failures (certificate or pin
mismatch, protocol errors, DNS not-found) and explicit cancellation are
not.

On 1024, `Do`-based operations re-authenticate automatically with the
credentials from the last `Login` — single-flight, so concurrent requests
(e.g. Terraform) share one re-login instead of stampeding `/verify/login` —
and retry the request once. The re-login runs detached from the caller's
context and is bounded by `WithReauthTimeout` (default 30s), so a hung
login endpoint cannot block the caller that triggered it indefinitely.
`Login`, `Logout`, and `IsLoggedIn` do not re-authenticate: they surface
the raw error (or report the session state).

## Async tasks

Long-running operations (e.g. volume creation) return a task handle
(`*client.Task`) instead of blocking: the create response carries a
`task_id`, and the caller polls a status endpoint until the task reaches a
terminal state. `Task.Wait(ctx)` blocks until completion, polling at a
configurable interval (`client.WithPollInterval`, default 1s); callers that
want to drive the loop themselves poll with `Task.Status(ctx)`. Wait
returns the task's result on success and a `*client.TaskFailedError`
(5000) when the task failed. Both honour context cancellation.

The status response shape — `{task_id, status, progress}`, plus `result`
on success and `msg` on failure, with statuses `running` / `success` /
`failed` — is the mock's contract, provisional until captured from the
real NAS (S1+).

## SDK-side validation

The SDK validates requests before they are sent (issue #8), so SDK users
get clear, typed errors instead of opaque server failures:

- **Required fields** — e.g. `Login` requires `username` and `password`
  (empty or whitespace-only values fail).
- **Field dependencies** — conditional fields via `validate.Validator.When`,
  e.g. `New` requires `host` only when no explicit base URL is given
  (`WithBaseURL`).
- **Typed errors** — a failed validation returns `*validate.Error`, matchable
  with `errors.As`; it lists every failed field in check order, e.g.
  `validation failed: username: is required; password: is required`. This is
  distinct from `*client.ValidationError` (envelope 1005): that one means
  the server rejected a sent request.

**Validator-call replication**: where the web UI performs validator calls
before submitting a form (e.g. checking that a username is taken), the SDK
replicates that call through the client inside the operation and maps its
failure to a typed error, so server-side validation errors are caught
before submission. No validator endpoints have been captured yet; each one
lands in this inventory together with its domain slice.

## Domains

| Domain | Package | Slice | Endpoints |
| --- | --- | --- | --- |
| Users | `users` | S2 | _pending_ |
| Groups | `groups` | S2 | _pending_ |
| Shared folders | `shares` | S3 | _pending_ |
| Files | `files` | S4 | _pending_ |
| iSCSI | `iscsi` | S5 | _pending_ |
| Volumes / storage | `volumes` | S6 | _pending_ |
| Apps | `apps` | S7 | _pending_ |
| Network | `network` | S7 | _pending_ |
| System | `system` | S1 | _pending_ |
| Logs | `logs` | S8 | _pending_ |
| Snapshots | `snapshots` | S8 | _pending_ |
| Downloads | `downloads` | S8 | _pending_ |
| Photos | `photos` | S9 | _pending_ |
| Theater | `theater` | S10 | _pending_ |
| Recycle Bin | `recyclebin` | S10 | _pending_ |
| Sync & Backup | `syncbackup` | S11 | _pending_ |

## Capture

The inventory is produced by the Playwright capture script in
`tools/capture`; see [ADR-0001](adr/0001-reverse-engineering-methodology.md)
for the methodology. Re-validation after a NAS update is a documented
mechanical step: re-run the script, diff the endpoint list against this
inventory, and update the mock and the tested-version table — see
`tools/capture/README.md` for the full ritual.
