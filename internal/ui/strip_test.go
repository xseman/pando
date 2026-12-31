package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// markAt is the column of the drop mark in a top edge, -1 for none.
func markAt(line string) int {
	for i, r := range []rune(ansi.Strip(line)) {
		if r == '┃' {
			return i
		}
	}

	return -1
}

// TestMoveTab moves the focused strip's tab with ⌃⇧pgup ⌃⇧pgdn, wrapping
// at either end as herdr's move_tab_previous and move_tab_next do: the
// Terminal's shell with the keyboard in the panel, else the active editor.
func TestMoveTab(t *testing.T) {
	m := testModelSized(t, 120, 24)
	drainInputs(m)

	m.focus = onMain
	for _, f := range []string{"README.md", ".env"} {
		fire(m, m.openFile(filepath.Join(m.ws, f), false))
	}

	names := func() string {
		var out []string
		for _, e := range m.editors {
			out = append(out, filepath.Base(e.path))
		}

		return strings.Join(out, " ")
	}

	press(m, "ctrl+shift+pgdown")

	if got := names(); got != ".env README.md" || m.edIdx != 0 || !strings.HasSuffix(m.pv.path, ".env") {
		t.Fatalf("⌃⇧pgdn wraps the last editor to the front, still active: %s, edIdx %d", got, m.edIdx)
	}

	if e := m.st.Editors[m.ws]; e.Active != 0 || len(e.Open) != 2 {
		t.Fatalf("the new order is saved: %+v", e)
	}

	press(m, "ctrl+shift+pgup")

	if got := names(); got != "README.md .env" || m.edIdx != 1 {
		t.Fatalf("⌃⇧pgup wraps the first editor to the end: %s, edIdx %d", got, m.edIdx)
	}

	if !slices.ContainsFunc(m.commands(), func(it item) bool { return commandID(it.label) == "view.moveTabLeft" }) {
		t.Fatal("Move Tab Left is a command [keys] can bind")
	}

	shell := func(id string) proto.Session {
		s := termSession(m.ws, id)
		s.Parent = "s1"

		return s
	}

	m.Update(sessionsMsg{m.sessions[0], shell("p1"), shell("p2")})
	m.Update(focusSessionMsg("s1"))

	ids := func(ss []proto.Session) string {
		var out []string
		for _, s := range ss {
			out = append(out, s.ID)
		}

		return strings.Join(out, " ")
	}

	m.tv.id = "p1"
	m.st.TermH = 8
	m.setTermOpen(true)
	m.focus = onPanel
	press(m, "ctrl+shift+pgdown")

	if got := ids(m.termSessions()); got != "p2 p1" || m.tv.id != "p1" {
		t.Fatalf("⌃⇧pgdn in the Terminal moves its shell: %s, showing %s", got, m.tv.id)
	}
}

// TestDragEditorTab drags an editor along the strip as herdr drags a tab:
// the strip stays put and marks where it would land, the release moves it
// there, and a release off the editor area leaves it.
func TestDragEditorTab(t *testing.T) {
	m := testModelSized(t, 120, 24)
	drainInputs(m)

	m.focus = onMain
	mustWrite(t, filepath.Join(m.ws, "a-much-longer-name.txt"), "x\n")

	for _, f := range []string{"README.md", ".env", "a-much-longer-name.txt"} {
		fire(m, m.openFile(filepath.Join(m.ws, f), false))
	}

	names := func() string {
		var out []string
		for _, e := range m.editors {
			out = append(out, filepath.Base(e.path))
		}

		return strings.Join(out, " ")
	}

	tabs := m.editorTabs()
	x0, y := m.stripX(), m.stripY()
	m.Update(tea.MouseClickMsg{X: x0 + tabs[1].x + 1, Y: y, Button: tea.MouseLeft}) // .env

	if m.drag == nil || m.drag.kind != dragStrip || m.edIdx != 1 || markAt(topEdge(m)) >= 0 {
		t.Fatalf("a press on a tab shows it and picks it up, unmarked: drag %+v, edIdx %d", m.drag, m.edIdx)
	}

	// The right half of the last tab: the slot after it.
	end := x0 + tabs[2].x + tabs[2].w - 2
	m.Update(tea.MouseMotionMsg{X: end, Y: y, Button: tea.MouseLeft})

	if got := names(); got != "README.md .env a-much-longer-name.txt" || m.drag.slot != 3 {
		t.Fatalf("the strip stays put while the tab is held: %s, slot %d", got, m.drag.slot)
	}

	checkWidths(t, m)

	// Errorf, so that where the tab goes is still checked without a mark.
	if got, want := markAt(topEdge(m)), firstTab+tabs[2].x+tabs[2].w; got != want {
		t.Errorf("the mark sits in the frame's line after the last tab: %d, want %d", got, want)
	}

	_, cmd := m.Update(tea.MouseReleaseMsg{X: end, Y: y, Button: tea.MouseLeft})
	if got := names(); got != "README.md a-much-longer-name.txt .env" || m.edIdx != 2 || cmd == nil || m.drag != nil {
		t.Fatalf("the release moves it to the end and saves: %s, edIdx %d, cmd %v", got, m.edIdx, cmd != nil)
	}

	if m.st.Editors[m.ws].Active != 2 || markAt(topEdge(m)) >= 0 {
		t.Fatalf("the saved strip keeps it active, the mark is gone: %+v", m.st.Editors[m.ws])
	}

	// The left half of the first tab: before it. Let go off the editor area, nothing moves.
	tabs = m.editorTabs()
	m.Update(tea.MouseClickMsg{X: x0 + tabs[2].x + 1, Y: y, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: x0 + tabs[0].x + 1, Y: y, Button: tea.MouseLeft})

	if m.drag.slot != 0 {
		t.Fatalf("the slot before the first tab: %d", m.drag.slot)
	}

	if got, want := markAt(topEdge(m)), firstTab-tabGap; got != want {
		t.Errorf("the mark sits in the frame's line before the first tab: %d, want %d", got, want)
	}

	m.Update(tea.MouseReleaseMsg{X: m.sideRect().x + 1, Y: 5, Button: tea.MouseLeft})

	if got := names(); got != "README.md a-much-longer-name.txt .env" || m.drag != nil || m.grid.g == nil {
		t.Fatalf("a release off the editor area drops nothing: %s", got)
	}

	click(m, x0+m.editorTabs()[0].x+1, y, tea.MouseLeft)

	if m.drag != nil || m.edIdx != 0 || names() != "README.md a-much-longer-name.txt .env" {
		t.Fatalf("a click that never moved only activates: drag %+v, %s", m.drag, names())
	}
}

