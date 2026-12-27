package ui

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/git"
)

const (
	rowRepo = iota
	rowMsg
	rowCommit // the button under the message
	rowGap
	rowNote // "No changes"
	rowSection
	rowDir
	rowFile
)

// The sections' titles.
const (
	secConflicts = "Conflicts"
	secStaged    = "Staged"
	secChanges   = "Changes"
)

// detached is what git status calls a HEAD on no branch.
const detached = "HEAD (no branch)"

type scmRow struct {
	kind  int
	root  string // repository of the row
	title string // section title
	entry git.Entry
	text  string // section: file count; dir: label
	path  string // dir: repo-relative path
	line  int    // message box: the box's visual line this row draws
	depth int
}

// widget reports the message box, its button, a blank and the note that there is nothing
// to commit.
func (r scmRow) widget() bool { return r.kind >= rowMsg && r.kind <= rowNote }

// still reports rows nothing selects: a widget, and a section with no files.
func (r scmRow) still() bool { return r.widget() || r.kind == rowSection && r.text == "0" }

// scmView is the Changes view: per repository a message box and what is in
// conflict, staged and changed, all as list rows.
type scmView struct {
	repos    []string
	status   map[string]git.Status
	repo     int // active repository: the message box input belongs to it
	input    textarea.Model
	draft    string          // last draft sent to the daemon for the active repo
	closed   map[string]bool // collapsed repos, sections ("root|Changes") and tree dirs
	rows     []scmRow
	trees    map[string]*scmTree // each section's files, by sectionKey
	tree     outline             // rows by the folder they are in
	heads    []int               // where in rows each repository's start
	sections []int               // and where the sections are
	sel      int                 // selected row, -1 = none
	top      int                 // scroll offset
	busy     string
	busyRoot string
	sent     string               // the message the running commit took
	past     []string             // the draft, then the commit messages ↑ walks back through
	drawn    memo[scmKey, string] // the rows drawn in this frame and the last
	barred   kept[[2]string]      // and with their cell of the scrollbar, the list's
	box      drawnMessage
	styled   int         // the lookGen the message box has its styles from
	acts     []rowAction // the buttons on the row under the mouse, as drawn, and that row
	actsRow  scmRow
}

// pastMsg answers an ↑ from the message box's draft: the commit messages to
// walk back through.
type pastMsg struct {
	root, draft string
	msgs        []string
}

type scmMsg struct {
	root, text string
	err        error
	clear      bool
	publish    bool   // a commit was to push but the branch has no upstream: publish it
	worktree   string // a checkout found the branch in this worktree: open it
	menu       *modal // a question it leaves, as deleting a branch not fully merged
}

// modalMsg opens a menu built in a tea.Cmd, such as the "stage with merge
// conflicts?" question that first scans the file for markers.
type modalMsg struct{ menu *modal }

// stageMsg runs a staging command the marker scan cleared.
type stageMsg struct {
	root string
	run  func(*Model) tea.Cmd
}

type refsMsg struct {
	root string
	refs []git.Ref
	err  error
	pick func(m *Model, root string, refs []git.Ref) // opens the picker the refs were loaded for
}

// remotesMsg answers publish: the remotes to pick from.
type remotesMsg struct {
	root    string
	branch  string // the one shown when it was asked for: an agent may switch meanwhile
	remotes []git.Remote
	err     error
}

func (s *scmView) init() {
	s.input = newMessageArea()
	s.styleInput(true)
	s.reset()
}

// maxMsgLines is how tall the message box grows, VS Code's scm.inputMaxLineCount.
const maxMsgLines = 10

// styleInput paints the message box text on the input background.
func (s *scmView) styleInput(dark bool) { s.input.SetStyles(areaStyles(dark)) }

// msgLines is how many rows root's message box takes: the active one grows
// with its text, the others show their draft's first line. With nothing to
// commit and nothing written there is no box.
func (s *scmView) msgLines(root string) int {
	st, active := s.status[root], root == s.root()

	switch {
	case active && (s.input.Focused() || s.input.Value() != ""):
	case st.Op == "" && len(st.Staged)+len(st.Changes)+len(st.Conflicts) == 0:
		return 0
	}

	if active {
		return max(s.input.Height(), 1)
	}

	return 1
}

// fit rebuilds the rows when the message box grew or shrank.
func (s *scmView) fit(m *Model) {
	n := 0

	for _, i := range s.heads {
		for ; i < len(s.rows) && s.rows[i].root == s.root() && (s.rows[i].kind == rowRepo || s.rows[i].widget()); i++ {
			n += b2i(s.rows[i].kind == rowMsg)
		}
	}

	if n != s.msgLines(s.root()) {
		s.build(m)
	}
}

func (s *scmView) reset() {
	s.repos, s.status, s.repo = nil, map[string]git.Status{}, 0
	s.closed, s.top = map[string]bool{}, 0
	s.rows, s.heads, s.sections, s.sel, s.draft = nil, nil, nil, -1, ""
	s.input.Reset()
	s.input.Blur()
}

func (s *scmView) root() string {
	if s.repo < len(s.repos) {
		return s.repos[s.repo]
	}

	return ""
}

// count is how many changed files the open repositories have.
func (s *scmView) count() (n int) {
	for _, repo := range s.repos {
		st := s.status[repo]
		n += len(st.Staged) + len(st.Changes) + len(st.Conflicts)
	}

	return n
}

// headLabel is the branch with a * for any change and, as in VS Code, a !
// while a merge, rebase or cherry-pick is in progress.
func headLabel(st git.Status) string {
	label := st.Branch
	if len(st.Staged)+len(st.Changes)+len(st.Conflicts) > 0 {
		label += "*"
	}

	if st.Op != "" {
		label += "!"
	}

	return label
}

// conflictPaths are the Merge Changes entries' paths, or those under dir;
// uu are the ones that can still hold conflict markers.
func conflictPaths(st git.Status, dir string) (uu, all []string) {
	for _, e := range st.Conflicts {
		if !within(e.Path, dir) {
			continue
		}

		all = append(all, e.Path)
		if e.XY == "UU" || e.XY == "AA" {
			uu = append(uu, e.Path)
		}
	}

	return uu, all
}

// onGit takes the daemon's git status and rebuilds the view.
func (s *scmView) onGit(m *Model, msg gitMsg) {
	prev := s.root()
	same := slices.Equal(msg.repos, s.repos) && maps.EqualFunc(msg.status, s.status, sameStatus)
	s.repos, s.status = msg.repos, msg.status

	s.repo = 0
	for i, r := range s.repos {
		if r == prev {
			s.repo = i
		}
	}

	if s.root() != prev {
		s.loadDraft(m)
	}

	if same {
		s.fit(m)
	} else {
		s.build(m)
	}
}

// sameStatus reports that the rows of a and b are the same.
func sameStatus(a, b git.Status) bool {
	return a.Op == b.Op && slices.Equal(a.Conflicts, b.Conflicts) && slices.Equal(a.Staged, b.Staged) && slices.Equal(a.Changes, b.Changes)
}

// loadDraft fills the message box with the active repository's saved draft.
func (s *scmView) loadDraft(m *Model) {
	s.draft = m.st.Drafts[s.root()]
	if s.draft != "" || s.input.Value() != "" { // most repositories have none: an empty box stays as it is
		s.input.SetValue(s.draft)
	}
}

// saveDraft persists the message box when it changed since the last save.
func (s *scmView) saveDraft(m *Model) tea.Cmd {
	root, v := s.root(), s.input.Value()
	if root == "" || v == s.draft {
		return nil
	}

	s.draft = v

	if m.st.Drafts == nil {
		m.st.Drafts = map[string]string{}
	}

	m.st.Drafts[root] = v

	return do("state.set", map[string]any{"drafts": map[string]string{root: v}})
}

// forgetSent drops the message a commit took from root's box or, with another
// repository shown by then, from its draft. One typed over it while the hooks
// ran is the next commit's and stays.
func (s *scmView) forgetSent(m *Model, root string) tea.Cmd {
	switch {
	case s.sent == "":
	case root == s.root():
		if strings.TrimSpace(s.input.Value()) == s.sent {
			s.input.Reset()
		}

	case strings.TrimSpace(m.st.Drafts[root]) == s.sent:
		delete(m.st.Drafts, root)

		return do("state.set", map[string]any{"drafts": map[string]string{root: ""}})
	}

	return nil
}

// setRepo makes root the active repository.
func (s *scmView) setRepo(m *Model, root string) tea.Cmd {
	if root == "" || root == s.root() {
		return nil
	}

	cmd := s.saveDraft(m)
	for i, r := range s.repos {
		if r == root {
			s.repo = i
		}
	}

	s.loadDraft(m)
	s.build(m)

	return cmd
}

func sectionKey(root, title string) string { return root + "|" + title }

