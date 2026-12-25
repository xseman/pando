package ui

import (
	"math/rand"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const sampleMD = "# Title\n\nSome *em* and **bold** text with `code` and a [link](http://x).\n\n" +
	"- one\n- two\n  - nested\n\n1. first\n2. second\n\n> quote\n\n```go\nfunc main() {}\n```\n\n" +
	"| a | bb |\n|---|---:|\n| 1 | 22 |\n\n---\n"

func TestMarkdownRender(t *testing.T) {
	styled, plainLines := renderMarkdown(sampleMD, 40, true)

	want := []string{
		" Title ", "", "Some em and bold text with  code ", "and a link.", "",
		"• one", "• two", "  ◦ nested", "", "1. first", "2. second", "", "▎ quote", "", " func main() {}", "",
		"a │ bb", "──┼───", "1 │ 22", "", strings.Repeat("─", 36),
	}
	for i, l := range want { // glow's margin, two cells either side
		want[i] = "  " + l
	}

	if !slices.Equal(plainLines, want) {
		t.Fatalf("rendered:\n%s\nwant:\n%s", strings.Join(plainLines, "\n"), strings.Join(want, "\n"))
	}

	if len(styled) != len(plainLines) {
		t.Fatalf("%d styled lines for %d plain ones", len(styled), len(plainLines))
	}

	for i, l := range styled {
		if ansi.StringWidth(l) > 40 || !strings.HasPrefix(ansi.Strip(l), plainLines[i]) {
			t.Errorf("line %d: %q vs %q", i, ansi.Strip(l), plainLines[i])
		}
	}
	// The title and inline code are chips: their pads take their background.
	if !strings.Contains(styled[0], bgParams(pal.accent)) || !strings.Contains(styled[2], bgParams(pal.mdCodeBg)) ||
		!strings.Contains(styled[2], fgParams(pal.mdCode)) {
		t.Errorf("chips: %q / %q", styled[0], styled[2])
	}

	if !strings.Contains(styled[2], "with \x1b[") { // the space after "with" is plain, the chip starts after it
		t.Errorf("the space before a chip is the chip's: %q", styled[2])
	}

	long := strings.Repeat("word ", 30) + strings.Repeat("x", 50) + " `a long code span` # not a heading"

	for _, w := range []int{12, 20, 40} {
		for _, l := range func() []string { s, _ := renderMarkdown("# "+long+"\n\n"+long, w, true); return s }() {
			if ansi.StringWidth(l) > w {
				t.Fatalf("wrapped line %q is wider than %d", ansi.Strip(l), w)
			}
		}
	}
	// A narrow panel has no room to spare for margins.
	if _, p := renderMarkdown("hello", 20, true); p[0] != "hello" {
		t.Errorf("margins at 20 cells: %q", p[0])
	}
}

// Headings below the title keep their #s, as glow shows them.
func TestMarkdownHeadings(t *testing.T) {
	_, p := renderMarkdown("## Two\n\n### Three *em*\n", 60, true)

	if want := []string{"  ## Two", "  ", "  ### Three em"}; !slices.Equal(p, want) {
		t.Fatalf("headings %q, want %q", p, want)
	}
}

// A cell too wide for its column wraps within it instead of being cut, the
// row growing to its tallest cell.
func TestMarkdownTableWraps(t *testing.T) {
	src := "| k | text |\n|---|---|\n| a | the quick brown fox jumps over the lazy dog |\n| b | short |\n"
	styled, p := renderMarkdown(src, 30, true)

	want := []string{
		"  k │ text", "  ─" + "─┼─" + strings.Repeat("─", 22), // the text column takes what the key leaves
		"  a │ the quick brown fox", "    │ jumps over the lazy", "    │ dog",
		"  b │ short",
	}

	for i := range p {
		p[i] = strings.TrimRight(p[i], " ")
	}

	if !slices.Equal(p, want) {
		t.Fatalf("table:\n%s\nwant:\n%s", strings.Join(p, "\n"), strings.Join(want, "\n"))
	}

	for _, l := range styled {
		if ansi.StringWidth(l) > 30 {
			t.Fatalf("row %q wider than 30", ansi.Strip(l))
		}
	}

	if strings.Contains(strings.Join(p, ""), "…") {
		t.Fatal("a cell is cut instead of wrapped")
	}
}

func TestMarkdownPreview(t *testing.T) {
	m := testModelSized(t, 130, 20)
	path := filepath.Join(m.ws, "README.md")
	m.pv = preview{kind: pvFile, path: path}
	m.preview, m.focus = true, onMain
	lines, plainLines, meta, numW := render(pvFile, path, sampleMD, true)
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: sampleMD, lines: lines, plain: plainLines, meta: meta, numW: numW})

	if out := checkWidths(t, m); !strings.Contains(out, "# Title") {
		t.Fatalf("Markdown opens as source:\n%s", out)
	}

	press(m, "ctrl+shift+v") // a source file types letters now; ⌃⇧v renders it

	out := strings.Split(checkWidths(t, m), "\n")
	if m.pv.gutter() != 0 || !strings.HasPrefix(ansi.Cut(out[m.mainY()], m.mainX(), m.w), "   Title ") || !strings.Contains(out[m.h-1], "p source") {
		t.Fatalf("rendered:\n%s", strings.Join(out, "\n"))
	}

	if c := m.View().Cursor; c != nil { // it would blink in the margin, on no text
		t.Fatalf("a rendering shows no cursor: %+v", c)
	}

	press(m, "ctrl+shift+v", "alt+v") // back to source, then side by side
	out = strings.Split(checkWidths(t, m), "\n")

	c, lw := m.mainX(), (m.pvW()-1)/2
	if l, r := ansi.Cut(out[m.mainY()], c, c+lw), ansi.Cut(out[m.mainY()], c+lw+1, m.w); !strings.Contains(l, "# Title") || !strings.HasPrefix(r, "    Title ") || m.View().Cursor != nil {
		t.Fatalf("side by side:\n%q\n%q", l, r)
	}
}

