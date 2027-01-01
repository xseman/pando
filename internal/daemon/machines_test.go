package daemon

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/xseman/pando/internal/proto"
	"github.com/xseman/pando/internal/update"
)

func TestSSHHosts(t *testing.T) {
	config := `# work
Host build build-alias
  HostName build.lan
  User me

Host *.corp !skip
  User nobody

Host nas
	User = admin
	HostName "10.0.0.4"

Match host x
  User x

Host plain
`

	got := sshHosts(config)
	want := []proto.HostCandidate{
		{Name: "build", Addr: "me@build.lan", From: "ssh config"},
		{Name: "build-alias", Addr: "me@build.lan", From: "ssh config"},
		{Name: "nas", Addr: "admin@10.0.0.4", From: "ssh config"},
		{Name: "plain", From: "ssh config"},
	}

	if !slices.Equal(got, want) {
		t.Fatalf("sshHosts:\n got %+v\nwant %+v", got, want)
	}
}

func FuzzSSHHosts(f *testing.F) {
	f.Add("Host a b\n HostName h\n User u\nHost *\n")
	f.Add("host=x\nmatch all\nhostname y")

	f.Fuzz(func(t *testing.T, config string) {
		for _, c := range sshHosts(config) {
			if c.Name == "" || strings.ContainsAny(c.Name, "*?!") || !strings.Contains(config, c.Name) {
				t.Fatalf("%q is no host of %q", c.Name, config)
			}

			if h, _ := proto.SplitHost(c.Name + ":x"); h != c.Name {
				t.Fatalf("%q would not read as a host", c.Name)
			}
		}
	})
}

// TestBusiestGPU: of several GPUs the busiest counts; -1 is none that says.
func TestBusiestGPU(t *testing.T) {
	for out, want := range map[string]float64{
		"37\n":              37,
		"12\n98\n[N/A]\n":   98,
		"0\r\n":             0, // nvidia-smi on Windows
		"[Not Supported]\n": -1,
		"65535\n":           -1,
		"":                  -1,
		"NVIDIA-SMI has failed because it couldn't communicate with the NVIDIA driver.\n": -1,

		`"PerformanceStatistics" = {"Device Utilization % at cur p-state"=71,"Device Unit 0 Utilization %"=72,"Device Utilization %"=9,"Tiler Utilization %"=73}`: 9,
	} {
		got := -1.0
		if pct := busiestGPU([]byte(out)); pct != nil {
			got = *pct
		}

		if got != want {
			t.Errorf("busiestGPU(%q) = %v, want %v", out, got, want)
		}
	}
}

// FuzzBusiestGPU checks one more GPU counts, whatever the others say.
func FuzzBusiestGPU(f *testing.F) {
	f.Add([]byte("0\n98\n[N/A]"))
	f.Add([]byte(`{"Device Utilization % at cur p-state"=3,"Device Utilization %"=`))

	f.Fuzz(func(t *testing.T, out []byte) {
		want := 50.0
		if pct := busiestGPU(out); pct != nil {
			want = max(*pct, want)
		}

		if got := busiestGPU(slices.Concat(out, []byte("\n50\n"))); got == nil || *got != want || want > 100 {
			t.Fatalf("with one at 50 after %q: %v, want %v", out, got, want)
		}
	})
}

func TestTailscalePeers(t *testing.T) {
	status := []byte(`{"Self":{"HostName":"me"},"Peer":{
		"k1":{"HostName":"ThinkPad","DNSName":"thinkpad.tail1.ts.net.","OS":"linux","Online":true},
		"k2":{"HostName":"pixel","DNSName":"pixel-8a.tail1.ts.net.","OS":"android","Online":true},
		"k3":{"HostName":"beast","DNSName":"beast.tail1.ts.net.","OS":"linux","Online":false}}}`)

	got := tailscalePeers(status)
	slices.SortFunc(got, func(a, b proto.HostCandidate) int { return strings.Compare(a.Name, b.Name) })

	want := []proto.HostCandidate{
		{Name: "beast", Addr: "beast.tail1.ts.net", From: "Tailscale", Offline: true},
		{Name: "thinkpad", Addr: "thinkpad.tail1.ts.net", From: "Tailscale"},
	}

	if !slices.Equal(got, want) {
		t.Fatalf("tailscalePeers:\n got %+v\nwant %+v", got, want)
	}
}

