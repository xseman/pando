package ui

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
)

func TestFuzzy(t *testing.T) {
	if got := fuzzy("xyz", "main.go"); got != -1 {
		t.Errorf("non-match scored %d, want -1", got)
	}

	if got := fuzzy("mg", "main.go"); got < 0 {
		t.Errorf("subsequence scored %d, want a match", got)
	}

	seg, spread := fuzzy("app", "internal/ui/app.go"), fuzzy("app", "a/p/p.go")
	if seg <= spread {
		t.Errorf("consecutive segment-start match scored %d, spread one %d; want higher", seg, spread)
	}

	for _, c := range [][2]string{
		{"superdental", "super.dental.md"},
		{"super.dental", "superdental.md"},
		{"super-dental", "web/super_dental.go"},
		{"super dental", "super/dental.go"},
		{"Super.Dental.", "superdental.md"},
	} {
		if fuzzy(c[0], c[1]) < 0 {
			t.Errorf("%q does not find %q: a separator matches any or none", c[0], c[1])
		}
	}

	if named, inDir := fuzzy("store.go", "internal/store/store.go"), fuzzy("store.go", "internal/store/empty.go"); named <= inDir {
		t.Errorf("store.go scored %d on store.go, %d on empty.go in store/; want the file it names first", named, inDir)
	}

	if hits := fuzzyHits("super.dental", "super_dental"); len(hits) != 11 {
		t.Errorf("super.dental lights %v in super_dental, want its 11 letters", hits)
	}

	if fuzzy(".", "readme") >= 0 || fuzzy(".", "a.b") < 0 {
		t.Error("a query of separators alone still asks for them")
	}
}

func TestList(t *testing.T) {
	l := list{sel: -1}
	l.move(1, 10, 3)

	if l.sel != 0 {
		t.Fatalf("first move selects row 0, got %d", l.sel)
	}

	l.move(5, 10, 3)

	if l.sel != 5 || l.top != 3 {
		t.Fatalf("snap: %+v", l)
	}

	l.wheel(100, 10, 3)

	if l.sel != 5 || l.top != 7 {
		t.Fatalf("wheel scrolls the view only: %+v", l)
	}

	if l.at(0, 10) != 7 || l.at(5, 10) != -1 {
		t.Fatalf("at: %d %d", l.at(0, 10), l.at(5, 10))
	}
}

// mustMkdir creates a directory tree, or fails the test where it went wrong.
func mustMkdir(tb testing.TB, dir string) {
	tb.Helper()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		tb.Fatalf("mkdir %s: %v", dir, err)
	}
}

// mustWrite writes a file and the directories above it, or fails the test.
func mustWrite(tb testing.TB, path, content string) {
	tb.Helper()
	mustMkdir(tb, filepath.Dir(path))

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		tb.Fatalf("write %s: %v", path, err)
	}
}

// mustRemove deletes a file, or fails the test; a missing file is a mistake in
// the test, not a pass.
func mustRemove(t *testing.T, path string) {
	t.Helper()

	if err := os.Remove(path); err != nil {
		t.Fatalf("remove %s: %v", path, err)
	}
}

// touch dates a file an hour into the future, so pando sees a foreign write.
func touch(t *testing.T, path string) {
	t.Helper()

	at := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

// mustGit runs a git command in root, or fails the test naming the command.
func mustGit(t *testing.T, root string, args ...string) {
	t.Helper()

	if _, err := git.Run(root, args...); err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
}

// mustInit makes root a repository whose commits are Ann's.
func mustInit(t *testing.T, root string) {
	t.Helper()
	mustGit(t, root, "init", "-q", "-b", "main")
	mustGit(t, root, "config", "user.email", "t@t")
	mustGit(t, root, "config", "user.name", "Ann")
}

// mustRead reads a file back, or fails the test; tests assert on the content.
func mustRead(t *testing.T, path string) string {
	t.Helper()

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return string(b)
}

// drainInputs consumes what the model sends to the daemon. The tests run no
// daemon, so without a reader a long key sequence would fill m.inputs and
// block Update.
func drainInputs(m *Model) {
	inputs := m.inputs // a test may put a channel of its own in its place

	go func() {
		for range inputs {
			continue // the keystrokes have nowhere to go in a test
		}
	}()
}

func testModelSized(tb testing.TB, w, h int) *Model {
	tb.Helper()
	root := tb.TempDir()
	mustWrite(tb, filepath.Join(root, "src", "deep", "x.go"), "package x\n")
	mustWrite(tb, filepath.Join(root, "README.md"), "# hi\n")
	mustWrite(tb, filepath.Join(root, ".env"), "A=1\n")
	st := proto.State{
		Settings: proto.Settings{Icons: "ascii", Files: true, Changes: true, Machines: true},
		Commands: proto.Commands{Agents: map[string][]string{"shell": {"sh"}, "claude": {"claude"}, "codex": {"codex"}}},
		Saved:    proto.Saved{Width: 30, Projects: []string{root}},
	}
	wss := []proto.Workspace{{Path: root, Project: root, Branch: "main", Main: true}}
	ss := []proto.Session{{SessionSpec: proto.SessionSpec{ID: "s1", Workspace: root, Agent: "shell"}, Status: "idle"}}
	m := New(st, wss, ss, root, nil)
	m.sess, m.side = "", viewFiles // nothing on screen but the tree: a test that wants the session opens it
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})

	return m
}

func testModel(t *testing.T) *Model {
	t.Helper()
	return testModelSized(t, 100, 20)
}

// Every rendered line must be exactly the window width, or columns shear.
func checkWidths(t *testing.T, m *Model) string {
	t.Helper()

	content := m.View().Content

	lines := strings.Split(content, "\n")
	if len(lines) != m.h+m.barH {
		t.Fatalf("view has %d lines, want %d", len(lines), m.h+m.barH)
	}

	for i, l := range lines {
		if w := ansi.StringWidth(l); w != m.w {
			t.Fatalf("line %d width %d, want %d: %q", i, w, m.w, ansi.Strip(l))
		}

		if !m.graphemes && wcSafe(l) != l {
			t.Fatalf("line %d is not safe for a terminal that measures by wcwidth: %q", i, ansi.Strip(l))
		}
	}

	return ansi.Strip(content)
}

var namedKeys = map[string]rune{
	"enter": tea.KeyEnter, "esc": tea.KeyEscape, "up": tea.KeyUp, "down": tea.KeyDown,
	"left": tea.KeyLeft, "right": tea.KeyRight, "home": tea.KeyHome, "end": tea.KeyEnd, "tab": tea.KeyTab, "space": tea.KeySpace, "backspace": tea.KeyBackspace,
	"f2": tea.KeyF2, "f3": tea.KeyF3, "f5": tea.KeyF5, "f8": tea.KeyF8, "f10": tea.KeyF10, "f12": tea.KeyF12, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "delete": tea.KeyDelete,
}

// keyMsg builds a key press from its string form, e.g. "shift+down", "ctrl+]", "x".
func keyMsg(s string) tea.KeyPressMsg {
	var mod tea.KeyMod

	for {
		if rest, ok := strings.CutPrefix(s, "ctrl+"); ok && rest != "" {
			mod, s = mod|tea.ModCtrl, rest
		} else if rest, ok := strings.CutPrefix(s, "shift+"); ok && rest != "" {
			mod, s = mod|tea.ModShift, rest
		} else if rest, ok := strings.CutPrefix(s, "alt+"); ok && rest != "" {
			mod, s = mod|tea.ModAlt, rest
		} else {
			break
		}
	}

	if c, ok := namedKeys[s]; ok {
		return tea.KeyPressMsg{Code: c, Mod: mod}
	}

	r, _ := utf8.DecodeRuneInString(s)
	if mod != 0 {
		return tea.KeyPressMsg{Code: r, Mod: mod}
	}

	return tea.KeyPressMsg{Code: r, Text: s}
}

func press(m *Model, keys ...string) {
	for _, k := range keys {
		m.Update(keyMsg(k))
	}
}

// showView shows view v as the palette's Show item does; with no such item it
// does nothing.
func showView(m *Model, v view) tea.Cmd {
	items := m.viewItems()

	i := slices.IndexFunc(items, func(it item) bool { return it.label == "Show "+viewTitles[v] })
	if i < 0 {
		return nil
	}

	return items[i].run(m)
}

// TestMouseReportSpilledByTmux feeds what tmux 3.7 with extended keys sends
// for an esc a mouse motion lands right behind: it closes, the report types nothing.
func TestMouseReportSpilledByTmux(t *testing.T) {
	m := testModel(t)
	w := m.sideRect().w

	var d uv.EventDecoder

	for b := []byte("\x1b[27;3u[<35;12;47M"); len(b) > 0; {
		n, e := d.Decode(b)

		k, ok := e.(uv.KeyPressEvent)
		if !ok {
			t.Fatalf("decoded %T, want a key", e)
		}

		m.Update(tea.KeyPressMsg(k))

		b = b[n:]
	}

	if m.focus != onMain || m.modal != nil {
		t.Fatalf("esc must leave the list, focus %d modal %+v", m.focus, m.modal)
	}

	if v := m.side; v != viewFiles || m.sr.query.Value() != "" || m.sideRect().w != w || m.spill != "" {
		t.Fatalf("report acted as keys: view=%d query=%q width %d, was %d, spill=%q", v, m.sr.query.Value(), m.sideRect().w, w, m.spill)
	}
}

// sideTab is a screen column inside view v's tab, in row 0.
func sideTab(m *Model, v view) int {
	tabs, _ := m.layTools(m.side)
	for _, t := range tabs {
		if t.id == viewKeys[v] {
			return m.sideRect().x - 1 + firstTab + t.x + 1
		}
	}

	return -1
}

// topEdge is the top edge of the group with the keyboard: its tabs and what
// it says at its right end.
func topEdge(m *Model) string { return ansi.Strip(m.paneLines(m.cur)[tabsAt]) }

func click(m *Model, x, y int, b tea.MouseButton) {
	m.Update(tea.MouseClickMsg{X: x, Y: y, Button: b})
	m.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: b})
}

func TestKeyMsgStrings(t *testing.T) {
	for _, s := range []string{"shift+down", "ctrl+]", "ctrl+f", "enter", "x", "ctrl+shift+pgup"} {
		if got := keyMsg(s).String(); got != s {
			t.Errorf("keyMsg(%q).String() = %q", s, got)
		}
	}
}

func TestExplorerAndLayout(t *testing.T) {
	m := testModel(t)

	out := checkWidths(t, m)
	if !strings.Contains(out, "README.md") || strings.Contains(out, ".env") {
		t.Fatalf("initial view:\n%s", out)
	}

	if m.ex.nodes[0].name != "src" {
		t.Fatalf("dirs must sort first: %+v", m.ex.nodes)
	}

	press(m, "j", "enter", "j", "l")

	if len(m.ex.nodes) != 4 || m.ex.nodes[2].name != "x.go" {
		t.Fatalf("expanded tree: %+v", m.ex.nodes)
	}

	press(m, "j", "h") // on x.go: h jumps to the parent dir

	if m.ex.selected().name != "deep" {
		t.Fatalf("h on a file selects its parent, got %s", m.ex.selected().name)
	}

	m.st.Settings.Hidden = true
	m.ex.rebuild(m)

	if !strings.Contains(checkWidths(t, m), ".env") {
		t.Fatal("hidden files toggle")
	}

	m.ex.reveal(m, filepath.Join(m.ws, "src", "deep", "x.go"))

	if m.ex.selected().name != "x.go" {
		t.Fatal("reveal must select the file")
	}
}

// TestPanelTabsRootRowAndStatus: the panel's views are its tabs, the tree stands under the project's own row, and the status row names
// the project.
func TestPanelTabsRootRowAndStatus(t *testing.T) {
	m := testModel(t)
	lines := strings.Split(checkWidths(t, m), "\n")
	raw := strings.Split(m.View().Content, "\n") // checkWidths strips the colors

	if !strings.HasPrefix(lines[1], "│ Sessions   Files   »") || !strings.Contains(raw[2], "\x1b["+fgParams(pal.focusBorder)+"m─") {
		t.Fatalf("the views are words, the one in front over the accent's line:\n%s\n%q", lines[1], raw[2])
	}

	if root := lines[m.bodyTop(viewFiles)-1]; !strings.HasPrefix(root, "│ "+m.projectName()+" ") {
		t.Fatalf("root row %q lacks %q", root, m.projectName())
	}

	if status := lines[len(lines)-1]; !strings.HasPrefix(status, " "+m.projectName()+" ") {
		t.Fatalf("status row = %q", status)
	}

	press(m, "n")

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "New file") {
		t.Fatalf("n creates a file: %+v", m.modal)
	}

	m.modal = nil
	// Hovering a row paints the hover background.
	m.Update(tea.MouseMotionMsg{X: 5, Y: m.bodyTop(viewFiles)})

	if !strings.Contains(m.View().Content, bgParams(pal.hoverBg)) {
		t.Fatal("hovered row is not highlighted")
	}
	// Files' tab goes from a search to the tree.
	m.setWidth(sideW)
	press(m, "ctrl+shift+f")
	click(m, sideTab(m, viewFiles), 0, tea.MouseLeft)

	if m.side != viewFiles || m.focus != onSide {
		t.Fatalf("a click on Files: view %d, focus %d", m.side, m.focus)
	}

	checkWidths(t, m)
}

