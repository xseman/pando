package ui

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// oddLine is a line of what terminals measure in their own ways: marks that
// join, emoji of several runes, a link, a tab's worth of colors.
func oddLine(n, _ int) string {
	all := []string{
		"", "e\u0301 a\u0308 combining", "\u2764\ufe0f heart \U0001f468\u200d\U0001f469\u200d\U0001f467 family", "\U0001f1f8\U0001f1f0 flag \u26a0\ufe0f",
		"\u0301 starts with a mark", "\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\ rest", "\x1b[7m\u4e16\u754c\x1b[m \u2713 \u2192 \u2502", "internal/ui/agents.go:12 https://example.com/a?b=c",
		strings.Repeat("\u4e16", 90), "\x1b[4mno reset at the end", "\u0e01\u0e33 \u0915\u094d\u0937 \uac01\u11a8",
	}

	return strconv.Itoa(n%3) + all[n%len(all)]
}

// TestCleanRunes: a character cleanCut takes is as wide as the library
// says, alone and between others, and no terminal measures it another way.
func TestCleanRunes(t *testing.T) {
	taken := 0

	for r := rune(0); r <= 0x10ffff; r++ {
		w := cleanRune(r)
		if w == 0 {
			continue
		}

		taken++

		s := "a" + string(r) + string(r) + "b"
		if got := ansi.StringWidth(s); got != 2+2*w {
			t.Fatalf("%U twice between letters is %d cells, not %d", r, got-2, 2*w)
		}

		if got := wcSafe(s); got != s {
			t.Fatalf("%U is not the same to every terminal: %q", r, got)
		}
	}

	if taken < 30000 {
		t.Fatalf("%d characters", taken)
	}
}

// TestFitCells: fitting a row by cleanCut draws what fit does.
func TestFitCells(t *testing.T) {
	m := &Model{}

	for _, line := range []func(n, cols int) string{agentLine, wideLine, oddLine} {
		for n := range 24 {
			for _, w := range []int{0, 1, 7, 40, 41, 200} {
				r := termRow{line: line(n, 60), w: w}
				got := r.paint(m)

				if want := m.safe(fit(r.line, w)); !slices.Equal(dimCellsOf(got+"|"), dimCellsOf(want+"|")) || strWidth(got) != w {
					t.Fatalf("%q in %d cells:\ngot  %q\nwant %q", r.line, w, got, want)
				}

				if wcSafe(got) != got {
					t.Fatalf("%q is not safe", got)
				}
			}
		}
	}
}

// TestSelectedLook: a selection is reverse video over the terminal's own
// colors, wherever in a colored text or a link it starts.
func TestSelectedLook(t *testing.T) {
	line := "\x1b[31mred \x1b[32m\x1b]8;;https://example.com\x1b\\green\x1b]8;;\x1b\\\x1b[m"
	plain := dimCellsOf(line)

	for a := range plain {
		r := termRow{line: line, w: len(plain), sel: [2]int{a, len(plain) - 1}}
		cells := dimCellsOf(r.paint(&Model{}))

		for x, c := range cells {
			want := plain[x]
			if x >= r.sel[0] && x < r.sel[1] {
				want = dimCellsOf("\x1b[7m" + want.content)[0]
			}

			if c != want {
				t.Fatalf("selected from %d, cell %d is %+v, want %+v", a, x, c, want)
			}
		}
	}
}
