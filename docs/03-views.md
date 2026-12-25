# Views

What each view of the panel shows and does, and where its code lives. Screen
geometry is in [02-ui-layout.md](02-ui-layout.md).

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

The Terminal is a panel of its own under the main area
([Terminal](#terminal)). A row does what `⏎` does on a click; everything else
is a key, and the menu a right click or `m` opens. `?` lists a view's keys
(`hotkeys`), and the status row the first few. `/` or `ctrl+f` filters a list
(`startFilter`) from a line over it.

## Files

A host's worktree (`box:/path`) lists through its pando (`hostNodes`,
`fs.list`): a folder's first read holds the frame for one round trip, then
each tick reads the folders on screen and those of open host files again off
the UI loop (`relist`), so what an agent there writes shows, and an open file
reloads by the time and size listed (`hostStamp`). Its files
open and save as this machine's (`hostFile`, `fs.read`, `buffer.saveThere`,
`fs.write`, refused when written there since), with no language server. A
call made from the UI loop gives up after `hostWait` (`callHost`): a host the
network lost would hold the frame until ssh notices. New
File and Folder, Rename and Delete go through `fs.change` (`hostfs.go`), the
rest of the menu says it is not there yet (`hostActions`). A drop of this
machine's files (a paste of their paths, `droppedPaths`) copies them into
the selected folder (`drop`); a host's go in one tar stream over its ssh
connection (`sendFiles`, as a drop into its session), over `upload_limit`
after a yes (`askSend`). One under way is in the status row with how much
has gone (`upload`, `send`); a click there or `esc` in a list cancels it,
and what it began there is removed.

Scrolled down, the folder of the tree's first row covers that line
(`explorer.sticky`), as a project's heading does in Sessions: a click there
folds it.

The context menu (`m`, right click) follows VS Code's; groups are split by
`separator()` rows. Right click below the tree acts on the root, with Refresh
and Show Hidden Files added.

| Group     | File                                                           | Folder                                  |
| --------- | -------------------------------------------------------------- | --------------------------------------- |
| create    | New File…, New Folder… beside it                               | New File…, New Folder… inside           |
| open      | Open Containing Folder, Open with Default App, Edit in $EDITOR | Open Containing Folder, Find in Folder… |
| clipboard | Cut, Copy, Paste                                               | the same                                |
| copy      | Copy Name, Copy Path, Copy Relative Path                       | the same                                |
| change    | Duplicate…, Rename…, Delete…                                   | the same                                |
| git, view | Stage Changes, Collapse All                                    | the same                                |

- Several rows select as VS Code's (`explorer.marked`): `ctrl+click` adds or
  drops one, `shift+click` and `shift+↑↓` mark a run from the anchor; a plain
  move, click or `esc` leaves the cursor's row alone. Cut, Copy, Copy Name /
  Path / Relative Path (one a line), Delete and Stage take them all
  (`picks`, a row under a picked folder left out); the rest acts on the
  cursor's row.
- Cut `ctrl+x` / Copy `ctrl+c` keep the selection in `explorer.clip`, pando's
  own clipboard. Paste `ctrl+v` copies onto a taken name as `name copy.ext`; a move
  never replaces and falls back to copy + delete across file systems.
- A rename or a move takes the files open from it along, unsaved text too, in
  every group (`followMove`).
- Duplicate offers `main copy.go`, then `main copy 2.go` (`os.CopyFS` for a
  folder).
- Find in Folder opens Search with `dir/**`, globs escaped.
- An open folder draws a `│` under its chevron down its children, VS Code's
  indent guides (`renderIndentGuides: always`), in `whitespace`'s color; the
  active one, the selected open folder's or else the selection's parent's
  (`activeGuide`), in `indent_guide`'s. Every tree draws them so (`guides.at`):
  Search, Changes, the references peek.
- A row without children leaves its chevron's two cells blank, VS Code's
  empty twistie, so a file sits a level right of its folder's name.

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

| Group     | Notes                                                                                            |
| --------- | ------------------------------------------------------------------------------------------------ |
| Conflicts | only while conflicts exist; staging marks resolved, asks if markers remain; `UD`/`DU` ask which  |
| Staged    | `0`, dimmed, while nothing is: it and Changes stand while there is any change, but not under `/` |
| Changes   | staging it leaves conflicts alone; `U` stages the untracked ones only                            |

