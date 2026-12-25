package ui

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/git"
)

// What Files, Changes and Search cost, a message and the frame after it, over
// lists from a screenful to far more than one.

// treeAct is something a user or git does over a list, and back again, so
// that it can be repeated.
type treeAct struct {
	name string
	do   func(m *Model, i int)
}

func keysAct(name, there, back string) treeAct {
	return treeAct{name, func(m *Model, i int) { press(m, ifElse(i%2 == 0, there, back)) }}
}

// scrollActs are what every list answers to.
var scrollActs = []treeAct{
	keysAct("key", "down", "up"),
	keysAct("page", "pgdown", "pgup"),
	{"wheel", func(m *Model, i int) {
		m.Update(tea.MouseWheelMsg{X: 5, Y: 30, Button: ifElse(i/20%2 == 0, tea.MouseWheelDown, tea.MouseWheelUp)})
	}},
	{"hover", func(m *Model, i int) { m.Update(tea.MouseMotionMsg{X: 4 + i%30, Y: 8 + i%40}) }},
}

// benchTree runs acts over a list of each size: open makes its data, and what
// it returns a model showing it.
func benchTree(b *testing.B, sizes []int, open func(n int) func() *Model, acts ...treeAct) {
	b.Helper()

	for _, n := range sizes {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			model := open(n)

			for _, act := range acts {
				b.Run(act.name, func(b *testing.B) {
					m := model()

					for i := range 2 { // a first time costs what one in a row of them does not
						act.do(m, i)
						_ = m.View()
					}

					b.ReportAllocs()

					for i := 0; b.Loop(); i++ {
						act.do(m, i)
						_ = m.View()
					}
				})
			}
		})
	}
}

// atRest makes dir a folder that has not changed for a while, not one just
// filled.
func atRest(tb testing.TB, dir string) {
	tb.Helper()

	if err := os.Chtimes(dir, time.Time{}, time.Now().Add(-time.Hour)); err != nil {
		tb.Fatal(err)
	}
}

// filesModel shows Files over n entries, all of them unfolded.
func filesModel(tb testing.TB, n int) func() *Model {
	tb.Helper()

	root, perDir := tb.TempDir(), min(100, n/5)

	for i := range n / perDir {
		dir := filepath.Join(root, fmt.Sprintf("Pkg%02d", i/40), fmt.Sprintf("sub%02d", i%40))
		mustMkdir(tb, dir)

		for f := range perDir - 1 {
			mustWrite(tb, filepath.Join(dir, fmt.Sprintf("File%03d.go", f)), "")
		}

		atRest(tb, dir)
	}

	return func() *Model {
		m := testModelSized(tb, 220, 55)
		m.ws = root
		m.ex.setRoot(m, root)

		for range 2 {
			for _, node := range m.ex.nodes {
				m.ex.expanded[node.path] = node.dir
			}

			m.ex.rebuild(m)
		}

		m.focus, m.ex.l.sel = onSide, min(len(m.ex.nodes), 5000)/2
		m.ex.snap(m)

		return m
	}
}

func BenchmarkFiles(b *testing.B) {
	first := func(m *Model) string { return filepath.Join(m.ws, "Pkg00", "sub00") }
	sel := func(m *Model, path string) {
		m.ex.l.sel = slices.IndexFunc(m.ex.nodes, func(n exNode) bool { return n.path == path })
		m.ex.snap(m)
	}

	benchTree(b, []int{50, 5000, 100000}, func(n int) func() *Model { return filesModel(b, n) }, slices.Concat(scrollActs, []treeAct{
		{"fold", func(m *Model, _ int) {
			sel(m, first(m))
			press(m, "enter")
			_ = m.View()
			press(m, "enter")
		}},
		{"tick", func(m *Model, _ int) { m.Update(tickMsg{}) }},
		{"created", func(m *Model, i int) { // a file comes and goes in a folder on show
			path := filepath.Join(first(m), "new.go")
			if i%2 == 0 {
				_ = os.WriteFile(path, nil, 0o600)
			} else {
				_ = os.Remove(path)
			}

			m.Update(tickMsg{})
		}},
		{"drag", func(m *Model, i int) {
			if m.drag == nil {
				m.drag = &drag{kind: dragOpen, tab: "x"}
			}

			m.Update(tea.MouseMotionMsg{X: 4 + i%30, Y: 8 + i%40, Button: tea.MouseLeft})
		}},
	})...)
}

