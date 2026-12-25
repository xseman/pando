# Configuration and state

[Files](#files) · [Changes](#changes) · [Settings](#settings) ·
[Tables](#tables) · [Shell](#shell) · [Keys](#keys) ·
[Language servers](#language-servers-and-formatters) · [Indentation](#indentation) · [Colors](#colors) ·
[state.json](#statejson) · [Drafts](#drafts)

## Files

```text
config   $PANDO_CONFIG_DIR | os.UserConfigDir()/pando (~/.config/pando)
├ config.toml   what you configure, every instance
├ state.json    what pando remembers
└ instances/<name>/state.json   an instance's own
data     $PANDO_DATA_DIR | $XDG_DATA_HOME/pando | ~/.local/share/pando
├ drafts/       unsaved editor text
├ usage-2.json  the plan limits last asked for
└ worktrees/<project>/<branch>/   worktrees pando creates
runtime  $PANDO_RUNTIME_DIR | $XDG_RUNTIME_DIR/pando | /tmp/pando-<uid>
├ pando.sock    the socket every client dials (path ≤ ~104 bytes)
├ pando.lock    flock: one daemon per runtime dir
├ daemon.log    daemon stderr: config errors, unknown keys
├ hosts/        per host: the forwarded and the ssh control socket
└ instances/<name>/   the same for an instance, unless PANDO_RUNTIME_DIR is set
```

An instance (`pando --instance NAME`, `PANDO_INSTANCE`) is a daemon with its own
socket and `state.json`. `--instance` drops an inherited `PANDO_RUNTIME_DIR`;
`default` names the default instance.

## Changes

```text
TUI setting ─┐
pando set ───┴ state.set ─▶ daemon ─ saveConfig ─▶ config.toml
                              ▲  │
config.toml edited ───────────┘  └─ "state" event ─▶ every TUI
  (mtime polled every 0.5 s, reloadConfig)
```

- **`pando set KEY VALUE`** takes JSON, else a string. An unknown key fails.
- **Your comments are lost:** `encode` rewrites the file with its own. The
  file's mode stays.
- **Unknown keys** in the file are logged, except settings pando `dropped`: the
  first save over one copies the file to `config.toml.bak`.
- **A file that does not parse** is kept, and saving is refused until it is
  fixed. The last good values apply, at startup the defaults.

## Settings

| Key                 | Default  | Meaning                                                                                                  |
| ------------------- | -------- | -------------------------------------------------------------------------------------------------------- |
| `color_theme`       | `vscode` | `vscode` (by background), `vscode-dark`, `vscode-light`, `terminal` (ANSI)                               |
| `icons`             | `nerd`   | `nerd`, `ascii`; `ascii` on Windows, over SSH without the icons, and in an existing file without the key |
| `hidden`            | `true`   | Files shows dotfiles                                                                                     |
| `menu`              | `button` | menus: `button` `≡` before the tabs, `row` on top (from 14 rows), `off`                                  |
| `diff_view`         | `inline` | `inline`, `split` (from 90 columns)                                                                      |
| `shell`             | `""`     | what a terminal opens: [Shell](#shell)                                                                   |
| `session_highlight` | `tint`   | waiting, done or failed session: `tint` (pulsing), `steady`, `off`                                       |
| `sleep_after`       | `60`     | minutes idle and unused before a session sleeps; `0` never                                               |
| `files`             | `true`   | module: the Files tab                                                                                    |
| `changes`           | `true`   | module: the Changes tab, the Git commands, the bottom row's branch                                       |
| `usage`             | `true`   | module: the Usage page; ask each agent's service for its plan limits                                     |
| `machines`          | `true`   | module: the Machines page; hosts and their sessions stay                                                 |
| `profile_switch`    | `notify` | the active profile near a limit: `notify` (offer another), `auto`, `off`                                 |
| `profile_switch_at` | `95`     | percent of its fullest shared limit that is near, 50 to 100                                              |
| `hosts`             | `[]`     | ssh destinations whose pando this one follows; `pando host add box` adds one                             |
| `upload_limit`      | `10`     | MB a drop sends to a host without asking; `0` no limit                                                   |
| `sounds`            | `true`   | the desktop's sound when a session out of view finishes or asks                                          |
| `update_check`      | `true`   | ask GitHub daily for a newer pando                                                                       |
| `claude_background` | `true`   | resume claude in the background (`pando claude`)                                                         |
| `word_wrap`         | `false`  | wrap long lines; off, a horizontal scrollbar                                                             |
| `tab_size`          | `4`      | cells a tab draws, spaces per indent ([Indentation](#indentation))                                       |
| `insert_spaces`     | `false`  | `tab` inserts `tab_size` spaces                                                                          |
| `markdown_width`    | `80`     | rendered Markdown, margins included; `0` fills the panel                                                 |
| `format_on_save`    | `true`   | `ctrl+s` runs the `[format]` tool, else the language server                                              |
| `lsp_diagnostics`   | `true`   | language servers start as files open and report problems                                                 |

A module switched off takes its keys, commands and hints with it, and the work
only it needs: [03-views.md](03-views.md#modules).

To add a setting: a tagged `proto.Settings` field, its default in
`defaultConfig`, a `kv` line in `encode` (without it the setting is never saved)
and, if Settings shows it, a row in `settingsTable`.

## Tables

| Table          | Maps, and built-in defaults                                                                    |
| -------------- | ---------------------------------------------------------------------------------------------- |
| `[keys]`       | key to command id: [Keys](#keys)                                                               |
| `[colors]`     | palette key to `#rrggbb` or ANSI 0–255: [Colors](#colors)                                      |
| `[lsp]`        | extension or language id to server; go, typescript, javascript built in                        |
| `[format]`     | extension or language id to formatter; go: `gofmt` built in                                    |
| `[profiles]`   | per preset, profile name to the `KEY=VALUE` its new sessions can run with                      |
| `[agents]`     | preset to a new session's command: claude, codex, gemini, agy, grok, opencode, shell, terminal |
| `[resume]`     | program to "continue last": claude, codex, opencode, grok, agy                                 |
| `[resume_id]`  | to "continue `{id}`": claude                                                                   |
| `[resume_job]` | to "re-attach job `{id}`": claude                                                              |
| `[stop_job]`   | to "stop job `{id}`", run on a kill or a sleep: claude                                         |
| `[resume_env]` | to the variables naming its config: `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, …                       |

The last six replace the built-ins (an `[agents]` without `codex` drops it); the
rest add to them. Resume: [01-architecture.md](01-architecture.md).

## Shell

Every terminal opens the first of these that starts (`shellCandidates`):

1. the `shell` setting
2. the session kind's `[agents]` preset, then the `shell` preset
3. `$SHELL`, else the one in `/etc/passwd`
4. `bash`, `/bin/sh`; on Windows `powershell`, `cmd`

One that fails within two seconds hands over to the next in the same session
(`fallBack`), which says so on screen.

## Keys

```toml
[keys]
"ctrl+g" = "view.showSearch"
"ctrl+b" = ""                   # unbind
```

- **Ids** are palette labels in camelCase (`git.checkoutTo`). `pando doctor`
  lists them, except the contextual `view.closeOtherEditors`,
  `view.killTerminal`, `view.nextTerminal` and `view.previousTerminal`.
- **Reach:** a binding beats pando's own. In a text box and a terminal only
  [pando's own chords](09-keys.md#focus) rebind.
- **An editable file** obeys bindings too: a bound or unbound printable key can
  no longer be typed there.

## Language servers and formatters

```toml
[lsp]
zig    = ["zls"]                              # by extension
python = ["pyright-langserver", "--stdio"]    # by language id
[format]
ts     = ["prettier", "--stdin-filepath", "$FILE"]
```

The extension beats the language id. A formatter reads stdin and writes stdout;
`$FILE` is the path. More: [04-preview.md](04-preview.md).

## Indentation

A file's `.editorconfig` wins (`editorConfig`: `indent_style`, `indent_size` and
`tab_width`, no other key), then what its lines show (`detectIndent`), then
`tab_size` and `insert_spaces`.

## Colors

```toml
[colors]
accent = "#ff8800"
sel_bg = "8"           # an ANSI color number
```

Overrides apply over every theme; invalid ones are skipped. There is no key for
the background, which is the terminal's own, or for the colors of code.
`pando doctor` prints each key's `vscode-dark` value (`colorKeys`).

| Keys                                                                                    | Paint                                                                                                            |
| --------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| `modified` `untracked` `added` `renamed` `deleted` `conflict` `ignored`                 | git states; `ignored` also sleeping sessions                                                                     |
| `sel_bg` `sel_unfocused_bg` `sel_fg` `hover_bg`                                         | the selected row, the same without the keyboard, its text, the row under the pointer                             |
| `description` `list_highlight`                                                          | secondary text, the letters a query matched                                                                      |
| `match_bg` `match_fg`                                                                   | a match in Search and References                                                                                 |
| `accent` `header_accent`                                                                | marks and running shell commands; links and headings                                                             |
| `ok` `warn` `error` `attention`                                                         | session states: idle, working or at a limit, waiting for you, finished or flagged; also messages and problems    |
| `blocked_bg` `limit_bg` `done_bg`, `blocked_soft_bg` `limit_soft_bg` `done_soft_bg`     | `session_highlight`'s tint, the other shade of its pulse                                                         |
| `panel_border` `focus_border` `box_border`                                              | lines around the panels, around the front tab of the panel with the keyboard, the frame of a dialog, menu or tip |
| `sash_hover`                                                                            | an edge that drags, under the pointer                                                                            |
| `section_bg`                                                                            | a file's heading in a diff of several, in the quick diff and in References                                       |
| `button_bg` `button_fg` `button_hover_bg`, `muted_button_bg` `muted_button_fg`          | the main button, also the name of the session on screen; the others                                              |
| `keycap_bg` `keycap_fg`                                                                 | a small button under the pointer                                                                                 |
| `badge_bg` `badge_fg`                                                                   | counts                                                                                                           |
| `input_bg`                                                                              | text boxes                                                                                                       |
| `input_border`                                                                          | rules, quote bars and table lines in rendered Markdown                                                           |
| `md_code` `md_code_bg`                                                                  | code in rendered Markdown                                                                                        |
| `text_sel_bg` `word_hi_bg`                                                              | selected text; the word at the cursor, wherever the file has it                                                  |
| `find_hit_bg` `find_match_bg`                                                           | find's current match, the others                                                                                 |
| `range_hi_bg` `line_highlight_bg`                                                       | the line Go to Line is on, the cursor's line                                                                     |
| `line_number` `line_number_active`                                                      | line numbers, the cursor's                                                                                       |
| `indent_guide` `whitespace`                                                             | the indent guide around the cursor or selected row; the other guides, blanks in a selection                      |
| `diff_del_bg` `diff_add_bg`, `diff_del_word_bg` `diff_add_word_bg`                      | removed and added lines, the words changed in them                                                               |
| `diff_del_mark` `diff_add_mark` `diff_mod_mark`                                         | the marks in the gutter and on the scrollbar                                                                     |
| `merge_current_head_bg` `merge_current_bg`                                              | a conflict's current side: its heading, its lines                                                                |
| `merge_incoming_head_bg` `merge_incoming_bg`                                            | the same of the incoming side                                                                                    |
| `merge_common_head_bg` `merge_common_bg`                                                | the same of the common base                                                                                      |
| `scrollbar_slider` `scrollbar_slider_hover` `scrollbar_slider_active` `scrollbar_track` | the slider, hovered, held; its track, which no theme sets                                                        |

- **`vscode-dark`** is VS Code's Dark 2026.
- **`vscode-light`** is Simple Light (github.com/xseman/simple-light) with ttt's
  git colors and pando's own diffs, cursor line and chrome (`simpleLight`).

## state.json

The daemon writes it (`save`). A TUI sends its per-workspace entries on its
tick, on leaving the workspace and on quitting. `proto.State` describes the
fields, `proto.Editors` the editor groups.

| Key                                | Holds                                                                          |
| ---------------------------------- | ------------------------------------------------------------------------------ |
| `projects`, `worktrees`            | project paths, per project its worktrees' paths, in Sessions order             |
| `sessions`                         | session specs a restarted daemon respawns                                      |
| `drafts`                           | per repository, the commit message; `notes:<worktree>`, the notes on its diffs |
| `editors`                          | per workspace, the groups and their tabs: files, not diffs                     |
| `terminals`                        | per workspace, the Terminal panel; no entry: shut                              |
| `last_workspace`                   | reopened when pando starts outside a repository                                |
| `spaces_folded`, `spaces_pinned`   | project paths                                                                  |
| `seen_env`                         | per program, the configs seen or found                                         |
| `panel_width`, `panel_width_right` | columns, 40 unless dragged                                                     |
| `panel_left`, `panel_right`        | the tools docked there, in order                                               |
| `panel_hidden`                     | hidden with `ctrl+b`                                                           |
| `terminal_height`                  | rows, 12 unless dragged                                                        |
| `active_profile`                   | per agent, what a session with no `env` starts with                            |
| `profile_order`, `agent_order`     | Usage's order of accounts and agents                                           |

An empty value (`""`, `null`, `[]`) forgets an entry. `editors` and `terminals`
also lose a workspace that is not on disk when the daemon starts. `seen_env`
never forgets: edit it out.

## Drafts

Unsaved editor text, a JSON file each in the data dir:
`drafts/<hash of the workspace>/<hash of the path>.json` (`draft.go`). It keeps
the mtime the editor read, so a file changed since asks before it is
overwritten. A save, or a close that discards, drops it. The API: `draft.set`
(no broadcast; empty `text` forgets) and `draft.list`.
