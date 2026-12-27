package daemon

import (
	"os"
	"os/exec"
	"slices"
	"strconv"
	"testing"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"

	"github.com/xseman/pando/internal/proto"
)

func TestScreenState(t *testing.T) {
	cases := []struct {
		program, title string
		lines          []string
		want           string
	}{
		{"claude", "Claude Code", []string{"⏺ Done.", "", "✻ Worked for 5s", "", "───", "❯ ", "───"}, "idle"},
		{"claude", "Claude Code", []string{"✻ Orbiting… (2s · ↓ 66 tokens)", "", "───", "❯ ", "───"}, "running"},
		{"claude", "Claude Code", []string{"✶ Reading 1 file…", "❯ "}, "running"},
		{"claude", "Claude Code", []string{"✻ Cooking… (12s · esc to interrupt)", "❯ "}, "running"},
		{"claude", "Claude Code", []string{"✻ Wandering… (thinking)", "", "───", "❯ ", "───"}, "running"},
		{"claude", "Claude Code", []string{"✻ Clauding… (thinking with high effort)", "❯ "}, "running"},
		{"claude", "Claude Code", []string{"● Done.", "", "───", "❯ ", "───", "  ⏵⏵ bypass permissions on · esc to interrupt"}, "running"},
		// The answer quotes the phrases; the footer under the input box does not say them.
		{"claude", "Claude Code", []string{`● running: []string{"esc to interrupt"}`, "", "───", "❯ ", "───", "  ⏵⏵ bypass permissions on"}, "idle"},
		{"claude", "Claude Code", []string{`● blocked := []string{"do you want to proceed?", "esc to cancel"}`, "", "───", "❯ ", "───", "  ⏵⏵ bypass permissions on"}, "idle"},
		// A permission held back while the user types, a subagent's too.
		{"claude", "Claude Code", []string{"  ⎿  $ touch e.txt", "  Waiting for permission…", "───", "❯ yyyy", "───", "  ⏸ manual mode on"}, "blocked"},
		{"claude", "Claude Code", []string{
			"● Launched a subagent.", "  Waiting for permission…", "───", "❯ xx", "───", "  ⏸ manual mode on", "  ● main",
			"  ◯ quick-task  Create d.txt via touch      13s · ↓ 43.0k tokens",
		}, "blocked"},
		// A retry in the spinner's row, the footer's hint cut by a narrow column.
		{"claude", "Claude Code", []string{
			"● Bash(go test ./...)", "  ⎿  ok", "", "✻ Working a… · next try in 6m · attempt 2 · esc to interrupt", "",
			"───", "❯ ", "───", "  ⏵⏵ bypass permissions on (shift+tab to cycle) · esc to interr…",
		}, "running"},
		{"claude", "Claude Code", []string{"Bash command", "  rm -rf build", "Do you want to proceed?", "❯ 1. Yes", "  2. No", "esc to cancel"}, "blocked"},
		// A column 30 wide wraps the options until the question leaves the tail
		// and ❯ 1. Yes reads as the prompt; the footer still says blocked.
		{"claude", "Claude Code", []string{
			"Do you want to proceed?", "❯ 1. Yes", "  2. Yes, and don't ask again", "     for go vet, \"echo \\\"vet",
			"     exit: $?\\\"\", go run,", "     and \"echo \\\"run exit:", "     $?\\\"\" commands in", "     /tmp/pando-demo",
			"  3. Yes, and switch to auto", "     mode · auto mode handles", "     these prompts for you", "  4. No",
			"Esc to cancel · Tab to amend",
		}, "blocked"},
		// Narrower still, the footer wraps too.
		{"claude", "Claude Code", []string{"  3. Yes, and switch to", "     auto mode", "  4. No", "", "Esc to cancel · Tab to", "amend"}, "blocked"},
		// A subagent still runs under the idle prompt: output timing decides.
		{"claude", "Claude Code", []string{"───", "❯ ", "───", "  ⏵⏵ auto mode on", "  ● main", "  ◯ deep-task  Checking the decoder   8m 33s · ↓ 127.6k tokens"}, ""},
		{"claude", "Claude Code", []string{"❯ ", "───", "  ◯ docs-r2  ▰▰▰▱▱  50/67 · 25m33s · ↓ 8.6m tokens"}, ""},
		{"claude", "Claude Code", []string{"❯ ", "───", "  ◯ foo"}, "idle"},
		{"codex", "Action Required · codex", []string{"Allow command?"}, "blocked"},
		{"codex", "codex", []string{"• Working (3s • esc to interrupt)"}, "running"},
		{"codex", "codex", []string{"Text esc to interrupt v odpovedi     running ❌", "› Ask Codex to do anything", "← for agents · ? for shortcuts"}, ""},
		{"codex", "codex", []string{"◦ Thinking (1m 8s · esc to interrupt)", "› Ask Codex to do anything"}, "running"},
		{"gemini", "", []string{"│ Apply this change?", "│ ● Yes, allow once"}, "blocked"},
		{"opencode", "", []string{"△ Permission required"}, "blocked"},
		{"opencode", "", []string{"esc to interrupt"}, "running"},
		// grok's screens, its prompt boxed: trust, a tool's permission, a plan
		// to approve, a turn, the prompt at rest under a watcher's countdown.
		{"grok", "grok", []string{"Do you trust the contents of this directory?", "/tmp/repo", "Yes, proceed   y", "No, quit       n"}, "blocked"},
		{"grok", "grok", []string{
			"   ◆ Create note.txt containing hello… 15s                 20s ⇣30.4k [↓][stop]", "  ┃  ›  Create note.txt containing hello",
			"  ┃  │ echo hello > note.txt", "  ┃  2 (●) Yes, proceed", "  ┃  3 (○) No, reject (type to add feedback)",
			"  2/4:select  │  Tab:next option  │  →:scope  │  Ctrl+c:cancel  │  Esc:scrollback",
		}, "blocked"},
		{"grok", "grok", []string{"   ◆ Waiting for plan approval", "  │ ❯ Build anything     │", "  c:comment  │  y:copy plan  │  a:approve  │  q:quit plan"}, "blocked"},
		{"grok", "grok", []string{"   ⠴ Thinking… 0.1s       2.3s ⇣28.8k [stop]", "  │ ❯         │", "  Shift+Tab:mode  │  Ctrl+c:cancel  │  Ctrl+x:shortcuts"}, "running"},
		{"grok", "grok", []string{"     ◆ Loop say tick every 5 minutes (next in 3m25s)", "  │ ❯         │", "  Shift+Tab:mode  │  Ctrl+x:shortcuts"}, "idle"},
		// agy's: trust, a command's permission under its "esc to cancel", a turn, at rest.
		{"agy", "", []string{"Do you trust the contents of this project?", "> Yes, I trust this folder", "  No, exit", "  ↑/↓ Navigate · enter Confirm"}, "blocked"},
		{"agy", "", []string{
			"Requesting permission for:", "   echo hello > note.txt", "Run this command?", "> 1. Yes, run command", "  4. No, cancel",
			"esc to cancel                                  accept-edits · Gemini 3.8 Flash · medium",
		}, "blocked"},
		{"agy", "", []string{"> Run sleep 20", "────", ">", "────", "esc to cancel                    auto · Gemini 3.8 Flash · medium"}, "running"},
		{"agy", "", []string{"  agy-ok", "────", ">", "────", "? for shortcuts                  auto · Gemini 3.8 Flash · medium"}, "idle"},
		{"bash", "", []string{"$ "}, ""},
		{"claude", "Claude Code", []string{"plain output, no prompt"}, ""}, // unrecognised: output timing decides
	}
	for _, c := range cases {
		if got := screenState(c.program, c.title, c.lines); got != c.want {
			t.Errorf("%s %q %q = %q, want %q", c.program, c.title, c.lines, got, c.want)
		}
	}
}

