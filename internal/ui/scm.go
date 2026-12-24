package ui

import (
	"cmp"
	"errors"
	"fmt"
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
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
)

const (
	rowRepo = iota
	rowMsg
	rowGap
	rowCommit
	rowSection
	rowDir
	rowFile
)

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

// widget reports rows that are clicked rather than selected: the message
// box and the action button. Keyboard navigation skips them.
func (r scmRow) widget() bool { return r.kind >= rowMsg && r.kind <= rowCommit }

// level is how deep r sits for its indent guides: a file or folder one under
// its section.
func (r scmRow) level() int {
	if r.kind != rowDir && r.kind != rowFile {
		return 0
	}

	return r.depth + 1
}

// scmView is VS Code's Source Control: per repository a message box, the
// action button and the changes, all as list rows.
type scmView struct {
	repos    []string
	status   map[string]git.Status
	repo     int // active repository: the message box input belongs to it
	input    textarea.Model
	draft    string          // last draft sent to the daemon for the active repo
	closed   map[string]bool // collapsed repos, sections ("root|Changes") and tree dirs
	rows     []scmRow
	sel      int // selected row, -1 = none
	top      int // scroll offset
	busy     string
	busyRoot string
	past     []string // the draft, then the commit messages ↑ walks back through
	hovRow   int      // row under the mouse in the frame being drawn, -1 = none
	guides   guides   // the active indent guide in the frame being drawn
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
	publish    bool   // a commit was to sync but the branch has no upstream: publish it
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

// remotesMsg answers publish: the remotes to pick from, and whether gh can
// publish to GitHub when there is none.
type remotesMsg struct {
	root    string
	remotes []git.Remote
	gh      bool
	login   string // the gh user, "" when not signed in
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
// with its text, the others show their draft's first line.
func (s *scmView) msgLines(root string) int {
	if root == s.root() {
		return max(s.input.Height(), 1)
	}

	return 1
}

// fit rebuilds the rows when the message box grew or shrank.
func (s *scmView) fit(m *Model) {
	n := 0

	for _, r := range s.rows {
		if r.kind == rowMsg && r.root == s.root() {
			n++
		}
	}

	if n != s.msgLines(s.root()) {
		s.build(m)
	}
}

func (s *scmView) reset() {
	s.repos, s.status, s.repo = nil, map[string]git.Status{}, 0
	s.closed, s.top = map[string]bool{}, 0
	s.rows, s.sel, s.draft = nil, -1, ""
	s.input.Reset()
	s.input.Blur()
}

func (s *scmView) root() string {
	if s.repo < len(s.repos) {
		return s.repos[s.repo]
	}

	return ""
}

// summary names the repository and branch for the view header, in w cells: a
// branch that does not fit goes with its separator, then the name is cut.
func (s *scmView) summary(m *Model, w int) string {
	if len(s.repos) != 1 {
		return ""
	}

	repo := filepath.Base(s.repos[0])
	if sum := repo + " · " + headLabel(s.status[s.repos[0]]); ansi.StringWidth(sum) <= w {
		return sum
	}

	return ansi.Truncate(repo, w, "…")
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
		if dir != "" && e.Path != dir && !strings.HasPrefix(e.Path, dir+"/") {
			continue
		}

		all = append(all, e.Path)
		if e.XY == "UU" || e.XY == "AA" {
			uu = append(uu, e.Path)
		}
	}

	return uu, all
}

func paths(entries []git.Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Path
	}

	return out
}

// onGit takes the daemon's git status and rebuilds the view.
func (s *scmView) onGit(m *Model, msg gitMsg) {
	prev := s.root()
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

	s.build(m)
}

// loadDraft fills the message box with the active repository's saved draft.
func (s *scmView) loadDraft(m *Model) {
	s.draft = m.st.Drafts[s.root()]
	s.input.SetValue(s.draft)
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

	was, prev := s.sel, scmRow{kind: -1}
	if was >= 0 && was < len(s.rows) {
		prev = s.rows[was]
	}

	s.rows = s.rows[:0]
	for _, root := range s.repos {
		st := s.status[root]
		if multi {
			s.rows = append(s.rows, scmRow{kind: rowRepo, root: root})
			if s.closed[root] {
				continue
			}
		}
		// Rows around the message box and the button, like VS Code's padding:
		// the box's frame, then the button's taller bottom edge.
		s.rows = append(s.rows, scmRow{kind: rowGap, root: root})
		for i := range s.msgLines(root) {
			s.rows = append(s.rows, scmRow{kind: rowMsg, root: root, line: i})
		}

		s.rows = append(s.rows, scmRow{kind: rowGap, root: root}, scmRow{kind: rowCommit, root: root}, scmRow{kind: rowGap, root: root})
		// Changes always shows, like VS Code; a filter hides sections without matches.
		section := func(title string, entries []git.Entry, always bool) {
			if q != "" {
				entries = slices.DeleteFunc(slices.Clone(entries), func(e git.Entry) bool { return fuzzy(q, e.Path) < 0 })
			}

			if len(entries) == 0 && (q != "" || !always) {
				return
			}

			s.rows = append(s.rows, scmRow{kind: rowSection, root: root, title: title, text: strconv.Itoa(len(entries))})
			if !s.closed[sectionKey(root, title)] {
				s.rows = append(s.rows, s.fileRows(m, root, title, entries)...)
			}
		}
		tracked, untracked := splitUntracked(st.Changes)
		section("Merge Changes", st.Conflicts, false)
		section("Staged Changes", st.Staged, false)
		section("Changes", tracked, true)
		section("Untracked Changes", untracked, false)
	}

	if prev.kind >= 0 {
		s.sel = s.follow(prev, was)
	}

	if s.sel >= len(s.rows) || (s.sel >= 0 && s.rows[s.sel].widget()) {
		s.sel = -1
	}
}

// abs is n without its sign.
func abs(n int) int { return max(n, -n) }

