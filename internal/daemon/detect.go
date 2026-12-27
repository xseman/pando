package daemon

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
)

// rules classify an agent's screen the way herdr's detection manifests do,
// reduced to the phrases that decide the state: what the agent prints while
// it waits for a permission or an answer (blocked), while a turn runs
// (running), and at its prompt (idle). Substrings and line patterns match the
// lowercased text of the last screenLines non-empty lines. Titles only help
// with ASCII words: oscFilter drops the spinner glyphs agents put in them.
// ponytail: no regions or priorities — blocked wins over running wins over
// idle, and an unknown program falls back to output timing.
type rules struct {
	blocked, running []string
	runningLine      *regexp.Regexp // a status line only a running turn shows
	// backgroundLine is a row of background work (a subagent, a workflow)
	// listed under the prompt. Its clock ticks while the work runs, so the
	// prompt stops saying idle and output timing decides instead.
	backgroundLine *regexp.Regexp
	titleBlocked   *regexp.Regexp
	// scrolled is the line the app draws over its prompt while its own view
	// is scrolled back: the screen says whether the status holds, not the
	// last wheel.
	scrolled   *regexp.Regexp
	idlePrompt bool // a ❯ prompt line with nothing above says idle
	// idle is what only the prompt at rest shows: a footer a turn replaces.
	// It stays idle under output that leaves the text over the last ❯ line
	// as it was (agy draws none, grok's are the user's messages): a redraw,
	// a ticking clock.
	idle []string
	// subagentTurn is an agent that ends its turn while its subagents work
	// and takes it up again with their answer: one listed says running.
	subagentTurn bool
	// modes are the permission modes the app names under its input box,
	// phrase to mode, the first that matches (screenMode). Its default
	// names none: the footer it draws then says "ask".
	// ponytail: claude's only; codex, gemini, grok and agy show theirs
	// elsewhere, not checked on their screens.
	modes [][2]string
}

const screenLines = 12

// promptLine reports a line that starts with ❯.
func promptLine(line string) bool {
	return strings.HasPrefix(strings.TrimLeft(line, "\t\n\f\r "), "❯")
}

var agentRules = map[string]rules{
	"claude": {
		// "esc to cancel" opens the permission prompt's last line, so it stays
		// in view, whole, when a narrow column wraps the question out of the
		// tail and the rest of that line onto the next.
		blocked: []string{
			"do you want to proceed?", "requests your input", "waiting for permission",
			"do you want to allow", "enter to confirm", "enter to select", "esc to cancel",
		},
		running: []string{"esc to interrupt", "background agents to finish", "mcp tasks still running"},
		// "✻ Orbiting… (5s · ↓ 66 tokens)" or "✻ Wandering… (thinking)"; a finished
		// turn says "✻ Worked for 5s", no ellipsis. A retry takes the spinner's
		// row: "✻ Working at lower priority · next try in 6m · esc to interrupt".
		runningLine: regexp.MustCompile(`(?m)^\s*[*·✢✳✶✻✽]\s+\S.*(?:…(?:\s+\((?:\d+[smh]|thinking)|\s*$)|esc to interrupt)`),
		// "◯ deep-task  Checking the decoder   8m 33s · ↓ 127.6k tokens"
		backgroundLine: regexp.MustCompile(`(?m)^\s*◯\s+\S.*\s\d+[hms](?:\s?\d+[ms])?\b`),
		// "            Jump to bottom (ctrl+End) ↓", centred; an answer is indented by two
		scrolled:   regexp.MustCompile(`(?m)^\s{3,}Jump to bottom\b.*↓\s*$`),
		idlePrompt: true,
		// "⏵⏵ bypass permissions on (shift+tab to cycle)" first in its footer.
		modes: [][2]string{
			{"bypass permissions on", "bypass"},
			{"accept edits on", "edits"},
			{"plan mode on", "plan"},
			{"auto mode on", "auto"},
			{"? for shortcuts", "ask"},
			{"esc to interrupt", "ask"},
		},
	},
	"codex": {
		titleBlocked: regexp.MustCompile(`Action Required`),
		blocked: []string{
			"press enter to confirm or esc to cancel", "enter to submit answer", "allow command?",
			"do you trust the contents of this directory", "[y/n]", "yes (y)",
		},
		// Codex prints the interrupt hint after the elapsed time. The
		// conversation above the prompt can quote the hint on its own.
		runningLine: regexp.MustCompile(`(?m)^\s*[•◦] .+ \(\d+[0-9hms ]* [•·] esc to interrupt\)`),
	},
	"gemini": {
		blocked: []string{"apply this change", "allow execution", "do you want to proceed", "waiting for user confirmation"},
		running: []string{"esc to cancel"},
	},
	"opencode": {
		blocked: []string{"permission required", "esc dismiss"},
		running: []string{"esc to interrupt", "ctrl+c to interrupt"},
	},
	// Its footer: "Shift+Tab:mode │ Ctrl+c:cancel │ Ctrl+x:shortcuts" while a
	// turn runs, without the cancel at rest. A tool's permission says
	// "Tab:next option" in its own footer.
	"grok": {
		blocked: []string{"do you trust the contents of this directory", "tab:next option", "waiting for plan approval"},
		running: []string{"ctrl+c:cancel"},
		idle:    []string{"ctrl+x:shortcuts"},
	},
	// Its footer: "? for shortcuts" at rest, "esc to cancel" while a turn
	// runs and under a dialog.
	"agy": {
		blocked:      []string{"do you trust the contents of this project", "requesting permission for:"},
		running:      []string{"esc to cancel"},
		idle:         []string{"? for shortcuts"},
		subagentTurn: true,
	},
}

