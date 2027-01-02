package daemon

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/xseman/pando/internal/font"
	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
)

// start points pando at a scratch runtime/config/data dir and returns a boot
// func; calling it again after Close restarts the daemon on the same dirs.
func start(tb testing.TB) func() *Daemon {
	tb.Helper()
	tmp := tb.TempDir()
	tb.Setenv("PANDO_RUNTIME_DIR", filepath.Join(tmp, "run"))

	if err := os.MkdirAll(proto.Dir(), 0o700); err != nil {
		tb.Fatalf("mkdir %s: %v", proto.Dir(), err)
	}

	boot := func() *Daemon {
		d, err := New(filepath.Join(tmp, "cfg"), filepath.Join(tmp, "cfg"), filepath.Join(tmp, "data"))
		if err != nil {
			tb.Fatal(err)
		}

		_ = os.Remove(proto.SocketPath()) // a previous boot's socket, if any

		ln, err := net.Listen("unix", proto.SocketPath())
		if err != nil {
			tb.Fatal(err)
		}

		go func() { _ = d.Serve(ln) }() // Close makes Accept return

		return d
	}

	return boot
}

// hasProc reports /proc, where pando reads what a process runs: Linux only.
func hasProc() bool {
	_, err := os.Stat("/proc/self/stat")
	return err == nil
}

// needProc skips a test of what pando reads in /proc.
func needProc(t *testing.T) {
	t.Helper()

	if !hasProc() {
		t.Skip("no /proc here")
	}
}

// waitFor polls cond until it holds. The deadline is generous: a CI runner
// under -race takes seconds to start a shell, and a fallback waits out
// quickExit first; a condition that holds returns at once either way.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()

	for deadline := time.Now().Add(45 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return
		}
	}

	t.Fatalf("timed out waiting for %s", what)
}

// inCall reports that a goroutine is in the function named: a count of them all
// has those of an earlier call among them, about to end.
func inCall(function string) bool {
	stacks := make([]byte, 1<<20)

	return strings.Contains(string(stacks[:runtime.Stack(stacks, true)]), function+"(")
}

// call sends one request to the running daemon; an error fails the test here
// rather than as a puzzling assertion further down.
func call(tb testing.TB, method string, params, out any) {
	tb.Helper()

	if err := proto.Call(method, params, out); err != nil {
		tb.Fatalf("%s: %v", method, err)
	}
}

// mustWrite writes a file and the directories above it, or fails the test.
func mustWrite(t *testing.T, path, content string) {
	t.Helper()

	_ = os.MkdirAll(filepath.Dir(path), 0o755) // a failing WriteFile names the path
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// mustScript is mustWrite for a program the test runs.
func mustScript(t *testing.T, path, content string) {
	t.Helper()
	mustWrite(t, path, content)

	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatalf("mustScript %s: %v", path, err)
	}
}

// mustRead returns a file the test is about to assert on, or fails the test.
func mustRead(t *testing.T, path string) string {
	t.Helper()

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return string(b)
}

// touch dates a file an hour into the future, so the daemon sees a foreign
// write. reloadConfig compares mtimes for inequality, and every touch lands on
// a later clock reading, so repeated touches of one file keep reloading it.
func touch(t *testing.T, path string) {
	t.Helper()

	at := time.Now().Add(time.Hour)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

// mustGit runs a git command in root, or fails the test naming the command.
func mustGit(t *testing.T, root string, args ...string) {
	t.Helper()

	if _, err := git.Run(root, args...); err != nil {
		t.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
}

func TestDaemon(t *testing.T) {
	boot := start(t)
	d := boot()

	repo := t.TempDir()
	for _, a := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "i"}} {
		mustGit(t, repo, a...)
	}

	events, err := proto.Subscribe()
	if err != nil {
		t.Fatal(err)
	}

	var root string
	call(t, "project.add", map[string]string{"path": filepath.Join(repo, ".")}, &root)

	if ev := <-events; ev.Kind != "workspaces" {
		t.Fatalf("event = %+v", ev)
	}

	var ws proto.Workspace
	call(t, "workspace.new", map[string]string{"project": root, "branch": "feat/x"}, &ws)

	var list []proto.Workspace
	call(t, "workspace.list", nil, &list)

	if len(list) != 2 || list[1].Branch != "feat/x" || !list[0].Main {
		t.Fatalf("workspaces = %+v", list)
	}

	// Without a branch the daemon names one, as herdr does.
	var named proto.Workspace
	call(t, "workspace.new", map[string]string{"project": root}, &named)

	if !strings.HasPrefix(named.Branch, "worktree/") || filepath.Base(named.Path) != strings.ReplaceAll(named.Branch, "/", "-") {
		t.Fatalf("unnamed worktree = %+v", named)
	}

	call(t, "workspace.remove", map[string]string{"path": named.Path}, nil)

	// project.move reorders the project list the Spaces tree walks. A second
	// project goes to the top, an index past the end clamps to the last place.
	second := t.TempDir()

	var root2 string
	call(t, "project.add", map[string]string{"path": second}, &root2)

	order := func() []string {
		var st proto.State
		call(t, "state.get", nil, &st)

		return st.Projects
	}
	if got := order(); len(got) != 2 || got[0] != root || got[1] != root2 {
		t.Fatalf("projects after add = %v", got)
	}

	call(t, "project.move", proto.MoveParams{Path: root2, To: 0}, nil)

	if got := order(); got[0] != root2 || got[1] != root {
		t.Fatalf("after moving to the top = %v", got)
	}

	call(t, "project.move", proto.MoveParams{Path: root2, To: 99}, nil)

	if got := order(); got[0] != root || got[1] != root2 {
		t.Fatalf("an index past the end clamps to the last place = %v", got)
	}

	if err := proto.Call("project.move", proto.MoveParams{Path: "/nowhere", To: 0}, nil); err == nil {
		t.Fatal("moving a path that is not a project must fail")
	}

	// Settings patches merge into config.toml's values; unknown keys are errors.
	call(t, "state.set", map[string]any{"settings": map[string]any{"hidden": false}, "drafts": map[string]string{root: "wip"}}, nil)

	var st proto.State
	call(t, "state.get", nil, &st)

	if st.Settings.Hidden || st.Settings.TabSize != 4 || !st.Settings.Sounds || st.Drafts[root] != "wip" || st.Agents["shell"] == nil {
		t.Fatalf("state = %+v", st)
	}

	call(t, "state.set", map[string]any{"last_workspace": root}, nil)
	call(t, "state.get", nil, &st)

	if st.LastWorkspace != root || st.Drafts[root] != "wip" {
		t.Fatalf("last workspace = %q, drafts %v", st.LastWorkspace, st.Drafts)
	}
	// Open editors are kept per workspace; null or an empty list forgets it.
	eds := map[string]proto.Editors{root: {Open: []proto.Editor{{Path: root + "/a.go", Line: 3, Col: 1, Top: 2}}}}
	call(t, "state.set", map[string]any{"editors": eds}, nil)
	call(t, "state.get", nil, &st)

	if len(st.Editors[root].Open) != 1 || st.Editors[root].Open[0].Line != 3 || st.Editors[root].Open[0].Top != 2 {
		t.Fatalf("editors = %+v", st.Editors)
	}

	call(t, "state.set", map[string]any{"editors": map[string]any{root: nil}}, nil)

	var fresh proto.State // decoding into st would merge into its map
	call(t, "state.get", nil, &fresh)

	if len(fresh.Editors) != 0 {
		t.Fatalf("forgotten editors = %+v", fresh.Editors)
	}
	// So is the Terminal panel, its height and the left panel's width with it.
	call(t, "state.set", map[string]any{"panel_width": 48, "panel_hidden": true, "panel_hidden_right": true, "terminal_height": 9, "terminals": map[string]proto.Terminal{root: {Open: true, Tab: "t1"}}}, nil)

	var terms proto.State
	call(t, "state.get", nil, &terms)

	if terms.Terminals[root] != (proto.Terminal{Open: true, Tab: "t1"}) || terms.Width != 48 || !terms.Hidden || !terms.HiddenR || terms.TermH != 9 {
		t.Fatalf("terminals = %+v, panel %d wide, terminal %d high", terms.Terminals, terms.Width, terms.TermH)
	}

	call(t, "state.set", map[string]any{"terminals": map[string]any{root: nil}}, nil)

	terms = proto.State{}
	call(t, "state.get", nil, &terms)

	if len(terms.Terminals) != 0 {
		t.Fatalf("forgotten terminals = %+v", terms.Terminals)
	}
	// The Spaces headings folded, a whole list each time.
	var views proto.State

	call(t, "state.set", map[string]any{"spaces_folded": []string{root, "/gone"}}, nil)
	call(t, "state.get", nil, &views)

	if !slices.Equal(views.Folded, []string{root, "/gone"}) {
		t.Fatalf("folded = %v", views.Folded)
	}

	call(t, "state.set", map[string]any{"spaces_folded": []string{}}, nil)

	views = proto.State{}
	call(t, "state.get", nil, &views)

	if len(views.Folded) != 0 {
		t.Fatalf("unfolded = %v", views.Folded)
	}

	pane := func(title string, h int) map[string]any {
		return map[string]any{"settings": map[string]any{"keys": map[string]any{title: strconv.Itoa(h)}}}
	}
	call(t, "state.set", pane("Graph", 5), nil)
	call(t, "state.set", pane("File History", 3), nil)
	call(t, "state.get", nil, &st)

	if st.Settings.Keys["Graph"] != "5" || st.Settings.Keys["File History"] != "3" || st.Settings.Hidden {
		t.Fatalf("merged settings = %+v", st.Settings)
	}

	if err := proto.Call("state.set", map[string]any{"settings": map[string]any{"widht": 3}}, nil); err == nil || !strings.Contains(err.Error(), "widht") {
		t.Fatalf("unknown setting: err = %v", err)
	}

	if got := proto.DaemonBuild(); got == "" || got != proto.BuildID() {
		t.Fatalf("daemon build %q, client build %q", got, proto.BuildID())
	}

	// A shell session: type into it, read the screen back.
	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": ws.Path, "cmd": []string{"sh"}, "cols": 40, "rows": 10}, &s)
	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "echo hel''lo; pwd\r"}, nil)

	var text string

	waitFor(t, "echo output", func() bool {
		call(t, "session.read", map[string]any{"id": s.ID}, &text)
		return strings.Contains(text, "hello\n") && strings.Contains(text, "feat-x")
	})
	// Keys are encoded by the emulator: ctrl+u clears the line, enter runs it.
	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "garbage", Keys: []proto.Key{{Code: 'u', Mod: 4 /*ctrl*/}}}, nil)
	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "printf '\\033]0;T1\\007'", Keys: []proto.Key{{Code: 13}}}, nil)
	waitFor(t, "title", func() bool {
		var ss []proto.Session
		call(t, "session.list", nil, &ss)

		return len(ss) == 1 && ss[0].Title == "T1"
	})
	// What runs in the foreground reaches clients, where /proc tells, and so
	// does a rename, which a restart keeps.
	if hasProc() {
		waitFor(t, "program", func() bool {
			var ss []proto.Session
			call(t, "session.list", nil, &ss)

			return len(ss) == 1 && ss[0].Program == "sh"
		})
	}

	call(t, "session.rename", map[string]string{"id": s.ID, "name": " build "}, nil)
	call(t, "session.flag", map[string]any{"id": s.ID, "flagged": true}, nil)

	// Shifted letters arrive as text; OSC 11 queries get the client's colors.
	// `read -d` and $'\a' are bash builtins, so this session names bash rather
	// than sh: /bin/sh is dash on the CI runner and would swallow both.
	shell, err := exec.LookPath("bash")
	if err != nil {
		t.Fatalf("look up bash: %v", err)
	}

	var light proto.Session
	call(t, "session.new", map[string]any{"workspace": ws.Path, "cmd": []string{shell}, "bg": "#fafafa"}, &light)
	// read stops at the reply's BEL, so input typed later cannot race ahead of
	// the reply; ${x#?} drops its ESC, or the echo would be parsed as OSC again.
	call(t, "session.input", proto.InputParams{ID: light.ID, Text: "printf '\\033]11;?\\007' >/dev/tty; read -r -d $'\\a' x; echo \"<${x#?}>\"", Keys: []proto.Key{{Code: 13}}}, nil)
	waitFor(t, "bg reply", func() bool {
		call(t, "session.read", map[string]any{"id": light.ID}, &text)
		return strings.Contains(text, "rgb:fafa/fafa/fafa>")
	})
	call(t, "session.input", proto.InputParams{ID: light.ID, Text: "echo shift", Keys: []proto.Key{{Code: 'a', Mod: 1, Text: "A"}, {Code: 13}}}, nil)
	waitFor(t, "shifted key", func() bool {
		call(t, "session.read", map[string]any{"id": light.ID}, &text)
		return strings.Contains(text, "\nshiftA")
	})
	call(t, "session.kill", map[string]string{"id": light.ID}, nil)

	var scr proto.Screen
	call(t, "session.screen", proto.ScreenParams{ID: s.ID, Cols: 30, Rows: 5}, &scr)

	if len(scr.Lines) != 5 || scr.Cols != 30 {
		t.Fatalf("resized screen has %d lines of %d columns", len(scr.Lines), scr.Cols)
	}

	if runtime.GOOS == "linux" { // the shell's directory, for its relative paths: /proc tells
		sub := filepath.Join(ws.Path, "sub")
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatal(err)
		}

		sub, _ = filepath.EvalSymlinks(sub)
		call(t, "session.input", proto.InputParams{ID: s.ID, Text: "cd " + sub + "\r"}, nil)
		waitFor(t, "the shell's directory", func() bool {
			call(t, "session.screen", proto.ScreenParams{ID: s.ID}, &scr)
			return scr.Cwd == sub
		})
	}

	remove := func() error { return proto.Call("workspace.remove", map[string]string{"path": ws.Path}, nil) }
	if err := remove(); err == nil || !strings.HasPrefix(err.Error(), proto.ErrHasSessions) {
		t.Fatalf("removing a workspace with live sessions: %v", err)
	}

	// What git would not remove is refused for that, before its sessions are killed for it.
	unsaved := filepath.Join(ws.Path, "unsaved")
	mustWrite(t, unsaved, "x")

	if err := remove(); err == nil || strings.HasPrefix(err.Error(), proto.ErrHasSessions) {
		t.Fatalf("removing a workspace with an untracked file: %v", err)
	}

	if err := os.Remove(unsaved); err != nil {
		t.Fatal(err)
	}

	// Screen events arrive for output.
	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "echo x\r"}, nil)
	waitFor(t, "screen event", func() bool {
		select {
		case ev := <-events:
			return ev.Kind == "screen" && ev.ID == s.ID
		default:
			return false
		}
	})

	// Restart: the session is respawned from the saved spec.
	d.Close()
	d = boot()

	var ss []proto.Session
	call(t, "session.list", nil, &ss)

	if len(ss) != 1 || ss[0].ID != s.ID || ss[0].Workspace != ws.Path || ss[0].Name != "build" || !ss[0].Flagged {
		t.Fatalf("after restart sessions = %+v", ss)
	}

	var reloaded proto.State
	call(t, "state.get", nil, &reloaded)

	if reloaded.Settings.Keys["File History"] != "3" || reloaded.Settings.Hidden {
		t.Fatalf("settings after restart: %+v", reloaded.Settings)
	}

	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "exit 3\r"}, nil)
	waitFor(t, "exit", func() bool {
		call(t, "session.list", nil, &ss)
		return ss[0].Status == "exited" && ss[0].ExitCode == 3 && ss[0].Attention
	})
	call(t, "session.kill", map[string]string{"id": s.ID}, nil)
	call(t, "workspace.remove", map[string]string{"path": ws.Path}, nil)

	if err := proto.Call("nope", nil, nil); err == nil || !strings.Contains(err.Error(), "unknown method") {
		t.Fatalf("unknown method err = %v", err)
	}

	d.Close()
}

