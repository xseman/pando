package ui

import (
	"reflect"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/proto"
)

// Bubble Tea draws after every message, and most messages all day long come
// from sessions: an event, then the screen it asked for, and the keys and the
// mouse on their way to a program. Update notes what each of them changed
// (frameChange), so View gives the last frame again when that is nothing, and only
// puts a terminal's new rows into it when they are all.

// termSpot is where a terminal shows: a group's session, or the Terminal's shell.
type termSpot struct {
	pane  *pane
	shell bool
}

// frameChange is what messages changed of what the screen shows; the zero value is
// nothing.
type frameChange struct {
	at  termSpot // the text and the cursor of the terminal there
	all bool     // more than that, or who knows
}

// everything is what a message changed unless what handles it says less.
var everything = frameChange{all: true}

// and is c and d together.
func (c frameChange) and(d frameChange) frameChange {
	switch {
	case c == frameChange{} || c == d:
		return d
	case d == frameChange{}:
		return c
	}

	return everything
}

// spot is where t shows, the active group's terminal or the Terminal's.
func (m *Model) spot(t *term) termSpot {
	if t == &m.tv.term {
		return termSpot{shell: true}
	}

	return termSpot{pane: m.cur}
}

// pointed is what the pointer lights, and what else hangs on when a message
// comes rather than on what it says.
type pointed struct {
	on     termSpot  // the terminal whose text it is on
	tab, x string    // overTab and overX
	bar    barPoint  // overBar
	sash   sash      // sashAt
	drag   *drag     // what it holds, until a release or esc
	tips   bool      // nothing was typed or clicked since it moved: what it is on may tell
	held   bool      // Sessions' order is held while it is used (agents.hold)
	big    imageSpot // bigImage: what it covers shows again
	link   *linkBar  // linkBar
	card   *hostCard // hostCard
}

func (m *Model) pointed(msg tea.Msg) pointed {
	p := pointed{tab: m.overTab, x: m.overX, bar: m.overBar, sash: m.sashAt, drag: m.drag, tips: m.mouseAt.After(m.tipOff), held: m.ag.kept != nil, big: m.bigImage, link: m.linkBar, card: m.hostCard}
	if _, ok := msg.(tea.MouseMsg); ok {
		p.on = m.overText(m.mouseX, m.mouseY)
	}

	return p
}

// overText is the terminal whose text is at screen cell (x, y), zero for
// none: something over it, its scrollbar in the last column.
func (m *Model) overText(x, y int) termSpot {
	if m.modal != nil || m.drag != nil || y < 0 || y >= m.panelH() {
		return termSpot{}
	}

	t, in := &m.tv.term, m.panelInner()

	switch part := m.partAt(x, y); {
	case part == onMain && m.showsSession():
		t, in = &m.term, m.inner()
	case part != onPanel || m.ptab != ptTerm:
		return termSpot{}
	}

	if t.find.on && m.bigImage.img == 0 || x < in.x || x >= in.x+in.w-1 || y < in.y || y >= in.y+in.h {
		return termSpot{}
	}

	return m.spot(t)
}

// changed is what msg changed of what the screen shows, was being what the
// pointer lit before it. Only these are less than everything:
//
//   - an event whose handling only asks for what changed: the screen stays
//     until the answer comes;
//   - what the handler of a terminal's screen, a key, a wheel notch or a
//     motion said (Model.did), as long as the pointer lights nothing else than
//     before, which for the mouse means that it stayed on one terminal's text;
//   - a spinMsg or a blinkMsg with nothing of its own on screen to turn;
//   - a redrawMsg, which only draws what is owed.
//
// What changes with time alone is drawn whole: the end of the status bar's
// note by the first message after it, the rest by the message that comes for
// it, tipWakeMsg and sashMsg for a tip and a sash, tickMsg every two seconds
// for the ages and the limits.
func (m *Model) changed(msg tea.Msg, was pointed) frameChange {
	did := m.did

	switch msg := msg.(type) {
	case redrawMsg:
		did = frameChange{}

	case spinMsg, blinkMsg:
		if !m.turned {
			did = frameChange{}
		}

	case eventMsg:
		if msg.Kind == "screen" || msg.Kind == "state" || msg.Kind == "sessions" || msg.Kind == "workspaces" {
			did = frameChange{}
		}

	case tea.MouseMsg:
		if m.tip != "" || was.on == (termSpot{}) {
			return everything
		}
	}

	if m.pointed(msg) != was || m.noted(m.drawnAt) && !m.noted(time.Now()) {
		return everything
	}

	return did
}

