package ui

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// writeOn puts the cursor on row n of the diff and writes text as a note.
func writeOn(t *testing.T, m *Model, n int, text string) {
	t.Helper()

	m.pv.setLine(m, n)
	press(m, "c")

	if m.modal == nil {
		t.Fatalf("no box on row %d: %s", n, m.msg)
	}

	m.modal.input.SetValue(text)
	press(m, "enter")
}

// agentIn is a session of worktree ws with claude in its foreground.
func agentIn(ws, id, status string) proto.Session {
	return proto.Session{SessionSpec: proto.SessionSpec{ID: id, Workspace: ws, Agent: "claude", Name: id}, Program: "claude", Status: status}
}

// TestNoteUnderLine: a note takes rows under its line in both layouts, the
// cursor walks past them, a change around it stays one change, and it stays
// on its line when an agent writes above it.
func TestNoteUnderLine(t *testing.T) {
	m := allModel(t)
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 60})
	m.sessions = []proto.Session{agentIn(m.ws, "fix_total", "idle")}
	n := textRow(t, m, 1, "line 20 changed")
	m.pv.setLine(m, n)
	press(m, "c")

	if out := checkWidths(t, m); !strings.Contains(out, "Note for fix_total") || !strings.Contains(out, "⏎ add  esc drop") {
		t.Fatalf("the box:\n%s", out)
	}

	press(m, "esc")

	if len(m.notes(m.ws)) != 0 {
		t.Fatal("esc kept a note")
	}

	writeOn(t, m, n, "why this one? "+strings.Repeat("long words ", 20))

	for _, view := range []string{"inline", "split"} {
		m.st.Settings.DiffView = view
		m.pv.setLine(m, n)

		lines := strings.Split(checkWidths(t, m), "\n")
		_, y := at(t, m, "why this one?")

		if !strings.Contains(lines[y-1], "line 20 changed") || !strings.Contains(lines[y+1], "▌ ") || !strings.Contains(lines[y+3], "line 21") && !strings.Contains(lines[y+2], "line 21") {
			t.Fatalf("%s:\n%s", view, strings.Join(lines, "\n"))
		}

		press(m, "down")

		if got := string(m.pv.plain[m.pv.at().line]); got != "line 21" {
			t.Fatalf("%s: ↓ went to %q", view, got)
		}

		press(m, "up")

		if m.pv.at().line != n {
			t.Fatalf("%s: ↑ went to row %d, not %d", view, m.pv.at().line, n)
		}

		if dels, adds := m.pv.changedLines(m); len(dels) != 1 || len(adds) != 1 {
			t.Fatalf("%s: the change under the cursor is %v %v", view, dels, adds)
		}
	}

	m.st.Settings.DiffView = "inline"
	b := numbered(40, 20)
	mustWrite(t, filepath.Join(m.ws, "dir", "b.txt"), "one\ntwo\n"+b)
	fire(m, m.pv.reloadIfLive(m))

	lines := strings.Split(checkWidths(t, m), "\n")
	if _, y := at(t, m, "line 20: why this one?"); !strings.Contains(lines[y-1], "line 20 changed") {
		t.Fatalf("two lines above it:\n%s", strings.Join(lines, "\n"))
	}
}

// TestNoteEdit: c or a click on a noted line opens its note, an emptied one
// goes, and a restarted TUI has the notes still.
func TestNoteEdit(t *testing.T) {
	m := allModel(t)
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 60})
	n := textRow(t, m, 1, "line 20 changed")
	writeOn(t, m, n, "first")

	again := New(m.st, m.wss, m.sessions, m.ws, nil)
	if ns := again.notes(m.ws); len(ns) != 1 || ns[0].Text != "first" {
		t.Fatalf("after a restart: %+v", ns)
	}

	checkWidths(t, m)

	x, y := at(t, m, "first")
	click(m, x, y, tea.MouseLeft)

	if m.modal == nil || m.modal.input.Value() != "first" {
		t.Fatalf("a click on the note: %+v", m.modal)
	}

	m.modal.input.SetValue("second")
	press(m, "enter")

	if ns := m.notes(m.ws); len(ns) != 1 || ns[0].Text != "second" {
		t.Fatalf("edited: %+v", ns)
	}

	writeOn(t, m, n, "")

	if ns := m.notes(m.ws); len(ns) != 0 {
		t.Fatalf("emptied: %+v", ns)
	}

	m.pv.setLine(m, 0) // a heading
	fire(m, m.pv.key(m, keyMsg("c")))

	if m.modal != nil || !m.msgErr {
		t.Fatal("a note on a heading")
	}
}

