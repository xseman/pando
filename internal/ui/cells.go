package ui

import (
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Where a line's text stands on screen. A row is drawn a character at a time,
// as a reader counts them: a base with the accents, joiners and modifiers
// after it is one, however many runes it takes, and its width is not the sum
// of theirs (⚠️ is two cells, ⚠ one). Every column of a line and every cell of
// a row come from here, so the cursor, a click, a selection and the wrap
// stand where the text does.

// loneCells is the width of a rune that is a character of its own beside
// ASCII or another such rune, 0 for one that may join its neighbours or that
// only the width tables know.
func loneCells(r rune) int {
	switch {
	case r >= ' ' && r < 0x7f:
		return 1
	case r < utf8.RuneSelf: // a control character takes no cell; tabs are already spaces
		return 0
	case r < 0x0300: // Latin
		return b2i(r > 0xa0 && r != 0xa9 && r != 0xad && r != 0xae)
	case r >= 0x0391 && r < 0x0483 && r != 0x03a2, r >= 0x2500 && r < 0x25fd: // Greek, Cyrillic; boxes, blocks and shapes
		return 1
	case r >= 0x3041 && r < 0x3097, r >= 0x30a1 && r < 0x30fb, r >= 0x4e00 && r < 0xa000, r >= 0xac00 && r < 0xd7a4: // kana, Han, Hangul
		return 2
	}

	return 0
}

// charAt is the character rune i of line starts: its runes and its cells.
func charAt(line []rune, i int) (n, cells int) {
	if c := loneCells(line[i]); c > 0 && (i+1 == len(line) || loneCells(line[i+1]) > 0) {
		return 1, c
	}

	for size := 16; ; size *= 2 {
		end := min(i+size, len(line))
		cluster, cells := ansi.FirstGraphemeCluster(string(line[i:end]), ansi.GraphemeWidth)

		if n := utf8.RuneCountInString(cluster); i+n < end || end == len(line) {
			return n, cells
		}
	}
}

// charStart is where the character with rune i of line in it starts: i
// itself between two characters.
func charStart(line []rune, i int) int {
	if i <= 0 || i >= len(line) {
		return max(min(i, len(line)), 0)
	}

	at := i
	for at > 0 && (loneCells(line[at-1]) == 0 || loneCells(line[at]) == 0) {
		at--
	}

	for {
		n, _ := charAt(line, at)
		if at+n > i {
			return at
		}

		at += n
	}
}

// charEnd is charStart to the other side: where the character that rune i
// of line stands inside ends, i itself between two.
func charEnd(line []rune, i int) int {
	at := charStart(line, i)
	if at == i || at == len(line) {
		return at
	}

	n, _ := charAt(line, at)

	return at + n
}

// cellsOf is how wide line is drawn.
func cellsOf(line []rune) int {
	at := 0

	for i := 0; i < len(line); {
		n, c := charAt(line, i)
		i, at = i+n, at+c
	}

	return at
}

// colAtCell is the column of the first character of line that starts at cell
// x or after it, its length past the end.
func colAtCell(line []rune, x int) int {
	i, at := 0, 0
	for i < len(line) && at < x {
		n, c := charAt(line, i)
		i, at = i+n, at+c
	}

	return i
}
