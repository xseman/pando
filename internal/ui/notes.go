package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/proto"
)

// Notes on a diff: c writes one under a line, C sends all of a worktree's to
// its agent as one prompt. Until then they are kept with the commit messages,
// so they outlive the TUI.

// maxQuote is the most lines of the diff a note quotes.
const maxQuote = 5

// noteW is the width of the box a note is written in.
const noteW = 72

// note is what the user wrote on lines of a diff.
type note struct {
	Root   string `json:"root"`
	Path   string `json:"path"` // in Root
	Staged bool   `json:"staged,omitempty"`
	Rev    string `json:"rev,omitempty"` // the commit or range the diff is of, "" for what is not committed
	Old    bool   `json:"old,omitempty"` // the lines are deleted ones: From and To count in the old file
	From   int    `json:"from"`
	To     int    `json:"to"`
	Code   string `json:"code"` // those lines
	Text   string `json:"text"`
}

// notesKey is where the notes of worktree ws are among the drafts, which the
// commit messages key by repository.
func notesKey(ws string) string { return "notes:" + ws }

// notes are the notes of worktree ws not sent yet.
func (m *Model) notes(ws string) []note {
	raw := m.st.Drafts[notesKey(ws)]
	if raw != m.noteRaw {
		m.noteRaw, m.noteList = raw, nil
		_ = json.Unmarshal([]byte(raw), &m.noteList) // "" for none
	}

	return m.noteList
}

// setNotes keeps ns as the notes of worktree ws.
func (m *Model) setNotes(ws string, ns []note) tea.Cmd {
	raw := ""

	if len(ns) > 0 {
		b, err := json.Marshal(ns)
		if err != nil {
			return flash("notes: "+err.Error(), true)
		}

		raw = string(b)
	}

	if m.st.Drafts == nil {
		m.st.Drafts = map[string]string{}
	}

	m.st.Drafts[notesKey(ws)] = raw

	return do("state.set", map[string]any{"drafts": map[string]string{notesKey(ws): raw}})
}

// syncNotes hands the diff the notes to show, for rows as wide as its text.
func (p *preview) syncNotes(m *Model) {
	if p.meta == nil {
		return
	}

	ns, w := m.notes(m.ws), max(m.pvW()-p.gutter()-3, 1)
	if len(ns) == 0 && len(p.notes) == 0 || w == p.noteW && len(ns) == len(p.notes) && &ns[0] == &p.notes[0] {
		return
	}

	p.notes, p.noteW, p.vis, p.pairsOf = ns, w, nil, nil
}

// noteFile is the repository, the commit and, for a diff of one file, the
// path its notes are kept under.
func (p *preview) noteFile() (root, rev, path string) {
	switch p.kind {
	case pvRev:
		if p.revIdx < len(p.revs) {
			rev = p.revs[p.revIdx].Hash
		}

		path, _ = filepath.Rel(p.repo, p.path)

		return p.repo, rev, path

	case pvShow:
		return p.root, p.rev, ""
	case pvDiff:
		return p.root, "", p.path
	}

	return p.root, "", ""
}

// number is the line number of row l in the file n is on, 0 for none.
func (n *note) number(l lineMeta) int {
	switch {
	case !strings.ContainsRune("cad", rune(l.kind)):
		return 0
	case n.Old:
		return l.a
	case l.kind == 'd':
		return 0
	}

	return l.b
}

// noteRow is the row n stands under: its own line, else the nearest that
// reads the same, else the nearest one shown; -1 when its file is not here.
func (p *preview) noteRow(n *note) int {
	root, rev, path := p.noteFile()
	if n.Root != root || n.Rev != rev || !p.multi() && n.Path != path {
		return -1
	}

	lo, hi := 0, len(p.meta)

	if p.multi() {
		i, ok := fileIn(fileAts(p.files), fileKey{n.Path, n.Staged})
		if !ok {
			return -1
		}

		lo, hi = p.files[i].row, p.files[i].end
	}

	code := []rune(n.Code[strings.LastIndexByte(n.Code, '\n')+1:])
	best, least := -1, 0

	for k := lo; k < hi; k++ {
		at := n.number(p.meta[k])
		if at == 0 {
			continue
		}

		far := max(at-n.To, n.To-at)
		if !slices.Equal(p.plain[k], code) {
			far += 1 << 30
		}

		if best < 0 || far < least {
			best, least = k, far
		}
	}

	return best
}

// notesAt are the notes under each row that has any, as indexes into them.
func (p *preview) notesAt() map[int][]int {
	at := map[int][]int{}

	for i := range p.notes {
		if k := p.noteRow(&p.notes[i]); k >= 0 {
			at[k] = append(at[k], i)
		}
	}

	return at
}

