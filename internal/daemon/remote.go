package daemon

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/xseman/pando/internal/proto"
)

// remote is a machine in hosts: its daemon, reached through ssh, and what
// this daemon last read of its sessions and worktrees, in its own ids and
// paths. Its fields past stop are under Daemon.hostsMu.
type remote struct {
	name string
	sock string        // where its daemon answers on this machine
	stop chan struct{} // closed when it leaves hosts

	kick chan struct{} // a send ends the wait before connecting again

	state    string // connecting | connected | unreachable
	err      string
	old      bool // unreachable for errOlder
	updating bool // hostUpdate stops its daemon: the connection ends with it
	home     string
	dir      string // the runtime directory of its daemon there
	system   string // GOOS/GOARCH of its pando
	version  string
	build    string            // proto.BuildID of its pando
	env      map[string]string // the agents' config variables its daemon runs with (proto.Ping)
	sessions []proto.Session
	wss      []proto.Workspace
	accounts []proto.Account

	relisting *sync.Mutex // one rereadWorkspaces at a time, or an older answer could land last
}

// link is how this daemon reaches a host's daemon: sshLink, or a daemon on
// this machine standing in for one in tests.
type link interface {
	// open makes host's daemon answer on sock and returns its ping. done is
	// closed when the connection ends, and closing ends it.
	open(ctx context.Context, host, sock string) (p proto.Ping, done <-chan struct{}, closing func(), err error)
	// shell is sh running script, with args as $1…, on host.
	shell(host, script string, args ...string) *exec.Cmd
	// url is the repository at path on host as git on this machine reaches it.
	url(host, path string) string
	// gitEnv is what git on this machine needs to reach url.
	gitEnv(host string) []string
}

type sshLink struct{}

// errOlder refuses a host whose pando answers no ping this one can follow:
// host.update brings it up to this one.
var errOlder = errors.New("its pando is older than this one: update it there")

// lingerCheck refuses a host whose pando would keep its socket in a runtime
// directory that logind removes with the last session there: the next ping
// would find none and start a second daemon. An ssh without XDG_RUNTIME_DIR
// is refused too: proto.InstanceDir takes that directory while it exists.
const lingerCheck = `if [ -z "$PANDO_RUNTIME_DIR" ] && ` +
	`loginctl show-user "$(id -u)" -p Linger 2>/dev/null | grep -qx Linger=no; then ` +
	`echo "its pando would stop with this ssh: run loginctl enable-linger there" >&2; exit 1; fi; `

func (sshLink) open(ctx context.Context, host, sock string) (proto.Ping, <-chan struct{}, func(), error) {
	var p proto.Ping

	// pando call starts the daemon there when none runs, as any pando command does.
	out, err := stdout(proto.SSH(host, lingerCheck+"pando call ping"))
	if err != nil {
		return p, nil, nil, err
	}

	if json.Unmarshal(out, &p) != nil || p.Socket == "" {
		return p, nil, nil, errOlder
	}

	ctl := proto.HostControl(host)

	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		return p, nil, nil, err
	}

	_ = os.Remove(sock) // left by a daemon that crashed
	_ = os.Remove(ctl)

	// The connection every ssh to host shares (proto.SSH), carrying the
	// forward. It ends with this daemon, however it ends: its stdin closes,
	// and the cat at the other end with it.
	cmd := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
		"-o", "ExitOnForwardFailure=yes", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3",
		"-o", "ControlMaster=yes", "-o", "ControlPath="+ctl, "-o", "ControlPersist=no",
		"-L", sock+":"+p.Socket, host, "cat >/dev/null")

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return p, nil, nil, err
	}

	var stderr bytes.Buffer

	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return p, nil, nil, err
	}

	done := make(chan struct{})

	go func() {
		_ = cmd.Wait()

		close(done)
	}()

	closing := func() {
		_ = stdin.Close()
		_ = cmd.Process.Kill()

		<-done

		_ = os.Remove(sock)
	}

	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
		if proto.CallAt(sock, "ping", nil, nil) == nil {
			return p, done, closing, nil
		}

		select {
		case <-done:
			return p, nil, nil, lastLine(stderr.String(), "ssh ended")
		case <-time.After(100 * time.Millisecond):
		}
	}

	closing()

	return p, nil, nil, errors.New("its socket did not come through ssh within 15 s")
}