// BenchmarkFilesFilter types a letter into Files' filter over 20 000 files
// and takes it back.
func BenchmarkFilesFilter(b *testing.B) {
	m := filesModel(b, 50)()
	m.Update(indexMsg{ws: m.ws, files: benchFiles(20000)})
	press(m, "/", "w", "i", "d")

	b.ReportAllocs()

	for b.Loop() {
		press(m, "0")
		_ = m.View()
		m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
		_ = m.View()
	}
}

// statusOf is a refresh that finds n changed files over repos, the first of
// them staged when staged holds.
func statusOf(ws string, repos, n int, staged bool) gitMsg {
	msg := gitMsg{ws: ws, status: map[string]git.Status{}, index: map[string]string{}, deco: map[string]byte{}}

	for r := range repos {
		root := filepath.Join(ws, fmt.Sprint("repo", r))
		st := git.Status{Branch: "main", Upstream: "origin/main"}

		for i := range n / repos {
			e := git.Entry{Path: fmt.Sprintf("Pkg%02d/sub%02d/File%04d.go", i/400, i/10%40, i), Letter: 'M'}
			if e.Staged = staged && r+i == 0; e.Staged {
				st.Staged = append(st.Staged, e)
			} else {
				st.Changes = append(st.Changes, e)
			}
		}

		msg.repos, msg.status[root], msg.index[root] = append(msg.repos, root), st, strconv.FormatBool(staged)
		maps.Copy(msg.deco, git.Decorations(root, st))
	}

	return msg
}

// changesModel shows Changes with n changed files in repos repositories.
func changesModel(tb testing.TB, repos, n int) func() *Model {
	tb.Helper()

	return func() *Model {
		m := testModelSized(tb, 220, 55)
		m.side, m.focus = viewGit, onSide
		m.Update(statusOf(m.ws, repos, n, false))

		m.scm.sel = slices.IndexFunc(m.scm.rows, func(r scmRow) bool { return r.kind == rowFile })
		if n > 1000 { // among the first repository's files, off the top
			m.scm.sel = n / repos / 2
		}

		m.scm.snap(m, m.scm.sel)

		return m
	}
}

func BenchmarkChanges(b *testing.B) {
	var same, changed [2]gitMsg // each a refresh of its own, as git's are

	size := 0
	refresh := func(m *Model) {
		if k := m.scm.count(); k != size || same[0].ws != m.ws {
			size = k
			for i := range 2 {
				same[i], changed[i] = statusOf(m.ws, len(m.scm.repos), k, false), statusOf(m.ws, len(m.scm.repos), k, i == 0)
			}
		}
	}

	acts := slices.Concat(scrollActs, []treeAct{
		{"fold", func(m *Model, _ int) {
			i := slices.IndexFunc(m.scm.rows, func(r scmRow) bool { return r.kind == rowDir })
			m.scm.activate(m, &m.scm.rows[i], false)
		}},
		{"same", func(m *Model, i int) {
			refresh(m)
			m.Update(same[i%2])
		}},
		{"one", func(m *Model, i int) {
			refresh(m)
			m.Update(changed[i%2])
		}},
		{"stage", func(m *Model, i int) {
			refresh(m)
			press(m, "enter")
			_ = m.View()
			m.Update(scmMsg{root: m.scm.root()})
			_ = m.View()
			m.Update(changed[i%2])
		}},
		{"message", func(m *Model, i int) {
			if !m.scm.input.Focused() {
				press(m, "c")
			}

			if i%2 == 0 {
				press(m, "x")
			} else {
				m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			}
		}},
		{"filter", func(m *Model, i int) {
			if !m.filters[viewGit].on {
				press(m, "/", "f", "i")
			}

			if i%2 == 0 {
				press(m, "l")
			} else {
				m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			}
		}},
	})

	benchTree(b, []int{10, 5000}, func(n int) func() *Model { return changesModel(b, 1, n) }, acts...)
	b.Run("five", func(b *testing.B) {
		benchTree(b, []int{10, 5000}, func(n int) func() *Model { return changesModel(b, 5, n) }, acts...)
	})
}

