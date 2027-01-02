package ui

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/proto"
)

// TestHostSessions: a host's projects list among this machine's, marked
// with the host, one of the same place under that one. Its menu moves or
// copies it back here, as a session here goes to a host reached.
func TestHostSessions(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.sessions[0].Agent = "codex" // a harness: the tree lists no plain terminal
	m.st.Width = 60
	m.st.Settings.Hosts = []string{"box", "beast"}
	m.hosts = []proto.Host{{Name: "box", State: "connected"}, {Name: "beast", State: "unreachable"}}
	root := m.wss[0].Path
	m.wss = append(m.wss,
		proto.Workspace{Path: "box:" + root, Project: "box:" + root, Branch: "main", Main: true},
		proto.Workspace{Path: "box:/home/b/wt/feat", Project: "box:" + root, Branch: "feat"},
		proto.Workspace{Path: "box:/srv/tool", Project: "box:/srv/tool", Branch: "main", Main: true})
	m.sessions = append(m.sessions,
		proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r1", Name: "remote-one", Workspace: "box:/home/b/wt/feat", Agent: "codex"}, Status: "idle"},
		proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r2", Name: "remote-two", Workspace: "box:/srv/tool", Agent: "codex"}, Status: "idle"})
	m.wss = append(m.wss, proto.Workspace{Path: "/srv/idle", Project: "/srv/idle", Branch: "main", Main: true}) // under the caption
	m.st.Projects = append(m.st.Projects, "/srv/idle")
	m.sessions[0].Name = "local-one"
	m.showView(viewAgents)

	out := checkWidths(t, m)
	if os.Getenv("SHOW") != "" {
		t.Log("\n" + out)
	}

	lineOf := func(s string) int {
		t.Helper()

		for i, l := range strings.Split(out, "\n") {
			if strings.Contains(l, s) {
				return i
			}
		}

		t.Fatalf("no line says %q:\n%s", s, out)

		return -1
	}

	if here, there := lineOf("● "+filepath.Base(root)), lineOf("● "+filepath.Base(root)+" │ box "); here > lineOf("local-one") || lineOf("local-one") > there || there > lineOf("remote-one") {
		t.Fatalf("a project on two machines does not list this one's sessions, then the host's:\n%s", out)
	}

	if l := strings.Split(out, "\n")[lineOf("tool")]; !strings.Contains(l, " tool │ box ") {
		t.Fatalf("a host's project is not marked by its machine's name:\n%s", out)
	}

	if m.ag.projectMovable(m, "box:/srv/tool") || slices.ContainsFunc(m.ag.topProjects(m), func(p string) bool { return strings.HasPrefix(p, "box:") }) {
		t.Fatalf("a host's project moves among this machine's: %q", m.ag.topProjects(m))
	}

	m.wss = append(m.wss, proto.Workspace{Path: "box:/srv/idle", Project: "box:/srv/idle", Branch: "main", Main: true}) // no session: not on top
	m.ag.reveal(m, m.ag.selected(m), "box:/srv/idle")

	if r := m.ag.selected(m); r == nil || r.ws.Path != "box:/srv/idle" {
		t.Fatalf("a switch to a host's project with no session selects %+v", r)
	}

	menuOf := func(id string) []string {
		t.Helper()

		m.ag.l.sel = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == agSession && r.s.ID == id })

		return itemLabels(m.ag.items(m))
	}

	if labels := menuOf("s1"); !slices.Contains(labels, "Move to box") || !slices.Contains(labels, "Copy to box") || slices.Contains(labels, "Move to beast") {
		t.Fatalf("a session here: %q", labels)
	}

	if labels := menuOf("box:r1"); !slices.Contains(labels, "Move to This Machine") || !slices.Contains(labels, "Copy to This Machine") || slices.Contains(labels, "Move to box") {
		t.Fatalf("a session of box's: %q", labels)
	}

	// Its menu has one row to move and one to copy, the machines beside them,
	// and so has its tab's.
	menuOf("s1")

	m.hosts[1].State = "connected"

	for _, open := range []func() tea.Cmd{
		func() tea.Cmd { return m.ag.menu(m, 2, 2) },
		func() tea.Cmd { return m.sessionMenu("s1") },
	} {
		_ = open()

		if l := itemLabels(m.modal.items); !slices.Contains(l, "Copy to Machine") || slices.Contains(l, "Move to box") {
			t.Fatalf("the menu of a session here: %q", l)
		}

		x, y := at(t, m, "Move to Machine")
		pointAt(m, x, y)

		if m.modal.under == nil || !slices.Equal(itemLabels(m.modal.items), []string{"box", "beast"}) {
			t.Fatalf("beside Move to Machine: %q", labels(m))
		}
	}

	m.modal = nil
	m.hosts[1].State = "unreachable"
	m.hosts[0].State = "unreachable"

	if labels := menuOf("s1"); slices.Contains(labels, "Move to box") {
		t.Fatalf("a move to a host out of reach: %q", labels)
	}

	if l := strings.Split(checkWidths(t, m), "\n")[lineOf("tool")]; !strings.Contains(l, " tool │ box offline ") {
		t.Fatalf("a host out of reach is tagged %q", l)
	}
}

