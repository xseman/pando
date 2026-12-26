package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/proto"
)

// addProject adds a project whose only worktree is its own checkout on
// branch, with sessions ids in it.
func addProject(t *testing.T, m *Model, branch string, ids ...string) string {
	t.Helper()

	p := t.TempDir()
	m.st.Projects = append(m.st.Projects, p)
	m.wss = append(m.wss, proto.Workspace{Path: p, Project: p, Branch: branch, Main: true})

	for _, id := range ids {
		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: id, Workspace: p, Agent: "codex"}, Status: "idle"})
	}

	return p
}

// openMore unfolds the projects not on top.
func openMore(m *Model) { m.ag.opened = map[string]bool{moreKey(""): true} }

// leaveList is Sessions a moment later, its order not held.
func leaveList(m *Model) { m.ag.kept, m.ag.before.at = nil, time.Time{} }

// TestSpacesMergedCheckout shows a project's own checkout on the project's
// heading: its sessions sit straight under it, its menu is the checkout's and
// the project's, n asks only for the harness, a click on the branch or the
// name switches to it, before the name folds it. A linked worktree with a
// session gets a row of its own, the checkout stays on the heading.
func TestSpacesMergedCheckout(t *testing.T) {
	m := testModel(t)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	other := addProject(t, m, "dev", "s2")
	showView(m, viewAgents)

	rows := m.ag.rows(m)
	if slices.ContainsFunc(rows, func(r agRow) bool { return r.kind == agWorkspace }) || !rows[0].merged() || rows[1].s.ID != "s1" {
		t.Fatalf("no checkout rows, the sessions under the heading: %+v", rows)
	}

	o := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == other })
	heading := ansi.Strip(m.ag.lines(m, 40, m.bodyH(viewAgents))[o])

	if !strings.HasPrefix(heading, " ● "+filepath.Base(other)+" ") || !strings.HasSuffix(heading, " ⌂ dev ") {
		t.Fatalf("the heading carries its branch at its right end: %q", heading)
	}

	m.ag.l.sel = o

	var menu []string

	for _, it := range m.ag.items(m) {
		if slices.Contains([]string{"New Session…", "Resume Session…", "New Worktree…", "Pin Project"}, it.label) {
			menu = append(menu, it.label+" "+it.hint)
		}
	}

	if want := []string{"New Session… n", "Resume Session… ", "New Worktree… w", "Pin Project p"}; !slices.Equal(menu, want) {
		t.Fatalf("the heading's menu: %q want %q", menu, want)
	}

	m.ag.l.sel = 0
	press(m, "n")

	if m.modal == nil || m.modal.title != "New session in "+filepath.Base(m.ws) {
		t.Fatalf("n on the heading asks only for the harness: %+v", m.modal)
	}

	m.modal = nil
	x, y := at(t, m, "⌂ dev")
	click(m, x+2, y, tea.MouseLeft)

	if m.ws != other || m.ag.collapsed[other] {
		t.Fatalf("a click on the branch switches to it, folding nothing: ws %q", m.ws)
	}

	m.ag.l.sel = 0
	press(m, "enter")

	if m.ws != m.wss[0].Path || m.ag.collapsed[m.wss[0].Project] {
		t.Fatalf("enter on the heading switches to its checkout, as its row's did: ws %q", m.ws)
	}

	click(m, m.sideRect().x+3, m.bodyTop(viewAgents)+o, tea.MouseLeft)

	if m.ws != other || m.ag.collapsed[other] {
		t.Fatalf("a click on the name switches to its checkout, as enter, folding nothing: ws %q", m.ws)
	}

	click(m, m.sideRect().x+2, m.bodyTop(viewAgents)+o, tea.MouseLeft)

	if !m.ag.collapsed[other] || slices.ContainsFunc(m.ag.rows(m), func(r agRow) bool { return r.project == other && r.merged() }) {
		t.Fatal("a click before the name folds it, the branch with it")
	}

	m.wss = append(m.wss, proto.Workspace{Path: t.TempDir(), Project: m.wss[0].Project, Branch: "feat"})
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "s3", Workspace: m.wss[len(m.wss)-1].Path, Agent: "codex"}, Status: "idle"})

	feat := m.wss[len(m.wss)-1].Path
	rows = m.ag.rows(m)

	if !rows[0].shows(m.wss[0].Path) || rows[1].s.ID != "s1" || rows[2].kind != agWorkspace || rows[2].ws.Path != feat || rows[3].s.ID != "s3" {
		t.Fatalf("the linked worktree has its row after the checkout's sessions: %+v", rows[:4])
	}

	head := m.sideRect().x + 5
	click(m, head, m.bodyTop(viewAgents), tea.MouseLeft)

	if m.ag.collapsed[m.wss[0].Project] || m.ws != m.wss[0].Path {
		t.Fatalf("a click on its name switches to its checkout, folding nothing: ws %q", m.ws)
	}

	m.switchWorkspace(feat)
	m.noteOpened()
	click(m, head, m.bodyTop(viewAgents), tea.MouseLeft)

	if r := m.ag.selected(m); m.ws != m.wss[0].Path || r == nil || r.s.ID != "s1" {
		t.Fatalf("a click on the project in view opens its checkout and selects the session it shows: ws %q, %+v", m.ws, r)
	}

	m.ag.fold(other, true)
	o = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agProject && r.project == other })
	click(m, head, m.bodyTop(viewAgents)+o, tea.MouseLeft)

	if m.ws != other || m.ag.collapsed[other] {
		t.Fatalf("a click on a folded project's name switches to it, opening it: ws %q", m.ws)
	}
}

// TestSpacesNestedWorktrees lists a worktree made from another one after
// that one and its sessions, a step further in; one whose parent runs nothing
// stays where it was.
func TestSpacesNestedWorktrees(t *testing.T) {
	m := testModel(t)
	root := m.ws
	m.sessions[0].Agent = "codex"

	add := func(branch, parent, session string) {
		path := filepath.Join(filepath.Dir(root), branch)
		if parent != "" {
			parent = filepath.Join(filepath.Dir(root), parent)
		}

		m.wss = append(m.wss, proto.Workspace{Path: path, Project: root, Branch: branch, Parent: parent})
		if session != "" {
			m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: session, Name: session, Workspace: path, Agent: "codex"}, Status: "idle"})
		}
	}

	add("feat", "", "two")
	add("tests", "feat", "three")
	add("e2e", "tests", "four")
	add("docs", "feat", "five")
	add("idle", "", "")
	add("orphan", "idle", "six")
	showView(m, viewAgents)

	want := []string{
		" ├─ ⑂ feat",
		" │  ├─ ○ two",
		" │  ├─ ⑂ tests",
		" │  │  ├─ ○ three",
		" │  │  └─ ⑂ e2e",
		" │  │     └─ ○ four",
		" │  └─ ⑂ docs",
		" │     └─ ○ five",
		" ├─ ⑂ orphan",
		" │  └─ ○ six",
		" └─ 1 more worktree",
	}

	lines := m.ag.lines(m, 40, 20)
	for i := range lines {
		lines[i] = ansi.Strip(lines[i])
	}

	from := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, want[0]) })
	if from < 0 || from+len(want) > len(lines) {
		t.Fatalf("no room for the tree from %q:\n%s", want[0], strings.Join(lines, "\n"))
	}

	for i, w := range want {
		if !strings.HasPrefix(lines[from+i], w+" ") {
			t.Fatalf("line %d starts %q, want %q:\n%s", from+i, lines[from+i], w, strings.Join(lines, "\n"))
		}
	}
}

