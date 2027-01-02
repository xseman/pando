package ui

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// Where the menus are, the menu setting; else they are off.
const (
	menuRow    = "row"
	menuButton = "button"
)

// minBarRows is the least height of a terminal that keeps the menu row: in a
// smaller one the row goes to the panels.
const minBarRows = 14

// barMenu is a menu of the row on top, what it lists built as it opens. Its
// commands are the palette's, one list for both.
type barMenu struct {
	title string
	items func(m *Model) []item
}

// barMenus are the menus of the row on top, a switched off module's left out.
func (m *Model) barMenus() []barMenu {
	menus := []barMenu{{"Session", (*Model).barSession}, {"File", (*Model).barFile}, {"Edit", (*Model).barEdit}, {"Go", (*Model).barGo}}
	if m.viewOn(viewGit) {
		menus = append(menus, barMenu{"Git", func(m *Model) []item { return m.scm.menuItems() }})
	}

	return append(menus, barMenu{"View", (*Model).barView})
}

// fitBar gives the menu row its line of the terminal, or takes it back: the
// rest of the screen counts its rows from under it, as if the terminal were
// that much lower.
func (m *Model) fitBar() {
	full := m.h + m.barH
	m.barH = b2i(m.st.Settings.Menu == menuRow && full >= minBarRows)
	m.h = full - m.barH
}

// underBar is a mouse message in the rows under the menu row, which is row -1
// there. What is dragged stays off it.
func (m *Model) underBar(msg tea.MouseMsg) tea.MouseMsg {
	if m.barH == 0 {
		return msg
	}

	mo := msg.Mouse()

	mo.Y -= m.barH
	if m.drag != nil {
		mo.Y = max(mo.Y, 0)
	}

	switch msg.(type) {
	case tea.MouseClickMsg:
		return tea.MouseClickMsg(mo)
	case tea.MouseReleaseMsg:
		return tea.MouseReleaseMsg(mo)
	case tea.MouseWheelMsg:
		return tea.MouseWheelMsg(mo)
	}

	return tea.MouseMotionMsg(mo)
}

// barAt is the menu whose title is at column x of the menu row, -1 for none.
func (m *Model) barAt(x int) int {
	at := 1

	for i, b := range m.barMenus() {
		w := len(b.title) + 2
		if x >= at && x < at+w {
			return i
		}

		at += w + 1
	}

	return -1
}

// openedBar is the menu of the row on top that is open, itself or under the
// one opened from it; -1 for none.
func (m *Model) openedBar() int {
	for md := m.modal; md != nil; md = md.under {
		if md.bar > 0 {
			return md.bar - 1
		}
	}

	return -1
}

// menuMouse is the mouse on the menu row: a click opens the menu under it or
// shuts the open one, and with one open the pointer goes from menu to menu.
func (m *Model) menuMouse(msg tea.MouseMsg) tea.Cmd {
	i := m.barAt(msg.Mouse().X)
	open := m.modal != nil
	bar := m.openedBar()

	switch msg.(type) {
	case tea.MouseMotionMsg:
		if open && i >= 0 && i != bar {
			m.openBar(i)
		}

	case tea.MouseClickMsg:
		if open && (i < 0 || i == bar) {
			m.modal = nil
		} else if i >= 0 {
			m.stopEditing()
			m.openBar(i)
		}
	}

	return nil
}

// openMenus opens the menus where they are: the first of the row on top, else
// the one that lists them all, under ≡ or in the corner with none.
func (m *Model) openMenus() tea.Cmd {
	if m.barH > 0 {
		m.openBar(0)
		return nil
	}

	var menus []item

	for _, b := range m.barMenus() {
		menus = append(menus, submenu(b.title, "", func(m *Model) *modal { return newMenu("", 0, 0, b.items(m)...) }))
	}

	all := newMenu("", 0, 0, menuGroups(menus, named(m.viewItems(), "Open Settings", "Keyboard shortcuts"), named(m.viewItems(), "Quit"))...)

	if f := m.panels(); m.st.Settings.Menu == menuButton && f.side.w+f.right.w > 0 {
		all.x, all.y = ifElse(f.side.w > 0, f.side, f.right).x+1, tabsAt+1
	}

	m.modal = all

	return nil
}

