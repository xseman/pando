package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
)

// allModel shows every uncommitted change of a repository in one tab: a.txt
// staged in part, lines 5 and 35 of its 40, dir/b.txt changed, new.txt
// untracked.
func allModel(t *testing.T) *Model {
	t.Helper()

	m := commitModel(t)
	mustWrite(t, filepath.Join(m.ws, "a.txt"), numbered(40))
	mustWrite(t, filepath.Join(m.ws, "dir", "b.txt"), numbered(40))
	mustGit(t, m.ws, "add", ".")
	mustGit(t, m.ws, "commit", "-qm", "files")

	mustWrite(t, filepath.Join(m.ws, "a.txt"), numbered(40, 5))
	mustGit(t, m.ws, "add", "a.txt")
	mustWrite(t, filepath.Join(m.ws, "a.txt"), numbered(40, 5, 35))
	mustWrite(t, filepath.Join(m.ws, "dir", "b.txt"), numbered(40, 20))
	mustWrite(t, filepath.Join(m.ws, "new.txt"), "n1\nn2\n")
	seeGit(m)

	fire(m, m.scm.key(m, keyMsg("v")))

	return m
}

// numbered is n numbered lines, those at changed.
func numbered(n int, at ...int) string {
	var b strings.Builder

	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "line %d", i)

		for _, a := range at {
			if a == i {
				b.WriteString(" changed")
			}
		}

		b.WriteByte('\n')
	}

	return b.String()
}

// seeGit is what the tick does: git's status, then what it changed on screen.
func seeGit(m *Model) {
	fire(m, m.refreshGit())
	m.pv.busy = false // the reload the refresh asked for is not run here: this one is
	fire(m, m.pv.reloadIfLive(m))
}

// headings are the diff's file headings as drawn, their blanks squeezed.
func headings(m *Model) []string {
	var out []string

	for i := range m.pv.meta {
		if m.pv.heading(i) {
			out = append(out, strings.Join(strings.Fields(ansi.Strip(m.pv.fileRow(i, 80, false))), " "))
		}
	}

	return out
}

// textRow is the row of the diff reading text, after the heading with file.
func textRow(t *testing.T, m *Model, file int, text string) int {
	t.Helper()

	f := m.pv.files[file]
	for i := f.row; i < f.end; i++ {
		if string(m.pv.plain[i]) == text {
			return i
		}
	}

	t.Fatalf("%s has no row %q", f.entry.Path, text)

	return 0
}

// TestAllChanges opens every uncommitted change in one tab: each file under a
// heading that says which side it is on, one staged in part twice, and the
// sum beside the tabs.
func TestAllChanges(t *testing.T) {
	m := allModel(t)

	want := []string{
		"a.txt · not staged +1 −1", "b.txt dir · not staged +1 −1", "new.txt · untracked +2 −0", "a.txt · staged +1 −1",
	}
	if got := headings(m); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("headings %q, want %q", got, want)
	}

	out := checkWidths(t, m)
	if !strings.Contains(out, "Current changes") || !strings.Contains(topEdge(m), "1 staged · 3 not   +5 −3") {
		t.Fatalf("the tab and its sum:\n%s", out)
	}

	if m.pv.transient {
		t.Fatal("the next file clicked must not take its tab")
	}

	m.st.Settings.DiffView = "split"
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})

	if out := checkWidths(t, m); !m.pv.split(m) || !strings.Contains(out, "b.txt dir · not staged") {
		t.Fatalf("side by side:\n%s", out)
	}
}

// TestAllChangesEmpty says so, and fills once there is a change.
func TestAllChangesEmpty(t *testing.T) {
	m := commitModel(t)
	seeGit(m)
	fire(m, m.openAll(m.ws))

	if out := checkWidths(t, m); !m.pv.empty() || !strings.Contains(out, noChanges) {
		t.Fatalf("nothing uncommitted:\n%s", out)
	}

	press(m, "}", "]", "enter", "O")
	mustWrite(t, filepath.Join(m.ws, "new.txt"), "x\n")
	seeGit(m)

	if len(m.pv.files) != 1 || m.pv.empty() {
		t.Fatalf("a new file: %q", headings(m))
	}
}

// TestAllChangesReloadKeepsPlace: an agent writes another file, one above
// it, or stages the one the cursor is in; the cursor stays on its line and on
// its screen row, a view scrolled off it on what it showed, and an unfolded
// gap unfolded.
func TestAllChangesReloadKeepsPlace(t *testing.T) {
	m := allModel(t)
	p := &m.pv

	m.pv.unfold(m, p.files[1].row+1) // dir/b.txt's first gap
	p.setLine(m, textRow(t, m, 1, "line 20 changed"))
	p.scrollTo(m, 7)

	onLine := func(when, path string, staged bool) {
		t.Helper()

		f := p.files[p.fileAt(p.at().line)]
		if got := string(p.plain[p.at().line]); got != "line 20 changed" || f.entry.Path != path || f.entry.Staged != staged || p.row(m)-p.top != 7 {
			t.Fatalf("%s: cursor on %q of %s, staged %v, screen row %d", when, got, f.entry.Path, f.entry.Staged, p.row(m)-p.top)
		}
	}
	onLine("before", "dir/b.txt", false)

	mustWrite(t, filepath.Join(m.ws, "a.txt"), numbered(40, 1, 5, 12, 35)) // the same status, only the file's time
	fire(m, p.reloadIfLive(m))
	onLine("after a write above", "dir/b.txt", false)

	if textRow(t, m, 1, "line 3") == 0 || p.files[0].adds != 3 {
		t.Fatalf("the gap folded again, or the write is not there: %q", headings(m))
	}

	mustWrite(t, filepath.Join(m.ws, "a.a"), "first\n")
	seeGit(m)
	onLine("after a new file above", "dir/b.txt", false)

	mustGit(t, m.ws, "add", "dir/b.txt")
	seeGit(m)
	onLine("after staging", "dir/b.txt", true)

	p.top = 0 // the wheel, the cursor left below
	top := string(p.plain[p.rowLine(m, 3)])
	p.top = 3

	mustWrite(t, filepath.Join(m.ws, "a.a"), "first\nsecond\n")
	fire(m, p.reloadIfLive(m))

	if got := string(p.plain[p.rowLine(m, p.top)]); got != top {
		t.Fatalf("the view shows %q first, had %q", got, top)
	}

	mustGit(t, m.ws, "commit", "-qm", "gone", "--", "dir/b.txt")
	seeGit(m)

	if n := p.at().line; !p.heading(n) {
		t.Fatalf("its file committed, the cursor goes to the heading that took the place: %q", string(p.plain[n]))
	}
}

