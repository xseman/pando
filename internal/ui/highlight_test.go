package ui

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/formatters"
)

// wholeTokens are the tokens of a whole text the simple way: all of them in
// one slice, a run of one type merged, then retyped as refiner says.
func wholeTokens(tb testing.TB, lexer chroma.Lexer, text string) []chroma.Token {
	tb.Helper()

	it, err := lexer.Tokenise(text)
	if err != nil {
		tb.Fatal(err)
	}

	var toks []chroma.Token

	for t := range it {
		switch n := len(toks); {
		case t.Value == "":
		case n > 0 && toks[n-1].Type == t.Type:
			toks[n-1].Value += t.Value
		default:
			toks = append(toks, t)
		}
	}

	raw := slices.Clone(toks)
	js := jsFamily[lexer.Config().Name]

	for i, t := range raw {
		next := chroma.Text
		if j := slices.IndexFunc(raw[i+1:], func(t chroma.Token) bool { return strings.TrimSpace(t.Value) != "" }); j >= 0 {
			next = raw[i+1+j].Type
		}

		switch {
		case t.Type.InCategory(chroma.Keyword) && t.Type != chroma.KeywordType && t.Type != chroma.KeywordConstant && t.Type != chroma.KeywordNamespace:
			switch {
			case controlWords[t.Value]:
				toks[i].Type = chroma.KeywordPseudo
			case t.Type == chroma.KeywordPseudo:
				toks[i].Type = chroma.Keyword
			}

		case !js || t.Type != chroma.NameOther:
		case t.Value == "from" && next.InCategory(chroma.LiteralString):
			toks[i].Type = chroma.KeywordPseudo
		case i+1 < len(raw) && strings.HasPrefix(raw[i+1].Value, "("):
			toks[i].Type = chroma.NameFunction
		case len(t.Value) > 1 && strings.ToUpper(t.Value) == t.Value && strings.ToLower(t.Value) != t.Value:
			toks[i].Type = chroma.NameConstant
		case startsUpper(t.Value):
			toks[i].Type = chroma.NameClass
		}
	}

	return toks
}

// wholeStyled is the text of file path as chroma's own formatter colors
// wholeTokens.
func wholeStyled(tb testing.TB, path string, lines []string, dark bool) []string {
	tb.Helper()

	lexer := matchLexer(path)
	if lexer == nil {
		return lines
	}

	var b strings.Builder

	toks := wholeTokens(tb, lexer, strings.Join(tokenizable(lines), "\n"))
	if err := formatters.TTY16m.Format(&b, ifElse(dark, simpleDarkCode, simpleLightCode), chroma.Literator(toks...)); err != nil {
		tb.Fatal(err)
	}

	out := strings.Split(b.String(), "\n")
	if len(out) < len(lines) {
		return lines
	}

	out = out[:len(lines)]
	for i, l := range lines {
		if len(l) > maxTokenize {
			out[i] = l
		}
	}

	return out
}

// checkHighlight holds h to a highlight of its whole text.
func checkHighlight(t *testing.T, h *highlighter, path, what string) {
	t.Helper()

	want := wholeStyled(t, path, h.lines, h.dark)
	for i := range want {
		if h.styled[i] != want[i] {
			t.Fatalf("%s, %s: line %d of %d is\n%q, want\n%q", path, what, i, len(want), h.styled[i], want[i])
		}
	}
}

// randomEdit replaces a few lines of h, near place, by some of the text and
// of editPieces.
func randomEdit(h *highlighter, rnd *rand.Rand, place int) string {
	n := len(h.lines)
	from := min(max(place+rnd.Intn(5)-2, 0), n-1)
	to := min(from+1, n)

	var lines []string

	switch rnd.Intn(6) {
	case 0: // lines gone
		to = min(from+rnd.Intn(4), n)
		if to-from == n {
			to--
		}

	case 1: // lines put in, with none replaced
		to = from

		for range 1 + rnd.Intn(4) {
			lines = append(lines, h.lines[rnd.Intn(n)])
		}

	default: // typing in a line
		l := []rune(h.lines[from])
		at := rnd.Intn(len(l) + 1)
		end := min(at+rnd.Intn(3), len(l))
		piece := editPieces[rnd.Intn(len(editPieces))]
		lines = strings.Split(string(l[:at])+piece+string(l[end:]), ifElse(rnd.Intn(8) == 0, " ", "\n"))
	}

	h.edit(from, to, lines)

	return fmt.Sprintf("[%d, %d) replaced by %q", from, to, lines)
}

