# The screen

```text
╭──────────────────────────────────╮╭────────────────╮
│ ≡  Sessions  Files  Changes 5  » ││ ⠴ cart_badge ✕ │   main.go
├──────────────────────────────────┼╯                ╰──────────────────────────╮
│ ● app                            │                                             │
│ ├─ ⠴ cart_badge          running │   session, file, diff or page               │
│ └─ ⑂ feat-login                  ├┬────────┬───────────────────────────────────┤
│    └─ × fix_tests          input ││ bash ✕ │ +                        Problems │
│                                  ├╯        ╰───────────────────────────────────┤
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

Inside a session every key but [pando's own chords](keybindings.md#everywhere) goes
to its program. `⏎` on a file opens it in a tab beside the session's; `esc`
there closes it and returns.

## Editor groups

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
- A group whose session needs you has its tab pulsing in the state's
  [color](sessions.md#session-tabs) until you focus it.

## Panels

- **Bottom panel:** each shell is a tab; `+` or ``ctrl+shift+` `` starts one.
- **Side panel:** a click on a tab shows its view there. Drag the tab into the
  editor area to have the view as a tab of a group, and back onto the panel or
  close it to put it back. Sessions stays in a panel.
- **A file from Files, Changes or Search in such a tab** opens in the group
  beside it, so the list stays.
- **Width:** drag the edge between a side panel and the editor area. Pulled too
  narrow to use, the panel dims, and let go it is hidden. `◧` or `◨` beside the
  tabs brings it back, and so does dragging the edge of the screen.
- **Right panel:** drag a tab of the left panel to the right edge of the screen,
  and back the same way, or right click it and pick _Move to the right_.
- **Under 80 columns** the panels give the main area their room: `alt+e`,
  `alt+g` or `ctrl+0` open them over the session.
