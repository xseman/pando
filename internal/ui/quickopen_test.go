package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
)

// typeQuick types s into quick open and runs the text search the last key
// asked for, every batch through Update, as the program would.
func typeQuick(m *Model, s string) {
	var last tea.Cmd

	for _, r := range s {
		_, last = m.Update(keyMsg(string(r)))
	}

	runQuick(m, last)
}

// runQuick runs the text search cmd holds, every batch through Update.
func runQuick(m *Model, cmd tea.Cmd) {
	for _, msg := range runAll(cmd) {
		if tick, ok := msg.(quickTickMsg); ok {
			_, cmd := m.Update(tick)
			for cmd != nil {
				_, cmd = m.Update(cmd())
			}
		}
	}
}

// Tab and shift+tab go round the tabs, a click goes to one, and each shows
// its own kind; ctrl+p opens on All.
func TestQuickOpenTabs(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	send(m, keyMsg("ctrl+p"))

	if m.modal == nil || m.modal.tabs == nil || m.modal.tab != qoAll {
		t.Fatalf("ctrl+p: %+v", m.modal)
	}

	if out := checkWidths(t, m); !strings.Contains(out, "╭─ All   Files   Sessions   Text   Actions ──") {
		t.Fatalf("tabs in the title row:\n%s", out)
	}

	press(m, "tab")

	if out := checkWidths(t, m); m.modal.tab != qoFiles || !strings.Contains(out, "x.go  src/deep") {
		t.Fatalf("tab to Files: tab %d\n%s", m.modal.tab, out)
	}

	press(m, "tab")

	if got := labels(m); m.modal.tab != qoSessions || !slices.Equal(got, []string{"○ " + filepath.Base(m.ws) + "  ⌂ main", "    ○ codex"}) {
		t.Fatalf("Sessions lists the Sessions tree: %q", got)
	}

	press(m, "tab")

	if got := labels(m); m.modal.tab != qoText || !slices.Equal(got, []string{"type 2 or more characters"}) {
		t.Fatalf("Text with no query: %q", got)
	}

	press(m, "tab", "shift+tab")

	if m.modal.tab != qoText {
		t.Fatalf("tab on to Actions, shift+tab back to Text: %d", m.modal.tab)
	}

	x, y, w, _, _ := m.modal.rect(m)
	click(m, x+boxTab+m.modal.titleTabs(w)[qoFiles].x+1, y, tea.MouseLeft)

	if m.modal == nil || m.modal.tab != qoFiles {
		t.Fatalf("a click on Files: %+v", m.modal)
	}

	m.Update(tea.WindowSizeMsg{Width: 36, Height: 20})

	if out := checkWidths(t, m); !strings.Contains(out, "╭─ Files   Sessions   Text ─") {
		t.Fatalf("a narrow box keeps the tab in front and what fits after it:\n%s", out)
	}
}

// All lists the recent files, the sessions waiting on you and the rest
// while browsing; a query lists files before sessions, each group capped,
// and the cap's row goes on to the group's tab with the query.
func TestQuickOpenAll(t *testing.T) {
	m := testModelSized(t, 120, 40)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	m.sessions[0].Name = "shell"  // what the tree's filter finds it by
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "s2", Workspace: m.ws, Agent: "claude"}, Status: "blocked"})
	m.files = []string{filepath.Join(m.ws, "f03.go")}

	files := []string{"shell.txt"}
	for i := range 12 {
		files = append(files, fmt.Sprintf("f%02d.go", i))
	}

	m.quickOpen(indexMsg{ws: m.ws, files: files}, qoAll)

	if got := labels(m); !slices.Equal(got[:7], []string{"Recently opened", "f03.go", "", "Waiting on you", "× claude", "", "Files"}) {
		t.Fatalf("browsing All: %q", got)
	}

	press(m, "s", "h", "e", "l", "l")

	if got := labels(m); !slices.Equal(got, []string{"Files", "shell.txt", "", "Sessions", "× " + filepath.Base(m.ws) + "  ⌂ main", "    ○ shell", "", "Text"}) { // the text still searching
		t.Fatalf("files before sessions, those under their project: %q", got)
	}

	if m.modal.l.sel != 1 {
		t.Fatalf("⏎ opens the file: sel %d", m.modal.l.sel)
	}

	press(m, "ctrl+u", "f", "0")

	got := labels(m)
	if len(got) < 10 || got[9] != "+ 3 more" || m.modal.disp[9].hint != "Files ⇥" { // f10.go matches too
		t.Fatalf("eight files and the rest behind a row: %q", got)
	}

	press(m, "ctrl+u", "s", "p", "l", "i", "t") // the commands with the word, not every one with its letters

	if got := labels(m); !slices.Contains(got, "Actions") || !slices.Contains(got, "View: Split Editor Right") || slices.Contains(got, "View: Show Explorer") {
		t.Fatalf("commands under a query: %q", got)
	}

	press(m, "ctrl+u", "f", "0")
	m.modal.l.sel = 9
	press(m, "enter")

	if m.modal == nil || m.modal.tab != qoFiles || m.modal.input.Value() != "f0" || len(labels(m)) != 11 {
		t.Fatalf("+ 3 more goes to Files with the query: %+v", m.modal)
	}

	checkWidths(t, m)
}

