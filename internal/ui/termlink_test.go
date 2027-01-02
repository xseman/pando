package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/proto"
)

// linkText is a link as the corpus writes it: the text it covers, then its
// path or URL and its line and column.
func linkText(s string, l termLink) string {
	text := ansi.Cut(s, l.from, l.to)
	switch {
	case l.url != "" && l.line > 0:
		return fmt.Sprintf("%s → %s %d:%d", text, l.url, l.line, l.col)
	case l.url != "":
		return text + " → " + l.url
	}

	return fmt.Sprintf("%s → %s %d:%d", text, l.path, l.line, l.col)
}

// TestTextLinks is what the terminals' tools print: each line and the links
// VS Code's terminal finds in it.
func TestTextLinks(t *testing.T) {
	for _, c := range []struct {
		line string
		want []string
	}{
		{"    app_test.go:42: expected 1, got 2", []string{"app_test.go:42 → app_test.go 42:0"}},
		{"internal/ui/app.go:123:45: undefined: foo", []string{"internal/ui/app.go:123:45 → internal/ui/app.go 123:45"}},
		{"src/app.ts(12,5): error TS2304: Cannot find name 'x'.", []string{"src/app.ts(12,5) → src/app.ts 12:5"}},
		{"src/app.ts:12:5 - error TS2304", []string{"src/app.ts:12:5 → src/app.ts 12:5"}},
		{`  File "/usr/lib/python3.12/json/__init__.py", line 293, in load`, []string{`/usr/lib/python3.12/json/__init__.py", line 293 → /usr/lib/python3.12/json/__init__.py 293:0`}},
		{`  File "/run/x/dir with space/x y.py", line 12, in f`, []string{`/run/x/dir with space/x y.py", line 12 → /run/x/dir with space/x y.py 12:0`}},
		{`"src/a b.ts":3:4 - error`, []string{`src/a b.ts":3:4 → src/a b.ts 3:4`}},
		{`echo "edited a.go and b c"`, []string{"a.go → a.go 0:0"}},
		{"internal/ui/app.go:123:\treturn x", []string{"internal/ui/app.go:123 → internal/ui/app.go 123:0"}},
		{"⏺ Update(internal/ui/termlink.go)", []string{"internal/ui/termlink.go → internal/ui/termlink.go 0:0"}},
		{"• Edited internal/ui/app.go (+12 -3)", []string{"internal/ui/app.go → internal/ui/app.go 0:0"}},
		{"+++ b/internal/ui/app.go", []string{"b/internal/ui/app.go → b/internal/ui/app.go 0:0"}},
		{"--- a/x.go", []string{"a/x.go → a/x.go 0:0"}},
		{"see https://github.com/xseman/pando/pull/12.", []string{"https://github.com/xseman/pando/pull/12 → https://github.com/xseman/pando/pull/12"}},
		{"(https://en.wikipedia.org/wiki/Pando_(tree))", []string{"https://en.wikipedia.org/wiki/Pando_(tree) → https://en.wikipedia.org/wiki/Pando_(tree)"}},
		{"serving on http://localhost:3000/", []string{"http://localhost:3000/ → http://localhost:3000/"}},
		{"[app.go](internal/ui/app.go#L12)", []string{"app.go → app.go 0:0", "internal/ui/app.go#L12 → internal/ui/app.go 12:0"}},
		{`C:\Users\me\x.go:12:3: oops`, []string{`C:\Users\me\x.go:12:3 → C:\Users\me\x.go 12:3`}},
		{"  --> src/main.rs:2:5", []string{"src/main.rs:2:5 → src/main.rs 2:5"}},
		{"    at Object.<anonymous> (/home/u/x.js:10:15)", []string{"/home/u/x.js:10:15 → /home/u/x.js 10:15"}},
		{"Makefile:12: *** missing separator.  Stop.", []string{"Makefile:12 → Makefile 12:0"}},
		{"edited README.md: two lines", []string{"README.md → README.md 0:0"}},
		{"日本 src/a.go:1 ok", []string{"src/a.go:1 → src/a.go 1:0"}},
		{"src/u\u0308ber.go:3 decomposed", []string{"src/u\u0308ber.go:3 → src/u\u0308ber.go 3:0"}},
		{"~/notes/todo.md and ../up.txt", []string{"~/notes/todo.md → ~/notes/todo.md 0:0", "../up.txt → ../up.txt 0:0"}},
		{"open file:///tmp/x.txt now", []string{"file:///tmp/x.txt → file:///tmp/x.txt"}},
		{"    at file:///home/u/a.mjs:12:5", []string{"file:///home/u/a.mjs:12:5 → file:///home/u/a.mjs 12:5"}},
		{"listening on port:8080, 127.0.0.1:80, line:12 done", []string{"port:8080 → port 8080:0", "line:12 → line 12:0"}}, // no such files: linkAt drops them
		{"--- ... +++ 1.5 2/3", nil},
	} {
		var got []string
		for _, l := range textLinks(c.line) {
			got = append(got, linkText(c.line, l))
		}

		if !slices.Equal(got, c.want) {
			t.Errorf("%q:\n got %q\nwant %q", c.line, got, c.want)
		}
	}
}

