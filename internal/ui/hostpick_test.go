package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// TestHostPick: space ticks more than one, i the install, ⏎ takes those
// ticked or the one under the cursor; esc takes none.
func TestHostPick(t *testing.T) {
	rows := []HostRow{{Name: "build", System: "linux/amd64", Pando: "pando 0.19.0"}, {Name: "nas", Pando: "no pando"}, {Name: "mac", System: "darwin/arm64"}}
	keys := func(m *hostPick, ks ...tea.KeyPressMsg) {
		for _, k := range ks {
			m.Update(k)
		}
	}

	down, space, enter := tea.KeyPressMsg{Code: tea.KeyDown}, tea.KeyPressMsg{Code: tea.KeySpace}, tea.KeyPressMsg{Code: tea.KeyEnter}

	install := false
	m := newHostPick("Add Machines", rows, &install)
	keys(m, space, down, down, space, tea.KeyPressMsg{Code: 'i', Text: "i"})

	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"Add Machines", "✓ build  linux/amd64   pando 0.19.0", "  nas    –             no pando", "✓ mac    darwin/arm64  –", "✓ Install pando where it is missing", "i install"} {
		if !strings.Contains(view, want) {
			t.Fatalf("the picker lacks %q:\n%s", want, view)
		}
	}

	keys(m, enter)

	if got := m.picked(); !slices.Equal(got, []string{"build", "mac"}) || !install || m.View().Content != "" {
		t.Fatalf("picked %v, install %v", got, install)
	}

	m = newHostPick("Update pando", rows, nil)
	keys(m, down, tea.KeyPressMsg{Code: 'i', Text: "i"})

	if view := ansi.Strip(m.View().Content); strings.Contains(view, "nstall") {
		t.Fatalf("update offers to install:\n%s", view)
	}

	keys(m, enter)

	if got := m.picked(); !slices.Equal(got, []string{"nas"}) {
		t.Fatalf("⏎ with none ticked picked %v", got)
	}

	m = newHostPick("Update pando", rows, nil)
	keys(m, space, tea.KeyPressMsg{Code: tea.KeyEscape})

	if got := m.picked(); got != nil {
		t.Fatalf("esc picked %v", got)
	}
}
