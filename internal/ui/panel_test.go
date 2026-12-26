package ui

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/proto"
)

// panelModel is a model with two shells and the panel open under the
// editor on the Terminal.
func panelModel(t *testing.T) *Model {
	t.Helper()

	m := testModelSized(t, 120, 30)
	m.sessions = append(m.sessions, termSession(m.ws, "t1"), termSession(m.ws, "t2"))
	drainInputs(m)
	press(m, "ctrl+j")

	return m
}

// at is where text shows on screen, its first cell.
func at(t *testing.T, m *Model, text string) (int, int) {
	t.Helper()

	for y, l := range strings.Split(checkWidths(t, m), "\n") {
		if i := strings.Index(l, text); i >= 0 {
			return ansi.StringWidth(l[:i]), y
		}
	}

	t.Fatalf("%q is not on screen", text)

	return 0, 0
}

// The panel's tabs switch what it shows; on a list's tab the keys are
// pando's, not the shell's; each shell has a tab, and a right click on the
// tabs opens the panel's menu.
func TestPanelTabs(t *testing.T) {
	m := panelModel(t)
	m.sessions[len(m.sessions)-2].Program = "fish"
	m.sessions[len(m.sessions)-1].Program = "claude"

	x, y := at(t, m, "Problems")
	_, cmd := m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
	fire(m, cmd)

	if m.ptab != ptProblems || !strings.Contains(checkWidths(t, m), "No problems have been detected") {
		t.Fatalf("the Problems tab: %d", m.ptab)
	}

	press(m, "x")

	if len(m.inputs) != 0 || m.termFocused() {
		t.Fatal("a key on the Problems tab went to the shell")
	}

	x, y = at(t, m, "claude")
	click(m, x, y, tea.MouseLeft)

	if m.ptab != ptTerm || m.tv.id != "t2" {
		t.Fatalf("back to the Terminal on claude: tab %d, shell %q", m.ptab, m.tv.id)
	}

	x, y = at(t, m, "fish")
	click(m, x, y, tea.MouseLeft)

	if m.tv.id != "t1" {
		t.Fatalf("fish picked shows %q", m.tv.id)
	}

	click(m, x, y, tea.MouseRight)
	choose(t, m, "Kill Terminal…")

	if m.modal == nil || !strings.Contains(m.modal.title, "Kill") {
		t.Fatalf("Kill Terminal… asks first: %+v", m.modal)
	}

	m.modal = nil
	click(m, x, y, tea.MouseRight)

	i := slices.Index(labels(m), "New Terminal")
	if i < 0 {
		t.Fatalf("the menu starts no shell: %q", labels(m))
	}

	md := m.modal
	m.modal = nil

	if md.choose(m, i) == nil {
		t.Fatal("New Terminal starts no shell")
	}

	m.Update(tea.WindowSizeMsg{Width: 70, Height: 24})
	checkWidths(t, m)
}

// agentsOnly are m's sessions with its shells gone.
func agentsOnly(m *Model) (out []proto.Session) {
	for _, s := range m.mainSessions() {
		out = append(out, *s)
	}

	return out
}

// The last shell gone shuts the panel on the Terminal, not on another tab.
func TestPanelStaysForItsLists(t *testing.T) {
	m := panelModel(t)
	m.ptab = ptProblems
	m.Update(sessionsMsg(agentsOnly(m)))

	if !m.termOpen() {
		t.Fatal("the last shell gone shuts the panel on the Problems tab")
	}
}

// A worktree a state.json leaves on a tab there is no more, as the Output of
// before, opens on the Terminal.
func TestPanelTabGone(t *testing.T) {
	m := testModel(t)
	wt := t.TempDir()
	m.wss = append(m.wss, proto.Workspace{Path: wt, Project: m.ws, Branch: "feat"})
	m.st.Terminals = map[string]proto.Terminal{wt: {Open: true, Panel: "output"}}

	m.showPanel(ptProblems)
	m.switchWorkspace(wt)

	if m.ptab != ptTerm || !m.termOpen() {
		t.Fatalf("a saved Output: open %v, on %v", m.termOpen(), m.ptab)
	}

	checkWidths(t, m)
}

