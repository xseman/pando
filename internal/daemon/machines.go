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
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/mem"

	"github.com/xseman/pando/internal/proto"
	"github.com/xseman/pando/internal/update"
)

// hostAdd is host.add: p.Name joins hosts once ssh reaches it without asking
// and pando is there, copied there first with p.Install when it is not.
func (d *Daemon) hostAdd(p proto.HostAddParams) error {
	name := strings.TrimSpace(p.Name)
	if h, _ := proto.SplitHost(name + ":x"); h != name {
		return fmt.Errorf("%q is no host name", name)
	}

	d.mu.Lock()
	hosts := slices.Clone(d.state.Settings.Hosts)
	d.mu.Unlock()

	if slices.Contains(hosts, name) {
		return fmt.Errorf("%s is one of hosts already", name)
	}

	out, err := stdout(d.link.shell(name, `command -v pando >/dev/null && echo pando; uname -sm`))
	if err != nil {
		return fmt.Errorf("ssh %s: %w", name, err)
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if lines[0] != "pando" {
		if !p.Install {
			return fmt.Errorf("%s: %s", name, proto.NoPando)
		}

		if err := d.install(name, goSystem(lines[len(lines)-1])); err != nil {
			return err
		}
	}

	return d.setHosts(append(hosts, name))
}

// goSystem is uname -sm's answer, "Linux x86_64", as GOOS/GOARCH.
func goSystem(uname string) string {
	osName, arch, _ := strings.Cut(strings.ToLower(strings.TrimSpace(uname)), " ")
	arch = cmp.Or(map[string]string{"x86_64": "amd64", "aarch64": "arm64", "armv7l": "arm", "i686": "386"}[arch], arch)

	return osName + "/" + arch
}

// keepPando refuses an install over the pando ~/.local/bin has already.
const keepPando = `bin="$HOME/.local/bin"
[ -e "$bin/pando" ] && { echo "$bin/pando is there already" >&2; exit 1; }
`

// installScript runs install.sh from $1 for release $2, as curl gives it.
const installScript = keepPando + `s=$(curl -fsSL "$1") && PANDO_VERSION="$2" PANDO_INSTALL_DIR="$bin" sh -c "$s"`

// install puts pando in ~/.local/bin on host, which runs system: this one
// copied there if it is the same system, else this release, by the
// install.sh it was tagged with. It never replaces one that is there.
func (d *Daemon) install(host, system string) error {
	here := runtime.GOOS + "/" + runtime.GOARCH
	if system == here {
		return d.sendPando(host, keepPando+`mkdir -p "$bin" && cat >"$bin/pando.new" && chmod 755 "$bin/pando.new" && mv "$bin/pando.new" "$bin/pando"`)
	}

	if update.Version == update.Dev { // no release is this build: another would run there
		return fmt.Errorf("%s runs %s and this pando is a build of its own for %s: install pando there yourself", host, system, here)
	}

	url := "https://raw.githubusercontent.com/" + update.Repo + "/v" + update.Version + "/install.sh"
	if _, err := stdout(d.link.shell(host, installScript, url, update.Version)); err != nil {
		return fmt.Errorf("installing pando %s on %s: %w", update.Version, host, err)
	}

	return nil
}

// executable is the pando sendPando copies: a test's own binary would run
// its tests there.
var executable = os.Executable

// sendPando runs script on host with this pando's binary on its stdin.
func (d *Daemon) sendPando(host, script string) error {
	exe, err := executable()
	if err != nil {
		return err
	}

	f, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }() // read only

	cmd := d.link.shell(host, script)
	cmd.Stdin = f

	if _, err := stdout(cmd); err != nil {
		return fmt.Errorf("copying pando to %s: %w", host, err)
	}

	return nil
}

// originsScript prints each project in "$@" and its origin, a tab apart.
const originsScript = `for p; do printf '%s\t%s\n' "$p" "$(git -C "$p" remote get-url origin 2>/dev/null)"; done`

