// Package daemon owns pando's shared state: projects, worktrees, agent
// sessions. TUI and CLI clients talk to it over proto's unix socket.
package daemon

import (
	"bytes"
	"cmp"
	"compress/zlib"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
	"github.com/xseman/pando/internal/update"
)

// Daemon holds the shared state and serves it over the unix socket.
type Daemon struct {
	statePath string
	cfgPath   string
	dataDir   string

	mu       sync.Mutex
	state    proto.State
	cfgMod   time.Time // config.toml mtime last read or written
	cfgErr   error     // config.toml does not parse: keep it, refuse to overwrite it
	sessions map[string]*session
	order    []string
	subs     map[chan proto.Event][]string // the kinds each asked for, none for all
	pending  map[string]bool               // screen events debounced per session
	moving   map[string]bool               // sessions going to sleep or waking (sleepSession, wakeSession)
	ln       net.Listener
	closing  bool           // shutting down: exits are kills, keep the specs for respawn
	upd      proto.Update   // what the last update check found
	rel      update.Release // the release it would install

	usage   proto.Usage // the agents' limits as last asked (refreshUsage)
	usageAt time.Time   // when that was
	usageMu sync.Mutex  // one refreshUsage at a time, taken before mu
	finds   bool        // refreshUsage looks for config directories too (WatchUsage)
	foundAt time.Time   // when it last did

	// ctx ends when Close does: it stops the ticker and the update watcher and
	// cancels a download in flight.
	ctx     context.Context
	cancel  context.CancelFunc
	ticking sync.WaitGroup // Serve's ticker, which Close waits for

	hostsMu   sync.Mutex // never held while taking mu
	hosts     map[string]*remote
	hostOrder []string        // hosts as the setting lists them
	carrying  map[string]bool // sessions session.host moves now, host:id for a host's
	link      link

	draftMu sync.Mutex // one setDraft at a time
}

// StateDir is where state.json lives: the config directory, or for a named
// instance a directory of its own inside it.
func StateDir() string {
	if n := proto.Instance(); n != "" {
		return filepath.Join(proto.ConfigDir(), "instances", n)
	}

	return proto.ConfigDir()
}

// DataDir is where drafts and other per-workspace data live.
func DataDir() string {
	if d := os.Getenv("PANDO_DATA_DIR"); d != "" {
		return d
	}

	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "pando")
	}

	h, _ := os.UserHomeDir()

	return filepath.Join(h, ".local", "share", "pando")
}

// New loads config.toml from configDir and state.json from stateDir, and
// respawns persisted sessions.
func New(configDir, stateDir, dataDir string) (*Daemon, error) {
	proto.BuildID() // before a rebuild replaces the executable

	d := &Daemon{
		statePath: filepath.Join(stateDir, "state.json"), cfgPath: filepath.Join(configDir, "config.toml"),
		dataDir: dataDir, sessions: map[string]*session{}, state: proto.State{Instance: proto.Instance()},
		subs: map[chan proto.Event][]string{}, pending: map[string]bool{}, moving: map[string]bool{},
		upd: proto.Update{Current: update.Version}, hosts: map[string]*remote{}, carrying: map[string]bool{}, link: sshLink{},
	}

	// The user's alone, in an install from before they were written so too:
	// best effort, there may be no state.json yet.
	drafts := filepath.Join(dataDir, "drafts")
	_ = os.MkdirAll(drafts, 0o755) // the data directory, worktrees in it, is no secret
	_ = os.Chmod(drafts, 0o700)
	_ = os.Chmod(d.statePath, 0o600)

	if b, err := os.ReadFile(d.usagePath()); err == nil {
		_ = json.Unmarshal(b, &d.usage) // one that does not parse is asked for again
	}

	d.ctx, d.cancel = context.WithCancel(context.Background())
	if b, err := os.ReadFile(d.statePath); err == nil {
		if err := json.Unmarshal(b, &d.state); err != nil {
			return nil, fmt.Errorf("%s: %w", d.statePath, err)
		}
	}

	if d.state.Drafts == nil {
		d.state.Drafts = map[string]string{}
	}

	if d.state.Editors == nil {
		d.state.Editors = map[string]proto.Editors{}
	}

	if d.state.Terminals == nil {
		d.state.Terminals = map[string]proto.Terminal{}
	}

	// What a removed workspace had open goes with it: nothing else drops it.
	maps.DeleteFunc(d.state.Editors, func(ws string, _ proto.Editors) bool { return gone(ws) })
	maps.DeleteFunc(d.state.Terminals, func(ws string, _ proto.Terminal) bool { return gone(ws) })

	c, err := loadConfig(d.cfgPath)

	d.state.Settings, d.state.Commands = c.Settings, c.Commands

	if d.state.Width == 0 && d.state.TermH == 0 {
		d.state.Width, d.state.TermH = oldLayout(d.cfgPath)
	}

	if errors.Is(err, os.ErrNotExist) {
		d.state.Settings.Icons = firstIcons()
		if err := d.saveConfig(); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	} else {
		if err != nil {
			fmt.Fprintf(os.Stderr, "%v; using defaults until it is fixed\n", err)
			d.cfgErr = err
		}

		d.cfgMod = modTime(d.cfgPath)
	}

	resumed := map[string]string{}

	for _, spec := range d.state.Sessions {
		if st, err := os.Stat(spec.Workspace); err != nil || !st.IsDir() || len(spec.Cmd) == 0 {
			continue
		}

		spec.Name = snakeName(spec.Name) // named before names were snake_case

		if spec.Asleep { // it stays so until session.wake
			d.add(dormant(spec, 0, 0))

			continue
		}

		_, _, err := d.respawn(spec, resumed, 0, 0)
		if errors.Is(err, errNotInstalled) { // asleep until it is, its conversation kept
			spec.Asleep, spec.Interrupted = true, cmp.Or(d.state.Busy[spec.ID], spec.Interrupted)
			s := dormant(spec, 0, 0)
			s.notice(err.Error())
			d.add(s)

			continue
		}

		if err != nil {
			fmt.Fprintln(os.Stderr, "respawn", spec.ID, err)
		}
	}

	return d, nil
}

// errNotInstalled is respawn's error for an agent not on the daemon's PATH.
var errNotInstalled = errors.New("is not installed")

// missing is the program resume argv runs when it is not installed, else "":
// past the KEY=VALUE before it and pando itself, which runs claude as a
// background session (byID). A quoted word is taken as there.
func missing(argv []string) string {
	exe, _ := os.Executable()

	for _, a := range argv {
		if strings.Contains(a, "=") || exe != "" && a == shellWord(exe) {
			continue
		}

		if _, err := exec.LookPath(a); err != nil && !strings.HasPrefix(a, "'") {
			return a
		}

		return ""
	}

	return ""
}

// respawn starts saved session spec again, as a restart does for each and
// session.wake for one asleep: its shell, or its agent's process, and the
// command that brings the agent back (resume), typed into the shell or run
// in place of the agent. by is the conversations sessions started before it
// continue (resume).
func (d *Daemon) respawn(spec proto.SessionSpec, by map[string]string, cols, rows int) (s *session, resumed []string, err error) {
	d.mu.Lock() // what resume and shellCandidates read of d.state
	argv, leftover, notice, cut := d.resume(spec, by)
	shells := append([][]string{spec.Cmd}, d.shellCandidates(spec.Agent)...)
	busy := d.state.Busy[spec.ID]
	d.mu.Unlock()

	spec.Interrupted, resumed = cut, argv
	start := d.start

	switch {
	case isShellAgent(spec.Agent): // the shell it ran first, then what a new one would open
		start = func(spec proto.SessionSpec, cols, rows int) (*session, error) {
			return d.startShell(spec, cols, rows, shells)
		}

	case spec.ResumeExec && len(argv) > 0: // no shell to type it into: it runs in place of the agent
		if prog := missing(argv); prog != "" { // it would exit at once, and its conversation with it
			return nil, nil, fmt.Errorf("%s %w: install it, then wake the session", prog, errNotInstalled)
		}
		// ponytail: a resume typed into a shell is not checked, the shell's
		// PATH finds it; one not installed leaves the shell, which forgets it.

		hangUp(leftover)

		cmd, line := spec.Cmd, execLine(argv)
		start = func(spec proto.SessionSpec, cols, rows int) (*session, error) {
			spec.Cmd = line

			s, err := d.start(spec, cols, rows)
			if err == nil {
				s.mu.Lock()
				s.spec.Cmd = cmd // what a restart without a resume starts again
				s.mu.Unlock()
			}

			return s, err
		}
		argv, leftover = nil, 0
	}

	if s, err = start(spec, cols, rows); err != nil {
		return nil, nil, err
	}

	if len(notice) > 0 {
		s.notice(notice...)
	}

	s.mu.Lock()
	s.touched = spec.Active // the use it had, which sleep_after goes on counting from
	s.active = spec.Active  // and Updated: a restart is no change of its own
	s.cut[0] = busy         // a job is still at it, and the next restart may be a reboot
	s.mu.Unlock()

	s.resumeWith(argv, leftover)

	return s, resumed, nil
}

