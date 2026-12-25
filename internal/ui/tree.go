package ui

import (
	"slices"
	"strings"
)

// ptree groups slash-separated relative paths by directory.
type ptree struct {
	path  string // the directory's, "" for the root
	dirs  []*ptree
	files []int // the paths directly in it, by their place in the list it was built from
	n     int   // how many files
}

// buildTree groups n paths, each directory's folders and files in the order
// of their names, case aside.
func buildTree(n int, at func(i int) string) *ptree {
	root := &ptree{}
	known := map[string]*ptree{"": root}

	var folder func(dir string) *ptree

	folder = func(dir string) *ptree {
		t := known[dir]
		if t == nil {
			t = &ptree{path: dir}
			known[dir] = t

			up := folder(dir[:max(strings.LastIndexByte(dir, '/'), 0)])
			up.dirs = append(up.dirs, t)
		}

		return t
	}

	in, of := root, make([]*ptree, n)
	for i := range n {
		p := at(i)
		if dir := p[:max(strings.LastIndexByte(p, '/'), 0)]; dir != in.path { // paths come a directory at a time
			in = folder(dir)
		}

		of[i] = in
		in.n++
	}

	files := make([]int, n)
	for i, t := range of {
		if t.files == nil {
			t.files, files = files[:0:t.n], files[t.n:]
		}

		t.files = append(t.files, i)
	}

	for _, t := range known {
		slices.SortStableFunc(t.dirs, func(a, b *ptree) int { return compareFold(t.name(a.path), t.name(b.path)) })
		slices.SortStableFunc(t.files, func(a, b int) int { return compareFold(t.name(at(a)), t.name(at(b))) })
	}

	return root
}

// name is how path p under t reads in t.
func (t *ptree) name(p string) string { return strings.TrimPrefix(p[len(t.path):], "/") }

// compact is the last of a chain of directories that hold nothing but one
// another, which show as one row ("src/pkg").
func (t *ptree) compact() *ptree {
	for len(t.files) == 0 && len(t.dirs) == 1 {
		t = t.dirs[0]
	}

	return t
}

// first is one of the paths under t.
func (t *ptree) first() int {
	for len(t.files) == 0 {
		t = t.dirs[0]
	}

	return t.files[0]
}

// sameSlice reports a and b to be one slice: a list that is only ever replaced
// whole, as a text's lines by an edit (buffer.go's splice), is the same one
// then, without a look at what is in it.
func sameSlice[E any](a, b []E) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

// compareFold is strings.Compare of a and b in lower case.
func compareFold(a, b string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		x, y := a[i], b[i]
		if x|y >= 0x80 { // lower case may be of another length
			return strings.Compare(strings.ToLower(a), strings.ToLower(b))
		}

		if x, y = lowerASCII(x), lowerASCII(y); x != y {
			return int(x) - int(y)
		}
	}

	return len(a) - len(b)
}

// outline is the rows of a tree by their parents: for each the nearest row
// above it that is less deep, -1 at the root. What a frame asks about the
// rows on screen it answers without a walk over the rest.
type outline []int32

// outlineOf is the outline of n rows depth(i) levels deep, in o's memory.
func outlineOf(o outline, n int, depth func(i int) int) outline {
	o = slices.Grow(o[:0], n)

	for i := range n {
		up := i - 1
		for d := depth(i); up >= 0 && depth(up) >= d; {
			up = int(o[up])
		}

		o = append(o, int32(up))
	}

	return o
}

// guide is activeGuide as far as rows top to top+h-1, and the rows pinned
// over them, need it.
func (o outline) guide(sel, top, h int, depth func(i int) int) guides {
	if sel < 0 || sel >= len(o) {
		return guides{}
	}

	act := sel
	if sel+1 == len(o) || int(o[sel+1]) != sel { // nothing under it: its parent
		act = int(o[sel])
	}

	if act < 0 {
		return guides{}
	}

	under := func(i int) bool {
		for i > act {
			i = int(o[i])
		}

		return i == act
	}

	end := act
	for i := max(top, act+1); i < min(top+h, len(o)) && under(i); i++ {
		end = i
	}

	return guides{act, end, depth(act)}
}

// level is the active guide's level on row i, -1 off its run.
func (g guides) level(i int) int {
	if i > g.act && i <= g.end {
		return g.lit
	}

	return -1
}

// guideRules are guides cut to the depth of a row, which a row need not make.
var guideRules = strings.Repeat("│ ", 32)

// appendGuides adds to segs the indent guides of a row depth levels deep, a │
// under each of its ancestors' chevrons in the whitespace color, the active
// one, at level lit, in indent_guide's; -1 for none on the row.
func appendGuides(segs []seg, depth, lit int) []seg {
	rule := func(n int) seg {
		if n*len("│ ") > len(guideRules) {
			return sg(strings.Repeat("│ ", n), fg(pal.whitespace))
		}

		return sg(guideRules[:n*len("│ ")], fg(pal.whitespace))
	}

	if lit < 0 {
		return append(segs, rule(depth))
	}

	return append(segs, rule(lit), sg("│ ", fg(pal.indentGuide)), rule(depth-lit-1))
}
