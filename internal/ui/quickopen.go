package ui

import (
	"context"
	"fmt"
	"image/color"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// Quick open's tabs, as JetBrains' Search Everywhere has them: everything,
// then one kind each.
const (
	qoAll = iota
	qoFiles
	qoSessions
	qoText
	qoActions
)

var qoTabs = []string{"All", "Files", "Sessions", "Text", "Actions"}

// qoHints are each tab's keys, in the box's bottom edge.
var qoHints = []string{
	"⏎ open  ⇥ tab  alt+⏎ Search  : line  @ symbol  > command",
	"⏎ open  ⇥ tab  : line  @ symbol  > command",
	"⏎ go  ⇥ tab  @state  !agent",
	"⏎ open  ⇥ tab  alt+⏎ Search",
	"⏎ run  ⇥ tab",
}

// Quick open's views of a file, ^t: its path, its name before its folder,
// or its folders as a tree (in Files).
const (
	qvPath = iota
	qvName
	qvTree
)

var quickViews = []string{"path", "name", "tree"}

const (
	quickTextMin   = 2                      // the shortest query searched for in the files
	quickTextLimit = 200                    // the most matches a query finds; Search finds them all
	quickTextAll   = 5                      // the lines All shows
	quickTextWait  = 150 * time.Millisecond // the pause in typing a search waits for

	quickSessionsAll    = 3                      // the sessions All shows
	quickSessionsRecent = 3                      // the sessions opened last Sessions lists first, and All
	quickSessionsName   = 40                     // the widest a recent session's name goes before its worktree
	quickSessionsRoom   = 3 + 3*quickSessionsAll // their rows: a heading, a blank, a "+ N more", each with a project and a worktree over it

	quickChanged    = 5 // the changed files All lists while browsing
	quickActionsAll = 3 // the commands All shows under a query
	quickFilesAll   = 8 // the files All shows, the rest behind a row that goes to Files
)

// quickOpenState is one quick open's lists and its search through the
// files' text.
type quickOpenState struct {
	md         *modal
	ws         string
	files      []item // the recent ones first
	listed     bool   // the files were listed for this one, not only kept from the last
	recent     int
	grouped    string          // what the files' groups are set for: "all", "browse" or "query"
	changed    []item          // what git status lists, the recent files left out: All's while browsing
	waiting    []item          // the sessions waiting on you, All's while browsing
	opened     []item          // the sessions shown last, those waiting on you aside: All's while browsing
	actions    []item          // the Command Palette's, the one run last first
	allActions []item          // the same under All's heading
	asked      bool            // "@" went on to the symbols
	unfold     map[string]bool // the projects whose worktrees without a session Sessions lists
	unfolded   string          // the one unfolded last: its first such worktree is selected

	query           string // the one the text belongs to
	text            []searchFile
	truncated, busy bool
	err             error
	gen             int
	cancel          context.CancelFunc
}

type (
	quickFilesMsg struct { // the worktree's files, listed for a tab that shows them
		q *quickOpenState
		indexMsg
	}
	quickTickMsg struct { // a pause in typing ended
		q   *quickOpenState
		gen int
	}
	quickTextMsg struct { // a batch of the text search
		q *quickOpenState
		searchMsg
	}
)

// openQuick is ctrl+p, alt+t on the Sessions tab and ctrl+shift+p on the
// Actions: quick open at once, over the files listed last. A tab that shows
// files lists them anew (setTab).
func (m *Model) openQuick(tab int) tea.Cmd {
	msg := indexMsg{ws: m.ws}
	if m.index.ws == m.ws {
		msg.files = m.index.files
	}

	return m.quickOpen(msg, tab)
}

// quickOpen shows files, sessions and the lines of files in one picker, a
// tab for each kind and All for the lot. A "path:12:5" query opens that line
// and column.
func (m *Model) quickOpen(msg indexMsg, tab int) tea.Cmd {
	view := slices.Index(quickViews, m.st.Settings.QuickView)
	md := &modal{filter: true, x: -1, input: modalInput(), tabs: qoTabs, fileView: max(view, 0)}
	alarms := m.alarms()
	q := &quickOpenState{
		md:      md,
		ws:      msg.ws,
		waiting: m.sessionItems(alarms),
		opened:  m.recentSessions(time.Now(), alarms),
		actions: m.paletteItems(),
		unfold:  map[string]bool{},
	}

	q.allActions = slices.Clone(q.actions)
	for i := range q.allActions {
		q.allActions[i].group = "actions"
	}

	q.setFiles(m, msg.files)

	md.setTab, md.change, md.alt = q.setTab, q.change, q.toSearch
	md.cancel = func(*Model) { q.stop() } // esc: no rg left reading for nobody
	m.modal = md

	return q.setTab(m, tab) // an empty query searches nothing
}

// setFiles puts the worktree's files in. The last few opened come first,
// under their own heading while browsing; a query ranks all files as one
// list, where the stable sort lets them win a tie between equal matches.
func (q *quickOpenState) setFiles(m *Model, listed []string) {
	var recent []string

	for _, p := range m.files {
		if rel, err := filepath.Rel(q.ws, p); err == nil && slices.Contains(listed, rel) {
			recent = append(recent, rel)
		}
	}

	recent = recent[:min(len(recent), 5)]
	files := slices.Concat(recent, slices.DeleteFunc(slices.Clone(listed), func(f string) bool { return slices.Contains(recent, f) }))

	// Every file row runs the one func, which opens the row chosen: no
	// closure and no joined path for each of a worktree's files.
	openChosen := func(m *Model) tea.Cmd {
		p := filepath.Join(q.ws, q.md.disp[q.md.l.sel].file)
		m.ex.reveal(m, p)

		line, col := parseLineCol(lineSuffix(q.md.input.Value()))

		return m.openLine(p, line, col)
	}
	open := func(f string) item { return item{label: f, file: f, run: openChosen} }

	// All's commands, sessions and lines go after the files in the room
	// left: the files are not copied for each key.
	q.recent, q.grouped = len(recent), ""

	q.files = make([]item, len(files), len(files)+len(q.actions)+quickTextAll+2+quickSessionsRoom)
	for i, f := range files {
		q.files[i] = open(f)
	}

	q.changed = nil

	st := m.scm.status[q.ws]
	for _, e := range slices.Concat(st.Conflicts, st.Staged, st.Changes) {
		if len(q.changed) == quickChanged {
			break
		}

		if e.Letter == 'D' || slices.Contains(recent, e.Path) || slices.ContainsFunc(q.changed, func(it item) bool { return it.file == e.Path }) {
			continue // a deleted file has nothing to open
		}

		it := open(e.Path)
		it.hint = string(e.Letter)
		q.changed = append(q.changed, it)
	}
}

// onFiles puts a new listing under the query as typed, the selection kept on
// its row.
func (q *quickOpenState) onFiles(m *Model, files []string) {
	if m.modal != q.md { // closed meanwhile
		return
	}

	md := q.md
	sel, top := md.l.sel, md.l.top

	q.setFiles(m, files)
	q.fill(m)
	md.refilter()

	if sel >= 0 && sel < len(md.disp) && md.disp[sel].run != nil {
		md.l.sel, md.l.top = sel, top
	}
}

// setTab shows tab i for the query as typed.
func (q *quickOpenState) setTab(m *Model, i int) tea.Cmd {
	md := q.md
	md.tab, md.lineQuery, md.hints = i, i == qoAll || i == qoFiles, qoHints[i]
	md.views, md.treeable = i == qoAll || i == qoFiles || i == qoText, i == qoFiles
	md.tree = md.treeable && md.fileView == qvTree

	md.caps = nil
	if i == qoAll {
		md.caps = map[string]int{"files": quickFilesAll, "actions": quickActionsAll}
	}

	cmd := q.search()
	q.fill(m)
	md.refilter()

	if md.lineQuery && !q.listed {
		q.listed = true
		load := m.loadIndex()

		cmd = tea.Batch(cmd, func() tea.Msg {
			msg, _ := load().(indexMsg)

			return quickFilesMsg{q, msg}
		})
	}

	return cmd
}

// change follows the query. In All and Files "@" goes to a symbol in the
// open file and ":" to a line, as in VS Code; ">" to the commands.
func (q *quickOpenState) change(m *Model, v string) tea.Cmd {
	if rest, ok := strings.CutPrefix(v, ">"); ok && q.md.tab != qoSessions && q.md.tab != qoText {
		q.md.input.SetValue(strings.TrimLeft(rest, " "))
		q.md.input.CursorEnd()

		return q.setTab(m, qoActions)
	}

	if q.md.tab == qoAll || q.md.tab == qoFiles {
		if strings.HasPrefix(v, ":") && m.showsPreview() && m.pv.ready {
			m.modal = nil
			return m.gotoLineQuery(v)
		}

		if strings.HasPrefix(v, "@") {
			if q.asked {
				return nil
			}

			q.asked = true

			return m.gotoSymbol(v)
		}

		q.asked = false
	}

	cmd := q.search()
	q.fill(m)

	if cmd != nil { // the modal refilters only after a change that asks for nothing
		q.md.refilter()
	}

	return cmd
}

// search starts over when the tab shows text and the text found is another
// query's: after a pause in typing, from quickTextMin characters on.
func (q *quickOpenState) search() tea.Cmd {
	v := q.md.input.Value()
	if q.md.tab != qoAll && q.md.tab != qoText || v == q.query {
		return nil
	}

	q.stop()
	q.gen++
	q.query, q.text, q.truncated, q.err = v, nil, false, nil

	if q.busy = q.long(); !q.busy {
		return nil
	}

	gen := q.gen

	return tea.Tick(quickTextWait, func(time.Time) tea.Msg { return quickTickMsg{q, gen} })
}

// long reports whether the query is long enough to search the text for.
func (q *quickOpenState) long() bool {
	return utf8.RuneCountInString(strings.TrimSpace(q.query)) >= quickTextMin
}

// onTick runs the search the pause in typing waited for, as the Search view
// does but stopped at quickTextLimit.
func (q *quickOpenState) onTick(m *Model, gen int) tea.Cmd {
	if gen != q.gen || m.modal != q.md {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	q.cancel = cancel

	o := searchOpts{query: looseQuery(q.query), regex: true, hidden: m.st.Settings.Hidden, limit: quickTextLimit}

	return q.wait(searchAsync(ctx, q.ws, o, gen))
}

// looseQuery is q as a regexp in which any of fuzzySeps, or none, stands
// between two of its characters, as quick open's file names match:
// "superdental" finds super.dental, "super-dental" finds super_dental.
func looseQuery(q string) string {
	var b strings.Builder

	for _, r := range q {
		if r < utf8.RuneSelf && isFuzzySep(byte(r)) {
			continue
		}

		if b.Len() > 0 {
			b.WriteString(`[-_./ ]?`)
		}

		b.WriteString(regexp.QuoteMeta(string(r)))
	}

	if b.Len() == 0 { // separators alone: look for them as typed
		return regexp.QuoteMeta(q)
	}

	return b.String()
}

// wait is the search's next batch.
func (q *quickOpenState) wait(ch chan searchMsg) tea.Cmd {
	return func() tea.Msg { return quickTextMsg{q, <-ch} }
}

// onText shows a batch of the search, the selection kept on its row: the
// text comes last, after what is selected.
func (q *quickOpenState) onText(m *Model, msg searchMsg) tea.Cmd {
	switch {
	case msg.gen != q.gen:
		return nil
	case m.modal != q.md: // closed meanwhile
		q.stop()
		return nil
	}

	q.text, q.truncated, q.err = msg.files, msg.truncated, msg.err
	if !msg.partial {
		q.stop()
	}

	if md := q.md; md.tab == qoAll || md.tab == qoText {
		sel, top := md.l.sel, md.l.top

		q.fill(m)
		md.refilter()

		if sel >= 0 && sel < len(md.disp) && md.disp[sel].run != nil {
			md.l.sel, md.l.top = sel, top
		}
	}

	if msg.partial {
		return q.wait(msg.ch)
	}

	return nil
}

// stop ends a search that runs.
func (q *quickOpenState) stop() {
	if q.cancel != nil {
		q.cancel()
	}

	q.busy, q.cancel = false, nil
}

// fill lists the tab's items for the query.
func (q *quickOpenState) fill(m *Model) {
	md, browsing := q.md, q.md.input.Value() == ""
	md.note = ""

	if it, ok := pathItem(md.input.Value()); ok && (md.tab == qoAll || md.tab == qoFiles) {
		md.items = []item{it}
		return
	}

	switch md.tab {
	case qoAll:
		if browsing {
			md.items = q.browseAll()
			break
		}

		q.group("all")

		text := q.textItems(m, quickTextAll)
		md.items = q.files // the rest goes into the room it was made with
		md.items = append(md.items, q.actionsFor(md.input.Value())...)
		md.items = append(md.items, q.allSessions(m)...)
		md.items = append(md.items, text...)

	case qoFiles:
		q.group(ifElse(browsing, "browse", "query"))
		md.items = q.files

	case qoSessions:
		md.items = m.sessionTree(q, q.md.input.Value())

	case qoText:
		md.items = q.textItems(m, 0)
		if q.long() && (q.busy || len(q.text) > 0) {
			md.note = q.status()
		}

	case qoActions:
		md.items = q.actions
	}

	if md.items == nil { // a picker with no items is no picker: ctrl+p over it opens quick open
		md.items = []item{}
	}
}

// pathItem opens the file a query names by its full path or from ~, a
// :LINE:COL after it too, wherever it is: the worktree's files list none.
func pathItem(v string) (item, bool) {
	if !filepath.IsAbs(v) && !strings.HasPrefix(v, "~/") {
		return item{}, false
	}

	spec := expandHome(v)
	f := FileOf(spec)

	return item{label: v, file: f, run: func(m *Model) tea.Cmd { return m.openSpec(spec) }}, f != ""
}

// actionsFor are All's commands for query v: each of its words in the
// label, as the Sessions tree finds; scattered letters would match most.
func (q *quickOpenState) actionsFor(v string) []item {
	v, _, _ = strings.Cut(v, ":")
	words := strings.Fields(strings.ToLower(v))

	var out []item

	for _, it := range q.allActions {
		l := strings.ToLower(it.label)
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(l, w) }) {
			out = append(out, it)
		}
	}

	return out
}

