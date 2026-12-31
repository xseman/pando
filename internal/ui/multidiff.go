package ui

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/git"
)

// A diff of several files, a commit's, a range's or what is not committed
// yet: the files one under another, each under a heading of its own.

// maxDiffRows are the rows such a diff shows of all its files; each shows
// maxPreviewLines at most, as in a diff of its own.
const maxDiffRows = 50000

// allName names the tab of everything uncommitted, VS Code's "Working Tree".
const allName = "Current changes"

// diffFile is one file of a diff that spans several.
type diffFile struct {
	entry      git.Entry // its path; in the uncommitted changes its letter and side too
	adds, dels int
	row, end   int // its heading and the row after its last, among those shown (compact)
}

// fileKey tells one file of a diff from the others across reloads: one
// staged in part is there twice.
type fileKey struct {
	path   string
	staged bool
}

func (f *diffFile) key() fileKey { return fileKey{f.entry.Path, f.entry.Staged} }

// diffBlock is a patch as rendered, kept for the next load: an agent writes
// one file, the others' rows stand.
type diffBlock struct {
	git.Patch

	limit      int // the rows it was cut to
	rows       diffRows
	cut        diffCut // rows with none of their gaps unfolded
	numW       int
	adds, dels int
}

// multi reports a diff that spans several files.
func (p *preview) multi() bool { return p.kind == pvShow || p.kind == pvAll }

// openAll opens every uncommitted change of repository root in one tab.
func (m *Model) openAll(root string) tea.Cmd {
	if root == "" {
		return flash("no git repository in this workspace", true)
	}

	return m.enterPreview(m.setPreview(preview{kind: pvAll, root: root, name: allName}))
}

// loadAll reads and renders every entry of st, what is uncommitted in p's
// repository; the message holds no lines when p shows just that. dark is the
// terminal's background.
func (msg *previewMsg) loadAll(p *preview, st git.Status, dark bool) {
	msg.fixed = p.fixed

	ps, err := git.Uncommitted(p.root, st, !msg.fixed)
	if err == nil && !msg.fixed && patchLines(ps) > maxPreviewLines {
		msg.fixed = true
		ps, err = git.Uncommitted(p.root, st, false)
	}

	if msg.err = err; err != nil {
		return
	}

	blocks := p.blocks
	if p.raw == "" { // a new look draws them all again
		blocks = nil
	} else if slices.EqualFunc(ps, blocks, func(a git.Patch, b diffBlock) bool { return a == b.Patch }) {
		return
	}

	msg.renderAll(ps, blocks, dark)
}

// renderAll fills the message with the blocks of ps, those in old taken from
// there.
func (msg *previewMsg) renderAll(ps []git.Patch, old []diffBlock, dark bool) {
	if len(ps) == 0 {
		msg.raw = noChanges
		msg.lines, msg.plain, msg.meta, msg.numW = render(pvAll, "", msg.raw, dark)

		return
	}

	had := make(map[git.Patch]*diffBlock, len(old))
	for i := range old {
		had[old[i].Patch] = &old[i]
	}

	msg.blocks, msg.files = make([]diffBlock, len(ps)), make([]diffFile, len(ps))
	rows, size := 0, 0

	for i, patch := range ps {
		limit := min(maxPreviewLines, max(maxDiffRows-rows, 0))

		b := had[patch]
		if b == nil || b.limit != limit || b.cut.whole != msg.fixed {
			b = new(renderPatch(patch, limit, msg.fixed, dark))
		}

		msg.blocks[i] = *b
		msg.files[i] = diffFile{entry: b.Entry, adds: b.adds, dels: b.dels}
		msg.numW = max(msg.numW, b.numW)
		rows, size = rows+len(b.rows.meta), size+len(patch.Text)
	}

	var raw strings.Builder

	raw.Grow(size)

	for i := range ps {
		raw.WriteString(ps[i].Text)
	}

	msg.raw = raw.String()
}

// parts are a diff's rows by file, those above its first apart.
func (msg *previewMsg) parts() []diffRows {
	var out []diffRows

	for i := range msg.blocks {
		out = append(out, msg.blocks[i].rows)
	}

	for from, to := 0, 0; from < len(msg.meta); from = to {
		for to++; to < len(msg.meta) && msg.meta[to].kind != 'f'; {
			to++
		}

		out = append(out, diffRows{msg.lines[from:to], msg.plain[from:to], msg.meta[from:to]})
	}

	return out
}

func patchLines(ps []git.Patch) (n int) {
	for i := range ps {
		n += strings.Count(ps[i].Text, "\n")
	}

	return n
}