func TestViewsModalsAndFocus(t *testing.T) {
	m := testModel(t)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	showView(m, viewAgents)

	out := checkWidths(t, m)
	if v := m.side; v != viewAgents || !strings.Contains(out, "codex") || !strings.Contains(out, m.projectName()) {
		t.Fatalf("agents view:\n%s", out)
	}

	m.setWidth(sideW)
	click(m, sideTab(m, viewGit), 0, tea.MouseLeft)

	if v := m.side; v != viewGit {
		t.Fatalf("tab click: view = %d", v)
	}

	checkWidths(t, m)

	press(m, ",", "tab", "enter") // Settings, Files, Hidden files

	if !m.st.Settings.Hidden || shownSettings(m) == nil {
		t.Fatalf("settings toggle: hidden=%v on %q", m.st.Settings.Hidden, m.pv.kind)
	}

	_, y := at(t, m, "Hidden files")

	if row := strings.Split(checkWidths(t, m), "\n")[y]; !strings.Contains(row, "[x]") {
		t.Fatalf("the setting does not read on: %q", row)
	}

	press(m, "esc")

	m.quickOpen(indexMsg{ws: m.ws, files: []string{"README.md", "src/deep/x.go"}}, qoFiles)
	press(m, "x", ".")

	if len(m.modal.disp) != 1 || m.modal.disp[0].label != "src/deep/x.go" {
		t.Fatalf("picker filter: %+v", m.modal.disp)
	}

	press(m, "enter")

	if m.modal != nil || !m.preview || m.pv.kind != pvFile {
		t.Fatalf("picker choose opens preview: modal=%v preview=%v", m.modal, m.pv)
	}

	lines, plainLines, meta, numW := render(pvFile, "x.go", "package x\n", true)
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: "package x\n", lines: lines, plain: plainLines, meta: meta, numW: numW})

	if out := checkWidths(t, m); !strings.Contains(out, "package x") || !strings.Contains(topEdge(m), " x.go ") {
		t.Fatalf("preview content:\n%s", out)
	}

	press(m, "ctrl+0", "ctrl+]") // left → main

	if m.focus != onMain {
		t.Fatalf("ctrl+] focuses main, focus = %d", m.focus)
	}

	press(m, "ctrl+w") // a file types letters now, so ⌃w closes it

	if m.preview {
		t.Fatal("ctrl+w closes preview")
	}

	m.switchSession("s1") // over the editor
	m.focus = onMain
	m.term = term{id: "s1", scr: proto.Screen{Lines: []string{"$ \x1b[31mred\x1b[m", "second"}, CursorVisible: true, CursorX: 2}}

	out = checkWidths(t, m)
	if !strings.Contains(out, "red") || !strings.Contains(out, "codex") {
		t.Fatalf("session view:\n%s", out)
	}

	if v := m.View(); v.Cursor == nil || v.Cursor.X != m.mainX()+2 || v.Cursor.Y != m.mainY() {
		t.Fatalf("cursor sits on the session's first row: %+v", v.Cursor)
	}

	press(m, "l")

	if p := <-m.inputs; p.ID != "s1" || len(p.Keys) != 1 || p.Keys[0].Text != "l" {
		t.Fatalf("key forwarded as %+v", p)
	}

	press(m, "b") // session focus: b goes to the session too
	<-m.inputs
	press(m, "ctrl+]", "b") // main → the panel, then hide it

	if l := m.sideRect(); l.w != 0 || m.focus != onMain {
		t.Fatalf("b hides the sidebar and focuses main: left=%d focus=%d", l.w, m.focus)
	}

	checkWidths(t, m)
}

// TestPanelLayout: the panel has the left of the screen with a border the
// mouse drags, down to its least width and never past the editor's; ⌃] goes
// round the parts of the screen.
func TestPanelLayout(t *testing.T) {
	m := testModel(t)

	side, c := m.layout()
	if side != (rect{0, 32}) || c != (rect{32, 68}) || m.sideRect() != (rect{1, 30}) {
		t.Fatalf("panel %+v main %+v inside %+v", side, c, m.sideRect())
	}

	for _, want := range []int{onMain, onSide} {
		press(m, "ctrl+]")

		if m.focus != want {
			t.Fatalf("ctrl+] cycle: focus = %d, want %d", m.focus, want)
		}
	}

	// The pointer holds the panel's right edge, so the panel is one narrower
	// than the column it is dragged to.
	for _, d := range []struct{ to, want int }{{31, 30}, {90, 100 - minEditor - 2}, {shutSideW + 1, shutSideW}} {
		x := m.sideRect().w + 1
		m.Update(tea.MouseClickMsg{X: x, Y: 5, Button: tea.MouseLeft})
		m.Update(tea.MouseMotionMsg{X: d.to, Y: 5, Button: tea.MouseLeft})

		edge := ansi.Cut(strings.Split(m.View().Content, "\n")[5], m.sideRect().w+1, m.sideRect().w+2)
		if m.drag == nil || !strings.Contains(edge, fgParams(pal.accent)) {
			t.Fatalf("dragging highlights the divider: %q", edge)
		}

		checkWidths(t, m)
		m.Update(tea.MouseReleaseMsg{X: d.to, Y: 5, Button: tea.MouseLeft})

		if w := m.sideRect().w; m.drag != nil || w != d.want || m.st.Width != d.want {
			t.Fatalf("dragged to %d: %d wide, saved %d, want %d", d.to, w, m.st.Width, d.want)
		}
	}
}

// TestPullPanelShut: a panel follows its edge down to nothing, let go too
// narrow it stays away and keeps its width, and the edge of the screen pulls it
// out again. ctrl+b and ctrl+] leave it away, a tool moved there brings it back.
func TestPullPanelShut(t *testing.T) {
	for side, name := range sideNames {
		t.Run(name, func(t *testing.T) {
			m := testModelSized(t, 130, 30)
			m.moveTool("git", 1, "") // Files on the left, Changes on the right

			m.st.WidthR = m.st.Width
			mine, across := []view{viewFiles, viewGit}[side], []view{viewGit, viewFiles}[side]
			m.showView(mine)

			col := func(x int) int { return ifElse(side == 0, x, m.w-1-x) } // counted from the panel's side of the screen
			pull := func(from, to int) {
				t.Helper()

				m.Update(tea.MouseClickMsg{X: col(from), Y: 5, Button: tea.MouseLeft})

				for x := from; x != to; {
					x += ifElse(to > from, 1, -1)
					m.Update(tea.MouseMotionMsg{X: col(x), Y: 5, Button: tea.MouseLeft})
					checkWidths(t, m)

					if w := []int{m.panels().side.w, m.panels().right.w}[side]; w != ifElse(x > 1, x+1, 0) {
						t.Fatalf("held at column %d the panel is %d wide", x, w)
					}
				}

				m.Update(tea.MouseReleaseMsg{X: col(to), Y: 5, Button: tea.MouseLeft})
			}

			is := func(what string, away [2]bool, width int) {
				t.Helper()

				f := m.panels()
				shown := [2]bool{f.side.w == 0, f.right.w == 0}

				if got := []int{m.st.Width, m.st.WidthR}[side]; m.hidden != away || shown != away || got != width {
					t.Fatalf("%s: away %v, on screen %+v, %d wide, want %v and %d", what, m.hidden, f, got, away, width)
				}
			}

			away, both := [2]bool{}, [2]bool{true, true}
			away[side] = true

			pull(31, 0)
			is("pulled shut", away, 30)

			if m.focus != onMain {
				t.Fatalf("the keyboard is in the panel pulled shut: focus %d", m.focus)
			}

			m.sashSince = time.Now().Add(-sashDelay) // the pointer has rested on the edge

			for y, line := range strings.Split(m.View().Content, "\n")[:m.panelH()] {
				if edge := ansi.Cut(line, col(0), col(0)+1); !strings.Contains(edge, fgParams(pal.sashHover)) {
					t.Fatalf("row %d: the edge does not light: %q", y, edge)
				}
			}

			press(m, "ctrl+]")

			if m.focus != onSide || m.side != across {
				t.Fatalf("ctrl+] goes to the panel on screen: focus %d, view %d", m.focus, m.side)
			}

			press(m, "ctrl+]")

			if m.focus != onMain {
				t.Fatalf("ctrl+] passes the panel folded away by: focus %d, view %d", m.focus, m.side)
			}

			is("after ctrl+]", away, 30)
			press(m, "ctrl+b")
			is("ctrl+b", both, 30)
			press(m, "ctrl+b")
			is("ctrl+b again", away, 30)

			pull(0, shutSideW)
			is("let go too narrow", away, 30)
			pull(0, shutSideW+1)
			is("pulled out", [2]bool{}, shutSideW)
			pull(shutSideW+1, shutSideW)
			is("a cell too narrow", away, shutSideW)

			m.moveTool("search", side, "")
			is("a tool moved there", [2]bool{}, shutSideW)
		})
	}
}

// TestWidthKeptOnNarrowerScreen: > with no more room keeps the width set on a
// wider screen, < sets a new one.
func TestWidthKeptOnNarrowerScreen(t *testing.T) {
	m := testModelSized(t, 90, 24)
	m.st.Width = 80
	m.focus = onSide
	press(m, ">")

	if m.st.Width != 80 {
		t.Fatalf("> with no room saved %d", m.st.Width)
	}

	drawn := m.sideRect().w
	press(m, "<")

	if m.st.Width != drawn-4 {
		t.Fatalf("< from %d drawn saved %d", drawn, m.st.Width)
	}
}

// TestSizesOverOlderDaemon: a daemon from before the panel's width and the
// Terminal's height leaves them out of the state it sends: as dragged, they hold.
func TestSizesOverOlderDaemon(t *testing.T) {
	m := testModel(t)
	m.st.Width, m.st.TermH = 55, 7

	st := m.st
	st.Width, st.TermH = 0, 0
	m.Update(stateMsg(st))

	if m.sideRect().w != 55 || m.st.TermH != 7 {
		t.Fatalf("%d wide, %d rows, want 55 and 7", m.sideRect().w, m.st.TermH)
	}

	st.Width, st.TermH = 40, 9
	m.Update(stateMsg(st))

	if m.sideRect().w != 40 || m.st.TermH != 9 {
		t.Fatalf("%d wide, %d rows, want the daemon's 40 and 9", m.sideRect().w, m.st.TermH)
	}
}

// TestNarrowScreen: with no room beside the main area the panel lies over it
// while it has the keyboard, the session keeping its width; a wider screen
// has it beside again, as wide as it was.
func TestNarrowScreen(t *testing.T) {
	m := testModel(t)
	m.showView(viewAgents)
	m.switchSession("s1")
	m.focus = onMain
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})

	check := func(when string, open bool) {
		t.Helper()

		if side, c := m.layout(); side.w > 0 != open || c.w != 60 {
			t.Fatalf("%s: panel %+v, main %+v", when, side, c)
		}

		checkWidths(t, m)
	}

	check("in the session", false)

	for _, keys := range [][2]string{{"alt+e", "esc"}, {"alt+g", "alt+g"}, {"ctrl+b", "ctrl+b"}, {"ctrl+0", "b"}} {
		press(m, keys[0])
		check(keys[0], true)

		side, _ := m.layout()
		if out := checkWidths(t, m); !strings.Contains(out, ansi.Strip(m.sidebar(m.side, side)[2])) {
			t.Fatalf("%s: the panel is not drawn:\n%s", keys[0], out)
		}

		press(m, keys[1])
		check(keys[1], false)
	}

	press(m, "alt+e")
	click(m, 50, 10, tea.MouseLeft)
	check("a click beside it", false)

	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})

	if m.sideRect().w != 30 {
		t.Fatalf("wide again: %+v", m.sideRect())
	}
}

func gitModel(t *testing.T) *Model {
	t.Helper()
	m := testModelSized(t, 100, 40)
	root := m.ws
	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: {Branch: "main", Changes: []git.Entry{
		{Path: "a/b.go", Letter: 'M'}, {Path: "a/c.go", Letter: 'U'}, {Path: "x/y/z.go", Letter: 'M'}, {Path: "d.go", Letter: 'D'},
	}}}})
	press(m, "ctrl+shift+g")

	return m
}

