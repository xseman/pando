package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/proto"
)

// statusItem is a piece of the status bar, a blank at either end of it.
type statusItem struct {
	segs []seg
	tip  string
	run  func(m *Model) tea.Cmd // what a click on it does, nil for nothing
	w    int                    // the cells it takes, statusLine's to measure
}

// statusLine is the bottom row, w cells wide, and the cells a click acts on:
// the project and its branch, then under the main area what just happened or
// the keys of the panel with the keyboard, and at the right end what needs a
// look elsewhere. Where they do not all fit the plan's limits go first, then
// the cursor's position, then the last keys.
func (m *Model) statusLine(w int) (string, []rowAction) {
	left, right := m.statusLeft(), m.statusRight()
	for _, its := range [][]statusItem{left, right} {
		for i := range its {
			its[i].w = segsWidth(its[i].segs)
		}
	}

	at := 0
	for i := range left {
		at += left[i].w
	}

	if _, c := m.layout(); c.x > 0 {
		at = max(at, c.x)
	}

	room := func() int {
		n := w - at - 2 // a blank before the middle and one after
		for i := range right {
			n -= right[i].w + 1
		}

		return n
	}

	note, noteRun := m.statusNote()

	d, hints, need := &m.status, "", segsWidth(note)
	if d.look != lookGen { // all it keeps is styled
		*d = statusDrawn{look: lookGen}
	}

	if note == nil {
		hints = m.hints()
		if d.first.hints != hints || d.first.w != w {
			d.first = hintsDrawn{hints: hints, w: w, segs: keySegs(firstHints(hints, 2), w)}
			d.need = segsWidth(d.first.segs)
		}

		need = d.need
	}

	for _, tip := range []string{usageTip, posTip} {
		if i := slices.IndexFunc(right, func(it statusItem) bool { return it.tip == tip }); i >= 0 && room() < need {
			right = slices.Delete(right, i, i+1)
		}
	}

	mid := statusItem{segs: note, run: noteRun, tip: ifElse(noteRun != nil, "Show last error", "")}
	if room := room(); note != nil {
		mid.segs = cutSegs(note, room)
	} else {
		if d.keys.hints != hints || d.keys.w != room {
			d.keys = hintsDrawn{hints: hints, w: room, segs: cutSegs(keySegs(hints, room), room)}
		}

		mid.segs = d.keys.segs
	}

	mid.w = segsWidth(mid.segs)

	var (
		segs  = m.segBuf[:0]
		zones []rowAction
		x     int
	)

	put := func(at int, it statusItem) {
		segs = append(segs, sg(blank(at-x), plain))
		x = at

		over := it.tip != "" && m.mouseY == m.h-1 && m.mouseX >= x && m.mouseX < x+it.w
		if over {
			m.tip = it.tip
		}

		if it.run != nil {
			zones = append(zones, rowAction{x: x, w: it.w, run: it.run})
		}

		for _, s := range it.segs {
			if over && it.run != nil { // lit as a button under the mouse
				s = sgOwn(s.s, s.st.Background(pal.keycapBg))
			}

			segs = append(segs, s)
		}

		x += it.w
	}

	for _, it := range left {
		put(x, it)
	}

	put(at+1, mid)

	end := w
	for i := range right {
		end -= right[i].w + 1
	}

	for _, it := range right {
		put(max(end, x), it)
		end = x + 1
	}

	m.segBuf = segs

	if d.w != w || !slices.Equal(d.segs, segs) {
		d.w, d.segs, d.row = w, append(d.segs[:0], segs...), m.safe(row(w, 0, segs))
	}

	return d.row, zones
}

// statusDrawn is the status bar as it was drawn last, w cells wide, and the
// line over it.
type statusDrawn struct {
	look        int
	w           int
	segs        []seg
	row         string
	first, keys hintsDrawn // the first two hints, need cells wide, and the ones shown
	need        int
	line        string
	lineOf      []byte // the ends in the line's cells
}

// hintsDrawn are the segs that hints have in w cells.
type hintsDrawn struct {
	hints string
	w     int
	segs  []seg
}

