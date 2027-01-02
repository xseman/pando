package ui

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/proto"
)

// termFind is VS Code's terminal find widget over a session or the Terminal
// panel's shell: the query and its toggles, the matches in everything the
// emulator holds (scrollback, then the screen) and the one selected.
//
// Lines are numbered as lineAt numbers them: session.read's line i is line
// readBase()+i, taken from the screen when the text arrives.
// ponytail: output between the two calls, or an app redrawing above its
// prompt, shifts a match until the next search.
type termFind struct {
	filter
	caseSens, word, regex bool
	id                    string   // the session the matches were collected in
	lines                 []string // its plain text, as session.read gives it
	base                  int      // the number of its first line
	opts                  searchOpts
	re                    *regexp.Regexp // opts compiled, nil for a pattern that does not
	hits                  []termHit      // ordered by line, then by cell
	hit                   int
	seq                   int  // the newest search asked for; older answers are dropped
	busy                  bool // a search is on its way; a screen update waits for it
}

// termHit is one match: a line of the text and its cells [from, to).
type termHit struct{ line, from, to int }

// termTextMsg is session.read's answer to search seq of the terminal t.
type termTextMsg struct {
	t     *term
	id    string
	seq   int
	lines []string
	move  int // 0 keeps the selection in place; -1, +1 step from it; 2 is a new query
	err   error
}

// focusedTerm is the terminal with the keyboard and the session it shows:
// the Terminal panel's shell, or the session in the editor area. nil when
// the keyboard is elsewhere.
func (m *Model) focusedTerm() (*term, string) {
	switch {
	case m.termFocused():
		return &m.tv.term, m.tv.id
	case m.focus == onMain && m.showsSession():
		return &m.term, m.sess
	}

	return nil, ""
}

// openFind is ⌃f in a terminal: the widget with the keyboard, prefilled with
// a one-line selection, searching at once when there is a query.
func (t *term) openFind(m *Model, id string) tea.Cmd {
	if t.find.input.Placeholder == "" {
		t.find.filter = newFind()
	}

	if s := t.selText(); t.hasSel && s != "" && !strings.Contains(s, "\n") {
		t.find.input.SetValue(s)
	}

	t.find.on, t.find.editing = true, true
	t.find.input.CursorEnd()

	return tea.Batch(t.find.input.Focus(), t.search(m, id, 2))
}

// closeFind hides the widget and its highlights, as VS Code's terminal does,
// and gives the keyboard back to the shell.
func (t *term) closeFind() {
	t.find.on, t.find.editing = false, false
	t.find.input.Blur()
	t.find.hits = nil
}

// search collects the query's matches again. An app that scrolls itself has
// its screen searched as it is; otherwise the text comes from session.read
// and the matches land in onTermText.
func (t *term) search(m *Model, id string, move int) tea.Cmd {
	t.find.seq++
	seq := t.find.seq

	if t.find.input.Value() == "" || id == "" {
		t.find.hits, t.find.lines, t.find.id = nil, nil, id
		return nil
	}

	if t.ownScroll() { // the screen is all there is to search: what pando kept above is no history
		lines := make([]string, len(t.scr.Lines))
		for i, l := range t.scr.Lines {
			lines[i] = ansi.Strip(l)
		}

		return m.onTermText(termTextMsg{t: t, id: id, seq: seq, lines: lines, move: move})
	}

	t.find.busy = true

	return func() tea.Msg {
		if move == 0 { // nobody asked: what is printed meanwhile is in the text too
			time.Sleep(refindPause)
		}

		var text string

		err := proto.Call("session.read", proto.ReadParams{ID: id, Scrollback: true}, &text)

		return termTextMsg{t: t, id: id, seq: seq, lines: strings.Split(text, "\n"), move: move, err: err}
	}
}