// renderPatch is a patch's heading and at most limit rows under it, a last
// one saying when there are more. fixed is git's own cut, whole as it is.
func renderPatch(patch git.Patch, limit int, fixed, dark bool) diffBlock {
	b := diffBlock{Patch: patch, limit: limit}
	lines := parseDiff(expandTabs(strings.ReplaceAll(patch.Text, "\r", "")), "")
	lines[0].text = patch.Path

	for _, l := range lines {
		b.adds, b.dels = b.adds+b2i(l.kind == 'a'), b.dels+b2i(l.kind == 'd')
	}

	b.rows.lines, b.rows.plain, b.rows.meta, b.numW = renderDiff(cutLines(lines, limit+1), "", dark)
	b.cut = cutRows(b.rows, nil, fixed)

	return b
}

// filesIn are the files of a diff by its rows, one per name row.
func filesIn(plain []string, meta []lineMeta) []diffFile {
	var out []diffFile

	for i, l := range meta {
		if l.kind == 'f' {
			out = append(out, diffFile{entry: git.Entry{Path: plain[i]}})
		}

		if n := len(out) - 1; n >= 0 {
			out[n].adds, out[n].dels = out[n].adds+b2i(l.kind == 'a'), out[n].dels+b2i(l.kind == 'd')
		}
	}

	return out
}

// fileAts is where each file of a diff is in it.
func fileAts(files []diffFile) map[fileKey]int {
	out := make(map[fileKey]int, len(files))
	for i := range files {
		out[files[i].key()] = i
	}

	return out
}

// fileIn is where at has key, or its other side once a file is staged or
// unstaged whole.
func fileIn(at map[fileKey]int, key fileKey) (int, bool) {
	i, ok := at[key]
	if !ok {
		key.staged = !key.staged
		i, ok = at[key]
	}

	return i, ok
}

// moveFolds keeps the unfolded gaps and the folded files as they were when a
// reload brings other files among them: a gap knows its file by the names
// above it.
func (p *preview) moveFolds(files []diffFile) {
	shut, was, now := map[fileKey]bool{}, fileAts(p.files), fileAts(files)

	for key := range p.shut {
		i, ok := fileIn(now, key)
		if !ok {
			continue
		}

		to := files[i].key()
		if _, there := was[to]; to == key || !there { // not a side that was there, open, already
			shut[to] = true
		}
	}

	p.shut = shut
	open := p.open[:0:0]

	for _, g := range p.open {
		if g.file < 1 || g.file > len(p.files) {
			continue
		}

		if i, ok := fileIn(now, p.files[g.file-1].key()); ok {
			g.file = i + 1
			open = append(open, g)
		}
	}

	p.open = open
}

// fileAt is the file row n of a diff of several is in, -1 above the first.
// The blank row under a file is still its.
func (p *preview) fileAt(n int) int {
	i, ok := slices.BinarySearchFunc(p.files, n, func(f diffFile, n int) int { return f.row - n })

	return ifElse(ok, i, i-1)
}

// heading reports row n a file's heading.
func (p *preview) heading(n int) bool {
	return len(p.files) > 0 && n >= 0 && n < len(p.meta) && p.meta[n].kind == 'f'
}

// foldFile folds the file whose heading is on row n away under it, or shows
// it again, the heading in its place.
func (p *preview) foldFile(m *Model, n int) {
	key := p.files[p.fileAt(n)].key()
	shut := map[fileKey]bool{key: true}
	maps.Copy(shut, p.shut)

	if p.shut[key] {
		delete(shut, key)
	}

	p.selectTo(n, false)
	p.foldFiles(m, shut)
}

// foldFiles folds the files in shut and shows the others; a cursor in one
// that folds goes to its heading.
func (p *preview) foldFiles(m *Model, shut map[fileKey]bool) {
	loading := p.keep != nil

	p.keepPlace(m)
	p.shut = shut
	p.compact()
	p.rehit()
	p.rangeHi = 0

	if p.keep != nil {
		p.findAgain(m)
	}

	if loading { // for that load to find
		p.keepPlace(m)
	}
}

// foldAll is Collapse All and, without shut, Expand All.
func (p *preview) foldAll(m *Model, shut bool) {
	keys := map[fileKey]bool{}
	for i := 0; shut && i < len(p.files); i++ {
		keys[p.files[i].key()] = true
	}

	p.foldFiles(m, keys)
}

