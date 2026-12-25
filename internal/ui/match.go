package ui

import (
	"math/bits"
	"slices"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// fuzzy scores a case-insensitive subsequence match; -1 = no match.
func fuzzy(pattern, s string) int {
	best, _ := fuzzyFrom(pattern, s)
	return best
}

// fuzzyFrom is fuzzy and where in s its best match starts, -1 for none.
func fuzzyFrom(pattern, s string) (best, from int) {
	if pattern == "" {
		return 0, -1
	}

	f := queryOf(pattern)

	var room [16]taken

	best, from, _ = f.match(foldedText(s), len(s), f.path(room[:]))

	return best, from
}

// fuzzyQuery is a query as match reads it, worked out once for all it is
// matched to.
type fuzzyQuery struct {
	src  string // as typed
	text string // lowered, without the separators at its ends
	// takes are the bytes a match takes and letters the same as a string:
	// what one more letter typed only adds to.
	takes   []takenByte
	letters string
}

// takenByte is a byte of a query: fold is what turns either case of it into
// c, gap that the query has a separator before it.
type takenByte struct {
	c, fold byte
	gap     bool
}

// lastQuery is the one queryOf made last: lists match one query to many
// names.
var lastQuery atomic.Pointer[fuzzyQuery]

// queryOf is pattern to match with, which is not empty.
func queryOf(pattern string) *fuzzyQuery {
	if f := lastQuery.Load(); f != nil && f.src == pattern {
		return f
	}

	f := &fuzzyQuery{src: pattern, text: fuzzyPattern(pattern)}
	letters := make([]byte, 0, len(f.text))

	for i, gap := 0, false; i < len(f.text); {
		b := takenByte{c: f.text[i], gap: gap}
		if 'a' <= b.c && b.c <= 'z' {
			b.fold = 'a' - 'A'
		}

		f.takes, letters = append(f.takes, b), append(letters, b.c)
		next := skipFuzzySeps(f.text, i+1)
		i, gap = next, next > i+1
	}

	f.letters = string(letters)
	lastQuery.Store(f)

	return f
}

// path is room for match, more than room for a long query alone.
func (f *fuzzyQuery) path(room []taken) []taken {
	if len(f.takes) > len(room) {
		return make([]taken, len(f.takes))
	}

	return room
}

// taken is where a match takes a byte, and what that byte scores.
type taken struct{ at, score int }

// score is what a match gets for b at at in s, the byte before it at prev.
func (b *takenByte) score(s string, prev, at int) int {
	score := 10

	edge := at == 0 || fuzzySep[s[at-1]]
	if edge {
		score += 10
	}

	// A separator the pattern skipped still joins its letters where the
	// name has one between them: store.go ranks the file of that name.
	if at == prev+1 || edge && b.gap && at == prev+2 {
		score += 15
	}

	return score
}

// match is the score of f's best match in s, as foldedText gives a name n
// bytes long, and where it starts; -1 for none. end is past the last byte
// every match takes, 0 where they end apart. path is room for f's letters.
//
// A match is greedy from its first letter on: each next letter where it comes
// first. One that starts later takes the same letters from the first one that
// still lies after it, so only those before are looked for and scored again,
// and every start together reads s once.
func (f *fuzzyQuery) match(s string, n int, path []taken) (best, from, end int) {
	best, from = -1, -1
	sum, last, apart := 0, 0, false
	path = path[:len(f.takes)]

	for start := f.takes[0].next(s, 0); start < len(s); start = f.takes[0].next(s, start+1) {
		if last == 0 {
			path[0].score = 0
		}

		path[0].at = start

		k, at := 1, start
		for ; k < len(path) && (last == 0 || path[k].at <= at); k++ {
			if at = f.takes[k].next(s, at+1); at == len(s) { // later starts cannot match either
				return best, from, ifElse(apart, 0, last)
			}

			if path[k].at = at; last == 0 {
				path[k].score = 0
			}
		}

		prev := -2

		for j := 0; j <= k && j < len(path); j++ {
			p := &path[j]
			score := f.takes[j].score(s, prev, p.at)
			sum += score - p.score
			p.score, prev = score, p.at
		}

		if score := sum*100 - n; score > best {
			best, from = score, start
		}

		at = path[len(path)-1].at + 1
		apart = apart || last > 0 && at != last
		last = at
	}

	return best, from, ifElse(apart, 0, last)
}

// more is what the letters of f from the kth on add to the score of a match
// that ends at end, and where it ends with them; -1 for no match.
func (f *fuzzyQuery) more(s string, end, k int) (score, to int) {
	for prev := end - 1; k < len(f.takes); k++ {
		b := &f.takes[k]

		at := b.next(s, prev+1)
		if at == len(s) {
			return -1, 0
		}

		score += b.score(s, prev, at)
		prev = at
		end = at + 1
	}

	return score * 100, end
}

const (
	eachByte = 0x0101010101010101 // times a byte, that byte eight times
	topBits  = 0x8080808080808080
)

// next is where b comes in s from i on, in either case, len(s) for nowhere;
// eight bytes at a time: most of a path lies between two letters of a query.
func (b *takenByte) next(s string, i int) int {
	if i < len(s) && s[i]|b.fold == b.c { // letters typed in a row mostly stand in one
		return i
	}

	c, fold := uint64(b.c)*eachByte, uint64(b.fold)*eachByte

	for ; i+8 <= len(s); i += 8 {
		x := (word(s[i:i+8]) | fold) ^ c // a zero byte where b is; the lowest one is found right
		if x = (x - eachByte) &^ x & topBits; x != 0 {
			return i + bits.TrailingZeros64(x)/8
		}
	}

	if len(s) < 8 {
		for i < len(s) && s[i]|b.fold != b.c {
			i++
		}

		return i
	}

	if i < len(s) { // the last few, zeros after them
		x := (word(s[len(s)-8:])>>(8*(i+8-len(s))) | fold) ^ c
		if x = (x - eachByte) &^ x & topBits; x != 0 {
			return min(i+bits.TrailingZeros64(x)/8, len(s))
		}
	}

	return len(s)
}

// word is the first eight bytes of s, which the compiler loads as one.
func word(s string) uint64 {
	_ = s[7]

	return uint64(s[0]) | uint64(s[1])<<8 | uint64(s[2])<<16 | uint64(s[3])<<24 |
		uint64(s[4])<<32 | uint64(s[5])<<40 | uint64(s[6])<<48 | uint64(s[7])<<56
}

// foldedText is s for match, which folds the case of ASCII itself: s, or a
// lowered copy where s has another letter with a case or a broken byte.
func foldedText(s string) string {
	past := s[asciiEnd(s, 0):] // most often nothing, or a command's "…"
	if strings.IndexFunc(past, func(r rune) bool { return r >= utf8.RuneSelf && (r == utf8.RuneError || unicode.ToLower(r) != r) }) < 0 {
		return s
	}

	return strings.ToLower(s)
}

// fuzzySeps are the bytes that split a name into words: super.dental,
// super-dental, super_dental, super/dental and super dental are one name.
const fuzzySeps = "/_-. "

// fuzzySep says which bytes are fuzzySeps.
var fuzzySep = func() (is [256]bool) {
	for _, c := range []byte(fuzzySeps) {
		is[c] = true
	}

	return is
}()

// isFuzzySep reports whether c is one of fuzzySeps.
func isFuzzySep(c byte) bool { return fuzzySep[c] }

// fuzzyPattern is pattern lowered, without the separators at its ends,
// unless it is nothing else.
func fuzzyPattern(pattern string) string {
	p := strings.ToLower(pattern)
	if t := strings.Trim(p, fuzzySeps); t != "" {
		return t
	}

	return p
}

// skipFuzzySeps is pi past the separators at it: a separator in a pattern
// matches any separator in a name or none, and the scan skips the name's
// anyway, so "super.dental" finds superdental and super_dental, and a miss
// costs what it did before separators were loose.
func skipFuzzySeps(p string, pi int) int {
	for pi < len(p) && isFuzzySep(p[pi]) {
		pi++
	}

	return pi
}

// isASCII reports whether s is all ASCII, sixteen bytes at a time: quick open
// asks it of every path.
func isASCII(s string) bool {
	if len(s) < 16 {
		var or byte
		for i := range len(s) {
			or |= s[i]
		}

		return or < utf8.RuneSelf
	}

	for i := 0; i+16 < len(s); i += 16 {
		if (word(s[i:i+8])|word(s[i+8:i+16]))&topBits != 0 {
			return false
		}
	}

	end := s[len(s)-16:] // the rest, with some of what was read again

	return (word(end[:8])|word(end[8:]))&topBits == 0
}

// lowerASCII is c in lower case where it is an ASCII capital.
func lowerASCII(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}

	return c
}