// A narrow box keeps its tabs whole: Text's count is what gives way.
func TestQuickOpenNarrowCount(t *testing.T) {
	m := testModelSized(t, 50, 30)
	mustWrite(t, filepath.Join(m.ws, "b.txt"), "needle needle\n")
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"b.txt"}}, qoText)
	typeQuick(m, "needle")

	if out := checkWidths(t, m); m.modal.note == "" || !strings.Contains(out, " Actions ") || strings.Contains(out, m.modal.note) {
		t.Fatalf("tabs cut for the count %q:\n%s", m.modal.note, out)
	}
}

// The text of the files: under the files in All, all of it in Text, which
// counts it; ⏎ opens the line with the match selected.
func TestQuickOpenText(t *testing.T) {
	m := testModelSized(t, 120, 30)
	mustWrite(t, filepath.Join(m.ws, "notes", "a.txt"), "first line\n\t\tthe needle is here\n")
	mustWrite(t, filepath.Join(m.ws, "b.txt"), "needle needle\n")
	mustWrite(t, filepath.Join(m.ws, "needle.md"), "nothing\n")
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"b.txt", "needle.md", "notes/a.txt"}}, qoAll)

	for _, r := range "needle" {
		press(m, string(r))
	}

	if got := labels(m); !slices.Equal(got, []string{"Files", "needle.md", "", "Text"}) || m.modal.disp[3].hint != "searching…" {
		t.Fatalf("while the search runs: %q", got)
	}

	press(m, "ctrl+u")
	typeQuick(m, "needle")

	want := []string{"Files", "needle.md", "", "Text", "needle needle", "the needle is here"}
	if got := labels(m); !slices.Equal(got, want) || m.modal.disp[3].hint != "3 in 2 files" || m.modal.disp[5].hint != "notes/a.txt:2" {
		t.Fatalf("All with text: %q", got)
	}

	if m.modal.l.sel != 1 {
		t.Fatalf("the text came after the selection, which stays: %d", m.modal.l.sel)
	}

	out := checkWidths(t, m)

	press(m, "shift+tab", "shift+tab")

	if out := checkWidths(t, m); !strings.Contains(out, " 3 in 2 files ─╮") {
		t.Fatalf("Text counts at the right of the title:\n%s", out)
	}

	if lit := plain.Foreground(pal.highlightFg).Bold(true).Render("needle"); !strings.Contains(m.View().Content, lit) {
		t.Fatal("Text does not light the query in the lines found")
	}

	byFile := []string{"b.txt", "  1  needle needle", "notes/a.txt", "  2  the needle is here"}
	if got := labels(m); m.modal.tab != qoText || !slices.Equal(got, byFile) || m.modal.note != "3 in 2 files" || m.modal.disp[0].hint != "2" {
		t.Fatalf("Text, by file: %q, %q\n%s", got, m.modal.note, out)
	}

	m.modal.l.sel = 3
	send(m, keyMsg("enter"))

	if !strings.HasSuffix(m.pv.path, filepath.Join("notes", "a.txt")) || m.pv.cur != (pos{1, 18}) {
		t.Fatalf("opened %s at %+v", m.pv.path, m.pv.cur)
	}
}

