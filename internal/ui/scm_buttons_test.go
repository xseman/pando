package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
)

// buttonsModel is Changes on a real repository: d/one.txt and two.txt
// changed, d/new.txt untracked, up.txt staged.
func buttonsModel(t *testing.T) *Model {
	t.Helper()

	m := commitModel(t)
	for _, f := range []string{"d/one.txt", "two.txt", "up.txt"} {
		mustWrite(t, filepath.Join(m.ws, f), "old\n")
	}

	mustGit(t, m.ws, "add", ".")
	mustGit(t, m.ws, "commit", "-qm", "files")

	for _, f := range []string{"d/one.txt", "d/new.txt", "two.txt", "up.txt"} {
		mustWrite(t, filepath.Join(m.ws, f), "new\n")
	}

	mustGit(t, m.ws, "add", "up.txt")
	seeGit(m)

	return m
}

// overRow puts the mouse on the row of kind, title and path, n cells from its
// end, and returns the row as drawn and the mouse's place.
func overRow(t *testing.T, m *Model, kind int, title, file string, n int) (drawn string, x, y int) {
	t.Helper()

	i := slices.IndexFunc(m.scm.rows, func(r scmRow) bool {
		return r.kind == kind && r.title == title && r.entry.Path+r.path == file
	})
	if i < 0 {
		t.Fatalf("no row %s %q", title, file)
	}

	rc := m.viewRect(viewGit)
	x, y = rc.x+rc.w-n, m.bodyTop(viewGit)+i-m.scm.top
	m.Update(tea.MouseMotionMsg{X: x, Y: y})

	return ansi.Strip(ansi.Cut(strings.Split(checkWidths(t, m), "\n")[y], rc.x, rc.x+rc.w)), x, y
}

// gitSides is the paths git has on either side of the index.
func gitSides(t *testing.T, m *Model) string {
	t.Helper()

	st, err := git.Stat(m.ws)
	if err != nil {
		t.Fatal(err)
	}

	return strings.Join(paths(st.Staged), " ") + " | " + strings.Join(paths(st.Changes), " ")
}

// TestChangesButtons clicks every button under the mouse in Changes: each
// does what its key or menu does, and its tip names it.
func TestChangesButtons(t *testing.T) {
	for _, c := range []struct {
		name              string
		kind              int
		title, file, ends string
		n                 int // cells from the row's end
		tip, sides        string
	}{
		{"stage a file", rowFile, secChanges, "two.txt", " ↗  ✕  + ", 2, "Stage  ⏎", "two.txt up.txt | d/one.txt d/new.txt"},
		{"unstage a file", rowFile, secStaged, "up.txt", "  ↗  − ", 2, "Unstage  ⏎", " | d/one.txt two.txt up.txt d/new.txt"},
		{"stage a folder", rowDir, secChanges, "d", "  ✕  + ", 2, "Stage Folder", "d/new.txt d/one.txt up.txt | two.txt"},
		{"stage all", rowSection, secChanges, "", "  ✕  + ", 2, "Stage All  a", "d/new.txt d/one.txt two.txt up.txt | "},
		{"unstage all", rowSection, secStaged, "", "   − ", 2, "Unstage All  u", " | d/one.txt two.txt up.txt d/new.txt"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := buttonsModel(t)

			drawn, x, y := overRow(t, m, c.kind, c.title, c.file, c.n)
			if !strings.HasSuffix(drawn, c.ends) || m.tip != c.tip {
				t.Fatalf("under the mouse %q, tip %q", drawn, m.tip)
			}

			_, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
			fireAll(m, cmd)

			if got := gitSides(t, m); got != c.sides {
				t.Fatalf("staged | changed: %q, want %q", got, c.sides)
			}
		})
	}
}

