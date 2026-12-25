package ui

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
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
	m.gitBusy = false // fire leaves the refresh an action asked for unrun
	fire(m, m.refreshGit())
	m.pv.busy = false // and the reload a refresh asks for
	fire(m, m.pv.reloadIfLive(m))
}

// headings are the diff's file headings as drawn, their blanks squeezed.
func headings(m *Model) []string {
	var out []string

	for i := range m.pv.meta {
		if m.pv.heading(i) {
			out = append(out, strings.Join(strings.Fields(ansi.Strip(m.pv.fileRow(i, 80, false, false))), " "))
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
		"▾ a.txt · not staged +1 −1", "▾ b.txt dir · not staged +1 −1", "▾ new.txt · untracked +2 −0", "▾ a.txt · staged +1 −1",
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

// TestAllChangesCuts: the rows put together from the cuts kept with the files
// are those worked out from every row, a gap unfolded and a file folded too.
func TestAllChangesCuts(t *testing.T) {
	m := allModel(t)
	p := &m.pv

	check := func(when string) {
		t.Helper()

		got, files := *p, slices.Clone(p.files)

		p.blocks = nil
		p.compact()

		if !slices.Equal(got.lines, p.lines) || !slices.Equal(got.meta, p.meta) || !slices.EqualFunc(got.plain, p.plain, slices.Equal) ||
			!maps.Equal(got.gaps, p.gaps) || !slices.Equal(files, p.files) || got.widest != p.widest {
			t.Errorf("%s: %d rows of the cuts, %d worked out", when, len(got.meta), len(p.meta))
		}

		p.blocks = got.blocks
	}

	check("loaded")

	if !p.unfold(m, p.files[1].row+1) {
		t.Fatal("no gap under the heading")
	}

	check("a gap unfolded")

	p.foldFile(m, p.files[2].row)
	check("a file folded")

	p.fixed = true
	p.compact()
	check("git's own rows")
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

	if got := fmt.Sprint(headings(m)); got != "[▾ one.txt +1 −0 ▾ two.txt +1 −0]" {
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
			msg := previewMsg{fixed: true}
			msg.renderAll(ps, m.pv.blocks[1:], true)
		}
	})
}

// shutFiles says for each file whether it is folded, its rows gone.
func shutFiles(m *Model) string {
	var b strings.Builder

	for i := range m.pv.files {
		f := m.pv.files[i]
		b.WriteString(ifElse(m.pv.gaps[f.row].n > 0 && f.end == f.row+1, "x", "."))
	}

	return b.String()
}

// TestFoldFiles folds a file by space on its heading or a click there and
// shows it again; anywhere else space pages down. The heading stays where it
// is on screen, side by side too.
func TestFoldFiles(t *testing.T) {
	m := allModel(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})

	for _, view := range []string{"inline", "split"} {
		m.st.Settings.DiffView = view
		p := &m.pv
		m.View()

		p.setLine(m, p.files[1].row)

		if out := checkWidths(t, m); !strings.Contains(out, "space collapse") {
			t.Fatalf("%s: the footer names the key:\n%s", view, out)
		}

		press(m, "space")

		if got := shutFiles(m); got != ".x.." || p.at().line != p.files[1].row {
			t.Fatalf("%s: space folds the second file: %s, cursor on %d", view, got, p.at().line)
		}

		if out := checkWidths(t, m); !strings.Contains(out, "space expand") || strings.Contains(out, "line 20 changed") {
			t.Fatalf("%s: folded:\n%s", view, out)
		}

		press(m, "space")

		y := m.mainY() + p.row(m) - p.top
		for _, want := range []string{".x..", "...."} {
			click(m, m.mainX()+30, y, tea.MouseLeft)

			if got := shutFiles(m); got != want || m.mainY()+p.row(m)-p.top != y {
				t.Fatalf("%s: a click on the heading: %s, want %s", view, got, want)
			}
		}

		p.setLine(m, p.files[1].row+3)
		press(m, "space")

		if got := shutFiles(m); got != "...." || p.at().line <= p.files[1].row+3 {
			t.Fatalf("%s: space on a line pages down: %s, on %d", view, got, p.at().line)
		}
	}
}

// TestFoldFilesClickBelow: the empty rows under a folded diff are not its
// last heading.
func TestFoldFilesClickBelow(t *testing.T) {
	m := allModel(t)
	m.pv.foldAll(m, true)
	m.View()

	click(m, m.mainX()+30, m.mainY()+len(m.pv.meta)+2, tea.MouseLeft)

	if got := shutFiles(m); got != "xxxx" {
		t.Fatalf("a click under the last file: %s", got)
	}
}

