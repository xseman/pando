package ui

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/proto"
)

// answer feeds the widget of t the text session.read would return for the
// search its last key asked for.
func answer(m *Model, t *term, move int, lines []string) {
	m.Update(termTextMsg{t: t, id: t.id, seq: t.find.seq, lines: lines, move: move})
}

// TestTerminalFind is VS Code's terminal find over a session: ⌃f opens the
// widget and keeps the keys from the shell, the query searches the
// scrollback and the screen, ⏎ walks up toward older output and ⇧⏎ down,
// the terminal scrolls to a match out of view, and esc closes it.
func TestTerminalFind(t *testing.T) {
	m := testModel(t)
	m.switchSession("s1")
	m.focus = onMain

	h := m.mainH()
	screen := make([]string, h)
	screen[2] = "build error: missing ;"
	m.term.id = "s1"
	m.term.scr = proto.Screen{Lines: screen, Scrollback: 100}

	text := make([]string, 0, 100+h)

	for i := range 100 {
		line := fmt.Sprintf("line %d", i)
		if i == 10 || i == 50 {
			line = "an Error at " + line
		}

		text = append(text, line)
	}

	text = append(text, screen...)

	press(m, "ctrl+f")

	if !m.term.find.on || !m.term.find.editing || m.keyContext() != ctxInput {
		t.Fatalf("⌃f opens the widget with the keyboard: on %v editing %v", m.term.find.on, m.term.find.editing)
	}

	press(m, "e", "r", "r")

	select {
	case in := <-m.inputs:
		t.Fatalf("the query's keys reached the shell: %+v", in)
	default:
	}

	answer(m, &m.term, 2, text)

	if f := &m.term.find; len(f.hits) != 3 || f.hit != 2 || m.term.scroll != 0 {
		t.Fatalf("a new query selects the newest match, on screen: %d hits, hit %d, scroll %d", len(f.hits), f.hit, m.term.scroll)
	}

	view := checkWidths(t, m)
	if !strings.Contains(view, "3 of 3") || !strings.Contains(m.View().Content, bgParams(pal.findHitBg)) {
		t.Fatal("the widget counts the matches and the one on screen is painted")
	}

	press(m, "enter")
	answer(m, &m.term, -1, text)

	if f := &m.term.find; f.hit != 1 || m.term.scroll != 100-(50-h/2) {
		t.Fatalf("⏎ goes up to the older match and scrolls it to the middle: hit %d, scroll %d", f.hit, m.term.scroll)
	}

	press(m, "enter")
	answer(m, &m.term, -1, text)
	press(m, "enter")
	answer(m, &m.term, -1, text)

	if m.term.find.hit != 2 {
		t.Fatalf("⏎ past the oldest wraps to the newest: hit %d", m.term.find.hit)
	}

	press(m, "shift+enter")
	answer(m, &m.term, 1, text)

	if m.term.find.hit != 0 {
		t.Fatalf("⇧⏎ past the newest wraps to the oldest: hit %d", m.term.find.hit)
	}

	more := slices.Concat(text, []string{"fresh error"})
	answer(m, &m.term, 0, more) // a screen update searched again

	if f := &m.term.find; len(f.hits) != 4 || f.hit != 0 {
		t.Fatalf("new output adds its matches and keeps the selection: %d hits, hit %d", len(f.hits), f.hit)
	}

	press(m, "alt+c")
	answer(m, &m.term, 2, more)

	if f := &m.term.find; !f.caseSens || len(f.hits) != 2 {
		t.Fatalf("match case drops the Error lines: %v, %d hits", f.caseSens, len(f.hits))
	}

	// A click on the terminal gives the keys back to the shell with the
	// matches still painted; esc then closes the widget, the next reaches the app.
	x, y0 := m.mainX()+2, m.mainY()
	m.Update(tea.MouseClickMsg{X: x, Y: y0 + 5, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: x, Y: y0 + 5, Button: tea.MouseLeft})

	if !m.term.find.on || m.term.find.editing || m.keyContext() != ctxTerminal {
		t.Fatalf("a click on the terminal leaves the widget open: on %v editing %v", m.term.find.on, m.term.find.editing)
	}

	press(m, "esc")

	if m.term.find.on || m.term.find.hits != nil {
		t.Fatal("esc closes the widget and its highlights")
	}

	press(m, "esc")

	select {
	case in := <-m.inputs:
		if len(in.Keys) != 1 || in.Keys[0].Code != tea.KeyEscape {
			t.Fatalf("the next esc is the app's: %+v", in)
		}

	case <-time.After(time.Second):
		t.Fatal("the next esc is the app's")
	}
}

