package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// toolX is the screen column of the tab id of the panel with v in front.
func toolX(t *testing.T, m *Model, v view, id string) int {
	t.Helper()

	tabs, _ := m.layTools(v)
	i := slices.IndexFunc(tabs, func(t frameTab) bool { return t.id == id })

	if i < 0 {
		t.Fatalf("no tab %q beside %s: %+v", id, viewTitles[v], tabs)
	}

	return m.viewRect(v).x - 1 + firstTab + tabs[i].x
}

// dragTo drags the tab id of m.side's panel to the cell (x, y), checking the
// frame on the way.
func dragTo(t *testing.T, m *Model, id string, x, y int) {
	t.Helper()

	x0 := toolX(t, m, m.side, id) + 1
	m.Update(tea.MouseClickMsg{X: x0, Y: tabsAt, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: x0 + 3, Y: tabsAt + 1, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
	checkWidths(t, m)
	m.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
	checkWidths(t, m)
}

// TestDragToolAcross: Changes dragged to the right has a panel of its own
// there beside Sessions on the left, each with its own rows, keyboard and
// width; dragged back there is one panel again.
func TestDragToolAcross(t *testing.T) {
	m := usageModel(t)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	m.showView(viewAgents)
	m.setWidth(sideW)

	dragTo(t, m, "git", m.w-5, 10)

	if m.side != viewGit || m.otherView() != viewAgents || m.sideOf(viewGit) != 1 || !m.focused(viewGit) || !m.shown(viewAgents) {
		t.Fatalf("Changes on the right: front %d, across %d, right %v", m.side, m.otherView(), m.st.Right)
	}

	f := m.panels()
	if f.right.x+f.right.w != m.w || f.main.x+f.main.w != f.right.x || f.side.w == 0 {
		t.Fatalf("panels %+v", f)
	}

	line := strings.Split(checkWidths(t, m), "\n")[tabsAt]
	if !strings.Contains(line[:len(line)/2], "Sessions") || !strings.Contains(line[len(line)/2:], "Changes") {
		t.Fatalf("tabs %q", line)
	}

	// A click in the left panel takes the keyboard there, one on its divider
	// leaves the right one as wide as it was.
	click(m, f.side.x+3, m.bodyTop(viewAgents)+1, tea.MouseLeft)

	if !m.shown(viewGit) || m.side != viewAgents {
		t.Fatalf("a click on the left: front %d, across %d", m.side, m.otherView())
	}

	m.Update(tea.MouseClickMsg{X: f.right.x - 1, Y: 10, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: f.right.x + 5, Y: 10, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: f.right.x + 5, Y: 10, Button: tea.MouseLeft})

	if now := m.panels(); now.right.w != f.right.w-6 || now.side != f.side {
		t.Fatalf("the right divider: %+v, was %+v", now, f)
	}

	press(m, showKeys[viewGit])

	if !m.focused(viewGit) {
		t.Fatalf("%s goes to view %d", showKeys[viewGit], m.side)
	}

	dragTo(t, m, "git", 5, 10)

	if m.otherView() != noView || len(m.st.Right) > 0 || m.panels().right.w > 0 || !m.focused(viewGit) {
		t.Fatalf("back on the left: across %d, right %v", m.otherView(), m.st.Right)
	}

	if left := strings.Join(m.docked()[0], " "); left != "agents files search git usage machines" {
		t.Fatalf("Changes let go over the list goes to %q", left)
	}
}

// TestDragToolOrder: a tab let go between two others goes there, let go where
// it was it stays, and a click on a page's opens it.
func TestDragToolOrder(t *testing.T) {
	m := usageModel(t)
	m.setWidth(70)

	order := func() string { return strings.Join(m.docked()[0], " ") }
	was := order()

	dragTo(t, m, "git", toolX(t, m, m.side, "git")+4, tabsAt)

	if order() != was {
		t.Fatalf("let go on itself: %s", order())
	}

	dragTo(t, m, "machines", toolX(t, m, m.side, "files"), tabsAt)

	if order() != "agents machines files git search usage" || m.showsPreview() {
		t.Fatalf("Machines before Files: %s, a page open %v", order(), m.showsPreview())
	}

	dragTo(t, m, "machines", m.w-3, 10)

	if len(m.st.Right) > 0 {
		t.Fatalf("a page alone on the right: %v", m.st.Right)
	}

	click(m, toolX(t, m, m.side, "machines")+1, tabsAt, tea.MouseLeft)

	if !m.showsPage(pvMachines) {
		t.Fatal("a click on Machines opens no page")
	}
}

// TestDockSurvives: what is docked where holds through a state from a daemon
// that does not know it, a module switched off and a narrow screen; ids
// nothing knows are left out.
func TestDockSurvives(t *testing.T) {
	m := testModelSized(t, 140, 30)
	m.st.Left, m.st.Right = []string{"gone", "files"}, []string{"git"}

	if d := m.docked(); !slices.Equal(d[0], []string{"files", "agents", "search", "machines"}) || !slices.Equal(d[1], []string{"git"}) {
		t.Fatalf("docked %v", d)
	}

	st := m.st
	st.Left, st.Right = nil, nil
	m.Update(stateMsg(st))

	if m.sideOf(viewGit) != 1 {
		t.Fatalf("an older daemon's state took it away: %v", m.st.Right)
	}

	m.showView(viewGit)
	m.setSettings(map[string]any{"changes": false})
	checkWidths(t, m)

	if m.panels().right.w > 0 || m.side == viewGit {
		t.Fatal("Changes switched off keeps its panel")
	}

	m.setSettings(map[string]any{"changes": true})
	checkWidths(t, m)

	if m.panels().right.w == 0 {
		t.Fatal("Changes switched on has no panel")
	}

	for w := 20; w < 150; w += 7 {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 30})

		for _, v := range []view{viewAgents, viewGit, viewFiles} {
			m.showView(v)
			checkWidths(t, m)

			if !m.focused(v) || w < narrowW != (len(m.docked()[1]) == 0) {
				t.Fatalf("width %d: view %d, docked %v", w, m.side, m.docked())
			}
		}
	}
}

