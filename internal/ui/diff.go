package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v3"
)

// lineMeta describes one preview row of a diff.
type lineMeta struct {
	a, b int  // old and new line numbers, 0 = none
	kind byte // c context, a added, d deleted, h hunk gap, p plain text, f file name
}

type diffLine struct {
	lineMeta
	text string
}

var diffMeta = []string{
	"index ", "--- ", "+++ ", "similarity", "new file mode", "deleted file mode", "\\",
}

// parseDiff turns `git diff` or `git show` output into rows: headers are
// dropped but for a changed mode or name, which no line tells, text outside
// hunks (a commit message, the stat) stays plain, and a file-name row starts
// each file, but in the diff of one file, path, which its tab names.
func parseDiff(raw, path string) []diffLine {
	var out []diffLine

	oldNo, newNo := 0, 0
	inHunk, seenHunk := false, false

	for _, line := range strings.Split(strings.TrimSuffix(raw, "\n"), "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			inHunk, seenHunk = false, false

			if path != "" {
				continue
			}

			name := line
			if i := strings.LastIndex(line, " b/"); i >= 0 {
				name = line[i+3:]
			}

			out = append(out, diffLine{lineMeta{kind: 'f'}, name})

			continue
		}

		if !inHunk && slices.ContainsFunc(diffMeta, func(p string) bool { return strings.HasPrefix(line, p) }) {
			continue
		}

		if strings.HasPrefix(line, "@@") {
			for _, f := range strings.Fields(line)[1:] {
				n, _ := strconv.Atoi(strings.SplitN(f[1:], ",", 2)[0])
				switch f[0] {
				case '-':
					oldNo = n
				case '+':
					newNo = n
				}
			}

			if seenHunk {
				out = append(out, diffLine{lineMeta{kind: 'h'}, ""})
			}

			seenHunk, inHunk = true, true

			continue
		}

		switch {
		case !inHunk:
			out = append(out, diffLine{lineMeta{kind: 'p'}, line})
		case strings.HasPrefix(line, "\\"):
		case strings.HasPrefix(line, "-"):
			out = append(out, diffLine{lineMeta{a: oldNo, kind: 'd'}, line[1:]})
			oldNo++

		case strings.HasPrefix(line, "+"):
			out = append(out, diffLine{lineMeta{b: newNo, kind: 'a'}, line[1:]})
			newNo++

		case strings.HasPrefix(line, " ") || line == "": // some tools trim blank context lines
			out = append(out, diffLine{lineMeta{a: oldNo, b: newNo, kind: 'c'}, strings.TrimPrefix(line, " ")})
			oldNo++
			newNo++

		default: // the next commit of `git log -p`
			inHunk = false

			out = append(out, diffLine{lineMeta{kind: 'p'}, line})
		}
	}

	if header := strings.Split(raw, "\n"); len(out) == 0 && len(header) > 1 { // an empty file, new or gone: its mode is all git has to say
		out = append(out, diffLine{lineMeta{kind: 'p'}, header[1]})
	}

	return out
}

// cutLines are the first n of a diff's rows, a last one saying how many are
// left out.
func cutLines(lines []diffLine, n int) []diffLine {
	if len(lines) <= n {
		return lines
	}

	return append(lines[:n:n], diffLine{lineMeta{kind: 'p'}, fmt.Sprintf("[%d more lines]", len(lines)-n)})
}