// TestPasteHostPath: a path pasted into a host's session that the host has
// too goes in as it is, not as a copy of this machine's file.
func TestPasteHostPath(t *testing.T) {
	bin := t.TempDir()
	mustWrite(t, filepath.Join(bin, "ssh"), "#!/bin/bash\neval \"${@: -1}\"\n") // the host shares this disk
	_ = os.Chmod(filepath.Join(bin, "ssh"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	m := testModel(t)
	m.hosts = []proto.Host{{Name: "box", State: "connected", Home: t.TempDir()}}
	file := filepath.Join(t.TempDir(), "main.go")
	mustWrite(t, file, "package main\n")

	if got := m.pasteTo("box:r1", file)(); got != (pasteMsg{id: "box:r1", text: file}) {
		t.Fatalf("a path box has too: %+v", got)
	}
}

func TestDroppedPaths(t *testing.T) {
	dir := t.TempDir()
	plain, spaced := filepath.Join(dir, "a.png"), filepath.Join(dir, "my shot.png")

	for _, p := range []string{plain, spaced} {
		mustWrite(t, p, "x")
	}

	for _, c := range []struct {
		text string
		want []string
	}{
		{plain, []string{plain}},
		{" " + plain + " ", []string{plain}},
		{strings.ReplaceAll(spaced, " ", `\ `), []string{spaced}},
		{"'" + spaced + "' " + plain, []string{spaced, plain}},
		{`"` + spaced + `"` + "\n" + plain, []string{spaced, plain}},
		{"file://" + strings.ReplaceAll(spaced, " ", "%20"), []string{spaced}},
		{plain + " and more", nil},
		{"a.png", nil},
		{filepath.Join(dir, "gone.png"), nil},
		{dir, nil},
		{"/", nil},
		{"'" + plain, nil},
		{"", nil},
	} {
		if got := droppedPaths(c.text); !slices.Equal(got, c.want) {
			t.Errorf("droppedPaths(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}

// FuzzShellWords: the words of any text, each written back as a shell word
// and joined, split into the same words.
func FuzzShellWords(f *testing.F) {
	for _, s := range []string{`a b`, `'a b' c`, `"a\"b"`, `a\ b`, `''`, "a\n\tb", `x'y'"z"`} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		words, ok := shellWords(s)
		if !ok {
			return
		}

		quoted := make([]string, len(words))
		for i, w := range words {
			quoted[i] = proto.Quote(w)
		}

		again, ok := shellWords(strings.Join(quoted, " "))
		if !ok || !slices.Equal(again, words) {
			t.Fatalf("%q split into %q, written back and split again %q", s, words, again)
		}
	})
}

func TestShellWord(t *testing.T) {
	for in, want := range map[string]string{
		"/tmp/pando-drop/a1/shot.png":    "/tmp/pando-drop/a1/shot.png",
		"/tmp/pando-drop/a1/my shot.png": "'/tmp/pando-drop/a1/my shot.png'",
		"/tmp/it's":                      `'/tmp/it'"'"'s'`,
	} {
		if got := shellWord(in); got != want {
			t.Errorf("shellWord(%q) = %q, want %q", in, got, want)
		}
	}
}

// listen is the socket a client of this test calls the daemon on.
func listen(t *testing.T) net.Listener {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "pd") //nolint:usetesting // a unix socket path caps at ~104 bytes
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("PANDO_RUNTIME_DIR", dir)

	ln, err := net.Listen("unix", filepath.Join(dir, "pando.sock"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = ln.Close() })

	return ln
}

// fakeDaemon answers the calls of a test with answer, on a socket of its own.
func fakeDaemon(t *testing.T, answer func(method, params string) proto.Response) {
	t.Helper()

	ln := listen(t)

	go func() { // one call at a time: answer needs no lock
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}

			var req proto.Request

			_ = json.NewDecoder(c).Decode(&req) // a broken request gets an empty answer
			_ = json.NewEncoder(c).Encode(answer(req.Method, string(req.Params)))
			_ = c.Close()
		}
	}()
}

// TestFullSessionSaysSoOnce types into a session whose program reads nothing:
// the refusal shows once, not at every key, and again once keys got through
// in between. A session that is gone drops its keys without a word.
func TestFullSessionSaysSoOnce(t *testing.T) {
	fakeDaemon(t, func(_, params string) proto.Response {
		switch {
		case strings.Contains(params, "full"):
			return proto.Response{Error: proto.ErrInputFull}
		case strings.Contains(params, "gone"):
			return proto.Response{Error: proto.ErrUnknownSession + ` "gone"`}
		}

		return proto.Response{}
	})

	inputs := make(chan proto.InputParams, 8)
	for _, id := range []string{"gone", "full", "full", "full", "s1", "full"} {
		inputs <- proto.InputParams{ID: id, Text: "a"}
	}

	close(inputs)

	shown, stuck := make(chan tea.Msg, 8), make(chan bool) // Update, waiting for room in inputs, takes no message

	sendInputs(inputs, func(msg tea.Msg) { <-stuck; shown <- msg })
	close(stuck)

	want := flashMsg{proto.ErrInputFull, true}
	for range 2 {
		if got := <-shown; got != want {
			t.Fatalf("shown %+v", got)
		}
	}

	time.Sleep(20 * time.Millisecond)

	if len(shown) != 0 {
		t.Fatalf("said once more: %+v", <-shown)
	}
}

// TestCallsRefused: what the daemon refuses, or a script did first, leaves the
// list as the daemon has it, a session that ended meanwhile keeps no worktree
// from being deleted, and none is killed for a worktree that stays anyway.
func TestCallsRefused(t *testing.T) {
	var calls []string

	fakeDaemon(t, func(method, params string) proto.Response {
		calls = append(calls, method+" "+params)

		switch {
		case method == "session.rename":
			return proto.Response{Error: `another session of the project is named "taken"`}
		case method == "session.list":
			return proto.Response{Result: json.RawMessage(`[{"id":"s1","name":"old_name"}]`)}
		case strings.Contains(params, "gone"):
			return proto.Response{Error: proto.ErrUnknownSession + ` "gone"`}
		case strings.Contains(params, "/dirty"):
			return proto.Response{Error: "it has uncommitted files: commit or delete them first"}
		case method == "workspace.remove" && len(calls) == 1:
			return proto.Response{Error: proto.ErrHasSessions + " this workspace first"}
		}

		return proto.Response{}
	})

	m := testModel(t)
	m.sessions[0].Name = "old_name"
	m.renameSession("s1")
	m.modal.input.SetValue("taken")
	fireAll(m, m.key(keyMsg("enter")))

	if got := m.sessions[0].Name; got != "old_name" || !strings.Contains(m.msg, "another session") {
		t.Fatalf("a refused name: the session is %q, the status row says %q", got, m.msg)
	}

	calls = nil

	fire(m, flagSession(proto.Session{SessionSpec: proto.SessionSpec{ID: "s1", Flagged: true}})(m)) // "Remove Flag", taken off by a script since

	if want := []string{`session.flag {"flagged":false,"id":"s1"}`}; !slices.Equal(calls, want) || m.sessions[0].Flagged {
		t.Fatalf("Remove Flag: %q, flagged %v", calls, m.sessions[0].Flagged)
	}

	calls = nil

	killThen([]string{"gone", "live"}, "workspace.remove", map[string]string{"path": "/w"})()

	if len(calls) != 4 || !strings.HasPrefix(calls[3], "workspace.remove") {
		t.Fatalf("a session that ended stops the rest: %q", calls)
	}

	calls = nil

	killThen([]string{"live"}, "workspace.remove", map[string]string{"path": "/dirty"})()

	if len(calls) != 1 {
		t.Fatalf("a worktree that cannot go costs its sessions: %q", calls)
	}

	calls = nil

	killThen([]string{"live"}, "project.remove", map[string]string{"path": "/p"})()

	if len(calls) != 2 || !strings.HasPrefix(calls[1], "session.kill") {
		t.Fatalf("a project closed at once leaves its session running: %q", calls)
	}
}

// TestMoveHostAsks: a move to a host asks the daemon first. What refuses it
// is shown and nothing moves; what it costs is asked about; a move that
// meets nothing goes ahead at once.
func TestMoveHostAsks(t *testing.T) {
	ln := listen(t)

	var (
		mu     sync.Mutex
		answer proto.HostCheck
		moves  int
	)

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}

			var req proto.Request

			_ = json.NewDecoder(c).Decode(&req) // a broken request gets an empty answer

			var p proto.SessionHostParams

			_ = json.Unmarshal(req.Params, &p)

			var res any

			mu.Lock()
			switch {
			case req.Method != "session.host":
			case p.Check:
				res = answer
			default:
				moves++
				res = proto.Session{SessionSpec: proto.SessionSpec{ID: "box:" + p.ID}}
			}
			mu.Unlock()

			b, _ := json.Marshal(res)
			_ = json.NewEncoder(c).Encode(proto.Response{Result: b})
			_ = c.Close()
		}
	}()

	m := testModel(t)

	// run runs cmd and what its batches hold, as the program would, and
	// hands each message other than a batch to the model.
	var run func(cmd tea.Cmd)

	run = func(cmd tea.Cmd) {
		if cmd == nil {
			return
		}

		switch msg := cmd().(type) {
		case tea.BatchMsg:
			for _, c := range msg {
				run(c)
			}

		case modalMsg, flashMsg, hostCheckedMsg, hostCarriedMsg:
			_, next := m.Update(msg)
			run(next)
		}
	}
	movesNow := func() int {
		mu.Lock()
		defer mu.Unlock()

		return moves
	}
	ask := func(c proto.HostCheck) {
		mu.Lock()
		answer = c
		mu.Unlock()

		m.modal = nil
		run(moveHost(proto.SessionHostParams{ID: "s1", Host: "box"}, "box")(m))
	}

	m.hosts = []proto.Host{{Name: "box", Home: "/home/b"}}

	ask(proto.HostCheck{Blocks: []string{"claude on box is not signed in", "/home/b/src/p/x is there and is no worktree of /home/b/src/p"}})

	if m.modal == nil || !strings.Contains(m.modal.title, "not signed in") || len(m.modal.items) != 1 || movesNow() != 0 {
		t.Fatalf("a refused move: %+v, %d moves", m.modal, movesNow())
	}

	if !strings.Contains(m.modal.title, "~/src/p/x is there and is no worktree of ~/src/p") {
		t.Fatalf("box's home is not ~ in %q", m.modal.title)
	}

	ask(proto.HostCheck{Warns: []string{"ignored files stay here: .env"}})

	if m.modal == nil || !strings.Contains(m.modal.title, "• ignored files stay here: .env") || movesNow() != 0 {
		t.Fatalf("a move that costs something asks first: %+v, %d moves", m.modal, movesNow())
	}

	carry := m.modal.items[0].run(m)

	if m.carrying["s1"] != "box" || m.wake("s1") == nil || len(m.hostMoves("s1")) > 0 {
		t.Fatalf("as it moves, s1 is not said to go to box, or still wakes or moves: %v", m.carrying)
	}

	run(carry)

	if movesNow() != 1 || m.carrying["s1"] != "" || !strings.Contains(m.msg, "moved to box") {
		t.Fatalf("Move Session moved %d times, then says %q, moving %v", movesNow(), m.msg, m.carrying)
	}

	ask(proto.HostCheck{})

	if m.modal != nil || movesNow() != 2 {
		t.Fatalf("a move that meets nothing asks nothing: %+v, %d moves", m.modal, movesNow())
	}
}

