package ui

import (
	"cmp"
	"fmt"
	"maps"
	"math"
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
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
)

const (
	agProject = iota
	agMachine // a host a project on several machines is on, a heading further down its line: folds, and holds what the project has there
	agEmpty   // a project's worktrees no session runs in, in one row: it opens on them
	agWorkspace
	agSession
	agLink // the dashed row that leads to an agMachine row; nothing selects it
	agSub  // a subagent the session above runs: seen, never selected; a click goes to its session
	agGap  // the blank row between projects; nothing selects it
	agMore // the caption over the projects not on top, counting them: folded until opened, last in the tree
)

// pickFor is how long a project with no session stays on top after a switch
// into it: a session started there keeps it, one not started sinks back.
const pickFor = 5 * time.Minute

// thisMachine names this machine where hosts are listed beside it.
const thisMachine = "This machine"

// hostInPhrase is a machine's name inside a phrase, "" being this one.
func hostInPhrase(name string) string {
	if name == "" || name == thisMachine {
		return "this machine"
	}

	return name
}

type agRow struct {
	kind    int
	project string
	ws      proto.Workspace
	s       *proto.Session   // agSession, agSub: one of Model.sessions
	ss      []*proto.Session // agProject, agMachine: every session of it, listed or not
	pinned  bool             // agProject: on any machine it is on
	bare    bool             // a project with no session: one row under agMore, dimmed, no fold
	tail    bool             // a row under agMore: a tight list, no rule between its projects
	many    bool             // a project on several machines (leads): its heading, over what this one has and an agMachine row for each host
	closed  bool             // a project heading or agMachine row that lists nothing under it, an agEmpty or agMore row shut
	count   int              // agEmpty, agMore: how many worktrees or projects it stands for
	sub     *proto.Subagent
	job     bool   // agSub: a recurring job the session's agent set up, not a subagent
	depth   int    // how deep it sits in its project: 0 right under the heading, 1 in a linked worktree
	tree    string // the tree's lines before its symbol, on a heading the dot they start at (treeLines)
}

// agents is the Project → Workspace → Session tree.
type agents struct {
	l         list
	collapsed map[string]bool
	folded    []string             // the collapsed keys, saved; the one folded last first
	opened    map[string]bool      // projects under agMore opened in place, until one of their sessions wakes; moreKeys of the agEmpty and agMore rows opened
	picked    map[string]time.Time // projects with no session switched into: on top till pickFor is up, or a session wakes
	kept      map[string]bool      // the projects on top while the list is in use (hold), nil at rest
	killed    []string             // sessions killed from here: the order settles once the list is without one
	before    struct {             // the list before its last change, for clickGrace
		rows []agRow
		top  int
		at   time.Time
	}
	laid    []agRow   // rows as the last frame laid them out, nil once a message may have changed them (Update)
	drawn   []agDrawn // the rows drawn last, each where its place in the list falls among as many as show
	buttons struct {  // the buttons on the row under the pointer, as the last frame drew them
		row  agRow
		acts []rowAction
	}
	hostX int // where the host's name starts on that row
}

// clickGrace is how long after the list changed under the pointer a press is
// still aimed at the rows before the change.
const clickGrace = 150 * time.Millisecond

// pointerRest is how long after its last move a pointer over the list still
// holds the projects on top: one left lying there would keep a woken one down.
const pointerRest = 10 * time.Second

type newSessionMsg proto.Session

func (a *agents) rows(m *Model) []agRow {
	if m.drawing && a.laid != nil {
		return a.laid
	}

	q := m.query(viewAgents)

	rows := a.treeRows(m, nil, q, false)
	if q != "" {
		rows = matching(q, rows)
	}

	return treeLines(a.spread(rows), m.dotJoins)
}

// spread puts the subagents a session runs, then the recurring jobs its agent
// set up, under its row, the dashed row before a host's, and a blank row
// between two projects unless both are folded, and before agMore: a run of the
// folded, and all under agMore, is one tight list.
func (a *agents) spread(rows []agRow) []agRow {
	n := len(rows)

	for i := range rows {
		if r := &rows[i]; r.kind == agSession {
			n += len(r.s.Subagents) + len(r.s.Schedules)
		} else if r.heads() || r.kind == agMore {
			n++
		}
	}

	out := make([]agRow, 0, n)

	for i := range rows {
		r := &rows[i]
		if i > 0 && (r.kind == agMore || r.kind == agProject && !r.tail && (!a.collapsed[r.project] || rows[i-1].kind != agProject)) {
			out = append(out, agRow{kind: agGap})
		}

		if r.kind == agMachine {
			out = append(out, agRow{kind: agLink, project: r.project})
		}

		out = append(out, *r)
		if r.kind != agSession {
			continue
		}

		for j := range r.s.Subagents {
			out = append(out, agRow{kind: agSub, project: r.project, ws: r.ws, s: r.s, sub: &r.s.Subagents[j], depth: r.depth + 1})
		}

		for _, job := range r.s.Schedules { // a subagent's row: its cadence for a kind, the prompt's first line for what it does
			prompt, _, _ := strings.Cut(strings.TrimSpace(job.Prompt), "\n")
			out = append(out, agRow{kind: agSub, project: r.project, ws: r.ws, s: r.s, sub: &proto.Subagent{Type: job.Every, Description: prompt}, job: true, depth: r.depth + 1})
		}
	}

	return out
}

// treeLines gives each row under a project's heading the lines that hang it
// there: ├─ while another row of its depth follows, └─ for the last one, after
// a │ for each level over it that goes on. The heading they hang from gets the
// dot where they start, one of a host too with nothing under it: a dashed line
// leads there. joins is Model.dotJoins.
func treeLines(rows []agRow, joins bool) []agRow {
	type place struct {
		depth int
		more  uint64 // a bit a depth, the row's own too: a row further down hangs there
	}

	var more uint64 // from the end up

	drawn := map[place]string{} // a few, whatever the rows

	dot, lone := "●", "●"
	if joins {
		dot, lone = "\uf5f6", "\uf5ee"
	}

	for i := len(rows) - 1; i >= 0; i-- {
		r := &rows[i]

		switch r.kind {
		case agGap:
			continue
		case agProject, agMore:
			if more != 0 {
				r.tree = dot
			}

			more = 0

			continue

		case agMachine:
			r.tree = ifElse(more != 0, dot, lone)
			more = 1 // the line above goes on to it

			continue

		case agLink:
			r.tree = "┆"
			continue
		}

		at := place{r.depth, more & (1<<(r.depth+1) - 1)}

		tree, ok := drawn[at]
		if !ok {
			var b strings.Builder
			for d := range r.depth {
				b.WriteString(ifElse(more>>d&1 != 0, "│  ", "   "))
			}

			b.WriteString(ifElse(more>>r.depth&1 != 0, "├─ ", "└─ "))

			tree = b.String()
			drawn[at] = tree
		}

		r.tree = tree
		more = at.more | 1<<r.depth
	}

	return rows
}

// inert reports a row nothing selects: a gap, the line to a host's or a
// subagent's.
func (r *agRow) inert() bool { return r.kind == agGap || r.kind == agLink || r.kind == agSub }

// matching are the rows that match q (hits), plus the heading and worktree
// they sit under. A project that matches brings all it holds.
func matching(q string, out []agRow) []agRow {
	keep := make([]bool, len(out))
	project, machine, ws, whole := -1, -1, -1, false

	words := strings.Fields(q)
	for i, w := range words {
		words[i] = loose(w)
	}

	for i := range out {
		r := &out[i]

		switch r.kind {
		case agProject:
			project, machine, ws, whole = i, -1, -1, false
		case agMachine: // the one before it may have matched alone
			machine, ws, whole = i, -1, hits(q, searchText(out[project]))
		case agMore:
			project, machine, ws, whole = -1, -1, -1, false
		case agWorkspace:
			ws = i
		}

		if !whole && !holds(words, searchText(*r)) {
			continue
		}

		keep[i], whole = true, whole || r.kind == agProject || r.kind == agMachine
		if project >= 0 {
			keep[project] = true
		}

		if machine >= 0 {
			keep[machine] = true
		}

		if r.kind == agSession && ws >= 0 {
			keep[ws] = true
		}
	}

	var shown []agRow

	for i, r := range out {
		if keep[i] {
			r.tail = r.tail && r.bare // what is found stands apart as on top
			shown = append(shown, r)
		}
	}

	return shown
}

// searchText is what the filter looks in for row r: its label, a project's
// with its folder, so "nike" finds what sits in ~/work/nike, and the branch
// of the checkout it holds (merged); agMore's nothing, it is no find.
func searchText(r agRow) string {
	switch {
	case r.kind == agProject && r.project != "", r.kind == agMachine:
		return filepath.Base(r.project) + " " + filepath.Base(filepath.Dir(r.project)) + " " + r.ws.Branch
	case r.kind == agMore:
		return ""
	case r.kind == agSession: // its branch too, which finds what runs in a worktree
		return agLabel(r) + " " + r.ws.Branch
	}

	return agLabel(r)
}

// hits reports every word of query q in text s, ignoring case, accents and
// separators: "zmazane pravidla" finds "Zmazané pravidlá", "nikeidp" and
// "nike.idp" find nike-idp, "ssd" no longer "Less CSS".
func hits(q, s string) bool {
	words := strings.Fields(q)
	for i, w := range words {
		words[i] = loose(w)
	}

	return holds(words, s)
}

// holds is hits for the words of a query, each made loose once for many texts.
func holds(words []string, s string) bool {
	s = loose(s)

	return !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(s, w) })
}

// loose is s as hits compares it: unaccented, without the fuzzySeps inside a
// word, as quick open's files and Text match them. A space stays: it parts
// the fields searchText joins, so a word is not found across two.
func loose(s string) string {
	return strings.Map(func(r rune) rune {
		if r != ' ' && r < utf8.RuneSelf && isFuzzySep(byte(r)) {
			return -1
		}

		return unaccent(r)
	}, s)
}

// accents maps the accented letters of Slovak and Czech to their base letter.
var accents = map[rune]rune{
	'á': 'a', 'ä': 'a', 'č': 'c', 'ď': 'd', 'é': 'e', 'ě': 'e', 'í': 'i', 'ĺ': 'l', 'ľ': 'l', 'ň': 'n',
	'ó': 'o', 'ô': 'o', 'ö': 'o', 'ŕ': 'r', 'ř': 'r', 'š': 's', 'ť': 't', 'ú': 'u', 'ů': 'u', 'ü': 'u', 'ý': 'y', 'ž': 'z',
}

// unaccented is s lowercased, its accents dropped, as hits compares it.
func unaccented(s string) string { return strings.Map(unaccent, s) }

// unaccent is unaccented for one letter.
func unaccent(r rune) rune {
	r = unicode.ToLower(r)
	if r < utf8.RuneSelf {
		return r
	}

	return cmp.Or(accents[r], r)
}

// firstHit selects the first row the filter finds, a session before a
// heading that holds one: what ⏎ opens (openHit).
func (a *agents) firstHit(m *Model) {
	q := m.query(viewAgents)
	if q == "" {
		return
	}

	rows := a.rows(m)
	hit := func(r agRow) bool { return !r.inert() && hits(q, searchText(r)) } // a heading's ⏎ folds it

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

	opened := a.click(m, r, 1)
	a.follow(m, r)
	a.snap(m)

	return opened
}

// treeRows are the tree's rows: project, worktree, session but those drop
// takes, nil for none. A project's own
// checkout is on its heading (merged), its sessions straight under that, its
// linked worktrees after them. On top go the projects with a session awake or
// pinned, in the user's order; a fold shuts any of them in place. Every other
// project, all its sessions asleep or none at all, goes under agMore, A–Z, a
// row each. No state moves a row in its list. One
// asleep opens there in place (opened) and goes on top once a session in it
// wakes. A project on several machines (leads) is one heading over what this
// machine has, then a row for each host over what that has; a host's own is
// among this machine's, marked with the host.
// With all every project is unfolded and on its own, as quick open's Sessions
// tab lists them.
func (a *agents) treeRows(m *Model, drop func(*proto.Session) bool, q string, all bool) []agRow {
	projects := m.projects()

	lead := m.leadsOf(projects)
	other := len(projects) // the group of what is outside every known worktree
	groups := make(map[string]int, other+1)
	groups[""] = other

	for i, p := range projects {
		groups[p] = i
	}

	// One pass over the worktrees and one over the sessions: a list of
	// hundreds is laid out again for every frame.
	wts, groupOf := make([]int, len(m.wss)), make([]int, len(m.wss)) // groupOf is -1 for a project not listed

	for i := range m.wss {
		wts[i], groupOf[i] = i, -1
		if g, ok := groups[m.wss[i].Project]; ok {
			groupOf[i] = g
		}
	}

	var (
		every = make([]*proto.Session, 0, len(m.sessions))
		held  = make([]int, 0, len(m.sessions)) // the group of each
		shown = make([]placed, 0, len(m.sessions))
		inUse = make([]bool, len(m.wss))
	)

	for i := range m.sessions {
		s := &m.sessions[i]
		if s.Agent == termAgent {
			continue
		}

		at, group := m.workspaceAt(s.Workspace), other
		if at >= 0 { // in use, whether listed or not
			inUse[at], group = true, groupOf[at]
		}

		if !m.harness(s) {
			continue
		}

		every, held = append(every, s), append(held, group)
		if drop == nil || !drop(s) {
			shown = append(shown, placed{s, at})
		}
	}

	slices.SortFunc(shown, func(x, y placed) int { return byStart(x.s, y.s) })

	t := tree{
		m: m, q: q, all: all, inUse: inUse,
		in:  grouped(shown, len(m.wss), func(i int) int { return shown[i].at }),
		out: make([]agRow, 0, len(projects)+len(m.wss)+len(shown)+len(lead)+2),
	}
	linked := grouped(wts, other+1, func(i int) int { return groupOf[i] })
	own := grouped(every, other+1, func(i int) int { return held[i] })
	led, whole := make([][]string, other+1), own // by the group of a lead: the projects it leads, its own first, and the sessions of them all
	leadAt := func(g int) int {
		if g < 0 || g == other || lead[projects[g]] == "" {
			return g
		}

		return groups[lead[projects[g]]]
	}

	if len(lead) > 0 {
		led = grouped(projects, other+1, func(i int) int { return ifElse(lead[projects[i]] == "", -1, leadAt(i)) })
		whole = grouped(every, other+1, func(i int) int { return leadAt(held[i]) })
	}

	outside := slices.DeleteFunc(slices.Clone(shown), func(s placed) bool { return s.at >= 0 && groupOf[s.at] >= 0 && groupOf[s.at] < other })

	add := func(h agRow) {
		if h.many {
			at, on := len(t.out), led[groups[h.project]]

			host, _ := proto.SplitHost(h.project)
			if host == "" {
				on = on[1:]

				t.project(h, linked[groups[h.project]])
			} else {
				t.out = append(t.out, h)
			}

			if h.closed && q == "" {
				return
			}

			for _, p := range on {
				g := groups[p]
				bare := len(own[g]) == 0 && !slices.ContainsFunc(linked[g], func(w int) bool { return !m.wss[w].Main })

				t.project(agRow{kind: agMachine, project: p, ss: own[g], bare: bare, tail: h.tail, closed: a.collapsed[machineKey(p)]}, linked[g])
			}

			if host != "" { // on hosts alone: the first one's checkout
				t.out[at].ws = t.out[at+1].ws
			}

			return
		}

		if h.project != "" {
			t.project(h, linked[groups[h.project]])
			return
		}

		t.out = append(t.out, h)

		for _, s := range outside {
			if !h.closed || q != "" {
				t.out = append(t.out, agRow{kind: agSession, ws: proto.Workspace{Path: s.s.Workspace}, s: s.s, tail: h.tail})
			}
		}
	}

	var tail []agRow

	for i, ss := range own {
		p := ""
		if i < other {
			p = projects[i]
		} else if len(outside) == 0 {
			break
		}

		at := leadAt(i)
		if at != i && !all { // under the heading of the one that leads it
			continue
		}

		top, many := a.onTop(m, p, led[at], whole[at]), !all && len(led[i]) > 0
		if many {
			ss = whole[i]
		}

		bare := p != "" && len(ss) == 0 && !top && !many

		h := agRow{
			kind: agProject, project: p, ss: ss, pinned: m.pinned(p, lead), many: many, bare: bare, tail: !top,
			closed: !all && (top && a.collapsed[p] || !top && (bare || !a.opened[p])),
		}

		if h.tail {
			tail = append(tail, h)
		} else {
			add(h)
		}
	}

	if tail == nil {
		return t.out
	}

	shut := !a.opened[moreKey("")] && q == "" && !all

	t.out = append(t.out, agRow{kind: agMore, count: len(tail), closed: shut})
	if shut {
		return t.out
	}

	slices.SortStableFunc(tail, func(x, y agRow) int {
		return cmp.Compare(strings.ToLower(agLabel(x)), strings.ToLower(agLabel(y)))
	})

	for _, h := range tail {
		add(h)
	}

	return t.out
}

