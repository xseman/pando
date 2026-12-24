package ui

import (
	"cmp"
	"fmt"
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

// leaveList is Sessions a moment later, its order not held.
func leaveList(m *Model) { m.ag.kept, m.ag.before.at = nil, time.Time{} }

// TestSpacesMergedCheckout shows a project's only worktree, its own
// checkout, on the project's heading: its sessions hang straight off it, its
// buttons are the checkout's and the project's, n asks only for the harness,
// a click on the branch or the name switches to it, on the chevron folds it.
// A linked worktree with a session splits them again.
func TestSpacesMergedCheckout(t *testing.T) {
	m := testModel(t)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	other := addProject(t, m, "dev", "s2")
	showView(m, viewAgents)

	rows := m.ag.rows(m)
	if slices.ContainsFunc(rows, func(r agRow) bool { return r.kind == agWorkspace }) || !rows[0].merged() || rows[1].s.ID != "s1" {
		t.Fatalf("no checkout rows, the sessions under the heading: %+v", rows)
	}

	if out := checkWidths(t, m); !strings.Contains(out, "▾ ○ "+filepath.Base(other)+"  ⌂ dev") {
		t.Fatalf("the heading carries its branch:\n%s", out)
	}

	var tips []string
	for _, a := range m.ag.actions(m, rows[0], 40) {
		tips = append(tips, a.tip)
	}

	if want := []string{"New Session  n", "Resume Session", "New Worktree  w", "Pin Project  p"}; !slices.Equal(tips, want) {
		t.Fatalf("the heading's buttons: %q want %q", tips, want)
	}

	m.ag.l.sel = 0
	press(m, "n")

	if m.modal == nil || m.modal.title != "New session in "+filepath.Base(m.ws) {
		t.Fatalf("n on the heading asks only for the harness: %+v", m.modal)
	}

	m.modal = nil
	o := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == other })
	i := m.colOf(viewAgents)
	x := m.colRect(i).x + ansi.StringWidth(" ▾ ○ "+filepath.Base(other)+"  ")
	click(m, x+1, m.bodyTop(viewAgents)+o, tea.MouseLeft)

	if m.ws != other || m.ag.collapsed[other] {
		t.Fatalf("a click on the branch switches to it, folding nothing: ws %q", m.ws)
	}

	m.ag.l.sel = 0
	press(m, "enter")

	if m.ws != m.wss[0].Path || m.ag.collapsed[m.wss[0].Project] {
		t.Fatalf("enter on the heading switches to its checkout, as its row's did: ws %q", m.ws)
	}

	click(m, x-3, m.bodyTop(viewAgents)+o, tea.MouseLeft)

	if m.ws != other || m.ag.collapsed[other] {
		t.Fatalf("a click on the name switches to its checkout, as enter, folding nothing: ws %q", m.ws)
	}

	click(m, m.colRect(i).x+1, m.bodyTop(viewAgents)+o, tea.MouseLeft)

	if !m.ag.collapsed[other] || slices.ContainsFunc(m.ag.rows(m), func(r agRow) bool { return r.project == other && r.merged() }) {
		t.Fatal("a click on the chevron folds it, the branch with it")
	}

	m.wss = append(m.wss, proto.Workspace{Path: t.TempDir(), Project: m.wss[0].Project, Branch: "feat"})
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "s3", Workspace: m.wss[len(m.wss)-1].Path, Agent: "codex"}, Status: "idle"})

	rows = m.ag.rows(m)
	if rows[0].merged() || rows[1].kind != agWorkspace || rows[1].ws.Path != m.wss[0].Path {
		t.Fatalf("a linked worktree gives the checkout its row back: %+v", rows[:2])
	}

	head := m.colRect(i).x + 5
	click(m, head, m.bodyTop(viewAgents), tea.MouseLeft)

	if m.ag.collapsed[m.wss[0].Project] || m.ws != m.wss[0].Path {
		t.Fatalf("a click on its name switches to its first worktree, folding nothing: ws %q", m.ws)
	}

	feat := m.wss[len(m.wss)-1].Path
	m.switchWorkspace(feat)
	click(m, head, m.bodyTop(viewAgents), tea.MouseLeft)

	if m.ws != feat || m.ag.l.sel != 0 {
		t.Fatalf("a click on the project in view selects it, staying on its worktree: ws %q, sel %d", m.ws, m.ag.l.sel)
	}

	m.ag.fold(other, true)
	o = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agProject && r.project == other })
	click(m, head, m.bodyTop(viewAgents)+o, tea.MouseLeft)

	if m.ws != other || m.ag.collapsed[other] {
		t.Fatalf("a click on a folded project's name switches to it, opening it: ws %q", m.ws)
	}
}

