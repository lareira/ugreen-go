# files — API documentation

> **Status: landed (issue #16).** File operations end-to-end through the
> SDK, CLI, and MCP: list, create, upload, download, move, copy, delete,
> and rename. The long-running move/copy operations return task handles
> polled via the desktop task list and blocked on with `Wait`.

## Endpoints

See the [endpoint inventory](../api.md#files) for the canonical list. The
filemgr endpoints live under **v2** (their paths carry the `/v2/`
prefix); the upload and the validator endpoints stay under v1. All
endpoints require auth headers except the download, which is
token-authenticated.

## Models

- `FileEntry` — one file or folder: `path`, `name`, `size`, `ext`,
  `file_type` (1 = folder, 0 = file), timestamps, owner, recycle status,
  permission mask, and the mount/network fields captured from the web UI.
  `IsDir()` reports whether the entry is a folder. The `icon` field is
  usually a string, but the NAS sends a number for some entries; it is
  decoded as the number's decimal text so `Icon` stays a string. The
  boolean flags (`is_quick_access`, `is_net_mount_point`,
  `is_livephoto`) accept booleans or `0`/`1` numbers (issue #84).
- `Volume` — a browsable volume of the file manager (`getVolumes`):
  `name`, `path`, `fs_type`, `free`/`used`/`all` (bytes), `describe`.
- `UploadMode` — the conflict mode of an upload: `UploadSkip` (0),
  `UploadOverwrite` (1), `UploadKeep` (3).

## Operations

| Function | Endpoint | Notes |
| --- | --- | --- |
| `List(ctx, c, path)` | POST `/v2/filemgr/getDirFileListV2` | Children of a directory; uses the web UI's captured request defaults |
| `CreateFolder(ctx, c, path)` | POST `/v2/filemgr/createFolder` | Returns the created entry; the parent must exist |
| `Move(ctx, c, src, dst)` | POST `/v2/filemgr/cpOrMvPath` | **Async** — returns a `*client.Task`; block with `Wait` |
| `Copy(ctx, c, src, dst)` | POST `/v2/filemgr/cpOrMvPath` | **Async** — returns a `*client.Task`; block with `Wait` |
| `Delete(ctx, c, paths, forever)` | POST `/v2/filemgr/delPaths` | Synchronous; `forever: false` goes to the recycle bin |
| `Rename(ctx, c, path, newName)` | POST `/v2/filemgr/rename` | Returns the renamed entry |
| `Upload(ctx, c, dir, name, data, mode)` | POST `/v1/filemgr/fileUploadV2` | Raw bytes, `ug-param` header |
| `Download(ctx, c, path)` | POST `/v2/filemgr/addPathsTask` → GET `/v2/filemgr/getDownloadToken` → GET `/v2/filemgr/downloadFile` | Returns the file bytes |
| `PathExists(ctx, c, path)` | POST `/v1/filemgr/pathExist` | |
| `Volumes(ctx, c)` | GET `/v1/filemgr/getVolumes` | Browsable volumes |
| `PathFreeSize(ctx, c, path)` | POST `/v1/filemgr/getPathFreeSize` | Free bytes |
| `DeterminePath(ctx, c, path)` | GET `/v1/filemgr/determinePath` | Canonical path |

All functions validate their required fields with the `validate` package
(issue #8) before any request is sent.

## Async operations

Move and copy are asynchronous: the NAS answers `cpOrMvPath` with a
`task_id` and performs the operation in the background. The SDK returns a
`*client.Task` handle polled via the desktop task list
(`client.NewTaskList` — the real NAS has no per-task status endpoint for
file tasks). Callers either block on completion with `Wait` (returning
the task's result, or a `*client.TaskFailedError` on failure) or poll
explicitly with `Status`. The CLI and MCP tools block via `Wait`.

The desktop task list reports **numeric** statuses: 3 = completed
(`is_completed: true`); 0/1/2/4 are inferred as pending/running/paused/
failed. `client.TaskListStatus` maps them to the string constants
(`TaskRunning`/`TaskSuccess`/`TaskFailed`); unknown values map to
`TaskRunning` (non-terminal, so `Wait` keeps polling). File tasks are
`type` 1 (copy) and 2 (move).

## CLI

`ugreen files list|create|move|copy|delete|rename|upload|download`. Paths
are NAS paths (`/volume1/...`). `upload` takes a local `--file` and a
destination `--dir` (with `--mode overwrite|skip|keep`); `download` takes
`--path` and an optional `--out` (stdout without it). `delete` is
repeatable (`--path`), and `--forever` skips the recycle bin. Mutating
commands accept `--dry-run` and `-o json`; move and copy block on the
task.

## MCP tools

`ugreen_files_list`, `ugreen_files_create`, `ugreen_files_move`,
`ugreen_files_copy`, `ugreen_files_delete`, `ugreen_files_rename`,
`ugreen_files_upload`, `ugreen_files_download`. Upload and download carry
the file contents as base64 (large files make large tool results); move
and copy wait for the task.

## Notes

- The upload `uuid` is client-side: the web UI sends
  `<task-uuid>_<md5-of-name>`, but any unique string works (verified
  against the real NAS).
- The download's final request carries **no auth headers** — it is
  authenticated by the query token (verified against the real NAS).
- Moving a path onto itself answers **1321** "File source and destination
  cannot be the same"; a download token issued for the wrong parameters
  answers **1301** "Access not allowed" (both captured).
- The `files` package models folders, not shared-folder creation (the
  shares domain, S2+). Integration tests create their test folder
  directly under the volume root.
