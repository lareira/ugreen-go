# UGOS Pro API — Endpoint Inventory

Base URL: `https://<host>:9443/ugreen/v1/`

Response envelope: `{"code": 200, "msg": "success", "data": {...}, "time": ...}`,
with an optional `debug` field on errors. Pagination via `page` / `page_size`
query parameters.

> **Status: scaffolding (S0).** This inventory is populated as endpoints are
> captured and verified. Each entry is added together with its delivery slice
> and its per-domain doc in [docs/domains/](domains/).

## Auth

| Method | Path | Slice | Notes |
| --- | --- | --- | --- |
| POST | `/verify/check` | S1 | Returns the RSA-2048 public key in the `X-Rsa-Token` response header (base64 PEM) |
| POST | `/verify/login` | S1 | `{username, password: base64(RSA-PKCS1v1.5(password)), keepalive, otp, is_simple}` → `{token, token_id, public_key, auth_type: "header"}` |

## Request headers

| Header | Value | Notes |
| --- | --- | --- |
| `x-ugreen-token` | base64(RSA-seal(session token)) | Re-sealed per request (PKCS1v1.5 randomization) |
| `x-ugreen-security-key` | `token_id` | 32-hex, MD5 of token |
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
| 3000 / 3002 / 3037 | VM-family errors |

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
for the methodology and re-validation ritual.