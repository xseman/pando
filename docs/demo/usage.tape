# Usage: the plan limits of every sign-in, claude's default and a work
# profile and codex's, each window with how much is used and when it resets.
# The default is near its weekly limit, so the status bar offers work; ⏎ on
# work makes it the profile new sessions start with, s sorts the accounts by
# use, and the profile picker says how much room each one has left.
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
# A shell session, so Sessions holds one.
Type "pando project add . >/dev/null && pando session new --ws . --name shop --wait -- bash --norc >/dev/null" Enter
Type "pando session send shop 'go run .' --wait >/dev/null; clear" Enter
Type "pando" Enter
Wait+Screen@30s /\^.p/
Sleep 300ms
# The Usage tab asks the daemon for the limits it measured; back on Sessions
# once the status bar offers work.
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
Ctrl+p
Sleep 300ms
Type ">show sessions"
Sleep 300ms
Enter
Sleep 500ms
Show
Sleep 1800ms

# The Usage tab, after Sessions. Each account's windows together, a meter
# per window, ┃ on one a model's own allowance; the default has used 96% of
# its week.
Ctrl+p
Sleep 300ms
Type ">show usage"
Sleep 300ms
Enter
Sleep 3s

# ⏎ on work, past the default's 7d row: new claude sessions start with it,
# and the status bar says so.
Down
Sleep 500ms
Down
Sleep 800ms
Enter
Sleep 2500ms

# s: the accounts by their fullest limit, the fullest first.
Type "s"
Sleep 2500ms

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
Sleep 3s
Escape
Sleep 1s
