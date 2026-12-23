// Package git wraps the git CLI. No libgit2: every call is `git -C root ...`.
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Error is a command that failed: a git call, a gh one (github.go) or an
// agent's (Suggest).
// Stderr is what it printed; Code is its exit status, or -1 when it never
// ran or a signal killed it.
type Error struct {
	Args   []string // the arguments, without the leading -C dir
	Stderr string
	Code   int
	err    error // the *exec.ExitError, or why the command could not run
}

// Error is the command's stderr, or the exec error when it printed nothing.
func (e *Error) Error() string {
	if e.Stderr != "" {
		return e.Stderr
	}

	return e.err.Error()
}

// Unwrap returns the exec error, so errors.Is finds context.DeadlineExceeded
// after the 60 s timeout and exec.ErrNotFound when git is missing.
func (e *Error) Unwrap() error { return e.err }

// newError describes a failed command; ctxErr, when set, is the expired
// context that killed it.
func newError(args []string, stderr string, ctxErr, err error) *Error {
	e := &Error{Args: args, Stderr: strings.TrimSpace(stderr), Code: -1, err: err}

	var exit *exec.ExitError
	if errors.As(err, &exit) {
		e.Code = exit.ExitCode()
	}

	if ctxErr != nil {
		e.err = fmt.Errorf("%w: %w", ctxErr, err)
	}

	return e
}

// ExitCode is the exit status behind err: 0 when there is no error, -1 when
// the command never ran, was killed, or did not come from this package.
func ExitCode(err error) int {
	var e *Error
	switch {
	case err == nil:
		return 0
	case errors.As(err, &e):
		return e.Code
	}

	return -1
}

// Run executes `git -C dir args...` and returns its stdout; when git fails
// the error is an *Error carrying its stderr and exit status, and stdout is
// still returned.
func Run(dir string, args ...string) (string, error) { return run(dir, nil, args...) }

// timeout bounds one git, gh or agent invocation.
const timeout = 60 * time.Second

func run(dir string, stdin io.Reader, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	// LANGUAGE=en: git's messages stay English in any locale, for the few
	// that are matched and read, as VS Code's are.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LANGUAGE=en")
	cmd.Stdin = stdin

	var out, errb bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return out.String(), newError(args, errb.String(), ctx.Err(), err)
	}

	return out.String(), nil
}

// Root returns the top-level of the repository containing dir. Git writes it
// with forward slashes everywhere, Git for Windows too.
func Root(dir string) (string, error) {
	out, err := Run(dir, "rev-parse", "--show-toplevel")
	return filepath.FromSlash(strings.TrimSpace(out)), err
}

// CommonDir is the git directory the worktrees of the repository containing
// dir share, "" outside one. It reads git's own files rather than run git, so
// the daemon can ask while it holds its lock.
func CommonDir(dir string) string {
	for ; ; dir = filepath.Dir(dir) {
		dotGit := filepath.Join(dir, ".git")

		st, err := os.Stat(dotGit)
		if err != nil {
			if filepath.Dir(dir) == dir {
				return ""
			}

			continue
		}

		if st.IsDir() {
			return dotGit
		}

		b, _ := os.ReadFile(dotGit) // a linked worktree's: "gitdir: <its directory in the repository>"

		gitDir := under(dir, strings.TrimPrefix(string(b), "gitdir:"))

		b, err = os.ReadFile(filepath.Join(gitDir, "commondir"))
		if err != nil { // a submodule's, which shares none
			return gitDir
		}

		return under(gitDir, string(b))
	}
}

// under is path as git wrote it in a file, relative to dir unless absolute.
func under(dir, path string) string {
	path = filepath.FromSlash(strings.TrimSpace(path))
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}

	return filepath.Join(dir, path)
}

// MainRoot returns the main worktree of the repository containing dir, so a
// linked worktree resolves to the project it belongs to.
func MainRoot(dir string) (string, error) {
	out, err := Run(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}

	if common := strings.TrimSpace(out); filepath.Base(common) == ".git" {
		return filepath.Dir(common), nil
	}

	return Root(dir)
}

// Entry is one path from git status, with the porcelain letter that put it
// in its section.
type Entry struct {
	Path   string // relative to repo root
	Orig   string // rename source
	Letter byte   // M A D R C U(ntracked) !(conflict)
	Staged bool
	XY     string // conflicts only: the porcelain pair (UU AA DD AU UA DU UD)
}

// Status is one parse of git status: the branch with its tracking counts,
// the paths grouped as VS Code groups them, and any operation in progress.
type Status struct {
	Branch    string
	Upstream  string
	Ahead     int
	Behind    int
	Staged    []Entry
	Changes   []Entry
	Conflicts []Entry  // VS Code's Merge Changes group
	Ignored   []string // what .gitignore matches: an ignored directory once, not what it holds
	Op        string   // "merge", "rebase" or "cherry-pick" while one is in progress
	// MergeMsg is the message git prepared for the merge or cherry-pick in
	// progress, comments dropped: VS Code's message box value then.
	MergeMsg string
}

// Stat runs `git status --porcelain --branch` over root and adds the
// operation in progress. The ignored paths come in the same walk: a second
// status for them would walk the worktree again, which on a large one is
// most of what a refresh costs.
func Stat(root string) (Status, error) {
	out, err := Run(root, "status", "--porcelain", "-z", "--branch", "--renames", "--untracked-files=all", "--ignored=matching")
	if err != nil {
		return Status{}, err
	}

	s := parseStatus(out)
	s.Op, s.MergeMsg = operation(root)

	return s, nil
}

// operation names the merge, rebase or cherry-pick in progress, as VS Code
// reads MERGE_HEAD, rebase-merge / rebase-apply and CHERRY_PICK_HEAD, with
// the MERGE_MSG git wrote for it. The files live in the worktree's own git
// dir, so linked worktrees work.
func operation(root string) (op, msg string) {
	dir, err := gitDir(root)
	if err != nil {
		return "", ""
	}

	op = operationIn(dir)
	if op == "merge" || op == "cherry-pick" {
		b, _ := os.ReadFile(filepath.Join(dir, "MERGE_MSG")) // none: no message to offer
		msg = mergeMessage(string(b))
	}

	return op, msg
}

// gitDirs are the git dirs gitDir found, by root, with the stamp of the
// root's .git they were found under: every refresh asks again, and only a
// worktree removed and added back moves one.
var gitDirs sync.Map

// foundDir is a gitDirs entry.
type foundDir struct{ dir, dotGit string }

