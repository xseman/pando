# Testing

How pando is tested, checked by hand in tmux, and how the demo GIFs are
recorded.

```sh
make test                              # go vet + go test -race ./... (CI)
make lint                              # golangci-lint (CI), the Windows build too
go test -short ./...                   # skip the PTY end-to-end test
go test ./internal/ui -run TestName    # one test
```

## Layers

```text
 cheap ────────────────────────────────────────────────────────▶ whole binary
 ┌──────────────┐ ┌───────────┐ ┌──────────────┐ ┌────────────┐ ┌───────────┐
 │ unit + model │ │ fuzz      │ │ daemon over  │ │ git on a   │ │ PTY e2e   │
 │ testModel,   │ │ byte      │ │ a real unix  │ │ temp repo, │ │ TestE2E,  │
 │ press, click │ │ parsers   │ │ socket       │ │            │ │ main_test │
 └──────────────┘ └───────────┘ └──────────────┘ └────────────┘ └───────────┘
```

| Layer             | Where                   | Catches                                     |
| ----------------- | ----------------------- | ------------------------------------------- |
| unit + model      | `internal/{git,lsp,ui}` | parsing, geometry, rendering, LSP framing   |
| daemon            | `internal/daemon`       | protocol, settings, config reload, sessions |
| git               | `internal/{git,ui}`     | real git commands                           |
| PTY               | `main_test.go`          | autostart, keys, mouse, redraw              |

`TestE2E` re-execs the test binary as `pando` (`PANDO_TEST_MAIN=1`) in a PTY,
renders it with cvt and asserts on the screen.

`*_windows_test.go` run only on Windows, in CI's `windows` job:
`go test -race -run 'Windows|LockFile' . ./internal/daemon ./internal/git` covers
ConPTY output, exit codes, input, resize, kill, the lock and the daemon over
its socket. Elsewhere `make lint` only type-checks the Windows build.

## UI tests

```go
m := testModel(t)             // 100x20, a temp workspace
press(m, "2", "down")
click(m, x, y, tea.MouseLeft)
out := checkWidths(t, m)      // every line exactly m.w wide
```

Assert on stripped text, or on SGR parameters (`bgParams(pal.selBg)`) when
color is the point.

## Helpers

| Helper                         | Does                                        |
| ------------------------------ | ------------------------------------------- |
| `mustWrite(t, path, content)`  | writes a file and its parent directories    |
| `mustRead(t, path) string`     | reads a file back                           |
| `mustGit(t, root, args…)`      | runs one git command in root                |
| `touch(t, path)`               | dates a file an hour ahead (foreign edit)   |
| `fire(m, cmd)`                 | runs a `tea.Cmd`, feeds its message back    |
| `start(t)` (daemon)            | scratch dirs; returns a boot func           |
| `call(t, method, params, out)` | one request to the test daemon              |
| `waitFor(t, what, cond)`       | polls cond until it holds                   |
| `repo(t)` (git)                | an empty repository with an identity        |

- They fail with `t.Fatalf("<op> %s: %v", what, err)`, naming the step.
- Define one only where it is used; an unused helper fails `make lint`.
- `t.Fatal` is illegal off the test goroutine: `TestConcurrentState` reports
  with `t.Errorf`.

## Fuzzing

| Package           | Fuzzed                                                                |
| ----------------- | --------------------------------------------------------------------- |
| `internal/git`    | `parseStatus`, `pickLines`, `splitPatches`, the merge message,        |
|                   | `failedHook`; against real git: `ApplyLines`, file names              |
| `internal/lsp`    | `parseSignature`, `splice`, UTF-16 columns                            |
| `internal/proto`  | `ParseKey`, `SplitHost`                                               |
| `internal/daemon` | transcript titles, `parseClaudeUsage`, `parseCodexLimits`,            |
|                   | `parseAgyQuota`, `parseAgyModels`, `parseCopilotQuota`,               |
|                   | `kittyFilter`, `snakeName`, `sshHosts`, `scanSchedules`,              |
|                   | `claudeResets`                                                        |
| `internal/ui`     | `ecGlob`, `detectIndent`, `splitLoc`, terminal links, `binaryCard`,   |
|                   | `refine`, `foldRanges`, `parseUserDirs`, `renderText`, `strWidth`,    |
|                   | `wcSafe`, `headCells`, `cutTail`, `dimLine`, `fuzzyFrom`, `wordRuns`, |
|                   | `editScript`, `toggleComments`, `shellWords`, the Markdown lexer and  |
|                   | blocks, the buffer's edits with undo and redo, `textBox`,             |
|                   | `parseDiff`, `parseConflicts`, search output, `replaceLine`,          |
|                   | `overlayBox`, terminal find, columns past tabs                        |
| `internal/update` | `checksum`                                                            |
| `main`            | `backgroundID`                                                        |

