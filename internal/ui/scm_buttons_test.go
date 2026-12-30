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

func paths(entries []git.Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Path
	}

	return out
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
		{"stage a file", rowFile, secChanges, "two.txt", " ↗  " + icDiscard.s() + "  + ", 2, "Stage  ⏎", "two.txt up.txt | d/one.txt d/new.txt"},
		{"unstage a file", rowFile, secStaged, "up.txt", "  ↗  − ", 2, "Unstage  ⏎", " | d/one.txt two.txt up.txt d/new.txt"},
		{"stage a folder", rowDir, secChanges, "d", "  " + icDiscard.s() + "  + ", 2, "Stage Folder", "d/new.txt d/one.txt up.txt | two.txt"},
		{"stage all", rowSection, secChanges, "", "  " + icDiscard.s() + "  + ", 2, "Stage All  a", "d/new.txt d/one.txt two.txt up.txt | "},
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

// TestChangesFiltered: under a filter an action on a group or a folder takes
// the files it shows, and no other.
func TestChangesFiltered(t *testing.T) {
	section, folder := scmRow{kind: rowSection, title: secChanges}, scmRow{kind: rowDir, title: secChanges, path: "d"}

	for _, c := range []struct {
		name, filter string
		do           func(m *Model) tea.Cmd
		sides        string
	}{
		{"stage a group", "one", func(m *Model) tea.Cmd { return m.scm.stageRow(m, section) }, "d/one.txt up.txt | two.txt d/new.txt"},
		{"stage a folder", "one", func(m *Model) tea.Cmd { return m.scm.stageRow(m, folder) }, "d/one.txt up.txt | two.txt d/new.txt"},
		{"a", "two", func(m *Model) tea.Cmd { return m.scm.key(m, keyMsg("a")) }, "two.txt up.txt | d/one.txt d/new.txt"},
		{"a, nothing found", "zzz", func(m *Model) tea.Cmd { return m.scm.key(m, keyMsg("a")) }, "up.txt | d/one.txt two.txt d/new.txt"},
		{"u, nothing found", "two", func(m *Model) tea.Cmd { return m.scm.key(m, keyMsg("u")) }, "up.txt | d/one.txt two.txt d/new.txt"},
		{"u", "up", func(m *Model) tea.Cmd { return m.scm.key(m, keyMsg("u")) }, " | d/one.txt two.txt up.txt d/new.txt"},
		{"U", "two", func(m *Model) tea.Cmd { return m.scm.key(m, keyMsg("U")) }, "up.txt | d/one.txt two.txt d/new.txt"},
		{"discard a group", "two", func(m *Model) tea.Cmd {
			m.scm.discard(m, section)
			return menuItem(t, m, "Discard").run(m)
		}, "up.txt | d/one.txt d/new.txt"},
		{"discard a folder", "one", func(m *Model) tea.Cmd {
			m.scm.discard(m, folder)
			return menuItem(t, m, "Discard").run(m)
		}, "up.txt | two.txt d/new.txt"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := buttonsModel(t)
			m.filters[viewGit].on = true
			m.filters[viewGit].input.SetValue(c.filter)
			m.scm.build(m)

			section.root, folder.root = m.ws, m.ws
			fireAll(m, c.do(m))

			if got := gitSides(t, m); got != c.sides {
				t.Fatalf("staged | changed: %q, want %q", got, c.sides)
			}
		})
	}
}

