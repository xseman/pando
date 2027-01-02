package ui

import (
	"cmp"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/proto"
)

// The tab strips a tab moves along, by a drag or by Move tab left / right, as
// herdr's tabs do.
const (
	stripEditor = iota + 1 // the files and sessions over the main area
	stripTerm              // the Terminal's shells
)

// The arrows at the ends of a strip with more tabs than room: their ids, the
// one of a ▶ with nothing more its way, which is blank, so that one click too
// many does not land on the last tab's ✕, and their width.
const (
	prevTabs = "prev"
	nextTabs = "next"
	idleTabs = "idle"
	arrowW   = 3
)

// tabScroll is which tabs a strip with more of them than room shows.
type tabScroll struct {
	from  int    // the first one shown
	front string // the tab in front as last laid out
	loose bool   // scrolled by hand: the tab in front may be out of sight, until another is
}

// lay places tabs in w cells as layTabsOut does. More than fit are shown from
// s.from on, between two arrows where there is room for them, a tab wider than
// that room cut. The tab in front scrolls into sight, unless s is loose.
func (s *tabScroll) lay(tabs []frameTab, w int) []frameTab {
	total := -tabGap

	for i := range tabs {
		tabs[i].w = tabs[i].width()
		total += tabs[i].w + tabGap
	}

	if total <= w {
		*s = tabScroll{}
		return layTabsOut(tabs, w)
	}

	x, room := arrowW+tabGap, w-2*(arrowW+tabGap)

	arrows := room >= minTabName+6 // an icon, the ✕ and the blanks around them
	if !arrows {
		x, room = 0, w
	}

	for i := range tabs {
		if t := &tabs[i]; t.w > room {
			t.name = truncate(t.name, max(strWidth(t.name)-t.w+room, 1), "…")
			t.w = t.width()
		}
	}

	end := func(from int) int { // the tab after the last that fits, the first at from
		left := room
		if from == 0 {
			left += x
		}

		for i := from; i < len(tabs); i++ {
			if left -= tabs[i].w; left < 0 {
				return i
			}

			left -= tabGap
		}

		return len(tabs)
	}

	last := max(len(tabs)-1, 0) // as far as it scrolls: no room left after the last tab
	for last > 0 && end(last-1) == len(tabs) {
		last--
	}

	s.from = max(min(s.from, last), 0)

	if at := slices.IndexFunc(tabs, func(t frameTab) bool { return t.active }); at >= 0 {
		if tabs[at].id != s.front || at >= s.from && at < end(s.from) {
			s.front, s.loose = tabs[at].id, false
		}

		if !s.loose {
			s.from = min(s.from, at)
			for s.from < at && end(s.from) <= at {
				s.from++
			}
		}
	}

	to := end(s.from)
	out := make([]frameTab, 0, to-s.from+2)

	switch {
	case s.from == 0: // no place kept for ◀: the first tab stands where it does without arrows
		x = 0
	case arrows:
		out = append(out, frameTab{id: prevTabs, i: -1, w: arrowW, name: "◀"})
	}

	for _, t := range tabs[s.from:to] {
		t.x = x
		out = append(out, t)
		x += t.w + tabGap
	}

	if arrows {
		next := frameTab{id: nextTabs, i: -1, x: w - arrowW, w: arrowW, name: "▶"}
		if to == len(tabs) {
			next.id, next.name = idleTabs, " "
		}

		out = append(out, next)
	}

	return out
}

// by scrolls d tabs on; lay keeps it within the strip.
func (s *tabScroll) by(d int) { s.from, s.loose = s.from+d, true }

// mouse scrolls the strip that shows tabs with the mouse at its column x: the
// wheel over it and a click on an arrow, a tab at a time. It reports whether
// the mouse was the strip's own, not a tab's.
func (s *tabScroll) mouse(tabs []frameTab, x int, mo tea.Mouse, click bool) bool {
	switch mo.Button {
	case tea.MouseWheelUp, tea.MouseWheelLeft:
		s.by(-1)
		return true

	case tea.MouseWheelDown, tea.MouseWheelRight:
		s.by(1)
		return true
	}

	t, _ := tabAt(tabs, x)
	if t == nil || t.id != prevTabs && t.id != nextTabs && t.id != idleTabs {
		return false
	}

	if click && mo.Button == tea.MouseLeft && t.id != idleTabs {
		s.by(ifElse(t.id == prevTabs, -1, 1))
	}

	return true
}