// gitDir is root's own git dir, a linked worktree's included.
func gitDir(root string) (string, error) {
	dotGit := ""
	if st, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		dotGit = st.ModTime().String() + " " + strconv.FormatInt(st.Size(), 10)
	}

	if v, ok := gitDirs.Load(root); ok {
		if f := v.(foundDir); f.dotGit == dotGit { //nolint:forcetypeassert // only gitDir stores, and only foundDir
			return f.dir, nil
		}
	}

	out, err := Run(root, "rev-parse", "--path-format=absolute", "--git-dir")
	if err != nil {
		return "", err
	}

	d := strings.TrimSpace(out)
	gitDirs.Store(root, foundDir{d, dotGit})

	return d, nil
}

// IndexStamp tells root's index apart from what it was: its time and size,
// "" when there is none. A stage that leaves the status as it was (another
// hunk of a file already partly staged) still moves it.
func IndexStamp(root string) string {
	dir, err := gitDir(root)
	if err != nil {
		return ""
	}

	st, err := os.Stat(filepath.Join(dir, "index"))
	if err != nil {
		return ""
	}

	return strconv.FormatInt(st.ModTime().UnixNano(), 36) + " " + strconv.FormatInt(st.Size(), 36)
}

// mergeMessage is a MERGE_MSG as `git commit` would clean it up: comment
// lines ("# Conflicts:") dropped, surrounding blank lines trimmed.
func mergeMessage(s string) string {
	var lines []string

	for l := range strings.SplitSeq(s, "\n") {
		if !strings.HasPrefix(l, "#") {
			lines = append(lines, strings.TrimRight(l, " \t\r"))
		}
	}

	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func operationIn(dir string) string {
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return err == nil
	}
	switch {
	case exists("MERGE_HEAD"):
		return "merge"
	case exists("rebase-merge"), exists("rebase-apply"):
		return "rebase"
	case exists("CHERRY_PICK_HEAD"):
		return "cherry-pick"
	}

	return ""
}

// ConflictText describes a conflict's porcelain pair the way VS Code's
// tooltip does ("Conflict: Both Modified").
func ConflictText(xy string) string {
	switch xy {
	case "UU":
		return "both modified"
	case "AA":
		return "both added"
	case "DD":
		return "both deleted"
	case "AU":
		return "added by us"
	case "UA":
		return "added by them"
	case "DU":
		return "deleted by us"
	case "UD":
		return "deleted by them"
	}

	return "conflict"
}

// conflictMarkers is VS Code's test for an unresolved file.
var conflictMarkers = regexp.MustCompile(`(?m)^<{7}\s|^={7}$|^>{7}\s`)

// HasConflictMarkers reports whether the working tree file still holds
// <<<<<<< / ======= / >>>>>>> lines. A missing file has none.
func HasConflictMarkers(root, path string) bool {
	b, err := os.ReadFile(filepath.Join(root, path))
	return err == nil && conflictMarkers.Match(b)
}

// parseStatus parses `git status --porcelain -z --branch`.
func parseStatus(raw string) Status {
	var s Status

	parts := strings.Split(raw, "\x00")
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if len(p) < 4 {
			// "XY path": shorter than that it carries no path, and an entry
			// with an empty one would name the repository root itself.
			continue
		}

		if strings.HasPrefix(p, "## ") {
			parseBranch(&s, p[3:])
			continue
		}

		x, y, path := p[0], p[1], p[3:]

		var orig string

		if x == 'R' || x == 'C' {
			i++
			if i < len(parts) {
				orig = parts[i]
			}
		}

		switch {
		case x == '!' && y == '!':
			if p := strings.TrimSuffix(path, "/"); p != "" {
				s.Ignored = append(s.Ignored, p)
			}

		case x == '?':
			s.Changes = append(s.Changes, Entry{Path: path, Letter: 'U'})
		case x == 'U' || y == 'U' || (x == 'A' && y == 'A') || (x == 'D' && y == 'D'):
			s.Conflicts = append(s.Conflicts, Entry{Path: path, Letter: '!', XY: string([]byte{x, y})})
		default:
			if x != ' ' {
				s.Staged = append(s.Staged, Entry{Path: path, Orig: orig, Letter: x, Staged: true})
			}

			if y != ' ' {
				s.Changes = append(s.Changes, Entry{Path: path, Letter: y})
			}
		}
	}

	return s
}

func parseBranch(s *Status, h string) {
	// "main...origin/main [ahead 1, behind 2]" | "No commits yet on main" | "HEAD (no branch)"
	if b, ok := strings.CutPrefix(h, "No commits yet on "); ok {
		s.Branch = b
		return
	}

	head, track, _ := strings.Cut(h, " [")
	s.Branch, s.Upstream, _ = strings.Cut(head, "...")

	for f := range strings.SplitSeq(strings.TrimSuffix(track, "]"), ", ") {
		if n, ok := strings.CutPrefix(f, "ahead "); ok {
			s.Ahead, _ = strconv.Atoi(n)
		}

		if n, ok := strings.CutPrefix(f, "behind "); ok {
			s.Behind, _ = strconv.Atoi(n)
		}
	}
}

// Decorations maps absolute paths to status letters; directories containing
// changes map to '*'. What a .gitignore pattern names maps to 'I', as VS
// Code dims it: an ignored directory (node_modules/), or the files of one a
// pattern only empties (logs/ under *.log), not the directory itself.
func Decorations(root string, st Status) map[string]byte {
	d := map[string]byte{}

	for _, e := range slices.Concat(st.Staged, st.Changes, st.Conflicts) {
		abs := filepath.Join(root, e.Path)
		if prev, ok := d[abs]; !ok || prev == 'I' || e.Letter == '!' {
			d[abs] = e.Letter
		}

		for dir := filepath.Dir(abs); len(dir) > len(root); dir = filepath.Dir(dir) {
			if _, ok := d[dir]; !ok {
				d[dir] = '*'
			}
		}
	}

	for _, rel := range st.Ignored {
		d[filepath.Join(root, rel)] = 'I'
	}

	return d
}

// Discover returns the repo containing dir plus child repos up to two levels down.
func Discover(dir string) []string {
	var roots []string
	if r, err := Root(dir); err == nil {
		roots = append(roots, r)
	}

	var (
		child []string
		walk  func(d string, depth int)
	)

	walk = func(d string, depth int) {
		if depth == 0 {
			return
		}

		ents, _ := os.ReadDir(d)
		for _, e := range ents {
			n := e.Name()
			if !e.IsDir() || strings.HasPrefix(n, ".") || n == "node_modules" || n == "target" || n == "vendor" {
				continue
			}

			p := filepath.Join(d, n)
			if _, err := os.Lstat(filepath.Join(p, ".git")); err == nil {
				child = append(child, p)
			}

			walk(p, depth-1)
		}
	}
	walk(dir, 2)
	slices.Sort(child)

	for _, c := range child {
		if r, err := Root(c); err == nil && !slices.Contains(roots, r) {
			roots = append(roots, r)
		}
	}

	return roots
}