// TestOSC8Links takes a hyperlink's run of cells as one link, ahead of the
// text links it covers.
func TestOSC8Links(t *testing.T) {
	line := "go \x1b[1m" + ansi.SetHyperlink("file:///repo/internal/ui/app.go") + "app.go:12" + ansi.ResetHyperlink() + "\x1b[m and " +
		ansi.SetHyperlink("https://pando.dev", "id=1") + "日本" + ansi.ResetHyperlink() + " src/a.go:3"

	var got []string
	for _, l := range termLinks(line) {
		got = append(got, linkText(ansi.Strip(line), l))
	}

	want := []string{"app.go:12 → file:///repo/internal/ui/app.go", "日本 → https://pando.dev", "src/a.go:3 → src/a.go 3:0"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}

func FuzzTermLinks(f *testing.F) {
	for _, s := range []string{
		"internal/ui/app.go:12:5: x", "src/a.ts(1, 2)", `"x.py", line 3, column 4`, "see https://a.b/c).", "日本 a/b.go:1",
		"\x1b]8;;https://x\x1b\\link\x1b]8;;\x1b\\ a.go:1", "\x1b[31mred/x.go\x1b[m:2", "C:\\a\\b.go:1:1", "a.go#L3C4",
	} {
		f.Add(s)
	}
	// Links lie inside the line, in order, apart; a path's link covers its
	// path and then its position, a URL's its URL.
	f.Fuzz(func(t *testing.T, s string) {
		plain := ansi.Strip(s)
		// The emulator renders text it decoded: only that has to line up, and
		// only where widths add up: two runes one grapheme (a mark, a joiner,
		// U+06DD) can straddle a link's edge, which counts cells by the width
		// of the text before it (textLinks).
		joined := func(s string) bool {
			rs := []rune(s)
			for i := 1; i < len(rs); i++ {
				if ansi.StringWidth(string(rs[i-1:i+1])) != ansi.StringWidth(string(rs[i-1]))+ansi.StringWidth(string(rs[i])) {
					return true
				}
			}

			return false
		}

		if !utf8.ValidString(s) || joined(plain) {
			termLinks(s)
			return
		}

		for _, ls := range [][]termLink{textLinks(plain), termLinks(s)} {
			at := 0

			for _, l := range ls {
				if l.from < at || l.to <= l.from || l.to > ansi.StringWidth(plain) || l.line < 0 || l.col < 0 {
					t.Fatalf("%q: link %+v out of place (after %d, width %d)", s, l, at, ansi.StringWidth(plain))
				}

				at = l.to
			}
		}

		visible := func(s string) string { // what takes cells: a cut carries the zero-width runes after its end along
			return strings.Map(func(r rune) rune { return ifElse(ansi.StringWidth(string(r)) == 0, -1, r) }, s)
		}

		// A link covers its path or URL, from its own cell, and its position
		// after it; a grapheme across its edge comes along whole.
		for _, l := range textLinks(plain) {
			text, target := visible(ansi.Cut(plain, l.from, l.to)), visible(l.url+l.path)

			i := strings.Index(text, target)
			if i < 0 || ansi.StringWidth(text[:i]) > 1 || (l.line > 0) != (i+len(target) < len(text)) {
				t.Fatalf("%q: %q at line %d covers %q", plain, l.url+l.path, l.line, text)
			}
		}
	})
}

// TestTerminalLinks underlines the link under the pointer with VS Code's tip,
// and a ctrl+click opens it: a file of the session's worktree at its line
// and column, a path printed from elsewhere through the one file it names.
func TestTerminalLinks(t *testing.T) {
	m := testModel(t)
	drainInputs(m)
	m.Update(focusSessionMsg("s1"))

	h := m.mainH()
	m.term.id = "s1"
	m.term.scr = proto.Screen{Lines: make([]string, h), Cols: m.inner().w}
	m.term.scr.Lines[1] = "\x1b[31mok\x1b[m see src/deep/x.go:1:3 now"
	m.term.scr.Lines[2] = "--- FAIL: x_test.go:1: boom"
	m.term.scr.Lines[3] = "port:8080 and/or nowhere/gone.go done"

	x, y := at(t, m, "src/deep/x.go")
	m.Update(tea.MouseMotionMsg{X: x + 3, Y: y})
	elapse(m, time.Second)
	m.Update(tipWakeMsg{})

	out := m.View().Content
	if !strings.Contains(out, "\x1b[0;4msrc/deep/x.go:1:3") || !strings.Contains(ansi.Strip(out), "│ Open │ Copy │") {
		t.Fatalf("the link under the pointer is underlined, with its buttons:\n%q", out)
	}

	m.Update(tea.MouseMotionMsg{X: x - 3, Y: y})

	if strings.Contains(m.View().Content, "\x1b[0;4m") {
		t.Fatal("off the link it is drawn as before")
	}

	for _, c := range []struct {
		text   string
		search bool
	}{{"port:8080", false}, {"and/or", false}, {"nowhere/gone.go", true}} {
		gx, gy := at(t, m, c.text)
		if h := m.term.linkAt(m, "s1", gx-m.mainX(), gy-(y-1)); (h != nil) != c.search || h != nil && !h.search {
			t.Fatalf("%q: link %+v; want a search %v (a file's path, not a word)", c.text, h, c.search)
		}
	}

	m.Update(tea.MouseClickMsg{X: x + 3, Y: y, Button: tea.MouseLeft, Mod: tea.ModCtrl})

	if opened(m).kind != pvFile || opened(m).path != filepath.Join(m.ws, "src", "deep", "x.go") || opened(m).cur != (pos{0, 2}) {
		t.Fatalf("ctrl+click opened %s %q at %+v", opened(m).kind, opened(m).path, opened(m).cur)
	}

	m.Update(focusSessionMsg("s1"))

	x, y = at(t, m, "x_test.go")
	_, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: tea.ModCtrl})

	if cmd == nil {
		t.Fatal("a path printed from a subdirectory is looked for")
	}

	mustWrite(t, filepath.Join(m.ws, "src", "deep", "x_test.go"), "package x\n")
	m.Update(cmd())

	if opened(m).path != filepath.Join(m.ws, "src", "deep", "x_test.go") {
		t.Fatalf("the one file it names opens: %q", opened(m).path)
	}

	// A path with a directory but no line, printed from elsewhere (rg -l, a
	// git status from a subdirectory), is looked for too.
	m.Update(focusSessionMsg("s1"))
	m.term.scr.Lines[6] = "modified: ../../deep/x_test.go"

	x, y = at(t, m, "../../deep/x_test.go")
	if _, cmd = m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft, Mod: tea.ModCtrl}); cmd == nil {
		t.Fatal("a path with a directory is looked for")
	}

	m.pv = preview{}
	m.Update(cmd())

	if opened(m).path != filepath.Join(m.ws, "src", "deep", "x_test.go") {
		t.Fatalf("the one file it names opens: %q", opened(m).path)
	}

	// A path the terminal wrapped is one link, on every row it covers.
	m.Update(focusSessionMsg("s1"))

	long := "  at " + filepath.Join(m.ws, "src", "deep", "x.go") + ":1:2 in main"
	m.term.scr = proto.Screen{Lines: make([]string, h), Cols: 24}

	for i := 0; i*24 < len(long); i++ {
		m.term.scr.Lines[4+i] = long[i*24 : min((i+1)*24, len(long))]
	}

	x, y = at(t, m, m.term.scr.Lines[5])
	m.Update(tea.MouseMotionMsg{X: x + 2, Y: y})

	if out := m.View().Content; strings.Count(out, "\x1b[0;4m") < 3 || !strings.Contains(out, "\x1b[0;4m"+m.term.scr.Lines[5]) {
		t.Fatalf("the wrapped path is underlined on each of its rows:\n%q", out)
	}

	m.Update(tea.MouseClickMsg{X: x + 2, Y: y, Button: tea.MouseLeft, Mod: tea.ModCtrl})

	if opened(m).path != filepath.Join(m.ws, "src", "deep", "x.go") || opened(m).cur != (pos{0, 1}) {
		t.Fatalf("ctrl+click on the wrapped path opened %q at %+v", opened(m).path, opened(m).cur)
	}
}

