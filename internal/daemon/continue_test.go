package daemon

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xseman/pando/internal/proto"
)

// turnAgent boots a daemon that knows myagent, a stand-in agent whose input
// says what it is at: a turn (work), a question (ask) or a command left in
// the background. Brought back after a restart, it loads in silence for
// longer than a session has to be quiet to be idle, and only then draws its
// prompt. The func returned starts one in ws, in a shell, and gives it line
// at its prompt; it answers the session's id.
func turnAgent(t *testing.T) (d *Daemon, boot func() *Daemon, told func(ws, line string) string) {
	t.Helper()
	needProc(t)

	agentRules["myagent"] = rules{idle: []string{"ready>"}, running: []string{"working"}, blocked: []string{"allow this?"}}

	t.Cleanup(func() { delete(agentRules, "myagent") })

	boot = start(t)
	d = boot()

	d.mu.Lock()
	d.state.Resume = map[string][]string{"myagent": {"./myagent", "2.5"}}
	err := d.saveConfig() // a restart reads it back
	d.mu.Unlock()

	if err != nil {
		t.Fatal(err)
	}

	return d, boot, func(ws, line string) string {
		t.Helper()
		mustScript(t, filepath.Join(ws, "myagent"), `#!/bin/sh
sleep "${1:-0}"
while echo "ready>"; read -r line; do
	case $line in
	work) echo working; sleep 300 ;;
	ask) echo "allow this?"; sleep 300 ;;
	background) sh -c "sleep 300; :" & ;;
	*) echo "GOT $line" ;;
	esac
done
`)

		var s proto.Session
		call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{"sh"}}, &s)
		call(t, "session.input", proto.InputParams{ID: s.ID, Text: "./myagent\r"}, nil)
		waitFor(t, "the agent's prompt", func() bool { return strings.Contains(readScreen(t, s.ID), "ready>") })
		call(t, "session.input", proto.InputParams{ID: s.ID, Text: line + "\r"}, nil)

		return s.ID
	}
}

// savedBusy is what d's state.json says each session is at: what is left of a
// daemon that is killed.
func savedBusy(t *testing.T, d *Daemon) map[string]string {
	t.Helper()

	var st proto.Saved
	if err := json.Unmarshal([]byte(mustRead(t, d.statePath)), &st); err != nil {
		t.Fatal(err)
	}

	return st.Busy
}

// busyAt has d, which is closed, find sessions ids at what when it starts
// again.
func busyAt(t *testing.T, d *Daemon, what string, ids ...string) {
	t.Helper()

	var st map[string]any
	if err := json.Unmarshal([]byte(mustRead(t, d.statePath)), &st); err != nil {
		t.Fatal(err)
	}

	busy := map[string]string{}
	for _, id := range ids {
		busy[id] = what
	}

	st["busy"] = busy

	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}

	mustWrite(t, d.statePath, string(b))
}

// cutOffAt has a restart find s cut off at what.
func cutOffAt(s *session, what string) {
	s.mu.Lock()
	s.spec.Interrupted = what
	s.mu.Unlock()
}

// interrupted is what session.get says a restart cut off in session id.
func interrupted(t *testing.T, id string) string {
	t.Helper()

	var s proto.Session
	call(t, "session.get", map[string]string{"id": id}, &s)

	return s.Interrupted
}

// TestInterrupted: state.json says what each agent is at as it happens, so a
// daemon that is killed leaves it too, and after a restart the session does.
// Another restart right after forgets none of it, nor takes the agents coming
// back for work.
func TestInterrupted(t *testing.T) {
	d, boot, told := turnAgent(t)

	shared := t.TempDir() // without ids, both sessions there come back to its latest conversation
	sessions := []struct{ id, saved, after string }{
		{told(t.TempDir(), "work"), "running", "running"},
		{told(t.TempDir(), "ask"), "blocked", "blocked"},
		{told(t.TempDir(), "background"), "shell", "shell"},
		{told(t.TempDir(), "hello"), "", ""},
		{told(shared, "work"), "running", "running"},
		{told(shared, "work"), "running", ""},
	}

	call(t, "session.wait", proto.WaitParams{ID: sessions[3].id, Timeout: 30000}, nil) // its turn over

	for _, s := range sessions {
		waitFor(t, "state.json to say "+s.saved+" of session "+s.id, func() bool { return savedBusy(t, d)[s.id] == s.saved })

		if got := interrupted(t, s.id); got != "" {
			t.Errorf("session %s says a restart cut off %q before there was one", s.id, got)
		}
	}

	for _, restart := range []string{"a restart", "another right after"} {
		d.Close()

		d.mu.Lock()
		err := d.save() // for a client whose call came just before, with the agents dead
		d.mu.Unlock()

		if err != nil {
			t.Fatal(err)
		}

		d = boot()

		for _, s := range sessions {
			if got := interrupted(t, s.id); got != s.after {
				t.Errorf("after %s session %s says %q was cut off, want %q", restart, s.id, got, s.after)
			}
		}
	}

	d.Close()
}

