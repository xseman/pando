package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/lsp"
)

// What the editor costs per interaction: each step is one message, or a few,
// and the frame after each, in a 220x55 window.

// benchSource is a Go file of n lines: blocks that fold, tabs, wide
// characters, a line now and then that runs past the edge.
func benchSource(n int) string {
	var b strings.Builder

	b.WriteString("package big\n\n")

	for i := range n / 7 {
		fmt.Fprintf(&b, "// compute%d doubles value, 値を計算する\nfunc compute%d(value, count int) int {\n\tif value > count { // %s\n\t\treturn value*%d + count\n\t}\n\n\treturn compute%d(count, value)\n}\n",
			i, i, strings.Repeat("why ", i%9*8), i, i/2)
	}

	return strings.TrimSuffix(b.String(), "\n")
}

// benchEditor is a file of n lines open at its middle.
func benchEditor(tb testing.TB, n int, wrap bool) *Model {
	tb.Helper()

	m, _ := editorModel(tb, "big.go", benchSource(n))
	drainInputs(m)
	m.st.Settings.Wrap = wrap
	m.Update(tea.WindowSizeMsg{Width: 220, Height: 55})
	m.syncWrap()
	m.pv.gotoLine(m, len(m.pv.plain)/2, 0)
	_ = m.View()

	return m
}

// drawn updates m with each message and draws after it, no motion held back.
func drawn(m *Model, msgs ...tea.Msg) {
	for _, msg := range msgs {
		m.drawnAt = time.Time{}
		m.Update(msg)
		_ = m.View()
	}
}

// there is a's message for the first of every n steps, then b's as many
// times: a long way there and back.
func there(i, n int, a, b tea.Msg) tea.Msg { return ifElse(i/n%2 == 0, a, b) }

func wheelOver(m *Model, b tea.MouseButton) tea.Msg {
	a := m.area()

	return tea.MouseWheelMsg{X: a.x + a.w/2, Y: a.y + a.h/2, Button: b}
}

// benchSteps runs step for every file it is worth measuring on.
func benchSteps(b *testing.B, mk func(tb testing.TB) *Model, step func(m *Model, i int)) {
	b.Helper()

	m := mk(b)
	i := 0

	b.ReportAllocs()

	for b.Loop() {
		step(m, i)
		i++
	}
}