// TestMovedSessionFollowed: the session on screen as it moves is gone from
// here before session.host answers, as its kill's sessions event comes
// first. That is no close, and the screen follows it to where it runs.
func TestMovedSessionFollowed(t *testing.T) {
	m := testModel(t)
	m.sessions = []proto.Session{{SessionSpec: proto.SessionSpec{ID: "s1", Name: "mover"}}, {SessionSpec: proto.SessionSpec{ID: "s2"}}}
	m.sess = "s1"
	m.carrying = map[string]string{"s1": "box"}

	there := proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r9", Name: "mover"}}
	listed := []proto.Session{m.sessions[1], there}
	m.Update(sessionsMsg(listed))

	if strings.Contains(m.msg, "closed") || m.sess != "" {
		t.Fatalf("its kill here reads as a close: %q, on screen %q", m.msg, m.sess)
	}

	carried := hostCarriedMsg{p: proto.SessionHostParams{ID: "s1", Host: "box"}, where: "box", shown: true, s: there, ss: listed}

	follows := false
	steps := reflect.ValueOf(m.onHostCarried(carried)()) // a sequence: the commands it runs in turn

	for i := range steps.Len() {
		if step, ok := steps.Index(i).Interface().(tea.Cmd); ok && step != nil && step() == focusSessionMsg("box:r9") {
			follows = true
		}
	}

	if !follows || !strings.Contains(m.msg, "moved to box") {
		t.Fatalf("the screen does not follow it to box: %q", m.msg)
	}

	// The answer first, the kill's event after it.
	m.sessions, m.sess, m.carrying = []proto.Session{{SessionSpec: proto.SessionSpec{ID: "s1", Name: "mover"}}, listed[0]}, "s1", map[string]string{"s1": "box"}
	m.onHostCarried(carried)
	m.Update(sessionsMsg(listed))

	if strings.Contains(m.msg, "closed") || m.sess != "" {
		t.Fatalf("its answer first, then its kill reads as a close: %q, on screen %q", m.msg, m.sess)
	}
}

