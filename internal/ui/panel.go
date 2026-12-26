package ui

import (
	"cmp"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// The panel under the editor, VS Code's: a tab for each of the Terminal's
// shells, a + for one more, and the Problems at the far end.

// panelTab is one of the panel's tabs.
type panelTab int

const (
	ptTerm panelTab = iota
	ptProblems
)

// panelIDs are the tabs as a workspace keeps the one it shows, proto.Terminal's
// Panel.
var panelIDs = []string{"", "problems"}

// The panel's tabs that are no shell's: the Terminal before it has one, the +
// that starts one, and the Problems.
const (
	noShellTab  = "terminal"
	newShellTab = "new"
	problemsTab = "problems"
)

// minShellTabs is the least room the shells' tabs scroll in on their own: a
// name's and two arrows'.
const minShellTabs = minTabName + 6 + 2*(arrowW+tabGap)

// termTabs are the panel's tabs in its top edge: the shells, the + after the
// last one and the Problems at the far end, which both stay where the shells
// scroll. In a panel too narrow for that they are one strip.
func (m *Model) termTabs() []frameTab {
	var tabs []frameTab

	onTerm := m.ptab == ptTerm
	icon := icShell.s()

	for _, s := range m.termSessions() {
		tabs = append(tabs, frameTab{
			id: s.ID, i: -1, icon: icon, name: truncate(shellName(s), 16, "…"), mark: tabEnd(s.ID == m.overTab, false),
			active: onTerm && s.ID == m.tv.id, closes: true, tip: ifElse(s.ID == m.overX, "Kill Terminal…", ""),
		})
	}

	if len(tabs) == 0 {
		tabs = append(tabs, frameTab{id: noShellTab, i: -1, icon: icon, name: "Terminal", active: onTerm})
	}

	name := "Problems"
	if errs, warns := m.diagCounts(); errs+warns > 0 {
		name += " " + strconv.Itoa(errs+warns)
	}

	add := frameTab{id: newShellTab, i: -1, name: icAdd.s(), tip: "New Terminal  ^⇧`"}
	probs := frameTab{id: problemsTab, i: -1, name: name, active: !onTerm}
	add.w, probs.w = add.width(), probs.width()

	w := tabRoom(m.area().w)

	room := w - add.w - probs.w - 2*tabGap
	if room < minShellTabs {
		return m.termScroll.lay(append(tabs, add, probs), w)
	}

	tabs = m.termScroll.lay(tabs, room)
	last := tabs[len(tabs)-1]
	add.x, probs.x = last.x+last.w+tabGap, w-probs.w

	return append(tabs, add, probs)
}

// showPanel opens the panel on tab with the keyboard in it. Which shell the
// Terminal shows is the caller's: startTerm's, or a new one.
func (m *Model) showPanel(tab panelTab) tea.Cmd {
	m.ptab, m.focus = tab, onPanel

	if m.termOpen() {
		return nil
	}

	return m.setTermOpen(true)
}

// panelStripMouse is a click on the panel's top edge, x cells from its first
// tab: a tab shows, a shell's ✕ or the middle button ends it, and held it
// moves; the + starts a shell; the right button opens the panel's menu.
func (m *Model) panelStripMouse(x int, mo tea.Mouse) tea.Cmd {
	t, onMark := tabAt(m.termTabs(), x)

	switch {
	case mo.Button == tea.MouseRight:
		return m.panelMenu()
	case t == nil:
		return nil
	case t.id == newShellTab:
		return m.openNewTerm()
	case t.id == problemsTab: // the list as the problems are now, which then follows them
		m.ptab = ptProblems

		return m.showProblems()

	case t.closes && (onMark || mo.Button == tea.MouseMiddle):
		return m.confirmKill(t.id)
	}

	m.ptab = ptTerm
	if !t.closes {
		return m.startTerm()
	}

	m.tv.id, m.tv.scroll = t.id, 0
	if mo.Button == tea.MouseLeft {
		m.grabTab(stripTerm, t.id, x)
	}

	return m.fetchScreen()
}

// shellName is what runs in shell s, as its tab names it.
func shellName(s proto.Session) string { return cmp.Or(s.Program, sessionName(s)) }

// termBox is where the panel is, its frame included.
func (m *Model) termBox() box {
	a := m.area()

	return box{a.x, a.h, a.w, m.termRows()}
}

// panelInner is what the panel shows, inside its frame and a blank column.
func (m *Model) panelInner() box { return m.termBox().main() }

// panelHover is the panel body's cell under the mouse; ok is false while it
// is elsewhere, or a modal is over it.
func (m *Model) panelHover() (x, y int, ok bool) {
	in := m.panelInner()
	x, y = m.mouseX-in.x, m.mouseY-in.y

	return x, y, m.termRows() > 0 && m.modal == nil && x >= 0 && x < in.w && y >= 0 && y < in.h
}

// panelBody is the panel's body for its tab, w by h.
func (m *Model) panelBody(w, h int) []string {
	switch {
	case m.ptab == ptTerm:
		return m.termScreen(w, h)
	case m.probs != nil:
		return m.probs.view(m, w, h)
	}

	return []string{row(w, 0, []seg{sg("  No problems have been detected in the workspace.", dim)})}
}

// panelMouse is a mouse event at body cell (x, y) of the panel.
func (m *Model) panelMouse(msg tea.MouseMsg, x, y int) tea.Cmd {
	if m.ptab == ptTerm {
		return m.termPanelMouse(msg, x, y)
	}

	if m.probs == nil {
		return nil
	}

	return m.probs.mouse(m, msg, x, y)
}

// panelKey is a key with the keyboard in the panel: the shell's on the
// Terminal, the list's on the others.
func (m *Model) panelKey(k tea.KeyPressMsg) tea.Cmd {
	switch m.ptab {
	case ptTerm:
		return m.termPanelKey(k)
	case ptProblems:
		if m.probs != nil {
			return m.probs.key(m, k)
		}
	}

	if s := k.String(); s == "esc" || s == "q" || s == "tab" {
		m.focus = onMain
	}

	return nil
}

// panelMenu is a right click on the panel's tabs: what the one in front
// offers, then the panel.
func (m *Model) panelMenu() tea.Cmd {
	var tab []item

	switch m.ptab {
	case ptTerm:
		if id := m.tv.id; m.session(id) != nil {
			tab = append(tab, item{label: "Clear", run: func(m *Model) tea.Cmd { return m.clearTerm(id) }})
		}

	case ptProblems:
		if m.probs != nil {
			tab = append(tab, item{label: "Clear", run: func(m *Model) tea.Cmd { m.probs = nil; return nil }})
		}
	}

	return m.menuOf(menuGroups(tab, m.terminalItems()), m.mouseX, m.mouseY+1)
}
