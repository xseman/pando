package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
)

// mustHook makes script the repository's hook of that name.
func mustHook(t *testing.T, root, name, script string) {
	t.Helper()

	path := filepath.Join(root, ".git", "hooks", name)
	mustWrite(t, path, "#!/bin/sh\n"+script)

	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// hookModel is a model over a real repository with a.txt staged and a
// message typed.
func hookModel(t *testing.T) *Model {
	t.Helper()

	m := testModelSized(t, 120, 40)
	mustGit(t, m.ws, "init", "-q", "-b", "main")
	mustGit(t, m.ws, "config", "user.email", "t@t")
	mustGit(t, m.ws, "config", "user.name", "t")
	mustWrite(t, filepath.Join(m.ws, "a.txt"), "a\n")
	mustGit(t, m.ws, "add", "a.txt")

	st, err := git.Stat(m.ws)
	if err != nil {
		t.Fatal(err)
	}

	m.scm.onGit(m, gitMsg{ws: m.ws, repos: []string{m.ws}, status: map[string]git.Status{m.ws: st}})
	press(m, "ctrl+shift+g")
	m.scm.input.SetValue("feat: add a")

	return m
}

// A commit its hook stops opens all the hook printed, says nothing was
// committed, and leaves the message in the box; esc closes the window, the
// palette and the status bar's error open it again.
func TestHookFailureWindow(t *testing.T) {
	m := hookModel(t)
	mustHook(t, m.ws, "pre-commit", "printf '\\033[31mrunning lint\\033[0m\\n'\necho 'a.txt:1: bad' >&2\nexit 3\n")

	fire(m, m.scm.commit(m))

	out := checkWidths(t, m)
	for _, want := range []string{
		"Commit failed", "The pre-commit hook ended with exit 3. Nothing was committed, your message is kept.",
		"running lint", "a.txt:1: bad", "y copy   esc close",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the window lacks %q:\n%s", want, out)
		}
	}

	if _, err := git.Run(m.ws, "rev-parse", "--verify", "-q", "HEAD"); err == nil {
		t.Fatal("the hook let the commit through")
	}

	if m.modal.copies != "running lint\na.txt:1: bad" {
		t.Fatalf("y copies %q", m.modal.copies)
	}

	press(m, "esc")

	if m.modal != nil || m.scm.input.Value() != "feat: add a" {
		t.Fatalf("after esc: %+v, message %q", m.modal, m.scm.input.Value())
	}

	runCommand(t, m, "view.showLastError")

	if m.modal == nil || m.modal.title != "Commit failed" {
		t.Fatalf("Show Last Error: %+v", m.modal)
	}

	m.modal = nil

	s, _ := m.statusLine(m.w)
	before, _, ok := strings.Cut(ansi.Strip(s), "running lint")

	if !ok {
		t.Fatalf("status bar %q", ansi.Strip(s))
	}

	m.statusMouse(ansi.StringWidth(before) + 1)

	if m.modal == nil || m.modal.title != "Commit failed" {
		t.Fatalf("a click on the error: %+v", m.modal)
	}
}

// TestCommitPush commits and pushes for real: a branch without an upstream is
// published to the only remote, the next commit goes on top of what someone
// else pushed meanwhile, and one that conflicts with it stays made, its rebase
// left to finish in Changes.
func TestCommitPush(t *testing.T) {
	m := hookModel(t)
	root, dir := m.ws, t.TempDir()
	bare, other := filepath.Join(dir, "o.git"), filepath.Join(dir, "other")
	mustGit(t, root, "init", "-q", "--bare", "-b", "main", bare)
	mustGit(t, root, "remote", "add", "origin", bare)

	push := func(file, text, msg string) {
		mustWrite(t, filepath.Join(root, file), text)
		mustGit(t, root, "add", file)

		m.modal, m.gitBusy = nil, false
		fireAll(m, m.refreshGit())
		m.scm.input.SetValue(msg)
		fireAll(m, m.scm.commitWith(false, true))
	}
	theirs := func(file, text string) {
		mustGit(t, other, "pull", "-q")
		mustWrite(t, filepath.Join(other, file), text)
		mustGit(t, other, "add", file)
		mustGit(t, other, "-c", "user.email=o@o", "-c", "user.name=o", "commit", "-q", "-m", "theirs: "+file)
		mustGit(t, other, "push", "-q")
	}
	log := func() string {
		out, err := git.Run(bare, "log", "--format=%s", "main")
		if err != nil {
			t.Fatal(err)
		}

		return strings.ReplaceAll(strings.TrimSpace(out), "\n", ", ")
	}

	push("a.txt", "a\n", "one")

	if m.modal != nil || m.msg != "committed and published to origin" || log() != "one" || m.scm.input.Value() != "" {
		t.Fatalf("the first push: %q, remote %q", m.msg, log())
	}

	mustGit(t, root, "clone", "-q", bare, other)
	theirs("b.txt", "b\n")
	push("a.txt", "a2\n", "two")

	if m.modal != nil || m.msg != "committed and pushed" || log() != "two, theirs: b.txt, one" {
		t.Fatalf("over their commit: %q, remote %q", m.msg, log())
	}

	// Uncommitted lines that meet theirs come back as a conflict, with git's
	// word that all went well.
	theirs("b.txt", "b2\n")
	mustWrite(t, filepath.Join(root, "b.txt"), "mine\n")
	fireAll(m, m.scm.sync(m))

	if !strings.Contains(m.msg, "git stash still has them") {
		t.Fatalf("uncommitted lines in conflict: %q", m.msg)
	}

	mustGit(t, root, "checkout", "-q", "HEAD", "--", "b.txt")
	mustGit(t, root, "stash", "drop", "-q")

	theirs("a.txt", "a3\n")
	push("a.txt", "a4\n", "three")

	if out := checkWidths(t, m); m.modal == nil || !strings.Contains(out, "The commit was made.") {
		t.Fatalf("a conflict with theirs: %q\n%s", m.msg, out)
	}

	if st, err := git.Stat(root); err != nil || st.Op != "rebase" || len(st.Conflicts) != 1 {
		t.Fatalf("after the conflict: %+v %v", st, err)
	}

	if log() != "theirs: a.txt, theirs: b.txt, two, theirs: b.txt, one" {
		t.Fatalf("the remote after the conflict: %q", log())
	}
}