// TestSessionBusyUntilOutput keeps a session that has printed nothing running:
// idle on the first tick told session new --wait it was ready before it drew.
func TestSessionBusyUntilOutput(t *testing.T) {
	s := &session{status: "running"}
	s.tick(time.Now())

	if s.status != "running" {
		t.Fatalf("no output yet: %q", s.status)
	}
}

func TestAttentionAfterUnseenBurst(t *testing.T) {
	now := time.Now()

	s := &session{status: "running", busySince: now.Add(-5 * time.Second), lastOutput: now.Add(-2 * time.Second)}
	if !s.tick(now) || s.status != "idle" || !s.attention {
		t.Fatalf("long unseen burst: %+v", s)
	}

	s = &session{status: "running", busySince: now.Add(-5 * time.Second), lastOutput: now.Add(-2 * time.Second), lastViewed: now}
	s.tick(now)

	if s.attention {
		t.Fatal("viewed session must not need attention")
	}
}

// TestUpdatedSkipsRedraw keeps Updated where it was through the redraw a
// resize prompts, as a click on the session sends: only a change of status
// or input moves it, so a list sorted by Updated stays put under the click.
func TestUpdatedSkipsRedraw(t *testing.T) {
	now := time.Now()
	before := now.Add(-time.Minute)

	s := &session{status: "idle", active: before, resized: now.Add(-100 * time.Millisecond), lastOutput: now}
	if s.tick(now) || s.status != "idle" || !s.info().Updated.Equal(before) {
		t.Fatalf("redraw after a resize: %+v", s)
	}

	s.resized, s.busySince = now.Add(-time.Minute), now.Add(-longBurst)
	if !s.tick(now) || s.status != "running" || !s.info().Updated.Equal(now) {
		t.Fatalf("output: %+v", s)
	}
}

// TestUpdatedSkipsStartGrace keeps Updated through the status changes of a
// session's first startGrace, its agent coming back after a restart, so an
// idle session does not read as just changed.
func TestUpdatedSkipsStartGrace(t *testing.T) {
	now := time.Now()
	before := now.Add(-3 * time.Hour)

	s := &session{status: "running", started: now.Add(-5 * time.Second), active: before, lastOutput: now.Add(-2 * time.Second)}
	if !s.tick(now) || s.status != "idle" || !s.info().Updated.Equal(before) {
		t.Fatalf("settling after the start: %+v", s.info())
	}

	s.started, s.busySince = now.Add(-time.Minute), now.Add(-longBurst)
	s.lastOutput = now

	if !s.tick(now) || s.status != "running" || !s.info().Updated.Equal(now) {
		t.Fatalf("past the grace a change moves it: %+v", s.info())
	}
}

// TestViewingClearsAttentionForClients guards a stale "✓": session.screen
// cleared attention behind tick's back, so no "sessions" event went out and
// an attached TUI kept showing the session as unseen.
func TestViewingClearsAttentionForClients(t *testing.T) {
	d := start(t)()
	defer d.Close()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sh", "-c", "exit 3"}}, &s)
	waitFor(t, "an unseen exit to need attention", func() bool {
		var ss []proto.Session
		call(t, "session.list", nil, &ss)

		return len(ss) == 1 && ss[0].Status == "exited" && ss[0].Attention
	})

	events := subscribed(t)
	call(t, "session.screen", proto.ScreenParams{ID: s.ID}, nil)

	for timeout := time.After(5 * time.Second); ; {
		select {
		case ev := <-events:
			if ev.Kind != "sessions" {
				continue
			}

			var ss []proto.Session
			call(t, "session.list", nil, &ss)

			if ss[0].Attention {
				t.Fatalf("after a sessions event, a viewed session still needs attention: %+v", ss[0])
			}

			return

		case <-timeout:
			t.Fatal("viewing the session sent no sessions event")
		}
	}
}

func TestSessionClosesOnCleanExit(t *testing.T) {
	d := start(t)()
	defer d.Close()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sh", "-c", "sleep 0.3"}}, &s)
	waitFor(t, "a clean exit to close the session", func() bool {
		var ss []proto.Session
		call(t, "session.list", nil, &ss)

		return len(ss) == 0
	})

	var st proto.State
	call(t, "state.get", nil, &st)

	if len(st.Sessions) != 0 {
		t.Fatalf("closed session still saved: %+v", st.Sessions)
	}
}

// TestSessionClosesOnCancelledPicker: claude --resume, left with Esc, exits 1
// without a conversation open; the session closes as a clean exit does.
func TestSessionClosesOnCancelledPicker(t *testing.T) {
	d := start(t)()
	defer d.Close()

	d.mu.Lock()
	d.state.ResumeID = map[string][]string{"picker": {"sh", "-c", "sleep 0.3; exit 1", "{id}"}}
	d.mu.Unlock()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "agent": "picker", "cmd": []string{"sh", "-c", "sleep 0.3; exit 1"}}, &s)
	waitFor(t, "a cancelled picker to close the session", func() bool {
		var ss []proto.Session
		call(t, "session.list", nil, &ss)

		return len(ss) == 0
	})
}

// TestConcurrentState guards a fatal bug: state.get marshalled proto.State
// after dropping d.mu, so the encoder walked Drafts, Editors and the settings
// maps while another connection's state.set wrote them — "concurrent map
// iteration and map write", which no recover catches and which takes every
// session down with the daemon.
func TestConcurrentState(t *testing.T) {
	d := start(t)()
	defer d.Close()
	// proto.Call, not the call helper: t.Fatalf belongs to the test goroutine.
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for n := range 40 {
				ws := fmt.Sprintf("/ws/%d/%d", i, n)

				err := proto.Call("state.set", map[string]any{
					"drafts":   map[string]string{ws: "wip"},
					"editors":  map[string]any{ws: map[string]any{"open": []any{map[string]any{"path": ws + "/a.go"}}}},
					"settings": map[string]any{"keys": map[string]any{ws: strconv.Itoa(n)}},
					"agents":   map[string][]string{ws: {"sh", "-c", ws}},
				}, nil)
				if err != nil {
					t.Errorf("state.set: %v", err)
					return
				}
			}
		})
		wg.Go(func() {
			for range 40 {
				var st proto.State
				if err := proto.Call("state.get", nil, &st); err != nil {
					t.Errorf("state.get: %v", err)
					return
				}
			}
		})
	}

	wg.Wait()

	var st proto.State
	call(t, "state.get", nil, &st)

	if len(st.Drafts) != 160 || len(st.Editors) != 160 || len(st.Settings.Keys) != 160 {
		t.Fatalf("drafts %d editors %d panes %d, want 160 each", len(st.Drafts), len(st.Editors), len(st.Settings.Keys))
	}
}

// TestInstanceState keeps a named instance's state.json in a directory of its
// own, config.toml shared with the default instance, and names the instance
// in the state it sends.
func TestInstanceState(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("PANDO_CONFIG_DIR", cfg)
	t.Setenv("PANDO_INSTANCE", "nike")

	d, err := New(proto.ConfigDir(), StateDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := d.setState(json.RawMessage(`{"settings":{"diff_view":"split"},"drafts":{"/p":"x"}}`)); err != nil {
		t.Fatal(err)
	}

	state := mustRead(t, filepath.Join(cfg, "instances", "nike", "state.json"))
	if b := mustRead(t, filepath.Join(cfg, "config.toml")); !strings.Contains(b, `diff_view = "split"`) || !strings.Contains(state, `"/p": "x"`) {
		t.Fatalf("config.toml:\n%s\nstate.json:\n%s", b, state)
	}

	if _, err := os.Stat(filepath.Join(cfg, "state.json")); !errors.Is(err, os.ErrNotExist) || d.state.Instance != "nike" {
		t.Fatalf("the default's state.json: %v, instance %q", err, d.state.Instance)
	}
}

// TestStateDropsGoneWorkspaces forgets the tabs and Terminal panel of a
// workspace removed while the daemon was down, and keeps a draft.
func TestStateDropsGoneWorkspaces(t *testing.T) {
	cfg, ws, gone := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "removed")
	mustWrite(t, filepath.Join(cfg, "state.json"), `{
		"drafts": {"`+gone+`": "unsaved"},
		"editors": {"`+ws+`": {}, "`+gone+`": {}},
		"terminals": {"`+ws+`": {"open": true}, "`+gone+`": {"open": true}}
	}`)

	d, err := New(cfg, cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	st := d.state
	if _, ok := st.Editors[gone]; ok || len(st.Editors) != 1 || len(st.Terminals) != 1 || st.Drafts[gone] != "unsaved" {
		t.Fatalf("editors %v, terminals %v, drafts %v", st.Editors, st.Terminals, st.Drafts)
	}
}

// TestConfigStaysPrivate saves a config.toml made private without opening it up.
func TestConfigStaysPrivate(t *testing.T) {
	cfg := t.TempDir()
	path := filepath.Join(cfg, "config.toml")

	d, err := New(cfg, cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := d.setState(json.RawMessage(`{"agents":{"my agent":["x"]}}`)); err != nil {
		t.Fatal(err)
	}

	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("mode after a save: %v %v", st.Mode(), err)
	}
}

// TestConfigStaysLink saves a config.toml that is a link, into a repository of
// dotfiles, through it rather than over it, the file it names there yet or not.
func TestConfigStaysLink(t *testing.T) {
	for _, there := range []bool{true, false} {
		cfg, dotfiles := t.TempDir(), t.TempDir()
		path, target := filepath.Join(cfg, "config.toml"), filepath.Join(dotfiles, "pando.toml")

		if there {
			mustWrite(t, target, "hidden = false\n")
		}

		to, err := filepath.Rel(cfg, target)
		if err != nil {
			t.Fatal(err)
		}

		if err := os.Symlink(to, path); err != nil {
			t.Skip("no symlinks here:", err)
		}

		d, err := New(cfg, cfg, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}

		if _, err := d.setState(json.RawMessage(`{"agents":{"my agent":["x"]}}`)); err != nil {
			t.Fatal(err)
		}

		if st, err := os.Lstat(path); err != nil || st.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("target there %v: the link after a save: %v %v", there, st.Mode(), err)
		}

		if !strings.Contains(mustRead(t, target), "my agent") {
			t.Fatalf("target there %v: the save did not reach the file the link names", there)
		}
	}
}

