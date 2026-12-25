# Using pando

The user guide. Settings: [06-config.md](06-config.md); keys:
[09-keys.md](09-keys.md).

- [Projects, worktrees, sessions](#projects-worktrees-sessions)
- [The screen](#the-screen)
- [Sessions](#sessions)
- [Resume](#resume)
- [Sleep](#sleep)
- [Other machines](#other-machines)
- [Review and commit](#review-and-commit)
- [Usage](#usage)
- [Editor](#editor)
- [Settings, keys, updates](#settings-keys-updates)
- [CLI](#cli)
- [Instances](#instances)
- [Files](#files)

## Projects, worktrees, sessions

Sessions is a tree: projects you added, their worktrees, and the
sessions in each worktree.

```text
app            ⌂ develop    project: pando ~/code/app, or `a` in Sessions
├─ ○ login_form      12m    session in its own checkout, idle since
├─ ⠴ cart_badge  running    session: working
├─ ⑂ feat-login             linked worktree, `w`
│  └─ × fix_tests  input    session: waits for you
└─ 2 more worktrees         the ones with no session
```

A click or `⏎` on a project opens its own checkout, on a session the session;
`←` `→` fold a project. Its row names the branch when that is not `main` or
`master`. A worktree made from another one hangs under it, after its sessions.
The session on screen has its name on a plate. The row under the pointer has
buttons at its right: `+` starts a session in the project or worktree, `↺`
resumes one, a project's pin keeps it on top, a session's profile moves it to
another one.

A session that starts working or waits for you does not move; `alt+a` goes to
the next one that waits. On top are the projects where something is awake, the
one on screen and the pinned ones, in your order (`alt+↑↓` or a drag), and in
each the sessions as you made them. One you just switched to, or whose last
session closed, stays there for five minutes. The rest wait at the bottom under
`13 more projects`, A–Z: all asleep (`◌` and a count; the chevron opens
one in place), or with no session (a dimmed name: a click switches to it, `n`
starts a session in it). While the pointer is over the list or the keyboard in it no project goes on
top or sinks; a pointer left lying there counts for ten seconds.
Scrolled down, the project of the top row stays on the first line.
A worktree with two sessions or more has _Split Sessions_ in its menu: they
open side by side, a group each.

| Key      | In Sessions                                                                   |
| -------- | ----------------------------------------------------------------------------- |
| `a`      | add a project from the folder picker: places, folders, a path                 |
| `w`      | add a worktree to the selected project                                        |
| `n`      | start an agent or a terminal in the worktree, as `+` under the mouse          |
| `x`      | kill a session, delete a worktree or close a project                          |
| `/`      | find a project or session by words, accents and `-_./` optional; `⏎` opens it |
| `alt+↑↓` | move a project, as dragging its row does                                      |
| `m`      | everything else, as a right click                                             |

A session runs an agent: the picker lists the installed `[agents]` presets
(claude, codex, gemini, agy, grok, opencode, …), then _terminal_, a plain shell. An
agent with profiles asks which one next: _default_, the `[profiles]` in
`config.toml`, then every config pando saw it run in or found: a directory
with a sign-in of another account, up to three deep under the home directory
(gemini's two) outside dependencies, caches and your own folders (`Documents`,
`Downloads`, `go`, …), or one a running program has in the agent's variable (on
Linux, and not under the temporary directory). An agent is looked for while
it is installed and has a preset in `[agents]`, which copilot has only once
you add it:

| Agent   | Variable            | Account file                   |
| ------- | ------------------- | ------------------------------ |
| claude  | `CLAUDE_CONFIG_DIR` | `.claude.json`                 |
| codex   | `CODEX_HOME`        | `auth.json`                    |
| grok    | `GROK_HOME`         | `auth.json`                    |
| copilot | `COPILOT_HOME`      | `config.json`                  |
| gemini  | `GEMINI_CLI_HOME`   | `.gemini/google_accounts.json` |

Each says
how much of its plan is used ([Usage](#usage)).

```toml
[profiles.claude]
work = ["CLAUDE_CONFIG_DIR=~/.claude-work"]

[profiles.codex]
client = ["CODEX_HOME=~/codex-client"]
```

`n` on a project with several worktrees asks for one, or a new one, first. The
agent exiting closes its session; a failure stays listed as `exit N`.

Deleting a worktree keeps its branch; closing a project never removes its
checkout.

## The screen

```text
╭──────────────────────────────────╮╭────────────────╮
│ ≡  Sessions  Files  Changes 5  » ││ ⠴ cart_badge ✕ │   main.go
├──────────────────────────────────┼╯                ╰──────────────────────────╮
│ app                              │                                             │
│ ├─ ⠴ cart_badge          running │   session, file, diff or page               │
│ └─ ⑂ feat-login                  ├─────────────────────────────────────────────┤
│    └─ × fix_tests          input │ bash ✕   Problems                           │
│                                  ├─────────────────────────────────────────────┤
│                                  │ $                                           │
╰──────────────────────────────────┴─────────────────────────────────────────────╯
 app  ⎇ main*                     alt+e files   alt+g changes          × fix_tests
```

Tools the panel has no room for are behind `»`; dragged wider, it shows them.

`≡` before the panel's tabs opens the menus: what pando can do, with the key of
each, and Quit last. `F10` opens them too, outside a terminal. _Settings →
Appearance → Menu_ puts them in a row on top instead, or hides them.

The panel with the keyboard has a dark line around its tab, in the dark theme a
blue one. The bottom row says where you are, the keys that work
there, and which session waits for you the longest: a click on it, or `alt+a`,
goes there.

| Key                       | Goes to                                                             |
| ------------------------- | ------------------------------------------------------------------- |
| `alt+e`, `alt+g`          | the files, the changes; the same key again or `esc` goes back       |
| `alt+t`                   | a session by its name                                               |
| `ctrl+p`                  | anything: a file, a command, a session, a line of text              |
| `ctrl+shift+f`            | a search, `esc` goes back                                           |
| ``ctrl+` ``               | the bottom panel: shells and Problems; again closes it              |
| `ctrl+]`                  | left panel, editor groups, bottom, right panel                      |
| `ctrl+b`                  | hides the side panels, or brings them back                          |

- `⏎` on a file goes into it, a tab beside the session; `esc` there closes it and
  is back at the session.
- Inside a session every key but [pando's own chords](09-keys.md#everywhere)
  goes to its program.
- In the bottom panel each shell is a tab: ``ctrl+shift+` `` starts one,
  `ctrl+shift+↑` maximizes the panel, `ctrl+shift+m` shows Problems.
- Editor groups, as VS Code's: drag a file's or a session's tab to a group's
  edge to split it there, onto its middle or tabs to move the tab in.
  With two groups or more side by side, the very bottom of the editor
  area's middle puts it in a new row under them all.
  A file dragged from Files, or a session of the worktree in view from
  Sessions, goes the same way.
  `ctrl+\` moves the active tab into a new group on the right; the palette
  moves it into the group left, right, above or below, and maximizes a group.
  `ctrl+1`…`ctrl+9` focus group N. Adding or closing a group shares the room out
  evenly again; a double click on a divider evens the two groups beside it. A
  group whose session waits for you or failed has a red line around its tab, at
  a plan limit a yellow one, finished or flagged one in the attention color,
  pulsing until you focus it. A group left empty closes;
  one showing nothing closes with `ctrl+w` or `ctrl+d`. Each worktree keeps its
  groups, a restart too.
- Drag a tab of the left panel, such as Sessions or Changes, to the right half
  and it gets a panel there (Usage and Machines only join one); drag it back,
  or among the other tabs for its order. Its right click menu and _Move View to the Other Side_ do the same.
- A divider drags to resize. Under 80 columns the panels give the main area
  their room: `alt+e`, `alt+g` or `ctrl+0` open it over the session.
- Rest the pointer on a tab, an item of the bottom row or a session whose name is
  cut for the whole of it.

## Sessions

- A session opens as a tab in the focused editor group, before your files'
  tabs, or shows the group that has it already. Drag its tab to a group's
  edge to put it beside a file, or along the tabs to put it between files'
  (`ctrl+shift+pgup`/`pgdn` too). The `✕` it ends in under the pointer, or
  `ctrl+w`, hides it; it keeps running. A
  session on screen keeps its tab when you switch to another or open a file,
  also one a worktree switch or a restart brought back.
- `alt+n` opens a file (as `ctrl+p`), one of the worktree's sessions, a new
  session, or a resumed one; `alt+s` goes straight to a new session. The empty
  screen lists its keys; a double click past the tabs brings it up with tabs
  open.
- A session re-roots Files and Changes to its worktree; Files
  selects the file its editor shows, as for any file or change
  opened, or tab picked, behind the view in front. Scrolled into a folder,
  Files and Changes keep it on the first line.
- An app that draws images by the kitty graphics protocol (terminal-browser,
  `kitten icat`) draws them in a session and in the Terminal panel when pando
  runs in a terminal that does (Ghostty, kitty), also over SSH. Inside tmux
  that needs `set -g allow-passthrough on`. Any other terminal tells the app
  it draws none. A preset makes a browser a kind of session `alt+s` offers:
  `browser = ["terminal-browser", "open"]` under `[agents]`. An image file
  (PNG, JPEG, GIF) opened in the editor is drawn under its card there too.
- A file ctrl+clicked in a session, and an image opened over one from
  anywhere, opens in a group beside it, the keyboard staying with the session.
- Sessions lists the agents only: a terminal (`alt+s` terminal, a browser)
  is a tab and nothing more until an agent runs in it, and closing its tab
  ends it. Each session is one tab; the sessions of a worktree share its Terminal
  panel's shells, which outlive them. `alt+t` picks a session (quick open's Sessions tab: the 3 sessions you had on screen last, the previous one selected, which All lists too, over the Sessions tree with every project open), `alt+a` goes to
  the next one waiting on you. An agent started in a shell, claude typed at its prompt,
  shows its state on the tab.
- A session has one name, snake_case: `--name`, `R` in Sessions or a tab's
  Rename… gives it, and so does `/rename` inside claude, each time it changes.
  The name claude makes up for a conversation never becomes the session's; an
  unnamed one shows its terminal title. Two sessions of one project cannot
  share a name, two projects can each have a `watcher`. Claude is started and resumed with `--name`, so its prompt box and `/resume` say the
  same; a rename in pando reaches a running claude at its next start.
- Drag over a terminal to select and copy; `ctrl+f` finds in its scrollback.
- Ctrl+click a link in a terminal, as in VS Code's: a URL or an OSC 8
  hyperlink opens in a new session of terminal-browser (`terminal-browser
  open`, or the `browser` preset under `[agents]`), else in the system's
  browser when that is not installed or the terminal draws no images, a path (`app.go:12:5`, `app.ts(12,5)`,
  Python's `"x.py", line 12`) in the editor at that line. A relative path
  starts from the directory of the program in front (on Linux), else from
  the worktree; one found in neither (`go test`'s `x_test.go:42`, `rg -l`'s
  `ui/app.go`) opens the one file whose path ends in it, else quick open
  lists them. The pointer over a link underlines it. A right click on one
  offers to follow it or copy it: the URL a hyperlink hides behind its
  text, a file's path.
- The subagents a claude, codex, agy or grok session runs list under its row in
  Sessions while they work: their kind (codex: the name it gave the agent)
  and what they do. So does an agent one of its commands runs, any under
  any other (`grok -p …` from claude's shell; Linux only): its program and
  the prompt it started with. They live inside the session; a
  click on one opens the session. The pointer over one, or over its session,
  shows the model and effort it runs on: a claude, codex, grok, copilot, agy
  or gemini session, and the subagents of the first three. Above it the tip
  names the agent and its profile, `claude · work`.
- The recurring jobs a claude, copilot, grok or agy session set up for itself
  (`/loop`, `/every`, a cron) list under its row too, on `∞`: the cadence
  and the first line of the prompt, until the agent cancels them or its
  process ends.
- `p` on a project in Sessions, or its menu, pins it: Sessions keeps it on top,
  asleep or not; folded, it stays there with its worktrees and sessions hidden.

| Mark | State     | Means                                                      |
| ---- | --------- | ---------------------------------------------------------- |
| `×`  | `blocked` | waits for you: a permission or a question                  |
| `⊘`  | `limit`   | stopped at a plan limit, its plate says when it resets     |
| `⠴`  | `running` | works                                                      |
| `⠴`  | `shell`   | at its prompt, a shell command running under it (blue)     |
| `✓`  | `done`    | finished, not looked at yet                                |
| `◆`  | `flag`    | flagged to come back to (`f`), until the flag comes off    |
| `∞`  | `watch`   | between runs of a recurring job: its turns end unannounced |
| `○`  | `idle`    | at its prompt                                              |
| `◌`  | `asleep`  | stopped to free memory; opening it brings it back          |
| `✕`  | `exited`  | failed (`exit N`); a clean exit closes the session         |

One needing you has a tinted row with its status on a colored plate, pulses
until clicked (`session_highlight`) and can play a sound (`sounds`). One
asleep is grey. A claude session in a permission mode other than the one its
profile's `settings.json` starts in names it before its status: `edits`,
`plan`, `auto` or `ask`; `bypass` is not shown.

![three claude sessions, each in a worktree of its own, come to life; one finishes (✓), one waits for a yes (×), and a note on a line of the finished one's diff goes back to its agent, which acts on it](demo/tui.gif)

## Resume

After a daemon restart pando types into each session's shell what resumes
its agent: `claude --resume` with its conversation id (`claude --continue`
without one), `codex resume --last`, `opencode --continue`, `grok --continue`,
`agy --continue`. Others take one line:

```toml
[resume]
aider = ["aider", "--restore-chat-history"]
```

- A conversation still open elsewhere is not opened twice.
- A custom config dir (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GROK_HOME`) comes
  back with it.
- Scrollback is not kept, and what ran in the terminal stops, subagents
  included. `pando claude` starts claude as a Claude Code background session,
  which outlives the restart; with `claude_background` (the default) every
  resumed claude comes back that way.
- By hand: `↺` on the project or worktree under the mouse in Sessions, or _Resume_ in its menu, lists that worktree's claude conversations
  (`claude --resume`); an agent without such a list continues its last. Esc
  in the list closes the session.

![a claude conversation, pando closed and its daemon stopped; the next pando brings the session back and claude continues the same conversation](demo/resume.gif)

## Sleep

An unused session can stop to free its memory: a claude takes 300–600 MB,
its background job and its `claude attach` together.

- `z` in Sessions, or _Sleep Session_ in a session's menu, puts it to sleep;
  working, it asks first. `pando session sleep ID` too.
- After an hour it happens on its own to an agent's session idle and unused
  that long: nobody typed into it, looked at it or saw it change. Blocked,
  working, a background command running, finished but not looked at yet (`✓`),
  or running something pando would not bring back, it stays awake, and so does
  a plain shell, one with a recurring job (`∞`), which would stop with
  it, and a claude with text typed into its input box and not sent. `sleep_after` in `config.toml`, or
  _Settings → Sessions_, sets the minutes; `0` turns it off.
- Asleep (`◌`), its screen stays, its process and a claude's background job
  are stopped. A daemon restart leaves it asleep. A Terminal panel's shell
  goes with it, idle at its prompt with no job behind it.
- An agent not installed when the daemon restarts (not on its `PATH`) leaves
  its session asleep rather than `exit 1`, the conversation kept: install it,
  then open the session.
- Opening it, or a key typed into it, wakes it: the conversation is resumed
  as after a restart. A shell wakes to a new shell; a server or an editor
  that ran in it does not come back.
- codex (`resume --last`) and opencode (`--continue`) continue the latest
  conversation in the worktree: two of one in the same worktree can swap.
  An agent with nothing in `[resume]`, as gemini, is not put to sleep.

## Other machines

`hosts` in `config.toml` names ssh destinations whose pando this one follows:
`pando host add box`, or `pando set hosts '["box", "me@build.lan"]'`. Each
needs pando on its `PATH` or in `~/.local/bin`, ssh that asks nothing (a key,
a known host key), and with systemd there `loginctl enable-linger`: without
it, its pando would stop with the last ssh session.

- The Machines tab, or _Open Machines_ (`ctrl+p`), opens a page: on top every machine, `×` before one
  out of reach, `←` `→` or a click going to one, `+ add` at the end. Under them
  the machine shown: its system, pando version and sessions, _New Session_
  (`n`) and more on `m`, over its projects with their sessions, the busiest
  first, and _Add Project…_ on a host; a click on a project or session opens
  it. One out of reach says why. `esc` closes.
- _Add Machine_ (`a`, `+ add`) asks in a picker of the machines Tailscale and
  `~/.ssh/config` know, each with the pando it has; what is typed, as
  `user@host`, is added as it is through _Other ssh destination…_. One
  without pando then asks to _Install and Add_, which copies this pando to
  its `~/.local/bin`, or on another system installs this release there with
  `install.sh` (Linux and macOS; a build of your own installs nothing).
- A host whose pando is too old to follow offers _Update pando_ (`u` on
  its page): after a yes its pando becomes this one where both run the same
  system, else its newest release, and restarts there. Its sessions restart
  with it, as a local update's do.
  `pando host ls | find | add NAME [--install] | rm NAME | reconnect NAME | update NAME`;
  `find` gives each machine's system and pando. `add` and `update` with no
  name, in a terminal, ask which: `space` ticks, `i` installs pando where it
  is missing, `⏎` adds or updates those ticked.
- A new session's picker has a tab per machine reached (`⇥`): the session
  starts in the same worktree there, else in its project's checkout there:
  one with the same `origin` wherever it is, else at the same place under the
  home, made there first from this one's history
  (`pando project host DIR box`), between this machine and a host only. A
  checkout pando does not find goes in with _Add Project…_ on the host's
  Machines page.
- Files of a host's worktree lists them; they open, edit and save
  as files here do, and New File, New Folder, Rename and Delete work there.
  What changes there shows within two seconds, open files reload. Files
  dropped on Files from the desktop are copied into the selected
  folder, here or on the host; a drop to a host over `upload_limit` (10 MB)
  asks first. The bottom row shows it on its way; a click there, or `esc`
  in a list, cancels it. A host's pando older than this one has none of it: _Update
  pando_ on Machines, offered for any host reached.
- Sessions lists a host's projects among this machine's, followed by the
  host's name in its color, `offline` while it is not reached. Machines says
  why.
- _Move to box_ in a session's menu takes it there: its branch, staged and
  unstaged changes, untracked files (not ignored ones) and its claude
  conversation, which goes on there. The session here ends; its worktree stays.
- _Copy to box_ leaves it running and starts a copy there on a branch of its
  own, `feat-box`, with a fork of the conversation.
- A host's session has _Move to This Machine_ and _Copy to This Machine_.
  `pando session host ID box [--copy]`, `local` for this machine.
- Before anything stops, pando checks the other machine. It refuses, with the
  reason, when the agent is not on pando's `PATH` there, the folder is no git
  worktree or is mid-merge or mid-rebase, the project is outside the home
  directory, or its place there holds other work. It asks first when no
  sign-in is found there, ignored files (`.env`, `node_modules`) stay here,
  the project is made there, shells opened from the session stop with it or
  others in its worktree go on, the conversation cannot go along, or a
  profile's config gives way to the default one there. `--check` prints the
  same. While it moves, its row says `→ box` and it cannot be woken.
- The project goes to the same place under the home directory there; when it
  is not there, it is made from this one's history over ssh.
- A move back over a worktree changed since the session left is refused, and
  so is one that brings a file the worktree there ignores and has its own of.
- A file dropped into a host's session is copied to `~/.cache/pando/drop/<id>/`
  there, and that path is pasted. A path the host has too, one copied from
  its screen, is pasted as it is.
- Other agents move without their conversation and start afresh. Changes does
  not show a host's files yet, and a path in its session
  opens nothing on ctrl+click. Save as there writes under this machine's home,
  and Edit in $EDITOR stays off.

## Review and commit

Changes (`alt+g`) is a tree of what is staged and what is not, with a message
box over it: `⏎` stages a file, `c` goes to the message, `⏎` there commits.

`H` lists the commits on the branch, `⏎` on one opens its diff, and `H`
again goes on from there; typing filters. On a branch made from the main one
the first row, _Everything since main_, opens one diff of all the branch
committed. A single file's history is on `H` in its diff, or _Show File
History_ in the command palette.

`v` opens everything uncommitted in one tab, _Current changes_: each file under
its name, which says whether it is staged, not staged or untracked. A file
staged in part is there twice. The tab follows what an agent writes and stays on
the line you read. There, and in a commit, a click or `space` on a file's name
folds the file, _Collapse all_ beside the tabs folds them all, and `}` goes to
the next. The lines of one file stage, unstage and revert there as in its own
diff, and `O` opens it on the line.

A diff shows the changes with three lines around them and the rest as `N
hidden lines` rows: ⏎ on one or a click shows those lines in place, and they
stay shown while the tab is open; find (`ctrl+f`) looks in them too and
unfolds the one with the match. `z` shows a file's whole diff and back. `]` and
`[` (VS Code's `alt+F5`, `shift+alt+F5`) go to the next and previous
change, `}` and `{` to the next and previous file: of a commit, or of Changes
from a file's diff; a file's diff opens on its first change. The
scrollbar marks every change: green added, red deleted, yellow changed lines
(blue on the light theme); a click on a mark goes there, again to the next one
in the same cell.

| Key       | In Changes                                                 |
| --------- | ---------------------------------------------------------- |
| `⏎`       | stage or unstage the file; `o` goes into its diff          |
| `v`       | everything uncommitted in one tab, file under file         |
| `a` / `u` | stage / unstage all; `U` stages the untracked              |
| `d`       | discard the file, folder or group, after asking            |
| `c`       | focus the message box                                      |
| `↑` / `↓` | in the message box: older / newer commit messages          |
| `C`       | commit; amend, and commit and push, are in the menu (`m`)  |
| `H`       | the commits, and everything the branch changed             |
| `S`       | sync, or publish a branch with no upstream                 |

The file, folder or group under the mouse has the same at its end: `↗` opens the
file, `✕` discards, `+` stages, `−` unstages. Under a filter (`/`) all of these
take only the files it shows. The button under the message
commits, continues a merge, or with nothing to commit publishes or syncs the
branch; its `▾` amends, or commits and pushes. A file in conflict counts them
beside its tabs, `1/2 ▲ ▼`: the arrows go to the one before and after.

In a diff, `s` switches inline and side by side, and selected lines stage,
unstage or revert (`m`). Side by side, a click picks the half the cursor
moves on, and a copy holds that half's lines only. During a merge, rebase or
cherry-pick the commit continues it, with git's own message when yours is
empty.

To tell the agent what to change, press `c` on a line of a diff or on selected
ones, write a note and `⏎`. It stands under the line; `c` there again, or a
click on it, edits it, and an emptied one goes. `C` sends all the notes of the
worktree to its agent in one prompt, each with its file, line and the code, and
asks which session when there are several. An agent that waits for your answer
gets them only after you gave it one. Notes not sent yet are kept when you
close pando; _Discard Notes…_ in the diff's menu (`m`) drops them.

When a commit, push, pull or checkout fails, a window shows all it printed,
its hooks' output too, and says what became of it: a commit a hook stopped
made nothing and keeps your message. `y` copies the output, `esc` closes. An
error of one line stays in the bottom row; a click on it, or the palette's
_Show Last Error_, shows the last one again.

![a diff inline and side by side, one line reverted, the rest staged and committed, then a conflicting merge resolved and continued with git's message](demo/diff.gif)

## Usage

The Usage tab, _Open Usage_ in the palette, or a click on the limits in the bottom row, while
`usage` is on and `claude`, `codex`, `agy`, `copilot` or `grok` is installed: a
page with a group per provider (`✳` claude, `◎` codex, `✦` agy, `⬡` copilot,
`◆` grok), a line between two, and a block per sign-in in it, in your order.
Its name and its plan stand beside a line per limit window, shortest first
(claude's `5h` over `7d`): a meter (`━━━╾───`), how much is used and when it
resets. `● new sessions` marks the active profile of several. The meter turns yellow from
75% and red from 90%. A model's own allowance on the window is a `┃` on its
meter, colored as its own share is and named in the line's tip; an allowance of
some models apart has lines of its own, named after them: agy's `Gemini` and
`Claude and GPT`, copilot's `chat` and `completions` on the free plan. A
sign-in whose numbers are not current keeps the last ones, with why and how old
they are under them; with none known it says why (`paused`, `signed out`).

An agent has a sign-in per config: _default_,
each of its `[profiles]` that sets its config directory (`CLAUDE_CONFIG_DIR`,
`CODEX_HOME`), and every config pando found, by its directory without the
agent's name: `~/.claude-work` is _work_, or _.claude-work_ when a profile
already goes by _work_. A profile that sets
anything else runs on the default's sign-in and is not listed.

| Key      | Does                                                              |
| -------- | ----------------------------------------------------------------- |
| `⏎`      | new sessions of that agent start with this profile (_active_)     |
| `alt+↑↓` | move the profile among its provider's, as a drag does            |
| `a`      | `profile_switch`: `auto`, or from it back to `notify`             |
| `r`      | ask again; the daemon asks every 15 minutes on its own            |
| `esc`    | close, back to where you were                                     |

`alt+shift+↑↓`, or a drag by the heading, moves a whole group.

A profile goes by the name `[profiles]` gives it, else by its config's
directory: Usage, the profile picker, a session's row and
`pando session profile ID NAME` all say it.

The active profile is the row a new session's profile picker opens on, and
what `pando session new` starts an agent with. The picker shows each profile
as a block: its name over its plan beside a row per window, claude's `5h`
over `7d`, each a meter, the share and the reset, a model's own allowance a
`┃` on the meter, a blank between two profiles; `●` marks the
active profile, and the footer says what the selected one runs where. The
bottom row has the active profile's limits every model draws from (`5h 62%  week
31%`), yellow from 75% and red from 90%; a click opens Usage, a second one closes
it.

Once the active profile has used `profile_switch_at` percent of a limit (95),
pando looks for the one with the most room. `notify` offers it in the bottom
row, one click to take it; `auto` makes it the active one; `off` does neither.
Sessions already running stay on their profile either way. Under `auto` a
profile over the limit that you pick by hand stands until the limits are next
asked for: opening Usage, `r`, the 15-minute check, or a change of
`profile_switch` or `profile_switch_at`.

A session's row in Sessions names its profile when that is not the agent's
default and the session is not asleep; the tip of every session names it, and the
terminal's title does when it is not the default. A column too narrow for both
leaves the profile out.

_Move to Profile…_ in a session's menu moves a running claude session: the
agent ends and continues the same conversation under the other profile, whose
settings, skills and MCP servers it loads from then on. The transcript stays
where it was written, linked into the other profile's `projects/`. A profile
that has not seen the worktree asks once whether to trust it. A profile signed
in to another organization cannot reuse the conversation's earlier thinking:
claude says so, and its next answers are slower and use more tokens.

`pando session profile ID NAME [--send TEXT]` does the same from a script, and
submits TEXT once the agent is back at its prompt: how an agent moves itself
and goes on with its work.

The limits come from each agent's own service: claude's from the endpoint
Claude Code's `/usage` reads, with the sign-in each profile keeps in
`.credentials.json`, codex's from its own app-server, which renews its sign-in
as codex does, agy's from Google's Cloud Code API with the sign-in agy keeps in
the keyring, grok's from xAI's billing endpoint with `auth.json`'s key in
`GROK_HOME`, copilot's from GitHub with `GH_TOKEN` or `gh`'s sign-in (Copilot's
own is in the keyring, where pando does not look, so every copilot config shows
gh's account). pando never renews a sign-in: one that lapsed shows its last
limits as _paused_ until its agent runs again.
On macOS Claude Code and agy keep their sign-ins in the Keychain, where pando
does not look: they read _signed out_ there.

![the Usage page with claude's default and work profiles and codex, a line per limit window; the default near its weekly limit, work made the profile new sessions start with, then the profile picker with each one's room](demo/usage.gif)

## Editor

- Undo, find & replace, quick open (`ctrl+p`, recent and changed files
  first, a full path for a file anywhere, `:` line, `@` symbol, `>`
  commands; `tab` goes to Files, Sessions, the files' Text and Actions,
  `alt+⏎` on to Search), suggestions, merge-conflict _Accept_ actions.
- The cursor's line is lit faintly across the editor, as VS Code's.
- `ctrl+/` comments the line or the selection out, and a second time back in,
  in the language under the cursor (a `<script>`, a code fence); HTML, CSS
  and Markdown get a block comment.
- The gutter marks the lines changed since the file was staged, as VS Code's
  does, while you type, in a thin bar before the line numbers: `▎` green added,
  yellow modified (blue on the light theme), `▾` red where lines were deleted;
  staged changes in a darker shade until committed; the scrollbar marks them
  too, under the problems, a click on a mark going there. The change under the
  pointer widens; a click on it (or `alt+F3`, `shift+alt+F3`) opens VS Code's
  quick diff right under it, scrolling with the text: the change as a diff,
  its buttons staging it, reverting it in the editor, going to the next and
  previous; a second click on the mark or `esc` closes it. `alt+F5` goes to
  the next change.
- Indent guides as VS Code draws them: a `│` at each indent level, the block
  around the cursor's lit (`indent_guide`), a file indented by 2 spaces
  getting one every 2 cells.
- A file's folder stands at the right end of the tabs over it, its whole path
  in the tab's tip. `⋮` after it, or a right click on the tab, opens what you
  can do with the file: close it or the others, copy its path, split, find, format.
- The bottom row has the cursor's line and column (`11:6`) while you are in a
  file or its diff; a click on it goes to a line.
- `ctrl+shift+t` reopens the file closed last where its cursor was, again the
  one closed before it.
- `ctrl+shift+v`, or `Preview` at the end of the tabs, renders Markdown,
  `alt+v` beside the source.
- A file opened from Files, Search or Changes takes the preview
  tab, in italics, which the next one replaces; an edit or a double click
  (on the file or the tab) keeps it, as in VS Code.
- Code folds by indentation: `▾` beside every block while the pointer is
  over the line numbers, a click (or `ctrl+shift+[` `]`) folds it
  behind `⋯`; the cursor steps over a folded block, a jump into one opens it.
- Unsaved text is kept as a draft and comes back with its tab; a file changed
  on disk is never overwritten silently.
- `ctrl+shift+i` formats, `ctrl+s` too with `format_on_save`. Go uses `gofmt`,
  a file with no `[format]` tool its language server.
- Indentation follows the file: its `.editorconfig`, else what its lines show,
  else `tab_size` and `insert_spaces`.

![quick open listing changed files, then files and lines for a word, the lines under their files on the Text tab, the Sessions tree and the commands](demo/quickopen.gif)

![a README as source, rendered in place, then both side by side scrolling together](demo/markdown.gif)

**Language servers.** `F12` definition, `shift+F12` references, `ctrl+.` code
actions, `F2` rename, `ctrl+shift+o` symbols, completions, the hover (the
pointer resting on a name, or `ctrl+k`), parameter hints as you type a call.
Go and TypeScript work once `gopls` or `typescript-language-server` is on
the `PATH`; others go in `[lsp]` and `[format]`
([06-config.md](06-config.md#language-servers-and-formatters)).

**Problems.** With `lsp_diagnostics` (on by default) a file's server starts as
the file opens, and its errors and warnings show as VS Code shows them: wavy
underlines in the editor and in a working-tree diff, the one under the cursor
in the bottom row, the one under the pointer in a tip, red or yellow names with
a count in Files and Changes, marks on a file's scrollbar. `F8` / `shift+F8` go
to the next and previous problem; `ctrl+shift+m` lists them all, worst
first, information and hints too, and keeps up while open; `ctrl+.` on a
squiggle offers its server's quick fixes. The changed files are
checked without being opened, 50 at most. A file whose server would not start
says `⚠ no diagnostics` in the bottom row (its tip says why, a click shows the server's last lines); a project with
no TypeScript of its own uses a TypeScript 7 `tsc` on the `PATH`. A daemon
started before this setting existed needs `pando stop` to know it.

![the references peek, a code action, rename and completion, answered by gopls](demo/lsp.gif)

## Settings, keys, updates

Settings live in `config.toml`, commented in the file. `ctrl+,` opens them in a
tab, its sections Appearance, Files, Git, Sessions, Usage and Modules on top
beside a search (`/`) over every setting, each a checkbox or a dropdown that
applies at once,
`pando set KEY VALUE` changes one from a shell, and every change applies live
in every attached TUI. Keys remap in its `[keys]` table, by command id
([06-config.md](06-config.md#keys)); every default key:
[09-keys.md](09-keys.md).

_Modules_ switches a whole part off, Files, Changes, Usage or Machines: its tab
or page, its keys and its commands go until it is on again.

The cursor's shape and blink are your terminal's, so set them there; an app in
a session may change them, as it would outside pando.

The daemon checks GitHub once a day (`update_check`). A newer version shows
in the bottom row; a click or `pando update` installs it, verified, for the
next start.

The icons need no font of yours: where no Nerd Font is installed, pando adds
its own to your fonts, `PandoIcons.ttf` (Linux, macOS). A terminal already open
may need a restart to pick it up. Over SSH it would land on the server, so there
a new config starts with `icons = "ascii"`; kitty, WezTerm and Ghostty bring the
icons themselves.

## CLI

Every command talks to the daemon and prints JSON, bar `session read` (text)
and `project ls` (paths); `pando help` lists them.

```sh
wt=$(pando ws new feat-x --project . | jq -r .path)  # a new worktree
pando session new --agent claude --ws "$wt" --name fix --wait
pando session send fix 'fix the failing test' --wait
pando session wait fix --until blocked --timeout 60000
pando session read fix --lines 120
pando call METHOD '{"json":"params"}'                # raw API
```

`pando FILE:LINE:COL` opens the project holding FILE with the file at that
place, as compilers print it; `pando open FILE:LINE:COL` shows it in the
TUIs already open.

`--wait` blocks until the session is idle, blocked or exited, so nothing
polls. The API covers sessions, workspaces, projects and settings; diffs and
commits are git's. A session gets `PANDO_SESSION`, so an agent inside one can
drive pando too: `pando skill` prints [the agent guide](../skills/pando/SKILL.md).
Inside one, a pando terminal's shell too, `pando` and `pando DIR` refuse to
open a second TUI in the first; `pando FILE[:LINE]` opens the file in it.

## Instances

`pando --instance work` opens a separate pando: a daemon, projects and
sessions of its own, the same `config.toml` and data directory. The first
start creates it; the bottom row names it.

```sh
pando --instance work                # the TUI, in instance work
pando --instance work session ls     # any command, in it
pando instance ls                    # every instance, running or stopped
pando --instance work stop
```

A session's own `pando` commands reach the instance it runs in;
`--instance default` reaches the default one. `PANDO_INSTANCE=work` does
what `--instance work` does, except inside a session, whose
`PANDO_RUNTIME_DIR` wins. To forget an instance, stop it and remove
`~/.config/pando/instances/work`.

## Files

| Path                                       | Holds                                     |
| ------------------------------------------ | ----------------------------------------- |
| `$XDG_RUNTIME_DIR/pando/`                  | `pando.sock`, `daemon.log`                |
| `~/.config/pando/config.toml`              | settings, agent presets                   |
| `~/.config/pando/state.json`               | projects, open editors, session specs     |
| `~/.local/share/pando/worktrees/`          | worktrees created by pando                |
| `~/.local/share/pando/drafts/`             | unsaved editor text                       |
| `~/.local/share/pando/usage-2.json`        | the limits last measured                  |
| `$XDG_RUNTIME_DIR/pando/instances/NAME/`   | instance NAME's socket and log            |
| `~/.config/pando/instances/NAME/`          | instance NAME's `state.json`              |

On macOS the config lives in `~/Library/Application Support/pando`.
`PANDO_RUNTIME_DIR`, `PANDO_CONFIG_DIR` and `PANDO_DATA_DIR` override them.
