//go:build unix

package main

import (
	"encoding/json"
	"flag"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/cvt"
	"github.com/creack/pty"
	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
)

// The test binary doubles as pando, so the TUI can autostart `pando serve`.
func TestMain(m *testing.M) {
	if os.Getenv("PANDO_TEST_MAIN") == "1" {
		main()
		os.Exit(0)
	}

	os.Exit(m.Run())
}

// mustWrite writes a file and the directories above it, or fails the test.
func mustWrite(t *testing.T, path, content string) {
	t.Helper()

	_ = os.MkdirAll(filepath.Dir(path), 0o755) // a failing WriteFile names the path
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// mustGit runs a git command in root, or fails the test naming the command.
func mustGit(t *testing.T, root string, args ...string) {
	t.Helper()

	if _, err := git.Run(root, args...); err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
}

// TestE2E drives the real TUI in a PTY, rendered by pando's own emulator.
func TestE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("e2e")
	}
	// Both are t.TempDir: /tmp/TestE2E<digits>/001 keeps the socket under it
	// well inside the ~104-byte sun_path cap, and removal is a cleanup, so the
	// shutdown registered below runs before either directory goes.
	run, tmp := t.TempDir(), t.TempDir()
	repo := filepath.Join(tmp, "repo")
	mustWrite(t, filepath.Join(repo, "README.md"), "# e2e\n")
	mustWrite(t, filepath.Join(repo, "src", "a.go"), "package a\n")

	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"config", "user.email", "t@t"}, {"config", "user.name", "t"}, {"add", "-A"}, {"commit", "-qm", "init"}} {
		mustGit(t, repo, args...)
	}

	mustWrite(t, filepath.Join(repo, "README.md"), "# e2e changed\n")
	// Pin the default that depends on installed fonts, and give the session
	// picker a harness that is installed everywhere.
	mustWrite(t, filepath.Join(tmp, "cfg", "config.toml"), "icons = \"ascii\"\n\n[agents]\ne2e = [\"sh\"]\n")

	env := []string{
		"PANDO_TEST_MAIN=1", "PANDO_RUNTIME_DIR=" + run, "PANDO_CONFIG_DIR=" + filepath.Join(tmp, "cfg"),
		"PANDO_DATA_DIR=" + filepath.Join(tmp, "data"), "SHELL=/bin/sh", "PS1=pando$ ", "HISTFILE=/dev/null",
		"TERM=xterm-256color", "HOME=" + tmp, "PATH=" + os.Getenv("PATH"),
	}
	t.Setenv("PANDO_RUNTIME_DIR", run)
	// Registered after TempDir, so it runs first: the daemon and its sessions
	// must be gone before the directory is removed.
	t.Cleanup(func() {
		_ = proto.Call("shutdown", nil, nil) // no daemon left to stop is the goal
		for i := 0; i < 50 && proto.Call("ping", nil, nil) == nil; i++ {
			time.Sleep(50 * time.Millisecond)
		}

		time.Sleep(300 * time.Millisecond) // sessions exit after the listener closes
	})

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(exe)
	cmd.Dir, cmd.Env = repo, env

	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: 100, Rows: 30})
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = f.Close() }()

	var mu sync.Mutex

	emu := cvt.NewEmulator(100, 30)
	go func() { _, _ = io.Copy(f, emu) }() // answers the TUI's terminal queries
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, err := f.Read(buf)

			mu.Lock()
			_, _ = emu.Write(buf[:n]) // the emulator absorbs anything
			mu.Unlock()

			if err != nil {
				return
			}
		}
	}()

	screen := func() string { mu.Lock(); defer mu.Unlock(); return emu.String() }
	wait := func(what string) {
		t.Helper()

		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			if strings.Contains(screen(), what) {
				return
			}
		}

		t.Fatalf("screen never showed %q:\n%s", what, screen())
	}
	send := func(s string) {
		t.Helper()

		if _, err := f.WriteString(s); err != nil {
			t.Fatalf("write %q to the pty: %v", s, err)
		}

		time.Sleep(150 * time.Millisecond)
	}

	wait("Sessions")
	send("\x1be") // alt+e: the files
	wait("README.md")
	wait("M")           // git decoration arrives asynchronously
	send("\x1b[103;6u") // ⌃⇧g, as the kitty keyboard protocol sends it
	wait("Changes")
	send("j") // the Changes header; keys skip the message box and buttons
	send("j")
	send("\r") // stage README.md
	wait("Staged")
	send("c")
	send("e2e commit")
	send("\r")
	wait("committed")

	if out, _ := exec.Command("git", "-C", repo, "log", "--oneline", "-1").Output(); !strings.Contains(string(out), "e2e commit") {
		t.Fatalf("commit missing: %s", out)
	}

	send("\x1b")       // esc: back, Sessions in the panel
	send("\x1b[48;5u") // ⌃0: the keyboard to it
	send("n")          // a new session asks which harness: sh, as e2e
	wait("e2e")
	send("e2e\r")
	wait("pando$")
	send("echo E2E_$((40+2)) Upper\r")
	wait("E2E_42 Upper")

	send("\x1b[48;5u")
	send("\x10")            // ctrl+p quick open, from the panel
	wait("Sessions   Text") // quick open's tabs
	send("a.go\r")
	wait("package a")

	send("\x1be") // alt+e: the file opened has the keyboard, Files takes it back
	send("q")     // no text there: q asks before quitting
	wait("Close pando?")
	send("\r") // Close: the TUI exits, the daemon keeps the session

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("tui exit: %v", err)
		}

	case <-time.After(5 * time.Second):
		t.Fatalf("tui did not quit:\n%s", screen())
	}

	var ss []proto.Session
	if err := proto.Call("session.list", nil, &ss); err != nil || len(ss) != 1 || ss[0].Agent != "e2e" {
		t.Fatalf("session survives the TUI: %+v %v", ss, err)
	}

	var text string
	if err := proto.Call("session.read", map[string]any{"id": ss[0].ID}, &text); err != nil {
		t.Fatalf("session.read: %v", err)
	}

	if !strings.Contains(text, "E2E_42") {
		t.Fatalf("session output: %q", text)
	}
}

