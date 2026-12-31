package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestSearchEngines(t *testing.T) {
	root := t.TempDir()
	mustWrite(t, filepath.Join(root, "a.txt"), "Hello world\nnothing\nsay hello hello\n")
	mustWrite(t, filepath.Join(root, "sub", "b.go"), "\thello()\n")
	mustGit(t, root, "init", "-q")

	engines := []string{"git", "grep"}
	if _, err := exec.LookPath("rg"); err == nil {
		engines = append(engines, "rg")
	}

	for _, e := range engines {
		for _, c := range []struct {
			o    searchOpts
			want string
		}{
			{searchOpts{query: "hello"}, "a.txt:3 sub/b.go:1"},
			{searchOpts{query: "hello", caseSens: true}, "a.txt:2 sub/b.go:1"},
			{searchOpts{query: "hell", word: true}, ""},
			{searchOpts{query: `hel+o\(`, regex: true}, "sub/b.go:1"},
			{searchOpts{query: "("}, "sub/b.go:1"},
			{searchOpts{query: "hello", include: "*.go"}, "sub/b.go:1"},
			{searchOpts{query: looseQuery("hel-lo("), regex: true}, "sub/b.go:1"},
		} {
			files, _, err := runSearch(context.Background(), root, c.o, e, nil)

			var got []string
			for _, f := range files {
				got = append(got, fmt.Sprintf("%s:%d", f.path, f.count))
			}

			if err != nil || strings.Join(got, " ") != c.want {
				t.Errorf("%s %+v = %q (%v), want %q", e, c.o, got, err, c.want)
			}
		}

		files, _, _ := runSearch(context.Background(), root, searchOpts{query: "hello"}, e, nil)
		if len(files) == 0 || len(files[0].lines) != 2 || !slices.Equal(files[0].lines[1].ranges, [][2]int{{4, 9}, {10, 15}}) || files[0].lines[1].line != 3 {
			t.Errorf("%s: match ranges %+v", e, files)
		}

		if _, _, err := runSearch(context.Background(), root, searchOpts{query: "(", regex: true}, e, nil); err == nil {
			t.Errorf("%s: an invalid regex reports an error", e)
		} else if e == "rg" && err.Error() != "regex parse error: unclosed group" {
			t.Errorf("rg says why the regex is invalid: %v", err)
		}
	}
}

func TestSearchView(t *testing.T) {
	m := testModel(t)
	press(m, "ctrl+shift+f")

	if v := m.side; v != viewSearch || !m.sr.query.Focused() {
		t.Fatal("⌃⇧f opens Search with the caret in the query")
	}

	press(m, "p", "a", "c", "k")

	if !m.sr.busy {
		t.Fatal("typing schedules a search")
	}

	searchNow(m)

	out := checkWidths(t, m)
	if !strings.Contains(out, "1 result in 1 file") || !strings.Contains(out, "package x") || !strings.Contains(out, "x.go") {
		t.Fatalf("results:\n%s", out)
	}

	press(m, "enter", "enter") // from the query to the first match, then open it

	if m.pv.kind != pvFile || !strings.HasSuffix(m.pv.path, "x.go") || m.pv.anchor == nil || *m.pv.anchor != (pos{0, 0}) || m.pv.cur != (pos{0, 4}) {
		t.Fatalf("open match: kind=%q path=%q anchor=%v cur=%v", m.pv.kind, m.pv.path, m.pv.anchor, m.pv.cur)
	}

	press(m, "ctrl+shift+f", "alt+r")

	if !m.sr.regex || !m.sr.busy {
		t.Fatal("alt+r turns on regex and searches again")
	}

	if out := checkWidths(t, m); !strings.Contains(out, icRegex.s()) {
		t.Fatalf("the query's row says which switches are on:\n%s", out)
	}
}

func TestReplaceLine(t *testing.T) {
	re := matcher(searchOpts{query: `([a-z])(\d)`, regex: true, caseSens: true})
	if out, n := replaceLine("a1 b2", re, "$2$1", true, false); out != "1a 2b" || n != 2 {
		t.Fatalf("regex replace = %q (%d)", out, n)
	}

	if out, n := replaceLine("a1 b2", re, "$2", false, false); out != "$2 $2" || n != 2 {
		t.Fatalf("literal replace = %q (%d)", out, n)
	}
}

