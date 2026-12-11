package proto

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Host is a machine in hosts, as host.list reports it.
type Host struct {
	Name  string `json:"name"`
	State string `json:"state"`           // connecting | connected | unreachable
	Error string `json:"error,omitempty"` // why it is unreachable: ssh's or its pando's last word
	Home  string `json:"home,omitempty"`  // its home directory, which its paths are mapped through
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
