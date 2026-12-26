package ui

import (
	"errors"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

func TestBufferSplice(t *testing.T) {
	b := newBuffer("one\ntwo\nthree\n", time.Time{})
	if len(b.lines) != 3 || b.text() != "one\ntwo\nthree" || !b.endNL {
		t.Fatalf("lines = %d, text = %q", len(b.lines), b.text())
	}
	// Insert inside a line, then across lines.
	if end := b.apply(pos{1, 3}, pos{1, 3}, "!", pos{1, 3}); end != (pos{1, 4}) {
		t.Fatalf("insert end = %+v", end)
	}

	if b.text() != "one\ntwo!\nthree" {
		t.Fatalf("after insert: %q", b.text())
	}

	if end := b.apply(pos{0, 1}, pos{2, 2}, "X\nY", pos{0, 1}); end != (pos{1, 1}) {
		t.Fatalf("multiline end = %+v", end)
	}

	if b.text() != "oX\nYree" {
		t.Fatalf("after multiline: %q", b.text())
	}

	if got := b.textIn(pos{0, 1}, pos{1, 1}); got != "X\nY" {
		t.Fatalf("textIn = %q", got)
	}
	// Undo walks back to the original, redo forward again.
	for range 2 {
		if _, ok := b.undo(); !ok {
			t.Fatal("undo ran out early")
		}
	}

	if b.text() != "one\ntwo\nthree" {
		t.Fatalf("after undo: %q", b.text())
	}

	if _, ok := b.undo(); ok {
		t.Fatal("nothing left to undo")
	}

	if _, ok := b.redo(); !ok || b.text() != "one\ntwo!\nthree" {
		t.Fatalf("after redo: %q", b.text())
	}
}

func TestBufferTypingCoalesces(t *testing.T) {
	b := newBuffer("ab\n", time.Time{})

	at := pos{0, 2}
	for _, r := range "cde" {
		at = b.apply(at, at, string(r), at)
	}

	if b.text() != "abcde" || len(b.undos) != 1 {
		t.Fatalf("typing: %q with %d undo steps", b.text(), len(b.undos))
	}

	if p, _ := b.undo(); b.text() != "ab" || p != (pos{0, 2}) {
		t.Fatalf("one undo takes the whole word back: %q at %+v", b.text(), p)
	}
	// A newline breaks the run, so it undoes on its own.
	b.apply(pos{0, 2}, pos{0, 2}, "x", pos{0, 2})
	b.apply(pos{0, 3}, pos{0, 3}, "\n", pos{0, 3})
	b.apply(pos{1, 0}, pos{1, 0}, "y", pos{1, 0})
	b.undo()

	if b.text() != "abx\n" {
		t.Fatalf("after undoing y: %q", b.text())
	}

	b.undo()
	b.undo()

	if b.dirty || b.text() != "ab" {
		t.Fatalf("undo back to the text as read is clean, as VS Code's is: %q dirty %v", b.text(), b.dirty)
	}

	b.redo()

	if !b.dirty {
		t.Fatal("redo from it is an edit again")
	}
}

func TestBufferSave(t *testing.T) {
	dir := t.TempDir()

	path := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(path, []byte("one\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	st, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}

	b := newBuffer("one\n", st.ModTime())
	b.apply(pos{0, 3}, pos{0, 3}, "!", pos{0, 3})

	if err := b.save(path, false); err != nil {
		t.Fatal(err)
	}

	if got := mustRead(t, path); got != "one!\n" || b.dirty {
		t.Fatalf("saved %q, dirty=%v", got, b.dirty)
	}

	if st, err := os.Stat(path); err != nil {
		t.Fatalf("stat %s: %v", path, err)
	} else if st.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 600", st.Mode().Perm())
	}
	// Someone else writes: the save refuses until it is forced.
	mustWrite(t, path, "theirs\n")
	touch(t, path)
	b.apply(pos{0, 4}, pos{0, 4}, "?", pos{0, 4})

	if err := b.save(path, false); !errors.Is(err, errChangedOnDisk) {
		t.Fatalf("save over a changed file = %v, want %v", err, errChangedOnDisk)
	}

	if err := b.save(path, true); err != nil {
		t.Fatal(err)
	}

	if got := mustRead(t, path); got != "one!?\n" {
		t.Fatalf("forced save wrote %q", got)
	}
}

// editorModel is a file preview with a real file behind it, ready to type in.
func editorModel(tb testing.TB, name, text string) (*Model, string) {
	tb.Helper()
	m := testModelSized(tb, 120, 30)
	path := filepath.Join(m.ws, name)
	mustWrite(tb, path, text)
	st, _ := os.Stat(path)
	lines, plain, meta, numW := render(pvFile, path, text, true)
	m.pv = preview{kind: pvFile, path: path}
	m.preview, m.focus = true, onMain
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: text, mod: st.ModTime(), lines: lines, plain: plain, meta: meta, numW: numW})
	m.editors, m.edIdx = []preview{m.pv.snapshot()}, 0 // the strip is where the dot shows

	return m, path
}

func TestEditorTyping(t *testing.T) {
	m, path := editorModel(t, "a.go", "package a\n\nfunc A() {}\n")
	if !m.pv.editable() {
		t.Fatal("a file preview is an editor")
	}
	// Letters type instead of running commands, and the tab is marked dirty.
	m.pv.cur = pos{2, 12}
	press(m, "/", "/", " ", "h", "i")

	if got := string(m.pv.buf.line(2)); got != "func A() {}// hi" {
		t.Fatalf("typed line = %q", got)
	}

	if !m.pv.dirty() || !strings.Contains(checkWidths(t, m), "●") {
		t.Fatalf("dirty=%v, the tab shows a dot", m.pv.dirty())
	}
	// The highlighter ran again, so the view matches the buffer.
	if string(m.pv.plain[2]) != "func A() {}// hi" {
		t.Fatalf("view line = %q", string(m.pv.plain[2]))
	}
	// ⏎ keeps the indent, ⌫ joins lines back.
	m.pv.cur = pos{2, 0}
	press(m, "tab", "x", "enter", "y")

	if got := m.pv.buf.text(); got != "package a\n\n\tx\n\tyfunc A() {}// hi" {
		t.Fatalf("after enter: %q", got)
	}

	press(m, "backspace", "backspace")

	if got := string(m.pv.buf.line(3)); got != "func A() {}// hi" { // 'y' then the indent tab
		t.Fatalf("after backspace: %q", got)
	}
	// ⌃z walks the typing back, ⌃s writes the file.
	for range 20 {
		if _, ok := m.pv.buf.undo(); !ok {
			break
		}
	}

	m.pv.refreshAll()

	if got := m.pv.buf.text(); got != "package a\n\nfunc A() {}" {
		t.Fatalf("undone to %q", got)
	}

	press(m, "ctrl+s")

	if b, _ := os.ReadFile(path); string(b) != "package a\n\nfunc A() {}\n" || m.pv.dirty() {
		t.Fatalf("saved %q dirty=%v", b, m.pv.dirty())
	}
}