func TestPreserveCase(t *testing.T) {
	re := matcher(searchOpts{query: "foo"})
	for in, want := range map[string]string{"foo bar": "baz bar", "FOO bar": "BAZ bar", "Foo bar": "Baz bar"} {
		if out, _ := replaceLine(in, re, "baz", false, true); out != want {
			t.Errorf("replace %q = %q, want %q", in, out, want)
		}
	}
}

func TestSearchTreeAndExclude(t *testing.T) {
	root := t.TempDir()
	mustMkdir(t, filepath.Join(root, "src", "deep"))
	mustWrite(t, filepath.Join(root, "src", "a.go"), "hello\n")
	mustWrite(t, filepath.Join(root, "src", "deep", "b.go"), "hello\n")
	mustWrite(t, filepath.Join(root, "skip.txt"), "hello\n")
	mustGit(t, root, "init", "-q")

	for _, e := range []string{"git", "grep"} {
		files, _, err := runSearch(context.Background(), root, searchOpts{query: "hello", exclude: "*.txt"}, e, nil)

		var got []string
		for _, f := range files {
			got = append(got, f.path)
		}

		if err != nil || !slices.Equal(got, []string{"src/a.go", "src/deep/b.go"}) {
			t.Errorf("%s exclude: %v %v", e, got, err)
		}
	}

	m := testModel(t)
	m.sr.ws = root
	m.sr.files = []searchFile{
		{path: "src/a.go", count: 1, lines: []searchLine{{line: 1, text: "hello"}}},
		{path: "src/deep/b.go", count: 2, lines: []searchLine{{line: 1, text: "hello"}}},
	}
	m.sr.tree = true

	var labels []string

	for _, r := range m.sr.rows() {
		switch {
		case r.file < 0:
			labels = append(labels, r.label+strconv.Itoa(r.count))
		case r.line < 0:
			labels = append(labels, filepath.Base(m.sr.files[r.file].path))
		}
	}

	if !slices.Equal(labels, []string{"src3", "deep2", "b.go", "a.go"}) {
		t.Fatalf("tree rows = %v", labels)
	}
	// Indent guides run under each open folder's and file's chevron; b.go's
	// is lit while its line is selected.
	m.sr.l.sel = 3

	lines := m.sr.lines(m, 40, 30)
	for name, want := range map[string]struct {
		lead string
		lit  int
	}{"src": {" ▾ ", -1}, "deep": {" │ ▾ ", -1}, "b.go": {" │ │ ▾ ", -1}, "hello": {" │ │ │   ", 2}, "a.go": {" │ ▾ ", -1}} {
		if got, lit := treeLead(t, lines, name); !strings.HasPrefix(got, want.lead) || strings.Count(got, "│") != strings.Count(want.lead, "│") || lit != want.lit {
			t.Errorf("%s: %q lit %d, want %q lit %d", name, got, lit, want.lead, want.lit)
		}
	}

	press(m, "ctrl+shift+f")

	if out := checkWidths(t, m); !strings.Contains(out, "deep") {
		t.Fatalf("tree view:\n%s", out)
	}
}

// TestSearchPage pages the results with pgup pgdn, scrolling the list.
func TestSearchPage(t *testing.T) {
	m := testModelSized(t, 100, 12)
	for i := range 20 {
		m.sr.files = append(m.sr.files, searchFile{path: fmt.Sprintf("f%02d.go", i), count: 1, lines: []searchLine{{line: 1, text: "hello"}}})
	}

	m.sr.l.sel = 0
	m.sr.key(m, tea.KeyPressMsg{Code: tea.KeyPgDown})

	if m.sr.l.sel == 0 || m.sr.l.top == 0 {
		t.Fatalf("pgdown: sel %d, top %d", m.sr.l.sel, m.sr.l.top)
	}

	m.sr.key(m, tea.KeyPressMsg{Code: tea.KeyPgUp})
	m.sr.key(m, tea.KeyPressMsg{Code: tea.KeyPgUp})

	if m.sr.l.sel != 0 || m.sr.l.top != 0 {
		t.Fatalf("pgup back to the top: sel %d, top %d", m.sr.l.sel, m.sr.l.top)
	}
}