- `⏎` stages or unstages the file, the cursor going on to the next one of its
  group (`follow`), and folds a folder or a group; `o` goes into its diff, `O`
  into the file.
- The row under the mouse ends in buttons (`endSegs`, `buttons`), where its
  letter or count stands otherwise: `↗` the file, `✕` discard, after its
  question, `+` stage or `−` unstage. On a folder or a group they take all of
  it (`stageRow`), under a filter the files it shows (`inView`), as `a`, `u`,
  `U` and `d` do. Each runs what its key or menu runs, and its tip names it.
- `v`, _Open All Changes_, shows every uncommitted change of the repository in
  one tab, _Current changes_ ([04-preview.md](04-preview.md#several-files)).
- `d` discards after a dialog: tracked files go back to the index
  (`confirmDiscard`), untracked ones are deleted (`confirmDeleteUntracked`,
  `git.DeleteUntracked`). On a folder or the group both, the tracked first,
  then a second question for the untracked. A repository or a worktree of its
  own in there is never deleted: its folder says to do it in Files.
- The message box is there while there is something to commit, and `c` brings
  it otherwise. `⏎` in it or `C` commits what is staged (`commitWith`), during
  a merge, rebase or cherry-pick it continues that (`git.Continue`), an empty
  box with git's own message; the menu has _Commit (Amend)_ and _Commit &
  Push_. A commit, a sync or a publish under way says so in the status row.
- The button under it (`commitButton`) is that commit, its `▾` the other two;
  during a merge, rebase or cherry-pick _Continue_; with nothing to commit
  _Publish Branch_ without an upstream, or _Sync Changes 2↓ 1↑_. It is grey
  with nothing staged, while git works and in a repository not the active one,
  but still says why when clicked.
- `S` syncs, or publishes a branch with no upstream (`git.Publish`): one remote
  pushes, several open a picker, none warns.
- `↑` on the box's top line walks back through `git.Messages`, the draft
  first in `scmView.past`; `↓` on the bottom line walks forward to it.
- `H` (`commitPicker`, `git.ReadLog`) lists the commits on HEAD. On a branch
  its first row, _Everything since `main`_, opens one diff of all its commits;
  they come next, then the main branch's under its name. ⏎ goes into a commit's
  diff in the transient tab, `alt+⏎` copies its hash; `H` there or in Changes
  opens the list on the commit shown.
- With several repositories each has a heading of its own over its groups.
  Scrolled, that, the group's heading and the folder of the first row stick
  to the top (`scmView.pinned`).

## Sessions

Sessions belong to worktrees, worktrees to projects. Switching a session
re-roots Files and Changes to its worktree. The tree lists an
agent's sessions only (`harness`: started from an `[agents]` preset other
than `plainTerms`: shell, terminal, browser; or running one in its shell,
`runsAgent`); a plain terminal is its tab alone, and closing that tab ends
it (`endTerm`). The API still lists every session.

```text
 bakery-web                    ⌂ feat    a project (headRow): bold with a session awake, its checkout's branch unless main or master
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
▸ pando                           ○ 4    folded: the glyph of its most urgent session, how many it hides
▸ dotfiles                        ○ 1
                                         a run of folded ones is one tight list
   12 more projects                      the rest, all asleep or with no session (agMore), folded at each start
```

- A heading is its project's own checkout: a click or `⏎` opens it, `n` and
  Resume start in it, asking which worktree while the project has others
  (`asksWorktree`). A click on its first two cells, `space` or `←` `→` fold; the
  chevron shows there under the pointer and on a folded one.
- The tip of a session's row has what the row leaves out: the name it cuts, the
  agent with its profile, the model and the effort (`harnessOf`, `runsOn`:
  claude, codex, grok, copilot, agy, gemini), a limit's message. An agent one
  of its commands runs (`↪ grok · review the diff`, `Subagent.Agent`) names no
  profile.
- The selection follows the session on screen, however it got there
  (`noteOpened`), until the keys or a click move it.
- Lines hang each row under its project's heading, or its worktree's or
  session's row (`treeLines`): `├─`, `└─` for the last one, `│` past a level
  that goes on. In `panel_border`'s color, three cells a level.
- A worktree made from another one with a session (`Workspace.Parent`)
  hangs under it, after its sessions, its own sessions a
  level deeper (`nested`). A filter and quick open list it as any other.
- The worktrees no session runs in are one row under the rest (`agEmpty`,
  `emptyRows`), open while the one in view is among them or a filter is on.
- Nothing sorts itself: a session that starts, waits, ends or is used moves no
  row (`TestSessionsNeverSort`). `alt+a` walks what waits.

  | Level     | Order                                                        |
  | --------- | ------------------------------------------------------------ |
  | projects  | awake, on screen or pinned: the user's order (`topProjects`) |
  | the rest  | under the caption, A–Z                                       |
  | worktrees | the order git lists them                                     |
  | sessions  | when they were made (`sorted`)                               |

- The rest, every session asleep or none at all (`bare`), is a row each under
  _24 more projects_ (`agMore`), which only the user opens and folds. A
  switch into one with no session, or its last one closing, lifts it on top
  for five minutes (`pick`, `pickFor`, `lift`): a session started there keeps
  it, else it sinks back.
- One asleep opens in place on its chevron (`openInPlace`, `opened`) and goes
  on top once a session in it wakes, at its place in the order; asleep
  again, it is shut. A switch into one opens it so (`reveal`). The project
  of the session on screen stays on top, asleep or not.
- A host's projects come after this machine's on top, with a session awake,
  else A–Z with them under the caption, their heading followed by the host's
  name in its color, `offline` after it while it is not reached (`hostTag`,
  `hostColor`), and this machine's by nothing. They do not move by hand. Its
  menu has _Machine Details_.
- A new session's picker (`harnessPickerOn`) has a tab per machine reached
  (`machineTabs`); another machine's tab starts it in the same worktree there,
  else its project's checkout there, else after `project.host` makes the
  project there (`wsOn`, `startOn`), the note under the tabs saying which.
- `/` filters (`matching`): a row holding every word typed, in
  any case and without accents (`hits`), in a session's name, title and
  branch but not its agent, a worktree's branch, a project's name, its folder's and the
  branch of the checkout it holds (`searchText`). A project found brings all it holds; one under the caption
  shows there, under it. The first session found is selected (`firstHit`),
  `⏎` opens it, as a click on its name, and clears the filter (`openHit`);
  a session opened from the list, a project or worktree clicked or switched
  to, clears it too (`unfilter`); a fold keeps it.
- A session's row says its `fullName`: the name it has, else a browser's page
  title, the title its program gives the terminal, the program or the agent.
- The list is calm. While the pointer is over it or the keyboard in it, no
  project goes on top or sinks (`hold`, `kept`); they do once both left, and
  after a new session, a kill, a pin or a move. A pointer left lying over it
  counts for `pointerRest`.
- Rows that come or go above it leave the selected row on its line, or, with
  the list scrolled away from it, the first row in view (`anchor`). A list at
  its top that nobody uses stays at its top. A press within `clickGrace` of
  a change is for the row drawn there before it (`pressed`).
- Scrolled down, the heading of the tree's first row covers that line
  (`sticky`), VS Code's sticky scroll: a click there is the heading's, and a
  selection under it scrolls into view. Off while a row drags.

### Status

The daemon decides each status
([01-architecture.md](01-architecture.md#status)); Sessions
draws herdr's glyphs, one per state (`sessionGlyph`, `sessionState`; the
table is in [usage.md](usage.md#sessions)). `limit` is `idle` with
`HitLimit` (`limited`), shown as `limit` and when it resets (`limitWord`:
the time within a day, else the date), its message in the row's tip;
`done` is `idle` with
`attention`, `flag` is one the user flagged (`Flagged`, kept by the
daemon), asleep too, until the flag comes off, `watch` is `idle` with `Schedules`, whatever its `attention`; an `exited` row is a failure, shown as `exit N`.
A `Mode` (a permission mode not its profile's) goes before the status,
dimmed; `bypass` is left out.

- Rows roll up the most demanding glyph of what they hold (`groupGlyph`).
- A working `⠴` steps a braille frame every `spinStep` (150 ms), in Sessions,
  on tabs and on Machines, all in step (`stateGlyph`, `spinLater`). A plain
  shell, whose status is a guess from its output with no agent's screen to
  read, turns only with a program other than itself in front (`works`).
- A tab strip draws the glyph on an agent's tab only, one started by hand
  in a Terminal panel tab too (`runsAgent`, its `Program`):
  a shell's screen reads like an agent's, so a server's logs would show as
  working. A browser's tab draws none either: its frames read as working,
  and the page shows its own loading.
- `session_highlight` tints blocked, exited, limit, done and flag tabs (`sessionTint`),
  and their Sessions rows in the tint's soft shade, the status on a plate in
  the symbol's color; a row asleep, and a project with nothing awake, is grey;
  the tint pulses until the session is clicked or shown in the focused
  group (`pulses`); shown in another group the box of that group's tab pulses.
  The plate says `input`, `limit 15:00`, `done`, `flag` or `exit N`, bold on the pulse's beat; the
  selection and the row under the pointer keep their own background.
  `"steady"` drops the pulse, `"off"` the tint and the plate.
- The session on screen has its glyph and name on a plate in the accent
  (`button_bg`, `button_fg`), so it stands out next to the status plates.
- The row under the pointer has buttons (`buttonSeg`), nothing else moving:
  a session's profile, asleep or not, opens _Move to Profile…_ where it can move
  (`canMove`), its icon alone where the name needs the room; a project and a
  worktree start a session, `+` a new one and `↺` one that resumes
  (`startSegs`), as many as fit after the name; a project's pin
  pins or unpins it. A pinned project at rest shows its pin before a branch
  other than main or master, or a folded one's count.
- `sounds = true` plays the desktop's sound for sessions out of view
  (`cueFile`), with no player for it the terminal's bell.
- A restart brings each session's agent back
  ([01-architecture.md](01-architecture.md#resume-after-a-restart)).

### Keys

| Action         | Session                | Worktree                                            | Project                         |
| -------------- | ---------------------- | --------------------------------------------------- | ------------------------------- |
| click, `⏎`     | open                   | switch                                              | switch to its checkout          |
| `space`        | open                   | switch                                              | fold                            |
| `←→`           |                        |                                                     | fold                            |
| `x`            | kill                   | linked: delete folder, keep branch; checkout: close | close (`project.remove`)        |
| drag, `alt+↑↓` |                        |                                                     | reorder (`project.move`)        |
| `n`, `+`       | its worktree's harness | the harness (`harnessPicker`)                       | a worktree or a new one         |
| Resume, `↺`    | its worktree           | `resumePicker`                                      | its checkout                    |

- The right-click menu groups by action, rules from `menuGroups`: create
  (New Session, Resume Session, New Worktree, Add / Open Project), the row's
  own (Rename, Pin, Move Project), go to, then remove. A session's title
  menu: Rename and Flag, then Close, Sleep and Kill.
- `x` kills the sessions in the way first (`killThen`), after asking.
- _New Worktree…_ (`w`) offers a random branch (`workspace.new`).
- A worktree with two sessions or more has _Split Sessions_ in its menu
  (`splitSessions`): a group each, side by side and as wide as each other,
  the files of the groups it had in the first.
- Sessions and worktrees do not move by hand here; `session.move` and
  `workspace.move` stay for scripts, the first for the Terminal panel's tabs
  too. A project on top moves, one that waits for the user does not
  (`topProjects`).
- `p` or the menu on a project pins it, or unpins it (`togglePin`, its path
  in `spaces_pinned`): the pin holds it on top in the tree, asleep or
  not, with no copy of it elsewhere. Sessions are not pinned on
  their own; a session id left in `spaces_pinned` from before is skipped and
  dropped at the next pin.
- A folded project on top stays in its place, shut (`spaces_folded` keeps the
  folds). Nothing but a switch into it opens it; a pinned one stays shut then
  too.
- `alt+t` opens quick open on its Sessions tab (`sessionTree`), with
  `@blocked`, `@limit`, `@running`, `@shell`, `@done`, `@flag`, `@watch`, `@idle`, `@exited`, `@asleep`
  and `!agent` filters.
- `alt+a` opens the next session waiting on you (`alarms`): blocked, then
  stopped at a plan limit, then ended with an error, then finished unseen,
  the one waiting longest first in each. Each press walks on from the
  session on screen.

### Sessions and tabs

A new session runs a harness: an `[agents]` preset whose program is on the
`PATH`, `shell` and `terminal` aside (`harnesses`), then _terminal_, a `shell`
session that opens the `shell` setting. The harnesses of the three newest
sessions come first, under _recently opened_. An agent with profiles asks which
(`profilePicker`): _default_, its `[profiles.<agent>]`, then the configs the
daemon saw it run in or found (`seen_env`) that no profile sets (`profiles`),
named as in Usage (`proto.ConfigName`: `~/.claude-work` is _work_, its directory's name where
another goes by that); the choice
goes in `session.new`'s `env`. A profile is a block (`roomRows`): its name over its plan beside a row per window,
a meter, the share and the reset; one whose limits are not current has its
note's word under its plan, or the whole note with no limits known; a blank
between two. The rows under the first are `item.more`, drawn and selected with
it (`item.part`, `modal.owner`). `●` marks
the active one (`State.Active`, `item.lead`), which the picker opens on, and the
footer says what the selected one runs where, its settings in the accent color
(`runLine`, `item.detail`, `modal.foot`). The box is as tall as its rows
(`modal.fit`). A project with several worktrees asks for one first
(`worktreePicker`), _New Worktree…_ included (`sessionWorktreeMsg`).

A worktree's _Resume_ (`resumePicker`) starts one that continues a
conversation: an installed agent's `[resume_id]` without the id, which for
claude lists the worktree's conversations (`claude --resume`), else its
`[resume]`. It asks for the agent only when more than one can, then the
profile, whose config holds the conversations.

A session is one tab; shells live in the worktree's Terminal panel.

_Move to Profile…_ (`moveProfile`) shows where the daemon knows the session's
conversation, its agent has a `[resume_id]` and another profile to go to
(`canMove`): the other profiles, then `session.profile`.

## Terminal

- ``ctrl+` `` toggles the panel ([keys](09-keys.md#terminals)); a drag on its
  top edge sets its height, `terminal_height` in `state.json`.
- It holds the worktree's `terminal` agent sessions (`termOwned`), hidden from
  Sessions, whichever session is shown. One a script gave a `parent` shows there
  too and dies with that session; the panel's own have none.
- Switching sessions keeps the shell in view, switching worktrees re-attaches
  the panel (`attachTerm`); an open panel with no shell starts one
  (`ensureTerm`).
- `ctrl+f` is VS Code's terminal find (`termfind.go`): it searches
  `session.read` scrollback, scrolls a match to the middle, and searches
  again on every screen update.
- Links (`termlink.go`), in a session and in the panel: `termLinks` takes a
  screen line's OSC 8 runs, then the URLs and paths of its text
  (`textLinks`: a dot, a slash or a `:12` after it; `lineRe` the positions
  VS Code reads, `file:///a.mjs:12:5` too; a quoted path with spaces when
  a position follows it, as Python prints one). Rows whose text reaches the
  last column (`Screen.Cols`; trailing blanks do not count) run on into the
  next (`runOn`), so a wrapped path is one
  link. The disk decides on the pointer: `linkAt` resolves a path in the
  directory of the program in front (`Screen.Cwd`, from `/proc`), then the
  session's worktree (also without a diff's `a/` `b/`); one not
  there but with a line, or with a directory and an extension, is a search
  (`openQuery`: the one file ending in it, else quick open). Hover underlines it with VS Code's tip; ctrl+click
  (`followLink`) goes ahead of a mouse app, and so does a right click: its menu
  (`linkMenu`) follows it or copies the URL, a file's resolved path. A URL opens in a new session of
  the `browser` preset under `[agents]`, else of `terminal-browser open`
  (`openBrowser`); in the system's browser when that is not on `PATH`, the
  terminal draws no kitty images (`kittyOut.on`) or the worktree is on a host.

## Search

Workspace search 250 ms after the last key, capped at `maxSearchMatches`.
Engine: `rg --json --max-columns=1000 --max-columns-preview`, else `git
grep`, else `grep -rnIZ`. The results show while it runs: `runSearch`
hands over the matches so far, sorted, at once and then every
`searchBatch` (100 ms), the latest only (`waitSearch`); the selection stays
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

`alt+c` `alt+w` `alt+r` or a click on `Aa` `ab` `.*` (`toggles`) match case,
whole words, a regexp. `esc` gives the tree its place back.

A line too long for its row starts at most `matchLead` (5) cells before its
first match, which shows whole (`matchSegs`); the text around it is dimmed.
Matches are marked in `match_bg` (yellow on the light theme), their text
in `match_fg` where a theme gives one (the terminal theme), as in the
references peek.

## Quick open

`ctrl+p` (`quickopen.go`): VS Code's quick open with JetBrains' Search
Everywhere tabs in its top edge; `tab` `shift+tab` or a click go round them.
The tab's keys sit in the bottom edge (`qoHints`). It shows at once over the
files listed last (`openQuick`) and takes in the new listing once git has it
(`onFiles`); Sessions and Actions list none.

| Tab      | Lists                                                                    |
| -------- | ------------------------------------------------------------------------ |
| All      | files, commands, sessions, text; a query caps them at 8, 3, 3 and 5 rows |
| Files    | the worktree's files, the 5 opened last first                            |
| Sessions | the Sessions tree, what `alt+t` opens                                    |
| Text     | the lines holding the query under their files, counted if the tabs fit   |
| Actions  | the Command Palette, the command run last first; `ctrl+shift+p` opens it |

- Empty, All lists the recent files, up to 5 files git status lists
  (`changed`, its letter at the right, the recent and deleted ones left
  out), the sessions waiting on you (`alarms`) and the first 8 other files,
  `+ N more` going to Files for the rest (`browseAll`). A query
  orders files, commands and sessions by how well their best row holds its
  words (`wordsScore`: fuzzy's score of each word, the shorter row on a
  tie), so a session's whole name lifts the sessions over files that hold
  its letters strewn, and `⏎` runs the best; text stays last. A capped
  group ends in `+ N more`, which goes to its tab. All's commands hold every
  word of the query (`actionsFor`): the letters alone would match most.
- A separator (`.` `-` `_` `/` space) in a name matches any separator or
  none, the query's and the name's alike: `superdental` finds
  `super.dental`, `super-dental` finds `super_dental`. Names through
  `fuzzy` (`skipFuzzySeps`), so every picker and filter; Text through a regexp
  (`looseQuery`); Sessions and the Sessions tree's filter drop all but the
  space from both (`loose`), a space keeping words apart; Search stays literal.
- `:` line, `@` symbol and `path:12:5` work in All and Files only; `>` goes
  to Actions from any tab but Sessions and Text, and leaves the query.
- A full path (`/…`, `~/…`) to a file, `:12:5` after it too, lists only
  that file there, wherever it is (`pathItem`).
- A file shows by its icon and name, its folder dim after it.
- Sessions is the Sessions tree (`treeRows` with every project open), with
  no chevrons, captions or subagents: the projects with a
  session awake in their order, the rest A–Z, one with no
  session dimmed. A project is a heading with its count of
  sessions at the right, a blank row over it, the projects with no session
  a tight list; its worktrees are indented 2 under it and their sessions 4.
  Browsing, a project's worktrees with no session fold into one dim row,
  `⏎` unfolds them for this quick open with the first selected
  (`quickOpenState.unfold`); a query lists them as found. A query finds as
  the tree's filter does (`hits`, `matching`) and lights the words found
  (`wordRuns`); `@state` and `!agent` narrow the sessions, a project
  staying with those left. A session awake says its state in its glyph's
  color, an asleep one since when. `⏎` on a project goes to its checkout
  (on top, `lift`), on a worktree to it. Browsing, the last 3 sessions
  shown (`noteOpened`, not kept across restarts), the one on screen aside,
  come first under _recently opened_, each with its project › worktree in
  a column, the newest selected: with a file in front, the session behind
  it; with none, the session on screen is. Under a query the first session
  found is selected. All, browsing, lists the same 3 under _recent
  sessions_, the ones waiting on you aside; under a query it shows the
  first 3 sessions found the same way, under their projects with no blank
  between them, selected when no file is found; a project with no session
  counts as one.
- Text is `runSearch` as Search runs it: literal, any case, from 2
  characters, 150 ms after the last key (`quickTextWait`), stopped at 200
  matches (`quickTextLimit`): which 200 is up to rg's threads, `--sort=path`
  costs 7× on a miss. It lands after the selection and leaves it
  where it is. A line drops its indentation and starts `…` a little before a
  match that would not fit (`excerpt`). Text lists each file's row, its
  matches counted, and its lines under it, numbered (`byFile`); All the
  lines alone, `path:line` at the right. `alt+⏎` in All and Text hands the
  query to Search.
- The box keeps one width whatever a tab lists: 2/3 of the screen, 60 to
  120 columns.

## Usage

`usage.go`. The agents' plan limits as the daemon measured them
(`proto.Usage`, [01-architecture.md](01-architecture.md#usage)): the page asks
for nothing itself. `Model.usage` is read once (`loadUsage`), then follows the
`usage` event; opening the page and `r` call `usage.refresh`. It is a page in
the main area (`pvUsage`, [Pages](#pages)), behind its tab, the palette and
the status row while `hasUsage`: `usage` on and an account known.

A group per agent under a heading with a line (`heading`), a block per account
in it: its name over its plan, `● new sessions` at `State.Active`'s where the
agent has another, beside a line per limit (`accountLimits`): the window,
shortest first (`windowSpan`), a meter, the share and the reset. Every account
shares the columns (`usCols`), so profiles compare down the page.

```text
                                                      updated 1 minute ago
  ✳ Claude ───────────────────────────────────────────────────────────
    default  ● new sessions    5h  ━━━━━━━━╾──────    40%     2h 20m
    Max 5x                     7d  ━━━┃━━━━━━━━━━─    96%      2d 2h

    work                       7d  ━━━━━━━━━━━━━━━   100%     2d 19h
    Team 5x                    paused · its sign-in lapsed · measured 2 hours ago

  ✦ Antigravity agy ──────────────────────────────────────────────────
    default          Gemini    5h  ━━╾────────────    12%     3h 10m

    ┃ is the limit of a single model
```

The meters take the room the page has up to `usMeter` cells; where that leaves
fewer than `usMeterWide` the mark is `●` alone, and the names are cut before a
meter goes under `usMeterMin`.

- A pool (`Limit.Pool`) is a block of lines after the plan's own, named on
  its first.
- The order is the daemon's, moved by hand only: a drag (`dragTo`, `dragProfile`)
  or `alt+↑↓` (`shift`) takes a profile over the others of its agent, by the
  heading, an only account's row or `alt+shift+↑↓` (`shiftAgent`) the whole
  group over the others. A drag shows as one of a Sessions project: nothing
  moves until the release, what is held fades where it is, its name rides the
  pointer (`dragGhost`), and the line where it would land turns the accent
  (`dropOn`, `showDrag`). The release sends `state.set`'s `profile_order` and
  `agent_order` (`saveOrder`).
- A model's limit (`Limit.Model`) is a `┃` on its pool's line of the window,
  colored as its own share is, its share in the line's tip (`ticks`); with no
  such line it gets one of its own, named after the model. The picker has one
  meter per window: the plan's own limit, else the fullest pool's or model's,
  the others its ticks (`windowLimit`).
- `limitMeter` draws a line as wide as the row allows, in the profile picker
  too: `━` used, `╾` half a cell, `─` the rest; any use draws half a cell.
  `levelStyle` colors the used part from 75% and 90%, the status row's chip
  too (`usageChip`). Nothing projected: shares and resets as measured.
- `⏎` is `useProfile`: `state.set`'s `active_profile`, set here at once. `a`
  (`toggleAuto`) turns `profile_switch` to `auto` and back to `notify`.
- The status row has the limits of the active account of the agent in view,
  else the first known (`usageChip`). With an offer (`Usage.Offer`) `use NAME`
  is beside them, and a click takes it, one on the limits opening or closing
  the page (`toggleUsage`); `onUsage` flashes a new offer once, `movedProfile` a profile the daemon
  made active (`profile_switch = "auto"`).

## Pages

`page.go`. A page is a tab in the main area with no file behind it (`page`:
`body`, `key`, `mouse`, `title`, `hints`), its state in the model as there is
one of each. `openPage` keeps what it opened over (`pageBack`: the group, its
tab, the session in front, the keyboard's place) and `closePage`, `esc`, goes
back to it. `pageList` is what the pages share: rows of any height behind one
key (`pgRow`), a selection by key, which a list that changes under it keeps, the
hover and the clicks; the page's own rows over the list are its `above`.

## Machines

`machines.go`. A page in the main area (`pvMachines`, `openMachines`,
[Pages](#pages)), at most `pgMaxW` wide, _This Machine_ first, the only one
until a host is added.

- The strip on top (`strip`): every machine by name, `×` before one out of
  reach and `…` before one connecting, then `+ add`, on as many rows as they
  take; `←` `→` or a click shows one.
- The machine shown: its system, pando version, a host's home and its sessions,
  then its projects, the busiest first (`machineProjects`), each with its
  sessions under it (`sessionsByProject`; `⏎` switches to one), and
  `+ Add Project…` on a host. One not reached says why over them (`reason`:
  without the address ssh repeats). `n` starts a session in the project selected, `r`
  reconnects, `u` updates pando, `del` removes, and `m` or a right click lists
  those that apply (`moreItems`).
- `+ add` or `a` (`addMachine`) is a picker of `host.find`'s machines, each
  with the pando it has (`FoundPando`); what is typed is added as it is. An
  add that meets no pando there (`proto.NoPando`) asks to _Install and Add_
  (`onAdded`).

## Settings

`settings.go`. A page in the main area (`pvSettings`, `openSettings`,
[Pages](#pages)) over `settingsTable`; no module, and no tab in the side panels.
`ctrl+,` closes the one shown (`toggleSettings`); one opened anew starts at its
first section.

- The first row stays while the rest scrolls: the sections (`tabs`), those on
  the left giving way until the one shown fits, and the search. A line under it.
- A section's groups under their headings (`rows`), or what the search finds,
  under its sections. A row's key is its setting's label.
- The controls stand in one column (`settingsCtlX`): `[x]`, or `❯ value ⌄`,
  whose values open under it inside the page (`drawDrop`), over it where there
  is no room below.
- A change goes through `setSettings` at once, to every group: `recolor` renders
  a file beside the page in the new theme.

## Modules

`modules.go`. Files, Changes, Usage and Machines switch off in _Settings →
Modules_ ([06-config.md](06-config.md#settings)); Sessions does not. What lists
a tab, a key or a command asks `viewOn` or `pageOn`; `leaveModules` takes one
switched off while on screen away: the panel goes to Sessions, a page closes,
and Settings, where it was done, stays in front.

| Off      | Stops                                                               | Stays                                                          |
| -------- | ------------------------------------------------------------------- | -------------------------------------------------------------- |
| Files    | reading the tree                                                    | quick open, links, Search                                      |
| Changes  | polling git, unless Files, a file or a diff shows it (`polledGit`)  | diffs, gutter marks, `H`; a branch in Sessions, 30 s late      |
| Usage    | asking the services                                                 | profiles                                                       |
| Machines | looking for machines to add                                         | hosts, their sessions, moving a session between them           |

## Commands

A view's `items()` feeds its context menu. The palette (`ctrl+shift+p`, `F1`)
lists `commands()`: each view's `items()` plus `viewItems`, `settingsItems`,
`updateItems` and the editor's `keyItems`, labels prefixed "Category: ", the
last used first (`categories()`). A setting that is on is checked (✓).

`commandID` turns a label into its `[keys]` id: "Git: Checkout to…" →
`git.checkoutTo`. Renaming a label changes the id and silently breaks user
bindings ([06-config.md](06-config.md#keys), [09-keys.md](09-keys.md)):
`renamedCommands` maps the old ids to the new ones (`git.switchBranch`), and
`runCommand` the views' old names (`explorer.`, `agents.`).