// noted are the rows of notes under each line that has any. One whose line
// moved or is folded away names the line it was written on.
func (p *preview) noted() map[int][]string {
	out := map[int][]string{}

	for k, ns := range p.notesAt() {
		for _, i := range ns {
			n, text := &p.notes[i], p.notes[i].Text
			if n.number(p.meta[k]) != n.To {
				text = fmt.Sprintf("line %d: %s", n.To, text)
			}

			out[k] = append(out[k], strings.Split(ansi.Wrap(text, p.noteW, ""), "\n")...)
		}
	}

	return out
}

// noteLine draws one row of a note, w cells wide.
func (p *preview) noteLine(text string, w int, hot bool) string {
	return row(w, ifElse(hot, pal.hoverBg, 0), []seg{sg(blank(p.gutter()), plain), sg("▌ ", fg(pal.accent)), sg(text, plain)})
}

// noteUnder is the line of the note on row y of the view, -1 for no note.
func (p *preview) noteUnder(m *Model, y int) int {
	r := p.top + y
	if y < 0 || y >= m.pvH() {
		return -1
	}

	if p.split(m) {
		if rows := p.splitRows(); r < len(rows) && rows[r].note != "" {
			return rows[r].on
		}
	} else if rows := p.rows(m.pvW()); r < len(rows) && rows[r].note != "" {
		return rows[r].line
	}

	return -1
}

// newNote is a note on the selected lines, or on the cursor's, and the row it
// goes under: the side of the diff the last of them is on.
func (p *preview) newNote(m *Model) (n note, on int, err error) {
	a, b, ok := p.selection()
	if !ok {
		a, b = p.at(), p.at()
	} else if b.col == 0 && b.line > a.line && !p.split(m) { // as changedRows
		b.line--
	}

	var code []string

	on = -1

	for k := min(b.line, len(p.meta)-1); k >= a.line; k-- {
		if on < 0 {
			n.Old = p.meta[k].kind == 'd'
		}

		at := n.number(p.meta[k])
		if at == 0 {
			continue
		}

		if on < 0 {
			on, n.To = k, at
		}

		n.From = at

		code = append(code, string(p.plain[k]))
	}

	if on < 0 {
		return note{}, -1, errors.New("no line of a file here to write a note on")
	}

	slices.Reverse(code)
	n.Code = strings.Join(code, "\n")
	n.Root, n.Rev, n.Path = p.noteFile()
	n.Staged = p.entry.Staged

	if p.multi() {
		i := p.fileAt(on)
		if p.fileAt(a.line) != i {
			return note{}, -1, errors.New("the selection spans several files: select lines of one")
		}

		n.Path, n.Staged = p.files[i].entry.Path, p.files[i].entry.Staged
	}

	return n, on, nil
}

// writeNote opens a box under the selected lines for a note on them, or for
// the note already there.
func (p *preview) writeNote(m *Model) tea.Cmd {
	n, on, err := p.newNote(m)
	if err != nil {
		return flash(err.Error(), true)
	}

	p.syncNotes(m) // a key may come before the frame that shows the last one

	ws, hint := m.ws, "⏎ add  esc drop"
	if at := p.notesAt()[on]; len(at) > 0 {
		n, hint = p.notes[at[0]], "⏎ save  empty removes it"
	}

	p.setLine(m, on)
	p.scrollTo(m, min(p.row(m)-p.top, m.pvH()-4)) // the box fits under the line

	title := "Note"
	if ss := m.noteTakers(ws); len(ss) == 1 {
		title += " for " + sessionName(ss[0])
	}

	was := n
	m.modal = newPrompt(title, n.Text, func(m *Model, v string) tea.Cmd {
		ns := slices.Clone(m.notes(ws))
		i := slices.Index(ns, was)
		n.Text = strings.TrimSpace(v)

		switch {
		case n.Text == "" && i < 0:
			return nil
		case n.Text == "":
			ns = slices.Delete(ns, i, i+1)
		case i < 0:
			ns = append(ns, n)
		default:
			ns[i] = n
		}

		return m.setNotes(ws, ns)
	})
	m.modal.note = hint
	m.modal.w = noteW
	m.modal.x, m.modal.y = m.mainX()+p.gutter(), m.mainY()+p.row(m)-p.top+1

	return nil
}

// noteTakers are the sessions of worktree ws whose agent can take the notes.
// One it ended in is at a shell's prompt, which would run them.
func (m *Model) noteTakers(ws string) []proto.Session {
	return slices.DeleteFunc(slices.Clone(m.sessions), func(s proto.Session) bool {
		return s.Workspace != ws || s.Agent == termAgent || s.Status == "exited" || !m.runsAgent(&s)
	})
}

