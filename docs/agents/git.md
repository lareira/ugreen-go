# Git workflow

How agents should handle git operations in this repo.

## Permission gate

**Never run git commands without explicit permission.** Before any `git` operation (commit, push, branch, merge, rebase, etc.), ask the user for explicit approval and state exactly what you intend to run.

## Pull requests only

All changes land via **pull requests** — never push directly to the default branch.

Every PR must reference the issue(s) it relates to in its description:

- `closes #123` — the PR resolves the issue (use when the issue is fully addressed).
- `related to #123` — the PR is connected to the issue but doesn't resolve it (use for partial work, research, or follow-ups).

## PR titles

PR titles follow the same conventional-commit format as commit messages:

```
<type>(<scope>): <description>
```

- The title summarizes the overall change, not necessarily the first commit's message.
- Do not put the issue number in the title — reference the issue in the PR description (`closes #123` / `related to #123`).
- Examples:

  - `feat(shares): add SMB share creation`
  - `fix(network): correct static IP validation`
  - `docs: update API reference`
  - `chore: bump dependencies`

## Branch naming

Use git flow naming convention, with a scope when applicable:

```
<type>/<scope>/<ISSUE_NUMBER>-<DESCRIPTION>
```

Examples:

- `feat/shares/42-add-smb-share`
- `fix/network/17-fix-static-ip`
- `docs/7-update-readme`
- `chore/3-bump-dependencies`

Types follow conventional commits: `feat`, `fix`, `docs`, `chore`, `refactor`, `test`, `perf`, `build`, `ci`, `revert`.

## Commit messages

Use conventional commits, with a scope when applicable:

```
<type>(<scope>): <description>
```

Examples:

- `feat(shares): add SMB share creation`
- `fix(network): correct static IP validation`
- `docs: update API reference`
- `chore: bump dependencies`

Rules:

- `<type>` follows conventional commits (see list above).
- `<scope>` is optional; use it when the change is confined to one domain (e.g. `shares`, `network`, `system`). See [Scopes](#scopes) for the closed list.
- `<description>` is imperative, lowercase, and concise.
- Reference the issue in the PR description, not necessarily in the commit body.

## Scopes

Use the closed list below — do not invent new scopes. If you think a scope is missing, raise it in the issue or PR discussion before using it.

### Domain scopes

One per domain package; use when the change is confined to a single domain:

`apps`, `downloads`, `files`, `groups`, `iscsi`, `logs`, `network`, `photos`, `recyclebin`, `shares`, `snapshots`, `syncbackup`, `system`, `theater`, `users`, `volumes`

### Cross-cutting scopes

Use when the change touches shared code or spans multiple domains:

`client`, `models`, `validate`, `cli`, `mcp`, `docs`, `ci`, `tools`

### No scope

If no scope fits, omit it: `feat: ...`, `chore: ...`.