// TestEmojiIcons: a config left from the emoji icons gets a new config's, in a
// terminal over ssh the ones no font is needed for.
func TestEmojiIcons(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))

	for _, k := range []string{"SSH_TTY", "KITTY_WINDOW_ID", "WEZTERM_PANE", "GHOSTTY_RESOURCES_DIR"} {
		t.Setenv(k, "")
	}

	path := filepath.Join(home, "config.toml")
	mustWrite(t, path, "icons = \"emoji\"\n")

	remote := "ascii"
	if font.Installed() { // among the system's, which a test cannot move away
		remote = "nerd"
	}

	for conn, want := range map[string]string{"": "nerd", "1 2 3 4": remote} {
		t.Setenv("SSH_CONNECTION", conn)

		if c, err := loadConfig(path); err != nil || c.Icons != want {
			t.Errorf("ssh %q: icons %q, want %q: %v", conn, c.Icons, want, err)
		}
	}
}

func TestConfig(t *testing.T) {
	cfg := t.TempDir()
	path := filepath.Join(cfg, "config.toml")

	d, err := New(cfg, cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := d.setState(json.RawMessage(`{"settings":{"diff_view":"split"},"drafts":{"/p":"x"},"editors":{"/p":{"open":[{"path":"/p/a.go","line":1,"col":0}],"active":0}}}`)); err != nil {
		t.Fatal(err)
	}

	b := mustRead(t, path)

	state := mustRead(t, filepath.Join(cfg, "state.json"))
	if !strings.Contains(b, `diff_view = "split"`) || strings.Contains(state, "settings") || !strings.Contains(state, `"/p": "x"`) || !strings.Contains(state, `"/p/a.go"`) {
		t.Fatalf("after state.set:\n%s\n%s", b, state)
	}

	// An edit outside pando reloads and notifies clients.
	events := make(chan proto.Event, 4)
	d.subs[events] = nil

	mustWrite(t, path, strings.Replace(b, "hidden = true", "hidden = false", 1))
	touch(t, path)
	d.reloadConfig()

	if d.state.Settings.Hidden || len(events) != 1 {
		t.Fatalf("reload: hidden=%v events=%d", d.state.Settings.Hidden, len(events))
	}
	// A broken file keeps the last good settings and is never overwritten.
	mustWrite(t, path, "hidden = ")
	touch(t, path)
	d.reloadConfig()

	if _, err := d.setState(json.RawMessage(`{"settings":{"tab_size":2}}`)); err == nil || d.state.Settings.Hidden {
		t.Fatalf("broken config: err=%v settings=%+v", err, d.state.Settings)
	}

	if got := mustRead(t, path); got != "hidden = " {
		t.Fatalf("broken config was overwritten: %q", got)
	}

	// Every field survives a write and a read.
	c := config{
		Settings: proto.Settings{
			Hidden: false, Icons: "ascii",
			Theme: "terminal", DiffView: "split", Colors: map[string]string{"accent": "#ff8800", "ok": "2"}, Keys: map[string]string{"ctrl+g": "view.showSearch"},
			LSP: map[string][]string{"go": {"gopls"}}, Format: map[string][]string{"ts": {"prettier", "--stdin-filepath", "$FILE"}}, FmtSave: true, Wrap: true, TabSize: 3, Spaces: true, MDWidth: 90,
			Sounds: true, Sleep: 120,
			Profiles: map[string]map[string][]string{"my agent": {"work": {"MY_AGENT_HOME=~/w"}}}, Hosts: []string{"beast", "me@box.lan"}, Mic: []string{"beast"},
			HostCard: []string{}, // none is not the default
		},
		Commands: proto.Commands{
			Agents:    map[string][]string{"my agent": {"x", "y \"z\""}},
			Resume:    map[string][]string{"my agent": {"x", "--continue"}},
			ResumeID:  map[string][]string{"my agent": {"x", "--resume", "{id}"}},
			ResumeJob: map[string][]string{"my agent": {"x", "attach", "{id}"}},
			StopJob:   map[string][]string{"my agent": {"x", "stop", "{id}"}},
			ResumeEnv: map[string][]string{"my agent": {"MY_AGENT_HOME"}},
		},
	}
	round := filepath.Join(t.TempDir(), "config.toml")
	mustWrite(t, round, string(c.encode()))

	if got, err := loadConfig(round); err != nil || !reflect.DeepEqual(got, c) {
		t.Fatalf("round trip: %v\n got %+v\nwant %+v\n%s", err, got, c, c.encode())
	}

	// A fresh config directory gets the defaults.
	fresh, err := New(t.TempDir(), t.TempDir(), t.TempDir())
	if s := fresh.state.Settings; err != nil || !s.Hidden || !s.Files || !s.Changes || !s.Machines || s.Menu != "button" || !s.Sounds || s.TabSize != 4 || s.Theme != "vscode" || s.Icons == "" || !s.HostHover || !slices.Equal(s.HostCard, proto.HostFigures()) {
		t.Fatalf("defaults: %v %+v", err, s)
	}
}

// TestOldConfig: settings that are gone load without a word, what stood
// beside them kept, and the width and height that moved to state.json with
// them. The first write of the file leaves a copy of it as it was.
func TestOldConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	old := `usage_sort = "use"
vim_mode = true
panel_borders = false
tab_size = 3
width = 32
terminal_height = 9
left = [{ views = ["files", "usage"], width = 30 }, { views = ["machines"] }]
right = ["usage", "agents"]
`
	mustWrite(t, path, old)

	said, err := os.Create(filepath.Join(dir, "stderr"))
	if err != nil {
		t.Fatal(err)
	}

	stderr := os.Stderr
	os.Stderr = said

	d, err := New(dir, dir, t.TempDir())

	os.Stderr = stderr
	_ = said.Close()

	if out := mustRead(t, said.Name()); err != nil || out != "" {
		t.Fatalf("it says %q, %v", out, err)
	}

	if d.state.Settings.TabSize != 3 || d.state.Width != 30 || d.state.TermH != 9 {
		t.Fatalf("tab size %d, panel %d wide, terminal %d high", d.state.Settings.TabSize, d.state.Width, d.state.TermH)
	}

	bak := path + ".bak"

	for _, size := range []string{"5", "6"} { // the second write has nothing old to keep
		if _, err := d.setState(json.RawMessage(`{"settings":{"tab_size":` + size + `}}`)); err != nil {
			t.Fatal(err)
		}

		if got := mustRead(t, bak); got != old {
			t.Fatalf("config.toml.bak: %q", got)
		}
	}

	if got := mustRead(t, path); strings.Contains(got, "vim_mode") || strings.Contains(got, "left =") {
		t.Fatalf("written with what is gone:\n%s", got)
	}
}

// TestOldWidth: a config.toml whose columns say no width gave them all one.
func TestOldWidth(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")

	for text, want := range map[string]int{
		`left = ["files", "git"]` + "\nwidth = 44": 44,
		`left = [{ views = ["files"] }]`:           0,
		`left = "files"` + "\nwidth = 44":          44,
	} {
		mustWrite(t, path, text)

		if got, _ := oldLayout(path); got != want {
			t.Errorf("%q: %d wide, want %d", text, got, want)
		}
	}
}

func TestResumeAgentAfterRestart(t *testing.T) {
	needProc(t)

	boot := start(t)
	d := boot()
	ws := t.TempDir()
	// A stand-in agent: a program that sits in the foreground until it is killed.
	agent := filepath.Join(ws, "myagent")
	mustScript(t, agent, "#!/bin/sh\necho AGENT UP\nsleep 300\n")

	d.mu.Lock()
	d.state.Resume = map[string][]string{"myagent": {"echo", "RESUMED"}}
	d.mu.Unlock()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{"sh"}}, &s)

	screen := func(id string) string { return screenOf(t, id, 40) }

	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "./myagent\r"}, nil)
	waitFor(t, "the agent to start", func() bool { return strings.Contains(screen(s.ID), "AGENT UP") })

	// What the ticker does: notice the program and remember how to bring it back.
	sess := d.sessions[s.ID]

	waitFor(t, "the running agent to be recognised", func() bool { return remembered(d, sess).Resume != nil })

	if got := remembered(d, sess); !reflect.DeepEqual(got.Resume, []string{"echo", "RESUMED"}) || got.Conversation != nil {
		t.Fatalf("resume = %v %v", got.Resume, got.Conversation)
	}

	// A restarted daemon respawns the shell and continues the agent in it.
	d.Close()

	d = boot()
	defer d.Close()

	var ss []proto.Session
	call(t, "session.list", nil, &ss)

	if len(ss) != 1 {
		t.Fatalf("sessions after restart: %+v", ss)
	}

	waitFor(t, "the agent to be resumed", func() bool { return strings.Contains(screen(ss[0].ID), "RESUMED") })
}

// TestResumeAgentWithoutShell is a session started as its agent, no shell
// under it: a restart runs the command that continues it in place of a fresh
// agent, rather than typing that command into one.
func TestResumeAgentWithoutShell(t *testing.T) {
	needProc(t)

	boot := start(t)
	d := boot()
	ws := t.TempDir()
	agent := filepath.Join(ws, "myagent")
	mustScript(t, agent, "#!/bin/sh\necho AGENT UP\nsleep 300\n")

	d.mu.Lock()
	d.state.Resume = map[string][]string{"myagent": {"MY_VAR='a b'", "sh", "-c", "'echo RESUMED $MY_VAR; sleep 300'"}}
	d.mu.Unlock()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{agent}}, &s)

	screen := func(id string) string { return screenOf(t, id, 40) }

	waitFor(t, "the agent to start", func() bool { return strings.Contains(screen(s.ID), "AGENT UP") })

	sess := d.sessions[s.ID]

	waitFor(t, "the agent to be recognised", func() bool { return remembered(d, sess).Resume != nil })

	if got := remembered(d, sess); !got.ResumeExec {
		t.Fatalf("an agent run as the session is not marked as one: %+v", got)
	}

	d.Close()

	d = boot()
	defer d.Close()

	var ss []proto.Session
	call(t, "session.list", nil, &ss)

	if len(ss) != 1 {
		t.Fatalf("sessions after restart: %+v", ss)
	}

	waitFor(t, "the agent to be resumed", func() bool { return strings.Contains(screen(ss[0].ID), "RESUMED a b") })

	if scr := screen(ss[0].ID); strings.Contains(scr, "AGENT UP") {
		t.Fatalf("a fresh agent started before the resume:\n%s", scr)
	}

	if !reflect.DeepEqual(ss[0].Cmd, []string{agent}) {
		t.Fatalf("cmd after restart %q, want the agent's own", ss[0].Cmd)
	}
}

// TestResumeQuotesPreset: a conversation with nothing said yet starts afresh
// as its [agents] preset, whose arguments the resume line keeps whole, as the
// new session it was got them.
func TestResumeQuotesPreset(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	d := &Daemon{}
	d.state.Agents = map[string][]string{"claude": {"claude", "--append-system-prompt", "be brief; no emoji"}}

	argv, _, _, _ := d.resume(proto.SessionSpec{Conversation: &proto.Conversation{Agent: "claude", ID: "c1"}}, map[string]string{})
	if want := []string{"claude", "--append-system-prompt", "'be brief; no emoji'"}; !slices.Equal(argv, want) {
		t.Fatalf("resume line %q, want %q", argv, want)
	}
}