// TestSpacesNestedWorktrees hangs a worktree made from another one with a
// session under it, after its sessions, on the tree's guides; one whose
// parent runs nothing stays where it was, and a drag of the parent carries
// what hangs under it.
func TestSpacesNestedWorktrees(t *testing.T) {
	m := testModel(t)
	root := m.ws
	m.sessions[0].Agent = "codex"

	add := func(branch, parent, session string) string {
		path := filepath.Join(filepath.Dir(root), branch)
		if parent != "" {
			parent = filepath.Join(filepath.Dir(root), parent)
		}

		m.wss = append(m.wss, proto.Workspace{Path: path, Project: root, Branch: branch, Parent: parent})
		if session != "" {
			m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: session, Name: session, Workspace: path, Agent: "codex"}, Status: "idle"})
		}

		return path
	}

	feat := add("feat", "", "two")
	add("tests", "feat", "three")
	add("e2e", "tests", "four")
	add("docs", "feat", "five")
	add("idle", "", "")
	add("orphan", "idle", "six")
	showView(m, viewAgents)

	want := []string{"⑂ feat", "├─ ○ two", "├─ ⑂ tests", "│  ├─ ○ three", "│  └─ ⑂ e2e", "│     └─ ○ four", "└─ ⑂ docs", "   └─ ○ five", "⑂ orphan", "└─ ○ six", "1 worktree, no session"}

	k := 0
	for line := range strings.SplitSeq(checkWidths(t, m), "\n") {
		if k < len(want) && strings.Contains(line, want[k]) {
			k++
		}
	}

	if k < len(want) {
		t.Fatalf("no line with %q after the ones before it:\n%s", want[k], checkWidths(t, m))
	}

	rows := m.ag.rows(m)
	at := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agWorkspace && r.ws.Path == feat })

	if end := treeEnd(rows, at); rows[end].s.ID != "five" {
		t.Fatalf("feat's drag ends at %+v, want docs' session five", rows[end])
	}
}

// TestSpacesEmptyWorktrees holds the worktrees no session runs in as one row
// under their project: the one left with a session goes on the heading, a
// linked one too, whose menu deletes it; the row opens on a click and stays
// open while one of them is in view.
func TestSpacesEmptyWorktrees(t *testing.T) {
	m := testModel(t)
	root, feat := m.ws, t.TempDir()
	m.sessions[0].Agent, m.sessions[0].Workspace = "codex", feat
	m.ws, m.sess = feat, "s1"
	m.wss = append(m.wss,
		proto.Workspace{Path: feat, Project: root, Branch: "feat"},
		proto.Workspace{Path: t.TempDir(), Project: root, Branch: "old"})
	showView(m, viewAgents)

	kinds := func() (out []int) {
		for _, r := range m.ag.rows(m) {
			if r.kind != agGap {
				out = append(out, r.kind)
			}
		}

		return out
	}

	shut, open := []int{agProject, agSession, agEmpty}, []int{agProject, agSession, agEmpty, agWorkspace, agWorkspace}
	if got := kinds(); !slices.Equal(got, shut) {
		t.Fatalf("rows %v", got)
	}

	if out := checkWidths(t, m); !strings.Contains(out, "⑂ feat") || !strings.Contains(out, "▸ 2 worktrees, no session") {
		t.Fatalf("Sessions:\n%s", out)
	}

	m.ag.l.sel = 0
	if items := m.ag.items(m); !slices.ContainsFunc(items, func(it item) bool { return it.label == "Delete Worktree…" }) {
		t.Fatal("the heading's menu does not delete the linked worktree it holds")
	}

	click(m, m.colRect(m.colOf(viewAgents)).x+6, m.bodyTop(viewAgents)+2, tea.MouseLeft)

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

	m.switchWorkspace(root)

	if r := m.ag.selected(m); !slices.Equal(kinds(), open) || r == nil || r.ws.Path != root {
		t.Fatalf("one of them in view, rows %v, selected %+v", kinds(), r)
	}
}