// wordRanges pairs each run of deletions with the additions right after it
// and returns, per row, the rune range that differs (common prefix and suffix
// excluded). Lines that share nothing get no range.
func wordRanges(lines []diffLine) map[int][2]int {
	ranges := map[int][2]int{}

	for i := 0; i < len(lines); {
		del := i
		for i < len(lines) && lines[i].kind == 'd' {
			i++
		}

		add := i
		for i < len(lines) && lines[i].kind == 'a' {
			i++
		}

		if del == add || add == i {
			if i == del {
				i++
			}

			continue
		}

		for k := range min(add-del, i-add) {
			o, n := []rune(lines[del+k].text), []rune(lines[add+k].text)

			pre := 0
			for pre < len(o) && pre < len(n) && o[pre] == n[pre] {
				pre++
			}

			suf := 0
			for suf < len(o)-pre && suf < len(n)-pre && o[len(o)-1-suf] == n[len(n)-1-suf] {
				suf++
			}

			if pre+suf == 0 {
				continue
			}

			ranges[del+k] = [2]int{pre, len(o) - suf}
			ranges[add+k] = [2]int{pre, len(n) - suf}
		}
	}

	return ranges
}

type tok struct {
	text string
	st   style
}

// tokenLines highlights lines as one text, so multi-line constructs keep
// their state, and splits the tokens back per line, for the first n lines:
// the ones after them take no lexing.
func tokenLines(lexer chroma.Lexer, lines []string, n int, dark bool) [][]tok {
	out := make([][]tok, n)
	if lexer != nil && n > 0 {
		t := tokenSplitter{lines: out, looks: codeLooks[b2i(dark)]()}
		ref := newRefiner(lexer, t.add)

		ok := lex(lexer, strings.Join(tokenizable(lines), "\n"), func(tk chroma.Token) bool {
			ref.add(tk.Type, tk.Value)
			return t.i < n
		})
		if ok {
			ref.end()
			t.shut()
		} else {
			lexer = nil
		}
	}

	for i, l := range lines[:n] {
		if lexer == nil || len(l) > maxTokenize {
			out[i] = []tok{{text: l}}
		}
	}

	return out
}

// tokenSplitter splits runs of tokens at the line ends.
type tokenSplitter struct {
	lines [][]tok
	i     int   // the line being filled
	run   []tok // the lines so far, one after the other
	from  int   // where the line being filled starts in run
	looks map[chroma.TokenType]codeLook
	st    style // of the run
}

func (s *tokenSplitter) add(t chroma.TokenType, text string, more bool) {
	if !more {
		s.st = s.looks[t].st
	}

	for line := true; line && s.i < len(s.lines); {
		var part string

		part, text, line = strings.Cut(text, "\n")

		switch {
		case part == "":
		case more && len(s.run) > s.from:
			s.run[len(s.run)-1].text += part
		default:
			if len(s.run) == cap(s.run) {
				s.run = append(make([]tok, 0, 4*(len(s.lines)-s.i)+2*(len(s.run)-s.from)), s.run[s.from:]...)
				s.from = 0
			}

			s.run = append(s.run, tok{part, s.st})
		}

		more = false

		if line {
			s.shut()
		}
	}
}

// shut ends the line being filled.
func (s *tokenSplitter) shut() {
	if s.i < len(s.lines) && len(s.run) > s.from {
		s.lines[s.i] = s.run[s.from:len(s.run):len(s.run)]
	}

	s.i++
	s.from = len(s.run)
}

// paint renders tokens over a row tint, with the word range on a darker tint.
func paint(toks []tok, bg, wordBg ink, word [2]int, hasWord bool) string {
	var b strings.Builder

	paintTo(&b, toks, bg, wordBg, word, hasWord)

	return b.String()
}

// paintTo is paint into b.
func paintTo(b *strings.Builder, toks []tok, bg, wordBg ink, word [2]int, hasWord bool) {
	put := func(text string, st style, bg ink) {
		if text == "" {
			return
		}

		on, off := st.Background(bg).sides()
		b.WriteString(on)
		b.WriteString(text)
		b.WriteString(off)
	}

	if !hasWord {
		for _, t := range toks {
			put(t.text, t.st, bg)
		}

		return
	}

	pos := 0 // in runes

	for _, t := range toks {
		n := utf8.RuneCountInString(t.text)
		i := byteAt(t.text, word[0]-pos)
		j := max(byteAt(t.text, word[1]-pos), i)

		put(t.text[:i], t.st, bg)
		put(t.text[i:j], t.st, wordBg)
		put(t.text[j:], t.st, bg)

		pos += n
	}
}

