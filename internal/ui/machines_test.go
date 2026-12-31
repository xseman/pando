package ui

import (
	"errors"
	"path/filepath"
	"regexp"
	"runtime"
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

// machinesTab shows Machines at host as a tab in the main area.
func machinesTab(m *Model, host string) {
	m.viewToTab(viewMachines, m.cur, sideInto)
	m.openMachines(host)
}

func plainLines(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = ansi.Strip(l)
	}

	return strings.Join(out, "\n")
}

// TestMachinesOverview: every machine is a row of the table, one reached with
// how busy it is and its sessions, whose ⠴ turns, else why it is not; under it
// are the projects of the one selected, which a click on another changes.
func TestMachinesOverview(t *testing.T) {
	m := machinesModel(t)
	machinesTab(m, "")

	const gb = 1 << 30

	wants := func(w int, res ...string) {
		t.Helper()

		body := plainLines(m.mp.body(m, w, 40))
		for _, re := range res {
			if !regexp.MustCompile("(?m)" + re).MatchString(body) {
				t.Fatalf("in %d cells the page lacks %q:\n%s", w, re, body)
			}
		}
	}

	wants(170, `^   This Machine .* ─+ +–   ─+ +–   ─+ +–   ─+ +– `) // before the first answer

	gpu := 41.2
	load := proto.Load{CPU: 23.4, GPU: &gpu, MemUsed: 38 * gb, MemTotal: 62 * gb, DiskFree: 86 * gb, DiskTotal: 1000 * gb}
	m.Update(loadMsg{host: "", load: load})
	m.Update(loadMsg{host: "box", err: errors.New(`unknown method "host.load"`)})

	wants(170,
		`^ +CPU +GPU +Memory +Disk +Sessions *$`,
		`^   This Machine +\S+ · \S+ +━+╾?─+ +23%   ━+╾?─+ +41%   ━+╾?─+ +38 / 62 GB   ━+╾?─+ +86\.0 GB free `,
		`^   box +linux/arm64 · v1\.2\.0 +its pando is older and cannot measure · u updates it +⠴ 1 `,
		`^   beast +unreachable · port 22: timed out *$`, `^   \+ Add Machine… *$`,
		`^ Projects on This Machine ─+ *$`)
	wants(124, `^   This Machine +━+╾?─+ +23%   ━+╾?─+ +41%   ━+╾?─+ +38 / 62 GB   ━+╾?─+ +86\.0 GB free `, `^   box .* ⠴ 1 `)
	wants(80, `^   This Machine +[━╾]+─* +23%   [━╾]+─* +41%   [━╾]+─* +61%   [━╾]+─* +91% `, `^   box .* ⠴ 1 `)
	wants(38, `^   This Machine +23%  41%  61%  91%`)
	wants(minSideW,
		`^   CPU  GPU  Mem  Disk *$`, `^   This Machine *\n    23%  41%  61%  91% *$`,
		`^   box *\n   its pando is older.*$`, `^   beast *\n   unreachable · port 22… *$`)

	press(m, "m")

	if m.modal == nil || m.modal.y != m.bodyTop(viewMachines)+4 {
		t.Fatalf("This Machine's menu is not under both its rows: %+v", m.modal)
	}

	m.modal = nil

	load.GPU = nil
	m.Update(loadMsg{host: "", load: load})
	wants(170, `^   This Machine .* 23%   ─+ +–   ━+`)

	m.Update(loadMsg{host: "", err: errors.New("no answer")})
	wants(170, `^   This Machine .* no answer `)

	clickOn := func(text string) {
		y := bodyY(t, m, text)
		before, _, _ := strings.Cut(strings.Split(checkWidths(t, m), "\n")[y], text)
		m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: ansi.StringWidth(before), Y: y})
	}

	clickOn("its pando")

	if m.mp.sel != "m:box" {
		t.Fatalf("a click on box selects %q", m.mp.sel)
	}

	wants(170, `^ Projects on box ─+ *$`, `^   \S+ +⠴ 1 +~ *$`)

	m.Update(spinMsg{})
	wants(170, `^   box .* ⠦ 1 `, `^   \S+ +⠦ 1 +~ *$`)

	clickOn("unreachable")
	wants(170, `^ Projects on beast ─+ *$`, `^   Reconnect *$`)

	clickOn("+ Add Machine…")

	if m.modal == nil || m.modal.title != addMachineTitle {
		t.Fatalf("+ Add Machine opened %+v", m.modal)
	}

	m.modal = nil

	wants(170, `^ Projects on beast ─+ *$`) // Add Machine keeps the machine

	for w := shutSideW; w < 200; w++ {
		for _, r := range m.mp.rows(m, w) {
			if got := segsWidth(r.left); got > w {
				t.Fatalf("in %d cells a row takes %d: %+v", w, got, r)
			}
		}
	}
}

