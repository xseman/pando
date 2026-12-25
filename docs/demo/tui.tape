# The TUI: three claude agents, each in a worktree of its own, come to life
# as their prompts arrive, and the tree shows each one's state as it changes:
# one finishes (✓), one waits for a yes (×, pulsing), one keeps working (◐).
# The finished one's diff gets a note on a line, which goes back to its agent.
# Record with: make demo   (needs vhs v2, ffmpeg, jq and claude)
Output docs/demo/tui.gif

Require pando
Require jq
Require claude

Source docs/demo/settings.tape
Source docs/demo/setup.tape
# claude-edits for two of them, agent ask (claude-ask) for the one that has to
# wait for a yes.
Type `cfg 38 claude-edits claude-ask` Enter
Type "pando project add . >/dev/null; for b in count discount readme; do pando ws new $b >/dev/null; done" Enter
Type "wt=/tmp/pando-state/data/worktrees/pando-demo" Enter
Type "a=$(pando session new --agent claude --ws $wt/count --wait | jq -r .id)" Enter
Type "b=$(pando session new --agent ask --ws $wt/discount --wait | jq -r .id)" Enter
Type "c=$(pando session new --agent claude --ws $wt/readme --wait | jq -r .id)" Enter
# The prompts go in from a background job once pando is up, one by one, so
# the tree comes alive on screen.
Type `(sleep 5; pando session send $a 'add a Count method to Store' --enter; sleep 1; pando session send $b 'run go vet ./... and go run .' --enter; sleep 1; pando session send $c 'document the store package in README.md, with an example' --enter) >/dev/null 2>&1 &` Enter
Type "clear; pando" Enter
Wait+Screen@30s /≡/
Sleep 500ms
Set TypingSpeed 50ms
Show

# Three worktrees, a claude in each, idle (○) until its prompt arrives: then
# ◐, and each renames itself after its work.
Wait+Screen@30s /running[\s\S]*running/
Sleep 1500ms

# One waits for a yes (× input) and one finishes (✓ done), in whichever order,
# while the third works on. (The wait for them is cut.)
Hide
Wait+Screen@90s /×[^\n]*input/
Wait+Screen@90s /✓/
Show
Sleep 2500ms

# ⏎ on the finished one opens it in the editor area: what it did.
Type "g"
Down 2
Sleep 400ms
Enter
Sleep 2500ms

# alt+g: the changes of its worktree; o opens the diff of the one it made, in
# front of the session.
Alt+g
Sleep 1000ms
Type "g"
Down 2
Sleep 400ms
Type "o"
Sleep 2000ms
Down 2
Sleep 400ms

# c writes a note on the line under the cursor, C sends the notes to the agent
# of the worktree, which gets to work on them.
Type "c"
Sleep 600ms
Type "Name it Len, like the standard library"
Sleep 800ms
Enter
Sleep 1500ms
Type "C"
Sleep 1500ms

# ctrl+w closes the diff: the session it was opened in front of shows again,
# the note in it. (The wait for its answer is cut.)
Ctrl+w
Sleep 1500ms
Hide
Wait+Screen@90s /││ ○/
Show
Sleep 3500ms
