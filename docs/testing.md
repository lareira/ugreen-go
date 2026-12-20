# Testing

> **Status: auth + system + users + groups + shares + volumes + files + apps + syncbackup + logs + iscsi + network + snapshots + downloads + photos + theater + recyclebin landed.** The mock UGOS server in
> `internal/mockugos` is in place and exercised end-to-end by
> `client/mock_test.go`. The client package's transport — base URL, standard
> headers, envelope parsing, TLS options, pagination — landed with issue #4
> and is covered by `client/transport_test.go`. Auth — the RSA login
> handshake and per-request token sealing — landed with issue #5 and is
> covered by `client/auth_test.go`. The heartbeat connectivity probe landed
> with issue #50 and is covered by `client/heartbeat_test.go`. The auth
> lifecycle — logout and session check — landed with issue #49 and is
> covered by `client/auth_test.go`. Typed errors and automatic single-flight
> re-auth landed with issue #6 and are covered by `client/errors_test.go`
> and `client/reauth_test.go`. The async task machinery — the `Task` handle
> with `Wait` and `Status` — landed with issue #7 and is covered by
> `client/task_test.go`; the list-based polling of the desktop task list
> (`NewTaskList`, numeric-status mapping) landed with issue #16 and is
> covered by the same file. The SDK-side validation layer — the `validate`
> package and its `Login` integration — landed with issue #8 and is covered
> by `validate/validate_test.go` and `client/validate_test.go`. The CLI
> skeleton — the `ugreen <domain> <action>` structure, `-o json`, `--dry-run`,
> session caching, and error-code decoration — landed with issue #9 and is
> covered by `cmd/ugreen/*_test.go`; the session-restore client API
> (`RestoreSession`, `Session`, `CodeName`) is covered by
> `client/session_test.go`. The MCP server — streamable HTTP, the
> `ugreen_<domain>_<action>` tool set, bearer-token endpoint auth, and
> env-var configuration — landed with issue #11 and is covered by
> `cmd/ugreen-mcp/server_test.go`. The system domain — hardware, firmware,
> live readings, and the version contract — landed with issue #12 and is
> covered by `system/system_test.go`, `system/version_test.go`,
> `cmd/ugreen/system_test.go`, and the system tools in
> `cmd/ugreen-mcp/server_test.go`; the build-tagged integration tests live
> in `system/integration_test.go`. The volumes domain — list, create,
> delete, and usage — landed with issue #17 and is covered by
> `volumes/volumes_test.go`, `client/headers_test.go` (the sealed-password
> and extra-headers client API), `cmd/ugreen/volumes_test.go`, and the
> volume tools in `cmd/ugreen-mcp/server_test.go`; the env-flag-gated
> integration tests live in `volumes/integration_test.go`. The volume
> integration tests also captured three new error codes from the real NAS
> (1006 password decryption failed, 1115 incorrect password, 9999
> operation failed), added to the client's code table. The files domain —
> list, create, upload, download, move, copy, delete, and rename — landed
> with issue #16 and is covered by `files/files_test.go`,
> `client/raw_test.go` (the raw-body and version-prefix-routing client API),
> `client/task_test.go` (the list-based task polling), `cmd/ugreen/files_test.go`,
> and the file tools in `cmd/ugreen-mcp/server_test.go`; the env-flag-gated
> integration tests live in `files/integration_test.go`. The files capture
> also added two new error codes to the client's code table (1301 access
> not allowed, 1321 source and destination are the same). The apps domain —
> list, inspect, install, uninstall, start, stop, and service status —
> landed with issue #19 and is covered by `apps/apps_test.go`,
> `client/task_test.go` (the `NewTaskFunc` polling path),
> `cmd/ugreen/apps_test.go`, and the app tools in
> `cmd/ugreen-mcp/server_test.go`; the env-flag-gated integration tests
> live in `apps/integration_test.go` (`UGREEN_TEST_APPS=1`). The apps
> capture added error code 7026 "app workflow running" to the client's
> code table. Live validation against UGOS Pro 1.17.0.0095 found three
> wire details now pinned by tests and docs: `install` is an enum
> (0/1/2, with 2 = installed + update available), the NAS filters the
> catalog by `client-version` (a value that parses to 0 hides two Docker
> apps, 38 vs 40), and start/stop are eventually consistent, so the
> integration test polls `Status` for the state flip. The Sync & Backup
> domain — settings, warnings, connections, tasks, task control, task
> name/path checks, storage pools, logs, and Syncthing device settings —
> landed with issue #26 and is covered by `syncbackup/syncbackup_test.go`,
> `cmd/ugreen/syncbackup_test.go`, and
> `cmd/ugreen-mcp/syncbackup_test.go`; the read-only build-tagged
> integration tests live in `syncbackup/integration_test.go`. The logs
> domain — event/transfer query with filters and pagination, the
> users-and-modules filter metadata, and the CSV/HTML export — landed with
> issue #21 and is covered by `logs/logs_test.go`, `client/raw_test.go`
> (the authenticated raw GET, `GetRawWithSession`),
> `cmd/ugreen/logs_test.go`, and `cmd/ugreen-mcp/logs_test.go`; the
> read-only build-tagged integration tests live in
> `logs/integration_test.go`. The users domain — list, get, create,
> update, delete, and the name/password validators — landed with issue
> #13 and is covered by `users/users_test.go`, `cmd/ugreen/users_test.go`,
> and `cmd/ugreen-mcp/users_test.go`; the build-tagged integration tests
> live in `users/integration_test.go`. The groups domain — list, get,
> create, read-modify-write update, and delete, with membership that
> references users — landed with issue #14 and is covered by
> `groups/groups_test.go`, `cmd/ugreen/groups_test.go`, and
> `cmd/ugreen-mcp/groups_test.go`; the build-tagged integration tests live
> in `groups/integration_test.go`. The shares domain — list, get, create,
> read-modify-write update, delete, and the per-path access rules that
> reference users and groups — landed with issue #15 and is covered by
> `shares/shares_test.go`, `cmd/ugreen/shares_test.go`, and
> `cmd/ugreen-mcp/shares_test.go`; the build-tagged integration tests live
> in `shares/integration_test.go`. The snapshots domain — folders, list,
> create, read-modify-write edit, body-carrying delete, and clone — landed
> with issue #22 and is covered by `snapshots/snapshots_test.go`,
> `cmd/ugreen/snapshots_test.go`, and `cmd/ugreen-mcp/snapshots_test.go`;
> the build-tagged integration tests live in
> `snapshots/integration_test.go`. The downloads domain — target/status,
> running and finished listings, the multipart queue with its task Wait, and
> the query-string remove — landed with issue #23 and is covered by
> `downloads/downloads_test.go`, `cmd/ugreen/downloads_test.go`, and
> `cmd/ugreen-mcp/downloads_test.go`; the build-tagged integration tests live
> in `downloads/integration_test.go`. The photos domain — settings, folder
> range, folder browser/tree, timeline, album CRUD, and the
> thumbnail-regeneration RPC with its task Wait — landed with issue #24 and
> is covered by `photos/photos_test.go`, `cmd/ugreen/photos_test.go`, and
> `cmd/ugreen-mcp/photos_test.go`; the read-only build-tagged integration
> tests live in `photos/integration_test.go`, with the reindex test gated by
> `UGREEN_TEST_PHOTOS=1`. The Theater domain — media-library CRUD, the scan
> task, users and permissions, preferences and data sources, videos,
> collections, and the recently played/updated lists — landed with issue #25
> and is covered by `theater/theater_test.go`, `cmd/ugreen/theater_test.go`,
> and `cmd/ugreen-mcp/theater_test.go`; the read-only build-tagged integration
> tests live in `theater/integration_test.go`, with the library lifecycle test
> gated by `UGREEN_TEST_THEATER=1` and a folder in `UGREEN_THEATER_FOLDER`.
> The Recycle Bin domain — the settings switches, bins, listings, restore,
> empty/permanent delete, and cleanup plans — landed with issue #25 and is
> covered by `recyclebin/recyclebin_test.go`, `cmd/ugreen/recycle_test.go`,
> and `cmd/ugreen-mcp/recycle_test.go`; the read-only build-tagged integration
> tests live in `recyclebin/integration_test.go`. Credential management —
> the shared `internal/credentials` resolver, secret files, atomic writes,
> stdin passwords, certificate pinning, and MCP token bootstrap — landed
> with issue #82 and is covered by `internal/credentials/credentials_test.go`,
> `cmd/ugreen/credentials_test.go`, and the config tests in
> `cmd/ugreen-mcp/server_test.go`.

