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

// noView is the view of a panel that is not there.
const noView view = -1

// isPage reports a tool that opens a page in the main area, not a view.
func isPage(id string) bool { return id == pvUsage || id == pvMachines }

// allTools are the ids of every tool, in the order a panel has them in before
// any was dragged.
var allTools = append(slices.Clone(viewKeys), pvUsage, pvMachines)

// docks are the ids of the tools by side, left and right, as they were
// dragged, the switched off ones too: one never dragged is on the left, last.
func (m *Model) docks() [2][]string {
	known := func(ids []string) []string {
		return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return !slices.Contains(allTools, id) })
	}

	out := [2][]string{known(m.st.Left), known(m.st.Right)}

	for _, id := range allTools {
		if !slices.Contains(out[0], id) && !slices.Contains(out[1], id) {
			out[0] = append(out[0], id)
		}
	}

	return out
}

// docked are the ids of the tabs in the left and the right panel. A side with
// no view to show has no panel, its pages are with the other's; a narrow
// screen has one panel for them all.
func (m *Model) docked() [2][]string {
	out := m.docks()

	for i := range out {
		out[i] = slices.DeleteFunc(out[i], func(id string) bool { return !m.toolOn(id) })
	}

	for i := range out {
		if views := slices.ContainsFunc(out[i], func(id string) bool { return !isPage(id) }); i == 1 && m.narrow() || !views {
			out[1-i], out[i] = append(out[1-i], out[i]...), nil
		}
	}

	return out
}

// toolOn reports the tool id switched on, with something to show.
func (m *Model) toolOn(id string) bool {
	switch id {
	case pvUsage:
		return m.hasUsage()
	case pvMachines:
		return m.pageOn(pvMachines)
	}

	return m.viewOn(view(slices.Index(viewKeys, id)))
}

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

	if m.other != noView && slices.Contains(there, viewKeys[m.other]) {
		return m.other
	}

	if i := slices.IndexFunc(there, func(id string) bool { return !isPage(id) }); i >= 0 {
		return view(slices.Index(viewKeys, there[i]))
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

// tools are the tabs of the panel with view front in front. A page opens in
// the main area, so its tab never is.
func (m *Model) tools(front view) []frameTab {
	docked := m.docked()
	ids := docked[m.sideOf(front)]
	out := make([]frameTab, 0, len(ids)+2)

	if m.st.Settings.Menu == menuButton && (m.sideOf(front) == 0 || len(docked[0]) == 0) {
		out = append(out, frameTab{id: menuTab, i: -1, name: "≡", tip: "Menu  F10"})
	}

	for _, id := range ids {
		if isPage(id) {
			name := ifElse(id == pvUsage, "Usage", "Machines")
			out = append(out, frameTab{id: id, i: -1, name: name, tip: name})

			continue
		}

		v := view(slices.Index(viewKeys, id))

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
	switch id {
	case pvUsage:
		return m.openUsage()
	case pvMachines:
		return m.openMachines("")
	case viewKeys[viewSearch]:
		return tea.Batch(m.showView(viewSearch), m.sr.focus())
	}

	return m.showView(view(slices.Index(viewKeys, id)))
}

// moreTools is the menu of the tools behind » in the panel of m.side.
func (m *Model) moreTools() tea.Cmd {
	tabs, rest := m.layTools(m.side)

	items := make([]item, 0, len(rest))

	for _, t := range rest {
		hint := ""
		if v := slices.Index(viewKeys, t.id); v >= 0 {
			hint = showKeys[v]
		}

		items = append(items, item{label: t.name, hint: hint, run: func(m *Model) tea.Cmd { return m.openTool(t.id) }})
	}

	m.modal = newMenu("", m.sideRect().x-1+firstTab+tabs[len(tabs)-1].x, tabsAt+1, items...)

	return nil
}

// pressTool is the mouse button down on the tab id of m.side's panel: a view
// shows at once, a page when the button is let go, and either can be dragged.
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

	var cmd tea.Cmd
	if !isPage(id) {
		cmd = m.openTool(id)
	}

	m.drag = &drag{kind: dragTool, tab: id, x0: mo.X, y0: mo.Y, slot: -1}

	return cmd
}

// sideNames are the sides as commands and drop labels name them.
var sideNames = [2]string{"Left", "Right"}

// moveToolItems is the menu of the tab id: to the other side, where it can go.
func (m *Model) moveToolItems(id string) []item {
	to := 1 - b2i(slices.Contains(m.docked()[1], id))
	items := []item{{label: "Hide Side Panels", hint: "^b", run: (*Model).toggleSidebar}}

	if !m.narrow() && m.takes(id, to) {
		items = slices.Insert(items, 0, item{label: "Move to the " + sideNames[to], run: func(m *Model) tea.Cmd { return m.moveTool(id, to, "") }})
	}

	return items
}

// takes reports that the tool id can go to side to: a page needs a panel
// there.
func (m *Model) takes(id string, to int) bool { return !isPage(id) || len(m.docked()[to]) > 0 }

// moveTool docks the tool id at side to, before the tool before, and has the
// daemon keep it. With before "" it goes last, a view ahead of the pages: the
// last tabs are the first to give way to ».
func (m *Model) moveTool(id string, to int, before string) tea.Cmd {
	was := m.docks()
	ids := was

	for i := range ids {
		ids[i] = slices.DeleteFunc(slices.Clone(ids[i]), func(x string) bool { return x == id })
	}

	at := slices.Index(ids[to], before)
	if at < 0 && !isPage(id) {
		at = slices.IndexFunc(ids[to], isPage)
	}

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

// dragToolTo follows a held tab and docks it where it is let go: between the
// tabs of a panel, or at the end of the other side's, whose place lights.
func (m *Model) dragToolTo(d *drag, x, y int, release bool) tea.Cmd {
	d.moved = d.moved || max(x-d.x0, d.x0-x) >= 2 || max(y-d.y0, d.y0-y) >= 2

	if !d.moved || m.narrow() {
		if !release {
			return nil
		}

		m.drag = nil
		if isPage(d.tab) && !d.moved {
			return m.openTool(d.tab)
		}

		return nil
	}

	f := m.panels()
	from := b2i(slices.Contains(m.docked()[1], d.tab))

	to := b2i(x >= m.w/2)
	if x < f.side.w {
		to = 0
	} else if f.right.w > 0 && x >= f.right.x {
		to = 1
	}

	at := ifElse(to == 1, f.right, f.side)
	over := y <= tabsAt && x >= at.x && x < at.x+at.w // on the tabs themselves
	d.side, d.slot, d.drop, d.before = to, -1, nil, ""

	switch {
	case over && (to == from || m.takes(d.tab, to)):
		d.before, d.slot = m.toolSlot(m.frontAt(x), x-at.x-firstTab)
	case to != from && m.takes(d.tab, to):
		if at.w == 0 {
			w := min(max(cmp.Or(ifElse(to == 1, m.st.WidthR, m.st.Width), sideW), minSideW)+2, m.w/2)
			at = rect{ifElse(to == 1, m.w-w, 0), w}
		}

		d.drop = &dropTarget{rc: at, h: m.panelH(), label: "Move to the " + sideNames[to]}
	}

	if !release {
		return nil
	}

	m.drag = nil

	if d.drop == nil && d.slot < 0 || d.before == d.tab {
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
