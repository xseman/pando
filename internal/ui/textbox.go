package ui

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// textBox is a one-line text input that edits as a file does, VS Code's
// input box: bubbles' textinput with a selection, the editor's words and its
// clipboard keys. Update and View take the place of the input's own.
type textBox struct {
	textinput.Model

	selected bool // its value is selected from anchor to the caret: a key or a paste replaces it, a move drops it
	anchor   int  // the rune the selection started at
}

func newTextBox() textBox {
	return textBox{Model: textinput.New()}
}

// Update is the input's own, a key or a paste meeting the selection first.
func (b *textBox) Update(msg tea.Msg) tea.Cmd {
	before, at := b.Value(), b.Position()

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if cmd, ok := b.editKey(msg); ok {
			return cmd
		}

	case tea.PasteMsg:
		b.deleteSelection()
	}

	var cmd tea.Cmd

	b.Model, cmd = b.Model.Update(msg)
	if b.Value() != before || b.Position() != at { // a key of the input's own drops the selection
		b.selected = false
	}

	return cmd
}

// SetValue is the input's own: a value set under a selection ends it.
func (b *textBox) SetValue(s string) {
	b.selected = false
	b.Model.SetValue(s)
}

// SetWidth is the input's own, with the caret in view: the input scrolls to it
// only as it moves, by the width it had then.
func (b *textBox) SetWidth(w int) {
	if w == b.Width() {
		return
	}

	at := b.Position()

	b.Model.SetWidth(w)
	b.CursorEnd()
	b.SetCursor(at)
}

// Blur takes the keyboard from the input, and its selection with it.
func (b *textBox) Blur() {
	b.selected = false
	b.Model.Blur()
}

// selection is the runes of the input that are selected, a up to z.
func (b *textBox) selection() (a, z int, ok bool) {
	if !b.selected {
		return 0, 0, false
	}

	// The anchor is kept in the value: its owner may set a shorter one under it.
	a, z = min(b.anchor, len([]rune(b.Value()))), b.Position()
	if a > z {
		a, z = z, a
	}

	return a, z, a < z
}

// selectedText is the selection to copy: none of a password's.
func (b *textBox) selectedText() string {
	a, z, ok := b.selection()
	if !ok || b.EchoMode != textinput.EchoNormal {
		return ""
	}

	value := []rune(b.Value())

	return string(value[a:z])
}

// deleteSelection takes the selected runes out and leaves the caret where
// they were.
func (b *textBox) deleteSelection() {
	a, z, ok := b.selection()
	b.selected = false

	if !ok {
		return
	}

	value := []rune(b.Value())
	b.SetValue(string(value[:a]) + string(value[z:]))
	b.SetCursor(a)
}

// editKey is a file's keys in the input: shift with a move selects, ctrl goes
// by the editor's words, ⌃a selects all, ⌃c copies the selection, ⌃x cuts it,
// ⌃v pastes, and a key typed over a selection replaces it. ok is false for a
// key the input handles itself.
func (b *textBox) editKey(k tea.KeyPressMsg) (tea.Cmd, bool) {
	value, at := []rune(b.Value()), b.Position()
	a, z, selected := b.selection()

	switch k.String() {
	case "ctrl+a":
		b.anchor, b.selected = 0, true
		b.CursorEnd()

		return nil, true

	case "ctrl+v": // the input's own would read the clipboard with a tool of its own
		return pasteClipboard, true

	case "ctrl+c", "ctrl+x":
		text := b.selectedText()
		if text == "" {
			return nil, true
		}

		if k.String() == "ctrl+x" {
			b.deleteSelection()
		}

		return setClipboard(text, ""), true

	case "left":
		if selected {
			b.moveTo(a)
			return nil, true
		}

	case "right":
		if selected {
			b.moveTo(z)
			return nil, true
		}

	case "backspace", "delete":
		if selected {
			b.deleteSelection()
			return nil, true
		}
	}

	if selected && k.Text != "" { // typed over: the input puts it where the selection was
		b.deleteSelection()
		return nil, false
	}

	to, ctrl := -1, k.Mod&tea.ModCtrl != 0

	switch k.Code {
	case tea.KeyLeft:
		to = ifElse(ctrl, wordBefore(value, at), max(at-1, 0))
	case tea.KeyRight:
		to = ifElse(ctrl, wordAfter(value, at), min(at+1, len(value)))
	case tea.KeyHome:
		to = 0
	case tea.KeyEnd:
		to = len(value)
	}

	switch {
	case to < 0 || k.Mod&^(tea.ModShift|tea.ModCtrl) != 0: // not a move, or alt's, the input's own
		return nil, false
	case k.Mod&tea.ModShift == 0:
		b.moveTo(to)
		return nil, true

	case !b.selected:
		b.anchor, b.selected = at, true
	}

	b.SetCursor(to)

	return nil, true
}

// moveTo puts the caret at rune i and drops the selection.
func (b *textBox) moveTo(i int) {
	b.selected = false
	b.SetCursor(i)
}

// cells is how wide the input draws its runes a up to z.
func (b *textBox) cells(a, z int) int {
	if b.EchoMode != textinput.EchoNormal {
		return z - a
	}

	value := []rune(b.Value())

	return ansi.StringWidth(string(value[a:z]))
}

