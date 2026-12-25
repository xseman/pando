package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/proto"
)

func TestEditorTabsAndHistory(t *testing.T) {
	m := testModelSized(t, 100, 24)
	m.focus = onMain
	many := filepath.Join(m.ws, "many.go")
	mustWrite(t, many, strings.Repeat("line\n", 10))
	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))

	if edge := topEdge(m); !strings.Contains(edge, " README.md ") || m.mainY() != frameTop {
		t.Fatalf("a single editor still has its tab: %q", edge)
	}

	fire(m, m.openFile(many, false))

	if len(m.editors) != 2 || m.edIdx != 1 {
		t.Fatalf("editors=%d active=%d", len(m.editors), m.edIdx)
	}

	checkWidths(t, m)

	if edge := topEdge(m); !strings.Contains(edge, " README.md   │ many.go ✕ │") {
		t.Fatalf("tabs %q", edge)
	}

	// Each editor keeps its own cursor.
	press(m, "down", "down", "down")
	send(m, keyMsg("ctrl+tab"))

	if !strings.HasSuffix(m.pv.path, "README.md") || m.pv.cur.line != 0 {
		t.Fatalf("ctrl+tab: %s at %+v", m.pv.path, m.pv.cur)
	}

	send(m, keyMsg("ctrl+tab"))

	if !strings.HasSuffix(m.pv.path, "many.go") || m.pv.cur.line != 3 {
		t.Fatalf("back to many.go at %+v", m.pv.cur)
	}

	// History walks the visited editors, clicking a tab switches.
	send(m, keyMsg("alt+,"))

	if !strings.HasSuffix(m.pv.path, "README.md") {
		t.Fatalf("alt+, went to %s", m.pv.path)
	}

	send(m, keyMsg("alt+."))

	if !strings.HasSuffix(m.pv.path, "many.go") {
		t.Fatalf("alt+. went to %s", m.pv.path)
	}

	click(m, m.stripX()+m.editorTabs()[0].x+1, m.stripY(), tea.MouseLeft)

	if m.edIdx != 0 {
		t.Fatalf("clicking a tab activates it: %d", m.edIdx)
	}

	checkWidths(t, m)

	// ctrl+w closes the active editor, then the preview.
	m.focus = onMain
	send(m, keyMsg("ctrl+w"))

	if len(m.editors) != 1 || !strings.HasSuffix(m.pv.path, "many.go") {
		t.Fatalf("after close: %d editors, %s", len(m.editors), m.pv.path)
	}

	send(m, keyMsg("ctrl+w"))

	if m.preview || len(m.editors) != 0 {
		t.Fatalf("last close ends the preview: %v %d", m.preview, len(m.editors))
	}
}

