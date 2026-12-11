package daemon

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/xseman/pando/internal/proto"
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

// TestProjectHost: a project not on the host yet is made there from the
// branch its checkout has out, and found there the next time.
func TestProjectHost(t *testing.T) {
	a, _, _, homeB := twoMachines(t)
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
}

// TestHostFind: a machine both know is one row, with ssh's address and
// Tailscale's word on whether it is up; hosts' own are left out.
func TestHostFind(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	mustWrite(t, filepath.Join(home, ".ssh", "config"), "Host build box\n  HostName build.lan\n  User me\n")
	mustWrite(t, filepath.Join(bin, "tailscale"), `#!/bin/sh
echo '{"Peer":{"a":{"DNSName":"build.ts.net.","OS":"linux","Online":false},"b":{"DNSName":"nas.ts.net.","OS":"linux","Online":true}}}'
`)

	if err := os.Chmod(filepath.Join(bin, "tailscale"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	d := start(t)()
	t.Cleanup(d.Close)

	d.mu.Lock()
	d.state.Settings.Hosts = []string{"box"}
	d.mu.Unlock()

	var got []proto.HostCandidate
	call(t, "host.find", nil, &got)

	want := []proto.HostCandidate{
		{Name: "build", Addr: "me@build.lan", From: "ssh config · Tailscale", Offline: true},
		{Name: "nas", Addr: "nas.ts.net", From: "Tailscale"},
	}

	if !slices.Equal(got, want) {
		t.Fatalf("host.find:\n got %+v\nwant %+v", got, want)
	}
}