// TestScrollTabs: a strip with more tabs than room scrolls by the wheel and by
// its arrows, the tab in front staying in front, out of sight or not, until a
// tab is brought to the front. An arrow with nothing more its way is blank and
// takes its clicks, or a double one there would show the welcome screen.
func TestScrollTabs(t *testing.T) {
	m := testModelSized(t, 100, 24)
	drainInputs(m)

	m.focus = onMain

	for i := range 9 {
		name := fmt.Sprintf("file-%d.txt", i)
		mustWrite(t, filepath.Join(m.ws, name), "x\n")
		fire(m, m.openFile(filepath.Join(m.ws, name), false))
	}

	shown := func() (first, last int) {
		checkWidths(t, m)

		tabs := m.stripTabs(stripEditor)

		return tabs[0].i, tabs[len(tabs)-1].i
	}
	arrows := func() string {
		tabs := m.editorTabs()
		return tabs[0].id + " " + tabs[len(tabs)-1].id
	}
	_, room := m.stripRoom()
	y, left, right := m.stripY(), m.stripX()+1, m.stripX()+room-2

	first, last := shown()
	if first == 0 || last != 8 || arrows() != "prev idle" {
		t.Fatalf("the last file opened is in sight at the end: %d to %d, %s", first, last, arrows())
	}

	m.Update(tea.MouseWheelMsg{X: left + 10, Y: y, Button: tea.MouseWheelUp})

	if got, _ := shown(); got != first-1 || m.edIdx != 8 {
		t.Fatalf("the wheel scrolls a tab: from %d, want %d, editor %d in front", got, first-1, m.edIdx)
	}

	for range first - 1 {
		click(m, left, y, tea.MouseLeft)
	}

	m.Update(tea.MouseWheelMsg{X: left + 10, Y: y, Button: tea.MouseWheelUp})

	if tabs := m.editorTabs(); tabs[0].x != 0 {
		t.Fatalf("at the start no place is kept for ◀: %+v", tabs[0])
	}

	if got, end := shown(); got != 0 || end == 8 || m.editorTabs()[len(m.editorTabs())-1].id != nextTabs || m.edIdx != 8 || !m.showsPreview() {
		t.Fatalf("◀ scrolls to the start and no further: %d to %d, %s, editor %d in front", got, end, arrows(), m.edIdx)
	}

	if edge := ansi.Strip(topEdge(m)); strings.Contains(edge, "◀") || !strings.Contains(edge, "▶") {
		t.Fatalf("the arrows at the start: %q", edge)
	}

	click(m, right, y, tea.MouseLeft)

	if got, _ := shown(); got != 1 || m.edIdx != 8 {
		t.Fatalf("▶ scrolls a tab on: from %d, editor %d in front", got, m.edIdx)
	}

	tab := m.stripTabs(stripEditor)[0]
	click(m, m.stripX()+tab.x+1, y, tea.MouseLeft)

	if got, _ := shown(); got != 1 || m.edIdx != 1 {
		t.Fatalf("a tab clicked shows where it is: from %d, editor %d in front", got, m.edIdx)
	}

	for range 12 {
		m.Update(tea.MouseWheelMsg{X: left + 10, Y: y, Button: tea.MouseWheelDown})
	}

	if got, end := shown(); got != first || end != 8 || arrows() != "prev idle" {
		t.Fatalf("the wheel stops at the last tab: %d to %d, %s", got, end, arrows())
	}

	fire(m, m.openFile(filepath.Join(m.ws, "file-1.txt"), false)) // in front already

	if got, _ := shown(); got != 1 {
		t.Fatalf("opened again, the tab in front comes into sight: from %d", got)
	}

	for range 12 {
		m.Update(tea.MouseWheelMsg{X: left + 10, Y: y, Button: tea.MouseWheelDown})
	}

	press(m, "ctrl+shift+pgup")

	if got, _ := shown(); got != 0 || m.edIdx != 0 {
		t.Fatalf("moved by a key out of sight, it comes into sight: from %d, editor %d in front", got, m.edIdx)
	}
}