// TestTerminalLinkCwd resolves a relative path in the shell's directory
// first, where it was printed, then in the worktree; and a ctrl+click in an
// app that takes the mouse is pando's, its release too.
func TestTerminalLinkCwd(t *testing.T) {
	m := testModel(t)
	m.Update(focusSessionMsg("s1"))

	mustWrite(t, filepath.Join(m.ws, "main.go"), "package main\n")
	mustWrite(t, filepath.Join(m.ws, "sub", "main.go"), "package sub\n\nfunc f() {}\n")

	h := m.mainH()
	m.term.id = "s1"
	m.term.scr = proto.Screen{Lines: make([]string, h), Cwd: filepath.Join(m.ws, "sub"), Mouse: true}
	m.term.scr.Lines[2] = "main.go:3:1: undefined: foo"

	var x, y int

	for i, l := range strings.Split(ansi.Strip(m.View().Content), "\n") {
		if j := strings.Index(l, "main.go:3"); j >= 0 {
			x, y = ansi.StringWidth(l[:j]), i
		}
	}

	m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft, Mod: tea.ModCtrl})
	m.Update(tea.MouseReleaseMsg{X: x + 1, Y: y, Button: tea.MouseLeft, Mod: tea.ModCtrl})

	if opened(m).path != filepath.Join(m.ws, "sub", "main.go") || opened(m).cur.line != 2 {
		t.Fatalf("the shell's directory first: opened %q at %+v", opened(m).path, opened(m).cur)
	}

	m.Update(focusSessionMsg("s1"))
	m.term.scr.Cwd = "" // where the system does not say: the worktree's

	if l := m.term.linkAt(m, "s1", x+1-m.mainX(), 2); l == nil || l.target != filepath.Join(m.ws, "main.go") {
		t.Fatalf("without the shell's directory, the worktree's file: %+v", l)
	}

	// A compiler's column counts a tab as one character.
	m.Update(focusSessionMsg("s1"))
	mustWrite(t, filepath.Join(m.ws, "sub", "t.go"), "package sub\n\nfunc f() {\n\t\t_ = 1\n}\n")
	m.term.scr.Cwd, m.term.scr.Lines[2] = filepath.Join(m.ws, "sub"), "t.go:4:3: declared and not used"
	m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft, Mod: tea.ModCtrl})
	m.Update(tea.MouseReleaseMsg{X: x + 1, Y: y, Button: tea.MouseLeft, Mod: tea.ModCtrl})

	if opened(m).path != filepath.Join(m.ws, "sub", "t.go") || opened(m).cur != (pos{3, 2 * tabW}) {
		t.Fatalf("t.go:4:3 opened %q at %+v, want the cell after two tabs", opened(m).path, opened(m).cur)
	}

	// A search leaves the session where it is, under the release.
	m.Update(focusSessionMsg("s1"))
	m.term.scr.Lines[2] = "other/main.go:3:1: undefined: foo"
	m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft, Mod: tea.ModCtrl})
	m.Update(tea.MouseReleaseMsg{X: x + 1, Y: y, Button: tea.MouseLeft, Mod: tea.ModCtrl})

	if !m.showsSession() {
		t.Fatal("the search keeps the session on screen")
	}

	select {
	case in := <-m.inputs:
		t.Fatalf("the app got the ctrl+click's %+v", in.Mouse)
	default:
	}

	// A release that went elsewhere (to the editor a link opened) does not
	// cost the app the next click's.
	m.term.followed = true
	m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseLeft})
	m.Update(tea.MouseReleaseMsg{X: x + 1, Y: y, Button: tea.MouseLeft})

	if in := sent(t, m); in.Mouse == nil || in.Mouse.Kind != "click" {
		t.Fatalf("the plain click is the app's: %+v", in.Mouse)
	}

	if in := sent(t, m); in.Mouse == nil || in.Mouse.Kind != "release" {
		t.Fatalf("and so is its release: %+v", in.Mouse)
	}
}

