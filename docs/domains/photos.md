# photos — API documentation

The Photos app (module id `com.ugreen.photo`; the SPA's internal id is
`com.ugreen.albummgr`): the library timeline and folder browser, albums, the
indexed-folder settings, and the thumbnail-regeneration RPC (folder reindex).
The app is optional; when it is not installed its endpoints answer 404.

The wire contract was captured from UGOS Pro 1.17.0.0095 (Photos 2.3.0.0235)
by driving the Photos web app in the Playwright capture session, then verified
live: the settings, folder, status, album CRUD, timeline, folder browser, and
the reindex RPC were all exercised against the NAS. The Photos endpoints live
under the **v5** API prefix (`/ugreen/v5/photo/...`). The app also has a
migration status read under v6 (`/ugreen/v6/photo/setting/migration`); it is
documented for completeness but not routed by this slice.

## Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/v5/photo/setting/general` | General settings |
| GET | `/v5/photo/setting/app` | One related app's service state (`?id=`) |
| GET | `/v5/photo/setting/folder` | Indexed folder range + reindex state (`?storage_type=`) |
| GET | `/v5/photo/setting/folder/status` | Both libraries' folder-range readiness |
| POST | `/v5/photo/setting/folder/reindex` | Thumbnail regeneration: `{storage_type, reindex}` |
| POST | `/v5/photo/setting/folder/add` | Add paths to the folder range |
| POST | `/v5/photo/setting/folder/del` | Remove paths from the folder range |
| POST | `/v5/photo/setting/folder/default` | Set the default folder |
| POST | `/v5/photo/album/list` | List albums |
| GET | `/v5/photo/album/info` | One album (`?album_uuid=`) |
| POST | `/v5/photo/album/create` | Create an album |
| POST | `/v5/photo/album/rename` | Rename an album |
| POST | `/v5/photo/album/delete` | Delete albums (`album_uuids`) |
| POST | `/v5/photo/album/picture/list` | One album's pictures |
| POST | `/v5/photo/album/item/add` | Add pictures to albums |
| POST | `/v5/photo/picture/timeline/list` | Library timeline page |
| POST | `/v5/photo/picture/timeline/node` | Timeline day/month/year markers |
| POST | `/v5/photo/picture/folder/list` | One folder's subfolders and pictures |
| POST | `/v5/photo/picture/folder/tree` | Folder tree |
| GET | `/v5/photo/picture/info` | One picture (`?id=`) |
| GET | `/v6/photo/setting/migration` | Photo-library migration status (not routed by this slice) |

The app also exposes AI recognition, sharing, upload, download/stream, search,
and EXIF endpoints; they are not modelled by this slice.

## Models

- **GeneralSettings** (`data` of `setting/general`): `allow_user_share`,
  `photo_view`, `dup_opt`, `show_folder_view`, `show_photo_source`,
  `auto_live_photo_play`, and `photo_location_info`, all 0/1 switches (except
  the enums `photo_view` and `dup_opt`).
- **AppInfo** (`data` of `setting/app`): `name` and `status` (3 = running).
  The `id` query is required; `com.ugreen.photo` is the Photos module and
  `com.ugreen.aiconsole` is the companion Model Manager the web UI also asks
  about.
- **Folder** (`folders[]` of `setting/folder`): `id`, `folder_id`,
  `folder_path`, `storage_type`, `perm`, `scan_status`, `scan_progress`,
  `sync_status`, `sync_progress`, `sync_type`, `encrypt_status`, `absent`,
  `external`, `exist_sub_folder`, `hidden`, and `remove`. Folder settings add
  `default_folder_id`, `default_folder_path`, `default_id`, `max_folder_cnt`,
  the library-wide `reindex_status`/`reindex_progress`, and their own
  `sync_status`/`sync_progress`/`sync_type`. Folder add answers
  `{merged_list, error_info}`; `error_info` is the app's per-path failure
  detail and is empty on success.
- **FolderStatus** (`data` of `setting/folder/status`):
  `personal_folder_status` and `shared_folder_status`. With
  `?return_encrypt_info=true` the app also reports `encrypt_info`
  (`has_encrypting`, `has_decrypting`); the SDK uses the plain read.
- **Picture** (`list[]` of the timeline, album, and folder listings):
  `id`, `picture_id`, `file_name`, `file_path`, `size`, `width`, `height`,
  `create_time_utc`, `upload_time`, `real_ext_name`, `duration`, `show_type`,
  `sensitivity`, `perm`, `folder_id`, `album_uuid`, `album_type`,
  `source_album_uuid`, and `source_album_type`. The timeline listing answers
  `{list, total}`.
- **TimelineNode** (`list[]` of `timeline/node`): `year`, `month`, `day`, and
  `total`.
- **FolderNode** (`folders[]` of `folder/tree`): `folder_id`, `folder_name`,
  `path`, and `has_subdir`. The folder browser (`folder/list`) answers
  `{current_folder: {folder_id, perm}, folders: [{folder_id, folder_name,
  path, has_subdir, storage_type, perm, item_count, covers}], files: []}`.
- **Album** (`result[]` of `album/list`, `data` of `album/info`):
  `album_uuid`, `album_name`, `album_type`, `album_perm`, `cover`
  (`picture_id`, `real_ext_name`, `sensitivity`, `upload_time`), `uid`,
  `total`, `share_status`, `scan_status`, `create_time`, `update_time`, and
  `folder_info` (`folder_id`, `path`). The listing also answers `total` and
  `exist_album_types`.

