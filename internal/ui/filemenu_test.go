package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
)

// clickButton clicks the button labelled label over the group in Model.
func clickButton(t *testing.T, m *Model, label string) {
	t.Helper()

	i := slices.IndexFunc(m.barButtons(), func(b barButton) bool { return strings.TrimSpace(b.label) == label })
	if i < 0 {
		t.Fatalf("no button %q", label)
	}

	x, y := m.stripX()+m.barButtons()[i].x+1, m.stripY()

	if r := []rune(topEdge(m))[x-m.boxOf(m.cur).x]; !strings.HasPrefix(label, string(r)) {
		t.Fatalf("%q is drawn where a click finds %q", r, label)
	}

	click(m, x, y, tea.MouseLeft)
}

// chooseItem runs the item labelled label of the open menu.
func chooseItem(t *testing.T, m *Model, label string) {
	t.Helper()

	i := slices.Index(labels(m), label)
	if i < 0 {
		t.Fatalf("no item %q in %q", label, labels(m))
	}

	fire(m, m.modal.choose(m, i))
}

// TestFileMenu: ⋮ over a file opens what can be done with it, in groups, what
// has nothing to do left out; a group with a session in front has no ⋮.
func TestFileMenu(t *testing.T) {
	m := groupsModel(t)
	clickButton(t, m, "⋮")

	want := []string{
		"Close", "Close Others", "Close All", "",
		"Copy Path", "Copy Relative Path", "Reveal in Files", "",
		"Split Right", "Split Down", "",
		"Go to Symbol…", "Go to Line…", "Find", "Replace", "",
		"Format Document",
	}
	if got := labels(m); !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}

	checkWidths(t, m)
	chooseItem(t, m, "Close Others")

	m.st.Settings.Files = false

	clickButton(t, m, "⋮")

	want = []string{"Close", "Reopen Closed File", "", "Copy Path", "Copy Relative Path", "", "Go to Symbol…", "Go to Line…", "Find", "Replace", "", "Format Document"}
	if got := labels(m); !slices.Equal(got, want) {
		t.Fatalf("one tab, Files switched off: %q, want %q", got, want)
	}

	m.modal = nil
	m.switchSession("s1")

	if b := m.barButtons(); b != nil || m.fileItems() != nil || strings.Contains(topEdge(m), "⋮") {
		t.Fatalf("a session in front has no file menu: %+v", b)
	}
}

// TestFileMenuOnTab: a right click on a tab behind brings its file to the
// front, the menu acting on that one, complete before the file has loaded.
func TestFileMenuOnTab(t *testing.T) {
	m := groupsModel(t) // .env in front
	tab := m.editorTabs()[0]

	click(m, m.stripX()+tab.x+2, m.stripY(), tea.MouseRight)

	if filepath.Base(m.pv.path) != "README.md" || m.pv.ready || !slices.Contains(labels(m), "Replace") {
		t.Fatalf("shows %q, loaded %v, menu %q", m.pv.path, m.pv.ready, labels(m))
	}

	chooseItem(t, m, "Close")

	if len(m.editors) != 1 || filepath.Base(m.editors[0].path) != ".env" {
		t.Fatalf("Close closes the tab clicked: %+v", m.editors)
	}
}

// TestFileMenuOfDiff: a diff's paths are its file's, and Reveal in Files
// selects it there though a filter hid it.
func TestFileMenuOfDiff(t *testing.T) {
	m := groupsModel(t)
	path := filepath.Join("src", "deep", "x.go")
	fire(m, m.openDiff(m.ws, git.Entry{Path: path, Letter: 'M'}, false))

	if got := m.pv.filePath(); got != filepath.Join(m.ws, path) || m.relative(got) != path {
		t.Fatalf("path %q, relative %q", got, m.relative(got))
	}

	m.filters[viewFiles].on = true
	m.filters[viewFiles].input.SetValue("README")
	m.refilter(viewFiles)

	clickButton(t, m, "⋮")

	if slices.Contains(labels(m), "Replace") {
		t.Fatalf("a diff is not edited: %q", labels(m))
	}

	chooseItem(t, m, "Reveal in Files")

	if n := m.ex.selected(); n == nil || n.path != filepath.Join(m.ws, path) || m.focus != onSide {
		t.Fatalf("selected %+v, focus %d", n, m.focus)
	}
}

