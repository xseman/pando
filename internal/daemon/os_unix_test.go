//go:build unix

package daemon

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/xseman/pando/internal/proto"
)

// detached starts a process without a controlling terminal.
func detached() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

func TestProgramOf(t *testing.T) {
	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{"/usr/bin/claude"}, "claude"},
		{[]string{"node", "/home/u/.local/bin/claude.js"}, "claude"},
		{[]string{"bash", "-l"}, "bash"},
		{[]string{}, ""},
	} {
		if got := programOf(c.argv); got != c.want {
			t.Errorf("programOf(%v) = %q, want %q", c.argv, got, c.want)
		}
	}
}

// A job the shell left running in a process group of its own holds the
// terminal open; a kill gives up on it rather than hang, and so does stop.
func TestKillLeavesDetachedJob(t *testing.T) {
	d := start(t)()
	defer d.Close()

	dir := t.TempDir()
	pidf := filepath.Join(dir, "pid")

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": dir, "cmd": []string{"sh", "-c", "set -m; sleep 30 & echo $! > " + pidf + "; sleep 30"}}, &s)

	var pid int

	waitFor(t, "the job to start", func() bool {
		b, err := os.ReadFile(pidf)
		pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))

		return err == nil && pid > 0
	})
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })

	done := make(chan error, 1)

	go func() { done <- proto.Call("session.kill", map[string]string{"id": s.ID}, nil) }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}

	case <-time.After(15 * time.Second):
		t.Fatal("kill hung on a job holding the terminal")
	}
}

// An agent that is the session's own process and suspends itself on ctrl+z
// (claude) has no shell to run fg in: the daemon continues it.
func TestSuspendedSessionContinues(t *testing.T) {
	d := start(t)()
	defer d.Close()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sh", "-c", "trap 'echo BACK' CONT; echo READY; while :; do sleep 0.1; done"}}, &s)
	call(t, "session.wait", proto.WaitParams{ID: s.ID, Match: "READY", Timeout: 15000}, &s)

	call(t, "session.input", proto.InputParams{ID: s.ID, Keys: []proto.Key{{Code: 'z', Mod: int(uv.ModCtrl)}}}, nil)

	call(t, "session.wait", proto.WaitParams{ID: s.ID, Match: "BACK", Timeout: 15000}, &s)
}

// Keys typed into a session whose program takes none, failed and still listed
// or alive and not reading, hold up neither the sender nor the other sessions.
func TestInputNobodyReads(t *testing.T) {
	d := start(t)()
	defer d.Close()

	for name, script := range map[string]string{"failed": "exit 3", "busy": "stty raw; echo READY; sleep 60"} {
		var s proto.Session
		call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sh", "-c", script}}, &s)
		waitFor(t, "the program to stop reading", func() bool {
			var text string

			call(t, "session.get", map[string]string{"id": s.ID}, &s)
			call(t, "session.read", proto.ReadParams{ID: s.ID}, &text)

			return s.Status == "exited" || strings.Contains(text, "READY")
		})

		done := make(chan error, 1)

		go func() {
			for range 3 {
				p := proto.InputParams{ID: s.ID, Keys: []proto.Key{{Code: 'a', Text: "a"}}, Paste: strings.Repeat("x", 200_000)}
				if err := proto.Call("session.input", p, nil); err != nil {
					done <- err
					return
				}
			}

			time.Sleep(time.Second) // a tick of the daemon looks at every session

			done <- proto.Call("session.list", nil, new([]proto.Session))
		}()

		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}

		case <-time.After(15 * time.Second):
			t.Fatalf("%s: the daemon answers nobody", name)
		}
	}
}
