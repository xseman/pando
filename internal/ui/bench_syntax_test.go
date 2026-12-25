package ui

import (
	"embed"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

//go:embed testdata/syntax
var syntaxSamples embed.FS

// syntaxLangs are the languages the highlighting benchmarks and tests cover,
// by file extension; testdata/syntax has a sample of each.
var syntaxLangs = []string{"go", "ts", "tsx", "py", "rs", "css", "html", "json", "yaml", "md", "sh"}

// sampleText is n lines of language lang, its sample over and over.
func sampleText(tb testing.TB, lang string, n int) string {
	tb.Helper()

	b, err := syntaxSamples.ReadFile("testdata/syntax/sample." + lang + ".txt")
	if err != nil {
		tb.Fatal(err)
	}

	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	out := make([]string, n)

	for i := range out {
		out[i] = lines[i%len(lines)]
	}

	return strings.Join(out, "\n") + "\n"
}

// BenchmarkOpen reads and highlights a file, and shows it.
func BenchmarkOpen(b *testing.B) {
	for _, lang := range syntaxLangs {
		for _, n := range []int{200, 4900} {
			b.Run(fmt.Sprintf("%s/%d", lang, n), func(b *testing.B) {
				text := sampleText(b, lang, n)

				b.ReportAllocs()

				for b.Loop() {
					render(pvFile, "sample."+lang, text, true)
				}
			})
		}
	}
}

// typePlaces are the places in a Go file of 4900 lines a highlighter tells
// apart.
var typePlaces = []struct {
	name string
	line int    // near it
	in   string // the line to type into, at its end when ""
	at   string
}{
	{"first", 0, "// Package store", ""},
	{"middle", 2400, "\to, ok :=", ""},
	{"last", 4899, "", ""},
	{"string", 2400, "errors.New(\"line", "line"},
	{"comment", 2400, "// totals", "totals"},
	{"blockComment", 2400, "changed; a", "a correction"},
	{"rawString", 2400, "FROM orders", "orders"},
}

// eachPlace runs f as a benchmark in each of typePlaces, the cursor there.
func eachPlace(b *testing.B, f func(b *testing.B, m *Model)) {
	b.Helper()

	for _, c := range typePlaces {
		b.Run(c.name, func(b *testing.B) {
			text := sampleText(b, "go", 4900)
			m, _ := editorModel(b, "sample.go", text)
			drainInputs(m)

			lines := strings.Split(text, "\n")

			line := c.line
			for !strings.Contains(lines[line], strings.TrimSpace(c.in)) {
				line++
			}

			m.pv.cur = pos{line, len(expandTabs(lines[line]))}
			if c.at != "" {
				m.pv.cur.col = strings.Index(expandTabs(lines[line]), c.at) + 1
			}

			b.ReportAllocs()
			f(b, m)
		})
	}
}

// BenchmarkTypeAt types a letter and deletes it, each drawn.
func BenchmarkTypeAt(b *testing.B) {
	eachPlace(b, func(b *testing.B, m *Model) {
		b.Helper()

		for b.Loop() {
			m.Update(keyMsg("x"))
			_ = m.View()
			m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace})
			_ = m.View()
		}
	})
}

// BenchmarkTypeSlowly types a letter and deletes it with a pause after each, in
// which a language server is asked for suggestions and has none, each drawn.
func BenchmarkTypeSlowly(b *testing.B) {
	eachPlace(b, func(b *testing.B, m *Model) {
		b.Helper()

		for b.Loop() {
			for _, key := range []tea.Msg{keyMsg("x"), tea.KeyPressMsg{Code: tea.KeyBackspace}} {
				m.Update(key)
				_ = m.View()
				m.Update(compTickMsg{m.pv.comp.seq})
				_ = m.View()
				m.Update(compMsg{seq: m.pv.comp.seq})
				_ = m.View()
			}
		}
	})
}

// BenchmarkRecolor is the part of BenchmarkTypeAt that colors the text again.
func BenchmarkRecolor(b *testing.B) {
	eachPlace(b, func(b *testing.B, m *Model) {
		b.Helper()

		p := &m.pv
		line, at := p.rawPos(p.cur).line, p.rawPos(p.cur).col
		was := p.buf.lines[line]
		typed := slices.Insert(slices.Clone(was), at, 'x')

		for b.Loop() {
			p.buf.lines[line] = typed
			p.refresh(line, line+1, line+1)
			p.buf.lines[line] = was
			p.refresh(line, line+1, line+1)
		}
	})
}

// BenchmarkPaste pastes 200 lines into the middle of a Go file of 4000 and
// undoes it, each drawn.
func BenchmarkPaste(b *testing.B) {
	m, _ := editorModel(b, "sample.go", sampleText(b, "go", 4000))
	drainInputs(m)

	m.pv.cur = pos{2000, 0}
	text := sampleText(b, "go", 200)

	b.ReportAllocs()

	for b.Loop() {
		m.Update(tea.PasteMsg{Content: text})
		_ = m.View()
		m.Update(keyMsg("ctrl+z"))
		_ = m.View()
	}
}

// sampleGoDiff changes each tenth line of a Go file of n lines, whole.
func sampleGoDiff(tb testing.TB, n int) string {
	tb.Helper()

	var b strings.Builder

	fmt.Fprintf(&b, "diff --git a/sample.go b/sample.go\n--- a/sample.go\n+++ b/sample.go\n@@ -1,%d +1,%d @@\n", n, n)

	for i, l := range strings.Split(strings.TrimSuffix(sampleText(tb, "go", n), "\n"), "\n") {
		if i%10 == 0 {
			fmt.Fprintf(&b, "-%s\n+%s // changed\n", l, l)
		} else {
			fmt.Fprintf(&b, " %s\n", l)
		}
	}

	return b.String()
}

// BenchmarkOpenDiff highlights the diff of one Go file, whole.
func BenchmarkOpenDiff(b *testing.B) {
	for _, n := range []int{200, 4400} {
		raw := sampleGoDiff(b, n)

		b.Run(strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				render(pvDiff, "sample.go", raw, true)
			}
		})
	}
}

// BenchmarkRenderMarkdown lays a README out for the first time.
func BenchmarkRenderMarkdown(b *testing.B) {
	for _, n := range []int{200, 4900} {
		text := sampleText(b, "md", n)

		b.Run(strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				renderMarkdown(text, 100, true)
			}
		})
	}
}