// existing is the project s lists whose origin is origin, "" for none: the
// same project checked out anywhere there.
func (s side) existing(origin string) string {
	var wss []proto.Workspace
	if origin == "" || s.call("workspace.list", nil, &wss) != nil {
		return ""
	}

	var roots []string

	for _, w := range wss {
		if h, _ := proto.SplitHost(w.Project); h == "" && !slices.Contains(roots, w.Project) { // a host's, as this machine lists them, is not there
			roots = append(roots, w.Project)
		}
	}

	if len(roots) == 0 {
		return ""
	}

	out, _ := s.run(originsScript, roots...)

	for l := range strings.Lines(out) {
		if p, url, _ := strings.Cut(strings.TrimSpace(l), "\t"); strings.TrimSuffix(url, ".git") == strings.TrimSuffix(origin, ".git") {
			return p
		}
	}

	return ""
}

// hostUpdate is host.update: host's pando becomes this one where both run
// one system, a build this one follows whatever its release, else the
// newest release, and its daemon stops so that the next connection starts
// the new one. Its sessions restart with it, as a local update's do.
func (d *Daemon) hostUpdate(name string) error {
	d.hostsMu.Lock()
	r := d.hosts[name]
	d.hostsMu.Unlock()

	if r == nil {
		return fmt.Errorf("%s is not one of hosts", name)
	}

	uname, err := stdout(d.link.shell(name, `uname -sm`))
	if err != nil {
		return fmt.Errorf("ssh %s: %w", name, err)
	}

	if goSystem(string(uname)) == runtime.GOOS+"/"+runtime.GOARCH {
		err = d.sendPando(name, `p=$(command -v pando) || { echo "no pando there" >&2; exit 1; }
cat >"$p.new" && chmod 755 "$p.new" && mv "$p.new" "$p"`)
	} else if _, err = stdout(d.link.shell(name, `pando update`)); err != nil {
		err = fmt.Errorf("pando update on %s: %w", name, err)
	}

	if err != nil {
		return err
	}

	// The daemon followed, wherever the new pando would look for one: left
	// running, it would run every session beside the new daemon's.
	d.hostsMu.Lock()
	dir := r.dir
	r.updating = true
	d.hostsMu.Unlock()

	// ssh exits 255 when its connection ends, and the one these commands share
	// ends with the daemon it follows. A host really out of reach shows so when
	// it is connected to again.
	stop := d.link.shell(name, `[ -z "$1" ] || export PANDO_RUNTIME_DIR="$1"; pando stop`, dir)
	if _, err := stdout(stop); err != nil && stop.ProcessState.ExitCode() != 255 {
		return fmt.Errorf("stopping pando on %s: %w", name, err)
	}

	return d.hostReconnect(name)
}

// brings is the version hostUpdate puts on r: this one where both run one
// system, else the newest release, latest when a check found one. "" while
// its system is not known.
func (r *remote) brings(latest string) string {
	switch {
	case r.system == "":
		return ""
	case r.system != runtime.GOOS+"/"+runtime.GOARCH && update.Compare(latest, update.Version) > 0:
		return latest
	}

	return update.Version
}

// behind is whether hostUpdate has a newer pando for r. Two builds of their
// own say no version, so there another one counts as older. One not reached is
// behind only when refused for its age.
func (r *remote) behind(latest string) bool {
	switch {
	case r.old:
		return true
	case r.state != "connected":
		return false
	case r.version == "": // older than the field
		return true
	case r.system != runtime.GOOS+"/"+runtime.GOARCH:
		return r.version != update.Dev && update.Compare(r.version, r.brings(latest)) < 0
	case update.Version != update.Dev:
		return update.Compare(r.version, update.Version) < 0
	}

	return r.version != update.Dev || !sameSize(r.build)
}

// sameSize is whether build, a proto.BuildID, is as large as the pando
// sendPando copies.
// ponytail: a copy keeps the size and not the time, and two builds of one
// size pass as the same; compare hashes once BuildID is one.
func sameSize(build string) bool {
	exe, err := executable()
	if err != nil {
		return true // nothing to send either
	}

	st, err := os.Stat(exe)
	if err != nil {
		return true
	}

	size, _, _ := strings.Cut(build, "-")

	return size == strconv.FormatInt(st.Size(), 10)
}

// hostRemove is host.remove: name leaves hosts. Its sessions run on there.
func (d *Daemon) hostRemove(name string) error {
	d.mu.Lock()
	hosts := slices.Clone(d.state.Settings.Hosts)
	d.mu.Unlock()

	i := slices.Index(hosts, name)
	if i < 0 {
		return fmt.Errorf("%s is not one of hosts", name)
	}

	return d.setHosts(slices.Delete(hosts, i, i+1))
}

