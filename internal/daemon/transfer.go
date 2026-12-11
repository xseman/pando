package daemon

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strings"

	"github.com/xseman/pando/internal/proto"
)

// side is one end of a session's move: this machine, or a host's.
type side struct {
	host string // "" for this machine
	home string
	call func(method string, params, result any) error
	sh   func(script string, args ...string) *exec.Cmd // sh running script with args as $1… there
}

// here is this machine as a side of a move.
func (d *Daemon) here() side {
	home, _ := os.UserHomeDir()

	return side{home: home, call: d.callHere, sh: func(script string, args ...string) *exec.Cmd {
		return exec.Command("sh", append([]string{"-c", script, "sh"}, args...)...)
	}}
}

// side is host name's end of a move, "" for this machine's; a host that is
// not reached has none.
func (d *Daemon) side(name string) (side, error) {
	if name == "" {
		return d.here(), nil
	}

	d.hostsMu.Lock()
	r := d.hosts[name]

	var state, why, home string
	if r != nil {
		state, why, home = r.state, r.err, r.home
	}
	d.hostsMu.Unlock()

	switch {
	case r == nil:
		return side{}, fmt.Errorf("%s is not one of hosts", name)
	case state != "connected":
		return side{}, fmt.Errorf("%s is %s: %s", name, state, why)
	}

	return side{
		host: name, home: home,
		call: func(method string, params, result any) error { return proto.CallAt(r.sock, method, params, result) },
		sh:   func(script string, args ...string) *exec.Cmd { return d.link.shell(name, script, args...) },
	}, nil
}

// callHere is a call to this daemon from inside it.
func (d *Daemon) callHere(method string, params, result any) error {
	raw, err := json.Marshal(params)
	if err != nil {
		return err
	}

	v, err := d.dispatch(method, raw)
	if err != nil || result == nil {
		return err
	}

	b, err := json.Marshal(v)
	if err != nil {
		return err
	}

	return json.Unmarshal(b, result)
}

// run is script's stdout there, trimmed; failed, what it said.
func (s side) run(script string, args ...string) (string, error) {
	out, err := stdout(s.sh(script, args...))

	return strings.TrimSpace(string(out)), err
}

// gitScript runs git in $1 with the rest, in English and asking nothing;
// the commits a move makes to carry a worktree are pando's.
const gitScript = `cd "$1" || exit; shift
export GIT_TERMINAL_PROMPT=0 LANGUAGE=en GIT_AUTHOR_NAME=pando GIT_AUTHOR_EMAIL=pando@localhost GIT_COMMITTER_NAME=pando GIT_COMMITTER_EMAIL=pando@localhost
exec git "$@"`

func (s side) git(dir string, args ...string) (string, error) {
	return s.run(gitScript, append([]string{dir}, args...)...)
}

// treeScript writes worktree $1 as a tree, untracked files in and ignored
// ones out, through a copy of its index: the index itself is left alone.
const treeScript = `cd "$1" || exit
idx=$(git rev-parse --git-path index) || exit
tmp="$idx.pando-$$"
cp "$idx" "$tmp" 2>/dev/null
GIT_INDEX_FILE=$tmp git add -A && GIT_INDEX_FILE=$tmp git write-tree
s=$?; rm -f "$tmp"; exit $s`

// leftRef marks a worktree a session left, at the state it left it in: a
// session coming back may lay its own over that, not over changes since.
const leftRef = "refs/worktree/pando-left"

// snapshot is a worktree as its session leaves it: commits carrying HEAD,
// the index on it and the worktree on that.
type snapshot struct {
	root                string // the project's checkout
	branch              string // "" for a detached HEAD
	head, index, tree   string
	origin              string // the project's origin, for a repository made for it elsewhere
	mainBranch, mainRev string // what its checkout has out, for the same
}