// TestSpacesEmptyWorktrees holds the worktrees no session runs in as one row
// under their project, after the linked one that has a session and a row of
// its own, whose menu deletes it; the counting row opens on a click and stays
// open while one of them is in view.
func TestSpacesEmptyWorktrees(t *testing.T) {
	m := testModel(t)
	root, feat, old := m.ws, t.TempDir(), t.TempDir()
	m.sessions[0].Agent, m.sessions[0].Workspace = "codex", feat
	m.ws, m.sess = feat, "s1"
	m.wss = append(m.wss,
		proto.Workspace{Path: feat, Project: root, Branch: "feat"},
		proto.Workspace{Path: old, Project: root, Branch: "old"},
		proto.Workspace{Path: t.TempDir(), Project: root, Branch: "older"})
	showView(m, viewAgents)
	m.noteOpened()

	kinds := func() (out []int) {
		for _, r := range m.ag.rows(m) {
			if r.kind != agGap {
				out = append(out, r.kind)
			}
		}

		return out
	}

	shut := []int{agProject, agWorkspace, agSession, agEmpty}
	open := []int{agProject, agWorkspace, agSession, agEmpty, agWorkspace, agWorkspace}

	if got := kinds(); !slices.Equal(got, shut) {
		t.Fatalf("rows %v", got)
	}

	if out := checkWidths(t, m); !strings.Contains(out, "⑂ feat") || !strings.Contains(out, "2 more worktrees") {
		t.Fatalf("Sessions:\n%s", out)
	}

	deletes := func() bool {
		return slices.ContainsFunc(m.ag.items(m), func(it item) bool { return it.label == "Delete Worktree…" })
	}

	m.ag.l.sel = 0

	if deletes() {
		t.Fatal("the heading's menu deletes a worktree that has a row of its own")
	}

	m.ag.l.sel = 1

	if !deletes() {
		t.Fatal("the linked worktree's menu does not delete it")
	}

	empty := slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agEmpty })
	click(m, m.sideRect().x+6, m.bodyTop(viewAgents)+empty, tea.MouseLeft)

	if got := kinds(); !slices.Equal(got, open) {
		t.Fatalf("clicked, rows %v", got)
	}

	press(m, "enter")

	if got := kinds(); !slices.Equal(got, shut) {
		t.Fatalf("⏎ on it again, rows %v", got)
	}

	press(m, "x")

	if m.modal != nil {
		t.Fatalf("x on it asks to remove something: %q", m.modal.title)
	}

	m.switchWorkspace(old)

	if r := m.ag.selected(m); !slices.Equal(kinds(), open) || r == nil || r.ws.Path != old {
		t.Fatalf("one of them in view, rows %v, selected %+v", kinds(), r)
	}
}

// TestTreeDotJoins: the tree's line runs into its dot in a terminal that has
// such a dot, also when tmux is between them; any other gets a plain one.
func TestTreeDotJoins(t *testing.T) {
	m := testModel(t)
	m.sessions[0].Agent = "claude"
	showView(m, viewAgents)

	for _, c := range []struct {
		msg tea.Msg
		dot string
	}{
		{nil, "●"},
		{tea.TerminalVersionMsg{Name: "ghostty 1.4.0"}, "\uf5f6"},
		{tea.TerminalVersionMsg{Name: "xterm.js(6.0.0)"}, "●"},
		{terminalMsg("ghostty 1.4.0\n"), "\uf5f6"},
		{terminalMsg("\n"), "●"}, // nobody attached
	} {
		m.Update(c.msg)

		if out := checkWidths(t, m); !strings.Contains(out, " "+c.dot+" "+filepath.Base(m.ws)+" ") {
			t.Fatalf("the project after %#v has no %q:\n%s", c.msg, c.dot, out)
		}
	}

	bin := t.TempDir()
	mustWrite(t, filepath.Join(bin, "tmux"), "#!/bin/sh\n[ \"$*\" = 'display -p #{client_termtype}' ] && echo ghostty 1.4.0\n")
	_ = os.Chmod(filepath.Join(bin, "tmux"), 0o755)
	t.Setenv("PATH", bin)
	t.Setenv("TMUX", "/tmp/tmux-0/default,1,0")

	if msg := askTerminal(); msg != terminalMsg("ghostty 1.4.0\n") {
		t.Fatalf("inside tmux the terminal is %#v", msg)
	}
}

// TestSpacesFoldedCount counts the sessions a folded project hides on its
// heading; open, its rows say it. The open heading shows its fold only under
// the pointer, else the dot its tree starts at.
func TestSpacesFoldedCount(t *testing.T) {
	m := testModel(t)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	other := addProject(t, m, "dev", "s2", "s3")
	showView(m, viewAgents)

	i := slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.project == other })
	row := func() string { return strings.TrimRight(ansi.Strip(m.ag.lines(m, 40, m.bodyH(viewAgents))[i]), " ") }
	name := filepath.Base(other)

	m.ag.collapsed = map[string]bool{other: true}

	if l := row(); !strings.HasPrefix(l, " ▸ "+name+" ") || !strings.HasSuffix(l, " ○ 2") {
		t.Fatalf("the folded heading counts its sessions: %q", l)
	}

	m.ag.collapsed[other] = false

	if l := row(); !strings.HasPrefix(l, " ● "+name+" ") || !strings.HasSuffix(l, " ⌂ dev") {
		t.Fatalf("an open heading counts nothing and has no fold: %q", l)
	}

	m.Update(tea.MouseMotionMsg{X: m.sideRect().x + 5, Y: m.bodyTop(viewAgents) + i})

	if l := row(); !strings.HasPrefix(l, " ▾ "+name+" ") {
		t.Fatalf("the pointer on the row shows its fold: %q", l)
	}
}