// onTermText collects the matches in a search's text and selects one: the
// same match again, the next or the previous one, or for a new query the
// last one at or above where the selection was, VS Code's incremental
// find-previous from the bottom.
func (m *Model) onTermText(msg termTextMsg) tea.Cmd {
	f := &msg.t.find
	if msg.seq != f.seq {
		return nil
	}

	f.busy = false
	if !f.on {
		return nil
	}

	if msg.id != msg.t.id { // the view went to another session meanwhile: search that one
		return msg.t.refind(m)
	}

	if msg.err != nil {
		return nil
	}

	base := msg.t.readBase()

	prev, had := termHit{line: base + len(msg.lines)}, false
	if f.hit < len(f.hits) && f.id == msg.id {
		prev, had = f.hits[f.hit], true
	}

	f.collect(msg.id, base, msg.lines)

	f.hit = 0
	if len(f.hits) == 0 {
		return nil
	}

	order := func(a, b termHit) int { return cmp.Or(a.line-b.line, a.from-b.from) }
	i, on := slices.BinarySearchFunc(f.hits, prev, order) // the first hit not before prev

	f.hit = len(f.hits) - 1 // nothing selected before: the newest match

	if had {
		switch msg.move {
		case 1: // the first after prev, wrapping to the oldest
			f.hit = (i + b2i(on)) % len(f.hits)

		case -1: // the last before prev, wrapping to the newest
			if i > 0 {
				f.hit = i - 1
			}

		default: // prev itself, or the last before it
			if on || i > 0 {
				f.hit = i - b2i(!on)
			}
		}
	}

	if msg.move == 0 { // the output moved on: stay, without scrolling to it
		return nil
	}

	return msg.t.reveal(m)
}

// collect finds the matches in session id's text, whose first line has
// number base. A line the text had under the same number at the last search
// keeps its matches: output adds a few lines to thousands, and a pattern
// costs far more to look for than a line to compare.
func (f *termFind) collect(id string, base int, lines []string) {
	was, wasBase, old := f.hits, f.base, f.lines

	opts := searchOpts{query: f.input.Value(), caseSens: f.caseSens, word: f.word, regex: f.regex}
	if opts != f.opts || id != f.id || f.hits == nil {
		old = nil
	}

	if opts != f.opts {
		f.opts, f.re = opts, matcher(opts)
	}

	f.id, f.base, f.lines, f.hits = id, base, lines, nil
	if f.re == nil {
		return
	}

	f.hits = make([]termHit, 0, len(was)+8)
	plain := !opts.regex && !opts.word && !opts.caseSens && asciiCells(opts.query) // the regexp folds case a rune at a time, 50 times slower

	for i, line := range lines {
		n := base + i

		for len(was) > 0 && was[0].line < n {
			was = was[1:]
		}

		if k := n - wasBase; k >= 0 && k < len(old) && old[k] == line {
			for len(was) > 0 && was[0].line == n {
				f.hits, was = append(f.hits, was[0]), was[1:]
			}

			continue
		}

		if plain && asciiCells(line) {
			for at := indexFold(line, opts.query, 0); at >= 0; at = indexFold(line, opts.query, at+len(opts.query)) {
				f.hits = append(f.hits, termHit{n, at, at + len(opts.query)})
			}

			continue
		}

		for _, r := range f.re.FindAllStringIndex(line, -1) {
			if r[1] > r[0] {
				a := strWidth(line[:r[0]])
				f.hits = append(f.hits, termHit{n, a, a + strWidth(line[r[0]:r[1]])})
			}
		}
	}
}

// asciiCells reports s all printable ASCII, a cell a byte.
func asciiCells(s string) bool {
	_, cells := plainRun(s)

	return cells == len(s)
}

// indexFold is where q starts in s at or after from, letters of either case
// alike, -1 for nowhere; both are ASCII.
func indexFold(s, q string, from int) int {
	for i := from; i+len(q) <= len(s); i++ {
		if s[i]|0x20 == q[0]|0x20 && strings.EqualFold(s[i:i+len(q)], q) {
			return i
		}
	}

	return -1
}

// findGo steps to the next (d > 0) or the previous match, searching the text
// as it is now so a match printed since is not missed.
func (t *term) findGo(m *Model, id string, d int) tea.Cmd {
	if t.find.input.Value() == "" {
		return nil
	}

	return t.search(m, id, max(min(d, 1), -1))
}

