//go:build unix

package daemon

import (
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// defaultShell is what a shell session opens unless told otherwise.
func defaultShell() string { return cmp.Or(os.Getenv("SHELL"), "/bin/sh") }

// fallbackShells are what a shell session falls back on when every shell it
// was set to fails.
var fallbackShells = []string{"bash", "/bin/sh"}

// execLine runs resume command line argv, written for a shell to read, as a
// session's own process: env takes the KEY=VALUE before the program.
func execLine(argv []string) []string {
	return []string{"/bin/sh", "-c", "exec env " + strings.Join(argv, " ")}
}

// shellWord is s as one word for bash, zsh and fish alike: bare when it is
// plain, else single-quoted, a quote inside closing and reopening the quotes.
func shellWord(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-./:@%+,~") == "" && s[0] != '~' {
		return s
	}

	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// suspendTimes are when a SIGCONT follows a ctrl+z: once the agent has had
// time to suspend itself, and again for one that read the key late (claude
// takes half a second while it starts). A program that did not suspend
// redraws at most.
var suspendTimes = []time.Duration{300 * time.Millisecond, 2 * time.Second}

// kill is kill(2): a negative pid is a process group.
var kill = syscall.Kill

// term is a session's pty, the master side of its process's terminal.
type term struct {
	*os.File
	cmd *exec.Cmd
}

func startTerm(cmd *exec.Cmd, cols, rows int) (*term, error) {
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		return nil, err
	}

	return &term{File: f, cmd: cmd}, nil
}

// signal sends sig to the session's process group.
func (t *term) signal(sig syscall.Signal) { _ = syscall.Kill(-t.cmd.Process.Pid, sig) }

// unsuspend continues the session's own process after a ctrl+z it took in
// front. Nothing stops it: it leads the terminal's session, its process group
// is orphaned, and the kernel drops SIGTSTP for one. An agent that suspends
// itself all the same (claude) then waits for a SIGCONT no shell is there to
// send. A job in front of a shell is the shell's.
func (s *session) unsuspend() {
	if s.fgGroup() != s.cmd.Process.Pid {
		return
	}

	for _, after := range suspendTimes {
		time.AfterFunc(after, func() {
			s.mu.Lock()
			exited := s.exited
			s.mu.Unlock()

			if !exited {
				s.pty.signal(syscall.SIGCONT)
			}
		})
	}
}

func (t *term) resize(cols, rows int) error {
	return pty.Setsize(t.File, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
}

// wait waits for the process to exit and returns its exit code, -1 when it
// did not exit by itself.
func (t *term) wait() int {
	err := t.cmd.Wait()

	code := t.cmd.ProcessState.ExitCode()
	if err != nil && code == 0 {
		code = -1
	}

	return code
}

// foreground is the program the session's terminal is running right now and
// the leader of its process group: the agent the user started in the shell,
// or the shell itself. The pid is 0 when the terminal is gone.
// ponytail: /proc and one ioctl, no process tree walk.
func (s *session) foreground() (int, string) {
	pgrp := s.fgGroup()
	if pgrp <= 0 {
		return 0, ""
	}

	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pgrp))
	if err != nil {
		return 0, ""
	}

	argv := strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")

	return pgrp, programOf(argv)
}

// fgGroup is the process group in front on the session's terminal, 0 when
// the terminal is gone.
func (s *session) fgGroup() int {
	// Through the raw conn, not Fd(): the reader may be closing the pty.
	rc, err := s.pty.SyscallConn()
	if err != nil {
		return 0
	}

	var pgrp int

	if cerr := rc.Control(func(fd uintptr) { pgrp, err = unix.IoctlGetInt(int(fd), unix.TIOCGPGRP) }); cerr != nil || err != nil {
		return 0
	}

	return pgrp
}

// cwd is the directory of the program in front, which the paths it prints
// are relative to; "" where /proc does not say.
func (s *session) cwd() string {
	if s.exited {
		return ""
	}

	pgrp := s.fgGroup()
	if pgrp <= 0 {
		return ""
	}

	dir, _ := os.Readlink(fmt.Sprintf("/proc/%d/cwd", pgrp)) // none: "", the worktree stands in

	return dir
}

// runtimes run a script whose name is the program the user means.
var runtimes = []string{"node", "bun", "deno", "python", "python3", "ruby", "perl", "sh", "bash"}

// programOf names the program an argv runs: node cli.js is "cli".
func programOf(argv []string) string {
	if len(argv) == 0 || argv[0] == "" {
		return ""
	}

	name := filepath.Base(argv[0])
	if len(argv) > 1 && slices.Contains(runtimes, name) && !strings.HasPrefix(argv[1], "-") {
		name = filepath.Base(argv[1])
	}

	return strings.TrimSuffix(name, filepath.Ext(name))
}
