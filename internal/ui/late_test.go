package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/lsp"
	"github.com/xseman/pando/internal/proto"
)

// What is asked of the clipboard, git, a language server or a menu can come
// back once something else is on screen. These hold that it then does nothing
// to what took the place of the one it was meant for.

// pickItem runs the item of the menu md that starts with label.
func pickItem(t *testing.T, m *Model, md *modal, label string) tea.Cmd {
	t.Helper()

	i := slices.IndexFunc(md.items, func(it item) bool { return strings.HasPrefix(it.label, label) })
	if i < 0 {
		t.Fatalf("no %q in %q", label, itemLabels(md.items))
	}

	return md.items[i].run(m)
}

func TestLateClipboard(t *testing.T) {
	m, _, b := twoFiles(t)
	late := clipMsg{"CLIP", m.pasteTarget()}

	fire(m, m.openFile(b, false))
	m.Update(late)

	if m.pv.dirty() {
		t.Fatalf("pasted into another file: %q", m.pv.buf.text())
	}

	m.Update(clipMsg{"CLIP", m.pasteTarget()})

	if !strings.Contains(m.pv.buf.text(), "CLIP") {
		t.Fatalf("not pasted where it was asked for: %q", m.pv.buf.text())
	}
}

func TestPasteUnderQuestion(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.Update(focusSessionMsg("s1"))
	m.inputs = make(chan proto.InputParams, 8) // no reader: what is sent stays to be seen

	_ = m.confirmKill("s1")
	m.Update(tea.PasteMsg{Content: "rm -rf x\n"})

	if len(m.inputs) != 0 || m.modal == nil {
		t.Fatalf("a paste went past the question: %d inputs", len(m.inputs))
	}
}

func TestLateProblems(t *testing.T) {
	m := testModelSized(t, 120, 30)
	pk := func() *peek {
		return buildPeek("Problems", []lsp.Location{{Path: filepath.Join(m.ws, "README.md")}}, nil)
	}

	m.Update(problemsMsg{ws: "/elsewhere", pk: pk()})

	if m.probs != nil || m.termOpen() {
		t.Fatal("the problems of the worktree left show")
	}

	m.Update(problemsMsg{ws: m.ws, pk: pk()})

	if m.probs == nil || !m.termOpen() {
		t.Fatal("this worktree's do not")
	}
}

func TestLateCompletion(t *testing.T) {
	m, first := editorModel(t, "a.go", "package a\n\nvar total = 1\n\nvar x = to\n")
	m.pv.setCursor(m, pos{4, 10})
	_ = m.pv.suggest(m, "", false)
	late := compMsg{seq: m.pv.comp.seq, items: []compItem{{label: "Stale", filter: "to", text: "Stale", col: -1}}}

	second := filepath.Join(filepath.Dir(first), "b.go")
	mustWrite(t, second, "package a\n\nvar top = 1\n\nvar y = to\n")
	fire(m, m.openFile(second, false))
	m.pv.setCursor(m, pos{4, 10})
	_ = m.pv.suggest(m, "", false)
	m.Update(late)

	if slices.Contains(compLabels(&m.pv), "Stale") {
		t.Fatal("what was offered for a.go is offered in b.go")
	}
}

func TestLateActions(t *testing.T) {
	m := untitledModel(t, "wip")
	m.Update(actionsMsg{root: m.ws, path: filepath.Join(m.ws, "a.go"), lang: "go", argv: []string{"gopls"}, acts: []lsp.Action{{Title: "Fix"}}})

	if m.modal != nil {
		t.Fatalf("another file's actions: %q", itemLabels(m.modal.items))
	}
}

func TestLateModal(t *testing.T) {
	m := testModelSized(t, 120, 30)
	asked := newPrompt("Save as", "typed", nil)
	m.modal = asked

	m.Update(modalMsg{newDialog("the history")})

	if m.modal != asked {
		t.Fatal("the box typed in gave way")
	}
}