// reveal scrolls the selected match into view, to the middle of the screen
// when it is outside it, as xterm's search addon does.
func (t *term) reveal(m *Model) tea.Cmd {
	f := &t.find
	if t.ownScroll() || f.hit >= len(f.hits) {
		return nil
	}

	rows, line, top := len(t.scr.Lines), f.hits[f.hit].line, t.lineAt(0)
	if line >= top && line < top+rows {
		return nil
	}

	t.scroll = max(min(t.pushed()-(line-rows/2), t.scr.Scrollback), 0)

	return m.fetchScreen()
}

// findSpans are the matches on screen row y, the selected one stronger.
func (t *term) findSpans(y int) []cellSpan {
	f := &t.find
	if !f.on || f.id != t.id || len(f.hits) == 0 {
		return nil
	}

	line := t.lineAt(y)

	var spans []cellSpan

	i, _ := slices.BinarySearchFunc(f.hits, line, func(h termHit, line int) int { return h.line - line })
	for ; i < len(f.hits) && f.hits[i].line == line; i++ {
		bg := pal.findMatchBg
		if i == f.hit {
			bg = pal.findHitBg
		}

		spans = append(spans, cellSpan{f.hits[i].from, f.hits[i].to, bg})
	}

	return spans
}

func (t *term) findStatus() string {
	switch {
	case t.find.input.Value() == "":
		return ""
	case len(t.find.hits) == 0:
		return "No results"
	}

	return fmt.Sprintf("%d of %d", t.find.hit+1, len(t.find.hits))
}

// findRect is the widget in a terminal body w cells wide (its scrollbar
// included) and h rows high: first column and width, floating at the top
// right as the editor's does.
func (t *term) findRect(w, h int) (x0, bw int, ok bool) {
	tw := w - 1 // the scrollbar
	bw = min(findW, tw-2)

	return tw - bw - 1, bw, t.find.on && bw >= findMinW && h >= 3
}

// findActs are the widget's buttons, as the editor's: the three toggles,
// then ↑ previous, ↓ next and close.
func (t *term) findActs(id string, bw int) (field int, acts []rowAction) {
	toggle := func(key string) func(m *Model) tea.Cmd {
		return func(m *Model) tea.Cmd { return t.toggleFind(m, id, key) }
	}

	acts = []rowAction{
		{g: icCase, tip: "Match case  alt+c", run: toggle("alt+c")},
		{g: icWord, tip: "Match whole word  alt+w", run: toggle("alt+w")},
		{g: icRegex, tip: "Use regular expression  alt+r", run: toggle("alt+r")},
		{g: icUp, tip: "Previous match  ⏎", run: func(m *Model) tea.Cmd { return t.findGo(m, id, -1) }},
		{g: icDown, tip: "Next match  ⇧⏎", run: func(m *Model) tea.Cmd { return t.findGo(m, id, 1) }},
		{g: icClose, tip: "Close  esc", run: func(*Model) tea.Cmd { t.closeFind(); return nil }},
	}

	return findLayout(acts, bw), acts
}

// findBox draws the widget for a body w wide and h high; x0 is its column
// in the body.
func (t *term) findBox(id string, w, h int) (box []string, x0 int, ok bool) {
	x0, bw, ok := t.findRect(w, h)
	if !ok {
		return nil, 0, false
	}

	field, acts := t.findActs(id, bw)
	edge := findEdge(t.find.editing)
	rule := strings.Repeat("─", bw-2)

	return []string{edge.Render("╭" + rule + "╮"), findRow(field, acts, findLook{
		input: &t.find.input, editing: t.find.editing, lead: "  ",
		on: [3]bool{t.find.caseSens, t.find.word, t.find.regex}, status: t.findStatus(),
		miss: len(t.find.hits) == 0 && t.find.input.Value() != "",
	}), edge.Render("╰" + rule + "╯")}, x0, true
}

