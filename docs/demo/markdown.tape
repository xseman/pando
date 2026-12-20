# Markdown: source, rendered in place, and both side by side.
# VHS cannot send ctrl+shift+v, so the demo binds the Markdown commands to ctrl
# letters in its config.
# Record with: make demo   (needs vhs v0.10 or v0.11, ttyd, ffmpeg and a Chrome)
Output docs/demo/markdown.gif

Require pando
Require ttyd

Source docs/demo/settings.tape
Source docs/demo/setup.tape
Type `cfg 30 ctrl+n=editor.toggleRenderedMarkdown ctrl+o=editor.markdownSideBySide` Enter
Type "cp $DEMO/README.demo.md README.md && clear" Enter
Type "pando" Enter
Wait+Screen@30s /\^.p/
Sleep 300ms
Ctrl+p
Sleep 300ms
Type "README.md"
Sleep 300ms
Enter
Sleep 800ms
Ctrl+]
Sleep 300ms
Set TypingSpeed 40ms
Show

# A README opens as source.
Sleep 1200ms

# ctrl+shift+v (ctrl+n here) renders it in place, in glow's layout: the title
# as a chip, headings with their #s, code through the highlighter, tables.
Ctrl+n
Sleep 1800ms

# Side by side wants a wide main area: hide the sidebar, then both
# halves, scrolling together, down to the task list and inline code as chips.
# A page at a time: every line scrolled repaints the whole screen, a 120 KB GIF
# frame each.
Ctrl+]
Sleep 300ms
Type "b"
Sleep 500ms
Ctrl+o
Sleep 1500ms
PageDown
Sleep 3s