// Text finds a name however a separator splits it, as Files does:
// "superdental" finds super.dental and super_dental, not supernova dental.
func TestQuickOpenTextSeparators(t *testing.T) {
	m := testModelSized(t, 120, 30)
	mustWrite(t, filepath.Join(m.ws, "a.txt"), "visit super.dental today\nsuper_dental\nSuperDental\nsuper dental\nsupernova dental\n")
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"a.txt"}}, qoText)

	for _, query := range []string{"superdental", "super-dental"} {
		press(m, "ctrl+u")
		typeQuick(m, query)

		want := []string{"a.txt", "  1  visit super.dental today", "  2  super_dental", "  3  SuperDental", "  4  super dental"}
		if got := labels(m); !slices.Equal(got, want) {
			t.Fatalf("%q in Text: %q", query, got)
		}
	}
}

// A pasted query is a typed one: All leaves its browsing lists and Text
// searches it.
func TestQuickOpenPaste(t *testing.T) {
	m := testModelSized(t, 120, 30)
	mustWrite(t, filepath.Join(m.ws, "b.txt"), "needle needle\n")
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"b.txt"}}, qoAll)

	m.Update(tea.PasteMsg{Content: "main"})

	if got := labels(m); !slices.ContainsFunc(got, func(l string) bool { return strings.HasSuffix(l, "⌂ main") }) {
		t.Fatalf("pasted into All: %q", got)
	}

	press(m, "ctrl+u", "shift+tab", "shift+tab")

	_, cmd := m.Update(tea.PasteMsg{Content: "needle"})
	runQuick(m, cmd)

	if got := labels(m); !slices.Equal(got, []string{"b.txt", "  1  needle needle"}) {
		t.Fatalf("pasted into Text: %q", got)
	}
}

// A position after the name opens there from All too.
func TestQuickOpenAllLineSuffix(t *testing.T) {
	m := previewModel(t, "file", "one")
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"src/deep/x.go", "README.md"}}, qoAll)
	press(m, "x", ".", "g", "o", ":", "1", ":", "3")
	send(m, keyMsg("enter"))

	if !strings.HasSuffix(m.pv.path, "x.go") || m.pv.cur != (pos{0, 2}) {
		t.Fatalf("opened %s at %+v", m.pv.path, m.pv.cur)
	}
}

// TestQuickOpenTakesTheKeyboard opens from the side panel, where the letters
// typed next were commands: Files' d duplicated the file.
func TestQuickOpenTakesTheKeyboard(t *testing.T) {
	for _, tc := range []struct {
		tab         int
		query, want string
	}{{qoFiles, "a.txt", "aneedle\n"}, {qoText, "needle", "a\n"}} {
		m := testModelSized(t, 120, 30)
		mustWrite(t, filepath.Join(m.ws, "a.txt"), "needle\n")
		m.side, m.focus = viewFiles, onSide
		m.quickOpen(indexMsg{ws: m.ws, files: []string{"a.txt"}}, tc.tab)
		typeQuick(m, tc.query)

		_, cmd := m.Update(keyMsg("enter"))
		press(m, "a") // before the file is read

		for _, msg := range runAll(cmd) {
			m.Update(msg)
		}

		if m.modal != nil || m.focus != onMain || m.pv.buf == nil || m.pv.buf.disk() != tc.want {
			t.Fatalf("%s: modal %v, focus %v, text %q", tc.query, m.modal != nil, m.focus, m.pv.text())
		}
	}
}

// A full path opens its file outside the worktree, at a position after it.
func TestQuickOpenFullPath(t *testing.T) {
	m := previewModel(t, "file", "one")
	p := filepath.Join(t.TempDir(), "out.go")
	mustWrite(t, p, "package out\n")
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"src/deep/x.go", "README.md"}}, qoAll)
	m.Update(tea.PasteMsg{Content: p + ":1:3"})

	if got := labels(m); !slices.Equal(got, []string{p + ":1:3"}) {
		t.Fatalf("listed %q", got)
	}

	send(m, keyMsg("enter"))

	if m.pv.path != p || m.pv.cur != (pos{0, 2}) {
		t.Fatalf("opened %s at %+v", m.pv.path, m.pv.cur)
	}
}