// TestResumeAgentNotInstalled is an agent gone from PATH when the daemon
// restarts: its session stays asleep with what brings it back, rather than
// exit at once and forget it, and wakes once the agent is installed again.
func TestResumeAgentNotInstalled(t *testing.T) {
	needProc(t)

	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	boot := start(t)
	d := boot()
	ws := t.TempDir()
	agent := filepath.Join(bin, "myagent")
	mustScript(t, agent, "#!/bin/sh\necho AGENT UP\nsleep 300\n")

	d.mu.Lock()
	d.state.Resume = map[string][]string{"myagent": {"myagent", "--resume"}}
	d.mu.Unlock()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{"myagent"}}, &s)

	sess := d.sessions[s.ID]

	waitFor(t, "the agent to be recognised", func() bool { return remembered(d, sess).Resume != nil })

	d.Close()
	busyAt(t, d, "running", s.ID)

	if err := os.Remove(agent); err != nil {
		t.Fatal(err)
	}

	d = boot()
	defer d.Close()

	var got proto.Session
	call(t, "session.get", map[string]string{"id": s.ID}, &got)

	if got.Status != "asleep" || got.Resume == nil || got.Interrupted != "running" {
		t.Fatalf("an agent not installed: status %q, resume %q, %q cut off; want asleep with its resume, running cut off", got.Status, got.Resume, got.Interrupted)
	}

	if err := proto.Call("session.wake", map[string]string{"id": s.ID}, nil); err == nil || !strings.Contains(err.Error(), "myagent is not installed") {
		t.Fatalf("wake without the agent: %v", err)
	}

	mustScript(t, agent, "#!/bin/sh\necho RESUMED \"$@\"\nsleep 300\n")

	call(t, "session.wake", map[string]string{"id": s.ID}, nil)
	waitFor(t, "the agent to be resumed", func() bool {
		var scr proto.Screen
		call(t, "session.screen", proto.ScreenParams{ID: s.ID, Cols: 40, Rows: 8}, &scr)

		return strings.Contains(strings.Join(scr.Lines, "\n"), "RESUMED --resume")
	})
}

// TestExitedAgentKeepsResume is an agent that fails rather than is left:
// its session keeps what brings it back, for the next start to run.
func TestExitedAgentKeepsResume(t *testing.T) {
	needProc(t)

	boot := start(t)

	d := boot()
	defer d.Close()

	ws := t.TempDir()
	agent := filepath.Join(ws, "myagent")
	mustScript(t, agent, "#!/bin/sh\necho AGENT UP\nread line\nexit 1\n")

	d.mu.Lock()
	d.state.Resume = map[string][]string{"myagent": {"myagent", "--resume"}}
	d.mu.Unlock()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{agent}}, &s)

	sess := d.sessions[s.ID]

	waitFor(t, "the agent to be recognised", func() bool { return remembered(d, sess).Resume != nil })

	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "x\r"}, nil)
	waitFor(t, "the agent to fail", func() bool { return sess.info().Status == "exited" })

	if got := remembered(d, sess); got.Resume == nil {
		t.Fatalf("a failed agent forgot its resume: %+v", got)
	}
}

// screenOf is session id's screen as text, once it is cols cells wide.
func screenOf(t *testing.T, id string, cols int) string {
	t.Helper()

	var scr proto.Screen
	call(t, "session.screen", proto.ScreenParams{ID: id, Cols: cols, Rows: 8}, &scr)

	return strings.Join(scr.Lines, "\n")
}

// agentPid is the pid of the test's agent, once it holds s's terminal.
func agentPid(t *testing.T, s *session) int {
	t.Helper()

	var pid int

	waitFor(t, "the agent to hold the terminal", func() bool {
		var prog string

		pid, prog = s.foreground()

		return prog == "myagent"
	})

	return pid
}

// remembered is what the ticker does for session s: notice the program and
// remember how to bring it back. It returns the spec as it is then.
func remembered(d *Daemon, s *session) proto.SessionSpec {
	d.mu.Lock()
	defer d.mu.Unlock()

	pid, prog := s.foreground()
	d.remember(s, pid, prog)

	return s.info().SessionSpec
}

// fakeClaude publishes that process pid has conversation id open, the way
// Claude Code does.
func fakeClaude(t *testing.T, pid int, id string) {
	t.Helper()
	fakeClaudeProc(t, claudeProcess{PID: pid, SessionID: id})
}

// fakeClaudeProc publishes p as Claude Code's sessions/<pid>.json.
func fakeClaudeProc(t *testing.T, p claudeProcess) {
	t.Helper()

	pid := p.PID
	p.ProcStart = startTime(pid)

	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}

	mustWrite(t, filepath.Join(claudeDir(), "sessions", strconv.Itoa(pid)+".json"), string(b))
}

func TestResumeConversation(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	conversations["myagent"], nameFlags["myagent"] = claudeSource{}, "--name"

	t.Cleanup(func() { delete(conversations, "myagent"); delete(nameFlags, "myagent") })

	boot := start(t)
	d := boot()
	ws := t.TempDir()
	agent := filepath.Join(ws, "myagent")
	mustScript(t, agent, "#!/bin/sh\necho AGENT UP\nsleep 300\n")

	d.mu.Lock()
	d.state.Resume = map[string][]string{"myagent": {"echo", "LATEST"}}
	d.state.ResumeID = map[string][]string{"myagent": {"echo", "RESUMED", "{id}"}}
	d.state.Agents["myagent"] = []string{"echo", "FRESH"}
	cfgErr := d.saveConfig()
	d.mu.Unlock()

	if cfgErr != nil {
		t.Fatal(cfgErr)
	}

	screen := func(id string) string { return screenOf(t, id, 60) }

	// Two sessions came to have conversation one open, the third has
	// conversation two; the fourth's has nothing in it yet.
	for _, id := range []string{"one", "two", "three"} {
		mustWrite(t, filepath.Join(claudeDir(), "projects", "-ws", id+".jsonl"), "{}\n")
	}

	convs := []string{"one", "one", "two", "empty", "three"}
	ids := make([]string, len(convs))

	for i, conv := range convs {
		var s proto.Session
		call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{"sh"}}, &s)
		ids[i] = s.ID
		call(t, "session.input", proto.InputParams{ID: s.ID, Text: "./myagent\r"}, nil)
		waitFor(t, "the agent to start", func() bool { return strings.Contains(screen(s.ID), "AGENT UP") })

		sess := d.sessions[s.ID]

		pid := agentPid(t, sess)

		// The first conversation the user named, the last its agent did:
		// only the user's names the session, snake_case.
		p := claudeProcess{PID: pid, SessionID: conv}

		switch i {
		case 0:
			p.Name, p.NameSource = "Code Review", "user"
		case len(convs) - 1:
			p.Name, p.NameSource = "Fix the Login", "auto"
		}

		fakeClaudeProc(t, p)

		want := proto.Conversation{Agent: "myagent", ID: conv}
		if got := remembered(d, sess); got.Conversation == nil || !reflect.DeepEqual(*got.Conversation, want) || !reflect.DeepEqual(got.Resume, []string{"echo", "RESUMED", conv}) {
			t.Fatalf("remembered %v %v, want %v", got.Resume, got.Conversation, want)
		}
	}

	if a, b := d.sessions[ids[0]].info(), d.sessions[ids[len(ids)-1]].info(); a.Name != "code_review" || b.Name != "" {
		t.Fatalf("named %q and %q", a.Name, b.Name)
	}

	// Stopping takes the agents down with their shells.
	d.Close()
	busyAt(t, d, "running", ids...)

	// Meanwhile conversation two is opened outside pando, the first
	// session's agent outlived its terminal, as after a crash, and so did an
	// agent of a session long gone, which holds conversation three: without
	// a terminal, whatever its session, it is a leftover too.
	other := exec.Command("sleep", "60")

	other.Env = append(os.Environ(), "PANDO_SESSION=") // not from a pando session, whatever runs the test
	leftover := exec.Command("sleep", "60")

	leftover.Env = append(os.Environ(), "PANDO_SESSION="+ids[0])
	orphan := exec.Command("sleep", "60")

	orphan.Env = append(os.Environ(), "PANDO_SESSION=gone00")
	orphan.SysProcAttr = detached() // no controlling terminal: its pty went with its daemon

	for _, c := range []*exec.Cmd{other, leftover, orphan} {
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
	}

	t.Cleanup(func() { _ = other.Process.Kill(); _ = other.Wait() })

	gone, orphanGone := make(chan struct{}), make(chan struct{})

	for c, ch := range map[*exec.Cmd]chan struct{}{leftover: gone, orphan: orphanGone} {
		t.Cleanup(func() { _ = c.Process.Kill() }) // reaped below

		go func() { _ = c.Wait(); close(ch) }()
	}

	fakeClaude(t, other.Process.Pid, "two")
	fakeClaude(t, leftover.Process.Pid, "one")
	fakeClaude(t, orphan.Process.Pid, "three")

	d = boot()
	defer d.Close()

	var ss []proto.Session
	call(t, "session.list", nil, &ss)

	if len(ss) != len(convs) {
		t.Fatalf("sessions after restart: %+v", ss)
	}

	// Only a conversation that comes back has a turn to go on with: not one
	// open elsewhere, nor one that starts afresh.
	for i, want := range []string{"running", "", "", "", "running"} {
		if got := ss[i].Interrupted; got != want {
			t.Errorf("session %d says %q was cut off, want %q", i, got, want)
		}
	}

	// Its agent is told the name the user gave, not one it made up.
	waitFor(t, "conversation one to be resumed", func() bool { return strings.Contains(screen(ss[0].ID), "RESUMED one --name code_review") })
	waitFor(t, "the empty one to start afresh", func() bool { return strings.Contains(screen(ss[3].ID), "$ echo FRESH") })

	waitFor(t, "the orphan's conversation to be resumed", func() bool { return strings.Contains(screen(ss[4].ID), "RESUMED three") })

	if strings.Contains(screen(ss[4].ID), "--name") {
		t.Errorf("an agent's own name went back to it:\n%s", screen(ss[4].ID))
	}

	for _, ch := range []chan struct{}{gone, orphanGone} {
		select {
		case <-ch:
		case <-time.After(time.Second):
			t.Error("a leftover agent still runs next to its resumed conversation")
		}
	}

	for i, want := range map[int]string{1: "session code_review continues", 2: "process " + strconv.Itoa(other.Process.Pid) + " has"} {
		if got := screen(ss[i].ID); !strings.Contains(got, want) || strings.Contains(got, "$ echo") {
			t.Errorf("session %d after restart:\n%s\nwant %q", i, got, want)
		}
	}
}

func TestOSCFilter(t *testing.T) {
	var f oscFilter

	in := "\x1b]0;✳ Claude Code\x07 ▐▛\x1b]2;Über\x1b\\ x ✳"
	got := string(f.ascii([]byte(in)))

	want := "\x1b]0; Claude Code\x07 ▐▛\x1b]2;ber\x1b\\ x ✳"
	if got != want {
		t.Fatalf("ascii = %q, want %q", got, want)
	}
	// The state survives a chunk boundary inside a title.
	f = oscFilter{}
	a := f.ascii([]byte("\x1b]0;a✳"))

	b := f.ascii([]byte("b\x07é"))
	if string(a)+string(b) != "\x1b]0;ab\x07é" {
		t.Fatalf("split = %q + %q", a, b)
	}
}

func TestSessionWait(t *testing.T) {
	d := start(t)()
	defer d.Close()

	dir := t.TempDir()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": dir, "cmd": []string{"sh", "-c", "echo READY; sleep 0.4"}}, &s)

	// The screen decides, not the status: the command is still running.
	var got proto.Session
	call(t, "session.wait", proto.WaitParams{ID: s.ID, Match: "READY", Timeout: 5000}, &got)

	if got.ID != s.ID {
		t.Fatalf("match wait returned %q, want %q", got.ID, s.ID)
	}

	call(t, "session.wait", proto.WaitParams{ID: s.ID, Until: []string{"exited"}, Timeout: 5000}, &got)

	if got.Status != "exited" {
		t.Fatalf("waited for exited, got %q", got.Status)
	}
}

func TestSessionWaitErrors(t *testing.T) {
	d := start(t)()
	defer d.Close()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sh", "-c", "sleep 5"}}, &s)

	// A timeout must name the status it gave up in, so a caller can tell it
	// apart from a session that never existed.
	err := proto.Call("session.wait", proto.WaitParams{ID: s.ID, Until: []string{"exited"}, Timeout: 300}, nil)
	if err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("waiting past the timeout: %v, want a timeout", err)
	}

	if err := proto.Call("session.wait", proto.WaitParams{ID: s.ID, Until: []string{"done"}}, nil); err == nil {
		t.Fatal("wait accepted a status it cannot reach")
	}

	if err := proto.Call("session.wait", proto.WaitParams{ID: s.ID, Match: "("}, nil); err == nil {
		t.Fatal("wait accepted a match that does not compile")
	}
}

// A wait ends with what it waits on: a session killed under a wait that only
// a match would end, and a caller that hangs up, leave no wait behind.
func TestSessionWaitEnds(t *testing.T) {
	d := start(t)()
	defer d.Close()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sh", "-c", "sleep 30"}}, &s)

	errc := make(chan error, 1)

	go func() { errc <- proto.Call("session.wait", proto.WaitParams{ID: s.ID, Match: "never printed"}, nil) }()

	time.Sleep(300 * time.Millisecond) // the wait is polling
	call(t, "session.kill", map[string]string{"id": s.ID}, nil)

	select {
	case err := <-errc:
		if err == nil || !strings.Contains(err.Error(), "gone") {
			t.Fatalf("wait on a killed session: %v, want it gone", err)
		}

	case <-time.After(10 * time.Second):
		t.Fatal("a wait on a killed session never returned")
	}

	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sh", "-c", "sleep 30"}}, &s)

	conn, err := net.Dial("unix", proto.SocketPath())
	if err != nil {
		t.Fatal(err)
	}

	if err := json.NewEncoder(conn).Encode(map[string]any{"method": "session.wait", "params": proto.WaitParams{ID: s.ID, Match: "never printed"}}); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the wait to start", func() bool { return inCall("waitSession") })

	_ = conn.Close()

	waitFor(t, "the wait to end with its caller", func() bool { return !inCall("waitSession") })
}

