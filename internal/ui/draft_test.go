package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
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

	if m.pv.name != "Untitled-1" || m.pv.path != "" {
		t.Fatalf("name %q path %q", m.pv.name, m.pv.path)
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

	if m.pv.name != "Untitled-2" || len(m.editors) != 2 {
		t.Fatalf("second untitled %q, %d editors", m.pv.name, len(m.editors))
	}

	send(m, keyMsg("ctrl+tab"))

	if m.pv.name != "Untitled-1" || m.pv.buf.text() != "hello" {
		t.Fatalf("back to %q with %q", m.pv.name, m.pv.buf.text())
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
	m := untitledModel(t, "draft text")
	readme := filepath.Join(m.ws, "README.md")
	fire(m, m.openFile(readme, false))
	press(m, "X") // unsaved edit to a file that exists

	// What the tick sends the daemon.
	if cmd := m.saveDrafts(); cmd == nil {
		t.Fatal("unsaved text is sent")
	}

	if got := m.savedDrafts; len(got) != 2 || got["untitled:Untitled-1"] != "draft text\n" || got[readme] != "X# hi\n" {
		t.Fatalf("drafts %v", got)
	}

	if m.saveDrafts() != nil {
		t.Fatal("unchanged drafts are not sent again")
	}

	// A saved editor stops having a draft.
	press(m, "ctrl+s")

	if m.saveDrafts() == nil || len(m.savedDrafts) != 1 {
		t.Fatalf("after saving: %v", m.savedDrafts)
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
	m2.Update(draftsMsg([]proto.Draft{{WS: m.ws, Name: "Untitled-1", Text: "draft text"}}))

	i := 0
	if m2.editors[1].name == "Untitled-1" {
		i = 1
	}

	if m2.editors[i].name != "Untitled-1" {
		t.Fatalf("no untitled tab: %+v", m2.editors)
	}

	fire(m2, m2.showEditor(i))

	if m2.pv.name != "Untitled-1" || m2.pv.buf.text() != "draft text" || !m2.pv.dirty() {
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

	// A draft for a file that is gone is dropped rather than reopened.
	m2 := testModelSized(t, 100, 24)
	m2.Update(draftsMsg([]proto.Draft{{WS: m2.ws, Path: filepath.Join(m2.ws, "gone.go"), Text: "x"}}))

	if len(m2.editors) != 0 {
		t.Fatalf("reopened a file that is gone: %+v", m2.editors)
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

// editor_limit drops the least recently used tab, which must never be one
// holding unsaved text: the tab going takes its draft with it.
func TestStripLRUSkipsUnsavedEditors(t *testing.T) {
	m := testModelSized(t, 100, 24)
	m.sess, m.focus = "", onMain
	m.st.Settings.EdLimit = 20
	fire(m, m.newUntitled())
	press(m, "k", "e", "e", "p")

	for i := range 25 {
		p := filepath.Join(m.ws, fmt.Sprintf("f%d.go", i))
		mustWrite(t, p, "package f\n")
		fire(m, m.openFile(p, false))
	}

	if len(m.editors) != 20 {
		t.Fatalf("%d editors, want the cap", len(m.editors))
	}

	i := slices.IndexFunc(m.editors, func(e preview) bool { return e.name == "Untitled-1" })
	if i < 0 {
		t.Fatal("the unsaved buffer was evicted and its draft would go with it")
	}

	if !m.editors[i].dirty() || m.editors[i].buf.text() != "keep" {
		t.Fatalf("kept but empty: %+v", m.editors[i])
	}
	// edIdx still points at the editor on screen after an eviction.
	if m.editors[m.edIdx].id() != m.pv.id() {
		t.Fatalf("edIdx %d is not the shown editor %q", m.edIdx, m.pv.path)
	}
}

// Close All Editors keeps what is unsaved, as Close Other Editors does.
func TestCloseAllKeepsUnsavedEditors(t *testing.T) {
	m := untitledModel(t, "wip")
	readme := filepath.Join(m.ws, "README.md")
	fire(m, m.openFile(readme, false))
	fire(m, m.closeEditors())

	if len(m.editors) != 1 || m.editors[0].name != "Untitled-1" {
		t.Fatalf("kept %+v", m.editors)
	}

	if m.pv.name != "Untitled-1" || m.pv.buf.text() != "wip" {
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

// editor_limit closes the least recently shown editor, not the oldest tab,
// and a lowered limit applies at once. 0 keeps every tab.
func TestEditorLimit(t *testing.T) {
	m := testModelSized(t, 100, 24)
	m.sess, m.focus = "", onMain
	open := func(name string) {
		p := filepath.Join(m.ws, name)
		mustWrite(t, p, "package f\n")
		fire(m, m.openFile(p, false))
	}
	names := func() []string {
		var out []string
		for _, e := range m.editors {
			out = append(out, filepath.Base(e.path))
		}

		return out
	}

	for _, n := range []string{"a.go", "b.go", "c.go", "d.go"} {
		open(n)
	}

	if len(m.editors) != 4 {
		t.Fatalf("no limit by default: %v", names())
	}

	m.st.Settings.EdLimit = 3
	fire(m, m.showEditor(0)) // a.go is used again: b.go is now the least recent
	m.limitEditors()

	if got := names(); !slices.Equal(got, []string{"a.go", "c.go", "d.go"}) {
		t.Fatalf("lowered to 3: %v", got)
	}

	open("e.go")

	if got := names(); !slices.Equal(got, []string{"a.go", "d.go", "e.go"}) || m.editors[m.edIdx].id() != m.pv.id() {
		t.Fatalf("opening a fourth: %v, active %d", got, m.edIdx)
	}
	// The limit reached, the setting's own state event trims the strip.
	st := m.st
	st.Settings.EdLimit = 1
	m.Update(stateMsg(st))

	if got := names(); !slices.Equal(got, []string{"e.go"}) {
		t.Fatalf("a state event with limit 1: %v", got)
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

// TestWelcomeSaysWhereKeysWork: from a list, whose n is its own, alt+s still
// starts a session, and the text says the area's own keys need it focused.
func TestWelcomeSaysWhereKeysWork(t *testing.T) {
	m := testModelSized(t, 100, 30)
	m.sess, m.focus = "", 0

	if out := checkWidths(t, m); !strings.Contains(out, "click it or ^] first") {
		t.Fatalf("a list has the keyboard, the text does not say so:\n%s", out)
	}

	press(m, "alt+s")

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "New session in ") {
		t.Fatalf("alt+s from a list opens %+v", m.modal)
	}

	m.modal, m.focus = nil, onMain

	if out := checkWidths(t, m); strings.Contains(out, "click it or ^] first") {
		t.Fatalf("the area has the keyboard, the text still asks for it:\n%s", out)
	}
}

// TestWelcomeStaysPutOnFocus: focusing the empty area shortens one line of the
// text, and the block keeps its column rather than recentring on the rest.
func TestWelcomeStaysPutOnFocus(t *testing.T) {
	m := testModelSized(t, 100, 30)
	m.sess, m.focus = "", 0

	col := func() int {
		for _, l := range strings.Split(ansi.Strip(checkWidths(t, m)), "\n") {
			if i := strings.Index(l, "Anywhere:"); i >= 0 {
				return ansi.StringWidth(l[:i])
			}
		}

		t.Fatal("no welcome text")

		return 0
	}

	before := col()
	m.focus = onMain

	if after := col(); after != before {
		t.Fatalf("focus moved the welcome text from column %d to %d", before, after)
	}
}

// TestWelcomePlus: the empty main area has the strip's +, and its menu starts
// a session.
func TestWelcomePlus(t *testing.T) {
	m := testModelSized(t, 100, 24)
	m.sess = ""

	if m.stripH() == 0 {
		t.Fatal("the empty main area has no strip")
	}

	click(m, m.mainX()+m.tabPlus(m.editorTabs(m.mainW()))[0].x+1, m.mainY(), tea.MouseLeft)

	if m.modal == nil {
		t.Fatal("the + opens no menu")
	}

	m.modal.choose(m, slices.IndexFunc(m.modal.items, func(it item) bool { return it.label == "New Session…" }))

	if m.modal == nil || !strings.HasPrefix(m.modal.title, "New session in ") {
		t.Fatalf("New Session asks %+v", m.modal)
	}
}

// A double click past the strip's tabs brings the welcome screen up over
// them; a tab brings its file back, unsaved text and cursor and all.
func TestDoubleClickStripShowsWelcome(t *testing.T) {
	m := testModelSized(t, 120, 30)

	fire(m, m.newUntitled())
	fire(m, m.newUntitled())
	press(m, "h", "i")

	x, y := m.mainX()+m.mainW()/2, m.mainY()

	click(m, x, y, tea.MouseLeft)

	if !m.pv.untitled() {
		t.Fatal("one click on the strip changes nothing")
	}

	click(m, x, y, tea.MouseLeft)

	out := checkWidths(t, m)
	if m.pv.kind != "" || len(m.editors) != 2 || !strings.Contains(out, "alt+s  new session") || !strings.Contains(out, "Pick a tab above") {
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

	x, y := m.mainX()+m.mainW()/2, m.mainY()
	click(m, x, y, tea.MouseLeft)
	click(m, x, y, tea.MouseLeft)

	if out := checkWidths(t, m); m.showsSession() || !strings.Contains(out, "No editor open.") {
		t.Fatalf("the welcome screen over the session:\n%s", out)
	}

	tab := m.editorTabs(m.mainW())[0]
	click(m, m.mainX()+tab.x+1, y, tea.MouseLeft)

	if !m.showsSession() {
		t.Fatal("its tab shows the session again")
	}
}
