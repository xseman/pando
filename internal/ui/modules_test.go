package ui

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xseman/pando/internal/proto"
)

// moduleTraces are the places that name the view v: its tab, its command, a
// command of its own, its key in the help and in the empty main area.
func moduleTraces(t *testing.T, m *Model, v view, own string) []string {
	t.Helper()

	var out []string

	if slices.ContainsFunc(m.tools(m.side), func(t frameTab) bool { return t.id == viewKeys[v] }) {
		out = append(out, "tab")
	}

	for _, it := range m.commands() {
		if id := commandID(it.label); id == "view.show"+viewTitles[v] || id == own {
			out = append(out, id)
		}
	}

	m.modal = m.helpModal()
	if strings.Contains(strings.Join(labels(m), "\n"), showKeys[v]) {
		out = append(out, "help")
	}

	m.modal = nil
	if strings.Contains(checkWidths(t, m), showKeys[v]) {
		out = append(out, "main area")
	}

	return out
}

// TestViewModules: Files and Changes switched off leave the panel for
// Sessions and take their tab, key, commands and hints along; on again they
// are back at once.
func TestViewModules(t *testing.T) {
	for _, c := range []struct {
		v        view
		key, own string
	}{{viewFiles, "files", "files.newFile"}, {viewGit, "changes", "git.commit"}} {
		t.Run(c.key, func(t *testing.T) {
			m := testModel(t)
			m.focus = onMain
			press(m, showKeys[c.v])

			if !m.focused(c.v) {
				t.Fatalf("%s shows view %d", showKeys[c.v], m.side)
			}

			m.setSettings(map[string]any{c.key: false})

			if got := moduleTraces(t, m, c.v, c.own); m.side != viewAgents || len(got) > 0 {
				t.Fatalf("switched off: view %d, left %v", m.side, got)
			}

			press(m, showKeys[c.v])

			if m.side != viewAgents {
				t.Fatalf("%s still shows view %d", showKeys[c.v], m.side)
			}

			m.setSettings(map[string]any{c.key: true})

			if got := moduleTraces(t, m, c.v, c.own); len(got) != 5 {
				t.Fatalf("switched on: only %v", got)
			}

			press(m, showKeys[c.v])

			if m.side != c.v {
				t.Fatalf("%s shows view %d", showKeys[c.v], m.side)
			}
		})
	}
}

// TestFilesOff: without its tab nothing reads the tree, a file still opens,
// and a search goes back to the view it opened over, not to the tree.
func TestFilesOff(t *testing.T) {
	m := testModel(t)
	m.setSettings(map[string]any{"files": false})

	if len(m.ex.nodes) > 0 {
		t.Fatalf("the tree is read: %+v", m.ex.nodes)
	}

	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))

	if out := checkWidths(t, m); !strings.Contains(out, "README.md") || !strings.Contains(out, "hi") {
		t.Fatal("a file does not open")
	}

	press(m, "ctrl+shift+f")
	checkWidths(t, m)
	m.back()

	if m.side != viewAgents {
		t.Fatalf("back from a search shows view %d", m.side)
	}

	m.setSettings(map[string]any{"files": true})

	if len(m.ex.nodes) == 0 {
		t.Fatal("switched on, the tree is empty")
	}
}

// TestChangesOffGit: the tick asks git only for what shows its status, and
// the bottom row has no branch to go stale.
func TestChangesOffGit(t *testing.T) {
	m := testModel(t)
	m.side = viewAgents
	polls := func() bool {
		m.gitBusy, m.gitNext = false, time.Time{}
		return m.tickGit() != nil
	}

	if !polls() {
		t.Fatal("Changes on: git is not polled")
	}

	m.setSettings(map[string]any{"changes": false})

	if polls() {
		t.Fatal("Changes off and nothing else on screen: git is polled")
	}

	m.side = viewFiles

	if !polls() {
		t.Fatal("Files' decorations go stale")
	}

	m.side = viewAgents
	m.openFile(filepath.Join(m.ws, "README.md"), false)

	if !polls() {
		t.Fatal("an open file's gutter goes stale")
	}
}