// TestSpacesFoldedCount counts the sessions a folded project hides on its
// heading; open, its rows say it.
func TestSpacesFoldedCount(t *testing.T) {
	m := testModel(t)
	other := addProject(t, m, "dev", "s2", "s3")
	showView(m, viewAgents)

	m.ag.collapsed[other] = true
	if out := checkWidths(t, m); !strings.Contains(out, "▸ ○ "+filepath.Base(other)) || !strings.Contains(out, " 2 ") {
		t.Fatalf("the folded heading counts its sessions:\n%s", out)
	}

	y := m.bodyTop(viewAgents) + slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.project == other })
	x := m.colRect(m.colOf(viewAgents)).x
	row := func() string { return strings.Split(m.View().Content, "\n")[y] }

	m.Update(tea.MouseMotionMsg{X: x + 5, Y: y})

	if strings.Contains(row(), rowButtonHot().Render(" "+chevron(false))) {
		t.Fatalf("the chevron is raised with the pointer on the name: %q", row())
	}

	m.Update(tea.MouseMotionMsg{X: x + 1, Y: y})

	if !strings.Contains(row(), rowButtonHot().Render(" "+chevron(false))) {
		t.Fatalf("the chevron under the pointer is not a button: %q", row())
	}

	m.ag.collapsed[other] = false
	if out := checkWidths(t, m); strings.Contains(out, " 2 ") {
		t.Fatalf("an open heading counts nothing:\n%s", out)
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
// dim caption of the projects not on top that counts them, folds like a
// project and sinks to the bottom edge; each is one dimmed row with no fold,
// folded or not, ⏎ on it switches into it, nothing moves across the heading,
// and a switch into one opens it.
func TestSpacesNoSessions(t *testing.T) {
	m := testModel(t)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	b1, b2 := addProject(t, m, "main"), addProject(t, m, "main")
	showView(m, viewAgents)

	var shape []string

	rows := m.ag.rows(m)
	for _, r := range rows {
		switch r.kind {
		case agTime:
			shape = append(shape, r.when)
		case agProject:
			shape = append(shape, filepath.Base(r.project))
		case agGap:
			shape = append(shape, "")
		default:
			shape = append(shape, r.s.ID)
		}
	}

	want := []string{filepath.Base(m.ws), "s1", "", bareHead, filepath.Base(b1), filepath.Base(b2)} // nothing under them to set apart
	if shape = slices.Compact(shape); !slices.Equal(shape, want) {                                  // the blank, then the padding that sinks them
		t.Fatalf("rows %q want %q", shape, want)
	}

	head := slices.IndexFunc(rows, func(r agRow) bool { return r.when == bareHead })
	lines := m.ag.lines(m, 40, m.bodyH(viewAgents))

	if l := strings.TrimRight(ansi.Strip(lines[head]), " "); !strings.HasPrefix(l, " ▾ projects") || !strings.HasSuffix(l, " 2") {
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
	if l := ansi.Strip(m.ag.lines(m, 40, m.bodyH(viewAgents))[head+1]); !strings.HasPrefix(l, "     "+filepath.Base(b1)+" ") || rows[head+2].project != b2 {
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

	if !m.ag.collapsed[timeKey(bareHead)] { // the switch into b1 shut it
		m.ag.activate(m, &rows[head])
	}

	if rows := m.ag.rows(m); len(rows) != m.bodyH(viewAgents) || rows[len(rows)-1].when != bareHead {
		t.Fatalf("folded, the heading sits on the bottom edge: %d rows of %d", len(rows), m.bodyH(viewAgents))
	}

	if lines := m.ag.lines(m, 40, m.bodyH(viewAgents)); strings.TrimSpace(ansi.Strip(lines[len(lines)-2])) != "" {
		t.Fatalf("folded, blanks over it, no rule:\n%s", strings.Join(lines, "\n"))
	}

	m.ag.reveal(m, b2)

	if r := m.ag.selected(m); !m.ag.collapsed[timeKey(bareHead)] || r == nil || r.project != b2 {
		t.Fatalf("a switch into one shuts the heading and selects it: %+v", r)
	}

	m.ag.fold(m.wss[0].Project, true)

	rows = m.ag.rows(m)
	if h := slices.IndexFunc(rows, func(r agRow) bool { return r.when == bareHead }); h < 1 || strings.TrimSpace(ansi.Strip(m.ag.lines(m, 40, m.bodyH(viewAgents))[h-1])) != "" {
		t.Fatalf("a folded project over the caption leaves a blank over it: %+v", rows)
	}

	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "s2", Workspace: b2, Agent: "codex"}, Status: "idle"})

	if got := m.ag.topProjects(m); !slices.Equal(got, []string{b1, b2}) { // the folded stays under the caption; b1, switched into, is picked unfolded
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
	if l := ansi.Strip(m.ag.lines(m, 40, h)[0]); strings.Trim(l, "─ ") != "" || m.ag.rowAt(m, rows, 1) != o {
		t.Fatalf("then the gap's rule, the next heading under it: %q", l)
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
	click(m, m.colRect(m.colOf(viewAgents)).x+1, m.bodyTop(viewAgents), tea.MouseLeft)

	if !m.ag.collapsed[other] {
		t.Fatal("a click on the sticky heading folds its project")
	}
}

// TestSpacesGroupByState groups the sessions under their state, the most
// demanding first, each heading counting its own; a row says since when, its
// heading the state, and the line under it where it runs.
func TestSpacesGroupByState(t *testing.T) {
	m := testModel(t)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	now := time.Now()
	m.sessions[0].Updated = now.Add(-3 * time.Hour)
	m.sessions = append(m.sessions,
		proto.Session{SessionSpec: proto.SessionSpec{ID: "s2", Workspace: m.ws, Agent: "claude"}, Status: "blocked", Updated: now},
		proto.Session{SessionSpec: proto.SessionSpec{ID: "s3", Workspace: m.ws, Agent: "claude"}, Status: "idle", Attention: true, Updated: now})
	showView(m, viewAgents)
	press(m, "o")

	i := slices.IndexFunc(m.modal.disp, func(it item) bool { return strings.TrimSpace(it.label) == "Group by State" })
	if i < 0 {
		t.Fatalf("no Group by State in the view menu: %+v", m.modal.disp)
	}

	m.modal.choose(m, i)
	m.st.Settings.SpGroup = "state" // the daemon's state event, which the test has none of

	var heads []string

	rows := m.ag.rows(m)
	for _, r := range rows {
		if r.kind == agTime {
			heads = append(heads, r.when)
		}
	}

	if !slices.Equal(heads, []string{"Blocked", "Done", "Idle"}) || m.sessionsMovable() {
		t.Fatalf("headings %q, the most demanding first; no reorder", heads)
	}

	lines := m.ag.lines(m, 60, m.bodyH(viewAgents))
	if l := strings.TrimRight(ansi.Strip(lines[0]), " "); !strings.HasPrefix(l, " ▾ × Blocked") || !strings.HasSuffix(l, " 1") {
		t.Fatalf("a heading counts its sessions: %q", l)
	}

	s1 := slices.IndexFunc(rows, func(r agRow) bool { return r.s.ID == "s1" })
	if l := ansi.Strip(lines[s1]); !strings.HasSuffix(l, "codex                                            3h ") {
		t.Fatalf("an idle row: its age alone: %q", l)
	}

	if l := strings.TrimRight(ansi.Strip(lines[s1+1]), " "); rows[s1+1].kind != agPlace || !strings.HasSuffix(l, "main · "+filepath.Base(m.ws)) {
		t.Fatalf("under it, where it runs: its branch, then its project: %q", l)
	}

	m.ag.l.sel = s1 + 1
	m.ag.step(m, rows, 1)

	if m.ag.l.sel == s1+1 {
		t.Fatal("the place line is never selected")
	}

	checkWidths(t, m)
}

// TestSpacesGroupByProject lists a project's sessions in one list, the most
// demanding first, each saying its worktree in that worktree's color; a
// worktree no session runs in keeps its row, after them.
func TestSpacesGroupByProject(t *testing.T) {
	m := testModel(t)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	root := m.wss[0].Project
	feat, empty := t.TempDir(), t.TempDir()
	m.wss = append(m.wss,
		proto.Workspace{Path: feat, Project: root, Branch: "fix/woocommerce-currency"},
		proto.Workspace{Path: empty, Project: root, Branch: "feat/idle"})
	m.sessions = append(m.sessions,
		proto.Session{SessionSpec: proto.SessionSpec{ID: "s2", Workspace: feat, Agent: "claude"}, Status: "idle", Attention: true},
		proto.Session{SessionSpec: proto.SessionSpec{ID: "s3", Workspace: feat, Agent: "claude"}, Status: "running"})
	showView(m, viewAgents)
	press(m, "o")

	i := slices.IndexFunc(m.modal.disp, func(it item) bool { return strings.TrimSpace(it.label) == "Group by Project" })
	if i < 0 {
		t.Fatalf("no Group by Project in the view menu: %+v", m.modal.disp)
	}

	m.modal.choose(m, i)
	m.st.Settings.SpGroup = "project" // the daemon's state event, which the test has none of

	var got []string

	rows := m.ag.rows(m)
	for _, r := range rows {
		switch r.kind {
		case agSession:
			got = append(got, r.s.ID)
		case agWorkspace:
			got = append(got, r.ws.Branch)
		case agEmpty:
			got = append(got, agLabel(r))
		}
	}

	if want := []string{"s3", "s2", "s1", "1 worktree, no session"}; !slices.Equal(got, want) || m.sessionsMovable() {
		t.Fatalf("rows %q, want %q: running, done, idle, then the empty worktree; no reorder", got, want)
	}

	if m.wtColor(m.wss[0]) != pal.accent || m.wtColor(m.wss[1]) == m.wtColor(m.wss[2]) {
		t.Fatal("the checkout in the accent, each linked worktree its own color")
	}

	lines := m.ag.lines(m, 60, m.bodyH(viewAgents))
	s3 := slices.IndexFunc(rows, func(r agRow) bool { return r.s.ID == "s3" })

	if l := ansi.Strip(lines[s3]); !strings.Contains(l, "woocommerce-currency running") || strings.Contains(l, "├─") {
		t.Fatalf("a row says its worktree's last path segment, with no tree guide: %q", l)
	}

	m.ag.l.sel = s3
	labels := func() []string {
		var out []string
		for _, it := range m.ag.items(m) {
			out = append(out, it.label)
		}

		return out
	}()

	if !slices.Contains(labels, "Split Sessions") || !slices.Contains(labels, "Delete Worktree…") {
		t.Fatalf("its menu does what its worktree's row would: %q", labels)
	}

	press(m, "/")
	typeText(m, "woocommerce")

	var found []string

	for _, r := range m.ag.rows(m) {
		if r.kind == agSession {
			found = append(found, r.s.ID)
		}
	}

	if !slices.Equal(found, []string{"s3", "s2"}) {
		t.Fatalf("the Filter finds a session by its worktree's branch: %q (query %q)", found, m.query(viewAgents))
	}

	checkWidths(t, m)
}

// TestSpacesUnfoldRunning opens a folded project when one of its sessions
// goes to work; folded again while it works, it stays shut.
func TestSpacesUnfoldRunning(t *testing.T) {
	m := testModel(t)
	other := addProject(t, m, "dev", "s2", "s3")
	showView(m, viewAgents)
	m.ag.fold(other, true)

	set := func(id, status string) {
		next := slices.Clone(m.sessions)
		next[slices.IndexFunc(next, func(s proto.Session) bool { return s.ID == id })].Status = status
		m.Update(sessionsMsg(next))
	}

	set("s2", "blocked")

	if !m.ag.collapsed[other] {
		t.Fatal("only a session going to work opens its folded project, not one waiting for an answer")
	}

	set("s2", "running")

	if m.ag.collapsed[other] || slices.Contains(m.ag.folded, other) {
		t.Fatalf("a session at work opens its folded project: folded %v", m.ag.folded)
	}

	m.ag.fold(other, true)
	set("s2", "running")

	if !m.ag.collapsed[other] {
		t.Fatal("folded again while its session works, the project stays shut")
	}

	set("s3", "running")

	if m.ag.collapsed[other] {
		t.Fatal("another session going to work opens it again")
	}

	m.ag.fold(other, true)
	set("s3", "idle")
	m.Update(reconnectMsg{})
	set("s3", "running")

	if !m.ag.collapsed[other] {
		t.Fatal("an agent a restarted daemon resumes opens nothing")
	}
}

// TestSessionsTailUsedFirst lists the projects not on top under one caption,
// the ones used last first, newest first, those with no session A–Z after
// them, the caption counting them all; a switch into one shuts the caption.
func TestSessionsTailUsedFirst(t *testing.T) {
	m := testModelSized(t, 100, 40)

	var ps []string

	for i := range 5 {
		p := addProject(t, m, "main")
		ps = append(ps, p)
		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: fmt.Sprint("s", i), Workspace: p, Agent: "claude"}, Status: "asleep", Updated: time.Now().Add(time.Duration(i) * time.Minute)})
	}

	ps = append(ps, addProject(t, m, "main")) // no session: last
	showView(m, viewAgents)

	shape := func() []string {
		rows := m.ag.rows(m)

		var got []string

		for _, r := range rows[slices.IndexFunc(rows, agRow.caption):] {
			got = append(got, cmp.Or(r.when, r.project))
		}

		return slices.Compact(got) // the padding
	}

	want := []string{bareHead, ps[4], ps[3], ps[2], ps[1], ps[0], ps[5]}
	if got := shape(); !slices.Equal(got, want) {
		t.Fatalf("tail %q want %q", got, want)
	}

	rows, lines := m.ag.rows(m), m.ag.lines(m, 40, m.bodyH(viewAgents))
	i := slices.IndexFunc(rows, agRow.caption)

	if l := strings.TrimRight(ansi.Strip(lines[i]), " "); !strings.HasPrefix(l, " ▾ projects") || !strings.HasSuffix(l, " 6") {
		t.Fatalf("the caption counts its own: %q", l)
	}

	leaveList(m)
	m.ag.reveal(m, ps[5])

	if !m.ag.collapsed[timeKey(bareHead)] {
		t.Fatal("a switch into a project under the caption shuts it")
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

	clickRow := func(pred func(agRow) bool, dx int) {
		t.Helper()

		i := slices.IndexFunc(m.ag.rows(m), pred)
		if i < 0 {
			t.Fatal("no such row")
		}

		col := m.colOf(viewAgents)
		click(m, m.colRect(col).x+dx, m.bodyTop(viewAgents)+i-m.ag.l.top, tea.MouseLeft)
	}

	clickRow(func(r agRow) bool { return r.kind == agProject && r.project == p }, 8) // its name, not the chevron
	m.Update(tea.MouseMotionMsg{X: 60, Y: 5})

	if r := m.ag.selected(m); m.sess != "p1" || r == nil || !r.shows(p) || r.tail {
		t.Fatalf("a switch into it selects its row on top: sess %q, %+v", m.sess, r)
	}

	clickRow(func(r agRow) bool { return r.kind == agProject && r.project == q }, 1) // the chevron: open in place
	clickRow(func(r agRow) bool { return r.kind == agSession && r.s.ID == "q1" }, 8)

	if r := m.ag.selected(m); m.sess != "q1" || r == nil || r.s.ID != "q1" || !r.tail {
		t.Fatalf("the session clicked stays under the pointer: sess %q, %+v", m.sess, r)
	}

	m.Update(tea.MouseMotionMsg{X: 60, Y: 5})

	if r := m.ag.selected(m); m.sess != "q1" || r == nil || r.kind != agSession || r.s.ID != "q1" || r.tail {
		t.Fatalf("the session clicked stays selected, on top: sess %q, %+v", m.sess, r)
	}
}