// BenchmarkFilesRefresh is git's refresh with Files on show, nothing changed
// and one file staged.
func BenchmarkFilesRefresh(b *testing.B) {
	m := changesModel(b, 1, 5000)()
	m.side = viewFiles

	msgs := [2]gitMsg{statusOf(m.ws, 1, 5000, true), statusOf(m.ws, 1, 5000, false)}

	b.ReportAllocs()

	for i := 0; b.Loop(); i++ {
		m.Update(msgs[i%2])
		_ = m.View()
	}
}

// foundIn are n search hits, ten a file.
func foundIn(n int) []searchFile {
	var files []searchFile

	for i := range max(n/10, 1) {
		f := searchFile{path: fmt.Sprintf("Pkg%02d/sub%02d/File%04d.go", i/400, i/10%40, i), count: 10}
		for l := range 10 {
			f.lines = append(f.lines, searchLine{line: 7*l + 1, text: "\treturn handler(ctx, request) // " + strings.Repeat("and so on ", l), ranges: [][2]int{{8, 15}}})
		}

		files = append(files, f)
	}

	return files
}

// searchModel shows Search over n hits.
func searchModel(tb testing.TB, tree bool, n int) func() *Model {
	tb.Helper()

	return func() *Model {
		m := testModelSized(tb, 220, 55)
		m.side, m.focus = viewSearch, onSide
		m.sr.query.SetValue("handler")
		m.sr.tree, m.sr.ws = tree, m.ws
		m.Update(searchMsg{gen: m.sr.gen, files: foundIn(n)})
		m.sr.l.sel = n / 2
		m.sr.l.snap(m.bodyH(viewSearch) - m.sr.headH())

		return m
	}
}

func BenchmarkSearchView(b *testing.B) {
	var files []searchFile

	batch := func(m *Model, i int) { // two more files than the last one had
		if len(files) != len(m.sr.files) && len(files) != len(m.sr.files)+2 {
			files = foundIn(10 * len(m.sr.files))
		}

		m.Update(searchMsg{gen: m.sr.gen, files: slices.Clone(files[:len(files)-2*(i%2)]), partial: true})
	}

	acts := slices.Concat(scrollActs, []treeAct{
		{"fold", func(m *Model, _ int) {
			m.sr.l.sel = 1
			if !m.sr.tree {
				m.sr.l.sel = 0
			}

			press(m, "enter")
		}},
		{"batch", batch},
		{"hidden", func(m *Model, i int) {
			m.side = viewFiles
			batch(m, i)
		}},
	})

	benchTree(b, []int{20, 20000}, func(n int) func() *Model { return searchModel(b, false, n) }, acts...)
	b.Run("tree", func(b *testing.B) {
		benchTree(b, []int{20, 20000}, func(n int) func() *Model { return searchModel(b, true, n) }, acts...)
	})
}

// BenchmarkDirPicker walks and types in the folder picker over n folders.
func BenchmarkDirPicker(b *testing.B) {
	model := func(n int) func() *Model {
		dir := b.TempDir()

		for i := range n {
			mustMkdir(b, filepath.Join(dir, fmt.Sprintf("Folder%04d", i)))
		}

		atRest(b, dir)

		return func() *Model {
			m := testModelSized(b, 220, 55)
			m.modal = newDirPicker(m, "Add Project", "Add", dir, func(*Model, string) tea.Cmd { return nil })
			press(m, "down")

			return m
		}
	}

	benchTree(b, []int{50, 5000}, model, keysAct("key", "down", "up"), treeAct{"type", func(m *Model, i int) {
		f, _ := m.modal.form.(*dirForm)
		f.at = dirPath
		_ = f.in.Focus()

		if i%2 == 0 {
			press(m, "f")
		} else {
			m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
		}
	}})
}
