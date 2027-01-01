package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xseman/pando/internal/proto"
)

// localLink stands in a daemon on this machine for a host's: a proxy on
// the forwarded socket instead of ssh, the host's home in its ping, and its
// shell and repositories on this machine's disk.
type localLink struct {
	sock, home string
	env        map[string]string // what box's daemon says it runs with
	trip       time.Duration     // how long it takes there and back
}

func (l localLink) open(ctx context.Context, _, sock string) (proto.Ping, <-chan struct{}, func(), error) {
	ln, err := l.listen(ctx, sock)
	if err != nil {
		return proto.Ping{}, nil, nil, err
	}

	var conns []net.Conn

	done := make(chan struct{})

	go func() {
		defer close(done)

		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}

			r, err := net.Dial("unix", l.sock)
			if err != nil {
				_ = c.Close()
				continue
			}

			conns = append(conns, c, r)

			go func() {
				carry(r, c, l.trip/2)
				_ = r.Close()
			}()
			go func() {
				carry(c, r, l.trip/2)
				_ = c.Close()
			}()
		}
	}()

	var once sync.Once

	closing := func() {
		once.Do(func() {
			_ = ln.Close()

			<-done // conns has the one it was just taking too

			for _, c := range conns {
				_ = c.Close()
			}
		})
	}

	return proto.Ping{Socket: l.sock, Home: l.home, Env: l.env}, done, closing, nil
}

// carry copies src to dst, where each piece arrives after way.
func carry(dst io.Writer, src io.Reader, way time.Duration) {
	type piece struct {
		b   []byte
		due time.Time
	}

	sent := make(chan piece, 1024)

	go func() {
		defer close(sent)

		for {
			b := make([]byte, 32<<10)

			n, err := src.Read(b)
			if n > 0 {
				sent <- piece{b[:n], time.Now().Add(way)}
			}

			if err != nil {
				return
			}
		}
	}()

	for p := range sent {
		time.Sleep(time.Until(p.due))

		_, _ = dst.Write(p.b) // one end is gone: the other's reads end too
	}
}

// opening is held while a localLink makes its socket.
var opening sync.Mutex

// listen makes the socket at sock, unless the daemon has closed.
func (localLink) listen(ctx context.Context, sock string) (net.Listener, error) {
	opening.Lock()
	defer opening.Unlock()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	_ = os.MkdirAll(filepath.Dir(sock), 0o700)
	_ = os.Remove(sock)

	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: sock, Net: "unix"})
	if err != nil {
		return nil, err
	}

	ln.SetUnlinkOnClose(false) // by then the socket there may be the next link's

	return ln, nil
}

func (localLink) shell(_, script string, args ...string) *exec.Cmd {
	return exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...)
}

func (localLink) url(_, path string) string { return path }
func (localLink) gitEnv(string) []string    { return nil }

func (localLink) microphone(context.Context, string, string) (<-chan struct{}, error) {
	return nil, errors.New("no microphone goes there")
}

// relink has a follow box through l from here on.
func relink(t *testing.T, a *Daemon, l link) {
	t.Helper()

	for _, hosts := range [][]string{nil, {"box"}} {
		a.mu.Lock()
		a.state.Settings.Hosts = hosts
		a.mu.Unlock()
		a.syncHosts()

		if hosts == nil {
			a.link = l
		}
	}

	waitFor(t, "box to be reached", func() bool { return a.hostList()[0].State == "connected" })
}

// twoMachines boots this machine's daemon, following host "box", and box's,
// each with a home of its own. It returns box's socket and home.
func twoMachines(t *testing.T) (*Daemon, *Daemon, string, string) {
	t.Helper()

	homeA, homeB := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	for _, h := range []string{homeA, homeB} {
		if err := os.MkdirAll(h, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("HOME", homeA)

	a := start(t)()
	t.Cleanup(func() {
		closeFollower(t, a)

		opening.Lock() // waits for a socket being made: its directory is removed next
		defer opening.Unlock()
	})

	tmp := t.TempDir()

	b, err := New(filepath.Join(tmp, "cfg"), filepath.Join(tmp, "cfg"), filepath.Join(tmp, "data"))
	if err != nil {
		t.Fatal(err)
	}

	sock := filepath.Join(tmp, "b.sock")

	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}

	go func() { _ = b.Serve(ln) }()

	t.Cleanup(func() { closeFollower(t, b) })

	a.link = localLink{sock: sock, home: homeB, env: map[string]string{"CLAUDE_CONFIG_DIR": filepath.Join(homeB, ".claude-work")}}

	a.mu.Lock()
	a.state.Settings.Hosts = []string{"box"}
	a.mu.Unlock()

	go a.WatchHosts()

	waitFor(t, "box to be reached", func() bool {
		var hs []proto.Host
		call(t, "host.list", nil, &hs)

		return len(hs) == 1 && hs[0].State == "connected"
	})

	return a, b, sock, homeB
}

// closeFollower closes d and waits until it has let go of its hosts: following
// one reads relistEvery, which the next test may set.
func closeFollower(t *testing.T, d *Daemon) {
	t.Helper()
	d.Close()

	waitFor(t, "the hosts to be let go of", func() bool {
		return !slices.ContainsFunc(d.hostList(), func(h proto.Host) bool { return h.State == "connected" })
	})
}

// TestLingerCheck: a host whose runtime directory goes with the last ssh
// session is refused before its pando starts; one that keeps it is not.
func TestLingerCheck(t *testing.T) {
	bin := t.TempDir()

	for _, c := range []struct {
		linger, runtime, pando string
		ok                     bool
	}{
		{"no", "/run/user/1000", "", false},
		{"yes", "/run/user/1000", "", true},
		{"no", "", "", false}, // an ssh without PAM: the directory is the same
		{"yes", "", "", true},
		{"no", "/run/user/1000", "/srv/pando", true},
	} {
		mustWrite(t, filepath.Join(bin, "loginctl"), "#!/bin/sh\necho Linger="+c.linger+"\n")
		_ = os.Chmod(filepath.Join(bin, "loginctl"), 0o755)

		cmd := exec.Command("sh", "-c", lingerCheck+"echo started")
		cmd.Env = []string{"PATH=" + bin + ":/usr/bin:/bin", "XDG_RUNTIME_DIR=" + c.runtime, "PANDO_RUNTIME_DIR=" + c.pando}
		out, err := cmd.CombinedOutput()

		if started := err == nil && strings.Contains(string(out), "started"); started != c.ok {
			t.Errorf("Linger=%s XDG_RUNTIME_DIR=%q PANDO_RUNTIME_DIR=%q: started %v: %s", c.linger, c.runtime, c.pando, started, out)
		}
	}
}

// TestHostsFollowEachOther: two machines with each other in hosts list
// each other's own sessions once, and their events settle.
func TestHostsFollowEachOther(t *testing.T) {
	_, b, sockB, homeB := twoMachines(t)

	b.link = localLink{sock: proto.SocketPath(), home: os.Getenv("HOME")}
	b.mu.Lock()
	b.state.Settings.Hosts = []string{"lap"}
	b.mu.Unlock()

	go b.WatchHosts()

	var s proto.Session
	if err := proto.CallAt(sockB, "session.new", map[string]any{"workspace": homeB, "cmd": []string{"sh"}}, &s); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "box to follow this machine", func() bool {
		var hs []proto.Host
		if err := proto.CallAt(sockB, "host.list", nil, &hs); err != nil {
			t.Fatal(err)
		}

		return len(hs) == 1 && hs[0].State == "connected"
	})

	events := subscribed(t)
	n := 0

	for quiet := time.After(500 * time.Millisecond); quiet != nil; {
		select {
		case ev := <-events:
			if ev.Kind == "sessions" || ev.Kind == "workspaces" {
				n++
			}

		case <-quiet:
			quiet = nil
		}
	}

	var ss []proto.Session
	call(t, "session.list", nil, &ss)

	if len(ss) != 1 || ss[0].ID != "box:"+s.ID {
		t.Fatalf("listed here: %v", ss)
	}

	if n > 4 {
		t.Fatalf("%d list events in half a second: they bounce", n)
	}
}