func TestBlockedNeedsAttention(t *testing.T) {
	now := time.Now()

	s := &session{status: "running", seen: "blocked", lastOutput: now}
	if !s.tick(now) || s.status != "blocked" || !s.attention {
		t.Fatalf("blocked screen: %+v", s)
	}

	s = &session{status: "running", seen: "blocked", lastOutput: now, lastViewed: now}
	s.tick(now)

	if s.status != "blocked" || s.attention {
		t.Fatalf("viewed blocked session must not need attention: %+v", s)
	}
	// The prompt says idle once the output stops.
	s = &session{status: "running", seen: "idle", busySince: now.Add(-5 * time.Second), lastOutput: now}
	s.tick(now.Add(busyWindow))

	if s.status != "idle" || !s.attention {
		t.Fatalf("idle prompt after a burst: %+v", s)
	}
}

// An agent streaming its answer takes its spinner down, claude's prompt still
// under the text: output it writes on its own says running over the prompt,
// its echo of a key does not, and the prompt says idle once it stops.
func TestOutputOverIdlePrompt(t *testing.T) {
	now := time.Now()

	s := &session{status: "idle", seen: "idle", lastOutput: now}
	s.tick(now)

	if s.status != "running" {
		t.Fatalf("streaming under an idle prompt: %q, want running", s.status)
	}

	s.tick(now.Add(busyWindow))

	if s.status != "idle" {
		t.Fatalf("the stream done: %q, want idle", s.status)
	}

	s = &session{status: "idle", seen: "idle", inputAt: now.Add(-100 * time.Millisecond), lastOutput: now}
	s.tick(now)

	if s.status != "idle" {
		t.Fatalf("the echo of a key: %q, want idle", s.status)
	}
	// A key typed while the answer streams: its echo neither starts nor ends
	// a turn.
	s = &session{status: "running", seen: "idle", inputAt: now.Add(-100 * time.Millisecond), lastOutput: now}
	s.tick(now)

	if s.status != "running" {
		t.Fatalf("a key mid-stream: %q, want running", s.status)
	}
}