func (s *scmView) build(m *Model) {
	q := m.query(viewGit)
	multi := len(s.repos) > 1

	sel, prev := s.sel, scmRow{kind: -1}
	if sel >= 0 && sel < len(s.rows) {
		prev = s.rows[sel]
	}

	below := s.filesBelow(sel)

	was := s.trees
	s.trees = make(map[string]*scmTree, len(was))
	s.rows = s.rows[:0]

	for _, root := range s.repos {
		st := s.status[root]
		if multi {
			if n := len(s.rows); n > 0 { // the last one's, so it scrolls away with it
				s.rows = append(s.rows, scmRow{kind: rowGap, root: s.rows[n-1].root})
			}

			s.rows = append(s.rows, scmRow{kind: rowRepo, root: root})
			if s.closed[root] {
				continue
			}
		}

		box := s.msgLines(root)
		for i := range box {
			s.rows = append(s.rows, scmRow{kind: rowMsg, root: root, line: i})
		}

		if box == 0 {
			s.rows = append(s.rows, scmRow{kind: rowNote, root: root})
		}

		s.rows = append(s.rows, scmRow{kind: rowCommit, root: root})

		// Staged and Changes both stand while there is any change, so that none
		// staged reads as that; under a filter only the sections it finds files in.
		dirty := len(st.Conflicts)+len(st.Staged)+len(st.Changes) > 0
		section := func(title string, entries []git.Entry) {
			key := sectionKey(root, title)
			t := was[key].at(entries, q)
			s.trees[key] = t

			if len(t.entries) == 0 && (q != "" || !dirty || title == secConflicts) {
				return
			}

			s.rows = append(s.rows, scmRow{kind: rowGap, root: root}, scmRow{kind: rowSection, root: root, title: title, text: strconv.Itoa(len(t.entries))})
			if !s.closed[key] {
				s.rows = t.appendRows(s.rows, root, title, s.closed)
			}
		}
		section(secConflicts, st.Conflicts)
		section(secStaged, st.Staged)
		section(secChanges, st.Changes)
	}

	s.index()

	if prev.kind >= 0 {
		s.sel = s.follow(prev, sel, below)
	}

	if s.sel >= len(s.rows) || (s.sel >= 0 && s.rows[s.sel].still()) {
		s.sel = -1
	}
}

// scmTree is a section's files by folder: the entries of all that filter q
// leaves. Folding builds the rows again, not this.
type scmTree struct {
	all, entries []git.Entry
	q            string
	tree         *ptree
	wider        *scmTree // a shorter query's, for the letter taken back
}

// at is the tree of all under q: t, one it was narrowed from, or a new one.
func (t *scmTree) at(all []git.Entry, q string) *scmTree {
	for t != nil && (!sameSlice(t.all, all) || !strings.HasPrefix(q, t.q)) {
		t = t.wider
	}

	if t != nil && t.q == q {
		return t
	}

	entries := found(q, all)

	return &scmTree{all: all, entries: entries, q: q, wider: t, tree: buildTree(len(entries), func(i int) string { return entries[i].Path })}
}

// index notes where in rows the parents of each row are.
func (s *scmView) index() {
	s.tree = outlineOf(s.tree, len(s.rows), s.depth)
	s.heads, s.sections = s.heads[:0], s.sections[:0]

	for i := range s.rows {
		if i == 0 || s.rows[i].root != s.rows[i-1].root {
			s.heads = append(s.heads, i)
		}

		if s.rows[i].kind == rowSection {
			s.sections = append(s.sections, i)
		}
	}
}

// depth is how deep row i is in its section's tree.
func (s *scmView) depth(i int) int { return s.rows[i].depth }

// lastUpTo is the last of at, which ascend, that is not past i, -1 for none.
func lastUpTo(at []int, i int) int {
	n, _ := slices.BinarySearch(at, i+1)
	if n == 0 {
		return -1
	}

	return at[n-1]
}

// abs is n without its sign.
func abs(n int) int { return max(n, -n) }

// filesBelow are the files shown under row i in its section, but for those of
// a folder there: what stays below it when a stage takes the row away.
func (s *scmView) filesBelow(i int) (n int) {
	if i < 0 || i >= len(s.rows) {
		return 0
	}

	at := &s.rows[i]
	for j := i + 1; j < len(s.rows); j++ {
		r := &s.rows[j]
		if r.root != at.root || r.title != at.title {
			break
		}

		n += b2i(r.kind == rowFile && (at.kind != rowDir || !within(r.entry.Path, at.path)))
	}

	return n
}

// follow is where the selection goes once the rows changed under it, row
// prev at index was before with below files under it: onto the same row, else
// the next file of its section, as VS Code's, or its last. With none left
// there it goes to the file nearest was, but not from Changes: that is a
// staged file, which a second ⏎ would unstage.
func (s *scmView) follow(prev scmRow, was, below int) int {
	near := -1

	for i := range s.rows {
		r := &s.rows[i]
		if r.kind == prev.kind && r.entry.Path == prev.entry.Path && r.path == prev.path && r.root == prev.root && r.title == prev.title && !r.still() {
			return i
		}

		if r.kind == rowFile && (near < 0 || abs(i-was) < abs(near-was)) {
			near = i
		}
	}

	next := -1

	for i := len(s.rows) - 1; i >= 0 && (next < 0 || below > 0); i-- {
		if r := &s.rows[i]; r.kind == rowFile && r.root == prev.root && r.title == prev.title {
			next = i
			below--
		}
	}

	if next >= 0 || prev.kind == rowFile && prev.title == secChanges {
		return next
	}

	return near
}

// untrackedPaths are the untracked files of st, or those under dir, without
// the repositories among them.
func untrackedPaths(st git.Status, dir string) []string {
	var out []string

	for _, e := range st.Changes {
		if e.Letter == 'U' && !git.Nested(e.Path) && within(e.Path, dir) {
			out = append(out, e.Path)
		}
	}

	return out
}

// within reports p as dir or a path under it; "" is the whole repository.
func within(p, dir string) bool {
	return dir == "" || p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

// rowAction is something in a row a click acts on.
type rowAction struct {
	g    glyph
	text string // a label after the glyph, for a button that needs saying
	tip  string // its name and key, for a button that does not say them
	x, w int
	run  func(m *Model) tea.Cmd
}

// label is the button as drawn: its glyph, then its text, in a space either side.
func (a rowAction) label() string {
	if a.text == "" {
		return " " + a.g.s() + " "
	}

	return " " + a.g.s() + " " + a.text + " "
}

// hit is the action under column x, if any.
func hit(acts []rowAction, x int) (rowAction, bool) {
	for _, a := range acts {
		if x >= a.x && x < a.x+a.w {
			return a, true
		}
	}

	return rowAction{}, false
}

// found are the entries the filter q leaves, all of them for none.
func found(q string, entries []git.Entry) []git.Entry {
	if q == "" {
		return entries
	}

	return slices.DeleteFunc(slices.Clone(entries), func(e git.Entry) bool { return fuzzy(q, e.Path) < 0 })
}

// inView is repository root's status as the filter leaves it, and whether
// there is a filter: an action on a group or a folder takes what it shows.
func (s *scmView) inView(m *Model, root string) (st git.Status, filtered bool) {
	st, q := s.status[root], m.query(viewGit)
	st.Conflicts, st.Staged, st.Changes = found(q, st.Conflicts), found(q, st.Staged), found(q, st.Changes)

	return st, q != ""
}

// entriesIn are the entries at dir or in it, "" for all of them.
func entriesIn(entries []git.Entry, dir string) []git.Entry {
	return slices.DeleteFunc(slices.Clone(entries), func(e git.Entry) bool { return !within(e.Path, dir) })
}

// stageAll is Stage All: like VS Code's it leaves Merge Changes alone.
func (s *scmView) stageAll(m *Model, root string) tea.Cmd {
	st, filtered := s.inView(m, root)
	if len(st.Conflicts) == 0 && !filtered {
		return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.StageAll(root)} })
	}

	return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.Stage(root, st.Changes...)} })
}

// stageConflict marks one Merge Changes entry resolved (git add), asking
// first as VS Code does: a file that still holds conflict markers, or a
// deletion conflict, where the answer is keep the file or delete it.
func (s *scmView) stageConflict(m *Model, root string, e git.Entry) tea.Cmd {
	stage := func(_ *Model) tea.Cmd {
		return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.Stage(root, e)} })
	}
	cancel := cancelItem()

	switch e.XY {
	case "UD", "DU":
		who, keep := "them and modified by us", "Keep Our Version"
		if e.XY == "DU" {
			who, keep = "us and modified by them", "Keep Their Version"
		}

		m.modal = newDialog(`File "`+e.Path+`" was deleted by `+who+`. What would you like to do?`,
			item{label: keep, run: stage},
			item{label: "Delete File", run: func(_ *Model) tea.Cmd {
				return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.Remove(root, e)} })
			}}, cancel)

		return nil

	case "UU", "AA":
		return func() tea.Msg {
			if !git.HasConflictMarkers(root, e.Path) {
				return stageMsg{root: root, run: stage}
			}

			return modalMsg{newDialog("Stage "+path.Base(e.Path)+" with merge conflicts?", item{label: "Stage", run: stage}, cancel)}
		}
	}

	return stage(m)
}

// stageConflicts is Stage All Merge Changes, or the Merge Changes folder
// dir: one question when any file still holds conflict markers. Deletion
// conflicts keep whatever the working tree has.
func (s *scmView) stageConflicts(m *Model, root, dir string) tea.Cmd {
	st, _ := s.inView(m, root)

	uu, all := conflictPaths(st, dir)
	if len(all) == 0 {
		return flash("no merge conflicts", false)
	}

	stage := func(_ *Model) tea.Cmd {
		return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.StageFiles(root, all)} })
	}

	return func() tea.Msg {
		var unresolved []string

		for _, p := range uu {
			if git.HasConflictMarkers(root, p) {
				unresolved = append(unresolved, p)
			}
		}

		if len(unresolved) == 0 {
			return stageMsg{root: root, run: stage}
		}

		title := "Stage " + path.Base(unresolved[0]) + " with merge conflicts?"
		if len(unresolved) > 1 {
			title = fmt.Sprintf("Stage %d files with merge conflicts?", len(unresolved))
		}

		return modalMsg{newDialog(title, item{label: "Stage", run: stage},
			cancelItem())}
	}
}

func (s *scmView) stageUntracked(root string) func(*Model) tea.Cmd {
	return func(m *Model) tea.Cmd {
		st, _ := s.inView(m, root)

		paths := untrackedPaths(st, "")
		if len(paths) == 0 {
			return flash("no untracked files", false)
		}

		return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.StageFiles(root, paths)} })
	}
}

