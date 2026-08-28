# ADR-0001: Reverse-engineering methodology for the UGOS Pro API

- **Status:** Accepted
- **Date:** 2026-08-28
- **Applies to:** the whole SDK; every endpoint, error code, and header in this repo

## Context

UGOS Pro ships a web UI but no public API documentation, no CLI, and no SDK.
To build an automation surface (SDK + CLI + MCP server), the HTTP API must be
discovered from the web UI's traffic and verified against a real NAS.

## Decision

The API surface is reverse-engineered with the following methodology:

1. **Capture.** A Playwright capture script (`tools/capture`) drives the web
   UI against a real NAS and records every HTTP request/response: method,
   path, query params, request body, response envelope, and headers. The
   script is the repeatable discovery mechanism. (The script itself is
   committed with the slice that first needs fresh captures; see
   `tools/capture/README.md`.)
2. **Model.** Captured traffic is distilled into the endpoint inventory
   (`docs/api.md`), the typed models (`models/`), and per-domain docs
   (`docs/domains/`). The response envelope `{code, msg, data, time}` and the
   auth handshake (RSA key exchange, per-request token sealing) are treated as
   the wire contract.
3. **Verify.** Every endpoint is verified against the real NAS
   (UGOS Pro 1.17.0.0095, DXP4800 Plus) before it ships. The mock UGOS server
   used by unit tests mirrors the captured wire protocol, so the mock is the
   single source of wire-protocol truth.
4. **Re-validate.** After every NAS update, the capture script is re-run and
   the inventory is diffed. Version support is a contract: a `SupportedVersion`
   constant, a `CheckVersion()` helper that warns (not errors) on mismatch, and
   a tested-version table in the README.

### Scope boundaries

- Only the tested UGOS build (1.17.0.0095) is in scope. Other builds may work
  but are unverified.
- The AES-GCM request-encryption scheme seen on other UGOS builds (file-manager
  v2 API, downloadCenter addV2) is **not** needed on 1.17.0.0095; it is
  revisited only if a future tested version requires it.

## Consequences

- The SDK is only as correct as the last capture + verification pass; the
  re-validation ritual is mandatory after NAS updates.
- Undocumented endpoints may change between UGOS builds without notice; the
  version-support contract bounds the blast radius.
- The mock server encodes the wire protocol, which keeps CI meaningful without
  a NAS and makes protocol changes visible as test diffs.