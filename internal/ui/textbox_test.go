package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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
			m.side, m.focus = viewFiles, onSide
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
			m.focus, m.term.id, m.term.scr = onMain, "s1", proto.Screen{Lines: make([]string, m.mainH())}
			press(m, "ctrl+f")

			return &m.term.find.input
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

// TestPromptShowsItsEnd: a prompt opened with more than fits shows where the
// typing goes, and still does as the window narrows and widens.
func TestPromptShowsItsEnd(t *testing.T) {
	m := testModelSized(t, 80, 24)
	m.modal = newPrompt("Save As", strings.Repeat("folder/", 12)+"main.go", func(*Model, string) tea.Cmd { return nil })

	for _, w := range []int{80, 40, 120} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 24})

		out := checkWidths(t, m)
		if c := m.View().Cursor; !strings.Contains(out, "/main.go") || c == nil {
			t.Fatalf("%d wide: no end of the value, cursor %+v:\n%s", w, c, out)
		}
	}

	press(m, "home")

	if out := checkWidths(t, m); strings.Contains(out, "/main.go") && !strings.Contains(out, " folder/") {
		t.Fatalf("home shows the start:\n%s", out)
	}
}

// FuzzTextBox types into a text box, a byte a key: its text, caret and
// selection are what a plain string's would be, the caret's cell is the
// caret's rune, and a selection only colors the view.
func FuzzTextBox(f *testing.F) {
	f.Add("foo-bar.go", []byte{0, 0, 2, 2, 8, 4, 10, 5, 9})
	f.Add("漢字 é", []byte{4, 1, 3, 3, 9, 11, 7, 3, 8})

	keys := []tea.Msg{
		tea.KeyPressMsg{Code: tea.KeyLeft},
		tea.KeyPressMsg{Code: tea.KeyRight},
		tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift},
		tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift},
		tea.KeyPressMsg{Code: tea.KeyHome},
		tea.KeyPressMsg{Code: tea.KeyEnd},
		tea.KeyPressMsg{Code: tea.KeyHome, Mod: tea.ModShift},
		tea.KeyPressMsg{Code: tea.KeyEnd, Mod: tea.ModShift},
		tea.KeyPressMsg{Code: 'x', Text: "x"},
		tea.KeyPressMsg{Code: tea.KeyBackspace},
		tea.KeyPressMsg{Code: tea.KeyDelete},
		tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl},
		tea.PasteMsg{Content: "ž漢"},
	}

	f.Fuzz(func(t *testing.T, value string, ops []byte) {
		b := newTextBox()
		b.SetWidth(12)
		b.Focus()
		b.SetValue(value)

		text, at, anchor := []rune(b.Value()), b.Position(), -1

		for _, op := range ops {
			k := int(op) % len(keys)
			b.Update(keys[k])

			a, z := at, at
			if anchor >= 0 {
				a, z = min(at, anchor), max(at, anchor)
			}

			put := func(in string) {
				text = slices.Concat(text[:a], []rune(in), text[z:])
				at, anchor = a+len([]rune(in)), -1
			}

			move := func(to int, shift bool) {
				if shift && anchor < 0 {
					anchor = at
				} else if !shift {
					anchor = -1
				}

				at = max(min(to, len(text)), 0)
			}

			switch {
			case k == 0 && a < z:
				move(a, false)
			case k == 1 && a < z:
				move(z, false)
			case k < 4:
				move(at-1+2*(k%2), k >= 2)
			case k < 8:
				move(k%2*len(text), k >= 6)
			case k == 8:
				put("x")
			case k == 11:
				anchor, at = 0, len(text)
			case k == 12:
				put("ž漢")
			case a < z:
				put("")
			case k == 9:
				a = max(a-1, 0)

				put("")

			default:
				z = min(z+1, len(text))

				put("")
			}

			sel := ""
			if anchor >= 0 {
				sel = string(text[min(at, anchor):max(at, anchor)])
			}

			if b.Value() != string(text) || b.Position() != at || b.selectedText() != sel {
				t.Fatalf("key %v: %q at %d with %q selected, want %q at %d with %q", keys[k], b.Value(), b.Position(), b.selectedText(), string(text), at, sel)
			}

			plain := ansi.Strip(realCaret(b.Model.View()))
			if got := ansi.Strip(realCaret(b.View())); got != plain {
				t.Fatalf("the selection turns %q into %q", plain, got)
			}

			marks := slices.ContainsFunc(text, func(r rune) bool { return ansi.StringWidth(string(r)) == 0 }) // the input counts them apart
			if x := b.caretCell(); x < 0 || !marks && x > ansi.StringWidth(plain) {
				t.Fatalf("the caret is at cell %d of %q", x, plain)
			}
		}
	})
}

// TestTextBoxLine: what line draws by itself is the input's own view, caret
// included.
func TestTextBoxLine(t *testing.T) {
	for _, prompt := range []string{"", "› "} {
		for _, value := range []string{"", "g", "Git: Checkout to", "ten  cells", "seventeen cells..", "žltý", "日本"} {
			for at := range len([]rune(value)) + 1 {
				b := modalInput(prompt)
				b.SetWidth(16)
				b.SetValue(value)
				b.SetCursor(at)

				got, want := b.line(20), caretIn(fit(realCaret(b.View()), 20))
				if d := frameDiff(tea.NewView(got.out), tea.NewView(want.out)); d != "" || got.at != want.at {
					t.Errorf("%q%q, caret at %d: at %d, want %d: %s", prompt, value, at, got.at, want.at, d)
				}
			}
		}
	}
}