// TestInterruptedShell: a session whose agent has not come back by startGrace
// has nothing left to go on with; until then it may.
func TestInterruptedShell(t *testing.T) {
	now := time.Now()
	s := &session{started: now, status: "idle", spec: proto.SessionSpec{Interrupted: "running"}}

	for _, c := range []struct {
		after time.Duration
		want  string
	}{{startGrace / 2, "running"}, {startGrace, ""}} {
		if changed := s.setCut(now.Add(c.after)); !changed || s.spec.Interrupted != c.want {
			t.Errorf("%s after the start: changed %v, %q cut off, want %q", c.after, changed, s.spec.Interrupted, c.want)
		}
	}
}

// TestContinue: an agent a restart cut off is told to go on once it is back
// at its prompt, by the first of two clients that ask; an asleep one wakes
// for it. One somebody typed into since, or that did nothing, is not told.
func TestContinue(t *testing.T) {
	d, boot, told := turnAgent(t)

	working := []string{told(t.TempDir(), "work"), told(t.TempDir(), "work"), told(t.TempDir(), "work")}
	idle := told(t.TempDir(), "hello")

	call(t, "session.wait", proto.WaitParams{ID: idle, Timeout: 30000}, nil) // its turn over

	for _, id := range working {
		waitFor(t, "session "+id+" to work", func() bool { return savedBusy(t, d)[id] == "running" })
	}

	d.Close()

	d = boot()
	defer d.Close()

	cut, sleeper, typed := working[0], working[1], working[2]
	call(t, "session.input", proto.InputParams{ID: typed, Text: "x"}, nil)

	for _, id := range []string{typed, idle} {
		if err := proto.Call("session.continue", map[string]string{"id": id}, nil); err == nil || !strings.Contains(err.Error(), "nothing to continue") {
			t.Errorf("continue session %s, typed into or idle: %v", id, err)
		}
	}

	errs := make(chan error, 2)

	for range cap(errs) {
		go func() { errs <- proto.Call("session.continue", map[string]string{"id": cut}, nil) }()
	}

	if a, b := <-errs, <-errs; (a == nil) == (b == nil) {
		t.Fatalf("two clients continued one session: %v and %v, want one refused", a, b)
	}

	waitFor(t, "the agent to be told", func() bool { return strings.Contains(readScreen(t, cut), "GOT Pando restarted") })

	scr := readScreen(t, cut)
	if strings.Count(scr, "GOT") != 1 || strings.Index(scr, "ready>") > strings.Index(scr, "Pando restarted") {
		t.Fatalf("told twice, or before the agent had its prompt:\n%s", scr)
	}

	waitFor(t, "the other agent to be back", func() bool { return strings.Contains(readScreen(t, sleeper), "ready>") })
	call(t, "session.sleep", map[string]string{"id": sleeper}, nil)

	if got := interrupted(t, sleeper); got != "running" {
		t.Fatalf("asleep it says %q was cut off, want running", got)
	}

	call(t, "session.continue", map[string]string{"id": sleeper}, nil)
	waitFor(t, "the woken agent to be told", func() bool { return strings.Contains(readScreen(t, sleeper), "GOT Pando restarted") })

	if a, b := interrupted(t, cut), interrupted(t, sleeper); a != "" || b != "" {
		t.Fatalf("told to go on, they still say %q and %q were cut off", a, b)
	}
}
