package ui

import (
	"cmp"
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

// TestMachinesStrip: the page's top lists every machine by name, the one shown
// bold and × before one not reached; a click on one shows it, one on + add lists what can
// be added, and in a narrow editor they take more rows, each name whole.
func TestMachinesStrip(t *testing.T) {
	m := machinesModel(t)
	m.hosts[1].Name = "me@build-server.example"
	_ = m.openMachines("")

	strip := func(w int) string { return ansi.Strip(m.mp.body(m, w, 40)[0]) }

	if got, want := strings.TrimSpace(strip(120)), "This Machine   box   × me@build-server.example   + add"; got != want {
		t.Fatalf("the strip is %q, want %q", got, want)
	}

	if top := m.mp.body(m, 120, 40)[0]; !strings.Contains(top, bold.Render(thisMachine)) || strings.Contains(top, bold.Render("box")) {
		t.Fatalf("the machine shown alone is bold: %q", top)
	}

	clickOn := func(text string) {
		y := bodyY(t, m, text)
		before, _, _ := strings.Cut(strings.Split(checkWidths(t, m), "\n")[y], text)
		m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: ansi.StringWidth(before), Y: y})
	}

	clickOn("box   ×")

	if m.mp.host != "box" || !strings.Contains(checkWidths(t, m), "linux/arm64") {
		t.Fatalf("a click on box shows %q", m.mp.host)
	}

	clickOn("+ add")

	if m.modal == nil || m.modal.title != addMachineTitle {
		t.Fatalf("+ add opened %+v", m.modal)
	}

	m.modal = nil
	narrow := plainLines(m.mp.body(m, 40, 40)[:4])

	if strings.Contains(strip(40), "example") || !strings.Contains(narrow, "× me@build-server.example") || !strings.Contains(narrow, "+ add") {
		t.Fatalf("in 40 cells:\n%s", narrow)
	}
}

// TestAddMachine: adding asks in a picker of what was found, anything typed
// added as it is; one without pando asks to install next; esc closes the
// page.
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

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "Install pando in me@lab") {
		t.Fatalf("no pando there: %+v", m.modal)
	}

	m.modal = nil
	press(m, "esc")

	if m.pv.kind != "" {
		t.Fatalf("esc leaves the page open: %q", m.pv.kind)
	}

	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))
	_ = m.openMachines("")
	_ = m.splitEditor(sideRight) // in a group of its own beside another tab it still draws the page

	if out := checkWidths(t, m); !strings.Contains(out, "This Machine") || !strings.Contains(out, "+ add") || m.grid.g != nil {
		t.Fatalf("the page split off is blank:\n%s", out)
	}
}

// TestUpdateHost: a host whose pando is too old to follow offers its update
// behind a question, as one reached does.
func TestUpdateHost(t *testing.T) {
	m := machinesModel(t)
	m.hosts[1] = proto.Host{Name: "beast", State: "unreachable", Error: "its pando is older than this one: update it there", Old: true}
	_ = m.openMachines("beast")

	m.mp.body(m, 120, 40)
	press(m, "m")

	if m.modal == nil || !slices.ContainsFunc(m.modal.items, func(it item) bool { return it.label == "Update pando" }) {
		t.Fatalf("the page's menu offers no update: %+v", m.modal)
	}

	m.modal = nil
	press(m, "u")

	if m.modal == nil || m.modal.title != "Update pando on beast?" {
		t.Fatalf("u on the page: %+v", m.modal)
	}

	// box is reached: its pando may be an older dev build all the same.
	m.modal = nil
	_ = m.openMachines("box")
	press(m, "u")

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "Update pando on box") {
		t.Fatalf("u on box: %+v", m.modal)
	}
}

