package git

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// TestMain keeps the person's git config out of the tests: a global
// merge.log or commit.gpgsign would change what the commands write.
func TestMain(m *testing.M) {
	_ = os.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	_ = os.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	os.Exit(m.Run())
}

func TestParseStatus(t *testing.T) {
	raw := "## main...origin/main [ahead 2, behind 1]\x00" +
		"M  staged.go\x00" +
		" M changed.go\x00" +
		"MM both.go\x00" +
		"R  new.go\x00old.go\x00" +
		"?? untracked.txt\x00" +
		"UU conflict.go\x00" +
		" D gone.go\x00"

	s := parseStatus(raw)
	if s.Branch != "main" || s.Upstream != "origin/main" || s.Ahead != 2 || s.Behind != 1 {
		t.Fatalf("branch: %+v", s)
	}

	want := []Entry{{Path: "staged.go", Letter: 'M', Staged: true}, {Path: "both.go", Letter: 'M', Staged: true}, {Path: "new.go", Orig: "old.go", Letter: 'R', Staged: true}}
	if len(s.Staged) != len(want) {
		t.Fatalf("staged: %+v", s.Staged)
	}

	for i := range want {
		if s.Staged[i] != want[i] {
			t.Errorf("staged[%d] = %+v, want %+v", i, s.Staged[i], want[i])
		}
	}

	var letters strings.Builder
	for _, e := range s.Changes {
		letters.WriteByte(e.Letter)
	}

	if letters.String() != "MMUD" {
		t.Errorf("changes letters = %q (%+v)", letters.String(), s.Changes)
	}

	if len(s.Conflicts) != 1 || s.Conflicts[0] != (Entry{Path: "conflict.go", Letter: '!', XY: "UU"}) {
		t.Errorf("conflicts = %+v", s.Conflicts)
	}

	want = []Entry{{Path: "new.go", Orig: "src/old.go", Letter: 'R'}, {Path: "z", Letter: 'M'}}
	if s := parseStatus(" R new.go\x00src/old.go\x00 M z\x00"); len(s.Staged) != 0 || !slices.Equal(s.Changes, want) {
		t.Errorf("renamed in the working tree alone: %+v", s)
	}

	if b := parseStatus("## No commits yet on dev\x00").Branch; b != "dev" {
		t.Errorf("unborn branch = %q", b)
	}
}

// repo makes an empty repository with an identity, or fails the test.
func repo(tb testing.TB) string {
	tb.Helper()

	dir := tb.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"config", "user.email", "t@t"}, {"config", "user.name", "t"}} {
		mustGit(tb, dir, args...)
	}

	return dir
}

// mustMkdir creates a directory tree, or fails the test where it went wrong.
func mustMkdir(tb testing.TB, dir string) {
	tb.Helper()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		tb.Fatalf("mkdir %s: %v", dir, err)
	}
}

// mustWrite writes a file and the directories above it, or fails the test.
func mustWrite(tb testing.TB, path, content string) {
	tb.Helper()
	mustMkdir(tb, filepath.Dir(path))

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		tb.Fatalf("write %s: %v", path, err)
	}
}

// mustRead reads a file back, or fails the test; tests assert on the content.
func mustRead(tb testing.TB, path string) string {
	tb.Helper()

	b, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read %s: %v", path, err)
	}

	return string(b)
}

// mustGit runs a git command in root, or fails the test naming the command.
func mustGit(tb testing.TB, root string, args ...string) {
	tb.Helper()

	if _, err := Run(root, args...); err != nil {
		tb.Fatalf("git %s: %v", strings.Join(args, " "), err)
	}
}

// must fails the test naming op when a call it is not testing returns an error.
func must(tb testing.TB, op string, err error) {
	tb.Helper()

	if err != nil {
		tb.Fatalf("%s: %v", op, err)
	}
}

func TestWorkflow(t *testing.T) {
	root := repo(t)

	mustWrite(t, filepath.Join(root, "a", "b.txt"), "hi\n")
	mustWrite(t, filepath.Join(root, ".gitignore"), "build/\n*.log\n")
	mustWrite(t, filepath.Join(root, "build", "x"), "x")
	mustWrite(t, filepath.Join(root, "logs", "a.log"), "x")

	st, err := Stat(root)
	must(t, "stat before stage", err)

	if len(st.Changes) != 2 || len(st.Staged) != 0 {
		t.Fatalf("before stage: %+v", st)
	}

	deco := Decorations(root, st)
	if deco[filepath.Join(root, "a")] != '*' || deco[filepath.Join(root, "a", "b.txt")] != 'U' || deco[filepath.Join(root, "build")] != 'I' {
		t.Errorf("decorations: %v", deco)
	}

	// What a pattern names is dimmed, as in VS Code: logs/a.log under *.log,
	// not the folder it leaves holding nothing else.
	if deco[filepath.Join(root, "logs", "a.log")] != 'I' || deco[filepath.Join(root, "logs")] == 'I' {
		t.Errorf("an ignored file in a folder no pattern names: %v", deco)
	}

	if d, _ := Diff(root, st.Changes[0], false); d == "" {
		t.Error("untracked diff empty")
	}

	// Unstage on an unborn HEAD must not fail.
	must(t, "stage all", StageAll(root))

	if err := Unstage(root, Entry{Path: "a/b.txt"}); err != nil {
		t.Fatalf("unstage on unborn HEAD: %v", err)
	}

	st, _ = Stat(root)
	if len(st.Staged) != 1 { // .gitignore stays staged
		t.Fatalf("after unstage: %+v", st)
	}

	must(t, "stage all", StageAll(root))
	must(t, "commit init", Commit(root, "init"))
	mustWrite(t, filepath.Join(root, "a", "b.txt"), "changed\n")

	st, _ = Stat(root)
	if len(st.Changes) != 1 || st.Changes[0].Letter != 'M' {
		t.Fatalf("modified: %+v", st)
	}

	must(t, "discard b.txt", Discard(root, st.Changes[0]))

	if st, _ = Stat(root); len(st.Changes) != 0 {
		t.Fatalf("after discard: %+v", st)
	}

	if l, err := ReadLog(root); err != nil || len(l.Rest) != 1 {
		t.Errorf("commits: %+v, %v", l, err)
	}

	if files := ListFiles(root, 100); len(files) != 2 {
		t.Errorf("ListFiles = %v", files)
	}

	// Worktrees + discovery of a nested child repo.
	wt := filepath.Join(t.TempDir(), "feat")
	must(t, "add worktree feat", AddWorktree(root, wt, "feat"))

	wts, err := Worktrees(root)
	if err != nil || len(wts) != 2 || wts[1].Branch != "feat" {
		t.Fatalf("worktrees: %+v %v", wts, err)
	}

	mustGit(t, root, "worktree", "lock", "--reason", "claude session x (pid 1 start 2)", wt)

	if wts, _ = Worktrees(root); !wts[1].Locked || wts[1].Lock != "claude session x (pid 1 start 2)" || wts[0].Locked {
		t.Fatalf("locked worktree: %+v", wts)
	}

	if RemoveWorktree(root, wt) == nil {
		t.Fatal("git removed a locked worktree")
	}

	must(t, "unlock worktree", UnlockWorktree(root, wt))

	if err := RemoveWorktree(root, wt); err != nil {
		t.Fatalf("remove worktree: %v", err)
	}

	mustGit(t, root, "init", "-q", "libs/child")
	mustMkdir(t, filepath.Join(root, "tools", ".git")) // no repository: it resolves to root, once

	if got := Discover(root); len(got) != 2 {
		t.Errorf("Discover = %v", got)
	}
}

// TestUnstageUnborn takes a file edited since it was staged out of the index
// of a repository with no commit, which git refuses unforced.
func TestUnstageUnborn(t *testing.T) {
	root := repo(t)
	path := filepath.Join(root, "f")

	for _, unstage := range []func() error{
		func() error { return Unstage(root, Entry{Path: "f", Letter: 'A', Staged: true}) },
		func() error { return UnstageAll(root) },
	} {
		mustWrite(t, path, "1\n")
		mustGit(t, root, "add", "f")
		mustWrite(t, path, "2\n")
		must(t, "unstage", unstage())

		if st, _ := Stat(root); len(st.Staged) != 0 || mustRead(t, path) != "2\n" {
			t.Fatalf("still staged, or the file changed: %+v", st)
		}
	}
}

func TestSectionOperations(t *testing.T) {
	root := repo(t)
	mustWrite(t, filepath.Join(root, "t.txt"), "v1\n")
	must(t, "stage all", StageAll(root))
	must(t, "commit init", Commit(root, "init"))
	mustWrite(t, filepath.Join(root, "t.txt"), "v2\n")
	mustWrite(t, filepath.Join(root, "u1.txt"), "u\n")
	mustWrite(t, filepath.Join(root, "u2.txt"), "u\n")
	must(t, "stage a file", StageFiles(root, []string{"t.txt"}))

	if st, _ := Stat(root); len(st.Staged) != 1 || len(st.Changes) != 2 {
		t.Fatalf("stage one file only: %+v", st)
	}

	must(t, "stage untracked files", StageFiles(root, []string{"u1.txt", "u2.txt"}))

	if st, _ := Stat(root); len(st.Staged) != 3 || len(st.Changes) != 0 {
		t.Fatalf("stage untracked files: %+v", st)
	}

	must(t, "unstage all", UnstageAll(root))
	must(t, "discard tracked", DiscardTracked(root))

	if st, _ := Stat(root); len(st.Changes) != 2 || st.Changes[0].Letter != 'U' {
		t.Fatalf("discard tracked keeps untracked files: %+v", st)
	}

	outside := filepath.Join(filepath.Dir(root), "outside.txt")
	mustWrite(t, outside, "keep\n")

	if err := DeleteUntracked(root, []string{"../outside.txt"}); err == nil || mustRead(t, outside) != "keep\n" {
		t.Fatalf("a path out of the repository is refused: %v", err)
	}

	must(t, "delete untracked", DeleteUntracked(root, []string{"u1.txt", "u2.txt"}))

	if st, _ := Stat(root); len(st.Changes) != 0 {
		t.Fatalf("delete untracked: %+v", st)
	}
}

func TestMergeConflict(t *testing.T) {
	root := repo(t)
	mustWrite(t, filepath.Join(root, "a.txt"), "base\n")
	mustWrite(t, filepath.Join(root, "gone.txt"), "base\n")

	for _, args := range [][]string{{"add", "-A"}, {"commit", "-q", "-m", "init"}, {"switch", "-q", "-c", "feat"}} {
		mustGit(t, root, args...)
	}

	mustWrite(t, filepath.Join(root, "a.txt"), "theirs\n")

	for _, args := range [][]string{{"rm", "-q", "gone.txt"}, {"commit", "-q", "-am", "feat"}, {"switch", "-q", "main"}} {
		mustGit(t, root, args...)
	}

	mustWrite(t, filepath.Join(root, "a.txt"), "ours\n")
	mustWrite(t, filepath.Join(root, "gone.txt"), "ours\n")
	mustGit(t, root, "commit", "-q", "-am", "main")

	if st, _ := Stat(root); st.Op != "" {
		t.Fatalf("op before merge = %q", st.Op)
	}

	if err := Merge(root, "feat"); !errors.Is(err, errConflict) {
		t.Fatalf("merge should conflict: %v", err)
	}

	st, err := Stat(root)
	must(t, "stat during merge", err)

	if st.Op != "merge" || len(st.Conflicts) != 2 || len(st.Changes) != 0 || len(st.Staged) != 0 {
		t.Fatalf("conflicted status: %+v", st)
	}

	// The message git prepared, "# Conflicts:" and the rest of its comments gone.
	if st.MergeMsg != "Merge branch 'feat'" {
		t.Fatalf("merge message = %q", st.MergeMsg)
	}

	if st.Conflicts[0] != (Entry{Path: "a.txt", Letter: '!', XY: "UU"}) || st.Conflicts[1] != (Entry{Path: "gone.txt", Letter: '!', XY: "UD"}) {
		t.Fatalf("conflicts: %+v", st.Conflicts)
	}

	if !HasConflictMarkers(root, "a.txt") || HasConflictMarkers(root, "gone.txt") || HasConflictMarkers(root, "missing.txt") {
		t.Fatal("conflict markers")
	}

	if d, err := Diff(root, st.Conflicts[0], false); err != nil || !strings.Contains(d, "+<<<<<<<") || strings.Contains(d, "++<<<<<<<") {
		t.Fatalf("diff --ours: %v\n%s", err, d)
	}

	if deco := Decorations(root, st); deco[filepath.Join(root, "a.txt")] != '!' {
		t.Fatalf("decorations: %v", deco)
	}

	mustWrite(t, filepath.Join(root, "a.txt"), "resolved\n")

	if HasConflictMarkers(root, "a.txt") {
		t.Fatal("markers after resolving")
	}

	must(t, "stage resolved a.txt", Stage(root, st.Conflicts[0]))
	must(t, "remove gone.txt", Remove(root, st.Conflicts[1]))

	if st, _ = Stat(root); len(st.Conflicts) != 0 || len(st.Staged) != 2 || st.Op != "merge" {
		t.Fatalf("after resolving: %+v", st)
	}

	// An empty message box commits git's own message, as VS Code's does.
	must(t, "continue merge", Continue(root, st.Op, ""))

	if st, _ = Stat(root); st.Op != "" || st.MergeMsg != "" || len(st.Staged)+len(st.Changes) != 0 {
		t.Fatalf("after continue: %+v", st)
	}

	if out, _ := Run(root, "log", "-1", "--format=%B"); strings.TrimSpace(out) != "Merge branch 'feat'" {
		t.Fatalf("merge commit: %q", out)
	}
}