// TestInstance takes a leading --instance off the arguments into the
// environment the daemon and its sessions inherit, over the runtime directory
// a session's commands inherit, and refuses a name that is no path segment.
// A session that takes seconds to end must not leave the next pando without a
// daemon: stop waits for it.
func TestStopThenStart(t *testing.T) {
	if testing.Short() {
		t.Skip("e2e")
	}

	run, tmp := t.TempDir(), t.TempDir()
	repo := filepath.Join(tmp, "repo")
	mustWrite(t, filepath.Join(repo, "README.md"), "# stop\n")
	mustGit(t, repo, "init", "-q", "-b", "main")

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	pando := func(args ...string) {
		t.Helper()

		cmd := exec.Command(exe, args...)
		cmd.Dir, cmd.Env = repo, []string{
			"PANDO_TEST_MAIN=1", "PANDO_RUNTIME_DIR=" + run, "PANDO_CONFIG_DIR=" + filepath.Join(tmp, "cfg"),
			"PANDO_DATA_DIR=" + filepath.Join(tmp, "data"), "SHELL=/bin/sh", "HOME=" + tmp, "PATH=" + os.Getenv("PATH"),
		}

		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("pando %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}

	pando("project", "add", repo)
	pando("session", "new", "--ws", repo, "--", "sh", "-c", `trap '' HUP; echo "$XDG_RUNTIME_DIR" >dir; while :; do sleep 1; done`)

	// That environment names no runtime directory, as an ssh without PAM does:
	// the session has the user's all the same.
	t.Setenv("XDG_RUNTIME_DIR", "")

	want := proto.UserDir() + "\n"

	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		got, _ := os.ReadFile(filepath.Join(repo, "dir")) // not there yet
		if string(got) == want {
			break
		}

		if time.Now().After(deadline) {
			t.Fatalf("the session's runtime directory is %q, want %q", got, want)
		}
	}

	pando("stop")
	pando("project", "ls")
	pando("stop")
}

// TestContinueSessions: with no ID those that were in a turn are told to go on,
// not one that waited for an answer nor one at its plan limit. One that cannot
// be told does not keep the next from it.
func TestContinueSessions(t *testing.T) {
	t.Setenv("PANDO_RUNTIME_DIR", t.TempDir())

	ln, err := net.Listen("unix", proto.SocketPath())
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = ln.Close() }()

	told := make(chan string, 8)

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}

			var req proto.Request

			_ = json.NewDecoder(c).Decode(&req) // a broken request gets the error below
			params := string(req.Params)

			switch {
			case req.Method == "session.list":
				_, _ = io.WriteString(c, `{"result":[{"id":"a","interrupted":"running"},{"id":"b","interrupted":"blocked"},{"id":"c"},`+
					`{"id":"d","interrupted":"running","hit_limit":{}},{"id":"e","interrupted":"running"}]}`)

			case strings.Contains(params, `"a"`):
				_, _ = io.WriteString(c, `{"error":"a is not at its prompt"}`)
			default:
				told <- req.Method + params

				_, _ = io.WriteString(c, `{"result":{}}`)
			}

			_ = c.Close()
		}
	}()

	if err := continueSessions(nil); err == nil || err.Error() != "a is not at its prompt" {
		t.Fatalf("one that cannot be told: %v", err)
	}

	if err := continueSessions([]string{"b"}); err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{`session.continue{"id":"e"}`, `session.continue{"id":"b"}`} {
		if got := <-told; got != want {
			t.Errorf("called %s, want %s", got, want)
		}
	}

	if len(told) > 0 {
		t.Errorf("called %s as well", <-told)
	}
}

