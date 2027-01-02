package ui

import (
	"cmp"
	"fmt"
	"image/color"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/lsp"
)

// TestRowShowsCut ends a row cut short in …, whichever segment the cut falls
// on, and keeps a row that only loses padding whole.
func TestRowShowsCut(t *testing.T) {
	for _, c := range []struct {
		left []seg
		want string
	}{
		{[]seg{sg("fmt.Println(s.", plain), sg("Total", plain), sg("())", plain)}, "fmt.Println(s.Tota…"},
		{[]seg{sg("fmt.Println(s.Total", plain), sg("())", plain)}, "fmt.Println(s.Tota…"},
		{[]seg{sg("fmt.Println(s.Total", plain), sg("  ", plain)}, "fmt.Println(s.Total"},
	} {
		if got := ansi.Strip(row(19, 0, c.left)); got != c.want {
			t.Errorf("row = %q, want %q", got, c.want)
		}
	}
}

// TestMenuOpensAbove opens a menu anchored under a line near the bottom
// above that line, as the suggestions do, rather than over it.
func TestMenuOpensAbove(t *testing.T) {
	m, _ := editorModel(t, "a.go", strings.Repeat("x := 1\n", 60))
	m.pv.setCursor(m, pos{59, 0})

	x, y := m.lightbulb(0)
	m.onActions(actionsMsg{root: m.ws, path: m.pv.path, acts: []lsp.Action{{Title: "Extract function"}, {Title: "Inline variable"}, {Title: "Rename"}, {Title: "Add comment"}}})

	_, my, _, h, _ := m.modal.rect(m)
	if y+h <= m.h {
		t.Fatalf("the menu fits under the line at %d,%d: nothing to test", x, y)
	}

	if line := y - 1; my < 0 || my+h > line {
		t.Fatalf("menu rows [%d, %d), want them above the line at %d", my, my+h, line)
	}
}

// TestPickerKeepsWidth keeps Go to line's box as wide as its hint row once a
// number replaces that row with a shorter one.
func TestPickerKeepsWidth(t *testing.T) {
	m, _ := editorModel(t, "a.go", strings.Repeat("total := 1 + 2 + 3\n", 29))
	m.pv.setCursor(m, pos{17, 16})
	press(m, "ctrl+g")

	_, _, w, _, _ := m.modal.rect(m)

	press(m, "1")

	if _, _, w1, _, _ := m.modal.rect(m); w1 != w || w <= 60 {
		t.Fatalf("width %d after typing, %d before", w1, w)
	}
}

// TestModalSuggestionColor draws a prompt's completion in the placeholder's
// color, not bubbles' grey, which passes for typed text on a light theme.
func TestModalSuggestionColor(t *testing.T) {
	in := modalInput("› ")
	in.SetWidth(20)
	in.ShowSuggestions = true
	in.SetValue("docs/")
	in.CursorEnd()
	in.SetSuggestions([]string{"docs/notes.md"})

	if v := in.View(); !strings.Contains(v, fgParams(pal.descFg)) {
		t.Fatalf("suggestion not in the description color: %q", v)
	}
}

// TestModalSuggestionMoves steps through a prompt's completions: the box
// shows each, though neither its text nor its caret moves.
func TestModalSuggestionMoves(t *testing.T) {
	m := testModel(t)
	m.modal = newPrompt("Folder", "", func(*Model, string) tea.Cmd { return nil })
	m.modal.input.ShowSuggestions = true
	m.modal.complete = func(string) []string { return []string{"alpha", "alpine"} }

	press(m, "a", "l", "p")

	for _, want := range []string{"alpha", "alpine", "alpha"} {
		if v := ansi.Strip(m.View().Content); !strings.Contains(v, want) {
			t.Fatalf("the box does not complete to %s:\n%s", want, v)
		}

		press(m, "down")
	}
}

// TestPlainCaret holds plainCaret to drawnCaret, cell by cell.
func TestPlainCaret(t *testing.T) {
	cells := func(line string) string {
		buf := uv.NewScreenBuffer(ansi.StringWidth(line), 1)
		uv.NewStyledString(line).Draw(buf, buf.Bounds())

		return buf.Render()
	}

	for _, value := range []string{"", "a", "docs/notes.md", "日本 čaj 👍🏽 x", strings.Repeat("0123456789", 5)} {
		for _, suggestion := range []string{"", value + "more"} {
			for at := range len([]rune(value)) + 1 {
				in := modalInput("› ")
				in.ShowSuggestions = true
				in.SetWidth(20)
				in.SetValue(value)
				in.SetSuggestions([]string{suggestion})
				in.SetCursor(at)

				got, ok := plainCaret(in.Model.View())
				if !ok && at == len([]rune(value)) { // at the box's end no cell follows it
					continue
				}

				lines := [][]string{{got}, {drawnCaret(in.Model.View())}}
				x, _, _ := takeCaret(lines[0], nil)
				wantX, _, _ := takeCaret(lines[1], nil)

				if got, want := cells(lines[0][0]), cells(lines[1][0]); x != wantX || got != want {
					t.Fatalf("%q at %d: caret at cell %d of %q, want %d of %q", value, at, x, got, wantX, want)
				}
			}
		}
	}
}