// fuzzyHits are the bytes of s that pattern's best match takes, for a row to
// show them; none without a match, or where s is not plain ASCII there.
func fuzzyHits(pattern, s string) []int {
	if pattern == "" {
		return nil
	}

	f, text := queryOf(pattern), foldedText(s)

	var room [16]taken

	_, i, _ := f.match(text, len(s), f.path(room[:]))
	if i < 0 || len(text) != len(s) {
		return nil
	}

	out := make([]int, 0, len(f.takes))

	for _, b := range f.takes {
		for text[i]|b.fold != b.c {
			i++
		}

		if s[i] >= utf8.RuneSelf { // a byte inside a rune
			return nil
		}

		out = append(out, i)
		i++
	}

	return out
}

// wordsScore is fuzzy's score of each word of q in s summed, -1 where one
// is missing: what ranks All's groups against each other, a session found
// by its whole name before files that hold its letters strewn.
func wordsScore(q, s string) int {
	sum := 0

	for _, w := range strings.Fields(q) {
		sc := fuzzy(w, s)
		if sc < 0 {
			return -1
		}

		sum += sc
	}

	return sum
}

// itemQuery is a picker's query: words starting with @ or ! must appear
// verbatim in an item's search text, the rest match fuzzily, and so does all
// of it where an item has only its label.
type itemQuery struct{ all, rest, tokens string }