// TestWideTabIsCut: a file whose name is wider than the strip has its tab all
// the same, the name cut, in front and with its ✕.
func TestWideTabIsCut(t *testing.T) {
	m := testModelSized(t, 80, 24)
	drainInputs(m)

	long := "session_handler_benchmark_of_every_store_test.go"
	mustWrite(t, filepath.Join(m.ws, long), "package web\n")

	m.focus = onMain
	for _, f := range []string{"README.md", long} {
		fire(m, m.openFile(filepath.Join(m.ws, f), false))
	}

	if out := topEdge(m); !strings.Contains(out, " session_handler") || !strings.Contains(out, "… ✕ ") {
		t.Fatalf("no tab for the file in front: %q", out)
	}

	checkWidths(t, m)

	tabs := m.editorTabs()
	at := slices.IndexFunc(tabs, func(t frameTab) bool { return t.active })
	click(m, m.stripX()+tabs[at].x+tabs[at].w-2, m.stripY(), tea.MouseLeft)

	if len(m.editors) != 1 || !strings.Contains(topEdge(m), "README.md") {
		t.Fatalf("its ✕ closes it: %d left, %q", len(m.editors), topEdge(m))
	}
}

// TestDragScrollsTabs: a tab held on an arrow scrolls the strip, at once and
// then a tab a tick, up to its end or until it leaves the arrow, and lands
// where it is let go, out of sight as it was picked up.
func TestDragScrollsTabs(t *testing.T) {
	m := testModelSized(t, 100, 24)
	drainInputs(m)

	m.focus = onMain

	for i := range 9 {
		name := fmt.Sprintf("file-%d.txt", i)
		mustWrite(t, filepath.Join(m.ws, name), "x\n")
		fire(m, m.openFile(filepath.Join(m.ws, name), false))
	}

	from := func() int {
		checkWidths(t, m)
		return m.stripTabs(stripEditor)[0].i
	}
	y, left := m.stripY(), m.stripX()+1
	tabs := m.stripTabs(stripEditor)
	start := from()

	m.Update(tea.MouseClickMsg{X: m.stripX() + tabs[len(tabs)-1].x + 1, Y: y, Button: tea.MouseLeft})

	_, cmd := m.Update(tea.MouseMotionMsg{X: left, Y: y, Button: tea.MouseLeft})
	if got := from(); got != start-1 || cmd == nil {
		t.Fatalf("on ◀ the strip scrolls at once: from %d, want %d", got, start-1)
	}

	m.Update(tea.MouseMotionMsg{X: left + 1, Y: y, Button: tea.MouseLeft})

	if got := from(); got != start-1 {
		t.Fatalf("moving on the arrow scrolls no faster: from %d", got)
	}

	held := m.drag
	m.Update(stripTickMsg{held})

	if got := from(); got != start-2 {
		t.Fatalf("a tick scrolls on: from %d, want %d", got, start-2)
	}

	m.Update(tea.MouseMotionMsg{X: left + 10, Y: y, Button: tea.MouseLeft})
	m.Update(stripTickMsg{held})

	if got := from(); got != start-2 || held.scrolls {
		t.Fatalf("off the arrow it stops: from %d", got)
	}

	m.Update(tea.MouseMotionMsg{X: left, Y: y, Button: tea.MouseLeft})

	for range 9 {
		m.Update(stripTickMsg{held})
	}

	if got := from(); got != 0 || held.slot != 0 || held.scrolls || held.chip == "" {
		t.Fatalf("held on, it stops at the start: from %d, slot %d, chip %q", got, held.slot, held.chip)
	}

	m.Update(tea.MouseReleaseMsg{X: left, Y: y, Button: tea.MouseLeft})

	if got := from(); got != 0 || m.edIdx != 0 || filepath.Base(m.editors[0].path) != "file-8.txt" {
		t.Fatalf("let go, it is the first tab: from %d, editor %d in front, %s first", got, m.edIdx, m.editors[0].path)
	}

	if _, cmd := m.Update(stripTickMsg{held}); cmd != nil || from() != 0 {
		t.Fatal("a tick after the release does nothing")
	}
}

// TestScrollShells: the Terminal's tabs scroll as the editor's do.
func TestScrollShells(t *testing.T) {
	m := testModelSized(t, 100, 24)
	drainInputs(m)

	for i := range 12 {
		s := termSession(m.ws, fmt.Sprintf("p%d", i))
		s.Program = fmt.Sprintf("shell-%d", i)
		m.sessions = append(m.sessions, s)
	}

	m.tv.id = "p0"
	m.st.TermH = 8
	m.setTermOpen(true)
	checkWidths(t, m)

	y := m.termBox().y + tabsAt
	m.Update(tea.MouseWheelMsg{X: m.termBox().x + 10, Y: y, Button: tea.MouseWheelDown})
	checkWidths(t, m)

	if got := m.stripTabs(stripTerm)[0].id; got != "p1" || m.tv.id != "p0" {
		t.Fatalf("the wheel scrolls a shell: from %s, %s in front", got, m.tv.id)
	}

	click(m, m.termBox().x+firstTab+1, y, tea.MouseLeft)

	if got := m.stripTabs(stripTerm)[0].id; got != "p0" {
		t.Fatalf("◀ scrolls back: from %s", got)
	}
}