// TestTerminalFindWidget clicks the widget over the Terminal panel: its
// buttons toggle and close, and it stays inside the panel's width.
func TestTerminalFindWidget(t *testing.T) {
	m := testModel(t)
	drainInputs(m)

	m.tv.id = "t1"
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "t1", Workspace: m.ws, Agent: termAgent}, Status: "idle"})
	m.st.TermH = 10
	m.setTermOpen(true)
	m.focus = onPanel

	w, h := m.termBody()
	m.tv.term.id = "t1"
	m.tv.scr = proto.Screen{Lines: make([]string, h)}

	press(m, "ctrl+f")

	if !m.tv.find.on {
		t.Fatal("⌃f in the Terminal opens its widget")
	}

	checkWidths(t, m)

	x0, bw, ok := m.tv.findRect(w, h)
	if !ok {
		t.Fatalf("the widget fits a panel %dx%d", w, h)
	}

	_, acts := m.tv.findActs(m.tv.id, bw)
	in := m.panelInner()

	m.Update(tea.MouseClickMsg{X: in.x + x0 + acts[1].x, Y: in.y + 1, Button: tea.MouseLeft})

	if !m.tv.find.word {
		t.Fatal("the whole word button toggles")
	}

	m.Update(tea.MouseClickMsg{X: in.x + x0 + acts[5].x, Y: in.y + 1, Button: tea.MouseLeft})

	if m.tv.find.on {
		t.Fatal("the close button closes the widget")
	}
}

// FuzzTermFind: each match found in a terminal's text covers the cells of what
// was searched for, and coloring them leaves the text as it is.
func FuzzTermFind(f *testing.F) {
	f.Add("$ go test\nok  漢字 ok\n", "ok")
	f.Add("é é", "é")

	f.Fuzz(func(t *testing.T, text, find string) {
		if find == "" || !utf8.ValidString(text) || !utf8.ValidString(find) || strings.ContainsFunc(text+find, func(r rune) bool { return r != '\n' && !unicode.IsPrint(r) || r == utf8.RuneError }) || strings.Contains(find, "\n") {
			return
		}

		tm := &term{id: "s1"}
		tm.find.on, tm.find.caseSens = true, true
		tm.find.input = newTextBox()
		tm.find.input.SetValue(find)

		lines := strings.Split(text, "\n")
		tm.scr = proto.Screen{Lines: lines}
		(&Model{}).onTermText(termTextMsg{t: tm, id: "s1", lines: lines})

		n := 0
		for _, l := range lines {
			n += strings.Count(l, find)
		}

		if len(tm.find.hits) != n {
			t.Fatalf("%d matches of %q in %q, want %d", len(tm.find.hits), find, text, n)
		}

		base := tm.readBase()
		for _, h := range tm.find.hits {
			if w := ansi.StringWidth(find); h.to-h.from != w {
				t.Fatalf("%q takes %d cells, its match %+v", find, w, h)
			}

			l := lines[h.line-base]
			if got := ansi.Strip(paintSpans(l, []cellSpan{{h.from, h.to, pal.findHitBg}}, 0, ansi.StringWidth(l))); got != l {
				t.Fatalf("%q painted reads %q", l, got)
			}
		}
	})
}