func newItemQuery(q string) itemQuery {
	var rest, tokens []string

	for _, w := range strings.Fields(q) {
		if len(w) > 1 && (w[0] == '@' || w[0] == '!') {
			tokens = append(tokens, strings.ToLower(w))
		} else {
			rest = append(rest, w)
		}
	}

	return itemQuery{q, strings.Join(rest, " "), strings.Join(tokens, " ")}
}

// score is how well it matches q, -1 for not at all.
func (q *itemQuery) score(it *item) int {
	if it.search == "" {
		return fuzzy(q.all, it.label)
	}

	if q.tokens != "" {
		lower := strings.ToLower(it.search)
		for w := range strings.SplitSeq(q.tokens, " ") {
			if !strings.Contains(lower, w) {
				return -1
			}
		}
	}

	return fuzzy(q.rest, it.search)
}

// fuzzyHit is a row a query matched, in a number that sorts as the rows do:
// the best score first, a tie as they are listed. From the top it holds the
// score upside down, the row and where the match ends.
type fuzzyHit uint64

const (
	hitEndBits = 14 // a path is 4096 bytes at most
	hitRowBits = 24
	hitScores  = 1 << (64 - hitRowBits - hitEndBits) // some 19 000 letters matched
)

// hitOf packs a hit; one past what fits has no end, and is matched whole
// again.
func hitOf(score, row, end int) fuzzyHit {
	if score >= hitScores || end >= 1<<hitEndBits {
		score, end = min(score, hitScores-1), 0
	}

	return fuzzyHit((hitScores-1-score)<<hitRowBits|row)<<hitEndBits | fuzzyHit(end) //nolint:gosec // none is negative
}

func (h fuzzyHit) score() int { return hitScores - 1 - int(h>>(hitRowBits+hitEndBits)) } //nolint:gosec // as hitOf packed it
func (h fuzzyHit) row() int   { return int(h >> hitEndBits & (1<<hitRowBits - 1)) }      //nolint:gosec // as hitOf packed it
func (h fuzzyHit) end() int   { return int(h & (1<<hitEndBits - 1)) }                    //nolint:gosec // as hitOf packed it

// hitList is the rows a query matched, put in order only as far as they are
// looked at: a query's first letters match most of a worktree, and a screen
// shows a few dozen.
type hitList struct {
	hits   []fuzzyHit
	sorted int // how many of the first are in order
}

// first is the n best hits in order, all where there are fewer.
func (l *hitList) first(n int) []fuzzyHit {
	n = min(n, len(l.hits))

	switch {
	case n <= l.sorted:
	case l.sorted == 0 && n < len(l.hits)/8:
		sortFirst(l.hits, n)
		l.sorted = n

	default:
		slices.Sort(l.hits)
		l.sorted = len(l.hits)
	}

	return l.hits[:n]
}