// A narrower screen cuts the lines anew, the match kept, and a long path
// keeps its end.
func TestQuickOpenNarrow(t *testing.T) {
	m := testModelSized(t, 160, 30)
	deep := filepath.Join("src", "some", "really", "deeply", "nested", "directory", "structure", "file_with_long_name.txt")
	mustWrite(t, filepath.Join(m.ws, "long.txt"), strings.Repeat("x", 300)+" needle end\n")
	mustWrite(t, filepath.Join(m.ws, deep), "needle deep\n")
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"long.txt", deep}}, qoAll)
	typeQuick(m, "needle")
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 30})

	out := checkWidths(t, m)
	if !strings.Contains(out, "needle end long.txt:1") || !strings.Contains(out, "file_with_long_name.txt:1") {
		t.Fatalf("the match and the file's name on screen:\n%s", out)
	}

	if i := slices.IndexFunc(m.modal.disp, func(it item) bool { return strings.Contains(it.hint, "long_name") }); i < 0 || !strings.HasPrefix(m.modal.disp[i].hint, "…") {
		t.Fatalf("a long path is cut on the left: %q", labels(m))
	}
}

// Text says why it lists nothing, and stops at quickTextLimit matches.
func TestQuickOpenTextStates(t *testing.T) {
	m := testModelSized(t, 120, 30)
	mustWrite(t, filepath.Join(m.ws, "many.txt"), strings.Repeat("needle\n", 250))
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"many.txt"}}, qoText)

	typeQuick(m, "z")

	if got := labels(m); !slices.Equal(got, []string{"type 2 or more characters"}) {
		t.Fatalf("one character: %q", got)
	}

	typeQuick(m, "zz")

	if got := labels(m); !slices.Equal(got, []string{"no results for “zzz”"}) || m.modal.disp[0].hint != "alt+⏎ Search" {
		t.Fatalf("nothing found: %q", got)
	}

	q := quickOf(t, m) // all found is in lines too long to read
	m.Update(quickTextMsg{q, searchMsg{gen: q.gen, truncated: true}})

	if got := labels(m); !slices.Equal(got, []string{"all in Search"}) || m.modal.note != "0+ in 0 files" {
		t.Fatalf("only something left out: %q, note %q", got, m.modal.note)
	}

	press(m, "tab", "tab")
	m.Update(quickTextMsg{q, searchMsg{gen: q.gen, truncated: true}})

	if i := slices.IndexFunc(m.modal.disp, func(it item) bool { return it.label == "Text" }); i < 0 || m.modal.disp[i].hint != "0+ in 0 files" {
		t.Fatalf("only something left out, in All: %q", labels(m))
	}

	press(m, "shift+tab", "shift+tab", "ctrl+u")
	typeQuick(m, "needle")

	got := labels(m)
	if len(got) != quickTextLimit+2 || got[quickTextLimit+1] != "all in Search" || m.modal.note != "200+ in 1 file" {
		t.Fatalf("capped: %d rows, last %q, note %q", len(got), got[len(got)-1], m.modal.note)
	}

	press(m, "tab", "tab")

	if got := labels(m); got[len(got)-1] != fmt.Sprintf("+ %d+ more", quickTextLimit-quickTextAll) {
		t.Fatalf("All shows %d lines: %q", quickTextAll, got)
	}

	checkWidths(t, m)
}

// alt+⏎ hands the query to the Search view from All and Text, not from
// Files.
func TestQuickOpenToSearch(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"README.md"}}, qoFiles)
	press(m, "h", "i", "alt+enter")

	if m.modal == nil {
		t.Fatal("alt+⏎ in Files does nothing")
	}

	press(m, "shift+tab", "alt+enter")

	if m.modal != nil || m.sr.query.Value() != "hi" {
		t.Fatalf("alt+⏎ in All: modal %v, Search %q", m.modal, m.sr.query.Value())
	}
}