// TestHostWorktreeRemovedByHand: a worktree git removes on a host, which its
// daemon sends no event for, goes from the list here too.
func TestHostWorktreeRemovedByHand(t *testing.T) {
	relistEvery = 100 * time.Millisecond

	t.Cleanup(func() { relistEvery = 30 * time.Second })

	_, _, sockB, homeB := twoMachines(t)

	repo := filepath.Join(homeB, "p")
	mustWrite(t, filepath.Join(repo, "README"), "box\n")
	mustGit(t, repo, "init", "-q", "-b", "main")
	mustGit(t, repo, "-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "i")

	if err := proto.CallAt(sockB, "project.add", map[string]string{"path": repo}, nil); err != nil {
		t.Fatal(err)
	}

	var ws proto.Workspace
	if err := proto.CallAt(sockB, "workspace.new", map[string]string{"project": repo, "branch": "x"}, &ws); err != nil {
		t.Fatal(err)
	}

	listed := func() bool {
		var wss []proto.Workspace
		call(t, "workspace.list", nil, &wss)

		return slices.ContainsFunc(wss, func(w proto.Workspace) bool { return w.Path == "box:"+ws.Path })
	}

	waitFor(t, "box's worktree to be listed here", listed)

	mustGit(t, repo, "worktree", "remove", ws.Path)

	waitFor(t, "the removed worktree to go from the list", func() bool { return !listed() })
}

func TestHostSessions(t *testing.T) {
	a, _, sockB, homeB := twoMachines(t)

	dirB := filepath.Join(homeB, "src", "p")
	mustWrite(t, filepath.Join(dirB, "README"), "box\n")

	var s proto.Session
	if err := proto.CallAt(sockB, "session.new", map[string]any{"workspace": dirB, "cmd": []string{"sh"}}, &s); err != nil {
		t.Fatal(err)
	}

	id := "box:" + s.ID

	events := subscribed(t)

	waitFor(t, "box's session to be listed here", func() bool {
		var ss []proto.Session
		call(t, "session.list", nil, &ss)

		return slices.ContainsFunc(ss, func(x proto.Session) bool { return x.ID == id && x.Workspace == "box:"+dirB })
	})

	// Typed here, run there; its screen and its events come back under its id here.
	call(t, "session.input", proto.InputParams{ID: id, Text: "echo HELLO-$((40+2))\r"}, nil)
	waitFor(t, "the line to run on box", func() bool {
		var text string
		call(t, "session.read", proto.ReadParams{ID: id}, &text)

		return strings.Contains(text, "HELLO-42")
	})

	for {
		if ev := <-events; ev.Kind == "screen" && ev.ID == id {
			break
		}
	}

	var got proto.Session
	call(t, "session.get", map[string]string{"id": id}, &got)

	if got.ID != id || got.Workspace != "box:"+dirB {
		t.Fatalf("session.get says %s in %s", got.ID, got.Workspace)
	}

	var scr proto.Screen
	call(t, "session.screen", proto.ScreenParams{ID: id, Cols: 40, Rows: 5}, &scr)

	if hasProc() && scr.Cwd != "box:"+dirB { // a shell's cwd comes from /proc
		t.Fatalf("its cwd here is %q", scr.Cwd)
	}

	// A project of box's at the same place under its home as one of this
	// machine's stays box's.
	dirA := filepath.Join(os.Getenv("HOME"), "src", "p")
	mustWrite(t, filepath.Join(dirA, "README"), "here\n")
	call(t, "project.add", map[string]string{"path": dirA}, nil)
	call(t, "project.add", map[string]string{"path": "box:" + dirB}, nil)

	waitFor(t, "box's project to stay box's", func() bool {
		var wss []proto.Workspace
		call(t, "workspace.list", nil, &wss)

		return slices.Contains(wss, proto.Workspace{Path: "box:" + dirB, Project: "box:" + dirB, Main: true})
	})

	if err := proto.Call("focus", proto.FocusParams{Session: id}, nil); err != nil {
		t.Fatalf("a switch to a session of box's: %v", err)
	}

	if err := proto.Call("session.continue", map[string]string{"id": id}, nil); err == nil || !strings.Contains(err.Error(), "nothing to continue") {
		t.Fatalf("continue a session of box's that no restart cut off: %v", err)
	}

	if err := proto.Call("session.get", map[string]string{"id": "box:nope"}, nil); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("an unknown session of box's: %v", err)
	}

	// One started from here is listed here as soon as the call returns: a
	// client switches to it at once.
	var s2 proto.Session
	call(t, "session.new", map[string]any{"workspace": "box:" + dirB, "cmd": []string{"sh"}}, &s2)

	var ss []proto.Session
	call(t, "session.list", nil, &ss)

	if !strings.HasPrefix(s2.ID, "box:") || !slices.ContainsFunc(ss, func(x proto.Session) bool { return x.ID == s2.ID }) {
		t.Fatalf("%s is not listed yet when session.new returns", s2.ID)
	}

	call(t, "session.kill", map[string]string{"id": s2.ID}, nil)

	call(t, "session.kill", map[string]string{"id": id}, nil)
	waitFor(t, "the kill to reach box", func() bool {
		var ss []proto.Session
		call(t, "session.list", nil, &ss)

		return !slices.ContainsFunc(ss, func(x proto.Session) bool { return x.ID == id })
	})

	// Out of hosts, box is out of the lists.
	a.mu.Lock()
	a.state.Settings.Hosts = nil
	a.mu.Unlock()

	waitFor(t, "box to be dropped", func() bool {
		var wss []proto.Workspace
		call(t, "workspace.list", nil, &wss)

		var hs []proto.Host
		call(t, "host.list", nil, &hs)

		return len(hs) == 0 && !slices.ContainsFunc(wss, func(w proto.Workspace) bool { return strings.HasPrefix(w.Path, "box:") })
	})

	if err := proto.Call("session.get", map[string]string{"id": id}, nil); err == nil {
		t.Fatal("a session of a host no longer followed answered")
	}
}

// TestTypingFarAway: keys go out without waiting for the answers to those
// before, in order, and the screen they change comes without being asked for:
// a key shows after one trip to the host and back.
func TestTypingFarAway(t *testing.T) {
	const trip = 250 * time.Millisecond

	a, _, sock, homeB := twoMachines(t)
	relink(t, a, localLink{sock: sock, home: homeB, trip: trip})

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": "box:" + homeB, "cmd": []string{"cat"}}, &s)

	keys, screens := proto.NewConn(proto.SocketPath()), proto.NewConn(proto.SocketPath())
	defer keys.Close()
	defer screens.Close()

	var scr proto.Screen

	shows := func(text string) {
		t.Helper()

		for !strings.Contains(strings.Join(scr.Lines, ""), text) {
			if err := screens.Call("session.screen", proto.ScreenParams{ID: s.ID, After: scr.Version}, &scr); err != nil {
				t.Fatal(err)
			}
		}
	}

	press := func(key string) func(any) error {
		return keys.Start("session.input", proto.InputParams{ID: s.ID, Text: key})
	}

	if err := press("a")(nil); err != nil { // dials: the first takes longer
		t.Fatal(err)
	}

	shows("a")

	at := time.Now()
	answer := press("b")

	shows("ab")

	if took := time.Since(at); took > 2*trip {
		t.Errorf("a key showed after %v on a host %v away", took, trip)
	}

	if err := answer(nil); err != nil {
		t.Fatal(err)
	}

	const line = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

	var answers []func(any) error

	at = time.Now()

	for _, key := range line {
		answers = append(answers, press(string(key)))
	}

	for _, answer := range answers {
		if err := answer(nil); err != nil {
			t.Fatal(err)
		}
	}

	if took := time.Since(at); took > 5*trip {
		t.Errorf("%d keys took %v on a host %v away", len(line), took, trip)
	}

	shows("ab" + line)
}

