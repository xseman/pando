package daemon

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/xseman/pando/internal/proto"
)

// localLink stands in a daemon on this machine for a host's: a proxy on
// the forwarded socket instead of ssh, the host's home in its ping, and its
// shell and repositories on this machine's disk.
type localLink struct {
	sock, home string
}

func (l localLink) open(_ context.Context, _, sock string) (proto.Ping, <-chan struct{}, func(), error) {
	_ = os.MkdirAll(filepath.Dir(sock), 0o700)
	_ = os.Remove(sock)

	ln, err := net.Listen("unix", sock)
	if err != nil {
		return proto.Ping{}, nil, nil, err
	}

	var (
		mu    sync.Mutex
		conns []net.Conn
	)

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

			mu.Lock()

			conns = append(conns, c, r)
			mu.Unlock()

			go func() {
				_, _ = io.Copy(r, c)
				_ = r.Close()
			}()
			go func() {
				_, _ = io.Copy(c, r)
				_ = c.Close()
			}()
		}
	}()

	var once sync.Once

	closing := func() {
		once.Do(func() {
			_ = ln.Close()

			mu.Lock()
			for _, c := range conns {
				_ = c.Close()
			}
			mu.Unlock()
			<-done
		})
	}

	return proto.Ping{Socket: l.sock, Home: l.home}, done, closing, nil
}

func (localLink) shell(_, script string, args ...string) *exec.Cmd {
	return exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...)
}

func (localLink) url(_, path string) string { return path }
func (localLink) gitEnv(string) []string    { return nil }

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
	t.Cleanup(a.Close)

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

	t.Cleanup(b.Close)

	a.link = localLink{sock: sock, home: homeB}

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

	if err := proto.Call("session.get", map[string]string{"id": "box:nope"}, nil); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("an unknown session of box's: %v", err)
	}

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
	mustWrite(t, agent, "#!/bin/sh\necho ${1:-AGENT} $2 IN \"$PWD\" $3\nsleep 300\n")

	if err := os.Chmod(agent, 0o755); err != nil {
		t.Fatal(err)
	}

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

	var moved proto.Session
	call(t, "session.host", proto.SessionHostParams{ID: s.ID, Host: "box"}, &moved)

	host, rid := proto.SplitHost(moved.ID)
	wtB := filepath.Join(homeB, "wt", "feat")

	if host != "box" || moved.Workspace != "box:"+wtB || moved.Name != "mover" {
		t.Fatalf("moved to %s in %s named %q", moved.ID, moved.Workspace, moved.Name)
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

	transcriptB := filepath.Join(homeB, ".claude", "projects", claudeProject(wtB))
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

	var copied proto.Session
	call(t, "session.host", proto.SessionHostParams{ID: moved.ID, Host: "local", Copy: true}, &copied)

	machine, _ := os.Hostname()
	machine, _, _ = strings.Cut(machine, ".")
	branch := "feat-" + unsafeBranch.ReplaceAllString(machine, "-")

	if got := gitOut(copied.Workspace, "symbolic-ref", "--short", "HEAD"); got != branch || copied.Workspace == wt {
		t.Fatalf("the copy is on %s in %s", got, copied.Workspace)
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

func TestMapHome(t *testing.T) {
	for _, c := range []struct{ p, from, to, want string }{
		{"/home/a/src/p", "/home/a", "/Users/b", "/Users/b/src/p"},
		{"/home/a", "/home/a/", "/home/b", "/home/b"},
		{"/home/ab/x", "/home/a", "/home/b", ""},
		{"/srv/x", "/home/a", "/home/b", ""},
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
	mustWrite(t, agent, "#!/bin/sh\nexec sleep 300\n")

	if err := os.Chmod(agent, 0o755); err != nil {
		t.Fatal(err)
	}

	var s, moved proto.Session
	call(t, "session.new", map[string]any{"workspace": wt, "cmd": []string{agent}}, &s)

	if err := os.Rename(agent, agent+".gone"); err != nil { // session.new there fails, after restore
		t.Fatal(err)
	}

	if err := proto.Call("session.host", proto.SessionHostParams{ID: s.ID, Host: "box"}, nil); err == nil {
		t.Fatal("a move whose command is gone went through")
	}

	if err := os.Rename(agent+".gone", agent); err != nil {
		t.Fatal(err)
	}

	if err := proto.Call("session.host", proto.SessionHostParams{ID: s.ID, Host: "box"}, &moved); err != nil {
		t.Fatalf("the second try: %v", err)
	}
}
