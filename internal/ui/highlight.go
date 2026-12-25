package ui

import (
	"math"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v3"
	"github.com/alecthomas/chroma/v3/lexers"
)

// highlighter colors the lines of one text and keeps what it takes to color
// them again after an edit: it lexes from the last line start the edit cannot
// have changed anything before, up to the first after it where the lexer
// stands as it did, and what lies around stays. The lines are the ones a
// highlight of the whole text gives (FuzzHighlightEdit).
type highlighter struct {
	path   string
	lexer  chroma.Lexer // nil for a text in no language it knows
	guess  bool         // the lexer is told by the text, not the path
	dark   bool
	lines  []string // the text
	styled []string // the lines colored, a new slice after each edit

	// state is nil for a lexer that cannot go on from the middle: an edit
	// then colors its own lines as if each were the whole text.
	// ponytail: those are templates' (Svelte, ERB, YAML with Jinja) and the few
	// with code for rules; an edit inside a construct over several lines leaves
	// them wrong until an undo, a save or an edit of many lines.
	state  *chroma.LexerState
	text   []rune // the lines as the lexer gets them, joined
	at     []codeLine
	back   int // the most runes a step of the lexer looked back
	stacks [][]string
	ids    map[string]int32 // of stacks, by their names joined
	short  bool             // the lexer lost lines, so none is colored
}

// codeLine is a line to a highlighter.
type codeLine struct {
	start int32 // in text
	stack int32 // the lexer's states at its start, in stacks; -1 where it cannot go on from
	seen  int32 // what the steps that start in the line depend on ends here in text
}

const (
	seenEnd   = math.MaxInt32 // a step that depends on where the text ends
	maxStack  = 64            // states deeper than any code nests: a lexer that only ever enters more is not kept track of
	maxStacks = 1 << 12
	maxAlone  = 100 // lines an edit may color alone: a lexer set up for each costs as much as a thousand lines at once
)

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

	if h.state = startLexer(h.lexer, text); h.state == nil {
		ok := lex(h.lexer, text, func(t chroma.Token) bool {
			ref.add(t.Type, t.Value)
			return true
		})
		if !ok {
			return
		}

		ref.end()
		h.put(0, len(lines), out)

		return
	}

	h.text = h.state.Text[:utf8.RuneCountInString(text)] // a lexer may add a newline
	h.at = make([]codeLine, len(lines))
	h.ids = map[string]int32{}

	n := 0
	for i := range lines {
		h.at[i] = codeLine{start: int32(n), stack: -1}
		for n < len(h.text) && h.text[n] != '\n' {
			n++
		}

		n++
	}

	h.at[0].stack = h.stackID(h.state.Stack)
	h.put(0, h.lex(0, math.MaxInt, out, ref), out)
}

// startLexer is lexer's state at the start of text, nil when it cannot go on
// from anywhere else.
func startLexer(lexer chroma.Lexer, text string) *chroma.LexerState {
	r, ok := lexer.(*chroma.RegexLexer)
	if !ok {
		return nil
	}

	state, err := r.Start(text)
	if err != nil {
		return nil
	}

	return state
}

// set is edit for lines that come whole: what they share with the ones h has
// at the start and at the end stays.
func (h *highlighter) set(lines []string) {
	least, a := min(len(lines), len(h.lines)), 0
	for a < least && lines[a] == h.lines[a] {
		a++
	}

	z := 0
	for z < least-a && lines[len(lines)-1-z] == h.lines[len(h.lines)-1-z] {
		z++
	}

	switch {
	case h.state == nil: // edits may have left lines wrong
		*h = *highlightFile(h.path, lines, strings.Join(lines, "\n")+"\n", lookDark)
	case h.dark != lookDark || a+z < max(len(lines), len(h.lines)):
		h.edit(a, len(h.lines)-z, lines[a:len(lines)-z])
	}
}

// edit puts lines in place of [from, to) and colors what that changes.
func (h *highlighter) edit(from, to int, lines []string) {
	switch {
	case from > 0 && (to == len(h.lines) || len(lines) == 0): // the last line has no newline to replace, and some line has to stand where the edit starts
		from--

		lines = slices.Concat(h.lines[from:from+1], lines)

	case len(lines) == 0:
		lines = slices.Clone(h.lines[to : to+1])
		to++
	}

	last := to == len(h.lines)
	h.lines = slices.Replace(h.lines, from, to, lines...)

	if h.guess && from == 0 { // the first line is what tells most of them
		h.lexer = lexers.Analyse(strings.Join(h.lines, "\n") + "\n")
		h.short = true
	}

	switch {
	case h.lexer == nil:
		h.styled = slices.Clone(h.lines)
		return

	case h.dark != lookDark || h.short || h.state == nil && len(lines) > maxAlone:
		h.dark = lookDark
		h.all(h.lines)

		return
	}

	h.styled = slices.Concat(h.styled[:from], lines, h.styled[to:])
	if h.state == nil {
		for i, l := range lines {
			alone := highlighter{lexer: h.lexer, dark: h.dark}
			alone.all([]string{l})
			h.styled[from+i] = alone.styled[0]
		}

		return
	}

	// the first line with a step that depends on the text from the edit on
	start := h.at[from].start
	at := slices.IndexFunc(h.at[:from], func(l codeLine) bool { return l.seen > start })

	if at < 0 {
		at = from
	}

	end := h.replace(from, to, lines, last)

	for h.at[at].stack < 0 { // the first line always has one
		at--
	}

	h.state.Resume(h.text, int(h.at[at].start), h.stacks[h.at[at].stack])

	out := newStyledLines(h.dark, 0)
	h.put(at, h.lex(at, end, out, newRefiner(h.lexer, out.add)), out)
}

