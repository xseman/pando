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
Set Width 1350
Set Height 890
Set Padding 8
Set Margin 48
# A misty blue plate with the window's shadow, which `make demo` builds for this
# size and margin (make docs/demo/bg.png for a bare vhs run).
Set MarginFill "docs/demo/bg.png"
Set BorderRadius 10
Set TypingSpeed 40ms
# The cursor holds still, the shell's and the editor's.
Set CursorBlink false
Set Framerate 24

# The palette: VS Code's light terminal colors on a white editor. Keep it
# in step with `mode` in cfg.sh, since this paints the terminal while `mode`
# paints pando and the claude session inside it.
Set Theme { "name": "VS Code Light", "background": "#ffffff", "foreground": "#3b3b3b", "selection": "#add6ff", "cursor": "#000000", "cursorAccent": "#ffffff", "black": "#000000", "red": "#cd3131", "green": "#107c10", "yellow": "#949800", "blue": "#0451a5", "magenta": "#bc05bc", "cyan": "#0598bc", "white": "#555555", "brightBlack": "#666666", "brightRed": "#cd3131", "brightGreen": "#14ce14", "brightYellow": "#b5ba00", "brightBlue": "#0451a5", "brightMagenta": "#bc05bc", "brightCyan": "#0598bc", "brightWhite": "#a5a5a5" }