// TestHostSessionMarked: a host's session says its machine outside Sessions
// too, where its project's name would be this machine's as well: its tab,
// quick open's Sessions tree and its recent sessions.
func TestHostSessionMarked(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.st.Settings.Hosts = []string{"box"}
	m.hosts = []proto.Host{{Name: "box", State: "connected"}}
	root := m.wss[0].Path
	m.wss = append(m.wss, proto.Workspace{Path: "box:" + root, Project: "box:" + root, Branch: "main", Main: true})
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r1", Name: "remote-one", Workspace: "box:" + root, Agent: "shell"}, Status: "idle"})

	_ = m.switchSession("box:r1")

	if edge := topEdge(m); !strings.Contains(edge, "@ remote-one") {
		t.Fatalf("box's session's tab on the top edge: %q", edge)
	}

	if tab := m.sessTab(m.sessions[len(m.sessions)-1], false, 40); !strings.Contains(tab.label(), "@ remote-one") {
		t.Fatalf("box's session's tab: %q", tab.label())
	}

	if tab := m.sessTab(m.sessions[0], false, 40); strings.Contains(tab.label(), "@") {
		t.Fatalf("a session here is marked: %q", tab.label())
	}

	t.Chdir(t.TempDir())

	cmd := m.ex.action("d")(m)

	if msg, ok := cmd().(flashMsg); m.modal != nil || !ok || !strings.Contains(msg.text, "not on box's files yet") {
		t.Fatalf("Duplicate in box's worktree: %+v, %v", m.modal, msg)
	}

	_ = m.switchSession(m.sessions[0].ID)

	if edge := topEdge(m); strings.Contains(edge, "@") {
		t.Fatalf("the top edge of a session here: %q", edge)
	}

	var projects []string

	for _, it := range m.sessionTree(&quickOpenState{unfold: map[string]bool{}}, "") {
		if strings.Contains(it.label, filepath.Base(root)) && !strings.HasPrefix(strings.TrimSpace(it.label), "⑂") {
			projects = append(projects, it.label)
		}
	}

	if len(projects) < 2 || !slices.ContainsFunc(projects, func(l string) bool { return strings.Contains(l, "@ box") }) {
		t.Fatalf("quick open does not tell the two projects apart: %q", projects)
	}

	m.opened = []string{"box:r1"}

	if recent := m.recentSessions(time.Now(), nil); !slices.ContainsFunc(recent, func(it item) bool {
		return strings.Contains(it.label, "remote-one") && strings.Contains(it.label, "@ box")
	}) {
		t.Fatalf("recent sessions: %q", itemLabels(recent))
	}
}