func (sshLink) shell(host, script string, args ...string) *exec.Cmd {
	return proto.SSH(host, "sh -c "+proto.Quote(script)+" sh "+proto.Quote(args...))
}

func (sshLink) url(host, p string) string { return host + ":" + p }

func (sshLink) gitEnv(host string) []string {
	return []string{"GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ControlMaster=no -o ControlPath=" + proto.HostControl(host)}
}

// stdout is cmd's stdout; failed, the last line of what it said on stderr.
func stdout(cmd *exec.Cmd) ([]byte, error) {
	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	out, err := cmd.Output()
	if err != nil {
		return out, lastLine(stderr.String(), err.Error())
	}

	return out, nil
}

// lastLine is the last line of what a command said, its complaint, else
// fallback.
func lastLine(s, fallback string) error {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if l := strings.TrimSpace(lines[len(lines)-1]); l != "" {
		return errors.New(l)
	}

	return errors.New(fallback)
}

// WatchHosts follows the daemons of the machines in hosts, as the setting changes.
func (d *Daemon) WatchHosts() {
	for {
		d.syncHosts()

		select {
		case <-d.ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// syncHosts starts following each machine hosts names and stops following
// those it no longer does.
func (d *Daemon) syncHosts() {
	d.mu.Lock()
	want := slices.Clone(d.state.Settings.Hosts)
	d.mu.Unlock()

	d.hostsMu.Lock()

	changed := !slices.Equal(want, d.hostOrder)

	for name, r := range d.hosts {
		if !slices.Contains(want, name) {
			close(r.stop)
			delete(d.hosts, name)
		}
	}

	for _, name := range want {
		if d.hosts[name] == nil {
			r := &remote{name: name, sock: proto.HostSocket(name), stop: make(chan struct{}), kick: make(chan struct{}, 1), relisting: new(sync.Mutex), state: "connecting"}
			d.hosts[name] = r

			go d.follow(r)
		}
	}

	d.hostOrder = want
	d.hostsMu.Unlock()

	if changed {
		d.hostsChanged()
	}
}

// hostsChanged tells every client what a host coming or going changes.
func (d *Daemon) hostsChanged() {
	for _, kind := range []string{"hosts", "sessions", "workspaces"} {
		d.broadcast(proto.Event{Kind: kind})
	}
}

// follow keeps r's daemon mirrored until r leaves hosts or this daemon
// closes, connecting again after a pause when the connection fails.
func (d *Daemon) follow(r *remote) {
	wait := time.Second

	for {
		at := time.Now()
		err := d.mirror(r)

		d.hostsMu.Lock()

		r.state, r.err, r.sessions, r.wss, r.accounts = "unreachable", "", nil, nil, nil
		switch {
		case r.updating:
			r.state, r.updating = "connecting", false
		case err != nil:
			r.err = err.Error()
		}

		r.old = errors.Is(err, errOlder)
		d.hostsMu.Unlock()
		d.hostsChanged()

		if time.Since(at) > time.Minute { // it was up: a drop is tried again soon
			wait = time.Second
		}

		select {
		case <-r.stop:
			return
		case <-d.ctx.Done():
			return
		case <-r.kick:
			wait = time.Second

			continue

		case <-time.After(wait):
		}

		wait = min(2*wait, time.Minute)
	}
}

// mirror connects to r's daemon and keeps r's sessions and worktrees as it
// reports them until the connection ends, passing its screen events on.
func (d *Daemon) mirror(r *remote) error {
	if h, _ := proto.SplitHost(r.name + ":x"); h != r.name {
		return fmt.Errorf("%q is no host name", r.name)
	}

	ctx, cancel := context.WithCancel(d.ctx)
	defer cancel()

	go func() {
		select {
		case <-r.stop:
			cancel()
		case <-ctx.Done():
		}
	}()

	p, done, closing, err := d.link.open(ctx, r.name, r.sock)
	if err != nil {
		return err
	}
	defer closing()

	ch, err := proto.SubscribeAt(r.sock)
	if err != nil {
		return err
	}

	defer func() { // the channel closes once the connection is gone
		closing()

		for range ch { //nolint:revive // drained, as Subscribe asks
		}
	}()

	d.hostsMu.Lock()
	r.home, r.dir, r.env, r.system, r.version, r.build = p.Home, path.Dir(p.Socket), p.Env, p.System, p.Version, p.Build
	d.hostsMu.Unlock()

	if err := d.rereadSessions(r); err != nil {
		return err
	}

	if err := d.rereadWorkspaces(r); err != nil {
		return err
	}

	if err := d.rereadAccounts(r); err != nil {
		return err
	}

	d.hostsMu.Lock()
	r.state, r.err, r.old, r.updating = "connected", "", false, false // an update brought it up to this one
	d.hostsMu.Unlock()
	d.broadcast(proto.Event{Kind: "hosts"})

	go d.relist(ctx, r, relistEvery)

	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return errors.New("the connection dropped")
			}

			switch ev.Kind {
			case "sessions":
				if err := d.rereadSessions(r); err != nil {
					return err
				}

			case "workspaces":
				if err := d.rereadWorkspaces(r); err != nil {
					return err
				}

			case "usage":
				if err := d.rereadAccounts(r); err != nil {
					return err
				}

				d.broadcast(proto.Event{Kind: "hosts"})

			case "screen":
				if host, _ := proto.SplitHost(ev.ID); host == "" { // its own, not one it follows
					d.broadcast(proto.Event{Kind: "screen", ID: proto.OnHost(r.name, ev.ID)})
				}
			}

		case <-done:
			return errors.New("ssh ended")
		case <-ctx.Done():
			return nil
		}
	}
}

