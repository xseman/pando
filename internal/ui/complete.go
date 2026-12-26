package ui

import (
	"cmp"
	"iter"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/lsp"
)

// completion is the suggest widget: VS Code's list under the cursor while you
// type. The words of the file fill it at once; a language server's answer
// replaces them when it comes, as VS Code's word-based suggestions give way to
// a provider's.
type completion struct {
	on      bool
	line    int          // buffer line of the word being typed
	from    int          // buffer column it starts at
	trigger string       // "." when a member list was asked for
	server  []compItem   // the server's answer for this word; nil until it comes
	words   []typedWords // the file's for the word and what it was before, shortest first (wordsFor)
	wordsAt wordsPlace
	items   []compItem // what matches, in the order shown
	sel     int
	top     int
	seq     int // the newest request; answers to older ones are dropped
}

type compItem struct {
	label, detail, text, filter string
	col                         int // buffer column the text replaces from; -1 = the word typed so far
}

// compRows is how many suggestions show at once.
const compRows = 8

// compMax is how many it holds.
const compMax = 100

type compTickMsg struct{ seq int }

type compMsg struct {
	seq   int
	items []compItem
}

func isWordRune(r rune) bool {
	if r < utf8.RuneSelf {
		return 'a' <= r|0x20 && r|0x20 <= 'z' || '0' <= r && r <= '9' || r == '_'
	}

	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// typedWord is the part of the identifier left of the cursor, in buffer
// coordinates.
func (p *preview) typedWord() (line, from int, word string) {
	r := p.rawPos(p.at())
	bl := p.buf.line(r.line)
	from, _ = wordRange(bl, r.col)

	return r.line, from, string(bl[from:min(r.col, len(bl))])
}

// autoSuggest reports whether typing opens the list by itself: in code, not in
// prose, where VS Code keeps it quiet too. ⌃space opens it anywhere.
func (m *Model) autoSuggest(path string) bool {
	_, argv := m.lspCommand(path)
	return len(argv) > 0 || lsp.LanguageOf(path) != ""
}

// inComment reports the cursor after its line's comment token: prose, where
// typing, a sentence's "." too, opens nothing by itself.
// ponytail: a token inside a string ("http://") counts too; ask the lexer if
// that ever silences code.
func (p *preview) inComment() bool {
	r := p.rawPos(p.at())
	bl := p.buf.line(r.line)

	c, _ := commentOf(p.path, "")
	tok := cmp.Or(c.line, c.open)

	return tok != "" && strings.Contains(string(bl[:min(r.col, len(bl))]), tok)
}

// asks numbers what is asked of the language servers.
var asks atomic.Int64

// nextAsk is a number no other request has, in any file: an answer meant for
// one left meanwhile finds its number nowhere.
func nextAsk() int { return int(asks.Add(1)) }

func (p *preview) closeComp() { p.comp = completion{seq: p.comp.seq} }

// suggest opens or refreshes the list for the word at the cursor. trigger is
// the character that asked for members; force opens it with nothing typed.
func (p *preview) suggest(m *Model, trigger string, force bool) tea.Cmd {
	if !p.editable() {
		return nil
	}

	line, from, word := p.typedWord()
	if word == "" && trigger == "" && !force {
		p.closeComp()
		return nil
	}

	if !p.comp.on || p.comp.line != line || p.comp.from != from {
		p.comp = completion{seq: p.comp.seq, trigger: trigger} // a new word: the old answer is not for it
	}

	p.comp.on, p.comp.line, p.comp.from = true, line, from
	if trigger != "" {
		p.comp.trigger = trigger
	}

	p.refilter(word)

	if _, argv := m.lspCommand(p.path); len(argv) == 0 {
		if len(p.comp.items) == 0 {
			p.closeComp()
		}

		return nil
	}
	// ponytail: every keystroke asks again after a short pause, with the whole
	// file sent along; keep the server's list and filter it locally while
	// isIncomplete is false if that ever shows up as lag on big files.
	p.comp.seq = nextAsk()
	seq := p.comp.seq

	return tea.Tick(80*time.Millisecond, func(time.Time) tea.Msg { return compTickMsg{seq} })
}

// onCompTick sends the request once typing paused.
func (m *Model) onCompTick(msg compTickMsg) tea.Cmd {
	p := &m.pv
	if msg.seq != p.comp.seq || !p.comp.on || !p.editable() {
		return nil
	}

	lang, argv := m.lspCommand(p.path)
	r := p.rawPos(p.at())
	lineText := string(p.buf.line(r.line))
	path, root, pool, text, trigger := p.path, m.ws, &m.lsps, p.text(), p.comp.trigger
	col := lsp.UTF16Col(lineText, r.col)

	return func() tea.Msg {
		c, err := pool.get(root, path, lang, argv)
		if err != nil {
			return compMsg{seq: msg.seq}
		}

		_ = c.Sync(path, text) // a server gone answers the request with why

		got, err := c.Completion(path, r.line, col, trigger)
		if err != nil {
			return compMsg{seq: msg.seq}
		}

		items := make([]compItem, 0, len(got))
		for _, it := range got {
			ci := compItem{label: it.Label, detail: it.Detail, text: it.Text, filter: it.Filter, col: -1}
			if it.Col >= 0 {
				ci.col = lsp.RuneCol(lineText, it.Col)
			}

			items = append(items, ci)
		}

		return compMsg{seq: msg.seq, items: items}
	}
}

// onComp takes the server's answer, unless the user typed on since it was asked.
func (p *preview) onComp(msg compMsg) {
	if msg.seq != p.comp.seq || !p.comp.on {
		return
	}

	p.comp.server = msg.items
	if p.comp.server == nil {
		p.comp.server = []compItem{}
	}

	_, _, word := p.typedWord()
	p.refilter(word)
}

// refilter fills the list for word: the server's items when it has any, the
// words of the file otherwise.
func (p *preview) refilter(word string) {
	src := p.comp.server
	if len(src) == 0 && p.comp.trigger == "" {
		src = p.wordsFor(word)
	}

	low := strings.ToLower(word)

	items := make([]compItem, 0, min(len(src), compMax))
	for _, it := range src {
		if strings.HasPrefix(strings.ToLower(it.filter), low) {
			items = append(items, it)
		}

		if len(items) == compMax {
			break
		}
	}

	p.comp.items, p.comp.sel, p.comp.top = items, 0, 0
}

// prefixFold reports whether r starts with low, a lowercased prefix, in
// any case.
func prefixFold(r, low []rune) bool {
	if len(r) < len(low) {
		return false
	}

	for i, c := range low {
		if unicode.ToLower(r[i]) != c {
			return false
		}
	}

	return true
}

// typedWords are the file's words that start with word.
type typedWords struct {
	word  string
	items []compItem
}

// wordsPlace is the text as wordsFor last saw it: its edits, its lines and the
// runes beside the word being typed on the word's own.
type wordsPlace struct {
	buf                *buffer
	edits, lines, rest int
}

// wordsFor is fileWords(word). While nothing but the word itself is typed or
// taken back, the rest of the file stays as it was: the words are picked from
// those a shorter word had.
func (p *preview) wordsFor(word string) []compItem {
	c := &p.comp

	at := wordsPlace{p.buf, p.buf.edits, len(p.buf.lines), len(p.buf.line(c.line)) - utf8.RuneCountInString(word)}
	if at != c.wordsAt && at != (wordsPlace{p.buf, c.wordsAt.edits + 1, c.wordsAt.lines, c.wordsAt.rest}) {
		c.words = nil
	}

	c.wordsAt = at
	for len(c.words) > 0 && !strings.HasPrefix(word, c.words[len(c.words)-1].word) {
		c.words = c.words[:len(c.words)-1]
	}

	var was typedWords
	if n := len(c.words); n > 0 {
		was = c.words[n-1]
	}

	now := typedWords{word: word}

	switch {
	case was.word == word && word != "":
		return was.items
	case was.word != "" && len(was.items) < compMax: // all there are
		low := []rune(strings.ToLower(word))

		for _, it := range was.items {
			if it.text != word && prefixFold([]rune(it.text), low) {
				now.items = append(now.items, it)
			}
		}

	default:
		now.items = p.fileWords(word)
	}

	c.words = append(c.words, now)

	return now.items
}

// fileWords are the identifiers of the file starting with word, nearest to the
// cursor first: a list's worth of them, or all there are.
func (p *preview) fileWords(word string) []compItem {
	low := []rune(strings.ToLower(word))
	seen := map[string]bool{}

	var out []compItem

	cur, lines := p.comp.line, p.buf.lines
	for d := 0; d < max(cur+1, len(lines)-cur) && len(out) < compMax; d++ {
		n := len(out) // the words d lines away, above and below

		for _, i := range []int{cur - d, cur + d}[:1+b2i(d > 0)] {
			if i < 0 || i >= len(lines) {
				continue
			}

			skip := -1

			switch {
			case i == cur: // the word being typed is not a suggestion
				skip = p.comp.from
			case !p.mayHold(i, low):
				continue
			}

			for w := range wordsWith(lines[i], low, skip) {
				if s := string(w); s != word && !seen[s] {
					seen[s] = true
					out = append(out, compItem{label: s, text: s, filter: s, col: -1})
				}
			}
		}

		slices.SortFunc(out[n:], func(a, b compItem) int { return strings.Compare(a.label, b.label) })
	}

	return out
}

// mayHold tells whether line i can have a word that starts with low, by the
// first letters of its words, which stay known until the line changes.
func (p *preview) mayHold(i int, low []rune) bool {
	if len(low) == 0 {
		return true
	}

	heads := p.size(i).heads
	if heads == 0 {
		heads = headsRead
		for w := range wordsWith(p.buf.lines[i], nil, -1) {
			heads |= headBit(w[0])
		}

		p.sizes[i].heads = heads
	}

	return heads&(headBit(low[0])|headBit(utf8.RuneSelf)) != 0 // K, the sign of kelvin, is k in lower case
}

// headsRead is in the heads of a line even when it has no words.
const headsRead = 1 << 30

// headBit is one bit for a word's first letter, its case aside, and one for
// all that are not ASCII.
func headBit(r rune) uint32 {
	if r >= utf8.RuneSelf {
		return 1
	}

	return 1 << ((r | 0x20) & 31)
}

// wordsWith are line's identifiers of two characters or more that start with
// low, in any case, but for the one at skip.
func wordsWith(line, low []rune, skip int) iter.Seq[[]rune] {
	first := rune(-1) // what a letter has to be, its case aside: most of a file starts no word that is asked for
	if len(low) > 0 {
		first = low[0] | 0x20
	}

	return func(yield func([]rune) bool) {
		for a := 0; a < len(line); a++ {
			if r := line[a]; first >= 0 && r < utf8.RuneSelf && r|0x20 != first || !isWordRune(r) || a > 0 && isWordRune(line[a-1]) {
				continue
			}

			b := a + 1
			for b < len(line) && isWordRune(line[b]) {
				b++
			}

			if a != skip && b-a >= 2 && prefixFold(line[a:b], low) && !unicode.IsDigit(line[a]) && !yield(line[a:b]) {
				return
			}

			a = b
		}
	}
}

// accept puts the selected suggestion in place of the word typed so far.
func (p *preview) accept(m *Model) tea.Cmd {
	it := p.comp.items[p.comp.sel]
	r := p.rawPos(p.at())

	from := p.comp.from
	if it.col >= 0 && it.col <= r.col {
		from = it.col
	}

	p.closeComp()

	return p.editRaw(m, pos{r.line, from}, r, it.text)
}

// compKey takes the keys the open list owns; ok is false for the rest, which
// go on to the editor.
func (p *preview) compKey(m *Model, k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !p.comp.on {
		return nil, false
	}

	n := len(p.comp.items)

	switch s := k.String(); s {
	case "up", "down", "pgup", "pgdown":
		if n == 0 {
			break
		}

		step := map[string]int{"up": -1, "down": 1, "pgup": -compRows, "pgdown": compRows}[s]
		switch {
		case s == "up" && p.comp.sel == 0:
			p.comp.sel = n - 1 // the arrows wrap, as VS Code's do
		case s == "down" && p.comp.sel == n-1:
			p.comp.sel = 0
		default:
			p.comp.sel = max(0, min(p.comp.sel+step, n-1))
		}

		p.comp.top = max(min(p.comp.top, p.comp.sel), p.comp.sel-compRows+1)

		return nil, true

	case "enter", "tab":
		if n == 0 {
			break
		}

		return p.accept(m), true

	case "esc": // an empty list shows nothing, so the editor gets the key too
		p.closeComp()
		return nil, n > 0

	case "backspace", "delete":
		return nil, false // the edit refilters
	}

	if k.Text != "" && k.Mod&^tea.ModShift == 0 {
		return nil, false // typing refilters after the edit
	}

	p.closeComp()

	return nil, false
}

// afterEdit keeps the list in step with what an edit key did.
func (p *preview) afterEdit(m *Model, k tea.KeyPressMsg) tea.Cmd {
	rs := []rune(k.Text)
	switch {
	case k.Mod&^tea.ModShift != 0:
		p.closeComp()

	// ponytail: "." is the one trigger character; ask the server for its own
	// (triggerCharacters) when a language needs "::" or "->".
	case k.Text == ".":
		p.closeComp()

		if _, argv := m.lspCommand(p.path); len(argv) > 0 && !p.inComment() {
			return p.suggest(m, ".", true)
		}

	case len(rs) == 1 && isWordRune(rs[0]):
		if p.comp.on || m.autoSuggest(p.path) && !p.inComment() {
			return p.suggest(m, p.comp.trigger, false)
		}

	case (k.String() == "backspace" || k.String() == "delete") && p.comp.on:
		if _, _, word := p.typedWord(); word == "" && p.comp.trigger != "" {
			return p.suggest(m, p.comp.trigger, true) // back to the member list
		}

		return p.suggest(m, "", false)

	default:
		p.closeComp()
	}

	return nil
}

// compBox draws the list under the cursor's line, or above it when it would
// run off the editor.
func (p *preview) compBox(m *Model) (box []string, x, y int, ok bool) {
	if !p.comp.on || len(p.comp.items) == 0 || m.focus != onMain || !m.showsPreview() {
		return nil, 0, 0, false
	}

	if _, _, vis := p.cursor(m.pvW(), m.pvH()); !vis {
		return nil, 0, 0, false
	}

	_, _, word := p.typedWord()
	items := p.comp.items

	lw, dw := 0, 0
	for _, it := range items {
		lw, dw = max(lw, strWidth(it.label)), max(dw, strWidth(it.detail))
	}

	iw := lw + 2
	if dw > 0 {
		iw += min(dw, 30) + 2
	}

	iw = max(min(iw, 60, m.mainW()-2), 20)
	rows := min(len(items), compRows)
	hi := plain.Foreground(pal.highlightFg).Bold(true)
	f := frameOf()
	side := f.st.Render(frameSide)
	box = append(box, f.titled(m, iw+2, "", seg{}))

	for i := p.comp.top; i < p.comp.top+rows && i < len(items); i++ {
		it := items[i]
		st, h := plain, hi

		var bg ink

		ds := dim

		if i == p.comp.sel {
			bg = pal.selBg

			st, h, ds = st.Background(bg), h.Background(bg), ds.Background(bg)
			if pal.selFg != 0 {
				st = st.Foreground(pal.selFg)
			}
		}

		n := min(len([]rune(word)), len([]rune(it.label)))
		lr := []rune(it.label)
		left := []seg{sg(" ", st), sg(string(lr[:n]), h), sg(string(lr[n:]), st)}
		detail := truncate(it.detail, max(iw-lw-4, 0), "…")
		box = append(box, side+row(iw, bg, left, sg(detail+" ", ds))+side)
	}

	box = append(box, f.bottom(iw+2))
	back := cellsOf([]rune(word)) + 2 // the border and the space before the label
	x, y = m.lightbulb(back)
	x = max(min(x, m.w-iw-2), 0) // on screen, in an editor narrower than the list
	// The body's rows run from mainY() for pvH() rows; lightbulb's y is the
	// row under the cursor.
	if y+len(box) > m.mainY()+m.pvH() {
		y = max(y-1-len(box), 0) // above the line instead
	}

	return box, x, y, true
}
