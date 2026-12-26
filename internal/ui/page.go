package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
)

// pvSettings is the page of pando's own: a tab in the main area as a file's,
// with nothing to read behind it. The other pages are the panel's views, their
// kind their id in viewKeys.
const pvSettings = "settings"

// page is what the tab of a page draws and does; x and y count from its body.
type page interface {
	body(m *Model, w, h int) []string
	key(m *Model, k tea.KeyPressMsg) tea.Cmd
	mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd
	title(m *Model) string // what the group's top edge says at its far end
	hints(m *Model) string
}

// pageOf is the page a tab of kind shows.
func (m *Model) pageOf(kind string) page {
	if v := viewOf(kind); v != noView {
		return viewTab{v}
	}

	return &m.set
}

// pageIcons are the icons of the pages' tabs, by kind.
var pageIcons = map[string]glyph{
	viewKeys[viewFiles]: icFiles, viewKeys[viewGit]: icGit, viewKeys[viewSearch]: icFind,
	viewKeys[viewUsage]: icUsage, viewKeys[viewMachines]: icRemote, pvSettings: icSettings,
}

// pageBack is what a page opened over, which closing it goes back to: the
// group and its tab, the session in front of it, and the keyboard's place.
type pageBack struct {
	pane    *pane
	tab     string
	session bool
	focus   int
}

// showsPage reports whether the active group shows the page kind.
func (m *Model) showsPage(kind string) bool { return m.showsPreview() && m.pv.kind == kind }

// openPage shows the page p with the keyboard on it.
func (m *Model) openPage(p preview) tea.Cmd {
	m.modal = nil

	if !m.showsPage(p.kind) {
		m.pageBack = pageBack{pane: m.cur, tab: m.pv.id(), session: m.showsSession(), focus: m.focus}
	}

	cmd := m.setPreview(p)
	m.focus = onMain

	return cmd
}

// closePage closes the page shown and goes back to what it opened over, as
// far as that is still there.
func (m *Model) closePage() tea.Cmd {
	back := m.pageBack
	cmds := []tea.Cmd{m.closeEditor(m.edIdx)}

	if slices.Contains(m.grid.leaves(), back.pane) {
		cmds = append(cmds, m.focusGroup(back.pane))
	}

	if i := slices.IndexFunc(m.editors, func(e preview) bool { return e.id() == back.tab }); i >= 0 {
		cmds = append(cmds, m.showEditor(i))
	}

	if back.session && m.sess != "" {
		m.preview = false
	}

	m.focus = back.focus
	m.fixFocus()

	return tea.Batch(append(cmds, m.fetchScreen())...)
}

// pageHit is a click target of a page: cells x0 to x1 of body row y.
type pageHit struct {
	y, x0, x1 int
	key       string               // the row it selects, "" for none
	run       func(*Model) tea.Cmd // what it does, nil for nothing more
}

// pgRow is a body row of a page; key is set on a row the keyboard stops at,
// the rows in a run with one key being one stop.
type pgRow struct {
	key         string
	left, right []seg
	hits        []pageHit // x ranges and actions; y is filled when drawn
	act         func(*Model) tea.Cmd
	tip         string // what the mouse on it says

	held  bool // a drag carries it: it fades where it is
	ruled bool // a drag's drop mark is under it
}

// pageList is a page's rows as drawn last: sel is the selected row's key,
// which a list that changes under it keeps.
type pageList struct {
	v      view // the view it is the list of; Settings, no view, has Sessions' zero
	sel    string
	top    int
	follow bool      // a key moved sel: the next draw scrolls to it
	hits   []pageHit // what a click on the body as last drawn does

	drawn []pgDrawn // the rows drawn last, by their place in the body

	above int // the rows of the body over the list, the page's own
}

// pgDrawn is a row of a page as it was drawn, with all it was drawn from.
type pgDrawn struct {
	left, right []seg
	ruled, held bool
	w, cw       int
	bg          ink
	look        int // lookGen
	line        string
}

// of is r, w cells wide on bg, what it says in its first cw; the row d
// holds when that says the same.
func (d *pgDrawn) of(r pgRow, w, cw int, bg ink) string {
	if d.line != "" && d.w == w && d.cw == cw && d.bg == bg && d.look == lookGen && d.ruled == r.ruled && d.held == r.held &&
		slices.Equal(d.left, r.left) && slices.Equal(d.right, r.right) {
		return d.line
	}

	line := markedRow(r.ruled, w, bg, r.left, slices.Concat(r.right, []seg{sg(blank(w-cw), plain)})...)
	if r.held {
		line = fadedRow(line, w)
	}

	*d = pgDrawn{r.left, r.right, r.ruled, r.held, w, cw, bg, lookGen, line}

	return line
}

