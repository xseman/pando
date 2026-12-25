# Using pando

The user guide. Settings: [06-config.md](06-config.md); keys:
[09-keys.md](09-keys.md). A background process, the daemon, holds the sessions:
closing pando leaves them running, `pando stop` stops them.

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

Sessions is a tree: projects you added, their worktrees, and the sessions in
each worktree.

```text
app            ⌂ develop    project: pando ~/code/app, or `a` in Sessions
├─ ○ login_form      12m    session in its own checkout, idle since
├─ ⠴ cart_badge  running    session: working
├─ ⑂ feat-login             linked worktree, `w`
│  └─ × fix_tests  input    session: waits for you
└─ 2 more worktrees         the ones with no session
```

| Key      | In Sessions                                                                   |
| -------- | ----------------------------------------------------------------------------- |
| `⏎`      | open a session, or a project's own checkout                                   |
| `a`      | add a project from the folder picker                                          |
| `w`      | add a worktree to the selected project                                        |
| `n`      | start an agent or a terminal in the worktree                                  |
| `x`      | kill a session, delete a worktree or close a project                          |
| `/`      | find a project or session by words, accents and `-_./` optional; `⏎` opens it |
| `p`      | pin a project on top, or unpin it                                             |
| `alt+↑↓` | move a project, as a drag does                                                |
| `m`      | everything else, as a right click                                             |

- Deleting a worktree keeps its branch. Closing a project never removes its
  checkout.
- A worktree made from another one hangs under it, after its sessions.
- _Split Sessions_, in the menu of a worktree with two sessions or more, opens
  them side by side.

### Order of the list

- **On top**, in your order: projects with something awake, the one on screen
  and the pinned ones. One you just switched to, or whose last session closed,
  stays there for five minutes.
- **At the bottom**, A–Z under `13 more projects`: those all asleep (`◌` and a
  count) or with no session (a dimmed name).
- **Sessions** stand as you made them. One that starts working or waits for you
  does not move; `alt+a` goes to the next one that waits.
- No project goes on top or sinks while the pointer is over the list or the
  keyboard in it. A pointer left lying there counts for ten seconds.

### Start a session

Press `n`. The picker lists the installed `[agents]` presets (claude, codex,
gemini, agy, grok, opencode, …), then _terminal_, a plain shell. On a project
with several worktrees it asks for one first, or a new one.

When the agent exits, its session closes. A failure stays listed as `exit N`.

### Agent profiles