func TestGoToLine(t *testing.T) {
	m, _ := editorModel(t, "a.go", "one\n\ttwo\nthree\nfour\nfive\n")
	m.pv.setCursor(m, pos{4, 2})
	press(m, "ctrl+g")

	if m.modal == nil || m.modal.title != "Go to Line" || m.modal.input.Value() != ":" {
		t.Fatalf("ctrl+g opens the : picker: %+v", m.modal)
	}

	if rows := labels(m); len(rows) != 1 || !strings.Contains(rows[0], "Current line 5, character 3") || !strings.Contains(rows[0], "1 to 5") {
		t.Fatalf("empty query rows %q", rows)
	}

	if v, _, _ := m.modal.view(m); !strings.Contains(ansi.Strip(v), "Current line 5") {
		t.Fatalf("the hint row is not drawn:\n%s", ansi.Strip(v))
	}
	// The editor follows the number as it is typed; esc puts it back.
	press(m, "3")

	if m.pv.cur.line != 2 || m.modal == nil || m.pv.rangeHi != 3 {
		t.Fatalf("typing 3 shows line 3: %+v, highlighted %d", m.pv.cur, m.pv.rangeHi)
	}

	if !strings.Contains(m.View().Content, bgParams(pal.rangeHiBg)) {
		t.Fatal("the line Go to Line shows is not highlighted")
	}

	press(m, "backspace")

	if m.pv.cur != (pos{4, 2}) {
		t.Fatalf("erasing the number goes back: %+v", m.pv.cur)
	}

	press(m, "2", "esc")

	if m.modal != nil || m.pv.cur != (pos{4, 2}) || m.pv.rangeHi != 0 {
		t.Fatalf("esc restores: %+v", m.pv.cur)
	}
	// A character counts a tab as one, "," works like ":", past the end clamps.
	m.focus = 0 // a sidebar column: ctrl+g works from there too
	press(m, "ctrl+g", "2", ",", "2")

	if rows := labels(m); len(rows) != 1 || rows[0] != "Go to line 2, character 2" {
		t.Fatalf("rows %q", rows)
	}

	press(m, "enter")

	if m.modal != nil || m.pv.cur != (pos{1, 4}) || m.pv.anchor != nil || m.focus != onMain || m.pv.rangeHi != 0 {
		t.Fatalf("go to 2,2: %+v focus %v", m.pv.cur, m.focus)
	}

	press(m, "ctrl+g", "9", "9", "enter")

	if m.pv.cur.line != 4 {
		t.Fatalf("past the end: %+v", m.pv.cur)
	}
	// ":" in quick open is the same picker; "@" goes on to symbols, anything
	// else back to files.
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"a.go"}}, qoAll)
	press(m, ":")

	if m.modal == nil || m.modal.title != "Go to Line" || m.modal.input.Value() != ":" {
		t.Fatalf(": in quick open: %+v", m.modal)
	}

	press(m, "4", "enter")

	if m.pv.cur.line != 3 {
		t.Fatalf(":4 from quick open: %+v", m.pv.cur)
	}
	// A [keys] binding for ctrl+g still wins with a file open.
	m.st.Settings.Keys = map[string]string{"ctrl+g": "view.showSearch"}
	press(m, "ctrl+g")

	if m.modal != nil {
		t.Fatalf("[keys] ctrl+g was ignored: %s", m.modal.title)
	}

	m = previewModel(t, "file", "one", "two", "three", "four", "five")
	// Quick open takes a position after the name.
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"src/deep/x.go", "README.md"}}, qoFiles)
	press(m, "x", ".", "g", "o", ":", "1", ":", "3")

	if len(m.modal.disp) != 1 {
		t.Fatalf("a position does not narrow the match: %d rows", len(m.modal.disp))
	}

	send(m, keyMsg("enter"))

	if !strings.HasSuffix(m.pv.path, "x.go") || m.pv.cur != (pos{0, 2}) {
		t.Fatalf("opened %s at %+v", m.pv.path, m.pv.cur)
	}
}

// A pasted number goes to its line as a typed one does.
func TestGoToLinePaste(t *testing.T) {
	m, _ := editorModel(t, "a.go", "one\ntwo\nthree\nfour\nfive\n")
	press(m, "ctrl+g")
	m.Update(tea.PasteMsg{Content: "3"})

	if rows := labels(m); m.pv.cur.line != 2 || len(rows) != 1 || rows[0] != "Go to line 3" {
		t.Fatalf("pasted 3: %+v, rows %q", m.pv.cur, rows)
	}
}

func TestQuickOpenListsRecentFirst(t *testing.T) {
	m := previewModel(t, "file", "one")
	m.files = []string{filepath.Join(m.ws, "c.go"), filepath.Join(m.ws, "gone.go"), filepath.Join(m.ws, "b.go")}

	m.quickOpen(indexMsg{ws: m.ws, files: []string{"a.go", "b.go", "c.go", "d.go"}}, qoFiles)

	var got []string

	for _, it := range m.modal.disp {
		got = append(got, it.label)
	}

	want := []string{"Recently opened", "c.go", "b.go", "", "Files", "a.go", "d.go"}
	if !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}

	press(m, "g")

	if m.modal.disp[0].sep {
		t.Fatalf("a query keeps the headings: %+v", m.modal.disp)
	}
}

func TestEditorMiddleClickAndSuperArrows(t *testing.T) {
	m := testModelSized(t, 100, 24)

	m.focus = onMain
	for _, f := range []string{"README.md", ".env"} {
		fire(m, m.openFile(filepath.Join(m.ws, f), false))
	}

	send(m, tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModSuper})

	if !strings.HasSuffix(m.pv.path, "README.md") {
		t.Fatalf("super+left goes back: %s", m.pv.path)
	}

	send(m, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModSuper})

	if !strings.HasSuffix(m.pv.path, ".env") {
		t.Fatalf("super+right goes forward: %s", m.pv.path)
	}

	tabs := m.editorTabs()
	click(m, m.stripX()+tabs[0].x+1, m.stripY(), tea.MouseMiddle)

	if len(m.editors) != 1 || !strings.HasSuffix(m.editors[0].path, ".env") {
		t.Fatalf("middle click closes a tab: %d left", len(m.editors))
	}
}

