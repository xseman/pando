// Package git wraps the git CLI. No libgit2: every call is `git -C root ...`.
package git

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"net/url"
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

// Error is a git call that failed.
// Stdout and Stderr are what it printed; Code is its exit status, or -1 when
// it never ran or a signal killed it.
type Error struct {
	Args           []string // the arguments, without the leading -C dir
	Stdout, Stderr string
	Code           int
	Hook           string // the hook that failed it, as pre-commit, from a command runHooks ran
	HookCode       int    // the hook's exit status: git's own is 1 whatever the hook's
	err            error  // the *exec.ExitError, or why the command could not run
}

// Error is the command's stderr, or the exec error when it printed nothing.
func (e *Error) Error() string {
	if e.Stderr != "" {
		return e.Stderr
	}

	return e.err.Error()
}

// Output is all the command printed: a merge's conflicts and a pre-push
// hook's words are on stdout, everything else on stderr.
func (e *Error) Output() string { return strings.TrimSpace(e.Stdout + "\n" + e.Stderr) }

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
func Run(dir string, args ...string) (string, error) { return run(dir, nil, nil, args...) }

// runHooks is Run for a command the repository's hooks can fail: git does not
// say which one did, only its trace, which goes to a file for the call.
func runHooks(dir string, args ...string) (string, error) {
	tmp, err := os.MkdirTemp("", "pando-git-*") // a directory: a process git leaves behind cannot make the file again
	if err != nil {
		return Run(dir, args...)
	}

	defer func() { _ = os.RemoveAll(tmp) }() // at worst a small file stays in the temp directory

	trace := filepath.Join(tmp, "trace")
	out, err := run(dir, nil, []string{"GIT_TRACE2_EVENT=" + trace}, args...)

	var e *Error
	if errors.As(err, &e) {
		b, _ := os.ReadFile(trace) // none: the error names no hook
		e.Hook, e.HookCode = failedHook(b)
	}

	return out, err
}

// failedHook is the last hook that failed in a git command's trace, in
// trace2's event format, and its exit status; "" and 0 when none did. A git
// the hook itself runs writes there too, under a session id of its own.
func failedHook(trace []byte) (hook string, code int) {
	var sid string

	hooks := map[int]string{}

	for line := range bytes.Lines(trace) {
		var ev struct {
			Event, Sid string
			ID         int    `json:"child_id"`
			Hook       string `json:"hook_name"`
			Code       int
		}
		if json.Unmarshal(line, &ev) != nil {
			continue
		}

		if sid == "" {
			sid = ev.Sid
		}

		switch {
		case ev.Sid != sid:
		case ev.Event == "child_start":
			hooks[ev.ID] = ev.Hook
		case ev.Event == "child_exit" && ev.Code != 0 && hooks[ev.ID] != "":
			hook, code = hooks[ev.ID], ev.Code
		}
	}

	return hook, code
}

// literal is path as a pathspec of that file or folder alone: git would read
// the brackets of app/[id]/page.tsx as a glob, and take app/i/page.tsx too.
func literal(path string) string { return ":(literal)" + path }

// pathspecs are the entries' paths and, for a rename, the path it had: by its
// new one alone git takes the file for a new one.
func pathspecs(es ...Entry) []string {
	var out []string

	for _, e := range es {
		out = append(out, literal(e.Path))
		if e.Orig != "" {
			out = append(out, literal(e.Orig))
		}
	}

	return out
}

// timeout bounds one git invocation.
const timeout = 60 * time.Second

func run(dir string, stdin io.Reader, env []string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if len(args) > 0 && (args[0] == "diff" || args[0] == "show") { // read here, not looked at: whatever a person's config draws them with
		args = slices.Insert(slices.Clone(args), 1, "--no-color", "--no-ext-diff")
	}

	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	// LANGUAGE=en: git's messages stay English in any locale, for the few
	// that are matched and read, as VS Code's are.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LANGUAGE=en")
	cmd.Env = append(cmd.Env, env...)
	cmd.Stdin = stdin

	var out, errb bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		e := newError(args, errb.String(), ctx.Err(), err)
		e.Stdout = out.String()

		return e.Stdout, e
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
		own, err := gitDir(dir)
		if err != nil {
			if filepath.Dir(dir) == dir {
				return ""
			}

			continue
		}

		b, err := os.ReadFile(filepath.Join(own, "commondir"))
		if err != nil { // the main worktree's or a submodule's, which share none
			return own
		}

		return under(own, string(b))
	}
}