// TestOneRequest: a caller that asks for no more hears one answer and the end
// of the connection, whatever it does with its own side.
func TestOneRequest(t *testing.T) {
	d := start(t)()
	defer d.Close()

	conn, err := net.Dial("unix", proto.SocketPath())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	_, _ = conn.Write([]byte(`{"method":"host.list"}` + "\n" + `{"method":"host.list"}` + "\n"))
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	if b, err := io.ReadAll(conn); err != nil || string(b) != `{"result":[]}`+"\n" {
		t.Fatalf("heard %q, %v", b, err)
	}
}

// TestScreenSizeCapped: a size no terminal has does not reach the emulator,
// which would allocate its cells until the daemon runs out of memory.
func TestScreenSizeCapped(t *testing.T) {
	d := start(t)()
	defer d.Close()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sh"}, "cols": 70000, "rows": 2}, &s)

	var scr proto.Screen
	call(t, "session.screen", proto.ScreenParams{ID: s.ID}, &scr)

	if scr.Cols != maxCols {
		t.Errorf("session.new took %d columns", scr.Cols)
	}

	call(t, "session.screen", proto.ScreenParams{ID: s.ID, Cols: 2, Rows: 70000}, &scr)

	if len(scr.Lines) != maxRows {
		t.Errorf("session.screen took %d rows", len(scr.Lines))
	}
}

// TestScreenWaits: a screen asked for after the version its caller has comes
// when the session draws, not before, and one of another size makes it draw. A
// request behind it ends the wait, and so does hanging up.
func TestScreenWaits(t *testing.T) {
	d := start(t)()
	defer d.Close()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sh", "-c", `echo READY; was=$(stty size); while sleep 0.05; do now=$(stty size); [ "$now" = "$was" ] || echo "SIZED $now"; was=$now; done`}}, &s)
	call(t, "session.wait", proto.WaitParams{ID: s.ID, Match: "READY", Timeout: 5000}, nil)

	c := proto.NewConn(proto.SocketPath())
	defer c.Close()

	var scr proto.Screen

	// next asks for the screen after the one it brought last, and waits for it.
	next := func(p proto.ScreenParams) <-chan error {
		p.ID, p.After = s.ID, scr.Version
		answer, came := c.Start("session.screen", p), make(chan error, 1)

		go func() {
			var got proto.Screen // of its own: what a reply leaves out is not what the last one said

			err := answer(&got)
			if err == nil {
				scr = got
			}

			came <- err
		}()

		return came
	}

	hears := func(came <-chan error, text string) {
		t.Helper()

		for {
			select {
			case err := <-came:
				if err != nil {
					t.Fatal(err)
				}

			case <-time.After(45 * time.Second):
				t.Fatalf("no screen with %s", text)
			}

			if strings.Contains(strings.Join(scr.Lines, "\n"), text) {
				return
			}

			came = next(proto.ScreenParams{})
		}
	}

	hears(next(proto.ScreenParams{}), "READY")

	came := next(proto.ScreenParams{})

	for n, quiet := 0, false; !quiet; n++ { // the event for what a screen has shown may come after it
		select {
		case err := <-came:
			if err != nil || n == 5 {
				t.Fatalf("a screen nothing was drawn on since: %v", err)
			}

			came = next(proto.ScreenParams{})

		case <-time.After(300 * time.Millisecond):
			quiet = true
		}
	}

	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "x"}, nil) // its terminal echoes it
	hears(came, "x")
	hears(next(proto.ScreenParams{Cols: 50, Rows: 9}), "SIZED 9 50")

	came = next(proto.ScreenParams{})

	if err := c.Call("session.get", map[string]string{"id": s.ID}, nil); err != nil {
		t.Fatalf("the request behind a wait: %v", err)
	}

	if err := <-came; err == nil {
		t.Fatal("a wait with a request behind it brought a screen")
	}

	other := proto.NewConn(proto.SocketPath())
	if err := other.Call("ping", nil, nil); err != nil { // the first call of a Conn waits for its answer
		t.Fatal(err)
	}

	gone := other.Start("session.screen", proto.ScreenParams{ID: s.ID, After: scr.Version})

	waitFor(t, "the wait to start", func() bool { return inCall("drawnPast") })
	other.Close()

	if err := gone(nil); err == nil {
		t.Fatal("a wait whose caller hung up brought a screen")
	}

	waitFor(t, "the wait to end with its caller", func() bool { return !inCall("drawnPast") })

	came = next(proto.ScreenParams{})

	call(t, "session.sleep", map[string]string{"id": s.ID}, nil)
	hears(came, "x")

	for scr.Version != 0 { // drawn before the sleep: the last one of a process has none to wait for
		hears(next(proto.ScreenParams{}), "x")
	}
}

// TestThinLine is a client on a slow link: the answers and events of its
// connection come as one zlib stream, each in full and one like the one before
// in next to nothing, and of the events only those it asked for.
func TestThinLine(t *testing.T) {
	d := start(t)()
	defer d.Close()

	conn, err := net.Dial("unix", proto.SocketPath())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	ask := func(request string) {
		t.Helper()

		if _, err := conn.Write([]byte(request + "\n")); err != nil {
			t.Fatal(err)
		}
	}

	const ping = `{"method":"ping","keep":true,"zlib":true}`

	ask(ping)

	var came bytes.Buffer // over the socket

	z, err := zlib.NewReader(io.TeeReader(conn, &came))
	if err != nil {
		t.Fatal(err)
	}

	lines := bufio.NewReader(z)
	hear := func() (line string, size int) {
		t.Helper()

		line, err := lines.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}

		size = came.Len()
		came.Reset() // not before the line: the first can come along with zlib's header

		return line, size
	}

	first, size := hear()

	ask(ping)

	if again, small := hear(); again != first || small > size/4 {
		t.Fatalf("%q took %d bytes, then %q %d", first, size, again, small)
	}

	ask(`{"method":"subscribe","params":{"kinds":["sessions"]}}`)
	waitFor(t, "the events to start", func() bool { d.mu.Lock(); defer d.mu.Unlock(); return len(d.subs) == 1 })
	d.broadcast(proto.Event{Kind: "screen", ID: "a1b2c3"})
	d.broadcast(proto.Event{Kind: "sessions"})

	if event, _ := hear(); event != `{"event":"sessions"}`+"\n" {
		t.Fatalf("heard %q", event)
	}
}

// What a subscriber did not ask for takes no room in its queue: a busy session
// would cost a phone on a slow network the events it waits for.
func TestBroadcastKinds(t *testing.T) {
	events := make(chan proto.Event, 1)
	d := &Daemon{subs: map[chan proto.Event][]string{events: {"sessions"}}}

	for _, kind := range []string{"screen", "screen", "sessions"} {
		d.broadcast(proto.Event{Kind: kind})
	}

	if ev := <-events; ev.Kind != "sessions" || len(d.subs) != 1 {
		t.Fatalf("heard %q, subscribed still: %t", ev.Kind, len(d.subs) == 1)
	}
}

// A client writing a byte after its wait request has not hung up: the wait
// runs on to its timeout.
func TestSessionWaitTrailingByte(t *testing.T) {
	d := start(t)()
	defer d.Close()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sh", "-c", "sleep 30"}}, &s)

	conn, err := net.Dial("unix", proto.SocketPath())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()

	b, err := json.Marshal(map[string]any{"method": "session.wait", "params": proto.WaitParams{ID: s.ID, Match: "never printed", Timeout: 3000}})
	if err != nil {
		t.Fatal(err)
	}

	_, _ = conn.Write(b)

	time.Sleep(200 * time.Millisecond)

	_, _ = conn.Write([]byte("\n")) // the line's end, in a write of its own
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))

	if n, _ := conn.Read(make([]byte, 1)); n > 0 {
		t.Fatal("the wait answered on a trailing newline, before its timeout")
	}
}

// A shell session killed as soon as it started stays killed: its shell exits
// on the kill, which is no shell failing to start for another to replace.
func TestKillAtOnceStaysKilled(t *testing.T) {
	d := start(t)()
	defer d.Close()

	dir := t.TempDir()

	for range 3 {
		var s proto.Session
		call(t, "session.new", map[string]any{"workspace": dir, "agent": "shell"}, &s)
		call(t, "session.kill", map[string]string{"id": s.ID}, nil)
	}

	time.Sleep(quickExit + time.Second) // a fallback is listed by now

	var all []proto.Session
	call(t, "session.list", nil, &all)

	if len(all) > 0 {
		t.Fatalf("killed sessions came back: %d listed", len(all))
	}
}

func TestSessionByNameAndPrefix(t *testing.T) {
	d := start(t)()
	defer d.Close()

	dir := t.TempDir()
	cmd := []string{"sh", "-c", "sleep 5"}

	var a, b proto.Session
	call(t, "session.new", map[string]any{"workspace": dir, "name": "reviewer", "cmd": cmd}, &a)
	call(t, "session.new", map[string]any{"workspace": dir, "name": "builder", "cmd": cmd}, &b)

	var got proto.Session
	call(t, "session.get", map[string]string{"id": "reviewer"}, &got)

	if got.ID != a.ID {
		t.Fatalf("by name: %q, want %q", got.ID, a.ID)
	}

	call(t, "session.get", map[string]string{"id": "build"}, &got) // a prefix of the name

	if got.ID != b.ID {
		t.Fatalf("by prefix: %q, want %q", got.ID, b.ID)
	}

	call(t, "session.get", map[string]string{"id": a.ID[:3]}, &got) // a prefix of the id

	if got.ID != a.ID {
		t.Fatalf("by id prefix: %q, want %q", got.ID, a.ID)
	}

	// A name is a handle: a second session must not be able to take it, and
	// an empty target must not resolve to whichever session comes first.
	if err := proto.Call("session.new", map[string]any{"workspace": dir, "name": "reviewer", "cmd": cmd}, nil); err == nil {
		t.Fatal("two live sessions named reviewer")
	}

	if err := proto.Call("session.rename", map[string]string{"id": b.ID, "name": "reviewer"}, nil); err == nil {
		t.Fatal("rename took a name another session answers to")
	}

	if err := proto.Call("session.get", map[string]string{"id": ""}, nil); err == nil {
		t.Fatal("an empty id resolved to a session")
	}
	// Names are snake_case, and answer to the words they were given as.
	call(t, "session.rename", map[string]string{"id": b.ID, "name": "Code Review – fáza 2"}, nil)
	call(t, "session.get", map[string]string{"id": "code review – fáza 2"}, &got)

	if got.ID != b.ID || got.Name != "code_review_faza_2" {
		t.Fatalf("renamed %q, want code_review_faza_2", got.Name)
	}
}

// adoptName takes a name the user gives the conversation in the agent each
// time it changes, and never one the agent made up.
func TestAdoptName(t *testing.T) {
	s, other := &session{}, &session{spec: proto.SessionSpec{Name: "watcher"}}
	d := &Daemon{sessions: map[string]*session{"a": s, "b": other}}

	steps := []struct {
		name   string
		byUser bool
		want   string
	}{
		{"Fix the Login", false, ""},   // the agent's: it stays nameless
		{"Watcher", true, "watcher_2"}, // the user's, numbered off the other session's
		{"Something else", false, "watcher_2"},
		{"watcher", true, "watcher_2"}, // the same name seen again changes nothing
		{"Deploy", true, "deploy"},
	}
	for _, st := range steps {
		d.adoptName(s, st.name, st.byUser)

		if got := s.info(); got.Name != st.want {
			t.Fatalf("after %q (user %v): %q, want %q", st.name, st.byUser, got.Name, st.want)
		}
	}
	// A rename in pando stands until the user names it in the agent again.
	s.spec.Name = "release"

	if d.adoptName(s, "Deploy", true) || s.spec.Name != "release" {
		t.Fatalf("the agent's unchanged name took over: %q", s.spec.Name)
	}
	// A session first seen with a name keeps it over what the agent says.
	fresh := &session{spec: proto.SessionSpec{Name: "release"}}
	if d.adoptName(fresh, "Old Name", true) || fresh.spec.Name != "release" {
		t.Fatalf("first look renamed it %q", fresh.spec.Name)
	}
	// A background job resumed under the session's name has it from pando
	// (claude's "peer"): the user's rename after it is a change.
	job := &session{spec: proto.SessionSpec{Name: "release"}}
	d.adoptName(job, "release", false)

	if !d.adoptName(job, "Hotfix", true) || job.spec.Name != "hotfix" {
		t.Fatalf("a rename in the agent after a resume: %q", job.spec.Name)
	}
}

