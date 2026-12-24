package ui

import (
	"cmp"
	"fmt"
	"image/color"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
)

const (
	agProject = iota
	agEmpty   // a project's worktrees no session runs in, in one row: it opens on them
	agWorkspace
	agSession
	agSub   // a subagent the session above runs: seen, never selected; a click goes to its session
	agGap   // the row before an open heading, drawn as a rule over it; blank before the folded and as the padding that sinks them; nothing selects it
	agTime  // a heading of no project: Other Projects, Group by Time's Today, Yesterday, …, or Group by State's
	agPlace // Group by State's line under a session saying where it runs: seen, never selected; a click goes to its session
)

// bareHead is the heading over the projects with no session awake: folded,
// every session asleep, or none at all. An agTime row last in the tree, the
// projects under it used last first, those never used A–Z.
const bareHead = "Projects"

// pickFor is how long a project with no session stays on top after a switch
// into it: a session started there keeps it, one not started sinks back.
const pickFor = 5 * time.Minute

// thisMachine names this machine where hosts are listed beside it.
const thisMachine = "This Machine"

type agRow struct {
	kind    int
	project string
	ws      proto.Workspace
	s       proto.Session
	when    string // agTime: the heading
	bare    bool   // a project with no session: one row under bareHead, dimmed, no fold
	tail    bool   // a row under bareHead: a tight list, no rule between its projects
	closed  bool   // a project heading that lists nothing under it, an agEmpty row shut
	empty   int    // agEmpty: how many worktrees it stands for
	sub     proto.Subagent
	job     bool   // agSub: a recurring job the session's agent set up, not a subagent
	child   bool   // agWorkspace: made from the worktree it hangs under (nested)
	indent  string // the tree's guides before the row's own: a nested worktree's, its sessions' and theirs
}

// agents is the Project → Workspace → Session tree.
type agents struct {
	l         list
	collapsed map[string]bool
	folded    []string             // the collapsed keys, saved; the one folded last first
	opened    map[string]bool      // projects under bareHead opened in place, until one of their sessions wakes; emptyKeys of the agEmpty rows opened
	picked    map[string]time.Time // projects with no session switched into: on top till pickFor is up, or a session wakes
	kept      map[rankKey]rank     // the ranks the order is held at while the list is in use (hold), nil at rest
	killed    []string             // sessions killed from here: the order settles once the list is without one
	before    struct {             // the list before its last change, for clickGrace
		rows []agRow
		top  int
		at   time.Time
	}
}

// clickGrace is how long after the list changed under the pointer a press is
// still aimed at the rows before the change.
const clickGrace = 150 * time.Millisecond

// rankKey names what a rank is of: a project or a session, by its kind of row.
type rankKey struct {
	kind int
	id   string
}

// rank is what the tree's order is made of, for one project or session.
type rank struct {
	awake bool      // a project's: a session in it is awake, so it lists on top
	used  time.Time // the last use: a session's Updated, a project's newest
}

type newSessionMsg proto.Session

func (a *agents) rows(m *Model) []agRow {
	q, sessions := m.query(viewAgents), m.listedSessions()

	var out []agRow

	switch {
	case m.byWorkspace() && q == "" && !m.flat():
		out = nested(a.treeRows(m, sessions, q, false), m.wss)
	case m.byWorkspace():
		out = a.treeRows(m, sessions, q, false)
	default:
		out = a.groupRows(m, sessions, q)
	}

	if q != "" {
		out = matching(q, out)
	}

	out = withSubagents(out)
	if m.st.Settings.SpGroup == "state" {
		out = withPlaces(out)
	}

	if q == "" {
		return a.pinFolded(m, a.withGaps(out))
	}

	return a.withGaps(out)
}

// withPlaces puts a line saying where each session runs under its row, over
// the subagents it runs: Group by State lists no project tree to say it.
func withPlaces(rows []agRow) []agRow {
	out := make([]agRow, 0, 2*len(rows))
	for _, r := range rows {
		out = append(out, r)
		if r.kind == agSession {
			out = append(out, agRow{kind: agPlace, project: r.project, ws: r.ws, s: r.s})
		}
	}

	return out
}

// withSubagents puts the subagents a session runs, then the recurring jobs
// its agent set up, under its row in the tree.
func withSubagents(rows []agRow) []agRow {
	out := make([]agRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, r)
		if r.kind != agSession {
			continue
		}

		for _, sub := range r.s.Subagents {
			out = append(out, agRow{kind: agSub, project: r.project, ws: r.ws, s: r.s, sub: sub, indent: r.indent})
		}

		for _, job := range r.s.Schedules { // a subagent's row: its cadence for a kind, the prompt's first line for what it does
			prompt, _, _ := strings.Cut(strings.TrimSpace(job.Prompt), "\n")
			out = append(out, agRow{kind: agSub, project: r.project, ws: r.ws, s: r.s, sub: proto.Subagent{Type: job.Every, Description: prompt}, job: true, indent: r.indent})
		}
	}

	return out
}

// inert reports a row nothing selects: a gap, a subagent's or a place's.
func (r agRow) inert() bool { return r.kind == agGap || r.ofSession() }

// ofSession reports a row a click takes to the session above it: a
// subagent's or a place's.
func (r agRow) ofSession() bool { return r.kind == agSub || r.kind == agPlace }

// caption reports r one of the dim captions over the projects not on top.
func (r agRow) caption() bool { return r.when == bareHead }

// moreSessions reports whether another row hangs off row i's worktree after
// row i, a session or a worktree made from it (nested), past the subagents
// and the place under row i and what hangs off a nested worktree.
func moreSessions(rows []agRow, i int) bool {
	depth := utf8.RuneCountInString(rows[i].indent)

	j := i + 1
	for j < len(rows) && (rows[j].ofSession() || utf8.RuneCountInString(rows[j].indent) > depth) {
		j++
	}

	return j < len(rows) && rows[j].indent == rows[i].indent && (rows[j].kind == agSession || rows[j].child)
}

// matching are the rows that match q (hits), plus the heading and worktree
// they sit under, and bareHead over the ones under it. A project that matches
// brings all it holds.
func matching(q string, out []agRow) []agRow {
	keep := make([]bool, len(out))
	project, ws, tail, whole := -1, -1, -1, false

	for i, r := range out {
		switch r.kind {
		case agProject, agTime:
			project, ws, whole = i, -1, false

			if r.when == bareHead {
				tail = i
			}

		case agWorkspace:
			ws = i
		}

		if !whole && !hits(q, searchText(r)) {
			continue
		}

		keep[i], whole = true, whole || r.kind == agProject
		if project >= 0 {
			keep[project] = true
		}

		if r.kind == agSession && ws >= 0 {
			keep[ws] = true
		}

		if r.tail && tail >= 0 {
			keep[tail] = true
		}
	}

	var shown []agRow

	for i, r := range out {
		if keep[i] {
			shown = append(shown, r)
		}
	}

	return shown
}

// searchText is what the filter looks in for row r: its label, a project's
// with its folder, so "nike" finds what sits in ~/work/nike, and the branch
// of the checkout it holds (merged); bareHead's nothing, it shows over what
// is found under it.
func searchText(r agRow) string {
	switch {
	case r.kind == agProject && r.project != "":
		return agLabel(r) + " " + filepath.Base(filepath.Dir(r.project)) + " " + r.ws.Branch
	case r.when == bareHead:
		return ""
	case r.kind == agSession: // its branch too: Group by Project's row says it, with no worktree row to find
		return agLabel(r) + " " + r.ws.Branch
	}

	return agLabel(r)
}

// hits reports every word of query q in text s, ignoring case, accents and
// separators: "zmazane pravidla" finds "Zmazané pravidlá", "nikeidp" and
// "nike.idp" find nike-idp, "ssd" no longer "Less CSS".
func hits(q, s string) bool {
	s = loose(s)
	for _, w := range strings.Fields(q) {
		if !strings.Contains(s, loose(w)) {
			return false
		}
	}

	return true
}

// loose is s as hits compares it: unaccented, without the fuzzySeps inside a
// word, as quick open's files and Text match them. A space stays: it parts
// the fields searchText joins, so a word is not found across two.
func loose(s string) string {
	return strings.Map(func(r rune) rune {
		if r != ' ' && r < utf8.RuneSelf && isFuzzySep(byte(r)) {
			return -1
		}

		return r
	}, unaccented(s))
}

// accents maps the accented letters of Slovak and Czech to their base letter.
var accents = strings.NewReplacer("á", "a", "ä", "a", "č", "c", "ď", "d", "é", "e", "ě", "e", "í", "i", "ĺ", "l", "ľ", "l", "ň", "n",
	"ó", "o", "ô", "o", "ö", "o", "ŕ", "r", "ř", "r", "š", "s", "ť", "t", "ú", "u", "ů", "u", "ü", "u", "ý", "y", "ž", "z")

// unaccented is s lowercased, its accents dropped, as hits compares it.
func unaccented(s string) string { return accents.Replace(strings.ToLower(s)) }

// firstHit selects the first row the filter finds, a session before a
// heading that holds one: what ⏎ opens (openHit).
func (a *agents) firstHit(m *Model) {
	q := m.query(viewAgents)
	if q == "" {
		return
	}

	rows := a.rows(m)
	hit := func(r agRow) bool { return r.kind != agTime && !r.inert() && hits(q, searchText(r)) } // a heading's ⏎ folds it

	i := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agSession && hit(r) })
	if i < 0 {
		i = slices.IndexFunc(rows, hit)
	}

	if i >= 0 {
		a.l.sel = i
		a.snap(m)
	}
}

// openHit is ⏎ in the filter: the selected row opens as a click on its name
// would, and the whole tree is back, the selection on that row.
func (a *agents) openHit(m *Model) tea.Cmd {
	r := a.selected(m)

	m.clearFilter(viewAgents)

	if r == nil {
		return nil
	}

	opened := a.click(m, r, ansi.StringWidth(" "+chevron(true)))
	a.follow(m, r)
	a.snap(m)

	return opened
}

// treeRows are Group by Workspace's rows: project, worktree, session. A
// project whose only worktree is its own checkout shows it on its heading
// (merged), its sessions straight under that. On top go the projects with a
// session awake (awake) and not folded, in the project Sort's order, and the
// pinned ones, a fold shutting them in place. Every
// other project goes under bareHead, used last first, a row each: folded, all its
// sessions asleep, or none at all. One asleep opens there in place (opened)
// and goes on top once a session in it wakes. With all every project is
// unfolded, as quick open's Sessions tab lists them. A host's projects are
// among this machine's, marked with the host (hostTag).
func (a *agents) treeRows(m *Model, sessions []proto.Session, q string, all bool) []agRow {
	var (
		open []agRow
		tail [][]agRow
	)

	ranks := a.ranks(m)
	busy, held := m.busyProjects(), m.pinHeld()
	add := func(rows []agRow) {
		if rows[0].tail {
			tail = append(tail, rows)
		} else {
			open = append(open, rows...)
		}
	}
	head := func(p string) agRow {
		top := ranks[rankKey{agProject, p}].awake && (!a.collapsed[p] || held[p])

		return agRow{kind: agProject, project: p, bare: p != "" && !busy[p] && !held[p] && !top, tail: !top, closed: !all && (top && a.collapsed[p] || !top && (!busy[p] || !a.opened[p]))}
	}

	known, inUse := map[string]bool{}, map[string]bool{}
	for _, s := range m.sessions { // the ones the Filter leaves out too
		inUse[s.Workspace] = inUse[s.Workspace] || s.Agent != termAgent
	}

	for _, p := range m.projects() {
		var wts, empty []proto.Workspace

		for _, w := range m.wss {
			if w.Project != p {
				continue
			}

			known[w.Path] = true

			if inUse[w.Path] || all || q != "" {
				wts = append(wts, w)
			} else {
				empty = append(empty, w)
			}
		}

		if len(wts)+len(empty) == 1 { // an only worktree, its checkout on the heading
			wts, empty = append(wts, empty...), nil
		}

		rows := projectRows(head(p), wts, sessions, q)
		if m.flat() {
			rows = flatRows(rows)
		}

		if h := rows[0]; !h.bare && !h.closed && len(empty) > 0 {
			rows = append(rows, a.emptyRows(m, h, empty)...)
		}

		add(rows)
	}

	var other []agRow

	for _, s := range sessions { // sessions outside every known worktree, under "other"
		if known[s.Workspace] {
			continue
		}

		if other == nil {
			other = []agRow{head("")}
		}

		if !other[0].closed || q != "" {
			other = append(other, agRow{kind: agSession, ws: proto.Workspace{Path: s.Workspace}, s: s, tail: other[0].tail})
		}
	}

	if other != nil {
		add(other)
	}

	if tail == nil {
		return open
	}

	slices.SortStableFunc(tail, func(x, y []agRow) int {
		return cmp.Compare(strings.ToLower(agLabel(x[0])), strings.ToLower(agLabel(y[0])))
	})

	slices.SortStableFunc(tail, func(x, y []agRow) int { // used last first, those never used A–Z
		return ranks[rankKey{agProject, y[0].project}].used.Compare(ranks[rankKey{agProject, x[0].project}].used)
	})

	open = append(open, agRow{kind: agTime, when: bareHead})
	if a.collapsed[timeKey(bareHead)] && q == "" && !all {
		return open
	}

	return append(open, slices.Concat(tail...)...)
}

// emptyRows are the worktrees of project heading head no session runs in: a
// row counting them, then, opened or with the one in view among them, each.
func (a *agents) emptyRows(m *Model, head agRow, wts []proto.Workspace) []agRow {
	open := a.opened[emptyKey(head.project)] || slices.ContainsFunc(wts, func(w proto.Workspace) bool { return w.Path == m.ws })
	rows := []agRow{{kind: agEmpty, project: head.project, tail: head.tail, closed: !open, empty: len(wts)}}

	if !open {
		return rows
	}

	for _, w := range wts {
		rows = append(rows, agRow{kind: agWorkspace, project: head.project, ws: w, tail: head.tail})
	}

	return rows
}

// emptyKey is the opened key of project p's agEmpty row.
func emptyKey(p string) string { return "empty:" + p }

// projectRows are project heading head, holding the one worktree it lists
// (merged), and, open, its worktrees wts with their
// sessions, each marked as head is: under bareHead or not.
func projectRows(head agRow, wts []proto.Workspace, sessions []proto.Session, q string) []agRow {
	if len(wts) == 1 && (!head.closed || q != "" || head.bare) {
		head.ws = wts[0]
	}

	rows := []agRow{head}
	if head.bare || head.closed && q == "" { // nothing under it to unfold, or folded
		return rows
	}

	for _, w := range wts {
		if !head.merged() {
			rows = append(rows, agRow{kind: agWorkspace, project: head.project, ws: w, tail: head.tail})
		}

		for _, s := range sessions {
			if s.Workspace == w.Path {
				rows = append(rows, agRow{kind: agSession, project: head.project, ws: w, s: s, tail: head.tail})
			}
		}
	}

	return rows
}

// nested hangs each worktree an open project lists with its sessions under
// the one it was made from (Parent), when that one is listed too: after its
// sessions, on the tree's guides, its own sessions a level deeper. The
// worktrees no session runs in stay as they are.
func nested(rows []agRow, wss []proto.Workspace) []agRow {
	parent := map[string]string{}
	for _, w := range wss {
		parent[w.Path] = w.Parent
	}

	out := make([]agRow, 0, len(rows))

	for i := 0; i < len(rows); {
		out = append(out, rows[i])
		i++

		if rows[i-1].kind != agProject {
			continue
		}

		j := i
		for j < len(rows) && (rows[j].kind == agWorkspace || rows[j].kind == agSession) {
			j++
		}

		out = append(out, nestBlocks(rows[i:j], parent)...)
		i = j
	}

	return out
}

// nestBlocks is nested for one project's worktree rows, each followed by its
// sessions.
func nestBlocks(rows []agRow, parent map[string]string) []agRow {
	if len(rows) == 0 || rows[0].kind != agWorkspace { // a heading holding its only worktree
		return rows
	}

	var blocks [][]agRow

	listed := map[string]bool{}

	for _, r := range rows {
		if r.kind == agWorkspace {
			blocks = append(blocks, nil)
			listed[r.ws.Path] = true
		}

		blocks[len(blocks)-1] = append(blocks[len(blocks)-1], r)
	}

	kids := map[string][]int{}

	var roots []int

	for i, b := range blocks {
		p := parent[b[0].ws.Path]
		if listed[p] && p != b[0].ws.Path {
			kids[p] = append(kids[p], i)
		} else {
			roots = append(roots, i)
		}
	}

	out, done := make([]agRow, 0, len(rows)), make([]bool, len(blocks))

	// put lists block i, nested when guide, its own sessions' guide, is set.
	var put func(i int, indent, guide string)

	put = func(i int, indent, guide string) {
		if done[i] {
			return
		}

		done[i] = true

		head := blocks[i][0]
		head.child, head.indent = guide != "", indent
		out = append(out, head)

		inner := indent + guide
		for _, r := range blocks[i][1:] {
			r.indent = inner
			out = append(out, r)
		}

		ks := kids[head.ws.Path]
		for n, k := range ks {
			put(k, inner, ifElse(n < len(ks)-1, "│  ", "   "))
		}
	}

	for _, i := range roots {
		put(i, "", "")
	}

	for i := range blocks { // a cycle of parents, which git should never give
		put(i, "", "")
	}

	return out
}

// flatRows are a project's rows, as projectRows has them, as Group by Project
// lists them: its sessions in sessionRank's order, the Sort's within a
// state, each saying its worktree, then the worktrees no session runs in.
func flatRows(rows []agRow) []agRow {
	var sessions, empty []agRow

	for _, r := range rows[1:] {
		if r.kind == agSession {
			sessions = append(sessions, r)
			continue
		}

		used := slices.ContainsFunc(rows, func(s agRow) bool { return s.kind == agSession && s.ws.Path == r.ws.Path })
		if !used {
			empty = append(empty, r)
		}
	}

	slices.SortStableFunc(sessions, func(x, y agRow) int { return sessionRank(x.s) - sessionRank(y.s) })

	return slices.Concat(rows[:1], sessions, empty)
}

// merged reports an open project heading that holds a worktree, the only one
// it lists, in place of a row of the worktree's.
func (r agRow) merged() bool { return r.kind == agProject && r.ws.Path != "" }

// shows reports r the tree's row of worktree path: the worktree's own, or
// its project's heading that holds it.
func (r agRow) shows(path string) bool {
	return (r.kind == agWorkspace || r.merged()) && r.ws.Path == path
}

// busyProjects are the projects with a session, listed or left out by the
// Filter; "" for one outside every known worktree.
func (m *Model) busyProjects() map[string]bool {
	busy := map[string]bool{}
	for _, s := range m.mainSessions() {
		busy[m.projectOf(s.Workspace)] = true
	}

	return busy
}

// ranks are the ranks the tree is in now. A project is awake with a session
// that is not asleep, or with the one on screen whatever it is, so the project
// in use stays on top; also one just switched into (picked) or pinned.
// Sessions outside every known worktree count for project "".
func (m *Model) ranks() map[rankKey]rank {
	out := map[rankKey]rank{}
	for _, p := range m.projects() {
		out[rankKey{agProject, p}] = rank{awake: time.Since(m.ag.picked[p]) < pickFor || slices.Contains(m.st.Pinned, p)}
	}

	for _, s := range m.mainSessions() {
		k := rankKey{agProject, m.projectOf(s.Workspace)}
		p := out[k]
		p.awake = p.awake || !dozing(s) || s.ID == m.sess

		if s.Updated.After(p.used) {
			p.used = s.Updated
		}

		out[k], out[rankKey{agSession, s.ID}] = p, rank{used: s.Updated}
	}

	return out
}

// ranks are the ranks the tree lists by: the ones kept while the list is in
// use, of what came since as it is now.
func (a *agents) ranks(m *Model) map[rankKey]rank {
	out := m.ranks()
	maps.Copy(out, a.kept)

	return out
}

// hold keeps the order while the pointer is over the list or the keyboard in
// it, so nothing changes places under the hand, and settles it once both left.
func (a *agents) hold(m *Model) {
	if m.focused(viewAgents) || m.hoverRow(viewAgents) >= 0 {
		if a.kept == nil {
			a.kept = m.ranks()
		}

		return
	}

	if a.kept != nil {
		still := a.anchor(m)
		a.kept = nil

		still()
	}
}

// anchor remembers what is on screen before the rows change. The function it
// returns puts it back after: the selected row on its line, or, with the
// list scrolled away from it, the first one in view. A list at its top that
// nobody uses stays there while the selection fits in view, so what comes up
// to the top shows.
func (a *agents) anchor(m *Model) func() {
	rows, top, h := a.rows(m), a.l.top, m.bodyH(viewAgents)
	sel, at := a.selected(m), a.l.sel
	inView := sel != nil && at >= top && at < top+h

	if !inView {
		at = min(top, len(rows))
		for at < len(rows) && rows[at].inert() {
			at++
		}
	}

	return func() {
		a.follow(m, sel)

		now := a.rows(m)
		if at < len(rows) && (top > 0 || a.kept != nil) {
			if i := slices.IndexFunc(now, rows[at].same); i >= 0 {
				a.l.top = i - (at - top)
			}
		}

		a.l.top = max(min(a.l.top, len(now)-h), 0)

		if inView {
			a.snap(m)
		}

		if a.l.top != top || !slices.EqualFunc(rows, now, agRow.same) {
			a.before.rows, a.before.top, a.before.at = rows, top, time.Now()
		}
	}
}

// pressed is the row of rows a press on line y of the view is on, the one
// drawn there when it was aimed; -1 for none, or for one gone since. A
// subagent's or a place's row is its session's.
func (a *agents) pressed(m *Model, rows []agRow, y int) int {
	drawn, top := rows, a.l.top
	if time.Since(a.before.at) < clickGrace {
		drawn, a.l.top = a.before.rows, a.before.top
	}

	i := a.rowAt(m, drawn, y)
	a.l.top, a.before.at = top, time.Time{}

	for i > 0 && drawn[i].ofSession() {
		i--
	}

	if i < 0 || drawn[i].kind == agGap {
		return -1
	}

	return slices.IndexFunc(rows, drawn[i].same)
}

// pinHeld are the projects pinned. They stay on top: a fold shuts them in
// place.
func (m *Model) pinHeld() map[string]bool {
	out := map[string]bool{}

	for _, id := range m.st.Pinned {
		if slices.Contains(m.st.Projects, id) {
			out[id] = true
		}
	}

	return out
}

// topProjects are this machine's projects Sessions lists on top, in the
// project Sort's order: the ones a move reorders. The rest go under
// bareHead; a host's keep its own order.
func (a *agents) topProjects(m *Model) []string {
	ranks := a.ranks(m)

	held := m.pinHeld()

	return slices.DeleteFunc(m.projects(), func(p string) bool {
		host, _ := proto.SplitHost(p)

		return host != "" || !ranks[rankKey{agProject, p}].awake || a.collapsed[p] && !held[p]
	})
}

// tailProjects are the projects not on top, a host's too: under bareHead.
func (a *agents) tailProjects(m *Model) []string {
	ranks := a.ranks(m)

	held := m.pinHeld()

	return slices.DeleteFunc(m.projects(), func(p string) bool { return ranks[rankKey{agProject, p}].awake && (!a.collapsed[p] || held[p]) })
}