// TestFullDiff checks full carries the whole file into a file's diffs, and
// that without it a line far from the change stays out.
func TestFullDiff(t *testing.T) {
	root := repo(t)
	f := filepath.Join(root, "f.txt")
	lines := strings.Repeat("same\n", 20)
	mustWrite(t, f, "first\n"+lines)
	mustGit(t, root, "add", ".")
	mustGit(t, root, "commit", "-qm", "one")
	mustWrite(t, f, "first\n"+lines+"last\n")
	mustGit(t, root, "commit", "-qam", "two")
	mustWrite(t, f, "first\n"+lines+"last\nmore\n")

	revs, err := Revisions(root, "f.txt")
	if err != nil || len(revs) != 3 {
		t.Fatalf("revisions: %v %+v", err, revs)
	}

	for name, diff := range map[string]func(bool) (string, error){
		"Diff":         func(full bool) (string, error) { return Diff(root, Entry{Path: "f.txt"}, full) },
		"RevisionDiff": func(full bool) (string, error) { return RevisionDiff(root, revs[1], full) },
	} {
		for _, full := range []bool{false, true} {
			d, err := diff(full)
			if err != nil || strings.Contains(d, "\n first\n") != full {
				t.Errorf("%s full=%v: %v %q", name, full, err, d)
			}
		}
	}
}

func TestForks(t *testing.T) {
	root := repo(t)
	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "init")

	dir := func(b string) string { return filepath.Join(filepath.Dir(root), filepath.Base(root)+"-"+b) }
	add := func(from, b string, start ...string) {
		mustGit(t, from, append([]string{"worktree", "add", "-q", "-b", b, dir(b)}, start...)...)
	}

	add(root, "a")
	mustGit(t, dir("a"), "commit", "-q", "--allow-empty", "-m", "a1")
	add(dir("a"), "b") // from HEAD in a: found by the commit it was made at
	add(root, "c", "a")
	mustGit(t, dir("b"), "commit", "-q", "--allow-empty", "-m", "b1")
	add(dir("b"), "f")
	add(dir("a"), "d")                                                // made at a1 like b and c, after f, which holds a1: a's, not theirs
	mustGit(t, dir("a"), "commit", "-q", "--allow-empty", "-m", "a2") // a moving on keeps its children
	mustGit(t, dir("b"), "rebase", "-q", "a")
	add(dir("a"), "g") // made at a2, which b holds since its rebase: a's, as b never stood there
	add(root, "e")
	mustGit(t, dir("e"), "merge", "-q", "--ff-only", "a")
	add(dir("a"), "h") // made at a2, where e came after a, by a fast-forward: a's

	got := Forks(root, "main", []string{"e", "a", "b", "c", "d", "f", "g", "h"})

	want := map[string]string{"b": "a", "c": "a", "d": "a", "f": "b", "g": "a", "h": "a"}
	if !maps.Equal(got, want) {
		t.Errorf("Forks = %v, want %v", got, want)
	}

	if got := Forks(root, "main", []string{"b", "e"}); len(got) != 0 {
		t.Errorf("Forks without b's parent listed = %v, want none", got)
	}
}

// TestForksMainBehindItsRemote keeps a branch made from the remote's main,
// ahead of the local one, off a branch rebased onto it: both are on main.
func TestForksMainBehindItsRemote(t *testing.T) {
	root := repo(t)
	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "init")
	mustGit(t, root, "branch", "fetched")
	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "o1")

	tip, err := Run(root, "rev-parse", "HEAD")
	must(t, "rev-parse", err)
	mustGit(t, root, "update-ref", "refs/remotes/origin/main", strings.TrimSpace(tip))
	mustGit(t, root, "reset", "-q", "--hard", "fetched")

	a, b := root+"-a", root+"-b"
	mustGit(t, root, "worktree", "add", "-q", "-b", "a", a)
	mustGit(t, a, "commit", "-q", "--allow-empty", "-m", "a1")
	mustGit(t, a, "rebase", "-q", "origin/main")
	mustGit(t, root, "worktree", "add", "-q", "-b", "b", b, "origin/main")

	if got := Forks(root, "main", []string{"a", "b"}); len(got) != 0 {
		t.Errorf("Forks = %v, want none", got)
	}
}

// TestReadLog tells a branch's own commits from the main branch's: made from
// the remote's main ahead of a stale local one, it does not count the
// remote's commits. The project's own checkout may hold the branch where a
// remote names the main one.
func TestReadLog(t *testing.T) {
	root := repo(t)
	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "init")
	mustGit(t, root, "branch", "stale")
	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "o1")

	subjects := func(cs []LogCommit) string {
		var out []string
		for _, c := range cs {
			out = append(out, c.Subject)
		}

		return strings.Join(out, " ")
	}
	check := func(what, own, rest, branch string, files, added, deleted int) Log {
		t.Helper()

		l, err := ReadLog(root)
		must(t, "log", err)

		if subjects(l.Own) != own || subjects(l.Rest) != rest || l.Main != branch || l.Files != files || l.Added != added || l.Deleted != deleted {
			t.Fatalf("%s: %+v", what, l)
		}

		return l
	}

	check("on the main branch", "", "o1 init", "", 0, 0, 0)

	mustGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	mustGit(t, root, "switch", "-q", "-c", "feat")
	mustGit(t, root, "branch", "-f", "main", "stale")
	mustWrite(t, filepath.Join(root, "a.txt"), "one\ntwo\n")
	mustWrite(t, filepath.Join(root, "b.bin"), "\x00")
	mustGit(t, root, "add", ".")
	mustGit(t, root, "commit", "-q", "-m", "f1")
	mustWrite(t, filepath.Join(root, "a.txt"), "one\n")
	mustGit(t, root, "commit", "-q", "-am", "f2")
	mustWrite(t, filepath.Join(root, "a.txt"), "not committed\n")

	check("no main branch known", "", "f2 f1 o1 init", "", 0, 0, 0)

	mustGit(t, root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")

	l := check("the remote's main ahead", "f2 f1", "o1 init", "main", 2, 1, 0)

	mustGit(t, root, "config", "diff.external", "false") // the patch is git's own, plain, whatever is configured
	mustGit(t, root, "config", "color.ui", "always")

	for _, full := range []bool{false, true} {
		out, err := Show(root, l.Range, full)
		if err != nil || !strings.Contains(out, "2 files changed") || !strings.Contains(out, "\n+one") || strings.Contains(out, "committed") {
			t.Fatalf("the branch's diff, full %v: %v\n%s", full, err, out)
		}
	}

	mustGit(t, root, "switch", "-qf", "--orphan", "pages")
	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "p1")
	check("nothing in common with it", "", "p1", "", 0, 0, 0)
}

func TestRandomBranch(t *testing.T) {
	root := repo(t)
	name := regexp.MustCompile(`^worktree/[a-z]+-[a-z]+-[0-9a-f]{4}$`)

	for range 50 {
		b := RandomBranch()
		if !name.MatchString(b) {
			t.Fatalf("RandomBranch() = %q", b)
		}

		if _, err := Run(root, "check-ref-format", "--branch", b); err != nil {
			t.Fatalf("%q is not a branch name: %v", b, err)
		}
	}
}

// TestRunSpeaksEnglish: git's messages are English whatever the locale.
func TestRunSpeaksEnglish(t *testing.T) {
	t.Setenv("LANGUAGE", "de")
	t.Setenv("LC_ALL", "de_DE.UTF-8")

	_, err := Run(repo(t), "branch", "-d", "nope")
	if err == nil || !strings.HasPrefix(err.Error(), "error: ") {
		t.Fatalf("git's error: %v", err)
	}
}

func TestSanitizeBranch(t *testing.T) {
	root := repo(t)

	for in, want := range map[string]string{
		"feat/login":        "feat/login",
		"  fix the login  ": "fix-the-login",
		"--x":               "x",
		"a..b~c^d:e":        "a-b-c-d-e",
		"what? *now* [1]":   "what---now---1-",
		"x@{1}\\y.lock":     "x-1}-y-",
		".hidden/.dot/":     "hidden-dot-",
		"end.":              "end-",
	} {
		got := SanitizeBranch(in)
		if got != want {
			t.Errorf("SanitizeBranch(%q) = %q, want %q", in, got, want)
		}

		if _, err := Run(root, "check-ref-format", "--branch", got); err != nil {
			t.Errorf("%q is not a branch name: %v", got, err)
		}
	}
}

// FuzzMergeMessage checks the cleanup is git's: every line that does not
// start with "#" is kept, in order, and nothing else; no blank edges. " #" is
// text to git, not a comment.
func FuzzMergeMessage(f *testing.F) {
	for _, s := range []string{
		"Merge branch 'develop' of gitlab.nike.sk:web/nike-web into feature/DEV-43231\n\n# Conflicts:\n#\tsrc/a.ts\n",
		"fix: x\n\nbody\r\n", "", "#", "\n\n", "# only\n# comments", "a\n#b\nc",
	} {
		f.Add(s)
	}

	lines := func(s string, comments bool) []string {
		var out []string

		for l := range strings.SplitSeq(s, "\n") {
			if !comments && strings.HasPrefix(l, "#") {
				continue
			}

			if l = strings.TrimSpace(l); l != "" {
				out = append(out, l)
			}
		}

		return out
	}

	f.Fuzz(func(t *testing.T, s string) {
		got := mergeMessage(s)
		if strings.TrimSpace(got) != got {
			t.Fatalf("mergeMessage(%q) = %q: blank edges", s, got)
		}

		if kept, want := lines(got, true), lines(s, false); !slices.Equal(kept, want) {
			t.Fatalf("mergeMessage(%q) = %q: lines %q, want %q", s, got, kept, want)
		}
	})
}

func TestApplyLines(t *testing.T) {
	root := repo(t)
	f := filepath.Join(root, "f.txt")
	mustWrite(t, f, "1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	mustWrite(t, filepath.Join(root, "g.txt"), "a\nb")
	must(t, "stage all", StageAll(root))
	must(t, "commit init", Commit(root, "init"))
	mustWrite(t, f, "1\nTWO\n3\n4\nFIVE\n6\n7\n8\nNINE\n")

	e := Entry{Path: "f.txt", Letter: 'M'}
	one := func(n int) map[int]bool { return map[int]bool{n: true} }

	if err := ApplyLines(root, e, StageLines, one(5), one(5)); err != nil {
		t.Fatalf("stage line 5: %v", err)
	}

	if got, _ := Run(root, "show", ":f.txt"); got != "1\n2\n3\n4\nFIVE\n6\n7\n8\n9\n" {
		t.Fatalf("stage line 5: index = %q", got)
	}

	if err := ApplyLines(root, e, RevertLines, one(9), one(9)); err != nil {
		t.Fatalf("revert line 9: %v", err)
	}

	if b, _ := os.ReadFile(f); string(b) != "1\nTWO\n3\n4\nFIVE\n6\n7\n8\n9\n" {
		t.Fatalf("revert line 9: file = %q", b)
	}

	if err := ApplyLines(root, Entry{Path: "f.txt", Letter: 'M', Staged: true}, UnstageLines, one(5), one(5)); err != nil {
		t.Fatalf("unstage line 5: %v", err)
	}

	if out, _ := Run(root, "diff", "--cached"); out != "" {
		t.Fatalf("unstage line 5 leaves %q", out)
	}

	// Files without a final newline keep it that way.
	mustWrite(t, filepath.Join(root, "g.txt"), "a\nB\nc")

	if err := ApplyLines(root, Entry{Path: "g.txt", Letter: 'M'}, StageLines, one(2), map[int]bool{2: true, 3: true}); err != nil {
		t.Fatalf("no newline at EOF: %v", err)
	}

	if got, _ := Run(root, "show", ":g.txt"); got != "a\nB\nc" {
		t.Fatalf("no newline at EOF: index = %q", got)
	}

	if err := ApplyLines(root, Entry{Path: "g.txt", Letter: 'M'}, StageLines, one(1), nil); err == nil {
		t.Fatal("a file without unstaged changes must fail")
	}
}

// TestRevertLinesOfSymlink refuses to revert lines of a symlink: written as
// text, the old target landed in the file the link points to.
func TestRevertLinesOfSymlink(t *testing.T) {
	root := repo(t)
	link, target := filepath.Join(root, "link"), filepath.Join(root, "b")
	mustWrite(t, target, "keep\n")
	must(t, "link to a", os.Symlink("a", link))
	must(t, "stage all", StageAll(root))
	must(t, "commit init", Commit(root, "init"))
	must(t, "remove the link", os.Remove(link))
	must(t, "link to b", os.Symlink("b", link))

	first := map[int]bool{1: true}
	err := ApplyLines(root, Entry{Path: "link", Letter: 'M'}, RevertLines, first, first)

	if got := mustRead(t, target); err == nil || got != "keep\n" {
		t.Fatalf("a changed link: %v, the file it points to reads %q", err, got)
	}

	must(t, "remove the link again", os.Remove(link))

	err = ApplyLines(root, Entry{Path: "link", Letter: 'D'}, RevertLines, first, nil)
	if _, gone := os.Lstat(link); err == nil || !os.IsNotExist(gone) {
		t.Fatalf("a deleted link: %v, a file in its place: %v", err, gone)
	}
}

// TestApplyLinesOfOddFiles stages and unstages every line of what is more than
// its lines: the index then holds what git's own command puts there.
func TestApplyLinesOfOddFiles(t *testing.T) {
	stage, unstage := []string{"add", "--"}, []string{"restore", "--staged", "--"}
	git := func(dir string, args ...string) func(root string) error {
		return func(root string) error {
			_, err := Run(filepath.Join(root, dir), args...)
			return err
		}
	}
	commit := git("mod", "commit", "-q", "--allow-empty", "-m", "two")
	write := func(root string) error { return os.WriteFile(filepath.Join(root, "new"), []byte("1\n2\n"), 0o600) }

	for _, c := range []struct {
		name  string
		path  string
		steps []func(root string) error
		e     Entry
		git   []string // the command that does the same with the whole file
	}{
		{"a submodule's commit", "mod", []func(string) error{commit}, Entry{Letter: 'M'}, stage},
		{"a staged submodule's commit", "mod", []func(string) error{commit, git("", "add", "mod")}, Entry{Letter: 'M', Staged: true}, unstage},
		{"a submodule removed", "mod", []func(string) error{git("", "rm", "-q", "--cached", "mod")}, Entry{Letter: 'D', Staged: true}, unstage},
		{"a symlink", "link", []func(string) error{
			func(root string) error { return os.Remove(filepath.Join(root, "link")) },
			// Longer than the old target: the index put back below is newer than
			// both links, so git misses a change of the same second and size.
			func(root string) error { return os.Symlink("somewhere else", filepath.Join(root, "link")) },
		}, Entry{Letter: 'M'}, stage},
		{"a deleted file", "run.sh", []func(string) error{
			func(root string) error { return os.Remove(filepath.Join(root, "run.sh")) },
		}, Entry{Letter: 'D'}, stage},
		{"a staged deletion", "run.sh", []func(string) error{git("", "rm", "-q", "run.sh")}, Entry{Letter: 'D', Staged: true}, unstage},
		{"a new file", "new", []func(string) error{write, git("", "add", "new")}, Entry{Letter: 'A', Staged: true}, unstage},
		{"a file to be added", "new", []func(string) error{write, git("", "add", "-N", "new")}, Entry{Letter: 'A'}, stage},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := oddRepo(t)
			for _, step := range c.steps {
				must(t, "change", step(root))
			}

			c.e.Path = c.path

			op := StageLines
			if c.e.Staged {
				op = UnstageLines
			}

			before, err := os.ReadFile(filepath.Join(root, ".git", "index"))
			must(t, "read the index", err)
			mustGit(t, root, append(c.git, c.path)...)
			want := stagedAs(t, root, c.path)
			must(t, "put the index back", os.WriteFile(filepath.Join(root, ".git", "index"), before, 0o600))

			first := map[int]bool{1: true}
			if err := ApplyLines(root, c.e, op, first, nil); c.path == "mod" && c.e.Letter == 'M' || c.path == "link" {
				if err == nil {
					t.Fatalf("one line of two: %q", stagedAs(t, root, c.path))
				}
			}

			must(t, "put the index back", os.WriteFile(filepath.Join(root, ".git", "index"), before, 0o600))

			both := map[int]bool{1: true, 2: true}
			must(t, "every line", ApplyLines(root, c.e, op, both, both))

			if got := stagedAs(t, root, c.path); got != want {
				t.Fatalf("staged %q, git %q", got, want)
			}
		})
	}
}

