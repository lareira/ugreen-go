# downloads — API documentation

The Download Center: queue a URL for the NAS to fetch, list running and
finished tasks, read the target directory and transfer rates, and remove
tasks. The app is an optional one (`com.ugreen.downloadmgr`); when it is not
installed, its endpoints answer 404. The SDK wraps that 404 with the app
prerequisite ("the Download Center app ... is not installed or
unavailable") while keeping `*client.NotFoundError` reachable through
`errors.As` (issue #85).

The reconstruction follows the [`metaneutrons/ugos-cli`][ugos-cli]
download-center notes: the read side was verified there against a live NAS,
and this repo's env-gated integration tests are the live verification step.
The reconstruction's Rust client routes the listings and `deleteTask`
through its encrypted-transport helper and labels the write side less
verified; its [encryption notes][ugos-encryption] explain that UGOS only
wraps requests when the connection is **not** HTTPS. This SDK speaks HTTPS
and sends plain requests, as the web UI does there. The write endpoints
(`add` and `deleteTask`) are not yet live-verified by this repo.

[ugos-cli]: https://github.com/metaneutrons/ugos-cli/blob/main/docs/api-downloadcenter.md
[ugos-encryption]: https://github.com/metaneutrons/ugos-cli/blob/main/docs/api-encryption.md

## Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/v1/downloadCenter/download/getPath` | Configured target directory and free space |
| GET | `/v1/downloadCenter/download/globalSpeed` | Aggregate rates and task counts |
| GET | `/v1/downloadCenter/download/getListV3` | Running tasks; paged |
| GET | `/v1/downloadCenter/complete/getListV2` | Finished tasks; paged |
| POST | `/v1/downloadCenter/download/add` | Queue a URL, **multipart/form-data** |
| POST | `/v1/downloadCenter/download/checkLinks` | Test a URL without queueing it (not exposed) |
| DELETE | `/v1/downloadCenter/download/deleteTask` | Remove a task; query string |

## Models

- **Path** (`data` of `getPath`): `path`, `path_display`,
  `path_is_validity`, and `available_size` (free bytes).
- **Speed** (`data` of `globalSpeed`): `download_speed` and `upload_speed`
  (bytes/s), `downloading_num`, and `completed_num`.
- **Task** (`data.result[]` of both listings): `id` (numeric, used by
  delete), `task_id` (string), `download_file_name`, `download_url`,
  `save_dir`, `total_size`, `uname`, and `link_type`. A running task adds
  `downloaded_size`, `download_speed`, `task_status`, `plan` (percent),
  `remaining_time`, `error_code`, `created_at`, `ext`, and `index`; a
  finished one adds `download_completed_time`, `uploaded_size`,
  `seeding_status`, and `is_zip_mode`. A non-zero `error_code` is a failure
  (9 appears for a URL the NAS cannot reach); a finished task has a non-zero
  `download_completed_time`. UGOS also reports `ext` and `index` on running
  tasks; their wire types were not verified, so the SDK leaves them
  intentionally unmodeled and ignores them.

Both listings wrap the array with `{result, total}`. `result` is **null
rather than `[]`** when a page holds no tasks, so the SDK treats a null
result as an empty page. The listings paginate with `page` and `limit`; the
SDK requests a page size of 500 and follows the pages until the reported
total is reached.

## Operations

- `downloads.Target(ctx, c)` — the configured target directory and its free
  space.
- `downloads.GlobalSpeed(ctx, c)` — aggregate rates and task counts.
- `downloads.Status(ctx, c)` — `Target` and `GlobalSpeed` together.
- `downloads.List(ctx, c)` — every running task, all pages.
- `downloads.Completed(ctx, c)` — every finished task, all pages.
- `downloads.All(ctx, c)` — the running tasks followed by the finished ones.
- `downloads.Add(ctx, c, url, saveDir)` — queue a URL and return a
  `*client.Task`. `saveDir` defaults to the configured target path. The
  operation is asynchronous; `task.Wait(ctx)` blocks until the task finishes
  and returns a `*client.TaskFailedError` when it failed.
- `downloads.Remove(ctx, c, id, deleteFile, running)` — delete a task by its
  numeric `id`. `deleteFile` also removes the fetched file; `running` marks
  the task as in flight (`is_download: true`) rather than finished. This
  write endpoint follows the reconstruction and is not yet live-verified by
  this repo's tests.

## CLI

`ugreen downloads status|list|add|remove`. `status` prints the target
directory, free space, rates, and counts; `list` prints the running tasks
then the finished ones; `add <url> [--dir]` queues the download and waits
for the task; `remove <id> [--delete-file] [--running]` takes the numeric
id, not the `task_id` string.

## MCP tools

`ugreen_downloads_list`, `ugreen_downloads_status`,
`ugreen_downloads_add`, `ugreen_downloads_remove`. `add` waits for the
task and returns a failure result when the download failed; `remove`
takes the numeric id and the two flags above.

## Notes

- **`add` is multipart, not JSON.** Its fields are `is_batch` (`"false"`),
  `save_dir`, and `download_url`. A JSON body fails with a misleading
  `1302, Path does not exist`.
- **The add response is not pinned by a capture.** It may carry an `id` or
  `task_id`, and it may be null. The SDK parses those two fields when they
  are present and otherwise finds the queued task in the listings by its
  URL. The task handle's `ID` is the `task_id`, else the numeric `id`, else
  the URL.
- **`Wait` polls both listings.** The task may not appear on the first
  poll, and a fast download can move straight to the finished list; a
  missing task is treated as running, not as a failure.
- **Delete by numeric `id`.** Passing the `task_id` string answers `9999`.
- **The download center is optional.** When the app is not installed the
  endpoints answer 404; the integration tests skip in that case.
