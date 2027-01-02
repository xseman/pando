package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
)

// layoutModel has something in every view and on every page: sessions in each
// state, two shells, changes, matches, accounts with a pool and a machine.
func layoutModel(t *testing.T) *Model {
	t.Helper()

	m := machinesModel(t)
	drainInputs(m)

	m.sessions = nil
	for i, status := range []string{"idle", "running", "blocked", "exited", "asleep"} {
		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: fmt.Sprint("s", i), Workspace: m.ws, Agent: "claude", Name: strings.Repeat("name ", i+1)}, Status: status})
	}

	m.sessions = append(m.sessions, termSession(m.ws, "t1"), termSession(m.ws, "t2"))
	m.tv.id = "t1"

	soon := time.Now().Add(50 * time.Hour)
	m.st.Settings.Usage = true
	m.usage = proto.Usage{Accounts: []proto.Account{
		{Agent: "claude", Name: "default", Plan: "Max 5x", Limits: []proto.Limit{{Window: "5h", Percent: 40, Resets: soon}, {Window: "7d", Model: "Fable", Percent: 96, Resets: soon}}},
		{Agent: "agy", Name: "work", Plan: "Pro", Note: "paused: its sign-in lapsed", Limits: []proto.Limit{{Pool: "Claude and GPT", Window: "1mo", Percent: 3, Resets: soon}}},
	}}

	m.scm.onGit(m, gitMsg{ws: m.ws, repos: []string{m.ws}, status: map[string]git.Status{m.ws: {Branch: "main", Changes: []git.Entry{
		{Path: "a/b.go", Letter: 'M'}, {Path: "a/c.go", Letter: 'U'}, {Path: "x/y/z.go", Letter: 'M'}, {Path: "d.go", Letter: 'D'},
	}}}})

	mustWrite(t, filepath.Join(m.ws, "main.go"), "package main\n\n// main says hi, in a comment as long as it takes to wrap or to scroll 漢字.\nfunc main() {\n\tprintln(\"hi\")\n}\n")
	mustWrite(t, filepath.Join(m.ws, "session_handler_benchmark_test.go"), "package main\n")
	m.ex.rebuild(m)

	return m
}

// drawsAt has m draw at every size of ws by hs, menu row included: a frame of
// exactly that many rows and columns, and no panic.
func drawsAt(t *testing.T, m *Model, ws, hs []int) {
	t.Helper()

	w, h := 0, 0

	defer func() {
		if p := recover(); p != nil {
			t.Errorf("%dx%d: panic: %v\n%s", w, h, p, debug.Stack())
		}
	}()

	for _, h = range hs {
		for _, w = range ws {
			m.Update(tea.WindowSizeMsg{Width: w, Height: h})

			lines := strings.Split(m.View().Content, "\n")
			if len(lines) != h {
				t.Errorf("%dx%d: %d rows", w, h, len(lines))
				return
			}

			for i, l := range lines {
				if n := ansi.StringWidth(l); n != w {
					t.Errorf("%dx%d: row %d is %d wide: %q", w, h, i, n, ansi.Strip(l))
					return
				}
			}
		}
	}
}

// upTo are 1 to n, then more.
func upTo(n int, more ...int) []int {
	out := make([]int, n, n+len(more))
	for i := range out {
		out[i] = i + 1
	}

	return append(out, more...)
}