func TestMoveHost(t *testing.T) {
	needProc(t)

	base := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", base)

	conversations["myagent"] = claudeSource{}

	forkArgs["myagent"] = []string{"FORKED"}

	t.Cleanup(func() {
		delete(conversations, "myagent")
		delete(forkArgs, "myagent")
	})

	a, b, _, homeB := twoMachines(t)
	homeA := os.Getenv("HOME")

	bin := t.TempDir()
	agent := filepath.Join(bin, "myagent")
	mustScript(t, agent, "#!/bin/sh\necho ${1:-AGENT} $2 IN \"$PWD\" $3\nsleep 300\n")

	a.mu.Lock()
	a.state.ResumeID = map[string][]string{"myagent": {agent, "RESUMED", "{id}"}}
	a.state.ResumeEnv = map[string][]string{"myagent": {"CLAUDE_CONFIG_DIR"}}
	a.mu.Unlock()

	// A project with a worktree of its own on a branch, a commit there, a
	// change staged, one not, a file git does not track and one it ignores.
	proj, wt := filepath.Join(homeA, "src", "p"), filepath.Join(homeA, "wt", "feat")
	mustWrite(t, filepath.Join(proj, "README"), "one\n")
	mustWrite(t, filepath.Join(proj, ".gitignore"), ".env\n")
	mustGit(t, proj, "init", "-q", "-b", "main")
	mustGit(t, proj, "add", ".")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")
	mustGit(t, proj, "worktree", "add", "-q", "-b", "feat", wt)
	mustWrite(t, filepath.Join(wt, "b.txt"), "b1\n")
	mustWrite(t, filepath.Join(wt, "a.txt"), "a1\n")
	mustGit(t, wt, "add", ".")
	mustGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "two")
	mustWrite(t, filepath.Join(wt, "a.txt"), "a2 staged\n")
	mustGit(t, wt, "add", "a.txt")
	mustWrite(t, filepath.Join(wt, "b.txt"), "b2 unstaged\n")
	mustWrite(t, filepath.Join(wt, "new.txt"), "untracked\n")
	mustWrite(t, filepath.Join(wt, ".env"), "SECRET=1\n")

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": wt, "cmd": []string{agent}, "name": "mover"}, &s)

	screenOf := func(sock, id string) string {
		var text string
		if err := proto.CallAt(sock, "session.read", proto.ReadParams{ID: id}, &text); err != nil {
			return err.Error()
		}

		return text
	}

	waitFor(t, "the agent to start", func() bool { return strings.Contains(screenOf(proto.SocketPath(), s.ID), "AGENT") })

	pid := a.sessions[s.ID].cmd.Process.Pid

	pb, err := json.Marshal(claudeProcess{PID: pid, SessionID: "conv-m", ProcStart: startTime(pid)})
	if err != nil {
		t.Fatal(err)
	}

	mustWrite(t, filepath.Join(base, "sessions", strconv.Itoa(pid)+".json"), string(pb))
	mustWrite(t, filepath.Join(base, "projects", claudeProject(wt), "conv-m.jsonl"), "hello\n")
	mustWrite(t, filepath.Join(base, "projects", "-0copy", "conv-m.jsonl"), "stale\n") // a copy's, sorting first in C and en_US
	mustWrite(t, filepath.Join(base, "projects", claudeProject(wt), "conv-m", "subagents", "x.json"), "{}\n")

	call(t, "session.flag", map[string]any{"id": s.ID, "flagged": true}, nil)

	var moved proto.Session
	call(t, "session.host", proto.SessionHostParams{ID: s.ID, Host: "box"}, &moved)

	host, rid := proto.SplitHost(moved.ID)
	wtB := filepath.Join(homeB, "wt", "feat")

	if host != "box" || moved.Workspace != "box:"+wtB || moved.Name != "mover" || !moved.Flagged {
		t.Fatalf("moved to %s in %s named %q, flagged %v", moved.ID, moved.Workspace, moved.Name, moved.Flagged)
	}

	waitFor(t, "the conversation to go on on box", func() bool {
		return strings.Contains(screenOf(b.ln.Addr().String(), rid), "RESUMED conv-m IN "+wtB)
	})

	gitOut := func(dir string, args ...string) string {
		t.Helper()

		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
		if err != nil {
			t.Fatalf("git %v in %s: %v", args, dir, err)
		}

		return strings.TrimSpace(string(out))
	}

	// The worktree is there as it was here: its branch at its commit, the
	// staged change staged, the other not, the untracked file, no ignored one.
	if got, want := gitOut(wtB, "rev-parse", "HEAD"), gitOut(wt, "rev-parse", "HEAD"); got != want {
		t.Fatalf("box's HEAD %s, here %s", got, want)
	}

	if got := gitOut(wtB, "status", "--porcelain"); got != "M  a.txt\n M b.txt\n?? new.txt" {
		t.Fatalf("box's worktree:\n%s", got)
	}

	if got := mustRead(t, filepath.Join(wtB, "a.txt")) + mustRead(t, filepath.Join(wtB, "b.txt")); got != "a2 staged\nb2 unstaged\n" {
		t.Fatalf("box's files read %q", got)
	}

	if _, err := os.Stat(filepath.Join(wtB, ".env")); err == nil {
		t.Fatal("an ignored file went to box")
	}

	if got := gitOut(filepath.Join(homeB, "src", "p"), "symbolic-ref", "--short", "HEAD"); got != "main" || mustRead(t, filepath.Join(homeB, "src", "p", "README")) != "one\n" {
		t.Fatalf("box's new repository has %s out", got)
	}

	transcriptB := filepath.Join(homeB, ".claude-work", "projects", claudeProject(wtB)) // box's daemon runs with CLAUDE_CONFIG_DIR there, its claude reads it
	if mustRead(t, filepath.Join(transcriptB, "conv-m.jsonl")) != "hello\n" || mustRead(t, filepath.Join(transcriptB, "conv-m", "subagents", "x.json")) != "{}\n" {
		t.Fatal("the conversation did not go along")
	}

	if err := proto.Call("session.get", map[string]string{"id": s.ID}, nil); err == nil {
		t.Fatal("the session it left still runs here")
	}

	if gitOut(wt, "rev-parse", leftRef) == "" {
		t.Fatal("the worktree left is not marked")
	}

	// Box works on: a commit, a change, more conversation. Back here it all
	// comes, over the worktree as the session left it.
	mustWrite(t, filepath.Join(wtB, "c.txt"), "from box\n")
	mustGit(t, wtB, "add", "c.txt")
	mustGit(t, wtB, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "three", "--", "c.txt") // a.txt stays staged
	mustWrite(t, filepath.Join(wtB, "new.txt"), "untracked, edited on box\n")
	mustWrite(t, filepath.Join(transcriptB, "conv-m.jsonl"), "hello\nworld\n")

	// publish says the agent of session id of d has conv-m open, as Claude
	// Code does; both daemons read this test's config for it.
	publish := func(d *Daemon, id string) {
		t.Helper()

		pid := d.sessions[id].cmd.Process.Pid

		pb, err := json.Marshal(claudeProcess{PID: pid, SessionID: "conv-m", ProcStart: startTime(pid)})
		if err != nil {
			t.Fatal(err)
		}

		mustWrite(t, filepath.Join(base, "sessions", strconv.Itoa(pid)+".json"), string(pb))
	}

	b.mu.Lock()
	b.state.ResumeID = map[string][]string{"myagent": {agent, "RESUMED", "{id}"}}
	b.mu.Unlock()
	publish(b, rid)

	var back proto.Session
	call(t, "session.host", proto.SessionHostParams{ID: moved.ID, Host: "local"}, &back)

	if back.Workspace != wt {
		t.Fatalf("back in %s", back.Workspace)
	}

	waitFor(t, "the conversation to go on here", func() bool {
		return strings.Contains(screenOf(proto.SocketPath(), back.ID), "RESUMED conv-m IN "+wt)
	})

	if got := gitOut(wt, "log", "-1", "--format=%s"); got != "three" || mustRead(t, filepath.Join(wt, "new.txt")) != "untracked, edited on box\n" {
		t.Fatalf("here: last commit %q, new.txt %q", got, mustRead(t, filepath.Join(wt, "new.txt")))
	}

	if got := gitOut(wt, "status", "--porcelain"); got != "M  a.txt\n M b.txt\n?? new.txt" {
		t.Fatalf("the worktree here:\n%s", got)
	}

	if got := mustRead(t, filepath.Join(base, "projects", claudeProject(wt), "conv-m.jsonl")); got != "hello\nworld\n" {
		t.Fatalf("the conversation here reads %q", got)
	}

	if _, err := exec.Command("git", "-C", wt, "rev-parse", "-q", "--verify", leftRef).Output(); err == nil {
		t.Fatal("the worktree it came back to is still marked as left")
	}

	// There again, then a change here the session did not make: the way back
	// is refused, and the session on box goes on.
	publish(a, back.ID)
	call(t, "session.host", proto.SessionHostParams{ID: back.ID, Host: "box"}, &moved)
	_, rid = proto.SplitHost(moved.ID)

	mustWrite(t, filepath.Join(wt, "stray.txt"), "made here meanwhile\n")

	if err := proto.Call("session.host", proto.SessionHostParams{ID: moved.ID, Host: "local"}, nil); err == nil || !strings.Contains(err.Error(), "changes the session did not leave") {
		t.Fatalf("a move over changes made since: %v", err)
	}

	var still proto.Session
	if err := proto.CallAt(b.ln.Addr().String(), "session.get", map[string]string{"id": rid}, &still); err != nil || still.Status == "asleep" {
		t.Fatalf("the session refused its move is %+v, %v", still.Status, err)
	}

	if err := proto.Call("session.host", proto.SessionHostParams{ID: moved.ID, Host: "nowhere"}, nil); err == nil {
		t.Fatal("a move between two hosts")
	}

	// A copy here: box's session goes on, the copy gets a branch of its own
	// in a new worktree, its state and a fork of the conversation.
	publish(b, rid)

	waitFor(t, "box to see the conversation", func() bool {
		var on proto.Session

		return proto.CallAt(b.ln.Addr().String(), "session.get", map[string]string{"id": rid}, &on) == nil && on.Conversation != nil
	})

	// The session copied runs on as it was: what is sent to it meanwhile,
	// waking it, gets there.
	var copied proto.Session

	copyDone := make(chan error, 1)

	go func() {
		copyDone <- proto.Call("session.host", proto.SessionHostParams{ID: moved.ID, Host: "local", Copy: true}, &copied)
	}()