// TestMachinesFold: the projects with no session awake are behind one row,
// which opens and shuts them.
func TestMachinesFold(t *testing.T) {
	m := machinesModel(t)

	for name, status := range map[string]string{"asleep": "asleep", "none": ""} {
		p := "box:/home/b/" + name
		m.wss = append(m.wss, proto.Workspace{Path: p, Project: p, Branch: "main", Main: true})

		if status != "" {
			m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "box:" + name, Workspace: p, Agent: "codex"}, Status: status})
		}
	}

	machinesTab(m, "box")
	m.mp.body(m, 140, 40)

	under := func() []string {
		ks := keys(m.mp.rows(m, 140))
		return ks[slices.Index(ks, "add")+1:]
	}

	busy := "p:" + m.wss[1].Path

	if got := under(); !slices.Equal(got, []string{busy, "f:box"}) {
		t.Fatalf("folded: %q", got)
	}

	press(m, "enter") // from the table to its projects

	if m.mp.sel != busy {
		t.Fatalf("⏎ on box selects %q", m.mp.sel)
	}

	press(m, "down")
	press(m, "enter")

	if got := under(); !slices.Equal(got, []string{busy, "f:box", "p:box:/home/b/asleep", "p:box:/home/b/none"}) {
		t.Fatalf("unfolded: %q", got)
	}

	press(m, "down")
	m.mp.unfolded = false

	under()

	if m.mp.sel != "m:box" {
		t.Fatalf("a row folded away leaves %q selected", m.mp.sel)
	}
}

// TestStateCounts: a project's sessions are counted in the column of what
// they do, the ones that wait under the symbol of the most urgent.
func TestStateCounts(t *testing.T) {
	m := testModel(t)
	ss := []*proto.Session{{Status: "idle", Attention: true}, {Status: "blocked"}, {Status: "running"}, {Status: "idle"}, {Status: "asleep"}, {Status: "asleep"}}

	counts := func(ss []*proto.Session) string {
		var b strings.Builder
		for _, s := range m.stateCounts(ss) {
			b.WriteString(s.s)
		}

		return b.String()
	}

	if got, want := counts(ss), "  × 2   ⠴ 1   ○ 1   ◌ 2  "; got != want {
		t.Fatalf("counts %q, want %q", got, want)
	}

	if got, want := counts(ss[4:]), blank(18)+"  ◌ 2  "; got != want {
		t.Fatalf("sleepers alone %q, want %q", got, want)
	}
}

// TestMeasureMachines: only a page on screen has the machines measured, each
// one reached, and not again while its answer is on its way.
func TestMeasureMachines(t *testing.T) {
	m := machinesModel(t)

	if m.measure() != nil {
		t.Fatal("measured with no page open")
	}

	m.Update(tea.FocusMsg{})
	machinesTab(m, "")
	m.Update(tea.FocusMsg{})

	if !m.mp.measuring || !m.mp.asked[""] || !m.mp.asked["box"] || m.mp.asked["beast"] {
		t.Fatalf("with the page open: measuring %v, asked %v", m.mp.measuring, m.mp.asked)
	}

	m.Update(loadMsg{host: "", load: proto.Load{CPU: 5}})

	if m.mp.asked[""] || !m.mp.asked["box"] || m.mp.loads[""].load.CPU != 5 {
		t.Fatalf("after one answer: asked %v, loads %v", m.mp.asked, m.mp.loads)
	}

	press(m, "esc")
	m.Update(measureMsg{})

	if m.mp.measuring {
		t.Fatal("measured on after the page closed")
	}
}

// TestAddMachine: adding asks in a picker of what was found, anything typed
// added as it is; one without pando asks to install next; esc closes the
// page.
func TestAddMachine(t *testing.T) {
	m := machinesModel(t)
	machinesTab(m, "")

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
	machinesTab(m, "")
	_ = m.splitEditor(sideRight) // in a group of its own beside another tab it still draws the page

	if out := checkWidths(t, m); !strings.Contains(out, "This Machine") || !strings.Contains(out, "+ Add Machine") || m.grid.g != nil {
		t.Fatalf("the page split off is blank:\n%s", out)
	}
}

