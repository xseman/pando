package ui

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// farLine is a prompt in a host's session, as claude's or a shell's is: what
// is typed reaches it, and its screen comes, when the test says.
type farLine struct {
	t       *testing.T
	m       *Model
	id      string
	text    []rune // its line, the caret in it, and what it suggests after it
	at      int
	hint    string
	silent  bool              // it shows nothing of what is typed, as at a password
	pending []tea.KeyPressMsg // typed and not there yet
}

func newFarLine(t *testing.T, id, text string) *farLine {
	t.Helper()

	m := testModelSized(t, 140, 20)
	m.inputs = make(chan proto.InputParams, 4096) // no daemon reads them
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: id, Workspace: m.ws, Agent: "shell"}, Status: "idle"})
	m.sess, m.focus = id, onMain

	f := &farLine{t: t, m: m, id: id, text: []rune(text), at: len([]rune(text))}
	f.arrive(0)

	return f
}

func (f *farLine) press(keys ...string) {
	for _, k := range keys {
		f.m.Update(keyMsg(k))
		f.pending = append(f.pending, keyMsg(k))
	}
}

// arrive has the prompt take the next n keys, and the screen it draws then come.
func (f *farLine) arrive(n int) {
	for _, k := range f.pending[:n] {
		f.take(k)
	}

	f.pending = f.pending[n:]
	f.come(f.screen())
}

func (f *farLine) come(scr proto.Screen) {
	f.m.Update(screenMsg{id: f.id, scr: scr, seq: f.m.term.seq})
}

func (f *farLine) take(k tea.KeyPressMsg) {
	switch s := k.String(); {
	case f.silent:
	case s == "enter":
		f.text, f.at = nil, 0
	case s == "left":
		f.at = max(f.at-1, 0)
	case s == "backspace" && f.at > 0:
		f.text = slices.Delete(f.text, f.at-1, f.at)
		f.at--

	case k.Text != "":
		f.text = slices.Insert(f.text, f.at, []rune(k.Text)...)
		f.at += len([]rune(k.Text))
	}
}

func (f *farLine) screen() proto.Screen {
	scr := proto.Screen{Lines: make([]string, f.m.mainH()), CursorX: 2 + f.at, CursorY: 3, CursorVisible: true, Cols: f.m.mainW() - 1}
	scr.Lines[3] = strings.TrimRight("\x1b[1m❯\x1b[m "+string(f.text), " ") // as the emulator renders a line

	if f.hint != "" && f.at == len(f.text) {
		scr.Lines[3] = "\x1b[1m❯\x1b[m " + string(f.text) + "\x1b[90m" + f.hint + "\x1b[m"
	}

	return scr
}

// shows fails unless the prompt on this machine's screen reads want, | the cursor.
func (f *farLine) shows(want, when string) {
	f.t.Helper()

	scr := f.m.term.scr
	row := []rune(ansi.Strip(scr.Lines[scr.CursorY]) + strings.Repeat(" ", scr.CursorX))

	got := strings.TrimRight(string(row[:scr.CursorX])+"|"+string(row[scr.CursorX:]), " ")
	if got != "❯ "+want {
		f.t.Fatalf("%s: it shows %q, want %q", when, got, "❯ "+want)
	}
}

// TestEcho types at a host's prompt: the first character shows when it is back,
// the ones after it at once, on every screen that comes before them. After a
// key that is no character the prompt has to show the next one first again.
func TestEcho(t *testing.T) {
	f := newFarLine(t, "box:s1", "")

	f.press("h")
	f.shows("|", "the first character")
	f.arrive(1)
	f.shows("h|", "once it is back")

	was := f.m.View().Cursor.X

	f.press("e", "ľ")
	f.shows("heľ|", "the next ones")

	if body, x := ansi.Strip(checkWidths(t, f.m)), f.m.View().Cursor.X; !strings.Contains(body, "❯ heľ ") || x != was+2 {
		t.Fatalf("the frame's cursor went from %d to %d in\n%s", was, x, body)
	}

	f.arrive(0)
	f.shows("heľ|", "a screen from before them")
	f.arrive(1)
	f.shows("heľ|", "a screen with the first of them")

	f.press("backspace", "l")
	f.shows("hel|", "a character put right")
	f.arrive(1)
	f.shows("hel|", "a screen with the wrong one")
	f.arrive(2)
	f.shows("hel|", "a screen with the right one")

	f.press("p", "enter", "x")
	f.shows("help|", "after enter")
	f.arrive(3)
	f.shows("x|", "the next prompt")
	f.press("y")
	f.shows("x|", "the first character seen there")
	f.arrive(1)
	f.press("z")
	f.shows("xyz|", "typing there")
}

