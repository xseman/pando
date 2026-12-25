package ui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
)

// submit presses enter in a prompt and delivers what its command produces.
func submit(m *Model) {
	_, cmd := m.Update(keyMsg("enter"))
	fire(m, cmd)
}

func TestExplorerContextMenu(t *testing.T) {
	m := testModel(t)
	top := m.bodyTop(viewFiles) // row 0 is src, row 1 README.md

	for _, c := range []struct {
		name string
		y    int
		want []string
	}{
		{"file", top + 1, []string{
			"New File…", "New Folder…", "",
			"Open Containing Folder", "Open with Default App", "Edit in $EDITOR", "",
			"Cut", "Copy", "Paste", "",
			"Copy Name", "Copy Path", "Copy Relative Path", "",
			"Duplicate…", "Rename…", "Delete…", "",
			"Stage Changes", "Collapse All",
		}},
		{"folder", top, []string{
			"New File…", "New Folder…", "",
			"Open Containing Folder", "Find in Folder…", "",
			"Cut", "Copy", "Paste", "",
			"Copy Name", "Copy Path", "Copy Relative Path", "",
			"Duplicate…", "Rename…", "Delete…", "",
			"Stage Changes", "Collapse All",
		}},
		{"below the tree", top + 5, []string{
			"New File…", "New Folder…", "",
			"Open Containing Folder", "Find in Folder…", "",
			"Paste", "",
			"Copy Name", "Copy Path", "",
			"Refresh", "Show Hidden Files", "Collapse All",
		}},
	} {
		click(m, 5, c.y, tea.MouseRight)

		if m.modal == nil || !slices.Equal(labels(m), c.want) {
			t.Fatalf("%s menu = %q, want %q", c.name, labels(m), c.want)
		}

		checkWidths(t, m)
		m.modal = nil
	}

	if m.ex.selected() != nil {
		t.Fatal("a right click below the tree clears the selection, so the menu acts on the root")
	}

	for key, root := range map[string]bool{"O": true, "c": true, "y": true, "F": true, "Y": false, "R": false, "D": false, "d": false, "s": false} {
		if got := m.ex.action(key) != nil; got != root {
			t.Errorf("with nothing selected, action %q applies = %v, want %v", key, got, root)
		}
	}
	// The keys walk over the rule between groups.
	click(m, 5, top+1, tea.MouseRight)
	press(m, "down", "down")

	if got := m.modal.disp[m.modal.l.sel].label; got != "Open Containing Folder" {
		t.Fatalf("down from New Folder… lands on %q", got)
	}
}

// TestExplorerSort orders a folder by name, letter case aside.
func TestExplorerSort(t *testing.T) {
	m := testModel(t)
	for _, f := range []string{"b.go", "a.md", "C.go", ".env", "z"} {
		mustWrite(t, filepath.Join(m.ws, "sorted", f), "")
	}

	m.ex.expanded[filepath.Join(m.ws, "sorted")] = true
	m.st.Settings.Hidden = true
	names := func() []string {
		var out []string

		for _, n := range m.ex.nodes {
			if filepath.Base(filepath.Dir(n.path)) == "sorted" {
				out = append(out, n.name)
			}
		}

		return out
	}

	m.ex.rebuild(m)

	if got := names(); !slices.Equal(got, []string{".env", "a.md", "b.go", "C.go", "z"}) {
		t.Fatalf("by name: %q", got)
	}
}