// TestEveryLayoutAtEverySize: whatever is on screen, a terminal of any size
// gets a frame that is exactly it. Going from size to size, a layout meets
// what the one before left it, as it does under a hand that drags the window.
func TestEveryLayoutAtEverySize(t *testing.T) {
	type state struct {
		name string
		set  func(m *Model)
	}

	open := func(files ...string) func(m *Model) {
		return func(m *Model) {
			for _, f := range files {
				fire(m, m.openFile(filepath.Join(m.ws, f), false))
			}
		}
	}

	mains := []state{
		{"empty", func(*Model) {}},
		{"session", func(m *Model) { m.switchSession("s1") }},
		{"file", open("README.md", "main.go", "session_handler_benchmark_test.go")},
		{"markdown", func(m *Model) { open("README.md")(m); fire(m, m.toggleRendered()) }},
		{"find", func(m *Model) { open("main.go")(m); press(m, "ctrl+h", "m") }},
		{"settings", func(m *Model) { m.toggleSettings() }},
		{"usage", func(m *Model) { m.viewToTab(viewUsage, m.cur, sideInto) }},
		{"machines", func(m *Model) { machinesTab(m, "") }},
		{"split", func(m *Model) { open("README.md", "main.go")(m); m.splitEditor(sideRight) }},
		{"grid", func(m *Model) {
			open("README.md", "main.go")(m)
			m.splitEditor(sideDown)
			m.switchSession("s1")
			m.splitEditor(sideRight)
		}},
	}
	terms := []state{
		{"no terminal", func(*Model) {}},
		{"terminal", func(m *Model) { m.showPanel(ptTerm) }},
		{"problems", func(m *Model) { m.showPanel(ptProblems) }},
		{"maximized", func(m *Model) { m.showPanel(ptTerm); m.maximizeTerminal(true) }},
	}
	sides := []state{
		{"hidden", func(m *Model) { m.hidden = [2]bool{true, true}; m.fixFocus() }},
		{"Files", func(m *Model) { m.showView(viewFiles) }},
		{"Changes", func(m *Model) { m.showView(viewGit) }},
		{"Search", func(m *Model) { m.showView(viewSearch) }},
		{"Sessions", func(m *Model) { m.showView(viewAgents) }},
		{"filter", func(m *Model) { m.showView(viewFiles); m.startFilter(viewFiles) }},
		{"both sides", func(m *Model) { m.moveTool("git", 1, ""); m.showView(viewGit) }},
		{"right", func(m *Model) {
			for _, id := range []string{"git", "search", "agents", "files"} {
				m.moveTool(id, 1, "")
			}
		}},
	}
	focuses := []state{
		{"side", func(m *Model) { m.focus = onSide; m.fixFocus() }},
		{"main", func(m *Model) { m.focus = onMain }},
		{"panel", func(m *Model) { m.focus = onPanel; m.fixFocus() }},
	}
	boxes := []state{
		{"menu", func(m *Model) { m.openMenus() }},
		{"context menu", func(m *Model) { m.menuOf(m.ex.items(m), 30, 8) }},
		{"picker", func(m *Model) { m.projectPicker() }},
		{"commands", func(m *Model) { m.quickOpen(indexMsg{ws: m.ws, files: []string{"main.go"}}, qoAll) }},
		{"new session", func(m *Model) { m.harnessPicker(m.ws) }},
		{"prompt", func(m *Model) {
			m.modal = newPrompt("Save as", strings.Repeat("long/", 20), func(*Model, string) tea.Cmd { return nil })
		}},
		{"dialog", func(m *Model) {
			m.modal = newDialog(strings.Repeat("Delete it? ", 9), item{label: "Delete"}, cancelItem())
		}},
		{"folder", func(m *Model) { m.addProjectPrompt() }},
		{"keys", func(m *Model) { m.modal = m.helpModal() }},
		{"image", func(m *Model) {
			img := fileImage{id: fileImageHigh<<24 | 16, pixels: image.Pt(1280, 800), cols: 20, rows: 8}
			m.modal = &modal{form: &imageBox{img: img, file: "a file", name: strings.Repeat("long", 9) + ".png"}, x: -1}
		}},
	}

	// Every size is drawn, by a third of the layouts each: all of them at all
	// sizes take minutes under -race.
	n := 0
	check := func(sets ...state) {
		names := make([]string, len(sets))
		for i, s := range sets {
			names[i] = s.name
		}

		var ws []int
		for w := 1 + n%3; w <= 60; w += 3 {
			ws = append(ws, w)
		}

		n++

		t.Run(strings.Join(names, ", "), func(t *testing.T) {
			m := layoutModel(t)
			for _, s := range sets {
				s.set(m)
			}

			drawsAt(t, m, append(ws, 80, 81, 120, 300), upTo(20, 45, 100))
		})
	}

	for i, main := range mains {
		for j, term := range terms {
			check(main, sides[(i+3*j)%len(sides)], term, focuses[(i+j)%len(focuses)])
		}
	}

	for _, box := range boxes {
		check(box)
	}
}

// TestBoxesOnSmallScreens: what a box is for is on screen in a small terminal
// too: a dialog's buttons, a picker's selected row, a key with what it does.
func TestBoxesOnSmallScreens(t *testing.T) {
	m := testModelSized(t, 24, 5)
	m.modal = newDialog("Kill the session order_history? Its program ends.", item{label: "Kill", run: func(*Model) tea.Cmd { return nil }}, cancelItem())

	out := checkWidths(t, m)
	if !strings.Contains(out, " Cancel    Kill ") || !strings.Contains(out, "Kill the") {
		t.Fatalf("no buttons:\n%s", out)
	}

	y := slices.IndexFunc(strings.Split(out, "\n"), func(l string) bool { return strings.Contains(l, " Cancel ") })
	x, _, _ := strings.Cut(strings.Split(out, "\n")[y], "Cancel")
	click(m, ansi.StringWidth(x), y, tea.MouseLeft)

	if m.modal != nil {
		t.Fatal("a click on Cancel closes it")
	}

	m = testModelSized(t, 40, 10)
	m.modal = newPicker("New session", []item{
		{label: "claude", group: "Recently opened", run: func(*Model) tea.Cmd { return nil }},
		{label: "codex", group: "Recently opened", run: func(*Model) tea.Cmd { return nil }},
	})

	if out := checkWidths(t, m); !strings.Contains(out, "claude") {
		t.Fatalf("the selected row is out of the box:\n%s", out)
	}

	m.modal = m.helpModal()

	for _, want := range []string{"files", "changes", "sessions"} {
		if out := checkWidths(t, m); !strings.Contains(out, want) {
			t.Fatalf("no %q among the keys:\n%s", want, out)
		}

		m.modal.l.top++
	}
}
