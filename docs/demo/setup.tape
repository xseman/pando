# The hidden start of every tape: a fresh demo repository, pando's state
# beside it, none of the recording terminal's env, and cfg to write
# config.toml with. $DEMO points back at docs/demo; the tape stays hidden
# until it says Show.
#
# The repository is /tmp/pando-demo, the path the tree and the status bar
# show; `make demo` gives each tape a /tmp of its own, so they record at once.
Hide
# Nobody watches the setup being typed: a tape sets its typing speed again
# right before its first Show.
Set TypingSpeed 0ms
Type "export DEMO=$PWD/docs/demo REPO=/tmp/pando-demo STATE=/tmp/pando-state" Enter
Type "export PANDO_RUNTIME_DIR=$STATE/run PANDO_CONFIG_DIR=$STATE/cfg PANDO_DATA_DIR=$STATE/data" Enter
# The recorder's git config stays out too: a conflict reads the same anywhere.
Type "export GIT_CONFIG_GLOBAL=/dev/null" Enter
# Recorded from inside claude or a pando session, the demo's claude would take
# that session's id, name and messaging socket; CLAUDE_CONFIG_DIR stays, it
# holds the trusted folders.
Type "unset ALACRITTY_SOCKET CLAUDECODE AI_AGENT PANDO_SESSION $(compgen -e | grep '^CLAUDE_' | grep -vx CLAUDE_CONFIG_DIR)" Enter
# A setup that failed ends the shell: what a tape types next would otherwise
# run in this checkout, and overwrite its README.
Type "pando stop >/dev/null 2>&1; rm -rf $STATE; bash $DEMO/setup.sh $REPO >/dev/null && cd $REPO || exit" Enter
Type "source $DEMO/cfg.sh" Enter