// TestOpenFileKeepsSessionTab opens a file over a session shown without a
// tab, as a worktree switch or a restart brings one back: it gets a tab
// beside the file's rather than going behind it with none.
func TestOpenFileKeepsSessionTab(t *testing.T) {
	m := testModelSized(t, 140, 30)
	m.sess = "s1" // in front, in no strip

	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), true))

	if !m.showsPreview() || !slices.Equal(m.stripOrder(stripEditor), []string{"s1", m.editors[0].id()}) {
		t.Fatalf("the file in front, the session's tab before it: %v", m.stripOrder(stripEditor))
	}

	// In front again, still in no strip: a click on the file's tab.
	m.preview = false
	click(m, m.stripX()+m.editorTabs()[1].x+1, m.stripY(), tea.MouseLeft)

	if !m.showsPreview() || !slices.Equal(m.stripSessions(), []string{"s1"}) {
		t.Fatalf("the file's tab clicked: %v", m.stripSessions())
	}

	fire(m, m.saveEditors())

	if !slices.Equal(m.st.Editors[m.ws].Sessions, []string{"s1"}) {
		t.Fatalf("its tab is saved: %+v", m.st.Editors[m.ws])
	}
}

// TestDragSessionTab moves a session's tab among the files' by a drag and by
// ⌃⇧pgup: it stays there as the preview tab shows another file, a file
// opens or one before it closes, and comes back there from state.json.
func TestDragSessionTab(t *testing.T) {
	m := testModelSized(t, 140, 30)
	drainInputs(m)

	m.focus = onMain
	for _, f := range []string{"README.md", ".env"} {
		fire(m, m.openFile(filepath.Join(m.ws, f), false))
	}

	m.switchSession("s1")

	order := func() string {
		var out []string

		for _, t := range m.editorTabs() {
			name := t.id
			if t.i >= 0 { // a file's id is its kind and path
				name = filepath.Base(m.editors[t.i].path)
			}

			out = append(out, name)
		}

		return strings.Join(out, " ")
	}

	if got := order(); got != "s1 README.md .env" {
		t.Fatalf("a session's tab stands before the files': %s", got)
	}

	// Picked up and let go on the left half of .env: before it.
	tabs, x0, y := m.editorTabs(), m.stripX(), m.stripY()
	m.Update(tea.MouseClickMsg{X: x0 + tabs[0].x + 1, Y: y, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: x0 + tabs[2].x + 1, Y: y, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: x0 + tabs[2].x + 1, Y: y, Button: tea.MouseLeft})

	if got := order(); got != "README.md s1 .env" || !m.showsSession() {
		t.Fatalf("dropped between the files, still shown: %s", got)
	}

	press(m, "ctrl+shift+pgup")

	if got := order(); got != "s1 README.md .env" || !m.showsSession() {
		t.Fatalf("⌃⇧pgup moves the shown session's tab: %s", got)
	}

	press(m, "ctrl+shift+pgdown")

	if got := order(); got != "README.md s1 .env" {
		t.Fatalf("⌃⇧pgdn moves it back: %s", got)
	}

	if e := m.st.Editors[m.ws]; e.SessionAt["s1"] != 1 {
		t.Fatalf("saved after one file: %+v", e)
	}

	// README.md made the preview tab: another file takes it, the session stays after it.
	m.editors[0].transient = true
	mustWrite(t, filepath.Join(m.ws, "b.txt"), "b\n")
	fire(m, m.openFile(filepath.Join(m.ws, "b.txt"), true))
	fire(m, m.openFile(filepath.Join(m.ws, "src", "deep", "x.go"), false))

	if got := order(); got != "b.txt s1 .env x.go" {
		t.Fatalf("the preview tab's next file and a new one: %s", got)
	}

	// Back from state.json, as a restart brings it.
	fire(m, m.saveEditors())
	m.sessAfter = nil
	fire(m, m.restoreGroup(m.st.Editors[m.ws]))

	if got := order(); got != "b.txt s1 .env x.go" {
		t.Fatalf("restored: %s", got)
	}

	fire(m, m.closeEditor(0))

	if got := order(); got != "s1 .env x.go" {
		t.Fatalf("the file before it closed: %s", got)
	}
}

// TestCloseHovers shows the ✕ of the shell in front, and raises it on the one
// cell where a click closes it.
func TestCloseHovers(t *testing.T) {
	m := testModel(t)
	drainInputs(m)

	m.sessions = append(m.sessions, termSession(m.ws, "p1"))
	m.tv.id = "p1"
	m.st.TermH = 8
	m.setTermOpen(true)

	edge := func() string { return ansi.Strip(m.termPanelLines()[tabsAt]) }
	tab := m.termTabs()[0]
	x0, y := m.termBox().x+firstTab+tab.x, m.termBox().y+tabsAt

	if tab.id != "p1" {
		t.Fatalf("the shell's tab: %+v", tab)
	}

	for k := range tab.w + 1 {
		m.Update(tea.MouseMotionMsg{X: x0 + k, Y: y})

		onMark := k == tab.w-2
		if !strings.Contains(edge(), "✕") || (m.overX == "p1") != onMark {
			t.Fatalf("column %d of a tab %d wide: raised %v in %q", k, tab.w, m.overX == "p1", edge())
		}
	}

	b := panelBar{}
	hot, cold := b.segs(&tab, true, true), b.segs(&tab, true, false)

	if got := hot[len(hot)-2].st.bg; got != keycapHot().bg || cold[len(cold)-2].st.bg == got {
		t.Fatalf("the ✕ under the mouse is not raised: %+v", hot)
	}

	click(m, x0+tab.w-2, y, tea.MouseLeft)

	if m.modal == nil {
		t.Fatal("a click on the ✕ asks to kill the shell")
	}
}