func TestFileRevisions(t *testing.T) {
	m := testModel(t)

	root := m.ws
	mustInit(t, root)

	f := filepath.Join(root, "notes.txt")
	for _, v := range []string{"one", "two"} {
		mustWrite(t, f, v+"\n")
		mustGit(t, root, "add", "notes.txt")
		mustGit(t, root, "commit", "-qm", "set "+v)
	}

	mustWrite(t, f, "three\n")
	m.pv, m.preview, m.focus = preview{kind: pvFile, path: f}, true, onMain
	check := func(context, body string) {
		t.Helper()

		out := checkWidths(t, m)
		if _, ctx := m.pv.label(m.ws); m.pv.kind != pvRev || !strings.Contains(ctx, context) || !strings.Contains(out, body) {
			t.Fatalf("kind=%s label=%q, want %q and %q in\n%s", m.pv.kind, ctx, context, body, out)
		}
	}

	// older lists the revisions on the one shown and goes one back, as far as
	// there is one.
	older := func(shown int) {
		t.Helper()

		fire(m, m.pv.pickRev(m))

		if m.modal == nil || m.modal.l.sel != shown {
			t.Fatalf("the list opens on revision %d: %+v", shown, m.modal)
		}

		press(m, "down", "enter")
		fire(m, m.pv.load(m))
	}

	fire(m, m.pv.pickRev(m)) // of the file itself
	choose(t, m, "Uncommitted changes")
	fire(m, m.pv.load(m))
	check("uncommitted changes  1/3", "+ three")
	older(0)
	check("set two  2/3", "+ two")
	older(1)
	check("set one  3/3", "+ one")
	older(2) // there is nothing older
	check("set one  3/3", "+ one")
	m.pv.pickRev(m)
	choose(t, m, "Uncommitted changes")
	fire(m, m.pv.load(m))
	check("1/3", "three")

	m.pv = preview{kind: pvFile, path: f}

	fireCommand(t, m, "editor.showFileHistory") // with no revision open yet
	press(m, "end", "enter")
	fire(m, m.pv.load(m))
	check("set one  3/3", "+ one")

	m.pv = preview{kind: pvDiff, root: m.ws, path: filepath.Base(f), ready: true}

	pressFire(m, "H") // a diff takes the key, an editor types it
	press(m, "down", "enter")
	fire(m, m.pv.load(m))
	check("set two  2/3", "+ two")
}