// sortFirst puts the n least of hits first, in order. It halves the part that
// holds them, as quicksort does, and leaves the rest as it falls.
func sortFirst(hits []fuzzyHit, n int) {
	part := hits
	for len(part) > 4*n {
		a, b, c := part[0], part[len(part)/2], part[len(part)-1]
		pivot := max(min(a, b), min(max(a, b), c))

		k := 0

		for i, h := range part {
			if h <= pivot {
				part[i], part[k] = part[k], h
				k++
			}
		}

		if k < n || k == len(part) { // a pivot this near an end is rare
			break
		}

		part = part[:k]
	}

	slices.Sort(part)
}

// pathList is a worktree's files in a picker. Each is an item only on the
// rows that show it: a listing has tens of thousands.
type pathList struct {
	paths  []string // the recent ones first
	recent int
	groups [2]string // the headings of the recent ones and of the rest
	run    func(m *Model) tea.Cmd

	folded map[int]string // foldedText of the paths it changes
	long   bool           // one is so long that a short query scores it below 0, which is no match, and a longer one does not
	read   bool           // folded and long are filled in

	// found is what the query matched, and before it the shorter ones typed on
	// the way: one more letter only narrows the last, and one taken back is
	// the one before. keep bounds the hits they hold.
	found []pathHits
	spare []fuzzyHit
}

// pathHits is the files a query matched.
type pathHits struct {
	hitList

	query *fuzzyQuery
}

// item is file i's row.
func (l *pathList) item(i int) item {
	return item{label: l.paths[i], file: l.paths[i], group: l.groups[b2i(i >= l.recent)], run: l.run}
}

// match is the files q matches.
func (l *pathList) match(q string) *hitList {
	l.fold()

	f := queryOf(q)

	for n := len(l.found); n > 0; n-- {
		last := &l.found[n-1]
		if last.query.text == f.text {
			return &last.hitList
		}

		if !l.long && strings.HasPrefix(f.letters, last.query.letters) {
			break
		}

		l.spare, l.found = last.hits[:0], l.found[:n-1]
	}

	hits, path := l.spare, make([]taken, len(f.takes))
	l.spare = nil

	try := func(i int) { // f on all of file i
		if score, _, end := f.match(l.text(i), len(l.paths[i]), path); score >= 0 {
			hits = append(hits, hitOf(score, i, end))
		}
	}

	if n := len(l.found); n > 0 {
		from := &l.found[n-1]
		hits = slices.Grow(hits, len(from.hits))
		goesOn := strings.HasPrefix(f.text, from.query.text) // letters typed at the end: they go on where a match ended

		for _, h := range from.hits {
			if !goesOn || h.end() == 0 {
				try(h.row())
				continue
			}

			if score, end := f.more(l.text(h.row()), h.end(), len(from.query.takes)); score >= 0 {
				hits = append(hits, hitOf(h.score()+score, h.row(), end))
			}
		}
	} else {
		hits = slices.Grow(hits, len(l.paths))
		for i := range l.paths {
			try(i)
		}
	}

	if cap(hits) > 2*len(hits)+64 { // the room goes to the next query
		l.spare, hits = hits[:0], slices.Clone(hits)
	}

	l.found = append(l.found, pathHits{hitList{hits: hits}, f})
	l.keep()

	return &l.found[len(l.found)-1].hitList
}

// text is file i for match.
func (l *pathList) text(i int) string {
	if len(l.folded) > 0 {
		if t, ok := l.folded[i]; ok {
			return t
		}
	}

	return l.paths[i]
}

// keep drops the shortest queries' hits over four times the files there are.
func (l *pathList) keep() {
	n := 0
	for _, f := range l.found {
		n += len(f.hits)
	}

	for len(l.found) > 1 && n > 4*len(l.paths) {
		n -= len(l.found[0].hits)
		l.found = slices.Delete(l.found, 0, 1)
	}
}

// fold finds the paths match reads lowered, and whether one is long.
func (l *pathList) fold() {
	if l.read {
		return
	}

	l.read = true

	for i, p := range l.paths {
		l.long = l.long || len(p) > 1000 // what one letter scores at least

		if t := foldedText(p); t != p {
			if l.folded == nil {
				l.folded = map[int]string{}
			}

			l.folded[i] = t
		}
	}
}