// inTerm reports a terminal with the keyboard, whose cursor the screen has.
func (m *Model) inTerm() bool {
	return m.termFocused() && m.termOpen() || m.focus == onMain && m.showsSession()
}

// keyTerm is that terminal.
func (m *Model) keyTerm() *term {
	if m.focus == onMain {
		return &m.term
	}

	return &m.tv.term
}

// termCursor is its cursor on the screen, nil when it has none to show.
func (m *Model) termCursor() *tea.Cursor {
	t, id, in, left := m.keyTerm(), m.tv.id, m.panelInner(), m.tv.left
	if t == &m.term {
		id, in, left = m.sess, m.inner(), 0
	}

	if t.find.editing || t.id != id || t == &m.term && m.bigImage.img != 0 {
		return nil
	}

	return appCursor(in, t.scr, left)
}

// patchFrame draws the panel of the terminal at p anew into the last frame,
// and its cursor, when nothing else changed since. It reports whether it
// could: with something over the panels (a modal, a drag, a tip, a find
// widget, a sash, a panel over the main area) the frame is drawn whole.
func (m *Model) patchFrame(p termSpot) bool {
	sash, _ := m.litSash()
	f := m.panels()

	if m.covered || m.modal != nil || m.drag != nil || m.tip != "" || sash.kind != 0 || f.side.w > f.main.x ||
		p.pane != nil && !slices.Contains(m.shownPanes(), p.pane) {
		return false
	}

	m.frame = &f

	defer func() { m.frame = nil }()

	at := m.termBox()
	if !p.shell {
		at = m.boxOf(p.pane)
	}

	parts := m.mainParts()

	i := slices.IndexFunc(parts, func(p mainPart) bool { return p.at == at && p.bar != nil })
	if i < 0 {
		return false
	}

	was := slices.Concat(parts[i].bar.head[:], parts[i].bar.body.out)

	if p.shell {
		m.termPanelLines()
	} else {
		m.paneLines(p.pane)
	}

	for i, s := range slices.Concat(parts[i].bar.head[:], parts[i].bar.body.out) {
		if s == was[i] {
			continue
		}

		y := at.y + i

		var beside [3]string
		if f.side.w > 0 || f.right.w > 0 {
			beside = m.joined.in[y]
		}

		c := caretRow{at: -1}
		c.in = partsRow(beside[0], parts, y, beside[2])
		c.out = c.in

		if m.carets[y].at >= 0 { // of a text box beside it: a terminal has none
			c = caretIn(c.in)
		}

		m.carets[y], m.written[y] = c, c.out
	}

	v, lines := *m.drawn, m.written
	if m.inTerm() && p == m.spot(m.keyTerm()) { // else the cursor is another's
		v.Cursor = m.termCursor()

		if v.Cursor != nil {
			v.Cursor.Y += m.barH
		}
	}

	if m.barH > 0 {
		lines = slices.Concat([]string{m.barRow()}, lines)
	}

	v.SetContent(m.joinRows(lines, nil))
	m.drawn, m.drawnAt, m.owed = &v, time.Now(), frameChange{}

	return true
}

// mainPart is a panel of the main area, where it is, as drawn last.
type mainPart struct {
	at  box
	bar *barDrawn
}

// mainParts are the main area's panels: the groups on screen from the left,
// and the bottom panel.
func (m *Model) mainParts() []mainPart {
	parts := make([]mainPart, 0, 4)

	for _, p := range m.shownPanes() {
		at := m.boxOf(p)
		parts = append(parts, mainPart{at, m.bars.now[at]})
	}

	at := m.termBox()

	return append(parts, mainPart{at, m.bars.now[at]})
}

// partsRow is row y of the main area made of parts, between the left panel's
// and the right panel's.
func partsRow(left string, parts []mainPart, y int, right string) string {
	row := append(make([]string, 0, 6), left)

	for _, p := range parts {
		switch i := y - p.at.y; {
		case i < 0 || i >= p.at.h:
		case i < frameTop:
			row = append(row, p.bar.head[i])
		default:
			row = append(row, p.bar.body.out[i-frameTop])
		}
	}

	return strings.Join(append(row, right), "")
}

// looksAs reports scr showing just what was does.
func looksAs(scr, was proto.Screen) bool {
	if !takeLines(scr.Lines, was.Lines) {
		return false
	}

	for _, s := range []*proto.Screen{&scr, &was} {
		s.Lines, s.Cwd, s.Version, s.Graphics, s.GraphicsNext = nil, "", 0, "", 0 // the terminal draws the images, the cells they fill are in Lines
	}

	return reflect.DeepEqual(scr, was)
}