// TestGitSelectionFollows: the cursor stays on its file as rows come and go
// above it, and once its file is committed moves to the nearest one, not to
// whatever row took its number.
func TestGitSelectionFollows(t *testing.T) {
	m := testModelSized(t, 100, 40)
	root := m.ws
	status := func(st git.Status) {
		st.Branch = "main"
		m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: st}})
	}
	sel := func() string {
		if r := m.scm.selected(); r != nil && r.kind == rowFile {
			return r.entry.Path
		}

		return fmt.Sprintf("%+v", m.scm.selected())
	}

	status(git.Status{Staged: []git.Entry{{Path: "store.go", Letter: 'M'}}, Changes: []git.Entry{{Path: "b.go", Letter: 'M'}}})
	press(m, "ctrl+shift+g")
	m.scm.sel = slices.IndexFunc(m.scm.rows, func(r scmRow) bool { return r.entry.Path == "store.go" })

	status(git.Status{Staged: []git.Entry{{Path: "a.go", Letter: 'A'}, {Path: "store.go", Letter: 'M'}}, Changes: []git.Entry{{Path: "b.go", Letter: 'M'}}})

	if got := sel(); got != "store.go" {
		t.Fatalf("a row above: selected %s", got)
	}

	status(git.Status{Changes: []git.Entry{{Path: "b.go", Letter: 'M'}}}) // committed

	if got := sel(); got != "b.go" {
		t.Fatalf("after the commit: selected %s in %v", got, rowTexts(&m.scm))
	}
}

func rowTexts(s *scmView) []string {
	var out []string

	for _, r := range s.rows {
		switch r.kind {
		case rowFile:
			out = append(out, filepath.Base(r.entry.Path))
		case rowSection:
			out = append(out, r.title+":"+r.text)
		case rowDir:
			out = append(out, r.text)
		}
	}

	return out
}

func rowIndex(s *scmView, kind int, root string) int {
	for i, r := range s.rows {
		if r.kind == kind && (root == "" || r.root == root) {
			return i
		}
	}

	return -1
}

func TestGitTreeColoursOnlyLetters(t *testing.T) {
	m := gitModel(t)

	row := func(text string) string {
		t.Helper()

		i := slices.IndexFunc(m.scm.rows, func(r scmRow) bool {
			return r.text == text || r.kind == rowFile && filepath.Base(r.entry.Path) == text
		})
		if i < 0 {
			t.Fatalf("no row %q in %v", text, rowTexts(&m.scm))
		}

		return m.scm.renderRow(m, i, scmKey{lit: -1, w: 40, gen: lookGen})
	}

	// The name keeps the text colour; only the letter is tinted.
	if got := row("b.go"); strings.Count(got, fgParams(pal.modified)) != 1 || !strings.HasSuffix(ansi.Strip(got), " M ") {
		t.Fatalf("b.go row %q", got)
	}
	// A directory has no status of its own.
	if got := row("x/y"); strings.Contains(got, fgParams(pal.modified)) || strings.TrimRight(ansi.Strip(got), " ") != " ▾ x/y" {
		t.Fatalf("x/y row %q", got)
	}
}

func TestGitLayoutTreeAndPanes(t *testing.T) {
	m := gitModel(t)
	out := checkWidths(t, m)

	for _, want := range []string{"Changes 4", "Message, nothing staged"} {
		if !strings.Contains(out, want) {
			t.Fatalf("git view lacks %q:\n%s", want, out)
		}
	}

	if k := []int{m.scm.rows[0].kind, m.scm.rows[1].kind, m.scm.rows[2].kind, m.scm.rows[3].kind}; !slices.Equal(k, []int{rowMsg, rowCommit, rowGap, rowSection}) {
		t.Fatalf("the message box, its button, a blank, the group: %v", k)
	}
	// Keyboard navigation skips the message box.
	press(m, "down")

	if r := m.scm.selected(); r == nil || r.kind != rowSection {
		t.Fatalf("first selectable row = %+v", r)
	}

	want := []string{"Staged:0", "Changes:4", "a", "b.go", "c.go", "x/y", "z.go", "d.go"}
	if got := rowTexts(&m.scm); !slices.Equal(got, want) {
		t.Fatalf("tree rows = %v, want %v", got, want)
	}

	checkWidths(t, m)
	// Indent guides run under each open folder's chevron, the selection's
	// folder's lit.
	m.scm.sel = slices.IndexFunc(m.scm.rows, func(r scmRow) bool { return r.kind == rowFile && filepath.Base(r.entry.Path) == "b.go" })

	lines := m.scm.lines(m, 40, 30)
	for name, want := range map[string]struct {
		lead string
		lit  int
	}{"b.go": {" │ ", 0}, "x/y": {" ▾ ", -1}, "z.go": {" │ ", -1}, "d.go": {" ", -1}} {
		if got, lit := treeLead(t, lines, name); !strings.HasPrefix(got, want.lead) || strings.Count(got, "│") != strings.Count(want.lead, "│") || lit != want.lit {
			t.Errorf("%s: %q lit %d, want %q lit %d", name, got, lit, want.lead, want.lit)
		}
	}

	m.scm.sel = slices.IndexFunc(m.scm.rows, func(r scmRow) bool { return r.kind == rowDir && r.text == "a" })
	press(m, "enter")

	if got := rowTexts(&m.scm); slices.Contains(got, "b.go") {
		t.Fatalf("collapsed a still shows its files: %v", got)
	}

	// C with nothing staged commits nothing.
	m.scm.input.SetValue("x")

	_, cmd := m.Update(keyMsg("C"))
	fire(m, cmd)

	if m.scm.busy != "" || m.msg != "nothing staged (a stages all)" {
		t.Fatalf("unstaged commit: busy=%q msg=%q", m.scm.busy, m.msg)
	}
	// m opens the menu, the commits in one beside it.
	m.scm.input.SetValue("")
	press(m, "m")

	m.modal.choose(m, slices.Index(labels(m), "Commit"))

	for _, want := range []string{"Commit", "Commit (Amend)", "Commit & Push"} {
		if m.modal == nil || !slices.Contains(labels(m), want) {
			t.Fatalf("no %q in the menu: %+v", want, m.modal)
		}
	}

	m.modal = nil

	press(m, "ctrl+f", "z")

	if got := rowTexts(&m.scm); !slices.Equal(got, []string{"Changes:1", "x/y", "z.go"}) {
		t.Fatalf("filtered rows = %v", got)
	}

	checkWidths(t, m)
	press(m, "enter", "esc")

	if m.filters[viewGit].on {
		t.Fatal("esc clears the filter")
	}
}

// TestCommitMessageLines is the message box growing like VS Code's: shift+enter
// (alt+enter where the terminal cannot send it) starts a line and adds a row,
// deleting it takes the row away, enter still commits.
func TestCommitMessageLines(t *testing.T) {
	m := gitModel(t)
	msgRows := func() int {
		return len(slices.DeleteFunc(slices.Clone(m.scm.rows), func(r scmRow) bool { return r.kind != rowMsg }))
	}

	press(m, "c", "f", "i", "x", "shift+enter", "b", "o", "d", "y", "alt+enter", "e", "n", "d")

	if v := m.scm.input.Value(); v != "fix\nbody\nend" || msgRows() != 3 {
		t.Fatalf("value %q in %d rows", v, msgRows())
	}

	checkWidths(t, m)

	top, rc := m.bodyTop(viewGit)+rowIndex(&m.scm, rowMsg, m.ws), m.sideRect()
	for i, text := range []string{"fix", "body", "end"} {
		raw := ansi.Cut(strings.Split(m.View().Content, "\n")[top+i], rc.x, rc.x+rc.w)

		got := ansi.Strip(raw)
		if strings.TrimRight(got, " ") != "  "+text || !strings.Contains(raw, bgParams(pal.inputBg)) {
			t.Fatalf("line %d is %q", i, got)
		}
	}

	press(m, "backspace", "backspace", "backspace", "backspace")

	if msgRows() != 2 {
		t.Fatalf("a deleted line keeps its row: %d rows", msgRows())
	}

	for range 20 {
		press(m, "shift+enter")
	}

	if msgRows() != maxMsgLines {
		t.Fatalf("the box stops growing at %d rows, has %d", maxMsgLines, msgRows())
	}

	checkWidths(t, m)
}

// TestCommitMessageHistory walks the message box through the commit
// messages: ↑ on its top line goes back, ↓ on its bottom line forward to the
// draft, and in between the arrows move the caret.
func TestCommitMessageHistory(t *testing.T) {
	m := gitModel(t)
	mustInit(t, m.ws)

	for _, a := range [][]string{
		{"commit", "-q", "--allow-empty", "-m", "one"},
		{"commit", "-q", "--allow-empty", "-m", "two\n\nbody"},
		{"commit", "-q", "--allow-empty", "-m", "one"}, // a repeat is walked once
	} {
		mustGit(t, m.ws, a...)
	}

	walk := func(k, want string) {
		t.Helper()
		pressFire(m, k)

		if got := m.scm.input.Value(); got != want {
			t.Fatalf("%s: box %q, want %q", k, got, want)
		}
	}

	press(m, "c", "w", "i", "p")
	walk("up", "one")
	walk("up", "two\n\nbody")

	for range 3 { // up the body to the subject, then nothing older
		walk("up", "two\n\nbody")
	}

	for range 2 {
		walk("down", "two\n\nbody")
	}

	walk("down", "one")
	walk("down", "wip")
	walk("down", "wip")
	checkWidths(t, m)
}

// TestCommitMessageSelect is the message box's selection, as in the editor:
// ctrl+a selects everything and typing replaces it, ctrl+x cuts it, ctrl+c
// copies only a selection, and a mouse drag selects across lines.
func TestCommitMessageSelect(t *testing.T) {
	m := gitModel(t)
	press(m, "c", "o", "l", "d", "shift+enter", "t", "w", "o", "ctrl+a")

	if got := m.scm.input.SelectedText(); got != "old\ntwo" {
		t.Fatalf("ctrl+a selected %q", got)
	}

	if !strings.Contains(m.View().Content, bgParams(pal.textSelBg)) {
		t.Fatal("the selection is not drawn")
	}

	press(m, "n", "e", "w")

	if v := m.scm.input.Value(); v != "new" || len(slices.DeleteFunc(slices.Clone(m.scm.rows), func(r scmRow) bool { return r.kind != rowMsg })) != 1 {
		t.Fatalf("typing over the selection: %q", v)
	}

	if _, cmd := m.Update(keyMsg("ctrl+c")); cmd != nil {
		t.Fatal("ctrl+c without a selection copies nothing")
	}

	press(m, "ctrl+a")

	if _, cmd := m.Update(keyMsg("ctrl+x")); cmd == nil || m.scm.input.Value() != "" {
		t.Fatalf("ctrl+x: value %q, copies %v", m.scm.input.Value(), cmd != nil)
	}
	// A drag from "b" on the first line to "e" on the second selects between.
	m.scm.input.SetValue("abc\ndef")
	m.scm.fit(m)

	top := m.bodyTop(viewGit) + rowIndex(&m.scm, rowMsg, m.ws)
	x := m.sideRect().x + msgText

	m.Update(tea.MouseClickMsg{X: x + 1, Y: top, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: x + 1, Y: top + 1, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: x + 1, Y: top + 1, Button: tea.MouseLeft})

	if got := m.scm.input.SelectedText(); got != "bc\nd" || !m.scm.input.Focused() || m.drag != nil {
		t.Fatalf("drag selected %q, focused %v", got, m.scm.input.Focused())
	}

	checkWidths(t, m)
}

// TestGitSyncAndPublish: the status row carries what sync would move and names
// a push still running; S or a click on the counts syncs, and publishes a
// branch without an upstream.
func TestGitSyncAndPublish(t *testing.T) {
	m := gitModel(t)
	root := m.ws
	show := func(st git.Status) string {
		t.Helper()

		m.scm.busy, m.scm.busyRoot = "", ""
		m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: st}})

		lines := strings.Split(checkWidths(t, m), "\n")

		return lines[len(lines)-1]
	}

	cases := []struct {
		st    git.Status
		moves string
	}{
		{git.Status{Branch: "feat"}, ""},
		{git.Status{Branch: "main", Upstream: "origin/main", Ahead: 2, Behind: 1}, "1↓ 2↑"},
		{git.Status{Branch: "main", Upstream: "origin/main", Ahead: 1}, "1↑"},
		{git.Status{Branch: "main", Upstream: "origin/main"}, ""},
		{git.Status{Branch: "feat", NoRemote: true}, ""},
	}
	for _, c := range cases {
		status := show(c.st)
		if strings.ContainsAny(status, "↓↑") != (c.moves != "") || !strings.Contains(status, c.st.Branch+" ") || !strings.Contains(status, c.moves) {
			t.Fatalf("%+v: status row %q, want %q", c.st, status, c.moves)
		}
	}
	// Nothing to commit: no message box until c asks for it.
	if out := checkWidths(t, m); rowIndex(&m.scm, rowMsg, root) >= 0 || !strings.Contains(out, "No changes") {
		t.Fatalf("clean tree:\n%s", out)
	}

	status := show(git.Status{Branch: "main", Upstream: "origin/main", Behind: 1})
	before, _, _ := strings.Cut(status, "1↓")
	click(m, ansi.StringWidth(before), m.h-1, tea.MouseLeft)

	lines := strings.Split(checkWidths(t, m), "\n")
	if m.scm.busy != "syncing" || !strings.Contains(lines[len(lines)-1], "syncing…") {
		t.Fatalf("clicking the counts: busy=%q %q", m.scm.busy, lines[len(lines)-1])
	}
	// Only a commit or a push is worth a word, staging is not.
	for _, c := range []struct {
		busy  string
		shown bool
	}{{"staging", false}, {"switching", false}, {"committing", true}} {
		m.scm.busy = c.busy

		if status, _ := m.statusLine(m.w); strings.Contains(ansi.Strip(status), c.busy+"…") != c.shown {
			t.Fatalf("%s: status row %q", c.busy, ansi.Strip(status))
		}
	}

	// Publish first lists the remotes.
	show(git.Status{Branch: "feat"})

	cmd := m.scm.key(m, keyMsg("S"))
	if cmd == nil {
		t.Fatal("publish returned no command")
	}

	if msg, ok := cmd().(remotesMsg); !ok || msg.root != root {
		t.Fatalf("publish command = %#v", msg)
	}
}

