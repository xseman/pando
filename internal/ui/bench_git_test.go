package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xseman/pando/internal/git"
)

// BenchmarkGitSeen is a refresh that found what the one before did, 400
// changed files in it, as nearly every one does.
func BenchmarkGitSeen(b *testing.B) {
	m := benchModel(b)

	read := func() gitMsg {
		st := git.Status{Branch: "main"}
		for i := range 400 {
			st.Changes = append(st.Changes, git.Entry{Path: fmt.Sprintf("src/pkg%d/file%d.go", i/20, i), Letter: 'M'})
			st.Ignored = append(st.Ignored, fmt.Sprintf("logs/%d.log", i))
		}

		return gitMsg{ws: m.ws, repos: []string{m.ws}, status: map[string]git.Status{m.ws: st}, index: map[string]string{m.ws: "1"}, deco: git.Decorations(m.ws, st)}
	}
	m.Update(read())

	msg := read()

	b.ReportAllocs()

	for b.Loop() {
		m.Update(msg)
	}
}

// BenchmarkSearch is a query with more matches than one search takes, and
// the reading of one of ripgrep's lines.
func BenchmarkSearch(b *testing.B) {
	root := b.TempDir()

	for i := range 100 {
		text := strings.Repeat("a line of text\n\treturn handler(ctx, request)\n", 50)
		if err := os.WriteFile(filepath.Join(root, fmt.Sprintf("f%d.go", i)), []byte(text), 0o600); err != nil {
			b.Fatal(err)
		}
	}

	b.Run("run", func(b *testing.B) {
		b.ReportAllocs()

		for b.Loop() {
			_, truncated, err := runSearch(context.Background(), root, searchOpts{query: "handler"}, "rg", func([]searchFile) {})
			if err != nil || !truncated {
				b.Fatal(truncated, err)
			}
		}
	})
	b.Run("line", func(b *testing.B) {
		line := []byte(`{"type":"match","data":{"path":{"text":"./src/handler.go"},"lines":{"text":"\treturn \"handler\" // of a request\n"},` +
			`"line_number":120,"absolute_offset":4096,"submatches":[{"match":{"text":"handler"},"start":9,"end":16}]}}`)

		b.ReportAllocs()

		for b.Loop() {
			if _, ln, ok := parseSearchLine("rg", line, nil); !ok || ln.line != 120 {
				b.Fatal(ln)
			}
		}
	})
}