// top reports project p listed on top: a session in it awake, not folded, or
// held by a pin, folded or not.
func (a *agents) top(m *Model, p string) bool {
	return a.ranks(m)[rankKey{agProject, p}].awake && (!a.collapsed[p] || m.pinHeld()[p])
}

// pick puts project p on top for pickFor, a switch into it with no session.
func (a *agents) pick(p string) {
	if a.picked == nil {
		a.picked = map[string]time.Time{}
	}

	a.picked[p] = time.Now()
}

// lift shows project p where a switch into it lands: opened in place when a
// session in it is asleep, picked on top when it has none. Either way it
// unfolds: a fold left from before keeps a project under bareHead.
func (a *agents) lift(m *Model, p string) tea.Cmd {
	if !m.busyProjects()[p] {
		a.pick(p)

		return a.unfold(p)
	}

	return a.openInPlace(p)
}

// openInPlace opens project p where it lists under bareHead: unfolded, so it
// goes on top once a session in it wakes, and opened till then.
func (a *agents) openInPlace(p string) tea.Cmd {
	if a.opened == nil {
		a.opened = map[string]bool{}
	}

	a.opened[p] = true

	return a.unfold(p)
}

// fold shuts heading k, on top of the folded, or opens it.
func (a *agents) fold(k string, shut bool) {
	if a.collapsed == nil {
		a.collapsed = map[string]bool{}
	}

	a.collapsed[k] = shut

	a.folded = slices.DeleteFunc(a.folded, func(x string) bool { return x == k })
	if shut {
		a.folded = slices.Insert(a.folded, 0, k)
	}
}

// withGaps puts a row before every open heading but the first, drawn as a
// rule over it, VS Code's border over a pane; and a blank one before the
// folded that follow an open one, so a run of them stays a tight list. The
// projects under bareHead are one tight list; the row before bareHead is a
// blank: a caption, not a pane.
func (a *agents) withGaps(rows []agRow) []agRow {
	out := make([]agRow, 0, len(rows)+4)
	for i, r := range rows {
		if (r.kind == agProject || r.kind == agTime) && i > 0 && !r.tail && (!a.collapsed[foldKey(r)] || rows[i-1].kind != r.kind) {
			out = append(out, agRow{kind: agGap})
		}

		out = append(out, r)
	}

	return out
}

// pinFolded pads the tree with blank rows before bareHead, so the projects
// under it sit on the panel's bottom edge as VS Code's collapsed views do. A
// tree taller than the panel scrolls as it is.
func (a *agents) pinFolded(m *Model, rows []agRow) []agRow {
	k := slices.IndexFunc(rows, agRow.caption)

	pad := m.bodyH(viewAgents) - len(rows)
	if !m.byWorkspace() || k < 0 || pad <= 0 {
		return rows
	}

	gaps := make([]agRow, pad)
	for i := range gaps {
		gaps[i].kind = agGap
	}

	return slices.Insert(rows, k, gaps...)
}

// listedSessions are the sessions the view shows: the Filter's states left out,
// in the Sort's order. Created keeps the order they were made in; Updated,
// and grouping by Time or State, puts the newest first.
func (m *Model) listedSessions() []proto.Session {
	return m.sorted(slices.DeleteFunc(m.mainSessions(), func(s proto.Session) bool { return slices.Contains(m.st.Settings.SpHide, sessionState(s)) }))
}

// sorted are sessions ss in the Sort's order, as listedSessions has them.
func (m *Model) sorted(ss []proto.Session) []proto.Session {
	switch {
	case m.st.Settings.SpSort == "updated":
		ranks := m.ag.ranks(m)

		slices.SortStableFunc(ss, func(a, b proto.Session) int {
			return ranks[rankKey{agSession, b.ID}].used.Compare(ranks[rankKey{agSession, a.ID}].used)
		})

	case !m.byWorkspace():
		slices.SortStableFunc(ss, func(a, b proto.Session) int { return m.sessionTime(b).Compare(m.sessionTime(a)) })
	}

	return ss
}

// byWorkspace reports Sessions grouped by Workspace, the project tree, not by
// Time or State.
func (m *Model) byWorkspace() bool {
	g := m.st.Settings.SpGroup

	return g != "time" && g != "state"
}

// flat reports Sessions grouped by Project: the project tree with its
// sessions in one list, each saying its worktree, in place of worktree rows.
func (m *Model) flat() bool { return m.st.Settings.SpGroup == "project" }

// wtColors are the colors of a project's linked worktrees, in its order.
// shortcut: four, the fifth linked worktree takes the first's again; a
// palette field of its own when a project holds more at once.
func wtColors() [4]color.Color {
	return [4]color.Color{pal.modified, pal.attention, pal.added, pal.deleted}
}

// wtColor is worktree w's color, the same on every row that says it: the
// project's checkout in the accent, its linked worktrees through wtColors.
func (m *Model) wtColor(w proto.Workspace) color.Color {
	if w.Main || w.Project == "" {
		return pal.accent
	}

	i := 0

	for _, x := range m.wss {
		if x.Path == w.Path {
			break
		}

		if x.Project == w.Project && !x.Main {
			i++
		}
	}

	colors := wtColors()

	return colors[i%len(colors)]
}

// hostMark marks what runs on a host: the remote glyph and the host's name
// in its color (hostColor), nothing for this machine's path.
func (m *Model) hostMark(path string) []seg {
	host, _ := proto.SplitHost(path)
	if host == "" {
		return nil
	}

	return []seg{sg(icRemote.s()+" "+host+" ", fg(m.hostColor(host)))}
}

// hostTag is the machine of a host's project in Sessions: the host's name in
// its color, before the branch, which a narrow row cuts first, and offline
// while it is not reached; nothing for this machine's.
func (m *Model) hostTag(path string) []seg {
	host, _ := proto.SplitHost(path)
	if host == "" {
		return nil
	}

	tag := []seg{sg(" "+host, fg(m.hostColor(host)).Bold(true))}
	if i := slices.IndexFunc(m.hosts, func(h proto.Host) bool { return h.Name == host }); i < 0 || m.hosts[i].State == "unreachable" {
		tag = append(tag, sg(" offline", dim))
	}

	return tag
}

// hostColor is host's color, by its place in the hosts setting.
func (m *Model) hostColor(host string) color.Color {
	colors := []color.Color{pal.highlightFg, pal.added, pal.attention, pal.modified} // hues in both themes: the light accent is black
	i := max(slices.Index(m.st.Settings.Hosts, host), 0)

	return colors[i%len(colors)]
}

// projects are the projects in the project Sort's order: their saved one, or
// by Updated the one whose sessions changed last first, the rest saved.
func (m *Model) projects() []string {
	out := slices.Clone(m.st.Projects)
	for _, w := range m.wss { // a host's project with no checkout here, after this machine's
		if host, _ := proto.SplitHost(w.Project); host != "" && !slices.Contains(out, w.Project) {
			out = append(out, w.Project)
		}
	}

	if m.st.Settings.SpProj != "updated" {
		return out
	}

	last := map[string]time.Time{}

	for _, s := range m.mainSessions() {
		p := m.projectOf(s.Workspace)
		if t := s.Updated; t.After(last[p]) {
			last[p] = t
		}
	}

	slices.SortStableFunc(out, func(a, b string) int { return last[b].Compare(last[a]) })

	return out
}

// sessionTime is what the Sort orders s by, and Group by Time files it under.
func (m *Model) sessionTime(s proto.Session) time.Time {
	if m.st.Settings.SpSort == "updated" {
		return s.Updated
	}

	return s.Created
}

// heads are the headings Group by Time or State lists, in their order:
// timeBuckets, or the states the most demanding first.
func (m *Model) heads() []string {
	if m.st.Settings.SpGroup != "state" {
		return timeBuckets
	}

	out := make([]string, len(sessionStates))
	for i, st := range sessionStates {
		out[i] = st.label
	}

	return out
}

// headOf is the heading of heads session s goes under at moment now.
func (m *Model) headOf(s proto.Session, now time.Time) string {
	if m.st.Settings.SpGroup != "state" {
		return timeBucket(m.sessionTime(s), now)
	}

	state := sessionState(s)

	return sessionStates[slices.IndexFunc(sessionStates, func(x struct{ state, label string }) bool { return x.state == state })].label
}

// timeBuckets are Group by Time's headings, newest first, as VS Code's.
var timeBuckets = []string{"Today", "Yesterday", "Last 7 Days", "Last 30 Days", "Older"}

// timeBucket files t under one of timeBuckets by calendar day; a session
// older than the created field is Older.
func timeBucket(t, now time.Time) string {
	if t.IsZero() {
		return "Older"
	}

	y, mo, d := now.Date()
	day := time.Date(y, mo, d, 0, 0, 0, 0, now.Location())

	switch {
	case !t.Before(day):
		return "Today"
	case !t.Before(day.AddDate(0, 0, -1)):
		return "Yesterday"
	case !t.Before(day.AddDate(0, 0, -6)):
		return "Last 7 Days"
	case !t.Before(day.AddDate(0, 0, -29)):
		return "Last 30 Days"
	}

	return "Older"
}

// groupRows are Group by Time's and Group by State's rows: a heading per
// bucket that has sessions (heads), folded like a project, and the sessions
// under it newest first.
func (a *agents) groupRows(m *Model, sessions []proto.Session, q string) []agRow {
	var out []agRow

	now := time.Now()

	for _, b := range m.heads() {
		head := false

		for _, s := range sessions {
			if m.headOf(s, now) != b {
				continue
			}

			if !head {
				out, head = append(out, agRow{kind: agTime, when: b}), true
			}

			if a.collapsed[timeKey(b)] && q == "" {
				continue
			}

			ws := proto.Workspace{Path: s.Workspace}
			if w := m.workspace(s.Workspace); w != nil {
				ws = *w
			}

			out = append(out, agRow{kind: agSession, ws: ws, s: s})
		}
	}

	return out
}

// togglePin pins project id, or unpins it, dropping what is
// not a project now (one closed since, a session id saved back when
// sessions pinned too); Sessions keeps its selection on the row it was on.
func (m *Model) togglePin(id string) tea.Cmd {
	sel := m.ag.selected(m)
	m.ag.kept = nil // asked for: it moves now

	pins := slices.DeleteFunc(append([]string{}, m.st.Pinned...), func(p string) bool { // not nil: null would keep the list saved before
		return p == id || !slices.Contains(m.st.Projects, p)
	})
	if !slices.Contains(m.st.Pinned, id) {
		pins = append(pins, id)
	}

	m.st.Pinned = pins

	if sel != nil {
		m.ag.follow(m, sel)
		m.ag.snap(m) // a pin lifts its project on top
	}

	return do("state.set", map[string]any{"spaces_pinned": pins})
}

// rowAt is the row of rows on line y of the view, -1 on none: the rule, the
// border, past the end.
func (a *agents) rowAt(m *Model, rows []agRow, y int) int {
	if y < 0 {
		return -1
	}

	if s := a.sticky(m, rows); y == 0 && s >= 0 {
		return s
	}

	return a.l.at(y, len(rows))
}

// sticky is the heading drawn over the tree's first line once the tree
// scrolls past it, as VS Code's sticky scroll pins a tree's parents: the
// heading of the row on the line below, -1 when that heading is in view, the
// tree is at its top or too short, or a row drags. The row the heading
// covers scrolls on unseen.
func (a *agents) sticky(m *Model, rows []agRow) int {
	top := a.l.top
	if top == 0 || m.drag != nil || m.bodyH(viewAgents) < 4 || top+1 >= len(rows) {
		return -1
	}

	for i := top + 1; i >= 0; i-- {
		if rows[i].kind == agProject || rows[i].kind == agTime {
			if i >= top { // in view on its own
				return -1
			}

			return i
		}
	}

	return -1
}

// snap scrolls the selection into view.
func (a *agents) snap(m *Model) {
	if a.l.sel < 0 {
		return
	}

	rows := a.rows(m)
	a.l.snap(m.bodyH(viewAgents))

	for a.l.top > 0 && a.l.top == a.l.sel { // not under the sticky heading either
		if a.sticky(m, rows) < 0 {
			break
		}

		a.l.top--
	}
}

// bar is the scrollbar beside line y of Sessions.
func (a *agents) bar(m *Model, y int) (listBar, bool) {
	h := m.bodyH(viewAgents)
	b := listBar{id: "list:agents", row: y, geo: func() vbar {
		return vbar{len(a.rows(m)), h, a.l.top}
	}, to: func(top int) tea.Cmd { a.l.top = top; return nil }}

	g := b.geo()

	return b, g.on() && b.row >= 0 && b.row < g.h
}

// pinLabel is the menu item that pins project id, or unpins it.
func (m *Model) pinLabel(id string) string {
	if slices.Contains(m.st.Pinned, id) {
		return "Unpin Project"
	}

	return "Pin Project"
}

// timeKey is the key in collapsed of a heading of no project (agTime),
// apart from every project path, which is absolute.
func timeKey(bucket string) string { return "time:" + bucket }

// foldKey is the collapsed key of a heading row.
func foldKey(r agRow) string {
	if r.kind == agTime {
		return timeKey(r.when)
	}

	return r.project
}

// collapseAll folds every heading the grouping shows: projects, or times.
func (a *agents) collapseAll(m *Model) tea.Cmd {
	var shut []string // the open ones, over the folded in the order they were listed

	for _, r := range a.rows(m) {
		if (r.kind == agProject || r.kind == agTime) && !r.tail && !r.caption() && !a.collapsed[foldKey(r)] { // what is under the captions is folded already
			shut = append(shut, foldKey(r))
		}
	}

	for _, k := range slices.Backward(shut) {
		a.fold(k, true)
	}

	clear(a.opened)

	return a.saveFolds()
}

// unfold opens heading k: a project goes back to its place in the project
// Sort's order.
func (a *agents) unfold(k string) tea.Cmd {
	a.fold(k, false)

	return a.saveFolds()
}

// saveFolds sends the folded headings to state.json, so a restart keeps
// them shut.
func (a *agents) saveFolds() tea.Cmd {
	folded := append([]string{}, a.folded...) // not nil: null would keep the list saved before

	return do("state.set", map[string]any{"spaces_folded": folded})
}

func agLabel(r agRow) string {
	switch r.kind {
	case agProject:
		if r.project == "" {
			return "other"
		}

		return filepath.Base(r.project)

	case agWorkspace:
		return r.ws.Branch + " " + filepath.Base(r.ws.Path)
	case agTime:
		return r.when
	case agEmpty:
		return plural(r.empty, "worktree") + ", no session"
	case agGap:
		return ""
	case agSub:
		return r.sub.Type + " · " + r.sub.Description
	}

	return r.s.Name + " " + r.s.Title // what it is called, not the agent or program fullName falls back to: every session of it would match
}

// runsAt is session row r's status grouped by Time or State, with no project
// tree to say where it runs: by Time its branch before it; by State since
// when in place of the state its heading says, its place line saying where.
func (m *Model) runsAt(r agRow, status string) string {
	if m.st.Settings.SpGroup == "state" {
		if t := shortAgo(r.s.Updated, time.Now()); t != "" && r.s.Status != "exited" {
			return t
		}

		return status
	}

	return wsName(r.ws) + " · " + status
}

// runsOn is a tip's line of what an agent runs on: "claude-opus-5-5 ·
// medium effort", "" when its agent does not say.
func runsOn(model, effort string) string {
	if effort == "" {
		return model
	}

	return strings.TrimPrefix(model+" · "+effort+" effort", " · ")
}

// shortAgo is how long before now t was, in its largest whole unit: now,
// 12m, 3h, 6d, 5w; "" for no t.
func shortAgo(t, now time.Time) string {
	d := now.Sub(t)

	switch {
	case t.IsZero():
		return ""
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	case d < 7*24*time.Hour:
		return strconv.Itoa(int(d/(24*time.Hour))) + "d"
	}

	return strconv.Itoa(int(d/(7*24*time.Hour))) + "w"
}

// sessionGlyph is herdr's status symbol set: × blocked on a permission or a
// question, ⠋ working (in the accent's blue on a shell command), ✓ done
// (idle, unseen since it finished), ∞ between the runs of a recurring job, ○
// idle, and ✕ for a process that exited with a code; ◌ asleep, nothing
// running until it is opened.
func sessionGlyph(s proto.Session) (string, color.Color) {
	switch {
	case dozing(s):
		return "◌ ", pal.ignored
	case s.Status == "blocked":
		return "× ", pal.errc
	case s.Shell:
		return "⠋ ", pal.accent
	case s.Status == "running":
		return "⠋ ", pal.warn
	case s.Status == "exited":
		return "✕ ", pal.ignored
	case limited(s):
		return "⊘ ", pal.warn
	case watching(s) && !s.Flagged:
		return "∞ ", pal.accent
	case s.Attention:
		return "✓ ", pal.attention
	case s.Flagged:
		return "◆ ", pal.attention
	}

	return "○ ", pal.ok
}

// spinFrames are a working session's braille spinner: unlike ◐, JetBrains
// Mono has every frame, so no terminal draws it from a fallback font of its own.
var spinFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// spinStep is how long a working session's ⠋ holds each frame: a turn a
// second, every spinner on screen in step.
const spinStep = 100 * time.Millisecond

// spinGlyph is glyph g at moment t: ⠋ turned a frame per spinStep, any
// other glyph as it is.
func spinGlyph(g string, t time.Time) string {
	rest, ok := strings.CutPrefix(g, spinFrames[0])
	if !ok {
		return g
	}

	return spinFrames[t.UnixMilli()/spinStep.Milliseconds()%int64(len(spinFrames))] + rest
}

// spin is glyph g of sessions ss as drawn now: ⠋ turns while one of them
// works, with animations on.
func (m *Model) spin(g string, ss ...proto.Session) string {
	if !m.fx.on || !slices.ContainsFunc(ss, works) {
		return g
	}

	return spinGlyph(g, time.Now())
}

// works reports s running for real: an agent by its screen, a plain shell,
// which has no screen to read, only while a program other than the shell is
// in front; a prompt's echo or redraw reads as running for a moment too.
func works(s proto.Session) bool {
	if g, _ := sessionGlyph(s); g != "⠋ " {
		return false
	}

	plain := s.Agent == "shell"

	return !plain || s.Program != "" && !slices.Contains(shells, s.Program)
}

// spinning reports a session whose ⠋ turns: in Sessions or on a plain
// terminal's tab.
func (m *Model) spinning() bool {
	return m.fx.on && slices.ContainsFunc(m.sessions, func(s proto.Session) bool { return s.Agent != termAgent && works(s) })
}

// spinLater sends the next spinMsg while a session works, one at a time, on
// the clock's spinStep boundaries, so no frame is skipped.
func (m *Model) spinLater() tea.Cmd {
	if m.spinWake || !m.spinning() {
		return nil
	}

	m.spinWake = true

	return tea.Every(spinStep, func(time.Time) tea.Msg { return spinMsg{} })
}

// sessionState names what a session's symbol says: blocked, running,
// asleep, exited, limit (stopped at a plan limit), watch (idle between the
// runs of a recurring job), done (finished unseen), flag (flagged by the
// user, asleep or between a job's runs too, so it keeps reminding) or idle.
func sessionState(s proto.Session) string {
	switch {
	case s.Status == "blocked", s.Status == "running", s.Status == "exited":
		return s.Status
	case limited(s):
		return "limit"
	case watching(s) && !s.Flagged:
		return "watch"
	case s.Attention && s.Status != "asleep":
		return "done"
	case s.Flagged:
		return "flag"
	case s.Status == "asleep":
		return s.Status
	}

	return "idle"
}

// dozing reports a session asleep with no flag on it: it steps back, grey,
// and does not keep its project on top. A flagged one keeps reminding.
func dozing(s proto.Session) bool { return s.Status == "asleep" && !s.Flagged }

// watching reports a session between two runs of a recurring job its agent
// set up: each run ends by itself, so its end is no news.
func watching(s proto.Session) bool { return s.Status == "idle" && len(s.Schedules) > 0 }

// limited reports a session whose agent stopped at a plan limit: it waits
// for the limit to reset, or for a move to a profile with room.
func limited(s proto.Session) bool { return s.Status == "idle" && s.HitLimit != nil }

// limitWord is a limited session's status: limit, and when it resets, the
// time within a day, else the date.
func limitWord(s proto.Session, now time.Time) string {
	switch t := s.HitLimit.Resets.Local(); {
	case s.HitLimit.Resets.IsZero():
		return "limit"
	case t.Sub(now) < 24*time.Hour:
		return "limit " + t.Format("15:04")
	default:
		return "limit " + t.Format("Jan 2")
	}
}

// sessionTint is the background session_highlight gives s in its symbol's
// color: waiting for an answer (×) or ended with an error (✕) in the error's,
// finished unseen (✓) in the attention's; nil for any other state. soft is
// the pulse's other shade.
func sessionTint(s proto.Session) (tint, soft color.Color) {
	switch sessionState(s) {
	case "blocked", "exited":
		return pal.blockedBg, pal.blockedSoftBg
	case "limit":
		return pal.limitBg, pal.limitSoftBg
	case "done", "flag":
		return pal.doneBg, pal.doneSoftBg
	}

	return nil, nil
}

// highlight is the background session s's row and tab get: its tint, which
// pulses while the state it came to is one nobody clicked it for yet; nil
// when session_highlight is off or s is on screen.
func (m *Model) highlight(s proto.Session) color.Color {
	tint, soft := sessionTint(s)

	switch {
	case tint == nil, m.st.Settings.SessHi == "off", m.inView(s.ID):
		return nil
	case m.pulses(s) && !m.blinkOn:
		return soft
	}

	return tint
}

// pulses reports a tinted session whose state is news: session_highlight
// pulses ("tint", or the older "blink"), and nobody clicked it since.
func (m *Model) pulses(s proto.Session) bool {
	tint, _ := sessionTint(s)

	return tint != nil && m.st.Settings.SessHi != "steady" && m.st.Settings.SessHi != "off" && m.seen[s.ID] != sessionState(s)
}

// acknowledge marks the states of sessions ids as seen: a click on one, or
// having it on screen, stops its pulse; the tint stays while the state lasts.
func (m *Model) acknowledge(ids ...string) {
	if m.seen == nil {
		m.seen = map[string]string{}
	}

	for _, id := range ids {
		if s := m.session(id); s != nil {
			m.seen[id] = sessionState(*s)
		}
	}
}

// inView reports session id shown right now, in any group on screen.
func (m *Model) inView(id string) (in bool) {
	if !m.tiled() {
		return id == m.sess && m.showsSession()
	}

	m.eachGroup(func() { in = in || id == m.sess && m.showsSession() })

	return in
}

// wantsBlink reports a session whose tint pulses: out of view, or on the
// frame of a group without the keyboard; a plain terminal's tab too.
func (m *Model) wantsBlink() bool {
	return slices.ContainsFunc(m.sessions, func(s proto.Session) bool { return s.Agent != termAgent && m.pulses(s) })
}

// blink starts the blink ticker when a tint wants one and none runs; the
// ticker stops itself when nothing is left to blink.
func (m *Model) blink() tea.Cmd {
	if m.blinking || !m.wantsBlink() {
		return nil
	}

	m.blinking = true

	return blinkTick()
}