// group files the files for how a tab lists them: "all" under All's one
// heading, "browse" in Files with the recent ones under their own, "query"
// in Files under none. They are set in place, once for each change.
func (q *quickOpenState) group(how string) {
	if q.grouped == how {
		return
	}

	q.grouped = how
	for i := range q.files {
		switch {
		case how == "all":
			q.files[i].group = "files"
		case how == "browse" && q.recent > 0:
			q.files[i].group = ifElse(i < q.recent, recentGroup, "files")
		default:
			q.files[i].group = ""
		}
	}
}

// browseAll is All with no query: the recent files, what git status lists,
// the sessions waiting on you, those shown last, and the first
// quickFilesAll of the other files with a row that goes to Files for the
// rest.
func (q *quickOpenState) browseAll() []item {
	rest := q.files[q.recent:]
	one := q.recent == 0 && len(q.changed) == 0 && len(q.waiting) == 0 && len(q.opened) == 0 // nothing to set apart: no headings

	var out []item

	add := func(items []item, group string) {
		for _, it := range items {
			it.group, it.always = ifElse(one, "", group), false // the Sessions tab's rows filed under All's headings
			out = append(out, it)
		}
	}

	add(q.files[:q.recent], recentGroup)
	add(q.changed, "changed")
	add(q.waiting, "waiting on you")
	add(q.opened, "recent sessions")
	add(rest[:min(len(rest), quickFilesAll)], "files")

	if len(rest) > quickFilesAll {
		add([]item{q.md.more("files", len(rest)-quickFilesAll)}, "files")
	}

	return out
}