// inTitle is where text stands in the row of the tabs.
func inTitle(t *testing.T, m *Model, text string) (x, y int) {
	t.Helper()

	edge := strings.Split(ansi.Strip(m.View().Content), "\n")[m.stripY()]

	i := strings.Index(edge, text)
	if i < 0 {
		t.Fatalf("no %q in %q", text, edge)
	}

	return strWidth(edge[:i]), m.stripY()
}

// TestFoldAllFiles: Collapse All and Expand All in the menu, and the word
// beside the tabs, which names the other once every file is folded. A cursor
// in a file goes to its heading, and } goes over folded files.
func TestFoldAllFiles(t *testing.T) {
	m := allModel(t)
	p := &m.pv
	p.setLine(m, textRow(t, m, 1, "line 20 changed"))
	press(m, "m")
	choose(t, m, "Collapse All Files")

	if got := shutFiles(m); got != "xxxx" || len(p.meta) != 4 || p.at().line != 1 {
		t.Fatalf("%s, %d rows, cursor on %d", got, len(p.meta), p.at().line)
	}

	checkWidths(t, m)
	press(m, "}")

	if p.at().line != 2 {
		t.Fatalf("} from the second file goes to the third, not %d", p.at().line)
	}

	x, y := inTitle(t, m, "Expand all")
	m.Update(tea.MouseMotionMsg{X: x + 2, Y: y})
	m.View()

	if !strings.HasPrefix(m.tip, "Expand every file") {
		t.Fatalf("tooltip %q", m.tip)
	}

	click(m, x, y, tea.MouseLeft)

	if got := shutFiles(m); got != "...." {
		t.Fatalf("Expand all: %s", got)
	}

	x, y = inTitle(t, m, "Collapse all")
	click(m, x-3, y, tea.MouseLeft)

	if got := shutFiles(m); got != "...." {
		t.Fatalf("beside the word nothing folds: %s", got)
	}

	click(m, x+11, y, tea.MouseLeft)

	if got := shutFiles(m); got != "xxxx" {
		t.Fatalf("Collapse all: %s", got)
	}
}

// TestFoldFilesReload: a folded file stays folded while an agent writes and
// once it is staged, and its new half does not fold one that was open.
func TestFoldFilesReload(t *testing.T) {
	m := allModel(t)
	p := &m.pv
	p.foldFile(m, p.files[1].row)
	p.foldFile(m, p.files[0].row)

	mustWrite(t, filepath.Join(m.ws, "dir", "b.txt"), numbered(40, 20, 21))
	fire(m, p.reloadIfLive(m))

	if got := shutFiles(m); got != "xx.." || p.files[1].adds != 2 {
		t.Fatalf("after a write: %s, %q", got, headings(m))
	}

	mustGit(t, m.ws, "add", "dir/b.txt")
	seeGit(m)

	if got := shutFiles(m); got != "x..x" {
		t.Fatalf("dir/b.txt staged: %s, %q", got, headings(m))
	}

	mustGit(t, m.ws, "add", "a.txt")
	seeGit(m)

	if got := shutFiles(m); got != "..x" {
		t.Fatalf("a.txt's staged side was open: %s, %q", got, headings(m))
	}
}

// TestFindInFoldedFile finds a match in a folded file and shows it.
func TestFindInFoldedFile(t *testing.T) {
	m := allModel(t)
	m.pv.foldAll(m, true)
	press(m, "ctrl+f")
	typeText(m, "line 20 changed")

	if got := shutFiles(m); got != "..xx" { // a.txt on the way, by "l"
		t.Fatalf("the match's file unfolds: %s", got)
	}

	if got := m.pv.selectedText(); got != "line 20 changed" {
		t.Fatalf("selected %q", got)
	}
}

// TestFoldCommitFiles folds a commit's files the same.
func TestFoldCommitFiles(t *testing.T) {
	m := commitModel(t)
	mustWrite(t, filepath.Join(m.ws, "one.txt"), "1\n")
	mustWrite(t, filepath.Join(m.ws, "two.txt"), "2\n")
	mustGit(t, m.ws, "add", ".")
	mustGit(t, m.ws, "commit", "-qm", "both")
	fire(m, m.openShow(m.ws, "HEAD"))

	m.focus = onMain
	m.pv.setLine(m, m.pv.files[0].row)
	press(m, "space")

	if got := shutFiles(m); got != "x." {
		t.Fatalf("a commit's file: %s", got)
	}

	checkWidths(t, m)
}

