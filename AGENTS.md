## Agent skills

### Issue tracker

Issues and specs live in GitHub Issues via the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Uses the default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, and `wontfix`. See `docs/agents/triage-labels.md`.

### Git workflow

Never run git commands without explicit permission. All changes land via pull requests referencing their issue (`closes #123` / `related to #123`). Branches use git flow naming with scope (`feat/<scope>/<ISSUE_NUMBER>-<DESCRIPTION>`); commits and PR titles use conventional commits (`feat(<scope>): description`) with a closed scope list. See `docs/agents/git.md`.

### Domain docs

Uses a single-context layout. See `docs/agents/domain.md`.