// appendRows appends the files grouped by directory like VS Code's tree view,
// single-child directory chains ("src/pkg") compacted into one row.
func (t *scmTree) appendRows(rows []scmRow, root, section string, closed map[string]bool) []scmRow {
	key := []byte(sectionKey(root, section) + "/")
	head := len(key)

	var walk func(up *ptree, depth int)

	walk = func(up *ptree, depth int) {
		for _, d := range up.dirs {
			d = d.compact()
			rows = append(rows, scmRow{kind: rowDir, root: root, title: section, text: up.name(d.path), path: d.path, depth: depth})

			if key = append(key[:head], d.path...); !closed[string(key)] {
				walk(d, depth+1)
			}
		}

		for _, i := range up.files {
			rows = append(rows, scmRow{kind: rowFile, root: root, title: section, entry: t.entries[i], depth: depth})
		}
	}
	walk(t.tree, 0)

	return rows
}

func (s *scmView) paneH(m *Model) int { return m.bodyH(viewGit) }

// nearest is the closest selectable row from t, looking in direction dir first.
func (s *scmView) nearest(t, dir int) int {
	for _, d := range []int{dir, -dir} {
		for j := t; j >= 0 && j < len(s.rows); j += d {
			if !s.rows[j].still() {
				return j
			}
		}
	}

	return -1
}

func (s *scmView) move(m *Model, d int) tea.Cmd {
	if len(s.rows) == 0 || d == 0 {
		return nil
	}

	dir := 1
	if d < 0 {
		dir = -1
	}

	t := s.nearest(max(0, min(len(s.rows)-1, s.sel+d)), dir)
	if t < 0 {
		return nil
	}

	s.sel = t
	s.snap(m, t)

	return s.setRepo(m, s.rows[t].root)
}

// snap scrolls so the row is visible.
func (s *scmView) snap(m *Model, i int) {
	h := s.paneH(m)
	if slices.Contains(s.pinned(s.top, h), i) {
		return // on the sticky rows already
	}

	l := list{sel: i, top: s.top}
	l.snap(h)
	l.clamp(len(s.rows), h)

	for l.top > 0 && s.under(i, l.top, h) {
		l.top-- // not under the sticky rows either
	}

	s.top = l.top
}

// pinned are the rows drawn over the top of the changes pane once it is
// scrolled down: the head of the repository the first shown row is in (its
// message box and the blank under it), the header of its section and the
// folder it is in, as VS Code's sticky scroll pins a tree's parents. The rows
// beneath scroll on unseen, so scrolling by one hides exactly one row.
// ponytail: several repositories hand over with a jump when the next one's own
// rows reach the top.
func (s *scmView) pinned(top, h int) []int {
	var p []int
	for top+len(p) < len(s.rows) {
		next := s.ancestors(top + len(p))
		if len(next) < len(p) || slices.Equal(next, p) {
			break
		}

		p = next
	}

	if 2*len(p) > h { // a short pane scrolls as a plain list
		return nil
	}

	return p
}

// ancestors are the rows above row c that belong over it: its repository's
// head rows and, for a change, its section header and its folder.
func (s *scmView) ancestors(c int) []int {
	r := &s.rows[c]

	out := make([]int, 0, 16)
	for i := lastUpTo(s.heads, c); i < c && (s.rows[i].kind == rowRepo || s.rows[i].widget()); i++ {
		out = append(out, i)
	}

	if r.kind != rowFile && r.kind != rowDir {
		return out
	}

	out = append(out, lastUpTo(s.sections, c))
	if dir := int(s.tree[c]); dir >= 0 {
		out = append(out, dir)
	}

	return out
}

// spans reports the rows drawn edge to edge, the message box and the blanks
// around it, which the scrollbar never runs beside.
func (s *scmView) spans(i int) bool { return s.rows[i].widget() }

// under reports row i hidden beneath the sticky rows of a pane scrolled down.
func (s *scmView) under(i, top, h int) bool {
	p := s.pinned(top, h)
	return i >= top && i < top+len(p) && !slices.Contains(p, i)
}

func (s *scmView) onMsg(m *Model, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case pastMsg:
		if msg.root == s.root() && msg.draft == s.input.Value() {
			s.past = []string{msg.draft}

			for _, p := range msg.msgs {
				if !slices.Contains(s.past, p) { // a repeat would bounce ↑ back to its first
					s.past = append(s.past, p)
				}
			}

			s.step(m, 0, 1)
		}

	case modalMsg:
		if m.modal == nil { // one opened meanwhile, and what is typed in it, stays
			m.modal = msg.menu
		}

	case stageMsg:
		return msg.run(m)
	case scmMsg:
		s.busy, s.busyRoot = "", ""

		var switched tea.Cmd
		if msg.worktree != "" && m.workspace(msg.worktree) != nil {
			switched = m.switchWorkspace(msg.worktree)
			msg.text = "opened the worktree of " + filepath.Base(msg.worktree)
		}

		var forgot tea.Cmd
		if msg.clear {
			forgot = s.forgetSent(m, msg.root)
		}

		s.fit(m)

		switch {
		case msg.err != nil:
			m.gitFailed(msg.err, ifElse(msg.clear, "The commit was made.", ""))
		case msg.text != "":
			m.flash(msg.text, false)
		}

		if msg.menu != nil {
			m.modal = msg.menu
		}

		var publish tea.Cmd
		if msg.publish && msg.root == s.root() {
			publish = s.publish(m)
		}

		return tea.Batch(switched, publish, forgot, m.refreshGit(), s.saveDraft(m), m.pv.reloadIfLive(m))
	}

	return nil
}

func (s *scmView) lines(m *Model, w, h int) []string {
	if len(s.repos) == 0 {
		return []string{row(w, 0, []seg{sg(" No git repository in this workspace", dim)})}
	}

	s.acts = nil
	hover, n := m.hoverRow(viewGit), len(s.rows)
	l := list{sel: s.sel, top: s.top, bar: m.barState("list:git:"), barred: s.barred}
	l.clamp(n, h)
	s.top = l.top
	s.drawn.frame()

	pin := s.pinned(l.top, h)
	bar := n > h && w > 1
	ag := s.tree.guide(s.sel, s.top, h, s.depth)
	sel := ifElse(s.input.Focused(), -1, s.sel)
	focused := m.focused(viewGit)

	out := l.renderBar(w, h, n, s.skip(h), func(i, rw int) string { // the scrollbar runs beside the changes only
		r := i
		if y := i - l.top; y < len(pin) {
			r = pin[y]
		}

		k := scmKey{selected: r == sel, focus: r == sel && focused, hover: i-l.top == hover, lit: ag.level(r), w: rw, gen: lookGen}
		if bar && rw == w && !s.spans(r) { // the section header keeps its count over the files' letters
			k.w, k.tail = w-1, true
		}

		return s.renderRow(m, r, k)
	})
	s.barred = l.barred

	return out
}

// skip is how many pinned rows the scrollbar leaves above it: all but a
// folder, whose coming and going would move it.
func (s *scmView) skip(h int) int {
	p := s.pinned(max(s.top, 1), h)
	if n := len(p); n > 0 && s.rows[p[n-1]].kind == rowDir {
		return n - 1
	}

	return len(p)
}

// bar is the scrollbar beside row y of the view, below its pinned rows.
func (s *scmView) bar(m *Model, y int) (listBar, bool) {
	if len(s.repos) == 0 {
		return listBar{}, false
	}

	b := listBar{id: "list:git:", row: y - s.skip(s.paneH(m)), geo: func() vbar {
		h := s.paneH(m)
		k := s.skip(h)

		return vbar{len(s.rows) - k, h - k, s.top}
	}, to: func(top int) tea.Cmd { s.top = top; return nil }}
	g := b.geo()

	return b, g.on() && b.row >= 0 && b.row < g.h
}

// scmKey is what a row of Changes is drawn from: a row drawn from the same is
// the one drawn last. Over 128 bytes a map would allocate for each.
type scmKey struct {
	kind                   uint8
	letter                 byte // a file's status
	on                     bool // unfolded; a button with something to do
	bright                 bool // the active repository, a section with files, a button with a menu
	selected, focus, hover bool
	tail                   bool   // a blank after the row's w cells
	name, text             string // a folder's, a file's or a repository's path; what the row says beside it
	xy                     string
	pn                     string // its problems' count and color
	pc                     ink
	depth, lit             int // lit is the active guide's level on the row, -1 off its run
	w, gen                 int
}

// renderRow draws row i, k saying where and how it stands.
func (s *scmView) renderRow(m *Model, i int, k scmKey) string {
	r := &s.rows[i]
	k.kind, k.depth = uint8(r.kind), r.depth

	var acts []seg // the buttons under the mouse

	switch r.kind {
	case rowMsg:
		return s.messageRow(m, r.root, r.line, k)
	case rowCommit:
		b := s.commitButton(r.root)
		if k.hover {
			return s.commitRow(m, b, r.root, k.w, true)
		}

		k.text, k.on, k.bright = b.label, !b.muted && r.root == s.root(), b.menu

		return s.drawn.get(k, func() string { return s.commitRow(m, b, r.root, k.w, false) })

	case rowGap:
		k.bright = i > 0 && s.rows[i-1].kind == rowCommit
		k.selected, k.focus, k.hover = false, false, false

	case rowNote:
		k.selected, k.focus, k.hover = false, false, false
	case rowRepo:
		st := s.status[r.root]
		k.name, k.on, k.bright = r.root, !s.closed[r.root], r.root == s.root()
		k.text = headLabel(st) + moves(st)

	case rowSection:
		k.name, k.text, k.on, k.bright = r.title, r.text, !s.closed[sectionKey(r.root, r.title)], !r.still()
		if k.hover && k.bright {
			acts = s.actSegs(m, *r, k.w)
		}

	case rowDir:
		k.name, k.text = r.path, r.text
		k.on = !s.isClosed(r)

		if k.hover {
			acts = s.actSegs(m, *r, k.w)
		}

	case rowFile:
		k.name, k.letter, k.xy = r.entry.Path, r.entry.Letter, r.entry.XY
		if len(m.probDeco) > 0 {
			k.pc, k.pn = m.probDecoFor(filepath.Join(r.root, r.entry.Path))
		}

		if k.hover {
			acts = s.actSegs(m, *r, k.w)
		}
	}

	if acts != nil {
		return m.drawScmRow(k, acts)
	}

	return s.drawn.get(k, func() string { return m.drawScmRow(k, nil) })
}