// stripTabs are strip s's movable tabs on screen, in strip columns; the
// geometry the renderer and the click hit tests use.
func (m *Model) stripTabs(s int) []frameTab {
	tabs := slices.Clone(ifElse(s == stripEditor, m.editorTabs, m.termTabs)())

	return slices.DeleteFunc(tabs, func(t frameTab) bool { return t.i < 0 && m.session(t.id) == nil })
}

// setOver notes the one of tabs under column x as hovered, and its ✕ when
// the pointer is on it.
func (m *Model) setOver(tabs []frameTab, x int) {
	t, onMark := tabAt(tabs, x)
	if t == nil || t.id == idleTabs {
		return
	}

	m.overTab = t.id
	if onMark && t.closes {
		m.overX = t.id
	}
}

// stripOrder is every movable tab of strip s, shown or not, in its order.
func (m *Model) stripOrder(s int) []string {
	if s == stripEditor { // the files, a session before the file at its sessPos
		var out []string

		key := map[string]int{}

		for i := range m.editors {
			id := m.editors[i].id()
			out = append(out, id)
			key[id] = 2*i + 1
		}

		for _, id := range m.stripSessions() {
			out = append(out, id)
			key[id] = 2 * m.sessPos(id)
		}

		slices.SortStableFunc(out, func(a, b string) int { return cmp.Compare(key[a], key[b]) })

		return out
	}

	ss := m.termSessions()
	out := make([]string, len(ss))

	for i, x := range ss {
		out[i] = x.ID
	}

	return out
}

// stripActive is the tab strip s shows, "" for none or the session's own.
func (m *Model) stripActive(s int) string {
	switch {
	case s != stripEditor:
		return m.tv.id
	case m.showsSession():
		return m.sess
	case m.edIdx >= 0 && m.edIdx < len(m.editors):
		return m.editors[m.edIdx].id()
	}

	return ""
}

// focusedStrip is the strip Move tab left / right acts on: the Terminal's with
// the keyboard in it, else the editor area's.
func (m *Model) focusedStrip() int {
	if m.termFocused() {
		return stripTerm
	}

	return stripEditor
}

// sessPos is where session id's tab sits among the editor strip's files: the
// index of the file it goes before, right after the last still open of the
// files it was moved behind. A tab never moved is before them all, so that a
// file opened moves none.
func (m *Model) sessPos(id string) int {
	after, pos := m.sessAfter[id], 0

	for i := range m.editors { // by index: a preview is 17 KB to copy, per tab per frame
		if slices.Contains(after, m.editors[i].id()) {
			pos = i + 1
		}
	}

	return pos
}

// moveSessTab puts session id's tab after files, the editors before it now.
func (m *Model) moveSessTab(id string, files []preview) {
	if m.sessAfter == nil {
		m.sessAfter = map[string][]string{}
	}

	after := make([]string, len(files))
	for i, e := range files {
		after[i] = e.id()
	}

	m.sessAfter[id] = after
}

// renameTab keeps the session tabs next to an editor whose tab now shows
// another file, as the preview tab does.
func (m *Model) renameTab(from, to string) {
	for _, after := range m.sessAfter {
		if i := slices.Index(after, from); i >= 0 {
			after[i] = to
		}
	}
}

// stripMove puts tab id where tab to sits now in the model's own order, so a
// strip follows the pointer; the daemon hears of it in stripSave.
func (m *Model) stripMove(s int, id, to string) {
	m.cur.scroll.loose, m.termScroll.loose = false, false // the one moved is in front: into sight

	if s != stripEditor {
		m.moveSession(id, to)
		return
	}

	ids := m.stripOrder(s)

	i, j := slices.Index(ids, id), slices.Index(ids, to)
	if i < 0 || j < 0 || i == j {
		return
	}

	ids = slices.Insert(slices.Delete(ids, i, i+1), j, id)

	active := ""
	if m.edIdx >= 0 && m.edIdx < len(m.editors) { // the file in front, or behind the session
		active = m.editors[m.edIdx].id()
	}

	// The files in their new order, each session after the ones before it.
	var (
		eds  []preview
		tabs []string
	)

	for _, x := range ids {
		if k := slices.IndexFunc(m.editors, func(e preview) bool { return e.id() == x }); k >= 0 {
			eds = append(eds, m.editors[k])
			continue
		}

		tabs = append(tabs, x)
		m.moveSessTab(x, eds)
	}

	if m.sessTabs == nil {
		m.sessTabs = map[string][]string{}
	}

	m.editors, m.sessTabs[m.ws] = eds, tabs
	m.edIdx = slices.IndexFunc(m.editors, func(p preview) bool { return p.id() == active })
}