func TestEditorLineOps(t *testing.T) {
	m, _ := editorModel(t, "b.py", "one\ntwo\nthree\n")
	m.pv.cur = pos{1, 0}
	press(m, "ctrl+d") // duplicate

	if got := m.pv.buf.text(); got != "one\ntwo\ntwo\nthree" {
		t.Fatalf("duplicate: %q", got)
	}

	press(m, "alt+down") // move it down

	if got := m.pv.buf.text(); got != "one\ntwo\nthree\ntwo" {
		t.Fatalf("move down: %q", got)
	}

	m.pv.cur = pos{3, 0}
	press(m, "ctrl+shift+k") // delete the line

	if got := m.pv.buf.text(); got != "one\ntwo\nthree" {
		t.Fatalf("delete line: %q", got)
	}

	m.pv.cur = pos{1, 0}
	press(m, "ctrl+shift+d") // the same, by its other name

	if got := m.pv.buf.text(); got != "one\nthree" {
		t.Fatalf("delete line, ctrl+shift+d: %q", got)
	}

	press(m, "ctrl+z")
	// ⌃/ comments with the language's marker and toggles back.
	m.pv.cur = pos{0, 0}
	press(m, "ctrl+/")

	if got := string(m.pv.buf.line(0)); got != "# one" {
		t.Fatalf("commented = %q", got)
	}

	press(m, "ctrl+/")

	if got := string(m.pv.buf.line(0)); got != "one" {
		t.Fatalf("uncommented = %q", got)
	}
}

func TestEditorCopyLines(t *testing.T) {
	m, _ := editorModel(t, "c.py", "one\ntwo\nthree\n")
	m.pv.cur = pos{1, 0}
	press(m, "alt+shift+down") // the cursor follows the copy

	if got := m.pv.buf.text(); got != "one\ntwo\ntwo\nthree" || m.pv.cur != (pos{2, 0}) {
		t.Fatalf("copy down: %q cur %v", got, m.pv.cur)
	}

	press(m, "alt+shift+up") // the cursor stays

	if got := m.pv.buf.text(); got != "one\ntwo\ntwo\ntwo\nthree" || m.pv.cur != (pos{2, 0}) {
		t.Fatalf("copy up: %q cur %v", got, m.pv.cur)
	}
	// A selection ending at column 0 leaves that line out; the selection lands on the copy.
	m.pv.anchor, m.pv.cur = &pos{0, 1}, pos{2, 0}
	press(m, "alt+shift+down")

	if got := m.pv.buf.text(); got != "one\ntwo\none\ntwo\ntwo\ntwo\nthree" {
		t.Fatalf("copy selection down: %q", got)
	}

	if m.pv.anchor == nil || *m.pv.anchor != (pos{2, 1}) || m.pv.cur != (pos{4, 0}) || m.pv.selectedText() != "ne\ntwo\n" {
		t.Fatalf("selection after copy: anchor %v cur %v %q", m.pv.anchor, m.pv.cur, m.pv.selectedText())
	}

	press(m, "ctrl+z") // one undo step

	if got := m.pv.buf.text(); got != "one\ntwo\ntwo\ntwo\nthree" {
		t.Fatalf("undo: %q", got)
	}
}

func TestEditorGuards(t *testing.T) {
	m, path := editorModel(t, "c.go", "package c\n")
	m.editors, m.edIdx = []preview{m.pv.snapshot()}, 0
	// A dirty editor is not overwritten by the periodic reload.
	press(m, "x")

	if cmd := m.pv.reloadIfLive(m); cmd != nil {
		t.Fatal("a dirty editor ignores the reload tick")
	}
	// Closing it asks first.
	if cmd := m.closeEditor(m.edIdx); cmd != nil || m.modal == nil {
		t.Fatalf("closing a dirty editor asks: %+v", m.modal)
	}

	m.modal = nil
	// A foreign write is not clobbered silently.
	mustWrite(t, path, "package c // theirs\n")
	touch(t, path)
	m.pv.save(m, false)

	if m.modal == nil || !strings.Contains(m.modal.title, "changed on disk") {
		t.Fatalf("save over a foreign write asks: %+v", m.modal)
	}
	// Diffs and revisions stay read-only.
	m.pv.kind = "diff"
	if m.pv.editable() {
		t.Fatal("a diff is not editable")
	}
}

// Unsaved text follows the editor: switching tabs, reopening, even the
// periodic reload leave it alone.
func TestEditorKeepsUnsavedText(t *testing.T) {
	m, path := editorModel(t, "d.go", "package d\n")
	m.editors, m.edIdx = []preview{m.pv.snapshot()}, 0
	press(m, "x")

	if !m.pv.dirty() {
		t.Fatal("typing makes it dirty")
	}
	// A reload of the same file keeps the buffer and redraws from it.
	st, _ := os.Stat(path)
	lines, plain, _, numW := render(pvFile, path, "package d\n", true)
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: "package d\n", mod: st.ModTime(), lines: lines, plain: plain, numW: numW})

	if !m.pv.dirty() || m.pv.buf.text() != "xpackage d" || string(m.pv.plain[0]) != "xpackage d" {
		t.Fatalf("reload lost the edit: dirty=%v text=%q view=%q", m.pv.dirty(), m.pv.buf.text(), string(m.pv.plain[0]))
	}
	// So does opening the same file again through the tab strip.
	snap := m.pv.snapshot()
	m.pv = preview{}
	m.pv = snap
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: "package d\n", mod: st.ModTime(), lines: lines, plain: plain, numW: numW})

	if m.pv.buf.text() != "xpackage d" {
		t.Fatalf("reopening lost the edit: %q", m.pv.buf.text())
	}
}

func TestQuitWarnsAboutUnsavedFiles(t *testing.T) {
	m, path := editorModel(t, "e.go", "package e\n")
	m.editors, m.edIdx = []preview{m.pv.snapshot()}, 0
	press(m, "x")
	m.focus = 0
	press(m, "q")

	if m.modal == nil || !strings.Contains(m.modal.title, "1 file unsaved") {
		t.Fatalf("quit warns: %+v", m.modal)
	}
	// Save all writes them before going.
	m.saveAll()

	if b, _ := os.ReadFile(path); string(b) != "xpackage e\n" || m.pv.dirty() {
		t.Fatalf("save all wrote %q dirty=%v", b, m.pv.dirty())
	}
}

