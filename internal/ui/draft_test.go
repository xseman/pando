package ui

import (
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/daemon"
	"github.com/xseman/pando/internal/proto"
)

// untitledModel is an empty main area with a new untitled buffer typed into.
func untitledModel(t *testing.T, text string) *Model {
	t.Helper()
	m := testModelSized(t, 100, 24)
	m.sess, m.focus = "", onMain
	fire(m, m.newUntitled())
	press(m, strings.Split(text, "")...)

	return m
}

func TestUntitledTypesAndSaves(t *testing.T) {
	m := untitledModel(t, "hello")
	if !m.pv.untitled() || !m.pv.editable() {
		t.Fatalf("an untitled buffer is an editor: %+v", m.pv.kind)
	}

	if name, _ := m.pv.label(m.ws); name != "Untitled-1" || m.pv.path != "" {
		t.Fatalf("name %q path %q", name, m.pv.path)
	}

	if got := m.pv.buf.text(); got != "hello" {
		t.Fatalf("typed %q", got)
	}

	if !m.pv.dirty() {
		t.Fatal("a typed-into buffer is dirty")
	}

	if out := checkWidths(t, m); !strings.Contains(out, "Untitled-1 ●") || !strings.Contains(out, "hello") {
		t.Fatalf("screen:\n%s", out)
	}

	// A second one gets the next number, and the two are separate tabs.
	fire(m, m.newUntitled())

	if name, _ := m.pv.label(m.ws); name != "Untitled-2" || len(m.editors) != 2 {
		t.Fatalf("second untitled %q, %d editors", name, len(m.editors))
	}

	send(m, keyMsg("ctrl+tab"))

	if name, _ := m.pv.label(m.ws); name != "Untitled-1" || m.pv.buf.text() != "hello" {
		t.Fatalf("back to %q with %q", name, m.pv.buf.text())
	}

	// ⌃s asks where it goes, prefilled with the workspace.
	press(m, "ctrl+s")

	if m.modal == nil || m.modal.title != "Save as" {
		t.Fatalf("modal %+v", m.modal)
	}

	if got := m.modal.input.Value(); got != m.ws+string(filepath.Separator) {
		t.Fatalf("prefilled %q, want the workspace", got)
	}

	m.modal.input.SetValue(filepath.Join(m.ws, "notes.txt"))
	send(m, keyMsg("enter"))

	b, err := os.ReadFile(filepath.Join(m.ws, "notes.txt"))
	if err != nil || string(b) != "hello\n" {
		t.Fatalf("saved file = %q, %v", b, err)
	}

	if m.pv.untitled() || m.pv.name != "" || m.pv.dirty() {
		t.Fatalf("after save: path %q name %q dirty %v", m.pv.path, m.pv.name, m.pv.dirty())
	}

	if m.editors[m.edIdx].path != filepath.Join(m.ws, "notes.txt") {
		t.Fatalf("the tab follows the file: %+v", m.editors[m.edIdx])
	}

	if out := checkWidths(t, m); !strings.Contains(out, "notes.txt") {
		t.Fatalf("strip keeps the old name:\n%s", out)
	}
}

// TestUntitledIsPlain: chroma would guess a language per edited line, so
// "package" and "func" lit and the rest not; until it is saved, an untitled
// buffer has no colours at all.
func TestUntitledIsPlain(t *testing.T) {
	m := untitledModel(t, "package main")
	press(m, "enter")
	press(m, strings.Split("func Cents(euros int) int { return euros*100 }", "")...)

	for i, l := range m.pv.lines {
		if l != string(m.pv.plain[i]) {
			t.Fatalf("line %d is coloured: %q", i, l)
		}
	}
}

func TestUntitledSaveAsOverwrite(t *testing.T) {
	m := untitledModel(t, "new")
	press(m, "ctrl+s")
	m.modal.input.SetValue(filepath.Join(m.ws, "README.md"))
	send(m, keyMsg("enter"))
	// README.md exists in the test workspace, so it asks before clobbering it.
	if m.modal == nil || !strings.Contains(m.modal.title, "already exists") {
		t.Fatalf("modal %+v", m.modal)
	}

	if b, _ := os.ReadFile(filepath.Join(m.ws, "README.md")); string(b) != "# hi\n" {
		t.Fatalf("nothing is written until the question is answered: %q", b)
	}

	if labels(m)[0] != "Overwrite it" {
		t.Fatalf("items %v", labels(m))
	}

	send(m, keyMsg("enter"))

	if b, _ := os.ReadFile(filepath.Join(m.ws, "README.md")); string(b) != "new\n" {
		t.Fatalf("overwritten = %q", b)
	}
}