// searchNow runs the search the query waits for and hands Update every
// batch, the last included.
func searchNow(m *Model) {
	cmd := m.sr.onTick(m, m.sr.gen)
	for {
		msg, _ := cmd().(searchMsg)
		m.Update(msg)

		if !msg.partial {
			return
		}

		cmd = waitSearch(msg.ch)
	}
}

// runSearch hands over what it found so far while the engine runs, sorted
// as the end result is, each batch a part of the next, the last one whole.
func TestSearchBatches(t *testing.T) {
	root := t.TempDir()
	for i := range 400 {
		mustWrite(t, filepath.Join(root, fmt.Sprintf("d%03d", i/50), fmt.Sprintf("f%03d.txt", i)), strings.Repeat("needle\n", 3)) // 1200 matches, under maxSearchMatches
	}

	var batches [][]searchFile

	files, _, err := runSearch(context.Background(), root, searchOpts{query: "needle"}, "grep", func(fs []searchFile) { batches = append(batches, fs) })
	if err != nil || len(files) != 400 {
		t.Fatalf("%d files (%v)", len(files), err)
	}

	if len(batches) == 0 || len(batches[0]) == 0 {
		t.Fatal("the first match makes no batch")
	}

	for _, b := range batches {
		if !slices.IsSortedFunc(b, func(a, c searchFile) int { return strings.Compare(a.path, c.path) }) || len(b) > len(files) {
			t.Fatalf("a batch of %d, unsorted or too many", len(b))
		}
	}
}

// A result line too long for its row starts a little before its first match
// and shows the match whole; one that fits is not cut.
func TestMatchSegs(t *testing.T) {
	find := func(text, match string) searchLine {
		a := strings.Index(text, match)
		return searchLine{text: text, ranges: [][2]int{{a, a + len(match)}}}
	}

	for _, c := range []struct {
		ln   searchLine
		w    int
		want string
	}{
		{find("\t\treturn needle", "needle"), 21, "return needle"},
		{find("\tfor _, s := range needle(x, y) {", "needle"), 21, "…nge needle(x, y) {"},
		{find("\tfoo(needle, and so much more text)", "needle"), 21, "foo(needle, and so mu"},
		{find("šššššššššššš needle šššššššš", "needle"), 12, "…ššš needle "},
		{find("a long way to needle and on", "needle"), 9, "… needle "},
		{find("a long way to needle and on", "needle"), 7, "needle "},
		{find("a long way to needle and on", "needle"), 4, "need"},
		{searchLine{text: "  x needle and more of it", ranges: [][2]int{{0, 1}, {4, 10}}}, 10, "x needle a"},
		{searchLine{text: "  no ranges in this one"}, 9, "no ranges"},
	} {
		var b strings.Builder
		for _, s := range matchSegs(c.ln, c.w, plain, dim) {
			b.WriteString(s.s)
		}

		if got := ansi.Truncate(b.String(), c.w, ""); got != c.want {
			t.Errorf("%q in %d cells: %q, want %q", c.ln.text, c.w, got, c.want)
		}
	}
}

// A batch while the search runs keeps the selection on its line and the
// search busy; the last one ends it.
func TestSearchKeepsSelection(t *testing.T) {
	m := testModel(t)
	press(m, "ctrl+shift+f", "x")

	gen, ch := m.sr.gen, make(chan searchMsg, 1)
	b := searchFile{path: "b.go", count: 1, lines: []searchLine{{line: 7, text: "x"}}}
	c := searchFile{path: "c.go", count: 1, lines: []searchLine{{line: 3, text: "x"}}}

	m.Update(searchMsg{gen: gen, files: []searchFile{c}, partial: true, ch: ch})
	m.sr.l.sel = 1 // c.go's line 3

	a := searchFile{path: "a.go", count: 1, lines: []searchLine{{line: 1, text: "x"}}}
	if _, cmd := m.Update(searchMsg{gen: gen, files: []searchFile{a, b, c}, partial: true, ch: ch}); cmd == nil || !m.sr.busy {
		t.Fatal("a batch while the search runs stops waiting")
	}

	if r := m.sr.rows()[m.sr.l.sel]; m.sr.files[r.file].path != "c.go" || r.line != 0 {
		t.Fatalf("the selection moved to %+v", r)
	}

	m.Update(searchMsg{gen: gen, files: []searchFile{a, b, c}, ch: ch})

	if m.sr.busy || !strings.Contains(checkWidths(t, m), "   3 x") {
		t.Fatalf("the last batch: busy %v\n%s", m.sr.busy, checkWidths(t, m))
	}
}