func blinkTick() tea.Cmd {
	return tea.Tick(700*time.Millisecond, func(time.Time) tea.Msg { return blinkMsg{} })
}

// sessionRank orders states by how much they want the user: blocked first.
func sessionRank(s proto.Session) int {
	switch {
	case s.Status == "blocked":
		return 0
	case limited(s):
		return 1
	case s.Status == "running":
		return 2
	case watching(s) && !s.Flagged:
		return 4
	case s.Attention, s.Flagged && s.Status != "exited":
		return 3
	case s.Status == "idle":
		return 5
	case s.Status == "asleep":
		return 7
	}

	return 6
}

// groupGlyph is a project's symbol: its most demanding session, · for none.
func groupGlyph(ss []proto.Session) (string, color.Color) {
	if len(ss) == 0 {
		return "· ", pal.ignored
	}

	return sessionGlyph(slices.MinFunc(ss, func(a, b proto.Session) int { return sessionRank(a) - sessionRank(b) }))
}

func (a *agents) lines(m *Model, w, h int) []string {
	rows := a.rows(m)

	// A drag moves no row: the held one's rows fade where they are, and a
	// hairline under the row before the drop slot marks where it would land.
	slot, n := a.dropSlot(m, rows), len(rows)
	from, last := a.held(m, rows)
	a.l.sel = min(a.l.sel, len(rows)-1)
	a.l.top = max(min(a.l.top, n-h), 0)

	hover, mx := m.hoverRow(viewAgents), m.mouseCol(viewAgents)
	a.l.bar = m.barState("list:agents")
	every := m.mainSessions() // their tabs too, which roll up

	usual := map[string]string{} // per project drawn, usualProfile
	rule := false                // the row the drop mark underlines

	draw := func(i, y, rw int) string { // row i on line y
		r := rows[i]
		if r.kind == agGap { // the rule over an open heading, or a blank: before the captions too
			if h := i + 1; h < len(rows) && (rows[h].kind == agProject || rows[h].kind == agTime) && !rows[h].caption() && (!a.collapsed[foldKey(rows[h])] || m.query(viewAgents) != "") {
				return ruleRow(rw, nil)
			}

			return blank(rw)
		}

		bg, base := m.rowColors(viewAgents, i == a.l.sel, y == hover)

		var plus, kill []seg // the + under the pointer, or on the selection while Sessions has the keyboard; a worktree's ✕ on hover only; a project's pin is its own

		pointed := y == hover || i == a.l.sel && m.focused(viewAgents)
		if pointed && r.kind != agSession { // a session's are drawn with its row
			acts := a.actions(m, r, rw)
			if act, ok := hit(acts, mx); ok && y == hover && act.tip != "" {
				m.tip = act.tip
			}

			if n := len(acts); n > 0 && (r.kind == agProject || acts[n-1].g == icClose) { // the right end's: a project's pin is drawn with its row
				if y == hover && r.kind != agProject {
					kill = drawActions(acts[n-1:], mx)
				}

				acts = acts[:n-1]
			}

			plus = drawActions(acts, mx)
		}

		switch r.kind {
		case agTime:
			open := !a.collapsed[timeKey(r.when)]

			var ss []proto.Session

			now := time.Now()
			for _, s := range m.listedSessions() {
				if m.headOf(s, now) == r.when {
					ss = append(ss, s)
				}
			}

			glyph, c := groupGlyph(ss)
			count := func(n int) []seg { return []seg{sg(strconv.Itoa(n)+" ", dim)} }

			var right []seg

			switch {
			case r.caption(): // a dim caption, not one more project
				right = count(len(a.tailProjects(m)))

			case m.st.Settings.SpGroup == "state":
				right = count(len(ss))
			}

			if r.caption() {
				return markedRow(rule, rw, bg, []seg{sg(" "+chevron(open), dim), sg(strings.ToLower(r.when), dim)}, right...)
			}

			return markedRow(rule, rw, bg, []seg{sg(" "+chevron(open), dim), sg(m.spin(glyph, ss...), fg(c)), sg(r.when, base.Bold(true))}, right...)

		case agProject:
			open := !r.closed

			var ss []proto.Session

			for _, s := range every {
				if w := m.workspace(s.Workspace); (w != nil && w.Project == r.project) || (w == nil && r.project == "") {
					ss = append(ss, s)
				}
			}

			glyph, c := groupGlyph(ss)

			if bg == nil && !open { // folded, its sessions cannot show their own
				for _, s := range ss {
					if hl := m.highlight(s); hl != nil {
						bg = hl
						break
					}
				}
			}

			var pin []seg // at its right end, before a folded one's count: lit once pinned, dim under the pointer

			if r.project != "" && (y == hover || slices.Contains(m.st.Pinned, r.project)) {
				pin = []seg{pinSeg(a.projectPin(m, r, rw), mx, y == hover)}
			}

			host := m.hostTag(r.project) // a host's project among this machine's says where it is

			if r.bare { // no fold, no glyph, nothing to bold: a place to start a session in, its name under the projects'
				return markedRow(rule, rw, bg, append(append([]seg{sg("     ", plain), sg(agLabel(r), dim)}, host...), plus...), pin...)
			}

			chev := sg(" "+chevron(open), dim)
			if y == hover && mx >= 0 && mx < ansi.StringWidth(chev.s) { // the fold's button, raised as the pin's: the rest of the row opens its checkout
				chev = sgOwn(chev.s, rowButtonHot())
			}

			nameSt := base.Bold(open) // folded, a step under the open ones
			if bg == nil && len(ss) > 0 && !slices.ContainsFunc(ss, func(s proto.Session) bool { return !dozing(s) }) {
				nameSt = dim // nothing awake in it: it steps back with its sessions
			}

			left := append([]seg{chev, sg(m.spin(glyph, ss...), fg(c)), sg(agLabel(r), nameSt)}, host...)
			if r.merged() {
				left = append(append(left, sg("  ", plain)), m.wsSegs(r.ws, base)...)
			}

			if !open { // how many it hides, as bareHead's strip counts
				return markedRow(rule, rw, bg, append(left, plus...), append(pin, sg(strconv.Itoa(len(ss))+" ", dim))...)
			}

			if profile := m.headProfile(r, rw); profile.s != "" {
				if pin == nil { // the profiles line up, pinned or not
					pin = []seg{sg("   ", plain)}
				}

				pin = append([]seg{profile}, pin...)
			}

			return markedRow(rule, rw, bg, append(left, plus...), pin...)

		case agEmpty:
			return markedRow(rule, rw, bg, []seg{sg("   "+chevron(!r.closed)+agLabel(r), fg(pal.ignored))})

		case agWorkspace:
			left := []seg{sg("   ", plain)}
			if r.child { // on the tree's guides, as a session of the one it hangs under
				left = append(left, sg(r.indent+ifElse(moreSessions(rows, i), "├─ ", "└─ "), fg(pal.panelBorder)))
			}

			left = append(left, m.wsSegs(r.ws, base)...)

			return markedRow(rule, rw, bg, append(left, plus...), kill...)

		case agPlace: // under its session's name, on the tree's guide while sessions follow
			guide := "   "
			if moreSessions(rows, i) {
				guide = "│  "
			}

			segs := []seg{sg("   "+r.indent+guide+"  ", dim), sg(wtGlyph(r.ws).s()+" "+wsName(r.ws), fg(m.wtColor(r.ws)))}
			if r.ws.Project != "" {
				segs = append(segs, sg(" · "+filepath.Base(r.ws.Project), dim))
			}

			return markedRow(rule, rw, bg, segs)

		case agSub: // under its session's glyph, on the tree's guide while sessions follow
			guide := "   "
			if moreSessions(rows, i) {
				guide = "│  "
			}

			if y == hover { // a label the row cuts, whole, over what it runs on
				tip := runsOn(r.sub.Model, r.sub.Effort)
				if !r.job && r.sub.Agent == "" { // a subagent runs in its session's profile, an agent of its own in its own
					tip = m.harnessOf(&r.s) + "\n" + tip
				}

				if label := agLabel(r); 8+ansi.StringWidth(r.indent+label) > rw {
					tip = label + "\n" + tip
				}

				if tip = strings.Trim(tip, "\n"); tip != "" {
					m.tip = tip
				}
			}

			mark := "↪ "
			if r.job {
				mark = "∞ "
			}

			return markedRow(rule, rw, bg, []seg{sg("   "+r.indent+guide+mark, dim), sg(r.sub.Type, base), sg(" · "+r.sub.Description, dim)})
		}
		// herdr's tree: sessions hang off their branch, the last one on └─.
		conn := "├─ "
		if !moreSessions(rows, i) {
			conn = "└─ "
		}

		conn = r.indent + conn
		if m.flat() { // one list under its project: no worktree to hang off
			conn = "  "
		}
		// The row under the pointer ends in its ✕; no other row draws buttons.
		var acts []rowAction
		if y == hover {
			acts = a.actions(m, r, rw)
		}

		btn, onButton := hit(acts, mx)

		gutter := sg("   ", plain)

		glyph, c := groupGlyph([]proto.Session{r.s})

		// The session on screen: the accent's bar in the gutter's first cell
		// and its name on a plate in the accent, as a status that needs you
		// sits on its own, so it reads at a glance among the tinted rows. One
		// that needs you has its name bold, its row in the soft shade of its
		// tint and its status on a plate in its symbol's color, bold on the
		// pulse's beat; one asleep steps back, its name dimmed, the rest in
		// the ignored grey. The selection and the row under the pointer keep
		// their own colors.
		tint, soft := sessionTint(r.s)
		needs := tint != nil && m.st.Settings.SessHi != "off"
		quiet := dozing(r.s) && bg == nil

		nameSt, lead := base, []seg{gutter}

		switch {
		case m.sess == r.s.ID:
			nameSt = nameSt.Foreground(pal.headerAccent).Bold(true)
			gutter.s = "  " // the bar takes the gutter's first cell
			lead = []seg{sg("▎", fg(pal.headerAccent)), gutter}

		case needs:
			nameSt = nameSt.Bold(true)
		case quiet:
			nameSt = dim
		}

		if needs && bg == nil {
			bg = soft
		}

		status, statusSt := r.s.Status, dim
		switch state := sessionState(r.s); {
		case state == "blocked":
			status = "input"
		case state == "limit":
			status = limitWord(r.s, time.Now())
		case state == "done", state == "watch", state == "flag":
			status = state
		case r.s.Status == "exited":
			status = fmt.Sprintf("exit %d", r.s.ExitCode)
		case r.s.Shell:
			status = "shell"
		case (state == "idle" || state == "asleep") && !r.s.Updated.IsZero(): // its glyph says which: since when
			status = shortAgo(r.s.Updated, time.Now())
		}

		switch {
		case needs:
			statusSt = fg(c).Bold(m.pulses(r.s) && m.blinkOn)
		case r.s.Status == "running":
			statusSt = fg(c)
		case quiet:
			statusSt = fg(pal.ignored)
		}

		if to := m.carrying[r.s.ID]; to != "" { // asleep as it goes, it says where
			status, statusSt = "→ "+to, fg(pal.warn)
		}

		word := status // what the plate holds, before where it runs and its profile

		if !m.byWorkspace() { // no project tree to say where it runs
			status = m.runsAt(r, status)
		}

		// The profile it runs in, before its status, where the project's
		// heading does not say it: one other than its usual; with no project
		// tree, one off its agent's default. Its tip names it on every row.
		if _, ok := usual[r.project]; !ok && m.byWorkspace() {
			usual[r.project] = m.usualProfile(r.project)
		}

		profile := ""
		if p := m.profileOf(&r.s); r.s.Conversation != nil && p != usual[r.project] {
			profile = cmp.Or(p, "default")
		}

		// A name the row cuts shows whole in a tip, over the model its agent runs on.
		g, right := m.spin(glyph, r.s), " "+status+" "

		// A permission mode other than its profile's goes before its status;
		// not bypass, which the user knows they started.
		pre := ""
		if r.s.Mode != "" && r.s.Mode != "bypass" {
			pre = " " + r.s.Mode + " ·"
		}

		var plate string
		if needs && strings.HasSuffix(status, word) { // grouped by State its status is a time: no plate
			plate = " " + word + " "
			right = " " + strings.TrimSuffix(status, word) + plate + " "
		}

		chip := m.profileSeg(profile, rw, ansi.StringWidth(pre+right))
		if quiet {
			chip.st = fg(pal.ignored)
		}

		chipW := ansi.StringWidth(chip.s)

		if y == hover {
			right, kill = strings.TrimSuffix(right, " "), drawActions(acts, mx)
		}

		if onButton {
			m.tip = btn.tip
		}

		if y == hover && !onButton {
			tip := m.harnessOf(&r.s) + "\n" + runsOn(r.s.Model, r.s.Effort)
			if limited(r.s) {
				tip += "\n" + r.s.HitLimit.Message
			}

			if full := fullName(r.s); 3+chipW+ansi.StringWidth(conn+g+full+pre+right) > rw {
				tip = full + "\n" + tip
			}

			if tip = strings.Trim(tip, "\n"); tip != "" {
				m.tip = tip
			}
		}

		on := m.sess == r.s.ID
		nameplate := fg(pal.buttonFg).Background(pal.buttonBg).Bold(true)

		name := m.fx.segs("sess:"+r.s.ID, fullName(r.s), ifElse(on, nameplate, nameSt))
		if on {
			for i := range name {
				name[i].ownBg = true
			}

			name = append(append([]seg{sgOwn(" ", nameplate)}, name...), sgOwn(" ", nameplate))
		}

		left := append(append(lead, sg(conn, fg(pal.panelBorder)), sg(g, fg(c))), name...)

		// The host it runs on, with no machine heading over it to say it,
		// before all that says where; its status has its own space before it.
		var mark []seg
		if !m.byWorkspace() {
			mark = m.hostMark(r.s.ID)
		}

		if mark != nil { // apart from a name its row fills to the edge
			mark[0].s = " " + strings.TrimSuffix(mark[0].s, " ")
		}

		// By Time its branch gives way to the name: cut to leave the name 12
		// cells, or all it needs, gone when under 6 cells would show of it.
		if branch := wsName(r.ws); !m.byWorkspace() && branch != "" && strings.HasPrefix(right, " "+branch+" · ") {
			rest := strings.TrimPrefix(right, " "+branch+" · ")
			room := rw - 3 - min(12, ansi.StringWidth(sessionName(r.s))+2) - chipW - segsWidth(mark) - ansi.StringWidth(conn+g+pre+" · "+rest)

			right = " " + rest
			if room >= min(6, ansi.StringWidth(branch)) {
				right = " " + ansi.Truncate(branch, room, "…") + " · " + rest
			}
		}

		// Grouped by Project, its worktree's last path segment before its
		// status, cut to 20 cells or to what leaves the name 12, gone under 6.
		var where []seg

		if m.flat() && r.ws.Path != "" {
			lead := " " + wtGlyph(r.ws).s() + " "
			name := wsName(r.ws)
			room := min(20, rw-3-12-chipW-segsWidth(mark)-ansi.StringWidth(conn+g+lead+pre+right)) // the gutter, the name's 12

			if room >= 6 {
				where = []seg{sg(lead+ansi.Truncate(name[strings.LastIndex(name, "/")+1:], room, "…"), fg(m.wtColor(r.ws)))}
			}
		}

		ends := append(append(make([]seg, 0, 8), mark...), where...)
		if chip.s != "" {
			ends = append(ends, chip)
		}

		if pre != "" {
			ends = append(ends, sg(pre, dim))
		}

		if at := strings.LastIndex(right, plate); plate != "" {
			ends = append(ends, sg(right[:at], dim), sg(plate, statusSt.Reverse(true)), sg(right[at+len(plate):], dim))
		} else {
			ends = append(ends, sg(right, statusSt))
		}

		ends = append(ends, kill...)

		return markedRow(rule, rw, bg, left, ends...)
	}

	stick := a.sticky(m, rows)

	return a.l.render(w, h, n, func(i, rw int) string {
		y, j := i-a.l.top, i
		rule = j+1 == slot

		switch {
		case i == a.l.top && stick >= 0:
			return draw(stick, y, rw)
		case j+1 == slot && rows[j].kind == agGap: // the gap between projects, as a rule in the accent
			return markedRule(rw, nil, "─", fg(pal.accent))
		case j >= from && j <= last: // the place it was picked up from, faded with a dashed edge
			return renderText(dim, "╎"+ansi.Cut(ansi.Strip(draw(j, y, rw)), 1, rw))
		}

		return draw(j, y, rw)
	})
}

// resumeGrace is how long after a reconnect a session going to work is its
// agent coming back, the daemon's startGrace.
const resumeGrace = 30 * time.Second

// unfoldRunning opens the folded projects where a session went to work since
// list prev: what an agent does shows. Only the change opens one, so a
// project folded again while its agent works stays shut; a session prev
// misses, as every one is on start, opens nothing; nor do the agents a
// restarted daemon resumes, running as they come back (resumeGrace). A
// project opened in place under bareHead is on top once awake, and shut
// when it sleeps again. A project whose last session prev had and the list
// lacks is picked, so it stays on top for pickFor.
func (a *agents) unfoldRunning(m *Model, prev []proto.Session) tea.Cmd {
	for _, s := range m.mainSessions() { // a session that wakes, not a pick: those expire
		if p := m.projectOf(s.Workspace); !dozing(s) || s.ID == m.sess {
			delete(a.picked, p)

			if a.top(m, p) { // held under bareHead, it stays open there
				delete(a.opened, p)
			}
		}
	}

	busy := m.busyProjects()
	for _, s := range prev {
		if p := m.projectOf(s.Workspace); s.Agent != termAgent && !busy[p] {
			a.pick(p) // its last session closed: it stays on top for pickFor
		}
	}

	if time.Since(m.reconnAt) < resumeGrace {
		return nil
	}

	var saved tea.Cmd

	for _, s := range m.mainSessions() {
		i := slices.IndexFunc(prev, func(o proto.Session) bool { return o.ID == s.ID })
		if s.Status != "running" || i < 0 || prev[i].Status == "running" {
			continue
		}

		if p := m.projectOf(s.Workspace); a.collapsed[p] {
			saved = tea.Batch(saved, a.unfold(p))
		}
	}

	return saved
}

// reveal selects workspace path's row, its project on top (lifted, or opened
// in place under bareHead), its caption shut, as a click on it would: whatever
// switches the workspace shows where it went. A selection already inside
// that workspace, a clicked session, stays.
func (a *agents) reveal(m *Model, path string) tea.Cmd {
	if r := a.selected(m); r != nil && r.kind != agProject && r.ws.Path == path {
		return nil
	}

	var saved tea.Cmd

	w := m.workspace(path)
	if w != nil && !a.top(m, w.Project) {
		saved = a.lift(m, w.Project)

		if a.collapsed[timeKey(bareHead)] { // nowhere to show it in the order held
			a.kept = nil
		}

		if a.top(m, w.Project) { // else held in place under it
			a.fold(timeKey(bareHead), true) // the caption it came from shuts
			saved = tea.Batch(saved, a.saveFolds())
		}
	} else if w != nil {
		delete(a.opened, w.Project) // on top now: shut when it sinks again
	}

	rows := a.rows(m)

	i := slices.IndexFunc(rows, func(r agRow) bool { return r.shows(path) })
	if i < 0 && w != nil { // a pinned project folded in place: its heading
		i = slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == w.Project })
	}

	if i >= 0 {
		a.l.sel = i
		a.snap(m)
	}

	return saved
}

// selected is the highlighted row, nil when nothing is selected.
func (a *agents) selected(m *Model) *agRow {
	if rows := a.rows(m); a.l.sel >= 0 && a.l.sel < len(rows) && !rows[a.l.sel].inert() {
		return &rows[a.l.sel]
	}

	return nil
}

// same reports o the row r was before the rows changed: a session's under
// any heading, as Group by Time moves it.
func (r agRow) same(o agRow) bool {
	if r.kind == agSession {
		return o.kind == agSession && o.s.ID == r.s.ID
	}

	return o.kind == r.kind && o.project == r.project && (o.ws.Path == r.ws.Path || r.kind == agProject) && o.when == r.when // a heading holds its checkout only open
}

// follow keeps the selection on row r, the one selected before the rows
// changed: sorted by Updated, a session that changes moves up the list, and
// the highlight goes with it rather than onto whatever took its place. A row
// gone into its project, one asleep under bareHead, leaves it on the project.
func (a *agents) follow(m *Model, r *agRow) {
	if r == nil {
		return
	}

	rows := a.rows(m)

	i := slices.IndexFunc(rows, r.same)
	if i < 0 && r.kind != agProject {
		i = slices.IndexFunc(rows, func(o agRow) bool { return o.kind == agProject && o.project == r.project })
	}

	if i >= 0 {
		a.l.sel = i
	}
}

// step moves the selection by d rows and walks on over the blank separators
// one row at a time, so ↑↓ and a page never park on one. A walk that meets the
// end of the list turns back: with every project folded, the padding that
// pins them down opens the list.
func (a *agents) step(m *Model, rows []agRow, d int) {
	n, s := len(rows), min(max(d, -1), 1)
	if n == 0 {
		return
	}

	if a.l.sel < 0 { // none selected yet: the first
		a.l.sel = 0
	} else {
		a.l.sel = max(0, min(n-1, a.l.sel+d))
	}

	for a.l.sel < n && rows[a.l.sel].inert() {
		if (s < 0 && a.l.sel == 0) || (s > 0 && a.l.sel == n-1) {
			s = -s
		}

		a.l.sel = max(0, min(n-1, a.l.sel+s))
	}

	a.snap(m) // wherever it landed
}

func (a *agents) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	rows := a.rows(m)
	h, n := m.bodyH(viewAgents), len(rows)

	var r *agRow
	if a.l.sel >= 0 && a.l.sel < n && !rows[a.l.sel].inert() {
		r = &rows[a.l.sel]
	}

	switch k.String() {
	case "up", "k":
		a.step(m, rows, -1)
	case "down", "j":
		a.step(m, rows, 1)
	case "pgup":
		a.step(m, rows, -h)
	case "pgdown":
		a.step(m, rows, h)
	case "alt+up", "alt+down":
		d := map[bool]int{true: -1, false: 1}[k.String() == "alt+up"]

		if r != nil && r.kind == agSession {
			return a.shiftSession(m, r.s.ID, d)
		}

		if r != nil && r.kind == agWorkspace {
			return a.shiftWorkspace(m, r.ws.Path, d)
		}

		if r != nil && r.project != "" {
			return a.shiftProject(m, r.project, d)
		}

	case "g", "home":
		a.step(m, rows, -n)
	case "G", "end":
		a.step(m, rows, n)
	case "enter", "space", "l":
		if r != nil && r.merged() && k.String() == "enter" { // its checkout's row's ⏎; space and l fold
			return a.activate(m, &agRow{kind: agWorkspace, project: r.project, ws: r.ws})
		}

		return a.activate(m, r)

	case "n":
		return a.newSession(m, r)
	case "w":
		return a.newWorktree(m, r)
	case "a":
		return m.addProjectPrompt()
	case "R":
		if r != nil && r.kind == agSession {
			return m.renameSession(r.s.ID)
		}

	case "p":
		if r != nil && r.kind == agProject && r.project != "" { // the whole project
			return m.togglePin(r.project)
		}

	case "x", "d", "delete":
		return a.remove(m, r)
	case "z":
		if r != nil && r.kind == agSession {
			return m.sleepSession(r.s.ID)
		}

	case "f":
		if r != nil && r.kind == agSession {
			return m.flagSession(r.s.ID)
		}

	case "r":
		return tea.Batch(loadState(), loadWorkspaces(), loadSessions())
	case "/":
		return m.startFilter(viewAgents)
	case "m":
		return a.menu(m, 0, h/2)
	case "o":
		return a.viewMenu(m, 0, h/2)
	}

	return nil
}