// textItems are the lines found: in All (n > 0) the first n under a heading
// with a "+ N more" row, nothing when there is nothing to show; in Text all
// of them, or a row that says why there are none.
func (q *quickOpenState) textItems(m *Model, n int) []item {
	note := func(label, hint string) []item { return []item{{label: label, hint: hint, sep: true, always: true}} }

	if n > 0 {
		if !q.long() || !q.busy && len(q.text) == 0 && q.err == nil {
			return nil
		}

		rows := q.lines(m)
		out := append(note("text", q.status()), rows[:min(n, len(rows))]...)

		if len(rows) > n {
			more := q.md.more("text", len(rows)-n)
			if q.truncated { // more than the search counted
				more.label = fmt.Sprintf("+ %d+ more", len(rows)-n)
			}

			more.always = true
			out = append(out, more)
		}

		return out
	}

	switch {
	case !q.long():
		return note(fmt.Sprintf("type %d or more characters", quickTextMin), "")
	case q.err != nil:
		return note(q.err.Error(), "")
	case len(q.text) == 0 && q.busy:
		return note("searching…", "")
	case len(q.text) == 0:
		return note("no results for “"+q.query+"”", "alt+⏎ Search")
	}

	rows := q.byFile(m)
	if q.truncated {
		rows = append(rows, item{label: "all in Search", hint: "alt+⏎", always: true, run: q.toSearch})
	}

	return rows
}