// TestHostExplorer: a host's worktree lists in the Explorer, its files open
// and save, and a new file is made, all through the host's pando.
func TestHostExplorer(t *testing.T) {
	ln := listen(t)

	answers := map[string]any{
		"fs.list box:/w":           []proto.DirEntry{{Name: "README.md"}, {Name: "src", Dir: true}, {Name: ".env"}},
		"fs.list box:/w/src":       []proto.DirEntry{{Name: "main.go"}},
		"fs.read box:/w/README.md": proto.File{Data: []byte("hello from box\n")},
		"fs.read box:/w/large.bin": proto.File{Data: []byte{0}, Size: 3 << 20},
	}

	var (
		mu   sync.Mutex
		done []string // the writes and changes asked for
	)

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}

			var (
				req proto.Request
				p   struct{ Path, Op, Data string }
			)

			_ = json.NewDecoder(c).Decode(&req) // a broken request gets an empty answer
			_ = json.Unmarshal(req.Params, &p)

			asked := strings.Join(strings.Fields(req.Method+" "+p.Op+" "+p.Path), " ")

			mu.Lock()

			if req.Method == "fs.write" || req.Method == "fs.change" {
				done = append(done, asked)
			}

			b, _ := json.Marshal(answers[req.Method+" "+p.Path])

			mu.Unlock()

			resp := proto.Response{Result: b}
			if p.Path == "box:/w/stale.md" { // written there since it was read
				resp = proto.Response{Error: proto.ErrChanged}
			}

			_ = json.NewEncoder(c).Encode(resp)
			_ = c.Close()
		}
	}()

	m := testModel(t)
	m.ex.setRoot(m, "box:/w")

	names := func() (out []string) {
		for _, n := range m.ex.nodes {
			out = append(out, n.name)
		}

		return out
	}

	if got := names(); !slices.Equal(got, []string{"src", "README.md"}) {
		t.Fatalf("box's worktree lists %q", got)
	}

	m.ex.toggle(m, &m.ex.nodes[0])

	if got := names(); !slices.Equal(got, []string{"src", "main.go", "README.md"}) {
		t.Fatalf("box's src unfolded lists %q", got)
	}

	p := preview{kind: pvFile, path: "box:/w/README.md"}
	if raw, _, err := hostFile(p.path); raw != "hello from box\n" || err != nil {
		t.Fatalf("box's README reads %q, %v", raw, err)
	}

	_, _, err := hostFile("box:/w/large.bin")
	if err == nil || !strings.Contains(err.Error(), "3.0 MB on disk") {
		t.Fatalf("the card of box's 3 MB file: %v", err)
	}

	t.Setenv("PATH", t.TempDir()) // no opener to hand box's path to

	card := preview{kind: pvFile, path: "box:/w/large.bin", err: err.Error(), bin: true}
	if msg := card.key(m, tea.KeyPressMsg{Code: 'o', Text: "o"})(); msg != (flashMsg{"not on box's files yet", true}) {
		t.Fatalf("Open with Default App on box's file says %+v", msg)
	}

	p.ready, p.buf = true, newBuffer("hello from box\n", time.Time{})
	if !p.editable() {
		t.Fatal("a host's file cannot be typed into")
	}

	if err := p.buf.save(p.path, false); err != nil {
		t.Fatal(err)
	}

	if err := createFile("box:/w/new.go"); err != nil {
		t.Fatal(err)
	}

	// Save as in box's worktree: a name typed goes there, not to a folder
	// named box: here.
	untitled := untitledModel(t, "x")
	untitled.ws = "box:/w"
	press(untitled, "ctrl+s")
	untitled.modal.input.SetValue("")
	press(untitled, "n", ".", "m", "d", "enter")

	if untitled.pv.path != "box:/w/n.md" {
		t.Fatalf("Save as in box's worktree went to %q", untitled.pv.path)
	}

	stale := newBuffer("old\n", time.Now())
	if err := stale.save("box:/w/stale.md", false); !errors.Is(err, errChangedOnDisk) {
		t.Fatalf("a save over a file written there since: %v", err)
	}

	mu.Lock()

	if !slices.Equal(done, []string{"fs.write box:/w/README.md", "fs.change create box:/w/new.go", "fs.change exists box:/w/n.md", "fs.write box:/w/n.md", "fs.write box:/w/stale.md"}) {
		t.Fatalf("asked of box: %q", done)
	}

	// Made and written there since, by an agent on box: the tick shows it.
	written := time.Now()
	answers["fs.list box:/w"] = []proto.DirEntry{{Name: "README.md", Mod: written, Size: 9}, {Name: "src", Dir: true}, {Name: "NOTES.md"}}

	mu.Unlock()

	m.ex.forget()
	m.ex.rebuild(m)
	m.Update(m.ex.relist(m)())

	if got := names(); !slices.Contains(got, "NOTES.md") {
		t.Fatalf("a file made on box since lists %q", got)
	}

	if mod, size := m.ex.hostStamp("box:/w/README.md"); !mod.Equal(written) || size != 9 {
		t.Fatalf("README written on box stamps %v %d", mod, size)
	}
}

