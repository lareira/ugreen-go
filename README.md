# ugreen-go

A Go SDK for the **UGOS Pro** NAS API, plus two consumers in the same module:
the `ugreen` CLI and the `ugreen-mcp` MCP server.

UGOS Pro ships a web UI but no public API documentation, no CLI, and no SDK.
This project reverse-engineers the undocumented HTTP API from the web UI's
traffic and verifies it against a real NAS, so the device can be automated
from Go, a terminal, or an AI assistant.

> **Status: scaffolding (S0).** The module, license, CI, and docs skeleton are
> in place. SDK packages, CLI subcommands, and MCP tools land with delivery
> slices S1+ (see [docs/adr/0001](docs/adr/0001-reverse-engineering-methodology.md)).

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

The SDK API below is the **planned surface** and lands with delivery slice S1
(auth + transport); the `client` package is currently a placeholder.

```go
package main

import (
    "context"
    "fmt"

    "github.com/lareira/ugreen-go/client"
)

func main() {
    c, err := client.New("https://nas.local:9443", client.WithCredentials("admin", "hunter2"))
    if err != nil {
        panic(err)
    }
    defer c.Close()

    info, err := c.System().Info(context.Background())
    if err != nil {
        panic(err)
    }
    fmt.Printf("NAS: %s\n", info.Model)
}
```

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