// TestSpacesIdleAge says how long an idle session has been idle where it
// said idle; the other states keep their word.
func TestSpacesIdleAge(t *testing.T) {
	now := time.Date(2026, 10, 28, 12, 0, 0, 0, time.Local)
	for _, c := range []struct {
		ago  time.Duration
		want string
	}{
		{30 * time.Second, "now"},
		{12 * time.Minute, "12m"},
		{3 * time.Hour, "3h"},
		{6 * 24 * time.Hour, "6d"},
		{15 * 24 * time.Hour, "2w"},
	} {
		if got := shortAgo(now.Add(-c.ago), now); got != c.want {
			t.Errorf("%v: %q, want %q", c.ago, got, c.want)
		}
	}

	if got := shortAgo(time.Time{}, now); got != "" {
		t.Fatalf("no time, no age: %q", got)
	}

	m := testModel(t)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	m.sessions[0].Updated = time.Now().Add(-3 * time.Hour)
	m.sessions = append(m.sessions,
		proto.Session{SessionSpec: proto.SessionSpec{ID: "s2", Workspace: m.ws, Agent: "claude"}, Status: "blocked", Updated: time.Now()},
		proto.Session{SessionSpec: proto.SessionSpec{ID: "s3", Workspace: m.ws, Agent: "claude"}, Status: "idle"})
	showView(m, viewAgents)

	lines := m.ag.lines(m, 40, m.bodyH(viewAgents))
	for i, want := range map[int]string{1: " 3h ", 2: "  input  ", 3: " idle "} {
		if l := ansi.Strip(lines[i]); !strings.HasSuffix(l, want) {
			t.Fatalf("row %d ends in %q: %q", i, want, l)
		}
	}
}

// TestSpacesNoSessions lists the projects with no session last, under a
// dim caption that counts them, folded until opened; each is one dimmed row with no fold,
// folded or not, ⏎ on it switches into it, nothing moves across the heading,
// and a switch into one opens it.
func TestSpacesNoSessions(t *testing.T) {
	m := testModel(t)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	b1, b2 := addProject(t, m, "main"), addProject(t, m, "main")
	showView(m, viewAgents)

	if l := strings.TrimSpace(ansi.Strip(strings.Join(m.ag.lines(m, 40, m.bodyH(viewAgents)), "\n"))); !strings.HasSuffix(l, "\n   2 more projects") {
		t.Fatalf("they start folded:\n%s", l)
	}

	openMore(m)

	var shape []string

	rows := m.ag.rows(m)
	for _, r := range rows {
		switch r.kind {
		case agMore:
			shape = append(shape, agLabel(r))
		case agProject:
			shape = append(shape, filepath.Base(r.project))
		case agGap:
			shape = append(shape, "")
		default:
			shape = append(shape, r.s.ID)
		}
	}

	want := []string{filepath.Base(m.ws), "s1", "", "2 more projects", filepath.Base(b1), filepath.Base(b2)} // nothing under them to set apart
	if !slices.Equal(shape, want) {
		t.Fatalf("rows %q want %q", shape, want)
	}

	head := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agMore })
	lines := m.ag.lines(m, 40, m.bodyH(viewAgents))

	if l := strings.TrimRight(ansi.Strip(lines[head]), " "); l != "   2 more projects" {
		t.Fatalf("the caption counts its projects: %q", l)
	}

	if l := ansi.Strip(lines[head-1]); strings.TrimSpace(l) != "" {
		t.Fatalf("a blank over the caption, no rule: %q", l)
	}

	m.ag.l.sel = head + 1
	press(m, "alt+up")

	if !slices.Equal(m.st.Projects, []string{m.ws, b1, b2}) {
		t.Fatalf("alt+up does not take a project out from under the heading: %v", m.st.Projects)
	}

	first := m.ws
	m.ag.fold(b1, true)

	rows = m.ag.rows(m)
	if l := ansi.Strip(m.ag.lines(m, 40, m.bodyH(viewAgents))[head+1]); strings.TrimRight(l, " ") != "   "+filepath.Base(b1) || rows[head+2].project != b2 {
		t.Fatalf("folded too, a row in the project order, no chevron, no glyph, no branch: %q", l)
	}

	m.ag.l.sel = head + 1
	press(m, "n")

	if m.modal == nil || m.modal.title != "New session in "+filepath.Base(b1) {
		t.Fatalf("n starts in its only checkout: %+v", m.modal)
	}

	m.modal = nil
	press(m, "enter")

	if m.ws != b1 {
		t.Fatalf("enter switches into it: ws %q", m.ws)
	}

	m.switchWorkspace(first)

	delete(m.ag.opened, moreKey(""))

	if rows := m.ag.rows(m); len(rows) != head+1 || rows[head].kind != agMore || rows[head-1].kind != agGap {
		t.Fatalf("folded, the caption follows the projects on top after a blank and ends the tree: %+v", rows)
	}

	if lines := m.ag.lines(m, 40, m.bodyH(viewAgents)); strings.TrimSpace(ansi.Strip(lines[head-1])) != "" {
		t.Fatalf("folded, a blank over it, no rule:\n%s", strings.Join(lines, "\n"))
	}

	m.ag.reveal(m, m.ag.selected(m), b2)

	if r := m.ag.selected(m); m.ag.opened[moreKey("")] || r == nil || r.project != b2 {
		t.Fatalf("a switch into one leaves the heading shut and selects it: %+v", r)
	}

	m.ag.fold(m.wss[0].Project, true)
	delete(m.ag.picked, b1) // back under the caption
	leaveList(m)

	rows = m.ag.rows(m)
	if h := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agMore }); h < 1 || strings.TrimSpace(ansi.Strip(m.ag.lines(m, 40, m.bodyH(viewAgents))[h-1])) != "" {
		t.Fatalf("a folded project over the caption leaves a blank over it: %+v", rows)
	}

	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "s2", Workspace: b2, Agent: "codex"}, Status: "idle"})

	if got := m.ag.topProjects(m); !slices.Equal(got, []string{first, b2}) {
		t.Fatalf("a session takes its project up on top: %v", got)
	}
}