// TestPublishFlow is VS Code's Publish Branch: one remote is pushed to at
// once, several are picked from, and none is a warning.
func TestPublishFlow(t *testing.T) {
	m := gitModel(t)
	root := m.ws
	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: {Branch: "feat"}}})

	reset := func() { m.scm.busy, m.scm.busyRoot, m.modal = "", "", nil }

	m.scm.onRemotes(m, remotesMsg{root: root, remotes: []git.Remote{{Name: "origin", URL: "git@x:a.git"}}})

	if m.scm.busy != "publishing" || m.modal != nil || !strings.Contains(checkWidths(t, m), "publishing…") {
		t.Fatalf("one remote: busy=%q modal=%v", m.scm.busy, m.modal != nil)
	}

	reset()
	m.scm.onRemotes(m, remotesMsg{root: root, branch: "feat", remotes: []git.Remote{{Name: "origin", URL: "git@x:a.git"}, {Name: "fork", URL: "git@y:b.git"}}})

	if m.modal == nil || !strings.Contains(m.modal.title, `branch "feat"`) || len(m.modal.items) != 2 || m.scm.busy != "" {
		t.Fatalf("two remotes: modal=%+v", m.modal)
	}

	out := checkWidths(t, m)
	for _, want := range []string{"origin", "git@x:a.git", "fork"} {
		if !strings.Contains(out, want) {
			t.Fatalf("remote picker lacks %q:\n%s", want, out)
		}
	}

	press(m, "down", "enter")

	if m.scm.busy != "publishing" || m.modal != nil {
		t.Fatalf("picking fork: busy=%q", m.scm.busy)
	}

	reset()

	cmd := m.scm.onRemotes(m, remotesMsg{root: root})
	if msg, _ := cmd().(flashMsg); m.modal != nil || m.scm.busy != "" || !strings.Contains(msg.text, "no remote ") || !msg.err {
		t.Fatalf("no remotes: modal=%v flash=%+v", m.modal != nil, msg)
	}
}

// TestPublishNamedBranch publishes the branch the remote picker names, also
// when an agent checked out another one while it was open.
func TestPublishNamedBranch(t *testing.T) {
	m := commitModel(t)
	bare := filepath.Join(t.TempDir(), "o.git")
	mustGit(t, m.ws, "init", "-q", "--bare", bare)
	mustGit(t, m.ws, "remote", "add", "fork", bare)
	mustGit(t, m.ws, "remote", "add", "origin", bare)

	fire(m, m.scm.sync(m))

	if m.modal == nil || !strings.Contains(m.modal.title, `branch "main"`) {
		t.Fatalf("two remotes: modal=%+v", m.modal)
	}

	mustGit(t, m.ws, "switch", "-q", "-c", "secret")
	fire(m, m.modal.choose(m, 0))

	out, err := git.Run(bare, "for-each-ref", "--format=%(refname:short)")
	if err != nil || out != "main\n" {
		t.Fatalf("the remote has %q, %v; says %q", out, err, m.msg)
	}
}

func TestGitMultiRepo(t *testing.T) {
	m := gitModel(t)
	root, child := m.ws, filepath.Join(m.ws, "libs", "child")
	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root, child}, status: map[string]git.Status{
		root:  {Branch: "main", Changes: []git.Entry{{Path: "a.go", Letter: 'M'}}},
		child: {Branch: "dev", Ahead: 1, Upstream: "origin/dev", Staged: []git.Entry{{Path: "c.go", Letter: 'A', Staged: true}}},
	}})

	out := checkWidths(t, m)
	if !strings.Contains(out, "child") || !strings.Contains(out, "dev* 1↑") || !strings.Contains(out, "Staged") {
		t.Fatalf("multi repo view:\n%s", out)
	}

	top := m.bodyTop(viewGit)
	click(m, 5, top+rowIndex(&m.scm, rowMsg, child), tea.MouseLeft)

	if m.scm.root() != child || !m.scm.input.Focused() {
		t.Fatalf("clicking a message box activates its repo: active=%s", m.scm.root())
	}
	// Selecting a file in the other repository makes that one active.
	m.scm.input.Blur()
	m.scm.sel = rowIndex(&m.scm, rowFile, root)
	m.scm.setRepo(m, m.scm.selected().root)

	if m.scm.root() != root {
		t.Fatalf("select file: active=%s", m.scm.root())
	}
}

func TestFilesAndAgentsFilter(t *testing.T) {
	m := testModel(t)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	m.index.ws, m.index.files, m.index.at = m.ws, []string{"README.md", "src/deep/x.go", ".env"}, time.Now()
	press(m, "ctrl+f", "x")

	var names []string
	for _, n := range m.ex.nodes {
		names = append(names, n.name)
	}

	if !slices.Equal(names, []string{"src", "deep", "x.go"}) || m.ex.nodes[2].depth != 2 {
		t.Fatalf("filtered tree = %v", names)
	}

	if out := checkWidths(t, m); !strings.Contains(out, "/ x") {
		t.Fatalf("filter line missing:\n%s", out)
	}

	press(m, "esc")

	if len(m.ex.nodes) != 2 || m.filters[viewFiles].on {
		t.Fatalf("esc restores the tree: %+v", m.ex.nodes)
	}
	// A click on the box keeps it; a click away closes it when empty, and
	// leaves it filtering when it holds a query.
	press(m, "ctrl+f")
	top := m.bodyTop(viewFiles)
	click(m, 5, top-2, tea.MouseLeft)

	if !m.filters[viewFiles].on || !m.filters[viewFiles].editing {
		t.Fatal("a click on the empty filter box closed it")
	}

	click(m, 5, top+1, tea.MouseLeft)

	if m.filters[viewFiles].on {
		t.Fatal("a click away leaves the empty filter open")
	}

	press(m, "ctrl+f", "x")
	click(m, 5, top+1, tea.MouseLeft)

	if !m.filters[viewFiles].on || m.query(viewFiles) != "x" {
		t.Fatal("a click away closes a filter that holds a query")
	}

	press(m, "ctrl+f", "esc")

	m.sessions[0].Name = "shipit" // found by its name, not its agent
	showView(m, viewAgents)
	press(m, "ctrl+f", "s", "h")

	var kinds []int
	for _, r := range m.ag.rows(m) {
		kinds = append(kinds, r.kind)
	}

	if !slices.Equal(kinds, []int{agProject, agSession}) { // the project holds its only checkout
		t.Fatalf("agents filter keeps ancestors: %v", kinds)
	}

	press(m, "q") // still typing: q is text, not quit

	if len(m.ag.rows(m)) != 0 {
		t.Fatal("no row matches 'shq'")
	}

	checkWidths(t, m)
}

func previewModel(t *testing.T, kind string, lines ...string) *Model {
	t.Helper()
	m := testModel(t)
	m.pv = preview{kind: kind, path: filepath.Join(m.ws, "x.txt"), root: m.ws}
	m.preview = true

	plainLines := make([]string, len(lines))
	for i, l := range lines {
		plainLines[i] = ansi.Strip(l)
	}

	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: strings.Join(plainLines, "\n"), lines: lines, plain: plainLines, numW: 1})
	m.focus = onMain

	return m
}

func TestPreviewExpandSelection(t *testing.T) {
	m := previewModel(t, "show", "func f() {", "    x := g(ab, cd)", "}")
	m.pv.cur = pos{1, 11}

	want := []string{
		"ab", "ab, cd", "(ab, cd)", "x := g(ab, cd)", "    x := g(ab, cd)",
		"\n    x := g(ab, cd)\n", "{\n    x := g(ab, cd)\n}", "func f() {\n    x := g(ab, cd)\n}",
	}
	for i, w := range want {
		press(m, "alt+shift+right")

		if got := m.pv.selectedText(); got != w {
			t.Fatalf("expand step %d = %q, want %q", i, got, w)
		}
	}

	press(m, "alt+shift+right") // the whole file is the end of the chain

	if got := m.pv.selectedText(); got != want[len(want)-1] {
		t.Fatalf("expand past the file = %q", got)
	}

	press(m, "alt+shift+left", "alt+shift+left")

	if got := m.pv.selectedText(); got != "\n    x := g(ab, cd)\n" {
		t.Fatalf("shrink = %q", got)
	}

	press(m, "right", "alt+shift+right") // a move starts a new chain from the cursor

	if got := m.pv.selectedText(); got != "}" {
		t.Fatalf("expand after move = %q", got)
	}

	press(m, "alt+shift+left")

	if m.pv.anchor != nil {
		t.Fatalf("shrink to the cursor left a selection: %q", m.pv.selectedText())
	}
}

// A word that ends in a decomposed letter is taken whole, and the next step
// goes on from it.
func TestExpandSelectionAccents(t *testing.T) {
	m := previewModel(t, "show", "x (foo cafe\u0301 bar) y")
	m.pv.cur = pos{0, 8}

	for _, want := range []string{"cafe\u0301", "foo cafe\u0301 bar", "(foo cafe\u0301 bar)"} {
		press(m, "alt+shift+right")

		if got := m.pv.selectedText(); got != want {
			t.Fatalf("expanded to %q, want %q", got, want)
		}
	}
}

func TestPreviewCursorAndSelection(t *testing.T) {
	m := previewModel(t, "show", "\x1b[32mhello world\x1b[m", "second line", "third")
	press(m, "right", "shift+down", "shift+right")

	if got := m.pv.selectedText(); got != "ello world\nse" {
		t.Fatalf("keyboard selection = %q", got)
	}

	checkWidths(t, m)

	c, top := m.mainX(), m.mainY()
	if v := m.View(); v.Cursor == nil || v.Cursor.X != c+2 || v.Cursor.Y != top+1 {
		t.Fatalf("cursor = %+v", v.Cursor)
	}

	press(m, "esc")

	if m.pv.anchor != nil || !m.preview {
		t.Fatal("esc clears the selection before closing")
	}

	m.Update(tea.MouseClickMsg{X: c, Y: top, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: c + 5, Y: top, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: c + 5, Y: top, Button: tea.MouseLeft})

	if got := m.pv.selectedText(); got != "hello" {
		t.Fatalf("mouse selection = %q", got)
	}

	if !strings.Contains(m.View().Content, bgParams(pal.textSelBg)) {
		t.Fatal("selection is drawn with the selection background")
	}

	checkWidths(t, m)

	press(m, "ctrl+a")

	if got := m.pv.selectedText(); got != "hello world\nsecond line\nthird" {
		t.Fatalf("ctrl+a = %q", got)
	}

	click(m, c+3, top+2, tea.MouseLeft)

	if m.pv.anchor != nil || m.pv.at() != (pos{2, 3}) {
		t.Fatalf("click: anchor=%v cur=%v", m.pv.anchor, m.pv.at())
	}

	press(m, "esc")

	if m.preview {
		t.Fatal("esc with nothing selected closes the preview")
	}
}

func TestPreviewWrapAndGutter(t *testing.T) {
	long := strings.Repeat("abcdefghij", 12) + "abcde" // wider than the main area, its last row not full

	m := previewModel(t, "file", "short", long)
	if gw := m.pv.gutter(); gw != 5 { // a blank, the digit, a blank, the change mark's lane, a blank
		t.Fatalf("gutter = %d", gw)
	}

	press(m, "down", "end")

	if x, _, ok := m.pv.cursor(m.pvW(), m.pvH()); !ok || x != m.pvW()-1 {
		t.Fatalf("unwrapped end of line scrolls horizontally: x=%d ok=%v left=%d", x, ok, m.pv.left)
	}

	checkWidths(t, m)
	press(m, "alt+z") // ⌥z wraps; w types into the file

	rows := m.pv.rows(m.pvW())
	if len(rows) < 3 || rows[1].line != 1 || rows[2].line != 1 {
		t.Fatalf("wrapped rows = %+v", rows)
	}

	if _, y, ok := m.pv.cursor(m.pvW(), m.pvH()); !ok || y != len(rows)-1 {
		t.Fatalf("cursor on the last wrapped row: y=%d ok=%v", y, ok)
	}

	checkWidths(t, m)
}

