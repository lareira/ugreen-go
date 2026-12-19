# shares — API documentation

> **Status: landed (issue #15).** Shared-folder management end-to-end
> through the SDK, CLI, and MCP: create, read, update, delete, list, and the
> per-path access rules that reference local users and groups. The endpoint
> names and payloads follow the file manager's share bundle; the env-gated
> integration tests are the live verification step.

Shared folders are top-level folders on a volume that UGOS offers to the
network. Their settings and access rules live on the file manager API
(`filemgr/…`); the SMB service that publishes them is a separate domain.

See the [endpoint inventory](../api.md#shared-folders) for the canonical
list.

## Endpoints

All endpoints require auth headers.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/filemgr/getShareList` | List shares (`data.result`) |
| GET | `/v1/filemgr/getShareFolderInfo?id={id}` | One share's settings |
| POST | `/v2/filemgr/createShareFolder` | Create a share; answers the new share |
| POST | `/v1/filemgr/updateShareFolderInfo` | Update settings (nested body) |
| DELETE | `/v2/filemgr/delSharedFolder?path={path}` | Delete a share, password-protected |
| GET | `/v2/filemgr/pathAcl?path={path}` | Access rules of a share path |
| POST | `/v1/filemgr/modifyPathAlc` | Change access rules |

## Models

`Share` is a list entry: `id`, `name`, `path` (e.g. `/volume1/media`),
`filesystem`, `owner`, `time_backup` (Time Machine target), `ctime`, and
`mtime`. The id is what the settings calls use; the ACL and delete calls
take the share's absolute path.

`Info` is the settings object: the share's `id`, `name`, `path`, and
`volume` (e.g. `/volume1`), `quota` and `unit` (0 = MB, 1 = GB, 2 = TB; a
quota of 0 means no limit), `data_check`, `network_places_hide`,
`no_permission_hide`, `encrypt_status`, and `owner`.

`ACL` is the access list of a path: `acls` (one entry per group with its
members), `no_permission_hide`, and `total_users`. A group with no members
is not listed. Each group and user carries:

- `select_permissions` — the mask set on this path (`-1` = nothing set);
- `permission_mask` — the effective access (a user inherits its groups'
  access when nothing is set for them);
- `parent_permissions` — access inherited from the parent (`-1` = none).

## Operations

### List and get

`shares.List` calls `GET /v1/filemgr/getShareList` and decodes
`data.result`. `shares.Get(id)` calls
`GET /v1/filemgr/getShareFolderInfo?id={id}` and decodes the settings
object. An id ≤ 0 fails with `*validate.Error` before any request; an
unknown id answers `*client.NotFoundError`.

### Create

`shares.NewCreateRequest(volume, name)` fills the web UI's defaults: no
quota, GB units, no checksums, visible in the network, hidden from users
without access, and a recycle bin limited to administrators. `shares.Create`
calls `POST /v2/filemgr/createShareFolder` with:

```json
{
  "volume": "/volume1",
  "name": "media",
  "quota": 0,
  "unit": 1,
  "data_check": false,
  "network_places_hide": false,
  "no_permission_hide": true,
  "permissions": [],
  "enable_recycle": true,
  "allow_only_admin_recycle": true,
  "open_encrypt": false,
  "encrypt_session_id": ""
}
```

The name is required, at most 80 characters, not `personal_folder`, `homes`,
or `home` (any case), does not start with `@`, and has no slash or
surrounding spaces. The volume is required; the quota may not be negative
and the unit must be MB, GB, or TB. Initial `permissions` reference local
users and groups by name; the CLI and MCP tools resolve each user rule's
`is_admin` flag from the user list, as the web UI does (the SDK caller sets
it, or uses `shares.ResolveUserAdmins`). Failures return `*validate.Error`
before any request is sent. The response is the new share, with `id`,
`name`, and `path`.

### Update (read-modify-write)

`shares.UpdateRequestFromInfo` and `shares.Update(ctx, c, id, req)` are the
write half of read-modify-write: read the current settings, overlay only the
fields you mean to change, send the rest back verbatim. The settings travel
inside `set_share_folder_info`:

```json
{
  "id": 7,
  "set_share_folder_info": {
    "data_check": false,
    "name": "media",
    "network_places_hide": true,
    "quota": 5,
    "volume": "/volume1",
    "unit": 1
  },
  "permissions": [],
  "no_permission_hide": true
}
```

`no_permission_hide` goes **beside** the settings, not inside them. A body
with the settings at the top level is accepted by the NAS and changes
nothing. Access rules have their own call, so `permissions` stays empty.

### Access rules

`shares.GetACL(ctx, c, path)` calls `GET
/v2/filemgr/pathAcl?path={path}`. `shares.SetPermissions(ctx, c, path,
changes)` calls `POST /v1/filemgr/modifyPathAlc` with `{path, permissions:
[{type, name, permission_mask, is_admin}]}`; `type` is `user` or `group`.
Only the entries named are sent — every other rule keeps its access.

The web UI writes the masks `0` (none), `4` (read), `7` (read and write),
and `-1` (clear the entry, inherit from the groups). It reads `5` as read
and `6` as read and write. `shares.AccessName`, `shares.ParseAccess`, and
the `Access*` constants use that vocabulary. UGOS keeps the administrators
group at read and write whatever is asked.

### Delete

`DELETE /v2/filemgr/delSharedFolder?path={path}` takes the share's absolute
path and the current user's password RSA-sealed with a fresh key from `POST
/v1/verify/check` in `X-CurPass-Token`, as the web UI does. A wrong password
answers **1115** (`client.CodeBadPassword`). The share and everything in it
is deleted; `shares.Delete(ctx, c, path)` seals the login password
(`client.SealCurrentPassword`) automatically, so the SDK requires only the
path before sending.

## CLI

```sh
ugreen share list
ugreen share get 7
ugreen share create --name media --volume /volume1 --quota 500 --unit 1 \
  --user alice=read --group family=rw
ugreen share update 7 --quota 1024 --hide-network   # read-modify-write
ugreen share permissions 7                          # id or absolute path
ugreen share set-permissions 7 --group family=rw --user alice=none
ugreen share delete 7                               # seals the login password
ugreen share delete /volume1/media
```

Mutating commands accept `--dry-run` and `-o json`; `share update` reads the
current settings first and overlays only the flags passed. `share
set-permissions` reads the ACL first so it can send the administrators flag
for a user, then sends only the named rules. `share create --dry-run` with
`--user` rules also reads the user list to resolve their `is_admin` flag,
so it needs credentials and network; without user rules it sends nothing.

## MCP tools

`ugreen_shares_list`, `ugreen_shares_get`, `ugreen_shares_create`,
`ugreen_shares_update`, `ugreen_shares_delete`,
`ugreen_shares_permissions`, and `ugreen_shares_set_permissions`.
`ugreen_shares_update` takes only `id` as required and overlays the provided
fields on the current settings (read-modify-write). The delete and
permissions tools take a share `id` or an absolute `path`;
`ugreen_shares_delete` takes no password argument: the SDK seals the
configured login password.

## Notes

- The list order is the NAS's; the CLI sorts by id for stable text and JSON
  output.
- Deleting a share deletes its contents. The CLI and MCP tools do not
  require an extra confirmation flag, matching the web UI's dialog.
- Access is two-sided like the users/groups domains: a rule references a
  local user or group by name, and the ACL lists users under their groups.
- The integration tests create a uniquely-prefixed share (`tfshare<ts>`) on
  the first volume, exercise list/get/update/permissions/delete, and delete
  it via `t.Cleanup`, gated behind `UGREEN_TEST_SHARES=1` because the delete
  is destructive.