// A click on the Problems tab lists the problems there are.
func TestProblemsTabLists(t *testing.T) {
	m, _ := diagModel(t)
	m.sessions = append(m.sessions, termSession(m.ws, "t1"))
	drainInputs(m)
	press(m, "ctrl+j")

	x, y := at(t, m, "Problems")
	pointAt(m, x+1, y) // the click finds the pointer in its shape

	_, cmd := m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
	fire(m, cmd)

	if m.probs == nil || m.probs.count() != 3 || m.probs.sourceW() != 0 || !strings.Contains(checkWidths(t, m), "undefined: undefined") {
		t.Fatalf("the Problems tab: %+v", m.probs)
	}

	// A row under the mouse lights, as the panel's lists do.
	in := m.panelInner()
	m.Update(tea.MouseMotionMsg{X: in.x + in.w - 5, Y: in.y + 3}) // the row under the selected one

	if body := m.panelBody(in.w, in.h); !strings.Contains(body[3], bgParams(pal.hoverBg)) || strings.Contains(body[4], bgParams(pal.hoverBg)) {
		t.Fatalf("the problem under the mouse lights, alone:\n%s", strings.Join(body, "\n"))
	}
}

// TestPanelTabHover: a tab of the panel under the mouse goes from grey to ink
// in a box of its own, as an editor's does, and nothing beside it moves.
func TestPanelTabHover(t *testing.T) {
	m := panelModel(t)
	grey := "\x1b[" + fgParams(pal.descFg) + "mProblems"

	if edge := m.termPanelLines()[tabsAt]; !strings.Contains(edge, grey) {
		t.Fatalf("a tab with no pointer on it: %q", edge)
	}

	before := strings.Split(checkWidths(t, m), "\n")
	x, y := at(t, m, "Problems")
	pointAt(m, x+1, y)

	if edge := m.termPanelLines()[tabsAt]; strings.Contains(edge, grey) || strings.Contains(edge, bgParams(pal.hoverBg)) {
		t.Fatalf("the hovered tab: %q", edge)
	}

	after := strings.Split(checkWidths(t, m), "\n")
	if want := strings.Replace(before[y], "  Problems │", "│ Problems │", 1); after[y] != want {
		t.Fatalf("the hovered tab's row:\n%q, want\n%q", after[y], want)
	}
}

// TestNewShellButton: the + after the last shell's tab starts one more, with
// the keyboard, from the Problems too.
func TestNewShellButton(t *testing.T) {
	started := 0

	fakeDaemon(t, func(method, _ string) proto.Response {
		if method == "session.new" {
			started++
			return proto.Response{Result: json.RawMessage(`{"id":"t3","agent":"terminal","status":"idle"}`)}
		}

		return proto.Response{}
	})

	m := panelModel(t)
	m.ptab, m.focus = ptProblems, onMain

	x, y := at(t, m, " + ")
	runAll(m.mouse(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft}))

	if started != 1 || m.ptab != ptTerm || m.focus != onPanel {
		t.Fatalf("the + started %d shells, tab %d, focus %d", started, m.ptab, m.focus)
	}
}