// termFindBoxes are the widgets of the terminals on screen, placed on the
// screen: the session's in the editor area, and the Terminal panel's, under
// the editor or in its column.
func (m *Model) termFindBoxes() (boxes [][]string, xs, ys []int) {
	add := func(t *term, id string, x, y, w, h int) {
		if box, x0, ok := t.findBox(id, w, h); ok {
			boxes, xs, ys = append(boxes, box), append(xs, x+x0), append(ys, y)
			_, bw, _ := t.findRect(w, h)
			_, acts := t.findActs(id, bw)
			m.noteTip(acts, x+x0, y+1)
		}
	}

	if m.showsSession() {
		add(&m.term, m.sess, m.mainX(), m.mainY(), m.mainW(), m.mainH())
	}

	if !m.termOpen() || m.ptab != ptTerm {
		return boxes, xs, ys
	}

	in := m.panelInner()
	add(&m.tv.term, m.tv.id, in.x, in.y, in.w, in.h)

	return boxes, xs, ys
}

// findMouse handles a click on the widget at body cell (x, y) of a terminal
// w cells wide; ok is false outside it. A click elsewhere on the terminal
// leaves the widget open and gives the keyboard back to the shell.
func (t *term) findMouse(m *Model, id string, msg tea.MouseMsg, x, y, w int) (tea.Cmd, bool) {
	x0, bw, ok := t.findRect(w, len(t.scr.Lines))
	if !ok {
		return nil, false
	}

	_, click := msg.(tea.MouseClickMsg)
	if y < 0 || y >= 3 || x < x0 || x >= x0+bw {
		if click {
			t.find.editing = false
			t.find.input.Blur()
		}

		return nil, false
	}

	if !click || msg.Mouse().Button != tea.MouseLeft {
		return nil, true
	}

	if _, acts := t.findActs(id, bw); y == 1 {
		if a, ok := hit(acts, x-x0); ok {
			return a.run(m), true
		}
	}

	t.find.editing = true
	cmd := t.find.input.Focus()
	m.clickBox(&t.find.input, x-x0-findBoxText)

	return cmd, true
}

// toggleFind flips match case, whole word or regular expression and searches again.
func (t *term) toggleFind(m *Model, id, key string) tea.Cmd {
	switch key {
	case "alt+c":
		t.find.caseSens = !t.find.caseSens
	case "alt+w":
		t.find.word = !t.find.word
	case "alt+r":
		t.find.regex = !t.find.regex
	}

	return t.search(m, id, 2)
}

// findKey is a key while the widget's query has the keyboard. ⏎ goes to the
// previous match, up the scrollback toward older output, and ⇧⏎ to the
// next, as VS Code's terminal find does; the arrows follow the buttons.
func (t *term) findKey(m *Model, id string, k tea.KeyPressMsg) tea.Cmd {
	switch s := k.String(); s {
	case "esc", "ctrl+f":
		t.closeFind()
		return nil

	case "enter", "shift+f3", "up":
		return t.findGo(m, id, -1)
	case "shift+enter", "f3", "down", "ctrl+n":
		return t.findGo(m, id, 1)
	case "alt+c", "alt+w", "alt+r":
		return t.toggleFind(m, id, s)
	}

	before := t.find.input.Value()

	cmd := t.find.input.Update(k)
	if t.find.input.Value() != before {
		return tea.Batch(cmd, t.search(m, id, 2))
	}

	return cmd
}

// refindPause is how long a search of refind waits before it reads: a full
// scrollback takes the daemon 10 ms, on running output again and again.
const refindPause = 250 * time.Millisecond

// refind searches again after the screen changed under an open widget,
// staying on the selected match; one search at a time, so a streaming agent
// does not queue a read per frame.
func (t *term) refind(m *Model) tea.Cmd {
	if !t.find.on || t.find.busy || t.find.input.Value() == "" {
		return nil
	}

	move := 0
	if t.find.id != t.id { // another session in the same view
		move = 2
		t.find.hits = nil
	}

	return t.search(m, t.id, move)
}
