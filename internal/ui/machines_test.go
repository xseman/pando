package ui

import (
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// machinesModel has box reached, with a session, and beast not.
func machinesModel(t *testing.T) *Model {
	t.Helper()

	m := testModelSized(t, 140, 34)
	root := m.wss[0].Path
	t.Setenv("HOME", filepath.Dir(root))

	m.st.Settings.Hosts = []string{"box", "beast"}
	m.hosts = []proto.Host{
		{Name: "box", State: "connected", Home: "/home/b", System: "linux/arm64", Version: "v1.2.0"},
		{Name: "beast", State: "unreachable", Error: "ssh: connect to host beast port 22: timed out"},
	}
	there := "/home/b/" + filepath.Base(root)
	m.wss = append(m.wss, proto.Workspace{Path: "box:" + there, Project: "box:" + there, Branch: "main", Main: true})
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r1", Workspace: "box:" + there, Agent: "codex"}, Status: "running"})
	m.found = []proto.HostCandidate{{Name: "build", Addr: "me@build.lan", From: "ssh config", Version: "1.2.0"}, {Name: "nas", From: "Tailscale", Offline: true}}

	return m
}

func plainLines(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = ansi.Strip(l)
	}

	return strings.Join(out, "\n")
}

// TestMachinesView: Machines is a column's view, not a tab of Sessions'
// header: each machine's state, why one is not reached, its projects under
// it, folded by hand, and what can be added; a click on a machine opens its
// page, the keyboard staying on the list, one on a project switches to it.
func TestMachinesView(t *testing.T) {
	m := machinesModel(t)

	if slices.ContainsFunc(m.headTabs(viewAgents, 46), func(tb tab) bool { return tb.v == viewMachines }) || m.colOf(viewMachines) < 0 {
		t.Fatalf("Machines is a tab of Sessions' header, or in no column")
	}

	got := plainLines(m.mc.lines(m, 46, 14))
	there := "     " + filepath.Base(m.wss[0].Path)

	for _, want := range []string{"This Machine", "@ box  ", " 1 running", "1 project, no session", there, "× ", "unreachable", "port 22: timed out", "FOUND", "build  pando 1.2.0", "nas", "+ Add"} {
		if !strings.Contains(got, want) {
			t.Fatalf("Machines lacks %q:\n%s", want, got)
		}
	}

	runInto(m, m.showView(viewMachines))

	if !m.shown(viewMachines) || m.pv.kind == pvMachines || m.focus != m.colOf(viewMachines) {
		t.Fatalf("shown %v, page %q, focus %d", m.shown(viewMachines), m.pv.kind, m.focus)
	}

	checkWidths(t, m)

	box := slices.IndexFunc(m.mc.rows(m), func(r mcRow) bool { return r.kind == mcMachine && r.mc.host == "box" })
	m.mc.l.sel = box
	m.mc.key(m, tea.KeyPressMsg{Code: tea.KeyLeft})

	if slices.ContainsFunc(m.mc.rows(m), func(r mcRow) bool { return r.kind == mcProject && r.mc.host == "box" }) || m.mc.l.sel != box {
		t.Fatalf("← on box leaves its projects:\n%s", plainLines(m.mc.lines(m, 46, 14)))
	}

	m.mc.key(m, tea.KeyPressMsg{Code: tea.KeyRight})

	found := m.found
	m.found = nil // with none to add, a row to type one
	m.mc.l.sel = slices.IndexFunc(m.mc.rows(m), func(r mcRow) bool { return r.kind == mcAdd })
	m.mc.key(m, tea.KeyPressMsg{Code: tea.KeyLeft})

	if m.mc.shut[""] || m.mc.rows(m)[m.mc.l.sel].kind != mcAdd {
		t.Fatal("← on Add Machine folds This Machine")
	}

	m.found = found
	m.mc.l.sel = box
	m.mc.key(m, tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.pv.kind != pvMachines || m.pv.mach.host != "box" || m.focus != m.colOf(viewMachines) {
		t.Fatalf("⏎ on box opened %q at %q, focus %d", m.pv.kind, m.pv.mach.host, m.focus)
	}

	project := slices.IndexFunc(m.mc.rows(m), func(r mcRow) bool { return r.kind == mcProject && r.mc.host == "box" })
	m.mc.l.sel = project

	if cmd := m.mc.key(m, tea.KeyPressMsg{Code: tea.KeyEnter}); cmd == nil {
		t.Fatal("⏎ on box's project does nothing")
	}
}

// TestMachinesNames: a machine's name shows whole in the narrowest column,
// its state left out where both do not fit; the projects with no session are
// in one row that opens on them; a machine found is added by ⏎ or a click on
// its + Add, not by one on its name.
func TestMachinesNames(t *testing.T) {
	m := machinesModel(t)
	root := m.wss[0].Path
	m.hosts[1].Name = "me@build-server.example"
	m.st.Projects = []string{root, root + "-b", root + "-c"}
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "s1", Workspace: root, Agent: "codex"}, Status: "running"},
		proto.Session{SessionSpec: proto.SessionSpec{ID: "s2", Workspace: root, Agent: "codex"}, Status: "blocked"})

	runInto(m, m.showView(viewMachines))

	got := plainLines(m.mc.lines(m, 30, 20))
	for _, want := range []string{"This Machine   1 blocked", "me@build-server.example", "▸ 2 projects, no session"} {
		if !strings.Contains(got, want) {
			t.Fatalf("Machines lacks %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "unreach") || strings.Contains(got, filepath.Base(root)+"-b") {
		t.Fatalf("a state over a name, or a project with no session:\n%s", got)
	}

	at := func(kind mcKind) int {
		return slices.IndexFunc(m.mc.rows(m), func(r mcRow) bool { return r.kind == kind })
	}
	listed := func() bool { return strings.Contains(plainLines(m.mc.lines(m, 30, 20)), filepath.Base(root)+"-b") }

	for _, c := range []struct {
		key  string
		open bool
	}{{"enter", true}, {"enter", false}, {"right", true}, {"left", false}} {
		m.mc.l.sel = at(mcIdle)
		m.mc.key(m, keyMsg(c.key))

		if listed() != c.open {
			t.Fatalf("%s on the projects with no session: open %v", c.key, !c.open)
		}
	}

	y, w := at(mcFound), m.colRect(m.colOf(viewMachines)).w
	m.mc.l.top = 0

	if m.mc.mouse(m, tea.MouseClickMsg{Button: tea.MouseLeft}, 6, y) != nil || m.mc.l.sel != y {
		t.Fatal("a click on a found machine's name does more than select it")
	}

	if m.mc.mouse(m, tea.MouseClickMsg{Button: tea.MouseLeft}, w-3, y) == nil || m.mc.key(m, keyMsg("enter")) == nil {
		t.Fatal("+ Add or ⏎ adds no machine")
	}
}

// TestMachinesPage: the page's table, the selected machine's projects and
// buttons, and a machine found that turns out to have no pando offering
// Install and Add.
// TestAddMachine: adding asks in a picker of what was found, anything typed
// added as it is; one without pando asks to install next; esc leaves the
// page open; Explorer's bar has a chip that shows it in its place.
func TestAddMachine(t *testing.T) {
	m := machinesModel(t)
	_ = m.openMachines("")

	press(m, "a")

	if m.modal == nil || m.modal.title != addMachineTitle || !slices.ContainsFunc(m.modal.items, func(it item) bool { return it.label == "build" }) {
		t.Fatalf("a on the page: %+v", m.modal)
	}

	typeText(m, "me@lab")
	press(m, "enter")

	if m.modal != nil || !slices.ContainsFunc(m.found, func(c proto.HostCandidate) bool { return c.Name == "me@lab" }) {
		t.Fatalf("typed and ⏎: modal %+v, found %+v", m.modal, m.found)
	}

	_ = m.onAdded(addedMsg{name: "me@lab", err: errors.New(proto.NoPando)})

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "Copy this pando to me@lab") {
		t.Fatalf("no pando there: %+v", m.modal)
	}

	m.modal = nil
	press(m, "esc")

	if m.pv.kind != pvMachines {
		t.Fatalf("esc closed the page: %q", m.pv.kind)
	}

	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))
	_ = m.openMachines("")
	_ = m.splitEditor(sideRight) // in a group of its own beside another tab it still draws the page

	if out := checkWidths(t, m); !strings.Contains(out, "PROJECTS") || m.grid.g != nil {
		t.Fatalf("the page split off is blank:\n%s", out)
	}

	m.setSettings(map[string]any{"left": proto.Columns{{Views: []string{"files", "git", "agents"}}}})
	showView(m, viewFiles)

	tabs := m.tabs(m.colOf(viewFiles))

	i := slices.IndexFunc(tabs, func(tb tab) bool { return tb.v == viewMachines })
	if i < 0 {
		t.Fatalf("Explorer's bar has no Machines chip: %+v", tabs)
	}

	click(m, m.colRect(m.colOf(viewFiles)).x+tabs[i].x, 0, tea.MouseLeft)

	if !m.shown(viewMachines) || m.shown(viewFiles) {
		t.Fatal("the chip does not show Machines in Explorer's place")
	}
}