// bottomLine is the line under the panels, over the status bar.
func (m *Model) bottomLine() string {
	d, g := &m.status, &m.wires
	if of := g.cells[max(g.w*(g.h-1), 0):]; d.line == "" || !slices.Equal(d.lineOf, of) {
		d.line, d.lineOf = fg(pal.panelBorder).Render(g.text(0, m.w, g.h-1)), append(d.lineOf[:0], of...)
	}

	return d.line
}

// statusLeft is where the work is: the instance when it is a named one, the
// project, and its branch with what sync would move. A narrow screen leaves
// the room to the rest.
func (m *Model) statusLeft() []statusItem {
	var out []statusItem

	if n := m.st.Instance; n != "" { // as VS Code's remote indicator; its tip says how to open it again
		st := plain.Foreground(pal.badgeFg).Background(pal.badgeBg)
		out = append(out, statusItem{segs: []seg{sgOwn(" "+n+" ", st)}, tip: "Instance  pando --instance " + n})
	}

	if m.narrow() || m.ws == "" {
		return out
	}

	out = append(out, statusItem{segs: []seg{sg(" "+m.projectName()+" ", bold)}, tip: "Open project…", run: (*Model).projectPicker})

	root := m.scm.root()
	if root == "" || !m.viewOn(viewGit) {
		return out
	}

	st := m.scm.status[root]
	branch := headLabel(st)

	out = append(out, statusItem{
		segs: []seg{sg(" "+icBranch.s()+" "+truncate(branch, 32, "…")+" ", dim)},
		tip:  "Checkout branch/tag…  " + branch,
		run:  func(m *Model) tea.Cmd { return m.scm.branchPicker(m) },
	})

	if n := moves(st); n != "" {
		out = append(out, statusItem{segs: []seg{sg(n+" ", dim)}, tip: "Synchronize changes  S in Changes", run: func(m *Model) tea.Cmd { return m.scm.sync(m) }})
	}

	return out
}

// noted reports the message that came last still over the keys at t.
func (m *Model) noted(t time.Time) bool { return m.msg != "" && t.Sub(m.msgAt) < 5*time.Second }

// statusNote is what stands over the keys for a while: the message that just
// came, an error's opening the whole of it, a commit or a push still running,
// the problem under the cursor; nil for none.
func (m *Model) statusNote() ([]seg, func(m *Model) tea.Cmd) {
	if m.noted(time.Now()) {
		if m.msgErr {
			return []seg{sg(m.msg, fg(pal.errc))}, (*Model).showFailure
		}

		return []seg{sg(m.msg, fg(pal.ok))}, nil
	}

	if m.scm.slow() {
		return []seg{sg(m.scm.busy+"…", dim)}, nil
	}

	if m.focus == onMain && m.showsPreview() {
		if pr := m.pv.probAtCursor(); pr != nil {
			g, st := sevMark(pr.sev)

			return []seg{sg(g+" ", st), sg(pr.msg, dim)}, nil
		}
	}

	return nil, nil
}

// cutSegs are ss cut to w cells, the cut marked.
func cutSegs(ss []seg, w int) []seg {
	for i, s := range ss {
		sw := strWidth(s.s)
		if sw > w {
			ss[i].s = truncate(s.s, max(w, 0), "…")
			return ss[:i+1]
		}

		w -= sw
	}

	return ss
}

// usageTip names the plan's limits in the status bar.
const usageTip = "Usage"

// posTip names the cursor's position there.
const posTip = "Go to line…  ^g"

// position is the cursor's line and column in the file or the diff with the
// keyboard, counted as Go to line counts them; "" where there is none: a
// commit's many files, a rendering, a page, the References inline.
func (m *Model) position() string {
	p := &m.pv
	if m.focus != onMain || !m.showsPreview() || p.kind == pvShow || p.page() || p.side(m) || m.peekH() > 0 || !p.hasCursor() {
		return ""
	}

	c := p.at()

	col := c.col
	if p.buf != nil { // charCol without its copy of the line: this is asked every frame
		line := p.buf.line(c.line)
		col = 0

		for at := 0; col < len(line) && at < c.col; col++ {
			at += 1 + (tabW-1)*b2i(line[col] == '\t')
		}
	}

	return strconv.Itoa(p.lineNo(c.line)) + ":" + strconv.Itoa(col+1)
}