// remember records what would bring session s's agent back after a restart:
// the conversation process pid of program prog has open, when the agent says
// which, else its latest. A process that only attaches to a background job
// records the job, to attach to again. It reports a change worth saving, and
// a config the program runs in that d.state.Seen did not have; d.mu is held.
// ponytail: the title of a job without a name is read under d.mu, the first
// time its whole transcript: 0.2 s for 500 MB. Claude names nearly every job.
func (d *Daemon) remember(s *session, pid int, prog string) (dirty, saw bool) {
	s.mu.Lock()
	exited, title := s.exited, s.title
	s.mu.Unlock()

	if exited { // it failed rather than left: the next start brings it back
		return false, false
	}

	if pid == 0 { // the terminal cannot tell what runs (no /proc): an agent's session runs the agent
		pid, prog = s.ownAgent()
	}

	env := s.ownEnv(pid, agentEnv(pid, d.state.ResumeEnv[prog])) // the config it runs in, which the shell does not set
	own := pid == s.cmd.Process.Pid                              // no shell under it: a restart runs its resume instead
	saw = d.see(prog, env)
	named := false

	if src, t := conversations[prog], d.state.ResumeID[prog]; src != nil && len(t) > 0 && pid > 0 {
		id, job, name, byUser, worker := src.open(pid, title)
		if job != "" && (name == "" || name == job || strings.HasPrefix(id, name)) { // a job without a name goes by its id
			name, byUser = src.title(proto.Conversation{Agent: prog, ID: id, Env: env}), false // may be one the agent made up
		}

		s.setJob(job != "", name, worker) // an attach sets no title: the job's name stands in
		named = d.adoptName(s, name, byUser)

		if id != "" {
			c := &proto.Conversation{Agent: prog, ID: id, Job: job, Env: env}

			argv := d.byID(prog, id)
			if jt := d.state.ResumeJob[prog]; job != "" && len(jt) > 0 {
				argv = withID(jt, job)
			}

			return s.setResume(withEnv(c.Env, argv), c, own) || saw || named, saw
		}
	}

	s.setJob(false, "", 0)

	return s.setResume(withEnv(env, d.state.Resume[prog]), nil, own) || saw || named, saw
}

// see records env, the [resume_env] variables program prog runs with, in
// d.state.Seen; it reports one it had not seen. d.mu is held.
func (d *Daemon) see(prog string, env []string) bool {
	if len(env) == 0 || slices.ContainsFunc(d.state.Seen[prog], func(e []string) bool { return slices.Equal(e, env) }) {
		return false
	}

	if d.state.Seen == nil {
		d.state.Seen = map[string][][]string{}
	}

	d.state.Seen[prog] = append(d.state.Seen[prog], env)

	return true
}

// byID is the command that continues conversation id of prog, [resume_id].
// With claude_background on, claude continues it as a background session
// (`pando claude`), which the next restart leaves running.
func (d *Daemon) byID(prog, id string) []string {
	argv := withID(d.state.ResumeID[prog], id)
	if prog != "claude" || !d.state.Settings.ClaudeBg || len(argv) == 0 || argv[0] != "claude" {
		return argv
	}

	exe, err := os.Executable()
	if err != nil {
		return argv
	}

	return append([]string{shellWord(exe)}, argv...)
}

// resume is what brings respawned session spec's agent back, each
// conversation once: the command, and the leftover of the session before the
// restart to stop first. A conversation that an earlier session in by
// already continues, or that a process outside pando has open, stays where
// it is: no command, and the lines that say so instead. A background job
// still running is attached to again; a copy with nothing said in it yet
// gives way to the conversation it was made of, and any other empty one
// starts the agent afresh, as its [agents] preset. cut is what Interrupted is
// from now on: what the agent was at, unless its job is still at it, and
// nothing where the conversation does not come back.
func (d *Daemon) resume(spec proto.SessionSpec, by map[string]string) (argv []string, leftover int, notice []string, cut string) {
	c := spec.Conversation
	cut = cmp.Or(d.state.Busy[spec.ID], spec.Interrupted)

	if c == nil { // the latest one there, which two sessions can share: only one goes on with its turn
		key := "latest " + spec.Workspace + " " + strings.Join(spec.Resume, " ")
		if _, twin := by[key]; twin {
			cut = ""
		} else if cut != "" {
			by[key] = spec.ID
		}

		return spec.Resume, 0, nil, cut
	}

	key := c.Agent + "/" + c.ID
	if other, ok := by[key]; ok {
		return nil, 0, []string{fmt.Sprintf("not resumed, session %s continues this conversation", other)}, ""
	}

	src := conversations[c.Agent]
	if src == nil {
		return spec.Resume, 0, nil, cut
	}

	argv = spec.Resume

	switch pid, job := src.holder(*c); {
	case job != "": // a background job: its daemon kept it through the restart
		if jt := d.state.ResumeJob[c.Agent]; len(jt) > 0 {
			argv = withEnv(c.Env, withID(jt, job))
		}

		by[key] = cmp.Or(spec.Name, spec.ID)

		return argv, 0, nil, spec.Interrupted

	case pid > 0 && !d.ours(pid):
		return nil, 0, []string{
			fmt.Sprintf("not resumed, process %d has this conversation open", pid),
			"once it is closed: " + strings.Join(spec.Resume, " "),
		}, ""

	case pid > 0:
		leftover = pid
	}

	if from := src.origin(*c); from != "" {
		spec.Conversation = &proto.Conversation{Agent: c.Agent, ID: from, Env: c.Env}
		spec.Resume = withEnv(c.Env, d.byID(c.Agent, from))

		return d.resume(spec, by)
	}

	if t := d.state.ResumeID[c.Agent]; c.Job != "" && len(t) > 0 { // the job it was attached to ended
		argv = withEnv(c.Env, d.byID(c.Agent, c.ID))
	}

	if !src.saved(*c) { // nothing said yet: start it afresh, in its config
		var preset []string // its arguments as words of a shell line, as [resume] is written
		for _, arg := range d.state.Agents[c.Agent] {
			preset = append(preset, shellWord(arg))
		}

		argv, cut = withEnv(c.Env, preset), ""
	} else {
		by[key] = cmp.Or(spec.Name, spec.ID)
	}

	return withName(argv, c.Agent, spec), leftover, nil, cut
}

// ours reports whether process pid is a leftover of this daemon's sessions:
// it ran in one under this runtime directory, and either that session is one
// the daemon respawns, or the process lost its terminal - a pty only a daemon
// that died held, whatever became of the session since.
func (d *Daemon) ours(pid int) bool {
	id := envOf(pid, "PANDO_SESSION")
	if envOf(pid, "PANDO_RUNTIME_DIR") != proto.Dir() || id == "" {
		return false
	}

	return !hasTerminal(pid) || slices.ContainsFunc(d.state.Sessions, func(s proto.SessionSpec) bool { return s.ID == id })
}

// Serve accepts clients until Close; it also drives the status ticker.
func (d *Daemon) Serve(ln net.Listener) error {
	d.ln = ln

	t := time.NewTicker(500 * time.Millisecond)

	defer t.Stop()

	d.ticking.Go(func() {
		for {
			select {
			case now := <-t.C:
				d.tick(now)
			case <-d.ctx.Done():
				return
			}
		}
	})

	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}

			return err
		}

		go d.handle(conn)
	}
}

