# tools/capture — Playwright capture script

**Status: planned.** The capture script is the repeatable API-discovery
mechanism of [ADR-0001](../../docs/adr/0001-reverse-engineering-methodology.md):
it drives the UGOS Pro web UI against a real NAS and records every HTTP
request/response, which is then distilled into the endpoint inventory
(`docs/api.md`) and the mock UGOS server used by unit tests.

The script is committed with the delivery slice that first needs fresh
captures (S1, auth + transport). Until then, the methodology and the
re-validation ritual are documented in ADR-0001.