func (a *agents) activate(m *Model, r *agRow) tea.Cmd {
	if r == nil {
		return nil
	}

	if wts := m.worktreesOf(r.project); r.bare && len(wts) > 0 { // nothing to unfold: its checkout, as a click on it
		return a.activate(m, &agRow{kind: agWorkspace, project: r.project, ws: *m.workspace(wts[0])})
	}

	switch r.kind {
	case agProject, agTime:
		var saved tea.Cmd

		k := foldKey(*r)
		switch {
		case r.tail && r.closed && (!a.collapsed[k] || !a.ranks(m)[rankKey{agProject, k}].awake): // asleep under bareHead: it opens in place
			saved = a.openInPlace(k)
		case r.tail && !r.closed:
			delete(a.opened, k)
		case a.collapsed[k]:
			saved = a.unfold(k)
		default:
			a.fold(k, true)
			delete(a.opened, k) // opened in place before it woke: it goes under bareHead shut
			saved = a.saveFolds()
		}

		a.follow(m, r) // a folded project goes under bareHead, an unfolded one back on top
		a.snap(m)

		return saved

	case agEmpty:
		if a.opened == nil {
			a.opened = map[string]bool{}
		}

		a.opened[emptyKey(r.project)] = r.closed

	case agWorkspace:
		a.unfilter(m)
		return tea.Batch(m.switchWorkspace(r.ws.Path), m.refreshGit(), m.fetchScreen())

	case agSession: // the one on screen too: it keeps its tab and takes the keyboard, as VS Code's open file does
		a.unfilter(m)
		opened := m.openSession(r.s.ID)
		a.follow(m, r) // on screen, an asleep one's project goes on top

		return opened
	}

	return nil
}

// click is a click on row r at column x: a project heading folds on its
// chevron only; elsewhere it switches to the worktree it holds, else its
// first, and the project in view stays on the worktree it shows.
func (a *agents) click(m *Model, r *agRow, x int) tea.Cmd {
	if r == nil || r.kind != agProject || r.bare || x < ansi.StringWidth(" "+chevron(true)) {
		return a.activate(m, r)
	}

	if r.merged() && m.projectOf(m.ws) != r.project {
		return a.activate(m, &agRow{kind: agWorkspace, project: r.project, ws: r.ws})
	}

	if wts := m.worktreesOf(r.project); len(wts) > 0 && m.projectOf(m.ws) != r.project {
		return a.activate(m, &agRow{kind: agWorkspace, project: r.project, ws: *m.workspace(wts[0])})
	}

	a.unfilter(m) // the project in view, found

	return nil
}

// unfilter clears the filter once a row it found is opened or switched to:
// what it looked for is found, and the whole tree is back on that row.
func (a *agents) unfilter(m *Model) {
	if m.filters[viewAgents].on {
		m.clearFilter(viewAgents)
	}
}

// workspaceFor picks the workspace a new session from row r goes into: a
// worktree's or a session's own, a project heading's that holds its
// checkout, else the one in view.
func (m *Model) workspaceFor(r *agRow) string {
	if r == nil || r.kind != agWorkspace && r.kind != agSession && !r.merged() {
		return m.ws
	}

	return r.ws.Path
}

// asksWorktree reports row r a project's with more than one worktree to pick
// from: its heading, or the one its empty worktrees are in.
func (m *Model) asksWorktree(r *agRow) bool {
	if r == nil || r.project == "" || r.kind != agProject && r.kind != agEmpty {
		return false
	}

	return !r.merged() || len(m.worktreesOf(r.project)) > 1
}

// newSession is n and a row's +: a project asks which of its worktrees, or a
// new one, the session goes into; any other row, and a project heading that
// holds its only worktree, asks only for the harness.
func (a *agents) newSession(m *Model, r *agRow) tea.Cmd {
	if m.asksWorktree(r) {
		return m.worktreePicker(r.project, false)
	}

	return m.harnessPicker(m.workspaceFor(r))
}

// resume is the header's Resume: in row r's worktree, as newSession's; a
// project asks which of its worktrees.
func (a *agents) resume(m *Model, r *agRow) tea.Cmd {
	if m.asksWorktree(r) {
		return m.worktreePicker(r.project, true)
	}

	return m.resumePicker(m.workspaceFor(r))
}

// worktreePicker asks which of project's worktrees a new session goes into,
// or a new one, then which harness it runs. With resume it asks where
// Resume runs (resumePicker), offering no new one: it would have nothing to
// resume.
func (m *Model) worktreePicker(project string, resume bool) tea.Cmd {
	title, then := "New session in ", (*Model).harnessPicker
	items := []item{{label: "New Worktree…", run: func(m *Model) tea.Cmd {
		m.promptWorktree(project, git.RandomBranch(), true)

		return nil
	}}}

	if resume {
		title, then, items = "Resume in ", (*Model).resumePicker, nil
	}

	for _, w := range m.wss {
		if w.Project != project {
			continue
		}

		path := w.Path
		items = append(items, item{
			label: wtGlyph(w).s() + " " + wsName(w), hint: plural(m.sessionCount(path), "session"),
			run: func(m *Model) tea.Cmd { return then(m, path) },
		})
	}

	m.modal = newPicker(title+filepath.Base(project), items)

	return nil
}

// harnessPicker asks what a new session in ws runs: an installed agent, or
// a terminal, the shell a tab opens. The session ends when it exits. An
// agent with profiles asks for the profile next.
func (m *Model) harnessPicker(ws string) tea.Cmd {
	host, _ := proto.SplitHost(ws)

	return m.harnessPickerOn(ws, host)
}

// harnessPickerOn is harnessPicker with the session on host, "" for this
// machine: in ws's place there (wsOn). With hosts reached, the machines are
// the picker's tabs, ws's own picked first.
func (m *Model) harnessPickerOn(ws, host string) tea.Cmd {
	var items []item

	wsHost, _ := proto.SplitHost(ws)
	start := func(name string) func(m *Model) tea.Cmd {
		return func(m *Model) tea.Cmd {
			if host != wsHost {
				return m.startOn(ws, host, name, nil) // a profile here names a config on this machine
			}

			if name != "shell" && wsHost == "" && m.profilePicker(ws, name, nil) { // a host's session runs with its own config
				return nil
			}

			return m.newSession(ws, name, nil) // the daemon picks the shell
		}
	}

	for _, name := range m.harnesses() {
		items = append(items, item{label: name, hint: strings.Join(m.st.Agents[name], " "), run: start(name)})
	}

	items = append(items, item{label: "terminal", hint: cmp.Or(m.st.Settings.Shell, strings.Join(m.st.Agents["shell"], " ")), run: start("shell")})

	// The harnesses of the newest sessions come first, under their own
	// heading, as quick open lists the files opened last: a plain terminal
	// too, which the picker offers as well.
	ss := slices.DeleteFunc(slices.Clone(m.sessions), func(s proto.Session) bool { return s.Agent == termAgent })
	slices.SortStableFunc(ss, func(a, b proto.Session) int { return b.Created.Compare(a.Created) })

	var recent []item

	for _, s := range ss {
		i := slices.IndexFunc(items, func(it item) bool { return it.label == s.Agent || s.Agent == "shell" && it.label == "terminal" })
		if i >= 0 && len(recent) < 3 {
			recent = append(recent, items[i])
			items = slices.Delete(items, i, i+1)
		}
	}

	if len(recent) > 0 && len(items) > 0 { // headings only when both groups hold some
		for i := range recent {
			recent[i].group = recentGroup
		}

		for i := range items {
			items[i].group = "harnesses"
		}
	}

	items = append(recent, items...)

	m.modal = newPicker("New session in "+filepath.Base(ws), items)

	tabs, hosts := m.machineTabs()
	if len(tabs) > 1 {
		_, note := m.wsOn(ws, host)
		m.modal.tabs, m.modal.tab = tabs, max(slices.Index(hosts, host), 0)
		m.modal.note = filepath.Base(ws) + ifElse(note == "", "", " · "+note)
		m.modal.setTab = func(m *Model, i int) tea.Cmd { return m.harnessPickerOn(ws, hosts[i]) }
	}

	return nil
}

// resumePicker is a worktree's Resume: a session in ws runs an installed
// agent's resumeCmd. It asks which agent when more than one can, then, as a
// new session does, the profile, whose config holds the conversations.
func (m *Model) resumePicker(ws string) tea.Cmd {
	var items []item

	for _, name := range m.harnesses() {
		cmd := m.resumeCmd(name)
		if cmd == nil {
			continue
		}

		items = append(items, item{label: name, hint: strings.Join(cmd, " "), run: func(m *Model) tea.Cmd {
			if host, _ := proto.SplitHost(ws); host == "" && m.profilePicker(ws, name, cmd) {
				return nil
			}

			return m.newSession(ws, name, cmd)
		}})
	}

	switch len(items) {
	case 0:
		return flash("no installed agent can resume", true)
	case 1:
		return items[0].run(m)
	}

	m.modal = newPicker("Resume in "+filepath.Base(ws), items)

	return nil
}

// resumeCmd is what Resume runs for agent: its [resume_id] without the id,
// claude's picker of the directory's conversations, else its [resume], which
// continues the last one. Nil when it has neither.
func (m *Model) resumeCmd(agent string) []string {
	if t := m.st.ResumeID[agent]; len(t) > 0 {
		return slices.DeleteFunc(slices.Clone(t), func(a string) bool { return a == "{id}" })
	}

	return m.st.Resume[agent]
}

// profilePicker asks which profile a new session of agent in ws runs with:
// its default, which sets nothing, its [profiles], then each config pando saw
// it run in that none of them sets. The session runs cmd, nil for the agent's
// preset. It reports whether there was a choice.
func (m *Model) profilePicker(ws, agent string, cmd []string) bool {
	profiles := m.profiles(agent)
	if len(profiles) == 1 {
		return false
	}

	shown := cmd
	if shown == nil {
		shown = m.st.Agents[agent]
	}

	m.modal = m.profileModal(agent+" profile", agent, ws, shown, profiles, func(p profile) func(*Model) tea.Cmd {
		return func(m *Model) tea.Cmd { return m.spawn(ws, agent, cmd, "", p.env) }
	})

	return true
}

// profileModal is a picker of agent's profiles, each run with cmd in dir:
// a profile is a block of rows as Usage's wide layout draws its account
// (roomRows), a blank between two, the footer what the selected one runs
// where (runLine), and the one new sessions start with (State.Active) is
// marked ● and selected.
func (m *Model) profileModal(title, agent, dir string, cmd []string, profiles []profile, run func(profile) func(*Model) tea.Cmd) *modal {
	nameW, labelW, detailW := 0, 0, 0
	accounts := make([]proto.Account, len(profiles))
	active := m.activeEnv(agent)
	items := make([]item, len(profiles))

	for i, p := range profiles {
		accounts[i], _ = m.spends(agent, p.env)
		nameW = max(nameW, strWidth(p.name), strWidth(accounts[i].Plan), strWidth(staleWord(accounts[i])))

		for _, win := range roomWindows(accounts[i : i+1]) {
			l, _ := windowLimit(accounts[i].Limits, win)
			labelW = max(labelW, strWidth(limitLabel(l)))
		}

		items[i] = item{label: p.name, detail: runLine(dir, p.env, cmd), lead: slices.Equal(active, p.env), run: run(p)}
		detailW = max(detailW, ansi.StringWidth(items[i].detail))
	}

	// What a row takes besides its meter: the frame and the blanks the picker
	// puts at both ends and before its right, "● name  ", the label and
	// "93%   2d 17h".
	frame := 2 + 3 + 2 + nameW + 2 + labelW + 1 + 13

	md := newPicker(title, items)
	md.foot, md.fit, md.w = true, true, max(detailW+4, frame+pickMeter) // what runs is not cut
	md.refilter()                                                       // without the detail row newPicker put under the selection: the box keeps the rows it is first measured with

	_, _, w, _, _ := md.rect(m)

	for i, p := range profiles {
		rows := roomRows(accounts[i], p.name, items[i].lead, nameW, labelW, max(w-frame, 3))
		items[i].segs, items[i].right = rows[0][0], rows[0][1]

		for _, r := range rows[1:] {
			items[i].more = append(items[i].more, item{segs: r[0], right: r[1]})
		}
	}

	md.input.Placeholder = "filter"

	md.refilter() // the rows again, with their meters and the detail in the footer

	return md
}

// runLine is what a session runs where, as a shell prompt reads it, dim but
// for what tells profiles apart, the settings in the accent color:
// "~/src/app ❯ CLAUDE_CONFIG_DIR=~/.claude-work claude".
func runLine(dir string, env, cmd []string) string {
	home, _ := os.UserHomeDir()
	short := func(s string) string {
		if home == "" {
			return s
		}

		return strings.ReplaceAll(s, home+"/", "~/")
	}

	line := dim.Render(short(dir) + " ❯ ")
	if len(env) > 0 {
		line += fg(pal.headerAccent).Render(short(strings.Join(env, " "))) + dim.Render(" ")
	}

	return line + dim.Render(strings.Join(cmd, " "))
}

// profile is one config a session of an agent can run in: what it sets, and
// what a row says of it.
type profile struct {
	name, hint string
	env        []string
}

// profiles are the configs a session of agent can run in: its default, which
// sets nothing, its [profiles], then each config pando saw it run in that
// none of them sets.
func (m *Model) profiles(agent string) []profile {
	out := []profile{{name: "default", hint: strings.Join(m.st.Agents[agent], " ")}}

	named := m.st.Settings.Profiles[agent]
	for _, name := range slices.Sorted(maps.Keys(named)) {
		env := homeEnv(named[name])
		out = append(out, profile{name: name, hint: strings.Join(named[name], " "), env: env})
	}

	for _, env := range m.st.Seen[agent] {
		if !slices.ContainsFunc(out, func(p profile) bool { return slices.Equal(p.env, env) }) {
			_, dir, _ := strings.Cut(env[0], "=")
			name := proto.ConfigName(agent, dir, profileNames(out))

			out = append(out, profile{name: name, hint: "seen", env: env})
		}
	}

	return out
}

// profileNames are the names profiles go by.
func profileNames(profiles []profile) []string {
	names := make([]string, len(profiles))
	for i, p := range profiles {
		names[i] = p.name
	}

	return names
}

// canMove reports a session whose agent can continue its conversation in
// another profile: the daemon knows which conversation it has open and how
// to continue that one, and its agent has more than one config.
func (m *Model) canMove(s *proto.Session) bool {
	if s == nil {
		return false
	}

	// A profile names a config on this machine: a host's session runs with
	// its own there.
	if host, _ := proto.SplitHost(s.ID); host != "" {
		return false
	}

	return s.Conversation != nil && len(m.st.ResumeID[s.Conversation.Agent]) > 0 && len(m.profiles(s.Conversation.Agent)) > 1
}

// runsWith is the config session s's agent runs in, sorted: what the
// session's own env holds of the variables its agent's profiles and keys
// set, as the profile it was started or moved with left them. An agent
// started in a shell has none there, only the config its conversation is in.
func runsWith(s *proto.Session, profiles []profile, keys []string) []string {
	keys = slices.Clone(keys)

	for _, p := range profiles {
		for _, kv := range p.env {
			k, _, _ := strings.Cut(kv, "=")
			keys = append(keys, k)
		}
	}

	now := slices.DeleteFunc(slices.Clone(s.Env), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return !slices.Contains(keys, k)
	})
	if len(now) == 0 && s.Conversation != nil {
		now = slices.Clone(s.Conversation.Env)
	}

	slices.Sort(now)

	return now
}

// profileOf names the profile session s's agent runs in, none for its
// default or an agent with no other; a config no profile names goes by its
// directory, as in Usage. Every frame asks: the answer is kept until state or
// sessions come again.
func (m *Model) profileOf(s *proto.Session) string {
	if s == nil || s.Conversation == nil {
		return ""
	}

	if p, ok := m.profileOn[s.ID]; ok {
		return p
	}

	if m.profileOn == nil {
		m.profileOn = map[string]string{}
	}

	p := m.runsIn(s)
	m.profileOn[s.ID] = p

	return p
}

// harnessOf is a tip's line of the agent session s runs and the profile it
// runs in, "claude · work", its agent's own by its name, "claude · default";
// "" for a session that runs none.
func (m *Model) harnessOf(s *proto.Session) string {
	if s.Conversation == nil {
		return ""
	}

	agent := s.Conversation.Agent

	return agent + " · " + cmp.Or(m.profileOf(s), "default")
}

// usualProfile is the profile most of project's agent sessions run in, as
// profileOf names it: its heading says it, a session's row only another.
func (m *Model) usualProfile(project string) string {
	counts := map[string]int{}

	for i := range m.sessions {
		if s := &m.sessions[i]; s.Conversation != nil && m.projectOf(s.Workspace) == project {
			counts[m.profileOf(s)]++
		}
	}

	usual := ""
	for name, n := range counts { // as many in two: the default, else by name
		if n > counts[usual] || n == counts[usual] && name < usual {
			usual = name
		}
	}

	return usual
}

// profileSeg is profile name on a row w cells wide, dimmed, in a column that
// ends before what stands right of it, right cells wide, and clear of a
// status plate. Its first letter with profile_initial or where the whole
// would leave a name under 12 cells; nothing for no name.
func (m *Model) profileSeg(name string, w, right int) seg {
	if name == "" {
		return seg{}
	}

	if m.st.Settings.Initial || w < 30+ansi.StringWidth(name) { // 30: the gutter, a connector, the glyph, a blank, a name's 12, a status's 9
		name = string([]rune(cmp.Or(strings.TrimLeft(name, "."), name))[:1])
	}

	return sg(" "+name+blank(max(10-right, 0)), dim) // 10: an input plate and a blank either side, one more
}

// headProfile is open project heading r's usualProfile on a row w cells
// wide, over its sessions' own, before its pin; nothing on the default.
func (m *Model) headProfile(r agRow, w int) seg {
	return m.profileSeg(m.usualProfile(r.project), w, 3)
}

// runsIn is profileOf's answer, worked out.
func (m *Model) runsIn(s *proto.Session) string {
	profiles := m.profiles(s.Conversation.Agent)
	if len(profiles) < 2 {
		return ""
	}

	now := runsWith(s, profiles, m.st.ResumeEnv[s.Conversation.Agent])
	if len(now) == 0 {
		return ""
	}

	for _, p := range profiles {
		if slices.Equal(slices.Sorted(slices.Values(p.env)), now) {
			return p.name
		}
	}

	_, dir, _ := strings.Cut(now[0], "=") // a config no profile names, as Usage calls it

	return proto.ConfigName(s.Conversation.Agent, dir, profileNames(profiles))
}

// moveProfile asks which profile session id's agent continues in. The agent
// ends and resumes the same conversation there (session.profile), so it loads
// that profile's settings, skills and servers from then on.
func (m *Model) moveProfile(id string) tea.Cmd {
	s := m.session(id)
	if !m.canMove(s) {
		return nil
	}

	c := s.Conversation
	resume := slices.Clone(m.st.ResumeID[c.Agent])

	for i, a := range resume {
		resume[i] = strings.ReplaceAll(a, "{id}", c.ID)
	}

	m.modal = m.profileModal("Move Session to Profile", c.Agent, s.Workspace, resume, m.movesTo(s), func(p profile) func(*Model) tea.Cmd {
		return moveTo(id, p)
	})

	return nil
}

// moveMenu is moveProfile as a dropdown at x, y, the profiles by name
// alone: the session row's ⇆ opens it under the pointer.
func (m *Model) moveMenu(id string, x, y int) tea.Cmd {
	s := m.session(id)
	if !m.canMove(s) {
		return nil
	}

	var items []item
	for _, p := range m.movesTo(s) {
		items = append(items, item{label: p.name, run: moveTo(id, p)})
	}

	return m.menuOf(items, x, y)
}

// hostMoves are the menu items that move session id to another machine,
// or copy it there: a session here to each host reached, a host's back
// here.
func (m *Model) hostMoves(id string) []item {
	if m.carrying[id] != "" {
		return nil
	}

	if host, _ := proto.SplitHost(id); host != "" {
		if !slices.ContainsFunc(m.hosts, func(h proto.Host) bool { return h.Name == host && h.State == "connected" }) {
			return nil
		}

		return []item{
			{label: "Move to This Machine", run: moveHost(proto.SessionHostParams{ID: id, Host: "local"}, "this machine")},
			{label: "Copy to This Machine", run: moveHost(proto.SessionHostParams{ID: id, Host: "local", Copy: true}, "this machine")},
		}
	}

	var out []item

	for _, h := range m.hosts {
		if h.State == "connected" {
			out = append(out,
				item{label: "Move to " + h.Name, run: moveHost(proto.SessionHostParams{ID: id, Host: h.Name}, h.Name)},
				item{label: "Copy to " + h.Name, run: moveHost(proto.SessionHostParams{ID: id, Host: h.Name, Copy: true}, h.Name)})
		}
	}

	return out
}

// moveHost moves a session to another machine, or copies it there, as p
// says (session.host); where names the machine. It asks the daemon first
// what the move would meet (hostCheckedMsg).
func moveHost(p proto.SessionHostParams, where string) func(*Model) tea.Cmd {
	return func(*Model) tea.Cmd {
		check := func() tea.Msg {
			q := p
			q.Check = true

			var c proto.HostCheck

			err := proto.Call("session.host", q, &c)

			return hostCheckedMsg{p, where, c, err}
		}

		return tea.Batch(flash("checking "+where+"…", false), check)
	}
}

// hostCheckedMsg is what the move p to where would meet.
type hostCheckedMsg struct {
	p     proto.SessionHostParams
	where string
	check proto.HostCheck
	err   error
}

// onHostChecked shows what refuses the move, asks about what it costs, and
// starts one that meets nothing at once.
func (m *Model) onHostChecked(msg hostCheckedMsg) tea.Cmd {
	verb := "Move"
	if msg.p.Copy {
		verb = "Copy"
	}

	name := msg.p.ID
	if s := m.session(msg.p.ID); s != nil {
		name = sessionName(*s)
	}

	switch c := msg.check; {
	case msg.err != nil:
		return flash("session.host: "+msg.err.Error(), true)
	case len(c.Blocks) > 0:
		m.modal = newDialog(name+" cannot "+strings.ToLower(verb)+" to "+msg.where+":\n"+m.homeShort(bullets(c.Blocks)),
			item{label: "OK", run: func(*Model) tea.Cmd { return nil }})

		return nil

	case len(c.Warns) > 0:
		m.modal = newDialog(verb+" "+name+" to "+msg.where+"?\n"+m.homeShort(bullets(c.Warns)),
			item{label: verb + " Session", run: func(m *Model) tea.Cmd { return m.carryHost(msg.p, msg.where) }},
			cancelItem())

		return nil
	}

	return m.carryHost(msg.p, msg.where)
}