// follow is where the selection goes once the rows changed under it, row
// prev at index was before: onto the same row, else the file nearest was,
// else none. A row number alone would land on whatever took its place.
func (s *scmView) follow(prev scmRow, was int) int {
	if i := slices.IndexFunc(s.rows, func(r scmRow) bool {
		return r.kind == prev.kind && r.root == prev.root && r.title == prev.title && r.entry.Path == prev.entry.Path &&
			r.path == prev.path
	}); i >= 0 {
		return i
	}

	near := -1
	for i, r := range s.rows {
		if r.kind == rowFile && (near < 0 || abs(i-was) < abs(near-was)) {
			near = i
		}
	}

	return near
}

// fileRows lays entries out as a tree or a list, as git_tree says.
func (s *scmView) fileRows(m *Model, root, title string, entries []git.Entry) []scmRow {
	if m.st.Settings.GitTree {
		return treeRows(root, title, entries, s.closed)
	}

	rows := make([]scmRow, len(entries))
	for i, e := range entries {
		rows[i] = scmRow{kind: rowFile, root: root, title: title, entry: e}
	}

	return rows
}

// splitUntracked separates untracked files from other unstaged changes.
func splitUntracked(changes []git.Entry) (tracked, untracked []git.Entry) {
	for _, e := range changes {
		if e.Letter == 'U' {
			untracked = append(untracked, e)
		} else {
			tracked = append(tracked, e)
		}
	}

	return tracked, untracked
}

func untrackedPaths(st git.Status) []string {
	_, untracked := splitUntracked(st.Changes)

	paths := make([]string, len(untracked))
	for i, e := range untracked {
		paths[i] = e.Path
	}

	return paths
}

// rowAction is a hover button on a section, folder or file row.
type rowAction struct {
	g    glyph
	text string // a label after the glyph, for a button that needs saying
	tip  string // its name and key, for a button that does not say them
	x, w int
	on   bool // a toggle that is set, drawn lit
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

// layoutRight places acts side by side ending at x, each pad cells wider
// than its glyph.
func layoutRight(acts []rowAction, x, pad int) {
	for i := len(acts) - 1; i >= 0; i-- {
		acts[i].w = pad + ansi.StringWidth(acts[i].g.s())
		x -= acts[i].w
		acts[i].x = x
	}
}

// actions are row r's hover buttons, VS Code's inline stage, unstage and
// discard, right-aligned before the row's count badge or status letter.
func (s *scmView) actions(r scmRow, w int) []rowAction {
	root := r.root
	git1 := func(label string, fn func(root string) error) func(*Model) tea.Cmd {
		return func(*Model) tea.Cmd {
			return s.run(root, label, func(root string) scmMsg { return scmMsg{err: fn(root)} })
		}
	}

	var acts []rowAction

	add := func(g glyph, tip string, run func(*Model) tea.Cmd) {
		acts = append(acts, rowAction{g: g, tip: tip, run: run})
	}
	tail := 3 // " M "

	switch r.kind {
	case rowSection:
		tail = len(r.text) + 3 // " 12 " and a space
		switch r.title {
		case "Merge Changes":
			add(icAdd, "Stage All Merge Changes", func(m *Model) tea.Cmd { return s.stageConflicts(m, root, "") })
		case "Staged Changes":
			add(icRemove, "Unstage All Changes  u", git1("unstaging", git.UnstageAll))
		case "Changes":
			add(icDiscard, "Discard All Changes…  d", func(m *Model) tea.Cmd { return s.confirmDiscardAll(m, root) })
			add(icAdd, "Stage All Changes", s.stageTracked(root))

		case "Untracked Changes":
			add(icDiscard, "Delete Untracked Files…  d", func(m *Model) tea.Cmd { return s.confirmDeleteUntracked(m, root, "") })
			add(icAdd, "Stage Untracked  U", s.stageUntracked(root))
		}

	case rowDir: // " ● ", the same column as a file's letter
		dir := git.Entry{Path: r.path}
		switch r.title {
		case "Merge Changes":
			add(icAdd, "Stage Merge Changes", func(m *Model) tea.Cmd { return s.stageConflicts(m, root, dir.Path) })
		case "Staged Changes":
			add(icRemove, "Unstage Changes", git1("unstaging", func(root string) error { return git.Unstage(root, dir) }))
		case "Untracked Changes":
			add(icDiscard, "Delete Untracked Files…  d", func(m *Model) tea.Cmd { return s.confirmDeleteUntracked(m, root, dir.Path) })
			add(icAdd, "Stage Changes", git1("staging", func(root string) error { return git.Stage(root, dir) }))

		case "Changes":
			add(icDiscard, "Discard Changes…  d", func(m *Model) tea.Cmd { return s.confirmDiscard(m, root, dir) })
			add(icAdd, "Stage Changes", git1("staging", func(root string) error { return git.Stage(root, dir) }))
		}

	case rowFile:
		e := r.entry
		if e.Letter != 'D' && e.XY != "DD" {
			add(icSource, "Open File  O", func(m *Model) tea.Cmd { return m.openFile(filepath.Join(root, e.Path), false) })
		}

		switch {
		case e.Letter == '!': // VS Code's merge group: stage only, no discard
			add(icAdd, "Stage Changes  ⏎", func(m *Model) tea.Cmd { return s.stageConflict(m, root, e) })
		case e.Staged:
			add(icRemove, "Unstage Changes  ⏎", git1("unstaging", func(root string) error { return git.Unstage(root, e) }))
		default:
			add(icDiscard, "Discard Changes…  d", func(m *Model) tea.Cmd { return s.confirmDiscard(m, root, e) })
			add(icAdd, "Stage Changes  ⏎", git1("staging", func(root string) error { return git.Stage(root, e) }))
		}
	}

	layoutRight(acts, w-tail, 2) // " g ": a space either side

	return acts
}

// bodyW is how wide view v's rows are drawn: its column's width.
func (m *Model) bodyW(v view) int { return m.colRect(m.colOf(v)).w }

// mouseCol is the mouse's column in view v's rows, as clicks count it.
func (m *Model) mouseCol(v view) int { return m.mouseX - m.colRect(m.colOf(v)).x }

// actionSegs draws row r's hover buttons, the one under the mouse raised and
// its tip noted.
func (s *scmView) actionSegs(m *Model, r scmRow, w int) []seg {
	acts, mx := s.actions(r, w), m.mouseCol(viewGit)
	if a, ok := hit(acts, mx); ok {
		m.tip = a.tip
	}

	return drawActions(acts, mx)
}

// drawActions draws hover buttons acts, the one under column mx raised.
func drawActions(acts []rowAction, mx int) []seg {
	var out []seg

	for _, a := range acts {
		label := a.label()
		if mx >= a.x && mx < a.x+a.w {
			out = append(out, sgOwn(label, rowButtonHot()))

			continue
		}

		out = append(out, sg(label, plain))
	}

	return out
}

// stageTracked is the Changes section's +. `git add -u` would also record
// unmerged paths as resolved, so with conflicts the section's own paths go.
func (s *scmView) stageTracked(root string) func(*Model) tea.Cmd {
	return func(*Model) tea.Cmd {
		st := s.status[root]
		if len(st.Conflicts) == 0 {
			return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.StageTracked(root)} })
		}

		tracked, _ := splitUntracked(st.Changes)
		ps := paths(tracked)

		return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.StageFiles(root, ps)} })
	}
}

