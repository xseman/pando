package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// changes are a diff's runs of added and deleted lines, [from, to) in meta
// lines. A deletion and the additions that replace it are one change, as
// VS Code's Go to Next Change counts them.
func changes(meta []lineMeta) [][2]int {
	var out [][2]int

	for i := 0; i < len(meta); {
		if !changed(meta[i].kind) {
			i++
			continue
		}

		from := i
		for i < len(meta) && changed(meta[i].kind) {
			i++
		}

		out = append(out, [2]int{from, i})
	}

	return out
}

// changesIn counts the changes of a diff as git gives it, those past the rows
// a view shows too.
func changesIn(raw, path string) int {
	lines := parseDiff(raw, path)

	meta := make([]lineMeta, len(lines))
	for i := range lines {
		meta[i] = lines[i].lineMeta
	}

	return len(changes(meta))
}

func changed(kind byte) bool { return kind == 'a' || kind == 'd' }

// stepTo is the first of starts after line c (d 1) or the last before it
// (d -1), around the ends as VS Code's next change goes; ok is false when
// there are none.
func stepTo(starts []int, c, d int) (int, bool) {
	if len(starts) == 0 {
		return 0, false
	}

	if d > 0 {
		if i := slices.IndexFunc(starts, func(s int) bool { return s > c }); i >= 0 {
			return starts[i], true
		}

		return starts[0], true
	}

	for _, s := range slices.Backward(starts) {
		if s < c {
			return s, true
		}
	}

	return starts[len(starts)-1], true
}

// gotoChange is VS Code's Go to Next Change (d 1) or Previous Change (d -1)
// in a diff: the cursor goes to the change's first line, in the middle of
// the view.
func (p *preview) gotoChange(m *Model, d int) tea.Cmd {
	var starts []int
	for _, c := range changes(p.meta) {
		starts = append(starts, c[0])
	}

	at, rows := p.at().line, p.splitRows()
	if r := splitIndex(rows, at); p.split(m) && r >= 0 && rows[r].l >= 0 { // side by side: from its row's start, a change's deletion
		at = rows[r].l
	}

	n, ok := stepTo(starts, at, d)
	if !ok {
		return flash("no changes", false)
	}

	p.showLine(m, n, false)

	return nil
}

// showLine puts the cursor on meta line n with its row in the middle of the
// view, or on the top row with top set, in either diff layout.
func (p *preview) showLine(m *Model, n int, top bool) {
	p.setLine(m, n)
	p.scrollTo(m, ifElse(top, 0, m.pvH()/2))
}

// setLine puts the cursor on meta line n, the whole line as a diff's cursor
// is, without a selection.
func (p *preview) setLine(m *Model, n int) {
	p.typed, p.anchor = false, nil
	if p.split(m) {
		p.selectTo(n, false)
	} else {
		p.cur = pos{max(min(n, p.lastLine()), 0), 0}
	}
}

// row is the cursor's row among the view's rows, wrapped or side by side.
func (p *preview) row(m *Model) int {
	if p.split(m) {
		return splitIndex(p.splitRows(), p.at().line)
	}

	return p.cursorRow(m.pvW())
}

// scrollTo scrolls so the cursor's row is off rows below the top of the
// view; the cursor stays.
func (p *preview) scrollTo(m *Model, off int) {
	if !p.split(m) {
		p.follow(m.pvW(), m.pvH()) // and sideways
	}

	p.top = max(p.row(m)-max(min(off, m.pvH()-1), 0), 0)
}

// spot is a row of a diff by its file's line numbers, for a load whose rows
// moved to find again.
type spot struct {
	file fileKey // in a diff of several files
	nth  int     // that file's place among them, -1 for a row above the first
	line int     // the row then
	meta lineMeta
	col  int
}

// place is where a diff's cursor was, kept over a reload after an agent's
// edit above it, or over the other context mode (the whole file, or only the
// changes).
type place struct {
	at, from spot // the cursor's row and, with sel, the selection's other end
	sel      bool
	top      spot // the view's first row
	off      int  // the cursor's row on screen; off it, the view stays with top
}