func TestExplorerDuplicate(t *testing.T) {
	m := testModel(t)
	readme, src := filepath.Join(m.ws, "README.md"), filepath.Join(m.ws, "src")

	m.ex.reveal(m, readme)
	press(m, "d")

	if m.modal == nil || m.modal.input.Value() != "README copy.md" {
		t.Fatalf("duplicate prompt: %+v", m.modal)
	}

	submit(m)

	if got := mustRead(t, filepath.Join(m.ws, "README copy.md")); got != "# hi\n" {
		t.Fatalf("copy holds %q", got)
	}

	if n := m.ex.selected(); n == nil || n.name != "README copy.md" {
		t.Fatalf("the copy is selected: %+v", n)
	}

	m.ex.reveal(m, readme)
	press(m, "d")

	if v := m.modal.input.Value(); v != "README copy 2.md" {
		t.Fatalf("second copy is offered as %q", v)
	}

	m.modal = nil
	// A folder is copied with everything in it.
	m.ex.reveal(m, src)
	press(m, "d")
	submit(m)

	if got := mustRead(t, filepath.Join(m.ws, "src copy", "deep", "x.go")); got != "package x\n" {
		t.Fatalf("folder copy holds %q", got)
	}
	// Into itself it refuses rather than copying forever.
	m.ex.reveal(m, src)
	press(m, "d")
	m.modal.input.SetValue("src/inner")
	submit(m)

	if _, err := os.Lstat(filepath.Join(src, "inner")); err == nil || !m.msgErr {
		t.Fatalf("duplicating a folder into itself: err=%v flash=%q", err, m.msg)
	}
}

func TestDuplicateKeepsModeAndLinks(t *testing.T) {
	dir := t.TempDir()
	script, link := filepath.Join(dir, "run.sh"), filepath.Join(dir, "latest")
	mustWrite(t, script, "#!/bin/sh\n")

	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink("run.sh", link); err != nil {
		t.Fatal(err)
	}

	if err := duplicate(script, script+".bak"); err != nil {
		t.Fatal(err)
	}

	if st, err := os.Stat(script + ".bak"); err != nil || st.Mode().Perm() != 0o755 {
		t.Fatalf("copy mode: %v %v", st, err)
	}

	if err := duplicate(link, link+"2"); err != nil {
		t.Fatal(err)
	}

	if target, err := os.Readlink(link + "2"); err != nil || target != "run.sh" {
		t.Fatalf("a symlink is copied as a link: %q %v", target, err)
	}

	if err := duplicate(script, link); err == nil {
		t.Fatal("duplicate must not overwrite")
	}
}

