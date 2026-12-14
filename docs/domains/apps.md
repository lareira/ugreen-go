# apps — API documentation

> **Status: landed (issue #19).** App Center management end-to-end through
> the SDK, CLI, and MCP: list, inspect, install, uninstall, start, stop,
> and report live service state. The endpoints and response shapes were
> captured from the web UI's App Center (UGOS Pro 1.17.0.0095). Install and
> uninstall are asynchronous: they return task handles polled via
> `GET /v1/app/states` and blocked on with `Wait`. The env-gated integration
> tests (`apps/integration_test.go`) are the live verification step.

## Endpoints

See the [endpoint inventory](../api.md#apps) for the canonical list. All
endpoints live under **v1** and require auth headers.

| Method | Path | Notes |
| --- | --- | --- |
| POST | `/v1/app/list` | List the App Center catalog (installed view or full catalog) |
| GET | `/v1/app/info?id=<appID>&uploadCache=true` | One app's detail |
| POST | `/v1/app/preCheckInstall` | Validate an install before submitting it |
| POST | `/v1/app/install` | Install an app — **async workflow** |
| POST | `/v1/app/uninstall` | Uninstall an app — **async workflow** |
| POST | `/v1/app/ctl` | Start/stop an app (synchronous) |
| POST | `/v1/app/service/status` | Live service state of one or more apps |
| GET | `/v1/app/states` | Current app workflows (install/uninstall/update) |
| GET | `/v1/app/eula` | App Center terms-of-use document + `is_agree` (web UI gate) |
| GET | `/v1/app/need_update/list` | Apps with a newer published version (web UI update badge) |
| GET | `/v1/app/tags` | App category tags for the App Center filters |
| GET | `/v1/app/suggest_flag` | Suggested-app flag |
| GET | `/v1/app/network/status` | Network readiness for app downloads |
| GET | `/v1/app/banner` | App Center banners |

The last six are web-UI support endpoints captured with the domain; the SDK
does not model them (the inventory records them for completeness).

## Models

- `App` — one App Center entry: `appId`, `parentAppID`, `icon`, `appType`,
  `arch`, `version` (published), `localVersion` (installed), `install`
  (0 = not installed, 1 = installed, 2 = installed with an update
  available), `installPath`, `installation_time`, `isRunning`,
  `daemon`, `exception`, `exceptionReason`, `removeAble`,
  `aloneModule`, `isDockerApp`, `category`, `i18n`, `downloads`,
  `releaseTime`, and the attached `status` section. `IsInstalled()`
  reports `install != 0`; `UpdateAvailable()` reports `install == 2`.
  `Name(lang)` returns the localized display name (falling back to the
  first translation, then the app id).
- `AppVersion` — the `version` / `localVersion` section: `version`,
  `versionNum`, `buildTime`, `size`, `lowVersion`, `beta`, `recommend`,
  `importantVersion`, `gray`, `dependList`, `models`, `FromType`.
- `AppI18n` — one localized description: `name`, `description`, `author`,
  `publisher`, `publisherLink`, `langName`, `tags`, `official`, `help`,
  `protocol`, `releaseNote`, `thumbs`, `thumbs_app`, `slogan`.
- `AppStatus` — the live service state (`/v1/app/service/status` and the
  list's `status` section): `app_id`, `version`, `versionNum`,
  `is_installed`, `is_running`, `is_enable`, `is_app_starting`,
  `is_exception`, `is_path_exception`, `run_status`, `install`,
  `exception_reason`, `status`, `run_type`, `run_state`.
- `AppState` — one `GET /v1/app/states` workflow entry: `appId`,
  `process`, `type`, `operate`, `error` (`code`, `msg`), `stage`, `flow`.

## Operations

| Function | Endpoint | Notes |
| --- | --- | --- |
| `List(ctx, c, opts...)` | POST `/v1/app/list` | Defaults to the Installed view (`inst_only`, `attach_status`, `sort_type: 4`); `WithInstalledOnly(false)` lists the full catalog |
| `Info(ctx, c, appID)` | GET `/v1/app/info` | One app's detail |
| `Install(ctx, c, appID, volume)` | POST `/v1/app/preCheckInstall` → `/v1/app/install` | **Async** — returns a `*client.Task`; block with `Wait` |
| `Uninstall(ctx, c, appID)` | POST `/v1/app/uninstall` | **Async** — returns a `*client.Task`; block with `Wait` |
| `Start(ctx, c, appID)` | POST `/v1/app/ctl` (`status: "start"`) | Synchronous request; the service state flips eventually — poll `Status` |
| `Stop(ctx, c, appID)` | POST `/v1/app/ctl` (`status: "stop"`) | Synchronous request; the service state flips eventually — poll `Status` |
| `Status(ctx, c, appIDs...)` | POST `/v1/app/service/status` | Map keyed by app id; requires at least one id |
| `States(ctx, c)` | GET `/v1/app/states` | Map keyed by app id; empty when no workflow runs |

All functions validate their required fields with the `validate` package
(issue #8) before any request is sent.

## Request bodies

- `POST /v1/app/list` — the web UI sends `{inst_only, attach_status, fast,
  sort_type, attach_container_parameter}`. The Installed view sends
  `{inst_only: true, attach_status: true, fast: false, sort_type: 4,
  attach_container_parameter: true}`; the All view sends `{ignore_inst:
  false, attach_status: true, sort_type: 1, online_only: true, fast:
  false, parts: ["ugos", "opensource", "contributor"],
  attach_container_parameter: true}`. Answers `{result: [App]}`.
- `POST /v1/app/preCheckInstall` — `{list: [{appID, volume, local}]}`,
  one entry per app (`local: false` for the catalog). Answers
  `{result: [{appID, code, msg}]}`; a non-zero `code` is a pre-check
  failure.
- `POST /v1/app/install` — `{installPath, ids: [appID], as_default:
  false, version: 1}`. Answers a map keyed by app id, each
  `{appId, process, type, operate, error: {code, msg}, stage, flow}`;
  a non-zero `error.code` is an immediate failure.
- `POST /v1/app/uninstall` — `{ids: [appID], clean: true,
  user_data_keys: []}`; `clean: true` removes user data (as the web UI
  does). Answers a map keyed by app id with `{error: {code, msg}}`.
- `POST /v1/app/ctl` — `{id, status: "start" | "stop"}`.
- `POST /v1/app/service/status` — `{ids: [appID...]}`. Answers a map keyed
  by app id, plus a duplicate `list` array that the SDK does not model.
- `GET /v1/app/states` — answers a map keyed by app id; empty when no
  workflow is running.

## Async operations

Install and uninstall are asynchronous workflows. The install/uninstall
response carries the workflow's initial state; the SDK returns a
`*client.Task` built with `client.NewTaskFunc` (issue #19) that polls
`GET /v1/app/states` and maps the app's workflow entry to a task status:

- **`error.code != 0`** — failure (the task's message is `error.msg`).
- **expected completed type** — success: an install accepts
  `AppStateInstallingCompleted` (12) or `AppStateUpdatingCompleted` (13);
  an uninstall accepts `AppStateUninstallingCompleted` (11). A completed
  entry of another type is stale (entries linger briefly) and is ignored.
- **no entry** — success only after a relevant workflow entry was
  observed. Before the workflow registers, absence is not proof the
  operation finished, so the task keeps polling.
- **anything else** — still running.

The install response's initial workflow type seeds the task as observed, so
an install that completes before the first poll still terminates instead of
polling forever.

The service status alone is not a reliable terminal signal: the real NAS
reports the app installed while the install workflow is still finishing,
and rejects a follow-up operation with **7026** "App installation in
progress". The workflow state is therefore the authoritative tracker.
Callers block with `Wait` (returning `*client.TaskFailedError` on
failure) or poll with `Status`.

## CLI

```sh
ugreen apps list                 # installed apps (name, id, version, state)
ugreen apps list --all           # the full catalog
ugreen apps install com.ugreen.editor --volume /volume1
ugreen apps uninstall com.ugreen.editor
ugreen apps start com.ugreen.editor
ugreen apps stop com.ugreen.editor
ugreen apps status com.ugreen.editor
```

`install`, `uninstall`, `start`, and `stop` accept `--dry-run`, which
previews the request body; `list` and `status` are read-only and reject it.
`install` and `uninstall` block until the workflow completes.

## MCP tools

`ugreen_apps_list`, `ugreen_apps_install`, `ugreen_apps_uninstall`,
`ugreen_apps_start`, `ugreen_apps_stop`, and `ugreen_apps_status` mirror
the CLI operations; `ugreen_apps_install` / `ugreen_apps_uninstall` wait
for the workflow before returning.

## Notes

- The NAS filters the App Center catalog by the `client-version` request
  header (verified against the live NAS during issue #19 validation): a
  value that parses to 0 — such as the SDK version `0.1.0` — hides apps
  that require a newer App Center, while any value > 0 returns the full
  catalog. The client defaults to the captured web UI value
  `client.DefaultClientVersion` (`78291`); `client.WithClientVersion`
  overrides it. With the old default the catalog was two Docker apps short
  (38 vs 40).
- `install` is an enum, not a boolean (verified against the live NAS
  during issue #19 validation): 0 = not installed, 1 = installed, 2 =
  installed with a newer published version available. Only 0 is not
  installed; `App.UpdateAvailable()` identifies the update state. The
  `status.is_installed` boolean is the reliable check on the status
  endpoint.
- Start and stop answer success before the service state flips (verified
  live): `apps.Status` can still report the previous `is_running` right
  after `ctl` returns. Poll `Status` until it matches; the integration test
  does (20s bound).
- `install` runs `preCheckInstall` first and surfaces a pre-check failure
  (`code != 0`) as an error before submitting the install.
- Uninstall removes user data (`clean: true`); the integration tests
  install and uninstall TextEdit (`com.ugreen.editor`), a small, safe app,
  and register cleanup up front so an interrupted run cannot leave it
  installed.
- The app workflow completed types (11/12/13) are captured from UGOS Pro
  1.17.0.0095; the workflow entry lingers briefly after completion and then
  disappears.
- Error **7026** ("App installation in progress") was captured while
  probing a still-finishing install; it is mapped to
  `client.CodeAppWorkflowRunning` for error decoration.