// TestCloseOnHover: a file's tab behind shows its ✕ only while the pointer is
// on it, and a click there closes that tab.
func TestCloseOnHover(t *testing.T) {
	m := groupsModel(t) // .env in front
	tab := m.editorTabs()[0]

	if edge := topEdge(m); strings.Contains(edge, "README.md ✕") {
		t.Fatalf("a tab behind shows its ✕ while the pointer is elsewhere: %q", edge)
	}

	x, y := m.stripX()+tab.x+tab.w-2, m.stripY()
	m.Update(tea.MouseMotionMsg{X: x, Y: y})

	if edge := topEdge(m); !strings.Contains(edge, "README.md ✕") || strings.Count(edge, "✕") != 2 || m.overX == "" {
		t.Fatalf("hovered, README.md shows its ✕ too: %q", edge)
	}

	click(m, x, y, tea.MouseLeft)

	if len(m.editors) != 1 || filepath.Base(m.pv.path) != ".env" {
		t.Fatalf("the click closed README.md and left .env in front: %d tabs, %q", len(m.editors), m.pv.path)
	}
}

// TestTabHoverBox: a file's tab under the mouse has the box of the one in front,
// closed below, and a session's, filled in its state's color, is a shade fuller
// up to there. The edge they share stays the front tab's, and nothing moves.
func TestTabHoverBox(t *testing.T) {
	m := groupsModel(t)
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "ask", Name: "deploy", Workspace: m.ws, Agent: "claude"}, Status: "blocked"})
	m.openSessTab("ask")

	tabs := m.editorTabs()
	click(m, m.stripX()+tabs[1].x+1, m.stripY(), tea.MouseLeft) // README.md, between the session and .env

	tabs = m.editorTabs()
	if len(tabs) != 3 || !tabs[1].active || tabs[0].bg == 0 {
		t.Fatalf("the tabs: %+v", tabs)
	}

	x0 := m.stripX() + tabs[0].x - 1
	x1 := m.stripX() + tabs[2].x + tabs[2].w + 1
	lit := "\x1b[" + fgParams(pal.focusBorder) + "m"
	bar := func(k int) string { return strings.Repeat(frameLine, tabs[k].w) }
	open := blank(tabs[1].w)
	over, below := strings.Repeat("▄", tabs[0].w), strings.Repeat("▀", tabs[0].w)

	for _, c := range []struct{ over, top, under, corner string }{
		{"none", "▗" + over + "╭" + bar(1) + "╮" + blank(tabs[2].w+1), "▝" + below + "╯" + open + "╰" + bar(2) + "─", "╭"},
		{"ask", "▗" + over + "╭" + bar(1) + "╮" + blank(tabs[2].w+1), "▝" + below + "╯" + open + "╰" + bar(2) + "─", "╭"},
		{tabs[2].id, "▗" + over + "╭" + bar(1) + "┬" + bar(2) + "╮", "▝" + below + "╯" + open + "╰" + bar(2) + "┴", "╭" + bar(1) + "┬"},
	} {
		pointAt(m, x0, 10)

		for _, tab := range tabs {
			if tab.id == c.over {
				pointAt(m, m.stripX()+tab.x+1, m.stripY())
			}
		}

		out := strings.Split(checkWidths(t, m), "\n")
		if top, under := ansi.Cut(out[0], x0, x1), ansi.Cut(out[frameTop-1], x0, x1); top != c.top || under != c.under {
			t.Errorf("over %s:\n%q %q, want\n%q %q", c.over, top, under, c.top, c.under)
		}

		if lines := m.paneLines(m.cur); !strings.Contains(lines[0], lit+c.corner) || !strings.Contains(lines[tabsAt], bgParams(ifElse(c.over == "ask", tabs[0].tint, tabs[0].bg))) || strings.Contains(lines[tabsAt], bgParams(pal.hoverBg)) {
			t.Errorf("over %s: %q %q", c.over, lines[0], lines[tabsAt])
		}

		for i, tab := range m.editorTabs() {
			if tab.x != tabs[i].x || tab.w != tabs[i].w {
				t.Errorf("over %s: tab %d moved", c.over, i)
			}
		}

		elapse(m, tipDelay) // a file's tip comes up below the outline

		out = strings.Split(checkWidths(t, m), "\n")
		if under := ansi.Cut(out[frameTop-1], x0, x1); under != c.under || c.over == tabs[2].id && !strings.Contains(out[frameTop], "╭") {
			t.Errorf("over %s with its tip:\n%q\n%q", c.over, under, out[frameTop])
		}
	}
}

