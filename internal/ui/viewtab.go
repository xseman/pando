package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// viewTab is the page of a view dragged out of its panel: a tab in an editor
// group that shows what the panel did. A view is in one place at a time, and
// what it knows is the model's wherever it is. Sessions never leaves the
// panel, so there always is one.
type viewTab struct{ v view }

// viewOf is the view with key id, a tab's kind or a tool's id, noView for
// none.
func viewOf(id string) view { return view(slices.Index(viewKeys, id)) }

// viewTabOf is the tab of view v.
func viewTabOf(v view) preview { return preview{kind: viewKeys[v], name: viewTitles[v]} }

// viewTabID is the id of view v's tab.
func viewTabID(v view) string {
	p := viewTabOf(v)

	return p.id()
}

// tabPane is the group view v is a tab in, nil while it is in a panel.
func (m *Model) tabPane(v view) *pane {
	if v <= viewAgents {
		return nil
	}

	return m.paneOf(m.grid, viewKeys[v])
}

// paneOf is the group under p with a tab of kind.
func (m *Model) paneOf(p *pane, kind string) *pane {
	if p.g == nil {
		if a := m.paneOf(p.a, kind); a != nil {
			return a
		}

		return m.paneOf(p.b, kind)
	}

	editors := p.g.editors
	if p == m.cur {
		editors = m.editors
	}

	for i := range editors { // not by value: a preview is 17 KB
		if editors[i].kind == kind {
			return p
		}
	}

	return nil
}

// viewToTab puts view v in a tab of group dst, or of a new group on side of
// it, with the keyboard in it.
func (m *Model) viewToTab(v view, dst *pane, side int) tea.Cmd {
	m.visit = nil

	if p := m.tabPane(v); p != nil {
		return tea.Batch(m.focusGroup(p), m.moveTabTo(viewTabID(v), dst, side))
	}

	if side != sideInto {
		if dst = m.trySplit(dst, side); dst == nil {
			return flash("no room for another group", true)
		}
	}

	cmds := []tea.Cmd{m.focusGroup(dst), m.setPreview(viewTabOf(v))}
	m.settle()

	return tea.Batch(append(cmds, m.fetchScreen(), m.saveEditors())...)
}

// viewToPanel puts view v's tab back into the panel at side to, in front and
// with the keyboard.
func (m *Model) viewToPanel(v view, to int) tea.Cmd {
	cmds := []tea.Cmd{m.dropEditor(m.tabNow(-1, viewTabID(v)))}
	if m.sideOf(v) != to {
		cmds = append(cmds, m.moveTool(viewKeys[v], to, ""))
	}

	return tea.Batch(append(cmds, m.showView(v))...)
}

// listTab reports a list in front of the active group whose rows open files:
// Files, Changes or Search.
func (m *Model) listTab() bool {
	v := viewOf(m.pv.kind)

	return m.showsPreview() && (v == viewFiles || v == viewGit || v == viewSearch)
}

// besideList is the group for tab id opened over a list (listTab), which
// stays in sight: the one that has it, else one next to it, the right one
// first, else a new one there. Nil opens it in the active group: no list there,
// its tab already is, or no room.
func (m *Model) besideList(id string) *pane {
	if !m.listTab() || m.restoring || m.maxed || m.tabNow(-1, id) >= 0 {
		return nil
	}

	if p := m.holder(id); p != nil {
		return p
	}

	for _, side := range []int{sideRight, sideLeft, sideDown, sideUp} {
		if p := m.neighbour(side); p != nil {
			return p
		}
	}

	return m.trySplit(m.cur, sideRight)
}

// openedBeside is the group besideList opened the last tab in, nil when it
// opened in the active one.
func (m *Model) openedBeside() *pane {
	if !m.listTab() || m.navAt < 0 || m.navAt >= len(m.nav) {
		return nil
	}

	return m.holder(m.nav[m.navAt].id())
}

func (t viewTab) body(m *Model, w, _ int) []string { return m.viewLines(t.v, w) }

func (t viewTab) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	if cmd, taken := m.boxKey(t.v, k); taken {
		return cmd
	}

	switch k.String() {
	case "esc":
		return m.leaveView(t.v)
	case "q":
		return m.back()
	}

	return m.viewKey(t.v, k)
}

func (t viewTab) mouse(m *Model, msg tea.MouseMsg, _, _ int) tea.Cmd { return m.bodyMouse(t.v, msg) }

func (t viewTab) title(m *Model) string {
	if t.v == viewUsage {
		return m.us.title(m)
	}

	return ""
}

func (t viewTab) hints(m *Model) string { return m.viewHints(t.v) }
