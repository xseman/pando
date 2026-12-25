# Changes: a working tree diff inline and side by side, reverting one line of
# the change, staging the rest, the commit, then a merge that conflicts: Merge
# Changes, the conflict resolved in the editor, Continue.
# VHS cannot send ctrl+s or a palette command: the demo binds save, Accept
# Incoming Change and Merge Branch… to ctrl letters in its config.
# Record with: make demo   (needs vhs v2 and ffmpeg)
Output docs/demo/diff.gif

Require pando

Source docs/demo/settings.tape
Source docs/demo/setup.tape
Type "bash $DEMO/merge.sh $REPO" Enter
Type `cfg 40 ctrl+k=editor.saveFile ctrl+e=editor.acceptIncomingChange ctrl+y=git.mergeBranch` Enter
Type "clear" Enter
Type "pando" Enter
Wait+Screen@30s /≡/
Sleep 500ms
Set TypingSpeed 40ms
Show
Sleep 800ms

# alt+g: the changes, a tree under Staged Changes and Changes.
Alt+g
Sleep 1200ms

# o on a file goes into its diff.
Type "g"
Down 3
Sleep 600ms
Type "o"
Sleep 1500ms

# b hides the panel, then the same diff side by side.
Ctrl+b
Sleep 400ms
Type "s"
Sleep 1400ms

# The cursor is a row of the diff, on the change: m reverts just the row it
# is on, after asking.
Down
Sleep 1000ms
Type "m"
Sleep 800ms
Down
Sleep 400ms
Enter
Sleep 900ms
Enter
Sleep 1200ms

# ctrl+a selects what is left, m stages exactly what is selected.
Ctrl+a
Sleep 900ms
Type "m"
Sleep 1s
Enter
Sleep 1200ms

# And commit what is staged: alt+g goes back to the changes, c focuses the
# message, enter commits.
Alt+g
Sleep 800ms
Type "c"
Sleep 400ms
Type "Add Discount"
Sleep 500ms
Enter
Sleep 1500ms

# A merge that conflicts: Merge Branch… (ctrl+y here) picks the branch.
# Merge Changes shows up above the others with ! after the branch, and
# Commit waits as Continue.
Ctrl+y
Sleep 1200ms
Type "feat"
Sleep 600ms
Enter
Sleep 1500ms

# O on the conflicted file opens it: the sides are tinted and the <<<<<<<
# line carries Accept Current | Incoming | Both. Accept Incoming Change
# (ctrl+e here) on the block, then save (ctrl+k).
Type "g"
Down
Sleep 400ms
Type "O"
Sleep 1500ms
Down 11
Sleep 1200ms
Ctrl+e
Sleep 1200ms
Ctrl+k
Sleep 1200ms

# Back in Changes ⏎ stages the resolved file. The message box shows the
# message git prepared ("Merge branch 'feat'"), and Continue (C) commits it as
# VS Code does, with nothing typed.
Alt+g
Sleep 600ms
Enter
Sleep 2s
Type "C"
Sleep 2500ms
