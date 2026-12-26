//go:build unix

package daemon

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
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

// TestInputRefusedWhenFull types into a program that reads nothing until its
// input is refused: once it reads again it gets all that was taken and none
// of what was refused.
func TestInputRefusedWhenFull(t *testing.T) {
	d := start(t)()
	defer d.Close()

	ws := t.TempDir()
	read, got := filepath.Join(ws, "read"), filepath.Join(ws, "got")

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{
		"sh", "-c", "stty raw -echo; echo READY; until [ -e read ]; do sleep 0.05; done; exec cat >got",
	}}, &s)
	call(t, "session.wait", proto.WaitParams{ID: s.ID, Match: "READY", Timeout: 15000}, nil)

	keys := slices.Repeat([]proto.Key{{Code: 'a', Text: "a"}}, 100)
	taken := 200_000 // more than a terminal holds
	call(t, "session.input", proto.InputParams{ID: s.ID, Paste: strings.Repeat("x", taken)}, nil)

	var err error

	for range 2 * feedQueue / len(keys) {
		if err = proto.Call("session.input", proto.InputParams{ID: s.ID, Text: "b", Keys: keys}, nil); err != nil {
			break
		}

		taken += 1 + len(keys)
	}

	if err == nil || !strings.Contains(err.Error(), proto.ErrInputFull) {
		t.Fatalf("a full queue answers %v", err)
	}

	mustWrite(t, read, "")

	size := func() int {
		b, _ := os.ReadFile(got) // not there until the program reads

		return len(b)
	}

	waitFor(t, "the program to read what was taken", func() bool { return size() >= taken })
	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "z"}, nil)
	waitFor(t, "input to be taken again", func() bool { return strings.HasSuffix(mustRead(t, got), "z") })

	if n := size(); n != taken+1 {
		t.Fatalf("the program read %d bytes, %d were taken", n, taken+1)
	}
}

// TestKittyFileFIFO has an app name a pipe as its image: reading one nobody
// writes to would hold the session, and the daemon with it.
func TestKittyFileFIFO(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "picture.png")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}

	read := make(chan [][]byte, 1)

	go func() {
		read <- kittyFile(map[string]string{"f": "100"}, [][]byte{[]byte(base64.StdEncoding.EncodeToString([]byte(pipe)))})
	}()

	select {
	case got := <-read:
		if got != nil {
			t.Errorf("a pipe comes to %q", got)
		}

	case <-time.After(10 * time.Second):
		t.Fatal("reading the image waits for a pipe")
	}
}

// TestSpawnTerminalImages has every session tell claude to draw its images,
// unless the user's environment or the session's own says otherwise.
func TestSpawnTerminalImages(t *testing.T) {
	const images = "CLAUDE_CODE_FORCE_TERMINAL_IMAGES"

	for _, c := range []struct {
		name, user string
		env        []string
		want       string
	}{
		{"nobody", "", nil, "images=1."},
		{"the user", images + "=0", nil, "images=0."},
		{"the session", images + "=0", []string{images + "=2"}, "images=2."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(images, "") // brings the test's own back
			_ = os.Unsetenv(images)

			if _, value, ok := strings.Cut(c.user, "="); ok {
				t.Setenv(images, value)
			}

			spec := proto.SessionSpec{ID: "s1", Workspace: t.TempDir(), Cmd: []string{"sh", "-c", "echo images=$" + images + "."}, Env: c.env}

			s, err := spawn(spec, 80, 24, func() {}, func() {})
			if err != nil {
				t.Fatal(err)
			}

			<-s.done

			if got := s.text(false, 0); got != c.want {
				t.Errorf("the session sees %q, want %q", got, c.want)
			}
		})
	}
}

// TestSpawnGraphicsAnew has a session start again under its id, as after a
// daemon restart: a client that drew the images of the one before is sent
// those of the new one, not only what changed since a number they both reached.
func TestSpawnGraphicsAnew(t *testing.T) {
	draw := `printf '\033_Ga=T,U=1,i=7,f=100,c=3,r=2;AAAA\033\\'; read end` // it stays: macOS may drop the output of one that exits at once
	spec := proto.SessionSpec{ID: "s1", Workspace: t.TempDir(), Cmd: []string{"sh", "-c", draw}}
	asks := proto.ScreenParams{Graphics: true, CellWidth: 10, CellHeight: 20}

	for range 2 {
		s, err := spawn(spec, 80, 24, func() {}, func() {})
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(s.kill)

		var scr proto.Screen

		waitFor(t, "the image drawn since "+strconv.Itoa(asks.GraphicsFrom), func() bool {
			scr = s.screen(asks)

			return strings.Contains(scr.Graphics, "a=T")
		})

		asks.GraphicsFrom = scr.GraphicsNext
	}
}