// TestLinkOtherWidth: a link under the pointer that its program draws again
// in another width is underlined by the rows it takes now.
func TestLinkOtherWidth(t *testing.T) {
	m := testModelSized(t, 160, 40)
	m.Update(focusSessionMsg("s1"))

	url := []rune("https://example.com/" + strings.Repeat("a", 150))
	in := m.inner()

	for i, cols := range []int{80, 60} {
		var rows []string
		for row := range slices.Chunk(url, cols) {
			rows = append(rows, string(row))
		}

		m.term.id = "s1"
		m.term.scr = proto.Screen{Lines: append(rows, "end"), Cols: cols, AltScreen: true}
		m.Update(tea.MouseMotionMsg{X: in.x + 3 + i, Y: in.y})

		if h := m.term.link; h == nil || h.cols != cols || h.rows != len(rows) {
			t.Fatalf("%d columns, %d rows: %+v", cols, len(rows), h)
		}
	}
}

// TestLinkMenu: a right click on a link, a hyperlink hidden behind its text
// most of all, offers to follow it or to copy where it leads; the app that
// takes the mouse gets neither the click nor its release.
func TestLinkMenu(t *testing.T) {
	board := fakeClipboard(t)
	m := testModel(t)
	m.Update(focusSessionMsg("s1"))
	drainInputs(m)

	m.term.id = "s1"
	m.term.scr = proto.Screen{Lines: make([]string, m.mainH()), Mouse: true}
	m.term.scr.Lines[2] = "see " + ansi.SetHyperlink("https://example.com/hidden") + "the docs" + ansi.ResetHyperlink()

	var x, y int

	for i, l := range strings.Split(ansi.Strip(m.View().Content), "\n") {
		if j := strings.Index(l, "the docs"); j >= 0 {
			x, y = ansi.StringWidth(l[:j]), i
		}
	}

	m.Update(tea.MouseClickMsg{X: x + 1, Y: y, Button: tea.MouseRight})
	m.Update(tea.MouseReleaseMsg{X: x + 1, Y: y, Button: tea.MouseRight})

	if m.modal == nil {
		t.Fatal("a right click on the link opens its menu")
	}

	if got := labels(m); !slices.Equal(got, []string{"Follow link", "Open in default browser", "Copy link"}) {
		t.Fatalf("the link's menu: %q", got)
	}

	select {
	case in := <-m.inputs:
		t.Fatalf("the app got the right click's %+v", in.Mouse)
	default:
	}

	runAll(m.modal.choose(m, 2))

	if got := mustRead(t, board); got != "https://example.com/hidden" {
		t.Fatalf("clipboard %q", got)
	}
}

