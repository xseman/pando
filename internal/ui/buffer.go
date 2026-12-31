package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// errChangedOnDisk stops a save from overwriting someone else's write.
var errChangedOnDisk = errors.New("the file changed on disk")

// buffer is the editable text behind a file preview: the file's raw lines
// (tabs kept, unlike the preview's expanded ones), an undo stack of splices,
// and what the file looked like on disk when it was read.
type buffer struct {
	lines  [][]rune
	endNL  bool // the file ended with a newline, so saving keeps one
	crlf   bool // most of its lines ended in \r\n, so saving ends all of them so, as VS Code does
	dirty  bool
	draft  bool   // a restored draft no save has written yet: no undo step is the file's text, so none is clean
	saved  string // the text as read or saved: undo back to it is clean again
	undos  []edit
	redos  []edit
	modAt  time.Time // mtime at load: a newer one means someone else wrote
	typing bool      // the last change was a plain insert, so the next one coalesces
	edits  int       // changes so far, undo and redo too: a new count is new text for the language server
	joined string    // what join gave last, for the lines in joins
	joins  [][]rune
}

// edit undoes one change: put text back over the range [a, z).
type edit struct {
	a, z pos
	text string
	cur  pos // where the cursor was before the change
}

// newBuffer holds the same lines the preview shows: render() drops a trailing
// newline, so the buffer does too and save puts it back.
func newBuffer(text string, mod time.Time) *buffer {
	crlf := 2*strings.Count(text, "\r\n") > strings.Count(text, "\n")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	endNL := strings.HasSuffix(text, "\n") || text == ""
	raw := strings.Split(strings.TrimSuffix(text, "\n"), "\n")

	b := &buffer{lines: make([][]rune, len(raw)), modAt: mod, endNL: endNL, crlf: crlf, saved: strings.TrimSuffix(text, "\n")}
	for i, l := range raw {
		b.lines[i] = []rune(l)
	}

	return b
}

// draftBuffer holds the text of a restored draft, which no file has yet.
func draftBuffer(text string, mod time.Time) *buffer {
	b := newBuffer(text, mod)
	b.dirty, b.draft = true, true

	return b
}

// join is the lines with a newline after each. Those an edit left alone take
// their text over from the last time: a language server is sent all of it
// with every word typed.
func (b *buffer) join() string {
	was, lines := b.joins, b.lines
	if b.joined != "" && sameSlice(was, lines) {
		return b.joined
	}

	same, above, below := min(len(was), len(lines)), 0, 0
	for above < same && sameSlice(was[above], lines[above]) {
		above++
	}

	for below < same-above && sameSlice(was[len(was)-1-below], lines[len(lines)-1-below]) {
		below++
	}

	head := lineAt(b.joined, above)
	tail := b.joined[head+lineAt(b.joined[head:], len(was)-above-below):]

	n := head + len(tail)
	for _, l := range lines[above : len(lines)-below] {
		n += len(l) + 1
	}

	var sb strings.Builder

	sb.Grow(n)
	sb.WriteString(b.joined[:head])

	for _, l := range lines[above : len(lines)-below] {
		for _, r := range l {
			sb.WriteRune(r)
		}

		sb.WriteByte('\n')
	}

	sb.WriteString(tail)

	b.joined, b.joins = sb.String(), lines

	return b.joined
}

// lineAt is where line n of text starts.
func lineAt(text string, n int) int {
	at := 0
	for range n {
		at += strings.IndexByte(text[at:], '\n') + 1
	}

	return at
}

func (b *buffer) text() string { return strings.TrimSuffix(b.join(), "\n") }

// whole is the text with the final newline its file had.
func (b *buffer) whole() string {
	if b.endNL {
		return b.join()
	}

	return b.text()
}

// disk is the text as a save writes it: whole, with its file's line endings.
func (b *buffer) disk() string {
	text := b.whole()
	if b.crlf {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}

	return text
}

// asRead reports file path as the buffer last read or wrote it: a branch left
// and come back to moves its time alone.
func (b *buffer) asRead(path string) bool {
	raw, err := os.ReadFile(path)
	now := newBuffer(string(raw), time.Time{})

	return err == nil && now.saved == b.saved && now.endNL == b.endNL && now.crlf == b.crlf
}

func (b *buffer) line(i int) []rune {
	if i < 0 || i >= len(b.lines) {
		return nil
	}

	return b.lines[i]
}

