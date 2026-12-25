package git

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// benchRepo is a repository of 1000 files, 30 commits and 20 branches: 60
// files changed, 20 staged, 10 both and 40 untracked, with an ignored
// node_modules.
func benchRepo(b *testing.B) string {
	b.Helper()

	root := repo(b)
	name := func(i int) string { return filepath.Join(root, fmt.Sprintf("src/pkg%02d/file%04d.go", i/25, i)) }
	text := func(i int) string {
		return strings.Repeat(fmt.Sprintf("func handler%d() error { return nil }\n", i), 40)
	}

	for i := range 1000 {
		mustWrite(b, name(i), text(i))
	}

	mustWrite(b, filepath.Join(root, ".gitignore"), "node_modules/\n*.log\n")
	mustWrite(b, filepath.Join(root, "node_modules", "x", "index.js"), "x\n")
	mustGit(b, root, "add", "-A")
	mustGit(b, root, "commit", "-qm", "first")

	for i := range 30 {
		mustWrite(b, name(0), text(5000+i))
		mustGit(b, root, "commit", "-qam", fmt.Sprint("change ", i))

		if i < 20 {
			mustGit(b, root, "branch", fmt.Sprint("topic/", i))
		}
	}

	for i := range 30 {
		mustWrite(b, name(100+i), "staged\n"+text(i))
	}

	mustGit(b, root, "add", "-A")

	for i := range 70 {
		mustWrite(b, name(120+i), text(120+i)+"changed\n")
	}

	for i := range 40 {
		mustWrite(b, filepath.Join(root, "new", fmt.Sprint("n", i)), text(i))
	}

	return root
}

// BenchmarkRefresh is what one refresh of the TUI asks git: the first one,
// which looks for the repositories too, and every one after.
func BenchmarkRefresh(b *testing.B) {
	root := benchRepo(b)

	read := func(b *testing.B, r string) {
		b.Helper()

		st, err := Stat(r)
		must(b, "stat", err)

		if d := Decorations(r, st); IndexStamp(r) == "" || len(st.Changes) != 110 || d[filepath.Join(r, "new")] != '*' {
			b.Fatalf("status: %d changes", len(st.Changes))
		}
	}

	b.Run("first", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			for _, r := range Discover(root) {
				read(b, r)
			}
		}
	})
	b.Run("next", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			read(b, root)
		}
	})
}

// BenchmarkParseStatus is a status of 5000 paths, a rename among every ten,
// and the letters Files shows for them.
func BenchmarkParseStatus(b *testing.B) {
	var raw strings.Builder

	raw.WriteString("## topic/one...origin/topic/one [ahead 2, behind 1]\x00")

	for i := range 5000 {
		path := fmt.Sprintf("src/pkg%02d/mod%d/file%04d.go", i/50, i%5, i)

		switch i % 10 {
		case 0:
			raw.WriteString("R  " + path + "\x00old/" + path + "\x00")
		case 1, 2, 3:
			raw.WriteString("?? " + path + "\x00")
		case 4:
			raw.WriteString("!! " + path + "\x00")
		default:
			raw.WriteString(" M " + path + "\x00")
		}
	}

	b.Run("parse", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			parseStatus(raw.String())
		}
	})
	b.Run("decorations", func(b *testing.B) {
		st := parseStatus(raw.String())

		b.ReportAllocs()

		for b.Loop() {
			Decorations("/home/me/project", st)
		}
	})
}

// BenchmarkSplitPatches is `git diff` of 300 files with 200 lines each.
func BenchmarkSplitPatches(b *testing.B) {
	var out strings.Builder

	for i := range 300 {
		fmt.Fprintf(&out, "diff --git a/src/f%d.go b/src/f%d.go\nindex 1..2 100644\n--- a/src/f%d.go\n+++ b/src/f%d.go\n@@ -1,200 +1,200 @@\n", i, i, i, i)
		out.WriteString(strings.Repeat(" \treturn handler(ctx, request)\n", 198) + "-old\n+new\n")
	}

	b.ReportAllocs()

	for b.Loop() {
		if len(splitPatches(out.String())) != 300 {
			b.Fatal("not 300 files")
		}
	}
}

// BenchmarkUncommitted is every change of the repository in one tab.
func BenchmarkUncommitted(b *testing.B) {
	root := benchRepo(b)

	st, err := Stat(root)
	must(b, "stat", err)
	b.ReportAllocs()

	for b.Loop() {
		ps, err := Uncommitted(root, st, true)
		must(b, "uncommitted", err)

		if len(ps) != 140 {
			b.Fatalf("%d patches", len(ps))
		}
	}
}

// BenchmarkStageLine stages one line of a file and unstages it again.
func BenchmarkStageLine(b *testing.B) {
	root := benchRepo(b)
	path := "src/pkg06/file0160.go"

	b.ReportAllocs()

	for b.Loop() {
		must(b, "stage", ApplyLines(root, Entry{Path: path, Letter: 'M'}, StageLines, nil, map[int]bool{41: true}))
		must(b, "unstage", ApplyLines(root, Entry{Path: path, Letter: 'M', Staged: true}, UnstageLines, nil, map[int]bool{41: true}))
	}
}

// BenchmarkHistory is a file's revisions, the commit list and the branch
// picker.
func BenchmarkHistory(b *testing.B) {
	root := benchRepo(b)

	b.Run("revisions", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			if revs, err := Revisions(root, "src/pkg00/file0000.go"); err != nil || len(revs) != 31 {
				b.Fatalf("%d revisions, %v", len(revs), err)
			}
		}
	})
	b.Run("log", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			if l, err := ReadLog(root); err != nil || len(l.Rest) != 31 {
				b.Fatalf("log: %+v, %v", l, err)
			}
		}
	})
	b.Run("refs", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			if refs, err := Refs(root); err != nil || len(refs) != 21 {
				b.Fatalf("%d refs, %v", len(refs), err)
			}
		}
	})
}

// BenchmarkListFiles is quick open's list of files.
func BenchmarkListFiles(b *testing.B) {
	root := benchRepo(b)

	b.ReportAllocs()

	for b.Loop() {
		if fs := ListFiles(root, 20000); len(fs) != 1041 {
			b.Fatalf("%d files", len(fs))
		}
	}
}