// oddRepo has committed a submodule, mod, a symlink, link, and an executable
// file of two lines, run.sh.
func oddRepo(t *testing.T) string {
	t.Helper()

	root := repo(t)
	mod := filepath.Join(root, "mod")
	mustMkdir(t, mod)
	mustGit(t, mod, "init", "-q")
	mustGit(t, mod, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "one")
	mustGit(t, mod, "config", "user.name", "t")
	mustGit(t, mod, "config", "user.email", "t@example.com")

	if err := os.Symlink("somewhere", filepath.Join(root, "link")); err != nil {
		t.Skip(err)
	}

	mustWrite(t, filepath.Join(root, "run.sh"), "#!/bin/sh\necho\n")
	must(t, "chmod", os.Chmod(filepath.Join(root, "run.sh"), 0o755))
	mustGit(t, root, "-c", "advice.addEmbeddedRepo=false", "add", ".")
	mustGit(t, root, "commit", "-qm", "odd")

	return root
}

// TestApplyLinesKeepsMode: some lines of an executable file taken back out of
// its staged deletion come back executable.
func TestApplyLinesKeepsMode(t *testing.T) {
	root := oddRepo(t)
	mustGit(t, root, "rm", "-q", "run.sh")

	must(t, "unstage line 1", ApplyLines(root, Entry{Path: "run.sh", Letter: 'D', Staged: true}, UnstageLines, map[int]bool{1: true}, nil))

	if got := stagedAs(t, root, "run.sh"); got != "100755 #!/bin/sh\n" {
		t.Fatalf("staged %q", got)
	}
}

// TestApplyLinesRefused leaves the index and the file alone where a diff's
// lines are not the staged file's: shown by a textconv, or two changes under
// one name.
func TestApplyLinesRefused(t *testing.T) {
	root := oddRepo(t)
	path := filepath.Join(root, "run.sh")
	mustWrite(t, filepath.Join(root, ".gitattributes"), "run.sh diff=up\n")
	mustGit(t, root, "config", "diff.up.textconv", "tr a-z A-Z <")
	mustWrite(t, path, "#!/bin/sh\nfalse\n")

	second := map[int]bool{2: true}

	for _, op := range []LineOp{StageLines, RevertLines} {
		if err := ApplyLines(root, Entry{Path: "run.sh", Letter: 'M'}, op, second, second); err == nil {
			t.Fatalf("lines a textconv made went to op %d", op)
		}
	}

	if got, disk := stagedAs(t, root, "run.sh"), mustRead(t, path); got != "100755 #!/bin/sh\necho\n" || disk != "#!/bin/sh\nfalse\n" {
		t.Fatalf("staged %q, on disk %q", got, disk)
	}

	link := filepath.Join(root, "link")
	must(t, "remove the link", os.Remove(link))
	mustWrite(t, link, "")

	if err := ApplyLines(root, Entry{Path: "link", Letter: 'T'}, StageLines, map[int]bool{1: true}, nil); err == nil {
		t.Fatalf("a link that became a file: staged %q", stagedAs(t, root, "link"))
	}
}

// TestApplyLinesConverted stages a line of a file in CRLF under core.autocrlf
// and one a clean filter changes as `git add` would: what the diff shows.
func TestApplyLinesConverted(t *testing.T) {
	root := repo(t)
	mustGit(t, root, "config", "core.autocrlf", "true")
	mustGit(t, root, "config", "filter.up.clean", "tr a-z A-Z")
	mustWrite(t, filepath.Join(root, ".gitattributes"), "up.txt filter=up\n")
	mustWrite(t, filepath.Join(root, "crlf.txt"), "1\r\n2\r\n3\r\n")
	mustWrite(t, filepath.Join(root, "up.txt"), "a\nb\nc\n")
	mustGit(t, root, "add", ".")
	mustWrite(t, filepath.Join(root, "crlf.txt"), "one\r\n2\r\nthree\r\n")
	mustWrite(t, filepath.Join(root, "up.txt"), "x\nb\nz\n")

	third := map[int]bool{3: true}
	for path, want := range map[string]string{"crlf.txt": "100644 1\n2\nthree\n", "up.txt": "100644 A\nB\nZ\n"} {
		must(t, path, ApplyLines(root, Entry{Path: path, Letter: 'M'}, StageLines, third, third))

		if got := stagedAs(t, root, path); got != want {
			t.Errorf("%s: staged %q, want %q", path, got, want)
		}
	}
}

// TestApplyLinesRename unstages a line of a renamed file: it stays renamed,
// the rest of its lines staged. By its new path alone git has it all added.
func TestApplyLinesRename(t *testing.T) {
	root := repo(t)
	mustWrite(t, filepath.Join(root, "old.txt"), "1\n2\n3\n4\n5\n6\n7\n8\n")
	mustGit(t, root, "add", ".")
	mustGit(t, root, "commit", "-qm", "old")
	mustGit(t, root, "mv", "old.txt", "new.txt")
	mustWrite(t, filepath.Join(root, "new.txt"), "1\nTWO\n3\n4\n5\n6\nSEVEN\n8\n")
	mustGit(t, root, "add", ".")

	st, err := Stat(root)
	must(t, "status", err)

	e := st.Staged[0]
	if out, _ := Diff(root, e, false); !strings.Contains(out, "rename from old.txt") || strings.Count(out, "\n+") != 3 {
		t.Fatalf("the rename's diff:\n%s", out)
	}

	seven := map[int]bool{7: true}
	must(t, "unstage line 7", ApplyLines(root, e, UnstageLines, seven, seven))

	if got, _ := Run(root, "status", "--porcelain"); got != "RM old.txt -> new.txt\n" || stagedAs(t, root, "new.txt") != "100644 1\nTWO\n3\n4\n5\n6\n7\n8\n" {
		t.Fatalf("status %q, staged %q", got, stagedAs(t, root, "new.txt"))
	}
}

// diffPart is lines two versions of a file share, or that one has for the
// other's; picked are the changed ones chosen, the old's then the new's.
type diffPart struct {
	same, dels, adds []string
	picked           []bool
}

// TestApplyLinesInvariant: whatever lines of a change are chosen, the index
// holds its own text with those lines changed and no other, under its mode;
// all of them are what git's own command stages or unstages.
func TestApplyLinesInvariant(t *testing.T) {
	root := repo(t)
	mustGit(t, root, "config", "core.autocrlf", "false")
	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "root")

	rng := rand.New(rand.NewPCG(7, 7))
	name := func(i int) string { return fmt.Sprintf("f%d.txt", i) }

	for i := range 24 {
		path, e := filepath.Join(root, name(i)), Entry{Path: name(i), Letter: 'M', Staged: i%2 == 1}
		all := i%4 >= 2
		parts := randomParts(rng, all)
		olds, news := []string{}, []string{}
		dels, adds := map[int]bool{}, map[int]bool{}

		var want []string

		for _, p := range parts {
			olds, news, want = append(olds, p.same...), append(news, p.same...), append(want, p.same...)

			for k, l := range p.dels {
				olds = append(olds, l)
				if dels[len(olds)] = p.picked[k]; p.picked[k] == e.Staged {
					want = append(want, l)
				}
			}

			for k, l := range p.adds {
				news = append(news, l)
				if adds[len(news)] = p.picked[len(p.dels)+k]; p.picked[len(p.dels)+k] != e.Staged {
					want = append(want, l)
				}
			}
		}

		mode := []os.FileMode{0o644, 0o755}[rng.IntN(2)]

		mustWrite(t, path, joined(olds))
		must(t, "chmod", os.Chmod(path, mode))
		mustGit(t, root, "add", ".")
		mustGit(t, root, "commit", "-qm", "old")
		mustWrite(t, path, joined(news))

		op, whole := StageLines, []string{"add", "--"}
		if e.Staged {
			op, whole = UnstageLines, []string{"restore", "--staged", "--"}

			mustGit(t, root, "add", ".")
		}

		must(t, fmt.Sprintf("op %d on %+v", op, parts), ApplyLines(root, e, op, dels, adds))

		got := stagedAs(t, root, e.Path)
		if text := fmt.Sprintf("100%o %s", mode, joined(want)); got != text {
			t.Fatalf("%d, op %d on %+v:\nstaged %q\n  want %q", i, op, parts, got, text)
		}

		mustGit(t, root, append(whole, e.Path)...)

		if all && got != stagedAs(t, root, e.Path) {
			t.Fatalf("%d: every line staged %q, git %q", i, got, stagedAs(t, root, e.Path))
		}
	}

	mustGit(t, root, "fsck", "--strict")
}

// randomParts are the parts of a change, each line another, in LF or CRLF; a
// changed last line may have no newline. all picks every changed line.
func randomParts(rng *rand.Rand, all bool) []diffPart {
	n := 0
	lines := func(least int) []string {
		out := make([]string, least+rng.IntN(3))
		for i := range out {
			n++
			out[i] = fmt.Sprint(n, []string{"\n", "\r\n"}[rng.IntN(2)])
		}

		return out
	}

	parts := make([]diffPart, 1+rng.IntN(4))
	for i := range parts {
		p := &parts[i]
		p.same, p.dels, p.adds = lines(1), lines(1), lines(0)

		for range len(p.dels) + len(p.adds) {
			p.picked = append(p.picked, all || rng.IntN(2) == 0)
		}
	}

	last := &parts[len(parts)-1]
	for _, side := range [][]string{last.dels, last.adds} {
		if len(side) > 0 && rng.IntN(2) == 0 {
			side[len(side)-1] = strings.TrimRight(side[len(side)-1], "\r\n")
		}
	}

	return parts
}

// joined is a file of lines, one without its newline getting it unless it is
// the last.
func joined(lines []string) string {
	var b strings.Builder

	for i, l := range lines {
		b.WriteString(l)

		if i < len(lines)-1 && !strings.HasSuffix(l, "\n") {
			b.WriteByte('\n')
		}
	}

	return b.String()
}

