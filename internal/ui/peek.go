package ui

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/lsp"
)

// peek is a list of locations, VS Code's references widget: the selected
// location on the left, every location grouped by file on the right. The
// panel's Problems tab has one; the References open inline, in the editor
// under the cursor's line.
type peek struct {
	title   string
	inline  bool // in the editor, under the cursor's line: the References
	hov     int  // inline, the row under the mouse; -1 none
	w, h    int  // the size it was last drawn at, which keys and clicks go by
	files   []peekFile
	rows    []peekRow
	l       list
	closed  map[string]bool
	srcOf   string   // the file shown on the left
	srcLen  int      // its lines
	src     []string // those of them it colored, from srcFrom on
	srcFrom int
}

type peekFile struct {
	path string
	locs []peekLoc
}

// peekLoc is one location with the line it sits on, the match in runes of
// text; trim is the indent text drops, which the source pane keeps. A
// problem's has its message and severity, which its row shows instead.
type peekLoc struct {
	loc  lsp.Location
	text string
	a, b int
	msg  string
	sev  int
	trim int
}

// peekRow is a file header (loc -1) or one of its locations.
type peekRow struct{ file, loc int }

// openPeek shows locations inline under the cursor's line, the first one
// selected.
// ponytail: it reads every result file on the update loop, so a reference
// search over hundreds of files stalls the TUI; move the reads into a
// tea.Cmd that hands back the built rows if that ever bites (the problems
// list does: showProblems).
func (m *Model) openPeek(title string, locs []lsp.Location) tea.Cmd {
	return m.showPeek(buildPeek(title, locs, nil))
}

// showPeek opens pk focused, its first location selected: the Problems in
// the panel's tab, the References inline, the editor scrolled to make room
// under the cursor's line.
func (m *Model) showPeek(pk *peek) tea.Cmd {
	pk.build()
	pk.l.sel = min(1, len(pk.rows)-1)

	if pk.title == "Problems" {
		m.probs = pk
		return m.showPanel(ptProblems)
	}

	pk.inline, pk.hov = true, -1
	m.refs, m.focus = pk, onMain

	if k, room := m.pv.cursorRow(m.pvW()), m.pvH()-m.peekH()-1; k-m.pv.top > room {
		m.pv.top = k - room
	}

	return nil
}

// peekH is the height of the References inline, 0 while they are closed.
func (m *Model) peekH() int {
	if m.refs == nil || !m.showsPreview() || m.focus == offMain { // the active group's, not one drawn beside it
		return 0
	}

	return min(max(m.pvH()*45/100, 6), max(m.pvH()-2, 1), m.pvH()-1)
}

// peekRow is the editor's text row the References open under: the cursor's,
// kept where the widget fits below it.
func (m *Model) peekRow() int {
	return max(min(m.pv.cursorRow(m.pvW())-m.pv.top, m.pvH()-m.peekH()-1), 0)
}

// withPeek is the editor's text rows, h of them, with the References
// inline under the cursor's line, w wide: what they cover is under them.
func (m *Model) withPeek(text []string, w, h int) []string {
	for len(text) < h {
		text = append(text, "")
	}

	r, ph := m.peekRow(), m.peekH()

	return append(append(slices.Clip(text[:r+1]), m.refs.view(m, w, ph)...), text[r+1:h-ph]...)
}

// buildPeek groups locations by file with the line each sits on, read from
// disk; probs, when set, are each location's problem, by index.
func buildPeek(title string, locs []lsp.Location, probs []lsp.Diagnostic) *peek {
	byPath := map[string][]int{}
	for i, l := range locs {
		byPath[l.Path] = append(byPath[l.Path], i)
	}

	pk := &peek{title: title, closed: map[string]bool{}}

	for _, path := range slices.Sorted(maps.Keys(byPath)) {
		is := byPath[path]
		slices.SortStableFunc(is, func(i, j int) int {
			worse := 0 // problems: the worst first, as VS Code's Problems lists them
			if probs != nil {
				worse = probs[i].Severity - probs[j].Severity
			}

			return cmp.Or(worse, locs[i].Line-locs[j].Line, locs[i].Col-locs[j].Col)
		})

		lines := fileLines(path)
		f := peekFile{path: path}
		texts := map[int]string{} // each line's, once for all that sit on it

		for _, i := range is {
			l, raw := locs[i], ""
			if l.Line < len(lines) {
				raw = lines[l.Line]
			}

			a, b := displayCol(raw, lsp.RuneCol(raw, l.Col)), len([]rune(expandTabs(raw)))
			if l.EndLine == l.Line {
				b = displayCol(raw, lsp.RuneCol(raw, l.EndCol))
			}

			text, ok := texts[l.Line]
			if !ok {
				text = strings.Clone(strings.TrimLeft(expandTabs(raw), " ")) // the list outlives the file's text
				texts[l.Line] = text
			}

			trim := len([]rune(expandTabs(raw))) - len([]rune(text))
			loc := peekLoc{loc: l, text: text, a: max(a-trim, 0), b: max(b-trim, 0), trim: trim}

			if probs != nil {
				loc.msg, loc.sev = firstLine(probs[i].Message), probs[i].Severity
			}

			f.locs = append(f.locs, loc)
		}

		pk.files = append(pk.files, f)
	}

	return pk
}