func TestUntitledCloseAsks(t *testing.T) {
	m := untitledModel(t, "wip")
	// ⌃w on unsaved text asks; Cancel keeps the tab and the text.
	send(m, keyMsg("ctrl+w"))

	if m.modal == nil || !strings.Contains(m.modal.title, "Untitled-1") {
		t.Fatalf("modal %+v", m.modal)
	}

	if got := labels(m); len(got) != 3 || got[0] != "Save and close" || got[1] != "Close anyway" {
		t.Fatalf("items %v", got)
	}

	press(m, "left")         // from the primary button, rightmost, to Cancel before it
	send(m, keyMsg("enter")) // Cancel

	if m.modal != nil || len(m.editors) != 1 || m.pv.buf.text() != "wip" {
		t.Fatalf("cancel kept nothing: %d editors", len(m.editors))
	}

	// Save and close asks where first, and only then drops the tab.
	send(m, keyMsg("ctrl+w"))
	send(m, keyMsg("enter")) // Save and close

	if m.modal == nil || m.modal.title != "Save as" {
		t.Fatalf("save and close asks where: %+v", m.modal)
	}

	if len(m.editors) != 1 {
		t.Fatal("the tab stays until the save goes through")
	}

	m.modal.input.SetValue(filepath.Join(m.ws, "wip.txt"))
	send(m, keyMsg("enter"))

	if b, _ := os.ReadFile(filepath.Join(m.ws, "wip.txt")); string(b) != "wip\n" {
		t.Fatalf("wrote %q", b)
	}

	if len(m.editors) != 0 || m.pv.kind != "" {
		t.Fatalf("the tab closed after the save: %d editors, kind %q", len(m.editors), m.pv.kind)
	}

	// Close anyway drops it.
	m2 := untitledModel(t, "gone")
	send(m2, keyMsg("ctrl+w"))
	press(m2, "tab") // from the rightmost button around to the leftmost
	send(m2, keyMsg("enter"))

	if m2.modal != nil || len(m2.editors) != 0 || m2.pv.kind != "" {
		t.Fatalf("close anyway: %d editors, modal %+v", len(m2.editors), m2.modal)
	}

	// esc asks too, rather than dropping the text silently.
	m3 := untitledModel(t, "keep")
	press(m3, "esc")

	if m3.modal == nil || !strings.Contains(m3.modal.title, "without saving") {
		t.Fatalf("esc on unsaved text asks: %+v", m3.modal)
	}
}

func TestDoubleClickEmptyPanelStartsAFile(t *testing.T) {
	m := testModelSized(t, 100, 24)
	m.sess, m.preview = "", false
	m.pv.close(m)

	if out := checkWidths(t, m); !strings.Contains(out, "new file") {
		t.Fatalf("the empty panel offers one:\n%s", out)
	}
	// One click is not enough: the panel is a click target for the focus too.
	click(m, m.mainX()+4, 6, tea.MouseLeft)

	if m.pv.untitled() {
		t.Fatal("a single click does not start a file")
	}

	click(m, m.mainX()+4, 6, tea.MouseLeft)

	if !m.pv.untitled() || m.focus != onMain {
		t.Fatalf("a double click starts one: kind %q focus %d", m.pv.kind, m.focus)
	}

	press(m, "h", "i")

	if m.pv.buf.text() != "hi" {
		t.Fatalf("typed %q", m.pv.buf.text())
	}

	checkWidths(t, m)
}

func TestDraftsSurviveRestart(t *testing.T) {
	bootDaemon(t)

	m := untitledModel(t, "draft text")
	untitled := m.pv.name
	readme := filepath.Join(m.ws, "README.md")
	fire(m, m.openFile(readme, false))
	press(m, "X") // unsaved edit to a file that exists

	// What the tick sends the daemon.
	fireAll(m, m.saveDrafts())

	if got := keptDrafts(t, m.ws); len(got) != 2 || got["untitled:"+untitled] != "draft text\n" || got[readme] != "X# hi\n" {
		t.Fatalf("drafts %v", got)
	}

	if m.saveDrafts() != nil {
		t.Fatal("unchanged drafts are not sent again")
	}

	// A saved editor stops having a draft.
	press(m, "ctrl+s")

	fireAll(m, m.saveDrafts())

	if got := keptDrafts(t, m.ws); len(got) != 1 {
		t.Fatalf("after saving: %v", got)
	}

	// A new TUI: the strip remembers the untitled tab, the drafts fill it in.
	m.saveEditors()
	st := m.st
	m2 := New(st, m.wss, nil, m.ws, nil)
	m2.Update(tea.WindowSizeMsg{Width: 100, Height: 24})

	if len(m2.editors) != 2 {
		t.Fatalf("restored %d editors: %+v", len(m2.editors), m2.st.Editors[m.ws])
	}

	fire(m2, m2.Init())
	m2.Update(draftsMsg([]proto.Draft{{WS: m.ws, Name: untitled, Text: "draft text"}}))

	i := 0
	if m2.editors[1].name == untitled {
		i = 1
	}

	if m2.editors[i].name != untitled {
		t.Fatalf("no untitled tab: %+v", m2.editors)
	}

	fire(m2, m2.showEditor(i))

	if m2.pv.name != untitled || m2.pv.buf.text() != "draft text" || !m2.pv.dirty() {
		t.Fatalf("restored %q = %q dirty %v", m2.pv.name, m2.pv.text(), m2.pv.dirty())
	}

	if out := checkWidths(t, m2); !strings.Contains(out, "Untitled-1 ●") || !strings.Contains(out, "draft text") {
		t.Fatalf("screen:\n%s", out)
	}
}

func TestDraftRestoresAFileEdit(t *testing.T) {
	m, path := editorModel(t, "a.go", "package a\n")
	m.editors, m.edIdx = []preview{m.pv.snapshot()}, 0
	st, _ := os.Stat(path)
	m.Update(draftsMsg([]proto.Draft{{WS: m.ws, Path: path, Text: "package a // wip\n", Mod: st.ModTime()}}))
	fire(m, m.pv.load(m))

	if !m.pv.dirty() || m.pv.buf.text() != "package a // wip" {
		t.Fatalf("restored %q dirty %v", m.pv.buf.text(), m.pv.dirty())
	}
	// The mtime came back with it, so saving does not need to be forced.
	if !m.pv.buf.modAt.Equal(st.ModTime()) {
		t.Fatalf("modAt %v, want %v", m.pv.buf.modAt, st.ModTime())
	}

	press(m, "ctrl+s")

	if b, _ := os.ReadFile(path); string(b) != "package a // wip\n" {
		t.Fatalf("saved %q", b)
	}

	// A draft for a file that is gone, as after an agent's checkout, comes back
	// too: it is in no commit, and forgotten here it would be lost for good.
	m2 := testModelSized(t, 100, 24)
	gone := filepath.Join(m2.ws, "gone.go")

	_, cmd := m2.Update(draftsMsg([]proto.Draft{{WS: m2.ws, Path: gone, Text: "package a // wip\n"}}))
	fireAll(m2, cmd)

	m2.focus = onMain

	if out := checkWidths(t, m2); !strings.Contains(out, "package a // wip") || !m2.pv.dirty() {
		t.Fatalf("the draft of a file that is gone, dirty %v:\n%s", m2.pv.dirty(), out)
	}

	press(m2, "ctrl+s")

	if got := mustRead(t, gone); got != "package a // wip\n" {
		t.Fatalf("saved %q", got)
	}

	// The answer to a worktree left while it was on its way opens nothing here.
	m2.Update(draftsMsg([]proto.Draft{{WS: m.ws, Path: path, Text: "package a // wip\n"}}))

	if len(m2.editors) != 1 {
		t.Fatalf("another worktree's draft opened: %+v", m2.editors)
	}
}

