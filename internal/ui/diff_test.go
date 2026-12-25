package ui

import (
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

	lines := parseDiff(sampleDiff, "a.go")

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

	if g := diffGutter(meta[0], numW, 0); !strings.HasPrefix(ansi.Strip(g), " 1  1  ") {
		t.Errorf("context gutter = %q", ansi.Strip(g))
	}

	if g := ansi.Strip(diffGutter(meta[1], numW, diffBg('d'))); g != " 2    - " {
		t.Errorf("deletion gutter = %q", g)
	}
}

func TestDiffDeletedDashesKeepGutters(t *testing.T) {
	// A deleted "-- comment" looks like a "--- a/file" header unless the parser is hunk-aware.
	lines := parseDiff("diff --git a/q.sql b/q.sql\nindex 111..222 100644\n--- a/q.sql\n+++ b/q.sql\n"+
		"@@ -1,3 +1,2 @@\n SELECT 1;\n--- trailing comment\n SELECT 2;\n", "q.sql")
	if len(lines) != 3 || lines[1].text != "-- trailing comment" || lines[1].kind != 'd' {
		t.Fatalf("rows = %+v", lines)
	}

	if lines[2].a != 3 || lines[2].b != 2 {
		t.Fatalf("old side must not skip: %+v", lines[2])
	}
}

