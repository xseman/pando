package ui

import (
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// tabsModel is benchModel with app.go in front of a session's tab and two
// more files'.
func tabsModel(tb testing.TB) *Model {
	tb.Helper()

	m := benchModel(tb)
	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))
	fire(m, m.openFile(filepath.Join(m.ws, "src", "deep", "x.go"), false))
	openApp(tb, m)

	return m
}

// benchFrames draws after each message of turn: what an interaction that
// changes the frame around the panels costs, there and back.
func benchFrames(b *testing.B, m *Model, turn ...tea.Msg) {
	b.Helper()

	was := m.View().Content

	for _, msg := range turn {
		m.Update(msg)

		now := m.View().Content
		if now == was {
			b.Fatalf("%T %v changes nothing on screen", msg, msg)
		}

		was = now
	}

	b.ReportAllocs()

	for b.Loop() {
		for _, msg := range turn {
			m.Update(msg)
			_ = m.View()
		}
	}
}

// BenchmarkFrameHoverTab moves the pointer from one tab to another.
func BenchmarkFrameHoverTab(b *testing.B) {
	m := tabsModel(b)
	tabs := m.editorTabs()
	x, y := m.stripX()+1, m.stripY()

	benchFrames(b, m, tea.MouseMotionMsg{X: x + tabs[0].x, Y: y}, tea.MouseMotionMsg{X: x + tabs[1].x, Y: y})
}

// BenchmarkFrameHoverRow moves the pointer from one row of Files to another.
func BenchmarkFrameHoverRow(b *testing.B) {
	m := tabsModel(b)
	x, y := m.sideRect().x+4, m.bodyTop(viewFiles)

	benchFrames(b, m, tea.MouseMotionMsg{X: x, Y: y + 1}, tea.MouseMotionMsg{X: x, Y: y + 2})
}

// BenchmarkFrameWheel scrolls the file in front down and back up.
func BenchmarkFrameWheel(b *testing.B) {
	m := tabsModel(b)
	wheel := func(button tea.MouseButton) tea.Msg {
		return tea.MouseWheelMsg{X: m.mainX() + 20, Y: 20, Button: button}
	}

	benchFrames(b, m, wheel(tea.MouseWheelDown), wheel(tea.MouseWheelDown), wheel(tea.MouseWheelUp), wheel(tea.MouseWheelUp))
}

// BenchmarkFrameFocus gives the keyboard to the panel on the left and back.
func BenchmarkFrameFocus(b *testing.B) {
	benchFrames(b, tabsModel(b), keyMsg("ctrl+0"), keyMsg("ctrl+1"))
}

// BenchmarkFrameSash drags the line between the left panel and the main area.
func BenchmarkFrameSash(b *testing.B) {
	m := tabsModel(b)
	side, _ := m.layout()

	m.Update(tea.MouseClickMsg{X: side.w - 1, Y: 20, Button: tea.MouseLeft})
	benchFrames(b, m, tea.MouseMotionMsg{X: side.w + 4, Y: 20, Button: tea.MouseLeft}, tea.MouseMotionMsg{X: side.w - 1, Y: 20, Button: tea.MouseLeft})
}

// BenchmarkFrameResize resizes the window by a column.
func BenchmarkFrameResize(b *testing.B) {
	benchFrames(b, tabsModel(b), tea.WindowSizeMsg{Width: 219, Height: 55}, tea.WindowSizeMsg{Width: 220, Height: 55})
}

// BenchmarkFrameGroups moves the cursor of a file in one of four groups.
func BenchmarkFrameGroups(b *testing.B) {
	m := tabsModel(b)

	for _, side := range []int{sideDown, sideDown, sideRight} { // the first group's front tab moves out
		m.stash()
		m.load(m.grid.leaves()[0])
		fire(m, m.splitEditor(side))
	}

	if n := len(m.shownPanes()); n != 4 {
		b.Fatalf("%d groups on screen, want 4", n)
	}

	openApp(b, m)
	benchFrames(b, m, keyMsg("down"), keyMsg("up"))
}

// BenchmarkFrameMessage says something in the status bar.
func BenchmarkFrameMessage(b *testing.B) {
	m := tabsModel(b)

	b.ReportAllocs()

	for b.Loop() {
		m.flash("saved app.go", false)
		_ = m.View()
		m.flash("nothing to save", false)
		_ = m.View()
	}
}