// TestUndoKeepsARestoredDraft types into a restored draft and undoes it: the
// file on disk still has none of the draft, so it stays unsaved until a save.
func TestUndoKeepsARestoredDraft(t *testing.T) {
	m, path := editorModel(t, "a.txt", "aaa\n")
	m.editors, m.edIdx = []preview{m.pv.snapshot()}, 0
	st, _ := os.Stat(path)
	_, cmd := m.Update(draftsMsg([]proto.Draft{{WS: m.ws, Path: path, Text: "draft\n", Mod: st.ModTime()}}))
	fireAll(m, cmd)

	press(m, "X", "ctrl+z")
	m.saveDrafts()

	if got := m.savedDrafts[path]; got != "draft\n" || !m.pv.dirty() {
		t.Fatalf("after undo the draft is %q, dirty %v", got, m.pv.dirty())
	}

	press(m, "ctrl+s", "X", "ctrl+z")

	if got := mustRead(t, path); got != "draft\n" || m.pv.dirty() {
		t.Fatalf("after a save and undo the file is %q, dirty %v", got, m.pv.dirty())
	}

	m2 := testModelSized(t, 100, 24)
	_, cmd = m2.Update(draftsMsg([]proto.Draft{{WS: m2.ws, Name: "Untitled-1", Text: "draft\n"}}))
	fireAll(m2, cmd)

	m2.focus = onMain

	press(m2, "X", "ctrl+z")
	m2.saveDrafts()

	if got := m2.savedDrafts["untitled:Untitled-1"]; got != "draft\n" || !m2.pv.dirty() {
		t.Fatalf("after undo the untitled draft is %q, dirty %v", got, m2.pv.dirty())
	}
}

// openBoth is a model with a.txt and b.txt open, b.txt in front and what is
// unsaved typed into the one named.
func openBoth(t *testing.T, edited string) (m *Model, a, b string) {
	t.Helper()
	m = testModelSized(t, 120, 30)
	a, b = filepath.Join(m.ws, "a.txt"), filepath.Join(m.ws, "b.txt")

	mustWrite(t, a, "aaa\n")
	mustWrite(t, b, "bbb\n")

	for _, path := range []string{a, b} {
		fire(m, m.openFile(path, false))
		m.focus = onMain

		if filepath.Base(path) == edited {
			press(m, "X")
		}
	}

	return m, a, b
}

// TestSaveAndCloseKeepsAnUnsavedTab closes a tab over a file an agent wrote
// meanwhile: with nothing saved it stays, in front, its text still in it.
func TestSaveAndCloseKeepsAnUnsavedTab(t *testing.T) {
	for i, name := range []string{"a.txt", "b.txt"} { // behind the other tab, and in front
		m, a, b := openBoth(t, name)
		path := []string{a, b}[i]

		mustWrite(t, path, "agent\n")
		touch(t, path)
		m.closeEditor(i)
		choose(t, m, "Save and close")

		if len(m.editors) != 2 || m.pv.path != path || !m.pv.dirty() || !strings.HasPrefix(m.pv.text(), "X") {
			t.Fatalf("%s: %d tabs, %s in front, dirty %v, %q", name, len(m.editors), m.pv.path, m.pv.dirty(), m.pv.text())
		}

		if got := mustRead(t, path); got != "agent\n" {
			t.Fatalf("%s: wrote %q over the agent's text", name, got)
		}
	}
}

// TestSaveQuestionKeepsItsFile answers "changed on disk" after an agent opened
// another file under the box: neither file is written.
func TestSaveQuestionKeepsItsFile(t *testing.T) {
	m, a, b := openBoth(t, "b.txt")

	mustWrite(t, b, "agent\n")
	touch(t, b)
	press(m, "ctrl+s")

	if m.modal == nil {
		t.Fatal("no question over a file an agent wrote")
	}

	fire(m, m.openFile(a, false))
	mustWrite(t, a, "agent\n")
	choose(t, m, "Overwrite it")

	if got := mustRead(t, a) + mustRead(t, b); got != "agent\nagent\n" {
		t.Fatalf("wrote %q", got)
	}
}

// TestUnsavedTextOutlivesItsFile goes back to a tab whose file an agent
// deleted: with unsaved text it shows and saves it, without it takes no typing.
func TestUnsavedTextOutlivesItsFile(t *testing.T) {
	m, a, b := openBoth(t, "a.txt")

	mustRemove(t, a)
	fire(m, m.showEditor(0))

	if out := checkWidths(t, m); !strings.Contains(out, "Xaaa") || !strings.Contains(m.msg, "gone from disk") {
		t.Fatalf("msg %q, screen:\n%s", m.msg, out)
	}

	press(m, "Y", "ctrl+s")

	if got := mustRead(t, a); got != "XYaaa\n" {
		t.Fatalf("saved %q", got)
	}

	mustRemove(t, b)
	fire(m, m.showEditor(1))
	press(m, "Z")

	if m.pv.err == "" || m.pv.dirty() {
		t.Fatalf("typed into a file that is not shown: err %q, dirty %v", m.pv.err, m.pv.dirty())
	}
}

