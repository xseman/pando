package ui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// viewOn reports view v switched on. Sessions always is, and so is Search,
// which looks through the files without their tree.
func (m *Model) viewOn(v view) bool {
	switch v {
	case viewFiles:
		return m.st.Settings.Files
	case viewGit:
		return m.st.Settings.Changes
	case viewUsage:
		return m.st.Settings.Usage
	case viewMachines:
		return m.st.Settings.Machines
	default:
		return true
	}
}

// leaveModules takes what the settings switched off since off the screen:
// the panel goes back to Sessions, a view's tab closes in whatever group it is.
func (m *Model) leaveModules() tea.Cmd {
	if !m.viewOn(m.side) {
		m.front(viewAgents)
	}

	if m.visit != nil && !m.viewOn(m.visit.side) {
		m.visit.side = viewAgents
	}

	off := func(p preview) bool {
		v := viewOf(p.kind)
		return v != noView && !m.viewOn(v)
	}
	m.navAt = len(slices.DeleteFunc(slices.Clone(m.nav[:m.navAt+1]), off)) - 1
	m.nav = slices.DeleteFunc(m.nav, off) // Go Back would open it again

	var cmds []tea.Cmd

	focus := m.focus

	for i := range viewKeys {
		v := view(i)

		p := m.tabPane(v)
		if p == nil || m.viewOn(v) {
			continue
		}

		m.within(p, func() { cmds = append(cmds, m.dropEditor(m.tabNow(-1, viewTabID(v)))) })
		m.focus = focus // where it was switched off, not where a closed tab leaves it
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