// TestPageModules: a page switched off closes in whatever group it is, Go
// Back included, under the Settings page that did it; its command goes too.
func TestPageModules(t *testing.T) {
	for _, c := range []struct {
		kind, key, command string
		open               func(m *Model)
	}{
		{viewKeys[viewUsage], "usage", "view.openUsage", func(m *Model) { m.viewToTab(viewUsage, m.cur, sideInto) }},
		{viewKeys[viewMachines], "machines", "view.openMachines", func(m *Model) { machinesTab(m, "") }},
	} {
		t.Run(c.key, func(t *testing.T) {
			m := usageModel(t)
			m.st.Settings.Machines = true
			page := func(p preview) bool { return p.kind == c.kind }
			listed := func() bool {
				tab := slices.ContainsFunc(m.tools(m.side), func(t frameTab) bool { return t.id == c.kind })
				command := slices.ContainsFunc(m.commands(), func(it item) bool { return commandID(it.label) == c.command })

				if tab != command {
					t.Fatalf("the tab %v, the command %v", tab, command)
				}

				return tab
			}

			m.openFile(filepath.Join(m.ws, "README.md"), false)
			c.open(m)
			m.openFile(filepath.Join(m.ws, ".env"), false)
			m.splitEditor(sideRight) // the page stays in the group behind

			if !listed() || !slices.ContainsFunc(m.nav, page) {
				t.Fatal("no page to switch off")
			}

			m.openSettings()
			m.setSettings(map[string]any{c.key: false})

			open := false

			m.eachGroup(func() { open = open || page(m.pv) || slices.ContainsFunc(m.editors, page) })

			if open || slices.ContainsFunc(m.nav, page) || listed() || shownSettings(m) == nil {
				t.Fatalf("switched off: page open %v, command %v, Settings %v", open, listed(), shownSettings(m) != nil)
			}

			checkWidths(t, m)
			m.setSettings(map[string]any{c.key: true})

			if !listed() {
				t.Fatal("switched on, no command")
			}
		})
	}
}

// TestModuleFromConfig: a module switched off elsewhere, in config.toml or
// another TUI, leaves this one with the state.
func TestModuleFromConfig(t *testing.T) {
	m := testModel(t)
	st := m.st
	st.Settings.Files = false
	m.Update(stateMsg(st))

	if m.side != viewAgents {
		t.Fatalf("still on view %d", m.side)
	}
}

// TestModulesOldDaemon: a daemon that does not know the modules leaves them on,
// and a host's card with all it can say.
func TestModulesOldDaemon(t *testing.T) {
	st := proto.NewState()
	if err := json.Unmarshal([]byte(`{"settings":{"hidden":true,"changes":false}}`), &st); err != nil {
		t.Fatal(err)
	}

	if s := st.Settings; !s.Hidden || !s.Files || s.Changes || !s.Machines || !s.HostHover || !slices.Equal(s.HostCard, proto.HostFigures()) {
		t.Fatalf("settings %+v", s)
	}
}

// TestMachineDetailsOff: a host's session stays without Machines,
// only the way to the page goes.
func TestMachineDetailsOff(t *testing.T) {
	m := machinesModel(t)
	m.ag.l.sel = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agSession && r.s.ID == "box:r1" })
	details := func() bool {
		return slices.ContainsFunc(m.ag.items(m), func(it item) bool { return it.label == "Machine Details" })
	}

	if m.ag.l.sel < 0 || !details() {
		t.Fatal("no host's session with its machine's details")
	}

	m.setSettings(map[string]any{"machines": false})

	if details() || m.session("box:r1") == nil {
		t.Fatal("the details stay, or the session went")
	}
}