// TestRevisionLeavesUnsavedText opens a revision of a file with unsaved text
// in a tab of its own: in the file's, the text would go with it.
func TestRevisionLeavesUnsavedText(t *testing.T) {
	m, a, _ := openBoth(t, "a.txt")
	fire(m, m.showEditor(0))

	fire(m, m.setPreview(preview{kind: pvRev, path: a}))

	if len(m.editors) != 3 || m.dirtyEditors() != 1 {
		t.Fatalf("%d tabs, %d unsaved", len(m.editors), m.dirtyEditors())
	}
}

func TestCompletePath(t *testing.T) {
	dir := t.TempDir()
	mustMkdir(t, filepath.Join(dir, "beta"))
	mustWrite(t, filepath.Join(dir, "b.txt"), "")
	mustWrite(t, filepath.Join(dir, "c.txt"), "")
	got := completePath(filepath.Join(dir, "b"))

	want := []string{filepath.Join(dir, "b.txt"), filepath.Join(dir, "beta") + "/"}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("completePath = %v, want %v", got, want)
	}
}

// A tab restored with a draft but never opened must still count as unsaved:
// the next tick would otherwise decide it is clean and forget its text.
func TestUnopenedDraftTabKeepsItsText(t *testing.T) {
	m := testModelSized(t, 100, 24)
	readme := filepath.Join(m.ws, "README.md")
	st := m.st
	st.Editors = map[string]proto.Editors{m.ws: {Open: []proto.Editor{
		{Name: "Untitled-1"}, {Path: readme},
	}, Active: 1}}
	m2 := New(st, m.wss, nil, m.ws, nil)
	m2.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m2.Update(draftsMsg([]proto.Draft{{WS: m.ws, Name: "Untitled-1", Text: "kept\n"}}))

	if m2.pv.name == "Untitled-1" {
		t.Fatal("README.md is the active tab in this setup")
	}

	if !m2.editors[0].dirty() {
		t.Fatal("the unopened draft tab is unsaved")
	}

	if n := m2.dirtyEditors(); n != 1 {
		t.Fatalf("dirtyEditors = %d, want 1", n)
	}

	if out := checkWidths(t, m2); !strings.Contains(out, "Untitled-1 ●") {
		t.Fatalf("the strip marks it:\n%s", out)
	}
	// The tick sends it back unchanged rather than deleting it.
	if cmd := m2.saveDrafts(); cmd != nil {
		t.Fatal("an unchanged draft is not resent")
	}

	if m2.savedDrafts["untitled:Untitled-1"] != "kept\n" {
		t.Fatalf("drafts %v", m2.savedDrafts)
	}
	// Opening it shows the text.
	fire(m2, m2.showEditor(0))

	if m2.pv.buf.text() != "kept" || !m2.pv.dirty() {
		t.Fatalf("opened %q dirty %v", m2.pv.buf.text(), m2.pv.dirty())
	}
}

// Close All Editors keeps what is unsaved, as Close Other Editors does.
func TestCloseAllKeepsUnsavedEditors(t *testing.T) {
	m := untitledModel(t, "wip")
	untitled := m.pv.name
	readme := filepath.Join(m.ws, "README.md")
	fire(m, m.openFile(readme, false))
	fire(m, m.closeEditors())

	if len(m.editors) != 1 || m.editors[0].name != untitled {
		t.Fatalf("kept %+v", m.editors)
	}

	if m.pv.name != untitled || m.pv.buf.text() != "wip" {
		t.Fatalf("the kept editor shows: %q %q", m.pv.name, m.pv.text())
	}
	// Saved, it closes with the rest.
	m.pv.buf.dirty = false
	m.editors[0] = m.pv.snapshot()
	fire(m, m.closeEditors())

	if len(m.editors) != 0 || m.pv.kind != "" {
		t.Fatalf("clean editors close: %d left, kind %q", len(m.editors), m.pv.kind)
	}
}

// Drafts arrive asynchronously: what was typed in the meantime is newer and
// must not be replaced by what the daemon had.
func TestTypingBeatsALateDraft(t *testing.T) {
	m, path := editorModel(t, "a.go", "package a\n")
	m.editors, m.edIdx = []preview{m.pv.snapshot()}, 0
	press(m, "Z") // typed before the drafts came back
	m.Update(draftsMsg([]proto.Draft{{WS: m.ws, Path: path, Text: "stale\n"}}))
	fire(m, m.pv.load(m))

	if got := m.pv.buf.text(); got != "Zpackage a" {
		t.Fatalf("the late draft won: %q", got)
	}
}

// TestShorterDraftUnderTheCursor: the text another TUI left is shorter than
// the file open here. Before the file is read again, a change of the tab
// width, a key and a copy meet a cursor and a selection on lines it lacks.
func TestShorterDraftUnderTheCursor(t *testing.T) {
	for name, do := range map[string]func(m *Model){
		"tab width": func(m *Model) {
			st := m.st
			st.Settings.TabSize = 3
			m.Update(stateMsg(st))
		},
		"key": func(m *Model) { press(m, "x") },
		"copy": func(m *Model) {
			if got := m.pv.selectedText(); got != "" {
				t.Errorf("%q is selected in a text just put in", got)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, path := editorModel(t, "notes.txt", strings.Repeat("some words\n", 200))
			fire(m, m.recolor()) // colored as a load leaves it: a key redraws its line alone
			m.pv.cur = pos{190, 5}

			if name == "copy" {
				m.pv.anchor = &pos{180, 0}
			}

			m.Update(draftsMsg{{WS: m.ws, Path: path, Text: "short text\n"}})
			do(m)

			if out := checkWidths(t, m); !strings.Contains(out, "short") || strings.Contains(out, "some words") {
				t.Fatalf("the draft alone is not on screen:\n%s", out)
			}
		})
	}
}

