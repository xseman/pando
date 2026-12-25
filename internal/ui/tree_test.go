package ui

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/git"
)

// TestBuildTree: every path is in the folder it names, folders and files by
// name, case aside, whatever order the paths come in.
func TestBuildTree(t *testing.T) {
	paths := []string{"b.go", "src/ui/x.go", "Src2/a", "a/B", "a/a", "src/Y.go", "src/ui/deep/z", "a/b", "nested/", "A.go"}
	want := "[a/ a/a a/B a/b nested/ nested/ src/ src/ui/ src/ui/deep/ src/ui/deep/z src/ui/x.go src/Y.go Src2/ Src2/a A.go b.go]"

	var got []string

	var walk func(d *ptree)

	walk = func(d *ptree) {
		for _, c := range d.dirs {
			got = append(got, c.path+"/")
			walk(c)
		}

		for _, i := range d.files {
			got = append(got, paths[i])
		}
	}
	walk(buildTree(len(paths), func(i int) string { return paths[i] }))

	if fmt.Sprint(got) != want {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

// TestCompareFold: the order is that of the names in lower case, also where
// lower case is of another length.
func TestCompareFold(t *testing.T) {
	names := []string{"", "a", "A", "ab", "Ab", "aB.go", "_x", "Zed", "zed", "ľ", "Ľ", "ß", "İx", "ix", "K", "k", "日本", "a日", "A日"}
	for _, a := range names {
		for _, b := range names {
			if got, want := compareFold(a, b), strings.Compare(strings.ToLower(a), strings.ToLower(b)); cmp.Compare(got, 0) != want {
				t.Errorf("%q and %q: %d, want %d", a, b, got, want)
			}
		}
	}
}

// TestOutlineGuide: the guide found from the rows' parents lights what
// activeGuide does on every row of the window.
func TestOutlineGuide(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 8))

	for range 2000 {
		depths := make([]int, 1+rng.IntN(30))
		for i := 1; i < len(depths); i++ {
			depths[i] = rng.IntN(depths[i-1] + 2)
		}

		depth := func(i int) int { return depths[i] }
		o := outlineOf(nil, len(depths), depth)
		sel, top, h := rng.IntN(len(depths)+1)-1, rng.IntN(len(depths)), 1+rng.IntN(12)
		got, want := o.guide(sel, top, h, depth), activeGuide(len(depths), sel, depth)

		for i := top; i < min(top+h, len(depths)); i++ {
			if got.level(i) != want.level(i) {
				t.Fatalf("depths %v, selected %d, window %d+%d: row %d is lit at %d, want %d", depths, sel, top, h, i, got.level(i), want.level(i))
			}
		}
	}
}

// TestFilterNarrows: a filter typed and taken back a letter at a time finds
// what a search of the whole index does.
func TestFilterNarrows(t *testing.T) {
	m := testModel(t)
	rng := rand.New(rand.NewPCG(2, 4))

	const letters = "ab./-AB"

	word := func(n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = letters[rng.IntN(len(letters))]
		}

		return string(b)
	}

	files := make([]string, 5000)
	for i := range files {
		files[i] = path.Clean("x" + word(1+rng.IntN(9)))
	}

	m.index.ws, m.index.files = m.ex.root, files
	q := ""

	for i := range 600 {
		switch r := rng.IntN(10); {
		case r < 6 && len(q) < 6:
			q += word(1)
		case r < 9:
			q = q[:max(len(q)-1, 0)]
		default:
			m.st.Settings.Hidden = !m.st.Settings.Hidden
		}

		if q == "" {
			m.ex.found = nil
			continue
		}

		m.ex.found = m.ex.filtered(m, q)
		fresh := (&explorer{root: m.ex.root}).filtered(m, q)

		if !slices.Equal(m.ex.found.paths, fresh.paths) {
			t.Fatalf("step %d, %q: %d found, %d in the whole index", i, q, len(m.ex.found.paths), len(fresh.paths))
		}
	}
}

