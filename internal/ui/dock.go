package ui

import (
	"cmp"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
)

// moreTab is the id of », the tab of the tools a panel has no room for.
const moreTab = "more"

// menuTab is the id of ≡, the button before the first panel's tabs that opens
// the menus.
const menuTab = "menu"

// dockEdge are the cells at the edge of a screen without a panel there that a
// tool let go on opens one: the rest of the main area takes it as a tab.
const dockEdge = 8

// docks are the ids of the views by side, left and right, as they were
// dragged, the switched off ones too: one never dragged is on the left, last.
func (m *Model) docks() [2][]string {
	known := func(ids []string) []string {
		return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return viewOf(id) == noView })
	}

	out := [2][]string{known(m.st.Left), known(m.st.Right)}

	for _, id := range viewKeys {
		if !slices.Contains(out[0], id) && !slices.Contains(out[1], id) {
			out[0] = append(out[0], id)
		}
	}

	return out
}

// docked are the ids of the tabs in the left and the right panel. A side whose
// every view is out in a tab has no panel, its tabs are with the other's; a
// narrow screen has one panel for them all.
func (m *Model) docked() [2][]string {
	out := m.docks()

	for i := range out {
		out[i] = slices.DeleteFunc(out[i], func(id string) bool { return !m.toolOn(id) })
	}

	for i := range out {
		if i == 1 && m.narrow() || !slices.ContainsFunc(out[i], m.inPanel) {
			out[1-i], out[i] = append(out[1-i], out[i]...), nil
		}
	}

	return out
}

// toolOn reports the tool id switched on, with something to show.
func (m *Model) toolOn(id string) bool {
	v := viewOf(id)

	return m.viewOn(v) && (v != viewUsage || m.hasUsage())
}

// inPanel reports the view id in its panel, not out in a tab.
func (m *Model) inPanel(id string) bool { return m.tabPane(viewOf(id)) == nil }

// sideOf is the side view v is docked at, 0 for the left and 1 for the right.
func (m *Model) sideOf(v view) int {
	if len(m.st.Right) == 0 || v == noView {
		return 0
	}

	return b2i(slices.Contains(m.docked()[1], viewKeys[v]))
}

// otherView is the view in front of the panel across from m.side's, noView
// where that side has none: the one last in front there, else its first.
func (m *Model) otherView() view {
	if len(m.st.Right) == 0 {
		return noView
	}

	ids := m.docked()
	there := ids[1-b2i(slices.Contains(ids[1], viewKeys[m.side]))]

	if m.other != noView && slices.Contains(there, viewKeys[m.other]) && m.tabPane(m.other) == nil {
		return m.other
	}

	if i := slices.IndexFunc(there, m.inPanel); i >= 0 {
		return viewOf(there[i])
	}

	return noView
}

// frontAt is the view in front of the panel at screen column x, or nearest it.
func (m *Model) frontAt(x int) view {
	r := m.panels().right
	if other := m.otherView(); other != noView && b2i(r.w > 0 && x >= r.x) != m.sideOf(m.side) {
		return other
	}

	return m.side
}

// front puts view v in front of its panel and makes that the one the
// keyboard is in while the focus is onSide.
func (m *Model) front(v view) {
	if m.sideOf(v) != m.sideOf(m.side) {
		m.other = m.side
	}

	m.side = v
}

// settle gives the front of the panel that had a view now out in a tab, or
// with nothing to show any more, to the first one left there.
func (m *Model) settle() {
	if m.toolOn(viewKeys[m.side]) && m.tabPane(m.side) == nil {
		return
	}

	there := m.docked()[m.sideOf(m.side)]
	m.side = viewAgents

	if i := slices.IndexFunc(there, m.inPanel); i >= 0 {
		m.side = viewOf(there[i])
	}
}

