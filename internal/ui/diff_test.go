package ui

import (
	"cmp"
	"fmt"
	"image/color"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
)

// Ported from herdr-sidebar's diffview tests. No line continuations: they
// would eat the leading space that marks context lines.
const sampleDiff = "diff --git a/src/app.ts b/src/app.ts\n" +
	"index 111..222 100644\n" +
	"--- a/src/app.ts\n" +
	"+++ b/src/app.ts\n" +
	"@@ -1,4 +1,5 @@\n" +
	" import { search } from \"./search\";\n" +
	"-console.log(\"scm-playground up\");\n" +
	"+console.log(\"scm oh yeah\");\n" +
	"+// TODO: debounce input\n" +
	" search(\"hello\");\n"

// diffModel is a w×h model showing sampleDiff as the working-tree diff of
// src/app.ts, focused on it, the cursor on its first row (it opens on the
// first change: TestDiffOpensOnFirstChange).
func diffModel(t *testing.T, w, h int) *Model {
	t.Helper()
	m := testModelSized(t, w, h)
	m.pv = preview{kind: pvDiff, root: m.ws, path: "src/app.ts", entry: git.Entry{Path: "src/app.ts", Letter: 'M'}}
	m.preview, m.focus = true, onMain
	lines, plain, meta, numW := render(pvDiff, "src/app.ts", sampleDiff, true)
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: sampleDiff, lines: lines, plain: plain, meta: meta, numW: numW})
	m.pv.cur, m.pv.top = pos{}, 0

	return m
}

// bgParams is the SGR parameter text lipgloss emits for background c.
func bgParams(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("48;2;%d;%d;%d", r>>8, g>>8, b>>8)
}

func fgParams(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("38;2;%d;%d;%d", r>>8, g>>8, b>>8)
}

func ulParams(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("58;2;%d;%d;%d", r>>8, g>>8, b>>8)
}

func TestDiffGuttersTintsAndWordRanges(t *testing.T) {
	applyLook("vscode", true, "ascii", nil)

	lines := parseDiff(sampleDiff)

	var kb strings.Builder
	for _, l := range lines {
		kb.WriteByte(l.kind)
	}

	kinds := kb.String()
	if kinds != "cdaac" {
		t.Fatalf("kinds = %q", kinds)
	}

	want := []lineMeta{{1, 1, 'c'}, {2, 0, 'd'}, {0, 2, 'a'}, {0, 3, 'a'}, {3, 4, 'c'}}
	for i, w := range want {
		if lines[i].lineMeta != w {
			t.Errorf("row %d = %+v, want %+v", i, lines[i].lineMeta, w)
		}
	}

	ranges := wordRanges(lines)
	if _, ok := ranges[3]; ok || len(ranges) != 2 {
		t.Fatalf("only the paired del/add get word ranges: %v", ranges)
	}

	styled, plainLines, meta, numW := renderDiff(lines, "src/app.ts", true)
	if plainLines[1] != `console.log("scm-playground up");` || numW != 2 {
		t.Fatalf("plain = %q, numW = %d", plainLines[1], numW)
	}

	if !strings.Contains(styled[1], bgParams(pal.diffDelWordBg)) || !strings.Contains(styled[1], bgParams(pal.diffDelBg)) {
		t.Errorf("deletion lacks row or word tint: %q", styled[1])
	}

	if strings.Contains(styled[3], bgParams(pal.diffAddWordBg)) || !strings.Contains(styled[3], bgParams(pal.diffAddBg)) {
		t.Errorf("unpaired addition must have the row tint only: %q", styled[3])
	}

	if strings.Contains(styled[0], "48;2;") {
		t.Errorf("context rows are not tinted: %q", styled[0])
	}

	if g := diffGutter(meta[0], numW, nil); !strings.HasPrefix(ansi.Strip(g), " 1  1  ") {
		t.Errorf("context gutter = %q", ansi.Strip(g))
	}

	if g := ansi.Strip(diffGutter(meta[1], numW, diffBg('d'))); g != " 2    - " {
		t.Errorf("deletion gutter = %q", g)
	}
}