func TestCopyName(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.tar.gz copy"), "")

	for _, c := range []struct {
		name string
		dir  bool
		want string
	}{
		{"main.go", false, "main copy.go"},
		{".env", false, ".env copy"},
		{"Makefile", false, "Makefile copy"},
		{"v1.2", true, "v1.2 copy"},
		{"a.tar.gz", false, "a.tar copy.gz"},
	} {
		if got := copyName(filepath.Join(dir, c.name), c.dir); got != c.want {
			t.Errorf("copyName(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestFindInFolder(t *testing.T) {
	m := testModel(t)

	m.ex.reveal(m, filepath.Join(m.ws, "src", "deep"))
	press(m, "F")

	if v := m.side; v != viewSearch || !m.sr.query.Focused() || !m.sr.showDetails || m.sr.include.Value() != "src/deep/**" {
		t.Fatalf("Find in Folder: view=%d include=%q details=%v", v, m.sr.include.Value(), m.sr.showDetails)
	}

	press(m, "esc") // back to the tree, the keyboard with it
	m.ex.l.sel = -1
	press(m, "F")

	if m.sr.include.Value() != "" {
		t.Fatalf("the root searches everything, include=%q", m.sr.include.Value())
	}
}

// A folder named like a glob (Next.js app/[id]) matches itself, not app/i.
func TestFindInFolderQuotesGlobs(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "app", "[id]", "page.go"), "needle\n")
	mustWrite(t, filepath.Join(root, "app", "i", "page.go"), "needle\n")
	mustGit(t, root, "init", "-q")

	engines := []string{"git"}
	if _, err := exec.LookPath("rg"); err == nil {
		engines = append(engines, "rg")
	}

	include := globQuote("app/[id]") + "/**"
	for _, e := range engines {
		files, _, err := runSearch(context.Background(), root, searchOpts{query: "needle", include: include}, e, nil)

		var got []string
		for _, f := range files {
			got = append(got, f.path)
		}

		if err != nil || strings.Join(got, " ") != "app/[id]/page.go" {
			t.Errorf("%s include %q = %q (%v)", e, include, got, err)
		}
	}
}

// pressFire presses k and delivers what its command produces, once.
func pressFire(m *Model, k string) {
	_, cmd := m.Update(keyMsg(k))
	fire(m, cmd)
}

func TestExplorerCutCopyPaste(t *testing.T) {
	m := testModel(t)
	readme, src := filepath.Join(m.ws, "README.md"), filepath.Join(m.ws, "src")

	pasteItem := func() item {
		for _, it := range m.ex.items(m) {
			if it.label == "Paste" {
				return it
			}
		}

		t.Fatal("no Paste in the menu")

		return item{}
	}
	if pasteItem().run != nil || m.ex.action("ctrl+v") != nil {
		t.Fatal("Paste is greyed out until Cut or Copy")
	}
	// ^c in Explorer copies the entry instead of quitting; ^v pastes into
	// the selected folder, then beside the original under a copy's name.
	m.ex.reveal(m, readme)
	pressFire(m, "ctrl+c")

	if !slices.Equal(m.ex.clip, []string{readme}) || m.ex.cut || pasteItem().run == nil {
		t.Fatalf("copy: clip=%q cut=%v", m.ex.clip, m.ex.cut)
	}

	m.ex.reveal(m, src)
	pressFire(m, "ctrl+v")

	if got := mustRead(t, filepath.Join(src, "README.md")); got != "# hi\n" || mustRead(t, readme) != "# hi\n" {
		t.Fatalf("pasted copy holds %q", got)
	}

	if n := m.ex.selected(); n == nil || n.path != filepath.Join(src, "README.md") {
		t.Fatalf("the pasted entry is selected: %+v", n)
	}

	pressFire(m, "ctrl+v") // on src/README.md: into src again, which has one now
	mustRead(t, filepath.Join(src, "README copy.md"))

	if !slices.Equal(m.ex.clip, []string{readme}) {
		t.Fatal("a copy can be pasted again")
	}
	// ^x fades the entry; the paste moves it and empties the clipboard.
	m.ex.reveal(m, readme)
	pressFire(m, "ctrl+x")

	if !m.ex.cut || !strings.Contains(m.View().Content, fgParams(pal.ignored)) {
		t.Fatal("a cut entry is drawn faded")
	}

	m.ex.reveal(m, filepath.Join(src, "deep"))
	pressFire(m, "ctrl+v")

	if _, err := os.Lstat(readme); err == nil || mustRead(t, filepath.Join(src, "deep", "README.md")) != "# hi\n" {
		t.Fatalf("cut and paste moves the file: %v", err)
	}

	if len(m.ex.clip) != 0 || m.ex.cut {
		t.Fatalf("a moved entry is pasted once: clip=%q", m.ex.clip)
	}
	// A folder does not go into itself, copied or moved.
	for _, k := range []string{"ctrl+c", "ctrl+x"} {
		m.ex.reveal(m, src)
		pressFire(m, k)
		m.ex.reveal(m, filepath.Join(src, "deep"))
		pressFire(m, "ctrl+v")

		if !m.msgErr || !strings.Contains(m.msg, "into itself") {
			t.Fatalf("%s then paste into a subfolder: flash %q", k, m.msg)
		}

		mustRead(t, filepath.Join(src, "deep", "x.go"))
	}
	// A move never replaces what is there.
	mustWrite(t, filepath.Join(m.ws, "x.go"), "other\n")
	m.ex.rebuild(m)
	m.ex.reveal(m, filepath.Join(m.ws, "x.go"))
	pressFire(m, "ctrl+x")
	m.ex.reveal(m, filepath.Join(src, "deep", "x.go"))
	pressFire(m, "ctrl+v")

	if !m.msgErr || mustRead(t, filepath.Join(src, "deep", "x.go")) != "package x\n" {
		t.Fatalf("move onto a taken name: flash %q", m.msg)
	}

	if !slices.Equal(m.ex.clip, []string{filepath.Join(m.ws, "x.go")}) || !m.ex.cut {
		t.Fatal("a move that failed keeps the cut for another try")
	}
}

// treeLead is the first of lines with name, up to it: a tree row's indent
// guides and chevron as plain text, and the level of the lit guide, -1 for
// none.
func treeLead(t *testing.T, lines []string, name string) (string, int) {
	t.Helper()

	for _, l := range lines {
		before, _, ok := strings.Cut(ansi.Strip(l), name)
		if !ok {
			continue
		}

		lit := -1
		if b, _, ok := strings.Cut(ansi.Cut(l, 0, ansi.StringWidth(before)), fgParams(pal.indentGuide)); ok {
			lit = strings.Count(ansi.Strip(b), "│")
		}

		return before, lit
	}

	t.Fatalf("no %q in\n%s", name, ansi.Strip(strings.Join(lines, "\n")))

	return "", -1
}

// TestExplorerIndentGuides draws VS Code's indent guides: a rule under each
// open folder's chevron down its children, none at the root.
// TestExplorerShowsAppliedFile lists a file a code action created as soon as
// the edit is applied, not at the next tick.
func TestExplorerShowsAppliedFile(t *testing.T) {
	m := testModel(t)
	mustWrite(t, filepath.Join(m.ws, "made_test.go"), "package a\n")
	m.onApplied(appliedMsg{title: "Add test"})

	if !slices.ContainsFunc(m.ex.nodes, func(n exNode) bool { return n.name == "made_test.go" }) {
		t.Fatal("the new file is not in the tree")
	}
}

func TestExplorerIndentGuides(t *testing.T) {
	m := testModel(t)
	mustWrite(t, filepath.Join(m.ws, "src", "y.go"), "")
	m.ex.expanded[filepath.Join(m.ws, "src")] = true
	m.ex.expanded[filepath.Join(m.ws, "src", "deep")] = true
	m.ex.rebuild(m)

	lines := m.ex.lines(m, 40, len(m.ex.nodes))
	prefix := func(name string) string {
		t.Helper()

		i := slices.IndexFunc(m.ex.nodes, func(n exNode) bool { return n.name == name })
		if i < 0 {
			t.Fatalf("no %s in %+v", name, m.ex.nodes)
		}

		before, _, _ := strings.Cut(ansi.Strip(lines[i]), name)

		return before
	}

	for name, want := range map[string]string{"src": " ▾ ", "deep": " │ ▾ ", "x.go": " │ │   ", "y.go": " │   ", "README.md": "   "} {
		if got := prefix(name); !strings.HasPrefix(got, want) || strings.Count(got, "│") != strings.Count(want, "│") {
			t.Errorf("%s: %q, want guides %q", name, got, want)
		}
	}
	// The active guide is lit, VS Code's: the selected open folder's, else
	// the selection's parent's, on the rows under that folder.
	index := func(name string) int {
		return slices.IndexFunc(m.ex.nodes, func(n exNode) bool { return n.name == name })
	}
	lit := func(name string) int { // the level of the lit guide on name's row, -1 for none
		before, _, ok := strings.Cut(m.ex.lines(m, 40, len(m.ex.nodes))[index(name)], fgParams(pal.indentGuide))
		if !ok {
			return -1
		}

		return strings.Count(ansi.Strip(before), "│")
	}

	for sel, want := range map[string]map[string]int{
		"x.go":      {"deep": -1, "x.go": 1, "y.go": -1},
		"deep":      {"deep": -1, "x.go": 1, "y.go": -1},
		"y.go":      {"src": -1, "deep": 0, "x.go": 0, "y.go": 0},
		"README.md": {"deep": -1, "x.go": -1, "y.go": -1},
	} {
		m.ex.l.sel = index(sel)

		for name, level := range want {
			if got := lit(name); got != level {
				t.Errorf("%s selected: %s lights level %d, want %d", sel, name, got, level)
			}
		}
	}
}

func TestExplorerAutoReveal(t *testing.T) {
	m := testModel(t)
	other := t.TempDir()
	deep := filepath.Join(other, "src", "deep", "y.go")
	mustWrite(t, deep, "package deep\n")

	m.wss = append(m.wss, proto.Workspace{Path: other, Project: other, Branch: "b"})
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "s2", Workspace: other, Agent: "shell"}, Status: "idle"})
	m.st.Editors = map[string]proto.Editors{other: {Open: []proto.Editor{{Path: deep}}}}

	// Switching to the session from Sessions selects its file, folders
	// unfolded, behind the view in front.
	fire(m, m.showView(viewAgents)) // the keyboard in Sessions, as a click on a workspace row leaves it
	fire(m, m.switchSession("s2"))

	if n := m.ex.selected(); n == nil || n.path != deep || !m.ex.expanded[filepath.Dir(deep)] {
		t.Fatalf("Explorer selected %+v", n)
	}

	if m.side != viewAgents {
		t.Fatal("Explorer covered Sessions")
	}

	// Picking another editor tab selects its file.
	readme := filepath.Join(other, "README.md")
	mustWrite(t, readme, "# hi\n")
	m.ex.rebuild(m)
	fire(m, m.openFile(readme, false))
	fire(m, m.showView(viewAgents))
	fire(m, m.showEditor(0))

	if n := m.ex.selected(); n == nil || n.path != deep || m.side != viewAgents {
		t.Fatalf("tab: Explorer selected %+v, in front %v", n, m.side)
	}

	// Opened from Search, the file is selected behind it.
	fire(m, m.showView(viewSearch))
	fire(m, m.openFile(readme, true))

	if n := m.ex.selected(); n == nil || n.path != readme {
		t.Fatalf("search: Explorer selected %+v", n)
	}

	if m.side != viewSearch {
		t.Fatal("search: Explorer covered the view the file was opened from")
	}

	// A change opened from Source Control reveals the file it changed.
	fire(m, m.openDiff(other, git.Entry{Path: filepath.Join("src", "deep", "y.go")}, true))

	if n := m.ex.selected(); n == nil || n.path != deep {
		t.Fatalf("diff: Explorer selected %+v", n)
	}
}