// A name is one session's in its project, worktrees included; another project
// may have the same, and then it alone names neither.
func TestSessionNamePerProject(t *testing.T) {
	d := start(t)()
	defer d.Close()

	repo, tree, other := t.TempDir(), filepath.Join(t.TempDir(), "tree"), t.TempDir()
	bare, one, two := filepath.Join(t.TempDir(), "repo.git"), filepath.Join(t.TempDir(), "one"), filepath.Join(t.TempDir(), "two")
	mustGit(t, repo, "init", "-q")
	mustGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgSign=false", "commit", "-q", "--allow-empty", "-m", "x")
	mustGit(t, repo, "worktree", "add", "-q", tree)
	mustGit(t, repo, "clone", "-q", "--bare", ".", bare)
	mustGit(t, bare, "worktree", "add", "-q", "-b", "one", one)
	mustGit(t, bare, "worktree", "add", "-q", "-b", "two", two)

	named := func(dir, name string) map[string]any {
		return map[string]any{"workspace": dir, "name": name, "cmd": []string{"sh", "-c", "sleep 5"}}
	}

	var a, b, got proto.Session
	call(t, "session.new", named(repo, "watcher"), &a)
	call(t, "session.new", named(other, "watcher"), &b)

	if a.Name != "watcher" || b.Name != "watcher" {
		t.Fatalf("named %q and %q, want watcher in both projects", a.Name, b.Name)
	}

	if err := proto.Call("session.new", named(tree, "watcher"), nil); err == nil {
		t.Fatal("two sessions of one project named watcher")
	}

	call(t, "session.new", named(one, "builder"), nil)

	if err := proto.Call("session.new", named(two, "builder"), nil); err == nil {
		t.Fatal("two worktrees of a bare repository with a session named builder")
	}

	if err := proto.Call("session.get", map[string]string{"id": "watcher"}, &got); err == nil || !strings.Contains(err.Error(), a.ID) || !strings.Contains(err.Error(), b.ID) {
		t.Fatalf("a name two projects have: %q %v, want an error with both ids", got.ID, err)
	}

	// A whole name goes before one it only begins.
	call(t, "session.new", named(tree, "watch"), &a)
	call(t, "session.get", map[string]string{"id": "watch"}, &got)

	if got.ID != a.ID {
		t.Fatalf("watch: %q, want %q", got.ID, a.ID)
	}
}

// FuzzSnakeName checks a name comes out snake_case and stays as it is.
func FuzzSnakeName(f *testing.F) {
	for _, s := range []string{"Code Review", "  DEV-43739 CZ export ", "Duplicitné názvy session", "a__b", "ﬁ", "Ⅻ"} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, in string) {
		got := snakeName(in)
		if again := snakeName(got); again != got {
			t.Fatalf("snakeName(%q) = %q, then %q", in, got, again)
		}

		if strings.HasPrefix(got, "_") || strings.HasSuffix(got, "_") || strings.Contains(got, "__") {
			t.Fatalf("snakeName(%q) = %q", in, got)
		}
	})
}

func TestSessionReadLines(t *testing.T) {
	d := start(t)()
	defer d.Close()

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "cmd": []string{"sh", "-c", "seq 1 40; sleep 5"}}, &s)

	var text string

	waitFor(t, "seq to print", func() bool {
		call(t, "session.read", proto.ReadParams{ID: s.ID, Lines: 3}, &text)
		return strings.Contains(text, "40")
	})

	if n := len(strings.Split(text, "\n")); n != 3 {
		t.Fatalf("read --lines 3 gave %d lines: %q", n, text)
	}
}

func TestKillSessionKillsItsTerminals(t *testing.T) {
	d := start(t)()
	defer d.Close()

	ws := t.TempDir()
	stay := []string{"sleep", "30"}

	var parent, shell, other proto.Session
	call(t, "session.new", map[string]any{"workspace": ws, "name": "agent", "cmd": stay}, &parent)
	call(t, "session.new", map[string]any{"workspace": ws, "agent": "terminal", "parent": "agent", "cmd": stay}, &shell)
	call(t, "session.new", map[string]any{"workspace": ws, "agent": "terminal", "cmd": stay}, &other)

	if shell.Parent != parent.ID {
		t.Fatalf("parent by name resolves to its id: %q, want %q", shell.Parent, parent.ID)
	}

	if err := proto.Call("session.new", map[string]any{"workspace": ws, "agent": "terminal", "parent": "nobody", "cmd": stay}, nil); err == nil {
		t.Fatal("an unknown parent is refused")
	}

	// Exact, an id no session has any more ends none that is named so.
	if err := proto.Call("session.kill", map[string]any{"id": "agent", "exact": true}, nil); err == nil || !strings.HasPrefix(err.Error(), proto.ErrUnknownSession) {
		t.Fatalf("a name passed for an id: %v", err)
	}

	call(t, "session.kill", map[string]any{"id": parent.ID, "exact": true}, nil)
	waitFor(t, "the session's shell to go with it", func() bool {
		var ss []proto.Session
		call(t, "session.list", nil, &ss)

		return len(ss) == 1 && ss[0].ID == other.ID
	})
}

// TestMoveSession reorders a worktree's sessions: a session takes another's
// place from either side, its tabs go with it, a tab moves among its
// session's, and one of another worktree or a tab past its session is refused.
func TestMoveSession(t *testing.T) {
	d := start(t)()
	defer d.Close()

	ws, elsewhere := t.TempDir(), t.TempDir()
	stay := []string{"sleep", "30"}

	for _, name := range []string{"a", "b", "c"} {
		call(t, "session.new", map[string]any{"workspace": ws, "name": name, "cmd": stay}, nil)
	}

	call(t, "session.new", map[string]any{"workspace": ws, "agent": "tab", "parent": "a", "name": "a_tab", "cmd": stay}, nil)
	call(t, "session.new", map[string]any{"workspace": ws, "agent": "tab", "parent": "a", "name": "a_tab2", "cmd": stay}, nil)
	call(t, "session.new", map[string]any{"workspace": elsewhere, "name": "far", "cmd": stay}, nil)

	order := func() string {
		var ss []proto.Session
		call(t, "session.list", nil, &ss)

		names := make([]string, len(ss))
		for i, s := range ss {
			names[i] = s.Name
		}

		return strings.Join(names, " ")
	}

	call(t, "session.move", proto.SessionMoveParams{ID: "a", To: "b"}, nil)

	if got := order(); got != "b a a_tab a_tab2 c far" {
		t.Fatalf("moved down past b = %q", got)
	}

	call(t, "session.move", proto.SessionMoveParams{ID: "c", To: "b"}, nil)

	if got := order(); got != "c b a a_tab a_tab2 far" {
		t.Fatalf("moved up to the top = %q", got)
	}

	call(t, "session.move", proto.SessionMoveParams{ID: "b", To: "a"}, nil)

	if got := order(); got != "c a a_tab a_tab2 b far" {
		t.Fatalf("moved past a and its tabs = %q", got)
	}

	call(t, "session.move", proto.SessionMoveParams{ID: "a_tab2", To: "a_tab"}, nil)

	if got := order(); got != "c a a_tab2 a_tab b far" {
		t.Fatalf("a tab moved before its sibling = %q", got)
	}

	// A worktree's shells share one panel, whatever session each is killed with.
	call(t, "session.new", map[string]any{"workspace": ws, "agent": "terminal", "parent": "a", "name": "a_sh", "cmd": stay}, nil)
	call(t, "session.new", map[string]any{"workspace": ws, "agent": "terminal", "parent": "b", "name": "b_sh", "cmd": stay}, nil)
	call(t, "session.move", proto.SessionMoveParams{ID: "b_sh", To: "a_sh"}, nil)

	if got := order(); got != "c a a_tab2 a_tab b far b_sh a_sh" {
		t.Fatalf("shells of two sessions swapped = %q", got)
	}

	call(t, "session.kill", map[string]string{"id": "a_sh"}, nil)
	call(t, "session.kill", map[string]string{"id": "b_sh"}, nil)

	if err := proto.Call("session.move", proto.SessionMoveParams{ID: "far", To: "a"}, nil); err == nil {
		t.Fatal("a session of another worktree is refused")
	}

	if err := proto.Call("session.move", proto.SessionMoveParams{ID: "a_tab", To: "c"}, nil); err == nil {
		t.Fatal("a tab past its session is refused: it moves with it")
	}

	if err := proto.Call("session.move", proto.SessionMoveParams{ID: "a_tab", To: "a"}, nil); err == nil {
		t.Fatal("a tab before its own session is refused: the session stays in front")
	}
}

// TestMoveWorkspace reorders a project's worktrees: the order survives a
// restart, the checkout stays Main wherever it goes, and a worktree made
// after the move joins at the end.
// TestRemoveLockedWorkspace is a worktree Claude Code locked: the lock of a
// claude that is gone is lifted, one still running refuses with its name.
func TestRemoveLockedWorkspace(t *testing.T) {
	needProc(t)

	boot := start(t)
	boot()

	repo := t.TempDir()
	for _, a := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "i"}} {
		mustGit(t, repo, a...)
	}

	var root string
	call(t, "project.add", map[string]string{"path": repo}, &root)

	lock := func(start string) proto.Workspace {
		var ws proto.Workspace
		call(t, "workspace.new", map[string]string{"project": root}, &ws)
		mustGit(t, root, "worktree", "lock", "--reason", fmt.Sprintf("claude session s (pid %d start %s)", os.Getpid(), start), ws.Path)

		return ws
	}

	live := lock(startTime(os.Getpid()))

	err := proto.Call("workspace.remove", map[string]string{"path": live.Path}, nil)
	if err == nil || !strings.Contains(err.Error(), "claude session s is still running in it") {
		t.Fatalf("removing a worktree a live claude locked: %v", err)
	}

	gone := lock("1") // the pid, reused by a process started at another time
	call(t, "workspace.remove", map[string]string{"path": gone.Path}, nil)

	if _, err := os.Stat(gone.Path); !os.IsNotExist(err) {
		t.Fatalf("stale-locked worktree still there: %v", err)
	}

	var other proto.Workspace
	call(t, "workspace.new", map[string]string{"project": root}, &other)
	mustGit(t, root, "worktree", "lock", "--reason", "on a usb stick", other.Path)

	if proto.Call("workspace.remove", map[string]string{"path": other.Path}, nil) == nil {
		t.Fatal("a lock that is not claude's was lifted")
	}
}

// TestRemoveRefusedBeforeSessions: what keeps a worktree however its sessions
// end is said before they are asked for, as a client kills them next. Claude's
// own lock is not among it: the claude may be one of them.
func TestRemoveRefusedBeforeSessions(t *testing.T) {
	d := start(t)()
	defer d.Close()

	repo := t.TempDir()
	id := []string{"-c", "user.email=t@t", "-c", "user.name=t", "-c", "protocol.file.allow=always"}

	mustGit(t, repo, "init", "-q", "-b", "main")
	mustGit(t, repo, append(id, "commit", "-q", "--allow-empty", "-m", "i")...)

	var root string
	call(t, "project.add", map[string]string{"path": repo}, &root)

	for _, c := range []struct {
		branch, want string
		spoil        func(path string)
	}{
		{"clean", proto.ErrHasSessions, func(string) {}},
		{"gone", proto.ErrHasSessions, func(path string) {
			if err := os.RemoveAll(path); err != nil {
				t.Fatal(err)
			}
		}},
		{"claude", proto.ErrHasSessions, func(path string) {
			mustGit(t, root, "worktree", "lock", "--reason", "claude session s (pid 1 start 1)", path)
		}},
		{"untracked", "it has uncommitted files", func(path string) { mustWrite(t, filepath.Join(path, "new"), "x") }},
		{"locked", "it is locked (on a usb stick)", func(path string) {
			mustGit(t, root, "worktree", "lock", "--reason", "on a usb stick", path)
		}},
		{"submodule", "it has submodules", func(path string) {
			mustGit(t, path, append(id, "submodule", "add", "-q", root, "sub")...)
			mustGit(t, path, append(id, "commit", "-q", "-m", "sub")...)
		}},
		{"unreadable", "fatal: ", func(path string) {
			mustWrite(t, filepath.Join(root, ".git", "worktrees", filepath.Base(path), "index"), "x")
		}},
	} {
		var ws proto.Workspace
		call(t, "workspace.new", map[string]string{"project": root, "branch": c.branch}, &ws)
		call(t, "session.new", map[string]any{"workspace": ws.Path, "cmd": []string{"sleep", "60"}}, nil)
		c.spoil(ws.Path)

		err := proto.Call("workspace.remove", map[string]string{"path": ws.Path}, nil)
		if err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.branch, err, c.want)
		}
	}
}