// byFile are the lines found under their files, as the Search view lists
// them: a file's row counts its matches and opens the first, each line under
// it shows its number and text.
func (q *quickOpenState) byFile(m *Model) []item {
	_, _, w, _, _ := q.md.rect(m)

	digits := 1

	for _, f := range q.text {
		for _, ln := range f.lines {
			digits = max(digits, len(strconv.Itoa(ln.line)))
		}
	}

	n := len(q.text)
	for _, f := range q.text {
		n += len(f.lines)
	}

	out := make([]item, 0, n+1) // the rows, an "all in Search" after them

	for _, f := range q.text {
		if len(f.lines) == 0 {
			continue
		}

		out = append(out, item{label: f.path, file: f.path, hint: strconv.Itoa(f.count), always: true, run: q.openAt(f.path, f.lines[0])})

		for _, ln := range f.lines {
			num := fmt.Sprintf("  %*d  ", digits, ln.line)
			out = append(out, item{label: num + excerpt(ln, w-len(num)-4), always: true, run: q.openAt(f.path, ln), words: true, dimTo: uint8(len(num))}) //nolint:gosec // a line number's digits and four blanks
		}
	}

	return out
}

// openAt opens the file at path with ln's match selected.
func (q *quickOpenState) openAt(path string, ln searchLine) func(m *Model) tea.Cmd {
	p := filepath.Join(q.ws, path)

	return func(m *Model) tea.Cmd {
		m.ex.reveal(m, p)

		col, n := ln.span()

		return m.openFileAt(p, ln.line-1, col, n, false)
	}
}

