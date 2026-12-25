package ui

import (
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

// TestHighlight colors each language's sample as chroma's own formatter does.
func TestHighlight(t *testing.T) {
	for _, lang := range syntaxLangs {
		path, text := "sample."+lang, sampleText(t, lang, 90)
		h := highlightFile(path, strings.Split(text, "\n"), text, true)
		checkHighlight(t, h, path, "whole")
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

// TestHighlightAgain holds lines that come whole (undo, save) or many at once to
// a whole highlight, after an edit colored one alone.
func TestHighlightAgain(t *testing.T) {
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