// TestTabChips draws the tab in front bold in a box open to its file, in the
// accent while its group has the keyboard, and the others dim. Activating a tab moves none, and
// a strip too narrow keeps the tab in front.
func TestTabChips(t *testing.T) {
	m := testModelSized(t, 100, 24)
	m.focus = onMain

	for _, f := range []string{"README.md", ".env"} {
		fire(m, m.openFile(filepath.Join(m.ws, f), false))
	}

	edge := func() string { return m.paneLines(m.cur)[tabsAt] }
	front := func() string { return "\x1b[" + fgParams(pal.focusBorder) + "m╭" }
	b := panelBar{lit: true, boxed: true}
	tabs := m.editorTabs()

	if got := b.segs(&tabs[1], false, false)[1].st; got.attrs&attrBold == 0 {
		t.Fatal("the tab in front is not bold")
	}

	if got := b.segs(&tabs[0], false, false)[1].st; got.attrs&attrBold != 0 || got.fg != dim.fg {
		t.Fatalf("a tab behind is not dim: %+v", got)
	}

	lines := m.paneLines(m.cur)
	box := func(row int) string {
		return ansi.Strip(ansi.Cut(lines[row], firstTab+tabs[1].x-1, firstTab+tabs[1].x+tabs[1].w+1))
	}

	if top, under := "╭"+strings.Repeat("─", tabs[1].w)+"╮", "╯"+blank(tabs[1].w)+"╰"; !strings.Contains(lines[0], front()) || box(0) != top || box(2) != under {
		t.Fatalf("the box of the tab in front = %q %q", box(0), box(2))
	}

	if len(tabs) != 2 || tabs[1].x != tabs[0].x+tabs[0].w+tabGap {
		t.Fatalf("tabs sit a cell of the line apart: %+v", tabs)
	}

	click(m, m.stripX()+tabs[0].x+tabs[0].w, m.stripY(), tea.MouseLeft)

	if m.edIdx != 1 {
		t.Fatalf("a click on the gap switched to %d", m.edIdx)
	}

	click(m, m.stripX()+tabs[0].x+1, m.stripY(), tea.MouseLeft)

	if m.edIdx != 0 {
		t.Fatalf("a click on the first tab shows it: %d", m.edIdx)
	}

	pointAt(m, m.stripX()+tabs[1].x+1, m.stripY())
	edge()

	if m.tip != tabTip(m.editors[1].path) {
		t.Fatalf("the tip of a hovered tab is not its path: %q", m.tip)
	}

	pointAt(m, m.stripX()+tabs[1].x+1, 5)

	m.focus = onSide // the group without the keyboard: a grey box, still bold

	if s, line := edge(), m.paneLines(m.cur)[0]; strings.Contains(line, front()) || !strings.Contains(s, "\x1b[1mREADME.md") {
		t.Fatalf("an unfocused group's tab in front: %q over %q", s, line)
	}

	m.focus = onMain

	// Activating a tab moves nothing: every tab keeps room for its ✕.
	geometry := func() string {
		var xs, ws []int
		for _, t := range m.editorTabs() {
			xs, ws = append(xs, t.x), append(ws, t.w)
		}

		return fmt.Sprint(xs, ws)
	}

	before := geometry()

	click(m, m.stripX()+tabs[1].x+1, m.stripY(), tea.MouseLeft)

	if m.edIdx != 1 || geometry() != before {
		t.Fatalf("editor tabs moved when the second became active: %s, then %s", before, geometry())
	}

	// A strip too narrow for them all keeps the active tab: the ones before
	// it give way, and a name too long on its own is cut.
	long := []proto.Session{
		{SessionSpec: proto.SessionSpec{ID: "a", Agent: "shell", Name: "Store Count method"}},
		{SessionSpec: proto.SessionSpec{ID: "b", Agent: "shell", Name: "bash"}},
		{SessionSpec: proto.SessionSpec{ID: "c", Agent: "shell", Name: "an agent with a very long task name"}},
	}
	sessTabs := func(active string) []frameTab {
		out := make([]frameTab, len(long))
		for i, s := range long {
			out[i] = m.sessTab(s, s.ID == active, 25)
		}

		return layTabsOut(out, 25)
	}

	for _, active := range []string{"a", "b", "c"} {
		tabs := sessTabs(active)

		shown := slices.ContainsFunc(tabs, func(t frameTab) bool { return t.active && t.id == active })
		if last := tabs[len(tabs)-1]; !shown || last.x+last.w > 25 {
			t.Fatalf("active %s in 25 columns: %+v", active, tabs)
		}
	}

	if got := sessTabs("c"); !strings.Contains(got[0].name, "…") {
		t.Fatalf("the long name is cut: %q", got[0].name)
	}

	// A shell's tab has no status glyph: a server's logs are not an agent at
	// work. An agent started in a terminal shows its own.
	m.st.Agents["claude"] = []string{"claude", "--verbose"}
	busy := []proto.Session{
		{SessionSpec: proto.SessionSpec{ID: "a", Agent: "claude"}, Status: "running"},
		{SessionSpec: proto.SessionSpec{ID: "b", Agent: termAgent}, Status: "running", Program: "node"},
		{SessionSpec: proto.SessionSpec{ID: "c", Agent: termAgent}, Status: "running"},
		{SessionSpec: proto.SessionSpec{ID: "d", Agent: termAgent}, Status: "running", Program: "claude"},
		{SessionSpec: proto.SessionSpec{ID: "e", Agent: termAgent}, Status: "idle", Program: "claude"},
	}

	var icons []string
	for _, s := range busy {
		icons = append(icons, m.sessTab(s, false, 100).icon)
	}

	if !slices.Equal(icons, []string{"⠴", "", "", "⠴", "○"}) {
		t.Fatalf("agents' tabs show their state, shells' none: %q", icons)
	}
}