// TestStateLock: a second daemon on the same state.json, in a runtime directory
// of its own, is refused with the first one's: each saved its sessions over the
// other's.
func TestStateLock(t *testing.T) {
	state, first := t.TempDir(), t.TempDir()

	lock, err := lockState(state, first)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := lockState(state, t.TempDir()); err == nil || !strings.HasSuffix(err.Error(), first) {
		t.Fatalf("a second daemon on one state: %v", err)
	}

	_ = lock.Close()

	again, err := lockState(state, first)
	if err != nil {
		t.Fatalf("after the first let go: %v", err)
	}

	_ = again.Close()
}

func TestInstance(t *testing.T) {
	for _, tc := range []struct {
		args, rest []string
		env        string // PANDO_INSTANCE after it
	}{
		{[]string{"--instance", "nike", "session", "ls"}, []string{"session", "ls"}, "nike"},
		{[]string{"--instance", "work"}, nil, "work"},
		{[]string{"--instance", "default", "stop"}, []string{"stop"}, "default"},
		{[]string{"ls", "--instance", "nike"}, []string{"ls", "--instance", "nike"}, ""}, // a leading flag only
	} {
		t.Setenv("PANDO_INSTANCE", "")
		t.Setenv("PANDO_RUNTIME_DIR", "/run/session")

		rest, err := instance(tc.args)
		_, kept := os.LookupEnv("PANDO_RUNTIME_DIR")

		if err != nil || !slices.Equal(rest, tc.rest) || os.Getenv("PANDO_INSTANCE") != tc.env || kept != (tc.env == "") {
			t.Errorf("%q: rest %q err %v instance %q runtime dir kept %v", tc.args, rest, err, os.Getenv("PANDO_INSTANCE"), kept)
		}
	}

	for _, args := range [][]string{{"--instance", "../x"}, {"--instance", "a b"}, {"--instance", strings.Repeat("a", 33)}} {
		if _, err := instance(args); err == nil {
			t.Errorf("%q: no error", args)
		}
	}

	t.Setenv("PANDO_INSTANCE", "a b")

	if _, err := instance(nil); err == nil {
		t.Error("PANDO_INSTANCE=\"a b\": no error")
	}
}

