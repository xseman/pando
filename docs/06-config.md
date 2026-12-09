# Configuration and state

Where pando keeps its files, every `config.toml` setting with its default, and
what `state.json` remembers. Keys: [09-keys.md](09-keys.md).

[Files](#files) · [Changes](#changes) · [Settings](#settings) ·
[Tables](#tables) · [Shell](#shell) · [Columns](#columns) · [Keys](#keys) ·
[Language servers](#language-servers-and-formatters) · [Indentation](#indentation) · [Colors](#colors) ·
[state.json](#statejson) · [Drafts](#drafts)

## Files

```text
config   $PANDO_CONFIG_DIR | os.UserConfigDir()/pando (~/.config/pando)
├ config.toml   what you configure, every instance
├ state.json    what pando remembers
├ prompts/<name>.md   saved prompts (alt+i), every instance; the TUI reads them
└ instances/<name>/state.json   what instance <name> remembers
data     $PANDO_DATA_DIR | $XDG_DATA_HOME/pando | ~/.local/share/pando
├ drafts/       unsaved editor text
└ worktrees/<project>/<branch>/   worktrees pando creates
runtime  $PANDO_RUNTIME_DIR | $XDG_RUNTIME_DIR/pando | /tmp/pando-<uid>
├ pando.sock    the socket every client dials (path ≤ ~104 bytes)
├ pando.lock    flock: one daemon per runtime dir
├ daemon.log    daemon stderr: config errors, unknown keys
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
  keys in it are logged, bar `session_position` (gone with the session
  column).
- A file that does not parse is kept; the last good values (at startup the
  defaults) stay and saving is refused until it is fixed.
- A save keeps the file's mode: `chmod 600` it to keep a password written
  into a `[databases]` URL private.

## Settings

| Key                    | Default        | Meaning                                                                        |
| ---------------------- | -------------- | ------------------------------------------------------------------------------ |
| `color_theme`          | `vscode`       | `vscode` (by background), `vscode-dark`, `vscode-light`, `terminal` (ANSI)     |
| `icons`                | `ascii`        | `ascii`, `nerd` (needs a Nerd Font, first run picks it if installed), `emoji`  |
| `activity_bar`         | `side`         | `side` (down the sidebar edge), `top` (above the view)                         |
| `panel_borders`        | `true`         | titled border around each panel                                                |
| `animations`           | `true`         | names morph, counts roll, busy labels shimmer                                  |
| `tooltips`             | `true`         | an icon button's name and key, or a cut session name, in a box by the pointer  |
| `width`                | `40`           | default column width                                                           |
| `width_right`          | `32`           | right                                                                          |
| `left`, `right`        | `[]`           | sidebar columns: [Columns](#columns); `right` starts with Sessions             |
| `hidden`               | `true`         | Explorer shows dotfiles                                                        |
| `explorer_sort`        | `name`         | Explorer files by `name` or `type` (extension, then name), folders first       |
| `auto_reveal`          | `true`         | Explorer selects the editor's file or diff, in front unless Search/Git in use  |
| `git_deco`             | `true`         | Explorer colors entries by git status                                          |
| `git_tree`             | `true`         | Source Control changes as a tree                                               |
| `git_drawers`          | 5 drawers      | Commits, Graph, Branches, Stashes, Remotes; top to bottom, any drawer's title  |
| `git_drawers_folded`   | `false`        | the drawers folded into one Tools row                                          |
| `git_panes`            | none           | per drawer: `open`, `h` rows; the TUI writes it                                |
| `commit_agent`         | `auto`         | writes commit messages: `auto` (first of claude, codex, gemini, opencode)      |
| `commit_style`         | `conventional` | `conventional` (worded as recent subjects), `repository`, `plain`              |
| `diff_view`            | `inline`       | `inline`, `split` (from 90 columns)                                            |
| `diff_full`            | `false`        | a file's diff shows the whole file, not only the changes (`z`)                 |
| `quick_open_view`      | `name`         | a file in quick open: `path`, `name` (its folder after), `tree`; `ctrl+t`      |
| `breadcrumbs`          | `true`         | a file's path under its tab; click a folder to browse it                       |
| `terminal_position`    | `bottom`       | `bottom`, `left`, `right`                                                      |
| `terminal_height`      | `12`           | bottom panel rows                                                              |
| `terminal_open`        | `false`        | panel state for a worktree without its own: the last set                       |
| `shell`                | `""`           | command every terminal opens: [Shell](#shell)                                  |
| `session_highlight`    | `tint`         | waiting, done or failed session: `tint` (pulsing), `steady`, `off`             |
| `spaces_sort`          | `created`      | `created`, `updated` (last input or change of state)                           |
| `spaces_group`         | `workspace`    | `workspace`, `project` (a list each), `time` (Today, …), `state` (Blocked, …)  |
| `spaces_project_sort`  | `manual`       | `manual` (drag, `alt+↑↓`), `updated` (sessions' last input or change)          |
| `spaces_hide`          | `[]`           | states left out: `blocked` `running` `done` `watch` `idle` `asleep` `exited`   |
| `sleep_after`          | `60`           | minutes idle and unused before a session sleeps; `0` never                     |
| `usage`                | `true`         | ask each agent's service for its plan limits: the Usage tab, the status bar    |
| `profile_switch`       | `notify`       | the active profile near a limit: `notify` (offer another), `auto`, `off`       |
| `profile_switch_at`    | `95`           | percent of its fullest shared limit that counts as near, within 50 to 100      |
| `profile_initial`      | `false`        | a session's profile in Sessions by its first letter only                       |
| `usage_sort`           | `profiles`     | Usage's rows in a window: `profiles` (their order) or `use` (fullest first)    |
| `sounds`               | `true`         | sound for a session out of view                                                |
| `sound_done`           | desktop        | file on finish; `""`: bell                                                     |
| `sound_request`        | desktop        | file on a question; `""`: bell                                                 |
| `update_check`         | `true`         | ask GitHub daily for a newer pando                                             |
| `nerd_font_offer`      | `true`         | status bar offers Symbols Nerd Font Mono while no Nerd Font is installed       |
| `claude_background`    | `true`         | resume claude in the background (`pando claude`)                               |
| `vim_mode`             | `false`        | editors open in vim normal mode                                                |
| `word_wrap`            | `false`        | wrap long lines; off, a horizontal scrollbar                                   |
| `tab_size`             | `4`            | cells a tab draws, spaces per indent, unless the file says its own (below)     |
| `insert_spaces`        | `false`        | `tab` inserts `tab_size` spaces, unless the file says its own                  |
| `render_whitespace`    | `selection`    | `·` `→` for blanks: `none`, `boundary`, `selection`, `trailing`, `all`         |
| `markdown_width`       | `80`           | rendered Markdown width, margins included; `0` fills the panel                 |
| `editor_limit`         | `0`            | most editor tabs, least recent closing; `0` none                               |
| `format_on_save`       | `true`         | `ctrl+s` runs the `[format]` tool, else the file's language server             |
| `lsp_diagnostics`      | `true`         | a file's `[lsp]` server starts as it opens; its errors and warnings show       |

Desktop: freedesktop `complete.oga`, `dialog-information.oga`.

A new setting: a tagged `proto.Settings` field, its default in
`defaultConfig` (`internal/daemon/config.go`), a `kv` line in `encode` (which
rewrites the file: no line, never saved), a row in `settingsTable`
(`internal/ui/settings.go`) if Settings shows it: a `checkbox`, or a
dropdown with its `opts`.

## Tables

| Table          | Maps, and built-in defaults                                                                                            |
| -------------- | ---------------------------------------------------------------------------------------------------------------------- |
| `[keys]`       | key to command id, `""` unbinds                                                                                        |
| `[colors]`     | palette key to `#rrggbb` or ANSI 0–255                                                                                 |
| `[lsp]`        | extension or language id to server; go, typescript, javascript built in                                                |
| `[format]`     | extension or language id to formatter; go: `gofmt` built in                                                            |
| `[profiles]`   | per preset, profile name to the `KEY=VALUE` a new session of it can run with                                           |
| `[databases]`  | name to a `postgres://`, `mariadb://`, `mysql://` or `sqlite:///path` URL the Databases view lists; its form writes it |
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

## Columns

```toml
left  = [{ views = ["agents"], width = 22 }, { views = ["files", "git", "search"] }]
right = []
```

Columns run from the screen edge toward main. Views: `files`, `git`, `agents`,
`search`, `github`, `databases`, `terminal`. A flat list is one column; an
unlisted view joins the left column next to main. Without a `right` key,
Sessions (`agents`) has the right side to itself.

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
| the status bar  | Tab Size: the file's own until it closes, a reload keeps it; Auto goes back to the above |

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
the cursor's line pando's own. Its chrome is pando's: ink marks focus, a soft
blue the selected row, and idle sessions are grey; the activity bar, the
editor strip's band and the status bar share VS Code 2026's `#f8f8f8`.

Overrides survive a theme switch; invalid ones are skipped. Keys (`colorKeys`):

- git: `modified` `untracked` `added` `renamed` `deleted` `conflict` `ignored`
- lists: `sel_bg` `sel_unfocused_bg` `sel_fg` `hover_bg` `section_bg` `description` `indent_guide` `list_highlight` (the letters a query matched)
- accent: `accent` `header_accent` `sash_hover`
- buttons: `button_bg` `button_fg` `button_hover_bg` `button_sep` `muted_button_bg` `muted_button_fg`
- inputs: `input_border` `input_bg` `badge_bg` `badge_fg` `keycap_bg` `keycap_fg` `twistie_hover_bg`
- editor: `text_sel_bg` `match_bg` `match_fg` `word_hi_bg` `range_hi_bg` `find_match_bg` `find_hit_bg` `line_highlight_bg` `whitespace` `line_number` `line_number_active`
- diff: `diff_del_bg` `diff_del_word_bg` `diff_add_bg` `diff_add_word_bg` `diff_del_mark` `diff_add_mark` `diff_mod_mark`
- merge: `merge_current_head_bg` `merge_current_bg` `merge_incoming_head_bg` `merge_incoming_bg` `merge_common_head_bg` `merge_common_bg`
- status: `ok` `warn` `error` `attention`
- sessions: `blocked_bg` `limit_bg` `done_bg` `blocked_soft_bg` `limit_soft_bg` `done_soft_bg`
- chrome: `bar_bg` (the side activity bar, the editor strip's band and the status bar) `bar_active_bg` (the open view's tile, a tab under the mouse on the band) `tab_border` `panel_border` `scrollbar_slider` `scrollbar_slider_hover` `scrollbar_slider_active` `scrollbar_track` `overview_ruler_border`
- Markdown: `md_code` `md_code_bg`

## state.json

Written by the daemon (`save`). A TUI sends its per-workspace entries on its
tick, on leaving the workspace and on quitting.

| Key              | Holds; how an entry is forgotten                                |
| ---------------- | --------------------------------------------------------------- |
| `projects`       | project paths in Sessions order                                 |
| `worktrees`      | per project, worktree order from `workspace.move`               |
| `sessions`       | session specs a restarted daemon respawns                       |
| `drafts`         | per repository, the commit message; `""`                        |
| `editors`        | per workspace, the editor groups; `null`, nothing open, gone    |
| `terminals`      | per workspace, panel `open`, `tab`, `max`, `panel`; `null`/gone |
| `last_workspace` | reopened when pando starts outside a repository                 |
| `spaces_folded`  | folded Sessions headings, paths, `time:…`, `pin:…`; sent whole  |
| `spaces_pinned`  | pinned session ids and project paths, in order; sent whole      |
| `seen_env`       | per program, the configs seen or found; never, edit it out      |
| `active_profile` | per agent, what a session with no `env` starts with; `[]`       |
| `profile_order`  | per agent, its accounts' `env` in Usage order; sent whole, `[]` |
| `agent_order`    | the agents in Usage order; sent whole, `[]`                     |
| `profile_names`  | per agent, an account's `env`, blank-joined, to its name; `""`  |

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
both); no `path` is untitled. `terminals` is sent with `terminal_open` and
`left`/`right`, the fallback for a worktree without an entry. "Gone": a workspace no longer on disk when
the daemon starts.

## Drafts

Unsaved editor text, one file per draft in the data dir:

```text
drafts/<hash16(workspace)>/<hash16(path, or "untitled:"+name)>.json
{"ws":"/home/me/app","path":"/home/me/app/main.go","text":"…","mod":"2026-…"}
```

`mod` is the mtime the editor read, so a file changed meanwhile asks before it
is overwritten. The tick sends `draft.set` (no broadcast; empty `text`
forgets); a save or a discarding close drops it. `draft.list` lists them.
