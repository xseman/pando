package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
)

// wholeTokens are the tokens of a whole text the simple way: all of them in
// one slice, a run of one type merged, then retyped as refiner says.
func wholeTokens(tb testing.TB, lexer chroma.Lexer, text string) []chroma.Token {
	tb.Helper()

	it, err := lexer.Tokenise(nil, text)
	if err != nil {
		tb.Fatal(err)
	}

	var toks []chroma.Token

	for t := it(); t != chroma.EOF; t = it() {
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