// TestUpdateHost: a host whose pando is too old to follow offers its update,
// on the page and in the tab, behind a question.
func TestUpdateHost(t *testing.T) {
	m := machinesModel(t)
	m.hosts[1] = proto.Host{Name: "beast", State: "unreachable", Error: "its pando is older than this one: update it there", Old: true}
	_ = m.openMachines("beast")

	m.pv.mach.body(m, 120, 40)
	press(m, "m")

	if m.modal == nil || !slices.ContainsFunc(m.modal.items, func(it item) bool { return it.label == "Update pando" }) {
		t.Fatalf("the page's ⋯ offers no update: %+v", m.modal)
	}

	m.modal = nil
	press(m, "u")

	if m.modal == nil || m.modal.title != "Update pando on beast?" {
		t.Fatalf("u on the page: %+v", m.modal)
	}

	m.modal = nil
	m.mc.l.sel = slices.IndexFunc(m.mc.rows(m), func(r mcRow) bool { return r.mc.host == "beast" })
	m.mc.key(m, tea.KeyPressMsg{Code: 'u', Text: "u"})

	if m.modal == nil || m.modal.title != "Update pando on beast?" {
		t.Fatalf("u in the tab: %+v", m.modal)
	}

	// box is reached: its pando may be an older dev build all the same.
	m.modal = nil
	m.mc.l.sel = slices.IndexFunc(m.mc.rows(m), func(r mcRow) bool { return r.mc.host == "box" })
	m.mc.key(m, tea.KeyPressMsg{Code: 'u', Text: "u"})

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "Update pando on box") {
		t.Fatalf("u on box: %+v", m.modal)
	}
}

