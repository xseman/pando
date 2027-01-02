package proto

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// DirEntry is a file or folder fs.list finds.
type DirEntry struct {
	Name string    `json:"name"`
	Dir  bool      `json:"dir,omitempty"`
	Mod  time.Time `json:"mod"` // what an editor of the file reloads by
	Size int64     `json:"size,omitempty"`
}

// File is fs.read's answer and fs.write's params: a file's text and when
// it was written. Written with Mod set, a file written since fails. Size is
// fs.read's: the whole file's, of which Data may be only the head.
type File struct {
	Path string    `json:"path,omitempty"`
	Data []byte    `json:"data"`
	Mod  time.Time `json:"mod"`
	Size int64     `json:"size,omitempty"`
}

// FileChange is fs.change's params: Op is mkdir, create (a new empty file),
// rename (to To), remove or exists.
type FileChange struct {
	Op   string `json:"op"`
	Path string `json:"path"`
	To   string `json:"to,omitempty"`
}

// ErrChanged is fs.write's refusal of a file written since it was read.
const ErrChanged = "the file changed on disk"

// ErrUnknownSession starts what a call about a session answers when there is
// none, one that ended among them.
const ErrUnknownSession = "unknown session"

// ErrHasSessions starts the refusal to remove a worktree or a project that
// sessions are in, when nothing else keeps it.
const ErrHasSessions = "kill the sessions in"

// ErrInputFull is session.input's refusal of keys the session has no room
// for: its program reads none. None of them was sent.
const ErrInputFull = "nothing was sent: too much input already waits for the session's program to read"

// Host is a machine in hosts, as host.list reports it.
type Host struct {
	Name    string `json:"name"`
	State   string `json:"state"`             // connecting | connected | unreachable
	Error   string `json:"error,omitempty"`   // why it is unreachable: ssh's or its pando's last word
	Old     bool   `json:"old,omitempty"`     // its pando is too old to follow: host.update brings it up to this one
	Home    string `json:"home,omitempty"`    // its home directory, which its paths are mapped through
	System  string `json:"system,omitempty"`  // GOOS/GOARCH of its pando, "" for one older than the field
	Version string `json:"version,omitempty"` // its pando's release, dev for a build of its own
	Behind  bool   `json:"behind,omitempty"`  // host.update has a newer pando for it, Old among them
	Brings  string `json:"brings,omitempty"`  // the version host.update puts there, dev for a build of its own, "" while not known

	// Accounts are its agents' sign-ins, as its usage.get last listed them:
	// the profiles a session there can move to.
	Accounts []Account `json:"accounts,omitempty"`

	// MicErr is why it does not hear this machine's microphone, which the
	// setting gives it.
	MicErr string `json:"mic_error,omitempty"`
}

// Load is how busy a machine is, as host.load measured it just now.
type Load struct {
	CPU       float64  `json:"cpu"`           // percent of all its cores
	GPU       *float64 `json:"gpu,omitempty"` // percent of its busiest GPU, nil when none says
	MemUsed   uint64   `json:"mem_used"`      // bytes no program could get
	MemTotal  uint64   `json:"mem_total"`
	DiskFree  uint64   `json:"disk_free"` // of the disk its home directory is on
	DiskTotal uint64   `json:"disk_total"`
}

// HostAddParams is host.add: Name joins hosts once ssh reaches it without
// asking and pando is there. Install puts pando in its ~/.local/bin first
// when none is: this one copied there if both run the same system, else
// this release, by install.sh there.
type HostAddParams struct {
	Name    string `json:"name"`
	Install bool   `json:"install,omitempty"`
}

// NoPando is the error host.add answers when the machine has no pando:
// Install would put one there.
const NoPando = "pando is not installed there"

// HostFindParams is host.find. With Names no machine is asked over ssh: each
// comes at once, without its System and Version.
type HostFindParams struct {
	Names bool `json:"names,omitempty"`
}