// homeShort is s with the home folders of this machine and its hosts as
// ~, so a path in it fits a dialog's line.
func (m *Model) homeShort(s string) string {
	home, _ := os.UserHomeDir()
	homes := []string{home}

	for _, h := range m.hosts {
		homes = append(homes, h.Home)
	}

	for _, h := range homes {
		if h != "" && h != "/" {
			s = strings.ReplaceAll(s, h+"/", "~/")
		}
	}

	return s
}

// bullets are lines, one to a row under a dot.
func bullets(lines []string) string {
	return "• " + strings.Join(lines, "\n• ")
}

// carryHost is session.host for p: the session row says where it goes
// until hostCarriedMsg comes back.
func (m *Model) carryHost(p proto.SessionHostParams, where string) tea.Cmd {
	doing, shown := "moving", m.sess == p.ID
	if p.Copy {
		doing = "copying"
	} else {
		if m.carrying == nil {
			m.carrying = map[string]string{}
		}

		m.carrying[p.ID] = where
	}

	carry := func() tea.Msg {
		var s proto.Session

		err := proto.Call("session.host", p, &s)

		var ss []proto.Session
		if s.ID != "" && proto.Call("session.list", nil, &ss) != nil {
			ss = nil
		}

		return hostCarriedMsg{p, where, shown, s, ss, err}
	}

	return tea.Batch(flash(doing+" "+sessionNameOr(m, p.ID)+" to "+where+"…", false), carry)
}

// sessionNameOr is session id's name, or id when it is not listed.
func sessionNameOr(m *Model, id string) string {
	if s := m.session(id); s != nil {
		return sessionName(*s)
	}

	return id
}

// hostCarriedMsg is session.host's answer for p: s the session where it
// runs now, ss the sessions listed after.
type hostCarriedMsg struct {
	p     proto.SessionHostParams
	where string
	shown bool // the session was on screen as it left
	s     proto.Session
	ss    []proto.Session
	err   error
}

// onHostCarried says how the move ended and, when its session was the one
// on screen, shows it where it runs now.
func (m *Model) onHostCarried(msg hostCarriedMsg) tea.Cmd {
	delete(m.carrying, msg.p.ID)

	if msg.s.ID != "" && !msg.p.Copy && m.sess == msg.p.ID { // gone here, its kill's event yet to come: no close
		m.sess, m.term = "", term{}
	}

	if msg.s.ID == "" {
		return flash("session.host: "+fmt.Sprint(msg.err), true)
	}

	switch {
	case msg.err != nil: // there, and something left to say about here
		m.flash(msg.err.Error(), true)
	case msg.p.Copy:
		m.flash("copied to "+msg.where+" as "+sessionName(msg.s), false)
	default:
		m.flash("moved to "+msg.where, false)
	}

	var cmds []tea.Cmd
	if msg.ss != nil {
		cmds = append(cmds, func() tea.Msg { return sessionsMsg(msg.ss) })
	}

	if msg.shown && (m.sess == msg.p.ID || m.sess == "") { // listed before it is switched to: switchSession knows only a listed one
		cmds = append(cmds, func() tea.Msg { return focusSessionMsg(msg.s.ID) })
	}

	return tea.Sequence(cmds...)
}

// movesTo are the profiles session s's agent can move to: all but the one
// it runs in.
func (m *Model) movesTo(s *proto.Session) []profile {
	agent := s.Conversation.Agent
	profiles := m.profiles(agent)
	now := runsWith(s, profiles, m.st.ResumeEnv[agent])

	return slices.DeleteFunc(profiles, func(p profile) bool { return slices.Equal(slices.Sorted(slices.Values(p.env)), now) })
}

// moveTo moves session id to profile p (session.profile).
func moveTo(id string, p profile) func(*Model) tea.Cmd {
	return func(*Model) tea.Cmd {
		return tea.Batch(flash("moving the session to "+p.name+"…", false), do("session.profile", proto.SessionProfileParams{ID: id, Env: p.env}))
	}
}

// homeEnv is KEY=VALUE env with a leading ~ in each value expanded, as a
// shell does: no shell runs between a profile and the agent.
func homeEnv(env []string) []string {
	out := make([]string, len(env))
	for i, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		out[i] = k + "=" + expandHome(v)
	}

	return out
}

// harnesses are the [agents] presets a session can run: the installed ones,
// the shells of tabs and the Terminal panel aside. None installed, none.
func (m *Model) harnesses() []string {
	var out []string

	for _, name := range slices.Sorted(maps.Keys(m.st.Agents)) {
		argv := m.st.Agents[name]
		if len(argv) == 0 || slices.Contains([]string{"shell", termAgent}, name) {
			continue
		}

		if _, err := exec.LookPath(argv[0]); err == nil {
			out = append(out, name)
		}
	}

	return out
}

// sessionCount is how many sessions worktree path holds, their tabs aside.
func (m *Model) sessionCount(path string) int {
	n := 0
	for _, s := range m.sessions { // not mainSessions: no copy per worktree on each redraw
		n += b2i(s.Workspace == path && s.Agent != termAgent)
	}

	return n
}

func (a *agents) newWorktree(m *Model, r *agRow) tea.Cmd {
	project := ""
	if r != nil {
		project = r.project
	}

	if project == "" {
		if w := m.workspace(m.ws); w != nil {
			project = w.Project
		}
	}

	if project == "" {
		return flash("select a project first", true)
	}

	m.promptWorktree(project, git.RandomBranch(), false)

	return nil
}

// promptWorktree asks for the branch of a new worktree of project, offering
// branch; ⏎ creates it and switches there, then with session asks for the
// harness of a session in it.
func (m *Model) promptWorktree(project, branch string, session bool) {
	m.modal = newPrompt("New worktree branch in "+filepath.Base(project), branch, func(_ *Model, branch string) tea.Cmd {
		return func() tea.Msg { // an emptied name gets a random one from the daemon
			var w proto.Workspace
			if err := proto.Call("workspace.new", map[string]string{"project": project, "branch": branch}, &w); err != nil {
				return flashMsg{err.Error(), true}
			}

			if session {
				return sessionWorktreeMsg(w)
			}

			return newWorkspaceMsg(w)
		}
	})
}

type newWorkspaceMsg proto.Workspace

// sessionWorktreeMsg is a worktree made for a new session: the harness
// picker follows it.
type sessionWorktreeMsg proto.Workspace

func (a *agents) remove(m *Model, r *agRow) tea.Cmd {
	if r == nil {
		return nil
	}

	var (
		title, label, method string
		params               any
		kill                 []string
	)

	switch {
	case r.kind == agSession:
		title, label = "Kill "+sessionName(r.s)+" session?", "Kill Session"
		method, params = "session.kill", map[string]string{"id": r.s.ID}

	case r.kind == agWorkspace && !r.ws.Main:
		kill = m.sessionsIn(r.ws.Path)
		title = fmt.Sprintf("Delete worktree %s? The checkout %s is removed, the branch stays.%s",
			cmp.Or(r.ws.Branch, filepath.Base(r.ws.Path)), r.ws.Path, killedText(len(kill)))
		label, method, params = "Delete Worktree", "workspace.remove", map[string]string{"path": r.ws.Path}

	case r.kind == agEmpty: // a count, nothing to close
		return nil

	case r.project != "": // the project row, or its own checkout: never deleted, only closed
		var paths []string

		for _, w := range m.wss {
			if w.Project == r.project {
				paths = append(paths, w.Path)
			}
		}

		kill = m.sessionsIn(paths...)
		title = fmt.Sprintf("Close project %s? It leaves Sessions, nothing on disk changes.%s",
			filepath.Base(r.project), killedText(len(kill)))
		label, method, params = "Close Project", "project.remove", map[string]string{"path": r.project}

	default:
		return nil
	}

	m.modal = newDialog(title,
		item{label: label, run: func(*Model) tea.Cmd {
			a.killed = slices.Concat(kill, []string{r.s.ID})

			return killThen(kill, method, params)
		}},
		cancelItem())

	return nil
}

// wsSegs are worktree w's glyph and name on a row whose text is base:
// dimmed, the sessions under it come first; the one in view bold. Color is
// left to states.
func (m *Model) wsSegs(w proto.Workspace, base lipgloss.Style) []seg {
	nameSt := dim
	if w.Path == m.ws {
		nameSt = base.Bold(true)
	}

	return append([]seg{sg(wtGlyph(w).s()+" ", dim)}, m.fx.segs("ws:"+w.Path, wsName(w), nameSt)...)
}

// wtGlyph marks a project's own checkout apart from its linked worktrees.
func wtGlyph(w proto.Workspace) glyph {
	if w.Main {
		return icMainWt
	}

	return icLinkedWt
}

// removeLabel names what x does to row r: a session is killed, a linked
// worktree deleted, a project and its own checkout only closed.
func removeLabel(r *agRow) string {
	switch {
	case r == nil:
		return ""
	case r.kind == agSession:
		return "Kill Session…"
	case r.kind == agWorkspace && !r.ws.Main:
		return "Delete Worktree…"
	case r.kind == agEmpty:
		return ""
	case r.project != "":
		return "Close Project…"
	}

	return ""
}

// actions are row r's hover buttons, right after its name: a project's New
// Worktree (then its harness), a worktree's New Session and Resume, a
// project heading holding its checkout all three, as glyphs with a tip, and
// either's Split Sessions with two sessions or more, and a project's pin
// last, at the row's right end (projectPin); a
// session's are its ✕ at the row's right end, x's kill, after its flag (f) and Move to Profile where it can move (canMove),
// as a linked worktree's ✕ is x's delete, last. On a row w cells wide a
// button that would run into the row's right end is left out, whole.
func (a *agents) actions(m *Model, r agRow, w int) []rowAction {
	if r.kind == agSession {
		kill := a.killAction(r, w)

		flag := rowAction{g: icFlag, tip: flagLabel(r.s) + "  f", run: func(m *Model) tea.Cmd { return m.flagSession(r.s.ID) }}
		flag.w = ansi.StringWidth(flag.label())
		flag.x = kill.x - flag.w

		if !m.canMove(&r.s) {
			return []rowAction{flag, kill}
		}

		move := rowAction{g: icProfile, tip: "Move to Profile…", run: func(m *Model) tea.Cmd { return m.moveMenu(r.s.ID, m.mouseX, m.mouseY+1) }}
		move.w = ansi.StringWidth(move.label())
		move.x = flag.x - move.w

		return []rowAction{move, flag, kill}
	}

	head := " " + chevron(!r.closed) + "· " + agLabel(r) // any status glyph is a cell and a space

	acts := []rowAction{{g: icAdd, text: "New Session", run: func(m *Model) tea.Cmd { return a.newSession(m, &r) }}}
	resume := rowAction{g: icResume, text: "Resume", run: func(m *Model) tea.Cmd { return m.resumePicker(r.ws.Path) }}
	worktree := rowAction{g: icWorktree, text: "New Worktree", run: func(m *Model) tea.Cmd {
		m.promptWorktree(r.project, git.RandomBranch(), true)
		return nil
	}}

	switch {
	case r.kind == agWorkspace:
		head = "   " + wtGlyph(r.ws).s() + " " + wsName(r.ws)

		acts = append(acts, resume)

	case r.merged(): // its checkout's, then its own, glyphs alone
		if !r.bare {
			head += "  " + wtGlyph(r.ws).s() + " " + wsName(r.ws)
		}

		acts = append(acts, resume, worktree)
		for i, tip := range []string{"New Session  n", "Resume Session", "New Worktree  w"} {
			acts[i].text, acts[i].tip = "", tip
		}

	case r.bare: // its worktrees asked for
		acts = append(acts, worktree)
		for i, tip := range []string{"New Session  n", "New Worktree  w"} {
			acts[i].text, acts[i].tip = "", tip
		}

	case r.kind == agProject && r.project != "" && !r.closed:
		acts[0] = worktree

	case r.kind == agProject && r.project != "": // folded, its pin alone
		acts = nil

	default:
		return nil
	}

	if r.ws.Path != "" && m.sessionCount(r.ws.Path) > 1 {
		acts = append(acts, rowAction{g: icSplitAll, tip: "Split Sessions", run: func(m *Model) tea.Cmd { return m.splitSessions(r.ws.Path) }})
	}

	var end []rowAction // at the row's right end: a linked worktree's ✕, a project's pin

	if r.kind == agWorkspace && !r.ws.Main {
		end = []rowAction{a.killAction(r, w)}
		w -= end[0].w
	}

	if r.kind == agProject {
		pin := a.projectPin(m, r, w)
		end = []rowAction{pin}

		if !r.bare && !r.closed {
			w -= ansi.StringWidth(m.headProfile(r, w).s)
		}

		w -= pin.w
	}

	x := ansi.StringWidth(head)
	if r.kind == agProject { // its machine, drawn after its name
		x += segsWidth(m.hostTag(r.project))
	}

	for i := range acts {
		acts[i].x, acts[i].w = x, ansi.StringWidth(acts[i].label())
		if x += acts[i].w; x > w {
			return append(acts[:i], end...)
		}
	}

	return append(acts, end...)
}

// projectPin is project heading r's pin at the right end of a row w cells
// wide, before the count a folded one ends in: p on it.
func (a *agents) projectPin(m *Model, r agRow, w int) rowAction {
	pin := rowAction{g: icPin, tip: m.pinLabel(r.project) + "  p", on: slices.Contains(m.st.Pinned, r.project), w: 3, run: func(m *Model) tea.Cmd { return m.togglePin(r.project) }}
	if pin.on {
		pin.g = icPinned
	}

	pin.x = w - pin.w
	if !r.closed || r.bare {
		return pin
	}

	n := 0
	for _, s := range m.sessions {
		n += b2i(s.Agent != termAgent && m.projectOf(s.Workspace) == r.project)
	}

	pin.x -= ansi.StringWidth(strconv.Itoa(n) + " ")

	return pin
}

// pinSeg is pin as its row draws it: raised under the pointer at column mx,
// lit once set, dim on the row under the pointer (hovered), blank on any
// other.
func pinSeg(pin rowAction, mx int, hovered bool) seg {
	switch {
	case hovered && mx >= pin.x && mx < pin.x+pin.w:
		return sgOwn(pin.label(), rowButtonHot())
	case pin.on:
		return sg(pin.label(), plain)
	case hovered:
		return sg(pin.label(), dim)
	}

	return sg("   ", dim)
}

// killAction is row r's ✕ at the right end of a row w cells wide: x on it.
func (a *agents) killAction(r agRow, w int) rowAction {
	kill := rowAction{g: icClose, tip: removeLabel(&r) + "  x", run: func(m *Model) tea.Cmd { return a.remove(m, &r) }}
	kill.w = ansi.StringWidth(kill.label())
	kill.x = w - kill.w

	return kill
}

// sessionsIn are the sessions to kill to empty workspaces paths. A Terminal
// panel's shell whose session is killed too is left out, it goes with it; one
// whose session lives in another workspace is killed on its own.
func (m *Model) sessionsIn(paths ...string) []string {
	in := func(s proto.Session) bool { return slices.Contains(paths, s.Workspace) }

	var ids []string

	for _, s := range m.sessions {
		if p := m.session(s.Parent); in(s) && (p == nil || !in(*p)) {
			ids = append(ids, s.ID)
		}
	}

	return ids
}

func killedText(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return " Its session is killed."
	}

	return fmt.Sprintf(" Its %d sessions are killed.", n)
}

// killThen kills sessions ids, then calls method: the daemon removes no
// workspace or project that still has a session in it.
func killThen(ids []string, method string, params any) tea.Cmd {
	return func() tea.Msg {
		for _, id := range ids {
			if err := proto.Call("session.kill", map[string]string{"id": id}, nil); err != nil {
				return flashMsg{"session.kill: " + err.Error(), true}
			}
		}

		return do(method, params)()
	}
}

// confirmKill asks before killing a session, as the Agents view does.
func (m *Model) confirmKill(id string) tea.Cmd {
	s := m.session(id)
	if s == nil {
		return nil
	}

	return m.ag.remove(m, &agRow{kind: agSession, s: *s})
}

// items are the Agents commands for the selected row.
func (a *agents) items(m *Model) []item {
	r := a.selected(m)

	create := []item{
		{label: "New Session…", hint: "n", run: func(m *Model) tea.Cmd { return a.newSession(m, r) }},
		{label: "New Worktree…", hint: "w", run: func(m *Model) tea.Cmd { return a.newWorktree(m, r) }},
		{label: "Add Project…", hint: "a", run: func(m *Model) tea.Cmd { return a.key(m, tea.KeyPressMsg{Code: 'a', Text: "a"}) }},
		{label: "Open Project…", run: func(m *Model) tea.Cmd { return m.projectPicker() }},
	}
	goTo := []item{
		{label: "Go to Agent or Worktree…", hint: "alt+t", run: func(m *Model) tea.Cmd { return m.openQuick(qoSessions) }},
		{label: "Go to Next Alarm", hint: "alt+a", run: func(m *Model) tea.Cmd { return m.nextAlarm() }},
		{label: "View Options…", hint: "o", run: func(m *Model) tea.Cmd { return a.viewMenu(m, m.mouseX, m.mouseY) }},
	}

	if r != nil && (r.kind == agWorkspace || r.kind == agSession || r.merged()) { // a worktree to resume in
		ws := r.ws.Path
		create = slices.Insert(create, 1, item{label: "Resume Session…", run: func(m *Model) tea.Cmd { return m.resumePicker(ws) }})
	}

	var row, remove []item // what the selected row can do, and its end

	if r != nil && r.kind == agWorkspace && len(m.worktreesOf(r.project)) > 1 {
		path := r.ws.Path

		row = append(row,
			item{label: "Move Worktree Up", hint: "alt+↑", run: func(m *Model) tea.Cmd { return a.shiftWorkspace(m, path, -1) }},
			item{label: "Move Worktree Down", hint: "alt+↓", run: func(m *Model) tea.Cmd { return a.shiftWorkspace(m, path, 1) }})
	}

	if r != nil && r.project != "" && r.kind == agProject {
		p := r.project
		row = append(row, item{label: m.pinLabel(p), hint: "p", run: func(m *Model) tea.Cmd { return m.togglePin(p) }})
	}

	if r != nil {
		if host, _ := proto.SplitHost(cmp.Or(r.project, r.ws.Path, r.s.ID)); host != "" { // a host's row: what that machine is like
			row = append(row, item{label: "Machine Details", run: func(m *Model) tea.Cmd { return m.openMachines(host) }})
		}
	}

	if r != nil && r.project != "" && r.kind == agProject && len(m.st.Projects) > 1 && a.projectMovable(m, r.project) {
		// What a drag does, for the keyboard: the project keeps its place in
		// config, so the order survives a restart either way.
		row = append(row,
			item{label: "Move Project Up", hint: "alt+↑", run: func(m *Model) tea.Cmd { return a.shiftProject(m, r.project, -1) }},
			item{label: "Move Project Down", hint: "alt+↓", run: func(m *Model) tea.Cmd { return a.shiftProject(m, r.project, 1) }})
	}

	if r != nil && r.kind == agSession {
		id := r.s.ID

		row = append(row,
			item{label: "Rename Session…", hint: "R", run: func(m *Model) tea.Cmd { return m.renameSession(id) }},
			item{label: flagLabel(r.s), hint: "f", run: func(m *Model) tea.Cmd { return m.flagSession(id) }})
		if canSleep(r.s) {
			row = append(row, item{label: "Sleep Session", hint: "z", run: func(m *Model) tea.Cmd { return m.sleepSession(id) }})
		}

		if m.canMove(&r.s) {
			row = append(row, item{label: "Move to Profile…", run: func(m *Model) tea.Cmd { return m.moveProfile(id) }})
		}

		row = append(row, m.hostMoves(id)...)

		if m.sessionsMovable() && len(m.siblings(id)) > 1 {
			row = append(row,
				item{label: "Move Session Up", hint: "alt+↑", run: func(m *Model) tea.Cmd { return a.shiftSession(m, id, -1) }},
				item{label: "Move Session Down", hint: "alt+↓", run: func(m *Model) tea.Cmd { return a.shiftSession(m, id, 1) }})
		}
	}

	if label := removeLabel(r); label != "" {
		remove = []item{{label: label, hint: "x", run: func(m *Model) tea.Cmd { return a.remove(m, r) }}}
	}

	// A worktree with no row of its own: its session's menu grouped by
	// Project, the heading's that holds it, does what that row's buttons would.
	if r != nil && r.project != "" && (r.kind == agSession && m.flat() || r.merged() && !r.ws.Main) {
		wt := agRow{kind: agWorkspace, project: r.project, ws: r.ws}

		if m.sessionCount(wt.ws.Path) > 1 {
			row = append(row, item{label: "Split Sessions", run: func(m *Model) tea.Cmd { return m.splitSessions(wt.ws.Path) }})
		}

		if !wt.ws.Main {
			remove = append(remove, item{label: removeLabel(&wt), run: func(m *Model) tea.Cmd { return a.remove(m, &wt) }})
		}
	}

	return menuGroups(create, row, goTo, remove)
}

func (a *agents) menu(m *Model, x, y int) tea.Cmd { return m.menuOf(a.items(m), x, y) }

// sessionStates are the states the Filter can leave out, in sessionRank's order.
var sessionStates = []struct{ state, label string }{
	{"blocked", "Blocked"}, {"limit", "Limit"}, {"running", "Working"}, {"done", "Done"}, {"flag", "Flagged"}, {"watch", "Watching"}, {"idle", "Idle"}, {"exited", "Exited"}, {"asleep", "Asleep"},
}

// checked is a menu label with VS Code's check column: ✓ when on.
func checked(on bool, label string) string {
	if on {
		return "✓ " + label
	}

	return "  " + label
}

// viewMenu is VS Code's agent sessions view menu: Filter, Sort, Group, Collapse
// All Groups, and the projects' Sort. Sort and Group are settings, so every
// window lists the same way.
func (a *agents) viewMenu(m *Model, x, y int) tea.Cmd {
	st := m.st.Settings
	set := func(key, v string) func(*Model) tea.Cmd {
		return func(m *Model) tea.Cmd { return m.setSettings(map[string]any{key: v}) }
	}

	filter := "  Filter"
	if len(st.SpHide) > 0 {
		filter += fmt.Sprintf(" (%d hidden)", len(st.SpHide))
	}

	return m.menuOf([]item{
		{label: filter, hint: "›", run: func(m *Model) tea.Cmd { return a.filterMenu(m, x, y) }},
		{},
		{label: checked(st.SpSort != "updated", "Sort by Created"), run: set("spaces_sort", "created")},
		{label: checked(st.SpSort == "updated", "Sort by Updated"), run: set("spaces_sort", "updated")},
		{},
		{label: checked(st.SpProj != "updated", "Sort Projects Manually"), run: set("spaces_project_sort", "manual")},
		{label: checked(st.SpProj == "updated", "Sort Projects by Updated"), run: set("spaces_project_sort", "updated")},
		{},
		{label: checked(m.byWorkspace() && !m.flat(), "Group by Workspace"), run: set("spaces_group", "workspace")},
		{label: checked(m.flat(), "Group by Project"), run: set("spaces_group", "project")},
		{label: checked(st.SpGroup == "time", "Group by Time"), run: set("spaces_group", "time")},
		{label: checked(st.SpGroup == "state", "Group by State"), run: set("spaces_group", "state")},
		{},
		{label: "  Collapse All Groups", run: a.collapseAll},
	}, x, y)
}