func TestDiffDeletedDashesKeepGutters(t *testing.T) {
	// A deleted "-- comment" looks like a "--- a/file" header unless the parser is hunk-aware.
	lines := parseDiff("diff --git a/q.sql b/q.sql\nindex 111..222 100644\n--- a/q.sql\n+++ b/q.sql\n" +
		"@@ -1,3 +1,2 @@\n SELECT 1;\n--- trailing comment\n SELECT 2;\n")
	if len(lines) != 3 || lines[1].text != "-- trailing comment" || lines[1].kind != 'd' {
		t.Fatalf("rows = %+v", lines)
	}

	if lines[2].a != 3 || lines[2].b != 2 {
		t.Fatalf("old side must not skip: %+v", lines[2])
	}
}

func TestDiffHunksBinaryAndShow(t *testing.T) {
	if lines := parseDiff("@@ -1,1 +1,1 @@\n ctx\n@@ -9,1 +9,1 @@\n ctx2\n"); len(lines) != 3 || lines[1].kind != 'h' || lines[2].a != 9 {
		t.Fatalf("hunks = %+v", lines)
	}

	if lines := parseDiff("Binary files a/x.bin and b/x.bin differ\n"); len(lines) != 1 || lines[0].kind != 'p' {
		t.Fatalf("binary = %+v", lines)
	}

	show := "commit abc123\nAuthor: t <t@t>\n\n    Fix it\n\n a.go | 1 +\n" +
		"diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1,2 @@\n x\n+y\n" +
		"diff --git a/b.go b/b.go\n--- a/b.go\n+++ b/b.go\n@@ -3 +3 @@\n-old\n+new\n"
	lines := parseDiff(show)

	var kb strings.Builder
	for _, l := range lines {
		kb.WriteByte(l.kind)
	}

	kinds := kb.String()
	// Indented commit message lines stay plain: they are outside any hunk.
	if kinds != "ppppppfcafda" {
		t.Fatalf("show kinds = %q", kinds)
	}

	if lines[6].text != "a.go" || lines[9].text != "b.go" {
		t.Fatalf("file rows = %q %q", lines[6].text, lines[9].text)
	}

	styled, _, _, _ := renderDiff(lines, "", true)
	if !strings.Contains(styled[0], "commit abc123") || !strings.Contains(styled[11], bgParams(pal.diffAddBg)) {
		t.Fatalf("show render: %q / %q", styled[0], styled[11])
	}
}

// Side by side selects and stages the same lines inline does; the cursor
// moves by rows on its half, and a copy holds that half's lines only.
func TestSplitDiffSelection(t *testing.T) {
	applyLook("vscode", true, "ascii", nil)

	m := diffModel(t, 130, 20)
	press(m, "s")

	if !m.pv.split(m) {
		t.Fatal("s shows the diff side by side")
	}

	// Down the rows on the new half, then a selection over both changed
	// rows: one press a row, the deletion beside an addition no stop.
	press(m, "down", "shift+down", "shift+down")

	a, b, ok := m.pv.selection()
	if !ok || a.line != 2 || b.line != 4 {
		t.Fatalf("selection = %+v..%+v (%v)", a, b, ok)
	}

	want := "console.log(\"scm oh yeah\");\n// TODO: debounce input\nsearch(\"hello\");"
	if got := m.pv.halfText(); got != want {
		t.Fatalf("a copy is the new half's lines, no deletion: %q", got)
	}

	if !strings.Contains(m.View().Content, fmt.Sprintf("(%d selected)", len([]rune(want)))) {
		t.Fatal("the status bar counts what a copy holds")
	}

	dels, adds := m.pv.changedLines(m)
	if len(dels) != 1 || !dels[2] || len(adds) != 2 || !adds[2] || !adds[3] {
		t.Fatalf("selected changes: dels=%v adds=%v", dels, adds)
	}

	out := strings.Split(checkWidths(t, m), "\n")
	if !strings.Contains(m.View().Content, bgParams(pal.textSelBg)) {
		t.Fatal("the selected rows are tinted")
	}

	if !strings.Contains(out[m.panelH()-1], "stage/revert lines") {
		t.Fatalf("footer = %q", out[m.panelH()-1])
	}

	if !slices.ContainsFunc(m.pv.items(m), func(it item) bool { return it.label == "Stage Selected Ranges" }) {
		t.Fatal("the menu offers the line actions side by side too")
	}

	// A click picks the row under the mouse; its half decides which line.
	lw := (m.pvW() - 1) / 2
	click(m, m.mainX()+lw+2, 2, tea.MouseLeft)

	if at := m.pv.at(); at.line != 2 || m.pv.anchor != nil {
		t.Fatalf("clicking the new half selects line 2, got %+v", at)
	}

	click(m, m.mainX()+1, 2, tea.MouseLeft)

	if at := m.pv.at(); at.line != 1 {
		t.Fatalf("clicking the old half selects line 1, got %+v", at)
	}

	// The old half goes past the row it leaves empty and copies its own.
	press(m, "shift+down")

	if got := m.pv.halfText(); m.pv.at().line != 4 || got != "console.log(\"scm-playground up\");\nsearch(\"hello\");" {
		t.Fatalf("the old half's selection: line %d, %q", m.pv.at().line, got)
	}

	// A drag stays on the half it started on.
	click(m, m.mainX()+lw+2, 2, tea.MouseLeft)
	m.pv.dragTo(m, m.mainX()+1, 4, true)

	if got := m.pv.halfText(); got != "console.log(\"scm oh yeah\");\n// TODO: debounce input\nsearch(\"hello\");" {
		t.Fatalf("dragged over to the old half, the new half's lines: %q", got)
	}
}