// setHosts makes hosts the setting, in config.toml, and follows them at once.
// One that left takes the microphone's leave along: added again, it has none.
func (d *Daemon) setHosts(hosts []string) error {
	d.mu.Lock()
	mic := slices.DeleteFunc(slices.Clone(d.state.Settings.Mic), func(name string) bool { return !slices.Contains(hosts, name) })
	d.mu.Unlock()

	raw, err := json.Marshal(map[string]any{"settings": map[string]any{"hosts": hosts, "microphone": mic}})
	if err != nil {
		return err
	}

	if _, err := d.setState(raw); err != nil {
		return err
	}

	d.syncHosts()

	return nil
}

// hostReconnect is host.reconnect: an unreachable host is tried again now,
// not after the pause that grows with each failure.
func (d *Daemon) hostReconnect(name string) error {
	d.hostsMu.Lock()
	r := d.hosts[name]
	d.hostsMu.Unlock()

	if r == nil {
		return fmt.Errorf("%s is not one of hosts", name)
	}

	select {
	case r.kick <- struct{}{}:
	default: // one is waiting already
	}

	return nil
}

// loadSample is how long host.load watches the processor: its share is what
// ran between two readings of its counters.
const loadSample = 500 * time.Millisecond

// hostLoad is host.load: how busy host name is, as its own daemon says, or
// with no name this machine.
func (d *Daemon) hostLoad(name string) (proto.Load, error) {
	if name == "" {
		return measureLoad(d.ctx)
	}

	d.hostsMu.Lock()
	r := d.hosts[name]
	d.hostsMu.Unlock()

	if r == nil {
		return proto.Load{}, fmt.Errorf("%s is not one of hosts", name)
	}

	var l proto.Load

	err := proto.CallAt(r.sock, "host.load", map[string]string{"name": ""}, &l)

	return l, err
}

// measureLoad reads this machine's processor, GPU, memory and disk.
func measureLoad(ctx context.Context) (proto.Load, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return proto.Load{}, err
	}

	busy, err := cpu.Percent(loadSample, false)
	if err == nil && len(busy) == 0 { // a panic here would take every session with the daemon
		err = errors.New("the processor's counters cannot be read")
	}

	if err != nil {
		return proto.Load{}, err
	}

	memory, err := mem.VirtualMemory()
	if err != nil {
		return proto.Load{}, err
	}

	volume, err := disk.Usage(home)
	if err != nil {
		return proto.Load{}, err
	}

	return proto.Load{
		CPU:       busy[0],
		GPU:       measureGPU(ctx),
		MemUsed:   memory.Total - memory.Available,
		MemTotal:  memory.Total,
		DiskFree:  volume.Free,
		DiskTotal: volume.Total,
	}, nil
}

// measureGPU is how busy this machine's busiest GPU is, in percent, nil when
// none says: NVIDIA's do to nvidia-smi, AMD's in sysfs, a Mac's to ioreg.
// ponytail: an Intel one on Linux says so only to root, and on Windows only
// NVIDIA's are asked. nvidia-smi wakes the one a laptop put to sleep.
func measureGPU(ctx context.Context) *float64 {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=utilization.gpu", "--format=csv,noheader,nounits")
	if runtime.GOOS == "darwin" {
		cmd = exec.CommandContext(ctx, "ioreg", "-r", "-d", "1", "-w", "0", "-c", "IOAccelerator")
	}

	out, err := cmd.Output()
	if err != nil { // no such GPU, or half an answer
		out = nil
	}

	files, _ := filepath.Glob("/sys/class/drm/card*/device/gpu_busy_percent")
	for _, f := range files {
		b, _ := os.ReadFile(f) // one that fails does not say
		out = append(out, b...)
	}

	return busiestGPU(out)
}

// gpuPercent is how busy one GPU is: a line of its own from nvidia-smi and
// sysfs, one of many statistics from ioreg.
var gpuPercent = regexp.MustCompile(`(?m)(?:^|"Device Utilization %"=)(\d+)`)