func TestMoveWorkspace(t *testing.T) {
	boot := start(t)
	d := boot()

	repo := t.TempDir()
	for _, a := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "i"}} {
		mustGit(t, repo, a...)
	}

	var root string
	call(t, "project.add", map[string]string{"path": repo}, &root)

	for _, b := range []string{"a", "b"} {
		call(t, "workspace.new", map[string]string{"project": root, "branch": b}, nil)
	}

	order := func() string {
		var list []proto.Workspace
		call(t, "workspace.list", nil, &list)

		var out []string

		for _, w := range list {
			if w.Main && w.Path != root {
				t.Fatalf("Main moved off the checkout: %+v", list)
			}

			out = append(out, w.Branch)
		}

		return strings.Join(out, " ")
	}

	var list []proto.Workspace
	call(t, "workspace.list", nil, &list)

	if got := order(); got != "main a b" {
		t.Fatalf("git's order before any move = %q", got)
	}

	call(t, "workspace.move", proto.MoveParams{Path: list[2].Path, To: 0}, nil)

	if got := order(); got != "b main a" {
		t.Fatalf("moved to the top = %q", got)
	}

	call(t, "workspace.move", proto.MoveParams{Path: root, To: 99}, nil)

	if got := order(); got != "b a main" {
		t.Fatalf("an index past the end clamps to the last place = %q", got)
	}

	d.Close()

	d = boot()
	defer d.Close()

	if got := order(); got != "b a main" {
		t.Fatalf("after a restart = %q", got)
	}

	call(t, "workspace.new", map[string]string{"project": root, "branch": "c"}, nil)

	if got := order(); got != "b a main c" {
		t.Fatalf("a new worktree joins at the end = %q", got)
	}

	if err := proto.Call("workspace.move", proto.MoveParams{Path: "/nowhere", To: 0}, nil); err == nil {
		t.Fatal("moving a path that is not a worktree must fail")
	}
}

func TestFocusResolvesSessionNames(t *testing.T) {
	d := start(t)()
	defer d.Close()

	call(t, "session.new", map[string]any{"workspace": t.TempDir(), "name": "agent", "cmd": []string{"sleep", "30"}}, nil)
	call(t, "focus", proto.FocusParams{Session: "agent"}, nil)

	if err := proto.Call("focus", proto.FocusParams{Session: "nobody"}, nil); err == nil {
		t.Fatal("focus on an unknown session is refused, not broadcast for no TUI to match")
	}
}

// TestResumeKeepsConfigDir is a claude started with its own
// CLAUDE_CONFIG_DIR, a config the session's shell does not set: its
// conversation lives there, so the restart looks there and types the
// variable again before the command, quoted for any shell.
func TestResumeKeepsConfigDir(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir()) // the daemon's and the shell's

	conversations["myagent"] = claudeSource{}

	t.Cleanup(func() { delete(conversations, "myagent") })

	custom := filepath.Join(t.TempDir(), "work config") // a space to quote

	boot := start(t)
	d := boot()
	ws := t.TempDir()
	agent := filepath.Join(ws, "myagent")
	mustScript(t, agent, "#!/bin/sh\necho AGENT IN \"$CLAUDE_CONFIG_DIR\"\nsleep 300\n")

	d.mu.Lock()
	d.state.ResumeID = map[string][]string{"myagent": {"sh", "-c", "'echo RESUMED IN $CLAUDE_CONFIG_DIR'"}}
	d.state.ResumeEnv = map[string][]string{"myagent": {"CLAUDE_CONFIG_DIR"}}
	d.state.Agents["myagent"] = []string{"echo", "FRESH"}
	cfgErr := d.saveConfig()
	d.mu.Unlock()

	if cfgErr != nil {
		t.Fatal(cfgErr)
	}

	screen := func(id string) string { return screenOf(t, id, 100) }

	var s proto.Session
	// As wide as screen asks for: on a resize the shell draws the typed line anew,
	// and what the agent says goes on behind it and wraps.
	call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{"sh"}, "cols": 100, "rows": 8}, &s)
	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "CLAUDE_CONFIG_DIR='" + custom + "' ./myagent\r"}, nil)
	waitFor(t, "the agent to start", func() bool { return strings.Contains(screen(s.ID), "AGENT IN "+custom) })

	sess := d.sessions[s.ID]

	pid := agentPid(t, sess)

	// Claude keeps its sessions and transcripts in the config it ran with.
	b, err := json.Marshal(claudeProcess{PID: pid, SessionID: "conv-w", ProcStart: startTime(pid)})
	if err != nil {
		t.Fatal(err)
	}

	mustWrite(t, filepath.Join(custom, "sessions", strconv.Itoa(pid)+".json"), string(b))
	mustWrite(t, filepath.Join(custom, "projects", "-ws", "conv-w.jsonl"), "{}\n")

	got := remembered(d, sess)
	if want := []string{"CLAUDE_CONFIG_DIR=" + custom}; got.Conversation == nil || !slices.Equal(got.Conversation.Env, want) {
		t.Fatalf("remembered %+v, want env %v", got.Conversation, want)
	}

	if !strings.HasPrefix(strings.Join(got.Resume, " "), "CLAUDE_CONFIG_DIR='"+custom+"' sh -c") {
		t.Fatalf("resume = %q", got.Resume)
	}

	// A new session of it offers the config, across a restart too.
	seen := func() [][]string {
		d.mu.Lock()
		defer d.mu.Unlock()

		return d.state.Seen["myagent"]
	}

	if want := [][]string{{"CLAUDE_CONFIG_DIR=" + custom}}; !reflect.DeepEqual(seen(), want) {
		t.Fatalf("seen %v, want %v", seen(), want)
	}

	d.Close()

	d = boot()
	defer d.Close()

	// The transcript is found in that config, not the default one, and the
	// command runs in it again.
	waitFor(t, "the conversation to resume in its own config", func() bool {
		return strings.Contains(screen(s.ID), "RESUMED IN "+custom)
	})

	if strings.Contains(screen(s.ID), "FRESH") {
		t.Fatal("the transcript was looked for in the default config")
	}

	if len(seen()) != 1 {
		t.Fatalf("seen after the restart: %v", seen())
	}
}

// TestNewSessionEnv is a session whose agent is its own process, started
// with a config of its own in session.new's env: the agent runs in it, and
// the restart looks for its conversation there and continues it there.
func TestNewSessionEnv(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir()) // the daemon's

	conversations["myagent"] = claudeSource{}

	t.Cleanup(func() { delete(conversations, "myagent") })

	custom := filepath.Join(t.TempDir(), "work config")

	boot := start(t)
	d := boot()
	ws := t.TempDir()
	agent := filepath.Join(ws, "myagent")
	mustScript(t, agent, "#!/bin/sh\necho AGENT IN \"$CLAUDE_CONFIG_DIR\"\nsleep 300\n")

	d.mu.Lock()
	d.state.ResumeID = map[string][]string{"myagent": {"sh", "-c", "'echo RESUMED IN $CLAUDE_CONFIG_DIR; sleep 300'"}}
	d.state.ResumeEnv = map[string][]string{"myagent": {"CLAUDE_CONFIG_DIR"}}
	cfgErr := d.saveConfig()
	d.mu.Unlock()

	if cfgErr != nil {
		t.Fatal(cfgErr)
	}

	if err := proto.Call("session.new", map[string]any{"workspace": ws, "cmd": []string{agent}, "env": []string{"=x"}}, nil); err == nil {
		t.Fatal("an env entry without a key is taken")
	}

	screen := func(id string) string { return screenOf(t, id, 100) }

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{agent}, "env": []string{"CLAUDE_CONFIG_DIR=" + custom}}, &s)
	waitFor(t, "the agent to start in its config", func() bool { return strings.Contains(screen(s.ID), "AGENT IN "+custom) })

	sess := d.sessions[s.ID]
	pid := sess.cmd.Process.Pid

	b, err := json.Marshal(claudeProcess{PID: pid, SessionID: "conv-e", ProcStart: startTime(pid)})
	if err != nil {
		t.Fatal(err)
	}

	mustWrite(t, filepath.Join(custom, "sessions", strconv.Itoa(pid)+".json"), string(b))
	mustWrite(t, filepath.Join(custom, "projects", "-ws", "conv-e.jsonl"), "{}\n")

	waitFor(t, "the conversation to be remembered", func() bool { return remembered(d, sess).Conversation != nil })

	if got := remembered(d, sess); !got.ResumeExec || !slices.Equal(got.Conversation.Env, []string{"CLAUDE_CONFIG_DIR=" + custom}) {
		t.Fatalf("remembered %+v, conversation %+v", got, got.Conversation)
	}

	d.Close()

	d = boot()
	defer d.Close()

	waitFor(t, "the conversation to resume in its own config", func() bool {
		return strings.Contains(screen(s.ID), "RESUMED IN "+custom)
	})
}

func TestShellWord(t *testing.T) {
	for in, want := range map[string]string{
		"/home/u/.claude-work": "/home/u/.claude-work",
		"/tmp/work config":     "'/tmp/work config'",
		"it's":                 `'it'\''s'`,
		"":                     "''",
		"~/x":                  "'~/x'", // not expanded by one shell and left by another
		"a$b":                  "'a$b'",
	} {
		if got := shellWord(in); got != want {
			t.Errorf("shellWord(%q) = %s, want %s", in, got, want)
		}
	}
}

// TestResumeBackgroundJob is a session attached to a Claude background job
// (`claude attach JOB`), whose conversation runs in Claude's own daemon and
// outlives pando: a restart attaches to the job again, and never takes it
// for a leftover to stop, though it inherited the session's PANDO_SESSION.
// A job that ended by then is resumed by its conversation instead.
func TestResumeBackgroundJob(t *testing.T) {
	needProc(t)

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	conversations["myagent"] = claudeSource{}

	t.Cleanup(func() { delete(conversations, "myagent") })

	boot := start(t)
	d := boot()
	ws := t.TempDir()
	agent := filepath.Join(ws, "myagent") // the attach client: no sessions/<pid>.json of its own, and the shell's title, its command line
	mustScript(t, agent, "#!/bin/sh\nprintf '\\033]0;myagent attach %s ~/ws\\007' \"$2\"\necho ATTACHED TO \"$2\"\nsleep 300\n")

	d.mu.Lock()
	d.state.ResumeID = map[string][]string{"myagent": {"echo", "RESUMED", "{id}"}}
	d.state.ResumeJob = map[string][]string{"myagent": {"echo", "REATTACHED", "{id}"}}
	cfgErr := d.saveConfig() // the restart reads them back
	d.mu.Unlock()

	if cfgErr != nil {
		t.Fatal(cfgErr)
	}

	screen := func(id string) string { return screenOf(t, id, 60) }

	// Two background jobs, each its daemon's process with a sessions entry
	// of kind bg, and each inheriting the pando session it was started from.
	jobs := map[string]*exec.Cmd{}
	gone := map[string]chan struct{}{}
	ids := map[string]string{}

	for _, job := range []string{"aaaa1111", "bbbb2222"} {
		var s proto.Session
		call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{"sh"}}, &s)
		ids[job] = s.ID

		bg := exec.Command("sleep", "60")

		bg.Env = append(os.Environ(), "PANDO_SESSION="+s.ID)

		if err := bg.Start(); err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = bg.Process.Kill() })

		jobs[job], gone[job] = bg, make(chan struct{})
		go func() { _ = bg.Wait(); close(gone[job]) }()

		// The first job has a name; the second goes by its id, as a job
		// claude --bg --resume started does, and its transcript has the title.
		name, transcript := "Job "+job, "{}\n"
		if job == "bbbb2222" {
			name, transcript = job, `{"type":"ai-title","aiTitle":"Generated title","sessionId":"x"}`+"\n{}\n"
		}

		fakeClaudeProc(t, claudeProcess{PID: bg.Process.Pid, SessionID: "conv-" + job, Kind: "bg", JobID: job, Name: name, NameSource: "user"})
		mustWrite(t, filepath.Join(claudeDir(), "projects", "-ws", "conv-"+job+".jsonl"), transcript)

		call(t, "session.input", proto.InputParams{ID: s.ID, Text: "./myagent attach " + job[:4] + "\r"}, nil)
		waitFor(t, "the client to attach", func() bool { return strings.Contains(screen(s.ID), "ATTACHED TO") })

		sess := d.sessions[s.ID]

		var got proto.SessionSpec

		waitFor(t, "the job to be recognised", func() bool { got = remembered(d, sess); return got.Conversation != nil })

		want := proto.Conversation{Agent: "myagent", ID: "conv-" + job, Job: job}
		if !reflect.DeepEqual(*got.Conversation, want) || !reflect.DeepEqual(got.Resume, []string{"echo", "REATTACHED", job}) {
			t.Fatalf("remembered %v %+v, want %+v", got.Resume, *got.Conversation, want)
		}
		// The attach sets no title of its own: the job's name stands in for
		// the command line the shell put there.
		wantTitle := map[string]string{"aaaa1111": "Job aaaa1111", "bbbb2222": "Generated title"}[job]
		if title := sess.info().Title; title != wantTitle {
			t.Fatalf("title %q, want %q", title, wantTitle)
		}
		// Only the name the user gave is the session's, not the title that
		// stands in for the job's id.
		wantName := map[string]string{"aaaa1111": "job_aaaa1111"}[job]
		if name := sess.info().Name; name != wantName {
			t.Fatalf("name %q, want %q", name, wantName)
		}
		// Its tools run in the job's process, not the attach client: the
		// shells under that one keep the session working.
		if w := sess.worker(0); w != bg.Process.Pid {
			t.Fatalf("worker %d, want the job's process %d", w, bg.Process.Pid)
		}
	}

	cutOffAt(d.sessions[ids["aaaa1111"]], "blocked") // by a restart before this one, and nobody went on with it

	d.Close()
	busyAt(t, d, "running", ids["aaaa1111"], ids["bbbb2222"])

	// The second job ends while pando is down; the first runs on.
	_ = jobs["bbbb2222"].Process.Kill()

	<-gone["bbbb2222"]

	d = boot()
	defer d.Close()

	if a, b := interrupted(t, ids["aaaa1111"]), interrupted(t, ids["bbbb2222"]); a != "blocked" || b != "running" {
		t.Errorf("the running job says %q was cut off, the ended one %q; want blocked, as before, and running", a, b)
	}

	d.mu.Lock()
	err := d.save()
	d.mu.Unlock()

	if at := savedBusy(t, d)[ids["aaaa1111"]]; err != nil || at != "running" {
		t.Errorf("right after the restart the running job is saved at %q (%v): a reboot now would lose it", at, err)
	}

	waitFor(t, "the running job to be attached again", func() bool { return strings.Contains(screen(ids["aaaa1111"]), "REATTACHED aaaa1111") })
	waitFor(t, "the ended job's conversation to be resumed", func() bool { return strings.Contains(screen(ids["bbbb2222"]), "RESUMED conv-bbbb2222") })

	select {
	case <-gone["aaaa1111"]:
		t.Fatal("the background job was stopped as a leftover")
	case <-time.After(time.Second): // past the leftover's SIGHUP and its wait
	}
}