// Stage runs `git add -A` on e, and on its rename source when it has one.
func Stage(root string, e Entry) error {
	args := []string{"add", "-A", "--", e.Path}
	if e.Orig != "" {
		args = append(args, e.Orig)
	}

	_, err := Run(root, args...)

	return err
}

// Unstage runs `git reset` on e, or `git rm --cached` while the repository
// has no commit to reset to.
func Unstage(root string, e Entry) error {
	args := []string{"reset", "-q", "--", e.Path}
	if e.Orig != "" {
		args = append(args, e.Orig)
	}

	if !hasHead(root) {
		args = []string{"rm", "--cached", "-q", "-r", "--", e.Path}
	}

	_, err := Run(root, args...)

	return err
}

// StageAll runs `git add -A` over the whole worktree.
func StageAll(root string) error { _, err := Run(root, "add", "-A"); return err }

// StageTracked stages modifications and deletions of tracked files only.
func StageTracked(root string) error { _, err := Run(root, "add", "-u"); return err }

// StageFiles stages the given repo-relative paths in one call.
func StageFiles(root string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}

	_, err := Run(root, append([]string{"add", "-A", "--"}, paths...)...)

	return err
}

// DiscardTracked reverts every unstaged change to tracked files.
func DiscardTracked(root string) error { _, err := Run(root, "checkout", "--", "."); return err }

// UnstageAll runs `git reset`, or `git rm --cached -r` while the repository
// has no commit to reset to.
func UnstageAll(root string) error {
	if !hasHead(root) {
		_, err := Run(root, "rm", "--cached", "-q", "-r", ".")
		return err
	}

	_, err := Run(root, "reset", "-q")

	return err
}

// Remove deletes a path from the index and the working tree: VS Code's
// "Delete File" answer to a deletion conflict.
func Remove(root string, e Entry) error {
	_, err := Run(root, "rm", "-q", "--", e.Path)
	return err
}

// Discard reverts an unstaged change; untracked files are deleted.
func Discard(root string, e Entry) error {
	if e.Letter == 'U' {
		return os.RemoveAll(filepath.Join(root, e.Path))
	}

	_, err := Run(root, "checkout", "--", e.Path)

	return err
}

// DeleteUntracked deletes untracked paths, VS Code's Discard All Untracked
// Changes: they are in no commit, so nothing brings them back. A path that
// would leave root is refused, not followed.
func DeleteUntracked(root string, paths []string) error {
	for _, p := range paths {
		if !filepath.IsLocal(p) {
			return fmt.Errorf("refusing to delete %q outside the repository", p)
		}

		if err := os.RemoveAll(filepath.Join(root, p)); err != nil {
			return err
		}
	}

	return nil
}

// LineOp moves selected diff lines between the working tree, the index and HEAD.
type LineOp int

// Where ApplyLines moves the selected lines.
const (
	StageLines   LineOp = iota // working tree changes into the index
	UnstageLines               // index changes back to HEAD
	RevertLines                // working tree changes back to the index
)

// ApplyLines stages, unstages or reverts the selected changes of e's diff:
// deletions by old line number, additions by new line number. Like VS Code
// it rebuilds the whole target file from a full-context diff instead of
// editing patches, so there are no hunk offsets to get wrong.
func ApplyLines(root string, e Entry, op LineOp, dels, adds map[int]bool) error {
	args := []string{"diff", "--no-ext-diff", "--no-color", fullContext}
	if op == UnstageLines {
		args = append(args, "--cached")
	}

	diff, err := Run(root, append(args, "--", e.Path)...)
	if err != nil {
		return err
	}

	content, err := pickLines(diff, dels, adds, op == StageLines)
	if err != nil {
		return fmt.Errorf("%s: %w", e.Path, err)
	}

	if op != RevertLines {
		return writeIndex(root, e.Path, content)
	}
	// ponytail: written as git sees it, without smudge filters (CRLF, LFS).
	path, mode := filepath.Join(root, e.Path), os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}

	return os.WriteFile(path, []byte(content), mode)
}

// pickLines rebuilds one side of a single-hunk, full-context diff: fromOld
// starts from the old version and applies the selected changes, otherwise it
// starts from the new version and undoes them.
func pickLines(diff string, dels, adds map[int]bool, fromOld bool) (string, error) {
	var b strings.Builder

	oldNo, newNo, hunks := 0, 0, 0
	kept, noEOL := false, -1

	for _, line := range strings.Split(strings.TrimSuffix(diff, "\n"), "\n") {
		if strings.HasPrefix(line, "@@") {
			f := strings.Fields(line)

			hunks++
			if hunks > 1 || len(f) < 3 {
				return "", errors.New("unexpected diff hunks")
			}

			oldNo, _ = strconv.Atoi(strings.SplitN(f[1][1:], ",", 2)[0])

			newNo, _ = strconv.Atoi(strings.SplitN(f[2][1:], ",", 2)[0])
			if oldNo > 1 || newNo > 1 {
				return "", errors.New("diff does not start at the first line")
			}

			continue
		}

		if hunks == 0 {
			continue
		}

		if line == "" { // diff.suppressBlankEmpty
			line = " "
		}

		switch line[0] {
		case ' ':
			kept = true
			oldNo++
			newNo++

		case '-':
			kept = dels[oldNo] != fromOld
			oldNo++

		case '+':
			kept = adds[newNo] == fromOld
			newNo++

		case '\\': // "\ No newline at end of file" belongs to the line before
			if kept {
				noEOL = b.Len()
			}

			continue

		default:
			continue
		}

		if kept {
			b.WriteString(line[1:])
			b.WriteByte('\n')
		}
	}

	if hunks == 0 {
		return "", errors.New("no text changes")
	}

	s := b.String()
	if noEOL == len(s) && s != "" {
		s = s[:len(s)-1]
	}

	return s, nil
}

// writeIndex stores content as path's staged version, keeping its file mode.
func writeIndex(root, path, content string) error {
	mode := "100644"
	if out, _ := Run(root, "ls-files", "-s", "--", path); len(strings.Fields(out)) > 0 {
		mode = strings.Fields(out)[0]
	}

	sha, err := run(root, strings.NewReader(content), "hash-object", "-w", "--no-filters", "--stdin")
	if err != nil {
		return err
	}

	_, err = Run(root, "update-index", "--add", "--cacheinfo", mode+","+strings.TrimSpace(sha)+","+path)

	return err
}

