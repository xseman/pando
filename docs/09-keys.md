# Keys

Every key, by where the focus is. Each command is in the palette
(`ctrl+shift+p`) under an id that `[keys]` rebinds
([06-config.md](06-config.md#keys)); `?` shows a summary in the TUI.

[Focus](#focus) · [Everywhere](#everywhere) · [Lists](#sidebar-lists) ·
[Views](#views) · [Terminals](#terminals) · [Files](#in-a-file) ·
[Pickers](#pickers-menus-questions) · [Mouse](#mouse-and-clipboard)

## Focus

A key means what the focused part makes of it (`keyContext`, `keybindings`):

- a session or the Terminal panel: every key but the chords marked T below
- an editable file: printable keys type; ctrl and F-keys stay commands
- a text box (commit message, filter, find): its own keys
- a sidebar list, a diff, a rendering: single letters and every chord

In a terminal and a text box `[keys]` rebinds only pando's own chords; `""`
gives one back, `"alt+e" = ""` to the shell.

Without the kitty keyboard protocol ``ctrl+` `` and `ctrl+space` are one byte:
an editable file takes it as suggestions (the panel is on `ctrl+j` there), a
terminal as the panel (its `ctrl+j` is the app's line feed). Inside tmux the
protocol needs `set -s extended-keys on` and
`set -as terminal-features ",*:extkeys"`. With those, an esc that a mouse report
lands behind within `escape-time` reaches pando as `alt+esc` and the report as
typed text: `unspill` makes it an esc again and drops the text.

## Everywhere

T: also in a terminal; the rest are the shell's there.

| Key                                                    | Action                                                  |
| ------------------------------------------------------ | ------------------------------------------------------- |
| `ctrl+]` T                                             | cycle focus: left sidebar, each editor group, panel, …  |
| `ctrl+shift+p` T, `F1`                                 | quick open's Actions; `ctrl+shift+p` over any modal too |
| `F10`                                                  | Manage menu (⚙): palette, settings, keys, categories    |
| `alt+e` `alt+g` T                                      | the files, the changes; again or `esc`: back            |
| `ctrl+shift+e` `ctrl+shift+g` `ctrl+shift+f` T         | Explorer, Source Control, Search, to stay               |
| `ctrl+shift+h` T                                       | Search with replace                                     |
| ``ctrl+` `` T, `ctrl+j`                                | toggle the bottom panel                                 |
| `ctrl+shift+u`                                         | the panel's Output                                      |
| ``ctrl+shift+` `` T                                    | new shell in the panel                                  |
| `ctrl+shift+↑` `ctrl+shift+↓` T                        | maximize, restore the panel                             |
| `ctrl+b` T, `ctrl+,` T                                 | hide the sidebars, Settings                             |
| `ctrl+0` T, `ctrl+1`…`ctrl+9` T                        | focus sidebar, editor group N                           |
| `ctrl+\`                                               | split: the active tab into a new group on the right     |
| `alt+t` T                                              | quick open's Sessions (`@idle`, `!claude` narrow)       |
| `alt+a` T                                              | the next session waiting on you: blocked, failed, done  |
| `alt+n` T                                              | new tab: a file, a session of the space, new or resumed |
| `alt+s` T                                              | new session in the space in view                        |
| `ctrl+pgup` `ctrl+pgdn` T, `ctrl+shift+tab` `ctrl+tab` | previous, next editor                                   |
| `alt+1`…`alt+9` T                                      | editor N                                                |
| `ctrl+shift+pgup` `ctrl+shift+pgdn` T                  | move the tab: editor, session tab, shell                |
| `ctrl+p` T                                             | quick open; `tab` next tab, `:` line, `@`, `>` commands |
| `ctrl+n`, `ctrl+s`                                     | new untitled file, save                                 |
| `ctrl+enter`                                           | commit                                                  |
| `ctrl+g`, `ctrl+shift+o`                               | go to line, symbol                                      |
| `alt+F5` `shift+alt+F5`                                | next, previous change of the diff or file shown         |
| `alt+F3` `shift+alt+F3`                                | a file's next, previous change in the quick diff        |
| `F8` `shift+F8`, `ctrl+shift+m`                        | next, previous problem; the Problems list               |
| `ctrl+shift+v`, `alt+v` (in a file)                    | rendered Markdown, side by side                         |
| `ctrl+alt+-` `ctrl+-` `alt+,` `super+←`                | back through visited editors                            |
| `ctrl+shift+-` `alt+.` `super+→`                       | forward                                                 |

The empty editor area (the welcome text) focused: `n` new session, `w` new
worktree, `a` add project, `ctrl+n` new file, `q` close pando; in a split
`ctrl+w` `ctrl+d` close that group.

## Sidebar lists

- `↑` `↓` `j` `k`, `pgup` `pgdn`: move, a page
- `g` `home`, `G` `end`: first, last row
- `⏎` `space`, `→` `l`, `←` `h`: activate, unfold, fold or go to the parent
- `m`, right click: context menu
- `ctrl+f`: filter (`⏎` keeps it, `esc` clears); in Sessions `/` too, and
  `⏎` opens the row found
- `tab`: focus main
- `b`, `<` `>`: hide this column, narrow or widen it
- `,`, `?`: settings, help
- `esc`: back where `alt+e` or `alt+g` came from, else the main area
- `q`: close pando, asking first (sessions keep running)
- `ctrl+c`: close pando at once (in Explorer: copy)

## Views

| View           | Keys                                                                                                                                                                                                                                                                                                                                                                                                               |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Explorer       | `⏎` open, `space` show and stay, `shift+↑` `shift+↓` `shift+click` select a run, `ctrl+click` add or drop a row, `n` `N` new file, folder, `R` `F2` rename, `D` `del` delete, `d` duplicate, `ctrl+x` `ctrl+c` `ctrl+v` cut, copy, paste, `s` stage, `e` `$EDITOR`, `o` system app, `O` containing folder, `F` find in folder, `c` `y` `Y` copy name, path, relative path, `.` dotfiles, `C` collapse, `r` refresh |
| Source Control | `⏎` stage, unstage, `o` diff, `O` open, `d` discard, `a` `u` stage, unstage all, `U` stage untracked, `c` message, `C` commit, `S` sync, publish, `B` branch or tag, `H` commits, `t` tree, `{` `}` repository, `r` refresh                                                                                                                                                                                        |
| Sessions       | `⏎` `l` switch, `/` find, `alt+↑` `alt+↓` reorder, `n` session, `w` worktree, `a` add project, `R` rename, `f` flag, `p` pin a project, `z` sleep, `x` `d` `del` kill, delete, close, `o` view options, `r` refresh                                                                                                                                                                                                |
| Search         | `ctrl+f` `/` `i` query, `ctrl+h` replace, `ctrl+i` include, `⏎` open, `o` `space` show and stay, `r` `R` replace in file, all, `alt+c` `alt+w` `alt+r` `alt+p` case, word, regex, preserve case, `t` tree, `ctrl+r` rerun, `x` clear, `C` collapse                                                                                                                                                                 |
| Usage          | `⏎` new sessions start with the profile, `R` `F2` rename, `alt+↑` `alt+↓` reorder, `alt+shift+↑` `alt+shift+↓` reorder agents, `a` switch automatically, `s` sort, `r` `ctrl+r` ask again                                                                                                                                                                                                                          |
| Machines       | `⏎` the machine's page, a project switches there, a machine found is added, `←` `→` fold, `n` new session there, `r` `ctrl+r` reconnect, `u` update pando, `del` `x` remove, `a` add a machine; on the page `←` `→` the other machines, `m` its other actions, `q` closes it                                                                                                                                       |

Commit message: `⏎` commits, `shift+⏎` `alt+⏎` new line, `esc` `tab` leave,
`ctrl+a` all, `home` line start, `ctrl+c` `ctrl+x` copy, cut, `↑` on the top
line an older commit message, `↓` on the bottom line a newer one. Search
boxes: `⏎` `↓` to the results, `tab` next box.

## Terminals

- `ctrl+f`: find in the scrollback; in an app that scrolls itself, on its screen
- `shift+F3`, `F3` (in the box also `⏎` `↑`, `shift+⏎` `↓`): previous (older), next match
- `alt+c` `alt+w` `alt+r`: find: case, word, regex
- `esc` (`ctrl+f` in the box): close find; a click on the terminal keeps the matches
- `pgup` `pgdn` (`shift` too): page the scrollback; the app's when it scrolls itself (the alternate screen, or it takes the mouse)
- `alt+z`: Terminal panel: fit to the content width, scroll sideways
- `ctrl+click` a URL or a `path:line`: open it, in a terminal-browser session (the system's browser without it) or the editor
- right click a link: Follow Link, Copy Link (the URL behind a hyperlink's text) or Copy Path

## In a file

Editable files and read-only views (diff, revision, rendering):

| Key                                  | Action                                                   |
| ------------------------------------ | -------------------------------------------------------- |
| arrows, `shift`+arrows               | move, select                                             |
| `ctrl+←` `ctrl+→`                    | a word back, on (`shift` selects)                        |
| `home` `end`, `ctrl+home` `ctrl+end` | line start, end; file start, end                         |
| `ctrl+↑` `ctrl+↓`                    | scroll the view, the cursor stays                        |
| `alt+shift+→` `alt+shift+←`          | expand, shrink the selection: word, line, brackets, file |
| `ctrl+a`, `ctrl+c`                   | select all, copy the selection (or the whole file)       |
| `ctrl+f`, `ctrl+h`                   | find, replace                                            |
| `F3` `shift+F3`                      | next, previous match with the find box closed            |
| `F12`, `shift+F12`, `F2`             | go to definition, references, rename symbol              |
| `ctrl+k`                             | the language server's hover for the word at the cursor   |
| `ctrl+shift+[` `ctrl+shift+]`        | fold the block at the cursor, unfold the one it heads    |
| `ctrl+.` `alt+⏎`                     | quick fix                                                |
| `ctrl+shift+i`                       | format document                                          |
| `alt+z`                              | word wrap                                                |
| `shift+F10`, right click             | menu: Stage / Unstage / Revert Selected Ranges in a diff |
| `esc`                                | clear the selection, else close and back to the session  |
| `ctrl+w`                             | close, the next tab in its place                         |

Editable only:

- `⏎`, `tab`, `⌫`, `del`: type; `⏎` keeps the indent, `tab` follows the file's indentation
- `(` `,`: the call's parameter hints, active parameter in bold; `esc` closes them
- `ctrl+z`, `ctrl+y` `ctrl+shift+z`: undo, redo
- `ctrl+x`, `ctrl+v`: cut (the line without a selection), paste
- `ctrl+shift+k`, `ctrl+shift+d`: delete the line or selection
- `alt+↑` `alt+↓`: move the line
- `alt+shift+↑`, `alt+shift+↓` `ctrl+d`: copy the line up, down
- `ctrl+/`: toggle a comment on the line or every selected line, in the
  language there (a `<script>`, a code fence); a block where it has no line
  comment (HTML, CSS, Markdown); the selection stays, so a second `ctrl+/`
  takes it back
- `ctrl+space`: suggestions (`⏎` `tab` accept, `esc` close)

Read-only views add letters: `hjkl` `0` `$` move, `b` `f` `space` page, `g`
`G` top, bottom, `n` `N` matches, `y` copy, `w` wrap, `.` quick fix, `s` inline
or split diff (Markdown: side by side), `z` whole file or only the changes in a
file's diff, `p` rendered Markdown, `O` open the
diffed file at the cursor, `H` pick from the file's history (header `←` `→`
step), `e` `$EDITOR`, `o` system app, `m` menu, `q` close. In a diff `]` `[` (`alt+F5`
`shift+alt+F5`) next, previous change; `}` `{` next, previous file; `⏎` on
`N hidden lines` shows them.

Find box: `⏎` `↓` next, `shift+⏎` `↑` previous, `tab` to replace, where `⏎`
replaces and goes on; `ctrl+shift+1` one, `ctrl+alt+⏎` all; `alt+c` `alt+w`
`alt+r` `alt+p` case, word, regex, preserve case; `esc` closes.

## Pickers, menus, questions

- Palette, quick open, menus: `↑` `↓` (`ctrl+p` `ctrl+n`, `tab` `shift+tab`)
  move, `home` `end` first, last row, `pgup` `pgdn` a page, `⏎` runs, `esc` `ctrl+c` close; without a query box `j` `k` move and
  `q` closes. In a path prompt `tab` or `→` takes the suggestion.
- Every one-line text box (a picker's query, a prompt, a list's filter,
  Search, find, a form's) takes a file's keys:
  `shift`+`←` `→` `home` `end` select, `ctrl+←` `ctrl+→` go by the editor's
  words (`shift` selects), `ctrl+a` selects all, `ctrl+c` copies the
  selection, `ctrl+x` cuts, `ctrl+v` pastes; a key or a paste replaces the
  selection. In a picker or a prompt `ctrl+c` closes with nothing selected,
  and a list keeps `home` `end` for its rows. Rename in the Explorer opens
  with the name selected up to its extension.
- Quick open: `tab` `shift+tab` go to the next, previous tab instead,
  `ctrl+t` shows a file by its path, its name or in a tree (Files), `>`
  goes to Actions, `alt+⏎` hands the query to Search.
- A question: `←` `→` `h` `l` `tab` pick a button, `⏎` `space` run it, `esc`
  `q` cancel.
- The folder picker: type a path (what follows its last slash filters the
  folders), `tab` on the path completes it (case aside, `~` to `~/`),
  elsewhere `tab` `shift+tab` path, places, folders, buttons, `↑` `↓` move
  (`↓` off the path onto the first folder, `↑` at the top back), `←` `→`
  places, folders, `⏎` go in (on the path: into the folder it names, ending
  in `/` pick it; on the button: pick it), `⌫` in the folders up, `esc`
  cancel.
- Settings: `↑` `↓` move, `space` `⏎` flip a checkbox or open a
  dropdown (`↑` `↓` `⏎` pick, `esc` back), `←` `→` change the value, `tab`
  `]` `[` the section, `/` search (`↑` `↓` `⏎` what it found, `tab` to the
  rows, `esc` empty it), `q` `esc` `ctrl+,` close.
- The indentation dialog: `↑` `↓` `tab` pick a row, `←` `→` its value, `1`–`8`
  the width, `a` Auto, `⏎` the button (else Apply), `esc` cancel.
- Output (`ctrl+shift+u`): `j` `k` `b` `f` `g` `G` move, `h` `l` `←` `→`
  pan a line wider than the panel, `y` copy the line, `esc` `q` `tab` leave.
- References (`shift+F12`): `j` `k` `b` `f` `g` `G` move, `h` `l` fold, `⏎` go
  and close, `o` `space` go and keep the list, `esc` `q` `tab` close.

## Mouse and clipboard

- Right click: menu. Middle click: close a tab. Double click on the empty
  editor area: untitled file; on the editor strip past its tabs: the welcome
  screen, its keys to a new session or file, the tabs staying open.
- In a file: drag selects, double click a word, triple click a line. In a
  one-line text box too, the triple click everything.
- A file's or session's tab dragged over an editor group: its edge splits the
  group there, its middle or strip moves the tab in. A divider between groups
  drags, a double click evens the two beside it; a click focuses the group,
  the wheel scrolls it where it is.
- Tilt or `shift`+wheel pans. The wheel scrolls a session's scrollback unless
  the app takes the mouse or the alternate screen; scrolled back, the page
  stays on its text as output goes on below.
- A drag over a terminal selects scrollback lines (`lineAt`), following its
  text; the release copies.
- Copies go through `wl-copy`, `xclip`, `xsel` or `pbcopy`, plus OSC 52 (ssh;
  VTE ignores it); `ctrl+v` reads back. The terminal's own paste arrives as a
  bracketed paste.