// TestFieldFilled paints every cell inside the frame with the box's
// background: the unfocused caret, the cells after the text, the last one.
func TestFieldFilled(t *testing.T) {
	for _, focused := range []bool{true, false} {
		in := modalInput("› ")
		in.SetValue("status = 'new'")
		in.SetCursor(3)

		if !focused {
			in.Blur()
		}

		line := strings.ReplaceAll(field(&in, 30, "", true), caretMark, "")

		buf := uv.NewScreenBuffer(30, 1)
		uv.NewStyledString(line).Draw(buf, buf.Bounds())

		for x := 1; x < 29; x++ { // one column in from either side
			if c := buf.CellAt(x, 0); c == nil || c.Style.Bg == nil {
				t.Errorf("focused=%v: cell %d has no background in %q", focused, x, line)
			}
		}
	}
}

// TestFitHints drops whole hints until a hint row fits, the closing one
// staying last, rather than cut one through.
func TestFitHints(t *testing.T) {
	h := " ↑↓ move  ⇧ select  m stage/revert lines  O file  s split  q close"
	if got := fitHints(h, 200); got != h {
		t.Fatalf("a row that fits changed: %q", got)
	}

	got := fitHints(h, 40)
	if ansi.StringWidth(got) > 40 || !strings.HasSuffix(got, "  q close") {
		t.Fatalf("cut: %q", got)
	}

	for part := range strings.SplitSeq(got, "  ") {
		if !strings.Contains(h, part+"  ") && !strings.HasSuffix(h, part) {
			t.Fatalf("a hint cut through: %q in %q", part, got)
		}
	}
}

// TestDialogButtonsGap leaves the same air between a dialog's border and its
// buttons on both sides when the buttons set its width.
func TestDialogButtonsGap(t *testing.T) {
	m := testModel(t)
	m.confirmQuit()

	for l := range strings.SplitSeq(ansi.Strip(checkWidths(t, m)), "\n") {
		first := strings.Index(l, "Save all and close")
		if first < 0 {
			continue
		}

		// The box's own sides are the ones next to the buttons: the frames
		// behind it show theirs too.
		last := strings.LastIndex(l, "Close") + len("Close")
		left, right := strings.LastIndex(l[:first], "│"), last+strings.Index(l[last:], "│")
		before := ansi.StringWidth(l[:first]) - ansi.StringWidth(l[:left]) - 1
		after := ansi.StringWidth(l[:right]) - ansi.StringWidth(l[:last])

		if before != after {
			t.Fatalf("%d cells before the buttons, %d after: %q", before, after, l)
		}

		return
	}

	t.Fatalf("no button row:\n%s", checkWidths(t, m))
}

// TestPromptKeysByMouse: a click on ⏎ or esc under a prompt presses it, one on
// the blanks beside them does nothing.
func TestPromptKeysByMouse(t *testing.T) {
	m := testModel(t)

	for _, c := range []struct {
		hint   string
		dx     int // cells from the hint's first
		answer string
		open   bool
	}{
		{"⏎ ok", 0, "fix", false},
		{"⏎ ok", 3, "fix", false},
		{"esc cancel", 0, "", false},
		{"esc cancel", 9, "", false},
		{"⏎ ok", -1, "", true},
		{"⏎ ok", 4, "", true},
		{"esc cancel", -1, "", true},
		{"esc cancel", 10, "", true},
	} {
		answer := ""
		m.modal = newPrompt("Branch", "fix", func(_ *Model, v string) tea.Cmd {
			answer = v
			return nil
		})

		x, y := at(t, m, c.hint)
		click(m, x+c.dx, y, tea.MouseLeft)

		if open := m.modal != nil; answer != c.answer || open != c.open {
			t.Errorf("a click %d cells from %q: answered %q, open %v, want %q, %v", c.dx, c.hint, answer, open, c.answer, c.open)
		}
	}
}

// TestListKeysByMouse: the pointer takes a list's selection along on its way to
// the keys under it, so a click on ⏎ runs no row there. One on esc closes.
func TestListKeysByMouse(t *testing.T) {
	m := testModel(t)
	ran := ""
	row := func(name string) item {
		return item{label: name, run: func(*Model) tea.Cmd {
			ran = name
			return nil
		}}
	}
	m.modal = newPicker("Select a branch to delete", []item{row("fix-login"), row("fix-logout")})

	x, last := at(t, m, "fix-logout")
	m.Update(tea.MouseMotionMsg{X: x, Y: last})

	x, y := at(t, m, "⏎ choose")
	click(m, x, y, tea.MouseLeft)

	if ran != "" || m.modal == nil {
		t.Fatalf("a click on ⏎ ran %q, the last row the pointer crossed", ran)
	}

	x, y = at(t, m, "esc close")
	click(m, x, y, tea.MouseLeft)

	if ran != "" || m.modal != nil {
		t.Fatalf("a click on esc ran %q, open %v", ran, m.modal != nil)
	}
}

