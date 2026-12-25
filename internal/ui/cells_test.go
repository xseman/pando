package ui

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// TestLoneCells: a rune loneCells knows is as wide as the library says, joins
// neither what stands before nor after it, and no terminal measures it another
// way.
func TestLoneCells(t *testing.T) {
	known := 0

	for r := rune(' '); r <= utf8.MaxRune; r++ {
		cells := loneCells(r)
		if cells == 0 {
			continue
		}

		known++

		s := string(r)
		if ansi.StringWidth(s) != cells || ansi.StringWidth("a"+s+s+"b") != 2+2*cells {
			t.Fatalf("%q %U: %d cells, drawn as %d", s, r, cells, ansi.StringWidth(s))
		}

		if got := wcSafe(s); got != s {
			t.Fatalf("%q %U is not the same to every terminal: %q", s, r, got)
		}

		for _, o := range []string{"a", "é", "©", "Ж", "…", "→", "│", "✔", "値", "か", "가"} {
			for _, s := range []string{s + o, o + s} {
				first, _ := utf8.DecodeRuneInString(s)
				if c, _ := ansi.FirstGraphemeCluster(s, ansi.GraphemeWidth); c != string(first) {
					t.Fatalf("%q %U is one character with %q", s, r, o)
				}
			}
		}
	}

	if known < 30000 {
		t.Fatalf("%d characters", known)
	}
}

// TestControlCharacterTakesNoCell: a terminal draws none, so the text after
// one stands where the text before it ends.
func TestControlCharacterTakesNoCell(t *testing.T) {
	if got := cellsOf([]rune("a\x07\x7fb")); got != 2 {
		t.Errorf("%d cells, want 2", got)
	}
}

// chars are characters of one rune and of several, one cell wide and two.
var chars = []string{
	"a", " ", "x", "é", "e\u0301", "値", "⚠️", "✔️", "⚠", "👍🏽", "👨‍👩‍👧", "🇸🇰", "🇨🇿", "1️⃣", "😀", "ก็", "가", "│", "\u200b",
}

func randomChars(rng *rand.Rand, n int) string {
	var b strings.Builder
	for range n {
		b.WriteString(chars[rng.IntN(len(chars))])
	}

	return b.String()
}

// The cursor, a click and the row drawn put every character of a line in the
// same cell, wrapped and scrolled sideways too.
func TestCharsStandWhereDrawn(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))

	for i := range 12 {
		m, _ := editorModel(t, "a.txt", "first\n"+randomChars(rng, 20+rng.IntN(150))+"\nlast\n")
		m.st.Settings.Wrap = i%2 == 0
		m.syncWrap()

		line, w := m.pv.plain[1], m.pvW()

		for col := 0; col < len(line); {
			n, cells := charAt(line, col)
			m.pv.cur = pos{1, col}
			m.pv.follow(w, m.pvH())

			x, y, ok := m.pv.cursor(w, m.pvH())
			if !ok {
				t.Fatalf("%q: no cursor at %d", string(line), col)
			}

			if cells > 0 {
				if got := m.pv.posAt(w, x, y); got != (pos{1, col}) {
					t.Fatalf("%q: a click on cell %d,%d where the cursor stands at %d hits %v", string(line), x, y, col, got)
				}

				row := uv.NewScreenBuffer(w, 1)
				row.Method = ansi.GraphemeWidth
				uv.NewStyledString(m.pv.renderRow(m.pv.rows(w)[m.pv.top+y], w)).Draw(row, row.Bounds())

				if got := row.CellAt(x, 0); x+cells <= w && (got == nil || !strings.HasPrefix(got.Content, string(line[col:col+n]))) { // one without cells joins it
					t.Fatalf("%q: %q stands at cell %d, which shows %v", string(line), string(line[col:col+n]), x, got)
				}
			}

			col += n
		}
	}
}

// A character of several runes is one to a click, the arrows, backspace and
// delete: a letter typed beside an emoji stays beside it.
func TestEmojiIsOneCharacter(t *testing.T) {
	for _, emoji := range []string{"⚠️", "👨‍👩‍👧", "👍🏽", "🇸🇰", "1️⃣"} {
		t.Run(fmt.Sprintf("%+q", emoji), func(t *testing.T) {
			line := "x " + emoji + " ab"
			m, _ := editorModel(t, "a.txt", line+"\n")
			n := len([]rune(emoji))

			click(m, m.mainX()+m.pv.gutter()+ansi.StringWidth("x "+emoji+" "), m.mainY(), tea.MouseLeft)
			press(m, "X")

			if got, want := string(m.pv.buf.line(0)), "x "+emoji+" Xab"; got != want {
				t.Fatalf("typed before a: %q, want %q", got, want)
			}

			press(m, "home", "right", "right", "right")

			if got := m.pv.at().col; got != 2+n {
				t.Errorf("a step over the emoji ends at %d, want %d", got, 2+n)
			}

			press(m, "left")

			if got := m.pv.at().col; got != 2 {
				t.Errorf("a step back over it ends at %d, want 2", got)
			}

			press(m, "delete")

			if got := string(m.pv.buf.line(0)); got != "x  Xab" {
				t.Errorf("delete leaves %q", got)
			}

			press(m, "ctrl+z", "end", "left", "left", "left", "left", "backspace")

			if got := string(m.pv.buf.line(0)); got != "x  Xab" {
				t.Errorf("backspace leaves %q", got)
			}
		})
	}
}

