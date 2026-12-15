# groups — API documentation

> **Status: landed (issue #14).** Local user-group management end-to-end
> through the SDK, CLI, and MCP: create, read, update, delete, and list
> groups, with membership that references local users. The endpoint names
> and payloads follow the Control Panel's User Group bundle; the
> env-gated integration tests are the live verification step.

Administrator-created groups on UGOS Pro: create, read, update, delete, and
list them through the Control Panel's User Management API. The built-in
`admin`, `users`, and `ughomeusers` groups are assigned by role and are
not listed or managed here.

See the [endpoint inventory](../api.md#groups) for the canonical list.

## Endpoints

All endpoints require auth headers.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/group/list?reverse=false` | List groups (`data.list`) |
| GET | `/v1/group/info/{gid}` | One group (`data` is the group object) |
| POST | `/v1/group/create` | Create a group; answers `{result: gid}` |
| POST | `/v1/group/edit` | Update a group (full replacement; body carries `gid`) |
| DELETE | `/v1/group/delete` | Delete groups; body is `[gid, ...]` |

## Models

`Group` is the list/detail object. The list carries every field; the
detail (`GET /v1/group/info/{gid}`) reports only `groupname`,
`description`, and `users: [{name}]`, so `groups.Get` fills in the
requested `gid` and leaves `utime` zero.

- `gid` — the numeric group id (administrator-created groups start at
  1000); list only on the wire
- `groupname` — the group name
- `description` — free text
- `users` — the members: `[{name, uid}]` in the list, `[{name}]` in the
  detail, or `null`/empty for a group with no members
- `utime` — when the group was last changed, in Unix seconds; list only

`groups.Member` is one member: `name` (the local username) and `uid` (the
numeric user id the list reports; zero when the endpoint reports only the
name).

The built-in groups (`admin`, `users`, `ughomeusers`) are not returned by
`GET /v1/group/list`, though a user's own `groups` field names them.

## Operations

### List and get

`groups.List` calls `GET /v1/group/list?reverse=false` and decodes
`data.list`. `groups.Get(gid)` calls `GET /v1/group/info/{gid}` and decodes
the group object, filling in the requested `gid`. A gid ≤ 0 fails with
`*validate.Error` before any request; an unknown gid answers
`*client.NotFoundError`.

### Create

`groups.Create` calls `POST /v1/group/create` with the captured body:

```json
{
  "groupname": "family",
  "description": "household accounts",
  "users": [{"name": "alice"}]
}
```

- `groupname` is required. The web UI's rules are enforced before the
  request: 1 to 64 characters, not only digits, not `root`, `admin`,
  `administrator`, or `none` (any case), no leading `-`, and no leading or
  trailing spaces.
- `description` is at most 64 characters.
- Members reference existing local users by name; an unknown name answers
  **9999** "Failed to operate".
- The NAS assigns and returns the new gid (`{result: gid}`).
- Failures return `*validate.Error` before any request is sent.

### Update (read-modify-write)

`POST /v1/group/edit` takes the **whole** group: `gid`, `groupname`,
`description`, and the complete member list (`users: [{name}]`). The SDK
exposes `UpdateRequestFromGroup` and `groups.Update(ctx, c, gid, req)`: read
the current group, overlay only the fields you mean to change, send the rest
back verbatim. A group can be renamed, and membership is replaced by the
list sent.

### Delete

`DELETE /v1/group/delete` takes a JSON array of gids, for example `[1000]`,
and answers an empty data object. Unlike user and volume deletion, it is not
password-protected.

## CLI

```sh
ugreen group list
ugreen group get 1000
ugreen group create --name family --description 'household accounts' \
  --member alice --member agent
ugreen group update 1000 --description 'family accounts' --add-member bob
ugreen group update 1000 --set-member alice      # replace the member list
ugreen group update 1000 --rm-member bob
ugreen group delete 1000
```

Mutating commands accept `--dry-run` and `-o json`; `group update` reads
the current group first and overlays only the flags passed. Member lists
support `--member` / `--set-member` (replace) and `--add-member` /
`--rm-member` (incremental, issue #10).

## MCP tools

`ugreen_group_list`, `ugreen_group_get`, `ugreen_group_create`,
`ugreen_group_update`, `ugreen_group_delete`. `ugreen_group_update` takes
only `gid` as required and overlays the provided fields on the current group
(read-modify-write); pointer fields let a caller clear the description or
the member list explicitly.

## Notes

- Membership is two-sided: a group references users by name here, and each
  user's `groups` field names its groups (see [users](users.md)).
- The delete endpoint takes only the gid, and the SDK does not require the
  group to be empty; the members' accounts are not touched. The
  integration test clears the members first as a safety measure, and the
  CLI does not require an extra confirmation flag.
- The list order is the NAS's; the CLI sorts by gid for stable text and
  JSON output.
- Integration tests create a uniquely-prefixed group (`tfgroup<ts>`) whose
  members are the configured account, and delete it via `t.Cleanup`, gated
  behind `UGREEN_TEST_GROUPS=1`.
