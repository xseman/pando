# Projects and worktrees

Sessions is a tree: projects you added, their worktrees, and the sessions in
each worktree.

```text
● app          ⌂ develop    project: pando ~/code/app, or `a` in Sessions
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

- Deleting a worktree keeps its branch. One with uncommitted files, submodules or
  a lock stays, and so do its sessions. Closing a project never removes its
  checkout.
- A worktree made from another one hangs under it, after its sessions.
- _Split Sessions_, in the menu of a worktree with two sessions or more, opens
  them side by side.

## Order of the list

- **On top**, in your order: projects with something awake, the one on screen
  and the pinned ones. One you just switched to, or whose last session closed,
  stays there for five minutes.
- **At the bottom**, A–Z under `13 more projects`: those all asleep (`◌` and a
  count) or with no session (a dimmed name).
- **Sessions** stand as you made them. One that starts working or waits for you
  does not move; `alt+a` goes to the next one that waits.
- No project goes on top or sinks while the pointer is over the list or the
  keyboard in it. A pointer left lying there counts for ten seconds.

## Start a session

Press `n`, or click `+` on a row. A menu lists the installed `[agents]` presets
(claude, codex, gemini, agy, grok, opencode, …), the one started last first, then
_terminal_, a plain shell. On a project with several worktrees it asks for one
first, or a new one. A row that ends in `›` opens its menu beside it under the
pointer or with `→`.

When the agent exits, its session closes. A failure stays listed as `exit N`.