// stageAll is Stage All: like VS Code's it leaves Merge Changes alone.
func (s *scmView) stageAll(root string) tea.Cmd {
	st := s.status[root]
	if len(st.Conflicts) == 0 {
		return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.StageAll(root)} })
	}

	ps := paths(st.Changes)

	return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.StageFiles(root, ps)} })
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
func (s *scmView) stageConflicts(_ *Model, root, dir string) tea.Cmd {
	uu, all := conflictPaths(s.status[root], dir)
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
	return func(*Model) tea.Cmd {
		paths := untrackedPaths(s.status[root])
		if len(paths) == 0 {
			return flash("no untracked files", false)
		}

		return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.StageFiles(root, paths)} })
	}
}

// treeRows groups entries by directory like VS Code's tree view, compacting
// single-child directory chains ("src/pkg") into one row. A directory row
// carries the letter of its first file in path order, which colours its dot
// as VS Code's bubbled decoration does.
func treeRows(root, section string, entries []git.Entry, closed map[string]bool) []scmRow {
	byPath := make(map[string]git.Entry, len(entries))

	paths := make([]string, len(entries))
	for i, e := range entries {
		byPath[e.Path], paths[i] = e, e.Path
	}

	sorted := slices.Sorted(slices.Values(paths))
	first := func(dir string) byte {
		i, _ := slices.BinarySearch(sorted, dir+"/")
		if i == len(sorted) || !strings.HasPrefix(sorted[i], dir+"/") {
			return 0
		}

		return byPath[sorted[i]].Letter
	}

	var (
		out  []scmRow
		walk func(t *ptree, dir string, depth int)
	)

	walk = func(t *ptree, dir string, depth int) {
		for _, name := range t.dirNames() {
			child, label, p := t.dirs[name], name, path.Join(dir, name)
			for len(child.files) == 0 && len(child.dirs) == 1 {
				for n, c := range child.dirs {
					label, p, child = label+"/"+n, path.Join(p, n), c
				}
			}

			out = append(out, scmRow{kind: rowDir, root: root, title: section, entry: git.Entry{Letter: first(p)}, text: label, path: p, depth: depth})
			if !closed[sectionKey(root, section)+"/"+p] {
				walk(child, p, depth+1)
			}
		}

		for _, f := range t.sortedFiles() {
			out = append(out, scmRow{kind: rowFile, root: root, title: section, entry: byPath[f], depth: depth})
		}
	}
	walk(buildTree(paths), "", 0)

	return out
}

func (s *scmView) paneH(m *Model) int { return m.bodyH(viewGit) }

