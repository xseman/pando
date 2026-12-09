package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/db"
	"github.com/xseman/pando/internal/proto"
)

// TestTextBoxesEditAsAFile gives every one-line text box a file's keys and
// mouse, as VS Code's input boxes have them: a click puts the caret under the
// pointer, a double click selects the word, a drag and shift select, and a
// key typed over the selection replaces it.
func TestTextBoxesEditAsAFile(t *testing.T) {
	const value = "foo-bar.go"

	file := func(m *Model) {
		m.pv, m.preview, m.focus = preview{kind: pvFile, path: "x.go", ready: true, lines: []string{"x"}, plain: [][]rune{[]rune("x")}}, true, onMain
	}

	for name, open := range map[string]func(m *Model) *textBox{
		"a list's filter": func(m *Model) *textBox {
			m.focus = m.colOf(viewFiles)
			press(m, "ctrl+f")

			return &m.filters[viewFiles].input
		},
		"Search's query": func(m *Model) *textBox {
			press(m, "ctrl+shift+f")
			return &m.sr.query
		},
		"a file's find": func(m *Model) *textBox {
			file(m)
			press(m, "ctrl+f")

			return &m.pv.find.input
		},
		"a terminal's find": func(m *Model) *textBox {
			m.switchSession("s1")
			m.focus, m.term.id, m.term.scr = onMain, "s1", proto.Screen{Lines: make([]string, m.sessH())}
			press(m, "ctrl+f")

			return &m.term.find.input
		},
		"a table's filter": func(m *Model) *textBox {
			tb := newTable("t", db.DB{}, "", "orders")
			m.pv, m.preview, m.focus = preview{kind: pvTable, tbl: tb, ready: true}, true, onMain
			press(m, "ctrl+f")

			return &tb.where
		},
		"the folder picker's path": func(m *Model) *textBox {
			m.modal = newDirPicker(m, "Add Project", "Add", m.ws, func(*Model, string) tea.Cmd { return nil })
			press(m, "ctrl+a")

			f, ok := m.modal.form.(*dirForm)
			if !ok {
				t.Fatalf("the folder picker's form is a %T", m.modal.form)
			}

			return &f.in
		},
		"the connection form's name": func(m *Model) *textBox {
			f := newConnForm(m, "") // the keyboard on the name
			m.modal = &modal{form: f, x: -1}

			return &f.in[cfName]
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := testModelSized(t, 120, 30)
			in := open(m)
			selected := func() string {
				a, z, _ := in.selection()
				return string([]rune(in.Value())[a:z])
			}

			press(m, strings.Split(value, "")...)

			if got := in.Value(); got != value {
				t.Fatalf("typed %q, the box holds %q", value, got)
			}

			x, y := cellOf(t, m, value)
			click(m, x+4, y, tea.MouseLeft)

			if at := in.Position(); !in.Focused() || at != 4 {
				t.Fatalf("a click on the fifth cell: focused %v, caret at %d", in.Focused(), at)
			}

			m.Update(tea.MouseClickMsg{X: x + 4, Y: y, Button: tea.MouseLeft})

			if got := selected(); got != "bar" {
				t.Fatalf("a double click selects %q, want bar", got)
			}

			m.Update(tea.MouseReleaseMsg{X: x + 4, Y: y, Button: tea.MouseLeft})
			m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
			m.Update(tea.MouseMotionMsg{X: x + 3, Y: y, Button: tea.MouseLeft})

			if got := selected(); got != "oo" {
				t.Fatalf("a drag selects %q, want oo", got)
			}

			m.Update(tea.MouseReleaseMsg{X: x + 3, Y: y, Button: tea.MouseLeft})
			m.Update(tea.MouseMotionMsg{X: x + 8, Y: y})

			if got := selected(); got != "oo" {
				t.Fatalf("the pointer moving after the drag selects %q", got)
			}

			press(m, "end", "ctrl+shift+left")

			if got := selected(); got != "go" {
				t.Fatalf("ctrl+shift+left from the end selects %q, want go", got)
			}

			if !strings.Contains(m.View().Content, bgParams(pal.textSelBg)) {
				t.Fatal("the selection is not painted")
			}

			checkWidths(t, m)
			press(m, "r", "s", "ctrl+a", "x")

			if got := in.Value(); got != "x" {
				t.Fatalf("typed over foo-bar.rs, all selected: %q", got)
			}
		})
	}
}

// cellOf is the screen cell text starts at in the view as drawn.
func cellOf(t *testing.T, m *Model, text string) (x, y int) {
	t.Helper()

	for y, line := range strings.Split(checkWidths(t, m), "\n") {
		if i := strings.Index(line, text); i >= 0 {
			return ansi.StringWidth(line[:i]), y
		}
	}

	t.Fatalf("%q is not on the screen:\n%s", text, checkWidths(t, m))

	return 0, 0
}
