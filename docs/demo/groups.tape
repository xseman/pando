# Editor groups, VS Code's: ctrl+\ splits the file off into a group on the
# right, the maximize button gives that group the whole area and back, and
# ctrl+` brings up the Terminal panel under them, the shell that ran the shop.
# VHS cannot send ctrl+\, ctrl+` or a palette command: the demo binds Split
# Editor Right to ctrl+e, Toggle Maximized Editor Group to ctrl+y and Toggle
# Terminal to ctrl+k.
# Record with: make demo   (needs vhs v2 and ffmpeg)
Output docs/demo/groups.gif

Require pando

Source docs/demo/settings.tape
Source docs/demo/setup.tape
Type `cfg 22 ctrl+e=view.splitEditorRight ctrl+y=view.toggleMaximizedEditorGroup ctrl+k=view.toggleTerminal` Enter
# The Terminal panel's shell, which ran the shop.
Type "pando project add . >/dev/null && pando session new --agent terminal --ws . --name shop --wait -- bash --norc >/dev/null" Enter
Type "pando session send shop 'go vet ./... && go run .' --wait >/dev/null; clear" Enter
Type "pando" Enter
Wait+Screen@30s /≡/
Sleep 300ms
Alt+e
Sleep 300ms
Ctrl+p
Wait+Screen@5s /Text   Actions/
Type "main.go"
Wait+Screen@5s /Files +│[^\n]*\n[^\n]*main\.go/
Enter
Wait+Screen@5s /main\.go ✕/
Ctrl+p
Wait+Screen@5s /Text   Actions/
Type "store.go"
Wait+Screen@5s /Files +│[^\n]*\n[^\n]*store\.go/
Enter
Wait+Screen@5s /store\.go ✕/
Sleep 300ms
Set TypingSpeed 40ms
Show
Sleep 1200ms

# ctrl+\ (ctrl+e here): store.go into a group of its own on the right.
Ctrl+e
Sleep 1800ms

# Its maximize button (ctrl+y here) gives it the whole area, pressed again the
# groups come back.
Ctrl+y
Sleep 1200ms
Ctrl+y
Sleep 1200ms

# ctrl+` (ctrl+k here): the Terminal panel under the groups, its shell's
# output beside the code that printed it.
Ctrl+k
Sleep 3s