// TestMachinesPage: the selected machine's line, projects and sessions, its
// menu and keys, and New Session in a project of that machine.
func TestMachinesPage(t *testing.T) {
	m := machinesModel(t)
	_ = m.openMachines("box")

	body := plainLines(m.mp.body(m, 120, 40))
	for _, want := range []string{"This Machine   box   × beast   + add", "linux/arm64 · pando v1.2.0 · /home/b · 1 session · 1 running", "+ Add Project…"} {
		if !strings.Contains(body, want) {
			t.Fatalf("the page lacks %q:\n%s", want, body)
		}
	}

	if !regexp.MustCompile(`(?m)^ {4}\S+ codex`).MatchString(body) || !slices.Contains(keys(m.mp.rows(m, 120)), "s:box:r1") {
		t.Fatalf("box's session is not under its project:\n%s", body)
	}

	press(m, "m")

	if m.modal == nil || !slices.ContainsFunc(m.modal.items, func(it item) bool { return it.label == "Reconnect" }) || slices.ContainsFunc(m.modal.items, func(it item) bool { return it.label == "Add Project…" }) {
		t.Fatalf("m on box: %+v", m.modal)
	}

	m.modal = nil

	press(m, "right")

	if body := plainLines(m.mp.body(m, 120, 40)); m.mp.host != "beast" || !strings.Contains(body, "unreachable · port 22: timed out") || strings.Contains(body, "0 sessions") {
		t.Fatalf("→ to beast:\n%s", body)
	}

	press(m, "right")

	if body := plainLines(m.mp.body(m, 120, 40)); m.mp.host != "" || !strings.Contains(body, "pando "+cmp.Or(m.upd.Current, "–")) {
		t.Fatalf("→ round to this machine:\n%s", body)
	}

	_ = m.openMachines("box")

	checkWidths(t, m)

	m.wss = append(m.wss, proto.Workspace{Path: "box:/home/b/zeta", Project: "box:/home/b/zeta", Branch: "main", Main: true})
	m.mp.sel = "p:box:/home/b/zeta"
	m.mp.key(m, tea.KeyPressMsg{Code: 'n', Text: "n"})

	if m.modal == nil || !strings.Contains(m.modal.title, "zeta") || m.modal.tab != 1 {
		t.Fatalf("n on box's zeta opened %+v", m.modal)
	}

	m.modal = nil
	m.onAdded(addedMsg{name: "build", install: true})

	if slices.ContainsFunc(m.found, func(c proto.HostCandidate) bool { return c.Name == "build" }) {
		t.Fatal("build is still one to add")
	}

	if m.mp.host != "build" {
		t.Fatalf("after the add the page shows %q", m.mp.host)
	}

	_ = m.openMachines("box")
	m.mp.body(m, 120, 40)

	for range 20 { // the keyboard stays on the rows it can act on: Add Project is box's last
		m.mp.key(m, tea.KeyPressMsg{Code: tea.KeyDown})
	}

	if m.mp.sel != "add" {
		t.Fatalf("the last row: %q", m.mp.sel)
	}

	_ = m.openMachines("box")
	m.mp.body(m, 120, 40)

	at := slices.IndexFunc(m.mp.hits, func(h pageHit) bool { return h.key == "s:box:r1" })
	if at < 0 || m.mp.mouse(m, tea.MouseClickMsg{Button: tea.MouseLeft}, 10, m.mp.hits[at].y) == nil {
		t.Fatal("a click on box's session does not open it")
	}

	// New Session starts in a project of the machine, never in the one
	// Sessions has selected here: from the session row or Add Project.
	_ = m.openMachines("box")
	m.ag.l.sel = -1 // nothing selected in Sessions: the machine has its own projects

	for _, sel := range []string{"s:box:r1", "add"} {
		m.modal, m.mp.sel = nil, sel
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

	press(m, "ctrl+shift+p") // the machines are not quick open's tabs

	if m.modal == nil || !slices.Equal(m.modal.tabs, qoTabs) || m.modal.tab != qoActions {
		t.Fatalf("the palette from the picker: %+v", m.modal)
	}
}

// TestMachinesClicks: the right button's menu is of the row under the pointer
// and of the machine named there, and ⏎ on a project asks for its session's
// screen, or closes the page over the one already open.
func TestMachinesClicks(t *testing.T) {
	m := machinesModel(t)
	zeta := "box:/home/b/zeta"
	m.wss = append(m.wss, proto.Workspace{Path: zeta, Project: zeta, Branch: "main", Main: true})
	m.openMachines("box")
	checkWidths(t, m)

	right := func(at func(h pageHit) bool) *modal {
		t.Helper()

		i := slices.IndexFunc(m.mp.hits, at)
		if i < 0 {
			t.Fatalf("nothing to click in %+v", m.mp.hits)
		}

		m.modal = nil
		click(m, m.mainX()+m.mp.hits[i].x0+3, m.mainY()+m.mp.hits[i].y, tea.MouseRight)

		if m.modal == nil {
			t.Fatal("no menu")
		}

		return m.modal
	}

	right(func(h pageHit) bool { return h.key == "p:"+zeta }).items[0].run(m)

	if m.modal.title != "New session in zeta" {
		t.Fatalf("New Session… over zeta: %q", m.modal.title)
	}

	names := 0 // This Machine, box, beast
	menu := right(func(h pageHit) bool {
		names += b2i(h.run != nil)
		return names == 3
	})

	if m.mp.host != "beast" || menu.items[0].label != "Reconnect" {
		t.Fatalf("over beast: the menu of %q starts with %q", m.mp.host, menu.items[0].label)
	}

	m.modal = nil
	other := addProject(t, m, "main", "o1")
	m.openMachines("")
	checkWidths(t, m)

	m.mp.sel = "p:" + other
	press(m, "enter")

	if m.ws != other || m.sess != "o1" || !m.term.fetching {
		t.Fatalf("⏎ on a project: in %s, session %q, its screen asked for %v", m.ws, m.sess, m.term.fetching)
	}

	m.openMachines("")
	checkWidths(t, m)

	m.mp.sel = "p:" + other
	press(m, "enter")

	if m.pv.page() || !m.showsSession() {
		t.Fatalf("⏎ on the project already open leaves %q", m.pv.kind)
	}
}