// Claude redraws under its idle prompt in every session at once, as its
// "← N agents" footer counts a background agent or a notice appears over the
// input: the text above stays, nothing ran. A new line of an answer runs.
func TestRedrawUnderIdlePrompt(t *testing.T) {
	s := &session{status: "idle", program: "claude", emu: cvt.NewEmulator(60, 10)}
	at := time.Now()

	draw := func(text, notice, footer string) string {
		at = at.Add(time.Minute)
		s.lastOutput = at
		_, _ = s.emu.WriteString("\x1b[H\x1b[2J" + text + "\r\n\r\n" + notice + "\r\n────\r\n❯ \r\n────\r\n  ⏵⏵ bypass permissions on · " + footer)
		s.tick(at)

		return s.status
	}

	draw("● Done.", "", "← 12 agents") // the first screen the daemon sees

	for _, c := range []struct{ text, notice, footer, want string }{
		{"● Done.", "", "← 11 agents", "idle"},
		{"● Done.", "  ✔ Update installed", "← 11 agents", "idle"},
		{"● Done.\r\n● More.", "  ✔ Update installed", "← 11 agents", "running"},
	} {
		if got := draw(c.text, c.notice, c.footer); got != c.want {
			t.Fatalf("%q over %q: %q, want %q", c.text, c.footer, got, c.want)
		}
	}
}

// agy redraws its prompt every few seconds and grok ticks a watcher's
// countdown over its own: the footer at rest says idle under that output, a
// turn's says running.
func TestFooterOverOutput(t *testing.T) {
	s := &session{status: "running", program: "grok", emu: cvt.NewEmulator(80, 8)}
	at := time.Now()

	draw := func(text, footer string) string {
		at = at.Add(time.Second)
		s.lastOutput = at
		_, _ = s.emu.WriteString("\x1b[H\x1b[2J" + text + "\r\n  │ ❯     │\r\n  " + footer)
		s.tick(at)

		return s.status
	}

	for _, c := range []struct{ text, footer, want string }{
		{"◆ Loop say tick every 5 minutes (next in 3m25s)", "Shift+Tab:mode  │  Ctrl+x:shortcuts", "idle"},
		{"◆ Loop say tick every 5 minutes (next in 3m24s)", "Shift+Tab:mode  │  Ctrl+x:shortcuts", "idle"},
		{"⠴ Thinking… 0.1s", "Shift+Tab:mode  │  Ctrl+c:cancel  │  Ctrl+x:shortcuts", "running"},
	} {
		if got := draw(c.text, c.footer); got != c.want {
			t.Fatalf("%q over %q: %q, want %q", c.text, c.footer, got, c.want)
		}
	}
}