// screenState is "blocked", "running" or "idle" when the program's rules
// recognise the screen, else "".
func screenState(program, title string, lines []string) string {
	r, ok := agentRules[program]
	if !ok {
		return ""
	}

	var tail []string
	for i := len(lines) - 1; i >= 0 && len(tail) < screenLines; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			tail = append(tail, lines[i])
		}
	}

	text := strings.ToLower(strings.Join(tail, "\n"))

	// Over its input box claude shows the conversation, which can quote any
	// phrase here (a diff of this file does). Its own are under the box, in
	// the footer, and on the line right over the box's rule: "Waiting for
	// permission…" while the user types holds a dialog back. A dialog takes
	// the box's place, its question over its ❯ 1. Yes: the whole tail counts.
	chrome := text

	if r.idlePrompt {
		if i := inputBox(lines); i >= 0 {
			chrome = strings.ToLower(lines[max(i-2, 0)] + "\n" + strings.Join(lines[i+1:], "\n"))
		}
	}

	has := func(in string, ps []string) bool {
		return slices.ContainsFunc(ps, func(p string) bool { return strings.Contains(in, p) })
	}
	switch {
	case r.titleBlocked != nil && r.titleBlocked.MatchString(title), has(chrome, r.blocked):
		return "blocked"
	case has(chrome, r.running), r.runningLine != nil && r.runningLine.MatchString(text):
		return "running"
	case r.backgroundLine != nil && r.backgroundLine.MatchString(text):
		return ""
	case r.idlePrompt && slices.ContainsFunc(tail, promptLine), has(chrome, r.idle):
		return "idle"
	}

	return ""
}

// inputBox is the index in lines of claude's input box, its last ❯ line
// when that sits under a rule; -1 when a dialog took its place.
func inputBox(lines []string) int {
	for i := len(lines) - 1; i > 0; i-- {
		if promptLine(lines[i]) {
			if strings.HasPrefix(strings.TrimSpace(lines[i-1]), "─") {
				return i
			}

			return -1
		}
	}

	return -1
}

// typedInput reports text typed into claude's input box and not sent: a
// sleep would lose it. The box is the rows between the last two rules, its
// first word the prompt: ❯, ! in bash mode, or the name of the agent it
// talks to. The suggestion claude puts in an empty box ("❯ commit this") is
// faint and does not count. A draft put aside with ctrl+s lives only in
// claude's memory: "draft stashed" over the box counts too.
func typedInput(emu *cvt.Emulator, lines []string) bool {
	bottom := lastRule(lines, len(lines))

	top := lastRule(lines, bottom)
	if top < 0 {
		return false
	}

	if strings.Contains(strings.Join(lines[max(top-1, 0):top+1], "\n"), "draft stashed") {
		return true
	}

	for y := top + 1; y < bottom; y++ {
		word, prompt := false, y == top+1

		for x := range emu.Width() {
			c := emu.CellAt(x, y)
			if c == nil {
				continue
			}

			blank := strings.TrimSpace(c.Content) == ""
			if prompt {
				prompt = !word || !blank
				word = word || !blank

				continue
			}

			if !blank && c.Style.Attrs&uv.AttrFaint == 0 {
				return true
			}
		}
	}

	return false
}

