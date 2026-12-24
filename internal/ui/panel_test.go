package ui

import (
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
// pando's, not the shell's; the shells are a select, + before it.
func TestPanelTabs(t *testing.T) {
	m := panelModel(t)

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

	x, y = at(t, m, "Terminal")
	click(m, x+1, y, tea.MouseLeft)

	if m.ptab != ptTerm {
		t.Fatalf("back to the Terminal: %d", m.ptab)
	}

	// The select: its list shows another shell, or asks to kill the one
	// shown; + starts one.
	x, y = at(t, m, "1: bash ▾")
	click(m, x+1, y, tea.MouseLeft)
	choose(t, m, "2: bash")

	if m.tv.id != "t2" {
		t.Fatalf("2: bash picked shows %q", m.tv.id)
	}

	x, y = at(t, m, "2: bash ▾")
	click(m, x+1, y, tea.MouseLeft)
	choose(t, m, "Kill Terminal…")

	if m.modal == nil || !strings.Contains(m.modal.title, "Kill") {
		t.Fatalf("Kill Terminal… asks first: %+v", m.modal)
	}

	m.modal = nil

	if _, cmd := m.Update(tea.MouseClickMsg{X: x - 2, Y: y, Button: tea.MouseLeft}); cmd == nil {
		t.Fatal("+ starts no shell")
	}

	// ⋮ opens the tab's menu.
	x, y = at(t, m, icEllipsis.s())
	click(m, x, y, tea.MouseLeft)

	if m.modal == nil {
		t.Fatal("⋮ opens no menu")
	}

	m.modal = nil
	m.Update(tea.WindowSizeMsg{Width: 70, Height: 24})
	checkWidths(t, m)
}

// The last shell gone shuts the panel on the Terminal, not on another tab.
func TestPanelStaysForItsLists(t *testing.T) {
	m := panelModel(t)
	m.ptab = ptProblems
	m.Update(sessionsMsg(m.mainSessions()))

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
	_, cmd := m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
	fire(m, cmd)

	if m.probs == nil || m.probs.count() != 3 || m.probs.sourceW() != 0 || !strings.Contains(checkWidths(t, m), "undefined: undefined") {
		t.Fatalf("the Problems tab: %+v", m.probs)
	}

	// A row under the mouse lights, as the sidebar's lists do.
	_, y0, w, h, _ := m.panelOrigin()
	m.Update(tea.MouseMotionMsg{X: m.mainX() + w - 5, Y: y0 + 3}) // the row under the selected one

	if body := m.panelBody(w, h); !strings.Contains(body[3], bgParams(pal.hoverBg)) || strings.Contains(body[4], bgParams(pal.hoverBg)) {
		t.Fatalf("the problem under the mouse lights, alone:\n%s", strings.Join(body, "\n"))
	}
}

// The Terminal's select, VS Code's, names the shell shown; its list picks
// another, the one shown checked.
func TestTermSelect(t *testing.T) {
	m := panelModel(t)
	m.sessions[len(m.sessions)-2].Program = "fish"
	m.sessions[len(m.sessions)-1].Program = "claude"
	m.tv.id = m.sessions[len(m.sessions)-2].ID

	x, y := at(t, m, "1: fish ▾")
	click(m, x+1, y, tea.MouseLeft)

	if m.modal == nil || !slices.Contains(labels(m), "2: claude") || m.modal.disp[0].hint != "✓" {
		t.Fatalf("the select's list: %v", m.modal)
	}

	choose(t, m, "2: claude")

	if m.tv.id != m.sessions[len(m.sessions)-1].ID || !strings.Contains(checkWidths(t, m), "2: claude ▾") {
		t.Fatalf("picked claude: showing %q", m.tv.id)
	}
}

// A tab under the mouse is marked on the rule under it, in the hover tint.
func TestPanelTabHover(t *testing.T) {
	m := panelModel(t)
	x, y := at(t, m, "Problems")
	m.Update(tea.MouseMotionMsg{X: x + 1, Y: y})

	if rule := strings.Split(m.View().Content, "\n")[y+1]; !strings.Contains(rule, fgParams(pal.sashHover)) {
		t.Fatalf("the rule under the hovered tab: %q", rule)
	}
}