// TestBoxKeysByMouse: a click on ⇥ or alt+⏎ under quick open and on y under an
// error does what the key does, the query kept.
func TestBoxKeysByMouse(t *testing.T) {
	m := testModelSized(t, 120, 30)
	hit := func(hint string) tea.Cmd {
		t.Helper()

		x, y := at(t, m, hint)
		_, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})

		return cmd
	}

	m.quickOpen(indexMsg{ws: m.ws, files: []string{"README.md"}}, qoAll)
	press(m, "r", "e")
	hit("⇥ tab")

	if m.modal.tab != qoFiles || m.modal.input.Value() != "re" {
		t.Fatalf("a click on ⇥: tab %d, query %q", m.modal.tab, m.modal.input.Value())
	}

	press(m, "shift+tab")
	hit("alt+⏎ Search")

	if m.modal != nil || m.sr.query.Value() != "re" {
		t.Fatalf("a click on alt+⏎: open %v, Search %q", m.modal != nil, m.sr.query.Value())
	}

	m.modal = newMenu("Commit failed", -1, 0, item{label: "bad", styled: true})
	m.modal.copies, m.modal.hints = "a.txt:1: bad", "y copy  esc close"

	if cmd := hit("y copy"); cmd == nil || m.modal == nil {
		t.Fatalf("a click on y: copies %v, open %v", cmd != nil, m.modal != nil)
	}
}

// TestCommitHashNotByMouse: alt+⏎ copies the selected commit's hash, so by mouse
// it would be the last one the pointer crossed.
func TestCommitHashNotByMouse(t *testing.T) {
	m := testModel(t)
	m.modal = commitList("Commits", m.ws, "", git.Log{Rest: []git.LogCommit{
		{Short: "1111111", Subject: "the one picked"},
		{Short: "2222222", Subject: "the last one"},
	}})

	x, last := at(t, m, "the last one")
	m.Update(tea.MouseMotionMsg{X: x, Y: last})

	x, y := at(t, m, "alt+⏎ copy hash")
	if _, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}); cmd != nil || m.modal == nil {
		t.Fatalf("a click on alt+⏎: copies %v, open %v", cmd != nil, m.modal != nil)
	}
}

// FuzzStyle holds a style to lipgloss: the text Render makes of s, cell for
// cell, for any colors and attributes, and byte for byte where lipgloss
// does not write the spaces apart, as it does under a line. The colors
// survive the way into an ink and back.
func FuzzStyle(f *testing.F) {
	for _, s := range []string{"", "x", "a b", "\t", "one\ntwo", "⚠️ wide 世界", "\x1b[1mbold\x1b[m", " "} {
		f.Add(uint8(0), uint8(0), uint8(0), uint8(0), s)
		f.Add(uint8(0b11111), uint8(3), uint8(5), uint8(1), s)
		f.Add(uint8(0b01001), uint8(1), uint8(2), uint8(0), s)
	}

	colors := []color.Color{nil, lipgloss.Color("#0069cc"), lipgloss.Color("3"), lipgloss.Color("200"), lipgloss.NoColor{}, lipgloss.Color("#000000")}

	f.Fuzz(func(t *testing.T, as, fgc, bgc, ulc uint8, s string) {
		as %= 1 << 5
		fg, bg, ul := colors[int(fgc)%len(colors)], colors[int(bgc)%len(colors)], colors[int(ulc)%len(colors)]
		st := style{inkOf(fg), inkOf(bg), inkOf(ul), attrs(as)}

		has := func(a attrs) bool { return attrs(as)&a != 0 }
		lg := lipgloss.NewStyle().Bold(has(attrBold)).Italic(has(attrItalic)).Underline(has(attrUnderline)).
			Strikethrough(has(attrStrike)).Reverse(has(attrReverse)).Foreground(fg).Background(bg).UnderlineColor(ul)

		got, want := st.Render(s), lg.Render(s)
		if attrs(as)&(attrUnderline|attrStrike) == 0 && got != want {
			t.Fatalf("%+v on %q:\n got %q\nwant %q", st, s, got, want)
		}

		if utf8.ValidString(s) && !strings.Contains(s, "\x1b") && ansi.Strip(got) != ansi.Strip(want) { // lipgloss cuts a broken character or escape apart under a line
			t.Fatalf("%+v on %q shows %q, want %q", st, s, ansi.Strip(got), ansi.Strip(want))
		}

		if x := lg.Render("x"); st.Render("x") != x { // a letter under a line is written as any other
			t.Fatalf("%+v: %q, want %q", st, st.Render("x"), x)
		}
	})
}