func TestEditorsPersist(t *testing.T) {
	m := testModelSized(t, 100, 24)
	m.focus = onMain
	readme, many := filepath.Join(m.ws, "README.md"), filepath.Join(m.ws, "many.go")
	mustWrite(t, many, strings.Repeat("line\n", 10))
	fire(m, m.openFile(readme, false))
	fire(m, m.openFile(many, false))
	press(m, "down", "down", "down")

	if m.saveEditors() == nil {
		t.Fatal("changed editors save")
	}

	e := m.st.Editors[m.ws]
	if len(e.Open) != 2 || e.Active != 1 || e.Open[0].Path != readme || e.Open[1].Path != many || e.Open[1].Line != 3 {
		t.Fatalf("saved editors %+v", e)
	}

	if m.saveEditors() != nil {
		t.Fatal("unchanged editors do not save again")
	}

	send(m, keyMsg("ctrl+w"))

	if cmd := m.saveEditors(); cmd == nil || len(m.st.Editors[m.ws].Open) != 1 {
		t.Fatalf("closing a tab saves: %+v", m.st.Editors[m.ws])
	}

	// A new TUI on the workspace reopens them where they were, skipping a
	// file that is gone; with no session the active one shows at once.
	st := m.st
	st.Editors[m.ws] = proto.Editors{Open: []proto.Editor{
		{Path: readme}, {Path: filepath.Join(m.ws, "gone.go"), Line: 9}, {Path: many, Line: 3, Col: 1, Top: 1},
	}, Active: 2}
	m2 := New(st, m.wss, nil, m.ws, nil)
	m2.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

	if len(m2.editors) != 2 || m2.edIdx != 1 || !m2.preview || m2.pv.path != many || m2.pv.cur.line != 3 {
		t.Fatalf("restored %d editors, active %d, preview %v, %s at %+v", len(m2.editors), m2.edIdx, m2.preview, m2.pv.path, m2.pv.cur)
	}

	fire(m2, m2.pv.load(m2))

	if !m2.pv.ready || m2.pv.cur != (pos{3, 1}) || m2.pv.top != 1 {
		t.Fatalf("loaded: ready=%v cur=%+v top=%d", m2.pv.ready, m2.pv.cur, m2.pv.top)
	}

	checkWidths(t, m2)

	if edge := topEdge(m2); !strings.Contains(edge, " README.md   │ many.go ✕ │") {
		t.Fatalf("tabs %q", edge)
	}

	if m2.saveEditors() == nil || len(m2.st.Editors[m.ws].Open) != 2 {
		t.Fatal("the pruned strip is saved back")
	}

	// With a session in the worktree the session shows; the tabs wait in the strip.
	ss := []proto.Session{{SessionSpec: proto.SessionSpec{ID: "s1", Workspace: m.ws, Agent: "codex"}, Status: "idle"}}
	m3 := New(st, m.wss, ss, m.ws, nil)
	m3.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

	if len(m3.editors) != 2 || m3.preview || !m3.showsSession() {
		t.Fatalf("with a session: %d editors, preview %v", len(m3.editors), m3.preview)
	}

	send(m3, keyMsg("ctrl+tab"))

	if !m3.preview || m3.pv.path != readme {
		t.Fatalf("ctrl+tab brings a restored tab up: %v %s", m3.preview, m3.pv.path)
	}
}