func TestGoSystem(t *testing.T) {
	for in, want := range map[string]string{"Linux x86_64": "linux/amd64", "Darwin arm64": "darwin/arm64", "Linux aarch64\n": "linux/arm64"} {
		if got := goSystem(in); got != want {
			t.Errorf("goSystem(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestHostAdd: a machine without pando is refused until install copies
// this one there, and never over one that is there; it then is in hosts,
// in config.toml too.
func TestHostAdd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	d := start(t)()
	t.Cleanup(d.Close)

	d.link = localLink{}

	bin := t.TempDir() // a PATH with sh, git and uname but no pando

	for _, prog := range []string{"sh", "uname", "cat", "chmod", "mkdir", "mv"} {
		p, err := exec.LookPath(prog)
		if err != nil {
			t.Skip(prog, err)
		}

		if err := os.Symlink(p, filepath.Join(bin, prog)); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("PATH", bin)

	err := proto.Call("host.add", proto.HostAddParams{Name: "box"}, nil)
	if err == nil || !strings.Contains(err.Error(), proto.NoPando) {
		t.Fatalf("host.add without pando there: %v", err)
	}

	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		return
	}

	call(t, "host.add", proto.HostAddParams{Name: "box", Install: true}, nil)

	installed := filepath.Join(home, ".local", "bin", "pando")
	if st, err := os.Stat(installed); err != nil || st.Mode()&0o100 == 0 {
		t.Fatalf("pando installed: %v %v", st, err)
	}

	d.mu.Lock()
	hosts, cfg := slices.Clone(d.state.Settings.Hosts), d.cfgPath
	d.mu.Unlock()

	if !slices.Equal(hosts, []string{"box"}) || !strings.Contains(mustRead(t, cfg), `"box"`) {
		t.Fatalf("hosts %v, config.toml:\n%s", hosts, mustRead(t, cfg))
	}

	if err := proto.Call("host.add", proto.HostAddParams{Name: "box", Install: true}, nil); err == nil {
		t.Fatal("box added twice")
	}

	call(t, "host.reconnect", map[string]string{"name": "box"}, nil)
	call(t, "host.remove", map[string]string{"name": "box"}, nil)

	if err := proto.Call("host.reconnect", map[string]string{"name": "box"}, nil); err == nil {
		t.Fatal("a host removed reconnects")
	}

	// Its pando is there now: added again, nothing is copied over it.
	mustWrite(t, installed, "#!/bin/sh\n")
	t.Setenv("PATH", bin+":"+filepath.Dir(installed))
	call(t, "host.add", proto.HostAddParams{Name: "box", Install: true}, nil)

	if got := mustRead(t, installed); got != "#!/bin/sh\n" {
		t.Fatal("the pando there was replaced")
	}
}

// TestHostAddRelease: a machine of another system gets this release by the
// install.sh tagged with it; a build of its own installs nothing there.
func TestHostAddRelease(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("sh")
	}

	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)

	d := start(t)()
	t.Cleanup(d.Close)

	d.link = localLink{}

	for _, prog := range []string{"sh", "mkdir", "chmod"} {
		p, err := exec.LookPath(prog)
		if err != nil {
			t.Skip(prog, err)
		}

		if err := os.Symlink(p, filepath.Join(bin, prog)); err != nil {
			t.Fatal(err)
		}
	}

	other := map[string]string{"linux": "Darwin arm64", "darwin": "Linux x86_64"}[runtime.GOOS]
	mustWrite(t, filepath.Join(bin, "uname"), "#!/bin/sh\necho "+other+"\n")
	mustWrite(t, filepath.Join(bin, "curl"), `#!/bin/sh
echo "$2" >"$HOME/fetched"
echo 'mkdir -p "$PANDO_INSTALL_DIR" && echo "$PANDO_VERSION" >"$PANDO_INSTALL_DIR/pando" && chmod 755 "$PANDO_INSTALL_DIR/pando"'
`)

	for _, prog := range []string{"uname", "curl"} {
		if err := os.Chmod(filepath.Join(bin, prog), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("PATH", bin)

	installed := filepath.Join(home, ".local", "bin", "pando")

	err := proto.Call("host.add", proto.HostAddParams{Name: "mac", Install: true}, nil)
	if err == nil || !strings.Contains(err.Error(), "build of its own") {
		t.Fatalf("a dev build installed on another system: %v", err)
	}

	if _, err := os.Stat(installed); !os.IsNotExist(err) {
		t.Fatalf("a dev build left %s: %v", installed, err)
	}

	update.Version = "1.2.3"

	t.Cleanup(func() { update.Version = update.Dev })

	call(t, "host.add", proto.HostAddParams{Name: "mac", Install: true}, nil)

	if got := mustRead(t, installed); got != "1.2.3\n" {
		t.Fatalf("pando installed there reads %q", got)
	}

	if got := mustRead(t, filepath.Join(home, "fetched")); got != "https://raw.githubusercontent.com/xseman/pando/v1.2.3/install.sh\n" {
		t.Fatalf("install.sh fetched from %q", got)
	}
}

// TestHostUpdate: a host's pando becomes this one where both run one system,
// over the one its PATH finds, and stops the daemon this one follows, not one
// of its own environment, so the next connection starts it.
func TestHostUpdate(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("sh")
	}

	_, _, sockB, _ := twoMachines(t)
	home, bin := os.Getenv("HOME"), t.TempDir()

	for _, prog := range []string{"sh", "uname", "cat", "chmod", "mv"} {
		p, err := exec.LookPath(prog)
		if err != nil {
			t.Skip(prog, err)
		}

		if err := os.Symlink(p, filepath.Join(bin, prog)); err != nil {
			t.Fatal(err)
		}
	}

	log := filepath.Join(home, "log")
	installed := filepath.Join(home, "opt", "pando")
	fresh := filepath.Join(t.TempDir(), "pando")

	for path, which := range map[string]string{installed: "old", fresh: "new"} {
		mustScript(t, path, "#!/bin/sh\necho "+which+" \"$@\" \"$PANDO_RUNTIME_DIR\" >>"+log+"\nexit 255\n") // as ssh does once the daemon it follows stops
	}

	executable = func() (string, error) { return fresh, nil }

	t.Cleanup(func() { executable = os.Executable })
	t.Setenv("PATH", bin+":"+filepath.Dir(installed))

	if err := proto.Call("host.update", map[string]string{"name": "nowhere"}, nil); err == nil {
		t.Fatal("a machine not in hosts updated")
	}

	call(t, "host.update", map[string]string{"name": "box"}, nil)

	if got := mustRead(t, installed); got != mustRead(t, fresh) {
		t.Fatalf("pando there reads %q", got)
	}

	if got := mustRead(t, log); got != "new stop "+filepath.Dir(sockB)+"\n" {
		t.Fatalf("pando there ran %q", got)
	}
}

// TestBehind: a host too old to follow is behind, one on this system with an
// older release or another build of its own, and one on another system with a
// release older than the newest known; never a newer one or one not reached.
func TestBehind(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "pando")
	mustWrite(t, exe, "12345")

	executable = func() (string, error) { return exe, nil }

	t.Cleanup(func() { executable, update.Version = os.Executable, update.Dev })

	here := runtime.GOOS + "/" + runtime.GOARCH

	for _, c := range []struct {
		here, latest string
		r            remote
		want         bool
	}{
		{"0.19.0", "", remote{system: here, version: "0.18.2"}, true},
		{"0.19.0", "0.20.0", remote{system: here, version: "0.19.0"}, false}, // it would get this one
		{"0.19.0", "", remote{system: here, version: "0.20.0"}, false},
		{"0.19.0", "", remote{}, true},
		{"0.19.0", "", remote{state: "unreachable", system: here, version: "0.18.2"}, false},
		{"0.19.0", "", remote{state: "unreachable", old: true}, true},
		{"0.19.0", "", remote{system: "plan9/arm", version: "0.18.2"}, true},
		{"0.19.0", "0.20.0", remote{system: "plan9/arm", version: "0.19.0"}, true},
		{"0.19.0", "", remote{system: "plan9/arm", version: update.Dev}, false},
		{update.Dev, "", remote{system: "plan9/arm", version: "0.18.2"}, false},
		{update.Dev, "", remote{system: here, version: "0.20.0"}, true},
		{update.Dev, "", remote{system: here, version: update.Dev, build: "5-1700000000"}, false},
		{update.Dev, "", remote{system: here, version: update.Dev, build: "6-1700000000"}, true},
	} {
		update.Version = c.here
		c.r.state = cmp.Or(c.r.state, "connected")

		if got := c.r.behind(c.latest); got != c.want {
			t.Errorf("%+v behind %s (newest %q) = %v", c.r, c.here, c.latest, got)
		}
	}
}

// TestBrings: a host gets this pando where both run one system, else the
// newest release known, and none is named while its system is not known.
func TestBrings(t *testing.T) {
	update.Version = "0.19.0"

	t.Cleanup(func() { update.Version = update.Dev })

	here := runtime.GOOS + "/" + runtime.GOARCH

	for _, c := range []struct{ system, latest, want string }{
		{here, "0.20.0", "0.19.0"},
		{"plan9/arm", "0.20.0", "0.20.0"},
		{"plan9/arm", "0.18.0", "0.19.0"},
		{"plan9/arm", "", "0.19.0"},
		{"", "0.20.0", ""},
	} {
		if got := (&remote{system: c.system}).brings(c.latest); got != c.want {
			t.Errorf("%q brings %q with %q the latest, want %q", c.system, got, c.latest, c.want)
		}
	}
}

// TestProjectHost: a project not on the host yet is made there from the
// branch its checkout has out, and found there the next time.
func TestProjectHost(t *testing.T) {
	a, _, sockB, homeB := twoMachines(t)
	home := os.Getenv("HOME")

	proj := filepath.Join(home, "src", "p")
	mustWrite(t, filepath.Join(proj, "README"), "one\n")
	mustGit(t, proj, "init", "-q", "-b", "trunk")
	mustGit(t, proj, "add", ".")
	mustGit(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "one")

	there := filepath.Join(homeB, "src", "p")

	// A repository made there that refuses every push: what fills it fails,
	// and what was made for it goes again.
	refuse := t.TempDir()
	mustWrite(t, filepath.Join(refuse, "hooks", "pre-receive"), "#!/bin/sh\nexit 1\n")
	_ = os.Chmod(filepath.Join(refuse, "hooks", "pre-receive"), 0o755)
	t.Setenv("GIT_TEMPLATE_DIR", refuse)

	if err := proto.Call("project.host", proto.ProjectHostParams{Path: proj, Host: "box"}, nil); err == nil {
		t.Fatal("project.host into a repository that refuses the push")
	}

	if _, err := os.Stat(there); !os.IsNotExist(err) {
		t.Fatalf("a failed project.host left %s: %v", there, err)
	}

	t.Setenv("GIT_TEMPLATE_DIR", t.TempDir())

	mustWrite(t, filepath.Join(proj, "sub", "x"), "x\n")

	for _, from := range []string{proj, filepath.Join(proj, "sub")} { // the project's own checkout from a folder in it too
		var got string
		call(t, "project.host", proto.ProjectHostParams{Path: from, Host: "box"}, &got)

		if got != "box:"+there {
			t.Fatalf("project.host = %q, want box:%s", got, there)
		}
	}

	if got := mustRead(t, filepath.Join(there, "README")); got != "one\n" {
		t.Fatalf("README there reads %q", got)
	}

	if out, err := exec.Command("git", "-C", there, "symbolic-ref", "--short", "HEAD").Output(); err != nil || strings.TrimSpace(string(out)) != "trunk" {
		t.Fatalf("the branch there: %q %v", out, err)
	}

	// From one host to another bring has no way: this machine's git goes
	// between the two ends.
	a.mu.Lock()
	a.state.Settings.Hosts = []string{"box", "box2"}
	a.mu.Unlock()
	a.syncHosts()

	waitFor(t, "box2 to be reached", func() bool {
		var hs []proto.Host
		call(t, "host.list", nil, &hs)

		return len(hs) == 2 && hs[1].State == "connected"
	})

	if err := proto.Call("project.host", proto.ProjectHostParams{Path: "box:" + there, Host: "box2"}, nil); err == nil || !strings.Contains(err.Error(), "make it here first") {
		t.Fatalf("project.host from box to box2: %v", err)
	}

	var back string
	call(t, "project.host", proto.ProjectHostParams{Path: "box:" + there, Host: ""}, &back)

	if back != proj {
		t.Fatalf("project.host back = %q, want %s", back, proj)
	}

	// The same origin anywhere there is the project: nothing is made for it.
	q, elsewhere := filepath.Join(home, "src", "q"), filepath.Join(homeB, "work", "q-checkout")
	for _, dir := range []string{q, elsewhere} {
		mustWrite(t, filepath.Join(dir, "README"), "q\n")
		mustGit(t, dir, "init", "-q", "-b", "main")
		mustGit(t, dir, "remote", "add", "origin", "https://example.com/q.git")
		mustGit(t, dir, "add", ".")
		mustGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "q")
	}

	if err := proto.CallAt(sockB, "project.add", map[string]string{"path": elsewhere}, nil); err != nil {
		t.Fatal(err)
	}

	var found string
	call(t, "project.host", proto.ProjectHostParams{Path: q, Host: "box"}, &found)

	if _, err := os.Stat(filepath.Join(homeB, "src", "q")); found != "box:"+elsewhere || !os.IsNotExist(err) {
		t.Fatalf("project.host = %q, a copy made: %v", found, err)
	}
}