// busiestGPU is the highest gpuPercent in out, nil for none.
func busiestGPU(out []byte) *float64 {
	var busiest *float64

	for _, m := range gpuPercent.FindAllSubmatch(out, -1) {
		pct, err := strconv.ParseFloat(string(m[1]), 64)
		if err == nil && pct <= 100 && (busiest == nil || pct > *busiest) {
			busiest = &pct
		}
	}

	return busiest
}

// hostFind is host.find: the machines Tailscale and ~/.ssh/config know that
// hosts does not name, this one left out, by name.
func (d *Daemon) hostFind(p proto.HostFindParams) []proto.HostCandidate {
	d.mu.Lock()
	hosts := slices.Clone(d.state.Settings.Hosts)
	d.mu.Unlock()

	self, _ := os.Hostname()
	self = strings.ToLower(strings.Split(self, ".")[0])

	var found []proto.HostCandidate

	ctx, cancel := context.WithTimeout(d.ctx, 3*time.Second)
	defer cancel()

	if home, err := os.UserHomeDir(); err == nil {
		if b, err := os.ReadFile(filepath.Join(home, ".ssh", "config")); err == nil {
			found = append(found, sshHosts(string(b))...)
		}
	}

	if out, err := exec.CommandContext(ctx, "tailscale", "status", "--json").Output(); err == nil {
		found = append(found, tailscalePeers(out)...)
	}

	var out []proto.HostCandidate

	for _, c := range found {
		if slices.Contains(hosts, c.Name) || strings.EqualFold(c.Name, self) {
			continue
		}

		i := slices.IndexFunc(out, func(o proto.HostCandidate) bool { return o.Name == c.Name })
		if i < 0 {
			out = append(out, c)

			continue
		}

		// Known to both: ssh's own address, read first, and Tailscale's word on whether it is up.
		out[i].From += " · " + c.From
		out[i].Addr = cmp.Or(out[i].Addr, c.Addr)
		out[i].Offline = out[i].Offline || c.Offline
	}

	slices.SortStableFunc(out, func(a, b proto.HostCandidate) int { return cmp.Compare(a.Name, b.Name) })

	if !p.Names {
		d.findPandos(out)
	}

	return out
}

// findWait is how long host.find waits for a machine's pando to answer.
var findWait = 3 * time.Second

// pandoScript prints the system there, uname -sm's, and its pando's
// release, proto.NoVersion for none.
const pandoScript = `uname -sm; command -v pando >/dev/null || { echo ` + proto.NoVersion + `; exit; }; pando version`

// findPandos asks each candidate Tailscale does not call off, all at once,
// what system it runs and which pando it has. One ssh does not reach within
// findWait keeps both "".
func (d *Daemon) findPandos(cs []proto.HostCandidate) {
	var wg sync.WaitGroup

	for i := range cs {
		if cs[i].Offline {
			continue
		}

		var out bytes.Buffer

		cmd := d.link.shell(cs[i].Name, pandoScript)
		cmd.Stdout = &out
		cmd.WaitDelay = 100 * time.Millisecond // what it started may hold its stdout past the kill

		wg.Go(func() {
			if cmd.Start() != nil {
				return
			}

			timer := time.AfterFunc(findWait, func() { _ = cmd.Process.Kill() })
			defer timer.Stop()

			if cmd.Wait() != nil {
				return
			}

			uname, version, _ := strings.Cut(strings.TrimSpace(out.String()), "\n")

			version, ok := strings.CutPrefix(strings.TrimSpace(version), "pando ")
			if !ok && version != proto.NoVersion { // a git host's greeting: no shell runs the script there
				return
			}

			cs[i].System, cs[i].Version = goSystem(uname), version
		})
	}

	wg.Wait()
}

// tailscalePeers are the peers tailscale status --json lists that can run
// pando, by their MagicDNS name: phones cannot.
func tailscalePeers(b []byte) []proto.HostCandidate {
	var st struct {
		Peer map[string]struct {
			HostName, DNSName, OS string
			Online                bool
		}
	}

	if json.Unmarshal(b, &st) != nil {
		return nil
	}

	var out []proto.HostCandidate

	for _, p := range st.Peer {
		if p.OS == "iOS" || p.OS == "android" {
			continue
		}

		name := strings.ToLower(cmp.Or(strings.Split(p.DNSName, ".")[0], p.HostName))
		if h, _ := proto.SplitHost(name + ":x"); h != name {
			continue
		}

		out = append(out, proto.HostCandidate{Name: name, Addr: strings.TrimSuffix(p.DNSName, "."), From: "Tailscale", Offline: !p.Online})
	}

	return out
}

