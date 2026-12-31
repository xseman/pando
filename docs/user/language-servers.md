# Language servers

`F12` goes to a definition, `shift+F12` lists references, `F2` renames,
`ctrl+.` offers code actions and quick fixes, `ctrl+shift+o` lists symbols, and
the pointer resting on a name (or `ctrl+k`) shows its hover. Completions and
parameter hints come as you type.

`F2` and code actions change files in the workspace alone. One that reaches
further, as a rename of a name from a library does, changes nothing.

Go and TypeScript work once `gopls` or `typescript-language-server` is on the
`PATH`; others go in `[lsp]` and `[format]`
([settings.md](settings.md#language-servers-and-formatters)).

A project's own copy from the nearest `node_modules` goes before the `PATH`, but
only one that `npm install` put there. One that is in git came with a clone or a
branch, so opening or saving a file does not run it. In a folder without git
pando cannot tell, so none counts there until `git init`.

The same goes for the TypeScript of Yarn's editor SDK. A project without one that
counts gets the one of `npm i -g typescript`, which does not read Yarn's zipped
packages: imports of them show as not found.

![the references peek, a code action, rename and completion, answered by gopls](../demo/lsp.gif)

## Errors and warnings

With `lsp_diagnostics` (on by default) a file's server starts as the file
opens. Its problems show as wavy underlines, as colored names with a count in
Files and Changes, and on the scrollbar. `F8` goes to the next one,
`ctrl+shift+m` lists them all, worst first.

- The changed files are checked without being opened, 50 at most.
- `⚠ no diagnostics` in the bottom row means the file's server would not start:
  a click shows its last lines.
- A daemon started before this setting existed needs `pando stop` to know it.