// TestPreviewClickSelect is VS Code's double click, which selects the word
// under the mouse, and triple click, the whole line; a fourth starts over.
// The cursor's line number is lit, the others gray.
func TestPreviewClickSelect(t *testing.T) {
	m := previewModel(t, "file", "hello world", "  x := y.z", "last")
	x, y := m.mainX()+m.pv.gutter(), m.mainY()

	click(m, x+7, y, tea.MouseLeft)
	click(m, x+7, y, tea.MouseLeft)

	if got := m.pv.selectedText(); got != "world" {
		t.Fatalf("double click = %q", got)
	}

	click(m, x+7, y, tea.MouseLeft)

	if got := m.pv.selectedText(); got != "hello world" || m.pv.at() != (pos{0, 11}) {
		t.Fatalf("triple click = %q, cursor %v", got, m.pv.at())
	}

	click(m, x+7, y, tea.MouseLeft)

	if m.pv.anchor != nil || m.pv.at() != (pos{0, 7}) {
		t.Fatalf("a fourth click only moves the cursor: anchor %v, cursor %v", m.pv.anchor, m.pv.at())
	}

	click(m, x+3, y+2, tea.MouseLeft)
	click(m, x+3, y+2, tea.MouseLeft)
	click(m, x+3, y+2, tea.MouseLeft)

	if got := m.pv.selectedText(); got != "last" {
		t.Fatalf("triple click on the last line = %q", got)
	}

	click(m, x+8, y+1, tea.MouseLeft)
	click(m, x+8, y+1, tea.MouseLeft)

	if got := m.pv.selectedText(); got != "." {
		t.Fatalf("double click on punctuation = %q", got)
	}

	if !strings.Contains(m.pv.gutterText(1), fgParams(pal.lineNumberActive)) || !strings.Contains(m.pv.gutterText(0), fgParams(pal.lineNumber)) {
		t.Fatalf("the cursor's line number is lit: %q, others gray: %q", m.pv.gutterText(1), m.pv.gutterText(0))
	}

	checkWidths(t, m)
}

func TestDiffPreview(t *testing.T) {
	m := testModel(t)
	m.openDiff(m.ws, git.Entry{Path: "src/app.ts", Letter: 'M'}, false)

	lines, plain, meta, numW := render(pvDiff, "src/app.ts", sampleDiff, true)
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: sampleDiff, lines: lines, plain: plain, meta: meta, numW: numW})
	m.pv.cur, m.pv.top, m.focus = pos{}, 0, onMain

	out := checkWidths(t, m)
	if head := topEdge(m); !strings.Contains(head, "app.ts") || !strings.Contains(head, " src  working tree  1 change ") {
		t.Fatalf("diff header = %q", head)
	}

	body, top := strings.Split(out, "\n"), m.mainY()
	if !strings.Contains(body[top+1], " 2    - console.log") || !strings.Contains(body[top+2], "    2 + console.log") {
		t.Fatalf("diff gutters:\n%s\n%s", body[top+1], body[top+2])
	}
	// Tinted rows fill the main area to its right edge.
	row, end := strings.Split(m.View().Content, "\n")[top+2], m.mainX()+m.mainW()
	if tail := ansi.Cut(row, end-3, end); !strings.Contains(tail, bgParams(pal.diffAddBg)) {
		t.Fatalf("row tint stops early: %q", tail)
	}
	// Copying a selection copies code, not gutters or marks.
	press(m, "down", "shift+end")

	if got := m.pv.selectedText(); got != `console.log("scm-playground up");` {
		t.Fatalf("diff selection = %q", got)
	}
}

func TestThemes(t *testing.T) {
	m := gitModel(t)

	defer applyLook("vscode", true, "ascii", nil)

	m.dark = false
	m.look()

	if !pal.light || !strings.Contains(m.View().Content, fgParams(simpleLight.panelBorder)) {
		t.Fatal("light terminals get Simple Light's lines")
	}

	m.setSettings(map[string]any{"color_theme": "vscode-dark"})

	if pal.light {
		t.Fatal("vscode-dark ignores the terminal background")
	}

	m.setSettings(map[string]any{"color_theme": "terminal"})

	if pal.buttonBg != terminalPal.buttonBg {
		t.Fatal("terminal theme uses ANSI colors")
	}

	checkWidths(t, m)
	m.setSettings(map[string]any{"icons": "nerd"})

	if !iconsNerd || !strings.Contains(m.View().Content, icGit.nerd) {
		t.Fatal("nerd icons in the activity bar")
	}

	checkWidths(t, m)
}

func TestRowFitsExactly(t *testing.T) {
	for _, w := range []int{1, 5, 20} {
		got := row(w, pal.selBg, []seg{sg("a very long name that overflows", bold)}, sg(" M ", fg(pal.modified)))
		if ansi.StringWidth(got) != w {
			t.Errorf("row(%d) width = %d", w, ansi.StringWidth(got))
		}
	}

	if s := fit("\x1b[31mhello\x1b[m", 3); ansi.Strip(s) != "hel" {
		t.Errorf("fit truncate = %q", s)
	}

	for w := range 14 { // Truncate leaves the keycap wider than it counted: View panicked
		if got := ansi.StringWidth(fit("# ▶️ 1️⃣ 漢字 é", w)); got != w {
			t.Errorf("fit to %d is %d wide", w, got)
		}
	}
}

func FuzzWcSafe(f *testing.F) {
	for _, s := range []string{"a⚠️b", "✔️ ok", "👍🏽 👨‍💻 1️⃣", "🇸🇰 🇸", "č ľ 日本 │", "❤️\nx"} {
		f.Add(s)
	}

	if got := wcSafe("\x1b[31ma⚠️\x1b[m \x1b]8;;https://x\x1b\\👍🏽\x1b]8;;\x1b\\"); got != "\x1b[31ma⚠ \x1b[m \x1b]8;;https://x\x1b\\👍\x1b]8;;\x1b\\" {
		f.Fatalf("wcSafe = %q", got)
	}
	// Every line keeps the width it was laid out in, and wcwidth agrees. The
	// frame's escapes are the emulator's and lipgloss's, well formed: only its
	// text is the fuzzer's.
	f.Fuzz(func(t *testing.T, s string) {
		if !utf8.ValidString(s) || strings.ContainsFunc(s, func(r rune) bool { return r != '\n' && unicode.IsControl(r) }) {
			return
		}

		in, out := strings.Split(s, "\n"), strings.Split(wcSafe(s), "\n")
		if len(in) != len(out) {
			t.Fatalf("%d lines became %d", len(in), len(out))
		}

		for i := range in {
			if w, g, wc := ansi.StringWidth(in[i]), ansi.StringWidth(out[i]), ansi.WcWidth.StringWidth(out[i]); g != w || wc != w {
				t.Fatalf("%q → %q: width %d, now %d, wcwidth %d", in[i], out[i], w, g, wc)
			}
		}
	})
}

func TestGlyphs(t *testing.T) {
	names := map[string]string{}

	for _, g := range allGlyphs {
		rs := []rune(g.nerd)

		pua := len(rs) == 1 && (rs[0] >= 0xe000 && rs[0] <= 0xf8ff || rs[0] >= 0xf0000)
		// One codicon may serve two places, but a name stands for one codepoint.
		if !pua || ansi.StringWidth(g.nerd) != 1 || g.text == "" || names[g.name] != "" && names[g.name] != g.nerd {
			t.Errorf("glyph %s: nerd %q (%U) text %q", g.name, g.nerd, rs, g.text)
		}

		names[g.name] = g.nerd
	}
}

// scmRowAt is the index of the Source Control row of kind under the section
// title; file narrows it to one entry.
func scmRowAt(m *Model, kind int, title, file string) int {
	return slices.IndexFunc(m.scm.rows, func(r scmRow) bool {
		return r.kind == kind && r.title == title && (file == "" || r.entry.Path == file)
	})
}

// TestPickerMatches marks a picker query's matched characters in the accent
// and says when nothing matches, as VS Code's quick pick does.
func TestPickerMatches(t *testing.T) {
	if got := fuzzyHits("rdm", "README.md"); !slices.Equal(got, []int{0, 3, 4}) {
		t.Fatalf("rdm in README.md takes %v", got)
	}

	if got := fuzzyHits("é", "café"); got != nil {
		t.Fatalf("a rune is not cut for a mark: %v", got)
	}

	var parts []string
	for _, s := range appendMarked(nil, "README.md", fuzzyHits("rdm", "README.md"), plain) {
		parts = append(parts, s.s)
	}

	if !slices.Equal(parts, []string{"R", "EA", "DM", "E.md"}) { // a run of hits is one segment
		t.Fatalf("marked %q", parts)
	}

	m := testModel(t)
	m.modal = newPicker("Pick", []item{{label: "README.md", run: func(*Model) tea.Cmd { return nil }}})
	press(m, "r", "d", "m")

	if box, _, _ := m.modal.view(m); !strings.Contains(box, fgParams(pal.highlightFg)) {
		t.Fatalf("no mark on the match: %q", box)
	}

	press(m, "z")

	if out := checkWidths(t, m); !strings.Contains(out, "No matching results") {
		t.Fatalf("an empty list says nothing:\n%s", out)
	}
}

// elapse moves m's clock d on for a tip: the pointer's last move, the last
// key or click and the last tip drawn all happened d earlier.
func elapse(m *Model, d time.Duration) {
	m.mouseAt, m.tipOff, m.tipSeen = m.mouseAt.Add(-d), m.tipOff.Add(-d), m.tipSeen.Add(-d)
}

// TestInstanceChip leads the status bar with a named instance in the badge's
// colors, its tip saying how to open it again.
func TestInstanceChip(t *testing.T) {
	m := testModel(t)
	m.st.Instance = "nike"

	if status, _ := m.statusLine(m.w); !strings.HasPrefix(ansi.Strip(status), " nike ") || !strings.Contains(status, bgParams(pal.badgeBg)) {
		t.Fatalf("no instance chip: %q", ansi.Strip(status))
	}

	m.Update(tea.MouseMotionMsg{X: 1, Y: m.h - 1})
	elapse(m, tipDelay)

	if out := checkWidths(t, m); !strings.Contains(out, "│ Instance  pando --instance nike │") {
		t.Fatalf("no tip on the chip:\n%s", out)
	}
}

// TestStatusAndDialogHover lights a status row item under the pointer and
// names it in a tip above it, and lights a dialog's button under the pointer
// without moving the focus off the primary one; a click still runs it.
func TestStatusAndDialogHover(t *testing.T) {
	m := testModel(t)

	m.Update(tea.MouseMotionMsg{X: 1, Y: m.h - 1})
	elapse(m, tipDelay)

	if lit, _ := m.statusLine(m.w); !strings.Contains(lit, bgParams(pal.keycapBg)) {
		t.Fatalf("the project under the pointer is not lit: %q", lit)
	}

	if out := checkWidths(t, m); !strings.Contains(out, "│ Open Project… │") {
		t.Fatalf("no tip over the status row:\n%s", out)
	}

	ran := ""
	m.modal = newDialog("Delete it?",
		item{label: "Delete", run: func(*Model) tea.Cmd { ran = "delete"; return nil }},
		item{label: "Cancel", run: func(*Model) tea.Cmd { ran = "cancel"; return nil }})

	box, bx, by := m.modal.view(m)
	rows := strings.Split(ansi.Strip(box), "\n")
	r := slices.IndexFunc(rows, func(l string) bool { return strings.Contains(l, "Cancel") })
	before, _, _ := strings.Cut(rows[r], "Cancel")
	cx, cy := bx+ansi.StringWidth(before), by+r

	m.Update(tea.MouseMotionMsg{X: cx, Y: cy})

	if m.modal.hover != 1 || m.modal.l.sel != 0 {
		t.Fatalf("hover %d, focus %d: want Cancel lit, Delete focused", m.modal.hover, m.modal.l.sel)
	}

	if box, _, _ := m.modal.view(m); !strings.Contains(box, bgParams(pal.selBg)) {
		t.Fatal("the hovered Cancel is not lit")
	}

	click(m, cx, cy, tea.MouseLeft)

	if ran != "cancel" {
		t.Fatalf("a click on the lit button ran %q", ran)
	}
}

// TestFlashOneLine flashes the line of a multi-line error worth reading, so
// the status bar stays one row: a rejected push's error: line.
func TestFlashOneLine(t *testing.T) {
	m := testModel(t)
	m.flash("To github.com:o/r.git\n ! [rejected]        main -> main (fetch first)\nerror: failed to push some refs to 'github.com:o/r.git'", true)

	if out := checkWidths(t, m); !strings.Contains(out, "error: failed to push") || strings.Contains(out, "rejected") {
		t.Fatalf("status bar:\n%s", out)
	}
}

