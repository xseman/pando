# Terminal

- Drag over a terminal to select and copy. `ctrl+f` finds in its scrollback.
- Ctrl+click a link to open it. Rest the mouse on it for buttons that follow
  it, open a URL in the system's browser or copy it; a right click has the same.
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

**The images of an agent** show in its session. Claude shows them with a mod
that does, or with `CLAUDE_CODE_IMAGE_THUMBNAILS=1` in its environment and
`"tui": "fullscreen"` in its settings, as small copies that blur when zoomed. A
session already running shows them once it is restarted. A terminal that draws no
images has `[image]` in their place.

A GIF, an animated PNG and a video (`mp4`, `m4v`, `mov`, `webm`, `mkv`, `avi`,
`ogv`, `mpg`, `mpeg`) play in the editor over and over, without sound, while they
are on screen; `space` pauses. All but a GIF need `ffmpeg`. Over SSH only the
first picture shows.

**A click on an image**, an agent's or a file's, opens it in a box over the whole
screen, with [keys of its own](keybindings.md#questions-and-lists) that no agent
gets. The wheel zooms where the pointer is, a drag moves the image, `esc` or
another click closes the box. Zooming needs Ghostty 1.4 or kitty 0.31; a moving
image or a video only shows larger.

To have `alt+s` offer a browser, add
`browser = ["terminal-browser", "open"]` under `[agents]`.
