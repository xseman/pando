package ui

import (
	"errors"
	"path/filepath"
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
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r1", Workspace: "box:" + there, Agent: "shell"}, Status: "running"})
	m.found = []proto.HostCandidate{{Name: "build", Addr: "me@build.lan", From: "ssh config"}, {Name: "nas", From: "Tailscale", Offline: true}}

	return m
}

func plainLines(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = ansi.Strip(l)
	}

	return strings.Join(out, "\n")
}

// TestMachinesTab: the tab lists every machine's state, why one is not
// reached, and what can be added; ⏎ opens the page on the machine.
func TestMachinesTab(t *testing.T) {
	m := machinesModel(t)

	if tabs := m.headTabs(viewAgents, 46); !slices.ContainsFunc(tabs, func(tb tab) bool { return tb.v == viewMachines }) {
		t.Fatalf("Sessions' header has no Machines tab: %+v", tabs)
	}

	got := plainLines(m.mc.lines(m, 46, 12))
	for _, want := range []string{"This Machine", "@ box", "1 session · 1 running", "× ", "unreachable", "port 22: timed out", "+ Add Machine…", "build · nas can be added"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the Machines tab lacks %q:\n%s", want, got)
		}
	}

	m.headTab, m.focus = viewMachines, m.colOf(viewAgents)
	checkWidths(t, m)

	if head := ansi.Strip(m.viewHeader(m.colOf(viewAgents), viewMachines, 46)); !strings.Contains(head, "Machines") {
		t.Fatalf("the header over the tab: %q", head)
	}

	m.mc.l.sel = slices.IndexFunc(m.mc.rows(m), func(r mcRow) bool { return r.mc.host == "box" })
	m.mc.key(m, tea.KeyPressMsg{Code: tea.KeyEnter})

	if m.pv.kind != pvMachines || m.pv.mach.sel != "m:box" {
		t.Fatalf("⏎ on box opened %q at %q", m.pv.kind, m.pv.mach.sel)
	}

	m.st.Settings.Hosts, m.hosts = nil, nil
	if tabs := m.headTabs(viewAgents, 46); slices.ContainsFunc(tabs, func(tb tab) bool { return tb.v == viewMachines }) {
		t.Fatal("a Machines tab with no hosts")
	}
}

// TestMachinesPage: the page's table, the selected machine's projects and
// buttons, and a machine found that turns out to have no pando offering
// Install and Add.
func TestMachinesPage(t *testing.T) {
	m := machinesModel(t)
	_ = m.openMachines("box")

	body := plainLines(m.pv.mach.body(m, 120, 40))
	for _, want := range []string{"MACHINE", "This Machine", "@ box", "linux/arm64", "v1.2.0", "port 22: timed out", "connected · /home/b", "Projects", "New Session  n", "Reconnect  r", "Can be added", "me@build.lan", "Tailscale, offline", "+ Other ssh destination…"} {
		if !strings.Contains(body, want) {
			t.Fatalf("the page lacks %q:\n%s", want, body)
		}
	}

	checkWidths(t, m)

	m.wss = append(m.wss, proto.Workspace{Path: "box:/home/b/zeta", Project: "box:/home/b/zeta", Branch: "main", Main: true})
	m.pv.mach.sel = "p:box:/home/b/zeta"
	m.pv.mach.key(m, tea.KeyPressMsg{Code: 'n', Text: "n"})

	if m.modal == nil || !strings.Contains(m.modal.title, "zeta") || m.modal.tab != 1 {
		t.Fatalf("n on box's zeta opened %+v", m.modal)
	}

	m.modal = nil
	m.pv.mach.sel = "c:build"
	m.onAdded(addedMsg{name: "build", err: errors.New("build: " + proto.NoPando)})

	if body := plainLines(m.pv.mach.body(m, 120, 40)); !strings.Contains(body, "no pando") || !strings.Contains(body, "Install and Add") {
		t.Fatalf("build without pando:\n%s", body)
	}

	_ = m.pv.mach.act(m)
	if m.modal == nil || !strings.Contains(m.modal.title, "Copy this pando to build") {
		t.Fatalf("⏎ on Install and Add asks first: %+v", m.modal)
	}

	m.modal = nil
	m.onAdded(addedMsg{name: "build", install: true})

	if slices.ContainsFunc(m.found, func(c proto.HostCandidate) bool { return c.Name == "build" }) {
		t.Fatal("build is still one to add")
	}

	if m.pv.mach.sel != "m:build" {
		t.Fatalf("after the add the page is at %q", m.pv.mach.sel)
	}

	for range 20 { // the keyboard stays on the rows it can act on
		m.pv.mach.key(m, tea.KeyPressMsg{Code: tea.KeyDown})
	}

	if m.pv.mach.sel != "other" {
		t.Fatalf("the last row: %q", m.pv.mach.sel)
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

	head := slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.machine && r.when == "@box" })
	m.modal = nil
	m.ag.l.sel = head
	m.ag.key(m, tea.KeyPressMsg{Code: 'n', Text: "n"})

	if m.modal == nil || m.modal.tab != 1 {
		t.Fatalf("n on box's heading: %+v", m.modal)
	}

	m.modal = nil
	m.ag.l.sel = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.machine && r.when == "@beast" })

	if cmd := m.ag.key(m, tea.KeyPressMsg{Code: 'n', Text: "n"}); m.modal != nil || cmd == nil {
		t.Fatalf("n on unreachable beast's heading opened %+v", m.modal)
	}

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

	if path, note := m.wsOn(root, "box"); path != "" || !strings.Contains(note, "pando makes it there") {
		t.Fatalf("a project not on box: %q %q", path, note)
	}
}
