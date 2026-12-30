# snapshots — API documentation

Filesystem snapshots of shared folders and user home directories: btrfs
snapshots managed by the snapshot app (`com.ugreen.snapshot`). This is
unrelated to the virtual-machine snapshots of the KVM manager.

The snapshot app is the only REST-shaped corner of UGOS: one path,
`v1/snapshot/snapshot`, serves four methods, and DELETE carries its ids in
the body. Everything else in UGOS posts to verb-named endpoints.

Snapshots need a snapshot-capable (btrfs) volume. On a NAS whose volumes
are ext4, the folder and listing endpoints answer 404; the SDK wraps that
with the prerequisite while keeping `*client.NotFoundError` reachable
through `errors.As` (issue #86).

## Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/v1/snapshot/snapshot` | List the snapshots of one folder |
| POST | `/v1/snapshot/snapshot` | Create a snapshot |
| PUT | `/v1/snapshot/snapshot` | Edit the description or lock |
| DELETE | `/v1/snapshot/snapshot` | Delete snapshots, **with the ids in the body** |
| POST | `/v1/snapshot/snapshot/clone` | Copy a snapshot into a new folder |
| GET | `/v1/snapshot/folder/home` | Home folders that can hold snapshots |
| GET | `/v1/snapshot/folder/share` | Shared folders that can hold snapshots |

A restore endpoint exists (`POST /v1/snapshot/snapshot/restore`, with a
preview at `.../restore/preview`) but is deliberately not exposed by the
SDK: it rolls a folder back and is the most destructive operation in this
domain. `clone` covers the common recovery need without that risk.

## Paging is mandatory

Both listings require `page_number` and `page_size`. Omitting either — or
passing zero — fails the whole call with `9999, Failed to operate`. The
SDK requests a page size of 500 and follows the pages until the reported
total is reached.

The snapshot listing also needs `folder_id` and `folder_type`; the latter
is `home` or `share`. A wrong value answers `unknown folder type: <value>`.

## Models

- **Folder** (`data.folders[]` of the folder listings): `id`,
  `folder_name`, `snapshot_number`, `snapshot_schedule_status`,
  `latest_snapshot_timestamp` (`-1` when there is none), and
  `allow_operations`. The folder listings wrap the array with
  `total_number`.
- **Snapshot** (`data.list[]` of the snapshot listing): `id`, `name`
  (generated, e.g. `GMT+01_2026-03-01_084041`), `create_timestamp`,
  `desc`, `is_locked`, `abs_path`, `accessible`,
  `inaccessible_reason`, `folder_id`, `folder_type`, and `folder_name`.
  The listing wraps the array with `total`, `folder_id`, `folder_name`,
  and `snapshot_schedule_status`.

## Operations

- `snapshots.Folders(ctx, c, kind)` — every folder of one class, all
  pages. `snapshots.AllFolders` concatenates homes then shares.
- `snapshots.FindFolder(ctx, c, name)` — resolve a folder name to its id
  and class. Shared folders are searched before home directories, so a
  name both use resolves to the share.
- `snapshots.List(ctx, c, folderID, kind)` — every snapshot of one
  folder, all pages.
- `snapshots.Create(ctx, c, folderID, kind, desc, locked)` — take a
  snapshot. UGOS names it itself.
- `snapshots.Edit(ctx, c, folderID, kind, snapshotID, desc, locked)` —
  change the description and lock. The body carries both, so read the
  current snapshot first and overlay only what you mean to change; the
  CLI and MCP `edit` do exactly that.
- `snapshots.Delete(ctx, c, folderID, kind, ids)` — delete snapshots in
  bulk, with the ids in the DELETE body.
- `snapshots.Clone(ctx, c, folderID, kind, snapshotID, newName)` — copy
  a snapshot into a new shared folder beside the original. Remove the
  clone through the shares domain.

## CLI

`ugreen snapshot folders|list|create|edit|clone|delete`. The folder
argument is a folder name as shown by `snapshot folders` (shares are
searched before home directories). `create <folder> [--desc] [--lock]`
names the snapshot automatically; `edit <folder> <id> [--desc] [--lock]`
reads the snapshot first and overlays only the flags passed; `clone <folder>
<id> <new-name>` creates a share; `delete <folder> <id>...` removes one or
more snapshots, locked ones too. Mutating commands accept `--dry-run` and
`-o json`.

## MCP tools

`ugreen_snapshots_folders`, `ugreen_snapshots_list`,
`ugreen_snapshots_create`, `ugreen_snapshots_edit`,
`ugreen_snapshots_delete`, `ugreen_snapshots_clone`. The tools take the
folder name, not the id; `edit` is read-modify-write, and `clone` returns
the new share's name.

## Notes

- **Success is code 200**, not 0, but the shared envelope already treats
  200 as success.
- **The lock flag does not lock anything.** Snapshots carry `is_locked`,
  and the web UI refuses to delete a locked one. The API does not: a
  locked snapshot is removed by `DELETE v1/snapshot/snapshot` without
  complaint. Treat the flag as a UI hint, not as protection against
  accidental deletion.
- **A clone is an ordinary share.** Cloning a snapshot materialises its
  contents as a new shared folder; the snapshot API offers no way to
  remove that folder, so delete it with the shares domain.
- The endpoint shapes follow the `metaneutrons/ugos-cli` reconstruction
  (a HAR capture plus the app's bundles, verified against a live NAS on
  2026-08-19). The env-gated integration tests are this repo's live
  verification step.