sending:
	for {
		if err := proto.Call("session.input", proto.InputParams{ID: moved.ID, Text: "", Wake: true}, nil); err != nil {
			t.Fatalf("input to the session as it is copied: %v", err)
		}

		select {
		case err := <-copyDone:
			if err != nil {
				t.Fatal(err)
			}

			break sending

		default:
		}
	}

	machine, _ := os.Hostname()
	machine, _, _ = strings.Cut(machine, ".")
	branch := "feat-" + unsafeBranch.ReplaceAllString(machine, "-")

	if got := gitOut(copied.Workspace, "symbolic-ref", "--short", "HEAD"); got != branch || copied.Workspace == wt {
		t.Fatalf("the copy is on %s in %s", got, copied.Workspace)
	}

	if want := "mover" + strings.TrimPrefix(branch, "feat"); copied.Name != want { // the name stays the moved session's, for its way back
		t.Fatalf("the copy is named %q, want %q", copied.Name, want)
	}

	if copied.Flagged {
		t.Fatal("the copy took the flag: it stays on the session copied")
	}

	if got := gitOut(copied.Workspace, "status", "--porcelain"); got != "M  a.txt\n M b.txt\n?? new.txt" {
		t.Fatalf("the copy's worktree:\n%s", got)
	}

	waitFor(t, "the copy to fork the conversation", func() bool {
		return strings.Contains(screenOf(proto.SocketPath(), copied.ID), "RESUMED conv-m IN "+copied.Workspace+" FORKED")
	})

	if got := mustRead(t, filepath.Join(base, "projects", claudeProject(copied.Workspace), "conv-m.jsonl")); got != "hello\nworld\n" {
		t.Fatalf("the copy's conversation reads %q", got)
	}

	if err := proto.CallAt(b.ln.Addr().String(), "session.get", map[string]string{"id": rid}, &still); err != nil || still.Status == "asleep" {
		t.Fatalf("the session copied is %+v, %v", still.Status, err)
	}

	if _, err := exec.Command("git", "-C", wtB, "rev-parse", "-q", "--verify", leftRef).Output(); err == nil {
		t.Fatal("the worktree copied from is marked as left")
	}
}

// TestCopyConversationOfCopiedJob: a session moved before anything was said
// in the copy its job runs takes along the conversation the copy was made of.
func TestCopyConversationOfCopiedJob(t *testing.T) {
	there := t.TempDir()
	from := (&Daemon{}).here()
	from.env = map[string]string{"CLAUDE_CONFIG_DIR": t.TempDir()}
	to := from
	to.env = map[string]string{"CLAUDE_CONFIG_DIR": there}
	work := t.TempDir()
	mustWrite(t, filepath.Join(work, "projects", "-ws", "conv-first.jsonl"), "hello\n")
	mustWrite(t, filepath.Join(work, "jobs", "aaaa1111", "state.json"), `{"sessionId":"conv-copy","copiedFromSessionId":"conv-first"}`)

	c := proto.Conversation{Agent: "claude", ID: "conv-copy", Job: "aaaa1111", Env: []string{"CLAUDE_CONFIG_DIR=" + work}}

	id, err := copyConversation(from, to, c, "/ws", "/there")
	if err != nil || id != "conv-first" {
		t.Fatalf("copied %q, %v", id, err)
	}

	if got := mustRead(t, filepath.Join(there, "projects", "-there", "conv-first.jsonl")); got != "hello\n" {
		t.Fatalf("the conversation there reads %q", got)
	}

	c.ID = "conv-new"
	if id, err := copyConversation(from, to, c, "/ws", "/there"); err != nil || id != "" {
		t.Fatalf("a conversation the job did not copy: %q, %v", id, err)
	}
}

// droppedLink is localLink whose connection a test ends.
type droppedLink struct {
	localLink
	drop chan func()
}

func (l droppedLink) open(ctx context.Context, host, sock string) (proto.Ping, <-chan struct{}, func(), error) {
	p, done, closing, err := l.localLink.open(ctx, host, sock)
	if err == nil {
		l.drop <- closing
	}

	return p, done, closing, err
}

// micLink is localLink that lends the microphone: each time it is asked to, no
// says why not, or lent gets the context it is lent for.
type micLink struct {
	localLink
	no   chan error
	lent chan context.Context
}

func (l micLink) microphone(ctx context.Context, _, _ string) (<-chan struct{}, error) {
	select {
	case err := <-l.no:
		return nil, err
	case l.lent <- ctx:
		return ctx.Done(), nil
	}
}

// TestMicrophone: a host the setting names has this machine's microphone while
// it is connected. It is tried again when it fails, which host.list tells, and
// taken back with the setting, or with the host, whose leave goes too.
func TestMicrophone(t *testing.T) {
	was := lendAgain
	lendAgain = 10 * time.Millisecond

	t.Cleanup(func() { lendAgain = was })

	a, _, sock, homeB := twoMachines(t)
	l := micLink{localLink{sock: sock, home: homeB}, make(chan error), make(chan context.Context)}
	relink(t, a, l)

	share := func(hosts ...string) {
		call(t, "state.set", map[string]any{"settings": map[string]any{"microphone": hosts}}, nil)
		a.syncHosts()
	}
	why := func() string { return a.hostList()[0].MicErr }
	back := func(lent context.Context, how string) {
		t.Helper()

		select {
		case <-lent.Done():
		case <-time.After(5 * time.Second):
			t.Fatalf("box keeps the microphone after %s", how)
		}
	}

	share("box")

	l.no <- errors.New("pactl: not found")

	waitFor(t, "the reason to be told", func() bool { return why() == "pactl: not found" })

	lent := <-l.lent

	waitFor(t, "the reason to go once it works", func() bool { return why() == "" })
	share()
	back(lent, "the setting took it back")

	share("box")

	lent = <-l.lent

	call(t, "host.remove", map[string]string{"name": "box"}, nil)
	back(lent, "leaving hosts")

	var st proto.State
	call(t, "state.get", nil, &st)

	if len(st.Settings.Mic) != 0 {
		t.Fatalf("a host that left may still use the microphone: %q", st.Settings.Mic)
	}
}

