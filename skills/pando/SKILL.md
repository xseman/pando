---
name: pando
description: "Control pando, a terminal workspace that runs coding agents in git worktrees. Use only when the user explicitly mentions pando or asks to use pando to inspect or control sessions, workspaces, projects or another agent. Do not use merely because a task could benefit from a background terminal, a worktree, or parallel work."
---

# pando

pando keeps agent sessions alive in git worktrees. One daemon owns the PTYs;
the TUI and the `pando` CLI are clients of one unix socket, so what you do from
the shell shows up in every open TUI.

Use it to open a worktree, start an agent in it, give it work, wait, and read
what it produced.

## Before the first call

`pando` talks to the daemon and starts one if none answers. Check that it is
the one you mean:

```sh
pando call ping
```

| Variable            | Meaning                                                                                                         |
| ------------------- | --------------------------------------------------------------------------------------------------------------- |
| `PANDO_RUNTIME_DIR` | the daemon every command follows; unset, it is the user's real one. Never set or change it to get past an error |
| `PANDO_INSTANCE`    | the instance you run in, with projects and sessions of its own; your commands reach it                          |
| `PANDO_SESSION`     | set **inside** a session pando started: the id of your own terminal                                             |

- **Another instance:** put `--instance NAME` first, only when the user names
  one (`pando --instance work session ls`). `pando instance ls` lists them.
- **Your own session:** never send input to it. You name it once
  (_Naming yourself_); you move or close it only when the user asks
  (_Moving yourself_, _Closing yourself_).
- **The socket acts as the user:** what opens it runs any command as them. Keep
  it out of a sandbox or a container, a forwarded one too.

## Learn the current CLI

The binary is the authority for syntax: `pando help`.

- A command that answers prints JSON. `pando session read` (the screen),
  `pando project ls` and `pando instance ls` print text.
- One that only acts (`kill`, `sleep`, `rename`, `flag`, `unflag`, `move`, `rm`,
  `switch`, `keys`, `send` without `--wait`) prints nothing.
- Errors go to stderr as `pando: <message>` with exit status 1.
- Read ids and state out of the responses; never guess them.
- `pando call METHOD '{"json":"params"}'` reaches any API method, also those
  without a CLI verb. `pando help` lists them.

## What the API covers

Sessions, workspaces, projects and settings: all you need to drive pando.
Files, Changes, Search, diffs and the editor are the TUI's alone, by design: do
not look for a method for them.
For a diff, a commit, a branch or a search, use `git` and your normal tools in
the worktree.

## Identify a session

A session has a 6-character id. Commands also take its name and any
unambiguous prefix of either. Name every session you create:

```sh
pando session new --agent claude --ws /path/to/worktree --name shop_gh_42_review --wait
pando session ls
pando session get shop_gh_42_review
```

The user finds and groups sessions by name, so go from the widest word to the
narrowest, `project_topic_detail`:

| Part    | Is                                                                | Examples                     |
| ------- | ----------------------------------------------------------------- | ---------------------------- |
| project | the repository's folder, also in a worktree, without a domain end | `pando`, `shop` (`shop.com`) |
| topic   | what related sessions share: a ticket, a feature, an area         | `gh_115`, `billing`, `docs`  |
| detail  | what sets this one apart; none when the topic is enough           | `empty_iban`, `review`       |

```text
shop_billing_export
shop_billing_refunds
shop_gh_115_empty_iban
shop_gh_115_review
shop_watcher              a standing role: the role as topic
```

- **Line up with what is there:** look at `session ls` first and take over the
  project and topic words of related sessions, letter for letter.
- Name the subject of the work. A commit type (`feat`, `fix`) in front would
  pull one topic's sessions apart.
- Two to five words, at most 32 characters: a tab cuts the rest. Leave out what
  changes as the work goes on (a status, a date).
- **snake_case:** `--name "Shop Billing"` names it `shop_billing`; `session get`
  answers to either.
- **Unique** among a project's live sessions, its worktrees included: a second
  one is refused. Another project may have the same name; the name alone is then
  refused as ambiguous, so use the id.
- A claude session's name follows `/rename` inside claude: take it from
  `session ls` or the call's result, not from what you typed.

### Naming yourself

Once the user's first task is clear, find your own session. Claude goes by its
conversation, because `$PANDO_SESSION` can be another session's id once a
conversation moved or runs as a background job:

```sh
pando session ls | jq --arg c "$CLAUDE_CODE_SESSION_ID" '.[] | select(.conversation.id == $c) | {id, name}'
```

Another agent runs `pando session get "$PANDO_SESSION"` and checks that the
workspace and the program are its own.

When exactly one session is you and its `name` is null, name it once, by the id
you found:

```sh
pando session rename ID shop_login_redirect
```