func TestRevisions(t *testing.T) {
	root := repo(t)

	f := filepath.Join(root, "f.txt")
	for i, subject := range []string{"first", "second", "third"} {
		mustWrite(t, f, strings.Repeat("v\n", i+1))
		must(t, "stage all", StageAll(root))
		must(t, "commit "+subject, Commit(root, subject))
	}

	if revs, _ := Revisions(root, "f.txt"); len(revs) != 3 || revs[0].Subject != "third" || revs[0].Hash == "" {
		t.Fatalf("clean file: %+v", revs)
	}

	mustWrite(t, f, "v\nv\nv\nmore\n")

	revs, err := Revisions(root, "f.txt")
	if err != nil || len(revs) != 4 || revs[0].Hash != "" || revs[3].Subject != "first" || revs[1].Path != "f.txt" {
		t.Fatalf("revisions: %v %+v", err, revs)
	}

	if d, _ := RevisionDiff(root, revs[0], false); !strings.Contains(d, "+more") {
		t.Fatalf("uncommitted diff: %q", d)
	}

	if d, _ := RevisionDiff(root, revs[3], false); !strings.Contains(d, "+v") || strings.Contains(d, "more") {
		t.Fatalf("root commit diff: %q", d)
	}
}

func TestMessages(t *testing.T) {
	root := repo(t)
	if msgs := Messages(root); msgs != nil {
		t.Fatalf("unborn: %q", msgs)
	}

	for _, msg := range []string{"one", "two\n\nwith a body"} {
		mustGit(t, root, "commit", "-q", "--allow-empty", "-m", msg)
	}

	if msgs := Messages(root); !slices.Equal(msgs, []string{"two\n\nwith a body", "one"}) {
		t.Fatalf("messages: %q", msgs)
	}
}

func TestRefs(t *testing.T) {
	root := repo(t)
	mustWrite(t, filepath.Join(root, "f"), "1\n")
	must(t, "stage all", StageAll(root))
	must(t, "commit one", Commit(root, "one"))

	bare := filepath.Join(t.TempDir(), "o.git")
	for _, a := range [][]string{
		{"-c", "tag.gpgSign=false", "tag", "v1"},
		{"branch", "feat"},
		{"clone", "-q", "--bare", ".", bare},
		{"remote", "add", "origin", bare},
		{"fetch", "-q", "origin"},
	} {
		mustGit(t, root, a...)
	}

	refs, err := Refs(root)

	got := map[string]string{}
	for _, r := range refs {
		got[r.Name] = r.Kind
		if r.Name == "main" && (!r.Head || r.Subject != "one" || r.Hash == "") {
			t.Errorf("main = %+v", r)
		}
	}

	want := map[string]string{"main": "branch", "feat": "branch", "origin/main": "remote", "origin/feat": "remote", "v1": "tag"}
	if err != nil || len(got) != len(want) {
		t.Fatalf("refs %v %v", got, err)
	}

	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}

	head := func() string { out, _ := Run(root, "rev-parse", "--abbrev-ref", "HEAD"); return strings.TrimSpace(out) }
	if err := CreateBranch(root, "new", "v1"); err != nil || head() != "new" {
		t.Fatalf("create branch: %v %s", err, head())
	}

	if err := Checkout(root, Ref{Name: "v1", Kind: "tag"}, false); err != nil || head() != "HEAD" {
		t.Fatalf("tag checks out detached: %v %s", err, head())
	}

	if err := Checkout(root, Ref{Name: "feat", Kind: "branch"}, false); err != nil || head() != "feat" {
		t.Fatalf("branch: %v %s", err, head())
	}

	if err := RenameBranch(root, "feat2"); err != nil || head() != "feat2" {
		t.Fatalf("rename: %v %s", err, head())
	}

	// A branch with a commit HEAD lacks needs force.
	must(t, "branch side", CreateBranch(root, "side", ""))
	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "side")
	must(t, "back to feat2", Checkout(root, Ref{Name: "feat2", Kind: "branch"}, false))

	if err := DeleteBranch(root, "side", false); !errors.Is(err, ErrNotMerged) {
		t.Fatalf("delete unmerged: %v", err)
	}

	if err := DeleteBranch(root, "side", true); err != nil {
		t.Fatalf("force delete: %v", err)
	}
}

// TestRefLikeAnOption: a tag named as an option of git's, which a fetch brings
// though git tag refuses the name, is that tag wherever a ref is picked.
func TestRefLikeAnOption(t *testing.T) {
	const tag = "--quit"

	root := repo(t)

	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "one")
	mustGit(t, root, "switch", "-qc", "feat")
	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "two")
	mustGit(t, root, "update-ref", "refs/tags/"+tag, "feat")

	for what, pick := range map[string]func() error{
		"checkout":      func() error { return Checkout(root, Ref{Name: tag, Kind: "tag"}, false) },
		"create branch": func() error { return CreateBranch(root, "new", tag) },
		"merge":         func() error { return Merge(root, tag) },
	} {
		mustGit(t, root, "switch", "-q", "main")
		must(t, what, pick())

		if got := Messages(root); len(got) != 2 {
			t.Errorf("%s: HEAD has %q, want the tag's two commits", what, got)
		}

		mustGit(t, root, "switch", "-q", "main")
		mustGit(t, root, "reset", "-q", "--hard", "feat~1")
	}
}

// TestPublish pushes a branch without an upstream and sets it, as VS Code's
// Publish Branch.
func TestPublish(t *testing.T) {
	root := repo(t)
	mustWrite(t, filepath.Join(root, "f"), "1\n")
	must(t, "stage all", StageAll(root))
	must(t, "commit one", Commit(root, "one"))

	if rs, err := Remotes(root); err != nil || len(rs) != 0 {
		t.Fatalf("remotes of a fresh repo: %v %v", rs, err)
	}

	if st, _ := Stat(root); !st.NoRemote {
		t.Fatalf("a repository with no remote: %+v", st)
	}

	if err := Publish(root, "origin", "HEAD"); err == nil {
		t.Fatal("publish to a missing remote succeeded")
	}

	bare := filepath.Join(t.TempDir(), "o.git")
	mustGit(t, root, "init", "-q", "--bare", bare)
	mustGit(t, root, "checkout", "-q", "-b", "feat")

	mustGit(t, root, "remote", "add", "origin", bare)

	if st, _ := Stat(root); st.NoRemote {
		t.Fatalf("a repository with a remote: %+v", st)
	}

	if err := Publish(root, "origin", "HEAD"); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if rs, err := Remotes(root); err != nil || len(rs) != 1 || rs[0] != (Remote{"origin", bare}) {
		t.Fatalf("remotes after publish: %v %v", rs, err)
	}

	if st, _ := Stat(root); st.Branch != "feat" || st.Upstream != "origin/feat" || st.Ahead+st.Behind != 0 {
		t.Fatalf("after publish: %+v", st)
	}
}

func TestError(t *testing.T) {
	root := repo(t)
	f := filepath.Join(root, "f.txt")
	mustWrite(t, f, "x\n")
	must(t, "stage all", StageAll(root))
	must(t, "commit", Commit(root, "one"))

	_, err := Run(root, "cat-file", "-e", "deadbeef")

	var gerr *Error
	if !errors.As(err, &gerr) {
		t.Fatalf("a failed command must return *Error, got %T", err)
	}

	if gerr.Code != 128 || ExitCode(err) != 128 {
		t.Errorf("code = %d (%v)", gerr.Code, err)
	}

	if !strings.Contains(gerr.Stderr, "deadbeef") || gerr.Error() != gerr.Stderr {
		t.Errorf("stderr = %q, message = %q", gerr.Stderr, gerr.Error())
	}

	if len(gerr.Args) == 0 || gerr.Args[0] != "cat-file" {
		t.Errorf("args = %v", gerr.Args)
	}

	if _, err := Run(root, "diff", "--quiet", "HEAD", "--", "f.txt"); ExitCode(err) != 0 {
		t.Errorf("clean tree: %v", err)
	}
	// Nothing on stderr: the message stays the exec error's, as it always was.
	mustWrite(t, f, "y\n")

	_, err = Run(root, "diff", "--quiet", "HEAD", "--", "f.txt")
	if ExitCode(err) != 1 || err.Error() != "exit status 1" {
		t.Errorf("dirty tree: %v (%d)", err, ExitCode(err))
	}

	if ExitCode(nil) != 0 || ExitCode(errors.New("x")) != -1 {
		t.Error("ExitCode of a nil and of a foreign error")
	}
	// A command the timeout killed keeps the deadline for errors.Is.
	killed := newError([]string{"log"}, "", context.DeadlineExceeded, errors.New("signal: killed"))
	if !errors.Is(killed, context.DeadlineExceeded) || killed.Code != -1 {
		t.Errorf("timeout: %v (%d)", killed, killed.Code)
	}
}

// TestRevisionsNoisyStderr covers a git that prints a warning while still
// exiting 1: the uncommitted row must survive it.
func TestRevisionsNoisyStderr(t *testing.T) {
	root := repo(t)
	mustGit(t, root, "config", "core.autocrlf", "input")
	mustGit(t, root, "config", "core.safecrlf", "warn")
	f := filepath.Join(root, "crlf.txt")
	mustWrite(t, f, "one\r\n")
	must(t, "stage all", StageAll(root))
	must(t, "commit", Commit(root, "one"))
	mustWrite(t, f, "one\r\ntwo\r\n")

	_, err := Run(root, "diff", "--quiet", "HEAD", "--", "crlf.txt")
	if ExitCode(err) != 1 || !strings.Contains(err.Error(), "CRLF") {
		t.Fatalf("this test needs git to warn on stderr and exit 1, got %v", err)
	}

	revs, err := Revisions(root, "crlf.txt")
	if err != nil || len(revs) != 2 || revs[0].Hash != "" || revs[0].Subject != "Uncommitted changes" {
		t.Fatalf("revisions: %v %+v", err, revs)
	}
}

func TestRevisionsUnborn(t *testing.T) {
	root := repo(t)
	mustWrite(t, filepath.Join(root, "new.txt"), "hello\n")

	revs, err := Revisions(root, "new.txt")
	if err != nil || len(revs) != 1 || revs[0].Hash != "" || revs[0].Subject != "Uncommitted changes" {
		t.Fatalf("unborn branch: %v %+v", err, revs)
	}

	if d, err := RevisionDiff(root, revs[0], false); err != nil || !strings.Contains(d, "+hello") {
		t.Fatalf("unborn diff: %v %q", err, d)
	}

	if revs, err := Revisions(t.TempDir(), "new.txt"); err == nil || revs != nil {
		t.Errorf("outside a repository: %v %+v", err, revs)
	}
}

// The full-context diffs ApplyLines feeds pickLines, captured from a
// repository built exactly like TestApplyLines builds one.
const (
	diffLines = "diff --git a/f.txt b/f.txt\n" +
		"index 0719398..ed5edd5 100644\n--- a/f.txt\n+++ b/f.txt\n" +
		"@@ -1,9 +1,9 @@\n 1\n-2\n+TWO\n 3\n 4\n-5\n+FIVE\n 6\n 7\n 8\n-9\n+NINE\n"
	diffNoEOL = "diff --git a/g.txt b/g.txt\n" +
		"index 0a207c0..36ef1ba 100644\n--- a/g.txt\n+++ b/g.txt\n" +
		"@@ -1,2 +1,3 @@\n a\n-b\n\\ No newline at end of file\n+B\n+c\n" +
		"\\ No newline at end of file\n"
)

// checkEntry asserts what every entry parseStatus returns has to hold: a
// caller joins Path onto the repository root and hands it to git, or to
// os.RemoveAll, so an empty or invented path is a bug.
func checkEntry(t *testing.T, raw string, e Entry) {
	t.Helper()

	switch {
	case e.Path == "":
		t.Fatalf("empty path from %q: %+v", raw, e)
	case !strings.Contains(raw, e.Path):
		t.Fatalf("invented path %q from %q", e.Path, raw)
	case e.Orig != "" && !strings.Contains(raw, e.Orig):
		t.Fatalf("invented rename source %q from %q", e.Orig, raw)
	case strings.ContainsRune(e.Path, 0):
		t.Fatalf("path %q spans the NUL separator in %q", e.Path, raw)
	}
}