## Single test seam

All unit tests — SDK, CLI, and MCP — go through **one seam**: the `client`
package's HTTP boundary. Nothing else in the codebase talks to the network.

Unit tests run against a **mock UGOS server** built on `httptest` that emulates
the real API semantics:

- the `{code, msg, data, time}` response envelope;
- `x-ugreen-token` / `x-ugreen-security-key` header validation;
- the RSA login handshake (`/v1/verify/check` → `/v1/verify/login`);
- the public heartbeat probe (`/v1/verify/heartbeat`, no auth);
- the session check (`/v1/verify/is_login`) and logout (`/v1/verify/logout`);
- error codes (1003 bad credentials, 1024 auth expired, 1010 token empty);
- pagination (`page` / `page_size`);
- async task endpoints.

The mock server is the single source of wire-protocol truth, mirroring how the
real NAS was captured. Tests assert **external behavior only** (request /
response semantics through the client seam), not implementation details.

## Mock server

The mock lives in `internal/mockugos` and is the only network seam used by
unit tests. It emulates the envelope, the RSA login handshake, header
validation, error codes 1003/1010/1024, pagination, and async tasks. Its
built-in test endpoints are:

| Method | Path | Purpose |
| --- | --- | --- |
| POST | `/v1/verify/check` | RSA public key handshake (`X-Rsa-Token` header) |
| POST | `/v1/verify/login` | credential check, issues a session |
| GET | `/v1/verify/heartbeat` | public connectivity probe (no auth) |
| GET | `/v1/verify/is_login` | session check (auth required) |
| PUT | `/v1/verify/logout` | ends the session (auth required) |
| GET | `/v1/sysinfo/machine/common` | device identity + hardware (auth required) |
| GET | `/v1/firmware/version/is_new` | firmware version check (auth required) |
| GET | `/v1/firmware/status` | firmware update state (auth required) |
| GET | `/v1/taskmgr/stat/get_all` | live system readings (auth required) |
| GET | `/v1/storage/volume/list` | volume list (auth required) |
| GET | `/v1/storage/volume/name` | next auto-generated volume name (auth required) |
| POST | `/v1/storage/volume/createWithPool` | create a volume (auth required) |
| POST | `/v1/storage/volume/delete` | delete a volume, password-protected (auth required) |
| GET | `/v1/storage/volume/spaceUsage` | volume space usage (auth required) |
| GET | `/v1/web/sync/general/get` | Sync & Backup global settings (auth required) |
| GET | `/v1/web/sync/warn/list` | Sync & Backup warnings + log level (auth required) |
| GET | `/v1/web/sync/connection/list` | remote sync/backup connections (auth required) |
| GET | `/v2/web/syncbackup/task/list` | sync/backup tasks, paginated (auth required) |
| POST | `/v2/web/syncbackup/task/create` | create a task (auth required) |
| POST | `/v2/web/syncbackup/task/update` | update a task (auth required) |
| POST | `/v1/web/sync/<protocol>/connection/create` | create a remote connection (auth required) |
| GET | `/v1/web/sync/task/detail` | one task's live progress (auth required) |
| POST | `/v2/web/syncbackup/task/action/start` | start a task (auth required) |
| POST | `/v2/web/syncbackup/task/action/stop` | stop a task (auth required) |
| DELETE | `/v2/web/syncbackup/task/delete` | delete a task (auth required) |
| GET | `/v1/web/sync/taskname/check` | task-name duplicate check (auth required) |
| POST | `/v2/web/syncbackup/task/path/check` | NAS path readability check (auth required) |
| GET | `/v2/web/syncbackup/depend/storage/pool` | storage pools available as backup targets (auth required) |
| GET | `/v1/web/sync/log/task/summary` | transfer log summary (auth required) |
| GET | `/v1/web/sync/log/task/list` | task log-filter entries (auth required) |
| GET | `/v1/web/sync/log/transfer/search` | transfer log (auth required) |
| GET | `/v1/web/sync/log/operation/search` | operation log (auth required) |
| GET | `/v1/web/sync/syncthing/device/sn` | Syncthing device serial number (auth required) |
| GET | `/v1/log/query` | event/transfer log query, filtered and paginated by `size` (auth required) |
| GET | `/v1/log/usersandmodules` | users and modules that appear in the log (auth required) |
| GET | `/v1/log/export` | CSV/HTML log export, raw body (auth required) |
| GET | `/v1/user/list` | user list (auth required) |
| GET | `/v1/user/uid/{uid}` | one user (auth required) |
| POST | `/v1/user/create` | create a user (auth required) |
| POST | `/v1/user/edit` | update a user (auth required) |
| DELETE | `/v1/user/delete` | delete users, password-protected (auth required) |
| POST | `/v1/user/name/check` | username availability validator (auth required) |
| POST | `/v1/user/rule/password` | password-policy validator (auth required) |
| GET | `/v1/group/list` | user-group list (auth required) |
| GET | `/v1/group/info/{gid}` | one user group (auth required) |
| POST | `/v1/group/create` | create a user group (auth required) |
| POST | `/v1/group/edit` | update a user group (auth required) |
| DELETE | `/v1/group/delete` | delete user groups (auth required) |
| GET | `/v1/iscsi/lun` | LUN list (auth required) |
| POST | `/v1/iscsi/lun` | create a LUN (auth required) |
| PUT | `/v1/iscsi/lun?id={id}` | update a LUN (auth required) |
| DELETE | `/v1/iscsi/lun` | delete LUNs, password-protected (auth required) |
| GET | `/v1/iscsi/lun/exist` | LUN-name availability (auth required) |
| GET | `/v1/iscsi/lun/predict` | next LUN name (auth required) |
| GET | `/v1/iscsi/lun/page` | LUN page index (auth required) |
| GET | `/v1/iscsi/group` | initiator-group list (auth required) |
| POST | `/v1/iscsi/group` | create a group (auth required) |
| PUT | `/v1/iscsi/group?id={id}` | update a group (auth required) |
| DELETE | `/v1/iscsi/group` | delete groups (auth required) |
| GET | `/v1/iscsi/group/exist` | group-name availability (auth required) |
| GET | `/v1/iscsi/group/bind` | LUNs bound to a group (auth required) |
| POST | `/v1/iscsi/group/check` | IQN bindings (auth required) |
| GET | `/v1/iscsi/group/predict` | next group name (auth required) |
| GET | `/v1/iscsi/target` | target list (auth required) |
| POST | `/v1/iscsi/target` | create a target (auth required) |
| PUT | `/v1/iscsi/target?id={id}` | update a target (auth required) |
| DELETE | `/v1/iscsi/target` | delete targets (auth required) |
| POST | `/v1/iscsi/target/deleteWithLun` | delete a target and its LUNs, password-protected (auth required) |
| POST | `/v1/iscsi/target/enable?id={id}` | enable a target (auth required) |
| POST | `/v1/iscsi/target/disable?id={id}` | disable a target (auth required) |
| GET | `/v1/iscsi/target/conn` | initiator connections (auth required) |
| GET | `/v1/iscsi/target/predict` | next target name and IQN (auth required) |
| GET | `/v1/iscsi/target/exist` | target name/IQN availability (auth required) |
| GET | `/v1/iscsi/target/page` | target page index (auth required) |
| GET | `/v1/iscsi/setting` | global settings (auth required) |
| POST | `/v1/iscsi/setting` | update global settings (auth required) |
| GET | `/v1/iscsi/setting/portCheck` | port availability (auth required) |
| GET | `/v1/network/iface/list` | interface list (auth required) |
| POST | `/v1/network/iface/set` | update an interface (auth required) |
| GET | `/v1/network/general/get` | general network settings (auth required) |
| POST | `/v1/network/general/set` | update general network settings (auth required) |
| GET | `/v1/network/general/gateway_get` | default gateways (auth required) |
| POST | `/v1/network/general/gateway_set` | reorder default gateways (auth required) |
| GET | `/v1/network/ipv6/nominate` | IPv6 nominee (auth required) |
| GET | `/v1/snapshot/folder/home` | home folders that can hold snapshots, paginated (auth required) |
| GET | `/v1/snapshot/folder/share` | shared folders that can hold snapshots, paginated (auth required) |
| GET | `/v1/snapshot/snapshot` | one folder's snapshots, paginated (auth required) |
| POST | `/v1/snapshot/snapshot` | create a snapshot (auth required) |
| PUT | `/v1/snapshot/snapshot` | edit a snapshot's description/lock (auth required) |
| DELETE | `/v1/snapshot/snapshot` | delete snapshots, ids in the body (auth required) |
| POST | `/v1/snapshot/snapshot/clone` | clone a snapshot into a new share (auth required) |
| GET | `/v1/downloadCenter/download/getPath` | download target directory and free space (auth required) |
| GET | `/v1/downloadCenter/download/globalSpeed` | download rates and task counts (auth required) |
| GET | `/v1/downloadCenter/download/getListV3` | running downloads, paginated (auth required) |
| GET | `/v5/photo/setting/general` | Photos general settings (auth required) |
| GET | `/v5/photo/setting/app` | Photos app state (auth required) |
| GET | `/v5/photo/setting/folder` | photo folder range + reindex state (auth required) |
| GET | `/v5/photo/setting/folder/status` | folder-range readiness (auth required) |
| POST | `/v5/photo/setting/folder/reindex` | thumbnail regeneration, async (auth required) |
| POST | `/v5/photo/setting/folder/add` / `del` / `default` | folder-range writes (auth required) |
| POST | `/v5/photo/album/list` | photo albums, paginated (auth required) |
| GET | `/v5/photo/album/info` | one album (auth required) |
| POST | `/v5/photo/album/create` / `rename` / `delete` | album CRUD (auth required) |
| POST | `/v5/photo/album/picture/list` / `item/add` | album pictures (auth required) |
| POST | `/v5/photo/picture/timeline/list` / `node` | photo timeline (auth required) |
| POST | `/v5/photo/picture/folder/list` / `tree` | photo folder browser (auth required) |
| GET | `/v5/photo/picture/info` | one picture (auth required) |
| GET | `/v1/video/media_lib/get_all` | Theater media libraries (auth required) |
| GET/POST | `/v1/video/media_lib/get`, `/create`, `/modify`, `/delete`, `/sort`, `/scan`, `/scan/status` | media libraries and their scan (auth required) |
| POST | `/v2/video/media_lib/modify_name` | rename a media library (auth required) |
| GET/POST | `/v1/video/preferences/*`, `/v1/video/data_source/*` | Theater preferences and metadata sources (auth required) |
| GET/POST | `/v1/video/all`, `/recently_played/*`, `/recently_update/*`, `/collection/*`, `/search` | Theater videos, collections, and history (auth required) |
| GET/POST | `/v1/filemgr/getRecycleConf`, `/setRecycleConf`, `/switchRecycle`, `/restoreRecycle`, `/emptyRecycleBin` | Recycle Bin switches and actions (auth required) |
| GET | `/v2/filemgr/getRecycleList` | share and user recycle bins (auth required) |
| POST | `/v2/filemgr/getDirFileListV2` with `is_access_recycle` | list a recycle bin (auth required) |
| GET/POST/DELETE | `/v1/filemgr/taskPlanList`, `/shares`, `/addPlan`, `/editScheduledTask`, `/rmPlan` | Recycle Bin cleanup plans (auth required) |
| GET | `/v1/downloadCenter/complete/getListV2` | finished downloads, paginated (auth required) |
| POST | `/v1/downloadCenter/download/add` | queue a download, multipart form (auth required) |
| DELETE | `/v1/downloadCenter/download/deleteTask` | remove a download task (auth required) |
| GET | `/v1/filemgr/getShareList` | shared-folder list (auth required) |
| GET | `/v1/filemgr/getShareFolderInfo` | one share's settings (auth required) |
| POST | `/v2/filemgr/createShareFolder` | create a share (auth required) |
| POST | `/v1/filemgr/updateShareFolderInfo` | update share settings (auth required) |
| DELETE | `/v2/filemgr/delSharedFolder` | delete a share, password-protected (auth required) |
| GET | `/v2/filemgr/pathAcl` | share access rules (auth required) |
| POST | `/v1/filemgr/modifyPathAlc` | change share access rules (auth required) |
| GET | `/v1/sync/syncthing/apiKey` | Syncthing API key (auth required) |
| GET | `/v1/web/sync/syncthing/connection/config` | Syncthing relay configuration (auth required) |
| POST | `/v2/filemgr/getDirFileListV2` | list a directory's children (auth required) |
| POST | `/v2/filemgr/createFolder` | create a folder (auth required) |
| POST | `/v2/filemgr/cpOrMvPath` | move/copy paths — creates an async task (auth required) |
| POST | `/v2/filemgr/delPaths` | delete paths (auth required) |
| POST | `/v2/filemgr/rename` | rename a path (auth required) |
| POST | `/v1/filemgr/fileUploadV2` | upload a file, raw bytes (auth required) |
| POST | `/v2/filemgr/addPathsTask` | download step 1 (auth required) |
| GET | `/v2/filemgr/getDownloadToken` | download step 2 (auth required) |
| GET | `/v2/filemgr/downloadFile` | download step 3 — token-authenticated, **no auth headers** |
| POST | `/v1/filemgr/pathExist` | path existence check (auth required) |
| GET | `/v1/filemgr/getVolumes` | browsable volumes (auth required) |
| POST | `/v1/filemgr/getPathFreeSize` | free bytes of a path (auth required) |
| GET | `/v1/filemgr/determinePath` | canonical path (auth required) |
| GET | `/v1/desktop/task/list` | desktop task list, numeric statuses (auth required) |
| GET | `/v1/desktop/task/count` | task counts by state (auth required) |
| GET | `/v1/test/paginated` | paginated dataset (see `SetPaginatedData`) |
| POST | `/v1/test/task` | creates an async task |
| GET | `/v1/test/task/status` | polls a task's status |