// TestSessionTabsEnds: session tabs cut to the room fill it, and at rest, under
// the mouse and in front the first and the last end half a cell from the lines
// beside them.
func TestSessionTabsEnds(t *testing.T) {
	m := groupsModel(t)
	m.editors, m.edIdx, m.pv = nil, -1, preview{}

	for _, id := range []string{"a", "b", "c"} {
		m.sessions = append(m.sessions, proto.Session{
			SessionSpec: proto.SessionSpec{ID: id, Name: strings.Repeat(id, 32), Workspace: m.ws, Agent: "claude"}, Status: "blocked",
		})
		m.openSessTab(id)
	}

	m.sess, m.preview = "b", false

	for width := 100; width < 140; width++ { // as the panel beside them is dragged, a cell at a time
		m.Update(tea.WindowSizeMsg{Width: width, Height: 40})

		at := m.boxOf(m.cur)
		tabs := m.editorTabs()

		for _, x := range []int{-1, tabs[0].x + 1, tabs[len(tabs)-1].x + 1} {
			pointAt(m, m.stripX()+x, ifElse(x < 0, 10, m.stripY()))

			out := strings.Split(checkWidths(t, m), "\n")
			row := ansi.Cut(out[at.y], at.x, at.x+at.w-1)

			if at.x == 0 || !strings.HasPrefix(row, "▗▄") || !strings.HasSuffix(row, "▄▖") {
				t.Errorf("%d wide, the mouse at %d: %q", width, x, row)
			}
		}
	}
}

// TestBrowserTabNoGlyph: a browser's tab shows no working spinner while it
// draws frames, and none for seconds after: the page shows its loading.
func TestBrowserTabNoGlyph(t *testing.T) {
	m := testModel(t)
	s := proto.Session{SessionSpec: proto.SessionSpec{ID: "b1", Workspace: m.ws, Agent: "browser", Cmd: []string{"terminal-browser", "open"}}, Status: "running", Program: "electron"}

	if g, _ := m.tabGlyph(s); g != "" {
		t.Errorf("a browser tab shows %q, want no glyph", g)
	}
}

// TestSessionTabGlyphColor paints a session tab's glyph in its state's color,
// in front with the keyboard, without it and behind.
func TestSessionTabGlyphColor(t *testing.T) {
	m := testModel(t)
	drainInputs(m)
	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))
	m.switchSession("s1")

	g, c := m.tabGlyph(*m.session("s1"))
	if g == "" || c == 0 {
		t.Fatalf("glyph %q in %v", g, c)
	}

	edge := func() string { return m.paneLines(m.cur)[tabsAt] }

	m.focus = onMain

	if got := edge(); !strings.Contains(got, fgParams(c)) {
		t.Fatalf("in front with the keyboard, the glyph keeps its color: %q", got)
	}

	m.focus = onSide

	if got := edge(); !strings.Contains(got, fgParams(c)) {
		t.Fatalf("in front without the keyboard, the glyph keeps its color: %q", got)
	}

	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false)) // the file in front, the session's tab beside it

	m.focus = onMain

	if got := edge(); !strings.Contains(got, fgParams(c)) {
		t.Fatalf("behind, the glyph keeps its color: %q", got)
	}
}

// TestSessionFrameHint puts what a session has to say at the right end of its
// frame's top line, with no header row under it.
func TestSessionFrameHint(t *testing.T) {
	m := testModel(t)
	drainInputs(m)
	m.switchSession("s1")

	if m.mainY() != frameTop {
		t.Fatalf("a session has no header row: its body starts at row %d", m.mainY())
	}

	m.sessions[0].Status, m.sessions[0].ExitCode = "exited", 3
	checkWidths(t, m)

	if edge := topEdge(m); !strings.Contains(edge, "exited 3") {
		t.Fatalf("the top edge says it exited: %q", edge)
	}

	m.sessions[0].Status = "idle"
	m.term.scroll = 7

	if edge := topEdge(m); !strings.Contains(edge, "scrollback -7") {
		t.Fatalf("the top edge says how far back it is: %q", edge)
	}
}

// TestTerminalFrame sets the Terminal's tabs into its frame's top line with no
// buttons beside them: they are in the menu a right click on the tabs opens.
// TestMaximizedTerminalGivesWay: whatever is opened, or gets the keyboard, in
// the main area is not left behind a maximized terminal.
func TestMaximizedTerminalGivesWay(t *testing.T) {
	m := testModelSized(t, 120, 30)
	drainInputs(m)

	m.sessions = append(m.sessions, termSession(m.ws, "p1"))
	m.tv.id = "p1"
	m.setTermOpen(true)

	file := filepath.Join(m.ws, "README.md")

	for name, open := range map[string]func(){
		"the keyboard in the main area": func() { m.focus = onSide; press(m, "ctrl+]") },
		"a file shown from Files":       func() { m.focus = onSide; m.openFile(file, true) },
		"a session shown from Sessions": func() { m.focus = onSide; m.switchSession("s1") },
	} {
		m.maximizeTerminal(true)
		m.Update(tea.FocusMsg{})

		if !m.termMax {
			t.Fatalf("%s: the terminal does not stay maximized", name)
		}

		open()

		if m.termMax {
			t.Errorf("%s: still behind the terminal", name)
		}
	}
}