// relistEvery is how often a host's worktrees are read again.
var relistEvery = 30 * time.Second

// relist rereads r's worktrees every so often until ctx ends: git run by hand
// there sends no event. It runs beside mirror, whose screen events would wait
// for git there.
func (d *Daemon) relist(ctx context.Context, r *remote, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()

	for {
		select {
		case <-t.C:
			_ = d.rereadWorkspaces(r) // mirror sees a connection that dropped
		case <-ctx.Done():
			return
		}
	}
}

// rereadSessions asks r's daemon for its sessions again, and tells the
// clients here when they changed. Only r's own: two machines following
// each other would else list each other's mirror of themselves, and their
// events would bounce between them without end.
func (d *Daemon) rereadSessions(r *remote) error {
	var ss []proto.Session
	if err := proto.CallAt(r.sock, "session.list", nil, &ss); err != nil {
		return err
	}

	ss = slices.DeleteFunc(ss, func(s proto.Session) bool {
		host, _ := proto.SplitHost(s.ID)

		return host != ""
	})

	d.hostsMu.Lock()
	same := reflect.DeepEqual(r.sessions, ss)
	r.sessions = ss
	d.hostsMu.Unlock()

	if !same {
		d.broadcast(proto.Event{Kind: "sessions"})
	}

	return nil
}

// rereadWorkspaces asks r's daemon for its own worktrees again, and tells
// the clients here when they changed, as rereadSessions does.
func (d *Daemon) rereadWorkspaces(r *remote) error {
	r.relisting.Lock()
	defer r.relisting.Unlock()

	var wss []proto.Workspace
	if err := proto.CallAt(r.sock, "workspace.list", nil, &wss); err != nil {
		return err
	}

	wss = slices.DeleteFunc(wss, func(w proto.Workspace) bool {
		host, _ := proto.SplitHost(w.Path)

		return host != ""
	})

	d.hostsMu.Lock()
	same := reflect.DeepEqual(r.wss, wss)
	r.wss = wss
	d.hostsMu.Unlock()

	if !same {
		d.broadcast(proto.Event{Kind: "workspaces"})
	}

	return nil
}

// rereadAccounts asks r's daemon again which profiles its agents have and
// how spent each is.
// ponytail: a host whose usage setting was never on lists none, so its
// sessions offer no move; its state.get would name them.
func (d *Daemon) rereadAccounts(r *remote) error {
	var u proto.Usage
	if err := proto.CallAt(r.sock, "usage.get", nil, &u); err != nil {
		return err
	}

	d.hostsMu.Lock()
	r.accounts = u.Accounts
	d.hostsMu.Unlock()

	return nil
}