// REP repeats the character before it, a rule's or a wide one too, not the
// last ASCII character printed before that.
func TestRepeatWide(t *testing.T) {
	for in, want := range map[string]string{
		"a)\x1b[2m─\x1b[4b|":   "a)─────|",
		"v2.1.8 █\x1b[3b":      "v2.1.8 ████",
		"x世\x1b[2b|":           "x世世世|",
		"─x\x1b[3b":            "─xxxx",
		"─\x1b[2b\r\nb\x1b[2b": "───\nbbb",
	} {
		s := &session{emu: cvt.NewEmulator(20, 3)}
		s.keepBack()
		_, _ = s.emu.WriteString(in)

		if got := strings.TrimSpace(s.emu.String()); got != want {
			t.Errorf("%q draws %q, want %q", in, got, want)
		}
	}
}

// TestAltScreenHasNoScrollback: an app on the alternate screen (vim, less,
// a fullscreen claude) has no scrollback to page through; what the emulator
// keeps is the shell's from before it, which the screen does not show, so a
// scrollbar over it would move while the text stayed put.
func TestAltScreenHasNoScrollback(t *testing.T) {
	boot := start(t)

	d := boot()
	defer d.Close()

	ws := t.TempDir()
	script := filepath.Join(ws, "app")
	mustScript(t, script, "#!/bin/sh\nseq 1 100\nread go\nprintf '\\033[?1049h'\necho ON THE ALT SCREEN\nsleep 300\n")

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{script}}, &s)

	screen := func(scroll int) proto.Screen {
		t.Helper()

		var scr proto.Screen
		call(t, "session.screen", proto.ScreenParams{ID: s.ID, Cols: 40, Rows: 8, Scroll: scroll}, &scr)

		return scr
	}

	waitFor(t, "the lines to scroll off", func() bool { return screen(0).Scrollback > 50 })

	if scr := screen(10); scr.AltScreen || strings.Contains(strings.Join(scr.Lines, "\n"), "100") {
		t.Fatalf("the main screen pages back: %+v", scr)
	}

	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "\r"}, nil)
	waitFor(t, "the alternate screen", func() bool { // its text comes in a write of its own
		return strings.Contains(strings.Join(screen(0).Lines, "\n"), "ON THE ALT SCREEN")
	})

	if scr := screen(10); scr.Scrollback != 0 || !strings.Contains(strings.Join(scr.Lines, "\n"), "ON THE ALT SCREEN") {
		t.Fatalf("the alternate screen: scrollback %d, lines %q", scr.Scrollback, scr.Lines)
	}
}

// TestCursorStyle: the cursor style an app asks for (DECSCUSR) reaches the
// screen as sent, so the TUI can pass it on, and 0 stays 0: the terminal's own.
func TestCursorStyle(t *testing.T) {
	boot := start(t)

	d := boot()
	defer d.Close()

	ws := t.TempDir()
	script := filepath.Join(ws, "app")
	mustScript(t, script, "#!/bin/sh\nprintf '\\033[6 q'\nread go\nprintf '\\033[0 q'\nsleep 300\n")

	var s proto.Session
	call(t, "session.new", map[string]any{"workspace": ws, "cmd": []string{script}}, &s)

	style := func() int {
		t.Helper()

		var scr proto.Screen
		call(t, "session.screen", proto.ScreenParams{ID: s.ID, Cols: 40, Rows: 8}, &scr)

		return scr.CursorStyle
	}

	waitFor(t, "a steady bar", func() bool { return style() == 6 })
	call(t, "session.input", proto.InputParams{ID: s.ID, Text: "\r"}, nil)
	waitFor(t, "the terminal's own cursor", func() bool { return style() == 0 })
}

// TestXtermKey checks every special key with every modifier set a terminal
// can send: what xtermKey writes decodes back to the same key, the way the
// app in the session reads it, and what it leaves is what cvt encodes itself.
func TestXtermKey(t *testing.T) {
	var d uv.EventDecoder

	keys := slices.Concat(slices.Collect(maps.Keys(xtermFinal)), slices.Collect(maps.Keys(xtermTilde)))
	mods := []uv.KeyMod{uv.ModShift, uv.ModCtrl, uv.ModMeta, uv.ModShift | uv.ModCtrl, uv.ModAlt | uv.ModCtrl, uv.ModAlt | uv.ModShift | uv.ModCtrl | uv.ModMeta}

	for _, code := range keys {
		for _, mod := range mods {
			seq, ok := xtermKey(code, mod)
			if !ok {
				t.Fatalf("key %d mod %d: not encoded", code, mod)
			}

			n, ev := d.Decode([]byte(seq))
			if multi, ok := ev.(uv.MultiEvent); ok { // F3 with modifiers is also a cursor report, as in xterm
				ev = multi[0]
			}

			if k, isKey := ev.(uv.KeyPressEvent); n != len(seq) || !isKey || k.Code != code || k.Mod != mod {
				t.Fatalf("key %d mod %d: %q decodes to %#v (%d of %d bytes)", code, mod, seq, ev, n, len(seq))
			}
		}

		for _, mod := range []uv.KeyMod{0, uv.ModAlt} {
			if _, ok := xtermKey(code, mod); ok {
				t.Fatalf("key %d mod %d is cvt's to encode", code, mod)
			}
		}
	}

	if _, ok := xtermKey('a', uv.ModCtrl); ok {
		t.Fatal("ctrl+a is a control byte, cvt's to send")
	}

	if _, ok := xtermKey(uv.KeyTab, uv.ModShift); ok {
		t.Fatal("shift+tab is cvt's CSI Z")
	}
}

// TestRefusedSettings: a settings patch refused for its last key changes none
// of the settings before it, the profiles and hosts included.
func TestRefusedSettings(t *testing.T) {
	d := start(t)()
	defer d.Close()

	set := func(settings string) error {
		return proto.Call("state.set", map[string]any{"settings": json.RawMessage(settings)}, nil)
	}

	if err := set(`{"profiles":{"claude":{"work":["A=1"]}},"hosts":["box"]}`); err != nil {
		t.Fatal(err)
	}

	if err := set(`{"profiles":{"claude":{"other":["A=2"]}},"hosts":["else"],"host_card":["disk"],"width":3}`); err == nil {
		t.Fatal("an unknown setting was taken")
	}

	var st proto.State
	call(t, "state.get", nil, &st)

	if got := st.Settings.Profiles["claude"]; len(got) != 1 || !slices.Equal(got["work"], []string{"A=1"}) {
		t.Errorf("profiles after a refused patch: %v", got)
	}

	if got := st.Settings.HostCard; !slices.Equal(got, proto.HostFigures()) {
		t.Errorf("a host's card after a refused patch: %v", got)
	}

	if got := st.Settings.Hosts; !slices.Equal(got, []string{"box"}) {
		t.Errorf("hosts after a refused patch: %v", got)
	}
}

// testSession is a session with no process: an emulator cols x rows and
// the scrollback it keeps, as spawn sets it up.
func testSession(cols, rows int) *session {
	s := &session{emu: cvt.NewEmulator(cols, rows), mouse: map[int]bool{}, exited: true}
	s.keepBack()

	return s
}

// TestParserBuffer keeps the parser's string buffer at parserData: cvt's own
// 4 MiB would come back without a word if its layout moved the field.
func TestParserBuffer(t *testing.T) {
	s := testSession(80, 24)

	data := reflect.ValueOf(s.emu).Elem().FieldByName("parser").Elem().FieldByName("data")
	if !data.IsValid() {
		t.Fatal("cvt's parser has no data buffer where smallParser looks")
	}

	if data.Cap() != parserData {
		t.Fatalf("parser buffer of %d bytes, want %d", data.Cap(), parserData)
	}
}

// TestScrolledPageStays keeps a page scrolled back on its text while output
// goes on below it, a full scrollback dropping lines off its top included.
func TestScrolledPageStays(t *testing.T) {
	s := testSession(20, 4)

	n := 0
	write := func(lines int) { // in writes of 1000 lines: cvt holds at most scrollMax between drains
		for lines > 0 {
			var b strings.Builder
			for range min(lines, 1000) {
				fmt.Fprintf(&b, "line %d\r\n", n)
				n++
			}

			s.drain(func() { _, _ = s.emu.WriteString(b.String()) })

			lines -= 1000
		}
	}

	for _, fill := range []int{30, scrollMax} { // part way, then past what it keeps
		write(fill)

		was := s.screen(proto.ScreenParams{Scroll: 10})

		write(7)

		now := s.screen(proto.ScreenParams{Scroll: 10, Pushed: was.Pushed})
		if !slices.Equal(now.Lines, was.Lines) || now.Pushed != was.Pushed+7 {
			t.Fatalf("after %d lines the page moved: %q, then %q (pushed %d, %d)", fill, was.Lines, now.Lines, was.Pushed, now.Pushed)
		}
	}

	if len(s.back) != scrollMax {
		t.Fatalf("scrollback holds %d lines, want %d", len(s.back), scrollMax)
	}
}

// TestScrollbackMemory bounds what a session's full scrollback costs: rows
// of cvt's cells took 110 MiB, the rows rendered take a few. An app scrolling
// on the alternate screen keeps none, as cvt would 100 MiB of them.
func TestScrollbackMemory(t *testing.T) {
	heap := func() uint64 {
		runtime.GC()

		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)

		return ms.HeapAlloc
	}

	for _, alt := range []bool{false, true} {
		before := heap()

		s := testSession(200, 50)

		if alt {
			s.drain(func() { _, _ = s.emu.WriteString("\x1b[?1049h") })
		}

		for i := 0; i < scrollMax+100; i += 100 {
			var b strings.Builder
			for j := i; j < i+100; j++ {
				fmt.Fprintf(&b, "\x1b[38;5;%dm● %d\x1b[0m Thinking about the problem, reading internal/ui/app.go:%d\r\n", j%200+16, j, j)
			}

			s.drain(func() { _, _ = s.emu.WriteString(b.String()) })
		}

		if after := heap(); after > before+8<<20 { // it may be under before: earlier tests leave garbage too
			t.Errorf("alt %v: a full scrollback grew the heap %.1f MiB, want under 8", alt, float64(after-before)/(1<<20))
		}

		runtime.KeepAlive(s)
	}
}
