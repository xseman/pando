package ui

import (
	"cmp"
	"fmt"
	"image/color"
	"math"
	"math/bits"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/parser"
)

func b2i(b bool) int {
	if b {
		return 1
	}

	return 0
}

type seg struct {
	s     string
	st    style
	ownBg bool // keep the segment's background under a row highlight (badges)
	drawn bool // s carries pando's own styles: its escapes stay
}

// segsKey names pieces that are made once and never changed, for what is drawn
// of them: the same ones, not ones that read the same.
type segsKey struct {
	first *seg
	n     int
}

func keyOfSegs(segs []seg) segsKey {
	if len(segs) == 0 {
		return segsKey{}
	}

	return segsKey{&segs[0], len(segs)}
}

func sg(s string, st style) seg    { return seg{s: s, st: st} }
func sgOwn(s string, st style) seg { return seg{s: s, st: st, ownBg: true} }

// sgDrawn is text pando styled already, an input's or a hover's.
func sgDrawn(s string) seg { return seg{s: s, ownBg: true, drawn: true} }

// text is what the segment draws.
func (x seg) text() string { return ifElse(x.drawn, x.s, noEscapes(x.s)) }

// noEscapes is s without its escapes: in a row, the ones in a name, a title or
// a program's message would read as pando's own. They took no cell.
func noEscapes(s string) string {
	if strings.IndexByte(s, ansi.ESC) < 0 {
		return s
	}

	return strings.ReplaceAll(ansi.Strip(s), "\x1b", "") // one that a match's color cut in two has no end
}

// row paints left segments and right-aligned segments into exactly w cells.
// A non-nil bg is applied to every segment so inner styles don't break it.
func row(w int, bg ink, left []seg, right ...seg) string {
	rw := 0
	for _, r := range right {
		rw += strWidth(r.text())
	}

	if rw > w {
		right, rw = nil, 0
	}

	b := make([]byte, 0, 1024) // on the stack, the row is then made once

	paint := func(x seg) {
		x.s = x.text()
		if bg != 0 && !x.ownBg {
			x.st = x.st.Background(bg)
		}

		if strings.ContainsAny(x.s, "\t\n") {
			b = append(b, x.st.Render(x.s)...)
			return
		}

		pre, suf := x.st.sides()
		b = append(append(append(b, pre...), x.s...), suf...)
	}

	used := 0
	for i, x := range left {
		rem := w - rw - used
		if rem <= 0 {
			break
		}

		x.s = x.text()

		// A segment that fills the row while more text follows ends in … too:
		// the cut shows, whichever segment it falls on.
		sw := strWidth(x.s)
		if sw > rem || sw == rem && slices.ContainsFunc(left[i+1:], func(s seg) bool { return strings.TrimSpace(s.s) != "" }) {
			x.s = truncate(x.s, rem-1, "") + "…"
			sw = strWidth(x.s)
		}

		used += sw

		paint(x)
	}

	if gap := w - rw - used; gap > 0 {
		paint(sg(blank(gap), plain))
	}

	for _, x := range right {
		paint(x)
	}

	return string(b)
}

// segsWidth is the cells segments take.
func segsWidth(ss []seg) int {
	n := 0
	for _, s := range ss {
		n += strWidth(s.s)
	}

	return n
}

// ruled is row with its every cell underlined in the accent: a hairline
// under it, thinner than a ▁, as the tab strip's │ marks a drop between
// tabs, and nothing moves to make room for it.
func ruled(w int, bg ink, left []seg, right ...seg) string {
	fill := sg(blank(w-segsWidth(left)-segsWidth(right)), plain)
	left = append(slices.Clone(left), fill)
	right = slices.Clone(right)

	for _, ss := range [][]seg{left, right} {
		for i := range ss {
			ss[i].st = ss[i].st.Underline(true).UnderlineColor(pal.accent)
		}
	}

	return row(w, bg, left, right...)
}

// markedRow is row, ruled when rule holds: a list's row with a drag's drop
// mark under it or without.
func markedRow(rule bool, w int, bg ink, left []seg, right ...seg) string {
	if rule {
		return ruled(w, bg, left, right...)
	}

	return row(w, bg, left, right...)
}

// fadedRow is row s, w cells wide, as the place a drag picked it up from:
// without its colors, its edge dashed.
func fadedRow(s string, w int) string {
	return dim.Render("╎" + ansi.Cut(ansi.Strip(s), 1, w))
}

// fit truncates or pads a pre-styled line to exactly w cells.
func fit(s string, w int) string { return fitWith(s, w, "") }

// fitWith is fit(s, w)+tail in one allocation.
func fitWith(s string, w int, tail string) string { return fitFrom(s, strWidth(s), w, tail) }

// fitFrom is fitWith(s, w, tail) for an s that is sw cells wide.
func fitFrom(s string, sw, w int, tail string) string {
	if w <= 0 {
		return tail
	}

	// Truncate counts some clusters narrower than StringWidth does (1️⃣):
	// cut a cell shorter until the row fits.
	for lim := w; sw > w; lim-- {
		s = truncate(s, lim, "")
		sw = strWidth(s)
	}

	var b strings.Builder

	b.Grow(len(s) + len("\x1b[m") + w - sw + len(tail))
	b.WriteString(s)
	b.WriteString("\x1b[m")

	for range w - sw {
		b.WriteByte(' ')
	}

	b.WriteString(tail)

	return b.String()
}

// cutHead is the head of s at most n cells wide, cut between graphemes, its
// styles left open; s itself when it fits.
func cutHead(s string, n int) string {
	head, _ := cutHeadAt(s, n)
	return head
}

// cutHeadAt is cutHead and the cell that head ends at.
func cutHeadAt(s string, n int) (head string, w int) {
	for i, state := 0, ansi.NormalState; i < len(s); {
		if k, cells := plainRun(s[i:]); k > 0 && state == ansi.NormalState {
			if w+cells <= n {
				w, i = w+cells, i+k
				continue
			}

			for j := range s[i : i+k] { // one cell a character: cut at the (n-w)th
				if w == n {
					return s[:i+j], w
				}

				w++
			}
		}

		if k := plainEsc(s[i:]); k > 0 && state == ansi.NormalState {
			i += k
			continue
		}

		_, sw, k, next := ansi.DecodeSequence(s[i:], state, nil)
		if sw > 0 && s[i] < utf8.RuneSelf { // a byte at a time: cut where StringWidth does, 0🏽 one cluster
			var seq string

			seq, sw = ansi.FirstGraphemeCluster(s[i:], ansi.GraphemeWidth)
			k = len(seq)
		}

		if sw > 0 && w+sw > n {
			return s[:i], w
		}

		w, i, state = w+sw, i+k, next
	}

	return s, w
}

// cutTail is ansi.TruncateLeft(s, n, ""): s past its first n cells, the
// escapes among them kept, a cluster the cut splits kept whole; but a digit
// and the mark after it, 1️⃣, are the cells they take, not one.
// plainRun's characters are counted without segmenting them, which
// TruncateLeft does to each, its loop otherwise.
func cutTail(s string, n int) string {
	tail, _ := cutTailAt(s, n)
	return tail
}

// cutTailAt is cutTail and the cell that tail starts at: n, or one before it
// where the cut splits a cluster.
func cutTailAt(s string, n int) (tail string, at int) {
	if n <= 0 {
		return s, n
	}

	var b strings.Builder

	w, pstate := 0, parser.GroundState

	for i := 0; i < len(s); {
		if pstate == parser.GroundState { // inside an escape there is no text to run
			k, cells := plainRun(s[i:])
			if k > 0 && w+cells <= n {
				w, i = w+cells, i+k
				continue
			}

			for j := range s[i : i+k] { // one cell a character: the rest from the (n-w)th
				if w == n {
					return b.String() + s[i+j:], n
				}

				w++
			}

			if k = plainEsc(s[i:]); k > 0 {
				b.WriteString(s[i : i+k])

				i += k

				continue
			}
		}

		state, action := parser.Table.Transition(pstate, s[i])
		if state == parser.Utf8State || action == parser.PrintAction && strings.HasPrefix(s[i+1:], "\ufe0f") { // 1️⃣ is one cluster of two cells
			cluster, cw := ansi.FirstGraphemeCluster(s[i:], ansi.GraphemeWidth)
			if w += cw; w > n {
				return b.String() + s[i:], w - cw
			}

			i += len(cluster)

			continue
		}

		switch action {
		case parser.PrintAction:
			w++
			if w > n {
				return b.String() + s[i:], n
			}

			i++

			continue

		case parser.ExecuteAction: // a control among the cells cut goes with them
			i++
			continue
		}

		b.WriteByte(s[i])
		i++
		pstate = state
	}

	return b.String(), n
}

// strWidth is ansi.StringWidth, which segments every character into its
// grapheme cluster, with plainRun's characters counted without that.
func strWidth(s string) int {
	w, _ := measure(s)

	return w
}

// truncate is ansi.Truncate(s, w, tail), a text that fits measured as strWidth
// does.
func truncate(s string, w int, tail string) string {
	if strWidth(s) <= w {
		return s
	}

	return ansi.Truncate(s, w, tail)
}

// measure is strWidth(s), and whether s is plain: plainRun's text and
// plainEsc's escapes alone, which wcSafe leaves as they are.
func measure(s string) (w int, plain bool) {
	pstate := parser.GroundState
	plain = true

	for i := 0; i < len(s); i++ {
		if pstate == parser.GroundState {
			if n, cells := plainRun(s[i:]); n > 0 {
				w += cells
				i += n - 1

				continue
			}

			if n := plainEsc(s[i:]); n > 0 {
				i += n - 1
				continue
			}
		}

		plain = false

		state, action := parser.Table.Transition(pstate, s[i])
		if action == parser.PrintAction || state == parser.Utf8State {
			cluster, cw := ansi.FirstGraphemeCluster(s[i:], ansi.GraphemeWidth)
			w += cw
			i += len(cluster) - 1
			pstate = parser.GroundState

			continue
		}

		pstate = state
	}

	return w, plain
}

// spaces is what blank cuts its answer from: rows are padded everywhere.
var spaces = strings.Repeat(" ", 512)

func blank(w int) string {
	if w > len(spaces) {
		return strings.Repeat(" ", w)
	}

	return spaces[:max(w, 0)]
}

// pad fits s into w cells, truncated with … or padded, on the left when right.
func pad(s string, w int, right bool) string {
	s = truncate(s, w, "…")
	if right {
		return blank(w-strWidth(s)) + s
	}

	return s + blank(w-strWidth(s))
}

// wcSafe rewrites each cluster of frame that wcwidth measures other than
// its grapheme width, the width every row is laid out in, as its first rune
// padded to that width: ⚠️ (2 cells, 1 to wcwidth) becomes "⚠ ", 👍🏽 (2, 4)
// "👍". Until the terminal answers mode 2027 Bubble Tea places cells by
// wcwidth, while tmux draws ⚠️ wide: the renderer's idea of the rest of the
// row is then a cell off, and its next partial redraw lands there.
func wcSafe(frame string) string {
	if _, plain := measure(frame); plain {
		return frame
	}

	var b strings.Builder

	whole, safe := frame, true // safe: nothing replaced yet, nothing copied: most rows come back as they are
	keep := func(s string) {
		if !safe {
			b.WriteString(s)
		}
	}

	for state := ansi.NormalState; frame != ""; {
		// A plain run is one cell a character either way.
		if n, _ := plainRun(frame); n > 0 && state == ansi.NormalState {
			keep(frame[:n])
			frame = frame[n:]

			continue
		}

		if n := plainEsc(frame); n > 0 && state == ansi.NormalState { // no width to either
			keep(frame[:n])
			frame = frame[n:]

			continue
		}

		seq, w, n, next := ansi.DecodeSequence(frame, state, nil)
		if w == 0 && frame[0] == ansi.ESC { // an escape: no width to either
			keep(seq)

			frame, state = frame[n:], next

			continue
		}

		if w > 0 && frame[0] < utf8.RuneSelf { // DecodeSequence takes ASCII a byte at a time: cut where StringWidth does, which keeps 1️⃣ one cluster
			seq, w = ansi.FirstGraphemeCluster(frame, ansi.GraphemeWidth)
			n = len(seq)
		}

		at := len(whole) - len(frame) // where seq starts
		frame, state = frame[n:], next

		if ansi.WcWidth.StringWidth(seq) == w { // escapes too: 0 either way
			keep(seq)
			continue
		}

		if safe { // the first cluster to replace: what came before it as it was
			safe = false

			b.Grow(len(whole))
			b.WriteString(whole[:at])
		}

		r, _ := utf8.DecodeRuneInString(seq)
		base := string(r)

		// A lone regional indicator has no safe rune, and a zero-width one
		// (U+06DD prepends) would join the next cluster.
		bw := ansi.WcWidth.StringWidth(base)
		if bw == 0 || bw > w || bw != strWidth(base) {
			base, bw = "", 0
		}

		b.WriteString(base + blank(w-bw))
	}

	if safe {
		return whole
	}

	return b.String()
}

// noControls is a row without the control characters and escapes that are none
// of pando's own: a file's name, its text and a commit's subject hold any, and
// Bubble Tea passes some on to the terminal, which acts on them. Colors, links
// and caretMark stay. What goes takes no cell, so the row keeps its width.
func noControls(row string) string {
	var b strings.Builder

	from := 0 // the text from here to i stays

	for i := asciiEnd(row, 0); i < len(row); i = asciiEnd(row, i) {
		if n := plainEsc(row[i:]); n > 0 {
			i += n
			continue
		}

		r, n := utf8.DecodeRuneInString(row[i:])
		if !unicode.IsControl(r) && (n > 1 || row[i] >= 0xa0) { // a byte under it that is no UTF-8 is a control character too
			i += n
			continue
		}

		seq, _, n, _ := ansi.DecodeSequence(row[i:], ansi.NormalState, nil)
		if seq != caretMark && !foreignLink(seq) {
			b.WriteString(row[from:i])
			from = i + n
		}

		i += n
	}

	if from == 0 {
		return row
	}

	b.WriteString(row[from:])

	return b.String()
}

// foreignLink reports a whole OSC, as a link is, with letters plainEsc knows
// none of and no control character in it.
func foreignLink(seq string) bool {
	body, ok := strings.CutPrefix(seq, "\x1b]")
	ok = ok && (strings.HasSuffix(body, "\a") || strings.HasSuffix(body, "\x1b\\"))

	return ok && utf8.ValidString(body) && !strings.ContainsFunc(strings.TrimRight(body, "\a\x1b\\"), unicode.IsControl)
}