// TestTermFindPauses waits before it searches running output again, and not
// for a query typed or a match stepped to.
func TestTermFindPauses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := testModel(t)
		m.term.id = "s1"
		m.term.openFind(m, "s1")
		m.term.find.input.SetValue("err")

		took := func(search tea.Cmd) time.Duration {
			at := time.Now()

			m.Update(search())

			return time.Since(at)
		}

		if d := took(m.term.search(m, "s1", 2)); d != 0 {
			t.Errorf("a typed query waits %v", d)
		}

		if d := took(m.term.findGo(m, "s1", 1)); d != 0 {
			t.Errorf("a step to the next match waits %v", d)
		}

		m.term.find.id = "s1"
		if d := took(m.term.refind(m)); d != refindPause {
			t.Errorf("a search of running output waits %v, want %v", d, refindPause)
		}
	})
}

// TestTermFindSwitched searches the session switched to while a search of the
// one before it, closed since or not, was on its way: a quiet one has no screen
// update to start it.
func TestTermFindSwitched(t *testing.T) {
	for i, err := range []error{nil, errors.New("no such session"), nil} {
		m := testModel(t)
		m.term.id = "s1"
		m.term.openFind(m, "s1")
		m.term.find.input.SetValue("err")
		m.term.find.id = "s1"

		m.term.refind(m)
		m.term.id = "s2"
		_, search := m.Update(termTextMsg{t: &m.term, id: "s1", seq: m.term.find.seq, lines: []string{"err"}, move: i, err: err})

		if search == nil || !m.term.find.busy || len(m.term.find.hits) != 0 {
			t.Fatalf("move %d, %v: no search of s2: busy %v, hits %v", i, err, m.term.find.busy, m.term.find.hits)
		}
	}
}

// TestTermFindKeepsLines searches a text that grows, scrolls, changes in
// place and is searched for something else, and compares the matches kept
// from the search before with those a first search finds.
func TestTermFindKeepsLines(t *testing.T) {
	words := []string{"step", "Step", "STEP", "steps", " ", "世step", "ſtep", "s\u0301tep", "x.ep", "", "─", "ste", "K"}
	queries := []string{"step", "S", "tep", "世", "k", ".", "x.ep", "st.p", "s"}
	rng := rand.New(rand.NewPCG(3, 9))

	text := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			for range rng.IntN(4) {
				out[i] += words[rng.IntN(len(words))]
			}
		}

		return out
	}

	f := termFind{filter: newFind()}
	lines, base := text(50), 0

	for range 2000 {
		switch rng.IntN(5) {
		case 0:
			lines = append(slices.Clone(lines), text(rng.IntN(4))...)
		case 1:
			n := rng.IntN(5)
			lines, base = append(slices.Clone(lines[n:]), text(n)...), base+n

		case 2:
			lines = slices.Clone(lines)
			lines[rng.IntN(len(lines))] = text(1)[0]

		case 3:
			f.input.SetValue(queries[rng.IntN(len(queries))])
			f.caseSens, f.word, f.regex = rng.IntN(3) == 0, rng.IntN(4) == 0, rng.IntN(3) == 0

		case 4:
			f.hits = nil // the widget closed and opened
		}

		f.collect("s", base, lines)

		var want []termHit

		re := matcher(searchOpts{query: f.input.Value(), caseSens: f.caseSens, word: f.word, regex: f.regex})
		for i, line := range lines {
			for _, r := range re.FindAllStringIndex(line, -1) {
				if a := ansi.StringWidth(line[:r[0]]); r[1] > r[0] {
					want = append(want, termHit{base + i, a, a + ansi.StringWidth(line[r[0]:r[1]])})
				}
			}
		}

		if !slices.Equal(f.hits, want) {
			t.Fatalf("query %q %v %v %v:\ngot  %v\nwant %v", f.input.Value(), f.caseSens, f.word, f.regex, f.hits, want)
		}
	}
}