An agent with several configs, its profiles, asks which one to start with, and
shows how much of each plan is used ([Usage](#usage)). They are _default_, the
`[profiles]` in `config.toml`, and every config pando finds.

```toml
[profiles.claude]
work = ["CLAUDE_CONFIG_DIR=~/.claude-work"]
```

pando finds a config by its account file, signed in to an account no other
profile has:

| Agent   | Variable            | Account file in that directory |
| ------- | ------------------- | ------------------------------ |
| claude  | `CLAUDE_CONFIG_DIR` | `.claude.json`                 |
| codex   | `CODEX_HOME`        | `auth.json`                    |
| grok    | `GROK_HOME`         | `auth.json`                    |
| copilot | `COPILOT_HOME`      | `config.json`                  |
| gemini  | `GEMINI_CLI_HOME`   | `.gemini/google_accounts.json` |

- **Under the home directory** it looks up to three deep (gemini's two), but
  not in dependencies, caches and your own folders (`Documents`, `Downloads`,
  `go`, …). Name a config kept elsewhere in `[profiles]`.
- **On Linux** it also finds one that a running program has in the variable,
  unless it is under the temporary directory.
- The agent must be installed and have a preset in `[agents]`, which copilot
  has only once you add it.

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

- `»` holds the tabs the panel has no room for.
- `≡`, or `F10` outside a terminal, opens the menus, with the key of each item.
  _Settings → Appearance → Menu_ puts them in a row on top, or hides them.
- The bottom row says where you are, the keys that work there, and which
  session waits for you the longest. A click on it, or `alt+a`, goes there.

| Key              | Goes to                                                       |
| ---------------- | ------------------------------------------------------------- |
| `alt+e`, `alt+g` | the files, the changes; the same key again or `esc` goes back |
| `alt+t`          | a session by its name                                         |
| `ctrl+p`         | anything: a file, a command, a session, a line of text        |
| `ctrl+shift+f`   | a search, `esc` goes back                                     |
| ``ctrl+` ``      | the bottom panel: shells and Problems; again closes it        |
| `ctrl+]`         | the next of left panel, editor groups, bottom, right panel    |
| `ctrl+b`         | hides the side panels, or brings them back                    |

Inside a session every key but [pando's own chords](09-keys.md#everywhere) goes
to its program. `⏎` on a file opens it in a tab beside the session's; `esc`
there closes it and returns.

### Editor groups

- **Split a group:** drag a file's or a session's tab to its edge, or press
  `ctrl+\` for a new group on the right.
- **Move a tab:** drop it on another group's middle or tabs.
- **More tabs than fit:** the wheel over them, or `◀` `▶` at their ends, scrolls
  them; the tab in front stays in front. A tab dragged onto an arrow scrolls
  them too.
- **A row under all groups:** with two or more side by side, drop the tab at
  the very bottom of the editor area, in the middle.
- A file from Files, or a session of the worktree in view from Sessions, drags
  the same way. The command palette (`ctrl+shift+p`) moves tabs without a drag,
  and maximizes a group.
- `ctrl+1`…`ctrl+9` focus group N.
- Adding or closing a group shares the room out evenly again; a double click on
  a divider evens the two groups beside it.
- A group left empty closes; one showing nothing closes with `ctrl+w` or
  `ctrl+d`. Each worktree keeps its groups, a restart too.
- A group whose session needs you has a colored line around its tab, pulsing
  until you focus it: red when it waits or failed, yellow at a plan limit, the
  attention color when it is finished or flagged.

### Panels

- **Bottom panel:** each shell is a tab; ``ctrl+shift+` `` starts one.
- **Right panel:** drag a tab of the left panel to the right half, and back the
  same way. Usage and Machines only join a panel that is there.
- **Under 80 columns** the panels give the main area their room: `alt+e`,
  `alt+g` or `ctrl+0` open them over the session.

## Sessions

![three claude sessions in worktrees of their own: one finishes, one waits for a yes, and a note on a diff goes back to its agent](demo/tui.gif)

| Mark | State     | Means                                                      |
| ---- | --------- | ---------------------------------------------------------- |
| `×`  | `blocked` | waits for you: a permission or a question                  |
| `⊘`  | `limit`   | stopped at a plan limit, its row says when it resets       |
| `⠴`  | `running` | works                                                      |
| `⠴`  | `shell`   | at its prompt, a shell command running under it (blue)     |
| `✓`  | `done`    | finished, not looked at yet                                |
| `◆`  | `flag`    | flagged to come back to (`f`), until the flag comes off    |
| `∞`  | `watch`   | between runs of a recurring job: its turns end unannounced |
| `○`  | `idle`    | at its prompt                                              |
| `◌`  | `asleep`  | stopped to free memory; opening it brings it back          |
| `✕`  | `exited`  | failed (`exit N`); a clean exit closes the session         |

- A session that needs you has a tinted row that pulses until clicked
  (`session_highlight`), and can play a sound (`sounds`).
- A claude session names its permission mode before its status (`edits`, `plan`,
  `auto` or `ask`) when its profile's `settings.json` starts in another one.
  `bypass` is not shown.

### Session tabs

- A session opens as a tab in the focused editor group, or shows the group that
  has it already. It switches Files and Changes to its worktree.
- `ctrl+w`, or the `✕` on the tab, hides it; the session keeps running.
- `alt+n` offers a file, a session of the worktree, a new one or a resumed one;
  `alt+s` goes straight to a new session.
- `alt+t` lists the 3 sessions you had on screen last, the previous one
  selected, over the whole Sessions tree.
- A terminal or a browser (`alt+s`) is only a tab, not in Sessions, until an
  agent runs in it. Closing its tab ends it.
- The sessions of a worktree share the shells of its Terminal panel, which
  outlive them.

### Names

- A session has one name, in snake_case. Set it with `--name`, `R` in Sessions,
  _Rename…_ on its tab, or `/rename` inside claude.
- The name claude makes up for a conversation never becomes the session's. An
  unnamed session shows its terminal title.
- Two sessions of one project cannot share a name.
- A rename in pando reaches a running claude, its prompt box and `/resume`, at
  its next start.

### Subagents and recurring jobs

These list under the session's row:

- **Subagents** of claude, codex, agy and grok, while they work.
- **An agent started by one of its commands**, such as `grok -p …` from
  claude's shell. Linux only.
- **Recurring jobs** that claude, copilot, grok or agy set up for itself
  (`/loop`, `/every`, a cron), on `∞`, until the agent cancels them or its
  process ends.

Rest the pointer on a session or a subagent for a tooltip with the model and
effort it runs on; for claude it starts with the profile, `claude · work`.
gemini shows a model without an effort; opencode, and agy's subagents, show
neither. On macOS pando reads subagents, jobs and the model of claude only.

### Copy, find and links

- Drag over a terminal to select and copy. `ctrl+f` finds in its scrollback.
- Ctrl+click a link to open it, right click to follow or copy it.
- **A URL** opens in a new session of terminal-browser, or of the `browser`
  preset under `[agents]`. Without one installed, or in a terminal that draws
  no images, it opens in the system's browser.
- **A path** (`app.go:12:5`) opens in the editor at that line. A relative one
  starts from the directory of the program in front (on Linux), else from the
  worktree. When it is in neither, pando opens the one file whose path ends in
  it, else quick open lists them.
- The file, like an image opened over a session, opens in a group beside it;
  the keyboard stays with the session.

### Images in the terminal

Apps that draw images by the kitty graphics protocol (terminal-browser,
`kitten icat`) do so in a session and in the Terminal panel, and an image file
(PNG, JPEG, GIF) is drawn in the editor. That needs a terminal that draws them
(Ghostty, kitty), also over SSH. Inside tmux it also needs
`set -g allow-passthrough on`.

To have `alt+s` offer a browser, add
`browser = ["terminal-browser", "open"]` under `[agents]`.

## Resume

After a daemon restart pando types into each session's shell what resumes its
agent: `claude --resume` with its conversation id (`claude --continue` without
one), `codex resume --last`, `opencode --continue`, `grok --continue`,
`agy --continue`. Others take one line:

```toml
[resume]
aider = ["aider", "--restore-chat-history"]
```

- A conversation still open elsewhere is not opened twice.
- A custom config dir (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GROK_HOME`) comes
  back with it.
- Scrollback is not kept, and what ran in the terminal stops, subagents
  included.
- `pando claude` starts claude as a Claude Code background session, which
  outlives the restart. With `claude_background` (the default) every resumed
  claude comes back that way.
- By hand: `↺` on a project or worktree in Sessions, or _Resume_ in its menu,
  lists that worktree's claude conversations; `esc` in the list closes the
  session. An agent without such a list continues its last.

![pando closed and its daemon stopped; the next pando continues the same claude conversation](demo/resume.gif)

## Sleep

An unused session can stop to free its memory: a claude takes 300–600 MB.

- **By hand:** `z` in Sessions, which asks first when the session is working, or
  `pando session sleep ID`, which does not ask.
- **On its own:** an agent's session sleeps after an hour idle in which nobody
  typed into it, looked at it or saw it change. `sleep_after` sets the minutes;
  `0` turns it off.
- **Stays awake:** a session that is blocked, working, finished but not looked
  at yet (`✓`), or has a background command or a recurring job (`∞`). Also a
  claude with unsent text in its input box, a plain shell, and one running
  something pando would not bring back.
- **Terminal panel:** its shells sleep with the session. One that was used as
  recently, or has a server, an editor or a background job in it, keeps the
  session awake; so does any shell on macOS, where pando cannot see what runs in
  it. Sleep by hand stops a busy shell without asking.
- **Asleep** (`◌`), the session keeps its last screen, and stays asleep over a
  daemon restart.
- **Waking:** open it or type a key into it. The conversation is resumed as
  after a restart. A shell wakes to a new shell; a server or an editor that ran
  in it does not come back.
- **Not installed:** an agent missing from the daemon's `PATH` at a restart
  leaves its session asleep, the conversation kept. Install it, then open the
  session.
- **codex and opencode** continue the latest conversation in the worktree, so
  two sessions of one of them there can swap.
- An agent with nothing in `[resume]`, such as gemini, is not put to sleep.

## Other machines

pando follows the pando of other machines, its hosts, over ssh. Add one with
`pando host add box`, or on the Machines page. Each needs:

- pando on its `PATH` or in `~/.local/bin`
- ssh that asks nothing: a key, a known host key
- with systemd there, `loginctl enable-linger`; without it, its pando would
  stop with the last ssh session

Sessions lists a host's projects among this machine's, followed by the host's
name in its color, and `offline` while it is not reached.

### The Machines page

The Machines tab shows each machine with its system, pando version, projects
and sessions, and why one is out of reach.

- **Add** (`a`) lists the machines Tailscale and `~/.ssh/config` know, or takes
  `user@host`. Where pando is missing, _Install and Add_ copies this one to
  `~/.local/bin`. Another system gets this release from `install.sh` (Linux and
  macOS); a build of your own installs nothing there.
- **Update** (`u`): the pando there becomes this one, or on another system the
  newest release. It restarts, its sessions with it. One too old to follow
  needs this first.
- **From a shell:** `pando host ls`, `find`, `add`, `rm`, `reconnect` and
  `update`. In a terminal, `add` and `update` with no name ask which.

### Start a session on another machine

A new session's picker has a tab per machine (`⇥`). The session starts in the
same worktree there, else in the project's checkout there: one with the same
`origin`, wherever it is, or one made at the same place under the home
directory from this one's history. pando finds or makes such a checkout only
between this machine and a host. One it does not find you add with _Add
Project…_ on the host's Machines page.

### Files on a host

- Files lists a host's worktree; its files open, edit and save as files here
  do. New File, New Folder, Rename and Delete work there too. What changes there
  shows within two seconds.
- Files dropped from the desktop on Files are copied into the selected folder,
  here or on the host. Over `upload_limit` (10 MB) a drop to a host asks first.
  The bottom row shows the copy on its way; a click there cancels it.
- A file dropped into a host's session is copied to
  `~/.cache/pando/drop/<id>/` there, and that path is pasted.
- A host's pando older than this one has none of it: use _Update pando_ on
  Machines.
- **Not there yet:** Changes does not show a host's files, ctrl+click on a path
  in its session opens nothing, Save as writes under this machine's home, and
  Edit in $EDITOR stays off.

### Move or copy a session

- **_Move to box_** in a session's menu takes it there. The session here ends;
  its worktree stays.
- **_Copy to box_** leaves it running and starts a copy there on a branch of its
  own, `feat-box`, with a fork of the conversation.
- **Back:** a host's session has _Move to This Machine_ and _Copy to This
  Machine_.
- **From a shell:** `pando session host ID box [--copy]`, with `local` for this
  machine. `--check` prints what the move would meet.

The branch goes along, with staged and unstaged changes, untracked files and
the claude conversation. Ignored files (`.env`, `node_modules`) stay here.
Other agents start afresh, without their conversation. The project goes to the
same place under the home directory there, made from this one's history when it
is missing.

Before anything stops, pando checks the other machine:

- **It refuses** when the agent is not on pando's `PATH` there, the folder is no
  git worktree or is mid-merge or mid-rebase, the project is outside the home
  directory, or its place there holds other work. It also refuses a move back over
  a worktree changed since the session left, or over an ignored file the
  session brings its own of.
- **It asks first**, listing what applies: no sign-in is found there, ignored
  files stay here, the project has to be made there, the conversation cannot go
  along, the agent's current turn stops, shells opened from the session stop with
  it, other sessions go on in its worktree, or its profile gives way to the
  default config there.

## Review and commit

Changes (`alt+g`) is a tree of what is staged and what is not, with a message
box over it.

![a diff inline and side by side, a line reverted, the rest committed, then a merge conflict resolved](demo/diff.gif)

| Key       | In Changes                                                |
| --------- | --------------------------------------------------------- |
| `⏎`       | stage or unstage the file; `o` goes into its diff         |
| `v`       | everything uncommitted in one tab, file under file        |
| `a` / `u` | stage / unstage all; `U` stages the untracked             |
| `d`       | discard the file, folder or group, after asking           |
| `c`       | the message box; `⏎` there commits, `↑` older messages    |
| `C`       | commit; amend, and commit and push, are in the menu (`m`) |
| `H`       | the commits, and everything the branch changed            |
| `S`       | sync, or publish a branch with no upstream                |

During a merge, rebase or cherry-pick the commit continues it, with git's own
message when yours is empty, and always in a rebase. A file with conflicts
counts them beside its tabs; the arrows there go to the previous and next one.

### Read a diff

- **Hidden lines:** changes show with three lines around them. `⏎` or a click
  on a row of hidden lines shows them; find (`ctrl+f`) looks in them too. `z`
  shows the whole file and back.
- **Move:** `]` and `[` go to the next and previous change, `}` and `{` to the
  next and previous file.
- **Side by side:** `s` switches to it and back. A click picks the half the
  cursor moves on, and a copy holds that half's lines only.
- **Selected lines** stage, unstage or revert from the menu (`m`).
- **Scrollbar:** a click on a mark goes to that change.

`v` in Changes opens _Current changes_, every uncommitted file in one tab. One
staged in part is there twice. The tab follows what an agent writes and stays
on the line you read. There, and in a commit, a click on a file's name folds
the file, and `O` opens it on the line.

### History

- `H` lists the commits on the branch, typing filters them; `⏎` on one opens its
  diff.
- On a branch made from the main one the first row, _Everything since main_,
  opens one diff of all the branch committed.
- `H` in a file's diff lists that file's history.

### Notes to the agent

1. Press `c` on a line of a diff, or on selected ones, write what to change and
   press `⏎`. `c` there again edits the note; an emptied one goes.
2. Press `C` to send all the notes of the worktree to its agent in one prompt,
   each with its file, line and the code. With several sessions it asks which.

An agent that waits for your answer gets them only after you gave it one. Notes
not sent yet are kept when you close pando; _Discard Notes…_ in the diff's menu
drops them.

### When git fails

A window shows all that a failed commit, push, pull or checkout printed, its
hooks' output too. A commit that a hook stopped made nothing and keeps your
message. _Show Last Error_ in the palette brings back the last one.

## Usage

The Usage tab, or a click on the limits in the bottom row, opens a page with
the plan limits of every sign-in. It needs `usage` on and `claude`, `codex`,
`agy`, `copilot` or `grok` installed.

![the Usage page with claude's two profiles and codex, then the profile picker with each one's room](demo/usage.gif)

- **A line per limit window**, such as claude's `5h` and `7d`: how much is used
  and when it resets, yellow from 75% and red from 90%.
- **`┃` on a meter** is one model's own allowance; the line's tooltip names it.
- **Numbers not current:** the last ones stay, with why and how old they are.
  With none known it says why (`paused`, `signed out`).

| Key      | Does                                                                |
| -------- | ------------------------------------------------------------------- |
| `⏎`      | new sessions of that agent start with this profile (_active_)       |
| `alt+↑↓` | move the profile among its provider's; with `shift` the whole group |
| `a`      | `profile_switch`: `auto`, or from it back to `notify`               |
| `r`      | ask again; the daemon asks every 15 minutes on its own              |

### Profiles

- **Name:** the one `[profiles]` gives it, else its directory without the
  agent's name: `~/.claude-work` is _work_, or _.claude-work_ when a profile
  already goes by _work_.
- **Not listed:** a profile that does not set its agent's config directory, as
  it runs on the default's sign-in.
- **Active:** a new session's picker opens on it, `pando session new` starts an
  agent with it, and the bottom row shows its limits.
- **In Sessions** a claude session's row names its profile when that is not the
  default, the session is awake and there is room; its tooltip always does.
  Other agents' rows do not say theirs.

### Near a limit

Once the active profile has used `profile_switch_at` percent of a limit (95),
pando looks for the one with the most room. `profile_switch` says what then:
`notify` offers it in the bottom row, `auto` makes it the active one, `off`
does neither.

Sessions already running stay on their profile. Under `auto` a profile over the
limit that you pick by hand stands until the limits are next asked for: opening
Usage, `r`, the 15-minute check, or a change of either setting.

### Move a session to another profile

_Move to Profile…_ in a session's menu moves a running claude session. The
agent ends and continues the same conversation under the other profile, whose
settings, skills and MCP servers it loads from then on.

- The transcript stays where it was written, linked into the other profile's
  `projects/`.
- A profile that has not seen the worktree asks once whether to trust it.
- A profile signed in to another organization cannot reuse the conversation's
  earlier thinking: claude says so, and its next answers are slower and use
  more tokens.

`pando session profile ID NAME [--send TEXT]` does the same from a script, and
submits TEXT once the agent is back at its prompt. That is how an agent moves
itself and goes on with its work.

### Where the limits come from

pando asks each agent's own service with the sign-in the agent keeps
([01-architecture.md](01-architecture.md#usage)).

- **Lapsed:** pando never renews a sign-in. One that lapsed shows its last
  limits as _paused_ until its agent runs again. codex renews its own.
- **copilot** is asked with a GitHub token from the environment (`GH_TOKEN`) or
  `gh`'s sign-in, so every copilot
  config shows gh's account. Its own is in the keyring, where pando does not
  look.
- **macOS:** Claude Code and agy keep their sign-ins in the Keychain, where
  pando does not look. They read _signed out_ there.

## Editor

![quick open listing files, lines for a word, the Sessions tree and the commands](demo/quickopen.gif)

- **Quick open** (`ctrl+p`) lists recent and changed files first. It takes a
  full path for a file anywhere, `:` line, `@` symbol, `>` commands.
- **Preview tab:** a file opened from Files, Search or Changes takes one tab,
  in italics, which the next one replaces. An edit or a double click keeps it.
- **Reopen:** `ctrl+shift+t` reopens the file closed last where its cursor was.
- **Comments:** `ctrl+/` comments the selection out and back in, in the
  language under the cursor, such as a `<script>` in HTML.
- **Folding** goes by indentation: click the `▾` that shows beside a block
  while the pointer is over the line numbers.
- **Format:** `ctrl+shift+i`, and `ctrl+s` too with `format_on_save`. Go uses
  `gofmt`, a file with no `[format]` tool its language server.
- **Indentation** follows the file: its `.editorconfig`, else what its lines
  show, else `tab_size` and `insert_spaces`.
- **Drafts:** unsaved text is kept and comes back with its tab. A file changed
  on disk is never overwritten silently.
- **Merge conflicts** have _Accept_ actions.
- **Markdown:** `ctrl+shift+v`, or `Preview` at the end of the tabs, renders
  it; `alt+v` puts the rendering beside the source.

![a README as source, rendered in place, then both side by side](demo/markdown.gif)

### Changes in the gutter

A bar before the line numbers marks the lines changed since the file was
staged, as you type: green added, yellow modified (blue on the light theme),
red `▾` where lines were deleted. Staged changes have a darker shade until
committed.

A click on a mark (or `alt+F3`) opens the change as a diff right under it, with
buttons to stage it, revert it and go to the next and previous. `esc` closes
it.

### Language servers

`F12` goes to a definition, `shift+F12` lists references, `F2` renames,
`ctrl+.` offers code actions and quick fixes, `ctrl+shift+o` lists symbols, and
the pointer resting on a name (or `ctrl+k`) shows its hover. Completions and
parameter hints come as you type.

Go and TypeScript work once `gopls` or `typescript-language-server` is on the
`PATH`; others go in `[lsp]` and `[format]`
([06-config.md](06-config.md#language-servers-and-formatters)).

![the references peek, a code action, rename and completion, answered by gopls](demo/lsp.gif)

### Errors and warnings

With `lsp_diagnostics` (on by default) a file's server starts as the file
opens. Its problems show as wavy underlines, as colored names with a count in
Files and Changes, and on the scrollbar. `F8` goes to the next one,
`ctrl+shift+m` lists them all, worst first.

- The changed files are checked without being opened, 50 at most.
- `⚠ no diagnostics` in the bottom row means the file's server would not start:
  a click shows its last lines.
- A project with no TypeScript of its own uses a TypeScript 7 `tsc` on the
  `PATH`.
- A daemon started before this setting existed needs `pando stop` to know it.

## Settings, keys, updates

- **Settings** live in `config.toml`. `ctrl+,` opens them in a tab with a
  search (`/`), and `pando set KEY VALUE` changes one from a shell. A change
  applies at once in every attached TUI.
- **Keys** remap in the `[keys]` table, by command id
  ([06-config.md](06-config.md#keys)); every default key is in
  [09-keys.md](09-keys.md).
- **Modules**, a section of Settings, switches Files, Changes, Usage or Machines
  off: its tab or page, its keys and its commands.
- **Cursor:** its shape and blink are your terminal's, so set them there.
- **Updates:** the daemon checks GitHub once a day (`update_check`). A newer
  version shows in the bottom row; a click or `pando update` installs it,
  verified, for the next start.
- **Icons:** where no Nerd Font is installed, pando adds its own to your fonts,
  `PandoIcons.ttf` (Linux, macOS). A terminal already open may need a restart
  to pick it up. Over SSH the font would land on the server, so there a new
  config starts with `icons = "ascii"`; kitty, WezTerm and Ghostty bring the
  icons themselves.

## CLI

Every command talks to the daemon and prints JSON, except `session read` (text)
and `project ls` (paths); `pando help` lists them.

```sh
wt=$(pando ws new feat-x --project . | jq -r .path)  # a new worktree
pando session new --agent claude --ws "$wt" --name fix --wait
pando session send fix 'fix the failing test' --wait
pando session wait fix --until blocked --timeout 60000
pando session read fix --lines 120
pando call METHOD '{"json":"params"}'                # raw API
```

- `pando FILE:LINE:COL` opens the project holding FILE with the file at that
  place. `pando open FILE:LINE:COL` shows it in the TUIs already open.
- `--wait` blocks until the session is idle, blocked or exited, so nothing
  polls.
- The API covers sessions, workspaces, projects and settings; diffs and commits
  are git's.
- An agent inside a session can drive pando too: `pando skill` prints
  [the agent guide](../skills/pando/SKILL.md).
- Inside a session, or a pando terminal's shell, `pando` and `pando DIR` refuse
  to open a second TUI; `pando FILE[:LINE]` opens the file in the first.

## Instances

`pando --instance work` opens a separate pando: a daemon, projects and
sessions of its own, the same `config.toml` and data directory. The first
start creates it; the bottom row names it.

```sh
pando --instance work session ls     # any command, in instance work
pando instance ls                    # every instance, running or stopped
pando --instance work stop
```

- A session's own `pando` commands reach the instance it runs in;
  `--instance default` reaches the default one.
- `PANDO_INSTANCE=work` does what `--instance work` does, except inside a
  session, whose `PANDO_RUNTIME_DIR` wins.
- To forget an instance, stop it and remove `~/.config/pando/instances/work`.

## Files

| Path                              | Holds                                 |
| --------------------------------- | ------------------------------------- |
| `~/.config/pando/config.toml`     | settings, agent presets               |
| `~/.config/pando/state.json`      | projects, open editors, session specs |
| `~/.local/share/pando/worktrees/` | worktrees created by pando            |
| `~/.local/share/pando/drafts/`    | unsaved editor text                   |
| `$XDG_RUNTIME_DIR/pando/`         | `pando.sock`, `daemon.log`            |

On macOS the config lives in `~/Library/Application Support/pando`. The rest,
and the variables that move them: [06-config.md](06-config.md#files).
