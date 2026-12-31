# Configuration and state

How `config.toml` and `state.json` are read and written. Where they are and every
setting: [Settings](../user/settings.md).

## Changes

```text
TUI setting ─┐
pando set ───┴ state.set ─▶ daemon ─ saveConfig ─▶ config.toml
                              ▲  │
config.toml edited ───────────┘  └─ "state" event ─▶ every TUI
  (mtime polled every 0.5 s, reloadConfig)
```

## Adding a setting

A tagged `proto.Settings` field, its default in `defaultConfig`, a `kv` line in
`encode` (without it the setting is never saved) and, if Settings shows it, a row
in `settingsTable`.

## state.json

The daemon writes it (`save`). A TUI sends its per-workspace entries on its
tick, on leaving the workspace and on quitting. `proto.Saved` describes the
fields, `proto.Editors` the editor groups.

| Key                                  | Holds                                                                          |
| ------------------------------------ | ------------------------------------------------------------------------------ |
| `projects`, `worktrees`              | project paths, per project its worktrees' paths, in Sessions order             |
| `sessions`                           | session specs a restarted daemon respawns                                      |
| `busy`                               | per session, what its agent is at, for a restart to say what it cut off        |
| `drafts`                             | per repository, the commit message; `notes:<worktree>`, the notes on its diffs |
| `editors`                            | per workspace, the groups and their tabs: files and views, not diffs           |
| `terminals`                          | per workspace, the Terminal panel; no entry: shut                              |
| `last_workspace`                     | reopened when pando starts outside a repository                                |
| `spaces_folded`, `spaces_pinned`     | project paths                                                                  |
| `seen_env`                           | per program, the configs seen or found                                         |
| `panel_width`, `panel_width_right`   | columns, 40 unless dragged                                                     |
| `panel_left`, `panel_right`          | the tools docked there, in order                                               |
| `panel_hidden`, `panel_hidden_right` | hidden with `ctrl+b` or dragged shut                                           |
| `terminal_height`                    | rows, 12 unless dragged                                                        |
| `active_profile`                     | per agent, what a session with no `env` starts with                            |
| `profile_order`, `agent_order`       | Usage's order of accounts and agents                                           |

An empty value (`""`, `null`, `[]`) forgets an entry. `editors` and `terminals`
also lose a workspace that is not on disk when the daemon starts. `seen_env`
never forgets: edit it out.

## Drafts

Unsaved editor text, a JSON file each in the data dir:
`drafts/<hash of the workspace>/<hash of the path>.json` (`draft.go`). It keeps
the mtime the editor read, so a file changed since asks before it is
overwritten. A save, or a close that discards, drops it. The API: `draft.set`
(no broadcast; empty `text` forgets) and `draft.list`.
