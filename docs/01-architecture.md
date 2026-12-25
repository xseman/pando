# Architecture

How the daemon, its sessions and its clients fit together: the socket
protocol, how a session's status is decided, and how sessions come back after
a restart. The TUI is in [02-ui-layout.md](02-ui-layout.md).

- [Processes](#processes) · [Protocol](#protocol) · [Sessions](#sessions) ·
  [Status](#status) · [Resume after a restart](#resume-after-a-restart) ·
  [Sleep](#sleep) · [Usage](#usage)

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

- Runtime dir: `PANDO_RUNTIME_DIR`, else `$XDG_RUNTIME_DIR/pando`, else
  `/tmp/pando-<uid>`; it holds the socket, `pando.lock` (`flock`, one daemon)
  and `daemon.log`.
- An instance is another daemon (`proto.Instance`, `PANDO_INSTANCE`): its
  runtime dir is `instances/<name>/` in the default's (`InstanceDir`), its
  `state.json` `instances/<name>/` in the config dir (`daemon.StateDir`);
  `config.toml` and the data dir are shared, and `State.Instance` names it to
  the TUI's status row. A leading `--instance` sets it and drops an inherited
  `PANDO_RUNTIME_DIR`, which otherwise wins: a session's commands reach their
  own daemon. `pando instance ls` dials each one's socket.
- Any client autostarts the daemon (`proto.EnsureDaemon`). `ping` returns the
  build id; a TUI whose build differs restarts the daemon, silently when no
  session runs, otherwise after asking (`staleModal`): a restart kills the PTYs.
- `WatchUpdates` checks GitHub at start and daily while `update_check` is on.

## Protocol

One request per connection, one response line back. `subscribe` keeps the
connection open and streams events instead.

```text
→ {"method":"session.new","params":{"workspace":"/repo","agent":"claude"}}
← {"result":{"id":"a1b2c3","agent":"claude","status":"running",…}}
← {"error":"unknown session \"zz\""}
```

`session.new` takes `cmd` over the agent's preset and `env`, `KEY=VALUE`
over the daemon's environment, kept with the session for its restarts. With
no `env` at all the session starts with its agent's active profile
([Usage](#usage)); an empty list is the default, said.

Methods (`Daemon.dispatch`; `subscribe` in `Daemon.handle`):

- daemon: `ping` `shutdown` `subscribe` `focus`
- state: `state.get` `state.set` `draft.list` `draft.set`
- projects: `project.add` `project.remove` `project.move`
- worktrees: `workspace.list` `workspace.new` `workspace.remove` `workspace.move`
- sessions: `session.new` `session.get` `session.list` `session.kill`
  `session.rename` `session.flag` `session.move` `session.sleep` `session.wake`
  `session.profile` `session.host` `session.input` `session.screen`
  `session.read` `session.wait`
- hosts: `host.list` `host.find` `host.add` `host.remove` `host.reconnect`
  `host.update` `project.host`
- files, for a host's Files and editor: `fs.list` `fs.read` `fs.write`
  `fs.change`
- updates: `update.status` `update.check` `update.install`
- limits: `usage.get` `usage.refresh`

Events are notifications; the client re-reads what changed: `sessions` →
`session.list`, `screen` (output, at most every 16 ms) → `session.screen`,
`state` (also `config.toml` edited on disk) → `state.get`, `workspaces` →
`workspace.list`, `hosts` → `host.list`. `focus`, `update` and `usage` carry
their payload.

- `draft.set` broadcasts nothing: a `state` event per keystroke burst would
  make every client re-read the state.
- A subscriber that falls 256 events behind is dropped.
- Kitty graphics (`graphics.go`): an app's image commands are taken out of
  its output before the emulator (`kittyFilter`). Where an image shows, the
  session sets placeholder cells (U+10EEEE, the image's id as a 256-color
  foreground, row and column as diacritics), so the image scrolls, clips and
  is overwritten as text is, in the session and in the TUI's cell renderer.
  An app that sets the cells itself (`U=1`, terminal-browser) names its image
  by its own id in true color: those cells get the image's id in the
  client's terminal (`kittyPlaced`), and the session sets none.
  A client whose terminal draws kitty images asks `session.screen` with
  `graphics`, `cell_width`, `cell_height` and `graphics_from`; the reply's
  `graphics` is the commands that give its own terminal the images changed
  since (`a=T,U=1` under the placeholder's id, or a delete), `graphics_next`
  the next `graphics_from`. The TUI learns what its terminal draws from a
  graphics query and `CSI 16 t` at its start. A terminal that also reads an
  image from a temporary file of this machine (a second query, `t=t`; none
  over SSH) gets each image as a file it deletes once read, ~100 bytes of
  output for a frame instead of its base64; files it never reads go after
  5 s. Under tmux (`allow-passthrough on`) the commands go in as few
  passthroughs as fit 256 KiB: tmux resets the cursor and mouse modes after
  each. With `extended-keys on` it types out an answer that comes after the
  first frame as keys (`⌥_`, its text, `⌥\`), which `typedAnswer` turns back
  into the answer for 5 s after a query. An
  app is told its images are drawn (`a=q`, and its cell by `CSI 14 t` and
  `16 t`) while a client asked that way within the last minute; the TUI asks
  every 30 s for the sessions on screen. Inline images shown at once only
  (`a=T`, `t=d`): the ponytail note in `graphics.go` lists the rest. An app
  that asks for the mouse in pixels (`?1016h`, terminal-browser) gets the
  middle of the cell clicked, in the pixels `16 t` gave a cell: cvt says the
  mode is on but encodes cells.
- `session.wait` is the one call that blocks: it returns when the status is in
  `until` (default `idle`, `blocked`, `asleep`, `exited`: `proto.Settled`;
  dropped when only `match` is given), the screen matches `match`, or fails
  when `timeout_ms` passes. It also ends when its session is gone (killed,
  or closed by a clean exit: `exited` in `until` returns it, else
  `session … is gone`) and when its caller hangs up (its socket reads an
  error: a client that half-closes after the request counts as gone). Every
  other method answers at once.

[SKILL.md](../skills/pando/SKILL.md) is the contract an agent reads before
driving the API.

## Sessions

- Each session is a process on a `term` and a `cvt.Emulator`, one mutex each,
  with `PANDO_SESSION=<id>` and `PANDO_RUNTIME_DIR` set and `NO_COLOR`
  dropped, and `TMUX` and `TMUX_PANE` from a pando run in tmux: under them an
  app wraps its kitty graphics for a tmux it does not run in.
  The `term` is a `creack/pty` pty (`os_unix.go`), on Windows a pseudo console
  (ConPTY, `os_windows.go`).
- A pseudo console outlives its process: the daemon waits for the process and
  closes the console then, which ends the console processes still on it
  (`CTRL_CLOSE_EVENT`) and the output it reads. Windows has no process groups:
  a kill closes the console, as closing a Windows Terminal tab does, then ends
  the session's process after 2 s. A process on a console of its own (started
  hidden or detached) outlives both, as a detached one outlives a pty.
- `pando serve` on Windows runs on a hidden console of its own, out of its
  starter's job where the job lets it (`CREATE_BREAKAWAY_FROM_JOB`).
- On Unix it runs in a session of its own (`Setsid`); under a systemd user
  manager also in a scope of its own (`systemd-run --user --scope -p
  OOMPolicy=continue`). The terminal's scope it would share otherwise has
  `OOMPolicy=stop`: one OOM kill in a session ends the scope, daemon and every
  session with it. Without systemd-run or a user bus it starts as before.
- A shell session tries `shellCandidates` in order; one failing within 2 s
  yields to the next. A kill is no failure: the session stays gone.
- Sessions resolve by id, by name (unique among a project's live
  sessions, `nameTaken`), or an unambiguous prefix; a name two projects have
  is an error naming both ids. Shells given a `parent` die with that session.
- A name is snake_case (`snakeName`): `session.new`, `session.rename` and
  `state.json` at load write it so, a lookup also matches the words it was
  given as. `adoptName` takes the name the user gives the conversation in the
  agent (`/rename`, claude's `nameSource` `user`) each time it changes, one
  taken in the project numbered `_2`; claude's own (`auto`) never names a
  session. The name goes back as `--name` when the agent starts or resumes
  (`nameFlags`). Claude only.
- `xtermKey` encodes modified special keys cvt drops (`ctrl+←`).
- A DECSCUSR the app sends is kept as sent, 0 included (cvt reads it as 1),
  one for both screens as in xterm: `Screen.CursorStyle`.
- Attention: bell, OSC 9/777, or, unseen, turning blocked or exited or
  ending a burst of 3 s or more.
- Exit 0 closes a session; a failure stays listed with its code. A kill sends
  SIGHUP to the shell's and the foreground job's process groups, SIGKILL
  after 2 s. A job left holding the terminal (`cmd & disown`, `setsid`) is
  waited for 2 s more, then left: its output reader ends with it, and
  the daemon lets go of the lock. `pando stop` returns only then, so the next
  `pando` can start a daemon at once.
- ctrl+z sent to a session whose own process is in front is followed by a
  SIGCONT 300 ms and 2 s later: its process group is orphaned, so nothing
  stops it, yet an agent that suspends itself (claude) waits for one, with
  no shell to run `fg`. A job in front of a shell is left to the shell.

A TUI fetches one screen per terminal at a time, numbered (`takeoff`); a
reply that is not the terminal's latest is dropped, and a fetch asked for in
flight runs after it, for that terminal alone. A `screen` event fetches only
the terminals showing that session (`fetchSession`).

The call's `cols` and `rows` resize the session, so a fetch brought by output
sends none (`ownSize`): two TUIs of different size would otherwise take the
session from each other on every redraw. `fetchScreen` sends them: a layout
change, a switch, a wake, a reconnect, the 30 s tick. So do a key and a paste.
The last TUI used wins; a TUI gone leaves the session at its size until the
next of those.

`session.screen` counts as viewed: the next tick clears attention for 2 s
and sends `sessions`. Its `scroll` counts back from the bottom;
`Screen.Pushed` counts the lines scrolled into scrollback, and a call that
sends it back as `pushed` gets the page moved up by those pushed since, so a
scrolled page stays on its text.

The scrollback is pando's, not cvt's: cvt hands each row it scrolls off the
main screen to `session.back` (`Scrollback.SetSink`), rendered straight from
the screen's cells (~150 B a row against ~11 KB of cvt's 112-byte cells, never
copied), and `drain` keeps the last 10 000 after each write or resize; ED 3
clears it. cvt's alternate screen keeps a scrollback of its own that nothing
shows; `noAltScrollback` drops it by reflection, as cvt has no setter
(`TestScrollbackMemory` fails if that stops working). `smallParser` cuts
cvt's 4 MiB OSC/DCS buffer per emulator to 64 KiB the same way
(`TestParserBuffer`): it counted twice over toward the GC target. `repeatWide`
sets the character REP repeats when it is outside ASCII, which cvt forgets
(`TestRepeatWide`); claude draws its rules that way.

ultraviolet comes from a fork (`replace` in `go.mod`, upstream PR open): it
moves whole lines on a full-width scroll instead of their cells. Output costs a
sixth of the CPU it did.

## Status

`Session.Status` is `blocked`, `running`, `idle`, `asleep` or `exited`; the TUI shows
`idle` with `hit_limit` as limit, `idle` with `attention` as done, `idle` with
`Schedules` as watch, a `flagged` one that is idle or asleep as flag (or done),
and `running` with `shell` (a shell command under the worker, the screen not
saying running) as shell, its ⠴ in the accent color. Each tick, `session.tick`
decides:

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

- Output of its own is the app's: not within 500 ms (`redrawWindow`) of a
  resize, its redraw, or of an input, its echo. It says running over any
  screen, claude's idle ❯ too: claude takes its spinner down while it streams
  the answer, the prompt still under it. Output that leaves the text above
  the idle ❯ as it was (`aboveInput`: less the rule over ❯ and the notice
  line over the rule) is not its own: claude redraws its footer
  (`← N agents`) or a notice in every session at once.
  Idle shows once it stops, 1.5 s (`busyWindow`) after its last output or
  the user's last input.
- `held`: a wheel up sent to an app that takes the mouse scrolls its own view.
  Scrolled, claude shows history over its prompt and draws nothing while it
  works, so neither its screen nor its output says anything; the status stays
  as it was until a key, text or a paste (typing takes the app back to its
  live view), or output of its own. A turn that ends while the view is
  scrolled shows `running` until then.

- `agentRules` in `internal/daemon/detect.go` holds the phrases per agent
  (`claude`, `codex`, `gemini`, `opencode`, `grok`, `agy`). Grok's and agy's
  footer at rest says idle over their output: agy redraws its prompt every
  few seconds, grok ticks a watcher's countdown. Agy ends its turn while its
  subagents work and takes it up with their answer: one listed says
  running. The screen is reclassified only after output or a change of
  foreground program. With claude's input box in view (a ❯ line under a
  rule) its phrases count only under it, in the footer, and on the line over
  its rule (`Waiting for permission…` while the user types): the
  conversation over the box can quote them, and scrolled back shows whatever
  history is in view. A dialog takes the box's place; then the whole tail
  counts. Its spinner row counts anywhere, a retry's `esc to interrupt`
  there too.
- `Session.Mode` (claude): `screenMode` reads the permission mode off the
  footer under the input box (`⏵⏵ bypass permissions on`; `? for shortcuts`
  or `esc to interrupt` alone is the default, `ask`), the last one named
  while no box or another footer is in view;
  `claudeUsualMode` reads the profile's `settings.json`
  `permissions.defaultMode`. `Mode` is set only when they differ.
- Foreground program: the PTY's process group (`TIOCGPGRP`, `/proc/<pgid>/cmdline`).
- Shell commands: `commandsUnder` keeps the worker's direct children that run a
  command line (`sh -c`, `bash -lc`). An MCP server is no shell; a hook is gone
  by the next tick. The worker is the foreground process, or, under `claude
  attach`, the background job's process. So a `run_in_background` shell keeps
  an idle claude running.
- `Session.Subagents`: each tick `setSubagents` runs the reader for the
  program in front (`subagentReaders`); none while asleep or exited:

  | Agent  | Reads                                                                           | Works while                                            |
  | ------ | ------------------------------------------------------------------------------- | ------------------------------------------------------ |
  | claude | `<transcript>/subagents/agent-<id>.meta.json`                                   | no `finished`, written within 15 min (`subagentStale`) |
  | codex  | the rollouts it holds open (`openFiles`), `thread_spawn` in `session_meta`      | its last task event is `task_started`                  |
  | agy    | `brain/<id>/.system_generated/subagents/*.json`, `<id>` its `presence` lock     | `ALIVE`, no final reply last or a background task runs |
  | grok   | `<session>/subagents/*/meta.json` of each session whose `events.jsonl` it holds | `running`, its own session held open too               |

  Agy runs every command as a background task and ends the turn: a task
  runs until a message says it finished or a `manage_task` killed it.
  Gemini and opencode report none.

  An agent run as a program of its own lists too, whatever agent runs it:
  `harnessRuns` walks down from the worker's shell commands to the first
  process whose program `agentRules` knows (a `grok --prompt-file …` under
  claude's Bash tool) and stops there. Its `Type` and `Agent` are the
  program, its `Description` its longest argument that is no option (the
  prompt, or its file), its model and effort what its
  own reader reads (not claude's, which goes by a conversation). Its own
  subagents are not listed.
- `Session.Schedules`, the recurring jobs an agent set up for itself, come
  from the same readers (`schedules.go`): the log is read once, then only
  what was appended, and a job is listed from its creation to its cancel:

  | Agent   | Reads                                                                               | Ends with                                               |
  | ------- | ----------------------------------------------------------------------------------- | ------------------------------------------------------- |
  | claude  | `CronCreate` answered with an id, `ScheduleWakeup`, in the transcript               | `CronDelete`, 7 days; a loop: `stop`, its process       |
  | copilot | `session.schedule_created` (cron, recurring or self-paced) in `events.jsonl`        | `session.schedule_cancelled`; a loop: not rearmed       |
  | grok    | `scheduled_task_created` in `updates.jsonl` beside the held `events.jsonl`          | `scheduled_task_deleted`, 7 days, its process           |
  | agy     | `schedule` calls with a `CronExpression` answered with a task id, in the transcript | `manage_task` kill, its "finished" message, its process |

  A self-paced loop counts until 25 min past its wake-up (`wakeSlack`;
  claude's `ScheduleWakeup`, copilot's `session.schedule_rearmed`). "Its
  process" is the one started (`startedAt`, `/proc`) after the job was made:
  such a job did not come back with a resume. Claude takes a transcript's
  cron jobs up again as it resumes it, and copilot its events'; grok says
  each durable task created again. Copilot's
  events follow [copilot-sdk](https://github.com/microsoft/copilot-sdk)'s
  schema, grok's are as [grok-build](https://github.com/xai-org/grok-build)
  writes them. Agy's are read by its binary's strings and the lines of its
  other tools, a real job's unseen: a kill that names the task another way
  leaves it listed until its process ends. Codex and gemini have no jobs of
  their own (codex's automations are the desktop app's); opencode's
  automations are not read.
- `Session.Model`, `Session.Effort` and a subagent's come from the same
  readers, for the session's own conversation and each subagent's:

  | Agent   | Reads                                                                              |
  | ------- | ---------------------------------------------------------------------------------- |
  | claude  | the last assistant line (`message.model`, `effort`) in the transcript's tail       |
  | codex   | the rollout's last `turn_context` (`model`, `effort`; none on the model's default) |
  | grok    | the session's `summary.json` (`current_model_id`, `reasoning_effort`)              |
  | copilot | `events.jsonl` beside the `inuse.<pid>.hold` it holds: the last model named        |
  | agy     | the last "`Model Selection` from … to …" note in the conversation's transcript     |
  | gemini  | the last reply's `model` in the newest `tmp/<project>/chats/session-*.jsonl`       |

  Copilot's is the model picked (`session.model_change`), the one copilot
  chose for "auto" (`session.auto_mode_resolved`) or the one its own last
  reply ran on. Agy keeps the selection in a protobuf only, so the note's
  wording is what is read, and its subagents name none. Gemini's project is
  the one `projects.json` names for its cwd; it holds no file open, so two
  sessions in one directory read as the one written last, and it records no
  effort. Copilot and gemini list no subagents. Opencode keeps its sessions
  in SQLite, which the daemon does not read.
- `/proc` is Linux only; elsewhere (macOS, Windows) only the screen and
  output timing decide, codex, agy and grok list no subagents (their readers
  need `/proc/<pid>/fd`), and an agent's session is taken to run the agent
  itself (`ownAgent`): its agent's `agentRules` read the screen, and a
  restart runs its `[resume]` in its place.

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
| empty: no transcript yet, `--resume` would fail     | starts the agent afresh, its `[agents]` preset                |

- A leftover (`Daemon.ours`) ran under this runtime directory and belongs to a
  respawned session or lost its terminal.
- `[resume_env]` variables the agent had and its shell lacks
  (`CLAUDE_CONFIG_DIR`, …) go before the command (`agentEnv`). An agent that
  is the session's own process has no shell: those it has beyond the daemon's
  environment count, such as `session.new`'s `env` (`ownEnv`).
- `pando claude ARGS` runs `claude --bg ARGS` and execs `claude attach ID`, so
  the conversation lives in Claude Code's daemon and a restart stops only the
  attach. With `claude_background` on, resumes by id go through it too. A
  claude without `--bg`, or one refusing it in a workspace its config has not
  trusted (a session moved to another profile), runs in the foreground and
  asks for the trust there.
- `session.kill` stops the job too (`[stop_job]`, `claude stop ID`), and the
  jobs its Terminal shells attached to, and waits for each to let go of its
  conversation; `claude --resume` still opens it.
- An attach sets no title: the session shows the job's name or transcript title.
- `Updated` carries over as `Active`, its last use (a view included); status
  changes within `startGrace` (30 s) of the respawn do not move it.

## Sleep

A session put to sleep (`session.sleep`, `sleep_after`) is a restart of one
session, put off until `session.wake` (`sleep.go`).

```text
 sleep: under d.mu  canSleep (remember first, as a tick) ─▶ asleep = true,
        spec keeps the title and program that name it
        kill (SIGHUP, as Close) ─▶ stopJob ─▶ spec.Asleep, screen kept ─▶ save
        then the shells it is the parent of
 wake:  respawn (the restart's path: resume, ResumeExec, shells)
        add replaces it under its id, in its place ─▶ save, then its shells
        waits up to 20 s for the agent in front, idle or blocked (no /proc: none);
        until then it reports the title and program it slept under, not its shell's
 restart: spec.Asleep ─▶ dormant: a screen, no process, until woken; the
        spec's title and program, else its conversation's title; the
        screen 3 rows (dormantRows) until a client shows it at its size,
        a wake at the size it was to have
 missing: a ResumeExec resume whose program is not on PATH (missing) is not
        started: a restart lists it dormant with a notice, a wake fails;
        an exited session's spec is not remembered over, so it keeps its resume
```

| A session in front runs…                             | By hand | On its own | Wakes to           |
| ---------------------------------------------------- | ------- | ---------- | ------------------ |
| an agent with a resume (spec.Resume)                 | yes     | when idle  | the agent, resumed |
| its shell, at the prompt                             | yes     | no         | a new shell        |
| something else (a server, an editor)                 | yes     | no         | a new shell        |
| a known agent with no `[resume]` (gemini)            | refused | no         | -                  |

- On its own: `sleep_after` minutes since `used`: the last input, a client's
  `session.screen` (a TUI asks for the session it shows every 30 s while
  `sleep_after` is on), or a status change that is real work (`worked`: a
  question, an exit, a burst over `longBurst`, not a redraw's flip) past
  `startGrace` (30 s) after a start, so an agent coming back does not count. `Active` keeps it over a
  restart. Not with `attention` (done unseen), nor with text typed into
  claude's input box and not sent (`typedInput`: the rows between the last
  two rules, its prompt and the faint suggestion aside, or a draft stashed
  with ctrl+s),
  not a shell (a Terminal shell
  goes with its session), nor a session one of whose shells is not unused the
  same way (a quiet server, an editor, a job behind the prompt). An agent's
  shell tool keeps it `running`, a background one too (`commandsUnder`); a
  recurring job it set up (`Schedules`) holds it awake, as it fires inside
  the process a sleep stops.
- `asleep` is settled: `session.wait` stops at it; `session.input` is
  refused unless `wake` is set, as `pando session send` and `keys` do. A wait begun asleep follows the woken session (`d.session` each
  poll). The exit of the process it stops neither closes it nor falls back.
- `d.moving` keeps a sleep and a wake of one session apart.

Input waits for the program in a queue of its own (`feed`, `feedQueue`
pieces), so one that reads nothing blocks neither its session's lock nor the
daemon. `session.input` that does not fit is refused whole
(`proto.ErrInputFull`); the TUI shows the first refusal only (`sendInputs`).

## Hosts

The daemon follows the pando of each machine in `hosts` (`remote.go`).

```text
 follow: ssh host 'pando call ping' (starts its daemon) ─▶ an ssh ControlMaster
         forwarding hosts/<host>.sock here to its socket; every other ssh shares it
         subscribe ─▶ its sessions and worktrees mirrored, its screen events passed on
         dropped ─▶ unreachable, its rows gone; connects again after a pause
 ids:    its session is host:id, its paths host:/path (proto.SplitHost); a routed
         method naming one goes to its daemon, the reply mapped back (hereResult)
```

- Every ssh command runs under `sh -c`, whatever the login shell there, with
  `~/.local/bin` on `PATH`.
- The ping refuses a host whose socket would sit in a runtime directory
  logind removes with the last ssh session (`lingerCheck`): the next ping
  would start a second daemon beside the first, every session running twice.
- A host's worktrees list under its own projects, `host:/path`, even one at the
  same place as a project here: the two are tied only by a move or a copy.
- A routed `session.new` or `workspace.new` rereads the host's list before it
  answers, so a client switching to what it made finds it here.
- `host.add` (`machines.go`) asks the machine `command -v pando; uname -sm`
  over ssh; without pando it fails with `proto.NoPando`, and with `install`
  copies this binary there through stdin (`~/.local/bin/pando.new`, then
  `mv`), never over a pando already there. Another system gets this release
  instead, by the `install.sh` of its tag run there (`installScript`); a `dev`
  build is refused, no other release put there in its place.
  `host.update` sends this binary over the pando `command -v` finds there
  (`pando.new`, then `mv`) when `uname -sm` matches this system, else runs
  `pando update` there, then `pando stop`, and kicks `follow`: the next
  `pando call ping` starts the new daemon. `remote.old` marks a host refused
  with `errOlder` (`proto.Host.Old`), which the UI offers it for.
  `host.remove`, `host.reconnect` (a kick to `follow`), and `host.find`:
  `tailscale status --json` and `~/.ssh/config` (no `Include`), less the hosts
  and this machine, each one not offline asked `uname -sm` and `pando version`
  over ssh, all at once, within `findWait` (`findPandos`): `System` and
  `Version`, `none` for no pando, both `""` for one that did not answer.
- `pando host add` and `pando host update` with no name, when stdin and
  stdout are a terminal, ask in `ui.PickHosts`, an inline Bubble Tea list:
  `host.find`'s machines (with _Install_) or `host.list`'s whose pando is
  `behind` this one; each ticked then goes through `host.add` or
  `host.update` in turn. Without a terminal they fail with the usage.
- `project.host` finds the project on the other machine first: one it lists
  with the same `origin`, wherever it is checked out there (`existing`).
  Else it makes it as a move does (`repo`, `bring` with no branch) at the same
  place under that home, and adds it there.
- `fs.list`, `fs.read`, `fs.write` and `fs.change` (`files.go`) are routed:
  a host's Files and editor read and change its folders and files
  through them. `fs.list` gives each entry's time and size, which an open
  file reloads by. `fs.write` refuses a file written since its `Mod`
  (`proto.ErrChanged`), as a save here does. Dropped files do not go through
  them: one tar stream over the host's ssh connection carries them.
- Its `ping` names its home and the agents' config variables its daemon runs
  with (`configEnv`): a move finds the agent's config there through them, as
  the agent it starts there does, else under that home.

`session.host` (`transfer.go`) moves a session between this machine and a
host, or with `copy` starts a copy there:

| Step         | Move                                                                    | Copy                                    |
| ------------ | ----------------------------------------------------------------------- | --------------------------------------- |
| check        | `hostCheck`: blocks refuse it before anything stops                     | the same                                |
| source       | put to sleep: its conversation let go                                   | left running                            |
| snapshot     | HEAD, index, worktree as commits; untracked in, ignored out             | the same                                |
| repository   | same place under the home there; none: `git init`, checkout pushed      | the same                                |
| worktree     | same place: new, the one it left (`pando-left`), or clean; else refused | `workspace.new` on `<branch>-<machine>` |
| conversation | transcript to the default config there, `resume_id`                     | the same, plus `forkArgs`               |
| after        | the source killed, its worktree marked as left                          | nothing                                 |

- The worktree mark is `refs/worktree/pando-left`; a copy's branch takes `-2`…
  when taken, and `forkArgs` is `claude --fork-session`.
- The commits go through git on this machine: a push to the host, or a fetch
  from it, over the shared connection.
- `hostCheck` (`check: true` answers it alone, the TUI asks it before a
  move) reads both machines and changes nothing but a tree object
  (`write-tree`). Blocks: no git repository, a bare one, no commit, a merge,
  rebase, cherry-pick or revert under way, unmerged files (`checkRepo`); no
  place under the home, files there where the repository goes; the agent not
  on pando's `PATH` there (`command -v`); a worktree there that `untouched`
  refuses or a branch out elsewhere. Warns: no account in the default config
  there (`configMarks`; an API key in its environment is none pando sees),
  the repository made there, ignored files left here, sessions started from
  it that stop with it and others in its worktree that go on, the
  conversation not carried, a profile's config left for the default one, a
  turn cut short. Commits there that the branch lacks are found only as it
  moves.
- While it moves (`carrying`), the daemon running the move refuses a
  client's `session.wake`, `session.host`, `session.profile` and waking
  `session.input` of it, and `wakeSession` refuses its own sessions' wakes:
  woken as it goes, it would run on both machines. A copy leaves the
  session running, so nothing is refused while it copies.
- A failure before the new session starts wakes the source again, and marks
  what it laid there as left, so the next try lays it again.
- A clean worktree there with commits the session's branch lacks is refused
  too: merge them into the branch first.
- Not yet: only claude's conversation moves (`conversations`), another agent
  starts afresh there; a repository elsewhere under the home there is not
  found by its origin.

## Usage

`usage.go`. The daemon asks each agent's service how much of its plan every
sign-in has used (`WatchUsage`: at start and every 15 minutes, while `usage`
is on) and keeps the answer (`proto.Usage`): the reply to `usage.get`, the
data of the `usage` event, and `usage-2.json` in the data dir, read at start;
its number goes up when `Limit` changes meaning. `usage.refresh` asks again;
an answer younger than 15 s stands.

```text
 accounts: per agent with a source that is installed (usageSources)
   default ─ [profiles.<agent>] ─ seen_env no profile sets
   seen_env grows first (findConfigs): directories holding an account file
   (configMarks, a line per agent: variable, file, where its id is) of an
   account no known config has,
   3 deep under the home directory less scanSkip, or in /proc/*/environ
        │ measure, one at a time
        ├─ claude:  GET api.anthropic.com/api/oauth/usage, the access token in
        │           <config>/.credentials.json; five_hour, seven_day, limits[]
        ├─ codex:   codex app-server in CODEX_HOME, account/rateLimits/read
        ├─ agy:     POST daily-cloudcode-pa.googleapis.com/v1internal
        │           :loadCodeAssist (plan, project) and :retrieveUserQuotaSummary,
        │           the token in the keyring (secret-tool, service gemini) or
        │           <AGY_DIR>/antigravity-oauth-token; groups[].buckets[]
        ├─ copilot: GET api.github.com/copilot_internal/user, COPILOT_GITHUB_TOKEN,
        │           GH_TOKEN, GITHUB_TOKEN or `gh auth token`; quota_snapshots
        └─ grok:    GET cli-chat-proxy.grok.com/v1/billing?format=credits, the key
                    in <GROK_HOME>/auth.json; without format the monthly quota
        │ a failed check keeps the last limits, a window reset since at 0,
        │ and says why in Account.Note: paused, signed out, unreachable,
        │ unavailable; a busy service (429) says nothing, the next check asks
        │ a profile that sets no [resume_env] variable is the default's sign-in
 advise ─▶ Usage.Offer (notify) or State.Active moved (auto) ─▶ usage, state
```

- claude's, agy's and grok's sign-ins are only read. An access token that
  lapsed is `paused` while a refresh token stands behind it: the agent renews
  it, and nothing is sent until it has. A redirect is refused, so no token
  reaches another host (`askJSON`). codex's app-server reads and renews its
  own.
- A `Limit` is a window (`5h`, `7d`, `1mo`), its `Pool` and its `Model`, both
  empty for the plan's own. The usage source decides which, so the UI draws
  every agent alike: a `Pool` is an allowance apart whose use no other limit
  counts, each of agy's groups (Gemini, Claude and GPT) and copilot's chat and
  completions on the free plan, while premium requests are the plan's; a
  `Model` is a model's own allowance within its pool's limit of the window,
  claude's Fable weekly and codex's other limit ids. A source names its plan
  by its tier alone (`Starter`, not `Antigravity Starter Quota`).
- `State.Active` is per agent the profile new sessions start with, its
  `KEY=VALUE`: `session.new` without an `env` gets it (`activeEnv`, while it
  is still one of the agent's accounts), so `pando session new` does; a TUI
  always names an `env` and opens its profile picker on the active one.
  `state.set`'s `active_profile` sets it, an empty list back to the default.
- `advise` runs after a refresh, and when `active_profile`, `profile_switch`
  or `profile_switch_at` changes. Under `auto` a refresh moves the active
  profile, and so does turning `auto` on or lowering its threshold; a profile
  picked by hand only recomputes the offer and stands until the next refresh.
  With `usage` off nobody is asked and nothing is offered; the last accounts
  stay in `usage.get`. Only the active account at or over `profile_switch_at`
  of its `Peak`, the fullest limit every model draws from, starts anything;
  `roomiest` picks the account under it with the most room,
  one within 15 points of it and one whose numbers are stale after the others,
  never one signed out. After a move the active account is under the
  threshold, so `auto` does not flap back when the first one resets.
- `session.profile` moves a running agent to another profile
  (`profileSession`): the transcript linked under the same project in the
  other config (`conversationSource.share`; a background job the
  conversation ran in there before has its `state.json` set aside, or
  `claude --bg --resume` restarts it, orphans the link and starts empty), a
  sleep, the spec's `env`,
  conversation and resume pointed there, then a wake, which resumes it by id.
  The `env` loses what picks a config and whatever a profile of the agent
  sets, so the profile it leaves does not follow it; it gains the new
  profile only where the agent is the session's own process. An agent started
  in a shell gets it on the line typed there (`Conversation.Env`): on the
  shell too, `ownEnv` would drop it and the conversation be looked for in the
  wrong config. Only an agent with a
  `[resume_id]` whose conversation the daemon knows (claude) can follow; a
  session asleep stays asleep and wakes there. One going to sleep or waking
  is refused, and one woken between the sleep and the change stays where it
  is, with an error.
  `name` picks the profile in place of `env`, as `usage.get` names the agent's
  accounts (`profileEnv`): one it has none of and one signed out are refused.
  `send` is submitted after the wake, which it also gives a session asleep,
  and only to the agent `idle` in front: a shell would run it and a question
  take it as its answer, so otherwise the call fails saying the session
  moved. It is there for a session that moves itself, whose caller the sleep
  ends: the daemon is all that is left to say what comes next.