// TestMicScript runs what a host runs, with a pactl that only lists modules:
// the source a dropped ssh left goes first, another machine's stays, the new
// one is the default as soon as it is there, and its module goes with ssh. A
// sound server that never comes through is an error.
func TestMicScript(t *testing.T) {
	if _, err := exec.LookPath("timeout"); err != nil {
		t.Skip("a host with a sound server is a Linux with coreutils")
	}

	bin := t.TempDir()
	mustScript(t, filepath.Join(bin, "pactl"), `#!/bin/sh
cd "$(dirname "$0")" || exit
echo "$*" >>log
case "$*" in
"list short modules") cat modules ;;
"load-module "*) printf '7\t%s\n' "$*" >>modules; echo 7 ;;
"unload-module "*) grep -v "^$2	" modules >left; mv left modules ;;
"set-default-source mic_a") [ -e late ] && mv late there 2>/dev/null && exit 1; [ -e there ] ;;
"list short sources") sed 's/.*source_name=\([a-z_]*\) .*/42	\1	PipeWire/' modules ;;
esac
`)
	mustScript(t, filepath.Join(bin, "sleep"), "#!/bin/sh\n")
	t.Setenv("PATH", bin+string(filepath.ListSeparator)+os.Getenv("PATH"))

	const other = "4\tmodule-tunnel-source server=unix:/other source_name=mic_ab x\n"

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	run := func() (*exec.Cmd, io.Closer, string) {
		mustWrite(t, filepath.Join(bin, "log"), "")
		mustWrite(t, filepath.Join(bin, "modules"), "3\tmodule-tunnel-source server=unix:/old source_name=mic_a x\n"+other)

		cmd := exec.CommandContext(ctx, "sh", "-c", micScript, "sh", filepath.Join(bin, "sock"), "mic_a")

		stdin, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}

		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}

		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}

		on, _ := bufio.NewReader(out).ReadString('\n') // "" when it ended first

		return cmd, stdin, on
	}

	log := func() string { return mustRead(t, filepath.Join(bin, "log")) }

	mustWrite(t, filepath.Join(bin, "late"), "")

	cmd, stdin, on := run()
	if on != "on\n" {
		t.Fatalf("it says %q:\n%s", on, log())
	}

	if got := log(); !strings.HasPrefix(got, "list short modules\nunload-module 3\nload-module module-tunnel-source server=unix:"+bin+"/sock ") {
		t.Fatalf("it ran\n%s", got)
	}

	_ = stdin.Close()
	_ = cmd.Wait()

	if got := log(); !strings.HasSuffix(got, "\nunload-module 7\n") {
		t.Fatalf("after ssh ended it ran\n%s", got)
	}

	cmd, _, _ = run()

	mustWrite(t, filepath.Join(bin, "modules"), other)

	if err := cmd.Wait(); err != nil {
		t.Fatalf("the source went away: %v", err)
	}

	if err := os.Remove(filepath.Join(bin, "there")); err != nil {
		t.Fatal(err)
	}

	cmd, _, on = run()
	if err := cmd.Wait(); err == nil || on != "" || !strings.HasSuffix(log(), "\nunload-module 7\n") {
		t.Fatalf("a source that never came: %q, %v\n%s", on, err, log())
	}
}

// TestUpdatingHostConnects: a host whose daemon an update stops is connecting,
// not unreachable: its connection had to end.
func TestUpdatingHostConnects(t *testing.T) {
	a, _, sock, homeB := twoMachines(t)

	setHosts := func(hosts ...string) {
		a.mu.Lock()
		a.state.Settings.Hosts = hosts
		a.mu.Unlock()
		a.syncHosts()
	}

	setHosts()

	drop := make(chan func(), 10)
	a.link = droppedLink{localLink{sock: sock, home: homeB}, drop}

	setHosts("box")

	host := func() proto.Host { return a.hostList()[0] }

	for _, updating := range []bool{true, false} {
		waitFor(t, "box to be reached", func() bool { return host().State == "connected" })

		a.hostsMu.Lock()
		a.hosts["box"].updating = updating
		a.hostsMu.Unlock()

		end := <-drop
		for len(drop) > 0 { // the last one: a try before it may have failed
			end = <-drop
		}

		end()
		waitFor(t, "the connection to end", func() bool { return host().State != "connected" })

		if h := host(); (h.State == "connecting") != updating || (h.Error == "") != updating {
			t.Fatalf("updating %v: box is %s %q", updating, h.State, h.Error)
		}
	}
}

// TestHostAccounts: host.list names the profiles of a host's agents, as its
// daemon measures them again.
func TestHostAccounts(t *testing.T) {
	_, b, _, _ := twoMachines(t)

	b.mu.Lock()
	b.usage.Accounts = []proto.Account{{Agent: "claude", Name: "default"}, {Agent: "claude", Name: "work", Env: []string{"CLAUDE_CONFIG_DIR=/w"}}}
	b.mu.Unlock()
	b.broadcast(proto.Event{Kind: "usage"})

	waitFor(t, "box's profiles to be listed here", func() bool {
		var hs []proto.Host
		call(t, "host.list", nil, &hs)

		return len(hs) == 1 && len(hs[0].Accounts) == 2 && hs[0].Accounts[1].Name == "work"
	})
}

// TestHostLoad: host.load measures this machine, and asks a host's daemon for
// its own.
func TestHostLoad(t *testing.T) {
	bin := t.TempDir()
	for _, prog := range []string{"nvidia-smi", "ioreg"} { // two GPUs, one busier than any this machine has
		mustScript(t, filepath.Join(bin, prog), "#!/bin/sh\nprintf '7\\n100\\n'\n")
	}

	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	twoMachines(t)

	for _, name := range []string{"", "box"} {
		var l proto.Load
		call(t, "host.load", map[string]string{"name": name}, &l)

		if l.CPU < 0 || l.CPU > 100 || l.MemUsed == 0 || l.MemUsed > l.MemTotal || l.DiskTotal == 0 || l.DiskFree > l.DiskTotal {
			t.Fatalf("host %q is loaded %+v", name, l)
		}

		if l.GPU == nil || *l.GPU != 100 {
			t.Fatalf("host %q has its GPU at %v, want 100", name, l.GPU)
		}
	}

	if err := proto.Call("host.load", map[string]string{"name": "nowhere"}, nil); err == nil {
		t.Fatal("a machine that is no host was measured")
	}
}

func TestMapHome(t *testing.T) {
	for _, c := range []struct{ p, from, to, want string }{
		{"/home/a/src/p", "/home/a", "/Users/b", "/Users/b/src/p"},
		{"/home/a", "/home/a/", "/home/b", "/home/b"},
		{"/home/ab/x", "/home/a", "/home/b", ""},
		{"/srv/x", "/home/a", "/home/b", ""},
		{"/home/a/a..b/.claude/w x", "/home/a", "/home/b", "/home/b/a..b/.claude/w x"},
		{"/home/a/../../etc/x", "/home/a", "/home/b", ""},
		{"/home/a/new/../src", "/home/a", "/home/b", ""}, // under home, but there only once new is made
	} {
		if got, _ := mapHome(c.p, c.from, c.to); got != c.want {
			t.Errorf("mapHome(%q, %q, %q) = %q, want %q", c.p, c.from, c.to, got, c.want)
		}
	}
}

// TestMoveHostKeepsCommits: a move back to a clean worktree that has a commit
// made here since the session left is refused, the commit kept.
func TestMoveHostKeepsCommits(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	_, _, _, _ = twoMachines(t)
	home := os.Getenv("HOME")

	proj, wt := filepath.Join(home, "src", "p"), filepath.Join(home, "wt", "feat")
	mustWrite(t, filepath.Join(proj, "README"), "one\n")
	mustGit(t, proj, "init", "-q", "-b", "main")
	mustGit(t, proj, "add", ".")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")
	mustGit(t, proj, "worktree", "add", "-q", "-b", "feat", wt)

	var s, moved proto.Session
	call(t, "session.new", map[string]any{"workspace": wt, "cmd": []string{"sleep", "300"}}, &s)
	call(t, "session.host", proto.SessionHostParams{ID: s.ID, Host: "box"}, &moved)

	mustWrite(t, filepath.Join(wt, "mine.txt"), "my work\n")
	mustGit(t, wt, "add", "mine.txt")
	mustGit(t, wt, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "my work")

	err := proto.Call("session.host", proto.SessionHostParams{ID: moved.ID, Host: "local"}, nil)

	if err == nil || !strings.Contains(err.Error(), "commits") {
		t.Fatalf("a move back over a commit made here: %v", err)
	}

	if got := mustRead(t, filepath.Join(wt, "mine.txt")); got != "my work\n" {
		t.Fatalf("mine.txt reads %q", got)
	}
}