// TestSearchFolds: a folder of the tree folds like a file, with ← → ⏎.
func TestSearchFolds(t *testing.T) {
	m := testModel(t)
	press(m, "ctrl+shift+f", "x")

	b := searchFile{path: "src/b.go", count: 1, lines: []searchLine{{line: 7, text: "x"}}}
	c := searchFile{path: "src/c.go", count: 1, lines: []searchLine{{line: 3, text: "x"}}}
	found := searchMsg{gen: m.sr.gen, files: []searchFile{b, c}}
	m.Update(found)
	press(m, "enter", "C", "right", "down", "right")

	if rows := m.sr.rows(); len(rows) != 3 || rows[1].line != 0 || m.sr.l.sel != 0 {
		t.Fatalf("collapsed, then b.go opened: %+v, on %d", rows, m.sr.l.sel)
	}

	press(m, "C", "up")
	m.Update(found)
	press(m, "enter", "right") // from the query, b.go still folded

	if rows := m.sr.rows(); len(rows) != 3 || m.sr.l.sel != 0 {
		t.Fatalf("from the query to a folded file: %+v, on %d", rows, m.sr.l.sel)
	}

	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))
	press(m, "ctrl+shift+f", "enter", "t", "down", "left")

	if rows := m.sr.rows(); len(rows) != 1 || m.sr.l.sel != 0 {
		t.Fatalf("← on a folder: %+v, on %d", rows, m.sr.l.sel)
	}

	press(m, "enter")

	if n := len(m.sr.rows()); n != 4 || m.focus != onSide {
		t.Fatalf("⏎ on a folder: %d rows, the keyboard in %d", n, m.focus)
	}

	checkWidths(t, m)
}

// ctrl+i opens the files to include and exclude under the query, t turns the
// list into a tree; a match shows its line.
func TestSearchHeader(t *testing.T) {
	m := testModel(t)
	press(m, "ctrl+shift+f", "p", "a", "c", "k")
	searchNow(m)

	rc, top := m.sideRect(), m.bodyTop(viewSearch)

	if out := checkWidths(t, m); !strings.Contains(out, "pack") || !strings.Contains(out, "1 result in 1 file") || !strings.Contains(out, "   1 package x") {
		t.Fatalf("header and match:\n%s", out)
	}

	press(m, "ctrl+i")

	if out := checkWidths(t, m); !m.sr.showDetails || !strings.Contains(out, incLead) || !strings.Contains(out, excLead) {
		t.Fatalf("ctrl+i opens include and exclude:\n%s", out)
	}

	click(m, rc.x+14, top+2, tea.MouseLeft)

	if !m.sr.include.Focused() {
		t.Fatal("a click on include gives it the keyboard")
	}

	press(m, "enter", "down", "t") // out of the boxes, to the results

	if !m.sr.tree {
		t.Fatalf("t turns the list into a tree: %+v", m.sr)
	}

	w := m.viewRect(viewSearch).w
	x0 := m.viewRect(viewSearch).x

	click(m, x0+w-2, top+1, tea.MouseLeft) // the rule's end
	click(m, x0+m.sr.toggles(w)[0].x+1, top, tea.MouseLeft)

	if m.sr.showDetails || !m.sr.caseSens {
		t.Fatalf("clicks on the rule's end and on match case: include %v, case %v", m.sr.showDetails, m.sr.caseSens)
	}

	searchNow(m)
	click(m, x0+m.sr.sumActs(w)[0].x+1, top+2, tea.MouseLeft)

	if m.sr.tree {
		t.Fatal("a click on list leaves the tree")
	}

	click(m, x0+m.sr.sumActs(w)[1].x+1, top+2, tea.MouseLeft)

	if m.sr.query.Value() != "" || len(m.sr.files) != 0 {
		t.Fatalf("✕ clears the query and its results: %q, %d", m.sr.query.Value(), len(m.sr.files))
	}
}