// status counts the matches as the Search view does, "200+" where the
// search stopped.
func (q *quickOpenState) status() string {
	switch {
	case q.busy:
		return "searching…"
	case q.err != nil:
		return q.err.Error()
	case q.truncated:
		return fmt.Sprintf("%d+ in %s", quickTextLimit, plural(len(q.text), "file"))
	}

	n := 0
	for _, f := range q.text {
		n += f.count
	}

	return fmt.Sprintf("%d in %s", n, plural(len(q.text), "file"))
}

// lines are a row for each line found, its path and number on the right;
// ⏎ opens it with the match selected.
func (q *quickOpenState) lines(m *Model) []item {
	_, _, w, _, _ := q.md.rect(m)

	var out []item

	for _, f := range q.text {
		for _, ln := range f.lines {
			hint := fmt.Sprintf("%s:%d", f.path, ln.line)
			if over := ansi.StringWidth(hint) - (w-2)/2; over > 0 { // a long path keeps its end: the name and the line
				hint = ansi.TruncateLeft(hint, over+1, "…")
			}

			out = append(out, item{label: excerpt(ln, w-ansi.StringWidth(hint)-5), hint: hint, always: true, run: q.openAt(f.path, ln), words: true})
		}
	}

	return out
}

// excerpt is ln's text for room cells: without its indentation, and from a
// little before the match when the match would end past room, as VS Code's
// Search shows it, though no later than fills the room.
func excerpt(ln searchLine, room int) string {
	t := strings.ReplaceAll(ln.text, "\t", " ") // byte for byte: the ranges hold
	from := len(t) - len(strings.TrimLeft(t, " "))

	if len(ln.ranges) > 0 {
		a, b := ln.ranges[0][0], ln.ranges[0][1]
		if from = min(from, a); ansi.StringWidth(t[from:b]) > room-1 {
			// A little before the match, earlier where the line ends before
			// the room does, later where the room is too short for the match.
			from = max(min(a-14, len(t)-room+1), min(b-room+2, a), from)
			for from > 0 && !utf8.RuneStart(t[from]) {
				from--
			}

			return "…" + t[from:]
		}
	}

	return t[from:]
}

// toSearch hands the query to the Search view, which has the regex, the
// replace, the files to include and every match: alt+⏎ in All and Text.
func (q *quickOpenState) toSearch(m *Model) tea.Cmd {
	if q.md.tab != qoAll && q.md.tab != qoText {
		return nil
	}

	q.stop()

	m.modal = nil
	m.sr.query.SetValue(q.md.input.Value())

	return tea.Batch(m.showView(viewSearch), m.sr.focus(), m.sr.restart(m))
}

// allSessions are All's part of the Sessions tree for the query: the first
// quickSessionsAll sessions found under their projects, a project with none
// counting as one, and a "+ N more" row that goes to the Sessions tab. Filed
// under "sessions", they rank with the files and commands found; the first
// session is selected when they come first.
func (q *quickOpenState) allSessions(m *Model) []item {
	v, _, _ := strings.Cut(q.md.input.Value(), ":")
	if strings.TrimSpace(v) == "" {
		return nil // browsing lists the sessions waiting on you
	}

	tree := slices.DeleteFunc(m.sessionTree(q, v), func(it item) bool { return it.label == "" }) // the blanks over its projects would end All's group

	n := 0
	for _, it := range tree {
		n += b2i(it.sess)
	}

	if n == 0 {
		return nil
	}

	out := []item{{label: "sessions", sep: true, always: true}}

	shown := 0
	for _, it := range tree {
		if it.sess && shown == quickSessionsAll {
			break
		}

		shown += b2i(it.sess)
		out = append(out, it)
	}

	for !out[len(out)-1].sess { // a heading whose sessions were cut
		out = out[:len(out)-1]
	}

	if n > shown {
		more := q.md.more("Sessions", n-shown)
		more.always = true
		out = append(out, more)
	}

	for i := range out {
		out[i].group = "sessions"
	}

	return out
}