// BenchmarkEditor is a file edited, read and searched, one step an iteration.
func BenchmarkEditor(b *testing.B) {
	steps := []struct {
		name string
		prep func(m *Model)
		do   func(m *Model, i int)
	}{
		{"down", nil, func(m *Model, i int) { drawn(m, there(i, 90, keyMsg("down"), keyMsg("up"))) }},
		{"right", nil, func(m *Model, i int) { drawn(m, there(i, 60, keyMsg("right"), keyMsg("left"))) }},
		{"word", nil, func(m *Model, i int) { drawn(m, there(i, 40, keyMsg("ctrl+right"), keyMsg("ctrl+left"))) }},
		{"page", nil, func(m *Model, i int) { drawn(m, there(i, 30, keyMsg("pgdown"), keyMsg("pgup"))) }},
		{"wheel", nil, func(m *Model, i int) {
			drawn(m, there(i, 200, wheelOver(m, tea.MouseWheelDown), wheelOver(m, tea.MouseWheelUp)))
		}},
		{"select", func(m *Model) { dragFrom(m, 5) }, func(m *Model, i int) {
			a := m.area()
			drawn(m, tea.MouseMotionMsg{X: a.x + 20 + i%40, Y: a.y + 5 + i%45, Button: tea.MouseLeft})
		}},
		{"select past the edge", func(m *Model) { dragFrom(m, 5) }, func(m *Model, i int) {
			a := m.area()
			drawn(m, there(i, 90, tea.MouseMotionMsg{X: a.x + 20, Y: a.y + a.h + 1, Button: tea.MouseLeft}, tea.MouseMotionMsg{X: a.x + 20, Y: a.y - 9, Button: tea.MouseLeft}))
		}},
		{"type", func(m *Model) { m.pv.cur = pos{m.pv.cur.line, 9000} }, typeWord},
		{"type first line", func(m *Model) { m.pv.gotoLine(m, 0, 9000) }, typeWord},
		{"type last line", func(m *Model) { m.pv.gotoLine(m, m.pv.lastLine(), 9000) }, typeWord},
		{"enter", nil, func(m *Model, i int) { drawn(m, there(i, 10, keyMsg("enter"), keyMsg("backspace"))) }},
		{"paste", nil, func(m *Model, i int) {
			drawn(m, there(i, 1, tea.PasteMsg{Content: benchPaste}, keyMsg("ctrl+z")))
		}},
		{"undo", func(m *Model) {
			for range 20 {
				press(m, "x", "enter")
			}
		}, func(m *Model, i int) { drawn(m, there(i, 20, keyMsg("ctrl+z"), keyMsg("ctrl+y"))) }},
		{"find type", func(m *Model) { press(m, "ctrl+f", "v", "a") }, func(m *Model, i int) {
			drawn(m, there(i, 1, keyMsg("l"), keyMsg("backspace")))
		}},
		{"find next", func(m *Model) { press(m, "ctrl+f", "v", "a", "l") }, func(m *Model, _ int) { drawn(m, keyMsg("enter")) }},
		{"fold", nil, func(m *Model, i int) {
			drawn(m, there(i, 1, keyMsg("ctrl+shift+["), keyMsg("ctrl+shift+]")))
		}},
		{"point", nil, func(m *Model, i int) {
			a := m.area()
			drawn(m, tea.MouseMotionMsg{X: a.x + 10 + i%60, Y: a.y + 5 + i%40})
		}},
		{"hover box", nil, func(m *Model, i int) {
			m.pv.hov.text = ifElse(i%4 < 3, "```go\nfunc compute(value, count int) int\n```\n\ncompute doubles value.", "")
			m.pv.hov.lines = nil
			drawn(m, there(i, 90, keyMsg("shift+down"), keyMsg("shift+up")))
		}},
		{"suggestions", func(m *Model) {
			m.pv.cur = pos{m.pv.cur.line, 9000}
			press(m, "enter", "c", "o")
		}, func(m *Model, _ int) { drawn(m, keyMsg("down")) }},
		{"problems", nil, func(m *Model, i int) {
			ds := make([]lsp.Diagnostic, 100)
			for k := range ds {
				ds[k] = lsp.Diagnostic{Line: (k + i%2) * len(m.pv.plain) / 100, Col: 2, EndLine: (k + i%2) * len(m.pv.plain) / 100, EndCol: 9, Severity: 1 + k%2, Message: "undefined: value"}
			}

			drawn(m, diagMsg{m.pv.path: ds}, wheelOver(m, tea.MouseWheelDown), wheelOver(m, tea.MouseWheelUp))
		}},
		{"change marks", nil, func(m *Model, i int) {
			var cs []change
			for l := i % 5; l < len(m.pv.plain)-1; l += 50 {
				cs = append(cs, change{l, l, l, l + 1 + i%2, false})
			}

			m.pv.base, m.pv.chgKey = []string{""}, gutterKey{m.pv.buf, m.pv.buf.edits, m.pv.baseGen}
			drawn(m, gutterMsg{m.pv.path, m.pv.chgKey, cs, changeMarks(len(m.pv.plain), cs)}, wheelOver(m, tea.MouseWheelDown), wheelOver(m, tea.MouseWheelUp))
		}},
	}

	for _, s := range steps {
		for _, f := range []struct {
			name string
			n    int
			wrap bool
		}{{"200", 200, false}, {"5000", 4900, false}, {"wrapped", 4900, true}} {
			b.Run(strings.ReplaceAll(s.name, " ", "-")+"/"+f.name, func(b *testing.B) {
				benchSteps(b, func(tb testing.TB) *Model {
					tb.Helper()

					m := benchEditor(tb, f.n, f.wrap)
					m.st.Settings.Diags = s.name == "problems"
					m.diagOn = m.st.Settings.Diags
					m.st.Settings.LSP = map[string][]string{"go": {}} // no server: the words of the file

					if s.prep != nil {
						s.prep(m)
						_ = m.View()
					}

					return m
				}, s.do)
			})
		}
	}
}

// benchPaste is fifty lines on the clipboard.
var benchPaste = strings.Repeat("\tpasted := value + count // 値\n", 50)

// typeWord types a name the file knows a letter at a time, its suggestions
// open, and takes it back.
func typeWord(m *Model, i int) {
	word := " compute12"
	k := i % (2 * len(word))

	if k < len(word) {
		drawn(m, keyMsg(word[k:k+1]))
		return
	}

	drawn(m, keyMsg("backspace"))
}