// A key typed with the files to exclude focused goes in that box.
func TestSearchTypesInFilesToExclude(t *testing.T) {
	m := testModel(t)
	press(m, "ctrl+shift+f")
	m.sr.showDetails = true
	press(m, "tab", "tab", "x")

	if m.sr.exclude.Value() != "x" {
		t.Fatalf("query %q, include %q, exclude %q", m.sr.query.Value(), m.sr.include.Value(), m.sr.exclude.Value())
	}
}

// FuzzSearchLine: a line `git grep -z` and one rg print come back whole, their
// matches where the pattern has them, and the row drawn of it colors just
// those.
func FuzzSearchLine(f *testing.F) {
	f.Add("a b.go", 3, "\t\tfoo(bar) foo", "foo")
	f.Add("č/x", 1, "漢 needle at the end of a long line, past the row", "end")

	f.Fuzz(func(t *testing.T, path string, n int, text, find string) {
		if path == "" || strings.ContainsAny(path, "\x00\n") || n < 1 || find == "" || strings.ContainsAny(text, "\r\n") ||
			!utf8.ValidString(path) || !utf8.ValidString(text) || !utf8.ValidString(find) {
			return
		}

		quoted := func(s string) string {
			b, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}

			return string(b)
		}

		re := regexp.MustCompile(regexp.QuoteMeta(find))
		want := searchLine{line: n, text: text}

		var spans []string

		for _, r := range re.FindAllStringIndex(text, -1) {
			want.ranges = append(want.ranges, [2]int{r[0], r[1]})
			spans = append(spans, fmt.Sprintf(`{"match":{"text":%s},"start":%d,"end":%d}`, quoted(find), r[0], r[1]))
		}

		ev := fmt.Sprintf(`{"type":"match","data":{"path":{"text":%s},"lines":{"text":%s},"line_number":%d,"absolute_offset":0,"submatches":[%s]}}`,
			quoted(path), quoted(text+"\n"), n, strings.Join(spans, ","))

		for engine, line := range map[string]string{"git": fmt.Sprintf("%s\x00%d\x00%s", path, n, text), "grep": fmt.Sprintf("%s\x00%d:%s", path, n, text), "rg": ev} {
			p, ln, ok := parseSearchLine(engine, []byte(line), re)
			if !ok || p != path || !reflect.DeepEqual(ln, want) {
				t.Fatalf("%s: %q %+v %v, want %+v", engine, p, ln, ok, want)
			}
		}

		var lit, all strings.Builder

		for _, sg := range matchSegs(want, 1<<20, style{}, style{}) {
			all.WriteString(sg.s)

			if sg.ownBg {
				lit.WriteString(sg.s)
			}
		}

		tabless := strings.ReplaceAll(text, "\t", " ")
		if got := strings.TrimLeft(tabless, " "); all.String() != got {
			t.Fatalf("the row of %q reads %q", text, all.String())
		}

		if want := strings.Repeat(strings.ReplaceAll(find, "\t", " "), len(want.ranges)); !strings.HasSuffix(want, lit.String()) { // the first may start in the indentation
			t.Fatalf("lit in %q: %q, want %q", text, lit.String(), want)
		}
	})
}

// FuzzReplaceLine: a replacement takes the place of each match and of nothing
// else, and the match's case changes its letters' alone.
func FuzzReplaceLine(f *testing.F) {
	f.Add("Foo foo FOO", "foo", "čaj")
	f.Add("a.b", ".", "$1")

	f.Fuzz(func(t *testing.T, line, find, with string) {
		if find == "" || !utf8.ValidString(line) || !utf8.ValidString(find) || !utf8.ValidString(with) {
			return
		}

		re := regexp.MustCompile("(?i)" + regexp.QuoteMeta(find))
		parts := re.Split(line, -1)

		if got, n := replaceLine(line, re, with, false, false); got != strings.Join(parts, with) || n != len(parts)-1 {
			t.Fatalf("%q with %q for %q: %q, %d times", line, with, find, got, n)
		}

		got, _ := replaceLine(line, re, with, false, true)
		for _, m := range re.FindAllString(line, -1) {
			rep := keepCase(m, with)
			if !utf8.ValidString(rep) || utf8.RuneCountInString(rep) != utf8.RuneCountInString(with) {
				t.Fatalf("%q in the case of %q: %q", with, m, rep)
			}

			var ok bool
			if got, ok = strings.CutPrefix(got, parts[0]+rep); !ok {
				t.Fatalf("%q with %q for %q: rest %q", line, with, find, got)
			}

			parts = parts[1:]
		}

		if got != parts[0] {
			t.Fatalf("%q with %q for %q ends in %q", line, with, find, got)
		}
	})
}