// excerpt drops the indentation and starts a little before a match that
// would end past the room, on a rune.
func TestExcerpt(t *testing.T) {
	long := strings.Repeat("x", 60) + "needle" + "yyy"
	wide := strings.Repeat("š", 30) + "needle"

	for _, c := range []struct {
		ln   searchLine
		room int
		want string
	}{
		{searchLine{text: "\t\tfoo bar", ranges: [][2]int{{6, 9}}}, 40, "foo bar"},
		{searchLine{text: long, ranges: [][2]int{{60, 66}}}, 80, long},
		{searchLine{text: long, ranges: [][2]int{{60, 66}}}, 30, "…" + long[40:]}, // the line's end fills the room
		{searchLine{text: long + strings.Repeat("z", 40), ranges: [][2]int{{60, 66}}}, 30, "…" + long[46:] + strings.Repeat("z", 40)},
		{searchLine{text: "no match"}, 3, "no match"},
		{searchLine{text: long, ranges: [][2]int{{60, 66}}}, 12, "…" + long[56:]}, // a narrow box still shows the match
	} {
		if got := excerpt(c.ln, c.room); got != c.want {
			t.Errorf("excerpt(%q, %d) = %q, want %q", c.ln.text, c.room, got, c.want)
		}
	}

	if got := excerpt(searchLine{text: wide, ranges: [][2]int{{60, 66}}}, 20); !utf8.ValidString(got) || !strings.HasSuffix(got, "needle") {
		t.Errorf("a cut inside a rune: %q", got)
	}
}

// The Sessions tab is the Sessions tree, every project open: those with a
// session awake on top, then the rest A–Z; the
// session on screen is selected, an asleep one says since when. A query
// finds whole words in any case and without accents, shows them, and
// selects the first session found; a project found brings all it holds, and
// ⏎ on one with no session switches into it, on top of the tree. "@asleep"
// narrows to the sessions asleep.
func TestQuickOpenSessionTree(t *testing.T) {
	m := testModelSized(t, 120, 40)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	bare, c := addProject(t, m, "dev"), addProject(t, m, "main")
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "c1", Workspace: c, Agent: "claude", Name: "Zmazané pravidlá"}, Status: "asleep", Updated: time.Now().Add(-3 * time.Hour)})
	m.sess = "s1"
	m.quickOpen(indexMsg{ws: m.ws}, qoSessions)

	headA, headC := "○ "+filepath.Base(m.ws)+"  ⌂ main", "◌ "+filepath.Base(c)+"  ⌂ main"
	want := []string{headA, "    ○ codex", "", "· " + filepath.Base(bare) + "  ⌂ dev", "", headC, "    ◌ Zmazané pravidlá"}

	if got := labels(m); !slices.Equal(got, want) || m.modal.disp[m.modal.l.sel].label != "    ○ codex" {
		t.Fatalf("the tree, the session on screen selected: %q, sel %d", got, m.modal.l.sel)
	}

	if h := m.modal.disp[6].hint; h != "3h" {
		t.Fatalf("an asleep session says since when: %q", h)
	}

	checkWidths(t, m)
	typeText(m, "zmazane PRAV")

	if got := labels(m); !slices.Equal(got, want[5:]) || m.modal.l.sel != 1 {
		t.Fatalf("found without accents, its session selected: %q, sel %d", got, m.modal.l.sel)
	}

	var lit []string

	for _, s := range m.modal.disp[1].segs {
		if s.st.attrs&attrBold != 0 {
			lit = append(lit, s.s)
		}
	}

	if !slices.Equal(lit, []string{"Zmazané", "prav"}) {
		t.Fatalf("the words found are lit whole: %q", lit)
	}

	press(m, "ctrl+u")

	typeText(m, "@asleep")

	if got := labels(m); !slices.Equal(got, want[5:]) {
		t.Fatalf("@asleep: %q", got)
	}

	press(m, "ctrl+u")
	typeText(m, filepath.Base(bare)+" dev") // with its branch: the temp dir all projects share may hold the name too

	if got := labels(m); !slices.Equal(got, want[3:4]) {
		t.Fatalf("a project with no session found by its name: %q", got)
	}

	press(m, "enter")

	if m.ws != bare || !m.ag.top(m, bare) {
		t.Fatalf("⏎ switches into it, on top of the tree: ws %q", m.ws)
	}
}