// TestSendFiles: files dropped for a host go there in one tar stream over
// ssh, here an ssh that runs it on this machine, counted as they go; one
// cancelled stops and takes away what it began; over upload_limit, a drop
// asks first.
func TestSendFiles(t *testing.T) {
	bin, src, dst := t.TempDir(), t.TempDir(), t.TempDir()
	mustWrite(t, filepath.Join(bin, "ssh"), "#!/bin/sh\nfor a; do last=$a; done\nexec sh -c \"$last\"\n")

	if err := os.Chmod(filepath.Join(bin, "ssh"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	shot := filepath.Join(src, "-shot.png")
	mustWrite(t, shot, "png")

	var sent atomic.Int64
	if err := sendFiles(t.Context(), "box", filepath.Join(dst, "in"), []string{shot}, &sent); err != nil {
		t.Fatal(err)
	}

	if sent.Load() < 3 {
		t.Fatalf("counted %d bytes sent", sent.Load())
	}

	if got := mustRead(t, filepath.Join(dst, "in", "-shot.png")); got != "png" {
		t.Fatalf("the file sent holds %q", got)
	}

	// An ssh that ends before it has read the stream: an error, not a hang.
	big := filepath.Join(src, "big.bin")
	if err := os.WriteFile(big, make([]byte, 4<<20), 0o600); err != nil {
		t.Fatal(err)
	}

	mustWrite(t, filepath.Join(bin, "ssh"), "#!/bin/sh\necho no route >&2\nexit 1\n")

	if err := sendFiles(t.Context(), "box", dst, []string{big}, &sent); err == nil || !strings.Contains(err.Error(), "no route") {
		t.Fatalf("a send over an ssh that failed: %v", err)
	}

	// A host that takes its time, cancelled: back at once, its part removed.
	mustWrite(t, filepath.Join(bin, "ssh"), "#!/bin/sh\nfor a; do last=$a; done\ncase $last in *rm\\ -rf*) exec sh -c \"$last\";; esac\nmkdir -p "+dst+"/big.bin\nexec sleep 30\n")

	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, cancel)

	began := time.Now()
	if err := sendFiles(ctx, "box", dst, []string{big}, &sent); !errors.Is(err, context.Canceled) || time.Since(began) > 5*time.Second {
		t.Fatalf("a cancelled send: %v after %v", err, time.Since(began))
	}

	for i := 0; ; i++ {
		if _, err := os.Stat(filepath.Join(dst, "big.bin")); os.IsNotExist(err) {
			break
		} else if i == 50 {
			t.Fatalf("a cancelled send left its part: %v", err)
		}

		time.Sleep(20 * time.Millisecond)
	}

	video := filepath.Join(src, "video.mp4")
	if err := os.WriteFile(video, make([]byte, 2<<20), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := overLimit(1, []string{video}); err == nil || !strings.Contains(err.Error(), "video.mp4") {
		t.Fatalf("2 MB over a 1 MB limit: %v", err)
	}

	if overLimit(0, []string{video}) != nil || overLimit(10, []string{video, shot}) != nil {
		t.Fatal("no limit, or one above the files, refused them")
	}

	m := testModel(t)
	m.st.Settings.Upload = 1
	started := false
	start := func(*Model) tea.Cmd {
		started = true

		return nil
	}

	_ = m.askSend("box", []string{video}, start)

	if started || m.modal == nil || m.modal.title != "Send to box? video.mp4 is 2.0 MB, over the 1 MB upload limit" || m.modal.items[0].label != "Send anyway" {
		t.Fatalf("over the limit: started %v, %+v", started, m.modal)
	}

	m.modal.items[0].run(m)

	if !started {
		t.Fatal("Send anyway does not send")
	}

	// Under way, the status bar shows it; a click there cancels it.
	_ = m.send("box", []string{video}, func(ctx context.Context, sent *atomic.Int64) tea.Msg {
		sent.Add(1 << 20)
		<-ctx.Done()

		return flashMsg{"drop to box: " + ctx.Err().Error(), true}
	})
	m.up.sent.Store(1 << 20)

	m.modal = nil
	runInto(m, m.askSend("box", []string{shot}, start))

	if m.modal != nil || !strings.Contains(m.msg, "video.mp4 is on its way to box") {
		t.Fatalf("a second drop under way: %+v %q", m.modal, m.msg)
	}

	m.msg = ""

	showView(m, viewAgents)
	m.filters[viewAgents].on = true
	press(m, "esc")

	if m.filters[viewAgents].on || m.up.cancelled {
		t.Fatal("esc on a filter cancelled the upload, not the filter")
	}

	line, zones := m.statusLine(m.w)
	if !strings.Contains(ansi.Strip(line), "sending video.mp4 to box ▰▰▰▰▰▱▱▱▱▱ 1.0 / 2.0 MB ✕") {
		t.Fatalf("the status bar under way: %q", ansi.Strip(line))
	}

	before, _, _ := strings.Cut(ansi.Strip(line), "sending")
	up := m.up

	if z, ok := hit(zones, ansi.StringWidth(before)); ok {
		z.run(m)
	}

	_, cmd := m.Update(uploadedMsg{up: up, msg: flashMsg{"drop to box: context canceled", true}})
	runInto(m, cmd)

	if m.up != nil || !strings.Contains(m.msg, "video.mp4 not sent to box: cancelled") || m.msgErr {
		t.Fatalf("cancelled: up %v, %q", m.up, m.msg)
	}
}

// TestHostEditorRestored: a host's file open with unsaved edits keeps its
// tab and its draft through a workspace switch or a restart, as a file here
// does; checked against this machine's disk, both were dropped and the
// draft deleted.
func TestHostEditorRestored(t *testing.T) {
	m := testModel(t)
	path := "box:/w/README.md"
	m.st.Editors = map[string]proto.Editors{m.ws: {Open: []proto.Editor{{Path: path}}}}

	m.restoreEditors()
	m.onDrafts([]proto.Draft{{WS: m.ws, Path: path, Text: "unsaved edit\n"}})

	if len(m.editors) != 1 || m.editors[0].path != path {
		t.Fatalf("restored editors: %+v", m.editors)
	}

	if m.savedDrafts[path] != "unsaved edit\n" {
		t.Fatalf("the draft is lost: %q", m.savedDrafts)
	}
}

// TestHostSaveGivesUp: a save to a host that does not answer, its network
// gone, fails after hostWait rather than holding the UI until ssh notices.
func TestHostSaveGivesUp(t *testing.T) {
	ln := listen(t)

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}

			t.Cleanup(func() { _ = c.Close() }) // read, never answered
		}
	}()

	start := time.Now()
	err := newBuffer("edit\n", time.Time{}).save("box:/w/README.md", false)

	if err == nil || !strings.Contains(err.Error(), "not answering") || time.Since(start) > 2*hostWait {
		t.Fatalf("a save to a silent host: %v after %v", err, time.Since(start))
	}
}