// snapshot takes worktree dir as it is, under ref.
func (s side) snapshot(dir, ref string) (snapshot, error) {
	var sn snapshot

	common, err := s.git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return sn, fmt.Errorf("%s: %w", dir, err)
	}

	if path.Base(common) != ".git" {
		return sn, fmt.Errorf("%s: its repository is bare", dir)
	}

	sn.root = path.Dir(common)

	if sn.head, err = s.git(dir, "rev-parse", "-q", "--verify", "HEAD"); err != nil || sn.head == "" {
		return sn, fmt.Errorf("%s has no commit yet", dir)
	}

	sn.branch, _ = s.git(dir, "symbolic-ref", "--short", "-q", "HEAD")
	sn.origin, _ = s.git(dir, "remote", "get-url", "origin")
	sn.mainBranch, _ = s.git(sn.root, "symbolic-ref", "--short", "-q", "HEAD")
	sn.mainRev, _ = s.git(sn.root, "rev-parse", "-q", "--verify", "HEAD")

	index, err := s.git(dir, "write-tree")
	if err != nil {
		return sn, fmt.Errorf("%s: finish its merge first: %w", dir, err)
	}

	tree, err := s.run(treeScript, dir)
	if err != nil {
		return sn, fmt.Errorf("%s: %w", dir, err)
	}

	if sn.index, err = s.git(dir, "commit-tree", index, "-p", sn.head, "-m", "pando: the index"); err != nil {
		return sn, err
	}

	if sn.tree, err = s.git(dir, "commit-tree", tree, "-p", sn.index, "-m", "pando: the worktree"); err != nil {
		return sn, err
	}

	_, err = s.git(dir, "update-ref", ref, sn.tree)

	return sn, err
}

// repo makes sure a repository is at root, making one when nothing is
// there; made says it did.
func (s side) repo(root, origin string) (made bool, err error) {
	out, err := s.run(`[ -e "$1/.git" ] && exit
[ -e "$1" ] && [ -n "$(ls -A "$1")" ] && { echo "$1 is there and holds no git repository" >&2; exit 1; }
mkdir -p "$1" && git init -q "$1" && echo made`, root)
	if err != nil || out != "made" {
		return false, err
	}

	if origin != "" {
		_, err = s.git(root, "remote", "add", "origin", origin)
	}

	return true, err
}

// restore lays snapshot sn into worktree dir of the repository at root: a
// new worktree, or one this session left or that is clean.
func (s side) restore(dir, root string, sn snapshot) error {
	if _, err := s.run(`[ -e "$1" ]`, dir); err == nil {
		return s.restoreInto(dir, root, sn)
	}

	if _, err := s.run(`mkdir -p "$(dirname "$1")"`, dir); err != nil {
		return err
	}

	var err error

	switch at, _ := s.git(root, "rev-parse", "-q", "--verify", "refs/heads/"+sn.branch); {
	case sn.branch == "":
		_, err = s.git(root, "worktree", "add", "-q", "--detach", dir, sn.head)
	case at == "":
		_, err = s.git(root, "worktree", "add", "-q", "-b", sn.branch, dir, sn.head)
	default:
		if wt := s.checkedOut(root, sn.branch); wt != "" {
			return fmt.Errorf("branch %s is checked out in %s", sn.branch, wt)
		}

		if at != sn.head {
			if _, err := s.git(root, "merge-base", "--is-ancestor", at, sn.head); err != nil {
				return fmt.Errorf("branch %s there has commits the session's lacks", sn.branch)
			}

			if _, err := s.git(root, "branch", "-f", sn.branch, sn.head); err != nil {
				return err
			}
		}

		_, err = s.git(root, "worktree", "add", "-q", dir, sn.branch)
	}

	if err != nil {
		return err
	}

	return s.lay(dir, sn.head+"^{tree}", sn)
}

// restoreInto lays sn over worktree dir, which is there already: a new
// repository's empty checkout, the worktree as the session left it, or a
// clean one on its branch. Changes made since are not overwritten.
func (s side) restoreInto(dir, root string, sn snapshot) error {
	common, err := s.git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || common != path.Join(root, ".git") {
		return fmt.Errorf("%s is there and is no worktree of %s", dir, root)
	}

	head, _ := s.git(dir, "rev-parse", "-q", "--verify", "HEAD")

	now, err := s.run(treeScript, dir)
	if err != nil {
		return err
	}

	empty, _ := s.run(`cd "$1" && git mktree </dev/null`, dir)
	left, _ := s.git(dir, "rev-parse", "-q", "--verify", leftRef)
	rev := func(r string) string {
		v, _ := s.git(dir, "rev-parse", "-q", "--verify", r)

		return v
	}

	switch {
	case head == "" && now == empty: // a repository just made
	case left != "" && head == rev(left+"~2") && now == rev(left+"^{tree}"): // as the session left it
	case head != "" && now == rev("HEAD^{tree}"): // clean, and no commit made since that the session lacks
		if _, err := s.git(dir, "merge-base", "--is-ancestor", head, sn.head); err != nil {
			return fmt.Errorf("%s has commits the session's branch lacks: merge them into it first", dir)
		}

	default:
		return fmt.Errorf("%s has changes the session did not leave there: commit, stash or discard them first", dir)
	}

	branch, _ := s.git(dir, "symbolic-ref", "--short", "-q", "HEAD")
	if head != "" && branch != sn.branch {
		return fmt.Errorf("%s is on %s, the session on %s", dir, cmp.Or(branch, "a detached HEAD"), cmp.Or(sn.branch, "a detached HEAD"))
	}

	if sn.branch == "" {
		_, err = s.git(dir, "update-ref", "--no-deref", "HEAD", sn.head)
	} else if _, err = s.git(dir, "update-ref", "refs/heads/"+sn.branch, sn.head); err == nil && head == "" {
		_, err = s.git(dir, "symbolic-ref", "HEAD", "refs/heads/"+sn.branch)
	}

	if err != nil {
		return err
	}

	if err := s.lay(dir, now, sn); err != nil {
		return err
	}

	_, _ = s.git(dir, "update-ref", "-d", leftRef) // none: nothing to drop

	return nil
}