// pathLink is localLink with a PATH of each host's own, which says what
// pando it has.
type pathLink struct {
	localLink
	path map[string]string
}

func (l pathLink) shell(host, script string, args ...string) *exec.Cmd {
	cmd := l.localLink.shell(host, script, args...)
	cmd.Env = append(os.Environ(), "PATH="+l.path[host])

	return cmd
}

// TestHostFind: a machine both know is one row, with ssh's address and
// Tailscale's word on whether it is up; hosts' own are left out. Each one
// up says which pando it has, one that does not answer at once nothing, and
// none is asked when names are enough.
func TestHostFind(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	mustWrite(t, filepath.Join(home, ".ssh", "config"), "Host build box bare slow git\n  HostName build.lan\n  User me\n")
	mustWrite(t, filepath.Join(bin, "tailscale"), `#!/bin/sh
echo '{"Peer":{"a":{"DNSName":"build.ts.net.","OS":"linux","Online":false},"b":{"DNSName":"nas.ts.net.","OS":"linux","Online":true}}}'
`)

	nas, slow, bare, git := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	mustWrite(t, filepath.Join(nas, "pando"), "#!/bin/sh\necho pando 1.2.3\n")
	mustWrite(t, filepath.Join(slow, "pando"), "#!/bin/sh\nexec sleep 30\n")
	mustWrite(t, filepath.Join(git, "pando"), "#!/bin/sh\necho shell access is disabled\n")

	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip(err)
	}

	if err := os.Symlink(sleep, filepath.Join(slow, "sleep")); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{nas, slow, bare, git} {
		mustScript(t, filepath.Join(dir, "uname"), "#!/bin/sh\necho Linux aarch64\n")
	}

	for _, p := range []string{filepath.Join(bin, "tailscale"), filepath.Join(nas, "pando"), filepath.Join(slow, "pando"), filepath.Join(git, "pando")} {
		if err := os.Chmod(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	d := start(t)()
	t.Cleanup(d.Close)

	d.mu.Lock()
	d.state.Settings.Hosts = []string{"box"}
	d.mu.Unlock()

	d.link = pathLink{path: map[string]string{"nas": nas, "slow": slow, "bare": bare, "build": nas, "git": git}}
	findWait = time.Second

	t.Cleanup(func() { findWait = 3 * time.Second })

	var got []proto.HostCandidate

	began := time.Now()

	call(t, "host.find", nil, &got)

	if took := time.Since(began); took > 2*time.Second {
		t.Fatalf("host.find took %v", took)
	}

	want := []proto.HostCandidate{
		{Name: "bare", Addr: "me@build.lan", From: "ssh config", System: "linux/arm64", Version: proto.NoVersion},
		{Name: "build", Addr: "me@build.lan", From: "ssh config · Tailscale", Offline: true},
		{Name: "git", Addr: "me@build.lan", From: "ssh config"},
		{Name: "nas", Addr: "nas.ts.net", From: "Tailscale", System: "linux/arm64", Version: "1.2.3"},
		{Name: "slow", Addr: "me@build.lan", From: "ssh config"},
	}

	if !slices.Equal(got, want) {
		t.Fatalf("host.find:\n got %+v\nwant %+v", got, want)
	}

	for i := range want {
		want[i].System, want[i].Version = "", ""
	}

	got = nil // or what this answer leaves out would stay as it was

	call(t, "host.find", proto.HostFindParams{Names: true}, &got)

	if !slices.Equal(got, want) {
		t.Fatalf("host.find names:\n got %+v\nwant %+v", got, want)
	}
}

// TestHostFiles: fs.list and fs.read on a host's path are answered by the
// host's daemon, from its disk.
func TestHostFiles(t *testing.T) {
	_, _, _, homeB := twoMachines(t)

	mustWrite(t, filepath.Join(homeB, "w", "src", "main.go"), "package main\n")
	mustWrite(t, filepath.Join(homeB, "w", "README"), "hi\n")

	var ents []proto.DirEntry
	call(t, "fs.list", map[string]string{"path": "box:" + filepath.Join(homeB, "w")}, &ents)

	if len(ents) != 2 || ents[0].Name != "README" || ents[0].Size != 3 || ents[0].Mod.IsZero() || ents[1].Name != "src" || !ents[1].Dir {
		t.Fatalf("fs.list = %+v", ents)
	}

	readme := "box:" + filepath.Join(homeB, "w", "README")

	var f proto.File
	call(t, "fs.read", map[string]string{"path": readme}, &f)

	if string(f.Data) != "hi\n" || f.Mod.IsZero() {
		t.Fatalf("fs.read = %q at %v", f.Data, f.Mod)
	}

	large := filepath.Join(homeB, "w", "large.bin")
	mustWrite(t, large, strings.Repeat("x", 3<<20))

	var head proto.File
	call(t, "fs.read", map[string]string{"path": "box:" + large}, &head)

	if len(head.Data) != maxRead || head.Size != 3<<20 {
		t.Fatalf("fs.read of 3 MB = %d bytes of %d", len(head.Data), head.Size)
	}

	var saved proto.File
	call(t, "fs.write", proto.File{Path: readme, Data: []byte("there\n"), Mod: f.Mod}, &saved)

	if got := mustRead(t, filepath.Join(homeB, "w", "README")); got != "there\n" {
		t.Fatalf("README after fs.write: %q", got)
	}

	// Written since it was read: the write is refused.
	if err := proto.Call("fs.write", proto.File{Path: readme, Data: []byte("stale\n"), Mod: f.Mod.Add(-time.Second)}, nil); err == nil || !strings.Contains(err.Error(), proto.ErrChanged) {
		t.Fatalf("a stale fs.write: %v", err)
	}

	moved := "box:" + filepath.Join(homeB, "w", "src", "app.go")
	call(t, "fs.change", proto.FileChange{Op: "rename", Path: "box:" + filepath.Join(homeB, "w", "src", "main.go"), To: moved}, nil)

	var there bool
	call(t, "fs.change", proto.FileChange{Op: "exists", Path: moved}, &there)

	if !there {
		t.Fatal("fs.change rename left no app.go")
	}

	// A host no longer followed: no file of its path is made here.
	gone := "gone:" + filepath.Join(homeB, "w", "x")
	if err := proto.Call("fs.write", proto.File{Path: gone, Data: []byte("x")}, nil); err == nil {
		t.Fatalf("fs.write to %s went through", gone)
	}
}

// TestWorkspaceOrigin: each worktree carries its project's origin, one
// followed on a host too, a project with none or no repository nothing.
func TestWorkspaceOrigin(t *testing.T) {
	cloned, plain := t.TempDir(), t.TempDir()
	mustGit(t, cloned, "init", "-q")
	mustGit(t, cloned, "remote", "add", "origin", "git@example.com:q/q.git")

	wss := workspaces([]string{plain, cloned}, nil)
	if len(wss) != 2 || wss[0].Origin != "" || wss[1].Origin != "example.com/q/q" {
		t.Fatalf("workspaces %+v", wss)
	}

	d := &Daemon{hostOrder: []string{"box"}, hosts: map[string]*remote{"box": {name: "box", wss: wss}}}
	if there := d.remoteWorkspaces(); len(there) != 2 || there[1].Origin != "example.com/q/q" {
		t.Fatalf("box's workspaces %+v", there)
	}
}