// tick looks at what every session runs, and tells the clients what changed.
func (d *Daemon) tick(now time.Time) {
	d.mu.Lock()
	changed, dirty, saw := false, false, false

	var (
		sleepy []string
		reads  []func() bool
	)

	for id, s := range d.sessions {
		if d.closing { // a killed agent is not a left one: keep its resume
			break
		}

		if s.isAsleep() { // nothing runs to look at; what brings it back stays as it was
			changed = s.tick(now) || changed
			continue
		}

		if d.sleepy(s, now) {
			sleepy = append(sleepy, id)
		}

		pid, prog := s.foreground()
		cmds := commandsUnder(s.worker(pid))
		changed = s.setCommands(cmds) || changed
		changed = s.tick(now) || changed
		changed = s.setProgram(prog) || changed
		r, seen := d.remember(s, pid, prog)
		dirty, saw = r || dirty, seen || saw
		changed = r || changed // a name taken from its conversation, clients show

		reads = append(reads, func() bool { return s.setSubagents(pid, prog, cmds, now) })

		if s.setCut(now) { // saved as it happens: a crash saves nothing
			dirty, changed = true, true
		}
	}

	if dirty {
		_ = d.save() // best effort, it is written again next tick
	}
	d.mu.Unlock()

	for _, read := range reads { // without d.mu: the first of a long conversation takes a second, and every client waits for the lock
		changed = read() || changed
	}

	for _, id := range sleepy { // after the reads: a recurring job in them keeps it awake
		go func() { _ = d.sleepSession(id, true) }() // fails only if it went meanwhile
	}

	if changed {
		d.broadcast(proto.Event{Kind: "sessions"})
	}

	if saw { // a new session offers it
		d.broadcast(proto.Event{Kind: "state"})
	}

	d.reloadConfig()
}

// Close stops accepting and kills all session processes (specs stay saved).
func (d *Daemon) Close() {
	if d.ln != nil {
		_ = d.ln.Close() // unblocks Accept; a second Close is harmless
	}

	d.cancel()
	d.mu.Lock()
	_ = d.save() // the use since the last save (Active): best effort, as the tick's
	d.closing = true

	ss := make([]*session, 0, len(d.sessions))
	for _, s := range d.sessions {
		ss = append(ss, s)
	}
	d.mu.Unlock()

	var wg sync.WaitGroup
	for _, s := range ss {
		wg.Go(s.kill)
	}

	wg.Wait()
	d.ticking.Wait() // without d.mu, which the last tick may be about to take
}

// asked is a request and what ends a wait for its answer.
type asked struct {
	proto.Request

	next <-chan struct{} // closed once another request came behind it, or the caller hung up
}

// readRequests reads what conn asks, ahead of the answers, until the caller
// hangs up or ctx ends.
func readRequests(ctx context.Context, conn net.Conn, hungUp func()) <-chan asked {
	reqs := make(chan asked)

	go func() {
		defer close(reqs)
		defer hungUp()

		dec, next := json.NewDecoder(conn), make(chan struct{})

		for {
			var req proto.Request

			err := dec.Decode(&req)

			close(next)

			if err != nil {
				return
			}

			next = make(chan struct{})

			select {
			case reqs <- asked{req, next}:
			case <-ctx.Done():
				return
			}
		}
	}()

	return reqs
}

// handle answers the request on conn or, when that asks to keep it, one after
// another until the caller hangs up: in their order, though a host's go on to
// its daemon without waiting for the answers before them.
func (d *Daemon) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	ctx, hungUp := context.WithCancel(context.Background())
	defer hungUp()

	answers, written := make(chan func() []byte, 64), make(chan struct{})

	var out io.Writer = conn // set for good before the first answer

	go func() {
		defer close(written)

		for answer := range answers {
			_, _ = out.Write(answer()) // the client may already have hung up
		}
	}()

	hosts := map[string]*proto.Conn{}
	host := func(sock string) *proto.Conn {
		if hosts[sock] == nil {
			hosts[sock] = proto.NewConn(sock)
			context.AfterFunc(ctx, hosts[sock].Close) // the caller hanging up hangs up there too
		}

		return hosts[sock]
	}

	kept, last := false, ""

	for req := range readRequests(ctx, conn, hungUp) {
		if !kept && req.Zlib { // the first one: another comes only once it is kept
			out = packed{zlib.NewWriter(conn)}
		}

		kept, last = kept || req.Keep, req.Method

		if last == "subscribe" {
			answers <- func() []byte { return d.stream(ctx, out, req.Params) }
		} else {
			answers <- d.answer(req, host)
		}

		if !kept || last == "subscribe" || last == "shutdown" {
			break
		}
	}

	close(answers)
	<-written

	if last == "shutdown" {
		go d.Close()
	}
}

// packed is a zlib stream whose reader gets each write as it comes. One much
// like a write before it, as most screens are, takes a few bytes.
type packed struct{ *zlib.Writer }

func (p packed) Write(b []byte) (int, error) {
	n, err := p.Writer.Write(b)
	if err != nil {
		return n, err
	}

	return n, p.Flush()
}

// stream sends out the events its params ask for until the caller, whom ctx is
// about, hangs up or falls behind (broadcast). What it returns is the answer to
// params it cannot read.
func (d *Daemon) stream(ctx context.Context, out io.Writer, params json.RawMessage) []byte {
	p, err := parse[proto.SubscribeParams](params)
	if err != nil {
		return encode(nil, err, false)
	}

	ch := make(chan proto.Event, 256)

	d.mu.Lock()
	d.subs[ch] = p.Kinds

	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		if _, ok := d.subs[ch]; ok {
			delete(d.subs, ch)
			close(ch)
		}
		d.mu.Unlock()
	}()

	enc := json.NewEncoder(out)

	for {
		select {
		case ev, ok := <-ch:
			if !ok || enc.Encode(ev) != nil {
				return nil
			}

		case <-ctx.Done():
			return nil
		}
	}
}

// answer starts on req and returns what gives the line that answers it: a
// host's daemon, which host connects to by its socket, may still be at it.
func (d *Daemon) answer(req asked, host func(sock string) *proto.Conn) func() []byte {
	err := d.notCarried(req.Request)
	if err != nil {
		return func() []byte { return encode(nil, err, req.Keep) }
	}

	r, params, err := d.route(req.Request)
	if err == nil && r != nil {
		return d.forward(host(r.sock), r, proto.Request{Method: req.Method, Params: params, Keep: req.Keep})
	}

	var result any
	if err == nil {
		result, err = d.dispatch(req.Method, req.Params, req.next)
	}

	return func() []byte { return encode(result, err, req.Keep) }
}

// encode is the line that answers a request with result or err.
func encode(result any, err error, kept bool) []byte {
	if scr, ok := result.(proto.Screen); ok && err == nil && !kept {
		if b, err := proto.AppendScreen(nil, scr); err == nil {
			return b
		}
	}

	resp := proto.Response{Kept: kept}
	if err == nil {
		resp.Result, err = json.Marshal(result)
	}

	if err != nil {
		resp.Error = err.Error()
	}

	b, _ := json.Marshal(resp) // its Result is JSON already

	return append(b, '\n')
}

func (d *Daemon) broadcast(ev proto.Event) {
	d.mu.Lock()
	defer d.mu.Unlock()

	for ch, kinds := range d.subs {
		if len(kinds) > 0 && !slices.Contains(kinds, ev.Kind) {
			continue
		}

		select {
		case ch <- ev:
		default: // slow client: drop it, it resyncs on reconnect
			delete(d.subs, ch)
			close(ch)
		}
	}
}

func parse[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 {
		return v, nil
	}

	return v, json.Unmarshal(raw, &v)
}

// with answers a request with f, given its parameters.
func with[P any](raw json.RawMessage, f func(P) (any, error)) (any, error) {
	p, err := parse[P](raw)
	if err != nil {
		return nil, err
	}

	return f(p)
}

// checkEnv refuses variables a session could not be started with.
func checkEnv(env []string) error {
	for _, kv := range env {
		if k, _, ok := strings.Cut(kv, "="); !ok || k == "" {
			return fmt.Errorf("env %q is not KEY=VALUE", kv)
		}
	}

	return nil
}

type pathParams struct {
	Path string `json:"path"`
}

type flagParams struct {
	ID      string
	Flagged bool
}