// TestDockAllRight: with every view on the right the pages go with them, the
// main area starts at the left edge, and one dragged back opens a panel there.
func TestDockAllRight(t *testing.T) {
	m := testModelSized(t, 140, 30)
	m.st.Right = slices.Clone(viewKeys)
	m.showView(viewFiles)
	checkWidths(t, m)

	if f := m.panels(); f.side.w != 0 || f.main.x != 0 || f.right.x+f.right.w != m.w || !m.focused(viewFiles) {
		t.Fatalf("panels %+v", f)
	}

	dragTo(t, m, "files", 3, 12)

	if f := m.panels(); f.side.w == 0 || m.sideOf(viewFiles) != 0 || m.otherView() != viewAgents {
		t.Fatalf("Files back on the left: %+v, across %d", f, m.otherView())
	}
}

// TestVisitAcross: alt+g to Changes on the right and back leaves both panels
// as they were, and ctrl+] goes through both.
func TestVisitAcross(t *testing.T) {
	m := testModelSized(t, 140, 30)
	m.st.Right = []string{"git", "search"}
	m.showView(viewAgents)
	m.switchSession("s1")
	m.focus = onMain

	press(m, "ctrl+shift+f")
	press(m, "esc")

	if m.side != viewAgents || m.otherView() != viewGit || m.focus != onMain {
		t.Fatalf("after a visit: front %d, across %d, focus %d", m.side, m.otherView(), m.focus)
	}

	var seen []view

	for range 6 {
		press(m, "ctrl+]")

		if m.focus == onSide {
			seen = append(seen, m.side)
		}
	}

	if !slices.Equal(seen, []view{viewGit, viewAgents, viewGit, viewAgents}) {
		t.Fatalf("ctrl+] goes through %v", seen)
	}

	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))

	right := m.panels().right
	m.Update(tea.MouseMotionMsg{X: toolX(t, m, viewGit, "search") + 1, Y: tabsAt})

	if l := strings.Split(checkWidths(t, m), "\n")[0]; m.overTab != "search" || ansi.StringWidth(l) != right.x+right.w {
		t.Fatalf("the pointer on Search at the right lights %q", m.overTab)
	}
}

// TestMenuButtonOnFirstPanel: ≡ is before the tabs of the first panel on
// screen, the right one with every view docked there, and opens under itself.
func TestMenuButtonOnFirstPanel(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.st.Settings.Menu = menuButton

	has := func(v view) bool {
		return slices.ContainsFunc(m.tools(v), func(t frameTab) bool { return t.id == menuTab })
	}

	m.moveTool("git", 1, "")

	if !has(viewFiles) || has(viewGit) {
		t.Fatalf("with both panels ≡ is on the left one: left %v, right %v", has(viewFiles), has(viewGit))
	}

	for _, id := range viewKeys {
		m.moveTool(id, 1, "")
	}

	x := toolX(t, m, m.side, menuTab)
	if f := m.panels(); f.side.w != 0 || x != f.right.x+firstTab {
		t.Fatalf("≡ at %d, panels %+v", x, f)
	}

	click(m, x+1, tabsAt, tea.MouseLeft)

	if m.modal == nil {
		t.Fatal("≡ opens the menus")
	}

	if at, y, _, _, _ := m.modal.rect(m); at != x || y != tabsAt+1 {
		t.Fatalf("the menu is at %d,%d, under ≡ is %d,%d", at, y, x, tabsAt+1)
	}

	checkWidths(t, m)
}