// TestSpacesSticky pins the heading of the tree's first row over it once the
// tree scrolls past the heading: a click there is the heading's, and a
// selection under it scrolls back into view.
func TestSpacesSticky(t *testing.T) {
	m := testModelSized(t, 100, 12)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal

	for _, id := range []string{"s2", "s3", "s4"} {
		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: id, Workspace: m.ws, Agent: "codex"}, Status: "idle"})
	}

	other := addProject(t, m, "main", "o1", "o2", "o3", "o4")
	addProject(t, m, "main", "p1", "p2", "p3", "p4") // taller than the view
	showView(m, viewAgents)
	checkWidths(t, m)

	h := m.bodyH(viewAgents)
	rows := m.ag.rows(m) // first, s1…s4, gap, other, o1…o4, …
	o := slices.IndexFunc(rows, func(r agRow) bool { return r.project == other && r.kind == agProject })

	m.ag.l.top = o + 1 // o1 under the first line, o2 below it
	if l := ansi.Strip(m.ag.lines(m, 40, h)[0]); !strings.Contains(l, filepath.Base(other)) || m.ag.rowAt(m, rows, 0) != o {
		t.Fatalf("the heading sticks over the first line: %q, row %d", l, m.ag.rowAt(m, rows, 0))
	}

	m.ag.l.top = o - 2 // s4 under the first line, the gap and the next heading below
	if l := ansi.Strip(m.ag.lines(m, 40, h)[0]); !strings.Contains(l, filepath.Base(m.ws)) || m.ag.rowAt(m, rows, 2) != o {
		t.Fatalf("the first project's heading sticks until the next one's gap: %q", l)
	}

	m.ag.l.top = o - 1
	if l := ansi.Strip(m.ag.lines(m, 40, h)[0]); strings.TrimSpace(l) != "" || m.ag.rowAt(m, rows, 1) != o {
		t.Fatalf("then the blank gap, the next heading under it: %q", l)
	}

	m.ag.l.top = o
	if l := ansi.Strip(m.ag.lines(m, 40, h)[0]); !strings.Contains(l, filepath.Base(other)) || m.ag.sticky(m, rows) >= 0 {
		t.Fatalf("a heading on the first line is its own: %q", l)
	}

	m.ag.l.top, m.ag.l.sel = o+1, o+1
	m.ag.snap(m)

	if m.ag.l.top != o {
		t.Fatalf("the selection under the sticky heading scrolls into view: top %d", m.ag.l.top)
	}

	m.ag.l.top = o + 2
	click(m, m.sideRect().x, m.bodyTop(viewAgents), tea.MouseLeft)

	if !m.ag.collapsed[other] {
		t.Fatal("a click on the sticky heading folds its project")
	}
}

// TestSessionsTail lists the projects not on top under one caption, A–Z
// whenever each was used, the caption counting them all; a switch into one
// takes it on top.
func TestSessionsTail(t *testing.T) {
	m := testModelSized(t, 100, 40)

	var ps []string

	for i := range 5 {
		p := addProject(t, m, "main")
		ps = append(ps, p)
		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: fmt.Sprint("s", i), Workspace: p, Agent: "claude"}, Status: "asleep", Updated: time.Now().Add(time.Duration(i) * time.Minute)})
	}

	ps = append(ps, addProject(t, m, "main")) // no session
	showView(m, viewAgents)
	openMore(m)

	shape := func() []string {
		rows := m.ag.rows(m)

		var got []string

		for _, r := range rows[slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agMore }):] {
			got = append(got, ifElse(r.kind == agMore, agLabel(r), r.project))
		}

		return slices.Compact(got) // the padding
	}

	want := append([]string{"6 more projects"}, ps...)
	if got := shape(); !slices.Equal(got, want) {
		t.Fatalf("tail %q want %q", got, want)
	}

	rows, lines := m.ag.rows(m), m.ag.lines(m, 40, m.bodyH(viewAgents))
	i := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agMore })

	if l := strings.TrimRight(ansi.Strip(lines[i]), " "); l != "   6 more projects" {
		t.Fatalf("the caption counts its own: %q", l)
	}

	leaveList(m)
	m.ag.reveal(m, m.ag.selected(m), ps[5])

	if got := shape(); !slices.Equal(got, append([]string{"5 more projects"}, want[1:6]...)) {
		t.Fatalf("a switch into the one with no session takes it on top: %q", got)
	}
}

// TestSessionsSwitchIntoTail clicks into a project asleep under Other
// Projects: its session goes on screen, the project on top, and the
// selection on its row there; a click on an asleep session opened in place
// keeps the selection on that session, which goes on top once the pointer
// left the list.
func TestSessionsSwitchIntoTail(t *testing.T) {
	m := testModelSized(t, 100, 40)
	p, q := addProject(t, m, "main"), addProject(t, m, "main")
	m.sessions = append(m.sessions,
		proto.Session{SessionSpec: proto.SessionSpec{ID: "p1", Workspace: p, Agent: "claude"}, Status: "asleep"},
		proto.Session{SessionSpec: proto.SessionSpec{ID: "q1", Workspace: q, Agent: "claude"}, Status: "asleep"})
	showView(m, viewAgents)
	openMore(m)

	clickRow := func(pred func(agRow) bool, dx int) {
		t.Helper()

		i := slices.IndexFunc(m.ag.rows(m), pred)
		if i < 0 {
			t.Fatal("no such row")
		}

		click(m, m.sideRect().x+dx, m.bodyTop(viewAgents)+i-m.ag.l.top, tea.MouseLeft)
	}

	clickRow(func(r agRow) bool { return r.kind == agProject && r.project == p }, 8) // its name, not the fold
	m.Update(tea.MouseMotionMsg{X: 60, Y: 5})

	if r := m.ag.selected(m); m.sess != "p1" || r == nil || r.s.ID != "p1" || r.tail {
		t.Fatalf("a switch into it selects the session it shows, on top: sess %q, %+v", m.sess, r)
	}

	clickRow(func(r agRow) bool { return r.kind == agProject && r.project == q }, 1) // the fold cell: open in place
	clickRow(func(r agRow) bool { return r.kind == agSession && r.s.ID == "q1" }, 8)

	if r := m.ag.selected(m); m.sess != "q1" || r == nil || r.s.ID != "q1" || !r.tail {
		t.Fatalf("the session clicked stays under the pointer: sess %q, %+v", m.sess, r)
	}

	m.Update(tea.MouseMotionMsg{X: 60, Y: 5})

	if r := m.ag.selected(m); m.sess != "q1" || r == nil || r.kind != agSession || r.s.ID != "q1" || r.tail {
		t.Fatalf("the session clicked stays selected, on top: sess %q, %+v", m.sess, r)
	}
}

// TestSessionsSelectionSinks keeps the selection near a project that sinks
// as its last session falls asleep: on the folded caption it goes under.
func TestSessionsSelectionSinks(t *testing.T) {
	m := testModelSized(t, 100, 30)
	p := addProject(t, m, "main", "a1")
	showView(m, viewAgents)

	m.ag.l.sel = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agSession && r.s.ID == "a1" })
	next := slices.Clone(m.sessions)
	next[slices.IndexFunc(next, func(s proto.Session) bool { return s.ID == "a1" })].Status = "asleep"
	m.Update(sessionsMsg(next))

	if r := m.ag.selected(m); r == nil || r.kind != agMore {
		t.Fatalf("the selection goes to the caption its project folded into: %+v", r)
	}

	press(m, "enter", "down")

	if r := m.ag.selected(m); r == nil || r.kind != agProject || r.project != p {
		t.Fatalf("⏎ opens the caption on it: %+v", r)
	}
}

