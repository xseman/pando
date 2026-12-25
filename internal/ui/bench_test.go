package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// Bubble Tea calls View after every Update, so what these cost times the
// message rate (mouse motion, a busy session's screens) is how much of the
// event loop is left for keys. go test -run '^$' -bench . ./internal/ui

// benchModel is a framed 220x55 window, the session s1 shown over the
// editor area on a busy screen whose rows are padded to its width, as the
// emulator pads a row it cleared.
func benchModel(tb testing.TB) *Model {
	tb.Helper()

	m := testModelSized(tb, 220, 55)
	drainInputs(m)

	m.Update(tea.WindowSizeMsg{Width: 220, Height: 55})
	m.Update(focusSessionMsg("s1"))

	cols := m.mainW() - 1
	lines := make([]string, m.mainH())

	for y := range lines {
		l := fmt.Sprintf("\x1b[38;5;%dm● line %d\x1b[0m \x1b[1mThinking about the problem\x1b[0m 13:38:11.784016023 src/deep/x.go:1", y%200+16, y)
		lines[y] = l + strings.Repeat(" ", max(cols-ansi.StringWidth(l), 0))
	}

	m.term.id, m.term.scr = "s1", proto.Screen{Lines: lines, Cols: cols, CursorVisible: true, Scrollback: 5000}

	return m
}

// profilesModel is benchModel with Sessions on screen and 20 claude sessions,
// every other one in profile work.
func profilesModel(tb testing.TB) *Model {
	tb.Helper()

	m := benchModel(tb)
	m.side = viewAgents
	m.st.Settings.Profiles = map[string]map[string][]string{"claude": {"work": workEnv, "fast": {"ANTHROPIC_MODEL=x"}}}
	m.st.Agents["claude"] = []string{"claude"}

	base := m.sessions[0]
	m.sessions = nil

	for i := range 20 {
		s := base
		s.ID, s.Name, s.Agent = ifElse(i == 0, "s1", fmt.Sprint("c", i)), "claude-session", "claude" // s1 stays the one on screen
		s.Conversation = &proto.Conversation{Agent: "claude", ID: s.ID}

		if i%2 == 0 {
			s.Env = workEnv
		}

		m.sessions = append(m.sessions, s)
	}

	return m
}

func BenchmarkViewSession(b *testing.B) {
	m := benchModel(b)

	b.ReportAllocs()

	for b.Loop() {
		_ = m.View()
	}
}

// scrolled gives scr with its lines moved up by one more with each call, the
// first of them last.
func scrolled(scr proto.Screen) func() proto.Screen {
	return func() proto.Screen {
		scr.Lines = append(slices.Clone(scr.Lines[1:]), scr.Lines[0])
		scr.Pushed++

		return scr
	}
}

// BenchmarkStreaming is one turn of a busy session: the daemon's screen
// event, then the screen it asked for, each drawn as Bubble Tea draws after
// every message.
func BenchmarkStreaming(b *testing.B) {
	m := benchModel(b)
	next := scrolled(m.term.scr)

	b.ReportAllocs()

	for b.Loop() {
		stream(m, "s1", next())
	}
}

// largeFile is an editable Go file of 4900 lines, near the 5000 past which
// a file opens read-only, with the cursor at line 4000.
func largeFile(tb testing.TB) *Model {
	tb.Helper()

	var b strings.Builder

	b.WriteString("package big\n\n")

	for i := range 2449 {
		fmt.Fprintf(&b, "func F%d(a, b int) int { return a*%d + b // comment %d\n}\n", i, i, i)
	}

	m, _ := editorModel(tb, "big.go", b.String())
	drainInputs(m)
	m.pv.cur = pos{4000, 5}

	return m
}

// BenchmarkTypeLargeFile types a letter into largeFile and deletes it, each
// drawn: the line rendered again, the suggestions from the file's words.
func BenchmarkTypeLargeFile(b *testing.B) {
	m := largeFile(b)

	b.ReportAllocs()

	for b.Loop() {
		m.Update(keyMsg("x"))
		_ = m.View()
		m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
		_ = m.View()
	}
}