```sh
go test -run xxx -fuzz FuzzParseStatus -fuzztime 30s ./internal/git
```

Each asserts an invariant, e.g. every `parseStatus` path is a substring of
the input. Crashers in `testdata/fuzz/` replay in `go test`: commit them.

## Chaos

`TestChaos` drives the model from a seed, in a real repository with sessions,
accounts and machines, through keys, clicks, drags, resizes, commands, time
passing and answers that come late, twice or for what is gone (ttt's chaos
monkey). After every event no panic, a frame of the window's size, the same
frame drawn again, and the one `freshFrame` draws with every cache dropped.
**A cache of the drawing is dropped in `dropCaches`**, or nothing checks it.

Commands named in `chaosRuns` run, in the test's directory; the rest reach for
a daemon, a program or the desktop, and `answer` makes up what they would say.
The clock is `synctest`'s.

| Variable            | Says                                    |
| ------------------- | --------------------------------------- |
| `PANDO_CHAOS_SEED`  | the first seed                          |
| `PANDO_CHAOS_SEEDS` | how many from there                     |
| `PANDO_CHAOS_STEPS` | events a seed                           |
| `PANDO_CHAOS_ONLY`  | the events to run, by number: a failure |

```sh
PANDO_CHAOS_SEEDS=200 PANDO_CHAOS_STEPS=300 go test ./internal/ui -run TestChaos -timeout 1h
```

A failure is shrunk to the events it takes and logs the line that brings it
back; fix the bug, then pin it with a test of its own, as
`TestOverlayBoxWideRunes` does.

## Language servers in tests

`fakeLSP` (`lspfake_test.go`) is the test binary as a language server, with
`PANDO_FAKE_LSP` set: `serverModel` points `[lsp]` at `os.Args[0]`. It
answers hover, signature help inside `A(` and formatting; `deliver` hands
Update the answers among a command's messages.

## Benchmarks