// hostList is host.list: the machines in hosts, in its order.
func (d *Daemon) hostList() []proto.Host {
	latest := d.updateStatus().Latest

	d.hostsMu.Lock()
	defer d.hostsMu.Unlock()

	out := make([]proto.Host, 0, len(d.hostOrder))
	for _, name := range d.hostOrder {
		if r := d.hosts[name]; r != nil {
			out = append(out, proto.Host{Name: name, State: r.state, Error: r.err, Old: r.old, Home: r.home, System: r.system, Version: r.version, Behind: r.behind(latest), Brings: r.brings(latest), Accounts: r.accounts})
		}
	}

	return out
}

// remoteSessions are the sessions of every host reached, as listed here.
func (d *Daemon) remoteSessions() []proto.Session {
	d.hostsMu.Lock()
	defer d.hostsMu.Unlock()

	var out []proto.Session

	for _, name := range d.hostOrder {
		r := d.hosts[name]
		for _, s := range r.sessions {
			out = append(out, hereSession(r.name, s))
		}
	}

	return out
}

// remoteWorkspaces are the worktrees of every host reached, as listed here:
// under the host's own projects, even one at the same place as one of this
// machine's: Sessions lists the two together (Model.leads), and a session
// moves or is copied between them.
func (d *Daemon) remoteWorkspaces() []proto.Workspace {
	d.hostsMu.Lock()
	defer d.hostsMu.Unlock()

	var out []proto.Workspace

	for _, name := range d.hostOrder {
		for _, w := range d.hosts[name].wss {
			w := proto.Workspace{Path: proto.OnHost(name, w.Path), Project: proto.OnHost(name, w.Project), Branch: w.Branch, Main: w.Main, Parent: w.Parent, Origin: w.Origin}
			if w.Parent != "" {
				w.Parent = proto.OnHost(name, w.Parent)
			}

			out = append(out, w)
		}
	}

	return out
}

// mapHome is path p under home from at the same place under home to.
func mapHome(p, from, to string) (string, bool) {
	from, to = strings.TrimSuffix(from, "/"), strings.TrimSuffix(to, "/")
	if from == "" || to == "" {
		return "", false
	}

	if p == from {
		return to, true
	}

	rel, ok := strings.CutPrefix(p, from+"/")
	if !ok {
		return "", false
	}

	return to + "/" + rel, true
}

// sessionID is the id of the session name names, by its name or a prefix:
// a host's, host:name, as its daemon resolves it.
func (d *Daemon) sessionID(name string) (string, error) {
	host, rest := proto.SplitHost(name)

	d.hostsMu.Lock()
	r := d.hosts[host]
	d.hostsMu.Unlock()

	if r == nil { // this machine's, or a name with a colon in it
		s, err := d.session(name)
		if err != nil {
			return "", err
		}

		return s.info().ID, nil
	}

	var s proto.Session
	if err := proto.CallAt(r.sock, "session.get", map[string]string{"id": rest}, &s); err != nil {
		return "", fmt.Errorf("%s: %w", host, err)
	}

	return proto.OnHost(host, s.ID), nil
}

// hereSession is host's session s as this daemon lists it.
func hereSession(host string, s proto.Session) proto.Session {
	s.ID, s.Workspace, s.Parent = proto.OnHost(host, s.ID), proto.OnHost(host, s.Workspace), proto.OnHost(host, s.Parent)

	return s
}

// routed are the methods whose params name a session or a path that a
// host's daemon answers for: id, to, parent, workspace, path, project.
var routed = map[string]bool{
	"session.get": true, "session.kill": true, "session.rename": true, "session.flag": true, "session.move": true, "session.sleep": true,
	"session.wake": true, "session.continue": true, "session.profile": true, "session.input": true, "session.screen": true, "session.read": true,
	"session.wait": true, "session.new": true,
	"workspace.new": true, "workspace.remove": true, "workspace.move": true, "project.add": true, "project.remove": true,
	"fs.list": true, "fs.read": true, "fs.write": true, "fs.change": true,
}