// Text typed before a mark the line starts with keeps its order: the first
// letter takes the mark, the next goes after both.
func TestTypingBeforeALoneMark(t *testing.T) {
	m, _ := editorModel(t, "a.txt", "\u0301bc\n")
	typeText(m, "xyz")

	if got := string(m.pv.buf.line(0)); got != "x\u0301yzbc" {
		t.Errorf("typed %q", got)
	}
}

// Every letter of a wrapped line with emoji is on one of its rows, and the
// selection marks the blanks alone.
func TestEmojiWraps(t *testing.T) {
	m, _ := editorModel(t, "a.md", strings.Repeat("⚠️ ok ", 40)+"tail-end\n")
	m.st.Settings.Wrap = true
	m.syncWrap()

	want := strings.ReplaceAll(string(m.pv.plain[0]), " ", "")

	for _, sel := range []bool{false, true} {
		if sel {
			m.pv.anchor, m.pv.cur = &pos{}, pos{0, len(m.pv.plain[0])}
		}

		var got strings.Builder
		for _, vr := range m.pv.rows(m.pvW()) {
			got.WriteString(ansi.Strip(m.pv.renderRow(vr, m.pvW()))[m.pv.gutter():])
		}

		if s := strings.NewReplacer(" ", "", "·", "").Replace(got.String()); s != want {
			t.Errorf("selected %v: the rows show %q", sel, s)
		}
	}
}

// Find selects whole characters, so its match can be replaced.
func TestFindInsideAnEmoji(t *testing.T) {
	m, _ := editorModel(t, "a.txt", "x ⚠️ y\n")
	press(m, "ctrl+f")
	typeText(m, "⚠")

	if a, z, ok := m.pv.selection(); !ok || a != (pos{0, 2}) || z != (pos{0, 4}) {
		t.Errorf("found %v %v %v", a, z, ok)
	}
}

// TestCharStart: a character found from the last rune that surely starts one is
// the one found from the start of the line, whatever joins there.
func TestCharStart(t *testing.T) {
	joins := append([]string{"\u0600", "\u0600a", "\u1100", "\u0915\u094d", "\u0915", "\u200d", "©", "\ufe0f", "\u0301", "\U0001f1f8", "م", "\x07", "…"}, chars...)
	rng := rand.New(rand.NewPCG(3, 4))

	for range 3000 {
		var b strings.Builder
		for range rng.IntN(30) {
			b.WriteString(joins[rng.IntN(len(joins))])
		}

		line := []rune(b.String())

		for at := 0; at < len(line); {
			cluster, _ := ansi.FirstGraphemeCluster(string(line[at:]), ansi.GraphemeWidth)

			end := at + utf8.RuneCountInString(cluster)
			for i := at; i < end; i++ {
				if got := charStart(line, i); got != at {
					t.Fatalf("%q: rune %d is in the character at %d, want %d", string(line), i, got, at)
				}
			}

			at = end
		}
	}
}

// TestCellMarks: a long line counted from its marks stands as one counted
// from its start.
func TestCellMarks(t *testing.T) {
	line := []rune(strings.Repeat("値a⚠️\u0301 👍🏽\x07x", 300))
	p := &preview{plain: [][]rune{line}}
	size := p.size(0)

	if len(size.marks) < 3 {
		t.Fatalf("%d marks", len(size.marks))
	}

	for col := 0; col < len(line); col = charEnd(line, col+1) {
		x := cellsOf(line[:col])
		if got := p.cellsTo(0, col); got != x {
			t.Fatalf("column %d is at cell %d, want %d", col, got, x)
		}

		gotCol, gotAt := size.colAtCell(line, x)
		if wantCol, wantAt := colAtCell(line, x); gotCol != wantCol || gotAt != wantAt {
			t.Fatalf("cell %d is column %d at %d, want %d at %d", x, gotCol, gotAt, wantCol, wantAt)
		}
	}
}
