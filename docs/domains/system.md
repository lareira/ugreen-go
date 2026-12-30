# system — API documentation

> **Status: landed (S1, issue #12).** Read-only system operations —
> hardware, firmware, and live readings — work end-to-end through the
> SDK (`system` package), the CLI (`ugreen system <action>`), and the MCP
> server (`ugreen_system_*` tools). This is the first tracer bullet
> through every layer. The response shapes are captured from UGOS Pro
> 1.17.0.0095 and verified against a real NAS (DXP4800 Plus).

## Endpoints

See the [endpoint inventory](../api.md#system) for the canonical list:

| Method | Path | Operation |
| --- | --- | --- |
| GET | `/v1/sysinfo/machine/common?basic=1` | `GetMachineInfo` — device identity + hardware inventory |
| GET | `/v1/firmware/version/is_new` | `GetFirmwareVersion` — current + published version |
| GET | `/v1/firmware/status?check=0` | `GetFirmwareStatus` — version + update process state |
| GET | `/v1/taskmgr/stat/get_all` | `GetLiveStats` — live readings (CPU, memory, network, disk, volume, fans) |

All endpoints require auth headers and are GET-only.

## Models

- `MachineInfo` — `Common` (nas_name, model, serial, mac, system_version,
  run_time, last_turn_on_time, beta, product_series, model_series) and
  `Hardware` (CPU, memory, network arrays; ups/usb/gpu are null on the
  test NAS and not modeled).
- `FirmwareVersion` — `CurrentVersion` / `PublishVersion` as encoded
  integers (117000095 = 1.17.0.0095), `HasVersion`.
- `FirmwareStatus` — `CurrentVersion` (string), `Running`, `Process`,
  `CurrentStat`, `CurrentStage`, `Retry`, `ErrorCode`/`ErrorMsg`, and
  `RemoteBase` (the available update, nil when none).
- `LiveStats` — `Overview` (cpu/mem/net/disk/volume/fan samples) and
  `Mem.Structure` (total/used/free/share/cache bytes). The response's
  per-category history series (series/max/avg) and the overview's gpu
  samples (no GPU on the test NAS) are not modeled.

## Operations

All operations take a `*client.Client` and return the decoded data or a
typed `*client.Error` (auth expiry recovers automatically via the
client's single-flight re-auth, issue #6):

```go
info, err := system.GetMachineInfo(ctx, c)      // hardware + identity
ver, err := system.GetFirmwareVersion(ctx, c)   // version check
st, err := system.GetFirmwareStatus(ctx, c)     // update state
stats, err := system.GetLiveStats(ctx, c)       // live readings
```

## Version contract

`system.SupportedVersion` is the UGOS version the SDK is tested against
("1.17.0.0095"); `system.CheckVersion(reported)` returns a warning string
on mismatch and never an error. `system.VersionString(encoded)` formats
the integer-encoded versions. See the [version contract](../api.md#version-contract)
and the tested-version table.

## CLI

`ugreen system info|firmware|stats`: hardware and identity, firmware
version and update state, and the live readings. `info` and `firmware`
print the version warning to stderr when the NAS reports a build other
than `system.SupportedVersion`; the command still succeeds. `-o json`
prints the decoded shapes.

## MCP tools

`ugreen_system_info`, `ugreen_system_firmware`, `ugreen_system_stats`,
returning the decoded sections as JSON. The server logs the version
warning at startup.

## Notes

- The `basic=1` and `check=0` query parameters are what the web UI sends;
  the SDK replicates them.
- The live-readings endpoint lives under `/v1/taskmgr/` on the wire but is
  part of the system domain: the issue's "live readings" operation.
- The mock UGOS server serves all four endpoints with the captured
  shapes; `SetSystemVersion` simulates a NAS running a different build.
