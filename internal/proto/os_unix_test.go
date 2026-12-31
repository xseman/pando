//go:build unix

package proto

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestDaemonArgvScope runs a stand-in daemon the way EnsureDaemon does and
// asks systemd what its scope does once the kernel kills a process in it.
func TestDaemonArgvScope(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "pando")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nsystemctl --user show -p OOMPolicy --value \"$(basename \"$(cut -d: -f3 /proc/self/cgroup)\")\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	argv := daemonArgv(exe)
	if argv[0] != "systemd-run" {
		t.Skip("no systemd user manager")
	}

	out, err := exec.Command(argv[0], argv[1:]...).Output()
	if err != nil {
		t.Fatalf("%s: %v", strings.Join(argv, " "), err)
	}

	if got := strings.TrimSpace(string(out)); got != "continue" {
		t.Errorf("OOMPolicy = %q, want continue", got)
	}
}

// TestDaemonArgvNoBus starts the daemon as before where systemd-run cannot
// reach a user manager.
func TestDaemonArgvNoBus(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")

	if got, want := daemonArgv("/x/pando"), []string{"/x/pando", "serve"}; !slices.Equal(got, want) {
		t.Errorf("daemonArgv = %q, want %q", got, want)
	}
}

// TestForeignDir: anyone can make /tmp/pando-<uid> first and answer there, so
// a client talks to no daemon in one that is not the user's own. A link stands
// for another user's directory, which a test cannot make.
func TestForeignDir(t *testing.T) {
	temp := useTempDir(t)
	planted := t.TempDir()

	if err := os.Symlink(planted, temp); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("unix", filepath.Join(planted, "pando.sock"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = ln.Close() }()

	go func() { // answers the ping, once
		if c, err := ln.Accept(); err == nil {
			_, _ = c.Write([]byte("{\"result\":{}}\n"))
			_ = c.Close()
		}
	}()

	if err := EnsureDaemon(); err == nil || !strings.Contains(err.Error(), "PANDO_RUNTIME_DIR") {
		t.Errorf("the daemon in it was trusted: %v", err)
	}

	t.Setenv("PANDO_INSTANCE", "work")

	if err := MakeDir(); err == nil {
		t.Error("an instance's directory was made in it")
	}
}

// TestDeadDir: a link to nothing that took the name says the same.
func TestDeadDir(t *testing.T) {
	if err := os.Symlink(filepath.Join(t.TempDir(), "gone"), useTempDir(t)); err != nil {
		t.Fatal(err)
	}

	if err := MakeDir(); err == nil || !strings.Contains(err.Error(), "PANDO_RUNTIME_DIR") {
		t.Errorf("no way out of it: %v", err)
	}
}

// TestOwnDir closes a runtime directory under /tmp that was left open.
func TestOwnDir(t *testing.T) {
	temp := useTempDir(t)

	if err := os.Mkdir(temp, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PANDO_INSTANCE", "work")

	if err := MakeDir(); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{temp, Dir()} {
		if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
			t.Errorf("%s: %v %v, want it closed to others", dir, st, err)
		}
	}

	if st, err := os.Stat("/"); err != nil || owned(st) != (os.Getuid() == 0) {
		t.Errorf("/ is root's: %v", err)
	}
}

// useTempDir leaves the test no runtime directory but the one under a temp
// directory of its own, which it returns, not made yet.
func useTempDir(t *testing.T) string {
	t.Helper()

	was := runUser
	runUser = t.TempDir()

	t.Cleanup(func() { runUser = was })

	t.Setenv("PANDO_RUNTIME_DIR", "")
	t.Setenv("PANDO_INSTANCE", "")
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("TMPDIR", t.TempDir())

	return tempDir()
}
