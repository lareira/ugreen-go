# volumes — API documentation

> **Status: landed (S6, issue #17).** Volume/storage management end-to-end:
> create, read, delete, and list volumes through the SDK, CLI, and MCP.
> The endpoints and response shapes are captured from the web UI's Storage
> Manager (UGOS Pro 1.17.0.0095).

## Endpoints

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/storage/volume/list` | List volumes |
| GET | `/v1/storage/volume/name` | Next auto-generated volume name (e.g. "Volume 2") |
| POST | `/v1/storage/volume/createWithPool` | Create a volume on a storage pool (synchronous) |
| POST | `/v1/storage/volume/delete` | Delete a volume (password-protected) |
| GET | `/v1/storage/volume/spaceUsage` | Per-volume space usage breakdown |

All endpoints require auth headers. The create and delete operations are
mutating; delete is password-protected, and the SDK seals the login
password automatically.

## Models

`volumes.Volume` is one storage volume, the data of
`GET /v1/storage/volume/list`:

| Field | Meaning |
| --- | --- |
| `name` | e.g. `volume1` |
| `label` | e.g. `Volume 1` |
| `device` | device path, e.g. `/dev/mapper/ug_..._pool1-volume1` |
| `filesystem` | `ext4`, `btrfs`, … |
| `uuid` | volume UUID |
| `health` | 0 = healthy |
| `hostname` | the NAS hostname |
| `total` / `used` / `available` | bytes |
| `hascache` / `cachename` | SSD cache state |
| `mntpath` / `mntpaths` | mount path(s), e.g. `/volume1` |
| `poolname` | the storage pool the volume lives on |
| `status` | 0 = ready |
| `describe` | user description |
| `space_alert_percent` | capacity-warning threshold, percent |
| `ready_to_use` | whether the volume is ready |
| `is_home` | whether this is the home volume |
| `cache_mode` | SSD cache mode |

`volumes.SpaceUsage` is the data of `GET /v1/storage/volume/spaceUsage`:
`total`, `available`, and the space consumed by shared folders
(`share_size`), LUNs (`lun_size`), snapshots (`snapshot_size`), and system
directories (`other_size`), with `finished` reporting whether the
breakdown is complete.

## Operations

- **List** — `volumes.List(ctx, c)` → `[]volumes.Volume`.
- **Next name** — `volumes.NextName(ctx, c)` → the next auto-generated
  name, e.g. `"Volume 2"`. The web UI calls it when the create-volume
  dialog opens, to prefill the name field.
- **Create** — `volumes.Create(ctx, c, volumes.CreateRequest{Pool, Storage:
  {Size, Filesystem}})`. The request body is exactly what the web UI sends:
  `{"pool": "pool1", "storage": {"size": "17GB", "filesystem": "ext4"}}`.
  The operation is **synchronous**: the response data is empty and the
  volume appears in the list once formatting completes (the web UI polls
  the pool list while the volume formats). `Pool`, `Size`, and
  `Filesystem` are required (SDK-side validation, issue #8).
- **Delete** — `volumes.Delete(ctx, c, device)`. The operation is
  **password-protected**: the login password is RSA-sealed and sent in the
  `X-CurPass-Token` and `X-Cloud-Token` headers, exactly as the web UI
  does. The password is sealed with a **fresh key from
  `POST /v1/verify/check`** (the web UI re-fetches it per operation; a
  password sealed with the session key answers 1006 "Password decryption
  failed!").
  A wrong password answers **1115** "Incorrect password. Operation failed"
  (captured from UGOS Pro 1.17.0.0095). The delete is **asynchronous**: the
  request answers success and the volume disappears from the list shortly
  after; a second delete while one is in progress answers 9999 "Operation
  failed". `device` is the volume's device path (`Volume.Device`).
- **Usage** — `volumes.Usage(ctx, c, poolName, volumeName)` →
  `*volumes.SpaceUsage`. The query parameters are the pool and volume
  names (`Volume.PoolName`, `Volume.Name`).

## CLI

`ugreen volumes list|create|delete|usage`. `create --pool <pool> --size
17GB --filesystem <fs>` previews its body with `--dry-run`; `delete
--device <device path>` is password-protected (the login password, sealed
with a fresh key); `usage --pool <pool> --volume <volume>` takes the pool
and volume names.

## MCP tools

`ugreen_volumes_list`, `ugreen_volumes_create`, `ugreen_volumes_delete`,
`ugreen_volumes_usage`. Create defaults an omitted filesystem to `ext4`;
delete takes the volume's device path.

## Notes

- **Volume creation is synchronous, not a task.** The async-task machinery
  (issue #7) is for operations that return a `task_id`; volume creation
  answers with an empty data object and the volume appears in the list
  once formatting completes. The web UI polls the pool list while the
  volume formats.
- **The delete password is the session user's password, sealed with a
  fresh key.** The web UI re-fetches the RSA public key (`POST
  /v1/verify/check`) before sealing the password; the SDK does the same in
  `client.SealCurrentPassword` (a password sealed with the session key answers
  1006 "Password decryption failed!", captured from UGOS Pro
  1.17.0.0095).
- **Volume deletion is asynchronous.** The request answers success and
  the volume disappears from the list shortly after; a second delete
  while one is in progress answers 9999 "Operation failed" (debug:
  "volume ... already deleting").
- **Error codes 1006, 1115, and 9999** were captured from the real NAS
  during this slice and added to the client's code table
  (`client.CodePasswordDecrypt`, `client.CodeBadPassword`,
  `client.CodeOperationFailed`).
- **Storage pools are out of scope** for this slice: the SDK models
  volumes, not pools. The pool list (`GET /storage/pool/list`) is used by
  the integration tests to find a pool to create on, but is not exposed
  as a typed operation.