// Ref is a branch, remote branch or tag with its latest commit.
type Ref struct {
	Name, Kind, When, Author, Hash, Subject string // Kind: branch, remote or tag
	Head                                    bool   // the checked-out branch
}

// Refs lists branches, remote branches and tags, most recent first.
func Refs(root string) ([]Ref, error) {
	out, err := Run(root, "for-each-ref", "--sort=-creatordate",
		"--format=%(refname)%00%(refname:short)%00%(creatordate:relative)%00%(authorname)%00%(objectname:short)%00%(subject)%00%(HEAD)",
		"refs/heads", "refs/remotes", "refs/tags")
	if err != nil {
		return nil, err
	}

	var refs []Ref

	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Split(line, "\x00")
		if len(f) < 7 || strings.HasSuffix(f[0], "/HEAD") {
			continue
		}

		r := Ref{Name: f[1], Kind: "tag", When: f[2], Author: f[3], Hash: f[4], Subject: f[5], Head: f[6] == "*"}
		switch {
		case strings.HasPrefix(f[0], "refs/heads/"):
			r.Kind = "branch"
		case strings.HasPrefix(f[0], "refs/remotes/"):
			r.Kind = "remote"
		}

		refs = append(refs, r)
	}

	return refs, nil
}

// Checkout switches to a branch, a remote branch as a new tracking branch,
// or anything else detached.
func Checkout(root string, r Ref, detach bool) error {
	args := []string{"switch", r.Name}
	switch {
	case detach || r.Kind == "tag":
		args = []string{"switch", "--detach", r.Name}
	case r.Kind == "remote":
		args = []string{"switch", "--track", r.Name}
	}

	_, err := Run(root, args...)

	return err
}

// CreateBranch creates a branch at from (HEAD when "") and switches to it.
func CreateBranch(root, name, from string) error {
	args := []string{"switch", "-c", name}
	if from != "" {
		args = append(args, from)
	}

	_, err := Run(root, args...)

	return err
}

// RenameBranch renames the branch HEAD is on.
func RenameBranch(root, name string) error {
	_, err := Run(root, "branch", "-m", name)
	return err
}

// ErrNotMerged is DeleteBranch's error for a branch not fully merged, which
// only force deletes.
var ErrNotMerged = errors.New("not fully merged")

// DeleteBranch deletes a local branch. One not merged into its upstream or
// HEAD goes only with force: without, the error is ErrNotMerged.
func DeleteBranch(root, name string, force bool) error {
	flag := "-d"
	if force {
		flag = "-D"
	}

	_, err := Run(root, "branch", flag, name)
	if err != nil && strings.Contains(err.Error(), "not fully merged") { // git exits 1 for any refusal: only its message tells
		return fmt.Errorf("%w: %w", ErrNotMerged, err)
	}

	return err
}

// errConflict is Merge's error for a merge stopped on conflicts, its files
// then in Status.Conflicts.
var errConflict = errors.New("there are merge conflicts: resolve them, then commit")

var conflictRe = regexp.MustCompile(`(?m)^CONFLICT `)

// Merge merges ref into HEAD.
func Merge(root, ref string) error {
	out, err := Run(root, "merge", ref)
	if err != nil && conflictRe.MatchString(out) { // the conflicts go to stdout, stderr has nothing
		return errConflict
	}

	return err
}

// MergeAbort stops the merge in progress, the tree back as it was before.
func MergeAbort(root string) error {
	_, err := Run(root, "merge", "--abort")
	return err
}

// badBranchRe is VS Code's sanitizeBranchName pattern, plus the "?", "@{" and
// control characters git also refuses.
var badBranchRe = regexp.MustCompile(`^\.|/\.|\.\.|~|\^|:|/$|\.lock$|\.lock/|\\|\*|\?|@\{|\s|[[:cntrl:]]|\.$|\[|\]$`)

// SanitizeBranch turns a typed name into a branch name as VS Code does:
// trimmed, whitespace and what git refuses as "-", leading dashes dropped,
// after the replacing so ".x" does not leave "-x".
func SanitizeBranch(name string) string {
	return strings.TrimLeft(badBranchRe.ReplaceAllString(strings.TrimSpace(name), "-"), "-")
}

// Revision is a commit that changed a file; Hash "" stands for the file's
// uncommitted changes. Path is the file's name in that commit.
type Revision struct{ Hash, Short, When, Subject, Path string }

// Revisions lists path's revisions newest first, following renames: its
// uncommitted changes when there are any, then every commit that touched it.
// It returns revisions or an error, never both.
func Revisions(root, path string) ([]Revision, error) {
	var revs []Revision

	if !hasHead(root) {
		// An unborn branch has no HEAD to diff or log against and nothing
		// committed, so the file is uncommitted in full; a directory that is
		// no repository at all still has to report git's error.
		if _, err := Run(root, "rev-parse", "--git-dir"); err != nil {
			return nil, err
		}

		return []Revision{{Subject: "Uncommitted changes", Path: path}}, nil
	}

	if _, err := Run(root, "diff", "--quiet", "HEAD", "--", path); ExitCode(err) == 1 {
		revs = append(revs, Revision{Subject: "Uncommitted changes", Path: path})
	}

	out, err := Run(root, "log", "--follow", "--format=%x00%H%x1f%h%x1f%ar%x1f%s", "--name-only", "--", path)
	if err != nil {
		return nil, err
	}

	for _, rec := range strings.Split(out, "\x00")[1:] {
		head, names, _ := strings.Cut(rec, "\n")

		f := strings.Split(head, "\x1f")
		if len(f) < 4 {
			continue
		}

		name := path
		if n := strings.Fields(names); len(n) > 0 {
			name = n[0]
		}

		revs = append(revs, Revision{Hash: f[0], Short: f[1], When: f[2], Subject: f[3], Path: name})
	}

	return revs, nil
}

// fullContext makes a diff carry the whole file as context.
const fullContext = "--unified=1000000000"

// withContext puts fullContext after the subcommand of args when full is set.
func withContext(full bool, args ...string) []string {
	if full {
		return slices.Insert(args, 1, fullContext)
	}

	return args
}

