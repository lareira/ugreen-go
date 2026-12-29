# UGOS Pro API — Endpoint Inventory

Base URL: `https://<host>:9443/ugreen/` (version-less). Every endpoint
path carries its API version prefix — `/v1/...`, `/v2/...`, or the Photos
app's `/v5/...` — so the version of an endpoint is readable where it is
declared, and the wire path keeps a 1:1 match with the real NAS (captured
traffic carries `/ugreen/v1/`, `/ugreen/v2/`, and `/ugreen/v5/`).

Response envelope: `{"code": 200, "msg": "success", "data": {...}, "time": ...}`,
with an optional `debug` field on errors. `time` is the server's per-request
elapsed time in **seconds** (a float, e.g. `0.000471424`), not a Unix
timestamp. Pagination via `page` / `page_size` query parameters.

> **Status: auth + system + users + groups + shared folders + volumes + files + apps + Sync & Backup + Logs + Snapshots + Downloads + Photos landed (S1/S2/S3/S6/S7/S8/S9/S11).** The auth endpoints below were
> captured from the web UI; `/v1/verify/check`, `/v1/verify/login`,
> `/v1/verify/heartbeat`, `/v1/verify/is_login`, and `/v1/verify/logout` are
> additionally verified against a real NAS (UGOS Pro 1.17.0.0095) with the
> client's login handshake, heartbeat probe, session check, and logout.
> The system endpoints — `/v1/sysinfo/machine/common`, `/v1/firmware/version/is_new`,
> `/v1/firmware/status`, and `/v1/taskmgr/stat/get_all` — were captured from the
> web UI (Control Panel and Task Manager) and verified against the same
> NAS with the `system` package (issue #12). The volume endpoints —
> `/v1/storage/volume/list`, `/v1/storage/volume/name`,
> `/v1/storage/volume/createWithPool`, `/v1/storage/volume/delete`, and
> `/v1/storage/volume/spaceUsage` — were captured from the web UI (Storage
> Manager) and verified against the same NAS with the `volumes` package
> (issue #17). The file endpoints — the v2 filemgr operations, the v1
> upload and validators, and the desktop task list/count — were captured
> from the web UI (Files app) and verified against the same NAS with the
> `files` package (issue #16). The app endpoints — the v1 App Center
> operations and the workflow-state poller — were captured from the web UI's
> App Center and implemented against the same NAS with the `apps` package
> (issue #19). The Sync & Backup endpoints — the app's settings, warnings,
> connections, tasks (v2 list + v1 detail), task control, task-name/path
> checks, storage pools, transfer/operation logs, and Syncthing device
> settings — were discovered from the app's web bundle, called against the
> same NAS (Sync & Backup 1.19.0.0058), and implemented with the
> `syncbackup` package (issue #26). The Log Center endpoints —
> `/v1/log/query`, `/v1/log/usersandmodules`, and `/v1/log/export` — follow
> the Log Center's web bundle as recorded below and are implemented with
> the `logs` package (issue #21); the env-gated integration tests are the
> live verification step. The user endpoints — the Control Panel's User
> Management list, detail, create, edit, delete, and the name/password
> validators — were captured from the web UI and verified against the same
> NAS with the `users` package (issue #13). The group endpoints — the
> Control Panel's group list, detail, create, edit, and delete — follow the
> web UI's User Group bundle and are implemented with the `groups` package
> (issue #14); the env-gated integration tests are the live verification
> step. The shared-folder endpoints — the file manager's share list,
> settings, create/update/delete, and per-path access list — follow the
> file manager's share bundle and are implemented with the `shares` package
> (issue #15); the env-gated integration tests are the live verification
> step. The network endpoints — the control panel's interface list and
> update, general settings, default gateways, and the IPv6 nominee —
> follow the Network web bundle and the `ugos-cli` network implementation
> (read against a live NAS on UGOS 1.20) and are implemented with the
> `network` package (issue #20); the env-gated integration tests are the
> live verification step. The filesystem-snapshot endpoints — the
> REST-shaped `/v1/snapshot/snapshot` path, its clone, and the folder
> listings — follow the `metaneutrons/ugos-cli` reconstruction (a HAR
> capture plus the app's bundles, verified against a live NAS on
> 2026-08-19) and are implemented with the `snapshots` package (issue
> #22); the env-gated integration tests are the live verification step. The
> download-center endpoints — the target directory, global speed, running/
> finished listings, multipart add, and query-string delete — follow the
> `metaneutrons/ugos-cli` reconstruction (read side verified there against a
> live NAS) and are implemented with the `downloads` package (issue #23);
> the write endpoints are not yet live-verified by this repo, and the
> env-gated integration tests are the live verification step.
> The rest of the inventory is
> populated as endpoints are captured and verified; each entry is added
> together with its delivery slice and its per-domain doc in
> [docs/domains/](domains/).

## Auth

| Method | Path | Slice | Notes |
| --- | --- | --- | --- |
| POST | `/v1/verify/check` | S1 | Returns the RSA-2048 public key in the `X-Rsa-Token` response header (base64 PEM, label `RSA PUBLIC KEY` with PKIX DER) |
| POST | `/v1/verify/login` | S1 | `{username, password: base64(RSA-PKCS1v1.5(password))}` → `{token, token_id, public_key, auth_type: "header", ...}` |
| GET | `/v1/verify/is_login` | S1 | Session check; requires auth headers |
| GET | `/v1/verify/heartbeat` | S1 | Public; no auth headers |
| PUT | `/v1/verify/logout` | S1 | Ends the session; requires auth headers |

The login request body carries **only** `username` and `password` — the web
UI sends no other fields (captured from UGOS Pro 1.17.0.0095). The login
response's `data` carries many more fields than the four listed (model,
network info, flags); the client decodes the four it needs.

`GET /v1/verify/is_login` answers with the user's profile data
(`wallpaper`, `avatar`, `need_bind`, `support_biometric`); clients only
check the envelope code. A revoked or expired session answers 1024
("Login has expired, please login again!"), a missing token 1010 ("Token
cannot be empty!"). `PUT /v1/verify/logout` answers with an empty `data`
object and revokes the session: subsequent requests with the same token
fail with 1024.

## System

Read-only system operations (issue #12), captured from the web UI's
Control Panel and Task Manager and verified against a real NAS (UGOS Pro
1.17.0.0095). All endpoints require auth headers.

| Method | Path | Slice | Notes |
| --- | --- | --- | --- |
| GET | `/v1/sysinfo/machine/common?basic=1` | S1 | Device identity + hardware inventory (`common` + `hardware` sections) |
| GET | `/v1/firmware/version/is_new` | S1 | Current + published firmware version, `has_version` |
| GET | `/v1/firmware/status?check=0` | S1 | Firmware version + update process state, `remote_base` = available update |
| GET | `/v1/taskmgr/stat/get_all` | S1 | Live readings: CPU, memory, network, disk, volume, fans |

`/v1/sysinfo/machine/common` answers with two sections: `common` (nas_name,
model, serial, mac, system_version, run_time, last_turn_on_time, beta,
product_series, model_series) and `hardware` (cpu, mem, net arrays; ups,
usb, gpu are null on the test NAS). The `basic=1` query is what the web
UI sends.

`/v1/firmware/version/is_new` encodes versions as integers:
`current_version` 117000095 = 1.17.0.0095, `publish_version` 119010126 =
1.19.1.0126 (major·10⁸ + minor·10⁶ + patch·10⁴ + build; `system.VersionString`
formats them). `has_version` reports whether an update is available.

`/v1/firmware/status` reports the current version as a string, whether an
update is running (`running`, `process` percent), the update state
(`current_stat`, `current_stage`, `retry`, `error_code`/`error_msg`), and
`remote_base` — the available update (versionName, versionNo, size,
status, desc, pubtime) or null. The `check=0` query is what the web UI
sends.

`/v1/taskmgr/stat/get_all` answers with an `overview` snapshot (cpu
used_percent + temp, mem used_percent, net send/recv rates, disk and
volume used_percent + rates, cpu_fan/device_fan speeds), the memory
`structure` (total/used/free/share/cache bytes), and per-category history
series (series/max/avg) used by the web UI's charts. The SDK models the
overview and the memory structure; the history series and the overview's
gpu samples (no GPU on the test NAS) are not modeled.

## Users

Local-account management (issue #13), captured from the web UI's Control
Panel (User Management) and verified against a real NAS (UGOS Pro
1.17.0.0095). All endpoints require auth headers. The list and detail
endpoints carry `api-version: 2`, as the web UI sends.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/user/list?reverse=false` | List users (`data.list`) |
| GET | `/v1/user/uid/{uid}` | One user (`data` is the user object) |
| POST | `/v1/user/create` | Create a user; answers `{result: uid}` |
| POST | `/v1/user/edit` | Update a user (full replacement; body carries `uid`) |
| DELETE | `/v1/user/delete` | Delete users; body is `[uid, ...]` with the sealed password header |
| POST | `/v1/user/name/check` | Username availability validator (`{name}`) |
| POST | `/v1/user/rule/password` | Password-policy validator (`{username, password: sealed}`) |

A user carries `uid`, `ugreen_no`, `username`, `role` (`admin` or
`users`), `email` (masked on read, e.g. `s****e@example.com`),
`description`, `groups` (`[{gid, name}]`), `enable_home_dir`,
`deny_change_pwd`, `dir_quota`/`unit`, `expire_time`/`expire_date`,
`is_expired`, and the `otp_info` section. The password field is always
empty in responses.

`POST /v1/user/create` takes `{username, password, email, description,
role, groups: [{name}], enable_home_dir, deny_change_pwd, dir_quota,
unit}`. The password is RSA-sealed with the key from `POST
/v1/verify/check` (not the session key). The SDK validates the username through
`POST /v1/user/name/check` and the password through
`POST /v1/user/rule/password` before submitting. Create omits the expiry fields, so the NAS defaults them
(unlimited). A duplicate username answers **1007** "Username already
exists, please enter another name!" — the same code the name validator
returns.

`POST /v1/user/edit` is a **full replacement**: the web UI sends every
editable field back, with `uid`, the optional sealed `password`, and
`expire_time`/`expire_date`. Read the current user and overlay only the
fields being changed (read-modify-write) so unexposed fields are preserved.

`DELETE /v1/user/delete` takes a JSON array of uids (`[1001]`) and the
current user's password RSA-sealed into `X-CurPass-Token` (the web UI
sends only that header for user deletion — unlike volume deletion, no
`X-Cloud-Token`). A wrong password answers 1115. The SDK seals the login
password automatically (`client.SealCurrentPassword`); callers do not
pass it.

The NAS masks email addresses on read. The list/detail response may also
carry `email_encrypted`; the SDK does not decrypt it, and a
read-modify-write update sends back the masked `email` value unchanged,
exactly as the web UI does for another user's form.

## Groups

Local user-group management (issue #14): create, read, update, delete, and
list the administrator-created groups, with membership that references
local users. The endpoint names and payloads follow the Control Panel's
User Group bundle; the env-gated integration tests are the live
verification step. All endpoints require auth headers.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/group/list?reverse=false` | List groups (`data.list`) |
| GET | `/v1/group/info/{gid}` | One group (`data` is the group object) |
| POST | `/v1/group/create` | Create a group; answers `{result: gid}` |
| POST | `/v1/group/edit` | Update a group (full replacement; body carries `gid`) |
| DELETE | `/v1/group/delete` | Delete groups; body is `[gid, ...]` |

A group carries `gid`, `groupname`, `description`, `users`, and `utime`
(Unix seconds). The list's `users` is `null` for a group with no members,
otherwise `[{name, uid}]`; the detail reports only `groupname`,
`description`, and members as `[{name}]`, so `groups.Get` fills in the
requested gid. Built-in groups (`admin`, `users`, `ughomeusers`) are not
listed, though a user's own `groups` names them.

`POST /v1/group/create` takes `{groupname, description, users: [{name}]}`.
The name is 1 to 64 characters, not only digits, not `root`, `admin`,
`administrator`, or `none` (any case), and has no leading `-` or
surrounding spaces; the description is at most 64 characters. The SDK
validates those rules before sending. An unknown member name answers
**9999** "Failed to operate". The NAS assigns and returns the new gid.

`POST /v1/group/edit` is a **full replacement** of the name, description,
and whole member list (`users: [{name}]`), with `gid`. Read the current
group and overlay only the fields being changed (read-modify-write) so the
members you did not name are preserved.

`DELETE /v1/group/delete` takes a JSON array of gids (`[1000]`) and answers
an empty data object. It is not password-protected (unlike user and volume
deletion).

## Shared folders

Shared-folder management (issue #15): create, read, update, delete, and list
the top-level folders UGOS offers to the network, plus the per-path access
rules that reference local users and groups. The endpoint names and
payloads follow the file manager's share bundle; the env-gated integration
tests are the live verification step. All endpoints require auth headers.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/filemgr/getShareList` | List shares (`data.result`) |
| GET | `/v1/filemgr/getShareFolderInfo?id={id}` | One share's settings |
| POST | `/v2/filemgr/createShareFolder` | Create a share; answers the new share |
| POST | `/v1/filemgr/updateShareFolderInfo` | Update settings (nested body) |
| DELETE | `/v2/filemgr/delSharedFolder?path={path}` | Delete a share, password-protected |
| GET | `/v2/filemgr/pathAcl?path={path}` | Access rules of a share path |
| POST | `/v1/filemgr/modifyPathAlc` | Change access rules |

A share carries `id`, `name`, `path` (e.g. `/volume1/media`),
`filesystem`, `owner`, `time_backup`, `ctime`, and `mtime`. Its settings
add `volume` (e.g. `/volume1`), `quota` and `unit` (0 = MB, 1 = GB, 2 = TB;
0 quota means no limit), `data_check`, `network_places_hide`,
`no_permission_hide`, and `encrypt_status`.

`POST /v2/filemgr/createShareFolder` takes the web UI's flat body:
`{volume, name, quota, unit, data_check, network_places_hide,
no_permission_hide, permissions: [{type, name, permission_mask, is_admin}],
enable_recycle, allow_only_admin_recycle, open_encrypt,
encrypt_session_id}`. The share name is 1 to 80 characters, not
`personal_folder`, `homes`, or `home` (any case), and has no leading `@`,
slash, or surrounding spaces. The SDK validates those rules, the volume,
the quota, and the unit before sending. Initial permissions reference local
users and groups by name.

`POST /v1/filemgr/updateShareFolderInfo` takes `{id,
set_share_folder_info: {data_check, name, network_places_hide, quota,
volume, unit}, permissions: [], no_permission_hide}`. `no_permission_hide`
goes **beside** the settings, not inside them; a body with the settings at
the top level is accepted and changes nothing. The SDK exposes it as
read-modify-write (`UpdateRequestFromInfo` + `Update`).

`GET /v2/filemgr/pathAcl?path=` answers `{acls: [group],
no_permission_hide, total_users}`. Each group has `name`, `gid`,
`permission_mask`, `select_permissions`, `parent_permissions`, and its
`users`; each user has `username`, `uid`, `is_admin`, and the same three
masks. `select_permissions` is what is set on the path (`-1` = nothing);
`permission_mask` is the effective access. A group with no members is not
listed. `POST /v1/filemgr/modifyPathAlc` takes `{path, permissions: [{type,
name, permission_mask, is_admin}]}` and changes only the entries named.
`type` is `user` or `group`. The web UI writes the masks `0` (none), `4`
(read), `7` (read and write), and `-1` (inherit); it reads `5` as read and
`6` as read and write. UGOS keeps the administrators group at read and
write.

`DELETE /v2/filemgr/delSharedFolder?path=` takes the share's absolute path
and the current user's password RSA-sealed with a fresh key from `POST
/v1/verify/check` in `X-CurPass-Token`. A wrong password answers **1115**
(`client.CodeBadPassword`). The share and everything in it is deleted. The
SDK seals the login password automatically (`client.SealCurrentPassword`).

## Volumes

Volume/storage management (issue #17), captured from the web UI's Storage
Manager and verified against a real NAS (UGOS Pro 1.17.0.0095). All
endpoints require auth headers.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/storage/volume/list` | List volumes |
| GET | `/v1/storage/volume/name` | Next auto-generated volume name (e.g. "Volume 2") |
| POST | `/v1/storage/volume/createWithPool` | Create a volume on a storage pool (synchronous) |
| POST | `/v1/storage/volume/delete` | Delete a volume (password-protected) |
| GET | `/v1/storage/volume/spaceUsage` | Per-volume space usage breakdown |

`GET /v1/storage/volume/list` answers with a `result` array of volumes, each
carrying `name` (volume1), `label` (Volume 1), `device`
(`/dev/mapper/ug_..._pool1-volume1`), `filesystem` (ext4, btrfs), `uuid`,
`health`, `hostname`, `total`/`used`/`available` (bytes), `hascache`/
`cachename`, `mntpath`/`mntpaths`, `poolname`, `status`, `describe`,
`space_alert_percent`, `ready_to_use`, `is_home`, and `cache_mode`.

`POST /v1/storage/volume/createWithPool` creates a volume **synchronously**:
the request body is `{pool, storage: {size, filesystem}}` (e.g. `{"pool":
"pool1", "storage": {"size": "17GB", "filesystem": "ext4"}}`) and the
response data is empty — the volume appears in the list once formatting
completes. The web UI calls `GET /v1/storage/volume/name` when the
create-volume dialog opens, to prefill the name field.

`POST /v1/storage/volume/delete` is **password-protected**: the request body
is `{name: <device>}` and the current user's password is RSA-sealed and
sent in the `X-CurPass-Token` and `X-Cloud-Token` headers. The password
is sealed with a **fresh key from `POST /v1/verify/check`** — the web UI
re-fetches it per operation, and a password sealed with the session key
answers 1006 "Password decryption failed!". A wrong password answers
**1115** "Incorrect password. Operation failed" (debug: "Authentication
failure"). The SDK seals the login password automatically
(`client.SealCurrentPassword`). The delete is **asynchronous**: the request answers success
and the volume disappears from the list shortly after; a second delete
while one is in progress answers 9999 "Operation failed" (debug:
"volume ... already deleting").

`GET /v1/storage/volume/spaceUsage?poolName=...&volumeName=...` answers with
the volume's space breakdown: `total`, `available`, `share_size`,
`snapshot_size`, `lun_size`, `other_size`, and `finished` (whether the
breakdown is complete).

## Files

File operations (issue #16), captured from the web UI's Files app and
verified against a real NAS (UGOS Pro 1.17.0.0095). The filemgr
endpoints live under **v2** (their paths carry the `/v2/` prefix); the
upload and the validator endpoints stay under v1. All endpoints require
auth headers except the download, which is token-authenticated.

| Method | Path | Notes |
| --- | --- | --- |
| POST | `/v2/filemgr/getDirFileListV2` | List the children of a directory |
| POST | `/v2/filemgr/createFolder` | Create a folder (parent must exist) |
| POST | `/v2/filemgr/cpOrMvPath` | Move/copy paths — **async task** |
| POST | `/v2/filemgr/delPaths` | Delete paths (synchronous) |
| POST | `/v2/filemgr/rename` | Rename a path |
| POST | `/v1/filemgr/fileUploadV2` | Upload a file (raw bytes) |
| POST | `/v2/filemgr/addPathsTask` | Download step 1: register a path, get a task uuid |
| GET | `/v2/filemgr/getDownloadToken` | Download step 2: exchange the uuid for a download token |
| GET | `/v2/filemgr/downloadFile` | Download step 3: the file bytes (token-authenticated, **no auth headers**) |
| POST | `/v1/filemgr/pathExist` | Does a path exist? |
| GET | `/v1/filemgr/getVolumes` | Browsable volumes |
| POST | `/v1/filemgr/getPathFreeSize` | Free bytes of a path |
| GET | `/v1/filemgr/determinePath` | Canonical path of a path |
| GET | `/v1/desktop/task/list` | Desktop task list (numeric statuses) |
| GET | `/v1/desktop/task/count` | Task counts by state |

`POST /v2/filemgr/getDirFileListV2` takes the web UI's captured request
(`{limit: 2000, page: 1, is_shield_recycle: false, data_type: 0,
left_no_page_show: false, left_count: 5000, sort_type: 2, reverse: true,
intranet_share_id: 0, permission: 0, path, version: 1, operate: 0}`) and
answers `{left_tree, right_files: {status, total, files: [FileEntry]},
status}`. A `FileEntry` carries `path`, `name`, `size`, `ext`,
`file_type` (1 = folder, 0 = file), `ctime`/`mtime`/`atime`, `owner`,
`uid`, `recycle_status`, `permission_mask`, `is_quick_access`, `type`,
`icon`, `intranet_share_id`, `mount_point_type`, `is_net_mount_point`,
`mount_type`, `is_livephoto`, `alisa_name`, `name_suffix`, `id`,
`navigation_path`, `error_state`, `cid`, and `net_disk_name`.

`POST /v2/filemgr/createFolder` takes `{path, no_recursive_creation:
true}` and answers with the created `FileEntry`.

`POST /v2/filemgr/cpOrMvPath` takes `{dst, src: [paths], action_type: 0,
type, intranet_share_id: 0}` — `type: true` moves, `false` copies — and
answers `{path: "", task_id: "<uuid>"}`: the operation is **asynchronous**
and its progress is observed through the desktop task list. Moving a path
onto itself answers **1321** "File source and destination cannot be the
same".

`POST /v2/filemgr/delPaths` takes `{paths: [...], forever: bool}` and
answers `{result: ""}` synchronously. `forever: false` sends the paths to
the recycle bin.

`POST /v2/filemgr/rename` takes `{path, new_name}` and answers with the
renamed `FileEntry` (carrying the new path).

`POST /v1/filemgr/fileUploadV2` sends the **raw file bytes** with
`Content-Type: application/octet-stream`, `Content-Disposition:
attachment; filename="<encodeURIComponent(name)>"`, and the upload
parameters in the `ug-param` header: `JSON.stringify({uuid, file_name,
action_type, size, current_size, resume: true, dir, change_time,
is_live_photo: false, first_request, begin_size})`. `action_type` is the
conflict mode: 0 = skip, 1 = overwrite (cover), 3 = keep (save). The
`uuid` is client-side (`<task-uuid>_<md5-of-name>` in the web UI; any
unique string works — verified). The response is `{result: ""}`.

The download flow has three steps: `POST /v2/filemgr/addPathsTask` with
`{paths: [{path, intranet_share_id: 0}]}` answers `{result: task_uuid}`;
`GET /v2/filemgr/getDownloadToken?task_uuid=...&intranet_share_id=0&coding=true&is_livephoto=false`
answers `{dl_token, dl_url}`; `GET /v2/filemgr/downloadFile?token=<dl_token>`
returns the file bytes. The last step carries **no auth headers** — the
download is authenticated by the query token (verified). A token issued
for the wrong parameters answers **1301** "Access not allowed".

`GET /v1/desktop/task/list?type=1,2,3,4,5,22,27,28` answers
`{result: [Task]}`. A desktop `Task` carries `id`, `app_id`, `app_name`,
`icon`, `title`, `name`, `is_running`, `is_completed`, `is_ctl`,
`has_process`, `support_cancel`, `support_retry`, `progress` (with
`percent`), `create_time`, `type`, `status`, `complete_info`,
`error_msg`, `jump_target`, `sub_task_count`, `through_param`, and
`err_item_count`. **`status` is numeric: 3 = completed
(`is_completed: true`); 0/1/2/4 are inferred as pending/running/paused/
failed.** File tasks are `type` 1 (copy) and 2 (move). The client's
`client.NewTaskList` polls this endpoint, finds the task by id, and maps
the numeric status to the string constants (`TaskRunning`/`TaskSuccess`/
`TaskFailed`); `Wait` blocks until the task reaches a terminal state.
`GET /v1/desktop/task/count?type=...` answers `{done, fail, part_done,
paused, running, total}`.

## Apps

App Center management (issue #19), captured from the web UI's App Center
and implemented against a real NAS (UGOS Pro 1.17.0.0095). All endpoints
live under **v1** and require auth headers.

| Method | Path | Notes |
| --- | --- | --- |
| POST | `/v1/app/list` | List the catalog (installed view or full catalog) |
| GET | `/v1/app/info?id=<appID>&uploadCache=true` | One app's detail |
| POST | `/v1/app/preCheckInstall` | Validate an install before submitting it |
| POST | `/v1/app/install` | Install an app — **async workflow** |
| POST | `/v1/app/uninstall` | Uninstall an app — **async workflow** |
| POST | `/v1/app/ctl` | Start/stop an app (`{id, status: "start" \| "stop"}`) |
| POST | `/v1/app/service/status` | Live service state of one or more apps |
| GET | `/v1/app/states` | Current app workflows (install/uninstall/update) |
| GET | `/v1/app/eula` | App Center terms-of-use document + `is_agree` (web UI gate; not modeled by the SDK) |
| GET | `/v1/app/need_update/list` | Apps with a newer published version — the web UI's update badge (not modeled by the SDK) |
| GET | `/v1/app/tags` | App category tags for the App Center filters (web UI; not modeled) |
| GET | `/v1/app/suggest_flag` | Suggested-app flag for the App Center (web UI; not modeled) |
| GET | `/v1/app/network/status` | Network readiness for app downloads (web UI; not modeled) |
| GET | `/v1/app/banner` | App Center banners (web UI; not modeled) |

`POST /v1/app/list` takes `{inst_only, attach_status, fast, sort_type,
attach_container_parameter}` and answers `{result: [App]}`. The Installed
view sends `{inst_only: true, attach_status: true, fast: false, sort_type:
4, attach_container_parameter: true}`; the All view sends `{ignore_inst:
false, attach_status: true, sort_type: 1, online_only: true, fast: false,
parts: ["ugos", "opensource", "contributor"], attach_container_parameter:
true}`. The catalog is also filtered by the `client-version` header (see
[Request headers](#request-headers)).
An `App` carries the catalog fields (`appId`, `parentAppID`, `icon`,
`appType`, `arch`, `version`, `localVersion`, `install` — 0 = not
installed, 1 = installed, 2 = installed with an update available —
`installPath`, `installation_time`, `isRunning`, `daemon`, `exception`,
`removeAble`, `isDockerApp`, `category`, `i18n`, `downloads`,
`releaseTime`, …) plus, when `attach_status` is set, the live `status`
section.

`POST /v1/app/preCheckInstall` takes `{list: [{appID, volume, local}]}`
(`local: false` for the catalog) and answers `{result: [{appID, code,
msg}]}`; a non-zero `code` is a pre-check failure.

`POST /v1/app/install` takes `{installPath, ids: [appID], as_default:
false, version: 1}` and answers a map keyed by app id with `{appId,
process, type, operate, error: {code, msg}, stage, flow}`; a non-zero
`error.code` is an immediate failure. `POST /v1/app/uninstall` takes
`{ids: [appID], clean: true, user_data_keys: []}` (`clean: true` removes
user data, as the web UI does) and answers a map keyed by app id with
`{error: {code, msg}}`.

`POST /v1/app/service/status` takes `{ids: [appID...]}` and answers a map
keyed by app id, each entry `{app_id, version, versionNum, is_installed,
is_running, is_enable, is_app_starting, is_exception, is_path_exception,
run_status, install, exception_reason, status, run_type, run_state}`, plus
a duplicate `list` array the SDK does not model.

`GET /v1/app/states` answers a map keyed by app id, each entry `{appId,
process, type, operate, error: {code, msg}, stage, flow}`; it is empty
when no workflow is running. The **completed** workflow types are 11
(uninstall), 12 (install), and 13 (update); the entry lingers briefly
after completion and then disappears. Install and uninstall are
polled through this endpoint (see [Async tasks](#async-tasks)).

## iSCSI

iSCSI management (issue #18), discovered from the SAN Manager's web bundle
and verified against a real NAS. All endpoints live under **v1** and
require auth headers. LUN and target-with-LUN deletion are
password-protected with the current user's password sealed in
`X-CurPass-Token`; the SDK seals the login password automatically
(`client.SealCurrentPassword`).

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/iscsi/lun?page=1&page_size=N` | LUN list (`{results, total}`) |
| POST | `/v1/iscsi/lun` | Create a LUN (empty data; async) |
| PUT | `/v1/iscsi/lun?id=<id>` | Update a LUN (empty data) |
| DELETE | `/v1/iscsi/lun` | Delete LUNs; body `{lun_ids, exclude}`; password-protected |
| GET | `/v1/iscsi/lun/exist?name=...` | Name availability |
| GET | `/v1/iscsi/lun/predict` | Next auto-generated name |
| GET | `/v1/iscsi/lun/page?id=...&page_size=...` | Page a LUN appears on |
| GET | `/v1/iscsi/group?page=1&page_size=N` | Initiator-group list |
| POST | `/v1/iscsi/group` | Create a group (`{name, desc, iqns}`) |
| PUT | `/v1/iscsi/group?id=<id>` | Update a group |
| DELETE | `/v1/iscsi/group` | Delete groups (`{group_ids, exclude}`) |
| GET | `/v1/iscsi/group/exist?name=...` | Name availability |
| GET | `/v1/iscsi/group/bind?group_id=...` | LUNs bound to a group |
| POST | `/v1/iscsi/group/check` | IQN bindings (`{iqns: [...]}`) |
| GET | `/v1/iscsi/group/predict` | Next auto-generated name |
| GET | `/v1/iscsi/target` | Target list |
| POST | `/v1/iscsi/target` | Create a target mapping one LUN |
| PUT | `/v1/iscsi/target?id=<id>` | Update a target |
| DELETE | `/v1/iscsi/target` | Delete targets (`{target_ids, exclude}`) |
| POST | `/v1/iscsi/target/deleteWithLun` | Delete a target and its LUNs; password-protected |
| POST | `/v1/iscsi/target/enable?id=<id>` | Enable a target |
| POST | `/v1/iscsi/target/disable?id=<id>` | Disable a target |
| GET | `/v1/iscsi/target/conn?target_name=...` | Initiator connections |
| GET | `/v1/iscsi/target/predict` | Next name and IQN |
| GET | `/v1/iscsi/target/exist?target_name=...&target_iqn=...` | Name/IQN availability |
| GET | `/v1/iscsi/target/page?id=...&page_size=...` | Page a target appears on |
| POST | `/v1/iscsi/target/checkCustomPassword` | CHAP password validator (inventory only; not modeled) |
| GET | `/v1/iscsi/setting` | Global settings |
| POST | `/v1/iscsi/setting` | Update the whole configuration |
| GET | `/v1/iscsi/setting/portCheck?port=...` | Port availability |
| POST | `/v1/iscsi/setting/checkCustomPassword` | CHAP password validator (inventory only; not modeled) |
| GET | `/v1/iscsi/popup` | First-run guide state (inventory only; not modeled) |
| POST | `/v1/iscsi/popup` | Mark the guide seen (inventory only; not modeled) |

**LUN** create/edit bodies carry `size` in `size_type` units (`GB` or
`TB`), not bytes; the list reports bytes. LUNs are created asynchronously
(status 5 = creating). **Targets** map one LUN via `lun_id` and carry
`chap_type` (`close`, `default`, `custom`) plus `chap_info` (`type` 0/1/2,
`userid`, `mutual_userid`); CHAP passwords are sealed with the current
user's public key. **Settings** are `{iqn_prefix, port, type, userid,
mutual_userid}` with `type` 0 (disabled), 1 (one-way CHAP), or 2 (mutual
CHAP). See [the per-domain page](domains/iscsi.md) for the models and
operations.

## Logs

Log Center operations (issue #21): query the event and transfer logs,
read the users and modules that appear in them, and export them. All
endpoints live under **v1** and require auth headers.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/log/query` | Query the event log, or the transfer log with `log_type=1` |
| GET | `/v1/log/usersandmodules` | Users and modules that appear in the log (`log_type=0` or `1`) |
| GET | `/v1/log/export` | Export the log as CSV (with a byte order mark) or HTML |

`GET /v1/log/query` takes `page` and **`size`** (not `page_size`; `limit`,
`page_size`, and `pageSize` are silently ignored, leaving the default of
20), plus the optional filters `module`, `level` (`info`, `warning`,
`critical`), `operator`, `keyword`, `from_time` and `to_time` (Unix
seconds), `order` (`down` newest first, `up` oldest first), `visualizer`
(`false` for the live log), and `log_type` (`1` for the transfer log;
absent or `0` for the event log). The web UI repeats `module`, `level`, and
`operator` to filter on several values (OR within a dimension); the
dimensions combine as AND. The keyword accepts logical statements with
parentheses, but the grammar is not documented.

The response is `{log_list: [Entry] | null, total, cur_page}`. An `Entry`
is `{content, level, module, operator, create_time, log_id}`; `log_list`
is `null` when nothing matches. The event-log modules are
`control_panel`, `file_manager`, `app_center`, `storage_manager`,
`snapshot`, `login`, `vault`, `iscsi`, `camera`, `voicememo`, and
`other`; Samba, FTP, and WebDAV belong to the transfer log.

`GET /v1/log/usersandmodules` takes `visualizer=false` and `log_type` (`0`
or `1`) and answers `{users: [...], modules: [...]}` — the filter values
that appear in that log.

`GET /v1/log/export` answers the file itself, not the envelope: a CSV
with a UTF-8 byte order mark, or HTML. It takes `export_type` (`csv` or
`html`), `visualizer=false`, `lang`, `log_type`, and the time-range
filters `from_time` / `to_time`. The SDK reads the response as an
authenticated raw body (the client's `GetRawWithSession`); the export is
session-authenticated, unlike the token-authenticated file download.

## Snapshots

Filesystem snapshots of shared folders and user home directories (issue
#22), the snapshot app's REST-shaped API. Unrelated to the KVM virtual
machine snapshots.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/snapshot/snapshot` | List a folder's snapshots; requires `folder_id`, `folder_type`, `page_number`, `page_size` |
| POST | `/v1/snapshot/snapshot` | Create a snapshot (`{folder_id, folder_type, desc, is_locked}`) |
| PUT | `/v1/snapshot/snapshot` | Edit the description/lock (adds `snapshot_id`) |
| DELETE | `/v1/snapshot/snapshot` | Delete snapshots, **with `snapshot_ids` in the body** |
| POST | `/v1/snapshot/snapshot/clone` | Copy a snapshot into a new folder (`{..., snapshot_id, new_name}`) |
| GET | `/v1/snapshot/folder/home` | Home folders that can hold snapshots; paged |
| GET | `/v1/snapshot/folder/share` | Shared folders that can hold snapshots; paged |

The folder listings answer `{folders: [Folder], total_number}`; the
snapshot listing answers `{list: [Snapshot], total, folder_id,
folder_name, snapshot_schedule_status}`. `folder_type` is `home` or
`share`; any other value answers `unknown folder type: <value>`.

Paging is mandatory: omitting `page_number`/`page_size`, or passing zero,
fails with `9999, Failed to operate`. The DELETE carries its payload in
the body, which is why the client grew `DeleteWithBody`. Success is code
200, which the shared envelope already treats as success. The lock flag
is a hint the web UI honours, not protection the API enforces: a locked
snapshot is deleted just the same. A `clone` materialises as an ordinary
shared folder; the snapshot API offers no way to remove it, so delete it
through the shares domain. `restore` is not exposed. See
[the per-domain page](domains/snapshots.md) for the models and
operations.

## Downloads

Download-center management (issue #23), the download app
(`com.ugreen.downloadmgr`). The reconstruction follows
[`metaneutrons/ugos-cli`](https://github.com/metaneutrons/ugos-cli); the
read side was verified there against a live NAS, and this repo's env-gated
integration tests are the live verification step. All endpoints require auth
headers. The read endpoints answer plain requests over HTTPS. The
reconstruction's client routes the listings and `deleteTask` through its
encrypted transport, but its encryption notes explain that UGOS only wraps
requests when the connection is not HTTPS; this SDK speaks HTTPS and sends
plain requests. The write endpoints (`add` and `deleteTask`) are not yet
live-verified by this repo.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/downloadCenter/download/getPath` | The configured target directory and its free space |
| GET | `/v1/downloadCenter/download/globalSpeed` | Aggregate download/upload rates and task counts |
| GET | `/v1/downloadCenter/download/getListV3` | Running tasks; paged with `page`/`limit` |
| GET | `/v1/downloadCenter/complete/getListV2` | Finished tasks; paged with `page`/`limit` |
| POST | `/v1/downloadCenter/download/add` | Queue a URL — **multipart/form-data**, not JSON |
| POST | `/v1/downloadCenter/download/checkLinks` | Test a URL without queueing it (not exposed) |
| DELETE | `/v1/downloadCenter/download/deleteTask` | Remove a task; query `ids`, `delete_file`, `is_download` |

`getPath` answers `{path, path_display, path_is_validity, available_size}`.
`globalSpeed` answers `{download_speed, upload_speed, downloading_num,
completed_num}`. Both listings answer `{result: [Task] | null, total}`;
`result` is **null rather than `[]`** when nothing is there. A task's running
and finished shapes differ: running tasks carry `downloaded_size`,
`download_speed`, `task_status`, `plan` (percent), `remaining_time`,
`error_code`, `created_at`, `ext`, and `index`; finished ones carry
`download_completed_time`, `uploaded_size`, `seeding_status`, and
`is_zip_mode`. Both carry `id`, `task_id`, `download_file_name`,
`download_url`, `save_dir`, `total_size`, `uname`, and `link_type`. A
non-zero `error_code` is a failure (9 appears for a URL the NAS cannot
reach); a finished task has a non-zero `download_completed_time`. `ext` and
`index` are reported on running tasks but intentionally unmodeled: their
wire types were not verified, so the SDK ignores them.

`download/add` takes the multipart fields `is_batch` (`"false"`), `save_dir`,
and `download_url`. `download/deleteTask` carries `ids` (the **numeric `id`**
from the listing, not the `task_id` string, which answers 9999),
`delete_file`, and `is_download` (`true` for a running task, `false` for a
finished one). The add response's shape is not pinned by a capture: the SDK
parses an optional `id`/`task_id` and otherwise finds the queued task in the
listings by its URL. `checkLinks` (a multipart `download_url` whose
`{status: 0}` means the link is usable) is documented but not exposed yet.

## Photos

The Photos app (module id `com.ugreen.photo`; the SPA's internal id is
`com.ugreen.albummgr`). Its endpoints live under the **v5** prefix
(`/ugreen/v5/photo/...`). The wire contract was captured from UGOS Pro 1.17.0.0095
(Photos 2.3.0.0235) by driving the Photos web app in the capture session and
verified live against the same NAS (issue #24). The app is optional; when it is
not installed its endpoints answer 404. See
[domains/photos.md](domains/photos.md) for the models and full notes.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v5/photo/setting/general` | General settings (0/1 switches) |
| GET | `/v5/photo/setting/app` | App service state (`?id=`) |
| GET | `/v5/photo/setting/folder` | Indexed folder range + reindex state (`?storage_type=1\|2\|3`) |
| GET | `/v5/photo/setting/folder/status` | Both libraries' folder-range readiness |
| POST | `/v5/photo/setting/folder/reindex` | **Thumbnail regeneration**, `{storage_type, reindex}` — async, empty data |
| POST | `/v5/photo/setting/folder/add` | Add folder paths (`{storage_type, folder_paths}`) |
| POST | `/v5/photo/setting/folder/del` | Remove folder paths |
| POST | `/v5/photo/setting/folder/default` | Set the default folder (`{folder_path}`) |
| POST | `/v5/photo/album/list` | Albums: `{offset, limit, storage_type}` → `{result, total}` |
| GET | `/v5/photo/album/info` | One album (`album_uuid`, `get_type`, `get_provider_list`) |
| POST | `/v5/photo/album/create` | Create a normal album (`album_type: 1`, `album_name`) → `{album_uuid}` |
| POST | `/v5/photo/album/rename` | Rename (`album_uuid`, `album_name`) |
| POST | `/v5/photo/album/delete` | Delete (`album_uuids`) |
| POST | `/v5/photo/album/picture/list` | One album's pictures |
| POST | `/v5/photo/album/item/add` | Add pictures to albums (`picture_ids`, `album_uuids`, `folder_ids`) |
| POST | `/v5/photo/picture/timeline/list` | Library timeline page |
| POST | `/v5/photo/picture/timeline/node` | Timeline markers (`level` 0 day / 1 month / 2 year) |
| POST | `/v5/photo/picture/folder/list` | One folder's subfolders and pictures |
| POST | `/v5/photo/picture/folder/tree` | Folder tree (`{offset, limit, storage_type, path?}`) |
| GET | `/v5/photo/picture/info` | One picture (`?id=`) |
| GET | `/v6/photo/setting/migration` | Migration status (documented, not routed by this slice) |

The timeline request carries the full filter body the web UI sends —
`sort_by` (0 capture time, 1 upload time), `sort_order` (0 desc, 1 asc),
`type_option`, `range_option`, `advanced_option`, and `total: 1` — because
omitting the option objects answers **1005** "Parameter error". The reindex
RPC answers an empty data body and scans asynchronously; the SDK's task
handle polls `GET /v5/photo/setting/folder?storage_type=` and reads
`reindex_status`/`reindex_progress`, with `reindex_status` 0 none, 1 waiting,
2 scanning, 3 completed, 4 waiting-to-delete, 5 deleting.

## Sync & Backup

Sync & Backup app management (issue #26), discovered from the app's web
bundle and verified against a real NAS (UGOS Pro 1.17.0.0095, Sync &
Backup 1.19.0.0058). All endpoints require auth headers. The current app
uses a **v2** task API (`/v2/web/syncbackup/...`) alongside the older
**v1** web API (`/v1/web/sync/...`); the SDK models the v2 task
create/update/list/control with the v1 connection creation, task detail,
logs, and Syncthing settings.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/web/sync/general/get` | Global settings |
| GET | `/v1/web/sync/warn/list` | Home-status warnings + `log_level` |
| GET | `/v1/web/sync/connection/list` | Configured remote connections |
| GET | `/v2/web/syncbackup/task/list?page=&size=` | Tasks (v2; `page`/`size` required) |
| POST | `/v2/web/syncbackup/task/create` | Create a task (v2; requires a connection id) |
| POST | `/v2/web/syncbackup/task/update` | Update a task (v2; full replacement) |
| POST | `/v1/web/sync/<protocol>/connection/create` | Create a remote connection (v1) |
| GET | `/v1/web/sync/task/detail?task_id=` | One task's live progress (v1) |
| POST | `/v2/web/syncbackup/task/action/start` | Start a task (`{id}`) |
| POST | `/v2/web/syncbackup/task/action/stop` | Stop a task (`{id}`) |
| DELETE | `/v2/web/syncbackup/task/delete?id=` | Delete a task |
| GET | `/v1/web/sync/taskname/check?task_name=` | Task-name duplicate check (`{result: bool}`) |
| POST | `/v2/web/syncbackup/task/path/check` | NAS path readability (`{connect_id, perm, paths}`) |
| GET | `/v2/web/syncbackup/depend/storage/pool` | Storage pools available as backup targets |
| GET | `/v2/web/syncbackup/task/backup/version/list` | Backup versions of a task (not modeled) |
| DELETE | `/v2/web/syncbackup/task/backup/version/delete` | Delete a backup version (not modeled) |
| GET | `/v1/web/sync/task/policy/list` | Task policies (not modeled; 9999 "record not found" on the test NAS) |
| GET | `/v1/web/sync/log/task/summary` | Transfer log summary counters |
| GET | `/v1/web/sync/log/task/list` | Task entries for the log filters |
| GET | `/v1/web/sync/log/transfer/search?page=&size=` | Transfer log |
| GET | `/v1/web/sync/log/operation/search?page=&size=` | Operation log |
| GET | `/v1/web/sync/syncthing/device/sn` | Syncthing device serial number |
| GET | `/v1/sync/syncthing/apiKey` | Syncthing API key (`{result}`) |
| GET | `/v1/web/sync/syncthing/connection/config` | Syncthing relay configuration |

`GET /v1/web/sync/general/get` answers `{administrator_mode_enable,
db_migration_path, def_save_num, default_speed, id, is_admin,
speed_limit_enable, transfer_log_reserved_items,
transfer_log_reserved_time, uid, user, version_enable}`.
`GET /v1/web/sync/warn/list` answers `{list, log_level}`.

`POST /v1/web/sync/<protocol>/connection/create` creates a remote
connection; `protocol` selects the endpoint segment (`rsync`, `nas`,
`syncthing`, `webdav`, …) and must be a lowercase letters/digits/hyphen/
underscore segment (the SDK rejects path separators and reserved
characters). The body carries `connect_name` plus the
protocol-specific fields (`ip`, `remote_user`, `remote_password`, `port`,
`note`, speed limits, …). The connection appears in the list afterwards.

`GET /v1/web/sync/connection/list` answers `{result: [Connection]}`; a
connection carries `connect_id`, `connect_uuid`, `connect_name`,
`display_name`, `protocol`, `sync_protocol`, `ip`, `connect_state`,
`version`, `speed_limit_enable`, `speed_limit`, `note`, `device_type`, and
`api_version`. The list is null/empty on a NAS with no connections.

`POST /v2/web/syncbackup/task/create` takes `{task_name, local_paths,
remote_paths, connect_id, protocol, …}`; the server requires the name and
both path lists, and task creation additionally needs a configured
connection (`connect_id` — the SDK requires a positive value on create;
without one the NAS answers 1014 "Connection error. Please recreate the
connection"). `POST /v2/web/syncbackup/task/update` takes the same fields
plus `id`; it is a full replacement, not a partial patch, and does not
require a connection id (the CLI/MCP read the current task and overlay
changes). Both answer `{task_id}` (create) or an empty data object
(update).

`GET /v2/web/syncbackup/task/list` requires the `page` and `size` query
parameters (the app's validator rejects a request without them with 1005
"Parameter error!") and answers `{all_count, list}`. This v2 API and the
Sync & Backup log endpoints use `page` / `size`, not the SDK-wide
`page` / `page_size` convention. A task carries `id` /
`task_id`, `task_name`, `task_type`, `protocol`, `backup_dest`, `connect_id`,
`connect_name`, the local/remote paths, `file_backup_type`, `sync_mode`,
`status`, `progress`, and the schedule fields. The v1 endpoints use
`backup_local_paths` / `backup_remote_paths` and `sync_mode`
(`increment` / `mirror` / `version`).

`GET /v1/web/sync/task/detail` answers the live progress counters
(`completed`, `done`, `failed`, `total`, `progress`, `transfer_size`,
`start_time`, `end_time`, `status`, `error_str`, …). An unknown task id
answers a zero-valued record rather than an error.

`POST /v2/web/syncbackup/task/action/start` and `.../stop` take `{id}`;
`DELETE /v2/web/syncbackup/task/delete` takes `id` as a query parameter.
The checks answer `{result}`: the name check is a boolean (true = taken),
and the path check is an array of failed paths (empty = all readable; the
web UI sends `perm: 1` for read access and `connect_id: 0` for local NAS
paths).

`GET /v2/web/syncbackup/depend/storage/pool` answers `{result:
[{label, name, volumes: [{device, label, name, poolname, status}]}]}`.

The logs answer `{all_count, count, list}`; the transfer search also
carries `transferringCount`, and the task summary answers
`{transferringCount}`. `GET /v1/web/sync/syncthing/device/sn` answers
`{sn}`, `/v1/sync/syncthing/apiKey` answers `{result}`, and the relay
configuration answers `{server, tips}`.

**Not modeled:** backup-version management
(`/v2/web/syncbackup/task/backup/version/list` and `.../delete`) and the
v1 task policy list (`/v1/web/sync/task/policy/list`); both are listed in
the inventory for a later slice.

## Theater

The Theater app (module id `com.ugreen.videomgr`, route `/video`) manages the
NAS's video libraries, collections, and metadata (issue #25). The wire
contract was captured from UGOS Pro 1.17.0.0095 (Theater 1.17.0.0028) by
reading the app's web bundle and probing the live NAS; the app is optional,
and its endpoints answer 404 when it is not installed. All endpoints require
auth headers. See [domains/theater.md](domains/theater.md) for the models and
operations.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/video/media_lib/get_all` | Media libraries (`media_lib_set_arr`) |
| GET | `/v1/video/media_lib/get` | One library and its permissions (`?media_lib_set_id=`) |
| POST | `/v1/video/media_lib/create` | Create a library (`{media_lib_set}`) |
| POST | `/v1/video/media_lib/modify` | Update a library (full replacement) |
| POST | `/v2/video/media_lib/modify_name` | Rename (`{media_lib_set_id, media_name}`) |
| POST | `/v1/video/media_lib/delete` | Delete (`?media_lib_set_id=`, no body) |
| POST | `/v1/video/media_lib/sort` | Reorder (`{media_lib_set_id_arr}`) |
| GET | `/v1/video/media_lib/scan` | Start a scan (`op_type`, `media_lib_set_id`, `media_lib_scan_type`) |
| GET | `/v1/video/media_lib/scan/status` | Live scan state (`?only_brief=`) |
| GET | `/v1/video/media_lib/dir_valid/check` | Validate a folder path |
| GET | `/v1/video/media_lib/get_user_list` | Users that can get access |
| GET | `/v1/video/media_lib/init_user_permission` | Initialise permission rows (`?uid_arr=`) |
| GET/POST | `/v1/video/user_manage/get`, `/modify` | One user's permissions |
| GET | `/v1/video/preferences/all` | Card, home-page, and menu preferences (`?app_name=web`) |
| POST | `/v1/video/preferences/{menus,homepage,card}` | Update one preference block |
| GET/POST | `/v1/video/data_source/...` | Metadata data source, host override, and TMDB secret |
| GET | `/v1/video/skipper/status` | Intro-skipper analysis state |
| GET | `/v1/video/all` | Library videos (paged) |
| GET | `/v1/video/recently_played/get`, `/recently_update/get` | Recently played and updated |
| POST | `/v1/video/recently_played/{mark,delete}` | Record or remove history |
| GET | `/v1/video/collection/getCollectionList` | Collections of a library |
| GET | `/v1/video/collection/getCollectionContent` | One collection's videos |
| POST/DELETE | `/v1/video/collection/{createCollection,renameCollection,modifyCollection,deleteCollection,empty,addToCollection,bulkAddToCollection,removeFromCollection}` | Collection CRUD and membership |
| GET | `/v1/video/search` | Search collections, movies, and TV |

Libraries are written as `{media_lib_set: {...}, with_invalid_paths: true}` and
answer `{media_lib_set_id, invalid_paths}`. `modify` is a full replacement.
The scan is asynchronous and its empty answer is polled through
`media_lib/scan/status` (`scan_status` 0/4 idle, 3 scanning, 5 optimizing);
`client.NewTaskFunc` wraps it, and `Wait` blocks. A rename or edit while a
scan runs answers 9999 "Scanning media library, please try again later". The
web bundle also has video-detail, metadata-edit, actor, poster-wall, and
playback routes; they are inventoried but not modelled by this slice.

## Recycle Bin

The Recycle Bin app (`com.ugreen.filetrash`) and the file manager calls it
uses (issue #25). See [domains/recyclebin.md](domains/recyclebin.md) for the
models and operations. All endpoints require auth headers.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/filemgr/getRecycleConf` | Desktop and folder switches |
| POST | `/v1/filemgr/setRecycleConf` | One switch per call (`desktop_recycle` or `dir_recycle`) |
| GET | `/v2/filemgr/getRecycleList` | Share and user bins (`recycle_shares`, `recycle_users`) |
| POST | `/v1/filemgr/switchRecycle` | `{path, status, allow_only_admin_recycle?}` |
| POST | `/v2/filemgr/getDirFileListV2` | List a bin with `is_access_recycle: true` |
| POST | `/v1/filemgr/restoreRecycle` | Restore `{paths}` |
| POST | `/v1/filemgr/emptyRecycleBin` | Empty `{paths}` or a root (`{paths: [], root_type}`) |
| POST | `/v2/filemgr/delPaths` | Permanent delete with `{paths, forever: true}` |
| GET | `/v1/filemgr/taskPlanList` | Cleanup plans |
| GET | `/v1/filemgr/shares` | Plan targets (`?is_dynamic=false&is_timer=false`) |
| POST | `/v1/filemgr/addPlan`, `/editScheduledTask` | Create or replace a plan |
| DELETE | `/v1/filemgr/rmPlan?id=` | Delete a plan |

A bin is a `#recycle` folder; `root_type` 2/3/4 selects the personal, share,
or user root. The bin list, empty, and permanent delete are destructive or
administrative: the SDK requires `force` for empty/permanent delete and
refuses a path without a `#recycle` component. `getRecycleList` is a **v2**
path (v1 answers an empty object). Plans are type 1 (retention by days) or
type 2 (timed every N days/months); while an all-bins plan exists, UGOS
answers **1359** for another plan.

## Version contract

The SDK is tested against a specific UGOS build and warns — never fails —
when the NAS runs a different one (issue #12):

- `system.SupportedVersion` — the tested UGOS version ("1.17.0.0095").
- `system.CheckVersion(reported)` — returns a warning string when the
  reported version differs, "" when it matches. Versions are compared
  component-wise as numbers, so "1.17.0.95" equals "1.17.0.0095".
- `system.VersionString(encoded)` — formats the integer-encoded versions
  of `/v1/firmware/version/is_new` as dotted strings.

Consumers surface the warning without failing: the CLI prints it to
stderr on `ugreen system info` / `ugreen system firmware`, and the MCP
server logs it at startup (the login response carries the NAS version in
`Session.SystemVersion`).

### Tested versions

| UGOS version | Verified | Notes |
| --- | --- | --- |
| 1.17.0.0095 | 2026-09-01 | DXP4800 Plus (SN 0123456789ABCDEF); auth + system + volumes + files domains. App Center contracts captured 2026-09-02 (issue #19) on the same build; apps integration tests are env-gated (`UGREEN_TEST_APPS=1`) |

Re-validation after a NAS update is mechanical: re-run the capture
script, diff the endpoints against this inventory, and update the mock
and this table — see `tools/capture/README.md`.

## Request headers

| Header | Value | Notes |
| --- | --- | --- |
| `x-ugreen-token` | base64(RSA-seal(session token)) | Re-sealed per request (PKCS1v1.5 randomization) |
| `x-ugreen-security-key` | `token_id` | 32-hex, MD5 of token (verified against the real NAS) |
| `client-id` | — | |
| `client-version` | `78291` | Captured web UI value; the NAS uses it to filter the App Center catalog — a value that parses to 0 (e.g. the SDK version `0.1.0`) hides update-requiring apps. `client.DefaultClientVersion` |
| `ug-agent` | `PC/WEB` | |
| `x-specify-language` | — | |

## Known error codes

| Code | Meaning |
| --- | --- |
| 1003 | Bad credentials |
| 1010 | Token empty |
| 1024 | Auth expired |
| 1005 | Parameter error (captured from UGOS Pro 1.17.0.0095) |
| 1006 | Password decryption failed (captured from UGOS Pro 1.17.0.0095 — a password sealed with the wrong key) |
| 1007 | Username already exists (captured from UGOS Pro 1.17.0.0095 — user creation and the name validator; `client.CodeUsernameExists`) |
| 1115 | Incorrect password (captured from UGOS Pro 1.17.0.0095 — password-protected operations like volume deletion) |
| 1101 | Password verification failed (captured from the real NAS — the X-CurPass-Token on iSCSI LUN deletion is missing or invalid; `client.CodePasswordVerify`) |
| 1300 | No access permission (captured from UGOS Pro 1.17.0.0095 — the Theater collection content without access; `client.CodeNoPermission`) |
| 1301 | Access not allowed (captured from UGOS Pro 1.17.0.0095 — a download token issued for the wrong parameters) |
| 1321 | File source and destination cannot be the same (captured from UGOS Pro 1.17.0.0095 — a file move/copy with the same src and dst) |
| 1359 | Cleanup plan already exists (captured from the Recycle Bin reconstruction — an all-bins plan blocks another plan; `client.CodePlanExists`) |
| 1508 | Resource does not exist (captured from UGOS Pro 1.17.0.0095 — an unknown Theater library or collection; `client.CodeResourceMissing`) |
| 9999 | Operation failed (captured from UGOS Pro 1.17.0.0095 — an operation already in progress, e.g. a volume already being deleted) |
| 404 | Not found — the real NAS answers unknown routes with a **bare HTTP 404 and an empty body** (no envelope), captured from UGOS Pro 1.17.0.0095 |
| 5000 | Task failed (provisional — mock contract, not yet captured) |
| 7026 | App workflow running — "App installation in progress" (captured from UGOS Pro 1.17.0.0095, e.g. a follow-up operation while an install is still finishing) |
| 3000 / 3002 / 3037 | VM-family errors |

`client.CodeName(code)` returns the friendly name of the known codes
("bad credentials", "auth expired", …) — the SDK's code→name decoration
table, used by the CLI's error output.

## Typed errors

The client maps envelope codes — and bare HTTP statuses, which the real
NAS uses for routing failures — to typed errors, all preserving the raw
code and matchable with `errors.As` (both the specific type and the
generic `*client.Error`):

| Type | Codes |
| --- | --- |
| `*client.AuthError` | 1003, 1010, 1024 |
| `*client.NotFoundError` | 404 (HTTP status) |
| `*client.ValidationError` | 1005 |
| `*client.TaskFailedError` | 5000 (provisional) |
| `*client.Error` | 1006 (password decryption failed), 1101 (password verification failed), 1115 (incorrect password), 9999 (operation failed), any other code |

Every error carries the envelope's `code`, `msg`, and optional `debug`
field. `client.Retryable(err)` reports whether an error is worth retrying:
auth expiry (1024) or a transient network failure — timeouts and
connection-level failures (connection refused, reset, unreachable). DNS
timeouts are retryable; deterministic failures (certificate or pin
mismatch, protocol errors, DNS not-found) and explicit cancellation are
not.

On 1024, `Do`-based operations re-authenticate automatically with the
credentials from the last `Login` — single-flight, so concurrent requests
(e.g. Terraform) share one re-login instead of stampeding `/v1/verify/login` —
and retry the request once. The re-login runs detached from the caller's
context and is bounded by `WithReauthTimeout` (default 30s), so a hung
login endpoint cannot block the caller that triggered it indefinitely.
`Login`, `Logout`, and `IsLoggedIn` do not re-authenticate: they surface
the raw error (or report the session state).

## Async tasks

Long-running operations return a task handle (`*client.Task`) instead of
blocking: the create response carries a `task_id`, and the caller polls a
status endpoint until the task reaches a terminal state. `Task.Wait(ctx)`
blocks until completion, polling at a configurable interval
(`client.WithPollInterval`, default 1s); callers that want to drive the
loop themselves poll with `Task.Status(ctx)`. Wait returns the task's
result on success and a `*client.TaskFailedError` (5000) when the task
failed. Both honour context cancellation.

The status response shape — `{task_id, status, progress}`, plus `result`
on success and `msg` on failure, with statuses `running` / `success` /
`failed` — is the mock's contract for the single-status path
(`client.NewTask`), provisional until captured from the real NAS (S1+).
The captured long-running operations are the file move/copy (issue #16):
`POST /v2/filemgr/cpOrMvPath` answers a `task_id`, and the task's
progress is observed through the desktop task list
(`GET /v1/desktop/task/list`, numeric statuses) — see the [Files
section](#files). `client.NewTaskList` polls that list, finds the task by
id, and maps the numeric status to the string constants; `Wait` blocks
until the task reaches a terminal state. Volume creation (issue #17) is
synchronous, and volume deletion is asynchronous in the sense that the
volume disappears from the list shortly after the request answers
success — neither returns a `task_id`.

The app install/uninstall workflows (issue #19) poll a status endpoint
that is not the single-status or desktop-list shape, so the client grew
`client.NewTaskFunc`: a task whose status is fetched by a caller-supplied
function. The `apps` package polls `GET /v1/app/states` and maps the
app's workflow entry to a task status: the operation's expected completed
type is success (install 12 or 13, uninstall 11), another operation's
completed entry is stale and ignored, and a missing entry is success only
after a relevant entry was observed (the install response's initial
workflow type seeds that observation). A non-zero `error.code` is failure;
anything else is running. The service status alone is not terminal: the
NAS reports the app installed while the workflow is still finishing
(**7026** "App installation in progress"), so the workflow state is
authoritative.

The Photos thumbnail-regeneration RPC (issue #24) follows the same pattern
with `client.NewTaskFunc`: `POST /v5/photo/setting/folder/reindex` answers an
empty data body, and the task polls `GET /v5/photo/setting/folder?storage_type=`,
where `reindex_status` (0 none, 1 waiting, 2 scanning, 3 completed, 4
waiting-to-delete, 5 deleting), `reindex_progress`, and each folder's
`scan_status` describe the scan. The task is successful when neither the
library nor any folder is in a busy state.

## SDK-side validation

The SDK validates requests before they are sent (issue #8), so SDK users
get clear, typed errors instead of opaque server failures:

- **Required fields** — e.g. `Login` requires `username` and `password`
  (empty or whitespace-only values fail).
- **Field dependencies** — conditional fields via `validate.Validator.When`,
  e.g. `New` requires `host` only when no explicit base URL is given
  (`WithBaseURL`).
- **Typed errors** — a failed validation returns `*validate.Error`, matchable
  with `errors.As`; it lists every failed field in check order, e.g.
  `validation failed: username: is required; password: is required`. This is
  distinct from `*client.ValidationError` (envelope 1005): that one means
  the server rejected a sent request.

**Validator-call replication**: where the web UI performs validator calls
before submitting a form (e.g. checking that a username is taken), the SDK
replicates that call through the client inside the operation and maps its
failure to a typed error, so server-side validation errors are caught
before submission. The users domain replicates two captured validators: `POST
/v1/user/name/check` (a taken name answers 1007) and `POST
/v1/user/rule/password` (the password policy, with the sealed password).

## Domains

| Domain | Package | Slice | Endpoints |
| --- | --- | --- | --- |
| Users | `users` | S2 | `/v1/user/list`, `/v1/user/uid/{uid}`, `/v1/user/create`, `/v1/user/edit`, `/v1/user/delete`, `/v1/user/name/check`, `/v1/user/rule/password` |
| Groups | `groups` | S2 | `/v1/group/list`, `/v1/group/info/{gid}`, `/v1/group/create`, `/v1/group/edit`, `/v1/group/delete` |
| Shared folders | `shares` | S3 | `/v1/filemgr/getShareList`, `/v1/filemgr/getShareFolderInfo`, `/v2/filemgr/createShareFolder`, `/v1/filemgr/updateShareFolderInfo`, `/v2/filemgr/delSharedFolder`, `/v2/filemgr/pathAcl`, `/v1/filemgr/modifyPathAlc` |
| Files | `files` | S4 | `/v2/filemgr/getDirFileListV2`, `/v2/filemgr/createFolder`, `/v2/filemgr/cpOrMvPath`, `/v2/filemgr/delPaths`, `/v2/filemgr/rename`, `/v1/filemgr/fileUploadV2`, `/v2/filemgr/addPathsTask`, `/v2/filemgr/getDownloadToken`, `/v2/filemgr/downloadFile`, `/v1/filemgr/pathExist`, `/v1/filemgr/getVolumes`, `/v1/filemgr/getPathFreeSize`, `/v1/filemgr/determinePath`, `/v1/desktop/task/list`, `/v1/desktop/task/count` |
| iSCSI | `iscsi` | S5 | `/v1/iscsi/lun`, `/v1/iscsi/lun/exist`, `/v1/iscsi/lun/predict`, `/v1/iscsi/lun/page`, `/v1/iscsi/group`, `/v1/iscsi/group/exist`, `/v1/iscsi/group/bind`, `/v1/iscsi/group/check`, `/v1/iscsi/group/predict`, `/v1/iscsi/target`, `/v1/iscsi/target/conn`, `/v1/iscsi/target/predict`, `/v1/iscsi/target/exist`, `/v1/iscsi/target/page`, `/v1/iscsi/target/enable`, `/v1/iscsi/target/disable`, `/v1/iscsi/target/deleteWithLun`, `/v1/iscsi/target/checkCustomPassword`, `/v1/iscsi/setting`, `/v1/iscsi/setting/portCheck`, `/v1/iscsi/setting/checkCustomPassword`, `/v1/iscsi/popup` |
| Volumes / storage | `volumes` | S6 | `/v1/storage/volume/list`, `/v1/storage/volume/name`, `/v1/storage/volume/createWithPool`, `/v1/storage/volume/delete`, `/v1/storage/volume/spaceUsage` |
| Apps | `apps` | S7 | `/v1/app/list`, `/v1/app/info`, `/v1/app/preCheckInstall`, `/v1/app/install`, `/v1/app/uninstall`, `/v1/app/ctl`, `/v1/app/service/status`, `/v1/app/states` |
| Network | `network` | S7 | `/v1/network/iface/list`, `/v1/network/iface/set`, `/v1/network/general/get`, `/v1/network/general/set`, `/v1/network/general/gateway_get`, `/v1/network/general/gateway_set`, `/v1/network/ipv6/nominate` |
| System | `system` | S1 | `/v1/sysinfo/machine/common`, `/v1/firmware/version/is_new`, `/v1/firmware/status`, `/v1/taskmgr/stat/get_all` |
| Logs | `logs` | S8 | `/v1/log/query`, `/v1/log/usersandmodules`, `/v1/log/export` |
| Snapshots | `snapshots` | S8 | `/v1/snapshot/snapshot` (GET/POST/PUT/DELETE), `/v1/snapshot/snapshot/clone`, `/v1/snapshot/folder/home`, `/v1/snapshot/folder/share` |
| Downloads | `downloads` | S8 | `/v1/downloadCenter/download/getPath`, `/v1/downloadCenter/download/globalSpeed`, `/v1/downloadCenter/download/getListV3`, `/v1/downloadCenter/complete/getListV2`, `/v1/downloadCenter/download/add`, `/v1/downloadCenter/download/deleteTask` |
| Photos | `photos` | S9 | `/v5/photo/setting/general`, `/v5/photo/setting/app`, `/v5/photo/setting/folder` (GET/POST reindex/add/del/default), `/v5/photo/setting/folder/status`, `/v5/photo/album/list`, `/v5/photo/album/info`, `/v5/photo/album/create`, `/v5/photo/album/rename`, `/v5/photo/album/delete`, `/v5/photo/album/picture/list`, `/v5/photo/album/item/add`, `/v5/photo/picture/timeline/list`, `/v5/photo/picture/timeline/node`, `/v5/photo/picture/folder/list`, `/v5/photo/picture/folder/tree`, `/v5/photo/picture/info` |
| Theater | `theater` | S10 | `/v1/video/media_lib/*` (GET/POST), `/v2/video/media_lib/modify_name`, `/v1/video/{preferences,data_source,skipper,all,recently_played,recently_update,collection,search}/*` |
| Recycle Bin | `recyclebin` | S10 | `/v1/filemgr/{getRecycleConf,setRecycleConf,switchRecycle,restoreRecycle,emptyRecycleBin,taskPlanList,shares,addPlan,editScheduledTask,rmPlan}`, `/v2/filemgr/{getRecycleList,getDirFileListV2,delPaths}` |
| Sync & Backup | `syncbackup` | S11 | `/v1/web/sync/general/get`, `/v1/web/sync/warn/list`, `/v1/web/sync/connection/list`, `/v2/web/syncbackup/task/list`, `/v2/web/syncbackup/task/create`, `/v2/web/syncbackup/task/update`, `/v1/web/sync/<protocol>/connection/create`, `/v1/web/sync/task/detail`, `/v2/web/syncbackup/task/action/start`, `/v2/web/syncbackup/task/action/stop`, `/v2/web/syncbackup/task/delete`, `/v1/web/sync/taskname/check`, `/v2/web/syncbackup/task/path/check`, `/v2/web/syncbackup/depend/storage/pool`, `/v1/web/sync/log/task/summary`, `/v1/web/sync/log/task/list`, `/v1/web/sync/log/transfer/search`, `/v1/web/sync/log/operation/search`, `/v1/web/sync/syncthing/device/sn`, `/v1/sync/syncthing/apiKey`, `/v1/web/sync/syncthing/connection/config` |

## Capture

The inventory is produced by the Playwright capture script in
`tools/capture`; see [ADR-0001](adr/0001-reverse-engineering-methodology.md)
for the methodology. Re-validation after a NAS update is a documented
mechanical step: re-run the script, diff the endpoint list against this
inventory, and update the mock and the tested-version table — see
`tools/capture/README.md` for the full ritual.