// TestTransientEditor is VS Code's preview editor: a file opened transient
// takes the transient tab over, and an edit or a double click on its tab
// keeps it.
func TestTransientEditor(t *testing.T) {
	m := testModelSized(t, 120, 24)
	m.focus = onMain

	for _, f := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		mustWrite(t, filepath.Join(m.ws, f), f+"\n")
	}

	names := func() string {
		var out []string

		for _, e := range m.editors {
			n := filepath.Base(e.path)
			if e.transient {
				n += "*"
			}

			out = append(out, n)
		}

		return strings.Join(out, " ")
	}

	fire(m, m.openFile(filepath.Join(m.ws, "a.txt"), true))
	fire(m, m.openFile(filepath.Join(m.ws, "b.txt"), true))
	fire(m, m.openFile(filepath.Join(m.ws, "c.txt"), false))

	if got := names(); got != "b.txt* c.txt" {
		t.Fatalf("b takes a's tab, c opens pinned: %s", got)
	}

	fire(m, m.openFile(filepath.Join(m.ws, "c.txt"), true))
	fire(m, m.openFile(filepath.Join(m.ws, "a.txt"), true))

	if got := names(); got != "a.txt* c.txt" || m.edIdx != 0 {
		t.Fatalf("a pinned tab stays pinned, a takes b's tab: %s, active %d", got, m.edIdx)
	}

	press(m, "x")
	fire(m, m.openFile(filepath.Join(m.ws, "b.txt"), true))

	if got := names(); got != "a.txt c.txt b.txt*" {
		t.Fatalf("an edit keeps a: %s", got)
	}

	tabs := m.editorTabs()
	x := m.mainX() + tabs[2].x + 1
	click(m, x, 0, tea.MouseLeft)
	click(m, x, 0, tea.MouseLeft)
	fire(m, m.openFile(filepath.Join(m.ws, "d.txt"), true))

	if got := names(); got != "a.txt c.txt b.txt d.txt*" {
		t.Fatalf("a double click keeps b: %s", got)
	}

	readme := m.bodyTop(viewFiles) + slices.IndexFunc(m.ex.nodes, func(n exNode) bool { return n.name == "README.md" })
	click(m, 5, readme, tea.MouseLeft)

	if got := names(); got != "a.txt c.txt b.txt README.md*" {
		t.Fatalf("a click in Explorer opens transient: %s", got)
	}

	click(m, 5, readme, tea.MouseLeft)

	if got := names(); got != "a.txt c.txt b.txt README.md" {
		t.Fatalf("a double click in Explorer keeps it: %s", got)
	}
}

// TestGoBackDropsDiscardedEdits reopens a file closed without its edits as it
// is on disk: forgetDraft drops the history's copy of them (historyEntry
// keeps one only while there are edits), and clean files keep none.
func TestGoBackDropsDiscardedEdits(t *testing.T) {
	m := testModelSized(t, 120, 30)
	drainInputs(m)

	a, b := filepath.Join(m.ws, "a.go"), filepath.Join(m.ws, "b.go")
	mustWrite(t, a, "package a\n")
	mustWrite(t, b, "package b\n")

	open := func(p string) {
		for _, msg := range runAll(m.openFile(p, false)) {
			m.Update(msg)
		}
	}

	open(a)

	m.focus, m.pv.cur = onMain, pos{0, 9}
	press(m, "Z", "Z")
	open(b)

	i := slices.IndexFunc(m.editors, func(e preview) bool { return e.path == a })
	m.forgetDraft(m.editors[i]) // what "Close anyway" runs
	m.dropEditor(i)

	for i := range m.nav {
		if m.nav[i].buf != nil {
			t.Fatalf("history step %d keeps the text of %s", i, m.nav[i].path)
		}
	}

	for _, msg := range runAll(m.navGo(-1)) {
		m.Update(msg)
	}

	if got := string(m.pv.buf.line(0)); got != "package a" || m.pv.dirty() {
		t.Fatalf("back on a.go: %q, dirty %v; want the file as saved", got, m.pv.dirty())
	}
}

