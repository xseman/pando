package ui

import (
	"cmp"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// Untitled buffers and drafts, VS Code's New Untitled File and hot exit.
//
// An untitled editor is an ordinary file preview with no path: it types,
// undoes and saves like any other, and ⌃s asks where to put it. Whatever is
// unsaved — an untitled buffer, or edits to a file that exists — is kept by
// the daemon as a draft, so closing the TUI, or losing it, does not lose the
// text. A draft goes as soon as its editor is clean again.

type (
	draftsMsg     []proto.Draft
	draftsSentMsg struct {
		taken []*proto.Draft
		err   error // why the daemon did not take the rest
	}
	quitMsg struct{} // what the daemon keeps is sent
)

// untitledName is the lowest Untitled-N no tab shows, and after a # an id of
// its own: another TUI on the workspace has an Untitled-1 too, and the drafts
// of both are named by it. It is in the name for a daemon older than this TUI,
// which would drop a field it does not know.
func (m *Model) untitledName() string {
	shown := map[string]bool{}

	m.eachGroup(func() {
		for _, e := range m.editors {
			name, _ := e.label(m.ws)
			shown[name] = true
		}
	})

	for n := 1; ; n++ {
		if name := fmt.Sprintf("Untitled-%d", n); !shown[name] {
			return fmt.Sprintf("%s#%08x", name, rand.Uint32())
		}
	}
}

// newUntitled opens an empty editor to type into.
func (m *Model) newUntitled() tea.Cmd {
	m.focus = onMain
	return m.setPreview(preview{kind: pvFile, name: m.untitledName()})
}

// draftOf is the wire draft for an editor, with an empty text — the value
// that forgets it — when there is nothing unsaved.
func (p *preview) draftOf(ws string) proto.Draft {
	d := proto.Draft{WS: ws, Path: p.path, Name: p.name}
	switch {
	case p.dirty():
		d.Text, d.Mod = p.buf.disk(), p.buf.modAt
		if d.Text == "" { // an emptied buffer still has to come back empty
			d.Text = "\n"
		}

	case p.draft != "": // restored but not opened yet: the draft is still it
		d.Text, d.Mod = p.draft, p.draftM
	}

	return d
}

// forgetDraft drops one editor's draft, for a tab closed without saving.
func (m *Model) forgetDraft(p preview) tea.Cmd {
	for i := range m.nav { // and the history's copy of the edits: Go back would bring them back
		if m.nav[i].id() == p.id() {
			m.nav[i].buf = nil
		}
	}

	d := p.draftOf(m.ws)
	if d.Text == "" && m.savedDrafts[d.Key()] == "" {
		return nil
	}

	d.Text = ""
	m.queueDraft(d)

	return m.sendDrafts()
}

// queueDraft has the next sendDrafts send d, in place of an older text of it.
func (m *Model) queueDraft(d proto.Draft) {
	m.unsent[[2]string{d.WS, d.Key()}] = &d

	if d.Text == "" {
		delete(m.savedDrafts, d.Key())
	} else {
		m.savedDrafts[d.Key()] = d.Text
	}
}

// sendDrafts sends all the daemon has not taken yet, as while it restarts or
// its disk is full, once the send before it is through: an older text never
// comes after a newer one. The command has to run, the next one waits for it.
//
// ponytail: under a daemon that takes a call and never answers, every tick
// adds a send that waits; skip the tick's while one is on its way if it hangs.
func (m *Model) sendDrafts() tea.Cmd {
	if len(m.unsent) == 0 {
		return nil
	}

	drafts := slices.Collect(maps.Values(m.unsent))
	before, done := m.lastSend, make(chan struct{})
	m.lastSend = done

	return func() tea.Msg {
		defer close(done)

		if before != nil {
			<-before
		}

		var sent draftsSentMsg

		for _, d := range drafts {
			if err := proto.Call("draft.set", d, nil); err != nil {
				sent.err = err
			} else {
				sent.taken = append(sent.taken, d)
			}
		}

		return sent
	}
}

// onDraftsSent forgets what the daemon took, but for a draft queued again
// since, with the same text too: another one went out in between. The next tick
// sends what is left.
func (m *Model) onDraftsSent(msg draftsSentMsg) {
	for _, d := range msg.taken {
		if k := [2]string{d.WS, d.Key()}; m.unsent[k] == d {
			delete(m.unsent, k)
		}
	}

	if msg.err != nil {
		m.flash("draft.set: "+msg.err.Error(), true)
	}
}

// quit sends the daemon what it keeps and then ends pando (onQuit).
func (m *Model) quit() tea.Cmd {
	return tea.Sequence(m.saveEditors(), m.saveTerm(), m.saveDrafts(), func() tea.Msg { return quitMsg{} })
}

// onQuit ends pando, or asks first when the daemon did not take a draft, of
// whatever workspace.
func (m *Model) onQuit() tea.Cmd {
	refused := len(m.unsent) > 0
	last := m.saveDrafts() // typed while the text before it was on its way

	switch {
	case len(m.unsent) == 0:
		return tea.Sequence(last, tea.Quit)
	case !refused:
		return tea.Sequence(last, func() tea.Msg { return quitMsg{} })
	}

	m.modal = newDialog("Quit though the daemon did not take the last changes to unsaved text?",
		item{label: "Quit anyway", run: func(*Model) tea.Cmd { return tea.Quit }}, cancelItem())

	return last
}

// saveDrafts tells the daemon what is unsaved, and what stopped being.
func (m *Model) saveDrafts() tea.Cmd {
	m.queueDrafts()

	return tea.Batch(m.sendDrafts(), m.scm.saveDraft(m)) // the commit message with them
}

// queueDrafts queues what changed in the editors' unsaved text. Like
// saveEditors it diffs against what this TUI sent, not against the daemon's
// copy, so two TUIs on one workspace do not rewrite each other every tick.
func (m *Model) queueDrafts() {
	if m.ws == "" {
		return
	}

	var eds []preview // every group's

	m.eachGroup(func() {
		m.saveSpot()
		eds = append(eds, m.editors...)
	})

	live := map[string]bool{}

	for _, e := range eds {
		if e.kind != pvFile {
			continue
		}

		d := e.draftOf(m.ws)

		live[d.Key()] = true
		if m.savedDrafts[d.Key()] == d.Text {
			continue
		}

		m.queueDraft(d)
	}
	// A tab that closed takes its draft with it.
	for key := range m.savedDrafts {
		if live[key] {
			continue
		}

		d := proto.Draft{WS: m.ws, Path: key}
		if name, ok := strings.CutPrefix(key, "untitled:"); ok {
			d.Path, d.Name = "", name
		}

		m.queueDraft(d)
	}
}

// loadDrafts asks for the workspace's unsaved text, once what was sent before is
// through: the list would bring back a draft that is on its way to be forgotten.
func (m *Model) loadDrafts() tea.Cmd {
	ws, sent := m.ws, m.lastSend
	if ws == "" {
		return nil
	}

	return func() tea.Msg {
		if sent != nil {
			<-sent
		}

		for tries := 1; ; tries++ {
			var ds []proto.Draft

			err := proto.Call("draft.list", map[string]string{"ws": ws}, &ds)
			if err == nil {
				return draftsMsg(ds)
			}

			if tries == 10 {
				return flashMsg{"draft.list: " + err.Error(), true}
			}

			time.Sleep(time.Second) // a daemon that restarts is back in one or two
		}
	}
}

// onDrafts puts the text back: into the editors the strip restored, and into
// a tab of its own for an untitled buffer the strip did not remember. What the
// daemon has not taken yet goes over what it lists.
func (m *Model) onDrafts(ds []proto.Draft) tea.Cmd {
	m.queueDrafts() // anything typed or saved while the drafts were on their way is newer

	var cmds []tea.Cmd

	apply := func(d proto.Draft) {
		i := slices.IndexFunc(m.editors, func(e preview) bool {
			return e.kind == pvFile && e.path == d.Path && e.name == d.Name
		})
		if i < 0 { // never in this strip, or its file is gone: the text is all there is of it
			m.editors = append(m.editors, preview{kind: pvFile, path: d.Path, name: d.Name})
			i = len(m.editors) - 1
		}

		if m.editors[i].dirty() { // typed into already: that text is newer
			return
		}

		e := &m.editors[i]
		e.draft, e.draftM = d.Text, d.Mod
		e.buf = draftBuffer(d.Text, d.Mod)

		if m.edIdx == i && m.pv.id() == e.id() {
			m.pv.buf = e.buf
			if m.pv.ready { // it may be shorter than the text it replaces: no cursor or selection stays past its end
				m.pv.anchor = nil
				m.pv.showBuffer(m)
			}

			m.pv.draft, m.pv.draftM = d.Text, d.Mod
			cmds = append(cmds, m.pv.load(m))
		}
	}

	for _, d := range m.unsent {
		ds = append(ds, *d)
	}

	for _, d := range ds {
		newer := m.unsent[[2]string{d.WS, d.Key()}]
		if d.Text == "" || d.WS != m.ws || newer != nil && d != *newer { // of the worktree left meanwhile, or old
			continue
		}

		m.savedDrafts[d.Key()] = d.Text
		// Into the group with the file's tab, else the active one.
		at := m.holder((&preview{kind: pvFile, path: d.Path, name: d.Name}).id())
		m.within(cmp.Or(at, m.cur), func() { apply(d) })
	}

	if m.edIdx < 0 && len(m.editors) > 0 {
		m.edIdx = len(m.editors) - 1
		if m.sess == "" {
			cmds = append(cmds, m.restore(m.editors[m.edIdx]))
		}
	}

	return tea.Batch(cmds...)
}

// saveAsPrompt asks where an editor should go, completing the path as fish
// does. then runs once the file is written, so a close can wait for it.
func (m *Model) saveAsPrompt(i int, then func(m *Model) tea.Cmd) tea.Cmd {
	p := &m.pv
	if i >= 0 && i < len(m.editors) && m.editors[i].id() != m.pv.id() {
		p = &m.editors[i]
	}

	if p.buf == nil {
		return flash("nothing to save", true)
	}

	id := p.id()
	save := func(m *Model, to string) tea.Cmd {
		if i = m.tabNow(i, id); i < 0 { // an agent went to another worktree under the box
			return flash("its tab is no longer open here", true)
		}

		return m.saveAs(i, to, then)
	}

	base := m.ws // a host's worktree too: its pando saves there (saveThere)

	start := base + string(filepath.Separator)
	if p.path != "" {
		start = p.path
	}

	defer func() { // no suggestion until something is typed or tab asks: a grey path reads as the target
		m.modal.complete, m.modal.input.ShowSuggestions = completePath, true
	}()

	m.modal = newPrompt("Save as", start, func(m *Model, v string) tea.Cmd {
		if v == "" {
			return nil
		}

		to := expandHome(v)
		if !filepath.IsAbs(to) && !onHost(to) {
			to = filepath.Join(base, to)
		}

		if m.openAlready(i, to) { // two tabs of one file would each save over the other
			return flash(filepath.Base(to)+" is open: close its tab first", true)
		}

		there, err := exists(to)
		if err != nil {
			return flash(err.Error(), true)
		}

		// shortcut: a host's folder is not seen here; fs.write refuses it after Overwrite.
		if st, err := os.Stat(to); err == nil && st.IsDir() {
			return flash(v+" is a directory", true)
		}

		if there {
			m.modal = newDialog(filepath.Base(to)+" already exists",
				item{label: "Overwrite it", run: func(m *Model) tea.Cmd { return save(m, to) }},
				cancelItem())

			return nil
		}

		return save(m, to)
	})

	return nil
}

// openAlready reports file path open in a tab other than editor i.
func (m *Model) openAlready(i int, path string) bool {
	id := (&preview{kind: pvFile, path: path}).id()
	at := slices.IndexFunc(m.editors, func(e preview) bool { return e.id() == id })

	return at >= 0 && at != i || m.holder(id) != nil
}

// saveAs writes editor i to path and re-points its tab there: the name goes,
// the draft goes, and the file is read back so chroma lexes it as what it now
// is rather than as plain text.
func (m *Model) saveAs(i int, path string, then func(m *Model) tea.Cmd) tea.Cmd {
	p := &m.pv

	onScreen := true
	if i >= 0 && i < len(m.editors) && m.editors[i].id() != m.pv.id() {
		p, onScreen = &m.editors[i], false
	}

	was := *p
	// The path decides the formatter and the lexer, so it goes on first;
	// format_on_save then runs the way an ordinary ⌃s runs it.
	p.path, p.name, p.draft = path, "", ""
	note := ""

	if onScreen && m.st.Settings.FmtSave && m.canFormat(path) {
		if err := p.format(m); err != nil { // saved unformatted, as VS Code saves it
			note = " — " + err.Error()
		}
	}

	if err := p.buf.save(path, true); err != nil {
		p.path, p.name, p.draft = was.path, was.name, was.draft // nothing was written: stay untitled
		return flash(err.Error(), true)
	}

	if i >= 0 && i < len(m.editors) {
		m.editors[i] = p.snapshot()
	}

	cmds := []tea.Cmd{
		m.forgetDraft(was), m.refreshGit(), m.saveEditors(),
		flash("saved "+filepath.Base(path)+note, note != ""),
	}

	if onScreen {
		p.refreshAll() // lexed whole by its name now: format re-lexed only the lines it changed
		m.ex.reveal(m, path)
		cmds = append(cmds, p.load(m))
	}

	if then != nil {
		cmds = append(cmds, then(m))
	}

	return tea.Batch(cmds...)
}

// completePath is what a typed path can go on to, the files as well, so an existing file can
// be picked to overwrite.
func completePath(v string) []string { return completeEntries(v, false) }
