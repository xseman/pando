# Sourced by usage.tape before cfg: plan limits made up for the demo, so no
# real account's use reaches a GIF. The claude and codex in bin/ answer the
# daemon's questions.
u=$STATE/usage
mkdir -p "$u/claude" "$u/claude-work" "$u/codex"
echo '{}' > "$u/claude/.credentials.json" # cfg gives claude a config directory of its own only for a login
echo '{"oauthAccount": {"organizationType": "claude_team", "userRateLimitTier": "default_claude_max_5x"}}' > "$u/claude-work/.claude.json"
echo '{}' > "$u/codex/auth.json"
export PATH=$DEMO/usage/bin:$PATH CODEX_HOME=$u/codex
demo_claude_src=$u/claude

# The daemon looks for more sign-ins in the home directory and in every
# process's environment (/proc), where it would find the recording machine's:
# usage.tape starts it, once cfg has written config.toml, with a home of its
# own and a /proc holding only what it runs. The pando on screen keeps the real
# home, where its Nerd Font is.
export GOCACHE=$(go env GOCACHE) GOPATH=$(go env GOPATH)
serve_alone() {
	mkdir -p "$STATE/home"
	local account='{organizationType: "claude_max", organizationRateLimitTier: "default_claude_max_5x"}'
	jq ".oauthAccount = $account" "$CLAUDE_CONFIG_DIR/.claude.json" > "$u/claude.json" && mv "$u/claude.json" "$CLAUDE_CONFIG_DIR/.claude.json"
	HOME=$STATE/home setsid unshare --user --map-current-user --pid --fork --mount-proc --kill-child pando serve >/dev/null 2>&1 < /dev/null &
	until [ -S "$PANDO_RUNTIME_DIR/pando.sock" ]; do sleep 0.1; done
}