## Operations

- `photos.General(ctx, c)` — the general settings.
- `photos.AppStatus(ctx, c, appID)` — one related app's service state; the
  id is required (`com.ugreen.photo` for Photos, `com.ugreen.aiconsole` for
  the Model Manager).
- `photos.FolderStatus(ctx, c)` — both libraries' folder-range readiness.
- `photos.Folders(ctx, c, storage)` — the indexed folder range and reindex
  state for one storage type.
- `photos.AddFolders(ctx, c, storage, paths)` — add paths to the range.
  Paths already covered by a parent folder are merged and reported.
- `photos.RemoveFolders(ctx, c, storage, paths)` — remove paths.
- `photos.SetDefaultFolder(ctx, c, path)` — choose the default folder.
- `photos.FolderTree(ctx, c, storage, path)` — the folder tree.
- `photos.Browse(ctx, c, storage, path, offset, limit)` — one folder's
  subfolders and pictures.
- `photos.Timeline(ctx, c, opts)` — a library timeline page.
- `photos.TimelineNodes(ctx, c, storage)` — the timeline markers.
- `photos.PictureInfo(ctx, c, id)` — one picture.
- `photos.Albums(ctx, c, opts)` — the album listing.
- `photos.Album(ctx, c, uuid)` — one album.
- `photos.CreateAlbum(ctx, c, name)` — create a normal album; returns its
  uuid.
- `photos.RenameAlbum(ctx, c, uuid, name)` — rename an album.
- `photos.DeleteAlbums(ctx, c, uuids)` — delete albums (their pictures stay in
  the library).
- `photos.AlbumPictures(ctx, c, uuid, offset, limit)` — one album's pictures.
- `photos.AddToAlbums(ctx, c, pictureIDs, albumUUIDs)` — add pictures to
  albums.
- `photos.Reindex(ctx, c, storage, opts...)` — **thumbnail regeneration**.
  Starts the RPC and returns a `*client.Task`; the task polls the folder
  settings' `reindex_status` and `reindex_progress`. `Wait(ctx)` blocks until
  the scan reaches a terminal state. The CLI's `ugreen photos reindex` and the
  MCP `ugreen_photos_reindex` tool block on it.
- `photos.CancelReindex(ctx, c, storage)` — cancel an in-flight scan
  (`reindex: false`).

## CLI

`ugreen photos timeline|nodes|browse|tree|picture|albums|album
{get,create,rename,delete,pictures,add}|folder {add,remove,default}|
folders|settings|status|reindex`. `--storage personal|shared|all` picks the
library on the timeline, timeline nodes, folder browser, tree, and reindex
(the default is personal). `reindex` starts the thumbnail scan and waits;
`--cancel` stops an in-flight one.

## MCP tools

`ugreen_photos_timeline`, `ugreen_photos_timeline_nodes`,
`ugreen_photos_browse`, `ugreen_photos_tree`, `ugreen_photos_picture`,
`ugreen_photos_albums`, `ugreen_photos_album_get`,
`ugreen_photos_album_create`, `ugreen_photos_album_rename`,
`ugreen_photos_album_delete`, `ugreen_photos_album_pictures`,
`ugreen_photos_album_add`, `ugreen_photos_folders`,
`ugreen_photos_folder_add`, `ugreen_photos_folder_remove`,
`ugreen_photos_folder_default`, `ugreen_photos_settings`,
`ugreen_photos_status`, `ugreen_photos_reindex`,
`ugreen_photos_reindex_cancel`. `reindex` waits for the scan to finish;
the cancel tool stops an in-flight scan.

## Notes

- **Storage types**: 1 = personal, 2 = shared, 3 = personal + shared. The
  library timeline and album listing default to personal in the SDK's CLI and
  MCP surfaces; the wire request uses the numeric value.
- **The reindex RPC answers an empty data body.** The NAS starts an
  asynchronous scan; progress is only observable through
  `GET /v5/photo/setting/folder?storage_type=`. `reindex_status` is 0 none, 1
  waiting, 2 scanning, 3 completed, 4 waiting-to-delete, 5 deleting. A folder's
  own `scan_status` is busy at 1/2 and terminal at 0/3; the SDK's task treats
  any busy folder or library state as running. The app reports no separate
  "failed" scan state: a reindex task fails only when the underlying request
  fails, not from a status value.
- **Album list is minimal.** The web UI also sends `sort_by`, `sort_order`,
  `album_select`, `share_select`, `album_type`, and `get_show_type`; the NAS
  answers the same `{result, total}` for the minimal
  `{offset, limit, storage_type}` body, which the SDK sends.
- **The timeline needs the full filter body.** `sort_by` is 0 capture time /
  1 upload time, `sort_order` is 0 descending / 1 ascending, `type_option`
  enables the photo kinds, `range_option` enables the personal/shared ranges,
  `advanced_option` carries the empty aperture/camera/lens/focal/exposure/iso
  filters, and `total: 1` asks for the total count. Omitting the option
  objects answers 1005 "Parameter error".
- **Album create/edit return only the uuid or an empty object.** `create`
  answers `{album_uuid}` (and a `merged_list` when folders were merged into a
  new album); rename and delete answer `{}`.
- **Thumbnails are not a separate endpoint.** The web UI requests
  `GET /v5/photo/picture/stream` with the picture id, `size_type`, and
  `upload_time`; this slice does not expose image bytes.
- **The Photos app is optional.** When it is not installed the endpoints
  answer 404; the integration tests skip in that case.