// splitLoc cuts what a compiler prints after a path; a name with nothing
// to cut stays whole.
// TestTerminalLinkOnHost: a host's session links no file, as the same path
// here is this machine's file and not the one its agent changed there.
func TestTerminalLinkOnHost(t *testing.T) {
	m := testModel(t)
	file := filepath.Join(m.ws, "main.go")
	mustWrite(t, file, "package main\n")

	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r1", Workspace: "box:" + m.ws, Agent: "shell"}, Status: "running"})
	m.term.scr = proto.Screen{Lines: []string{file + ":1:1: edited on box", "see https://example.com/x"}, Cols: 80}

	if l := m.term.linkAt(m, "box:r1", 3, 0); l != nil {
		t.Fatalf("a file link in box's session: %+v", l)
	}

	if l := m.term.linkAt(m, "box:r1", 6, 1); l == nil || l.url == "" {
		t.Fatalf("a web link in box's session: %+v", l)
	}

	if l := m.term.linkAt(m, "s1", 3, 0); l == nil || l.target != file {
		t.Fatalf("the same line here: %+v", l)
	}
}

func TestSplitLoc(t *testing.T) {
	for in, want := range map[string]struct {
		path      string
		line, col int
	}{
		"a.go":               {"a.go", 0, 0},
		"a.go:12":            {"a.go", 12, 0},
		"a.go:12:5":          {"a.go", 12, 5},
		"/x/y z.go:3:1":      {"/x/y z.go", 3, 1},
		`C:\x\a.go:7`:        {`C:\x\a.go`, 7, 0},
		"a.go:":              {"a.go:", 0, 0},
		":12":                {":12", 0, 0},
		"a.go:x":             {"a.go:x", 0, 0},
		"a.go:9999999999":    {"a.go:9999999999", 0, 0}, // no line number that long
		"a:b.go:2":           {"a:b.go", 2, 0},
		"notes.txt:1:2:3":    {"notes.txt:1", 2, 3},
		"https://x.dev:8080": {"https://x.dev", 8080, 0},
	} {
		if path, line, col := splitLoc(in); path != want.path || line != want.line || col != want.col {
			t.Errorf("splitLoc(%q) = %q %d %d, want %+v", in, path, line, col, want)
		}
	}
}