// gitDir is the git directory of the worktree at root itself, a linked one's
// among the repository's worktrees. It reads git's own files, as every
// refresh asks for it.
func gitDir(root string) (string, error) {
	dotGit := filepath.Join(root, ".git")

	st, err := os.Stat(dotGit)
	if err != nil || st.IsDir() {
		return dotGit, err
	}

	b, err := os.ReadFile(dotGit) // "gitdir: <its directory in the repository>"

	return under(root, strings.TrimPrefix(string(b), "gitdir:")), err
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
	NoRemote  bool // the branch has no upstream and there is no remote to push it to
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

// Equal reports two parses of the same status.
func (s Status) Equal(o Status) bool {
	return s.Branch == o.Branch && s.Upstream == o.Upstream && s.NoRemote == o.NoRemote && s.Ahead == o.Ahead && s.Behind == o.Behind &&
		s.Op == o.Op && s.MergeMsg == o.MergeMsg && slices.Equal(s.Staged, o.Staged) && slices.Equal(s.Changes, o.Changes) &&
		slices.Equal(s.Conflicts, o.Conflicts) && slices.Equal(s.Ignored, o.Ignored)
}

// Stat runs `git status --porcelain --branch` over root and adds the
// operation in progress. The ignored paths come in the same walk: a second
// status for them would walk the worktree again, which on a large one is
// most of what a refresh costs.
func Stat(root string) (Status, error) {
	var (
		wg       sync.WaitGroup
		noRemote bool
	)

	if !namesRemote(root) { // git reads more than the repository's own file: only it can tell there is none
		wg.Go(func() {
			rs, err := Remotes(root)
			noRemote = err == nil && len(rs) == 0
		})
	}

	out, err := Run(root, "status", "--porcelain", "-z", "--branch", "--renames", "--untracked-files=all", "--ignored=matching")

	wg.Wait()

	if err != nil {
		return Status{}, err
	}

	s := parseStatus(out)
	s.Op, s.MergeMsg = operation(root)
	s.NoRemote = noRemote && s.Branch != "" && s.Upstream == ""

	return s, nil
}

// namesRemote reports a remote with a URL in the configuration of root's
// repository, which spares a refresh the git that would list it.
func namesRemote(root string) bool {
	b, _ := os.ReadFile(filepath.Join(CommonDir(root), "config")) // none: git is asked

	remote := false

	for line := range strings.Lines(string(b)) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			remote = strings.HasPrefix(line, `[remote "`)
		}

		key, value, _ := strings.Cut(line, "=")
		if remote && strings.TrimSpace(key) == "url" && strings.TrimSpace(value) != "" {
			return true
		}
	}

	return false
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

