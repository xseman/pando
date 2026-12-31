package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/proto"
)

// sent is the next input the model forwarded to a session.
func sent(t *testing.T, m *Model) proto.InputParams {
	t.Helper()

	select {
	case in := <-m.inputs:
		return in
	case <-time.After(time.Second):
		t.Fatal("nothing reached the session")
	}

	return proto.InputParams{}
}

// TestKeyContexts is VS Code's when clauses: a chord means what the focused
// part makes of it. A terminal takes every key but the few it gives up, an
// editable file types its keys, and pando's own chords work in its panels.
func TestKeyContexts(t *testing.T) {
	m := testModel(t)
	m.switchSession("s1")
	m.focus = onMain

	if c := m.keyContext(); c != ctxTerminal {
		t.Fatalf("a session on screen is a terminal: %b", c)
	}
	// ⌃←/⌃→ move the shell's cursor by words; they used to walk editor history.
	for _, key := range []string{"ctrl+left", "ctrl+right", "ctrl+s", "ctrl+enter", "ctrl+j", "f1", "alt+,"} {
		if _, ok := m.bindingFor(ctxTerminal, key); ok {
			t.Errorf("%s is pando's in a terminal, not the shell's", key)
		}
	}

	press(m, "ctrl+left")

	if in := sent(t, m); len(in.Keys) != 1 || in.Keys[0].Code != tea.KeyLeft || in.Keys[0].Mod != int(tea.ModCtrl) || m.msg != "" {
		t.Fatalf("ctrl+left reaches the session: %+v, flash %q", in, m.msg)
	}

	// ⌃j is a line feed there, a newline in claude's prompt, not the panel.
	open := m.termOpen()
	press(m, "ctrl+j")

	if in := sent(t, m); len(in.Keys) != 1 || in.Keys[0].Code != 'j' || in.Keys[0].Mod != int(tea.ModCtrl) || m.termOpen() != open {
		t.Fatalf("ctrl+j reaches the session: %+v, panel toggled %v", in, m.termOpen() != open)
	}
	// The ways out, and VS Code's commandsToSkipShell, still work from there.
	for _, key := range []string{"ctrl+]", "ctrl+shift+p", "ctrl+p", "ctrl+`", "ctrl+space", "ctrl+b", "alt+t", "ctrl+pgdown"} {
		if _, ok := m.bindingFor(ctxTerminal, key); !ok {
			t.Errorf("%s does not leave the terminal", key)
		}
	}

	// An editable file is text; in a list Go Back is on VS Code's keys.
	ed, _ := editorModel(t, "a.go", "package x\n")
	if c := ed.keyContext(); c != ctxText {
		t.Fatalf("an editable file is text: %b", c)
	}

	ed.focus = 0
	if c := ed.keyContext(); c != ctxList {
		t.Fatalf("a sidebar is a list: %b", c)
	}

	for _, key := range []string{"ctrl+alt+-", "alt+,", "ctrl+p"} {
		if _, ok := ed.bindingFor(ctxList, key); !ok {
			t.Errorf("%s is not bound in a list", key)
		}
	}

	if _, ok := ed.bindingFor(ctxInput, "ctrl+p"); !ok {
		t.Error("ctrl+p is not Quick Open in a text box")
	}

	// [keys] takes no key of the terminal's own; a chord of pando's it unbinds
	// goes back to the shell, one it rebinds runs there.
	m.st.Settings.Keys = map[string]string{"ctrl+left": "view.showSearch", "alt+e": "", "alt+t": "view.showSearch"}

	for _, key := range []string{"ctrl+left", "alt+e"} {
		press(m, key)

		if in, want := sent(t, m), keyMsg(key); len(in.Keys) != 1 || in.Keys[0].Code != want.Code || m.focus != onMain {
			t.Fatalf("%s did not reach the session: %+v, focus %d", key, in, m.focus)
		}
	}

	press(m, "alt+t")

	if v := m.side; v != viewSearch || m.modal != nil {
		t.Fatalf("alt+t is rebound: view %v, modal %+v", v, m.modal)
	}
}

