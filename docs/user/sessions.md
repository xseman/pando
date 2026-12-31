# Sessions

![three claude sessions in worktrees of their own: one finishes, one waits for a yes, and a note on a diff goes back to its agent](../demo/tui.gif)

| Mark | State     | Means                                                      |
| ---- | --------- | ---------------------------------------------------------- |
| `×`  | `blocked` | waits for you: a permission or a question                  |
| `⊘`  | `limit`   | stopped at a plan limit, its row says when it resets       |
| `⠴`  | `running` | works                                                      |
| `⠴`  | `shell`   | at its prompt, a shell command running under it (blue)     |
| `✓`  | `done`    | finished, not looked at yet                                |
| `◆`  | `flag`    | flagged to come back to (`f`), until the flag comes off    |
| `∞`  | `watch`   | between runs of a recurring job: its turns end unannounced |
| `○`  | `idle`    | at its prompt                                              |
| `◌`  | `asleep`  | stopped to free memory; opening it brings it back          |
| `✕`  | `exited`  | failed (`exit N`); a clean exit closes the session         |

- A session that needs you has a tinted row that pulses until clicked
  (`session_highlight`), and can play a sound (`sounds`).
- The flag on a session's row under the pointer flags it, a second click takes
  the flag off. While the session works or waits, its state stays and the flag
  shows beside it.
- The session on screen has its whole row in a deep color of its state, grey when
  idle or asleep, with a bar at its left edge.
- A claude session names its permission mode before its status (`edits`, `plan`,
  `auto` or `ask`) when its profile's `settings.json` starts in another one.
  `bypass` is not shown.

## Session tabs

- A session opens as a tab in the focused editor group, or shows the group that
  has it already. It switches Files and Changes to its worktree.
- The tab has the color of its state: red when it waits or failed, yellow while
  it works or is at a plan limit, the attention color when it is finished or
  flagged. An idle or sleeping one has none.
- Its tab's name goes without the project's: `shop_billing_export` is
  `billing_export` in the project `shop`. The tip has the whole name.
- `ctrl+w`, or the `✕` on the tab, hides it; the session keeps running.
- `alt+n` offers a file, a session of the worktree, a new one or a resumed one;
  `alt+s` goes straight to a new session.
- `alt+t` lists the 3 sessions you had on screen last, the previous one
  selected, over the whole Sessions tree.
- A terminal or a browser (`alt+s`) is only a tab, not in Sessions, until an
  agent runs in it. Closing its tab ends it.
- The sessions of a worktree share the shells of its Terminal panel, which
  outlive them.

## Names

- A session has one name, in snake_case. Set it with `--name`, `R` in Sessions,
  _Rename…_ on its tab, or `/rename` inside claude.
- The name claude makes up for a conversation never becomes the session's. An
  unnamed session shows its terminal title.
- Two sessions of one project cannot share a name.
- A rename in pando reaches a running claude, its prompt box and `/resume`, at
  its next start.

## Subagents and recurring jobs

These list under the session's row:

- **Subagents** of claude, codex, agy and grok, while they work.
- **An agent started by one of its commands**, such as `grok -p …` from
  claude's shell. Linux only.
- **Recurring jobs** that claude, copilot, grok or agy set up for itself
  (`/loop`, `/every`, a cron), on `∞`, until the agent cancels them or its
  process ends.

Rest the pointer on a session or a subagent for a tooltip with the model and
effort it runs on. A session's also has the profile it runs in, with the plan
and its [limits](usage.md): how much of each is used and when it resets. An
agent you typed into a shell, other than claude, has no profile there.
gemini shows a model without an effort; opencode, and agy's subagents, show
neither. On macOS pando reads subagents, jobs and the model of claude only.