// asciiEnd is where the printable ASCII at s[i:] ends. It reads eight bytes at
// a time: in m the top bit is set of each that is over 0x7f, under a blank or
// 0x7f itself, the first of them for sure.
func asciiEnd(s string, i int) int {
	const ones = 0x0101010101010101

	for ; i+8 <= len(s); i += 8 {
		c := s[i : i+8]
		x := uint64(c[0]) | uint64(c[1])<<8 | uint64(c[2])<<16 | uint64(c[3])<<24 | uint64(c[4])<<32 | uint64(c[5])<<40 | uint64(c[6])<<48 | uint64(c[7])<<56

		if m := (x | (x - ones*' ') | (x + ones)) & (ones * 0x80); m != 0 {
			return i + bits.TrailingZeros64(m)/8
		}
	}

	for i < len(s) && s[i] >= ' ' && s[i] < 0x7f {
		i++
	}

	return i
}

// isPrintable reports s to be printable ASCII alone.
func isPrintable(s string) bool { return asciiEnd(s, 0) == len(s) }

// plainEsc is the length of the escape s starts with when it is a whole CSI
// without intermediate bytes or an OSC of printable ASCII, as a row's colors
// and links are; 0 for any other, which is left to the parser.
func plainEsc(s string) int {
	if len(s) < 3 || s[0] != ansi.ESC {
		return 0
	}

	switch s[1] {
	case '[':
		for i := 2; i < len(s) && s[i] >= '0' && s[i] < 0x7f; i++ {
			if s[i] >= '@' {
				return i + 1
			}
		}

	case ']':
		switch i := asciiEnd(s, 2); {
		case i < len(s) && s[i] == ansi.BEL:
			return i + 1
		case i+1 < len(s) && s[i] == ansi.ESC && s[i+1] == '\\':
			return i + 2
		}
	}

	return 0
}

// plainRune reports a rune of two bytes or more that is one cell to wcwidth
// and to its grapheme width alike and no part of its neighbours' clusters: the
// letters of Europe, punctuation, arrows, technical and box drawing, blocks and
// shapes (◽◾ are wide), ✓ ✕ and theirs, and the icon fonts' private use area.
func plainRune(r rune) bool {
	switch {
	case r < 0x2010:
		return r >= 0xae && r < 0x300 || r >= 0x370 && r < 0x483 || r >= 0x48a && r < 0x530
	case r < 0x2500:
		return r < 0x2028 || r >= 0x2190 && r < 0x231a || r >= 0x232b && r < 0x23e9
	}

	return r <= 0x25fc || r >= 0x270c && r < 0x2728 || r >= 0xe000 && r < 0xf900 || r >= 0xf0000 && r < 0xffffe
}

// plainRun measures the text s starts with that is printable ASCII and
// plainRune's: n is its length in bytes and cells in characters, less the last
// one when other text follows, which a mark there would join.
func plainRun(s string) (n, cells int) {
	last, i := 0, 0
	for i < len(s) {
		if j := asciiEnd(s, i); j > i {
			last, i, cells = j-1, j, cells+j-i
			continue
		}

		r, size := utf8.DecodeRuneInString(s[i:])
		if !plainRune(r) {
			break
		}

		last, i, cells = i, i+size, cells+1
	}

	if i < len(s) && s[i] >= utf8.RuneSelf && cells > 0 {
		return last, cells - 1
	}

	return i, cells
}

// fieldText is the cell a field's text starts at, after its lead.
func fieldText(lead string) int { return 2 + len([]rune(lead)) + b2i(lead != "") }

// field is a panel's text box, one row w cells wide: its lead, the text and
// right on the input's own background, one column in from the panel's sides.
func field(in *textBox, w int, lead string, dark bool, right ...seg) string {
	tw := w - fieldText(lead) - segsWidth(right) - 2
	if tw < 1 {
		return blank(w)
	}

	in.SetStyles(inputStyles(dark))
	in.SetWidth(tw)
	text := truncate(realCaret(in.View()), tw, "")

	left := []seg{sg(blank(1)+lead+blank(fieldText(lead)-2-len([]rune(lead))), dim), sgDrawn(underBg(text, pal.inputBg))} // the input leaves its caret cell, and the cells after its resets, bare

	return " " + row(w-2, pal.inputBg, left, append(slices.Clone(right), sg(" ", plain))...) + " "
}

// hoverBox puts pre-styled lines in a box by the mouse, under the pointer, or
// over it when there is no room below: VS Code's hover.
func (m *Model) hoverBox(lines []string) (box []string, x, y int) {
	iw := 0
	for _, l := range lines {
		iw = max(iw, strWidth(l)+2)
	}

	f := frameOf()
	side := f.st.Render(frameSide)
	box = append(box, f.titled(m, iw+2, "", seg{}))

	for _, l := range lines {
		box = append(box, side+row(iw, 0, []seg{sgDrawn(" " + l)})+side)
	}

	box = append(box, f.bottom(iw+2))

	x, y = max(min(m.mouseX+2, m.w-iw-2), 0), m.mouseY+1
	if y+len(box) > m.panelH() { // above the pointer instead, over the frame's bottom edge from the status bar
		y = max(min(m.mouseY, m.panelH())-len(box), 0)
	}

	return box, x, y
}

// center places s in the middle of w cells.
func center(s string, w int) string {
	sw := strWidth(s)
	if sw >= w {
		return truncate(s, max(w, 0), "")
	}

	l := (w - sw) / 2

	return blank(l) + s + blank(w-sw-l)
}

// chevron is a tree node's twistie and the space after it.
func chevron(open bool) string {
	if open {
		return icTwistyD.s() + " "
	}

	return icTwistyR.s() + " "
}

// foldSeg is the fold cell of a heading that folds: its chevron while it is
// folded or under the mouse, blank otherwise.
func foldSeg(open, hovered bool) seg {
	if open && !hovered {
		return sg(" ", plain)
	}

	return sg(strings.TrimSpace(chevron(open)), dim)
}

// guides is a tree's active indent guide, VS Code's: lit at level lit on the
// rows after act through end, the ones under it. The zero value lights none.
type guides struct{ act, end, lit int }

// activeGuide is the guide lit among n rows depth(i) levels deep: the
// selection's when it has rows under it, else its parent's; none at the root.
func activeGuide(n, sel int, depth func(int) int) guides {
	if sel < 0 || sel >= n {
		return guides{}
	}

	act := sel
	if d := depth(sel); sel+1 == n || depth(sel+1) <= d { // nothing under it: its parent
		act = -1

		for j := sel - 1; j >= 0; j-- {
			if depth(j) < d {
				act = j
				break
			}
		}
	}

	if act < 0 {
		return guides{}
	}

	end, lit := act, depth(act)
	for end+1 < n && depth(end+1) > lit {
		end++
	}

	return guides{act, end, lit}
}

// list is a windowed selection: the wheel scrolls the view only, keys move
// the selection and snap the view to it. sel -1 = nothing selected yet.
// bar is the mouse on its scrollbar, which draws the slider held or hovered.
type list struct {
	sel, top int
	bar      barState
	barred   kept[[2]string] // the rows with their cell of the scrollbar, as last drawn
}

func (l *list) clamp(n, h int) {
	if l.sel >= n {
		l.sel = n - 1
	}

	l.top = max(min(l.top, n-h), 0)
}

// navDelta is how far key s moves the selection of a list of n rows, h of them
// in view; ok is false for a key that does not.
func navDelta(s string, n, h int) (d int, ok bool) {
	switch s {
	case "up", "k":
		return -1, true
	case "down", "j":
		return 1, true
	case "pgup":
		return -h, true
	case "pgdown":
		return h, true
	case "g", "home":
		return -n, true
	case "G", "end":
		return n, true
	}

	return 0, false
}

func (l *list) move(d, n, h int) {
	if n == 0 {
		return
	}

	if l.sel < 0 {
		l.sel = 0
	} else {
		l.sel = max(0, min(n-1, l.sel+d))
	}

	l.snap(h)
}

func (l *list) snap(h int) {
	if l.sel < l.top {
		l.top = l.sel
	}

	if h > 0 && l.sel >= l.top+h {
		l.top = l.sel - h + 1
	}
}

func (l *list) wheel(d, n, h int) { l.top = max(0, min(l.top+d, n-h)) }

func (l *list) at(y, n int) int {
	if i := l.top + y; y >= 0 && i < n {
		return i
	}

	return -1
}

// render draws rows top..top+h with a right-edge scrollbar on overflow.
func (l *list) render(w, h, n int, rowFn func(i, w int) string) []string {
	return l.renderBar(w, h, n, 0, rowFn)
}

// renderBar is render with the scrollbar kept off the first skip lines, rows
// that stay put while the rest scrolls; those get the bar's column too. The
// bar is the editor's: a slider over a solid track.
func (l *list) renderBar(w, h, n, skip int, rowFn func(i, w int) string) []string {
	out := make([]string, max(h, 0))
	bar := n > h && w > 1
	rw := w

	var cells []string

	if bar { // the geometry a click on it reads back (listBar)
		rw = w - 1
		cells = vbar{n - skip, h - skip, l.top}.cells(l.bar)
	}

	for y := range out {
		lw := rw
		if y < skip {
			lw = w
		}

		line := blank(lw)
		if i := l.top + y; i < n {
			line = rowFn(i, lw)
		}

		if bar && y >= skip {
			line = l.barred.row(y-skip, [2]string{line, cells[y-skip]}, func(k [2]string) string { return k[0] + k[1] })
		}

		out[y] = line
	}

	return out
}

// vbar is the geometry of VS Code's editor scrollbar: n rows in all, h of
// them in view from top. The editor and the terminals keep their last column
// for it, as VS Code keeps the scrollbar's width off the text. The editor's
// horizontal bar is the same geometry turned on its side: n cells of the
// widest line, h of them in view from p.left.
type vbar struct{ n, h, top int }

// on reports rows out of view, which is when the slider shows.
func (b vbar) on() bool { return b.h > 0 && b.n > b.h }

// thumb is the slider's first row and its height.
func (b vbar) thumb() (y, sh int) {
	sh = max(1, b.h*b.h/max(b.n, 1))
	y = max(min(b.top, b.n-b.h), 0) * (b.h - sh) / max(b.n-b.h, 1)

	return y, sh
}

// topAt is the first top that puts the slider's first row at row y,
// clamped to what can scroll: thumb and topAt round the same way.
func (b vbar) topAt(y int) int {
	_, sh := b.thumb()

	span := b.h - sh
	if span <= 0 {
		return 0
	}

	y = max(min(y, span), 0)

	return (y*(b.n-b.h) + span - 1) / span
}

// cells are the bar's column, one cell a row: the slider in the cell's right
// half over the rows in view, as thin as hcells', on the track
// (scrollbar_track, blank without one), and blanks when everything fits.
func (b vbar) cells(s barState) []string {
	out := make([]string, max(b.h, 0))
	if !b.on() {
		for i := range out {
			out[i] = " "
		}

		return out
	}

	on := plain.Background(pal.trackBg)
	slider, track := on.Foreground(s.slider(b)).Render("▐"), on.Render(" ")

	ty, sh := b.thumb()
	for i := range out {
		if i >= ty && i < ty+sh {
			out[i] = slider
		} else {
			out[i] = track
		}
	}

	return out
}

// markSet is how marked draws a kind of row, 1, 2 or both: its color, and
// its rank where kinds share a half.
type markSet struct {
	cols [4]ink
	rank [4]int
}

// diffMarks are a diff's: red deletions over green additions over blue
// changed lines. probMarks are a file's problems: red errors over yellow
// warnings.
func diffMarks() markSet {
	return markSet{[4]ink{0, pal.diffDelMark, pal.diffAddMark, pal.diffModMark}, [4]int{0, 3, 2, 1}}
}

func probMarks() markSet {
	return markSet{[4]ink{0, pal.errc, pal.warn, pal.errc}, [4]int{0, 3, 1, 3}}
}

// markRun is a run of rows from up to to, each marked, with the kinds in it.
type markRun struct {
	from, to int
	kind     byte
}

// barRuns are the runs of marked rows in kinds, a row's bits each.
func barRuns(kinds []byte) (runs []markRun) {
	for r := 0; r < len(kinds); r++ {
		if kinds[r] == 0 {
			continue
		}

		run := markRun{from: r}
		for ; r < len(kinds) && kinds[r] != 0; r++ {
			run.kind |= kinds[r]
		}

		run.to = r
		runs = append(runs, run)
	}

	return runs
}

// marked are the bar's cells with marks on them, as VS Code's overview
// ruler draws a diff's changes (diffMarks) or a file's problems
// (probMarks).
func (b vbar) marked(s barState, runs []markRun, set markSet) []string {
	out := b.cells(s)
	b.mark(out, s, runs, set)

	return out
}

// mark puts marks on the bar's cells in out; a run of marked rows is one mark
// of the kinds in it. Each cell is barSlots marks from top to bottom, and
// row r lands on slot r*slots*h/n (slotOf), so no mark is too short to show;
// where marks share a slot the higher rank shows. Off the slider a cell is
// the block glyph and the two colors, of the track and its marks, that draw
// its slots best (markCell); on the slider a mark is the cell's left half in
// its own color, beside the slider.
func (b vbar) mark(out []string, s barState, runs []markRun, set markSet) {
	if !b.on() || len(runs) == 0 {
		return
	}

	slot := make([]byte, barSlots*b.h)
	put := func(i int, k byte) {
		if set.rank[k] > set.rank[slot[i]] {
			slot[i] = k
		}
	}

	for _, run := range runs {
		if b.n < len(slot) { // a row is taller than a slot and marks its first
			for r := run.from; r < run.to; r++ {
				put(b.slotOf(r), run.kind)
			}

			continue
		}

		// The rows over the view, in it and under it each take slots that
		// follow one another.
		for _, part := range [3][2]int{{0, b.top}, {b.top, b.top + b.h}, {b.top + b.h, b.n}} {
			from, to := max(run.from, part[0]), min(run.to, part[1])
			if from >= to {
				continue
			}

			for i := b.slotOf(from); i <= b.slotOf(to-1); i++ {
				put(i, run.kind)
			}
		}
	}

	ty, sh := b.thumb()

	for i := range b.h {
		cell := [barSlots]byte(slot[barSlots*i : barSlots*(i+1)])
		if cell == ([barSlots]byte{}) {
			continue
		}

		if i >= ty && i < ty+sh {
			top := byte(0)
			for _, k := range cell {
				if set.rank[k] > set.rank[top] {
					top = k
				}
			}

			out[i] = fg(set.cols[top]).Background(s.slider(b)).Render("▌")

			continue
		}

		out[i] = markCell(cell, set)
	}
}