// byteAt is where rune n of s starts, 0 for one before s and its length past its end.
func byteAt(s string, n int) int {
	for i := range s {
		if n <= 0 {
			return i
		}

		n--
	}

	return len(s)
}

// renderDiff styles parsed rows VS Code style: syntax colors per file over
// red/green row tints, with a darker tint on the changed words.
func renderDiff(lines []diffLine, path string, dark bool) (styled, plainLines []string, meta []lineMeta, numW int) {
	styled, plainLines, meta = make([]string, len(lines)), make([]string, len(lines)), make([]lineMeta, len(lines))
	maxNo := 0

	for i, l := range lines {
		plainLines[i], meta[i] = l.text, l.lineMeta
		maxNo = max(maxNo, l.a, l.b)
	}

	numW = max(len(strconv.Itoa(maxNo)), 2)
	ranges := wordRanges(lines)
	section := func(start, end int, file string) {
		lexer := matchLexer(filepath.Base(file))
		// Two token streams approximate the old and new file, so a string or
		// comment opened on a context line colors both sides correctly.
		var (
			oldText, newText []string
			oldAt, newAt     []int
		)

		for i := start; i < end; i++ {
			switch lines[i].kind {
			case 'c':
				oldText, newText = append(oldText, lines[i].text), append(newText, lines[i].text)
				oldAt, newAt = append(oldAt, i), append(newAt, i)

			case 'd':
				oldText, oldAt = append(oldText, lines[i].text), append(oldAt, i)
			case 'a':
				newText, newAt = append(newText, lines[i].text), append(newAt, i)
			}
		}

		oldN := len(oldAt) // what comes after the last line removed is drawn from the new file
		for oldN > 0 && lines[oldAt[oldN-1]].kind != 'd' {
			oldN--
		}

		oldToks, newToks := tokenLines(lexer, oldText, oldN, dark), tokenLines(lexer, newText, len(newText), dark)

		for k, i := range oldAt[:oldN] {
			if lines[i].kind == 'd' {
				r, ok := ranges[i]
				styled[i] = paint(oldToks[k], pal.diffDelBg, pal.diffDelWordBg, r, ok)
			}
		}

		for k, i := range newAt {
			switch lines[i].kind {
			case 'c':
				styled[i] = paint(newToks[k], 0, 0, [2]int{}, false)
			case 'a':
				r, ok := ranges[i]
				styled[i] = paint(newToks[k], pal.diffAddBg, pal.diffAddWordBg, r, ok)
			}
		}

		for i := start; i < end; i++ {
			switch l := lines[i]; l.kind {
			case 'p':
				if strings.HasPrefix(l.text, "commit ") {
					styled[i] = fg(pal.warn).Render(l.text)
				} else {
					styled[i] = dim.Render(l.text)
				}

			case 'f':
				styled[i] = bold.Render(l.text)
			}
		}
	}
	start, file := 0, path

	for i, l := range lines {
		if l.kind == 'f' {
			section(start, i, file)
			start, file = i, l.text
		}
	}

	section(start, len(lines), file)

	return styled, plainLines, meta, numW
}

// diffGutter is `old new ±` for row i, painted with the row's tint.
func diffGutter(m lineMeta, numW int, bg ink) string {
	st := dim
	if bg != 0 {
		st = st.Background(bg)
	}

	if m.kind == 'h' {
		return st.Render(blank(2*numW+2) + "⋯ ")
	}

	num := func(n int) string {
		if n == 0 {
			return blank(numW)
		}

		return fmt.Sprintf("%*d", numW, n)
	}
	mark, mc := " ", pal.diffAddMark

	switch m.kind {
	case 'a':
		mark = "+"
	case 'd':
		mark, mc = "-", pal.diffDelMark
	case 'p', 'f':
		return st.Render(blank(2*numW + 4))
	}

	ms := fg(mc)
	if bg != 0 {
		ms = ms.Background(bg)
	}

	return st.Render(num(m.a)+" "+num(m.b)+" ") + ms.Render(mark+" ")
}

