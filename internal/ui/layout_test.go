package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// TestBoxesOnSmallScreens: what a box is for is on screen in a small terminal
// too: a dialog's buttons, a picker's selected row, a key with what it does.
func TestBoxesOnSmallScreens(t *testing.T) {
	m := testModelSized(t, 24, 5)
	m.modal = newDialog("Kill the session order_history? Its program ends.", item{label: "Kill", run: func(*Model) tea.Cmd { return nil }}, cancelItem())

	out := checkWidths(t, m)
	if !strings.Contains(out, " Cancel    Kill ") || !strings.Contains(out, "Kill the") {
		t.Fatalf("no buttons:\n%s", out)
	}

	y := slices.IndexFunc(strings.Split(out, "\n"), func(l string) bool { return strings.Contains(l, " Cancel ") })
	x, _, _ := strings.Cut(strings.Split(out, "\n")[y], "Cancel")
	click(m, ansi.StringWidth(x), y, tea.MouseLeft)

	if m.modal != nil {
		t.Fatal("a click on Cancel closes it")
	}

	m = testModelSized(t, 40, 10)
	m.modal = newPicker("New Session", []item{
		{label: "claude", group: "Recently opened", run: func(*Model) tea.Cmd { return nil }},
		{label: "codex", group: "Recently opened", run: func(*Model) tea.Cmd { return nil }},
	})

	if out := checkWidths(t, m); !strings.Contains(out, "claude") {
		t.Fatalf("the selected row is out of the box:\n%s", out)
	}

	m.modal = m.helpModal()

	for _, want := range []string{"files", "changes", "sessions"} {
		if out := checkWidths(t, m); !strings.Contains(out, want) {
			t.Fatalf("no %q among the keys:\n%s", want, out)
		}

		m.modal.l.top++
	}
}