// barSlots are the marks a scrollbar cell holds, top to bottom: the eighths
// the block glyphs draw.
const barSlots = 8

// barGlyphs are the block glyphs a marked cell can be, with how many of its
// slots the foreground fills, from the top (up) or from the bottom.
var barGlyphs = []struct {
	g  string
	n  int
	up bool
}{{" ", 0, false}, {"▁", 1, false}, {"▂", 2, false}, {"▃", 3, false}, {"▄", 4, false}, {"▅", 5, false}, {"▆", 6, false}, {"▇", 7, false}, {"█", 8, false}, {"▔", 1, true}, {"▀", 4, true}}

// markCell is the glyph and the two colors, each the track's (kind 0) or a
// mark's, that show the cell's slots best: a mark drawn as another or the
// track drawn as a mark costs 1, a mark drawn as track 3, a mark missing
// from the cell altogether 100. Without a track color (the terminal theme)
// the track is the terminal's own background and never a foreground.
func markCell(cell [barSlots]byte, set markSet) string {
	k := markedCell{cell: cell, set: set, track: pal.trackBg}

	// Seven bits a slot never carry into each other: kinds are under four.
	h := uint64(set.cols[1])<<32 ^ uint64(pal.trackBg)
	for _, b := range cell {
		h = h*4 + uint64(b)
	}

	at := &markedCells[h*0x9e3779b97f4a7c15>>55]
	if c := at.Load(); c != nil && c.cell == k.cell && c.set == k.set && c.track == k.track {
		return c.out
	}

	k.out = drawMarkCell(cell, set)
	at.Store(&k)

	return k.out
}

// markedCell is a cell markCell drew, over a track of color track.
type markedCell struct {
	cell  [barSlots]byte
	set   markSet
	track ink
	out   string
}

// markedCells holds the cells drawn where they hash to, as sidesCache does.
var markedCells [1 << 9]atomic.Pointer[markedCell]

func drawMarkCell(cell [barSlots]byte, set markSet) string {
	var have [4]bool
	for _, k := range cell {
		have[k] = true
	}

	type pick struct {
		g     string
		f, bg byte
	}

	var best pick

	bestCost := -1

	for f := range byte(4) {
		for bg := range byte(4) {
			if f != 0 && !have[f] || bg != 0 && !have[bg] || f == bg || f == 0 && pal.trackBg == 0 {
				continue
			}

			for _, gl := range barGlyphs {
				var shown [4]bool

				cost := 0

				for j, want := range cell {
					got := bg
					if gl.up && j < gl.n || !gl.up && j >= barSlots-gl.n {
						got = f
					}

					shown[got] = true

					switch {
					case got == want:
					case want != 0 && got == 0:
						cost += 3
					default:
						cost++
					}
				}

				for k := 1; k < 4; k++ {
					if have[k] && !shown[k] {
						cost += 100
					}
				}

				if bestCost < 0 || cost < bestCost {
					best, bestCost = pick{gl.g, f, bg}, cost
				}
			}
		}
	}

	return paintCell(best.g, best.f, best.bg, set)
}

// paintCell draws glyph g in kind f's color over kind bg's, kind 0 the
// track's.
func paintCell(g string, f, bg byte, set markSet) string {
	col := func(k byte) ink { return ifElse(k == 0, pal.trackBg, set.cols[k]) }

	st := plain
	if c := col(bg); c != 0 {
		st = st.Background(c)
	}

	if g != " " {
		st = st.Foreground(col(f))
	}

	return st.Render(g)
}

// slotOf is the slot row r of the content is marked on: r*slots*h/n, kept
// on the slider while r is in view and off it while not, as thumb scales the
// slider so its ends meet the track's.
func (b vbar) slotOf(r int) int {
	i := r * barSlots * b.h / b.n
	ty, sh := b.thumb()
	lo, hi := barSlots*ty, barSlots*(ty+sh)-1

	switch {
	case r >= b.top && r < b.top+b.h:
		return max(min(i, hi), lo)
	case r < b.top:
		return max(min(i, lo-1), 0)
	}

	return min(max(i, hi+1), barSlots*b.h-1)
}

// hcells is the bar laid along a row, b.h cells: a lower half block (▄)
// a cell, in the slider's color over the columns in view and the track's
// (scrollbar_track, blank without one) elsewhere; blanks when it all fits.
func (b vbar) hcells(s barState) string {
	if !b.on() {
		return blank(max(b.h, 0))
	}

	half := func(c ink, n int) string {
		if c == 0 {
			return blank(max(n, 0))
		}

		return fg(c).Render(strings.Repeat("▄", max(n, 0)))
	}
	x, sw := b.thumb()

	return half(pal.trackBg, x) + half(s.slider(b), sw) + half(pal.trackBg, b.h-x-sw)
}

// withBar fits lines to w-1 columns and puts b's column after them, h rows.
func (m *Model) withBar(lines []string, w int, b vbar, s barState) []string {
	return m.withCells(lines, w, b.cells(s))
}

// withCells puts a bar's cells in the last of w columns, beside lines.
func (m *Model) withCells(lines []string, w int, cells []string) []string {
	out := make([]string, len(cells))

	for i := range out {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}

		out[i] = m.fit(line, max(w-1, 0), cells[i])
	}

	return out
}

// memo holds a pure function's answers for this frame and the last: most
// of a frame's rows are the last one's, and measuring or cutting a row
// costs about as much as drawing it.
type memo[K comparable, V any] struct{ now, was map[K]V }

// get is f's answer for k, the one the last frame got where it asked.
func (c *memo[K, V]) get(k K, f func() V) V {
	v, ok := c.now[k]
	if ok {
		return v
	}

	if v, ok = c.was[k]; !ok {
		v = f()
	}

	if c.now == nil {
		c.now = map[K]V{}
	}

	c.now[k] = v

	return v
}

// frame starts a frame: the answers of the one before the last go, their
// map kept for this frame's.
func (c *memo[K, V]) frame() {
	c.was, c.now = c.now, c.was
	clear(c.now)
}

// kept remembers rows by their place: one made of the pieces it was made of
// last time is the row made then. Most of a frame is the last one's and equal
// strings are mostly the same string, so where a memo hashes and reads every
// one, this only looks.
type kept[K comparable] struct {
	in  []K
	out []string
}

// row is row i, made of k by f. The rows are asked for from the first.
func (c *kept[K]) row(i int, k K, f func(K) string) string {
	if i < len(c.in) && c.in[i] == k {
		return c.out[i]
	}

	s := f(k)

	if i < len(c.in) {
		c.in[i], c.out[i] = k, s
	} else {
		c.in, c.out = append(c.in, k), append(c.out, s)
	}

	return s
}

// fitKey is what fitWith fits: s to w cells, then tail.
type fitKey struct {
	s, tail string
	w       int
}

// fit is fitWith(s, w, tail) made safe, remembered for the frame and the next.
func (m *Model) fit(s string, w int, tail string) string {
	return m.fits.get(fitKey{s, tail, w}, func() string {
		sw, plain := measure(s)

		out := fitFrom(s, sw, w, tail)
		if plain {
			return out
		}

		return m.safe(out)
	})
}

// safe is row s as the terminal on hand can show it: noControls, and wcSafe
// until it measures text as pando does. All a frame is made of goes through it,
// once while it stays.
func (m *Model) safe(s string) string {
	s = noControls(s)
	if m.graphemes {
		return s
	}

	return wcSafe(s)
}

// scrollDrag follows a drag on a scrollbar: geo reads the bar as it is, to
// scrolls to a top, and off is where on the slider it was picked up.
type scrollDrag struct {
	id    string // the bar's owner: "editor", "editor-h", "session" or "terminal"
	geo   func() vbar
	to    func(top int) tea.Cmd
	y0    int // the screen row of the bar's first row, or column when horiz
	off   int
	horiz bool // the bar runs along a row: the mouse's column moves it
}

// barClick starts dragging bar b from a left click at its row y, which is
// screen row y0+y: on the slider it is grabbed where it was hit, on the track
// the slider jumps to put its middle there first, as VS Code's does.
func (m *Model) barClick(id string, y, y0 int, geo func() vbar, to func(top int) tea.Cmd) tea.Cmd {
	b := geo()
	if !b.on() {
		return nil
	}

	ty, sh := b.thumb()

	var cmd tea.Cmd

	off := y - ty
	if off < 0 || off >= sh {
		off = sh / 2
		cmd = to(b.topAt(y - off))
	}

	m.drag = &drag{kind: dragScroll, bar: &scrollDrag{id: id, geo: geo, to: to, y0: y0, off: off}}

	return cmd
}

// hbarClick is barClick for a bar along a row: x is the click's column on it,
// x0 the screen column of the bar's first cell.
func (m *Model) hbarClick(id string, x, x0 int, geo func() vbar, to func(left int) tea.Cmd) tea.Cmd {
	cmd := m.barClick(id, x, x0, geo, to)
	if m.barActive(id) {
		m.drag.bar.horiz = true
	}

	return cmd
}

// barDragTo moves the dragged slider with the mouse at screen cell (x, y).
func (m *Model) barDragTo(d *scrollDrag, x, y int, release bool) tea.Cmd {
	if release {
		m.drag = nil
		return nil
	}

	if d.horiz {
		y = x
	}

	return d.to(d.geo().topAt(y - d.y0 - d.off))
}

// barActive reports bar id's slider held by the mouse.
func (m *Model) barActive(id string) bool {
	return m.drag != nil && m.drag.kind == dragScroll && m.drag.bar.id == id
}

// barPoint is the scrollbar cell under the pointer: its bar's id and the row
// along it, or the column for a bar along a row. Each bar's hit test notes
// it as the mouse passes, which is all a hover needs.
type barPoint struct {
	id string
	at int
}

// barState is the mouse on a scrollbar: holding its slider, or over the bar
// at row at.
type barState struct {
	held, over bool
	at         int
}

// barState is bar id's state, read where the bar is drawn: the slider may
// have scrolled away from under a resting pointer since.
func (m *Model) barState(id string) barState {
	return barState{held: m.barActive(id), over: m.overBar.id == id, at: m.overBar.at}
}

// slider is the slider's color on bar b: scrollbar_slider_active while held,
// scrollbar_slider_hover while the pointer rests on it, as VS Code's slider
// shades under the pointer.
func (s barState) slider(b vbar) ink {
	ty, sh := b.thumb()

	switch {
	case s.held:
		return pal.sliderActiveBg
	case s.over && s.at >= ty && s.at < ty+sh:
		return pal.sliderHoverBg
	}

	return pal.sliderBg
}

// filterLead stands before the text of a panel's filter: the key that opens it.
const filterLead = "/"

// filter is a view's Ctrl+F query line, shown under the view header.
type filter struct {
	input   textBox
	on      bool
	editing bool
}

func newFilter() filter {
	f := filter{input: newTextBox()}
	f.input.Prompt = ""
	f.input.Placeholder = "Filter"

	return f
}

// item is one modal entry; run is nil for informational rows.
type item struct {
	label  string
	hint   string
	run    func(m *Model) tea.Cmd
	sub    func(m *Model) *modal // the menu a menu's row has beside it (openBeside)
	inline string                // dimmed text right after the label
	detail string                // a muted second row under the label, shown while it is selected
	search string                // what the filter matches instead of the label
	group  string                // the heading it is filed under; a prefixed picker's only after ":"
	// segs and right draw the row in their own colors in place of label and
	// hint, which stay its plain text: quick open's Sessions tree.
	segs, right []seg
	more        []item // rows drawn under it as part of it, a dashed rule around them: a profile's further limits
	file        string // a file's path: the row draws its icon, and in the name view its name before its folder

	// The flags last, in one word: quick open copies a worktree's files.
	styled bool  // label carries its own styles (keycaps, headings)
	always bool  // listed whatever the filter: on top while browsing, after a query's matches
	cont   bool  // the detail row of the selected item above it, placed by focus
	part   bool  // one of the more rows of the item above it, selected with it
	opens  bool  // choosing it only opens sub (submenu)
	sep    bool  // a rule between groups, or with a label a group's muted heading; run stays nil so it is skipped
	lead   bool  // the row a fresh list selects, over its first
	sess   bool  // a session's row in quick open's Sessions tree, or a project's with none: what All counts
	words  bool  // the label lights the query's words, as text found does, not its letters
	dimTo  uint8 // the label's first bytes drawn dim: a line's number
}

// cancelItem is the last entry of a menu or a confirmation: it closes the
// overlay and does nothing else.
func cancelItem() item {
	return item{label: "Cancel", run: func(*Model) tea.Cmd { return nil }}
}

// separator is VS Code's menu rule between groups of commands.
func separator() item { return item{sep: true} }

// menuGroups joins groups of items with a rule between them; an empty group
// leaves no rule.
func menuGroups(groups ...[]item) []item {
	var out []item

	for _, g := range groups {
		if len(g) == 0 {
			continue
		}

		if len(out) > 0 {
			out = append(out, separator())
		}

		out = append(out, g...)
	}

	return out
}

// recentGroup is the heading of the files quick open lists first.
const recentGroup = "Recently opened"