Tests register additional endpoints with `Handle` (auth required) or
`HandlePublic` (no auth — for transport tests that don't need a session,
such as TLS and header tests) and respond with `Success` or `Error`. The
paginated and task response shapes are the mock's contract, provisional
until the real shapes are captured and verified (S1+). See the package docs
for the full API.

The mock's own tests (`internal/mockugos/mockugos_test.go`) are the one
exception to the single seam: a few cases the client cannot express (raw
envelope access, custom auth headers) use a local `doRaw` helper against the
mock directly. Everything else goes through the client.

The `validate` package's tests (`validate/validate_test.go`) are a second
exception of a different kind: validation is pure logic with no network
involvement, so its public API is the seam under test, with no mock at all.
The client-side proof that validation runs before requests are sent
(`client/validate_test.go`) goes through the mock like everything else.

The CLI's session-store tests (`cmd/ugreen/session_test.go`) are a third
exception of the same kind: auth.json / session.json are pure file I/O
(modes, missing/corrupt files) with no network involvement, so they are
tested directly. The CLI's command tests (`cmd/ugreen/auth_test.go`,
`cmd/ugreen/root_test.go`) go through the mock like everything else. The
list-edit helpers (`cmd/ugreen/update.go`) are pure logic with no network
involvement, so `cmd/ugreen/update_test.go` exercises them directly
(including the object-list `match=` selector); the overlay helpers and
the CLI proof that update commands apply them read-modify-write run
against the mock in `cmd/ugreen/syncbackup_test.go` (issue #10).

`client/errors_test.go`'s `TestRetryableNetworkErrors` is a fourth, narrow
exception: the mock cannot produce network-level failures (connection
refused, timeouts), so that test exercises `Retryable` against a real
closed port and hand-built `net.Error` values. Everything else in the
client tests goes through the mock.

The MCP server's endpoint-auth tests (`cmd/ugreen-mcp/server_test.go`) are
a fifth, narrow exception of the mock's kind: the bearer-token middleware
is the MCP server's own HTTP boundary, so `TestBearerToken` posts raw
initialize requests at it to assert the 401s. Everything else in the MCP
tests — tool registration and invocation — goes through the client seam
against the mock.

The shared credential resolver's tests
(`internal/credentials/credentials_test.go`) are a sixth exception of the
file-I/O kind: precedence, secret files, atomic writes, fingerprint
normalization, and permission warnings are pure logic and file I/O with no
network involvement, so they are tested directly. The CLI and MCP proofs
that auth.json drives a real login (`cmd/ugreen/credentials_test.go`,
`TestLoadConfigFromAuthFile`) still go through the mock like everything
else.

## What is tested

| Module | Coverage |
| --- | --- |
| `client` | transport, envelope, pagination, TLS (issue #4); auth, login handshake, token sealing (issue #5); typed errors, re-auth (issue #6); async task machinery (issue #7); SDK-side validation of Login and New's conditional host (issue #8); session restore, session getter, error-code names, auth-expired classification, login system-version capture (issues #9, #12); raw-body requests, token-authenticated raw GET, authenticated raw GET with re-auth, v1/v2 path routing (issues #16, #21); list-based task polling with numeric-status mapping (issue #16); function-backed task status (`NewTaskFunc`, issue #19); DELETE with a JSON body (`DeleteWithBody`, issue #22) |
| `validate` | required-field and conditional checks, error aggregation (issue #8) |
| `system` | machine info, firmware version/status, live readings, error paths, version contract (CheckVersion/VersionString) (issue #12) |
| `files` | list, create folder, move/copy (async task flow), delete, rename, upload (raw bytes), download (3-step token flow), path validators, error paths, validation (issue #16) |
| `apps` | list (installed and full-catalog request bodies), install/uninstall async tasks (expected-type terminal detection, missing/stale state guards, response seed), start/stop/status, info, states, install enum, error paths (issue #19) |
| `syncbackup` | general settings, warnings, connections (list/create, protocol validation), tasks (create/update/list/detail, read-modify-write update), task control (start/stop/delete), task name/path checks, storage pools, logs, Syncthing device settings, pagination, validation, error paths (issue #26) |
| `logs` | query defaults, repeated module/level/operator filters, keyword and time range, pagination by `size`, null `log_list`, transfer log, users and modules, CSV/HTML export, error paths, format validation (issue #21) |
| `users` | list, get, create (sealed password + policy validator, duplicate 1007), read-modify-write update (unexposed fields preserved), password update, delete (sealed X-CurPass-Token, wrong password 1115), name/password validators, validation before requests, error paths (issue #13) |
| `groups` | list, get, create (member names resolved to users), read-modify-write update (whole member list preserved), delete, name/description validation before requests, unknown-member 9999, error paths (issue #14) |
| `shares` | list, get, create (defaults, access rules referencing users and groups), read-modify-write update (nested settings shape), password-protected delete (wrong password 1115), path ACL read/change (select vs effective masks), name/quota/unit/permission validation before requests, error paths (issue #15) |
| `iscsi` | LUN list/create/read-modify-write update/password-protected delete, group list/create/update/delete and helpers, target list/create/update/delete/enable/disable/connections and helpers, settings get/read-modify-write set/port check, CHAP password sealing, validation before requests, error paths (issue #18) |
| `network` | interface list (selectors), get by name/label, read-modify-write update with per-kind Ethernet/bond/bridge/Wi-Fi/Thunderbolt bodies, general settings read-modify-write (proxy preserved), default gateway reorder, IPv6 nominee, validation before requests, error paths (issue #20) |
| `snapshots` | snapshot folders (all pages), folder-name resolution (shares before homes), snapshot list (all pages, mandatory paging), create/edit/clone bodies, body-carrying delete (locked snapshots included), validation before requests, error paths (issue #22) |
| `downloads` | target directory, global speed, running/finished listings (all pages, null result), multipart add with the task Wait over both listings, failure surfacing, query-string remove, validation before requests, error paths (issue #23) |
| `photos` | general settings and app state, folder range and folder-range readiness, folder add/remove/default, folder tree and browser, timeline and timeline markers, picture info, album list/get/create/rename/delete/pictures, add-to-albums, the reindex RPC's task Wait over folder settings, validation before requests, error paths (issue #24) |
| `theater` | media-library list/get/create/modify/rename/delete/sort, folder check, scan status and the scan RPC's task Wait, users and permissions, preferences, data sources, videos, collections (CRUD and membership), recently played/updated, and search; validation before requests, error paths (issue #25) |
| `recyclebin` | settings switches, bins, root and folder listings, restore, empty (named paths and roots), permanent delete with #recycle and force guards, cleanup plans (list/choices/add/edit/remove); traversal and validation guards, error paths (issue #25) |
| Domain packages | per-domain request/response semantics |
| `internal/credentials` | precedence (flag > env > `_FILE` > auth.json > error), per-field mixing, secret files (newline trimming, empty rejection), atomic 0600 writes, permission warnings, fingerprint normalization, MCP token resolution, host-scoped TLS trust (issue #82) |
| `cmd/ugreen` | command structure, auth commands (login/logout/status), system commands (info/firmware/stats) with the version warning, volume commands (list/create/delete/usage), files commands (list/create/move/copy/delete/rename/upload/download) with the async Wait, apps commands (list/install/uninstall/start/stop/status) with the async Wait, syncbackup commands (status/connections/tasks/logs/pools/device/api-key) with task create/update/control, user commands (list/get/create/update/delete) with read-modify-write update and incremental group edits, group commands (list/get/create/update/delete) with read-modify-write update and incremental member edits, share commands (list/get/create/update/delete/permissions/set-permissions) with read-modify-write settings and user/group access rules, iSCSI commands (lun/target/group/settings) with read-modify-write updates, network commands (interface/general/gateway/ipv6) with read-modify-write updates and incremental DNS edits, snapshot commands (folders/list/create/edit/delete/clone) with read-modify-write edit and body-carrying delete, downloads commands (list/status/add/remove) with the async Wait and multipart preview, photos commands (timeline/nodes/browse/tree/picture/albums/album/folders/folder/settings/status/reindex) with the async reindex Wait and dry-run previews, theater commands (libraries/library/scan/scan-status/users/videos/search/collections/collection/recent/preferences/data-source) with the async scan Wait and dry-run previews, recycle commands (status/config/list/files/restore/empty/delete/enable/disable/plan) with the force guards and dry-run previews, update semantics (read-modify-write and `--set-`/`--add-`/`--rm-` list edits; the object-list `match=` selector is unit-tested in `update_test.go` pending a nested-list command), logs commands (list/filters/export), `-o json`, `--dry-run`, session caching with chmod 600, re-login on expiry, error-code decoration, stdin passwords, certificate pinning, auth.json-only login, MCP token bootstrap and client registration — all against the mock (issues #9, #10, #12, #17, #16, #19, #26, #21, #13, #14, #15, #18, #20, #22, #23, #24, #25, #82) |
| `cmd/ugreen-mcp` | tool registration and invocation (auth + system + users + groups + shares + volumes + files + apps + syncbackup + logs + iscsi + network + snapshots + downloads + photos + theater + recycle), bearer-token endpoint auth, shared env/auth.json/secret-file configuration, non-loopback token warning — all against the mock (issues #11, #12, #13, #14, #15, #17, #16, #19, #26, #21, #18, #20, #22, #23, #24, #25, #82) |

## Running unit tests

```sh
go test ./...
```

## Integration tests (real NAS)

The same `client` interface pointed at a real NAS via env vars, gated by a
build tag. Run manually against the owner's NAS, **never in CI**.

```sh
UGREEN_HOST=https://nas.local:9443 \
UGREEN_USER=agent \
UGREEN_PASSWORD=... \
go test -tags=integration ./...
```

The system domain's integration tests (`system/integration_test.go`,
issue #12) are read-only: they fetch machine info, firmware state, and
live readings, cross-check the encoded firmware version against the
machine's system_version, and exercise the version contract against the
reported UGOS version (logging the warning, never failing).

The volumes domain's integration tests (`volumes/integration_test.go`,
issue #17) are gated behind `UGREEN_TEST_VOLUMES=1` — volume creation is
the riskiest operation in the SDK, so it only runs when explicitly
enabled, and never in CI. They create a small volume, list it, read its
space usage, and delete it. The NAS auto-names created volumes, so the
test identifies its volume by diffing the list before and after creation
and marks it with a unique description (`voltest-<timestamp>`) via the
captured describe endpoint — the unique-prefix rule applied to the
description, since the name cannot be prefixed. Cleanup is registered
immediately after creation and deletes every volume the test created, so
a failed or interrupted run cannot leave volumes behind. A second test
verifies the 1115 incorrect-password error without creating anything.

The files domain's integration tests (`files/integration_test.go`, issue
#16) are gated behind `UGREEN_TEST_FILES=1`. They create a
uniquely-prefixed folder (`files-<timestamp>`) directly under the first
volume's root, then exercise the full operation set inside it: create
folder, upload, list, download (round-tripping the bytes), move (async,
waited), copy (async, waited), rename, and delete. Cleanup is registered
immediately after creation and deletes the test folder, so a failed or
interrupted run cannot leave test data behind.

The Sync & Backup domain's integration tests
(`syncbackup/integration_test.go`, issue #26) are gated by the
integration build tag and are read-only: they read the app's settings,
warnings, connections, tasks (and the first task's detail), storage
pools, logs, and Syncthing device settings, and check a fresh task name
is free. Task control (start/stop/delete) is not exercised against the
real NAS because it mutates a real backup schedule; it is covered by the
mock-based unit tests.

The users domain's integration tests (`users/integration_test.go`, issue
#13) have a read-only test that lists users and reads the configured
account, and a mutating test gated behind `UGREEN_TEST_USERS=1`. The
mutating test creates a uniquely-prefixed account (`tfuser<ts>`),
exercises list/get/validators/read-modify-write update/delete, and
deletes it in a `t.Cleanup` registered before creation, so a
failed or interrupted run cannot leave an account behind. Run it with:

```sh
UGREEN_HOST=https://nas.local:9443 \
UGREEN_USER=agent \
UGREEN_PASSWORD=... \
UGREEN_TEST_USERS=1 \
go test -tags=integration ./users/ -run TestUsersIntegration
```

The groups domain's integration tests (`groups/integration_test.go`, issue
#14) have a read-only test that lists the groups, and a mutating test gated
behind `UGREEN_TEST_GROUPS=1`. The mutating test creates a
uniquely-prefixed group (`tfgroup<ts>`) whose members are the configured
account, exercises list/get/read-modify-write update/delete, and deletes it
in a `t.Cleanup` registered before creation, so a failed or interrupted run
cannot leave a group behind. Run it with:

```sh
UGREEN_HOST=https://nas.local:9443 \
UGREEN_USER=agent \
UGREEN_PASSWORD=... \
UGREEN_TEST_GROUPS=1 \
go test -tags=integration ./groups/ -run TestGroupsIntegration
```

The shares domain's integration tests (`shares/integration_test.go`, issue
#15) have a read-only test that lists the shares and reads the first one's
settings, and a mutating test gated behind `UGREEN_TEST_SHARES=1` because
deleting a share deletes its contents. The mutating test creates a
uniquely-prefixed share (`tfshare<ts>`) on the first volume, exercises
list/get/read-modify-write update, reads and changes the access rules that
reference the configured account, and deletes it in a `t.Cleanup`
registered before creation, so a failed or interrupted run cannot leave a
share behind. Run it with:

```sh
UGREEN_HOST=https://nas.local:9443 \
UGREEN_USER=agent \
UGREEN_PASSWORD=... \
UGREEN_TEST_SHARES=1 \
go test -tags=integration ./shares/ -run TestSharesIntegration
```

The logs domain's integration tests (`logs/integration_test.go`, issue
#21) are gated by the integration build tag and are read-only: they query
the event log (default and ascending), filter by a module reported by
`usersandmodules`, query the transfer log, and export the log as CSV
(byte order mark) and HTML. Nothing is cleared or archived.

The iSCSI domain's integration tests (`iscsi/integration_test.go`, issue
#18) have a read-only test that lists LUNs, groups, and targets and reads
the settings, and a mutating test gated behind `UGREEN_TEST_ISCSI=1`. The
mutating test creates a uniquely-prefixed group, a thin 1 GB LUN on a
ready volume, and a target mapping the LUN (`tfis<ts>`), exercises
create/list/read-modify-write update/delete, and removes them in a
`t.Cleanup` registered before creation (target with its LUN, then any
leftover LUN, then the group). Run it with:

```sh
UGREEN_HOST=https://nas.local:9443 \
UGREEN_USER=agent \
UGREEN_PASSWORD=... \
UGREEN_TEST_ISCSI=1 \
go test -tags=integration ./iscsi/ -run TestISCSIIntegration
```

The network domain's integration tests (`network/integration_test.go`,
issue #20) have a read-only test that lists the interfaces, reads the
general settings, the default gateways, and the IPv6 nominee, and a
mutating test gated behind `UGREEN_TEST_NETWORK=1` because interface
changes can move or disconnect the NAS. The mutating test flips the benign
clash-check switch and reverses the IPv4 gateway order; each change
registers a `t.Cleanup` before it runs that restores exactly the field it
touched, so a failed or interrupted run leaves the settings as it found
them. There is no resource to create, so the unique-prefix rule does not
apply. Interface writes are not exercised against a live NAS. Run it
with:

```sh
UGREEN_HOST=https://nas.local:9443 \
UGREEN_USER=agent \
UGREEN_PASSWORD=... \
UGREEN_TEST_NETWORK=1 \
go test -tags=integration ./network/ -run TestNetworkIntegration
```

The snapshots domain's integration tests (`snapshots/integration_test.go`,
issue #22) have a read-only test that lists the snapshot folders and the
snapshots of the first folder that has any, and a mutating test gated
behind `UGREEN_TEST_SNAPSHOTS=1`. The mutating test creates a
uniquely-prefixed share (`tf-snap-<timestamp>`) as the snapshot target,
takes a snapshot, finds it by its unique description, edits the
description read-modify-write, clones it into a second uniquely-prefixed
share (`…-clone`) beside the original, and deletes the snapshot. Cleanup is registered
before creation and deletes every share whose name carries the test's
prefix, covering both the target and its clone, so a failed or interrupted
run cannot leave a share or a clone behind. Run it with:

```sh
UGREEN_HOST=https://nas.local:9443 \
UGREEN_USER=agent \
UGREEN_PASSWORD=... \
UGREEN_TEST_SNAPSHOTS=1 \
go test -tags=integration ./snapshots/ -run TestSnapshotsIntegration
```

The downloads domain's integration tests (`downloads/integration_test.go`,
issue #23) have a read-only test that reads the target directory, the
global speed, and both listings, and a mutating test gated behind
`UGREEN_TEST_DOWNLOADS=1`. The mutating test queues a uniquely named URL,
waits for the task (a download failure is tolerated, since the queue/list/
remove wire is under test), finds it in the listings, and removes it with
its file. Cleanup is registered before the add and removes every task whose
URL carries the test prefix. The download center is an optional app; when it
is not installed the endpoints answer 404 and both tests skip. Run it with:

```sh
UGREEN_HOST=https://nas.local:9443 \
UGREEN_USER=agent \
UGREEN_PASSWORD=... \
UGREEN_TEST_DOWNLOADS=1 \
go test -tags=integration ./downloads/ -run TestDownloadsIntegration
```

The photos domain's integration tests (`photos/integration_test.go`,
issue #24) are read-only by default: they fetch the general settings, app
state, folder-range readiness, both folder ranges, the album listing, a
timeline page, and one picture's info. The thumbnail-regeneration test is
gated behind `UGREEN_TEST_PHOTOS=1` because it scans the NAS's real photo
folders; it starts the reindex RPC, blocks on the task's Wait, and cancels
any still-running scan on cleanup.

### Integration hygiene

- Resources are uniquely prefixed: `tf-<resource>-<timestamp>`, or the
  domain’s equivalent where a name has stricter rules (the users test
  uses `tfuser<timestamp>`).
- Cleanup is guaranteed via `t.Cleanup`.
- Only revertible operations are tested.
- Volume-creation tests are gated behind `UGREEN_TEST_VOLUMES=1`,
  files tests behind `UGREEN_TEST_FILES=1`, user-creation tests behind
  `UGREEN_TEST_USERS=1`, group-creation tests behind
  `UGREEN_TEST_GROUPS=1`, share-creation/deletion tests behind
  `UGREEN_TEST_SHARES=1`, iSCSI LUN/target tests behind
  `UGREEN_TEST_ISCSI=1`, and snapshot share/snapshot/clone tests behind
  `UGREEN_TEST_SNAPSHOTS=1`, and download queue/remove tests behind
  `UGREEN_TEST_DOWNLOADS=1` (the riskiest tests only run when explicitly
  enabled). The network write test is behind `UGREEN_TEST_NETWORK=1`; it
  flips a benign switch and a gateway order and restores each in a
  `t.Cleanup` registered before the change.
- Up to 50 GB free space is available on the test NAS.