// filterMenu toggles which session states Sessions shows; it stays open, as
// VS Code's submenu does, until esc.
func (a *agents) filterMenu(m *Model, x, y int) tea.Cmd {
	build := func(m *Model) []item {
		var items []item

		for _, s := range sessionStates {
			hidden := slices.Contains(m.st.Settings.SpHide, s.state)
			items = append(items, item{label: checked(!hidden, s.label), run: func(m *Model) tea.Cmd {
				hide := slices.DeleteFunc(slices.Clone(m.st.Settings.SpHide), func(h string) bool { return h == s.state })
				if !hidden {
					hide = append(hide, s.state)
				}

				return m.setSettings(map[string]any{"spaces_hide": hide})
			}})
		}

		return append(items, item{}, item{label: "  Show All", run: func(m *Model) tea.Cmd {
			return m.setSettings(map[string]any{"spaces_hide": []string{}})
		}})
	}

	md := newMenu("Filter", x, y, build(m)...)
	md.build, md.keep = build, true
	m.modal = md

	return nil
}

func (a *agents) mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd {
	mo := msg.Mouse()
	rows := a.rows(m)
	h := m.bodyH(viewAgents)

	switch msg.(type) {
	case tea.MouseWheelMsg:
		a.l.wheel(wheelDelta(mo), len(rows), h)

	case tea.MouseClickMsg:
		i := a.pressed(m, rows, y)
		if i < 0 {
			return nil
		}

		a.l.sel = i
		if mo.Button == tea.MouseRight {
			return a.menu(m, mo.X, mo.Y)
		}

		w := m.bodyW(viewAgents)
		if len(rows) > h {
			w-- // the scrollbar takes the last column, as lines draws it
		}

		if act, ok := hit(a.actions(m, rows[i], w), x); ok && mo.Button == tea.MouseLeft {
			return act.run(m)
		}

		if r := rows[i]; mo.Button == tea.MouseLeft && a.onBranch(r, x) { // the checkout's own row's click
			return a.activate(m, &agRow{kind: agWorkspace, project: r.project, ws: r.ws})
		}
		// A project row drags up and down the list; a press that never leaves
		// its row is a click, so it waits for the release.
		if p := rows[i].project; mo.Button == tea.MouseLeft && rows[i].kind == agProject && p != "" && len(m.st.Projects) > 1 && a.projectMovable(m, p) {
			m.drag = &drag{kind: dragRow, proj: p, x0: x, y0: mo.Y}
			return nil
		}
		// A worktree drags the same way among its project's, taking its
		// sessions along, and a session among its worktree's; a press that
		// never leaves its row switches to it on the release.
		if w := rows[i].ws.Path; mo.Button == tea.MouseLeft && rows[i].kind == agWorkspace {
			if wts := m.worktreesOf(rows[i].project); len(wts) > 1 {
				m.drag = &drag{kind: dragRow, ws: w, y0: mo.Y}
				return nil
			}
		}

		if id := rows[i].s.ID; mo.Button == tea.MouseLeft && rows[i].kind == agSession && m.sessionsMovable() {
			if sibs := m.siblings(id); len(sibs) > 1 {
				m.drag = &drag{kind: dragRow, sess: id, y0: mo.Y}
				return nil
			}
		}

		// A session of the worktree in view, the editor groups' own, drags
		// its tab out to them as Explorer's file does.
		out := mo.Button == tea.MouseLeft && rows[i].kind == agSession && rows[i].ws.Path == m.ws

		cmd := a.click(m, &rows[i], x)
		if out {
			m.drag = &drag{kind: dragOpen, tab: rows[i].s.ID}
		}

		return cmd
	}

	return nil
}

// onBranch reports column x on the ⌂ branch an open project heading
// holding its checkout shows after its name.
func (a *agents) onBranch(r agRow, x int) bool {
	if !r.merged() || r.bare {
		return false
	}

	from := ansi.StringWidth(" " + chevron(true) + "· " + agLabel(r) + "  ")

	return x >= from && x < from+ansi.StringWidth(wtGlyph(r.ws).s()+" "+wsName(r.ws))
}

// dragRowTo marks where the dragged project, worktree or session would land,
// a hairline between the rows (dropSlot), and the release moves it there and tells the
// daemon. Let go anywhere else it stays; a press that never left its row is a
// click instead.
func (a *agents) dragRowTo(m *Model, d *drag, x, y int, release bool) tea.Cmd {
	if y != d.y0 {
		d.moved = true
	}

	d.drop = nil
	if s := m.session(d.sess); s != nil && s.Workspace == m.ws { // over the editor area, as its tab held off the strip
		var t dropTarget
		if d.dst, d.side, t = m.gridDrop(x, y, d.sess); d.dst != nil {
			d.drop, d.moved = &t, true
		}
	}

	switch {
	case d.drop != nil:
		d.to = ""
	case d.moved:
		d.to = a.dropOn(m, d)
	}

	if !release {
		return nil
	}

	m.drag = nil
	if !d.moved {
		return a.click(m, a.selected(m), d.x0)
	}

	if d.drop != nil {
		shown := m.switchSession(d.sess) // into the group holding it, or the active one

		return tea.Batch(shown, m.moveTabTo(d.sess, d.dst, d.side))
	}

	switch {
	case d.to == "":
		return nil
	case d.ws != "":
		a.moveWorkspace(m, d.ws, d.to)

		return do("workspace.move", proto.MoveParams{Path: d.ws, To: slices.Index(m.worktreesOf(m.projectOf(d.ws)), d.ws)})

	case d.sess != "":
		a.moveSession(m, d.sess, d.to)

		return do("session.move", proto.SessionMoveParams{ID: d.sess, To: d.to})
	}

	a.moveProject(m, d.proj, d.to)

	return do("project.move", proto.MoveParams{Path: d.proj, To: slices.Index(m.st.Projects, d.proj)})
}

// dropOn is the row under the pointer whose place drag d would take: one of
// its kind and among its own, a session's worktree's or a worktree's
// project's, a project on top (projectDrop); "" for none or its own.
func (a *agents) dropOn(m *Model, d *drag) string {
	rows, y := a.rows(m), m.hoverRow(viewAgents)
	i := a.l.top + y // the row on line y

	var (
		over string
		ok   bool
	)

	switch {
	case d.ws != "":
		over = a.workspaceAt(m, y)
		ok = slices.Contains(m.worktreesOf(m.projectOf(d.ws)), over)

	case d.sess != "":
		over = a.sessionAt(m, y)
		ok = slices.Contains(m.siblings(d.sess), over)

	case y < 0:
		return ""

	default:
		return a.projectDrop(m, d.proj, rows, i)
	}

	if !ok || over == cmp.Or(d.ws, d.sess, d.proj) {
		return ""
	}

	return over
}

// dropSlot is the row the drop mark goes before, the dragged row's new
// place: past the one it takes the place of, with what hangs off it, moving
// down; that one itself moving up. An open project's mark is the gap that
// sets it apart, below the one it passes. -1 with no drop.
func (a *agents) dropSlot(m *Model, rows []agRow) int {
	d := m.drag
	if d == nil || d.kind != dragRow || d.to == "" {
		return -1
	}

	from, _ := a.held(m, rows)
	to := slices.IndexFunc(rows, func(r agRow) bool { return dragKey(d, r) == d.to })

	switch {
	case from < 0 || to < 0:
		return -1
	case to < from:
		return to
	}

	to = treeEnd(rows, to)
	if open := d.proj != "" && a.top(m, d.proj); open && to+1 < len(rows) && rows[to+1].kind == agGap {
		to++
	}

	return to + 1
}

// dragKey is row r's id among the rows drag d moves among: its session's,
// worktree's or project's, as d's kind; "" for any other row.
func dragKey(d *drag, r agRow) string {
	switch {
	case d.sess != "" && r.kind == agSession:
		return r.s.ID
	case d.ws != "" && r.kind == agWorkspace:
		return r.ws.Path
	case d.proj != "" && r.kind == agProject:
		return r.project
	}

	return ""
}

// treeEnd is the last row of row i with what hangs off it, a worktree's
// the worktrees made from it too (nested).
func treeEnd(rows []agRow, i int) int {
	r := rows[i]

	under := func(n agRow) bool {
		if r.kind == agWorkspace && n.kind == agWorkspace {
			return n.child && (!r.child || utf8.RuneCountInString(n.indent) > utf8.RuneCountInString(r.indent))
		}

		return n.kind > r.kind && n.kind <= agSub
	}

	for i+1 < len(rows) && under(rows[i+1]) {
		i++
	}

	return i
}

// held are the first and last rows of the project, worktree or session a
// drag carries, with what hangs off it, once it has moved; -1, -1 for none.
func (a *agents) held(m *Model, rows []agRow) (from, last int) {
	d := m.drag
	if d == nil || d.kind != dragRow || !d.moved {
		return -1, -1
	}

	from = slices.IndexFunc(rows, func(r agRow) bool { return dragKey(d, r) == cmp.Or(d.ws, d.sess, d.proj) })
	if from < 0 {
		return -1, -1
	}

	return from, treeEnd(rows, from)
}

// shiftProject moves a project d places and saves it at once: the menu's and
// alt+↑↓'s half of the drag.
func (a *agents) shiftProject(m *Model, path string, d int) tea.Cmd {
	if !a.projectMovable(m, path) {
		if a.top(m, path) { // under bareHead they go by use
			m.flash("sort projects manually to reorder them", false)
		}

		return nil
	}

	order := a.topProjects(m)
	i := slices.Index(order, path)

	j := i + d
	if i < 0 || j < 0 || j >= len(order) { // nothing crosses under bareHead
		return nil
	}

	a.moveProject(m, path, order[j])

	return do("project.move", proto.MoveParams{Path: path, To: slices.Index(m.st.Projects, path)})
}

// projectMovable says whether project p moves by hand: one on top sorted
// manually. Under bareHead they go by use; sorted by Updated, on the clock.
func (a *agents) projectMovable(m *Model, p string) bool {
	return slices.Contains(a.topProjects(m), p) && m.st.Settings.SpProj != "updated"
}

// projectDrop is the project whose place dragged project p takes with the
// pointer on row i, one on top as p is: on a project's upper half p
// goes above it, on its lower half below, and a one-row project, a folded
// one, is taken whole. On a gap, or past the end, p goes where the gap is:
// above the project below it, else below the one above it. "" for none or
// p's own place.
func (a *agents) projectDrop(m *Model, p string, rows []agRow, i int) string {
	order := a.topProjects(m)
	from := slices.Index(order, p)
	gap := -1 // p goes before order[gap], past the end at len(order)

	switch {
	case i >= len(rows) || rows[i].kind == agGap:
		below, above := i, min(i, len(rows))-1
		for below < len(rows) && rows[below].kind != agProject {
			below++
		}

		for above >= 0 && rows[above].kind != agProject {
			above--
		}

		if below < len(rows) && slices.Contains(order, rows[below].project) {
			gap = slices.Index(order, rows[below].project)
		} else if above >= 0 && slices.Contains(order, rows[above].project) {
			gap = slices.Index(order, rows[above].project) + 1
		}

	case rows[i].kind <= agSub:
		start, end := i, i
		for start > 0 && rows[start].kind != agProject {
			start--
		}

		for end+1 < len(rows) && rows[end+1].kind > agProject && rows[end+1].kind <= agSub {
			end++
		}

		gap = slices.Index(order, rows[start].project)
		if gap >= 0 && (end == start && gap > from || end > start && 2*(i-start) >= end-start+1) {
			gap++
		}
	}

	switch {
	case gap < 0 || from < 0 || gap == from || gap == from+1:
		return ""
	case gap < from:
		return order[gap]
	}

	return order[gap-1]
}

// moveProject puts from where to sits now and keeps the moved row selected.
// It reorders the model's own copy, which the daemon is then told of.
func (a *agents) moveProject(m *Model, from, to string) {
	order := &m.st.Projects

	i, j := slices.Index(*order, from), slices.Index(*order, to)
	if i < 0 || j < 0 || i == j {
		return
	}

	rest := slices.Delete(slices.Clone(*order), i, i+1)
	*order = slices.Insert(rest, j, from)

	rows := a.rows(m)
	if k := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == from }); k >= 0 {
		a.l.sel = k
		a.snap(m)
	}
}

// sessionsMovable says whether the Sessions tree lists sessions in the order
// session.move keeps: grouped by worktree and sorted by Created. Sorted by
// Updated or grouped by time or state, the order is the clock's.
func (m *Model) sessionsMovable() bool {
	st := m.st.Settings

	return st.SpSort != "updated" && m.byWorkspace() && !m.flat()
}

// siblings are the ids of the sessions the view lists in session id's worktree,
// id among them, in their order.
func (m *Model) siblings(id string) []string {
	s := m.session(id)
	if s == nil {
		return nil
	}

	var out []string

	for _, x := range m.listedSessions() {
		if x.Workspace == s.Workspace {
			out = append(out, x.ID)
		}
	}

	return out
}

// sessionAt is the session the list row at screen row y shows, "" on any
// other row or off the list.
func (a *agents) sessionAt(m *Model, y int) string {
	if y < 0 {
		return ""
	}

	rows := a.rows(m)
	if i := a.rowAt(m, rows, y); i >= 0 && (rows[i].kind == agSession || rows[i].ofSession()) { // a subagent's or a place's row is its session's
		return rows[i].s.ID
	}

	return ""
}

// worktreesOf are the paths of project's worktrees, in the tree's order.
func (m *Model) worktreesOf(project string) []string {
	var out []string

	for _, w := range m.wss {
		if w.Project == project {
			out = append(out, w.Path)
		}
	}

	return out
}

// projectOf is the project worktree path belongs to, "" for none.
func (m *Model) projectOf(path string) string {
	if w := m.workspace(path); w != nil {
		return w.Project
	}

	return ""
}

// workspaceAt is the worktree the list row at screen row y shows, "" on any
// other row or off the list.
func (a *agents) workspaceAt(m *Model, y int) string {
	if y < 0 {
		return ""
	}

	rows := a.rows(m)
	if i := a.rowAt(m, rows, y); i >= 0 && rows[i].kind == agWorkspace {
		return rows[i].ws.Path
	}

	return ""
}

// shiftWorkspace moves worktree path d places among its project's and saves
// it at once: the menu's and alt+↑↓'s half of the drag.
func (a *agents) shiftWorkspace(m *Model, path string, d int) tea.Cmd {
	wts := m.worktreesOf(m.projectOf(path))
	if !m.flat() { // among the ones listed beside it: those with a session, or the empty ones
		empty := m.sessionCount(path) == 0
		wts = slices.DeleteFunc(wts, func(p string) bool { return (m.sessionCount(p) == 0) != empty })
	}

	i := slices.Index(wts, path)

	to := i + d
	if i < 0 || to < 0 || to >= len(wts) {
		return nil
	}

	a.moveWorkspace(m, path, wts[to])

	return do("workspace.move", proto.MoveParams{Path: path, To: slices.Index(m.worktreesOf(m.projectOf(path)), path)})
}

// moveWorkspace puts worktree from where worktree to sits now, in the
// model's own list, and keeps the moved row selected; its sessions follow it
// in the tree. The daemon is told once, on release.
func (a *agents) moveWorkspace(m *Model, from, to string) {
	i := slices.IndexFunc(m.wss, func(w proto.Workspace) bool { return w.Path == from })
	j := slices.IndexFunc(m.wss, func(w proto.Workspace) bool { return w.Path == to })

	if i < 0 || j < 0 || i == j {
		return
	}

	w := m.wss[i]
	m.wss = slices.Insert(slices.Delete(slices.Clone(m.wss), i, i+1), j, w)

	rows := a.rows(m)
	if k := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agWorkspace && r.ws.Path == from }); k >= 0 {
		a.l.sel = k
		a.snap(m)
	}
}

// shiftSession moves session id d places among its worktree's and saves it
// at once: the menu's and alt+↑↓'s half of the drag.
func (a *agents) shiftSession(m *Model, id string, d int) tea.Cmd {
	if !m.sessionsMovable() {
		m.flash("sort by Created, grouped by Workspace, to reorder sessions", false)
		return nil
	}

	sibs := m.siblings(id)
	i := slices.Index(sibs, id)

	to := i + d
	if i < 0 || to < 0 || to >= len(sibs) {
		return nil
	}

	a.moveSession(m, id, sibs[to])

	return do("session.move", proto.SessionMoveParams{ID: id, To: sibs[to]})
}

// moveSession puts session id where session to sits in the model's own
// list, as session.move does in the daemon's: its shells go with it, and the
// moved row stays selected. The daemon is told once, on release.
func (a *agents) moveSession(m *Model, id, to string) {
	i := slices.IndexFunc(m.sessions, func(s proto.Session) bool { return s.ID == id })
	j := slices.IndexFunc(m.sessions, func(s proto.Session) bool { return s.ID == to })

	if i < 0 || j < 0 || i == j {
		return
	}

	var moved, rest []proto.Session

	for _, s := range m.sessions {
		if s.ID == id || s.Parent == id {
			moved = append(moved, s)
		} else {
			rest = append(rest, s)
		}
	}

	k := slices.IndexFunc(rest, func(s proto.Session) bool { return s.ID == to })
	if i < j { // past the target and the tabs that follow it
		k++
		for k < len(rest) && rest[k].Parent == to {
			k++
		}
	}

	m.sessions = slices.Insert(rest, k, moved...)

	rows := a.rows(m)
	if r := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agSession && r.s.ID == id }); r >= 0 {
		a.l.sel = r
		a.snap(m)
	}
}

// alarmStates are the session states that wait on the user, the most urgent
// first.
var alarmStates = []string{"blocked", "limit", "exited", "done"}

// alarms are the sessions waiting on the user: blocked, then stopped at a
// plan limit, then ended with an error, then finished unseen, the one
// waiting longest first in each.
func (m *Model) alarms() []proto.Session {
	rank := func(s proto.Session) int { return slices.Index(alarmStates, sessionState(s)) }
	out := slices.DeleteFunc(m.mainSessions(), func(s proto.Session) bool { return rank(s) < 0 })

	slices.SortStableFunc(out, func(a, b proto.Session) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), a.Updated.Compare(b.Updated))
	})

	return out
}

// nextAlarm opens the alarm after the session on screen, the first of them
// when it is none: each press walks on.
func (m *Model) nextAlarm() tea.Cmd {
	q := m.alarms()
	if len(q) == 0 {
		return flash("nothing is waiting", false)
	}

	i := slices.IndexFunc(q, func(s proto.Session) bool { return s.ID == m.sess })

	return m.openSession(q[(i+1)%len(q)].ID)
}

// sessionItems are a picker's rows for ss, the ones waiting on you first:
// each opens its session.
func (m *Model) sessionItems(ss []proto.Session) []item {
	slices.SortStableFunc(ss, func(a, b proto.Session) int { return sessionRank(a) - sessionRank(b) })

	var items []item

	for _, s := range ss {
		glyph, _ := sessionGlyph(s)

		status := s.Status
		switch state := sessionState(s); {
		case state == "limit":
			status = limitWord(s, time.Now())
		case state == "done", state == "watch", state == "flag":
			status = state
		case s.Shell:
			status = "shell"
		}

		where := filepath.Base(s.Workspace)
		if w := m.workspace(s.Workspace); w != nil && w.Branch != "" {
			where = w.Branch
		}

		label := glyph + sessionName(s)
		id := s.ID
		items = append(items, item{
			label: label, hint: where + " · " + status,
			search: fmt.Sprintf("%s %s @%s !%s", label, where, status, s.Agent),
			run:    func(m *Model) tea.Cmd { m.focus = onMain; return m.switchSession(id) },
		})
	}

	return items
}

// addProjectPrompt asks for a folder in the folder picker and adds it as a
// project.
func (m *Model) addProjectPrompt() tea.Cmd {
	start := m.ws
	if host, _ := proto.SplitHost(start); host != "" { // the picker reads this machine's folders
		start, _ = os.UserHomeDir()
	}

	m.modal = newDirPicker(m, "Add Project", "Add", start, func(_ *Model, dir string) tea.Cmd {
		return func() tea.Msg {
			var root string
			if err := proto.Call("project.add", map[string]string{"path": dir}, &root); err != nil {
				return flashMsg{err.Error(), true}
			}

			return flashMsg{"added " + root, false}
		}
	})

	return nil
}

// completeEntries lists what a typed path can go on to, directories with a
// trailing slash. With dirsOnly the files are left out.
// ponytail: one directory read per keystroke; cache it if a slow mount shows.
func completeEntries(v string, dirsOnly bool) []string {
	dir, base := filepath.Split(v)

	read := expandHome(dir)
	if dir == "" {
		read = "."
	}

	entries, err := os.ReadDir(read)
	if err != nil {
		return nil
	}

	var out []string

	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, base) || strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".") {
			continue
		}

		st, err := os.Stat(filepath.Join(read, name)) // links to directories too
		switch {
		case err == nil && st.IsDir():
			out = append(out, dir+name+"/")
		case !dirsOnly:
			out = append(out, dir+name)
		}
	}

	return out
}

func expandHome(p string) string {
	if rest, ok := strings.CutPrefix(p, "~"); ok {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, rest)
		}
	}

	return p
}

// termSize is a size a terminal asked of a session.
type termSize struct {
	id         string
	cols, rows int
}

// term renders the active session's screen, fetched from the daemon.
type term struct {
	id              string
	scr             proto.Screen
	scroll          int
	fetching, again bool
	flight          string   // the session of the screen on its way
	sized           termSize // the size last asked for: only a change resizes the session
	seq             int      // that screen's number: an older one landing late is no news
	// sel is a drag over the screen: anchor and end, as column and line
	// (lineAt), so it stays on its text as the screen scrolls; selecting
	// while the button is down. The release copies it.
	sel       [2][2]int
	hasSel    bool
	selecting bool
	find      termFind   // ⌃f: VS Code's terminal find widget
	link      *linkHover // the link under the pointer, which ctrl+click follows
	followed  bool       // a ctrl+click followed a link: its release is not the app's either
}

// lineAt is the line on screen row y, counted as Screen.Pushed counts: the
// screen scrolled back by scroll starts at Pushed-scroll. A line keeps its
// number as output scrolls it, and as a full scrollback drops lines above
// it. The alternate screen has no scrollback.
func (t *term) lineAt(y int) int {
	if t.scr.AltScreen {
		return y
	}

	return t.pushed() - t.scroll + y
}

// readBase is the number lineAt gives line 0 of the text searched and copied:
// session.read's, the oldest scrollback line, or the screen's first for an app
// that scrolls itself, whose screen is all of it.
func (t *term) readBase() int {
	if t.ownScroll() {
		return t.lineAt(0)
	}

	return t.pushed() - t.scr.Scrollback
}

// pushed is Screen.Pushed, or for a daemon too old to send it the
// scrollback, which it equals until the scrollback is full.
func (t *term) pushed() int { return max(t.scr.Pushed, t.scr.Scrollback) }