// TestChangesCursorAfterStage: ⏎ on one file after another goes down the
// changes, whose folders go with their last file, then up from the last one;
// it never lands on a file it just staged.
func TestChangesCursorAfterStage(t *testing.T) {
	m := buttonsModel(t) // d/new.txt, d/one.txt, two.txt
	mustWrite(t, filepath.Join(m.ws, "z.txt"), "new\n")
	seeGit(m)

	m.scm.sel = scmRowAt(m, rowFile, secChanges, "d/one.txt")

	for _, next := range []string{"two.txt", "z.txt", "d/new.txt", ""} {
		fireAll(m, m.scm.key(m, keyMsg("enter")))
		seeGit(m)

		r := m.scm.selected()
		if next == "" && r == nil {
			break
		}

		if r == nil || r.title != secChanges || r.entry.Path != next {
			t.Fatalf("on %+v, want %q", r, next)
		}
	}

	if got := gitSides(t, m); got != "d/new.txt d/one.txt two.txt up.txt z.txt | " {
		t.Fatalf("staged | changed: %q", got)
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

// buttonRow is the button under the message box as drawn, its blanks
// squeezed, and the place n cells from its row's end.
func buttonRow(t *testing.T, m *Model, n int) (drawn string, x, y int) {
	t.Helper()

	rc := m.viewRect(viewGit)
	y = m.bodyTop(viewGit) + rowIndex(&m.scm, rowCommit, m.scm.root())
	line := ansi.Cut(strings.Split(checkWidths(t, m), "\n")[y], rc.x, rc.x+rc.w)

	return strings.Join(strings.Fields(ansi.Strip(line)), " "), rc.x + rc.w - n, y
}

// TestCommitButton names what is next for the repository, muted with nothing
// staged, and its tip the key.
func TestCommitButton(t *testing.T) {
	file := []git.Entry{{Path: "a.go", Letter: 'M'}}

	for _, c := range []struct {
		st         git.Status
		label, tip string
		muted      bool
	}{
		{git.Status{Branch: "main", Upstream: "o/main", Changes: file}, "✓ Commit ▾", "Commit  C", true},
		{git.Status{Branch: "main", Upstream: "o/main", Staged: file}, "✓ Commit ▾", "Commit  C", false},
		{git.Status{Branch: "main", Upstream: "o/main"}, "✓ Commit ▾", "Commit  C", true},
		{git.Status{Branch: "main"}, "Publish Branch", "Publish Branch  S", false},
		{git.Status{Branch: detached}, "✓ Commit ▾", "Commit  C", true},
		{git.Status{Branch: "main", Upstream: "o/main", Ahead: 1, Behind: 2}, "Sync Changes 2↓ 1↑", "Pull, then push  S", false},
		{git.Status{Branch: "main", Op: "merge", Staged: file}, "✓ Continue", "Continue the merge  C", false},
		{git.Status{Branch: "main", Op: "rebase", Conflicts: file}, "✓ Continue", "Continue the rebase  C", true},
	} {
		m := testModelSized(t, 120, 40)
		root := m.ws
		m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: c.st}})
		press(m, "ctrl+shift+g")

		drawn, x, y := buttonRow(t, m, 15)
		if muted := m.scm.commitButton(root).muted; drawn != c.label || muted != c.muted {
			t.Fatalf("%+v: button %q, muted %v", c.st, drawn, muted)
		}

		m.Update(tea.MouseMotionMsg{X: x, Y: y})
		checkWidths(t, m)

		if m.tip != c.tip {
			t.Fatalf("%q: tip %q", c.label, m.tip)
		}
	}
}

// TestCommitButtonClick commits what is staged, its ∨ offers the other ways,
// and once all is committed publishes the branch.
func TestCommitButtonClick(t *testing.T) {
	m := buttonsModel(t)
	m.scm.input.SetValue("from the button")

	_, x, y := buttonRow(t, m, 3)
	click(m, x, y, tea.MouseLeft)

	if m.modal == nil || strings.Join(labels(m), ",") != "Commit,Commit (Amend),Commit & Push" {
		t.Fatalf("the ∨: %+v", m.modal)
	}

	m.modal = nil
	_, x, y = buttonRow(t, m, 15)
	_, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	fireAll(m, cmd)

	if out, err := git.Run(m.ws, "log", "-1", "--format=%s"); err != nil || strings.TrimSpace(out) != "from the button" {
		t.Fatalf("committed %q, %v", out, err)
	}

	mustGit(t, m.ws, "add", ".")
	mustGit(t, m.ws, "commit", "-qm", "rest")

	bare := t.TempDir()
	mustGit(t, bare, "init", "-q", "--bare")
	mustGit(t, m.ws, "remote", "add", "origin", bare)
	seeGit(m)

	drawn, x, y := buttonRow(t, m, 15)
	if drawn != "Publish Branch" {
		t.Fatalf("nothing to commit, no upstream: %q", drawn)
	}

	_, cmd = m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	fireAll(m, cmd)

	if m.scm.busy != "publishing" {
		t.Fatalf("a click publishes: busy %q, %q", m.scm.busy, m.msg)
	}
}
