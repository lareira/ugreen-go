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
  CI, or create a fine-grained PAT (Contents, Pull requests, and Issues: write
  — release-please labels its PRs) and store it as the `RELEASE_PLEASE_TOKEN`
  secret. The release-please step prefers that secret and falls back to
  `GITHUB_TOKEN` when it is absent.
- **Image visibility:** the GHCR package is public, so MCP users can
  `docker pull` it without a registry login. Keep it public: a new package
  version inherits the package's visibility, but a renamed image starts
  private again.

## Flow

1. Land changes on `main` with conventional commits (`feat`, `fix`, `docs`,
   `chore`, …).
2. Merge the release PR (`chore(main): release x.y.z`). Reopen it first if
   you want CI checks.
3. That merge is the release: the tag, binaries, and image are produced in
   one workflow run.
4. Verify: the tag exists, the release lists all six archives (3 OS × 2
   arch) and the checksum file, and
   `docker pull ghcr.io/lareira/ugreen-mcp:<version>` works.
5. To deploy, either pull the released image or build the checkout:
   `docker compose pull && docker compose up -d` uses the explicit version
   tag pinned in `compose.yaml` (bump the pin when the new release is
   verified). `docker compose up -d --build` builds locally from the current
   checkout (useful before the first release).

## Versioning

The SDK (`client.Version`) and the MCP server (`serverVersion`) share one
release version because they ship from one module and tag. Release-please
updates both annotated constants (`x-release-please-version`) through the
`extra-files` entries in `release-please-config.json`, along with the SDK
version in the README table.

The milestone scheme from issue #41 is applied with
`bump-minor-pre-major: true`:

- During 0.x, breaking changes bump the minor version and never jump to
  1.0.0 automatically.
- At v1 completion, land an empty commit through a PR (the repo is
  PR-only) whose body is `Release-As: 1.0.0`, then merge the release PR
  release-please produces.
- During 1.x, breaking changes must not land.
- At v2 completion, repeat with `Release-As: 2.0.0`.

`bump-minor-pre-major` only covers the 0.x range: once at 1.x, a `feat!`
commit would be classified as 2.0.0 automatically. Keeping 1.x free of
breaking changes is therefore a review/commit-convention responsibility, not
something this config enforces.

The first release with this workflow was `0.2.0`; the manifest started at
`0.1.0` and the landed `feat` commits bumped the minor. The next scheduled
one is the v1 `1.0.0` release (see above).

## Manual fallback

If release-please is unavailable, do the release by hand. This reproduces
what the workflow does, but you write the changelog and release notes
yourself (GoReleaser's changelog is disabled).

```sh
# 1. Bump client.Version, serverVersion, the README table, and
#    .release-please-manifest.json; write the changelog; commit and merge
#    through a PR.
# 2. Create the tag and push it.
git tag -a vX.Y.Z -m "vX.Y.Z"
git push origin vX.Y.Z

# 3. Build binaries and upload them to the release. GoReleaser creates the
#    release if it does not exist, with an empty body — fill it in on GitHub.
export GITHUB_TOKEN=...           # contents: write
goreleaser release --clean

# 4. Publish the image with the same tags the workflow uses. Use your GitHub
#    username and a token with packages: write. For linux/arm64 on an amd64
#    host, set up binfmt/QEMU first (the workflow does this with
#    docker/setup-qemu-action), e.g.:
#      docker run --privileged --rm tonistiigi/binfmt --install arm64
export GHCR_TOKEN=...             # packages: write
echo "$GHCR_TOKEN" | docker login ghcr.io -u <github-username> --password-stdin
docker buildx build --push --platform linux/amd64,linux/arm64 \
  -t ghcr.io/lareira/ugreen-mcp:X.Y.Z \
  -t ghcr.io/lareira/ugreen-mcp:X.Y \
  -t ghcr.io/lareira/ugreen-mcp:latest .
```

The automatic workflow only publishes releases it created from `main`;
pushing a tag by hand does not trigger it.