// TestFileMenuNarrow: ⋮ keeps its place at the end of the tabs however narrow
// the group and however many tabs, the text before it giving way.
func TestFileMenuNarrow(t *testing.T) {
	m := testModelSized(t, 160, 30)
	fire(m, m.openFile(filepath.Join(m.ws, "src", "deep", "x.go"), false))

	if edge := topEdge(m); !strings.HasSuffix(strings.TrimRight(edge, "│ "), "src/deep  ⋮") {
		t.Fatalf("the folder stands before ⋮: %q", edge)
	}

	for w := 160; w >= 24; w-- {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		checkWidths(t, m)

		b := m.boxOf(m.cur)
		if edge := []rune(topEdge(m)); edge[b.w-3] != '⋮' {
			t.Fatalf("%d columns: no ⋮ at the end of %q", w, string(edge))
		}
	}

	if edge := topEdge(m); strings.Contains(edge, "deep") || !strings.Contains(edge, "x.go") {
		t.Fatalf("the folder gives way, not the tab: %q", edge)
	}
}

// TestFileMenuHover: ⋮ lights under the pointer in a group without the
// keyboard too, and moves nothing.
func TestFileMenuHover(t *testing.T) {
	m := groupsModel(t)
	press(m, `ctrl+\`)

	left := m.grid.leaves()[0]
	b := m.boxOf(left)
	row := func() string { return strings.Split(m.View().Content, "\n")[b.y+tabsAt] }
	before := row()

	m.Update(tea.MouseMotionMsg{X: b.x + b.w - 3, Y: b.y + tabsAt})

	after := row()
	if after == before || ansi.Strip(after) != ansi.Strip(before) || !strings.Contains(after, bgParams(pal.keycapBg)) {
		t.Fatalf("hovered:\n%q\nbefore:\n%q", after, before)
	}

	click(m, b.x+b.w-3, b.y+tabsAt, tea.MouseLeft)

	if m.cur != left || m.modal == nil {
		t.Fatal("a click focuses its group and opens the menu")
	}
}

// TestSessionTabMenuStays: a right click on a session's tab opens the session's.
func TestSessionTabMenuStays(t *testing.T) {
	m := groupsModel(t)
	m.Update(sessionsMsg{{SessionSpec: proto.SessionSpec{ID: "s1", Workspace: m.ws, Agent: "shell"}, Status: "idle"}})
	m.switchSession("s1")

	tabs := m.editorTabs()
	tab := tabs[slices.IndexFunc(tabs, func(x frameTab) bool { return x.id == "s1" })]
	click(m, m.stripX()+tab.x+2, m.stripY(), tea.MouseRight)

	if m.modal == nil || slices.Contains(labels(m), "Copy Path") {
		t.Fatal("the session's menu, not a file's")
	}
}

// TestReopenClosedFile: ⌃⇧t brings the files closed back, the last first and
// its cursor where it was, however they closed; one open again or deleted since
// is skipped, and discarded edits stay discarded.
func TestReopenClosedFile(t *testing.T) {
	m := testModelSized(t, 160, 40)
	m.focus = onMain

	for _, f := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		mustWrite(t, filepath.Join(m.ws, f), "one\ntwo\nthree\n")
		fire(m, m.openFile(filepath.Join(m.ws, f), false))
	}

	reopen := func(want string) {
		t.Helper()

		_, cmd := m.Update(keyMsg("ctrl+shift+t"))
		fire(m, cmd)

		if got := filepath.Base(m.pv.path); got != want {
			t.Fatalf("reopened %q, want %q", got, want)
		}
	}

	if slices.Contains(itemLabels(m.fileItems()), "Reopen Closed File") {
		t.Fatal("nothing closed yet")
	}

	press(m, "down", "right", "x", "ctrl+w")
	chooseItem(t, m, "Close anyway")
	fire(m, m.pv.load(m))
	reopen("d.txt")

	if m.pv.cur != (pos{1, 2}) || m.pv.dirty() || string(m.pv.plain[1]) != "two" {
		t.Fatalf("at %+v, unsaved %v, line %q", m.pv.cur, m.pv.dirty(), string(m.pv.plain[1]))
	}

	runCommand(t, m, "view.closeOtherEditors") // a, b, c
	runCommand(t, m, "view.closeEditor")       // d

	fire(m, m.openFile(filepath.Join(m.ws, "d.txt"), false))

	if err := os.Remove(filepath.Join(m.ws, "c.txt")); err != nil {
		t.Fatal(err)
	}

	if !slices.Contains(itemLabels(m.fileItems()), "Reopen Closed File") {
		t.Fatal("the menu offers it")
	}

	reopen("b.txt")
	reopen("a.txt")

	if m.lastClosed() >= 0 {
		t.Fatalf("nothing left to reopen: %+v", m.closed[m.ws][m.lastClosed()].path)
	}

	if _, ok := m.bindingFor(ctxTerminal, "ctrl+shift+t"); ok {
		t.Fatal("a terminal keeps the key")
	}

	press(m, "esc") // closes it as well

	if i := m.lastClosed(); i < 0 || filepath.Base(m.closed[m.ws][i].path) != "a.txt" {
		t.Fatal("esc closes a file too")
	}
}

// TestReopenLimit: the oldest of more than maxClosed is forgotten.
func TestReopenLimit(t *testing.T) {
	m := testModel(t)
	for i := range maxClosed + 5 {
		m.noteClosed(preview{kind: pvFile, path: filepath.Join(m.ws, strconv.Itoa(i))})
	}

	if got := m.closed[m.ws]; len(got) != maxClosed || filepath.Base(got[0].path) != "5" {
		t.Fatalf("%d kept from %q on", len(got), got[0].path)
	}
}

// TestPreviewButton: a Markdown file's Preview renders it and lights, a second
// click is back to the source; no other file has it, nor a narrow group.
func TestPreviewButton(t *testing.T) {
	m := groupsModel(t) // .env in front
	if strings.Contains(topEdge(m), "Preview") {
		t.Fatalf("not Markdown: %q", topEdge(m))
	}

	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))

	lit := func() bool { return strings.Contains(m.paneLines(m.cur)[tabsAt], bgParams(pal.accent)) }
	if lit() {
		t.Fatal("lit over the source")
	}

	clickButton(t, m, "Preview") // the pointer still on it

	if m.pv.md != 1 || !lit() {
		t.Fatalf("rendered: md %d, lit %v", m.pv.md, lit())
	}

	checkWidths(t, m)
	clickButton(t, m, "Preview")

	if m.pv.md != 0 {
		t.Fatalf("back to the source: md %d", m.pv.md)
	}

	m.hidden[0] = true
	m.Update(tea.WindowSizeMsg{Width: minPreviewBtn - 1, Height: 30})

	if edge := topEdge(m); strings.Contains(edge, "Preview") || !strings.Contains(edge, "README.md") {
		t.Fatalf("the tab before the button: %q", edge)
	}
}

// TestUnfoldButtons: a panel folded away leaves its button at its end of the
// tabs, over a file and a session alike, in the group at that corner alone, and
// a click brings the panel back.
func TestUnfoldButtons(t *testing.T) {
	m := groupsModel(t)
	m.Update(tea.WindowSizeMsg{Width: 130, Height: 40})
	m.moveTool("git", 1, "")

	is := func(what string, want ...string) { // the buttons of each group
		t.Helper()
		checkWidths(t, m)

		var got []string

		for _, p := range m.grid.leaves() {
			edge := ansi.Strip(m.paneLines(p)[tabsAt])
			got = append(got, strings.Map(func(r rune) rune { return ifElse(strings.ContainsRune("◧◨", r), r, -1) }, edge))
		}

		if !slices.Equal(got, want) {
			t.Fatalf("%s: buttons %q, want %q", what, got, want)
		}
	}

	is("both panels on screen", "")
	press(m, "ctrl+b")
	is("both hidden", "◧◨")

	before, _, _ := strings.Cut(topEdge(m), "README.md")
	click(m, strWidth(before), m.stripY(), tea.MouseLeft)

	if filepath.Base(m.pv.path) != "README.md" {
		t.Fatalf("a click on the tab after the button shows %q", m.pv.path)
	}

	m.switchSession("s1")
	is("a session in front", "◧◨")
	clickButton(t, m, "◧")
	is("the left one back", "◨")
	clickButton(t, m, "◨")
	is("both back", "")

	press(m, "ctrl+b")
	fire(m, m.splitEditor(sideRight))
	fire(m, m.openFile(filepath.Join(m.ws, "src", "deep", "x.go"), false))
	fire(m, m.splitEditor(sideDown))
	is("three groups, two at the top corners", "◧", "◨", "")
	click(m, m.w-1-firstTab-1, tabsAt, tea.MouseLeft) // the group under it has the keyboard

	if m.hidden != [2]bool{true, false} {
		t.Fatalf("a click on the other group's button: hidden %v", m.hidden)
	}
}