// TestPanelKeys: alt+e and alt+g go to the files and the changes from a
// session, and the same key or esc goes back to it, the side panel as it was.
func TestPanelKeys(t *testing.T) {
	m := testModel(t)
	m.showView(viewAgents)
	m.switchSession("s1")
	m.focus = onMain

	at := func(when string, focused bool, v view) {
		t.Helper()

		if m.side != v || (m.focus == onSide) != focused || m.modal != nil {
			t.Fatalf("%s: view %v, want %v; focus %d, modal %+v", when, m.side, v, m.focus, m.modal)
		}
	}

	at("a session", false, viewAgents)

	for _, back := range []string{"alt+e", "ctrl+shift+e", "esc"} {
		press(m, "alt+e")
		at("alt+e", true, viewFiles)
		press(m, back)
		at("alt+e, "+back, false, viewAgents)
	}

	press(m, "ctrl+shift+f")
	at("ctrl+shift+f", true, viewSearch)
	press(m, "esc")
	at("esc from the query", false, viewAgents)

	press(m, "alt+e", "alt+g")
	at("alt+g from the files", true, viewGit)
	press(m, "esc")
	at("esc from the changes", false, viewAgents)

	// A view opened another way is where esc leaves the panel.
	press(m, "alt+e")
	showView(m, viewGit)
	press(m, "esc")
	at("Show Source Control, esc", false, viewGit)

	// Folded away, the panel folds away again.
	m.showView(viewAgents)
	m.focus = onMain
	press(m, "ctrl+b", "alt+e")
	at("alt+e, folded away", true, viewFiles)

	_, cmd := m.Update(keyMsg(">"))
	if got := strings.Join(daemonCalls(t, cmd), "\n"); !strings.Contains(got, `"panel_hidden":true`) {
		t.Fatalf("resized on a visit the panel is saved as there to stay: %s", got)
	}

	press(m, "esc")

	if !m.hidden[0] || m.focus != onMain {
		t.Fatalf("esc left the panel open: hidden %v focus %d", m.hidden, m.focus)
	}
}

// TestEscLeavesFile: esc in a file opened from the tree closes its tab and
// goes back to the session, the panel on Sessions; unsaved text asks first and
// the tabs beside it stay.
func TestEscLeavesFile(t *testing.T) {
	m := testModel(t)
	mustWrite(t, filepath.Join(m.ws, "notes.txt"), "one\n")
	mustWrite(t, filepath.Join(m.ws, "todo.txt"), "two\n")
	m.showView(viewAgents)
	m.switchSession("s1")
	m.focus = onMain

	open := func(name string) {
		t.Helper()
		press(m, "alt+e")
		m.ex.reveal(m, filepath.Join(m.ws, name))
		pressFire(m, "enter")

		if m.pv.path != filepath.Join(m.ws, name) || m.focus != onMain || m.showsSession() {
			t.Fatalf("⏎ on %s: %q, focus %d", name, m.pv.path, m.focus)
		}
	}

	back := func(when string, tabs int) {
		t.Helper()

		v := m.side
		if !m.showsSession() || m.focus != onMain || v != viewAgents || len(m.editors) != tabs || m.modal != nil {
			t.Fatalf("%s: session %v, focus %d, view %v, %d tabs, modal %+v", when, m.showsSession(), m.focus, v, len(m.editors), m.modal)
		}
	}

	open("README.md")
	press(m, "esc")
	back("esc", 0)

	open("notes.txt")
	fireAll(m, m.openFile(filepath.Join(m.ws, "todo.txt"), false))
	press(m, "x", "esc")

	if m.modal == nil || len(m.editors) != 2 {
		t.Fatalf("esc over unsaved text asks: %d tabs, modal %+v", len(m.editors), m.modal)
	}

	press(m, "right", "enter") // Close anyway
	back("close anyway", 1)

	fire(m, m.showEditor(0)) // the tab left behind the session loads when picked

	if m.pv.path != filepath.Join(m.ws, "notes.txt") {
		t.Fatalf("the other tab shows %q", m.pv.path)
	}
}