// TestWordHighlight is VS Code's occurrence highlight: the word under the
// cursor is painted wherever else it stands, and a selection turns it off.
func TestWordHighlight(t *testing.T) {
	m, _ := editorModel(t, "a.go", "package a\n\nvar total, totals int\n\nfunc f() { total = 1 }\n")
	m.pv.setCursor(m, pos{2, 5}) // inside "total"

	if got := string(m.pv.hlWord()); got != "total" {
		t.Fatalf("word under the cursor = %q", got)
	}

	m.pv.hl = m.pv.hlWord()
	// "totals" is a longer word, so it does not count as an occurrence.
	if spans := m.pv.rowIn(vrow{line: 2, to: len(m.pv.plain[2])}, m.pvW()).spans; len(spans) != 1 || spans[0] != (cellSpan{4, 9, pal.wordHiBg}) {
		t.Fatalf("spans on the declaration = %v", spans)
	}

	if spans := m.pv.rowIn(vrow{line: 4, to: len(m.pv.plain[4])}, m.pvW()).spans; len(spans) != 1 {
		t.Fatalf("spans on the use = %v", spans)
	}
	// A selection replaces it, and a single letter is not worth painting.
	m.pv.anchor = &pos{2, 4}
	if m.pv.hlWord() != nil {
		t.Fatal("a selection still highlighted a word")
	}

	m.pv.anchor = nil
	m.pv.setCursor(m, pos{4, 13})
	m.pv.plain[4] = []rune("func f() { x = 1 }")
	m.pv.setCursor(m, pos{4, 11})

	if got := m.pv.hlWord(); got != nil {
		t.Fatalf("one letter highlighted: %q", string(got))
	}
}

// ctrl+up and ctrl+down scroll the view and leave the cursor alone.
func TestScrollLineKeys(t *testing.T) {
	m, _ := editorModel(t, "a.go", "package a\n"+strings.Repeat("// line\n", 200))
	m.pv.setCursor(m, pos{0, 0})
	cur, top := m.pv.cur, m.pv.top
	press(m, "ctrl+down")
	press(m, "ctrl+down")

	if m.pv.top != top+2 || m.pv.cur != cur {
		t.Fatalf("ctrl+down: top %d→%d, cursor %+v", top, m.pv.top, m.pv.cur)
	}

	press(m, "ctrl+up")

	if m.pv.top != top+1 {
		t.Fatalf("ctrl+up: top = %d", m.pv.top)
	}
}

// The highlight follows the cursor onto a name the file uses, and stays away
// while one is being typed — VS Code cancels its word highlighter on a change.
func TestWordHighlightNotWhileTyping(t *testing.T) {
	m, _ := editorModel(t, "a.go", "package a\n\nvar total int\n\nfunc f() { total = 1 }\n")
	m.pv.setCursor(m, pos{4, 15}) // inside "total", where it is used

	if got := string(m.pv.hlWord()); got != "total" {
		t.Fatalf("moving onto a used name highlights it: %q", got)
	}

	// Typing a new name does not light it up, however long it grows.
	m.pv.setCursor(m, pos{1, 0})

	for _, r := range []string{"d", "s", "a", "d"} {
		press(m, r)

		if got := m.pv.hlWord(); got != nil {
			t.Fatalf("highlighted %q while it was being typed", string(got))
		}
	}

	if string(m.pv.buf.line(1)) != "dsad" {
		t.Fatalf("typed %q", string(m.pv.buf.line(1)))
	}
	// It stands nowhere else, so moving over it lights nothing either.
	press(m, "left")

	if got := m.pv.hlWord(); got != nil {
		t.Fatalf("a name used once highlighted: %q", string(got))
	}
	// A name the file does use lights up as soon as the cursor lands on it.
	m.pv.setCursor(m, pos{2, 5})
	press(m, "right")

	if got := string(m.pv.hlWord()); got != "total" {
		t.Fatalf("after moving onto a used name: %q", got)
	}
	// Editing it drops the highlight again, undo included.
	press(m, "x")

	if m.pv.hlWord() != nil {
		t.Fatal("still highlighted after an edit")
	}

	press(m, "ctrl+z")

	if m.pv.hlWord() != nil {
		t.Fatal("still highlighted after an undo")
	}

	press(m, "left")

	if got := string(m.pv.hlWord()); got != "total" {
		t.Fatalf("back after the cursor moved: %q", got)
	}
}

// A jump is the cursor being moved on purpose, so the highlight comes back:
// go to line, a search hit, a symbol and a definition all go through gotoLine.
func TestWordHighlightAfterAJump(t *testing.T) {
	m, _ := editorModel(t, "a.go", "package a\n\nvar total int\n\nfunc f() { total = 1 }\n")
	press(m, "x") // an edit takes the highlight away

	if m.pv.hlWord() != nil {
		t.Fatal("highlighted right after an edit")
	}

	m.pv.gotoLine(m, 4, 15) // onto "total", where it is used

	if got := string(m.pv.hlWord()); got != "total" {
		t.Fatalf("after a jump: %q", got)
	}
}

// A click that the mouse nudges during is still a click: the drag maps the
// pointer through the same rows the click did, the frame's included.
func TestClickWithMotionDoesNotSelectTheNextLine(t *testing.T) {
	m, _ := editorModel(t, "a.go", "package a\n\nfunc A() {}\n\nfunc B() {}\n")
	m.editors, m.edIdx = []preview{m.pv.snapshot()}, 0

	x, y := m.mainX()+m.pv.numW+2, m.mainY()+2 // the third line of the file
	m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})

	clicked := m.pv.cur.line
	if clicked != 2 {
		t.Fatalf("clicked line %d, want 2", clicked)
	}
	// The pointer reports where it already is before the button comes up.
	m.Update(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})

	if _, _, ok := m.pv.selection(); ok {
		a, b, _ := m.pv.selection()
		t.Errorf("a click selected %v-%v", a, b)
	}

	if m.pv.cur.line != clicked {
		t.Errorf("the cursor moved to line %d, want %d", m.pv.cur.line, clicked)
	}
}