// statusRight is where the cursor is and what needs a look elsewhere: a drop on
// its way to a host, no language server for the file, an update, the plan's
// limits, a profile with room, and the session waiting longest.
func (m *Model) statusRight() []statusItem {
	var out []statusItem

	if at := m.position(); at != "" {
		out = append(out, statusItem{segs: []seg{sg(" "+at+" ", plain)}, tip: posTip, run: func(m *Model) tea.Cmd { return m.gotoLineQuery(":") }})
	}

	if up := m.up; up != nil { // a click cancels it
		done := min(up.sent.Load(), up.total)
		bar := 10 * done / max(up.total, 1)
		text := fmt.Sprintf(" sending %s to %s %s%s %.1f / %.1f MB ✕ ", up.what, up.host, strings.Repeat("▰", int(bar)), strings.Repeat("▱", 10-int(bar)), float64(done)/(1<<20), float64(up.total)/(1<<20))
		out = append(out, statusItem{segs: []seg{sg(text, dim)}, tip: "Cancel", run: func(*Model) tea.Cmd {
			up.stop()

			return nil
		}})
	}

	if f, ok := m.diagFailed[m.pv.path]; ok && m.showsPreview() && m.pv.kind == pvFile { // no problems shown is not none
		out = append(out, statusItem{segs: []seg{sg(" ⚠ no diagnostics ", fg(pal.warn))}, tip: f.server + ": " + firstLine(f.err.Error()), run: func(m *Model) tea.Cmd {
			m.failed = &failure{f.server + " failed", "", f.err.Error()}
			return m.showFailure()
		}})
	}

	if chip, run := m.updateChip(); chip != nil {
		out = append(out, statusItem{segs: chip, tip: map[string]string{"available": "Install pando v" + m.upd.Latest, "ready": "Restart to update"}[m.upd.State], run: run})
	}

	if chip, agent := m.usageChip(); chip != nil {
		out = append(out, statusItem{segs: chip, tip: usageTip, run: func(m *Model) tea.Cmd { return m.toggleView(viewUsage) }})

		if to, ok := m.offerChip(agent); ok {
			out = append(out, statusItem{
				segs: []seg{sg(" use "+to.Name+" ", fg(pal.attention))},
				tip:  "Use " + agent + " " + to.Name + " for new sessions",
				run:  func(m *Model) tea.Cmd { return m.useProfile(to) },
			})
		}
	}

	if s, more := m.nextUp(); s != nil {
		glyph, c := sessionGlyph(*s)

		text := " " + glyph + truncate(fullName(*s), 24, "…") + " "
		if more > 0 {
			text += "+" + strconv.Itoa(more) + " "
		}

		st := plain.Foreground(ifElse(pal.light, hex("#ffffff"), hex("#0b0c0c"))).Background(c).Bold(true)
		out = append(out, statusItem{segs: []seg{sgOwn(text, st)}, tip: "Go to the next one waiting  alt+a", run: (*Model).nextAlarm})
	}

	return out
}

// nextUp is the session alt+a goes to and how many wait after it, nil when
// none does but the one on screen.
func (m *Model) nextUp() (s *proto.Session, more int) {
	q := m.alarms()
	i := slices.IndexFunc(q, func(s proto.Session) bool { return m.showsSession() && s.ID == m.sess })

	if more = len(q) - 1 - b2i(i >= 0); more < 0 {
		return nil, 0
	}

	return &q[(i+1)%len(q)], more
}