// placed is a session with where its worktree is in Model.wss, -1 for one
// outside every known one.
type placed struct {
	s  *proto.Session
	at int
}

// grouped are ss by the group of gives the one at i, one of n, in their
// order; one given -1 is in none.
func grouped[T any](ss []T, n int, of func(i int) int) [][]T {
	size := make([]int, n)

	for i := range ss {
		if g := of(i); g >= 0 {
			size[g]++
		}
	}

	out, room := make([][]T, n), make([]T, len(ss))
	for g, k := range size {
		out[g], room = room[:0:k], room[k:]
	}

	for i, s := range ss {
		if g := of(i); g >= 0 {
			out[g] = append(out[g], s)
		}
	}

	return out
}

// moreKey is the opened key of project p's agEmpty row, of agMore's for "".
func moreKey(p string) string { return "more:" + p }

// machineKey is the fold key of project p's agMachine row, its heading's is p.
func machineKey(p string) string { return "machine:" + p }

// tree is treeRows at work: worktrees go by their place in Model.wss.
type tree struct {
	m     *Model
	q     string
	all   bool
	inUse []bool     // by worktree: a session runs in it
	in    [][]placed // by worktree: the sessions listed under it
	out   []agRow
}

// project adds project heading head, holding its own checkout, and, open, that
// one's sessions, then its linked worktrees with theirs, each marked as head
// is: under agMore or not. The ones no session runs in go under a row counting
// them, then, opened or with the one in view among them, each. wts are the
// project's worktrees.
func (t *tree) project(head agRow, wts []int) {
	wss, home := t.m.wss, -1
	folded := head.bare || head.closed && t.q == "" // nothing under it to unfold, or shut

	var used, empty []int

	for _, at := range wts {
		switch {
		case wss[at].Main:
			home = at
		case folded:
		case t.inUse[at] || t.all || t.q != "":
			used = append(used, at)
		default:
			empty = append(empty, at)
		}
	}

	if home >= 0 && (head.bare || !folded) {
		head.ws = wss[home]
	}

	t.out = append(t.out, head)

	if folded {
		return
	}

	if home >= 0 {
		t.sessions(&head, home, 0)
	}

	t.worktrees(&head, used)

	if len(empty) == 0 {
		return
	}

	open := t.m.ag.opened[moreKey(head.project)] || slices.ContainsFunc(empty, func(at int) bool { return wss[at].Path == t.m.ws })

	t.out = append(t.out, agRow{kind: agEmpty, project: head.project, tail: head.tail, closed: !open, count: len(empty)})
	if open {
		t.worktrees(&head, empty)
	}
}

// sessions adds the sessions of worktree at, depth deep.
func (t *tree) sessions(head *agRow, at, depth int) {
	for _, s := range t.in[at] {
		t.out = append(t.out, agRow{kind: agSession, project: head.project, ws: t.m.wss[at], s: s.s, tail: head.tail, depth: depth})
	}
}

// worktrees adds linked worktrees wts, each with its sessions under it, nested
// but in quick open and under the filter.
func (t *tree) worktrees(head *agRow, wts []int) {
	add := func(at, depth int) {
		t.out = append(t.out, agRow{kind: agWorkspace, project: head.project, ws: t.m.wss[at], tail: head.tail, depth: depth})
		t.sessions(head, at, depth+1)
	}

	if t.q == "" && !t.all {
		nested(t.m.wss, wts, add)
		return
	}

	for _, at := range wts {
		add(at, 0)
	}
}

// nested gives put each of worktrees wts, places in wss, one made from
// another of them (Parent) after that one and a level deeper.
func nested(wss []proto.Workspace, wts []int, put func(at, depth int)) {
	parent := make([]int, len(wts)) // its place in wts, -1 for none listed

	for i, at := range wts {
		w := &wss[at]

		parent[i] = -1
		if w.Parent != "" && w.Parent != w.Path {
			parent[i] = slices.IndexFunc(wts, func(o int) bool { return wss[o].Path == w.Parent })
		}
	}

	done := make([]bool, len(wts))

	var walk func(i, depth int)

	walk = func(i, depth int) {
		if done[i] {
			return
		}

		done[i] = true

		put(wts[i], depth)

		for k, p := range parent {
			if p == i {
				walk(k, depth+1)
			}
		}
	}

	for i, p := range parent {
		if p < 0 {
			walk(i, 0)
		}
	}

	for i := range wts { // a cycle of parents, which git should never give
		walk(i, 0)
	}
}

// merged reports an open project heading or machine row that holds the
// project's own checkout, which has no row of its own.
func (r *agRow) merged() bool { return r.heads() && r.ws.Path != "" }

// heads reports r the heading of a project, or of what one has on a machine.
func (r *agRow) heads() bool { return r.kind == agProject || r.kind == agMachine }

// checkout is the worktree row r resumes in: its own, a project's checkout for
// a heading, which holds it only open.
func (r *agRow) checkout() string { return cmp.Or(r.ws.Path, r.project) }

// shows reports r the tree's row of worktree path: the worktree's own, or
// its project's heading that holds it.
func (r *agRow) shows(path string) bool {
	return (r.kind == agWorkspace || r.merged()) && r.ws.Path == path
}

// busyProjects are the projects with a session; "" for one outside every known
// worktree.
func (m *Model) busyProjects() map[string]bool {
	busy := map[string]bool{}
	for _, s := range m.mainSessions() {
		busy[m.projectOf(s.Workspace)] = true
	}

	return busy
}

// awake are the projects listed on top: with a session that is not asleep, or
// with the one on screen whatever it is, so the project in use stays there;
// also one just switched into (picked) or pinned. Sessions outside every known
// worktree count for project "". One on several machines (leads) is on top
// with any of them.
func (m *Model) awake() map[string]bool {
	out := map[string]bool{}
	projects := m.projects()

	for _, p := range projects {
		out[p] = m.lifted(p)
	}

	for _, s := range m.mainSessions() {
		if m.lifts(s) {
			out[m.projectOf(s.Workspace)] = true
		}
	}

	lead := m.leadsOf(projects)
	for p, l := range lead {
		out[l] = out[l] || out[p]
	}

	for p, l := range lead {
		out[p] = out[l]
	}

	return out
}

// lifted reports project p on top with no session awake in it: just switched
// into (picked), or pinned.
func (m *Model) lifted(p string) bool {
	at, picked := m.ag.picked[p]

	return picked && time.Since(at) < pickFor || slices.Contains(m.st.Pinned, p)
}

// lifts reports session s one that puts its project on top.
func (m *Model) lifts(s *proto.Session) bool { return !dozing(s) || s.ID == m.sess }

// onTop is awake for project p alone, on several machines (leads) with the
// others, led; ss are the sessions of them all.
func (a *agents) onTop(m *Model, p string, led []string, ss []*proto.Session) bool {
	if on, held := a.kept[p]; held {
		return on
	}

	return p != "" && m.lifted(p) || slices.ContainsFunc(led, m.lifted) || slices.ContainsFunc(ss, m.lifts)
}

// awake are the projects on top: as kept while the list is in use, those that
// came since as they are now.
func (a *agents) awake(m *Model) map[string]bool {
	out := m.awake()
	maps.Copy(out, a.kept)

	return out
}

// hold keeps the projects on top while the pointer is over the list or a
// host's card, or the keyboard in the list, so none comes or goes under the
// hand, and settles them once both left.
func (a *agents) hold(m *Model) {
	pointed := (m.hoverRow(viewAgents) >= 0 || m.hostCard != nil) && time.Since(m.mouseAt) < pointerRest
	if pointed || m.focused(viewAgents) {
		if a.kept == nil {
			a.kept = m.awake()
		}

		return
	}

	if a.kept == nil {
		return
	}

	a.laid = nil

	still := a.anchor(m)
	a.kept = nil

	still()
}

// anchor remembers what is on screen before the rows change. The function it
// returns puts it back after: the selected row on its line, or, with the
// list scrolled away from it, the first one in view. A list at its top that
// nobody uses stays there while the selection fits in view, so what comes up
// to the top shows.
func (a *agents) anchor(m *Model) func() {
	rows, top, h := a.rows(m), a.l.top, m.bodyH(viewAgents)
	sel, at := a.selectedIn(rows), a.l.sel
	inView := sel != nil && at >= top && at < top+h

	if !inView {
		at = min(top, len(rows))
		for at < len(rows) && rows[at].inert() {
			at++
		}
	}

	return func() {
		now := a.rows(m)
		a.followIn(m, now, sel)

		if at < len(rows) && (top > 0 || a.kept != nil) {
			if i := slices.IndexFunc(now, rows[at].same); i >= 0 {
				a.l.top = i - (at - top)
			}
		}

		a.l.top = max(min(a.l.top, len(now)-h), 0)

		if inView {
			a.snap(m)
		}

		if a.l.top != top || !slices.EqualFunc(rows, now, func(x, y agRow) bool { return x.same(y) }) {
			a.before.rows, a.before.top, a.before.at = rows, top, time.Now()
		}
	}
}

// pressed is the row of rows a press on line y of the view is on, the one
// drawn there when it was aimed; -1 for none, or for one gone since. A
// subagent's row is its session's.
func (a *agents) pressed(m *Model, rows []agRow, y int) int {
	drawn, top := rows, a.l.top
	if time.Since(a.before.at) < clickGrace {
		drawn, a.l.top = a.before.rows, a.before.top
	}

	i := a.rowAt(m, drawn, y)
	a.l.top, a.before.at = top, time.Time{}

	for i > 0 && drawn[i].kind == agSub {
		i--
	}

	if i < 0 || drawn[i].inert() {
		return -1
	}

	return slices.IndexFunc(rows, drawn[i].same)
}

// topProjects are this machine's projects Sessions lists on top in the
// user's order, the ones a move reorders. The rest go under agMore; a host's
// keep its own order.
func (a *agents) topProjects(m *Model) []string {
	awake := a.awake(m)

	return slices.DeleteFunc(m.projects(), func(p string) bool {
		host, _ := proto.SplitHost(p)

		return host != "" || !awake[p]
	})
}

// top reports project p listed on top, not under agMore.
func (a *agents) top(m *Model, p string) bool { return a.awake(m)[p] }

// pick puts project p on top for pickFor, a switch into it with no session.
func (a *agents) pick(p string) {
	if a.picked == nil {
		a.picked = map[string]time.Time{}
	}

	a.picked[p] = time.Now()
}

// lift shows project p where a switch into it lands: opened in place when a
// session in it is asleep, picked on top when it has none. Either way it
// unfolds, one folded on top before too.
func (a *agents) lift(m *Model, p string) tea.Cmd {
	a.fold(machineKey(p), false)

	if !m.busyProjects()[p] {
		a.pick(p)

		return a.unfold(m.leadOf(p))
	}

	return a.openInPlace(m.leadOf(p))
}

// openInPlace opens project p where it lists under agMore, unfolded for when
// it goes on top.
func (a *agents) openInPlace(p string) tea.Cmd {
	if a.opened == nil {
		a.opened = map[string]bool{}
	}

	a.opened[p] = true

	return a.unfold(p)
}

// fold shuts heading k or opens it.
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

// sorted are sessions ss in the tree's order (byStart).
func sorted(ss []*proto.Session) []*proto.Session {
	slices.SortFunc(ss, byStart)

	return ss
}