// TestRenderWhitespace is render_whitespace, VS Code's modes: a space drawn
// as ·, a tab as → over the four cells it takes, in the whitespace color.
// TestIndentGuides draws VS Code's indent guides in the editor: a │ at each
// level past the first, which would rule the code's left edge, on through a blank line inside a block, the block around the
// cursor's in indent_guide's color, a selected one on the selection, and
// render_whitespace's arrow beside it; a file indented by 2 spaces gets one
// every 2 cells.
func TestIndentGuides(t *testing.T) {
	m, _ := editorModel(t, "a.go", "package a\n\nfunc A() {\n\tif x {\n\t\ty()\n\n\t\tz()\n\t}\n}\n")
	m.pv.cur = pos{4, tabW * 2} // on y()

	checkWidths(t, m)

	rows := strings.Split(m.View().Content, "\n")
	row := func(text string) string {
		t.Helper()

		for _, r := range rows {
			if strings.Contains(ansi.Strip(r), text) {
				return r
			}
		}

		t.Fatalf("no row with %q", text)

		return ""
	}

	rule, top := "│"+strings.Repeat(" ", tabW-1), blank(tabW)
	if y := row("y()"); !strings.Contains(ansi.Strip(y), top+rule+"y()") || !strings.Contains(y, fgParams(pal.indentGuide)+"m│") {
		t.Fatalf("the if's guide before y(), lit, none at the top level: %q", y)
	}

	if !strings.Contains(ansi.Strip(row("}")), top+"}") || strings.Contains(ansi.Strip(row(top+"}")), "│"+strings.Repeat(" ", tabW-1)+"}") {
		t.Fatal("the if's closing brace, at the top level, has no guide")
	}

	blankRow := ansi.Strip(rows[slices.IndexFunc(rows, func(r string) bool { return strings.Contains(ansi.Strip(r), "y()") })+1])
	if !strings.Contains(blankRow, top+"│") {
		t.Fatalf("the blank line inside the if carries its guides: %q", blankRow)
	}

	m.pv.cur = pos{4, 0} // one level deeper: the guides counted again for the edited text
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	rows = strings.Split(m.View().Content, "\n")

	if y := ansi.Strip(row("y()")); !strings.Contains(y, top+rule+rule+"y()") {
		t.Fatalf("an edit's guides: %q", y)
	}

	m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
	m.pv.cur = pos{4, tabW * 2}
	rows = strings.Split(m.View().Content, "\n")

	m.pv.anchor = &pos{3, 0} // selected, a guide keeps the selection under it
	rows = strings.Split(m.View().Content, "\n")

	if y := row("y()"); !strings.Contains(y, bgParams(pal.textSelBg)+"m│") {
		t.Fatalf("a selected guide: %q", y)
	}

	if y := ansi.Strip(row("y()")); !strings.Contains(y, "→   │→  y()") {
		t.Fatalf("a guide takes its cell, a tab's arrow moving beside it: %q", y)
	}

	m, _ = editorModel(t, "a.ts", "function f() {\n  if (x) {\n    y();\n  }\n}\n")
	if y := checkWidths(t, m); !strings.Contains(y, "  │ y();") {
		t.Fatalf("2 spaces, a guide every 2 cells:\n%s", y)
	}

	// A diagram's line far to the right, in a file indented by 1, has a
	// guide in every cell: the row grows by a guide's bytes with each, where
	// it once doubled and a line 47 cells in froze the window. 17 levels
	// fail in megabytes, not in all the memory there is.
	bar := fg(pal.whitespace).Render("│")

	var b brush

	b.start()

	b.pad(18, 0)
	b.put(17, "│", plain)

	in := rowIn{rowKey: rowKey{lv: 17, unit: 1}}
	in.drawGuides(&b, 0, 80, 0, 0)

	deep := b.row(0)
	if got := ansi.Strip(deep); got != " "+strings.Repeat("│", 17) {
		t.Fatalf("17 guides a cell apart: %q", got)
	}

	if len(deep) > 17*len(bar)*4 {
		t.Fatalf("17 guides take %d bytes, a guide %d", len(deep), len(bar))
	}

	// A selection's dots between the guides stay one run of marks: a run a
	// guide brought its escapes to every guide after it.
	m, _ = editorModel(t, "b.ts", "function f() {\n  if (x) {\n    y();\n  }\n"+blank(60)+"z();\n}\n")
	m.pv.anchor, m.pv.cur = &pos{4, 0}, pos{4, len(m.pv.plain[4])}
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 30})
	m.View()

	z := m.pv.renderRow(vrow{line: 4, from: 0, to: len(m.pv.plain[4])}, m.pvW())
	if n := strings.Count(ansi.Strip(z), "│"); n != 29 || len(z) > n*len(bar)*4 {
		t.Fatalf("%d guides among the dots take %d bytes, a guide %d: %q", n, len(z), len(bar), ansi.Strip(z))
	}
}

// A selection shows its blanks, a space as ·, a tab as →, and nothing else does.
func TestRenderWhitespace(t *testing.T) {
	m, _ := editorModel(t, "w.txt", "\tif a  b c \n")
	line := m.pv.plain[0] // "    if a  b c "

	shown := func() string {
		t.Helper()

		row := ansi.Strip(m.pv.renderRow(vrow{line: 0, to: len(line)}, m.pvW()))

		return string([]rune(row)[m.pv.gutter():][:len(line)])
	}

	if got := shown(); got != "    if a  b c " {
		t.Errorf("without a selection: %q", got)
	}

	m.pv.anchor, m.pv.cur = &pos{0, 0}, pos{0, len(line)}

	if got := shown(); got != "→   if·a··b·c·" { // the arrow on the tab's first cell
		t.Errorf("the whole line: %q", got)
	}

	m.pv.anchor, m.pv.cur = &pos{0, 6}, pos{0, 10}

	if got := shown(); got != "    if·a··b c " {
		t.Errorf("selection: %q", got)
	}

	if out := checkWidths(t, m); !strings.Contains(out, "if·a··b c") {
		t.Fatalf("a selection shows its blanks:\n%s", out)
	}

	if !strings.Contains(m.View().Content, bgParams(pal.textSelBg)+";"+fgParams(pal.whitespace)) &&
		!strings.Contains(m.View().Content, fgParams(pal.whitespace)+";"+bgParams(pal.textSelBg)) {
		t.Fatal("selected markers keep the whitespace color over the selection")
	}
}

// tab_size is how wide a tab draws: the editor redraws with the cursor and
// the selection on the characters they were on, and the columns a language
// server counts stay the file's own.
func TestTabSize(t *testing.T) {
	t.Cleanup(func() { tabW = 4 })

	m, _ := editorModel(t, "a.go", "\tx := 1\n\t\ty\n")
	if got := string(m.pv.plain[0]); got != "    x := 1" {
		t.Fatalf("a tab draws four wide by default: %q", got)
	}

	m.pv.gotoLine(m, 0, 4)   // on x
	m.pv.anchor = &pos{1, 8} // after the second line's two tabs
	st := m.st
	st.Settings.TabSize = 2
	m.Update(stateMsg(st))

	if got := string(m.pv.plain[0]); got != "  x := 1" {
		t.Fatalf("tab_size 2: %q", got)
	}

	if m.pv.cur != (pos{0, 2}) || *m.pv.anchor != (pos{1, 4}) {
		t.Fatalf("cursor %+v, anchor %+v: not on the characters they were on", m.pv.cur, *m.pv.anchor)
	}

	if docCol("\tx", 2) != 1 || displayCol("\t\ty", 2) != 4 {
		t.Fatal("the file's columns and the drawn ones disagree at tab_size 2")
	}

	checkWidths(t, m)
}

