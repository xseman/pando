package ui

import (
	"image/color"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// One thin line runs around the panels, and every line between two of them
// joins it (wires). A panel has its tabs in a row between two lines; over the
// editor groups the tab in front is a box of its own, open to what it shows,
// and the rest of the row is the page. A box over the screen (a picker, a
// dialog, a menu) has a frame of the same line with its title or tabs set
// into the top edge.

const (
	// frameSide and frameLine are a frame's line, down and across.
	frameSide, frameLine = "│", "─"
	// tabsAt is the row of a panel's tabs, below its top edge.
	tabsAt = 1
	// frameTop is the rows over what a panel shows: its top edge, its tabs and
	// the line under them.
	frameTop = 3
	// firstTab is the first tab's column in a panel, whose far end keeps as
	// much: the sides of the box of a tab in front.
	firstTab = 1
	// boxTab is the first tab's column in a box's top edge, past the corner and
	// a cell of its line, which the far end keeps too.
	boxTab = 2
)

// tabRoom is what the tabs have over a panel w cells wide.
func tabRoom(w int) int { return w - 2*firstTab }

// inside is what a panel in box b shows, its lines and air left out, after
// left blank columns more.
func (b box) inside(left int) box {
	return box{b.x + 1 + left, b.y + frameTop, max(b.w-2-left, 1), max(b.h-frameTop, 1)}
}

// The ends of a line in a cell of wires.
const (
	wireN = 1 << iota
	wireE
	wireS
	wireW
)

// wireGlyphs are the cells of wires as drawn, by the ends in them.
var wireGlyphs = [16]string{
	0: " ", wireE: frameLine, wireW: frameLine, wireE | wireW: frameLine,
	wireN: "╵", wireS: "╷", wireN | wireS: frameSide,
	wireS | wireE: "╭", wireS | wireW: "╮", wireN | wireE: "╰", wireN | wireW: "╯",
	wireN | wireS | wireE: "├", wireN | wireS | wireW: "┤",
	wireS | wireE | wireW: "┬", wireN | wireE | wireW: "┴",
	wireN | wireE | wireS | wireW: "┼",
}

// wires are the lines between the panels, a cell each: where two meet their
// ends add up to the glyph that joins them, whichever panels they belong to.
type wires struct {
	w, h  int
	cells []byte
}

func (g *wires) add(x, y int, ends byte) {
	if x >= 0 && x < g.w && y >= 0 && y < g.h {
		g.cells[y*g.w+x] |= ends
	}
}

// cut takes ends off cell (x, y).
func (g *wires) cut(x, y int, ends byte) {
	if x >= 0 && x < g.w && y >= 0 && y < g.h {
		g.cells[y*g.w+x] &^= ends
	}
}

func (g *wires) at(x, y int) byte {
	if x < 0 || x >= g.w || y < 0 || y >= g.h {
		return 0
	}

	return g.cells[y*g.w+x]
}

// across draws a line from column x0 to x1 in row y.
func (g *wires) across(x0, x1, y int) {
	for x := x0; x < x1; x++ {
		g.add(x, y, wireE)
		g.add(x+1, y, wireW)
	}
}

// down draws a line from row y0 to y1 in column x.
func (g *wires) down(x, y0, y1 int) {
	for y := y0; y < y1; y++ {
		g.add(x, y, wireS)
		g.add(x, y+1, wireN)
	}
}

// text is row y from column x0 up to x1 as drawn.
func (g *wires) text(x0, x1, y int) string {
	var b strings.Builder

	b.Grow(3 * max(x1-x0, 0))

	for x := x0; x < x1; x++ {
		b.WriteString(wireGlyphs[g.at(x, y)])
	}

	return b.String()
}

// panel draws the lines of the panel in b: under its tabs, down its right
// side, down the screen's left edge and over it, where one at the top of the
// screen that is open has none.
func (g *wires) panel(b box, open bool) {
	open = open && b.y == 0
	x0, x1, top := max(b.x-1, 0), b.x+b.w-1, b.y

	if open {
		top += frameTop - 1
	} else {
		g.across(x0, x1, b.y)
	}

	g.across(x0, x1, b.y+frameTop-1)

	if b.x == 0 {
		g.down(0, top, b.y+b.h)
	}

	if x1 < g.w-1 { // a line to the next panel goes all the way up
		top = b.y
	}

	g.down(x1, top, b.y+b.h)
}

// frontBox draws the box of the tab in front, w cells wide from column x, in
// the panel whose top edge is row y: open to what is under it.
func (g *wires) frontBox(x, y, w int) {
	l, r, under := x-1, x+w, y+frameTop-1

	g.across(l, r, y)
	g.down(l, y, under)
	g.down(r, y, under)
	g.cut(l, under, wireE)
	g.cut(r, under, wireW)

	for i := l + 1; i < r; i++ {
		g.cut(i, under, wireE|wireW)
	}
}

// wireMain lays the lines of the panels of the main area.
func (m *Model) wireMain() {
	g := &m.wires

	g.w, g.h = m.w, m.panelH()+1
	g.cells = append(g.cells[:0], make([]byte, max(g.w*g.h, 0))...)

	if m.termRows() < m.panelH() {
		for _, p := range m.shownPanes() {
			g.panel(m.boxOf(p), true)
		}
	}

	if m.termRows() > 0 {
		g.panel(m.termBox(), false)
	}

	g.across(0, m.w-1, m.panelH())
}

// wireSide lays the lines of the panel at the side, over the main area's on a
// narrow screen: those are drawn by then.
func (m *Model) wireSide() {
	side, c := m.layout()
	if side.w == 0 {
		return
	}

	g := &m.wires

	if c.x == 0 {
		for y := range m.panelH() {
			clear(g.cells[y*g.w : y*g.w+side.w])
		}
	}

	g.panel(box{0, 0, side.w, m.panelH()}, false)
}

// panelBar is how a panel draws around what it shows.
type panelBar struct {
	lit   bool        // the panel has the keyboard
	boxed bool        // the tab in front has a box
	alert color.Color // what its session wants of the user, nil for nothing
}

// segs draws tab t over a panel: in front bold; the one under the mouse raised,
// onMark its ✕ too.
func (b *panelBar) segs(t *frameTab, over, onMark bool) []seg {
	st := dim

	switch {
	case t.active:
		st = bold.Foreground(pal.selFg)
	case over:
		st = dim.Background(pal.hoverBg)
	case t.bg != nil:
		st = plain.Background(t.bg)
	}

	return t.segs(st, onMark)
}

// rows is the panel in box at as drawn: its top edge, its tabs with right,
// what it has to say about the one in front, at the far end, the line under
// them, then body after left blank columns.
func (b *panelBar) rows(m *Model, at box, tabs []frameTab, right seg, left int, body []string) []string {
	if m.frame == nil { // drawn on its own, by a test
		m.wireMain()
		m.wireSide()
	}

	g, hair := &m.wires, fg(pal.panelBorder)
	x1 := at.x + at.w - 1

	front := slices.IndexFunc(tabs, func(t frameTab) bool { return t.active })
	if front >= 0 && b.boxed {
		g.frontBox(at.x+firstTab+tabs[front].x, at.y, tabs[front].w)
	}

	out := make([]string, 0, at.h)
	out = append(out, b.line(m, at, 0, tabs, front), b.tabs(m, at, tabs, right), b.line(m, at, frameTop-1, tabs, front))

	side := renderText(hair, frameSide)
	room := max(at.w-2-left, 1)

	air := blank(left)
	l := " " + air

	if at.x == 0 {
		l = side + air
	}

	for i := range max(at.h-frameTop, 0) {
		s := ""
		if i < len(body) {
			s = body[i]
		}

		end := side
		if e := g.at(x1, at.y+frameTop+i); e != wireN|wireS {
			end = renderText(hair, wireGlyphs[e])
		}

		out = append(out, m.framed(l, m.fit(s, room, ""), end))
	}

	return out[:min(at.h, len(out))]
}

// litColor is the color of the line around the tab in front, nil for the
// others': the alert's, or the accent's with the keyboard.
func (b *panelBar) litColor() color.Color {
	switch {
	case b.alert != nil:
		return b.alert
	case b.lit:
		return pal.focusBorder
	}

	return nil
}

// line is row y of the panel in at, a line of its frame: over the tab in front
// and under it in litColor.
func (b *panelBar) line(m *Model, at box, y int, tabs []frameTab, front int) string {
	hair, end := fg(pal.panelBorder), at.x+at.w

	c := b.litColor()
	if c == nil || front < 0 || y == 0 && !b.boxed {
		return renderText(hair, m.wires.text(at.x, end, at.y+y))
	}

	x0 := at.x + firstTab + tabs[front].x
	x1 := x0 + tabs[front].w

	if b.boxed {
		x0, x1 = x0-1, x1+1
	}

	x1 = min(x1, end)

	return renderText(hair, m.wires.text(at.x, x0, at.y+y)) +
		renderText(fg(c), m.wires.text(x0, x1, at.y+y)) +
		renderText(hair, m.wires.text(x1, end, at.y+y))
}

// tabs is the row of the tabs of the panel in at. right is cut at its start
// where the tabs leave it less room.
func (b *panelBar) tabs(m *Model, at box, tabs []frameTab, right seg) string {
	w, y, hair := at.w, at.y+tabsAt, fg(pal.panelBorder)
	segs, x := m.segBuf[:0], 0

	// to draws up to column end: the lines in the way, the box's in litColor.
	to := func(end int, st lipgloss.Style) {
		for ; x < end; x++ {
			segs = append(segs, sg(wireGlyphs[m.wires.at(at.x+x, y)], st))
		}
	}

	lit := hair
	if c := b.litColor(); c != nil {
		lit = fg(c)
	}

	for i := range tabs {
		t := &tabs[i]
		over := t.id == m.overTab && m.modal == nil

		if over {
			m.tip = t.tip
		}

		on := firstTab + t.x
		if t.active && b.boxed {
			to(on-1, hair)
			to(on, lit)
		} else {
			to(on, hair)
		}

		segs = append(segs, b.segs(t, over, over && t.id == m.overX)...)
		x = on + t.w

		if t.active && b.boxed {
			to(min(x+1, w), lit)
		}
	}

	room := w - 2 - x
	if rw := strWidth(right.s); rw > room {
		right.s = ansi.TruncateLeft(right.s, rw-room+2, " …")
	}

	if strings.TrimSpace(right.s) != "" && room >= minRight {
		to(w-1-strWidth(right.s), hair)

		segs, x = append(segs, right), w-1
	}

	to(w, hair)

	m.segBuf = segs

	return row(w, nil, segs)
}

// boxFrame is how a box's frame draws.
type boxFrame struct{ st lipgloss.Style }

func frameOf() boxFrame { return boxFrame{fg(pal.boxBorder)} }

// rule is a line across a box w cells wide, joined to its sides.
func (f *boxFrame) rule(w int) string {
	return renderText(f.st, "├"+strings.Repeat(frameLine, max(w-2, 0))+"┤")
}

// frameTab is a tab over a panel or in a box's top edge, x cells from the
// first one.
type frameTab struct {
	id     string // its editor's, its session's, or its view's
	i      int    // its editor's index, -1 for none
	x, w   int
	icon   string
	state  color.Color // a session's, its icon's color; nil for the label's own
	name   string
	mark   string // of one that closes: ● with unsaved changes, the ✕ under the mouse, else blank
	active bool
	closes bool // its ✕ closes it, which the one in front always shows
	italic bool
	tip    string
	bg     color.Color // session_highlight's tint
}

// tabEnd is the mark of a tab that closes: the ✕ under the mouse, ●
// with unsaved changes, else blank, so a tab keeps its width whichever it
// shows.
func tabEnd(over, dirty bool) string {
	switch {
	case over:
		return "✕"
	case dirty:
		return "●"
	}

	return " "
}

// width is the tab's cells: its icon, name and mark, a blank around each.
func (t *frameTab) width() int {
	n := 2 + strWidth(t.name)
	if t.icon != "" {
		n += 1 + strWidth(t.icon)
	}

	if t.closes {
		n += 2
	}

	return n
}

// label is the tab as text, for the pointer that carries it.
func (t *frameTab) label() string {
	if t.icon == "" {
		return " " + t.name + " "
	}

	return " " + t.icon + " " + t.name + " "
}

// segs draws the tab in st, a session's icon in its state's color, onMark
// with its ✕ raised.
func (t *frameTab) segs(st lipgloss.Style, onMark bool) []seg {
	icon, name, mark := st, st, st
	if t.state != nil {
		icon = st.Foreground(t.state)
	}

	if t.italic {
		name = name.Italic(true)
	}

	if onMark {
		mark = keycapHot()
	}

	out := make([]seg, 0, 8)
	out = append(out, sg(" ", st))

	if t.icon != "" {
		out = append(out, sg(t.icon, icon), sg(" ", st))
	}

	out = append(out, sg(t.name, name), sg(" ", st))
	if !t.closes {
		return out
	}

	glyph := t.mark
	if t.active && glyph == " " {
		glyph = "✕"

		if !onMark {
			mark = dim
		}
	}

	return append(out, sg(glyph, mark), sg(" ", st))
}

// segs draws tab t in the frame: in front bold, else grey.
func (f *boxFrame) segs(t *frameTab, over bool) []seg {
	st := dim

	switch {
	case t.active:
		st = bold.Foreground(pal.selFg)
	case over:
		st = dim.Background(pal.hoverBg)
	}

	return t.segs(st, false)
}

// top is the frame's top edge, w cells wide: its tabs, the one under the mouse
// raised, and before the far corner right, what the box has to say, cut at its
// start where the tabs leave it less room.
func (f *boxFrame) top(m *Model, w int, tabs []frameTab, right seg) string {
	line := func(n int) seg { return sg(strings.Repeat(frameLine, max(n, 0)), f.st) }

	segs := m.segBuf[:0]
	segs = append(segs, sg("╭", f.st))

	x := 1

	for i := range tabs {
		t := &tabs[i]
		over := t.id == m.overTab && m.modal == nil

		if over {
			m.tip = t.tip
		}

		if i == 0 {
			segs = append(segs, line(boxTab-x))
		} else {
			segs = append(segs, sg(blank(boxTab+t.x-x), plain))
		}

		segs = append(segs, f.segs(t, over)...)
		x = boxTab + t.x + t.w
	}

	room := w - boxTab - x - 1
	if rw := strWidth(right.s); rw > room {
		right.s = ansi.TruncateLeft(right.s, rw-room+2, " …")
	}

	if strings.TrimSpace(right.s) == "" || room < minRight {
		right.s = ""
	}

	segs = append(segs, line(w-boxTab-strWidth(right.s)-x), right, line(min(boxTab-1, w-1-x)), sg("╮", f.st))
	m.segBuf = segs

	return row(w, nil, segs)
}

// titled is the frame's top edge with title set into it, as a tab in front.
func (f *boxFrame) titled(m *Model, w int, title string, right seg) string {
	if title == "" {
		return f.top(m, w, nil, right)
	}

	t := frameTab{i: -1, name: ansi.Truncate(title, max(w-2*boxTab-2, 1), "…"), active: true}
	t.w = t.width()

	return f.top(m, w, []frameTab{t}, right)
}

// minRight is the least room a bar or a top edge gives what it says at its
// right end.
const minRight = 10

// bottom is the frame's bottom edge, w cells wide.
func (f *boxFrame) bottom(w int) string {
	return renderText(f.st, "╰"+strings.Repeat(frameLine, max(w-2, 0))+"╯")
}

// framedKey is a row as framed takes it.
type framedKey struct{ l, s, r string }

// framed is l, s and r as one row, remembered for the frame and the next: a
// panel's rows are most of a frame's bytes.
func (m *Model) framed(l, s, r string) string {
	return m.framedRows.get(framedKey{l, s, r}, func() string { return l + s + r })
}

// layTabsOut places tabs one after another in w cells, a blank cell between
// them: the ones on the left give way until the active one fits,
// the files before the sessions, then any that would run over the end.
func layTabsOut(tabs []frameTab, w int) []frameTab {
	total := -tabGap

	for i := range tabs {
		tabs[i].w = tabs[i].width()
		total += tabs[i].w + tabGap
	}

	at := slices.IndexFunc(tabs, func(t frameTab) bool { return t.active })

	for _, files := range []bool{true, false} {
		for i := 0; i < at && total > w; i++ {
			if t := &tabs[i]; files == (t.i >= 0) {
				total -= t.w + tabGap
				t.w = 0
			}
		}
	}

	out, x := tabs[:0], 0 // in place: each tab moves left, never right

	for _, t := range tabs {
		if t.w == 0 || x+t.w > w { // a wide tab goes alone: the ones after it may fit
			continue
		}

		t.x = x
		out = append(out, t)
		x += t.w + tabGap
	}

	return out
}

// tabAt is the tab at column x of a top edge's tabs, nil for none, and
// whether x is on its mark, where a click closes it.
func tabAt(tabs []frameTab, x int) (t *frameTab, onMark bool) {
	for i := range tabs {
		if t := &tabs[i]; x >= t.x && x < t.x+t.w {
			return t, t.closes && x == t.x+t.w-2
		}
	}

	return nil, false
}

// moreTab is the id of », the tab of the tools the panel has no room for.
const moreTab = "more"

// tools are the panel's tabs, the view it shows in front: its views, then the
// pages, which open in the main area. What is switched off has none.
func (m *Model) tools() []frameTab {
	out := make([]frameTab, 0, 8)

	for _, v := range []view{viewAgents, viewFiles, viewGit, viewSearch} {
		if !m.viewOn(v) {
			continue
		}

		t := frameTab{id: viewKeys[v], i: -1, name: viewTitles[v], active: v == m.side, tip: viewTip(v)}
		if n := m.scm.count(); v == viewGit && n > 0 {
			t.name += " " + strconv.Itoa(n)
		}

		out = append(out, t)
	}

	if m.hasUsage() {
		out = append(out, frameTab{id: pvUsage, i: -1, name: "Usage", tip: "Usage"})
	}

	if m.pageOn(pvMachines) {
		out = append(out, frameTab{id: pvMachines, i: -1, name: "Machines", tip: "Machines"})
	}

	return out
}

// layTools places the panel's tabs, and is the ones left for the menu of »:
// those at the end give way first, the one in front never.
func (m *Model) layTools() (tabs, rest []frameTab) {
	tabs = m.tools()
	w, total := tabRoom(m.sideRect().w+2), -tabGap

	for i := range tabs {
		total += tabs[i].width() + tabGap
	}

	if total <= w {
		return layTabsOut(tabs, w), nil
	}

	more := frameTab{id: moreTab, i: -1, name: "»", tip: "More"}
	total += more.width() + tabGap

	for i := len(tabs) - 1; i >= 0 && total > w; i-- {
		if t := tabs[i]; !t.active {
			total -= t.width() + tabGap
			rest = slices.Insert(rest, 0, t)
			tabs = slices.Delete(tabs, i, i+1)
		}
	}

	return layTabsOut(append(tabs, more), w), rest
}

// sideTabs are the panel's tabs as they show.
func (m *Model) sideTabs() []frameTab {
	tabs, _ := m.layTools()

	return tabs
}

// openTool is a click on the panel's tab id.
func (m *Model) openTool(id string) tea.Cmd {
	switch id {
	case moreTab:
		return m.moreTools()
	case pvUsage:
		return m.openUsage()
	case pvMachines:
		return m.openMachines("")
	case viewKeys[viewSearch]:
		return tea.Batch(m.showView(viewSearch), m.sr.focus())
	}

	return m.showView(view(slices.Index(viewKeys, id)))
}

// moreTools is the menu of the tools behind », under it.
func (m *Model) moreTools() tea.Cmd {
	tabs, rest := m.layTools()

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

// litSash is the sash that draws as more than two edges: the one dragged, or
// the one the pointer has rested on, in its color; zero for none.
func (m *Model) litSash() (sash, lipgloss.Style) {
	s := m.sashUnder(m.mouseX, m.mouseY) // not sashAt: a key may have taken that one away
	if d := m.drag; d != nil {
		s = sash{d.kind, d.split}
	}

	if st, ok := m.sashStyle(s); ok {
		return s, st
	}

	return sash{}, plain
}

// drawSash lights the sash of a divider over lines, the panels' rows: the
// line after a panel or the one over it; none once a key took the divider
// away under the pointer.
func (m *Model) drawSash(lines []string) {
	s, st := m.litSash()

	_, c := m.layout()
	a := m.area()

	lit := func(x, y, w int) {
		lines[y] = cutHead(lines[y], x) + "\x1b[m" + renderText(st, m.wires.text(x, x+w, y)) + cutTail(lines[y], x+w)
	}

	down := func(x, y0, y1 int) {
		for y := y0; y < min(y1, len(lines)); y++ {
			lit(x, y, 1)
		}
	}

	switch {
	case s.kind == dragDivider && c.x > 0:
		down(c.x-1, 0, m.panelH())
	case s.kind == dragTerm && a.h > 0 && m.termRows() > 0:
		lit(c.x, a.h, c.w)
	case s.kind == dragGrid && m.tiled():
		b := s.grid.boxIn(a)
		if _, second := s.grid.halves(b); s.grid.row {
			down(second.x-1, b.y, b.y+b.h)
		} else {
			lit(b.x, second.y, b.w)
		}
	}
}