// TestMachinesUnderProject: a project on several machines is one heading over
// what this one has and a row per host, which folds, and opens again on a
// switch into it.
func TestMachinesUnderProject(t *testing.T) {
	m := machinesModel(t)
	m.sessions[0].Agent = "codex"
	here, there := m.ws, m.wss[len(m.wss)-1].Path
	m.wss = append(m.wss,
		proto.Workspace{Path: "box:/w/feat", Project: there, Branch: "feat"},
		proto.Workspace{Path: "box:/srv/tool", Project: "box:/srv/tool", Branch: "main", Main: true})
	m.sessions = append(m.sessions,
		proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r2", Workspace: "box:/w/feat", Agent: "codex"}, Status: "idle"},
		proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r3", Workspace: "box:/srv/tool", Agent: "codex"}, Status: "idle"})
	showView(m, viewAgents)

	tree := func() string {
		var out []string

		for _, r := range m.ag.rows(m) {
			switch r.kind {
			case agGap, agLink:
			case agMachine:
				out = append(out, agLabel(r))
			case agSession:
				out = append(out, strings.Repeat(" ", r.depth+1)+r.s.ID)
			case agProject:
				out = append(out, r.project)
			default:
				out = append(out, strings.Repeat(" ", r.depth+1)+agLabel(r))
			}
		}

		return strings.Join(out, "\n")
	}
	rowOf := func(kind int, project string) int {
		return slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.kind == kind && r.project == project })
	}

	open := here + "\n s1\nbox\n box:r1\n feat feat\n  box:r2\nbox:/srv/tool\n box:r3"
	if got := tree(); got != open {
		t.Fatalf("the tree is\n%s\nwant\n%s", got, open)
	}

	shut := here + "\n s1\nbox\nbox:/srv/tool\n box:r3"

	m.ag.l.sel = rowOf(agMachine, there)
	press(m, "left")

	if got := tree(); got != shut || !slices.Contains(m.ag.folded, machineKey(there)) || m.ag.l.sel != rowOf(agMachine, there) {
		t.Fatalf("← leaves row %d of\n%s\nfolded %q", m.ag.l.sel, got, m.ag.folded)
	}

	if l := ansi.Strip(m.ag.lines(m, 40, 20)[m.ag.l.sel]); !strings.HasPrefix(l, " ● "+filepath.Base(there)+" │ box ") || !strings.HasSuffix(l, " 2 ") {
		t.Fatalf("a machine folded says %q", l)
	}

	m.switchWorkspace("box:/w/feat")

	if r := m.ag.selected(m); tree() != open || r == nil || r.ws.Path != "box:/w/feat" {
		t.Fatalf("a switch into a folded machine selects %+v of\n%s", r, tree())
	}

	i := rowOf(agMachine, there)
	r := m.ag.rows(m)[i]
	m.ag.click(m, &r, 1) // its fold

	if got := tree(); got != shut {
		t.Fatalf("a click on the fold leaves\n%s", got)
	}

	r = m.ag.rows(m)[i]
	m.ag.click(m, &r, 3) // its name

	if m.ws != there || tree() != open {
		t.Fatalf("a click on box goes to %q, the tree\n%s", m.ws, tree())
	}

	m.ag.l.sel = rowOf(agMachine, there)
	press(m, "x")

	if m.modal == nil || !strings.Contains(m.modal.title, " on box?") {
		t.Fatalf("closing one machine's asks %+v", m.modal)
	}

	m.modal = nil
	m.ag.l.sel = rowOf(agProject, here)
	press(m, "p")
	press(m, "left")

	if got := tree(); got != here+"\nbox:/srv/tool\n box:r3" || !m.ag.top(m, there) {
		t.Fatalf("the project folded leaves\n%s", got)
	}

	press(m, "p")

	if len(m.st.Pinned) != 0 {
		t.Fatalf("still pinned: %q", m.st.Pinned)
	}

	checkWidths(t, m)
}