// insert_spaces: the tab key indents to the next tab stop with spaces.
func TestInsertSpaces(t *testing.T) {
	t.Cleanup(func() { tabW = 4 })

	m, _ := editorModel(t, "a.go", "ab\n")
	m.setSettings(map[string]any{"tab_size": 4, "insert_spaces": true})
	m.pv.gotoLine(m, 0, 1)
	press(m, "tab")

	if got := string(m.pv.buf.line(0)); got != "a   b" {
		t.Fatalf("tab at column 1: %q", got)
	}

	m.setSettings(map[string]any{"insert_spaces": false})
	press(m, "tab")

	if got := string(m.pv.buf.line(0)); got != "a   \tb" {
		t.Fatalf("tabs again: %q", got)
	}
}

// TestTabShiftsLines: tab over whole lines indents them and shift+tab takes a
// level back, one undo step each, where it used to type over the selection.
func TestTabShiftsLines(t *testing.T) {
	t.Cleanup(func() { tabW = 4 })

	for _, tc := range []struct {
		name, text string
		spaces     bool
		keys       []string
		want       string
	}{
		{"lines, the last one at its start left out", "one\ntwo\nthree\n", false, []string{"shift+down", "shift+down", "tab"}, "\tone\n\ttwo\nthree\n"},
		{"the selection stays", "one\ntwo\n", false, []string{"right", "shift+down", "tab", "tab"}, "\t\tone\n\t\ttwo\n"},
		{"backwards", "one\ntwo\n", false, []string{"ctrl+end", "shift+up", "shift+up", "tab"}, "\tone\n\ttwo\n"},
		{"an empty line stays empty", "one\n\ntwo\n", false, []string{"shift+down", "shift+down", "shift+end", "tab"}, "\tone\n\n\ttwo\n"},
		{"spaces to the next level", "one\n   two\n    three\n", true, []string{"ctrl+a", "tab"}, "    one\n    two\n        three\n"},
		{"one whole line", "one\n", false, []string{"shift+end", "tab"}, "\tone\n"},
		{"part of a line is typed over", "one\n", false, []string{"shift+right", "tab"}, "\tne\n"},
		{"out", "\t\tone\n\ttwo\nthree\n", false, []string{"ctrl+a", "shift+tab"}, "\tone\ntwo\nthree\n"},
		{"out, between two levels", "      one\n    two\n  three\n", true, []string{"ctrl+a", "shift+tab"}, "    one\ntwo\nthree\n"},
		{"out, the cursor's line", "\tone\n\ttwo\n", false, []string{"end", "shift+tab"}, "one\n\ttwo\n"},
		{"out, a part of a line", "\tone\n", false, []string{"end", "shift+left", "shift+tab"}, "one\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := editorModel(t, "a.txt", tc.text)
			m.setSettings(map[string]any{"tab_size": 4, "insert_spaces": tc.spaces})
			press(m, tc.keys...)

			if got := m.pv.buf.disk(); got != tc.want {
				t.Fatalf("%v wrote %q, want %q", tc.keys, got, tc.want)
			}

			press(m, "ctrl+z")

			if got := m.pv.buf.disk(); tc.keys[len(tc.keys)-2] != "tab" && got != tc.text {
				t.Fatalf("one undo left %q, want %q", got, tc.text)
			}
		})
	}
}

// TestShiftLinesKeepsTheCursor: the cursor and the selection go with the text,
// and nothing to take away leaves the file unchanged.
func TestShiftLinesKeepsTheCursor(t *testing.T) {
	t.Cleanup(func() { tabW = 4 })

	m, _ := editorModel(t, "a.txt", "one\ntwo\n")
	m.setSettings(map[string]any{"tab_size": 4, "insert_spaces": false})
	press(m, "end", "shift+tab")

	if m.pv.dirty() || m.pv.cur != (pos{0, 3}) {
		t.Fatalf("dirty %v, cursor %v", m.pv.dirty(), m.pv.cur)
	}

	press(m, "left", "shift+down", "tab")

	if got := m.pv.selectedText(); got != "e\n    tw" && got != "e\n\ttw" {
		t.Fatalf("selected %q", got)
	}

	press(m, "shift+tab")

	if got := m.pv.selectedText(); got != "e\ntw" {
		t.Fatalf("selected %q", got)
	}

	m.pv.trunc = true // read-only
	press(m, "tab", "shift+tab")

	if got := m.pv.buf.text(); got != "one\ntwo" {
		t.Fatalf("a read-only file became %q", got)
	}
}

// TestSortLines sorts the lines a selection touches, or the whole file
// without one, as VS Code's Sort Lines Ascending does.
func TestSortLines(t *testing.T) {
	m, _ := editorModel(t, "a.txt", "d\nc\nb\na\n")
	m.focus = 0

	m.pv.anchor, m.pv.cur = &pos{1, 0}, pos{3, 0} // c and b: the line it ends on at column 0 stays out
	runCommand(t, m, "editor.sortLinesAscending")

	if got := m.pv.text(); got != "d\nb\nc\na\n" || m.focus != onMain {
		t.Fatalf("selection sorted: %q, focus %d", got, m.focus)
	}

	if a, z, ok := m.pv.selection(); !ok || a != (pos{1, 0}) || z != (pos{3, 0}) {
		t.Fatalf("the selection stays on the sorted lines: %v %v", a, z)
	}

	m.pv.anchor = nil
	runCommand(t, m, "editor.sortLinesAscending")

	if got := m.pv.text(); got != "a\nb\nc\nd\n" {
		t.Fatalf("whole file sorted: %q", got)
	}

	m, _ = editorModel(t, "b.txt", "a\nb\n")
	runCommand(t, m, "editor.sortLinesAscending")

	if m.pv.dirty() {
		t.Fatal("sorted lines are left as they are, the file unchanged")
	}
}