// dispatch answers one request. A nil result is not "nothing found": it is a
// method that has nothing to say, and encode marshals it to the JSON null the
// notification-style methods all reply with. Failure is the error alone. A
// method that waits gives up once next closes, nil for never.
func (d *Daemon) dispatch(method string, raw json.RawMessage, next <-chan struct{}) (any, error) {
	switch method {
	case "ping":
		home, _ := os.UserHomeDir() // none known: another machine maps none of its paths

		p := proto.Ping{Build: proto.BuildID(), Home: home, Env: configEnv(), System: runtime.GOOS + "/" + runtime.GOARCH, Version: update.Version}
		if d.ln != nil {
			p.Socket = d.ln.Addr().String()
		}

		return p, nil

	case "host.list":
		return d.hostList(), nil
	case "host.find":
		return with(raw, func(p proto.HostFindParams) (any, error) { return d.hostFind(p), nil })
	case "host.add":
		return with(raw, func(p proto.HostAddParams) (any, error) { return nil, d.hostAdd(p) })
	case "host.load":
		return with(raw, func(p struct{ Name string }) (any, error) { return d.hostLoad(p.Name) })
	case "host.remove":
		return with(raw, func(p struct{ Name string }) (any, error) { return nil, d.hostRemove(p.Name) })
	case "host.reconnect":
		return with(raw, func(p struct{ Name string }) (any, error) { return nil, d.hostReconnect(p.Name) })
	case "host.update":
		return with(raw, func(p struct{ Name string }) (any, error) { return nil, d.hostUpdate(p.Name) })
	case "project.host":
		return with(raw, func(p proto.ProjectHostParams) (any, error) { return d.projectHost(p) })
	case "session.host":
		p, err := parse[proto.SessionHostParams](raw)
		if err != nil {
			return nil, err
		}

		if p.Check {
			return d.checkHost(p)
		}

		return d.moveHost(p)

	case "shutdown":
		return "bye", nil
	case "update.status":
		return d.updateStatus(), nil
	case "update.check":
		if err := d.checkUpdate(); err != nil {
			return nil, err
		}

		return d.updateStatus(), nil

	case "update.install":
		if err := d.installUpdate(); err != nil {
			return nil, err
		}

		return d.updateStatus(), nil

	case "usage.get":
		return d.usageNow(), nil
	case "usage.refresh":
		return d.refreshUsage(), nil
	case "state.get":
		// Encoded here, under the lock: State carries live maps another
		// connection writes, and handle marshals after dispatch has returned.
		d.mu.Lock()
		defer d.mu.Unlock()

		d.state.Sessions = d.specs()
		b, err := json.Marshal(d.state)

		return json.RawMessage(b), err

	case "state.set":
		return d.setState(raw)
	case "draft.list":
		return with(raw, func(p struct{ WS string }) (any, error) { return d.listDrafts(p.WS) })
	case "draft.set":
		// No broadcast: drafts are not part of State, and a state event per
		// keystroke would have every attached TUI re-read it.
		return with(raw, func(p proto.Draft) (any, error) { return nil, d.setDraft(p) })
	case "fs.list":
		return with(raw, func(p pathParams) (any, error) { return listDir(p.Path) })
	case "fs.read":
		return with(raw, func(p pathParams) (any, error) { return readHead(p.Path) })
	case "fs.write":
		return with(raw, func(p proto.File) (any, error) { return writeOver(p) })
	case "fs.change":
		return with(raw, func(p proto.FileChange) (any, error) { return changeFile(p) })
	case "project.add":
		return with(raw, func(p pathParams) (any, error) { return d.addProject(p.Path) })
	case "project.remove":
		return with(raw, func(p pathParams) (any, error) { return nil, d.removeProject(p.Path) })
	case "project.move":
		return with(raw, func(p proto.MoveParams) (any, error) { return nil, d.moveProject(p.Path, p.To) })
	case "workspace.list":
		return append(d.workspaces(), d.remoteWorkspaces()...), nil
	case "workspace.move":
		return with(raw, func(p proto.MoveParams) (any, error) { return nil, d.moveWorkspace(p.Path, p.To) })
	case "workspace.new":
		return with(raw, func(p struct{ Project, Branch string }) (any, error) { return d.newWorkspace(p.Project, p.Branch) })
	case "workspace.remove":
		return with(raw, func(p pathParams) (any, error) { return nil, d.removeWorkspace(p.Path) })
	case "focus":
		p, err := parse[proto.FocusParams](raw)
		if err != nil {
			return nil, err
		}

		if p.Session != "" { // a name or a prefix: the TUIs match on the id
			if p.Session, err = d.sessionID(p.Session); err != nil {
				return nil, err
			}
		}

		data, _ := json.Marshal(p) // FocusParams is plain strings and ints
		d.broadcast(proto.Event{Kind: "focus", Data: data})

		return nil, nil //nolint:nilnil // focus only broadcasts: no result, and nothing that can fail.

	case "session.new":
		p, err := parse[struct {
			Workspace, Agent, Name, Parent, FG, BG string
			Cmd, Env                               []string
			Cols, Rows                             int
		}](raw)
		if err != nil {
			return nil, err
		}

		if err := checkEnv(p.Env); err != nil {
			return nil, err
		}

		if p.Env == nil { // none named, not even the default's empty one
			p.Env = d.activeEnv(p.Agent)
		}

		spec := proto.SessionSpec{Workspace: realPath(p.Workspace), Agent: p.Agent, Name: snakeName(p.Name), Parent: p.Parent, Cmd: p.Cmd, Env: p.Env, FG: p.FG, BG: p.BG}

		return d.newSession(spec, p.Cols, p.Rows)

	case "session.list":
		d.mu.Lock()

		out := make([]proto.Session, 0, len(d.order))
		for _, id := range d.order {
			out = append(out, d.sessions[id].info())
		}
		d.mu.Unlock()

		return append(out, d.remoteSessions()...), nil

	case "session.get":
		p, err := parse[struct{ ID string }](raw)
		if err != nil {
			return nil, err
		}

		s, err := d.session(p.ID)
		if err != nil {
			return nil, err
		}

		return s.info(), nil

	case "session.kill":
		p, err := parse[struct {
			ID    string
			Exact bool // ID is an id, never another session's name or its start
		}](raw)
		if err != nil {
			return nil, err
		}

		s, err := d.session(p.ID)
		if err != nil {
			return nil, err
		}

		if p.Exact && s.spec.ID != p.ID {
			return nil, fmt.Errorf(proto.ErrUnknownSession+" %q", p.ID)
		}

		// The shells it is the parent of go with it, and so do the jobs they
		// attached to, such as a `pando claude` typed in one.
		specs := []proto.SessionSpec{s.info().SessionSpec}

		d.mu.Lock()
		for _, id := range d.order {
			if c := d.sessions[id].info(); c.Parent == specs[0].ID {
				specs = append(specs, c.SessionSpec)
			}
		}
		d.mu.Unlock()

		err = d.killSession(specs[0].ID)
		for _, spec := range specs {
			if !spec.Asleep { // asleep, its job was stopped already
				d.stopJob(spec.Conversation, spec.Workspace)
			}
		}

		return nil, err

	case "session.sleep":
		return with(raw, func(p struct{ ID string }) (any, error) { return nil, d.sleepSession(p.ID, false) })
	case "session.wake":
		return with(raw, func(p struct{ ID string }) (any, error) { return d.wakeSession(p.ID) })
	case "session.continue":
		return with(raw, func(p struct{ ID string }) (any, error) { return d.continueSession(p.ID) })
	case "session.rename":
		return with(raw, func(p struct{ ID, Name string }) (any, error) { return nil, d.renameSession(p.ID, snakeName(p.Name)) })
	case "session.flag":
		return with(raw, func(p flagParams) (any, error) { return nil, d.flagSession(p.ID, p.Flagged) })
	case "session.move":
		return with(raw, func(p proto.SessionMoveParams) (any, error) { return nil, d.moveSession(p.ID, p.To) })
	case "session.profile":
		p, err := parse[proto.SessionProfileParams](raw)
		if err != nil {
			return nil, err
		}

		if err := checkEnv(p.Env); err != nil {
			return nil, err
		}

		return d.profileSession(p)

	case "session.input":
		p, err := parse[proto.InputParams](raw)
		if err != nil {
			return nil, err
		}

		if p.Wake {
			if _, err := d.wakeSession(p.ID); err != nil {
				return nil, err
			}
		}

		s, err := d.session(p.ID)
		if err != nil {
			return nil, err
		}

		return nil, s.input(p)

	case "session.screen":
		p, err := parse[proto.ScreenParams](raw)
		if err != nil {
			return nil, err
		}

		s, err := d.session(p.ID)
		if err != nil {
			return nil, err
		}

		if p.After != 0 {
			s.resize(p.Cols, p.Rows) // now, as what it draws for that ends the wait

			if !s.drawnPast(p.After, next) {
				return nil, errors.New("another request came, or the caller hung up")
			}
		}

		return s.screen(p), nil

	case "session.read":
		p, err := parse[proto.ReadParams](raw)
		if err != nil {
			return nil, err
		}

		s, err := d.session(p.ID)
		if err != nil {
			return nil, err
		}

		return s.text(p.Scrollback, p.Lines), nil

	case "session.wait":
		return with(raw, func(p proto.WaitParams) (any, error) { return d.waitSession(p, next) })
	}

	return nil, fmt.Errorf("unknown method %q", method)
}