// sshHosts are the Host names of an ssh config, a pattern's left out, each
// with the user and host name its block gives. ponytail: an Include's
// files are not read.
func sshHosts(config string) []proto.HostCandidate {
	type host struct{ name, user, hostname string }

	var (
		hosts []host
		block []int // hosts' indexes the Host line being read names
	)

	sc := bufio.NewScanner(strings.NewReader(config))
	for sc.Scan() {
		key, val, _ := strings.Cut(strings.TrimSpace(sc.Text()), " ")
		val = strings.Trim(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(val), "=")), `"`)

		switch strings.ToLower(key) {
		case "host":
			block = nil

			for name := range strings.FieldsSeq(val) {
				if h, _ := proto.SplitHost(name + ":x"); h == name && !strings.ContainsAny(name, "*?!") {
					block = append(block, len(hosts))
					hosts = append(hosts, host{name: name})
				}
			}

		case "match":
			block = nil
		case "user":
			for _, i := range block {
				hosts[i].user = val
			}

		case "hostname":
			for _, i := range block {
				hosts[i].hostname = val
			}
		}
	}

	out := make([]proto.HostCandidate, 0, len(hosts))

	for _, h := range hosts {
		addr := h.hostname
		if h.user != "" {
			addr = h.user + "@" + cmp.Or(h.hostname, h.name)
		}

		out = append(out, proto.HostCandidate{Name: h.name, Addr: addr, From: "ssh config"})
	}

	return out
}

// projectHost is project.host: the project at p.Path on p.Host, at the same
// place under its home, made there when it is not from the branch its
// checkout has out.
func (d *Daemon) projectHost(p proto.ProjectHostParams) (string, error) {
	fromHost, root := proto.SplitHost(p.Path)

	from, err := d.side(fromHost)
	if err != nil {
		return "", err
	}

	// The project's own checkout, as a move finds it: a subfolder or a
	// worktree of it would be made there as a repository of its own.
	common, err := from.git(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil || path.Base(common) != ".git" {
		return "", fmt.Errorf("%s is no project checkout", root)
	}

	root = path.Dir(common)

	to, err := d.side(p.Host)
	if err != nil {
		return "", err
	}

	switch {
	case from.host == to.host:
		return p.Path, nil
	case from.host != "" && to.host != "": // bring goes through this machine's git
		return "", errors.New("a project is made between this machine and a host: make it here first")
	}

	origin, _ := from.git(root, "remote", "get-url", "origin")
	if there := to.existing(origin); there != "" { // the same project, wherever it was checked out there
		return proto.OnHost(to.host, there), nil
	}

	toRoot, ok := mapHome(root, from.home, to.home)
	if !ok {
		return "", fmt.Errorf("%s is outside the home directory: it has no place on %s", root, cmp.Or(to.host, "this machine"))
	}

	sn := snapshot{root: root, origin: origin}
	sn.mainBranch, _ = from.git(root, "symbolic-ref", "--short", "-q", "HEAD")
	sn.mainRev, _ = from.git(root, "rev-parse", "-q", "--verify", "HEAD")

	if !to.exists(toRoot + "/.git") {
		switch {
		case sn.mainRev == "":
			return "", fmt.Errorf("%s has no commit to make it from", root)
		case sn.mainBranch == "":
			return "", fmt.Errorf("%s has no branch out to make it from", root)
		}
	}

	made, err := to.repo(toRoot, sn.origin)
	if err != nil {
		return "", err
	}

	if made {
		if err := d.bring(from, to, sn, "", root, toRoot, true); err != nil {
			to.unmake(toRoot)

			return "", errors.Join(fmt.Errorf("%s on %s", toRoot, cmp.Or(to.host, "this machine")), err)
		}
	}

	_ = to.call("project.add", map[string]string{"path": toRoot}, nil) // listed there already

	return proto.OnHost(to.host, toRoot), nil
}
