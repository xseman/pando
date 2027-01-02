# Releasing

## Pipeline

```text
feat:/fix: commits on master
        │ release-please (.github/workflows/release.yml)
        ▼
release PR ──merge──▶ tag vX.Y.Z, CHANGELOG.md, draft GitHub release
                              │ artifacts job: upload, then publish
                              ▼
          pando-{linux,darwin}-{amd64,arm64}, pando-android.apk, install.sh,
          CHECKSUMS.txt (sha256sum pando-*)
                              │
              ┌───────────────┴────────────────┐
              ▼                                ▼
   install.sh: download, verify,      daemon (internal/update): download,
   mv into ~/.local/bin               verify, os.Rename over the binary
```

| File                             | Role                                                             |
| -------------------------------- | ---------------------------------------------------------------- |
| `.github/.release-config.json`   | one package, `release-type: go`, draft releases, the sections    |
| `.github/.release-manifest.json` | the last released version; release-please writes it              |
| `.github/workflows/release.yml`  | release-please, then the cross-compiled artifacts                |
| `install.sh`                     | what `curl … \| sh` runs                                         |

- `initial-version: 0.1.0` pins the first release; release-please would
  otherwise start at `1.0.0`.
- The workflow needs a `RELEASE_PLEASE_TOKEN` secret (PAT with `contents` and
  `pull-requests` write), because pull requests opened with `GITHUB_TOKEN` start
  no CI.
- The secrets `ANDROID_KEYSTORE` (base64) and `ANDROID_KEYSTORE_PASSWORD` sign
  the app. A lost key cannot be replaced: every phone would have to uninstall the
  app before the next version. Keep a copy outside GitHub, which shows no secret
  again.
- `CGO_ENABLED=0` lets one runner cross-compile every target.
- `-X …/internal/update.Version` links the version in.
- A `dev` build skips the daily check. `pando update` still installs the latest
  release over it: the way back after `make install`.
- A published release is immutable: GitHub refuses a changed asset or a moved
  tag, and signs what was published. `gh release verify vX.Y.Z` checks it.
- `workflow_dispatch` with a tag rebuilds the artifacts of a release that is
  still a draft, when the job after release-please failed.
- The workflows pin actions to commits, because release-please's gets the token
  above. Dependabot moves the pins once a month.

## Asset names are API

Renaming an asset breaks every installed pando: add platforms, never rename.

Assets are `pando-$GOOS-$GOARCH`, no archive, plus `CHECKSUMS.txt`. `install.sh`
and `update.Asset` derive the name from the running platform and refuse anything
`CHECKSUMS.txt` does not cover.

## install.sh

- `PANDO_VERSION` pins a release (default latest), `PANDO_INSTALL_DIR` the
  target (default `~/.local/bin`).
- The latest tag comes from the `/releases/latest` redirect: no API token, no
  rate limit.
- It verifies with `sha256sum`, `shasum` or `openssl`; with none it refuses.

## Self-update

```text
update.check   ─▶ GitHub API ─▶ tag, asset URL, sha256 ─▶ "available"
update.install ─▶ download ─▶ verify ─▶ os.Rename ─▶ "ready"
                     └─ update events (done/total) ─▶ status row, pando update
```

- The daemon owns it: one download serves every TUI and `pando update`.
- `WatchUpdates` checks at startup and every 24 h while `update_check` is on.
- The download lands next to the binary and is renamed over it. The kernel
  refuses writes to a running executable (ETXTBSY), and a rename is atomic for
  anyone starting pando meanwhile.
- The running process keeps its old inode, so the last step is always "restart
  to update".
- The next TUI then finds a daemon from the older build. It restarts it silently
  when no session runs, else asks (`staleModal`).
- Tests swap `update.Path` and `update.API`; none reaches GitHub.