// selEnds are the selection's ends in text order.
func (t *term) selEnds() (p, q [2]int) {
	p, q = t.sel[0], t.sel[1]
	if p[1] > q[1] || p[1] == q[1] && p[0] > q[0] {
		p, q = q, p
	}

	return p, q
}

// selCols is the selection's columns on line n, [a, b), none when b <= a.
func (t *term) selCols(n int) (a, b int) {
	p, q := t.selEnds()
	if !t.hasSel || n < p[1] || n > q[1] {
		return 0, 0
	}

	a, b = 0, wideCols
	if n == p[1] {
		a = p[0]
	}

	if n == q[1] {
		b = q[0] + 1
	}

	return a, b
}

// selRange is the selection's columns on screen row y.
func (t *term) selRange(y int) (a, b int) { return t.selCols(t.lineAt(y)) }

// mark draws the selection on screen row y as reverse video.
func (t *term) mark(y int, line string) string {
	a, b := t.selRange(y)
	if b <= a {
		return line
	}

	return ansi.Cut(line, 0, a) + "\x1b[7m" + ansi.Strip(ansi.Cut(line, a, b)) + "\x1b[0m" + ansi.Cut(line, b, wideCols)
}

// selText is the selected text on screen, lines trimmed on the right.
func (t *term) selText() string {
	top := t.lineAt(0)

	return t.cutSel(func(n int) (string, bool) {
		if n < top || n-top >= len(t.scr.Lines) {
			return "", false
		}

		return ansi.Strip(t.scr.Lines[n-top]), true
	})
}

// cutSel is the selection cut out of the plain lines text gives by number,
// lines trimmed on the right; lines text does not have are left out.
func (t *term) cutSel(text func(n int) (string, bool)) string {
	p, q := t.selEnds()

	var out []string

	for n := p[1]; t.hasSel && n <= q[1]; n++ {
		if line, ok := text(n); ok {
			a, b := t.selCols(n)
			out = append(out, strings.TrimRight(ansi.Cut(line, a, b), " "))
		}
	}

	return strings.Join(out, "\n")
}

// copySel puts the selection on the clipboard. Rows scrolled out of view
// since the drag began come from session.read, which holds them all.
func (t *term) copySel(id string) tea.Cmd {
	p, q := t.selEnds()
	if top := t.lineAt(0); p[1] >= top && q[1] < top+len(t.scr.Lines) || t.ownScroll() {
		text := t.selText()
		return setClipboard(text, fmt.Sprintf("copied %d characters", utf8.RuneCountInString(text)))
	}

	sel := term{sel: t.sel, hasSel: true} // as it is now: the mouse may start another
	base := t.readBase()

	return func() tea.Msg {
		var all string
		if err := proto.Call("session.read", proto.ReadParams{ID: id, Scrollback: true}, &all); err != nil {
			return flashMsg{"copy: " + err.Error(), true}
		}

		lines := strings.Split(all, "\n")
		text := sel.cutSel(func(n int) (string, bool) {
			if n -= base; n < 0 || n >= len(lines) {
				return "", false
			}

			return lines[n], true
		})

		return setClipboard(text, fmt.Sprintf("copied %d characters", utf8.RuneCountInString(text)))()
	}
}

type screenMsg struct {
	id  string
	scr proto.Screen
	err error
	seq int // takeoff's
}

// fetchScreen refreshes the session of every group on screen and the Terminal
// panel's shell, each taking its session to its size: what calls it changed
// the layout or the sessions, a user acted here, or the tick came by, which
// takes back a session a TUI gone left at its size.
func (m *Model) fetchScreen() tea.Cmd {
	m.tv.sized = termSize{}
	m.eachGroup(func() { m.term.sized = termSize{} })

	cmds := []tea.Cmd{m.fetchTerm()}
	if !m.tiled() {
		return tea.Batch(append(cmds, m.fetchMain())...)
	}

	m.eachGroup(func() { cmds = append(cmds, m.fetchMain()) })

	return tea.Batch(cmds...)
}

// fetchSession refreshes the terminals showing session id, the only ones its
// output changed.
func (m *Model) fetchSession(id string) tea.Cmd {
	var cmds []tea.Cmd

	if id == m.tv.id {
		cmds = append(cmds, m.fetchTerm())
	}

	if !m.tiled() {
		if id == m.sess {
			cmds = append(cmds, m.fetchMain())
		}

		return tea.Batch(cmds...)
	}

	m.eachGroup(func() {
		if m.sess == id {
			cmds = append(cmds, m.fetchMain())
		}
	})

	return tea.Batch(cmds...)
}

// ownSize is the size to send with a screen of session id: none unless this
// terminal's room changed, or fetchScreen asked for it. A size with the fetch
// an output brings would take the session back from a TUI of another size,
// whose fetch for the redraw takes it again.
func (t *term) ownSize(id string, cols, rows int) (int, int) {
	s := termSize{id, cols, rows}
	if t.sized == s {
		return 0, 0
	}

	t.sized = s

	return cols, rows
}

// takeoff numbers a screen of session id for t, false while one is on its way
// and only asking for another after it. A screen of another session held
// nothing up: it lands on no terminal.
func (m *Model) takeoff(t *term, id string) (int, bool) {
	if t.fetching && t.flight == id {
		t.again = true
		return 0, false
	}

	m.flights++
	t.fetching, t.again, t.flight, t.seq = true, false, id, m.flights

	return t.seq, true
}

func (m *Model) fetchMain() tea.Cmd {
	t := &m.term
	if m.sess == "" || m.w == 0 || !m.showsSession() {
		return nil
	}

	seq, ok := m.takeoff(t, m.sess)
	if !ok {
		return nil
	}

	// One column less than the view: the scrollbar has it.
	p := proto.ScreenParams{ID: m.sess, Cols: max(m.mainW()-1, 1), Rows: m.sessH(), Scroll: t.scroll}

	if t.id == m.sess { // the scroll counts back from this screen
		p.Pushed = t.scr.Pushed
	}

	p.Cols, p.Rows = t.ownSize(p.ID, p.Cols, p.Rows)
	m.kitty.want(&p)

	return func() tea.Msg {
		var scr proto.Screen

		err := proto.Call("session.screen", p, &scr)

		return screenMsg{p.ID, scr, err, seq}
	}
}

// onScreen routes a screen to whichever terminal asked for it.
func (m *Model) onScreen(msg screenMsg) tea.Cmd {
	for _, p := range m.grid.leaves() {
		if p != m.cur && p.g.sess == msg.id && p.g.term.seq == msg.seq { // a group without the keyboard asked for it
			var cmd tea.Cmd

			m.within(p, func() { cmd = m.onScreen(msg) })

			return cmd
		}
	}

	for _, t := range []struct {
		t     *term
		want  string
		fetch func() tea.Cmd
	}{{&m.term, m.sess, m.fetchMain}, {&m.tv.term, m.tv.id, m.fetchTerm}} {
		if msg.id != t.want || msg.seq != t.t.seq {
			continue
		}

		t.t.fetching = false

		var find tea.Cmd

		if msg.err == nil {
			if t.t.id == msg.id && t.t.scroll > 0 { // the page moved up with its text, as the daemon moved it
				t.t.scroll += msg.scr.Pushed - t.t.scr.Pushed
			}

			t.t.id, t.t.scr = msg.id, msg.scr
			if t.t.scroll = min(t.t.scroll, msg.scr.Scrollback); t.t.ownScroll() { // back on its own live view
				t.t.scroll = 0
			}

			find = t.t.refind(m)
		} else {
			t.t.sized = termSize{} // it may never have arrived
		}

		if t.t.again {
			t.t.again = false
			return tea.Batch(find, t.fetch()) // its own screen: another's flight must not set its again
		}

		if find != nil {
			return find
		}
	}

	return nil
}

// sessTab is one chip of the session strip or the Terminal's, whose last one
// is the + that opens another shell.
type sessTab struct {
	id     string
	x, w   int
	label  string
	tip    string // the session's whole name, when label cuts it
	active bool
	plus   bool
	bg     color.Color // session_highlight's tint
}

// spaceSessions are the sessions of the workspace in view the main area
// shows: its agents' and its plain terminals, which have tabs there too,
// not the Terminal panel's shells.
func (m *Model) spaceSessions() []proto.Session {
	return slices.DeleteFunc(slices.Clone(m.sessions), func(s proto.Session) bool { return s.Agent == termAgent || s.Workspace != m.ws })
}

// mainSessions are the sessions the Sessions tree lists: the agents'
// (harness), not a plain terminal, whose tab is all there is of it, nor the
// Terminal panel's shells.
func (m *Model) mainSessions() []proto.Session {
	return slices.DeleteFunc(slices.Clone(m.sessions), func(s proto.Session) bool { return s.Agent == termAgent || !m.harness(s) })
}

// plainTerms are the [agents] presets that start a terminal, not an agent.
var plainTerms = []string{"shell", termAgent, "browser"}

// harness reports session s an agent's: started from an [agents] preset
// other than plainTerms, or running one in its shell.
func (m *Model) harness(s proto.Session) bool {
	return !slices.Contains(plainTerms, s.Agent) && len(m.st.Agents[s.Agent]) > 0 || m.runsAgent(s)
}

// endTerm ends session id when it is a plain terminal, whose tab closing
// is the end of it; an agent's runs on in Sessions.
func (m *Model) endTerm(id string) tea.Cmd {
	if s := m.session(id); s == nil || m.harness(*s) {
		return nil
	}

	return do("session.kill", map[string]string{"id": id})
}

// termSessions are the shells of the Terminal panel: the workspace's, whichever
// session is shown.
func (m *Model) termSessions() []proto.Session {
	return slices.DeleteFunc(slices.Clone(m.sessions), func(s proto.Session) bool { return !m.termOwned(s) })
}

// termOwned reports a shell belonging to the Terminal panel as it stands: the
// sessions of a worktree share its shells.
func (m *Model) termOwned(s proto.Session) bool {
	return s.Agent == termAgent && s.Workspace == m.ws
}

// attachTerm points the panel at a shell of the workspace in view — the one it
// had when that still fits, else the first — and reports whether it found one.
func (m *Model) attachTerm() bool {
	if s := m.session(m.tv.id); s != nil && m.termOwned(*s) {
		return true
	}

	m.tv.id, m.tv.term = "", term{}

	ss := m.termSessions()
	if len(ss) == 0 {
		return false
	}

	m.tv.id = ss[0].ID
	if tab := m.st.Terminals[m.ws].Tab; slices.ContainsFunc(ss, func(s proto.Session) bool { return s.ID == tab }) {
		m.tv.id = tab // the shell the workspace showed last
	}

	return true
}

// ensureTerm starts a shell for an open panel that has none to show: an open
// panel shows a shell, never an empty strip.
func (m *Model) ensureTerm() tea.Cmd {
	if m.attachTerm() || !m.termOpen() {
		return nil
	}

	return m.newTerm()
}

// tabGlyph is session s's glyph in a tab and its color, as Sessions draws
// them. A terminal's screen says nothing about an agent's state: a server
// printing logs, or a browser drawing frames, would read as working, and a
// browser shows its loading itself. Only an agent shows a glyph, one started
// by hand in a terminal too; a terminal or a browser gets "".
func (m *Model) tabGlyph(s proto.Session) (string, color.Color) {
	if (s.Agent == termAgent || s.Agent == "browser") && !m.runsAgent(s) {
		return "", nil
	}

	g, c := sessionGlyph(s)

	return m.spin(g, s), c
}

// tint is c percent of the way from the terminal's background to it: at 7 a
// session tab's fill, its glyph's color much softer. nil for a color that is
// not RGB, an ANSI palette's.
func (m *Model) tint(c color.Color, percent uint32) color.Color {
	bg := hex(ifElse(pal.light, "#ffffff", "#000000"))
	if m.bg != "" {
		bg = hex(m.bg)
	}

	if !isRGB(c) || !isRGB(bg) {
		return nil
	}

	// Mixed in sRGB as VS Code flattens a translucent color: lipgloss's
	// Blend1D allocates its whole gradient, every frame.
	r1, g1, b1, _ := c.RGBA()
	r2, g2, b2, _ := bg.RGBA()
	mix := func(a, b uint32) uint8 { return uint8((percent*a + (100-percent)*b) / 100 >> 8) }

	return color.RGBA{mix(r1, r2), mix(g1, g2), mix(b1, b2), 255}
}

// sessLabel is session s's tab label in a strip with room cells for tabs,
// its ✕ shown when closable, and its tip when the label cuts its name.
func (m *Model) sessLabel(s proto.Session, closable bool, room int) (label, tip string) {
	glyph, _ := m.tabGlyph(s)
	if glyph != "" {
		glyph += " "
	}

	if host, _ := proto.SplitHost(s.ID); host != "" { // the frame title names the host
		glyph += icRemote.s() + " "
	}

	name, end := ansi.Truncate(m.fx.text("sess:"+s.ID, fullName(s)), 32, "…"), " "+tabClose(closable)
	// A name too long for the strip on its own is cut, so every tab, the
	// active one above all, can show; its tip has it whole.
	frame := ansi.StringWidth(" "+glyph+end) + tabGap
	if ansi.StringWidth(name) > room-frame {
		name = ansi.Truncate(name, max(room-frame, 1), "…")
	}

	if full := fullName(s); full != sessionName(s) || ansi.StringWidth(full) > room-frame {
		tip = full
	}

	return " " + glyph + name + end, tip
}

func (m *Model) tabsFor(w int, sessions []proto.Session, active string) []sessTab {
	labels, tips, widths, total, at := make([]string, len(sessions)), make([]string, len(sessions)), make([]int, len(sessions)), 0, -1

	for i, s := range sessions {
		if s.ID == active {
			at = i
		}

		labels[i], tips[i] = m.sessLabel(s, s.ID == active || s.ID == m.overTab, w)
		widths[i] = ansi.StringWidth(labels[i])
		total += widths[i] + tabGap
	}

	// As the editor strip does: the tabs before the active one give way
	// until it fits.
	start := 0
	for total > w && start < at {
		total -= widths[start] + tabGap
		start++
	}

	var out []sessTab

	x := 0

	for i := start; i < len(sessions) && x+widths[i]+tabGap <= w; i++ {
		s := sessions[i]
		out = append(out, sessTab{id: s.ID, x: x, w: widths[i], label: labels[i], tip: tips[i], active: s.ID == active, bg: m.highlight(s)})
		x += widths[i] + tabGap
	}

	return out
}

// shells are the programs a session waits in; anything else running in one
// names its tab.
var shells = []string{"bash", "zsh", "fish", "sh", "dash", "ksh", "tcsh", "nu", "elvish", "xonsh"}

// sessionName is what a session's tab says: its fullName, cut to 32 cells.
func sessionName(s proto.Session) string { return ansi.Truncate(fullName(s), 32, "…") }

// fullName is a session's whole name: its own, a browser's page title or
// "browser", else what runs in it, in the words of its terminal title, else
// its agent, or its shell's program.
func fullName(s proto.Session) string {
	name := s.Agent
	switch {
	case s.Name != "":
		name = s.Name

	case s.Agent == "browser": // not its program, which is electron for terminal-browser
		name = cmp.Or(cleanTitle(s.Title), s.Agent)

	case s.Program != "" && !slices.Contains(shells, s.Program):
		name = s.Program
		if t := cleanTitle(s.Title); t != "" {
			name = t
		}

	case s.Agent == termAgent && len(s.Cmd) > 0:
		name = filepath.Base(s.Cmd[0])
	}

	return name
}

// cleanTitle drops the status glyphs a program puts before its terminal title.
func cleanTitle(t string) string {
	return strings.TrimSpace(strings.TrimLeftFunc(t, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }))
}

// sessionMenu is a session tab's right click menu.
func (m *Model) sessionMenu(id string) tea.Cmd {
	end := []item{{label: "Kill Session…", run: func(m *Model) tea.Cmd { return m.confirmKill(id) }}}
	if s := m.session(id); s != nil && canSleep(*s) {
		end = slices.Insert(end, 0, item{label: "Sleep Session", run: func(m *Model) tea.Cmd { return m.sleepSession(id) }})
	}

	top := []item{{label: "Rename…", run: func(m *Model) tea.Cmd { return m.renameSession(id) }}}
	if s := m.session(id); s != nil {
		top = append(top, item{label: flagLabel(*s), run: func(m *Model) tea.Cmd { return m.flagSession(id) }})
	}

	if m.canMove(m.session(id)) {
		top = append(top, item{label: "Move to Profile…", run: func(m *Model) tea.Cmd { return m.moveProfile(id) }})
	}

	m.modal = newMenu("", m.mouseX, m.mouseY, menuGroups(top, end)...)

	return nil
}

// canSleep reports a session that can be put to sleep: one with a process
// to stop.
func canSleep(s proto.Session) bool { return s.Status != "asleep" && s.Status != "exited" }

// sleepSession puts session id to sleep, asking first while it works: the
// turn stops, the conversation is kept.
func (m *Model) sleepSession(id string) tea.Cmd {
	s := m.session(id)
	if s == nil || !canSleep(*s) {
		return nil
	}

	run := func(*Model) tea.Cmd { return do("session.sleep", map[string]string{"id": id}) }
	if s.Status != "running" {
		return run(m)
	}

	m.modal = newDialog("Put "+sessionName(*s)+" to sleep? It is working: the turn stops, the conversation is kept.",
		item{label: "Sleep Session", run: run}, cancelItem())

	return nil
}

// wokeMsg is session.wake's answer for session id.
type wokeMsg struct {
	id  string
	err error
}

// wake brings asleep session id back: its process starts again and its
// agent continues the conversation. One wake at a time; keys typed into the
// session meanwhile are dropped (term.key).
func (m *Model) wake(id string) tea.Cmd {
	if to := m.carrying[id]; to != "" { // woken as it goes, it would run on both machines
		return flash("it is moving to "+to+": it wakes there", false)
	}

	if s := m.session(id); s == nil || s.Status != "asleep" || m.waking[id] {
		return nil
	}

	if m.waking == nil {
		m.waking = map[string]bool{}
	}

	m.waking[id] = true

	return func() tea.Msg {
		return wokeMsg{id, proto.Call("session.wake", map[string]string{"id": id}, nil)}
	}
}

// flagLabel is the menu item that puts session s's flag on or takes it off.
func flagLabel(s proto.Session) string {
	if s.Flagged {
		return "Remove Flag"
	}

	return "Flag to Come Back To"
}

// flagSession puts session id's flag on, or takes it off: a flagged session
// keeps its tint until then, opened or not.
func (m *Model) flagSession(id string) tea.Cmd {
	s := m.session(id)
	if s == nil {
		return nil
	}

	s.Flagged = !s.Flagged // at once; the daemon's list follows

	return do("session.flag", map[string]any{"id": id, "flagged": s.Flagged})
}

// renameSession names a session's tab; an empty name goes back to naming it by
// what runs in it.
func (m *Model) renameSession(id string) tea.Cmd {
	s := m.session(id)
	if s == nil {
		return nil
	}

	m.modal = newPrompt("Rename session · empty names it by what runs", s.Name, func(m *Model, v string) tea.Cmd {
		if s := m.session(id); s != nil {
			s.Name = v // at once; the daemon's list follows
		}

		return do("session.rename", map[string]string{"id": id, "name": v})
	})

	return nil
}

// sessionButtons are the buttons at the right end of the session's strip, shown
// always as the editor's are: maximize or restore the group while there are others,
// and close.
func (m *Model) sessionButtons() []rowAction {
	tip := "Close (keeps running)"
	if s := m.session(m.sess); s != nil && !m.harness(*s) {
		tip = "Close"
	}

	acts := append(append(m.sideToggle(1), m.maxAct()...), rowAction{g: icClose, tip: tip, run: func(m *Model) tea.Cmd { return tea.Batch(m.endTerm(m.sess), m.hideSession()) }})
	layoutRight(acts, m.mainW(), 2)

	return acts
}

// sessBtnW is the room the buttons take at the right end of the strip, with a
// cell before them.
func (m *Model) sessBtnW() int {
	n := 1
	for _, a := range m.sessionButtons() {
		n += a.w
	}

	return n
}

// tabsEnd is the column after a strip's last tab, its + included.
func tabsEnd(tabs []sessTab) int {
	if len(tabs) == 0 {
		return 0
	}

	t := tabs[len(tabs)-1]

	return t.x + t.w
}

// sessionHint is what the session in view has to say at the right end of its
// strip: that it exited, how far it is scrolled back, or where the keyboard
// goes.
func (m *Model) sessionHint() (string, lipgloss.Style) {
	s := m.session(m.sess)
	if s == nil {
		return "", plain
	}

	switch {
	case m.carrying[s.ID] != "":
		return " moving to " + m.carrying[s.ID] + "… ", fg(pal.warn)
	case m.waking[s.ID]:
		return " waking… ", fg(pal.warn)
	case s.Status == "asleep":
		return " asleep · any key wakes it ", dim
	case s.Status == "exited":
		return fmt.Sprintf(" exited %d · x in Agents to close ", s.ExitCode), fg(pal.errc)
	case m.term.scroll > 0:
		return fmt.Sprintf(" scrollback -%d ", m.term.scroll), fg(pal.warn)
	case m.focus == offMain: // another group has the keyboard: a click gives it this one
		return "", plain
	case m.focus != onMain:
		return " ^] focus ", dim
	case m.anyFolded():
		return " ^] sidebar ", dim
	}

	return "", plain
}

// runsAgent reports an agent in the foreground of terminal s, claude typed
// at its prompt: the daemon reads its screen as it
// does an agent session's, so its state is worth a glyph.
func (m *Model) runsAgent(s proto.Session) bool {
	for name, cmd := range m.st.Agents {
		if !slices.Contains(plainTerms, name) && len(cmd) > 0 && filepath.Base(cmd[0]) == s.Program {
			return true
		}
	}

	return false
}

// newTermTip is the tip of the Terminal strip's +.
const newTermTip = "New Terminal  ^⇧`"

// tabSegs draws a strip's tabs, tab over in hover_bg and the ✕ of tab overX
// raised.
func tabSegs(tabs []sessTab, over, overX string) []seg {
	var segs []seg

	for _, t := range tabs {
		if t.plus {
			if over == plusTab {
				segs = append(segs, sgOwn(t.label, fg(pal.headerAccent).Background(pal.hoverBg)))
				continue
			}

			segs = append(segs, sg(t.label, fg(pal.headerAccent)))

			continue
		}

		bg := t.bg
		if t.id == over {
			bg = cmp.Or(pal.barActiveBg, pal.hoverBg)
		}

		chip := tabChip(t.label, t.active, bg)
		if t.id == overX {
			chip = closeHot(chip)
		}

		segs = append(segs, chip...)
	}

	return segs
}

func (t *term) view(m *Model, w, _ int) []string {
	if m.session(m.sess) == nil || t.id != m.sess {
		return nil
	}

	lines := slices.Clone(t.scr.Lines)
	for i := range lines {
		lines[i] = t.mark(i, t.paintFind(i, t.paintLink(m, i, lines[i])))
	}

	return m.withBar(lines, w, t.bar(len(lines)), m.barState("session"))
}

// bar is the terminal's scrollbar: its scrollback above the h rows it shows;
// none for an app that scrolls itself.
func (t *term) bar(h int) vbar {
	if t.ownScroll() {
		return vbar{h, h, 0}
	}

	return vbar{t.scr.Scrollback + h, h, t.scr.Scrollback - t.scroll}
}

