# Review and commit

Changes (`alt+g`) is a tree of what is staged and what is not, with a message
box over it.

![a diff inline and side by side, a line reverted, the rest committed, then a merge conflict resolved](../demo/diff.gif)

| Key       | In Changes                                                |
| --------- | --------------------------------------------------------- |
| `⏎`       | stage or unstage the file; `o` goes into its diff         |
| `v`       | everything uncommitted in one tab, file under file        |
| `a` / `u` | stage / unstage all; `U` stages the untracked             |
| `d`       | discard the file, folder or group, after asking           |
| `c`       | the message box; `⏎` there commits, `↑` older messages    |
| `C`       | commit; amend, and commit and push, are in the menu (`m`) |
| `H`       | the commits, and everything the branch changed            |
| `S`       | sync, or publish a branch with no upstream                |

Under a filter (`/`) all of these take only the files it shows.

During a merge, rebase or cherry-pick the commit continues it, with git's own
message when yours is empty, and always in a rebase. A file with conflicts
counts them beside its tabs; the arrows there go to the previous and next one.

## Read a diff

- **Hidden lines:** changes show with three lines around them. `⏎` or a click
  on a row of hidden lines shows them; find (`ctrl+f`) looks in them too. `z`
  shows the whole file and back.
- **Move:** `]` and `[` go to the next and previous change, `}` and `{` to the
  next and previous file.
- **Side by side:** `s` switches to it and back. A click picks the half the
  cursor moves on, and a copy holds that half's lines only.
- **Selected lines** stage, unstage or revert from the menu (`m`).
- **Scrollbar:** a click on a mark goes to that change.

`v` in Changes opens _Current changes_, every uncommitted file in one tab. One
staged in part is there twice. The tab follows what an agent writes and stays
on the line you read. There, and in a commit, a click on a file's name folds
the file, and `O` opens it on the line.

## History

- `H` lists the commits on the branch, typing filters them; `⏎` on one opens its
  diff.
- On a branch made from the main one the first row, _Everything since main_,
  opens one diff of all the branch committed.
- `H` in a file's diff lists that file's history.

## Notes to the agent

1. Press `c` on a line of a diff, or on selected ones, write what to change and
   press `⏎`. `c` there again edits the note; an emptied one goes.
2. Press `C` to send all the notes of the worktree to its agent in one prompt,
   each with its file, line and the code. With several sessions it asks which.

An agent that waits for your answer gets them only after you gave it one. Notes
not sent yet are kept when you close pando; _Discard Notes…_ in the diff's menu
drops them.

## When git fails

A window shows all that a failed commit, push, pull or checkout printed, its
hooks' output too. A commit that a hook stopped made nothing and keeps your
message. _Show Last Error_ in the palette brings back the last one.