// TestAllChangesReuse renders again only the file an agent wrote, and all of
// them in a new look.
func TestAllChangesReuse(t *testing.T) {
	m := allModel(t)
	was := m.pv.blocks

	mustWrite(t, filepath.Join(m.ws, "a.txt"), numbered(40, 5, 36))
	fire(m, m.pv.reloadIfLive(m))

	same := func(i int) bool { return &was[i].rows.lines[0] == &m.pv.blocks[i].rows.lines[0] }
	if same(0) || !same(1) || !same(2) || !same(3) {
		t.Fatal("only a.txt changed")
	}

	if cmd := m.pv.reloadIfLive(m); cmd != nil {
		t.Fatal("nothing changed since")
	}

	m.pv.raw = ""
	fire(m, m.pv.load(m))

	if same(1) {
		t.Fatal("a new look draws every file")
	}
}

// TestAllChangesLong: past the rows a diff shows whole, git's three lines
// stand around the changes, each file is cut on its own and none is missing.
func TestAllChangesLong(t *testing.T) {
	m := commitModel(t)
	mustWrite(t, filepath.Join(m.ws, "big.txt"), strings.Repeat("x\n", maxPreviewLines+500))
	mustWrite(t, filepath.Join(m.ws, "small.txt"), "y\n")
	mustWrite(t, filepath.Join(m.ws, "zero"), "a\x00b")
	seeGit(m)
	fire(m, m.openAll(m.ws))

	if !m.pv.fixed || len(m.pv.files) != 3 || m.pv.files[0].adds != maxPreviewLines+500 {
		t.Fatalf("fixed %v, %q", m.pv.fixed, headings(m))
	}

	f := m.pv.files[0]
	if last := string(m.pv.plain[f.end-1]); f.end-f.row != maxPreviewLines+2 || last != "[500 more lines]" {
		t.Fatalf("big.txt shows %d rows, the last %q", f.end-f.row, last)
	}

	textRow(t, m, 1, "y")
	textRow(t, m, 2, "Binary files /dev/null and b/zero differ")
	checkWidths(t, m)
}

// TestCommitHeadings: a commit's files have the same headings, without a side.
func TestCommitHeadings(t *testing.T) {
	m := commitModel(t)
	mustWrite(t, filepath.Join(m.ws, "one.txt"), "1\n")
	mustWrite(t, filepath.Join(m.ws, "two.txt"), "2\n")
	mustGit(t, m.ws, "add", ".")
	mustGit(t, m.ws, "commit", "-qm", "both")
	fire(m, m.openShow(m.ws, "HEAD"))

	if got := fmt.Sprint(headings(m)); got != "[one.txt +1 −0 two.txt +1 −0]" {
		t.Fatalf("headings %s", got)
	}
}

// BenchmarkViewAllChanges draws a frame of 400 files' changes, some 40 000
// rows; its reload renders one of them again.
func BenchmarkViewAllChanges(b *testing.B) {
	m := testModelSized(b, 160, 50)

	var ps []git.Patch

	for i := range 400 {
		text := strings.ReplaceAll(longDiff(100, 20, 60), "f.go", fmt.Sprintf("d/f%d.go", i))
		ps = append(ps, git.Patch{Entry: git.Entry{Path: fmt.Sprintf("d/f%d.go", i), Letter: 'M'}, Text: text})
	}

	m.pv = preview{kind: pvAll, root: m.ws, name: allName, fixed: true}
	m.preview, m.focus = true, onMain

	msg := previewMsg{key: m.pv.id(), fixed: true}
	msg.renderAll(ps, nil, true)

	b.Run("load", func(b *testing.B) {
		for b.Loop() {
			m.pv.onLoad(m, msg)
		}
	})
	m.pv.onLoad(m, msg)

	if len(m.pv.meta) < 40000 {
		b.Fatalf("%d rows", len(m.pv.meta))
	}

	for _, view := range []string{"inline", "split"} {
		m.st.Settings.DiffView = view

		b.Run(view, func(b *testing.B) {
			for b.Loop() {
				press(m, "down")
				m.View()
			}
		})
	}

	b.Run("render", func(b *testing.B) {
		for b.Loop() {
			var msg previewMsg
			msg.renderAll(ps, m.pv.blocks[1:], true)
		}
	})
}