// TestEchoTakenBack: what the prompt does not show after all goes with the
// screen that says so, or without one after a while, and the next character
// waits again.
func TestEchoTakenBack(t *testing.T) {
	f := newFarLine(t, "box:s1", "")

	f.press("h")
	f.arrive(1)

	f.silent = true
	f.press("x")
	f.shows("hx|", "a character the prompt drops")
	f.arrive(1)

	f.m.Update(echoMsg{f.id, 1})
	f.shows("hx|", "the wait of the one before it is over")
	f.m.Update(echoMsg{f.id, 2})
	f.shows("h|", "its own is over")

	f.press("s", "3", "enter")
	f.shows("h|", "a password")
	f.arrive(3)
	f.shows("h|", "a password there")

	f.silent = false
	f.press("i")
	f.arrive(1)
	f.press("!")
	f.shows("hi!|", "typing again")

	f.text, f.at = []rune("/history"), 8
	f.arrive(0)
	f.shows("/history|", "a prompt that changed by itself")
	f.press("x")
	f.shows("/history|", "the first character after it")
	f.arrive(2)

	menu := f.screen()
	menu.CursorVisible = false

	f.come(menu)
	f.press("y")
	f.shows("/history!x|", "a menu without a cursor")

	f = newFarLine(t, "box:s1", "")
	f.press("h")
	f.arrive(1)
	f.press("i")
	f.id, f.m.sess = "box:s2", "box:s2" // as the Terminal panel goes to its next shell
	f.come(f.screen())
	f.shows("h|", "another shell with the same line")
}

// TestEchoWhere: in the middle of a line the rest moves over, what is suggested
// gives way, held space shows once, and neither the last column, a backspace
// over what pando saw nobody type nor a session of this machine is drawn ahead.
func TestEchoWhere(t *testing.T) {
	f := newFarLine(t, "box:s1", "say world")

	f.press("left", "left", "left", "left", "left")
	f.arrive(5)
	f.press("X")
	f.arrive(1)
	f.press("Y")
	f.shows("say XY|world", "in the middle")
	f.press("backspace")
	f.shows("say X|world", "back in the middle")

	f = newFarLine(t, "box:s1", "sa")
	f.press("y")
	f.arrive(1)

	box := f.screen()
	box.Lines[3] += "    \x1b[2m│\x1b[m"

	f.come(box)
	f.press("s")
	f.shows("says|   │", "in a box")

	f = newFarLine(t, "box:s1", "git")
	f.hint = " status"

	f.press(" ")
	f.hint = "status"
	f.arrive(1)
	f.press("s")
	f.shows("git s|tatus", "along a suggestion")
	f.press("h")
	f.shows("git sh|atus", "off it")

	f = newFarLine(t, "box:s1", "say")
	f.press("s")
	f.arrive(1)
	f.press("backspace", "backspace")
	f.shows("say|", "back over what was there before")

	f.press("enter", "s")
	f.arrive(4)
	f.press("o", " ", " ", " ")
	f.shows("s|", "the first character after it")
	f.arrive(4)
	f.press("o")
	f.arrive(1)
	f.press("k", " ", " ", " ")
	f.shows("so   ok |", "space held down")

	f = newFarLine(t, "box:s1", "")
	f.text = slices.Repeat([]rune("a"), f.screen().Cols-4)
	f.at = len(f.text)
	f.arrive(0)
	f.press("b")
	f.arrive(1)
	f.press("c")
	f.shows(string(f.text)+"|", "in the last column")

	f = newFarLine(t, "s9", "")
	f.press("h")
	f.arrive(1)
	f.press("i")
	f.shows("h|", "a session of this machine")
}