// A wheel up sent to an app that takes the mouse scrolls its own view: claude
// then shows history under its prompt and draws nothing while it works. The
// status holds through it, until a key, or output the app writes on its own.
func TestScrolledViewHolds(t *testing.T) {
	now := time.Now()
	wheel := proto.InputParams{Mouse: &proto.Mouse{Kind: "wheel", Button: int(uv.MouseWheelUp)}}

	s := &session{status: "running", seen: "idle", emu: cvt.NewEmulator(80, 6), lastOutput: now.Add(-time.Minute)}
	s.screenAt = s.lastOutput

	go func() { // what it sends the app, which a session's pty takes
		for buf := make([]byte, 64); ; {
			if _, err := s.emu.Read(buf); err != nil {
				return
			}
		}
	}()

	if err := s.input(wheel); err != nil || !s.held {
		t.Fatalf("a wheel up: held %v, %v", s.held, err)
	}

	s.tick(now)

	if s.status != "running" {
		t.Fatalf("scrolled up mid-turn: %q, want running", s.status)
	}

	_ = s.input(proto.InputParams{Keys: []proto.Key{{Code: uv.KeyEnd, Mod: int(uv.ModCtrl)}}})
	s.tick(now.Add(2 * busyWindow)) // past the redraw the key brings

	if s.held || s.status != "idle" {
		t.Fatalf("a key back to the live view: held %v, %q, want idle", s.held, s.status)
	}

	_ = s.input(wheel)
	s.lastOutput = now.Add(time.Second) // the app follows its stream again
	s.screenAt = s.lastOutput

	s.tick(now.Add(time.Second))

	if s.held || s.status != "running" {
		t.Fatalf("output of its own: held %v, %q, want running", s.held, s.status)
	}
}

// Claude marks its scrolled view: a wheel back down to it after the turn
// ended redraws the idle prompt as an echo of the wheel, and no output
// follows. The marker gone ends the hold.
func TestScrolledClaudeEndsHold(t *testing.T) {
	now := time.Now()
	s := &session{status: "running", program: "claude", emu: cvt.NewEmulator(80, 8)}

	go func() {
		for buf := make([]byte, 64); ; {
			if _, err := s.emu.Read(buf); err != nil {
				return
			}
		}
	}()

	draw := func(at time.Time, marker string) {
		s.lastOutput = at
		_, _ = s.emu.WriteString("\x1b[H\x1b[2J● Done.\r\n" + marker + "\r\n\r\n────\r\n❯ \r\n────\r\n  ⏵⏵ bypass permissions on")
	}

	_ = s.input(proto.InputParams{Mouse: &proto.Mouse{Kind: "wheel", Button: int(uv.MouseWheelUp)}})

	draw(now, "      Jump to bottom (ctrl+End) ↓")
	s.tick(now.Add(2 * busyWindow))

	if !s.held || s.status != "running" {
		t.Fatalf("scrolled up mid-turn: held %v, %q, want running", s.held, s.status)
	}

	_ = s.input(proto.InputParams{Mouse: &proto.Mouse{Kind: "wheel", Button: int(uv.MouseWheelDown)}})
	draw(s.inputAt.Add(10*time.Millisecond), "  Its marker reads Jump to bottom (ctrl+End) ↓") // an answer quoting it
	s.tick(s.lastOutput.Add(2 * busyWindow))

	if s.held || s.status != "idle" {
		t.Fatalf("back at the bottom, the turn over: held %v, %q, want idle", s.held, s.status)
	}
}

// A subagent's row ticks under claude's idle prompt: running while its clock
// prints, idle once the output stops.
func TestBackgroundAgentRuns(t *testing.T) {
	now := time.Now()

	s := &session{status: "idle", program: "claude", emu: cvt.NewEmulator(80, 6), lastOutput: now}
	_, _ = s.emu.WriteString("❯ \r\n───\r\n  ● main\r\n  ◯ deep-task  Checking the decoder   8m 33s")

	s.tick(now)

	if s.status != "running" {
		t.Fatalf("a ticking subagent row: %q, want running", s.status)
	}

	s.tick(now.Add(2 * busyWindow))

	if s.status != "idle" {
		t.Fatalf("a row gone quiet: %q, want idle", s.status)
	}
}