// clamp keeps a position inside the text.
func (b *buffer) clamp(p pos) pos {
	p.line = max(min(p.line, len(b.lines)-1), 0)
	p.col = max(min(p.col, len(b.line(p.line))), 0)

	return p
}

// textIn is the text between two positions.
func (b *buffer) textIn(a, z pos) string {
	a, z = b.clamp(a), b.clamp(z)
	if !posLE(a, z) {
		a, z = z, a
	}

	if a.line == z.line {
		return string(b.line(a.line)[a.col:z.col])
	}

	var sb strings.Builder
	sb.WriteString(string(b.line(a.line)[a.col:]))

	for i := a.line + 1; i < z.line; i++ {
		sb.WriteString("\n" + string(b.line(i)))
	}

	sb.WriteString("\n" + string(b.line(z.line)[:z.col]))

	return sb.String()
}

// replace puts text over the range [a, z) and returns where it ends.
func (b *buffer) replace(a, z pos, text string) pos {
	b.edits++

	a, z = b.clamp(a), b.clamp(z)
	if !posLE(a, z) {
		a, z = z, a
	}

	head, tail := b.line(a.line)[:a.col], b.line(z.line)[z.col:]
	ins := strings.Split(text, "\n")

	mid := make([][]rune, len(ins))
	for i, s := range ins {
		mid[i] = []rune(s)
	}

	end := pos{a.line + len(mid) - 1, len(mid[len(mid)-1])}
	if len(mid) == 1 {
		end.col += a.col
	}

	mid[0] = append(append([]rune{}, head...), mid[0]...)
	mid[len(mid)-1] = append(mid[len(mid)-1], tail...)
	b.lines = slices.Concat(b.lines[:a.line], mid, b.lines[z.line+1:]) // never in place: a load may be reading them

	return end
}

// apply replaces [a, z) with text, remembering how to undo it. It returns
// where the new text ends. Line endings are disk's to write: a pasted \r\n
// kept in a line would be saved as \r\r\n.
func (b *buffer) apply(a, z pos, text string, cur pos) pos {
	text = strings.ReplaceAll(text, "\r\n", "\n")

	prev := b.textIn(a, z)
	end := b.replace(a, z, text)
	e := edit{a: b.clamp(a), z: end, text: prev, cur: cur}
	// Typing one character after the last one extends that undo step.
	insert := prev == "" && !strings.Contains(text, "\n")
	if last := len(b.undos) - 1; b.typing && insert && last >= 0 && b.undos[last].z == b.clamp(a) {
		b.undos[last].z = end
	} else {
		b.undos = append(b.undos, e)
	}

	// A character typed over a selection starts one: undo brings the selected text back.
	b.typing = insert || text != "\n" && utf8.RuneCountInString(text) == 1
	b.redos, b.dirty = nil, true

	return end
}

// undo reverses the last change and returns where the cursor belongs; ok is
// false when there is nothing left.
func (b *buffer) undo() (pos, bool) { return b.step(&b.undos, &b.redos) }
func (b *buffer) redo() (pos, bool) { return b.step(&b.redos, &b.undos) }

func (b *buffer) step(from, to *[]edit) (pos, bool) {
	if len(*from) == 0 {
		return pos{}, false
	}

	e := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	prev := b.textIn(e.a, e.z)
	end := b.replace(e.a, e.z, e.text)
	*to = append(*to, edit{a: e.a, z: end, text: prev, cur: e.cur})
	b.dirty, b.typing = b.draft || !b.unchanged(), false

	if e.text == "" { // the change was an insert: come back to where it started
		return e.a, true
	}

	return end, true
}

// unchanged reports the text to be the one last read or saved.
func (b *buffer) unchanged() bool { return b.text() == b.saved }