// TestVisitEnds: what the user did to the panel or the keyboard since alt+e is
// not undone by a later one, and a file opened from the tree gives the panel
// back however it closes.
func TestVisitEnds(t *testing.T) {
	visited := func() *Model {
		m := testModel(t)
		m.showView(viewAgents)
		m.switchSession("s1")
		m.focus = onMain
		press(m, "alt+e")

		return m
	}

	m := visited()
	click(m, m.mainX()+5, m.mainY()+3, tea.MouseLeft) // into the session
	m.setTermOpen(true)
	press(m, "ctrl+]", "alt+e", "alt+e") // from the terminal, there and back

	if m.focus != onPanel || m.side != viewFiles {
		t.Fatalf("alt+e twice from the terminal: focus %d, view %v", m.focus, m.side)
	}

	m = visited()
	press(m, "ctrl+b", "alt+e", "alt+e")

	if !m.hidden[0] {
		t.Fatal("the panel hidden with ctrl+b is back after alt+e twice")
	}

	m = visited()
	m.ex.reveal(m, filepath.Join(m.ws, "README.md"))
	pressFire(m, "enter")
	press(m, "ctrl+b", "esc")

	if !m.hidden[0] || !m.showsSession() {
		t.Fatalf("the panel hidden over the file is back with the session: hidden %v, session %v", m.hidden, m.showsSession())
	}

	m = visited()
	press(m, "esc")
	m.setTermOpen(true)
	press(m, "ctrl+]", "alt+e") // from the terminal
	m.ex.reveal(m, filepath.Join(m.ws, "README.md"))
	pressFire(m, "enter")
	press(m, "alt+e", "esc") // from the file it opened

	if m.focus != onMain || !m.showsPreview() {
		t.Fatalf("alt+e, esc over the file: focus %d, a file shows %v", m.focus, m.showsPreview())
	}

	for _, k := range []string{"esc", "ctrl+w"} {
		m = visited()
		m.ex.reveal(m, filepath.Join(m.ws, "README.md"))
		pressFire(m, "enter")
		press(m, "alt+e", "esc") // another look, and back to the file

		if m.focus != onMain || !m.showsPreview() || m.side != viewAgents {
			t.Fatalf("alt+e, esc over the file: focus %d, view %v", m.focus, m.side)
		}

		press(m, "alt+e")
		pressFire(m, "enter")
		press(m, k)

		if m.side != viewAgents || m.focus != onMain || !m.showsSession() {
			t.Errorf("%s closes the file: view %v, focus %d, session %v", k, m.side, m.focus, m.showsSession())
		}
	}
}

// TestBoxLeftByKey: a text box the keyboard went from has no caret and takes no
// key, and is there to type on when the keyboard is back.
func TestBoxLeftByKey(t *testing.T) {
	m := gitModel(t)
	m.pv, m.preview = preview{kind: pvShow, path: "c0ffee", root: m.ws}, true // read-only: a letter is a command there
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: "a line", lines: []string{"a line"}, plain: []string{"a line"}, numW: 1})
	press(m, "c", "o")

	in := func() bool { c := m.View().Cursor; return c != nil && c.X < m.mainX() }

	if !in() || m.keyContext() != ctxInput {
		t.Fatalf("typing the message: cursor %+v", m.View().Cursor)
	}

	press(m, "ctrl+1")

	if in() || m.keyContext() != ctxEditor {
		t.Fatalf("in the file: cursor %+v, context %v", m.View().Cursor, m.keyContext())
	}

	press(m, "ctrl+0", "k")

	if got := m.scm.input.Value(); got != "ok" || !in() {
		t.Fatalf("back in the message: %q, cursor %+v", got, m.View().Cursor)
	}

	press(m, "ctrl+1", "ctrl+f")
	at := m.View().Cursor

	if at == nil || at.X < m.mainX() || at.Y != m.mainY()+1 {
		t.Fatalf("the file's find has the caret: %+v", at)
	}

	press(m, "ctrl+0", "!")

	if got := m.scm.input.Value(); got != "ok!" || !in() {
		t.Fatalf("back over an open find: %q, cursor %+v", got, m.View().Cursor)
	}
}

