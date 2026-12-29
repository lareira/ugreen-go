# Releasing

Releases are automated from conventional commits. On every push to `main`,
[release-please](https://github.com/googleapis/release-please) maintains a
release PR with the next version and the changelog. Merging that PR creates
the tag and GitHub Release; the same workflow run then:

- builds `ugreen` and `ugreen-mcp` for linux/macOS/Windows (amd64/arm64)
  with GoReleaser and attaches the archives and `checksums.txt` to the
  release, and
- publishes `ghcr.io/lareira/ugreen-mcp:<version>`, `<major.minor>`, and
  `latest` (linux/amd64 and linux/arm64).

The workflow is `.github/workflows/release.yml`; the configs are
`release-please-config.json`, `.release-please-manifest.json`, and
`.goreleaser.yaml`.

## One-time setup

- **Actions may create pull requests:** Settings → Actions → General →
  “Allow GitHub Actions to create and approve pull requests”. Without this,
  release-please cannot open its PR.
- **Release-PR CI:** the release PR is created with `GITHUB_TOKEN`, so its
  workflow runs are suppressed by GitHub. Close and reopen the PR to trigger
  CI, or pass a fine-grained PAT (Contents + Pull requests: write) as
  `RELEASE_PLEASE_TOKEN` and use it for the release-please step instead.
- **Image visibility:** the GHCR package is private by default. Make the
  package public if external MCP users should `docker pull` it without a
  registry login; the repository itself can stay private.

## Flow

1. Land changes on `main` with conventional commits (`feat`, `fix`, `docs`,
   `chore`, …).
2. Merge the release PR (`chore(main): release x.y.z`). Reopen it first if
   you want CI checks.
3. That merge is the release: the tag, binaries, and image are produced in
   one workflow run.
4. Verify: the tag exists, the release lists both archives and the checksum
   file, and `docker pull ghcr.io/lareira/ugreen-mcp:<version>` works.
5. Point `compose.yaml` at the new version tag when deploying.

## Versioning

The SDK (`client.Version`) and the MCP server (`serverVersion`) share one
release version because they ship from one module and tag. Release-please
updates both annotated constants (`x-release-please-version`) through the
`extra-files` entries in `release-please-config.json`.

The milestone scheme from issue #41 is applied with
`bump-minor-pre-major: true`:

- During 0.x, breaking changes bump the minor version and never jump to
  1.0.0 automatically.
- At v1 completion, merge a release PR with `Release-As: 1.0.0`.
- During 1.x, breaking changes must not land.
- At v2 completion, merge a release PR with `Release-As: 2.0.0`.

The first release with this workflow is expected to be `0.2.0`: the manifest
starts at `0.1.0` and the landed `feat` commits bump the minor.

## Manual fallback

If release-please is unavailable, the equivalent manual release is:

```sh
# bump client.Version and serverVersion, update the changelog, commit, merge
git tag -a vX.Y.Z -m "vX.Y.Z"
git push origin vX.Y.Z
goreleaser release --clean        # needs GITHUB_TOKEN
docker buildx build --push --platform linux/amd64,linux/arm64 \
  -t ghcr.io/lareira/ugreen-mcp:X.Y.Z .
```

The automatic workflow only publishes releases it created from `main`;
pushing a tag by hand does not trigger it.