// RevisionDiff is what revision r changed in its file; a merge compares
// with its first parent. full diffs the whole file.
func RevisionDiff(root string, r Revision, full bool) (string, error) {
	switch {
	case r.Hash != "":
		return Run(root, withContext(full, "show", "--format=", "--no-color", "--no-ext-diff", "--diff-merges=first-parent", r.Hash, "--", r.Path)...)
	case !hasHead(root):
		// No HEAD to diff against, so the whole file reads as added.
		out, err := Run(root, "diff", "--no-color", "--no-ext-diff", "--no-index", "--", "/dev/null", r.Path)
		return out, noIndex(err)
	}

	return Run(root, withContext(full, "diff", "--no-color", "--no-ext-diff", "HEAD", "--", r.Path)...)
}

// noIndex drops the exit status 1 that `git diff --no-index` returns when the
// files differ, which is the diff that was asked for.
func noIndex(err error) error {
	if ExitCode(err) == 1 {
		return nil
	}

	return err
}

// hasHead reports whether root has a commit: an unborn branch has none.
func hasHead(root string) bool {
	_, err := Run(root, "rev-parse", "--verify", "-q", "HEAD")
	return err == nil
}

// Commit runs `git commit -m msg`, committing what is staged.
func Commit(root, msg string) error { _, err := Run(root, "commit", "-q", "-m", msg); return err }

// Continue finishes the operation op (see operation) once its conflicts are
// staged: a merge or cherry-pick is a commit, with the message git prepared
// when msg is empty; a rebase goes on with the message it already has.
func Continue(root, op, msg string) error {
	switch {
	case op == "rebase":
		_, err := Run(root, "-c", "core.editor=true", "rebase", "--continue")
		return err

	case msg == "": // --no-edit alone would keep the "# Conflicts:" comments
		_, err := Run(root, "commit", "-q", "--no-edit", "--cleanup=strip")
		return err
	}

	return Commit(root, msg)
}

// Messages is the last 100 commit messages on HEAD, newest first: the
// message box's ↑ history.
func Messages(root string) []string {
	out, _ := Run(root, "log", "-n", "100", "--format=%B%x00") // no commits yet: no history

	var msgs []string

	for msg := range strings.SplitSeq(out, "\x00") {
		if msg = strings.TrimSpace(msg); msg != "" {
			msgs = append(msgs, msg)
		}
	}

	return msgs
}

// Message is commit rev's full message.
func Message(root, rev string) (string, error) {
	out, err := Run(root, "show", "-s", "--format=%B", rev)
	return strings.TrimSpace(out), err
}

// Tip is the message of commit rev with its hash and date under it.
func Tip(root, rev string) (string, error) {
	out, err := Run(root, "show", "-s", "--date=format:%Y-%m-%d %H:%M", "--format=%B%n%h · %ad", rev)
	return strings.TrimSpace(out), err
}

// Blame is who last changed a line: the commit, its author, when, and its
// subject. Hash is "" for a line not committed yet.
type Blame struct {
	Hash, Author, Summary string
	When                  time.Time
}

// BlameLine is the blame of line n (0-based) of the file at path as text
// holds it, the editor's unsaved text included: git blames the file's
// committed history against that text (--contents).
func BlameLine(path string, n int, text string) (Blame, error) {
	l := strconv.Itoa(n + 1)
	out, err := run(filepath.Dir(path), strings.NewReader(text), "blame", "--porcelain", "-L", l+","+l, "--contents", "-", "--", filepath.Base(path))

	return parseBlame(out), err
}

// parseBlame reads one line's --porcelain blame: the commit, then its
// headers. Git writes the hash of zeros for a line not committed yet.
func parseBlame(out string) Blame {
	var b Blame

	first, rest, _ := strings.Cut(out, "\n")
	if h, _, _ := strings.Cut(first, " "); len(h) >= 7 && strings.Trim(h, "0123456789abcdef") == "" && strings.Trim(h, "0") != "" {
		b.Hash = h
	}

	for line := range strings.Lines(rest) {
		k, v, _ := strings.Cut(strings.TrimRight(line, "\n"), " ")
		switch k {
		case "author":
			b.Author = v
		case "author-time":
			if s, err := strconv.ParseInt(v, 10, 64); err == nil {
				b.When = time.Unix(s, 0)
			}

		case "summary":
			b.Summary = v
		}

		if strings.HasPrefix(line, "\t") { // the line itself ends the headers
			break
		}
	}

	return b
}

// CommitRange is the diff range of what commit h changed: from its first
// parent, or from the empty tree for a root commit.
func CommitRange(root, h string) (string, error) {
	if _, err := Run(root, "rev-parse", "--verify", "-q", h+"^"); err == nil {
		return h + "^.." + h, nil
	}

	empty, err := run(root, strings.NewReader(""), "hash-object", "-t", "tree", "--stdin")

	return strings.TrimSpace(empty) + ".." + h, err
}

// Compare lists the files that differ across spec, any range git diff
// takes: "a..b", "a...b", or a lone revision against the working tree.
func Compare(root, spec string) ([]Entry, error) {
	out, err := Run(root, "diff", "--name-status", "-z", "-M", spec, "--")
	return parseNameStatus(out), err
}

// CompareDiff is the patch of one file Compare listed, a rename with its
// source so git pairs them. full diffs the whole file.
func CompareDiff(root, spec string, e Entry, full bool) (string, error) {
	args := withContext(full, "diff", "--no-color", "--no-ext-diff", "-M", spec, "--", e.Path)
	if e.Orig != "" {
		args = append(args, e.Orig)
	}

	return Run(root, args...)
}

// parseNameStatus reads `git diff --name-status -z`: a status, then one path,
// or two (source, then destination) for a rename or a copy.
func parseNameStatus(out string) []Entry {
	f := strings.Split(out, "\x00")

	var es []Entry

	for i := 0; i+1 < len(f) && f[i] != ""; i += 2 {
		e := Entry{Letter: f[i][0], Path: f[i+1]}
		if (e.Letter == 'R' || e.Letter == 'C') && i+2 < len(f) && f[i+1] != "" && f[i+2] != "" {
			e.Orig, e.Path = e.Path, f[i+2]
			i++
		}

		es = append(es, e)
	}

	return es
}

// Amend rewrites the last commit with the staged changes, keeping its
// message when msg is empty.
func Amend(root, msg string) error {
	args := []string{"commit", "-q", "--amend", "--no-edit"}
	if msg != "" {
		args = []string{"commit", "-q", "--amend", "-m", msg}
	}

	_, err := Run(root, args...)

	return err
}

// Sync runs `pull --rebase --autostash` then `push`, VS Code's Sync Changes.
func Sync(root string) error {
	if _, err := Run(root, "pull", "--rebase", "--autostash"); err != nil {
		return err
	}

	_, err := Run(root, "push")

	return err
}

