# Terminal

- Drag over a terminal to select and copy. `ctrl+f` finds in its scrollback.
- Ctrl+click a link to open it, right click to follow or copy it.
- **A URL** opens in a new session of terminal-browser, or of the `browser`
  preset under `[agents]`. Without one installed, or in a terminal that draws
  no images, it opens in the system's browser.
- **A path** (`app.go:12:5`) opens in the editor at that line. A relative one
  starts from the directory of the program in front (on Linux), else from the
  worktree. When it is in neither, pando opens the one file whose path ends in
  it, else quick open lists them.
- The file, like an image opened over a session, opens in a group beside it;
  the keyboard stays with the session.

## Images

Apps that draw images by the kitty graphics protocol (terminal-browser,
`kitten icat`) do so in a session and in the Terminal panel, and an image file
(PNG, JPEG, GIF) is drawn in the editor. That needs a terminal that draws them
(Ghostty, kitty), also over SSH. Inside tmux it also needs
`set -g allow-passthrough on`.

A click on an image file enlarges it to the whole editor area, over the groups
beside it; the panels stay as wide as they are. Another click, or going to
another tab or group, brings the split back.

To have `alt+s` offer a browser, add
`browser = ["terminal-browser", "open"]` under `[agents]`.
