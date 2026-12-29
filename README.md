# ugreen-go

A Go SDK for the **UGOS Pro** NAS API, plus two consumers in the same module:
the `ugreen` CLI and the `ugreen-mcp` MCP server.

UGOS Pro ships a web UI but no public API documentation, no CLI, and no SDK.
This project reverse-engineers the undocumented HTTP API from the web UI's
traffic and verifies it against a real NAS, so the device can be automated
from Go, a terminal, or an AI assistant.

> **Status: S1/S6 in progress.** The client package — transport, auth (RSA
> login handshake, token sealing), typed errors, automatic single-flight
> re-auth, async task machinery, and SDK-side validation — has landed
> (issues #4–#8). The `ugreen` CLI skeleton — `ugreen <domain> <action>`
> structure, `-o json`, `--dry-run`, session caching, and error-code
> decoration — landed with issue #9. The `ugreen-mcp` MCP server —
> streamable HTTP on port 8080, `ugreen_<domain>_<action>` tools,
> env-var configuration, optional bearer token, Docker image — landed
> with issue #11. The system domain — hardware, firmware, live readings,
> and the version contract (`system.SupportedVersion` /
> `system.CheckVersion`) — landed with issue #12 as the first tracer
> bullet through the SDK, CLI, and MCP. The volumes domain — list,
> create, delete, and usage — landed with issue #17, including the
> password-protected delete (RSA-sealed `X-CurPass-Token` header) and
> env-flag-gated integration tests. The files domain — list, create,
> upload, download, move, copy, delete, and rename — landed with issue
> #16, with the long-running move/copy operations returning task handles
> polled via the desktop task list and blocked on with `Wait`. The apps
> domain — App Center list, inspect, install, uninstall, start, stop, and
> service status — landed with issue #19, with install/uninstall returning
> task handles polled through `/v1/app/states` and blocked on with `Wait`.
> The logs domain — event/transfer query with filters and pagination, the
> users-and-modules filter metadata, and the CSV/HTML export — landed with
> issue #21. The users domain — list, get, create, read-modify-write
> update, delete, and the web UI's username/password validators — landed
> with issue #13. The groups domain — list, get, create, read-modify-write
> update, and delete, with membership that references users — landed with
> issue #14. The shares domain — list, get, create, read-modify-write
> update, delete, and the per-path access rules that reference users and
> groups — landed with issue #15. The iSCSI domain — LUNs backed by
> volumes, initiator groups, targets with CHAP, and the global settings,
> with password-protected LUN/target deletion — landed with issue #18.
> The network domain — interface read/write, DNS/gateway settings, default
> gateways, and the IPv6 nominee, with read-modify-write updates — landed
> with issue #20. The snapshots domain — snapshot folders, list, create,
> read-modify-write edit, body-carrying delete, and clone of shared folders
> and home directories — landed with issue #22. The downloads domain — the
> target directory and rates, running/finished task listings, queueing a URL
> as an async task blocked on with `Wait`, and task removal — landed with
> issue #23. The photos domain — the library timeline and folder browser,
> album CRUD, the indexed folder range and general settings, and the
> thumbnail-regeneration RPC (folder reindex) as an async task blocked on
> with `Wait` — landed with issue #24. The Theater domain — media-library
> CRUD, the scan task, users and permissions, preferences and metadata
> sources, videos, collections, and the recently played/updated lists —
> landed with issue #25. The Recycle Bin domain — the settings switches,
> share and user bins, listings, restore, empty/permanent delete, and the
> cleanup plans — also landed with issue #25. Credential management — one
> resolver shared by the CLI and the MCP server, secret files, stdin
> passwords, atomic writes, certificate pinning, and MCP token bootstrap —
> landed with issue #82.

## Tested versions

| Component | Version | Notes |
| --- | --- | --- |
| UGOS Pro | 1.17.0.0095 | Verified on a DXP4800 Plus (SN EC752JJ36253CF6C); `system.SupportedVersion` |
| ugreen-go SDK | 0.2.0 | `client.Version`; tested against UGOS 1.17.0.0095 | <!-- x-release-please-version -->
| Theater app | 1.17.0.0028 | `theater.SupportedVersion`; optional |
| Go | 1.27+ | Module floor; see `go.mod` |

Other UGOS builds may work but are unverified; `system.CheckVersion`
warns — never fails — when the NAS runs a different build. Re-validation
after a NAS update is mechanical: re-run the capture script in
`tools/capture`.

## Quickstart

```sh
go get github.com/lareira/ugreen-go
go build ./...
go test ./...
```

### SDK

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/lareira/ugreen-go/client"
)

