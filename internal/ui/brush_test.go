package ui

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// FuzzBrushText holds what a brush writes of a line to the line itself: cells
// from to from+n of it, as a terminal shows them. The text is a row's: printable,
// with the well-formed colors and links a lexer and Markdown put in it.
func FuzzBrushText(f *testing.F) {
	for _, s := range []string{"plain text", "red and bold", "日本語 wide", "a⚠️b 👍🏽 x\u0301", "┌──┐ ▏box", ""} {
		f.Add(s, 0, 4, uint8(0b1011))
		f.Add(s, 1, 6, uint8(0b0110))
		f.Add(s, 3, 0, uint8(0))
	}

	f.Fuzz(func(t *testing.T, text string, from, n int, colors uint8) {
		if !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl) {
			return
		}

		var s strings.Builder

		for i := 0; text != ""; i++ {
			if colors>>(i%8)&1 != 0 {
				s.WriteString([]string{"\x1b[38;2;1;2;3m", "\x1b[m", "\x1b[1;4m", "\x1b]8;;file:///x\a", "\x1b]8;;\a"}[i%5])
			}

			char, _ := ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)
			s.WriteString(char)
			text = text[len(char):]
		}

		from, n = max(min(from, 64), 0), max(min(n, 64), 0)

		var b brush

		b.start()
		b.text(s.String(), 0, from, from+n)

		if len(b.cells) > n {
			t.Fatalf("%q: %d cells from %d are %d", s.String(), n, from, len(b.cells))
		}

		cells := func(s string) uv.ScreenBuffer {
			scr := uv.NewScreenBuffer(200, 1)
			scr.Method = ansi.GraphemeWidth
			uv.NewStyledString(s).Draw(scr, scr.Bounds())

			return scr
		}

		all, got := cells(s.String()), cells(b.row(0))

		for x := range b.cells {
			want, c := all.CellAt(from+x, 0), got.CellAt(x, 0)
			if x == 0 && want.Width == 0 || b.cells[x].text == "" { // the half of a wide character
				continue
			}

			if from+x < 200 && !c.Equal(want) {
				t.Fatalf("%q from %d for %d: cell %d is %+v, want %+v", s.String(), from, n, x, c, want)
			}
		}
	})
}

// TestBrushKeepsTint: the half of a wide character the left edge leaves stands
// on the character's own background, a diff's tint above all.
func TestBrushKeepsTint(t *testing.T) {
	var b brush

	b.start()
	b.text("\x1b[42m日本\x1b[m", 0, 1, 4)

	if got, want := b.row(0), "\x1b[42m 本\x1b[m"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestBrushKeepsMarks: a lexer may color an accent apart from its letter,
// also from the last one of the row.
func TestBrushKeepsMarks(t *testing.T) {
	var b brush

	b.start()
	b.text("ab\x1b[31m\u0301\x1b[mc", 0, 0, 2)

	if got, want := b.row(0), "ab\u0301"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
