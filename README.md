# ugreen-go

A Go SDK for the **UGOS Pro** NAS API, plus two consumers in the same module:
the `ugreen` CLI and the `ugreen-mcp` MCP server.

UGOS Pro ships a web UI but no public API documentation, no CLI, and no SDK.
This project reverse-engineers the undocumented HTTP API from the web UI's
traffic and verifies it against a real NAS, so the device can be automated
from Go, a terminal, or an AI assistant.

> **Status: S1 in progress.** The client package — transport, auth (RSA
> login handshake, token sealing), typed errors, automatic single-flight
> re-auth, async task machinery, and SDK-side validation — has landed
> (issues #4–#8). The `ugreen` CLI skeleton — `ugreen <domain> <action>`
> structure, `-o json`, `--dry-run`, session caching, and error-code
> decoration — landed with issue #9. Domain slices (users, groups, shares,
> …) and MCP tools land with delivery slices S2+ (see
> [docs/adr/0001](docs/adr/0001-reverse-engineering-methodology.md)).

## Tested versions

| Component | Version | Notes |
| --- | --- | --- |
| UGOS Pro | 1.17.0.0095 | Verified on a DXP4800 Plus (SN EC752JJ36253CF6C) |
| Go | 1.27+ | Module floor; see `go.mod` |

Other UGOS builds may work but are unverified. Re-validation after a NAS
update is mechanical: re-run the capture script in `tools/capture`.

## Quickstart

```sh
go get github.com/lareira/ugreen-go
go build ./...
go test ./...
```

### SDK

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/lareira/ugreen-go/client"
)

func main() {
    c, err := client.New("192.168.20.20", client.WithInsecureSkipVerify())
    if err != nil {
        log.Fatal(err)
    }
    if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
        log.Fatal(err)
    }
    // Do-based calls re-authenticate automatically on session expiry
    // (1024), single-flight.
    var out map[string]any
    if err := c.Get(context.Background(), "/user/current/user", nil, &out); err != nil {
        log.Fatal(err)
    }
    fmt.Printf("user: %v\n", out)
}
```

### CLI

```sh
# Log in once: credentials go to ~/.config/ugreen/auth.json and the
# session to ~/.config/ugreen/session.json (both chmod 600).
ugreen auth login --host 192.168.20.20 --user admin --password hunter2 --insecure

# Later commands reuse the cached session and re-login automatically when
# it expires.
ugreen auth status
ugreen auth status -o json   # machine-readable output for scripting
ugreen auth logout

# Mutating commands preview their request body with --dry-run.
ugreen auth login --dry-run --host 192.168.20.20 --user admin --password hunter2
```

Credentials can also come from the `UGREEN_HOST` / `UGREEN_USER` /
`UGREEN_PASSWORD` environment variables, and the config directory can be
overridden with `UGREEN_CONFIG_DIR`. Errors are decorated with their UGOS
code (`error 1024 (auth expired): …`). Domain commands (`ugreen user
list`, …) land with their delivery slices.

> The `client` package is the single test seam: SDK, CLI, and MCP tests all
> run against a mock UGOS server built on `httptest`. See
> [docs/testing.md](docs/testing.md).

## Repository layout

```
client/        transport, auth, envelope, typed errors
models/        shared typed structs
users/         user CRUD            groups/      group CRUD
shares/        shared folders       volumes/     volumes & storage
files/         file operations      iscsi/       LUNs, targets, groups
apps/          app lifecycle        network/     interface config
system/        read-only system     logs/        log operations
snapshots/     filesystem snapshots downloads/   download center
photos/        Photos + RPCs        theater/     Theater
recyclebin/    Recycle Bin          syncbackup/  Sync & Backup
cmd/ugreen/    the ugreen CLI
cmd/ugreen-mcp/ the ugreen-mcp MCP server
tools/capture/ Playwright capture script (API discovery)
```

## Documentation

- [Endpoint inventory](docs/api.md) — every known UGOS Pro endpoint
- [Testing](docs/testing.md) — mock-server unit tests and integration tests
- [Per-domain API docs](docs/domains/) — one page per domain
- [ADR-0001](docs/adr/0001-reverse-engineering-methodology.md) — how the API was reverse-engineered

## License

[PolyForm Noncommercial 1.0.0](LICENSE) with attribution via [NOTICE](NOTICE).
Not OSI-approved by design; the future Terraform provider is first-party, so
there is no conflict.