// isClosed reports folder row r folded.
func (s *scmView) isClosed(r *scmRow) bool {
	var buf [256]byte // long enough for most keys: this is asked of every row on each frame

	key := append(append(append(append(append(buf[:0], r.root...), '|'), r.title...), '/'), r.path...)

	return s.closed[string(key)]
}

// drawScmRow draws a row of Changes from k, acts in place of what stands at
// its end.
func (m *Model) drawScmRow(k scmKey, acts []seg) string {
	bg, base := m.rowColors(viewGit, k.selected, k.hover)
	end := func(segs ...seg) []seg {
		if acts != nil {
			return acts
		}

		return segs
	}
	lead := appendGuides(append(make([]seg, 0, 8), sg(" ", plain)), k.depth, k.lit)

	var out string

	switch k.kind {
	case rowGap:
		out = blank(k.w)
		if k.bright { // a line under the message, as one closes the tabs
			out = fg(pal.panelBorder).Render(strings.Repeat(frameLine, k.w))
		}

	case rowNote:
		out = row(k.w, 0, []seg{sg(" No changes", dim)})
	case rowRepo:
		name := base.Bold(true)
		if !k.bright {
			name = name.Foreground(pal.descFg)
		}

		out = row(k.w, bg, []seg{foldSeg(k.on, k.hover), sg(filepath.Base(k.name), name)}, sg(" "+icBranch.s()+" "+k.text+" ", dim))

	case rowSection:
		if !k.bright {
			out = row(k.w, 0, []seg{sg(" "+k.name, dim)}, sg("0 ", dim))
			break
		}

		out = row(k.w, bg, []seg{foldSeg(k.on, k.hover), sg(k.name, base.Bold(true))}, end(sg(k.text+" ", dim))...)

	case rowDir:
		out = row(k.w, bg, append(lead, sg(chevron(k.on), dim), iconSeg(path.Base(k.name), true, k.on), sg(k.text, base)), end()...)

	case rowFile:
		name, c := path.Base(k.name), statusColor(k.letter)
		nameSt := base // only the letter carries the status colour, as in VS Code

		switch k.xy {
		case "", "UU", "AA", "AU", "UA":
			if k.letter == 'D' {
				nameSt = nameSt.Strikethrough(true)
			}

		default: // deleted on one side or both
			nameSt = nameSt.Strikethrough(true)
		}

		var right []seg

		if k.pc != 0 && k.pn != "" { // its problems, as Files shows them
			nameSt = nameSt.Foreground(k.pc)
			right = append(right, sg(" "+k.pn, base.Foreground(k.pc)))
		}

		right = append(right, sg(" "+string(k.letter)+" ", base.Foreground(c)))
		out = row(k.w, bg, append(lead, sg("  ", plain), iconSeg(name, false, false), sg(name, nameSt)), end(right...)...) // a chevron's cells, blank
	}

	if k.tail {
		out += " "
	}

	return out
}

// Changes' buttons, in the text font's own signs so that they match.
var (
	icOpen    = glyph{"", "↗", "↗"}
	icRevert  = glyph{"", "✕", "✕"}
	icStage   = glyph{"", "+", "+"}
	icUnstage = glyph{"", "−", "−"}
)

// actSegs are the buttons of row r, w cells wide and under the mouse, the one
// under the pointer raised; nil without any.
func (s *scmView) actSegs(m *Model, r scmRow, w int) []seg {
	s.acts, s.actsRow = s.buttons(r, w), r
	if len(s.acts) == 0 {
		return nil
	}

	over, ok := hit(s.acts, m.mouseX-m.viewRect(viewGit).x)
	out := make([]seg, len(s.acts))

	for i, a := range s.acts {
		out[i] = sg(a.label(), plain)
		if ok && a.x == over.x {
			out[i], m.tip = sgOwn(a.label(), keycapHot()), a.tip
		}
	}

	return out
}

// buttons are what a click does with a file, a folder or a section, at the
// end of a row w cells wide: each what its key or its menu does.
func (s *scmView) buttons(r scmRow, w int) []rowAction {
	var out []rowAction

	add := func(g glyph, tip string, run func(*Model) tea.Cmd) {
		out = append(out, rowAction{g: g, tip: tip, run: run})
	}

	if r.kind == rowFile && r.entry.Letter != 'D' && r.entry.XY != "DD" {
		add(icOpen, "Open File  O", func(m *Model) tea.Cmd { return s.openFile(m, r) })
	}

	if r.title == secChanges {
		add(icRevert, ifElse(r.kind == rowSection, "Discard All Changes…", ifElse(r.entry.Letter == 'U', "Delete File…", "Discard Changes…"))+"  d",
			func(m *Model) tea.Cmd { return s.discard(m, r) })
	}

	stage := func(m *Model) tea.Cmd { return s.stageRow(m, r) }
	all, staged := r.kind == rowSection, r.title == secStaged

	switch {
	case all && staged:
		add(icUnstage, "Unstage All  u", stage)
	case all && r.title == secChanges:
		add(icStage, "Stage All  a", stage)
	case all:
		add(icStage, "Stage All Conflicts", stage)
	case staged:
		add(icUnstage, "Unstage"+ifElse(r.kind == rowFile, "  ⏎", " Folder"), stage)
	default:
		add(icStage, "Stage"+ifElse(r.kind == rowFile, "  ⏎", " Folder"), stage)
	}

	for i := range out {
		out[i].w = strWidth(out[i].label())
		out[i].x = w - (len(out)-i)*out[i].w
	}

	return out
}

// stageRow stages what row r holds, or unstages it under Staged: a file, a
// folder or the whole section, of which a filter leaves what it shows.
func (s *scmView) stageRow(m *Model, r scmRow) tea.Cmd {
	entries := []git.Entry{{Path: r.path}}

	st, filtered := s.inView(m, r.root)
	if filtered {
		entries = entriesIn(ifElse(r.title == secStaged, st.Staged, st.Changes), r.path)
	}

	switch {
	case r.kind == rowFile:
		return s.activate(m, &r, false)
	case r.title == secConflicts:
		return s.stageConflicts(m, r.root, r.path)
	case r.title == secStaged && r.kind == rowSection && !filtered:
		return s.run(r.root, "unstaging", func(root string) scmMsg { return scmMsg{err: git.UnstageAll(root)} })
	case r.title == secStaged:
		return s.run(r.root, "unstaging", func(root string) scmMsg { return scmMsg{err: git.Unstage(root, entries...)} })
	case r.kind == rowSection:
		return s.stageAll(m, r.root)
	}

	return s.run(r.root, "staging", func(root string) scmMsg { return scmMsg{err: git.Stage(root, entries...)} })
}

// openFile goes into file row r's file.
func (s *scmView) openFile(m *Model, r scmRow) tea.Cmd {
	return m.enterPreview(m.openFile(filepath.Join(r.root, r.entry.Path), false))
}

// commitPlaceholder is the empty message box's hint: during a merge or
// cherry-pick the message git prepared, which ⏎ commits; otherwise what ⏎
// does.
func commitPlaceholder(st git.Status, width int) string {
	text := "Message, nothing staged"
	prepared, _, _ := strings.Cut(st.MergeMsg, "\n")

	switch {
	case prepared != "":
		text = prepared
	case st.Op != "":
		text = ifElse(st.Op == "rebase", "", "Message, ") + "⏎ continues the " + st.Op // a rebase keeps each commit's own
	case len(st.Staged) > 0:
		text = "Message, ⏎ commits " + strconv.Itoa(len(st.Staged)) + " staged"
	}

	return truncate(text, width, "…")
}

// moves are what sync would pull and push, a blank before each; "" for
// nothing.
func moves(st git.Status) string {
	var out string
	if st.Upstream != "" && st.Behind > 0 {
		out += " " + strconv.Itoa(st.Behind) + "↓"
	}

	if st.Upstream != "" && st.Ahead > 0 {
		out += " " + strconv.Itoa(st.Ahead) + "↑"
	}

	return out
}

// msgText is the column the message box's text starts at.
const msgText = 2

// messageRow is line of a repository's message box, a field on the input's
// background one column in from the panel's sides.
func (s *scmView) messageRow(m *Model, root string, line int, k scmKey) string {
	field := k.w - 2*msgText
	if field < 1 {
		return blank(k.w)
	}

	hint := commitPlaceholder(s.status[root], field)

	if root == s.root() {
		rows := s.messageRows(hint, k.w)
		if line < len(rows) {
			return rows[line]
		}

		return inBox("", field)
	}

	k = scmKey{kind: rowMsg, name: m.st.Drafts[root], text: hint, w: k.w, gen: k.gen}

	return s.drawn.get(k, func() string {
		box := plain.Background(pal.inputBg)
		if k.name == "" {
			return inBox(dim.Background(pal.inputBg).Render(hint), field)
		}

		first, _, more := strings.Cut(k.name, "\n")

		return inBox(box.Render(truncate(first+ifElse(more, " …", ""), field, "…")), field)
	})
}

// inBox puts text on the message box's background, field cells wide.
func inBox(text string, field int) string {
	return " " + underBg(" "+text+blank(field-strWidth(text))+" ", pal.inputBg) + " "
}

// drawnMessage is the active message box as drawn last, a row a line.
type drawnMessage struct {
	key  messageKey
	rows []string
}

// messageKey is all that the message box is drawn from.
type messageKey struct {
	value, hint           string
	line, col, top        int // the caret, and the first line in view
	width, height, w, gen int
	focused, selected     bool
	from, to              textarea.Position
}

