package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/xseman/pando/internal/proto"
)

// TestDraftsAtOnce: a draft forgotten while two TUIs write another one takes
// nothing from it, neither its folder nor the file it is written through.
func TestDraftsAtOnce(t *testing.T) {
	d := start(t)()

	for i := range 100 {
		ws := "/ws/" + strconv.Itoa(i) // a folder of its own, for the last draft forgotten takes it away

		gone, kept := proto.Draft{WS: ws, Name: "Untitled-1", Text: "x"}, proto.Draft{WS: ws, Name: "Untitled-2", Text: "y"}
		if err := d.setDraft(gone); err != nil {
			t.Fatal(err)
		}

		gone.Text = ""

		var wg sync.WaitGroup

		for _, dr := range []proto.Draft{gone, kept, kept} {
			wg.Go(func() {
				if err := d.setDraft(dr); err != nil {
					t.Errorf("round %d, %s: %v", i, dr.Name, err)
				}
			})
		}

		wg.Wait()

		if got, err := d.listDrafts(ws); err != nil || len(got) != 1 || got[0].Text != kept.Text {
			t.Fatalf("round %d: the drafts are %+v, %v", i, got, err)
		}
	}
}

func TestDrafts(t *testing.T) {
	boot := start(t)
	boot()

	ws := t.TempDir()
	file := filepath.Join(ws, "a.go")

	list := func() []proto.Draft {
		t.Helper()

		var out []proto.Draft
		if err := proto.Call("draft.list", map[string]string{"ws": ws}, &out); err != nil {
			t.Fatal(err)
		}

		return out
	}
	if got := list(); len(got) != 0 {
		t.Fatalf("a workspace with no drafts = %+v", got)
	}

	// A file's unsaved text and an untitled buffer are separate drafts.
	set := func(d proto.Draft) {
		t.Helper()

		if err := proto.Call("draft.set", d, nil); err != nil {
			t.Fatal(err)
		}
	}
	set(proto.Draft{WS: ws, Path: file, Text: "package a // wip\n"})
	set(proto.Draft{WS: ws, Name: "Untitled-1", Text: "notes\n"})

	byKey := func(ds []proto.Draft) map[string]string {
		out := map[string]string{}
		for _, d := range ds {
			out[d.Key()] = d.Text
		}

		return out
	}
	if got := byKey(list()); len(got) != 2 || got[file] != "package a // wip\n" || got["untitled:Untitled-1"] != "notes\n" {
		t.Fatalf("drafts = %v", got)
	}

	// Rewriting one leaves the other alone.
	set(proto.Draft{WS: ws, Name: "Untitled-1", Text: "notes, more\n"})

	if got := byKey(list()); len(got) != 2 || got["untitled:Untitled-1"] != "notes, more\n" {
		t.Fatalf("rewritten = %v", got)
	}

	// They survive a daemon that starts again: that is the whole point.
	boot()

	if got := byKey(list()); len(got) != 2 || got[file] != "package a // wip\n" {
		t.Fatalf("after restart = %v", got)
	}

	// An empty text forgets the draft, as it does for commit drafts.
	set(proto.Draft{WS: ws, Path: file})

	if got := byKey(list()); len(got) != 1 || got["untitled:Untitled-1"] == "" {
		t.Fatalf("after forgetting one = %v", got)
	}

	set(proto.Draft{WS: ws, Name: "Untitled-1"})

	if got := list(); len(got) != 0 {
		t.Fatalf("after forgetting both = %+v", got)
	}

	// Another workspace has its own drafts.
	other := t.TempDir()
	set(proto.Draft{WS: other, Name: "Untitled-1", Text: "elsewhere\n"})

	if got := list(); len(got) != 0 {
		t.Fatalf("drafts leaked between workspaces: %+v", got)
	}

	// A draft needs something to be keyed by.
	if err := proto.Call("draft.set", proto.Draft{WS: ws, Text: "x"}, nil); err == nil {
		t.Fatal("a draft with no path and no name is refused")
	}

	if err := proto.Call("draft.set", proto.Draft{Name: "Untitled-1", Text: "x"}, nil); err == nil {
		t.Fatal("a draft with no workspace is refused")
	}
}

// TestPrivateState: what is typed into an editor or set on a session is the
// user's alone, in files left world-readable by an older pando too.
func TestPrivateState(t *testing.T) {
	cfg, data, ws := t.TempDir(), t.TempDir(), t.TempDir()
	draft := proto.Draft{WS: ws, Path: filepath.Join(ws, ".env"), Text: "TOKEN=x\n"}

	private := func(paths ...string) {
		t.Helper()

		for _, path := range paths {
			if st, err := os.Stat(path); err != nil {
				t.Error(err)
			} else if st.Mode().Perm()&0o077 != 0 {
				t.Errorf("%s is %v, want it closed to others", path, st.Mode())
			}
		}
	}

	d, err := New(cfg, cfg, data)
	if err != nil {
		t.Fatal(err)
	}

	if err := errors.Join(d.setDraft(draft), d.save()); err != nil {
		t.Fatal(err)
	}

	drafts := filepath.Join(data, "drafts")
	private(drafts, filepath.Join(d.draftDir(ws), hash16(draft.Key())+".json"), d.statePath, d.cfgPath)

	if err := errors.Join(os.Chmod(drafts, 0o755), os.Chmod(d.statePath, 0o644)); err != nil {
		t.Fatal(err)
	}

	if _, err := New(cfg, cfg, data); err != nil {
		t.Fatal(err)
	}

	private(drafts, d.statePath)
}