// largeMarkdown is an editable changelog of 4900 lines open beside its
// rendering, the cursor at line 4000.
func largeMarkdown(tb testing.TB) *Model {
	tb.Helper()

	var b strings.Builder

	for i := range 700 {
		fmt.Fprintf(&b, "## v1.%d.0\n\n- Fixed *the* `thing` %d, see [#%d](https://x.y/%d)\n- Added **more** of it\n- Changed a b c\n\n", i, i, i, i)
	}

	m, _ := editorModel(tb, "CHANGELOG.md", b.String())
	drainInputs(m)
	m.Update(tea.WindowSizeMsg{Width: 220, Height: 55})
	m.pv.setMarkdown(m, 2)
	m.pv.cur = pos{4000, 5}

	return m
}

// BenchmarkTypeMarkdown types a letter into largeMarkdown and deletes it,
// each drawn: the line highlighted again, the file parsed again and the one
// block it changed laid out again.
func BenchmarkTypeMarkdown(b *testing.B) {
	m := largeMarkdown(b)

	b.ReportAllocs()

	for b.Loop() {
		m.Update(keyMsg("x"))
		_ = m.View()
		m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
		_ = m.View()
	}
}

// BenchmarkViewLongLine draws a minified bundle, ten lines of 50 000 cells,
// scrolled into them: a row costs what it shows, not its line.
func BenchmarkViewLongLine(b *testing.B) {
	m, _ := editorModel(b, "min.js", strings.Repeat(strings.Repeat("var foo = bar(1); ", 2800)+"\n", 10))
	m.pv.left = 20000

	b.ReportAllocs()

	for b.Loop() {
		_ = m.View()
	}
}

// BenchmarkViewFile draws this package's largest source file, highlighted,
// beside the session.
func BenchmarkViewFile(b *testing.B) {
	m := benchModel(b)

	openApp(b, m)

	b.ReportAllocs()

	for b.Loop() {
		_ = m.View()
	}
}

// BenchmarkHoverSession looks for the link under the pointer, as each mouse
// motion over a session does.
func BenchmarkHoverSession(b *testing.B) {
	m := benchModel(b)

	b.ReportAllocs()

	for b.Loop() {
		_ = m.term.linkAt(m, "s1", 70, 25)
	}
}

// benchDrag moves the pointer, its button held, across the editor area's
// middle row, and draws after each motion as Bubble Tea does: what a drag
// costs once motionGap lets a frame through.
func benchDrag(b *testing.B, m *Model) {
	b.Helper()

	a := m.area()
	i := 0

	b.ReportAllocs()

	for b.Loop() {
		i++
		m.Update(tea.MouseMotionMsg{X: a.x + 5 + i%(a.w-10), Y: a.y + a.h/2, Button: tea.MouseLeft})
		_ = m.View()
	}

	if m.drag == nil {
		b.Fatal("no drag held")
	}
}

// BenchmarkDragTab carries app.go's tab over its own group.
func BenchmarkDragTab(b *testing.B) { benchDrag(b, tabHeld(b)) }

// tabHeld is benchModel with app.go open and its tab pressed, to drag.
func tabHeld(tb testing.TB) *Model {
	tb.Helper()

	m := benchModel(tb)
	openApp(tb, m)

	tab := m.editorTabs()[0]
	m.Update(tea.MouseClickMsg{X: m.stripX() + tab.x + 1, Y: m.stripY(), Button: tea.MouseLeft})

	if m.drag == nil {
		tb.Fatal("app.go's tab is not held")
	}

	return m
}

// BenchmarkDragFile carries README.md from Explorer over app.go's group.
func BenchmarkDragFile(b *testing.B) {
	m := benchModel(b)
	openApp(b, m)

	x, top := m.sideRect().x+4, m.bodyTop(viewFiles) // the root, src, README.md
	m.Update(tea.MouseClickMsg{X: x, Y: top + 2, Button: tea.MouseLeft})

	if m.drag == nil || m.drag.kind != dragOpen || filepath.Base(m.pv.path) != "README.md" {
		b.Fatalf("README.md held: %+v, %q", m.drag, m.pv.path)
	}

	benchDrag(b, m)
}

// openApp opens this package's app.go in m, highlighted.
func openApp(tb testing.TB, m *Model) {
	tb.Helper()

	src, err := os.ReadFile("app.go")
	if err != nil {
		tb.Fatalf("read app.go: %v", err)
	}

	path := filepath.Join(m.ws, "app.go")
	mustWrite(tb, path, string(src))
	fire(m, m.openFile(path, false))
}