// Publish pushes the current branch to remote and sets it as the upstream,
// VS Code's Publish Branch; url, when given, first adds the remote.
func Publish(root, remote, url string) error {
	if url != "" {
		if _, err := Run(root, "remote", "add", remote, url); err != nil {
			return err
		}
	}

	_, err := Run(root, "push", "-u", remote, "HEAD")

	return err
}

// Remote is a named remote with its push URL.
type Remote struct{ Name, URL string }

// Remotes lists the remotes with their push URL.
func Remotes(root string) ([]Remote, error) {
	out, err := Run(root, "remote", "-v")
	if err != nil {
		return nil, err
	}

	var rs []Remote

	for _, l := range strings.Split(out, "\n") {
		name, rest, ok := strings.Cut(l, "\t")
		if url, kind, _ := strings.Cut(rest, " "); ok && kind == "(push)" {
			rs = append(rs, Remote{name, url})
		}
	}

	return rs, nil
}

// Diff returns the patch for one entry (untracked files diff against
// /dev/null); full diffs the whole file.
func Diff(root string, e Entry, full bool) (string, error) {
	switch {
	case e.Letter == 'U':
		out, err := Run(root, "diff", "--no-index", "--", "/dev/null", e.Path)
		return out, noIndex(err)

	case e.Letter == '!':
		// The working tree against our side (stage 2): a plain two-way diff
		// where `git diff` alone would print a combined one.
		return Run(root, withContext(full, "diff", "--ours", "--", e.Path)...)
	case e.Staged:
		return Run(root, withContext(full, "diff", "--cached", "--", e.Path)...)
	default:
		return Run(root, withContext(full, "diff", "--", e.Path)...)
	}
}

// Drawer is a history pane under the changes; Args nil means File History,
// which follows the selected file.
type Drawer struct {
	Title string
	Args  []string
}

// Drawers are the history lists shown under the changes, one git command each.
var Drawers = []Drawer{
	{"Graph", []string{"log", "--graph", "--oneline", "--decorate=short", "-n", "200", "--all"}},
	{"Commits", []string{"log", "--format=%h %aI %s", "-n", "200"}},
	{"File History", nil},
	{"Compare", nil},
	{"Branches", []string{"branch", "-a", "--format=%(HEAD) %(refname:short) %(upstream:track)"}},
	{"Worktrees", []string{"worktree", "list"}},
	{"Remotes", []string{"remote", "-v"}},
	{"Stashes", []string{"stash", "list"}},
	{"Tags", []string{"tag", "--sort=-creatordate"}},
}

// FileAt is file path's text at rev, the index for "", smudged as a
// checkout would write it: what VS Code's quick diff compares an editor
// with. A file not at rev (untracked, in conflict) or outside a repository
// has none.
func FileAt(rev, path string) (string, error) {
	return Run(filepath.Dir(path), "cat-file", "--filters", rev+":./"+filepath.Base(path))
}

// errStagedMoved stops a change staged over staged text that moved since.
var errStagedMoved = errors.New("the staged text changed: try again")

// StageChange stages one change from an editor, VS Code's Stage Change: lines
// [a0, a1) of file path's staged text, which must still read old, become
// lines. The text keeps its line endings and final newline.
func StageChange(path string, a0, a1 int, old, lines []string) error {
	dir, name := filepath.Dir(path), filepath.Base(path)

	text, err := Run(dir, "cat-file", "blob", ":./"+name)
	if err != nil {
		return err
	}

	eol := "\n"
	if strings.Contains(text, "\r\n") {
		eol = "\r\n"
	}

	staged := strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")

	if a0 < 0 || a1 > len(staged) || a0 > a1 || !slices.Equal(staged[a0:a1], old) {
		return errStagedMoved
	}

	out := strings.Join(slices.Concat(staged[:a0], lines, staged[a1:]), eol)
	if strings.HasSuffix(text, "\n") || text == "" {
		out += eol
	}

	return writeIndex(dir, name, out)
}

// FileHistory lists the commits that touched path, following renames.
func FileHistory(root, path string) []string {
	return Lines(root, "log", "--format=%h %aI %s", "--follow", "-n", "200", "--", path)
}

// Lines runs git and splits its stdout into lines; a failure comes back as
// a single "error: …" line, for the drawers that only render text.
func Lines(root string, args ...string) []string {
	out, err := Run(root, args...)
	if err != nil {
		return []string{"error: " + err.Error()}
	}

	out = strings.TrimRight(out, "\n")
	if out == "" {
		return nil
	}

	return strings.Split(out, "\n")
}

// Worktree is one checkout of a repository; Branch is "(detached)" when it
// has no branch.
type Worktree struct {
	Path   string
	Branch string
	Locked bool   // `git worktree lock`ed: remove refuses it
	Lock   string // the reason it was locked for, "" when none was given
}

// Worktrees lists the repository's worktrees from `git worktree list
// --porcelain`, the main one first.
func Worktrees(root string) ([]Worktree, error) {
	out, err := Run(root, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}

	var wts []Worktree

	for block := range strings.SplitSeq(strings.TrimSpace(out), "\n\n") {
		var w Worktree

		for line := range strings.SplitSeq(block, "\n") {
			if p, ok := strings.CutPrefix(line, "worktree "); ok {
				w.Path = filepath.FromSlash(p)
			}

			if b, ok := strings.CutPrefix(line, "branch "); ok {
				w.Branch = strings.TrimPrefix(b, "refs/heads/")
			}

			if line == "detached" {
				w.Branch = "(detached)"
			}

			if r, ok := strings.CutPrefix(line, "locked"); ok && (r == "" || r[0] == ' ') {
				w.Locked, w.Lock = true, strings.TrimPrefix(r, " ")
			}
		}

		if w.Path != "" {
			wts = append(wts, w)
		}
	}

	return wts, nil
}

// branchStart is where a branch started, from the oldest entry of its reflog.
type branchStart struct {
	commit string
	from   string // the start point its creation names: a branch, HEAD or a commit
}

// arrival is when a branch came to stand at a commit, by its reflog.
type arrival struct {
	at   int64 // unix seconds
	made bool  // by committing it, not moving onto it
}

// before reports whether x came first; in the same second, the one that
// made the commit.
func (x arrival) before(y arrival) bool { return x.at < y.at || x.at == y.at && x.made && !y.made }