// specs must be called with d.mu held.
func (d *Daemon) specs() []proto.SessionSpec {
	out := make([]proto.SessionSpec, 0, len(d.order))
	for _, id := range d.order {
		s := d.sessions[id]
		spec := s.info().SessionSpec
		spec.Active = s.used()
		out = append(out, spec)
	}

	return out
}

// save writes state.json; it must be called with d.mu held.
func (d *Daemon) save() error {
	d.state.Sessions = d.specs()

	if !d.closing { // from then on it stays: an agent Close killed is at nothing
		d.state.Busy = map[string]string{}
		for id, s := range d.sessions {
			if at := s.busy(time.Now()); at != "" {
				d.state.Busy[id] = at
			}
		}
	}

	b, err := json.MarshalIndent(d.state.Saved, "", "  ")
	if err != nil {
		return err
	}

	return writeFile(d.statePath, b)
}

// saveConfig writes config.toml; it must be called with d.mu held.
func (d *Daemon) saveConfig() error {
	if d.cfgErr != nil {
		return fmt.Errorf("not saved, fix it first: %w", d.cfgErr)
	}

	if err := keepOld(d.cfgPath); err != nil {
		return fmt.Errorf("not saved: %w", err)
	}

	c := config{d.state.Settings, d.state.Commands}
	if err := writeFile(d.cfgPath, c.encode()); err != nil {
		return err
	}

	d.cfgMod = modTime(d.cfgPath)

	return nil
}

// reloadConfig picks up edits to config.toml made outside pando.
func (d *Daemon) reloadConfig() {
	mod := modTime(d.cfgPath)
	d.mu.Lock()
	if mod.IsZero() || mod.Equal(d.cfgMod) {
		d.mu.Unlock()
		return
	}

	d.cfgMod = mod

	c, err := loadConfig(d.cfgPath)
	if d.cfgErr = err; err != nil {
		d.mu.Unlock()
		fmt.Fprintln(os.Stderr, err)

		return
	}

	d.state.Settings, d.state.Commands = c.Settings, c.Commands
	d.mu.Unlock()
	d.broadcast(proto.Event{Kind: "state"})
}

// gone reports whether path does not exist; one that cannot be checked
// counts as there.
func gone(path string) bool {
	_, err := os.Stat(path)

	return errors.Is(err, os.ErrNotExist)
}

func modTime(path string) time.Time {
	if st, err := os.Stat(path); err == nil {
		return st.ModTime()
	}

	return time.Time{}
}

func writeFile(path string, b []byte) error {
	// The rename would put a file in place of a link, a config.toml's into
	// dotfiles, whose file may not be there yet.
	if to, err := os.Readlink(path); err == nil {
		if !filepath.IsAbs(to) {
			to = filepath.Join(realPath(filepath.Dir(path)), to)
		}

		path = realPath(to)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	// Drafts, a session's env and a profile's may hold secrets; a config.toml
	// that others may read keeps its mode.
	perm := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		perm = st.Mode().Perm()
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, perm); err != nil {
		return err
	}

	if err := os.Chmod(tmp, perm); err != nil { // a .tmp left behind keeps its old mode, and the umask trims a new one
		return err
	}

	return os.Rename(tmp, path)
}

// put sets *dst to *v, where a request names it.
func put[T any](dst, v *T) {
	if v != nil {
		*dst = *v
	}
}

// patch puts vals into m, taking out the ones that are gone.
func patch[V any](m, vals map[string]V, gone func(V) bool) {
	for k, v := range vals {
		if gone(v) {
			delete(m, k)
		} else {
			m[k] = v
		}
	}
}

func (d *Daemon) setState(raw json.RawMessage) (any, error) {
	var p struct {
		Settings   json.RawMessage            `json:"settings"`
		Agents     map[string][]string        `json:"agents"`
		Drafts     map[string]string          `json:"drafts"`
		Editors    map[string]proto.Editors   `json:"editors"`   // null or no tabs forgets the workspace
		Terminals  map[string]*proto.Terminal `json:"terminals"` // null forgets the workspace
		Width      *int                       `json:"panel_width"`
		WidthR     *int                       `json:"panel_width_right"`
		Left       *[]string                  `json:"panel_left"`  // the whole list, replacing the last
		Right      *[]string                  `json:"panel_right"` // the whole list, replacing the last
		Hidden     *bool                      `json:"panel_hidden"`
		HiddenR    *bool                      `json:"panel_hidden_right"`
		TermH      *int                       `json:"terminal_height"`
		Last       *string                    `json:"last_workspace"`
		Folded     *[]string                  `json:"spaces_folded"`  // the whole list, replacing the last
		Pinned     *[]string                  `json:"spaces_pinned"`  // the whole list, replacing the last
		Active     map[string][]string        `json:"active_profile"` // per agent, none for its default
		Order      map[string][][]string      `json:"profile_order"`  // per agent its whole order, an empty one forgetting it
		AgentOrder *[]string                  `json:"agent_order"`    // the whole list, replacing the last
		Offered    *[]string                  `json:"offered"`        // the whole list, replacing the last
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}

	d.mu.Lock()

	var err error

	was := d.state.Settings

	if p.Settings != nil {
		// Onto the current values, so maps like keys keep the keys the
		// patch omits. Every map and list is cloned first: the decoder writes
		// into the one it is handed, which a reader may still hold and a
		// refused patch must not change.
		dec := json.NewDecoder(bytes.NewReader(p.Settings))
		dec.DisallowUnknownFields()

		next := d.state.Settings
		next.LSP = maps.Clone(next.LSP)
		next.Format = maps.Clone(next.Format)
		next.Keys = maps.Clone(next.Keys)
		next.Profiles = maps.Clone(next.Profiles)
		next.Hosts = slices.Clone(next.Hosts)
		next.Mic = slices.Clone(next.Mic)
		next.HostCard = slices.Clone(next.HostCard)

		next.Colors = maps.Clone(next.Colors)
		if err = dec.Decode(&next); err != nil {
			d.mu.Unlock()
			return nil, fmt.Errorf("settings: %w", err)
		}

		d.state.Settings = next
	}

	if d.state.Agents == nil {
		d.state.Agents = map[string][]string{}
	}

	patch(d.state.Agents, p.Agents, func(argv []string) bool { return len(argv) == 0 })
	patch(d.state.Drafts, p.Drafts, func(text string) bool { return text == "" })
	patch(d.state.Editors, p.Editors, proto.Editors.Empty)

	for k, v := range p.Terminals {
		if v == nil {
			delete(d.state.Terminals, k)
		} else {
			d.state.Terminals[k] = *v
		}
	}

	if p.Settings != nil || p.Agents != nil {
		err = d.saveConfig()
	}

	put(&d.state.Width, p.Width)
	put(&d.state.WidthR, p.WidthR)
	put(&d.state.Hidden, p.Hidden)
	put(&d.state.HiddenR, p.HiddenR)
	put(&d.state.Left, p.Left)
	put(&d.state.Right, p.Right)
	put(&d.state.TermH, p.TermH)
	put(&d.state.LastWorkspace, p.Last)
	put(&d.state.Folded, p.Folded)
	put(&d.state.Pinned, p.Pinned)
	put(&d.state.AgentOrder, p.AgentOrder)
	put(&d.state.Offered, p.Offered)

	if p.Order != nil || p.AgentOrder != nil {
		d.setOrder(p.Order)
	}

	var usage []byte

	now := d.state.Settings
	switched := was.Switch != now.Switch || was.SwitchAt != now.SwitchAt

	switch { // the offer follows the profile in use and the settings
	case p.Active != nil:
		d.setActive(p.Active)
	case switched, was.Usage != now.Usage:
		d.advise()
	}

	if p.Active != nil || p.Order != nil || p.AgentOrder != nil || switched || was.Usage != now.Usage {
		usage, _ = json.Marshal(d.usage) // strings, numbers and times
	}

	err = errors.Join(err, d.save())
	d.mu.Unlock()
	d.broadcast(proto.Event{Kind: "state"})

	if usage != nil {
		d.broadcast(proto.Event{Kind: "usage", Data: usage})
	}

	if !was.Usage && now.Usage { // turned on: no waiting for WatchUsage's next round
		go d.refreshUsage()
	}

	return nil, err
}