// TestSaveAsNoSuggestions: ↑ in Save As with nothing suggested, then a name no
// file has and →, which would take a suggestion.
func TestSaveAsNoSuggestions(t *testing.T) {
	m := untitledModel(t, "wip")
	runCommand(t, m, "editor.saveAs")
	press(m, "up", "q", "right")

	if m.modal == nil || !strings.HasSuffix(m.modal.input.Value(), "q") {
		t.Fatalf("Save As after ↑: %+v", m.modal)
	}
}

// TestSaveAsAfterAnotherWorktree: an agent switches the worktree under an open
// Save As; what the other worktree has open is not written to the path typed.
func TestSaveAsAfterAnotherWorktree(t *testing.T) {
	m := untitledModel(t, "wip")
	runCommand(t, m, "editor.saveAs")

	other, to := t.TempDir(), filepath.Join(t.TempDir(), "saved.txt")
	m.switchWorkspace(other)
	mustWrite(t, filepath.Join(other, "b.txt"), "not this")
	fire(m, m.openFile(filepath.Join(other, "b.txt"), false))

	if m.modal == nil {
		t.Fatal("the box closed with the worktree")
	}

	m.modal.input.SetValue(to)
	fire(m, m.key(keyMsg("enter")))

	if raw, err := os.ReadFile(to); err == nil {
		t.Fatalf("Save As wrote %q", raw)
	}

	if m.modal != nil || !strings.Contains(m.msg, "no longer open") {
		t.Fatalf("the message is %q", m.msg)
	}
}

// Save As picks the formatter from the name just given, so a buffer typed
// without one still lands on disk formatted, as an ordinary ⌃s would.
func TestSaveAsFormatsWithTheNewName(t *testing.T) {
	if _, err := exec.LookPath("gofmt"); err != nil {
		t.Skip("gofmt is what the default [format] uses")
	}

	m := untitledModel(t, "package a")
	m.st.Settings.FmtSave = true
	press(m, "enter")
	press(m, strings.Split("func A()  int{return 1}", "")...)
	press(m, "ctrl+s")
	to := filepath.Join(m.ws, "fmt.go")
	m.modal.input.SetValue(to)
	send(m, keyMsg("enter"))

	b, err := os.ReadFile(to)
	if err != nil {
		t.Fatal(err)
	}

	if string(b) != "package a\n\nfunc A() int { return 1 }\n" {
		t.Fatalf("gofmt did not run on the way out: %q", b)
	}

	if m.pv.dirty() || m.pv.path != to {
		t.Fatalf("after save: %q dirty %v", m.pv.path, m.pv.dirty())
	}
}

// TestSaveAsLexesAtOnce colours every line by the new name as the save
// returns, not only those the formatter rewrote.
func TestSaveAsLexesAtOnce(t *testing.T) {
	m := untitledModel(t, "package a")
	press(m, "enter")
	press(m, strings.Split("func A() int { return 1 }", "")...)
	press(m, "ctrl+s")
	m.modal.input.SetValue(filepath.Join(m.ws, "a.go"))
	m.modal.key(m, keyMsg("enter")) // the command it returns, the reload, is not run

	if m.pv.lines[0] == "package a" {
		t.Fatalf("line 1 still plain: %q", m.pv.lines[0])
	}
}

// TestSaveAsSuggestsOnceAsked opens Save as without a grey completion, which
// would read as the file about to be written, nor shows one inside a folder
// tab just completed; tab brings one.
func TestSaveAsSuggestsOnceAsked(t *testing.T) {
	m := untitledModel(t, "x")
	mustWrite(t, filepath.Join(m.ws, "README.md"), "# r\n")
	mustWrite(t, filepath.Join(m.ws, "src", "a.go"), "package a\n")
	press(m, "ctrl+s")

	if m.modal == nil || len(m.modal.input.AvailableSuggestions()) > 0 {
		t.Fatalf("Save as opens suggesting: %+v", m.modal)
	}

	press(m, "s", "tab")

	if v := m.modal.input.Value(); !strings.HasSuffix(v, "src/") || len(m.modal.input.AvailableSuggestions()) > 0 {
		t.Fatalf("after s tab: %q, suggesting %v", v, m.modal.input.AvailableSuggestions())
	}

	press(m, "tab")

	if v := m.modal.input.Value(); !strings.HasSuffix(v, "src/a.go") {
		t.Fatalf("tab did not complete: %q", v)
	}
}

// TestSaveAsFromHost: with a host's worktree open, Save as starts in it, as
// its files save there, and a path here typed in saves here; Add Project
// starts at the home folder here, and $EDITOR stays off.
func TestSaveAsFromHost(t *testing.T) {
	m := untitledModel(t, "x")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(t.TempDir())

	m.ws = "box:/home/b/p"
	press(m, "ctrl+s")

	if m.modal == nil || m.modal.input.Value() != "box:/home/b/p/" {
		t.Fatalf("Save as starts at %+v", m.modal)
	}

	m.modal.input.SetValue(filepath.Join(home, "notes"))
	press(m, "enter")

	if got := mustRead(t, filepath.Join(home, "notes")); got != "x\n" {
		t.Fatalf("notes under home reads %q", got)
	}

	// Add Project picks among this machine's folders.
	m.modal = nil
	_ = m.addProjectPrompt()

	if f, ok := m.modal.form.(*dirForm); !ok || f.in.Value() != home+"/" {
		t.Fatalf("Add Project on box starts at %+v", m.modal)
	}

	// $EDITOR would run on box, at this machine's path.
	if msg, ok := m.edit(filepath.Join(home, "notes"))().(flashMsg); !ok || !strings.Contains(msg.text, "not on box") {
		t.Fatalf("Edit in $EDITOR on box: %+v", msg)
	}
}

