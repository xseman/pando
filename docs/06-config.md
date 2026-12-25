# Configuration and state

Where pando keeps its files, every `config.toml` setting with its default, and
what `state.json` remembers. Keys: [09-keys.md](09-keys.md).

[Files](#files) · [Changes](#changes) · [Settings](#settings) ·
[Tables](#tables) · [Shell](#shell) · [Keys](#keys) ·
[Language servers](#language-servers-and-formatters) · [Indentation](#indentation) · [Colors](#colors) ·
[state.json](#statejson) · [Drafts](#drafts)

## Files

```text
config   $PANDO_CONFIG_DIR | os.UserConfigDir()/pando (~/.config/pando)
├ config.toml   what you configure, every instance
├ state.json    what pando remembers
└ instances/<name>/state.json   what instance <name> remembers
data     $PANDO_DATA_DIR | $XDG_DATA_HOME/pando | ~/.local/share/pando
├ drafts/       unsaved editor text
├ usage-2.json  the plan limits last asked for
└ worktrees/<project>/<branch>/   worktrees pando creates
runtime  $PANDO_RUNTIME_DIR | $XDG_RUNTIME_DIR/pando | /tmp/pando-<uid>
├ pando.sock    the socket every client dials (path ≤ ~104 bytes)
├ pando.lock    flock: one daemon per runtime dir
├ daemon.log    daemon stderr: config errors, unknown keys
├ hosts/        per host: its daemon's forwarded socket and the ssh control socket
└ instances/<name>/   the same for instance <name>, when PANDO_RUNTIME_DIR is unset
```

An instance (`pando --instance NAME`, `PANDO_INSTANCE`) is a daemon with a
socket and a `state.json` of its own; `--instance` drops an inherited
`PANDO_RUNTIME_DIR`, and `default` names the default instance.

## Changes

```text
TUI setting ─┐
pando set ───┴ state.set ─▶ daemon ─ saveConfig ─▶ config.toml
                              ▲  │
config.toml edited ───────────┘  └─ "state" event ─▶ every TUI
  (mtime polled every 0.5 s, reloadConfig)
```

- `pando set KEY VALUE` takes VALUE as JSON, else a string; unknown keys fail.
- `encode` rewrites the file with its own comments; yours are lost. Unknown
  keys are logged, bar those in `dropped`. The first save over a file with a
  `dropped` key copies it to `config.toml.bak`.
- A file that does not parse is kept; the last good values (at startup the
  defaults) stay and saving is refused until it is fixed.
- A save keeps the file's mode.

## Settings

| Key                 | Default     | Meaning                                                                        |
| ------------------- | ----------- | ------------------------------------------------------------------------------ |
| `color_theme`       | `vscode`    | `vscode` (by background), `vscode-dark`, `vscode-light`, `terminal` (ANSI)     |
| `icons`             | `nerd`      | `nerd`, `ascii` (plain text; the default on Windows and over SSH without them) |
| `hidden`            | `true`      | Files shows dotfiles                                                           |
| `menu`              | `button`    | the menus: `button` `≡` before the tabs, `row` on top (from 14 rows), `off`    |
| `diff_view`         | `inline`    | `inline`, `split` (from 90 columns)                                            |
| `shell`             | `""`        | command every terminal opens: [Shell](#shell)                                  |
| `session_highlight` | `tint`      | waiting, done or failed session: `tint` (pulsing), `steady`, `off`             |
| `sleep_after`       | `60`        | minutes idle and unused before a session sleeps; `0` never                     |
| `files`             | `true`      | module: the Files tab, its tree and commands                                   |
| `changes`           | `true`      | module: the Changes tab, the Git commands, the bottom row's branch             |
| `usage`             | `true`      | module: ask each agent's service for its plan limits; the page, the bottom row |
| `machines`          | `true`      | module: the Machines page; hosts and their sessions stay                       |
| `profile_switch`    | `notify`    | the active profile near a limit: `notify` (offer another), `auto`, `off`       |
| `profile_switch_at` | `95`        | percent of its fullest shared limit that counts as near, within 50 to 100      |
| `hosts`             | `[]`        | ssh destinations whose pando this one follows: `pando host add box`            |
| `upload_limit`      | `10`        | most MB a drop sends to a host without asking, files together; `0` none        |
| `sounds`            | `true`      | the desktop's sound for a session out of view that finishes or asks            |
| `update_check`      | `true`      | ask GitHub daily for a newer pando                                             |
| `claude_background` | `true`      | resume claude in the background (`pando claude`)                               |
| `word_wrap`         | `false`     | wrap long lines; off, a horizontal scrollbar                                   |
| `tab_size`          | `4`         | cells a tab draws, spaces per indent, unless the file says its own (below)     |
| `insert_spaces`     | `false`     | `tab` inserts `tab_size` spaces, unless the file says its own                  |
| `markdown_width`    | `80`        | rendered Markdown width, margins included; `0` fills the panel                 |
| `format_on_save`    | `true`      | `ctrl+s` runs the `[format]` tool, else the file's language server             |
| `lsp_diagnostics`   | `true`      | a file's `[lsp]` server starts as it opens; its errors and warnings show       |

A module off is gone with its keys, commands and hints, and so is the work only
it needs: [03-views.md](03-views.md#modules).

A new setting: a tagged `proto.Settings` field, its default in
`defaultConfig` (`internal/daemon/config.go`), a `kv` line in `encode` (which
rewrites the file: no line, never saved), a row in `settingsTable`
(`internal/ui/settings.go`) if Settings shows it: a `checkbox`, or a
dropdown with its `opts`.

## Tables

| Table          | Maps, and built-in defaults                                                                                            |
| -------------- | ---------------------------------------------------------------------------------------------------------------------- |
| `[keys]`       | key to command id, `""` unbinds; in a terminal only pando's own chords                                                 |
| `[colors]`     | palette key to `#rrggbb` or ANSI 0–255                                                                                 |
| `[lsp]`        | extension or language id to server; go, typescript, javascript built in                                                |
| `[format]`     | extension or language id to formatter; go: `gofmt` built in                                                            |
| `[profiles]`   | per preset, profile name to the `KEY=VALUE` a new session of it can run with                                           |
| `[agents]`     | preset to a new session's command: claude, codex, gemini, agy, grok, opencode, shell, terminal                         |
| `[resume]`     | program to its "continue last": claude, codex, opencode, grok, agy                                                     |
| `[resume_id]`  | program to its "continue `{id}`": claude                                                                               |
| `[resume_job]` | program to its "re-attach job `{id}`": claude                                                                          |
| `[stop_job]`   | program to its "stop job `{id}`", run when the session is killed: claude                                               |
| `[resume_env]` | program to the variables naming its config: `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, …                                       |

The last six replace the built-ins (an `[agents]` without `codex` drops it);
the rest add. Resume: [01-architecture.md](01-architecture.md).

## Shell

Every terminal opens the first of `shellCandidates` that starts: `shell`; the
kind's `[agents]` preset, then `shell`'s; `$SHELL` (else `/etc/passwd`);
`bash`; `/bin/sh`. One that fails within two seconds hands over to the next in
the same session (`fallBack`), which says so on screen. On Windows the `shell`
preset is `powershell`, and `powershell`, `cmd` stand in for `bash`, `/bin/sh`.

## Keys

```toml
[keys]
"ctrl+g" = "view.showSearch"
"ctrl+b" = ""                   # unbind
```

An id is the palette label in camelCase (`git.checkoutTo`); `pando doctor`
lists them, bar the contextual `view.closeOtherEditors`, `view.killTerminal`,
`view.nextTerminal`, `view.previousTerminal`. A binding beats pando's own and
never fires in a text box or a terminal, but does in an editable file: a bound
or unbound printable key can no longer be typed there.

## Language servers and formatters

```toml
[lsp]
zig    = ["zls"]                              # by extension
python = ["pyright-langserver", "--stdio"]    # by language id
[format]
ts     = ["prettier", "--stdin-filepath", "$FILE"]
```

The extension beats the language id. A formatter pipes stdin to
stdout; `$FILE` is the path. A file with no formatter but a language server
is formatted by the server. Lookup and TypeScript: [04-preview.md](04-preview.md).

## Indentation

A file indents as its `.editorconfig` says, then as its lines show, then as
`tab_size` and `insert_spaces` say, VS Code's `editor.detectIndentation`
with the EditorConfig extension:

| Source          | Gives                                                                                    |
| --------------- | ---------------------------------------------------------------------------------------- |
| `.editorconfig` | `indent_style`, `indent_size`, `tab_width`; the nearest file wins, up to `root = true`   |
| its lines       | tabs or spaces, by what more lines start with; a level's spaces, by the commonest step   |

Other `.editorconfig` keys (`end_of_line`, `trim_trailing_whitespace`, …)
are not read.

## Colors

```toml
[colors]
accent = "#ff8800"
sel_bg = "8"           # an ANSI color number
```

`vscode-dark` is VS Code's Dark 2026; `vscode-light` is Simple Light
(github.com/xseman/simple-light), its Zed theme's code colors, its VS Code
theme's for the rest; git states take ttt's default-light colors, diffs and
the cursor's line pando's own. Its chrome is pando's: ink marks focus, a light
grey the selected row, and idle sessions are grey; everything stands on the
terminal's own background.

Overrides survive a theme switch; invalid ones are skipped. Keys (`colorKeys`):

- git: `modified` `untracked` `added` `renamed` `deleted` `conflict` `ignored`
- lists: `sel_bg` `sel_unfocused_bg` `sel_fg` `hover_bg` `section_bg` `description` `indent_guide` `list_highlight` (the letters a query matched)
- accent: `accent` `header_accent` `sash_hover`
- buttons: `button_bg` `button_fg` `button_hover_bg` `muted_button_bg` `muted_button_fg`
- inputs: `input_border` `input_bg` `badge_bg` `badge_fg` `keycap_bg` `keycap_fg`
- editor: `text_sel_bg` `match_bg` `match_fg` `word_hi_bg` `range_hi_bg` `find_match_bg` `find_hit_bg` `line_highlight_bg` `whitespace` `line_number` `line_number_active`
- diff: `diff_del_bg` `diff_del_word_bg` `diff_add_bg` `diff_add_word_bg` `diff_del_mark` `diff_add_mark` `diff_mod_mark`
- merge: `merge_current_head_bg` `merge_current_bg` `merge_incoming_head_bg` `merge_incoming_bg` `merge_common_head_bg` `merge_common_bg`
- status: `ok` `warn` `error` `attention`
- sessions: `blocked_bg` `limit_bg` `done_bg` `blocked_soft_bg` `limit_soft_bg` `done_soft_bg`
- lines: `panel_border` (around the panels), `focus_border` (around the tab in front of the panel with the keyboard), `box_border` (the frame of a dialog, a menu or a tip)
- chrome: `scrollbar_slider` `scrollbar_slider_hover` `scrollbar_slider_active` `scrollbar_track`
- Markdown: `md_code` `md_code_bg`

## state.json

Written by the daemon (`save`). A TUI sends its per-workspace entries on its
tick, on leaving the workspace and on quitting.

| Key                 | Holds; how an entry is forgotten                                |
| ------------------- | --------------------------------------------------------------- |
| `projects`          | project paths in Sessions order                                 |
| `worktrees`         | per project, worktree order from `workspace.move`               |
| `sessions`          | session specs a restarted daemon respawns                       |
| `drafts`            | per repository, the commit message; `notes:<worktree>`, the     |
|                     | notes on its diffs as JSON; `""`                                |
| `editors`           | per workspace, the editor groups; `null`, nothing open, gone    |
| `terminals`         | per workspace, panel `open`, `tab`, `max`, `panel`; `null`/gone |
| `last_workspace`    | reopened when pando starts outside a repository                 |
| `spaces_folded`     | folded Sessions headings, paths; sent whole                     |
| `spaces_pinned`     | pinned project paths, in order; sent whole                      |
| `seen_env`          | per program, the configs seen or found; never, edit it out      |
| `panel_width`       | columns of the left panel, 40 unless dragged                    |
| `panel_width_right` | the same of the right panel                                     |
| `panel_left`        | tools docked on the left, in order; sent whole                  |
| `panel_right`       | tools docked on the right, in order; sent whole                 |
| `panel_hidden`      | the panels were hidden with `ctrl+b`                            |
| `terminal_height`   | rows of the Terminal panel, 12 unless dragged                   |
| `active_profile`    | per agent, what a session with no `env` starts with; `[]`       |
| `profile_order`     | per agent, its accounts in Usage's order, each its `env`        |
| `agent_order`       | the agents in Usage's order; sent whole                         |

```json
"editors": { "/home/me/app": { "row": true, "ratio": 0.5,
	"a": { "active": 0, "open": [
		{ "path": "/home/me/app/main.go", "line": 41, "col": 3, "top": 30 },
		{ "path": "", "name": "Untitled-2", "line": 0, "col": 5, "md": 0 } ] },
	"b": { "focus": true, "open": null, "sessions": ["s3"], "session": "s3" } } }
```

`editors` is one group (`open`, `active`, `sessions` its session tabs,
`session` the one in front of the files, `session_at` how many of `open`
come before a session tab moved among them) or a split: `a` and `b` side by side
(`row`) or stacked, `a` taking `ratio` of the room. `focus` marks the group
with the keyboard, `max` on the top entry the focused group alone. It keeps
files, not diffs: 0-based cursor, top row, `md` (0 source, 1 rendered, 2
both); no `path` is untitled. A worktree without an entry in `terminals` has
its panel shut. "Gone": a workspace no longer on disk when the daemon starts.

## Drafts

Unsaved editor text, one file per draft in the data dir:

```text
drafts/<hash16(workspace)>/<hash16(path, or "untitled:"+name)>.json
{"ws":"/home/me/app","path":"/home/me/app/main.go","text":"…","mod":"2026-…"}
```

`mod` is the mtime the editor read, so a file changed meanwhile asks before it
is overwritten. The tick sends `draft.set` (no broadcast; empty `text`
forgets); a save or a discarding close drops it. `draft.list` lists them.
