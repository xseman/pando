package ui

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// A busy session sends a screen sixty times a second, most of its lines the
// last one's, moved up by what was printed. So a line keeps its string from
// screen to screen (takeLines), a row drawn from the same things keeps the
// one it was drawn as (termRow), and what is drawn around them has nothing
// to do for a row that did not change.

// termRow is a terminal's row as drawn, and all it is drawn from.
type termRow struct {
	line      string     // as the daemon renders it
	left, w   int        // the columns shown
	sel, link [2]int     // the columns selected, and those of the link under the pointer
	spans     []cellSpan // the find's matches
	cell      string     // the scrollbar's
	out       string     // the line so painted, fitted to w and safe, and cell
}

// of reports r drawn from what n is, but for the scrollbar.
func (r *termRow) of(n *termRow) bool {
	return r.line == n.line && r.left == n.left && r.w == n.w && r.sel == n.sel && r.link == n.link && slices.Equal(r.spans, n.spans)
}

// rows are the first n lines of the screen as drawn in w cells from column
// left on, one row for each of bar's cells, which end them.
func (t *term) rows(m *Model, w, left, n int, bar []string) []string {
	was := t.drawn
	t.drawn, t.spare = t.spare[:0], was

	if len(was) > 0 && was[0].w != max(w-1, 0) { // none of them fits: no search for each
		was = nil
	}

	out, d := make([]string, len(bar)), 0

	for y := range out {
		r := termRow{left: left, w: max(w-1, 0), cell: bar[y]}
		if y < n {
			r.line, r.sel, r.link, r.spans = t.scr.Lines[y], t.selected(y), t.linked(m, y), t.findSpans(y)
		}

		k := findLine(len(was), y, d, func(i int) bool { return was[i].of(&r) })
		if k >= 0 {
			d = k - y
			r.out = was[k].out
		} else {
			r.out = r.paint(m)
		}

		if k >= 0 && was[k].cell != r.cell {
			r.out = strings.TrimSuffix(r.out, was[k].cell) + r.cell
		}

		t.drawn = append(t.drawn, r)
		out[y] = r.out
	}

	return out
}

// paint draws what r is made of.
func (r *termRow) paint(m *Model) string {
	line := r.line

	if a, b := r.link[0], r.link[1]; b > a {
		line = painted(line, a, b, "\x1b[0;4m")
	}

	if n := len(r.spans); n > 0 {
		line = paintSpans(line, r.spans, 0, max(strWidth(line), r.spans[n-1].to))
	}

	if a, b := r.sel[0], r.sel[1]; b > a {
		line = painted(line, a, b, "\x1b[7m")
	}

	if r.left > 0 {
		line = ansi.Cut(line, r.left, r.left+r.w)
	}

	if n, cells, ok := cleanCut(line, r.w); ok {
		return line[:n] + "\x1b[m" + blank(r.w-cells) + r.cell
	}

	return m.safe(fit(line, r.w)) + r.cell
}

// cleanCut is where the first w cells of a line end, and how many it has up
// to there, when they are made of nothing but colors and characters that are a
// cluster of their own whatever is around them, as wide to wcwidth as to their
// grapheme width (cleanRune); ok is false for any other. One pass where
// strWidth, ansi.Truncate and wcSafe take one each, and segment every wide
// character.
func cleanCut(s string, w int) (n, cells int, ok bool) {
	for n < len(s) {
		size, wide := 1, 1

		switch b := s[n]; {
		case b >= ' ' && b < 0x7f:
		case b == ansi.ESC && n+1 < len(s) && s[n+1] == '[':
			if size, wide = escLen(s[n:]), 0; s[n+size-1] != 'm' {
				return 0, 0, false
			}

		default:
			var r rune

			r, size = utf8.DecodeRuneInString(s[n:])
			if wide = cleanRune(r); wide == 0 {
				return 0, 0, false
			}
		}

		if cells+wide > w {
			break
		}

		n, cells = n+size, cells+wide
	}

	return n, cells, true
}

// cleanRune is the width of a character cleanCut takes, 0 for one it does
// not: letters with accents, punctuation, arrows, frames, blocks and the
// symbols agents draw with, CJK. TestCleanRunes holds it to what the library
// says of each.
func cleanRune(r rune) int {
	switch {
	case r >= 0xa1 && r <= 0x17f && r != 0xad, r >= 0x2010 && r <= 0x2027, r >= 0x2190 && r <= 0x21ff,
		r >= 0x23a0 && r <= 0x23ce, r >= 0x2500 && r <= 0x25fc, r >= 0x2729 && r <= 0x274b, r >= 0x2758 && r <= 0x2794:
		return 1
	case r >= 0x3041 && r <= 0x3096, r >= 0x30a1 && r <= 0x30fa, r >= 0x3400 && r <= 0x4dbf, r >= 0x4e00 && r <= 0x9fff, r >= 0xac00 && r <= 0xd7a3:
		return 2
	}

	return 0
}

// painted is line with its cells [a, b) in look alone, their colors gone:
// ansi.Cut ends the text at a but keeps the escapes after it, the line's last
// reset too, where cutHead would leave the color it stopped in on.
func painted(line string, a, b int, look string) string {
	return ansi.Cut(line, 0, a) + look + ansi.Strip(ansi.Cut(line, a, b)) + "\x1b[0m" + ansi.Cut(line, b, math.MaxInt32)
}

// selected is selRange as a row keeps it, none the zero value.
func (t *term) selected(y int) [2]int {
	if a, b := t.selRange(y); b > a {
		return [2]int{a, b}
	}

	return [2]int{}
}

// findLine is the one of n things that stands for row y, -1 for none: d
// further down, as the row before it was, in its own place, or anywhere.
func findLine(n, y, d int, is func(i int) bool) int {
	for _, i := range [2]int{y + d, y} {
		if i >= 0 && i < n && is(i) {
			return i
		}
	}

	for i := range n {
		if is(i) {
			return i
		}
	}

	return -1
}

// takeLines gives lines the strings of the ones in was they equal, so that
// comparing them again costs nothing, and reports lines all of was in place.
func takeLines(lines, was []string) (same bool) {
	same = len(lines) == len(was)
	d := 0

	for y, line := range lines {
		k := findLine(len(was), y, d, func(i int) bool { return was[i] == line })
		if k >= 0 {
			d = k - y
			lines[y] = was[k]
		}

		same = same && d == 0 && k >= 0
	}

	return same
}
