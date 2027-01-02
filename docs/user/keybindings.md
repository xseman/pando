# Keyboard shortcuts

Each command is in the palette (`ctrl+shift+p`) under an id that `[keys]`
rebinds ([settings.md](settings.md#keys)). `?` shows a summary.

[Focus](#focus) · [Everywhere](#everywhere) · [Lists](#lists) ·
[Views](#views) · [Terminals](#terminals) · [Files](#in-a-file) ·
[Pickers](#pickers-menus-questions) · [Mouse](#mouse-and-clipboard)

## Focus

What a key does depends on the focused part (`keyContext`, `keybindings`):

- **A session, the Terminal panel:** it gets every key but the chords marked T.
- **An editable file:** printable keys type, ctrl and F-keys are commands.
- **A text box** (commit message, filter, find): its own keys.
- **A list, a diff, a rendering:** single letters and every chord.

In a terminal and a text box `[keys]` rebinds only pando's own chords. `""`
gives one back: `"alt+e" = ""` returns it to the shell.

### Terminal protocols

- **Without the kitty keyboard protocol** ``ctrl+` `` and `ctrl+space` are one
  byte. An editable file takes it as suggestions (the panel is on `ctrl+j`), a
  terminal as the panel, because `ctrl+j` is the app's line feed.
- **Inside tmux** the protocol needs `set -s extended-keys on` and
  `set -as terminal-features ",*:extkeys"`. An esc followed by a mouse report
  within `escape-time` then arrives as `alt+esc` and typed text; `unspill`
  repairs it.

## Everywhere

T: also in a terminal; the rest are the shell's there. With Files or Changes
switched off, so are its keys here.

| Key                                                    | Action                                                                |
| ------------------------------------------------------ | --------------------------------------------------------------------- |
| `ctrl+]` T                                             | the next: left panel, groups, bottom panel, right panel               |
| `ctrl+shift+p` T, `F1`                                 | quick open's Actions; `ctrl+shift+p` over any modal too               |
| `F10`                                                  | the menus; under `≡` `→` opens one, `←` goes back; in a row they walk |
| `alt+e` `ctrl+shift+e` T, `alt+g` `ctrl+shift+g` T     | the files, the changes; again or `esc`: back                          |
| `ctrl+shift+f` T                                       | a search; `esc`: back                                                 |
| ``ctrl+` `` T, `ctrl+j`                                | the bottom panel, opened or closed                                    |
| ``ctrl+shift+` `` T                                    | new shell in the panel                                                |
| `ctrl+shift+↑` `ctrl+shift+↓` T                        | maximize, restore the panel                                           |
| `ctrl+b` T, `ctrl+,` T                                 | hide the side panels, Settings                                        |
| `ctrl+0` T, `ctrl+1`…`ctrl+9` T                        | focus the side panel, editor group N                                  |
| `ctrl+\`                                               | split: the active tab into a new group on the right                   |
| `alt+t` T                                              | quick open's Sessions (`@idle`, `!claude` narrow)                     |
| `alt+a` T                                              | next waiting on you: blocked, limit, failed, done                     |
| `alt+n` T                                              | new tab: a file, a session, new or resumed                            |
| `alt+s` T                                              | new session in the space in view                                      |
| `ctrl+pgup` `ctrl+pgdn` T, `ctrl+shift+tab` `ctrl+tab` | previous, next editor                                                 |
| `alt+1`…`alt+9` T                                      | editor N                                                              |
| `ctrl+shift+pgup` `ctrl+shift+pgdn` T                  | move the tab: editor, session tab, shell                              |
| `ctrl+shift+t`                                         | reopen the last closed file, again the one before it                  |
| `ctrl+p` T                                             | quick open; `tab` next tab, `:` line, `@` symbol, `>` commands        |
| `ctrl+n`, `ctrl+s`                                     | new untitled file, save                                               |
| `ctrl+enter`                                           | commit                                                                |
| `ctrl+g`, `ctrl+shift+o`                               | go to line, symbol                                                    |
| `alt+F5` `shift+alt+F5`                                | next, previous change of the diff or file shown                       |
| `alt+F3` `shift+alt+F3`                                | a file's next, previous change in the quick diff                      |
| `F8` `shift+F8`, `ctrl+shift+m`                        | next, previous problem; the Problems list                             |
| `ctrl+shift+v`, `alt+v` (in a file)                    | rendered Markdown, side by side                                       |
| `ctrl+alt+-` `ctrl+-` `alt+,` `super+←`                | back through editors                                                  |
| `ctrl+shift+-` `alt+.` `super+→`                       | forward                                                               |

In the empty editor area: `n` new session, `w` new worktree, `a` add project,
`q` close pando; in a split `ctrl+w` `ctrl+d` close that group.

## Lists

In every view, unless its own table says otherwise. Usage, Machines and Settings
take only `↑` `↓` `j` `k` `g` `G` `home` `end` and `⏎` `space` of these.

| Key                            | Action                                                              |
| ------------------------------ | ------------------------------------------------------------------- |
| `↑` `↓` `j` `k`, `pgup` `pgdn` | move, a page                                                        |
| `g` `home`, `G` `end`          | first, last row                                                     |
| `⏎` `space`                    | activate                                                            |
| `→` `l`, `←` `h`               | unfold, fold; in Files `←` on a file goes to its folder             |
| `m`, right click               | context menu                                                        |
| `/`, `ctrl+f`                  | filter: `⏎` keeps it, in Sessions opens the row found; `esc` clears |
| `r`                            | refresh (Files, Changes, Sessions)                                  |
| `C`                            | collapse (Files, Search)                                            |
| `tab`                          | focus main                                                          |
| `b`, `<` `>`                   | hide the panel, narrow or widen it                                  |
| `,`, `?`                       | settings, help; `?` in a diff and the empty main area too           |
| `esc`                          | back where `alt+e` or `alt+g` came from, else the main area         |
| `q`                            | close pando, asking first; the sessions keep running                |
| `ctrl+c`                       | close pando at once (in Files: copy)                                |

## Views

### Files

| Key                                             | Action                                   |
| ----------------------------------------------- | ---------------------------------------- |
| `⏎`, `space`                                    | open, show and stay                      |
| `shift+↑` `shift+↓` `shift+click`, `ctrl+click` | select a run, add or drop a row          |
| `n` `N`                                         | new file, folder                         |
| `R` `F2`, `D` `del`, `d`                        | rename, delete, duplicate                |
| `ctrl+x` `ctrl+c` `ctrl+v`                      | cut, copy, paste                         |
| `c` `y` `Y`                                     | copy name, path, relative path           |
| `s`, `F`, `.`                                   | stage, find in folder, dotfiles          |
| `e`, `o`, `O`                                   | `$EDITOR`, system app, containing folder |

### Changes

| Key                       | Action                                                        |
| ------------------------- | ------------------------------------------------------------- |
| `⏎` `space`, `a` `u`, `U` | stage or unstage the row; stage, unstage all; stage untracked |
| `o`, `v`, `O`             | into the diff, all changes in one tab, open                   |
| `d`                       | discard                                                       |
| `c`, `C`, `S`             | message, commit, sync or publish                              |
| `B`, `H`, `{` `}`         | branch or tag, commits, repository                            |

Commit message: `⏎` commits, `shift+⏎` `alt+⏎` new line, `esc` `tab` leave,
`ctrl+a` all, `home` line start, `ctrl+c` `ctrl+x` copy, cut. `↑` on the top
line takes an older message, `↓` on the bottom line a newer one.

### Sessions

| Key                  | Action                                 |
| -------------------- | -------------------------------------- |
| `⏎`, `space` `←` `→` | open, fold                             |
| `alt+↑` `alt+↓`, `p` | move, pin a project                    |
| `n`, `w`, `a`        | new session, new worktree, add project |
| `R`, `f`, `z`        | rename, flag, sleep                    |
| `x` `d` `del`        | kill, delete, close                    |

### Search

| Key                     | Action                                                              |
| ----------------------- | ------------------------------------------------------------------- |
| `↑` `i` `/`, `ctrl+i`   | query, include and exclude; in them `⏎` `↓` results, `tab` next box |
| `⏎`, `o` `space`        | open, show and stay                                                 |
| `alt+c` `alt+w` `alt+r` | case, word, regex                                                   |
| `t`, `ctrl+r`, `x`      | tree, rerun, clear                                                  |

### Usage, Machines, Settings

A view [in a tab](screen.md#panels), as Settings, closes with `q` `esc` `ctrl+w`.

| View     | Key                        | Action                                                               |
| -------- | -------------------------- | -------------------------------------------------------------------- |
| Usage    | `⏎` `space`                | new sessions start with the profile                                  |
|          | `alt+↑` `alt+↓`            | move it, with `shift` its group                                      |
|          | `r` `ctrl+r`               | ask for the limits again                                             |
| Machines | `←` `→`                    | the other machines                                                   |
|          | `⏎`, `n`                   | go to the machine's projects or the project, new session there       |
|          | `m` `.`, `u`               | its other commands, update pando                                     |
|          | `r` `ctrl+r`               | reconnect                                                            |
|          | `a`, `del` `x`             | add, remove a machine                                                |
| Settings | `⏎` `space`                | turn on or off, or open the dropdown (`↑` `↓` `⏎` pick, `esc` back)  |
|          | `←` `→`                    | change the value                                                     |
|          | `tab` `]`, `shift+tab` `[` | next, previous section                                               |
|          | `/`                        | search: `↑` `↓` `⏎` what it found, `tab` to the rows, `esc` empty it |
|          | `ctrl+,`                   | close                                                                |

## Terminals

| Key                                                      | Action                                                                 |
| -------------------------------------------------------- | ---------------------------------------------------------------------- |
| `ctrl+f`                                                 | find in the scrollback, or on the screen of an app that scrolls itself |
| `shift+F3`, `F3`; in the box also `⏎` `↑`, `shift+⏎` `↓` | previous (older), next match                                           |
| `alt+c` `alt+w` `alt+r`                                  | find: case, word, regex                                                |
| `esc`, in the box also `ctrl+f`                          | close find; a click on the terminal keeps its matches                  |
| `pgup` `pgdn`, also with `shift`                         | page the scrollback, or the app that scrolls itself                    |
| `alt+z`                                                  | Terminal panel: fit to the width, scroll sideways                      |
| `ctrl+click` a URL, a `path:line`                        | open it in terminal-browser (else the system's browser), in the editor |
| a click on an agent's image                              | open it in [a box to zoom it](#questions-and-lists)                    |
| rest the mouse on a link, or right click it              | follow it, open a URL in the system's browser, or copy it              |

An app scrolls itself on the alternate screen or when it takes the mouse.

## In a file

Editable files and read-only views (a diff, a revision, a rendering):

| Key                                  | Action                                                       |
| ------------------------------------ | ------------------------------------------------------------ |
| arrows, `shift`+arrows               | move, select                                                 |
| `ctrl+←` `ctrl+→`                    | a word back, on (`shift` selects)                            |
| `home` `end`, `ctrl+home` `ctrl+end` | line start, end; file start, end                             |
| `ctrl+↑` `ctrl+↓`                    | scroll the view, the cursor stays                            |
| `alt+shift+→` `alt+shift+←`          | expand, shrink the selection                                 |
| `ctrl+a`, `ctrl+c`                   | select all, copy the selection (or the whole file)           |
| `ctrl+f`, `ctrl+h`                   | find, replace                                                |
| `F3` `shift+F3`                      | next, previous match, with the find box closed               |
| `F12`, `shift+F12`, `F2`             | go to definition, references, rename symbol                  |
| `ctrl+k`                             | the language server's hover at the cursor                    |
| `ctrl+shift+[` `ctrl+shift+]`        | fold the block at the cursor, unfold the one it heads        |
| `ctrl+.` `alt+⏎`                     | quick fix                                                    |
| `ctrl+shift+i`                       | format document                                              |
| `alt+z`                              | word wrap                                                    |
| `shift+F10`, right click             | menu; in a diff it stages, unstages or reverts the selection |
| `esc`                                | clear the selection, else close and back to the session      |
| `ctrl+w`                             | close, the next tab in its place                             |

### Editable only

| Key                                   | Action                                                                                                                     |
| ------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| `⏎`, `tab`, `⌫`, `del`                | type; `⏎` keeps the indent, `tab` follows the file's indentation                                                           |
| `(` `,`                               | parameter hints, the active one in bold; `esc` closes them                                                                 |
| `tab`, `shift+tab`                    | over whole selected lines: indent them, take one level back; `shift+tab` alone the cursor's line                           |
| `ctrl+z`, `ctrl+y` `ctrl+shift+z`     | undo, redo                                                                                                                 |
| `ctrl+x`, `ctrl+v`                    | cut (the line without a selection), paste                                                                                  |
| `ctrl+shift+k` `ctrl+shift+d`         | delete the line or selection                                                                                               |
| `alt+↑` `alt+↓`                       | move the line                                                                                                              |
| `alt+shift+↑`, `alt+shift+↓` `ctrl+d` | copy the line up, down                                                                                                     |
| `ctrl+/`                              | comment out, again back in, in the language at that place; the selection stays; HTML, CSS and Markdown get a block comment |
| `ctrl+space`                          | suggestions (`⏎` `tab` accept, `esc` close)                                                                                |

### Read-only views

| Key                                       | Action                                                             |
| ----------------------------------------- | ------------------------------------------------------------------ |
| `hjkl` `0` `$`, `b`, `f` `space`, `g` `G` | move, page back, page on, top and bottom                           |
| `n` `N`, `y`, `w`, `.`                    | matches, copy, wrap, quick fix                                     |
| `s`                                       | inline or split diff; Markdown: side by side                       |
| `z`                                       | a file's diff: the whole file, or only the changes                 |
| `p`                                       | rendered Markdown                                                  |
| `O`                                       | open the diffed file at the cursor                                 |
| `H`                                       | the file's history, or the commits in a commit's diff              |
| `e`, `o`, `m`, `q`                        | `$EDITOR`, system app, menu, close                                 |
| `]` `[`, `}` `{`                          | in a diff: next, previous change; file                             |
| `⏎` on `N hidden lines`                   | show them                                                          |
| `space` on a file's heading               | fold or show it, in a diff of several                              |
| `space` on a video or a moving image      | pause it, play it on                                               |
| `c`, `C`                                  | write a note to the agent on the line or selection, send the notes |

### Find box

| Key                             | Action                                     |
| ------------------------------- | ------------------------------------------ |
| `⏎` `↓`, `shift+⏎` `↑`          | next, previous match                       |
| `tab`                           | to replace, where `⏎` replaces and goes on |
| `ctrl+shift+1`, `ctrl+alt+⏎`    | replace one, all                           |
| `alt+c` `alt+w` `alt+r` `alt+p` | case, word, regex, preserve case           |
| `ctrl+h`                        | show or hide the replace box               |
| `esc`, `ctrl+f` in the query    | close                                      |

## Pickers, menus, questions

### Palette, quick open, menus

| Key                                           | Action                                                          |
| --------------------------------------------- | --------------------------------------------------------------- |
| `↑` `↓`, `ctrl+p` `ctrl+n`, `shift+tab` `tab` | move                                                            |
| `home` `end`, `pgup` `pgdn`                   | first, last row; a page                                         |
| `⏎`, `esc` `ctrl+c`                           | run, close                                                      |
| `j` `k`, `q`                                  | without a query box: move, close                                |
| `→`, `←` `esc`, `F10`                         | in menus with `›` rows: open one, go back, close                |
| `tab` `→`                                     | in a path prompt: take the suggestion (`↑` `↓` the others)      |
| `tab` `shift+tab`, `>`, `alt+⏎`               | in quick open: next, previous tab; Actions; the query to Search |
| `⏎`, `alt+⏎`                                  | in the commits (`H`): open one, copy its hash                   |

### One-line text boxes

Every one takes a file's keys: `shift`+`←` `→` `home` `end` select, `ctrl+←`
`ctrl+→` go by words (`shift` selects), `ctrl+a` all, `ctrl+c` `ctrl+x` `ctrl+v`
copy, cut, paste. In a picker or a prompt `ctrl+c` closes when nothing is
selected. A list keeps `home` `end` for its rows. Rename in Files opens with the
name selected up to its extension.

### Folder picker

| Key                         | Action                                                             |
| --------------------------- | ------------------------------------------------------------------ |
| typing on the path          | what follows the last `/` filters the folders                      |
| `tab` on the path           | complete it                                                        |
| `tab` `shift+tab` elsewhere | path, places, folders, buttons                                     |
| `↑` `↓`, `←` `→`            | move (from the path to the folders and back); places, folders      |
| `⏎`                         | go into the folder; on a path ending in `/` or the button, pick it |
| `⌫` in the folders, `esc`   | up, cancel                                                         |

### Questions and lists

- **A question:** `←` `→` `h` `l` `tab` pick a button, `⏎` `space` run it, `esc`
  `q` cancel.
- **A prompt:** `⏎` takes what is typed, `esc` cancels, by key or by a click on
  them under the box.
- **Interrupted sessions:** `↑` `↓` `j` `k` move, `space` ticks, `a` ticks all or
  none, `⏎` continues the ticked, `esc` `q` not now.
- **The last error:** `↑` `↓` `PgUp` `PgDn` scroll, `y` copies, by key or by
  a click on it under the box, `esc` `q` close.
- **An image:** the wheel or `+` `-` zoom, a drag or the arrows move it, `0` fits
  it to the box, `space` pauses a moving one, `esc` `q` or a click closes.
- **References and Problems:** `j` `k` `b` `f` `g` `G` move, `h` `l` fold, `⏎`
  goes and closes, `o` `space` go and keep the list, `esc` `q` `tab` close.

## Mouse and clipboard

Dragging, groups and tabs: [02_ui-layout.md](../internals/02_ui-layout.md#dragging).

- **Right click:** a menu; on a panel's tab the moves a drag makes.
- **A tab:** a middle click or its `✕` closes it. A double click past the tabs
  shows the empty screen, the tabs staying open.
- **Double click** on the empty editor area: untitled file.
- **Changes:** a click shows the file's diff, a double click keeps it. The
  buttons on the row under the pointer open, discard, stage and unstage. A click
  on a file's heading in a diff of several folds it.
- **Sessions:** a click on a project opens its checkout; before its name, it
  folds it. Resting on a host's name shows [its card](machines.md).
- **Text:** drag selects, double click a word, triple click a line (all of a
  one-line box). In a terminal a drag selects scrollback; the release copies.
- **The wheel** scrolls a session's scrollback unless the app scrolls itself;
  scrolled back, the page stays on its text as output goes on. Tilt or
  `shift`+wheel pans.
- **The bottom row:** a click on anything but the keys does what its tip says.
- **Copies** go through `wl-copy`, `xclip`, `xsel` or `pbcopy`, plus OSC 52 for
  ssh (VTE ignores it). `ctrl+v` reads back.