func TestDiffHunksBinaryAndShow(t *testing.T) {
	if lines := parseDiff("@@ -1,1 +1,1 @@\n ctx\n@@ -9,1 +9,1 @@\n ctx2\n", "a.go"); len(lines) != 3 || lines[1].kind != 'h' || lines[2].a != 9 {
		t.Fatalf("hunks = %+v", lines)
	}

	if lines := parseDiff("Binary files a/x.bin and b/x.bin differ\n", "x.bin"); len(lines) != 1 || lines[0].kind != 'p' {
		t.Fatalf("binary = %+v", lines)
	}

	show := "commit abc123\nAuthor: t <t@t>\n\n    Fix it\n\n a.go | 1 +\n" +
		"diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1,2 @@\n x\n+y\n" +
		"diff --git a/b.go b/b.go\n--- a/b.go\n+++ b/b.go\n@@ -3 +3 @@\n-old\n+new\n"
	lines := parseDiff(show, "")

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

	if one := parseDiff(show[:strings.LastIndex(show, "diff --git")], ""); one[6].text != "a.go" {
		t.Fatalf("a commit of one file names it too, for its colors: %+v", one)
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

	dels, adds := m.pv.changedLines(m)
	if len(dels) != 1 || !dels[2] || len(adds) != 2 || !adds[2] || !adds[3] {
		t.Fatalf("selected changes: dels=%v adds=%v", dels, adds)
	}

	out := strings.Split(checkWidths(t, m), "\n")
	if !strings.Contains(m.View().Content, bgParams(pal.textSelBg)) {
		t.Fatal("the selected rows are tinted")
	}

	if !strings.Contains(out[m.h-1], "m stage") {
		t.Fatalf("footer = %q", out[m.h-1])
	}

	if !slices.ContainsFunc(m.pv.items(m), func(it item) bool { return it.label == "Stage Selected Ranges" }) {
		t.Fatal("the menu offers the line actions side by side too")
	}

	// A click picks the row under the mouse; its half decides which line.
	lw := (m.pvW() - 1) / 2
	click(m, m.mainX()+lw+2, m.mainY()+1, tea.MouseLeft)

	if at := m.pv.at(); at.line != 2 || m.pv.anchor != nil {
		t.Fatalf("clicking the new half selects line 2, got %+v", at)
	}

	click(m, m.mainX()+1, m.mainY()+1, tea.MouseLeft)

	if at := m.pv.at(); at.line != 1 {
		t.Fatalf("clicking the old half selects line 1, got %+v", at)
	}

	// The old half goes past the row it leaves empty and copies its own.
	press(m, "shift+down")

	if got := m.pv.halfText(); m.pv.at().line != 4 || got != "console.log(\"scm-playground up\");\nsearch(\"hello\");" {
		t.Fatalf("the old half's selection: line %d, %q", m.pv.at().line, got)
	}

	// A drag stays on the half it started on.
	click(m, m.mainX()+lw+2, m.mainY()+1, tea.MouseLeft)
	m.pv.dragTo(m, m.mainX()+1, m.mainY()+3, true)

	if got := m.pv.halfText(); got != "console.log(\"scm oh yeah\");\n// TODO: debounce input\nsearch(\"hello\");" {
		t.Fatalf("dragged over to the old half, the new half's lines: %q", got)
	}

	// The diff an agent took back while its menu was open.
	m.pv.anchor, m.pv.meta = nil, []lineMeta{}
	fire(m, m.pv.applyLines(m, git.StageLines))

	if m.msg != "no changed lines selected" {
		t.Fatalf("staging a diff with no lines left: %q", m.msg)
	}
}

// TestDiffCutShort: a file's diff over maxPreviewLines ends in a row saying
// how much is left out, and its title counts every change git has.
func TestDiffCutShort(t *testing.T) {
	m := commitModel(t)
	path := filepath.Join(m.ws, "big.txt")

	const n = 8000

	mustWrite(t, path, numbered(n))
	mustGit(t, m.ws, "add", ".")
	mustGit(t, m.ws, "commit", "-qm", "big")

	var tenth []int
	for i := 10; i <= n; i += 10 {
		tenth = append(tenth, i)
	}

	mustWrite(t, path, numbered(n, tenth...))
	seeGit(m)
	fire(m, m.enterPreview(m.openDiff(m.ws, m.scm.status[m.ws].Changes[0], true)))

	rows := len(parseDiff(m.pv.raw, "big.txt"))
	last := string(m.pv.plain[len(m.pv.plain)-1])

	if _, title := m.pv.label(m.ws); title != "working tree  800 changes" || last != fmt.Sprintf("[%d more lines]", rows-maxPreviewLines) {
		t.Fatalf("title %q, last row %q of %d", title, last, rows)
	}

	mustWrite(t, path, numbered(n, 10))
	seeGit(m)

	if _, title := m.pv.label(m.ws); title != "working tree  1 change" {
		t.Fatalf("short again: %q", title)
	}
}

// TestDiffWithoutLines: a changed mode or name shows as git tells it, alone or
// over the changed lines, and so does an empty file; none leaves the diff
// blank.
func TestDiffWithoutLines(t *testing.T) {
	const hunk = "index 1..2 100644\n--- a/f\n+++ b/f\n@@ -1 +1 @@\n-a\n+b\n"

	for _, c := range []struct {
		raw  string
		want []string
	}{
		{"old mode 100644\nnew mode 100755\n", []string{"old mode 100644", "new mode 100755"}},
		{"old mode 100644\nnew mode 100755\n" + hunk, []string{"old mode 100644", "new mode 100755", "a", "b"}},
		{"similarity index 100%\nrename from e\nrename to f\n", []string{"rename from e", "rename to f"}},
		{"new file mode 100644\nindex 0000000..e69de29\n", []string{"new file mode 100644"}},
		{"deleted file mode 100755\nindex e69de29..0000000\n", []string{"deleted file mode 100755"}},
		{hunk, []string{"a", "b"}},
	} {
		if _, plain, _, _ := render(pvDiff, "f", "diff --git a/f b/f\n"+c.raw, true); !slices.Equal(plain, c.want) {
			t.Errorf("%q shows %q, want %q", c.raw, plain, c.want)
		}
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

// TestDiffFullToggle shows a file's diff whole and folded again, by z, which
// the menu names; a commit's diff has neither.
func TestDiffFullToggle(t *testing.T) {
	applyLook("vscode", true, "ascii", nil)

	m := diffModel(t, 100, 20)
	offered := func() bool {
		return slices.ContainsFunc(m.pv.items(m), func(it item) bool { return it.label == "Toggle Collapse Unchanged Regions" })
	}

	if !offered() {
		t.Fatalf("the menu offers the whole file: %+v", m.pv.items(m))
	}

	press(m, "z")

	if !m.pv.full {
		t.Fatal("z shows the whole file")
	}

	press(m, "z")

	if m.pv.full {
		t.Fatal("z folds it again")
	}

	press(m, "z")

	m.pv.kind = pvShow
	press(m, "z")

	if !m.pv.full || offered() {
		t.Fatal("a commit's diff has no whole-file mode")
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

	if h := m.pv.hints(m); h != "esc close" {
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
	m.pv.setLine(m, changes(m.pv.meta)[0][0])

	_, below := m.lightbulb(0)
	m.pv.confirmRevert(m)

	if _, y, _, _, _ := m.modal.rect(m); y != below {
		t.Fatalf("dialog at row %d, the cursor's next row is %d", y, below)
	}

	// An agent opens another diff under it: Revert is not about that one.
	m.pv.path, m.pv.entry.Path = "other.go", "other.go"
	choose(t, m, "Revert")

	if m.scm.busy != "" {
		t.Fatalf("%s other.go", m.scm.busy)
	}
}

// TestPreviewLoadingQuiet offers only close while a tab is still loading: a
// plain file's hints were the empty buffer's.
func TestPreviewLoadingQuiet(t *testing.T) {
	m := testModelSized(t, 100, 20)
	m.pv = preview{kind: pvRev, root: m.ws, path: "a.go", rev: "abc"}
	m.preview, m.focus = true, onMain

	if h := m.pv.hints(m); h != "esc close" {
		t.Fatalf("hints while loading: %q", h)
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
	if h := m.pv.hints(m); !strings.Contains(h, "F12 definition") || strings.Contains(h, "rendered") {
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
	if h := m.pv.hints(m); !strings.Contains(h, "m stage") {
		t.Fatalf("working-tree diff: %q", h)
	}

	m.pv.entry.Staged = true
	if h := m.pv.hints(m); !strings.Contains(h, "m unstage") {
		t.Fatalf("index diff: %q", h)
	}
}

// TestChangesRowHints has the bottom row say what the keys do on the row
// selected.
func TestChangesRowHints(t *testing.T) {
	m := gitModel(t)
	seen := map[string]bool{}
	changes := git.Status{Staged: []git.Entry{{Path: "e.go", Letter: 'M', Staged: true}}, Changes: []git.Entry{{Path: "a/b.go", Letter: 'M'}}}
	m.scm.onGit(m, gitMsg{ws: m.ws, repos: []string{m.ws}, status: map[string]git.Status{m.ws: changes}})

	for i, r := range m.scm.rows {
		m.scm.sel = i
		want := "⏎ fold"

		if r.kind == rowFile {
			want = ifElse(r.entry.Staged, "⏎ unstage  o diff", "⏎ stage  o diff")
		}

		if got := m.scm.rowHints(); got != want {
			t.Fatalf("on %+v: %q, want %q", r, got, want)
		}

		seen[want] = true
	}

	if len(seen) != 3 {
		t.Fatalf("rows of every kind: %v", seen)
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

// TestRevertOfAChangedDiff refuses to revert lines of a diff that is not the
// file's any more: an agent wrote it under the question, and moved them.
func TestRevertOfAChangedDiff(t *testing.T) {
	m := commitModel(t)
	path := filepath.Join(m.ws, "f.txt")

	mustWrite(t, path, "1\n2\n3\n4\n5\n")
	mustGit(t, m.ws, "add", "-A")
	mustGit(t, m.ws, "commit", "-qm", "lines")
	mustWrite(t, path, "1\n2\n3\n4\nFIVE\n")

	fire(m, m.openDiff(m.ws, git.Entry{Path: "f.txt", Letter: 'M'}, false))
	m.focus = onMain

	revert := func(change int) {
		t.Helper()
		m.pv.setLine(m, changes(m.pv.meta)[change][0])
		m.pv.confirmRevert(m)
	}

	revert(0)
	mustWrite(t, path, "a\nb\n1\n2\n3\n4\nFIVE\n")
	fire(m, m.modal.choose(m, 0))

	if got := mustRead(t, path); got != "a\nb\n1\n2\n3\n4\nFIVE\n" || !strings.Contains(m.msg, "diff changed") {
		t.Fatalf("says %q, the file reads %q", m.msg, got)
	}

	fire(m, m.pv.load(m))
	revert(1)
	fire(m, m.modal.choose(m, 0))

	if got := mustRead(t, path); got != "a\nb\n1\n2\n3\n4\n5\n" {
		t.Fatalf("the second change taken back: %q", got)
	}
}

// FuzzParseDiff writes lines as a diff of one hunk, a letter of kinds each: c
// kept, d removed, a added. They come back with their numbers.
func FuzzParseDiff(f *testing.F) {
	f.Add("one\n-- two\n\n@@ x\ndiff --git a/x b/x", "cdadc", 7, 9)

	f.Fuzz(func(t *testing.T, text, kinds string, a, b int) {
		if a < 0 || b < 0 {
			return
		}

		lines := strings.Split(text, "\n")
		raw := fmt.Sprintf("diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -%d,1 +%d,1 @@ func\n", a, b)

		var want []diffLine

		for i, l := range lines {
			if i >= len(kinds) {
				break
			}

			switch kinds[i] {
			case 'd':
				raw += "-" + l + "\n"
				want = append(want, diffLine{lineMeta{a: a, kind: 'd'}, l})
				a++

			case 'a':
				raw += "+" + l + "\n"
				want = append(want, diffLine{lineMeta{b: b, kind: 'a'}, l})
				b++

			default:
				raw += " " + l + "\n"
				want = append(want, diffLine{lineMeta{a: a, b: b, kind: 'c'}, l})
				a++
				b++
			}
		}

		if got := parseDiff(raw, "x"); !slices.Equal(got, want) {
			t.Fatalf("%q\ngot  %+v\nwant %+v", raw, got, want)
		}
	})
}
