package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/proto"
)

// TestViewToTab: each view but Sessions let go over the main area is a tab
// there with its rows, the panel shows what it had in front, a click on its
// tool finds it, and esc puts it back into the panel.
func TestViewToTab(t *testing.T) {
	for v, shows := range map[view]string{viewFiles: "README.md", viewGit: "No git repository", viewSearch: "Search", viewUsage: ".claude-work", viewMachines: "Disk"} {
		t.Run(viewTitles[v], func(t *testing.T) {
			m := usageModel(t)
			m.setWidth(70) // every tab has room
			m.showView(viewAgents)

			dragTo(t, m, viewKeys[v], m.w-20, 10)

			main := m.viewRect(v)
			if !m.showsPage(viewKeys[v]) || !m.focused(v) || !m.shown(v) || m.side != viewAgents || main.x != m.mainX() {
				t.Fatalf("out: on %q, focus %d, the panel on %d, at %+v", m.pv.kind, m.focus, m.side, main)
			}

			if out := checkWidths(t, m); !strings.Contains(out, shows) {
				t.Fatalf("no %q in:\n%s", shows, out)
			}

			m.showView(viewAgents)
			click(m, toolX(t, m, viewAgents, viewKeys[v])+1, tabsAt, tea.MouseLeft)

			if !m.focused(v) || m.focus != onMain || m.side != viewAgents || len(m.editors) != 1 {
				t.Fatalf("a click on its tool: focus %d, the panel on %d, %d tabs", m.focus, m.side, len(m.editors))
			}

			press(m, "esc", "esc") // out of Search's query first

			if m.tabPane(v) != nil || len(m.editors) > 0 {
				t.Fatalf("esc leaves %d tabs", len(m.editors))
			}

			m.viewToTab(v, m.cur, sideInto)
			m.sr.blur()
			press(m, "ctrl+w")

			if m.tabPane(v) != nil {
				t.Fatal("ctrl+w leaves the tab")
			}

			m.openTool(viewKeys[v])

			if m.side != v || m.focus != onSide {
				t.Fatalf("back in the panel: view %d, focus %d", m.side, m.focus)
			}

			checkWidths(t, m)
		})
	}
}

// TestSessionsStaysInPanel: Sessions let go over the main area docks at the
// side it is over, never in a tab.
func TestSessionsStaysInPanel(t *testing.T) {
	m := testModelSized(t, 160, 30)
	m.showView(viewAgents)
	dragTo(t, m, "agents", m.w-30, 10)

	if len(m.editors) > 0 || m.sideOf(viewAgents) != 1 {
		t.Fatalf("%d tabs, Sessions at side %d", len(m.editors), m.sideOf(viewAgents))
	}

	if items := m.moveToolItems("agents"); slices.ContainsFunc(items, func(it item) bool { return it.label == "Open as a Tab" }) {
		t.Fatal("its menu opens a tab")
	}
}

// TestViewTabBack: a view's tab dragged onto a panel goes back into it, and
// with every view of a side out that side has no panel.
func TestViewTabBack(t *testing.T) {
	m := testModelSized(t, 160, 30)
	m.st.Right = []string{"search"}
	m.showView(viewSearch)

	if m.panels().right.w == 0 {
		t.Fatal("no panel on the right")
	}

	dragTo(t, m, "search", m.w/2, 10)

	if m.panels().right.w > 0 || !m.showsPage("search") {
		t.Fatalf("out: right %+v, on %q", m.panels().right, m.pv.kind)
	}

	b := m.boxOf(m.cur)
	x := m.stripX() + m.layTabs()[0].x + 1
	m.Update(tea.MouseClickMsg{X: x, Y: b.y + tabsAt, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: x - 6, Y: b.y + 5, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: 5, Y: 10, Button: tea.MouseLeft})
	checkWidths(t, m)
	m.Update(tea.MouseReleaseMsg{X: 5, Y: 10, Button: tea.MouseLeft})
	checkWidths(t, m)

	if m.tabPane(viewSearch) != nil || m.side != viewSearch || m.sideOf(viewSearch) != 0 || m.focus != onSide {
		t.Fatalf("let go on the left panel: view %d at side %d, focus %d, %d tabs", m.side, m.sideOf(viewSearch), m.focus, len(m.editors))
	}
}