// TestHighlightEdit edits each language's sample at random, several times in
// one place and then in another: after every edit the lines are those of the
// whole text highlighted from nothing.
func TestHighlightEdit(t *testing.T) {
	for _, lang := range syntaxLangs {
		t.Run(lang, func(t *testing.T) {
			path := "sample." + lang
			text := strings.TrimSuffix(sampleText(t, lang, 90), "\n")
			rnd := rand.New(rand.NewSource(1)) //nolint:gosec // the same edits each time

			for range ifElse(testing.Short(), 2, 8) {
				h := highlightFile(path, strings.Split(text, "\n"), text, true)
				checkHighlight(t, h, path, "whole")

				for range 10 {
					place := rnd.Intn(len(h.lines))

					for range 4 {
						checkHighlight(t, h, path, randomEdit(h, rnd, place))
					}
				}

				h.set(strings.Split(text, "\n"))
				checkHighlight(t, h, path, "set back")
			}
		})
	}
}

// TestHighlightTimeout leaves a text plain when chroma gives up on a regular
// expression, which it says by a panic, until the text comes whole again.
func TestHighlightTimeout(t *testing.T) {
	was := chroma.MatchTimeout
	chroma.MatchTimeout = time.Millisecond

	t.Cleanup(func() { chroma.MatchTimeout = was })

	lexer := chroma.MustNewLexer(&chroma.Config{Name: "slow"}, func() chroma.Rules {
		return chroma.Rules{"root": {{Pattern: `(a|b|ab)*c`, Type: chroma.Keyword}, {Pattern: `.|\n`, Type: chroma.Keyword}}}
	})
	lines := []string{"x", strings.Repeat("ab", 200)}

	if lex(lexer, strings.Join(lines, "\n"), func(chroma.Token) bool { return true }) {
		t.Fatal("it did not time out")
	}

	h := &highlighter{path: "a.go", lexer: lexer, dark: true}
	h.all(lines)
	h.edit(1, 2, []string{lines[1] + "ab"})

	if want := []string{"x", strings.Repeat("ab", 201)}; !slices.Equal(h.styled, want) {
		t.Fatalf("%q, want %q", h.styled, want)
	}

	h.set([]string{"func"}) // an undo or a save tries again

	if h.styled[0] == "func" {
		t.Fatal("it stays plain")
	}
}

// TestHighlightTemplate holds a language that cannot go on from the middle to a
// whole highlight where its lines come whole (undo, save) or many at once.
func TestHighlightTemplate(t *testing.T) {
	path, text := "a.svelte", "<script>\n/* one\ntwo\n*/\nlet a = 'b'\n"+strings.Repeat("let c = 1\n", 200)+"</script>\n"
	lines := strings.Split(text, "\n")

	h := highlightFile(path, slices.Clone(lines), text, true)
	h.edit(2, 3, []string{"2"})
	h.set(lines)
	checkHighlight(t, h, path, "set back")

	h.set(append([]string{"<script>", "/* 1", "2"}, lines[3:]...))
	checkHighlight(t, h, path, "set")

	h.edit(5, 150, append([]string{"/*"}, lines[10:140]...))
	checkHighlight(t, h, path, "many lines")
}

// FuzzHighlightEdit is TestHighlightEdit for any text and language.
func FuzzHighlightEdit(f *testing.F) {
	for i, lang := range syntaxLangs {
		f.Add(sampleText(f, lang, 30), i, int64(i))
	}

	f.Add("---\ntitle: x\n---\nbody\n---\nmore", 9, int64(1))

	f.Fuzz(func(t *testing.T, text string, lang int, seed int64) {
		if len(text) > 4000 {
			return
		}

		text = strings.ToValidUTF8(strings.ReplaceAll(text, "\r", ""), "?")
		path := "sample." + syntaxLangs[int(uint(lang)%uint(len(syntaxLangs)))] //nolint:gosec // in bounds
		rnd := rand.New(rand.NewSource(seed))                                   //nolint:gosec // the same edits each time

		h := highlightFile(filepath.Base(path), strings.Split(text, "\n"), text, true)
		checkHighlight(t, h, path, "whole")

		for range 6 {
			checkHighlight(t, h, path, randomEdit(h, rnd, rnd.Intn(len(h.lines))))
		}
	})
}