// FuzzCutTail holds cutTail to ansi.TruncateLeft, byte for byte, on any
// bytes: escapes cut through, controls, broken UTF-8; but for a digit a mark
// makes wide, which TruncateLeft counts as one cell.
func FuzzCutTail(f *testing.F) {
	for _, s := range []string{"plain text", "\x1b[38;2;1;2;3mred\x1b[m and \x1b[1mbold", "日本語 wide", "a⚠️b 👍🏽 x\u0301", "┌──┐ ▏box", "\x1b]8;;u\x07link\x1b]8;;\x07 tail", "a\tb\x1b[", ""} {
		f.Add(s, 4)
		f.Add(s, 0)
	}

	f.Fuzz(func(t *testing.T, s string, n int) {
		for i := range len(s) {
			if _, w := ansi.FirstGraphemeCluster(s[i:], ansi.GraphemeWidth); s[i] < utf8.RuneSelf && w > 1 {
				t.Skip()
			}
		}

		n = max(min(n, 64), -1)
		if got, want := cutTail(s, n), ansi.TruncateLeft(s, n, ""); got != want {
			t.Fatalf("cutTail(%q, %d) = %q, TruncateLeft %q", s, n, got, want)
		}
	})
}

// FuzzCutHead holds cutHeadAt to what a cut is: the text's head, at most n
// cells as the rows are measured (strWidth, ansi.StringWidth), and not a
// grapheme shorter than fits. The text is a row's: printable, with the
// well-formed colors a lexer puts between its words.
func FuzzCutHead(f *testing.F) {
	for _, s := range []string{"plain text", "red and bold", "日本語 wide", "a⚠️b 👍🏽 x\u0301", "┌──┐ ▏box", ""} {
		f.Add(s, 4, uint8(0b1011))
		f.Add(s, 0, uint8(0))
	}

	f.Fuzz(func(t *testing.T, text string, n int, colors uint8) {
		if !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl) {
			return
		}

		var b strings.Builder

		for i, r := range text {
			if colors>>(i%8)&1 != 0 {
				b.WriteString([]string{"\x1b[38;2;1;2;3m", "\x1b[m", "\x1b[1;4m"}[i%3])
			}

			b.WriteRune(r)
		}

		s := b.String()
		n = max(min(n, 64), 0)

		got, end := cutHeadAt(s, n)
		head, all := ansi.Strip(got), ansi.Strip(s)

		rest, ok := strings.CutPrefix(all, head)
		if next, w := ansi.FirstGraphemeCluster(rest, ansi.GraphemeWidth); !ok || strWidth(got) > n || next != "" && strWidth(got)+w <= n {
			t.Fatalf("cutHeadAt(%q, %d) = %q: %d cells, the next %q", s, n, got, strWidth(got), next)
		}

		if end != strWidth(got) {
			t.Fatalf("cutHeadAt(%q, %d) = %q, %d cells, want %d", s, n, got, end, strWidth(got))
		}
	})
}

// TestCutAround: what is left and right of a box fills the row whatever its
// edges cut, a wide rune cut in half leaving a blank.
func TestCutAround(t *testing.T) {
	const w = 16

	m := testModel(t)

	for _, s := range []string{"plain text", "日本語 wide", "a⚠️b 👍🏽 x\u0301", "漢字 1️⃣ 漢字 2️⃣ 漢", "┌──┐ ▏box", "日\x1b[1m本\x1b[m\x1b[31m語", ""} {
		ln := fit(s, w)

		for x := range w {
			for bw := range w - x + 1 {
				if c := m.cutAround(cutKey{ln, x, bw}); strWidth(c[0]) != x || strWidth(c[1]) != w-x-bw {
					t.Errorf("%q around %d cells at %d: %q and %q", ln, bw, x, c[0], c[1])
				}
			}
		}
	}
}

// TestCenteredModalDims draws the frame under quick open halfway to the
// background, and leaves it as it was under a menu at the pointer.
func TestCenteredModalDims(t *testing.T) {
	m := testModel(t)
	m.fg, m.bg = "#cccccc", "#1e1e1e"

	corner := func() uv.Style { // the frame's top left, which no box covers
		t.Helper()

		checkWidths(t, m)

		line, _, _ := strings.Cut(m.View().Content, "\n")
		buf := uv.NewScreenBuffer(ansi.StringWidth(line), 1)
		uv.NewStyledString(line).Draw(buf, buf.Bounds())

		return buf.CellAt(0, 0).Style
	}

	before := corner()

	m.quickOpen(indexMsg{ws: m.ws, files: []string{"a.go"}}, qoAll)

	fg := before.Fg
	if fg == nil {
		fg = lipgloss.Color(m.fg)
	}

	want := color.RGBAModel.Convert(lipgloss.Blend1D(3, fg, lipgloss.Color(m.bg))[1])
	if got := corner(); got.Fg == nil || color.RGBAModel.Convert(got.Fg) != want {
		t.Fatalf("under quick open the corner is %v, want %v (from %v)", got.Fg, want, before.Fg)
	}

	m.modal = newMenu("", 5, 5, item{label: "Copy", run: func(*Model) tea.Cmd { return nil }})

	if got := corner(); fmt.Sprint(got.Fg) != fmt.Sprint(before.Fg) || got.Attrs != before.Attrs {
		t.Fatalf("under a menu at the pointer the corner is %v, want %v", got, before)
	}

	m.fg, m.bg, m.dark = "", "", true // tmux with no client to ask: black stands in
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"a.go"}}, qoAll)

	fg = before.Fg
	if fg == nil {
		fg = lipgloss.Color("#cccccc")
	}

	want = color.RGBAModel.Convert(lipgloss.Blend1D(3, fg, lipgloss.Color("#000000"))[1])
	if got := corner(); got.Fg == nil || color.RGBAModel.Convert(got.Fg) != want {
		t.Fatalf("with the terminal's colors unknown the corner is %v, want %v", got.Fg, want)
	}
}