// TestSessionsSelectionSinks keeps the selection on a project that sinks
// under Other Projects as its last session falls asleep: on its row there,
// not on the blank rows that pin the tail down.
func TestSessionsSelectionSinks(t *testing.T) {
	m := testModelSized(t, 100, 30)
	p := addProject(t, m, "main", "a1")
	showView(m, viewAgents)

	m.ag.l.sel = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agSession && r.s.ID == "a1" })
	next := slices.Clone(m.sessions)
	next[slices.IndexFunc(next, func(s proto.Session) bool { return s.ID == "a1" })].Status = "asleep"
	m.Update(sessionsMsg(next))

	if r := m.ag.selected(m); r == nil || r.kind != agProject || r.project != p || !r.tail {
		t.Fatalf("the selection goes with its project under the caption: %+v", r)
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
// folder's name too, and one under Other Projects stays there, under the
// caption. ⏎ opens the first one found, a session before a heading, and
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
		{"claude", searchText(agRow{kind: agSession, s: proto.Session{SessionSpec: proto.SessionSpec{Agent: "claude"}, Program: "claude"}}), false},
		{"shell", searchText(agRow{kind: agSession, s: proto.Session{SessionSpec: proto.SessionSpec{Agent: "shell"}, Title: "Pyenv"}}), false},
		{"other", searchText(agRow{kind: agTime, when: bareHead}), false},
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
			case agTime:
				out = append(out, r.when)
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

	if got := found(); !m.filters[viewAgents].on || !slices.Equal(got, []string{"ssd.stengl.sk", "pr", "map"}) {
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

	if got := found(); !slices.Equal(got, []string{bareHead, "cloudflare-iac", "cf"}) {
		t.Fatalf("one asleep is found where it lists, under the caption: %q", got)
	}

	press(m, "enter")

	if f := m.filters[viewAgents]; f.on || m.sess != "cf" {
		t.Fatalf("⏎ opens the session found and clears the filter: on %v, sess %q", f.on, m.sess)
	}

	if r := m.ag.selected(m); r == nil || r.s.ID != "cf" || r.tail {
		t.Fatalf("the session opened stays selected, its project on top now: %+v", r)
	}

	click(m, 2, 2, tea.MouseLeft) // back on Sessions from the session opened
	search("ssd")

	x, y := screenAt(t, m, "orches")
	click(m, x, y, tea.MouseLeft)

	if r := m.ag.selected(m); m.filters[viewAgents].on || m.sess != "map" || r == nil || r.s.ID != "map" {
		t.Fatalf("a click on a session found opens it and clears the filter: on %v, sess %q, %+v", m.filters[viewAgents].on, m.sess, r)
	}

	for _, c := range []struct{ q, project string }{{"ssd", "ssd.stengl.sk"}, {"super", "super.dental"}} { // the project in view, then another
		click(m, 2, 2, tea.MouseLeft)
		search(c.q)

		x, y := screenAt(t, m, "○ "+c.project)
		click(m, x+2, y, tea.MouseLeft)

		if m.filters[viewAgents].on || filepath.Base(m.projectOf(m.ws)) != c.project {
			t.Fatalf("a click on project %s found switches to it and clears the filter: on %v, ws %q", c.project, m.filters[viewAgents].on, m.ws)
		}
	}
}

// TestSpacesPinProject: p pins the selected project, which stays in the tree,
// on top and open, with no Pinned section over it, and p again unpins it.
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
	press(m, "p")

	if r := m.ag.selected(m); !slices.Equal(m.st.Pinned, []string{other}) || r == nil || r.kind != agProject || r.project != other {
		t.Fatalf("p pins the project, the selection stays on it: %v %+v", m.st.Pinned, r)
	}

	if slices.ContainsFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agTime && r.when == "Pinned" }) || !slices.Contains(m.ag.topProjects(m), other) {
		t.Fatalf("no Pinned section, the project on top: %q", m.ag.topProjects(m))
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

// TestSpacesPinProjectButton: a project heading's pin at its right end shows
// under the pointer with its tip, pins the project on a click, and stays lit
// off the pointer.
func TestSpacesPinProjectButton(t *testing.T) {
	m := testModel(t)
	other := addProject(t, m, "main", "o1")
	showView(m, viewAgents)

	w, name := m.bodyW(viewAgents), filepath.Base(other)
	headings := func() (out []string) {
		for _, l := range m.ag.lines(m, w, m.bodyH(viewAgents)) {
			if l = ansi.Strip(l); strings.Contains(l, name) {
				out = append(out, l)
			}
		}

		return out
	}

	if hs := headings(); len(hs) != 1 || strings.Contains(hs[0], "⊙") {
		t.Fatalf("an unpinned heading off the pointer shows no pin: %q", hs)
	}

	rows := m.ag.rows(m)
	i := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == other })
	pin, _ := hit(m.ag.actions(m, rows[i], w), w-1)
	x, y := m.colRect(m.colOf(viewAgents)).x+pin.x+1, m.bodyTop(viewAgents)+i
	m.Update(tea.MouseMotionMsg{X: x, Y: y})

	if hs := headings(); !strings.HasSuffix(hs[0], " ⊙ ") || m.tip != "Pin Project  p" {
		t.Fatalf("the hovered heading ends in its pin, its tip under the pointer: %q, tip %q", hs, m.tip)
	}

	click(m, x, y, tea.MouseLeft)
	m.Update(tea.MouseMotionMsg{X: x, Y: m.bodyTop(viewAgents) + m.bodyH(viewAgents) - 1})

	if hs := headings(); !slices.Equal(m.st.Pinned, []string{other}) || len(hs) != 1 || !strings.HasSuffix(hs[0], " ⊙ ") {
		t.Fatalf("the click pins the project, its heading lit off the pointer: %v %q", m.st.Pinned, hs)
	}

	checkWidths(t, m)
}

