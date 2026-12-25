package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestPointerShape(t *testing.T) {
	m := barModel(t)

	x, y := at(t, m, "README.md")
	click(m, x, y, tea.MouseLeft)
	checkWidths(t, m)

	pointAt(m, m.mainX()+3, m.mainY()+m.barH)

	if m.shape != "text" {
		t.Errorf("over a file's text: %q", m.shape)
	}

	_, c := m.layout()
	pointAt(m, c.x, 10)

	if m.shape != "ew-resize" {
		t.Errorf("over the panel's edge: %q", m.shape)
	}

	x, y = at(t, m, "Sessions")
	pointAt(m, x, y)
	checkWidths(t, m)
	m.Update(tipWakeMsg{})

	if m.shape != "pointer" {
		t.Errorf("over a tab: %q", m.shape)
	}

	m.Update(tea.BlurMsg{})

	if m.shape != "default" {
		t.Errorf("the window left: %q", m.shape)
	}
}
