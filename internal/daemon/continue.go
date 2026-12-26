package daemon

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"github.com/xseman/pando/internal/proto"
)

// continueText is what session.continue tells an agent: its conversation has
// the turn, but not how far the command it was at got.
const continueText = "Pando restarted and cut off your last turn. Continue where you stopped. " +
	"First check what the interrupted command already did, and do not repeat it blindly."

// busy is what session s's agent is at, in Interrupted's words, "" for
// nothing a restart now would cut off.
func (s *session) busy(now time.Time) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case s.asleep, s.exited:
		return ""
	case now.Sub(s.started) < startGrace && s.inputAt.IsZero(): // its agent draws itself, which looks like work
		return s.cut[0]
	case len(s.spec.Resume) == 0, s.status == "idle":
		return ""
	case s.onShell():
		return "shell"
	}

	return s.status
}

// setCut notes what a restart would cut off now, and what one did. That goes
// from a session whose agent did not come back: a shell has nothing to go on
// with. It reports a change worth saving, which clients show too.
func (s *session) setCut(now time.Time) bool {
	busy := s.busy(now)

	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.spec.Resume) == 0 && now.Sub(s.started) >= startGrace {
		s.spec.Interrupted = ""
	}

	was := s.cut
	s.cut = [2]string{busy, s.spec.Interrupted}

	return was != s.cut
}

// atPrompt reports the session's agent in front, waiting for input. One still
// loading is as quiet, so where its rules know its prompt the screen has to
// show that; the ❯ of the shell it was started from is no input box.
func (s *session) atPrompt() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.status != "idle" || len(s.spec.Resume) == 0 {
		return false
	}

	r := agentRules[s.screenProg]
	if r.idlePrompt {
		return inputBox(strings.Split(s.emu.String(), "\n")) >= 0
	}

	return len(r.idle) == 0 || s.seen == "idle"
}

// continueSession tells session id's agent to go on with what a restart cut
// off. It wakes one asleep, and waits up to wakeWait for the prompt: right
// after the restart the agent is not back yet, and what is typed before is
// lost. Whoever types first clears Interrupted, so no agent is told twice.
func (d *Daemon) continueSession(id string) (proto.Session, error) {
	s, err := d.session(id)
	if err != nil {
		return proto.Session{}, err
	}

	info := s.info()
	nothing := fmt.Errorf("session %s has nothing to continue: no restart cut it off, or it went on since", info.ID)

	if info.Interrupted == "" { // before it wakes for nothing
		return info, nothing
	}

	if info, err = d.wakeSession(info.ID); err != nil {
		return info, err
	}

	ready := false

	for deadline := time.Now().Add(wakeWait); !ready; time.Sleep(100 * time.Millisecond) {
		if s, err = d.session(info.ID); err != nil { // woken, it is another one under its id
			return info, err
		}

		info, ready = s.info(), s.atPrompt()

		if !ready && (info.Status == "blocked" || info.Status == "exited" || time.Now().After(deadline)) {
			return info, fmt.Errorf("session %s was not told to continue: %s is not at its prompt (%s)", info.ID, cmp.Or(info.Program, info.Agent), info.Status)
		}
	}

	s.mu.Lock()
	cut := s.spec.Interrupted
	s.spec.Interrupted = "" // before the text clears it: a second call meanwhile finds nothing
	s.mu.Unlock()

	if cut == "" {
		return info, nothing
	}

	if err := submit(s, continueText); err != nil {
		s.mu.Lock()
		s.spec.Interrupted = cut
		s.mu.Unlock()

		return info, err
	}

	return s.info(), nil
}
