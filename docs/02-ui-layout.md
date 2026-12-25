# UI layout

How the TUI runs as a daemon client, and how its screen is divided, sized,
hit-tested and dragged. The views themselves are in [03-views.md](03-views.md).

[Client](#client) · [Screen](#screen) · [Frames](#frames) ·
[Status row](#status-row) · [Cursor](#cursor) · [Panel](#panel) ·
[Editor groups](#editor-groups) · [Tabs](#tabs) ·
[Terminal panel](#terminal-panel) · [Short of room](#short-of-room) ·
[Dragging](#dragging) · [Rows](#rows) · [Mouse](#mouse) ·
[Scrollbars](#scrollbars) · [Boxes](#boxes)

## Client

The TUI is one Bubble Tea `Model` (`app.go`) holding no state the daemon
owns. It never blocks: git, files, the daemon and language servers run in
`tea.Cmd`s whose results come back as messages.

```text
proto.Subscribe ─▶ waitEvent ─▶ eventMsg ─▶ onEvent ─▶ loadState,
                                                       loadSessions, …
tick (2 s) ─▶ tickGit, reloadIfLive, saveDrafts, saveEditors, …
             every 15th: loadWorkspaces
```

- `onEvent` re-reads what an event names ([01](01-architecture.md#protocol));
  `screen` only for the shown session or Terminal shell.
- A lost connection flashes, then `reconnect` retries every second
  (`proto.EnsureDaemon`) and re-reads everything.

## Screen

```text
 Session   File   Edit   Go   Git   View
╭───────────────────────────────╮╭────────────────╮
│ Sessions   Files   Changes 5 »││ ○ scroll_bug ✕ │   app.go      internal/ui
├───────────────────────────────┼╯                ╰──────────────────────────╮
│ pando                         │ session / editor / diff / page              │
│ ├─ ○ scroll_bug            4m │                                             │
│ └─ ⎇ feat/tabs                ├─────────────────────────────────────────────┤
│    └─ ◌ tab_bar           11h │ bash ✕   Problems 2                         │
│                               ├─────────────────────────────────────────────┤
│                               │ $                                           │
╰───────────────────────────────┴─────────────────────────────────────────────╯
 pando  ⎇ master*                 alt+e files   alt+g changes  × deploy_staging
```

- `panels` places up to three things side by side: the left panel, the main
  area and the right panel, tabs included; `layout` is the first two. The
  terminal takes its rows (`termRows`) off the main area (`areaH`), the status
  row is the last one.
- The menu row (`menubar.go`, `menu = "row"`, on a terminal of `minBarRows` (14)
  rows up) is over all that: `fitBar` takes its line off `m.h`, so everything
  else counts from under it. `underBar` moves the mouse up by it, where the row
  is -1, and `View` puts it on top. Its menus are `pick`ed from the palette's
  commands by label, one not on offer greyed out in its place; `modal.bar` marks
  the open one. As a `button`, the default, they are behind `≡` (`menuTab`), in
  one menu whose rows open theirs beside it: `modal.under` is that menu, drawn
  first. `F10` (`openMenus`) opens the row's first menu, else that one, not from
  a terminal, which gets the key itself.
- `Model.focus` says where the keyboard is: `onSide`, `onMain` or `onPanel`.
  `ctrl+]` goes left panel → editor groups → terminal → right panel
  (`cycleFocus`).

## Frames

One thin line runs around the panels and joins where two of them meet; a box
over the screen has a frame of the same line (`frame.go`).

| Part                | Look                                                       | Tab in front                       |
| ------------------- | ---------------------------------------------------------- | ---------------------------------- |
| an editor group     | tabs over a line, the one in front in a box open below     | bold, its box in `focus_border`    |
| panel, terminal     | tabs between two lines                                     | bold, `focus_border` under it      |
| box over the screen | `box_border` frame, title or tabs in its top edge          | bold                               |

- `focus_border` shows only in the panel with the keyboard. The tabs behind
  are grey, so color never says alone which one is in front.
- The tab under the mouse goes from grey to ink, and in an editor group it
  gets the box in `panel_border`, closed below (`wires.tabBox`); where the two
  boxes meet, the edge is the front tab's. Its tip comes up below that line.
- The lines are laid before a panel draws: `wires` keeps for each cell which
  of its four ends a line reaches, so a panel adds its own lines and the glyph
  (`wireGlyphs`) joins them to whatever is beside. `wireMain` lays the main
  area, `wireSide` the panels beside it, or on a narrow screen the one over it
  after the main area is drawn.
- `panelBar.rows` draws a whole panel: its top edge, the `frameTab`s with at
  the right end what the panel says about the one in front, the line under
  them, the body. A group at the top of the screen has no line over it but
  the box of its front tab.
- `frameOf` is a box's frame, `boxFrame.top` sets its tabs or title into the
  top edge, `rule` is a line across it.
- `tabsAt` (1) is the row of the tabs, `frameTop` (3) the rows over what a
  panel shows. `box.inside` is what is left, `box.main` what a session or a
  file gets of it: a blank less on the left beside a panel's edge.
- Everything is on the terminal's own background.

## Status row

`statusLine` (`status.go`) lays out three parts and the cells a click acts on:

| Part   | Holds                                                                                                                                                                                                                                                             |
| ------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| left   | a named instance; the project (switcher); the branch (branch picker), what sync would move (sync)                                                                                                                                                                 |
| middle | from the main area's first column: what just happened, a running commit or sync (`committing…`), the problem under the cursor, else the keys that work here (`hints`)                                                                                             |
| right  | the cursor's line and column in a file or its diff with the keyboard (Go to Line), an upload (click cancels), a file without diagnostics, an update, the plan's limits (Usage), a profile to use, the session waiting longest on a plate, `+2` for those after it |

- Short of room the plan's limits go first, then the cursor's position, then
  the last keys. Under `narrowW` the left part goes too.
- A note stays 5 s; a click on an error opens the whole of it
  ([Boxes](#boxes)).
- `hints` is one string per place, "key does" two blanks apart, the ones worth
  most first; `keySegs` draws the key in ink, the rest dim, and drops what
  does not fit.

## Cursor

One terminal cursor, styled by the terminal unless an app asks otherwise:

| Where it stands  | Style                                                     |
| ---------------- | --------------------------------------------------------- |
| editor           | the terminal's                                            |
| session, shell   | what its app sent (`Screen.CursorStyle`, DECSCUSR)        |
| a text box       | the terminal's, at the caret the box draws (`realCaret`)  |

- Bubble Tea's plain cursor is DECSCUSR 1; `defaultCursor` (stdout) turns
  it into 0, the terminal's own, which is also what pando leaves on exit.
- Text boxes draw their caret, static, as a reverse cell: `realCaret` gives it
  the next cell's style and a zero-width APC mark, `takeCaret` finds the mark
  in the frame and puts the cursor there. A box left by a key keeps its
  caret for when the keyboard is back: only a mark in the part that has it
  counts (`partAt`). Bubbles' own real cursor counts runes from the value's
  start, not cells from where the box scrolled to.

## Panel

A panel has a tab for each tool docked there (`tools`): the views Sessions,
Files, Changes and Search, which it shows, and Usage and Machines, which open
their page in the main area. What is switched off in Settings has no tab. The
tabs that do not fit are in a menu under `»` (`layTools`, `moreTools`): the
last ones go first, the one in front never.

- Every tool starts on the left. A tab dragged to the other side docks there,
  among its panel's tabs or in a new panel (`dragToolTo`, `moveTool`);
  `panel_left` and `panel_right` in `state.json` keep the order. A side with no
  view has no panel, its pages show with the other's (`docked`); a narrow
  screen has one panel with every tab.
- `m.side` is the view in front of the panel that has the keyboard, or had it
  last, `otherView` the one across. `front` changes it, never an assignment.
- The widths are `panel_width` and `panel_width_right` (40 until dragged, at
  least 26, where two tabs and `»` still fit).
- `showView` makes a view stay. `alt+e`, `alt+g` and `ctrl+shift+f` only visit
  one (`visitView`): `visit` keeps the view, the hidden panel and the focus it
  found, and `back` (`esc`, or `alt+e` `alt+g` again) puts them back. A file
  opened from a visit closes into the same place. A click or a key into a
  session or a shell makes the view stay, and the panel stays hidden after
  `ctrl+b`.
- `ctrl+b` hides the panels (`m.hidden`), the next start too (`panel_hidden`).
- Top to bottom under the tabs: the filter and a blank row while `/` is on
  (`field`), in Files the project's own row (`rootRow`), then the list from
  `bodyTop(v)`, `bodyH(v)` rows of it.

## Editor groups

The editor area is a tree of groups (`groups.go`), VS Code's: a `pane` is a
group or two panes side by side (`row`) or stacked, the first taking `ratio`
of the room, each under its own tabs. A group is its tabs, sessions and files,
and the one it shows. The focused group's state lives in `Model`
(`pv`, `editors`, `edIdx`, `sess`, `term`, the session tabs); the others wait
in their `group` and are swapped in (`within`) to draw, fetch a screen, or
take a message (`previewMsg`, `onScreen`, drafts).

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

- A file or session lives in one group: opening one another group holds
  focuses that group (`holder`), otherwise it opens in the focused group.
  An image file (`imageExts`) opened over a session, and any file ctrl+clicked
  in it (`besideFor`), goes beside it instead
  (`openBeside`): to the group holding it, else the one on the right, else a
  new one there, the keyboard staying with the session.
- Splitting: a tab dragged over a group's body (`gridDrop`) splits it on the
  edge it is near, a quarter of its width or height, and moves into a group
  of its own there; on a strip or the middle it moves into that group, whose
  session keeps a tab beside it, and a session held from Sessions whose tab
  waits in the active group comes to the front. A group's only tab offers
  nothing over its own group. With two groups or
  more along the area's bottom edge (`lowest`), the lower half of the edge
  band in the area's middle third, dividers too, is _New Row_: a group under
  them all, as wide as the area. `ctrl+\`
  moves the active tab into a new group on the right (`splitEditor`), the
  palette's _Move Editor into Left / Right Group, Group Above / Below_ into
  the neighbour or a new group (`moveEditor`). A group added or closed
  shares the room out evenly again (`even`): groups side by side as wide as
  each other, stacked as tall; a group left empty closes (`prune`). One
  showing nothing but kept by a session tab that ended closes on `ctrl+w`
  or `ctrl+d` (`idleGroup`, `closeGroup`), its neighbour taking the keyboard.
- `ctrl+1`…`ctrl+9` focus group N, `ctrl+]` walks the groups, a click focuses
  the one under it; the wheel scrolls a group without moving the focus. A
  group without the keyboard draws its cursor unlit (`offMain`). Beside other
  groups, one showing a session that waits or failed has the box of its tab
  in `error`, one at a limit in `warn`, one flagged or finished unseen in
  `attention` (`alert`, `groupBar`),
  pulsing until the group is focused; `session_highlight` `steady` keeps it
  still, `off` drops it.
- The line between two groups drags (`dragSplit`), each group keeping `minGroupW` × `minGroupH`
  (20 × 5); a double click shares the room of the two beside it evenly, the
  others kept (`evenPair`). A split is refused without room; an area too
  small for every group draws the focused one alone, the tree kept.
- _Toggle Maximized Editor Group_ draws the focused group alone until chosen
  again.
- Each worktree keeps its tree, ratios, tabs (sessions' too), the focused
  group and maximize in `state.json` (`editors`, `gridSpec`, `restoreGrid`).
- A group says at the right end of its tabs what is in front (`preview.title`):
  a file's folder, a diff's folder, revision and count of changes, a page's
  summary, a session's state worth a word (`sessionHint`: exited, asleep,
  waking, moving, scrollback).
- After it, over anything but a session, `⋮` (`barButtons`, `filemenu.go`) opens
  the menu of what is in front, as a right click on a file's tab does, which
  first brings the tab to the front. `fileItems` picks it from the palette's
  commands and leaves out one with nothing to do. The buttons keep their cells
  (`stripRoom`), lit in the accent while what they switch is on: a Markdown
  file's `Preview` (`toggleRendered`), in a group of `minPreviewBtn` up.
  Short of room the text goes first, then tabs.

## Terminal panel

Under the editor groups, under its own tabs: one for each shell, then the
Problems with their count (`panel.go`, `termTabs`).

| Tab      | Body                                        | Opened by                              |
| -------- | ------------------------------------------- | -------------------------------------- |
| a shell  | its screen (`termScreen`)                   | ``ctrl+` ``, `ctrl+j`                  |
| Problems | every file's problems (`m.probs`, a `peek`) | `ctrl+shift+m`, the palette            |

- `ptab` is the tab, `m.tv.id` the shell; `showPanel` opens the panel with the
  keyboard in it. A shell has the keys (`termFocused`), the Problems list keeps
  pando's (`panelKey`).
- Its height is `terminal_height` in `state.json`, dragged by the edge over it;
  maximized (`ctrl+shift+↑`) it takes the main area. New Terminal, Clear, Kill and the
  rest are keys and the menu a right click on its tabs opens (`panelMenu`).
- Each worktree keeps its panel open or shut, on the tab it showed, a restart
  too (`terminals`' `open`, `max`, `panel`), and maximized unless the main area
  has the keyboard; one never visited has it shut. The last shell gone shuts
  it, not while the Problems show. A shell it starts to have one to show
  (`ensureTerm`) takes no keyboard.
- The References open inline in the editor instead
  ([04-preview.md](04-preview.md#language-servers)).

## Short of room

Nothing is saved; a wider screen undoes it.

| Screen                             | What gives way                                                                      |
| ---------------------------------- | ----------------------------------------------------------------------------------- |
| main area under `minEditor` (20)   | the panels narrow, the left one first                                               |
| under `narrowW` (80 columns)       | the panel leaves; with the keyboard in it, it lies over the main area (`m.narrow`)  |
| groups that do not fit             | the focused one alone ([Editor groups](#editor-groups))                             |
| editor over terminal under 10 rows | the one with the keyboard has them all (`termRows`)                                 |
| under 4 columns or 3 rows          | all of it: the frame is blank (`minFrameW`, `minFrameH`)                            |

## Dragging

| Drag                             | Effect                                 |
| -------------------------------- | -------------------------------------- |
| the edges between panel and main | the panel's width, saved on release    |
| a tool's tab                     | its side and its place there, saved    |
| the edges between two groups     | their ratio, saved                     |
| the edge over the terminal       | its height, saved on release           |
| editor or session tab            | its place among the tabs (`stripSlot`) |
| the same over a group            | split it or move in (`gridDrop`)       |
| Files row, session over a group  | the same (`dragOpen`)                  |
| Sessions project row             | a hairline between rows (`dropSlot`)   |
| Usage profile, a group's heading | the same (`usagePage.dropOn`)          |

`dropBox` draws where a tab would land. A Sessions project moves only on
release (`dropOn`): it goes above a project's upper half, below its lower half, and into a gap
between projects (`projectDrop`). Let go anywhere else, it stays.
`esc`, or a box that opens, ends a drag (`endDrag`): what it carries stays where
it was, an edge where it is.
A file pressed in Files opens in the preview tab, a session of the
worktree in view in Sessions opens as a click opens it, and held on, its tab
goes over the editor area as one off its strip (`dragOpenTo`), the tab it
opens in riding under the pointer (`dragGhost`). Another
worktree's session has no group to go to: the groups are the worktree in
view's.

An edge that drags lights after `sashDelay` (300 ms) in `sash_hover`, in the
accent while dragged (`trackSash`, `sashUnder`, `drawSash`).

## Rows

Every row is segments padded to the exact width (`row` in `widgets.go`);
`checkWidths` asserts every line is the terminal width.

- A segment is painted by `renderText`: `st.Render(s)` byte for byte
  (`FuzzRenderText`), from the escapes kept per style (`renderSides`) where
  the style only colors text and `s` is one line. lipgloss's `Render` passes
  over every property a style has, and was a third of a frame.
- Widths are grapheme widths, as the session's emulator counts them. Bubble
  Tea's renderer counts them so only where the terminal answers mode 2027
  (`graphemes`); elsewhere (tmux, Alacritty) it sums wcwidth, so `wcSafe`
  rewrites the clusters the two disagree on before the frame goes out:
  `⚠️` → `⚠ `, `👍🏽` → `👍`. Left in, the renderer would place the rest of
  the row a cell off and its next partial redraw would land there.
- Pure work on a line is kept for the frame and the next (`memo`): fitting
  rows to a width (`Model.fit`), putting them in their frame (`framed`), cutting
  a row around an overlay (`cutAround`). Files' rows (`exRow`) are drawn from a
  key of what they read, the row the last frame drew for the same key taken
  again.

```text
row(w, bg, left…, right…)   " ▾ internal/ui                 2 "
                              │ │                            └ right-aligned
                              │ └ label
                              └ twistie
```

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

- Hit tests reuse the renderer's geometry (`layTools`, `editorTabs`,
  `bodyTop`), minus the scrollbar column.
- All-motion mouse mode: the row under the pointer paints `hoverBg`,
  a tab as in [Frames](#frames).
- The pointer's shape goes out as OSC 22 when it changes (`pointerShape`,
  `setPointer`; through tmux's passthrough), and back to the default as the
  window loses the focus.
- Motion draws a frame per `motionGap` (1/60 s, the renderer's rate): one
  sooner gets the last frame again (`motionFrame`, `still`) and a
  `redrawMsg` draws where the pointer stopped. Drawn per motion, a fast drag
  queued its motions, hundreds a second, and trailed the pointer.
- A tab, a file or a Sessions row held draws the frame under its overlays
  once (`baseFrame`, `baseKey`: the drag, its strip slot, its Sessions row):
  its motions draw only the drop box, once per target, and the ghost over
  it, hover held as it was. Any other message draws it anew. A modal keeps
  its frame the same way while it takes keys (`baseKey.md`), unless a key
  may change what is under it: a `move` or `change` hook, `keep`. `wcSafe` goes
  line by line, a line the last frame had taking its answer again
  (`wcSafeLines`).
- What the pointer rests on for `tipDelay` says the rest of itself in a box
  under it (`Model.tip`, noted by the frame that draws it; `hoverBox`): a
  status row item its name and key, a tab its whole name or path, a session's
  row what it cuts and runs on. `tipWakeMsg` wakes View when it is due, and
  when it goes (`tipLinger`). Moving on from a tip shows the next at once
  (`tipSeen`); a key, a click or the wheel puts it away until the pointer
  moves (`tipOff`).

## Scrollbars

| Where                     | Bar                                                            |
| ------------------------- | -------------------------------------------------------------- |
| editor, session, Terminal | `vbar` in the last column, always reserved                     |
| editor, word wrap off     | `hbar` row under the text while a line overflows (`hbarH`)     |
| table                     | a row under the rows while one overflows                       |
| the panel's lists         | the same `vbar` cells (`listBar`)                              |

- Colors `scrollbar_slider`, `scrollbar_slider_hover`,
  `scrollbar_slider_active`, over `scrollbar_track` where it is set, no theme
  sets it; hover state via `overBar` and `barState`. A column's slider is right
  half blocks `▐`, a row's (`hcells`) lower half blocks `▄`: a bar half a cell
  thin. Shift+wheel or a tilt pans (`wheelX`).
- Click grabs the slider or jumps to the track point; `dragScroll` follows.
  A diff's bar marks its changes (`vbar.marked`), beside the slider too; a click
  on a mark off the slider goes to that change.
- An app that scrolls itself (`ownScroll`), on the alternate screen
  (`Screen.AltScreen`) or taking the mouse (`Screen.Mouse`, claude's
  fullscreen view), has no bar, its column kept so the width stays; the
  wheel and `pgup`/`pgdn` go to it. What pando kept of a mouse app's
  scrollback is what scrolled off its redraws, no history.

## Tabs

The tabs of a panel's bar are `frameTab`s: the panel's views
(`tools`), a group's sessions and files (`editorTabs`), the shells and
Problems (`termTabs`). `layTabsOut` places them, `tabAt` finds the one a click
is on; the groups' and the shells' move (`strip.go`).

- A tab is a blank, its icon, its name and a last cell that says `●` for unsaved
  changes, else `✕` under the mouse and on the tab in front (`tabEnd`), which
  closes it, so none changes its width. The middle button closes too, a double
  click keeps a file's.
- A session's glyph has its state's color, as in Sessions, and its tab
  `session_highlight`'s tint while it waits.
- Press picks a tab up (`grabTab`, `dragStrip`), an accent `│` marks the slot
  (`stripSlot`), release moves it. While held, the tab rides a row under the
  pointer, as VS Code's drag image (`dragGhost`, `sel_bg`, an accent `▎`); off
  its own strip it goes to a group ([Editor groups](#editor-groups)).
  `ctrl+shift+pgup`/`pgdn` move it (`moveTab`).
- A group's sessions stand before its files until one is moved among them
  (`stripMove`): it keeps the files that were before it (`sessAfter`) and sits
  after the last of them still open (`sessPos`), so the preview tab showing
  another file (`renameTab`), a file opened or one closed leaves it in place.
  `session_at` keeps it over a restart. The session a worktree switch or a
  restart showed without a tab has one too (`stripSessions`). The session in
  front keeps its whole name, its panel's title; the others share what the files
  leave, short names whole and long ones cut, the tip whole (`sessRoom`). Under
  `minSessTab` each, tabs left of the active one give way, files first; a tab
  that does not fit is skipped, the ones after it still shown.
- `alt+n` opens `newTabMenu` under the last tab: _Open File…_ (quick open),
  _Open Session…_ (a picker of `spaceSessions`, when it has any), _New
  Session…_ (`harnessPicker`, or `alt+s` straight to it) and _Resume Session…_
  (`resumePicker`). A double click past the tabs shows the empty screen with
  them open (`showWelcome`): none is active (`edIdx` -1) until one is clicked.

## Boxes

One at a time (`Model.modal`): menu, picker (fuzzy), prompt, dialog
(`newDialog`), or a form (`modal.form`, a `formBox`: the
folder picker). In the middle of the
screen over the frame dimmed halfway to the background (`dims`, not under
a box that previews there, as Go to Line; `dimmer` rewrites each panel's
piece of a row's SGRs, remembered while the piece stays, drawn once with
`base`), or anchored (`x`, `y`) where the thing it acts on is, as rename over
a symbol and an editor's menu by key (`m`,
`⇧F10`) under the cursor's row (`menuAt`), and the revert question it leads
to; the form sits in the middle over the frame dimmed. An anchored menu that does
not fit below its line opens above it; a box never narrows while it is open (`modal.w`), nor does a
picker shrink (`modal.rows`): 8 rows at least, half the screen at most,
quick open half the screen whatever it lists. A list box is drawn once
while nothing it shows changes (`modal.box`, `boxKey`), its rows from the
escapes of the few styles they use, worked out once (`roleSides`,
`rowParts`), and joined into the frame's rows as the frame is written
(`joinRows`); under a modal the frame and the box are made `wcSafe` apart.
A menu at the
pointer has the frame of a box that takes no keys, a box in the middle the
one of a box that does, its title or its tabs in the top edge (`modal.head`).
A context menu's
groups are `menuGroups`, a rule between them; the editor's go as VS Code's:
the code (definition, references, symbol, rename, quick fix, hover),
formatting, undo, the clipboard, Select All, find, then the file's own.

**The last error** (`failure.go`). `Model.failed` keeps the last error flashed,
whole, and `showFailure` lists it in a menu with nothing to run: what
happened in a sentence, then the output in its own lines without escapes, a
line wider than the screen wrapped; `y` copies it. `gitFailed` opens it by
itself when a git command the user ran printed more than one line or a hook
stopped it, unless another box is open. Everything else (a refresh, a
language server, the daemon) only flashes; the palette's _Show Last Error_ and
a click on the error in the status row open it.

A hint row too long for its width drops whole hints from its end, the
closing one kept last (`fitHints`), rather than cut one.

```text
╭  Select a branch or tag to checkout  ───────╮
│                                             │
│ Search                                      │  input
│─────────────────────────────────────────────│
│ + Create new branch…                        │  always
│ + Create new branch from…                   │  always
│ ◇ Checkout detached…                        │  always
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

Tabs (`modal.tabs`, quick open's) take the title's place: `tab`
`shift+tab` or a click go to one through `setTab`; `note` sits dim at the
right end. Under a query `caps` cut a group short with a `+ N more` row
that goes to the tab named like the group (`modal.more`). A box with tabs
keeps one width, not its items'.

Its input, as every one-line text box, is a `textBox` (`textbox.go`):
bubbles' `textinput` that selects as a file does, `selected` from `anchor`
to the caret, through its own `Update` (`editKey`) and `View`. A click goes
to `Model.clickBox` with the cell of the box's view it landed on, and the
drag after it selects (`dragBox`). The input does not say how far it has
scrolled, so the selection's cells and a click's rune (`runeAt`) are
counted from the caret's cell. The commit message is
bubbles' `textarea`, which selects by itself.

A picker marks the characters its query matched in each label in the
accent, VS Code's `list.highlightForeground` (`fuzzyHits`, `marked`), and
says _No matching results_ when nothing is left.

The folder picker (`dirpick.go`, `newDirPicker`) is a path to type over the
places (home, the XDG user directories, GTK's bookmarks, the folders
holding the projects) and the path's folders: what follows its last slash
filters them, `..` always first, dotted ones once a dot is typed. `tab`
on the path completes it to the folders' common prefix (case aside) and
never leaves it, `↓` does, onto the first folder past `..`; elsewhere `tab`
walks path, places, folders and buttons. `↑` from a column's top is back on
the path, `←` `→` cross the columns; ⏎ or a second click on a folder goes
in, ⏎ on the path too while it names one past its last slash (spelled so,
else the first match; `..` up); ⏎ on a path ending in `/` or the primary
button picks it. Both columns scroll, by
the keyboard and the wheel (`dirForm.wheel`).

A dialog's buttons run `items[0]` (primary, focused) to `cancelItem()`,
drawn primary rightmost with Cancel before it. `←→` `tab` walk, `⏎` runs,
`esc` cancels; the button under the pointer lights without taking the focus
(`modal.hover`).
