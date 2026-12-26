package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// freshFrame is the frame m draws with nothing kept from the frames before
// it, m and its caches left as they were: what View answers must show the
// same cells, whatever it kept. A new cache is dropped in dropCaches.
func freshFrame(m *Model) tea.View {
	back := dropCaches(m)
	v := m.View()

	for _, put := range slices.Backward(back) {
		put()
	}

	return v
}

// freshDiff is frameDiff of v, which m drew last, and freshFrame.
func freshDiff(m *Model, v tea.View) string {
	fresh := freshFrame(m)

	if m.baseKey().d != nil { // the frame under a drag stays as the drag found it, the row lit under the mouse with it
		v.Content, fresh.Content = ansi.Strip(v.Content), ansi.Strip(fresh.Content)
	}

	return frameDiff(v, fresh)
}

// dropped zeroes *p and returns what puts it back.
func dropped[T any](p *T) func() {
	was := *p

	var zero T

	*p = zero

	return func() { *p = was }
}

// dropCaches forgets all that drawing keeps for the next frame, in m and in
// the package, and returns what puts it back, last first.
func dropCaches(m *Model) []func() {
	back := []func(){
		dropped(&m.drawn), dropped(&m.drawnAt), dropped(&m.base), dropped(&m.tabsAt),
		dropped(&m.owed), dropped(&m.due), dropped(&m.written), dropped(&m.covered),
		dropped(&m.fits), dropped(&m.cuts), dropped(&m.ex.rows),
		dropped(&m.bars), dropped(&m.joined), dropped(&m.carets), dropped(&m.around), dropped(&m.content), dropped(&m.status), dropped(&m.hairs),
		dropped(&m.dims), dropped(&m.halves),
		dropped(&m.segBuf), dropped(&m.wires), dropped(&m.profileOn),
		dropped(&m.ag.laid), dropped(&m.ag.drawn), dropped(&m.wsAt), dropped(&m.mp.laid),
		dropped(&m.scm.drawn), dropped(&m.scm.box), dropped(&m.sr.drawn), dropped(&m.sr.head), dropped(&m.sr.laid),
	}

	noteRaw, noteList := m.noteRaw, m.noteList
	m.noteRaw, m.noteList = "\x00", nil // no state's: read again

	back = append(back, func() { m.noteRaw, m.noteList = noteRaw, noteList })

	for md := m.modal; md != nil; md = md.under {
		back = append(back, dropped(&md.drawn), dropped(&md.edges), dropped(&md.entry), dropped(&md.rowsDrawn), dropped(&md.body),
			dropped(&md.roles), dropped(&md.icons), dropped(&md.measured))

		switch f := md.form.(type) {
		case *dirForm:
			back = append(back, dropped(&f.rows))
		case *contForm:
			back = append(back, dropped(&f.l.barred))
		}
	}

	back = append(back, dropPreview(&m.pv)...)
	back = append(back, dropped(&m.term.drawn), dropped(&m.term.spare), dropped(&m.tv.drawn), dropped(&m.tv.spare))

	for _, p := range m.grid.leaves() {
		if p != m.cur { // the active group's are m.pv and m.term
			back = append(back, dropPreview(&p.g.pv)...)
			back = append(back, dropped(&p.g.term.drawn), dropped(&p.g.term.spare))
		}
	}

	for i := range sidesCache {
		was := sidesCache[i].Swap(nil)

		back = append(back, func() { sidesCache[i].Store(was) })
	}

	for i := range markedCells {
		was := markedCells[i].Swap(nil)

		back = append(back, func() { markedCells[i].Store(was) })
	}

	return back
}

// dropPreview is dropCaches for one editor.
func dropPreview(p *preview) []func() {
	back := []func(){
		dropped(&p.rowsNow), dropped(&p.rowsWas), dropped(&p.shown), dropped(&p.shownOf), dropped(&p.guideOf), dropped(&p.pairs), dropped(&p.pairsOf),
		dropped(&p.vis), dropped(&p.visKey), dropped(&p.lineRow), dropped(&p.hov.lines), dropped(&p.hov.linesW),
		dropped(&p.sizes), dropped(&p.sizesOf), dropped(&p.halves), dropped(&p.sides), dropped(&p.marks), dropped(&p.probs), dropped(&p.probsAt), dropped(&p.hlAt),
	}

	if p.md == 1 && p.mdShown > 0 { // lines hold the rendering
		lines, rows := p.lines, p.plain
		styled, text := new(mdBlocks).render(p.text(), p.mdShown, lookDark)

		p.lines, p.plain = styled, make([][]rune, len(text))
		for i, l := range text {
			p.plain[i] = []rune(l)
		}

		back = append(back, func() { p.lines, p.plain = lines, rows })
	}

	return append(back, dropped(&p.mdW), dropped(&p.mdLines), dropped(&p.mdPlain), dropped(&p.mdBlocks))
}

// frameDiff says where two frames show something else: a row's cells (text,
// colors, attributes, links), whatever the bytes, the cursor or the title; "" for the same.
func frameDiff(got, want tea.View) string {
	if g, w := got.Cursor, want.Cursor; (g == nil) != (w == nil) || g != nil && (g.Position != w.Position || g.Shape != w.Shape || g.Blink != w.Blink) {
		return fmt.Sprintf("cursor %+v, want %+v", g, w)
	}

	if got.WindowTitle != want.WindowTitle {
		return fmt.Sprintf("title %q, want %q", got.WindowTitle, want.WindowTitle)
	}

	if strings.Contains(got.Content, caretMark) {
		return "a caret's mark is written"
	}

	if got.Content == want.Content {
		return ""
	}

	g, w := strings.Split(got.Content, "\n"), strings.Split(want.Content, "\n")
	if len(g) != len(w) {
		return fmt.Sprintf("%d rows, want %d", len(g), len(w))
	}

	for y := range g {
		if g[y] == w[y] {
			continue
		}

		a, b := dimCellsOf(g[y]), dimCellsOf(w[y])
		for x := range max(len(a), len(b)) {
			if x >= len(a) || x >= len(b) || a[x] != b[x] {
				return fmt.Sprintf("row %d from cell %d:\ngot  %q\nwant %q\ngot  %q\nwant %q", y, x, ansi.Strip(g[y]), ansi.Strip(w[y]), g[y], w[y])
			}
		}
	}

	return ""
}