// HostCandidate is a machine host.find found that hosts does not name yet:
// a Tailscale peer or a Host of ~/.ssh/config. Addr is how ssh reaches it.
type HostCandidate struct {
	Name    string `json:"name"`
	Addr    string `json:"addr,omitempty"`
	From    string `json:"from"`              // "Tailscale", "ssh config" or both
	Offline bool   `json:"offline,omitempty"` // Tailscale says it is off
	System  string `json:"system,omitempty"`  // GOOS/GOARCH by its uname -sm, "" when ssh did not reach it at once
	Version string `json:"version,omitempty"` // its pando's release, dev for a build of its own, NoVersion for none; "" as System
}

// NoVersion is a HostCandidate's Version when the machine has no pando.
const NoVersion = "none"

// ProjectHostParams is project.host: the project at Path, a checkout on
// this machine or HOST:/path, on Host ("" for this machine) at the same
// place under its home, made there from its checkout's branch when it is
// not there yet. It answers with that project's path as listed here.
type ProjectHostParams struct {
	Path string `json:"path"`
	Host string `json:"host"`
}

// SessionHostParams is session.host: session ID moves to Host, "" for this
// machine, with its worktree's state and its agent's conversation. Copy
// leaves it running and starts a copy there, on a branch of its own with a
// fork of the conversation.
//
// Check moves nothing: it answers with the HostCheck of the move instead.
type SessionHostParams struct {
	ID    string `json:"id"`
	Host  string `json:"host"`
	Copy  bool   `json:"copy,omitempty"`
	Check bool   `json:"check,omitempty"`
}

// HostCheck is what a move or copy would meet, found before anything stops
// or moves: Blocks refuse it, Warns are what the user agrees to.
type HostCheck struct {
	Blocks []string `json:"blocks,omitempty"`
	Warns  []string `json:"warns,omitempty"`
}

// SplitHost splits a session id or a path another machine has, "host:id" or
// "host:/path" as scp writes them, into the host and what follows; host is
// "" for one of this machine's. A Windows drive (C:) is no host, nor a
// name that reads "fix: the bug".
func SplitHost(s string) (host, rest string) {
	h, r, ok := strings.Cut(s, ":")
	if !ok || len(h) < 2 || r == "" || r[0] == ' ' || strings.ContainsFunc(h, func(c rune) bool {
		return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune(".-_@", c)
	}) {
		return "", s
	}

	return h, r
}

// OnHost is rest on host, as SplitHost reads it; rest itself for "".
func OnHost(host, rest string) string {
	if host == "" || rest == "" {
		return rest
	}

	return host + ":" + rest
}

// HostSocket is where this machine's daemon forwards host's daemon socket.
func HostSocket(host string) string { return filepath.Join(Dir(), "hosts", hostFile(host)+".sock") }

// HostControl is the ssh connection this machine's daemon keeps open to
// host, which every ssh to it from this machine's pando shares.
func HostControl(host string) string { return filepath.Join(Dir(), "hosts", hostFile(host)+".ctl") }

func hostFile(host string) string {
	return strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' {
			return c
		}

		return '_'
	}, host)
}

// SSH runs script, a line for the remote shell, on host without asking
// anything: a host that wants a password or a new key confirmed fails at
// once with ssh's message. It goes through the daemon's connection to host
// when there is one, else connects anew. script is sh's, whatever the login
// shell there (fish takes no PATH=…). A command over ssh gets no login
// shell's PATH: install.sh's directory is added.
func SSH(host, script string) *exec.Cmd {
	args := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10"}
	if runtime.GOOS != "windows" { // Windows' OpenSSH has no connection sharing
		args = append(args, "-o", "ControlMaster=no", "-o", "ControlPath="+HostControl(host))
	}

	return exec.Command("ssh", append(args, host, "sh -c "+Quote(`PATH="$PATH:$HOME/.local/bin"; `+script))...)
}

// Quote quotes each of args for a POSIX shell, and for fish, a login shell
// an ssh command meets, and joins them with spaces. A quote in one leaves
// for a double-quoted one: fish reads \' inside single quotes as an
// escape, so the usual '\” would not survive being quoted again.
func Quote(args ...string) string {
	q := make([]string, len(args))
	for i, a := range args {
		q[i] = "'" + strings.ReplaceAll(a, "'", `'"'"'`) + "'"
	}

	return strings.Join(q, " ")
}