// ownScroll reports an app that scrolls itself: on the alternate screen,
// which keeps no scrollback, or taking the mouse, as claude's fullscreen view
// does, whose scrollback is what scrolled off its redraws, not its history.
// The wheel and pgup/pgdn go to it.
func (t *term) ownScroll() bool { return t.scr.AltScreen || t.scr.Mouse }

// barMouse starts a drag on terminal t's scrollbar (id names it) from a
// left click at row y of its screen, at screen row sy.
func (m *Model) barMouse(t *term, id string, y, sy int) tea.Cmd {
	geo := func() vbar { return t.bar(len(t.scr.Lines)) }

	return m.barClick(id, y, sy-y, geo, func(top int) tea.Cmd {
		prev := t.scroll
		if t.scroll = max(min(t.scr.Scrollback-top, t.scr.Scrollback), 0); t.scroll != prev {
			return m.fetchScreen()
		}

		return nil
	})
}

// key sends a key to the terminal's app. pgup and pgdn (shift too, as VS
// Code's) page the scrollback instead, as the wheel does, unless the app
// scrolls itself.
func (t *term) key(m *Model, id string, k tea.KeyPressMsg) tea.Cmd {
	if !t.ownScroll() {
		switch k.String() {
		case "pgup", "shift+pgup":
			return t.scrollBy(m, len(t.scr.Lines))
		case "pgdown", "shift+pgdown":
			return t.scrollBy(m, -len(t.scr.Lines))
		}
	}

	key := k.Key()
	t.hasSel = false

	s := m.session(id)
	if id == "" || (s != nil && s.Status == "exited") {
		return nil
	}

	// The key wakes it rather than reach a process not there; while it wakes,
	// keys are dropped: typed ahead of the agent, they would garble the
	// command that resumes it.
	if s != nil && (s.Status == "asleep" || m.waking[id]) {
		return m.wake(id)
	}

	t.scroll, t.sized = 0, termSize{} // the TUI typed in takes the session to its size

	m.inputs <- proto.InputParams{ID: id, Keys: []proto.Key{{Code: key.Code, Mod: int(key.Mod), Text: key.Text}}}

	return nil
}

func (t *term) mouse(m *Model, id string, msg tea.MouseMsg, x, y int) tea.Cmd {
	mo := msg.Mouse()

	if y < 0 {
		return nil
	}

	if _, motion := msg.(tea.MouseMotionMsg); motion && mo.Button == tea.MouseNone {
		if t.link = t.linkAt(m, id, x, y); t.link != nil {
			t.link.sx, t.link.sy = mo.X, mo.Y
		}

		return nil // ponytail: hover motion is not forwarded; apps using any-event mouse mode miss it
	}

	_, click := msg.(tea.MouseClickMsg)
	if click {
		t.followed = false // the last one's release may have gone to the editor it opened
	}

	follow := click && mo.Button == tea.MouseLeft && mo.Mod&(tea.ModCtrl|tea.ModSuper) != 0
	if follow || click && mo.Button == tea.MouseRight {
		if h := t.linkAt(m, id, x, y); h != nil {
			t.followed = true // ahead of the app, as VS Code's terminal follows a link in a mouse app too

			if follow {
				return m.followLink(*h)
			}

			return m.linkMenu(*h, mo.X, mo.Y)
		}
	}

	if _, release := msg.(tea.MouseReleaseMsg); release && t.followed {
		t.followed = false
		return nil
	}

	if t.scr.Mouse && t.scroll == 0 && !t.selecting {
		pm := &proto.Mouse{X: x, Y: y, Button: int(mo.Button), Mod: int(mo.Mod)}

		switch msg.(type) {
		case tea.MouseClickMsg:
			pm.Kind = "click"
		case tea.MouseReleaseMsg:
			pm.Kind = "release"
		case tea.MouseMotionMsg:
			pm.Kind = "motion"
		case tea.MouseWheelMsg:
			pm.Kind = "wheel"
		}

		m.inputs <- proto.InputParams{ID: id, Mouse: pm}

		return nil
	}
	// A left drag selects; the release copies it. ponytail: no word or line
	// selection on double click, no shift-extend.
	if mo.Button == tea.MouseLeft {
		switch msg.(type) {
		case tea.MouseClickMsg:
			n := t.lineAt(y)
			t.sel, t.hasSel, t.selecting = [2][2]int{{x, n}, {x, n}}, true, true

		case tea.MouseMotionMsg:
			if t.selecting {
				t.sel[1] = [2]int{x, t.lineAt(y)}
			}

		case tea.MouseReleaseMsg:
			if !t.selecting {
				break
			}

			t.selecting = false
			if t.sel[0] == t.sel[1] {
				t.hasSel = false
				break
			}

			return t.copySel(id)
		}

		return nil
	}

	if w, ok := msg.(tea.MouseWheelMsg); ok {
		return t.wheel(m, id, w.Button == tea.MouseWheelUp)
	}

	return nil
}

// wheel is a wheel turn over a terminal the app did not take as a mouse
// event: three lines through the scrollback, or on the alternate screen,
// which has none, three arrows, as xterm's and VS Code's alternate scroll.
func (t *term) wheel(m *Model, id string, up bool) tea.Cmd {
	if t.scr.AltScreen {
		key := proto.Key{Code: tea.KeyDown}
		if up {
			key.Code = tea.KeyUp
		}

		m.inputs <- proto.InputParams{ID: id, Keys: []proto.Key{key, key, key}}

		return nil
	}

	if up {
		return t.scrollBy(m, 3)
	}

	return t.scrollBy(m, -3)
}

// scrollBy moves n lines up the scrollback, down for a negative n, held
// between the live screen and the oldest line.
func (t *term) scrollBy(m *Model, n int) tea.Cmd {
	prev := t.scroll
	if t.scroll = max(min(t.scroll+n, t.scr.Scrollback), 0); t.scroll != prev {
		return m.fetchScreen()
	}

	return nil
}

func (m *Model) onNewSession(s proto.Session) tea.Cmd {
	m.ag.kept = nil // asked for: its project may go on top

	if m.session(s.ID) == nil {
		m.sessions = append(m.sessions, s)
	}

	if s.Agent == termAgent { // it belongs to a Terminal panel
		if !m.termOwned(s) { // another workspace's, opened from a script
			return loadSessions()
		}

		m.tv.id, m.tv.scroll = s.ID, 0
		if m.termRows() > 0 {
			m.focus = onPanel
			return tea.Batch(m.fetchScreen(), loadSessions())
		}

		return tea.Batch(m.showView(viewTerm), loadSessions())
	}

	m.clock++
	m.recent[viewAgents] = m.clock

	return tea.Batch(m.openSession(s.ID), loadSessions())
}

// openSession shows a session and gives it the keyboard.
func (m *Model) openSession(id string) tea.Cmd {
	m.focus = onMain
	return m.switchSession(id)
}

func (m *Model) onNewWorkspace(w proto.Workspace) tea.Cmd {
	if !slices.ContainsFunc(m.wss, func(x proto.Workspace) bool { return x.Path == w.Path }) {
		m.wss = append(m.wss, w)
	}

	switched := m.switchWorkspace(w.Path)
	m.flash("worktree "+w.Branch+" ready · n starts a session", false)

	return tea.Batch(switched, loadWorkspaces(), m.refreshGit())
}

// termAgent is the agent name of the Terminal panel's shells: they are
// ordinary sessions the daemon respawns, kept out of the Agents tree.
const termAgent = "terminal"

// termPanel is the Terminal view: shells of their own, with the tab strip the
// main area has. ⌃` opens it, and it docks and moves like any other view.
type termPanel struct {
	term
	id   string
	wide bool // Toggle Size to Content Width: the shell runs wider than the panel
	left int  // the first column shown while it does
}

// wideCols is the width the Terminal's shell gets with Toggle Size to Content
// Width on. ponytail: a fixed width where VS Code measures the longest line;
// the daemon's emulator cannot reflow what already wrapped.
const wideCols = 240

// termCols is the width the Terminal panel's shell runs at.
func (m *Model) termCols() int {
	w, _ := m.termBody()
	w = max(w-1, 1) // the scrollbar's column

	if m.tv.wide {
		return max(w, wideCols)
	}

	return w
}

// termFocused reports the keyboard in the Terminal, under the editor or in
// a column, on its Terminal tab: the panel's other tabs are lists.
func (m *Model) termFocused() bool {
	if m.ptab != ptTerm {
		return false
	}

	if m.focus == onPanel {
		return true
	}

	v, ok := m.viewOn(m.focus)

	return m.focus >= 0 && ok && v == viewTerm
}

// termPanelKey sends a key to the Terminal's shell; ⌥z toggles its size to
// content width instead, as in VS Code.
func (m *Model) termPanelKey(k tea.KeyPressMsg) tea.Cmd {
	if k.String() == "alt+z" {
		return m.toggleTermWide()
	}

	t := &m.tv
	if t.wide { // keep the cursor in view while typing; the scrollbar has a column
		w, _ := m.termBody()
		t.left = max(min(t.left, t.scr.CursorX), t.scr.CursorX-w+2, 0)
	}

	return t.key(m, t.id, k)
}

// termPanelMouse is the Terminal's mouse: a right click opens its menu, a
// sideways wheel pans a shell wider than the panel, the rest goes to the shell.
func (m *Model) termPanelMouse(msg tea.MouseMsg, x, y int) tea.Cmd {
	t, mo := &m.tv, msg.Mouse()
	w, _ := m.termBody()

	if cmd, ok := t.findMouse(m, t.id, msg, x, y, w); ok {
		return cmd
	}

	if _, click := msg.(tea.MouseClickMsg); click && mo.Button == tea.MouseRight && y >= 0 && t.linkAt(m, t.id, x+t.left, y) == nil { // a link's menu is its own
		return m.termMenu(mo.X, mo.Y)
	}

	if x == w-1 {
		m.overBar = barPoint{"terminal", y}

		if _, click := msg.(tea.MouseClickMsg); click && mo.Button == tea.MouseLeft && y >= 0 {
			return m.barMouse(&t.term, "terminal", y, mo.Y)
		}

		return nil
	}

	if _, wheel := msg.(tea.MouseWheelMsg); wheel && t.wide {
		if dx, ok := wheelX(mo); ok {
			t.left = max(0, min(t.left+dx, m.termCols()-w+1))

			return nil
		}
	}

	return t.mouse(m, t.id, msg, x+t.left, y)
}

func (m *Model) toggleTermWide() tea.Cmd {
	m.tv.wide, m.tv.left = !m.tv.wide, 0
	return m.fetchScreen()
}

// termMenu is the Terminal's right click menu, after VS Code's.
func (m *Model) termMenu(x, y int) tea.Cmd {
	id := m.tv.id
	if m.session(id) == nil {
		return nil
	}

	m.modal = newMenu("", x, y, menuGroups(
		[]item{
			{label: "Copy All", run: func(*Model) tea.Cmd { return copyTerminal(id) }},
			{label: "Paste", run: func(m *Model) tea.Cmd { return m.pasteInto(id) }},
		},
		[]item{{label: "Clear", run: func(m *Model) tea.Cmd { return m.clearTerm(id) }}},
		[]item{
			{label: "Rename…", run: func(m *Model) tea.Cmd { return m.renameSession(id) }},
			{label: "Kill Terminal…", run: func(m *Model) tea.Cmd { return m.confirmKill(id) }},
		},
		[]item{{label: "Toggle Size to Content Width", hint: "alt+z", run: func(m *Model) tea.Cmd { return m.toggleTermWide() }}})...)

	return nil
}

// copyTerminal puts a shell's text, its scrollback included, on the clipboard.
func copyTerminal(id string) tea.Cmd {
	return func() tea.Msg {
		var text string
		if err := proto.Call("session.read", map[string]any{"id": id, "scrollback": true}, &text); err != nil {
			return flashMsg{"copy: " + err.Error(), true}
		}

		return setClipboard(text, "copied the terminal")()
	}
}

// pasteInto types the system clipboard into a session as a bracketed paste.
func (m *Model) pasteInto(id string) tea.Cmd {
	inputs := m.inputs

	return func() tea.Msg {
		text, err := clipboardText()
		if err != nil {
			return flashMsg{"paste: " + err.Error(), true}
		}

		inputs <- proto.InputParams{ID: id, Paste: text}

		return nil
	}
}

// clearTerm clears a shell's screen with ⌃l.
// ponytail: the scrollback stays, where VS Code's Clear drops it too; that
// needs a reset call into the daemon's emulator.
func (m *Model) clearTerm(id string) tea.Cmd {
	m.tv.scroll = 0
	m.inputs <- proto.InputParams{ID: id, Text: "\x0c"}

	return m.fetchScreen()
}

// termBody is the shell's screen: the panel's body past the column of
// shells.
func (m *Model) termBody() (w, h int) {
	if n := m.termRows(); n > 0 { // the panel under the editor
		return max(m.area().w, 1), max(n-m.panelTop(), 1)
	}

	return max(m.panelRect().w, 1), max(m.bodyH(viewTerm)-termStripH, 1)
}

// fetchTerm asks for the Terminal panel's screen, sized to its column.
func (m *Model) fetchTerm() tea.Cmd {
	t := &m.tv
	if t.id == "" || !m.termShowing() {
		return nil
	}

	seq, ok := m.takeoff(&t.term, t.id)
	if !ok {
		return nil
	}

	_, h := m.termBody()

	p := proto.ScreenParams{ID: t.id, Cols: m.termCols(), Rows: h, Scroll: t.scroll}
	if t.term.id == t.id {
		p.Pushed = t.scr.Pushed
	}

	p.Cols, p.Rows = t.ownSize(p.ID, p.Cols, p.Rows)
	m.kitty.want(&p)

	return func() tea.Msg {
		var scr proto.Screen

		err := proto.Call("session.screen", p, &scr)

		return screenMsg{p.ID, scr, err, seq}
	}
}

// termShowing reports the panel being drawn, in a column or under the editor.
func (m *Model) termShowing() bool {
	if m.termRows() > 0 {
		return true
	}

	return m.termOpen() && m.shown(viewTerm)
}

// termPanelLines are the bottom panel: a border, or with panel_borders the
// editor's bottom edge and a top edge of its own, a strip of its tabs and
// buttons, the rule under it, then the tab's body, spanning the editor area
// like VS Code's panel. The border is the panel's sash, as a sidebar's edge
// is its: it lights heavy while the mouse rests on it or drags it.
func (m *Model) termPanelLines(w, h int) []string {
	x, sy := m.area().x, m.panelStripY()
	st, lit := m.sashStyle(termSash)

	var top []string // the bottom of a group's frame runs through the first

	switch {
	case m.bord() == 1 && m.termMax: // the screen's frame is the panel's
	case m.bord() == 1:
		// Its own edge is a scan line, a few pixels nearer the editor's than
		// a row: edges in the cells' middle are a whole row apart.
		fs, edge, own, under, over := m.frames(), "─", "⎻", m.frameStyle(onMain), m.frameStyle(onPanel)
		if lit { // both edges, whole, as a sidebar's facing edges light
			fs, edge, own, under, over = nil, "━", "━", st, st
		}

		top = []string{frameRun(fs, x, m.areaH(), w, edge, under), renderText(over, strings.Repeat(own, w))}

	case lit:
		top = []string{ruleRow(w, nil, st)}
	default:
		top = []string{frameRun(m.frames(), x, m.areaH(), w, "─", fg(pal.rulerBorder))}
	}

	return append(append(top, m.panelStrip(w, panelTabX, x, sy), m.panelRule(w, panelTabX, x, sy)), m.panelBody(w, h-m.panelTop())...)
}

// termLines are the panel in a column: its strip, the rule, then the tab's
// body.
func (m *Model) termLines(w, h int) []string {
	x, y := m.panelRect().x, m.barH(m.colOf(viewTerm))

	return append([]string{m.panelStrip(w, panelTabX, x, y), m.panelRule(w, panelTabX, x, y)}, m.panelBody(w, h-termStripH)...)
}

// panelRect is the room the panel has in its column.
func (m *Model) panelRect() rect { return m.colRect(m.colOf(viewTerm)) }

// panelTabX is where the panel's tabs start in its strip.
const panelTabX = 1

// termW is the width of the Terminal's strip: the editor area's, or its column's.
func (m *Model) termW() int {
	if m.termRows() > 0 {
		return m.area().w
	}

	return m.panelRect().w
}

// termButtons are the buttons at the right end of the Terminal's strip, shown
// always as the editor's are: the panel closes, under the editor it maximizes
// too.
func (m *Model) termButtons() []rowAction {
	var acts []rowAction

	if m.ptab == ptTerm { // VS Code's: a new shell, and the shell shown as a select
		acts = append(acts, rowAction{g: icAdd, tip: newTermTip, run: func(m *Model) tea.Cmd { return m.newTerm() }})
		if sel := m.termSelect(); sel != "" {
			acts = append(acts, rowAction{g: glyph{"select", sel, sel, sel}, tip: "Terminals", run: func(m *Model) tea.Cmd { return m.termPick() }})
		}
	}

	acts = append(acts, rowAction{g: icEllipsis, tip: "More Actions…", run: func(m *Model) tea.Cmd { return m.panelMenu() }})

	if m.termRows() > 0 {
		acts = append(acts, rowAction{
			g: ifElse(m.termMax, icRestore, icMax), tip: ifElse(m.termMax, "Restore Panel  ^⇧↓", "Maximize Panel  ^⇧↑"),
			run: func(m *Model) tea.Cmd { return m.maximizeTerminal(!m.termMax) },
		})
	}

	acts = append(acts, rowAction{g: icClose, tip: "Close Terminal  ^`", run: func(m *Model) tea.Cmd { return m.toggleTerminal() }})

	layoutRight(acts, m.termW(), 2)

	return acts
}

// termBtnW is the room the buttons take at the right end of the strip, with a
// cell before them.
func (m *Model) termBtnW() int {
	n := 1
	for _, a := range m.termButtons() {
		n += a.w
	}

	return n
}

// termScreen is the shell's screen, padded to h rows.
func (m *Model) termScreen(w, h int) []string {
	t := &m.tv

	tw := max(w-1, 0) // the scrollbar has the last column

	out := make([]string, 0, max(h, 0))
	for i := range max(h, 0) {
		if t.id == t.term.id && i < len(t.scr.Lines) {
			line := t.mark(i, t.paintFind(i, t.paintLink(m, i, t.scr.Lines[i])))
			if t.wide {
				line = ansi.Cut(line, t.left, t.left+tw)
			}

			out = append(out, line)
		}
	}

	return m.withBar(out, w, t.bar(h), m.barState("terminal"))
}

func (m *Model) termTabs(w int) []sessTab {
	tabs, x := m.tabsFor(w-3, m.termSessions(), m.tv.id), 0 // the + keeps its place after the tabs
	if len(tabs) > 0 {
		x = tabsEnd(tabs) + tabGap
	}

	return append(tabs, sessTab{x: x, w: 3, label: " + ", plus: true})
}

// termStripW is the room the tab strip has: the bottom panel keeps its buttons
// and the space before its tabs, a column its buttons. Rendering and hit tests
// share it.
func (m *Model) termStripW() int {
	if m.termRows() > 0 {
		return max(m.area().w-1-m.termBtnW(), 1)
	}

	return max(m.panelRect().w-m.termBtnW(), 1)
}

// focusTerminal opens the terminal when it is shut and puts the keyboard in it.
func (m *Model) focusTerminal() tea.Cmd {
	switch {
	case !m.termOpen():
		return m.toggleTerminal()
	case m.termPos() != "bottom":
		return m.showView(viewTerm)
	}

	m.focus = onPanel

	return m.fetchScreen()
}

// cycleTerm shows the next or the previous shell in the terminal.
func (m *Model) cycleTerm(d int) tea.Cmd {
	ts := m.termSessions()
	if len(ts) == 0 {
		return nil
	}

	i := slices.IndexFunc(ts, func(s proto.Session) bool { return s.ID == m.tv.id })
	m.tv.id, m.tv.scroll = ts[((i+d)%len(ts)+len(ts))%len(ts)].ID, 0

	return tea.Batch(m.openTerminalPanel(), m.fetchScreen())
}

func (m *Model) newTerm() tea.Cmd {
	return m.spawn(m.ws, termAgent, nil, "", nil) // the daemon picks the shell
}

// toggleTerminal is ⌃`: it opens the terminal where it is docked and focuses
// it, and closes it when it is already open, wherever the focus is.
func (m *Model) toggleTerminal() tea.Cmd {
	if m.termOpen() && m.termPos() != "bottom" && !m.shown(viewTerm) { // behind another tab: to the front
		return m.showView(viewTerm)
	}

	if m.termOpen() {
		m.termMax = false
		cmd := m.setTermOpen(false, nil)
		m.fixFocus()

		return tea.Batch(cmd, m.fetchScreen())
	}

	return tea.Batch(m.showTerminal(), m.startTerm())
}

// showTerminal opens the panel where it is docked and focuses it, leaving
// what it shows to the caller: startTerm's shell, or a new one.
func (m *Model) showTerminal() tea.Cmd {
	if m.termOpen() {
		return nil
	}

	cmd := m.setTermOpen(true, nil)
	if m.termPos() == "bottom" {
		m.focus = onPanel
		return cmd
	}

	return tea.Batch(cmd, m.showView(viewTerm))
}

// moveTerminal parks the panel under the editor, or as a tab of the sidebar
// next to it.
func (m *Model) moveTerminal(pos string) tea.Cmd {
	if pos != "bottom" {
		return m.moveView(viewTerm, b2i(pos == "right"))
	}

	cmd := m.setTermOpen(true, map[string]any{"terminal_position": pos})
	m.termMax, m.focus = false, onPanel

	return tea.Batch(cmd, m.startTerm())
}

// maximizeTerminal is ⌃⇧↑: the bottom panel takes the whole editor area, and
// ⌃⇧↓ (or ⌃⇧↑ again) gives it back.
func (m *Model) maximizeTerminal(on bool) tea.Cmd {
	if m.termPos() != "bottom" || !m.termOpen() {
		return flash("the terminal panel is not under the editor", true)
	}

	m.termMax, m.focus = on, onPanel

	return m.fetchScreen()
}

// startTerm shows a shell in the panel: the one it had, another that is still
// running, or a new one.
func (m *Model) startTerm() tea.Cmd {
	if cmd := m.ensureTerm(); cmd != nil {
		return cmd
	}

	return m.fetchScreen()
}

// sessStripH is the rows over a session's screen: its tab and the rule.
const sessStripH = 2

// termStripH is the same over the Terminal's.
const termStripH = sessStripH

// panelTopH is the rows over the bottom panel's screen: a border, as VS Code
// draws over its panel, then the strip and its rule.
const panelTopH = termStripH + 1

// panelTop is the rows over the bottom panel's body: panelTopH, with
// panel_borders the editor's bottom edge and the panel's own top edge for the
// border, only the strip and its rule under the screen's frame when it is
// maximized.
func (m *Model) panelTop() int {
	switch {
	case m.bord() == 0:
		return panelTopH
	case m.termMax:
		return termStripH
	}

	return panelTopH + 1
}

// panelStripY is the row of the bottom panel's strip.
func (m *Model) panelStripY() int { return m.areaH() + m.panelTop() - termStripH }