// TestSessionsFoldKeys: h folds a project as ← does, l unfolds it as → does.
func TestSessionsFoldKeys(t *testing.T) {
	m := testModelSized(t, 100, 30)
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "s2", Workspace: m.ws, Agent: "codex"}, Status: "idle"})
	showView(m, viewAgents)
	press(m, "g")

	for _, ks := range [][2]string{{"left", "right"}, {"h", "l"}} {
		open := len(m.ag.rows(m))
		press(m, ks[0])

		if len(m.ag.rows(m)) >= open {
			t.Fatalf("%s folds nothing: %d rows", ks[0], open)
		}

		press(m, ks[1])

		if len(m.ag.rows(m)) != open {
			t.Fatalf("%s leaves %d of %d rows", ks[1], len(m.ag.rows(m)), open)
		}
	}
}

// TestSessionsLastMoreGone keeps a row selected as the last project under the
// caption, the row selected, is removed.
func TestSessionsLastMoreGone(t *testing.T) {
	m := testModelSized(t, 100, 30)
	addProject(t, m, "main")
	showView(m, viewAgents)
	m.ag.l.sel = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agMore })

	st := m.st
	st.Projects = st.Projects[:1]
	m.Update(stateMsg(st))

	if r := m.ag.selected(m); r == nil {
		t.Fatalf("row %d of %d is selected", m.ag.l.sel, len(m.ag.rows(m)))
	}
}

// TestPinKeepsHostPins pins a project here and keeps the pin of one on a
// machine, which no list here has.
func TestPinKeepsHostPins(t *testing.T) {
	m := machinesModel(t)
	there := "box:/srv/tool"
	m.wss = append(m.wss, proto.Workspace{Path: there, Project: there, Main: true})
	m.togglePin(there)
	m.togglePin(m.ws)

	if want := []string{there, m.ws}; !slices.Equal(m.st.Pinned, want) {
		t.Fatalf("pinned %q, want %q", m.st.Pinned, want)
	}

	m.st.Settings.Hosts = nil // the machine was removed
	m.togglePin(m.ws)

	if len(m.st.Pinned) != 0 {
		t.Fatalf("still pinned: %q", m.st.Pinned)
	}
}

// TestSessionsSinkScrolls puts every project but the selected one's to
// sleep in one update: they sink under the caption, and the tree scrolls to
// the selection, which stays on its session.
func TestSessionsSinkScrolls(t *testing.T) {
	m := testModelSized(t, 100, 16)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal

	for i := range 12 {
		addProject(t, m, "main", fmt.Sprintf("x%d", i))
	}

	showView(m, viewAgents) // the last project's session, scrolled to
	press(m, "end")
	checkWidths(t, m)

	next := slices.Clone(m.sessions)
	for i := range next {
		if next[i].ID != "x11" {
			next[i].Status = "asleep"
		}
	}

	m.Update(sessionsMsg(next))
	checkWidths(t, m)

	if r := m.ag.selected(m); r == nil || r.s.ID != "x11" || m.ag.l.sel < m.ag.l.top || m.ag.l.sel >= m.ag.l.top+m.bodyH(viewAgents) {
		t.Fatalf("the selection stays on its session, in view: sel %d top %d, %+v", m.ag.l.sel, m.ag.l.top, r)
	}
}

// TestSessionsFilter finds the rows holding every word typed, in any case,
// without accents and with any separator inside a word or none, never by the agent's name, so "ssd" no longer finds "Less
// CSS": a project found brings all it holds, a project is found by its
// folder's name too, and one under the caption is found without the
// caption, listed as one on top. ⏎ opens the first one found, a session before a heading, and
// clears the filter; so does a click on a session or a project found.
func TestSessionsFilter(t *testing.T) {
	for _, c := range []struct {
		q, s string
		want bool
	}{
		{"ssd", "PR 422 ssd.stengl.sk optimalizcia", true},
		{"ssd", "DEV-44532: PoC Less → natívne CSS", false},
		{"zmazane", "Zmazané pravidlá a konfigurácie", true},
		{"PRAVIDLA zmaz", "Zmazané pravidlá", true},
		{"pravidla web", "Zmazané pravidlá", false},
		{"nikeidp", "nike-idp", true},
		{"nike.idp", "nike_idp", true},
		{"nike-idp", "nikeidp", true},
		{"nikeidp", "nike idp", false},
		{"claude", searchText(agRow{kind: agSession, s: &proto.Session{SessionSpec: proto.SessionSpec{Agent: "claude"}, Program: "claude"}}), false},
		{"shell", searchText(agRow{kind: agSession, s: &proto.Session{SessionSpec: proto.SessionSpec{Agent: "shell"}, Title: "Pyenv"}}), false},
		{"more", searchText(agRow{kind: agMore, count: 2}), false},
		{"master", searchText(agRow{kind: agProject, project: "/w/p", ws: proto.Workspace{Path: "/w/p", Branch: "master", Main: true}}), true},
	} {
		if got := hits(c.q, c.s); got != c.want {
			t.Errorf("hits(%q, %q) = %v", c.q, c.s, got)
		}
	}

	m := testModel(t)
	nike := filepath.Join(t.TempDir(), "nike")
	project := func(name string, ss ...proto.Session) {
		p := filepath.Join(nike, name)
		m.st.Projects = append(m.st.Projects, p)
		m.wss = append(m.wss, proto.Workspace{Path: p, Project: p, Branch: "main", Main: true})

		for _, s := range ss {
			s.Workspace = p
			m.sessions = append(m.sessions, s)
		}
	}
	sess := func(id, title, status string) proto.Session {
		return proto.Session{SessionSpec: proto.SessionSpec{ID: id, Agent: "claude"}, Program: "claude", Title: title, Status: status}
	}

	project("ssd.stengl.sk", sess("pr", "PR 422 ssd.stengl.sk optimalizcia", "idle"), sess("map", "orchestrator_mapa", "idle"))
	project("super.dental", sess("less", "DEV-44532: PoC Less → natívne CSS", "idle"))
	project("frontend-deploy", sess("py", "Pyenv v shelli", "idle"))
	project("cloudflare-iac", sess("cf", "Zmazané pravidlá a konfigurácie", "asleep"))

	found := func() []string {
		var out []string

		for _, r := range m.ag.rows(m) {
			switch r.kind {
			case agProject:
				out = append(out, filepath.Base(r.project))
			case agSession:
				out = append(out, r.s.ID)
			case agMore:
				out = append(out, agLabel(r))
			}
		}

		return out
	}
	search := func(q string) {
		if m.filters[viewAgents].on {
			press(m, "esc")
		}

		press(m, "/")
		typeText(m, q)
	}

	showView(m, viewAgents)
	search("ssd")

	if got := found(); !m.filters[viewAgents].on || !slices.Equal(got, []string{"ssd.stengl.sk", "map", "pr"}) {
		t.Fatalf("/ then ssd finds its project and all it holds, nothing else: %q", got)
	}

	if r := m.ag.selected(m); r == nil || r.s.ID != "pr" {
		t.Fatalf("the first session found is selected: %+v", r)
	}

	search("nike")

	if got := found(); slices.Contains(got, filepath.Base(m.ws)) || !slices.Contains(got, "frontend-deploy") {
		t.Fatalf("nike finds the projects in its folder: %q", got)
	}

	search("map")
	press(m, "esc")

	if r := m.ag.selected(m); m.filters[viewAgents].on || r == nil || r.s.ID != "map" {
		t.Fatalf("esc clears the filter, the row found still selected: %+v", r)
	}

	search("zmazane")

	if got := found(); !slices.Equal(got, []string{"cloudflare-iac", "cf"}) {
		t.Fatalf("one asleep under the caption is found, the caption is not: %q", got)
	}

	at(t, m, "│ ● cloudflare-iac") // folded, but what is found hangs under it

	press(m, "enter")

	if f := m.filters[viewAgents]; f.on || m.sess != "cf" {
		t.Fatalf("⏎ opens the session found and clears the filter: on %v, sess %q", f.on, m.sess)
	}

	if r := m.ag.selected(m); r == nil || r.s.ID != "cf" || r.tail {
		t.Fatalf("the session opened stays selected, its project on top now: %+v", r)
	}

	click(m, 2, frameTop, tea.MouseLeft) // back on Sessions from the session opened
	search("ssd")

	x, y := at(t, m, "orches")
	click(m, x, y, tea.MouseLeft)

	if r := m.ag.selected(m); m.filters[viewAgents].on || m.sess != "map" || r == nil || r.s.ID != "map" {
		t.Fatalf("a click on a session found opens it and clears the filter: on %v, sess %q, %+v", m.filters[viewAgents].on, m.sess, r)
	}

	for _, c := range []struct{ q, project string }{{"ssd", "ssd.stengl.sk"}, {"super", "super.dental"}} { // the project in view, then another
		click(m, 2, frameTop, tea.MouseLeft)
		search(c.q)

		x, y := at(t, m, "│ ● "+c.project) // the heading, past its fold cell
		click(m, x+4, y, tea.MouseLeft)

		if m.filters[viewAgents].on || filepath.Base(m.projectOf(m.ws)) != c.project {
			t.Fatalf("a click on project %s found switches to it and clears the filter: on %v, ws %q", c.project, m.filters[viewAgents].on, m.ws)
		}
	}
}

