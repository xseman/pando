package ui

import (
	"image/color"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Every panel has a frame: the tabs of what it holds are set into the top
// edge, and the panel with the keyboard has it heavy, as a box in the middle
// of the screen does. A box at the thing it acts on is thin and small.

// edges are a frame's glyphs: the corners, a side, a line.
type edges struct{ tl, tr, bl, br, side, line string }

var (
	heavyEdges = edges{"┏", "┓", "┗", "┛", "┃", "━"}
	thinEdges  = edges{"╭", "╮", "╰", "╯", "│", "─"}
)

const (
	// frameTop is the rows over what a panel shows: its tabs and a blank one.
	frameTop = 2
	// frameRows is what a frame takes of a panel's height, the bottom edge too.
	frameRows = frameTop + 1
	// firstTab is the first tab's column in a frame, past the corner and a
	// cell of its line, which the far end keeps too.
	firstTab = 2
)

// tabRoom is what the tabs have in the top edge of a frame w cells wide.
func tabRoom(w int) int { return w - 2*firstTab }

// inside is what a panel in box b shows, its frame and air left out, after
// left blank columns more.
func (b box) inside(left int) box {
	return box{b.x + 1 + left, b.y + frameTop, max(b.w-2-left, 1), max(b.h-frameRows, 1)}
}

// panelFrame is how a panel's frame draws.
type panelFrame struct {
	edges
	st  lipgloss.Style
	lit bool        // the panel has the keyboard: the tab in front stands out more
	bg  color.Color // the panel's, nil for the terminal's own
}

// frameOf is the frame of a panel on bg, lit while it has the keyboard.
func frameOf(lit bool, bg color.Color) panelFrame {
	if lit {
		return panelFrame{heavyEdges, fg(pal.focusBorder), true, bg}
	}

	return panelFrame{thinEdges, fg(pal.panelBorder), false, bg}
}

// frameTab is a tab in a frame's top edge, x cells from the first one.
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

// segs draws tab t in frame f: in front on a plate, the accent's in the
// panel with the keyboard, else grey; onMark raises its ✕.
func (f *panelFrame) segs(t *frameTab, over, onMark bool) []seg {
	st := dim

	switch {
	case t.active && f.lit:
		st = plate()
	case t.active:
		st = bold.Foreground(pal.selFg).Background(pal.barActiveBg)
	case over:
		st = dim.Background(pal.hoverBg)
	case t.bg != nil:
		st = plain.Background(t.bg)
	}

	icon, name, mark := st, st, st
	if t.state != nil && (!t.active || !f.lit) { // its colors are for the page, not for the accent's plate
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

// top is the frame's top edge, w cells wide: its tabs, the one under the
// mouse raised, and before the far corner right, what the panel has to say
// about the one in front, cut at its start where the tabs leave it less room.
func (f *panelFrame) top(m *Model, w int, tabs []frameTab, right seg) string {
	line := func(n int) seg { return sg(strings.Repeat(f.line, max(n, 0)), f.st) }

	segs := m.segBuf[:0]
	segs = append(segs, sg(f.tl, f.st))

	x := 1

	for i := range tabs {
		t := &tabs[i]
		over := t.id == m.overTab && m.modal == nil

		if over {
			m.tip = t.tip
		}

		segs = append(segs, line(firstTab+t.x-x))
		segs = append(segs, f.segs(t, over, over && t.id == m.overX)...)
		x = firstTab + t.x + t.w
	}

	room := w - firstTab - x - 1
	if rw := strWidth(right.s); rw > room {
		right.s = ansi.TruncateLeft(right.s, rw-room+2, " …")
	}

	if strings.TrimSpace(right.s) == "" || room < minRight {
		right.s = ""
	}

	segs = append(segs, line(w-firstTab-strWidth(right.s)-x), right, line(firstTab-1), sg(f.tr, f.st))
	m.segBuf = segs

	return row(w, nil, segs)
}

// titled is the frame's top edge with title set into it, as a tab in front.
func (f *panelFrame) titled(m *Model, w int, title string, right seg) string {
	if title == "" {
		return f.top(m, w, nil, right)
	}

	t := frameTab{i: -1, name: ansi.Truncate(title, max(tabRoom(w)-2, 1), "…"), mark: " ", active: true}
	t.w = t.width()

	return f.top(m, w, []frameTab{t}, right)
}

// minRight is the least room a top edge gives what it says at its right end.
const minRight = 10

// bottom is the frame's bottom edge, w cells wide.
func (f *panelFrame) bottom(w int) string {
	return renderText(f.st, f.bl+strings.Repeat(f.line, max(w-2, 0))+f.br)
}

// around puts the frame around rows, what a panel shows, in a box w by h:
// top over them and a blank row, left blank columns before them.
func (f *panelFrame) around(m *Model, top string, rows []string, w, h, left int) []string {
	side := renderText(f.st, f.side)
	l, in := side+blank(left), max(w-2-left, 1)

	out := make([]string, 0, h)
	out = append(out, m.onBg("", top, "", f.bg), m.onBg(l, blank(in), side, f.bg))

	for i := range max(h-frameRows, 0) {
		s := ""
		if i < len(rows) {
			s = rows[i]
		}

		out = append(out, m.onBg(l, m.fit(s, in, ""), side, f.bg))
	}

	return append(out, m.onBg("", f.bottom(w), "", f.bg))[:h]
}

// bgKey is a row as onBg takes it.
type bgKey struct {
	l, s, r string
	bg      color.Color
}

// onBg is l, s and r on bg, under whatever they paint themselves, remembered
// for the frame and the next: a panel's rows are most of a frame's bytes.
func (m *Model) onBg(l, s, r string, bg color.Color) string {
	if bg == nil && l == "" && r == "" {
		return s
	}

	return m.onBgs.get(bgKey{l, s, r, bg}, func() string {
		row := l + s + r
		if bg == nil {
			return row
		}

		on, off, _ := textSides(plain.Background(bg), " ")

		return on + strings.ReplaceAll(row, off, off+on) + off
	})
}

// layTabsOut places tabs one after another in w cells, a cell of the frame's
// line between them: the ones on the left give way until the active one fits,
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

// sideTabs are the panel's views in its top edge, the tab of the one it
// shows in front: Search has none of its own, it is in Files. The others
// lose their names where the panel is too narrow for all.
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

			if iconsNerd {
				t.icon = viewIcon(v).nerd
			}

			if !names && !t.active {
				t.icon, t.name = "", viewIcon(v).short()
			}

			out = append(out, t)
		}

		return out
	}

	w := tabRoom(m.sideRect().w + 2)

	if tabs := layTabsOut(build(true), w); len(tabs) == 3 {
		return tabs
	}

	return layTabsOut(build(false), w)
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

// drawSash lights the sash of a divider over lines, the frames' rows: the
// two edges that face each other across it, or the bottom edge over a title;
// none once a key took the divider away under the pointer.
func (m *Model) drawSash(lines []string) {
	s, st := m.litSash()

	_, c := m.layout()
	a := m.area()

	across := func(x, y0, y1 int) { // two edges side by side
		bar := "\x1b[m" + renderText(st, "┃┃")
		for y := y0 + 1; y < min(y1-1, len(lines)); y++ {
			lines[y] = cutHead(lines[y], x-1) + bar + cutTail(lines[y], x+1)
		}
	}

	along := func(x, y, w int) {
		lines[y] = cutHead(lines[y], x+1) + "\x1b[m" + renderText(st, strings.Repeat("━", max(w-2, 0))) + cutTail(lines[y], x+w-1)
	}

	switch {
	case s.kind == dragDivider && c.x > 0:
		across(c.x, 0, m.panelH())
	case s.kind == dragTerm && a.h > 0 && m.termRows() > 0:
		along(c.x, a.h-1, c.w)
	case s.kind == dragGrid && m.tiled():
		b := s.grid.boxIn(a)
		if _, second := s.grid.halves(b); s.grid.row {
			across(second.x, b.y, b.y+b.h)
		} else {
			along(b.x, second.y-1, b.w)
		}
	}
}
