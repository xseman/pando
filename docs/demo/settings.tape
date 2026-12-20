# The terminal every tape records in. A tape sources this first and may
# override a setting right after it.
Set Shell bash
Set FontFamily "JetBrainsMono Nerd Font Mono"
Set FontSize 20
# 101x29 cells of 12x26 px, the grid the tapes count columns against, panel
# borders included (side by side wants a 90 column main area). vhs takes margin
# and padding off the size and fits the grid as xterm.js did, in 25x10 px less
# than is left; what the grid does not fill lands around it, so a padding of 8
# gives an edge of 20.
Set Width 1310
Set Height 850
Set Padding 8
Set Margin 28
# An apricot to coral gradient, which `make demo` builds (make docs/demo/bg.png for a bare vhs run).
Set MarginFill "docs/demo/bg.png"
Set BorderRadius 10
Set TypingSpeed 40ms
# The cursor holds still, the shell's and the editor's.
Set CursorBlink false
Set Framerate 24

# The palette: VS Code's dark terminal colors on 2026 Dark's editor. Keep it
# in step with `mode` in cfg.sh, since this paints the terminal while `mode`
# paints pando and the claude session inside it.
Set Theme { "name": "VS Code 2026 Dark", "background": "#121314", "foreground": "#bbbebf", "selection": "#276782", "cursor": "#bfbfbf", "cursorAccent": "#121314", "black": "#000000", "red": "#cd3131", "green": "#0dbc79", "yellow": "#e5e510", "blue": "#2472c8", "magenta": "#bc3fbc", "cyan": "#11a8cd", "white": "#e5e5e5", "brightBlack": "#666666", "brightRed": "#f14c4c", "brightGreen": "#23d18b", "brightYellow": "#f5f543", "brightBlue": "#3b8eea", "brightMagenta": "#d670d6", "brightCyan": "#29b8db", "brightWhite": "#e5e5e5" }