func TestOpenFileFromDiff(t *testing.T) {
	m := diffModel(t, 120, 20)
	mustWrite(t, filepath.Join(m.ws, "src", "app.ts"), "a\nb\nc\nd\ne\n")

	// Row 3 is the second addition: new line 3 of the file.
	press(m, "down", "down", "down", "O")

	if m.pv.kind != pvFile || !strings.HasSuffix(m.pv.path, "src/app.ts") || m.pv.cur.line != 2 {
		t.Fatalf("O opens the file at the row's line: kind=%q path=%q line=%d", m.pv.kind, m.pv.path, m.pv.cur.line)
	}
}

func TestHorizontalWheel(t *testing.T) {
	for _, c := range []struct {
		mo   tea.Mouse
		want int
		ok   bool
	}{
		{tea.Mouse{Button: tea.MouseWheelRight}, 8, true},
		{tea.Mouse{Button: tea.MouseWheelLeft}, -8, true},
		{tea.Mouse{Button: tea.MouseWheelDown, Mod: tea.ModShift}, 8, true},
		{tea.Mouse{Button: tea.MouseWheelDown}, 0, false},
	} {
		if got, ok := wheelX(c.mo); got != c.want || ok != c.ok {
			t.Errorf("wheelX(%+v) = %d, %v; want %d, %v", c.mo, got, ok, c.want, c.ok)
		}
	}
}

// TestDiffFullToggle flips diff_full from a file's diff, by z or the header
// button, which offers the other mode; a commit's diff has neither.
func TestDiffFullToggle(t *testing.T) {
	applyLook("vscode", true, "ascii", nil)

	m := diffModel(t, 100, 20)
	if out := checkWidths(t, m); !strings.Contains(strings.Split(out, "\n")[0], "full") {
		t.Fatalf("the header offers the whole file:\n%s", out)
	}

	press(m, "z")

	if !m.st.Settings.DiffFull || !strings.Contains(strings.Split(checkWidths(t, m), "\n")[0], "changes") {
		t.Fatalf("z shows the whole file: diff_full = %v", m.st.Settings.DiffFull)
	}

	m.pv.kind = pvShow
	press(m, "z")

	if !m.st.Settings.DiffFull || slices.ContainsFunc(m.pv.buttons(m, 80), func(a rowAction) bool { return a.g == icFold }) {
		t.Fatal("a commit's diff has no whole-file mode")
	}
}

// TestDiffStatusLine: on a diff the status bar counts the file's lines, the
// new side's or a deleted row's old one, not the diff's rows.
func TestDiffStatusLine(t *testing.T) {
	m := diffModel(t, 100, 20)

	for i, mt := range m.pv.meta {
		m.pv.cur = pos{i, 0}
		out := checkWidths(t, m)

		want := cmp.Or(mt.b, mt.a)
		if got := strings.Contains(out, fmt.Sprintf(" Ln %d, Col 1 ", want)); got != (want > 0) || want == 0 && strings.Contains(out, " Ln ") {
			t.Fatalf("row %d (%+v): status bar\n%s", i, mt, strings.Split(out, "\n")[m.h-1])
		}
	}
}