// index is a file's text in the index.
func index(t *testing.T, m *Model, file string) string {
	t.Helper()

	out, err := git.Run(m.ws, "show", ":"+file)
	if err != nil {
		t.Fatal(err)
	}

	return out
}

// menuItem is the open menu's item called label, the menu closed.
func menuItem(t *testing.T, m *Model, label string) item {
	t.Helper()

	i := slices.IndexFunc(m.modal.items, func(it item) bool { return it.label == label })
	if i < 0 {
		t.Fatalf("no %q in %v", label, labels(m))
	}

	it := m.modal.items[i]
	m.modal = nil

	return it
}

// TestAllChangesLines stages, unstages and reverts the lines under the
// cursor of the side its block shows, and of no other file.
func TestAllChangesLines(t *testing.T) {
	m := allModel(t)
	p := &m.pv

	p.setLine(m, textRow(t, m, 0, "line 35 changed"))
	press(m, "m")
	fire(m, menuItem(t, m, "Stage Selected Ranges").run(m))
	seeGit(m)

	if got := index(t, m, "a.txt"); got != numbered(40, 5, 35) || index(t, m, "dir/b.txt") != numbered(40) {
		t.Fatalf("staged line 35 beside line 5:\n%s", got)
	}

	last := len(p.files) - 1 // a.txt, all of it staged
	p.setLine(m, textRow(t, m, last, "line 5 changed"))
	press(m, "m")

	if labels(m)[0] != "Unstage Selected Ranges" {
		t.Fatalf("a staged block's menu: %v", labels(m))
	}

	m.modal = nil
	fire(m, p.applyLines(m, git.UnstageLines))
	seeGit(m)

	if got := index(t, m, "a.txt"); got != numbered(40, 35) || mustRead(t, filepath.Join(m.ws, "a.txt")) != numbered(40, 5, 35) {
		t.Fatalf("unstaged line 5 alone, %q:\n%s", m.msg, got)
	}

	p.setLine(m, textRow(t, m, 0, "line 5 changed"))
	p.confirmRevert(m)

	if m.modal == nil || !strings.Contains(m.modal.title, "a.txt") {
		t.Fatalf("a revert asks, naming the file: %+v", m.modal)
	}

	p.setLine(m, textRow(t, m, 1, "line 20 changed")) // the cursor elsewhere before the answer
	fire(m, menuItem(t, m, "Revert").run(m))

	if got := mustRead(t, filepath.Join(m.ws, "a.txt")); got != numbered(40, 35) || mustRead(t, filepath.Join(m.ws, "dir", "b.txt")) != numbered(40, 20) {
		t.Fatalf("reverted what the question named:\n%s", got)
	}
}

// TestAllChangesLinesRefused: lines of two files, a side the action is not
// for, an untracked file and a diff that changed since do nothing.
func TestAllChangesLinesRefused(t *testing.T) {
	m := allModel(t)
	p := &m.pv

	refused := func(op git.LineOp, why string) {
		t.Helper()

		fire(m, p.applyLines(m, op))

		if m.msg == "" || !strings.Contains(m.msg, why) {
			t.Fatalf("refused with %q, want %q", m.msg, why)
		}

		if index(t, m, "a.txt") != numbered(40, 5) || index(t, m, "dir/b.txt") != numbered(40) || mustRead(t, filepath.Join(m.ws, "dir", "b.txt")) != numbered(40, 20) {
			t.Fatal("a refused action changed something")
		}
	}

	for _, view := range []string{"inline", "split"} {
		m.st.Settings.DiffView = view
		m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})

		p.setLine(m, textRow(t, m, 0, "line 35 changed"))
		p.selectTo(textRow(t, m, 1, "line 20 changed"), true)
		refused(git.StageLines, "spans several files")
		refused(git.RevertLines, "spans several files")
	}

	p.setLine(m, textRow(t, m, 0, "line 35 changed"))
	refused(git.UnstageLines, "not possible")
	p.setLine(m, textRow(t, m, 3, "line 5 changed"))
	refused(git.RevertLines, "not possible")
	p.setLine(m, textRow(t, m, 2, "n1"))
	refused(git.StageLines, "not possible")
	p.setLine(m, p.files[1].row)
	refused(git.StageLines, "no changed lines")

	p.setLine(m, textRow(t, m, 0, "line 35 changed"))
	mustWrite(t, filepath.Join(m.ws, "a.txt"), numbered(40, 1, 5, 35))
	refused(git.StageLines, "changed meanwhile")
}