func (s *scmView) messageKey(hint string, w int) messageKey {
	in := &s.input
	k := messageKey{
		value: in.Value(), hint: hint, line: in.Line(), col: in.Column(), top: in.ScrollYOffset(),
		width: in.Width(), height: in.Height(), w: w, gen: lookGen, focused: in.Focused(),
	}
	k.from, k.to, k.selected = in.Selection()

	return k
}

// messageRows are the active message box's rows, hint in it while it is empty.
func (s *scmView) messageRows(hint string, w int) []string {
	k := s.messageKey(hint, w)
	if s.box.rows != nil && s.box.key == k {
		return s.box.rows
	}

	if s.styled != lookGen {
		s.styled = lookGen
		s.styleInput(lookDark)
	}

	field := w - 2*msgText

	if k.value == "" { // the hint alone, which bubbles wraps and styles cell by cell
		s.input.SetWidth(field)
		k = s.messageKey(hint, w)
		s.box = drawnMessage{k, []string{inBox(ifElse(k.focused, caretMark, "")+dim.Background(pal.inputBg).Render(hint), field)}}

		return s.box.rows
	}

	var view string

	for range 3 { // a text of more lines than fit, set whole, scrolls to its caret only once View has laid it out
		s.input.SetWidth(field)

		at := s.messageKey(hint, w)
		if view != "" && at == k {
			break
		}

		k = at
		if view = s.input.View(); k.height < maxMsgLines {
			break
		}
	}

	s.box = drawnMessage{k, strings.Split(view, "\n")}

	for i, l := range s.box.rows {
		s.box.rows[i] = inBox(truncate(realCaret(l), field, ""), field)
	}

	return s.box.rows
}

// commitItems are the ways to commit.
func (s *scmView) commitItems() []item {
	return []item{
		{label: "Commit", hint: "C", run: s.commit},
		{label: "Commit (Amend)", run: func(*Model) tea.Cmd { return s.commitWith(true, false) }},
		{label: "Commit & Push", run: func(*Model) tea.Cmd { return s.commitWith(false, true) }},
	}
}

// commitMenuW are the cells at the end of the commit button that open its
// menu.
const commitMenuW = 3

// commitButton is the button under a repository's message box.
type commitButton struct {
	label, tip string
	menu       bool // ∨ at its end offers the other ways to commit
	muted      bool // nothing staged, or git still at work
	run        func(m *Model) tea.Cmd
}

// commitButton is what is next for repository root, as VS Code's: commit, or
// continue what is in progress; with nothing to commit publish a branch that
// has no upstream, or sync one apart from its own.
func (s *scmView) commitButton(root string) commitButton {
	st := s.status[root]
	busy := s.busy != "" && s.busyRoot == root

	switch {
	case st.Op != "":
		return commitButton{"✓ Continue", "Continue the " + st.Op + "  C", false, busy || len(st.Conflicts) > 0, s.commit}
	case len(st.Staged)+len(st.Changes)+len(st.Conflicts) > 0:
	case st.Branch != "" && st.Branch != detached && st.Upstream == "":
		return commitButton{"Publish Branch", "Publish Branch  S", false, busy, s.sync}
	case moves(st) != "":
		return commitButton{"Sync Changes" + moves(st), "Pull, then push  S", false, busy, s.sync}
	}

	return commitButton{"✓ Commit", "Commit  C", true, busy || len(st.Staged) == 0, s.commit}
}

// commitRow draws root's button, as wide as the message box over it and like
// it one row; muted with nothing to do, or in a repository not the active one.
func (s *scmView) commitRow(m *Model, b commitButton, root string, w int, hovered bool) string {
	n := w - 2
	if n < 1 {
		return blank(w)
	}

	muted := b.muted || root != s.root()
	st := plain.Background(pal.buttonBg).Foreground(pal.buttonFg)
	hot := st.Background(pal.buttonHoverBg)

	if muted {
		st = plain.Background(pal.mutedButtonBg).Foreground(pal.mutedButtonFg)
		hot = keycapHot()
	}

	x := m.mouseX - m.viewRect(viewGit).x
	onMenu := b.menu && x >= w-commitMenuW-1
	face, more := st, st

	switch {
	case !hovered:
	case onMenu:
		more, m.tip = hot, "More Ways to Commit"
	default:
		face, m.tip = hot, b.tip
	}

	if !b.menu {
		return " " + face.Render(center(truncate(b.label, n, "…"), n)) + " "
	}

	n = max(n-commitMenuW, 0)

	return truncate(" "+face.Render(center(truncate(b.label, n, "…"), n))+more.Render(" "+icTwistyD.s()+" ")+" ", w, "")
}

// collapseAll folds every directory.
func (s *scmView) collapseAll(m *Model) tea.Cmd {
	for _, r := range s.rows {
		if r.kind == rowDir {
			s.closed[sectionKey(r.root, r.title)+"/"+r.path] = true
		}
	}

	s.build(m)

	return nil
}

func (s *scmView) run(root, label string, fn func(root string) scmMsg) tea.Cmd {
	if root == "" || s.busy != "" {
		return nil
	}

	s.busy, s.busyRoot = label, root

	return func() tea.Msg { msg := fn(root); msg.root = root; return msg }
}

// slow reports work worth a word while it runs: a commit's hooks, a push or
// a pull waiting for the network.
func (s *scmView) slow() bool {
	return slices.Contains([]string{"committing", "publishing", "syncing"}, s.busy)
}

func (s *scmView) commit(_ *Model) tea.Cmd { return s.commitWith(false, false) }

// commitWith commits the active repository's message, optionally amending
// the last commit or pushing afterwards.
func (s *scmView) commitWith(amend, sync bool) tea.Cmd {
	root, msg := s.root(), strings.TrimSpace(s.input.Value())

	st := s.status[root]
	switch {
	case s.busy != "": // sent is the running commit's, and the box keeps this one
		return flash("still "+s.busy+": commit again once it is done", true)
	case len(st.Conflicts) > 0:
		return flash("resolve the merge conflicts first", true)
	case amend && st.Op != "":
		return flash("cannot amend during a "+st.Op, true)
	case amend:
	case msg == "" && st.Op != "rebase" && st.MergeMsg == "": // Continue commits git's own message
		s.input.Focus()
		return flash("commit message is empty", true)

	case len(st.Staged) == 0 && st.Op == "":
		return flash("nothing staged (a stages all)", true)
	}

	if st.Op == "rebase" { // each commit goes on with the message it has: what the box holds is for a later one
		msg = ""
	}

	s.input.Blur()
	s.sent = msg

	return s.run(root, "committing", func(root string) scmMsg {
		commit := git.Commit

		switch {
		case amend:
			commit = git.Amend
		case st.Op != "":
			commit = func(root, msg string) error { return git.Continue(root, st.Op, msg) }
		}

		if err := commit(root, msg); err != nil {
			return scmMsg{err: err}
		}

		text := map[bool]string{false: "committed", true: "amended"}[amend]
		if st.Op != "" {
			text = st.Op + " continued"
		}

		if sync && st.Upstream == "" { // VS Code's Sync offers Publish Branch instead
			rs, err := git.Remotes(root)
			if err != nil {
				return scmMsg{err: err, clear: true}
			}

			if len(rs) != 1 {
				return scmMsg{text: text, clear: true, publish: true}
			}

			if err := git.Publish(root, rs[0].Name, "HEAD"); err != nil {
				return scmMsg{err: err, clear: true}
			}

			return scmMsg{text: text + " and published to " + rs[0].Name, clear: true}
		}

		if sync {
			if err := git.Sync(root); err != nil {
				return scmMsg{err: err, clear: true}
			}

			text += " and pushed"
		}

		return scmMsg{text: text, clear: true}
	})
}

// sync pulls and pushes; a branch without an upstream is published instead,
// as VS Code's Sync offers.
func (s *scmView) sync(m *Model) tea.Cmd {
	if st := s.status[s.root()]; st.Branch != "" && st.Upstream == "" {
		return s.publish(m)
	}

	return s.run(s.root(), "syncing", func(root string) scmMsg { return scmMsg{text: "synced", err: git.Sync(root)} })
}

// publish is VS Code's Publish Branch: the only remote is pushed to, several
// are picked from.
func (s *scmView) publish(_ *Model) tea.Cmd {
	root := s.root()
	if root == "" {
		return flash("no git repository in this workspace", true)
	}

	if s.busy != "" {
		return nil
	}

	branch := s.status[root].Branch

	return func() tea.Msg {
		rs, err := git.Remotes(root)

		return remotesMsg{root: root, branch: branch, remotes: rs, err: err}
	}
}

func (s *scmView) onRemotes(m *Model, msg remotesMsg) tea.Cmd {
	root := msg.root
	switch {
	case msg.err != nil:
		m.gitFailed(msg.err, "")

		return nil

	case len(msg.remotes) == 1:
		return s.publishTo(root, msg.remotes[0].Name, msg.branch)
	case len(msg.remotes) == 0:
		return flash("the repository has no remote to push to", true)
	}

	items := make([]item, len(msg.remotes))
	for i, r := range msg.remotes {
		items[i] = item{label: r.Name, hint: r.URL, run: func(_ *Model) tea.Cmd { return s.publishTo(root, r.Name, msg.branch) }}
	}

	m.modal = newPicker(fmt.Sprintf("Pick a remote to publish the branch %q to", msg.branch), items)

	return nil
}

func (s *scmView) publishTo(root, remote, branch string) tea.Cmd {
	return s.run(root, "publishing", func(root string) scmMsg {
		return scmMsg{text: "published to " + remote, err: git.Publish(root, remote, "refs/heads/"+branch)}
	})
}

func (s *scmView) selected() *scmRow {
	if s.sel >= 0 && s.sel < len(s.rows) {
		return &s.rows[s.sel]
	}

	return nil
}