// TestExplorerNewFolder: N makes a folder, not a file of its name.
func TestExplorerNewFolder(t *testing.T) {
	m := testModel(t)
	m.ex.reveal(m, filepath.Join(m.ws, "README.md"))

	press(m, "N")
	typeText(m, "made")
	submit(m)

	if st, err := os.Stat(filepath.Join(m.ws, "made")); err != nil || !st.IsDir() {
		t.Fatalf("New Folder made %v, %v", st, err)
	}
}

// TestExplorerDrop: a file dropped on the Explorer, a path the terminal
// pastes, is copied into the selected folder; one there already is not.
func TestExplorerDrop(t *testing.T) {
	m := testModel(t)
	from := filepath.Join(t.TempDir(), "notes.txt")
	mustWrite(t, from, "dropped\n")

	m.showView(viewFiles)
	m.side, m.focus = viewFiles, onSide
	m.ex.reveal(m, filepath.Join(m.ws, "src"))

	_, cmd := m.Update(tea.PasteMsg{Content: from})
	fire(m, cmd)

	if got := mustRead(t, filepath.Join(m.ws, "src", "notes.txt")); got != "dropped\n" {
		t.Fatalf("the dropped file holds %q", got)
	}

	if n := m.ex.selected(); n == nil || n.name != "notes.txt" {
		t.Fatalf("the copy is selected: %+v", n)
	}

	m.ex.reveal(m, filepath.Join(m.ws, "src"))

	_, cmd = m.Update(tea.PasteMsg{Content: from})

	if msg, ok := cmd().(flashMsg); !ok || !strings.Contains(msg.text, "already") {
		t.Fatalf("a drop over a file there: %+v", msg)
	}
}