func (d *Daemon) addProject(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}

	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return "", fmt.Errorf("%s is not a directory", abs)
	}

	abs = realPath(abs)
	if root, err := git.MainRoot(abs); err == nil {
		abs = root
	}

	d.mu.Lock()
	if !slices.Contains(d.state.Projects, abs) {
		d.state.Projects = append(d.state.Projects, abs)
		err = d.save()
	}
	d.mu.Unlock()
	d.broadcast(proto.Event{Kind: "workspaces"})

	return abs, err
}

func (d *Daemon) removeProject(path string) error {
	for _, w := range workspaces([]string{path}, nil) {
		if d.hasSessions(w.Path) {
			return fmt.Errorf(proto.ErrHasSessions+" %s first", w.Path)
		}
	}

	d.mu.Lock()
	d.state.Projects = slices.DeleteFunc(d.state.Projects, func(p string) bool { return p == path })
	delete(d.state.Worktrees, path)
	d.state.Folded = slices.DeleteFunc(d.state.Folded, func(p string) bool { return p == path })
	err := d.save()
	d.mu.Unlock()
	d.broadcast(proto.Event{Kind: "workspaces"})

	return err
}

// moveProject puts path at index to, the order the Sessions tree and the
// project switcher list projects in. An index outside the list is clamped,
// and an order that does not change is not saved.
func (d *Daemon) moveProject(path string, to int) error {
	d.mu.Lock()

	i := slices.Index(d.state.Projects, path)
	if i < 0 {
		d.mu.Unlock()
		return fmt.Errorf("%s is not a project", path)
	}

	to = max(min(to, len(d.state.Projects)-1), 0)
	if to == i {
		d.mu.Unlock()
		return nil
	}

	rest := slices.Delete(slices.Clone(d.state.Projects), i, i+1)
	d.state.Projects = slices.Insert(rest, to, path)
	err := d.save()
	d.mu.Unlock()
	d.broadcast(proto.Event{Kind: "workspaces"})

	return err
}

// workspaces lists every project's worktrees in the order workspace.move
// left them. git runs outside the lock.
func (d *Daemon) workspaces() []proto.Workspace {
	d.mu.Lock()
	projects, order := slices.Clone(d.state.Projects), maps.Clone(d.state.Worktrees)
	d.mu.Unlock()

	return workspaces(projects, order)
}

// workspaces lists every project's worktrees; a non-git project is one
// workspace. order puts a project's worktrees in the order it names, git's
// for the rest after them; Main stays git's first, the project's checkout.
func workspaces(projects []string, order map[string][]string) []proto.Workspace {
	each := make([][]proto.Workspace, len(projects))

	git.Each(len(projects), func(at int) {
		p := projects[at]
		origins := make(chan string, 1) // read beside the worktrees: it takes git half as long again

		go func() { origins <- git.Origin(p) }()

		wts, err := git.Worktrees(p)
		origin := <-origins

		if err != nil || len(wts) == 0 {
			each[at] = []proto.Workspace{{Path: p, Project: p, Main: true}}
			return
		}

		paths, branches := map[string]string{}, []string{}

		for _, w := range wts[1:] {
			if w.Branch != "(detached)" {
				paths[w.Branch], branches = w.Path, append(branches, w.Branch)
			}
		}

		forks := git.Forks(p, wts[0].Branch, branches)

		var ws []proto.Workspace
		for i, w := range wts {
			ws = append(ws, proto.Workspace{Path: w.Path, Project: p, Branch: w.Branch, Main: i == 0, Parent: paths[forks[w.Branch]], Origin: origin})
		}

		rank := func(w proto.Workspace) int {
			if i := slices.Index(order[p], w.Path); i >= 0 {
				return i
			}

			return len(order[p])
		}

		slices.SortStableFunc(ws, func(a, b proto.Workspace) int { return rank(a) - rank(b) })

		each[at] = ws
	})

	return append([]proto.Workspace{}, slices.Concat(each...)...) // [], not null, where there is none
}

// moveWorkspace puts worktree path at index to among its project's, the
// order the Sessions tree lists them in, with the sessions under them. An index
// outside the list is clamped, and an order that does not change is not saved.
func (d *Daemon) moveWorkspace(path string, to int) error {
	all := d.workspaces()

	i := slices.IndexFunc(all, func(w proto.Workspace) bool { return w.Path == path })
	if i < 0 {
		return fmt.Errorf("%s is not a worktree of a project", path)
	}

	project := all[i].Project

	var paths []string

	for _, w := range all {
		if w.Project == project {
			paths = append(paths, w.Path)
		}
	}

	from := slices.Index(paths, path)

	to = max(min(to, len(paths)-1), 0)
	if to == from {
		return nil
	}

	paths = slices.Insert(slices.Delete(paths, from, from+1), to, path)

	d.mu.Lock()
	if d.state.Worktrees == nil {
		d.state.Worktrees = map[string][]string{}
	}

	d.state.Worktrees[project] = paths
	err := d.save()
	d.mu.Unlock()
	d.broadcast(proto.Event{Kind: "workspaces"})

	return err
}

var unsafeBranch = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (d *Daemon) newWorkspace(project, branch string) (proto.Workspace, error) {
	if branch == "" {
		branch = git.RandomBranch()
	}

	path := filepath.Join(d.dataDir, "worktrees", filepath.Base(project), unsafeBranch.ReplaceAllString(branch, "-"))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return proto.Workspace{}, err
	}

	if err := git.AddWorktree(project, path, branch); err != nil {
		return proto.Workspace{}, err
	}

	d.broadcast(proto.Event{Kind: "workspaces"})

	return proto.Workspace{Path: realPath(path), Project: project, Branch: branch}, nil
}

// realPath is p the way git prints it, so the two compare equal: symlinks
// resolved (macOS's /var), and on Windows long names for short ones
// (RUNNER~1) and the case on disk. A p that does not resolve stays as it is.
func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}

	return p
}

func (d *Daemon) removeWorkspace(path string) error {
	for _, w := range d.workspaces() {
		if w.Path != path {
			continue
		}

		if w.Main {
			return errors.New("cannot remove a project's main worktree")
		}

		// Before the sessions: who kills them for a worktree git then keeps has
		// lost them for nothing.
		if err := git.CheckRemovable(path); err != nil {
			return err
		}

		if err := foreignLock(w.Project, path); err != nil {
			return err
		}

		if d.hasSessions(path) {
			return errors.New(proto.ErrHasSessions + " this workspace first")
		}

		if err := unlockStale(w.Project, path); err != nil {
			return err
		}

		if err := git.RemoveWorktree(w.Project, path); err != nil {
			return err
		}

		d.broadcast(proto.Event{Kind: "workspaces"})

		return nil
	}

	return fmt.Errorf("unknown workspace %s", path)
}

// claudeLock is the reason Claude Code locks a worktree it enters with:
// "claude session NAME (pid N start T)", T the process's start time.
var claudeLock = regexp.MustCompile(`^claude session (.*) \(pid (\d+) start (\d+)\)$`)

// foreignLock refuses worktree path for a lock that is not Claude's. Claude's
// own is unlockStale's to judge once the sessions are gone: its claude may run
// in one of them.
func foreignLock(project, path string) error {
	wts, err := git.Worktrees(project)
	if err != nil {
		return err
	}

	for _, w := range wts {
		if w.Path == path && w.Locked && !claudeLock.MatchString(w.Lock) {
			return fmt.Errorf("it is locked (%s): git worktree unlock it first", cmp.Or(w.Lock, "no reason given"))
		}
	}

	return nil
}

// unlockStale unlocks worktree path when the claude that locked it is gone,
// which a claude killed mid-session leaves behind, so `git worktree remove`
// takes it. A claude still running in it is an error naming it; any other
// lock is foreignLock's.
func unlockStale(project, path string) error {
	wts, err := git.Worktrees(project)
	if err != nil {
		return err
	}

	for _, w := range wts {
		m := claudeLock.FindStringSubmatch(w.Lock)
		if w.Path != path || m == nil {
			continue
		}

		pid, _ := strconv.Atoi(m[2]) // \d+, an overflow reads as a pid that is gone
		if running(pid, m[3]) {
			return fmt.Errorf("claude session %s is still running in it (pid %d)", m[1], pid)
		}

		return git.UnlockWorktree(project, path)
	}

	return nil
}