// lay turns worktree dir, whose files are tree base now, into sn's: its
// files, then its index.
func (s side) lay(dir, base string, sn snapshot) error {
	for _, args := range [][]string{
		{"read-tree", base},
		{"update-index", "-q", "--refresh"},
		{"read-tree", "-m", "-u", base, sn.tree},
		{"read-tree", sn.index},
		{"update-index", "-q", "--refresh"},
	} {
		if _, err := s.git(dir, args...); err != nil && args[0] != "update-index" { // it fails on files it had to read again
			return err
		}
	}

	return nil
}

// checkedOut is the worktree of root that has branch out, "" for none.
func (s side) checkedOut(root, branch string) string {
	out, _ := s.git(root, "worktree", "list", "--porcelain")

	var wt string

	for l := range strings.Lines(out) {
		l = strings.TrimSpace(l)
		if p, ok := strings.CutPrefix(l, "worktree "); ok {
			wt = p
		}

		if l == "branch refs/heads/"+branch {
			return wt
		}
	}

	return ""
}

// claudeProject is the directory Claude Code keeps the conversations of
// work in dir in, under its projects/. ponytail: claude cuts a path over
// 200 characters and adds a hash; such a worktree moves without its chat.
func claudeProject(dir string) string { return nonWord.ReplaceAllString(dir, "-") }

var nonWord = regexp.MustCompile(`[^A-Za-z0-9]`)

// copyConversation copies claude conversation c of the session in dir on
// from to the session in to dir there, into to's default config: what the
// session there resumes. found is false when c has no transcript yet.
func copyConversation(from, to side, c proto.Conversation, dir, toDir string) (found bool, err error) {
	fromCfg, toCfg := from.home+"/.claude", to.home+"/.claude"
	if from.host == "" {
		fromCfg = claudeDirIn(c.Env)
	}

	if to.host == "" {
		toCfg = claudeDir()
	}

	for _, kv := range c.Env {
		if v, ok := strings.CutPrefix(kv, "CLAUDE_CONFIG_DIR="); ok && v != "" && from.host != "" {
			fromCfg = v
		}
	}

	// Its own worktree's first: a copy's, elsewhere, holds the conversation as
	// it was then. Else the newest.
	at, _ := from.run(`cd "$1" 2>/dev/null || exit
if [ -f "$3/$2.jsonl" ]; then echo "$3/$2.jsonl"; else ls -dt -- */"$2.jsonl" 2>/dev/null | head -n 1; fi`, fromCfg+"/projects", c.ID, claudeProject(dir))
	if at == "" {
		return false, nil
	}

	project := path.Dir(at)
	if toDir != dir {
		project = claudeProject(toDir)
	}

	src := from.sh(`cd "$1" || exit
if [ -d "$2" ]; then exec tar -chf - -- "$2.jsonl" "$2"; fi
exec tar -chf - -- "$2.jsonl"`, fromCfg+"/projects/"+path.Dir(at), c.ID)
	dst := to.sh(`mkdir -p "$1" && cd "$1" && exec tar -xf -`, toCfg+"/projects/"+project)

	return true, pipe(src, dst)
}

// pipe runs src into dst.
func pipe(src, dst *exec.Cmd) error {
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}

	var serr, derr bytes.Buffer

	src.Stdout, src.Stderr, dst.Stdin, dst.Stderr = w, &serr, r, &derr

	if err := dst.Start(); err != nil {
		_ = r.Close()
		_ = w.Close()

		return err
	}

	err = src.Run()

	_ = w.Close()
	_ = r.Close()

	if werr := dst.Wait(); err == nil && werr != nil {
		return lastLine(derr.String(), werr.Error())
	}

	if err != nil {
		return lastLine(serr.String(), err.Error())
	}

	return nil
}