// TestTips names the tab, the status item or the find widget's button under
// the pointer, and its key, in a box once the pointer has rested tipDelay, and
// takes the box down at tipLinger. A key or a click puts it away; moving on
// shows the next one at once, and the wake for it goes out before the last
// tip's time is up.
func TestTips(t *testing.T) {
	m := gitModel(t)
	tip := func(text string) bool { return strings.Contains(ansi.Strip(m.View().Content), "│ "+text+" │") }
	rest := func(x, y int) {
		m.Update(tea.MouseMotionMsg{X: x, Y: y})
		elapse(m, tipDelay)
	}
	files, sessions := viewTip(viewFiles), viewTip(viewAgents)

	m.setWidth(sideW)

	x := sideTab(m, viewFiles)

	m.Update(tea.MouseMotionMsg{X: x, Y: 0})

	if tip(files) {
		t.Fatal("the tip waits for the pointer to rest")
	}

	rest(x, 0)

	if out := checkWidths(t, m); !tip(files) {
		t.Fatalf("no tip on Files' tab:\n%s", out)
	}

	m.mouseAt = time.Now().Add(-tipLinger)

	if tip(files) {
		t.Fatal("the tip goes after tipLinger")
	}

	m.tipDue, m.mouseAt = time.Time{}, time.Now()
	if m.tipLater() == nil || m.tipLater() != nil {
		t.Fatal("a pointer that moved wakes View once")
	}

	m.tipDue = time.Now().Add(tipLinger)
	if m.tipLater() == nil {
		t.Fatal("moving on wakes View before the last tip's time is up")
	}

	m.tipDue, m.mouseAt = time.Time{}, time.Now().Add(-tipLinger)
	if m.tipLater() != nil {
		t.Fatal("past tipLinger nothing is left to wake for")
	}

	// A key puts a tip away; moving on from it shows the next one at once.
	rest(x, 0)

	if !tip(files) {
		t.Fatal("no tip after resting again")
	}

	press(m, "j")

	if tip(files) {
		t.Fatal("a key puts the tip away")
	}

	m.Update(tea.MouseMotionMsg{X: sideTab(m, viewAgents), Y: 0})

	if out := checkWidths(t, m); !tip(sessions) {
		t.Fatalf("the next tip waits:\n%s", out)
	}

	rest(1, m.h-1)

	if out := checkWidths(t, m); !tip("Open Project…") {
		t.Fatalf("no tip on the status row's project:\n%s", out)
	}

	rest(sideTab(m, viewFiles), 0)
	click(m, sideTab(m, viewFiles), 0, tea.MouseLeft)
	elapse(m, tipDelay)

	if tip(files) {
		t.Fatal("a click puts the tip away, its release too")
	}

	fire(m, m.openFile(filepath.Join(m.ws, "src", "deep", "x.go"), false))

	m.focus = onMain
	press(m, "ctrl+f")
	checkWidths(t, m)

	x0, bw, ok := m.pv.findRect(m)
	_, fa := m.pv.findActs(bw)
	rest(m.mainX()+x0+fa[0].x, m.mainY()+1)

	if out := checkWidths(t, m); !ok || !tip("Match Case  alt+c") {
		t.Fatalf("no tip on the find widget's match case:\n%s", out)
	}
}

// TestChangesDiscardAndStage: d asks before it throws anything away, on the
// group or on a file; the untracked files left alone are deleted, and U stages
// them.
func TestChangesDiscardAndStage(t *testing.T) {
	m := gitModel(t)
	root := m.ws

	m.scm.sel = scmRowAt(m, rowSection, secChanges, "")
	press(m, "d")

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "Discard all changes") {
		t.Fatalf("d on Changes asks first: %+v", m.modal)
	}

	m.modal = nil
	m.scm.sel = scmRowAt(m, rowFile, secChanges, "a/b.go")
	press(m, "d")

	if m.modal == nil || m.modal.title != "Discard changes in a/b.go?" {
		t.Fatalf("d on a file: %+v", m.modal)
	}

	m.modal = nil
	press(m, "U")

	if m.scm.busy != "staging" {
		t.Fatalf("U stages untracked files: busy=%q", m.scm.busy)
	}

	// With only untracked files left, d on the group deletes them, asking
	// first: they are in no commit.
	m.scm.busy = ""

	mustWrite(t, filepath.Join(root, "a", "c.go"), "package a\n")
	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: {Branch: "main", Changes: []git.Entry{{Path: "a/c.go", Letter: 'U'}}}}})
	m.scm.sel = scmRowAt(m, rowSection, secChanges, "")
	press(m, "d")

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "Delete the untracked file a/c.go?") || m.modal.items[0].label != "Delete File" {
		t.Fatalf("d on untracked files asks first: %+v", m.modal)
	}

	fire(m, m.modal.choose(m, 0))

	if _, err := os.Stat(filepath.Join(root, "a", "c.go")); !os.IsNotExist(err) {
		t.Fatalf("Delete File deletes it: %v", err)
	}
}

// TestDiscardFolder: d on a folder in Changes asks first and puts back every
// tracked file under it.
func TestDiscardFolder(t *testing.T) {
	m := gitModel(t)
	mustInit(t, m.ws)

	mustWrite(t, filepath.Join(m.ws, "a", "b.go"), "package a\n")
	mustGit(t, m.ws, "add", "-A")
	mustGit(t, m.ws, "commit", "-qm", "init")
	mustWrite(t, filepath.Join(m.ws, "a", "b.go"), "package b\n")

	m.scm.sel = slices.IndexFunc(m.scm.rows, func(r scmRow) bool { return r.kind == rowDir && r.title == secChanges && r.path == "a" })
	press(m, "d")

	if m.modal == nil || m.modal.title != "Discard changes in a?" {
		t.Fatalf("d on a folder: %+v", m.modal)
	}

	fire(m, m.modal.choose(m, 0))

	if got := mustRead(t, filepath.Join(m.ws, "a", "b.go")); got != "package a\n" {
		t.Fatalf("Discard puts the folder back: %q", got)
	}

	// The heading's menu does the same to everything under it.
	mustWrite(t, filepath.Join(m.ws, "a", "b.go"), "package c\n")
	m.scm.sel = slices.IndexFunc(m.scm.rows, func(r scmRow) bool { return r.kind == rowSection && r.title == secChanges })
	press(m, "m")
	choose(t, m, "Discard All Changes…")
	fire(m, m.modal.choose(m, 0))

	if got := mustRead(t, filepath.Join(m.ws, "a", "b.go")); got != "package a\n" {
		t.Fatalf("Discard All Changes leaves %q", got)
	}
}

// TestDiscardLeavesRepositories: d on Changes with an agent's worktree among
// the untracked files deletes the files alone, and on the worktree says why not.
func TestDiscardLeavesRepositories(t *testing.T) {
	m := commitModel(t)
	work, stray := filepath.Join(m.ws, "a-wt", "work.txt"), filepath.Join(m.ws, "stray.txt")

	mustGit(t, m.ws, "worktree", "add", "-q", "-b", "agent", filepath.Dir(work))
	mustWrite(t, work, "not committed\n")
	mustWrite(t, stray, "x\n")
	m.Update(gitRefresh(t, m))

	on := func(at func(r scmRow) bool) {
		t.Helper()

		if m.scm.sel = slices.IndexFunc(m.scm.rows, at); m.scm.sel < 0 {
			t.Fatalf("no such row in %+v", m.scm.rows)
		}

		pressFire(m, "d")
	}

	on(func(r scmRow) bool { return r.entry.Path == "a-wt/" })

	if m.modal != nil || !strings.Contains(m.msg, "repository of its own") {
		t.Fatalf("on the worktree: asks %v, says %q", m.modal != nil, m.msg)
	}

	on(func(r scmRow) bool { return r.kind == rowSection && r.title == secChanges })
	fire(m, m.modal.choose(m, 0))

	if _, err := os.Stat(stray); !os.IsNotExist(err) || mustRead(t, work) != "not committed\n" {
		t.Fatalf("the stray file: %v; the worktree's reads %q", err, mustRead(t, work))
	}
}

// TestDeleteAsksThenReplaced keeps a repository an agent made at the path of
// the file the open question is about, and says why.
func TestDeleteAsksThenReplaced(t *testing.T) {
	m := commitModel(t)
	stray := filepath.Join(m.ws, "stray")
	work := filepath.Join(stray, "work.txt")

	mustWrite(t, stray, "x\n")
	m.Update(gitRefresh(t, m))
	m.scm.sel = slices.IndexFunc(m.scm.rows, func(r scmRow) bool { return r.entry.Path == "stray" })
	press(m, "d")

	if err := os.Remove(stray); err != nil {
		t.Fatal(err)
	}

	mustWrite(t, work, "not pushed\n")
	mustGit(t, stray, "init", "-q")
	fire(m, m.modal.choose(m, 0))

	if _, err := os.Stat(work); err != nil || !m.msgErr {
		t.Fatalf("the new repository: %v; says %q", err, m.msg)
	}
}

func TestSplitDiff(t *testing.T) {
	_, _, meta, _ := render(pvDiff, "src/app.ts", sampleDiff, true)
	if got := splitRows(meta); !slices.Equal(got, []splitRow{{l: 0, r: 0}, {l: 1, r: 2}, {l: -1, r: 3}, {l: 4, r: 4}}) {
		t.Fatalf("split rows = %+v", got)
	}

	m := diffModel(t, 130, 20)
	if m.pv.split(m) {
		t.Fatal("diffs start inline")
	}

	press(m, "s")

	if m.st.Settings.DiffView != "split" || !m.pv.split(m) {
		t.Fatal("s shows the diff side by side")
	}

	out := strings.Split(checkWidths(t, m), "\n")

	c, lw, top := m.mainX(), (m.pvW()-1)/2, m.mainY()
	if l, r := ansi.Cut(out[top+1], c, c+lw), ansi.Cut(out[top+1], c+lw+1, m.w); !strings.HasPrefix(l, " 2 - console.log(\"scm-playground") || !strings.HasPrefix(r, " 2 + console.log(\"scm oh yeah") {
		t.Fatalf("paired row:\n%q\n%q", l, r)
	}

	if l, r := ansi.Cut(out[top+2], c, c+lw), ansi.Cut(out[top+2], c+lw+1, m.w); strings.TrimSpace(l) != "" || !strings.HasPrefix(r, " 3 + // TODO") {
		t.Fatalf("addition without a deletion:\n%q\n%q", l, r)
	}

	if m.View().Cursor != nil {
		t.Fatal("the side-by-side view has no text cursor")
	}

	if !strings.Contains(out[len(out)-1], "s inline") {
		t.Fatalf("status row: %s", out[len(out)-1])
	}

	// A narrow main area falls back to inline and keeps the setting.
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 20})

	if m.pv.split(m) || !strings.Contains(checkWidths(t, m), " 2    - console.log") {
		t.Fatal("narrow main area shows the diff inline")
	}

	m.Update(tea.WindowSizeMsg{Width: 130, Height: 20})
	press(m, "s")

	if m.st.Settings.DiffView != "inline" {
		t.Fatalf("s again: diff_view = %q", m.st.Settings.DiffView)
	}
}

func TestMenuHover(t *testing.T) {
	m := testModel(t)
	none := func(*Model) tea.Cmd { return nil }
	m.modal = newMenu("Settings", -1, 0, heading("Appearance"), item{label: "Theme", run: none}, item{label: "Icons", run: none},
		item{}, heading("Hotkeys"), item{label: "Keys", run: none})
	x, y, _, _, _ := m.modal.rect(m)
	y += m.modal.head() // the rows over the list
	icons := slices.IndexFunc(m.modal.disp, func(it item) bool { return it.label == "Icons" })
	m.Update(tea.MouseMotionMsg{X: x + 3, Y: y + icons})

	if m.modal.l.sel != icons {
		t.Fatalf("hover selects the row under the mouse: sel=%d want %d", m.modal.l.sel, icons)
	}

	heading := slices.IndexFunc(m.modal.disp, func(it item) bool { return strings.Contains(it.label, "Hotkeys") })
	m.Update(tea.MouseMotionMsg{X: x + 3, Y: y + heading})

	if m.modal.l.sel != icons {
		t.Fatal("hovering a heading keeps the selection")
	}
}

func TestDiffLineMenu(t *testing.T) {
	m := diffModel(t, 100, 20)
	press(m, "down", "shift+down") // the deletion, up to column 0 of the next line

	if dels, adds := m.pv.changedLines(m); !maps.Equal(dels, map[int]bool{2: true}) || len(adds) != 0 {
		t.Fatalf("one line: dels=%v adds=%v", dels, adds)
	}

	press(m, "shift+down", "shift+end")

	if dels, adds := m.pv.changedLines(m); !maps.Equal(dels, map[int]bool{2: true}) || !maps.Equal(adds, map[int]bool{2: true, 3: true}) {
		t.Fatalf("three lines: dels=%v adds=%v", dels, adds)
	}
	// A right click inside the selection keeps it and opens the menu, its
	// groups apart.
	click(m, m.mainX()+m.pv.gutter()+2, m.mainY()+1, tea.MouseRight)

	if m.modal == nil || m.pv.anchor == nil || !slices.Equal(labels(m), []string{
		"Stage Selected Ranges", "Revert Selected Ranges…", "", "Write Note…", "", "Copy", "", "Select All", "", "Find", "Go to Line…",
		"", "Open File at This Line", "Toggle Collapse Unchanged Regions", "Edit in $EDITOR",
	}) {
		t.Fatalf("menu = %v, selection kept = %v", m.modal, m.pv.anchor != nil)
	}

	press(m, "down", "enter")

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "Revert the selected changes") {
		t.Fatalf("revert asks first: %+v", m.modal)
	}

	m.modal = nil
	m.pv.entry.Staged = true
	m.pv.menu(m, 0, 0)

	if labels(m)[0] != "Unstage Selected Ranges" {
		t.Fatalf("staged diff menu = %v", labels(m))
	}

	m.pv.entry = git.Entry{Path: "new.ts", Letter: 'U'}
	m.pv.menu(m, 0, 0)

	if labels(m)[0] != "Write Note…" || slices.Contains(labels(m), "Stage Selected Ranges") {
		t.Fatalf("untracked files have no stage/revert actions: %v", labels(m))
	}
}