func main() {
    c, err := client.New("192.168.20.20", client.WithInsecureSkipVerify())
    if err != nil {
        log.Fatal(err)
    }
    if _, err := c.Login(context.Background(), "admin", "hunter2"); err != nil {
        log.Fatal(err)
    }
    // Do-based calls re-authenticate automatically on session expiry
    // (1024), single-flight.
    var out map[string]any
    if err := c.Get(context.Background(), "/user/current/user", nil, &out); err != nil {
        log.Fatal(err)
    }
    fmt.Printf("user: %v\n", out)
}
```

### CLI

```sh
# Log in once: credentials go to ~/.config/ugreen/auth.json and the
# session to ~/.config/ugreen/session.json (both chmod 600). --pin records
# the NAS certificate fingerprint; --password-stdin keeps the password out
# of shell history.
printf '%s\n' "$NAS_PASSWORD" | ugreen auth login \
  --host 192.168.20.20 --user admin --password-stdin --pin

# Later commands reuse the cached session and re-login automatically when
# it expires.
ugreen auth status
ugreen auth status -o json   # machine-readable output for scripting
ugreen auth logout

# Mutating commands preview their request body with --dry-run.
printf '%s\n' "$NAS_PASSWORD" | ugreen auth login --dry-run \
  --host 192.168.20.20 --user admin --password-stdin

# Read-only system operations (issue #12).
ugreen system info       # hardware + identity (model, serial, UGOS version)
ugreen system firmware   # firmware version + update status
ugreen system stats      # live readings (CPU, memory, network, fans)

# Volume/storage operations (issue #17).
ugreen volumes list      # list volumes (name, filesystem, mount path, usage)
ugreen volumes create --pool pool1 --size 17GB --filesystem ext4
ugreen volumes delete --device /dev/mapper/...   # password-protected
ugreen volumes usage --pool pool1 --volume volume1

# File operations (issue #16).
ugreen files list --path /volume1/ugtest16
ugreen files create --path /volume1/ugtest16/newdir
ugreen files move --src /volume1/ugtest16/a.txt --dst /volume1/ugtest16/sub1
ugreen files copy --src /volume1/ugtest16/a.txt --dst /volume1/ugtest16/sub1
ugreen files delete --path /volume1/ugtest16/a.txt   # --forever to skip the recycle bin
ugreen files rename --path /volume1/ugtest16/a.txt --name b.txt
ugreen files upload --dir /volume1/ugtest16 --file ./a.txt
ugreen files download --path /volume1/ugtest16/a.txt --out ./a.txt

# App Center operations (issue #19).
ugreen apps list                 # installed apps (name, id, version, state)
ugreen apps list --all           # the full catalog
ugreen apps install com.ugreen.editor --volume /volume1   # waits for the install
ugreen apps uninstall com.ugreen.editor                   # waits for the uninstall
ugreen apps start com.ugreen.editor
ugreen apps stop com.ugreen.editor
ugreen apps status com.ugreen.editor

# User management (issue #13).
ugreen user list                          # uid, username, role, groups, email
ugreen user get 1000                     # one account
ugreen user create --username bob --initial-password 'Hunter2!' --role users
ugreen user update 1000 --description 'admin' --add-group family
ugreen user delete 1001                   # password-protected (seals the login password)

# User group management (issue #14).
ugreen group list                          # gid, name, members, description
ugreen group get 1000                      # one group
ugreen group create --name family --member alice --member agent
ugreen group update 1000 --add-member bob  # read-modify-write
ugreen group update 1000 --rm-member bob
ugreen group delete 1000

# Shared folders (issue #15).
ugreen share list                          # id, name, path, filesystem
ugreen share get 7                         # one share's settings
ugreen share create --name media --volume /volume1 \
  --user alice=read --group family=rw
ugreen share update 7 --quota 1024 --hide-network   # read-modify-write
ugreen share permissions 7                 # access rules (id or path)
ugreen share set-permissions 7 --group family=rw --user alice=none
ugreen share delete 7                      # deletes the folder and its contents