// FuzzParseStatus feeds parseStatus the porcelain -z shapes the tests above
// never see: truncated records, CRLF, quoting, non-UTF-8 paths.
func FuzzParseStatus(f *testing.F) {
	for _, raw := range []string{
		"",
		// The fixture TestParseStatus asserts on.
		"## main...origin/main [ahead 2, behind 1]\x00M  staged.go\x00 M changed.go\x00" +
			"MM both.go\x00R  new.go\x00old.go\x00?? untracked.txt\x00UU conflict.go\x00 D gone.go\x00",
		"## No commits yet on dev\x00",
		// A real conflicted status with a rename and the paths -z leaves
		// unquoted: a quote, a newline and a non-UTF-8 byte.
		"## main\x00UU a.txt\x00UD gone.txt\x00R  new.go\x00old.go\x00?? bad\xffname.txt\x00" +
			"?? has\nnewline.txt\x00?? has\"quote.txt\x00",
		// The quoted form of those paths, which only the non -z output uses.
		"## main\x00?? \"has\\nnewline.txt\"\x00?? \"has\\\"quote.txt\"\x00?? \"\\303\\251.txt\"\x00",
		"## main\x00M  a -> b.go\x00",                        // "->" inside a filename
		"## main\x00R  a -> b.go\x00c -> d.go\x00",           // and inside a rename
		"## main...origin/main [ahead 2, behind 1]\x00M  tr", // truncated last record
		"## main\x00R  no-source.go",                         // a rename missing its pair
		"## main\r\n\x00 M crlf.go\r\n\x00",
		"M  a\x00\x00?? b\x00",         // an empty record between two entries
		"?? \x00M  \x00R  \x00## \x00", // records with no path at all
		"## HEAD (no branch)\x00",
		"## main...origin/main [gone]\x00",
		"## m...o/m [ahead 99999999999999999999, behind -3]\x00",
		"## \xff\xfe\x00?? \xff\xfe.txt\x00\\ No newline at end of file\x00",
		"## main\x00!! build/\x00!! a b.log\x00!! \x00", // --ignored=matching
	} {
		f.Add(raw)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		s := parseStatus(raw)
		for _, e := range s.Staged {
			checkEntry(t, raw, e)

			if !e.Staged || e.Letter == ' ' {
				t.Fatalf("staged entry %+v from %q", e, raw)
			}
		}

		for _, e := range s.Changes {
			checkEntry(t, raw, e)

			if e.Staged || e.Letter == ' ' {
				t.Fatalf("changed entry %+v from %q", e, raw)
			}
		}

		for _, p := range s.Ignored {
			if p == "" || !strings.Contains(raw, p) {
				t.Fatalf("ignored %q not in %q", p, raw)
			}
		}

		for _, e := range s.Conflicts {
			checkEntry(t, raw, e)

			if e.Letter != '!' || len(e.XY) != 2 {
				t.Fatalf("conflict entry %+v from %q", e, raw)
			}

			if e.XY[0] != 'U' && e.XY[1] != 'U' && e.XY != "AA" && e.XY != "DD" {
				t.Fatalf("XY %q is no conflict, from %q", e.XY, raw)
			}
		}
		// A record yields at most two entries, one staged and one changed.
		if n := len(s.Staged) + len(s.Changes) + len(s.Conflicts); n > 2*(strings.Count(raw, "\x00")+1) {
			t.Fatalf("%d entries out of %q", n, raw)
		}

		if s.Branch != "" && !strings.Contains(raw, s.Branch) {
			t.Fatalf("invented branch %q from %q", s.Branch, raw)
		}

		if s.Upstream != "" && !strings.Contains(raw, s.Upstream) {
			t.Fatalf("invented upstream %q from %q", s.Upstream, raw)
		}
	})
}

// hunkStarts reports the first hunk header's old and new line numbers the way
// pickLines reads them, so the oracles below know which numbers it can reach.
func hunkStarts(diff string) (int, int, bool) {
	for _, l := range strings.Split(diff, "\n") {
		if !strings.HasPrefix(l, "@@") {
			continue
		}

		fields := strings.Fields(l)
		if len(fields) < 3 {
			return 0, 0, false
		}

		o, _ := strconv.Atoi(strings.SplitN(fields[1][1:], ",", 2)[0])
		n, _ := strconv.Atoi(strings.SplitN(fields[2][1:], ",", 2)[0])

		return o, n, true
	}

	return 0, 0, false
}

// countBody counts the context, removed and added lines of a single-hunk
// diff, classifying them the way pickLines does.
func countBody(diff string) (ctx, del, add int) {
	body := false

	for _, l := range strings.Split(strings.TrimSuffix(diff, "\n"), "\n") {
		switch {
		case strings.HasPrefix(l, "@@"):
			body = true
		case !body || l == "\\" || (l != "" && l[0] == '\\'):
		case l == "" || l[0] == ' ':
			ctx++
		case l[0] == '-':
			del++
		case l[0] == '+':
			add++
		}
	}

	return ctx, del, add
}

// outLines counts the lines pickLines wrote; the last one may be unterminated.
func outLines(s string) int {
	if s == "" {
		return 0
	}

	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}

	return n
}

// checkPicked asserts pickLines only ever returns lines the diff already
// held, and drops the final newline only for a "\ No newline" marker.
func checkPicked(t *testing.T, diff, got string) {
	t.Helper()

	if len(got) > len(diff) {
		t.Fatalf("pickLines grew %d bytes into %d", len(diff), len(got))
	}

	if got != "" && !strings.HasSuffix(got, "\n") && !strings.Contains("\n"+diff, "\n\\") {
		t.Fatalf("pickLines dropped the final newline of %q with no marker in %q", got, diff)
	}

	body := map[string]bool{"": true} // a blank diff line is a blank context line

	for _, l := range strings.Split(strings.TrimSuffix(diff, "\n"), "\n") {
		if l != "" && strings.IndexByte(" -+", l[0]) >= 0 {
			body[l[1:]] = true
		}
	}

	if got == "" {
		return
	}

	for _, l := range strings.Split(strings.TrimSuffix(got, "\n"), "\n") {
		if !body[l] {
			t.Fatalf("pickLines invented %q out of %q", l, diff)
		}
	}
}

// FuzzPickLines rebuilds one side of a diff with the selection the masks
// describe. Beyond not panicking it asserts three things: the result only
// holds lines the diff had, the two directions keep every line exactly once
// (context twice), and selecting everything one way equals selecting nothing
// the other, which is how ApplyLines stages and unstages the same hunk.
func FuzzPickLines(f *testing.F) {
	for _, diff := range []string{
		"", "\n", "@@", "@@ -1,1 +1,1 @@", diffLines, diffNoEOL,
		strings.ReplaceAll(diffLines, "\n", "\r\n"),            // CRLF
		diffLines[:len(diffLines)-9],                           // truncated last line
		strings.ReplaceAll(diffLines, "TWO", "T\x00O"),         // an embedded NUL
		strings.ReplaceAll(diffLines, "f.txt", "a -> b.txt"),   // "->" in the filename
		strings.ReplaceAll(diffLines, "f.txt", "\"q\\n.txt\""), // a quoted path
		strings.ReplaceAll(diffLines, "TWO", "T\xffO"),         // non-UTF-8 content
		// "\ No newline at end of file" where git never puts it.
		"@@ -1,2 +1,2 @@\n\\ No newline at end of file\n a\n-b\n+c\n",
		"@@ -1,2 +1,2 @@\n a\n\\ No newline at end of file\n-b\n+c\n\\\n",
		diffLines + diffNoEOL, // two hunks
		"@@ -2,9 +1,9 @@\n a\n",
		"@@ --5,9 +1,9 @@\n a\n-b\n+c\n",
		"@@ -1 +1 @@\n-a\n+b\n",
		"@@ -1,2 +1,2 @@\n\n-b\n+c\n", // a blank context line (diff.suppressBlankEmpty)
	} {
		for _, m := range []uint64{0, ^uint64(0), 0xaaaa, 0x5555} {
			f.Add(diff, m, m>>1)
		}
	}

	f.Fuzz(func(t *testing.T, diff string, delMask, addMask uint64) {
		n := strings.Count(diff, "\n") + 2

		oracle := n <= 2048 // the maps have to cover every line number reached
		if !oracle {
			n = 0
		}

		pick := func(mask uint64) map[int]bool {
			m := make(map[int]bool, n+1)
			for i := range n + 1 {
				m[i] = mask>>(i%64)&1 == 1
			}

			return m
		}
		dels, adds := pick(delMask), pick(addMask)

		var out [2]string

		for i, fromOld := range []bool{true, false} {
			got, err := pickLines(diff, dels, adds, fromOld)
			if err != nil {
				if got != "" {
					t.Fatalf("pickLines(fromOld=%v) = %q with error %v", fromOld, got, err)
				}

				return
			}

			checkPicked(t, diff, got)
			out[i] = got
		}

		o, nw, ok := hunkStarts(diff)
		if !oracle || !ok || o < 0 || nw < 0 {
			return
		}
		// Every removed and added line lands on exactly one side, context on
		// both. A "\ No newline" marker strips the last newline, which makes
		// an empty last line vanish, so lines are only countable without one.
		if ctx, del, add := countBody(diff); !strings.Contains("\n"+diff, "\n\\") {
			if got := outLines(out[0]) + outLines(out[1]); got != 2*ctx+del+add {
				t.Fatalf("%d lines out of %d context, %d removed, %d added in %q", got, ctx, del, add, diff)
			}
		}

		all, none := pick(^uint64(0)), map[int]bool{}
		for _, side := range []struct {
			fromOld bool
			a, b    map[int]bool
			c, d    map[int]bool
			what    string
		}{
			{true, all, all, none, none, "new"},
			{true, none, none, all, all, "old"},
		} {
			x, errx := pickLines(diff, side.a, side.b, side.fromOld)

			y, erry := pickLines(diff, side.c, side.d, !side.fromOld)
			if x != y || (errx == nil) != (erry == nil) {
				t.Fatalf("%s side: %q (%v) != %q (%v) for %q", side.what, x, errx, y, erry, diff)
			}
		}
	})
}

// TestFileAt reads a file's staged text, not its worktree's, and its
// committed text; an untracked file has none.
func TestFileAt(t *testing.T) {
	root := repo(t)
	path := filepath.Join(root, "sub", "a.txt")
	mustWrite(t, path, "one\n")
	mustGit(t, root, "add", ".")
	mustWrite(t, path, "two\n")

	if got, err := FileAt("", path); err != nil || got != "one\n" {
		t.Fatalf("staged text %q, %v", got, err)
	}

	mustGit(t, root, "commit", "-qm", "one")
	mustWrite(t, path, "three\n")
	mustGit(t, root, "add", ".")

	if got, err := FileAt("HEAD", path); err != nil || got != "one\n" {
		t.Fatalf("committed text %q, %v", got, err)
	}

	mustWrite(t, filepath.Join(root, "new.txt"), "x\n")

	if _, err := FileAt("", filepath.Join(root, "new.txt")); err == nil {
		t.Fatal("an untracked file has no staged text")
	}
}

// TestStageChange stages one change from an editor over the staged text,
// keeping its line endings; staged text that moved since refuses it.
func TestStageChange(t *testing.T) {
	root := repo(t)
	path := filepath.Join(root, "a.txt")
	mustWrite(t, path, "a\r\nb\r\nc\r\n")
	mustGit(t, root, "-c", "core.autocrlf=false", "add", ".") // the index keeps them, whatever the user's config

	must(t, "stage", StageChange(path, 1, 2, []string{"b"}, []string{"B\r\n", "B2\r\n"}))

	if got, _ := Run(root, "show", ":a.txt"); got != "a\r\nB\r\nB2\r\nc\r\n" {
		t.Fatalf("staged %q", got)
	}

	if err := StageChange(path, 1, 2, []string{"b"}, nil); err == nil {
		t.Fatal("the staged text moved: no stage")
	}
}

// TestStageChangeKeepsTheRest: a change goes into the index with its own line
// endings and through the file's filters, as `git add` would bring it, and
// every other line stays as it was staged.
func TestStageChangeKeepsTheRest(t *testing.T) {
	for _, c := range []struct {
		name, config, attrs string
		staged              string
		a0, a1              int
		old, lines          []string
		want                string // or "refused"
	}{
		{"mixed endings", "", "", "a\r\nb\nc\nd\n", 2, 3, []string{"c"}, []string{"C\n"}, "a\r\nb\nC\nd\n"},
		{"a final newline added", "", "", "a\nb", 1, 2, []string{"b"}, []string{"B\n"}, "a\nB\n"},
		{"a final newline removed", "", "", "a\nb\n", 1, 2, []string{"b"}, []string{"B"}, "a\nB"},
		{"a line after a last one without", "", "", "a\r\nb", 2, 2, nil, []string{"c\r\n"}, "a\r\nb\r\nc\r\n"},
		{"the first lines of an empty file", "", "", "", 0, 1, []string{""}, []string{"a\n", "b\n"}, "a\nb\n"},
		{"all deleted", "", "", "a\nb\n", 0, 2, []string{"a", "b"}, []string{""}, ""},
		{"CRLF in the worktree alone", "true", "", "a\nb\nc\n", 1, 2, []string{"b"}, []string{"B\r\n"}, "a\nB\nc\n"},
		{"CRLF staged before autocrlf", "true", "", "a\r\nb\r\nc\r\n", 1, 2, []string{"b"}, []string{"B\r\n"}, "a\r\nB\r\nc\r\n"},
		{"a clean filter", "", "f.txt filter=up", "A\nB\n", 1, 2, []string{"b"}, []string{"c\n"}, "A\nC\n"},
		{"a filter that changes other lines", "", "f.txt filter=up", "x\nB\n", 1, 2, []string{"b"}, []string{"c\n"}, "refused"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := repo(t)
			path := filepath.Join(root, "f.txt")
			mustWrite(t, path, c.staged)
			mustGit(t, root, "-c", "core.autocrlf=false", "add", ".")
			mustGit(t, root, "config", "core.autocrlf", cmp.Or(c.config, "false"))
			mustGit(t, root, "config", "filter.up.clean", "tr a-z A-Z")
			mustGit(t, root, "config", "filter.up.smudge", "tr A-Z a-z")
			mustWrite(t, filepath.Join(root, ".gitattributes"), c.attrs)

			err := StageChange(path, c.a0, c.a1, c.old, c.lines)
			got := strings.TrimPrefix(stagedAs(t, root, "f.txt"), "100644 ")

			if c.want == "refused" {
				if err == nil || got != c.staged {
					t.Fatalf("not refused: %v, staged %q", err, got)
				}

				return
			}

			if err != nil || got != c.want {
				t.Fatalf("%v, staged %q, want %q", err, got, c.want)
			}
		})
	}
}