// TestUnstageLinesOfRename: a renamed file's diff is against the path it had,
// in a tab of its own and in Current changes, and unstaging a line of it
// keeps the rest staged. Committed, the tab follows its later changes.
func TestUnstageLinesOfRename(t *testing.T) {
	m := commitModel(t)
	mustWrite(t, filepath.Join(m.ws, "old.txt"), numbered(20))
	mustGit(t, m.ws, "add", ".")
	mustGit(t, m.ws, "commit", "-qm", "old")
	mustGit(t, m.ws, "mv", "old.txt", "new.txt")
	mustWrite(t, filepath.Join(m.ws, "new.txt"), numbered(20, 2, 10))
	mustGit(t, m.ws, "add", ".")
	mustWrite(t, filepath.Join(m.ws, "new.txt"), numbered(20, 2, 10, 18))
	seeGit(m)

	p := &m.pv
	unstage := func(line, want string) {
		t.Helper()

		row := slices.IndexFunc(p.plain, func(l []rune) bool { return string(l) == line })
		if row < 0 || p.meta[row].kind != 'a' {
			t.Fatalf("%q is not added on row %d of %d", line, row, len(p.meta))
		}

		p.setLine(m, row)
		press(m, "m")
		fire(m, menuItem(t, m, "Unstage Selected Ranges").run(m))
		seeGit(m)

		if got := index(t, m, "new.txt"); got != want {
			t.Fatalf("%q, staged:\n%s", m.msg, got)
		}
	}

	fire(m, m.enterPreview(m.openDiff(m.ws, m.scm.status[m.ws].Staged[0], true)))
	unstage("line 2 changed", numbered(20, 10))

	fire(m, m.openAll(m.ws))
	p.foldFile(m, p.files[0].row) // its unstaged side
	unstage("line 10 changed", numbered(20))

	fire(m, m.enterPreview(m.openDiff(m.ws, m.scm.status[m.ws].Staged[0], true)))
	mustGit(t, m.ws, "commit", "-qm", "rename")
	seeGit(m)

	if p.entry.Staged || p.entry.Orig != "" || !strings.Contains(p.raw, "+line 18 changed") || strings.Contains(p.raw, "old.txt") {
		t.Fatalf("the tab after the commit: %+v\n%s", p.entry, p.raw)
	}
}

// TestAllChangesOpenFile: O opens the file the cursor is in, on its line.
func TestAllChangesOpenFile(t *testing.T) {
	m := allModel(t)
	m.pv.setLine(m, textRow(t, m, 1, "line 20 changed"))
	fire(m, m.pv.openHere(m))

	if m.pv.kind != pvFile || m.pv.path != filepath.Join(m.ws, "dir", "b.txt") || m.pv.at().line != 19 {
		t.Fatalf("O opens %s %s on row %d", m.pv.kind, m.pv.path, m.pv.at().line)
	}
}

// TestDiffTitleRoom: with little room beside the tabs the title's words go
// and its button stays whole.
func TestDiffTitleRoom(t *testing.T) {
	m := allModel(t)

	for w, want := range map[int]string{160: "1 staged · 3 not", 90: " Collapse all "} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 40})
		m.View()

		var got strings.Builder
		for _, p := range m.pv.titleParts(m) {
			got.WriteString(p.s)
		}

		if !strings.Contains(got.String(), want) || w == 90 && got.String() != want {
			t.Errorf("%d columns: %q, want %q", w, got.String(), want)
		}

		if !strings.Contains(topEdge(m), got.String()) {
			t.Errorf("%d columns: %q is cut in %q", w, got.String(), topEdge(m))
		}
	}
}

// A theme set by another TUI or the CLI recolors the open file too.
func TestThemeFromOutside(t *testing.T) {
	m := allModel(t)

	var last [2]string

	for i, theme := range []string{"vscode-light", "vscode-dark"} {
		st := m.st
		st.Settings.Theme = theme
		_, cmd := m.Update(stateMsg(st))
		fire(m, cmd)

		last[i] = m.pv.lines[len(m.pv.lines)-1]
	}

	if last[0] == last[1] {
		t.Fatal("the diff kept the colors it had")
	}
}

// Code takes the theme's colors, whatever the terminal's own background is.
func TestThemeOverTerminal(t *testing.T) {
	m := allModel(t)

	line := func(dark bool) string {
		m.dark = dark
		m.setSettings(map[string]any{"color_theme": "vscode-dark"})
		fire(m, m.pv.load(m))

		return m.pv.lines[len(m.pv.lines)-1]
	}

	if line(true) != line(false) {
		t.Fatal("a light terminal changed the dark theme's colors")
	}
}
