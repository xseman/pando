---
name: pando
description: "Control pando, a terminal workspace that runs coding agents in git worktrees. Use only when the user explicitly mentions pando or asks to use pando to inspect or control sessions, workspaces, projects or another agent. Do not use merely because a task could benefit from a background terminal, a worktree, or parallel work."
---

# pando

pando keeps agent sessions alive in git worktrees. One daemon owns the PTYs;
the TUI and the `pando` CLI are clients of the same unix socket, so anything
you do from the shell shows up in every attached TUI at once.

Use it to open a worktree, start an agent in it, give that agent work, wait for
it, and read what it produced.

## Before the first call

The `pando` binary in `PATH` talks to the daemon and starts one if none
answers. Check that you are talking to the daemon you mean:

```sh
pando call ping
```

If `PANDO_RUNTIME_DIR` is set in your environment, every command follows it;
an unset variable means the user's real daemon. Do not set or change it to
work around an error.

`PANDO_INSTANCE` names the instance you run in: a pando with projects and
sessions of its own, which your commands reach. Put `--instance NAME` first
only when the user names another one (`pando --instance work session ls`);
`pando instance ls` lists them.

`PANDO_SESSION` is set inside a session pando started. If it is set, you are
running **inside** one of pando's own sessions — that id is your own terminal.
You name it once while it has no name (_Naming yourself_). Beyond that you act
on it only when the user asks you to: to move it to another profile (_Moving
yourself_) or to close it (_Closing yourself_); never send input to it.

## Learn the current CLI

The binary is the authority for syntax:

```sh
pando help
```

A command that answers prints JSON, except `pando session read` (the screen
as text), `pando project ls` and `pando instance ls` (text lines); one that
only acts (`kill`, `sleep`, `rename`, `flag`, `unflag`, `move`, `rm`,
`switch`, `keys`, `send` without `--wait`) prints nothing and fails with an
error. Read ids and state out of those responses;
never guess them.

`pando call METHOD '{"json":"params"}'` reaches any API method directly,
including the ones with no CLI verb. `pando help` lists the methods.

## What the API covers

Sessions, workspaces, projects and settings. That is the whole orchestration
surface and it is enough to drive pando.

Files, Changes, Search, the diff viewer and the editor are TUI
surfaces over git and the filesystem — they are **not** in the API by design.
For a diff, a commit, a branch or a search, use `git` and your normal tools in
the worktree directory. Do not go looking for a pando method for them.

## Identify a session

A session has a 6-character id. Commands also accept the name you gave it and
any unambiguous prefix of either, so name the sessions you create:

```sh
pando session new --agent claude --ws /path/to/worktree --name reviewer --wait
```

Names are unique among a project's live sessions, its worktrees included; a
second `reviewer` there is refused rather than shadowed. Another project may
have its own `reviewer`: the name alone is then refused as ambiguous, so use
the id. Names are snake_case: `--name "Code Review"` names it `code_review`,
which `session get` answers to either way. A claude session's name follows
`/rename` inside claude: take it from `session ls` or the call's result, not
from what you typed.

Give every session you create a name, shaped like a Conventional Commit
subject, `type_scope_description`:

| Work                    | Name                                                |
| ----------------------- | --------------------------------------------------- |
| a change                | `feat_usage_reset_time`, `fix_login_redirect`       |
| a task from a tracker   | `fix_gh_115_empty_iban`: tool and number as scope   |
| no commit type fits     | `review_gh_42`, `research_pdf_export`               |
| a standing role         | `watcher`, `orchestrator`: the role alone           |

- A role aside, two to five words, 32 characters at most: a tab cuts the rest.
- Leave out the project, which Sessions shows above it, and anything that
  changes as the work goes on (a status, a date).

Read the live list, or one session, with:

```sh
pando session ls
pando session get reviewer
```

### Naming yourself

Once the user's first task is clear, check whether your own session has a
name:

```sh
pando session ls | jq --arg c "$CLAUDE_CODE_SESSION_ID" '.[] | select(.conversation.id == $c) | {id, name}'
```

That is claude finding itself by its conversation: `$PANDO_SESSION` can be
another session's id once a conversation moved or runs as a background job.
Another agent takes `pando session get "$PANDO_SESSION"` and checks that the
workspace and program are its own. When exactly one session is you and its
`name` is null, name it once, in the shape above, by the id you found:

```sh
pando session rename ID fix_login_redirect
```

A name that is there stays, whoever gave it and wherever the work goes next;
change it only when the user asks.

## Lifecycle states