func (pk *peek) build() {
	pk.rows = pk.rows[:0]
	for i, f := range pk.files {
		pk.rows = append(pk.rows, peekRow{i, -1})
		if !pk.closed[f.path] {
			for j := range f.locs {
				pk.rows = append(pk.rows, peekRow{i, j})
			}
		}
	}
}

// follow takes over the open list old, built again from what it lists now:
// its closed files, its scroll, its selected location, or the row it sat on
// when that is gone.
func (pk *peek) follow(old *peek) {
	pk.closed, pk.l = old.closed, old.l
	pk.build()

	if at, ok := old.selected(); ok {
		if k := slices.IndexFunc(pk.rows, func(r peekRow) bool { return r.loc >= 0 && pk.files[r.file].locs[r.loc].loc == at.loc }); k >= 0 {
			pk.l.sel = k
		}
	}

	pk.l.sel = min(pk.l.sel, len(pk.rows)-1)
}

func (pk *peek) count() int {
	n := 0
	for _, f := range pk.files {
		n += len(f.locs)
	}

	return n
}

// selected is the location under the cursor, false on a file header.
func (pk *peek) selected() (peekLoc, bool) {
	if pk.l.sel < 0 || pk.l.sel >= len(pk.rows) {
		return peekLoc{}, false
	}

	r := pk.rows[pk.l.sel]
	if r.loc < 0 {
		return peekLoc{}, false
	}

	return pk.files[r.file].locs[r.loc], true
}

// shown is the location the left pane and the header show: the selected
// one, or the first of the file whose header is selected.
func (pk *peek) shown() (peekLoc, bool) {
	if loc, ok := pk.selected(); ok {
		return loc, true
	}

	if pk.l.sel < 0 || pk.l.sel >= len(pk.rows) {
		return peekLoc{}, false
	}

	if f := pk.files[pk.rows[pk.l.sel].file]; len(f.locs) > 0 {
		l := f.locs[0]
		l.a, l.b = 0, 0 // a header selects no match, so highlight nothing

		return l, true
	}

	return peekLoc{}, false
}

// peekSourceW is the narrowest panel that shows the source beside the list.
const peekSourceW = 100

// edge is the rows a rule takes above the header and below the list:
// inline, VS Code's peekView.border parts the References from the code
// around them, a line along the bottom of the row over them and the top of
// the one under them.
func (pk *peek) edge() int { return b2i(pk.inline) }

// bodyH is the rows the list has.
func (pk *peek) bodyH() int { return max(pk.h-1-2*pk.edge(), 1) }

func (pk *peek) view(m *Model, w, h int) []string {
	pk.w, pk.h = w, h
	if h < 2+2*pk.edge() {
		return make([]string, max(h, 0))
	}

	name, dir := "", ""
	if loc, ok := pk.shown(); ok {
		name, dir = filepath.Base(loc.loc.Path), relDir(m.ws, loc.loc.Path)
	}

	if dir != "" {
		dir = "  " + dir
	}

	head := row(w, pal.sectionBg, []seg{
		sg(" "+name, bold), sg(dir, dim),
		sg(fmt.Sprintf("  — %s (%d) ", pk.title, pk.count()), dim),
	}, sg(" "+icClose.s()+" ", dim))
	body := pk.bodyH()
	lw := pk.sourceW()
	rw := max(w-lw-b2i(lw > 0), 10)
	left := pk.source(lw, body)
	pk.l.clamp(len(pk.rows), body)

	hover := pk.hov
	if x, y, ok := m.panelHover(); ok && x >= w-rw && !pk.inline {
		hover = pk.l.at(y-1, len(pk.rows))
	}

	rule := func(glyph string) string { return fg(pal.accent).Render(strings.Repeat(glyph, w)) }

	level := func(i int) int { return ifElse(pk.rows[i].loc >= 0, 1, 0) } // a hit under its file
	ag := activeGuide(len(pk.rows), pk.l.sel, level)
	right := pk.l.render(rw, body, len(pk.rows), func(i, rww int) string {
		return pk.renderRow(m, i, rww, i == hover, appendGuides(nil, level(i), ag.level(i)))
	})

	var out []string
	if pk.edge() > 0 {
		out = append(out, rule("▁"))
	}

	out = append(out, head)

	for i := range body {
		if lw == 0 { // too narrow for the source: the list alone
			out = append(out, fit(right[i], rw))
			continue
		}

		out = append(out, fit(left[i], lw)+dim.Render("│")+fit(right[i], rw))
	}

	if pk.edge() > 0 {
		out = append(out, rule("▔"))
	}

	return out
}