func TestWelcomeKeys(t *testing.T) {
	for key, title := range map[string]string{"n": "New session in ", "w": "New worktree branch in "} {
		m := testModelSized(t, 100, 24)
		m.sess, m.focus = "", onMain
		press(m, key)

		if m.modal == nil || !strings.HasPrefix(m.modal.title, title) {
			t.Fatalf("%s on the empty main area opens %q", key, title)
		}
	}

	m := testModelSized(t, 100, 24)
	m.sess, m.focus = "", onMain
	press(m, "a")

	if m.modal == nil || m.modal.form == nil {
		t.Fatal("a on the empty main area opens the folder picker")
	}
}

// TestNewSessionFromAList: alt+s starts a session while a list has the
// keyboard, and n is its own.
func TestNewSessionFromAList(t *testing.T) {
	m := testModelSized(t, 100, 30)
	m.sess, m.focus = "", onSide

	press(m, "alt+s")

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "New session in ") {
		t.Fatalf("alt+s from a list opens %+v", m.modal)
	}
}

// A double click past the strip's tabs brings the welcome screen up over
// them; a tab brings its file back, unsaved text and cursor and all.
func TestDoubleClickStripShowsWelcome(t *testing.T) {
	m := testModelSized(t, 120, 30)

	fire(m, m.newUntitled())
	fire(m, m.newUntitled())
	press(m, "h", "i")

	x, y := m.mainX()+m.mainW()/2, m.stripY()

	click(m, x, y, tea.MouseLeft)

	if !m.pv.untitled() {
		t.Fatal("one click on the strip changes nothing")
	}

	click(m, x, y, tea.MouseLeft)

	out := checkWidths(t, m)
	if m.pv.kind != "" || len(m.editors) != 2 || !strings.Contains(out, "New worktree") {
		t.Fatalf("the welcome screen over two tabs: kind %q, %d tabs\n%s", m.pv.kind, len(m.editors), out)
	}

	for _, it := range m.commands() {
		if it.label == "Close Other Editors" {
			t.Fatal("no tab is active: there are no others")
		}
	}

	fire(m, m.showEditor(1))

	if m.pv.buf == nil || m.pv.buf.text() != "hi" || m.pv.cur.col != 2 {
		t.Fatalf("the tab comes back with its text and cursor: %+v at %+v", m.pv.buf, m.pv.cur)
	}
}

// Over a session it goes the same way, and the session's tab takes it back.
func TestDoubleClickSessionStripShowsWelcome(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.switchSession("s1")

	x, y := m.mainX()+m.mainW()/2, m.stripY()
	click(m, x, y, tea.MouseLeft)
	click(m, x, y, tea.MouseLeft)

	if out := checkWidths(t, m); m.showsSession() || !strings.Contains(out, "New worktree") {
		t.Fatalf("the welcome screen over the session:\n%s", out)
	}

	tab := m.editorTabs()[0]
	click(m, m.stripX()+tab.x+1, y, tea.MouseLeft)

	if !m.showsSession() {
		t.Fatal("its tab shows the session again")
	}
}

// TestSaveAsOverOpenFile: a file open in another tab, in any group, may hold
// unsaved text, and two tabs of one file lose one of them.
func TestSaveAsOverOpenFile(t *testing.T) {
	m := untitledModel(t, "wip")
	path := filepath.Join(m.ws, "a.txt")
	mustWrite(t, path, "one\n")
	fire(m, m.openFile(path, false))
	press(m, "Z")
	fire(m, m.showEditor(0))

	for _, group := range []string{"this", "another"} {
		runCommand(t, m, "editor.saveAs")
		m.modal.input.SetValue(path)
		fire(m, m.key(keyMsg("enter")))

		if got := mustRead(t, path); got != "one\n" || !m.pv.untitled() || m.modal != nil || !strings.Contains(m.msg, "is open") {
			t.Fatalf("open in %s group: %q on disk, %q", group, got, m.msg)
		}

		if group == "this" {
			_ = m.splitEditor(sideRight)
			fire(m, m.newUntitled())
			press(m, "x")
		}
	}
}

// bootDaemon runs a daemon of the test's own and returns what starts it again
// on the same files once closed.
func bootDaemon(t *testing.T) (*daemon.Daemon, func() *daemon.Daemon) {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("PANDO_RUNTIME_DIR", filepath.Join(dir, "run"))
	mustMkdir(t, proto.Dir())

	boot := func() *daemon.Daemon {
		d, err := daemon.New(filepath.Join(dir, "cfg"), filepath.Join(dir, "cfg"), filepath.Join(dir, "data"))
		if err != nil {
			t.Fatal(err)
		}

		_ = os.Remove(proto.SocketPath()) // a previous boot's, if any

		ln, err := net.Listen("unix", proto.SocketPath())
		if err != nil {
			t.Fatal(err)
		}

		go func() { _ = d.Serve(ln) }() // Close ends it

		t.Cleanup(d.Close)

		if err := proto.Call("ping", nil, nil); err != nil { // it serves: Close ends one that does
			t.Fatal(err)
		}

		return d
	}

	return boot(), boot
}

// keptDrafts is the unsaved text the daemon holds of ws, by draft key.
func keptDrafts(t *testing.T, ws string) map[string]string {
	t.Helper()

	var ds []proto.Draft
	if err := proto.Call("draft.list", map[string]string{"ws": ws}, &ds); err != nil {
		t.Fatal(err)
	}

	out := map[string]string{}
	for _, d := range ds {
		out[d.Key()] = d.Text
	}

	return out
}