// running reports whether process pid, started at start, still runs. Without
// /proc to compare start times by, any process with that pid counts.
func running(pid int, start string) bool {
	if s := startTime(pid); s != "" {
		return s == start
	}

	if pid <= 0 {
		return false
	}

	err := kill(pid, 0)

	return err == nil || errors.Is(err, syscall.EPERM)
}

func (d *Daemon) hasSessions(ws string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()

	for _, s := range d.sessions {
		if s.spec.Workspace == ws {
			return true
		}
	}

	return false
}

// nameTaken reports whether a live session other than except already answers
// to name in the project workspace belongs to: two projects may each have a
// watcher.
func (d *Daemon) nameTaken(name, workspace string, except *session) bool {
	if name == "" {
		return false
	}

	for _, s := range d.sessions {
		if s != except && s.name() == name && sameProject(s.spec.Workspace, workspace) {
			return true
		}
	}

	return false
}

// sameProject reports whether two workspaces are one directory or worktrees
// of one repository.
func sameProject(a, b string) bool {
	if a == b {
		return true
	}

	repo := git.CommonDir(a)

	return repo != "" && realPath(repo) == realPath(git.CommonDir(b))
}

// snakeName is name as session names are written: snake_case, its accents
// dropped, every run of what is no letter or digit one underscore.
func snakeName(name string) string {
	var b strings.Builder

	gap := false

	for _, r := range norm.NFD.String(strings.ToValidUTF8(name, " ")) { // NFD leaves the letter after a bad byte whole
		switch {
		case unicode.Is(unicode.Mn, r): // the accent NFD took off its letter
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if gap && b.Len() > 0 {
				b.WriteByte('_')
			}

			gap = false

			b.WriteRune(unicode.ToLower(r))

		default:
			gap = true
		}
	}

	return b.String()
}

// adoptName names session s after the name the user gave its conversation in
// the agent, each time that changes; one the agent made up itself is only
// remembered as seen. A name another session of the project has gets a
// number. It reports a change; d.mu is held.
func (d *Daemon) adoptName(s *session, name string, byUser bool) bool {
	s.mu.Lock()
	seen, named := s.agentName, s.spec.Name != ""
	s.agentName = name
	s.mu.Unlock()

	switch {
	case !byUser, name == seen && named: // nothing new from the user
		return false
	case named && seen == "": // first seen, the agent's is the one pando started it under
		return false
	}

	if name = snakeName(name); name == "" {
		return false
	}

	for i, base := 2, name; d.nameTaken(name, s.spec.Workspace, s); i++ {
		name = base + "_" + strconv.Itoa(i)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.spec.Name == name {
		return false
	}

	s.spec.Name = name

	return true
}

// renameSession gives a session a name of its own, kept across restarts; an
// empty name drops it, for the one the user gave in the agent to stand.
func (d *Daemon) renameSession(id, name string) error {
	s, err := d.session(id)
	if err != nil {
		return err
	}

	d.mu.Lock()
	if d.nameTaken(name, s.spec.Workspace, s) {
		d.mu.Unlock()
		return fmt.Errorf("another session of the project is named %q", name)
	}

	s.mu.Lock()
	s.spec.Name = name
	s.mu.Unlock()

	err = d.save()
	d.mu.Unlock()
	d.broadcast(proto.Event{Kind: "sessions"})

	return err
}

// flagSession puts the user's flag on a session, or takes it off; it is kept
// across restarts.
func (d *Daemon) flagSession(id string, flagged bool) error {
	s, err := d.session(id)
	if err != nil {
		return err
	}

	d.mu.Lock()
	s.mu.Lock()
	s.spec.Flagged = flagged
	s.mu.Unlock()

	err = d.save()
	d.mu.Unlock()
	d.broadcast(proto.Event{Kind: "sessions"})

	return err
}

// moveSession puts session id where session to sits now: after it when id
// comes from above, before it otherwise. Its tabs and Terminal shells move
// with it, so they keep following it in the order. A tab moves the same way
// among the tabs of its own session, which stays in front of them.
func (d *Daemon) moveSession(id, to string) error {
	s, err := d.session(id)
	if err != nil {
		return err
	}

	t, err := d.session(to)
	if err != nil {
		return err
	}

	d.mu.Lock()

	sid, tid := s.spec.ID, t.spec.ID
	switch {
	case s.spec.Parent != t.spec.Parent && (s.spec.Agent != "terminal" || t.spec.Agent != "terminal"): // a worktree's shells share one panel
		d.mu.Unlock()
		return errors.New("a tab moves among its session's tabs, a session among its worktree's")

	case s.spec.Workspace != t.spec.Workspace:
		d.mu.Unlock()
		return fmt.Errorf("%s and %s are in different workspaces", id, to)

	case sid == tid:
		d.mu.Unlock()
		return nil
	}

	down := slices.Index(d.order, sid) < slices.Index(d.order, tid)

	var moved, rest []string

	for _, x := range d.order {
		if x == sid || d.sessions[x].spec.Parent == sid {
			moved = append(moved, x)
		} else {
			rest = append(rest, x)
		}
	}

	j := slices.Index(rest, tid)
	if down { // past the target and the tabs that follow it
		j++
		for j < len(rest) && d.sessions[rest[j]].spec.Parent == tid {
			j++
		}
	}

	d.order = slices.Insert(rest, j, moved...)
	err = d.save()
	d.mu.Unlock()
	d.broadcast(proto.Event{Kind: "sessions"})

	return err
}

// session resolves what a caller named: an id, the name a rename gave the
// session, or an unambiguous prefix of either; a whole name goes before a
// prefix. Two matches are an error, not a guess, so a script never drives the
// wrong agent.
func (d *Daemon) session(id string) (*session, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if s, ok := d.sessions[id]; ok {
		return s, nil
	}

	if id == "" {
		return nil, errors.New("no session given")
	}

	var (
		hit     *session
		matches []string
		exact   bool            // matches are whole names
		snake   = snakeName(id) // a name as it was given, before it was snake_case
	)

	for _, sid := range d.order {
		s := d.sessions[sid]
		if s == nil {
			continue
		}

		name := s.name()

		switch whole := name != "" && (name == id || name == snake); {
		case whole && !exact:
			hit, matches, exact = s, []string{sid}, true
		case whole, !exact && (strings.HasPrefix(sid, id) || (name != "" && strings.HasPrefix(name, id))):
			hit, matches = s, append(matches, sid)
		}
	}

	switch len(matches) {
	case 0:
		return nil, fmt.Errorf(proto.ErrUnknownSession+" %q", id)
	case 1:
		return hit, nil
	}

	return nil, fmt.Errorf("session %q is ambiguous: %s", id, strings.Join(matches, " "))
}

// statuses are the values session.wait accepts and session.info reports.
var statuses = []string{"idle", "blocked", "running", "asleep", "exited"}

// waitSession blocks until the session reaches one of the statuses in Until,
// its screen matches Match, or the timeout passes. It polls at half the rate
// the daemon recomputes status, so a caller pays one goroutine, not a call
// per frame.
func (d *Daemon) waitSession(p proto.WaitParams, gone <-chan struct{}) (proto.Session, error) {
	s, err := d.session(p.ID)
	if err != nil {
		return proto.Session{}, err
	}

	until := p.Until
	if len(until) == 0 && p.Match == "" {
		until = proto.Settled
	}

	for _, u := range until {
		if !slices.Contains(statuses, u) {
			return proto.Session{}, fmt.Errorf("unknown status %q, want one of: %s", u, strings.Join(statuses, " "))
		}
	}

	var re *regexp.Regexp
	if p.Match != "" {
		if re, err = regexp.Compile(p.Match); err != nil {
			return proto.Session{}, fmt.Errorf("match: %w", err)
		}
	}

	var timeout <-chan time.Time

	if p.Timeout > 0 {
		t := time.NewTimer(time.Duration(p.Timeout) * time.Millisecond)
		defer t.Stop()

		timeout = t.C
	}

	poll := time.NewTicker(250 * time.Millisecond)
	defer poll.Stop()

	for {
		ns, err := d.session(s.spec.ID) // a woken session is a new one under its id
		if err != nil {                 // killed, or closed by a clean exit: how it ended is final
			info := s.info()
			if slices.Contains(until, info.Status) {
				return info, nil
			}

			return info, fmt.Errorf("session %q is gone, last %s", info.ID, info.Status)
		}

		s = ns

		info := s.info()
		if slices.Contains(until, info.Status) || (re != nil && re.MatchString(s.text(false, 0))) {
			return info, nil
		}

		select {
		case <-timeout:
			return info, fmt.Errorf("timeout waiting for session %q, status %s", info.ID, info.Status)
		case <-d.ctx.Done():
			return info, errors.New("the daemon is shutting down")
		case <-gone:
			return info, errors.New("the caller hung up")
		case <-poll.C:
		}
	}
}

func (d *Daemon) newSession(spec proto.SessionSpec, cols, rows int) (proto.Session, error) {
	abs, err := filepath.Abs(spec.Workspace)
	if err != nil {
		return proto.Session{}, err
	}

	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return proto.Session{}, fmt.Errorf("workspace %s is not a directory", abs)
	}

	spec.Workspace = abs

	var shells [][]string // a shell with nothing given opens the shell setting, falling back on bash

	d.mu.Lock()
	if len(spec.Cmd) == 0 && isShellAgent(spec.Agent) {
		shells = d.shellCandidates(spec.Agent)
		spec.Cmd = shells[0]
	}

	var preset []string // the agent's, which its name goes after

	if len(spec.Cmd) == 0 {
		preset = d.state.Agents[spec.Agent]
		spec.Cmd = withName(preset, spec.Agent, spec)
	}
	d.mu.Unlock()

	if len(spec.Cmd) == 0 {
		return proto.Session{}, fmt.Errorf("unknown agent %q and no cmd given", spec.Agent)
	}

	if spec.Agent == "" {
		spec.Agent = filepath.Base(spec.Cmd[0])
	}

	d.mu.Lock()
	taken := d.nameTaken(spec.Name, spec.Workspace, nil)
	d.mu.Unlock()

	if taken {
		return proto.Session{}, fmt.Errorf("another session of the project is named %q", spec.Name)
	}

	if spec.Parent != "" { // a name or a prefix resolves to the id it is kept by
		parent, err := d.session(spec.Parent)
		if err != nil {
			return proto.Session{}, fmt.Errorf("parent: %w", err)
		}

		spec.Parent = parent.info().ID
	}

	b := make([]byte, 3)
	rand.Read(b)
	spec.ID = hex.EncodeToString(b)
	spec.Created = time.Now()

	start := d.start
	if shells != nil {
		start = func(spec proto.SessionSpec, cols, rows int) (*session, error) {
			return d.startShell(spec, cols, rows, shells)
		}
	}

	s, err := start(spec, cols, rows)
	if err != nil {
		return proto.Session{}, err
	}

	if preset != nil {
		s.mu.Lock()
		s.spec.Cmd = preset // a restart names it by the name it has then
		s.mu.Unlock()
	}

	d.mu.Lock()
	err = d.save()
	d.mu.Unlock()
	// s, not d.sessions[spec.ID]: a process that has already exited is gone
	// from the map again, and the nil session would take the daemon down.
	info := s.info()

	d.broadcast(proto.Event{Kind: "sessions"})

	return info, err
}