// sendNotes sends the worktree's notes to its agent, or asks which one when
// it has several.
func (m *Model) sendNotes() tea.Cmd {
	ws := m.ws
	if len(m.notes(ws)) == 0 {
		return flash("no notes yet: c writes one on a line", false)
	}

	ss := m.noteTakers(ws)
	switch len(ss) {
	case 0:
		return flash("no agent runs in this worktree: alt+s starts one, the notes stay", true)
	case 1:
		return m.sendNotesTo(ws, ss[0].ID)
	}

	m.modal = newPicker("Send "+plural(len(m.notes(ws)), "note")+" to", m.noteTargets(ws, ss))

	return nil
}

// noteTargets are rows that each send ws's notes to one of ss.
func (m *Model) noteTargets(ws string, ss []proto.Session) []item {
	items := m.sessionItems(ss)
	for i := range items {
		id := ss[i].ID // sessionItems sorted ss in place
		items[i].run = func(m *Model) tea.Cmd { return m.sendNotesTo(ws, id) }
	}

	return items
}

// sendNotesLabel names the command that sends n notes.
func sendNotesLabel(n int) string { return "Send " + plural(n, "note") }

// notesSentMsg is what became of notes sent to a session.
type notesSentMsg struct {
	ws, to string
	notes  []note
	err    error
}

// sendNotesTo pastes the worktree's notes into session id and submits them.
// They leave the diff at once, so a second C cannot send them twice.
func (m *Model) sendNotesTo(ws, id string) tea.Cmd {
	s, ns := m.session(id), m.notes(ws)

	switch {
	case s == nil || len(ns) == 0:
		return nil
	case s.Status == "blocked": // the text would answer it
		return flash(sessionName(*s)+" waits for an answer: give it one first, the notes stay", true)
	}

	to, text := sessionName(*s), notesText(ws, ns)
	kept := m.setNotes(ws, nil)

	return func() tea.Msg {
		_ = kept() // a daemon that is gone fails the next call too

		err := proto.Call("session.input", proto.InputParams{ID: id, Paste: text, Wake: true}, nil)
		if err == nil {
			time.Sleep(50 * time.Millisecond) // as `session send --enter`: an Enter in the paste's burst reads as a newline

			err = proto.Call("session.input", proto.InputParams{ID: id, Text: "\r"}, nil)
		}

		return notesSentMsg{ws, to, ns, err}
	}
}

// onNotesSent says so, or puts back what did not arrive.
func (m *Model) onNotesSent(msg notesSentMsg) tea.Cmd {
	if msg.err != nil {
		m.flash("notes: "+msg.err.Error(), true)

		return m.setNotes(msg.ws, slices.Concat(msg.notes, m.notes(msg.ws)))
	}

	m.flash("sent "+plural(len(msg.notes), "note")+" to "+msg.to, false)

	return nil
}

// dropNotes asks before the worktree's notes go unsent.
func (m *Model) dropNotes() tea.Cmd {
	ws := m.ws
	m.modal = newDialog("Discard "+plural(len(m.notes(ws)), "note")+" not sent yet?",
		item{label: "Discard", run: func(m *Model) tea.Cmd { return m.setNotes(ws, nil) }}, cancelItem())

	return nil
}

// notesText is the prompt ns make: each its file and lines as from worktree
// ws, the lines quoted, and what was written on them.
func notesText(ws string, ns []note) string {
	out := make([]string, len(ns))

	for i, n := range ns {
		path := filepath.Join(n.Root, n.Path)
		if rel, err := filepath.Rel(ws, path); err == nil && !strings.HasPrefix(rel, "..") {
			path = rel
		}

		at := fmt.Sprintf("%s:%d", path, n.From)
		if n.To != n.From {
			at += fmt.Sprintf("-%d", n.To)
		}

		if n.Old {
			at += " (deleted)"
		}

		if n.Rev != "" {
			at += " in " + n.Rev
		}

		code := strings.Split(n.Code, "\n")
		if len(code) > maxQuote {
			code = append(code[:maxQuote:maxQuote], "…")
		}

		out[i] = at + "\n> " + strings.Join(code, "\n> ") + "\n" + n.Text
	}

	return strings.Join(out, "\n\n")
}

// noteItems are the notes' commands on a diff.
func (p *preview) noteItems(m *Model) []item {
	if p.meta == nil {
		return nil
	}

	items := []item{{label: "Write note…", hint: "c", run: func(m *Model) tea.Cmd { return m.pv.writeNote(m) }}}
	if n := len(m.notes(m.ws)); n > 0 {
		items = append(items,
			item{label: sendNotesLabel(n), hint: "C", run: (*Model).sendNotes},
			item{label: "Discard notes…", run: (*Model).dropNotes})
	}

	return items
}

// noteHint is what c and C do on a diff.
func (m *Model) noteHint() string {
	n := len(m.notes(m.ws))
	if n == 0 {
		return "c note  "
	}

	to := ""
	if ss := m.noteTakers(m.ws); len(ss) == 1 {
		to = " to " + sessionName(ss[0])
	}

	return fmt.Sprintf("C send %d%s  c note  ", n, to)
}