// Forks maps each of branches made from another of them to that one. A
// branch's reflog says where it was made: the one of branches it names, or,
// for HEAD or a commit, the one whose reflog stood at that commit first and
// that was itself made below it, on base or on a commit before it. One made
// at the same commit, or after it, is a sibling, not the parent; one that
// came to the commit later, by a fast-forward, follows the one it came from.
// base is the project's main branch: a branch made on it forks from none.
func Forks(root, base string, branches []string) map[string]string {
	forks := map[string]string{}
	if len(branches) < 2 || base == "" || base == "(detached)" {
		return forks
	}

	refs := make([]string, 0, len(branches))
	for _, b := range branches {
		refs = append(refs, "refs/heads/"+b)
	}

	out, err := Run(root, append([]string{"log", "-g", "--date=unix", "--format=%gD %H %gs"}, refs...)...)
	if err != nil {
		return forks
	}

	starts, stood := map[string]branchStart{}, map[string]map[string]arrival{}

	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") { // newest first: a branch's last line is its creation
		selector, rest, _ := strings.Cut(line, " ")
		commit, subject, _ := strings.Cut(rest, " ")
		ref, at, _ := strings.Cut(strings.TrimSuffix(selector, "}"), "@{")
		branch := strings.TrimPrefix(ref, "refs/heads/")
		unix, _ := strconv.ParseInt(at, 10, 64)

		if stood[branch] == nil {
			stood[branch] = map[string]arrival{}
		}

		made := strings.HasPrefix(subject, "commit") || strings.HasPrefix(subject, "merge ") && !strings.HasSuffix(subject, ": Fast-forward")
		stood[branch][commit] = arrival{at: unix, made: made} // the oldest last

		from, created := strings.CutPrefix(subject, "branch: Created from ")
		if !created {
			delete(starts, branch)
			continue
		}

		starts[branch] = branchStart{commit: commit, from: from}
	}

	// The commits the branches hold that base does not, on any remote either
	// (a fetch moves it there first), with their parents: what is not among
	// them is on base.
	out, err = Run(root, append(append([]string{"log", "--format=%H %P"}, refs...), "--not", "refs/heads/"+base, "--glob=refs/remotes/*/"+base, "--")...)
	if err != nil {
		return forks
	}

	parents := map[string][]string{}

	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			parents[f[0]] = f[1:]
		}
	}

	reached := map[string]map[string]bool{}
	reach := func(from string) map[string]bool { // the commits off base from holds, itself too
		if seen, ok := reached[from]; ok {
			return seen
		}

		seen, todo := map[string]bool{}, []string{from}
		for len(todo) > 0 {
			c := todo[len(todo)-1]
			todo = todo[:len(todo)-1]

			if _, off := parents[c]; off && !seen[c] {
				seen[c] = true
				todo = append(todo, parents[c]...)
			}
		}

		reached[from] = seen

		return seen
	}

	for _, b := range branches {
		start, ok := starts[b]
		if !ok || start.from == base || len(reach(start.commit)) == 0 { // made on base
			continue
		}

		if start.from != b && slices.Contains(branches, start.from) {
			forks[b] = start.from
			continue
		}

		var (
			parent string
			first  arrival
		)

		for _, h := range branches {
			made := starts[h].commit
			came, ok := stood[h][start.commit]

			below := len(reach(made)) == 0 || reach(start.commit)[made] // on base, or a commit before b's start
			if h == b || made == start.commit || !below || !ok || parent != "" && !came.before(first) {
				continue
			}

			parent, first = h, came
		}

		if parent != "" {
			forks[b] = parent
		}
	}

	return forks
}

// RandomBranch names a new worktree's branch when none is given, as herdr
// does: worktree/<adjective>-<noun>-<4 hex digits>.
func RandomBranch() string {
	adjectives := []string{
		"brave", "calm", "clear", "green", "lucky", "quiet", "rapid", "silver",
		"bold", "bright", "gentle", "golden", "keen", "swift", "warm", "wild",
	}
	nouns := []string{
		"river", "cloud", "field", "forest", "harbor", "meadow", "stone", "valley",
		"brook", "canyon", "cedar", "dune", "grove", "lake", "ridge", "shore",
	}

	return fmt.Sprintf("worktree/%s-%s-%04x",
		adjectives[rand.IntN(len(adjectives))], nouns[rand.IntN(len(nouns))], rand.IntN(0x10000))
}

// AddWorktree creates path on branch, creating the branch when it does not exist.
func AddWorktree(root, path, branch string) error {
	if _, err := Run(root, "rev-parse", "--verify", "-q", "refs/heads/"+branch); err == nil {
		_, err = Run(root, "worktree", "add", path, branch)
		return err
	}

	_, err := Run(root, "worktree", "add", "-b", branch, path)

	return err
}

// RemoveWorktree runs `git worktree remove`, which refuses a worktree with
// changes in it.
func RemoveWorktree(root, path string) error {
	_, err := Run(root, "worktree", "remove", path)
	return err
}

// UnlockWorktree runs `git worktree unlock`.
func UnlockWorktree(root, path string) error {
	_, err := Run(root, "worktree", "unlock", path)
	return err
}

// ListFiles returns repo-relative files honoring .gitignore, capped at limit.
// Outside a repo it walks the directory, skipping dot-dirs.
func ListFiles(dir string, limit int) []string {
	var files []string

	if out, err := Run(dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard"); err == nil {
		for f := range strings.SplitSeq(out, "\x00") {
			if f != "" {
				files = append(files, f)
			}

			if len(files) >= limit {
				break
			}
		}

		return files
	}
	// The walk never fails: an unreadable directory is skipped, and hitting
	// the limit is how it stops early.
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || len(files) >= limit {
			return filepath.SkipDir
		}

		if d.IsDir() && p != dir && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}

		if !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			files = append(files, rel)
		}

		return nil
	})

	return files
}

// SuggestOpts shapes what Suggest asks for; the zero value is a subject line
// in the Conventional Commits format from the first agent installed.
type SuggestOpts struct {
	Agent   string // commit_agent: one of SuggestAgents; "auto" or "" the first installed
	Style   string // commit_style: "conventional" (also ""), "repository" or "plain"
	Body    bool   // a subject, a blank line, then a wrapped body on why
	Current string // rewrite this message instead of writing one
	Avoid   string // a previous suggestion to come up with something else than
}

// SuggestAgents are the agents Suggest can ask, in the order "auto" tries them.
var SuggestAgents = []string{"claude", "codex", "gemini", "opencode"}