A name that is there stays, whoever gave it and wherever the work goes next;
change it only when the user asks.

## Lifecycle states

| `status`  | Meaning                                                       |
| --------- | ------------------------------------------------------------- |
| `running` | a turn, a command or a background subagent works              |
| `blocked` | the agent waits at an approval or a question                  |
| `idle`    | at its prompt, ready for input                                |
| `asleep`  | put to sleep: nothing runs, input is refused until it wakes   |
| `exited`  | the process is gone; `exit_code` says how                     |

- **`blocked` is the user's to answer:** never answer it on their behalf. Read
  the screen and ask, unless they already told you how to answer.
- **A shell command** the agent runs keeps it `running`, a background one too,
  so waiting for `idle` also waits for a dev server it started. `shell` is set
  while such a command is all that keeps it `running`.
- **Which screens pando reads:** claude, codex, gemini, opencode, grok, agy. An
  agent's own output keeps it `running` whatever its screen says, except under
  grok's and agy's footer at rest; `idle` comes 1.5 s after the output stops. A
  human scrolling an agent's view leaves the status as it was.

Other fields of a session:

| Field             | Says                                                                                                                                                  | Agents                                          |
| ----------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------- |
| `attention`       | a flag for the human, not a state: ignore it                                                                                                          | all                                             |
| `mode`            | the permission mode, when not the one its profile starts in: `bypass` (asks nothing), `edits`, `plan`, `auto`, `ask`                                  | claude                                          |
| `model`, `effort` | what it runs on; empty before its first reply                                                                                                         | claude; codex, grok, copilot, agy, gemini (no `effort`) on Linux |
| `subagents`       | what works inside it now, oldest first: `type`, `description`, `started`; claude, codex and grok also `model`, `effort`                               | claude; codex, agy, grok on Linux               |
| `schedules`       | recurring jobs it set up and has not cancelled, oldest first: `prompt`, `every` (a cron expression, `5m`, `10 minutes`, `self-paced`)                 | claude; copilot, grok, agy on Linux             |
| `hit_limit`       | an `idle` session whose last turn stopped at a plan limit: `message` as claude printed it, `resets` when it ends                                      | claude                                          |
| `interrupted`     | what a pando restart cut its agent off at: `running` (a turn), `blocked`, `shell`; gone with the next input                                           | any with a `[resume]`                           |

- **`subagents`** are part of their session: read, wait on and send to the
  session itself. An agent that one of its shell commands runs (`grok -p …`
  under claude, any under any other; Linux only) is listed too, with `agent` its
  program and `description` the prompt it started with. None while `asleep` or
  `exited`.
- **`schedules`:** such a session starts turns on its own, so `idle` is not the
  end of its work, and sleep or a kill stops the job. None while `asleep` or
  `exited`.
- **`hit_limit`:** the agent does nothing until the reset, and work sent to it
  stops at the same limit. Tell the user, or move it when they asked you to
  (_Profiles and plan limits_). It clears at the reset, with the move or with
  the next turn.
- **`interrupted`:** the agent is back at its prompt and waits to be told. When
  the user asks for that, `pando session continue` tells every one that was in a
  turn and is not at a plan limit, `pando session continue ID…` the ones named.
  It returns the sessions told, once each has the text.

## Wait instead of polling

`pando session wait` blocks until the session settles. Never poll `session read`
in a loop.

```sh
pando session wait reviewer                          # idle, blocked, asleep or exited
pando session wait reviewer --until blocked --timeout 120000
pando session wait reviewer --match 'All tests passed' --timeout 60000
```

- `--until` takes statuses separated by commas; the default is
  `idle,blocked,asleep,exited`.
- `--match` is a Go regular expression tested against the screen's text. With
  `--until`, either one returns.
- `--timeout` is in milliseconds. Without it the wait never ends: always give
  one for an agent's turn.
- A timeout exits 1 with `timeout waiting for session …`. It does **not** prove
  the work failed: read the session before you decide anything.
- A session killed, or closed by a clean exit, ends the wait: with the session
  when `exited` is in `--until`, else exit 1 with `session … is gone`.

## Give an agent work

```sh
pando session send reviewer 'Review the current diff and report only actionable findings.' --wait --timeout 180000
```

- `--wait` submits the text, waits for the session to pick it up and to settle,
  then prints it. Check its `.status`: `idle` means the turn finished,
  `blocked` that the agent asks for something.
- Without `--wait`, `send` only types: `--enter` submits, and nothing tells you
  when the turn ends.
- Text of several lines arrives as one paste wherever the app brackets pastes,
  instead of submitting at the first newline.

## Answer a prompt or interrupt

Named keys, not escape codes; without any, the command prints the names:

```sh
pando session keys reviewer enter
pando session keys reviewer esc
pando session keys reviewer ctrl+c
pando session keys reviewer shift+tab
```

