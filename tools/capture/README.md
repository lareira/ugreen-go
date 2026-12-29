# tools/capture — Playwright capture script

**Status: committed (issue #27).** The capture script is the repeatable
API-discovery mechanism of
[ADR-0001](../../docs/adr/0001-reverse-engineering-methodology.md): it drives
the UGOS Pro web UI against a real NAS and records every API
request/response, which is then distilled into the endpoint inventory
(`docs/api.md`) and the mock UGOS server used by unit tests.

## What it records

For every request under `/ugreen/` (the API base), one JSON line per
request/response pair:

| Field | Meaning |
| --- | --- |
| `ts`, `seq` | timestamp and sequence number |
| `method`, `url`, `path`, `query` | request line — `url` is origin + path (no query string); `query` holds the params, sensitive values redacted |
| `requestHeaders` | request headers (sensitive values redacted) |
| `requestBody` | parsed JSON body, or raw text |
| `response.status`, `response.headers`, `response.body` | response — JSON parsed; non-JSON bodies (images, downloads) summarized with a note |
| `durationMs` | request duration |
| `failed` | present on failed/aborted requests (e.g. `net::ERR_ABORTED`) |

The first line is a `_meta` record: tool version, NAS host, login user, and
the **UGOS version** the capture was taken against (read from the login
response) — the anchor for the re-validation ritual.

Sensitive values are redacted by default: header values for
`x-ugreen-token`, `x-ugreen-security-key`, `x-rsa-token`, `cookie`,
`authorization`, `set-cookie`, body fields `password`, `token`,
`token_id`, `static_token`, `third_token`, and query values for keys like
`token`, `key`, `password`, `secret`, `auth`. Header/field **names** are always kept — that is what
discovery needs. `--no-redact` keeps the values, for local analysis only.

## Prerequisites

- Node.js 20+
- `npm install` in this directory
- `npx playwright install chromium` (add `--with-deps` on Linux for the
  system libraries Chromium needs)

## Usage

```sh
UGREEN_HOST=192.0.2.20:9443 \
UGREEN_USER=agent \
UGREEN_PASSWORD=... \
node capture.js
```

| Option | Env var | Default |
| --- | --- | --- |
| `--host HOST` | `UGREEN_HOST` | — (required) |
| `--user USER` | `UGREEN_USER` | — (required) |
| `--password PASS` | `UGREEN_PASSWORD` | — (required) |
| `--out FILE` | `UGREEN_CAPTURE_OUT` | `captures/<timestamp>-<host>.jsonl` |
| `--duration SECS` | `UGREEN_CAPTURE_DURATION` | wait for Enter |
| `--headful` | — | headless |
| `--no-redact` | — | redact on |

The script opens the login page, logs in with the given credentials, and
then captures until you press Enter (or `--duration SECS` elapses). Click
through the UI to exercise the endpoints you care about; the desktop load
alone already exercises the auth handshake and a burst of discovery
endpoints. The endpoint list (method + path + count) is printed at the end.

Notes:

- The NAS serves a self-signed certificate; the script ignores TLS errors
  (browser-context `ignoreHTTPSErrors`).
- Without a TTY and without `--duration`, the script falls back to a 30s
  capture window.

## Re-validation ritual (after a UGOS update)

Mechanical steps:

1. **Capture.** Run the script against the updated NAS and click through the
   UI areas you care about (login, desktop, the domain under change).
2. **Check the version.** The script prints the UGOS version it logged in
   against (also in the capture's `_meta.ugosVersion`). If it is missing or
   unexpected, the login response shape changed — stop and investigate
   before trusting the rest of the capture.
3. **Diff the endpoints.** The printed list (method + path + count) is the
   first pass; for query params, request bodies, and response shapes, diff
   the JSONL records directly (e.g. `jq -r '.method + " " + .path'` on both
   captures). Compare against `docs/api.md`:
   - new or changed paths, methods, query params, request bodies, response
     shapes, error codes → update `docs/api.md` and the per-domain docs;
   - changed wire behavior (envelope, headers, auth handshake) → update the
     mock (`internal/mockugos`) and the client, then re-run the unit tests;
   - update the tested-version table in the README and the client's
     version-support contract (`SupportedVersion` constant, when it lands).
4. **Verify.** For each changed endpoint, verify the client against the real
   NAS (integration tests or a scratch program), then update
   `docs/testing.md` if the test seam or the mock contract changed.

## Security

Captures contain session material (tokens, user data) and device
identifiers (serial, MAC addresses, LAN IPs). The `captures/` directory is
gitignored — **never commit a capture file**. Redaction is on by default;
`--no-redact` is for local analysis only.
