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
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// side is one end of a session's move: this machine, or a host's.
type side struct {
	host string // "" for this machine
	home string
	env  map[string]string // the agents' config variables its daemon runs with
	call func(method string, params, result any) error
	sh   func(script string, args ...string) *exec.Cmd // sh running script with args as $1… there
}

// here is this machine as a side of a move.
func (d *Daemon) here() side {
	home, _ := os.UserHomeDir()

	return side{home: home, env: configEnv(), call: d.callHere, sh: func(script string, args ...string) *exec.Cmd {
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

	var (
		state, why, home string
		env              map[string]string
	)

	if r != nil {
		state, why, home, env = r.state, r.err, r.home, r.env
	}
	d.hostsMu.Unlock()

	switch {
	case r == nil:
		return side{}, fmt.Errorf("%s is not one of hosts", name)
	case state != "connected":
		return side{}, fmt.Errorf("%s is %s: %s", name, state, why)
	}

	return side{
		host: name, home: home, env: env,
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

	v, err := d.dispatch(method, raw, nil)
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

	for _, rev := range []string{sn.head, sn.index, sn.tree} {
		if !objectName.MatchString(rev) { // git here takes them as arguments: a host could answer with an option
			return sn, fmt.Errorf("%s: git on %s answers %q, which is no commit", dir, cmp.Or(s.host, "this machine"), rev)
		}
	}

	if strings.HasPrefix(sn.branch, "-") {
		return sn, fmt.Errorf("%s: git on %s answers %q, which is no branch", dir, cmp.Or(s.host, "this machine"), sn.branch)
	}

	_, err = s.git(dir, "update-ref", ref, sn.tree)

	return sn, err
}

// objectName is a full SHA-1 or SHA-256 name of a git object.
var objectName = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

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
		if _, err := s.git(root, "remote", "add", "origin", origin); err != nil {
			s.unmake(root)

			return false, err
		}
	}

	return true, nil
}

// unmake takes away the repository repo made at root when what fills it
// failed: left empty, the next try would take it for the project.
func (s side) unmake(root string) {
	_, _ = s.run(`rm -rf -- "$1"`, root) // repo made it in an empty place: nothing else is in it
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
	head, now, clean, err := s.untouched(dir, root, sn.branch)
	if err != nil {
		return err
	}

	// git's read-tree -u writes over an ignored file in its way, and an
	// ignored file is no change untouched sees: one the session brings
	// would take the place of this one's, say a .env it committed there.
	out, _ := s.git(dir, "diff-tree", "-r", "--name-only", "--diff-filter=A", now, sn.tree)
	added := strings.FieldsFunc(out, func(r rune) bool { return r == '\n' }) // a name may hold spaces

	ignored := ""
	if len(added) > 0 { // a node_modules lists a lot
		ignored, _ = s.git(dir, "ls-files", "-o", "-i", "--exclude-standard")
	}

	for f := range strings.Lines(ignored) {
		f = strings.TrimSuffix(f, "\n")
		if slices.ContainsFunc(added, func(a string) bool {
			return a == f || strings.HasPrefix(f, a+"/") || strings.HasPrefix(a, f+"/") // a file of the session's where an ignored folder is, or a folder where a file is
		}) {
			return fmt.Errorf("%s is ignored in %s and the session brings its own: move it away first", f, dir)
		}
	}

	if clean { // and no commit made since that the session lacks
		if _, err := s.git(dir, "merge-base", "--is-ancestor", head, sn.head); err != nil {
			return fmt.Errorf("%s has commits the session's branch lacks: merge them into it first", dir)
		}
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

// untouched refuses worktree dir of the repository at root for a session on
// branch to be laid over, unless it is as that session left it, clean, or
// in a repository just made: head and now are its HEAD and its files as a
// tree, clean says it is clean on a HEAD of its own.
func (s side) untouched(dir, root, branch string) (head, now string, clean bool, err error) {
	common, err := s.git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || common != path.Join(root, ".git") {
		return "", "", false, fmt.Errorf("%s is there and is no worktree of %s", dir, root)
	}

	head, _ = s.git(dir, "rev-parse", "-q", "--verify", "HEAD")

	if now, err = s.run(treeScript, dir); err != nil {
		return "", "", false, err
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
	case head != "" && now == rev("HEAD^{tree}"):
		clean = true
	default:
		return "", "", false, fmt.Errorf("%s has changes the session did not leave there: commit, stash or discard them first", dir)
	}

	on, _ := s.git(dir, "symbolic-ref", "--short", "-q", "HEAD")
	if head != "" && on != branch {
		return "", "", false, fmt.Errorf("%s is on %s, the session on %s", dir, cmp.Or(on, "a detached HEAD"), cmp.Or(branch, "a detached HEAD"))
	}

	return head, now, clean, nil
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

// conversationID is an id that is no option to the program that resumes it,
// nor a path.
var conversationID = regexp.MustCompile(`^\w[\w-]*$`)

// copyConversation copies claude conversation c of the session in dir on
// from to the session in to dir there, into to's default config: what the
// session there resumes. id is the conversation it copied, "" when c has no
// transcript yet: c, or the one c is a copy of with nothing said in it.
func copyConversation(from, to side, c proto.Conversation, dir, toDir string) (id string, err error) {
	if !conversationID.MatchString(c.ID) {
		return "", fmt.Errorf("%q is no conversation id", c.ID)
	}

	fromCfg, toCfg := from.configDir(configMarks["claude"]), to.configDir(configMarks["claude"])

	for _, kv := range c.Env { // its profile's
		if v, ok := strings.CutPrefix(kv, "CLAUDE_CONFIG_DIR="); ok && v != "" {
			fromCfg = v
		}
	}

	// Its own worktree's first: a copy's, elsewhere, holds the conversation as
	// it was then. Else the newest.
	at, _ := from.run(`cd "$1" 2>/dev/null || exit
if [ -f "$3/$2.jsonl" ]; then echo "$3/$2.jsonl"; else ls -dt -- */"$2.jsonl" 2>/dev/null | head -n 1; fi`, fromCfg+"/projects", c.ID, claudeProject(dir))
	if at == "" {
		if c.Job == "" {
			return "", nil
		}

		state, _ := from.run(`cat "$1"`, fromCfg+"/jobs/"+c.Job+"/state.json")
		c.ID, c.Job = copiedFrom([]byte(state), c.ID), ""

		if c.ID == "" {
			return "", nil
		}

		return copyConversation(from, to, c, dir, toDir)
	}

	project := claudeProject(path.Dir(at)) // as it is, but for a path a host made up
	if toDir != dir {
		project = claudeProject(toDir)
	}

	src := from.sh(`cd "$1" || exit
if [ -d "$2" ]; then exec tar -chf - -- "$2.jsonl" "$2"; fi
exec tar -chf - -- "$2.jsonl"`, fromCfg+"/projects/"+path.Dir(at), c.ID)
	dst := to.sh(`mkdir -p "$1" && cd "$1" && exec tar -xf -`, toCfg+"/projects/"+project)

	return c.ID, pipe(src, dst)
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
	from, to, info, err := d.ends(p)
	if err != nil {
		return proto.Session{}, err
	}

	id := info.ID
	blocked := func() error {
		c := d.hostCheck(from, to, info, p.Copy)
		if len(c.Blocks) == 0 {
			return nil
		}

		return fmt.Errorf("session %s stays where it is: %s", id, strings.Join(c.Blocks, "; "))
	}

	// A copy leaves the session running as it was: nothing for a wake to
	// race, so it is no carry the guard below refuses wakes for.
	if p.Copy {
		if err := blocked(); err != nil {
			return proto.Session{}, err
		}

		s, err := d.carry(from, to, info, true)
		if err != nil {
			return proto.Session{}, fmt.Errorf("session %s was not copied: %w", id, err)
		}

		return s, nil
	}

	key := proto.OnHost(from.host, id)

	d.hostsMu.Lock()
	if d.carrying[key] {
		d.hostsMu.Unlock()

		return proto.Session{}, fmt.Errorf("session %s is moving to another machine already", p.ID)
	}

	d.carrying[key] = true
	d.hostsMu.Unlock()

	defer func() {
		d.hostsMu.Lock()
		delete(d.carrying, key)
		d.hostsMu.Unlock()
	}()

	if err := blocked(); err != nil {
		return proto.Session{}, err
	}

	byID := func(id string) map[string]string { return map[string]string{"id": id} }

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
		d.hostsMu.Lock()
		delete(d.carrying, key) // its own wake back is no client's
		d.hostsMu.Unlock()

		if slept {
			_ = from.call("session.wake", byID(id), nil) // back as it was; failed, it stays asleep
		}

		return proto.Session{}, fmt.Errorf("session %s stays where it is: %w", id, err)
	}

	var now proto.Session
	if err := from.call("session.get", byID(id), &now); err == nil && (slept || info.Status == "asleep") && now.Status != "asleep" { // its host wakes it on its own too: a schedule
		return moved, fmt.Errorf("session %s woke while it moved: it runs on both machines now", id)
	}

	return moved, from.call("session.kill", byID(id), nil)
}

// wakers are the methods that wake a session, or move it again.
var wakers = map[string]bool{"session.wake": true, "session.continue": true, "session.host": true, "session.profile": true, "session.input": true}

// notCarried refuses a client's call that would wake a session session.host
// moves now, or move it again: woken here as it goes, it would run on both
// machines. This daemon's own sessions are kept in wakeSession too, which
// every wake goes through; a host's only here. The move's own calls go to
// the daemons straight.
func (d *Daemon) notCarried(req proto.Request) error {
	d.hostsMu.Lock()
	n := len(d.carrying)
	d.hostsMu.Unlock()

	if n == 0 || !wakers[req.Method] {
		return nil
	}

	var p struct {
		ID          string
		Check, Wake bool
	}

	_ = json.Unmarshal(req.Params, &p) // params that are no object name no session: dispatch says what is wrong with them

	if p.Check || p.ID == "" || req.Method == "session.input" && !p.Wake {
		return nil
	}

	id, err := d.sessionID(p.ID)
	if err != nil {
		return nil //nolint:nilerr // dispatch says what is wrong with it
	}

	d.hostsMu.Lock()
	moving := d.carrying[id]
	d.hostsMu.Unlock()

	if moving {
		return fmt.Errorf("session %s is moving to another machine: wait for it to arrive", p.ID)
	}

	return nil
}

// ends are the two machines of the move p asks for and the session it
// moves, as the machine it is on lists it.
func (d *Daemon) ends(p proto.SessionHostParams) (from, to side, info proto.Session, err error) {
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
		return from, to, info, fmt.Errorf("session %s is there already", p.ID)
	case fromName != "" && toName != "":
		return from, to, info, errors.New("a session moves between this machine and a host: move it here first")
	}

	if from, err = d.side(fromName); err != nil {
		return from, to, info, err
	}

	if to, err = d.side(toName); err != nil {
		return from, to, info, err
	}

	err = from.call("session.get", map[string]string{"id": id}, &info)

	return from, to, info, err
}

// checkHost is session.host's check: what the move p asks for would meet.
func (d *Daemon) checkHost(p proto.SessionHostParams) (proto.HostCheck, error) {
	from, to, info, err := d.ends(p)
	if err != nil {
		return proto.HostCheck{}, err
	}

	return d.hostCheck(from, to, info, p.Copy), nil
}

// hostCheck is what moving session info from from to to, or copying it,
// would meet, found without stopping or changing anything: a place for its
// worktree, its program there, the conversation it takes along, and what
// stays behind.
func (d *Daemon) hostCheck(from, to side, info proto.Session, copied bool) proto.HostCheck {
	var c proto.HostCheck

	block := func(format string, a ...any) { c.Blocks = append(c.Blocks, fmt.Sprintf(format, a...)) }
	warn := func(format string, a ...any) { c.Warns = append(c.Warns, fmt.Sprintf(format, a...)) }
	there := cmp.Or(to.host, "this machine")
	dir := info.Workspace

	toDir, ok := mapHome(dir, from.home, to.home)
	if !ok && !copied {
		block("%s is outside the home directory: it has no place on %s", dir, there)
	}

	root := from.checkRepo(dir, block)

	toRoot, ok := mapHome(root, from.home, to.home)
	placed := false

	switch {
	case root == "":
	case !ok:
		block("%s is outside the home directory: it has no place on %s", root, there)
	case to.exists(toRoot + "/.git"):
		placed = true
	case to.holdsFiles(toRoot):
		block("%s on %s holds files and no git repository", toRoot, there)
	default:
		placed = true

		warn("%s is not on %s yet: pando makes it there and pushes the session's commits", toRoot, there)
	}

	if placed && toDir != "" && !copied {
		branch, _ := from.git(dir, "symbolic-ref", "--short", "-q", "HEAD")
		to.checkWorktree(toRoot, toDir, branch, block)

		if from.host != "" && toDir != toRoot && !to.exists(toDir) { // the host picks the place, and any program here may read it
			warn("its files go to %s on %s, a new folder", toDir, there)
		}
	}

	agent := info.Agent

	conv := info.Conversation
	carried := conv != nil && conversations[conv.Agent] != nil && (!copied || forkArgs[conv.Agent] != nil)

	if conv != nil {
		agent = conv.Agent
	}

	d.mu.Lock()

	prog := d.state.Agents[agent]
	if carried {
		prog = d.state.ResumeID[agent]
	} else if prog == nil {
		prog = info.Cmd // a command of its own runs the same there
	}

	own := d.ownCommand(info)
	d.mu.Unlock()

	switch {
	case isShellAgent(info.Agent):
		if !copied {
			warn("a shell starts afresh on %s: what runs in it now stops", there)
		}

	case len(prog) > 0 && !to.has(prog[0]):
		block("%s is not on the PATH of pando on %s", path.Base(prog[0]), there) // the PATH a login over ssh gives, not an interactive shell's

	case conv != nil && !carried:
		warn("%s starts afresh on %s: its conversation stays here", agent, there)
	case !carried:
		warn("%s starts afresh on %s", agent, there)
	}

	if own { // each argument quoted, so no control character in it hides a part, and cut to a few of the dialog's lines
		warn("its own command goes along to %s: %s", there, ansi.Truncate(strings.Trim(fmt.Sprintf("%q", info.Cmd), "[]"), 200, "…"))
	}

	if m, ok := configMarks[agent]; ok && !isShellAgent(info.Agent) && !to.signedIn(m) {
		warn("no %s sign-in found on %s: it may ask for one there", agent, there) // an API key in its environment is none pando sees
	}

	if carried && slices.ContainsFunc(conv.Env, func(kv string) bool { return strings.HasPrefix(kv, configMarks[agent].key+"=") }) {
		warn("on %s it runs in %s's default config, not in the profile it has here", there, agent)
	}

	if carried && !copied && info.Status == "running" {
		warn("%s is working: its current turn stops, and goes on from its last saved message", agent)
	}

	started, beside := from.others(info)

	switch {
	case copied || started == 0:
	case started == 1:
		warn("a session started from it stops with it")
	default:
		warn("%d sessions started from it stop with it", started)
	}

	switch {
	case copied || beside == 0:
	case beside == 1:
		warn("another session works in its worktree here: what it changes after this one leaves stays here")
	default:
		warn("%d other sessions work in its worktree here: what they change after this one leaves stays here", beside)
	}

	if left := ignored(from, dir); len(left) > 0 {
		warn("ignored files stay here: %s", firstOf(left, 3))
	}

	return c
}

// ownCommand says whether session info runs a command of its own, no agent or
// shell pando knows: a move takes the command along. d.mu is held.
func (d *Daemon) ownCommand(info proto.Session) bool {
	return d.state.Agents[info.Agent] == nil && !isShellAgent(info.Agent)
}

// checkWorktree blocks a move into worktree dir of the repository at root
// there, for a session on branch, that restore would refuse: one holding
// what the session did not leave, or a new one whose branch is out
// elsewhere. Commits there the session lacks are found only as it moves.
func (s side) checkWorktree(root, dir, branch string, block func(string, ...any)) {
	if s.exists(dir) {
		if _, _, _, err := s.untouched(dir, root, branch); err != nil {
			block("%s", err)
		}

		return
	}

	if wt := s.checkedOut(root, branch); branch != "" && wt != "" {
		block("branch %s is checked out in %s on %s", branch, wt, cmp.Or(s.host, "this machine"))
	}
}

// checkRepo blocks a worktree dir that snapshot would refuse: no git
// repository, a bare one, no commit yet, or a merge, rebase, cherry-pick or
// revert under way, whose state would not go along. It returns the
// repository's checkout, "" for none.
func (s side) checkRepo(dir string, block func(string, ...any)) string {
	common, err := s.git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")

	switch {
	case err != nil:
		block("%s is no git repository: only a git worktree moves", dir)

		return ""

	case path.Base(common) != ".git":
		block("%s: its repository is bare", dir)

		return ""
	}

	if head, _ := s.git(dir, "rev-parse", "-q", "--verify", "HEAD"); head == "" {
		block("%s has no commit yet: commit once first", dir)
	}

	if op, _ := s.run(underWay, dir); op != "" {
		block("%s is in the middle of a %s: finish or abort it first", dir, op)
	} else if _, err := s.git(dir, "write-tree"); err != nil {
		block("%s has unmerged files: resolve them first", dir)
	}

	return path.Dir(common)
}

// underWay names the operation git has under way in worktree $1, if any.
const underWay = `cd "$1" || exit
for op in MERGE_HEAD:merge rebase-merge:rebase rebase-apply:rebase CHERRY_PICK_HEAD:cherry-pick REVERT_HEAD:revert; do
	[ -e "$(git rev-parse --git-path "${op%%:*}")" ] && { echo "${op#*:}"; exit; }
done
exit 0`

// holdsFiles says whether directory p there has anything in it.
func (s side) holdsFiles(p string) bool {
	_, err := s.run(`[ -n "$(ls -A "$1" 2>/dev/null)" ]`, p)

	return err == nil
}

// others counts the sessions there started from session info, which a kill
// of it stops too, and the rest in its worktree, which go on there.
func (s side) others(info proto.Session) (started, beside int) {
	var ss []proto.Session

	_ = s.call("session.list", nil, &ss) // none listed: none to name

	for _, o := range ss {
		switch {
		case o.Parent == info.ID:
			started++
		case o.ID != info.ID && o.Workspace == info.Workspace:
			beside++
		}
	}

	return started, beside
}

// exists says whether path is there.
func (s side) exists(p string) bool {
	_, err := s.run(`[ -e "$1" ]`, p)

	return err == nil
}

// has says whether program prog runs there, by name on its PATH or by path.
func (s side) has(prog string) bool {
	_, err := s.run(`command -v "$1" >/dev/null`, prog)

	return err == nil
}

// configDir is the config directory there of the agent m marks, as the
// agents its daemon starts find it: its variable, else its default.
func (s side) configDir(m configMark) string {
	if v := s.env[m.key]; v != "" {
		return v
	}

	return strings.TrimSuffix(s.home+"/"+m.dir, "/")
}

// signedIn says whether the default config there of the agent m marks has
// a sign-in: its account file in the home directory or in the config's, in
// the one its variable names when its daemon has it set.
func (s side) signedIn(m configMark) bool {
	files := []string{s.home + "/" + m.file, s.home + "/" + m.dir + "/" + m.file}
	if s.env[m.key] != "" {
		files = []string{s.configDir(m) + "/" + m.file}
	}

	for _, p := range files {
		if b, err := s.run(`cat "$1" 2>/dev/null`, p); err == nil && accountIn([]byte(b), m) != "" {
			return true
		}
	}

	return false
}

// ignored are the top-level names of what worktree dir ignores, which a
// move leaves behind.
func ignored(s side, dir string) []string {
	out, _ := s.git(dir, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory")

	var names []string
	for l := range strings.Lines(out) {
		if name, _, _ := strings.Cut(strings.TrimSpace(l), "/"); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	return names
}

// firstOf is names joined, at most n and a count of the rest.
func firstOf(names []string, n int) string {
	if len(names) <= n {
		return strings.Join(names, ", ")
	}

	return fmt.Sprintf("%s and %d more", strings.Join(names[:n], ", "), len(names)-n)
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
		if made {
			to.unmake(toRoot)
		}

		return proto.Session{}, err
	}

	defer func() { _, _ = to.git(toRoot, "update-ref", "-d", ref) }()

	// A copy is named for its machine as its branch is: the session copied
	// keeps its name for its own way back.
	name := info.Name

	if copied {
		was := cmp.Or(sn.branch, "detached")
		if toDir, err = to.branchOff(toRoot, &sn); err != nil {
			return proto.Session{}, err
		}

		if name != "" {
			name += strings.TrimPrefix(sn.branch, was)
		}
	}

	_, err = to.run(`[ -e "$1" ]`, toDir)
	existed := err == nil

	if err := to.restore(toDir, toRoot, sn); err != nil {
		if made { // half laid, it would refuse the next try as changes of its own
			to.unmake(toRoot)

			if !existed && toDir != toRoot { // the worktree restore added
				to.unmake(toDir)
			}
		}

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
	if d.ownCommand(info) { // the same runs there
		params["cmd"] = info.Cmd
	}
	d.mu.Unlock()

	if c := info.Conversation; c != nil && conversations[c.Agent] != nil && (!copied || forkArgs[c.Agent] != nil) {
		id, err := copyConversation(from, to, *c, dir, toDir)
		if err != nil {
			unmark()
			return proto.Session{}, fmt.Errorf("its conversation: %w", err)
		}

		d.mu.Lock()

		resume := withID(d.state.ResumeID[c.Agent], id)
		if to.host == "" {
			resume = d.byID(c.Agent, id)
		}
		d.mu.Unlock()

		if copied && len(resume) > 0 {
			resume = append(resume, forkArgs[c.Agent]...)
		}

		if id != "" && len(resume) > 0 {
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

	if name != "" && to.call("session.rename", map[string]string{"id": s.ID, "name": name}, nil) == nil {
		s.Name = name // a session there has the name already: this one goes without
	}

	if info.Flagged && !copied && to.call("session.flag", map[string]any{"id": s.ID, "flagged": true}, nil) == nil {
		s.Flagged = true // a copy leaves the flag on the session it came from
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
// project's checkout too. A ref of "" brings only that checkout.
func (d *Daemon) bring(from, to side, sn snapshot, ref, dir, toRoot string, main bool) error {
	var args []string

	switch from.host {
	case "":
		args = []string{"push", "-q", "--no-verify", d.link.url(to.host, toRoot)}
		if ref != "" {
			args = append(args, sn.tree+":"+ref)
		}

		if main {
			args = append(args, sn.mainRev+":refs/pando/main")
		}

	default:
		args = []string{"fetch", "-q", "--no-tags", d.link.url(from.host, sn.root)}
		if ref != "" {
			args = append(args, ref+":"+ref)
		}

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