// agy ends its turn at its idle prompt while its subagent works, and takes
// it up again with the answer: running while one is listed.
func TestAgySubagentRuns(t *testing.T) {
	now := time.Now()

	s := &session{status: "idle", program: "agy", seen: "idle", lastOutput: now.Add(-time.Minute), subagents: []proto.Subagent{{Type: "subagent"}}}
	s.tick(now)

	if s.status != "running" {
		t.Fatalf("its subagent at work: %q, want running", s.status)
	}

	s.subagents = nil
	s.tick(now)

	if s.status != "idle" {
		t.Fatalf("its subagent done: %q, want idle", s.status)
	}
}

// Where the terminal cannot tell what runs (macOS: no /proc), an agent's
// session is read by its agent's rules: claude's permission prompt says
// blocked while the pending tool's ● blinks over it.
func TestBlockedWithoutProgram(t *testing.T) {
	now := time.Now()

	s := &session{status: "running", spec: proto.SessionSpec{Agent: "claude"}, emu: cvt.NewEmulator(80, 8), lastOutput: now}
	_, _ = s.emu.WriteString("● Clean index\r\nBash command\r\nDo you want to proceed?\r\n❯ 1. Yes\r\n  2. No\r\n\r\nEsc to cancel · Tab to amend")

	s.tick(now)

	if s.status != "blocked" {
		t.Fatalf("a permission prompt, no program known: %q, want blocked", s.status)
	}
}

func TestShellCommand(t *testing.T) {
	cases := []struct {
		argv []string
		want bool
	}{
		{[]string{"/bin/bash", "-c", "source ~/.claude/shell-snapshots/snapshot-bash-1.sh && eval 'sleep 60'"}, true},
		{[]string{"bash", "-lc", "cargo test"}, true},
		{[]string{"/usr/bin/zsh", "-c", "ls"}, true},
		{[]string{"-sh", "-c", "make"}, true},
		{[]string{"sh", "-e", "-c", "make"}, true},
		{[]string{"/bin/bash", "-O", "extglob", "-c", "echo hello"}, true}, // grok's
		{[]string{"bash", "-o", "pipefail", "script.sh"}, false},
		{[]string{"bash"}, false},                               // an interactive shell
		{[]string{"bash", "script.sh", "-c"}, false},            // a script's own flag
		{[]string{"bash", "--noprofile", "--norc"}, false},      // long flags only
		{[]string{"npm", "exec", "figma-developer-mcp"}, false}, // an MCP server
		{[]string{"node", "-c", "x"}, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := shellCommand(c.argv); got != c.want {
			t.Errorf("shellCommand(%q) = %v, want %v", c.argv, got, c.want)
		}
	}
}

// A background shell leaves claude at its idle prompt: the command under it
// keeps the session running once it outlasts a tick, and idle after.
func TestCommandKeepsRunning(t *testing.T) {
	now := time.Now()
	s := &session{status: "idle", seen: "idle", screenProg: "claude", program: "claude"}

	s.setCommands([]int{42})
	s.tick(now)

	if s.status != "idle" {
		t.Fatalf("a command seen once: %q, want idle", s.status)
	}

	s.setCommands([]int{42})
	s.tick(now)

	if s.status != "running" || !s.info().Shell {
		t.Fatalf("a command seen twice: %q shell=%v, want running on a shell", s.status, s.info().Shell)
	}

	s.seen = "running" // a Bash tool call in the turn: the screen says so itself
	s.tick(now)

	if s.status != "running" || s.info().Shell {
		t.Fatalf("a command in a running turn: %q shell=%v, want running", s.status, s.info().Shell)
	}

	s.emu = cvt.NewEmulator(40, 4) // the turn over, a background command still running: clients hear of it
	_, _ = s.emu.WriteString("● Done.\r\n❯ ")
	s.lastOutput = now.Add(-time.Minute)

	if !s.tick(now) || !s.info().Shell {
		t.Fatalf("the turn over under a command: %q shell=%v, want a change to shell", s.status, s.info().Shell)
	}

	s.seen = "blocked"
	s.tick(now)

	if s.status != "blocked" || s.info().Shell {
		t.Fatalf("a prompt over a running command: %q shell=%v, want blocked", s.status, s.info().Shell)
	}

	s.seen = "idle"
	s.setCommands(nil)
	s.tick(now)

	if s.status != "idle" {
		t.Fatalf("the command done: %q, want idle", s.status)
	}
}

func TestCommandsUnder(t *testing.T) {
	self := strconv.Itoa(os.Getpid())
	if _, err := os.Stat("/proc/" + self + "/task/" + self + "/children"); err != nil {
		t.Skip("no /proc/<pid>/task/<tid>/children here")
	}

	sh := exec.Command("sh", "-c", "sleep 30; true") // the list keeps sh from exec'ing sleep
	plain := exec.Command("sleep", "30")

	for _, c := range []*exec.Cmd{sh, plain} {
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = c.Process.Kill(); _ = c.Wait() })
	}

	var got []int

	for range 100 { // until both have exec'd
		got = commandsUnder(os.Getpid())
		if slices.Contains(got, sh.Process.Pid) && len(cmdline(plain.Process.Pid)) > 0 && cmdline(plain.Process.Pid)[0] == "sleep" {
			break
		}

		time.Sleep(20 * time.Millisecond)
	}

	if !slices.Contains(got, sh.Process.Pid) || slices.Contains(got, plain.Process.Pid) {
		t.Fatalf("commandsUnder = %v, want %d (sh -c) and not %d (sleep)", got, sh.Process.Pid, plain.Process.Pid)
	}
}