// keys are the keys of the rows the keyboard stops at, in order.
func keys(rows []pgRow) []string {
	var out []string

	for _, r := range rows {
		if r.key != "" {
			out = append(out, r.key)
		}
	}

	return slices.Compact(out)
}

// step moves the selection as key s does, no further than either end; false
// for a key that moves nothing.
func (l *pageList) step(rows []pgRow, s string) bool {
	ks := keys(rows)
	i := slices.Index(ks, l.sel)

	switch s {
	case "up", "k":
		i--
	case "down", "j":
		i++
	case "home", "g":
		i = 0
	case "end", "G":
		i = len(ks) - 1
	default:
		return false
	}

	if len(ks) > 0 { // a machine with no projects has no row to select
		l.sel, l.follow = ks[max(min(i, len(ks)-1), 0)], true
	}

	return true
}

// act runs the selected row's ⏎.
func (l *pageList) act(m *Model, rows []pgRow) tea.Cmd {
	for _, r := range rows {
		if r.key == l.sel && r.act != nil {
			return r.act(m)
		}
	}

	return nil
}

// hold keeps the selection on a row there is: the first once its own is gone.
func (l *pageList) hold(rows []pgRow) {
	if ks := keys(rows); !slices.Contains(ks, l.sel) {
		l.sel = ""
		if len(ks) > 0 {
			l.sel = ks[0]
		}
	}
}

// draw is the rows in view in a body of w by h, what they say in its first cw
// cells, the selected ones and those under the mouse tinted whole.
func (l *pageList) draw(m *Model, rows []pgRow, w, cw, h int) []string {
	l.hold(rows)

	if first := slices.IndexFunc(rows, func(r pgRow) bool { return r.key == l.sel }); l.follow && first >= 0 {
		last := first
		for last+1 < len(rows) && rows[last+1].key == l.sel {
			last++
		}

		l.top = min(max(l.top, last-h+1), first)
		if last < h { // what stands over the first rows shows with them
			l.top = 0
		}
	}

	l.follow = false
	l.top = max(min(l.top, len(rows)-h), 0)

	x0, y0, lit := m.mainX(), m.mainY(), m.focus == onMain
	if l.v != viewAgents {
		x0, y0, lit = m.viewRect(l.v).x, m.bodyTop(l.v), m.focused(l.v)
	}

	x, y := m.mouseX-x0, m.mouseY-y0-l.above
	over := l.top + y

	if m.modal != nil || x < 0 || x >= w || y < 0 || y >= h || over >= len(rows) {
		over = -1
	}

	if len(l.drawn) != h {
		l.drawn = make([]pgDrawn, max(h, 0))
	}

	out := make([]string, 0, h)
	l.hits = l.hits[:0]

	for k := l.top; k < len(rows) && len(out) < h; k++ {
		r, y := rows[k], len(out)

		var bg ink

		switch {
		case r.key != "" && r.key == l.sel && lit:
			bg = pal.selBg
		case r.key != "" && over >= 0 && rows[over].key == r.key:
			bg = pal.hoverBg
		}

		if k == over && r.tip != "" {
			m.tip = r.tip
		}

		out = append(out, l.drawn[y].of(r, w, cw, bg))

		if r.key != "" {
			l.hits = append(l.hits, pageHit{y: y, x0: 0, x1: w, key: r.key})
		}

		for _, h := range r.hits {
			h.y, h.key = y, r.key
			l.hits = append(l.hits, h)
		}
	}

	for len(out) < h {
		out = append(out, blank(w))
	}

	return out
}

// press takes a left click, which selects its row, and the wheel. run is
// what the cell clicked does, nil for nothing of its own; onRow says the
// click selected a row.
func (l *pageList) press(msg tea.MouseMsg, x, y int) (run func(*Model) tea.Cmd, onRow bool) {
	if _, wheel := msg.(tea.MouseWheelMsg); wheel {
		l.top = max(l.top+wheelDelta(msg.Mouse()), 0) // draw keeps it off the end

		return nil, false
	}

	if c, click := msg.(tea.MouseClickMsg); !click || c.Button != tea.MouseLeft {
		return nil, false
	}

	for _, h := range l.hits {
		if h.y != y-l.above || x < h.x0 || x >= h.x1 {
			continue
		}

		if h.key != "" {
			l.sel, onRow = h.key, true
		}

		if h.run != nil {
			run = h.run
		}
	}

	return run, onRow
}
