package ui

import (
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
)

// linkBar is the buttons in a box over a terminal link the pointer rested on.
// They stay while the pointer is on the link or on them.
type linkBar struct {
	linkHover

	at   termSpot // the terminal the link is in
	x, y int      // the box's corner on the screen
	acts []linkAct
}

// linkBarH is a row of buttons and the box's two edges.
const linkBarH = 3

// width is the box's: each button has a line after it, the box a side before.
func (b *linkBar) width() int {
	w := 1
	for _, a := range b.acts {
		w += strWidth(a.short) + 3
	}

	return w
}

// over reports screen cell (x, y) in the box, and the button there, -1 for
// its edges and the lines between.
func (b *linkBar) over(x, y int) (i int, ok bool) {
	if x < b.x || x >= b.x+b.width() || y < b.y || y >= b.y+linkBarH {
		return -1, false
	}

	if y != b.y+1 {
		return -1, true
	}

	return buttonAt(b.acts, x-b.x-1), true
}

// buttonAt is the one of acts x cells into their row, -1 for the line after
// one and past the last.
func buttonAt(acts []linkAct, x int) int {
	for i, a := range acts {
		w := strWidth(a.short) + 2
		if x >= 0 && x < w {
			return i
		}

		x -= w + 1
	}

	return -1
}

// drawButtons is the row of acts, a line between each, hot the one under the
// pointer.
func drawButtons(acts []linkAct, hot int) string {
	cells := make([]string, len(acts))
	for i, a := range acts {
		cells[i] = ifElse(i == hot, keycapHot(), plain).Render(" " + a.short + " ")
	}

	f := frameOf()

	return strings.Join(cells, f.st.Render(frameSide))
}

// termOf is the terminal at p, the active group's or the Terminal's.
func (m *Model) termOf(p termSpot) *term {
	if p.shell {
		return &m.tv.term
	}

	return &m.term
}

// linkUnder is the terminal link under the pointer and the terminal it is in,
// nil for none.
func (m *Model) linkUnder() (*linkHover, termSpot) {
	at := m.overText(m.mouseX, m.mouseY)
	if at == (termSpot{}) {
		return nil, at
	}

	h := m.termOf(at).link
	if h == nil || h.sx != m.mouseX || h.sy != m.mouseY {
		return nil, at
	}

	return h, at
}

// linkBarShown reports the buttons on screen: over the text they came up
// for, and like a tip not for long once the pointer stopped (tipLinger),
// unless it stopped on them.
func (m *Model) linkBarShown() bool {
	b := m.linkBar
	if b == nil || m.overText(b.sx, b.sy) != b.at {
		return false
	}

	t := m.termOf(b.at)
	if b.ry+b.rows > len(t.scr.Lines) || t.lineAt(b.ry) != b.n || strings.Join(t.scr.Lines[b.ry:b.ry+b.rows], "") != b.text {
		return false
	}

	_, over := b.over(m.mouseX, m.mouseY)

	return over || time.Since(m.mouseAt) < tipLinger
}

// restLink puts the buttons up once the pointer has rested on a link, and
// drops ones that are gone. They stand right over the row the pointer is on,
// where moving up reaches them, from the link's start there or as far along
// it as the pointer needs.
func (m *Model) restLink() {
	if m.linkBarShown() {
		return
	}

	m.linkBar = nil

	h, at := m.linkUnder()
	if h == nil || !m.tipShown() {
		return
	}

	b := &linkBar{linkHover: *h, at: at, acts: linkActs(*h)}
	w := b.width()
	start := h.ox + max(h.from-(h.sy-h.oy-h.ry)*h.cols, 0)
	b.x = max(min(max(start, h.sx-w+2), m.w-w), 0)

	b.y = h.sy - linkBarH
	if b.y < 0 {
		b.y = h.sy + 1
	}

	m.linkBar = b
	if !m.linkBarShown() { // the text went on under a still pointer
		m.linkBar = nil
	}
}

// linkBarMouse is the mouse while the buttons are up; ok is false off them,
// where anything but moving along the link puts them away.
func (m *Model) linkBarMouse(msg tea.MouseMsg) (cmd tea.Cmd, ok bool) {
	b, mo := m.linkBar, msg.Mouse()
	if b == nil {
		return nil, false
	}

	i, over := b.over(mo.X, mo.Y)
	if !over || !m.linkBarShown() {
		if _, motion := msg.(tea.MouseMotionMsg); !motion || !b.has(mo.X, mo.Y) {
			m.linkBar = nil
		}

		return nil, false
	}

	if _, click := msg.(tea.MouseClickMsg); !click || mo.Button != tea.MouseLeft || i < 0 {
		return nil, true
	}

	m.linkBar = nil
	m.termOf(b.at).followed = true // the release is not the app's

	return b.acts[i].run(m), true
}

// linkBox draws the buttons; ok is false while none are up.
func (m *Model) linkBox() (box []string, ok bool) {
	if !m.linkBarShown() {
		return nil, false
	}

	b, f := m.linkBar, frameOf()
	side := f.st.Render(frameSide)
	hot, _ := b.over(m.mouseX, m.mouseY)

	return []string{f.titled(m, b.width(), "", seg{}), side + drawButtons(b.acts, hot) + side, f.bottom(b.width())}, true
}
