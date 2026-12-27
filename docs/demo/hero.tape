# The README's still, few cells and large ones, since GitHub shows it at about
# half its size: Files on the left, the claude session that just changed a file
# in the middle, Sessions on the right with three projects.
# Only hero.png is kept; the GIF vhs insists on writing, a few frames, is
# ignored by git.
# Record with: make demo   (needs vhs v2, ffmpeg, jq, gopls and claude)
Output docs/demo/hero.gif

Require pando
Require jq
Require gopls
Require claude

Source docs/demo/settings.tape
# 124×30 cells: the least that fits both panels and a claude between them.
Set Width 1609
Set Height 886
Set Margin 40
Set MarginFill "docs/demo/bg-hero.png"
Source docs/demo/setup.tape
Type `cfg 28 hero claude-edits claude-ask` Enter
# Claude shows a diff only for its Edit tool, and the end of it has to stay on
# screen over the answer.
Type `sed -i 's/"--allowedTools", "Bash"/&, "--append-system-prompt", "Change files with the Edit tool only, never from Bash. Run go vet once after the edit. End with one or two short sentences."/' $PANDO_CONFIG_DIR/config.toml` Enter
Type "go build ./... >/dev/null 2>&1; pando project add . >/dev/null; for b in discount readme; do pando ws new $b >/dev/null; done" Enter
# Two more projects, so Sessions holds three.
Type "for p in web api; do git init -q -b main $STATE/$p && echo '# '$p > $STATE/$p/README.md && git -C $STATE/$p add -A && git -C $STATE/$p -c user.name=Demo -c user.email=demo@example.com commit -qm 'a readme' && pando project add $STATE/$p >/dev/null; done" Enter
Type "for b in web/landing web/menu api/rate-limit; do pando ws new ${b#*/} --project $STATE/${b%/*} >/dev/null; done; wt=$PANDO_DATA_DIR/worktrees" Enter
# claude trusts $REPO and $STATE but asks about a worktree of another repository.
Type `j=$CLAUDE_CONFIG_DIR/.claude.json; jq 'reduce $ARGS.positional[] as $p (.; .projects[$p].hasTrustDialogAccepted = true)' $j --args $wt/web/landing $wt/web/menu $wt/api/rate-limit > $j.new && mv $j.new $j` Enter
Type "new() { pando session new --agent $1 --name $2 --ws $3 --wait | jq -r .id; }" Enter
Type "a=$(new claude count_method $REPO); b=$(new ask vet_and_run $wt/pando-demo/discount); c=$(new claude store_docs $wt/pando-demo/readme)" Enter
Type "d=$(new claude coffee_page $wt/web/landing); e=$(new claude menu_page $wt/web/menu); f=$(new claude rate_limit $wt/api/rate-limit)" Enter
Type "pando session send $b 'run go vet ./... and go run .' --wait --timeout 120000 >/dev/null" Enter
# The session over the editor area once pando is up. Claude lays its text out
# once, so it gets its prompt only when it is as wide as it is shown. Two start
# working as the others end, one waits for a yes.
Type `clear; (sleep 3; pando session switch $a >/dev/null; sleep 9; pando session send $a 'add a Count method to Store' --wait --timeout 180000 >/dev/null; pando session send $f 'write in README.md that the api allows 60 requests a minute' --wait --timeout 90000 >/dev/null; pando session send $e 'say that the menu page is ready, change nothing' --wait --timeout 60000 >/dev/null; pando session send $c 'document the store package in README.md, with an example' --enter >/dev/null; pando session send $d 'write index.html, a landing page for the coffee shop' --enter >/dev/null) & pando .` Enter
Wait+Screen@240s /≡/
Sleep 5s

# store.go unfolds its folders in Files and gets a tab; then back to the session.
Ctrl+p
Sleep 300ms
Wait+Screen@5s /Text   Actions/
Type "store.go"
Wait+Screen@5s /Files +│[^\n]*\n[^\n]*store\.go/
Enter
Sleep 1s
Alt+t
Sleep 500ms
Enter
Wait+Screen@240s /running[\s\S]*running/
Sleep 7s
# A tape hidden to its end has no frames, and vhs saves no screenshot then.
Show
Sleep 100ms
Screenshot docs/demo/hero.png
Sleep 500ms