# Log Center operations (issue #21).
ugreen logs list                          # newest page of the event log
ugreen logs list --module login --level warning --asc
ugreen logs list --transfer               # Samba, FTP, WebDAV, file manager
ugreen logs filters                       # users and modules to filter by
ugreen logs export --out log.csv          # CSV with a byte order mark
ugreen logs export --format html --out log.html

# Filesystem snapshots (issue #22).
ugreen snapshot folders                   # home directories and shares, with snapshot counts
ugreen snapshot list media                # a folder's snapshots (locked/accessible, description)
ugreen snapshot create media --desc before-upgrade
ugreen snapshot edit media 101 --lock     # read-modify-write
ugreen snapshot clone media 101 restored  # copy into a new share beside the original
ugreen snapshot delete media 101           # locked snapshots are deleted too

# Download-center operations (issue #23).
ugreen downloads status                 # target directory, free space, rates, counts
ugreen downloads list                   # running then finished tasks
ugreen downloads add https://example.com/big.iso --dir /volume1/download
ugreen downloads remove 12 --delete-file --running

# Photos operations (issue #24).
ugreen photos timeline                  # library timeline (--storage personal|shared|all)
ugreen photos nodes                     # timeline day markers
ugreen photos browse [path]             # a folder's subfolders and pictures
ugreen photos tree [path]               # the photo folder tree
ugreen photos picture 42                # one picture
ugreen photos albums                    # album list
ugreen photos album create Trip         # create a normal album
ugreen photos album get album-1         # one album
ugreen photos album pictures album-1    # one album's pictures
ugreen photos album add album-1 42 43   # add pictures to an album
ugreen photos folder add /volume1/photos --storage shared
ugreen photos folder default /home/agent/Photos
ugreen photos folders                   # indexed folder range and scan state
ugreen photos settings                  # app state and general settings
ugreen photos reindex                   # regenerate thumbnails; waits for the scan
ugreen photos reindex --cancel          # cancel an in-flight scan

# Network configuration (issue #20).
ugreen network interface list             # name, label, type, link, IPv4
ugreen network interface get LAN1         # by name or label
ugreen network interface update eth0 --add-ipv4-dns 9.9.9.9   # read-modify-write
ugreen network general get                # DNS, gateways, switches
ugreen network general update --dns-auto
ugreen network gateway list               # priority order
ugreen network gateway order --iface LAN2 --iface LAN1
ugreen network ipv6                        # IPv6 nominee
```

Credentials can also come from the `UGREEN_HOST` / `UGREEN_USER` /
`UGREEN_PASSWORD` environment variables, and the config directory can be
overridden with `UGREEN_CONFIG_DIR`. Errors are decorated with their UGOS
code (`error 1024 (auth expired): …`). When the NAS runs a UGOS version
other than the tested one, `ugreen system info` / `firmware` print a
warning to stderr — the command still succeeds (issue #12). Volume
creation and deletion preview their request with `--dry-run`; deletion
is password-protected with the login password (issue #17). Update commands
are read-modify-write: only the named fields
change, and list fields support `--set-<field>` / `--add-<field>` /
`--rm-<field>` (with `match=` selectors for object lists; issue #10).
Theater commands cover the media libraries and their scan
(`ugreen theater libraries`, `library create`, `library scan`, ...) and the
Recycle Bin commands cover the bins and cleanup plans (`ugreen recycle
status`, `list`, `files`, `restore`, `empty --force`, `plan list`, ...).

#### Credentials, secret files, and TLS

Credentials resolve **per field**, highest precedence first:

1. CLI flags (`--host`, `--user`, `--password`, `--cert-fingerprint`,
   `--insecure`)
2. `UGREEN_HOST`, `UGREEN_USER`, `UGREEN_PASSWORD`, `UGREEN_INSECURE`,
   `UGREEN_CERT_FINGERPRINT`
3. `UGREEN_PASSWORD_FILE` and `UGREEN_MCP_TOKEN_FILE` (Docker secrets,
   systemd credentials)
4. `auth.json` written by `ugreen auth login`
5. an actionable error

`VAR` beats `VAR_FILE`, and the environment beats `auth.json`, so existing
deployments are unaffected. The CLI and `ugreen-mcp` share this resolver:
log in once and neither binary needs the password in its environment.

```sh
# Keep the password out of shell history and ps.
printf '%s\n' "$NAS_PASSWORD" | ugreen auth login \
  --host 192.168.20.20 --user admin --password-stdin