func TestMachinesPage(t *testing.T) {
	m := machinesModel(t)
	_ = m.openMachines("box")

	body := plainLines(m.pv.mach.body(m, 120, 40))
	for _, want := range []string{"@ box", "● connected", "linux/arm64 · pando v1.2.0 · /home/b · 1 session", "PROJECTS", "SESSIONS", "New Session  n", " ⋯ ", "+ Add Project…"} {
		if !strings.Contains(body, want) {
			t.Fatalf("the page lacks %q:\n%s", want, body)
		}
	}

	if !regexp.MustCompile(`└─ \S+ codex`).MatchString(body) || !slices.Contains(keys(m.pv.mach.rows(m, 120)), "s:box:r1") {
		t.Fatalf("box's session is not under its project:\n%s", body)
	}

	if strings.Contains(body, "This Machine") || strings.Contains(body, "beast") {
		t.Fatalf("the page lists the other machines, the tab's job:\n%s", body)
	}

	press(m, "m")

	if m.modal == nil || !slices.ContainsFunc(m.modal.items, func(it item) bool { return it.label == "Reconnect" }) || slices.ContainsFunc(m.modal.items, func(it item) bool { return it.label == "Add Project…" }) {
		t.Fatalf("⋯ on box: %+v", m.modal)
	}

	m.modal = nil

	press(m, "right")

	if r := m.mc.selected(m); r == nil || r.mc.host != "beast" {
		t.Fatalf("→ to beast leaves Machines on %+v", r)
	}

	if body := plainLines(m.pv.mach.body(m, 120, 40)); !strings.Contains(body, "port 22: timed out") || !strings.Contains(body, "unreachable") {
		t.Fatalf("→ to beast:\n%s", body)
	}

	press(m, "right")

	if body := plainLines(m.pv.mach.body(m, 120, 40)); !strings.Contains(body, "This Machine") || strings.Contains(body, "this machine") || strings.Contains(body, "connected") {
		t.Fatalf("→ round to this machine:\n%s", body)
	}

	_ = m.openMachines("box")

	checkWidths(t, m)

	m.wss = append(m.wss, proto.Workspace{Path: "box:/home/b/zeta", Project: "box:/home/b/zeta", Branch: "main", Main: true})
	m.pv.mach.sel = "p:box:/home/b/zeta"
	m.pv.mach.key(m, tea.KeyPressMsg{Code: 'n', Text: "n"})

	if m.modal == nil || !strings.Contains(m.modal.title, "zeta") || m.modal.tab != 1 {
		t.Fatalf("n on box's zeta opened %+v", m.modal)
	}

	m.modal = nil
	m.onAdded(addedMsg{name: "build", install: true})

	if slices.ContainsFunc(m.found, func(c proto.HostCandidate) bool { return c.Name == "build" }) {
		t.Fatal("build is still one to add")
	}

	if m.pv.mach.host != "build" {
		t.Fatalf("after the add the page shows %q", m.pv.mach.host)
	}

	_ = m.openMachines("box")
	m.pv.mach.body(m, 120, 40)

	for range 20 { // the keyboard stays on the rows it can act on: Add Project is box's last
		m.pv.mach.key(m, tea.KeyPressMsg{Code: tea.KeyDown})
	}

	if m.pv.mach.sel != "add" {
		t.Fatalf("the last row: %q", m.pv.mach.sel)
	}

	_ = m.openMachines("box")
	m.pv.mach.body(m, 120, 40)

	at := slices.IndexFunc(m.pv.mach.hits, func(h pageHit) bool { return h.key == "s:box:r1" })
	if at < 0 || m.pv.mach.mouse(m, tea.MouseClickMsg{Button: tea.MouseLeft}, 10, m.pv.mach.hits[at].y) == nil {
		t.Fatal("a click on box's session does not open it")
	}

	// New Session starts in a project of the machine, never in the one
	// Sessions has selected here: from the session row, Add Project, or
	// the machine's row in the view.
	_ = m.openMachines("box")
	m.ag.l.sel = -1 // nothing selected in Sessions: the machine has its own projects

	for _, sel := range []string{"s:box:r1", "add"} {
		m.modal, m.pv.mach.sel = nil, sel
		_ = m.newSessionFromPage("box")

		if m.modal == nil || !strings.Contains(m.modal.title, filepath.Base(m.wss[0].Path)) || m.modal.tab != 1 {
			t.Fatalf("n at %q on box opened %+v", sel, m.modal)
		}
	}
}