func TestLateLink(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.Update(indexMsg{ws: "/elsewhere", files: []string{"a/x.go", "b/x.go"}, query: "x.go"})

	if m.modal != nil {
		t.Fatal("quick open lists the files of the worktree left")
	}

	_ = m.openQuick(qoFiles)
	q := m.modal
	rows := q.size()

	m.Update(indexMsg{ws: m.ws, files: []string{"a/x.go", "b/x.go"}, query: "x.go"})

	if m.modal == q && rows == q.size() {
		t.Fatal("a link of this worktree opens no candidates")
	}
}

// TestMenuOfGoneSession: a session's menu acts on that session, not on the one
// that came in front as it ended.
func TestMenuOfGoneSession(t *testing.T) {
	m := testModelSized(t, 120, 30)
	first, next := agentIn(m.ws, "a1", "idle"), agentIn(m.ws, "a2", "idle")
	m.Update(sessionsMsg{first, next})
	m.Update(focusSessionMsg("a2"))
	m.Update(focusSessionMsg("a1"))

	_ = m.sessionTitleMenu()
	md := m.modal
	m.modal = nil

	m.Update(sessionsMsg{next})
	_ = pickItem(t, m, md, "Close")

	if m.sess != "a2" {
		t.Fatalf("closed the session in its place: %q in front", m.sess)
	}
}

func TestMenuOfGoneShell(t *testing.T) {
	m := panelModel(t)
	gone := m.tv.id
	_ = m.panelMenu()
	md := m.modal
	m.modal = nil

	m.Update(sessionsMsg(slices.DeleteFunc(slices.Clone(m.sessions), func(s proto.Session) bool { return s.ID == gone })))
	m.inputs = make(chan proto.InputParams, 8) // no reader: what is sent stays to be seen

	if m.tv.id == "" || m.tv.id == gone {
		t.Fatalf("no shell took its place: %q", m.tv.id)
	}

	_ = pickItem(t, m, md, "Clear")

	if in := <-m.inputs; in.ID != gone {
		t.Fatalf("cleared %q", in.ID)
	}

	if _ = pickItem(t, m, md, "Kill Terminal"); m.modal != nil {
		t.Fatal("asks to kill the shell in its place")
	}
}

func TestPinMenuPinnedMeanwhile(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.side, m.focus = viewAgents, onSide
	m.ag.l.sel = 0
	items := m.ag.items(m)

	_ = m.togglePin(m.ws)
	_ = pickItem(t, m, &modal{items: items}, "Pin")

	if !m.pinned(m.ws, m.leads()) {
		t.Fatal("Pin Project unpinned it")
	}
}

func TestMachineMenuOfGoneProject(t *testing.T) {
	m := machinesModel(t)
	m.mp.sel = "p:" + m.wss[1].Path
	i := slices.IndexFunc(m.machines(), func(mc machine) bool { return mc.host == "box" })
	md := &modal{items: m.moreItems(m.machines()[i])}

	m.mp.sel = "m:box" // as rows leaves it once the project is gone

	if _ = pickItem(t, m, md, "New Session"); m.modal != nil {
		t.Fatalf("a session in another project: %q", m.modal.note)
	}
}

// TestFocusNewSession: focus names a session made since the last list, which
// is read first; one that never shows up leaves the keyboard where it was.
func TestFocusNewSession(t *testing.T) {
	fakeDaemon(t, func(string, string) proto.Response {
		return proto.Response{Result: []byte(`[{"id":"n1","agent":"shell","status":"idle"}]`)}
	})

	m := testModelSized(t, 120, 30)
	m.focus = onSide
	m.Update(focusSessionMsg("nobody"))

	if m.focus != onSide {
		t.Fatal("a session there is none of took the keyboard")
	}

	focus := m.onEvent(proto.Event{Kind: "focus", Data: []byte(`{"session":"n1"}`)})
	if batch, ok := focus().(tea.BatchMsg); ok { // a batch runs in any order: the last first here
		slices.Reverse(batch)

		focus = tea.Batch(batch...)
	}

	fireAll(m, focus)

	if m.sess != "n1" {
		t.Fatalf("in front %q, not the session made", m.sess)
	}
}