// TestPanelOverFind: on a narrow screen the panel lies over the file and over
// its find box, which has no caret then.
func TestPanelOverFind(t *testing.T) {
	m := testModelSized(t, 70, 24)
	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))
	m.focus = onMain
	press(m, "ctrl+f", "alt+e", "/", "R")

	w := m.sideRect().w + 2
	panel := m.sidebar(m.side, rect{0, w})

	for y, l := range strings.Split(checkWidths(t, m), "\n")[:m.panelH()] {
		if want := ansi.Strip(strings.ReplaceAll(panel[y], caretMark, "")); !strings.HasPrefix(l, want) {
			t.Fatalf("row %d of the panel is %q, want %q", y, l, want)
		}
	}

	if c := m.View().Cursor; c == nil || c.X >= w {
		t.Fatalf("typing in the tree's filter: cursor %+v", c)
	}

	press(m, "ctrl+1")

	if s := checkWidths(t, m); !strings.Contains(s, "▸ Find") {
		t.Fatalf("back in the file its find box is gone:\n%s", s)
	}
}

// TestHelpKey: ? lists the keys wherever a letter is a command and nowhere it
// is text.
func TestHelpKey(t *testing.T) {
	empty := testModel(t)
	empty.sess, empty.focus = "", onMain
	list := testModel(t)
	list.showView(viewFiles)

	for name, m := range map[string]*Model{"the empty main area": empty, "a list": list, "a diff": previewModel(t, pvDiff, "a")} {
		press(m, "?")

		if m.modal == nil {
			t.Errorf("no help in %s", name)
		}
	}

	m, _ := editorModel(t, "a.txt", "")
	press(m, "?")

	if m.modal != nil || m.pv.buf.text() != "?" {
		t.Fatalf("? in a file: %q, modal %+v", m.pv.buf.text(), m.modal)
	}
}

// TestSideHints promise only what works: esc clears a filter first, and no git
// key is named without a repository.
func TestSideHints(t *testing.T) {
	m := testModel(t)
	m.scm.repos = nil
	m.showView(viewGit)

	if h := m.hints(); h != "esc back" {
		t.Fatalf("no repository: %q", h)
	}

	m.showView(viewFiles)
	press(m, "/", "R", "enter")

	if h := m.hints(); !strings.HasSuffix(h, "esc clear") {
		t.Fatalf("a filter is on: %q", h)
	}

	press(m, "esc")

	if h := m.hints(); m.focus != onSide || !strings.HasSuffix(h, "esc back") {
		t.Fatalf("the filter cleared: %q, focus %d", h, m.focus)
	}
}

// TestDiffKeyEnters: o on a changed file goes into its diff, where the line
// keys work at once.
func TestDiffKeyEnters(t *testing.T) {
	m := gitModel(t)
	m.scm.sel = rowIndex(&m.scm, rowFile, "")

	press(m, "o")

	if m.pv.kind != pvDiff || m.focus != onMain {
		t.Fatalf("o: %q in front, focus %d", m.pv.kind, m.focus)
	}
}

// TestWordMoves is VS Code's ctrl+← and ctrl+→ in an editor: past the
// blanks, then over one run of word characters or of punctuation, and over
// a line break at the ends; with shift they select.
func TestWordMoves(t *testing.T) {
	m, _ := editorModel(t, "a.go", "foo.bar(x)  baz\nnext\n")

	var got []int

	for range 6 {
		press(m, "ctrl+right")
		got = append(got, m.pv.cur.col)
	}

	if want := []int{3, 4, 7, 8, 9, 10}; !slices.Equal(got, want) {
		t.Fatalf("ctrl+right stops at %v, want %v", got, want)
	}

	press(m, "ctrl+right", "ctrl+right") // to the end of baz, then over the line break

	if c := m.pv.at(); c != (pos{1, 0}) {
		t.Fatalf("ctrl+right at the line's end goes to the next line's start: %+v", c)
	}

	press(m, "ctrl+left")

	if c := m.pv.at(); c != (pos{0, 15}) {
		t.Fatalf("ctrl+left at the line's start goes to the line above's end: %+v", c)
	}

	press(m, "ctrl+left", "ctrl+shift+left") // to baz's start, then back over the blanks and the )

	if got := m.pv.selectedText(); got != ")  " {
		t.Fatalf("ctrl+shift+left selects the word before: %q", got)
	}

	if m.msg != "" {
		t.Fatalf("a word move flashed %q", m.msg)
	}
}