// TestUpdateHost: a host whose pando is too old to follow offers its update
// behind a question, as one reached does.
func TestUpdateHost(t *testing.T) {
	m := machinesModel(t)
	m.hosts[1] = proto.Host{Name: "beast", State: "unreachable", Error: "its pando is older than this one: update it there", Old: true}
	machinesTab(m, "beast")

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
	machinesTab(m, "box")
	press(m, "u")

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "Update pando on box") {
		t.Fatalf("u on box: %+v", m.modal)
	}
}

// TestShareMicrophone: a host with a sound server gets this machine's
// microphone behind a question, and gives it back at once, reached or not. Why
// one that has it hears nothing is said once.
func TestShareMicrophone(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only a Linux has a microphone to share")
	}

	m := machinesModel(t)
	machinesTab(m, "box")
	m.mp.body(m, 120, 40)

	pick := func(label string) {
		t.Helper()

		i := -1
		if m.modal != nil {
			i = slices.IndexFunc(m.modal.items, func(it item) bool { return it.label == label })
		}

		if i < 0 {
			t.Fatalf("no %q in %+v", label, m.modal)
		}

		it := m.modal.items[i]
		m.modal = nil

		it.run(m)
	}

	press(m, "m")
	pick("Share Microphone…")

	if len(m.st.Settings.Mic) != 0 {
		t.Fatal("shared before the answer")
	}

	pick("Share")

	if !slices.Equal(m.st.Settings.Mic, []string{"box"}) {
		t.Fatalf("shared with %q", m.st.Settings.Mic)
	}

	m.hosts[0].State = "unreachable"

	press(m, "m")
	pick("Stop Sharing Microphone")

	if len(m.st.Settings.Mic) != 0 {
		t.Fatalf("still shared with %q", m.st.Settings.Mic)
	}

	deaf := slices.Clone(m.hosts)
	deaf[0].MicErr = "pactl: not found"
	m.Update(hostsMsg(deaf))

	if m.msg != "box gets no microphone: pactl: not found" {
		t.Fatalf("the status bar says %q", m.msg)
	}

	m.flash("", false)
	m.Update(hostsMsg(slices.Clone(deaf)))

	if m.msg != "" {
		t.Fatalf("said again: %q", m.msg)
	}

	m.mp.show("beast") // a host whose system no connection has told
	press(m, "m")

	if slices.ContainsFunc(m.modal.items, func(it item) bool { return strings.Contains(it.label, "Microphone") }) {
		t.Fatal("offered to a machine that may have no sound server")
	}
}

// TestUpdateBehind: a host whose pando is older is marked, and one row
// updates all of those; with none there is no such row.
func TestUpdateBehind(t *testing.T) {
	m := machinesModel(t)
	machinesTab(m, "box")

	if body := plainLines(m.mp.body(m, 140, 40)); strings.Contains(body, "Update pando") || strings.Contains(body, icUp.s()) {
		t.Fatalf("nothing is behind, yet:\n%s", body)
	}

	m.hosts[0].Behind = true

	if body := plainLines(m.mp.body(m, 45, 40)); !strings.Contains(body, "box "+icUp.s()) || !strings.Contains(body, "Update pando on box…") {
		t.Fatalf("box is behind, yet:\n%s", body)
	}

	m.hosts[1].Behind, m.hosts[1].Old = true, true
	m.mp.body(m, 140, 40)
	press(m, "enter") // over the row, to the projects

	if !strings.HasPrefix(m.mp.sel, "p:box:") {
		t.Fatalf("⏎ on box selects %q", m.mp.sel)
	}

	y := bodyY(t, m, "Update pando on 2 machines…")
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 60, Y: y})

	if m.modal == nil || m.modal.title != "Update pando on box, beast?" {
		t.Fatalf("the row opened %+v", m.modal)
	}

	if m.mp.at != "box" {
		t.Fatalf("the row moved the page to %q", m.mp.at)
	}
}