// TestNotesText is the prompt: paths from the worktree, a range, deleted
// lines and a commit named, a long quote cut.
func TestNotesText(t *testing.T) {
	m := allModel(t)
	a := textRow(t, m, 1, "line 20 changed")

	m.pv.setLine(m, a)
	m.pv.anchor = &pos{a, 0}
	m.pv.cur = pos{a + 2, 3}
	n, on, err := m.pv.newNote(m)
	n.Text = "keep them"

	if err != nil || on != a+2 || n.From != 20 || n.To != 22 {
		t.Fatalf("a selection: %+v on %d, %v", n, on, err)
	}

	m.pv.setLine(m, textRow(t, m, 1, "line 20"))
	del, _, _ := m.pv.newNote(m)
	del.Text = "why gone?"

	rev := note{Root: m.ws, Path: "a.txt", Rev: "main..HEAD", From: 1, To: 7, Code: "1\n2\n3\n4\n5\n6\n7", Text: "long"}

	want := "dir/b.txt:20-22\n> line 20 changed\n> line 21\n> line 22\nkeep them\n\n" +
		"dir/b.txt:20 (deleted)\n> line 20\nwhy gone?\n\n" +
		"a.txt:1-7 in main..HEAD\n> 1\n> 2\n> 3\n> 4\n> 5\n> …\nlong"
	if got := notesText(m.ws, []note{n, del, rev}); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}

	m.pv.anchor = &pos{a, 0}
	m.pv.cur = pos{textRow(t, m, 2, "n1"), 1}

	if _, _, err := m.pv.newNote(m); err == nil {
		t.Fatal("a note over two files")
	}
}

// TestSendNotes: C goes to the one agent of the worktree, never to a shell's
// prompt nor one that waits for an answer, and what fails comes back.
func TestSendNotes(t *testing.T) {
	m := allModel(t)
	n := textRow(t, m, 1, "line 20 changed")

	press(m, "C")

	if m.modal != nil {
		t.Fatal("sent nothing")
	}

	writeOn(t, m, n, "one")

	shell := agentIn(m.ws, "ended", "idle")
	shell.Program = "bash"

	for _, ss := range [][]proto.Session{{shell}, {agentIn(m.ws, "a", "exited")}, {agentIn(m.ws, "a", "blocked")}, {agentIn("/elsewhere", "a", "idle")}} {
		m.sessions = ss
		fire(m, m.pv.key(m, keyMsg("C")))

		if len(m.notes(m.ws)) != 1 || !m.msgErr {
			t.Fatalf("sent to %+v", ss)
		}

		m.msgErr = false
	}

	m.sessions = []proto.Session{agentIn(m.ws, "a", "idle"), agentIn(m.ws, "b", "running")}
	press(m, "C")

	if m.modal == nil || len(labels(m)) != 2 {
		t.Fatalf("two agents: %+v", m.modal)
	}

	press(m, "esc")

	sent := m.notes(m.ws)
	m.setNotes(m.ws, nil)
	writeOn(t, m, n+1, "two")
	m.Update(notesSentMsg{m.ws, "a", sent, errors.New("gone")})

	if ns := m.notes(m.ws); len(ns) != 2 || ns[0].Text != "one" || ns[1].Text != "two" {
		t.Fatalf("after a failure: %+v", ns)
	}
}

// TestSendNotesInput is what reaches the session: one paste, then ⏎.
func TestSendNotesInput(t *testing.T) {
	var got []proto.InputParams

	fakeDaemon(t, func(method, params string) proto.Response {
		if method == "session.input" {
			var p proto.InputParams

			_ = json.Unmarshal([]byte(params), &p) // a broken one shows below

			got = append(got, p)
		}

		return proto.Response{}
	})

	m := allModel(t)
	m.sessions = []proto.Session{agentIn(m.ws, "a", "idle")}
	writeOn(t, m, textRow(t, m, 1, "line 20 changed"), "one")

	cmd := m.sendNotesTo(m.ws, "a")
	if len(m.notes(m.ws)) != 0 {
		t.Fatal("a second C would send them again")
	}

	runInto(m, cmd)

	if len(got) != 2 {
		t.Fatalf("%d calls: %+v", len(got), got)
	}

	paste, enter := got[0], got[1]
	if paste.ID != "a" || paste.Paste != "dir/b.txt:20\n> line 20 changed\none" || !paste.Wake || enter.Text != "\r" {
		t.Fatalf("got %+v then %+v", paste, enter)
	}

	if m.msgErr || !strings.Contains(m.msg, "sent 1 note to a") {
		t.Fatalf("says %q", m.msg)
	}
}