// refuseDrafts puts a daemon whose disk is full in a closed one's place: it
// takes no draft and lists none.
func refuseDrafts(t *testing.T) {
	t.Helper()

	_ = os.Remove(proto.SocketPath()) // Close may have

	ln, err := net.Listen("unix", proto.SocketPath())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			var req proto.Request

			_ = json.NewDecoder(conn).Decode(&req)

			resp := proto.Response{Result: json.RawMessage("null")}
			if req.Method == "draft.set" {
				resp = proto.Response{Error: "no space left on device"}
			}

			_ = json.NewEncoder(conn).Encode(resp)
			_ = conn.Close()
		}
	}()
}

// TestDraftsOutliveADaemonGone: what is typed, saved or left behind while the
// daemon is away reaches the one that comes back, with no key pressed.
func TestDraftsOutliveADaemonGone(t *testing.T) {
	t.Run("typed", func(t *testing.T) {
		d, boot := bootDaemon(t)
		m := untitledModel(t, "one")
		fireAll(m, m.saveDrafts())

		d.Close()
		press(m, "2")
		fireAll(m, m.saveDrafts())
		fireAll(m, m.saveDrafts())
		boot()
		fireAll(m, m.saveDrafts())

		if got := keptDrafts(t, m.ws)["untitled:"+m.pv.name]; got != "one2\n" {
			t.Fatalf("the daemon back holds %q", got)
		}

		if m.saveDrafts() != nil {
			t.Fatal("what the daemon took is sent again")
		}
	})

	t.Run("typed, then saved", func(t *testing.T) {
		d, boot := bootDaemon(t)
		m, path := editorModel(t, "a.go", "package a\n")
		m.editors, m.edIdx = []preview{m.pv.snapshot()}, 0
		press(m, "X")
		fireAll(m, m.saveDrafts())

		d.Close()
		press(m, "Y")
		fireAll(m, m.saveDrafts())
		press(m, "ctrl+s")
		boot()

		kept := proto.Draft{WS: m.ws, Path: path, Text: keptDrafts(t, m.ws)[path]}
		m.Update(draftsMsg{kept}) // listed only now, before the next tick

		if m.pv.dirty() || kept.Text == "" {
			t.Fatalf("the draft %q is over the saved file", kept.Text)
		}

		fireAll(m, m.saveDrafts())

		if got := keptDrafts(t, m.ws); mustRead(t, path) != "XYpackage a\n" || len(got) != 0 {
			t.Fatalf("a saved file still has a draft: %q", got)
		}
	})

	t.Run("closed without saving", func(t *testing.T) {
		d, boot := bootDaemon(t)
		m := untitledModel(t, "one")
		fireAll(m, m.saveDrafts())

		d.Close()
		fireAll(m, m.forgetDraft(m.pv))
		m.editors, m.edIdx = nil, -1
		m.pv.close(m)
		boot()
		fireAll(m, m.saveDrafts())

		if got := keptDrafts(t, m.ws); len(got) != 0 {
			t.Fatalf("a closed tab still has a draft: %q", got)
		}
	})
}

// TestNewestDraftWins: a worktree is left with a draft the daemon did not
// take, and its file is edited once back. Nothing sent for the older text comes
// over the new one.
func TestNewestDraftWins(t *testing.T) {
	for _, c := range []struct {
		name        string
		closed      bool // the tab closed without saving, else typed into
		back        []string
		draft, file string
	}{
		{"typed again", false, []string{"N"}, "XNpackage a\n", "package a\n"},
		{"closed, then typed", true, []string{"N"}, "Npackage a\n", "package a\n"},
		{"saved", false, []string{"N", "ctrl+s"}, "", "XNpackage a\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var later []tea.Cmd // what the answers lead to, a send that waits among them, runs last

			d, boot := bootDaemon(t)
			m, path := editorModel(t, "a.go", "package a\n")
			run := func(cmd tea.Cmd) {
				for _, msg := range runAll(cmd) {
					_, next := m.Update(msg)
					later = append(later, next)
				}
			}

			press(m, "X")

			if c.closed {
				run(m.saveDrafts())
			}

			d.Close()
			refuseDrafts(t)

			if c.closed {
				run(m.forgetDraft(m.pv))
				m.editors, m.edIdx = nil, -1
				m.pv.close(m)
			}

			from := m.ws
			run(m.saveDrafts())
			run(m.switchWorkspace(t.TempDir()))
			run(m.switchWorkspace(from))
			run(m.openFile(path, false))
			press(m, c.back...)
			boot()
			run(m.saveDrafts())

			for _, cmd := range later {
				fireAll(m, cmd)
			}

			fireAll(m, m.saveDrafts())

			if got := keptDrafts(t, m.ws)[path]; got != c.draft || got != m.pv.unsaved() || mustRead(t, path) != c.file {
				t.Fatalf("the daemon has %q, the editor %q, the file %q", got, m.pv.unsaved(), mustRead(t, path))
			}
		})
	}
}

// TestDraftsSentInOrder: text typed while the text before it is on its way is
// sent after it, and the answer to an older one does not count for it, though
// it may be the same again. A list waits for what was sent before it.
func TestDraftsSentInOrder(t *testing.T) {
	bootDaemon(t)

	m := untitledModel(t, "one")
	sends := []tea.Cmd{m.saveDrafts()}

	for _, key := range []string{"2", "backspace", "2"} {
		press(m, key)

		sends = append(sends, m.saveDrafts())
	}

	for _, answer := range lastFirst(sends...) {
		if len(m.unsent) != 1 {
			t.Fatalf("not taken yet: %v", m.unsent)
		}

		m.Update(<-answer)
	}

	if got := keptDrafts(t, m.ws)["untitled:"+m.pv.name]; got != "one2\n" || len(m.unsent) != 0 {
		t.Fatalf("the daemon holds %q, not taken yet: %v", got, m.unsent)
	}

	list := lastFirst(m.forgetDraft(m.pv), m.loadDrafts())[1]
	if ds, ok := (<-list).(draftsMsg); !ok || len(ds) != 0 {
		t.Fatalf("a tab closed without saving is listed: %+v", ds)
	}
}

