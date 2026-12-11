package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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

	if lineOf("other projects")-lineOf("local-one") > 3 {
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
		"/tmp/it's":                      `'/tmp/it'\''s'`,
	} {
		if got := shellWord(in); got != want {
			t.Errorf("shellWord(%q) = %q, want %q", in, got, want)
		}
	}
}