// markdown_width caps the rendering, glow's -w: a wide panel wraps it there
// and leaves the rest blank, and a new width lays it out again at once.
func TestMarkdownWidth(t *testing.T) {
	m := testModelSized(t, 160, 20)
	path := filepath.Join(m.ws, "README.md")
	src := "# Title\n\n" + strings.Repeat("lorem ipsum dolor sit amet ", 20) + "\n"
	m.pv = preview{kind: pvFile, path: path}
	m.preview, m.focus = true, onMain
	lines, plainLines, meta, numW := render(pvFile, path, src, true)
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: src, lines: lines, plain: plainLines, meta: meta, numW: numW})
	m.st.Settings.MDWidth = 60
	press(m, "ctrl+shift+v")
	checkWidths(t, m)

	widest := func() int {
		n := 0
		for _, l := range m.pv.plain {
			n = max(n, len([]rune(strings.TrimRight(string(l), " "))))
		}

		return n
	}

	if w := widest(); w > 60-mdMargin || w < 50 {
		t.Fatalf("widest line %d cells, want it wrapped just inside 60", w)
	}

	st := m.st
	st.Settings.MDWidth = 0
	m.Update(stateMsg(st))
	checkWidths(t, m)

	if w := widest(); w <= 60 {
		t.Fatalf("markdown_width 0 fills the %d-cell panel, widest line %d", m.pvW(), w)
	}
	// Beside its source the rendering takes its whole half, uncapped, so the
	// two sides keep their lines level.
	st.Settings.MDWidth = 40
	m.Update(stateMsg(st))
	press(m, "alt+v")
	checkWidths(t, m)

	half := m.pvW() - 1 - (m.pvW()-1)/2 - 1
	if m.pv.mdW != half {
		t.Fatalf("side by side lays out %d cells, want the half's %d", m.pv.mdW, half)
	}
}

// Code in rendered Markdown, blocks and inline alike, sits on md_code_bg: on
// the light theme a grey a shade off the white, Simple Light's code blocks'.
func TestMarkdownCodeBackground(t *testing.T) {
	t.Cleanup(func() { applyLook("vscode", true, "ascii", nil) })
	applyLook("vscode-light", false, "ascii", nil)

	styled, _ := renderMarkdown("Run `go test` now.\n\n```go\nfunc main() {}\n```\n", 60, false)

	grey := bgParams(pal.mdCodeBg)
	if !strings.Contains(styled[0], grey) || !strings.Contains(styled[2], grey) {
		t.Fatalf("inline code %q, block %q: want the grey %s", styled[0], styled[2], grey)
	}

	if r, g, b, _ := pal.mdCodeBg.RGBA(); r>>8 > 0xf8 || r>>8 < 0xe0 || r != g || b < g {
		t.Fatalf("md_code_bg %s is not a soft grey", hexColor(pal.mdCodeBg))
	}
}

// A link is underlined in the header accent, struck text struck through and
// code on its chip, from the first word to the last: the spaces around are not.
func TestMarkdownLinkGaps(t *testing.T) {
	link := func(s string) string { return fg(pal.headerAccent).Underline(true).Render(s) }
	chip := plain.Background(pal.mdCodeBg).Foreground(pal.mdCode)

	for _, c := range []struct {
		src  string
		w    int
		want []string
	}{
		{"see [#0](/x) and", 20, []string{"see " + link("#0") + " and"}},
		{"see [a b](/x) and", 20, []string{"see " + link("a b") + " and"}},
		{"see [a\nb](/x) and", 20, []string{"see " + link("a b") + " and"}},
		{"[a](/x) [b](/y)", 20, []string{link("a") + " " + link("b")}},
		{"see ~~a b~~ and", 20, []string{"see " + plain.Strikethrough(true).Render("a b") + " and"}},
		{"see `$ ` and", 20, []string{"see " + chip.Render(" $ ") + " and"}},
		{"aaaa bbbb [cccc dddd](/x) e", 10, []string{"aaaa bbbb", link("cccc dddd"), "e"}}, // broken at the spaces around
	} {
		styled, _ := renderMarkdown(c.src, c.w, true)
		if !slices.Equal(styled, c.want) {
			t.Errorf("%q:\n got %q\nwant %q", c.src, styled, c.want)
		}
	}
}

// editPieces are what a text is made to hold by random edits: what opens and
// closes constructs over several lines, above all.
var editPieces = []string{
	"", "x", " ", "\"", "'", "`", "/*", "*/", "//", "#", "\"\"\"", "'''", "```", "```go", "---", "<!--", "-->", "{", "}", "(", ")", "[", "]", "<", ">",
	"from", "import", "return", "FOO", "Bar", "\\", "$", "${", "|", "=", ":", "- ", "* ", "> ", "<script>", "</script>", "<style>", "EOF", "<<EOF", "r#\"", "\"#", "é", "日", ".5e3",
}

