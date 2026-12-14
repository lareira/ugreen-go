# syncbackup — API documentation

> **Status: landed (issue #26).** Sync & Backup app management end-to-end
> through the SDK, CLI, and MCP: settings and warnings, remote
> connections (list and create), sync/backup tasks (create, update, list,
> live progress, and control), task-name and path checks, storage pools,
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
| POST | `/v2/web/syncbackup/task/create` | Create a task (requires a connection id) |
| POST | `/v2/web/syncbackup/task/update` | Update a task |
| POST | `/v1/web/sync/<protocol>/connection/create` | Create a remote connection |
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
- `TaskRequest` / `ConnectionRequest` — the create/update bodies: the task
  name, local/remote paths, connection id, protocol, and optional
  schedule/backup-mode fields; the connection name, protocol, address,
  credentials, port, and note.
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
  `save_versions`, `limit_size`, `backup_mode`, `insert_ext_backup`). The
  list is empty on the test NAS, so the entry shape is provisional.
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
| `CreateTask(ctx, c, req)` | POST `/v2/web/syncbackup/task/create` | Returns the new task id; requires a connection id |
| `UpdateTask(ctx, c, taskID, req)` | POST `/v2/web/syncbackup/task/update` | Full replacement; `TaskRequestFromTask` + overlays give read-modify-write |
| `CreateConnection(ctx, c, protocol, req)` | POST `/v1/web/sync/<protocol>/connection/create` | Creates a remote connection; protocol is a validated lowercase segment |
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
must be non-empty, a path list must be non-empty with no blank paths, a
task creation needs a positive connection id (update accepts a stored 0
and preserves it), and a connection needs a valid lowercase protocol
segment and a name.

## Request bodies

- `POST /v2/web/syncbackup/task/create` — `{task_name, local_paths,
  remote_paths, connect_id, protocol, file_backup_type, sync_mode, …}`;
  the name and both path lists are required, and a configured connection
  is needed (without one the NAS answers 1014 "Connection error. Please
  recreate the connection"). Answers `{task_id}`. The SDK validates the
  connection id before sending on create; update does not require it.
- `POST /v2/web/syncbackup/task/update` — the same fields plus `id`; a
  full replacement, not a partial patch. An optional field left empty is
  omitted from the body, which clears it (the API does not preserve
  omitted fields).
- `POST /v1/web/sync/<protocol>/connection/create` — `{connect_name,
  protocol, ip, remote_user, remote_password, port, …}`; the protocol
  also selects the endpoint segment, which must be lowercase letters,
  digits, hyphens, or underscores (path separators and reserved
  characters are rejected).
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

Backup-version management
(`/v2/web/syncbackup/task/backup/version/list` and `.../delete`) and the
v1 task policy list (`/v1/web/sync/task/policy/list`, which answers 9999
"record not found" on the test NAS) are tracked in follow-up #67. Task
creation requires a configured connection; the test NAS has none, so
create/update are covered by the mock-based unit tests and documented as
needing a connection.

## CLI

```sh
ugreen syncbackup status
ugreen syncbackup connections list
ugreen syncbackup connections create --protocol rsync --name tf-rsync --ip 192.0.2.10
ugreen syncbackup tasks list [--page N --size N]
ugreen syncbackup tasks create --name tf-task --local-path /volume1/src --remote-path /volume1/dst --connect-id 1
ugreen syncbackup tasks update <taskID> --name tf-task --local-path /volume1/src --remote-path /volume1/dst
ugreen syncbackup tasks update <taskID> --set-local-path /volume1/src2 --add-local-path /volume1/src3
ugreen syncbackup tasks update <taskID> --add-local-path /volume1/src2 --rm-local-path /volume1/src
ugreen syncbackup tasks update <taskID> --set-week 1 --add-week 3 --rm-week 5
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

`tasks update` reads the current task and overlays only the flags you
pass (read-modify-write), so unexposed fields are preserved under the
full-replacement API. List fields edit incrementally (issue #10):
`--local-path` / `--remote-path` (or the generic `--set-local-path` /
`--set-remote-path`) replace the whole path list, while
`--add-local-path` / `--rm-local-path` (and the remote equivalents) edit
the current entries. The schedule's week list has the full flag group:
`--set-week` / `--add-week` / `--rm-week`. The list-edit helpers are
reusable by the remaining domains: every list field gets
`--set-<field>` / `--add-<field>` / `--rm-<field>`, and object lists
take `match=<field>=<value>[,<field>=<value>]` selectors on
`--rm-<field>`. `connections create`, `tasks create`, `tasks
update`, `tasks start`, `tasks stop`, and `tasks delete` accept
`--dry-run`, which previews the request body; the read-only commands
reject it. `connections create --dry-run` redacts the remote password.

## MCP tools

`ugreen_syncbackup_status`, `ugreen_syncbackup_connections_list`,
`ugreen_syncbackup_connections_create`,
`ugreen_syncbackup_tasks_create`, `ugreen_syncbackup_tasks_update`,
`ugreen_syncbackup_tasks_list`, `ugreen_syncbackup_tasks_get`,
`ugreen_syncbackup_tasks_start`, `ugreen_syncbackup_tasks_stop`,
`ugreen_syncbackup_tasks_delete`, `ugreen_syncbackup_tasks_check_name`,
`ugreen_syncbackup_tasks_check_paths`, `ugreen_syncbackup_logs_summary`,
`ugreen_syncbackup_logs_tasks`, `ugreen_syncbackup_logs_transfers`,
`ugreen_syncbackup_logs_operations`, `ugreen_syncbackup_pools`,
`ugreen_syncbackup_device`, and `ugreen_syncbackup_api_key` mirror the CLI
operations. The paginated tools take `page` / `size`. The update tool
requires only `taskId`; the other task fields are optional and are
overlaid on the current task (read-modify-write).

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
