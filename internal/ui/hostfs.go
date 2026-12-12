package ui

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// What the Explorer does to files: on this disk, or a host's through its
// pando (fs.change) for a host's path, box:/path.

// filesSize is paths' bytes together, and what to call them.
func filesSize(paths []string) (int64, string) {
	var total int64

	for _, p := range paths {
		if fi, err := os.Stat(p); err == nil {
			total += fi.Size()
		}
	}

	what := filepath.Base(paths[0])
	if len(paths) > 1 {
		what = plural(len(paths), "file")
	}

	return total, what
}

// overLimit says a drop to a host is over limit megabytes, the files
// together: a video would hold it up for minutes. 0 is no limit.
func overLimit(limit int, paths []string) error {
	total, what := filesSize(paths)
	if limit <= 0 || total <= int64(limit)<<20 {
		return nil
	}

	return fmt.Errorf("%s is %.1f MB, over the %d MB upload limit", what, float64(total)/(1<<20), limit)
}

// upload is a drop on its way to a host, in the status bar until it is
// there: what goes, how much of it has, and how to stop it.
type upload struct {
	what, host string
	total      int64
	sent       atomic.Int64
	cancel     context.CancelFunc
	cancelled  bool
}

// stop cancels up, which its end then says.
func (up *upload) stop() {
	up.cancelled = true
	up.cancel()
}

// sendMsg is a drop to send to host once it is asked, when over the limit.
type sendMsg struct {
	host  string
	paths []string
	start func(*Model) tea.Cmd
}

// uploadedMsg ends up: msg is what its work answered.
type uploadedMsg struct {
	up  *upload
	msg tea.Msg
}

// uploadTickMsg redraws an upload's progress.
type uploadTickMsg struct{}

func uploadTick() tea.Cmd {
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg { return uploadTickMsg{} })
}

// askSend runs start, a drop's upload to host, once paths are in
// upload_limit, else once asked: a big one may be meant.
func (m *Model) askSend(host string, paths []string, start func(*Model) tea.Cmd) tea.Cmd {
	if m.up != nil { // one at a time: the status bar shows and cancels one
		return flash(m.up.what+" is on its way to "+m.up.host+": drop again once it is there", true)
	}

	err := overLimit(m.st.Settings.Upload, paths)
	if err == nil {
		return start(m)
	}

	m.modal = newDialog("Send to "+host+"? "+err.Error(), item{label: "Send anyway", run: start}, cancelItem())

	return nil
}

// send runs work, which sends paths to host, shown in the status bar until
// it answers; ✕ there cancels it through ctx.
func (m *Model) send(host string, paths []string, work func(ctx context.Context, sent *atomic.Int64) tea.Msg) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	total, what := filesSize(paths)
	up := &upload{what: what, host: host, total: total, cancel: cancel}
	m.up = up

	return tea.Batch(uploadTick(), func() tea.Msg {
		defer cancel()

		return uploadedMsg{up: up, msg: work(ctx, &up.sent)}
	})
}

// counted counts what is read through it.
type counted struct {
	r io.Reader
	n *atomic.Int64
}

func (c counted) Read(p []byte) (int, error) {
	k, err := c.r.Read(p)
	c.n.Add(int64(k))

	return k, err
}