// Untracked reports that dir is in a repository and that git tracks nothing of
// the file or folder name in it: what is there came from no clone. Where the
// disk opens a path by another case, by a letter like ſ for s or by a short
// name, git may track it under that one, so each that may be is looked up. dir
// may be a clone's own, so a bare repository planted there, with a config that
// runs programs, does not answer.
func Untracked(dir, name string) bool {
	at, err := os.Lstat(filepath.Join(dir, name))
	if err != nil {
		return false
	}

	out, err := Run(dir, "-c", "safe.bareRepository=explicit", "ls-files", "-z", "--", ":(top,icase)*"+name+"*", ":(top)*[^ -}]*")
	if err != nil {
		return false
	}

	asked := map[string]bool{}

	for path := range strings.SplitSeq(out, "\x00") {
		for ; path != "." && !asked[path]; path = filepath.Dir(path) {
			asked[path] = true

			if st, err := os.Lstat(filepath.Join(dir, path)); err == nil && os.SameFile(st, at) {
				return false
			}
		}
	}

	return true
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

	for raw != "" {
		var p string
		if p, raw, _ = strings.Cut(raw, "\x00"); len(p) < 4 {
			// "XY path": shorter than that it carries no path, and an entry
			// with an empty one would name the repository root itself.
			continue
		}

		if !strings.HasPrefix(p, "!!") { // an entry outlives its status in an open diff: not with all of raw behind it
			p = strings.Clone(p)
		}

		if strings.HasPrefix(p, "## ") {
			parseBranch(&s, p[3:])
			continue
		}

		x, y, path := p[0], p[1], p[3:]

		var orig string

		if x == 'R' || x == 'C' || y == 'R' || y == 'C' { // y: in the working tree alone, its new path known to the index by git add -N
			orig, raw, _ = strings.Cut(raw, "\x00")
			orig = strings.Clone(orig)
		}

		switch {
		case x == '!' && y == '!':
			if p := strings.TrimSuffix(path, "/"); p != "" {
				s.Ignored = append(s.Ignored, p)
			}

		case x == '?':
			s.Changes = append(s.Changes, Entry{Path: path, Letter: 'U'})
		case x == 'U' || y == 'U' || (x == 'A' && y == 'A') || (x == 'D' && y == 'D'):
			s.Conflicts = append(s.Conflicts, Entry{Path: path, Letter: '!', XY: p[:2]})
		default:
			if x != ' ' {
				s.Staged = append(s.Staged, Entry{Path: path, Orig: orig, Letter: x, Staged: true})
			}

			if y != ' ' {
				e := Entry{Path: path, Letter: y}
				if y == 'R' || y == 'C' {
					e.Orig = orig
				}

				s.Changes = append(s.Changes, e)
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
	d := make(map[string]byte, len(st.Staged)+len(st.Changes)+len(st.Conflicts)+len(st.Ignored))

	for _, e := range slices.Concat(st.Staged, st.Changes, st.Conflicts) {
		abs := filepath.Join(root, e.Path)
		if prev, ok := d[abs]; !ok || prev == 'I' || e.Letter == '!' {
			d[abs] = e.Letter
		}

		for i := strings.LastIndexByte(abs, filepath.Separator); i > len(root); i = strings.LastIndexByte(abs[:i], filepath.Separator) {
			if _, ok := d[abs[:i]]; ok { // so are the folders above it
				break
			}

			d[abs[:i]] = '*'
		}
	}

	for _, rel := range st.Ignored {
		d[filepath.Join(root, rel)] = 'I'
	}

	return d
}

// Each runs do for 0 to n-1, a few at once: what git is asked about several
// repositories waits for the slowest answer, not for all of them in a row.
func Each(n int, do func(i int)) {
	var wg sync.WaitGroup

	slots := make(chan struct{}, 8)

	for i := range n {
		slots <- struct{}{}

		wg.Go(func() {
			do(i)

			<-slots
		})
	}

	wg.Wait()
}

// Discover returns the repo containing dir plus child repos up to two levels down.
func Discover(dir string) []string {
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

	dirs := append([]string{dir}, child...)
	found := make([]string, len(dirs)) // "" for one git does not take for a repository
	Each(len(dirs), func(i int) { found[i], _ = Root(dirs[i]) })

	var roots []string

	for _, r := range found {
		if r != "" && !slices.Contains(roots, r) {
			roots = append(roots, r)
		}
	}

	return roots
}

// Stage runs `git add -A` on the entries, and on the rename source of one that
// has it.
func Stage(root string, es ...Entry) error {
	if len(es) == 0 { // git would take no path for all of them
		return nil
	}

	return do(root, append([]string{"add", "-A", "--"}, pathspecs(es...)...)...)
}

// Unstage runs `git reset` on the entries, or `git rm --cached` while the
// repository has no commit to reset to.
func Unstage(root string, es ...Entry) error {
	if len(es) == 0 {
		return nil
	}

	args := append([]string{"reset", "-q", "--"}, pathspecs(es...)...)
	if !hasHead(root) {
		args = append([]string{"rm", "--cached", "-f", "-q", "-r", "--"}, pathspecs(es...)...) // -f: a file edited since it was staged too
	}

	return do(root, args...)
}

// StageAll runs `git add -A` over the whole worktree.
func StageAll(root string) error { return do(root, "add", "-A") }

// StageFiles stages the given paths, repo-relative or absolute, in one call.
func StageFiles(root string, paths []string) error {
	if len(paths) == 0 {
		return nil
	}

	args := []string{"add", "-A", "--"}
	for _, p := range paths {
		args = append(args, literal(p))
	}

	return do(root, args...)
}

// DiscardTracked reverts every unstaged change to tracked files.
func DiscardTracked(root string) error { return restore(root, ".") }

// UnstageAll runs `git reset`, or `git rm --cached -r` while the repository
// has no commit to reset to.
func UnstageAll(root string) error {
	if !hasHead(root) {
		return do(root, "rm", "--cached", "-f", "-q", "-r", ".")
	}

	return do(root, "reset", "-q")
}

// Remove deletes a path from the index and the working tree: VS Code's
// "Delete File" answer to a deletion conflict.
func Remove(root string, e Entry) error {
	return do(root, "rm", "-q", "--", literal(e.Path))
}

// maxPaths is how many paths one git command takes: a command line on Windows
// has room for 32,767 characters.
const maxPaths = 50

// Discard reverts the unstaged changes of the entries; untracked files are
// deleted.
func Discard(root string, es ...Entry) error {
	var paths, untracked []string

	for _, e := range es {
		if e.Letter == 'U' {
			untracked = append(untracked, e.Path)
		} else {
			paths = append(paths, literal(e.Path))
		}
	}

	for some := range slices.Chunk(paths, maxPaths) {
		if err := restore(root, some...); err != nil {
			return err
		}
	}

	return DeleteUntracked(root, untracked)
}

// restore brings the files under pathspecs back as the index has them. One the
// index has by name alone (git add -N) goes back to untracked with its text,
// which is in no commit and no blob: git would leave it empty. Where a folder
// took a file's place, a repository among them, or a file its folder's, it does
// nothing: git would delete it to make room, and what is in it may be nowhere
// else.
func restore(root string, pathspecs ...string) error {
	out, err := Run(root, append([]string{"diff", "--relative", "--name-status", "--no-renames", "-z", "--"}, pathspecs...)...)
	if err != nil {
		return err
	}

	var (
		added   []string
		changed []string
	)

	for out != "" {
		var letter, path string

		letter, out, _ = strings.Cut(out, "\x00")
		path, out, _ = strings.Cut(out, "\x00")

		if letter == "A" { // git add -N: what was staged whole is in the index already
			added = append(added, path)
			continue
		}

		changed = append(changed, literal(path))

		if letter != "D" && letter != "T" {
			continue
		}

		if fi, err := os.Lstat(filepath.Join(root, path)); err == nil && fi.IsDir() {
			return fmt.Errorf("refusing to delete the folder %s to bring the file back", path)
		}

		for dir := filepath.Dir(path); dir != "."; dir = filepath.Dir(dir) {
			if fi, err := os.Lstat(filepath.Join(root, dir)); err == nil && !fi.IsDir() {
				return fmt.Errorf("refusing to delete the file %s to bring %s back", dir, path)
			}
		}
	}

	if len(added) > 0 {
		names := strings.NewReader(strings.Join(added, "\x00")) // a generated folder's are too many for arguments, and for git rm to match
		if _, err = run(root, names, nil, "update-index", "--force-remove", "-z", "--stdin"); err != nil {
			return err
		}
	}

	if len(changed) == 0 {
		return nil
	}

	if len(pathspecs) == 1 {
		return do(root, "checkout", "--", pathspecs[0])
	}

	// Of several, git checkout would do none when the index has no more of one.
	_, err = run(root, strings.NewReader(strings.Join(changed, "\x00")), nil, "checkout", "--pathspec-from-file=-", "--pathspec-file-nul")

	return err
}

// Nested reports an untracked path as a repository of its own, a worktree
// among them: git names it by its folder and looks no further.
func Nested(path string) bool { return strings.HasSuffix(path, "/") }

// DeleteUntracked deletes untracked paths, VS Code's Discard All Untracked
// Changes: they are in no commit, so nothing brings them back. A path that
// would leave root is refused, not followed, and so is a repository of its
// own: its commits may be nowhere else. A folder that took a file's place
// since the status was read stays too, as it may be one.
func DeleteUntracked(root string, paths []string) error {
	dir, err := os.OpenRoot(root)
	if err != nil {
		return err
	}

	defer func() { _ = dir.Close() }()

	for _, p := range paths {
		if !filepath.IsLocal(p) {
			return fmt.Errorf("refusing to delete %q outside the repository", p)
		}

		if Nested(p) {
			return fmt.Errorf("refusing to delete %s, a repository of its own", p)
		}

		if err := dir.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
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

// errDiffMoved stops lines picked in a diff that is not of the staged text.
var errDiffMoved = errors.New("the diff is not of the staged text: stage or discard the whole file")

// ApplyLines stages, unstages or reverts the selected changes of e's diff:
// deletions by old line number, additions by new line number. Like VS Code
// it rebuilds the whole target file from a full-context diff instead of
// editing patches, so there are no hunk offsets to get wrong. All the lines
// of a file that is new or gone, a symlink or a submodule stage or unstage
// it whole: what changed is more than its lines. So does a new file revert,
// which keeps its text.
func ApplyLines(root string, e Entry, op LineOp, dels, adds map[int]bool) error {
	patch, err := Diff(root, e, true)
	if err != nil {
		return err
	}

	content, err := pickLines(patch, dels, adds, op == StageLines)
	if err != nil {
		return fmt.Errorf("%s: %w", e.Path, err)
	}

	staged, _ := pickLines(patch, nil, nil, op != UnstageLines) // it read the patch above
	all, _ := pickLines(patch, nil, nil, op != StageLines)

	mode, sha, err := indexEntry(root, e.Path)
	if err != nil {
		return err
	}

	head, _, _ := strings.Cut(patch, "\n@@")

	_, gone, deleted := strings.Cut(head, "\ndeleted file mode ")
	if mode == "" { // a staged deletion's lines come back with the mode they had
		mode, _, _ = strings.Cut(gone, "\n")
	}

	added := strings.Contains(head, "\nnew file mode ")

	switch {
	case op == RevertLines && content == all && added:
		return Discard(root, e)

	case op != RevertLines && content == all && (deleted || added || !textMode(mode)):
		if op == UnstageLines {
			return Unstage(root, e)
		}

		return Stage(root, e)

	case !textMode(mode):
		return fmt.Errorf("%s is a symlink or a submodule: it changes whole", e.Path)
	}

	var text string
	if sha != "" {
		if text, err = Run(root, "cat-file", "blob", sha); err != nil {
			return err
		}
	}

	if text != staged { // as a textconv shows it, say
		return errDiffMoved
	}

	if op != RevertLines {
		if sha, err = hashObject(root, content, "-w", noFilters); err != nil {
			return err
		}

		return writeIndex(root, mode, sha, e.Path)
	}

	// ponytail: written as git sees it, without smudge filters (CRLF, LFS).
	path, perm := filepath.Join(root, e.Path), os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		perm = st.Mode().Perm()
	} else if mode == "100755" {
		perm = 0o755
	}

	return os.WriteFile(path, []byte(content), perm)
}

// pickLines rebuilds one side of a single-hunk, full-context diff: fromOld
// starts from the old version and applies the selected changes, otherwise it
// starts from the new version and undoes them.
func pickLines(diff string, dels, adds map[int]bool, fromOld bool) (string, error) {
	var b strings.Builder

	oldNo, newNo, hunks := 0, 0, 0
	kept, noEOL := false, -1

	for i, line := range strings.Split(strings.TrimSuffix(diff, "\n"), "\n") {
		if i > 0 && strings.HasPrefix(line, "diff --git ") { // a file that became a symlink: two changes, the second of no line maybe
			return "", errors.New("not one change")
		}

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

// indexEntry is path's line in the index: its file mode and its blob, "" for
// a path that is not there or in conflict.
func indexEntry(root, path string) (mode, sha string, err error) {
	out, err := Run(root, "ls-files", "-s", "-z", "--", literal(path))
	if err != nil {
		return "", "", err
	}

	for line := range strings.SplitSeq(out, "\x00") { // more than one: a conflict's sides, or files in a folder of that name
		info, name, _ := strings.Cut(line, "\t")
		if f := strings.Fields(info); name == path && len(f) == 3 && f[2] == "0" {
			return f[0], f[1], nil
		}
	}

	return "", "", nil
}

// textMode reports the mode of a file with lines of its own: not a symlink,
// a submodule or no file at all.
func textMode(mode string) bool { return mode == "100644" || mode == "100755" }

// noFilters has hashObject take a text as it is.
const noFilters = "--no-filters"

// hashObject is content's blob, stored with -w among args.
func hashObject(root, content string, args ...string) (string, error) {
	sha, err := run(root, strings.NewReader(content), nil, append([]string{"hash-object", "--stdin"}, args...)...)
	return strings.TrimSpace(sha), err
}

// writeIndex makes blob sha path's staged version.
func writeIndex(root, mode, sha, path string) error {
	return do(root, "update-index", "--add", "--cacheinfo", mode+","+sha+","+path)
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

// endOfOptions goes before the name of a ref: a remote can publish a tag as
// --abort, which git takes for its own option otherwise.
const endOfOptions = "--end-of-options"

// Checkout switches to a branch, a remote branch as a new tracking branch,
// or anything else detached.
func Checkout(root string, r Ref, detach bool) error {
	args := []string{"switch", endOfOptions, r.Name}
	switch {
	case detach || r.Kind == "tag":
		args = []string{"switch", "--detach", endOfOptions, r.Name}
	case r.Kind == "remote":
		args = []string{"switch", "--track", endOfOptions, r.Name}
	}

	return doHooks(root, args...)
}

// CreateBranch creates a branch at from (HEAD when "") and switches to it.
func CreateBranch(root, name, from string) error {
	args := []string{"switch", "-c", name}
	if from != "" {
		args = append(args, endOfOptions, from)
	}

	return doHooks(root, args...)
}

// RenameBranch renames the branch HEAD is on.
func RenameBranch(root, name string) error {
	return do(root, "branch", "-m", name)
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
	out, err := runHooks(root, "merge", endOfOptions, ref)
	if err != nil && conflictRe.MatchString(out) { // the conflicts go to stdout, stderr has nothing
		return errConflict
	}

	return err
}

// MergeAbort stops the merge in progress, the tree back as it was before.
func MergeAbort(root string) error {
	return do(root, "merge", "--abort")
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

	var wg sync.WaitGroup

	wg.Go(func() {
		if _, err := Run(root, "diff", "--quiet", "HEAD", "--", literal(path)); ExitCode(err) == 1 {
			revs = append(revs, Revision{Subject: "Uncommitted changes", Path: path})
		}
	})

	out, err := Run(root, "log", "--follow", "--format=%x00%H%x1f%h%x1f%ar%x1f%s", "--name-only", "--", literal(path))

	wg.Wait()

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

// LogCommit is a commit as the commit list shows it.
type LogCommit struct {
	Hash, Short, Subject string
	When                 time.Time
}

// Log is what is committed on HEAD, newest first: Own are the commits of its
// branch alone, Rest the last 200 of the main branch before them. Own is
// empty on the main branch and where none is found, all is in Rest then.
type Log struct {
	Own, Rest []LogCommit
	Main      string // the main branch's name
	Range     string // all of Own, for Show

	Files, Added, Deleted int // what Range changes
}

// ReadLog reads root's Log. Own starts at the merge base with the main
// branch: of the local one and the remotes' the nearest to HEAD, so a branch
// made from a remote's main ahead of a stale local one holds only its own.
func ReadLog(root string) (Log, error) {
	var (
		l  Log
		wg sync.WaitGroup
	)

	start := "HEAD"

	name, refs := mainBranch(root)
	if len(refs) > 0 {
		var (
			base    string
			baseErr error
		)

		// With several refs it is the best common ancestor of HEAD and any of them.
		wg.Go(func() { base, baseErr = Run(root, append([]string{"merge-base", "HEAD"}, refs...)...) })

		own, err := commits(root, append([]string{"HEAD", "--not"}, refs...)...)

		wg.Wait()

		if err != nil {
			return l, err
		}

		if baseErr == nil && len(own) > 0 { // an error: HEAD shares no commit with it
			start = strings.TrimSpace(base)
			l.Own, l.Main, l.Range = own, name, start+".."+own[0].Hash
		}
	}

	var (
		rest    []LogCommit
		restErr error
	)

	wg.Go(func() { rest, restErr = commits(root, "-n", "200", start) })

	if l.Range != "" {
		stat, err := Run(root, "diff", "--numstat", l.Range)
		if err != nil {
			wg.Wait()
			return l, err
		}

		for line := range strings.Lines(stat) {
			f := strings.Fields(line)
			added, _ := strconv.Atoi(f[0]) // "-" for a binary file
			deleted, _ := strconv.Atoi(f[1])

			l.Files++
			l.Added += added
			l.Deleted += deleted
		}
	}

	wg.Wait()

	l.Rest = rest

	return l, restErr
}

// commits is git log of revs, options first.
func commits(root string, revs ...string) ([]LogCommit, error) {
	out, err := Run(root, slices.Concat([]string{"log", "--format=%H%x1f%h%x1f%at%x1f%s"}, revs, []string{"--"})...)
	if err != nil {
		return nil, err
	}

	var cs []LogCommit

	for line := range strings.Lines(out) {
		if f := strings.SplitN(strings.TrimSuffix(line, "\n"), "\x1f", 4); len(f) == 4 {
			at, _ := strconv.ParseInt(f[2], 10, 64)
			cs = append(cs, LogCommit{Hash: f[0], Short: f[1], When: time.Unix(at, 0), Subject: f[3]})
		}
	}

	return cs, nil
}

// mainBranch is the project's main branch and its refs, the local one and
// the remotes': the branch a remote's HEAD names, else the one the project's
// own checkout is on, what Forks takes for it. No refs where neither tells.
func mainBranch(root string) (name string, refs []string) {
	out, _ := Run(root, "for-each-ref", "--format=%(symref:lstrip=3)", "refs/remotes/*/HEAD")

	name, _, _ = strings.Cut(out, "\n")
	if name == "" {
		wts, err := Worktrees(root)
		if err != nil || len(wts) == 0 || wts[0].Branch == "" || wts[0].Branch == "(detached)" {
			return "", nil
		}

		name = wts[0].Branch
	}

	out, _ = Run(root, "for-each-ref", "--format=%(refname)", "refs/heads/"+name, "refs/remotes/*/"+name)

	return name, strings.Fields(out)
}

// Show is commit rev as `git show` prints it, or what a range of commits
// ("a..b") changed, the files' stat over the patch; full diffs whole files.
func Show(root, rev string, full bool) (string, error) {
	cmd := "show"
	if strings.Contains(rev, "..") {
		cmd = "diff"
	}

	return Run(root, withContext(full, cmd, "--stat", "--patch", rev)...)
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
		return Run(root, withContext(full, "show", "--format=", "--diff-merges=first-parent", r.Hash, "--", literal(r.Path))...)
	case !hasHead(root):
		// No HEAD to diff against, so the whole file reads as added.
		out, err := Run(root, "diff", "--no-index", "--", "/dev/null", r.Path)
		return out, noIndex(err)
	}

	return Run(root, withContext(full, "diff", "HEAD", "--", literal(r.Path))...)
}

// noIndex drops the exit status 1 that `git diff --no-index` returns when the
// files differ, which is the diff that was asked for.
func noIndex(err error) error {
	if ExitCode(err) == 1 {
		return nil
	}

	return err
}

// do is Run for a command whose output says nothing.
func do(root string, args ...string) error {
	_, err := Run(root, args...)
	return err
}

// doHooks is runHooks for a command whose output says nothing.
func doHooks(root string, args ...string) error {
	_, err := runHooks(root, args...)
	return err
}

// hasHead reports whether root has a commit: an unborn branch has none.
func hasHead(root string) bool {
	if own, err := gitDir(root); err == nil { // a branch git's files name: no need to ask
		head, _ := os.ReadFile(filepath.Join(own, "HEAD"))
		if ref, ok := strings.CutPrefix(strings.TrimSpace(string(head)), "ref: "); ok {
			common := CommonDir(root)
			_, err := os.Stat(filepath.Join(common, ref))
			packed, _ := os.ReadFile(filepath.Join(common, "packed-refs")) // none: no branch in it

			if err == nil || bytes.Contains(packed, []byte(" "+ref+"\n")) {
				return true
			}
		}
	}

	_, err := Run(root, "rev-parse", "--verify", "-q", "HEAD")

	return err == nil
}

// Commit runs `git commit -m msg`, committing what is staged.
func Commit(root, msg string) error { return doHooks(root, "commit", "-q", "-m", msg) }

// Continue finishes the operation op (see operation) once its conflicts are
// staged: a merge or cherry-pick is a commit, with the message git prepared
// when msg is empty; a rebase goes on with the message it already has.
func Continue(root, op, msg string) error {
	switch {
	case op == "rebase":
		return doHooks(root, "-c", "core.editor=true", "rebase", "--continue")

	case msg == "": // --no-edit alone would keep the "# Conflicts:" comments
		return doHooks(root, "commit", "-q", "--no-edit", "--cleanup=strip")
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

// Amend rewrites the last commit with the staged changes, keeping its
// message when msg is empty.
func Amend(root, msg string) error {
	args := []string{"commit", "-q", "--amend", "--no-edit"}
	if msg != "" {
		args = []string{"commit", "-q", "--amend", "-m", msg}
	}

	return doHooks(root, args...)
}

// Sync runs `pull --rebase --autostash` then `push`, VS Code's Sync Changes.
func Sync(root string) error {
	if _, err := runHooks(root, "pull", "--rebase", "--autostash"); err != nil {
		return err
	}

	if _, err := runHooks(root, "push"); err != nil {
		return err
	}

	// The pull ends well even where the uncommitted changes it put back run
	// into what came in.
	if out, _ := Run(root, "ls-files", "--unmerged"); out != "" {
		return errors.New("synced, but your uncommitted changes conflict now: git stash still has them")
	}

	return nil
}

// Publish pushes ref, a branch's full name or HEAD, to remote and sets it as
// the upstream, VS Code's Publish Branch.
func Publish(root, remote, ref string) error {
	return doHooks(root, "push", "-u", remote, ref)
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
		if at, kind, _ := strings.Cut(rest, " "); ok && kind == "(push)" {
			rs = append(rs, Remote{name, at})
		}
	}

	return rs, nil
}

// Diff returns the patch for one entry: an untracked file's against
// /dev/null, a renamed one's against the path it had, one in conflict against
// our side; full diffs the whole file.
func Diff(root string, e Entry, full bool) (string, error) {
	if e.Letter == 'U' {
		out, err := Run(root, "diff", "--no-index", "--", "/dev/null", e.Path)
		return out, noIndex(err)
	}

	return diff(root, e.Staged, full, pathspecs(e)...)
}

// diff is `git diff` of the index, or of the working tree with a conflict
// against our side (stage 2), where git alone would print a combined diff.
func diff(root string, staged, full bool, pathspec ...string) (string, error) {
	side := "--ours"
	if staged {
		side = "--cached"
	}

	args := withContext(full, "diff", side, "--find-renames", "--src-prefix=a/", "--dst-prefix=b/", "--")

	return Run(root, append(args, pathspec...)...)
}

// Patch is what one entry of a repository's status changed, as `git diff`
// prints it. An entry with no Letter is one git status has not told of yet.
type Patch struct {
	Entry

	Text string
}

// maxNewFile and maxNewFiles are the bytes Uncommitted reads of one untracked
// file, and of all of them.
const (
	maxNewFile  = 1 << 20
	maxNewFiles = 16 << 20
)

// Uncommitted is the patch of every entry of st: the merge conflicts against
// our side, the working tree's changes with the untracked files among them,
// then the staged ones. One `git diff` reads each side however many files
// changed, and the untracked files are read here. full gives the whole files
// as context.
func Uncommitted(root string, st Status, full bool) ([]Patch, error) {
	var (
		sides [2]map[string][]string
		errs  [2]error
	)

	Each(2, func(i int) { sides[i], errs[i] = patches(root, i == 1, full) })

	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}

	work, index := sides[0], sides[1]

	var out []Patch

	left := maxNewFiles

	for _, e := range slices.SortedStableFunc(slices.Values(st.Changes), func(a, b Entry) int { return strings.Compare(a.Path, b.Path) }) {
		if e.Letter == 'U' {
			text := newFile(root, e.Path, min(left, maxNewFile))
			left -= len(text)
			out = append(out, Patch{e, text})
		}

		out = append(out, take(work, e)...)
	}

	var conflicts []Patch
	for _, e := range st.Conflicts {
		conflicts = append(conflicts, take(work, e)...)
	}

	out = append(append(conflicts, out...), untold(work, false)...)
	for _, e := range st.Staged {
		out = append(out, take(index, e)...)
	}

	return append(out, untold(index, true)...), nil
}

// EntryPatch is entry e's patch as Uncommitted gives it; an error when it has
// none, or two as a file that became a symlink does.
func EntryPatch(root string, e Entry, full bool) (string, error) {
	ps, err := patches(root, e.Staged, full, pathspecs(e)...)
	if err != nil {
		return "", err
	}

	if texts := ps[e.Path]; len(texts) == 1 {
		return texts[0], nil
	}

	return "", fmt.Errorf("%s: not one change", e.Path)
}

// take is entry e's patches out of ps, which then holds the rest.
func take(ps map[string][]string, e Entry) []Patch {
	var out []Patch
	for _, text := range ps[e.Path] {
		out = append(out, Patch{e, text})
	}

	delete(ps, e.Path)

	return out
}

// untold is what is left of ps, changed since the status was read, by path.
func untold(ps map[string][]string, staged bool) []Patch {
	var out []Patch
	for _, path := range slices.Sorted(maps.Keys(ps)) {
		out = append(out, take(ps, Entry{Path: path, Staged: staged})...)
	}

	return out
}

// patches is one diff by the files it names.
func patches(root string, staged, full bool, pathspec ...string) (map[string][]string, error) {
	out, err := diff(root, staged, full, pathspec...)
	if err != nil {
		return nil, err
	}

	return splitPatches(out), nil
}

// splitPatches cuts the output of `git diff` into its files' parts by path, a
// renamed file's the new one. Lines of a file start with a sign, so a header
// is never one.
func splitPatches(out string) map[string][]string {
	const (
		head = "\ndiff --git "
		note = "* Unmerged path " // a conflict, before its patch: it ends the part of another file
	)

	ps := map[string][]string{}

	at := 0
	if !strings.HasPrefix(out, head[1:]) { // what stands before the first file's part is none of them
		if at = strings.Index(out, head) + 1; at == 0 {
			return ps
		}
	}

	for out = out[at:]; out != ""; {
		part := out
		if end := strings.Index(out, head); end >= 0 {
			part = out[:end+1]
		}

		out = out[len(part):]

		if strings.Contains(part, "\n"+note) {
			part = strings.Join(slices.DeleteFunc(strings.SplitAfter(part, "\n"), func(l string) bool { return strings.HasPrefix(l, note) }), "")
		}

		part = strings.Clone(part) // a patch is kept for as long as its file is unchanged: not with all of out behind it
		path := patchPath(part)
		ps[path] = append(ps[path], part)
	}

	return ps
}

// patchPath is the path a file's part of a diff is about, both names as they
// stand when they tell none, and "" for what is no part.
func patchPath(part string) string {
	first, rest, _ := strings.Cut(part, "\n")

	names, ok := strings.CutPrefix(first, "diff --git ")
	if !ok {
		return ""
	}

	for line := range strings.Lines(rest) {
		if strings.HasPrefix(line, "@@") {
			break
		}

		for _, p := range []string{"rename to ", "copy to "} {
			if name, ok := strings.CutPrefix(line, p); ok {
				return unquote(strings.TrimSuffix(name, "\n"))
			}
		}
	}

	half := len(names) / 2 // a/X b/X: the same name twice, which may hold " b/" itself

	a, okA := strings.CutPrefix(unquote(names[:half]), "a/")
	b, okB := strings.CutPrefix(unquote(names[min(half+1, len(names)):]), "b/")

	if !okA || !okB || a != b {
		return names
	}

	return b
}

// unquote is a path as git prints it: in quotes, escaped as C's strings are,
// when it holds a quote, a control character or anything but ASCII.
func unquote(name string) string {
	if s, err := strconv.Unquote(name); err == nil && strings.HasPrefix(name, `"`) {
		return s
	}

	return name
}

// newFile is an untracked file's patch, every line added, as `git diff
// --no-index` gives it, up to limit bytes of it.
func newFile(root, path string, limit int) string {
	head := "diff --git a/" + path + " b/" + path + "\nnew file mode 100644\n"
	full := filepath.Join(root, path)

	st, err := os.Lstat(full)

	switch {
	case err != nil: // gone since
		return head
	case Nested(path):
		return head + "a repository of its own\n"
	case limit <= 0:
		return head + "not shown: too much is untracked\n"
	}

	var text []byte

	switch {
	case st.Mode()&os.ModeSymlink != 0:
		target, _ := os.Readlink(full) // gone since: empty
		text = []byte(target)

	case !st.Mode().IsRegular(): // a pipe would wait for its writer
		return head + "not a file\n"

	default:
		f, err := os.Open(full)
		if err != nil {
			return head + err.Error() + "\n"
		}

		text, _ = io.ReadAll(io.LimitReader(f, int64(limit)+1)) // cut short, the next load reads it again
		_ = f.Close()
	}

	if bytes.IndexByte(text[:min(len(text), 8000)], 0) >= 0 {
		return head + "Binary files /dev/null and b/" + path + " differ\n"
	}

	if len(text) == 0 {
		return head
	}

	cut := len(text) > limit
	if cut {
		text = text[:limit]
	}

	lines := strings.SplitAfter(strings.TrimSuffix(string(text), "\n"), "\n")

	var b strings.Builder

	fmt.Fprintf(&b, "%s@@ -0,0 +1,%d @@\n+%s\n", head, len(lines), strings.Join(lines, "+"))

	switch {
	case cut:
		b.WriteString("[truncated at 1 MiB]\n")
	case text[len(text)-1] != '\n':
		b.WriteString("\\ No newline at end of file\n")
	}

	return b.String()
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
// lines, which bring their endings; every other line keeps its own.
func StageChange(path string, a0, a1 int, old, lines []string) error {
	root, err := Root(filepath.Dir(path))
	if err != nil {
		return err
	}

	prefix, err := Run(filepath.Dir(path), "rev-parse", "--show-prefix")
	if err != nil {
		return err
	}

	name := strings.TrimSuffix(prefix, "\n") + filepath.Base(path) // from the root, which update-index counts from wherever it runs

	mode, sha, err := indexEntry(root, name)

	switch {
	case err != nil:
		return err
	case !textMode(mode):
		return fmt.Errorf("%s has no staged text: stage the whole file", name)
	}

	text, err := FileAt("", path)
	if err != nil {
		return err
	}

	staged := splitLines(text)
	if a0 < 0 || a1 > len(staged) || a0 > a1 || !slices.EqualFunc(staged[a0:a1], old, func(l, o string) bool {
		return strings.TrimSuffix(strings.ReplaceAll(l, "\r\n", "\n"), "\n") == o
	}) {
		return errStagedMoved
	}

	filters, err := cleaning(root, name, sha, text)
	if err != nil {
		return err
	}

	out := slices.Concat(staged[:a0], lines, staged[a1:])
	for i := range len(out) - 1 {
		switch { // the staged text's last line, which had no newline, ends as the lines beside it
		case strings.HasSuffix(out[i], "\n"):
		case strings.Contains(out[max(i-1, 0)]+out[i+1], "\r\n"):
			out[i] += "\r\n"
		default:
			out[i] += "\n"
		}
	}

	if sha, err = hashObject(root, strings.Join(out, ""), "-w", filters); err != nil {
		return err
	}

	return writeIndex(root, mode, sha, name)
}

// splitLines are text's lines with their endings, an empty text's one empty.
func splitLines(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	if n := len(lines) - 1; n > 0 && lines[n] == "" {
		lines = lines[:n]
	}

	return lines
}

// cleaning is hash-object's argument for an edited text of path, whose staged
// blob sha a checkout writes as text: through path's filters when they take
// text back to that blob, else as it is where only its CRLFs tell the two
// apart, which `git add` leaves alone once they are staged. Any other text
// would change in lines nobody chose.
func cleaning(root, path, sha, text string) (string, error) {
	through := "--path=" + path

	back, err := hashObject(root, text, through)
	if err != nil || back == sha {
		return through, err
	}

	asIs, err := hashObject(root, text, noFilters)
	if err != nil {
		return "", err
	}

	lf, err := hashObject(root, strings.ReplaceAll(text, "\r\n", "\n"), noFilters)
	if err != nil {
		return "", err
	}

	if asIs != sha || back != lf {
		return "", fmt.Errorf("a filter changes more of %s than this: stage the whole file", path)
	}

	return noFilters, nil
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

// Origin is the repository root's origin names, as host/path; "" for none.
func Origin(root string) string {
	out, err := Run(root, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}

	return repository(strings.TrimSpace(out))
}

// repository is remote url as host/path, without its scheme, user, port and
// .git: a clone over ssh and one over https read the same, and no token in
// the url gets out. "" for a path on this machine, which names another
// repository on the next one.
func repository(remote string) string {
	host, path, scp := strings.Cut(remote, ":")

	switch {
	case strings.Contains(remote, "://"):
		u, err := url.Parse(remote)
		if err != nil {
			return ""
		}

		host, path = u.Hostname(), u.Path

	case !scp || len(host) < 2 || strings.ContainsAny(host, `/\`): // no host:path, or C:\path
		return ""
	}

	host = host[strings.LastIndex(host, "@")+1:]
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")

	if host == "" || path == "" {
		return ""
	}

	return host + "/" + path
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

	// The commits the branches hold that base does not, on any remote either
	// (a fetch moves it there first), with their parents: what is not among
	// them is on base.
	off := append(append([]string{"log", "--format=%H %P"}, refs...), "--not", "refs/heads/"+base, "--glob=refs/remotes/*/"+base, "--")

	var (
		outs [2]string
		errs [2]error
	)

	Each(2, func(i int) {
		outs[i], errs[i] = Run(root, [][]string{append([]string{"log", "-g", "--date=unix", "--format=%gD %H %gs"}, refs...), off}[i]...)
	})

	if errs[0] != nil || errs[1] != nil {
		return forks
	}

	starts, stood := map[string]branchStart{}, map[string]map[string]arrival{}

	for line := range strings.SplitSeq(strings.TrimSpace(outs[0]), "\n") { // newest first: a branch's last line is its creation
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

	parents := map[string][]string{}

	for line := range strings.SplitSeq(strings.TrimSpace(outs[1]), "\n") {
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
		return do(root, "worktree", "add", path, branch)
	}

	return do(root, "worktree", "add", "-b", branch, path)
}

// CheckRemovable is why RemoveWorktree would refuse worktree path for what is
// in it, nil when it would not: git has no dry run of that. Ignored files are
// no reason, nor is a directory that is gone.
func CheckRemovable(path string) error {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}

	out, err := Run(path, "status", "--porcelain")
	if err != nil {
		return err
	}

	if out != "" {
		return errors.New("it has uncommitted files: commit or delete them first")
	}

	dir, err := gitDir(path)
	if err != nil {
		return err
	}

	if _, err := os.Stat(filepath.Join(dir, "modules")); err == nil { // what git goes by
		return errors.New("it has submodules: git worktree remove --force removes it")
	}

	return nil
}

// RemoveWorktree runs `git worktree remove`, which refuses a worktree with
// changes in it.
func RemoveWorktree(root, path string) error {
	return do(root, "worktree", "remove", path)
}

// UnlockWorktree runs `git worktree unlock`.
func UnlockWorktree(root, path string) error {
	return do(root, "worktree", "unlock", path)
}

// ListFiles returns repo-relative files honoring .gitignore, capped at limit.
// The untracked ones come first, as git lists them, and are left out first.
// Outside a repo it walks the directory, skipping dot-dirs.
func ListFiles(dir string, limit int) []string {
	var files []string

	if out, err := Run(dir, "ls-files", "-z", "-t", "--cached", "--others", "--exclude-standard"); err == nil {
		var tracked []string

		for f := range strings.SplitSeq(out, "\x00") {
			tag, name, _ := strings.Cut(f, " ")

			switch {
			case name == "":
			case tag == "?":
				files = append(files, name)
			case len(tracked) < limit:
				tracked = append(tracked, name)
			}
		}

		return append(files[:min(len(files), limit-len(tracked))], tracked...)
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