// TestStageChangeInFolder stages a change of a file in a folder as that file's:
// it went to the file of the same name at the repository's root.
func TestStageChangeInFolder(t *testing.T) {
	root := repo(t)
	path := filepath.Join(root, "sub", "a.txt")
	mustWrite(t, path, "one\n")
	mustWrite(t, filepath.Join(root, "a.txt"), "root\n")
	mustGit(t, root, "add", ".")

	must(t, "stage", StageChange(path, 0, 1, []string{"one"}, []string{"ONE\n"}))

	if in, at := stagedAs(t, root, "sub/a.txt"), stagedAs(t, root, "a.txt"); in != "100644 ONE\n" || at != "100644 root\n" {
		t.Fatalf("staged %q in the folder, %q at the root", in, at)
	}
}

// stagedAs is path's mode and text in the index, "" when it is not there.
func stagedAs(t *testing.T, root, path string) string {
	t.Helper()

	out, err := Run(root, "ls-files", "-s", "--", literal(path))
	must(t, "ls-files", err)

	mode, rest, _ := strings.Cut(out, " ")
	if mode == "" {
		return ""
	}

	sha, _, _ := strings.Cut(rest, " ")
	if mode == "160000" {
		return mode + " " + sha
	}

	text, err := Run(root, "cat-file", "blob", sha)
	must(t, "cat-file", err)

	return mode + " " + text
}

// A command a hook stops names the hook, its exit status, which git's own is
// not, and has all it printed; one that fails by itself names none.
func TestHookError(t *testing.T) {
	root := repo(t)
	hook := filepath.Join(root, ".git", "hooks", "commit-msg")
	mustWrite(t, hook, "#!/bin/sh\necho out\necho err >&2\nexit 3\n")
	must(t, "chmod", os.Chmod(hook, 0o755))
	mustWrite(t, filepath.Join(root, "a.txt"), "a\n")
	must(t, "stage", StageAll(root))

	var e *Error
	if err := Commit(root, "add a"); !errors.As(err, &e) || e.Hook != "commit-msg" || e.HookCode != 3 || e.Code != 1 || e.Output() != "out\nerr" {
		t.Fatalf("the hook's error: %+v", e)
	}

	must(t, "remove the hook", os.Remove(hook))
	must(t, "commit", Commit(root, "add a"))

	if err := Commit(root, "nothing"); !errors.As(err, &e) || e.Hook != "" || !strings.Contains(e.Output(), "nothing to commit") {
		t.Fatalf("a commit of nothing: %+v", e)
	}
}

// The hook of a git that a hook runs is not the command's own.
func TestFailedHookSkipsNestedGit(t *testing.T) {
	trace := `{"event":"start","sid":"a"}
{"event":"child_start","sid":"a/b","child_id":0,"hook_name":"pre-push"}
{"event":"child_exit","sid":"a/b","child_id":0,"code":3}
`
	if hook, _ := failedHook([]byte(trace)); hook != "" {
		t.Fatalf("a nested git's hook: %q", hook)
	}
}

// FuzzFailedHook checks a trace names a failed hook together with an exit
// status, or neither.
func FuzzFailedHook(f *testing.F) {
	f.Add(`{"event":"child_start","sid":"a","child_id":0,"hook_name":"pre-commit"}` + "\n" + `{"event":"child_exit","sid":"a","child_id":0,"code":3}`)
	f.Add(`{"event":"start","sid":"a"}` + "\n" + `{"event":"child_start","sid":"a/b","child_id":0,"hook_name":"pre-commit"}` + "\n" + `{"event":"child_exit","sid":"a/b","child_id":0,"code":3}`)
	f.Add("not json\n{}")

	f.Fuzz(func(t *testing.T, trace string) {
		hook, code := failedHook([]byte(trace))
		if (hook == "") != (code == 0) {
			t.Fatalf("%q: hook %q, exit %d", trace, hook, code)
		}
	})
}

// TestPathsAreLiteral keeps a command to the file it names: git reads the
// brackets of a route's folder as a glob, which its neighbour matches too.
func TestPathsAreLiteral(t *testing.T) {
	root := repo(t)
	route, other := filepath.Join(root, "[id].tsx"), filepath.Join(root, "i.tsx")

	for _, text := range []string{"old\n", "new\n"} {
		mustWrite(t, route, text)
		mustWrite(t, other, text)

		if text == "old\n" {
			must(t, "stage all", StageAll(root))
			must(t, "commit init", Commit(root, "init"))
		}
	}

	e := Entry{Path: "[id].tsx", Letter: 'M'}
	staged := func() string {
		out, err := Run(root, "diff", "--cached", "--name-only")
		must(t, "staged", err)

		return strings.TrimSpace(out)
	}

	if out, err := Diff(root, e, false); err != nil || strings.Contains(out, "i.tsx b/i.tsx") {
		t.Fatalf("diff of %s: %v\n%s", e.Path, err, out)
	}

	must(t, "stage", Stage(root, e))

	if got := staged(); got != e.Path {
		t.Fatalf("staged %q", got)
	}

	must(t, "stage both", StageFiles(root, []string{route, other})) // absolute, as Files has them
	must(t, "unstage", Unstage(root, e))

	if got := staged(); got != "i.tsx" {
		t.Fatalf("after the unstage %q", got)
	}

	mustWrite(t, other, "newer\n")
	must(t, "discard", Discard(root, e))

	if a, b := mustRead(t, route), mustRead(t, other); a != "old\n" || b != "newer\n" {
		t.Fatalf("after the discard %q, its neighbour %q", a, b)
	}

	if revs, err := Revisions(root, e.Path); err != nil || len(revs) != 1 {
		t.Fatalf("revisions %+v, %v", revs, err)
	}
}

// TestNestedRepositoryStays refuses to delete a repository git shows as one
// untracked path, such as an agent's worktree: its commits may be nowhere else.
func TestNestedRepositoryStays(t *testing.T) {
	root := repo(t)
	mustWrite(t, filepath.Join(root, "a.txt"), "a\n")
	must(t, "stage all", StageAll(root))
	must(t, "commit init", Commit(root, "init"))

	work := filepath.Join(root, "wt", "work.txt")
	mustGit(t, root, "worktree", "add", "-q", "-b", "agent", filepath.Dir(work))
	mustWrite(t, work, "not committed\n")

	st, err := Stat(root)
	if err != nil || len(st.Changes) != 1 || !Nested(st.Changes[0].Path) {
		t.Fatalf("changes %+v, %v", st.Changes, err)
	}

	if err := DeleteUntracked(root, []string{st.Changes[0].Path}); err == nil {
		t.Fatal("deleted a worktree")
	}

	if got := mustRead(t, work); got != "not committed\n" {
		t.Fatalf("its file now reads %q", got)
	}
}

// TestDeleteUntrackedReplaced deletes the untracked files it was asked about
// and nothing that took their place meanwhile: not a repository made at the
// path, nor a file behind a link that leaves the root. One gone is no error.
func TestDeleteUntrackedReplaced(t *testing.T) {
	root, outside := repo(t), t.TempDir()
	mustWrite(t, filepath.Join(root, "new", "work.txt"), "not pushed\n")
	mustGit(t, filepath.Join(root, "new"), "init", "-q")
	mustWrite(t, filepath.Join(outside, "f.txt"), "keep\n")
	must(t, "link out of the root", os.Symlink(outside, filepath.Join(root, "dir")))

	for path, kept := range map[string]string{
		"new":       filepath.Join(root, "new", "work.txt"),
		"dir/f.txt": filepath.Join(outside, "f.txt"),
	} {
		err := DeleteUntracked(root, []string{path})
		if _, gone := os.Stat(kept); err == nil || gone != nil {
			t.Fatalf("delete %s: %v, what took its place: %v", path, err, gone)
		}
	}

	must(t, "delete a file already gone", DeleteUntracked(root, []string{"gone.txt"}))
}

// TestOldOutputIsFreed: the patch and the entry that Current changes keeps of an
// unchanged file do not keep all that git wrote with them, once per edit
// elsewhere.
func TestOldOutputIsFreed(t *testing.T) {
	heap := func() uint64 {
		runtime.GC()

		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)

		return ms.HeapAlloc
	}

	const edits = 32

	rest := strings.Repeat("x", 1<<20)

	for name, keep := range map[string]func() any{
		"patch": func() any {
			return splitPatches("diff --git a/a b/a\n@@ -1 +1 @@\n-1\n+2\ndiff --git a/b b/b\n@@ -0,0 +1 @@\n+" + rest + "\n")["a"]
		},
		"entry":   func() any { return parseStatus(" M a\x00!! " + rest + "\x00").Changes },
		"renamed": func() any { return parseStatus("R  new\x00old\x00!! " + rest + "\x00").Staged },
	} {
		before := heap()

		var kept [edits]any
		for i := range kept {
			kept[i] = keep()
		}

		if after := heap(); after > before+edits<<20/4 {
			t.Errorf("%s: %d edits keep %.1f MiB", name, edits, float64(after-before)/(1<<20))
		}

		runtime.KeepAlive(kept)
	}
}

// TestDiscardManyNewFiles: the names of a generated folder added with git add -N
// are longer together than a command's arguments may be.
func TestDiscardManyNewFiles(t *testing.T) {
	root := t.TempDir()
	mustGit(t, root, "init", "-q")

	long := strings.Repeat("d", 230)

	dir := filepath.Join(root, long, long, long)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	for i := range 10000 {
		mustWrite(t, filepath.Join(dir, strconv.Itoa(i)), "")
	}

	mustGit(t, root, "add", "-N", ".")

	if err := Discard(root, Entry{Path: long}); err != nil {
		t.Fatalf("%.200s", err.Error())
	}

	if left, err := Run(root, "ls-files"); left != "" || err != nil {
		t.Fatalf("still in the index: %.200s, %v", left, err)
	}

	if files, err := os.ReadDir(dir); err != nil || len(files) != 10000 {
		t.Fatalf("%d files left, %v", len(files), err)
	}
}

// TestDiscardMany: more files than one git command takes go back at once, with
// one the index has by name alone, an untracked one and one that left the index
// since among them. A changed file that was not asked for stays as it is.
func TestDiscardMany(t *testing.T) {
	root := repo(t)
	name := func(i int) string { return fmt.Sprintf("many/%d.txt", i) }

	for i := range maxPaths {
		mustWrite(t, filepath.Join(root, name(i)), "one\n")
	}

	mustGit(t, root, "add", ".")
	mustGit(t, root, "commit", "-qm", "files")

	es := []Entry{{Path: "new.txt", Letter: 'A'}, {Path: "untracked.txt", Letter: 'U'}}

	for i := range maxPaths {
		mustWrite(t, filepath.Join(root, name(i)), "two\n")

		if i > 0 {
			es = append(es, Entry{Path: name(i), Letter: 'M'})
		}
	}

	mustWrite(t, filepath.Join(root, "new.txt"), "mine\n")
	mustWrite(t, filepath.Join(root, "left.txt"), "mine\n")
	mustWrite(t, filepath.Join(root, "untracked.txt"), "")
	mustGit(t, root, "add", "-N", "new.txt")
	must(t, "discard", Discard(root, append(es, Entry{Path: "left.txt", Letter: 'A'})...)) // alone in the last command

	st, err := Stat(root)
	if want := []Entry{{Path: name(0), Letter: 'M'}, {Path: "left.txt", Letter: 'U'}, {Path: "new.txt", Letter: 'U'}}; err != nil || !slices.Equal(st.Changes, want) {
		t.Fatalf("left %v, %v, want %v", st.Changes, err, want)
	}

	if got := mustRead(t, filepath.Join(root, "new.txt")); got != "mine\n" {
		t.Fatalf("the new file reads %q", got)
	}
}

// TestDiscardKeepsFolder: a folder that took a tracked file's place, a
// repository among them, is not deleted to bring the file back, neither alone
// nor with every other change.
func TestDiscardKeepsFolder(t *testing.T) {
	root := repo(t)
	mustWrite(t, filepath.Join(root, "conf"), "one\n")
	mustWrite(t, filepath.Join(root, "tool"), "one\n")
	mustGit(t, root, "add", ".")
	mustGit(t, root, "commit", "-q", "-m", "files")

	for name, made := range map[string]func(dir string){
		"conf": func(string) {},
		"tool": func(dir string) {
			for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "t@t"}, {"config", "user.name", "t"}, {"add", "."}, {"commit", "-q", "-m", "work"}} {
				mustGit(t, dir, args...)
			}
		},
	} {
		path := filepath.Join(root, name)
		must(t, "remove the file", os.Remove(path))
		mustWrite(t, filepath.Join(path, "new.txt"), "keep\n")
		made(path)

		one, all := Discard(root, Entry{Path: name, Letter: 'D'}), DiscardTracked(root)
		if got := mustRead(t, filepath.Join(path, "new.txt")); one == nil || all == nil || got != "keep\n" {
			t.Fatalf("%s: discarded alone: %v, with the rest: %v, its file reads %q", name, one, all, got)
		}

		must(t, "make room", os.RemoveAll(path))
		must(t, "discard with room", Discard(root, Entry{Path: name, Letter: 'D'}))
	}
}