// rowHints are the keys that act on the row selected.
func (s *scmView) rowHints() string {
	r := s.selected()

	switch {
	case r == nil || r.kind != rowFile:
		return "⏎ fold"
	case r.entry.Staged:
		return "⏎ unstage  o diff"
	}

	return "⏎ stage  o diff"
}

func (s *scmView) inputKey(m *Model, k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "enter":
		return s.commit(m)
	case "esc", "tab":
		s.input.Blur()
		s.fit(m)

		return s.saveDraft(m)

	case "ctrl+c", "ctrl+shift+c", "ctrl+x": // the editor's copy and cut, on the selection only
		text := s.input.SelectedText()
		if text == "" {
			return nil
		}

		if k.String() == "ctrl+x" {
			s.input.DeleteSelection()
			s.fit(m)

			return setClipboard(text, "")
		}

		return setClipboard(text, fmt.Sprintf("copied %d characters", utf8.RuneCountInString(text)))
	}

	li := s.input.LineInfo()

	switch {
	case k.String() == "up" && s.input.Line() == 0 && li.RowOffset == 0:
		return s.recall(m, 1)
	case k.String() == "down" && s.input.Line() == s.input.LineCount()-1 && li.RowOffset == li.Height-1:
		return s.recall(m, -1)
	}

	var cmd tea.Cmd

	s.input, cmd = s.input.Update(k)
	s.fit(m)

	return cmd
}

// recall walks the message box through s.past from its top or bottom line:
// ↑ (d = 1) to an older commit message, ↓ (d = -1) to a newer one and back
// to the draft. An ↑ from the draft, or from text the walk did not show,
// starts over with what git has now.
func (s *scmView) recall(m *Model, d int) tea.Cmd {
	cur := s.input.Value()
	i := slices.Index(s.past, cur)

	if d > 0 && i <= 0 {
		root := s.root()

		return func() tea.Msg { return pastMsg{root, cur, git.Messages(root)} }
	}

	s.step(m, i, d)

	return nil
}

// step shows s.past[i+d] in the message box, when there is one.
func (s *scmView) step(m *Model, i, d int) {
	if i < 0 || i+d < 0 || i+d >= len(s.past) {
		return
	}

	s.input.SetValue(s.past[i+d])
	s.fit(m)
}

// focusMessage focuses the active repository's message box and scrolls it into view.
func (s *scmView) focusMessage(m *Model) tea.Cmd {
	cmd := s.input.Focus()
	s.fit(m) // with nothing to commit the box was not there

	for i, r := range s.rows {
		if r.kind == rowMsg && r.root == s.root() {
			s.snap(m, i)
		}
	}

	return cmd
}

func (s *scmView) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	r := s.selected()
	page := max(s.paneH(m), 1)

	if d, ok := navDelta(k.String(), len(s.rows), page); ok {
		return s.move(m, d)
	}

	switch k.String() {
	case "l", "right":
		if r != nil && r.kind == rowDir && s.closed[sectionKey(r.root, r.title)+"/"+r.path] {
			return s.activate(m, r, false)
		}

	case "h", "left":
		if r != nil && r.kind == rowDir && !s.closed[sectionKey(r.root, r.title)+"/"+r.path] {
			return s.activate(m, r, false)
		}

	case "c":
		return s.focusMessage(m)
	case "C":
		return s.commit(m)
	case "S":
		return s.sync(m)
	case "r":
		return m.refreshGit()
	case "a":
		return s.stageAll(m, s.root())
	case "u":
		return s.stageRow(m, scmRow{kind: rowSection, root: s.root(), title: secStaged})
	case "U":
		return s.stageUntracked(s.root())(m)
	case "{", "}":
		if len(s.repos) > 1 {
			d := 1
			if k.String() == "{" {
				d = len(s.repos) - 1
			}

			return s.setRepo(m, s.repos[(s.repo+d)%len(s.repos)])
		}

	case "enter", "space":
		return s.activate(m, r, false)
	case "o": // into the diff, as ⏎ in Files goes into the file
		if r != nil && r.kind == rowFile {
			return m.enterPreview(m.openDiff(r.root, r.entry, true))
		}

	case "B":
		return s.branchPicker(m)
	case "H":
		return s.commitPicker(m)
	case "v":
		return m.openAll(s.root())
	case "O":
		if r != nil && r.kind == rowFile {
			return s.openFile(m, *r)
		}

	case "d":
		if r != nil {
			return s.discard(m, *r)
		}

	case "m":
		return s.menu(m, m.viewRect(viewGit).x-1, m.bodyTop(viewGit)+m.bodyH(viewGit)/2)
	}

	return nil
}

// activate is ⏎ on a row (or a click when click is set): files stage or
// unstage (a click opens the diff), repos, sections and directories fold.
func (s *scmView) activate(m *Model, r *scmRow, click bool) tea.Cmd {
	if r == nil {
		return nil
	}

	fold := func(key string) tea.Cmd {
		s.closed[key] = !s.closed[key]
		s.build(m)

		return nil
	}

	switch r.kind {
	case rowRepo:
		return fold(r.root)
	case rowSection:
		return fold(sectionKey(r.root, r.title))
	case rowDir:
		return fold(sectionKey(r.root, r.title) + "/" + r.path)
	case rowFile:
		e := r.entry
		if e.Letter == '!' {
			switch {
			case click && e.XY == "DD":
				return flash(e.Path+" was deleted on both sides", false)
			case click: // VS Code opens the conflicted file itself, not a diff
				return m.openFile(filepath.Join(r.root, e.Path), true)
			}

			return s.stageConflict(m, r.root, e)
		}

		if click {
			return m.openDiff(r.root, e, true)
		}

		if e.Staged {
			return s.run(r.root, "unstaging", func(root string) scmMsg { return scmMsg{err: git.Unstage(root, e)} })
		}

		return s.run(r.root, "staging", func(root string) scmMsg { return scmMsg{err: git.Stage(root, e)} })
	}

	return nil
}

// branchPicker loads refs for VS Code's "Select a branch or tag to checkout".
func (s *scmView) branchPicker(_ *Model) tea.Cmd { return s.loadRefs(s.onCheckoutRefs) }

// detachPicker loads refs for VS Code's "Checkout to (Detached)…".
func (s *scmView) detachPicker(_ *Model) tea.Cmd { return s.loadRefs(s.onDetachRefs) }

// branchFromPicker loads refs for VS Code's "Create Branch From…".
func (s *scmView) branchFromPicker(_ *Model) tea.Cmd { return s.loadRefs(s.onBranchFromRefs) }

// newBranch is VS Code's "Create Branch…": a name, then a branch at HEAD.
func (s *scmView) newBranch(m *Model) tea.Cmd {
	if s.root() == "" {
		return flash("no git repository in this workspace", true)
	}

	return s.createBranch(m, s.root(), "", "")
}

// renameBranch is VS Code's "Rename Branch…": the branch HEAD is on takes
// the name typed, sanitized as a new branch's.
func (s *scmView) renameBranch(m *Model) tea.Cmd {
	root := s.root()
	cur := s.status[root].Branch

	switch {
	case root == "":
		return flash("no git repository in this workspace", true)
	case cur == "" || cur == detached:
		return flash("HEAD is detached: no branch to rename", true)
	}

	m.modal = newPrompt("Rename branch "+cur, cur, func(_ *Model, v string) tea.Cmd {
		name := git.SanitizeBranch(v)
		if name == "" || name == cur {
			return nil
		}

		return s.run(root, "renaming the branch", func(root string) scmMsg {
			return scmMsg{text: "renamed " + cur + " to " + name, err: git.RenameBranch(root, name)}
		})
	})
	m.modal.input.selected = true // typing replaces the name

	return nil
}

// deletePicker loads refs for VS Code's "Delete Branch…".
func (s *scmView) deletePicker(_ *Model) tea.Cmd { return s.loadRefs(s.onDeleteRefs) }

// onDeleteRefs picks a local branch to delete, the checked-out one left out.
func (s *scmView) onDeleteRefs(m *Model, root string, refs []git.Ref) {
	local := slices.DeleteFunc(slices.Clone(refs), func(r git.Ref) bool { return r.Kind != "branch" || r.Head })
	s.refPicker(m, "Select a branch to delete", local, func(_ *Model, r git.Ref) tea.Cmd {
		return s.deleteBranch(root, r.Name, false)
	})
}

// deleteBranch deletes a branch; one not fully merged asks first, as VS
// Code's does, and then goes with force.
func (s *scmView) deleteBranch(root, name string, force bool) tea.Cmd {
	return s.run(root, "deleting the branch", func(root string) scmMsg {
		err := git.DeleteBranch(root, name, force)
		if errors.Is(err, git.ErrNotMerged) {
			return scmMsg{menu: newDialog(fmt.Sprintf("The branch %q is not fully merged. Delete anyway?", name),
				item{label: "Delete Branch", run: func(*Model) tea.Cmd { return s.deleteBranch(root, name, true) }},
				cancelItem())}
		}

		return scmMsg{text: "deleted the branch " + name, err: err}
	})
}

// enterPreview puts the keyboard in the file or diff that open just opened.
func (m *Model) enterPreview(open tea.Cmd) tea.Cmd {
	if m.showsPreview() {
		m.focus = onMain
	}

	if p := m.openedBeside(); p != nil {
		return tea.Batch(open, m.focusGroup(p))
	}

	return open
}

// commitPicker lists the commits on HEAD, over them on a branch the whole of
// it; ⏎ goes into the diff. It opens on the one shown, so H ↓ ⏎ goes on to
// the next.
func (s *scmView) commitPicker(m *Model) tea.Cmd {
	root := s.root()
	if root == "" {
		return flash("no git repository in this workspace", true)
	}

	title, shown := "Commits on "+s.head(root), ""
	if m.pv.kind == pvShow && m.pv.root == root {
		shown = m.pv.rev
	}

	return func() tea.Msg {
		l, err := git.ReadLog(root)
		if err != nil {
			return flashMsg{err.Error(), true}
		}

		return modalMsg{commitList(title, root, shown, l)}
	}
}

