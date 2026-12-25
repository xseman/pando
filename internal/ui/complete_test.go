package ui

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func compLabels(p *preview) []string {
	var out []string
	for _, it := range p.comp.items {
		out = append(out, it.label)
	}

	return out
}

// TestSuggestWords is the list without a language server: the file's own
// words, nearest first, filtered as you type.
func TestSuggestWords(t *testing.T) {
	m, _ := editorModel(t, "a.py", "totals = 2\n\ntotal = 1\ntax = 3\n\n")
	m.pv.setCursor(m, pos{4, 0})
	press(m, "t")

	if !m.pv.comp.on || !slices.Equal(compLabels(&m.pv), []string{"tax", "total", "totals"}) {
		t.Fatalf("after t: on=%v %v", m.pv.comp.on, compLabels(&m.pv))
	}

	press(m, "o")

	if got := compLabels(&m.pv); !slices.Equal(got, []string{"total", "totals"}) {
		t.Fatalf("after to: %v (total is nearer than totals)", got)
	}
	// The list is drawn under the cursor.
	if box, _, _, ok := m.pv.compBox(m); !ok || len(box) != 4 || !strings.Contains(ansi.Strip(box[1]), "total") {
		t.Fatalf("box = %q", box)
	}
	// ↓ ⏎ takes the second, in place of what was typed; one undo step.
	press(m, "down", "enter")

	if got := string(m.pv.buf.line(4)); got != "totals" || m.pv.comp.on {
		t.Fatalf("accepted %q, on=%v", got, m.pv.comp.on)
	}
	// Backspace refilters an open list; esc and a space close it.
	press(m, "enter", "t", "a")

	if got := compLabels(&m.pv); !slices.Equal(got, []string{"tax"}) {
		t.Fatalf("after ta: %v", got)
	}

	press(m, "backspace")

	if got := compLabels(&m.pv); !m.pv.comp.on || len(got) != 3 {
		t.Fatalf("backspace: on=%v %v", m.pv.comp.on, got)
	}

	press(m, "esc")

	if m.pv.comp.on || string(m.pv.buf.line(5)) != "t" {
		t.Fatalf("esc: on=%v line=%q", m.pv.comp.on, m.pv.buf.line(5))
	}

	press(m, "a", "space")

	if m.pv.comp.on {
		t.Fatal("a space left the list open")
	}
}

// TestSuggestProse keeps quiet in a Markdown file until ⌃space asks.
func TestSuggestProse(t *testing.T) {
	m, _ := editorModel(t, "notes.md", "aspen aspens\n\n")
	m.pv.setCursor(m, pos{1, 0})
	press(m, "a", "s")

	if m.pv.comp.on {
		t.Fatal("typing prose opened suggestions")
	}

	press(m, "ctrl+space")

	if !m.pv.comp.on || !slices.Equal(compLabels(&m.pv), []string{"aspen", "aspens"}) {
		t.Fatalf("ctrl+space: on=%v %v", m.pv.comp.on, compLabels(&m.pv))
	}

	press(m, "tab")

	if got := string(m.pv.buf.line(1)); got != "aspen" {
		t.Fatalf("tab accepted %q", got)
	}
}

// TestSuggestNotInComments keeps quiet after a line's comment token, as VS
// Code does, and suggests in the code before it.
func TestSuggestNotInComments(t *testing.T) {
	m, _ := editorModel(t, "a.py", "total = 1\n\nx = 1 # \n")
	m.pv.setCursor(m, pos{2, 8})
	press(m, "t")

	if m.pv.comp.on {
		t.Fatal("typing in a comment opened suggestions")
	}

	m.pv.setCursor(m, pos{1, 0})
	press(m, "t")

	if !m.pv.comp.on {
		t.Fatal("typing code opened nothing")
	}
}