// TestPanelTabsRoom: with more shells than room their tabs scroll, the one in
// front in sight, and the + and the Problems stay; in a panel too narrow for
// that all of them are one strip, which reaches the Problems.
func TestPanelTabsRoom(t *testing.T) {
	m := panelModel(t)

	for i := range 12 {
		m.sessions = append(m.sessions, termSession(m.ws, fmt.Sprintf("more%d", i)))
	}

	has := func(tabs []frameTab, id string) bool {
		return slices.ContainsFunc(tabs, func(t frameTab) bool { return t.id == id })
	}

	for w := 30; w <= 160; w++ {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		checkWidths(t, m)

		for _, front := range []string{"t1", "more11", problemsTab} {
			m.ptab = ifElse(front == problemsTab, ptProblems, ptTerm)
			if m.ptab == ptTerm {
				m.tv.id = front
			}

			tabs, room := m.termTabs(), tabRoom(m.area().w)

			for i, x := 0, 0; i < len(tabs); i++ {
				if tabs[i].x < x || tabs[i].x+tabs[i].w > room {
					t.Fatalf("%d wide: tab %q from %d, %d wide, over the one before or the end at %d", w, tabs[i].id, tabs[i].x, tabs[i].w, room)
				}

				x = tabs[i].x + tabs[i].w + tabGap
			}

			if !has(tabs, front) {
				t.Fatalf("%d wide: %q is in front and out of sight", w, front)
			}

			if last := tabs[len(tabs)-1]; w >= 100 && (!has(tabs, newShellTab) || last.id != problemsTab || last.x+last.w != room) {
				t.Fatalf("%d wide: the + and the Problems do not stay at the end: %+v", w, tabs)
			}
		}
	}
}

// TestNewShellTakesNoKeyboard: a shell the panel starts for itself leaves the
// keyboard where it is; New Terminal has it, starts one shell and shows it.
func TestNewShellTakesNoKeyboard(t *testing.T) {
	started := 0

	fakeDaemon(t, func(method, _ string) proto.Response {
		if method == "session.new" {
			started++
			return proto.Response{Result: json.RawMessage(fmt.Sprintf(`{"id":"new%d","agent":"terminal","status":"idle"}`, started))}
		}

		return proto.Response{}
	})

	m := testModelSized(t, 120, 30)
	m.switchSession("s1")
	m.focus = onMain
	m.setTermOpen(true)
	m.Update(newSessionMsg(termSession(m.ws, "own")))

	if m.focus != onMain || m.tv.id != "own" {
		t.Fatalf("the panel's own shell: focus %d, shell %q", m.focus, m.tv.id)
	}

	m.ptab = ptProblems
	press(m, "ctrl+shift+`")

	if m.focus != onPanel || m.ptab != ptTerm {
		t.Fatalf("New Terminal over the Problems: focus %d, tab %d", m.focus, m.ptab)
	}

	m.sessions = agentsOnly(m)
	m.tv.id = ""
	m.setTermOpen(false)
	runAll(m.key(keyMsg("ctrl+shift+`")))

	if started != 1 {
		t.Fatalf("New Terminal with the panel shut started %d shells", started)
	}
}

// TestCloseShortPanel: with no room over the terminal, the last shell ending
// shuts the panel, and so does Close Terminal: neither starts a shell.
func TestCloseShortPanel(t *testing.T) {
	for _, step := range []func(m *Model){
		func(m *Model) { m.Update(sessionsMsg(m.sessions[:1])) },
		func(m *Model) { _ = pickItem(t, m, &modal{items: m.terminalItems()}, "Close Terminal") },
	} {
		m := panelModel(t)
		m.Update(tea.WindowSizeMsg{Width: 120, Height: 9})
		m.focus = onMain

		if m.termRows() != 0 {
			t.Fatalf("the panel has %d rows", m.termRows())
		}

		step(m)

		if m.termOpen() || m.focus != onMain {
			t.Fatalf("open %v, focus %d", m.termOpen(), m.focus)
		}
	}
}

// TestProblemsAreNoShell: with the Problems in front the shell behind them
// takes no key, and Focus Terminal brings it back.
func TestProblemsAreNoShell(t *testing.T) {
	m := panelModel(t)
	_ = m.openPeek("Problems", nil)

	press(m, "ctrl+f")

	if m.tv.find.on || m.keyContext() != ctxList {
		t.Fatalf("the find of a shell not on screen: %v, context %d", m.tv.find.on, m.keyContext())
	}

	_ = pickItem(t, m, &modal{items: m.terminalItems()}, "Focus Terminal")

	if !m.termFocused() {
		t.Fatal("the keyboard stays in the Problems")
	}
}
