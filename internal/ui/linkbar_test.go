package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// restOn rests the pointer on the second cell of text on screen, as long as a
// tip takes, and is the cell it is on.
func restOn(t *testing.T, m *Model, text string) (x, y int) {
	t.Helper()

	x, y = at(t, m, text)
	x++

	m.Update(tea.MouseMotionMsg{X: x, Y: y})
	elapse(m, tipDelay)
	m.Update(tipWakeMsg{})

	return x, y
}

// linkBarModel is a session whose program takes the mouse, with a URL and a
// file in its text.
func linkBarModel(t *testing.T) *Model {
	t.Helper()

	m := testModel(t)
	m.Update(focusSessionMsg("s1"))
	drainInputs(m)

	m.term.id = "s1"
	m.term.scr = proto.Screen{Lines: make([]string, m.mainH()), Cols: m.inner().w, Mouse: true}
	m.term.scr.Lines[6] = "see https://example.com/a now"
	m.term.scr.Lines[8] = "in README.md:1 too"

	return m
}

// TestLinkBar: buttons come up right over a link the pointer rests on, stay
// on the way to them, and one clicked acts without the program below hearing
// of it.
func TestLinkBar(t *testing.T) {
	board := fakeClipboard(t)
	m := linkBarModel(t)

	x, y := restOn(t, m, "https://")
	if m.linkBar == nil {
		t.Fatal("no buttons over the link")
	}

	rows := strings.Split(ansi.Strip(checkWidths(t, m)), "\n")
	if got := rows[y-2]; !strings.Contains(got, "│ Follow │ Default browser │ Copy │") {
		t.Fatalf("over the link: %q", got)
	}

	if m.linkBar.x != x-1 || m.linkBar.y != y-linkBarH {
		t.Fatalf("the box is at %d,%d, the link at %d,%d", m.linkBar.x, m.linkBar.y, x-1, y)
	}

	copyX := m.linkBar.x + m.linkBar.width() - 3

	for i := 1; i <= 2; i++ {
		m.Update(tea.MouseMotionMsg{X: ifElse(i == 1, x, copyX), Y: y - i})
	}

	elapse(m, 2*tipLinger) // on a button it waits for the click

	m.View()

	if !m.linkBarShown() || m.pointerShape() != "pointer" {
		t.Fatal("the buttons went from under the pointer")
	}

	if got := m.term.linked(m, 6); got != [2]int{4, 25} {
		t.Fatalf("the link they are for is underlined at %v", got)
	}

	_, cmd := m.Update(tea.MouseClickMsg{X: copyX, Y: y - 2, Button: tea.MouseLeft})
	runAll(cmd)
	m.Update(tea.MouseReleaseMsg{X: copyX, Y: y - 2, Button: tea.MouseLeft})

	if got := mustRead(t, board); got != "https://example.com/a" || m.linkBar != nil {
		t.Fatalf("Copy put %q on the clipboard, buttons still up %v", got, m.linkBar != nil)
	}

	select {
	case in := <-m.inputs:
		t.Fatalf("the app got %+v", in.Mouse)
	default:
	}
}

// TestLinkBarGoes: what puts the buttons away, on screen too.
func TestLinkBarGoes(t *testing.T) {
	for name, do := range map[string]func(m *Model, x, y int){
		"off the link": func(m *Model, x, y int) { m.Update(tea.MouseMotionMsg{X: x, Y: y + 1}) },
		"a wheel":      func(m *Model, x, y int) { m.Update(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelUp}) },
		"a click": func(m *Model, x, y int) {
			m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		},
		"a key": func(m *Model, _, _ int) { m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"}) },
		"a rest": func(m *Model, _, _ int) {
			elapse(m, tipLinger)
			m.Update(tipWakeMsg{})
		},
		"other text": func(m *Model, _, _ int) {
			s := m.term.scr
			s.Lines = make([]string, len(s.Lines))
			m.term.scr = s
			m.Update(tipWakeMsg{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := linkBarModel(t)

			x, y := restOn(t, m, "https://")
			if !strings.Contains(m.View().Content, "Default browser") {
				t.Fatal("no buttons over the link")
			}

			do(m, x, y)

			if strings.Contains(m.View().Content, "Default browser") {
				t.Fatal("the buttons are still up")
			}
		})
	}
}

// TestLinkBarFile: a file has no browser to open in, and a link at the right
// edge keeps its buttons on the screen, under the pointer's way up.
func TestLinkBarFile(t *testing.T) {
	m := linkBarModel(t)
	mustWrite(t, filepath.Join(m.ws, "README.md"), "# hi\n")

	restOn(t, m, "README.md:1")

	if got := ansi.Strip(checkWidths(t, m)); !strings.Contains(got, "│ Open │ Copy │") {
		t.Fatalf("no buttons over the file:\n%s", got)
	}

	m.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})

	m.term.scr.Lines[6] = strings.Repeat(" ", m.term.scr.Cols-22) + "https://example.com/a"
	m.Update(tipWakeMsg{}) // draws the frame anew
	restOn(t, m, "https://")

	b := m.linkBar
	if b == nil || b.x+b.width() != m.w || m.mouseX < b.x {
		t.Fatalf("the buttons of a link at the edge: %+v", b)
	}

	checkWidths(t, m)
}