// moveHost is session.host: the session leaves its machine for p.Host's,
// "" for this one, with its worktree's commits, staged and unstaged
// changes and untracked files, and its claude's conversation; another
// agent starts afresh there. The session it left is killed; its worktree
// stays, marked as left. A failure before the new session starts leaves
// the session where it was. With p.Copy the session stays as it is, and
// its copy there gets a worktree on a branch of its own and a fork of the
// conversation.
func (d *Daemon) moveHost(p proto.SessionHostParams) (proto.Session, error) {
	fromName, id := proto.SplitHost(p.ID)

	d.hostsMu.Lock()
	if d.hosts[fromName] == nil { // a name with a colon in it
		fromName, id = "", p.ID
	}
	d.hostsMu.Unlock()

	toName := p.Host
	if toName == "local" {
		toName = ""
	}

	switch {
	case fromName == toName:
		return proto.Session{}, fmt.Errorf("session %s is there already", p.ID)
	case fromName != "" && toName != "":
		return proto.Session{}, errors.New("a session moves between this machine and a host: move it here first")
	}

	from, err := d.side(fromName)
	if err != nil {
		return proto.Session{}, err
	}

	to, err := d.side(toName)
	if err != nil {
		return proto.Session{}, err
	}

	byID := func(id string) map[string]string { return map[string]string{"id": id} }

	var info proto.Session
	if err := from.call("session.get", byID(id), &info); err != nil {
		return proto.Session{}, err
	}

	id = info.ID

	if p.Copy {
		s, err := d.carry(from, to, info, true)
		if err != nil {
			return proto.Session{}, fmt.Errorf("session %s was not copied: %w", id, err)
		}

		return s, nil
	}

	// Asleep, the agent has let go of its conversation and its files. One
	// that cannot sleep (no resume) is taken as it runs, and starts afresh.
	slept := info.Status != "asleep" && from.call("session.sleep", byID(id), nil) == nil
	if slept {
		if err := from.call("session.get", byID(id), &info); err != nil {
			return proto.Session{}, err
		}
	}

	moved, err := d.carry(from, to, info, false)
	if err != nil {
		if slept {
			_ = from.call("session.wake", byID(id), nil) // back as it was; failed, it stays asleep
		}

		return proto.Session{}, fmt.Errorf("session %s stays where it is: %w", id, err)
	}

	var now proto.Session
	if err := from.call("session.get", byID(id), &now); err == nil && slept && now.Status != "asleep" {
		return moved, fmt.Errorf("session %s woke while it moved: it runs on both machines now", id)
	}

	return moved, from.call("session.kill", byID(id), nil)
}

// carry starts session info of from on to, over its worktree's state and
// its conversation: the new session, as this daemon lists it. A copy gets
// a new worktree on a branch of its own, and the session it was made from
// is left unmarked.
func (d *Daemon) carry(from, to side, info proto.Session, copied bool) (proto.Session, error) {
	dir := info.Workspace

	toDir, ok := mapHome(dir, from.home, to.home)
	if !ok && !copied {
		return proto.Session{}, fmt.Errorf("%s is outside the home directory: it has no place on %s", dir, cmp.Or(to.host, "this machine"))
	}

	ref := "refs/pando/moved/" + info.ID

	sn, err := from.snapshot(dir, ref)
	if err != nil {
		return proto.Session{}, err
	}

	defer func() { _, _ = from.git(dir, "update-ref", "-d", ref) }()

	// ponytail: the repository there is the one at the same place under its
	// home; one elsewhere is not found by its origin.
	toRoot, ok := mapHome(sn.root, from.home, to.home)
	if !ok {
		return proto.Session{}, fmt.Errorf("%s is outside the home directory: it has no place on %s", sn.root, cmp.Or(to.host, "this machine"))
	}

	made, err := to.repo(toRoot, sn.origin)
	if err != nil {
		return proto.Session{}, err
	}

	main := made && sn.mainBranch != "" && sn.mainRev != "" && (copied || sn.root != dir) // a moved session's own checkout is laid by restore
	if err := d.bring(from, to, sn, ref, dir, toRoot, main); err != nil {
		return proto.Session{}, err
	}

	defer func() { _, _ = to.git(toRoot, "update-ref", "-d", ref) }()

	if copied {
		if toDir, err = to.branchOff(toRoot, &sn); err != nil {
			return proto.Session{}, err
		}
	}

	if err := to.restore(toDir, toRoot, sn); err != nil {
		return proto.Session{}, err
	}

	unmark := func() {}

	if !copied {
		if _, err := from.git(dir, "update-ref", leftRef, sn.tree); err != nil {
			return proto.Session{}, err
		}

		unmark = func() { // it stays here; there, what restore laid is the session's, for the next try to lay again
			_, _ = from.git(dir, "update-ref", "-d", leftRef)
			_, _ = to.git(toDir, "update-ref", leftRef, sn.tree)
		}
	}

	params := map[string]any{"workspace": toDir, "agent": info.Agent}

	d.mu.Lock()
	if d.state.Agents[info.Agent] == nil && !isShellAgent(info.Agent) { // a command of its own, no agent: the same runs there
		params["cmd"] = info.Cmd
	}
	d.mu.Unlock()

	if c := info.Conversation; c != nil && conversations[c.Agent] != nil && (!copied || forkArgs[c.Agent] != nil) {
		found, err := copyConversation(from, to, *c, dir, toDir)
		if err != nil {
			unmark()
			return proto.Session{}, fmt.Errorf("its conversation: %w", err)
		}

		d.mu.Lock()

		resume := withID(d.state.ResumeID[c.Agent], c.ID)
		if to.host == "" {
			resume = d.byID(c.Agent, c.ID)
		}
		d.mu.Unlock()

		if copied && len(resume) > 0 {
			resume = append(resume, forkArgs[c.Agent]...)
		}

		if found && len(resume) > 0 {
			// The default profile there: the config the transcript went to.
			params["agent"], params["cmd"], params["env"] = c.Agent, resume, []string{}
		}
	}

	_ = to.call("project.add", map[string]string{"path": toRoot}, nil) // listed there already, or it shows as a folder

	var s proto.Session
	if err := to.call("session.new", params, &s); err != nil {
		unmark()
		return proto.Session{}, err
	}

	if info.Name != "" && to.call("session.rename", map[string]string{"id": s.ID, "name": info.Name}, nil) == nil {
		s.Name = info.Name // a session there has the name already: this one goes without
	}

	if to.host != "" {
		s = hereSession(to.host, s)
	}

	return s, nil
}