// TestNewSessionOnMachine: with a host reached, a new session's picker has
// the machines as tabs; the same worktree there is where it starts, and a
// project not there says pando makes it.
func TestNewSessionOnMachine(t *testing.T) {
	m := machinesModel(t)
	root := m.wss[0].Path

	_ = m.harnessPicker(root)

	if m.modal == nil || !slices.Equal(m.modal.tabs, []string{thisMachine, icRemote.s() + " box"}) || m.modal.tab != 0 {
		t.Fatalf("the picker's tabs: %+v", m.modal)
	}

	m.modal = nil

	_ = m.harnessPicker(root)
	_ = m.modal.setTab(m, 1)

	if !strings.Contains(m.modal.note, "on box") {
		t.Fatalf("box's tab note: %q", m.modal.note)
	}

	if path, _ := m.wsOn(root, "box"); path != "box:/home/b/"+filepath.Base(root) {
		t.Fatalf("wsOn box = %q", path)
	}

	m.hosts = append(m.hosts, proto.Host{Name: "box2", State: "connected", Home: "/home/c"})

	if path, note := m.wsOn("box:/home/b/"+filepath.Base(root), "box2"); path != "" || !strings.Contains(note, "make it on this machine first") {
		t.Fatalf("from box to box2: %q %q", path, note)
	}

	m.wss = m.wss[:1]

	if path, note := m.wsOn(root, "box"); path != "" || !strings.Contains(note, "pando finds it there by its origin") {
		t.Fatalf("a project not on box: %q %q", path, note)
	}
}
