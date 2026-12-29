package ui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// What is typed into a host's session comes back on a screen a trip there and
// back later. So a character is drawn at the session's cursor at once, as mosh
// and VS Code do, and every screen says which of the ones typed it has: the
// rest is drawn onto it, and one with anything else takes them all back.
//
// Only the app knows what a key does. Characters are drawn once one came back
// as typed, up to the next key that is none: not at a password, in a menu or
// for vim's commands.

// echo is what was typed into a host's session ahead of its screen.
type echo struct {
	keys []rune // typed and on no screen yet: characters, and backspace
	own  int    // the characters left of the cursor that came back as typed, which a backspace may take
	row  string // the cursor's row as the last screen had it
	x    int    // the cursor's column there, -1 for none
	n    int    // how many keys were typed ahead so far
	done int    // how many of them a screen settled
}

const backspace = '\x7f'

// echoWait is how long a key typed ahead waits for the screen that has it.
const echoWait = time.Second

// echoMsg comes echoWait after key n was typed ahead into session id.
type echoMsg struct {
	id string
	n  int
}

// typed is the character k types, backspace, or 0 for a key that does
// something else. A wide character is left to the app, which may measure it
// otherwise.
func typed(k tea.Key) rune {
	if k.Code == tea.KeyBackspace && k.Mod == 0 {
		return backspace
	}

	r := []rune(k.Text)
	if len(r) != 1 || loneCells(r[0]) != 1 {
		return 0
	}

	return r[0]
}

// typeAhead draws what k does to session id, as far as that is known.
func (t *term) typeAhead(m *Model, id string, k tea.Key) tea.Cmd {
	e := &t.echo

	if host, _ := proto.SplitHost(id); host == "" || t.id != id {
		return nil
	}

	// ponytail: any other key forgets what is still under way, so a screen from
	// before it takes that back for a trip: 2 of 48 words blinked so on a line
	// of 70 ms, none on one of 18. Keep it until a screen has it if that shows.
	r := typed(k)
	if !e.takes(r, t.scr.Cols) {
		e.keys, e.own = nil, 0
		return nil
	}

	e.keys = append(e.keys, r)
	e.n++

	if e.draw(&t.scr) {
		m.did = m.did.and(frameChange{at: m.spot(t)})
	}

	msg := echoMsg{id, e.n}

	return tea.Tick(echoWait, func(time.Time) tea.Msg { return msg })
}

// takes reports that r goes onto the row as typed, on a screen of cols columns.
// Of blanks only the first does: held down, space is how claude takes dictation.
func (e *echo) takes(r rune, cols int) bool {
	if r == 0 || e.x < 0 {
		return false
	}

	if r == backspace {
		return e.own+grown(e.keys) > 0
	}

	row, x := e.ahead(len(e.keys))

	return x+1 < cols && (r != ' ' || x > 0 && row[x-1].text != " ")
}

// draw puts what was typed ahead on scr, the last screen; false when it is not
// known to show.
func (e *echo) draw(scr *proto.Screen) bool {
	if e.own == 0 || len(e.keys) == 0 {
		return false
	}

	row, x := e.ahead(len(e.keys))

	var b strings.Builder
	for _, c := range row {
		b.WriteString(c.esc + c.text)
	}

	scr.Lines[scr.CursorY], scr.CursorX = b.String(), x

	return true
}

// settle takes the keys off that msg, the next screen, has, and draws the rest
// onto it. With several places to stop at it takes the first: a screen may
// come for anything else that changed there, before any of them.
func (t *term) settle(msg *screenMsg) {
	e, was, scr := &t.echo, t.echo, &msg.scr
	if t.id != msg.id { // the Terminal panel went to another shell
		was = echo{}
	}

	e.keys, e.own, e.x = nil, 0, -1

	if scr.CursorVisible && scr.CursorY < len(scr.Lines) {
		e.row, e.x = scr.Lines[scr.CursorY], scr.CursorX
	}

	for i := 0; i <= len(was.keys) && was.own+len(was.keys) > 0; i++ {
		row, x := was.ahead(i)
		if x != e.x || !slices.EqualFunc(row[:x], lineCells(e.row, x)[:x], func(a, b cell) bool { return a.text == b.text }) {
			continue
		}

		e.keys, e.own = was.keys[i:], was.own+grown(was.keys[:i])

		break
	}

	e.done = e.n - len(e.keys)
	e.draw(scr)
}

// lapse takes back what no screen has had since the key msg is about.
func (t *term) lapse(m *Model, msg echoMsg) {
	e := &t.echo
	if t.id != msg.id || msg.n <= e.done {
		return
	}

	t.scr.Lines[t.scr.CursorY], t.scr.CursorX = e.row, e.x
	e.keys, e.own, e.done = nil, 0, e.n
	m.did = m.did.and(frameChange{at: m.spot(t)})
}

// ahead is the row with the first n of keys typed onto it, and the cursor's
// column there.
func (e *echo) ahead(n int) (row []cell, x int) {
	row, x = lineCells(e.row, e.x), e.x

	for _, k := range e.keys[:n] {
		if k == backspace {
			row = erase(row, x)
			x--
		} else {
			row = insert(row, x, string(k))
			x++
		}
	}

	return row, x
}

// grown is how many characters more keys leave.
func grown(keys []rune) int {
	n := 0
	for _, k := range keys {
		n += ifElse(k == backspace, -1, 1)
	}

	return n
}

// cell is a column of a terminal's row: its character, none for the second
// one of a wide character, and the escapes before it.
type cell struct{ esc, text string }

// lineCells is line as cells, blanks up to column x among them, and one more
// for what ends it.
func lineCells(line string, x int) []cell {
	row := make([]cell, 0, len(line)+1)
	from := 0 // the escapes before the next character

	for i := 0; i < len(line); {
		if line[i] == ansi.ESC {
			i += escLen(line[i:])
			continue
		}

		text, w := ansi.FirstGraphemeCluster(line[i:], ansi.GraphemeWidth)
		row = append(row, cell{line[from:i], text})

		for range w - 1 {
			row = append(row, cell{})
		}

		i += len(text)
		from = i
	}

	row = append(row, cell{esc: line[from:]})
	for len(row) <= x {
		row[len(row)-1].text = " "
		row = append(row, cell{})
	}

	return row
}

// insert types text at column x of row, in the look of what is before it.
func insert(row []cell, x int, text string) []cell {
	if at := room(row, x); at < len(row)-1 { // the blank there gives way
		row[at+1].esc = row[at].esc + row[at+1].esc
		row = slices.Delete(row, at, at+1)
	}

	return slices.Insert(row, x, cell{text: text})
}

// erase takes the character before column x of row away.
func erase(row []cell, x int) []cell {
	at := room(row, x)
	row = slices.Insert(row, at, cell{row[at].esc, " "})
	row[at+1].esc = ""
	row[x].esc = row[x-1].esc + row[x].esc

	return slices.Delete(row, x-1, x)
}

// room is where the text at column x of row ends, which moves as characters
// come and go before it: at two blanks, or at x itself when what is there has
// a look of its own, as a shell's suggestion does.
func room(row []cell, x int) int {
	if row[x].esc != "" {
		return x
	}

	blank := func(i int) bool { return i >= len(row)-1 || row[i].text == " " }
	for x < len(row)-1 && (!blank(x) || !blank(x+1)) {
		x++
	}

	return x
}