// route is the host whose daemon answers req, and req's params in that
// daemon's own ids and paths; nil for this daemon's.
func (d *Daemon) route(req proto.Request) (*remote, json.RawMessage, error) {
	if !routed[req.Method] || len(req.Params) == 0 {
		return nil, nil, nil
	}

	params := map[string]json.RawMessage{}
	_ = json.Unmarshal(req.Params, &params) // params that are no object name no host: dispatch says what is wrong with them

	var r *remote

	for _, key := range []string{"id", "to", "parent", "workspace", "path", "project"} {
		var v string
		if json.Unmarshal(params[key], &v) != nil {
			continue
		}

		host, rest := proto.SplitHost(v)

		d.hostsMu.Lock()
		h := d.hosts[host]
		d.hostsMu.Unlock()

		switch {
		case h == nil && host != "" && strings.HasPrefix(req.Method, "fs."): // as a path here it would make box:/… in the daemon's folder
			return nil, nil, fmt.Errorf("%s is not one of hosts", host)
		case h == nil: // this machine's, or a name with a colon in it
			if r != nil && v != "" {
				return nil, nil, fmt.Errorf("%s is on this machine, %s on %s", v, req.Method, r.name)
			}

			continue

		case r != nil && h != r:
			return nil, nil, fmt.Errorf("%s is on %s, not on %s", v, host, r.name)
		}

		r = h
		params[key], _ = json.Marshal(rest)
	}

	if r == nil {
		return nil, nil, nil
	}

	d.hostsMu.Lock()
	state, why := r.state, r.err
	d.hostsMu.Unlock()

	if state != "connected" {
		return nil, nil, fmt.Errorf("%s is %s: %s", r.name, state, cmp.Or(why, "not reached yet"))
	}

	if req.Method == "session.new" {
		// A profile here names a config on this machine: the host's own
		// active profile starts it there. ponytail: no host profile picked.
		delete(params, "env")
	}

	raw, err := json.Marshal(params)

	return r, raw, err
}

// forward answers req on conn through host r's daemon, with what it says
// back in this daemon's ids and paths. A wait ends when the caller
// hangs up, as one here does.
func (d *Daemon) forward(conn net.Conn, r *remote, method string, params json.RawMessage) {
	enc := json.NewEncoder(conn)

	rc, err := net.DialTimeout("unix", r.sock, time.Second)
	if err != nil {
		_ = enc.Encode(proto.Response{Error: fmt.Sprintf("%s: %v", r.name, err)})
		return
	}
	defer func() { _ = rc.Close() }()

	if err := json.NewEncoder(rc).Encode(proto.Request{Method: method, Params: params}); err != nil {
		_ = enc.Encode(proto.Response{Error: fmt.Sprintf("%s: %v", r.name, err)})
		return
	}

	go func() { // the caller hanging up hangs up there too
		_, _ = io.Copy(rc, conn)
		_ = rc.Close()
	}()

	var resp proto.Response
	if err := json.NewDecoder(rc).Decode(&resp); err != nil {
		_ = enc.Encode(proto.Response{Error: fmt.Sprintf("%s: %v", r.name, err)})
		return
	}

	if resp.Error == "" && len(resp.Result) > 0 {
		resp.Result = hereResult(r.name, method, resp.Result)
	}

	// The caller switches to what it made as soon as this returns: the
	// lists here have it before then, not only once host's event comes.
	if resp.Error == "" {
		switch method {
		case "session.new":
			_ = d.rereadSessions(r) // a failed read leaves it to host's event
		case "workspace.new":
			_ = d.rereadWorkspaces(r) // a failed read leaves it to host's event
		}
	}

	_ = enc.Encode(resp)
}

// hereResult is host's reply to method in this daemon's ids and paths.
func hereResult(host, method string, raw json.RawMessage) json.RawMessage {
	var out any

	switch method {
	case "workspace.new":
		var w proto.Workspace
		if json.Unmarshal(raw, &w) != nil {
			return raw
		}

		w.Path, w.Project = proto.OnHost(host, w.Path), proto.OnHost(host, w.Project)
		out = w

	case "session.screen":
		var s proto.Screen
		if json.Unmarshal(raw, &s) != nil {
			return raw
		}

		s.Cwd = proto.OnHost(host, s.Cwd)
		out = s

	case "project.add":
		var p string
		if json.Unmarshal(raw, &p) != nil {
			return raw
		}

		out = proto.OnHost(host, p)

	default: // a session, or what names none
		var s proto.Session
		if json.Unmarshal(raw, &s) != nil || s.ID == "" || s.Status == "" {
			return raw
		}

		out = hereSession(host, s)
	}

	b, err := json.Marshal(out)
	if err != nil {
		return raw
	}

	return b
}