// fireAll delivers what cmd produces, a tea.Batch's or a tea.Sequence's
// messages each (bubbletea keeps the latter's type to itself).
func fireAll(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}

	msg := cmd()
	if v := reflect.ValueOf(msg); v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]() {
		for i := range v.Len() {
			c, _ := v.Index(i).Interface().(tea.Cmd)
			fireAll(m, c)
		}

		return
	}

	m.Update(msg)
}

// TestExplorerMultiSelect is VS Code's multi-selection: ctrl+click adds and
// drops a row, shift+click and shift+↓ mark a run, a plain move or esc
// clears it, and Copy, Paste and Delete take every selected row.
func TestExplorerMultiSelect(t *testing.T) {
	m := testModel(t)
	a, b, readme := filepath.Join(m.ws, "a.txt"), filepath.Join(m.ws, "b.txt"), filepath.Join(m.ws, "README.md")
	mustWrite(t, a, "a\n")
	mustWrite(t, b, "b\n")
	m.ex.rebuild(m)

	top := m.bodyTop(viewFiles) // src, a.txt, b.txt, README.md
	modClick := func(y int, mod tea.KeyMod) {
		m.Update(tea.MouseClickMsg{X: 5, Y: y, Button: tea.MouseLeft, Mod: mod})
		m.Update(tea.MouseReleaseMsg{X: 5, Y: y, Button: tea.MouseLeft, Mod: mod})
	}
	want := func(what string, paths ...string) {
		t.Helper()

		if got := m.ex.picks(); !slices.Equal(got, paths) {
			t.Fatalf("%s: picks %q, want %q", what, got, paths)
		}
	}

	modClick(top+1, 0)
	modClick(top+3, tea.ModCtrl)
	want("ctrl+click adds", a, readme)

	modClick(top+1, tea.ModCtrl)
	want("ctrl+click drops", readme)

	press(m, "esc")
	want("esc leaves the cursor's row", a)

	modClick(top+1, 0)
	modClick(top+3, tea.ModShift)
	want("shift+click marks the run", a, b, readme)

	press(m, "up")
	want("a plain move clears", b)

	press(m, "shift+up")
	click(m, 5, top+8, tea.MouseRight)
	want("a right click below the tree acts on the root")
	press(m, "esc", "down", "down", "down")

	press(m, "shift+up")
	want("shift+up marks the run", a, b)

	pressFire(m, "ctrl+c")
	m.ex.reveal(m, filepath.Join(m.ws, "src"))
	_, cmd := m.Update(keyMsg("ctrl+v"))
	fireAll(m, cmd)

	if mustRead(t, filepath.Join(m.ws, "src", "a.txt")) != "a\n" || mustRead(t, filepath.Join(m.ws, "src", "b.txt")) != "b\n" {
		t.Fatal("paste copies every copied row")
	}

	m.ex.reveal(m, a)
	press(m, "shift+down", "D")

	if m.modal == nil || !strings.Contains(m.modal.title, "2 items") {
		t.Fatal("delete asks for both")
	}

	i := slices.Index(labels(m), "Delete permanently")
	fire(m, m.modal.disp[i].run(m))

	for _, p := range []string{a, b} {
		if _, err := os.Lstat(p); err == nil {
			t.Fatalf("%s is deleted", p)
		}
	}

	mustRead(t, readme)
}

