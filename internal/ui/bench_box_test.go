package ui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// What moving about in a box over the screen costs, and in Settings: every
// key, wheel notch and mouse motion with its frame.

// wideFiles are n long paths, most of them with characters outside ASCII and
// two cells wide.
func wideFiles(n int) []string {
	files := make([]string, n)
	for i := range files {
		files[i] = fmt.Sprintf("balíky/Balík%03d/zdrojové súbory/日本語の部品/a-rather-long-folder-name-%02d/Widget%04d_príliš žltý.tsx", i/200, i/20%10, i)
	}

	return files
}

// quickOver is benchModel with quick open over files on tab.
func quickOver(tb testing.TB, files []string, tab int) *Model {
	tb.Helper()

	m := benchModel(tb)
	m.quickOpen(indexMsg{ws: m.ws, files: files}, tab)
	_ = m.View()

	return m
}

// steps runs each message of msgs in turn, its frame drawn.
func steps(b *testing.B, m *Model, msgs ...tea.Msg) {
	b.Helper()
	b.ReportAllocs()

	for b.Loop() {
		for _, msg := range msgs {
			m.Update(msg)
			_ = m.View()
		}
	}
}

// keyMsgs are the presses of keys.
func keyMsgs(keys ...string) []tea.Msg {
	out := make([]tea.Msg, len(keys))
	for i, k := range keys {
		out[i] = keyMsg(k)
	}

	return out
}

// BenchmarkQuickOpenQuery types a file's name a letter at a time and takes it
// back the same way, over few files, many, and long wide ones.
func BenchmarkQuickOpenQuery(b *testing.B) {
	for _, c := range []struct {
		name  string
		files []string
	}{
		{"500", benchFiles(500)},
		{"30000", benchFiles(30000)},
		{"200000", benchFiles(200000)},
		{"wide30000", wideFiles(30000)},
	} {
		b.Run(c.name, func(b *testing.B) {
			m := quickOver(b, c.files, qoFiles)

			msgs := keyMsgs("w", "i", "d", "g", "e", "t", "0", "4")
			for range msgs {
				msgs = append(msgs, tea.KeyPressMsg{Code: tea.KeyBackspace})
			}

			steps(b, m, msgs...)
		})
	}
}

// BenchmarkQuickOpenPaste pastes a path and clears it.
func BenchmarkQuickOpenPaste(b *testing.B) {
	m := quickOver(b, benchFiles(30000), qoAll)
	steps(b, m, tea.PasteMsg{Content: "Pkg010/src/components/Sub03"}, keyMsg("ctrl+u"))
}

// BenchmarkQuickOpenMove goes through the files a query found.
func BenchmarkQuickOpenMove(b *testing.B) {
	for _, c := range []struct {
		name string
		msgs func(x, y int) []tea.Msg
	}{
		{"keys", func(int, int) []tea.Msg { return keyMsgs("down", "down", "up", "up") }},
		{"page", func(int, int) []tea.Msg { return keyMsgs("pgdown", "pgdown", "pgup", "pgup") }},
		{"wheel", func(x, y int) []tea.Msg {
			down, up := tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown}, tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelUp}
			return []tea.Msg{down, down, up, up}
		}},
		{"mouse", func(x, y int) []tea.Msg {
			return []tea.Msg{tea.MouseMotionMsg{X: x, Y: y}, tea.MouseMotionMsg{X: x + 1, Y: y}, tea.MouseMotionMsg{X: x, Y: y + 1}, tea.MouseMotionMsg{X: x + 1, Y: y + 1}}
		}},
	} {
		b.Run(c.name, func(b *testing.B) {
			m := quickOver(b, benchFiles(30000), qoFiles)
			press(m, "w", "i", "d")

			x, y, _, _, _ := m.modal.rect(m)
			steps(b, m, c.msgs(x+5, y+6)...)
		})
	}
}

// BenchmarkQuickOpenTabs goes round quick open's tabs with a query typed.
func BenchmarkQuickOpenTabs(b *testing.B) {
	m := quickOver(b, benchFiles(30000), qoAll)
	press(m, "w", "i", "d")
	steps(b, m, keyMsgs("tab", "tab", "tab", "tab", "tab")...)
}

// BenchmarkQuickOpenSessions types into the Sessions tab over 75 sessions in
// 120 worktrees.
func BenchmarkQuickOpenSessions(b *testing.B) {
	m := benchModel(b)
	base := m.sessions[0]
	m.wss, m.sessions, m.st.Projects = nil, nil, nil

	for p := range 60 {
		project := fmt.Sprint("/src/p", p)
		m.st.Projects = append(m.st.Projects, project)
		m.wss = append(m.wss, proto.Workspace{Path: project, Project: project, Main: true}, proto.Workspace{Path: project + "-w", Project: project})
	}

	for i := range 75 {
		s := base
		s.ID, s.Name, s.Workspace = fmt.Sprint("s", i), fmt.Sprint("fix the login ", i), m.wss[i*2%len(m.wss)].Path
		m.sessions = append(m.sessions, s)
	}

	m.quickOpen(indexMsg{ws: m.ws, files: benchFiles(20000)}, qoSessions)
	steps(b, m, append(keyMsgs("down", "l", "o"), tea.KeyPressMsg{Code: tea.KeyBackspace}, tea.KeyPressMsg{Code: tea.KeyBackspace})...)
}