- Every key is parsed before any is sent, so a typo sends nothing.
- `send` and `keys` fail with `nothing was sent: …` when the program stopped
  reading and too much input already waits for it. What was taken before is
  delivered once it reads again: look at the session before you retry.

## A page a person fills in

When a person must act in a web page on this machine (a login, a consent),
open it in a session of its own and put it in front of them:

```sh
pando session new --name shop_login -- terminal-browser open https://example.com/login
pando session switch shop_login
pando session wait shop_login --until exited    # they closed the page
```

- The page is drawn as images, in a TUI whose terminal draws them (Ghostty,
  kitty). `pando session read` has spaces there, so wait for the person, not
  for the screen.
- A session that exits at once, saying the terminal cannot show images, had no
  such TUI looking at a session: tell the person and stop.
- What they log in to there stays in terminal-browser, apart from a browser you
  drive.

## Asleep sessions

An agent's session unused for an hour (`sleep_after`), or one the user put to
sleep, is `asleep`: its process, and a claude's background job, were stopped to
free memory. Its screen still reads. One with `schedules`, or with text typed
into claude's input box and not sent, does not sleep on its own.

- `pando session send` and `keys` wake it first and wait for its prompt. Before
  anything else, wake it yourself:

  ```sh
  pando session wake reviewer                      # returns once its agent is back at its prompt
  pando session wait reviewer --until idle,blocked --timeout 60000   # in case 20 s were not enough
  ```

- Waking resumes the conversation, as a pando restart does. A shell wakes to a
  new shell; whatever else ran in it (a server, an editor) does not come back.
- A session whose agent was not installed when the daemon restarted is asleep
  too, and `session wake` fails saying so until it is.
- `pando session sleep ID` puts one to sleep.

## Profiles and plan limits

An agent can have several profiles (`[profiles]`), each its own sign-in and
plan. `usage.get` lists every account with its limits: `percent` used per
`window`, and `note` when they are stale.

```sh
pando call usage.get | jq '.accounts[] | {agent, name, limits, note}'
pando session profile reviewer work
pando session profile reviewer default --send 'Continue where you stopped.'
```

- **New sessions** start in the agent's active profile, the one the user or
  `profile_switch = "auto"` picked. `pando call session.new` with an `env` of
  your own overrides it, `[]` for the default.