func TestNerdFamily(t *testing.T) {
	for fam, want := range map[string]bool{"JetBrains Mono": false, "JetBrainsMono Nerd Font": true, "JetBrainsMono NFM": true, "Hack": false} {
		if nerdFamily(fam) != want {
			t.Errorf("nerdFamily(%q) = %v", fam, !want)
		}
	}
}

// choose picks a menu row by its label.
func choose(t *testing.T, m *Model, label string) {
	t.Helper()

	i := slices.IndexFunc(m.modal.disp, func(it item) bool { return it.label == label })
	if i < 0 {
		t.Fatalf("menu lacks %q: %+v", label, m.modal.disp)
	}

	m.modal.choose(m, i)
}

// TestGitSticky keeps the message box and the header of the top rows' group in
// place while the changes scroll under them.
func TestGitSticky(t *testing.T) {
	m := testModelSized(t, 100, 40)
	root := m.ws

	var staged, changes []git.Entry
	for i := range 15 {
		staged = append(staged, git.Entry{Path: fmt.Sprintf("s%02d.go", i), Letter: 'M'})
	}

	for i := range 40 {
		changes = append(changes, git.Entry{Path: fmt.Sprintf("c%02d.go", i), Letter: 'M'})
	}

	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: {Branch: "main", Staged: staged, Changes: changes}}})
	press(m, "ctrl+shift+g")
	// Rows: 0 message, 1 its button, 2 gap; 3 Staged, 4-18 staged files; 19 gap,
	// 20 Changes, 21-60 changes.
	if m.scm.rows[3].kind != rowSection || m.scm.rows[20].title != secChanges {
		t.Fatalf("rows: %v", rowTexts(&m.scm))
	}

	top, rc := m.bodyTop(viewGit), m.sideRect()

	ch := m.scm.paneH(m)
	if ch < 16 {
		t.Fatalf("changes pane of %d rows is too short for the test", ch)
	}

	raw := func(y int) string { // row y of the panel, colors and all
		t.Helper()
		checkWidths(t, m)

		return ansi.Cut(strings.Split(m.View().Content, "\n")[top+y], rc.x, rc.x+rc.w)
	}

	line := func(y int) string { return ansi.Strip(raw(y)) }
	if p := m.scm.pinned(0, ch); p != nil || !strings.Contains(line(4), "s00.go") {
		t.Fatalf("unscrolled: pinned %v, row 4 %q", p, line(4))
	}
	// The scrollbar runs beside the files, not beside the message box.
	slider := func(y int) bool {
		return strings.Contains(raw(y), fgParams(pal.sliderBg))
	}
	bar := func() {
		t.Helper()

		for y := range 4 {
			if slider(y) {
				t.Fatalf("top %d: scrollbar beside row %d %q", m.scm.top, y, line(y))
			}
		}

		for y := 4; y < ch; y++ {
			if slider(y) {
				return
			}
		}

		t.Fatalf("top %d: no scrollbar beside the files", m.scm.top)
	}
	bar()
	// A wheel step hides three files under the sticky rows, nothing else moves.
	m.Update(tea.MouseWheelMsg{X: 5, Y: top + 5, Button: tea.MouseWheelDown})

	if m.scm.top != 3 || !strings.Contains(line(0), "Message") || !strings.Contains(line(3), "Staged") || !strings.Contains(line(4), "s03.go") {
		t.Fatalf("scrolled 3: top %d\n%q\n%q\n%q", m.scm.top, line(0), line(3), line(4))
	}
	// The next section header scrolls up to the sticky line, then takes it.
	m.scm.top = 16

	if !strings.Contains(line(3), "Staged") || !strings.Contains(line(4), "Changes") {
		t.Fatalf("top 16: %q / %q", line(3), line(4))
	}

	m.scm.top = 17

	if l := line(3); !strings.Contains(l, "Changes") || strings.Contains(l, "Staged") || !strings.Contains(line(4), "c00.go") {
		t.Fatalf("top 17: %q / %q", l, line(4))
	}

	bar()
	// With no scrollbar beside it, the message box keeps the same margin on
	// both sides.
	if l := line(0); ansi.Cut(l, 0, msgText) != "  " || ansi.Cut(l, rc.w-msgText, rc.w) != "  " {
		t.Fatalf("message box margins in %q", l)
	}
	// The sticky rows answer clicks as themselves: the message box takes the
	// keyboard, the section header folds its section.
	click(m, 10, top, tea.MouseLeft)

	if !m.scm.input.Focused() || m.scm.top != 17 {
		t.Fatalf("sticky message box: focused=%v top=%d", m.scm.input.Focused(), m.scm.top)
	}

	m.scm.input.Blur()
	m.side, m.focus = viewGit, onSide
	// ↑ onto a row under the sticky ones scrolls it out from under them.
	m.scm.sel = 21
	press(m, "up")

	if m.scm.sel != 20 || m.scm.top != 17 {
		t.Fatalf("up onto the sticky header: sel %d top %d", m.scm.sel, m.scm.top)
	}

	press(m, "up")

	if m.scm.sel != 18 || m.scm.under(18, m.scm.top, ch) || !strings.Contains(line(18-m.scm.top), "s14.go") {
		t.Fatalf("up under the sticky rows: sel %d top %d", m.scm.sel, m.scm.top)
	}

	m.scm.sel = -1
	m.scm.top = 17
	click(m, 3, top+3, tea.MouseLeft)

	if !m.scm.closed[sectionKey(root, secChanges)] {
		t.Fatal("a click on the sticky header folds Changes")
	}
	// A pane too short for them just scrolls.
	if p := m.scm.pinned(17, 5); p != nil {
		t.Fatalf("short pane pins %v", p)
	}
}

// TestGitStickyFolder keeps the folder the first shown change is in under the
// sticky header: a click there folds it into view, and the scrollbar, which runs
// beside it, stays where it is.
func TestGitStickyFolder(t *testing.T) {
	m := testModelSized(t, 100, 40)
	root := m.ws

	var changes []git.Entry

	for _, dir := range []string{"a", "b"} {
		for i := range 30 {
			changes = append(changes, git.Entry{Path: fmt.Sprintf("%s/%s%02d.go", dir, dir, i), Letter: 'M'})
		}
	}

	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: {Branch: "main", Changes: changes}}})
	press(m, "ctrl+shift+g")

	h := m.scm.paneH(m)
	dir := func(name string) int {
		return slices.IndexFunc(m.scm.rows, func(r scmRow) bool { return r.kind == rowDir && r.path == name })
	}
	a, b := dir("a"), dir("b")

	const head = 4 // the message box, its button, the blank under it and the header stick over a folder

	if a < head || b < a {
		t.Fatalf("folders at %d and %d: %v", a, b, rowTexts(&m.scm))
	}

	for _, c := range []struct{ top, want int }{
		{a - head, -1},    // a itself is the first row, under the header itself
		{a - head + 1, a}, // a00 is
		{b - head - 1, a}, // a29 is
		{b - head, b},     // b itself is, on the line it is on
		{b - head + 1, b},
	} {
		got := -1
		if p := m.scm.pinned(c.top, h); len(p) > head {
			got = p[head]
		}

		if got != c.want {
			t.Errorf("top %d: folder %d sticks, want %d", c.top, got, c.want)
		}

		if m.scm.top = c.top; c.want >= 0 && m.scm.skip(h) != head {
			t.Errorf("top %d: the scrollbar starts at row %d, want %d", c.top, m.scm.skip(h), head)
		}
	}

	m.scm.top = b - head + 5
	checkWidths(t, m)

	line := func(y int) string { return ansi.Strip(m.scm.lines(m, 40, h)[y]) }
	if !strings.Contains(line(head), " b") || strings.Contains(line(head), ".go") {
		t.Fatalf("b sticks under the header: %q", line(head))
	}

	click(m, m.sideRect().x+6, m.bodyTop(viewGit)+head, tea.MouseLeft)

	if !m.scm.closed[sectionKey(root, secChanges)+"/b"] || m.scm.sel != b || m.scm.top > b || m.scm.under(b, m.scm.top, h) {
		t.Fatalf("a click folds b into view: sel %d of %d, top %d", m.scm.sel, b, m.scm.top)
	}
}

// TestMergeChanges is VS Code's Merge Changes group: conflicted files above
// the staged ones, stage-only, a question before staging a file that still
// holds markers, and a message box that offers to continue.
func TestMergeChanges(t *testing.T) {
	m := testModelSized(t, 100, 40)
	root := m.ws
	mustWrite(t, filepath.Join(root, "a.go"), "x\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> feat\n")
	mustWrite(t, filepath.Join(root, "ok.go"), "resolved\n")

	st := git.Status{
		Branch: "main", Op: "merge",
		Conflicts: []git.Entry{{Path: "a.go", Letter: '!', XY: "UU"}, {Path: "ok.go", Letter: '!', XY: "UU"}, {Path: "lib/gone.go", Letter: '!', XY: "UD"}},
		Staged:    []git.Entry{{Path: "s.go", Letter: 'M', Staged: true}},
		Changes:   []git.Entry{{Path: "c.go", Letter: 'M'}},
	}
	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: st}})
	press(m, "ctrl+shift+g")

	if got := rowTexts(&m.scm); !slices.Equal(got, []string{"Conflicts:3", "lib", "gone.go", "a.go", "ok.go", "Staged:1", "s.go", "Changes:1", "c.go"}) {
		t.Fatalf("rows = %q", got)
	}

	out := checkWidths(t, m)
	for _, want := range []string{"Message, ⏎ continues", "main*!"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}

	if !hasCommand(m, "git.stageAllConflicts") {
		t.Fatal("Stage All Conflicts is a command")
	}

	// No discard on a conflicted file or its group.
	f := scmRowAt(m, rowFile, secConflicts, "a.go")
	for _, i := range []int{scmRowAt(m, rowSection, secConflicts, ""), f} {
		m.scm.sel = i
		press(m, "m")

		if m.modal == nil || slices.ContainsFunc(labels(m), func(l string) bool { return strings.HasPrefix(l, "Discard") }) {
			t.Fatalf("menu of row %d: %+v", i, m.modal)
		}

		m.modal = nil
		press(m, "d")

		if m.modal != nil {
			t.Fatalf("d on a conflict: %+v", m.modal)
		}
	}

	run := func(cmd tea.Cmd) {
		if cmd == nil {
			t.Fatal("no command")
		}

		m.Update(cmd())
	}

	// Commit refuses while the group has entries.
	m.scm.sel = f
	m.scm.input.SetValue("merge feat")
	_, cmd := m.Update(keyMsg("C"))
	run(cmd)

	if m.scm.busy != "" || m.msg != "resolve the merge conflicts first" {
		t.Fatalf("commit with conflicts: busy=%q msg=%q", m.scm.busy, m.msg)
	}

	// ⏎ on a file with markers asks; without them it stages right away.
	_, cmd = m.Update(keyMsg("enter"))
	run(cmd)

	if m.modal == nil || m.modal.title != "Stage a.go with merge conflicts?" {
		t.Fatalf("⏎ on an unresolved file: %+v", m.modal)
	}

	m.modal = nil
	m.scm.sel = scmRowAt(m, rowFile, secConflicts, "ok.go")
	_, cmd = m.Update(keyMsg("enter"))
	run(cmd)

	if m.modal != nil || m.scm.busy != "staging" {
		t.Fatalf("⏎ on a resolved file stages: modal=%+v busy=%q", m.modal, m.scm.busy)
	}

	m.scm.busy = ""

	// A deletion conflict asks which side to keep.
	m.scm.sel = scmRowAt(m, rowFile, secConflicts, "lib/gone.go")
	press(m, "enter")

	if m.modal == nil || !strings.Contains(m.modal.title, "deleted by them and modified by us") || m.modal.items[0].label != "Keep Our Version" {
		t.Fatalf("⏎ on a deletion conflict: %+v", m.modal)
	}

	m.modal = nil

	// Stage All Conflicts counts the files that still hold markers.
	run(m.scm.stageConflicts(m, root, ""))

	if m.modal == nil || m.modal.title != "Stage a.go with merge conflicts?" {
		t.Fatalf("stage all conflicts: %+v", m.modal)
	}

	m.modal = nil

	// Once the group is empty the message box still offers to continue.
	m.scm.input.SetValue("")

	st.Conflicts = nil
	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: st}})

	if out := checkWidths(t, m); !strings.Contains(out, "Message, ⏎ continues") {
		t.Fatalf("continue stays while the merge is open:\n%s", out)
	}

	// An empty message box has nothing to commit without git's message …
	_, cmd = m.Update(keyMsg("C"))
	run(cmd)

	if m.scm.busy != "" || m.msg != "commit message is empty" {
		t.Fatalf("continue without a message: busy=%q msg=%q", m.scm.busy, m.msg)
	}

	m.scm.input.Blur()

	// … and with it shows that message and commits it, as VS Code does.
	st.MergeMsg = "Merge branch 'develop' of example.com:web/app into main\n\nbody"
	m.scm.onGit(m, gitMsg{ws: root, repos: []string{root}, status: map[string]git.Status{root: st}})

	if out := checkWidths(t, m); !strings.Contains(out, "Merge branch 'dev") || strings.Contains(out, "body") {
		t.Fatalf("the message box shows git's first line:\n%s", out)
	}

	press(m, "C")

	if m.scm.busy != "committing" {
		t.Fatalf("C continues the merge: busy=%q msg=%q", m.scm.busy, m.msg)
	}
}