// nearest is the closest selectable row from t, looking in direction dir first.
func (s *scmView) nearest(t, dir int) int {
	for _, d := range []int{dir, -dir} {
		for j := t; j >= 0 && j < len(s.rows); j += d {
			if !s.rows[j].widget() {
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
// scrolled down: the head of the repository the first shown row is in
// (message box, the action button and the gaps between) and the header of its
// section, as VS Code's sticky scroll pins a tree's parents. The rows beneath
// scroll on unseen, so scrolling by one hides exactly one row.
// ponytail: tree folders do not stick; several repositories hand over with a
// jump when the next one's own rows reach the top.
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
// head rows and, for a change, its section header.
func (s *scmView) ancestors(c int) []int {
	r := s.rows[c]

	first := c
	for first > 0 && s.rows[first-1].root == r.root {
		first--
	}

	var out []int
	for i := first; i < c && s.rows[i].kind != rowSection && (s.rows[i].kind == rowRepo || s.rows[i].kind == rowGap || s.rows[i].widget()); i++ {
		out = append(out, i)
	}

	if r.kind == rowFile || r.kind == rowDir {
		for i := c - 1; i >= first; i-- {
			if s.rows[i].kind == rowSection {
				out = append(out, i)
				break
			}
		}
	}

	return out
}

// spans reports the rows drawn edge to edge: the message box, the buttons and
// the gaps between them, which the scrollbar never runs beside.
// buttonOf is the action button row i belongs to: i itself, or a blank row
// right above or below it, where the button draws its taller edges. -1 when
// i is not part of a button: the row between the message box and the button
// is the box's frame.
func (s *scmView) buttonOf(i int) int {
	for _, j := range []int{i, i + 1, i - 1} {
		if j == i+1 && i > 0 && s.rows[i-1].kind == rowMsg {
			continue
		}

		if j >= 0 && j < len(s.rows) && s.rows[j].kind == rowCommit && (j == i || s.rows[i].kind == rowGap) {
			return j
		}
	}

	return -1
}

func (s *scmView) spans(i int) bool { return s.rows[i].widget() || s.rows[i].kind == rowGap }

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
		m.modal = msg.menu
	case stageMsg:
		return msg.run(m)
	case scmMsg:
		s.busy, s.busyRoot = "", ""

		var switched tea.Cmd
		if msg.worktree != "" && m.workspace(msg.worktree) != nil {
			switched = m.switchWorkspace(msg.worktree)
			msg.text = "opened the worktree of " + filepath.Base(msg.worktree)
		}

		if msg.clear && msg.root == s.root() {
			s.input.Reset()
		}

		s.fit(m)

		switch {
		case msg.err != nil:
			m.flash(msg.err.Error(), true)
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

		return tea.Batch(switched, publish, m.refreshGit(), s.saveDraft(m), m.pv.reloadIfLive(m))
	}

	return nil
}

func (s *scmView) lines(m *Model, w, h int) []string {
	if len(s.repos) == 0 {
		return []string{row(w, nil, []seg{sg(" No git repository in this workspace", dim)})}
	}

	s.guides = activeGuide(len(s.rows), s.sel, func(i int) int { return s.rows[i].level() })
	hover, n := m.hoverRow(viewGit), len(s.rows)
	l := list{sel: s.sel, top: s.top, bar: m.barState("list:git:")}
	l.clamp(n, h)
	s.top = l.top
	pin := s.pinned(l.top, h)
	bar := n > h && w > 1

	s.hovRow = -1
	if hover >= 0 && hover < h && l.top+hover < n {
		s.hovRow = l.top + hover
		if hover < len(pin) {
			s.hovRow = pin[hover]
		}
	}

	return l.renderBar(w, h, n, s.skip(h), func(i, rw int) string { // the scrollbar runs beside the changes only
		r := i
		if y := i - l.top; y < len(pin) {
			r = pin[y]
		}

		if bar && rw == w && !s.spans(r) { // the section header keeps its count over the files' letters
			return s.renderRow(m, r, w-1, i-l.top == hover) + " "
		}

		return s.renderRow(m, r, rw, i-l.top == hover)
	})
}

// skip is how many pinned rows the scrollbar leaves above it.
func (s *scmView) skip(h int) int { return len(s.pinned(max(s.top, 1), h)) }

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

func (s *scmView) renderRow(m *Model, i, w int, hovered bool) string {
	r := s.rows[i]
	switch r.kind {
	case rowMsg:
		return s.messageRow(m, r.root, r.line, w)
	case rowGap, rowCommit:
		b := s.buttonOf(i)
		if b < 0 {
			return s.frameRow(i, w)
		}

		edge := map[int]string{b - 1: "▁", b: "", b + 1: "▔"}[i]

		return s.commitRow(m, r.root, w, s.hovRow >= 0 && s.buttonOf(s.hovRow) == b, m.mouseCol(viewGit), edge)
	}

	bg, base := m.rowColors(viewGit, i == s.sel && !s.input.Focused(), hovered)

	lead := append([]seg{sg(" ", plain)}, s.guides.at(i, r.level())...)

	switch r.kind {
	case rowRepo:
		st := s.status[r.root]

		name := base.Bold(true)
		if r.root != s.root() {
			name = name.Foreground(pal.descFg)
		}

		branch := icBranch.s() + " " + headLabel(st)
		if st.Ahead+st.Behind > 0 {
			branch += " " + fmt.Sprintf("%d↑ %d↓", st.Ahead, st.Behind)
		}

		return row(w, bg, []seg{sg(" "+chevron(!s.closed[r.root]), base.Bold(true)), iconSeg("", true, false), sg(filepath.Base(r.root), name)},
			sg(" "+branch, dim), sg(" ⇅ ✓ ", dim))

	case rowSection:
		if bg == nil {
			bg = pal.sectionBg
		}

		var right []seg
		if hovered {
			right = s.actionSegs(m, r, w)
		}

		right = append(right, badge(r.text), sg(" ", plain))

		return row(w, bg, []seg{sg(" "+chevron(!s.closed[sectionKey(r.root, r.title)]), base.Bold(true)), sg(r.title, base.Bold(true))}, right...)

	case rowDir:
		open := !s.closed[sectionKey(r.root, r.title)+"/"+r.path]

		var right []seg
		if hovered {
			right = s.actionSegs(m, r, w)
		}

		right = append(right, sg(" ● ", base.Foreground(statusColor(r.entry.Letter))))

		return row(w, bg, append(lead, sg(chevron(open), dim), iconSeg(path.Base(r.path), true, open), sg(r.text, base)), right...)

	case rowFile:
		name, dir := path.Base(r.entry.Path), path.Dir(r.entry.Path)
		if dir == "." || m.st.Settings.GitTree {
			dir = ""
		}

		c := statusColor(r.entry.Letter)
		nameSt := base // only the letter carries the status colour, as in VS Code

		switch r.entry.XY {
		case "", "UU", "AA", "AU", "UA":
			if r.entry.Letter == 'D' {
				nameSt = nameSt.Strikethrough(true)
			}

		default: // deleted on one side or both
			nameSt = nameSt.Strikethrough(true)
		}

		if r.entry.XY != "" && !m.st.Settings.GitTree {
			// VS Code's tooltip ("Conflict: Both Modified"), dimmed after the path.
			dir = strings.TrimSpace(dir + " · " + git.ConflictText(r.entry.XY))
		}

		var right []seg
		if hovered {
			right = s.actionSegs(m, r, w)
		}

		if pc, pn := m.probDecoFor(filepath.Join(r.root, r.entry.Path)); pc != nil && pn != "" { // its problems, as Explorer shows them
			nameSt = nameSt.Foreground(pc)
			right = append(right, sg(" "+pn, base.Foreground(pc)))
		}

		right = append(right, sg(" "+string(r.entry.Letter)+" ", base.Foreground(c)))

		return row(w, bg, append(lead, sg("  ", plain), iconSeg(name, false, false), sg(name, nameSt), sg(" "+dir, dim)), right...) // a chevron's cells, blank: VS Code's twistie
	}

	return ""
}

// commitPlaceholder is the message box's hint: during a merge or
// cherry-pick the message git prepared, which Continue commits when the box
// is left empty, as VS Code fills it in; otherwise how to commit.
func commitPlaceholder(st git.Status, width int) string {
	if first, _, _ := strings.Cut(st.MergeMsg, "\n"); first != "" {
		return ansi.Truncate(first, width, "…")
	}

	for _, t := range []string{`Message (⏎ to commit on "` + st.Branch + `")`, "Message (⏎ to commit)", "Message"} {
		if ansi.StringWidth(t) <= width {
			return t
		}
	}

	return ""
}

// edge is the message box border: VS Code's input border, on focus a shade
// off the accent, as Dark's translucent focusBorder.
func (s *scmView) edge(root string) lipgloss.Style {
	if root == s.root() && s.input.Focused() {
		return fg(pal.sashHover)
	}

	return fg(pal.inputBorder)
}

// frameRow is gap row i: the message box's frame when the box is right
// below (▁) or above (▔) it, blank otherwise.
func (s *scmView) frameRow(i, w int) string {
	switch {
	case i+1 < len(s.rows) && s.rows[i+1].kind == rowMsg:
		return frameLine(w, "▁", s.edge(s.rows[i].root))
	case i > 0 && s.rows[i-1].kind == rowMsg:
		return frameLine(w, "▔", s.edge(s.rows[i].root))
	}

	return blank(w)
}

// messageRow is line of a repository's message box like VS Code's input:
// a tinted field between thin edges, inset one column.
func (s *scmView) messageRow(m *Model, root string, line, w int) string {
	active := root == s.root()
	box := lipgloss.NewStyle().Background(pal.inputBg)
	edge := s.edge(root).Background(pal.inputBg)

	field := w - 6 // the text gets a space either side
	if field < 1 {
		return blank(w)
	}

	st := s.status[root]

	var text string

	switch {
	case active:
		s.styleInput(m.dark)
		s.input.Placeholder = commitPlaceholder(st, field)
		s.input.SetWidth(field)

		lines := strings.Split(s.input.View(), "\n")
		if line < len(lines) {
			text = realCaret(lines[line])
		}

	case m.st.Drafts[root] != "":
		first, _, more := strings.Cut(m.st.Drafts[root], "\n")
		if more {
			first += " …"
		}

		text = box.Render(ansi.Truncate(first, field, "…"))

	default:
		text = dim.Italic(true).Background(pal.inputBg).Render(commitPlaceholder(st, field))
	}

	if pad := field - ansi.StringWidth(text); pad > 0 {
		text += box.Render(blank(pad))
	} else {
		text = ansi.Truncate(text, field, "")
	}

	return " " + edge.Render("▏") + box.Render(" ") + text + box.Render(" ") + edge.Render("▕") + " "
}

// Actions of the button under the message box, VS Code's SCM action button.
const (
	actCommit  = "commit"
	actPublish = "publish"
	actSync    = "sync"
)

// action picks what the button under the message box does, in VS Code's
// order: Commit while there is anything to commit or an operation to
// continue, else Publish Branch without an upstream, else Sync Changes when
// the branch is ahead or behind, else a Commit that has nothing to do.
func (s *scmView) action(root string) string {
	st := s.status[root]
	if act := map[string]string{"publishing": actPublish, "syncing": actSync}[s.busy]; act != "" && s.busyRoot == root {
		return act
	}

	switch {
	case st.Op != "" || len(st.Staged)+len(st.Changes)+len(st.Conflicts) > 0:
		return actCommit
	case st.Branch != "" && st.Upstream == "":
		return actPublish
	case st.Upstream != "" && st.Ahead+st.Behind > 0:
		return actSync
	}

	return actCommit
}

// commitRow is VS Code's action button, inset like the message box: the
// split ✓ Commit with a separator and the ∨ menu, or Publish Branch / Sync
// Changes once nothing is left to commit. The hovered half of the button
// darkens, the label or the ∨ at mouse column mx; an inactive repository's
// button, or a Commit with nothing staged, is muted. A non-empty edge
// draws the blank row above (▁) or below (▔) the button as a sliver of its
// colors, so it stands a few pixels taller than one cell.
func (s *scmView) commitRow(m *Model, root string, w int, hovered bool, mx int, edge string) string {
	st, act, busy := s.status[root], s.action(root), s.ownBusy(root)

	var text string

	switch {
	case act == actPublish && busy:
		text = icPublish.s() + " Publishing…"
	case act == actPublish:
		text = icPublish.s() + " Publish Branch"
	case act == actSync && busy:
		text = icSync.s() + " Syncing…"
	case act == actSync:
		text = icSync.s() + " Sync Changes"
		if st.Behind > 0 {
			text += " " + strconv.Itoa(st.Behind) + "↓"
		}

		if st.Ahead > 0 {
			text += " " + strconv.Itoa(st.Ahead) + "↑"
		}

	case st.Op != "" && busy:
		text = "Continuing…"
	case st.Op != "":
		text = icCheck.s() + " Continue" // VS Code's button while a merge or rebase waits
	case busy && s.busy == "committing":
		text = "Committing…"
	default:
		text = icCheck.s() + " Commit"
	}

	bgc, fgc, sep := pal.buttonBg, pal.buttonFg, pal.buttonSep
	muted := root != s.root() || s.unstaged(root)

	if muted {
		bgc, fgc, sep = pal.mutedButtonBg, pal.mutedButtonFg, pal.mutedButtonFg
	}

	style := lipgloss.NewStyle().Background(bgc).Foreground(fgc)
	onMenu := act == actCommit && w >= 12 && mx >= w-4 && mx < w-1 // click's hit box
	label, menu := style, style

	switch {
	case !hovered || muted:
	case onMenu:
		menu = menu.Background(pal.buttonHoverBg)
	default:
		label = label.Background(pal.buttonHoverBg)
	}

	if hovered && onMenu && edge == "" { // muted too: its menu still opens
		m.tip = "More Actions…"
	}

	// part is n cells of the button in style st: its text, or on an edge row
	// the sliver in the button's color.
	part := func(st lipgloss.Style, n int, str string) string {
		if edge != "" {
			return lipgloss.NewStyle().Foreground(st.GetBackground()).Render(strings.Repeat(edge, n))
		}

		return st.Render(str)
	}

	// face is the label centred in n cells.
	face := func(n int) string { return part(label, n, center(text, n)) }

	if w < 12 {
		return face(w)
	}

	if act != actCommit { // Publish and Sync have no menu, as in VS Code
		return " " + face(w-2) + " "
	}

	bar := menu.Foreground(sep).Render("▏") // on the ∨'s left edge, where its hover starts
	if edge != "" {
		bar = part(menu, 1, "")
	}

	return " " + face(w-5) + bar + part(menu, 2, icChevron.s()+" ") + " "
}

// unstaged reports whether root's button is a Commit with nothing staged:
// it is muted and a click on its label does nothing.
func (s *scmView) unstaged(root string) bool {
	st := s.status[root]

	return s.action(root) == actCommit && st.Op == "" && len(st.Staged) == 0
}

// ownBusy reports the action button's own work running in root: a commit
// (a merge's Continue too), a publish or a sync. Staging, a checkout or a
// message being written leave the button as it is.
func (s *scmView) ownBusy(root string) bool {
	return s.busyRoot == root && slices.Contains([]string{"committing", "publishing", "syncing"}, s.busy)
}

// press runs the action button of the active repository.
func (s *scmView) press(m *Model) tea.Cmd {
	switch s.action(s.root()) {
	case actPublish:
		return s.publish(m)
	case actSync:
		return s.sync(m)
	}

	return s.commit(m)
}

func (s *scmView) toggleTree(m *Model) tea.Cmd {
	return m.setSettings(map[string]any{"git_tree": !m.st.Settings.GitTree})
}

// collapseAll folds every tree directory, or every section in list mode.
func (s *scmView) collapseAll(m *Model) tea.Cmd {
	for _, r := range s.rows {
		switch {
		case r.kind == rowDir:
			s.closed[sectionKey(r.root, r.title)+"/"+r.path] = true
		case r.kind == rowSection && !m.st.Settings.GitTree:
			s.closed[sectionKey(r.root, r.title)] = true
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

func (s *scmView) commit(_ *Model) tea.Cmd { return s.commitWith(false, false) }

// commitWith commits the active repository's message, optionally amending
// the last commit or syncing afterwards.
func (s *scmView) commitWith(amend, sync bool) tea.Cmd {
	root, msg := s.root(), strings.TrimSpace(s.input.Value())

	st := s.status[root]
	switch {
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

	s.input.Blur()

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

			if err := git.Publish(root, rs[0].Name, ""); err != nil {
				return scmMsg{err: err, clear: true}
			}

			return scmMsg{text: text + " and published to " + rs[0].Name, clear: true}
		}

		if sync {
			if err := git.Sync(root); err != nil {
				return scmMsg{err: err, clear: true}
			}

			text += " and synced"
		}

		return scmMsg{text: text, clear: true}
	})
}

// commitMenu opens the Commit button's ∨ menu at x, y.
func (s *scmView) commitMenu(m *Model, x, y int) {
	m.modal = newMenu("", x, y,
		item{label: "Commit", hint: "C", run: s.commit},
		item{label: "Commit & Sync", run: func(*Model) tea.Cmd { return s.commitWith(false, true) }},
		item{label: "Commit (Amend)", run: func(*Model) tea.Cmd { return s.commitWith(true, false) }})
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
// are picked from (or a new one added), and without any the branch can go to
// a new GitHub repository through gh, as the GitHub extension offers.
func (s *scmView) publish(_ *Model) tea.Cmd {
	root := s.root()
	if root == "" {
		return flash("no git repository in this workspace", true)
	}

	if s.busy != "" {
		return nil
	}

	return func() tea.Msg {
		rs, err := git.Remotes(root)

		msg := remotesMsg{root: root, remotes: rs, err: err}
		if err == nil && len(rs) == 0 && git.HasGH() {
			msg.gh, msg.login = true, git.GHLogin()
		}

		return msg
	}
}

func (s *scmView) onRemotes(m *Model, msg remotesMsg) tea.Cmd {
	root, branch := msg.root, s.status[msg.root].Branch
	switch {
	case msg.err != nil:
		return flash(msg.err.Error(), true)
	case len(msg.remotes) == 1:
		return s.publishTo(root, msg.remotes[0].Name, "")
	case len(msg.remotes) == 0 && !msg.gh:
		return flash("your repository has no remotes configured to publish to (gh would publish to GitHub)", true)
	case len(msg.remotes) == 0:
		s.githubPicker(m, root, msg.login)
		return nil
	}

	items := make([]item, 0, len(msg.remotes)+1)
	for _, r := range msg.remotes {
		items = append(items, item{label: r.Name, hint: r.URL, run: func(_ *Model) tea.Cmd { return s.publishTo(root, r.Name, "") }})
	}

	items = append(items, item{label: icAdd.s() + " Add a new remote…", always: true, run: func(m *Model) tea.Cmd {
		return s.addRemote(m, root, branch)
	}})
	m.modal = newPicker(fmt.Sprintf("Pick a remote to publish the branch %q to", branch), items)

	return nil
}

func (s *scmView) publishTo(root, remote, url string) tea.Cmd {
	return s.run(root, "publishing", func(root string) scmMsg {
		return scmMsg{text: "published to " + remote, err: git.Publish(root, remote, url)}
	})
}

// addRemote asks for the URL and then the name, VS Code's Add Remote, and
// publishes branch to it.
func (s *scmView) addRemote(m *Model, root, branch string) tea.Cmd {
	m.modal = newPrompt("Remote URL", "", func(m *Model, url string) tea.Cmd {
		if url == "" {
			return nil
		}

		m.modal = newPrompt(fmt.Sprintf("Remote name to publish the branch %q to", branch), "", func(_ *Model, name string) tea.Cmd {
			if name == "" {
				return nil
			}

			return s.publishTo(root, name, url)
		})

		return nil
	})

	return nil
}

var repoNameRe = regexp.MustCompile(`[^a-zA-Z0-9_.]`)

// githubPicker is the GitHub extension's Publish to GitHub: the repository
// name is typed into the picker, prefilled with the folder's, and the two
// items pick its visibility.
func (s *scmView) githubPicker(m *Model, root, login string) {
	md := newPicker("Repository name to publish to GitHub", nil)
	md.input.SetValue(filepath.Base(root))
	md.input.CursorEnd()

	detail := "github.com"
	if login != "" {
		detail += "/" + login
	}

	pick := func(private bool) func(*Model) tea.Cmd {
		return func(m *Model) tea.Cmd {
			name := repoNameRe.ReplaceAllString(strings.TrimSpace(md.input.Value()), "-")
			if name == "" {
				m.modal = md
				return nil
			}

			return s.run(root, "publishing", func(root string) scmMsg {
				return scmMsg{text: "published to " + detail + "/" + name, err: git.PublishGitHub(root, name, private)}
			})
		}
	}
	md.items = []item{
		{label: "Publish to GitHub private repository", hint: detail, always: true, run: pick(true)},
		{label: "Publish to GitHub public repository", hint: detail, always: true, run: pick(false)},
	}
	md.refilter()
	m.modal = md
}

func (s *scmView) selected() *scmRow {
	if s.sel >= 0 && s.sel < len(s.rows) {
		return &s.rows[s.sel]
	}

	return nil
}

func (s *scmView) inputKey(m *Model, k tea.KeyPressMsg) tea.Cmd {
	switch k.String() {
	case "enter":
		return s.commit(m)
	case "esc", "tab":
		s.input.Blur()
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
	for i, r := range s.rows {
		if r.kind == rowMsg && r.root == s.root() {
			s.snap(m, i)
		}
	}

	return s.input.Focus()
}

func (s *scmView) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	r := s.selected()
	page := max(s.paneH(m), 1)

	switch k.String() {
	case "up", "k":
		return s.move(m, -1)
	case "down", "j":
		return s.move(m, 1)
	case "g", "home":
		return s.move(m, -len(s.rows))
	case "G", "end":
		return s.move(m, len(s.rows))
	case "pgup":
		return s.move(m, -page)
	case "pgdown":
		return s.move(m, page)
	case "t":
		return s.toggleTree(m)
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
		return s.stageAll(s.root())
	case "u":
		return s.run(s.root(), "unstaging", func(root string) scmMsg { return scmMsg{err: git.UnstageAll(root)} })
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
	case "o":
		if r != nil && r.kind == rowFile {
			return m.openDiff(r.root, r.entry, true)
		}

	case "B":
		return s.branchPicker(m)
	case "H":
		return s.commitPicker(m)
	case "O":
		if r != nil && r.kind == rowFile {
			return m.openFile(filepath.Join(r.root, r.entry.Path), false)
		}

	case "d": // the row's own discard button, wherever it has one
		if r != nil {
			for _, a := range s.actions(*r, 0) {
				if a.g == icDiscard {
					return a.run(m)
				}
			}
		}

	case "m":
		return s.menu(m, 0, m.bodyH(viewGit)/2)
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
	case cur == "" || cur == "HEAD (no branch)": // git status' detached HEAD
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

// commitPicker lists the commits on HEAD, over them on a branch the whole of
// it; ⏎ shows the diff. It opens on the one shown, so H ↓ ⏎ goes on to the
// next.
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
				return m.setPreview(preview{kind: pvShow, root: root, rev: l.Range, name: name, transient: true})
			},
		})
	}

	add := func(cs []git.LogCommit, group string) {
		for _, c := range cs {
			items = append(items, item{
				label: c.Short + "  " + c.Subject, hint: shortAgo(c.When, time.Now()), group: group,
				lead: shown != "" && strings.HasPrefix(c.Hash, shown),
				run:  func(m *Model) tea.Cmd { return m.openShow(root, c.Short) },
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

func (s *scmView) onRefs(m *Model, msg refsMsg) tea.Cmd {
	if msg.err != nil {
		return flash(msg.err.Error(), true)
	}

	msg.pick(m, msg.root, msg.refs)

	return nil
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

func (s *scmView) confirmDiscard(m *Model, root string, e git.Entry) tea.Cmd {
	m.modal = newDialog("Discard changes in "+e.Path+"?",
		item{label: "Discard", run: func(_ *Model) tea.Cmd {
			return s.run(root, "discarding", func(root string) scmMsg {
				return scmMsg{text: "discarded " + e.Path, err: git.Discard(root, e)}
			})
		}},
		cancelItem())

	return nil
}

// confirmDeleteUntracked is VS Code's Discard All Untracked Changes, for the
// section or, dir set, one of its folders. Untracked files are in no commit,
// so the dialog says they go for good.
func (s *scmView) confirmDeleteUntracked(m *Model, root, dir string) tea.Cmd {
	var paths []string

	for _, p := range untrackedPaths(s.status[root]) {
		if dir == "" || p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/") {
			paths = append(paths, p)
		}
	}

	if len(paths) == 0 {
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

// items are the Source Control commands for the selection.
func (s *scmView) items(m *Model) []item {
	r := s.selected()

	var items []item

	// group starts a new part of the menu, after a separator.
	group := func(its ...item) {
		if len(items) > 0 {
			items = append(items, separator())
		}

		items = append(items, its...)
	}

	if r != nil && r.kind == rowFile {
		e, root, row := r.entry, r.root, *r

		group(item{label: "Open Changes", hint: "o", run: func(m *Model) tea.Cmd { return m.openDiff(root, e, false) }},
			item{label: "Open File", hint: "O", run: func(m *Model) tea.Cmd { return m.openFile(filepath.Join(root, e.Path), false) }})

		switch {
		case e.Letter == '!':
			items = append(items, item{label: "Stage", hint: "⏎", run: func(m *Model) tea.Cmd { return s.stageConflict(m, root, e) }})
		case e.Staged:
			items = append(items, item{label: "Unstage", hint: "⏎", run: func(m *Model) tea.Cmd { return s.activate(m, &row, false) }})
		default:
			items = append(items, item{label: "Stage", hint: "⏎", run: func(m *Model) tea.Cmd { return s.activate(m, &row, false) }},
				item{label: "Discard Changes…", hint: "d", run: func(m *Model) tea.Cmd { return s.confirmDiscard(m, root, e) }})
		}

		if e.Letter != 'D' {
			items = append(items, item{label: "Edit in $EDITOR", run: func(m *Model) tea.Cmd { return m.edit(filepath.Join(root, e.Path)) }})
		}
	}

	if r != nil && r.kind == rowDir {
		dir, root := git.Entry{Path: r.path}, r.root
		switch r.title {
		case "Merge Changes":
			group(item{label: "Stage Folder", run: func(m *Model) tea.Cmd { return s.stageConflicts(m, root, dir.Path) }})
		case "Staged Changes":
			group(item{label: "Unstage Folder", run: func(_ *Model) tea.Cmd {
				return s.run(root, "unstaging", func(root string) scmMsg { return scmMsg{err: git.Unstage(root, dir)} })
			}})

		default:
			group(item{label: "Stage Folder", run: func(_ *Model) tea.Cmd {
				return s.run(root, "staging", func(root string) scmMsg { return scmMsg{err: git.Stage(root, dir)} })
			}})
		}
	}

	mode := "View as Tree"
	if m.st.Settings.GitTree {
		mode = "View as List"
	}

	group(item{label: "Commit", hint: "C", run: s.commit},
		item{label: "Commit & Sync", run: func(*Model) tea.Cmd { return s.commitWith(false, true) }},
		item{label: "Commit (Amend)", run: func(*Model) tea.Cmd { return s.commitWith(true, false) }})
	group(item{label: "Stage All", hint: "a", run: func(m *Model) tea.Cmd { return s.key(m, tea.KeyPressMsg{Code: 'a', Text: "a"}) }},
		item{label: "Unstage All", hint: "u", run: func(m *Model) tea.Cmd { return s.key(m, tea.KeyPressMsg{Code: 'u', Text: "u"}) }},
		item{label: "Stage Untracked", hint: "U", run: func(m *Model) tea.Cmd { return s.stageUntracked(s.root())(m) }},
		item{label: "Stage All Merge Changes", run: func(m *Model) tea.Cmd { return s.stageConflicts(m, s.root(), "") }})
	group(item{label: "Sync", hint: "S", run: s.sync},
		item{label: "Publish Branch", run: s.publish})
	group(item{label: "Show Commits", hint: "H", run: s.commitPicker})
	group(item{label: "Checkout to…", hint: "B", run: s.branchPicker},
		item{label: "Checkout to (Detached)…", run: s.detachPicker},
		item{label: "Merge Branch…", run: s.mergePicker},
		item{label: "Create Branch…", run: s.newBranch},
		item{label: "Create Branch From…", run: s.branchFromPicker},
		item{label: "Rename Branch…", run: s.renameBranch},
		item{label: "Delete Branch…", run: s.deletePicker})

	if root := s.root(); s.status[root].Op == "merge" { // VS Code's gitMergeInProgress
		items = append(items, item{label: "Abort Merge", run: func(*Model) tea.Cmd {
			return s.run(root, "aborting the merge", func(root string) scmMsg { return scmMsg{text: "merge aborted", err: git.MergeAbort(root)} })
		}})
	}

	group(item{label: mode, hint: "t", run: s.toggleTree},
		item{label: "Collapse All", run: s.collapseAll})

	return items
}

// menu is the selected row's context menu.
func (s *scmView) menu(m *Model, x, y int) tea.Cmd {
	return m.menuOf(s.items(m), x, y)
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
		if s.rows[i].widget() {
			return nil
		}

		s.sel = i

		return tea.Batch(s.setRepo(m, s.rows[i].root), s.menu(m, mo.X, mo.Y))
	}

	w := m.bodyW(viewGit)
	if n > h && w > 1 && (y >= s.skip(h) || !s.spans(i)) {
		w-- // the scrollbar takes the last column, except beside the message box and buttons
	}

	return s.click(m, i, x, w, mo)
}

// click handles a left click on row i at column x of a row w cells wide.
func (s *scmView) click(m *Model, i, x, w int, mo tea.Mouse) tea.Cmd {
	if b := s.buttonOf(i); b >= 0 {
		i = b // the button's taller edges are the button
	}

	r := s.rows[i]
	if a, ok := hit(s.actions(r, w), x); ok {
		s.sel = i
		s.input.Blur()

		return tea.Batch(s.setRepo(m, r.root), a.run(m))
	}

	switch r.kind {
	case rowRepo:
		cmd := s.setRepo(m, r.root)

		switch {
		case x < 3:
			s.closed[r.root] = !s.closed[r.root]
			s.build(m)

		case x >= w-3:
			return tea.Batch(cmd, s.commit(m))
		case x >= w-5:
			return tea.Batch(cmd, s.sync(m))
		}

		return cmd

	case rowMsg:
		cmd := s.setRepo(m, r.root)
		// A press places the cursor and starts a selection a drag extends;
		// the text starts after " ▏ ".
		if mo.Button == tea.MouseLeft {
			s.input.BeginSelection(x-3, r.line)
			m.drag = &drag{kind: dragMsgSel, x0: mo.X - x + 3, y0: mo.Y - r.line}
		}

		return tea.Batch(cmd, s.input.Focus())

	case rowCommit:
		cmd := s.setRepo(m, r.root)
		if x >= w-4 && x < w-1 && s.action(r.root) == actCommit {
			s.commitMenu(m, mo.X, mo.Y)
			return cmd
		}

		if s.unstaged(r.root) {
			return cmd
		}

		return tea.Batch(cmd, s.press(m))

	case rowGap:
		return nil
	}

	s.sel = i
	s.input.Blur()
	cmd := s.setRepo(m, s.rows[i].root)

	cmd = tea.Batch(cmd, s.activate(m, &s.rows[i], true))
	if m.clicks.double(mo.X, mo.Y) && s.rows[i].kind == rowFile {
		m.pin()
	}

	return cmd
}