// TestDiffSplitStatusLine shows the row cursor's line side by side too: a
// split diff moves a whole row, it does not only scroll.
func TestDiffSplitStatusLine(t *testing.T) {
	m := diffModel(t, 200, 20)
	m.st.Settings.DiffView = "split"

	if !m.pv.split(m) {
		t.Fatal("not split")
	}

	if status := strings.Split(checkWidths(t, m), "\n")[m.h-1]; !strings.Contains(status, " Ln ") {
		t.Fatalf("no position side by side: %q", status)
	}
}

// TestDiffFollowsStaging:a working-tree diff whose changes were all staged
// shows them as the index diff, its tab with it, not an empty page.
func TestDiffFollowsStaging(t *testing.T) {
	m := testModel(t)
	for _, a := range [][]string{
		{"init", "-q", "-b", "main"},
		{"config", "user.email", "t@t"},
		{"config", "user.name", "t"},
	} {
		mustGit(t, m.ws, a...)
	}

	mustWrite(t, filepath.Join(m.ws, "a.go"), "one\n")
	mustGit(t, m.ws, "add", "a.go")
	mustGit(t, m.ws, "commit", "-qm", "a")
	mustWrite(t, filepath.Join(m.ws, "a.go"), "two\n")

	fire(m, m.openDiff(m.ws, git.Entry{Path: "a.go", Letter: 'M'}, false))
	mustGit(t, m.ws, "add", "a.go")
	fire(m, m.refreshGit()) // the tick's refresh sees the index move
	fire(m, m.pv.reloadIfLive(m))

	if !m.pv.entry.Staged || !strings.Contains(m.pv.raw, "+two") {
		t.Fatalf("the diff follows its changes to the index: staged %v\n%s", m.pv.entry.Staged, m.pv.raw)
	}

	if len(m.editors) != 1 || m.editors[0].id() != m.pv.id() {
		t.Fatalf("the tab follows too: %d tabs", len(m.editors))
	}
}

// TestDiffHeaderNoWordHighlight lights no word on a diff's header and hunk
// rows, where a freshly opened diff's cursor sits: they name no code.
func TestDiffHeaderNoWordHighlight(t *testing.T) {
	const d = "diff --git a/search.ts b/search.ts\nindex 111..222 100644\n--- a/search.ts\n+++ b/search.ts\n" +
		"@@ -1,2 +1,2 @@\n import { search } from \"./search\";\n-search(1);\n+search(2);\n" +
		"diff --git a/search/b.ts b/search/b.ts\nindex 333..444 100644\n--- a/search/b.ts\n+++ b/search/b.ts\n@@ -1 +1 @@\n-x\n+y\n"

	m := testModelSized(t, 100, 20)
	m.pv = preview{kind: pvDiff, root: m.ws, path: "search.ts", entry: git.Entry{Path: "search.ts", Letter: 'M'}}
	m.preview, m.focus = true, onMain
	lines, plain, meta, numW := render(pvDiff, "search.ts", d, true)
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: d, lines: lines, plain: plain, meta: meta, numW: numW})

	for i, mt := range m.pv.meta {
		if mt.a != 0 || mt.b != 0 {
			continue
		}

		for col := range m.pv.plain[i] {
			m.pv.cur = pos{i, col}
			if w := m.pv.hlWord(); w != nil {
				t.Fatalf("row %d %q, col %d lights %q", i, string(m.pv.plain[i]), col, string(w))
			}
		}
	}
}