// start spawns a session and registers it. It returns the session it made, not
// the map entry: a short-lived process may already have removed itself.
func (d *Daemon) start(spec proto.SessionSpec, cols, rows int) (*session, error) {
	return d.startWith(spec, cols, rows, nil)
}

// startWith is start for a shell with fallback left to try: failing as soon
// as it starts, it is replaced by the first of them (fallBack).
func (d *Daemon) startWith(spec proto.SessionSpec, cols, rows int, fallback [][]string) (*session, error) {
	if cols <= 0 || rows <= 0 {
		cols, rows = 120, 40
	}

	cols, rows = min(cols, maxCols), min(rows, maxRows)

	id := spec.ID

	registered := make(chan struct{}) // closed once s is listed: a shell that exits before waits for it

	var self *session // set before registered closes

	s, err := spawn(spec, cols, rows, func() {
		d.mu.Lock()
		if d.pending[id] {
			d.mu.Unlock()
			return
		}

		d.pending[id] = true
		d.mu.Unlock()
		time.AfterFunc(16*time.Millisecond, func() {
			d.mu.Lock()
			d.pending[id] = false
			d.mu.Unlock()

			<-registered
			self.draws()
			d.broadcast(proto.Event{Kind: "screen", ID: id})
		})
	}, func() {
		// A clean exit closes the session; a failure stays listed with its code.
		<-registered

		d.mu.Lock()
		s, closing := d.sessions[id], d.closing
		d.mu.Unlock()

		if s != nil && s != self { // woken or fallen back under its id meanwhile: this exit is the old one's
			return
		}

		if s != nil && s.isAsleep() { // put to sleep: it stays listed
			d.broadcast(proto.Event{Kind: "sessions"})
			return
		}

		if !closing && s != nil && s.failedAtOnce() {
			go d.fallBack(id)
			return
		}

		if !closing && s != nil && (s.info().ExitCode == 0 || d.leftPicker(s.info())) {
			_ = d.killSession(id) // only fails if it is already gone
			return
		}

		d.broadcast(proto.Event{Kind: "sessions"})
	})
	if err != nil {
		return nil, err
	}

	s.fallback, s.started = fallback, time.Now() // before it is registered: the exit callback reads them
	self = s

	d.add(s)
	close(registered)

	return s, nil
}

// leftPicker reports a session that ran its agent's conversation picker,
// [resume_id] without the id, and exited without one open that has anything
// saved: the picker was cancelled, which claude answers with exit 1.
func (d *Daemon) leftPicker(info proto.Session) bool {
	d.mu.Lock()
	picker := slices.DeleteFunc(slices.Clone(d.state.ResumeID[info.Agent]), func(a string) bool { return a == "{id}" })
	d.mu.Unlock()

	if len(picker) == 0 || !slices.Equal(info.Cmd, picker) {
		return false
	}

	c := info.Conversation

	return c == nil || conversations[c.Agent] == nil || !conversations[c.Agent].saved(*c)
}

// stopJob stops the background job conversation c runs in, [stop_job], and
// waits for the job to let go of c: a resume by id is refused while it holds
// it. A conversation outside a job, or an agent without one, has none.
func (d *Daemon) stopJob(c *proto.Conversation, dir string) {
	if c == nil || c.Job == "" {
		return
	}

	d.mu.Lock()
	t := d.state.StopJob[c.Agent]
	d.mu.Unlock()

	if len(t) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(d.ctx, 10*time.Second)
	defer cancel()

	argv := withID(t, c.Job)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)

	cmd.Dir, cmd.Env = dir, append(os.Environ(), c.Env...)

	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "stop job %s: %v %s\n", c.Job, err, bytes.TrimSpace(out))
		return
	}

	src := conversations[c.Agent]
	for deadline := time.Now().Add(5 * time.Second); src != nil && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if _, job := src.holder(*c); job == "" {
			return
		}
	}
}

// add lists session s, in the place of the one it replaces under its id.
func (d *Daemon) add(s *session) {
	d.mu.Lock()
	defer d.mu.Unlock()

	id := s.spec.ID
	if _, ok := d.sessions[id]; !ok {
		d.order = append(d.order, id)
	}

	s.mu.Lock()
	s.waking = d.moving[id] // a wake's: from its first listing on, it keeps the name it slept under
	s.mu.Unlock()

	d.sessions[id] = s
}

func (d *Daemon) killSession(id string) error {
	s, err := d.session(id)
	if err != nil {
		return err
	}

	s.kill()
	d.mu.Lock()
	_, present := d.sessions[id]
	delete(d.sessions, id)

	d.order = slices.DeleteFunc(d.order, func(x string) bool { return x == id })
	if present {
		err = d.save()
	}
	// The shells it is the parent of go with it.
	var children []string

	for _, cid := range d.order {
		if d.sessions[cid].info().Parent == id {
			children = append(children, cid)
		}
	}
	d.mu.Unlock()

	if present {
		d.broadcast(proto.Event{Kind: "sessions"})
	}

	for _, cid := range children {
		_ = d.killSession(cid) // only fails if it is already gone
	}

	return err
}