// lineNo is the file's line number meta line n of a diff shows, as VS Code's
// status bar counts: the new side's, a deletion's old one; n+1 anywhere
// else.
func (p *preview) lineNo(n int) int {
	if n < len(p.meta) {
		if l := p.meta[n]; l.b > 0 || l.a > 0 {
			return ifElse(l.b > 0, l.b, l.a)
		}
	}

	return n + 1
}

// spotAt notes the row of c.
func (p *preview) spotAt(c pos) spot {
	s := spot{nth: p.fileAt(c.line), line: c.line, meta: p.meta[c.line], col: c.col}
	if s.nth >= 0 {
		s.file = p.files[s.nth].key()
	}

	return s
}

// spotted is where s is now. A file that is gone leaves its place to the
// other half of it, staged or not, else to the file that took it.
func (p *preview) spotted(s spot) pos {
	var n int

	switch {
	case len(p.files) == 0:
		n = findPlace(p.meta, s.meta)
	case s.nth < 0:
		n = min(s.line, p.files[0].row)
	default:
		i, ok := fileIn(fileAts(p.files), s.file)
		if !ok {
			n = p.files[min(s.nth, len(p.files)-1)].row
			break
		}

		n = p.files[i].row + findPlace(p.meta[p.files[i].row:p.files[i].end], s.meta)
	}

	return pos{n, min(s.col, p.lineLen(n))}
}

// keepPlace notes the cursor's place for the next load, which notes it anew
// when it comes (onLoad).
func (p *preview) keepPlace(m *Model) {
	c := p.at()
	if c.line >= len(p.meta) {
		return
	}

	k := place{at: p.spotAt(c), off: p.row(m) - p.top}
	if a := p.anchor; a != nil && a.line < len(p.meta) {
		k.from, k.sel = p.spotAt(*a), true
	}

	if k.off < 0 || k.off >= m.pvH() {
		k.top = p.spotAt(pos{line: p.rowLine(m, p.top)})
	}

	p.keep = &k
}

// rowLine is the diff's line on row r of the view, wrapped or side by side.
func (p *preview) rowLine(m *Model, r int) int {
	if p.split(m) {
		rows := p.splitRows()

		sr := rows[max(min(r, len(rows)-1), 0)]
		if sr.note != "" {
			return sr.on
		}

		return max(sr.l, sr.r)
	}

	vis := p.rows(m.pvW())

	return vis[max(min(r, len(vis)-1), 0)].line
}

// findAgain puts the cursor and the selection back where keepPlace noted
// them, by line number, on the same screen row; a view scrolled off the
// cursor stays on the rows it showed.
func (p *preview) findAgain(m *Model) {
	k := *p.keep
	p.keep = nil
	p.cur, p.anchor = p.spotted(k.at), nil

	if k.sel {
		a := p.spotted(k.from)
		p.anchor = &a
	}

	if k.off >= 0 && k.off < m.pvH() {
		p.scrollTo(m, k.off)
		return
	}

	top := p.spotted(k.top).line
	if p.split(m) {
		p.top = max(splitIndex(p.splitRows(), top), 0)
		return
	}

	p.rows(m.pvW())
	p.top = p.lineRow[top]
}

// findPlace is the row of meta for the line k was: the same row, else the
// first at or after its new line number (its old one for a deletion), or the
// unfolding gap before that row hiding it, else the last row: the file ends
// before it.
func findPlace(meta []lineMeta, k lineMeta) int {
	if i := slices.Index(meta, k); i >= 0 {
		return i
	}

	if i := slices.IndexFunc(meta, func(l lineMeta) bool {
		if k.b > 0 {
			return l.b >= k.b
		}

		return k.a > 0 && l.a >= k.a
	}); i >= 0 {
		if i > 0 && k.b > 0 && meta[i].b > k.b && meta[i-1].kind == 'h' && meta[i-1].b > 0 { // an unfolding gap, not git's hunk row
			return i - 1
		}

		return i
	}

	return max(len(meta)-1, 0)
}

