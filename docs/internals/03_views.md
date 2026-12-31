# Views

What each view shows and does, and where its code lives. Screen geometry and
dragging are in [02_ui-layout.md](02_ui-layout.md), every key in
[keybindings.md](../user/keybindings.md).

Contents: [Shape](#shape) · [Files](#files) · [Changes](#changes) ·
[Sessions](#sessions) · [Terminal](#terminal) · [Search](#search) ·
[Quick open](#quick-open) · [Usage](#usage) · [Pages](#pages) ·
[Machines](#machines) · [Settings](#settings) · [Modules](#modules) ·
[Commands](#commands)

## Shape

Every view is a struct in `internal/ui` with the same steps; copy an existing
one before inventing.

```text
lines(m, w, h) ──▶ rows(m) ──▶ l.render(w, h, n, rowFn) ──▶ screen
key(m, k), mouse(m, msg, y) ──▶ the same rows (l.at(y) for a click)
items(m) ──▶ context menu + command palette
```

| View     | Key            | File          | Rows                                                      |
| -------- | -------------- | ------------- | --------------------------------------------------------- |
| Sessions | `ctrl+0`       | `agents.go`   | project → worktree → session tree                         |
| Files    | `alt+e`        | `explorer.go` | directory tree, git decorations, problems (`probDecoFor`) |
| Changes  | `alt+g`        | `scm.go`      | message box, what is staged, what is not                  |
| Search   | `ctrl+shift+f` | `search.go`   | query boxes, matches by file                              |

- A click on a row does what `⏎` does. Everything else is a key, and in the menu
  a right click or `m` opens.
- `?` lists a view's keys (`hotkeys`), the status row the first few.
- `/` or `ctrl+f` filters a list from a line over it (`startFilter`).
- Scrolled down, a list keeps what its first row is in on top: Files the folder
  and Sessions the project (`sticky`), Changes the repository, the group and the
  folder (`scmView.pinned`). A click there is that row's.

## Files

- **Several rows** (`explorer.marked`) go together into Cut, Copy, Copy Name /
  Path / Relative Path, Delete and Stage (`picks`). The rest acts on the
  cursor's row.
- **Indent guides** (`guides.at`, `activeGuide`) are the same in Search, Changes
  and the references peek.
- **A row without children** leaves the chevron's two cells blank, so a file
  sits a level right of its folder's name.
- **Below the tree** a right click acts on the root, with Refresh and the
  dotfiles toggle added.
- **Each tick** asks every open folder for its time and reads again only those it
  moved for (`explorer.folder`); `r` reads them all.

| Group     | File                                                           | Folder                                  |
| --------- | -------------------------------------------------------------- | --------------------------------------- |
| create    | New File…, New Folder… beside it                               | New File…, New Folder… inside           |
| open      | Open Containing Folder, Open with Default App, Edit in $EDITOR | Open Containing Folder, Find in Folder… |
| clipboard | Cut, Copy, Paste                                               | the same                                |
| copy      | Copy Name, Copy Path, Copy Relative Path                       | the same                                |
| change    | Duplicate…, Rename…, Delete…                                   | the same                                |
| git, view | Stage Changes, Collapse All                                    | the same                                |

- **Cut and Copy** fill pando's own clipboard (`explorer.clip`), not the
  system's.
- **Paste** copies onto a taken name as `name copy.ext`. A move never replaces,
  and falls back to copy + delete across file systems.
- **A rename or a move** takes the files open from it along, unsaved text too,
  in every group (`followMove`).
- **Find in Folder** opens Search with `dir/**`, globs escaped.

### On a host

A host's worktree (`box:/path`) is read and changed through its pando
(`hostfs.go`).

- **Listing:** a folder's first read (`hostNodes`) holds the frame for one round
  trip. Each tick then reads the folders on screen and those of open host files
  again, off the UI loop (`relist`), so what an agent there writes shows. An
  open file reloads when its listed time or size changes (`hostStamp`).
- **Saving** (`buffer.saveThere`) is refused when the file was written there
  since. A host's file has no language server.
- **A call from the UI loop** gives up after `hostWait` (3 s, `callHost`),
  because a host the network lost would hold the frame until ssh notices.
- **Changing files:** New File and Folder, Rename and Delete work
  (`fs.change`), and so do the menu's copies of a name or path, Refresh, the
  dotfiles toggle and Collapse All. The rest says it is not there yet
  (`hostActions`).

### Dropped files

A terminal pastes a drop as paths (`droppedPaths`). Files copies them into the
selected folder (`drop`).

To a host they go in one tar stream over its ssh connection (`sendFiles`), as a
drop into its session does. Over `upload_limit` it asks first. The status row
shows how much has gone (`upload`); a click there or `esc` in a list cancels it
and removes what it began there.

## Changes

```text
  Message, ⏎ commits 1 staged       the message box, up to maxMsgLines (10) rows
            ✓ Commit           ▾    what is next, always there
 ─────────────────────────────
 Staged                         1
    README.md                   M

 Changes                        2
   ▾ internal/ui                    a tree, folders alone in one joined
   │   agents.go                M
   │   quiet.go                 U   untracked: in the same tree
```

| Group     | Notes                                                                                              |
| --------- | -------------------------------------------------------------------------------------------------- |
| Conflicts | only while there are any; staging marks resolved, asks if markers remain; `UD`/`DU` ask which      |
| Staged    | shows `0`, dimmed, while nothing is; it and Changes stand while there is any change, not under `/` |
| Changes   | staging it leaves conflicts alone; `U` stages the untracked ones only                              |

- **Row buttons** (`endSegs`) take the place of the letter or count under the
  mouse. On a folder or a group they take all of it (`stageRow`), under a
  filter only the files it shows (`inView`), as `a`, `u`, `U` and `d` do.
- **`⏎`** on a file stages or unstages it and goes on to the next one of its
  group (`follow`).
- **`v`** shows every uncommitted change of the repository in one tab
  ([04_preview.md](04_preview.md#several-files)).
- **Several repositories** each have a heading over their groups.
- **Discard** (`d`) puts tracked files back to the index (`confirmDiscard`) and
  deletes untracked ones (`confirmDeleteUntracked`), after a question for each
  kind. It never deletes a repository or a worktree of its own in there: that is
  for Files.

### Commit

- **The message box** is there while there is something to commit; `c` brings it
  otherwise.
- **A commit** takes what is staged (`commitWith`). During a merge, rebase or
  cherry-pick it continues that (`git.Continue`), with git's own message when
  the box is empty, and in a rebase always.
- **Older messages:** `↑` on the box's top line walks back through
  `git.Messages`, `↓` on the bottom line forward to the draft.
- **`S`** syncs, or publishes a branch with no upstream (`git.Publish`): one
  remote pushes, several open a picker, none warns.
- **The button** (`commitButton`) is what comes next: _Commit_ with amend and
  push in its `▾`, _Continue_ during a merge, rebase or cherry-pick, and with
  nothing to commit _Publish Branch_ or _Sync Changes 2↓ 1↑_. It is grey with
  nothing staged, while git works and in a repository not the active one, but
  says why when clicked.

`H` lists the commits on HEAD (`commitPicker`, `git.ReadLog`). On a branch its
first row, _Everything since `main`_, is one diff of all its commits; they come
next, then the main branch's. `⏎` opens a commit's diff in the transient tab,
where `H` opens the list on that commit.

## Sessions

Sessions belong to worktrees, worktrees to projects. Switching a session
re-roots Files and Changes to its worktree.

The tree lists an agent's sessions only (`harness`): started from an `[agents]`
preset other than `plainTerms` (shell, terminal, browser), or running an agent
in its shell (`runsAgent`). A plain terminal is its tab alone, and closing that
tab ends it (`endTerm`). The API still lists every session.

```text
 ● bakery-web                  ⌂ feat    a project (headRow): bold with a session awake, its checkout's branch unless main or master
 ├─ ⠴ cart_badge              running    a session (sessRow): glyph, name, its state in a word or since when
 │  ├─ ↪ Explore · Trace tabs           a subagent it runs (agSub): ↑↓ walk past it, a click is its session's
 │  └─ ∞ */5 * * * * · Check CI         a recurring job its agent set up (agSub, job)
 ├─ ○ order_history   rocket      13h    the profile it runs in, unless its agent's default or it is asleep (profileOf)
 ├─ ⎇ fix/slow-search                    a linked worktree, after the checkout's sessions
 │  ├─ ◌ slow_search               4d
 │  └─ ⎇ fix/slow-tests                  a worktree made from it (nested)
 │     └─ ○ claude                 2m
 └─ 2 more worktrees                     the ones nothing runs in, one row (agEmpty)
                                         a blank between projects (withGaps)
 ▸ pando                          ○ 4    folded: the glyph of its most urgent session, how many it hides
 ▸ dotfiles                       ○ 1
                                         a run of folded ones is one tight list
   12 more projects                      the rest, all asleep or with no session (agMore), folded at each start
```

### Rows

- **A project's heading** is its own checkout: a click or `⏎` opens it, one on
  its first three cells folds it. The dot its tree starts at (`treeLines`) gives
  way to the fold arrow under the pointer; folded, it has only the arrow. In
  Ghostty the line runs into the dot, a U+F5F6 it draws itself (`askTerminal`).
- **A worktree made from another one** with a session (`Workspace.Parent`) hangs
  under it, after its sessions (`nested`). A filter and quick open list it as
  any other.
- **Worktrees no session runs in** are one row (`agEmpty`), open while the one
  in view is among them or a filter is on.
- **A session's name** (`fullName`) is its own, else a browser's page title, its
  terminal's title, the program or the agent. The tip has what the row leaves
  out (`sessionTip`): the whole name, model and effort (`runsOn`: claude, codex,
  grok, copilot, agy, gemini), the profile with its plan and limits
  (`profileTip`), a limit's message.
- **The selection** follows the session on screen, however it got there
  (`noteOpened`), until the keys or a click move it.

### Order

Nothing sorts itself: a session that starts, waits, ends or is used moves no row
(`TestSessionsNeverSort`).

| Level     | Order                                                                     |
| --------- | ------------------------------------------------------------------------- |
| projects  | on top while awake, on screen or pinned: the user's order (`topProjects`) |
| the rest  | under a caption only the user opens and folds (`agMore`), A–Z, a row each |
| worktrees | the order git lists them                                                  |
| sessions  | when they were made (`sorted`)                                            |

- **A project with no session** goes on top for five minutes when a switch goes
  into it or its last session closes (`pickFor`, `lift`). A session started
  there keeps it, else it sinks back.
- **One asleep** opens in place, on its chevron or by a switch into it
  (`openInPlace`, `reveal`). It goes on top once a session in it wakes; asleep
  again, it is shut.
- **A pin** (`togglePin`, `spaces_pinned`) holds a project on top, asleep or
  not. Sessions are not pinned on their own.
- **A folded project** on top stays in its place (`spaces_folded`). Only a
  switch into it opens it, and a pinned one stays shut then too.
- **A project on several machines** (`leads`) is one heading where the first of
  them lists, over what it has on this machine. Each host is a dot further down
  its line (`agMachine`), after a dashed row (`agLink`), and folds on its own
  (`machineKey`). It is on top with any of them; its pin and fold go for all.
  The same project is one with the same `origin`, or with the same place under
  the home directory where either has none.
- **A host's tree lines** are in its color (`hostColor`), under a project it
  shares and under its own.
- **A host's other projects** come after this machine's, on top and under the
  caption alike. Both rows name the project, then the host and `offline` while
  it is not reached (`headRow`): `pando │ beast`. They do not move by hand.

The list is calm while it is in use:

- **Nothing goes on top or sinks** while the pointer is over it or the keyboard
  in it (`hold`), until both left or the user starts, kills, pins or moves
  something. A pointer left lying there counts for `pointerRest` (10 s).
- **Rows that come or go above** leave the selected row on its line, or the
  first row in view when the list is scrolled away from the selection
  (`anchor`).
- **A press within `clickGrace`** (150 ms) of a change is for the row drawn
  there before it (`pressed`).

### Filter

`/` keeps the rows holding every word typed, whatever the case, accents and
separators (`matching`, `hits`).

- **Searched** (`searchText`) are a session's name, title and branch, not its
  agent; a worktree's branch; a project's name, its folder's and its checkout's
  branch.
- **A project found** brings all it holds.
- **The first session found** is selected (`firstHit`), and `⏎` opens it.
  Opening or switching clears the filter (`unfilter`), a fold keeps it.

### Status

The daemon decides each status
([01_architecture.md](01_architecture.md#status)). Sessions draws one glyph per
state (`sessionGlyph`, `sessionState`); the table is in
[sessions.md](../user/sessions.md). Some states stand on more than the status:

| State    | Is                                 | Notes                                    |
| -------- | ---------------------------------- | ---------------------------------------- |
| `limit`  | `idle` with `HitLimit` (`limited`) | says when it resets (`limitWord`)        |
| `done`   | `idle` with `attention`            |                                          |
| `flag`   | flagged by the user (`Flagged`)    | asleep too, until the flag comes off     |
| `watch`  | `idle` with `Schedules`            | whatever its `attention`, unless flagged |
| `exited` | a failure                          | shown as `exit N`                        |

- **A folded project** shows the most demanding glyph of what it holds
  (`groupGlyph`).
- **A permission mode** (`Mode`) not its profile's stands before the status,
  except `bypass`.
- **Grey** is a session asleep, and a project with nothing awake.
- **The spinner** (`stateGlyph`, `spinStep`) turns in step everywhere. A plain
  shell's turns only with a program other than itself in front (`works`),
  because its status is a guess from its output.
- **Tabs:** only an agent's tab draws the glyph, one started by hand in a
  Terminal panel tab too (`runsAgent`). A shell's screen and a browser's frames
  read as an agent's, so a server's logs would show as working.
- **The tint** (`session_highlight`, `sessionTint`) marks blocked, exited,
  limit, done and flag, on tabs and in Sessions, where the status stands on a
  plate. It pulses until the session is clicked or shown in the focused group
  (`pulses`). A tab has one while the session works too (`tabTint`).
- **The session on screen** has its whole row filled in its tab's color, deeper
  (`frontTint`, `*_front_bg`), grey where the state has none, after a `▎` bar.
  The fill says the state, so all its text is in the text's own color, with no
  plate. The selection and the pointer leave it as it is.
- **Sound** (`sounds`, `cueFile`): the desktop's, for sessions out of view; the
  terminal's bell with no player for it.
- **Row buttons** (`buttonSeg`) show under the pointer, nothing else moving: a
  session's flag (`flagButton`), which may cut its name, and its profile (_Move
  to Profile…_), new and resume on a project and a worktree (`startSegs`), a
  project's _Move Sessions to Profile…_ (`moveProfiles`), and its pin. At rest
  too: a pinned project's pin, and the flag of a session whose state is not
  `flag`.

### Keys

| Action         | Session                | Worktree                                            | Project                                                                      |
| -------------- | ---------------------- | --------------------------------------------------- | ---------------------------------------------------------------------------- |
| click, `⏎`     | open                   | switch                                              | switch to its checkout                                                       |
| `space`        | open                   | switch                                              | fold                                                                         |
| `←→`           |                        |                                                     | fold                                                                         |
| `x`            | kill                   | linked: delete folder, keep branch; checkout: close | close (`project.remove`)                                                     |
| drag, `alt+↑↓` |                        |                                                     | reorder (`project.move`)                                                     |
| `n`, `+`       | its worktree's harness | the harness (`harnessPicker`)                       | its checkout; with other worktrees, asks which or a new one (`asksWorktree`) |
| Resume, `↺`    | its worktree           | `resumePicker`                                      | its checkout                                                                 |

- **The menu's groups** go by action (`menuGroups`): create, the row's own, go
  to, then remove.
- **`x`** kills the sessions in the way first (`killThen`), after asking.
- **`w`** offers a random branch (`workspace.new`).
- **_Split Sessions_** (`splitSessions`) gives a worktree's sessions a group
  each, side by side. The files of the groups it had go to the first.
- **Moving by hand:** only a project on top moves. Sessions and worktrees never
  do here; `session.move` and `workspace.move` stay for scripts, the first for
  the Terminal panel's tabs too.
- **`alt+a`** opens the next session waiting on you (`alarms`): blocked, limit,
  exited, then done, the one waiting longest first in each. One that is only
  flagged is not among them, as opening it does not take the flag off.

### Sessions and tabs

A session is one tab; shells live in the worktree's Terminal panel. A new one
asks for:

1. **The worktree** (`worktreeMenu`), in a project with several, a new one
   included.
2. **The harness** (`harnessMenu`): an installed `[agents]` preset
   (`harnesses`), the one started last first, then _terminal_, a `shell`
   session that opens the `shell` setting.
3. **The profile** (`startMenu`), only for an agent with several, but not on a
   host. The choice goes in `session.new`'s `env`. A click on the agent itself
   starts its active profile, which its row names.

- **The steps** are menus beside each other, each opened by the pointer on a row
  of the last.
- **Machines:** the harness menu ends with a menu per other machine reached
  (`reached`). There the session starts in the same worktree, else in its
  project's checkout, else after `project.host` makes the project (`wsOn`,
  `startOn`).
- **Profiles** (`profiles`) are _default_, the agent's `[profiles.<agent>]`,
  then the configs the daemon saw or found (`seen_env`) that no profile sets,
  named by `proto.ConfigName`. Their menu (`profileMenu`) draws each as a block of
  rows (`roomRows`): the ones under the first are `item.more`, selected with it.
  `●` is on the active one (`State.Active`), or in a move on the one the session
  runs in.
- **Resume** (`resumePicker`) runs an installed agent's `[resume_id]` without
  the id, which for claude lists the worktree's conversations, else its
  `[resume]`. It asks for the agent when more than one can, then for the
  profile, whose config holds the conversations.
- **_Move to Profile…_** (`moveProfile`, `session.profile`) shows where the
  daemon knows the session's conversation and its agent has a `[resume_id]` and
  another profile (`canMove`), never on a host's session, which runs with its
  own config there.

## Terminal

The panel's tabs and size are in
[02_ui-layout.md](02_ui-layout.md#terminal-panel).

- **Its shells** are the worktree's `terminal` agent sessions (`termOwned`),
  hidden from Sessions, whichever session is shown. One a script gave a `parent`
  shows there too and dies with that session; the panel's own have none.
- **Switching** sessions keeps the shell in view, switching worktrees
  re-attaches the panel (`attachTerm`).
- **`ctrl+f`** (`termfind.go`) searches `session.read` scrollback, again as the
  screen updates, after a pause (`refindPause`).

### Links

`termlink.go`, in a session and in the panel.

- **What is a link** (`termLinks`): OSC 8 runs, then the URLs and paths in the
  text (`textLinks`), with the positions VS Code reads (`lineRe`). A path with
  spaces counts only quoted and with a position after it, as Python prints one.
- **Wrapped lines:** a row whose text reaches the last column runs on into the
  next (`runOn`), so a wrapped path is one link.
- **The disk decides**, under the pointer (`linkAt`): first the directory of the
  program in front (`Screen.Cwd`, from `/proc`), then the session's worktree,
  also without a diff's `a/` `b/`. A path not there, but with a line, or with a
  directory and an extension, is a search (`openQuery`): the one file ending in
  it, else quick open.
- **A ctrl+click and a right click** on a link go ahead of a mouse app
  (`followLink`, `linkMenu`).
- **Buttons** (`linkbar.go`) with the menu's actions come up over a link the
  pointer rests on, in place of a tip and as long as one. They stay while the
  pointer is on them.
- **A URL** (`openBrowser`) opens in a new session of the `browser` preset under
  `[agents]`, else of `terminal-browser open`. It goes to the system's browser
  when that is not on `PATH`, the terminal draws no kitty images or the worktree
  is on a host.

## Search

Workspace search, 250 ms after the last key, capped at `maxSearchMatches`
(2000). The engine is `rg --json --max-columns=1000 --max-columns-preview`, else
`git grep`, else `grep -rnIZ`. A line of its output over 4 MiB (`maxSearchOut`),
a minified file's, is left out and the count gets its `+`. The results show
while it runs, every `searchBatch` (100 ms, `runSearch`), the selection staying
on its line.

```text
❱ println                 Aa ab .*   the query and its switches; what is on is filled
──────────────────────────────── ▾   the end opens include and exclude, as ctrl+i
 include ❱ e.g. *.ts, src/**
 exclude ❱ e.g. **/dist
 37 results in 14 files     tree  ✕   what it found or what went wrong; a tree or a list, clear
───────────────────────────────────
 ▾ main.go cmd                    1   a file, its folder, its matches
     12 println("hello world")        the line's number; ⏎ opens with the match selected
 ▾ app.go internal/ui             3
```

- **`esc`** gives the tree its place back.
- **A line too long** for its row starts just before its first match, which
  shows whole (`matchSegs`, `matchLead`). Matches wear `match_bg`, and
  `match_fg` where a theme gives one.

## Quick open

`ctrl+p` (`quickopen.go`), a box of one width whatever its tab lists: 2/3 of the
screen, 60 to 120 columns.

| Tab      | Lists                                                                    |
| -------- | ------------------------------------------------------------------------ |
| All      | files, commands, sessions, text; a query caps them at 8, 3, 3 and 5 rows |
| Files    | the worktree's files, the 5 opened last first                            |
| Sessions | the Sessions tree, what `alt+t` opens                                    |
| Text     | the lines holding the query under their files, counted if the tabs fit   |
| Actions  | the Command Palette, the command run last first; `ctrl+shift+p` opens it |

- **It shows at once** over the files listed last (`openQuick`) and takes in the
  new listing once git has it (`onFiles`). Over 20 000 files leave out untracked
  ones first. What `⏎` opens takes the keyboard.
- **Separators** (`.` `-` `_` `/` space) match any other or none, in the query
  and the name alike: `superdental` finds `super.dental`. That holds for every
  picker and filter (`skipFuzzySeps`), Text (`looseQuery`) and Sessions, where a
  space still parts words (`loose`). Search stays literal.
- **`:` line, `@` symbol and `path:12:5`** work in All and Files only. `>` goes
  to Actions from any tab but Sessions and Text.
- **A full path** (`/…`, `~/…`) to a file lists only that file, wherever it is
  (`pathItem`).

### All

- **Empty** (`browseAll`): the recent files, up to 5 that git status lists, the
  sessions waiting on you, the last 3 shown, and the first 8 other files.
- **A query** orders files, commands and sessions by their best row
  (`wordsScore`), so a session's whole name lifts the sessions over files that
  hold its letters strewn. Text stays last. `⏎` runs the best.
- **A capped group** ends in `+ N more`, which goes to its tab.
- **Commands** must hold every word of the query (`actionsFor`): the letters
  alone would match most.

### Sessions tab

The Sessions tree with every project open (`sessionTree`, `treeRows`), without
chevrons, captions or subagents.

- **Browsing**, the last 3 sessions shown come first (`recentSessions`, not kept
  across restarts), without the one on screen. With a file in front the newest
  is selected, the session behind it; with none, the session on screen is.
- **A project's worktrees with no session** fold into one row while browsing,
  which `⏎` unfolds for this quick open. A query lists them as found.
- **A query** finds as the tree's filter does. `!agent` narrows the sessions,
  `@` a state of [sessions.md](../user/sessions.md)'s table (`@limit`, `@shell`).

### Text tab

- **Search:** `runSearch`, no regexp, in any case, from 2 characters, 150 ms
  after the last key (`quickTextWait`). It stops at 200 matches
  (`quickTextLimit`); which 200 is up to rg's threads, as `--sort=path` costs 7×
  on a miss.
- **Results** land after the selection and leave it where it is.
- **`alt+⏎`** in All and Text hands the query to Search.

## Usage

`usage.go`. The agents' plan limits as the daemon measured them (`proto.Usage`,
[01_architecture.md](01_architecture.md#usage)). Its tab, the palette and the
status row lead to it while `usage` is on and an account known (`hasUsage`).

The view asks no service itself. `Model.usage` is read once (`loadUsage`), then
follows the `usage` event; showing the view and `r` call `usage.refresh`.

```text
                                                      updated 1 minute ago
  ✳ Claude ───────────────────────────────────────────────────────────
    default  ● new sessions    5h  ━━━━━━━━╾──────    40%     2h 20m
    Max 5x                     7d  ━━━┃━━━━━━━━━━─    96%      2d 2h

    work                       7d  ━━━━━━━━━━━━━━━   100%     2d 19h
    Team 5x                    paused · its sign-in lapsed · measured 2 hours ago

  ✦ Antigravity agy ──────────────────────────────────────────────────
    default                    Gemini
    Starter                    5h  ━━╾────────────    12%     3h 10m

    ┃ is the limit of a single model
```

- **A line per limit** (`accountLimits`), shortest window first. Every account
  shares the columns (`usCols`), so profiles compare down the view.
- **The meter** (`limitMeter`) is in the profile menu too; any use draws at
  least half a cell. `levelStyle` colors it from 75% and 90%. Nothing is
  projected: shares and resets are as measured.
- **Its width** is up to `usMeter` (48) cells. Short of room (`usMeterWide`, 20)
  the mark of new sessions loses its words. Where a meter would go under
  `usMeterMin` (5), as in a narrow panel, an account's name and plan get a row
  over its limits (`usCols.stacked`).
- **A pool** (`Limit.Pool`) is a block of lines after the plan's own, under its
  name: a column for it would push every account's meters right.
- **A model's limit** (`Limit.Model`) is a `┃` on its pool's line of the window,
  its share in the tip. With no such line it gets one of its own,
  under the model's name.
- **The profile menu** has one meter per window: the plan's own limit, else
  the fullest pool's or model's, the others its ticks (`windowLimit`).
- **The order** is the daemon's, moved by hand only, a profile among its agent's
  or the whole group. The release of a drag sends `profile_order` and
  `agent_order` (`dragTo`, `saveOrder`).
- **`⏎`** (`useProfile`) sends `active_profile`, **`a`** (`toggleAuto`) flips
  `profile_switch` between `auto` and `notify`.
- **The status row** (`usageChip`) has the limits of the active account of the
  agent in view, else the first known; a click goes there and back. An offer
  (`Usage.Offer`) puts `use NAME` beside them, which a click takes. `onUsage`
  flashes a new offer once, `movedProfile` a profile the daemon made active.

## Pages

`page.go`. A page is a tab in the main area with no file behind it (`page`), its
state in the model as there is one of each: Settings, or a view
[out of its panel](02_ui-layout.md#panel) (`viewTab`).

- **Settings** keep what they opened over (`openPage`, `pageBack`), and `esc`,
  `closePage`, goes back to it.
- **A list in a tab** (`listTab`: Files, Changes, Search) stays in sight: what
  its rows open goes to a group beside it, a new one when there is none
  (`setPreview`, `besideList`). `⏎` takes the keyboard there (`enterPreview`).
- **`pageList`** is what Settings, Usage and Machines share: rows of any height behind one key
  (`pgRow`), a selection by key, which a list that changes under it keeps, the
  hover and the clicks.

## Machines

`machines.go`. A table of the machines, _This Machine_ first, over the projects
of the one selected.

- **A machine's row** (`machineRow`) has its system and pando version, its load
  and its sessions counted by state (`stateCounts`), or why it is not reached
  (`reason`). Short of room `machineCols` drops the system, has the load in
  percent, then drops the sessions and, in a panel, the meters; the row's tip
  has what was cut. In the narrowest panels the name is a row of its own over the
  load (`machineName`).
- **The projects** (`projectRows`) with a session awake come first, the busiest
  on top (`machineProjects`); the rest are behind a caption that counts them, as
  in Sessions.
- **The keys act on the machine of the selected row**, which the row's key names
  (`host`); Add Machine keeps the one before it. When the row goes, the
  selection moves to its machine.
- **The load** is `host.load`, asked per machine every `loadEvery` (5 s) while the
  view is on screen (`measure`), never twice at once of one machine. The
  meters stand empty until the first answer, so nothing moves when it comes; an
  error, as from a daemon older than the method, is said in their place
  (`unmeasured`).
- **One behind** (`proto.Host.Behind`) has `↑` after its name, and a row under Add
  Machine updates all of them at once (`updateHosts`).
- **The rows** are made anew after every message but a motion of the mouse
  (`laid`): what one shows hangs on the model, never on the pointer or the time.
- **Adding** (`addMachine`) picks from `host.find`'s machines, or takes what is
  typed as it is. One with no pando (`proto.NoPando`) asks to _Install and Add_
  (`onAdded`).

## Settings

`settings.go`. A [page](#pages) (`pvSettings`) over `settingsTable`; no module,
and no tab in the side panels. One opened anew starts at its first section.

- **The search** (`/`) looks through every section, its finds under their
  sections' names.
- **A dropdown** is a menu at its control, on the value it has (`use`).
- **A change** goes through `setSettings` at once, to every group: `recolor`
  renders a file beside the page in the new theme.

## Modules

`modules.go`. Files, Changes, Usage and Machines switch off in Settings
([settings.md](../user/settings.md#every-setting)); Sessions does not. What lists a tab, a
key or a command asks `viewOn`. `leaveModules` takes one switched off while on
screen away.

| Off      | Stops                                                              | Stays                                                     |
| -------- | ------------------------------------------------------------------ | --------------------------------------------------------- |
| Files    | reading the tree                                                   | quick open, links, Search                                 |
| Changes  | polling git, unless Files, a file or a diff shows it (`polledGit`) | diffs, gutter marks, `H`; a branch in Sessions, 30 s late |
| Usage    | asking the services                                                | profiles                                                  |
| Machines | looking for machines to add                                        | hosts, their sessions, moving a session between them      |

## Commands

A view's `items()` feeds its context menu. The palette (`ctrl+shift+p`, `F1`)
lists `commands()`: each view's `items()` plus `viewItems`, `settingsItems`,
`updateItems` and the editor's `keyItems`, as "Category: Command", the last used
first.

`commandID` turns a label into its `[keys]` id: "Git: Checkout to…" is
`git.checkoutTo`. Renaming a label changes the id and silently breaks user
bindings ([settings.md](../user/settings.md#keys)), so add the old one to
`renamedCommands`. `runCommand` maps the views' old names (`explorer.`,
`agents.`).