// TestMoveHostKeepsIgnored: a move back that brings a file ignored here,
// committed there, is refused: git would write over this machine's own.
func TestMoveHostKeepsIgnored(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	_, _, _, _ = twoMachines(t)
	home := os.Getenv("HOME")

	proj, wt := filepath.Join(home, "src", "p"), filepath.Join(home, "wt", "feat")
	mustWrite(t, filepath.Join(proj, ".gitignore"), ".env\n")
	mustGit(t, proj, "init", "-q", "-b", "main")
	mustGit(t, proj, "add", ".")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")
	mustGit(t, proj, "worktree", "add", "-q", "-b", "feat", wt)
	mustWrite(t, filepath.Join(wt, ".env"), "mine\n")

	var s, moved proto.Session
	call(t, "session.new", map[string]any{"workspace": wt, "cmd": []string{"sleep", "300"}}, &s)
	call(t, "session.host", proto.SessionHostParams{ID: s.ID, Host: "box"}, &moved)

	_, there := proto.SplitHost(moved.Workspace)
	mustWrite(t, filepath.Join(there, ".env"), "theirs\n")
	mustGit(t, there, "add", "-f", ".env")
	mustGit(t, there, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "env")

	err := proto.Call("session.host", proto.SessionHostParams{ID: moved.ID, Host: "local"}, nil)

	if err == nil || !strings.Contains(err.Error(), "ignored") {
		t.Fatalf("a move back over an ignored file: %v", err)
	}

	if got := mustRead(t, filepath.Join(wt, ".env")); got != "mine\n" {
		t.Fatalf(".env here reads %q", got)
	}

	// A file of the session's where a folder is ignored here would take
	// the folder with it.
	mustGit(t, there, "rm", "-q", "--cached", ".env")
	mustWrite(t, filepath.Join(there, "d"), "theirs\n")
	mustGit(t, there, "add", "d")
	mustGit(t, there, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "d")
	mustWrite(t, filepath.Join(proj, ".git", "info", "exclude"), "d/\n")
	mustWrite(t, filepath.Join(wt, "d", "x"), "mine\n")

	err = proto.Call("session.host", proto.SessionHostParams{ID: moved.ID, Host: "local"}, nil)

	if err == nil || !strings.Contains(err.Error(), "d/x is ignored") {
		t.Fatalf("a move back over an ignored folder: %v", err)
	}

	if got := mustRead(t, filepath.Join(wt, "d", "x")); got != "mine\n" {
		t.Fatalf("d/x here reads %q", got)
	}

	// And a folder of the session's where a file is ignored here.
	mustGit(t, there, "rm", "-q", "d")
	mustWrite(t, filepath.Join(there, "e", "y"), "theirs\n")
	mustGit(t, there, "add", "e")
	mustGit(t, there, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "e")
	mustWrite(t, filepath.Join(proj, ".git", "info", "exclude"), "d/\ne\n")
	mustWrite(t, filepath.Join(wt, "e"), "mine\n")

	err = proto.Call("session.host", proto.SessionHostParams{ID: moved.ID, Host: "local"}, nil)

	if err == nil || !strings.Contains(err.Error(), "e is ignored") {
		t.Fatalf("a move back over an ignored file where it brings a folder: %v", err)
	}

	if got := mustRead(t, filepath.Join(wt, "e")); got != "mine\n" {
		t.Fatalf("e here reads %q", got)
	}
}

// TestMoveHostRetries: a move that fails once its worktree is laid there
// leaves that worktree so the next try lays it again.
func TestMoveHostRetries(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	_, _, _, _ = twoMachines(t)
	home := os.Getenv("HOME")

	proj, wt := filepath.Join(home, "src", "p"), filepath.Join(home, "wt", "feat")
	mustWrite(t, filepath.Join(proj, "README"), "one\n")
	mustGit(t, proj, "init", "-q", "-b", "main")
	mustGit(t, proj, "add", ".")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")
	mustGit(t, proj, "worktree", "add", "-q", "-b", "feat", wt)
	mustWrite(t, filepath.Join(wt, "a.txt"), "work\n")

	agent := filepath.Join(t.TempDir(), "agent")
	mustScript(t, agent, "#!/bin/sh\necho READY\nexec sleep 300\n")

	var s, moved proto.Session
	call(t, "session.new", map[string]any{"workspace": wt, "cmd": []string{agent}}, &s)

	waitFor(t, "the shell to have its script open", func() bool {
		var text string

		_ = proto.Call("session.read", proto.ReadParams{ID: s.ID}, &text) // not yet: read again

		return strings.Contains(text, "READY")
	})

	// The check finds the command there; session.new there fails to run
	// it, after restore. A new file renamed over it, which the shell that
	// has the old one open goes on reading.
	replace := func(body string) {
		mustScript(t, agent+".new", body)

		if err := os.Rename(agent+".new", agent); err != nil {
			t.Fatal(err)
		}
	}

	replace("#!/nonexistent/sh\n")

	if err := proto.Call("session.host", proto.SessionHostParams{ID: s.ID, Host: "box"}, nil); err == nil {
		t.Fatal("a move whose command does not run went through")
	}

	replace("#!/bin/sh\nexec sleep 300\n")

	if err := proto.Call("session.host", proto.SessionHostParams{ID: s.ID, Host: "box"}, &moved); err != nil {
		t.Fatalf("the second try: %v", err)
	}
}

// TestMoveHostUndoesFresh: a move that fails laying the files of a
// repository it just made takes that repository away, so the next try
// starts afresh instead of finding changes it did not leave.
func TestMoveHostUndoesFresh(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	_, _, _, homeB := twoMachines(t)
	home := os.Getenv("HOME")

	proj := filepath.Join(home, "src", "p")
	mustWrite(t, filepath.Join(proj, "README"), "one\n")
	mustWrite(t, filepath.Join(proj, "GIT~1", "x"), "no checkout takes it\n")
	mustGit(t, proj, "init", "-q", "-b", "main")
	mustGit(t, proj, "-c", "core.protectNTFS=false", "add", ".")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")

	var s, moved proto.Session
	call(t, "session.new", map[string]any{"workspace": proj, "cmd": []string{"sleep", "300"}}, &s)

	if err := proto.Call("session.host", proto.SessionHostParams{ID: s.ID, Host: "box"}, nil); err == nil {
		t.Fatal("a tree git refuses to check out moved")
	}

	there := filepath.Join(homeB, "src", "p")
	if _, err := os.Stat(there); !os.IsNotExist(err) {
		t.Fatalf("the repository made there stays: %v", err)
	}

	mustGit(t, proj, "rm", "-rq", "--cached", "GIT~1")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "two")

	if err := os.RemoveAll(filepath.Join(proj, "GIT~1")); err != nil {
		t.Fatal(err)
	}

	if err := proto.Call("session.host", proto.SessionHostParams{ID: s.ID, Host: "box"}, &moved); err != nil {
		t.Fatalf("the second try: %v", err)
	}

	if got := mustRead(t, filepath.Join(there, "README")); got != "one\n" {
		t.Fatalf("README there reads %q", got)
	}
}