// overHeading is the row of the heading on line y of the view, -1 for
// another row and under the last.
func (p *preview) overHeading(m *Model, y int) int {
	rows := len(p.splitRows())
	if !p.split(m) {
		rows = len(p.rows(m.pvW()))
	}

	if y < 0 || y >= m.pvH() || p.top+y >= rows {
		return -1
	}

	if n := p.rowLine(m, p.top+y); p.heading(n) {
		return n
	}

	return -1
}

// fileRow draws the heading on row n, w cells wide, selected or lit under
// the mouse: the file's name before its folder, which side of the index its
// changes are on, and how many lines they add and delete.
func (p *preview) fileRow(n, w int, sel, hot bool) string {
	f := &p.files[p.fileAt(n)]

	bg := ifElse(hot, pal.hoverBg, pal.sectionBg)
	if sel {
		bg = pal.textSelBg
	}

	dir, name := path.Split(printable(f.entry.Path))

	note := strings.TrimSuffix(" "+dir, "/")
	if p.kind == pvAll {
		note = strings.TrimSuffix(note, " ") + " · " + sideOf(f.entry)
	}

	return row(w, bg, []seg{sg(" "+chevron(!p.shut[f.key()]), dim), iconSeg(name, false, false), sg(name, bold), sg(note, dim)},
		sg(fmt.Sprintf(" +%d", f.adds), fg(pal.diffAddMark)), sg(fmt.Sprintf(" −%d ", f.dels), fg(pal.diffDelMark)))
}

// sideOf is where an uncommitted change stands.
func sideOf(e git.Entry) string {
	switch {
	case e.Staged:
		return "staged"
	case e.Letter == 'U':
		return "untracked"
	case e.Letter == '!':
		return "merge conflict"
	}

	return "not staged"
}

// allSummary is what Current changes holds: how much of it is staged, and
// the lines it adds and deletes.
func (p *preview) allSummary() string {
	var staged, adds, dels int

	for i := range p.files {
		f := &p.files[i]
		staged, adds, dels = staged+b2i(f.entry.Staged), adds+f.adds, dels+f.dels
	}

	var sides string

	switch rest := len(p.files) - staged; {
	case len(p.files) == 0:
		return ""
	case rest == 0:
		sides = fmt.Sprintf("%d staged", staged)
	case staged == 0:
		sides = fmt.Sprintf("%d not staged", rest)
	default:
		sides = fmt.Sprintf("%d staged · %d not", staged, rest)
	}

	return fmt.Sprintf("%s   +%d −%d", sides, adds, dels)
}

// titlePart is a piece of what the tabs' row says of the open file; one with
// run is a button.
type titlePart struct {
	s, tip string
	run    func(m *Model) tea.Cmd
}

// titleParts are the pieces of the title, in order. Where the tabs leave no
// room for them all, what it says goes and the buttons stay, or none shows;
// one with no buttons is cut as it is drawn.
func (p *preview) titleParts(m *Model) []titlePart {
	_, context := p.label(m.ws)
	if p.page() {
		context = m.pageOf(p.kind).title(m)
	}

	buttons := p.conflictTitle()

	if p.ready && p.err == "" && len(p.files) > 1 {
		shut := len(p.shut) < len(p.files)
		buttons = append(buttons, titlePart{ifElse(shut, " Collapse all ", " Expand all "), ifElse(shut, "Collapse every file", "Expand every file") + " (space on a heading: one)", func(m *Model) tea.Cmd {
			m.pv.foldAll(m, shut)
			return nil
		}})
	}

	says := []titlePart{{s: " " + context + " "}}
	if context == "" {
		says = nil
	}

	if len(buttons) == 0 {
		return says
	}

	_, room := m.stripRoom()
	if tabs := m.editorTabs(); len(tabs) > 0 {
		t := tabs[len(tabs)-1]
		room -= t.x + t.w + 2 // the box of the one in front, and a blank
	}

	for _, out := range [][]titlePart{append(says, buttons...), buttons} {
		if titleW(out) <= room {
			return out
		}
	}

	return nil
}

func titleW(parts []titlePart) (w int) {
	for _, t := range parts {
		w += strWidth(t.s)
	}

	return w
}

// titleAt is the button of the title at column x of the tabs' row, counted
// as stripMouse counts it.
func (p *preview) titleAt(m *Model, x int) (titlePart, bool) {
	parts := p.titleParts(m)
	_, end := m.stripRoom()
	at := end - titleW(parts) // it ends at the buttons after the tabs

	for _, t := range parts {
		if at += strWidth(t.s); x < at {
			return t, x >= at-strWidth(t.s) && t.run != nil
		}
	}

	return titlePart{}, false
}