// TestSuggestServer takes a server's answer over the words, drops a stale one,
// and lets the server's range decide what is replaced.
func TestSuggestServer(t *testing.T) {
	m, _ := editorModel(t, "a.go", "package a\n\nfunc f(s *S) {\n\ts.To\n}\n")
	m.pv.setCursor(m, pos{3, 8}) // after "s.To"; a tab shows as four cells

	cmd := m.pv.suggest(m, "", false)
	if cmd == nil || !m.pv.comp.on {
		t.Fatal("a Go file with gopls configured asks the server")
	}

	seq := m.pv.comp.seq
	m.pv.onComp(compMsg{seq: seq - 1, items: []compItem{{label: "Stale", filter: "Stale", text: "Stale", col: -1}}})

	if slices.Contains(compLabels(&m.pv), "Stale") {
		t.Fatal("an answer to an older request was used")
	}

	m.pv.onComp(compMsg{seq: seq, items: []compItem{
		{label: "Total", detail: "func() int", filter: "Total", text: "Total()", col: 3},
		{label: "Tax", filter: "Tax", text: "Tax", col: -1},
	}})

	if got := compLabels(&m.pv); !slices.Equal(got, []string{"Total"}) {
		t.Fatalf("server items filtered by To: %v", got)
	}

	press(m, "enter")

	if got := string(m.pv.buf.line(3)); got != "\ts.Total()" {
		t.Fatalf("accepted %q", got)
	}
}

// TestSuggestBoxFits keeps the list inside the editor body wherever the
// cursor's row is: under the line when there is room, above it near the
// bottom, never over the line itself.
func TestSuggestBoxFits(t *testing.T) {
	m, _ := editorModel(t, "a.py", strings.Repeat("alpha = 1\nalpine = 2\n", 40))
	m.pv.editRaw(m, pos{40, 0}, pos{40, len(m.pv.buf.line(40))}, "al")

	top, h := m.mainY(), m.pvH() // body rows [top, top+h)
	for k := range h {
		m.pv.cur, m.pv.top = pos{40, 2}, 40-k
		m.pv.suggest(m, "", false)

		box, _, y, ok := m.pv.compBox(m)
		if !ok {
			t.Fatalf("cursor on body row %d: no box", k)
		}

		row := top + k
		if y < top || y+len(box) > top+h {
			t.Fatalf("cursor on body row %d: box rows [%d, %d) leave the body [%d, %d)", k, y, y+len(box), top, top+h)
		}

		if y <= row && row < y+len(box) {
			t.Fatalf("cursor on body row %d: box rows [%d, %d) cover it", k, y, y+len(box))
		}

		m.pv.closeComp()
	}
}

// TestWordsAfterDelete: the word after the cursor that a delete joined to the
// typed one is no word of its own any more.
func TestWordsAfterDelete(t *testing.T) {
	m, _ := editorModel(t, "a.go", "b bar\n")
	m.pv.setCursor(m, pos{0, 1})

	press(m, "a")

	if got := m.pv.comp.items; len(got) != 1 || got[0].text != "bar" {
		t.Fatalf("ba suggests %v, want bar", got)
	}

	press(m, "delete")

	if got := m.pv.comp.items; len(got) != 0 {
		t.Fatalf("babar suggests %v", got)
	}
}

// TestWordsWhileTyping: the words kept from one key to the next are those the
// file has, whatever is typed, taken back or changed beside the word.
func TestWordsWhileTyping(t *testing.T) {
	m, _ := editorModel(t, "a.go", "value vale Vast\nvalue2 var vax\n\nvast K1 \u212am\n")
	rng := rand.New(rand.NewPCG(1, 2))
	keys := []string{"v", "a", "l", "u", "A", "k", "backspace", "backspace", "left", "shift+left", "enter", "ctrl+z", "space", "down", "end"}

	m.pv.setCursor(m, pos{2, 0})

	for range 3000 {
		key := keys[rng.IntN(len(keys))]
		press(m, key)
		m.pv.onComp(compMsg{seq: m.pv.comp.seq}) // a language server with nothing to suggest

		if !m.pv.comp.on || len(m.pv.comp.words) == 0 {
			continue
		}

		_, _, word := m.pv.typedWord()

		last := m.pv.comp.words[len(m.pv.comp.words)-1]
		if last.word == word && !reflect.DeepEqual(last.items, m.pv.fileWords(word)) {
			t.Fatalf("after %s, %q: %v, want %v", key, word, last.items, m.pv.fileWords(word))
		}

		for i, line := range m.pv.buf.lines {
			for range wordsWith(line, []rune(strings.ToLower(word)), -1) {
				if !m.pv.mayHold(i, []rune(strings.ToLower(word))) {
					t.Fatalf("after %s: no word of %q starts with %q", key, string(line), word)
				}
			}
		}
	}
}
