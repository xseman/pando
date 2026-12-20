# Usage: the plan limits of every sign-in, claude's default and a work
# profile and codex's, each window with how much is used and when it resets.
# The default is near its weekly limit, so the status bar offers work; ⏎ on
# work makes it the profile new sessions start with, s sorts the accounts by
# use from its menu, and the profile picker says how much room each one has
# left.
# The limits are made up (usage/usage.sh): no account of the recording
# machine's is asked, and nothing reaches the network.
# Record with: make demo   (needs vhs v0.10 or v0.11, ttyd, ffmpeg, a Chrome, python3 and openssl)
Output docs/demo/usage.gif

Require pando
Require ttyd

Source docs/demo/settings.tape
Source docs/demo/setup.tape
Type "source $DEMO/usage/usage.sh" Enter
Type `cfg 44 usage` Enter
Type "serve_alone" Enter
Type "pando project add . >/dev/null; clear" Enter
Type "pando" Enter
Wait+Screen@30s /\^.p/
Sleep 300ms
# The Usage tab asks the daemon for the limits it measured.
Ctrl+p
Sleep 300ms
Type ">show usage"
Sleep 300ms
Enter
Sleep 500ms
Type "r"
Wait+Screen@10s /use work/
# The notice saying so goes before the recording starts: the status bar cuts it.
Wait+Screen@15s / 0 {4,}pando-demo/
Set TypingSpeed 40ms
Show

# Each account's windows together, a meter per window, ┃ on one a model's
# own allowance; the default has used 96% of its week, and the status bar
# offers work.
Sleep 3s

# ⏎ on work, past the default's 7d row: new claude sessions start with it,
# and the status bar says so.
Down
Sleep 500ms
Down
Sleep 800ms
Enter
Sleep 2000ms

# s opens the sort menu: Most Used puts the fullest account first.
Type "s"
Sleep 1000ms
Down
Sleep 600ms
Enter
Sleep 1800ms

# A new claude session asks which profile, each with what it has left.
Ctrl+p
Sleep 300ms
Type ">show sessions"
Sleep 300ms
Enter
Sleep 1200ms
Type "n"
Sleep 800ms
Type "cl"
Sleep 400ms
Enter
Sleep 1500ms
Escape
Sleep 1s