// sourceW is the width of the source beside the list: inline the larger
// part, as VS Code's peek has it; none for the panel's problems, whose
// messages VS Code's Problems give the whole width; none too narrow.
func (pk *peek) sourceW() int {
	if pk.inline {
		return ifElse(pk.w < peekSourceW*3/5, 0, pk.w*3/5)
	}

	if pk.w < peekSourceW || len(pk.files) > 0 && len(pk.files[0].locs) > 0 && pk.files[0].locs[0].msg != "" {
		return 0
	}

	return pk.w * 2 / 5
}

// source is the selected location's file around it, its match highlighted. It
// is read and colored here, on the render path, so only as much of it as a
// file's preview shows, half of that before the match: in a longer file a
// comment or string opened further up is not known to be one.
func (pk *peek) source(w, h int) []string {
	out := make([]string, h)

	loc, ok := pk.shown()
	if !ok {
		return out
	}

	path, line := loc.loc.Path, loc.loc.Line
	from := func() int { return max(min(line-maxPreviewLines/2, pk.srcLen-maxPreviewLines), 0) }

	if pk.srcOf != path || pk.srcFrom != from() {
		b := fileLines(path)
		pk.srcOf, pk.srcLen = path, len(b)
		pk.srcFrom = from()
		b = b[pk.srcFrom:min(pk.srcFrom+maxPreviewLines, len(b))]
		pk.src, _, _, _ = render(pvFile, path, strings.Join(b, "\n")+"\n", lookDark)
	}

	numW := len(strconv.Itoa(pk.srcLen))

	top := max(min(line-h/3, pk.srcLen-h), 0)
	for i := range h {
		n := top + i
		if n-pk.srcFrom >= len(pk.src) {
			break
		}

		src := pk.src[n-pk.srcFrom]

		tw := max(w-numPad-numW-1, 1)

		text := ansi.Cut(src, 0, tw)
		if n == line {
			text = highlight(src, loc.a+loc.trim, loc.b+loc.trim, tw)
		}

		out[i] = blank(numPad) + dim.Render(fmt.Sprintf("%*d ", numW, n+1)) + text
	}

	return out
}

// highlight paints runes [a, b) of a styled line with the match colour.
func highlight(styled string, a, b, w int) string {
	plain := []rune(ansi.Strip(styled))

	a, b = max(min(a, len(plain)), 0), max(min(b, len(plain)), 0)
	if a >= b {
		return ansi.Cut(styled, 0, w)
	}

	hl := matchStyle(style{})

	return ansi.Cut(styled, 0, a) + "\x1b[m" + hl.Render(string(plain[a:b])) + ansi.Cut(styled, b, w)
}

// peekCtx is the text a reference row keeps before its match when the
// line's start is cut.
const peekCtx = 8

