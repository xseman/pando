package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// TestStatusPosition: the bottom row says the cursor's line and column, a tab
// one character, while a file or its diff has the keyboard; a click on it opens
// Go to Line.
func TestStatusPosition(t *testing.T) {
	m := testModelSized(t, 160, 30)
	path := filepath.Join(m.ws, "x.go")
	mustWrite(t, path, "package x\n\n\tvar a int\n")

	m.focus = onMain
	fire(m, m.openFile(path, false))
	press(m, "down", "down", "home", "right", "right")

	status := func() string { s, _ := m.statusLine(m.w); return ansi.Strip(s) }

	m.pv.cur = pos{2, tabW + 2}

	if s := status(); !strings.Contains(s, " 3:4 ") {
		t.Fatalf("a tab is one character: %q", s)
	}

	before, _, _ := strings.Cut(status(), " 3:4 ")
	click(m, ansi.StringWidth(before)+2, m.h-1, tea.MouseLeft)

	if m.modal == nil || m.modal.title != "Go to Line" {
		t.Fatal("a click opens Go to Line")
	}

	m.modal, m.focus = nil, onSide

	if s := status(); strings.Contains(s, "3:4") {
		t.Fatalf("without the keyboard there: %q", s)
	}

	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))
	m.focus = onMain
	m.toggleRendered()

	if at := m.position(); at != "" {
		t.Fatalf("a rendering has no cursor: %q", at)
	}
}

// TestStatusPositionDiff: a diff counts the file's lines, not its rows.
func TestStatusPositionDiff(t *testing.T) {
	m := previewModel(t, pvDiff, "")
	raw := "--- a/x.txt\n+++ b/x.txt\n@@ -10,2 +10,2 @@\n one\n-two\n+three\n"
	lines, plain, meta, numW := render(pvDiff, "x.txt", raw, false)
	m.pv.onLoad(m, previewMsg{key: m.pv.id(), raw: raw, lines: lines, plain: plain, meta: meta, numW: numW})
	m.pv.cur = pos{m.pv.lastLine(), 3}

	if at := m.position(); at != "11:4" {
		t.Fatalf("at %q", at)
	}
}

// TestStatusPositionGivesWay: short of room it goes, after the plan's limits
// and before the first key.
func TestStatusPositionGivesWay(t *testing.T) {
	m := testModelSized(t, 160, 30)
	m.focus = onMain
	fire(m, m.openFile(filepath.Join(m.ws, "src", "deep", "x.go"), false))

	m.sessions = []proto.Session{{SessionSpec: proto.SessionSpec{ID: "w", Workspace: m.ws, Agent: "claude", Name: "a_long_enough_name"}, Status: "blocked"}}

	key, gone := firstHints(m.hints(), 1), false

	for w := 160; w >= 40; w-- {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 30})

		lines := strings.Split(ansi.Strip(checkWidths(t, m)), "\n")
		s := lines[len(lines)-1]

		if !strings.Contains(s, " 1:1 ") {
			gone = true
		} else if !strings.Contains(s, key) {
			t.Fatalf("%d columns: it stays, the first key %q does not: %q", w, key, s)
		}
	}

	if !gone {
		t.Fatal("it never gives way")
	}
}