// hints are the keys worth knowing where the keyboard is, "key does" two
// blanks apart, the ones worth most first.
func (m *Model) hints() string {
	views := ifElse(m.viewOn(viewFiles), "alt+e files  ", "") + ifElse(m.viewOn(viewGit), "alt+g changes  ", "")

	switch {
	case m.focus == onSide:
		return m.viewHints(m.side)
	case m.focus == onPanel && m.ptab == ptProblems:
		return "⏎ open  o open and stay  ^⇧↑ maximize  esc back"
	case m.focus == onPanel:
		return "^` close the terminal  ^⇧` new shell  ^⇧↑ maximize  ^] next panel"
	case m.showsPreview():
		return m.pv.hints(m)
	case m.showsSession() && m.narrow(): // the sessions are not on screen
		return "alt+t sessions  " + views + "^p anything"
	case m.showsSession():
		return views + "alt+t sessions  alt+a next waiting  ^p anything"
	}

	return "n new session  ^p anything  ? shortcuts"
}

// viewHints are hints with the keyboard in view v.
func (m *Model) viewHints(v view) string {
	leave := ifElse(m.focus == onSide, "esc back", "esc close")
	back := ifElse(m.filters[v].on, "esc clear", leave)

	switch {
	case m.filters[v].editing:
		return "⏎ to the list  esc clear"
	case v == viewGit && m.scm.root() == "": // no repository
		return leave
	case v == viewGit && m.scm.input.Focused():
		return "⏎ commit  ⇧⏎ new line  ↑ last message  esc to the list"
	case v == viewSearch && m.sr.editing():
		return "⏎ search  ↓ results  alt+c case  alt+w word  alt+r regex  ^i files  " + leave
	case v == viewSearch:
		return "⏎ open  ↑ query  alt+c case  alt+w word  alt+r regex  " + back
	case v == viewGit && m.scm.count() == 0:
		return "S push and pull  H history  B branches  c message  " + back
	case v == viewGit:
		return m.scm.rowHints() + "  c message  C commit  H history  / filter  " + back
	case v == viewFiles:
		return "⏎ open  n new file  R rename  / filter  " + back
	case v == viewUsage:
		return "⏎ use for new sessions  alt+↑↓ move  r refresh  " + back
	case v == viewMachines:
		return "⏎ open  ←→ machine  n new session  a add machine  m more  " + back
	}

	return "⏎ open  n new session  w new worktree  a add project  / filter  " + back
}

// firstHints are the first n of hints.
func firstHints(hints string, n int) string {
	at := 0
	for range n {
		i := strings.Index(hints[at:], "  ")
		if i < 0 {
			return hints
		}

		at += i + 2
	}

	return hints[:at-2]
}

// boxKeys are the keys under a box a click presses, by their hints.
var boxKeys = map[string]tea.KeyPressMsg{
	"⏎":     {Code: tea.KeyEnter},
	"alt+⏎": {Code: tea.KeyEnter, Mod: tea.ModAlt},
	"⇥":     {Code: tea.KeyTab},
	"esc":   {Code: tea.KeyEscape},
	"y":     {Code: 'y', Text: "y"},
}

// hintKey is the key a click on cell x of a box's last row presses, w cells
// wide: one of boxKeys, whose hint is drawn there (hintRow).
func hintKey(hints string, w, x int) (tea.KeyPressMsg, bool) {
	segs, at := keySegs(hints, w-2), 1 // past the blank before them

	for i := 0; i+1 < len(segs); i += 3 { // a key, what it does, the blanks after
		end := at + strWidth(segs[i].s) + strWidth(segs[i+1].s)

		if x >= at && x < min(end, w) {
			k, ok := boxKeys[segs[i].s]
			return k, ok
		}

		at = end + 3
	}

	return tea.KeyPressMsg{}, false
}

// keySegs draws hints in w cells, three blanks apart, the keys darker; the ones
// that do not fit are left out whole (fitHints).
func keySegs(hints string, w int) []seg {
	hs := strings.Split(fitHints(strings.ReplaceAll(hints, "  ", "   "), w), "   ")

	segs := make([]seg, 0, 3*len(hs))

	for i, h := range hs {
		if i > 0 {
			segs = append(segs, sg("   ", dim))
		}

		key, does, _ := strings.Cut(h, " ")
		segs = append(segs, sg(key, plain), sg(" "+does, dim))
	}

	return segs
}