// FuzzMarkdownBlocks holds the blocks a layout keeps to the layout they
// stand for: an edited document laid out with the blocks of the one before
// is the document laid out afresh.
func FuzzMarkdownBlocks(f *testing.F) {
	f.Add(sampleMD, uint(40), "x")
	f.Add(sampleMD, uint(0), "```\n")
	f.Add("[a][r]\n\ntext\n\n[r]: http://x\n", uint(len("[a][r]\n\ntext\n\n[")), "s")
	f.Add("- a\n\n- b\n\npara\n", uint(len("- a\n\n- b\n\n")), "  ")
	f.Add("1. a\n2. b\n\n| h | i |\n|---|---|\n| 1 | 2 |\n", uint(3), "\n\n")
	f.Add("text\n===\n\n> q\n\n    code\n", uint(5), "-")
	f.Add("a\n\n[^1]: http://x\n    b\n\nc\n", uint(len("a\n\n[^1]: http://x\n    b\n\nc")), "d") // what a reference leaves of its paragraph
	f.Add("a\n\n[b]: /x\n2. b\n\nc\n", uint(len("a\n\n[b]: /x\n2. b\n\nc")), "d")
	f.Add("a\n\n[b]: /x\n    b\n\nc\n", uint(len("a\n\n[b]: /x\n")), "\n")
	f.Add("> \t", uint(3), "`") // goldmark 1.8.2 panicked

	f.Fuzz(func(t *testing.T, src string, at uint, insert string) {
		at = min(at, uint(len(src)))
		edited := src[:at] + insert + src[at:]

		var c mdBlocks

		c.render(src, 60, true)
		checkMarkdown(t, &c, edited)
		checkMarkdown(t, &c, src)
	})
}

func checkMarkdown(t *testing.T, c *mdBlocks, src string) {
	t.Helper()

	was := c.src
	gotS, gotP := c.render(src, 60, true)

	wantS, wantP := renderMarkdown(src, 60, true)
	if !slices.Equal(gotP, wantP) || !slices.Equal(gotS, wantS) {
		t.Fatalf("%q after %q:\n got %q\nwant %q", src, was, gotP, wantP)
	}
}

// TestMarkdownEdit is FuzzMarkdownBlocks over many edits, one after another,
// of one document: each lays it out as from nothing.
func TestMarkdownEdit(t *testing.T) {
	for _, src := range []string{sampleMD, sampleText(t, "md", 60), "[a][r] and [b]\n\n[r]: http://x\n[b]: /y\n\n- [r]\n\n  [c]: /z\n\n[c]\n===\n"} {
		rnd := rand.New(rand.NewSource(1)) //nolint:gosec // the same edits each time

		for range ifElse(testing.Short(), 5, 40) {
			var c mdBlocks

			text := src
			c.render(text, 60, true)

			for range 25 {
				at := rnd.Intn(len(text) + 1)
				piece := slices.Concat(editPieces, []string{"\n", "\n\n", "    ", "[x]: /u\n", "| a |\n|---|\n", "==="})[rnd.Intn(len(editPieces)+6)]
				text = text[:at] + piece + text[min(at+rnd.Intn(4), len(text)):]
				checkMarkdown(t, &c, text)
			}
		}
	}
}

// TestMarkdownNothing: a file without a word renders to no line, one that lost
// its last while it was rendered too.
func TestMarkdownNothing(t *testing.T) {
	for _, text := range []string{"", "\n\n\n", "# T\n\ntext\n"} {
		m, path := editorModel(t, "a.md", text)
		m.View()
		press(m, "ctrl+shift+v")
		m.View()

		mustWrite(t, path, "")
		m.Update(m.pv.load(m)())
		checkWidths(t, m)
	}
}