// FuzzFuzzyFrom holds fuzzyFrom, which takes every start of a match in one
// pass and lowers nothing it can fold, to the score and start of the plain
// form that lowers both strings and matches from each start anew, and
// fuzzyHits to the bytes that takes.
func FuzzFuzzyFrom(f *testing.F) {
	for _, c := range [][2]string{{"wid", "packages/Pkg001/Widget0001.tsx"}, {"RM", "README.md"}, {"ı", "İstanbul.go"}, {"é", "café/É.txt"}, {"", "x"}, {"s/s.w", "src/super_sub/s.w"}, {"--", "a-b--c"}, {"eee", "e.e_eéEe e"}, {"k", "\u212a.go"}, {"a", "\xffa"}} {
		f.Add(c[0], c[1])
	}

	f.Fuzz(func(t *testing.T, pattern, s string) {
		best, from := fuzzyFrom(pattern, s)
		if wb, wf := fuzzyLowered(pattern, s); best != wb || from != wf {
			t.Fatalf("fuzzyFrom(%q, %q) = %d, %d; lowered first %d, %d", pattern, s, best, from, wb, wf)
		}

		if got, want := fuzzyHits(pattern, s), hitsLowered(pattern, s); !slices.Equal(got, want) {
			t.Fatalf("fuzzyHits(%q, %q) = %v, want %v", pattern, s, got, want)
		}
	})
}

// hitsLowered is fuzzyHits in its plain form.
func hitsLowered(pattern, s string) []int {
	_, at := fuzzyLowered(pattern, s)
	if at < 0 || len(strings.ToLower(s)) != len(s) {
		return nil
	}

	var out []int

	p, ls := fuzzyPattern(pattern), strings.ToLower(s)
	for i, pi := at, 0; i < len(ls) && pi < len(p); i++ {
		if ls[i] == p[pi] {
			if s[i] >= utf8.RuneSelf {
				return nil
			}

			out, pi = append(out, i), skipFuzzySeps(p, pi+1)
		}
	}

	return out
}

// FuzzPathList types a query a letter at a time, takes letters back and types
// others over files, and holds what each step finds, narrowed from the last
// or kept from before, to every file matched anew and sorted.
func FuzzPathList(f *testing.F) {
	f.Add("a/Bc.go\nab_c.go\nčau/Č.go\nx\n\u212a.md", "a.b<<bc<<<<č<k", 2)
	f.Add("widget.tsx\nsub/Widget_1.tsx", "--w-i<<<wi", 1)
	f.Add("abxa ab", "abx", 1)                           // starts that end apart, and one that ends where the last did
	f.Add(strings.Repeat("d", 1500)+"/widget", "wid", 1) // no match for one letter, one for two

	f.Fuzz(func(t *testing.T, files, typed string, n int) {
		l := &pathList{paths: strings.Split(files, "\n")}
		q := []rune{}

		for _, r := range typed {
			if r != '<' {
				q = append(q, r)
			} else if len(q) > 0 {
				q = q[:len(q)-1]
			}

			if len(q) == 0 {
				continue
			}

			var want []fuzzyHit

			for i, p := range l.paths {
				if score, _ := fuzzyLowered(string(q), p); score >= 0 {
					want = append(want, hitOf(score, i, 0))
				}
			}

			slices.Sort(want)

			got := l.match(string(q))
			for _, n := range []int{max(n%8, 1), len(want)} {
				first := slices.Clone(got.first(n))
				for k, h := range first {
					first[k] = hitOf(h.score(), h.row(), 0) // where it ends is told by what the next letter finds
				}

				if len(got.hits) != len(want) || !slices.Equal(first, want[:min(n, len(want))]) {
					t.Fatalf("%q in %q: the first %d are %v, want %v", string(q), l.paths, n, first, want)
				}
			}
		}
	})
}

// TestSortFirst holds sortFirst to a sort of the whole.
func TestSortFirst(t *testing.T) {
	for seed := range uint64(200) {
		r := rand.New(rand.NewPCG(seed, 0)) //nolint:gosec // a test's order

		hits := make([]fuzzyHit, 1+r.IntN(3000))
		for i := range hits {
			hits[i] = hitOf(r.IntN(1+int(seed)*10), i, 0)
		}

		want, n := slices.Sorted(slices.Values(hits)), 1+r.IntN(len(hits))
		sortFirst(hits, n)

		if !slices.Equal(hits[:n], want[:n]) {
			t.Fatalf("seed %d: the first %d of %d are out of order", seed, n, len(hits))
		}

		slices.Sort(hits)

		if !slices.Equal(hits, want) {
			t.Fatalf("seed %d: the rest is not what it was", seed)
		}
	}
}