// TestOpenFilesFollowMoves keeps a file open where Files renamed it to, in every
// group, or pasted its folder: a save goes there and makes no new one behind.
func TestOpenFilesFollowMoves(t *testing.T) {
	m, path := editorModel(t, "docs/a.txt", "aaa\n")
	at := func(names ...string) string { return filepath.Join(append([]string{m.ws}, names...)...) }

	press(m, "X")
	fire(m, m.splitEditor(sideRight))

	rename := func(from, to string) {
		t.Helper()
		m.ex.rebuild(m)
		m.ex.reveal(m, from)
		fire(m, m.ex.action("R")(m))
		m.modal.input.SetValue(to)
		fireAll(m, m.key(keyMsg("enter")))
	}

	rename(path, "z.txt")
	fire(m, m.pv.save(m, false))

	if _, err := os.Stat(path); err == nil || mustRead(t, at("docs", "z.txt")) != "Xaaa\n" {
		t.Fatalf("saved to %s, the old name is back: %v", m.pv.path, err == nil)
	}

	m.eachGroup(func() {
		if m.pv.path != at("docs", "z.txt") || m.editors[m.edIdx].path != m.pv.path {
			t.Fatalf("a group shows %s, its tab %s", m.pv.path, m.editors[m.edIdx].path)
		}
	})

	rename(at("docs"), "texts")

	if m.pv.path != at("texts", "z.txt") {
		t.Fatalf("after its folder's rename: %s", m.pv.path)
	}

	m.ex.clip, m.ex.cut = []string{at("texts")}, true
	mustWrite(t, at("new", "x"), "")
	fireAll(m, pasteFile(at("texts"), at("new"), true))

	if m.pv.path != at("new", "texts", "z.txt") || len(m.ex.clip) != 0 {
		t.Fatalf("after its folder was moved: %s, still cut %q", m.pv.path, m.ex.clip)
	}
}

