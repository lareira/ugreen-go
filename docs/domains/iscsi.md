# iscsi — API documentation

> **Status: landed (S5, issue #18).** iSCSI management end-to-end through
> the SDK, CLI, and MCP: LUNs backed by volumes, initiator groups, targets,
> and the global SAN Manager settings. The endpoint names and payloads
> follow the SAN Manager's web bundle; the
> env-gated integration tests are the live verification step.

The SAN Manager exposes four related resources:

- **LUNs** — logical units carved out of a storage volume (thin or thick).
- **Groups** — initiator groups: named sets of initiator IQNs used for
  access control.
- **Targets** — iSCSI targets, each mapping one LUN, with optional CHAP.
- **Settings** — the global IQN prefix, service port, and CHAP state.

See the [endpoint inventory](../api.md#iscsi) for the canonical list.

## Endpoints

All endpoints require auth headers.

### LUNs

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/iscsi/lun?page=1&page_size=N` | List LUNs (`data.results`, `data.total`) |
| POST | `/v1/iscsi/lun` | Create a LUN (empty data; async) |
| PUT | `/v1/iscsi/lun?id={id}` | Update a LUN (empty data) |
| DELETE | `/v1/iscsi/lun` | Delete LUNs; body `{lun_ids, exclude}`; password-protected |
| GET | `/v1/iscsi/lun/exist?name=...` | Name availability (`data.is_exist`) |
| GET | `/v1/iscsi/lun/predict` | Next auto-generated name (`data.name`) |
| GET | `/v1/iscsi/lun/page?id=...&page_size=...` | Page a LUN appears on (`data.page`) |

### Groups

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/iscsi/group?page=1&page_size=N` | List groups |
| POST | `/v1/iscsi/group` | Create a group; body `{name, desc, iqns}` |
| PUT | `/v1/iscsi/group?id={id}` | Update a group; same body |
| DELETE | `/v1/iscsi/group` | Delete groups; body `{group_ids, exclude}` |
| GET | `/v1/iscsi/group/exist?name=...` | Name availability |
| GET | `/v1/iscsi/group/bind?group_id=...` | LUNs bound to a group (`data.result`) |
| POST | `/v1/iscsi/group/check` | IQN bindings; body `{iqns: [...]}` |
| GET | `/v1/iscsi/group/predict` | Next auto-generated name |

### Targets

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/iscsi/target` | List targets |
| POST | `/v1/iscsi/target` | Create a target mapping one LUN |
| PUT | `/v1/iscsi/target?id={id}` | Update a target |
| DELETE | `/v1/iscsi/target` | Delete targets; body `{target_ids, exclude}` |
| POST | `/v1/iscsi/target/deleteWithLun` | Delete a target and its LUNs; password-protected |
| POST | `/v1/iscsi/target/enable?id=...` | Enable a target |
| POST | `/v1/iscsi/target/disable?id=...` | Disable a target |
| GET | `/v1/iscsi/target/conn?target_name=...` | Initiator connections (`data.results`) |
| GET | `/v1/iscsi/target/predict` | Next name and IQN (`data.name`, `data.iqn`) |
| GET | `/v1/iscsi/target/exist?target_name=...&target_iqn=...` | Name/IQN availability |
| GET | `/v1/iscsi/target/page?id=...&page_size=...` | Page a target appears on |
| POST | `/v1/iscsi/target/checkCustomPassword` | CHAP password validator (inventory only; not modeled by the SDK) |

### Settings

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/v1/iscsi/setting` | Global settings |
| POST | `/v1/iscsi/setting` | Update the whole configuration |
| GET | `/v1/iscsi/setting/portCheck?port=...` | Port availability |
| POST | `/v1/iscsi/setting/checkCustomPassword` | CHAP password validator (inventory only; not modeled by the SDK) |
| GET | `/v1/iscsi/popup` | First-run guide state (inventory only; not modeled by the SDK) |
| POST | `/v1/iscsi/popup` | Mark the guide seen (inventory only; not modeled by the SDK) |

## Models

`iscsi.LUN` is the data of the LUN list:

| Field | Meaning |
| --- | --- |
| `id` | numeric LUN id |
| `name` / `desc` | name and description |
| `size` | size in bytes |
| `size_type` | the unit create/edit uses: `GB` or `TB` |
| `type` | `thin` or `thick` |
| `status` | 0 normal, 1 damage, 2 read-only, 3 no space, 4 protect, 5 creating, 6 editing, 7 removing, 8 expanding |
| `uuid` | LUN UUID |
| `volume_name` / `volume_label` | the backing volume |
| `used_size` | bytes used (-1 while the NAS computes it) |
| `access_type` / `group_access` | group access rules |
| `targets` | targets this LUN is mapped to (`target_id`, `target_name`, `target_iqn`) |
| `enable_fua` | FUA enabled |
| `broken_reason` | non-zero when the LUN is broken |

`iscsi.Group` is the data of the group list: `id`, `name`, `desc`,
`initiator_iqns`, and `status`.

`iscsi.Target` is the data of the target list: `id`, `name`, `iqn`,
`chap_type` (`close`, `default`, `custom`), `luns` (`lun_id`, `lun_name`),
`chap_info` (`type`, `userid`, `mutual_userid`), `enable_head_crc`,
`enable_data_crc`, `multi_conn`, `status`, and `ready_state`.

`iscsi.Settings` is the global configuration: `iqn_prefix`, `port`, `type`
(0 disabled, 1 one-way CHAP, 2 mutual CHAP), `userid`, and
`mutual_userid`.

## Operations

### LUNs

- **List** — `iscsi.ListLUNs(ctx, c, pageSize)`.
- **Create** — `iscsi.CreateLUN(ctx, c, iscsi.CreateLUNRequest{Name,
  Description, Size, SizeType, VolumeName, Type})`. `Size` is in
  `SizeType` units (`GB` or `TB`), not bytes. The NAS answers an empty
  data object and creates the LUN asynchronously with status
  `LUNStatusCreating`; poll the list for completion.
- **Update (read-modify-write)** — `iscsi.UpdateLUNRequestFromLUN(lun)`
  returns the editable fields, including `Size` converted back to
  `SizeType` units; overlay the fields you mean to change and call
  `iscsi.UpdateLUN(ctx, c, id, req)`. The backing volume and LUN type are
  fixed after creation; the size may grow. Changing only the unit
  (`--size-type` / `size_type`) rescales the value to keep the byte count
  unchanged. `GroupAccess` is the whole
  list; the CLI edits it with `--group-access id[:mode[:name]]` or
  `--clear-group-access`, and the MCP tool takes a `group_access` array
  (an empty array clears it).
- **Delete** — `iscsi.DeleteLUN(ctx, c, id, password)`. Password-protected:
  the password is sealed with a fresh key from `POST /v1/verify/check`
  and sent in `X-CurPass-Token`. A failed verification answers **1101**
  "Password verification failed!" (`client.CodePasswordVerify`). The CLI
  uses the configured NAS password unless `--current-password` overrides
  it. To remove a LUN and its target together, use
  `DeleteTargetWithLUNs`.

### Groups

- **List** — `iscsi.ListGroups`.
- **Create** — `iscsi.CreateGroup` with `Name`, `Description`, and
  `InitiatorIQNs`. The wire body is `{name, desc, iqns}`.
- **Update (read-modify-write)** — `iscsi.UpdateGroupRequestFromGroup`,
  then `iscsi.UpdateGroup(ctx, c, id, req)`. The IQN list is the whole
  list.
- **Delete** — `iscsi.DeleteGroup(ctx, c, id)`. Not password-protected.
- **Helpers** — `GroupExists`, `PredictGroupName`, `GroupBindings` (the
  LUNs a group can access), and `CheckInitiatorIQNs` (whether IQNs are
  already bound).

### Targets

- **List** — `iscsi.ListTargets`.
- **Create** — `iscsi.CreateTarget` with `Name`, `IQN`, `LUNID`, and a
  CHAP configuration. `chap_type` is `close` (disabled), `default` (the
  global credentials), or `custom`. With `custom`, `CHAP.Type` must be 1
  (one-way) or 2 (mutual), and `CHAP.UserID` and `CHAP.Password` are
  required; type 2 adds the mutual user and password. Passwords are
  plaintext on the Go type and are sealed with a fresh key before sending.
  The CLI's `--chap-info-type 2` / `--mutual` and the MCP `chap_info_type` / `mutual` fields select type 2. Turning custom CHAP on for a target that
  had it off requires a new password (and a mutual password for type 2).
  CHAP flags are rejected unless the effective `chap_type` is `custom`.
- **Update (read-modify-write)** — `iscsi.UpdateTargetRequestFromTarget`,
  overlay the fields, then `iscsi.UpdateTarget(ctx, c, id, req)`. An empty
  custom CHAP password keeps the stored one.
- **Delete** — `iscsi.DeleteTarget(ctx, c, id)`, or
  `iscsi.DeleteTargetWithLUNs(ctx, c, id, password)` for a target that
  still maps LUNs. The latter is password-protected like LUN deletion.
- **Enable/disable** — `iscsi.SetTargetEnabled(ctx, c, id, enabled)`.
- **Helpers** — `TargetConnections` (initiator connections), `PredictTarget`
  (next name and IQN), `TargetExists`, and `TargetPageIndex`.

### Settings

- **Get** — `iscsi.GetSettings(ctx, c)`.
- **Set** — `iscsi.SetSettings(ctx, c, iscsi.SettingsRequest{IQNPrefix,
  Port, CHAP})`, or `SettingsRequestFromSettings(current)` then overlay only
  the changed fields. The whole configuration is sent; CHAP passwords are
  sealed before sending, and an empty password keeps the stored one (the
  read-modify-write path used by the CLI and MCP). The CLI and MCP require
  a password when enabling CHAP from disabled and a mutual password when
  switching to mutual CHAP. `Port` must be 1001-65535.
- **Port check** — `iscsi.CheckPort(ctx, c, port)` reports
  `is_available` and `is_system_reserved`.

## CLI

```sh
ugreen iscsi lun list
ugreen iscsi lun create --name data --size 10 --volume volume1 --type thin
ugreen iscsi lun update 1 --description 'hot data' --enable-fua
ugreen iscsi lun update 1 --group-access 1:rw
ugreen iscsi lun update 1 --clear-group-access
ugreen iscsi lun delete 1

ugreen iscsi target list
ugreen iscsi target create --name target1 --iqn iqn.2025-03.com.ugreen:t1 --lun-id 1
ugreen iscsi target create --name t2 --iqn iqn.2025-03.com.ugreen:t2 --lun-id 1 \
  --chap-type custom --chap-user u --chap-password supersecret123 --mutual \
  --mutual-user m --mutual-password supersecret456
ugreen iscsi target update 1 --enable-head-crc
ugreen iscsi target enable 1 --disable
ugreen iscsi target connections --target target1
ugreen iscsi target delete 1 --with-luns

ugreen iscsi group list
ugreen iscsi group create --name workstations --iqn iqn.1994-05.com.redhat:w1
ugreen iscsi group update 1 --add-iqn iqn.1994-05.com.redhat:w2
ugreen iscsi group delete 1

ugreen iscsi setting get
ugreen iscsi setting set --port 3261
ugreen iscsi setting port-check 3261
```

Mutating commands accept `--dry-run` and `-o json`; update commands read
the current resource and overlay only the flags passed. LUN deletion and
`target delete --with-luns` use the configured NAS password.

## MCP tools

`ugreen_iscsi_lun_list`, `ugreen_iscsi_lun_create`,
`ugreen_iscsi_lun_update`, `ugreen_iscsi_lun_delete`;
`ugreen_iscsi_target_list`, `ugreen_iscsi_target_create`,
`ugreen_iscsi_target_update`, `ugreen_iscsi_target_delete`,
`ugreen_iscsi_target_enable`, `ugreen_iscsi_target_connections`;
`ugreen_iscsi_group_list`, `ugreen_iscsi_group_create`,
`ugreen_iscsi_group_update`, `ugreen_iscsi_group_delete`;
`ugreen_iscsi_setting_get`, `ugreen_iscsi_setting_set`, and
`ugreen_iscsi_setting_port_check`. Update tools take the id as the only
required field and overlay the provided fields on the current resource
(read-modify-write).

## Notes

- **Mutations answer an empty data object.** The NAS creates LUNs, groups,
  and targets asynchronously; the SDK does not poll inside the operation.
  The integration tests poll the list; the web UI waits for a websocket
  refresh.
- **LUN and target-with-LUN deletion are password-protected.** The password
  is sealed with a fresh key from `POST /v1/verify/check`
  (`client.SealPassword`), exactly as the web UI does, and sent in
  `X-CurPass-Token`. A bad token answers **1101** "Password verification
  failed!".
- **CHAP passwords are sealed, not stored in clear.** On the Go request
  type they are plaintext, and the SDK seals each non-empty password before
  sending. Response models never carry passwords.
- **LUN size uses units, not bytes.** The create/edit body carries the
  number in `size_type` units; the list reports bytes.
  `UpdateLUNRequestFromLUN` converts back and keeps the float, so a
  description-only update cannot change the size.
- **Integration tests** create a uniquely-prefixed group, LUN, and target
  (`tfis<ts>`), back the LUN on a ready volume, and delete them via
  `t.Cleanup` (target with its LUN, then any leftover LUN, then the
  group). They are gated behind `UGREEN_TEST_ISCSI=1`.