// FuzzSplitLoc checks the path is what the argument starts with, and the
// rest is exactly :LINE or :LINE:COL.
func FuzzSplitLoc(f *testing.F) {
	for _, s := range []string{"a.go:12:5", "a.go", ":1", "x:0:0", "a.go:012"} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		path, line, col := splitLoc(s)
		if !strings.HasPrefix(s, path) || line < 0 || col < 0 {
			t.Fatalf("%q: %q %d %d", s, path, line, col)
		}

		rest := s[len(path):]
		if rest == "" {
			if line != 0 || col != 0 {
				t.Fatalf("%q: a line with nothing cut", s)
			}

			return
		}

		l, c, two := strings.Cut(rest[1:], ":")
		if n, err := strconv.Atoi(l); rest[0] != ':' || err != nil || n != line || path == "" {
			t.Fatalf("%q: cut %q, line %d", s, rest, line)
		}

		if n, err := strconv.Atoi(c); two && (err != nil || n != col) || !two && col != 0 {
			t.Fatalf("%q: cut %q, col %d", s, rest, col)
		}
	})
}

// pando FILE:LINE:COL and pando open open the file there; a file whose name
// ends that way opens whole.
func TestOpenSpec(t *testing.T) {
	m := testModelSized(t, 120, 30)
	path := filepath.Join(m.ws, "a.go")
	mustWrite(t, path, "package a\n\nfunc\tA() {}\n")

	if FileOf(path+":3:6") != path || FileOf(m.ws) != "" || FileOf(path+"x:1") != "" {
		t.Fatal("FileOf names the wrong file")
	}

	open := func(spec string) {
		t.Helper()

		for _, msg := range runAll(m.openSpec(spec)) {
			if pm, ok := msg.(previewMsg); ok {
				m.Update(pm)
			}
		}
	}

	open(path + ":3:6") // after the tab: a compiler counts it as one column

	if m.pv.path != path || m.pv.rawPos(m.pv.cur) != (pos{2, 5}) {
		t.Fatalf("opened %s at %+v", m.pv.path, m.pv.rawPos(m.pv.cur))
	}

	odd := filepath.Join(m.ws, "notes:2")
	mustWrite(t, odd, "x\n")
	open(odd)

	if m.pv.path != odd {
		t.Fatalf("opened %s, want the file named so", m.pv.path)
	}
}

// Opening a file its tab already holds with unsaved edits, at a line (a
// search hit, F12, a link, pando open FILE:LINE), keeps the edits.
func TestReopenKeepsUnsaved(t *testing.T) {
	m, path := editorModel(t, "a.go", "package a\n\nfunc A() {}\n")
	m.pv.gotoLine(m, 2, 0)
	press(m, "x")

	for _, msg := range runAll(m.openSpec(path + ":1")) {
		if pm, ok := msg.(previewMsg); ok {
			m.Update(pm)
		}
	}

	if !m.pv.dirty() || m.pv.buf.text() != "package a\n\nxfunc A() {}" || m.pv.cur.line != 0 {
		t.Fatalf("dirty %v, line %d, text %q", m.pv.dirty(), m.pv.cur.line, m.pv.buf.text())
	}
}