// Browsing, Sessions lists the sessions switched to last over the tree, the
// one before the session on screen selected; a query searches the tree alone.
func TestQuickOpenRecentSessions(t *testing.T) {
	m := testModelSized(t, 120, 40)
	c := addProject(t, m, "main")
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "c1", Workspace: c, Agent: "claude", Name: "Rules"}, Status: "idle"})
	m.switchSession("c1")
	m.noteOpened()
	m.switchSession("s1")
	m.noteOpened()
	m.quickOpen(indexMsg{ws: m.ws}, qoSessions)

	got := labels(m)
	want := []string{recentGroup, "○ Rules  " + filepath.Base(c) + " › main", ""}

	if !slices.Equal(got[:len(want)], want) || m.modal.disp[m.modal.l.sel].label != want[1] {
		t.Fatalf("the session opened before first, selected: %q, sel %d", got, m.modal.l.sel)
	}

	checkWidths(t, m)
	typeText(m, "rules")

	if got := labels(m); slices.Contains(got, recentGroup) {
		t.Fatalf("a query lists no recent sessions: %q", got)
	}

	m.modal = nil
	m.openFile(filepath.Join(m.ws, "README.md"), false)
	m.quickOpen(indexMsg{ws: m.ws}, qoSessions)

	if got := labels(m); !slices.Equal(got[:3], []string{recentGroup, "○ shell  " + filepath.Base(m.ws) + " › main", "○ Rules  " + filepath.Base(c) + " › main"}) || m.modal.l.sel != 1 {
		t.Fatalf("a file in front: the session behind it first, selected: %q, sel %d", got, m.modal.l.sel)
	}

	m.modal = nil
	m.quickOpen(indexMsg{ws: m.ws}, qoAll)

	got = labels(m)
	if i := slices.Index(got, "Recent sessions"); i < 0 || got[i+1] != "○ shell  "+filepath.Base(m.ws)+" › main" {
		t.Fatalf("All lists them too: %q", got)
	}

	checkWidths(t, m)
}

// Sessions and All find a session whatever separator the query puts inside
// a word, or none, as Files does, and light its whole name: "nikeidp" once
// found nothing in nike-idp.
func TestQuickOpenSessionsLooseSeparators(t *testing.T) {
	for _, q := range []string{"nikeidp", "nike.idp", "nike_idp"} {
		for _, tab := range []int{qoSessions, qoAll} {
			m := testModelSized(t, 120, 40)
			m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "n1", Workspace: m.ws, Agent: "claude", Name: "nike-idp"}, Status: "idle"})
			m.quickOpen(indexMsg{ws: m.ws}, tab)
			typeText(m, q)

			i := slices.IndexFunc(m.modal.disp, func(it item) bool { return strings.HasSuffix(it.label, "nike-idp") })
			if i < 0 {
				t.Fatalf("%q in %s: no nike-idp in %q", q, qoTabs[tab], labels(m))
			}

			if !slices.ContainsFunc(m.modal.disp[i].segs, func(x seg) bool { return x.s == "nike-idp" && x.st.attrs&attrBold != 0 }) {
				t.Errorf("%q in %s: nike-idp not lit whole: %#v", q, qoTabs[tab], m.modal.disp[i].segs)
			}
		}
	}
}

// Browsing, a project's worktrees without a session fold into one row,
// which ⏎ unfolds with the first of them selected; a query finds them.
func TestQuickOpenFoldsEmptyWorktrees(t *testing.T) {
	m := testModelSized(t, 120, 40)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	wt := t.TempDir()
	m.Update(workspacesMsg{m.wss[0], {Path: wt, Project: m.ws, Branch: "feat"}})
	m.quickOpen(indexMsg{ws: m.ws}, qoSessions)

	got := labels(m)
	fold := len(got) - 1

	if !strings.HasSuffix(got[fold], " 1 worktree without a session") || slices.ContainsFunc(got, func(l string) bool { return strings.HasSuffix(l, " feat") }) {
		t.Fatalf("the empty worktree folded: %q", got)
	}

	m.modal.focus(fold)
	press(m, "enter")

	if got := labels(m); m.modal == nil || !strings.HasSuffix(got[fold], " feat") || m.modal.l.sel != fold {
		t.Fatalf("unfolded, the worktree selected: %q", got)
	}

	checkWidths(t, m)
	m.modal = nil
	m.quickOpen(indexMsg{ws: m.ws}, qoSessions)
	typeText(m, "feat")

	if got := labels(m); !slices.ContainsFunc(got, func(l string) bool { return strings.HasSuffix(l, " feat") }) {
		t.Fatalf("a query finds the folded worktree: %q", got)
	}
}