// TestAllocBudgets holds View and hover to their allocations: unlike time,
// the count is the same on every machine for a Go version, so CI catches a
// regression (make test runs it without -race). A budget sits ~15% over the
// count; a change that beats it lowers it, one that has to raise it says why.
func TestAllocBudgets(t *testing.T) {
	if raceOn {
		t.Skip("-race drops sync.Pool items: the counts vary")
	}

	session, file, large, md, held, pal, profiles := benchModel(t), benchModel(t), largeFile(t), largeMarkdown(t), tabHeld(t), benchModel(t), profilesModel(t)
	machines := machinesBench(t)
	openApp(t, file)
	openApp(t, pal)
	pressFire(pal, "ctrl+shift+p") // quick open's Actions, once the files are listed

	quick, streamed := quickModel(t, qoAll), quickModel(t, qoAll)
	press(quick, "w", "i", "d")

	next, under := scrolled(session.term.scr), scrolled(streamed.term.scr)
	files, changes, results := filesModel(t, 5000)(), changesModel(t, 1, 5000)(), searchModel(t, false, 20000)()
	downUp := func(m *Model) func() {
		return func() {
			press(m, "down")
			_ = m.View()
			press(m, "up")
			_ = m.View()
		}
	}

	a, x, y := held.area(), 0, 0

	for _, c := range []struct {
		name   string
		budget float64
		f      func()
	}{
		{"View, session", 45, func() { _ = session.View() }},
		{"View, file", 65, func() { _ = file.View() }},
		{"View, sessions in profiles", 40, func() { _ = profiles.View() }}, // a profile is worked out once, not per frame
		{"hover", 17, func() { _ = session.term.linkAt(session, "s1", 70, 25) }},
		{"typing in a large file", 1130, func() {
			large.Update(keyMsg("x"))
			_ = large.View()
			large.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			_ = large.View()
		}},
		{"typing in a large Markdown file", 515, func() {
			md.Update(keyMsg("x"))
			_ = md.View()
			md.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			_ = md.View()
		}},
		{"streaming turn", 145, func() {
			stream(session, "s1", next())
		}},
		{"typing in the palette", 280, func() {
			pal.Update(keyMsg("g"))
			_ = pal.View()
			pal.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			_ = pal.View()
		}},
		{"typing in quick open over 20 000 files", 500, func() {
			quick.Update(keyMsg("g"))
			_ = quick.View()
			quick.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			_ = quick.View()
		}},
		{"a session streaming under quick open", 205, func() {
			stream(streamed, "s1", under())
		}},
		{"down and up in 5000 files", 690, downUp(files)},
		{"down and up in 5000 changes", 210, downUp(changes)},
		{"down and up in 20 000 search hits", 370, downUp(results)},
		{"a tab dragged", 22, func() {
			x = (x + 7) % (a.w - 10)
			held.Update(tea.MouseMotionMsg{X: a.x + 5 + x, Y: a.y + a.h/2, Button: tea.MouseLeft})
			_ = held.View()
		}},
		{"the pointer down Machines", 132, func() {
			y, machines.drawnAt = y+1, time.Time{} // no motion waits for its frame
			machines.Update(tea.MouseMotionMsg{X: machines.mainX() + 8, Y: machines.mainY() + y})
			_ = machines.View()
		}},
	} {
		if n := testing.AllocsPerRun(10, c.f); n > c.budget {
			t.Errorf("%s: %.0f allocations, budget %.0f", c.name, n, c.budget)
		}
	}
}

// BenchmarkHoverMachines moves the pointer down Machines over a busy
// machine, Sessions beside it: 60 projects of 120 worktrees with 75
// sessions, as each mouse motion redraws.
func BenchmarkHoverMachines(b *testing.B) {
	m := benchModel(b)
	m.side = viewAgents

	base := m.sessions[0]
	m.wss, m.sessions, m.st.Projects = nil, nil, nil

	for p := range 60 {
		project := fmt.Sprint("/src/p", p)
		m.st.Projects = append(m.st.Projects, project)

		for w := range 2 {
			path := project + ifElse(w == 0, "", fmt.Sprint("-w", w))
			m.wss = append(m.wss, proto.Workspace{Path: path, Project: project, Main: w == 0})
		}
	}

	for i := range 75 {
		s := base
		s.ID, s.Workspace = fmt.Sprint("s", i), m.wss[i*2%len(m.wss)].Path
		m.sessions = append(m.sessions, s)
	}

	_ = m.openMachines("")
	m.View()

	b.ResetTimer()

	for i := range b.N {
		m.Update(tea.MouseMotionMsg{X: m.mainX() + 8, Y: 6 + i%40})
		m.View()
	}
}