// branchOff makes a copy of snapshot sn a worktree of the repository at
// root on a branch of its own, sn's branch named for the machine with a
// number when that is taken, and points sn at it: the worktree's path.
func (s side) branchOff(root string, sn *snapshot) (string, error) {
	machine := s.host
	if machine == "" {
		machine, _ = os.Hostname()
	}

	machine = machine[strings.LastIndex(machine, "@")+1:]
	machine, _, _ = strings.Cut(machine, ".")
	name := cmp.Or(sn.branch, "detached") + "-" + unsafeBranch.ReplaceAllString(machine, "-")

	branch := name
	for n := 2; ; n++ {
		if at, _ := s.git(root, "rev-parse", "-q", "--verify", "refs/heads/"+branch); at == "" {
			break
		}

		if n > 9 {
			return "", fmt.Errorf("branches %s to %s-9 are taken", name, name)
		}

		branch = fmt.Sprintf("%s-%d", name, n)
	}

	if _, err := s.git(root, "branch", branch, sn.head); err != nil {
		return "", err
	}

	var ws proto.Workspace
	if err := s.call("workspace.new", map[string]string{"project": root, "branch": branch}, &ws); err != nil {
		_, _ = s.git(root, "branch", "-D", branch)
		return "", err
	}

	sn.branch = branch

	return ws.Path, nil
}

// bring gets sn's commits, under ref, from from's repository to to's at
// toRoot, through git on this machine; with main, one just made, its
// project's checkout too.
func (d *Daemon) bring(from, to side, sn snapshot, ref, dir, toRoot string, main bool) error {
	var args []string

	switch from.host {
	case "":
		args = []string{"push", "-q", "--no-verify", d.link.url(to.host, toRoot), sn.tree + ":" + ref}
		if main {
			args = append(args, sn.mainRev+":refs/pando/main")
		}

	default:
		args = []string{"fetch", "-q", "--no-tags", d.link.url(from.host, sn.root), ref + ":" + ref}
		if main {
			args = append(args, "refs/heads/"+sn.mainBranch+":refs/pando/main")
		}
	}

	at := dir
	if from.host != "" {
		at = toRoot
	}

	cmd := exec.Command("git", append([]string{"-C", at}, args...)...)
	cmd.Env = append(append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LANGUAGE=en"), d.link.gitEnv(cmp.Or(from.host, to.host))...)

	if _, err := stdout(cmd); err != nil {
		return err
	}

	if !main {
		return nil
	}

	_, err := to.run(`cd "$1" || exit
git update-ref "refs/heads/$2" refs/pando/main && git symbolic-ref HEAD "refs/heads/$2" && git reset -q --hard && git update-ref -d refs/pando/main`, toRoot, sn.mainBranch)

	return err
}