`status` is one of:

| Status    | Meaning                                           |
| --------- | ------------------------------------------------- |
| `running` | a turn, a command or a background subagent works  |
| `blocked` | the agent is waiting at an approval or a question |
| `idle`    | at its prompt, ready for input                    |
| `asleep`  | put to sleep: nothing runs, input is refused      |
| `exited`  | the process is gone; `exit_code` says how         |

pando reads the screen for the agents it recognizes (claude, codex, gemini,
opencode, grok, agy); output an agent writes on its own keeps it `running`
whatever its screen says, except under grok's and agy's footer at rest, and
`idle` comes once its output has stopped for 1.5 s. A human scrolling an
agent's view leaves the status as it was. A shell command the agent runs
keeps it `running`, a background one too: waiting for `idle` waits for the
agent's background shells, a dev server included; `shell` is set while one
is what keeps it `running`. A `blocked` screen is an approval or a question
**that you must not answer on the user's behalf** — read it and ask, unless
the user already told you how to answer.

`attention` is a UI flag for the human, not a state. Ignore it.

`subagents` lists what the agent of a claude, codex, agy or grok session runs
inside it right now (`type`, `description`, `started`; with claude, codex
and grok also the `model` and `effort` it runs on), oldest first; codex,
agy and grok on Linux only, none while `asleep` or `exited`. An agent one of
its shell commands runs (`grok -p …` under claude, any under any other; Linux
only) lists the same way, with `agent` its program and `description` the
prompt it started with. They are part of
that session, not sessions of their own: there is nothing to read, wait on or
send to but the session itself.

`schedules` lists the recurring jobs the agent of a claude, copilot, grok or
agy session set up for itself and has not cancelled (`every`: a cron
expression, an interval like `5m` or `10 minutes`, or `self-paced`;
`prompt`), oldest first;
copilot, grok and agy on Linux only, none while `asleep` or `exited`. A
session with one starts turns on its own: `idle` is not the end of its work,
and putting it to sleep or killing it stops the job.

`model` and `effort` are what the session's agent runs on, where it records
them: claude, codex, grok, copilot, agy and gemini (no effort), all but
claude on Linux only. Empty before its first reply.

`hit_limit` is set on an `idle` claude session whose last turn stopped at a
plan limit: `message` is what claude printed, `resets` when the limit
resets. The agent does nothing until then, and work sent to it stops at the
same limit. Tell the user, or move it with `session profile` (_Profiles and
plan limits_) when the user asked you to; it clears at the reset, with
the move, or with the next turn.

`mode` is the permission mode a claude session runs in when it is not the
one its profile starts in: `bypass` (it asks nothing), `edits`, `plan`,
`auto` or `ask`. Empty is the profile's usual one.

## Wait instead of polling

`pando session wait` blocks until the session settles. Never poll `session
read` in a loop.

```sh
pando session wait reviewer                          # idle, blocked, asleep or exited
pando session wait reviewer --until blocked --timeout 120000
pando session wait reviewer --match 'All tests passed' --timeout 60000
```

- `--until` takes a comma-separated list of the statuses above; the default is
  `idle,blocked,asleep,exited`.
- `--match` is a Go regular expression tested against the screen text; with
  `--until` either condition returns.
- `--timeout` is milliseconds. Without one the wait is indefinite — always
  give one for an agent turn.
- A timeout exits 1 with `timeout waiting for session …`. It does **not**
  prove the work failed; read the session before deciding anything.
- A session that goes away under the wait (killed, or closed by a clean
  exit) ends it: with the session when `exited` is in `--until`, else exit 1
  with `session … is gone`.

## Give an agent work

```sh
pando session send reviewer 'Review the current diff and report only actionable findings.' --wait --timeout 180000
```

`--wait` submits the text (it implies Enter), waits for the session to pick the
work up, then waits for it to settle, and prints the session it settled in.
Check `.status` on what comes back: `idle` means the turn finished, `blocked`
means the agent is asking for something.

Multi-line text is delivered as a paste, so it arrives as one block wherever
the app brackets pastes instead of submitting at the first newline.

Without `--wait`, `send` only types: add `--enter` to submit, and nothing
tells you when the turn ends.

## Answer a prompt or interrupt

Named keys, not escape codes:

```sh
pando session keys reviewer enter
pando session keys reviewer esc
pando session keys reviewer ctrl+c
pando session keys reviewer shift+tab
```

Every key is parsed before any is delivered, so a typo late in the list sends
nothing. `pando session keys` with no keys prints the names it accepts.