// TestEchoKeepsUp types at random, with every screen as late as it likes: what
// shows is always what the prompt has once it all got there.
func TestEchoKeepsUp(t *testing.T) {
	for seed := range uint64(60) {
		rng := rand.New(rand.NewPCG(seed, 7))

		f := newFarLine(t, "box:s1", []string{"", "more words"}[seed%2])
		for range rng.IntN(len(f.text) + 1) {
			f.press("left")
		}

		f.arrive(len(f.pending))
		f.press("t")
		f.arrive(1)

		for typed, last := 1, "t"; len(f.text) < 60 && typed > 0; {
			if rng.IntN(3) == 0 {
				f.arrive(rng.IntN(len(f.pending) + 1))
			} else {
				k := string("etaoin shrdlu"[rng.IntN(13)])
				if rng.IntN(5) == 0 && typed > 1 {
					k = "backspace"
				} else if k == " " && (last == " " || last == "backspace") { // held down, for all pando knows
					k = "x"
				}

				f.press(k)
				last, typed = k, typed+ifElse(k == "backspace", -1, 1)
			}

			end := *f
			end.text = slices.Clone(f.text)

			for _, k := range f.pending {
				end.take(k)
			}

			f.shows(string(end.text[:end.at])+"|"+strings.TrimRight(string(end.text[end.at:]), " "), "seed "+string('0'+rune(seed%10)))
		}
	}
}

// FuzzEchoRow: a row is its cells again, and typing and taking back change the
// text at the cursor alone, losing none of the row's escapes.
func FuzzEchoRow(f *testing.F) {
	f.Add("\x1b[1m❯\x1b[m say world", uint8(6))
	f.Add("\x1b[1m❯\x1b[m git \x1b[90mstatus\x1b[m", uint8(6))
	f.Add("> \x1b[34mg\x1b[m", uint8(3))
	f.Add("│ 漢字  │", uint8(4))
	f.Add("", uint8(9))

	join := func(row []cell, part func(cell) string) string {
		var b strings.Builder
		for _, c := range row {
			b.WriteString(part(c))
		}

		return b.String()
	}
	escapes := func(row []cell) string { return join(row, func(c cell) string { return c.esc }) }
	text := func(row []cell) string { return join(row, func(c cell) string { return c.text }) }

	f.Fuzz(func(t *testing.T, line string, at uint8) {
		back := join(lineCells(line, 0), func(c cell) string { return c.esc + c.text })
		if got := strings.TrimSuffix(back, " "); got != strings.TrimSuffix(line, " ") {
			t.Fatalf("%q came back as %q", line, got)
		}

		x := int(at)
		row := lineCells(line, x)
		in := insert(slices.Clone(row), x, "a")

		if text(in[:x+1]) != text(row[:x])+"a" || escapes(in) != escapes(row) || len(in) > len(row)+1 {
			t.Fatalf("a at %d of %q: %q", x, line, in)
		}

		if x > 0 && escapes(erase(slices.Clone(row), x)) != escapes(row) {
			t.Fatalf("back from %d of %q: %q", x, line, erase(slices.Clone(row), x))
		}

		out := erase(slices.Clone(in), x+1)
		if text(out[:x]) != text(row[:x]) || escapes(out) != escapes(row) {
			t.Fatalf("and taken back: %q", out)
		}

		if chars := func(row []cell) string { return strings.ReplaceAll(text(row), " ", "") }; row[x].esc == "" && chars(out) != chars(row) {
			t.Fatalf("typed into %q and taken back it is %q", text(row), text(out))
		}
	})
}