// TestDiscardKeepsFile: nor is a file that took the place of a tracked file's
// folder.
func TestDiscardKeepsFile(t *testing.T) {
	root := repo(t)
	path := filepath.Join(root, "conf")
	mustWrite(t, filepath.Join(path, "a", "one"), "one\n")
	mustGit(t, root, "add", ".")
	mustGit(t, root, "commit", "-q", "-m", "files")
	must(t, "remove the folder", os.RemoveAll(path))
	mustWrite(t, path, "keep\n")

	one, all := Discard(root, Entry{Path: "conf/a/one", Letter: 'D'}), DiscardTracked(root)

	if got := mustRead(t, path); one == nil || all == nil || got != "keep\n" {
		t.Fatalf("discarded alone: %v, with the rest: %v, the file reads %q", one, all, got)
	}
}

// TestDiscardKeepsNewFile: a file the index has by name alone (git add -N) is
// in no commit, so discarding it, by itself, by its lines, with its folder or
// with every other change, leaves its text and only takes it out of the index.
// What the index does have goes back to that.
func TestDiscardKeepsNewFile(t *testing.T) {
	const added = "dir/nový [1] file.txt"

	for how, discard := range map[string]func(root string) error{
		"alone": func(root string) error { return Discard(root, Entry{Path: added, Letter: 'A'}) },
		"lines": func(root string) error {
			return ApplyLines(root, Entry{Path: added, Letter: 'A'}, RevertLines, nil, map[int]bool{1: true})
		},
		"folder": func(root string) error { return Discard(root, Entry{Path: "dir"}) },
		"all":    DiscardTracked,
	} {
		for _, commits := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, commits %v", how, commits), func(t *testing.T) {
				root := repo(t)
				staged := filepath.Join(root, "dir", "staged.txt")

				mustWrite(t, staged, "one\n")
				mustGit(t, root, "add", ".")

				if commits {
					mustGit(t, root, "commit", "-qm", "base")
				}

				mustWrite(t, staged, "two\n")
				mustWrite(t, filepath.Join(root, added), "mine\n")
				mustGit(t, root, "add", "-N", ".")

				must(t, "discard", discard(root))

				if got := mustRead(t, filepath.Join(root, added)); got != "mine\n" {
					t.Fatalf("the new file reads %q", got)
				}

				want := []Entry{{Path: added, Letter: 'U'}}
				if how == "alone" || how == "lines" {
					want = append([]Entry{{Path: "dir/staged.txt", Letter: 'M'}}, want...)
				}

				if st, _ := Stat(root); !slices.Equal(st.Changes, want) {
					t.Fatalf("changes left: %+v, want %+v", st.Changes, want)
				}
			})
		}
	}
}

// TestUncommitted reads every kind of change with its state: a file staged in
// part is two patches, an untracked one reads as added, a conflict is against
// our side, a renamed one has its new name, and a name with quotes and " b/"
// in it is still that file's.
func TestUncommitted(t *testing.T) {
	root := repo(t)
	odd := "q\"č b/x b.txt"

	mustWrite(t, filepath.Join(root, "both.txt"), "1\n2\n3\n")
	mustWrite(t, filepath.Join(root, "old.txt"), "a\nb\nc\nd\n")
	mustWrite(t, filepath.Join(root, "fight.txt"), "base\n")
	mustWrite(t, filepath.Join(root, odd), "x\n")
	mustGit(t, root, "add", ".")
	mustGit(t, root, "commit", "-qm", "base")
	mustGit(t, root, "checkout", "-qb", "feat")
	mustWrite(t, filepath.Join(root, "fight.txt"), "theirs\n")
	mustGit(t, root, "commit", "-qam", "theirs")
	mustGit(t, root, "checkout", "-q", "main")
	mustWrite(t, filepath.Join(root, "fight.txt"), "ours\n")
	mustGit(t, root, "commit", "-qam", "ours")

	if _, err := Run(root, "merge", "feat"); err == nil {
		t.Fatal("the merge must conflict")
	}

	mustGit(t, root, "mv", "old.txt", "new.txt")
	mustWrite(t, filepath.Join(root, "both.txt"), "one\n2\n3\n")
	mustGit(t, root, "add", "both.txt")
	mustWrite(t, filepath.Join(root, "both.txt"), "one\n2\nthree")
	mustWrite(t, filepath.Join(root, odd), "x\ny\n")
	mustWrite(t, filepath.Join(root, "dir", "fresh.txt"), "n1\nn2")
	mustWrite(t, filepath.Join(root, "bin"), "a\x00b")
	mustWrite(t, filepath.Join(root, "empty"), "")

	st, err := Stat(root)
	must(t, "stat", err)

	ps, err := Uncommitted(root, st, true)
	must(t, "uncommitted", err)

	var got []string
	for _, p := range ps {
		got = append(got, fmt.Sprintf("%c %v %s", p.Letter, p.Staged, p.Path))
	}

	want := []string{
		"! false fight.txt", "U false bin", "M false both.txt", "U false dir/fresh.txt", "U false empty", "M false " + odd,
		"M true both.txt", "R true new.txt",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("patches\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	for i, text := range map[int]string{
		0: "+>>>>>>> feat\n", 1: "Binary files /dev/null and b/bin differ\n", 2: "-3\n+three\n\\ No newline at end of file\n",
		3: "@@ -0,0 +1,2 @@\n+n1\n+n2\n\\ No newline at end of file\n", 5: "+y\n", 6: "-1\n+one\n",
	} {
		if !strings.Contains(ps[i].Text, text) || strings.Count(ps[i].Text, "diff --git ") != 1 || strings.Contains(ps[i].Text, "Unmerged") {
			t.Errorf("%s: patch\n%s\nwithout %q", got[i], ps[i].Text, text)
		}
	}

	for _, i := range []int{2, 5, 6} { // as Stage Selected Ranges reads it again
		if text, err := EntryPatch(root, ps[i].Entry, true); err != nil || text != ps[i].Text {
			t.Errorf("%s read alone: %v\n%s", got[i], err, text)
		}
	}

	// A status read before the last change: nothing is left out, only not told.
	ps, err = Uncommitted(root, Status{}, false)
	must(t, "uncommitted", err)

	if len(ps) != 5 || ps[0].Path != "both.txt" || ps[0].Letter != 0 || !ps[4].Staged {
		t.Fatalf("without a status: %+v", ps)
	}
}

// TestUncommittedOddFiles: a repository of its own, a symlink and a file that
// became one do not stop the others, and two patches of one file are not one
// to stage lines of.
func TestUncommittedOddFiles(t *testing.T) {
	root := repo(t)
	mustWrite(t, filepath.Join(root, "was"), "file\n")
	mustGit(t, root, "add", ".")
	mustGit(t, root, "commit", "-qm", "base")
	must(t, "remove", os.Remove(filepath.Join(root, "was")))
	must(t, "symlink", os.Symlink("target", filepath.Join(root, "was")))
	must(t, "symlink", os.Symlink("nowhere", filepath.Join(root, "link")))
	mustMkdir(t, filepath.Join(root, "sub"))
	mustGit(t, filepath.Join(root, "sub"), "init", "-q")

	ps, err := Uncommitted(root, Status{Changes: []Entry{{Path: "was", Letter: 'T'}, {Path: "link", Letter: 'U'}, {Path: "sub/", Letter: 'U'}, {Path: "gone", Letter: 'U'}}}, true)
	must(t, "uncommitted", err)

	if len(ps) != 5 || !strings.HasSuffix(ps[1].Text, "+nowhere\n\\ No newline at end of file\n") || !strings.Contains(ps[2].Text, "a repository of its own") ||
		ps[3].Path != "was" || ps[4].Path != "was" {
		t.Fatalf("patches: %+v", ps)
	}

	if _, err := EntryPatch(root, ps[3].Entry, true); err == nil {
		t.Fatal("a file and a symlink are two changes")
	}
}

// TestStatusEqual: a field Equal forgot would keep a change off the screen.
func TestStatusEqual(t *testing.T) {
	full := Status{
		Branch: "main", Upstream: "origin/main", NoRemote: true, Ahead: 1, Behind: 2, Op: "merge", MergeMsg: "x",
		Staged: []Entry{{Path: "a"}}, Changes: []Entry{{Path: "b"}}, Conflicts: []Entry{{Path: "c"}}, Ignored: []string{"d"},
	}

	if same := full; !full.Equal(same) {
		t.Fatal("not equal to itself")
	}

	for i := range reflect.TypeFor[Status]().NumField() {
		other := full
		reflect.ValueOf(&other).Elem().Field(i).SetZero()

		if full.Equal(other) {
			t.Errorf("a changed %s reads as the same status", reflect.TypeFor[Status]().Field(i).Name)
		}
	}
}

// TestDiffIsPlain: a diff tool, or colors, the person's config sets reach no
// diff pando reads.
func TestDiffIsPlain(t *testing.T) {
	root := repo(t)
	mustWrite(t, filepath.Join(root, "a.txt"), "one\ntwo\n")
	mustWrite(t, filepath.Join(root, ".gitattributes"), "*.txt diff=tool\n")
	mustGit(t, root, "add", "-A")
	mustGit(t, root, "commit", "-qm", "first")
	mustWrite(t, filepath.Join(root, "a.txt"), "one\nstaged\n")
	mustGit(t, root, "commit", "-qam", "second")
	mustWrite(t, filepath.Join(root, "a.txt"), "one\nstaged\nmore\n")
	mustGit(t, root, "add", "-A")
	mustWrite(t, filepath.Join(root, "a.txt"), "one\nstaged\nmore\nworking\n")
	mustWrite(t, filepath.Join(root, "new.txt"), "new\n")

	read := func() []string {
		var out []string

		for _, e := range []Entry{{Path: "a.txt", Letter: 'M'}, {Path: "a.txt", Letter: 'M', Staged: true}, {Path: "new.txt", Letter: 'U'}} {
			text, err := Diff(root, e, true)
			must(t, "diff", err)

			out = append(out, text)
		}

		st, err := Stat(root)
		must(t, "stat", err)

		all, err := Uncommitted(root, st, true)
		must(t, "uncommitted", err)

		commit, err := Show(root, "HEAD", false)
		must(t, "show", err)

		revs, err := Revisions(root, "a.txt")
		must(t, "revisions", err)

		for _, r := range revs {
			text, err := RevisionDiff(root, r, true)
			must(t, "revision", err)

			out = append(out, text)
		}

		return append(out, commit, fmt.Sprint(all))
	}

	want := read()

	for _, kv := range [][2]string{{"color.ui", "always"}, {"color.diff", "always"}, {"diff.external", "false"}, {"diff.tool.command", "false"}} {
		mustGit(t, root, "config", kv[0], kv[1])

		if got := read(); !slices.Equal(got, want) {
			t.Errorf("with %s=%s: %q", kv[0], kv[1], got)
		}
	}
}

// TestNamesRemote: only a remote with a URL in the repository's own file
// spares asking git, from a linked worktree too.
func TestNamesRemote(t *testing.T) {
	root := repo(t)
	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "first")

	linked := filepath.Join(t.TempDir(), "linked")
	mustGit(t, root, "worktree", "add", "-q", linked)

	for _, c := range []struct {
		config string
		want   bool
	}{
		{"[remote \"x\"]\n\tfetch = +refs/heads/*:refs/remotes/x/*\n", false},
		{"[remote \"x\"]\n\turl =\n", false},
		{"[url \"a\"]\n\turl = b\n[branch \"main\"]\n\tremote = x\n", false},
		{"[remote \"x\"]\n\tfetch = a\n\turl = /somewhere\n", true},
	} {
		mustWrite(t, filepath.Join(root, ".git", "config"), "[core]\n\tbare = false\n"+c.config)

		if got := [2]bool{namesRemote(root), namesRemote(linked)}; got != [2]bool{c.want, c.want} {
			t.Errorf("%q: %v, want %v", c.config, got, c.want)
		}

		if c.want {
			continue
		}

		if st, err := Stat(linked); err != nil || !st.NoRemote {
			t.Errorf("%q: %+v, %v", c.config, st, err)
		}
	}
}

// TestHasHeadPacked: a branch git packed has no file of its own and still
// has a commit.
func TestHasHeadPacked(t *testing.T) {
	root := repo(t)
	if hasHead(root) {
		t.Fatal("an unborn branch has no commit")
	}

	mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "first")

	loose := hasHead(root)

	mustGit(t, root, "pack-refs", "--all", "--prune")

	if !loose || !hasHead(root) {
		t.Fatal("the branch has a commit, its file or not")
	}

	mustGit(t, root, "checkout", "-q", "--orphan", "mai")

	if hasHead(root) {
		t.Fatal("a branch another's name begins with has no commit")
	}
}

// FuzzSplitPatches: whatever git prints, every line but the conflicts' notes
// before the first header is in one part, once.
func FuzzSplitPatches(f *testing.F) {
	f.Add("diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\ndiff --git a/y b/y\nBinary files a/y and b/y differ\n")
	f.Add("* Unmerged path f\ndiff --git \"a/q\\\"\" \"b/q\\\"\"\nold mode 100644\nnew mode 100755\n")
	f.Add("diff --git a/old b/new\nrename from old\nrename to new\n")
	f.Add("diff --git \ndiff --git a\n")

	f.Fuzz(func(t *testing.T, out string) {
		at := 0
		if !strings.HasPrefix(out, "diff --git ") {
			if at = strings.Index(out, "\ndiff --git ") + 1; at == 0 {
				at = len(out)
			}
		}

		want := 0

		for line := range strings.Lines(out[at:]) {
			if !strings.HasPrefix(line, "* Unmerged path ") {
				want += len(line)
			}
		}

		got := 0

		for path, parts := range splitPatches(out) {
			for _, p := range parts {
				got += len(p)

				if !strings.HasPrefix(p, "diff --git ") {
					t.Fatalf("%q: part %q", path, p)
				}
			}
		}

		if got != want {
			t.Fatalf("%d bytes in the parts, want %d", got, want)
		}
	})
}