// All shows the first sessions found under their projects, and a row that
// goes on to the Sessions tab with the query.
func TestQuickOpenAllSessions(t *testing.T) {
	m := testModelSized(t, 120, 40)
	for i := range 5 {
		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: fmt.Sprint("f", i), Workspace: m.ws, Agent: "claude", Name: fmt.Sprint("fix ", i)}, Status: "idle"})
	}

	m.quickOpen(indexMsg{ws: m.ws}, qoAll)
	typeText(m, "fix")

	got := labels(m)
	if want := []string{"Sessions", "○ " + filepath.Base(m.ws) + "  ⌂ main", "    ○ fix 0", "    ○ fix 1", "    ○ fix 2", "+ 2 more"}; len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Fatalf("three sessions under their project: %q", got)
	}

	if m.modal.l.sel != 2 {
		t.Fatalf("no file found: the first session is selected, sel %d", m.modal.l.sel)
	}

	if m.modal.disp[5].hint != "Sessions ⇥" {
		t.Fatalf("the rest behind a row: %q", m.modal.disp[5].hint)
	}

	m.modal.l.sel = 5
	press(m, "enter")

	if m.modal == nil || m.modal.tab != qoSessions || m.modal.input.Value() != "fix" || len(labels(m)) != 6 {
		t.Fatalf("+ 2 more goes to Sessions with the query: %q", labels(m))
	}

	bare := addProject(t, m, "dev")
	m.quickOpen(indexMsg{ws: m.ws}, qoAll)
	typeText(m, filepath.Base(bare)+" dev") // with its branch: the temp dir all projects share may hold the name too

	if got, want := labels(m), []string{"Sessions", "· " + filepath.Base(bare) + "  ⌂ dev"}; len(got) < len(want) || !slices.Equal(got[:len(want)], want) || m.modal.l.sel != 1 {
		t.Fatalf("a project with no session found by its name, selected: %q, sel %d", got, m.modal.l.sel)
	}
}

// All ranks its groups by how well their best row holds the query's words:
// a session by its whole name before files with its letters strewn, a file
// as well matched and shorter before the session.
func TestQuickOpenAllRanksGroups(t *testing.T) {
	m := testModelSized(t, 120, 40)
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "d", Workspace: m.ws, Agent: "claude", Name: "deploy"}, Status: "idle"})

	m.quickOpen(indexMsg{ws: m.ws, files: []string{"d/e/p/l/o/y.go"}}, qoAll)
	typeText(m, "deploy")

	got := labels(m)
	if want := []string{"Sessions", "○ " + filepath.Base(m.ws) + "  ⌂ main", "    ○ deploy", "", "Files", "d/e/p/l/o/y.go"}; len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Fatalf("the session named so before the file: %q", got)
	}

	if m.modal.l.sel != 2 {
		t.Fatalf("⏎ goes to the session: sel %d", m.modal.l.sel)
	}

	m.quickOpen(indexMsg{ws: m.ws, files: []string{"d/e/p/l/o/y.go", "deploy"}}, qoAll)
	typeText(m, "deploy")

	if got := labels(m); len(got) < 4 || !slices.Equal(got[:4], []string{"Files", "deploy", "d/e/p/l/o/y.go", ""}) || got[4] != "Sessions" || m.modal.l.sel != 1 {
		t.Fatalf("the file named so before the session: %q, sel %d", got, m.modal.l.sel)
	}
}

// FuzzWordRuns checks that what a row lights up is whole characters of the
// label, in order, apart, and each one a word of the query as hits finds it.
func FuzzWordRuns(f *testing.F) {
	for _, s := range [][2]string{{"zmazane prav", "Zmazané pravidlá"}, {"a", "aaa"}, {"ss", "Less CSS"}, {"i", "İstanbul"}, {"x", "\xff\xfe"}, {"", "abc"}, {"nikeidp -", "nike-idp"}} {
		f.Add(s[0], s[1])
	}

	f.Fuzz(func(t *testing.T, q, s string) {
		edge := map[int]bool{len(s): true} // where a character starts, a broken byte being one
		for i := 0; i < len(s); {
			_, n := utf8.DecodeRuneInString(s[i:])
			edge[i], i = true, i+n
		}

		last := 0

		for _, r := range wordRuns(q, s) {
			if r[0] < last || r[1] <= r[0] || r[1] > len(s) {
				t.Fatalf("%q in %q: run %v after %d", q, s, r, last)
			}

			if !edge[r[0]] || !edge[r[1]] {
				t.Fatalf("%q in %q: run %v cuts a character", q, s, r)
			}

			if !slices.ContainsFunc(strings.Fields(q), func(w string) bool { return strings.Contains(loose(s[r[0]:r[1]]), loose(w)) }) {
				t.Fatalf("%q in %q: run %q is no word of the query", q, s, s[r[0]:r[1]])
			}

			last = r[1]
		}
	})
}