// Claude names its permission mode first in the footer under its input box,
// none for its default; with no box in view the mode is not known.
func TestScreenMode(t *testing.T) {
	box := func(footer string) []string {
		return []string{"● Done.", "", "───", "❯ ", "───", footer}
	}

	for _, c := range []struct {
		program string
		lines   []string
		want    string
	}{
		{"claude", box("  ⏵⏵ bypass permissions on (shift+tab to cycle) · esc to interr…"), "bypass"},
		{"claude", box("  ⏵⏵ accept edits on (shift+tab to cycle)"), "edits"},
		{"claude", box("  ⏸ plan mode on (shift+tab to cycle)"), "plan"},
		{"claude", box("  ? for shortcuts"), "ask"},
		{"claude", box("  esc to interrupt"), "ask"},
		{"claude", box("  Press Ctrl-C again to exit"), ""},                                        // a notice in the footer's place
		{"claude", []string{"● plan mode on", "", "───", "❯ ", "───", "  ? for shortcuts"}, "ask"}, // quoted over the box
		{"claude", []string{"Do you want to proceed?", "❯ 1. Yes", "  2. No"}, ""},                 // a dialog in the box's place
		{"codex", box("  ⏵⏵ bypass permissions on"), ""},
	} {
		if got := screenMode(c.program, c.lines); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.program, c.lines[len(c.lines)-1], got, c.want)
		}
	}
}

// Text typed into claude's box and left there keeps the session from sleeping:
// the faint suggestion claude puts in an empty box is no draft.
func TestTypedInput(t *testing.T) {
	for _, c := range []struct {
		name, box string
		want      bool
	}{
		{"empty", "❯ ", false},
		{"suggestion", "❯ \x1b[2mpush and open a PR\x1b[m", false},
		{"typed", "❯ fix the", true},
		{"typed second line", "❯ \r\n  /retro", true},
		{"bash mode", "! git push", true},
		{"bash mode empty", "! ", false},
		{"to an agent", "deep-task check the decoder", true},
		{"stashed", "                                draft stashed\r\n────\r\n❯ ", true},
	} {
		s := &session{status: "idle", program: "claude", emu: cvt.NewEmulator(60, 12), lastOutput: time.Now()}
		_, _ = s.emu.WriteString("❯ push it\r\n● Done.\r\n\r\n────\r\n" + c.box + "\r\n────\r\n  ⏵⏵ bypass permissions on")
		s.tick(time.Now())

		if s.typed != c.want {
			t.Errorf("%s: typed %v, want %v", c.name, s.typed, c.want)
		}
	}
}