// replace puts lines in place of [from, to) in what the lexer reads, last
// when to is its end, and returns where they end there, MaxInt at its end.
func (h *highlighter) replace(from, to int, lines []string, last bool) int {
	a, b := int(h.at[from].start), len(h.text)
	if !last {
		b = int(h.at[to].start)
	}

	var text []rune

	at := make([]codeLine, len(lines))
	for i, l := range tokenizable(lines) {
		at[i] = codeLine{start: int32(a + len(text)), stack: -1}

		text = append(text, []rune(l)...)
		if !last || i < len(lines)-1 {
			text = append(text, '\n')
		}
	}

	at[0].stack = h.at[from].stack // where the edit starts nothing has changed yet

	h.text = slices.Replace(h.text, a, b, text...)
	by := int32(len(text) - (b - a))

	h.at = slices.Replace(h.at, from, to, at...)
	for i := from + len(at); i < len(h.at); i++ {
		h.at[i].start += by
		if h.at[i].seen != seenEnd {
			h.at[i].seen += by
		}
	}

	if last {
		return math.MaxInt
	}

	return a + len(text)
}

// lex feeds ref the text from line on, h.state being there, and returns the
// line it stopped before: the first after end in the text, where an edit
// ends, from which the lexer goes on as it did last time, or the end. A lexer
// that fails, as lex says, is dropped: the text stays plain until set.
func (h *highlighter) lex(line, end int, out *styledLines, ref *refiner) (to int) {
	defer func() {
		if recover() != nil {
			h.lexer, h.state, to = nil, nil, len(h.at)
		}
	}()

	first := line
	h.at[line].seen = 0
	next := line + 1

	for {
		var old codeLine // of the line the lexer has just come to the start of

		came := false

		for ; next < len(h.at) && int(h.at[next].start) <= h.state.Pos; next++ {
			line, old, came = next, h.at[next], int(h.at[next].start) == h.state.Pos
			h.at[next].stack, h.at[next].seen = -1, 0
		}

		if came && len(ref.wait) == 0 && out.at(line-first) && len(h.state.Stack) <= maxStack && len(h.stacks) < maxStacks {
			id := h.stackID(h.state.Stack)
			if old.stack == id && h.state.Pos-h.back >= end {
				h.at[line] = old

				return line
			}

			h.at[line].stack = id
		}

		pos := h.state.Pos

		toks, ok := h.state.Step()
		if !ok {
			ref.end()

			return len(h.at)
		}

		lo, hi := h.state.Seen()
		if hi > len(h.text) {
			hi = seenEnd
		}

		h.at[line].seen = max(h.at[line].seen, int32(hi))
		h.back = max(h.back, pos-lo)

		for _, t := range toks {
			ref.add(t.Type, t.Value)
		}
	}
}

// put takes the colored lines [from, to) from out.
func (h *highlighter) put(from, to int, out *styledLines) {
	lines := out.lines()
	if h.lexer == nil || len(lines) < to-from { // it failed, or drops newlines: which line is which is lost
		h.styled, h.short = slices.Clone(h.lines), true

		return
	}

	if from == 0 && to == len(h.lines) {
		h.styled = lines[:to]
	} else {
		copy(h.styled[from:to], lines)
	}

	for i := from; i < to; i++ {
		if len(h.lines[i]) > maxTokenize {
			h.styled[i] = h.lines[i]
		}
	}
}

// stackID is the number of a lexer's stack of states in h.stacks.
func (h *highlighter) stackID(stack []string) int32 {
	if n := len(h.stacks) - 1; n >= 0 && slices.Equal(h.stacks[n], stack) {
		return int32(n)
	}

	key := strings.Join(stack, "\x00")

	id, ok := h.ids[key]
	if !ok {
		id = int32(len(h.stacks))
		h.stacks, h.ids[key] = append(h.stacks, slices.Clone(stack)), id
	}

	return id
}
