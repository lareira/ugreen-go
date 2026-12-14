# logs — API documentation

> **Status: landed (issue #21).** Log operations end-to-end through the
> SDK, CLI, and MCP: query the event and transfer logs with filters and
> pagination, read the users and modules that appear in them, and export
> the log as CSV or HTML. The endpoints and shapes follow the Log Center's
> web bundle as recorded in the [endpoint inventory](../api.md#logs); the
> env-gated integration tests (`logs/integration_test.go`, build tag
> `integration`) are the live verification step.

## Endpoints

See the [endpoint inventory](../api.md#logs) for the canonical list. All
endpoints live under **v1** and require auth headers.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/log/query` | Query the event log, or the transfer log with `log_type=1` |
| GET | `/v1/log/usersandmodules` | Users and modules that appear in the log (`log_type=0` or `1`) |
| GET | `/v1/log/export` | Export the log as CSV (with a byte order mark) or HTML |

The Log Center's archive policy, notification policy, clearing, and the
archive viewer are not modeled by this slice; they mutate or remove log
data and land separately if needed.

## Models

- `Entry` — one log entry: `content`, `level` (`info`, `warning`, or
  `critical`), `module`, `operator` (the account that triggered it),
  `create_time` (Unix seconds), and `log_id` (stable identifier).
- `Page` — one `GET /v1/log/query` page: `log_list` (null when nothing
  matches), `total` (matching entries across all pages), and `cur_page`.
  `Entries()` returns the list, treating a null `log_list` as empty.
- `UsersModules` — the `GET /v1/log/usersandmodules` metadata:
  `users` and `modules`; the modules are the values for the module
  filter.

Level constants: `LevelInfo`, `LevelWarning`, and `LevelCritical`.

## Operations

| Function | Endpoint | Notes |
| --- | --- | --- |
| `Query(ctx, c, opts...)` | GET `/v1/log/query` | One page; defaults to page 1, size 20, newest first, event log |
| `UsersAndModules(ctx, c, transfer)` | GET `/v1/log/usersandmodules` | Filter metadata; `transfer` selects the transfer log |
| `Export(ctx, c, opts...)` | GET `/v1/log/export` | CSV (default) or HTML file bytes; time-range and transfer filters |

`Query` is the list-and-read path: each entry carries its full `content`,
level, module, operator, time, and id. `Export` is the bulk read: the
whole filtered log as a file, for auditing or offline analysis.

### Query options

| Option | Query parameter | Notes |
| --- | --- | --- |
| `WithPage(n)` | `page` | Default 1 |
| `WithSize(n)` | `size` | Default 20; the wire name is `size` |
| `WithModules(...)` | `module` (repeated) | Values match as an OR |
| `WithLevels(...)` | `level` (repeated) | `info`, `warning`, `critical` |
| `WithOperators(...)` | `operator` (repeated) | Account names |
| `WithKeyword(s)` | `keyword` | Free-text search |
| `WithTimeRange(from, to)` | `from_time`, `to_time` | Unix seconds; zero bounds are omitted |
| `WithAscending(true)` | `order=up` | Default `order=down` (newest first) |
| `WithTransferLog(true)` | `log_type=1` | Transfer log instead of the event log |

The query always sends `visualizer=false` (the live log, not the archive
viewer). The dimensions combine as AND; repeated values within one
dimension combine as OR, matching the web UI.

### Export options

| Option | Query parameter | Notes |
| --- | --- | --- |
| `WithExportFormat(f)` | `export_type` | `ExportCSV` (default) or `ExportHTML` |
| `WithExportTransfer(true)` | `log_type=1` | Transfer log instead of the event log |
| `WithExportTimeRange(from, to)` | `from_time`, `to_time` | Unix seconds |
| `WithExportLang(lang)` | `lang` | Default `en-US` |

`ParseExportFormat` accepts `csv`, `html`, and the empty string (CSV), and
rejects anything else before a request is sent. The export answers the
file itself, so the SDK reads the authenticated raw body
(`client.GetRawWithSession`) and returns the bytes; it is not an envelope.

## CLI

```sh
ugreen logs list                          # newest page of the event log
ugreen logs list --module login --level warning --asc
ugreen logs list --keyword backup --from 1700000000 --to 1700100000
ugreen logs list --transfer               # Samba, FTP, WebDAV, file manager
ugreen logs filters                       # users and modules to filter by
ugreen logs filters --transfer
ugreen logs export --out log.csv          # CSV with a byte order mark
ugreen logs export --format html --out log.html
ugreen logs export                        # file bytes to stdout
```

`logs list` prints `time<TAB>level<TAB>module<TAB>operator<TAB>content`
and reads `--page` / `--size`. `logs filters` prints the users and modules
as two lines. All three commands are read-only, so `--dry-run` is
rejected. With `-o json`, `list` emits `{entries, total, page}` and
`filters` emits `{users, modules}`.

## MCP tools

| Tool | Arguments | Result |
| --- | --- | --- |
| `ugreen_logs_list` | `page`, `size`, `modules`, `levels`, `operators`, `keyword`, `fromTime`, `toTime`, `ascending`, `transfer` | `{entries, total, page}` |
| `ugreen_logs_filters` | `transfer` | `{users, modules}` |
| `ugreen_logs_export` | `format`, `transfer`, `fromTime`, `toTime`, `lang` | `{format, size, data}` with `data` base64-encoded |

## Notes

- The page size parameter is **`size`**. `limit`, `page_size`, and
  `pageSize` are accepted by the NAS but silently ignored, leaving the
  default of 20 entries — a request that looks correct can return the
  wrong number of rows.
- `log_list` is `null`, not `[]`, when nothing matches.
- The event log spans every module; a Download Center task and a login
  appear side by side. The transfer log (Samba, FTP, WebDAV, file manager)
  is a separate query via `log_type=1`.
- The keyword grammar (logical statements with parentheses) is not
  documented; the SDK passes it through unchanged.