// modal is the single overlay: a menu (items), a filterable picker
// (items + filter), or a prompt (input + submit).
type modal struct {
	title     string
	items     []item
	build     func(m *Model) []item // rebuilds items after run when keep is set
	files     *pathList             // a worktree's files, listed before items
	disp      []item                // rows as shown: filtered, ranked, grouped in tree mode, as far down as they were looked at (row)
	rest      *matchGroup           // the group disp ends in, with rows not laid out yet
	detail    int                   // the row under the selected one that shows its detail (focus), 0 for none
	input     textBox
	filter    bool
	lineQuery bool // a trailing ":12:5" is a position, not part of the match
	submit    func(m *Model, value string) tea.Cmd
	keep      bool
	// prefix starts every query of a picker that lists one kind of thing, "@"
	// for symbols; "@:" after it groups the items under their group, as VS
	// Code's quick access does.
	prefix   string
	change   func(m *Model, v string) tea.Cmd // after the query changed, before refiltering
	move     func(m *Model)                   // after the selection moved
	cancel   func(m *Model)                   // closed without choosing
	complete func(v string) []string          // a prompt's suggestions for what is typed: the rest shows dimmed, tab or → takes it
	// tabs are a picker's kinds, drawn in place of the title: tab and
	// shift+tab or a click go to another through setTab: quick open's, and
	// the machines a new session can start on.
	tabs   []string
	tab    int
	setTab func(m *Model, i int) tea.Cmd
	alt    func(m *Model) tea.Cmd // alt+⏎
	altRow bool                   // alt acts on the selected row
	note   string                 // dim at the right end of the title row
	copies string                 // what y copies, in a box that only shows text
	hints  string                 // keys in the bottom edge, the last dropped where they do not fit
	// caps are the most rows a group shows under a query; the rest wait
	// behind a "+ N more" row that goes to the tab named like the group.
	caps      map[string]int
	dialog    bool   // a question: the title as its message, the items as a row of buttons
	hover     int    // a dialog's button under the pointer, -1 for none
	pattern   string // the query as the labels show it matched
	reveal    bool   // the selection scrolls into view at the next draw: refilter knows no height
	l         list
	x, y      int                // anchor; x < 0 centers
	bar       int                // the menu of the row on top it is, counted from 1; 0 for none
	under     *modal             // the menu whose row opened this one, still on screen
	first     *modal             // the menu the user opened, where this one opened from it with nothing else changed: the frame under them stays
	form      formBox            // a form the box is instead of a list: the folder picker
	w         int                // the widest the box has been: it does not narrow while open
	rows      int                // a picker's list rows: it does not shrink while open either
	groups    []matchGroup       // what disp lists, as refilter made them
	gen       int                // counts the lists refilter and focus made: what drawn hangs on with the rest of boxKey
	drawn     drawnBox           // a list box as last drawn
	edges     boxEdges           // its rows that stay whatever it lists
	entry     boxEntry           // its input's row
	rowsDrawn boxRows            // its item rows: a move redraws two
	body      dialogText         // a dialog, wrapped
	rowBuf    []byte             // room to put one together
	parts     []part             // and for its pieces
	roles     map[roleKey]*roles // the escapes its rows' styles are drawn with
	icons     map[iconKey]part   // and its files' icons
	measured  boxMeasure
}

// boxMeasure is what a box takes from its items, looked at once per slice (a
// rebuild makes a new one), not on every frame.
type boxMeasure struct {
	of   []item
	w    int  // the widest row
	runs bool // one of them does something
}

// formBox is a form a modal holds instead of a list, drawing itself and
// taking its keys, clicks and pastes.
type formBox interface {
	size(m *Model) (w, h int) // its frame included
	lines(m *Model, w, h int) []string
	key(m *Model, k tea.KeyPressMsg) tea.Cmd
	click(m *Model, r, cx int) tea.Cmd // row r inside the frame, any of them; cell cx past it
	paste(msg tea.PasteMsg) tea.Cmd
}

// inputStyles paints a text input on the input box background.
func inputStyles(dark bool) textinput.Styles {
	st := textinput.DefaultStyles(dark)
	// The prompt and the placeholder in VS Code's input.placeholderForeground:
	// bubbles' ANSI 7 and 240 vanish, or pass for typed text, on a light theme.
	for _, ss := range []*textinput.StyleState{&st.Focused, &st.Blurred} {
		hint := fg(pal.descFg).Background(pal.inputBg).lip()
		ss.Text, ss.Placeholder, ss.Prompt = ss.Text.Background(pal.inputBg.color()), hint, hint
	}

	st.Blurred.Text = st.Focused.Text // VS Code's input keeps its text's color without focus, bubbles' greys it

	st.Cursor.Color = nil   // the text's color: the default, ANSI 7, is near white on a light theme
	st.Cursor.Blink = false // realCaret: a blink would take the terminal's cursor away

	return st
}

// caretMark is where realCaret puts the terminal's cursor: an APC string,
// zero cells wide, that View takes out again.
const caretMark = "\x1b_pando:caret\x1b\\"

// realCaret turns the caret a text box draws, a reverse-video cell, into the
// terminal's cursor, so the terminal decides its shape, blink and color: the
// cell takes its neighbour's style and caretMark goes before it. The boxes
// keep drawing the caret because bubbles' own real cursor counts runes from
// the start of the value, not cells from where the box has scrolled to.
func realCaret(line string) string {
	if out, ok := plainCaret(line); ok {
		return out
	}

	return drawnCaret(line)
}

// drawnCaret is realCaret for any line: the caret looked for in its cells.
func drawnCaret(line string) string {
	w := strWidth(line)
	buf := uv.NewScreenBuffer(w, 1)
	buf.Method = ansi.GraphemeWidth // as ansi.StringWidth counts
	uv.NewStyledString(line).Draw(buf, buf.Bounds())

	for x := range w {
		c := buf.CellAt(x, 0)
		if c == nil || c.Width == 0 || c.Style.Attrs&uv.AttrReverse == 0 {
			continue
		}

		st := uv.Style{}
		if next := buf.CellAt(x+c.Width, 0); next != nil {
			st = next.Style
		} else if x > 0 {
			st = buf.CellAt(x-1, 0).Style
		}

		// The reset ends the reverse video the cut carries over.
		return ansi.Cut(line, 0, x) + caretMark + ansi.ResetStyle + st.Styled(c.Content) + ansi.Cut(line, x+c.Width, w)
	}

	return line
}

// plainCaret is realCaret for a line as bubbles draws it, every piece styled
// apart and reset behind it: found in the escapes, no cell drawn. false for
// any other.
func plainCaret(line string) (string, bool) {
	const reset = "\x1b[m"

	before, rest, ok := strings.Cut(line, "\x1b[7")
	if i := strings.LastIndexByte(before, ansi.ESC); !ok || i >= 0 && !strings.HasPrefix(before[i:], reset) {
		return "", false
	}

	_, rest, ok = strings.Cut(rest, "m")
	if !ok {
		return "", false
	}

	char, after, ok := strings.Cut(rest, reset)
	if !ok || strings.IndexByte(char, ansi.ESC) >= 0 {
		return "", false
	}

	next := after // the neighbour's style stands before it
	for strings.HasPrefix(next, "\x1b[") {
		if _, next, ok = strings.Cut(next, "m"); !ok {
			return "", false
		}
	}

	if next == "" || next[0] < ' ' {
		return "", false
	}

	return before + caretMark + reset + after[:len(after)-len(next)] + char + reset + after, true
}

// takeCaret takes every caretMark out of lines and reports the cell the
// first one stood at.
func takeCaret(lines []string, in func(x, y int) bool) (x, y int, ok bool) {
	for i, l := range lines {
		r := caretIn(l)
		if r.at >= 0 && !ok && (in == nil || in(r.at, i)) {
			x, y, ok = r.at, i, true
		}

		lines[i] = r.out
	}

	return x, y, ok
}

// caretRow is a row in and without caretMark, which stood at cell at of it,
// -1 for none.
type caretRow struct {
	in, out string
	at      int
}

func caretIn(l string) caretRow {
	if j := strings.Index(l, caretMark); j >= 0 {
		return caretRow{l, strings.ReplaceAll(l, caretMark, ""), strWidth(l[:j])}
	}

	return caretRow{l, l, -1}
}

// takeCaret is takeCaret for the rows of the screen, which reads those alone
// that the last frame did not have in their place.
func (m *Model) takeCaret(lines []string, in func(x, y int) bool) (x, y int, ok bool) {
	for i, l := range lines {
		if i == len(m.carets) {
			m.carets = append(m.carets, caretRow{at: -1})
		}

		r := &m.carets[i]
		if r.in != l {
			*r = caretIn(l)
		}

		if r.at >= 0 && !ok && (in == nil || in(r.at, i)) {
			x, y, ok = r.at, i, true
		}

		lines[i] = r.out
	}

	return x, y, ok
}

// dimmer is the frame a centered modal shows under it, one piece of a row
// at a time: halfway to the terminal's background, every color, a palette
// one at its usual shade, and the terminal's own text color. Where the
// terminal did not tell its colors (tmux without a client) black or white
// and a grey stand in. A piece is dimmed once while it stays as it was, kept
// until the next dimmed frame: a session's rows under quick open move a row
// for each of its screens, the panels beside them stay.
func (m *Model) dimmer() func(string) string {
	m.dims.frame()

	fg, bg := lipgloss.Color(ifElse(m.dark, "#cccccc", "#333333")), lipgloss.Color(ifElse(m.dark, "#000000", "#ffffff"))
	if m.fg != "" {
		fg = lipgloss.Color(m.fg)
	}

	if m.bg != "" {
		bg = lipgloss.Color(m.bg)
	}

	// The colors halfway, kept while the terminal's stay and they are few: a
	// session can paint in thousands.
	if m.halves.to != [2]string{m.fg, m.bg} || m.halves.dark != m.dark || len(m.halves.of) > 4096 {
		m.halves.to, m.halves.dark, m.halves.of = [2]string{m.fg, m.bg}, m.dark, map[ink]string{}
	}

	half := m.halves.of
	blend := func(c ink) string {
		h, ok := half[c]
		if !ok {
			r, g, b, _ := lipgloss.Blend1D(3, c.color(), bg)[1].RGBA() // 16 bits a channel, as color.RGBAModel reads them
			h = strconv.Itoa(int(r>>8)) + ";" + strconv.Itoa(int(g>>8)) + ";" + strconv.Itoa(int(b>>8))
			half[c] = h
		}

		return h
	}

	text := blend(inkOf(fg))

	return func(s string) string {
		if s == "" {
			return s
		}

		return m.dims.get([3]string{s, m.fg, m.bg}, func() string { return dimLine(s, text, blend) })
	}
}

// dimLine is ln with each color through blend, which gives a color's "r;g;b",
// and the terminal's own text color as text: every SGR is rewritten where it
// stands, the text and every other escape copied.
func dimLine(ln, text string, blend func(ink) string) string {
	var b strings.Builder

	b.Grow(len(ln) + len(ln)/2)              // colors grow into "38;2;r;g;b"
	b.WriteString("\x1b[38;2;" + text + "m") // a row starts in the default colors

	for i := 0; i < len(ln); {
		j := strings.IndexByte(ln[i:], ansi.ESC)
		if j < 0 {
			b.WriteString(ln[i:])
			break
		}

		b.WriteString(ln[i : i+j])
		i += j

		n := escLen(ln[i:])
		seq := ln[i : i+n]
		i += n

		if n < 3 || seq[1] != '[' || seq[n-1] != 'm' || strings.ContainsAny(seq[2:3], "<=>?") {
			b.WriteString(seq)
			continue
		}

		dimSGR(&b, seq[2:n-1], text, blend)
	}

	return b.String()
}

// escLen is how long the escape s starts with is: a CSI to its final byte,
// an OSC, DCS, APC, PM or SOS to its terminator, any other two bytes.
func escLen(s string) int {
	if len(s) < 2 {
		return len(s)
	}

	switch s[1] {
	case '[':
		for i := 2; i < len(s); i++ {
			switch {
			case s[i] >= 0x40 && s[i] <= 0x7e:
				return i + 1
			case s[i] < 0x20 || s[i] > 0x7e: // no CSI: what is left is not one
				return len(s)
			}
		}

	case ']', 'P', '_', '^', 'X':
		for i := 2; i < len(s); i++ {
			switch {
			case s[i] == ansi.BEL && s[1] == ']':
				return i + 1
			case s[i] == ansi.ESC && i+1 < len(s) && s[i+1] == '\\':
				return i + 2
			}
		}

	default:
		return 2
	}

	return len(s)
}

// dimSGR writes the SGR whose parameters are params with its colors through
// blend, and text for the default text color wherever it resets to it. It
// reads params in place: a row has an SGR every few cells.
func dimSGR(b *strings.Builder, params, text string, blend func(ink) string) {
	b.WriteString("\x1b[")

	first, reset := true, false // reset: the default text color is the last one set
	put := func(a, z string) {  // a parameter, in two parts: no slice for each
		if !first {
			b.WriteByte(';')
		}

		first = false

		b.WriteString(a)
		b.WriteString(z)
	}

	for i := 0; i <= len(params); {
		p, next := sgrParam(params, i)
		code, sub, colon := strings.Cut(p, ":")
		n := sgrNum(code)

		switch {
		case n == 0:
			put("0", "")

			reset = true

		case n == 39:
			put("38;2;", text)

			reset = false

		case n >= 30 && n <= 37, n >= 90 && n <= 97:
			put("38;2;", blend(ansi16(ifElse(n >= 90, n-90+8, n-30))))

			reset = false

		case n >= 40 && n <= 47, n >= 100 && n <= 107:
			put("48;2;", blend(ansi16(ifElse(n >= 100, n-100+8, n-40))))

		case n == 38 || n == 48 || n == 58:
			var (
				ps [5]string
				k  int
			)

			to := next // past the color's parameters

			if colon { // 38:5:n, 38:2:r:g:b or 38:2::r:g:b
				for f := range strings.SplitSeq(sub, ":") {
					if k < len(ps) {
						ps[k] = f
					}

					k++
				}
			} else {
				for j := next; k < 4 && j <= len(params); k++ {
					ps[k], j = sgrParam(params, j)
				}
			}

			c, used := sgrColor(ps[:min(k, len(ps))])
			if !colon && c != 0 {
				for range used {
					_, to = sgrParam(params, to)
				}
			}

			switch {
			case c == 0 || n == 58: // the underline's color is not dimmed
				put(params[i:min(to-1, len(params))], "")
			case n == 38:
				put("38;2;", blend(c))

				reset = false

			default:
				put("48;2;", blend(c))
			}

			next = to

		default:
			put(p, "")
		}

		i = next
	}

	if reset {
		put("38;2;", text)
	}

	b.WriteByte('m')
}

// sgrParam is the parameter of an SGR's params that starts at i, and where
// the one after it starts: past the end for the last.
func sgrParam(params string, i int) (p string, next int) {
	if j := strings.IndexByte(params[i:], ';'); j >= 0 {
		return params[i : i+j], i + j + 1
	}

	return params[i:], len(params) + 1
}

