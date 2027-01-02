# UI layout

How the TUI runs as a daemon client, and how its screen is divided, sized,
hit-tested and dragged. The views themselves are in [03_views.md](03_views.md).

[Client](#client) · [Screen](#screen) · [Frames](#frames) ·
[Status row](#status-row) · [Cursor](#cursor) · [Panel](#panel) ·
[Editor groups](#editor-groups) · [Terminal panel](#terminal-panel) ·
[Short of room](#short-of-room) · [Dragging](#dragging) · [Rows](#rows) ·
[Mouse](#mouse) · [Scrollbars](#scrollbars) · [Tabs](#tabs) · [Boxes](#boxes)

## Client

The TUI is one Bubble Tea `Model` (`app.go`) holding no state the daemon owns.
It never blocks: git, files, the daemon and language servers run in `tea.Cmd`s
whose results come back as messages.

```text
proto.Subscribe ─▶ waitEvent ─▶ eventMsg ─▶ onEvent ─▶ loadState,
                                                       loadSessions, …
tick (2 s) ─▶ tickGit, reloadIfLive, saveDrafts, saveEditors, …
             every 15th: loadWorkspaces
```

- `onEvent` re-reads what an event names ([01](01_architecture.md#protocol));
  `screen` only for the shown session or Terminal shell.
- A lost connection flashes, then `reconnect` retries every second and re-reads
  everything.

## Screen

```text
 Session   File   Edit   Go   Git   View
╭───────────────────────────────╮╭────────────────╮
│ Sessions   Files   Changes 5 »││ ○ scroll_bug ✕ │   app.go      internal/ui
├───────────────────────────────┼╯                ╰──────────────────────────╮
│ ● pando                       │ session / editor / diff / page              │
│ ├─ ○ scroll_bug            4m │                                             │
│ └─ ⑂ feat/tabs                ├┬────────┬───────────────────────────────────┤
│    └─ ◌ tab_bar           11h ││ bash ✕ │ +                      Problems 2 │
│                               ├╯        ╰───────────────────────────────────┤
│                               │ $                                           │
╰───────────────────────────────┴─────────────────────────────────────────────╯
 pando  ⎇ master*                 alt+e files   alt+g changes  × deploy_staging
```

- **Areas:** `panels` places the left panel, the main area and the right panel;
  `layout` is the first two. The terminal takes its rows (`termRows`) off the
  main area (`areaH`). The status row is last.
- **Keyboard:** `Model.focus` is `onSide`, `onMain` or `onPanel`. `ctrl+]` goes
  left panel, each editor group, terminal, right panel (`cycleFocus`).
- **Menus** (`menubar.go`) are `pick`ed from the palette's commands by label;
  one not on offer is greyed out in its place. As a `button`, the default, they
  are behind `≡`; with `menu = "row"`, on a terminal of `minBarRows` (14) rows
  or more, in a row on top. `F10` opens them, but a session or a shell with the
  keyboard gets the key itself.
- **Rows count from under the menu row:** `fitBar` takes it off `m.h` and
  `underBar` moves the mouse up by it, so the menu row is -1.

## Frames

One thin line runs around the panels and joins where two of them meet. A box
over the screen has a frame of the same line (`frame.go`). Everything is on the
terminal's own background.

| Part                   | Look                                                   | Tab in front                    |
| ---------------------- | ------------------------------------------------------ | ------------------------------- |
| editor group, terminal | tabs over a line, the one in front in a box open below | bold, its box in `focus_border` |
| side panel             | tabs between two lines                                 | bold, `focus_border` under it   |
| box over the screen    | `box_border` frame, title or tabs in its top edge      | bold                            |

- **Focus:** `focus_border` shows only in the panel with the keyboard. Tabs
  behind are grey, so color never says alone which one is in front.
- **Tab under the mouse:** it goes from grey to ink; over an editor group or the
  terminal it also gets a box in `panel_border` (`wires.tabBox`), a session's
  a [fill](#tabs) in its place.
- **Lines** are laid before a panel draws: `wires` keeps which ends of each
  cell a line reaches, so panels add their own and the glyphs join. `wireMain`
  lays the main area, `wireSide` the panels beside it.
- **Drawing:** `panelBar.rows` draws a whole panel, `frameOf` and
  `boxFrame.top` a box's frame.
- **Geometry:** `tabsAt` (1) is the row of the tabs, `frameTop` (3) the rows
  over what a panel shows, `box.inside` what is left. `box.main` is a blank
  less on the left, for a session or a file beside a panel's edge.

## Status row

`statusLine` (`status.go`) lays out three parts and the cells a click acts on.

- **Left:** a named instance, the project, the branch, what sync would move.
- **Middle**, the first that applies: what just happened (5 s), a running
  commit or sync, the problem under the cursor, the keys that work here
  (`hints`).
- **Right:** the cursor's line and column, an upload, a failed language server,
  an update, the plan's limits, a profile that still has room, the session
  waiting longest and how many wait after it.

Short of room the plan's limits go first, then the cursor's position, then the
last keys. Under `narrowW` the left part goes too.

## Cursor

There is one terminal cursor. Its style is the terminal's own, except in a
session or a shell, where it is what the app sent (`Screen.CursorStyle`).

- Bubble Tea's plain cursor is a blinking block. `defaultCursor` (stdout) turns
  it into the terminal's own, which is also what pando leaves on exit.
- A text box draws its caret as a reverse cell. `realCaret` marks it and
  `takeCaret` puts the cursor there, because bubbles' own real cursor is wrong
  in a scrolled box. A box without the keyboard keeps its caret, so only a mark
  in the part that has it counts (`partAt`).

## Panel

A panel has a tab for each view docked there (`tools`): Sessions, Files,
Changes, Search, Usage and Machines, less what is switched off in Settings.

- **Tabs that do not fit** are in a menu under `»` (`layTools`): the last ones
  go first, the one in front never.
- **Docking:** every view starts on the left. A tab dragged to the other side
  docks there (`moveTool`), where no panel is yet over the last `dockEdge` cells
  (`dockAt`); `panel_left` and `panel_right` in `state.json` keep the order. A
  side with no view to show has no panel, its tabs are with the other's
  (`docked`). A narrow screen has one panel with every tab.
- **Out in a tab** (`viewtab.go`): over the main area the same drag makes the
  view a tab of a group (`viewToTab`). It is in one place at a time: `tabPane`
  is its group, and `viewRect`, `viewRows`, `shown` and `focused` answer for
  wherever it is, so the view draws and takes the mouse alike. The panel keeps
  its tab, which leads to the group (`showView`), and shows the next view
  (`settle`). Sessions never leaves, so there always is one.
- **View in front:** `m.side` is that of the panel that has the keyboard, or
  had it last, `otherView` the one across. `front` changes it, never an
  assignment.
- **Width:** `panel_width` and `panel_width_right`, 40 until dragged, at least
  22 (`shutSideW`), where `≡`, the tab in front and `»` still fit. To leave the
  main area its room a panel gives way down to 26 (`minSideW`).
- **Hiding:** each side has its own flag (`hidden`), the same at the next start
  (`panel_hidden`, `panel_hidden_right`). `ctrl+b` hides the panels on screen
  and brings those back (`unhide`).
- **Pulled shut:** a dragged edge takes its panel all the way to nothing
  (`dragSide`). Under the least width it dims (`shutting`), and let go there it
  hides and keeps the width it had. The edge of the screen is then its sash
  (`folded`) and pulls it out.
- **A hidden panel's button:** `◧` before the tabs of the group in the top left
  corner, `◨` after those in the top right one (`unfoldButton`), brings it back.
- **Visits:** `showView` makes a view stay. `alt+e`, `alt+g` and `ctrl+shift+f`
  only visit one (`visitView`): `esc`, the same key again, or closing a file
  opened from it puts back the view, the hidden panel and the focus (`back`). A
  click or a key into a session or a shell makes the view stay.
- **Under the tabs:** the filter while `/` is on, in Files the project's row
  (`rootRow`), then the list, `bodyH(v)` rows from `bodyTop(v)`.

## Editor groups

The editor area is a tree of groups (`groups.go`), as in VS Code. A `pane` is a
group, or two panes side by side (`row`) or stacked, the first taking `ratio`
of the room. A group is its tabs, sessions and files, and the one it shows.

```text
╭───────────╮             ╷╭────────────────╮
│ main.go ✕ │   store.go  ││ ○ scroll_bug ✕ │
│           ╰─────────────┼╯                ╰────────╮
│ editor                  │ session                  │
│                         ├┬────────────┬────────────┤
│                         ││ notes.md ✕ │            │
│                         ├╯            ╰────────────┤
│                         │ editor                   │
```

The focused group's state lives in `Model` (`pv`, `editors`, `edIdx`, `sess`,
`term`, the session tabs). The others wait in their `group` and are swapped in
(`within`) to draw, fetch a screen, or take a message.

### Where a tab opens

- A file or session lives in one group: opening it focuses the group that holds
  it (`holder`), otherwise it opens in the focused group.
- An image opened over a session, and any file ctrl+clicked in it, goes beside
  the session, which keeps the keyboard (`besideFor`).

### Splitting and moving

A tab dragged over a group's body (`gridDrop`):

| Let go over                                      | Effect                                                                     |
| ------------------------------------------------ | -------------------------------------------------------------------------- |
| a group's edge, a quarter of its width or height | splits the group there                                                     |
| a group's tabs or its middle                     | moves into that group                                                      |
| the bottom edge of the area, its middle third    | _New row_: a group under them all, with two or more groups along that edge |

- A group's only tab offers nothing over its own group. A split is refused
  without room: a group keeps `minGroupW` × `minGroupH` (20 × 5).
- `ctrl+\` moves the active tab into a new group on the right (`splitEditor`),
  the palette's _Move editor into …_ into a neighbour or a new group
  (`moveEditor`).

### Sizes and closing

- A group added or closed shares the room out evenly again (`even`). A double
  click on a divider does so for the two beside it (`evenPair`).
- _Toggle maximized editor group_ draws the focused group alone until chosen
  again.
- A group left empty closes (`prune`). One kept only by the tab of a session
  that ended closes on `ctrl+w` or `ctrl+d` (`idleGroup`).
- Each worktree keeps its tree, ratios, tabs, focused group and maximize in
  `state.json` (`editors`, `gridSpec`, `restoreGrid`).

### Focus and alerts

- `ctrl+1`…`ctrl+9` focus group N, a click the one under it. The wheel scrolls
  a group without moving the focus.
- A group whose session needs you has its tab in the state's color, as every
  session's tab ([Tabs](#tabs)); it pulses until the group is focused.

### Right end of the tabs

- **What is in front** (`preview.title`, `sessionHint`): a file's folder, a
  diff's revision and count of changes, a page's summary, a session's state.
- **Buttons** (`barButtons`, `filemenu.go`): a Markdown file's `Preview`, in a
  group of `minPreviewBtn` (40) up, and `⋮`, the menu of what is in front
  (`fileItems`), which a right click on a file's tab opens too. Over a session
  there is neither: its menu is a right click on its tab.
- Short of room the text goes first, then tabs.

## Terminal panel

Under the editor groups, under its own tabs: one for each shell, a `+` that
starts one, and at the far end the Problems with their count (`panel.go`,
`termTabs`). Only the shells scroll; with less room for them than
`minShellTabs` all are one strip.

| Tab      | Body                                        | Opened by                   |
| -------- | ------------------------------------------- | --------------------------- |
| a shell  | its screen (`termScreen`)                   | ``ctrl+` ``, `ctrl+j`       |
| Problems | every file's problems (`m.probs`, a `peek`) | `ctrl+shift+m`, the palette |

- **State:** `ptab` is the tab, `m.tv.id` the shell. A shell has the keys
  (`termFocused`), the Problems list keeps pando's (`panelKey`).
- **Height:** `terminal_height` in `state.json`. Maximized (`ctrl+shift+↑`) it
  takes the main area, until that has the keyboard.
- **Kept per worktree**, over a restart too: open or shut, its tab, maximized
  (`terminals`). A worktree never visited has it shut.
- **Shells:** the last one gone shuts the panel, unless the Problems show. One
  that pando starts because an open panel has none takes no keyboard
  (`ensureTerm`).
- **References** open inline in the editor instead
  ([04_preview.md](04_preview.md#language-servers)).

## Short of room

Nothing is saved; a wider screen undoes it.

| Screen                             | What gives way                                                                     |
| ---------------------------------- | ---------------------------------------------------------------------------------- |
| main area under `minEditor` (20)   | the panels narrow, the left one first                                              |
| under `narrowW` (80 columns)       | the panel leaves; with the keyboard in it, it lies over the main area (`m.narrow`) |
| groups that do not fit             | all but the focused one, the tree kept                                             |
| editor over terminal under 10 rows | the one without the keyboard (`termRows`)                                          |
| under 4 columns or 3 rows          | all of it: the frame is blank (`minFrameW`, `minFrameH`)                           |

## Dragging

| Drag                             | Effect                                 |
| -------------------------------- | -------------------------------------- |
| the edges between panel and main | the panel's width, saved on release    |
| the same, under 22 columns       | hides it, the screen's edge undoes it  |
| a view's tab in a panel          | its side and its place there, saved    |
| the same over the main area      | a tab there, but Sessions (`dockAt`)   |
| the edges between two groups     | their ratio, saved                     |
| the edge over the terminal       | its height, saved on release           |
| editor or session tab            | its place among the tabs (`stripSlot`) |
| the same over a group            | split it or move in (`gridDrop`)       |
| a view's tab over a panel        | back into it (`viewToPanel`)           |
| Files row, session over a group  | the same (`dragOpen`)                  |
| Sessions project row             | its place, on release (`projectDrop`)  |
| Usage profile, a group's heading | the same (`usagePage.dropOn`)          |

- **An edge** that drags lights once the pointer rested on it for `sashDelay`
  (300 ms).
- **A Sessions project** goes above a project let go on its upper half, below on
  its lower half, or into a gap between two. Let go anywhere else, it stays.
- **A held tab** rides under the pointer (`dragGhost`), a file or session row
  as the tab the press opened it in. `dropBox` draws where it would land. On
  `◀` or `▶` it scrolls its strip (`dragScroll`).
- **`esc`**, or a box that opens, ends a drag (`endDrag`): what it carries stays
  where it was, an edge where it is.
- **Another worktree's session** has no group to go to: the groups are those of
  the worktree in view.

## Rows

Every row is segments padded to the exact width (`row` in `widgets.go`);
`checkWidths` asserts every line is the terminal width.

```text
row(w, bg, left…, right…)   " ▾ internal/ui                 2 "
                              │ │                            └ right-aligned
                              │ └ label
                              └ twistie
```

- **Painting:** `renderText` is lipgloss's `Render` byte for byte
  (`FuzzRenderText`), from escapes kept per style where it can: `Render` passes
  over every property a style has, and was a third of a frame.
- **Widths** are grapheme widths. Bubble Tea counts them so only where the
  terminal answers mode 2027, elsewhere (tmux, Alacritty) by wcwidth. `wcSafe`
  rewrites the clusters the two disagree on (`👍🏽` → `👍`), or the rest of the
  row would be drawn a cell off. Under a modal the frame and the box each go
  through it on their own, so anything else drawn there has to as well.
- **Control characters:** names, file text and commit subjects hold any, and
  Bubble Tea hands C1 controls and strings such as APC on to the terminal.
  `Model.safe` takes them out of each row as it is drawn (`noControls`), so
  views keep and act on the real name. An ESC has to go before, as a finished
  row's escapes are pando's own: `row` drops it from a segment, unless `sgDrawn`
  says pando styled it, and a file's text shows it as ␛ (`expandTabs`,
  `visible`). Text that goes to `Render` by itself needs one of the two.
- **Reuse:** `memo` keeps pure work on a line (`Model.fit`, `framed`,
  `cutAround`) for the frame and the next; the lists do the same for whole rows
  by what each is drawn from (`agKey`, `exRow`, `scmKey`, `srKey`, `dirRow`).

## Mouse

```text
Model.mouse
  modal open?       → modal.mouse
  menu row          → menuMouse     its menus
  status row        → statusMouse
  divider           → grabSash
  the panel         → sideMouse     its tabs
  the bottom panel  → termMouse     its tabs: shells, Problems
  a group           → groupMouse    its tabs: sessions, files
```

- **Hit tests** reuse the renderer's geometry (`layTools`, `editorTabs`,
  `bodyTop`), minus the scrollbar column.
- **Hover:** the row under the pointer paints `hoverBg`, a tab as in
  [Frames](#frames). The pointer's shape goes out as OSC 22 (`pointerShape`).
- **Motion** draws a frame per `motionGap` (1/60 s, the renderer's rate). Drawn
  per motion, a fast drag queues hundreds a second and trails the pointer.
- **A held frame:** while a tab, a file or a Sessions row is dragged, the frame
  is drawn once (`baseFrame`, `baseKey`) and a motion draws only what lies over
  it. Under a modal keys do the same, unless one may change the frame, as a
  theme's preview does (`modal.still`). Any other message draws it anew.
- **A changed terminal:** a message that changed one terminal's text puts its
  rows and cursor into the last frame (`frameChange`, `patchFrame`), one that
  changed nothing gives that frame again. A handler that sets `Model.did` below
  `everything` vouches for it; `TestFrameTerminals` holds such frames to whole
  ones.
- **Tips:** what the pointer rests on for `tipDelay` (500 ms) says the rest of
  itself in a box (`Model.tip`): a button its name and key, a cut name the
  whole. It goes after `tipLinger` (3 s), because terminals send no event for a
  mouse that left. It is under the pointer, a session's over its row where it
  fits (`Model.tipOver`).
- **Boxes with buttons** come up like a tip and stay while the pointer is on
  them: over a terminal link (`linkbar.go`), and by a host's name in Sessions
  (`hostcard.go`): over it, else beside it, and under it only where neither has
  room (`hostCard.place`). The card has the machines measured (`Model.measure`)
  as Machines does, unless `host_card` leaves it nothing to say of them. Without
  `host_hover` there is neither the card nor the line under the name.

## Scrollbars

| Where                     | Bar                                              |
| ------------------------- | ------------------------------------------------ |
| editor, session, Terminal | `vbar` in the last column, always reserved       |
| editor, word wrap off     | `hbar` row under the text while a line overflows |
| table                     | a row under the rows while one overflows         |
| the panel's lists         | the same `vbar` cells (`listBar`)                |

- **Colors:** `scrollbar_slider`, `scrollbar_slider_hover`,
  `scrollbar_slider_active`, over `scrollbar_track`, which no theme sets.
- **Mouse:** a click grabs the slider or jumps to the track point
  (`dragScroll`). Shift+wheel or a tilt pans (`wheelX`).
- **Diffs:** the bar marks the changes (`vbar.marked`); a click on a mark off
  the slider goes to that change.
- **An app that scrolls itself** (`ownScroll`: on the alternate screen, or
  taking the mouse as claude's fullscreen view does) has no bar and gets the
  wheel and `pgup`/`pgdn`. Its column is kept so the width stays.

## Tabs

Tabs are `frameTab`s: a panel's `tools`, a group's sessions and files
(`editorTabs`), the shells and Problems (`termTabs`). `layTabsOut` places them,
`tabAt` finds the one a click is on. Those of the groups and the shells move
(`strip.go`).

- **Last cell** (`tabEnd`): `✕` under the mouse, else `●` for unsaved changes,
  else `✕` on the tab in front. It is always there, so no tab changes its width.
- **Clicks:** `✕` or the middle button closes. A double click on a file's
  preview tab keeps it open.
- **Moving:** a tab held along its strip shows its slot as an accent `│` and
  moves on release (`dragStrip`), over a group it goes
  [there](#splitting-and-moving). `ctrl+shift+pgup`/`pgdn` move it too.
- **Sessions:** the glyph has its state's color, and the tab is filled with it
  up to where a box would run (`tabTint`, `panelBar.fill`): the soft shade
  behind, the full one under the mouse and in front with the keyboard. Half
  blocks (`▄` `▐` `▌` `▀`) draw its edges, since a cell cannot hold a line and
  a fill beside it. The first and the last tab at the ends of the room reach
  half a cell further at rest too, so both are as far from the lines beside
  them (`box.tabRoom`, `spread`). An idle or sleeping session has no color:
  `hover_bg` under the mouse, the box in front. `session_highlight` `off` makes
  all of them so.
- **A session's name** goes without its project's words (`trimProject`); the tip
  has it whole.
- **`alt+n`** opens `newTabMenu` under the last tab: open a file or a session,
  start or resume one.
- **A double click past the tabs** shows the empty screen with them open
  (`showWelcome`): none is active (`edIdx` -1) until one is clicked.

A group's sessions stand before its files until one is moved among them. It
then stays behind the files that were before it, whatever opens or closes
(`sessAfter`, `sessPos`), over a restart too (`session_at`).

Short of room:

1. The sessions share what the files leave, the longest name cut first
   (`sessRoom`). Cells left over go to the first ones cut, so the last tab ends
   at the same place at any width. The one in front is cut as the others, so a
   click on a tab moves none.
2. With each name down to `minTabName` (10), the strip scrolls (`tabScroll`),
   the Terminal's too: `◀` and `▶` at its ends and the wheel over it go a tab at
   a time. The tab in front stays in front, and comes back into sight once a tab
   is shown or opened. `◀` takes room only with tabs
   before the first one shown; `▶` with none after the last is blank.
3. A strip too narrow for the arrows has the wheel alone.

## Boxes

One at a time (`Model.modal`): a menu, a picker (fuzzy), a prompt, a dialog
(`newDialog`) or a form (`modal.form`: the folder picker, the interrupted
sessions, an image).

- **In the middle** of the screen, over the frame dimmed halfway to the
  background (`dims`), unless the box previews there, as Go to line does.
- **Anchored** (`x`, `y`) where the thing it acts on is: rename over a symbol,
  an editor's menu by key under the cursor's row (`menuAt`). A menu that does
  not fit below its line opens above it.
- **At what asked for it** (`Model.drop`): the menus of a new session, Resume
  and a profile open under the pointer after a click, by key under the row
  selected in Sessions, else under the last tab.
- **Menus beside menus** (`submenu`, `openBeside`): the pointer on a row with
  one or `→` opens it, all of them stay on screen. Without room at the right it
  opens at the left, and so do the menus after it; without room at either side
  under its row, never over it. A list that grows with what there is
  (machines, profiles, agents, sessions) goes in one. The palette lists the same
  commands flat (`items`), since it filters by name; `menuItems` and `beside`
  nest them for a menu.
- **Size** (`rect`): a box never narrows while it is open. A picker never gets
  lower either: it has at least 8 rows and at most half
  the screen, which quick open always takes.
- **By itself** opens the box of interrupted sessions (`askContinue`). Keys and
  clicks of its first second were for what it came over, and do nothing.
- **Drawing:** a list box is drawn once while nothing it shows changes
  (`boxKey`), and joined into the frame as that is written (`joinRows`).
- **Labels** of commands, menus, buttons and tips are in sentence case. The name of
  a view or a page keeps its capital: _Open Settings_, _Reveal in Files_.
- **Context menus** have a rule between groups (`menuGroups`), in the frame's
  color and joined to its sides as every rule in a box (`boxFrame.rule`). The
  editor's go in VS Code's order: code, formatting, undo, clipboard, Select all,
  find, then the file's own.
- **Hints** too long for the bottom edge drop whole, the closing one kept
  (`fitHints`). A click on a key there presses it (`hintKey`), but none that acts
  on the selected row (`onRow`): the pointer took the selection along on its way
  there.
- **Keyboard shortcuts** (`?`) has one grid for all its sections (`gridOf`).

### The last error

`Model.failed` keeps the last error whole (`failure.go`). `showFailure` shows
it in a box: what happened in a sentence, then the output; `y` copies it. The
box opens by itself when a git command the user ran printed more than one line
or a hook stopped it, unless another box is open (`gitFailed`). Everything else
only flashes, and the palette's _Show last error_ or a click on the error in
the status row opens it.

### Pickers

```text
╭  Select a branch or tag to checkout  ───────╮
│                                             │
│ Search                                      │  input
│─────────────────────────────────────────────│
│ + Create new branch…                        │  always
│ + Create new branch from…                   │  always
│ ∅ Checkout detached…                        │  always
│                                             │
│ branches                                    │  group heading
│ ⎇ feat/one 42 seconds ago                   │  selected, inline note
│   Ann • 059c60c • first commit              │  detail, selected only
╰─────────────────────────────────────────────╯
```

| Item field | Meaning                                                  |
| ---------- | -------------------------------------------------------- |
| `search`   | `@idle`, `!claude` tokens match verbatim, the rest fuzzy |
| `group`    | heading; a query ranks within groups                     |
| `always`   | kept after the matches                                   |
| `inline`   | note after the label                                     |
| `hint`     | right-aligned, a heading's too                           |
| `detail`   | row under the selection only                             |

- The characters the query matched are in the accent (`fuzzyHits`).
- Tabs (`modal.tabs`, quick open's) take the title's place, `note` the right
  end. Such a box keeps one width, not its items'.
- Under a query `caps` cut a group short with a `+ N more` row that goes to the
  tab named like the group.

### Text boxes

A one-line text box, a picker's input too, is a `textBox` (`textbox.go`):
bubbles' `textinput` that selects and takes the mouse as a file does. The input
does not say how far it has scrolled, so cells are counted from the caret's
(`runeAt`). The commit message is bubbles' `textarea`, which selects by itself.

### Folder picker

A path to type over two columns (`dirForm` in `dirpick.go`): the places on the
left, the path's folders on the right. The path is the truth: what follows its
last slash filters the folders, dotted ones once a dot is typed. `tab` on the
path completes it and never leaves it, `↓` does. `⏎` goes into a folder; on a
path ending in `/` it picks that folder, as the primary button does.

### Dialogs

`items[0]` is the primary button, focused and drawn rightmost, with
`cancelItem()` before it. `←→` `tab` walk, `⏎` runs, `esc` cancels. The button
under the pointer lights without taking the focus. Buttons stand `buttonGap`
apart, those of the forms too.
