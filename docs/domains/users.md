# users — API documentation

> **Status: landed (issue #13).** Local-account management end-to-end
> through the SDK, CLI, and MCP: create, read, update, delete, and list
> users, with the web UI's name/password validators. The endpoints and
> shapes were captured from the Control Panel (UGOS Pro 1.17.0.0095).

Local-account management on UGOS Pro: create, read, update, delete, and
list users through the Control Panel's User Management API. Captured
from the web UI and verified against a real NAS (UGOS Pro 1.17.0.0095)
with the `users` package, the `ugreen user` CLI commands, and the
`ugreen_user_*` MCP tools (issue #13).

See the [endpoint inventory](../api.md#users) for the canonical list.

## Endpoints

All endpoints require auth headers. The list and detail endpoints carry
`api-version: 2`, as the web UI sends.

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/user/list?reverse=false` | List users (`data.list`) |
| GET | `/v1/user/uid/{uid}` | One user (`data` is the user object) |
| POST | `/v1/user/create` | Create a user; answers `{result: uid}` |
| POST | `/v1/user/edit` | Update a user (full replacement; body carries `uid`) |
| DELETE | `/v1/user/delete` | Delete users; body is `[uid, ...]` with the sealed password header |
| POST | `/v1/user/name/check` | Username availability validator (`{name}`) |
| POST | `/v1/user/rule/password` | Password-policy validator (`{username, password: sealed}`) |

## Models

`User` is the list/detail object. Its fields:

- `uid`, `ugreen_no`
- `username`, `role` (`admin` or `users`)
- `email` (masked on read, e.g. `s****e@example.com`),
  `email_encrypted` (present for some users; not decrypted by the SDK)
- `description`, `nickname`, `fullname`, `phone`
- `groups` (`[{gid, name}]`), e.g. `admin`, `users`, `ughomeusers`, and
  user-created groups
- `enable_home_dir`, `deny_change_pwd`, `enable_change_pwd`
- `dir_quota` and `unit` (the web UI enum: 0 = MB, 1 = GB, 2 = TB)
- `expire_time` (Unix seconds; -1 = never) and `expire_date`
- `is_expired`, `is_domain`, `account_type`, `invite`, `sex`,
  `cloud_backup`, `icon_modify_time_sec`, `mobile_guide`
- `otp_info` (the two-factor state: issuer, account, status, timestamps)

The password field is always empty in responses.

## Operations

### List and get

`users.List` calls `GET /v1/user/list?reverse=<bool>` and decodes
`data.list`. `users.Get(uid)` calls `GET /v1/user/uid/{uid}` and decodes
the user object. A uid ≤ 0 fails with `*validate.Error` before any
request; an unknown uid answers `*client.NotFoundError`.

### Create

`users.Create` calls `POST /v1/user/create` with the captured body:

```json
{
  "username": "bob",
  "password": "<RSA-sealed>",
  "email": "bob@example.com",
  "description": "",
  "role": "users",
  "groups": [{"name": "users"}],
  "enable_home_dir": false,
  "deny_change_pwd": false,
  "dir_quota": 0,
  "unit": 1
}
```

- The username is validated first with `POST /v1/user/name/check` (a
  taken name returns 1007).
- The password is sealed with a fresh key from `POST /v1/verify/check`.
- Before the create, the SDK calls `POST /v1/user/rule/password` with the
  same sealed password — the web UI's policy validator.
- `username`, `password`, and `role` are required; `role` must be `admin`
  or `users`; `dir_quota` must not be negative. Failures return
  `*validate.Error` before any request.
- Create omits `expire_time`/`expire_date`; the NAS defaults them
  (unlimited).
- A duplicate username answers **1007** "Username already exists, please
  enter another name!" (`client.CodeUsernameExists`).

### Update (read-modify-write)

`POST /v1/user/edit` is a **full replacement**. The SDK exposes
`UpdateRequestFromUser` and `users.Update(ctx, c, uid, req)`: read the
current user, overlay only the fields you mean to change, send the rest
back verbatim. Username and role are required; a non-empty password is
sealed and policy-checked, an empty one leaves the password unchanged.

The expiry fields travel in the edit body (`expire_time` Unix seconds,
`expire_date`), not in create.

Because the NAS masks email addresses on read (and returns an
`email_encrypted` value the SDK does not decrypt), a read-modify-write
update keeps the masked `email` value when the caller does not change it
— matching what the web UI sends for another user's form. Set `--email`
explicitly to change it.

### Delete

`DELETE /v1/user/delete` takes a JSON array of uids, for example
`[1001]`, and the current user's password RSA-sealed into the
`X-CurPass-Token` header. The web UI sends only that header for user
deletion (unlike volume deletion, which also sends `X-Cloud-Token`).
`users.Delete(ctx, c, uid)` seals the login password
(`client.SealCurrentPassword`) automatically. A wrong password answers
**1115**; a password sealed with the wrong key answers **1006**.

### Validators

- `users.CheckName(ctx, c, name)` → `POST /v1/user/name/check` with
  `{name}`. A free name answers 200 (available); a taken name answers
  **1007**, which the SDK maps to `false` without an error.
- `users.CheckPassword(ctx, c, username, password)` → `POST
  /v1/user/rule/password` with the sealed password. A rejected password
  returns the server's typed error.

## CLI

```sh
ugreen user list
ugreen user get 1000
ugreen user create --username bob --initial-password 'Hunter2!' --role users \
  --email bob@example.com --group users --quota 5 --unit 1
ugreen user update 1000 --description 'admin account' --add-group family
ugreen user update 1000 --new-password 'NewHunter2!'    # seal + policy check
ugreen user delete 1001                                # seals the login password
```

Mutating commands accept `--dry-run` and `-o json`; `user update` reads
the current user first and overlays only the flags passed. Group
memberships support `--group` / `--set-group` (replace) and `--add-group`
/ `--rm-group` (incremental, issue #10).

## MCP tools

`ugreen_user_list`, `ugreen_user_get`, `ugreen_user_create`,
`ugreen_user_update`, `ugreen_user_delete`. `ugreen_user_update` takes
only `uid` as required and overlays the provided fields on the current
user (read-modify-write); pointer fields let a caller clear an email or
description explicitly. `ugreen_user_delete` takes no password argument:
the SDK seals the configured login password.

## Notes

- Roles are `admin` and `users`. The web UI's role list also shows
  "Administrator" and "Standard user"; the wire values are the short
  strings.
- Built-in groups (`admin`, `users`, `ughomeusers`) are assigned by role;
  only user-created groups appear in `GET /v1/group/list`.
- The list order is the NAS's; the CLI sorts by uid for stable text and
  JSON output.
- Integration tests create a uniquely-prefixed account (`tfuser<ts>`)
  and delete it via `t.Cleanup`, gated behind `UGREEN_TEST_USERS=1`.