// TestMoveFromLyingHost: a host names its session's worktree by a path that is
// free here only until the move makes a folder on the way. What is at its end
// is not removed as the failed move's leftover.
func TestMoveFromLyingHost(t *testing.T) {
	needProc(t)

	a, _, _, homeB := twoMachines(t)

	proj, mine := filepath.Join(homeB, "src", "p"), filepath.Join(os.Getenv("HOME"), "mine", "work.txt")
	mustWrite(t, filepath.Join(proj, "README"), "one\n")
	mustWrite(t, filepath.Join(homeB, "new", "x"), "a folder this machine lacks\n")
	mustWrite(t, mine, "my work\n")
	mustGit(t, proj, "init", "-q", "-b", "main")
	mustGit(t, proj, "add", ".")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")
	mustGit(t, proj, "worktree", "add", "-q", "-b", "feat", filepath.Join(homeB, "mine"))

	from, err := a.side("box")
	if err != nil {
		t.Fatal(err)
	}

	info := proto.Session{SessionSpec: proto.SessionSpec{ID: "abc123", Workspace: homeB + "/new/../mine", Cmd: []string{"sleep", "300"}}}

	if c := a.hostCheck(from, a.here(), info, false); len(c.Blocks) == 0 {
		t.Errorf("the check lets it move: %q", c.Warns)
	}

	if _, err := a.carry(from, a.here(), info, false); err == nil {
		t.Error("it moved")
	}

	if got := mustRead(t, mine); got != "my work\n" {
		t.Fatalf("this machine's own file reads %q", got)
	}

	mustGit(t, proj, "worktree", "add", "-q", "-b", "start", filepath.Join(homeB, ".config", "autostart"))

	info.Workspace = homeB + "/.config/autostart"
	place := filepath.Join(os.Getenv("HOME"), ".config", "autostart")

	if c := a.hostCheck(from, a.here(), info, false); !slices.ContainsFunc(c.Warns, func(w string) bool { return strings.Contains(w, place+" ") }) {
		t.Errorf("the check does not say that its files go to %s: %+v", place, c)
	}
}

// TestSnapshotCommits: a snapshot holds names of commits, of either hash, and
// of a branch, not an option a lying host answers for git here to take.
func TestSnapshotCommits(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		dir := t.TempDir()
		mustGit(t, dir, "init", "-q", "--object-format="+format)
		mustGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "one")

		s := (&Daemon{}).here()
		if _, err := s.snapshot(dir, "refs/pando/moved/x"); err != nil {
			t.Fatalf("a %s repository: %v", format, err)
		}

		honest := s.sh
		s.sh = func(script string, args ...string) *exec.Cmd {
			if slices.Contains(args, "pando: the worktree") {
				return exec.Command("echo", "--output=/some/file")
			}

			return honest(script, args...)
		}

		if sn, err := s.snapshot(dir, "HEAD"); err == nil || !strings.Contains(err.Error(), "--output") {
			t.Fatalf("a snapshot of %q: %v", sn.tree, err)
		}

		s.sh = func(script string, args ...string) *exec.Cmd {
			if slices.Contains(args, "symbolic-ref") {
				return exec.Command("echo", "-m")
			}

			return honest(script, args...)
		}

		if sn, err := s.snapshot(dir, "HEAD"); err == nil || !strings.Contains(err.Error(), "no branch") {
			t.Fatalf("a snapshot on branch %q: %v", sn.branch, err)
		}
	}
}

// TestCopyConversationStays: the folder a host says a transcript is in names
// none outside projects here, and an id that is an option of claude's is
// refused, the one a job was copied from too.
func TestCopyConversationStays(t *testing.T) {
	base := t.TempDir()
	cfg := filepath.Join(base, "cfg")

	to := (&Daemon{}).here()
	to.env = map[string]string{"CLAUDE_CONFIG_DIR": filepath.Join(base, "here", "cfg")}

	from := to
	from.env = map[string]string{"CLAUDE_CONFIG_DIR": cfg}

	mustWrite(t, filepath.Join(base, "out", "conv.jsonl"), "hello\n")
	mustWrite(t, filepath.Join(cfg, "projects", "-ws", "--settings=x.jsonl"), "hello\n")
	mustWrite(t, filepath.Join(cfg, "jobs", "aaaa1111", "state.json"), `{"sessionId":"copy","copiedFromSessionId":"--settings=x"}`)

	for _, c := range []proto.Conversation{{ID: "--settings=x"}, {ID: "copy", Job: "aaaa1111"}} {
		if id, err := copyConversation(from, to, c, "/ws", "/ws"); err == nil {
			t.Errorf("claude would resume %q", id)
		}
	}

	honest := from.sh
	from.sh = func(script string, args ...string) *exec.Cmd {
		if strings.Contains(script, "ls -dt") {
			return exec.Command("echo", "../../out/conv.jsonl")
		}

		return honest(script, args...)
	}

	if _, err := copyConversation(from, to, proto.Conversation{ID: "conv"}, "/ws", "/ws"); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(base, "here", "out")); err == nil {
		t.Fatal("the transcript landed outside the config directory")
	}
}

// TestHostCheckNamesCommand: a session that runs a command of its own, no
// agent here, moves only after the check named the command, whole or cut where
// it says so, also when a conversation is to go along: with no transcript, the
// command runs all the same.
func TestHostCheckNamesCommand(t *testing.T) {
	a, _, _, homeB := twoMachines(t)

	from, err := a.side("box")
	if err != nil {
		t.Fatal(err)
	}

	info := proto.Session{SessionSpec: proto.SessionSpec{Agent: "helper", Workspace: filepath.Join(homeB, "p")}}

	for _, conv := range []*proto.Conversation{nil, {Agent: "claude", ID: "conv"}} {
		info.Conversation = conv

		for cmd, want := range map[string]string{
			"touch\x1b[8m x":                    `"touch\x1b[8m x"`,
			"touch " + strings.Repeat("x", 500): `"touch ` + strings.Repeat("x", 182) + "…", // 200 characters in all
		} {
			info.Cmd = []string{"sh", "-c", cmd}

			c := a.hostCheck(from, a.here(), info, false)
			if !slices.ContainsFunc(c.Warns, func(l string) bool { return strings.HasSuffix(l, `this machine: "sh" "-c" `+want) }) {
				t.Errorf("with conversation %v the check warns only of %q, want %s", conv, c.Warns, want)
			}
		}
	}
}

// TestHostCheck: what would refuse a move is found before the session
// stops, and a refused move leaves it running as it was.
func TestHostCheck(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	configMarks["myagent"] = configMark{"MYAGENT_HOME", ".myagent", "auth.json", "user"}

	t.Cleanup(func() { delete(configMarks, "myagent") })

	a, _, _, homeB := twoMachines(t)
	home := os.Getenv("HOME")

	proj, wt := filepath.Join(home, "src", "p"), filepath.Join(home, "wt", "feat")
	mustWrite(t, filepath.Join(proj, "README"), "one\n")
	mustWrite(t, filepath.Join(proj, ".gitignore"), "node_modules/\n.env\n")
	mustGit(t, proj, "init", "-q", "-b", "main")
	mustGit(t, proj, "add", ".")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")
	mustGit(t, proj, "worktree", "add", "-q", "-b", "feat", wt)
	mustWrite(t, filepath.Join(wt, "node_modules", "x", "i.js"), "x\n")
	mustWrite(t, filepath.Join(wt, ".env"), "A=1\n")

	agent := filepath.Join(t.TempDir(), "myagent")
	mustScript(t, agent, "#!/bin/sh\nexec sleep 300\n")

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": wt, "cmd": []string{agent}}, &s)

	check := func() proto.HostCheck {
		var c proto.HostCheck
		call(t, "session.host", proto.SessionHostParams{ID: s.ID, Host: "box", Check: true}, &c)

		return c
	}
	has := func(lines []string, part string) bool {
		return slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, part) })
	}

	if c := check(); len(c.Blocks) > 0 || !has(c.Warns, "no myagent sign-in found on box") || !has(c.Warns, ".env, node_modules") {
		t.Fatalf("box has no sign-in, the worktree ignores two names: %+v", c)
	}

	mustWrite(t, filepath.Join(homeB, ".myagent", "auth.json"), `{"user":"u1"}`)

	if c := check(); len(c.Blocks) > 0 || has(c.Warns, "sign-in") {
		t.Fatalf("box is signed in: %+v", c)
	}

	if err := os.Rename(agent, agent+".gone"); err != nil {
		t.Fatal(err)
	}

	if c := check(); !has(c.Blocks, "myagent is not on the PATH of pando on box") {
		t.Fatalf("its program is on no PATH there: %+v", c)
	}

	if err := proto.Call("session.host", proto.SessionHostParams{ID: s.ID, Host: "box"}, nil); err == nil || !strings.Contains(err.Error(), "not on the PATH") {
		t.Fatalf("a move to a machine without its program: %v", err)
	}

	a.mu.Lock()
	kept := a.sessions[s.ID]
	a.mu.Unlock()

	if kept == nil || kept.info().Status == "asleep" {
		t.Fatal("a refused move stopped the session")
	}

	if err := os.Rename(agent+".gone", agent); err != nil {
		t.Fatal(err)
	}

	mustWrite(t, filepath.Join(homeB, "wt", "feat", "mine.txt"), "box's own\n")

	if c := check(); !has(c.Blocks, "is no worktree of") {
		t.Fatalf("box has a directory of its own where the worktree goes: %+v", c)
	}

	if err := os.RemoveAll(filepath.Join(homeB, "wt")); err != nil {
		t.Fatal(err)
	}

	out := t.TempDir()
	mustGit(t, proj, "worktree", "add", "-q", "-b", "out", filepath.Join(out, "w"))

	var o proto.Session
	call(t, "session.new", map[string]any{"workspace": filepath.Join(out, "w"), "cmd": []string{agent}}, &o)

	var c proto.HostCheck
	call(t, "session.host", proto.SessionHostParams{ID: o.ID, Host: "box", Check: true}, &c)

	if !has(c.Blocks, "outside the home directory") {
		t.Fatalf("a worktree outside the home directory: %+v", c)
	}
}