// TestSpacesPinProject: p pins the selected project, which stays in the tree,
// on top and open, its heading marked before a branch that is not the main
// one, and p again unpins it.
func TestSpacesPinProject(t *testing.T) {
	m := testModel(t)
	other := addProject(t, m, "main", "o1")
	showView(m, viewAgents)

	labels := func() (out []string) {
		for _, it := range m.ag.items(m) {
			out = append(out, it.label)
		}

		return out
	}
	m.ag.l.sel = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agProject && r.project == other })
	heading := func() string {
		return ansi.Strip(m.ag.lines(m, 40, m.bodyH(viewAgents))[m.ag.l.sel])
	}

	if l := heading(); strings.Contains(l, "main") || strings.Contains(l, "⊙") {
		t.Fatalf("an unpinned heading shows no pin: %q", l)
	}

	press(m, "p")

	if r := m.ag.selected(m); !slices.Equal(m.st.Pinned, []string{other}) || r == nil || r.kind != agProject || r.project != other {
		t.Fatalf("p pins the project, the selection stays on it: %v %+v", m.st.Pinned, r)
	}

	if !slices.Contains(m.ag.topProjects(m), other) {
		t.Fatalf("the project pinned is on top: %q", m.ag.topProjects(m))
	}

	if l := heading(); strings.TrimSpace(l) != "● "+filepath.Base(other) {
		t.Fatalf("on main a pinned heading at rest is its name alone: %q", l)
	}

	i := slices.IndexFunc(m.wss, func(w proto.Workspace) bool { return w.Path == other })
	m.wss[i].Branch = "feat"

	if l := heading(); !strings.HasSuffix(l, " ⊙ feat ") {
		t.Fatalf("the pin takes the home's place before the branch: %q", l)
	}

	if ls := labels(); !slices.Contains(ls, "Unpin Project") {
		t.Fatalf("the pinned project's menu: %q", ls)
	}

	press(m, "p")

	if ls := labels(); len(m.st.Pinned) != 0 || !slices.Contains(ls, "Pin Project") {
		t.Fatalf("p unpins it: %v, menu %q", m.st.Pinned, ls)
	}

	checkWidths(t, m)
}

// TestSessionsPickedTopExpires puts a project with no session on top after a
// switch into it, draws it, and sinks it back under the caption once
// pickFor is up.
func TestSessionsPickedTopExpires(t *testing.T) {
	m := testModelSized(t, 100, 40)
	p := addProject(t, m, "main")
	addProject(t, m, "main")
	showView(m, viewAgents)

	onTop := func() bool {
		rows := m.ag.rows(m)
		i := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == p })

		return i >= 0 && !rows[i].tail
	}

	if onTop() {
		t.Fatal("a project with no session starts under the caption")
	}

	m.ag.fold(p, true) // folded once, back when it had a session
	m.ag.reveal(m, m.ag.selected(m), p)

	if !onTop() {
		t.Fatal("a switch into a project with no session puts it on top")
	}

	if lines := m.ag.lines(m, 40, m.bodyH(viewAgents)); !strings.Contains(ansi.Strip(strings.Join(lines, "\n")), "\n   "+filepath.Base(p)+" ") {
		t.Fatalf("the picked project is drawn, no dot with nothing under it:\n%s", strings.Join(lines, "\n"))
	}

	rows := m.ag.rows(m)
	if i := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == p }); rows[i].bare {
		t.Fatal("the picked project on top draws as a bare place, not as an active heading")
	}

	m.ag.picked[p] = time.Now().Add(-pickFor) // the time is up

	if onTop() {
		t.Fatal("no session started in time: it sinks back under the caption")
	}
}