func TestTerminalFrame(t *testing.T) {
	m := testModelSized(t, 120, 30)
	drainInputs(m)

	m.sessions = append(m.sessions, termSession(m.ws, "p1"))
	m.tv.id = "p1"
	m.st.TermH = 8
	m.setTermOpen(true)
	m.focus = onPanel

	w := m.termBox().w
	lines := m.termPanelLines()
	tabs, probs := "│ bash ✕ │ + ", " Problems │"

	if got, want := ansi.Strip(lines[1]), tabs+blank(w-ansi.StringWidth(tabs+probs))+probs; got != want {
		t.Fatalf("the tabs: %q", got)
	}

	if got, want := ansi.Strip(lines[2]), "╯        ╰"+strings.Repeat("─", w-11)+"┤"; got != want {
		t.Fatalf("the line under it: %q", got)
	}

	if h := m.panelInner().h; len(lines) != m.termRows() || h != m.termRows()-frameTop {
		t.Fatalf("the screen is under the tabs: %d of %d rows", h, m.termRows())
	}

	checkWidths(t, m)

	pick := func(label string) {
		t.Helper()

		click(m, m.termBox().x+firstTab+1, m.termBox().y+tabsAt, tea.MouseRight)

		if m.modal == nil {
			t.Fatal("a right click on the tabs opens no menu")
		}

		i := slices.IndexFunc(m.modal.items, func(it item) bool { return it.label == label })
		if i < 0 {
			t.Fatalf("the menu has no %q: %+v", label, m.modal.items)
		}

		md := m.modal
		m.modal = nil
		md.choose(m, i)
	}

	pick("Toggle Terminal Maximized")

	if !m.termMax {
		t.Fatal("not maximized")
	}

	pick("Toggle Terminal Maximized")

	if m.termMax {
		t.Fatal("not restored")
	}

	pick("Close Terminal")

	if m.termOpen() {
		t.Fatal("the panel did not close")
	}
}

// TestClickMovesNoTab: sessions share the tab row, their names cut alike, the
// one in front too, so a click on a tab moves none; each name goes without its
// project's, which the tip has.
func TestClickMovesNoTab(t *testing.T) {
	m := testModelSized(t, 160, 30)
	m.sessions = nil
	project := filepath.Base(m.projectOf(m.ws)) + "_"

	for i := range 6 {
		id := strconv.Itoa(i)
		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: id, Name: project + "fix_login_redirect_" + id, Workspace: m.ws, Agent: "claude"}, Status: "idle"})
		m.openSessTab(id)
	}

	m.switchSession("0")

	before := m.editorTabs()
	click(m, m.stripX()+before[3].x+1, m.stripY(), tea.MouseLeft)

	after := m.editorTabs()
	if len(after) != 6 || !after[3].active {
		t.Fatalf("the click on the fourth of 6 tabs: %+v", after)
	}

	for i, tab := range after {
		if tab.x != before[i].x || tab.w != before[i].w {
			t.Errorf("tab %d went from %d, %d wide, to %d, %d wide", i, before[i].x, before[i].w, tab.x, tab.w)
		}

		if !strings.HasPrefix(tab.name, "fix_") || !strings.HasSuffix(tab.name, "…") || tab.tip != project+"fix_login_redirect_"+tab.id {
			t.Errorf("tab %d is %q, its tip %q", i, tab.name, tab.tip)
		}
	}
}

func TestTrimProject(t *testing.T) {
	for _, c := range []struct{ name, project, want string }{
		{"shop_billing_export", "/src/shop", "billing_export"},
		{"shop_billing_export", "/src/shop.example.com", "billing_export"},
		{"web_shop_export", "/src/Web-Shop", "export"},
		{"web_shop", "/src/web-shop", "shop"},
		{"shop", "/src/shop", "shop"},
		{"shopping_list", "/src/shop", "shopping_list"},
		{"fix the shop", "/src/shop", "fix the shop"},
		{"billing_export", "", "billing_export"},
	} {
		if got := trimProject(c.name, c.project); got != c.want {
			t.Errorf("trimProject(%q, %q) = %q, want %q", c.name, c.project, got, c.want)
		}
	}
}

// TestNewTabMenu opens alt+n's menu after the last tab: quick open, the
// sessions of the space in view only, and what can start or resume, each beside
// its row.
func TestNewTabMenu(t *testing.T) {
	m := testModel(t)
	drainInputs(m)
	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))

	m.sessions = []proto.Session{
		{SessionSpec: proto.SessionSpec{ID: "here", Agent: "claude", Name: "here", Workspace: m.ws}, Status: "idle"},
		{SessionSpec: proto.SessionSpec{ID: "there", Agent: "claude", Name: "there", Workspace: m.ws + "-other"}, Status: "idle"},
	}

	openMenu := func() {
		m.modal = nil
		press(m, "alt+n")
	}
	pick := func(label string) tea.Cmd {
		openMenu()

		if m.modal == nil {
			t.Fatal("alt+n opens no menu")
		}

		return m.modal.choose(m, slices.IndexFunc(m.modal.items, func(it item) bool { return it.label == label }))
	}

	checkWidths(t, m)
	openMenu()

	last := m.editorTabs()[len(m.editorTabs())-1]
	if x := m.stripX() + last.x + last.w + tabGap; m.modal == nil || m.modal.x != x || m.modal.y != m.stripY()+1 {
		t.Fatalf("the menu is not under the end of the tabs: %+v", m.modal)
	}

	pick("New Session")

	if m.modal == nil || m.modal.under == nil || !slices.Contains(itemLabels(m.modal.items), "terminal") {
		t.Fatalf("New Session asks %+v", m.modal)
	}

	m.st.Agents = map[string][]string{"shell": {"sh"}, "claude": {"sh"}, "codex": {"sh"}}
	m.st.Resume = map[string][]string{"claude": {"claude", "--continue"}, "codex": {"codex", "resume", "--last"}}

	pick("Resume Session")

	if m.modal == nil || m.modal.under == nil || !slices.Equal(itemLabels(m.modal.items), []string{"claude", "codex"}) {
		t.Fatalf("Resume Session asks %+v", m.modal)
	}

	pick("Open Session")

	if m.modal == nil || len(m.modal.items) != 1 || !strings.Contains(m.modal.items[0].label, "here") {
		t.Fatalf("Open Session lists %+v", m.modal)
	}

	m.modal.choose(m, 0)

	if m.sess != "here" || !m.showsSession() {
		t.Fatalf("the session did not open: %q", m.sess)
	}

	fire(m, pick("Open File…"))

	if m.modal == nil || m.modal.tabs == nil || m.modal.tab != qoAll {
		t.Fatalf("Open File asks %+v", m.modal)
	}

	m.sessions, m.sess = m.sessions[1:], "" // none left in this space

	openMenu()

	if m.modal == nil || slices.ContainsFunc(m.modal.items, func(it item) bool { return it.label == "Open Session" }) {
		t.Fatalf("a space without sessions offers them: %+v", m.modal)
	}
}