// dragFrom presses the left button on row y of the text.
func dragFrom(m *Model, y int) {
	a := m.area()
	m.Update(tea.MouseClickMsg{X: a.x + 12, Y: a.y + y, Button: tea.MouseLeft})
}

// BenchmarkEditorLongLine pans over a line of 100 000 characters and types in
// it: a row costs what it shows.
func BenchmarkEditorLongLine(b *testing.B) {
	text := strings.Repeat("a\n", 20) + strings.Repeat("var 値 = bar(1); ", 100000/16) + strings.Repeat("\nb", 20)

	for _, c := range []struct {
		name string
		wrap bool
		do   func(m *Model, i int)
	}{
		{"pan", false, func(m *Model, i int) {
			drawn(m, there(i, 200, wheelOver(m, tea.MouseWheelRight), wheelOver(m, tea.MouseWheelLeft)))
		}},
		{"right", false, func(m *Model, i int) { drawn(m, there(i, 100, keyMsg("right"), keyMsg("left"))) }},
		{"type", false, func(m *Model, i int) { drawn(m, there(i, 10, keyMsg("x"), keyMsg("backspace"))) }},
		{"wheel wrapped", true, func(m *Model, i int) {
			drawn(m, there(i, 50, wheelOver(m, tea.MouseWheelDown), wheelOver(m, tea.MouseWheelUp)))
		}},
		{"type wrapped", true, func(m *Model, i int) { drawn(m, there(i, 10, keyMsg("x"), keyMsg("backspace"))) }},
	} {
		b.Run(strings.ReplaceAll(c.name, " ", "-"), func(b *testing.B) {
			benchSteps(b, func(tb testing.TB) *Model {
				tb.Helper()

				m, _ := editorModel(tb, "min.js", text)
				drainInputs(m)
				m.st.Settings.Wrap = c.wrap
				m.Update(tea.WindowSizeMsg{Width: 220, Height: 55})
				m.syncWrap()
				m.pv.setCursor(m, pos{20, 50000})
				_ = m.View()

				return m
			}, c.do)
		})
	}
}

// benchDiff is one file's diff of n lines, a line in twenty changed, with a
// note on every tenth change when notes are asked for.
func benchDiff(tb testing.TB, view string, n int, notes bool) *Model {
	tb.Helper()

	m := testModelSized(tb, 220, 55)
	drainInputs(m)
	m.st.Settings.DiffView = view
	m.pv = preview{kind: pvDiff, root: m.ws, path: "f.go", full: true, entry: git.Entry{Path: "f.go", Letter: 'M'}}
	m.preview, m.focus = true, onMain

	var at []int
	for i := 10; i < n; i += 20 {
		at = append(at, i)
	}

	loadDiff(m, pvDiff, longDiff(n, at...))

	if notes {
		var ns []note
		for i := 0; i < len(at); i += 10 {
			ns = append(ns, note{Root: m.ws, Path: "f.go", From: at[i], To: at[i], Text: "why " + strings.Repeat("is this so ", 12)})
		}

		_ = m.setNotes(m.ws, ns)
	}

	_ = m.View()

	return m
}

// BenchmarkDiff is a diff of 4000 lines read and marked, inline and split.
func BenchmarkDiff(b *testing.B) {
	for _, view := range []string{"inline", "split"} {
		for _, s := range []struct {
			name  string
			notes bool
			prep  func(m *Model)
			do    func(m *Model, i int)
		}{
			{"wheel", false, nil, func(m *Model, i int) {
				drawn(m, there(i, 200, wheelOver(m, tea.MouseWheelDown), wheelOver(m, tea.MouseWheelUp)))
			}},
			{"down", false, nil, func(m *Model, i int) { drawn(m, there(i, 90, keyMsg("down"), keyMsg("up"))) }},
			{"select", false, func(m *Model) { dragFrom(m, 5) }, func(m *Model, i int) {
				a := m.area()
				drawn(m, tea.MouseMotionMsg{X: a.x + 20 + i%40, Y: a.y + 5 + i%45, Button: tea.MouseLeft})
			}},
			{"point", false, nil, func(m *Model, i int) {
				a := m.area()
				drawn(m, tea.MouseMotionMsg{X: a.x + 10 + i%60, Y: a.y + 5 + i%40})
			}},
			{"notes", true, nil, func(m *Model, i int) {
				drawn(m, there(i, 200, wheelOver(m, tea.MouseWheelDown), wheelOver(m, tea.MouseWheelUp)))
			}},
		} {
			b.Run(view+"/"+s.name, func(b *testing.B) {
				benchSteps(b, func(tb testing.TB) *Model {
					tb.Helper()

					m := benchDiff(tb, view, 4000, s.notes)
					if s.prep != nil {
						s.prep(m)
						_ = m.View()
					}

					return m
				}, s.do)
			})
		}
	}
}