// sendFiles copies this machine's files into dir on host: one tar stream
// through its ssh connection, not a call per file through its pando; sent
// counts its bytes. Cancelled, what it began there is removed.
func sendFiles(ctx context.Context, host, dir string, paths []string, sent *atomic.Int64) error {
	args := []string{"-cf", "-"}
	for _, p := range paths {
		args = append(args, "-C", filepath.Dir(p), "./"+filepath.Base(p)) // a name like -x is no option
	}

	pack := exec.CommandContext(ctx, "tar", args...)
	unpack := proto.SSH(host, "mkdir -p "+proto.Quote(dir)+" && tar -xf - -C "+proto.Quote(dir))

	out, err := pack.StdoutPipe()
	if err != nil {
		return err
	}

	unpack.Stdin = counted{out, sent}

	var stderr strings.Builder

	unpack.Stderr = &stderr

	if err := pack.Start(); err != nil {
		return err
	}

	if err := unpack.Start(); err != nil {
		_ = pack.Process.Kill()
		_ = pack.Wait()

		return err
	}

	stop := context.AfterFunc(ctx, func() { _ = unpack.Process.Kill() })
	done := unpack.Wait()

	stop()

	_ = out.Close() // tar writing to an ssh that ended gets EPIPE, not a full pipe forever

	err = errors.Join(done, pack.Wait())

	switch {
	case ctx.Err() != nil:
		names := make([]string, len(paths))
		for i, p := range paths {
			names[i] = dir + "/" + filepath.Base(p)
		}

		if rm := proto.SSH(host, "rm -rf -- "+proto.Quote(names...)); rm.Start() == nil {
			go func() { _ = rm.Wait() }() // a host that hung the send may hang this too
		}

		return ctx.Err()

	case err != nil:
		return errors.New(cmp.Or(strings.TrimSpace(stderr.String()), err.Error()))
	}

	return nil
}

// onHost reports a host's path, box:/path, which no tool here reads.
func onHost(path string) bool {
	host, _ := proto.SplitHost(path)

	return host != ""
}

// hostErr says to update a host's pando that has no fs methods yet.
func hostErr(path string, err error) error {
	host, _ := proto.SplitHost(path)
	if host != "" && err != nil && strings.Contains(err.Error(), "unknown method") {
		return &oldHostError{host}
	}

	return err
}

// oldHostError is a host whose pando cannot do what was asked of it.
type oldHostError struct{ host string }

func (e *oldHostError) Error() string {
	return e.host + "'s pando is older than this one: Update pando on its Machines page"
}

// callHost is a call to path's host from the UI loop, given up after
// hostWait: a host the network lost would hold the frame until ssh notices,
// close to a minute. An answer after that is not read; a write it made
// shows at the next save as changed on disk.
func callHost(path, method string, params, out any) error {
	var raw json.RawMessage

	done := make(chan error, 1)

	go func() { done <- proto.Call(method, params, &raw) }()

	select {
	case err := <-done:
		if err != nil {
			return hostErr(path, err)
		}

		if out == nil || len(raw) == 0 {
			return nil
		}

		return json.Unmarshal(raw, out)

	case <-time.After(hostWait):
		host, _ := proto.SplitHost(path)

		return fmt.Errorf("%s is not answering", host)
	}
}

// changeThere is fs.change op on a host's path; ok is false for this machine's.
func changeThere(op, path, to string) (exists, ok bool, err error) {
	if host, _ := proto.SplitHost(path); host == "" {
		return false, false, nil
	}

	err = callHost(path, "fs.change", proto.FileChange{Op: op, Path: path, To: to}, &exists)

	return exists, true, err
}

// mkdirAll is os.MkdirAll for this machine's path or a host's.
func mkdirAll(path string) error {
	if _, there, err := changeThere("mkdir", path, ""); there {
		return err
	}

	return os.MkdirAll(path, 0o755)
}

// createFile makes an empty file and its folder, failing on one there.
func createFile(path string) error {
	if _, there, err := changeThere("create", path, ""); there {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	return f.Close()
}

// rename is os.Rename for this machine's path or a host's.
func rename(from, to string) error {
	if _, there, err := changeThere("rename", from, to); there {
		return err
	}

	return os.Rename(from, to)
}

// removeAll is os.RemoveAll for this machine's path or a host's.
func removeAll(path string) error {
	if _, there, err := changeThere("remove", path, ""); there {
		return err
	}

	return os.RemoveAll(path)
}

// exists reports a file or folder at path, a link itself. A host that
// cannot say is an error, not a no: a drop or rename would then go over
// what is there.
func exists(path string) (bool, error) {
	if ok, there, err := changeThere("exists", path, ""); there {
		return ok, err
	}

	_, err := os.Lstat(path)

	return err == nil, nil
}