// TestToolOutBack: the panel's tab of a view that is out, let go over the
// panel, brings it back.
func TestToolOutBack(t *testing.T) {
	m := testModelSized(t, 160, 30)
	m.setWidth(70)
	m.viewToTab(viewSearch, m.cur, sideInto)
	dragTo(t, m, "search", 6, 12)

	if m.tabPane(viewSearch) != nil || !m.focused(viewSearch) || m.focus != onSide {
		t.Fatalf("view %d, focus %d, %d tabs", m.side, m.focus, len(m.editors))
	}
}

// TestUsageGoneFromPanel: with its last account gone Usage has no tab, so its
// panel shows the first view it has.
func TestUsageGoneFromPanel(t *testing.T) {
	m := usageModel(t)
	m.showView(viewUsage)
	m.usage.Accounts = nil
	m.Update(tea.FocusMsg{})

	if m.side != viewAgents {
		t.Fatalf("the panel shows view %d", m.side)
	}

	checkWidths(t, m)
}

// TestViewTabOpensBeside: a file opened from Files in a tab goes to a group
// beside it, the next one to the same group, the list and its keyboard staying;
// ⏎ takes the keyboard along.
func TestViewTabOpensBeside(t *testing.T) {
	m := testModelSized(t, 200, 40)
	mustWrite(t, filepath.Join(m.ws, "main.go"), "package main\n")
	m.ex.setRoot(m, m.ws)
	m.viewToTab(viewFiles, m.cur, sideInto)

	list := m.cur
	row := func(name string) int {
		return slices.IndexFunc(m.ex.nodes, func(n exNode) bool { return filepath.Base(n.path) == name })
	}

	m.ex.l.sel = row("README.md")
	press(m, "space")

	leaves := m.grid.leaves()
	if len(leaves) != 2 || m.cur != list || !m.focused(viewFiles) || !m.shown(viewFiles) {
		t.Fatalf("space: %d groups, focus %d on %q", len(leaves), m.focus, m.pv.kind)
	}

	m.ex.l.sel = row("main.go")
	press(m, "enter")
	checkWidths(t, m)

	if len(m.grid.leaves()) != 2 || m.cur == list || m.focus != onMain || filepath.Base(m.pv.path) != "main.go" || !m.shown(viewFiles) {
		t.Fatalf("⏎: %d groups, focus %d on %q %q", len(m.grid.leaves()), m.focus, m.pv.kind, m.pv.path)
	}
}

// TestViewTabKeys: the filter, Search's query and the message of a commit take
// the keys in a tab as in the panel, a paste too.
func TestViewTabKeys(t *testing.T) {
	m := testModelSized(t, 160, 30)
	m.viewToTab(viewFiles, m.cur, sideInto)
	press(m, "/", "r", "e")

	if !m.typing() || m.filters[viewFiles].input.Value() != "re" {
		t.Fatalf("the filter has %q, typing %v", m.filters[viewFiles].input.Value(), m.typing())
	}

	checkWidths(t, m)
	press(m, "esc")

	if m.filters[viewFiles].on || !m.showsPage("files") {
		t.Fatal("esc in the filter does not just clear it")
	}

	m.viewToTab(viewSearch, m.cur, sideInto)
	m.sr.focus()
	m.Update(tea.PasteMsg{Content: "needle"})

	if m.sr.query.Value() != "needle" {
		t.Fatalf("pasted into the query: %q", m.sr.query.Value())
	}
}

// TestViewTabRestored: a view's tab is saved with its group and comes back
// with it, one switched off since does not.
func TestViewTabRestored(t *testing.T) {
	m := usageModel(t)
	m.viewToTab(viewUsage, m.cur, sideInto)

	spec := m.groupSpec()
	if len(spec.Open) != 1 || spec.Open[0] != (proto.Editor{Kind: "usage"}) {
		t.Fatalf("saved %+v", spec.Open)
	}

	for _, on := range []bool{true, false} {
		m.editors, m.edIdx = nil, -1
		m.pv.close(m)
		m.st.Settings.Usage = on
		m.restoreGroup(spec)

		if m.showsPage("usage") != on {
			t.Fatalf("switched on %v: restored %q", on, m.pv.kind)
		}
	}
}

// TestNarrowMachines: the table keeps to the panel's least width.
func TestNarrowMachines(t *testing.T) {
	m := machinesModel(t)

	for _, w := range []int{shutSideW, sideW, 52} {
		for _, r := range m.mp.rows(m, w) {
			if n := segsWidth(r.left) + segsWidth(r.right); n > w {
				t.Fatalf("a row of %d cells in %d: %q", n, w, segsText(r.left))
			}
		}
	}
}
