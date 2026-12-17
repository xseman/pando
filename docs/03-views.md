# Views

What each sidebar view shows and does, and where its code lives. Screen
geometry is in [02-ui-layout.md](02-ui-layout.md).

Contents: [Shape](#shape) · [Explorer](#explorer) ·
[Source Control](#source-control) · [Sessions](#sessions) ·
[Terminal](#terminal) · [Search](#search) · [Quick open](#quick-open) ·
[Customizations](#customizations) · [Usage](#usage) ·
[Commands](#commands) · [Text effects](#text-effects)

## Shape

Every view is a struct in `internal/ui` with the same steps; copy an existing
one before inventing.

```text
lines(m, w, h) ──▶ rows(m) ──▶ l.render(w, h, n, rowFn) ──▶ screen
key(m, k), mouse(m, msg, y) ──▶ the same rows (l.at(y) for a click)
items(m) ──▶ context menu + command palette
```

| View           | Key            | File          | Rows                                                                         |
| -------------- | -------------- | ------------- | ---------------------------------------------------------------------------- |
| Explorer       | `ctrl+shift+e` | `explorer.go` | directory tree, git decorations, problems (`probDecoFor`)                    |
| Source Control | `ctrl+shift+g` | `scm.go`      | message box, action button, sections, drawers                                |
| Sessions       |                | `agents.go`   | project → worktree → session tree                                            |
| Search         | `ctrl+shift+f` | `search.go`   | query boxes, matches by file                                                 |
| Terminal       | ``ctrl+` ``    | `agents.go`   | shells under the editor or in a sidebar                                      |
| Customizations |                | `custom.go`   | a tab of Sessions: what one agent loads in the worktree; needs a known agent |
| Usage          |                | `usage.go`    | a tab of Sessions: the agents' plan limits by sign-in; needs `usage` on      |

A view with no key shows from its activity bar chip, its tab or the palette's
Show item.

`ctrl+f` filters a list (`startFilter`) from a framed box under the header;
Sessions' header has a search button for it.

## Explorer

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
after a yes (`askSend`). One under way is in the status bar with how much
has gone (`upload`, `send`); a click there or `esc` in a list cancels it,
and what it began there is removed.

The context menu (`m`, right click) follows VS Code's; groups are split by
`separator()` rows. Right click below the tree acts on the root, with Refresh,
Show Hidden Files and Sort by Type / Name (`explorer_sort`) added.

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
- Duplicate offers `main copy.go`, then `main copy 2.go` (`os.CopyFS` for a
  folder).
- Find in Folder opens Search with `dir/**`, globs escaped.
- An open folder draws a `│` under its chevron down its children, VS Code's
  indent guides (`renderIndentGuides: always`), in `whitespace`'s color; the
  active one, the selected open folder's or else the selection's parent's
  (`activeGuide`), in `indent_guide`'s. Every tree draws them so (`guides.at`):
  Search, Source Control (a section's files, Compare's tree), the references peek.
- A row without children leaves its chevron's two cells blank, VS Code's
  empty twistie, so a file sits a level right of its folder's name.

## Source Control

```text
 SOURCE CONTROL                repo · main
 ▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁▁   input boxes framed in input_border
 ▏Message (⏎ to commit on "main")       ▏∨▕   message box, ∨ suggest menu
 ▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔▔   accent while focused
               ✓ Commit                 ▏∨    action button
 ▾ Merge Changes                       [1]   only while conflicts exist
     main.go · both modified     src +   !
 ▾ Staged Changes                      [1]
     api.go src                  src ↶ − A   hover actions
 ▾ Changes                             [2]
 ▾ Untracked Changes                   [1]
 ───────────────────────────────────────
 ▾ Tools                              5      strip; on hover ⊟, close all drawers, for the count
 ───────────────────────────────────────
 ▸ Graph ▸ Commits ▸ File History …          drawers, drag a header to resize
```

| Section           | Notes                                                                                    |
| ----------------- | ---------------------------------------------------------------------------------------- |
| Merge Changes     | no discard; staging marks resolved, asks if markers remain; `UD`/`DU` ask keep or delete |
| Staged, Changes   | Stage All and `+` leave merge entries alone                                              |
| Changes           | a folder's `↶` runs `git checkout -- <folder>` after a dialog (`confirmDiscard`)         |
| Untracked Changes | `↶` deletes after a dialog (`confirmDeleteUntracked`, `git.DeleteUntracked`)             |

`d` runs the row's `↶`. Scrolled, the repository head and current section
header stick to the top (`scmView.pinned`).

The action button (`scmView.action`):

| State                                    | Button                                |
| ---------------------------------------- | ------------------------------------- |
| merge, rebase or cherry-pick in progress | _Continue_                            |
| anything staged, changed or conflicted   | Commit, with a `∨` menu               |
| no upstream                              | _Publish Branch_ (`push -u`); `S` too |
| ahead or behind                          | _Sync Changes_                        |
| otherwise                                | muted Commit                          |

A Commit with nothing staged is muted too, and a click on it does nothing.

- Publish (`git.Publish`): one remote pushes, several open a picker, none
  offers _Publish to GitHub_ via `gh`.
- During a merge or cherry-pick an empty box commits `MERGE_MSG`.
- The box grows to `maxMsgLines` (10). The `∨` opens `suggestMenu`
  (`git.SuggestOpts`): Generate Commit Message (`A`) and variants, then a row
  naming `commit_agent` and `commit_style` that opens them in Settings; while
  the agent writes, the box draws `scramble`.
- `↑` on the box's top line walks back through `git.Messages`, the draft
  first in `scmView.past`; `↓` on the bottom line walks forward to it.
- Drawers (`Graph`, `Commits`, `File History`, `Compare`, `Branches`,
  `Worktrees`, `Remotes`, `Stashes`, `Tags`) run one git command each
  (`git.Drawers`), File History the selected file's log, Compare its range;
  which show and their order live in `git_drawers`, open and height in
  `git_panes`.
- Drawers stack like Sessions' projects (`flipDrawer`): open ones above closed
  ones, an opened drawer on top, a closed one on top of the closed, in
  `git_drawers` order. _Collapse All Drawers_ (the strip's ⊟ or a header's
  menu; `collapseDrawers`) closes the open ones where they show; the view's
  Collapse All (`collapseAll`) closes them with the tree.
- The drawers sit under a `▾ Tools  N` strip (`toolsRow`), as Sessions' No
  Sessions: `toolsActions` take the place of N while the mouse is over the
  drawers, lingering as the header's do. Folded (`git_drawers_folded`), the
  strip is all that shows, the drawers not built nor loaded, each keeping
  whether it is open; a comparison opened unfolds them:

| On the strip or the rule over it (`hover_bg`) | Does                                                   |
| --------------------------------------------- | ------------------------------------------------------ |
| ⊟ on the strip, while one is open             | _Collapse All Drawers_ (`collapseDrawers`)             |
| a click off it                                | folds or unfolds them, as the view menu's _Fold Tools_ |
| right click                                   | the drawers' menu (`drawerMenu`)                       |

- Commits and File History show a commit's subject without its Conventional
  Commits type, its age on the right (`commitLine`).
- The rows the changes leave blank go to the open drawers with more to list
  than their height in `git_panes`, the first one first (`geometry`).
- A commit line (Graph, Commits, File History) shows its whole message, hash
  and date in a box by the mouse after `tipDelay` (`tipBox`, `git.Tip`); its
  right-click menu has _Copy Commit Message_.
- `Compare` lists, read-only, the files one git diff range changes
  (`scmView.cmp`, `git.Compare`), as a tree or a list like the changes; ⏎ on a
  file opens preview kind `cmp`. One comparison per project (`scmView.cmps`
  keeps the others while another project shows), not saved; the ✕ on the
  header (`cmpCloseX`) or its right-click menu drops it. The empty drawer's
  line and the header's menu open `comparePicker`: the refs but HEAD, or a
  revision typed into the filter, `#` dropped as GitLens takes it:

| Source                                    | Range                        |
| ----------------------------------------- | ---------------------------- |
| ⏎ or click on a commit line               | `git.CommitRange`            |
| Compare with HEAD                         | `h..HEAD`                    |
| Compare Working Tree to Here              | `h`                          |
| Select for Compare, then Compare with `s` | `s..h`                       |
| Compare `b` with… (`comparePicker`)       | `r..HEAD`                    |

## Sessions

Sessions belong to worktrees, worktrees to projects. Switching a session
re-roots Explorer and Source Control to its worktree. The tree lists an
agent's sessions only (`harness`: started from an `[agents]` preset other
than `plainTerms` — shell, terminal, browser — or running one in its shell,
`runsAgent`); a plain terminal is its tab alone, and closing that tab ends
it (`endTerm`). The API still lists every session.

```text
▾ ⠋ repo +⎇ New Worktree ⊙  project: most demanding session's glyph (· none), button (hover), its pin at the right end (hover, lit once pinned; before a folded one's count)
   ⌂ main + New Session  ↺ Resume ▥    the project's own checkout, buttons (hover; ▥ Split Sessions; one that does not fit is left out)
   ├─ ⠋ claude · fix   running ⇆ ✕     ⇆ Move to Profile where it can move, ✕ kills it (hover)
   │  ↪ Explore · Trace tabs        a subagent it runs (agSub): ↑↓ walk past, a click is its session's; its tip, and a session's, the model and effort it runs on (claude, codex, grok, copilot, agy, gemini), under the agent and its profile in the row's color (harnessOf); an agent one of its commands runs (`↪ grok · review the diff`, `Subagent.Agent`) names no profile
   │  ∞ */5 * * * * · Check CI      a recurring job its agent set up (agSub, `job`): as a subagent's row, the cadence and the prompt's first line
   └─ ○ shell            3h   idle since (shortAgo); a shell running an agent says shell, other states their word
   └─ ○ pr-737     work  2m   the profile it runs in (profileOf), only where it is not the project's usual one (usualProfile), dimmed, in a column before the status (profileSeg); its first letter with profile_initial or on a row too narrow for a name's 12 cells
   ⑂ feat/x         ✕   linked worktree, ✕ deletes it (hover)
   └─ ○ shell          idle   no Updated yet
   ▸ 2 worktrees, no session   the ones nothing runs in, in one row (agEmpty): a click, ⏎ or space opens it on them
──────────────────────────  a rule over every open heading but the first (withGaps)
▾ ○ other  ⌂ main + ↺ ⎇   work ⊙  one worktree with a session: on the heading (merged), buttons as glyphs with tips; the usual profile before the pin when it is not the default (headProfile)
   └─ ○ shell           12m
                          a blank, no rule; blanks sink what follows to the bottom edge (pinFolded)
▾ projects           24   a dim caption over the rest (bareHead), folds as a heading
▸ ◌ beratung          1   used last first (lastUsed), a tight list: every session asleep, or folded: not bold, no button, a session count
     dotfiles  + ⎇       no session (bare): dimmed, no glyph, no fold, buttons as a heading holding its checkout
▾ ◌ super.dental  ⌂ main  asleep and opened in place (opened): its sessions under it, in its place
   └─ ◌ wails-v3         3d   asleep since, all grey
▸ ⠋ templates         1   folded by hand, here though a session works
```

- A project heading holds its worktree when sessions run in one alone, a
  linked one too, and its own checkout when that is its only worktree
  (`merged`): its row goes, a click on its name or `⌂ main` or `⏎` switches
  to it. `n`, `+` and Resume start in it, but ask which worktree while the
  project has others (`asksWorktree`). A session in a second one splits them
  again.
- The worktrees no session runs in are one row under the rest (`agEmpty`,
  `emptyRows`), open while the one in view is among them or a filter is on.
- A project heading folds on a click on its chevron or `space` (`click`); a
  click elsewhere switches to its first worktree, opening it if folded. The
  project in view only selects, staying on its worktree. The chevron under
  the pointer is raised as a button, as the pin is. Chevrons are the codicon
  twisties (`icTwistyR`, `icTwistyD`) with Nerd Font icons, `▸` `▾` without.
- A project heading's pin is at its right end (`projectPin`), before the
  count of a folded one (`pinSeg`): dim under the
  pointer, lit once the project is pinned. The
  buttons after the name stop before it.
- On top go the projects with a session awake (`awake`: not asleep, or the
  one on screen) and not folded, in the project Sort's order
  (`topProjects`). A pin holds a project there, asleep or folded
  (`pinHeld`): a fold shuts it in place, and it never goes under the captions. Every other project goes under _projects_
  (`bareHead`), a row each, used last first (`lastUsed`: their newest
  session's Updated), those with no session A–Z after them: folded, every session asleep, or no session
  at all (`bare`). A switch into one of those with no session lifts it on
  top for five minutes (`pick`, `pickFor`, `lift`): a session started there
  keeps it, else it sinks back. The caption counts them.
- One asleep opens in place on its chevron (`openInPlace`, `opened`) and goes
  on top once a session in it wakes, at its place in the order; asleep
  again, it is shut. A switch into one opens it so (`reveal`). The project
  of the session on screen stays on top, asleep or not.
- A project with no session: a click or `⏎` switches to its checkout, `n`
  starts a session as on a heading.
- A host's projects are among this machine's, on top with a session awake,
  else under the _Projects_ caption, their heading followed by the host's
  name in its color, `offline` after it while it is not reached (`hostTag`,
  `hostColor`), and this machine's by nothing;
  the heading's buttons follow the tag. They do not move by hand. Grouped
  by Time or State a host's session says `@ box` before where it runs. Its
  menu has _Machine Details_.
- A new session's picker (`harnessPickerOn`) has a tab per machine reached
  (`machineTabs`); another machine's tab starts it in the same worktree there,
  else its project's checkout there, else after `project.host` makes the
  project there (`wsOn`, `startOn`), the note under the tabs saying which.
- `/` or `ctrl+f` filters (`matching`): a row holding every word typed, in
  any case and without accents (`hits`), in a session's name, title and
  branch but not its agent, a worktree's branch, a project's name, its folder's and the
  branch of the checkout it holds (`searchText`). A project found brings all it holds; one under the caption
  shows there, under it. The first session found is selected (`firstHit`),
  `⏎` opens it, as a click on its name, and clears the filter (`openHit`);
  a session opened from the list, a project or worktree clicked or switched
  to, clears it too (`unfilter`); a fold keeps it.
- A session row says its name, then its title where the name does not say
  it (`titleAfter`). A title starting with the issue key a set name ends in
  (`DEV-43739 …` for `jira-dev-43739`) takes the name's place (`keyedBy`).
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
`attention`, `watch` is `idle` with `Schedules`, whatever its `attention`; an `exited` row is a failure, shown as `exit N`.
A `Mode` (a permission mode not its profile's) goes before the status,
dimmed; `bypass` is left out.

- Rows roll up the most demanding glyph of what they hold (`groupGlyph`).
- A working `⠋` steps a braille frame every `spinStep` (100 ms), in Sessions
  and on tabs, every one in step (`spinGlyph`); `spinMsg` ticks only while one
  works, and `animations = false` stops it. A plain shell, with no screen to
  read, turns only with a program other than itself in front (`works`): its
  prompt's echo reads as running for a moment. A server printing in one
  keeps it turning, a redraw every 250 ms.
- A tab strip draws the glyph on an agent's tab only, one started by hand
  in a Terminal panel tab too (`runsAgent`, its `Program`):
  a shell's screen reads like an agent's, so a server's logs would show as
  working.
- `session_highlight` tints blocked, exited, limit and done tabs (`sessionTint`),
  and their Sessions rows in the tint's soft shade, the status on a plate in
  the symbol's color; a row asleep, and a project with nothing awake, is grey;
  the tint pulses until the session is clicked or shown in the focused
  group (`pulses`); shown in another group it pulses on that group's frame.
  The plate says `input`, `limit 15:00`, `done` or `exit N`, bold on the pulse's beat; the
  selection and the row under the pointer keep their own background.
  `"steady"` drops the pulse, `"off"` the tint and the plate.
- The session on screen has the accent's `▎` in its row's first cell and
  its name on a plate in the accent (`button_bg`, `button_fg`), so it stands
  out next to the status plates.
- `sounds = true` plays `sound_request` / `sound_done` for sessions out of
  view (`sound.go`).
- A restart brings each session's agent back
  ([01-architecture.md](01-architecture.md#resume-after-a-restart)).

### Keys

| Action         | Session                    | Worktree                                            | Project                  |
| -------------- | -------------------------- | --------------------------------------------------- | ------------------------ |
| click          | open; on screen, focus     | switch                                              | fold                     |
| `x`            | kill                       | linked: delete folder, keep branch; checkout: close | close (`project.remove`) |
| drag, `alt+↑↓` | reorder (`session.move`)   | reorder (`workspace.move`)                          | reorder (`project.move`) |
| `n`, hover btn | its worktree's harness     | the harness (`harnessPicker`)                       | a worktree or a new one  |
| Resume         | menu, header: its worktree | hover btn, menu, header (`resumePicker`)            | header: which worktree   |

- The right-click menu groups by action, rules from `menuGroups`: create
  (New Session, Resume Session, New Worktree, Add / Open Project), the row's
  own (Rename, Pin, Move), go to / view options, then remove. A session's title
  menu: Rename and Pin, then Close, Sleep and Kill.
- `x` kills the sessions in the way first (`killThen`), after asking; a
  session's or a linked worktree's `✕` (on hover, at its row's right end)
  is its `x`.
- _New Worktree…_ (`w`) offers a random branch (`workspace.new`).
- A worktree with two sessions or more has _Split Sessions_ (`▥`, hover,
  `splitSessions`): a group each, side by side and as wide as each other,
  the files of the groups it had in the first.
- Group by Project (`flat`, `flatRows`) keeps the projects as the tree has
  them and drops the worktree rows: a project's sessions in one list in
  `sessionRank`'s order, the Sort's within a state, each saying its
  worktree's last path segment before its status in that worktree's color
  (`wtColor`: the checkout in the accent, linked ones through `wtColors` in
  the project's order). A worktree no session runs in keeps its row, after
  them. A session's menu adds its worktree's _Split Sessions_ and _Delete
  Worktree…_.
- Group by State puts a line under each session (`agPlace`, `withPlaces`):
  its worktree in its color, then its project. Never selected; a click is
  its session's.
- Session reordering applies under Sort by Created + Group by Workspace only;
  a project on top's under Sort Projects Manually only.
- `p` or the menu on a project pins it, or unpins it (`togglePin`, its path
  in `spaces_pinned`): the pin holds it on top in the tree (`pinHeld`),
  folded or not, with no copy of it elsewhere. Sessions are not pinned on
  their own; a session id left in `spaces_pinned` from before is skipped and
  dropped at the next pin.
- A folded project goes under _projects_ (`spaces_folded` keeps the
  folds); unfolded, it goes back to its place on top. A pinned one folds in
  place on top, its worktrees and sessions hidden; unpinned, a folded one goes
  under _projects_. _Collapse All Groups_
  leaves the caption open.
- A session going to work (to `running`) opens its folded project
  (`unfoldRunning`); folded again while it works, it stays shut. A session
  the list did not hold yet, every one on start, opens nothing; nor does one
  in the first 30 s after a reconnect, a restarted daemon's agents coming back
  (`resumeGrace`).
- `alt+t` opens quick open on its Sessions tab (`sessionTree`), with
  `@blocked`, `@limit`, `@running`, `@shell`, `@done`, `@watch`, `@idle`, `@exited`, `@asleep`
  and `!agent` filters.
- `alt+a` opens the next session waiting on you (`alarms`): blocked, then
  stopped at a plan limit, then ended with an error, then finished unseen,
  the one waiting longest first in each. Each press walks on from the
  session on screen.

### View options

`o` or the header's sliders (`agents.viewMenu`). Filter, Sort and Group are
settings (`spaces_hide`, `spaces_sort`, `spaces_group`) read by
`listedSessions`; the projects' Sort (`spaces_project_sort`) by `projects`.

| Option              | Effect                                               |
| ------------------- | ---------------------------------------------------- |
| Filter ›            | the states shown                                     |
| Sort by Created     | creation order (`SessionSpec.Created`)               |
| Sort by Updated     | newest input, question or real work (`Updated`)      |
| Sort Projects …     | saved order, or newest session change first          |
| Group by Workspace  | the tree above                                       |
| Group by Project    | the tree, a project's sessions in one list (below)   |
| Group by Time       | `agTime` headings Today … Older; rows add the branch |
| Group by State      | Blocked … Asleep, counted; age, a line where it runs |
| Collapse All Groups | folds every project or heading                       |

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
(`modal.fit`). A project's `+` asks for its worktree first
(`worktreePicker`), _New Worktree…_ included (`sessionWorktreeMsg`). The `+`
follows the name of the row under the pointer, or of the selected one while
Sessions has the keyboard (`agents.actions`).

A worktree's _Resume_ (`resumePicker`) starts one that continues a
conversation: an installed agent's `[resume_id]` without the id, which for
claude lists the worktree's conversations (`claude --resume`), else its
`[resume]`. It asks for the agent only when more than one can, then the
profile, whose config holds the conversations. The header's `↺`, after `+`,
resumes in the selected row's worktree, a project asking which
(`agents.resume`).

A session is one tab: its strip has no `+`, shells live in the worktree's
Terminal panel.

_Move to Profile…_ (`moveProfile`) shows where the daemon knows the session's
conversation, its agent has a `[resume_id]` and another profile to go to
(`canMove`): the other profiles, then `session.profile`. Its row's `⇆`, on
hover before its `✕`, lists them by name in a dropdown under the pointer
(`moveMenu`).

## Terminal

- ``ctrl+` `` toggles the panel ([keys](09-keys.md#terminals));
  `terminal_position` makes it a tab of a sidebar, its tabs with it; drag any
  of them there, and back under the editor, where nothing else goes.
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
 ▾ ❱ query                    Aa ab .*   ▾ opens replace (ctrl+h); ❱ in the accent with the keyboard
   ❱ replace                      AB ⇄   AB preserve case, ⇄ replace all
 ──────────────────────────────────── ▾   ▾ opens include / exclude (ctrl+i)
   include ❱ e.g. *.ts, src/**
   exclude ❱ e.g. **/dist
  2 results in 1 file               tree  tree groups by folder; Searching… while it runs
 ─────────────────────────────────────
 ▾ main.go                             2
     12 println("hello world")            the line number; ⏎ opens with the match selected
```

A line too long for its row starts at most `matchLead` (5) cells before its
first match, which shows whole (`matchSegs`); the text around it is dimmed.
Matches are marked in `match_bg` (yellow on the light theme), their text
in `match_fg` where a theme gives one (the terminal theme), as in the
references peek.

`r` replaces the selected line or file, `R` all after asking. A file changed
since the search is refused; there is no undo.

## Quick open

`ctrl+p` (`quickopen.go`): VS Code's quick open with JetBrains' Search
Everywhere tabs in its title row; `tab` `shift+tab` or a click go round them.
The tab's keys sit in the bottom edge (`qoHints`).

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
  (`looseQuery`); Search stays literal.
- `:` line, `@` symbol and `path:12:5` work in All and Files only; `>` goes
  to Actions from any tab but Sessions and Text, and leaves the query.
- A full path (`/…`, `~/…`) to a file, `:12:5` after it too, lists only
  that file there, wherever it is (`pathItem`).
- `ctrl+t` or a click on its switch at the right of the title row cycles
  the views of a file (`quick_open_view`): `path`, `name` (its icon and name,
  its folder dim after) and `tree`, Files' only; the tree shows as `name`
  elsewhere. All, Files and Text offer it.
- Sessions is the Sessions tree (`treeRows` with every project open), with
  no chevrons, captions or subagents: the projects with a
  session awake in their order, the rest used last first, one with no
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

## Customizations

`custom.go`. VS Code's Customizations editor as a list: what one agent loads in
this worktree, read from its files and never written. It is a tab beside
Sessions in that view's header row (`headTabs`), not a column's view: `allCols`
leaves it out wherever config lists it, so it costs Sessions no activity bar
and no width, and moves with Sessions. `viewOn` stays the column's tab, for
chips, menus and drags; `bodyOn` is what the column draws, `headTab` choosing.
The tabs sit under the frame title Agents, a rule row below them, and keep
their cells whichever shows; the one under the mouse lights, its label and
the rule under it (`hotTab`), as a strip's tab does. Too narrow for every
label, the tabs not shown keep only their icon, named by a tip. The header's hover
actions that do not fit beside them stay on their keys.
A section names its scope when it has entries in one, scope rows appear
when it has both, and details line up in a column set by every entry, folded or
not (`nameW`, at most 40%). `⏎` opens the file, on
the entry's line where it shares a JSON file with others. `ensure` scans off
the UI's goroutine (`scanCustom`) when the target changes and every `custTTL`
while on screen. A scan reads files only: nothing starts the agent or its MCP
servers, so connectors and live status are out of reach, and a skill a plugin
or the agent bundles is not listed.

| Agent    | Skills, User and Workspace                                                          | Instructions, User and Workspace                                                                  |
| -------- | ----------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| `claude` | `$CONF/skills`, `.claude/skills`                                                    | `$CONF/CLAUDE.md`, `$CONF/rules/*.md`; `CLAUDE.md`, `.claude/CLAUDE.md`, `CLAUDE.local.md`, rules |
| `codex`  | `~/.agents/skills`, `$CONF/skills`; `.agents/skills`                                | `$CONF/AGENTS.override.md`, `$CONF/AGENTS.md`; the same two in the worktree                       |
| `grok`   | its own, `.agents` and `.claude` skills, at both levels                             | `$CONF/AGENTS.md`; `AGENTS.md`, `CLAUDE.md`                                                       |
| `agy`    | its own three in `~/.gemini`, `~/.agents/skills`; `.agents/skills`, `.agent/skills` | `~/.gemini/GEMINI.md`; `GEMINI.md`, `AGENTS.md`, `.agents/rules/*.md`                             |

`$CONF` is the agent's config directory: the session's own
`CLAUDE_CONFIG_DIR` or `CODEX_HOME` first, a profile's, then pando's
environment, then the default. Two skills of one name in a scope show the
first one's. Only `claude` has the other sections:

| Section | User                                                 | Workspace                                                                |
| ------- | ---------------------------------------------------- | ------------------------------------------------------------------------ |
| Agents  | `$CONF/agents/*.md`                                  | `.claude/agents/*.md`                                                    |
| Hooks   | `$CONF/settings.json`                                | `.claude/settings.json`, `.claude/settings.local.json`                   |
| MCP     | `.claude.json`'s `mcpServers`                        | its `projects[worktree].mcpServers`, `.mcp.json`                         |
| Plugins | `$CONF/plugins/installed_plugins.json`, `user` scope | the same file's entries of this worktree, `enabledPlugins` marking `off` |

The agent shown (`target`) is the session's, by `Program` then `Agent`; a shell
keeps the last one, and `a` or the top row picks another until the session
changes. A row never holds a secret: MCP entries decode to their transport
only, so `env` and `headers` stay unread, and a hook shows the file its command
names, or its first word, never a word with `=`. The file itself opens whole.
`printable` cleans what comes from a skill before it reaches a row. A file
that does not parse, or a skill linking to nothing, is a row with a warning,
as an empty section would say it holds nothing.

`jsonKeys` walks to an object by `json.Decoder` tokens for the keys' lines, and
`skillMeta` reads the two frontmatter fields without a YAML dependency; both
take bytes and have a fuzz target.

## Usage

`usage.go`. The agents' plan limits as the daemon measured them
(`proto.Usage`, [01-architecture.md](01-architecture.md#usage)): the view asks
for nothing itself. `Model.usage` is read once (`loadUsage`), then follows the
`usage` event; showing the tab and `r` call `usage.refresh`. It is the tab
after Sessions in its header, before Customizations (`headed`, `headTab`),
there while `hasUsage`: `usage` on and an account known.

Each account's limits together, as the profile picker draws them, in
`Usage.Accounts`' order: a row per window, shortest first (`windowSpan`), the
first naming the account with the agent's mark, then the window, a meter, the
share and the reset. The names and the windows share a column each, so meters
line up across agents; each pool (`Limit.Pool`) is a block after its
account's own, named after it, by the pool alone for an agent's only account
(`pools`, `usRow.label`), a dashed `╌` rule between two accounts. Accounts with no
limits known follow.

```text
                                       by use auto  usHead, always: a drop before the first account marks it
 ✳ ● default        5h  ━━━━━━━━╾──────  40%  2h 20m  usLimit: agentMark, ● State.Active's from usWide (50)
                    7d  ━━━┃━━━━━━━━━━─  96%   2d 2h  the block's next rows leave the name blank; ┃ a model's own (ticks)
 ╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌  usGap: between two accounts, a cell in from either side, tab_border
 ✳   work           7d  ━━━━━━━━━━━━━━━ 100%  2d 19h  a stale name in the warning color, why in the tip
 ╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 ✦   Gemini         5h  ━━╾────────────  12%  3h 10m  a pool of an only account: its name alone
 ╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 ✳   nike           paused · sign-in lapsed         usNote: Account.Note, no limits known
```

Narrower than `usWide` the `●` column goes, the active name takes the ok
color, and the names are cut to leave a meter `usMeter` (5) cells.

- The cursor goes row by row past headings and blanks (`inert`); the
  selection and the mouse tint the account's every row.
- A model's limit (`Limit.Model`) is a `┃` on its pool's row of the window,
  colored as its own share is, its share in the row's tip (`ticks`); with no
  such row it gets one of its own in the block, the model under the account
  (`rowName`). The picker has one meter per window: the plan's own limit,
  else the fullest pool's or model's, the others its ticks (`windowLimit`).
- `limitMeter` draws a line as wide as the row allows, in the profile picker
  too: `━` used, `╾` half a cell, `─` the rest; any use draws half a cell.
  `levelStyle` colors the used part from 75% and 90%, the status bar's chip
  too (`usageChip`). Nothing projected: shares and resets as measured.
- `⏎` is `useProfile`: `state.set`'s `active_profile`, set here at once; the
  tip on another account's row says so, on a name its plan and why its limits
  are stale (`accountTip`). An agent's only account has nothing to pick
  (`solo`).
- The chip names the active account of the agent in view, else the first
  known, and its `Peak`: the fullest limit every model draws from, as a
  model's own at its end leaves the others room. With an offer (`Usage.Offer`) it adds `use NAME`, and a click takes
  it; `onUsage` flashes a new offer once, `movedProfile` a profile the daemon
  made active (`profile_switch = "auto"`).
- An account drags among its agent's by any of its rows, `alt+↑↓` too
  (`reorderProfile`): a hairline before or past the rows it would take the
  place of marks the drop (`dropSlots`), the release moves it here and sends the agent's whole order
  as `state.set`'s `profile_order`, which the daemon sorts `Usage.Accounts` by
  (`ordered`).
- `s`, or the menu's _Sort by Use_, sorts the accounts by their fullest
  limit (`Peak`), the fullest first: `usage_sort = "use"` in config.toml (`byUse`), kept
  over a restart. Sorted, nothing reorders: no drag, `alt+↑↓` and
  `alt+shift+↑↓` do nothing.
- An agent with one account drags among the agents by any of its rows
  (`dragAgent`), `alt+shift+↑↓` too, `alt+↑↓` on an only
  account (`reorderAgent`): its accounts move with it, and `state.set`'s
  `agent_order` sends the agents whole; `ordered` puts the ones it names
  first, the rest A–Z.
- `R` `F2`, or the menu's _Rename Profile…_, is `renameProfile`: `state.set`'s
  `profile_names`, the account's `env` joined with a blank to its new name,
  empty forgetting it. The daemon names its accounts by it (`ProfileName`,
  `setNames`), so `usage.get` and `session.profile` take the new name, and
  refuses one another account of the agent has; the TUI's `profiles` and
  `runsIn` read the same map.

## Machines

`machines.go`. A column's view as Search is, VS Code's Remote Explorer:
`machines` in `left` or `right`, else in the innermost left column, beside
Explorer by default, there with no host yet since it is where one is
added. A machine's page opens in the main area as Settings does
(`pvMachines`, `openMachines`); `esc` does not close it.

- The view (`machinesView`): a row per machine, _This Machine_ first, its
  name whole, on the right how many of its sessions are in the state its
  glyph shows (`machineBrief`), left out where the name needs the room; all
  its sessions and a host's pando version are in the row's tip. Its projects
  under it with their sessions' count (`machineProjects`, the busiest first),
  those with no session in one row that opens on them (`mcIdle`), all folded
  by `←` `→` or a click on its chevron (`shut`); an unreachable one's reason
  under it without the part its row says (`reason`); under _FOUND_ a row per
  machine that can be added, `⏎` or a click on its `+ Add` adding it, or
  `+ Add Machine…` with none found. `⏎` or a click on a machine opens its
  page, the keyboard staying here; on a project it switches there. `n` a session on the machine, `r`
  reconnect, `u` update pando, `del` remove, `a` add (`addMachine`: a picker
  of `host.find`'s machines, what is typed added as it is).
- The page (`machinesPage`), at most `pgMaxW` wide: one machine (`←` `→`
  the others), its state, system, pando version and sessions, _New Session_
  and `⋯` (`m`) with the rest (`moreItems`: Update pando, Reconnect,
  Remove…), then its projects, each with its sessions under it
  (`sessionsByProject`; `⏎` switches to one), and `+ Add Project…` on a
  host. An add that meets no pando there (`proto.NoPando`) asks to _Install
  and Add_ (`onAdded`). The keyboard stops at the projects and sessions
  (`keys`); the mouse hits buttons by their cells (`pageHit`), and a click
  on a row does its `⏎`.

## Commands

A view's `items()` feeds its context menu. The palette (`ctrl+shift+p`, `F1`)
lists `commands()`: each view's `items()` plus `viewItems`, `settingsItems`,
`updateItems` and the editor's `keyItems`, labels prefixed "Category: ", the
last used first. Both come from `categories()`, which also builds ⚙'s Manage
menu (`manageMenu`, `F10`): Command Palette, Settings, Keyboard Shortcuts,
then one row per category (`→` too) opening its items as a menu in the
same place (`manageSub`): its first row `‹ Category`, `←` too (`modal.back`),
goes back, on the category it came from. A setting that is on is checked
(✓); Preferences change in place, the menu staying open (`modal.keep`,
rebuilt). No menu bar: it would cost a row on every screen, and `alt+`
mnemonics are the shell's.

`commandID` turns a label into its `[keys]` id: "Git: Checkout to…" →
`git.checkoutTo`. Renaming a label changes the id and silently breaks user
bindings ([06-config.md](06-config.md#keys), [09-keys.md](09-keys.md)):
`renamedCommands` maps the old id to the new one (`git.switchBranch`).

## Text effects

`fx.go`: `noteFx` compares shown text after every `Update` and starts an
effect keyed by its subject (`sess:ID`, `ws:PATH`); drawing asks `fx.text` or
`fx.segs`. One `fxTickMsg` ticker (`fxFrame`) runs while anything animates;
`animations = false` turns it off.

| Effect   | On                                                    |
| -------- | ----------------------------------------------------- |
| morph    | session renamed, branch switched, update version      |
| decode   | new session or worktree, a flash, a commit suggestion |
| dissolve | message committed                                     |
| sweep    | session starts waiting or finishes                    |
| roll     | counts: changes, ahead/behind, results, sessions      |
| shimmer  | Syncing…, Committing…, Searching…, Loading…           |

A morph or decode is as wide as the new text from its first frame, so a
shorter name never waits to shrink, and is over in about half a second
(`fxNoise`, `fxSpread`, `fxJitter`, `morphW`); a dissolve keeps the old width.