// TestInstances lists the default instance, then every named one with a
// state directory, each running while its socket answers.
func TestInstances(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("PANDO_CONFIG_DIR", cfg)
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	mustWrite(t, filepath.Join(cfg, "instances", "work", "state.json"), "{}")
	mustWrite(t, filepath.Join(cfg, "instances", "nike", "state.json"), "{}")

	if err := os.MkdirAll(proto.InstanceDir("nike"), 0o700); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("unix", filepath.Join(proto.InstanceDir("nike"), "pando.sock"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = ln.Close() }()

	var b strings.Builder
	if err := instances(&b, nil); err != nil || b.String() != "default\tstopped\nnike\trunning\nwork\tstopped\n" {
		t.Fatalf("instance ls: %v\n%s", err, b.String())
	}
}

// TestParse pins the CLI forms the README and the tapes document: flags
// anywhere among the positionals, and `--` making everything after it positional.
func TestParse(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		pos   []string
		flags string // the flags the form sets, name=value
	}{
		{[]string{"ls"}, nil, ""},
		{[]string{"new", "--agent", "claude"}, nil, "agent=claude"},
		{[]string{"new", "--agent", "claude", "--ws", "../repo-feat"}, nil, "agent=claude ws=../repo-feat"},
		{[]string{"new", "--ws", "."}, nil, "ws=."},
		{[]string{"new", "--ws", ".", "--", "npm", "run", "dev"}, []string{"npm", "run", "dev"}, "ws=."},
		{[]string{"new", "--ws=.", "--", "claude", "--continue"}, []string{"claude", "--continue"}, "ws=."},
		{[]string{"new", "--", "-v"}, []string{"-v"}, ""},
		{[]string{"send", "ID", "hello", "world", "--enter"}, []string{"ID", "hello", "world"}, "enter=true"},
		{[]string{"send", "ID", `claude --settings '{"theme": "dark"}'`, "--enter"}, []string{"ID", `claude --settings '{"theme": "dark"}'`}, "enter=true"},
		{[]string{"send", "ID", "--enter", "hello"}, []string{"ID", "hello"}, "enter=true"},
		{[]string{"send", "ID", "--", "--enter"}, []string{"ID", "--enter"}, ""},
		{[]string{"read", "ID", "--scrollback"}, []string{"ID"}, "scrollback=true"},
		{[]string{"read", "ID"}, []string{"ID"}, ""},
		{[]string{"rename", "ID", "my", "name"}, []string{"ID", "my", "name"}, ""},
		{[]string{"switch", "ID"}, []string{"ID"}, ""},
		{[]string{"kill", "ID"}, []string{"ID"}, ""},
		{[]string{"new", "feat-x", "--project", "."}, []string{"feat-x"}, "project=."},
		{[]string{"new", "feat/prices"}, []string{"feat/prices"}, ""},
		{[]string{"rm", "/p"}, []string{"/p"}, ""},
	} {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.String("agent", "", "")
		fs.String("ws", ".", "")
		fs.Bool("enter", false, "")
		fs.Bool("scrollback", false, "")
		fs.String("project", ".", "")
		pos, err := parse(fs, tc.args[1:])

		var set []string

		fs.Visit(func(f *flag.Flag) { set = append(set, f.Name+"="+f.Value.String()) })

		if flags := strings.Join(set, " "); err != nil || !slices.Equal(pos, tc.pos) || flags != tc.flags {
			t.Errorf("%q: pos %q flags %q err %v, want %q %q", tc.args, pos, flags, err, tc.pos, tc.flags)
		}
	}
}

// A file with its line is here, not on a machine named main.go.
func TestAbs(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	for in, want := range map[string]string{
		"main.go":      filepath.Join(wd, "main.go"),
		"main.go:7:17": filepath.Join(wd, "main.go:7:17"),
		"box:/srv/web": "box:/srv/web",
	} {
		if got := abs(in); got != want {
			t.Errorf("abs(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestNested refuses the TUI inside a session pando runs.
func TestNested(t *testing.T) {
	t.Setenv("PANDO_SESSION", "s1")

	if err := run(nil); err == nil || !strings.Contains(err.Error(), "already inside pando") {
		t.Fatalf("pando in a session: %v", err)
	}
}