// TestSectionNarrows: a section's tree under a filter typed and taken back is
// of what the filter finds in its files, also once git told of others.
func TestSectionNarrows(t *testing.T) {
	entries := func(names ...string) (out []git.Entry) {
		for _, n := range names {
			out = append(out, git.Entry{Path: n})
		}

		return out
	}
	was, now := entries("a/ab.go", "a/b.go", "c.go"), entries("ab.go", "d/b.go")

	var tree *scmTree

	for _, c := range []struct {
		all []git.Entry
		q   string
	}{{was, ""}, {was, "a"}, {was, "ab"}, {was, "a"}, {was, "b"}, {was, ""}, {was, "ab"}, {now, "a"}, {now, "b"}, {now, ""}} {
		tree = tree.at(c.all, c.q)

		if want := found(c.q, c.all); !slices.Equal(tree.entries, want) || tree.tree.path != "" || len(want) != countFiles(tree.tree) {
			t.Fatalf("%q: %v, want %v", c.q, tree.entries, want)
		}
	}
}

func countFiles(t *ptree) int {
	n := len(t.files)
	for _, d := range t.dirs {
		n += countFiles(d)
	}

	return n
}

// TestExplorerKeepsFolders: a refresh reads a folder again once its time
// moved, and one changed so recently that its time may not move again.
func TestExplorerKeepsFolders(t *testing.T) {
	m := testModel(t)
	names := func() string {
		m.ex.rebuild(m)

		var out []string
		for _, n := range m.ex.nodes {
			out = append(out, n.name)
		}

		return strings.Join(out, " ")
	}
	long := time.Now().Add(-time.Hour)
	touch := func(at time.Time) {
		if err := os.Chtimes(m.ws, at, at); err != nil {
			t.Fatal(err)
		}
	}

	touch(long)

	if got := names(); got != "src README.md" {
		t.Fatalf("shows %q", got)
	}

	mustWrite(t, filepath.Join(m.ws, "new.go"), "")

	if got := names(); got != "src new.go README.md" {
		t.Fatalf("a file created: shows %q", got)
	}

	mustWrite(t, filepath.Join(m.ws, "newer.go"), "")
	touch(m.ex.read[m.ws].mod) // the same time again, as a file system with coarse ones keeps

	if got := names(); got != "src new.go newer.go README.md" {
		t.Fatalf("another within the grain of the time: shows %q", got)
	}

	touch(long)
	names()

	if kept := m.ex.read[m.ws]; names() == "" || m.ex.read[m.ws] != kept {
		t.Fatal("a folder that did not change was read again")
	}

	m.st.Settings.Hidden = true

	if got := names(); got != "src .env new.go newer.go README.md" {
		t.Fatalf("with the hidden files: shows %q", got)
	}
}

// TestPanelRowsFit: a row of the side panel is as wide as the panel and safe
// for a terminal that measures by wcwidth, whatever a name is made of.
func TestPanelRowsFit(t *testing.T) {
	for _, name := range []string{"⚠️ fix 👍🏽 x", "a\tb", "1️⃣ 2️⃣ 3️⃣ 4️⃣ 5️⃣ 6️⃣ 7️⃣ 8️⃣ 9️⃣ and on and on and on"} {
		for _, v := range []view{viewAgents, viewFiles, viewGit, viewSearch} {
			t.Run(viewTitles[v]+"/"+name, func(t *testing.T) {
				m := testModelSized(t, 120, 30)
				m.sessions[0].Agent, m.sessions[0].Name = "codex", name
				mustWrite(t, filepath.Join(m.ws, name+".go"), "")
				m.ex.rebuild(m)
				m.Update(gitMsg{ws: m.ws, repos: []string{m.ws}, status: map[string]git.Status{m.ws: {Branch: "main", Changes: []git.Entry{{Path: name + ".go", Letter: 'M'}}}}})
				m.showView(v)
				m.Update(searchMsg{gen: m.sr.gen, files: []searchFile{{path: name + ".go", count: 1, lines: []searchLine{{line: 1, text: name}}}}})

				for _, m.graphemes = range []bool{true, false} {
					m.forgetRows()

					for i, l := range strings.Split(m.View().Content, "\n") {
						if w := ansi.StringWidth(l); m.graphemes && w != m.w {
							t.Errorf("line %d is %d cells of %d: %q", i, w, m.w, ansi.Strip(l))
						}

						if !m.graphemes && wcSafe(l) != l {
							t.Errorf("line %d is a cell off by wcwidth: %q", i, l)
						}
					}
				}
			})
		}
	}
}