# Trust the NAS certificate on first use: record and print its fingerprint.
printf '%s\n' "$NAS_PASSWORD" | ugreen auth login \
  --host 192.168.20.20 --user admin --password-stdin --pin

# Containers: inject secrets as files, and pin instead of disabling TLS.
UGREEN_HOST=192.168.20.20 UGREEN_USER=admin \
  UGREEN_PASSWORD_FILE=/run/secrets/nas_password \
  UGREEN_CERT_FINGERPRINT=4D:D2:EA:... ugreen auth status
```

A pinned fingerprint wins over `UGREEN_INSECURE`, and there is no silent
fallback: a mismatch fails the connection. `auth.json` (0600) holds the
NAS credentials and the optional fingerprint; the MCP bearer token has a
separate lifecycle and lives in `mcp-token` (0600), never in `auth.json`.
`UGREEN_CONFIG_DIR` works for both binaries, so one config directory per
NAS is enough:

```sh
printf '%s\n' "$ANDON_PASSWORD" | UGREEN_CONFIG_DIR=~/.config/ugreen/andon \
  ugreen auth login --host 192.168.20.30 --user admin --password-stdin
UGREEN_CONFIG_DIR=~/.config/ugreen/andon ugreen auth status
UGREEN_CONFIG_DIR=~/.config/ugreen/andon ugreen mcp token --write
UGREEN_CONFIG_DIR=~/.config/ugreen/andon ugreen-mcp
```

```sh
# Generate the MCP token once and print the client registration.
ugreen mcp token --write
ugreen mcp config --client opencode   # or claude / codex
```

### MCP server

`ugreen-mcp` exposes the NAS to MCP clients (AI assistants) over
streamable HTTP, with tools named `ugreen_<domain>_<action>`. It uses the
same credential resolver as the CLI: flags do not apply, but the
`UGREEN_*` environment, secret files, and `auth.json` do. With no
credential environment at all, it reads the `auth.json` written by
`ugreen auth login`.

| Variable | Required | Default | Purpose |
| --- | --- | --- | --- |
| `UGREEN_HOST` | no | `auth.json` | NAS host |
| `UGREEN_USER` | no | `auth.json` | NAS username |
| `UGREEN_PASSWORD` | no | `auth.json` | NAS password |
| `UGREEN_PASSWORD_FILE` | no | — | Read the password from a file (Docker secrets, systemd); `UGREEN_PASSWORD` wins when both are set |
| `UGREEN_INSECURE` | no | `false` | Skip TLS verification (compatibility; prefer a pin) |
| `UGREEN_CERT_FINGERPRINT` | no | `auth.json` | Pin the leaf certificate by SHA-256; wins over `UGREEN_INSECURE` |
| `UGREEN_CONFIG_DIR` | no | user config dir | Config directory, also holding `auth.json` and `mcp-token` |
| `UGREEN_MCP_TOKEN` | no | `mcp-token` | Bearer token for the MCP endpoint; empty = no auth |
| `UGREEN_MCP_TOKEN_FILE` | no | — | Read the bearer token from a file; `UGREEN_MCP_TOKEN` wins when both are set |
| `UGREEN_MCP_ADDR` | no | `:8080` | Listen address; binding a non-loopback address without a token logs a warning |

The server logs in at startup — fail fast on bad credentials — and the
client re-authenticates automatically when the session expires. A
group/world-readable `auth.json` produces a warning, not a failure. When
the NAS runs a UGOS version other than the tested one, the server logs a
warning at startup (issue #12). The current tools cover the auth, system,
users, groups, shares, volumes, files, apps, iSCSI, network, logs,
Sync & Backup, snapshots, and downloads domains:

- `ugreen_auth_login` / `ugreen_auth_logout` — manage the NAS session
- `ugreen_auth_status` — is the session logged in?
- `ugreen_auth_heartbeat` — public connectivity probe
- `ugreen_system_info` — hardware + identity (model, serial, UGOS version)
- `ugreen_system_firmware` — firmware version + update status
- `ugreen_system_stats` — live readings (CPU, memory, network, fans)
- `ugreen_user_list` / `ugreen_user_get` — list local users and read one by uid
- `ugreen_user_create` — create a user (sealed password + policy check)
- `ugreen_user_update` — update a user read-modify-write
- `ugreen_user_delete` — delete a user (password-protected)
- `ugreen_group_list` / `ugreen_group_get` — list local groups and read one by gid
- `ugreen_group_create` — create a group with members that reference users
- `ugreen_group_update` — update a group read-modify-write
- `ugreen_group_delete` — delete a group
- `ugreen_shares_list` / `ugreen_shares_get` — list shared folders and read one by id
- `ugreen_shares_create` — create a share with access rules referencing users and groups
- `ugreen_shares_update` — update share settings read-modify-write
- `ugreen_shares_delete` — delete a share and its contents (password-protected)
- `ugreen_shares_permissions` / `ugreen_shares_set_permissions` — read/change a share's access rules
- `ugreen_volumes_list` — list volumes
- `ugreen_volumes_create` — create a volume on a storage pool
- `ugreen_volumes_delete` — delete a volume (password-protected)
- `ugreen_volumes_usage` — volume space usage breakdown
- `ugreen_files_list` — list the files and folders in a directory
- `ugreen_files_create` — create a folder
- `ugreen_files_move` / `ugreen_files_copy` — move/copy paths (async, waits for the task)
- `ugreen_files_delete` — delete paths (recycle bin or permanent)
- `ugreen_files_rename` — rename a file or folder
- `ugreen_files_upload` — upload a file (base64 contents)
- `ugreen_files_download` — download a file (base64 contents)
- `ugreen_logs_list` — query the event or transfer log
- `ugreen_logs_filters` — users and modules that appear in the log
- `ugreen_logs_export` — export the log as CSV or HTML (base64 contents)
- `ugreen_syncbackup_status` — Sync & Backup settings and warnings
- `ugreen_syncbackup_tasks_list` / `ugreen_syncbackup_tasks_get` — sync/backup tasks and live progress
- `ugreen_syncbackup_tasks_create` / `ugreen_syncbackup_tasks_update` — create/update a task
- `ugreen_syncbackup_tasks_start` / `ugreen_syncbackup_tasks_stop` / `ugreen_syncbackup_tasks_delete` — task control
- `ugreen_syncbackup_tasks_check_name` / `ugreen_syncbackup_tasks_check_paths` — task name/path checks
- `ugreen_syncbackup_connections_list` / `ugreen_syncbackup_connections_create` — remote sync/backup connections
- `ugreen_syncbackup_logs_summary` / `ugreen_syncbackup_logs_tasks` / `ugreen_syncbackup_logs_transfers` / `ugreen_syncbackup_logs_operations` — logs
- `ugreen_syncbackup_pools` — storage pools available as backup targets
- `ugreen_syncbackup_device` / `ugreen_syncbackup_api_key` — Syncthing device settings
- `ugreen_iscsi_lun_*` / `ugreen_iscsi_target_*` / `ugreen_iscsi_group_*` — iSCSI LUNs, targets, and initiator groups
- `ugreen_iscsi_setting_*` — global iSCSI settings and the port check
- `ugreen_network_interface_list` / `ugreen_network_interface_get` — list interfaces and read one by name or label
- `ugreen_network_interface_update` — update an interface read-modify-write
- `ugreen_network_general_get` / `ugreen_network_general_update` — general network settings
- `ugreen_network_gateway_list` / `ugreen_network_gateway_set` — default gateway order
- `ugreen_network_ipv6` — IPv6 nominee
- `ugreen_snapshots_folders` — home directories and shares that can hold snapshots
- `ugreen_snapshots_list` — one folder's snapshots by folder name
- `ugreen_snapshots_create` — take a snapshot of a folder
- `ugreen_snapshots_edit` — change a snapshot's description/lock read-modify-write
- `ugreen_snapshots_delete` — delete snapshots (locked ones too)
- `ugreen_snapshots_clone` — copy a snapshot into a new shared folder
- `ugreen_downloads_list` — running and finished download tasks
- `ugreen_downloads_status` — target directory, free space, rates, and counts
- `ugreen_downloads_add` — queue a URL and wait for the download task
- `ugreen_downloads_remove` — remove a download task by numeric id
- `ugreen_photos_timeline` / `ugreen_photos_timeline_nodes` — the photo timeline and its day markers
- `ugreen_photos_browse` / `ugreen_photos_tree` / `ugreen_photos_picture` — the folder browser, folder tree, and one picture
- `ugreen_photos_albums` / `ugreen_photos_album_get` — list albums and read one
- `ugreen_photos_album_create` / `ugreen_photos_album_rename` / `ugreen_photos_album_delete` — album CRUD
- `ugreen_photos_album_pictures` / `ugreen_photos_album_add` — one album's pictures and adding pictures
- `ugreen_photos_folders` / `ugreen_photos_folder_add` / `ugreen_photos_folder_remove` / `ugreen_photos_folder_default` — the indexed folder range
- `ugreen_photos_settings` / `ugreen_photos_status` — general settings and folder-range readiness
- `ugreen_photos_reindex` / `ugreen_photos_reindex_cancel` — regenerate thumbnails and wait for the scan, or cancel it

- `ugreen_theater_libraries` / `ugreen_theater_library` — media libraries and one library
- `ugreen_theater_library_create` / `ugreen_theater_library_rename` / `ugreen_theater_library_delete` / `ugreen_theater_library_sort` — library CRUD and ordering
- `ugreen_theater_scan` / `ugreen_theater_scan_status` — scan a library and wait, or read the scan state
- `ugreen_theater_users` / `ugreen_theater_videos` / `ugreen_theater_search` / `ugreen_theater_collections` — users, videos, search, and collections
- `ugreen_theater_collection_create` / `ugreen_theater_collection_rename` / `ugreen_theater_collection_delete` — collection CRUD
- `ugreen_theater_recent_played` / `ugreen_theater_recent_updated` — recent lists
- `ugreen_theater_preferences` / `ugreen_theater_data_source` — preferences and metadata sources
- `ugreen_recycle_status` / `ugreen_recycle_config` — the recycle bin switches
- `ugreen_recycle_bins` / `ugreen_recycle_files` — bins and their files
- `ugreen_recycle_restore` / `ugreen_recycle_empty` / `ugreen_recycle_delete` / `ugreen_recycle_switch` — restore and destructive actions
- `ugreen_recycle_plans` / `ugreen_recycle_plan_choices` / `ugreen_recycle_plan_add` / `ugreen_recycle_plan_edit` / `ugreen_recycle_plan_remove` — cleanup plans

```sh
# Once on the host: log in (--pin records the NAS certificate fingerprint)
# and create the MCP bearer token.
printf '%s\n' "$NAS_PASSWORD" | ugreen auth login \
  --host 192.168.20.20 --user admin --password-stdin --pin