// fuzzyLowered is fuzzyFrom as it was: both strings lowered, then matched.
func fuzzyLowered(pattern, s string) (best, from int) {
	if pattern == "" {
		return 0, -1
	}

	p, ls := fuzzyPattern(pattern), strings.ToLower(s)
	best, from = -1, -1

	for start := strings.IndexByte(ls, p[0]); start >= 0; {
		score, pi, prev, gap := 0, 0, -2, false
		for i := start; i < len(ls) && pi < len(p); i++ {
			if ls[i] != p[pi] {
				continue
			}

			score += 10
			if i == prev+1 || gap && i == prev+2 && strings.IndexByte("/_-. ", ls[i-1]) >= 0 {
				score += 15
			}

			if i == 0 || strings.IndexByte("/_-. ", ls[i-1]) >= 0 {
				score += 10
			}

			next := skipFuzzySeps(p, pi+1)
			prev, pi, gap = i, next, next > pi+1
		}

		if pi < len(p) {
			break
		}

		if sc := score*100 - len(s); sc > best {
			best, from = sc, start
		}

		next := strings.IndexByte(ls[start+1:], p[0])
		if next < 0 {
			break
		}

		start += next + 1
	}

	return best, from
}

// TestDimLineCells holds dimLine, which rewrites a row's SGRs, to the cells
// the row dimmed one cell at a time comes to: the rows of real frames, a
// session's, a file's and quick open's.
func TestDimLineCells(t *testing.T) {
	m := benchModel(t)
	frames := []string{m.View().Content}

	openApp(t, m)
	frames = append(frames, m.View().Content)

	m.quickOpen(indexMsg{ws: m.ws, files: benchFiles(50)}, qoAll)
	frames = append(frames, m.View().Content)

	for _, f := range frames {
		for ln := range strings.SplitSeq(f, "\n") {
			checkDim(t, ln)
		}
	}

	for _, ln := range []string{
		"\x1b[31mred\x1b[39m plain \x1b[91;44mbright\x1b[0m", "\x1b[38:2::10:20:30mcolon\x1b[48:5:200m bg\x1b[m",
		"\x1b[38;5;9mpalette\x1b[7m reverse\x1b[27;49m", "\x1b[1;2;3;4mattrs\x1b[22;23;24m", "\x1b]8;;https://x\x1b\\link\x1b]8;;\x1b\\ after",
		"\x1b[4:3;58;2;1;2;3mcurly\x1b[59m", "\x1b[38;2;300;0;0mbad\x1b[38;5mshort", "",
	} {
		checkDim(t, ln)
	}
}

// FuzzDimLine checks dimLine against dimCells on rows built from bytes:
// text, colors in every form, resets, attributes and links.
func FuzzDimLine(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11})

	tokens := []string{
		"a", "é", "漢", " ", "\x1b[0m", "\x1b[m", "\x1b[39m", "\x1b[49m", "\x1b[1m", "\x1b[22m", "\x1b[7m",
		"\x1b[32m", "\x1b[97m", "\x1b[43m", "\x1b[105m", "\x1b[38;5;123m", "\x1b[48;5;4m", "\x1b[38;2;1;200;3m",
		"\x1b[48;2;9;9;9m", "\x1b[38:2::5:6:7m", "\x1b[38:5:17m", "\x1b[0;31;1m", "\x1b[31;0m", "\x1b]8;;u\x1b\\", "\x1b]8;;\x1b\\",
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		var b strings.Builder
		for _, c := range data {
			b.WriteString(tokens[int(c)%len(tokens)])
		}

		checkDim(t, b.String())
	})
}

// checkDim fails where dimLine's ln and dimCells' differ in a cell.
func checkDim(t *testing.T, ln string) {
	t.Helper()

	fg, bg := lipgloss.Color("#cccccc"), lipgloss.Color("#1e1e1e")
	blendC := func(c color.Color) color.Color { return color.RGBAModel.Convert(lipgloss.Blend1D(3, c, bg)[1]) }
	blendS := func(c ink) string {
		r, g, b, _ := blendC(c.color()).RGBA()
		return fmt.Sprintf("%d;%d;%d", r>>8, g>>8, b>>8)
	}

	got, want := dimCellsOf(dimLine(ln, blendS(inkOf(fg)), blendS)), dimCellsOf(dimCells(ln, fg, blendC))
	if len(got) != len(want) {
		t.Fatalf("%q: %d cells, want %d", ln, len(got), len(want))
	}

	for x := range got {
		if got[x] != want[x] {
			t.Fatalf("%q: cell %d is %+v, want %+v", ln, x, got[x], want[x])
		}
	}
}

// shownCell is what a cell shows, its colors as RGBA.
type shownCell struct {
	content          string
	fg, bg, ul       color.RGBA
	attrs, underline uint8
	link             string
}

