package ui

import (
	"image/color"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// A panel has its tabs on a bar over it, the one in front open into what the
// panel shows, and a hairline between it and the next panel. A box over the
// screen (a picker, a dialog, a menu) has a thin frame with its title or tabs
// set into the top edge.

const (
	// frameSide and frameLine are a frame's line, down and across.
	frameSide, frameLine = "│", "─"
	// frameTop is the rows over what a panel shows: its bar and the line under it.
	frameTop = 2
	// frameRows is what is not the panel's own of its height, the last row too.
	frameRows = frameTop + 1
	// firstTab is the first tab's column on a panel's bar, whose far end keeps
	// as much.
	firstTab = 1
	// boxTab is the first tab's column in a box's top edge, past the corner and
	// a cell of its line, which the far end keeps too.
	boxTab = 2
	// widestView is the most a view's tab takes of the panel's bar.
	widestView = 18
)

// tabRoom is what the tabs have on the bar of a panel w cells wide.
func tabRoom(w int) int { return w - 2*firstTab }

// inside is what a panel in box b shows, its bar and air left out, after
// left blank columns more.
func (b box) inside(left int) box {
	return box{b.x + 1 + left, b.y + frameTop, max(b.w-2-left, 1), max(b.h-frameRows, 1)}
}

// panelBar is how a panel draws around what it shows.
type panelBar struct {
	lit   bool        // the panel has the keyboard
	alert color.Color // what its session wants of the user, nil for nothing
	last  bool        // at the screen's right edge: no line after it
	above bool        // over another panel: a line under it
}

// segs draws tab t on the bar: in front on the page, bold, dimmed without the
// keyboard; the one under the mouse raised, onMark its ✕ too.
func (b *panelBar) segs(t *frameTab, over, onMark bool) []seg {
	st := dim.Background(pal.barBg)

	switch {
	case t.active && b.lit:
		st = bold.Foreground(pal.selFg)
	case t.active:
		st = dim.Bold(true)
	case over:
		st = dim.Background(pal.hoverBg)
	case t.bg != nil:
		st = plain.Background(t.bg)
	}

	return t.segs(st, onMark)
}

// rows is the panel as drawn, w by h: its tabs on the bar and right, what it
// has to say about the one in front, at the bar's far end; the line under them,
// open under the tab in front; then body after left blank columns.
func (b *panelBar) rows(m *Model, w, h int, tabs []frameTab, right seg, left int, body []string) []string {
	hair := fg(pal.panelBorder)
	in, side, end := w, "", " " // what the lines across take, and what ends them and the body

	if !b.last {
		side = renderText(hair, frameSide)
		in, end = w-1, side
	}

	out := make([]string, 0, h)
	out = append(out, b.top(m, w, tabs, right), b.under(in, tabs)+side)

	l, room := blank(1+left), max(w-2-left, 1)

	for i := range max(h-frameRows, 0) {
		s := ""
		if i < len(body) {
			s = body[i]
		}

		out = append(out, m.framed(l, m.fit(s, room, ""), end))
	}

	last := blank(in)
	if b.above {
		last = renderText(hair, strings.Repeat("▁", in))
	}

	return append(out, last+side)[:h]
}

// top is the bar, w cells wide. right is cut at its start where the tabs leave
// it less room.
func (b *panelBar) top(m *Model, w int, tabs []frameTab, right seg) string {
	band := plain.Background(pal.barBg)
	edge := band.Foreground(pal.panelBorder)

	segs, x := m.segBuf[:0], 0

	for i := range tabs {
		t := &tabs[i]
		over := t.id == m.overTab && m.modal == nil

		if over {
			m.tip = t.tip
		}

		at := firstTab + t.x

		switch {
		case !t.active:
			segs = append(segs, sg(blank(at-x), band))
		case x == 0 && t.x == 0: // the page runs to the panel's own edge
			segs = append(segs, sg(blank(at), plain))
		default:
			segs = append(segs, sg(blank(at-x-1), band), sg("▕", edge))
		}

		segs = append(segs, b.segs(t, over, over && t.id == m.overX)...)
		x = at + t.w

		if t.active && x < w-1 {
			segs = append(segs, sg("▏", edge))
			x++
		}
	}

	room := w - 2 - x
	if rw := strWidth(right.s); rw > room {
		right.s = ansi.TruncateLeft(right.s, rw-room+2, " …")
	}

	if strings.TrimSpace(right.s) == "" || room < minRight {
		right.s = ""
	}

	right.st = right.st.Background(pal.barBg)
	segs = append(segs, sg(blank(w-1-strWidth(right.s)-x), band), right, sg(ifElse(b.last, " ", frameSide), edge))
	m.segBuf = segs

	return row(w, nil, segs)
}

// under is the line under the bar, w cells wide: open under the tab in front,
// or in the accent with the keyboard, in the alert's color with one.
func (b *panelBar) under(w int, tabs []frameTab) string {
	from, to := 0, 0

	if i := slices.IndexFunc(tabs, func(t frameTab) bool { return t.active }); i >= 0 {
		from, to = firstTab+tabs[i].x, min(firstTab+tabs[i].x+tabs[i].w, w)
		if tabs[i].x == 0 {
			from = 0
		}
	}

	line := func(c color.Color, n int) string { return renderText(fg(c), strings.Repeat("▔", n)) }

	front := blank(to - from)
	if c := b.alert; c != nil {
		front = line(c, to-from)
	} else if b.lit {
		front = line(pal.focusBorder, to-from)
	}

	return line(pal.panelBorder, from) + front + line(pal.panelBorder, w-to)
}

// boxFrame is how a box's frame draws.
type boxFrame struct {
	st  lipgloss.Style
	lit bool // the box takes the keys: its title stands out more
}

// frameOf is the frame of a box, lit while it takes the keys.
func frameOf(lit bool) boxFrame {
	return boxFrame{fg(ifElse(lit, pal.focusBorder, pal.boxBorder)), lit}
}

// frameTab is a tab on a panel's bar or in a box's top edge, x cells from the
// first one.
type frameTab struct {
	id     string // its editor's, its session's, or its view's
	i      int    // its editor's index, -1 for none
	x, w   int
	icon   string
	state  color.Color // a session's, its icon's color; nil for the label's own
	name   string
	mark   string // the last cell: ● with unsaved changes, the ✕ under the mouse, else blank
	active bool
	closes bool // the ✕ under the mouse closes it
	italic bool
	tip    string
	bg     color.Color // session_highlight's tint
}

// tabEnd is the last cell of a tab that closes: the ✕ under the mouse, ●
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

// width is the tab's cells: its icon and name between blanks, the last its
// mark's.
func (t *frameTab) width() int {
	n := 2 + strWidth(t.name)
	if t.icon != "" {
		n += 1 + strWidth(t.icon)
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

	if t.icon == "" {
		return []seg{sg(" ", st), sg(t.name, name), sg(t.mark, mark)}
	}

	return []seg{sg(" ", st), sg(t.icon, icon), sg(" ", st), sg(t.name, name), sg(t.mark, mark)}
}

// segs draws tab t in the frame: in front on a plate, the accent's in a box
// that takes the keys, else grey.
func (f *boxFrame) segs(t *frameTab, over bool) []seg {
	st := dim

	switch {
	case t.active && f.lit:
		st = plate()
	case t.active:
		st = bold.Foreground(pal.selFg).Background(pal.barActiveBg)
	case over:
		st = dim.Background(pal.hoverBg)
	}

	return t.segs(st, false)
}

// top is the frame's top edge, w cells wide: its tabs, clear of the line on
// both sides, the one under the mouse raised, and before the far corner right,
// what the box has to say, cut at its start where the tabs leave it less room.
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

		segs = append(segs, sg(blank(boxTab+t.x-x), plain))
		segs = append(segs, f.segs(t, over)...)
		x = boxTab + t.x + t.w
	}

	if len(tabs) > 0 {
		segs = append(segs, sg(" ", plain))
		x++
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

	t := frameTab{i: -1, name: ansi.Truncate(title, max(w-2*boxTab-2, 1), "…"), mark: " ", active: true}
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
			return t, x == t.x+t.w-1
		}
	}

	return nil, false
}