// TestPanelOverSession: on a narrow screen the panel's frame covers the main
// area's, the box of the tab in front under it too.
func TestPanelOverSession(t *testing.T) {
	m := testModelSized(t, 70, 20)
	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))
	m.focus = onMain
	press(m, "alt+e")

	lines := strings.Split(checkWidths(t, m), "\n")
	side, c := m.layout()

	if c.x != 0 || side.w == 0 {
		t.Fatalf("the panel lies over the main area: side %+v, main %+v", side, c)
	}

	for y, want := range map[int]string{
		0:            "╭" + strings.Repeat("─", side.w-2) + "╮",
		frameTop - 1: "├" + strings.Repeat("─", side.w-2) + "┤",
		m.panelH():   "╰" + strings.Repeat("─", side.w-2) + "┴",
	} {
		if got := ansi.Cut(lines[y], 0, side.w); got != want {
			t.Fatalf("row %d: %q, want %q", y, got, want)
		}
	}
}

// TestEscapeEndsTabDrag: esc puts a held tab back and does nothing else, and a
// box that opens over a drag ends it: the button's release goes to the box.
func TestEscapeEndsTabDrag(t *testing.T) {
	m := testModelSized(t, 120, 30)
	drainInputs(m)

	m.focus = onMain
	for _, f := range []string{"README.md", ".env"} {
		fire(m, m.openFile(filepath.Join(m.ws, f), false))
	}

	hold := func() {
		t.Helper()

		m.Update(tea.MouseClickMsg{X: m.stripX() + m.editorTabs()[0].x + 1, Y: m.stripY(), Button: tea.MouseLeft})
		m.Update(tea.MouseMotionMsg{X: m.mainX() + m.mainW() - 3, Y: m.mainY() + 8, Button: tea.MouseLeft})

		if _, _, _, ok := m.dragGhost(); !ok || m.drag.drop == nil {
			t.Fatalf("the tab is held over the group's side: %+v", m.drag)
		}
	}
	let := func(what string) {
		t.Helper()

		m.Update(tea.MouseReleaseMsg{X: m.mainX() + m.mainW() - 3, Y: m.mainY() + 8, Button: tea.MouseLeft})
		m.modal = nil
		m.Update(tea.MouseMotionMsg{X: m.mainX() + 5, Y: m.mainY() + 5})

		if m.drag != nil || len(m.editors) != 2 || m.grid.g == nil || m.edIdx != 0 {
			t.Fatalf("%s: drag %+v, %d files in %d groups, %d in front", what, m.drag, len(m.editors), len(m.grid.leaves()), m.edIdx)
		}
	}

	hold()
	press(m, "esc")
	let("esc")

	hold()
	press(m, "ctrl+p")

	if m.modal == nil {
		t.Fatal("quick open did not open")
	}

	let("quick open")
}

// TestBoxKeepsDraggedEdge: a box that opens while an edge drags leaves the
// edge where it is, and the pointer free of it.
func TestBoxKeepsDraggedEdge(t *testing.T) {
	m := testModelSized(t, 120, 30)
	x := m.panels().side.w - 1

	m.Update(tea.MouseClickMsg{X: x, Y: 10, Button: tea.MouseLeft})
	m.Update(tea.MouseMotionMsg{X: x + 5, Y: 10, Button: tea.MouseLeft})
	press(m, "ctrl+p")
	m.Update(tea.MouseReleaseMsg{X: x + 5, Y: 10, Button: tea.MouseLeft})

	m.modal = nil
	m.Update(tea.MouseMotionMsg{X: x + 20, Y: 10})

	if w := m.panels().side.w; m.drag != nil || w != x+6 {
		t.Fatalf("drag %+v, the panel %d wide, want %d", m.drag, w, x+6)
	}
}

// TestFrameOverTabCloses: the frame over a session's tab picks the tab but
// closes nothing, which could end a shell.
func TestFrameOverTabCloses(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.Update(sessionsMsg{agentIn(m.ws, "a1", "idle"), agentIn(m.ws, "a2", "idle")})
	m.Update(focusSessionMsg("a2"))
	m.Update(focusSessionMsg("a1"))

	x := m.stripX() + m.editorTabs()[1].x + 2
	click(m, x, m.stripY()-1, tea.MouseMiddle)

	if n := len(m.sessTabs[m.ws]); n != 2 {
		t.Fatalf("%d tabs left after a click on the frame", n)
	}

	click(m, x, m.stripY(), tea.MouseMiddle)

	if n := len(m.sessTabs[m.ws]); n != 1 {
		t.Fatalf("%d tabs left after a click on the tab", n)
	}
}