// dimCellsOf is ln's cells.
func dimCellsOf(ln string) []shownCell {
	w := strWidth(ln)
	buf := uv.NewScreenBuffer(max(w, 1), 1)
	buf.Method = ansi.GraphemeWidth
	uv.NewStyledString(ln).Draw(buf, buf.Bounds())

	rgba := func(c color.Color) color.RGBA {
		if c == nil {
			return color.RGBA{}
		}

		r, g, b, a := c.RGBA()

		return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)} //nolint:gosec // 16 bits a channel, the high byte kept
	}

	out := make([]shownCell, w)
	for x := range w {
		c := buf.CellAt(x, 0)
		out[x] = shownCell{c.Content, rgba(c.Style.Fg), rgba(c.Style.Bg), rgba(c.Style.UnderlineColor), c.Style.Attrs, c.Style.Underline, c.Link.URL}
	}

	return out
}

// dimCells is how dimLine dims ln, a cell at a time: each cell's text, the
// terminal's own as fg, and its background where it has one, through blend.
func dimCells(ln string, fg color.Color, blend func(color.Color) color.Color) string {
	w := strWidth(ln)
	if w == 0 {
		return ln
	}

	buf := uv.NewScreenBuffer(w, 1)
	buf.Method = ansi.GraphemeWidth
	uv.NewStyledString(ln).Draw(buf, buf.Bounds())

	line := buf.Line(0)
	for x := range line {
		st := &line[x].Style
		st.Fg = blend(cmp.Or[color.Color](st.Fg, fg))

		if st.Bg != nil {
			st.Bg = blend(st.Bg)
		}
	}

	return line.Render()
}

// TestDimPiecesCells dims a frame a panel's piece of a row at a time, as
// baseFrame does under a centered modal, and holds each row's cells to the
// row dimmed whole: no piece leans on the colors the one before it left set.
func TestDimPiecesCells(t *testing.T) {
	fg, bg := lipgloss.Color("#cccccc"), lipgloss.Color("#1e1e1e")
	blendS := func(c ink) string {
		r, g, b, _ := lipgloss.Blend1D(3, c.color(), bg)[1].RGBA()
		return fmt.Sprintf("%d;%d;%d", r>>8, g>>8, b>>8)
	}
	soften := func(s string) string {
		if s == "" {
			return s
		}

		return dimLine(s, blendS(inkOf(fg)), blendS)
	}

	m := benchModel(t)
	session := func() {}
	file := func() { openApp(t, m) }

	for _, setUp := range []func(){session, file} {
		setUp()

		m.frame = nil
		_ = m.View()

		side, c := m.layout()
		f := m.panels()
		m.frame = &f
		plain := m.baseFrame(side, c, nil)
		pieces := m.baseFrame(side, c, soften)
		m.frame = nil

		if side.w == 0 || len(plain) != m.h || len(pieces) != len(plain) {
			t.Fatalf("panel %d wide, %d rows of %d", side.w, len(plain), m.h)
		}

		for i := range plain {
			if got, want := dimCellsOf(pieces[i]), dimCellsOf(soften(plain[i])); !slices.Equal(got, want) {
				t.Fatalf("row %d differs dimmed in pieces:\n%q\n%q", i, pieces[i], soften(plain[i]))
			}
		}
	}
}