// caretCell is the cell of the view the caret stands at. The input does not
// say how far it has scrolled, so a click is counted from here. Without the
// keyboard it draws no caret: its value is taken to start the view.
func (b *textBox) caretCell() int {
	row := realCaret(b.Model.View())
	if mark := strings.Index(row, caretMark); mark >= 0 {
		return ansi.StringWidth(row[:mark])
	}

	return ansi.StringWidth(b.Prompt) + b.cells(0, b.Position())
}

// View is the input's own with the selection in the editor's selection
// color. A view with one has the terminal's caret already, as realCaret
// leaves it: the caret stands at one end of the selection, whose cells are
// counted from it.
func (b *textBox) View() string {
	view := b.Model.View()

	a, z, ok := b.selection()
	if !ok {
		return view
	}

	row := realCaret(view)

	mark := strings.Index(row, caretMark)
	if mark < 0 {
		return view
	}

	at, cx := b.Position(), ansi.StringWidth(row[:mark])
	plain := row[:mark] + row[mark+len(caretMark):]
	w := ansi.StringWidth(plain)
	x0 := max(cx-b.cells(a, at), ansi.StringWidth(b.Prompt))
	x1 := min(cx+b.cells(at, z), w)

	text := ansi.Strip(ansi.Cut(plain, x0, x1))
	painted := style{}.Background(pal.textSelBg).Render(text)

	left, right := ansi.Cut(plain, 0, x0)+ansi.ResetStyle, ansi.Cut(plain, x1, w) // the reset ends what the cut carries over
	if at == a {
		return left + caretMark + painted + right
	}

	return left + painted + caretMark + right
}

// line is the view in w cells, its caret the terminal's, of a box whose text
// has no style (modalInput). While that is no more than what was typed, the
// input does not draw it: it would style each piece apart.
func (b *textBox) line(w int) caretRow {
	v, lead := b.Value(), strWidth(b.Prompt)

	typed := b.Focused() && !b.selected && !b.ShowSuggestions && b.EchoMode == textinput.EchoNormal
	if typed && (v != "" || b.Placeholder == "") && isASCII(v) && len(v) <= min(b.Width(), w-lead) {
		return caretRow{out: b.Styles().Focused.Prompt.Render(b.Prompt) + v + blank(w-lead-len(v)), at: lead + b.Position()}
	}

	return caretIn(fit(realCaret(b.View()), w))
}

// runeAt is the rune drawn at cell x of the view.
func (b *textBox) runeAt(x int) int {
	at, n, cx := b.Position(), len([]rune(b.Value())), b.caretCell()

	i := at
	if x < cx {
		for i > 0 && cx-b.cells(i, at) > x {
			i--
		}

		return i
	}

	for i < n && cx+b.cells(at, i+1) <= x {
		i++
	}

	return i
}

// click is the nth click in a row on cell x of the view, as one in a file:
// it puts the caret, with shift it selects to there, a double click selects
// the word and a triple one everything.
func (b *textBox) click(x, n int, shift bool) {
	value, at := []rune(b.Value()), b.runeAt(x)

	switch {
	case shift:
		if !b.selected {
			b.anchor, b.selected = b.Position(), true
		}

	case n == 2:
		b.anchor, at = wordSpan(value, at)
		b.selected = true

	case n == 3:
		b.anchor, b.selected, at = 0, true, len(value)

	default: // a drag selects from here
		b.anchor, b.selected = at, true
	}

	b.SetCursor(at)
}

// clickBox is the click being handled landing on cell x of a text box's
// view, and the start of a drag over it: the pointer's motion selects until
// the button is let go.
func (m *Model) clickBox(b *textBox, x int) {
	mo := m.pointer
	if mo.Button != tea.MouseLeft {
		return
	}

	n := m.clicks.count(mo.X, mo.Y)
	b.click(x, n, mo.Mod&tea.ModShift != 0)

	m.boxDrag = nil
	if n == 1 {
		m.boxDrag = &boxDrag{box: b, x0: mo.X - x}
	}
}

// dragBox is the pointer moving with the button held after clickBox: the
// box selects to the cell under it. Anything else ends the drag and is not
// the box's.
func (m *Model) dragBox(msg tea.MouseMsg) bool {
	d := m.boxDrag
	if d == nil {
		return false
	}

	if _, move := msg.(tea.MouseMotionMsg); move && msg.Mouse().Button == tea.MouseLeft {
		d.box.SetCursor(d.box.runeAt(msg.Mouse().X - d.x0))
		return true
	}

	m.boxDrag = nil

	return false
}

// boxDrag is a drag over a text box, x0 the pointer's column at the first
// cell of its view.
type boxDrag struct {
	box *textBox
	x0  int
}

// boxStyles keep a box's text in its color without the keyboard, as VS
// Code's inputs do: bubbles' turns ANSI 7, unreadable on a light theme. The
// placeholder takes input.placeholderForeground's, as inputStyles gives it.
func boxStyles(st textinput.Styles) textinput.Styles {
	st.Blurred.Text = st.Focused.Text
	st.Focused.Placeholder, st.Blurred.Placeholder = fg(pal.descFg).lip(), fg(pal.descFg).lip()
	st.Cursor.Color = nil // the text's: ANSI 7 is near white on a light theme
	st.Focused.Prompt, st.Blurred.Prompt = plain.lip(), plain.lip()

	return st
}