// sgrNum is an SGR parameter's number, 0 for none, -1 for one that is not.
func sgrNum(s string) int {
	if s == "" {
		return 0
	}

	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}

	return n
}

// sgrColor is the color an SGR's 38 or 48 sets with the parameters after it,
// and how many of them it takes: 5;n or 2;r;g;b, a colon form's 2 with an
// empty color space first. Nil for any other.
func sgrColor(ps []string) (ink, int) {
	num := func(s string) (uint8, bool) {
		v, err := strconv.Atoi(s)
		return uint8(v), err == nil && v >= 0 //nolint:gosec // over 255 wraps, as Ultraviolet reads it
	}

	switch {
	case len(ps) >= 2 && ps[0] == "5":
		if v, ok := num(ps[1]); ok {
			return ansi16(int(v)), 2
		}

	case len(ps) >= 5 && ps[0] == "2" && ps[1] == "": // 2::r:g:b
		ps = ps[1:]
		fallthrough

	case len(ps) >= 4 && ps[0] == "2":
		r, ok1 := num(ps[1])
		g, ok2 := num(ps[2])
		bl, ok3 := num(ps[3])

		if ok1 && ok2 && ok3 {
			return inkOf(color.RGBA{r, g, bl, 0xff}), 4
		}
	}

	return 0, 0
}

// newMessageArea is the commit message box: VS Code's grows with its text up
// to scm.inputMaxLineCount (maxMsgLines) and scrolls beyond. Enter commits,
// so a new line is shift+enter, or alt+enter where the terminal cannot tell
// shift+enter from enter.
func newMessageArea() textarea.Model {
	ta := textarea.New()
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	ta.DynamicHeight, ta.MinHeight, ta.MaxHeight = true, 1, maxMsgLines
	ta.MaxContentHeight = 1 << 16 // MaxHeight alone would cap the text at maxMsgLines lines
	ta.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("shift+enter", "alt+enter"))
	// ctrl+a selects all as in the editor, not readline's line start.
	ta.KeyMap.LineStart = key.NewBinding(key.WithKeys("home"))
	ta.KeyMap.SelectAll = key.NewBinding(key.WithKeys("ctrl+a"))

	return ta
}

// areaStyles is inputStyles for a textarea: no cursor-line tint, the rows
// past the text painted on the input background too, the editor's selection.
func areaStyles(dark bool) textarea.Styles {
	in, st := inputStyles(dark), textarea.DefaultStyles(dark)
	for _, p := range []struct {
		a *textarea.StyleState
		i textinput.StyleState
	}{{&st.Focused, in.Focused}, {&st.Blurred, in.Blurred}} {
		p.a.Text, p.a.CursorLine, p.a.Placeholder, p.a.Prompt = p.i.Text, p.i.Text, p.i.Placeholder, p.i.Prompt
		p.a.EndOfBuffer = plain.Background(pal.inputBg).lip()
		p.a.Selection = plain.Background(pal.textSelBg).lip() // the editor's
	}

	st.Cursor.Color, st.Cursor.Blink = nil, false // as inputStyles'

	return st
}

func newMenu(title string, x, y int, items ...item) *modal {
	md := &modal{title: title, items: items, x: x, y: y}
	md.refilter()

	return md
}

// newDialog is VS Code's dialog: msg in the body over a row of buttons,
// items[0] the primary one, cancelItem last when there is one. Its items
// carry no detail: refilter would add rows and shift what buttons returns.
func newDialog(msg string, items ...item) *modal {
	md := newMenu(visible(msg), -1, 0, items...)
	md.dialog, md.hover = true, -1

	return md
}

// buttonGap is the blank cells between two buttons of a box.
const buttonGap = 2

// buttons are the dialog's item indices in the row's order, VS Code's on
// Linux and macOS: Cancel moves next to the primary button, then the row
// reverses, so the primary one is rightmost with Cancel before it.
func (md *modal) buttons() []int {
	order := make([]int, len(md.items))
	for i := range order {
		order[i] = i
	}

	if n := len(order); n > 2 && md.items[n-1].label == "Cancel" {
		order = slices.Insert(order[:n-1], 1, n-1)
	}

	slices.Reverse(order)

	return order
}

// buttonRow lays the buttons out right-aligned in iw cells: each one's item,
// label and first column, in the row's order.
func (md *modal) buttonRow(iw int) (order []int, labels []string, xs []int) {
	order = md.buttons()
	total := buttonGap * (len(order) - 1)

	for _, i := range order {
		labels = append(labels, md.items[i].label)
		total += strWidth(md.items[i].label) + 2
	}
	// ponytail: a row too wide cuts every label to an equal share; wrap the row if dialogs grow buttons.
	if total > iw-1 {
		each := max((iw-1-buttonGap*(len(order)-1))/len(order)-2, 1)
		total = buttonGap * (len(order) - 1)

		for k, l := range labels {
			labels[k] = truncate(l, each, "…")
			total += strWidth(labels[k]) + 2
		}
	}

	x := max(iw-1-total, 0)
	for _, l := range labels {
		xs = append(xs, x)
		x += strWidth(l) + 2 + buttonGap
	}

	return order, labels, xs
}

// dialogBody is the dialog's message and every item's hint, wrapped to the
// box's inner width iw; hintH is the tallest hint, so the box keeps its
// height while the focus moves.
func (md *modal) dialogBody(iw int) *dialogText {
	d := &md.body
	if d.iw == iw && d.title == md.title && d.msg != nil {
		return d
	}

	*d = dialogText{iw: iw, title: md.title}
	wrap := func(s string) []string { return strings.Split(ansi.Wrap(s, max(iw-2, 1), ""), "\n") }

	d.msg = wrap(md.title)

	for _, it := range md.items {
		var h []string
		if it.hint != "" {
			h = wrap(visible(it.hint))
		}

		d.hints = append(d.hints, h)
		d.hintH = max(d.hintH, len(h))
	}

	return d
}

// dialogText is a dialog's title and its buttons' hints wrapped for iw cells,
// the tallest hint hintH rows; its buttons are the ones it opened with.
type dialogText struct {
	iw    int
	title string
	msg   []string
	hints [][]string
	hintH int
}

func newPicker(title string, items []item) *modal {
	md := &modal{title: title, items: items, filter: true, x: -1, input: modalInput(icFind.s() + " ")}
	md.refilter()

	return md
}

func newPrompt(title, value string, submit func(m *Model, v string) tea.Cmd) *modal {
	md := &modal{title: title, submit: submit, x: -1, input: modalInput("")}
	md.input.SetValue(value)
	md.input.CursorEnd()

	return md
}

func modalInput(prompt string) textBox {
	in := newTextBox()
	in.Prompt = prompt
	st := in.Styles()
	st.Cursor.Blink = false // as inputStyles'
	// A completion's rest in the placeholder's color: bubbles' ANSI 240 passes for typed text on a light theme.
	st.Focused.Suggestion, st.Blurred.Suggestion = dim.lip(), dim.lip()
	in.SetStyles(st)
	in.Focus()

	return in
}

// refilter lists what the query as typed finds.
func (md *modal) refilter() {
	q := ""
	if md.filter {
		q = md.input.Value()
	}

	if md.lineQuery {
		q, _, _ = strings.Cut(q, ":")
	}

	grouped := false

	if md.prefix != "" {
		q = strings.TrimPrefix(q, md.prefix)
		q, grouped = strings.CutPrefix(q, ":")
		q = strings.TrimSpace(q)
	}

	md.pattern = strings.Join(slices.DeleteFunc(strings.Fields(q), func(w string) bool { // what the labels show matched: no @ or ! tokens
		return len(w) > 1 && (w[0] == '@' || w[0] == '!')
	}), " ")

	whole := md.match(q, grouped)
	groups := md.groups

	switch {
	case md.prefix != "":
		slices.SortFunc(groups, func(a, b matchGroup) int { return strings.Compare(a.name, b.name) })
	case q != "":
		// A query ranks within each group and orders the groups by their best
		// match; where groups are capped, by how well it holds the query's
		// words, as the ranked always rows are.
		for k := range groups {
			g := &groups[k]
			best := g.list.first(1)[0]
			g.best, g.bestAt = best.score(), g.listed(best.row())

			if md.caps != nil {
				it := md.itemAt(g, best.row())
				g.best = wordsScore(md.pattern, cmp.Or(it.search, it.label))
			}
		}

		slices.SortFunc(groups, func(a, b matchGroup) int { return cmp.Or(cmp.Compare(b.best, a.best), cmp.Compare(a.bestAt, b.bestAt)) })
	}

	// Where groups are capped, the always rows filed under a group (All's
	// sessions) go before the first group found that holds the query's
	// words worse than their best row; the rest close the list.
	var ranked, always []int // of items

	lift := -1

	for i := range md.items {
		it := &md.items[i]

		switch {
		case !it.always:
		case q != "" && md.caps != nil && it.group != "":
			ranked = append(ranked, i)

			if it.segs != nil { // a row of the tree, not its heading or "+ N more"
				lift = max(lift, wordsScore(md.pattern, it.label))
			}

		default:
			always = append(always, i)
		}
	}

	put := func(rows []int) { // a block, a blank row over it
		if len(md.disp) > 0 && len(rows) > 0 {
			md.disp = append(md.disp, item{})
		}

		for _, i := range rows {
			md.disp = append(md.disp, md.items[i])
		}
	}

	// A query's matches come first: what ⏎ runs is the best of them.
	last, lifted := q != "" && len(groups) > 0, false

	md.disp, md.detail, md.rest = md.disp[:0], 0, nil

	if !last {
		put(ranked)
		put(always)
	}

	for k := range groups {
		g, shown := &groups[k], groups[k].len()

		switch {
		case md.prefix != "":
			md.disp = append(md.disp, heading(fmt.Sprintf("%s (%d)", ifElse(grouped, g.name, "symbols"), shown)))
		case k > 0 && groups[k-1].name == g.name: // listed on, always rows between them
		default:
			if len(ranked) > 0 && lift > g.best {
				lifted = len(md.disp) == 0

				put(ranked)
				ranked = nil
			}

			if g.name != "" {
				if len(md.disp) > 0 {
					md.disp = append(md.disp, item{}) // breathing room between groups
				}

				md.disp = append(md.disp, item{label: g.name, sep: true})
			}
		}

		if q != "" && g.cap > 0 && shown > g.cap {
			md.put(g, g.cap)
			md.disp = append(md.disp, md.more(g.name, shown-g.cap))

			continue
		}

		if k == len(groups)-1 && !whole && (!last || len(ranked)+len(always) == 0) { // the list ends in it
			md.rest = g
			md.lay(len(md.disp) + firstRows)

			break
		}

		md.put(g, shown)
	}

	if last {
		put(ranked)
		put(always)
	}

	if q != "" && len(md.disp) == 0 {
		md.disp = append(md.disp, item{label: "No matching results", sep: true})
	}

	md.gen++
	md.l = list{sel: -1}
	md.step(1, 0)

	md.l.top = 0 // step knows no height here and scrolled past a heading over the selection
	if md.l.sel < 0 && len(md.disp) > 0 {
		md.l.sel = 0 // informational menus still scroll from the top
	}

	if i := slices.IndexFunc(md.disp, func(it item) bool { return it.lead }); i >= 0 && (!last || lifted) { // a match ranked above it stays the one ⏎ runs
		md.focus(i)
	}

	md.reveal = md.l.sel >= 0
}

// firstRows is how many rows of the group a list ends in are laid out at
// first; the rest are as they come into view.
const firstRows = 64

// matchGroup is the rows of a list under one heading: files or items, the
// ones a query matched or, with none, n of them from from on.
type matchGroup struct {
	name         string
	files        bool
	from, n      int
	list         *hitList // nil for the rows as listed
	laid         int      // how many of them are in disp
	best, bestAt int      // under a query, its best score and the place in the list of the first row with it
	cap          int      // the most rows it shows under a query, 0 for all
}

func (g *matchGroup) len() int {
	if g.list != nil {
		return len(g.list.hits)
	}

	return g.n
}

// listed is the place of the group's item i in the whole list: files stand
// before the items.
func (g *matchGroup) listed(i int) int { return i + ifElse(g.files, 0, math.MaxInt32) }

// itemAt is item i of g's kind.
func (md *modal) itemAt(g *matchGroup, i int) item {
	if g.files {
		return md.files.item(i)
	}

	return md.items[i]
}

// match files what q finds under groups. whole reports a list to lay out to
// its end at once: one that opens on a row of its own, or whose rows draw
// others under them.
func (md *modal) match(q string, grouped bool) (whole bool) {
	md.groups = md.groups[:0]

	if md.files != nil {
		md.matchFiles(q)
	}

	stretch := q == "" && md.prefix == "" // the items as listed, a group for each run of them
	query := newItemQuery(q)
	files, at := len(md.groups), -1

	for i := range md.items {
		it := &md.items[i]
		if it.always {
			continue
		}

		whole = whole || it.lead || it.more != nil

		if stretch {
			if g := len(md.groups) - 1; g < files || md.groups[g].name != it.group || md.groups[g].from+md.groups[g].n != i {
				md.groups = append(md.groups, matchGroup{name: it.group, from: i})
			}

			md.groups[len(md.groups)-1].n++

			continue
		}

		score := 0
		if q != "" {
			if score = query.score(it); score < 0 {
				continue
			}
		}

		name := it.group
		if md.prefix != "" && !grouped {
			name = "" // symbols in one list
		}

		if at < 0 || md.groups[at].name != name {
			at = slices.IndexFunc(md.groups, func(g matchGroup) bool { return !g.files && g.name == name })
			if at < 0 {
				at = len(md.groups)
				md.groups = append(md.groups, matchGroup{name: name, list: &hitList{}, cap: md.caps[name]})
			}
		}

		md.groups[at].list.hits = append(md.groups[at].list.hits, hitOf(score, i, 0))
	}

	return whole
}