// TestItemRowParts holds itemRow, which draws a box's rows from its styles'
// escapes worked out once, to itemRowSegs, which looks at each piece's style
// as row does: byte for byte, lit or not, in every view and icon set, cut
// short or not.
func TestItemRowParts(t *testing.T) {
	defer applyLook("vscode", true, "ascii", nil)

	run := func(*Model) tea.Cmd { return nil }
	items := []item{
		{label: "View: Split editor right", hint: `^\`, run: run},
		{label: "Git: Commit", inline: "staged", run: run},
		{label: "dimmed, no run"},
		{label: "internal/ui/quickopen.go", file: "internal/ui/quickopen.go", run: run},
		{label: "README.md", file: "README.md", hint: "M", run: run},
		{label: "  12  the needle is here", words: true, dimTo: 6, always: true, run: run},
		{label: "needle at the end of a long line", hint: "internal/ui/x.go:12", words: true, always: true, run: run},
		{label: "+ 3 more", hint: "Files ⇥", always: true, run: run},
	}

	for _, icons := range []string{"ascii", "nerd"} {
		applyLook("vscode", true, icons, nil)

		for _, q := range []string{"", "qo", "needle", "sp ed"} {
			md := newPicker("", items)
			md.input.SetValue(q)
			md.refilter()
			md.pattern = q

			for _, it := range items {
				for _, sel := range []bool{false, true} {
					for _, rw := range []int{80, 24, 9, 3} {
						k := boxRowKey{sel: sel, runs: it.run != nil, w: rw}
						if got, want := string(md.itemRow(nil, &it, &k)), md.itemRowSegs(&it, sel, rw); got != want {
							t.Fatalf("%s icons, %q, sel %v, %d cells, %q:\n got %q\nwant %q", icons, q, sel, rw, it.label, got, want)
						} else if wcSafe(got) != got { // boxRow counts on it
							t.Fatalf("%s icons: %q is not one cell a character to wcwidth", icons, got)
						}
					}
				}
			}
		}
	}
}

// view is md's box as one string at x, y.
func (md *modal) view(m *Model) (string, int, int) {
	lines, x, y := md.lines(m)

	return strings.Join(lines, "\n"), x, y
}

// TestPromptEditsAsAFile gives a prompt's input a file's keys and mouse:
// shift and a drag select, ctrl goes by the editor's words, a key or a paste
// replaces the selection and ctrl+c copies it rather than close the prompt.
func TestPromptEditsAsAFile(t *testing.T) {
	m := testModel(t)
	prompt := func() *modal {
		m.modal = newPrompt("Rename", "foo-bar.go", func(*Model, string) tea.Cmd { return nil })
		checkWidths(t, m) // drawn: a click counts cells from the caret's

		return m.modal
	}
	selected := func(md *modal) string {
		a, b, _ := md.input.selection()
		return string([]rune(md.input.Value())[a:b])
	}

	md := prompt()

	press(m, "ctrl+left", "ctrl+left")

	if at := md.input.Position(); at != 7 {
		t.Fatalf("two words back from the end of foo-bar.go: caret at %d, want 7", at)
	}

	md = prompt()

	press(m, "shift+left", "shift+left")

	if got := selected(md); got != "go" {
		t.Fatalf("shift+left twice selects %q, want go", got)
	}

	checkWidths(t, m)

	if want := plain.Background(pal.textSelBg).Render("go"); !strings.Contains(md.entry.line, want) {
		t.Fatalf("the selection is not painted: %q", md.entry.line)
	}

	press(m, "ctrl+c")

	if m.modal != md {
		t.Fatal("ctrl+c with a selection closed the prompt")
	}

	m.Update(tea.PasteMsg{Content: "rs"})

	if got := md.input.Value(); got != "foo-bar.rs" {
		t.Fatalf("a paste over the selection: %q", got)
	}

	press(m, "ctrl+shift+left", "x")

	if got := md.input.Value(); got != "foo-bar.x" {
		t.Fatalf("a key typed over a selected word: %q", got)
	}

	press(m, "ctrl+a", "left")

	if at, got := md.input.Position(), selected(md); at != 0 || got != "" {
		t.Fatalf("left on a selection goes to its start: caret %d, selected %q", at, got)
	}

	press(m, "shift+end", "backspace")

	if got := md.input.Value(); got != "" {
		t.Fatalf("backspace on everything selected leaves %q", got)
	}

	press(m, "ctrl+c")

	if m.modal != nil {
		t.Fatal("ctrl+c with nothing selected keeps the prompt")
	}

	md = prompt()
	first, y := at(t, m, "foo-bar.go") // the cell of the value's first rune
	click(m, first+4, y, tea.MouseLeft)

	if at := md.input.Position(); at != 4 {
		t.Fatalf("a click on the fifth cell: caret at %d", at)
	}

	m.Update(tea.MouseClickMsg{X: first + 4, Y: y, Button: tea.MouseLeft})

	if got := selected(md); got != "bar" {
		t.Fatalf("a double click selects %q, want bar", got)
	}

	m.Update(tea.MouseClickMsg{X: first + 1, Y: y, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: first + 3, Y: y, Button: tea.MouseLeft})

	if got := selected(md); got != "oo" {
		t.Fatalf("a drag selects %q, want oo", got)
	}

	press(m, "end", "shift+left")
	md.input.SetValue("a") // as a picker's tab sets its query, the anchor past its end
	checkWidths(t, m)

	if got := selected(md); got != "" {
		t.Fatalf("a value set shorter than the anchor keeps %q selected", got)
	}
}

// FuzzOverlayBox: a box over a row leaves the cells either side of it as they
// were, but for a wide rune its edge cuts, and the row as wide.
func FuzzOverlayBox(f *testing.F) {
	f.Add("\x1b[31mred 漢字\x1b[m end", "┌──┐", 5, 20)
	f.Add("\x1b]8;;https://x\x1b\\link\x1b]8;;\x1b\\ on", "\x1b[1mbox\x1b[m", 2, 9)

	f.Fuzz(func(t *testing.T, ln, box string, x, w int) {
		if w < 1 || w > 200 || x < 0 || x >= w || !styledText(ln) || !styledText(box) {
			return
		}

		// A mark of its own at the box's start would go to the cell before it.
		if text := []rune(ansi.Strip(box)); len(text) == 0 || strWidth(string(text[:1])) == 0 {
			return
		}

		m := &Model{w: w}
		lines := []string{fitWith(ln, w, "")}
		under := dimCellsOf(lines[0])
		m.overlayBox(lines, []string{box}, x, 0)

		if got := strWidth(lines[0]); got != w {
			t.Fatalf("%q over %q is %d wide, want %d", box, ln, got, w)
		}

		over := dimCellsOf(lines[0])
		z := min(x+strWidth(box), w)

		for i, c := range over {
			if i >= x && i < z || c == under[i] {
				continue
			}

			if near := i == x-1 || i == z; !near || strings.TrimSpace(c.content) != "" {
				t.Fatalf("cell %d of %q under %q at %d: %+v, was %+v", i, ln, box, x, c, under[i])
			}
		}
	})
}

// styledText reports text a row of the screen can hold: printable, or colors
// and links.
func styledText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsFunc(ansi.Strip(s), func(r rune) bool { return !unicode.IsPrint(r) })
}
