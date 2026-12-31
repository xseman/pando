# Editor

![quick open listing files, lines for a word, the Sessions tree and the commands](../demo/quickopen.gif)

- **Quick open** (`ctrl+p`) lists recent and changed files first. It takes a
  full path for a file anywhere, `:` line, `@` symbol, `>` commands.
- **Preview tab:** a file opened from Files, Search or Changes takes one tab,
  in italics, which the next one replaces. An edit or a double click keeps it.
- **Reopen:** `ctrl+shift+t` reopens the file closed last where its cursor was.
- **Comments:** `ctrl+/` comments the selection out and back in, in the
  language under the cursor, such as a `<script>` in HTML.
- **Folding** goes by indentation: click the `▾` that shows beside a block
  while the pointer is over the line numbers.
- **Format:** `ctrl+shift+i`, and `ctrl+s` too with `format_on_save`. Go uses
  `gofmt`, a file with no `[format]` tool its language server.
- **Indentation** follows the file: its `.editorconfig`, else what its lines
  show, else `tab_size` and `insert_spaces`.
- **Drafts:** unsaved text is kept and comes back with its tab. A file changed
  on disk is never overwritten silently.
- **Merge conflicts** have _Accept_ actions.
- **Markdown:** `ctrl+shift+v`, or `Preview` at the end of the tabs, renders
  it; `alt+v` puts the rendering beside the source.

![a README as source, rendered in place, then both side by side](../demo/markdown.gif)

## Changes in the gutter

A bar before the line numbers marks the lines changed since the file was
staged, as you type: green added, yellow modified (blue on the light theme),
red `▾` where lines were deleted. Staged changes have a darker shade until
committed. A file over 1 MiB, of which only the start shows, has no marks.

A click on a mark (or `alt+F3`) opens the change as a diff right under it, with
buttons to stage it, revert it and go to the next and previous. `esc` closes
it.