// sessionTree is the Sessions tab of quick open qo for query v: the
// Sessions tree with every project open, found as its
// filter finds (hits); "@idle" and "!claude" narrow the sessions by state
// and agent, a project staying with those left. A project is a heading with
// its count of sessions at the right, a blank row over it; its worktrees and
// their sessions are indented under it. Browsing, the sessions shown last
// come first (recentSessions), the newest selected: ⏎ goes back to it, else
// the session on screen is. The worktrees with no session fold into one row
// for each project, which ⏎ unfolds. Under a query the first session found
// is selected.
func (m *Model) sessionTree(qo *quickOpenState, v string) []item {
	var words, states, agents []string

	for _, w := range strings.Fields(strings.ToLower(v)) {
		switch {
		case len(w) > 1 && w[0] == '@':
			states = append(states, w[1:])
		case len(w) > 1 && w[0] == '!':
			agents = append(agents, w[1:])
		default:
			words = append(words, w)
		}
	}

	narrowed, q := len(states)+len(agents) > 0, strings.Join(words, " ")

	sessions := slices.DeleteFunc(m.sorted(m.mainSessions()), func(s proto.Session) bool { // the Filter's hidden states too: "@exited" finds them
		is := " " + sessionState(s) + ifElse(s.Shell, " shell", "") // "@run" is "@running"
		for _, w := range states {
			if !strings.Contains(is, " "+w) {
				return true
			}
		}

		for _, w := range agents {
			if !strings.HasPrefix(strings.ToLower(s.Agent), w) {
				return true
			}
		}

		return false
	})

	rows := m.ag.treeRows(m, sessions, q, true)
	if q != "" {
		rows = matching(q, rows)
	}

	rows = slices.DeleteFunc(rows, func(r agRow) bool { return r.kind == agTime })
	if narrowed {
		rows = withSessions(rows)
	}

	every := map[string][]proto.Session{} // a project's glyph is its most urgent session's, listed or not
	for _, s := range m.mainSessions() {
		every[m.projectOf(s.Workspace)] = append(every[m.projectOf(s.Workspace)], s)
	}

	browsing := !narrowed && q == ""
	items, lead, unfoldLead, now := make([]item, 0, len(rows)), -1, -1, time.Now()

	if browsing {
		recent := m.recentSessions(now, nil)
		if len(recent) > 0 {
			items = append([]item{{label: recentGroup, sep: true, always: true}}, recent...)
			lead = 1
		}
	}

	project, folded, tight := "", 0, false // the project the rows are under, its worktrees left out

	fold := func() {
		if folded == 0 {
			return
		}

		p := project
		label := fmt.Sprintf("  %s %s without a session", icLinkedWt.s(), plural(folded, "worktree"))
		run := func(m *Model) tea.Cmd {
			m.modal = qo.md // choosing closed it
			qo.unfold[p], qo.unfolded = true, p

			return qo.setTab(m, qoSessions)
		}

		items = append(items, item{always: true, label: label, segs: []seg{sg(label, dim)}, run: run})
		folded = 0
	}

	for i, r := range rows {
		it := item{always: true}

		switch r.kind {
		case agProject:
			fold()

			if len(items) > 0 && (!tight || !r.bare) { // the projects with no session stay a tight list
				items = append(items, item{always: true})
			}

			project, tight = r.project, r.bare

			glyph, c := groupGlyph(every[r.project])
			name, st := agLabel(r), plain.Bold(true)

			if r.bare {
				st = dim
			}

			it.segs = append([]seg{sg(glyph, fg(c))}, markRuns(name, wordRuns(q, name), st)...)
			if r.merged() {
				it.segs = append(append(it.segs, sg("  ", plain)), m.wsSegs(r.ws, plain)...)
			}

			if mark := m.hostMark(r.project); mark != nil { // the machine headings are left out: a project's name is on each
				it.segs = append(append(it.segs, sg("  ", plain)), mark...)
			}

			if n := projectSessions(rows, i); n > 0 {
				it.right = []seg{sg(strconv.Itoa(n), dim)}
			}

			if r.project != "" { // "other" is no place to go
				p := r.project
				it.run = func(m *Model) tea.Cmd { return m.enterWorkspace(m.projectPath(p)) }
				it.sess = i+1 == len(rows) || rows[i+1].kind == agProject // nothing under it: All counts it as a session
			}

		case agWorkspace:
			empty := i+1 == len(rows) || rows[i+1].kind != agSession
			if browsing && empty && !qo.unfold[project] {
				folded++
				continue
			}

			if empty && project == qo.unfolded && unfoldLead < 0 {
				unfoldLead = len(items)
			}

			path := r.ws.Path
			it.segs = append([]seg{sg("  ", plain)}, m.wsSegs(r.ws, plain)...)
			it.run = func(m *Model) tea.Cmd { return m.enterWorkspace(path) }

		case agSession:
			glyph, c := sessionGlyph(r.s)
			name := sessionName(r.s)
			it.segs = append([]seg{sg("    ", plain), sg(glyph, fg(c))}, markRuns(name, wordRuns(q, name), plain)...)
			it.right = []seg{qoStatus(r.s, c, now)}
			it.sess = true

			if lead < 0 && (q != "" || narrowed || r.s.ID == m.sess) { // browsing, the one on screen
				lead = len(items)
			}

			id := r.s.ID
			it.run = func(m *Model) tea.Cmd { m.focus = onMain; return m.switchSession(id) }
		}

		for _, x := range it.segs {
			it.label += x.s
		}

		for _, x := range it.right {
			it.hint += x.s
		}

		items = append(items, it)
	}

	fold()

	if browsing && unfoldLead >= 0 {
		lead = unfoldLead
	}

	if lead >= 0 {
		items[lead].lead = true
	}

	return items
}

