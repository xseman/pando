# Architecture

How the daemon, its sessions and its clients fit together. The TUI is in
[02_ui-layout.md](02_ui-layout.md).

- [Processes](#processes) · [Protocol](#protocol) · [Sessions](#sessions) ·
  [Status](#status) · [Resume after a restart](#resume-after-a-restart) ·
  [Sleep](#sleep) · [Hosts](#hosts) · [Usage](#usage)

## Processes

One daemon owns all state and every PTY; the TUI and the CLI are clients.
Killing a TUI never kills a session.

```text
 pando (TUI)        pando session …        any script
     │                    │                     │
     └─────── JSON lines over a unix socket ────┘
                          │  <runtime dir>/pando.sock
 ┌────────────────────────┴─────────────────────────────┐
 │ daemon: pando serve      state.json · config.toml    │
 │  500 ms ticker: status, foreground, resume, config   │
 │  session ── PTY ── shell ── claude / codex / …       │
 │     └─ cvt.Emulator: screen; scrollback: 10 000 rows │
 │  broadcast ──▶ every subscribe connection            │
 └──────────────────────────┬───────────────────────────┘
                            │ claude attach JOB, run in a PTY
                            ▼
          Claude Code's daemon: claude --bg jobs, outlive pando
```

- **Runtime dir:** `PANDO_RUNTIME_DIR`, else `$XDG_RUNTIME_DIR/pando`, else
  `/run/user/<uid>/pando` where logind made that directory (Tailscale's ssh
  names none), else `/tmp/pando-<uid>`, refused when it is another user's
  (`proto.MakeDir`). It holds the socket, `daemon.log` and `pando.lock`
  (`flock`, one daemon).
- **State lock:** `state.lock` beside `state.json` (`lockState`) refuses a
  second daemon from another runtime dir.
- **Start:** any client starts the daemon (`proto.EnsureDaemon`). A TUI of
  another build (`ping` returns the build id) restarts it, silently when no
  session runs, otherwise after asking (`staleModal`): a restart kills the PTYs.
- **Detached:** on Unix it runs in a `setsid` session of its own and, under a
  systemd user manager, in a scope of its own (`daemonArgv`): in the terminal's
  scope one OOM kill would end the daemon and every session. On Windows it has a
  hidden console of its own (`daemonAttrs`).
- **Updates:** `WatchUpdates` checks GitHub at start and daily while
  `update_check` is on.
- **An instance** is another daemon (`proto.Instance`, `PANDO_INSTANCE`) with
  its own runtime dir and `state.json`, each in `instances/<name>/`
  (`InstanceDir`, `daemon.StateDir`). `config.toml` and the data dir are shared.
  A leading `--instance` drops an inherited `PANDO_RUNTIME_DIR`, which otherwise
  wins: a session's commands reach their own daemon.

## Protocol

One request per connection, one response line back. `subscribe` keeps the
connection open and streams events instead. [SKILL.md](../../skills/pando/SKILL.md)
is the contract an agent reads before driving the API.

With `keep` in its first request a connection takes more of them (`proto.Conn`).
They go out without waiting for the answers, which come in their order: dialing a
host and waiting for it each cost a trip there. A daemon older than `keep` hangs
up after the first answer, and each call has its own connection again.

With `zlib` in its first request all that comes back on a connection, events too,
is one zlib stream. Most of a screen was on the one before, so it shrinks about
fifty times. The [Android app](../user/android.md) asks for it.

```text
→ {"method":"session.new","params":{"workspace":"/repo","agent":"claude"}}
← {"result":{"id":"a1b2c3","agent":"claude","status":"running",…}}
← {"error":"unknown session \"zz\""}
```

Methods are `<noun>.<verb>`; the full list is the `case`s of `Daemon.dispatch`
(`subscribe` is in `Daemon.handle`): `session.*`, `workspace.*` (worktrees),
`project.*`, `host.*`, `state.*`, `draft.*`, `usage.*`, `update.*`, `fs.*`
(files, for a host's Files and editor), and `ping`, `shutdown`, `focus`.

Whoever can open the socket acts as the user: `session.new` runs any command, so
`fs.*` is held to no workspace either.

`session.new` takes `cmd` in place of the agent's preset, and `env`, `KEY=VALUE`
over the daemon's environment, kept for the session's restarts. Without `env`
the session gets its agent's active profile ([Usage](#usage)); an empty list
asks for the default.

### Events

An event is a notification; the client re-reads what changed. `kinds` in the
params of `subscribe` names the events it wants, without it they all come.

| Event                      | Client calls                                                 |
| -------------------------- | ------------------------------------------------------------ |
| `sessions`                 | `session.list`                                               |
| `screen`                   | `session.screen`; sent on output, at most every 16 ms        |
| `state`                    | `state.get`; sent also when `config.toml` was edited on disk |
| `workspaces`               | `workspace.list`                                             |
| `hosts`                    | `host.list`                                                  |
| `focus`, `update`, `usage` | nothing, they carry their payload                            |

- `draft.set` broadcasts nothing: a `state` event per keystroke burst would make
  every client re-read the state.
- A subscriber that falls 256 events behind is dropped.

### session.wait

This call and a `session.screen` with `after` block; every other method answers
at once.

- **Returns** when the status is in `until` (default `proto.Settled`: `idle`,
  `blocked`, `asleep`, `exited`) or the screen matches `match`. Only `match`
  given drops the default.
- **Fails** when `timeout_ms` passes, or when its session is gone, killed or
  closed by a clean exit. With `exited` in `until` that returns instead.
- **Ends** when its caller hangs up. A client that half-closes after the request
  counts as gone.
- A wait begun asleep follows the woken session.

### session.screen

- **View:** the call counts as one, and clears attention.
- **Scroll:** `scroll` counts back from the bottom. A caller that sends
  `Screen.Pushed` back as `pushed` stays on its text while output scrolls.
- **Size:** `cols` and `rows` resize the session, so the last TUI used wins. A
  TUI gone leaves the session at its size until another sends one. More than
  `maxCols` × `maxRows` is cut to that, in `session.new` too.
- **The TUI** sends a size on a layout change, a switch, a wake, a reconnect, a
  key, a paste and the 30 s tick (`fetchScreen`). A fetch brought by output
  sends none (`ownSize`): two TUIs of different size would take the session from
  each other on every redraw.
- **One at a time:** a TUI has one fetch per terminal in flight (`takeoff`).
- **Ahead:** with `after`, the `Screen.Version` the caller has, the reply waits
  until the session draws or its process ends. The TUI asks so for the next
  screen of a host's session as soon as one lands (`onScreen`), which saves the
  event and the trip to ask. Another request on that connection ends the wait,
  and so does hanging up, as a session out of view must (`Model.lines`): its
  screen would count as a view.

### Kitty graphics

Start at the comments on top of the two `graphics.go`, in `internal/daemon` and
`internal/ui`.

- **In the session:** an app's image commands are taken out of its output before
  the emulator (`kittyFilter`). Placeholder cells stand where the image shows,
  so it scrolls, clips and is overwritten as text is.
- **To the client:** one whose terminal draws kitty images sets `graphics`,
  `cell_width`, `cell_height` and `graphics_from` in `session.screen`. The
  reply's `graphics` is the commands for the images changed since,
  `graphics_next` the next `graphics_from`. Any other client, and
  `session.read`, gets spaces and `[image]` (`kittyBlank`).
- **Ids** in the client's terminal are `high<<24 | low`: low (16 to 255) is the
  cell's 256-color foreground, high (from 2, 1 is the editor's image files) its
  third diacritic (`kittyID`).
- **Size:** each command that shows an image names `p=1`, `c` and `r`. An app's
  new size goes on as an `a=p`, without the image (`kittyResize`).
- **Out of view:** an image that names its cells is kept for the client that
  opens the session later. One that does not needs a client's cell size.
- **Claude** draws images in any terminal with
  `CLAUDE_CODE_FORCE_TERMINAL_IMAGES=1`, which `spawn` sets. A `claude --bg`
  worker has the environment of Claude Code's service instead, so `pando claude`
  passes it in `--settings` (`backgroundFlags`).
- **The app is told** its images are drawn, and its cell size, only while a
  client asked that way within the last minute (`kittyFresh`). The TUI asks
  every 30 s.
- **To the TUI's terminal:** as a temporary file where the terminal reads one
  (not over SSH), ~100 bytes a frame instead of its base64 (`viaFiles`). Files
  never read go after 5 s.
- **In the box a click opens**, a still image is a second placement relative to
  a cell of the box (`zoomAnchor`): the terminal cuts it out and scales it, no
  pixels are sent. `askMore` finds out whether it can.
- **Under tmux** it needs `allow-passthrough on`. Few large passthroughs avoid
  flicker (`passthrough`). One that comes right after a frame too large for tmux
  is lost (`cellRuns`). With `extended-keys on` tmux types a late answer out as
  keys; `typedAnswer` takes them back.
- **Missing:** all but images shown at once, inline or a PNG by its path; the
  ponytail note in the daemon's `graphics.go` has the list.

## Sessions

Each session is a process on a `term` and a `cvt.Emulator`, one mutex each. The
`term` is a `creack/pty` pty (`os_unix.go`), on Windows a pseudo console
(ConPTY, `os_windows.go`).

- **Environment:** `PANDO_SESSION=<id>` and `PANDO_RUNTIME_DIR` are set,
  `NO_COLOR` is dropped. So are `TMUX` and `TMUX_PANE`: under them an app wraps
  its kitty graphics for a tmux it does not run in.
- **Shell:** a shell session tries `shellCandidates` in order; one failing
  within 2 s yields to the next. After a kill it stays gone.
- **Parent:** shells given a `parent` die with that session.
- **Attention:** a bell, OSC 9/777, or, unseen, turning blocked or exited or
  ending a burst of 3 s or more.

### Names

- **Lookup:** by id, by name or by an unambiguous prefix. A name is unique among
  a project's live sessions (`nameTaken`); one that two projects have is an
  error naming both ids.
- **snake_case:** names are written so (`snakeName`). A lookup also matches the
  words a name was given as.
- **Both ways with claude, and only claude:** a name the user gives the
  conversation there (`/rename`) becomes the session's, `_2` when taken; one
  claude made up itself never does (`adoptName`). The session's name goes back
  as `--name` (`nameFlags`).

### Exit and kill

- **Exit 0** closes a session; a failure stays listed with its code.
- **A kill** sends SIGHUP to the process groups of the shell and the foreground
  job, SIGKILL after 2 s.
- **A job left holding the terminal** (`cmd & disown`, `setsid`) is waited for
  2 s more, then left. `pando stop` returns only then, with the lock let go, so
  the next `pando` can start a daemon at once.
- **Windows** has no process groups. A kill closes the console, as closing a
  Windows Terminal tab does, then ends the session's process after 2 s. A
  process on a console of its own (started hidden or detached) outlives that, as
  a detached one outlives a pty.

### Input

- **Queue:** input waits for the program in a queue (`feed`), so one that reads
  nothing blocks neither its session's lock nor the daemon. A `session.input`
  that does not fit is refused whole (`proto.ErrInputFull`).
- **Modified special keys** cvt drops (`ctrl+←`) go through `xtermKey`.
- **ctrl+z** to a session whose own process is in front is followed by a SIGCONT
  (`unsuspend`): an agent that suspends itself (claude) has no shell to run
  `fg`.

### Emulator and scrollback

- **Scrollback** is pando's, not cvt's: 10 000 rendered rows of ~150 B, against
  ~11 KB a row in cvt (`keepBack`, `drain`).
- **By reflection**, as cvt has no setters: `noAltScrollback` drops the
  alternate screen's scrollback, `smallParser` cuts the 4 MiB parser buffer to
  64 KiB, and `repeatWide` lets REP repeat a character outside ASCII, which
  claude draws its rules with. `TestScrollbackMemory`, `TestParserBuffer` and
  `TestRepeatWide` fail when a new cvt breaks them.
- **ultraviolet** comes from a fork (`replace` in `go.mod`, upstream PR open)
  that moves whole lines on a full-width scroll: output costs a sixth of the
  CPU.
- **cvt** is a fork too: it builds the text of a line as the line is written and
  keeps it until the line changes (`RenderLine`, `SetRenderedSink`), so
  `session.screen` and the scrollback render nothing twice.
- **bubbletea, chroma and regexp2** are forks for the TUI's side: a frame is
  compared with the last one by the text of its rows, and an edit is colored
  from the middle of its file (04_preview.md, Text model).
- **A screen's reply** is written and read by `proto/wire.go`, to the bytes
  `encoding/json` gives. What it does not know it leaves to `encoding/json`, so
  old and new daemons and clients mix.

## Status

`Session.Status` is `blocked`, `running`, `idle`, `asleep` or `exited`. The TUI
shows some under another name, the first that fits (`sessionState`,
shell aside):

| The TUI shows | Status                                                                                  |
| ------------- | --------------------------------------------------------------------------------------- |
| limit         | `idle` with `hit_limit`                                                                 |
| watch         | `idle` with `Schedules`, not `flagged`                                                  |
| done          | `idle` with `attention`                                                                 |
| flag          | `idle` or `asleep`, `flagged`                                                           |
| shell         | `running` with `shell`: a shell command under the worker, the screen not saying running |

Each tick, `session.tick` decides:

```text
 process gone? ────────────────────────────────yes─▶ exited
   │ no
 screenState: last 12 non-empty lines and the title
   ├─ blocked: a permission or a question ─────────▶ blocked
   │
 the user scrolled the app's own view (held)? ─yes─▶ as it was
   │ no
 the screen says running (esc to interrupt, ✻ Doing…),
 a shell command under the worker on 2 ticks (shell),
 no output yet, or output of its own in the last 1.5 s? ──yes─▶ running
   │ no
 an input in the last 1.5 s? ──────────────────yes─▶ as it was
   │ no
   └───────────────────────────────────────────────▶ idle
```

- **Output of its own** is not a redraw for a resize, nor the echo of an input
  (`redrawWindow`), nor one that leaves the text above the idle ❯ as it was
  (`aboveInput`): claude redraws its footer in every session at once.
- **It says running over any screen**, claude's idle ❯ too: claude takes its
  spinner down while it streams the answer, the prompt still under it. So idle
  shows only 1.5 s (`busyWindow`) after the last output or input.
- **A scrolled view** (`held`): an app that takes the mouse scrolls its own view
  on a wheel up. Claude then shows history and draws nothing while it works, so
  the status stays as it was, and a turn that ends meanwhile shows `running`. A
  key, text, a paste or output of its own ends the hold. For claude the screen
  says it (`Jump to bottom`), so scrolling back down ends it too.

### Reading the screen

`agentRules` in `internal/daemon/detect.go` holds the phrases per agent
(`claude`, `codex`, `gemini`, `opencode`, `grok`, `agy`). The screen is
reclassified only after output or a change of foreground program.

- **Claude:** with its input box in view (a ❯ line under a rule) phrases count
  only in the footer under it and on the line over its rule, because the
  conversation above can quote them. A dialog takes the box's place; then the
  whole tail counts. The spinner row counts anywhere.
- **Codex:** the interrupt hint counts only after the elapsed time in the
  status line. Quoting the hint alone in an answer leaves timing in charge.
- **Grok and agy:** the footer at rest says idle over their output, as both
  redraw while idle. Agy ends its turn while its subagents work, so one listed
  says running.
- **Permission mode** (`Session.Mode`, claude): read off the footer
  (`screenMode`) and set only when it differs from the profile's usual one
  (`claudeUsualMode`).

### Foreground and shell commands

- **Foreground program:** the PTY's process group (`TIOCGPGRP`,
  `/proc/<pgid>/cmdline`).
- **Shell commands** (`commandsUnder`): the direct children of the worker that
  run a command line (`sh -c`, `bash -lc`). They keep an idle claude running,
  `run_in_background` ones too. An MCP server is no shell; a hook is gone by the
  next tick. The worker is the foreground process, or, under `claude attach`,
  the background job's.
- **`/proc` is Linux only.** On macOS and Windows only the screen and output
  timing decide, and codex, agy and grok list no subagents. An agent's session
  is there taken to run the agent itself (`ownAgent`), and a restart runs its
  `[resume]` in its place.

### What an agent runs

Each tick `setSubagents` runs the reader for the program in front
(`subagentReaders` in `subagents.go`, `schedules.go`), after `d.mu` is let go: a
transcript of hundreds of megabytes is read whole the first time. It fills
`Session.Subagents`, `Session.Schedules` (the recurring jobs an agent set up for
itself), `Session.Model` and `Session.Effort`:

| Agent    | Reads                                      | Subagents | Recurring jobs | Model and effort            |
| -------- | ------------------------------------------ | --------- | -------------- | --------------------------- |
| claude   | the transcript, its `subagents/` directory | yes       | yes            | yes                         |
| codex    | the rollouts it holds open                 | yes       | has none       | yes                         |
| copilot  | the session's `events.jsonl`               | not read  | yes            | yes                         |
| grok     | the directory of the session it holds open | yes       | yes            | yes                         |
| agy      | the conversation's transcript              | yes       | yes, untested  | yes, but not its subagents' |
| gemini   | the newest `tmp/<project>/chats/*.jsonl`   | not read  | has none       | yes, no effort              |
| opencode | nothing: its sessions are in SQLite        | no        | no             | no                          |

- **Which still work:** the comment on each reader (`claudeSubagents`,
  `codexSubagents`, `agySubagents`, `grokSubagents`) says. An unfinished one of
  claude's counts for 15 min after its last write (`subagentStale`).
- **An agent run as a program of its own** (a `grok --prompt-file …` under
  claude's Bash tool) lists as a subagent too, whatever agent runs it
  (`harnessRuns`). Its own subagents do not.
- **A job** lasts until its cancel, 7 days with claude and grok. One made before
  the agent's process started did not come back with a resume, so it is gone
  (`firing`); claude's cron jobs and copilot's do come back, and grok logs the
  ones it takes up as new. A self-paced loop counts until 25 min past its
  wake-up (`wakeSlack`).
- **Agy's jobs** were never seen for real; the ponytail note in `schedules.go`
  says what may go wrong.
- **Gemini** holds no file open, so two sessions in one directory read as the
  one written last.

## Resume after a restart

```text
 running daemon, every tick (Daemon.remember)
   foreground program ─▶ spec.Resume      [resume], [resume_id] or [resume_job]
   claude: ~/.claude/sessions/<pid>.json ─▶ spec.Conversation {id, job, env}
   agent is the session's own process     ─▶ spec.ResumeExec
   changed? ─▶ state.json
        │
 restart: Daemon.New, each saved spec (workspace gone: skipped)
   Daemon.resume ─▶ command, leftover pid, notice lines
   ├─ shell session ─▶ respawn the shell; 600 ms later stop the leftover,
   │                   type the command (resumeWith)
   └─ ResumeExec    ─▶ run the command in place of Cmd: sh -c 'exec env …'
```

Scrollback is lost. A claude resumes by id from its `sessions/<pid>.json`
(`procStart` guards against a reused pid); other agents use `[resume]`.
`Daemon.resume` decides per conversation:

| The conversation is…                                | The session                                                   |
| --------------------------------------------------- | ------------------------------------------------------------- |
| continued already by an earlier session in the list | stays a shell, saying which session has it                    |
| running as a background job                         | attaches to the job again (`[resume_job]`)                    |
| a background job that ended                         | resumes the conversation by id                                |
| open in a process outside pando                     | stays a shell, saying which process and the command for later |
| open in a leftover of this daemon (a crash)         | stops the leftover, then resumes                              |
| not open anywhere                                   | resumes                                                       |
| a job's copy with nothing said in it yet            | resumes the conversation it was copied from (`origin`)        |
| empty: no transcript yet, `--resume` would fail     | starts the agent afresh, its `[agents]` preset                |

- **A leftover** (`Daemon.ours`) ran under this runtime directory and belongs to
  a respawned session or lost its terminal.
- **Environment:** `[resume_env]` variables the agent had and its shell lacks
  (`CLAUDE_CONFIG_DIR`, …) go before the command (`agentEnv`). For an agent that
  is the session's own process, those beyond the daemon's environment count
  (`ownEnv`).
- **Last use** carries over (`Active`): status changes within 30 s
  (`startGrace`) of the respawn do not move it.

### Turns a restart cut off

```text
 every tick (session.setCut): status, shell ─▶ state.json busy {ID: running | blocked | shell}
        │
 restart: Daemon.resume
   ├─ the conversation does not come back ─▶ no Interrupted
   ├─ its job is still at it              ─▶ Interrupted as it was
   └─ else                                ─▶ Interrupted = busy
        │
 the session's first input, or no agent back after startGrace ─▶ no Interrupted
```

- **Saved as it happens:** a SIGKILL or a reboot saves nothing. For `startGrace`
  after a start `busy` stays as it was, since an agent drawing itself looks like
  work.
- **A further restart keeps** an `Interrupted` nobody acted on. Any input ends
  it, so no agent is told twice.
- **`session.continue`** wakes the session, waits for its agent's prompt
  (`atPrompt`), before which typed text is lost, and submits `continueText`. The
  daemon never does it unasked: a turn uses up the plan, and the command it was
  at may have had its effect.
- **The TUI asks** (`internal/ui/continue.go`) about a session `CutOff` that is
  not in `State.Offered`: what any TUI got an answer for since the daemon started.

### Background jobs of claude

- **`pando claude ARGS`** runs `claude --bg ARGS` and execs `claude attach ID`:
  the conversation lives in Claude Code's daemon, and a restart stops only the
  attach. With `claude_background` on, resumes by id go through it too.
- **In the foreground** runs a claude without `--bg`, or one refusing it in a
  workspace its config has not trusted (a session moved to another profile); it
  asks for the trust there.
- **`session.kill`** stops the job too (`[stop_job]`), and the jobs its Terminal
  shells attached to, and waits for each to let go of its conversation.
  `claude --resume` still opens it.
- **Title:** an attach sets none, so the session shows the job's name or the
  transcript's title.

## Sleep

A session put to sleep (`session.sleep`, `sleep_after`) is a restart of one
session, put off until `session.wake` (`sleep.go`).

```text
 sleep:   canSleep ─▶ asleep = true ─▶ kill ─▶ stopJob ─▶ spec.Asleep ─▶ save
          then the shells it is the parent of
 wake:    respawn, the restart's path ─▶ replaces it under its id ─▶ save
          then its shells, then up to 20 s for the agent, idle or blocked
          (Linux only: elsewhere it cannot be told from its shell)
 restart: spec.Asleep ─▶ dormant: a screen, no process, until woken
```

- **Shown:** it keeps its screen, and the title and program it slept under,
  until the woken agent is in front. After a restart its screen is 3 rows
  (`dormantRows`) until a client shows it.
- **Agent not on `PATH`** (`missing`): one that is the session's own process
  would exit at once and lose its conversation. So a restart lists the session
  asleep with a notice, and a wake fails. A resume typed into a shell is not
  checked.
- **API:** `asleep` is settled, so `session.wait` stops at it. `session.input`
  is refused unless `wake` is set, as `pando session send` and `keys` do.

| A session in front runs…                  | By hand | On its own | Wakes to           |
| ----------------------------------------- | ------- | ---------- | ------------------ |
| an agent with a resume (`spec.Resume`)    | yes     | when idle  | the agent, resumed |
| its shell, at the prompt                  | yes     | no         | a new shell        |
| something else (a server, an editor)      | yes     | no         | a new shell        |
| a known agent with no `[resume]` (gemini) | refused | no         | -                  |

A session sleeps on its own after `sleep_after` minutes without use (`used`): an
input, a view (a TUI's 30 s fetch counts), or a status change that is real work
(`worked`), not an agent coming back after a start. It stays awake (`sleepy`,
`unused`) with:

- a turn done and not seen (`attention`);
- text in claude's input box not sent, or a draft stashed with ctrl+s
  (`typedInput`);
- a shell of its own that is in use: a quiet server, an editor, a job behind the
  prompt. A Terminal shell sleeps only with its session;
- a shell command of the agent, a background one too, as it reads `running`;
- a recurring job (`Schedules`), which fires inside the process a sleep stops.

## Hosts

The daemon follows the pando of each machine in `hosts` (`remote.go`).

```text
 follow: ssh host 'pando call ping' (starts its daemon)
         ─▶ an ssh ControlMaster forwards hosts/<host>.sock here to its socket
         ─▶ subscribe: its sessions and worktrees mirrored, its screen events
            passed on
         ─▶ dropped: unreachable, its rows gone; connects again after a pause
 ids:    its session is host:id, its paths host:/path (proto.SplitHost)
```

- **Routing:** a method naming such an id or path goes to that host's daemon,
  the reply mapped back (`route`, `hereResult`). After a `session.new` or
  `workspace.new` the host's list is reread first, so a client finds what it
  made.
- **Typing there** takes one trip to the host and back per key: a connection a
  client keeps here has one kept to the host (`Daemon.handle`), so keys go on
  without waiting for each other, and the screen is asked for ahead. The TUI
  draws a character before that (`echo.go`): from the second one of a prompt
  on, until a screen or `echoWait` says that the app did something else.
- **ssh:** every other ssh shares the ControlMaster. Commands run under `sh -c`,
  whatever the login shell there, with `~/.local/bin` on `PATH`.
- **Linger:** a host whose runtime directory logind removes with the last
  session there is refused (`lingerCheck`): the next connection would start a
  second daemon.
- **Config there:** the `ping` names the host's home and its agents' config
  variables (`configEnv`). A move finds the agent's config there by them, else
  under that home.
- **Profiles there:** `Host.Accounts`, its `usage.get` read again at each of its
  `usage` events. A session there moves between them (`Model.profiles`).
- **Worktrees** come under the host's own projects. Each carries its project's
  `origin` (`git.Origin`), by which Sessions puts the machines of one project
  together. They are read again every 30 s too (`relistEvery`), as git
  run by hand there sends no event.
- **The microphone** of this machine is the default source of a host that
  `microphone` names while it is connected (`Daemon.lend`). An ssh of its own
  forwards the sound server's socket there and runs `micScript`, which loads
  `module-tunnel-source` on it and unloads it when that ssh ends. What records
  there finds its sound server by `XDG_RUNTIME_DIR`, which an ssh without PAM
  leaves out: `serve` sets it, and `pando claude` passes it to a `claude --bg`
  worker (`backgroundFlags`). `Host.MicErr` says why it does not work.
- **Files:** a host's Files and editor go through `fs.*` (`files.go`).
  `fs.write` refuses a file written since it was read (`proto.ErrChanged`).
  Dropped files go in one tar stream over ssh instead.

`machines.go` adds and updates them:

- **`host.add`** fails with `proto.NoPando` on a machine without pando. With
  `install` it copies this binary there, never over a pando already there.
  Another system gets this release by its `install.sh`; from a `dev` build that
  is refused, as no release is that build.
- **`host.update`** sends this binary when both run the same system, else runs
  `pando update` there, then restarts the daemon it follows. `host.list` says
  which hosts are `behind` (`remote.behind`), one too old to follow (`errOlder`)
  among them.
- **`host.find`** lists Tailscale's machines and those of `~/.ssh/config` (no
  `Include`), and asks each for its system and pando version within `findWait`.
  With `names` it asks none: the phone finds out itself which of them let it in.
- **`host.load`** measures this machine's processor, memory and the disk its
  home is on (`measureLoad`, gopsutil), or asks a host's daemon to. It answers
  after `loadSample`, the time between two readings of the processor's counters.
  gopsutil knows no GPUs: `measureGPU` reads sysfs and asks `nvidia-smi` or, on a
  Mac, `ioreg`.
- **Without a name** `pando host add` and `pando host update` ask in an inline
  list (`ui.PickHosts`); without a terminal they fail with the usage.
- **`project.host`** takes the project there with the same `origin`, wherever it
  is checked out (`existing`), else makes it at the same place under that home.

### Moving a session

`session.host` (`transfer.go`, `moveHost`) moves a session between this machine
and a host, or with `copy` starts a copy there:

| Step         | Move                                                                    | Copy                                    |
| ------------ | ----------------------------------------------------------------------- | --------------------------------------- |
| check        | `hostCheck`: blocks refuse it before anything stops                     | the same                                |
| source       | put to sleep: its conversation let go                                   | left running                            |
| snapshot     | HEAD, index, worktree as commits; untracked in, ignored out             | the same                                |
| repository   | same place under the home there; none: `git init`, checkout pushed      | the same                                |
| worktree     | same place: new, the one it left (`pando-left`), or clean; else refused | `workspace.new` on `<branch>-<machine>` |
| conversation | transcript to the default config there, `resume_id`                     | the same, plus `forkArgs`               |
| after        | the source killed, its worktree marked as left                          | nothing                                 |

- **`hostCheck`** (`check: true` alone) changes nothing. Its blocks refuse the
  move; its warnings, such as ignored files left here or no sign-in there, are
  what the user agrees to. An API key in the environment there is no sign-in
  pando sees.
- **Found only as it moves:** a clean worktree there with commits the session's
  branch lacks. It is refused: merge them into the branch first.
- **Commits** go through git on this machine, over the shared connection.
- **A host is trusted** with what runs in a session moved here: an agent works in
  the files and the conversation it sends. It has no say in where those go, or in
  what a program here is called with: `mapHome`, `snapshot` and `copyConversation`
  check its paths, commits, branch and conversation id as they come in, and the
  check before a move names each new folder. A session's own command
  (`ownCommand`) goes along and `hostCheck` names it, which tells the user what
  will run, but does not hold a host that answers the move otherwise than the
  check.
- **While it moves** (`carrying`) every call that would wake it or move it again
  is refused (`notCarried`): it would run on both machines.
- **A failure** before the new session starts wakes the source again, and marks
  what it laid there as left, so the next try lays it again.
- **Not yet:** only claude's conversation moves (`conversations`), another agent
  starts afresh. A repository elsewhere under the home there is not found by its
  origin.

## Usage

`usage.go`. The daemon asks each agent's service how much of its plan every
sign-in has used (`WatchUsage`: at start and every 15 minutes, while `usage` is
on). `usage.refresh` asks again; an answer younger than 15 s stands. The answer
(`proto.Usage`) is the reply to `usage.get`, the data of the `usage` event, and
`usage-2.json` in the data dir, whose number goes up when `Limit` changes
meaning.

```text
 accounts: per agent with a source that is installed (usageSources)
   default ─ [profiles.<agent>] ─ seen_env no profile sets (findConfigs first)
        │ measure, one at a time
        ▼
 limits, or why not in Account.Note
        │
        ▼
 advise ─▶ Usage.Offer ─▶ usage
```

- **`findConfigs`** looks for directories holding an account file
  (`configMarks`) of an account no known config has: 3 deep under the home
  directory less `scanSkip`, and in `/proc/*/environ`.
- **A profile** that sets no `[resume_env]` variable is the default's sign-in.
- **A failed check** keeps the last limits, a window reset since at 0, and says
  why in `Account.Note`. A busy service (429) says nothing.

| Agent   | Asks                                           | Token from                                                            |
| ------- | ---------------------------------------------- | --------------------------------------------------------------------- |
| claude  | `claude -p /usage` in `CLAUDE_CONFIG_DIR`      | its own                                                               |
| codex   | `codex app-server` in `CODEX_HOME`             | its own                                                               |
| agy     | `daily-cloudcode-pa.googleapis.com/v1internal` | the keyring (`secret-tool`) or `<AGY_DIR>/antigravity-oauth-token`    |
| copilot | `api.github.com/copilot_internal/user`         | `COPILOT_GITHUB_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` or `gh auth token` |
| grok    | `cli-chat-proxy.grok.com/v1/billing`           | `<GROK_HOME>/auth.json`                                               |

- **claude and codex are asked through their own CLI**, which renews its
  sign-in. Anthropic's terms keep claude's token to its own programs, so pando
  never reads `.credentials.json`; the plan's name is from `.claude.json`.
  claude runs in safe mode, without the user's hooks and MCP servers.
- **The others' sign-ins are only read.** A lapsed access token that a refresh
  token can still renew is `paused` until the agent itself does, and nothing is
  sent meanwhile.
- **A redirect is refused**, so no token reaches another host (`askJSON`).
- **A `Limit`** is a window (`5h`, `7d`, `1mo`), with a `Pool` or `Model` when
  it is not the plan's own (`proto.Limit`). The source decides which, so the UI
  draws every agent alike. It names the plan by its tier alone (`Starter`).

### The active profile

`State.Active` is per agent the profile new sessions start with. `session.new`
without an `env` gets it while it is still one of the agent's accounts
(`activeEnv`). A TUI always names an `env`: its menu starts the agent in
the active one. `state.set`'s `active_profile` sets it, an empty list back to the
default.

`advise` runs after a refresh and when `active_profile`, `profile_switch` or
`profile_switch_at` changes:

- **Trigger:** only the active account at or over `profile_switch_at` of its
  `Peak`, the fullest limit every model draws from.
- **Choice** (`roomiest`): the account under that threshold with the most room.
  One within 15 points of it and one with stale numbers come last, one signed
  out never.
- **Only the user takes an offer:** the active profile never moves on its own.
- **With `usage` off** nobody is asked and nothing is offered; the last accounts
  stay in `usage.get`.

### Moving a session to another profile

`session.profile` (`profileSession`) moves a running agent: it links the
transcript under the other config (`conversationSource.share`), puts the session
to sleep, points its spec there and wakes it, which resumes the conversation by
id.

- **Who:** only an agent with a `[resume_id]` whose conversation the daemon
  knows (claude).
- **An old background job** of the conversation in that config has its
  `state.json` set aside, or `claude --bg --resume` restarts it, orphans the
  link and starts empty.
- **`env`** loses whatever a profile of the agent sets, so the one it leaves
  does not follow it. An agent started in a shell gets the new profile only on
  the line typed there: were it on the shell too, `ownEnv` would drop it and the
  conversation be looked for in the wrong config.
- **A session asleep** stays asleep and wakes there, unless `send` wakes it. One
  woken between the sleep and the change stays where it is, with an error.
- **`name`** picks the profile in place of `env`, as `usage.get` names it
  (`profileEnv`). One signed out is refused.
- **`send`** is for a session that moves itself, whose caller the sleep ends. It
  is submitted after the wake, only to the agent `idle` in front: a shell would
  run it and a question take it as its answer. Otherwise the call fails, saying
  the session moved.
