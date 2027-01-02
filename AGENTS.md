# pando

Terminal workspace for AI agent sessions: one Go daemon owns PTY sessions in
git worktrees, the TUI and CLI are clients over a unix socket. Read `README.md`
for what it does; read a doc below only when the task touches that area.

## Commands

```sh
make build              # go build -o pando .
make test               # go vet + go test -race ./... + TestAllocBudgets without -race
make lint               # golangci-lint, config in .golangci.yml — must be clean
make vuln               # govulncheck: known vulnerabilities the code reaches
make fmt                # gofumpt -w .
make android-lint       # the app's Kotlin: ktlint with android/rules, then Android's own lint
make android-fmt        # ktlint --format
go test -short ./...    # skip the PTY end-to-end test (main_test.go)
go test ./internal/ui -run TestName
make bench-cmp          # benchmarks: working tree vs HEAD, through benchstat
make profile PROF=ViewFile   # CPU + alloc profiles in prof/, flame graphs via pprof
make demo               # re-record docs/demo/*.gif with vhs v2 (needs claude, gopls)
```

`make test`, `make lint` and `make vuln` are what CI runs
(`.github/workflows/ci.yml`), `make test` on macOS too. For the app it runs
`make android-lint android`.

Go 1.26, stdlib + charm (bubbletea v2, lipgloss v2, cvt), goldmark, chroma,
BurntSushi/toml, creack/pty (ConPTY through x/sys on Windows), gopsutil (a
machine's load). No cgo, no libgit2: git is shelled out.

## Layout

| Path              | Contents                                                  |
| ----------------- | --------------------------------------------------------- |
| `main.go`         | the CLI: every command `pando help` lists                 |
| `claude.go`       | `pando claude`: claude as a background session            |
| `internal/proto`  | wire types, client calls, socket paths, daemon autostart  |
| `internal/daemon` | state, config.toml, sessions, PTY, event fan-out          |
| `internal/git`    | every `git -C root …` call, parsed once                   |
| `internal/lsp`    | language server client                                    |
| `internal/update` | release check, verified download, self-update             |
| `internal/font`   | Nerd Font detection, pando's own icons font               |
| `internal/ui`     | Bubble Tea model (`app.go`), views, preview/editor, theme |
| `skills/pando`    | `SKILL.md`, the agent guide `pando skill` prints          |
| `android`         | the Android app, Kotlin and Compose: `make android`       |

## Docs (read on demand)

| When working on…                                                    | Read                                    |
| ------------------------------------------------------------------- | --------------------------------------- |
| what a word means here: workspace, harness, preset, page            | `docs/internals/00_glossary.md`         |
| daemon, socket protocol, sessions, resume                           | `docs/internals/01_architecture.md`     |
| panels, editor groups, rows, mouse hit-testing, boxes, drag         | `docs/internals/02_ui-layout.md`        |
| Sessions, Files, Changes, Search, quick open, Usage, commands       | `docs/internals/03_views.md`            |
| diffs, editor, Markdown, LSP, suggestions, staging lines, revisions | `docs/internals/04_preview.md`          |
| anything calling git                                                | `docs/internals/05_git.md`              |
| how config.toml and state.json are saved, adding a setting, drafts  | `docs/internals/06_config-and-state.md` |
| writing tests, benchmarks, tmux checks, gotchas                     | `docs/internals/07_testing.md`          |
| GIFs, tapes                                                         | `docs/operations/00_demo-recordings.md` |
| releases, install script, self-update                               | `docs/operations/01_release.md`         |
| driving pando from an agent, session lifecycle over the CLI         | `skills/pando/SKILL.md`                 |
| the Android app, how it reaches the daemon                          | `docs/user/android.md`                  |
| every setting, config tables, colors                                | `docs/user/settings.md`                 |
| every key, per view and in a file                                   | `docs/user/keybindings.md`              |
| what a user sees and does, a page per feature                       | `docs/user/README.md`                   |

## Conventions

**Shape**

- Views share one shape: build rows → render into a windowed list → handle keys
  and mouse. Follow the existing view in `internal/ui` before inventing.
- UI never blocks: long work runs in `tea.Cmd`s, results come back as messages.
- The Android app is MVVM. A folder in `screens` has a screen's composables, its
  ViewModel and what only they use, `components` and `theme` what screens share,
  `data` all that speaks to the daemon. A screen's outermost composable takes the
  ViewModel, those under it state and lambdas.

**API**

- It is the orchestration surface, not a mirror of the TUI: sessions,
  workspaces, projects and settings belong in it, and a change to one adds the
  proto type first. Files, Changes, Search, diffs and the editor stay TUI-only,
  since a script has git and the filesystem. A method whose only caller would
  be the TUI does not go in.
- A script drives a session as much as a human does: anything that makes a
  caller poll is a missing method. `session.wait` blocks on a status or a screen
  match; keep it that way rather than add a status endpoint to poll.
- `skills/pando/SKILL.md` is the contract an agent reads before its first call.
  A change to the session API updates it, and `pando help` keeps pointing at
  it. Keep it behavioural (states, waits, safety), not a flag dump.
- Config changes go through the daemon, so `config.toml` keeps its comments and
  every attached TUI gets the `state` event.
- The Android app reads the wire JSON by field name, from daemons older and newer
  than itself: a field it uses (`grep -rn '"field"' android/src`) keeps its name.
- The list of the Android app is Sessions of the TUI: a change to the tree or to a
  state's mark, word or tint in `internal/ui` goes into `android` too
  (`SessionTree.kt`, `Session.kt`, `PandoColors.kt`).

**Harnesses**

- What reads an agent's own data (usage limits, profiles, model, transcripts)
  has one row per harness in its table (`usageSources`, `configMarks`,
  `subagentReaders`, `conversations` in `internal/daemon`), so adding a harness
  is a new row. The row finds the data through the harness's own config variable
  and account file, never through one machine's directory layout.
- A harness left out for later gets a `// ponytail:` note, one that has no such
  data a plain comment. Say which harnesses a change covers.

**Tests**

- Drive the model directly (`testModel`, `press`, `click`, `checkWidths`), no
  terminal. Daemon tests use a real socket, git tests a temp repository.
- Set up through the shared `mustWrite`/`mustRead`/`mustGit` helpers, so a
  failed step fails where it happened (`docs/internals/07_testing.md`).
- A parser that takes bytes and does no I/O gets a fuzz target with a real
  invariant, not just "did not panic"; keep the `testdata/fuzz` crashers.

**Docs and comments**

- `docs/user/` is what a user does and sets, `docs/internals/` how it works and
  why, `docs/operations/` the maintainer's runbooks. A new page is listed in
  `docs/README.md`, a user page in `docs/user/README.md` too.
- A change in behaviour updates the page that owns it. Keep docs terse: one fact
  lives in one page, tables over prose; what a doc comment already says, the page
  only points to by name.
- Doc comments start with the identifier and end with a period. Exported API
  gets one; so does anything whose behaviour the name does not give away.
- `// ponytail:` marks a deliberate shortcut left for later. They are harvested
  as a debt ledger, so keep them true: a stale one is worse than none.

**Pull requests**

- The description follows `.github/pull_request_template.md`. A change to what is
  on screen, a label, a color or an icon included, shows it in Screenshots, so it
  can be judged at a glance: a picture before and a picture after of the same
  scene, from the base build and from this one, cropped to what changed.
- Take them with vhs (`docs/operations/00_demo-recordings.md`, "Still") on an
  isolated instance, with no private path or name in view, and upload them to
  GitHub, not to the branch. An agent that cannot upload them gives its user the
  files to drop into the description, never a table of words in their place.

**Style**

- `make lint` stays clean, never by silencing a linter: fix the code, or write
  `//nolint:<linter> // <reason>` (`nolintlint` rejects a directive without
  both). A deliberately dropped error reads `_ = f()`, with a short comment when
  the reason is not obvious.
- Format with `make fmt` (gofumpt). Tabs everywhere: Go, Makefile. Markdown
  tables are aligned with spaces.
- Kotlin follows the same patterns: `make android-fmt` formats it and
  `make android-lint` stays clean. `android/rules` holds the patterns ktlint has
  no rule for; one that changes in `.golangci.yml` changes there too.
- Code reads in paragraphs: a step and its check sit together; a blank line
  separates it from the next step, from a `case` longer than two lines and from
  a closing `return`. A block (`if`, `for`, `switch`) cuddles only with the one
  line it uses. `wsl_v5` and `nlreturn` enforce it, `golangci-lint run --fix`
  inserts the lines.

## Gotchas

- Unix socket paths cap at ~104 bytes: tests and manual runs need a short
  `PANDO_RUNTIME_DIR`.
- Running pando by hand, always set `PANDO_RUNTIME_DIR`, `PANDO_CONFIG_DIR` and
  `PANDO_DATA_DIR`, or you talk to the real daemon. `--instance` drops
  `PANDO_RUNTIME_DIR`: isolate through `XDG_RUNTIME_DIR` too.
- `pando stop` before removing a test runtime directory. In a test that
  directory must be a `t.TempDir()`: a `defer os.RemoveAll` runs before every
  `t.Cleanup`, takes the socket away, and the shutdown call silently leaves the
  daemon running.
- Nerd Font glyphs look empty in tool output: check codepoints, not shapes.
- Tests run on a machine that signs tags: `git -c tag.gpgSign=false tag`.