// TestFilesSticky holds the folder over Files' first line once the tree is
// scrolled into it: the nearest one of the row below, gone when that row is in
// none or the folder is in view. A click on it folds it and shows it, and a
// selection under it scrolls out.
func TestFilesSticky(t *testing.T) {
	m := testModelSized(t, 100, 20)
	for i := range 15 {
		mustWrite(t, filepath.Join(m.ws, "a", "in", fmt.Sprintf("f%02d.txt", i)), "x\n")
	}

	for i := range 15 {
		mustWrite(t, filepath.Join(m.ws, "a", fmt.Sprintf("g%02d.txt", i)), "x\n")
		mustWrite(t, filepath.Join(m.ws, fmt.Sprintf("z%02d.txt", i)), "x\n")
	}

	m.ex.setRoot(m, m.ws)
	press(m, "ctrl+shift+e")

	m.ex.expanded[filepath.Join(m.ws, "a")], m.ex.expanded[filepath.Join(m.ws, "a", "in")] = true, true
	m.ex.rebuild(m)

	h := m.bodyH(viewFiles)
	at := func(name string) int {
		return slices.IndexFunc(m.ex.nodes, func(n exNode) bool { return n.name == name })
	}
	first := func(top int) string {
		m.ex.l.top = top
		checkWidths(t, m)

		return strings.Trim(ansi.Strip(m.ex.lines(m, 40, h)[0]), " ▐")
	}

	a, in, last := at("a"), at("in"), at("f14.txt")
	for _, c := range []struct {
		top  int
		want string
	}{
		{a, "a"},                   // its own row
		{in, "in"},                 // its own row, not a's
		{in + 1, "in"},             // over f00
		{last - 1, "in"},           // f14 below it
		{last, "a"},                // g00 below it is a's
		{at("g14.txt"), "g14.txt"}, // the row below is in no folder
	} {
		if got := first(c.top); !strings.HasSuffix(got, c.want) || strings.Contains(got, ".txt") != strings.Contains(c.want, ".txt") {
			t.Errorf("top %d: %q, want %q", c.top, got, c.want)
		}
	}

	m.focus = onSide
	m.ex.l.top, m.ex.l.sel = in+5, in+6
	press(m, "up")

	if m.ex.l.sel != in+5 || m.ex.l.top != in+4 {
		t.Fatalf("a selection under the folder scrolls out: sel %d, top %d", m.ex.l.sel, m.ex.l.top)
	}

	click(m, m.sideRect().x+8, m.bodyTop(viewFiles), tea.MouseLeft)

	if n := m.ex.selected(); m.ex.expanded[filepath.Join(m.ws, "a", "in")] || n == nil || n.name != "in" || m.ex.l.sel < m.ex.l.top {
		t.Fatalf("a click folds the folder and shows it: %+v, top %d", n, m.ex.l.top)
	}
}

// TestNewFileTakesTheKeyboard: a file made in Files is typed into next, not
// commanded by the letters.
func TestNewFileTakesTheKeyboard(t *testing.T) {
	m := testModel(t)
	m.side, m.focus = viewFiles, onSide
	press(m, "n", "a")
	pressFire(m, "enter")
	press(m, "d")

	if m.modal != nil || m.pv.text() != "d\n" {
		t.Fatalf("modal %v, text %q", m.modal != nil, m.pv.text())
	}
}

// A name cut for room keeps a cell between itself and its git letter.
func TestFileNameClearOfLetter(t *testing.T) {
	m := testModel(t)
	name := strings.Repeat("n", 60)
	mustWrite(t, filepath.Join(m.ws, name), "")

	m.ex.deco = map[string]byte{filepath.Join(m.ws, name): 'U'}
	m.ex.rebuild(m)
	m.showView(viewFiles)

	if v := ansi.Strip(m.View().Content); !strings.Contains(v, "n… U ") {
		t.Errorf("no gap before the letter:\n%s", v)
	}
}