func diffBg(kind byte) ink {
	switch kind {
	case 'a':
		return pal.diffAddBg
	case 'd':
		return pal.diffDelBg
	}

	return 0
}

// ctxRows are the unchanged rows a diff shows around each change, git's -U3.
const ctxRows = 3

// gapLines are the old lines [a, z] a gap unfolded hid in its file, the
// count of file names above it: old lines, which an edit to the working
// tree does not move, so a change the agent makes inside them leaves the
// rest unfolded, as VS Code keeps what was revealed.
type gapLines struct{ file, a, z int }

// shownRow is a row of a full-context diff to show: row i of it, or with n
// set the gap of n rows that starts there.
type shownRow struct{ i, n int }

// diffCut is what a view shows of a file's diff, or of a diff's rows before
// its first file: whole or with gaps.
type diffCut struct {
	whole bool
	lines []string
	plain [][]rune
	meta  []lineMeta
	gaps  []gapRow
	wide  int // cells of the widest line
}

// gapRow is a gap by the row it shows on.
type gapRow struct {
	at int
	shownRow
}

// hiddenRows are the rows of a part of the diff behind a gap.
type hiddenRows struct {
	part int
	shownRow
}

// cutRows cuts out what shownRows says of a part's rows.
func cutRows(all diffRows, open []gapLines, whole bool) diffCut {
	rows := shownRows(all.meta, open, whole)
	n := len(rows)
	c := diffCut{whole: whole, lines: make([]string, n), plain: make([][]rune, n), meta: make([]lineMeta, n)}

	for i, r := range rows {
		c.lines[i], c.meta[i] = all.lines[r.i], all.meta[r.i]

		if r.n > 0 { // the gap: its label, no text, and the first hidden row's numbers, which unfold it
			c.lines[i], c.meta[i].kind = dim.Render(fmt.Sprintf("%d hidden lines", r.n)), 'h'
			c.gaps = append(c.gaps, gapRow{i, r})
		} else {
			c.plain[i] = []rune(all.plain[r.i])
		}

		c.wide = max(c.wide, int(sizeOf(c.plain[i]).cells))
	}

	return c
}

// blankCut is the row that parts two files.
var blankCut = cutRows(diffRows{[]string{""}, []string{""}, []lineMeta{{kind: 'p'}}}, nil, true)

// shownRows are the rows of a full-context diff a view shows, VS Code's
// Collapse Unchanged Regions: within each file, a run of unchanged rows
// keeps ctxRows next to the changes around it, and the rest is one gap,
// unless open has it. A gap of one row shows the row instead. all shows
// every row, the whole file.
func shownRows(meta []lineMeta, open []gapLines, all bool) []shownRow {
	out := make([]shownRow, 0, len(meta))
	file := 0

	for i := 0; i < len(meta); {
		if all || meta[i].kind != 'c' {
			file += b2i(meta[i].kind == 'f')
			out = append(out, shownRow{i: i})
			i++

			continue
		}

		s := i
		for i < len(meta) && meta[i].kind == 'c' {
			i++
		}

		head := ctxRows * b2i(s > 0 && changed(meta[s-1].kind))
		tail := ctxRows * b2i(i < len(meta) && changed(meta[i].kind))

		if n := i - s - head - tail; n > 1 && !slices.ContainsFunc(open, func(g gapLines) bool { // an unfolded gap over its old lines
			return g.file == file && g.a <= meta[i-tail-1].a && meta[s+head].a <= g.z
		}) {
			for j := s; j < s+head; j++ {
				out = append(out, shownRow{i: j})
			}

			out = append(out, shownRow{i: s + head, n: n})
			s = i - tail
		}

		for j := s; j < i; j++ {
			out = append(out, shownRow{i: j})
		}
	}

	return out
}