// TestChangesDiscardButtons asks before anything goes, with the question the
// key asks.
func TestChangesDiscardButtons(t *testing.T) {
	for _, c := range []struct {
		kind             int
		file, tip, title string
	}{
		{rowFile, "two.txt", "Discard Changes…  d", "Discard changes in two.txt?"},
		{rowFile, "d/new.txt", "Delete File…  d", "Delete the untracked file d/new.txt?"},
		{rowDir, "d", "Discard Changes…  d", "Discard changes in d?"},
		{rowSection, "", "Discard All Changes…  d", "Discard all changes to tracked files"},
	} {
		m := buttonsModel(t)
		_, x, y := overRow(t, m, c.kind, secChanges, c.file, 5)

		if m.tip != c.tip {
			t.Fatalf("%q: tip %q", c.file, m.tip)
		}

		click(m, x, y, tea.MouseLeft)

		if m.modal == nil || !strings.HasPrefix(m.modal.title, c.title) {
			t.Fatalf("%q asks %+v, want %q", c.file, m.modal, c.title)
		}

		if got := mustRead(t, filepath.Join(m.ws, "two.txt")); got != "new\n" {
			t.Fatalf("discarded before the answer: %q", got)
		}
	}
}

// TestChangesOpenFileButton opens the file as O does; a click left of the
// buttons still opens the diff.
func TestChangesOpenFileButton(t *testing.T) {
	m := buttonsModel(t)

	_, x, y := overRow(t, m, rowFile, secChanges, "two.txt", 8)
	if m.tip != "Open File  O" {
		t.Fatalf("tip %q", m.tip)
	}

	click(m, x, y, tea.MouseLeft)

	if m.pv.kind != pvFile || filepath.Base(m.pv.path) != "two.txt" {
		t.Fatalf("opened %s %s", m.pv.kind, m.pv.path)
	}

	_, x, y = overRow(t, m, rowFile, secChanges, "two.txt", 12)
	click(m, x, y, tea.MouseLeft)

	if m.pv.kind != pvDiff {
		t.Fatalf("a click on the name opens %s", m.pv.kind)
	}
}

// TestChangesConflictButtons: a file in conflict stages, nothing discards it.
func TestChangesConflictButtons(t *testing.T) {
	m := testModelSized(t, 120, 40)
	root := m.ws
	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: {Branch: "main", Op: "merge", Conflicts: []git.Entry{{Path: "a.go", Letter: '!', XY: "UD"}}}}})
	press(m, "ctrl+shift+g")

	if drawn, _, _ := overRow(t, m, rowSection, secConflicts, "", 2); !strings.HasSuffix(drawn, "   + ") || m.tip != "Stage All Conflicts" {
		t.Fatalf("%q, tip %q", drawn, m.tip)
	}

	drawn, x, y := overRow(t, m, rowFile, secConflicts, "a.go", 2)
	if !strings.HasSuffix(drawn, "  ↗  + ") {
		t.Fatalf("%q", drawn)
	}

	click(m, x, y, tea.MouseLeft)

	if m.modal == nil || !strings.Contains(m.modal.title, "What would you like to do?") {
		t.Fatalf("it asks what to keep: %+v", m.modal)
	}
}

// TestChangesEmptySections: with any change both headings stand, an empty one
// at 0 without a chevron or buttons, and nothing selects it.
func TestChangesEmptySections(t *testing.T) {
	m := gitModel(t)

	drawn, x, y := overRow(t, m, rowSection, secStaged, "", 2)
	if strings.Join(strings.Fields(drawn), " ") != "Staged 0" || m.tip != "" {
		t.Fatalf("nothing staged: %q, tip %q", drawn, m.tip)
	}

	click(m, x, y, tea.MouseLeft)

	if m.scm.sel >= 0 {
		t.Fatalf("a click selects %+v", m.scm.selected())
	}

	root := m.ws
	m.scm.sel = scmRowAt(m, rowSection, secChanges, "")
	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: {Branch: "main", Staged: []git.Entry{{Path: "a.go", Letter: 'M'}}}}})

	if got := rowTexts(&m.scm); !slices.Equal(got, []string{"Staged:1", "a.go", "Changes:0"}) || m.scm.selected().kind != rowFile {
		t.Fatalf("all staged: %v, on %+v", got, m.scm.selected())
	}

	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: {Branch: "main"}}})

	if got := rowTexts(&m.scm); len(got) != 0 {
		t.Fatalf("no change at all: %v", got)
	}
}