// Browsing All lists what git status has changed after the recent files,
// those and deleted ones left out, each with its letter.
func TestQuickOpenChanged(t *testing.T) {
	m := testModelSized(t, 120, 40)
	m.files = []string{filepath.Join(m.ws, "a.go")}
	m.scm.status = map[string]git.Status{m.ws: {
		Staged:  []git.Entry{{Path: "b.go", Letter: 'A', Staged: true}},
		Changes: []git.Entry{{Path: "a.go", Letter: 'M'}, {Path: "gone.go", Letter: 'D'}, {Path: "b.go", Letter: 'M'}, {Path: "new.txt", Letter: 'U'}},
	}}

	m.quickOpen(indexMsg{ws: m.ws, files: []string{"a.go", "b.go", "new.txt", "z.go"}}, qoAll)

	if got := labels(m); !slices.Equal(got[:7], []string{"Recently opened", "a.go", "", "Changed", "b.go", "new.txt", ""}) || m.modal.disp[4].hint != "A" {
		t.Fatalf("browsing All: %q", got)
	}
}

// A file shows by its name, its folder after it; ">" goes to the commands,
// and ^⇧p too.
func TestQuickOpenNames(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.quickOpen(indexMsg{ws: m.ws, files: []string{"src/deep/x.go"}}, qoAll)
	press(m, "x")

	if out := checkWidths(t, m); !strings.Contains(out, "x.go  src/deep") || !strings.Contains(out, "│ ⏎ open   ⇥ tab   alt+⏎ Search") {
		t.Fatalf("the name, its folder and the keys:\n%s", out)
	}

	press(m, "ctrl+u", ">", "s", "p")

	if m.modal.tab != qoActions || m.modal.input.Value() != "sp" || !slices.Contains(labels(m), "View: Split Editor Right") {
		t.Fatalf("> goes to the commands: tab %d, %q", m.modal.tab, m.modal.input.Value())
	}

	press(m, "shift+tab", "ctrl+shift+p")

	if m.modal.tab != qoActions || m.modal.input.Value() != "sp" {
		t.Fatalf("^⇧p in quick open goes to its Actions: tab %d", m.modal.tab)
	}
}

// TestQuickOpenAtOnce: quick open shows over the files listed last and lists
// them anew behind it; Sessions, which shows none, waits for no listing.
func TestQuickOpenAtOnce(t *testing.T) {
	m := testModelSized(t, 120, 40)

	_, cmd := m.Update(keyMsg("ctrl+p"))
	if m.modal == nil || m.modal.tab != qoAll {
		t.Fatalf("ctrl+p shows %+v", m.modal)
	}

	typeText(m, "readme")
	fireAll(m, cmd)

	if got := labels(m); !slices.Contains(got, "README.md") || m.modal.input.Value() != "readme" {
		t.Fatalf("the files listed: %q under %q", got, m.modal.input.Value())
	}

	press(m, "esc")

	_, cmd = m.Update(keyMsg("ctrl+p")) // the files kept from the last listing are there already
	if got := labels(m); !slices.Contains(got, "README.md") {
		t.Fatalf("reopened: %q", got)
	}

	press(m, "esc")
	fireAll(m, cmd) // closed meanwhile

	if m.modal != nil {
		t.Fatal("the listing opened quick open again")
	}

	if _, cmd = m.Update(keyMsg("alt+t")); m.modal == nil || m.modal.tab != qoSessions || cmd != nil {
		t.Fatalf("alt+t shows %+v, still to do: %v", m.modal, cmd != nil)
	}
}