// TestLinkInBrowserSession: a ctrl+clicked URL opens in a new session of
// terminal-browser when it is installed, as no browser preset says
// otherwise, and the terminal draws its images; else in the system's
// browser.
func TestLinkInBrowserSession(t *testing.T) {
	ln := listen(t)

	asked := make(chan proto.Request, 1)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			var req proto.Request

			_ = json.NewDecoder(conn).Decode(&req)
			asked <- req

			_ = json.NewEncoder(conn).Encode(proto.Response{Error: "seen"})
			_ = conn.Close()
		}
	}()

	bin, opened := t.TempDir(), filepath.Join(t.TempDir(), "opened")
	mustWrite(t, filepath.Join(bin, "xdg-open"), "#!/bin/sh\nprintf %s \"$1\" > "+opened+"\n")
	t.Setenv("PATH", bin) // no terminal-browser of this machine's

	if err := os.Chmod(filepath.Join(bin, "xdg-open"), 0o755); err != nil {
		t.Fatal(err)
	}

	m := testModel(t)
	m.kitty.on = true
	link := linkHover{termLink: termLink{url: "https://example.com/a"}}

	runAll(m.followLink(link))

	var got []byte

	for start := time.Now(); len(got) == 0 && time.Since(start) < time.Second; time.Sleep(10 * time.Millisecond) {
		got, _ = os.ReadFile(opened)
	}

	if string(got) != link.url || len(asked) > 0 {
		t.Fatalf("without terminal-browser the system's browser opens %q, sessions asked %d", got, len(asked))
	}

	mustWrite(t, filepath.Join(bin, "terminal-browser"), "")

	if err := os.Chmod(filepath.Join(bin, "terminal-browser"), 0o755); err != nil {
		t.Fatal(err)
	}

	m.kitty.on = false
	_ = os.Remove(opened)

	runAll(m.followLink(link)) // a terminal without images: terminal-browser would only say so

	got = nil
	for start := time.Now(); len(got) == 0 && time.Since(start) < time.Second; time.Sleep(10 * time.Millisecond) {
		got, _ = os.ReadFile(opened)
	}

	if string(got) != link.url || len(asked) > 0 {
		t.Fatalf("a terminal that draws no images opens %q in the system's browser, sessions asked %d", got, len(asked))
	}

	m.kitty.on = true
	_ = os.Remove(opened)

	m.linkMenu(link, 0, 0)
	runAll(m.modal.choose(m, 1)) // Open in default browser, terminal-browser or not

	got = nil
	for start := time.Now(); len(got) == 0 && time.Since(start) < time.Second; time.Sleep(10 * time.Millisecond) {
		got, _ = os.ReadFile(opened)
	}

	if string(got) != link.url || len(asked) > 0 {
		t.Fatalf("Open in default browser opens %q in the system's browser, sessions asked %d", got, len(asked))
	}

	m.modal = nil

	runAll(m.followLink(link))

	var req proto.Request

	select {
	case req = <-asked:
	case <-time.After(time.Second):
		t.Fatal("the link asked the daemon for no session")
	}

	var params struct {
		Workspace, Agent string
		Cmd              []string
	}

	_ = json.Unmarshal(req.Params, &params)

	if want := []string{"terminal-browser", "open", link.url}; req.Method != "session.new" || params.Agent != "browser" || params.Workspace != m.ws || !slices.Equal(params.Cmd, want) {
		t.Fatalf("the link asks %s %+v, want a browser session running %q in %s", req.Method, params, want, m.ws)
	}
}

// opened is the editor of the group a link opened its file in, the one right
// of the session where there is room.
func opened(m *Model) *preview {
	ps := m.grid.leaves()
	if last := ps[len(ps)-1]; last != m.cur {
		return &last.g.pv
	}

	return &m.pv
}
