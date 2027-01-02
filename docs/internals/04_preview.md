# Preview and editor

How the main area shows files, diffs and commits, and how a file becomes an
editor. Keys: [keybindings.md](../user/keybindings.md); editor and draft
storage: [06_config-and-state.md](06_config-and-state.md).

- [Kinds and loading](#kinds-and-loading)
- [Text model](#text-model)
- [Editors and editing](#editors-and-editing)
- [Diffs and revisions](#diffs-and-revisions)
- [Markdown](#markdown)
- [Folding](#folding)
- [Untitled buffers and drafts](#untitled-buffers-and-drafts)
- [Merge conflicts](#merge-conflicts)
- [Suggestions and formatting](#suggestions-and-formatting)
- [Language servers](#language-servers)

## Kinds and loading

One `preview` struct (`preview.go`) serves every kind. Only `pvFile` is
editable, and not when truncated or shown as a rendering (`editable`).

| kind       | Content                                        | Opened by                          |
| ---------- | ---------------------------------------------- | ---------------------------------- |
| `file`     | a file, chroma-highlighted; or an untitled one | Files ⏎, quick open, search hit    |
| `diff`     | working tree or index diff of one file         | Changes: a click, `o`              |
| `show`     | a commit, or a range of them (`git.Show`)      | `H`'s list                         |
| `rev`      | what one revision changed in the open file     | `H` in a diff, _Show file history_ |
| `all`      | everything uncommitted (`git.Uncommitted`)     | `v` in Changes, _Open all changes_ |

- **Loading:** `load` fetches and renders in a `tea.Cmd`; `onLoad` drops an
  answer whose `id` no longer matches. Keys and pastes that come meanwhile wait
  for the file (`typeAhead`); a read-only one drops their text.
- **Limits:** a file over 1 MiB or 5000 lines loads truncated and read-only; one
  edited past 5000 lines stays whole and editable while its tab is open. A line
  over 20 000 bytes stays plain (`maxTokenize`).
- **Live reload:** every 2 s, `reloadIfLive` reloads a clean `file`, a `diff` or
  `all` whose file or git state moved (`stamp`). Unsaved text wins over the
  disk.
- **An emptied `diff`**, as after Stage all, follows its changes to the other
  side, index or working tree, with its tab (`previewMsg.flipped`).
- **Binary files:** a file with a NUL in its first 8000 bytes is a card with its
  name, type, size and an Open with default app button (`binaryCard`).
- **Images:** a terminal with kitty images draws PNG, JPEG and GIF files up to
  32 MiB under the card (`showImage`), a host's from memory, read over ssh
  (`imageData`). A JPEG or GIF past `maxStillPixels` keeps only its card. The
  placeholders' id has a third diacritic of 1, which keeps it apart from a
  session's images. `placeImages` fits it anew after any change of size.
- **The box of an image** (`imagebox.go`): a click opens it, on an agent's image
  (`sessionimage.go`) ahead of an app that takes the mouse. It shows the image as
  its tab or its session has it by now (`followImage`) and has every key, click
  and paste, so none answers a question the box hides.
- **Moving images and video** (`player.go`): the first picture goes as an image
  does, the next ones as RGBA in temporary files, so a terminal that reads none
  (SSH) keeps the first. `pictures` decodes a GIF a frame at a time and has
  `ffmpeg` make those of an APNG or a video (`isVideo`), which waits while its
  pipe is not read. A `playback` has one `step` or one `playMsg` under way:
  `onPlay` asks for the next picture only while the editor is on screen, and
  ends the playback, `ffmpeg` with it, once no editor holds it. The frame is not
  drawn anew.

### Drawing rows

- `rowIn.draw` draws only the visible part of an unwrapped line, so a frame costs
  the rows' width, not their lines' (`BenchmarkViewLongLine`). A highlighted row
  goes through a `brush`: the line's cells first, then what lies on them.
- A row is drawn only from its `rowIn`, and one whose `rowIn` the last frame had
  is reused wherever it stands now (`drawRow`). While `rowsState` is the same,
  a row is taken by its number without reading either. So whatever a row's look
  depends on must be in both.
- Lines are never changed in place: an edit puts new slices in (`replain`), and
  what is kept about a line is known by its address.
- `TestFrameMemos` compares random edits with frames drawn anew.

### Code colors

- `codeLooks` uses Simple Light's colors on a light background and the same
  rules in other shades on a dark one.
- `refiner` retypes chroma's tokens first, as VS Code's grammars tell them apart:
  control keywords, and in JavaScript and TypeScript functions, classes and
  constants.
- `mdLexer` is chroma's Markdown lexer and one rule that takes plain text whole. Its
  tokens must stay the same (`FuzzMarkdownLexer`).

## Text model

```text
buffer.lines   raw runes, tabs kept       ◀── edits, save, language server
     │  docCol / displayCol  (rawPos / dispPos)
     ▼
plain[][]      tabs as tab_size spaces    ◀── cursor, selection, copy
lines[]        the same, styled           ◀── drawing only
meta[]         diff rows: old/new number, kind (c a d h p f)
     │  rows(w)
     ▼
vrow{line, from, to}   screen rows; wrapped when wrap is on
```

- **Positions:** `pos{line, col}` is a display position into `plain`; `anchor`
  is the other end of a selection. Styles never enter `plain`, so copy gives
  code.
- **Tabs:** a tab is `tabW` spaces, not a run to the next stop. `tabW` is the
  active editor's, and `setPreview` sets it before the load renders, so a tab
  coming back draws at its own width.
- **Indentation:** a file's `.editorconfig`, then its own lines, win over
  `insert_spaces` and `tab_size` (`indentOf`, `indent.go`).
- **Edits:** every change goes through `preview.edit` (display columns) or
  `editRaw` (buffer columns) into `buf.apply`, which records the undo.
- **Clean again:** undo or redo back to the saved text makes the editor clean,
  so the live reload follows the disk. A restored draft is not clean until a
  save.
- **Coloring edits:** `highlighter` lexes from the last line start the edit cannot
  have changed anything before, to the first after it where the lexer's states
  are the same as last time. The colors are a whole highlight's
  (`FuzzHighlightEdit`). A template (Svelte, ERB) cannot go on from the
  middle: an edit colors only its own lines, until an undo or a save.

### Marks in the text

Files only:

- **Whitespace** shows as `·` and `→` in a selection (`blankMarks`).
- **The cursor's line** is lit in `line_highlight_bg` (`lineHi`), not while text
  is selected. A diff tint, a conflict or Go to line's line wins.
- **Indent guides** step by what most lines indent by, else `tabW`; the cursor's
  block is lit (`indentGuides`).

### Change marks and quick diff

The gutter's first column marks changes against the file's staged text
(`gutter.go`): `▎` added or modified, by color, `▾` deleted below (`▴` above the
first line). The scrollbar marks them too, under the problems, and a click there
goes to one.

- `diffChanges` runs in a command after each edit. Past `maxEdits` all between
  the common start and end counts as one change.
- Staged changes are marked against the committed text in a second shade, where
  no unstaged mark is.
- A click on a mark or `alt+F3` opens the quick diff (`quickdiff.go`), a zone
  under the change. Its rows are the editor's own (`vrow{line: -1, from: k}`),
  so it scrolls with the text, and the editor keeps the keyboard.
- Stage writes the change into the index, and is refused when the staged text
  moved (`git.StageChange`). Revert is undoable.

## Editors and editing

- **Transient editors:** Files, Search and Changes open a `transient` editor
  (italic), whose tab the next one takes. An edit or a double click keeps it
  (`pin`). Quick open, F12 and menus open pinned.
- **History:** every jump is an entry for Go back with cursor and scroll. It
  keeps the file's text only while that has unsaved edits (`historyEntry`).
- **Reopen closed:** `ctrl+shift+t` brings back the last closed file at its
  cursor, without discarded edits. It remembers 20 per worktree, in memory only
  (`reopenClosed`).
- **Restart:** `saveEditors` sends the groups to the daemon, `restoreEditors`
  reopens them, pinned. A `rev` comes back as its file, diffs and commits not at
  all.
- **Go to line** takes `:120`, `:120:5`, `:120,5`. In a diff it counts the
  file's lines.
- **Keys:** `preview.key` offers a key to `compKey` (suggest), `findKey`, then
  `editKey`; the first to claim it wins.

| Command                   | How it works                                                |
| ------------------------- | ----------------------------------------------------------- |
| Copy / Move line up, down | one splice, one undo step                                   |
| Toggle line comment       | the language's token, else a block; `toggleComment`         |
| Sort lines ascending      | the selected lines or the whole file; palette and menu only |
| Expand / Shrink selection | word, trimmed line, line, bracket pairs, file; `smartSel`   |
| Save                      | asks before overwriting a newer file; `errChangedOnDisk`    |
| Find (`ctrl+f`)           | case, word, regex; read-only kinds have it too              |
| Replace (`ctrl+h`)        | `$1` in regex mode, preserve case; all is one undo          |

- `commentOf` finds the comment syntax by file name, extension, then lexer.
  Inside a `<script>`, a `<style>` or a code fence `commentIn` takes that
  language's.
- Expand selection finds brackets without a lexer, so one in a string counts.
- `hlWord` paints the other places of the identifier under the cursor, but not
  while it is being typed.

## Diffs and revisions

```text
inline                                side by side (diff_view = "split")
 12    - foo := 1                      12 - foo := 1      │ 12 + foo := 2
    12 + foo := 2                      13   bar()         │ 13   bar()
 13 13   bar()
 old new mark code
```

- `renderDiff` tints rows and changed words. `tokenLines` lexes an approximate
  old and new file, so a string opened on a context line colors both sides.
- A changed mode or name stands over the lines as git tells it.
- Over `maxPreviewLines` rows the rest is cut, a last row saying how many
  (`cutLines`); the title still counts every change (`cutOf`).
- Side by side falls back to inline under 90 cells (`splitMinW`). Its cursor is
  on one half (`oldHalf`): moving, dragging and copying stay on that half,
  staging takes both.
- `y` with no selection copies the patch as fetched, full context included.

### Unchanged lines

- Diffs of a tracked file, a commit and _Current changes_ are fetched with full
  context (`unfolds`) and folded in the view: three lines around each change,
  the rest a row `N hidden lines` (`shownRows`).
- ⏎, a click, Go to line or a find match unfolds a gap in place. It stays
  unfolded over a reload, even with a new change inside (`gapLines`).
- `z` shows a file's diff whole, or folds every gap again (`refull`).
- A diff over `maxPreviewLines` and a merge's combined diff are `fixed`: fetched
  with git's own three lines, so their gaps do not unfold.

### Moving

- The cursor is a whole diff line. A file's diff opens on its first change, a
  commit at its top. A reload and a tab coming back keep their place.
- `]` `[` go to the next and previous change, around the ends (`gotoChange`). A
  deletion and its additions are one change.
- `}` `{` go to the next and previous file: in the same tab for several files,
  else among those in Changes (`stepFile`).
- `s`, `z` and a live reload keep the cursor's line on its screen row
  (`keepPlace`, `findPlace`).

### Scrollbar marks

`vbar.marked` draws the changes; its comment has the geometry.

- A cell holds eight marks (`barSlots`), so no change is too short to show.
  Where marks share a slot, a deletion wins over an addition, that over a
  changed line.
- A row in view is marked on the slider, one out of view off it (`slotOf`).
- A click on a mark goes to its change, another click to the cell's next
  (`markAt`).

### Staging lines

- The context menu (`m`, `shift+F10`) stages, unstages or reverts the selected
  lines, or without a selection the change under the cursor, side by side the
  cursor's row (`changedRows`).
- Untracked and conflicted files have no such actions. In _Current changes_ a
  selection over two files is refused (`pickLines`).
- A renamed file's diff is against the path it had, and its lines unstage as
  any. A file that became a symlink has no such actions.
- Revert asks first, and reverts what the question was about even when the diff
  reloads meanwhile (`confirmRevert`).
- `git.ApplyLines` does the work ([05_git.md](05_git.md)).

### File history

`H` in a diff, and _Show file history_ anywhere, lists the file's revisions
(`pickRev`). Each opens as a `rev` diff, entry 0 is the uncommitted change. In a
commit's diff `H` lists commits instead.

### Several files

`multidiff.go`: a commit, a range and _Current changes_ (`all`) show their files
one under another.

```text
 total.go internal/cart · not staged                      +3 −3    fileRow, on section_bg
 10    - func Total(items []Item) int {
    10 + func Total(items []Item, card *GiftCard) int {
                                                                   a blank row between files (compact)
 giftcard.go internal/cart · staged                      +19 −0
```

- **Order in _Current changes_:** conflicts, the working tree's changes by path,
  then the staged ones. A file staged in part is there twice (`fileKey`).
- **Limits:** `maxPreviewLines` rows a file, 50 000 in all (`maxDiffRows`). A
  last row says how many are left out.
- **Folding a file:** a click or `space` on its heading, Collapse all files, or
  the button beside the tabs (`foldFile`, `foldAll`). Find unfolds it for a
  match, a copy takes what it hides, `}` stops on it and `]` goes past it.
- **Reload:** when git's state or a changed file's time or size moved, one load
  at a time. A patch that did not change keeps its rendered rows (`diffBlock`),
  so an agent's write renders one file.
- **Rows shown:** each file's are cut out once, where it is rendered
  (`diffCut`), and `compact` joins the cuts: a load or a fold copies rows. Only
  a file with a gap unfolded is cut again.
- **After a reload** the cursor, the selection and the folds are found again by
  file and line, also in a file staged meanwhile (`spotted`, `moveFolds`).

### Notes to the agent

`notes.go`: `c` in a diff writes a note on the cursor's line or the selected
ones, `C` sends the worktree's notes to its agent as one prompt.

```text
    17 +     return card.Take(sum)
           ▌ What if the card holds less than the sum?
```

- **Storage:** notes are the draft `notes:<worktree>` in the state, so they
  outlive the TUI and every attached one shows them.
- **Place:** a note stands under its line, else under the nearest that reads the
  same, else the nearest shown, and then says `line N:` first (`noteRow`). One
  whose file is not in the diff is not drawn, but still sent.
- **Rows:** a note's rows are never in `plain` or `meta`, so the cursor, a copy,
  find and staging pass them by.
- **Sending:** `C` takes a session whose agent runs or sleeps, and asks when
  there are several (`noteTakers`). An agent that waits for an answer is
  refused, because the text would answer it. The notes leave the diff at once
  and come back when sending fails.

```text
internal/cart/total.go:10-17
> func Total(items []Item, card *GiftCard) int {
> … (five lines at most)
Make the card optional.
```

A deleted line's place ends in `(deleted)`, a commit's in `in <commit>`.

## Markdown

`md` is 0 source, 1 rendered (`ctrl+shift+v`), 2 side by side (`alt+v`). A
rendering is read, not edited, so it has no cursor.

- goldmark parses CommonMark + GFM and `markdown.go` lays it out like glow.
  Images are `[image: alt]`, HTML looks as on GitHub, without CSS.
- `markdown_width` caps the width, but not side by side.
- Side by side both halves scroll by the same rows, so the rendering runs a
  little ahead of the source: it drops a code block's fences (`sideBody`).
- `mdBlocks` keeps the layout by top-level block. An edit parses and lays out
  only the blocks around it, all of them when a link label comes or goes
  (`FuzzMarkdownBlocks`).

## Folding

`filefold.go`: a file folds by indentation. A block is the lines indented deeper
than its header, so a closing brace stays in view (`foldRanges`).

- The gutter shows `▾` on every block while the pointer is over it, `▸` on a
  folded one always. A click there folds or unfolds.
- `ctrl+shift+[` folds the innermost block at the cursor, `ctrl+shift+]` unfolds
  the one it heads. Both need the kitty keyboard protocol; the palette has the
  same commands, and Fold all and Unfold all.
- The cursor steps over a folded block. A jump into one opens it (`follow`).
- An edit moves the folds below it along (`shiftFolds`).
- Folds stay with the tab, not across a restart.

## Untitled buffers and drafts

`draft.go`:

- **Untitled:** `ctrl+n` opens a `file` with no path. It is plain text until
  `ctrl+s` asks where to save it (`saveAsPrompt`). In a host's worktree the file
  is saved on that host. Its name ends in an id the tab does not show, so the
  drafts of two TUIs stay apart (`untitledName`).
- **Drafts:** every dirty editor is one. `saveDrafts` sends it on the tick, on
  quit and before a workspace switch, `onDrafts` puts it back. It compares with
  what this TUI sent, so two TUIs do not rewrite each other. What the daemon has
  not taken, as while it restarts or its disk is full, waits in `unsent`,
  whatever workspace it is of: every tick sends it again (`sendDrafts`), it goes
  over what the daemon lists, and quitting asks first (`onQuit`).
- **Newer file on disk:** a draft keeps its mtime, so saving still asks after a
  restart.
- **Closing** unsaved text asks; Close all editors skips dirty tabs.
- **Deleted file:** its unsaved text stays open, survives a restart, and
  `ctrl+s` writes the file again.
- **Encoding:** a file keeps its line endings. One that is not UTF-8 opens
  read-only, because saving would rewrite the bytes the text does not show.

## Merge conflicts

`conflict.go` finds conflict blocks in the text alone, by VS Code's rules, so
git need not know of them (`parseConflicts`).

- The header line has Accept current, Incoming and Both, with shorter labels
  where the full ones do not fit (`conflictSuffix`). The menu has them for the
  conflict under the cursor, and Accept all current, incoming and both.
- `1/2 ▲ ▼` beside the tabs counts the conflicts and steps through them.
- An accept is one undo step.

## Suggestions and formatting

- **Suggestions** (`complete.go`) are no modal: the list takes only its own keys
  (`compKey`). The file's words show at once, the server's completions after an
  80 ms tick.
- They open by themselves in files with a language, not in a line comment
  (`autoSuggest`), and on `ctrl+space` anywhere.
- **Formatting** (`format.go`) pipes the text through the `[format]` tool, found
  by extension, language id, then defaults (`commandFor`). A failing tool
  changes nothing, and only lines that differ are replaced.
- Without a tool the language server formats, told the file's indentation
  (`lspFormat`).
- Both run on the update loop and freeze the TUI meanwhile: the tool for at most
  10 s, the server for 3 s. A server still starting formats the next time.

## Language servers

`internal/lsp` covers definition, references, rename, symbols, completion,
hover, parameter hints, formatting, code actions and diagnostics, pushed or
pulled (TypeScript 7).

```text
F12, shift+F12 ─▶ lspGo ─▶ tea.Cmd ─▶ lspPool.get(root, path, lang, argv)
                                    one server per language + binary,
                                    nearest node_modules/.bin, then PATH;
                                    TypeScript 7: tsc --lsp
                                       │ Sync(editor text): didOpen, didChange
                                       ▼
                         Definition / References ─▶ lspMsg ─▶ onLSP
        one definition ─▶ openLocation        else ─▶ openPeek
```

- **Lifetime:** servers start on first use and die with the TUI.
- **What runs:** a `node_modules` that git tracks is passed over (`installed`),
  for formatters too. `typescript-language-server` finds a TypeScript by itself,
  so it is told which (`serverOptions`): the installed one, an editor SDK
  generated here among them (`tsFolders`), else the one on the `PATH`; with
  neither it does not start over a stray one (`strayTS`).
- **Columns** convert through `UTF16Col`/`RuneCol` and `docCol`/`displayCol`.
- **Text:** every request syncs the editor's text first (`Sync`).
- **Failure:** the status row says that a server stopped or would not start;
  _Show last error_ adds the last 20 lines of its stderr.
- **Go to symbol** needs no server in Markdown; it knows ATX headings only
  (`mdSymbols`).

### Diagnostics

`diag.go`, with `lsp_diagnostics` on:

- **Which files:** the shown editor 300 ms after a change (`noteEdits`), and at
  each git refresh the open editors and Changes' files, 50 at most
  (`syncDiags`).
- **Dead servers:** these syncs never restart one that died or would not start,
  which would respawn a crashing one every 2 s; a request does
  (`lspPool.background`). The status row shows `no diagnostics` while such a
  server's file does.
- **Switching the workspace** closes the servers and drops their late reports
  (`gen`).
- **The setting:** off, the servers and the Problems list go. On again, they
  start fresh and report every file, also a broken one nobody opened
  (`noteDiags`).
- **Where they show:** squiggles in the text, the status row, a tip, the
  scrollbar, Files, Changes and the panel's Problems (`showProblems`). F8 steps
  through them.
- **In a diff** they are placed by line number, from the file on disk
  (`probsOf`).

### Code actions and rename

- Both write to disk, so `saveForServer` saves the editor first. Git is the
  undo.
- Nothing changes when any file reads other than the server had it when asked
  (`checkEdited`). No server hears in time of a change to a file that is not
  open, so one that moved since is shown to it (`tell`) and the rename asked for
  again, unless that is the file it was asked in. An action is for the files as
  they were when the menu opened: it has to be picked anew. What pando wrote is
  shown to the server too, for the next rename.
- Every file an edit reaches has to be in the workspace, by its real path
  (`inRoot`): gopls renames in Go's own source and in a module beside the
  project too.
- Quick fixes need the server's own diagnostics sent along (`near`).

### References

`peek.go`: they open inline under the cursor's line, the selected hit's source
on the left (of a long file `maxPreviewLines` around the hit are colored,
`peek.source`), the hits by file on the right. They have the keyboard while open:
⏎ goes there and closes them, `o` goes there and keeps them, `esc` closes.

### Hover and parameter hints

`hover.go`:

- **Hover** shows after the pointer rests on a word for `tipDelay` (setting
  `tips`), or on `ctrl+k`. The pointer never restarts a dead server, `ctrl+k`
  does. Any key or click puts it away, `esc` doing no more than that, and so
  does the pointer leaving the word.
- **Parameter hints** open on `(` and `,` and follow every edit. `esc` or a key
  that is no edit closes them.
