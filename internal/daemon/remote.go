package daemon

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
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

	unlend context.CancelFunc // takes this machine's microphone back, nil while r has none (lend)
	micErr string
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
	// microphone makes this machine's the default one on host, whose daemon
	// keeps its socket in dir, until ctx ends. done is closed when it is gone.
	microphone(ctx context.Context, host, dir string) (done <-chan struct{}, err error)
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

// micScript makes the sound server that answers on the socket $1 the host's
// microphone $2, in place of one a dropped ssh left, says on and stays until
// that is gone, as when either sound server restarts, or ssh is, which stdin
// tells. The module goes with it: ssh waits for the last user of the socket.
// It opens the microphone here only while something there records. Of its
// delay, 200 ms unless told, the end of a sentence would be lost.
const micScript = `export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"
for m in $(pactl list short modules | grep "source_name=$2 " | cut -f1); do pactl unload-module "$m"; done
m=$(pactl load-module module-tunnel-source server=unix:"$1" source_name="$2" format=s16le rate=16000 channels=1 latency_msec=50) || exit
trap 'rm -f "$1"; pactl unload-module "$m" 2>/dev/null' EXIT
n=0
until pactl set-default-source "$2" 2>/dev/null; do
	[ $((n += 1)) -lt 25 ] || { echo "its sound server did not reach this machine's" >&2; exit 1; }
	sleep 0.2
done
echo on
while pactl list short sources | grep -qw "$2"; do timeout 2 cat >/dev/null && exit; done`

// microphone lends it over an ssh of its own: what it leaves there goes with
// that connection, and the sound holds up no keys on the shared one.
// ponytail: through PulseAudio's protocol, which PipeWire speaks too, so on
// Linux at both ends; macOS needs an audio driver of pando's own.
func (sshLink) microphone(ctx context.Context, host, dir string) (<-chan struct{}, error) {
	here := filepath.Join(proto.UserDir(), "pulse", "native")
	if _, err := os.Stat(here); err != nil {
		return nil, fmt.Errorf("no sound server on this machine: %w", err)
	}

	there := path.Join(dir, fmt.Sprintf("mic-%d.sock", time.Now().UnixNano())) // no name used before: a dropped ssh may still hold it
	name, _ := os.Hostname()                                                   // another machine may share its own there
	name = "pando_mic_" + regexp.MustCompile(`\W`).ReplaceAllString(name, "_")
	cmd := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=10", "-o", "ControlPath=none",
		"-o", "ExitOnForwardFailure=yes", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3",
		"-R", there+":"+here, host, "sh -c "+proto.Quote(micScript)+" sh "+proto.Quote(there)+" "+name)

	if _, err := cmd.StdinPipe(); err != nil { // closes with this daemon, however it ends
		return nil, err
	}

	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}

	var stderr bytes.Buffer

	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	on, _ := bufio.NewReader(out).ReadString('\n') // "" when it ended first
	done := make(chan struct{})

	go func() {
		_ = cmd.Wait()

		close(done)
	}()

	if on == "" {
		<-done

		return nil, lastLine(stderr.String(), "ssh ended")
	}

	return done, nil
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
	want, mic := slices.Clone(d.state.Settings.Hosts), slices.Clone(d.state.Settings.Mic)
	d.mu.Unlock()

	d.hostsMu.Lock()

	changed := !slices.Equal(want, d.hostOrder)

	for name, r := range d.hosts {
		switch lent := r.state == "connected" && slices.Contains(want, name) && slices.Contains(mic, name); {
		case lent && r.unlend == nil:
			var ctx context.Context

			ctx, r.unlend = context.WithCancel(d.ctx)
			go d.lend(ctx, r, r.dir, lendAgain)

		case !lent && r.unlend != nil:
			r.unlend()
			r.unlend, r.micErr = nil, ""
		}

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

// lendAgain is how long the microphone waits before it goes out again.
var lendAgain = 10 * time.Second

// lend keeps this machine's microphone on r, whose daemon keeps its socket in
// dir, until ctx ends: after a pause again when a sound server restarted, or
// when something, which it reports, stood in the way.
func (d *Daemon) lend(ctx context.Context, r *remote, dir string, pause time.Duration) {
	for {
		done, err := d.link.microphone(ctx, r.name, dir)

		why := ""
		if err != nil {
			why = err.Error()
		}

		d.hostsMu.Lock()

		changed := ctx.Err() == nil && r.micErr != why // taken back, there is nothing to report
		if changed {
			r.micErr = why
		}

		d.hostsMu.Unlock()

		if changed {
			d.broadcast(proto.Event{Kind: "hosts"})
		}

		if err == nil {
			<-done
		}

		select {
		case <-time.After(pause):
		case <-ctx.Done():
			return
		}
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
			out = append(out, proto.Host{Name: name, State: r.state, Error: r.err, Old: r.old, Home: r.home, System: r.system, Version: r.version, Behind: r.behind(latest), Brings: r.brings(latest), MicErr: r.micErr, Accounts: r.accounts})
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

// mapHome is path p under home from at the same place under home to. A p that
// is not clean has none: with a .. in it, it could name a place outside to, or
// another one once a folder on the way is made.
func mapHome(p, from, to string) (string, bool) {
	from, to = strings.TrimSuffix(from, "/"), strings.TrimSuffix(to, "/")
	if from == "" || to == "" {
		return "", false
	}

	if p == from {
		return to, true
	}

	rel, ok := strings.CutPrefix(p, from+"/")
	if !ok || "/"+rel != path.Clean("/"+rel) {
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

// forward sends req on to host r's daemon by c and returns what waits for its
// answer, the line that answers here, in this daemon's ids and paths.
func (d *Daemon) forward(c *proto.Conn, r *remote, req proto.Request) func() []byte {
	answer := c.Start(req.Method, req.Params)

	return func() []byte {
		var resp proto.Response
		if err := answer(&resp); err != nil {
			return encode(nil, fmt.Errorf("%s: %w", r.name, err), req.Keep)
		}

		if resp.Error != "" {
			return encode(nil, errors.New(resp.Error), req.Keep)
		}

		// The caller switches to what it made as soon as this returns: the
		// lists here have it before then, not only once host's event comes.
		switch req.Method {
		case "session.new":
			_ = d.rereadSessions(r) // a failed read leaves it to host's event
		case "workspace.new":
			_ = d.rereadWorkspaces(r) // a failed read leaves it to host's event
		}

		return encode(hereResult(r.name, req.Method, resp.Result), nil, req.Keep)
	}
}

// hereResult is host's reply to method in this daemon's ids and paths.
func hereResult(host, method string, raw json.RawMessage) any {
	switch method {
	case "workspace.new":
		var w proto.Workspace
		if json.Unmarshal(raw, &w) != nil {
			return raw
		}

		w.Path, w.Project = proto.OnHost(host, w.Path), proto.OnHost(host, w.Project)

		return w

	case "session.screen":
		var s proto.Screen
		if json.Unmarshal(raw, &s) != nil {
			return raw
		}

		s.Cwd = proto.OnHost(host, s.Cwd)

		return s

	case "project.add":
		var p string
		if json.Unmarshal(raw, &p) != nil {
			return raw
		}

		return proto.OnHost(host, p)
	}

	var s proto.Session // else a session, or what names none
	if json.Unmarshal(raw, &s) != nil || s.ID == "" || s.Status == "" {
		return raw
	}

	return hereSession(host, s)
}