// save writes the buffer, keeping the file's mode; it refuses when the file
// changed on disk since it was read unless force is set.
// ponytail: no atomic temp+rename, a torn write needs git to recover.
func (b *buffer) save(path string, force bool) error {
	if host, _ := proto.SplitHost(path); host != "" {
		return b.saveThere(path, force)
	}

	st, err := os.Stat(path)
	switch {
	case err == nil && !force && !st.ModTime().Equal(b.modAt) && !b.asRead(path):
		return errChangedOnDisk
	case err != nil && !os.IsNotExist(err):
		return err
	}

	mode := os.FileMode(0o644)
	if err == nil {
		mode = st.Mode().Perm()
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	if err := os.WriteFile(path, []byte(b.disk()), mode); err != nil {
		return err
	}

	b.dirty, b.draft, b.typing, b.saved = false, false, false, b.text()
	if st, err := os.Stat(path); err == nil {
		b.modAt = st.ModTime()
	}

	return nil
}

// saveThere is save for a host's file, through its pando (fs.write).
func (b *buffer) saveThere(path string, force bool) error {
	f := proto.File{Path: path, Data: []byte(b.disk()), Mod: b.modAt}
	if force {
		f.Mod = time.Time{}
	}

	var got proto.File

	err := callHost(path, "fs.write", f, &got)

	switch {
	case err != nil && strings.Contains(err.Error(), proto.ErrChanged):
		return errChangedOnDisk
	case err != nil:
		return err
	}

	b.dirty, b.draft, b.typing, b.saved, b.modAt = false, false, false, b.text(), got.Mod

	return nil
}

// The preview shows a tab as tabW spaces, the buffer keeps the tab: docCol
// and displayCol translate, as they do for a language server.

// rawPos is a cursor of the preview in buffer coordinates.
func (p *preview) rawPos(c pos) pos {
	if p.buf == nil {
		return c
	}

	return pos{c.line, bufCol(p.buf.line(c.line), c.col)}
}

// dispPos is rawPos backwards.
func (p *preview) dispPos(c pos) pos {
	if p.buf == nil {
		return c
	}

	return pos{c.line, shownCol(p.buf.line(c.line), c.col)}
}

// unsaved is the editor's text when it differs from the file, "" otherwise.
func (p *preview) unsaved() string {
	if !p.dirty() || p.buf == nil { // a table's edits are not text
		return ""
	}

	return p.buf.whole()
}

// refresh re-renders what an edit touched: buffer lines [from, newTo) take
// the place of the view's [from, oldTo).
func (p *preview) refresh(from, oldTo, newTo int) {
	p.shiftFolds(from, oldTo, newTo)

	if p.code == nil || !sameSlice(p.code.styled, p.lines) {
		p.refreshAll()
		return
	}

	shown := make([]string, 0, max(newTo-from, 0))
	plain := make([][]rune, 0, max(newTo-from, 0))

	for i := from; i < newTo; i++ {
		l := shownRunes(p.buf.line(i))
		shown, plain = append(shown, string(l)), append(plain, l)
	}

	oldTo = max(min(oldTo, len(p.lines)), from)
	p.code.edit(from, oldTo, shown)
	p.replain(from, oldTo, plain)
	p.raw, p.lines = "", p.code.styled
	p.src, p.srcPlain, p.mdLines, p.mdShown = p.lines, p.plain, nil, 0
}

// shownRunes is a buffer's line as the view shows it: itself unless it has
// tabs or an ESC.
func shownRunes(l []rune) []rune {
	if !slices.ContainsFunc(l, func(r rune) bool { return r == '\t' || r == '\r' || r == '\x1b' }) {
		return l
	}

	return []rune(expandTabs(strings.ReplaceAll(string(l), "\r", "")))
}

// replain puts plain in place of the text's lines [from, oldTo) and carries
// over what was worked out from the lines that stay: their sizes and rows, and
// the guides, the folds, the conflicts and find's matches among them.
func (p *preview) replain(from, oldTo int, plain [][]rune) {
	was, newTo := p.plain, from+len(plain)
	gone, old := was[from:oldTo], make([]lineSize, 0, oldTo-from)

	for i := from; i < oldTo; i++ {
		old = append(old, p.size(i))
	}

	p.plain = slices.Concat(was[:from], plain, was[oldTo:])
	p.numW = len(strconv.Itoa(len(p.plain)))
	p.sizes = slices.Replace(p.sizes[:len(was)], from, oldTo, make([]lineSize, len(plain))...)

	if sameSlice(p.sizesOf, was) { // the loop below measures the rest
		p.sizesOf = p.plain
	}

	sameLevel, widest := len(old) == len(plain), 0

	for i := range plain {
		size := p.size(from + i)
		widest = max(widest, int(size.cells))
		sameLevel = sameLevel && size.indent == old[i].indent && size.blank == old[i].blank
	}

	if sameLevel { // the guides and the folds read nothing but the indentation
		if sameSlice(p.guideOf, was) {
			p.guideOf = p.plain
		}

		if sameSlice(p.fold.of, was) {
			p.fold.of = p.plain
		}
	}

	// Lines that take the rows they took, none hidden, move nothing else.
	moves := len(old) != len(plain) || len(p.fold.shut) > 0 || len(p.lineRow) != len(p.plain) || p.vis == nil

	for i := from; i < newTo && !moves; i++ {
		at := p.lineRow[i]
		rows := p.lineRows(nil, i, p.visKey.tw)
		end := at + len(rows)

		if moves = end > len(p.vis) || p.vis[end-1].line != i || end < len(p.vis) && p.vis[end].line == i; !moves {
			copy(p.vis[at:], rows)
		}
	}

	switch {
	case moves:
		p.visKey = rowsKey{}
	case p.visKey.wrap:
	case widest < p.wide && slices.ContainsFunc(old, func(s lineSize) bool { return int(s.cells) == p.wide }): // it was the widest
		p.wide = 0
		for i := range p.sizes {
			p.wide = max(p.wide, int(p.sizes[i].cells))
		}

	default:
		p.wide = max(p.wide, widest)
	}

	if len(p.conf) > 0 || slices.ContainsFunc(gone, conflictMark) || slices.ContainsFunc(plain, conflictMark) {
		p.scanConflicts()
	}

	p.rehitLines(from, oldTo, newTo)
}

// refreshAll takes the whole buffer again, after an undo, a draft, another
// name or look; only what differs from the last time goes through chroma.
func (p *preview) refreshAll() {
	p.raw = p.buf.whole()

	if p.trunc { // it shows cut short, and takes no edits
		p.code = renderFile(p.path, cutLong(p.raw), lookDark)
	} else {
		shown := make([]string, len(p.buf.lines))
		for i := range shown {
			shown[i] = string(shownRunes(p.buf.line(i)))
		}

		if p.code != nil && p.code.path == p.path {
			p.code.set(shown)
		} else {
			p.code = highlightFile(p.path, shown, expandTabs(p.raw), lookDark)
		}
	}

	p.plain = make([][]rune, len(p.code.lines))
	for i, l := range p.code.lines {
		p.plain[i] = []rune(l)
	}

	p.recolored()
}

// recolored takes the lines p.code has now.
func (p *preview) recolored() {
	p.lines, p.numW, p.vis = p.code.styled, len(strconv.Itoa(len(p.plain))), nil
	p.src, p.srcPlain, p.mdLines, p.mdShown = p.lines, p.plain, nil, 0
	p.rehit()
}

// text is what the editor holds, the file's own content when it has no buffer.
func (p *preview) text() string {
	if p.buf != nil {
		return p.buf.whole()
	}

	return p.raw
}

// edit replaces the display range [a, z) with text and puts the cursor after
// it. It is the one path every change takes.
func (p *preview) edit(m *Model, a, z pos, text string) tea.Cmd {
	return p.editRaw(m, p.rawPos(a), p.rawPos(z), text)
}

// editRaw is edit in buffer coordinates, where a tab is one rune.
func (p *preview) editRaw(m *Model, a, z pos, text string) tea.Cmd {
	if !p.editable() {
		return nil
	}

	p.typed = true // VS Code cancels its word highlighter on every change
	if p.transient {
		m.pin()
	}

	a, z = p.buf.clamp(a), p.buf.clamp(z)
	if !posLE(a, z) {
		a, z = z, a
	}

	end := p.buf.apply(a, z, text, p.rawPos(p.at()))
	p.refresh(a.line, z.line+1, end.line+1)
	p.anchor = nil
	p.setCursor(m, p.dispPos(end))

	return nil
}

// setCursor puts the cursor inside the new text and scrolls to it.
func (p *preview) setCursor(m *Model, c pos) {
	p.cur = pos{max(min(c.line, p.lastLine()), 0), 0}
	if p.cur.line < len(p.plain) { // after a character typed text became a part of, not before the text
		p.cur.col = charEnd(p.plain[p.cur.line], c.col)
	}

	p.follow(m.pvW(), m.pvH())
}

// cutRange is the selection, or the cursor's line when there is none.
func (p *preview) cutRange() (a, z pos) {
	if a, z, ok := p.selection(); ok {
		return a, z
	}

	c := p.at()
	switch {
	case c.line < p.lastLine():
		return pos{c.line, 0}, pos{c.line + 1, 0}
	case c.line > 0: // the last line takes the newline before it with it
		return pos{c.line - 1, p.lineLen(c.line - 1)}, pos{c.line, p.lineLen(c.line)}
	}

	return pos{c.line, 0}, pos{c.line, p.lineLen(c.line)}
}

// indentOf is the leading whitespace of a buffer line, for auto-indent.
func indentOf(line []rune) string {
	for i, r := range line {
		if r != ' ' && r != '\t' {
			return string(line[:i])
		}
	}

	return string(line)
}

// editKey handles the keys that change the text; ok is false for the rest.
func (p *preview) editKey(m *Model, k tea.KeyPressMsg) (tea.Cmd, bool) {
	if !p.editable() {
		return nil, false
	}

	s := k.String()
	a, z, hasSel := p.selection()
	c := p.at()

	switch s {
	case "enter":
		if !hasSel {
			a, z = c, c
		}

		return p.edit(m, a, z, "\n"+indentOf(p.buf.line(a.line))), true

	case "shift+tab":
		return p.shiftLines(m, true), true

	case "tab":
		// Over whole lines tab indents them, inside one it types, as VS Code's.
		if hasSel && (a.line != z.line || a.col == 0 && z.col == p.lineLen(z.line)) {
			return p.shiftLines(m, false), true
		}

		if !hasSel {
			a, z = c, c
		}

		if spaces, _ := m.indentation(); spaces { // insert_spaces or the file's own: to the next tab stop
			return p.edit(m, a, z, strings.Repeat(" ", tabW-a.col%tabW)), true
		}

		return p.edit(m, a, z, "\t"), true

	case "backspace":
		if hasSel {
			return p.edit(m, a, z, ""), true
		}

		r := p.rawPos(c)
		switch {
		case r.col > 0:
			return p.editRaw(m, pos{r.line, charStart(p.buf.line(r.line), r.col-1)}, r, ""), true
		case r.line > 0:
			return p.editRaw(m, pos{r.line - 1, len(p.buf.line(r.line - 1))}, r, ""), true
		}

		return nil, true

	case "delete":
		if hasSel {
			return p.edit(m, a, z, ""), true
		}

		r := p.rawPos(c)
		switch {
		case r.col < len(p.buf.line(r.line)):
			return p.editRaw(m, r, pos{r.line, charEnd(p.buf.line(r.line), r.col+1)}, ""), true
		case r.line < len(p.buf.lines)-1:
			return p.editRaw(m, r, pos{r.line + 1, 0}, ""), true
		}

		return nil, true

	case "ctrl+z":
		return p.history(m, true), true
	case "ctrl+y", "ctrl+shift+z":
		return p.history(m, false), true
	case "ctrl+s":
		return p.save(m, false), true
	case "ctrl+d", "alt+shift+down": // VS Code's Copy Line Down; ⌃d is pando's old name for it
		return p.copyLines(m, 1), true
	case "alt+shift+up":
		return p.copyLines(m, -1), true
	case "ctrl+shift+k", "ctrl+shift+d":
		a, z := p.cutRange()
		return p.edit(m, a, z, ""), true

	case "alt+up", "alt+down":
		return p.moveLine(m, map[bool]int{true: -1, false: 1}[s == "alt+up"]), true
	case "ctrl+/", "ctrl+_": // some terminals send ⌃_ for ⌃/
		return p.toggleComment(m), true
	case "ctrl+x":
		a, z := p.cutRange()
		text := p.buf.textIn(p.rawPos(a), p.rawPos(z))

		return tea.Batch(setClipboard(text, ""), p.edit(m, a, z, "")), true
	}
	// Anything printable types, as it does in an editor.
	if k.Mod&^tea.ModShift == 0 && k.Text != "" {
		if !hasSel {
			a, z = c, c
		}

		return p.edit(m, a, z, k.Text), true
	}

	return nil, false
}

// history undoes or redoes one step and follows the cursor.
func (p *preview) history(m *Model, back bool) tea.Cmd {
	p.typed = true

	at, ok := map[bool]func() (pos, bool){true: p.buf.undo, false: p.buf.redo}[back]()
	if !ok {
		return flash(map[bool]string{true: "nothing to undo", false: "nothing to redo"}[back], false)
	}

	taken := map[bool][]edit{true: p.buf.redos, false: p.buf.undos}[back]
	e := taken[len(taken)-1] // what takes the step back
	p.refresh(e.a.line, e.a.line+strings.Count(e.text, "\n")+1, e.z.line+1)
	p.anchor = nil
	p.setCursor(m, p.dispPos(at))

	return nil
}

// moveLine swaps the cursor's line with the one above or below it.
func (p *preview) moveLine(m *Model, d int) tea.Cmd {
	c := p.at()

	to := c.line + d
	if to < 0 || to > p.lastLine() {
		return nil
	}

	here, there := string(p.buf.line(c.line)), string(p.buf.line(to))
	a, z := pos{min(c.line, to), 0}, pos{max(c.line, to), p.lineLen(max(c.line, to))}

	text := there + "\n" + here
	if d < 0 {
		text = here + "\n" + there
	}

	cmd := p.edit(m, a, z, text)
	p.setCursor(m, pos{to, c.col})

	return cmd
}

// copyLines duplicates the cursor's line, or every line the selection touches,
// as a block next to itself: VS Code's copyLinesUp/Down. The text is the same
// either way; down moves the selection onto the copy, up leaves it where it was.
func (p *preview) copyLines(m *Model, d int) tea.Cmd {
	a, z, ok := p.selection()
	if !ok {
		a, z = p.at(), p.at()
	} else if z.col == 0 && z.line > a.line { // as changedLines: a selection ending at column 0 leaves that line out
		z.line--
	}

	out := make([]string, 0, z.line-a.line+1)
	for i := a.line; i <= z.line; i++ {
		out = append(out, string(p.buf.line(i)))
	}

	anchor, cur := p.anchor, p.cur // edit clears the anchor
	end := pos{z.line, p.lineLen(z.line)}
	cmd := p.edit(m, end, end, "\n"+strings.Join(out, "\n"))

	if d > 0 {
		n := z.line - a.line + 1

		cur.line += n
		if anchor != nil {
			anchor = &pos{anchor.line + n, anchor.col}
		}
	}

	p.anchor = anchor
	p.setCursor(m, cur)

	return cmd
}

// sortLines sorts every line the selection touches, or the whole file without
// one: VS Code's Sort Lines Ascending. The selection stays on the sorted lines.
func (p *preview) sortLines(m *Model) tea.Cmd {
	a, z, ok := p.selection()
	if !ok {
		a, z = pos{}, pos{p.lastLine(), p.lineLen(p.lastLine())}
	}

	if z.col == 0 && z.line > a.line { // as changedLines: a selection ending at column 0 leaves that line out
		z.line--
	}

	out := make([]string, 0, z.line-a.line+1)
	for i := a.line; i <= z.line; i++ {
		out = append(out, string(p.buf.line(i)))
	}

	if slices.IsSorted(out) { // nothing to change, nothing to mark unsaved
		return nil
	}

	slices.Sort(out)

	anchor, cur := p.anchor, p.cur // edit clears the anchor
	cmd := p.edit(m, pos{a.line, 0}, pos{z.line, p.lineLen(z.line)}, strings.Join(out, "\n"))
	p.anchor = anchor
	p.setCursor(m, cur)

	return cmd
}

// save writes the file; a foreign write in the meantime asks first, and a
// buffer with no file yet asks where it goes.
func (p *preview) save(m *Model, force bool) tea.Cmd {
	if p.buf == nil {
		return nil
	}

	if p.untitled() {
		return m.saveAsPrompt(m.edIdx, nil)
	}

	if !p.buf.dirty && !force {
		return flash("no changes to save", false)
	}

	note := ""

	if m.st.Settings.FmtSave && m.canFormat(p.path) {
		if err := p.format(m); err != nil { // the file is saved unformatted, as VS Code saves it
			note = " — " + err.Error()
		}
	}

	switch err := p.buf.save(p.path, force); {
	case errors.Is(err, errChangedOnDisk):
		ways := p.own([]item{
			{label: "Overwrite it", run: func(m *Model) tea.Cmd { return m.pv.save(m, true) }},
			{label: "Reload and lose my edits", run: func(m *Model) tea.Cmd {
				m.pv.buf = nil
				return m.pv.load(m)
			}},
		})
		m.modal = newDialog(filepath.Base(p.path)+" changed on disk", append(ways, cancelItem())...)

		return nil

	case err != nil:
		return flash(err.Error(), true)
	}

	return tea.Batch(m.refreshGit(), flash("saved "+filepath.Base(p.path)+note, note != ""))
}
