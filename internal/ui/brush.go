package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// rowCell is a cell of a row being drawn: the character that starts in it, ""
// for one a wide character before it takes too, and the escapes it is under.
type rowCell struct {
	text     string
	on, over uint16 // its colors, and what is laid over them
	link     uint16 // the OSC 8 it is a link by
}

// brush draws a row of text cell by cell: the line goes in with its colors,
// what lies on it changes the cells it covers, and row writes them out once.
// Cut and joined around every highlight instead, a line is read again for each.
type brush struct {
	cells []rowCell
	escs  []string // what the numbers in cells stand for, the first for none
	buf   []byte
}

// start begins a new row.
func (b *brush) start() {
	b.cells, b.escs = b.cells[:0], append(b.escs[:0], "")
}

// esc is the number of esc, that of the last one if it is the same.
func (b *brush) esc(esc string) uint16 {
	switch last := len(b.escs) - 1; {
	case esc == "":
		return 0
	case b.escs[last] != esc:
		b.escs = append(b.escs, esc)
	}

	return uint16(len(b.escs) - 1)
}

// text puts cells from to to of styled s on the row, the first of s being cell
// at. A wide character the left edge cuts leaves its other half blank in its
// colors, one the right edge cuts is left out.
func (b *brush) text(s string, at, from, to int) {
	on, link := "", uint16(0)
	st := uint16(0)      // on's number, 0 also for one that has none yet
	onAt, onEnd := 0, -1 // s[onAt:onEnd] is on, while only escapes made it

	b.pad(min(at, to)-from, 0)

	for i := 0; i < len(s); {
		if s[i] == ansi.ESC {
			n := plainEsc(s[i:])
			if n == 0 {
				_, _, n, _ = ansi.DecodeSequence(s[i:], ansi.NormalState, nil)
			}

			switch esc := s[i : i+n]; {
			case esc == "\x1b[m", esc == "\x1b[0m":
				on, onEnd, st = "", -1, 0
			case strings.HasPrefix(esc, "\x1b[") && esc[n-1] == 'm':
				switch {
				case on == "":
					on, onAt, onEnd = esc, i, i+n
				case onEnd == i:
					on, onEnd = s[onAt:i+n], i+n
				default: // text stands between the two
					on, onEnd = on+esc, -1
				}

				st = 0

			case strings.HasPrefix(esc, "\x1b]8;"):
				_, url, _ := strings.Cut(esc[len("\x1b]8;"):], ";")
				link = b.esc(ifElse(url == "\a" || url == "\x1b\\", "", esc))
			}

			i += n

			continue
		}

		n, w := 1, 1
		if s[i] < ' ' || s[i] >= 0x7f || i+1 < len(s) && s[i+1] >= utf8.RuneSelf {
			n, w = clusterAt(s, i)
		}

		if at >= to && w > 0 { // a mark after the last character is still its
			break
		}

		char := s[i : i+n]
		i += n

		if on != "" && st == 0 {
			st = b.esc(on)
		}

		switch {
		case w == 0: // a mark an escape parts from its base, or a control character
			if k := len(b.cells) - 1; k >= 0 && at > from {
				b.cells[k].text += char
			}

		case at >= from && at+w <= to:
			b.cells = append(b.cells, rowCell{text: char, on: st, link: link})
			for range w - 1 {
				b.cells = append(b.cells, rowCell{on: st, link: link})
			}

		case at < from:
			b.pad(min(at+w, to)-from, st)
		}

		at += w
	}
}

// clusterAt is the character at byte i of s: its bytes and its cells.
func clusterAt(s string, i int) (n, cells int) {
	r, n := rune(s[i]), 1
	if r >= utf8.RuneSelf {
		r, n = utf8.DecodeRuneInString(s[i:])
	}

	cells = loneCells(r)
	if cells > 0 && i+n < len(s) && s[i+n] >= utf8.RuneSelf {
		next, _ := utf8.DecodeRuneInString(s[i+n:])
		cells *= b2i(loneCells(next) > 0)
	}

	if cells > 0 {
		return n, cells
	}

	seq, cells := ansi.FirstGraphemeCluster(s[i:], ansi.GraphemeWidth)

	return len(seq), cells
}

// pad puts n blank cells on the row, in the escape numbered on.
func (b *brush) pad(n int, on uint16) {
	for range n {
		b.cells = append(b.cells, rowCell{text: " ", on: on})
	}
}

// paint puts cells from to to in st in place of their own colors.
func (b *brush) paint(from, to int, st style) {
	pre, _ := st.sides()
	on := b.esc(pre)

	for x := max(from, 0); x < min(to, len(b.cells)); x++ {
		b.cells[x].on, b.cells[x].link = on, 0
	}
}

// put draws text, one cell, over cell x.
func (b *brush) put(x int, text string, st style) {
	on, _ := st.sides()
	b.cells[x] = rowCell{text: text, on: b.esc(on)}
}

// row is the cells drawn, the row's own background under them, 0 for none.
func (b *brush) row(bg ink) string {
	under, _ := plain.Background(bg).sides()
	b.buf = append(b.buf[:0], under...)

	var was rowCell

	for i := range b.cells {
		g := &b.cells[i]
		if g.text == "" {
			continue
		}

		if g.on != was.on || g.over != was.over {
			if was.on != 0 || was.over != 0 {
				b.buf = append(append(b.buf, "\x1b[m"...), under...)
			}

			b.buf = append(append(b.buf, b.escs[g.on]...), b.escs[g.over]...)
			was.on, was.over = g.on, g.over
		}

		if g.link != was.link {
			b.buf = append(b.buf, ifElse(g.link == 0, "\x1b]8;;\a", b.escs[g.link])...)
			was.link = g.link
		}

		b.buf = append(b.buf, g.text...)
	}

	if was.link != 0 {
		b.buf = append(b.buf, "\x1b]8;;\a"...)
	}

	if under != "" || was.on != 0 || was.over != 0 {
		b.buf = append(b.buf, "\x1b[m"...)
	}

	return string(b.buf)
}

// spans gives cell ranges a background, in order, their cell 0 being cell x of
// the row; one that starts inside the one before is left out.
// ponytail: the painted text loses its syntax colors, the same trade the
// selection makes; keeping them means laying the background over them.
func (b *brush) spans(spans []cellSpan, x int) {
	at := 0
	for _, sp := range spans {
		if c0, c1 := max(sp.from+x, 0), min(sp.to+x, len(b.cells)); c1 > c0 && c0 >= at {
			b.paint(c0, c1, plain.Background(sp.bg))
			at = c1
		}
	}
}

// probs squiggles the problems on the row, whose first cell is the line's cell
// start; the worst of several over the same cells wins.
func (b *brush) probs(spans []probSpan, start int) {
	for sev := 4; sev > 0; sev-- {
		for _, sp := range spans {
			if sp.sev != sev {
				continue
			}

			on := b.esc(squiggle(sevColor(sev)))
			for x := max(sp.from-start, 0); x < min(sp.to-start, len(b.cells)); x++ {
				b.cells[x].over = on
			}
		}
	}
}

// paintSpans is cells start to end of a styled line with spans painted.
func paintSpans(styled string, spans []cellSpan, start, end int) string {
	var b brush

	b.start()
	b.text(styled, 0, start, end)
	b.spans(spans, -start)

	return b.row(0)
}
