package ui

import (
	"strings"
	"unicode/utf8"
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

	// An ASCII s is lowered a byte at a time as it is read, not copied: quick
	// open matches every path of a worktree on every key.
	p, ls := fuzzyPattern(pattern), s

	if !isASCII(s) {
		ls = strings.ToLower(s)
	}

	upper := p[0] // p[0] as a capital too: IndexByte looks for each a word at a time
	if 'a' <= upper && upper <= 'z' {
		upper -= 'a' - 'A'
	}

	index := func(from int) int { // the next byte from from that is p[0], any case
		i := strings.IndexByte(ls[from:], p[0])
		if upper != p[0] {
			if j := strings.IndexByte(ls[from:], upper); j >= 0 && (i < 0 || j < i) {
				i = j
			}
		}

		if i < 0 {
			return -1
		}

		return from + i
	}

	best, from = -1, -1
	// ponytail: greedy match from every occurrence of the first rune, O(n·m); fine for paths.
	for start := index(0); start >= 0; {
		score, pi, prev, gap := 0, 0, -2, false
		for i := start; i < len(ls) && pi < len(p); i++ {
			if lowerASCII(ls[i]) != p[pi] {
				continue
			}

			// A separator the pattern skipped still joins its letters where the
			// name has one between them: store.go ranks the file of that name.
			score += 10
			if i == prev+1 || gap && i == prev+2 && isFuzzySep(ls[i-1]) {
				score += 15
			}

			if i == 0 || isFuzzySep(ls[i-1]) {
				score += 10
			}

			next := skipFuzzySeps(p, pi+1)
			prev, pi, gap = i, next, next > pi+1
		}

		if pi < len(p) {
			break // later starts cannot match either
		}

		if sc := score*100 - len(s); sc > best {
			best, from = sc, start
		}

		start = index(start + 1)
	}

	return best, from
}

// fuzzySeps are the bytes that split a name into words: super.dental,
// super-dental, super_dental, super/dental and super dental are one name.
const fuzzySeps = "/_-. "

// isFuzzySep reports whether c is one of fuzzySeps.
func isFuzzySep(c byte) bool {
	return c == '/' || c == '_' || c == '-' || c == '.' || c == ' '
}

// fuzzyPattern is pattern lowered, without the separators at its ends,
// unless it is nothing else.
func fuzzyPattern(pattern string) string {
	p := strings.ToLower(pattern)
	if !isFuzzySep(p[0]) && !isFuzzySep(p[len(p)-1]) { // the usual query: Trim builds its set on every call
		return p
	}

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

// isASCII reports whether s is all ASCII, eight bytes at a time: quick open
// asks it of every path for each key.
func isASCII(s string) bool {
	i := 0
	for ; i+8 <= len(s); i += 8 { // the compiler loads these as one word
		w := uint64(s[i]) | uint64(s[i+1])<<8 | uint64(s[i+2])<<16 | uint64(s[i+3])<<24 |
			uint64(s[i+4])<<32 | uint64(s[i+5])<<40 | uint64(s[i+6])<<48 | uint64(s[i+7])<<56
		if w&0x8080808080808080 != 0 {
			return false
		}
	}

	for ; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}

	return true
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
	_, at := fuzzyFrom(pattern, s)
	if at < 0 || len(strings.ToLower(s)) != len(s) {
		return nil
	}

	var out []int

	p, ls := fuzzyPattern(pattern), strings.ToLower(s)
	for i, pi := at, 0; i < len(ls) && pi < len(p); i++ {
		if ls[i] == p[pi] {
			if s[i] >= utf8.RuneSelf { // a byte inside a rune
				return nil
			}

			out, pi = append(out, i), skipFuzzySeps(p, pi+1)
		}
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
