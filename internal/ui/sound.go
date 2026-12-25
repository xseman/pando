package ui

import (
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// players play one audio file and exit; the first installed one is used.
var players = [][]string{{"paplay"}, {"pw-play"}, {"afplay"}, {"ffplay", "-nodisp", "-autoexit", "-loglevel", "quiet"}, {"mpv", "--no-video", "--really-quiet"}}

var player = sync.OnceValue(func() []string {
	for _, p := range players {
		if _, err := exec.LookPath(p[0]); err == nil {
			return p
		}
	}

	return nil
})

// playSound plays path in the background; without a player or a file it
// rings the terminal's bell instead, which the terminal turns into whatever
// the user configured there. Tests replace it.
var playSound = func(path string) {
	if p := player(); p != nil && path != "" {
		if _, err := os.Stat(path); err == nil {
			_ = startReaped(exec.Command(p[0], append(p[1:], path)...)) // best effort: a cue is not worth an error
			return
		}
	}

	_, _ = os.Stdout.WriteString("\a")
}

// cueFile is the desktop's own event sound for cue, so nothing ships with
// pando.
func cueFile(cue string) string {
	request := cue == "request"
	if runtime.GOOS == "darwin" {
		return "/System/Library/Sounds/" + ifElse(request, "Ping", "Glass") + ".aiff"
	}

	return "/usr/share/sounds/freedesktop/stereo/" + ifElse(request, "dialog-information", "complete") + ".oga"
}

const soundGap = time.Second // one cue per second, a batch of finishes is one sound

// soundFor is the cue a session list update deserves: "request" when a
// session out of view started waiting for an answer, "done" when one
// finished unseen, a run of a recurring job aside, "" otherwise. herdr plays these for background workspaces.
func (m *Model) soundFor(next []proto.Session) string {
	cue := ""

	for i := range next {
		s := &next[i]
		if s.ID == m.sess {
			continue
		}

		if i >= len(m.sessions) || m.sessions[i].ID != s.ID { // where it was, mostly
			if i = sessionAt(m.sessions, s.ID); i < 0 {
				continue
			}
		}

		old := &m.sessions[i]
		switch {
		case s.Status == "blocked" && old.Status != "blocked":
			return "request"
		case s.Attention && s.Status != "blocked" && !watching(s) && (!old.Attention || watching(old)): // its last job gone, what it left is news
			cue = "done"
		}
	}

	return cue
}

// sound plays the cue when sounds are on and the last one was a moment ago.
func (m *Model) sound(cue string) tea.Cmd {
	if cue == "" || !m.st.Settings.Sounds || time.Since(m.soundAt) < soundGap {
		return nil
	}

	m.soundAt = time.Now()

	return func() tea.Msg { playSound(cueFile(cue)); return nil }
}