// stepFile goes to the next (d 1) or previous (d -1) file: in a commit's or
// a pull request's diff to the next file's name, on the top row; in one
// file's, to the diff of the next file in Changes, selected there
// too. Both go around the ends.
func (m *Model) stepFile(d int) tea.Cmd {
	p := &m.pv

	switch p.kind {
	case pvShow, pvAll:
		starts := make([]int, len(p.files))
		for i := range p.files {
			starts[i] = p.files[i].row
		}

		if len(starts) < 2 { // the file names show only when there are several
			return flash("one file", false)
		}

		c := p.at().line
		if i := slices.IndexFunc(starts, func(s int) bool { return s > c }); d < 0 && i != 0 { // from inside a file, back is the file before it
			c = starts[ifElse(i < 0, len(starts), i)-1]
		}

		n, _ := stepTo(starts, c, d)

		p.showLine(m, n, true)
		// The cursor goes on to the file's first change, under its name, as
		// VS Code's multi-file diff puts it in the file.
		next := slices.IndexFunc(starts, func(s int) bool { return s > n })
		for _, ch := range changes(p.meta) {
			if ch[0] > n && (next < 0 || ch[0] < starts[next]) {
				p.setLine(m, ch[0])

				if p.row(m) >= p.top+m.pvH() {
					p.scrollTo(m, m.pvH()/2)
				}

				break
			}
		}

		return nil

	case pvDiff:
	default:
		return nil
	}

	s := &m.scm
	cur, files := -1, []int(nil)

	for i, r := range s.rows {
		if r.kind != rowFile {
			continue
		}

		if r.entry.Path == p.path && r.root == p.root && r.entry.Staged == p.entry.Staged {
			cur = len(files)
		}

		files = append(files, i)
	}

	if len(files) == 0 {
		return nil
	}

	k := (cur + d + len(files)) % len(files)
	if cur < 0 {
		k = ifElse(d > 0, 0, len(files)-1)
	}

	r := s.rows[files[k]]
	s.sel = files[k]
	cmd := s.setRepo(m, r.root) // builds the rows anew, the selection follows

	s.snap(m, s.sel)

	return tea.Batch(cmd, s.activate(m, &r, true))
}

// barChanges are the diff's rows as its scrollbar counts them, wrapped or
// side by side: each row's change bits for vbar.marked and the meta line it
// shows, the deletion's of a side-by-side pair. Nil for anything but a diff.
func (p *preview) barChanges(m *Model) (kinds []byte, lines []int) {
	if p.meta == nil {
		return nil, nil
	}

	bit := func(n int) byte {
		switch {
		case n < 0:
			return 0
		case p.meta[n].kind == 'd':
			return 1
		case p.meta[n].kind == 'a':
			return 2
		}

		return 0
	}

	if p.split(m) {
		rows := p.splitRows()
		kinds, lines = make([]byte, 0, len(rows)), make([]int, 0, len(rows))

		for _, sr := range rows {
			kinds = append(kinds, bit(sr.l)|bit(sr.r))
			lines = append(lines, ifElse(sr.l >= 0, sr.l, sr.r))
		}

		return kinds, lines
	}

	rows := p.rows(m.pvW())
	kinds, lines = make([]byte, 0, len(rows)), make([]int, 0, len(rows))

	for _, vr := range rows {
		kinds, lines = append(kinds, bit(vr.line)), append(lines, vr.line)
	}

	return kinds, lines
}

// markAt is the first line of a change marked on scrollbar row y, off the
// slider, which a click goes to as VS Code's overview ruler does. A cell
// holds every change whose rows land on it: from the cursor on one of them,
// the click goes to the next, so each is a click away.
func (p *preview) markAt(m *Model, y int) (int, bool) {
	b := p.bar(m)
	if ty, sh := b.thumb(); !b.on() || y >= ty && y < ty+sh {
		return 0, false
	}

	kinds, lines := p.barChanges(m)
	cs := changes(p.meta)

	var starts []int

	for r, k := range kinds {
		if k == 0 || b.slotOf(r)/barSlots != y {
			continue
		}

		i, ok := slices.BinarySearchFunc(cs, lines[r], func(c [2]int, n int) int {
			return ifElse(c[1] <= n, -1, ifElse(c[0] > n, 1, 0))
		})
		if ok && !slices.Contains(starts, cs[i][0]) {
			starts = append(starts, cs[i][0])
		}
	}

	if len(starts) == 0 {
		return 0, false
	}

	if i := slices.Index(starts, p.at().line); i >= 0 {
		return starts[(i+1)%len(starts)], true
	}

	return starts[0], true
}