// TestTabMark holds the last cell of a file's tab: blank, ● with unsaved
// changes, and the ✕ that closes it only while the mouse is over the tab.
func TestTabMark(t *testing.T) {
	m, _ := editorModel(t, "a.go", "package a\n")
	mark := func() string {
		checkWidths(t, m)
		return m.editorTabs()[0].mark
	}
	over := func() {
		tab := m.editorTabs()[0]
		m.Update(tea.MouseMotionMsg{X: m.stripX() + tab.x + 1, Y: m.stripY()})
	}
	away := func() { m.Update(tea.MouseMotionMsg{X: m.mainX() + 10, Y: m.mainY() + 3}) }

	if got := mark(); got != " " {
		t.Fatalf("a saved file's tab ends in %q", got)
	}

	over()

	if got := mark(); got != "✕" {
		t.Fatalf("under the mouse it ends in %q", got)
	}

	away()
	press(m, "x")

	if got := mark(); got != "●" {
		t.Fatalf("with unsaved changes it ends in %q", got)
	}

	over()

	if got := mark(); got != "✕" {
		t.Fatalf("an unsaved one under the mouse ends in %q", got)
	}
}

// An empty file opens as a buffer to type into. Its "" matched a fresh
// preview's raw, so the first load counted as unchanged and the file never
// became editable: New File and New Prompt opened a dead tab.
func TestEmptyFileEditable(t *testing.T) {
	m := testModel(t)
	m.focus = onMain
	path := filepath.Join(m.ws, "empty.txt")
	mustWrite(t, path, "")

	fire(m, m.openFile(path, false))
	press(m, "x")

	if got := m.pv.buf; got == nil || got.text() != "x" {
		t.Fatalf("typed into the empty file: %v", got)
	}
}

// TestSaveKeepsLineEndings saves a file as it found it: \\r\\n stays, and
// bytes that are not UTF-8 make it read-only, as a save would replace them.
func TestSaveKeepsLineEndings(t *testing.T) {
	m, path := editorModel(t, "a.txt", "one\r\ntwo\r\n")
	press(m, "X")

	if d := m.pv.draftOf(m.ws); d.Text != "Xone\r\ntwo\r\n" {
		t.Fatalf("draft %q", d.Text)
	}

	press(m, "ctrl+s")

	if got := mustRead(t, path); got != "Xone\r\ntwo\r\n" {
		t.Fatalf("saved %q", got)
	}

	latin := filepath.Join(m.ws, "latin.txt")
	mustWrite(t, latin, "caf\xe9\n")
	fire(m, m.openFile(latin, false))
	press(m, "X")

	if m.pv.dirty() || !strings.Contains(m.msg, "not UTF-8") {
		t.Fatalf("dirty %v, msg %q", m.pv.dirty(), m.msg)
	}
}

// TestLineEndingsNotDoubled formats a \r\n file with a tool that writes \r\n,
// then pastes such lines: the file gets no \r\r\n, and one already formatted
// stays clean.
func TestLineEndingsNotDoubled(t *testing.T) {
	m, path := editorModel(t, "a.txt", "one\r\ntwo\r\n")
	m.st.Settings.Format = map[string][]string{"txt": {"awk", `{ sub(/\r$/, ""); printf "%s\r\n", $0 }`}}
	m.st.Settings.FmtSave = true

	m.pv.formatDoc(m)

	if m.pv.dirty() {
		t.Fatalf("formatting changed nothing, yet it holds %q", m.pv.buf.disk())
	}

	press(m, "X", "ctrl+s")

	if got := mustRead(t, path); got != "Xone\r\ntwo\r\n" {
		t.Fatalf("formatted and saved %q", got)
	}

	m.st.Settings.FmtSave = false
	m.Update(tea.PasteMsg{Content: "a\r\nb\r\n"})
	press(m, "ctrl+s")

	if got := mustRead(t, path); got != "Xa\r\nb\r\none\r\ntwo\r\n" {
		t.Fatalf("pasted and saved %q", got)
	}
}

// TestPasteLineBreaks pastes lines as a terminal sends them, ended by \r, and
// as a Windows clipboard holds them: pando's own text gets \n for each, a
// session the bytes as they came.
func TestPasteLineBreaks(t *testing.T) {
	const pasted = "a\rb\r\nc"

	m, path := editorModel(t, "a.txt", "one\n")
	m.Update(tea.PasteMsg{Content: pasted})
	press(m, "ctrl+s")

	if got := mustRead(t, path); got != "a\nb\ncone\n" {
		t.Fatalf("saved %q", got)
	}

	m = gitModel(t)
	press(m, "c")
	m.Update(tea.PasteMsg{Content: pasted})

	if got := m.scm.input.Value(); got != "a\nb\nc" {
		t.Fatalf("the commit message is %q", got)
	}

	m.switchSession("s1")
	m.focus = onMain
	m.inputs = make(chan proto.InputParams, 8)
	m.Update(tea.PasteMsg{Content: pasted})

	if in := <-m.inputs; in.Paste != pasted {
		t.Fatalf("the session got %q", in.Paste)
	}
}

// TestSaveAfterTouch saves over a file whose time alone moved, as a branch
// left and come back to leaves it: nobody else changed it.
func TestSaveAfterTouch(t *testing.T) {
	m, path := editorModel(t, "a.txt", "aaa\n")

	touch(t, path)
	press(m, "X", "ctrl+s")

	if got := mustRead(t, path); m.modal != nil || got != "Xaaa\n" {
		t.Fatalf("asks %v, saved %q", m.modal != nil, got)
	}
}

// TestReloadAfterSave reads a saved file again: its undo is still there, and a
// file an agent empties then shows empty.
func TestReloadAfterSave(t *testing.T) {
	m, path := editorModel(t, "a.txt", "aaa\n")

	press(m, "X", "ctrl+s")
	fire(m, m.pv.reloadIfLive(m))
	press(m, "ctrl+z")

	if got := m.pv.text(); got != "aaa\n" {
		t.Fatalf("undone to %q", got)
	}

	press(m, "ctrl+s")
	mustWrite(t, path, "")
	touch(t, path)
	fire(m, m.pv.reloadIfLive(m))

	if got := m.pv.buf.text(); got != "" {
		t.Fatalf("shows %q of an empty file", got)
	}
}

// TestTypeAhead types while the file is still being read: the text goes in
// once it is, and in a file that turns out read-only its letters run nothing.
func TestTypeAhead(t *testing.T) {
	m := testModelSized(t, 120, 30)
	path, big := filepath.Join(m.ws, "a.txt"), filepath.Join(m.ws, "big.txt")
	mustWrite(t, path, "one\n")
	mustWrite(t, big, strings.Repeat("x\n", maxPreviewLines+1))

	m.focus = onMain
	cmd := m.openFile(path, false)
	press(m, "X", "Y", "enter")
	m.Update(tea.PasteMsg{Content: "Z"})
	press(m, "ctrl+s")
	fire(m, cmd)

	if got := mustRead(t, path); got != "XY\nZone\n" {
		t.Fatalf("saved %q", got)
	}

	cmd = m.openFile(big, false)
	press(m, "q", "w")
	fire(m, cmd)

	if m.pv.path != big || m.st.Settings.Wrap || m.pv.dirty() {
		t.Fatalf("shows %s, wraps %v", m.pv.path, m.st.Settings.Wrap)
	}

	m.openFile(path, false)
	press(m, "esc")

	if m.pv.path == path {
		t.Fatal("esc waits for a file that does not come")
	}
}

