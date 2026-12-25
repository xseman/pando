package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// waiting is a session of the model's worktree in the given status, last
// changed ago before now.
func waiting(m *Model, id, status string, ago time.Duration) proto.Session {
	return proto.Session{
		SessionSpec: proto.SessionSpec{ID: id, Workspace: m.ws, Agent: "claude"},
		Status:      status, Updated: time.Now().Add(-ago),
	}
}

// TestNextAlarm walks the sessions waiting on the user with alt+a: blocked,
// then failed, then done, the longest waiting first in each, round again.
func TestNextAlarm(t *testing.T) {
	m := testModel(t)
	done := waiting(m, "done", "idle", time.Hour)
	done.Attention = true
	m.sessions = append(m.sessions, done,
		waiting(m, "late", "blocked", time.Minute),
		waiting(m, "early", "blocked", time.Hour),
		waiting(m, "failed", "exited", 2*time.Hour),
		waiting(m, "working", "running", time.Hour),
		waiting(m, "asleep", "asleep", time.Hour))

	var got []string

	for range 5 {
		press(m, "alt+a")
		got = append(got, m.sess)
	}

	if want := []string{"early", "late", "failed", "done", "early"}; !slices.Equal(got, want) {
		t.Fatalf("alt+a went through %q, want %q", got, want)
	}
}

// TestNextAlarmNoneWaiting leaves the session on screen where it is.
func TestNextAlarmNoneWaiting(t *testing.T) {
	m := testModel(t)
	was := m.sess

	press(m, "alt+a")

	if m.sess != was || len(m.alarms()) != 0 {
		t.Fatalf("nothing waits, but session %q is on screen, was %q", m.sess, was)
	}
}

// TestNextAlarmBehindAFile: a session behind an open file is not on screen: it
// waits as any other.
func TestNextAlarmBehindAFile(t *testing.T) {
	m := testModel(t)
	m.switchSession("s1")
	fire(m, m.openFile(filepath.Join(m.ws, "README.md"), false))
	m.sessions = []proto.Session{waiting(m, "s1", "blocked", time.Hour), waiting(m, "s2", "blocked", time.Minute)}

	if s, more := m.nextUp(); s == nil || s.ID != "s1" || more != 1 {
		t.Fatalf("next up is %+v and %d more, want s1 and one", s, more)
	}

	press(m, "alt+a")

	if m.sess != "s1" || !m.showsSession() {
		t.Fatalf("alt+a goes to %q, on screen %v", m.sess, m.showsSession())
	}
}

// TestSpinner turns a working session's ⠴ a frame per spinMsg, which go on
// only while one works: a plain shell does with a program other than itself
// in front.
func TestSpinner(t *testing.T) {
	m := testModel(t)
	set := func(status, program string) {
		m.Update(sessionsMsg{{SessionSpec: proto.SessionSpec{ID: "s1", Workspace: m.ws, Agent: "shell"}, Program: program, Status: status}})
	}

	set("running", "fish")

	if m.spinWake {
		t.Fatal("a shell echoing at its prompt does not turn")
	}

	set("running", "make")

	var got strings.Builder

	for range len(spinFrames) + 1 {
		if !m.spinWake {
			t.Fatal("the ticker goes on while it works")
		}

		g, _ := m.tabGlyph(m.sessions[0])
		got.WriteString(strings.TrimSpace(g))
		m.Update(spinMsg{})
	}

	if got.String() != "⠴⠦⠖⠲⠴" {
		t.Fatalf("turns %s", got.String())
	}

	set("idle", "make")
	m.Update(spinMsg{})

	if m.spinWake {
		t.Fatal("the ticker stops with the work")
	}
}

// TestSpinnerUnseen: with no ⠴ on screen a spinMsg gives the last frame again
// and sends no other, till a message comes that may bring one back.
func TestSpinnerUnseen(t *testing.T) {
	m := sessionsModel(t, 3)
	tabs := m.sessTabs
	turn := func() string {
		m.Update(spinMsg{})

		return m.View().Content
	}

	shown := m.View().Content
	if turn() == shown || !m.spinWake {
		t.Fatalf("a ⠴ on screen turns on: ticker %v", m.spinWake)
	}

	m.side, m.sessTabs = viewFiles, nil
	m.Update(tickMsg{})

	hidden := m.View().Content
	_ = turn() // the frame before it had one

	if turn() != hidden || m.spinWake {
		t.Fatalf("nothing turns, and the ticker rests: ticker %v", m.spinWake)
	}

	m.side, m.sessTabs = viewAgents, tabs
	m.Update(tickMsg{})

	shown = m.View().Content
	if !m.spinWake || turn() == shown || !m.spinWake {
		t.Fatalf("back on screen, it turns: ticker %v", m.spinWake)
	}
}

// TestTurnedNothingOwedFrame: a spinMsg and a blinkMsg with nothing to turn
// give the last frame again, but not one that a message before them, not
// drawn yet, has changed.
func TestTurnedNothingOwedFrame(t *testing.T) {
	for _, idle := range []tea.Msg{spinMsg{}, blinkMsg{}} {
		m := testModel(t)
		m.flash("copied preview", false)

		if !strings.Contains(m.View().Content, "copied preview") {
			t.Fatal("the note is not shown")
		}

		m.msgAt = time.Time{} // long expired
		m.Update(tickMsg{})
		m.Update(idle)

		if strings.Contains(m.View().Content, "copied preview") {
			t.Fatalf("%T hides that the note expired", idle)
		}
	}
}

// TestTurnedNothingByTheClock: what only time changes, a note's end and the
// projects that settle once the pointer rests, is drawn by the next spinMsg
// or blinkMsg, with nothing to turn too.
func TestTurnedNothingByTheClock(t *testing.T) {
	for _, idle := range []tea.Msg{spinMsg{}, blinkMsg{}} {
		m := testModel(t)
		m.flash("copied preview", false)
		m.View()

		m.msgAt, m.drawnAt = m.msgAt.Add(-time.Minute), m.drawnAt.Add(-time.Minute)
		m.Update(idle)

		if strings.Contains(m.View().Content, "copied preview") {
			t.Fatalf("%T: the note stays past its time", idle)
		}

		m.ag.kept = map[string]bool{} // held, and nothing holds it now
		m.focus = onMain
		m.Update(idle)

		if m.due != everything {
			t.Fatalf("%T: the list settled, the frame did not", idle)
		}

		m.View()
		m.Update(idle)

		if m.due != (frameChange{}) {
			t.Fatalf("%T: nothing changed, yet the frame is drawn again", idle)
		}
	}
}