// TestSessionsPinHoldsOpen keeps a pinned project on top: not under the
// caption, and a fold shuts it in place. Unpinned, it goes under the caption.
func TestSessionsPinHoldsOpen(t *testing.T) {
	m := testModelSized(t, 100, 40)

	var ps []string

	for i := range 4 {
		p := addProject(t, m, "main")
		ps = append(ps, p)
		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: fmt.Sprint("s", i), Workspace: p, Agent: "claude"}, Status: "asleep", Updated: time.Now().Add(time.Duration(i) * time.Minute)})
	}

	showView(m, viewAgents)
	openMore(m)

	// tree splits the projects under Sessions' tree by the caption: on top, below it.
	tree := func() (top, below []string) {
		rows := m.ag.rows(m)
		k := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agMore })

		for i, r := range rows {
			if r.kind != agProject {
				continue
			}

			if k < 0 || i < k {
				top = append(top, r.project)
			} else {
				below = append(below, r.project)
			}
		}

		return top, below
	}

	m.st.Pinned = []string{ps[0], ps[1]}
	m.st.Projects = slices.Clone(ps)

	if top, below := tree(); !slices.Contains(top, ps[0]) || !slices.Contains(top, ps[1]) || slices.Contains(below, ps[0]) || slices.Contains(below, ps[1]) {
		t.Fatalf("pinned projects stay on top: top %q below %q", top, below)
	}

	m.ag.fold(ps[0], true)
	m.ag.fold(ps[1], true)

	if top, _ := tree(); !slices.Contains(top, ps[0]) || !slices.Contains(top, ps[1]) {
		t.Fatalf("a folded pinned project stays on top: top %q", top)
	}

	// shut reports project p's heading closed, nothing listed under it.
	shut := func(p string) bool {
		rows := m.ag.rows(m)
		i := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == p })

		return rows[i].closed && (i+1 == len(rows) || rows[i+1].kind == agProject || rows[i+1].kind == agGap)
	}

	if !shut(ps[0]) {
		t.Fatal("a fold shuts a pinned project in place")
	}

	m.ag.reveal(m, m.ag.selected(m), ps[0])

	if m.ag.selected(m) == nil || m.ag.selected(m).project != ps[0] || !shut(ps[0]) {
		t.Fatal("a switch into a folded pinned project selects its heading, shut")
	}

	m.ag.activate(m, &agRow{kind: agProject, project: ps[0]})

	if top, _ := tree(); m.ag.collapsed[ps[0]] || shut(ps[0]) || !slices.Contains(top, ps[0]) {
		t.Fatalf("a click on a folded pinned heading opens it on top: top %q", top)
	}

	m.ag.activate(m, &agRow{kind: agProject, project: ps[0]})

	if top, _ := tree(); !m.ag.collapsed[ps[0]] || !shut(ps[0]) || !slices.Contains(top, ps[0]) {
		t.Fatalf("a click on an open pinned heading folds it in place: top %q", top)
	}

	m.st.Pinned = nil // with nothing awake

	if _, below := tree(); !slices.Contains(below, ps[0]) || !slices.Contains(below, ps[1]) {
		t.Fatalf("unpinned, it goes under the caption: %q", below)
	}
}

// TestSessionsLastClosedStaysOnTop closes the last session of a project: it
// stays on top, not under the caption, until pickFor is up.
func TestSessionsLastClosedStaysOnTop(t *testing.T) {
	m := testModelSized(t, 100, 40)
	p := addProject(t, m, "main", "s2")
	addProject(t, m, "main")
	showView(m, viewAgents)

	onTop := func() bool {
		rows := m.ag.rows(m)
		i := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == p })

		return i >= 0 && !rows[i].tail
	}

	if !onTop() {
		t.Fatal("a project with a session awake is on top")
	}

	m.Update(sessionsMsg(slices.DeleteFunc(slices.Clone(m.sessions), func(s proto.Session) bool { return s.ID == "s2" })))

	if !onTop() {
		t.Fatal("its last session closed: the project stays on top")
	}

	m.Update(sessionsMsg(slices.Clone(m.sessions))) // the next tick, same list

	if !onTop() {
		t.Fatal("the next sessions update keeps it on top")
	}

	m.ag.picked[p] = time.Now().Add(-pickFor) // the time is up

	leaveList(m)

	if onTop() {
		t.Fatal("nothing started in time: it sinks back under the caption")
	}
}

// calmModel is a model with 60 sessions of one project in a panel of 15 rows,
// s00 used last. The pointer and the keyboard are elsewhere.
func calmModel(t *testing.T) *Model {
	t.Helper()

	m := testModelSized(t, 100, 20)
	m.sessions = nil
	now := time.Now()

	for i := range 60 {
		m.sessions = append(m.sessions, proto.Session{
			SessionSpec: proto.SessionSpec{ID: fmt.Sprintf("s%02d", i), Name: fmt.Sprintf("s%02d", i), Workspace: m.ws, Agent: "codex"},
			Status:      "idle", Updated: now.Add(-time.Duration(i+1) * time.Hour),
		})
	}

	showView(m, viewAgents)

	if h := m.bodyH(viewAgents); h != 15 {
		t.Fatalf("a panel of %d rows, want 15", h)
	}

	m.focus = onMain
	m.Update(tea.MouseMotionMsg{X: 60, Y: 5})

	return m
}

// used is the next sessions list, with session id used just now.
func used(m *Model, id string) sessionsMsg {
	next := slices.Clone(m.sessions)
	next[slices.IndexFunc(next, func(s proto.Session) bool { return s.ID == id })].Updated = time.Now()

	return next
}

// TestSessionsCalm uses each of 60 sessions once, 15 rows in view: a list
// scrolled down keeps the selected row on its line, one scrolled away from
// the selection what it shows, and a click right after a change lands on the
// session that was drawn there.
func TestSessionsCalm(t *testing.T) {
	row := func(m *Model, id string) int {
		return slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agSession && r.s.ID == id })
	}

	m := calmModel(t)
	m.ag.l.sel, m.ag.l.top = row(m, "s30"), row(m, "s30")-7

	moved := 0

	for i := range 52 { // the ones after them bring it to the list's end, with no rows left to scroll
		if i == 30 {
			continue
		}

		line := row(m, "s30") - m.ag.l.top
		m.Update(used(m, fmt.Sprintf("s%02d", i)))
		moved += b2i(row(m, "s30")-m.ag.l.top != line || m.ag.selected(m).s.ID != "s30")
	}

	m = calmModel(t)
	m.ag.l.sel, m.ag.l.top = 0, 30
	jumped := 0

	for i := range 60 {
		first := m.ag.rows(m)[m.ag.l.top].s.ID
		if id := fmt.Sprintf("s%02d", i); id != first { // the first row itself goes up
			m.Update(used(m, id))
			jumped += b2i(m.ag.rows(m)[m.ag.l.top].s.ID != first)
		}

		m.ag.l.top = 30
	}

	missed := 0

	for i := 20; i < 60; i++ {
		m = calmModel(t)
		m.ag.l.top = 0
		x, y := m.sideRect().x+8, m.bodyTop(viewAgents)+6
		aimed := m.ag.rows(m)[6].s.ID

		m.Update(used(m, fmt.Sprintf("s%02d", i)))
		click(m, x, y, tea.MouseLeft)
		missed += b2i(m.sess != aimed)
	}

	if moved+jumped+missed > 0 {
		t.Fatalf("the selected row left its line %d times of 51, the scrolled list jumped %d of 60, %d clicks of 40 missed", moved, jumped, missed)
	}
}

