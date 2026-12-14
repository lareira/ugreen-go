# syncbackup — API documentation

> **Status: landed (issue #26).** Sync & Backup app management end-to-end
> through the SDK, CLI, and MCP: settings and warnings, remote
> connections, sync/backup tasks (list and live progress), task control
> (start, stop, delete), task-name and path checks, storage pools,
> transfer/operation logs, and the Syncthing device settings. The
> endpoints and shapes were discovered from the app's web bundle and
> verified against a real NAS (UGOS Pro 1.17.0.0095, Sync & Backup
> 1.19.0.0058). The read-only integration tests
> (`syncbackup/integration_test.go`) are the live verification step.

## Endpoints

See the [endpoint inventory](../api.md#sync--backup) for the canonical
list. All endpoints require auth headers. The app uses two API
generations: the current **v2** task API (`/v2/web/syncbackup/...`) and
the older **v1** web API (`/v1/web/sync/...`).

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/web/sync/general/get` | Global settings |
| GET | `/v1/web/sync/warn/list` | Home-status warnings + `log_level` |
| GET | `/v1/web/sync/connection/list` | Configured remote connections |
| GET | `/v2/web/syncbackup/task/list?page=&size=` | Tasks (v2; pagination required) |
| GET | `/v1/web/sync/task/detail?task_id=` | One task's live progress |
| POST | `/v2/web/syncbackup/task/action/start` | Start a task |
| POST | `/v2/web/syncbackup/task/action/stop` | Stop a task |
| DELETE | `/v2/web/syncbackup/task/delete?id=` | Delete a task |
| GET | `/v1/web/sync/taskname/check?task_name=` | Task-name duplicate check |
| POST | `/v2/web/syncbackup/task/path/check` | NAS path readability check |
| GET | `/v2/web/syncbackup/depend/storage/pool` | Storage pools available as backup targets |
| GET | `/v1/web/sync/log/task/summary` | Transfer log summary counters |
| GET | `/v1/web/sync/log/task/list` | Task entries for the log filters |
| GET | `/v1/web/sync/log/transfer/search` | Transfer log |
| GET | `/v1/web/sync/log/operation/search` | Operation log |
| GET | `/v1/web/sync/syncthing/device/sn` | Syncthing device serial number |
| GET | `/v1/sync/syncthing/apiKey` | Syncthing API key |
| GET | `/v1/web/sync/syncthing/connection/config` | Syncthing relay configuration |

## Models

- `General` — global settings: `administrator_mode_enable`,
  `db_migration_path`, `def_save_num`, `default_speed`, `id`, `is_admin`,
  `speed_limit_enable`, `transfer_log_reserved_items`,
  `transfer_log_reserved_time`, `uid`, `user`, `version_enable`.
- `Warnings` — `list` of `Warning` entries (`id`, `task_id`, `task_name`,
  `type`, `level`, `message`, `time`, `read`) plus `log_level`. The list
  is empty on the test NAS, so the entry shape is provisional.
- `Connection` — a remote target: `connect_id`, `connect_uuid`,
  `connect_name`, `display_name`, `protocol`, `sync_protocol`, `ip`,
  `connect_state`, `version`, `speed_limit_enable`, `speed_limit`, `note`,
  `device_type`, `api_version`.
- `Task` — a sync or backup task: `id` / `task_id`, `task_name`,
  `task_type`, `protocol`, `backup_dest`, `sync_dest`, `connect_id`,
  `connect_name`, the local/remote paths (both the v2 `local_paths` /
  `remote_paths` and the v1 `backup_local_paths` / `backup_remote_paths`),
  `file_backup_type`, `sync_mode`, `status`, `progress`, and the schedule
  fields (`is_schedule`, `interval_type`, `interval_unit`, `week_list`,
  `hour`, `minute`, `start_backup_schedule`, `start_backup_policy`,
  `save_versions`, `limit_size`). The list is empty on the test NAS, so
  the entry shape is provisional.
- `TaskDetail` — live progress: `completed`, `done`, `failed`, `total`,
  `progress`, `transfer_size`, `start_time`, `end_time`, `status`,
  `error_str`, the per-direction counters, and the task identity. An
  unknown id answers a zero-valued record.
- `StoragePool` / `StoragePoolVolume` — a backup target pool and its
  volumes (`device`, `label`, `name`, `poolname`, `status`).
- `LogSummary` — `transferringCount`.
- `TaskLog` — `label`, `conn`, `value` (the log-filter entries).
- `TransferLog` / `OperationLog` — one transfer/operation record. Both
  logs are empty on the test NAS, so their entry shapes are provisional.

## Operations

| Function | Endpoint | Notes |
| --- | --- | --- |
| `GetGeneral(ctx, c)` | GET `/v1/web/sync/general/get` | Global settings |
| `GetWarnings(ctx, c)` | GET `/v1/web/sync/warn/list` | Warnings + log level |
| `ListConnections(ctx, c)` | GET `/v1/web/sync/connection/list` | Remote connections |
| `ListTasks(ctx, c, opts...)` | GET `/v2/web/syncbackup/task/list` | Default page 1, size 100; `WithPage` / `WithSize` |
| `GetTaskDetail(ctx, c, taskID)` | GET `/v1/web/sync/task/detail` | Live progress |
| `StartTask(ctx, c, taskID)` | POST `/v2/web/syncbackup/task/action/start` | Synchronous request |
| `StopTask(ctx, c, taskID)` | POST `/v2/web/syncbackup/task/action/stop` | Synchronous request |
| `DeleteTask(ctx, c, taskID)` | DELETE `/v2/web/syncbackup/task/delete` | Deletes the task |
| `TaskNameExists(ctx, c, name)` | GET `/v1/web/sync/taskname/check` | true = name taken |
| `CheckTaskPaths(ctx, c, paths)` | POST `/v2/web/syncbackup/task/path/check` | Empty result = all readable |
| `StoragePools(ctx, c)` | GET `/v2/web/syncbackup/depend/storage/pool` | Backup targets |
| `TaskLogSummary(ctx, c)` | GET `/v1/web/sync/log/task/summary` | Transfer summary |
| `TaskLogs(ctx, c, opts...)` | GET `/v1/web/sync/log/task/list` | Log-filter entries |
| `TransferLogs(ctx, c, opts...)` | GET `/v1/web/sync/log/transfer/search` | Transfer log |
| `OperationLogs(ctx, c, opts...)` | GET `/v1/web/sync/log/operation/search` | Operation log |
| `DeviceSN(ctx, c)` | GET `/v1/web/sync/syncthing/device/sn` | Serial number |
| `APIKey(ctx, c)` | GET `/v1/sync/syncthing/apiKey` | Syncthing API key |
| `GetRelayConfig(ctx, c)` | GET `/v1/web/sync/syncthing/connection/config` | Relay configuration |

Functions validate their required fields with the `validate` package
(issue #8) before any request: a task id must be positive, a task name
must be non-empty, and a path list must be non-empty with no blank paths.

## Request bodies

- `POST /v2/web/syncbackup/task/action/start` / `.../stop` —
  `{id: <taskID>}`.
- `DELETE /v2/web/syncbackup/task/delete` — `id` as a query parameter.
- `POST /v2/web/syncbackup/task/path/check` — `{connect_id, perm,
  paths}`; the web UI sends `connect_id: 0` for local NAS paths and
  `perm: 1` for read access.
- `GET /v2/web/syncbackup/task/list` — `page` and `size` query
  parameters. The app's validator rejects a request without them (1005
  "Parameter error!").

## Not modeled

Task creation/update (`/v2/web/syncbackup/task/create`, `.../update`)
require a configured connection (`1001014` "Connection error. Please
recreate the connection" when none exists), which the test NAS does not
have; they are recorded in the inventory but not yet modeled. The same
applies to connection creation, backup-version management
(`/v2/web/syncbackup/task/backup/version/...`), and the v1 task policy
list (`/v1/web/sync/task/policy/list`, which answers 9999 "record not
found" on the test NAS).

## CLI

```sh
ugreen syncbackup status
ugreen syncbackup connections list
ugreen syncbackup tasks list [--page N --size N]
ugreen syncbackup tasks get <taskID>
ugreen syncbackup tasks start <taskID>
ugreen syncbackup tasks stop <taskID>
ugreen syncbackup tasks delete <taskID>
ugreen syncbackup tasks check-name <name>
ugreen syncbackup tasks check-paths <path>...
ugreen syncbackup logs summary
ugreen syncbackup logs tasks [--page N --size N]
ugreen syncbackup logs transfers [--page N --size N]
ugreen syncbackup logs operations [--page N --size N]
ugreen syncbackup pools
ugreen syncbackup device
ugreen syncbackup api-key
```

`tasks start`, `tasks stop`, and `tasks delete` accept `--dry-run`, which
previews the request body; the read-only commands reject it.

## MCP tools

`ugreen_syncbackup_status`, `ugreen_syncbackup_connections_list`,
`ugreen_syncbackup_tasks_list`, `ugreen_syncbackup_tasks_get`,
`ugreen_syncbackup_tasks_start`, `ugreen_syncbackup_tasks_stop`,
`ugreen_syncbackup_tasks_delete`, `ugreen_syncbackup_tasks_check_name`,
`ugreen_syncbackup_tasks_check_paths`, `ugreen_syncbackup_logs_summary`,
`ugreen_syncbackup_logs_tasks`, `ugreen_syncbackup_logs_transfers`,
`ugreen_syncbackup_logs_operations`, `ugreen_syncbackup_pools`,
`ugreen_syncbackup_device`, and `ugreen_syncbackup_api_key` mirror the CLI
operations. The paginated tools take `page` / `size`; the task tools take
`taskId`.

## Notes

- **The app must be installed and running.** The domain calls the Sync &
  Backup app's own endpoints; on a NAS without the app the routes 404.
  App-presence verification is v2 work (retrofit, issue #40).
- **Two API generations.** The current app lists and controls tasks under
  `/v2/web/syncbackup/...`, while the task detail, logs, and Syncthing
  settings remain under `/v1/web/sync/...`. The v2 task list requires
  pagination; the SDK sends `page` and `size` on every call.
- **Task control is synchronous at the request level.** Start/stop answer
  success and the task's state changes on the next list/detail read. The
  SDK does not poll.
- **The task list and logs are empty on the test NAS**, so the `Task`,
  `Warning`, `TransferLog`, and `OperationLog` entry shapes are
  provisional; the read-only integration tests assert the request/response
  contract, not a populated record.
- **The integration tests are read-only** (`//go:build integration`):
  task control mutates a real backup schedule, so it is covered by the
  mock-based unit tests instead.