// TestEditPastTheLimit grows a file past maxPreviewLines: undo, a save, the
// reload after it and a tab coming back keep it whole and editable, where the
// lines over the limit used to give way to "[truncated at 5000 lines]".
func TestEditPastTheLimit(t *testing.T) {
	m := testModelSized(t, 120, 30)
	path, other := filepath.Join(m.ws, "a.txt"), filepath.Join(m.ws, "b.txt")
	mustWrite(t, path, strings.Repeat("x\n", maxPreviewLines-10))
	mustWrite(t, other, "other\n")

	m.focus = onMain
	fire(m, m.openFile(path, false))

	whole := func(step string, lines int) {
		t.Helper()

		if last := string(m.pv.plain[len(m.pv.plain)-1]); !m.pv.editable() || len(m.pv.plain) != lines || last != "x" {
			t.Fatalf("%s: %d lines, want %d, the last %q, editable %v", step, len(m.pv.plain), lines, last, m.pv.editable())
		}
	}

	m.Update(tea.PasteMsg{Content: strings.Repeat("y\n", 20)})
	whole("pasted", maxPreviewLines+10)
	press(m, "z", "ctrl+z")
	whole("undone", maxPreviewLines+10)
	press(m, "ctrl+z")
	whole("undone to the file's own", maxPreviewLines-10)
	press(m, "ctrl+y")
	whole("redone", maxPreviewLines+10)

	fire(m, m.openFile(other, false))
	fire(m, m.openFile(path, false))
	whole("back unsaved", maxPreviewLines+10)

	press(m, "ctrl+s")
	fire(m, m.pv.load(m))
	whole("saved and read again", maxPreviewLines+10)

	fire(m, m.openFile(other, false))
	fire(m, m.openFile(path, false))
	whole("back saved", maxPreviewLines+10)

	mustWrite(t, path, strings.Repeat("x\n", maxPreviewLines+30))
	fire(m, m.pv.load(m))

	if m.pv.editable() || len(m.pv.plain) != maxPreviewLines+1 {
		t.Fatalf("another's long text: %d lines, editable %v", len(m.pv.plain), m.pv.editable())
	}

	fire(m, m.openFile(other, false))
	fire(m, m.openFile(path, false))

	if m.pv.editable() {
		t.Fatal("a tab read as read-only comes back editable")
	}
}

// TestHistoryRefreshesItsLines: an undo or a redo draws again only the lines
// it changes, and leaves what the whole text does.
func TestHistoryRefreshesItsLines(t *testing.T) {
	m, _ := editorModel(t, "a.go", "package a\n\n/* one\ntwo */\nfunc A() {\n\tb(`x\ny`)\n}\n")
	p := &m.pv
	rnd := rand.New(rand.NewSource(1)) //nolint:gosec // the same edits each time
	texts := []string{"", "\n", "x", "/*", "*/\n", "`", "\tif y {\n\t\tz()\n\t}\n"}
	at := func() pos {
		l := rnd.Intn(len(p.buf.lines))
		return pos{l, rnd.Intn(len(p.buf.line(l)) + 1)}
	}

	for i := range 300 {
		switch rnd.Intn(4) {
		case 0:
			p.history(m, true)
		case 1:
			p.history(m, false)
		default:
			p.editRaw(m, at(), at(), texts[rnd.Intn(len(texts))])
		}

		text := expandTabs(p.buf.text())
		whole := highlightFile(p.path, strings.Split(text, "\n"), text, lookDark)

		var plain []string
		for _, l := range p.plain {
			plain = append(plain, string(l))
		}

		if !slices.Equal(plain, whole.lines) || !slices.Equal(p.lines, whole.styled) {
			t.Fatalf("step %d: the view has\n%q\nwant\n%q", i, p.lines, whole.styled)
		}
	}
}

// TestUndoTypedOverSelection: a word typed over a selection goes in one undo,
// which brings the selected text back.
func TestUndoTypedOverSelection(t *testing.T) {
	m, _ := editorModel(t, "a.txt", "alpha beta\n")
	press(m, "ctrl+shift+right", "W", "O", "R", "D", "ctrl+z")

	if got := m.pv.buf.text(); got != "alpha beta" {
		t.Fatalf("one undo left %q", got)
	}

	press(m, "home", "shift+right", "backspace", "x", "ctrl+z")

	if got := m.pv.buf.text(); got != "lpha beta" {
		t.Fatalf("a deletion is a step of its own: %q", got)
	}
}

// TestLongestEditableFile: a file of maxPreviewLines lines is all there, so it
// is typed into; one line more is cut and read-only.
func TestLongestEditableFile(t *testing.T) {
	m := testModelSized(t, 120, 30)
	path := filepath.Join(m.ws, "a.txt")

	for n, want := range map[int]bool{maxPreviewLines: true, maxPreviewLines + 1: false} {
		mustWrite(t, path, strings.Repeat("x\n", n))

		p := preview{kind: pvFile, path: path}
		msg, _ := p.load(m)().(previewMsg)

		p.onLoad(m, msg)

		if p.editable() != want {
			t.Errorf("%d lines: editable %v", n, p.editable())
		}
	}
}