// commitList is commitPicker's box over l, on the row of revision shown.
func commitList(title, root, shown string, l git.Log) *modal {
	var items []item

	if len(l.Own) > 0 {
		name := "Everything since " + l.Main
		items = append(items, item{
			label:  blank(len(l.Own[0].Short)+2) + name, // under the subjects
			inline: fmt.Sprintf("  %s  %s  +%d −%d", plural(len(l.Own), "commit"), plural(l.Files, "file"), l.Added, l.Deleted),
			lead:   l.Range == shown,
			run: func(m *Model) tea.Cmd {
				return m.enterPreview(m.setPreview(preview{kind: pvShow, root: root, rev: l.Range, name: name, transient: true}))
			},
		})
	}

	add := func(cs []git.LogCommit, group string) {
		for _, c := range cs {
			items = append(items, item{
				label: c.Short + "  " + c.Subject, hint: shortAgo(c.When, time.Now()), group: group,
				lead: shown != "" && strings.HasPrefix(c.Hash, shown),
				run:  func(m *Model) tea.Cmd { return m.enterPreview(m.openShow(root, c.Short)) },
			})
		}
	}
	add(l.Own, "")
	add(l.Rest, l.Main)

	md := newPicker(title, items)
	md.hints = "⏎ diff  alt+⏎ copy hash  esc close"
	md.alt = func(m *Model) tea.Cmd {
		hash, _, ok := strings.Cut(md.disp[md.l.sel].label, "  ")
		if !ok || hash == "" { // the whole branch, or nothing found
			return nil
		}

		m.modal = nil

		return setClipboard(hash, "copied "+hash)
	}

	return md
}

func (s *scmView) loadRefs(pick func(*Model, string, []git.Ref)) tea.Cmd {
	root := s.root()
	if root == "" {
		return flash("no git repository in this workspace", true)
	}

	return func() tea.Msg {
		refs, err := git.Refs(root)
		return refsMsg{root, refs, err, pick}
	}
}

// head names what HEAD is in root: its branch, else HEAD.
func (s *scmView) head(root string) string {
	return cmp.Or(s.status[root].Branch, "HEAD")
}

func (s *scmView) onRefs(m *Model, msg refsMsg) {
	if msg.err != nil {
		m.gitFailed(msg.err, "")
		return
	}

	msg.pick(m, msg.root, msg.refs)
}

// onCheckoutRefs is VS Code's "Select a branch or tag to checkout", its
// three ways to a new branch or none above the refs.
func (s *scmView) onCheckoutRefs(m *Model, root string, refs []git.Ref) {
	md := s.refPicker(m, "Select a branch or tag to checkout", refs, func(_ *Model, r git.Ref) tea.Cmd {
		return s.checkout(root, refs, r, false)
	})
	actions := []item{
		{label: icAdd.s() + " Create new branch…", always: true, run: func(m *Model) tea.Cmd {
			return s.createBranch(m, root, md.input.Value(), "")
		}},
		{label: icAdd.s() + " Create new branch from…", always: true, run: func(m *Model) tea.Cmd {
			s.onBranchFromRefs(m, root, refs)
			return nil
		}},
		{label: icDetach.s() + " Checkout detached…", always: true, run: func(m *Model) tea.Cmd {
			s.onDetachRefs(m, root, refs)
			return nil
		}},
	}
	md.items = append(actions, md.items...)
	md.refilter()
}

// mergePicker loads refs for VS Code's "Merge…".
func (s *scmView) mergePicker(_ *Model) tea.Cmd { return s.loadRefs(s.onMergeRefs) }

// onMergeRefs picks what to merge into HEAD: a branch, a remote branch or a
// tag, but HEAD's branch and its upstream.
func (s *scmView) onMergeRefs(m *Model, root string, refs []git.Ref) {
	up := s.status[root].Upstream
	others := slices.DeleteFunc(slices.Clone(refs), func(r git.Ref) bool { return r.Head || r.Kind == "remote" && r.Name == up })
	s.refPicker(m, "Select a branch or tag to merge from", others, func(_ *Model, r git.Ref) tea.Cmd {
		return s.run(root, "merging", func(root string) scmMsg {
			return scmMsg{text: "merged " + r.Name, err: git.Merge(root, r.Name)}
		})
	})
}

// onDetachRefs picks a ref to check out detached.
func (s *scmView) onDetachRefs(m *Model, root string, refs []git.Ref) {
	s.refPicker(m, "Select a ref to checkout detached", refs, func(_ *Model, r git.Ref) tea.Cmd {
		return s.checkout(root, refs, r, true)
	})
}

// onBranchFromRefs picks the ref a new branch starts at.
func (s *scmView) onBranchFromRefs(m *Model, root string, refs []git.Ref) {
	s.refPicker(m, "Select a ref to create the branch from", refs, func(m *Model, r git.Ref) tea.Cmd {
		return s.createBranch(m, root, "", r.Name)
	})
}

// refGroups orders the picker's refs the way VS Code groups them: local
// branches (the checked-out one first), then remotes, then tags.
var refGroups = map[string]string{"branch": "branches", "remote": "remote branches", "tag": "tags"}

// refPicker opens a picker of refs, the selected one's latest commit on a
// second row. A remote branch at its local branch's commit is left out: it
// would only repeat it, and checking it out checks out the local one.
func (s *scmView) refPicker(m *Model, title string, refs []git.Ref, pick func(*Model, git.Ref) tea.Cmd) *modal {
	local := map[string]string{}

	for _, r := range refs {
		if r.Kind == "branch" {
			local[r.Name] = r.Hash
		}
	}

	sorted := slices.DeleteFunc(slices.Clone(refs), func(r git.Ref) bool {
		_, name, _ := strings.Cut(r.Name, "/")
		h, ok := local[name]

		return r.Kind == "remote" && ok && h == r.Hash
	})
	order := func(r git.Ref) int {
		switch {
		case r.Head:
			return 0
		case r.Kind == "branch":
			return 1
		case r.Kind == "remote":
			return 2
		}

		return 3
	}

	slices.SortStableFunc(sorted, func(a, b git.Ref) int { return cmp.Compare(order(a), order(b)) })

	items := make([]item, len(sorted))
	for i, r := range sorted {
		g, when := icBranch, r.When
		if r.Kind == "tag" {
			g = icTag
		}

		if r.Head {
			when = "current · " + when
		}

		items[i] = item{
			label: g.s() + " " + r.Name, inline: when, detail: r.Author + " • " + r.Hash + " • " + r.Subject,
			search: r.Name, group: refGroups[r.Kind], run: func(m *Model) tea.Cmd { return pick(m, r) },
		}
	}

	m.modal = newPicker(title, items)

	return m.modal
}

var worktreeRe = regexp.MustCompile(`(?:worktree at|checked out at) '([^']+)'`)

// checkout switches root to r. A remote branch with a local branch of the
// same name checks out the local one; a branch checked out in another
// worktree opens that worktree instead.
func (s *scmView) checkout(root string, refs []git.Ref, r git.Ref, detach bool) tea.Cmd {
	if _, local, ok := strings.Cut(r.Name, "/"); ok && r.Kind == "remote" && !detach {
		for _, x := range refs {
			if x.Kind == "branch" && x.Name == local {
				r = x
			}
		}
	}

	return s.run(root, "switching", func(root string) scmMsg {
		err := git.Checkout(root, r, detach)
		if sub := worktreeRe.FindStringSubmatch(fmt.Sprint(err)); err != nil && sub != nil {
			return scmMsg{text: r.Name + " is checked out in " + sub[1], worktree: sub[1]}
		}

		return scmMsg{text: "switched to " + r.Name, err: err}
	})
}

// createBranch asks for a name when there is none, then creates the branch
// at from (HEAD when "") and switches to it. The name is sanitized as VS Code
// does: "fix the login" makes fix-the-login.
func (s *scmView) createBranch(m *Model, root, name, from string) tea.Cmd {
	if name = git.SanitizeBranch(name); name == "" {
		title := "New branch name"
		if from != "" {
			title += " (from " + from + ")"
		}

		m.modal = newPrompt(title, "", func(m *Model, v string) tea.Cmd {
			if v == "" {
				return nil
			}

			return s.createBranch(m, root, v, from)
		})

		return nil
	}

	return s.run(root, "creating a branch", func(root string) scmMsg {
		return scmMsg{text: "switched to a new branch " + name, err: git.CreateBranch(root, name, from)}
	})
}

// tipDelay is how long the pointer rests before a tip shows, a commit's
// message or a button's name, VS Code's workbench.hover.delay.
const tipDelay = 500 * time.Millisecond

// discard asks before it throws away what row r stands for in Changes: the
// changes to tracked files first and, once only untracked files are left,
// those, which are in no commit.
func (s *scmView) discard(m *Model, r scmRow) tea.Cmd {
	if r.title != secChanges {
		return nil
	}

	where := cmp.Or(r.entry.Path, r.path)
	st, filtered := s.inView(m, r.root)
	tracked := slices.DeleteFunc(entriesIn(st.Changes, where), func(e git.Entry) bool { return e.Letter == 'U' })

	switch {
	case len(tracked) == 0:
		return s.confirmDeleteUntracked(m, r.root, where)
	case filtered && r.kind != rowFile:
		return s.confirmDiscard(m, r.root, plural(len(tracked), "file")+" the filter shows", tracked...)
	case r.kind == rowSection:
		return s.confirmDiscardAll(m, r.root)
	case r.kind == rowDir:
		return s.confirmDiscard(m, r.root, r.path, git.Entry{Path: r.path})
	}

	return s.confirmDiscard(m, r.root, r.entry.Path, r.entry)
}