// TestMarkdownMatches: the matches and the conflicts are those of the text on
// screen, the source or its rendering, also once it was loaded again.
func TestMarkdownMatches(t *testing.T) {
	m, path := editorModel(t, "a.md", "# T\n\n\n\n\nword one\n\n\nword two\n")
	m.pv.setMarkdown(m, 1)
	press(m, "ctrl+f")
	typeText(m, "word")
	press(m, "esc")

	hits := func(want ...pos) {
		t.Helper()

		var got []pos
		for _, h := range m.pv.hits {
			got = append(got, h.at)
		}

		if !slices.Equal(got, want) {
			t.Fatalf("matches at %v, want %v", got, want)
		}
	}
	hits(pos{2, 2}, pos{4, 2})

	mustWrite(t, path, "# T\n\n\n\n\n\n\nword one\n\n<<<<<<< a\none\n=======\ntwo\n>>>>>>> b\n")
	m.Update(m.pv.load(m)())
	hits(pos{2, 2})

	press(m, "f3", "ctrl+f")
	checkWidths(t, m)
	press(m, "esc")

	m.pv.setMarkdown(m, 0)
	hits(pos{7, 0})

	press(m, "x")
	hits(pos{7, 0})

	if len(m.pv.conf) != 1 {
		t.Fatalf("%d conflicts in the source, want 1", len(m.pv.conf))
	}
}

// TestMarkdownSideNumbers: blank lines that come or go at the end of the
// source, beside a longer rendering, take their numbers with them.
func TestMarkdownSideNumbers(t *testing.T) {
	short := "# T\n\n" + strings.Repeat("word ", 200) + "\n"

	for _, texts := range [][2]string{{short, short + "\n\n"}, {short + "\n\n", short}} {
		m, path := editorModel(t, "a.md", texts[0])
		m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
		m.pv.setMarkdown(m, 2)
		m.View()

		mustWrite(t, path, texts[1])
		m.Update(m.pv.load(m)())

		if d := freshDiff(m, m.View()); d != "" {
			t.Fatal(d)
		}
	}
}

// TestMarkdownLaidOutAnew: the first frame in another width, or with another
// tab width, is the rendering laid out for it.
func TestMarkdownLaidOutAnew(t *testing.T) {
	m, _ := editorModel(t, "a.md", "# T\n\n```\n\t"+strings.Repeat("code ", 24)+"\n```\n\n"+strings.Repeat("word word\n\n", 14))
	m.pv.setMarkdown(m, 1)
	m.View()

	for _, w := range []int{100, 170, 139, 96, 180, 90, 200} {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 34})

		if first := m.View().Content; first != m.View().Content {
			t.Fatalf("%d columns: the first frame is not the second", w)
		}
	}

	defer func(w int) { tabW = w }(tabW)

	var b mdBlocks

	b.render("\ta", 60, true)

	tabW += 2

	checkMarkdown(t, &b, "\ta")
}

// HTML shows as GitHub shows it: the tags go, a block tag starts a line,
// align="center" centres it and an image shows its alt text; a block of
// tags alone takes no room.
func TestMarkdownHTML(t *testing.T) {
	src := "<h1 align=\"center\">\n    pando\n</h1>\n\n<p align=\"center\">\n    <b>Bold</b><br>\n    <a href=\"#x\">Link</a> &amp; more\n</p>\n\n" +
		"<table>\n<tr>\n<td>\n\ntext <br> <img src=\"a.png\" alt=\"pic\"> <span>x</span>\n\n</td>\n</tr>\n</table>\n"
	styled, p := renderMarkdown(src, 24, true)

	want := []string{"         pando ", "", "          Bold", "      Link & more", "", "text", "[image: pic] x"}
	if !slices.Equal(p, want) {
		t.Fatalf("rendered:\n%s\nwant:\n%s", strings.Join(p, "\n"), strings.Join(want, "\n"))
	}

	if !strings.Contains(styled[0], bgParams(pal.accent)) || !strings.Contains(styled[2], "\x1b[1m") {
		t.Errorf("styles: %q / %q", styled[0], styled[2])
	}
}

// TestMarkdownSideHints: the source of the side by side view is typed into, so
// its hints are chords, not letters.
func TestMarkdownSideHints(t *testing.T) {
	m, _ := editorModel(t, "a.md", "# hi\n")
	m.Update(tea.WindowSizeMsg{Width: 150, Height: 40})
	press(m, "alt+v")

	if h := m.pv.hints(m); !m.pv.side(m) || !strings.HasPrefix(h, "^⇧v rendered  alt+v source only") {
		t.Fatalf("side %v, hints %q", m.pv.side(m), h)
	}
}
