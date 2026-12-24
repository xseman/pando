package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
)

// commitModel is a model on a repository of its own with one commit on main,
// Source Control in front.
func commitModel(t *testing.T) *Model {
	t.Helper()

	m := testModelSized(t, 120, 40)
	mustGit(t, m.ws, "init", "-q", "-b", "main")
	mustGit(t, m.ws, "config", "user.email", "t@t")
	mustGit(t, m.ws, "config", "user.name", "t")
	mustGit(t, m.ws, "add", ".")
	mustGit(t, m.ws, "commit", "-q", "-m", "feat: init")
	m.scm.onGit(m, gitMsg{ws: m.ws, repos: []string{m.ws}, status: map[string]git.Status{m.ws: {Branch: "main"}}})
	press(m, "ctrl+shift+g")

	return m
}

// TestCommitPicker lists the commits with H, opens one's diff with ⏎ in the
// transient tab, and opens again on the commit shown. On the main branch no
// row stands for the branch.
func TestCommitPicker(t *testing.T) {
	m := commitModel(t)
	root := m.scm.root()
	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "feat: two")

	fire(m, m.scm.key(m, keyMsg("H")))

	if m.modal == nil || len(m.modal.disp) != 2 || !strings.HasSuffix(m.modal.disp[0].label, "feat: two") {
		t.Fatalf("commits: %+v", m.modal)
	}

	press(m, "down")

	want, _, _ := strings.Cut(m.modal.disp[1].label, " ")

	press(m, "enter")

	if m.pv.kind != pvShow || m.pv.rev != want || !m.pv.transient {
		t.Fatalf("⏎ opens %q %q, want commit %s", m.pv.kind, m.pv.rev, want)
	}

	if m.focus != onMain {
		t.Fatal("⏎ goes into the diff")
	}

	fire(m, m.pv.key(m, keyMsg("H"))) // and on from it to the next

	if m.modal.l.sel != 1 {
		t.Fatalf("opens on row %d, want the commit shown", m.modal.l.sel)
	}

	press(m, "t", "w", "o")

	if len(m.modal.disp) != 1 || !strings.HasSuffix(m.modal.disp[0].label, "feat: two") {
		t.Fatalf("typing filters: %+v", m.modal.disp)
	}
}

// TestCommitPickerBranch puts the whole branch over its commits and the main
// branch's under its name; ⏎ on it opens one diff of all of them, without
// what is not committed.
func TestCommitPickerBranch(t *testing.T) {
	m := commitModel(t)
	root := m.scm.root()
	wt := root + "-feat"
	mustGit(t, root, "worktree", "add", "-q", "-b", "feat", wt)

	for _, f := range []string{"one", "two"} {
		mustWrite(t, wt+"/"+f+".txt", f+"\n")
		mustGit(t, wt, "add", ".")
		mustGit(t, wt, "commit", "-q", "-m", "feat: "+f)
	}

	mustWrite(t, wt+"/one.txt", "not committed\n")

	m.ws, m.scm.repos, m.scm.repo = wt, []string{wt}, 0

	fire(m, m.scm.commitPicker(m))

	out := ansi.Strip(checkWidths(t, m))
	at := 0

	for _, want := range []string{"Everything since main   2 commits  2 files  +2 −0", "feat: two", "feat: one", "main", "⏎ diff   alt+⏎ copy hash   esc close"} {
		i := strings.Index(out[at:], want)
		if i < 0 {
			t.Fatalf("no %q in order in\n%s", want, out)
		}

		at += i
	}

	fireAll(m, m.modal.key(m, keyMsg("enter")))

	if name, _ := m.pv.label(m.ws); name != "Everything since main" {
		t.Fatalf("the tab is %q", name)
	}

	if !strings.Contains(m.pv.raw, "+one") || !strings.Contains(m.pv.raw, "+two") || strings.Contains(m.pv.raw, "not committed") {
		t.Fatalf("the branch's diff:\n%s\n%s", m.pv.err, m.pv.raw)
	}

	fire(m, m.scm.commitPicker(m))

	if m.modal.l.sel != 0 {
		t.Fatalf("opens on row %d, want the branch shown", m.modal.l.sel)
	}
}
