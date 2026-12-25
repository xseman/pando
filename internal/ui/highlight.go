package ui

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// highlighter colors the lines of one text and keeps what it takes to color
// them again after an edit.
type highlighter struct {
	path   string
	lexer  chroma.Lexer // nil for a text in no language it knows
	guess  bool         // the lexer is told by the text, not the path
	dark   bool
	lines  []string // the text
	styled []string // the lines colored, a new slice after each edit
	short  bool     // the lexer lost lines, so none is colored
}

// maxAlone is how many lines an edit may color alone: a lexer set up for each
// costs as much as a thousand lines at once.
const maxAlone = 100

// highlightFile colors the text of file path, in the language of its name or
// else of its content.
func highlightFile(path string, lines []string, raw string, dark bool) *highlighter {
	h := &highlighter{path: path, lexer: matchLexer(filepath.Base(path)), dark: dark}

	// An untitled buffer stays plain until it is saved: a guess would change
	// its colors as it is typed.
	if h.lexer == nil && path != "" {
		h.guess, h.lexer = true, lexers.Analyse(raw)
	}

	h.all(lines)

	return h
}

// all colors lines from nothing.
func (h *highlighter) all(lines []string) {
	*h = highlighter{path: h.path, lexer: h.lexer, guess: h.guess, dark: h.dark, lines: lines, styled: slices.Clone(lines)}
	if h.lexer == nil {
		return
	}

	text := strings.Join(tokenizable(lines), "\n")
	out := newStyledLines(h.dark, 2*len(text))
	ref := newRefiner(h.lexer, out.add)

	it, err := h.lexer.Tokenise(nil, text)
	if err != nil {
		return
	}

	for t := it(); t != chroma.EOF; t = it() {
		ref.add(t.Type, t.Value)
	}

	ref.end()
	h.put(out)
}

// set takes a whole text again: edits may have left lines wrong.
func (h *highlighter) set(lines []string) {
	*h = *highlightFile(h.path, lines, strings.Join(lines, "\n")+"\n", lookDark)
}

// edit puts lines in place of [from, to) and colors each as if it were the
// whole text.
// ponytail: an edit inside a construct over several lines leaves them wrong
// until an undo, a save or an edit of many lines.
func (h *highlighter) edit(from, to int, lines []string) {
	h.lines = slices.Replace(h.lines, from, to, lines...)

	if h.guess && from == 0 { // the first line is what tells most of them
		h.lexer = lexers.Analyse(strings.Join(h.lines, "\n") + "\n")
		h.short = true
	}

	switch {
	case h.lexer == nil:
		h.styled = slices.Clone(h.lines)
		return

	case h.dark != lookDark || h.short || len(lines) > maxAlone:
		h.dark = lookDark
		h.all(h.lines)

		return
	}

	h.styled = slices.Concat(h.styled[:from], lines, h.styled[to:])

	for i, l := range lines {
		alone := highlighter{lexer: h.lexer, dark: h.dark}
		alone.all([]string{l})
		h.styled[from+i] = alone.styled[0]
	}
}

// put takes the colored lines from out.
func (h *highlighter) put(out *styledLines) {
	lines := out.lines()
	if len(lines) < len(h.lines) { // a lexer that drops newlines: which line is which is lost
		h.short = true
		return
	}

	h.styled = lines[:len(h.lines)]
	for i, l := range h.lines {
		if len(l) > maxTokenize {
			h.styled[i] = l
		}
	}
}