// lastFirst starts commands from the last, with the time to overtake those
// before it, and returns where their messages come.
func lastFirst(cmds ...tea.Cmd) []chan tea.Msg {
	answers := make([]chan tea.Msg, len(cmds))

	for i, cmd := range slices.Backward(cmds) {
		answers[i] = make(chan tea.Msg, 1)

		go func() { answers[i] <- cmd() }()

		time.Sleep(20 * time.Millisecond)
	}

	return answers
}

// TestDraftsListedAgain: a daemon that goes away under the question lists the
// drafts once it is back.
func TestDraftsListedAgain(t *testing.T) {
	d, boot := bootDaemon(t)
	m := untitledModel(t, "one")
	fireAll(m, m.saveDrafts())
	d.Close()

	_ = os.Remove(proto.SocketPath()) // Close may have

	going, err := net.Listen("unix", proto.SocketPath())
	if err != nil {
		t.Fatal(err)
	}

	answer := make(chan tea.Msg, 1)

	go func() { answer <- m.loadDrafts()() }()

	conn, err := going.Accept()
	if err != nil {
		t.Fatal(err)
	}

	_ = conn.Close()
	_ = going.Close()

	boot()

	if ds, ok := (<-answer).(draftsMsg); !ok || len(ds) != 1 {
		t.Fatalf("the daemon back lists %+v", ds)
	}
}

// TestQuitKeepsUnsavedText: pando quits once the daemon has the unsaved text;
// where it does not take it, Quit anyway is asked first.
func TestQuitKeepsUnsavedText(t *testing.T) {
	d, boot := bootDaemon(t)
	m := untitledModel(t, "one")

	if !quits(m, m.quit()) || keptDrafts(t, m.ws)["untitled:"+m.pv.name] != "one\n" {
		t.Fatal("quitting keeps the text")
	}

	d.Close()
	press(m, "2")

	if quits(m, m.quit()) || m.modal == nil {
		t.Fatal("quit with no daemon and no question")
	}

	if !quits(m, m.modal.items[0].run(m)) {
		t.Fatal("Quit anyway quits")
	}

	boot()

	if !quits(m, m.quit()) || keptDrafts(t, m.ws)["untitled:"+m.pv.name] != "one2\n" {
		t.Fatal("quitting with the daemon back keeps the text")
	}
}

// TestQuitAsksForAWorkspaceLeft: the text the daemon did not take may be of a
// worktree left since.
func TestQuitAsksForAWorkspaceLeft(t *testing.T) {
	d, boot := bootDaemon(t)
	m := untitledModel(t, "one")
	from, key := m.ws, "untitled:"+m.pv.name

	d.Close()
	refuseDrafts(t)
	fireAll(m, m.switchWorkspace(t.TempDir()))

	if quits(m, m.quit()) || m.modal == nil {
		t.Fatal("quit without the text of the worktree left, and no question")
	}

	boot()

	if !quits(m, m.quit()) || keptDrafts(t, from)[key] != "one\n" {
		t.Fatal("quitting with the daemon back keeps the text")
	}
}

// TestQuitWaitsForTheAnswer: a draft on its way is not one the daemon has.
func TestQuitWaitsForTheAnswer(t *testing.T) {
	d, _ := bootDaemon(t)
	d.Close()

	_ = os.Remove(proto.SocketPath()) // Close may have

	held, err := net.Listen("unix", proto.SocketPath())
	if err != nil {
		t.Fatal(err)
	}

	m := untitledModel(t, "one")
	tick, quit := m.saveDrafts(), make(chan bool)

	go tick()

	conn, err := held.Accept()
	if err != nil {
		t.Fatal(err)
	}

	go func() { quit <- quits(m, m.quit()) }()

	select {
	case <-quit:
		t.Fatal("quit, or asked, before the answer")
	case <-time.After(50 * time.Millisecond): // it has the time to
	}

	_ = held.Close()
	_ = conn.Close() // the daemon ends without one

	if <-quit || m.modal == nil {
		t.Fatal("quit before the daemon had the text, and no question")
	}
}

// TestQuitSendsTheLastKeys: what is typed while quitting waits for the text
// before it is sent too, without a question.
func TestQuitSendsTheLastKeys(t *testing.T) {
	bootDaemon(t)

	m := untitledModel(t, "one")
	quit := m.quit()

	press(m, "!")

	if !quits(m, quit) || keptDrafts(t, m.ws)["untitled:"+m.pv.name] != "one!\n" {
		t.Fatalf("asked %v, the daemon has %q", m.modal != nil, keptDrafts(t, m.ws))
	}
}

// TestUntitledOfTwoTUIs: the untitled text of two TUIs on one workspace is
// kept apart, though the tabs of both read Untitled-1, and a TUI started
// later has both.
func TestUntitledOfTwoTUIs(t *testing.T) {
	bootDaemon(t)

	a, b := untitledModel(t, "from a"), untitledModel(t, "from b")
	b.ws = a.ws

	fireAll(a, a.saveDrafts())
	fireAll(b, b.saveDrafts())

	later := New(a.st, a.wss, nil, a.ws, nil)
	later.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	fireAll(later, later.loadDrafts())

	if n := strings.Count(checkWidths(t, later), "Untitled-1 ●"); n != 2 || later.dirtyEditors() != 2 {
		t.Fatalf("%d tabs read Untitled-1, %d have unsaved text", n, later.dirtyEditors())
	}

	fire(later, later.newUntitled())

	if name, _ := later.pv.label(later.ws); name != "Untitled-2" {
		t.Fatalf("the next one is %q", name)
	}
}