// stripSave keeps where tab id went: the workspace's editors in state.json,
// the Terminal's shells through session.move onto to.
func (m *Model) stripSave(s int, id, to string) tea.Cmd {
	switch {
	case s == stripEditor:
		return m.saveEditors()
	case to == "":
		return nil
	}

	return do("session.move", proto.SessionMoveParams{ID: id, To: to})
}

// moveTab moves the focused strip's tab d places, wrapping at either end as
// herdr's move_tab_previous and move_tab_next do.
func (m *Model) moveTab(d int) tea.Cmd {
	s := m.focusedStrip()
	ids, id := m.stripOrder(s), m.stripActive(s)

	i := slices.Index(ids, id)
	if i < 0 || len(ids) < 2 {
		return nil
	}

	to := ids[(i+d+len(ids))%len(ids)]
	m.stripMove(s, id, to)

	return m.stripSave(s, id, to)
}

// grabTab picks tab id of strip s up at strip column x, the mouse's column
// and row being m.mouseX and m.mouseY: nothing moves until it is let go.
func (m *Model) grabTab(s int, id string, x int) {
	m.drag = &drag{kind: dragStrip, strip: s, tab: id, org: m.mouseX - x, x0: m.mouseX, y0: m.mouseY, slot: -1}
}

// dragGhost is the held tab lifted off its strip and carried by the pointer,
// as VS Code drags a tab's image: the cell it was picked up by stays under
// the pointer, a row lower so the drop mark on the strip stays in sight. A
// file held from Files, or a session from Sessions, rides as the tab it
// opens in, its label starting under the pointer, wherever it goes; a
// project held in Sessions, a profile or a group in Usage, as its name.
func (m *Model) dragGhost() (box []string, x, y int, ok bool) {
	d := m.drag
	if d == nil || !d.moved {
		return nil, 0, 0, false
	}

	id := d.tab
	switch d.kind {
	case dragStrip, dragOpen:
	case dragTool:
		d.chip, d.chipOff = ghostLabel(" "+viewTitles[viewOf(id)]+" "), 1

	case dragRow: // a project, by its row's label
		if d.chip == "" {
			rows := m.ag.rows(m)
			if from, _ := m.ag.held(m, rows); from >= 0 {
				d.chip, d.chipOff = ghostLabel(agLabel(rows[from])), 1
			}
		}

	case dragProfile:
		if d.chip == "" {
			d.chip, d.chipOff = ghostLabel(m.us.heldName(m, d)), 1
		}

	default:
		return nil, 0, 0, false
	}

	if d.chip == "" {
		if d.chip, d.chipOff = m.ghostChip(d, id); d.chip == "" {
			return nil, 0, 0, false
		}
	}

	x, y = max(min(m.mouseX-d.chipOff, m.w-strWidth(d.chip)), 0), m.mouseY+1
	if y >= m.panelH() {
		y = m.mouseY - 1
	}

	return []string{d.chip}, x, y, true
}

// ghostChip is what dragGhost carries for tab id, built once a drag: the
// tab's label after an accent ▎, and its column under the pointer. "" while
// the tab is nowhere to be had.
func (m *Model) ghostChip(d *drag, id string) (chip string, off int) {
	var label string

	tx := 0

	for _, t := range m.stripTabs(ifElse(d.kind == dragStrip, d.strip, stripEditor)) {
		if t.id == id {
			label, tx = t.label(), t.x
		}
	}

	if s := m.session(id); label == "" && s != nil { // no tab yet: the one it would get
		t := m.sessTab(*s, false, m.w)
		label = t.label()
	}

	if label == "" {
		return "", 0
	}

	off = 1 // from a list: the label after the ▎ under the pointer
	if d.kind == dragStrip {
		off = d.x0 - d.org - tx
	}

	return ghostLabel(label), off
}

// ghostLabel is label as dragGhost carries it: after an accent ▎, in the
// selection's colors.
func ghostLabel(label string) string {
	st := plain.Background(pal.selBg).Bold(true)
	if pal.selFg != 0 {
		st = st.Foreground(pal.selFg)
	}

	return fg(pal.accent).Background(pal.selBg).Render("▎") + st.Render(noEscapes(label))
}