// BenchmarkBoxResize resizes the terminal under quick open.
func BenchmarkBoxResize(b *testing.B) {
	m := quickModel(b, qoAll)
	press(m, "w", "i", "d")
	steps(b, m, tea.WindowSizeMsg{Width: 218, Height: 55}, tea.WindowSizeMsg{Width: 220, Height: 55})
}

// BenchmarkBoxOpen opens each kind of box over the screen and closes it.
func BenchmarkBoxOpen(b *testing.B) {
	long := make([]item, 5000)
	for i := range long {
		long[i] = item{label: fmt.Sprintf("feature/branch-%04d", i), hint: "2 days ago", detail: "a commit's subject", run: func(*Model) tea.Cmd { return nil }}
	}

	for _, c := range []struct {
		name string
		open func(m *Model)
	}{
		{"menu", func(m *Model) { m.menuOf(m.ag.items(m), 60, 10) }},
		{"picker", func(m *Model) { m.modal = newPicker("Checkout", long) }},
		{"prompt", func(m *Model) { m.modal = newPrompt("Rename", "a name", nil) }},
		{"help", func(m *Model) { m.modal = m.helpModal() }},
		{"dialog", func(m *Model) { m.confirmQuit() }},
	} {
		b.Run(c.name, func(b *testing.B) {
			m := benchModel(b)

			b.ReportAllocs()

			for b.Loop() {
				c.open(m)
				_ = m.View()

				m.Update(keyMsg("esc"))
				_ = m.View()
			}
		})
	}
}

// BenchmarkBoxMove moves in the boxes that are no picker: down a menu, along
// a dialog's buttons, down the menu of keys.
func BenchmarkBoxMove(b *testing.B) {
	b.Run("menu", func(b *testing.B) {
		m := benchModel(b)
		m.menuOf(m.ag.items(m), 60, 10)
		steps(b, m, keyMsgs("down", "up")...)
	})

	b.Run("dialog", func(b *testing.B) {
		m := benchModel(b)
		m.confirmQuit()
		steps(b, m, keyMsgs("left", "right")...)
	})

	b.Run("help", func(b *testing.B) {
		m := benchModel(b)
		m.modal = m.helpModal()
		steps(b, m, keyMsgs("down", "up")...)
	})
}

// BenchmarkMenuBar opens the first menu of the row on top, goes along the row
// and shuts it.
func BenchmarkMenuBar(b *testing.B) {
	m := benchModel(b)
	m.st.Settings.Menu, m.focus = menuRow, onSide
	m.fitBar()
	steps(b, m, keyMsgs("f10", "right", "right", "right", "down", "right", "esc")...)
}

// BenchmarkMenuBeside opens the menu that lists the others, the menu of its
// first row beside it, and goes from row to row by the mouse.
func BenchmarkMenuBeside(b *testing.B) {
	m := benchModel(b)
	m.focus = onSide
	press(m, "f10")

	if m.modal == nil {
		b.Fatal("f10 opened no menu")
	}

	x, y, _, _, _ := m.modal.rect(m)
	steps(b, m, tea.MouseMotionMsg{X: x + 2, Y: y + 1}, tea.MouseMotionMsg{X: x + 2, Y: y + 2}, tea.MouseMotionMsg{X: x + 2, Y: y + 3})
}

// BenchmarkSettings is the Settings page: its rows by the keyboard and the
// mouse, its sections, its search and a value changed.
func BenchmarkSettings(b *testing.B) {
	back := tea.KeyPressMsg{Code: tea.KeyBackspace}

	for _, c := range []struct {
		name string
		msgs func(m *Model) []tea.Msg
	}{
		{"cursor", func(*Model) []tea.Msg { return keyMsgs("down", "up") }},
		{"hover", func(m *Model) []tea.Msg {
			return []tea.Msg{tea.MouseMotionMsg{X: m.mainX() + 9, Y: m.mainY() + 4}, tea.MouseMotionMsg{X: m.mainX() + 9, Y: m.mainY() + 5}}
		}},
		{"sections", func(*Model) []tea.Msg { return keyMsgs("tab", "shift+tab") }},
		{"search", func(*Model) []tea.Msg { return append(keyMsgs("/", "s", "i"), back, back) }},
		{"drop", func(*Model) []tea.Msg { return keyMsgs("home", "enter", "down", "esc") }},
		{"change", func(*Model) []tea.Msg { return keyMsgs("home", "down", "right") }},
	} {
		b.Run(c.name, func(b *testing.B) {
			m := benchModel(b)
			press(m, "ctrl+,")

			if !m.showsPage(pvSettings) {
				b.Fatal("no Settings on screen")
			}

			press(m, "tab", "tab", "tab")
			steps(b, m, c.msgs(m)...)
		})
	}
}