- **`pando session profile ID NAME`** moves a claude session to the profile
  `usage.get` calls NAME (`default` is the agent's own): the agent ends and
  resumes the same conversation there. That interrupts what it was doing, so
  move one that is `idle`. One asleep stays asleep and wakes in the new profile.
- **On a host** NAME is one of that machine's own profiles: `pando host ls`
  lists them in its `accounts`.
- **Refused**, with nothing moved: a name the agent has none of, a profile whose
  `note` is `signed out`.
- **Returns** once the agent is back at its prompt, or `blocked` on claude's
  question whether to trust the worktree, in a profile that has not seen it: the
  user answers that one.
- **`--send TEXT`** submits TEXT at the prompt, waking a session asleep to do
  it. Where the agent is not seen `idle` there (the trust question, a slow
  start, a system with no `/proc`) it fails saying the session moved and the
  text was not sent: read the session before you send anything yourself.
- `pando call session.profile` takes `id`, `name` and `send`, or an `env` of
  your own in place of `name`.

### Moving yourself

Only when the user asked you to change profile:

```sh
pando session profile "$PANDO_SESSION" work --send 'You moved to the work profile. Continue: <what is left>.'
```

The move ends you, and this command with you: its output never arrives and
nothing after it in the turn runs. Besides the conversation, `--send` is all you
wake up to, so write there what to continue with. Make it the last call of the
turn, once everything that must not be lost is on disk and no command of yours
still runs.

## Read the result

```sh
pando session read reviewer --lines 120
pando session read reviewer --scrollback --lines 400
```

You get the current screen, with `--scrollback` all that scrolled off before it
too. `--lines N` keeps the last N lines of that: pass it, or a long transcript
arrives whole.

An agent that draws on the alternate screen leaves nothing in scrollback, and
more lines will not recover it. Then, and only then, ask the agent to write its
answer to a file and read the file.

## Pass a message to another session

The user names the recipient as Sessions shows it ("the claude in feat/x"), not
by id. Hit exactly that session:

1. **Find.** Join `session ls` (its `workspace` path) with `ws ls` (that path's
   `project`, shown by its last folder, and `branch`). Match the label against
   `name`, `agent`, `program` and `title`. Sessions' _done_ is `idle`, unseen;
   its _watch_ is `idle` with `schedules`; its _flag_ is `flagged`, which the
   user set to come back to it (`session flag`, `unflag`). From here on use the
   `id`.
2. **Prove.** Exactly one candidate, not `$PANDO_SESSION`, and `program` no
   shell (`bash`, `zsh`, `fish`…), which would run the text as a command. With
   no `/proc` (macOS, Windows) `program` is empty and the screen must show the
   agent. `running`: `session wait ID --timeout 120000` first. Then
   `session read ID --lines 40` must show what the user described, at its prompt
   with no approval or question, whatever `status` says. `blocked`, a timeout or
   any doubt: ask the user, listing the candidates by id, space and label.
3. **Confirm.** Name the target (id, space, label, what its screen shows) and
   wait for a yes, unless the user gave its id or exact `name`.
4. **Deliver.** `session get ID` right before sending; not `idle` goes back
   to 2. Single-quote the text (`'` as `'\''`) so your shell runs none of it:

```sh
pando session send ID 'From pando session <your id> (<your space>): <message>' --enter
pando session wait ID --until running,blocked --timeout 15000   # picked up; on a timeout read, never resend
```

- Without `$PANDO_SESSION`, sign it `From outside pando:`.
- Send paths, not file contents: worktrees share a disk.
- For its reply, replace both lines with one `send … --wait --timeout 300000`
  and read the answer yourself; the recipient does not send back.

## A worktree of its own

Only when the user asked for isolated work; otherwise start the session in a
workspace that exists.

```sh
pando ws new feat-x --project /path/to/repo   # a git worktree, prints its path
pando ws new --project /path/to/repo          # no branch: a random worktree/… one
pando ws ls                                   # "parent": the worktree its branch was made from
pando session new --agent claude --ws <that path> --name shop_billing_export --wait
```

## Another machine

A machine in the `hosts` setting lists its sessions as `HOST:ID` and its
worktrees as `HOST:/path`; every session command takes them as local ones.

```sh
pando session host ID box            # move it there: changes, branch, claude's conversation
pando session host box:ID local      # and back; refused over changes made here since
pando session host ID box --copy     # leave it running, start a copy on a branch of its own
pando session host ID box --check    # what the move would meet: blocks refuse it, warns are its cost
pando project host DIR box           # make the project there from this machine's; prints its box:/path
pando session new --agent claude --ws box:/path --name shop_login_redirect   # a session there, as here
```

**Move or copy a session** only when the user asked: a move ends the session
here, and an agent other than claude starts there afresh. Run `--check` first
and tell the user its warns. A move with blocks is refused and leaves the
session as it was.

**Add, install or update a host** only when the user asked:

| Command                  | Does                                                                                                                                                              |
| ------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `pando host ls`          | says which hosts are reached, `behind` for one with an older pando than `update` brings, `brings` the version it would get                                        |
| `pando host find`        | lists machines from Tailscale and `~/.ssh/config` that are no hosts yet, with their pando's `version`: `none` without one, left out when ssh did not answer at once |
| `pando host load [NAME]` | says how busy the host is, or this machine: `cpu` and `gpu` in percent (no `gpu` when none says), memory and disk in bytes; to pick where a session has room        |
| `pando host add NAME`    | makes one a host; `--install` puts this pando there when it has none (this release, on another system)                                                            |
| `pando host update NAME` | brings its pando up to this one and restarts it, its sessions with it                                                                                             |

Name the host: without NAME, `add` and `update` ask in a picker, which only
works in a terminal.

## Closing yourself

Only when the user asked you to close your own session, and as the last call of
your turn:

```sh
pando session kill "$PANDO_SESSION"
```

The kill ends you, this command and the shells started with you as parent: its
output never arrives and nothing after it runs, your reply included. Before it,
have everything the user is to keep on disk, committed or pushed as they asked,
no command of yours still running, and your final report written in this turn's
text.

## Safety

- **Sessions you did not create:** do not kill, rename, flag, move, put to sleep
  or send input to them. The one exception is a message the user asked you to
  pass, after the checks in _Pass a message to another session_.
- **`$PANDO_SESSION`, your own:** do any of these only as _Naming yourself_,
  _Moving yourself_ and _Closing yourself_ say.
- **A kill** also takes the shells started with the session as parent
  (`--agent terminal --parent ID`) and a claude's background job: the
  conversation is kept, the turn it was on is not.
- **A kill by id alone:** `session kill` takes a name or a prefix too, so an id
  whose session is gone can hit another one named like it. `pando call
  session.kill '{"id":"ID","exact":true}'` ends that id or nothing.
- **Approvals and permission prompts:** do not answer them for the user. Report
  what the screen asks and let them decide.
- **Only when the user asked:** change a session's profile, change settings
  with `pando set` (every open TUI changes with them), remove a worktree with
  `pando ws rm`.
- **Never run `pando stop`:** it takes down the daemon and every session in it,
  the user's too.