// dragStripTo follows the held tab with a mark where it would land, herdr's
// drop indicator, and moves it there once it is let go on its strip's row.
// An editor's tab held over the editor area off its strip goes to a group
// instead: the one under it, or a new one at the edge it is near; a view's
// goes back to a panel over that.
func (m *Model) dragStripTo(d *drag, x, y int, release bool) tea.Cmd {
	d.moved = true

	d.slot, d.drop, d.dst = -1, nil, nil

	b := m.boxOf(m.cur)
	kind, _, _ := strings.Cut(d.tab, "|") // preview.id starts with it
	v := viewOf(kind)

	var cmd tea.Cmd
	if y == d.y0 && !release {
		cmd = m.dragScroll(d, x-d.org)
	}

	switch {
	case y == d.y0 && (d.strip != stripEditor || x >= b.x && x < b.x+b.w):
		d.slot = m.stripSlot(d.strip, x-d.org)
	case v != noView && m.partAt(x, y) == onSide:
		d.side, _ = m.dockAt(v, x)
		d.drop = &dropTarget{rc: m.dockRoom(d.side), h: m.panelH(), label: "Move to the " + sideNames[d.side]}

	case d.strip == stripEditor:
		var t dropTarget
		if d.dst, d.side, t = m.gridDrop(x, y, d.tab); d.dst != nil {
			d.drop = &t
		}
	}

	if !release {
		return cmd
	}

	m.drag = nil

	switch {
	case d.dst != nil:
		return m.moveTabTo(d.tab, d.dst, d.side)
	case d.drop != nil:
		return m.viewToPanel(v, d.side)
	}

	order := m.stripOrder(d.strip)

	i := slices.Index(order, d.tab)
	if i < 0 || d.slot < 0 {
		return nil
	}

	j := d.slot
	if i < j { // the slot counts the held tab, which leaves its place
		j--
	}

	if j = min(j, len(order)-1); j == i {
		return nil
	}

	m.stripMove(d.strip, d.tab, order[j])

	return m.stripSave(d.strip, d.tab, order[j])
}

// stripTickMsg scrolls the strip a tab is held over, while it is on an arrow.
type stripTickMsg struct{ d *drag }

// dragScroll scrolls the strip a tab as the held one d comes over an arrow, at
// strip column x, and starts the tick that goes on while it is held there.
func (m *Model) dragScroll(d *drag, x int) tea.Cmd {
	tabs, s := m.editorTabs, &m.cur.scroll
	if d.strip == stripTerm {
		tabs, s = m.termTabs, &m.termScroll
	}

	t, _ := tabAt(tabs(), x)
	if d.scrolls || t == nil || t.id != prevTabs && t.id != nextTabs {
		return nil
	}

	if d.chip == "" { // while its tab is still in sight to take it from
		d.chip, d.chipOff = m.ghostChip(d, d.tab)
	}

	s.by(ifElse(t.id == prevTabs, -1, 1))

	d.scrolls = true

	return tea.Tick(300*time.Millisecond, func(time.Time) tea.Msg { return stripTickMsg{d} })
}

// stripTick goes on with the drag where the pointer is now.
func (m *Model) stripTick(msg stripTickMsg) tea.Cmd {
	if m.drag != msg.d { // let go
		return nil
	}

	msg.d.scrolls = false

	return m.dragStripTo(msg.d, m.mouseX, m.mouseY, false)
}

// stripSlot is where a tab let go at strip column x lands, herdr's
// tab_drop_index_at: the index in stripOrder it goes before, the left half
// of a tab before it and the right half after, past the last tab the end.
func (m *Model) stripSlot(s, x int) int {
	tabs, order, last := m.stripTabs(s), m.stripOrder(s), -1
	for _, t := range tabs {
		i := slices.Index(order, t.id)
		if x < t.x+t.w/2 {
			return i
		}

		last = i
	}

	return last + 1
}

// slotX is the strip column slot k is marked in: the frame's line before the
// tab it goes before, or after the last one; ok is false off screen.
func (m *Model) slotX(s, k int) (x int, ok bool) {
	tabs, order := m.stripTabs(s), m.stripOrder(s)
	for n, t := range tabs {
		switch i := slices.Index(order, t.id); {
		case i == k:
			return t.x - tabGap, true
		case i+1 == k && n == len(tabs)-1:
			return t.x + t.w, true
		}
	}

	return 0, false
}

// dropMark is edge with the mark of where a held tab would land in column x.
func dropMark(edge string, x int) string {
	return cutHead(edge, x) + "\x1b[m" + fg(pal.accent).Render("┃") + cutTail(edge, x+1)
}

// stripMark draws the drop mark of a tab held over strip s into the top edge
// its tabs are in.
func (m *Model) stripMark(edge string, s int) string {
	d := m.drag
	if d == nil || d.kind != dragStrip || d.strip != s || d.slot < 0 {
		return edge
	}

	x, ok := m.slotX(s, d.slot)
	if !ok {
		return edge
	}

	return dropMark(edge, x+firstTab)
}