// sideTabs are the panel's views on its bar, the tab of the one it shows in
// front: Search has none of its own, it is in Files. They share the bar
// evenly while their names fit; the ones behind lose theirs where the panel
// is too narrow for all.
func (m *Model) sideTabs() []frameTab {
	front := m.side
	if front == viewSearch {
		front = viewFiles
	}

	build := func(names bool) []frameTab {
		out := make([]frameTab, 0, 3)

		for _, v := range []view{viewAgents, viewFiles, viewGit} {
			t := frameTab{id: viewKeys[v], i: -1, name: viewTitles[v], mark: " ", active: v == front, tip: viewTip(v)}
			if n := m.scm.count(); v == viewGit && n > 0 {
				t.name += " " + strconv.Itoa(n)
			}

			if !names && !t.active {
				t.name = viewIcon(v).short()
			}

			out = append(out, t)
		}

		return out
	}

	w := tabRoom(m.sideRect().w + 2)

	tabs := layTabsOut(build(true), w)
	if len(tabs) < 3 {
		tabs = layTabsOut(build(false), w)
	}

	return evenTabs(tabs, min((w+tabGap)/3-tabGap, widestView))
}

// evenTabs makes tabs each cells wide, the names in the middle, or leaves them
// as they are where a name needs more.
func evenTabs(tabs []frameTab, each int) []frameTab {
	if slices.ContainsFunc(tabs, func(t frameTab) bool { return t.w > each }) {
		return tabs
	}

	for i := range tabs {
		t := &tabs[i]
		pad := each - t.w
		t.name = blank(pad/2) + t.name + blank(pad-pad/2)
		t.x, t.w = i*(each+tabGap), each
	}

	return tabs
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
// line after a panel or the one under it; none once a key took the divider
// away under the pointer.
func (m *Model) drawSash(lines []string) {
	s, st := m.litSash()

	_, c := m.layout()
	a := m.area()

	down := func(x, y0, y1 int) {
		for y := y0; y < min(y1, len(lines)); y++ {
			lines[y] = cutHead(lines[y], x) + "\x1b[m" + renderText(st, frameSide) + cutTail(lines[y], x+1)
		}
	}

	along := func(x, y, w int) {
		lines[y] = cutHead(lines[y], x) + "\x1b[m" + renderText(st, strings.Repeat("▁", w)) + cutTail(lines[y], x+w)
	}

	switch {
	case s.kind == dragDivider && c.x > 0:
		down(c.x-1, 0, m.panelH())
	case s.kind == dragTerm && a.h > 0 && m.termRows() > 0:
		along(c.x, a.h-1, c.w)
	case s.kind == dragGrid && m.tiled():
		b := s.grid.boxIn(a)
		if _, second := s.grid.halves(b); s.grid.row {
			down(second.x-1, b.y, b.y+b.h)
		} else {
			along(b.x, second.y-1, b.w)
		}
	}
}