// confirmDiscard asks before the changes of entries go, what naming them.
func (s *scmView) confirmDiscard(m *Model, root, what string, entries ...git.Entry) tea.Cmd {
	m.modal = newDialog("Discard changes in "+what+"?",
		item{label: "Discard", run: func(_ *Model) tea.Cmd {
			return s.run(root, "discarding", func(root string) scmMsg {
				for _, e := range entries {
					if err := git.Discard(root, e); err != nil {
						return scmMsg{err: err}
					}
				}

				return scmMsg{text: "discarded " + what}
			})
		}},
		cancelItem())

	return nil
}

// confirmDeleteUntracked deletes the untracked files at or under dir, "" for
// all of them. They are in no commit, so the dialog says they go for good.
func (s *scmView) confirmDeleteUntracked(m *Model, root, dir string) tea.Cmd {
	st, _ := s.inView(m, root)
	paths := untrackedPaths(st, dir)

	switch {
	case git.Nested(dir):
		return flash(dir+" is a repository of its own: delete it in Files", true)
	case len(paths) == 0:
		return flash("no untracked files", false)
	}

	where := cmp.Or(dir, filepath.Base(root))
	title, label := fmt.Sprintf("Delete %d untracked files in %s? They are in no commit: this cannot be undone.", len(paths), where), "Delete Files"

	if len(paths) == 1 {
		title, label = "Delete the untracked file "+paths[0]+"? It is in no commit: this cannot be undone.", "Delete File"
	}

	m.modal = newDialog(title,
		item{label: label, run: func(_ *Model) tea.Cmd {
			return s.run(root, "deleting", func(root string) scmMsg {
				return scmMsg{text: "deleted " + plural(len(paths), "untracked file"), err: git.DeleteUntracked(root, paths)}
			})
		}},
		cancelItem())

	return nil
}

func (s *scmView) confirmDiscardAll(m *Model, root string) tea.Cmd {
	m.modal = newDialog("Discard all changes to tracked files in "+filepath.Base(root)+"?",
		item{label: "Discard All Changes", run: func(_ *Model) tea.Cmd {
			return s.run(root, "discarding", func(root string) scmMsg {
				return scmMsg{text: "discarded changes", err: git.DiscardTracked(root)}
			})
		}},
		cancelItem())

	return nil
}

// rowItems are what can be done with the selected row.
func (s *scmView) rowItems() []item {
	r := s.selected()

	var items []item

	if r != nil && r.kind == rowFile {
		e, root, row := r.entry, r.root, *r

		items = append(items, item{label: "Open Changes", hint: "o", run: func(m *Model) tea.Cmd { return m.openDiff(root, e, false) }},
			item{label: "Open File", hint: "O", run: func(m *Model) tea.Cmd { return m.openFile(filepath.Join(root, e.Path), false) }})

		switch {
		case e.Letter == '!':
			items = append(items, item{label: "Stage", hint: "⏎", run: func(m *Model) tea.Cmd { return s.stageConflict(m, root, e) }})
		case e.Staged:
			items = append(items, item{label: "Unstage", hint: "⏎", run: func(m *Model) tea.Cmd { return s.activate(m, &row, false) }})
		default:
			items = append(items, item{label: "Stage", hint: "⏎", run: func(m *Model) tea.Cmd { return s.activate(m, &row, false) }},
				item{label: ifElse(e.Letter == 'U', "Delete File…", "Discard Changes…"), hint: "d", run: func(m *Model) tea.Cmd { return s.discard(m, row) }})
		}

		if e.Letter != 'D' {
			items = append(items, item{label: "Edit in $EDITOR", run: func(m *Model) tea.Cmd { return m.edit(filepath.Join(root, e.Path)) }})
		}
	}

	if r != nil && r.kind == rowDir {
		row := *r

		items = append(items, item{label: ifElse(r.title == secStaged, "Unstage Folder", "Stage Folder"), run: func(m *Model) tea.Cmd { return s.stageRow(m, row) }})

		if r.title == secChanges {
			items = append(items, item{label: "Discard Folder…", hint: "d", run: func(m *Model) tea.Cmd { return s.discard(m, row) }})
		}
	}

	if r != nil && r.kind == rowSection && r.title == secChanges {
		row := *r

		items = append(items, item{label: "Discard All Changes…", hint: "d", run: func(m *Model) tea.Cmd { return s.discard(m, row) }})
	}

	return items
}

// stageItems stage and unstage the whole repository.
func (s *scmView) stageItems() []item {
	return []item{
		{label: "Stage All", hint: "a", run: func(m *Model) tea.Cmd { return s.key(m, tea.KeyPressMsg{Code: 'a', Text: "a"}) }},
		{label: "Unstage All", hint: "u", run: func(m *Model) tea.Cmd { return s.key(m, tea.KeyPressMsg{Code: 'u', Text: "u"}) }},
		{label: "Stage Untracked", hint: "U", run: func(m *Model) tea.Cmd { return s.stageUntracked(s.root())(m) }},
		{label: "Stage All Conflicts", run: func(m *Model) tea.Cmd { return s.stageConflicts(m, s.root(), "") }},
	}
}

// branchItems are what can be done with branches.
func (s *scmView) branchItems() []item {
	return []item{
		{label: "Checkout to…", hint: "B", run: s.branchPicker},
		{label: "Checkout to (Detached)…", run: s.detachPicker},
		{label: "Merge Branch…", run: s.mergePicker},
		{label: "Create Branch…", run: s.newBranch},
		{label: "Create Branch From…", run: s.branchFromPicker},
		{label: "Rename Branch…", run: s.renameBranch},
		{label: "Delete Branch…", run: s.deletePicker},
	}
}

// mergeItems end a merge in progress, VS Code's gitMergeInProgress.
func (s *scmView) mergeItems() []item {
	root := s.root()
	if s.status[root].Op != "merge" {
		return nil
	}

	return []item{{label: "Abort Merge", run: func(*Model) tea.Cmd {
		return s.run(root, "aborting the merge", func(root string) scmMsg { return scmMsg{text: "merge aborted", err: git.MergeAbort(root)} })
	}}}
}

// viewItems show the repository's changes and commits, and fold the list.
func (s *scmView) viewItems() []item {
	return []item{
		{label: "Open All Changes", hint: "v", run: func(m *Model) tea.Cmd { return m.openAll(s.root()) }},
		{label: "Show Commits", hint: "H", run: s.commitPicker},
		{label: "Collapse All", run: s.collapseAll},
	}
}

func (s *scmView) syncItem() item { return item{label: "Sync", hint: "S", run: s.sync} }

// items are the commands of Changes, flat for the palette.
func (s *scmView) items() []item {
	return menuGroups(s.rowItems(), s.commitItems(), s.stageItems(), []item{s.syncItem()}, s.branchItems(), s.mergeItems(), s.viewItems())
}

// menuItems are items as a menu lists them: the repository's in menus of their
// own, as VS Code's.
func (s *scmView) menuItems() []item {
	return menuGroups(s.rowItems(),
		[]item{listed("Commit", s.commitItems()), listed("Changes", s.stageItems()), listed("Branch", s.branchItems()), s.syncItem()},
		s.mergeItems(), s.viewItems())
}

// menu is the selected row's context menu.
func (s *scmView) menu(m *Model, x, y int) tea.Cmd {
	return m.menuOf(s.menuItems(), x, y)
}

func (s *scmView) mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd {
	mo := msg.Mouse()
	_, click := msg.(tea.MouseClickMsg)

	_, wheel := msg.(tea.MouseWheelMsg)
	if (!click && !wheel) || len(s.repos) == 0 {
		return nil
	}

	n, h, l := len(s.rows), s.paneH(m), list{top: s.top}
	if wheel {
		l.wheel(wheelDelta(mo), n, h)
		s.top = l.top

		return nil
	}

	i := l.at(y, n)
	if i < 0 {
		return nil
	}

	if pin := s.pinned(l.top, h); y < len(pin) {
		i = pin[y] // a sticky row answers for itself
	}

	if mo.Button == tea.MouseRight {
		if s.rows[i].still() {
			return nil
		}

		s.sel = i

		return tea.Batch(s.setRepo(m, s.rows[i].root), s.menu(m, mo.X, mo.Y))
	}

	return s.click(m, s.rows[i], i, x, mo)
}

// click handles a left click on r, row i, at column x.
func (s *scmView) click(m *Model, r scmRow, i, x int, mo tea.Mouse) tea.Cmd {
	if a, ok := hit(s.acts, x); ok && r == s.actsRow && mo.Button == tea.MouseLeft {
		s.input.Blur()
		return tea.Batch(s.setRepo(m, r.root), a.run(m))
	}

	switch r.kind {
	case rowRepo:
		if x < 1 {
			return s.activate(m, &r, true)
		}

		return s.setRepo(m, r.root)

	case rowMsg:
		cmd := s.setRepo(m, r.root)
		// A press places the cursor and starts a selection a drag extends.
		if mo.Button == tea.MouseLeft {
			s.input.BeginSelection(x-msgText, r.line)
			m.drag = &drag{kind: dragMsgSel, x0: mo.X - x + msgText, y0: mo.Y - r.line}
		}

		return tea.Batch(cmd, s.input.Focus())

	case rowCommit:
		if mo.Button != tea.MouseLeft {
			return nil
		}

		cmd := s.setRepo(m, r.root)
		if b := s.commitButton(r.root); b.menu && x >= m.viewRect(viewGit).w-commitMenuW-1 {
			return tea.Batch(cmd, m.menuOf(s.commitItems(), mo.X, mo.Y+1))
		}

		return tea.Batch(cmd, s.commitButton(r.root).run(m))
	}

	if r.still() {
		return nil
	}

	s.sel = i
	s.input.Blur()

	cmd := tea.Batch(s.setRepo(m, r.root), s.activate(m, &r, true))
	if r.kind == rowDir && s.sel >= 0 { // folded from the sticky row it is above the view
		s.snap(m, s.sel)
	}

	if m.clicks.double(mo.X, mo.Y) && r.kind == rowFile {
		m.pin()
	}

	return cmd
}