// FuzzRgMatch: what parseRgMatch reads itself is what encoding/json reads.
func FuzzRgMatch(f *testing.F) {
	f.Add(`{"type":"match","data":{"path":{"text":"./a b.go"},"lines":{"text":"\tsay \"hi\"\r\n"},"line_number":3,"absolute_offset":0,"submatches":[{"match":{"text":"hi"},"start":6,"end":8},{"match":{"text":"\\"},"start":9,"end":900}]}}`)
	f.Add(`{"type":"match","data":{"path":{"text":"x"},"lines":{"bytes":"/w=="},"line_number":3,"absolute_offset":0,"submatches":[]}}`)
	f.Add(`{"type":"match","data":{"path":{"text":"x"},"lines":{"text":"\u001b[0m é"},"line_number":10,"absolute_offset":7,"submatches":[]}}`)
	f.Add(`{"type":"end","data":{"path":{"text":"x"}}}`)

	f.Fuzz(func(t *testing.T, raw string) {
		p, ln, ok := parseRgMatch([]byte(raw))
		if !ok {
			return
		}

		var ev struct {
			Type string
			Data struct {
				Path, Lines struct{ Text string }
				LineNumber  int `json:"line_number"`
				Submatches  []struct{ Start, End int }
			}
		}
		if err := json.Unmarshal([]byte(raw), &ev); err != nil {
			t.Fatalf("%q read, but %v", raw, err)
		}

		want := searchLine{line: ev.Data.LineNumber, text: strings.TrimRight(ev.Data.Lines.Text, "\r\n")}
		for _, m := range ev.Data.Submatches {
			want.ranges = append(want.ranges, [2]int{min(m.Start, len(want.text)), min(m.End, len(want.text))})
		}

		if ev.Type != "match" || p != ev.Data.Path.Text || !reflect.DeepEqual(ln, want) {
			t.Fatalf("%q: %q %+v, want %q %+v", raw, p, ln, ev.Data.Path.Text, want)
		}
	})
}

// TestHiddenFilesToInclude: the caret in a box that goes moves to the query.
func TestHiddenFilesToInclude(t *testing.T) {
	m := testModelSized(t, 120, 30)
	_ = m.openSearch()
	press(m, "ctrl+i", "tab", "x", "ctrl+i", "a", "b")

	if q, in := m.sr.query.Value(), m.sr.include.Value(); q != "ab" || in != "x" {
		t.Fatalf("query %q, files to include %q", q, in)
	}
}

// TestSearchPastLongLine: a line too long to read is left out and what is
// found after it still comes, or the engine waits for ever to write the rest.
func TestSearchPastLongLine(t *testing.T) {
	root := t.TempDir()
	mustGit(t, root, "init", "-q")
	mustWrite(t, filepath.Join(root, "a.js"), strings.Repeat("x", maxSearchOut)+"needle\nneedle\n")

	for _, engine := range []string{"rg", "git", "grep"} {
		if _, err := exec.LookPath(engine); err != nil {
			continue
		}

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		files, truncated, err := runSearch(ctx, root, searchOpts{query: "needle"}, engine, nil)
		ended := ctx.Err() == nil

		cancel()

		if !ended || err != nil || !truncated || len(files) != 1 || len(files[0].lines) != 1 || files[0].lines[0].line != 2 {
			t.Errorf("%s: ended %v (%v), truncated %v, %d files; want line 2 alone and that something is left out", engine, ended, err, truncated, len(files))
		}
	}
}
