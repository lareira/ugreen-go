# theater — API documentation

> **Status: landed (S10, issue #25).** The wire contract was captured from
> UGOS Pro 1.17.0.0095 with Theater 1.17.0.0028, by reading the app's web
> bundle (`/video/`) and probing the live NAS. The Theater app is optional
> (`com.ugreen.videomgr`); when it is not installed its endpoints answer
> 404.

## Endpoints

All endpoints require auth headers. The media-library and content endpoints
live under `/v1/video/`; the rename endpoint uses `/v2/video/`.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/video/media_lib/get_all` | Media libraries (`media_lib_set_arr`) |
| GET | `/v1/video/media_lib/get` | One library (`?media_lib_set_id=`) and its permissions |
| POST | `/v1/video/media_lib/create` | Create a library (`{media_lib_set}`) |
| POST | `/v1/video/media_lib/modify` | Update a library (full replacement) |
| POST | `/v2/video/media_lib/modify_name` | Rename a library (`{media_lib_set_id, media_name}`) |
| POST | `/v1/video/media_lib/delete` | Delete a library (`?media_lib_set_id=`; no body) |
| POST | `/v1/video/media_lib/sort` | Reorder libraries (`{media_lib_set_id_arr}`) |
| GET | `/v1/video/media_lib/scan` | Start a scan (`op_type`, `media_lib_set_id`, `media_lib_scan_type`) |
| GET | `/v1/video/media_lib/scan/status` | Live scan state (`?only_brief=`) |
| POST | `/v1/video/media_lib/scan/cancel` | Cancel a scan — **SSE**, not modelled by the SDK |
| GET | `/v1/video/media_lib/dir_valid/check` | Validate a folder (`?media_lib_folder_arr=`, optional `media_lib_set_id`) |
| GET | `/v1/video/media_lib/get_user_list` | Users that can get access (`?need_sort=true`) |
| GET | `/v1/video/media_lib/init_user_permission` | Initialise permission rows (`?uid_arr=`) |
| GET | `/v1/video/user_manage/get` | One user's permissions (`?uid=`) |
| POST | `/v1/video/user_manage/modify` | Update one user's permissions |
| GET | `/v1/video/preferences/all` | Card, home-page, and menu preferences (`?app_name=web`) |
| POST | `/v1/video/preferences/menus` | Update the menu preferences |
| POST | `/v1/video/preferences/homepage` | Update the home-page preferences |
| POST | `/v1/video/preferences/card` | Update the card preferences |
| GET | `/v1/video/data_source/get_config` | Metadata data-source configuration |
| POST | `/v1/video/data_source/modify_config` | Update the configuration |
| GET | `/v1/video/data_source/get_host` | Metadata host override |
| POST | `/v1/video/data_source/set_host` | Set the host override |
| GET | `/v1/video/data_source/tmdb/get` | TMDB API secret (`tmdb_set`) |
| POST | `/v1/video/data_source/tmdb/modify` | Set the TMDB secret |
| POST | `/v1/video/data_source/tmdb/del_key` | Clear the TMDB secret |
| GET | `/v1/video/skipper/status` | Intro-skipper analysis state |
| GET | `/v1/video/all` | Library videos (paged) |
| GET | `/v1/video/recently_played/get` | Recently played videos |
| GET | `/v1/video/recently_update/get` | Recently updated videos |
| POST | `/v1/video/recently_played/mark` | Record a play |
| POST | `/v1/video/recently_played/delete` | Remove history (`{del_type, recently_played_id_arr}`) |
| GET | `/v1/video/collection/getCollectionList` | Collections of a library (paged) |
| GET | `/v1/video/collection/getCollectionContent` | One collection's videos (paged) |
| POST | `/v1/video/collection/createCollection` | Create a collection (`{name, media_lib_set_id}`) |
| POST | `/v1/video/collection/renameCollection` | Rename a collection |
| POST | `/v1/video/collection/modifyCollection` | Update metadata (multipart in the web UI) |
| DELETE | `/v1/video/collection/deleteCollection` | Delete a collection (body `{collection_id, media_lib_set_id}`) |
| DELETE | `/v1/video/collection/empty` | Remove every collection |
| POST | `/v1/video/collection/addToCollection` | Add one category (`{..., category_id}`) |
| POST | `/v1/video/collection/bulkAddToCollection` | Add several (`{..., category_ids}`) |
| POST | `/v1/video/collection/removeFromCollection` | Remove one category |
| GET | `/v1/video/search` | Search collections, movies, and TV |

The web bundle also contains video-detail, metadata-edit, actor, poster-wall,
and playback routes; they are listed in the inventory but not modelled by
this slice.

The collection listing needs a real `media_lib_set_id`. A zero id answers
**1300** "No access permission", which looks like a role problem even for
an admin account, so the SDK validates it before sending and the CLI and
MCP require the library id (issue #87).

## Models

- **MediaLibrary** — `media_lib_set_id`, `media_name`, `language`,
  `media_lib_folder_arr`, `mnt_show_path_map` (a JSON string),
  `metadata_scraper_struct_arr`, the `read_local_info_first` /
  `nfo_info_save_to_local` / `auto_add_to_collection` /
  `pic_res_save_to_media_dir` switches, `filter_switch`/`filter_size`,
  `tv_visible`, `custom_cover`, `scan_not_use_ai`, `tv_rule_id`,
  `scan_status`, `scanned_files`/`success_files`/`total_files`,
  `media_lib_content_num`, `progress`, `order_sn`, `uid`, `can_manage`,
  `can_view`, and the user list.
- **Scan status** — `0` and `4` idle/finished, `3` scanning, `5`
  optimizing the result, `-1` the web UI's local "starting" state.
- **User** — `uid`, `username`, `head_pic`, `is_admin`, `is_active`.
- **UserPermission** — `uid`, `media_lib_set_id`, `can_view`, `can_manage`,
  `user_media_lib_permission_id`.
- **Video** — `ug_video_info_id` (the SDK's `ID`), `category_id`,
  `media_lib_set_id`, `name`, `video_type`, poster/backdrop paths, year,
  release date, introduction, `file_paths`, `is_favorites`, `local_count`,
  `episode`, `season`, `collection_id`.
- **Collection** — `collection_id`, `name`, `content_num`, `still_path`,
  `media_lib_set_id`, `collection_removed`.

## Operations

The SDK exposes `Libraries`, `Library`, `CreateLibrary`, `ModifyLibrary`,
`RenameLibrary`, `DeleteLibrary`, `SortLibraries`, `CheckFolders`,
`ScanStatuses`, `Scan`, `Users`, `UserPermissions`, `InitUserPermissions`,
`ModifyUserPermissions`, `Preferences`, `SetMenus`, `SetHomepage`, `SetCard`,
`DataSourceConfig`, `SetDataSourceConfig`, `TMDB`, `SetTMDB`, `DeleteTMDB`,
`Host`, `SetHost`, `SkipperStatus`, `Videos`, `RecentlyPlayed`,
`RecentlyUpdated`, `Collections`, `CollectionContent`, `CreateCollection`,
`RenameCollection`, `ModifyCollection`, `DeleteCollection`,
`EmptyCollections`, `AddToCollection`, `AddCategoriesToCollection`,
`RemoveFromCollection`, `Search`, `MarkPlayed`, and `DeleteRecentlyPlayed`.

`Scan` is asynchronous: it answers an empty body and the returned task handle
polls `/v1/video/media_lib/scan/status` until every affected library leaves a
busy state; `Wait` blocks on it. The CLI and MCP tools call `Wait`.

## CLI

`ugreen theater libraries|library {get,create,rename,delete,sort,scan}|
scan-status|users|videos|search|collections|collection {create,rename,
delete}|recent {played,updated}|preferences|data-source`. `library scan
--id <id>` starts a scan and waits (`--id 0` scans every library); `videos
--library` pages one library; `search <keyword>` searches collections,
movies, and TV. `scan-status` reports each library's scan state without
scanning.

## MCP tools

`ugreen_theater_libraries`, `ugreen_theater_library`,
`ugreen_theater_library_create`, `ugreen_theater_library_rename`,
`ugreen_theater_library_delete`, `ugreen_theater_library_sort`,
`ugreen_theater_scan`, `ugreen_theater_scan_status`,
`ugreen_theater_users`, `ugreen_theater_videos`,
`ugreen_theater_search`, `ugreen_theater_collections`,
`ugreen_theater_collection_create`,
`ugreen_theater_collection_rename`,
`ugreen_theater_collection_delete`, `ugreen_theater_recent_played`,
`ugreen_theater_recent_updated`, `ugreen_theater_preferences`,
`ugreen_theater_data_source`. `ugreen_theater_scan` waits for the scan to
finish.

## Notes

- `media_lib/delete` is a `POST` with **no request body** and the id in the
  query. Sending `{}` answers 1005 "Parameter error!".
- The NAS refuses a rename (9999 "Scanning media library, please try again
  later") or an edit while a scan is running.
- `create` and `modify` take the whole library under `media_lib_set` plus
  `with_invalid_paths: true`; the response is
  `{media_lib_set_id, invalid_paths}`. `modify` is a full replacement, so a
  read-modify-write caller reads the current library and overlays only the
  changed fields. The CLI/MCP expose create, rename, delete, sort, and scan;
  they do not expose `modify` (nor the permission, preference, data-source,
  collection-membership, or history setters).
- A create may start a scan immediately; the SDK's `CreateLibrary` returns
  after the write, and `ScanStatuses` / `Scan` report the scan state.
- The app filters some routes by `client-version` like the App Center; keep
  the SDK's default.
- `scan/cancel` is a server-sent-events endpoint (`data` 3 = success, 4 =
  optimizing, `close` = cancelled); the SDK does not model it yet.
- A NAS without the Theater app answers 404 for these routes; the app-backed
  check is the v2 app-verification work (issue #39).