ugreen mcp token --write

# Start the server with the config directory mounted read-only, a
# non-root UID, and the port bound to loopback. See compose.yaml.
UGREEN_CONFIG_DIR="$HOME/.config/ugreen" docker compose up -d
```

Point your MCP client at `http://localhost:8080/` with the bearer token.
`ugreen mcp config --client opencode|claude|codex` prints the exact
registration for your client. For Docker secrets or systemd credentials,
set `UGREEN_HOST`, `UGREEN_USER`, `UGREEN_PASSWORD_FILE`, and
`UGREEN_MCP_TOKEN_FILE` instead of mounting the config directory; never
pass `-e UGREEN_PASSWORD`.

> The `client` package is the single test seam: SDK, CLI, and MCP tests all
> run against a mock UGOS server built on `httptest`. See
> [docs/testing.md](docs/testing.md).

## Repository layout

```
client/        transport, auth, envelope, typed errors
models/        shared typed structs
users/         user CRUD            groups/      group CRUD
shares/        shared folders       volumes/     volumes & storage
files/         file operations      iscsi/       LUNs, targets, groups
apps/          app lifecycle        network/     interface config
system/        read-only system     logs/        log operations
snapshots/     filesystem snapshots downloads/   download center
photos/        Photos + RPCs        theater/     Theater
recyclebin/    Recycle Bin          syncbackup/  Sync & Backup
cmd/ugreen/    the ugreen CLI
cmd/ugreen-mcp/ the ugreen-mcp MCP server
tools/capture/ Playwright capture script (API discovery)
```

## Documentation

- [Endpoint inventory](docs/api.md) — every known UGOS Pro endpoint
- [Testing](docs/testing.md) — mock-server unit tests and integration tests
- [Releasing](docs/releasing.md) — release PRs, tags, binaries, and the MCP image
- [Per-domain API docs](docs/domains/) — one page per domain
- [ADR-0001](docs/adr/0001-reverse-engineering-methodology.md) — how the API was reverse-engineered

## License

[PolyForm Noncommercial 1.0.0](LICENSE) with attribution via [NOTICE](NOTICE).
Not OSI-approved by design; the future Terraform provider is first-party, so
there is no conflict.