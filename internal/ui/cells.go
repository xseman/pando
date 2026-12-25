package ui

import (
	"math"
	"slices"
	"unicode"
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
// ASCII or another such rune and as wide to every terminal, 0 for one that may
// join its neighbours or that only the width tables know. TestLoneCells holds
// it to what the library says of each.
func loneCells(r rune) int {
	switch {
	case r >= ' ' && r < 0x7f:
		return 1
	case r < utf8.RuneSelf: // a control character takes no cell; tabs are already spaces
		return 0
	case r < 0x0300: // Latin
		return b2i(r > 0xa0 && r != 0xad)
	case r >= 0x0391 && r < 0x0483 && r != 0x03a2, // Greek, Cyrillic
		r >= 0x2010 && r < 0x2028, r >= 0x2190 && r < 0x2200, // punctuation, arrows
		r >= 0x23a0 && r < 0x23cf, r >= 0x2500 && r < 0x25fd, // brackets, boxes, blocks and shapes
		r >= 0x2729 && r < 0x274c, r >= 0x2758 && r < 0x2795: // the stars and marks agents draw with
		return 1
	case r >= 0x3041 && r < 0x3097, r >= 0x30a1 && r < 0x30fb, // kana
		r >= 0x3400 && r < 0x4dc0, r >= 0x4e00 && r < 0xa000, r >= 0xac00 && r < 0xd7a4: // Han, Hangul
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
	for at > 0 && !charBegins(line, at) {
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

// charBegins tells that a character starts at rune i of line by it and the
// rune before alone. Letters that may join are told apart only from where such
// a one starts, the blank before their word at the latest, not from the start
// of the line, which a search asks for at every match.
func charBegins(line []rune, i int) bool {
	if loneCells(line[i-1]) > 0 {
		return loneCells(line[i]) > 0
	}

	if line[i] >= utf8.RuneSelf {
		return false
	}

	n, _ := charAt(line[i-1:i+1], 0) // what joins ASCII after it needs nothing before it to

	return n == 1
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
	_, at := colAtCell(line, math.MaxInt)

	return at
}

// lineSize is what the screen rows and the indent guides need of a line: it is
// measured once, not in every layout after an edit elsewhere.
type lineSize struct {
	text   *rune // the line it measures, by its first rune's address, which an edit changes
	n      int32 // its runes
	cells  int32
	indent int32  // its leading blanks, -1 when it has nothing else
	flat   bool   // every rune is a character of one cell: its columns are its cells
	lone   bool   // every rune is a character of its own, as wide to wcwidth
	blank  bool   // whitespace alone, of any kind
	heads  uint32 // headBit of each of its words, 0 until fileWords asks
	marks  []cellMark
}

// cellMark is a character of a line that is not flat, one every markEvery
// cells: a megabyte in one line is not counted from its start for each row.
type cellMark struct{ col, cells int }

const markEvery = 512

func sizeOf(line []rune) lineSize {
	s := lineSize{n: int32(len(line)), indent: -1, flat: true, lone: true, blank: true}
	if len(line) == 0 {
		return s
	}

	s.text = &line[0]

	for i, r := range line {
		if s.indent < 0 && r != ' ' {
			s.indent = int32(i)
		}

		s.blank = s.blank && unicode.IsSpace(r)
		cells := loneCells(r)
		s.flat, s.lone = s.flat && cells == 1, s.lone && cells > 0
	}

	s.cells = s.n
	if s.flat {
		return s
	}

	col, at := 0, 0
	for col < len(line) {
		n, cells := colAtCell(line[col:], markEvery)
		if col, at = col+n, at+cells; col < len(line) {
			s.marks = append(s.marks, cellMark{col, at})
		}
	}

	s.cells = int32(at)

	return s
}

// size is line i's, from sizes while they hold its text.
func (p *preview) size(i int) lineSize {
	p.sizeAll()

	l := p.plain[i]
	if s := &p.sizes[i]; int(s.n) != len(l) || len(l) > 0 && s.text != &l[0] || !s.known() {
		p.sizes[i] = sizeOf(l)
	}

	return p.sizes[i]
}

// sizeAll gives sizes a place for each line. One left there from another text
// is known by its address.
func (p *preview) sizeAll() {
	if len(p.sizes) != len(p.plain) {
		p.sizes = slices.Grow(p.sizes[:0], len(p.plain))[:len(p.plain)]
	}
}

// measured is the size of every line.
func (p *preview) measured() []lineSize {
	if sameSlice(p.sizesOf, p.plain) && len(p.sizes) == len(p.plain) {
		return p.sizes
	}

	p.sizeAll()

	for i := range p.plain {
		p.size(i)
	}

	p.sizesOf = p.plain

	return p.sizes
}

// known tells a measured line from the zero value; an empty line is blank.
func (s lineSize) known() bool { return s.n > 0 || s.blank }

// cellsTo is the cells of line i before column col.
func (p *preview) cellsTo(i, col int) int {
	s := p.size(i)
	if s.flat {
		return min(col, len(p.plain[i]))
	}

	k, _ := slices.BinarySearchFunc(s.marks, col+1, func(m cellMark, col int) int { return m.col - col })
	from := markBefore(s.marks, k)

	return from.cells + cellsOf(p.plain[i][from.col:col])
}

// markBefore is the mark before the k-th, the line's start before the first.
func markBefore(marks []cellMark, k int) cellMark {
	if k == 0 {
		return cellMark{}
	}

	return marks[k-1]
}

// markAt is the last mark at cell x or before it.
func (s lineSize) markAt(x int) cellMark {
	k, _ := slices.BinarySearchFunc(s.marks, x+1, func(m cellMark, x int) int { return m.cells - x })

	return markBefore(s.marks, k)
}

// colAtCell is the package's colAtCell on a line with these marks.
func (s lineSize) colAtCell(line []rune, x int) (col, at int) {
	from := s.markAt(x)
	col, at = colAtCell(line[from.col:], x-from.cells)

	return from.col + col, from.cells + at
}

// colAtCell is the column of the first character of line that starts at cell
// x or after it, its length past the end, and the cell it starts at.
func colAtCell(line []rune, x int) (col, at int) {
	lone := 0
	if len(line) > 0 {
		lone = loneCells(line[0])
	}

	for col < len(line) && at < x {
		next := 1
		if col+1 < len(line) {
			next = loneCells(line[col+1])
		}

		if lone > 0 && next > 0 { // charAt's first case, each rune looked up once
			col, at, lone = col+1, at+lone, next
			continue
		}

		n, c := charAt(line, col)
		if col, at = col+n, at+c; col < len(line) {
			lone = loneCells(line[col])
		}
	}

	return col, at
}