// BenchmarkQuickDiff moves the pointer over the buttons of a change's zone.
func BenchmarkQuickDiff(b *testing.B) {
	benchSteps(b, func(tb testing.TB) *Model {
		tb.Helper()

		m := benchEditor(tb, 4900, false)
		m.pv.base = strings.Split(strings.Replace(m.pv.buf.text(), "return value*300", "return 1 +", 1), "\n")
		m.pv.baseGen++
		fire(m, m.noteGutter())
		_ = m.showChange(0)
		_ = m.View()

		if m.pv.qd == nil {
			tb.Fatal("no quick diff")
		}

		return m
	}, func(m *Model, i int) {
		a := m.area()
		row := m.pv.lineRow[m.pv.zoneLine()] + 1 - m.pv.top
		drawn(m, tea.MouseMotionMsg{X: a.x + a.w - 4 - i%40, Y: m.mainY() + row})
	})
}

// BenchmarkAllChanges is every uncommitted change of 200 files in one tab.
func BenchmarkAllChanges(b *testing.B) {
	patch := func(i, rev int) git.Patch {
		text := strings.ReplaceAll(longDiff(100, 20, 60+rev), "f.go", fmt.Sprintf("d/f%d.go", i))
		return git.Patch{Entry: git.Entry{Path: fmt.Sprintf("d/f%d.go", i), Letter: 'M'}, Text: text}
	}

	var ps []git.Patch
	for i := range 200 {
		ps = append(ps, patch(i, 0))
	}

	load := func(m *Model, old []diffBlock) {
		msg := previewMsg{key: m.pv.id()}
		msg.renderAll(ps, old, true)
		drawn(m, msg)
	}

	for _, view := range []string{"inline", "split"} {
		for _, s := range []struct {
			name string
			do   func(m *Model, i int)
		}{
			{"open", func(m *Model, _ int) {
				blocks := m.pv.blocks
				m.pv = preview{kind: pvAll, root: m.ws, name: allName}
				load(m, blocks)
			}},
			{"wheel", func(m *Model, i int) {
				drawn(m, there(i, 200, wheelOver(m, tea.MouseWheelDown), wheelOver(m, tea.MouseWheelUp)))
			}},
			{"down", func(m *Model, i int) { drawn(m, there(i, 90, keyMsg("down"), keyMsg("up"))) }},
			{"fold", func(m *Model, _ int) {
				m.pv.foldFile(m, m.pv.files[100].row)
				_ = m.View()
			}},
			{"file changed", func(m *Model, i int) {
				ps[100] = patch(100, i%7)

				load(m, m.pv.blocks)
			}},
		} {
			b.Run(view+"/"+strings.ReplaceAll(s.name, " ", "-"), func(b *testing.B) {
				benchSteps(b, func(tb testing.TB) *Model {
					tb.Helper()

					m := testModelSized(tb, 220, 55)
					drainInputs(m)
					m.st.Settings.DiffView = view
					m.pv = preview{kind: pvAll, root: m.ws, name: allName}
					m.preview, m.focus = true, onMain
					load(m, nil)
					m.pv.selectTo(m.pv.files[100].row+4, false)
					m.pv.scrollTo(m, 20)

					return m
				}, s.do)
			})
		}
	}
}

// BenchmarkMarkdownPage scrolls a rendered Markdown file, on its own and
// beside its source.
func BenchmarkMarkdownPage(b *testing.B) {
	for md, name := range []string{1: "rendered", 2: "beside"} {
		if name == "" {
			continue
		}

		b.Run(name, func(b *testing.B) {
			benchSteps(b, func(tb testing.TB) *Model {
				tb.Helper()

				m := largeMarkdown(tb)
				m.pv.setMarkdown(m, md)
				_ = m.View()

				return m
			}, func(m *Model, i int) {
				drawn(m, there(i, 200, wheelOver(m, tea.MouseWheelDown), wheelOver(m, tea.MouseWheelUp)))
			})
		})
	}
}
