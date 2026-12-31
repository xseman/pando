package ui

import (
	"slices"
	"strings"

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

// tabRoom is what the tabs have over an editor group in box b: past a line on
// its left they start after a blank column, and the far end keeps one before
// its line too.
func (b box) tabRoom() int { return tabRoom(b.w) - b2i(b.x > 0) }

// inside is what a panel in box b shows, its lines and air left out, after
// left blank columns more.
func (b box) inside(left int) box {
	return box{b.x + 1 + left, b.y + frameTop, max(b.w-2-left, 1), max(b.h-frameTop, 1)}
}

// main is what an editor group or the terminal panel in box b shows, a blank
// column after the line on its left, which at the window's edge is its own.
func (b box) main() box { return b.inside(b2i(b.x == 0)) }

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
	x := x0
	for x < x1 && g.at(x, y) == 0 {
		x++
	}

	if x >= x1 { // most of a tab row
		return blank(x1 - x0)
	}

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

// tabBox draws the box of a tab w cells wide from column x, in the panel whose
// top edge is row y: over it and down its sides, to the line under the tabs.
func (g *wires) tabBox(x, y, w int) {
	under := y + frameTop - 1

	g.across(x-1, x+w, y)
	g.down(x-1, y, under)
	g.down(x+w, y, under)
}

// frontBox is tabBox for the tab in front: open to what is under it.
func (g *wires) frontBox(x, y, w int) {
	l, r, under := x-1, x+w, y+frameTop-1

	g.tabBox(x, y, w)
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
	g.cells = slices.Grow(g.cells[:0], max(g.w*g.h, 0))[:max(g.w*g.h, 0)]
	clear(g.cells)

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

// wireSide lays the lines of the panels at the sides, over the main area's on a
// narrow screen: those are drawn by then.
func (m *Model) wireSide() {
	f, g := m.panels(), &m.wires

	if f.main.x == 0 {
		for y := range m.panelH() {
			clear(g.cells[y*g.w : y*g.w+f.side.w])
		}
	}

	for _, r := range []rect{f.side, f.right} {
		if r.w > 0 {
			g.panel(box{r.x, 0, r.w, m.panelH()}, false)
		}
	}
}

// hairs are wireGlyphs drawn in st.
type hairs struct {
	st style
	s  [16]string
}

// in is the glyphs drawn in st, kept while that stays.
func (h *hairs) in(st style) *[16]string {
	if h.s[0] == "" || h.st != st {
		h.st = st
		for i, g := range wireGlyphs {
			h.s[i] = st.Render(g)
		}
	}

	return &h.s
}

// panelBar is how a panel draws around what it shows.
type panelBar struct {
	lit   bool // the panel has the keyboard
	boxed bool // the tab in front has a box
	// fitted is a body whose rows are as wide as the room they get.
	fitted bool
	// buttons stand after what the bar says at its right end, one with lead
	// before the tabs.
	buttons []barButton
}

// fill is what fills a session's tab t up to where a box around it would run,
// its tint under the mouse and in front with the keyboard; 0 for nothing, and
// for a tab that has the box.
func (b *panelBar) fill(t *frameTab, over bool) ink {
	switch {
	case !b.boxed || t.active && t.bg == 0:
		return 0
	case over || t.active && b.lit:
		return t.tint
	}

	return t.bg
}

// spread is how many cells the fill of tab i takes half of on its left and
// right: one each in front and under the mouse, where a box has its sides, but
// for a cell that is taken, up to x, that the tab in front needs, or that is a
// line of the panel in at. A tab at either end of the room takes the blank
// column there at rest too, so both ends are as far from their lines.
func spread(tabs []frameTab, i, x int, at box, over bool) (l, r int) {
	t := &tabs[i]
	wide, air := t.active || over, at.x > 0
	on, end := firstTab+t.x, firstTab+t.x+t.w
	first, last := on == firstTab, end == firstTab+at.tabRoom()
	beside := i+1 < len(tabs) && tabs[i+1].active && tabs[i+1].x == t.x+t.w+tabGap

	l = b2i(x < on && ifElse(first, air, wide))
	r = b2i(end < at.w-1 && !beside && (wide || air && last))

	return l, r
}

// segs draws tab t over a panel: in front bold, else grey, in ink under the
// mouse and on a tint, onMark its ✕ raised.
func (b *panelBar) segs(t *frameTab, over, onMark bool) []seg {
	st := dim

	switch {
	case t.active:
		st = bold.Foreground(pal.selFg)
	case over, t.bg != 0:
		st = plain
	}

	return t.segs(st.Background(b.fill(t, over)), onMark)
}

// rows is the panel in box at as drawn: its top edge, its tabs with right,
// what it has to say about the one in front, at the far end, the line under
// them, then body after left blank columns.
func (b *panelBar) rows(m *Model, at box, tabs []frameTab, right seg, left int, body []string) []string {
	if m.frame == nil { // drawn on its own, by a test
		m.wireMain()
		m.wireSide()
	}

	g, drawn := &m.wires, m.bars.get(at, func() *barDrawn { return &barDrawn{} })
	x1 := at.x + at.w - 1

	out := make([]string, 0, max(at.h, frameTop))
	out = append(out, b.head(m, drawn, at, tabs, right)...)

	hair := m.hairs.in(fg(pal.panelBorder))

	edge, pad, room := "", 1+left, max(at.w-2-left, 1) // the panel on its left draws the line between them
	if at.x == 0 {
		edge, pad = hair[wireN|wireS], left
	}

	if l := m.litColumn(); at.y >= l.y0 && at.y < l.y1 {
		switch lit := m.litHairs.in(l.st); l.x {
		case x1: // it ends at the divider under the pointer
			hair = lit
			for y := range out {
				out[y] = cutHead(out[y], at.w-1) + "\x1b[m" + hair[g.at(x1, at.y+y)]
			}

		case at.x: // the edge of the screen, a panel folded away behind it
			edge = lit[wireN|wireS]
			for y := range out {
				out[y] = lit[g.at(0, at.y+y)] + cutTail(out[y], 1)
			}
		}
	}

	for i := range max(at.h-frameTop, 0) {
		k := bodyRow{edge: edge, pad: pad, room: room, end: hair[g.at(x1, at.y+frameTop+i)]}
		if i < len(body) {
			k.s, k.fitted = body[i], b.fitted
		}

		out = append(out, drawn.body.row(i, k, m.framed))
	}

	return out[:min(at.h, len(out))]
}

// barDrawn is a panel as it was drawn last, for the rows of it that stay.
type barDrawn struct {
	key     barKey
	tabs    []frameTab
	buttons []barButton
	cells   []byte // the lines in the way of its first rows
	head    [frameTop]string
	body    kept[bodyRow]
}

// barKey is what a panel's first rows hang on beside its tabs, its buttons and
// the lines in their way.
type barKey struct {
	look        int
	lit         ink
	boxed       bool
	right       seg
	over, overX string // the tab under the mouse, the one whose ✕ is
	hot         int    // the button under it, -1 for none
}

// head is the rows over what the panel in at shows.
func (b *panelBar) head(m *Model, drawn *barDrawn, at box, tabs []frameTab, right seg) []string {
	g := &m.wires
	k := barKey{look: lookGen, lit: b.litColor(), boxed: b.boxed, right: right, hot: -1}

	front := slices.IndexFunc(tabs, func(t frameTab) bool { return t.active })
	if front >= 0 && b.boxed && tabs[front].bg == 0 {
		g.frontBox(at.x+firstTab+tabs[front].x, at.y, tabs[front].w)
	}

	if over := slices.IndexFunc(tabs, func(t frameTab) bool { return t.id == m.overTab }); over >= 0 && m.modal == nil {
		k.over, m.tip = m.overTab, tabs[over].tip
		if m.overX == m.overTab {
			k.overX = m.overX
		}

		if over != front && b.boxed && tabs[over].tint == 0 {
			g.tabBox(at.x+firstTab+tabs[over].x, at.y, tabs[over].w)
		}
	}

	for i := range b.buttons {
		bt := &b.buttons[i]
		if x := at.x + firstTab + bt.x; m.mouseY == at.y+tabsAt && m.mouseX >= x && m.mouseX < x+bt.width() { // lit under its menu too
			if k.hot = i; m.modal == nil {
				m.tip = bt.tip
			}
		}
	}

	cells := m.headBuf[:0]
	for y := at.y; y < min(at.y+frameTop, g.h); y++ {
		cells = append(cells, g.cells[y*g.w+at.x:y*g.w+min(at.x+at.w, g.w)]...)
	}

	m.headBuf = cells

	if drawn.head[0] != "" && drawn.key == k && slices.Equal(drawn.tabs, tabs) && slices.Equal(drawn.cells, cells) &&
		slices.EqualFunc(drawn.buttons, b.buttons, func(a, b barButton) bool { return a.label == b.label && a.x == b.x && a.on == b.on }) {
		return drawn.head[:]
	}

	drawn.key, drawn.head = k, [frameTop]string{b.line(m, at, 0, tabs, &k), m.safe(b.tabs(m, at, tabs, &k)), b.line(m, at, frameTop-1, tabs, &k)}
	drawn.tabs, drawn.buttons, drawn.cells = append(drawn.tabs[:0], tabs...), append(drawn.buttons[:0], b.buttons...), append(drawn.cells[:0], cells...)

	return drawn.head[:]
}

// litColor is the color of the line around the tab in front: the accent's with
// the keyboard, else as every other line's.
func (b *panelBar) litColor() ink { return ifElse(b.lit, pal.focusBorder, pal.panelBorder) }

// line is row y of the panel in at, a line of its frame: around the tab in
// front in litColor, and where a tab is filled the half of the row beside it.
func (b *panelBar) line(m *Model, at box, y int, tabs []frameTab, k *barKey) string {
	hair, lit := fg(pal.panelBorder), fg(k.lit)
	left, mid, right := "▗", "▄", "▖"

	if y != 0 {
		left, mid, right = "▝", "▀", "▘"
	}

	segs, x := m.segBuf[:0], 0

	to := func(end int, st style) {
		if x < end {
			segs, x = append(segs, sg(m.wires.text(at.x+x, at.x+end, at.y+y), st)), end
		}
	}

	for i := range tabs {
		t := &tabs[i]
		over, on, end := t.id == k.over, firstTab+t.x, firstTab+t.x+t.w

		if c := b.fill(t, over); c != 0 {
			l, r := spread(tabs, i, x, at, over)
			to(on-l, hair)

			segs = append(segs, sg(left[:l*len(left)]+strings.Repeat(mid, t.w)+right[:r*len(right)], fg(c)))
			x = end + r

			continue
		}

		if t.active && (b.boxed || y != 0) {
			side := b2i(b.boxed)
			to(on-side, hair)
			to(min(end+side, at.w), lit)
		}
	}

	to(at.w, hair)

	m.segBuf = segs

	return row(at.w, 0, segs)
}

// tabs is the row of the tabs of the panel in at. k.right is cut at its start
// where the tabs leave it less room, and left out where they leave next to none.
func (b *panelBar) tabs(m *Model, at box, tabs []frameTab, k *barKey) string {
	w, y, hair, right := at.w, at.y+tabsAt, fg(pal.panelBorder), k.right
	segs, x := m.segBuf[:0], 0

	// to draws up to column end: the lines in the way, the box's in litColor.
	to := func(end int, st style) {
		if x < end {
			segs, x = append(segs, sg(m.wires.text(at.x+x, at.x+end, y), st)), end
		}
	}

	lit := fg(k.lit)

	button := func(i int) {
		bt := &b.buttons[i]
		on, st := firstTab+bt.x, dim

		if i == k.hot {
			st = keycapHot()
		}

		if bt.on { // under the pointer as well: a click shows what it did
			st = toggledOn()
		}

		to(on, hair)

		segs, x = append(segs, sg(bt.label, st)), on+bt.width()
	}

	lead := b2i(len(b.buttons) > 0 && b.buttons[0].lead)
	if lead > 0 {
		button(0)
	}

	for i := range tabs {
		t := &tabs[i]
		over, on := t.id == k.over, firstTab+t.x

		fill, l, r := b.fill(t, over), 0, 0
		if fill != 0 {
			l, r = spread(tabs, i, x, at, over)
		}

		boxed := t.active && b.boxed && fill == 0
		to(on-max(l, b2i(boxed)), hair)

		switch {
		case boxed:
			to(on, lit)
		case l > 0:
			segs = append(segs, sg("▐", fg(fill)))
		}

		segs = append(segs, b.segs(t, over, t.id == k.overX)...)
		x = on + t.w

		switch {
		case boxed:
			to(min(x+1, w), lit)
		case r > 0:
			segs, x = append(segs, sg("▌", fg(fill))), x+1
		}
	}

	end := w - 1
	if len(b.buttons) > lead {
		end = firstTab + b.buttons[lead].x
	}

	room := end - 1 - x
	if rw := strWidth(right.s); rw > room {
		right.s = ansi.TruncateLeft(right.s, rw-room+2, " …")
	}

	if strings.TrimSpace(right.s) != "" && room >= minRight {
		to(end-strWidth(right.s), hair)

		segs, x = append(segs, right), end
	}

	for i := lead; i < len(b.buttons); i++ {
		button(i)
	}

	to(w, hair)

	m.segBuf = segs

	return row(w, 0, segs)
}

// boxFrame is how a box's frame draws.
type boxFrame struct{ st style }

func frameOf() boxFrame { return boxFrame{fg(pal.boxBorder)} }

// rule is a line across a box w cells wide, joined to its sides.
func (f *boxFrame) rule(w int) string {
	return f.st.Render("├" + strings.Repeat(frameLine, max(w-2, 0)) + "┤")
}

// frameTab is a tab over a panel or in a box's top edge, x cells from the
// first one.
type frameTab struct {
	id     string // its editor's, its session's, or its view's
	i      int    // its editor's index, -1 for none
	x, w   int
	icon   string
	state  ink // a session's, its icon's color; nil for the label's own
	name   string
	mark   string // of one that closes: ● with unsaved changes, the ✕ under the mouse, else blank
	active bool
	closes bool // its ✕ closes it, which the one in front always shows
	italic bool
	tip    string
	tint   ink // what fills a session's tab, 0 for any other (tabTint)
	bg     ink // tint's shade at rest, 0 for a state with no color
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
func (t *frameTab) segs(st style, onMark bool) []seg {
	icon, name, mark := st, st, st
	if t.state != 0 {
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
			mark = dim.Background(st.bg)
		}
	}

	return append(out, sg(glyph, mark), sg(" ", st))
}

// segs draws tab t in the frame: in front bold, else grey.
func (f *boxFrame) segs(t *frameTab) []seg {
	st := dim
	if t.active {
		st = bold.Foreground(pal.selFg)
	}

	return t.segs(st, false)
}

// top is the frame's top edge, w cells wide: its tabs, and before the far
// corner right, what the box has to say, cut at its start where the tabs leave
// it less room.
func (f *boxFrame) top(m *Model, w int, tabs []frameTab, right seg) string {
	line := func(n int) seg { return sg(strings.Repeat(frameLine, max(n, 0)), f.st) }

	segs := m.segBuf[:0]
	segs = append(segs, sg("╭", f.st))

	x := 1

	for i := range tabs {
		t := &tabs[i]

		if i == 0 {
			segs = append(segs, line(boxTab-x))
		} else {
			segs = append(segs, sg(blank(boxTab+t.x-x), plain))
		}

		segs = append(segs, f.segs(t)...)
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

	return row(w, 0, segs)
}

// titled is the frame's top edge with title set into it, as a tab in front.
func (f *boxFrame) titled(m *Model, w int, title string, right seg) string {
	if title == "" {
		return f.top(m, w, nil, right)
	}

	t := frameTab{i: -1, name: truncate(title, max(w-2*boxTab-2, 1), "…"), active: true}
	t.w = t.width()

	return f.top(m, w, []frameTab{t}, right)
}

// minRight is the least room a bar or a top edge gives what it says at its
// right end.
const minRight = 10

// bottom is the frame's bottom edge, w cells wide.
func (f *boxFrame) bottom(w int) string {
	return f.st.Render("╰" + strings.Repeat(frameLine, max(w-2, 0)) + "╯")
}

// bodyRow is a row of what a panel shows: its left side and pad blanks, s in
// room cells, its right side.
type bodyRow struct {
	edge, s, end string
	pad, room    int
	fitted       bool // s is that wide already
}

// framed is k drawn.
func (m *Model) framed(k bodyRow) string {
	if k.fitted {
		return k.edge + blank(k.pad) + k.s + "\x1b[m" + k.end
	}

	return k.edge + blank(k.pad) + m.fit(k.s, k.room, "") + k.end
}

// layTabsOut places tabs one after another in w cells, a blank cell between
// them: the ones on the left give way until the active one fits, then any that
// would run over the end.
func layTabsOut(tabs []frameTab, w int) []frameTab {
	total := -tabGap

	for i := range tabs {
		tabs[i].w = tabs[i].width()
		total += tabs[i].w + tabGap
	}

	at := slices.IndexFunc(tabs, func(t frameTab) bool { return t.active })

	for i := 0; i < at && total > w; i++ {
		total -= tabs[i].w + tabGap
		tabs[i].w = 0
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

// litSash is the sash that draws as more than two edges: the one dragged, or
// the one the pointer has rested on, in its color; zero for none.
func (m *Model) litSash() (sash, style) {
	s := m.sashUnder(m.mouseX, m.mouseY) // not sashAt: a key may have taken that one away
	if d := m.drag; d != nil {
		s = sash{d.kind, d.split}
	}

	if st, ok := m.sashStyle(s); ok {
		return s, st
	}

	return sash{}, plain
}

// litLine is a stretch of column x drawn in st.
type litLine struct {
	x, y0, y1 int
	st        style
}

// litColumn is the sash of a divider between columns, the line at the end of
// the panels to its left, from row y0 up to y1; none once a key took the
// divider away under the pointer.
func (m *Model) litColumn() litLine {
	s, st := m.litSash()
	_, c := m.layout()
	l := litLine{x: -1, st: st}

	switch {
	case s.kind == dragDivider: // the edge of the screen with the panel folded away
		l.x, l.y1 = max(c.x-1, 0), m.panelH()
	case s.kind == dragDividerR:
		l.x, l.y1 = c.x+c.w-1, m.panelH()
	case s.kind == dragGrid && s.grid.row && m.tiled():
		b := s.grid.boxIn(m.area())
		_, second := s.grid.halves(b)
		l.x, l.y0, l.y1 = second.x-1, b.y, b.y+b.h
	}

	return l
}

// drawSash lights the sash of a divider between rows over lines, the panels'
// rows: the line over the lower one.
func (m *Model) drawSash(lines []string) {
	s, st := m.litSash()

	var b box

	switch a := m.area(); {
	case s.kind == dragTerm && a.h > 0 && m.termRows() > 0:
		b = box{a.x, a.h, a.w, 1}
	case s.kind == dragGrid && !s.grid.row && m.tiled():
		b = s.grid.boxIn(a)
		_, second := s.grid.halves(b)
		b.y = second.y

	default:
		return
	}

	lines[b.y] = cutHead(lines[b.y], b.x) + "\x1b[m" + st.Render(m.wires.text(b.x, b.x+b.w, b.y)) + cutTail(lines[b.y], b.x+b.w)
}