// byStart is the tree's order of sessions: as they were started, so none moves
// by itself and a new one comes last.
func byStart(a, b *proto.Session) int {
	if c := a.Created.Compare(b.Created); c != 0 {
		return c
	}

	return strings.Compare(a.ID, b.ID)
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

// hostColor is host's color, by its place in the hosts setting.
func (m *Model) hostColor(host string) ink {
	colors := []ink{pal.highlightFg, pal.added, pal.attention, pal.modified} // hues in both themes: the light accent is black
	i := max(slices.Index(m.st.Settings.Hosts, host), 0)

	return colors[i%len(colors)]
}

// projects are the projects in the user's order, a host's after them.
func (m *Model) projects() []string {
	out := slices.Clone(m.st.Projects)
	for _, w := range m.wss { // a host's project with no checkout here, after this machine's
		if host, _ := proto.SplitHost(w.Project); host != "" && !slices.Contains(out, w.Project) {
			out = append(out, w.Project)
		}
	}

	return out
}

// leads ties a project to its like on other machines: each of them, the one
// listed first too, to that first one, whose heading Sessions lists them
// under. One on a single machine is not in it. A project is the same by the
// repository its origin names or, where one of the two has none, by its place
// under the home directory.
func (m *Model) leads() map[string]string { return m.leadsOf(m.projects()) }

// leadsOf is leads for projects, all there are.
func (m *Model) leadsOf(projects []string) map[string]string {
	if len(projects) == 0 {
		return nil
	}

	if host, _ := proto.SplitHost(projects[len(projects)-1]); host == "" { // a host's come last: there are none
		return nil
	}

	origin := make(map[string]string, len(m.wss))
	for _, w := range m.wss {
		origin[w.Project] = w.Origin
	}

	type place struct{ host, path, home string }

	places := make([]place, len(projects))
	homes := map[string]string{}

	for i, p := range projects {
		host, path := proto.SplitHost(p)
		if _, ok := homes[host]; !ok {
			homes[host] = m.homeOf(host)
		}

		places[i] = place{host, path, homes[host]}
	}

	lead := map[string]string{}
	taken := map[[2]string]bool{} // a lead and a machine that has it: a second clone there is a project of its own

	for i, p := range projects {
		at := places[i]
		if at.host == "" {
			continue
		}

		first := ""

		for j, q := range projects[:i] {
			on := places[j]
			if on.host == at.host || origin[p] != origin[q] && origin[p] != "" && origin[q] != "" {
				continue
			}

			if l := lead[q]; l != "" && l != q || taken[[2]string{q, at.host}] {
				continue
			}

			moved, _ := movedHome(at.path, at.home, on.home)
			if at.path == on.path || moved == on.path { // over another clone of it elsewhere
				first = q
				break
			}

			if first == "" && origin[p] != "" && origin[p] == origin[q] {
				first = q
			}
		}

		if first != "" {
			lead[p], lead[first] = first, first
			taken[[2]string{first, at.host}] = true
		}
	}

	return lead
}

// leadOf is the project whose heading lists p in Sessions: p itself, or the
// one that leads it (leads).
func (m *Model) leadOf(p string) string { return cmp.Or(m.leads()[p], p) }

// pinned reports the project heading id pinned, by any machine's of it (leads).
func (m *Model) pinned(id string, lead map[string]string) bool {
	return slices.ContainsFunc(m.st.Pinned, func(p string) bool { return p == id || id != "" && lead[p] == id })
}

// togglePin pins project id, or unpins it, dropping what is
// not a project now (one closed since, a session id saved back when
// sessions pinned too); Sessions keeps its selection on the row it was on.
func (m *Model) togglePin(id string) tea.Cmd {
	sel := m.ag.selected(m)
	m.ag.kept = nil // asked for: it moves now

	lead := m.leads()
	pinned := m.pinned(id, lead)

	pins := slices.DeleteFunc(append([]string{}, m.st.Pinned...), func(p string) bool { // not nil: null would keep the list saved before
		host, _ := proto.SplitHost(p) // a host's projects are in no list here
		return p == id || lead[p] == id || host == "" && !slices.Contains(m.st.Projects, p) || host != "" && !slices.Contains(m.st.Settings.Hosts, host)
	})
	if !pinned {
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
		if rows[i].kind == agProject || rows[i].kind == agMore {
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

	a.l.snap(m.bodyH(viewAgents))

	if a.l.top == 0 || a.l.top != a.l.sel {
		return
	}

	rows := a.rows(m)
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

// pinLabel is the menu item that pins a project, or unpins one pinned.
func pinLabel(pinned bool) string {
	if pinned {
		return "Unpin project"
	}

	return "Pin project"
}

// unfold opens heading k.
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

	case agMachine:
		host, _ := proto.SplitHost(r.project)
		return cmp.Or(host, thisMachine)

	case agWorkspace:
		return r.ws.Branch + " " + filepath.Base(r.ws.Path)
	case agMore:
		return plural(r.count, "more project")
	case agEmpty:
		return plural(r.count, "more worktree")
	case agGap, agLink:
		return ""
	case agSub:
		return r.sub.Type + " · " + r.sub.Description
	}

	return r.s.Name + " " + r.s.Title // what it is called, not the agent or program fullName falls back to: every session of it would match
}

// runsOn is a tip's line of what an agent runs on: "claude-opus-5-5 ·
// medium", agent before a model whose name does not tell it, "codex · gpt-5.5
// · high"; "" when nothing is known.
func runsOn(agent, model, effort string) string {
	if model == "" && effort != "" {
		effort += " effort"
	}

	if strings.Contains(model, agent) {
		agent = ""
	}

	known := slices.DeleteFunc([]string{agent, model, effort}, func(s string) bool { return s == "" })

	return strings.Join(known, " · ")
}

// shortAgo is how long before now t was, in its largest whole unit: now,
// 12m, 3h, 6d, 5w; "" for no t.
func shortAgo(t, now time.Time) string {
	n, unit := agoParts(t, now)

	return n + unit
}

// agoParts is shortAgo's number and its unit.
func agoParts(t, now time.Time) (n, unit string) {
	d := now.Sub(t)

	switch {
	case t.IsZero():
		return "", ""
	case d < time.Minute:
		return "now", ""
	case d < time.Hour:
		return strconv.Itoa(int(d / time.Minute)), "m"
	case d < 24*time.Hour:
		return strconv.Itoa(int(d / time.Hour)), "h"
	case d < 7*24*time.Hour:
		return strconv.Itoa(int(d / (24 * time.Hour))), "d"
	}

	return strconv.Itoa(int(d / (7 * 24 * time.Hour))), "w"
}

// sessionGlyph is herdr's status symbol set: × blocked on a permission or a
// question, ⠴ working (in the accent's blue on a shell command), ✓ done
// (idle, unseen since it finished), ∞ between the runs of a recurring job, ○
// idle, and ✕ for a process that exited with a code; ◌ asleep, nothing
// running until it is opened.
func sessionGlyph(s proto.Session) (string, ink) {
	switch {
	case dozing(&s):
		return "◌ ", pal.ignored
	case s.Status == "blocked":
		return "× ", pal.errc
	case s.Shell:
		return "⠴ ", pal.accent
	case s.Status == "running":
		return "⠴ ", pal.warn
	case s.Status == "exited":
		return "✕ ", pal.ignored
	case limited(s):
		return "⊘ ", pal.warn
	case watching(&s) && !s.Flagged:
		return "∞ ", pal.accent
	case s.Attention:
		return "✓ ", pal.attention
	case s.Flagged:
		return "◆ ", pal.attention
	}

	return "○ ", pal.ok
}

// spinFrames are a working session's braille spinner: JetBrains Mono has
// every frame, so no terminal draws it from a fallback font of its own.
// Only the two middle rows of dots: the block is as tall as ● and stands on
// the middle of the line as it does.
var spinFrames = []string{"⠴", "⠦", "⠖", "⠲"}

// spinStep is how long a working session's ⠴ holds each frame.
const spinStep = 150 * time.Millisecond

// works reports s running for real: an agent by its screen, a plain shell,
// which has no screen to read, only while a program other than the shell is
// in front; a prompt's echo or redraw reads as running for a moment too.
func works(s *proto.Session) bool {
	if s.Status != "running" && !s.Shell { // most, told without a copy
		return false
	}

	g, _ := sessionGlyph(*s)

	return g == "⠴ " && (s.Agent != "shell" || s.Program != "" && !slices.Contains(shells, s.Program))
}

// stateGlyph is session s's symbol as drawn now: ⠴ on the frame every
// spinner on screen has while s works.
func (m *Model) stateGlyph(s proto.Session) (string, ink) {
	g, c := sessionGlyph(s)
	if works(&s) {
		m.spins = true
		g = spinFrames[m.spun] + " "
	}

	return g, c
}

// spinLater sends the next spinMsg while a session works, one at a time.
func (m *Model) spinLater() tea.Cmd {
	if m.spinWake || !m.anySession(func(s *proto.Session) bool { return s.Agent != termAgent && works(s) }) {
		return nil
	}

	m.spinWake = true

	return tea.Tick(spinStep, func(time.Time) tea.Msg { return spinMsg{} })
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
	case watching(&s) && !s.Flagged:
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
func dozing(s *proto.Session) bool { return s.Status == "asleep" && !s.Flagged }

// watching reports a session between two runs of a recurring job its agent
// set up: each run ends by itself, so its end is no news.
func watching(s *proto.Session) bool { return s.Status == "idle" && len(s.Schedules) > 0 }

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
func sessionTint(s proto.Session) (tint, soft ink) {
	switch sessionState(s) {
	case "blocked", "exited":
		return pal.blockedBg, pal.blockedSoftBg
	case "limit":
		return pal.limitBg, pal.limitSoftBg
	case "done", "flag":
		return pal.doneBg, pal.doneSoftBg
	}

	return 0, 0
}

// highlight is the background session s's row gets: its tint, which pulses
// while the state it came to is one nobody clicked it for yet; nil
// when session_highlight is off or s is on screen.
func (m *Model) highlight(s proto.Session) ink {
	tint, soft := sessionTint(s)

	switch {
	case tint == 0, m.st.Settings.SessHi == "off", m.inView(s.ID):
		return 0
	case m.pulses(s) && !m.lit():
		return soft
	}

	return tint
}

// tabTint is what fills session s's tab: tint in front and under the mouse,
// rest behind, which goes to tint and back while it pulses. A working agent has
// a color too; any other state, and with session_highlight off all of them, is
// grey under the mouse alone.
func (m *Model) tabTint(s proto.Session) (tint, rest ink) {
	tint, rest = sessionTint(s)

	if glyph, _ := m.tabGlyph(s); glyph != "" && sessionState(s) == "running" {
		tint, rest = pal.limitBg, pal.limitSoftBg
	}

	switch {
	case tint == 0 || m.st.Settings.SessHi == "off":
		return pal.hoverBg, 0
	case m.pulses(s) && m.lit():
		return tint, tint
	}

	return tint, rest
}

// frontTint fills the row of session s, the one on screen, in the color of its
// tab, deeper; grey for a state without one.
func (m *Model) frontTint(s proto.Session) ink {
	if _, rest := m.tabTint(s); rest == 0 {
		return pal.idleFrontBg
	}

	switch sessionState(s) {
	case "blocked", "exited":
		return pal.blockedFrontBg
	case "done", "flag":
		return pal.doneFrontBg
	}

	return pal.limitFrontBg
}

// pulses reports a tinted session whose state is news: session_highlight
// pulses ("tint", or the older "blink"), and nobody clicked it since.
func (m *Model) pulses(s proto.Session) bool {
	tint, _ := sessionTint(s)

	return tint != 0 && m.st.Settings.SessHi != "steady" && m.st.Settings.SessHi != "off" && m.seen[s.ID] != sessionState(s)
}

// lit is the shade a pulse has now, for one that is drawn.
func (m *Model) lit() bool {
	m.pulsed = true

	return m.blinkOn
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

// wantsBlink reports a session whose tint pulses: out of view, or in front in
// a group without the keyboard.
func (m *Model) wantsBlink() bool {
	return m.anySession(func(s *proto.Session) bool { return s.Agent != termAgent && m.pulses(*s) })
}

// anySession reports a session f holds for, looked at in place: a copy of
// each is half a kilobyte, on every message.
func (m *Model) anySession(f func(*proto.Session) bool) bool {
	for i := range m.sessions {
		if f(&m.sessions[i]) {
			return true
		}
	}

	return false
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
	case watching(&s) && !s.Flagged:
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
func groupGlyph(ss []*proto.Session) (string, ink) {
	if len(ss) == 0 {
		return "· ", pal.ignored
	}

	return sessionGlyph(*slices.MinFunc(ss, func(a, b *proto.Session) int { return sessionRank(*a) - sessionRank(*b) }))
}

func (a *agents) lines(m *Model, w, h int) []string {
	rows := a.rows(m)
	a.laid = rows

	// A drag moves no row: the held one's rows fade where they are, and a
	// hairline under the row before the drop slot marks where it would land.
	slot, n := a.dropSlot(m, rows), len(rows)
	from, last := a.held(m, rows)
	a.l.sel = min(a.l.sel, len(rows)-1)
	a.l.top = max(min(a.l.top, n-h), 0)

	hover := m.hoverRow(viewAgents)
	if m.overHostCard(m.mouseX, m.mouseY) { // the card's row stays lit, not one under the card
		hover = m.hostCard.y - m.bodyTop(viewAgents)
	}

	a.l.bar = m.barState("list:agents")
	a.buttons.acts = a.buttons.acts[:0]

	if len(a.drawn) != h {
		a.drawn = make([]agDrawn, h)
	}

	stick := a.sticky(m, rows)

	return a.l.render(w, h, n, func(i, rw int) string {
		y, held, rule := i-a.l.top, i >= from && i <= last, i+1 == slot // rule: the row the drop mark underlines

		switch {
		case i == a.l.top && stick >= 0:
			i, held = stick, false
		case rule && rows[i].kind == agGap: // the gap between projects, as a rule in the accent
			return fg(pal.accent).Render(strings.Repeat("─", rw))
		case rows[i].kind == agGap:
			return blank(rw)
		}

		r := &rows[i]

		k := a.keyOf(m, r, i == a.l.sel, y == hover)
		k.w, k.rule, k.held = rw, rule, held

		if y == hover { // its buttons and its tip are the pointer's, not the row's alone
			return a.drawRow(m, r, &k)
		}

		if d := &a.drawn[i%h]; d.k == k {
			return d.line
		}

		line := a.drawRow(nil, r, &k)
		a.drawn[i%h] = agDrawn{k, line}

		return line
	})
}

// agDrawn is a row of Sessions as it was drawn from k.
type agDrawn struct {
	k    agKey
	line string
}

// agKey is what a row of Sessions is drawn from: a row drawn from the same is
// the one drawn last.
type agKey struct {
	kind, w    int
	bg         ink   // the selection's, or the pointer's
	base       style // and its text's
	rule, held bool  // a drag's drop mark is under it; the drag holds it
	gen        int   // lookGen, the palette and icons
	tree, name string
	treeC      ink    // of the tree's lines, a host's in its color
	glyph      string // the symbol of a session, or of the most urgent one a folded project hides
	c          ink
	dozes      bool // asleep, or a project with nothing awake
	tint       ink  // the highlight of a session that waits for the user, or of the first a folded project hides

	bare, closed, pinned bool
	many                 bool // a project on several machines, none of them this one
	count                int
	host, branch         string
	hostC                ink
	offline              bool

	on, needs, lit      bool // the session on screen; one that waits for the user, its plate bold
	word, unit          string
	wordC               style
	mode, profile, desc string
	job                 bool
	flagged, moves      bool // its flag shows at rest, as its state does not say it, clear of the profile button it has
}

// keyOf is the key of row r, but for its place on screen.
func (a *agents) keyOf(m *Model, r *agRow, selected, hovered bool) agKey {
	k := agKey{kind: r.kind, gen: lookGen, tree: r.tree, treeC: pal.panelBorder, bare: r.bare, closed: r.closed, count: r.count}
	k.bg, k.base = m.rowColors(viewAgents, selected, hovered)

	if host, _ := proto.SplitHost(r.project); host != "" && !r.many {
		k.treeC = m.hostColor(host)
	}

	switch r.kind {
	case agWorkspace:
		k.name = wsName(r.ws)
	case agProject, agMachine:
		m.headKey(r, &k)
	case agSub:
		k.name, k.desc, k.job = r.sub.Type, r.sub.Description, r.job
	case agSession:
		m.sessKey(r.s, &k)
	case agLink:
		k.bg, k.treeC = 0, pal.descFg
	}

	return k
}

// headKey is project heading r's part of k.
func (m *Model) headKey(r *agRow, k *agKey) {
	host, _ := proto.SplitHost(r.project)
	k.name, k.pinned, k.many = agLabel(*r), r.pinned, r.many && host != ""

	if r.kind == agMachine {
		k.name = filepath.Base(r.project)
	}

	k.dozes = !slices.ContainsFunc(r.ss, func(s *proto.Session) bool { return !dozing(s) })

	if r.ws.Path != "" {
		k.branch = wsName(r.ws)
	}

	if host != "" && !r.many {
		k.host = host
		i := slices.IndexFunc(m.hosts, func(h proto.Host) bool { return h.Name == k.host })
		k.hostC, k.offline = m.hostColor(k.host), i < 0 || m.hosts[i].State == "unreachable"
	}

	if !r.closed || r.bare || r.many && len(r.ss) == 0 {
		return
	}

	k.count = len(r.ss)
	k.glyph, k.c = groupGlyph(r.ss)

	for _, s := range r.ss {
		if k.tint == 0 {
			k.tint = m.highlight(*s)
		}
	}
}

// sessKey is session s's part of k.
func (m *Model) sessKey(s *proto.Session, k *agKey) {
	k.name, k.mode, k.profile = fullName(*s), s.Mode, m.profileOf(s)
	k.glyph, k.c = m.stateGlyph(*s)

	if s.Status == "exited" { // red beside its exit code only: alone it would pass for ×, waiting for an answer
		k.c = pal.errc
	}

	k.dozes, k.on = dozing(s), m.sess == s.ID
	k.word, k.unit, k.wordC = m.sessionWord(s)
	k.flagged = s.Flagged && sessionState(*s) != "flag"
	k.moves = k.flagged && m.canMove(s)

	if tint, soft := sessionTint(*s); tint != 0 && m.st.Settings.SessHi != "off" {
		k.needs, k.tint, k.lit = true, soft, !m.pulses(*s) || m.lit()
	}

	if k.on {
		k.bg = m.frontTint(*s)
		_, k.base = m.rowColors(viewAgents, true, false)
	}
}

// drawRow draws row r from k. m is nil but for the row under the pointer,
// which has buttons and a tip: what any other shows is all in k.
func (a *agents) drawRow(m *Model, r *agRow, k *agKey) string {
	bg := k.bg

	var left, right []seg

	switch k.kind {
	case agMore: // a caption, not one more project
		left = []seg{sg("   "+agLabel(*r), dim)}
	case agLink:
		left = []seg{k.lines()}
	case agEmpty:
		left = []seg{k.lines(), sg(agLabel(*r), dim)}
	case agWorkspace: // its sessions come first
		left = []seg{k.lines(), sg(icLinkedWt.s()+" "+k.name, dim)}
		if m != nil {
			right = a.startSegs(m, *r, k.w, k.w-segsWidth(left))
		}

	case agProject, agMachine:
		bg, left, right = a.headRow(m, r, k)
	case agSub:
		left = a.subRow(m, r, k)
	case agSession:
		bg, left, right = a.sessRow(m, r, k)
	}

	line := markedRow(k.rule, k.w, bg, left, right...)
	if k.held {
		line = fadedRow(line, k.w)
	}

	return line
}

// indent is the column of row r's symbol, past the tree's lines: they start
// under its project's dot, three cells a level.
func (r *agRow) indent() int { return 4 + 3*r.depth }

// lines are the tree's lines before a row's symbol.
func (k *agKey) lines() seg { return sg(" "+k.tree, fg(k.treeC)) }

// overButton reports the pointer on one of buttons bs of the row under it.
func (a *agents) overButton(m *Model, bs ...rowAction) bool {
	_, ok := hit(bs, m.mouseX-m.viewRect(viewAgents).x)
	return ok && !m.overHostCard(m.mouseX, m.mouseY)
}

// buttonSeg is button b on row r, x cells in, raised under the pointer, else
// in st; a click runs it (mouse).
func (a *agents) buttonSeg(m *Model, r agRow, b rowAction, x int, st style) seg {
	b.x, b.w = x, strWidth(b.label())
	a.buttons.row, a.buttons.acts = r, append(a.buttons.acts, b)

	if !a.overButton(m, b) {
		return sg(b.label(), st)
	}

	m.tip = b.tip

	return sgOwn(b.label(), plain.Background(pal.badgeBg).Foreground(pal.badgeFg))
}

// startSegs are the buttons that start a session in row r's worktree or
// project, a new one and one that resumes, before column end of it: as many
// as the cells left of them, room, hold.
func (a *agents) startSegs(m *Model, r agRow, end, room int) []seg {
	acts := []rowAction{
		{g: icAdd, tip: "New session  n", run: func(m *Model) tea.Cmd { return a.newSession(m, &r) }},
		{g: icResume, tip: "Resume session", run: func(m *Model) tea.Cmd { return m.resumePicker(r.checkout()) }},
	}

	const each = 3 // a glyph in a space either side

	acts = acts[:min(max(room/each, 0), len(acts))]
	segs := make([]seg, len(acts))

	for i, b := range acts {
		segs[i] = a.buttonSeg(m, r, b, end-each*(len(acts)-i), dim)
	}

	return segs
}

// moveButton moves session id, in profile now, to another one.
func moveButton(id, profile string) rowAction {
	return rowAction{g: icProfile, text: profile, tip: "Move to profile…", run: func(m *Model) tea.Cmd { return m.moveProfile(id) }}
}

// flagButton flags session s, or takes its flag off.
func flagButton(s proto.Session) rowAction {
	return rowAction{g: ifElse(s.Flagged, icFlagged, icFlag), tip: flagLabel(s) + "  f", run: flagSession(s)}
}

// headRow is project heading r: its name, the host it is on, and at the right
// end its own checkout's branch after a home, or a pin once it is pinned;
// neither on main or master, where most are. One that is folded says how many
// sessions it hides, with the symbol and the highlight of the most urgent.
// Under the pointer the pin is a button, after those that start a session. A
// host's row is the same for what the project has there, its name dimmed and
// no pin; a project on hosts alone leaves the branch to those rows.
func (a *agents) headRow(m *Model, r *agRow, k *agKey) (ink, []seg, []seg) {
	nameSt := k.base.Bold(true)
	if k.dozes { // nothing awake in it: it steps back with its sessions
		nameSt = dim
	}

	hovered := m != nil

	// A click on the fold folds; ⏎ and the rest of the row open the checkout.
	left := []seg{sg(" ", plain), foldSeg(k.bare || !k.closed, hovered && !k.bare)}

	if k.tree != "" && (!hovered || k.bare) { // the dot its tree starts at
		left = []seg{k.lines()}
	}

	if k.kind == agMachine { // the heading above has it already
		nameSt = dim
	}

	left = append(left, sg(" "+k.name, nameSt))
	if k.host != "" {
		left = append(left, sg(" │ ", fg(pal.panelBorder)))
		hostSt := fg(k.hostC).Bold(true)

		if hovered {
			a.hostX = segsWidth(left)
			hostSt = hostSt.Underline(m.hostCard != nil || m.hostUnder() != nil) // resting there brings its card up
		}

		left = append(left, sg(k.host, hostSt))
	}

	if k.offline {
		left = append(left, sg(" offline", dim))
	}

	project := r.project // the button's click outlives r

	// starts are the buttons that start a session, then the one that moves
	// those awake to a profile, before column x: the last is the first to go
	// where cells are short.
	starts := func(x int) []seg {
		room := x - segsWidth(left)

		ids := m.movable(r)
		if room < 9 || len(ids) == 0 {
			return a.startSegs(m, *r, x, room)
		}

		b := rowAction{g: icProfile, tip: "Move sessions to profile…", run: func(m *Model) tea.Cmd { return m.moveProfiles(ids) }}

		return append(a.startSegs(m, *r, x-3, room-3), a.buttonSeg(m, *r, b, x-3, dim))
	}

	// ends puts the pin, or icon where it is not pinned, before what the row ends in.
	ends := func(icon []seg, end ...seg) []seg {
		switch {
		case hovered && r.kind == agMachine:
			icon = append(icon, starts(k.w-segsWidth(end))...)

		case hovered && project != "":
			b := rowAction{g: ifElse(k.pinned, icPinned, icPin), tip: pinLabel(k.pinned) + "  p", run: func(m *Model) tea.Cmd { return m.togglePin(project) }}
			x := k.w - segsWidth(end) - 3
			icon = append(starts(x), a.buttonSeg(m, *r, b, x, ifElse(k.pinned, k.base, dim)))

		case k.pinned:
			icon = []seg{sg(icPinned.s()+" ", k.base)}
		}

		return append(icon, end...)
	}

	if k.glyph != "" { // folded, over what it hides
		return cmp.Or(k.bg, k.tint), left, ends(nil, sg(k.glyph, fg(k.c)), sg(strconv.Itoa(k.count)+" ", dim))
	}

	room := k.w - segsWidth(left) - 5 // two blanks before the branch, its icon and a blank, one after it
	usual := k.branch == "main" || k.branch == "master" || k.many

	switch {
	case usual && !k.bare && !hovered:
		return k.bg, left, nil
	case usual, k.branch == "", k.bare, room < 4:
		return k.bg, left, ends(nil)
	}

	return k.bg, left, ends([]seg{sg(icMainWt.s()+" ", dim)}, sg(truncate(k.branch, room, "…")+" ", dim))
}

// subRow is what session r.s runs besides itself: a subagent, or a recurring
// job its agent set up. A label the row cuts is whole in its tip, over what
// it runs on.
func (a *agents) subRow(m *Model, r *agRow, k *agKey) []seg {
	mark := "↪ "
	if k.job {
		mark = "∞ "
	}

	if m != nil {
		tip := runsOn("", r.sub.Model, r.sub.Effort)
		if !r.job && r.sub.Agent == "" { // a subagent runs in its session's profile, an agent of its own in its own
			tip = m.harnessOf(r.s) + "\n" + tip
		}

		if label := agLabel(*r); r.indent()+2+strWidth(label) > k.w {
			tip = label + "\n" + tip
		}

		if tip = strings.Trim(tip, "\n"); tip != "" {
			m.tip, m.tipOver = tip, true
		}
	}

	return []seg{k.lines(), sg(mark, dim), sg(k.name, k.base), sg(" · "+k.desc, dim)}
}

// sessRow is session r.s: its symbol and name, the profile it runs in unless
// its agent's default or it is asleep, and its state or how long it rests. The
// one on screen has its name bold and its row filled (frontTint) after a bar,
// whatever is selected or under the pointer, with nothing on it in a grey that
// would fade there; any other that waits for the user has its name bold, its
// row tinted and its state on a plate, whose bold comes and goes with the
// pulse; one asleep steps back, dimmed. There the selection and the row under
// the pointer keep their own color. Under the pointer the profile is a button
// that moves the session to another, after one that flags it; the flag of a
// session whose state hides it, at work or waiting, stays at rest.
func (a *agents) sessRow(m *Model, r *agRow, k *agKey) (ink, []seg, []seg) {
	bg, nameSt := k.bg, k.base

	switch {
	case k.on, k.needs:
		nameSt = k.base.Bold(true)
	case k.dozes && bg == 0:
		nameSt = dim
	}

	if bg == 0 && k.needs {
		bg = k.tint
	}

	glyphSt, wordSt, restSt := fg(k.c), k.wordC, dim
	if k.on { // its fill says the state's color
		glyphSt, wordSt, restSt = nameSt, nameSt, k.base
	}

	left := []seg{k.lines(), sg(k.glyph, glyphSt), sg(k.name, nameSt)}
	if k.on { // a bar in the blank before the tree tells it from a tinted row beside it
		left = slices.Insert(left, 0, sg("▎", glyphSt))
		left[1] = sg(k.tree, dim) // the lines' own grey is close to the fill's
	}

	right := []seg{sg(" ", plain), sg(k.word+k.unit, wordSt), sg(" ", plain)} // a cut name stays clear of the state
	if k.needs {
		if !k.on {
			wordSt = glyphSt.Bold(k.lit).Reverse(true)
		}

		right[1] = sg(" "+right[1].s+" ", wordSt)
	}

	if k.mode != "" && k.mode != "bypass" { // one other than its profile's; bypass the user knows they started
		right = slices.Insert(right, 1, sg(k.mode+" · ", restSt))
	}

	// The profiles end in one column, clear of a status plate. Where one would
	// leave the name under 12 cells the row's tip says it alone.
	end := right[1:]
	used := segsWidth(end)
	col := max(used, 8)
	fits := func(label string) bool { return r.indent()+14+strWidth(label)+col <= k.w }

	hovered := m != nil

	var before []seg // what ends in that column

	if label := " " + k.profile + " "; k.profile != "" && (hovered || !k.dozes) && fits(label) {
		before = []seg{sg(label, restSt)}
	}

	moveW := 0 // the cells of the profile button, which the flag stands before at rest too

	if k.moves || hovered && m.canMove(r.s) {
		move := moveButton(r.s.ID, k.profile)
		if !fits(move.label()) {
			move.text = ""
		}

		if label := move.label(); fits(label) {
			moveW = strWidth(label)
			if hovered {
				before = []seg{a.buttonSeg(m, *r, move, k.w-col-moveW, restSt)}
			}
		}
	}

	// Beside a profile the flag may take its cells from the name: the tip has
	// that whole.
	if flag := flagButton(*r.s); (hovered || k.flagged) && fits(flag.label()) {
		label, flagSt := flag.label(), restSt
		if r.s.Flagged && !k.on {
			flagSt = fg(pal.attention)
		}

		pad := max(moveW-segsWidth(before), 0)
		button := sg(label, flagSt)

		if hovered {
			button = a.buttonSeg(m, *r, flag, k.w-col-segsWidth(before)-pad-strWidth(label), flagSt)
		}

		before = slices.Insert(before, 0, button, sg(blank(pad), plain))
	}

	if len(before) > 0 {
		right = slices.Concat(before, []seg{sg(blank(col-used), plain)}, end)
	}

	if !hovered {
		return bg, left, right
	}

	if !a.overButton(m, a.buttons.acts...) {
		cut := r.indent()+2+strWidth(k.name)+segsWidth(right) > k.w
		if tip := m.sessionTip(r.s, ifElse(cut, k.name, "")); tip != "" {
			m.tip, m.tipOver = tip, true
		}
	}

	return bg, left, right
}

// sessionTip is what the tip of session s's row says under name, "" for one
// the row has whole: what it runs on, then the profile it spends (profileTip)
// and a limit's message.
func (m *Model) sessionTip(s *proto.Session, name string) string {
	// Only claude says which config it has open. Another agent's is known where
	// pando started it: typed into a shell it can be in any.
	agent, known := "", s.Agent == s.Program

	switch {
	case s.Conversation != nil:
		agent, known = s.Conversation.Agent, true
	case s.Model != "" || s.Effort != "":
		agent = s.Program
	}

	lines := slices.DeleteFunc([]string{name, runsOn(agent, s.Model, s.Effort)}, func(l string) bool { return l == "" })

	if agent != "" && known {
		w := 0
		for _, l := range lines {
			w = max(w, strWidth(l))
		}

		lines = append(lines, profileTip(m.profileIn(s, agent), w)...)
	}

	if limited(*s) {
		lines = append(lines, s.HitLimit.Message)
	}

	return strings.Join(lines, "\n")
}

// sessionWord is what a session's row says at its end: its state, or how long
// it has been idle or asleep, that time's unit apart. A frame asks for every
// row's, and joins those it draws anew.
func (m *Model) sessionWord(s *proto.Session) (word, unit string, st style) {
	_, c := sessionGlyph(*s)

	switch state := sessionState(*s); {
	case m.carrying[s.ID] != "": // asleep as it goes, it says where
		return "→ ", m.carrying[s.ID], fg(pal.warn)
	case state == "blocked":
		return "input", "", dim
	case state == "limit":
		return limitWord(*s, time.Now()), "", dim
	case state == "done", state == "watch", state == "flag":
		return state, "", dim
	case state == "exited":
		return "exit ", strconv.Itoa(s.ExitCode), fg(pal.errc)
	case s.Shell:
		return "shell", "", fg(c)
	case state == "running":
		return state, "", fg(c)
	case !s.Updated.IsZero(): // its symbol says which of the two: since when
		word, unit = agoParts(s.Updated, time.Now())

		return word, unit, dim
	}

	return s.Status, "", dim
}

// noteWoken takes the marks off the projects a sessions list changes: one
// opened in place under agMore is on top once awake, and shut when it sleeps
// again. A project whose last session prev had and the list lacks is picked,
// so it stays on top for pickFor.
func (a *agents) noteWoken(m *Model, prev []proto.Session) {
	lead := m.leads()

	for _, s := range m.mainSessions() { // a session that wakes, not a pick: those expire
		if !m.lifts(s) {
			continue
		}

		p := m.projectOf(s.Workspace)
		delete(a.picked, p)

		if on, held := a.kept[p]; on || !held { // held under agMore, it stays open there
			delete(a.opened, cmp.Or(lead[p], p))
		}
	}

	busy := m.busyProjects()
	for _, s := range prev {
		if p := m.projectOf(s.Workspace); s.Agent != termAgent && !busy[p] {
			a.pick(p) // its last session closed: it stays on top for pickFor
		}
	}
}

// reveal selects workspace path's row, its project on top (lifted, or opened
// in place under agMore), as a click on it would: whatever switches the
// workspace shows where it went. The selection from, as it was before the
// switch, stays when it is inside that workspace already, a clicked session.
func (a *agents) reveal(m *Model, from *agRow, path string) tea.Cmd {
	if from != nil && from.kind != agProject && from.ws.Path == path {
		return nil
	}

	var saved tea.Cmd

	w := m.workspace(path)

	switch {
	case w == nil:
	case !a.top(m, w.Project):
		saved = a.lift(m, w.Project)

		if !a.opened[moreKey("")] { // nowhere to show it in the order held
			a.kept = nil
		}

	default:
		head := m.leadOf(w.Project)
		delete(a.opened, head) // on top now: shut when it sinks again

		if shut := a.collapsed[head]; shut && !m.pinned(head, m.leads()) || !shut && a.collapsed[machineKey(w.Project)] {
			a.fold(machineKey(w.Project), false)
			saved = a.unfold(head)
		}
	}

	rows := a.rows(m)

	i := slices.IndexFunc(rows, func(r agRow) bool { return r.shows(path) })
	if i < 0 && w != nil { // a pinned project folded in place: its heading
		head := m.leadOf(w.Project)
		i = slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == head })
	}

	if i >= 0 {
		a.l.sel = i
		a.snap(m)
	}

	return saved
}

// selected is the highlighted row, nil when nothing is selected.
func (a *agents) selected(m *Model) *agRow { return a.selectedIn(a.rows(m)) }

// selectedIn is selected among rows, the ones there are now.
func (a *agents) selectedIn(rows []agRow) *agRow {
	if a.l.sel >= 0 && a.l.sel < len(rows) && !rows[a.l.sel].inert() {
		return &rows[a.l.sel]
	}

	return nil
}

// same reports o the row r was before the rows changed, wherever it lists.
func (r *agRow) same(o agRow) bool {
	if r.kind == agSession {
		return o.kind == agSession && o.s.ID == r.s.ID
	}

	return o.kind == r.kind && o.project == r.project && (o.ws.Path == r.ws.Path || r.heads()) // a heading holds its checkout only open
}

// follow keeps the selection on row r, the one selected before the rows
// changed, rather than on whatever took its place. A row gone into its
// machine's leaves it on that, one gone into its project, one asleep under
// agMore, leaves it on the project, a project gone under a folded agMore on
// that.
func (a *agents) follow(m *Model, r *agRow) { a.followIn(m, a.rows(m), r) }

// followIn is follow among rows, the ones there are now.
func (a *agents) followIn(m *Model, rows []agRow, r *agRow) {
	if r == nil {
		return
	}

	i := slices.IndexFunc(rows, r.same)
	if i < 0 && !r.heads() {
		i = slices.IndexFunc(rows, func(o agRow) bool { return o.kind == agMachine && o.project == r.project })
	}

	if i < 0 {
		head := m.leadOf(r.project)
		i = slices.IndexFunc(rows, func(o agRow) bool { return o.kind == agProject && o.project == head })
	}

	if i < 0 {
		i = slices.IndexFunc(rows, func(o agRow) bool { return o.kind == agMore })
	}

	if i < 0 { // agMore itself is gone, its last project with it
		i = max(min(a.l.sel, len(rows)-1), 0)
	}

	a.l.sel = i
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

	if d, ok := navDelta(k.String(), n, h); ok {
		a.step(m, rows, d)
		return nil
	}

	switch k.String() {
	case "alt+up", "alt+down":
		if r != nil && r.kind == agProject && r.project != "" {
			return a.shiftProject(m, r.project, map[bool]int{true: -1, false: 1}[k.String() == "alt+up"])
		}

	case "enter", "space", "l":
		if r != nil && r.merged() && k.String() == "enter" { // its checkout's row's ⏎; space and l fold
			return a.activate(m, &agRow{kind: agWorkspace, project: r.project, ws: r.ws})
		}

		return a.activate(m, r)

	case "left", "h", "right": // as a folder in Files
		if r != nil && (r.heads() && !r.bare || r.kind == agEmpty || r.kind == agMore) && r.closed == (k.String() == "right") {
			return a.activate(m, r)
		}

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
			return flagSession(*r.s)(m)
		}

	case "r":
		return tea.Batch(loadState(), loadWorkspaces(), loadSessions())
	case "m":
		return a.menu(m, 0, h/2)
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
	case agProject:
		var saved tea.Cmd

		k := r.project
		switch {
		case r.tail && r.closed: // asleep under agMore: it opens in place
			saved = a.openInPlace(k)
		case r.tail && !r.closed:
			delete(a.opened, k)
		case a.collapsed[k]:
			saved = a.unfold(k)
		default:
			a.fold(k, true)
			delete(a.opened, k) // opened in place before it woke: asleep again, it is shut
			saved = a.saveFolds()
		}

		a.follow(m, r)
		a.snap(m)

		return saved

	case agMachine:
		a.fold(machineKey(r.project), !r.closed)
		a.follow(m, r)
		a.snap(m)

		return a.saveFolds()

	case agEmpty, agMore:
		if a.opened == nil {
			a.opened = map[string]bool{}
		}

		a.opened[moreKey(r.project)] = r.closed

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

// click is a click on row r at column x: a project heading folds in its first
// three cells, where the pointer shows the fold; elsewhere it opens the
// project's own checkout, a host's row the one there.
func (a *agents) click(m *Model, r *agRow, x int) tea.Cmd {
	if r == nil || !r.heads() || r.bare || x < 3 {
		return a.activate(m, r)
	}

	if wts := m.worktreesOf(r.project); len(wts) > 0 {
		return a.activate(m, &agRow{kind: agWorkspace, project: r.project, ws: *m.workspace(wts[0])})
	}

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
	if r == nil || r.project == "" || !r.heads() && r.kind != agEmpty {
		return false
	}

	return !r.merged() || len(m.worktreesOf(r.project)) > 1
}

// newSession is n: a project asks which of its worktrees, or a
// new one, the session goes into; any other row, and a project heading that
// holds its only worktree, asks only for the harness.
func (a *agents) newSession(m *Model, r *agRow) tea.Cmd {
	if m.asksWorktree(r) {
		return m.drop(m.worktreeMenu(r.project))
	}

	return m.harnessPicker(m.workspaceFor(r))
}

// worktreeMenu is the worktrees of project a new session can go into, each with
// what it can run beside it, and a new one.
func (m *Model) worktreeMenu(project string) *modal {
	var items []item

	for _, w := range m.wss {
		if w.Project == project {
			host, _ := proto.SplitHost(w.Path)
			items = append(items, submenu(wtGlyph(w).s()+" "+wsName(w), "", func(m *Model) *modal { return m.harnessMenu(w.Path, host) }))
		}
	}

	return newMenu("", 0, 0, append(items, separator(), item{label: "New worktree…", run: func(m *Model) tea.Cmd {
		m.promptWorktree(project, git.RandomBranch(), true)

		return nil
	}})...)
}

// harnessPicker asks what a new session in ws runs.
func (m *Model) harnessPicker(ws string) tea.Cmd {
	host, _ := proto.SplitHost(ws)

	return m.harnessPickerOn(ws, host)
}

// harnessPickerOn is harnessPicker with the session on host, "" for this
// machine.
func (m *Model) harnessPickerOn(ws, host string) tea.Cmd { return m.drop(m.harnessTitled(ws, host)) }

// harnessTitled is harnessMenu named after where the session goes, for one
// opened from what does not say it.
func (m *Model) harnessTitled(ws, host string) *modal {
	md := m.harnessMenu(ws, host)
	md.title = "New session in " + filepath.Base(ws)

	if wsHost, _ := proto.SplitHost(ws); host != "" && host == wsHost { // elsewhere the menu's first row says where
		md.title += " on " + host
	}

	return md
}

// harnessMenu is what a new session for ws can run on host, "" for this
// machine, in ws's place there (wsOn): an installed agent, the one started
// last first, or a terminal, the shell a tab opens. The session ends when it
// exits. On ws's own machine an agent with profiles has them beside it, and
// each other machine reached has a menu of its own.
func (m *Model) harnessMenu(ws, host string) *modal {
	var items []item

	wsHost, _ := proto.SplitHost(ws)
	home := host == wsHost

	if _, note := m.wsOn(ws, host); note != "" {
		items = append(items, item{label: note, sep: true})
	}

	used := map[string]time.Time{}
	for _, s := range m.sessions {
		if s.Created.After(used[s.Agent]) {
			used[s.Agent] = s.Created
		}
	}

	names := m.harnesses()
	slices.SortStableFunc(names, func(a, b string) int { return used[b].Compare(used[a]) })

	for _, name := range names {
		if home {
			items = append(items, m.agentItem(ws, name, nil))
			continue
		}

		items = append(items, item{label: name, run: func(m *Model) tea.Cmd { return m.startOn(ws, host, name, nil) }}) // a profile here names a config on this machine
	}

	if len(names) > 0 {
		items = append(items, separator())
	}

	shell := cmp.Or(m.st.Settings.Shell, strings.Join(m.st.Agents["shell"], " "))
	items = append(items, item{label: "terminal", hint: filepath.Base(shell), run: func(m *Model) tea.Cmd { return m.startOn(ws, host, "shell", nil) }}) // the daemon picks the shell

	others := slices.DeleteFunc(m.reached(), func(h string) bool { return h == wsHost })
	if home && len(others) > 0 {
		items = append(items, separator())

		for _, h := range others {
			items = append(items, submenu("On "+hostInPhrase(h), "", func(m *Model) *modal { return m.harnessMenu(ws, h) }))
		}
	}

	return newMenu("", 0, 0, items...)
}

// agentItem starts agent in ws with cmd, nil for its preset, in its active
// profile. One with several names that profile and has them all beside it. A
// host's session runs with its own config.
func (m *Model) agentItem(ws, agent string, cmd []string) item {
	profiles := m.profiles("", agent)
	if host, _ := proto.SplitHost(ws); host != "" || len(profiles) == 1 {
		return item{label: agent, run: func(m *Model) tea.Cmd { return m.newSession(ws, agent, cmd) }}
	}

	now := profiles[max(slices.IndexFunc(profiles, m.starts(agent)), 0)]

	return item{
		label: agent, hint: now.name + " ›",
		run: func(m *Model) tea.Cmd { return m.spawn(ws, agent, cmd, now.env) },
		sub: func(m *Model) *modal { return m.startMenu(ws, agent, cmd) },
	}
}

// starts reports the profile new sessions of agent start with.
func (m *Model) starts(agent string) func(profile) bool {
	env := m.activeEnv(agent)

	return func(p profile) bool { return slices.Equal(p.env, env) }
}

// startMenu is the profiles a new session of agent in ws can run cmd with,
// nil for the agent's preset, the active one marked.
func (m *Model) startMenu(ws, agent string, cmd []string) *modal {
	return m.profileMenu("", m.profiles("", agent), m.starts(agent), func(p profile) tea.Cmd { return m.spawn(ws, agent, cmd, p.env) })
}

// resumePicker is a worktree's Resume: a session in ws runs an installed
// agent's resumeCmd. It asks only where there is a choice (resumeMenu).
func (m *Model) resumePicker(ws string) tea.Cmd {
	items := m.resumeItems(ws)
	if len(items) == 0 {
		return flash("no installed agent can resume", true)
	}

	md := m.resumeMenu(items)
	if md == nil {
		return items[0].run(m)
	}

	md.title = "Resume in " + filepath.Base(ws)

	return m.drop(md)
}

// resumeItems are the installed agents that can resume in ws.
func (m *Model) resumeItems(ws string) []item {
	var items []item

	for _, name := range m.harnesses() {
		if cmd := m.resumeCmd(name); cmd != nil {
			items = append(items, m.agentItem(ws, name, cmd))
		}
	}

	return items
}

// resumeMenu asks which of items, agents that can resume, else for the profile
// of the only one, whose config holds the conversations; nil with neither to
// ask.
func (m *Model) resumeMenu(items []item) *modal {
	switch {
	case len(items) > 1:
		return newMenu("", 0, 0, items...)
	case len(items) == 1 && items[0].sub != nil:
		return items[0].sub(m)
	}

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

// profileMenu is a menu of an agent's profiles: each a block of rows as
// Usage's wide layout draws its account (roomRows), the one on reports marked
// ● and selected.
func (m *Model) profileMenu(title string, profiles []profile, on func(profile) bool, run func(profile) tea.Cmd) *modal {
	nameW, labelW := 0, 0

	for _, p := range profiles {
		nameW = max(nameW, strWidth(p.name), strWidth(p.account.Plan), strWidth(staleWord(p.account)))
		labelW = max(labelW, labelsWidth(p.account))
	}

	// What a row takes besides its meter: the frame and the blanks a menu puts
	// at both ends and before its right, "● name  ", the label and
	// "93%   2d 17h".
	frame := 2 + 3 + 2 + nameW + 2 + labelW + 1 + 13
	w := min(frame+pickMeter, m.w-2)

	md := newMenu(title, 0, 0)
	md.w = w

	for _, p := range profiles {
		it := item{label: p.name, lead: on(p), run: func(*Model) tea.Cmd { return run(p) }}
		rows := roomRows(p.account, p.name, it.lead, nameW, labelW, max(w-frame, 3))
		it.segs, it.right = rows[0][0], rows[0][1]

		for _, r := range rows[1:] {
			it.more = append(it.more, item{segs: r[0], right: r[1]})
		}

		md.items = append(md.items, it)
	}

	md.refilter()

	return md
}

// profile is one config a session of an agent can run in: what it sets,
// what a row says of it and the account it spends.
type profile struct {
	name, hint string
	env        []string
	account    proto.Account
}

// profiles are the configs a session of agent can run in on host, "" for
// this machine: its default, which sets nothing, its [profiles], then each
// config pando saw it run in that none of them sets. A host's are the
// accounts its own daemon lists.
func (m *Model) profiles(host, agent string) []profile {
	if host != "" {
		return m.hostProfiles(host, agent)
	}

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

	for i := range out {
		out[i].account, _ = m.spends(agent, out[i].env)
	}

	return out
}

// hostProfiles are the configs agent has on host (proto.Host.Accounts).
func (m *Model) hostProfiles(host, agent string) []profile {
	i := slices.IndexFunc(m.hosts, func(h proto.Host) bool { return h.Name == host })
	if i < 0 {
		return nil
	}

	var out []profile

	for _, a := range m.hosts[i].Accounts {
		if a.Agent == agent {
			out = append(out, profile{name: a.Name, env: a.Env, account: a})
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

	host, _ := proto.SplitHost(s.ID)

	return s.Conversation != nil && len(m.st.ResumeID[s.Conversation.Agent]) > 0 && len(m.profiles(host, s.Conversation.Agent)) > 1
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
// directory, as in Usage. Every frame asks: the answer is kept until state,
// sessions or hosts come again.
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

	name := ""
	if p := m.profileIn(s, s.Conversation.Agent); len(p.env) > 0 {
		name = p.name
	}

	m.profileOn[s.ID] = name

	return name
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

// profileIn is the profile of agent that session s runs in; a config no
// profile lists goes by its directory, as in Usage, its account unknown.
func (m *Model) profileIn(s *proto.Session, agent string) profile {
	host, _ := proto.SplitHost(s.ID)
	profiles := m.profiles(host, agent)
	now := runsWith(s, profiles, m.st.ResumeEnv[agent])

	for _, p := range profiles {
		if slices.Equal(slices.Sorted(slices.Values(p.env)), now) {
			return p
		}
	}

	if len(now) == 0 {
		return profile{name: "default"}
	}

	_, dir, _ := strings.Cut(now[0], "=")

	return profile{name: proto.ConfigName(agent, dir, profileNames(profiles)), env: now}
}

// moveProfile asks which profile session id's agent continues in.
func (m *Model) moveProfile(id string) tea.Cmd { return m.drop(m.moveMenu(id)) }

// moveMenu is the profiles session id's agent can continue in, the one it is
// in marked; nil when it cannot move. The agent ends and resumes the same
// conversation there (session.profile), so it loads that profile's settings,
// skills and servers from then on.
func (m *Model) moveMenu(id string) *modal {
	s := m.session(id)
	if !m.canMove(s) {
		return nil
	}

	host, _ := proto.SplitHost(id)
	moves := m.movesTo(s)
	in := func(p profile) bool {
		return !slices.ContainsFunc(moves, func(to profile) bool { return slices.Equal(to.env, p.env) })
	}

	return m.profileMenu("", m.profiles(host, s.Conversation.Agent), in, func(p profile) tea.Cmd {
		if in(p) {
			return nil
		}

		return moveTo(id, p)
	})
}

// movable are the sessions awake under heading r that can move to another
// profile. For a project on several machines those on this one: each has
// profiles of its own, so the hosts' rows move theirs.
func (m *Model) movable(r *agRow) []string {
	if !r.heads() || r.project == "" {
		return nil
	}

	var ids []string

	for _, s := range r.ss {
		if host, _ := proto.SplitHost(s.Workspace); r.many && host != "" {
			continue
		}

		if canSleep(*s) && m.canMove(s) {
			ids = append(ids, s.ID)
		}
	}

	return ids
}

// moveProfiles asks which profile sessions ids continue in.
func (m *Model) moveProfiles(ids []string) tea.Cmd { return m.drop(m.movesMenu(ids)) }

// movesMenu is the profiles sessions ids can continue in; picking one
// moves those not in it yet, as moveProfile does one. The title says how many
// are working: the move stops their turn, and leaves alone one that began to
// work since.
// ponytail: one agent's profiles for all of them, as the daemon knows only
// claude's conversations; a second agent there needs a choice of agent here.
func (m *Model) movesMenu(ids []string) *modal {
	var (
		profiles []profile
		working  []string
	)

	config := func(p profile) string { return strings.Join(p.env, "\n") } // not its name: one of [profiles] can be named default too
	to := map[string][]string{}                                           // the sessions each profile would get, by its config

	for _, id := range ids {
		s := m.session(id)
		if !m.canMove(s) {
			continue
		}

		if profiles == nil {
			host, _ := proto.SplitHost(id)
			profiles = m.profiles(host, s.Conversation.Agent)
		}

		if s.Status == "running" {
			working = append(working, id)
		}

		for _, p := range m.movesTo(s) {
			to[config(p)] = append(to[config(p)], id)
		}
	}

	if len(to) == 0 {
		return nil
	}

	title := "Move " + plural(len(ids), "session") + " to profile"
	if len(working) > 0 {
		title += fmt.Sprintf(" (%d working)", len(working))
	}

	in := func(p profile) bool { return len(to[config(p)]) == 0 } // all of them are

	return m.profileMenu(title, profiles, in, func(p profile) tea.Cmd {
		if in(p) {
			return nil
		}

		var cmds []tea.Cmd

		for _, id := range to[config(p)] {
			s := m.session(id)
			if s == nil || !canSleep(*s) || s.Status == "running" && !slices.Contains(working, id) { // one that ended, fell asleep or began to work under the menu stays
				continue
			}

			cmds = append(cmds, do("session.profile", proto.SessionProfileParams{ID: id, Env: p.env}))
		}

		note := "moving " + plural(len(cmds), "session") + " to " + p.name + "…"
		if stay := len(to[config(p)]) - len(cmds); stay > 0 {
			note += fmt.Sprintf(" (%d changed meanwhile and stay)", stay)
		}

		return tea.Batch(append(cmds, flash(note, false))...)
	})
}

// moveCommands are the palette's commands that move session id, each a row: to
// another profile, and to or as a copy on every machine there is (hostMoves).
func (m *Model) moveCommands(id string) []item {
	var out []item
	if m.canMove(m.session(id)) {
		out = append(out, item{label: "Move to profile…", run: func(m *Model) tea.Cmd { return m.moveProfile(id) }})
	}

	return append(out, m.hostMoves(id)...)
}

// moveItems are moveCommands in a menu: a row for the profiles, one to move
// and one to copy, however many machines there are.
func (m *Model) moveItems(id string) []item {
	var out []item
	if m.canMove(m.session(id)) {
		out = append(out, submenu("Move to profile", "", func(m *Model) *modal { return m.moveMenu(id) }))
	}

	if to := m.machineItems(id, false); len(to) > 0 {
		out = append(out, listed("Move to machine", to), listed("Copy to machine", m.machineItems(id, true)))
	}

	return out
}

// hostMoves are the commands that move session id to another machine, or copy
// it there.
func (m *Model) hostMoves(id string) []item {
	to, copies := m.machineItems(id, false), m.machineItems(id, true)
	for i := range to {
		to[i].label = "Move to " + hostInPhrase(to[i].label)
		copies[i].label = "Copy to " + hostInPhrase(copies[i].label)
	}

	return append(to, copies...)
}

// machineItems are the machines session id can move to, or be copied to: a
// session here to each host reached, a host's back here.
func (m *Model) machineItems(id string, copied bool) []item {
	if m.carrying[id] != "" {
		return nil
	}

	if host, _ := proto.SplitHost(id); host != "" {
		if !slices.ContainsFunc(m.hosts, func(h proto.Host) bool { return h.Name == host && h.State == "connected" }) {
			return nil
		}

		return []item{{label: thisMachine, run: moveHost(proto.SessionHostParams{ID: id, Host: "local", Copy: copied}, hostInPhrase(""))}}
	}

	var out []item

	for _, h := range m.hosts {
		if h.State == "connected" {
			out = append(out, item{label: h.Name, run: moveHost(proto.SessionHostParams{ID: id, Host: h.Name, Copy: copied}, h.Name)})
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
			item{label: verb + " session", run: func(m *Model) tea.Cmd { return m.carryHost(msg.p, msg.where) }},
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
	host, _ := proto.SplitHost(s.ID)
	profiles := m.profiles(host, agent)
	now := runsWith(s, profiles, m.st.ResumeEnv[agent])

	return slices.DeleteFunc(profiles, func(p profile) bool { return slices.Equal(slices.Sorted(slices.Values(p.env)), now) })
}

// moveTo moves session id to profile p (session.profile).
func moveTo(id string, p profile) tea.Cmd {
	return tea.Batch(flash("moving the session to "+p.name+"…", false), do("session.profile", proto.SessionProfileParams{ID: id, Env: p.env}))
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
		title, label = "Kill "+sessionName(*r.s)+" session?", "Kill session"
		method, params = "session.kill", killParams(r.s.ID)

	case r.kind == agWorkspace && !r.ws.Main:
		kill = m.sessionsIn(r.ws.Path)
		title = fmt.Sprintf("Delete worktree %s? The checkout %s is removed, the branch stays.%s",
			cmp.Or(r.ws.Branch, filepath.Base(r.ws.Path)), r.ws.Path, killedText(len(kill)))
		label, method, params = "Delete worktree", "workspace.remove", map[string]string{"path": r.ws.Path}

	case r.kind == agEmpty: // a count, nothing to close
		return nil

	case r.project != "": // the project row, or its own checkout: never deleted, only closed
		var paths []string

		for _, w := range m.wss {
			if w.Project == r.project {
				paths = append(paths, w.Path)
			}
		}

		name := filepath.Base(r.project)
		if m.leads()[r.project] != "" { // the other machines keep theirs
			name += " on " + agLabel(agRow{kind: agMachine, project: r.project})
		}

		kill = m.sessionsIn(paths...)
		title = fmt.Sprintf("Close project %s? It leaves Sessions, nothing on disk changes.%s",
			name, killedText(len(kill)))
		label, method, params = "Close project", "project.remove", map[string]string{"path": r.project}

	default:
		return nil
	}

	killed := kill
	if r.kind == agSession {
		killed = []string{r.s.ID}
	}

	m.modal = newDialog(title,
		item{label: label, run: func(*Model) tea.Cmd {
			a.killed = killed

			return killThen(kill, method, params)
		}},
		cancelItem())

	return nil
}

// wsName is what a worktree row says: its branch, else its directory.
func wsName(w proto.Workspace) string {
	if w.Branch != "" {
		return w.Branch
	}

	return filepath.Base(w.Path)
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
		return "Kill session…"
	case r.kind == agWorkspace && !r.ws.Main:
		return "Delete worktree…"
	case r.kind == agEmpty:
		return ""
	case r.project != "":
		return "Close project…"
	}

	return ""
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

// killParams kill session id and no other: one gone meanwhile must not end the
// session its id happens to name.
func killParams(id string) map[string]any { return map[string]any{"id": id, "exact": true} }

// killThen calls method, which removes a workspace or a project, then kills
// sessions ids, and calls again where the daemon refused for them. Any other
// refusal kills none.
func killThen(ids []string, method string, params any) tea.Cmd {
	return func() tea.Msg {
		refused := proto.Call(method, params, nil)
		if refused != nil && !strings.HasPrefix(refused.Error(), proto.ErrHasSessions) {
			return flashMsg{method + ": " + refused.Error(), true}
		}

		for _, id := range ids {
			err := proto.Call("session.kill", killParams(id), nil)
			if err != nil && !strings.HasPrefix(err.Error(), proto.ErrUnknownSession) { // one that ended meanwhile is what was asked for
				return flashMsg{"session.kill: " + err.Error(), true}
			}
		}

		if refused == nil { // ids were in a worktree git no longer has: no reason for the daemon to refuse its project
			return nil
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

	return m.ag.remove(m, &agRow{kind: agSession, s: s})
}

// items are the Agents commands for the selected row.
func (a *agents) items(m *Model) []item {
	r := a.selected(m)

	create := []item{
		{label: "New session…", hint: "n", run: func(m *Model) tea.Cmd { return a.newSession(m, r) }},
		{label: "New worktree…", hint: "w", run: func(m *Model) tea.Cmd { return a.newWorktree(m, r) }},
		{label: "Add project…", hint: "a", run: func(m *Model) tea.Cmd { return a.key(m, tea.KeyPressMsg{Code: 'a', Text: "a"}) }},
		{label: "Open project…", run: func(m *Model) tea.Cmd { return m.projectPicker() }},
	}
	goTo := []item{
		{label: "Go to session…", hint: "alt+t", run: func(m *Model) tea.Cmd { return m.openQuick(qoSessions) }},
		{label: "Go to next waiting", hint: "alt+a", run: func(m *Model) tea.Cmd { return m.nextAlarm() }},
	}

	if len(m.interrupted()) > 0 {
		goTo = append(goTo, item{label: "Continue interrupted…", run: func(m *Model) tea.Cmd { m.openContinue(time.Time{}); return nil }})
	}

	if r != nil && (r.kind == agWorkspace || r.kind == agSession || r.heads() && r.project != "") { // a worktree to resume in
		create = slices.Insert(create, 1, item{label: "Resume session…", run: func(m *Model) tea.Cmd { return m.resumePicker(r.checkout()) }})
	}

	var row, remove []item // what the selected row can do, and its end

	if r != nil && r.project != "" && r.kind == agProject {
		p, pinned := r.project, m.pinned(r.project, m.leads())
		row = append(row, item{label: pinLabel(pinned), hint: "p", run: func(m *Model) tea.Cmd {
			if m.pinned(p, m.leads()) != pinned { // done from elsewhere under the menu
				return nil
			}

			return m.togglePin(p)
		}})
	}

	if r != nil {
		if host, _ := proto.SplitHost(cmp.Or(r.project, r.ws.Path)); host != "" && m.viewOn(viewMachines) { // a host's row: what that machine is like
			row = append(row, item{label: "Machine details", run: func(m *Model) tea.Cmd { return m.openMachines(host) }})
		}
	}

	if r != nil {
		if ids := m.movable(r); len(ids) > 0 {
			row = append(row, item{label: "Move sessions to profile…", run: func(m *Model) tea.Cmd { return m.moveProfiles(ids) }})
		}
	}

	if r != nil && r.project != "" && r.kind == agProject && len(m.st.Projects) > 1 && a.projectMovable(m, r.project) {
		// What a drag does, for the keyboard: the project keeps its place in
		// config, so the order survives a restart either way.
		row = append(row,
			item{label: "Move project up", hint: "alt+↑", run: func(m *Model) tea.Cmd { return a.shiftProject(m, r.project, -1) }},
			item{label: "Move project down", hint: "alt+↓", run: func(m *Model) tea.Cmd { return a.shiftProject(m, r.project, 1) }})
	}

	if r != nil && r.kind == agSession {
		id := r.s.ID

		row = append(row,
			item{label: "Rename session…", hint: "R", run: func(m *Model) tea.Cmd { return m.renameSession(id) }},
			item{label: flagLabel(*r.s), hint: "f", run: flagSession(*r.s)})
		if canSleep(*r.s) {
			row = append(row, item{label: "Sleep session", hint: "z", run: func(m *Model) tea.Cmd { return m.sleepSession(id) }})
		}

		row = append(row, m.moveCommands(id)...)
	}

	if label := removeLabel(r); label != "" {
		remove = []item{{label: label, hint: "x", run: func(m *Model) tea.Cmd { return a.remove(m, r) }}}
	}

	if r != nil && (r.kind == agWorkspace || r.merged()) && m.sessionCount(r.ws.Path) > 1 {
		row = append(row, item{label: "Split sessions", run: func(m *Model) tea.Cmd { return m.splitSessions(r.ws.Path) }})
	}

	return menuGroups(create, row, goTo, remove)
}

func (a *agents) menu(m *Model, x, y int) tea.Cmd { return m.menuOf(a.menuItems(m), x, y) }

// menuItems are items as a menu lists them: what a command would ask next, and
// the machines, in menus beside their rows.
func (a *agents) menuItems(m *Model) []item {
	r := a.selected(m)
	items := a.items(m)

	if ws := m.workspaceFor(r); ws != "" || m.asksWorktree(r) {
		beside(items, "New session…", func(m *Model) *modal {
			if m.asksWorktree(r) {
				return m.worktreeMenu(r.project)
			}

			host, _ := proto.SplitHost(ws)

			return m.harnessMenu(ws, host)
		})
	}

	if r == nil {
		return items
	}

	m.besideResume(items, r.checkout())

	if ids := m.movable(r); len(ids) > 0 {
		beside(items, "Move sessions to profile…", func(m *Model) *modal { return m.movesMenu(ids) })
	}

	if r.kind == agSession {
		if flat := m.moveCommands(r.s.ID); len(flat) > 0 {
			at := slices.IndexFunc(items, func(it item) bool { return it.label == flat[0].label })
			items = slices.Replace(items, at, at+len(flat), m.moveItems(r.s.ID)...)
		}
	}

	return items
}

// besideResume gives Resume session… of items the agents that can resume in ws
// beside it, where there is a choice.
func (m *Model) besideResume(items []item, ws string) {
	agents := m.resumeItems(ws)
	if m.resumeMenu(agents) != nil {
		beside(items, "Resume session…", func(m *Model) *modal { return m.resumeMenu(agents) })
	}
}

// checked is a menu label with VS Code's check column: ✓ when on.
func checked(on bool, label string) string {
	if on {
		return "✓ " + label
	}

	return "  " + label
}

func (a *agents) mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd {
	mo := msg.Mouse()

	switch msg.(type) {
	case tea.MouseWheelMsg:
		a.l.wheel(wheelDelta(mo), len(a.rows(m)), m.bodyH(viewAgents))

	case tea.MouseClickMsg:
		rows := a.rows(m)

		i := a.pressed(m, rows, y)
		if i < 0 {
			return nil
		}

		a.l.sel = i
		if mo.Button == tea.MouseRight {
			return a.menu(m, mo.X, mo.Y)
		}

		if b, ok := hit(a.buttons.acts, x); ok && mo.Button == tea.MouseLeft && rows[i].same(a.buttons.row) {
			return b.run(m)
		}

		// A project row drags up and down the list; a press that never leaves
		// its row is a click, so it waits for the release.
		if p := rows[i].project; mo.Button == tea.MouseLeft && rows[i].kind == agProject && p != "" && len(m.st.Projects) > 1 && a.projectMovable(m, p) {
			m.drag = &drag{kind: dragRow, proj: p, x0: x, y0: mo.Y}
			return nil
		}
		// A session of the worktree in view, the editor groups' own, drags
		// its tab out to them as Files' file does.
		out := mo.Button == tea.MouseLeft && rows[i].kind == agSession && rows[i].ws.Path == m.ws

		cmd := a.click(m, &rows[i], x)
		if out {
			m.drag = &drag{kind: dragOpen, tab: rows[i].s.ID}
		}

		return cmd
	}

	return nil
}

// dragRowTo marks where the dragged project would land, a hairline between
// the rows (dropSlot), and the release moves it there and tells the daemon.
// Let go anywhere else it stays; a press that never left its row is a click
// instead.
func (a *agents) dragRowTo(m *Model, d *drag, y int, release bool) tea.Cmd {
	if y != d.y0 {
		d.moved = true
	}

	if d.moved {
		d.to = a.dropOn(m, d)
	}

	if !release {
		return nil
	}

	m.drag = nil

	switch {
	case !d.moved:
		return a.click(m, a.selected(m), d.x0)
	case d.to == "":
		return nil
	}

	a.moveProject(m, d.proj, d.to)

	return do("project.move", proto.MoveParams{Path: d.proj, To: slices.Index(m.st.Projects, d.proj)})
}

// dropOn is the project on top whose place drag d would take (projectDrop);
// "" for none or its own.
func (a *agents) dropOn(m *Model, d *drag) string {
	y := m.hoverRow(viewAgents)
	if y < 0 {
		return ""
	}

	return a.projectDrop(m, d.proj, a.rows(m), a.l.top+y)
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
	to := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == d.to })

	switch {
	case from < 0 || to < 0:
		return -1
	case to < from:
		return to
	}

	to = treeEnd(rows, to)
	if to+1 < len(rows) && rows[to+1].kind == agGap {
		to++
	}

	return to + 1
}

// treeEnd is the last row of the project heading at row i, with what hangs
// off it.
func treeEnd(rows []agRow, i int) int {
	for i+1 < len(rows) && rows[i+1].kind > agProject && rows[i+1].kind <= agSub {
		i++
	}

	return i
}

// held are the first and last rows of the project a drag carries, with what
// hangs off it, once it has moved; -1, -1 for none.
func (a *agents) held(m *Model, rows []agRow) (from, last int) {
	d := m.drag
	if d == nil || d.kind != dragRow || !d.moved {
		return -1, -1
	}

	from = slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == d.proj })
	if from < 0 {
		return -1, -1
	}

	return from, treeEnd(rows, from)
}

// shiftProject moves a project d places and saves it at once: the menu's and
// alt+↑↓'s half of the drag.
func (a *agents) shiftProject(m *Model, path string, d int) tea.Cmd {
	if !a.projectMovable(m, path) {
		return nil
	}

	order := a.topProjects(m)
	i := slices.Index(order, path)

	j := i + d
	if i < 0 || j < 0 || j >= len(order) { // nothing crosses under agMore
		return nil
	}

	a.moveProject(m, path, order[j])

	return do("project.move", proto.MoveParams{Path: path, To: slices.Index(m.st.Projects, path)})
}

// projectMovable says whether project p moves by hand (topProjects).
func (a *agents) projectMovable(m *Model, p string) bool {
	return slices.Contains(a.topProjects(m), p)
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

	a.kept = nil // asked for: it moves now
	rest := slices.Delete(slices.Clone(*order), i, i+1)
	*order = slices.Insert(rest, j, from)

	rows := a.rows(m)
	if k := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == from }); k >= 0 {
		a.l.sel = k
		a.snap(m)
	}
}

// worktreesOf are the paths of project's worktrees, in their own order.
func (m *Model) worktreesOf(project string) []string {
	var out []string

	for _, w := range m.wss {
		switch {
		case w.Project != project:
		case w.Main:
			out = slices.Insert(out, 0, w.Path)
		default:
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

// projectName is what the project on screen is called.
func (m *Model) projectName() string { return filepath.Base(cmp.Or(m.projectOf(m.ws), m.ws)) }

// moveSession puts session id where session to sits in the model's own
// list, as session.move does in the daemon's: its shells go with it. The
// daemon is told once, on release.
func (m *Model) moveSession(id, to string) {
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
}

// waitStates are the session states that wait on the user, the most urgent
// first.
var waitStates = []string{"blocked", "limit", "exited", "done", "flag"}

// waitRank is how much s waits on the user: below 0, the least for the first
// of waitStates; 0 when it does not.
func waitRank(s *proto.Session) int {
	i := slices.Index(waitStates, sessionState(*s))
	if i < 0 {
		return 0
	}

	return i - len(waitStates)
}

// alarms are the sessions waiting on the user: blocked, then stopped at a
// plan limit, then ended with an error, then finished unseen, the one
// waiting longest first in each. Not a flagged one: opening it does not unflag
// it.
func (m *Model) alarms() []proto.Session {
	type waiting struct {
		s    *proto.Session
		rank int
	}

	var q []waiting // ranked once and copied last: the status bar asks in every frame

	for _, s := range m.mainSessions() {
		if rank := waitRank(s); rank < -1 { // -1 is a flagged one
			q = append(q, waiting{s, rank})
		}
	}

	slices.SortStableFunc(q, func(a, b waiting) int {
		return cmp.Or(a.rank-b.rank, a.s.Updated.Compare(b.s.Updated))
	})

	out := make([]proto.Session, len(q))
	for i, w := range q {
		out[i] = *w.s
	}

	return out
}

// nextAlarm opens the alarm after the session on screen, the first of them
// when it is none: each press walks on.
func (m *Model) nextAlarm() tea.Cmd {
	q := m.alarms()
	if len(q) == 0 {
		return flash("nothing is waiting", false)
	}

	i := slices.IndexFunc(q, func(s proto.Session) bool { return m.showsSession() && s.ID == m.sess })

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

	m.modal = newDirPicker(m, "Add project", "Add", start, func(_ *Model, dir string) tea.Cmd {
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
	waits           bool     // the screen on its way comes once its session draws: asking for one now is no asking twice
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
	links     lineLinks  // the links of the line last looked at
	drawn     []termRow  // the rows of the last frame, top to bottom
	spare     []termRow  // the ones before them, whose room the next frame's take
	followed  bool       // a ctrl+click followed a link: its release is not the app's either
	echo      echo       // what was typed into a host's session ahead of scr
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

	a, b = 0, math.MaxInt32 // to the end of the line, however wide the window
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

	cmds := []tea.Cmd{m.fetchTerm(0)}
	if !m.tiled() {
		return tea.Batch(append(cmds, m.fetchMain(0))...)
	}

	m.eachGroup(func() { cmds = append(cmds, m.fetchMain(0)) })

	return tea.Batch(cmds...)
}

// fetchSession refreshes the terminals showing session id, the only ones its
// output changed, but for one the new screen comes to by itself.
func (m *Model) fetchSession(id string) tea.Cmd {
	var cmds []tea.Cmd

	if t := &m.tv; id == t.id && !t.comes(id) {
		cmds = append(cmds, m.fetchTerm(0))
	}

	group := func() {
		if !m.term.comes(id) {
			cmds = append(cmds, m.fetchMain(0))
		}
	}

	if !m.tiled() {
		if id == m.sess {
			group()
		}

		return tea.Batch(cmds...)
	}

	for _, p := range m.grid.leaves() {
		if ifElse(p == m.cur, m.sess, p.g.sess) == id {
			m.within(p, group)
		}
	}

	return tea.Batch(cmds...)
}

// comes reports a screen of session id that the daemon sends as soon as the
// session draws.
func (t *term) comes(id string) bool { return t.waits && t.flight == id }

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

// takeoff numbers a screen of session id for t, the one after version after or
// with 0 the one it has now, false while one is on its way and only asking for
// another after it. A screen of another session held nothing up: it lands on no
// terminal. Nor does one that waits, which the daemon drops for this one.
func (m *Model) takeoff(t *term, id string, after int) (int, bool) {
	if t.fetching && t.flight == id {
		t.again = true
		return 0, false
	}

	m.flights++
	t.fetching, t.waits, t.again, t.flight, t.seq = after == 0, after != 0, false, id, m.flights

	return t.seq, true
}

// flight brings the screen p asks for as number seq. A host's session has a
// connection of its own for them: dialing one costs a trip there each time.
func (m *Model) flight(p proto.ScreenParams, seq int) tea.Cmd {
	m.kitty.want(&p)

	call := proto.Call

	if host, _ := proto.SplitHost(p.ID); host != "" {
		if m.lines[p.ID] == nil {
			m.lines[p.ID] = proto.NewConn(proto.SocketPath())
		}

		call = m.lines[p.ID].Call
	}

	return func() tea.Msg {
		var scr proto.Screen

		err := call("session.screen", p, &scr)

		return screenMsg{p.ID, scr, err, seq}
	}
}

// fetchMain asks for the main area's screen, the one after version after or
// with 0 the one it has now.
func (m *Model) fetchMain(after int) tea.Cmd {
	t := &m.term
	if m.sess == "" || m.w == 0 || !m.showsSession() {
		return nil
	}

	seq, ok := m.takeoff(t, m.sess, after)
	if !ok {
		return nil
	}

	// One column less than the view: the scrollbar has it.
	p := proto.ScreenParams{ID: m.sess, Cols: max(m.mainW()-1, 1), Rows: m.mainH(), Scroll: t.scroll, After: after}

	if t.id == m.sess { // the scroll counts back from this screen
		p.Pushed = t.scr.Pushed
	}

	p.Cols, p.Rows = t.ownSize(p.ID, p.Cols, p.Rows)

	return m.flight(p, seq)
}

// onScreen routes a screen to whichever terminal asked for it.
func (m *Model) onScreen(msg screenMsg) tea.Cmd {
	m.did = frameChange{} // an answer to a question asked again since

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
		fetch func(after int) tea.Cmd
	}{{&m.term, m.sess, m.fetchMain}, {&m.tv.term, m.tv.id, m.fetchTerm}} {
		if msg.id != t.want || msg.seq != t.t.seq {
			continue
		}

		waited := t.t.waits
		t.t.fetching, t.t.waits = false, false

		var find tea.Cmd

		if msg.err == nil {
			held, was := t.t.id == msg.id, t.t.scroll
			if held && t.t.scroll > 0 { // the page moved up with its text, as the daemon moved it
				t.t.scroll += msg.scr.Pushed - t.t.scr.Pushed
			}

			t.t.settle(&msg)

			same := looksAs(msg.scr, t.t.scr)

			t.t.id, t.t.scr = msg.id, msg.scr
			if t.t.scroll = min(t.t.scroll, msg.scr.Scrollback); t.t.ownScroll() { // back on its own live view
				t.t.scroll = 0
			}

			if !held || !same || t.t.scroll != was {
				m.did = m.did.and(frameChange{at: m.spot(t.t)})
			}

			find = t.t.refind(m)
		} else {
			t.t.sized, m.did = termSize{}, everything // it may never have arrived
		}

		if t.t.again {
			t.t.again = false
			return tea.Batch(find, t.fetch(0)) // its own screen: another's flight must not set its again
		}

		// A host's next screen is asked for ahead: the trip there is over when
		// the session draws. After the last of a process comes the first of the
		// one that took its place, whose event may have come before.
		if host, _ := proto.SplitHost(msg.id); host != "" && msg.err == nil && (waited || msg.scr.Version != 0) {
			return tea.Batch(find, t.fetch(msg.scr.Version))
		}

		if find != nil {
			return find
		}
	}

	return nil
}

// spaceSessions are the sessions of the workspace in view the main area
// shows: its agents' and its plain terminals, which have tabs there too,
// not the Terminal panel's shells.
func (m *Model) spaceSessions() []proto.Session {
	return slices.DeleteFunc(slices.Clone(m.sessions), func(s proto.Session) bool { return s.Agent == termAgent || s.Workspace != m.ws })
}

// mainSessions are the sessions the Sessions tree lists: the agents'
// (harness), not a plain terminal, whose tab is all there is of it, nor the
// Terminal panel's shells: pointers into Model.sessions, in its order.
func (m *Model) mainSessions() []*proto.Session {
	out := make([]*proto.Session, 0, len(m.sessions))

	for i := range m.sessions {
		if s := &m.sessions[i]; s.Agent != termAgent && m.harness(s) {
			out = append(out, s)
		}
	}

	return out
}

// plainTerms are the [agents] presets that start a terminal, not an agent.
var plainTerms = []string{"shell", termAgent, "browser"}

// harness reports session s an agent's: started from an [agents] preset
// other than plainTerms, or running one in its shell.
func (m *Model) harness(s *proto.Session) bool {
	return !slices.Contains(plainTerms, s.Agent) && len(m.st.Agents[s.Agent]) > 0 || m.runsAgent(s)
}

// endTerm ends session id when it is a plain terminal, whose tab closing
// is the end of it; an agent's runs on in Sessions.
func (m *Model) endTerm(id string) tea.Cmd {
	if s := m.session(id); s == nil || m.harness(s) {
		return nil
	}

	return do("session.kill", killParams(id))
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
func (m *Model) tabGlyph(s proto.Session) (string, ink) {
	if (s.Agent == termAgent || s.Agent == "browser") && !m.runsAgent(&s) {
		return "", 0
	}

	return m.stateGlyph(s)
}

// shells are the programs a session waits in; anything else running in one
// names its tab.
var shells = []string{"bash", "zsh", "fish", "sh", "dash", "ksh", "tcsh", "nu", "elvish", "xonsh"}

// sessionName is what a list calls a session: its fullName, cut to 32 cells.
func sessionName(s proto.Session) string { return truncate(fullName(s), 32, "…") }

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
	end := []item{{label: "Kill session…", run: func(m *Model) tea.Cmd { return m.confirmKill(id) }}}
	if s := m.session(id); s != nil && canSleep(*s) {
		end = slices.Insert(end, 0, item{label: "Sleep session", run: func(m *Model) tea.Cmd { return m.sleepSession(id) }})
	}

	top := []item{{label: "Rename…", run: func(m *Model) tea.Cmd { return m.renameSession(id) }}}
	if s := m.session(id); s != nil {
		top = append(top, item{label: flagLabel(*s), run: flagSession(*s)})
	}

	m.modal = newMenu("", m.mouseX, m.mouseY, menuGroups(top, m.moveItems(id), end)...)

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
		item{label: "Sleep session", run: run}, cancelItem())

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
		return "Remove flag"
	}

	return "Flag to come back to"
}

// flagSession puts s's flag on, or takes it off, as flagLabel says, whatever a
// script did to it since: a flagged session keeps its tint until then, opened
// or not.
func flagSession(s proto.Session) func(m *Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		if now := m.session(s.ID); now != nil {
			now.Flagged = !s.Flagged // at once; the daemon's list follows
		}

		return do("session.flag", map[string]any{"id": s.ID, "flagged": !s.Flagged})
	}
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

		return tea.Sequence(do("session.rename", map[string]string{"id": id, "name": v}), loadSessions()) // one refused goes back
	})

	return nil
}

// sessionHint is what the session in view has to say at the far end of its
// top edge: that it exited, or how far it is scrolled back.
func (m *Model) sessionHint() seg {
	s := m.session(m.sess)
	if s == nil {
		return seg{}
	}

	switch {
	case m.carrying[s.ID] != "":
		return sg(" moving to "+m.carrying[s.ID]+"… ", fg(pal.warn))
	case m.waking[s.ID]:
		return sg(" waking… ", fg(pal.warn))
	case s.Status == "asleep":
		return sg(" asleep · any key wakes it ", dim)
	case s.Status == "exited":
		return sg(fmt.Sprintf(" exited %d · x in Sessions to close ", s.ExitCode), fg(pal.errc))
	case m.term.scroll > 0:
		return sg(fmt.Sprintf(" scrollback -%d ", m.term.scroll), fg(pal.warn))
	}

	return seg{}
}

// runsAgent reports an agent in the foreground of terminal s, claude typed
// at its prompt: the daemon reads its screen as it
// does an agent session's, so its state is worth a glyph.
func (m *Model) runsAgent(s *proto.Session) bool {
	for name, cmd := range m.st.Agents {
		if !slices.Contains(plainTerms, name) && len(cmd) > 0 && filepath.Base(cmd[0]) == s.Program {
			return true
		}
	}

	return false
}

func (t *term) view(m *Model, w, _ int) []string {
	if m.session(m.sess) == nil || t.id != m.sess {
		return nil
	}

	h := len(t.scr.Lines)

	return t.rows(m, w, 0, h, t.bar(h).cells(m.barState("session")))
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

	if !t.hasSel && t.scroll == 0 {
		m.did = frameChange{} // until its app answers
	}

	t.hasSel = false

	s := m.session(id)
	if id == "" || (s != nil && s.Status == "exited") {
		return nil
	}

	// The key wakes it rather than reach a process not there; while it wakes,
	// keys are dropped: typed ahead of the agent, they would garble the
	// command that resumes it.
	if s != nil && (s.Status == "asleep" || m.waking[id]) {
		m.did = everything

		return m.wake(id)
	}

	t.scroll, t.sized = 0, termSize{} // the TUI typed in takes the session to its size

	m.inputs <- proto.InputParams{ID: id, Keys: []proto.Key{{Code: key.Code, Mod: int(key.Mod), Text: key.Text}}}

	return t.typeAhead(m, id, key)
}

func (t *term) mouse(m *Model, id string, msg tea.MouseMsg, x, y int) tea.Cmd {
	mo := msg.Mouse()

	if y < 0 {
		return nil
	}

	if _, motion := msg.(tea.MouseMotionMsg); motion && mo.Button == tea.MouseNone {
		was := t.link
		if t.link = t.hoverAt(m, id, x, y); t.link != nil {
			t.link.sx, t.link.sy = mo.X, mo.Y
			t.link.ox, t.link.oy = mo.X-x, mo.Y-y
		}

		if was == nil && t.link == nil {
			m.did = frameChange{}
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
			pm.Kind, m.did = "motion", frameChange{}
		case tea.MouseWheelMsg:
			pm.Kind, m.did = "wheel", frameChange{}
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
				m.did = frameChange{at: m.spot(t)}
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

		m.did = frameChange{}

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
		m.did = frameChange{at: m.spot(t)}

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

		return tea.Batch(m.fetchScreen(), loadSessions())
	}

	m.front(viewAgents)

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

// termPanel is the Terminal: shells of their own under the editor, with a tab
// strip as the main area has. ⌃` opens it.
type termPanel struct {
	term
	id   string
	wide bool // Toggle size to content width: the shell runs wider than the panel
	left int  // the first column shown while it does
}

// wideCols is the width the Terminal's shell gets with Toggle size to content
// width on. ponytail: a fixed width where VS Code measures the longest line;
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

// termFocused reports the keyboard in the panel on its Terminal tab: the
// other one is a list.
func (m *Model) termFocused() bool { return m.focus == onPanel && m.ptab == ptTerm }

// termPanelKey sends a key to the Terminal's shell; ⌥z toggles its size to
// content width instead, as in VS Code.
func (m *Model) termPanelKey(k tea.KeyPressMsg) tea.Cmd {
	if k.String() == "alt+z" {
		return m.toggleTermWide()
	}

	t := &m.tv

	was := t.left
	if t.wide { // keep the cursor in view while typing; the scrollbar has a column
		w, _ := m.termBody()
		t.left = max(min(t.left, t.scr.CursorX), t.scr.CursorX-w+2, 0)
	}

	cmd := t.key(m, t.id, k)
	if t.left != was {
		m.did = everything
	}

	return cmd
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
			{label: "Copy all", run: func(*Model) tea.Cmd { return copyTerminal(id) }},
			{label: "Paste", run: func(m *Model) tea.Cmd { return m.pasteInto(id) }},
		},
		[]item{{label: "Clear", run: func(m *Model) tea.Cmd { return m.clearTerm(id) }}},
		[]item{
			{label: "Rename…", run: func(m *Model) tea.Cmd { return m.renameSession(id) }},
			{label: "Kill terminal…", run: func(m *Model) tea.Cmd { return m.confirmKill(id) }},
		},
		[]item{{label: "Toggle size to content width", hint: "alt+z", run: func(m *Model) tea.Cmd { return m.toggleTermWide() }}})...)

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

// termBody is the size of the shell's screen in the panel, its scrollbar's
// column too, whichever tab the panel shows.
func (m *Model) termBody() (w, h int) {
	in := m.panelInner()

	return in.w, in.h
}

// fetchTerm asks for the Terminal panel's screen, sized to the panel, as
// fetchMain does.
func (m *Model) fetchTerm(after int) tea.Cmd {
	t := &m.tv
	if t.id == "" || !m.termOpen() {
		return nil
	}

	seq, ok := m.takeoff(&t.term, t.id, after)
	if !ok {
		return nil
	}

	_, h := m.termBody()

	p := proto.ScreenParams{ID: t.id, Cols: m.termCols(), Rows: h, Scroll: t.scroll, After: after}
	if t.term.id == t.id {
		p.Pushed = t.scr.Pushed
	}

	p.Cols, p.Rows = t.ownSize(p.ID, p.Cols, p.Rows)

	return m.flight(p, seq)
}

// termPanelLines are the bottom panel: its tabs, then the body of the one in
// front.
func (m *Model) termPanelLines() []string {
	b, at, in := panelBar{lit: m.focus == onPanel, boxed: true, fitted: m.ptab == ptTerm}, m.termBox(), m.panelInner()
	out := b.rows(m, at, m.termTabs(), seg{}, in.x-at.x-1, m.panelBody(in.w, in.h))

	if len(out) > tabsAt {
		out[tabsAt] = m.stripMark(out[tabsAt], stripTerm)
	}

	return out
}

// termScreen is the shell's screen, padded to h rows.
func (m *Model) termScreen(w, h int) []string {
	t := &m.tv

	n := min(len(t.scr.Lines), max(h, 0))
	if t.id != t.term.id {
		n = 0
	}

	return t.rows(m, w, ifElse(t.wide, t.left, 0), n, t.bar(h).cells(m.barState("terminal")))
}

// focusTerminal puts the keyboard in the terminal, opened when it is shut and
// in front of the Problems.
func (m *Model) focusTerminal() tea.Cmd {
	return tea.Batch(m.showPanel(ptTerm), m.startTerm())
}

// cycleTerm shows the next or the previous shell in the terminal.
func (m *Model) cycleTerm(d int) tea.Cmd {
	ts := m.termSessions()
	if len(ts) == 0 {
		return nil
	}

	i := slices.IndexFunc(ts, func(s proto.Session) bool { return s.ID == m.tv.id })
	m.tv.id, m.tv.scroll = ts[((i+d)%len(ts)+len(ts))%len(ts)].ID, 0

	return tea.Batch(m.showPanel(ptTerm), m.fetchScreen())
}

func (m *Model) newTerm() tea.Cmd {
	return m.spawn(m.ws, termAgent, nil, nil) // the daemon picks the shell
}

// openNewTerm is New terminal: one more shell, in front with the keyboard.
func (m *Model) openNewTerm() tea.Cmd { return tea.Batch(m.showPanel(ptTerm), m.newTerm()) }

// toggleTerminal is ⌃`: it opens the terminal and focuses it, and closes it
// when it is already open, wherever the focus is; one open without room to show
// comes up.
func (m *Model) toggleTerminal() tea.Cmd {
	if m.termRows() > 0 {
		return m.closeTerminal()
	}

	return tea.Batch(m.showPanel(m.ptab), m.startTerm())
}

// closeTerminal shuts the bottom panel, one without room to show too.
func (m *Model) closeTerminal() tea.Cmd {
	m.termMax = false
	cmd := m.setTermOpen(false)
	m.fixFocus()

	return tea.Batch(cmd, m.fetchScreen())
}

// maximizeTerminal is ⌃⇧↑: the bottom panel takes the whole editor area, and
// ⌃⇧↓ (or ⌃⇧↑ again) gives it back.
func (m *Model) maximizeTerminal(on bool) tea.Cmd {
	if !m.termOpen() {
		return flash("the terminal is closed", true)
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