// TestRevisionBackKeepsEdits brings unsaved edits back with Go Back after the
// tab showed a revision out of its history: the history held the only copy of them.
func TestRevisionBackKeepsEdits(t *testing.T) {
	m := testModelSized(t, 120, 30)
	drainInputs(m)

	for _, a := range [][]string{{"init", "-q", "-b", "main"}, {"config", "user.email", "t@t"}, {"config", "user.name", "t"}} {
		mustGit(t, m.ws, a...)
	}

	f := filepath.Join(m.ws, "a.go")
	mustWrite(t, f, "package a\n")
	mustGit(t, m.ws, "add", "a.go")
	mustGit(t, m.ws, "commit", "-qm", "one")

	run := func(cmd tea.Cmd) {
		for _, msg := range runAll(cmd) {
			m.Update(msg)
		}
	}

	run(m.openFile(f, false))
	m.focus, m.pv.cur = onMain, pos{0, 9}
	press(m, "Z", "Z")
	run(m.pv.pickRev(m))

	if m.modal == nil {
		t.Fatal("no file history")
	}

	run(m.modal.choose(m, len(m.modal.items)-1)) // the commit

	if m.pv.kind != pvRev {
		t.Fatalf("picked %s, want a revision", m.pv.kind)
	}

	run(m.navGo(-1))

	if got := string(m.pv.buf.line(0)); got != "package aZZ" || !m.pv.dirty() {
		t.Fatalf("back on a.go: %q, dirty %v; want the unsaved edits", got, m.pv.dirty())
	}
}

// TestCloseTabBehind: closing a tab that is not in front leaves what is, a
// file on either side of it, the session or the empty screen.
func TestCloseTabBehind(t *testing.T) {
	open := func() *Model {
		m := testModelSized(t, 140, 30)
		drainInputs(m)

		m.focus = onMain
		for _, f := range []string{"README.md", ".env", "src/deep/x.go"} {
			fire(m, m.openFile(filepath.Join(m.ws, f), false))
		}

		return m
	}
	middle := func(m *Model, i int) {
		tabs := m.editorTabs()
		at := slices.IndexFunc(tabs, func(t frameTab) bool { return t.i == i })
		click(m, m.stripX()+tabs[at].x+1, m.stripY(), tea.MouseMiddle)
	}
	front := func(m *Model) string {
		if m.edIdx < 0 || m.editors[m.edIdx].path != m.pv.path {
			return fmt.Sprintf("tab %d of %d over %q", m.edIdx, len(m.editors), m.pv.path)
		}

		return filepath.Base(m.pv.path)
	}

	m := open()
	middle(m, 0)

	if got := front(m); got != "x.go" || len(m.editors) != 2 {
		t.Fatalf("the first of three closed, the last in front: %s", got)
	}

	fire(m, m.showEditor(0))
	middle(m, 1)

	if got := front(m); got != ".env" || len(m.editors) != 1 {
		t.Fatalf("the last closed, the first in front: %s", got)
	}

	m = open()
	middle(m, 2)

	if got := front(m); got != ".env" {
		t.Fatalf("the one in front closed, its neighbour comes: %s", got)
	}

	m = open()
	m.switchSession("s1")

	for _, i := range []int{0, 1, 0} { // the second time the file loaded behind the session
		middle(m, i)

		if !m.showsSession() {
			t.Fatalf("a file's tab closed beside the session in front: %d files left, shows %q", len(m.editors), m.pv.path)
		}
	}

	m = open()
	m.showWelcome()
	middle(m, 0)

	if m.edIdx != -1 || m.pv.kind != "" || len(m.editors) != 2 {
		t.Fatalf("a tab closed under the empty screen: tab %d, shows %q", m.edIdx, m.pv.path)
	}

	checkWidths(t, m)
}
