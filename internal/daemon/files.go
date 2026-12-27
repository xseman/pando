package daemon

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/xseman/pando/internal/proto"
)

// The fs methods are this machine's files for the Files view and the editor
// of another: a host's are reached through them, routed as box:/path.

// maxRead is as much of a file as fs.read gives: the editor's preview cap
// (ui's maxPreviewBytes, 1 MiB) and a byte past it, which tells a file cut
// short.
const maxRead = 1<<20 + 1

// listDir is fs.list: dir's files and folders, a link as what it points at.
func listDir(dir string) ([]proto.DirEntry, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	out := make([]proto.DirEntry, 0, len(ents))

	for _, ent := range ents {
		e := proto.DirEntry{Name: ent.Name(), Dir: ent.IsDir()}
		if fi, err := os.Stat(filepath.Join(dir, ent.Name())); err == nil { // a link as what it points to
			e.Dir, e.Mod, e.Size = fi.IsDir(), fi.ModTime(), fi.Size()
		}

		out = append(out, e)
	}

	return out, nil
}

// readHead is fs.read: file's first maxRead bytes, its size and when it was
// written.
func readHead(file string) (proto.File, error) {
	f, err := os.Open(file)
	if err != nil {
		return proto.File{}, err
	}
	defer func() { _ = f.Close() }()

	st, err := f.Stat()
	if err != nil {
		return proto.File{}, err
	}

	data, err := io.ReadAll(io.LimitReader(f, maxRead))

	return proto.File{Data: data, Mod: st.ModTime(), Size: st.Size()}, err
}

// writeOver is fs.write: f's data over its file, or a new one with its
// folder, refused when written since f.Mod; it answers the new time.
// shortcut: no temp file and rename, as the editor's own save: a torn write
// needs git to recover.
func writeOver(f proto.File) (proto.File, error) {
	mode := os.FileMode(0o644)

	st, err := os.Stat(f.Path)

	switch {
	case err == nil && !f.Mod.IsZero() && !st.ModTime().Equal(f.Mod):
		return proto.File{}, errors.New(proto.ErrChanged)
	case err == nil:
		mode = st.Mode().Perm()
	case !os.IsNotExist(err):
		return proto.File{}, err
	}

	if err := os.MkdirAll(filepath.Dir(f.Path), 0o755); err != nil {
		return proto.File{}, err
	}

	if err := os.WriteFile(f.Path, f.Data, mode); err != nil {
		return proto.File{}, err
	}

	if st, err = os.Stat(f.Path); err != nil {
		return proto.File{}, err
	}

	return proto.File{Mod: st.ModTime()}, nil
}

// changeFile is fs.change: what Files does to a file or folder.
// exists answers whether c.Path is there; the rest nothing.
func changeFile(c proto.FileChange) (bool, error) {
	switch c.Op {
	case "mkdir":
		return false, os.MkdirAll(c.Path, 0o755)

	case "create":
		if err := os.MkdirAll(filepath.Dir(c.Path), 0o755); err != nil {
			return false, err
		}

		f, err := os.OpenFile(c.Path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return false, err
		}

		return false, f.Close()

	case "rename":
		return false, os.Rename(c.Path, c.To)

	case "remove":
		return false, os.RemoveAll(c.Path)

	case "exists":
		_, err := os.Lstat(c.Path)

		return err == nil, nil
	}

	return false, fmt.Errorf("fs.change: no op %q", c.Op)
}
