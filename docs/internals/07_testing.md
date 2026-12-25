# Testing

```sh
make test                              # go vet + go test -race ./... (CI)
make lint                              # golangci-lint (CI), the Windows build too
go test -short ./...                   # skip the PTY end-to-end test
go test ./internal/ui -run TestName    # one test
```

## Layers

From cheap to the whole binary:

| Layer        | Where                        | How                                          | Catches                                     |
| ------------ | ---------------------------- | -------------------------------------------- | ------------------------------------------- |
| unit + model | `internal/{git,lsp,ui}`      | `testModel`, `press`, `click`, no terminal   | parsing, geometry, rendering, LSP framing   |
| fuzz         | next to each byte parser     | random bytes against an invariant            | panics, broken invariants                   |
| daemon       | `internal/daemon`            | a real unix socket                           | protocol, settings, config reload, sessions |
| git          | `internal/{git,ui}`          | a temp repository                            | real git commands                           |
| PTY          | `main_test.go`               | `TestE2E`: the test binary run as `pando`    | autostart, keys, mouse, redraw              |

`*_windows_test.go` run only in CI's `windows` job: ConPTY, the lock and the
daemon over its socket. Elsewhere `make lint` only type-checks the Windows
build.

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

- Setup goes through the `must…` helpers (`mustWrite`, `mustGit`), which fail the test
  naming the step. `touch` dates a file an hour ahead, as a foreign edit.
- In `internal/ui`, `fire` runs a `tea.Cmd` and feeds its message back.
- In `internal/daemon`, `start` makes scratch dirs and returns a boot func,
  `call` sends one request, `waitFor` polls until a condition holds.
- In `internal/git`, `repo` is an empty repository with an identity.
- Define one only where it is used; an unused helper fails `make lint`.
- `t.Fatal` is illegal off the test goroutine: use `t.Errorf` there.

## Fuzzing

```sh
grep -rn "^func Fuzz" --include=*_test.go .    # what is fuzzed
go test -run xxx -fuzz FuzzParseStatus -fuzztime 30s ./internal/git
```

Each asserts an invariant, e.g. every `parseStatus` path is a substring of
the input. Crashers in `testdata/fuzz/` replay in `go test`: commit them.

## Chaos

`TestChaos` drives the model from a seed, in a real repository with sessions,
accounts and machines: keys, mouse, resizes, commands, time passing, and answers
that come late, twice or for what is gone. After every event nothing may panic,
the frame has the window's size, and it is the one `freshFrame` draws with every
cache dropped. **A new cache of drawing goes into `dropCaches`**, or nothing
checks it.

Commands named in `chaosRuns` run in the test's directory. The rest would reach a
daemon, a program or the desktop, and `answer` makes up what they say. The clock
is `synctest`'s.

| Variable            | Says                                              |
| ------------------- | ------------------------------------------------- |
| `PANDO_CHAOS_SEED`  | the first seed                                    |
| `PANDO_CHAOS_SEEDS` | how many from there                               |
| `PANDO_CHAOS_STEPS` | events a seed                                     |
| `PANDO_CHAOS_ONLY`  | the events to run, by number, as a failure prints |

```sh
PANDO_CHAOS_SEEDS=200 PANDO_CHAOS_STEPS=300 go test ./internal/ui -run TestChaos -timeout 1h
```

A failure is shrunk to the events it takes and logs the line that brings it
back. Fix the bug, then pin it with a test of its own, as
`TestOverlayBoxWideRunes` does.

## Language servers in tests

`fakeLSP` (`lspfake_test.go`) is the test binary as a language server.
`serverModel` opens an editor on it; `deliver` hands Update its answers.

## Benchmarks

- **UI:** Bubble Tea calls `View` after every `Update`, on the event loop, so
  its cost times the message rate is time that keys do not get. The rate is mouse
  motion, held to `motionGap` (0 in tests, so every motion draws), and a busy
  session's screens, up to 60/s.
- **Daemon:** the cost is per session: its scrollback, and every byte of output
  through cvt.

They cover frames, streaming, typing, hovering, dragging, the palette and quick
open in `internal/ui`, scrollback and output in `internal/daemon`:

```sh
grep -rn -B4 "^func Benchmark" --include=*_test.go internal
```

| Command                      | Does                                                           |
| ---------------------------- | -------------------------------------------------------------- |
| `make bench`                 | all of them, 6 runs each (`BENCH=View` narrows)                |
| `make bench-cmp`             | the working tree against `BASE` (`HEAD`), with benchstat       |
| `make profile PROF=ViewFile` | CPU and allocation profiles into `prof/`, and how to open them |

Time moves with the machine, so it is compared, not gated. What does not move is
gated in `go test`, for CI to catch a regression:

- `TestAllocBudgets`: allocations per frame, hover, streaming turn, drag and
  keystroke, the same on every machine for a Go version. A budget sits ~15% over
  the count. It skips under `-race`, which drops `sync.Pool` items at random, so
  `make test` runs it once more without.
- `TestScrollbackMemory`: the heap a full scrollback takes, on the main and the
  alternate screen.

A change that beats a budget lowers it in the same commit; one that has to raise
it says why.

`make profile` takes `PROF_PKG=./internal/daemon` for the daemon's benchmarks.
In `go tool pprof -http=:` open View > Flame Graph; `-sample_index=alloc_space`
shows allocations, `inuse_space` what a heap holds.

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
- `pando stop` before removing a runtime directory.
- In a test the runtime directory is a `t.TempDir()`. A `defer os.RemoveAll`
  runs before `t.Cleanup` and removes the socket, so the shutdown call never
  reaches the daemon.
- On macOS run the tests with `TMPDIR=/private/tmp`, as CI does. The default
  sits behind the `/var` symlink, which git resolves and the tests' paths do
  not, and its socket paths run past 104 bytes. Tests of `/proc` skip there
  (`needProc`).