// TestSessionsProjectsHeld keeps a project that wakes under the caption while
// the pointer moves over the list: it goes on top, in the user's order, once
// the pointer left or lay still.
func TestSessionsProjectsHeld(t *testing.T) {
	m := calmModel(t)
	other := addProject(t, m, "main")
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "o1", Workspace: other, Agent: "codex"}, Status: "asleep"})

	wake := func(status string) {
		next := slices.Clone(m.sessions)
		next[len(next)-1].Status = status
		m.Update(sessionsMsg(next))
	}
	over := tea.MouseMotionMsg{X: m.sideRect().x + 5, Y: m.bodyTop(viewAgents) + 3}
	away := tea.MouseMotionMsg{X: 60, Y: 5}

	m.Update(over)
	wake("running")

	if m.ag.top(m, other) {
		t.Fatal("it goes on top under a pointer that just moved")
	}

	m.mouseAt = m.mouseAt.Add(-pointerRest)

	wake("running")

	if !m.ag.top(m, other) {
		t.Fatal("a pointer left lying there keeps it down")
	}

	wake("asleep")
	m.Update(over)
	m.Update(away)
	m.Update(over)
	wake("running")
	m.Update(away)

	if !m.ag.top(m, other) {
		t.Fatal("the pointer left and it is not on top")
	}
}

// TestSessionsNeverSort keeps every project, worktree and session in its place
// whatever a session does: works, waits, stops at a limit, ends or is used. A
// new one comes last.
func TestSessionsNeverSort(t *testing.T) {
	m := testModelSized(t, 100, 40)
	m.sessions = nil
	a := m.ws
	b, c, d := addProject(t, m, "main", "b1"), addProject(t, m, "main", "c1"), addProject(t, m, "main", "d1")
	old, feat, sub := t.TempDir(), t.TempDir(), t.TempDir()
	m.wss = append(m.wss,
		proto.Workspace{Path: old, Project: a, Branch: "old"},
		proto.Workspace{Path: feat, Project: a, Branch: "feat"},
		proto.Workspace{Path: sub, Project: a, Branch: "sub", Parent: feat})
	now := time.Now()

	for i, id := range []string{"a1", "a2", "a3", "f1", "x1", "o1"} {
		ws := map[string]string{"o1": old, "f1": feat, "x1": sub}[id]
		if ws == "" {
			ws = a
		}

		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: id, Workspace: ws, Agent: "codex"}, Status: "idle", Updated: now.Add(-time.Duration(i) * time.Hour)})
	}

	showView(m, viewAgents)

	m.focus = onMain
	m.Update(tea.MouseMotionMsg{X: 60, Y: 5})

	set := func(id string, change func(*proto.Session)) {
		next := slices.Clone(m.sessions)
		change(&next[slices.IndexFunc(next, func(s proto.Session) bool { return s.ID == id })])
		m.Update(sessionsMsg(next))
	}
	status := func(id, to string) {
		set(id, func(s *proto.Session) { s.Status = to })
	}
	projects := func() (out []string) {
		for _, r := range m.ag.rows(m) {
			if r.kind == agProject {
				out = append(out, r.project)
			}
		}

		return out
	}
	inA := func() string {
		var out []string

		for _, r := range m.ag.rows(m) {
			switch {
			case r.project == a && r.kind == agWorkspace:
				out = append(out, r.ws.Branch)
			case r.project == a && r.kind == agSession:
				out = append(out, r.s.ID)
			}
		}

		return strings.Join(out, " ")
	}

	own, tree := []string{a, b, c, d}, "a1 a2 a3 old o1 feat f1 sub x1"
	still := func(what string) {
		t.Helper()

		if got := projects(); !slices.Equal(got, own) || inA() != tree {
			t.Fatalf("%s moves a row: %q, %s", what, got, inA())
		}
	}

	still("nothing")

	for _, id := range []string{"a3", "x1", "d1"} {
		for _, to := range []string{"running", "blocked", "exited", "idle"} {
			status(id, to)
			set(id, func(s *proto.Session) { s.Updated = time.Now() })
			still(id + " " + to)
		}
	}

	set("b1", func(s *proto.Session) { s.Flagged = true })
	set("d1", func(s *proto.Session) { s.HitLimit = &proto.HitLimit{} })
	set("a3", func(s *proto.Session) { s.Attention = true })
	still("a flag, a limit or one done")

	m.Update(sessionsMsg(append([]proto.Session{{SessionSpec: proto.SessionSpec{ID: "a0", Workspace: a, Agent: "codex", Created: now}, Status: "running"}}, m.sessions...)))

	tree = "a1 a2 a3 a0 old o1 feat f1 sub x1"

	still("a new session")
}

// TestHeadingOpensOwnCheckout: moved below a linked worktree, a project's own
// checkout is still what a click on its heading opens.
func TestHeadingOpensOwnCheckout(t *testing.T) {
	m := testModel(t)
	root, feat := m.ws, t.TempDir()
	m.Update(workspacesMsg{{Path: feat, Project: root, Branch: "feat"}, {Path: root, Project: root, Branch: "main", Main: true}})
	m.switchWorkspace(feat)

	_ = m.ag.click(m, &agRow{kind: agProject, project: root}, 9)

	if m.ws != root {
		t.Fatalf("opened %s", m.ws)
	}
}

// TestHostsKeepSelection: a machine that comes back, or goes, can make one
// project of two; the selection stays on its row.
func TestHostsKeepSelection(t *testing.T) {
	m := machinesModel(t)
	m.side, m.focus = viewAgents, onSide
	hosts := m.hosts
	m.Update(hostsMsg(nil))
	m.Update(sessionsMsg(append(slices.Clone(m.sessions), agentIn(m.ws, "a1", "idle"))))

	m.ag.l.sel = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.s != nil && r.s.ID == "a1" })

	m.Update(hostsMsg(hosts)) // a row for this machine comes in over the session

	if r := m.ag.selected(m); r == nil || r.s == nil || r.s.ID != "a1" {
		t.Fatalf("selected %+v", r)
	}
}
