package ui

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/proto"
)

// TestHostSessions: with hosts, this machine's projects list under its
// heading and each host's under its own, a project of the same place too;
// grouped by Time a host's session says where it runs. Its menu moves or
// copies it back here, as a session here goes to a host reached.
func TestHostSessions(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.st.Settings.Width = 60
	m.st.Settings.Hosts = []string{"box", "beast"}
	m.hosts = []proto.Host{{Name: "box", State: "connected"}, {Name: "beast", State: "unreachable"}}
	root := m.wss[0].Path
	m.wss = append(m.wss,
		proto.Workspace{Path: "box:" + root, Project: "box:" + root, Branch: "main", Main: true},
		proto.Workspace{Path: "box:/home/b/wt/feat", Project: "box:" + root, Branch: "feat"},
		proto.Workspace{Path: "box:/srv/tool", Project: "box:/srv/tool", Branch: "main", Main: true})
	m.sessions = append(m.sessions,
		proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r1", Name: "remote-one", Workspace: "box:/home/b/wt/feat", Agent: "shell"}, Status: "idle"},
		proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r2", Name: "remote-two", Workspace: "box:/srv/tool", Agent: "shell"}, Status: "idle"})
	m.wss = append(m.wss, proto.Workspace{Path: "/srv/idle", Project: "/srv/idle", Branch: "main", Main: true}) // under Other Projects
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

	if order := []int{lineOf(thisMachine), lineOf("local-one"), lineOf("@ box"), lineOf("remote-one"), lineOf("remote-two"), lineOf("@ beast")}; !slices.IsSorted(order) {
		t.Fatalf("machines out of order %v:\n%s", order, out)
	}

	if lineOf(strings.ToLower(bareHead))-lineOf("local-one") > 3 {
		t.Fatalf("this machine's section torn apart, the hosts' pushed to the bottom:\n%s", out)
	}

	if line := strings.Split(out, "\n")[lineOf("@ beast")]; !strings.Contains(line, "unreachable") {
		t.Fatalf("an unreachable host: %q", line)
	}

	if strings.Count(out, "@ box") != 1 {
		t.Fatalf("the tree marks box's rows:\n%s", out)
	}

	if m.ag.projectMovable(m, "box:/srv/tool") || slices.ContainsFunc(m.ag.topProjects(m), func(p string) bool { return strings.HasPrefix(p, "box:") }) {
		t.Fatalf("a host's project moves among this machine's: %q", m.ag.topProjects(m))
	}

	m.wss = append(m.wss, proto.Workspace{Path: "box:/srv/idle", Project: "box:/srv/idle", Branch: "main", Main: true}) // no session: not on top
	m.ag.fold(timeKey("@box"), true)
	m.ag.reveal(m, "box:/srv/idle")

	if r := m.ag.selected(m); r == nil || r.ws.Path != "box:/srv/idle" || m.ag.collapsed[timeKey("@box")] {
		t.Fatalf("a switch under a folded machine selects %+v", r)
	}

	if m.ag.collapsed[timeKey(bareHead)] {
		t.Fatal("a switch to a host's project shut this machine's other projects")
	}

	m.st.Settings.SpGroup = "time"
	out = checkWidths(t, m)

	if line := strings.Split(out, "\n")[lineOf("remote-one")]; !strings.Contains(line, "@ box") {
		t.Fatalf("grouped by Time a host's session is not marked: %q", line)
	}

	if line := strings.Split(out, "\n")[lineOf("local-one")]; strings.Contains(line, "box") {
		t.Fatalf("a session here is marked: %q", line)
	}

	m.wss[slices.IndexFunc(m.wss, func(w proto.Workspace) bool { return w.Path == "box:/home/b/wt/feat" })].Branch = "feat-a-branch-long-enough-to-crowd-the-row"
	m.st.Settings.Width = 46
	out = checkWidths(t, m)

	if line := strings.Split(out, "\n")[lineOf("remote-one")]; !strings.Contains(line, "@ box") {
		t.Fatalf("a long branch crowds out the session's name or its host: %q", line)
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

	m.hosts[0].State = "unreachable"

	if labels := menuOf("s1"); slices.Contains(labels, "Move to box") {
		t.Fatalf("a move to a host out of reach: %q", labels)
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

	batch, _ := m.pasteTo("box:r1", file)().(tea.BatchMsg)

	var got any

	for _, c := range batch {
		if msg, ok := c().(pasteMsg); ok {
			got = msg
		}
	}

	if got != (pasteMsg{id: "box:r1", text: file}) {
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

// TestMoveHostAsks: a move to a host asks the daemon first. What refuses it
// is shown and nothing moves; what it costs is asked about; a move that
// meets nothing goes ahead at once.
func TestMoveHostAsks(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "mh") //nolint:usetesting // a unix socket path caps at ~104 bytes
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
// too, where its project's name would be this machine's as well: the frame
// title, its tab, quick open's Sessions tree and its recent sessions.
func TestHostSessionMarked(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.st.Settings.Hosts = []string{"box"}
	m.hosts = []proto.Host{{Name: "box", State: "connected"}}
	root := m.wss[0].Path
	m.wss = append(m.wss, proto.Workspace{Path: "box:" + root, Project: "box:" + root, Branch: "main", Main: true})
	m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: "box:r1", Name: "remote-one", Workspace: "box:" + root, Agent: "shell"}, Status: "idle"})

	_ = m.switchSession("box:r1")

	if title := m.mainTitle(); !strings.HasSuffix(title, " · @ box") {
		t.Fatalf("the frame title of box's session: %q", title)
	}

	if label, _ := m.sessLabel(m.sessions[len(m.sessions)-1], false, 40); !strings.Contains(label, "@ remote-one") {
		t.Fatalf("box's session's tab: %q", label)
	}

	if label, _ := m.sessLabel(m.sessions[0], false, 40); strings.Contains(label, "@") {
		t.Fatalf("a session here is marked: %q", label)
	}

	t.Chdir(t.TempDir())

	cmd := m.ex.action("n")(m)

	if msg, ok := cmd().(flashMsg); m.modal != nil || !ok || !strings.Contains(msg.text, "does not reach box") {
		t.Fatalf("New File in box's worktree: %+v, %v", m.modal, msg)
	}

	_ = m.switchSession(m.sessions[0].ID)

	if title := m.mainTitle(); strings.Contains(title, "@") {
		t.Fatalf("the frame title of a session here: %q", title)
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