Bubble Tea calls `View` after every `Update`, on the event loop: its cost
times the message rate (mouse motion with `MouseModeAllMotion`, held to
`motionGap`; a busy session's screens at up to 60/s) is what is left for
keys. Tests set `motionGap` to 0, so every motion draws. The daemon's cost
is per session: its scrollback, and every byte of output through cvt.

| Benchmark                  | Measures                                                       |
| -------------------------- | -------------------------------------------------------------- |
| `BenchmarkViewSession`     | a frame with a busy session over the editor, 220x55            |
| `BenchmarkViewFile`        | the same with `app.go` open, highlighted                       |
| `BenchmarkStreaming`       | a busy session's turn: its screen event, then its screen       |
| `BenchmarkTypeLargeFile`   | a letter typed and deleted in a 4900-line file                 |
| `BenchmarkTypeMarkdown`    | the same in a Markdown file beside its rendering               |
| `BenchmarkViewLongLine`    | a minified bundle's long lines, scrolled into                  |
| `BenchmarkHoverSession`    | the link lookup each mouse motion over a session               |
| `BenchmarkHoverMachines`   | a mouse motion down Machines, Sessions beside it               |
| `BenchmarkViewAllChanges`  | a frame of 400 files' changes                                  |
| `BenchmarkDragTab`         | a frame of a tab dragged over its group, the drop box          |
| `BenchmarkDragFile`        | a frame of a file dragged from Files                           |
| `BenchmarkScreenScrolled`  | `session.screen` scrolled into a full scrollback               |
| `BenchmarkOutput`          | 100 lines of output through cvt into the scrollback            |
| `BenchmarkQuickOpen*`      | `ctrl+p` over 20 000 files: open, type, browse, Text, the heap |
| `BenchmarkPaletteType*`    | typing in the commands, back and forth and a name on           |
| `BenchmarkFuzzySeparators` | fuzzy match of 20 000 paths, with and without a separator      |
| `BenchmarkModalStreaming`  | a busy session under quick open, the frame dimmed anew         |
| `BenchmarkDialogOpen`      | a question opened over the screen                              |

| Command                      | Does                                                           |
| ---------------------------- | -------------------------------------------------------------- |
| `make bench`                 | all of them, 6 runs each (`BENCH=View` narrows)                |
| `make bench-cmp`             | the working tree against `BASE` (`HEAD`), with benchstat       |
| `make profile PROF=ViewFile` | CPU and allocation profiles into `prof/`, and how to open them |

Time is compared, not gated: it moves with the machine. What does not move
is gated in `go test`, so CI catches a regression:

- `TestAllocBudgets`: allocations per `View`, hover, streaming turn, a
  dragged tab's frame, keystroke in a large file, in the palette and in
  quick open, and a session streaming under it, the same on every
  machine for a Go version; a budget sits ~15% over the count. `-race`
  drops `sync.Pool` items at random, so it skips there and `make test`
  runs it once more without.
- `TestScrollbackMemory`: the heap a full scrollback takes, on the main and
  the alternate screen.

A change that beats a budget lowers it in the same commit; one that has to
raise it says why. In `go tool pprof -http=:`, View > Flame Graph; for
allocations add `-sample_index=alloc_space`, for what a heap holds
`inuse_space`.

## Interactive checks

```sh
tmux new-session -d -s gv -x 150 -y 40 "env -u NO_COLOR \
	PANDO_RUNTIME_DIR=/tmp/gvt/run PANDO_CONFIG_DIR=/tmp/gvt/cfg \
	PANDO_DATA_DIR=/tmp/gvt/data pando"
tmux send-keys -t gv -l $'\e[<0;10;5M\e[<0;10;5m'   # click col 10, row 5
tmux capture-pane -p -t gv                          # -e keeps colors
```

- Socket paths cap at ~104 bytes: keep `PANDO_RUNTIME_DIR` short.
- Click first, then send keys: focus decides where they go.
- `capture-pane -e` maps truecolor to 256 colors.
- Nerd Font glyphs print blank: check codepoints.
- The dev machine signs tags: `git -c tag.gpgSign=false tag`.
- `pando stop` before removing a runtime directory. In a test use
  `t.TempDir()`: `defer os.RemoveAll` runs before `t.Cleanup`, removes the
  socket, and the shutdown call never reaches the daemon.
- On macOS run the tests with `TMPDIR=/private/tmp`, as CI does: the default
  temp dir sits behind the `/var` symlink, which git resolves and the tests'
  paths do not, and its socket paths run past 104 bytes. Tests of what
  pando reads in `/proc` skip there (`needProc`).

## Demo recordings

Each GIF in `docs/demo` is its `*.tape` run by
[VHS](https://github.com/charmbracelet/vhs) v2 (`go install
charm.land/vhs/v2@latest`). Also needs `ffmpeg`, `jq`, `gopls`, `claude`.

```text
make demo ─▶ make install          overwrites $(PREFIX)/bin/pando
   └─ every tape at once           with bwrap (Linux); without it, one at a time
        own /tmp, bound from /tmp/pando-rec/<tape>: each has the
        /tmp/pando-demo claude trusts and the GIF shows, and /tmp/pando-state
   after each tape: pando stop
```

- `make demo-lsp` records one tape.
- On a busy machine vhs drops frames and a GIF comes out short: `make demo
  JOBS=3`.
- Private build: `env PATH=$P/bin:$PATH make demo PREFIX=$P`, with `$P`
  outside `/tmp`: a tape does not see the real one.
- What a tape does hidden is typed at `TypingSpeed 0ms` (`setup.tape`), so it
  waits on the screen (`Wait+Screen`), never on how long a line took to type;
  the tape sets its speed again before `Show`.

| File            | Role                                                        |
| --------------- | ----------------------------------------------------------- |
| `settings.tape` | 101×29 cells, VS Code 2026 Dark, `bg.png` (made by `make`)  |
| `setup.tape`    | hidden start: clean env, fresh repo, `source cfg.sh`        |
| `cfg.sh`        | `cfg <panel width> [preset…] [key=command…]`; `mode=dark`   |
| `usage/`        | made-up plan limits for `usage.tape`: proxy, fake codex     |

Tape rules:

- `Set Theme` and `mode` paint terminal and pando: change both together.
- `hero.tape` writes `hero.png` with `Screenshot`, then `Sleep`: vhs grabs the
  next frame, which already shows the next key, and only a shown one.
- Agents start from the CLI (`session new`, `session wait --until`), hidden;
  `Hide`/`Show` cuts the awaited turn.
- vhs cannot send `F12`, `ctrl+.`, `ctrl+s`, `ctrl+\`, `ctrl+space`, `alt+shift`,
  `alt+s` (its parser reads the `s` as seconds): bind to a ctrl letter
  (`cfg 26 ctrl+k=editor.saveFile`).
- Tapes leave TUIs, daemons and claude jobs behind: stop those whose
  environment has `PANDO_RUNTIME_DIR=/tmp/pando-state/run`, then delete
  `/tmp/pando-rec`, which holds a copy of claude's login.
- Inside a session only pando's own chords work (T in [09-keys.md](09-keys.md),
  such as `alt+g`); a ctrl letter a tape binds goes to the agent.
- `cfg … claude-ask` for a permission prompt.
- Wait on pando's menu button (`/≡/`) before a tape's first key, CLI output or
  claude's answer after it, never the welcome screen or a fixed sleep.
  `Wait+Screen` matches the whole screen: `^` is its start.
- A session starts 120 cells wide and claude does not rewrap what it wrote:
  send the prompt once the session stands in its group.
- Page (`PageDown`); line scrolling costs a frame per line.