// TestMovingRefusesWake: while session.host moves a session, a client's
// wake of it or another move of it is refused, here and on a host, by id
// or by name; woken as it goes, it would run on both machines.
func TestMovingRefusesWake(t *testing.T) {
	a, _, sockB, homeB := twoMachines(t)

	var here, there proto.Session
	call(t, "session.new", map[string]any{"cmd": []string{"sh"}, "name": "mover"}, &here)

	dirB := filepath.Join(homeB, "p")
	mustWrite(t, filepath.Join(dirB, "README"), "box\n")

	if err := proto.CallAt(sockB, "session.new", map[string]any{"workspace": dirB, "cmd": []string{"sh"}}, &there); err != nil {
		t.Fatal(err)
	}

	a.hostsMu.Lock()
	a.carrying[here.ID], a.carrying["box:"+there.ID] = true, true
	a.hostsMu.Unlock()

	for _, id := range []string{here.ID, "mover", "box:" + there.ID} {
		if err := proto.Call("session.wake", map[string]string{"id": id}, nil); err == nil || !strings.Contains(err.Error(), "moving") {
			t.Fatalf("wake of %s as it moves: %v", id, err)
		}

		if err := proto.Call("session.continue", map[string]string{"id": id}, nil); err == nil || !strings.Contains(err.Error(), "moving") {
			t.Fatalf("continue of %s as it moves: %v", id, err)
		}

		if err := proto.Call("session.input", proto.InputParams{ID: id, Text: "x", Wake: true}, nil); err == nil || !strings.Contains(err.Error(), "moving") {
			t.Fatalf("input that wakes %s as it moves: %v", id, err)
		}

		if err := proto.Call("session.profile", proto.SessionProfileParams{ID: id, Name: "default"}, nil); err == nil || !strings.Contains(err.Error(), "moving") {
			t.Fatalf("a profile move of %s as it moves: %v", id, err)
		}

		if err := proto.Call("session.host", proto.SessionHostParams{ID: id, Host: "local"}, nil); err == nil || !strings.Contains(err.Error(), "moving") {
			t.Fatalf("a second move of %s: %v", id, err)
		}
	}

	if _, err := a.wakeSession(here.ID); err == nil { // the daemon's own wakes too, as a profile move's
		t.Fatal("the daemon woke a session as it moves")
	}

	var c proto.HostCheck
	call(t, "session.host", proto.SessionHostParams{ID: here.ID, Host: "box", Check: true}, &c) // a check moves nothing

	a.hostsMu.Lock()
	clear(a.carrying)
	a.hostsMu.Unlock()

	call(t, "session.wake", map[string]string{"id": here.ID}, nil)
}

// TestHostCheckRepo: what snapshot or repo would refuse is found by the
// check, and the sessions a move stops with the one it moves are named.
func TestHostCheckRepo(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	_, _, _, homeB := twoMachines(t)
	home := os.Getenv("HOME")

	checkOf := func(dir string) (proto.Session, proto.HostCheck) {
		var s proto.Session
		call(t, "session.new", map[string]any{"workspace": dir, "cmd": []string{"sh"}}, &s)

		var c proto.HostCheck
		call(t, "session.host", proto.SessionHostParams{ID: s.ID, Host: "box", Check: true}, &c)

		return s, c
	}
	has := func(lines []string, part string) bool {
		return slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, part) })
	}

	notes := filepath.Join(home, "notes")
	mustWrite(t, filepath.Join(notes, "a.md"), "a\n")

	if _, c := checkOf(notes); !has(c.Blocks, "is no git repository") || has(c.Warns, "is not on box yet") {
		t.Fatalf("a directory with no git: %+v", c)
	}

	proj := filepath.Join(home, "src", "p")
	mustWrite(t, filepath.Join(proj, "f"), "one\n")
	mustGit(t, proj, "init", "-q", "-b", "main")
	mustGit(t, proj, "add", ".")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")
	mustGit(t, proj, "checkout", "-q", "-b", "other")
	mustWrite(t, filepath.Join(proj, "f"), "other\n")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qam", "other")
	mustGit(t, proj, "checkout", "-q", "main")
	mustWrite(t, filepath.Join(proj, "f"), "main\n")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qam", "main")

	if err := exec.Command("git", "-C", proj, "-c", "user.name=t", "-c", "user.email=t@t", "merge", "-q", "other").Run(); err == nil {
		t.Fatal("the merge went through: no conflict to test")
	}

	mustWrite(t, filepath.Join(homeB, "src", "p", "box-own.txt"), "box\n")

	s, c := checkOf(proj)
	if !has(c.Blocks, "in the middle of a merge") || !has(c.Blocks, "holds files and no git repository") || len(c.Blocks) != 2 {
		t.Fatalf("a merge under way, box's own files where the project goes: %+v", c)
	}

	mustGit(t, proj, "merge", "--abort")

	var child, beside proto.Session
	call(t, "session.new", map[string]any{"workspace": proj, "cmd": []string{"sh"}, "parent": s.ID}, &child)
	call(t, "session.new", map[string]any{"workspace": proj, "cmd": []string{"sh"}}, &beside)

	call(t, "session.host", proto.SessionHostParams{ID: s.ID, Host: "box", Check: true}, &c)

	if has(c.Blocks, "merge") || !has(c.Warns, "a session started from it stops with it") || !has(c.Warns, "another session works in its worktree") {
		t.Fatalf("a shell opened from it: %+v", c)
	}
}

// olderLink refuses as a host with an older pando until older is cleared.
type olderLink struct {
	localLink
	older *atomic.Bool
}

func (l olderLink) open(ctx context.Context, host, sock string) (proto.Ping, <-chan struct{}, func(), error) {
	if l.older.Load() {
		return proto.Ping{}, nil, nil, errOlder
	}

	return l.localLink.open(ctx, host, sock)
}

// TestOlderHostUpdated: a host refused for its older pando is marked so, and
// once reached, as after an update, no more.
func TestOlderHostUpdated(t *testing.T) {
	a, _, sock, homeB := twoMachines(t)

	older := &atomic.Bool{}
	older.Store(true)

	setHosts := func(hosts ...string) {
		a.mu.Lock()
		a.state.Settings.Hosts = hosts
		a.mu.Unlock()
		a.syncHosts()
	}

	setHosts()

	a.link = olderLink{localLink{sock: sock, home: homeB}, older}

	setHosts("box")

	host := func() proto.Host {
		var hs []proto.Host
		call(t, "host.list", nil, &hs)

		return hs[0]
	}

	waitFor(t, "box refused as older", func() bool { return host().Old })

	older.Store(false)
	call(t, "host.reconnect", map[string]string{"name": "box"}, nil)

	waitFor(t, "box reached", func() bool { return host().State == "connected" })

	if host().Old {
		t.Fatal("box reached after an update is still marked older")
	}
}