// matchFiles files the worktree's files q finds under groups.
func (md *modal) matchFiles(q string) {
	l := md.files
	apart := l.recent > 0 && l.groups[0] != l.groups[1] // the recent ones have a heading of their own

	add := func(g matchGroup) {
		if g.len() > 0 {
			g.files, g.cap = true, md.caps[g.name]
			md.groups = append(md.groups, g)
		}
	}

	if q == "" {
		if apart {
			add(matchGroup{name: l.groups[0], n: l.recent})
			add(matchGroup{name: l.groups[1], from: l.recent, n: len(l.paths) - l.recent})
		} else {
			add(matchGroup{name: l.groups[1], n: len(l.paths)})
		}

		return
	}

	found := l.match(q)

	if apart {
		var recent, rest hitList

		for _, h := range found.hits {
			if h.row() < l.recent {
				recent.hits = append(recent.hits, h)
			} else {
				rest.hits = append(rest.hits, h)
			}
		}

		add(matchGroup{name: l.groups[0], list: &recent})
		add(matchGroup{name: l.groups[1], list: &rest})
	} else {
		add(matchGroup{name: l.groups[1], list: found})
	}
}

// put lays n more of g's rows out.
func (md *modal) put(g *matchGroup, n int) {
	var hits []fuzzyHit
	if g.list != nil {
		hits = g.list.first(g.laid + n)[g.laid:]
	}

	md.disp = slices.Grow(md.disp, n)

	for k := range n {
		i := g.from + g.laid
		if hits != nil {
			i = hits[k].row()
		}

		g.laid++

		it := md.itemAt(g, i)
		if n := len(md.disp); n > 0 && (it.more != nil || md.disp[n-1].part) {
			md.disp = append(md.disp, item{sep: true})
		}

		md.disp = append(md.disp, it)
		for _, r := range it.more {
			r.part = true
			md.disp = append(md.disp, r)
		}
	}
}

// lay lays the list out to n rows at least, or to its end.
func (md *modal) lay(n int) {
	g := md.rest
	if g == nil || n <= len(md.disp) {
		return
	}

	md.put(g, min(n-len(md.disp), g.len()-g.laid))

	if g.laid == g.len() {
		md.rest = nil
	}
}

// size is how many rows the list has, those not laid out yet too.
func (md *modal) size() int {
	if md.rest == nil {
		return len(md.disp)
	}

	return len(md.disp) + md.rest.len() - md.rest.laid
}

// row is row i of the list, laid out.
func (md *modal) row(i int) *item {
	md.lay(i + 1)

	return &md.disp[i]
}

// more is a capped group's last row: how many rows it leaves out, and ⏎
// shows them all in the tab named like the group, the query kept.
func (md *modal) more(group string, n int) item {
	it := item{label: fmt.Sprintf("+ %d more", n)}

	if i := slices.IndexFunc(md.tabs, func(t string) bool { return strings.EqualFold(t, group) }); i >= 0 {
		it.hint = md.tabs[i] + " ⇥"
		it.run = func(m *Model) tea.Cmd {
			m.modal = md // choosing closed it

			return md.setTab(m, i)
		}
	}

	return it
}

// focus selects row i and moves the detail row under it: only the selected
// item shows its detail, so a list of refs or remotes stays one row each.
func (md *modal) focus(i int) {
	md.gen++

	if j := md.detail; j > 0 {
		md.disp, md.detail = slices.Delete(md.disp, j, j+1), 0
		if i > j {
			i--
		}

		if j < md.l.top {
			md.l.top-- // the rows on screen stay put
		}
	}

	md.l.sel = i
	if i >= 0 && i < md.size() && md.row(i).detail != "" {
		md.disp, md.detail = slices.Insert(md.disp, i+1, item{label: md.disp[i].detail, cont: true}), i+1
	}
}

// step moves to the next actionable row in direction d, scrolling when none is left.
func (md *modal) step(d, rows int) {
	for i := md.l.sel + d; i >= 0 && i < md.size(); i += d {
		if md.row(i).run == nil {
			continue
		}

		md.focus(i)
		md.l.snap(rows)

		end := md.l.sel // keep the item's detail or more rows in view
		for end+1 < md.size() && (md.row(end+1).cont || md.row(end+1).part) {
			end++
		}

		md.l.top = max(md.l.top, min(md.l.sel, end-rows+1))

		return
	}

	md.l.wheel(d, md.size(), rows)
}

// jump moves to the first or last actionable row, or a page of rows up or
// down: the furthest actionable one at most a page away. A list with none
// to land on scrolls instead.
func (md *modal) jump(s string, rows int) {
	from, top, d := md.l.sel, md.l.top, ifElse(s == "home" || s == "pgup", -1, 1)
	page := ifElse(s == "pgup" || s == "pgdown", max(rows-1, 1), md.size())

	target := min(max(from+d*page, 0), md.size()-1) + d
	md.l.sel = target
	md.step(-d, rows)

	if md.l.sel == target { // nothing to land on
		md.l.sel, md.l.top = from, top
		md.l.wheel(d*page, md.size(), rows)

		return
	}

	// On the first or last actionable row the headings and notes past it come into view.
	next := md.l.sel + d
	for next >= 0 && next < md.size() && md.row(next).run == nil {
		next += d
	}

	switch i := md.l.sel; {
	case next < 0:
		md.l.top = min(md.l.top, max(0, i-rows+1))
	case next == md.size():
		md.l.top = max(md.l.top, min(i, md.size()-rows))
	}
}

func (md *modal) hasInput() bool { return md.filter || md.submit != nil }

// head is how many rows stand over the box's list: its edge and the query, in
// the middle of the screen with a blank row before it and a rule after.
func (md *modal) head() int {
	n := 1 + b2i(md.hasInput())
	if md.x < 0 {
		n += 1 + b2i(md.filter)
	}

	return n
}

// feet is how many rows stand under the list: the box's keys and a blank row
// before them, its edge.
func (md *modal) feet() int { return 1 + 2*b2i(md.x < 0) }

// keysHint names the keys of a box in the middle of the screen.
func (md *modal) keysHint() string {
	switch {
	case md.hints != "":
		return md.hints
	case md.submit != nil:
		return "⏎ ok  esc cancel"
	case md.measure().runs:
		return "⏎ choose  esc close"
	}

	return "esc close"
}

// titleTabs are a picker's kinds as the tabs of its frame's top edge.
func (md *modal) titleTabs(w int) []frameTab {
	tabs := make([]frameTab, len(md.tabs))
	for i, t := range md.tabs {
		tabs[i] = frameTab{i: i, name: t, active: i == md.tab}
	}

	return layTabsOut(tabs, w-2*boxTab)
}

// dims reports whether the frame under the box goes dim: a box in the middle
// of the screen, not one at the thing it acts on, nor one that previews in
// that frame (Go to Line, a theme).
func (md *modal) dims() bool {
	return md.form != nil || md.x < 0 && md.still()
}

// still reports whether a key leaves the frame under the box as it was: no
// move or change hook (a theme's preview, Go to Line's) and no item run with
// the box kept open; a form draws the frame anew. Quick open's change hook
// only ever swaps it for another box.
func (md *modal) still() bool {
	return md.form == nil && md.move == nil && (md.change == nil || md.tabs != nil) && !md.keep
}

// measure measures the box's items.
func (md *modal) measure() *boxMeasure {
	ms := &md.measured
	if len(ms.of) == len(md.items) && (len(ms.of) == 0 || &ms.of[0] == &md.items[0]) {
		return ms
	}

	*ms = boxMeasure{of: md.items}
	for i := range md.items {
		it := &md.items[i]
		ms.w = max(ms.w, strWidth(it.label)+strWidth(it.inline)+strWidth(it.hint)+6+b2i(it.hint != "")) // two blanks before a hint
		ms.runs = ms.runs || it.run != nil
	}

	return ms
}

// rect returns the box position and size, and how many item rows fit.
func (md *modal) rect(m *Model) (x, y, w, h, rows int) {
	x0, x1 := 0, m.w

	if md.form != nil {
		w, h = md.form.size(m)
		w, h = max(min(w, x1-x0-2), 3), min(h, m.h)

		return x0 + (x1-x0-w)/2, (m.h - h) / 2, w, h, 0
	}

	if md.dialog {
		_, labels, _ := md.buttonRow(1 << 16)
		row := buttonGap * (len(labels) - 1)

		for _, l := range labels {
			row += strWidth(l) + 2
		}

		w = strWidth(md.title)
		for _, it := range md.items {
			w = max(w, strWidth(it.hint))
		}

		w = max(min(max(min(w+4, 64), row+4), x1-x0-2), 3) // a cell's gap each side of the buttons
		body := md.dialogBody(w - 2)
		// ponytail: taller than the terminal cuts the text's end; scroll the message if one ever does.
		h = min(len(body.msg)+body.hintH+4+b2i(md.x < 0), m.h)
		if md.x < 0 {
			return max(x0+(x1-x0-w)/2, x0), max((m.h-h)/2, 0), w, h, 0
		}

		y = md.y // anchored as a menu: under its line, else above it
		if y+h > m.h {
			y = md.y - 1 - h
		}

		return max(min(md.x, x1-w), x0), max(y, 0), w, h, 0
	}

	if md.tabs != nil { // one width whatever a tab lists, a line of text included
		w = min(max(m.w*2/3, 60), 120)
	} else {
		w = md.measure().w
	}

	w = max(w, strWidth(md.title)+6)

	if md.hasInput() {
		w = max(w, 60)
		if md.x >= 0 { // a box opened at a place in the text stays out of the way
			w = max(min(w, 30), strWidth(md.input.Value())+8)
		}
	}

	if md.x < 0 {
		w = max(w, strWidth(md.keysHint())+12) // three blanks between two, not two
	}

	md.w = max(md.w, w)
	w = max(min(md.w, x1-x0-2), 3)
	around := md.head() + md.feet()
	maxRows := max(m.h-around-2, 1)

	rows = min(md.size(), maxRows)
	if md.filter { // at least 8 rows, at most half the screen; it does not shrink while typing, so it stays put
		half := min(max(m.h/2-3, 8), maxRows)
		md.rows = min(max(md.rows, rows, 8, ifElse(md.tabs != nil, half, 0)), half)
		rows = md.rows
	}

	if md.submit != nil {
		rows = 0
	}

	h = rows + around
	x = min(md.x, x1-w)

	switch {
	case md.x < 0:
		x, y = x0+(x1-x0-w)/2, max((m.h-h)/2, 0)

	case md.y+h <= m.h || md.bar > 0:
		y = md.y
	case !md.hasInput() && md.under == nil && md.y-1-h >= 0: // a menu opens above the line it was opened under, as the suggestions do
		y = md.y - 1 - h
	default: // a text box stays as near its text as it fits
		y = m.h - h
	}

	return max(x, x0), max(y, 0), w, h, rows
}

// label is a row's label, marked where the query matched it; a file's has
// its icon after any indent, and in the name view its name before its folder.
func (md *modal) label(dst []seg, it *item, st, note style) []seg {
	if it.words { // a line found: its number dim, the query's words lit in the text
		n := int(it.dimTo)
		dst = append(dst, sg(it.label[:n], note))

		return appendRuns(dst, it.label[n:], wordRuns(md.input.Value(), it.label[n:]), st)
	}

	var hits []int
	if !it.always { // a row listed whatever the query matched nothing
		hits = fuzzyHits(md.pattern, it.label)
	}

	if it.file == "" {
		return appendMarked(dst, it.label, hits, st)
	}

	icon := iconSeg(it.file, false, false)

	slash := strings.LastIndexByte(it.label, '/')
	if slash < 0 {
		return appendMarked(append(dst, icon), it.label, hits, st)
	}

	var inDir, inName []int

	for _, h := range hits {
		if h < slash {
			inDir = append(inDir, h)
		} else if h > slash {
			inName = append(inName, h-slash-1)
		}
	}

	dst = appendMarked(append(dst, icon), it.label[slash+1:], inName, st)

	return appendMarked(append(dst, sg("  ", note)), it.label[:slash], inDir, note)
}

// boxKey is what a list box's rows hang on.
type boxKey struct {
	gen, sel, top, x, y, w, rows int
	edges                        edgesKey
	entry                        entryKey
}

// drawnBox is a box's rows as drawn, its caret taken out and where it was.
type drawnBox struct {
	key    boxKey
	lines  []string
	cx, cy int
	caret  bool
}

// box is the box drawn at x, y, w cells wide: a list box once while nothing
// it shows changes, as under a session that streams while quick open waits
// for a key.
func (md *modal) box(m *Model) (d *drawnBox, x, y, w int) {
	d = &md.drawn

	if md.form != nil || md.dialog { // drawn anew
		lines, x, y := md.lines(m)
		cx, cy, caret := takeCaret(lines, nil)

		for i, l := range lines {
			lines[i] = m.safe(l)
		}

		_, _, w, _, _ = md.rect(m)
		*d = drawnBox{boxKey{}, lines, cx, cy, caret}

		return d, x, y, w
	}

	x, y, w, _, rows := md.rect(m)

	if md.reveal {
		md.l.snap(rows)
		md.reveal = false
	}

	k := boxKey{md.gen, md.l.sel, md.l.top, x, y, w, rows, md.edgesKey(m, w), md.entryKey(m, w)}
	if d.lines == nil || d.key != k {
		lines := md.listLines(m, &k)
		*d = drawnBox{k, lines, md.entry.caret, md.entryRow(), md.hasInput() && md.entry.caret >= 0}
	}

	return d, x, y, w
}

// lines are the box's rows at x, y.
func (md *modal) lines(m *Model) ([]string, int, int) {
	x, y, w, h, _ := md.rect(m)

	switch {
	case md.form != nil:
		return md.form.lines(m, w, h), x, y
	case md.dialog:
		lines := strings.Split(md.dialogView(w-2), "\n")
		if over := len(lines) - h; over > 0 { // the buttons stay, the text before them is cut
			lines = slices.Delete(lines, max(h-2, 0), max(h-2, 0)+over)
		}

		return lines, x, y
	}

	d, x, y, _ := md.box(m)

	return d.lines, x, y
}

// listLines are the rows of a list box, none with a character the terminal
// measures another way (Model.graphemes).
func (md *modal) listLines(m *Model, k *boxKey) []string {
	mid := md.x < 0
	e := md.boxEdges(m, k.edges)
	lines := append(make([]string, 0, md.head()+k.rows+md.feet()), e.top)

	if mid {
		lines = append(lines, e.blank)
	}

	if md.hasInput() {
		lines = append(lines, md.inputRow(m, k.entry))
	}

	if mid && md.filter {
		lines = append(lines, e.rule)
	}

	lines = md.itemRows(m, lines, k)

	if mid {
		lines = append(lines, e.blank, e.keys)
	}

	return append(lines, e.bottom)
}