// TestCommitMessageStays keeps what was typed for the next commit: over the
// message a commit took while its hooks ran, right before another worktree
// opened, and during a rebase, which has messages of its own.
func TestCommitMessageStays(t *testing.T) {
	m := testModelSized(t, 120, 40)
	root, other := m.ws, t.TempDir()
	m.wss = append(m.wss, proto.Workspace{Path: other, Project: root, Branch: "b"})

	show := func(op string) {
		st := git.Status{Branch: "main", Op: op, Staged: []git.Entry{{Path: "x", Letter: 'A', Staged: true}}}
		m.scm.onGit(m, gitMsg{ws: m.ws, repos: []string{m.ws}, status: map[string]git.Status{m.ws: st}})
	}
	done := func() { m.Update(scmMsg{root: root, text: "committed", clear: true}) }

	show("")
	press(m, "ctrl+shift+g", "c", "o", "n", "e", "enter", "c", " ", "t", "w", "o")
	done()

	if got := m.scm.input.Value(); got != "one two" {
		t.Fatalf("typed while the hooks ran, left %q", got)
	}

	press(m, "enter")
	done()

	if got := m.scm.input.Value(); got != "" {
		t.Fatalf("the committed message stays: %q", got)
	}

	press(m, "c", "a", "enter", "c", "backspace", "b")
	pressFire(m, "enter") // a second commit while the first runs

	if !strings.Contains(m.msg, "still committing") {
		t.Fatalf("a commit over a running one says %q", m.msg)
	}

	done()

	if got := m.scm.input.Value(); got != "b" {
		t.Fatalf("a message no commit took, left %q", got)
	}

	press(m, "enter")
	done()
	press(m, "c", "n", "e", "x", "t")
	m.switchWorkspace(other)
	show("")
	m.switchWorkspace(root)
	show("")

	if got := m.scm.input.Value(); got != "next" {
		t.Fatalf("back in the worktree the box has %q", got)
	}

	press(m, "c", "enter")
	m.switchWorkspace(other) // before the commit ends
	show("")
	done()

	if got := m.st.Drafts[root]; got != "" {
		t.Fatalf("the committed message comes back as a draft: %q", got)
	}

	m.switchWorkspace(root)
	show("rebase")
	press(m, "c", "m", "i", "n", "e", "enter")
	done()

	if got := m.scm.input.Value(); got != "mine" {
		t.Fatalf("after a rebase went on the box has %q", got)
	}
}

// TestRealCaret: a text box's caret is the terminal's cursor, standing on the
// cell the box scrolled to, and the drawn one is gone; a session's cursor
// takes the style its app asked for.
func TestRealCaret(t *testing.T) {
	m := testModel(t)
	m.modal = newPrompt("Rename", strings.Repeat("x", 200)+"ABCD", func(*Model, string) tea.Cmd { return nil })
	m.View()                                // the box learns its width when drawn
	press(m, "end", "left", "left", "left") // onto the B, the box scrolled to the end

	v := m.View()
	if strings.Contains(v.Content, caretMark) || slices.ContainsFunc(strings.Split(v.Content, "\n"), func(l string) bool { return realCaret(l) != l }) {
		t.Fatalf("the drawn caret is left:\n%q", v.Content)
	}

	y := slices.IndexFunc(strings.Split(ansi.Strip(v.Content), "\n"), func(l string) bool { return strings.Contains(l, "ABCD") })
	if y < 0 {
		t.Fatalf("the box does not show its end:\n%s", ansi.Strip(v.Content))
	}

	l, _, _ := strings.Cut(strings.Split(ansi.Strip(v.Content), "\n")[y], "ABCD")
	if x := ansi.StringWidth(l) + 1; v.Cursor == nil || v.Cursor.X != x || v.Cursor.Y != y {
		t.Fatalf("the cursor is on the B at %d,%d: %+v", x, y, v.Cursor)
	}

	m.modal = nil
	m.switchSession("s1")
	m.focus = onMain
	m.term = term{id: "s1", scr: proto.Screen{Lines: []string{"$ "}, CursorVisible: true, CursorStyle: 6}}

	if c := m.View().Cursor; c == nil || c.Shape != tea.CursorBar || c.Blink {
		t.Fatalf("the app's steady bar: %+v", c)
	}

	// A screen of the size the session had before the window shrank.
	m.term.scr.CursorY = m.mainH()
	if c := m.View().Cursor; c != nil {
		t.Fatalf("past the main area: %+v", c)
	}
}

// TestModalsTiny: a window with no room for a modal draws what there is of it.
func TestModalsTiny(t *testing.T) {
	m := testModel(t)

	for name, open := range map[string]func(){
		"dialog": func() {
			m.modal = newDialog("Quit pando?", item{label: "Quit", hint: "sessions run on"}, item{label: "Cancel"})
		},
		"menu":       func() { m.modal = newMenu("Files", 3, 1, item{label: "Open"}, item{sep: true}, item{label: "Delete"}) },
		"picker":     func() { m.modal = newPicker("Open Project", []item{{label: "one"}, {label: "two"}}) },
		"prompt":     func() { m.modal = newPrompt("Rename", "a_long_name", nil) },
		"quick open": func() { press(m, "ctrl+p") },
		"keys":       func() { press(m, "f1") },
	} {
		for h := 1; h < 9; h++ {
			for w := 1; w < 30; w++ {
				m.modal = nil
				m.Update(tea.WindowSizeMsg{Width: w, Height: h})
				open()

				if m.modal == nil {
					t.Fatalf("no %s", name)
				}

				m.View()
			}
		}
	}
}

// TestDefaultCursor: Bubble Tea's plain cursor reaches the terminal as its own
// (DECSCUSR 0); a style asked for passes untouched.
func TestDefaultCursor(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = f.Close() }()

	if _, err := (defaultCursor{f}).WriteString("\x1b[1 qa\x1b[6 q"); err != nil {
		t.Fatal(err)
	}

	if got := mustRead(t, f.Name()); got != "\x1b[0 qa\x1b[6 q" {
		t.Fatalf("wrote %q", got)
	}
}

// TestPlainRune: every rune plainRun takes for a cell of its own is one to
// both measures and breaks from its neighbours, whichever they are.
func TestPlainRune(t *testing.T) {
	for r := rune(0x80); r <= utf8.MaxRune; r++ {
		if !plainRune(r) {
			continue
		}

		s := string(r)
		if w, wc := ansi.StringWidth(s), ansi.WcWidth.StringWidth(s); w != 1 || wc != 1 {
			t.Fatalf("%U is %d cells, %d to wcwidth", r, w, wc)
		}

		for _, next := range []string{"a", "é", "각", "ᅡ", "😀", "🇸"} {
			if c, _ := ansi.FirstGraphemeCluster(s+next, ansi.GraphemeWidth); c != s {
				t.Fatalf("%U joins %q after it", r, next)
			}

			if c, _ := ansi.FirstGraphemeCluster(next+s, ansi.GraphemeWidth); c != next {
				t.Fatalf("%U joins %q before it", r, next)
			}
		}
	}
}

func FuzzStrWidth(f *testing.F) {
	for _, s := range []string{"a⚠️b", "1️⃣ x", "é \x1b[31mred\x1b[m", "👍🏽 👨‍💻", "\x1b]8;;https://x\x1b\\link\x1b]8;;\x1b\\", "\r\n\tč", "┌─│● ▏◽◾x\u0301 ─\u0301"} {
		f.Add(s)
	}

	// The fast path changes the cost, never the width.
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := strWidth(s), ansi.StringWidth(s); got != want {
			t.Fatalf("strWidth(%q) = %d, ansi.StringWidth %d", s, got, want)
		}
	})
}

// TestTickGitBacksOff leaves git alone on the tick for ten times what the
// last refresh took, so a slow worktree is not read again and again.
func TestTickGitBacksOff(t *testing.T) {
	m := testModel(t)
	m.Update(gitMsg{ws: m.ws, took: time.Hour})

	if m.tickGit() != nil {
		t.Fatal("an hour-long status: the next tick waits")
	}

	m.gitNext = time.Time{}

	if m.tickGit() == nil {
		t.Fatal("once due the tick refreshes")
	}
}

// TestStillEventKeepsFrame gives the last frame back after an event that
// only asks the daemon for what changed, and draws again after the answer.
func TestStillEventKeepsFrame(t *testing.T) {
	m := testModel(t)
	drainInputs(m)
	m.Update(focusSessionMsg("s1"))
	m.term.id, m.term.scr = "s1", proto.Screen{Lines: []string{"before"}}

	was := m.View().Content
	m.term.scr.Lines[0] = "unseen" // a frame drawn anew would show it

	m.Update(eventMsg{Kind: "screen", ID: "s1"})

	if m.View().Content != was {
		t.Fatal("a screen event draws the frame it had")
	}

	m.Update(screenMsg{"s1", proto.Screen{Lines: []string{"after"}}, nil, m.term.seq})

	if !strings.Contains(m.View().Content, "after") {
		t.Fatal("the screen it asked for is drawn")
	}
}

// A box over wide runes keeps every row the window's width: a rune its edge
// cuts in half leaves a blank cell, and a box wider than the room left is
// cut at the screen's edge.
func TestOverlayBoxWideRunes(t *testing.T) {
	m := testModelSized(t, 12, 6)
	box := []string{"[ab]", "[cd]"}

	for x := range 12 {
		lines := []string{"ａｂｃｄｅｆ", "aｂｃｄｅｆb"}
		m.overlayBox(lines, box, x, 0)

		for i, l := range lines {
			if w := ansi.StringWidth(l); w != 12 {
				t.Fatalf("box at %d, row %d: width %d: %q", x, i, w, ansi.Strip(l))
			}
		}
	}
}

// TestOverlayBoxAbove: a drag's label over the window's top edge, in one three
// rows high, shows what is on it.
func TestOverlayBoxAbove(t *testing.T) {
	m := testModelSized(t, 12, 3)
	lines := []string{strings.Repeat("a", 12)}
	m.overlayBox(lines, []string{"[up]", "[on]"}, 0, -1)

	if got := ansi.Strip(lines[0]); got != "[on]aaaaaaaa" {
		t.Fatalf("%q", got)
	}
}

// An editable file's context menu groups its items as VS Code's does, in a
// thin frame at the pointer; its Copy copies rather than types a y.
func TestEditorMenuGroups(t *testing.T) {
	m, _ := editorModel(t, "a.txt", "one\ntwo\n")
	m.pv.menu(m, 50, 5)

	want := []string{
		"Go to Symbol…", "", "Format Document", "Toggle Line Comment", "", "Undo", "Redo", "", "Cut", "Copy", "Paste",
		"", "Select All", "", "Find", "Replace", "Go to Line…", "", "Save File", "Save As…", "Edit in $EDITOR",
	}
	if got := labels(m); !slices.Equal(got, want) {
		t.Fatalf("menu %q", got)
	}

	if box, _, _ := m.modal.view(m); !strings.HasPrefix(ansi.Strip(box), "╭") {
		t.Fatalf("a context menu's frame is thin:\n%s", ansi.Strip(box))
	}

	choose(t, m, "Copy")

	if got := m.pv.buf.text(); got != "one\ntwo" {
		t.Fatalf("Copy typed: %q", got)
	}

	m.modal = nil
	runCommand(t, m, "editor.goToLine")

	checkWidths(t, m)

	if box, _, _ := m.modal.view(m); !strings.HasPrefix(ansi.Strip(box), "╭") {
		t.Fatalf("a picker's frame:\n%s", ansi.Strip(box))
	}
}

// typeText types s one key at a time.
func typeText(m *Model, s string) {
	for _, r := range s {
		press(m, string(r))
	}
}