// submenu is a menu's row that opens the menu sub makes beside it: under the
// pointer, on → and when chosen.
func submenu(label, hint string, sub func(m *Model) *modal) item {
	return item{label: label, hint: strings.TrimSpace(hint + " ›"), sub: sub, opens: true, run: func(*Model) tea.Cmd { return nil }}
}

// listed is a submenu of items.
func listed(label string, items []item) item {
	return submenu(label, "", func(*Model) *modal { return newMenu("", 0, 0, items...) })
}

// beside turns the command label of items, if it is there, into a row with the
// menu sub makes. The palette lists commands flat, by the labels they are
// bound to keys with, so only a menu does this to them.
func beside(items []item, label string, sub func(m *Model) *modal) {
	if i := slices.IndexFunc(items, func(it item) bool { return it.label == label }); i >= 0 {
		items[i] = submenu(strings.TrimSuffix(label, "…"), items[i].hint, sub)
	}
}

// openBeside opens the menu of row i beside md, its first row level with that
// one; none when what it is about is gone. It goes to the right, or to the left
// without room there, and on to the left of a menu that did, so it does not
// cover the ones before it. With no room at either side it goes a row lower,
// over md: the row under the pointer stays in sight, so a click still runs that
// one.
func (md *modal) openBeside(m *Model, i int) {
	md.focus(i)

	sub := md.row(i).sub(m)
	if sub == nil {
		return
	}

	x, y, w, _, _ := md.rect(m)
	sub.under, sub.first = md, cmp.Or(md.first, md)
	sub.x, sub.y = x+w, y+i-md.l.top

	_, _, sw, _, _ := sub.rect(m)
	fits := x+w+sw <= m.w
	wentLeft := md.under != nil && md.x < md.under.x

	switch {
	case x >= sw && (wentLeft || !fits):
		sub.x = x - sw
	case !fits:
		sub.y += 2
	}

	m.modal = sub
}

// overUnder is the mouse off md, a menu another one opened: over another row
// of one under it that menu is in front again, a click runs its row, and one
// outside them all shuts them.
func (md *modal) overUnder(m *Model, msg tea.MouseMsg) tea.Cmd {
	mo, u := msg.Mouse(), md.under
	x, y, w, h, rows := u.rect(m)
	_, click := msg.(tea.MouseClickMsg)
	outside := mo.X < x || mo.X >= x+w || mo.Y < y || mo.Y >= y+h

	switch i := u.rowAt(mo.Y-y-u.head(), rows); {
	case outside && u.under != nil:
		return u.overUnder(m, msg)
	case outside:
		if click {
			m.modal = nil
		}

	case i >= 0 && (click || i != u.l.sel) && u.row(i).run != nil:
		m.modal = u
		return u.mouse(m, msg)
	}

	return nil
}

// openBar opens menu i of the row on top under its title.
func (m *Model) openBar(i int) {
	menus, x := m.barMenus(), 1
	i = (i + len(menus)) % len(menus)

	for _, b := range menus[:i] {
		x += len(b.title) + 3
	}

	md := newMenu("", x, 0, menus[i].items(m)...)
	md.bar = i + 1

	if old := m.modal; old != nil && m.openedBar() >= 0 { // on along the row
		md.first = cmp.Or(old.first, old)
	}

	m.modal = md
}

// barRow draws the menu row, the open menu's title lit.
func (m *Model) barRow() string {
	segs := []seg{sg(" ", plain)}
	over, open := -1, m.openedBar()

	if m.modal == nil && m.mouseY < 0 {
		over = m.barAt(m.mouseX)
	}

	for i, b := range m.barMenus() {
		title := " " + b.title + " "

		switch {
		case i == open:
			segs = append(segs, sgOwn(title, bold.Background(pal.selBg)))
		case m.modal != nil && m.modal.dims():
			segs = append(segs, sg(title, dim))
		case i == over:
			segs = append(segs, sgOwn(title, plain.Background(pal.keycapBg)))
		default:
			segs = append(segs, sg(title, plain))
		}

		segs = append(segs, sg(" ", plain))
	}

	return row(m.w, 0, segs)
}