`send` and `keys` fail with `nothing was sent: …` when the session's program
has stopped reading and too much input already waits for it. What was taken
before is delivered once it reads again: look at the session before you retry.

## A page a person fills in

When a person must act in a web page on this machine (a login, a consent),
open it in a session of its own and put it in front of them:

```sh
pando session new --name login -- terminal-browser open https://example.com/login
pando session switch login
pando session wait login --until exited    # they closed the page
```

The page is drawn as images, in a TUI whose terminal draws them (Ghostty,
kitty): `pando session read` has spaces where an image is, so wait for the
person, not for the screen. A session that exits at once, saying the terminal
cannot show images, had no such TUI looking at a session: tell the person and
stop. The page runs in terminal-browser, apart from a browser you drive: what
they log in to there is its own.

## Asleep sessions

An agent's session unused for an hour (`sleep_after`), or one put to sleep by
the user, is `asleep`: its process, and a claude's background job, were stopped
to free memory. One with `schedules` (a recurring job its agent set up), or
with text typed into claude's input box and not sent, does not sleep on its own. A session whose agent was not installed when the daemon
restarted is asleep too, and `session wake` fails saying so until it is. Its
screen still reads. `pando session send` and `keys` wake it
first and wait for its prompt; anything else wakes it by hand:

```sh
pando session wake reviewer                      # returns once its agent is back at its prompt
pando session wait reviewer --until idle,blocked --timeout 60000   # in case 20 s were not enough
```

Waking resumes the conversation the session had open, as a pando restart
does; a shell wakes to a new shell, and whatever else ran in it (a server, an
editor) does not come back. `pando session sleep ID` puts one to sleep.

## Profiles and plan limits

An agent can run under more than one profile, each its own sign-in and plan
(`[profiles]`). `pando call usage.get` lists every account with its limits:
`percent` used per `window`, and `note` when they are stale.

```sh
pando call usage.get | jq '.accounts[] | {agent, name, limits, note}'
pando session profile reviewer work
pando session profile reviewer default --send 'Continue where you stopped.'
```

`pando session new --agent claude` starts with the agent's active profile, the
one the user or `profile_switch = "auto"` picked; `pando call session.new`
with an `env` of your own, `[]` for the default, overrides it.

`pando session profile ID NAME` moves a claude session to the profile
`usage.get` calls NAME, `default` for the agent's own: the agent ends and
resumes the same conversation there. A name the agent has none of and a
profile whose `note` is `signed out` are refused, and nothing moves. It
returns once the agent is back at its prompt, as `session wake` does, or
`blocked` on claude's question whether to trust the worktree, in a profile that
has not seen it: that one is the user's to answer. What the
agent was doing is interrupted, so move a session that is `idle`. A session
asleep stays asleep, and wakes in the new profile.

`--send TEXT` submits TEXT once the agent is back at its prompt, and wakes a
session asleep to do it. Where the agent is not seen `idle` at its prompt (the
trust question, a slow start, a system with no `/proc`) the command fails
saying the session moved and the text was not sent: read the session before
you send anything yourself.

`pando call session.profile` takes the same as `id`, `name` and `send`, or an
`env` of your own in place of `name`.

### Moving yourself

Only when the user asked you to change profile:

```sh
pando session profile "$PANDO_SESSION" work --send 'You moved to the work profile. Continue: <what is left>.'
```

The move ends you in the middle of your turn, and this command with you: its
output never arrives and nothing after it in the turn runs. What `--send`
says is all you wake up to besides the conversation, so write there what to
continue with. Make it the last call of the turn, after everything that must
not be lost is on disk and no command of yours is still running.

## Read the result

```sh
pando session read reviewer --lines 120
pando session read reviewer --scrollback --lines 400
```

Without `--scrollback` you get the current screen. `--lines N` keeps the last
N lines of whatever that selects; pass it, or a long transcript arrives whole.

If an agent draws on the alternate screen, its finished output never reaches
scrollback and more lines will not recover it. Then, and only then, ask the
agent to write its answer to a file and read the file yourself.

## Pass a message to another session

The user names the recipient as Sessions shows it ("the claude in feat/x"), not
by id. Hit exactly that session:

1. **Find.** Join `session ls` (its `workspace` path) with `ws ls` (that
   path's `project`, shown by basename, and `branch`). Match the label against
   `name`, `agent`, `program` and `title`; Sessions' done is `idle`, unseen, its
   watch is `idle` with `schedules`, and its flag is `flagged`: the user
   marked it to come back to (`session flag`, `unflag`).
   From here on use the `id`.
2. **Prove.** Exactly one candidate; not `$PANDO_SESSION`; `program` not a
   shell (`bash`, `zsh`, `fish`…), which would run the text as a command —
   with no `/proc`, as on macOS and Windows, it is empty and the screen must
   show the agent. `running`: `session wait ID --timeout 120000` first.
   Then `session read ID --lines 40` must show what the user described, at its
   prompt with no approval or question, whatever `status` says. `blocked`, a
   timeout or any doubt: ask the user, listing the candidates by id, space and
   label.
3. **Confirm.** Name the target — id, space, label, what its screen shows —
   and wait for a yes, unless the user gave its id or exact `name`.
4. **Deliver.** `session get ID` right before sending; not `idle` goes back to
   2. Single-quote the text (`'` as `'\''`) so your shell runs none of it:

```sh
pando session send ID 'From pando session <your id> (<your space>): <message>' --enter
pando session wait ID --until running,blocked --timeout 15000   # picked up; on a timeout read, never resend
```

Without `$PANDO_SESSION`, sign it `From outside pando:`. Send paths, not file
contents: worktrees share a disk. For its reply, replace both lines with one
`send … --wait --timeout 300000` and read the answer yourself; the recipient
does not send back.

## A worktree of its own

```sh
pando ws new feat-x --project /path/to/repo   # a git worktree, prints its path
pando ws new --project /path/to/repo          # no branch: a random worktree/… one
pando ws ls                                   # "parent": the worktree its branch was made from
pando session new --agent claude --ws <that path> --name feat_x_export --wait
```

Create a worktree only when the user asked for isolated work. Otherwise start
the session in a workspace that already exists.

## Another machine

A machine in the `hosts` setting lists its sessions as `HOST:ID`, its
worktrees as `HOST:/path`; every session command takes them as it takes a
local id. `pando host ls` says which hosts are reached.

```sh
pando session host ID box            # move it there: changes, branch, claude's conversation
pando session host box:ID local      # and back; refused over changes made here since
pando session host ID box --copy     # leave it running, start a copy on a branch of its own
pando session host ID box --check    # what the move would meet: blocks refuse it, warns are its cost
pando project host DIR box           # make the project there from this machine's; prints its box:/path
pando session new --agent claude --ws box:/path --name fix_login_redirect   # a session there, as here
```

`pando host find` lists machines from Tailscale and `~/.ssh/config` that are
not hosts yet, each with its pando's `version` (`none` without one, left out
when ssh did not answer at once); `pando host add NAME` makes one a host, and
`--install` puts this pando there when it has none (this release, on another
system). With no NAME both `add` and `update` ask in a picker, only in a
terminal: an agent names the host. `pando host update NAME` brings a host's
pando up to this one and restarts it, its sessions with it. Add, install or
update only when the user asked for it.

Move or copy a session only when the user asked for it: a move ends the
session here, and another agent than claude starts there afresh. Run
`--check` first and tell the user its warns before moving; a move with
blocks is refused and leaves the session as it was.

## Closing yourself

Only when the user asked you to close your own session (to clean it up once
the work is done), and as the last call of your turn:

```sh
pando session kill "$PANDO_SESSION"
```

The kill ends you, this command with you, and the shells started with you as
parent: its output never arrives and nothing after it runs, your reply
included. So before it, have everything the user is to keep on disk, committed
or pushed as they asked, no command of yours still running, and your final
report written in this turn's text ahead of the call.

## Safety

- Do not kill, rename, flag, move, put to sleep or send input to a session you did
  not create, and to `$PANDO_SESSION` only as _Naming yourself_, _Moving
  yourself_ and _Closing yourself_ say. Killing a session also kills the shells started with it as
  parent (`--agent terminal --parent ID`), so a kill can take more than one
  terminal, and stops a claude's background job: the conversation is kept,
  the turn it was on is not.
- The one input you send to a session you did not create is a message the
  user asked you to pass, after the checks in _Pass a message to another
  session_.
- A session changes profile only when the user asked: another's, or your own
  as _Moving yourself_ says.
- Do not run `pando stop`: it takes down the daemon and every session in it,
  including the user's.
- Do not answer an approval or a permission prompt for the user. Report what
  the screen asks and let them decide.
- Do not change settings with `pando set` unless the user asked; they are the
  user's UI, and every attached TUI changes with them.
- `pando ws rm` removes a git worktree. Only on an explicit request.
- Errors go to stderr as `pando: <message>` with exit status 1.