// boxEdges are a list box's rows that stay while it is moved in and typed
// into, and its side.
type boxEdges struct {
	key                                  edgesKey
	top, blank, rule, keys, bottom, side string
}

// edgesKey is what boxEdges hang on, with the box's tabs, which it opens with.
type edgesKey struct {
	w, tab, look       int
	title, note, hints string
	wc                 bool // the terminal measures by wcwidth
}

func (md *modal) edgesKey(m *Model, w int) edgesKey {
	k := edgesKey{w, md.tab, lookGen, md.title, md.note, "", !m.graphemes}
	if md.x < 0 {
		k.hints = md.keysHint()
	}

	return k
}

func (md *modal) boxEdges(m *Model, k edgesKey) *boxEdges {
	e := &md.edges
	if e.key == k {
		return e
	}

	f := frameOf()
	side := f.st.Render(frameSide)

	var note seg
	if md.note != "" {
		note = sg(" "+md.note+" ", dim)
	}

	*e = boxEdges{key: k, blank: side + blank(k.w-2) + side, rule: f.rule(k.w), bottom: f.bottom(k.w), side: side}

	if md.tabs != nil {
		e.top = m.safe(f.top(m, k.w, md.titleTabs(k.w), note))
	} else {
		e.top = m.safe(f.titled(m, k.w, md.title, note))
	}

	if md.x < 0 {
		e.keys = m.safe(side + hintRow(k.hints, k.w-2) + side)
	}

	return e
}

// boxEntry is a box's input as drawn, without the terminal's caret, and the
// cell that one stands at, -1 for none.
type boxEntry struct {
	key   entryKey
	line  string
	caret int
}

// entryKey is what boxEntry hangs on.
type entryKey struct {
	value, suggestion    string
	pos, anchor, w, look int
	selected, wc         bool
}

func (md *modal) entryKey(m *Model, w int) entryKey {
	if !md.hasInput() {
		return entryKey{}
	}

	in := &md.input
	k := entryKey{in.Value(), "", in.Position(), in.anchor, w, lookGen, in.selected, !m.graphemes}

	if md.complete != nil {
		k.suggestion = in.CurrentSuggestion()
	}

	return k
}

// entryRow is the box's row its input is on.
func (md *modal) entryRow() int { return 1 + b2i(md.x < 0) }

// inputRow is the box's input between its sides.
func (md *modal) inputRow(m *Model, k entryKey) string {
	in, side := &md.entry, md.edges.side
	if in.key == k {
		return in.line
	}

	md.input.SetWidth(k.w - 4 - strWidth(md.input.Prompt)) // a blank before it, its caret after

	line := md.input.line(k.w - 3)
	if line.at >= 0 {
		line.at += 2 // past the side and the blank
	}

	*in = boxEntry{k, side + " " + m.safe(line.out) + side, line.at}

	return in.line
}

// hintRow is a box's last row, its keys.
func hintRow(hints string, w int) string {
	return row(w, 0, append([]seg{sg(" ", plain)}, keySegs(hints, w-2)...))
}

// boxRows are a box's item rows as last drawn, from item top on.
type boxRows struct {
	top   int
	rows  []boxRow
	spare []boxRow // the room of the draw before
}

type boxRow struct {
	key boxRowKey
	s   string
}

// boxRowKey is what an item's row in a box hangs on.
type boxRowKey struct {
	label, hint, inline, file, pattern string
	bar                                string // the scrollbar's cell
	segs, right                        segsKey
	w, look                            int
	sel, runs, always, words           bool
	kind                               rowKind
	dimTo                              uint8
	wc                                 bool
}

// rowKind is what a row of a box is.
type rowKind uint8

const (
	itemKind   rowKind = iota
	noKind             // under the last one
	styledKind         // one whose label carries its styles
	ownKind            // one of segs
	detailKind         // the selected item's detail
	ruleKind           // a rule between groups
	dashKind           // one between items with more rows, as Usage rules its accounts apart
	headKind           // a group's heading
)

// itemRows adds the rows of the items in view to lines. One drawn last time
// for the same key is that one, wherever it scrolled to.
func (md *modal) itemRows(m *Model, lines []string, k *boxKey) []string {
	iw, was := k.w-2, &md.rowsDrawn
	now := was.spare[:0]
	rw := iw

	var bar []string

	if md.size() > k.rows && iw > 1 { // the geometry a click on it reads back (listBar)
		rw--
		bar = vbar{md.size(), k.rows, k.top}.cells(md.l.bar)
	}

	for y := range k.rows {
		i := k.top + y

		now = append(now, boxRow{key: boxRowKey{w: rw, look: lookGen, kind: noKind, wc: k.edges.wc}})
		on := &now[y]

		if bar != nil {
			on.key.bar = bar[y]
		}

		var it *item

		if i < md.size() {
			it = md.row(i)
			md.rowKey(&on.key, it, i)
		}

		if j := i - was.top; j >= 0 && j < len(was.rows) && was.rows[j].key == on.key {
			on.s = was.rows[j].s
		} else {
			on.s = md.boxRow(m, it, &on.key)
		}

		lines = append(lines, on.s)
	}

	was.top, was.rows, was.spare = k.top, now, was.rows

	return lines
}

// boxRow is it, a row of the box, drawn between the box's sides, its bar's
// cell after it.
func (md *modal) boxRow(m *Model, it *item, k *boxRowKey) string {
	side := md.edges.side

	if k.kind == ruleKind {
		if k.bar == "" || pal.trackBg == 0 && strings.TrimSpace(ansi.Strip(k.bar)) == "" { // no scrollbar, or none of it drawn here
			return md.edges.rule
		}

		return fg(pal.boxBorder).Render("├"+strings.Repeat(frameLine, k.w)) + k.bar + side
	}

	b := md.rowBuf[:0]
	b = append(b, side...)

	if k.kind == itemKind {
		b = md.itemRow(b, it, k)
	} else {
		b = append(b, md.listRow(it, k)...)
	}

	b = append(append(b, k.bar...), side...)
	md.rowBuf = b

	s := string(b)
	if k.kind == itemKind && isPrintable(k.label) && isPrintable(k.hint) && isPrintable(k.inline) { // its signs and icons are safe
		return s
	}

	return m.safe(s)
}

// rowKey is k for row i of the box, it.
func (md *modal) rowKey(k *boxRowKey, it *item, i int) {
	k.label, k.hint = it.label, it.hint

	switch {
	case it.cont:
		k.kind, k.sel = detailKind, i-1 == md.l.sel
	case it.sep && it.hint == "" && it.label == "":
		k.kind = ruleKind
		if i+1 < md.size() && md.row(i+1).more != nil || i > 0 && md.disp[i-1].part {
			k.kind = dashKind
		}

	case it.sep:
		k.kind = headKind
	case it.styled:
		k.kind = styledKind
	case len(it.segs) > 0:
		k.kind, k.segs, k.right = ownKind, keyOfSegs(it.segs), keyOfSegs(it.right)
		o := md.owner(i)
		k.sel = o == md.l.sel && md.disp[o].run != nil

	default:
		k.kind, k.inline, k.file = itemKind, it.inline, it.file
		k.pattern = ifElse(it.words, md.input.Value(), md.pattern)
		k.sel, k.runs, k.always, k.words, k.dimTo = i == md.l.sel, it.run != nil, it.always, it.words, it.dimTo
	}
}

// listRow is it drawn, a row of the box that is no plain item (itemRow).
func (md *modal) listRow(it *item, k *boxRowKey) string {
	var bg ink
	if k.sel {
		bg = pal.selBg
	}

	switch k.kind {
	case noKind:
		return blank(k.w)

	case detailKind:
		return row(k.w, bg, []seg{sg("   "+it.label, dim)})

	case dashKind:
		return " " + fg(pal.whitespace).Render(strings.Repeat("╌", max(k.w-2, 0))) + " "

	case headKind:
		if it.hint != "" {
			return row(k.w, 0, []seg{sg(" "+it.label, dim)}, sg(it.hint+" ", dim))
		}

		return fit(" "+dim.Render(visible(it.label)), k.w)

	case styledKind:
		return fit(" "+it.label, k.w)
	case itemKind, ownKind, ruleKind:
	}

	left := append([]seg{sg(" ", plain)}, it.segs...)
	right := append(append([]seg{sg(" ", plain)}, it.right...), sg(" ", plain))

	return row(k.w, bg, left, right...)
}

// itemRow adds an item's row in the box to b: its label marked where the
// query matched it, its hint at the right, lit when selected. Its pieces take
// their styles' escapes from roleSides, worked out once for the box, not for
// each piece: a box draws a few dozen rows for each key.
func (md *modal) itemRow(b []byte, it *item, k *boxRowKey) []byte {
	lit := k.sel && k.runs
	r := md.roleSides(lit, k.runs)

	if strings.ContainsAny(it.label, "\t\n\x1b") || strings.ContainsAny(it.hint, "\t\n\x1b") || strings.ContainsAny(it.inline, "\t\n\x1b") { // a piece row does not draw as it is
		return append(b, md.itemRowSegs(it, k.sel, k.w)...)
	}

	left := md.labelParts(append(md.parts[:0], part{" ", r.st}), it, r)
	if it.inline != "" {
		left = append(left, part{" " + it.inline, r.note})
	}

	md.parts = left

	hint := it.hint + " "
	if it.hint != "" {
		hint = " " + hint // a label cut short keeps a cell from it
	}

	return rowParts(b, k.w, left, r.gap, part{hint, r.note})
}

// part is a piece of a row and its style's escapes either side of it.
type part struct {
	s     string
	sides [2]string
}

// roles are the escapes of the styles a box's rows are drawn in, on a row
// lit or not: its text, the text lit where the query matched, the notes and
// their lit matches, the blanks.
type roles struct {
	st, hi, note, noteHi, gap [2]string
	lit                       bool
}

// roleSides are the roles for a row lit or not, and of an item that runs or
// is dimmed, worked out once while the palette stays.
func (md *modal) roleSides(lit, runs bool) *roles {
	k := roleKey{lit, runs, lookGen}
	if r, ok := md.roles[k]; ok {
		return r
	}

	st, note := plain, dim
	if !runs {
		st = dim
	}

	var bg ink
	if lit {
		bg = pal.selBg
		if pal.selFg != 0 {
			st = st.Foreground(pal.selFg)
		}
	}

	r := &roles{lit: lit}
	for _, x := range []struct {
		to *[2]string
		st style
	}{
		{&r.st, st},
		{&r.hi, st.Foreground(pal.highlightFg).Bold(true)},
		{&r.note, note},
		{&r.noteHi, note.Foreground(pal.highlightFg).Bold(true)},
		{&r.gap, plain},
	} {
		if bg != 0 {
			x.st = x.st.Background(bg)
		}

		pre, suf := x.st.sides()
		*x.to = [2]string{pre, suf}
	}

	if md.roles == nil {
		md.roles = map[roleKey]*roles{}
	}

	md.roles[k] = r

	return r
}

// roleKey is what a box's roles hang on.
type roleKey struct {
	lit, runs bool
	look      int
}

// labelParts is label in parts.
func (md *modal) labelParts(dst []part, it *item, r *roles) []part {
	if it.words { // a line found: its number dim, the query's words lit in the text
		n := int(it.dimTo)
		dst = append(dst, part{it.label[:n], r.note})

		return appendRunParts(dst, it.label[n:], wordRuns(md.input.Value(), it.label[n:]), r.st, r.hi)
	}

	var hits []int
	if !it.always { // a row listed whatever the query matched nothing
		hits = fuzzyHits(md.pattern, it.label)
	}

	if it.file == "" {
		return appendHitParts(dst, it.label, hits, r.st, r.hi)
	}

	dst = append(dst, md.iconPart(it.file, r.lit))

	slash := strings.LastIndexByte(it.label, '/')
	if slash < 0 {
		return appendHitParts(dst, it.label, hits, r.st, r.hi)
	}

	at, on := slices.BinarySearch(hits, slash)
	inDir, inName := hits[:at], hits[at+b2i(on):]

	for i := range inName {
		inName[i] -= slash + 1
	}

	dst = appendHitParts(dst, it.label[slash+1:], inName, r.st, r.hi)

	return appendHitParts(append(dst, part{"  ", r.note}), it.label[:slash], inDir, r.note, r.noteHi)
}

// iconPart is file's icon as a part, its sides worked out once for each kind
// of file while the palette stays.
func (md *modal) iconPart(file string, lit bool) part {
	k := iconKey{kindOf(file, false, false), lit, lookGen}

	p, ok := md.icons[k]
	if !ok {
		x := iconSeg(file, false, false)
		if lit {
			x.st = x.st.Background(pal.selBg)
		}

		pre, suf := x.st.sides()
		p = part{x.s, [2]string{pre, suf}}

		if md.icons == nil {
			md.icons = map[iconKey]part{}
		}

		md.icons[k] = p
	}

	return p
}

// iconKey is what an icon's part hangs on.
type iconKey struct {
	kind string
	lit  bool
	look int
}

// appendHitParts is appendMarked in parts: the bytes at, a run of them a
// part, in hi.
func appendHitParts(out []part, label string, at []int, st, hi [2]string) []part {
	last := 0

	for k := 0; k < len(at); {
		i, j := at[k], at[k]+1
		for k++; k < len(at) && at[k] == j; k++ {
			j++
		}

		if i > last {
			out = append(out, part{label[last:i], st})
		}

		out, last = append(out, part{label[i:j], hi}), j
	}

	return append(out, part{label[last:], st})
}

// appendRunParts is appendRuns in parts: the byte ranges runs in hi.
func appendRunParts(out []part, label string, runs [][2]int, st, hi [2]string) []part {
	last := 0

	for _, r := range runs {
		if r[0] > last {
			out = append(out, part{label[last:r[0]], st})
		}

		out, last = append(out, part{label[r[0]:r[1]], hi}), r[1]
	}

	return append(out, part{label[last:], st})
}