// TestListFilesKeepsTheTracked: a pile of untracked files over the limit does
// not push the repository's own out of the list.
func TestListFilesKeepsTheTracked(t *testing.T) {
	root := t.TempDir()
	mustGit(t, root, "init", "-q")

	for _, f := range []string{"a.go", "z z.go"} {
		mustWrite(t, filepath.Join(root, f), "x\n")
	}

	mustGit(t, root, "add", "-A")

	for _, f := range []string{"n1", "n2", "n3"} {
		mustWrite(t, filepath.Join(root, "new", f), "x\n")
	}

	for limit, want := range map[int][]string{
		100: {"new/n1", "new/n2", "new/n3", "a.go", "z z.go"},
		3:   {"new/n1", "a.go", "z z.go"},
		1:   {"a.go"},
	} {
		if got := ListFiles(root, limit); !slices.Equal(got, want) {
			t.Errorf("limit %d: %q, want %q", limit, got, want)
		}
	}
}

// FuzzApplyLines changes a file from old to now in a real repository and
// stages, unstages or reverts the changed lines mask picks. What comes of it is
// what git makes of a patch of just those lines; all of them give the other
// side whole.
func FuzzApplyLines(f *testing.F) {
	root := f.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "t"}, {"config", "user.email", "t@t"}, {"config", "core.autocrlf", "false"}} {
		if _, err := Run(root, args...); err != nil {
			f.Fatal(err)
		}
	}

	f.Add("one\ntwo\nthree\n", "one\nTWO\nthree\nfour\n", uint64(1), uint8(0))
	f.Add("a\nb\nc", "a\nB\nc", uint64(3), uint8(1))
	f.Add("a\r\nb\r\n", "b\r\n\\ No newline\n", ^uint64(0), uint8(2))
	f.Add("-- x\n@@ y\n", "++ x\n@@ y\n\n", uint64(5), uint8(1))

	f.Fuzz(func(t *testing.T, old, now string, mask uint64, what uint8) {
		if old == "" || now == "" || old == now || strings.Contains(old+now, "\x00") || strings.Count(old+now, "\n") > 60 {
			return
		}

		path := filepath.Join(root, "f")
		index := func() string {
			out, err := Run(root, "cat-file", "blob", ":f")
			must(t, "read the index", err)

			return out
		}

		mustWrite(t, path, old)
		mustGit(t, root, "add", "f")

		op, e, side := LineOp(what%3), Entry{Path: "f", Letter: 'M'}, []string{"diff", fullContext}
		if op == UnstageLines {
			mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "x")
		}

		mustWrite(t, path, now)

		if op == UnstageLines {
			mustGit(t, root, "add", "f")

			e.Staged, side = true, append(side, "--cached")
		}

		diff, err := Run(root, side...)
		must(t, "diff", err)

		if strings.Contains(diff, "\nBinary files ") {
			return
		}

		// The patch of the lines picked: a removed one left out is there on
		// both sides, an added one on neither, and the other way round where
		// it is undone.
		var part strings.Builder

		dels, adds := map[int]bool{}, map[int]bool{}
		oldNo, newNo, n, all, body := 1, 1, 0, true, false

		for line := range strings.Lines(diff) {
			if !body || line[0] == ' ' || line[0] == '\\' {
				body = body || strings.HasPrefix(line, "@@")
				if body && line[0] == ' ' {
					oldNo, newNo = oldNo+1, newNo+1
				}

				part.WriteString(line)

				continue
			}

			picked := mask>>(n%64)&1 == 1
			all = all && picked
			n++

			if line[0] == '-' {
				dels[oldNo] = picked
				oldNo++
			} else {
				adds[newNo] = picked
				newNo++
			}

			switch {
			case picked:
				part.WriteString(line)
			case line[0] == '-' == (op == StageLines):
				part.WriteString(" " + line[1:])
			}
		}

		must(t, "apply lines", ApplyLines(root, e, op, dels, adds))

		got := index()
		if op == RevertLines {
			got = mustRead(t, path)
		}

		from, to := old, now
		if op != StageLines {
			from, to = now, old
		}

		want := from

		switch {
		case all:
			want = to
		case !strings.HasSuffix(old, "\n") || !strings.HasSuffix(now, "\n"):
			return // a line without its newline cannot come before another in a patch
		case slices.Contains(slices.Collect(maps.Values(dels)), true) || slices.Contains(slices.Collect(maps.Values(adds)), true):
			mustWrite(t, path, from)
			mustGit(t, root, "add", "f")

			args := []string{"apply", "--cached", "--recount", "--unidiff-zero"}
			if op != StageLines {
				args = append(args, "-R")
			}

			if _, err := run(root, strings.NewReader(part.String()), nil, append(args, "-")...); err != nil {
				t.Fatalf("git takes no\n%s: %v", part.String(), err)
			}

			want = index()
		}

		if got != want {
			t.Fatalf("op %d of %b from %q to %q: %q, want %q\n%s", op, mask, old, now, got, want, part.String())
		}
	})
}

// FuzzPaths gives files any name git takes: the status and the patch of a
// change and of a rename name them as they are.
func FuzzPaths(f *testing.F) {
	root := f.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"config", "user.name", "t"}, {"config", "user.email", "t@t"}} {
		if _, err := Run(root, args...); err != nil {
			f.Fatal(err)
		}
	}

	f.Add("a b/c.txt", "x b/x b/x")
	f.Add("q\"\\\t\n", "č")
	f.Add("x", "\xff č")
	f.Add(" -> ", "?? x")

	f.Fuzz(func(t *testing.T, changed, moved string) {
		for _, name := range []string{changed, moved} {
			if !filepath.IsLocal(name) || filepath.Clean(name) != name || len(name) > 100 || name == "." ||
				strings.Contains(name, "\x00") || strings.Contains(strings.ToLower(name), "git") {
				return
			}

			if runtime.GOOS == "darwin" && !utf8.ValidString(name) { // its file system takes no such name
				return
			}
		}

		if changed+"/" == moved[:min(len(changed)+1, len(moved))] || moved+"/" == changed[:min(len(moved)+1, len(changed))] || changed == moved ||
			changed == "was" || moved == "was" || strings.HasPrefix(changed+"\x00"+moved, "was/") || strings.HasPrefix(moved, "was/") {
			return
		}

		mustGit(t, root, "read-tree", "--empty")
		mustGit(t, root, "clean", "-dfqx")
		mustWrite(t, filepath.Join(root, changed), "one\n")
		mustWrite(t, filepath.Join(root, "was"), "some\nlines\nto\nfind\n")
		mustGit(t, root, "add", "-A")
		mustGit(t, root, "commit", "-q", "--allow-empty", "-m", "x")
		mustWrite(t, filepath.Join(root, changed), "two\n")
		mustMkdir(t, filepath.Dir(filepath.Join(root, moved)))
		must(t, "rename", os.Rename(filepath.Join(root, "was"), filepath.Join(root, moved)))
		mustGit(t, root, "add", "--", literal("was"), literal(moved))

		st, err := Stat(root)
		must(t, "status", err)

		want := Status{Staged: []Entry{{Path: moved, Orig: "was", Letter: 'R', Staged: true}}, Changes: []Entry{{Path: changed, Letter: 'M'}}}
		if !slices.Equal(st.Staged, want.Staged) || !slices.Equal(st.Changes, want.Changes) {
			t.Fatalf("status %+v %+v, want %+v", st.Staged, st.Changes, want)
		}

		ps, err := Uncommitted(root, st, false)
		must(t, "patches", err)

		if len(ps) != 2 || ps[0].Entry != want.Changes[0] || !strings.Contains(ps[0].Text, "\n+two\n") || ps[1].Entry != want.Staged[0] {
			t.Fatalf("patches %+v", ps)
		}
	})
}

func TestOrigin(t *testing.T) {
	dir := repo(t)
	if got := Origin(dir); got != "" {
		t.Fatalf("a repository with no origin has %q", got)
	}

	mustGit(t, dir, "remote", "add", "origin", "https://me:token@example.com/a/b.git")

	if got := Origin(dir); got != "example.com/a/b" {
		t.Fatalf("origin %q", got)
	}

	for _, remote := range []string{"", "/srv/b.git", "../b", "./a:b", "file:///srv/b.git", `C:\src\b`, "C:/src/b", "https://example.com", "host:", "://"} {
		if got := repository(remote); got != "" {
			t.Errorf("%q names the repository %q, want none", remote, got)
		}
	}
}

// FuzzRepository: every way to write one repository's url reads the same,
// without the user and the token in it.
func FuzzRepository(f *testing.F) {
	f.Add("example.com", "a/b")
	f.Add("git", "group/sub/repo.git.x")
	f.Add("h.io", "~me/x@y")

	host, path := regexp.MustCompile(`^[a-z0-9][a-z0-9.-]+$`), regexp.MustCompile(`^[\w~][\w~.@/-]*\w$`)

	f.Fuzz(func(t *testing.T, h, p string) {
		if !host.MatchString(h) || !path.MatchString(p) || strings.HasSuffix(p, ".git") { // its .git goes too
			t.Skip()
		}

		for _, remote := range []string{
			"git@" + h + ":" + p + ".git", h + ":" + p, h + ":/" + p + "/", "ssh://git@" + h + ":2222/" + p + ".git",
			"https://" + h + "/" + p, "https://me:token@" + h + "/" + p + ".git",
		} {
			if got := repository(remote); got != h+"/"+p {
				t.Errorf("%q names %q, want %q", remote, got, h+"/"+p)
			}
		}
	})
}

// TestUntrackedUnderAnotherName: a clone's folder is node_modules on a disk that
// opens one name for another, as macOS and Windows do, whatever name git tracks
// it under. On others nothing is there.
func TestUntrackedUnderAnotherName(t *testing.T) {
	for _, c := range []struct {
		dir   string
		paths []string
	}{
		{"", []string{"Node_Modules/.bin/gopls"}},
		{"", []string{"node_moduleſ/.bin/gopls"}},
		{"Pkg", []string{"Pkg/main.go", "pkg/node_modules/.bin/gopls"}},
	} {
		root := repo(t)
		mustWrite(t, filepath.Join(root, "f"), "")

		blob, err := Run(root, "hash-object", "-w", "f")
		must(t, "hash-object", err)

		for _, path := range c.paths {
			mustGit(t, root, "update-index", "--add", "--cacheinfo", "100755,"+strings.TrimSpace(blob)+","+path)
		}

		mustGit(t, root, "checkout-index", "-a")

		if Untracked(filepath.Join(root, c.dir), "node_modules") {
			t.Errorf("%q in git: node_modules is untracked", c.paths)
		}
	}
}

// TestUntracked: only what git knows nothing of, in a repository, came from no
// clone. A link in git counts as the folder, and a bare repository planted in
// the tree neither answers nor runs.
func TestUntracked(t *testing.T) {
	install := func(dir string) { mustWrite(t, filepath.Join(dir, "node_modules", ".bin", "tsc"), "") }

	for name, c := range map[string]struct {
		setup func(root string)
		want  bool
	}{
		"installed": {func(string) {}, true},
		"ignored": {func(root string) {
			mustWrite(t, filepath.Join(root, ".gitignore"), "node_modules\n")
			mustGit(t, root, "add", ".")
		}, true},
		"in git": {func(root string) { mustGit(t, root, "add", ".") }, false},
		"a file of it in git": {func(root string) {
			mustWrite(t, filepath.Join(root, "node_modules", ".bin", "gopls"), "")
			mustGit(t, root, "add", "node_modules/.bin/gopls")
		}, false},
		"a link in git": {func(root string) {
			if err := os.Rename(filepath.Join(root, "node_modules"), filepath.Join(root, "vendor")); err != nil {
				t.Fatal(err)
			}

			if err := os.Symlink("vendor", filepath.Join(root, "node_modules")); err != nil {
				t.Fatal(err)
			}

			mustGit(t, root, "add", "node_modules")
		}, false},
	} {
		root := repo(t)
		install(root)
		c.setup(root)

		if got := Untracked(root, "node_modules"); got != c.want {
			t.Errorf("%s: untracked %v", name, got)
		}
	}

	plain := t.TempDir()
	install(plain)

	if Untracked(plain, "node_modules") {
		t.Error("in no repository")
	}

	root, ran := repo(t), filepath.Join(t.TempDir(), "ran")
	bare := filepath.Join(root, "pkg")
	install(bare)
	mustWrite(t, filepath.Join(bare, "HEAD"), "ref: refs/heads/main\n")
	mustWrite(t, filepath.Join(bare, "config"), "[core]\n\trepositoryformatversion = 0\n\tbare = false\n\tworktree = .\n\tfsmonitor = \"touch '"+ran+"'; false\"\n")
	mustMkdir(t, filepath.Join(bare, "objects"))
	mustMkdir(t, filepath.Join(bare, "refs"))

	if Untracked(bare, "node_modules") {
		t.Error("a planted repository answered")
	}

	if _, err := os.Stat(ran); err == nil {
		t.Error("a planted repository's config ran")
	}
}