// tools are the tabs of the panel with view front in front.
func (m *Model) tools(front view) []frameTab {
	docked := m.docked()
	ids := docked[m.sideOf(front)]
	out := make([]frameTab, 0, len(ids)+2)

	if m.st.Settings.Menu == menuButton && (m.sideOf(front) == 0 || len(docked[0]) == 0) {
		out = append(out, frameTab{id: menuTab, i: -1, name: "≡", tip: "Menu  F10"})
	}

	for _, id := range ids {
		v := viewOf(id)

		t := frameTab{id: id, i: -1, name: viewTitles[v], active: v == front, tip: viewTip(v)}
		if n := m.scm.count(); v == viewGit && n > 0 {
			t.name += " " + strconv.Itoa(n)
		}

		out = append(out, t)
	}

	return out
}

// layTools places the tabs of the panel with view front in front, and is the
// ones left for the menu of »: those at the end give way first, the one in
// front never.
func (m *Model) layTools(front view) (tabs, rest []frameTab) {
	tabs = m.tools(front)
	w, total := tabRoom(m.viewRect(front).w+2), -tabGap

	for i := range tabs {
		total += tabs[i].width() + tabGap
	}

	if total <= w {
		return layTabsOut(tabs, w), nil
	}

	more := frameTab{id: moreTab, i: -1, name: "»", tip: "More"}
	total += more.width() + tabGap

	for i := len(tabs) - 1; i >= 0 && total > w; i-- {
		if t := tabs[i]; !t.active && t.id != menuTab {
			total -= t.width() + tabGap
			rest = slices.Insert(rest, 0, t)
			tabs = slices.Delete(tabs, i, i+1)
		}
	}

	return layTabsOut(append(tabs, more), w), rest
}

// openTool is a click on the tab id of a panel, or on its row in the menu.
func (m *Model) openTool(id string) tea.Cmd {
	cmd := m.showView(viewOf(id))
	if id == viewKeys[viewSearch] {
		return tea.Batch(cmd, m.sr.focus())
	}

	return cmd
}

// moreTools is the menu of the tools behind » in the panel of m.side.
func (m *Model) moreTools() tea.Cmd {
	tabs, rest := m.layTools(m.side)

	items := make([]item, 0, len(rest))

	for _, t := range rest {
		items = append(items, item{label: t.name, hint: showKeys[viewOf(t.id)], run: func(m *Model) tea.Cmd { return m.openTool(t.id) }})
	}

	m.modal = newMenu("", m.sideRect().x-1+firstTab+tabs[len(tabs)-1].x, tabsAt+1, items...)

	return nil
}

// pressTool is the mouse button down on the tab id of m.side's panel: its view
// shows at once, and can be dragged.
func (m *Model) pressTool(id string, mo tea.Mouse) tea.Cmd {
	switch {
	case id == moreTab:
		return m.moreTools()
	case id == menuTab:
		return m.openMenus()
	case mo.Button == tea.MouseRight:
		return m.menuOf(m.moveToolItems(id), mo.X, mo.Y)
	case mo.Button != tea.MouseLeft:
		return nil
	}

	m.drag = &drag{kind: dragTool, tab: id, front: m.side, x0: mo.X, y0: mo.Y, slot: -1}

	return m.openTool(id)
}

// sideNames are the sides as commands and drop labels name them.
var sideNames = [2]string{"Left", "Right"}

// moveToolItems is the menu of the tab id: out into the main area, and to the
// other side.
func (m *Model) moveToolItems(id string) []item {
	to := 1 - b2i(slices.Contains(m.docked()[1], id))
	items := []item{{label: "Hide Side Panels", hint: "^b", run: (*Model).toggleSidebar}}

	if !m.narrow() {
		items = slices.Insert(items, 0, item{label: "Move to the " + sideNames[to], run: func(m *Model) tea.Cmd { return m.moveTool(id, to, "") }})
	}

	if v := viewOf(id); v != viewAgents && m.inPanel(id) {
		items = slices.Insert(items, 0, item{label: "Open as a Tab", run: func(m *Model) tea.Cmd { return m.viewToTab(v, m.cur, sideInto) }})
	}

	return items
}

