package ui

import (
	"cmp"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// pointerShape is the mouse pointer a GUI shows at the place it is on, by its
// CSS name: a hand on what a click acts on, the text cursor in a file, arrows
// on an edge that resizes.
func (m *Model) pointerShape() string {
	s := m.sashUnder(m.mouseX, m.mouseY)
	if m.drag != nil {
		s = sash{m.drag.kind, m.drag.split}
	}

	switch s.kind {
	case dragDivider, dragDividerR:
		return "ew-resize"
	case dragTerm:
		return "ns-resize"
	case dragGrid:
		return ifElse(s.grid.row, "ew-resize", "ns-resize")
	}

	link, _ := m.linkUnder()

	button := -1
	if m.linkBarShown() {
		button, _ = m.linkBar.over(m.mouseX, m.mouseY)
	}

	if _, hot := m.hostButtons(); hot >= 0 {
		return "pointer"
	}

	switch {
	case m.drag != nil:
		return ifElse(m.drag.chip != "", "grabbing", "default")
	case m.modal != nil:
		return "default"
	case m.showsPreview() && m.pv.overImage(m, m.mouseX-m.mainX(), m.mouseY-m.mainY()):
		return ifElse(m.pv.maximized(m), "zoom-out", "zoom-in")
	case m.overSessionImage():
		return ifElse(m.bigImage.img != 0, "zoom-out", "zoom-in")
	case m.mouseY >= 0 && m.mouseY < m.areaH() && m.partAt(m.mouseX, m.mouseY) == onMain && m.showsPreview() && !m.pv.page() && m.mouseY >= m.mainY():
		return "text"
	case m.overTab != "" || m.overX != "" || m.tip != "" || link != nil || button >= 0:
		return "pointer"
	}

	return "default"
}

// setPointer has the terminal draw pointer shape s with OSC 22, which one
// that knows none ignores.
func (m *Model) setPointer(s string) tea.Cmd {
	if s == cmp.Or(m.shape, "default") {
		return nil
	}

	m.shape = s

	return tea.Raw(passthrough(ansi.SetPointerShape(s)))
}