// TestDiffEmpty offers only close on a diff with no changes, and draws no
// cursor into its "(no changes)".
func TestDiffEmpty(t *testing.T) {
	m := testModelSized(t, 100, 20)
	m.pv = preview{kind: pvDiff, root: m.ws, path: "a.go", entry: git.Entry{Path: "a.go", Letter: 'M', Staged: true}}
	m.preview, m.focus = true, onMain
	lines, plain, meta, numW := render(pvDiff, "a.go", "(no changes)", true)
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: "(no changes)", lines: lines, plain: plain, meta: meta, numW: numW})
	m.pv.cur = pos{0, 1}

	if h := m.pv.hints(m); h != " q close" {
		t.Fatalf("hints: %q", h)
	}

	if _, _, ok := m.pv.cursor(m.pvW(), m.pvH()); ok {
		t.Fatal("a cursor in (no changes)")
	}
}

// TestDiffRevertAsksUnderLine opens the revert question under the cursor's
// row, as the menu that asked, not centred over the line it is about.
func TestDiffRevertAsksUnderLine(t *testing.T) {
	m := diffModel(t, 80, 30)
	_, below := m.lightbulb(0)
	m.pv.confirmRevert(m)

	if _, y, _, _, _ := m.modal.rect(m); y != below {
		t.Fatalf("dialog at row %d, the cursor's next row is %d", y, below)
	}
}

// TestPreviewLoadingQuiet offers only close, and no cursor position, while a
// tab is still loading: a plain file's hints and Ln 1 were the empty buffer's.
func TestPreviewLoadingQuiet(t *testing.T) {
	m := testModelSized(t, 100, 20)
	m.pv = preview{kind: pvRev, root: m.ws, path: "a.go", rev: "abc"}
	m.preview, m.focus = true, onMain

	if h := m.pv.hints(m); h != " q close" {
		t.Fatalf("hints while loading: %q", h)
	}

	if status := strings.Split(checkWidths(t, m), "\n")[m.h-1]; strings.Contains(status, " Ln ") {
		t.Fatalf("a position while loading: %q", status)
	}
}

// TestAskingShowsPlain shows "asking gopls…" as text from its first frame:
// the answer clears it before a decode would settle, leaving only noise.
func TestAskingShowsPlain(t *testing.T) {
	m := testModelSized(t, 100, 20)
	m.st.Settings.Anim = true
	m.noteFx() // the first look, after which a new flash decodes in
	m.flash("asking gopls…", false)
	m.noteFx()

	if status := strings.Split(checkWidths(t, m), "\n")[m.h-1]; !strings.Contains(status, "asking gopls…") {
		t.Fatalf("status %q", status)
	}
}

// TestEditorHintsByServer offers a server's keys only where one is set up,
// and Markdown's views in a Markdown file.
func TestEditorHintsByServer(t *testing.T) {
	m, _ := editorModel(t, "notes.md", "# a\n")
	if h := m.pv.hints(m); strings.Contains(h, "F12") || !strings.Contains(h, "^⇧v rendered") {
		t.Fatalf("Markdown: %q", h)
	}

	m, _ = editorModel(t, "a.go", "package a\n")
	if h := m.pv.hints(m); !strings.Contains(h, "F12 def") || strings.Contains(h, "rendered") {
		t.Fatalf("Go: %q", h)
	}

	// Unsaved, a narrow row keeps save: the server's keys go first.
	typeText(m, "x")

	if h := fitHints(m.pv.hints(m), 50); !strings.Contains(h, "^s save") {
		t.Fatalf("narrow, unsaved: %q", h)
	}
}

// TestDiffHintStaged names what m does: an index diff's menu only unstages.
func TestDiffHintStaged(t *testing.T) {
	m := diffModel(t, 160, 20)
	if h := m.pv.hints(m); !strings.Contains(h, "m stage/revert lines") {
		t.Fatalf("working-tree diff: %q", h)
	}

	m.pv.entry.Staged = true
	if h := m.pv.hints(m); !strings.Contains(h, "m unstage lines") {
		t.Fatalf("index diff: %q", h)
	}
}

// TestDiffMenuAtCursor opens m's menu under the cursor's row, as VS Code's
// context-menu key does, rather than centred over the line it acts on.
func TestDiffMenuAtCursor(t *testing.T) {
	m := diffModel(t, 80, 30)
	_, below := m.lightbulb(0)
	press(m, "m")

	if m.modal == nil {
		t.Fatal("no menu")
	}

	if _, y, _, _, _ := m.modal.rect(m); y != below {
		t.Fatalf("menu at row %d, the cursor's next row is %d", y, below)
	}
}