// suggestArgs is each agent's command for one answer, run outside the
// repository with the prompt as the last argument and the material on stdin.
// claude and codex also leave out tools, the saved session and the user's
// instructions (a CLAUDE.md asking for Slovak would write the message in
// Slovak). ponytail: gemini and opencode still read their global instruction
// files (~/.gemini/GEMINI.md, opencode's AGENTS.md); claude's empty
// --setting-sources also drops a login through settings (apiKeyHelper, env),
// OAuth and ANTHROPIC_API_KEY work. Add flags when either bites.
var suggestArgs = map[string][]string{
	"claude":   {"claude", "-p", "--model", "haiku", "--setting-sources", "", "--tools", "", "--strict-mcp-config", "--no-session-persistence"},
	"codex":    {"codex", "exec", "--skip-git-repo-check", "--ephemeral", "-s", "read-only", "-c", "project_doc_max_bytes=0", "-c", `model_reasoning_effort="low"`},
	"gemini":   {"gemini", "-p"},
	"opencode": {"opencode", "run"},
}

// installed is which of SuggestAgents are on PATH. ponytail: looked up once
// per process, so an agent installed while pando runs shows after a restart.
var installed = sync.OnceValue(func() map[string]bool {
	out := map[string]bool{}

	for _, name := range SuggestAgents {
		_, err := exec.LookPath(name)
		out[name] = err == nil
	}

	return out
})

// Installed reports whether agent, one of SuggestAgents, is on PATH.
func Installed(agent string) bool { return installed()[agent] }

// SuggestAgent is the agent commit_agent names: "auto" or "" is the first of
// SuggestAgents installed, "" when there is none.
func SuggestAgent(name string) string {
	if name != "auto" && name != "" {
		return name
	}

	for _, agent := range SuggestAgents {
		if Installed(agent) {
			return agent
		}
	}

	return ""
}

// suggestPrompt is the instruction for o; the material goes on stdin.
func suggestPrompt(o SuggestOpts) string {
	var b strings.Builder

	switch {
	case o.Current != "":
		b.WriteString("Rewrite the git commit message under \"Current message\" on stdin so it describes the diff there: clearer and shorter, keeping its meaning. ")
	default:
		b.WriteString("Write a git commit message for the diff on stdin. ")
	}

	switch o.Style {
	case "repository":
		b.WriteString("Follow the convention of the subjects under \"Recent commits\" (prefixes, scopes, casing, tense). ")
	case "plain":
	default:
		b.WriteString("Use the Conventional Commits format, \"type(scope): subject\": the type one of feat, fix, docs, style, refactor, perf, test, build, ci, chore or revert, the scope optional. " +
			"Take the scopes, wording, casing and length from the subjects under \"Recent commits\" when there are any, but keep this format even where they do not. ")
	}

	b.WriteString("The subject line is imperative, under 72 characters, no quotes, no trailing period. ")

	if o.Body {
		b.WriteString("After it, one blank line and a body wrapped at 72 characters saying what changed and why, in a few sentences or short \"- \" bullets. ")
	}

	if o.Avoid != "" {
		b.WriteString("Do not repeat the message under \"Previous suggestion\": word it differently. ")
	}

	if o.Body {
		b.WriteString("Reply with ONLY the message.")
	} else {
		b.WriteString("Reply with ONLY the subject line.")
	}

	return b.String()
}

// suggestInput is Suggest's stdin: the context o asks for, then the diff.
func suggestInput(o SuggestOpts, recent, diff string) string {
	var b strings.Builder

	for _, part := range [][2]string{{"Recent commits", recent}, {"Current message", o.Current}, {"Previous suggestion", o.Avoid}} {
		if strings.TrimSpace(part[1]) != "" {
			b.WriteString(part[0] + ":\n" + strings.TrimSpace(part[1]) + "\n\n")
		}
	}

	b.WriteString("Diff:\n" + diff)

	return b.String()
}

// parseSuggestion is the message in claude's reply: fences and quotes off,
// only the subject unless body is wanted, trailing blanks trimmed per line.
func parseSuggestion(out string, body bool) string {
	out = strings.TrimSpace(out)
	if strings.HasPrefix(out, "```") { // a fenced reply: drop the fence lines
		lines := strings.Split(out, "\n")
		lines = lines[1:]

		if n := len(lines); n > 0 && strings.HasPrefix(strings.TrimSpace(lines[n-1]), "```") {
			lines = lines[:n-1]
		}

		out = strings.TrimSpace(strings.Join(lines, "\n"))
	}

	if !body {
		out, _, _ = strings.Cut(out, "\n")
	}

	lines := strings.Split(out, "\n")
	lines[0] = strings.Trim(strings.TrimSpace(lines[0]), "\"`") // a quoted subject

	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}

	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// Suggest asks an agent's CLI for a commit message for the staged diff (or
// the unstaged one when nothing is staged), shaped by o.
func Suggest(root string, o SuggestOpts) (string, error) {
	agent := SuggestAgent(o.Agent)
	if agent == "" {
		return "", errors.New("no agent for commit messages: install claude, codex, gemini or opencode")
	}

	args, ok := suggestArgs[agent]
	if !ok {
		return "", fmt.Errorf("commit_agent %q: not one of auto, %s", agent, strings.Join(SuggestAgents, ", "))
	}

	if !Installed(agent) {
		return "", errors.New(agent + " is not installed")
	}

	diff, _ := Run(root, "diff", "--cached", "--stat", "--patch")
	if strings.TrimSpace(diff) == "" {
		diff, _ = Run(root, "diff", "--stat", "--patch")
	}

	if strings.TrimSpace(diff) == "" {
		return "", errors.New("no changes to describe")
	}

	if len(diff) > 16*1024 {
		diff = diff[:16*1024] + "\n[diff truncated]"
	}

	var recent string
	if o.Style != "plain" {
		recent, _ = Run(root, "log", "-20", "--no-merges", "--format=%s") // none yet: no examples
	}

	if o.Style == "repository" && strings.TrimSpace(recent) == "" {
		o.Style = "conventional" // no convention to follow yet
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, args[0], append(args[1:len(args):len(args)], suggestPrompt(o))...)
	cmd.Dir = os.TempDir() // the diff comes on stdin: none of the repository's AGENTS.md, CLAUDE.md or GEMINI.md
	cmd.Stdin = strings.NewReader(suggestInput(o, recent, diff))

	out, err := cmd.Output()
	if err != nil {
		var (
			exit   *exec.ExitError
			stderr string
		)

		if errors.As(err, &exit) { // its last line: codex logs the whole session above the error
			lines := strings.Split(strings.TrimSpace(string(exit.Stderr)), "\n")
			stderr = lines[len(lines)-1]
		}

		return "", fmt.Errorf("%s: %w", agent, newError(args, stderr, ctx.Err(), err))
	}

	msg := parseSuggestion(string(out), o.Body)
	if msg == "" {
		return "", errors.New("empty suggestion")
	}

	return msg, nil
}