// lastRule is the index in lines of the last rule (a row of ─) above row
// end, -1 when there is none.
func lastRule(lines []string, end int) int {
	for i := end - 1; i >= 0; i-- {
		if strings.HasPrefix(strings.TrimSpace(lines[i]), "─") {
			return i
		}
	}

	return -1
}

// screenMode is the permission mode program's screen names under its input
// box: one of its rules' modes. "" when it has none, no input box is in
// view (a dialog in its place, a view scrolled back) or its footer says
// something else for a moment, so the last one named stands.
func screenMode(program string, lines []string) string {
	r := agentRules[program]
	if len(r.modes) == 0 {
		return ""
	}

	i := inputBox(lines)
	if i < 0 {
		return ""
	}

	footer := strings.ToLower(strings.Join(lines[i+1:], "\n"))
	for _, m := range r.modes {
		if strings.Contains(footer, m[0]) {
			return m[1]
		}
	}

	return ""
}

// scrolledBack reports r's scrolled line in the few lines over the last ❯
// line, where the app draws it: text of an answer higher up does not count.
func (r rules) scrolledBack(lines []string) bool {
	for i := len(lines) - 1; i >= 0; i-- {
		if promptLine(lines[i]) {
			return r.scrolled.MatchString(strings.Join(lines[max(i-4, 0):i], "\n"))
		}
	}

	return false
}

// aboveInput is the screen above its last ❯ line, without the rule over that
// line and the notice or hint above the rule ("✔ Update installed"): the text
// a turn writes into. Empty with no prompt in view.
func aboveInput(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if promptLine(lines[i]) {
			return strings.Join(lines[:max(i-2, 0)], "\n")
		}
	}

	return ""
}

// shells are what agents run a tool's command line in: claude's Bash tool is
// `bash -c source …/shell-snapshots/… && eval …`, codex's `bash -lc`,
// grok's `bash -O extglob -c`, gemini's and opencode's `bash -c`.
var shells = []string{"sh", "bash", "zsh", "fish", "dash", "ksh"}

// shellCommand reports an argv that runs a command line in a shell (`sh -c`,
// `bash -lc`), not an interactive shell or some other program: an MCP server
// is a child of the agent too, and runs for as long as it does.
func shellCommand(argv []string) bool {
	if len(argv) < 2 || !slices.Contains(shells, strings.TrimPrefix(filepath.Base(argv[0]), "-")) {
		return false
	}

	for i := 1; i < len(argv); i++ {
		a := argv[i]

		switch {
		case a == "-o" || a == "-O": // its option name is the next word
			i++
		case !strings.HasPrefix(a, "-"):
			return false
		case !strings.HasPrefix(a, "--") && strings.ContainsRune(a, 'c'):
			return true
		}
	}

	return false
}

// commandsUnder are the shell commands process pid runs as its own children,
// over every thread's list: a runtime may fork from any of them. Grandchildren
// do not count, as an MCP server's `npm exec` runs one of its own.
// ponytail: Linux only, as foreground is; elsewhere nothing is found.
func commandsUnder(pid int) []int {
	if pid <= 0 {
		return nil
	}

	var out []int

	for _, c := range childrenOf(pid) {
		if shellCommand(cmdline(c)) {
			out = append(out, c)
		}
	}

	return out
}

// childrenOf are process pid's direct children, from each of its threads'
// /proc children list; none where /proc does not say.
func childrenOf(pid int) []int {
	dir := "/proc/" + strconv.Itoa(pid) + "/task/"

	tasks, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var out []int

	for _, t := range tasks {
		b, err := os.ReadFile(dir + t.Name() + "/children")
		if err != nil {
			continue
		}

		for f := range strings.FieldsSeq(string(b)) {
			if c, err := strconv.Atoi(f); err == nil {
				out = append(out, c)
			}
		}
	}

	return out
}
