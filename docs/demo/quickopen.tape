# Quick open: ctrl+p over everything. Empty it lists the changed files and
# the rest; a word finds files and the lines that hold it, Text the same
# lines under their files; Sessions is the Sessions tree, and > the commands.
# Record with: make demo   (needs vhs v2, ffmpeg and claude)
Output docs/demo/quickopen.gif

Require pando
Require claude

Source docs/demo/settings.tape
Source docs/demo/setup.tape
Type `cfg 26 claude-edits` Enter
# Two claude sessions, for the Sessions tab to list; they get no prompt.
Type "pando project add . >/dev/null && pando session new --agent claude --ws . --name shop --wait >/dev/null" Enter
Type "pando session new --agent claude --ws . --name api --wait >/dev/null; clear" Enter
Type "pando" Enter
Wait+Screen@30s /≡/
Sleep 300ms
# main.go in front, not the last claude session started.
Ctrl+p
Wait+Screen@5s /Text   Actions/
Type "main.go"
Wait+Screen@5s /Files +│[^\n]*\n[^\n]*main\.go/
Enter
Wait+Screen@5s /main\.go ✕/
Sleep 300ms
Set TypingSpeed 40ms
Show
Sleep 800ms

# ctrl+p: empty, All lists what git status changed, then the files.
Ctrl+p
Wait+Screen@5s /Text   Actions/
Sleep 1800ms

# A word: the files it names, then the lines holding it.
Type "main"
Sleep 2000ms

# Text (tab, tab, tab): every line under its file, numbered; ⏎ opens one there.
Ctrl+u
Type "total"
Sleep 800ms
Tab
Sleep 300ms
Tab
Sleep 300ms
Tab
Sleep 2s
Down
Sleep 300ms
Down
Sleep 300ms
Down
Sleep 600ms
Enter
Sleep 2s

# Sessions: the tree, every project open; a word narrows it, ⏎ goes there.
Ctrl+p
Wait+Screen@5s /Text   Actions/
Tab
Sleep 400ms
Tab
Sleep 1200ms
Type "api"
Sleep 1s
Enter
Sleep 2s

# > from All: the commands, a word narrowing them.
Ctrl+]
Sleep 300ms
Ctrl+p
Wait+Screen@5s /Text   Actions/
Type ">wrap"
Sleep 2s
Escape
Sleep 1s