// TestSessionsPickedTopExpires puts a project with no session on top after a
// switch into it, draws it, and sinks it back under Other Projects once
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
		t.Fatal("a project with no session starts under Other Projects")
	}

	m.ag.fold(p, true) // folded once, back when it had a session
	m.ag.reveal(m, p)

	if !onTop() {
		t.Fatal("a switch into a project with no session puts it on top")
	}

	if lines := m.ag.lines(m, 40, m.bodyH(viewAgents)); !strings.Contains(ansi.Strip(strings.Join(lines, "\n")), filepath.Base(p)) {
		t.Fatalf("the picked project is drawn:\n%s", strings.Join(lines, "\n"))
	}

	rows := m.ag.rows(m)
	if i := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == p }); rows[i].bare {
		t.Fatal("the picked project on top draws as a bare place, not as an active heading")
	}

	m.ag.picked[p] = time.Now().Add(-pickFor) // the time is up

	if onTop() {
		t.Fatal("no session started in time: it sinks back under Other Projects")
	}
}

// TestSessionsPinHoldsOpen keeps a pinned project on top: not under Recent or
// Other Projects, and a fold shuts it in place. Unpinned, folded, it goes
// under Other Projects.
func TestSessionsPinHoldsOpen(t *testing.T) {
	m := testModelSized(t, 100, 40)

	var ps []string

	for i := range 4 {
		p := addProject(t, m, "main")
		ps = append(ps, p)
		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: fmt.Sprint("s", i), Workspace: p, Agent: "claude"}, Status: "asleep", Updated: time.Now().Add(time.Duration(i) * time.Minute)})
	}

	showView(m, viewAgents)

	// tree splits the projects under Sessions' tree by the caption: on top, below it.
	tree := func() (top, below []string) {
		rows := m.ag.rows(m)
		k := slices.IndexFunc(rows, agRow.caption)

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

	m.ag.reveal(m, ps[0])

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

	m.st.Pinned = nil

	if _, below := tree(); !slices.Contains(below, ps[0]) || !slices.Contains(below, ps[1]) {
		t.Fatalf("unpinned and folded, it goes under Other Projects: %q", below)
	}
}