// moveTool docks the tool id at side to, before the tool before, "" for last,
// and has the daemon keep it.
func (m *Model) moveTool(id string, to int, before string) tea.Cmd {
	was := m.docks()
	ids := was

	for i := range ids {
		ids[i] = slices.DeleteFunc(slices.Clone(ids[i]), func(x string) bool { return x == id })
	}

	at := slices.Index(ids[to], before)
	if at < 0 {
		at = len(ids[to])
	}

	ids[to] = slices.Insert(ids[to], at, id)
	if slices.Equal(ids[0], was[0]) && slices.Equal(ids[1], was[1]) {
		return nil
	}

	m.st.Left, m.st.Right, m.visit = ids[0], ids[1], nil

	return tea.Batch(do("state.set", map[string]any{"panel_left": ids[0], "panel_right": ids[1]}), m.fetchScreen())
}

// dockAt is the side a tool held at screen column x docks at, false over the
// main area. Sessions never leaves the panels, so there it takes the half the
// pointer is in.
func (m *Model) dockAt(v view, x int) (side int, ok bool) {
	f := m.panels()

	switch {
	case x < ifElse(f.side.w > 0, f.side.w, dockEdge):
		return 0, true
	case x >= ifElse(f.right.w > 0, f.right.x, m.w-dockEdge):
		return 1, true
	}

	return b2i(x >= m.w/2), v == viewAgents
}

// dockRoom is the columns of the panel at side to, or those it would open in.
func (m *Model) dockRoom(to int) rect {
	f := m.panels()

	if at := ifElse(to == 1, f.right, f.side); at.w > 0 {
		return at
	}

	w := min(max(cmp.Or(ifElse(to == 1, m.st.WidthR, m.st.Width), sideW), minSideW)+2, m.w/2)

	return rect{ifElse(to == 1, m.w-w, 0), w}
}

// dragToolTo follows a held tab, whose place lights, and puts it where it is
// let go: between the tabs of a panel, at the end of the other side's, or in
// the main area as a tab.
func (m *Model) dragToolTo(d *drag, x, y int, release bool) tea.Cmd {
	d.moved = d.moved || max(x-d.x0, d.x0-x) >= 2 || max(y-d.y0, d.y0-y) >= 2

	if !d.moved || m.narrow() {
		if release {
			m.drag = nil
		}

		return nil
	}

	v := viewOf(d.tab)
	from := b2i(slices.Contains(m.docked()[1], d.tab))
	to, docks := m.dockAt(v, x)
	at := m.dockRoom(to)
	d.side, d.slot, d.drop, d.dst, d.before = to, -1, nil, nil, ""

	switch {
	case !docks:
		var t dropTarget
		if d.dst, d.side, t = m.gridDrop(x, y, viewTabID(v)); d.dst != nil {
			d.drop = &t
		}

	case y <= tabsAt && len(m.docked()[to]) > 0: // on the tabs themselves
		d.before, d.slot = m.toolSlot(m.frontAt(x), x-at.x-firstTab)
	case to != from, m.tabPane(v) != nil:
		d.drop = &dropTarget{rc: at, h: m.panelH(), label: "Move to the " + sideNames[to]}
	}

	if !release {
		return nil
	}

	m.drag = nil

	switch {
	case d.dst != nil:
		if m.side == v { // the press put it in front
			m.side = d.front
		}

		return m.viewToTab(v, d.dst, d.side)

	case m.tabPane(v) == m.cur && d.slot < 0: // out already, its group active since the press
		return m.viewToPanel(v, to)
	case d.drop == nil && d.slot < 0 || d.before == d.tab:
		return nil
	}

	return m.moveTool(d.tab, to, d.before)
}

// toolSlot is the tool a tab let go at column x of the panel with view front
// in front goes before, "" for the end, and the column its mark is in.
func (m *Model) toolSlot(front view, x int) (before string, mark int) {
	tabs, rest := m.layTools(front)

	for _, t := range tabs {
		if t.id != menuTab && x < t.x+t.w/2 || t.id == moreTab {
			if t.id == moreTab {
				return rest[0].id, max(t.x-tabGap, 0)
			}

			return t.id, max(t.x-tabGap, 0)
		}

		mark = t.x + t.w
	}

	return "", mark
}