// rowParts adds row for parts to b: the same bytes, the styles' escapes taken
// as they are.
func rowParts(b []byte, w int, left []part, gap [2]string, right part) []byte {
	rw := strWidth(right.s)
	if rw > w {
		right, rw = part{}, 0
	}

	paint := func(x part) {
		b = append(append(append(b, x.sides[0]...), x.s...), x.sides[1]...)
	}

	used := 0
	for i, x := range left {
		rem := w - rw - used
		if rem <= 0 {
			break
		}

		sw := strWidth(x.s)
		if sw > rem || sw == rem && slices.ContainsFunc(left[i+1:], func(p part) bool { return strings.TrimSpace(p.s) != "" }) {
			x.s = truncate(x.s, rem-1, "") + "…"
			sw = strWidth(x.s)
		}

		used += sw

		paint(x)
	}

	if g := w - rw - used; g > 0 {
		paint(part{blank(g), gap})
	}

	if right.s != "" {
		paint(right)
	}

	return b
}

// itemRowSegs is itemRow through row, a style looked at for each piece: what
// draws a row with a tab or a line break in it.
func (md *modal) itemRowSegs(it *item, sel bool, rw int) string {
	st, note := plain, dim
	if it.run == nil {
		st = dim
	}

	var bg ink
	if sel && it.run != nil {
		bg, note = pal.selBg, dim // the grey can be the selection's own color (the terminal theme's 8)
		if pal.selFg != 0 {
			st = st.Foreground(pal.selFg)
		}
	}

	left := md.label(append(make([]seg, 0, 8), sg(" ", st)), it, st, note) // room for the usual row: no slice grown
	if it.inline != "" {
		left = append(left, sg(" "+it.inline, note))
	}

	hint := it.hint + " "
	if it.hint != "" {
		hint = " " + hint // a label cut short keeps a cell from it
	}

	return row(rw, bg, left, sg(hint, note))
}

// dialogView draws the message, the focused button's hint and the buttons,
// the focused one in the button color: what ⏎ runs.
func (md *modal) dialogView(iw int) string {
	body := md.dialogBody(iw)
	f := frameOf()
	side := f.st.Render(frameSide)
	lines := []string{f.st.Render("╭" + strings.Repeat(frameLine, iw) + "╮")}

	if md.x < 0 {
		lines = append(lines, side+blank(iw)+side)
	}

	for _, l := range body.msg {
		lines = append(lines, side+fit(" "+bold.Render(l), iw)+side)
	}

	var hint []string
	if md.l.sel >= 0 && md.l.sel < len(body.hints) {
		hint = body.hints[md.l.sel]
	}

	for i := range body.hintH {
		l := ""
		if i < len(hint) {
			l = dim.Render(hint[i])
		}

		lines = append(lines, side+fit(" "+l, iw)+side)
	}

	var b strings.Builder

	order, labels, xs := md.buttonRow(iw)
	at := 0

	for k, i := range order {
		st := plain.Background(pal.mutedButtonBg).Foreground(pal.mutedButtonFg)

		switch hot := i == md.hover; {
		case i == md.l.sel:
			st = plain.Background(ifElse(hot, pal.buttonHoverBg, pal.buttonBg)).Foreground(pal.buttonFg)
		case hot:
			st = st.Background(pal.selBg)
		}

		b.WriteString(strings.Repeat(" ", max(xs[k]-at, 0)) + st.Render(" "+labels[k]+" "))
		at = xs[k] + strWidth(labels[k]) + 2
	}

	lines = append(lines, side+blank(iw)+side, side+fit(b.String(), iw)+side, f.bottom(iw+2))

	return strings.Join(lines, "\n")
}

// dialogKey takes every key while a dialog shows: ←→ and tab walk the
// buttons, wrapping, ⏎ runs the focused one, esc cancels.
func (md *modal) dialogKey(m *Model, k tea.KeyPressMsg) tea.Cmd {
	order := md.buttons()
	at := slices.Index(order, md.l.sel)

	switch k.String() {
	case "left", "h", "shift+tab":
		md.l.sel = order[(at-1+len(order))%len(order)]
	case "right", "l", "tab":
		md.l.sel = order[(at+1)%len(order)]
	case "enter", "space":
		return md.choose(m, md.l.sel)
	case "esc", "ctrl+c", "q":
		md.dismiss(m)
	}

	return nil
}

func (md *modal) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	switch {
	case md.form != nil:
		return md.form.key(m, k)
	case md.dialog:
		return md.dialogKey(m, k)
	}

	_, _, _, _, rows := md.rect(m)
	if md.complete != nil {
		switch s := k.String(); {
		case s == "tab" || s == "right" && md.input.Position() == len([]rune(md.input.Value())):
			if s == "tab" && len(md.input.AvailableSuggestions()) == 0 { // none shown until typed or asked for
				md.input.SetSuggestions(md.complete(md.input.Value()))
			}

			if sug := md.input.CurrentSuggestion(); sug != "" && sug != md.input.Value() {
				md.input.SetValue(sug)
				md.input.CursorEnd()
				md.input.SetSuggestions(nil) // the next waits for typing or tab too

				return nil
			}

			if s == "tab" {
				return nil
			}

		case s == "up" || s == "down": // through the other suggestions
			if len(md.input.MatchedSuggestions()) == 0 { // bubbles would go to the one before the first and crash on it
				return nil
			}

			cmd := md.input.Update(k)

			return cmd
		}
	}

	switch s := k.String(); {
	case s == "right" && !md.hasInput() && md.l.sel >= 0 && md.l.sel < md.size() && md.row(md.l.sel).sub != nil:
		md.openBeside(m, md.l.sel)
		return nil

	case md.bar > 0 && (s == "left" || s == "right"):
		m.openBar(md.bar - 1 + ifElse(s == "left", -1, 1))
		return nil

	case md.under != nil && (s == "left" || s == "esc"):
		m.modal = md.under
		return nil

	case s == "f10" && md.x >= 0 && !md.hasInput():
		m.modal = nil
		return nil

	case md.tabs != nil && (s == "tab" || s == "shift+tab"):
		return md.setTab(m, (md.tab+ifElse(s == "tab", 1, len(md.tabs)-1))%len(md.tabs))
	case md.alt != nil && s == "alt+enter":
		return md.alt(m)
	case md.submit == nil && (s == "home" || s == "end" || s == "pgup" || s == "pgdown"):
		md.jump(s, rows)
		md.moved(m)

		return nil
	}

	switch k.String() {
	case "ctrl+c": // copies a selection, as in a file; closes without one
		if text := md.input.selectedText(); text != "" {
			return setClipboard(text, "")
		}

		fallthrough

	case "esc":
		md.dismiss(m)
		return nil

	case "up", "ctrl+p", "shift+tab":
		md.step(-1, rows)
		md.moved(m)

		return nil

	case "down", "ctrl+n", "tab":
		md.step(1, rows)
		md.moved(m)

		return nil

	case "enter":
		if md.submit != nil {
			m.modal = nil
			return md.submit(m, strings.TrimSpace(md.input.Value()))
		}

		return md.choose(m, md.l.sel)
	}

	if !md.hasInput() {
		switch s := k.String(); {
		case s == "k":
			md.step(-1, rows)
		case s == "j":
			md.step(1, rows)
		case s == "q":
			m.modal = nil
		case s == "y" && md.copies != "":
			return setClipboard(md.copies, "copied the error")
		}

		return nil
	}

	before := md.input.Value()
	cmd := md.input.Update(k)

	return tea.Batch(cmd, md.typed(m, before))
}

// typed follows the query a key or a paste changed from before: the
// suggestions, the picker's change, the filter.
func (md *modal) typed(m *Model, before string) tea.Cmd {
	v := md.input.Value()
	if v == before {
		return nil
	}

	if md.complete != nil {
		md.input.SetSuggestions(md.complete(v))
	}

	if !md.filter {
		return nil
	}

	if md.change != nil {
		if c := md.change(m, v); c != nil || m.modal != md {
			return c
		}
	}

	md.refilter()
	md.moved(m)

	return nil
}

// dismiss closes the modal without choosing anything.
func (md *modal) dismiss(m *Model) {
	m.modal = nil
	if md.cancel != nil {
		md.cancel(m)
	}
}

func (md *modal) moved(m *Model) {
	if md.move != nil && md.l.sel >= 0 && md.l.sel < md.size() && md.row(md.l.sel).run != nil {
		md.move(m)
	}
}

// rowAt is the item at list row y; a detail row belongs to the item above.
func (md *modal) rowAt(y, rows int) int {
	i := md.l.at(y, md.size())
	if i < 0 || y >= rows {
		return -1
	}

	if md.row(i).cont && i > 0 {
		i--
	}

	return md.owner(i)
}

// owner is the item display row i is part of: itself, or the item over its
// more rows.
func (md *modal) owner(i int) int {
	for i > 0 && md.disp[i].part {
		i--
	}

	return i
}

func (md *modal) choose(m *Model, i int) tea.Cmd {
	if i < 0 || i >= md.size() {
		return nil
	}

	it := *md.row(i)
	if it.run == nil {
		return nil
	}

	if it.opens {
		md.openBeside(m, i)
		return nil
	}

	md.l.sel = i // what a run shared by many rows reads, quick open's files
	if !md.keep {
		m.modal = nil
	}

	cmd := it.run(m)
	if md.keep && md.build != nil && m.modal == md {
		sel := md.l.sel
		md.items = md.build(m)
		md.refilter()
		md.focus(sel)
	}

	return cmd
}

// onRow reports a key that acts on the selected row: by mouse that is the last
// one the pointer crossed on its way to the key's hint, not the one picked.
func (md *modal) onRow(k tea.KeyPressMsg) bool {
	return k.Code == tea.KeyEnter && ifElse(k.Mod == tea.ModAlt, md.altRow, md.submit == nil)
}

func (md *modal) mouse(m *Model, msg tea.MouseMsg) tea.Cmd {
	if b, ok := md.form.(*imageBox); ok { // it has the pointer wherever that is
		b.mouse(m, msg)
		return nil
	}

	mo := msg.Mouse()
	x, y, w, h, rows := md.rect(m)
	inside := mo.X >= x && mo.X < x+w && mo.Y >= y && mo.Y < y+h

	if md.under != nil && !inside {
		return md.overUnder(m, msg)
	}

	if wf, ok := md.form.(interface{ wheel(cx, d int) }); ok && inside {
		if _, wheel := msg.(tea.MouseWheelMsg); wheel {
			wf.wheel(mo.X-x-1, wheelDelta(mo))
			return nil
		}
	}

	if _, click := msg.(tea.MouseClickMsg); md.form != nil && click { // outside is esc, a row takes the keyboard
		if r := mo.Y - y - 1; !inside {
			return md.form.key(m, tea.KeyPressMsg{Code: tea.KeyEscape})
		} else if r >= 0 {
			return md.form.click(m, r, mo.X-x-1)
		}

		return nil
	}

	if md.dialog { // a click runs a button or, outside, cancels; hover lights a button and leaves the focus, as VS Code's
		md.hover = -1

		order, labels, xs := md.buttonRow(w - 2)
		for k, i := range order {
			if bx := x + 1 + xs[k]; mo.Y == y+h-2 && mo.X >= bx && mo.X < bx+strWidth(labels[k])+2 {
				md.hover = i
			}
		}

		if _, ok := msg.(tea.MouseClickMsg); !ok || mo.Y != y+h-2 && inside {
			return nil
		}

		if !inside {
			md.dismiss(m)
			return nil
		}

		if md.hover >= 0 {
			md.l.sel = md.hover
			return md.choose(m, md.hover)
		}

		return nil
	}

	top := y + md.head()

	switch msg.(type) {
	case tea.MouseMotionMsg: // the row under the mouse is the selection, like a GUI menu
		if i := md.rowAt(mo.Y-top, rows); inside && i >= 0 && md.disp[i].run != nil {
			if i != md.l.sel {
				md.focus(i)
				md.moved(m)
			}

			if md.row(i).sub != nil {
				md.openBeside(m, i)
			}
		}

	case tea.MouseWheelMsg:
		md.l.wheel(wheelDelta(mo), md.size(), rows)
	case tea.MouseClickMsg:
		if !inside {
			md.dismiss(m)
			return nil
		}

		if md.tabs != nil && mo.Y == y {
			if t, _ := tabAt(md.titleTabs(w), mo.X-x-boxTab); t != nil {
				return md.setTab(m, t.i)
			}
		}

		if md.hasInput() && mo.Y == y+1+b2i(md.x < 0) {
			m.clickBox(&md.input, mo.X-x-2) // past the frame's side and a blank
			return nil
		}

		if md.x < 0 && mo.Y == y+h-2 {
			if k, ok := hintKey(md.keysHint(), w-2, mo.X-x-1); ok && !md.onRow(k) {
				return md.key(m, k)
			}
		}

		if i := md.rowAt(mo.Y-top, rows); i >= 0 {
			md.l.sel = i
			return md.choose(m, i)
		}
	}

	return nil
}

// appendMarked is label in st after out's segments, with the bytes at, a
// fuzzy match, in the accent: VS Code's list.highlightForeground. A row grows
// one slice.
func appendMarked(out []seg, label string, at []int, st style) []seg {
	hi := st.Foreground(pal.highlightFg).Bold(true)
	last := 0

	for k := 0; k < len(at); {
		i, j := at[k], at[k]+1 // a run of hits is one segment: each costs the row a style
		for k++; k < len(at) && at[k] == j; k++ {
			j++
		}

		if i > last {
			out = append(out, sg(label[last:i], st))
		}

		out, last = append(out, sg(label[i:j], hi)), j
	}

	return append(out, sg(label[last:], st))
}

func openExternal(path string) error {
	for _, opener := range []string{"xdg-open", "open"} {
		if p, err := exec.LookPath(opener); err == nil {
			return startReaped(exec.Command(p, path))
		}
	}

	return exec.ErrNotFound
}

// startReaped starts cmd and waits for it in the background: a child no one
// waits for stays a zombie until pando exits, one per sound or link opened.
func startReaped(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}

	go func() { _ = cmd.Wait() }() // its exit status is of no use

	return nil
}

// clicks counts clicks in a row on the same cell: double and triple clicks.
type clicks struct {
	x, y, n int
	at      time.Time
}

// count is which click in a row this one is: 1, 2, 3, then 1 again.
func (c *clicks) count(x, y int) int {
	if c.x == x && c.y == y && time.Since(c.at) < 400*time.Millisecond && c.n < 3 {
		c.n++
	} else {
		c.n = 1
	}

	c.x, c.y, c.at = x, y, time.Now()

	return c.n
}

func (c *clicks) double(x, y int) bool { return c.count(x, y) == 2 }
