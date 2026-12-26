# The screen

```text
╭──────────────────────────────────╮╭────────────────╮
│ ≡  Sessions  Files  Changes 5  » ││ ⠴ cart_badge ✕ │   main.go
├──────────────────────────────────┼╯                ╰──────────────────────────╮
│ app                              │                                             │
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
- A group whose session needs you has a colored line around its tab, pulsing
  until you focus it: red when it waits or failed, yellow at a plan limit, the
  attention color when it is finished or flagged.

## Panels

- **Bottom panel:** each shell is a tab; `+` or ``ctrl+shift+` `` starts one.
- **Right panel:** drag a tab of the left panel to the right half, and back the
  same way. Usage and Machines only join a panel that is there.
- **Under 80 columns** the panels give the main area their room: `alt+e`,
  `alt+g` or `ctrl+0` open them over the session.