// recentSessions are the Sessions tab's first rows, and All's: the sessions
// shown last, newest first, the one on screen, the Terminal panel's shells
// and those in skip aside, each with its worktree. A file in front leaves
// the session behind it in: ⏎ goes back to it.
func (m *Model) recentSessions(now time.Time, skip []proto.Session) []item {
	var shown []proto.Session

	for _, id := range m.opened {
		s := m.session(id)
		if s == nil || id == m.sess && m.showsSession() || s.Agent == termAgent {
			continue
		}

		if slices.ContainsFunc(skip, func(k proto.Session) bool { return k.ID == id }) {
			continue
		}

		shown = append(shown, *s)
		if len(shown) == quickSessionsRecent {
			break
		}
	}

	nameW := 0
	for _, s := range shown {
		nameW = max(nameW, strWidth(sessionName(s)))
	}

	nameW = min(nameW, quickSessionsName)
	items := make([]item, 0, len(shown))

	for _, s := range shown {
		glyph, c := sessionGlyph(s)
		name := ansi.Truncate(sessionName(s), nameW, "…")
		it := item{always: true, sess: true}
		it.segs = []seg{sg(glyph, fg(c)), sg(name+strings.Repeat(" ", nameW-strWidth(name)), plain)}
		it.right = []seg{qoStatus(s, c, now)}

		if w := m.workspace(s.Workspace); w != nil {
			where := wsName(*w)
			if w.Project != "" {
				where = filepath.Base(w.Project) + " › " + where
			}

			it.segs = append(it.segs, sg("  "+where, dim))
		}

		if mark := m.hostMark(s.ID); mark != nil {
			it.segs = append(append(it.segs, sg(" ", plain)), mark...)
		}

		for _, x := range it.segs {
			it.label += x.s
		}

		id := s.ID
		it.hint = it.right[0].s
		it.run = func(m *Model) tea.Cmd { m.focus = onMain; return m.switchSession(id) }
		items = append(items, it)
	}

	return items
}

// projectSessions counts the sessions under the project heading at row i.
func projectSessions(rows []agRow, i int) int {
	n := 0

	for _, r := range rows[i+1:] {
		if r.kind == agProject {
			break
		}

		n += b2i(r.kind == agSession)
	}

	return n
}

