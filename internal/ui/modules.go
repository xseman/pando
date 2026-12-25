package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// viewOn reports the panel's view v switched on. Sessions always is, and so
// is Search, which looks through the files without their tree.
func (m *Model) viewOn(v view) bool {
	return (v != viewFiles || m.st.Settings.Files) && (v != viewGit || m.st.Settings.Changes)
}

// pageOn reports the page kind switched on.
func (m *Model) pageOn(kind string) bool {
	switch kind {
	case pvUsage:
		return m.st.Settings.Usage
	case pvMachines:
		return m.st.Settings.Machines
	}

	return true // Settings, no module
}

// leaveModules takes what the settings switched off since off the screen:
// the panel goes back to Sessions, a page closes as esc does it.
func (m *Model) leaveModules() tea.Cmd {
	if !m.viewOn(m.side) {
		m.front(viewAgents)
	}

	if m.visit != nil && !m.viewOn(m.visit.side) {
		m.visit.side = viewAgents
	}

	off := func(p preview) bool { return p.page() && !m.pageOn(p.kind) }
	m.navAt = len(slices.DeleteFunc(slices.Clone(m.nav[:m.navAt+1]), off)) - 1
	m.nav = slices.DeleteFunc(m.nav, off) // Go Back would open it again

	var cmds []tea.Cmd

	at, focus, inSettings := m.cur, m.focus, m.showsPage(pvSettings)

	for _, page := range []preview{{kind: pvUsage, name: "Usage"}, {kind: pvMachines, name: "Machines"}} {
		if !off(page) {
			continue
		}

		if p := m.holder(page.id()); p != nil {
			cmds = append(cmds, m.focusGroup(p))
		}

		if i := m.tabNow(-1, page.id()); i >= 0 {
			cmds = append(cmds, m.showEditor(i), m.closePage())
		}
	}

	if len(cmds) > 0 && inSettings { // where it was switched off, not what the page opened over
		cmds = append(cmds, m.focusGroup(at), m.showEditor(m.tabNow(-1, settingsTab.id())))
		m.focus = focus
	}

	return tea.Batch(cmds...)
}

// polledGit reports something on screen that follows git's status: Changes'
// count on its tab, Files' decorations, an editor's gutter or a diff.
func (m *Model) polledGit() bool {
	polled := m.viewOn(viewGit) || m.shown(viewFiles)
	m.eachGroup(func() { polled = polled || m.showsPreview() && !m.pv.page() })

	return polled
}

// keysOn are the pairs of key and description whose view is switched on.
func (m *Model) keysOn(pairs [][2]string) [][2]string {
	return slices.DeleteFunc(slices.Clone(pairs), func(p [2]string) bool {
		v := slices.Index(showKeys, p[0])

		return v >= 0 && !m.viewOn(view(v))
	})
}

// fetchState asks the daemon for its state.
func fetchState() (proto.State, error) {
	st := proto.NewState()
	err := proto.Call("state.get", nil, &st)

	return st, err
}
