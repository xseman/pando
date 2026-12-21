package ui

import (
	"cmp"
	"image/color"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// HostRow is a machine pando host add or update offers in PickHosts: its
// name, its system and its pando, as host.find or host.list say them.
type HostRow struct {
	Name, System, Pando string
}

// PickHosts asks in the terminal, under title, which of rows to act on:
// space ticks one, ⏎ takes those ticked, the one under the cursor when none
// is. It answers their names, none when the user left. A non-nil install
// asks too whether to install pando where it is missing, and keeps the
// answer.
func PickHosts(title string, rows []HostRow, install *bool) ([]string, error) {
	applyLook("terminal", true, "", nil) // the terminal's own colors, as the lines around it

	m := newHostPick(title, rows, install)
	if _, err := tea.NewProgram(m).Run(); err != nil {
		return nil, err
	}

	return m.picked(), nil
}

func newHostPick(title string, rows []HostRow, install *bool) *hostPick {
	return &hostPick{title: title, rows: rows, ticked: make([]bool, len(rows)), install: install}
}

// hostPick is PickHosts' model: Machines' FOUND rows, each with a check
// column, in the lines of the terminal it runs in.
type hostPick struct {
	title   string
	rows    []HostRow
	ticked  []bool
	sel     int
	install *bool // nil when it is not asked
	done    bool  // ⏎ ended it, not esc
	over    bool  // it ended: its lines go, what follows says what came of it
}

func (m *hostPick) Init() tea.Cmd { return nil }

func (m *hostPick) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}

	switch key.String() {
	case "up", "k":
		m.sel = max(m.sel-1, 0)
	case "down", "j":
		m.sel = min(m.sel+1, len(m.rows)-1)
	case "space":
		m.ticked[m.sel] = !m.ticked[m.sel]
	case "i":
		if m.install != nil {
			*m.install = !*m.install
		}

	case "enter":
		if !slices.Contains(m.ticked, true) {
			m.ticked[m.sel] = true
		}

		m.done, m.over = true, true

		return m, tea.Quit

	case "esc", "q", "ctrl+c":
		m.over = true

		return m, tea.Quit
	}

	return m, nil
}

// picked are the names ticked, none when the user left.
func (m *hostPick) picked() []string {
	if !m.done {
		return nil
	}

	var names []string

	for i, r := range m.rows {
		if m.ticked[i] {
			names = append(names, r.Name)
		}
	}

	return names
}

func (m *hostPick) View() tea.View {
	if m.over {
		return tea.NewView("")
	}

	nameW, systemW, pandoW := 0, 0, 0
	for _, r := range m.rows {
		nameW, systemW = max(nameW, strWidth(r.Name)), max(systemW, strWidth(cmp.Or(r.System, "–")))
		pandoW = max(pandoW, strWidth(cmp.Or(r.Pando, "–")))
	}

	lines := []string{accent.Render(" " + m.title), ""}

	for i, r := range m.rows {
		segs := []seg{
			sg(" "+checked(m.ticked[i], pad(r.Name, nameW, false)), plain),
			sg("  "+pad(cmp.Or(r.System, "–"), systemW, false)+"  ", dim),
			sg(pad(cmp.Or(r.Pando, "–"), pandoW, false)+" ", dim),
		}

		var bg color.Color

		if i == m.sel {
			bg = pal.selBg

			for j := range segs {
				segs[j].st = fg(pal.selFg)
			}
		}

		lines = append(lines, row(segsWidth(segs), bg, segs))
	}

	keys := "space tick · ⏎ confirm · esc leave"

	if m.install != nil {
		lines = append(lines, "", " "+checked(*m.install, "Install pando where it is missing"))
		keys = "space tick · i install · ⏎ confirm · esc leave"
	}

	lines = append(lines, "", dim.Render(" "+keys))

	return tea.NewView(strings.Join(lines, "\n") + "\n")
}