// FuzzBufferEdits makes edits, four bytes each: where from, how many runes go,
// what comes, and whether typing went on. The text is what the same edits make
// of a string, undo goes back through every one to the start, and redo comes
// back to the end.
func FuzzBufferEdits(f *testing.F) {
	f.Add("one\ntwo\n\tthree", []byte{1, 0, 1, 0, 2, 0, 1, 0, 3, 4, 2, 0})
	f.Add("", []byte{0, 0, 3, 0, 0, 9, 0, 0})
	f.Add("a\r\nb\r\n", []byte{2, 1, 5, 1, 0, 1, 4, 0})

	inserts := []string{"", "x", "\n", "ab\ncd", "č\t", "\n\n", "e\r\nf"}

	f.Fuzz(func(t *testing.T, text string, ops []byte) {
		if !utf8.ValidString(text) { // read only
			return
		}

		b := newBuffer(text, time.Time{})
		start := b.text()
		now := []rune(start)

		at := func(off int) pos {
			head := string(now[:off])
			return pos{strings.Count(head, "\n"), len([]rune(head[strings.LastIndexByte(head, '\n')+1:]))}
		}

		for ; len(ops) >= 4; ops = ops[4:] {
			from := int(ops[0]) % (len(now) + 1)
			to := min(from+int(ops[1])%8, len(now))
			in := inserts[int(ops[2])%len(inserts)]

			b.typing = b.typing && ops[3]%2 == 0
			end := b.apply(at(from), at(to), in, at(from))

			ins := []rune(strings.ReplaceAll(in, "\r\n", "\n"))
			now = slices.Concat(now[:from], ins, now[to:])

			if got := b.text(); got != string(now) {
				t.Fatalf("text %q, want %q", got, string(now))
			}

			if want := at(from + len(ins)); end != want {
				t.Fatalf("ends at %v, want %v in %q", end, want, string(now))
			}
		}

		for len(b.undos) > 0 {
			b.undo()
		}

		if got := b.text(); got != start || b.dirty {
			t.Fatalf("undone to %q, dirty %v, want %q", got, b.dirty, start)
		}

		for len(b.redos) > 0 {
			b.redo()
		}

		if got := b.text(); got != string(now) {
			t.Fatalf("redone to %q, want %q", got, string(now))
		}
	})
}

// FuzzColumns: a column of a line's file is the same one after it was a column
// of the view, whose tabs are spaces.
func FuzzColumns(f *testing.F) {
	f.Add("\ta\tč漢", 3)

	f.Fuzz(func(t *testing.T, raw string, col int) {
		n := len([]rune(raw))
		if col < 0 || col > n {
			return
		}

		at := displayCol(raw, col)
		if back := docCol(raw, at); back != col {
			t.Fatalf("%d of %q is %d of the view, which is %d", col, raw, at, back)
		}

		if want := len([]rune(expandTabs(string([]rune(raw)[:col])))); at != want {
			t.Fatalf("%d of %q is %d of the view, want %d", col, raw, at, want)
		}
	})
}

// renderRow is row vr of the text, w cells wide.
func (p *preview) renderRow(vr vrow, w int) string {
	return p.drawRow(vr, w, false).fit(w, "")
}

// TestWideAfterEdits keeps the widest line, which the horizontal scrollbar is
// as long as, right while edits lay only their own lines out.
func TestWideAfterEdits(t *testing.T) {
	m, _ := editorModel(t, "a.txt", "aaaa\nbbbbbbbb\ncccccccc\nd\n")
	drainInputs(m)

	p := &m.pv

	for _, c := range []struct {
		at   pos
		key  string
		wide int
	}{
		{pos{1, 8}, "x", 9},         // the widest grows
		{pos{1, 9}, "backspace", 8}, // and is one of two again
		{pos{1, 8}, "backspace", 8},
		{pos{2, 8}, "backspace", 7}, // the last of them
		{pos{3, 1}, "x", 7},
	} {
		p.setCursor(m, c.at)
		press(m, c.key)

		if p.wide != c.wide {
			t.Fatalf("%s at %v: %d cells wide, want %d", c.key, c.at, p.wide, c.wide)
		}
	}
}

// TestFinalNewlineKept: a line end typed after a last line without one is a
// line here and none in the file read back. The tab drew the file's lines over
// the buffer's, and typing on ran past the end of them.
func TestFinalNewlineKept(t *testing.T) {
	m := testModelSized(t, 120, 30)
	a, b := filepath.Join(m.ws, "a.txt"), filepath.Join(m.ws, "b.txt")
	mustWrite(t, a, "package apple")
	mustWrite(t, b, "two\n")

	m.focus = onMain
	fire(m, m.openFile(a, false))
	press(m, "end", "enter", "ctrl+s")
	fire(m, m.openFile(b, false))
	fire(m, m.openFile(a, false))

	if len(m.pv.buf.lines) != 2 || len(m.pv.plain) != 2 {
		t.Fatalf("%d lines to edit, %d drawn", len(m.pv.buf.lines), len(m.pv.plain))
	}

	press(m, "a", "p", "ctrl+s")
	checkWidths(t, m)

	if got := mustRead(t, a); got != "package apple\nap" {
		t.Fatalf("saved %q", got)
	}
}

// twoFiles is a model with b.txt open and a.txt after it.
func twoFiles(t *testing.T) (m *Model, a, b string) {
	t.Helper()

	m = testModelSized(t, 120, 30)
	a, b = filepath.Join(m.ws, "a.txt"), filepath.Join(m.ws, "b.txt")
	mustWrite(t, a, "one\n")
	mustWrite(t, b, "two\n")

	m.focus = onMain
	fire(m, m.openFile(b, false))
	fire(m, m.openFile(a, false))

	return m, a, b
}

// TestTypedAheadKeepsWithTab types and saves while a file loads and looks at
// another meanwhile: the text waits in its tab, also in one that a click opened
// and the next click would take.
func TestTypedAheadKeepsWithTab(t *testing.T) {
	for _, transient := range []bool{false, true} {
		m, _, b := twoFiles(t)
		c := filepath.Join(m.ws, "c.txt")
		mustWrite(t, c, "three\n")

		load := m.openFile(c, transient)
		press(m, "X", "ctrl+s")
		fire(m, m.openFile(b, transient))
		fire(m, load)
		fire(m, m.openFile(c, transient))

		if got := mustRead(t, c); got != "Xthree\n" {
			t.Fatalf("transient %v: saved %q", transient, got)
		}

		fire(m, m.navGo(-1))
		fire(m, m.navGo(1))

		if got := m.pv.buf.text(); got != "Xthree" {
			t.Fatalf("transient %v: typed again by the history: %q", transient, got)
		}
	}
}

// TestReadTimeBeforeText: a file written while it is read has the time from
// before, so saving over that write asks. A pipe holds the read until then.
func TestReadTimeBeforeText(t *testing.T) {
	m := testModelSized(t, 120, 30)
	pipe := filepath.Join(m.ws, "pipe.txt")

	if err := exec.Command("mkfifo", pipe).Run(); err != nil {
		t.Skip("no mkfifo here")
	}

	old := time.Now().Add(-time.Hour).Truncate(time.Second)

	if err := os.Chtimes(pipe, old, old); err != nil {
		t.Fatal(err)
	}

	load := m.openFile(pipe, false)

	go func() { _ = os.WriteFile(pipe, []byte("text\n"), 0) }() // opens once the read has

	msg, ok := load().(previewMsg)
	if !ok || msg.raw != "text\n" || !msg.mod.Equal(old) {
		t.Fatalf("read %q as of %v, want %v", msg.raw, msg.mod, old)
	}
}