// withSessions are the rows that hold a session: a project, or a worktree,
// with none left under it goes.
func withSessions(rows []agRow) []agRow {
	keep := make([]bool, len(rows))
	project, ws := -1, -1

	for i, r := range rows {
		switch r.kind {
		case agProject:
			project, ws = i, -1
		case agWorkspace:
			ws = i
		case agSession:
			keep[i] = true
			if project >= 0 {
				keep[project] = true
			}

			if ws >= 0 {
				keep[ws] = true
			}
		}
	}

	var out []agRow

	for i, r := range rows {
		if keep[i] {
			out = append(out, r)
		}
	}

	return out
}

// qoStatus is a session's right side in quick open: what it is doing in its
// glyph's color c, the Sessions panel's word; asleep, since when, dimmed.
func qoStatus(s proto.Session, c color.Color, now time.Time) seg {
	switch state := sessionState(s); {
	case state == "asleep":
		return sg(shortAgo(s.Updated, now), dim)
	case state == "blocked":
		return sg("input", fg(c))
	case state == "limit":
		return sg(limitWord(s, now), fg(c))
	case s.Status == "exited":
		return sg(fmt.Sprintf("exit %d", s.ExitCode), fg(c))
	case s.Shell:
		return sg("shell", fg(c))
	default:
		return sg(state, fg(c))
	}
}

// projectPath is the worktree a switch into project p lands in: the one in
// view when it is p's, else p's first.
func (m *Model) projectPath(p string) string {
	if m.projectOf(m.ws) == p {
		return m.ws
	}

	if wts := m.worktreesOf(p); len(wts) > 0 {
		return wts[0]
	}

	return ""
}

// enterWorkspace switches to worktree path from quick open: a session of it
// on screen takes the keyboard.
func (m *Model) enterWorkspace(path string) tea.Cmd {
	if path == "" {
		return nil
	}

	switched := m.switchWorkspace(path)
	if m.sess != "" {
		m.focus = onMain
	}

	return tea.Batch(switched, m.refreshGit(), m.fetchScreen())
}

// wordRuns are the byte ranges of s the words of q take, compared as hits
// compares them: case, accents and separators ignored. What a row shows
// matched.
func wordRuns(q, s string) [][2]int {
	var words []string

	for _, w := range strings.Fields(q) {
		if w = loose(w); w != "" { // separators alone find nothing to light
			words = append(words, w)
		}
	}

	return runsOf(words, s)
}

// runsOf is wordRuns for the words of a query, folded by loose.
func runsOf(words []string, s string) [][2]int {
	if len(words) == 0 {
		return nil
	}

	var b strings.Builder

	from, till := make([]int, 0, len(s)), make([]int, 0, len(s)) // the character of s each folded byte comes from
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf { // ASCII is only lowered, a separator dropped as loose drops it
			if c == ' ' || !isFuzzySep(c) {
				b.WriteByte(lowerASCII(c))

				from, till = append(from, i), append(till, i+1)
			}

			i++

			continue
		}

		r, n := utf8.DecodeRuneInString(s[i:]) // a broken byte is one character
		f := unaccented(string(r))
		b.WriteString(f)

		for range len(f) {
			from, till = append(from, i), append(till, i+n)
		}

		i += n
	}

	folded := b.String()

	var runs [][2]int

	for _, w := range words {
		for k := 0; ; {
			j := strings.Index(folded[k:], w)
			if j < 0 {
				break
			}

			j += k
			k = j + len(w)
			runs = append(runs, [2]int{from[j], till[k-1]})
		}
	}

	return mergeRuns(runs)
}

// mergeRuns sorts runs and joins those that touch or overlap.
func mergeRuns(runs [][2]int) [][2]int {
	slices.SortFunc(runs, func(a, b [2]int) int { return a[0] - b[0] })

	var out [][2]int

	for _, r := range runs {
		if n := len(out); n > 0 && r[0] <= out[n-1][1] {
			out[n-1][1] = max(out[n-1][1], r[1])

			continue
		}

		out = append(out, r)
	}

	return out
}

// markRuns is label in st with the byte ranges runs in the accent, bold:
// VS Code's list.highlightForeground over whole words found.
func markRuns(label string, runs [][2]int, st lipgloss.Style) []seg {
	return appendRuns(nil, label, runs, st)
}

// appendRuns is markRuns' segments after out's: a row grows one slice.
func appendRuns(out []seg, label string, runs [][2]int, st lipgloss.Style) []seg {
	hi := st.Foreground(pal.highlightFg).Bold(true)
	last := 0

	for _, r := range runs {
		if r[0] > last {
			out = append(out, sg(label[last:r[0]], st))
		}

		out, last = append(out, sg(label[r[0]:r[1]], hi)), r[1]
	}

	return append(out, sg(label[last:], st))
}