// named are the items named, in that order. One the moment does not offer
// stays in its place greyed out, so a menu always reads the same.
func named(from []item, labels ...string) []item {
	out := make([]item, len(labels))
	for i, l := range labels {
		out[i] = item{label: l}
		if j := slices.IndexFunc(from, func(it item) bool { return it.label == l }); j >= 0 {
			out[i] = from[j]
		}
	}

	return out
}

// editorItems are the commands of the editor on screen, with those of its tab.
func (m *Model) editorItems() []item {
	items := m.viewItems()
	if m.showsPreview() {
		items = slices.Concat(items, m.pv.items(m), m.pv.keyItems(m))
	}

	return items
}

// barSession ends with Quit in the row on top; ≡ has it last in its own menu.
func (m *Model) barSession() []item {
	last := m.updateItems()
	if m.barH > 0 {
		last = slices.Concat(last, named(m.viewItems(), "Quit"))
	}

	return menuGroups(m.ag.menuItems(m), last)
}

func (m *Model) barFile() []item {
	all := m.editorItems()

	return menuGroups(
		named(all, "New untitled file", "Quick open…", "Reopen closed file"),
		named(all, "Save file", "Save as…"),
		named(m.pathItems(), "Copy path", "Copy relative path", "Reveal in Files"),
		named(all, "Edit in $EDITOR", "Show file history"),
		named(all, "Close editor", "Close other editors", "Close all editors"))
}

func (m *Model) barEdit() []item {
	all := m.editorItems()

	return menuGroups(
		named(all, "Undo", "Redo"),
		named(all, "Cut", "Copy", "Paste", "Select all"),
		named(all, "Find", "Replace", "Show Search"),
		named(all, "Toggle line comment", "Format document", "Rename symbol…", "Quick fix…"),
		named(all, "Duplicate line", "Delete line", "Move line up", "Move line down"))
}

func (m *Model) barGo() []item {
	all := slices.Concat(m.editorItems(), m.ag.items(m))

	return menuGroups(
		named(all, "Go to session…", "Go to next waiting"),
		named(all, "Go back", "Go forward", "Next editor", "Previous editor"),
		named(all, "Go to symbol…", "Go to definition", "Find references", "Go to line…"),
		named(all, "Go to next problem", "Go to previous problem", "Show Problems"))
}

// barView is what is on screen, a ✓ before each that shows.
func (m *Model) barView() []item {
	var tools []item

	for _, id := range slices.Concat(m.docks()[0], m.docks()[1]) {
		if !m.toolOn(id) {
			continue
		}

		v := viewOf(id)
		tools = append(tools, item{
			label: checked(m.shown(v), viewTitles[v]), hint: showKeys[v],
			run: func(m *Model) tea.Cmd { return m.openTool(id) },
		})
	}

	set := func(on bool, label, hint, key string, to any) item {
		return item{label: checked(on, label), hint: hint, run: func(m *Model) tea.Cmd { return m.setSettings(map[string]any{key: to}) }}
	}
	st := &m.st.Settings
	split := st.DiffView == "split"
	row, button := st.Menu == menuRow, st.Menu == menuButton

	rest := named(m.viewItems(), "Split editor right", "Split editor down", "Toggle maximized editor group", "Open Settings", "Keyboard shortcuts")
	for i := range rest {
		rest[i].label = checked(false, rest[i].label)
	}

	return menuGroups(tools,
		[]item{
			{label: checked(m.sidesShown(), "Side panels"), hint: "^b", run: (*Model).toggleSidebar},
			{label: checked(m.termOpen(), "Terminal"), hint: "^`", run: (*Model).toggleTerminal},
		},
		rest[:3],
		[]item{
			set(st.Wrap, "Word wrap", "alt+z", "word_wrap", !st.Wrap),
			set(split, "Diff side by side", "", "diff_view", ifElse(split, "inline", "split")),
			set(button, "Menu button", "", "menu", ifElse(button, "off", menuButton)),
			set(row, "Menu row", "", "menu", ifElse(row, "off", menuRow)),
		},
		rest[3:])
}