// renderRow draws row i, a hit behind its indent guides; hovered lights it.
func (pk *peek) renderRow(m *Model, i, w int, hovered bool, guides []seg) string {
	r := pk.rows[i]
	f := pk.files[r.file]
	bg, base := m.rowColors(viewFiles, i == pk.l.sel, hovered)

	if r.loc < 0 {
		name := filepath.Base(f.path)

		return row(w, bg, []seg{
			sg(" "+chevron(!pk.closed[f.path]), dim), iconSeg(name, false, false), sg(name, base),
			sg(" "+relDir(m.ws, f.path), dim),
		}, badge(strconv.Itoa(len(f.locs))), sg(" ", plain))
	}

	lead := append(append([]seg{sg(" ", plain)}, guides...), sg(" ", plain))

	l := f.locs[r.loc]
	if l.msg != "" { // a problem: its severity and message, VS Code's Problems row
		g, st := sevMark(l.sev)

		return row(w, bg, append(lead, sg(g+" ", st), sg(l.msg, base)),
			sg(fmt.Sprintf(" %d:%d ", l.loc.Line+1, l.loc.Col+1), dim))
	}

	text := []rune(l.text)
	a, b := max(min(l.a, len(text)), 0), max(min(l.b, len(text)), 0)
	num := fmt.Sprintf(" %d ", l.loc.Line+1)

	// A line too long for the row loses its start, as in VS Code, so the
	// match and a little context before it show.
	if d := min(a-peekCtx, len(text)-(w-4-len(num))+1); d > 1 {
		text, a, b = append([]rune("…"), text[d:]...), a-d+1, b-d+1
	}

	segs := lead
	if a < b {
		segs = append(segs, sg(string(text[:a]), base),
			sgOwn(string(text[a:b]), matchStyle(base)), sg(string(text[b:]), base))
	} else {
		segs = append(segs, sg(string(text), base))
	}

	return row(w, bg, segs, sg(num, dim))
}

// rel is path inside the workspace, or the path itself when outside it.
func rel(ws, path string) string {
	if r, err := filepath.Rel(ws, path); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}

	return path
}

// relDir is the folder of path inside the workspace, "" at its root.
func relDir(ws, path string) string {
	if d := filepath.Dir(rel(ws, path)); d != "." {
		return d
	}

	return ""
}

// open jumps to the selected location; a file header folds instead.
func (pk *peek) open(m *Model) tea.Cmd {
	if pk.l.sel < 0 || pk.l.sel >= len(pk.rows) {
		return nil
	}

	r := pk.rows[pk.l.sel]
	if r.loc < 0 {
		path := pk.files[r.file].path
		pk.closed[path] = !pk.closed[path]
		pk.build()

		return nil
	}

	return m.openLocation(pk.files[r.file].locs[r.loc].loc)
}

func (pk *peek) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	h, n := pk.bodyH(), len(pk.rows)

	if d, ok := navDelta(k.String(), n, h); ok {
		pk.l.move(d, n, h)
		return nil
	}

	switch k.String() {
	case "b":
		pk.l.move(-h, n, h)
	case "f":
		pk.l.move(h, n, h)
	case "left", "h":
		if r := pk.rows[max(pk.l.sel, 0)]; r.loc < 0 {
			pk.closed[pk.files[r.file].path] = true
			pk.build()
		} else {
			pk.l.sel = slices.IndexFunc(pk.rows, func(x peekRow) bool { return x.file == r.file && x.loc < 0 })
		}

	case "right", "l":
		if r := pk.rows[max(pk.l.sel, 0)]; r.loc < 0 {
			pk.closed[pk.files[r.file].path] = false
			pk.build()
		}

	case "enter":
		cmd := pk.open(m)
		if _, ok := pk.selected(); ok { // ⏎ takes you there, o keeps the keyboard in the list
			m.focus = onMain
			pk.close(m)
		}

		return cmd

	case "o", "space":
		return pk.open(m)
	case "esc", "q", "tab":
		m.focus = onMain
		pk.close(m)
	}

	return nil
}

// close shuts the References inline; the panel's list stays.
func (pk *peek) close(m *Model) {
	if pk.inline {
		m.refs = nil
	}
}

func (pk *peek) mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd {
	mo := msg.Mouse()
	y -= pk.edge() // the rule over the header

	h := pk.bodyH()
	if _, wheel := msg.(tea.MouseWheelMsg); wheel {
		pk.l.wheel(wheelDelta(mo), len(pk.rows), h)
		return nil
	}

	if _, click := msg.(tea.MouseClickMsg); !click || mo.Button != tea.MouseLeft {
		if pk.hov = -1; x > pk.sourceW() { // inline, the hit under the mouse lights
			pk.hov = pk.l.at(y-1, len(pk.rows))
		}

		return nil
	}

	if y < 0 || y > h { // a rule
		return nil
	}

	if y == 0 { // the header: only ✕ does anything, which clears the list
		if x >= pk.w-3 {
			if m.probs == pk {
				m.probs = nil
			} else {
				m.refs = nil
			}
		}

		return nil
	}

	if lw := pk.sourceW(); lw > 0 && x <= lw { // the source preview is not clickable
		return nil
	}

	i := pk.l.at(y-1, len(pk.rows))
	if i < 0 {
		return nil
	}

	double := m.clicks.double(mo.X, mo.Y) && i == pk.l.sel

	pk.l.sel = i
	if double {
		return pk.open(m)
	}

	return nil
}
