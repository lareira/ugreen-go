# recyclebin — API documentation

> **Status: landed (S10, issue #25).** The wire contract follows the
> Recycle Bin app (`com.ugreen.filetrash`) and the file manager's bundle,
> checked against a live NAS (UGOS 1.17.0.0095) and the ugos-cli
> reconstruction.

## What a bin is

A recycle bin is a `#recycle` folder inside a shared folder
(`/volume1/docs/#recycle`) or a home directory (`/home/name/#recycle`). Each
share and each user has a switch. A deleted file keeps its path below
`#recycle` and carries `dtime` (when it was deleted) and
`remaining_del_time` (until the automatic cleanup).

The three roots are `root_type` 2 (the signed-in account's own bin), 3 (the
shared folders' bins), and 4 (the user folders' bins).

## Endpoints

All endpoints require auth headers and administrator rights for the bin list.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/filemgr/getRecycleConf` | The desktop and folder switches |
| POST | `/v1/filemgr/setRecycleConf` | Change one switch per call (`desktop_recycle` or `dir_recycle`) |
| GET | `/v2/filemgr/getRecycleList` | Share and user bins (`recycle_shares`, `recycle_users`) |
| POST | `/v1/filemgr/switchRecycle` | `{path, status, allow_only_admin_recycle?}` |
| POST | `/v2/filemgr/getDirFileListV2` | List a bin with `is_access_recycle: true` |
| POST | `/v1/filemgr/restoreRecycle` | Restore `{paths}` to where they were deleted from |
| POST | `/v1/filemgr/emptyRecycleBin` | Empty `{paths}` or a whole root (`{paths: [], root_type}`) |
| POST | `/v2/filemgr/delPaths` | Permanent delete with `{paths, forever: true}` |
| GET | `/v1/filemgr/taskPlanList` | Cleanup plans (`result`) |
| GET | `/v1/filemgr/shares` | Plan targets (`?is_dynamic=false&is_timer=false`) |
| POST | `/v1/filemgr/addPlan` | Create a plan |
| POST | `/v1/filemgr/editScheduledTask` | Replace a plan (body carries `id`) |
| DELETE | `/v1/filemgr/rmPlan?id=` | Delete a plan |

## Models

- **Settings** — `desktop_recycle`, `dir_recycle`.
- **Bin** — `name`, `path`, `recycle_path`, `recycle_path_exist`, `status`,
  `share_id` (0 for a user), `user_id` (0 for a share),
  `allow_only_admin_recycle`, `recycle_not_empty`,
  `empty_recycle_task_id`, `dynamic_cleaning_day` (`interval`,
  `interval_unit`), `next_cleaning_time`, `remaining_del_time`.
- **File** — `path`, `name`, `size`, `file_type` (0 file, 1 folder),
  `dtime`, `remaining_del_time`, `owner`, `uid`, `mtime`.
- **Plan** — `id`, `task_name`, `default_task_name`, `cleaning_type`,
  `is_select_all`, `shares`/`users`, `first_run_time`, `interval`,
  `interval_unit`, `dynamic_task_time`, `next_time`.
- **Choices** — `share` and `user` targets (`{id, name}`).

## Operations

The SDK exposes `Config`, `SetConfig`, `Bins`, `Find`, `Switch`, `InRecycle`,
`List`, `ListAt`, `Restore`, `Empty`, `EmptyPlace`, `DeleteForever`, `Plans`,
`PlanChoices`, `AddPlan`, `EditPlan`, and `RemovePlan`.

`Config` **reads** the two switches and `SetConfig` **changes** them. The
CLI and MCP follow their action names, so `recycle status` /
`ugreen_recycle_status` read the switches, while `recycle config` /
`ugreen_recycle_config` is the setter (its `desktop`/`folder` arguments
are the new values; calling it with neither is rejected with an error).

- `List(PlacePersonal|PlaceCommon|PlaceUsers)` lists the bins of a root;
  `ListAt(path)` lists one folder inside a bin. `ListAt` refuses a path
  without a `#recycle` component.
- `Restore`, `Empty`, `DeleteForever`, and `EmptyPlace` perform destructive
  actions. `Empty`, `EmptyPlace`, and `DeleteForever` require `force`, and
  every path must be inside a `#recycle` folder: the same call on a live path
  would delete live files.
- `Switch` refuses to turn off a non-empty bin without `force`, because what
  UGOS does to the files is not known.
- `AddPlan` refuses a new plan while an all-bins plan exists (UGOS answers
  **1359**, "A system-wide cleanup plan already exists; new plans cannot be
  created"). `EditPlan` can change that plan.

## CLI

`ugreen recycle status|list|files|restore|empty|delete|enable|disable|
config|plan {list,choices,add,edit,remove}`. `status` reads the switches;
`config` sets them with `--desktop` and `--folder` (1 on, 0 off; an omitted
flag is left unchanged). `list` lists the share and user bins, and `files`
lists one bin (or a root's bins with `--place personal|common|users`).
`restore <path>...` puts files back; `empty` and `delete` are permanent and
require `--force`; `enable`/`disable` switch a bin and take `--force` when
it still holds files. `plan add`, `plan edit`, and `plan remove` manage the
cleanup plans.

## MCP tools

`ugreen_recycle_status`, `ugreen_recycle_config`, `ugreen_recycle_bins`,
`ugreen_recycle_files`, `ugreen_recycle_restore`, `ugreen_recycle_empty`,
`ugreen_recycle_delete`, `ugreen_recycle_switch`,
`ugreen_recycle_plans`, `ugreen_recycle_plan_choices`,
`ugreen_recycle_plan_add`, `ugreen_recycle_plan_edit`,
`ugreen_recycle_plan_remove`. As in the CLI, `status` reads and `config`
writes; the destructive tools require `force`, and every path must be
inside a `#recycle` folder.

## Notes

- `getRecycleList` is a **v2** path. The v1 path answers success with an empty
  object.
- `setRecycleConf` takes one key per call; the SDK sends one request per
  changed switch and reads the settings back.
- The listing's `is_access_recycle: true` is what makes UGOS show `#recycle`;
  it goes through the same `/v2/filemgr/getDirFileListV2` as the Files app.
- The list is administrator-only; other accounts get an access error.
- Cleanup plans: type `1` deletes files older than `interval` days, every day
  at `dynamic_task_time` (its first run is `interval` days from now). Type `2`
  empties the bins every `interval` days (`interval_unit` 4) or months (5)
  from `first_run_time`, which must be in the future. `interval` is 1 to 365.
- What disabling a bin does to its files, and how a restore treats a taken
  name, are not known.