// An error of one line stays in the status bar, and none opens over a box
// the user is in.
func TestFailureStaysInStatusBar(t *testing.T) {
	m := testModel(t)
	long := &git.Error{Args: []string{"push"}, Stderr: "remote: no\nerror: failed to push some refs", Code: 1}

	m.Update(scmMsg{root: m.ws, err: &git.Error{Args: []string{"switch", "x"}, Stderr: "fatal: invalid reference: x", Code: 128}})

	if m.modal != nil || m.msg != "fatal: invalid reference: x" {
		t.Fatalf("one line: %+v, status bar %q", m.modal, m.msg)
	}

	open := newPrompt("New branch name", "", nil)
	m.modal = open
	m.Update(scmMsg{root: m.ws, err: long})

	if m.modal != open || m.failed.title != "Push failed" {
		t.Fatalf("over an open box: %+v, kept %+v", m.modal, m.failed)
	}

	m.modal = nil
	m.Update(scmMsg{root: m.ws, err: long, clear: true})

	if out := checkWidths(t, m); !strings.Contains(out, "The command ended with exit 1. The commit was made.") {
		t.Fatalf("a push after its commit:\n%s", out)
	}

	m.modal = nil
	m.flash("background\nerror", true)

	if m.modal != nil {
		t.Fatalf("a flash opened %+v", m.modal)
	}
}

// Output longer than the screen scrolls, a line wider than it wraps, and a
// line written over shows what it ended as.
func TestFailureWindowScrolls(t *testing.T) {
	m := testModelSized(t, 60, 20)
	wide := strings.Repeat("w", 80)
	m.failed = &failure{title: "Push failed", out: "10%\r100%\r\n\ttab\n" + wide + strings.Repeat("\nline", 40) + "\nlast"}
	m.showFailure()

	if out := checkWidths(t, m); !strings.Contains(out, "   100%") || strings.Contains(out, "10%\r") || strings.Count(out, "w") < len(wide) || strings.Contains(out, "last") {
		t.Fatalf("the top:\n%s", out)
	}

	press(m, "end")

	if out := checkWidths(t, m); !strings.Contains(out, "last") {
		t.Fatalf("the end:\n%s", out)
	}
}

// A language server that dies says its last stderr lines, in the window and
// not in the status bar; it does not open by itself.
func TestServerLastWords(t *testing.T) {
	m, _ := serverModel(t, "a.go", "package a\n\nfunc B() { A(1, 2) }\n")
	t.Setenv(fakeLSPEnv, "die")
	m.pv.gotoLine(m, 2, 11)

	_, cmd := m.Update(keyMsg("ctrl+k"))

	for _, msg := range runAll(cmd) {
		_, next := m.Update(msg)
		fireAll(m, next)
	}

	if m.modal != nil {
		t.Fatalf("a server's error opened %+v", m.modal)
	}

	fireCommand(t, m, "view.showLastError")

	if out := checkWidths(t, m); !strings.Contains(out, "language server stopped") || !strings.Contains(out, "cannot find the config") {
		t.Fatalf("the server's last words:\n%s", out)
	}
}

func TestShowLastErrorWithNone(t *testing.T) {
	m := testModel(t)
	fire(m, m.showFailure())

	if m.modal != nil || m.msg != "no error so far" {
		t.Fatalf("%+v, status bar %q", m.modal, m.msg)
	}

	m.gitFailed(errors.New("not git's"), "")

	if m.modal != nil || m.failed.out != "not git's" {
		t.Fatalf("%+v, kept %+v", m.modal, m.failed)
	}
}