// TestSessionsLastClosedStaysOnTop closes the last session of a project: it
// stays on top, not under Other Projects, until pickFor is up.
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
		t.Fatal("nothing started in time: it sinks back under Other Projects")
	}
}

// calmModel is a model with 60 sessions of one project in a panel of 15 rows,
// s00 used last, sorted by use. The pointer and the keyboard are elsewhere.
func calmModel(t *testing.T) *Model {
	t.Helper()

	m := testModelSized(t, 100, 20)
	m.st.Settings.SpSort = "updated"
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
		x, y := m.colRect(m.colOf(viewAgents)).x+8, m.bodyTop(viewAgents)+6
		aimed := m.ag.rows(m)[6].s.ID

		m.Update(used(m, fmt.Sprintf("s%02d", i)))
		click(m, x, y, tea.MouseLeft)
		missed += b2i(m.sess != aimed)
	}

	if moved+jumped+missed > 0 {
		t.Fatalf("the selected row left its line %d times of 51, the scrolled list jumped %d of 60, %d clicks of 40 missed", moved, jumped, missed)
	}
}

// TestSessionsOrderHeld holds the order while the pointer is over the list or
// the keyboard in it: a session used stays where it is, a new one comes in,
// one gone goes; both left, or a pin asked for, it settles.
func TestSessionsOrderHeld(t *testing.T) {
	m := calmModel(t)
	first := func(n int) string {
		var ids []string

		for _, r := range m.ag.rows(m) {
			if r.kind == agSession {
				ids = append(ids, r.s.ID)
			}
		}

		return strings.Join(ids[:n], " ")
	}

	m.Update(tea.MouseMotionMsg{X: m.colRect(m.colOf(viewAgents)).x + 5, Y: m.bodyTop(viewAgents) + 3})
	m.Update(used(m, "s02"))

	if got := first(3); got != "s00 s01 s02" {
		t.Fatalf("under the pointer a session used moves: %s", got)
	}

	next := slices.DeleteFunc(used(m, "s02"), func(s proto.Session) bool { return s.ID == "s00" })
	next = append(next, proto.Session{SessionSpec: proto.SessionSpec{ID: "new", Workspace: m.ws, Agent: "codex"}, Status: "running", Updated: time.Now()})
	m.Update(next)

	if got := first(3); got != "new s01 s02" {
		t.Fatalf("a new session comes in, one gone goes, the rest stays: %s", got)
	}

	m.focus = m.colOf(viewAgents)
	m.Update(tea.MouseMotionMsg{X: 60, Y: 5})

	if got := first(3); got != "new s01 s02" {
		t.Fatalf("the pointer left, the keyboard is still in it: %s", got)
	}

	m.focus = onMain
	m.Update(tea.MouseMotionMsg{X: 61, Y: 5})

	if got := first(3); got != "new s02 s01" {
		t.Fatalf("both left, the order settles: %s", got)
	}

	m.focus = m.colOf(viewAgents)
	m.ag.l.sel = 0
	m.Update(used(m, "s05"))
	press(m, "p")

	if got := first(3); got != "s05 new s02" {
		t.Fatalf("a pin settles the order: %s", got)
	}

	m.ag.l.sel = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.s.ID == "new" })
	m.Update(used(m, "s09"))
	press(m, "x", "enter")
	m.Update(sessionsMsg(slices.DeleteFunc(slices.Clone(m.sessions), func(s proto.Session) bool { return s.ID == "new" })))

	if got := first(3); got != "s09 s05 s02" {
		t.Fatalf("a kill settles the order once the session is gone: %s", got)
	}
}
