package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// cutIn is agentIn at its prompt again after a restart cut it off at what.
func cutIn(ws, id, what string) proto.Session {
	s := agentIn(ws, id, "idle")
	s.Interrupted = what

	return s
}

// contBox is m's box of interrupted sessions, past the moment it is deaf; nil
// when it is not open.
func contBox(m *Model) *contForm {
	if m.modal == nil {
		return nil
	}

	f, _ := m.modal.form.(*contForm)
	if f != nil && !f.deaf.IsZero() {
		f.deaf = time.Now().Add(-time.Minute)
	}

	return f
}

// daemonCalls runs cmd against a daemon that answers everything, and returns
// the calls it got, sorted.
func daemonCalls(t *testing.T, cmd tea.Cmd) []string {
	t.Helper()

	got := make(chan string, 16)

	fakeDaemon(t, func(method, params string) proto.Response {
		got <- method + " " + params
		return proto.Response{}
	})

	runAll(cmd)
	close(got)

	var calls []string
	for c := range got {
		calls = append(calls, c)
	}

	slices.Sort(calls)

	return calls
}

// TestContinueBox: the sessions a restart cut off are asked about once, those
// in a turn ticked and on top. What is typed as the box comes up was for what
// it covers, and does nothing.
func TestContinueBox(t *testing.T) {
	m := testModelSized(t, 100, 24)

	there, unnamed, limit := cutIn(m.ws, "box:a3", "running"), cutIn(m.ws, "a4", "running"), cutIn(m.ws, "a5", "running")
	there.Name, unnamed.Name = "shop_docs", ""
	limit.HitLimit = &proto.HitLimit{Message: "limit"}

	gone := cutIn(m.ws, "a6", "running")
	gone.Status = "exited"

	m.Update(sessionsMsg{cutIn(m.ws, "a1", "blocked"), cutIn(m.ws, "a2", "shell"), there, unnamed, limit, gone, agentIn(m.ws, "a7", "idle")})

	out := ansi.Strip(checkWidths(t, m))
	for _, row := range []string{
		"A restart cut off 5 sessions",
		"[x] box:shop_docs   claude   working",
		"[x] " + pad(filepath.Base(m.ws)+"/claude", 13, false) + "   claude   working",
		"[ ] a1              claude   waiting for an answer",
		"[ ] a2              claude   background command",
		"[ ] a5              claude   limit",
		"Not now    Continue (2)",
	} {
		if !strings.Contains(out, row) {
			t.Fatalf("no %q in\n%s", row, out)
		}
	}

	if _, cmd := m.Update(keyMsg("enter")); cmd != nil || m.modal == nil {
		t.Fatal("⏎ typed as the box came up answered it")
	}

	f := contBox(m)
	press(m, "j", "j", "space", "k", "space") // a1 as well, the unnamed one not

	_, cmd := m.Update(keyMsg("enter"))
	if m.modal != nil {
		t.Fatal("answered, the box stays")
	}

	want := []string{
		`session.continue {"id":"a1"}`,
		`session.continue {"id":"box:a3"}`,
		`state.set {"offered":["box:a3","a4","a1","a2","a5"]}`,
	}
	if got := daemonCalls(t, cmd); !slices.Equal(got, want) {
		t.Fatalf("ticked %v, called\n%s\nwant\n%s", f.on, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	m.Update(sessionsMsg(slices.Clone(m.sessions)))

	if m.modal != nil {
		t.Fatal("asked about the same sessions again")
	}
}

// TestContinueLater: Not now leaves them interrupted, to ask again from the
// palette or after the next restart, and answers for every TUI.
func TestContinueLater(t *testing.T) {
	m := testModelSized(t, 100, 24)
	ss := sessionsMsg{cutIn(m.ws, "a1", "running"), cutIn(m.ws, "a2", "running")}
	m.Update(ss)

	contBox(m)

	_, cmd := m.Update(tea.MouseClickMsg{X: 1, Y: 1, Button: tea.MouseLeft}) // beside the box, as esc
	if got := daemonCalls(t, cmd); m.modal != nil || !slices.Equal(got, []string{`state.set {"offered":["a1","a2"]}`}) {
		t.Fatalf("a click beside the box: %q, open %v", got, m.modal != nil)
	}

	asked := m.st
	asked.Offered = nil
	m.Update(stateMsg(asked)) // the daemon started again

	if contBox(m) == nil {
		t.Fatal("not asked after a restart")
	}

	asked.Offered = []string{"a1", "a2"}
	m.Update(stateMsg(asked)) // another TUI got the answer

	if m.modal != nil {
		t.Fatal("answered elsewhere, the box stays")
	}

	i := slices.IndexFunc(m.commands(), func(it item) bool { return it.label == "Sessions: Continue interrupted…" })
	if i < 0 {
		t.Fatal("no command in the palette")
	}

	m.commands()[i].run(m)
	m.Update(ss) // stays, whatever changes meanwhile

	if f := contBox(m); f == nil || f.count() != 2 {
		t.Fatalf("the palette's box: %+v", f)
	}

	ss[0].Interrupted = "" // somebody typed into it
	m.Update(ss)

	if f := contBox(m); f == nil || len(f.rows) != 1 {
		t.Fatalf("one went on: %+v", f)
	}

	ss[1].Interrupted = ""
	m.Update(ss)

	if m.modal != nil {
		t.Fatal("nothing left to ask, the box stays")
	}

	if slices.ContainsFunc(m.commands(), func(it item) bool { return it.label == "Sessions: Continue interrupted…" }) {
		t.Fatal("the palette offers to continue nothing")
	}
}

// TestContinueMouse: a click ticks a row or takes its tick, a button runs, and
// with nothing ticked Continue does nothing. Rows that do not fit scroll.
func TestContinueMouse(t *testing.T) {
	m := testModelSized(t, 100, 12)

	var ss sessionsMsg
	for _, id := range []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9"} {
		ss = append(ss, cutIn(m.ws, id, "running"))
	}

	m.Update(ss)

	f := contBox(m)

	clickText := func(text string) tea.Cmd {
		t.Helper()

		for y, l := range strings.Split(ansi.Strip(checkWidths(t, m)), "\n") {
			if at := strings.Index(l, text); at >= 0 {
				_, cmd := m.Update(tea.MouseClickMsg{X: ansi.StringWidth(l[:at]), Y: y, Button: tea.MouseLeft})
				return cmd
			}
		}

		t.Fatalf("no %q on screen", text)

		return nil
	}

	clickText("] a1")

	if f.count() != 8 || f.ticked(0) {
		t.Fatalf("a click on the first row leaves %d ticked", f.count())
	}

	m.Update(tea.MouseWheelMsg{X: 50, Y: 5, Button: tea.MouseWheelDown})
	clickText("] a9")

	if f.count() != 7 || f.ticked(8) {
		t.Fatalf("a click on the last row, scrolled to, leaves %d ticked", f.count())
	}

	press(m, "a", "a") // all, then none

	if cmd := clickText("Continue (0)"); cmd != nil || m.modal == nil {
		t.Fatal("Continue runs with nothing ticked")
	}

	clickText("Not now")

	if m.modal != nil {
		t.Fatal("Not now leaves the box")
	}
}