// TestHostOnProjectLine: a host is one more dot on the project's line, past a
// dashed row nothing selects, with its lines in the host's color; the heading
// speaks for this machine's sessions alone.
func TestHostOnProjectLine(t *testing.T) {
	m := machinesModel(t)
	m.sessions[0].Agent = "codex"
	m.dotJoins = true
	showView(m, viewAgents)

	rows := m.ag.rows(m)
	lines := m.ag.lines(m, 40, 20)
	want := []struct {
		tree  string
		color ink
	}{
		{" \uf5f6 " + filepath.Base(m.ws), pal.panelBorder},
		{" ├─ ", pal.panelBorder},
		{" ┆ ", pal.descFg},
		{" \uf5f6 " + filepath.Base(m.ws) + " │ box ", m.hostColor("box")},
		{" └─ ", m.hostColor("box")},
	}

	for i, w := range want {
		if l := ansi.Strip(lines[i]); !strings.HasPrefix(l, w.tree) {
			t.Errorf("row %d is %q, want %q first", i, l, w.tree)
		}

		if k := m.ag.keyOf(m, &rows[i], false, false); k.treeC != w.color {
			t.Errorf("the line of row %d is %v, want %v", i, k.treeC, w.color)
		}
	}

	m.ag.l.sel = 1
	press(m, "down")

	if r := m.ag.selected(m); r == nil || r.kind != agMachine {
		t.Fatalf("↓ past the dashed row selects %+v", r)
	}

	if m.ag.pressed(m, rows, 2) != -1 {
		t.Fatal("a click on the dashed row is one on a row")
	}

	press(m, "left")

	if l := ansi.Strip(m.ag.lines(m, 40, 20)[3]); !strings.HasPrefix(l, " \uf5ee "+filepath.Base(m.ws)+" │ box ") {
		t.Fatalf("a host folded is %q", l)
	}

	if got := m.movable(&rows[0]); slices.Contains(got, "box:r1") {
		t.Fatalf("the heading moves a host's sessions to a profile here: %q", got)
	}
}

// TestOtherNotOfAllMachines: the heading of what is outside every project
// takes neither the pin nor the sessions of a project on one machine.
func TestOtherNotOfAllMachines(t *testing.T) {
	m := machinesModel(t)
	m.st.Projects = append(m.st.Projects, "/src/solo")
	m.st.Pinned = []string{"/src/solo"}
	m.sessions = append(m.sessions, waiting(m, "out", "running", 0))
	m.sessions[len(m.sessions)-1].Workspace = "/gone"
	m.ag.collapsed = map[string]bool{"": true}

	rows := m.ag.rows(m)
	i := slices.IndexFunc(rows, func(r agRow) bool { return r.kind == agProject && r.project == "" })

	if r := rows[i]; r.pinned || len(r.ss) != 1 || r.ss[0].ID != "out" {
		t.Fatalf("other is pinned %v, with %d sessions", r.pinned, len(r.ss))
	}
}

// TestCloseRowWithoutSession: a project's row and a worktree's hold no
// session, and closing one from Sessions asks and goes on.
func TestCloseRowWithoutSession(t *testing.T) {
	for _, kind := range []int{agProject, agMachine, agWorkspace} {
		m := machinesModel(t)
		m.focus = onSide
		m.side = viewAgents
		m.wss = append(m.wss, proto.Workspace{Path: m.ws + "-wt", Project: m.ws, Branch: "feat"})
		m.sessions[0].Workspace = m.ws + "-wt"

		rows := m.ag.rows(m)
		m.ag.l.sel = slices.IndexFunc(rows, func(r agRow) bool { return r.kind == kind })
		press(m, "x")

		if m.modal == nil {
			t.Fatalf("row kind %d: closing it asks nothing", kind)
		}

		press(m, "enter")

		if m.modal != nil {
			t.Fatalf("row kind %d: the dialog stays", kind)
		}
	}
}

// TestMachinesFiltered: the filter keeps the machine of what it finds, and
// only that one.
func TestMachinesFiltered(t *testing.T) {
	m := machinesModel(t)
	m.sessions[0].Agent, m.sessions[0].Name = "codex", "local-one"
	m.sessions[1].Name = "remote-one"

	var got []string
	for _, r := range matching("remote", m.ag.treeRows(m, nil, "remote", false)) {
		got = append(got, agLabel(r))
	}

	if want := []string{filepath.Base(m.ws), "box", "remote-one "}; !slices.Equal(got, want) {
		t.Fatalf("the filter leaves %q, want %q", got, want)
	}
}

// TestLeads: the origin says which projects are the same, a place under the
// home directory only where one has none; a second clone on one machine stays
// on its own.
func TestLeads(t *testing.T) {
	m := machinesModel(t)
	here, there := m.ws, m.wss[len(m.wss)-1].Path
	origins := func(here, there string) {
		m.wss[0].Origin, m.wss[1].Origin = here, there
	}

	for _, c := range []struct {
		here, there string
		same        bool
	}{
		{"", "", true},
		{"github.com/a/b", "", true},
		{"github.com/a/b", "github.com/a/b", true},
		{"github.com/a/b", "github.com/fork/b", false},
	} {
		origins(c.here, c.there)

		if got := m.leads()[there] == here; got != c.same {
			t.Errorf("origins %q and %q: the same project %v, want %v", c.here, c.there, got, c.same)
		}
	}

	origins("github.com/a/b", "github.com/a/b")

	for _, p := range []string{"box:/srv/b", "beast:/srv/c"} {
		m.wss = append(m.wss, proto.Workspace{Path: p, Project: p, Main: true, Origin: "github.com/a/b"})
	}

	want := map[string]string{here: here, there: here, "beast:/srv/c": here}
	if got := m.leads(); !reflect.DeepEqual(got, want) {
		t.Fatalf("leads %q, want %q", got, want)
	}
}