// TestMachinesPage: the arrows go from machine to machine, the menu and keys
// are the selected one's, and New Session starts in a project of it.
func TestMachinesPage(t *testing.T) {
	m := machinesModel(t)
	machinesTab(m, "box")
	m.mp.body(m, 120, 40)

	has := func(label string) bool {
		return slices.ContainsFunc(m.modal.items, func(it item) bool { return it.label == label })
	}

	press(m, "m")

	if m.modal == nil || !has("Reconnect") || !has("Add Project…") {
		t.Fatalf("m on box: %+v", m.modal)
	}

	m.modal = nil

	press(m, "right")

	if m.mp.sel != "m:beast" {
		t.Fatalf("→ to %q", m.mp.sel)
	}

	press(m, "m")

	if m.modal == nil || !has("Reconnect") || has("Add Project…") || has("New Session…") {
		t.Fatalf("m on beast: %+v", m.modal)
	}

	m.modal = nil

	press(m, "right")
	m.mp.body(m, 120, 40)

	if m.mp.sel != "m:" {
		t.Fatalf("→ round to %q", m.mp.sel)
	}

	machinesTab(m, "box")

	checkWidths(t, m)

	m.wss = append(m.wss, proto.Workspace{Path: "box:/home/b/zeta", Project: "box:/home/b/zeta", Branch: "main", Main: true})
	m.mp.sel, m.mp.unfolded, m.mp.laid = "p:box:/home/b/zeta", true, nil
	m.mp.key(m, tea.KeyPressMsg{Code: 'n', Text: "n"})

	if m.modal == nil || !strings.Contains(m.modal.title, "zeta") {
		t.Fatalf("n on box's zeta opened %+v", m.modal)
	}

	m.modal = nil
	m.onAdded(addedMsg{name: "build", install: true})

	if slices.ContainsFunc(m.found, func(c proto.HostCandidate) bool { return c.Name == "build" }) {
		t.Fatal("build is still one to add")
	}

	m.mp.body(m, 120, 40)

	if m.mp.sel != "m:build" {
		t.Fatalf("after the add the page selects %q", m.mp.sel)
	}

	press(m, "enter")

	if m.mp.sel != "r:build" {
		t.Fatalf("⏎ on build selects %q", m.mp.sel)
	}

	m.hosts[len(m.hosts)-1].State = "connected"
	m.mp.body(m, 120, 40)

	if m.mp.sel != "m:build" { // its row for the way back is gone
		t.Fatalf("once build is reached the page selects %q", m.mp.sel)
	}

	machinesTab(m, "box")
	m.mp.body(m, 120, 40)

	for range 20 {
		m.mp.key(m, tea.KeyPressMsg{Code: tea.KeyDown})
	}

	if ks := keys(m.mp.rows(m, 120)); m.mp.sel != ks[len(ks)-1] {
		t.Fatalf("the last row: %q", m.mp.sel)
	}

	// New Session starts in a project of the machine, never in the one
	// Sessions has selected here.
	machinesTab(m, "box")
	m.ag.l.sel = -1 // nothing selected in Sessions: the machine has its own projects

	press(m, "n")

	if m.modal == nil || m.modal.title != "New session in "+filepath.Base(m.wss[0].Path)+" on box" {
		t.Fatalf("n at %q on box opened %+v", m.mp.sel, m.modal)
	}
}

// TestNewSessionOnMachine: with a host reached, a new session's menu has
// one for each other machine beside it; the same worktree there is where it starts, and a
// project not there says pando makes it.
func TestNewSessionOnMachine(t *testing.T) {
	m := machinesModel(t)
	root := m.wss[0].Path

	_ = m.harnessPicker(root)

	if ls := labels(m); ls[len(ls)-1] != "On box" {
		t.Fatalf("the menu's machines: %q", ls)
	}

	m.modal.focus(len(m.modal.items) - 1)
	press(m, "right")

	if ls := labels(m); m.modal.under == nil || !strings.Contains(ls[0], "on box") || slices.Contains(ls, "On "+thisMachine) {
		t.Fatalf("box's menu: %q", ls)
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
	m.mp.unfolded = true
	machinesTab(m, "box")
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

	right(func(h pageHit) bool { return h.key == "p:"+zeta }).choose(m, 0)

	if m.modal.title != "New session in zeta on box" {
		t.Fatalf("New Session… over zeta: %q", m.modal.title)
	}

	menu := right(func(h pageHit) bool { return h.key == "m:beast" })

	if m.mp.host() != "beast" || menu.items[0].label != "Reconnect" {
		t.Fatalf("over beast: the menu of %q starts with %q", m.mp.host(), menu.items[0].label)
	}

	m.modal = nil
	other := addProject(t, m, "main", "o1")
	machinesTab(m, "")
	checkWidths(t, m)

	m.mp.sel = "p:" + other
	press(m, "enter")

	if m.ws != other || m.sess != "o1" || !m.term.fetching {
		t.Fatalf("⏎ on a project: in %s, session %q, its screen asked for %v", m.ws, m.sess, m.term.fetching)
	}

	machinesTab(m, "")
	checkWidths(t, m)

	m.mp.sel = "p:" + other
	press(m, "enter")

	if m.focus != onMain || !m.showsSession() {
		t.Fatalf("⏎ on the project already open: focus %d over %q", m.focus, m.pv.kind)
	}
}
