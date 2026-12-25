package ui

import (
	"fmt"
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

// renderAll fills the message with the rows of ps, those of a patch in old
// taken from there.
func (msg *previewMsg) renderAll(ps []git.Patch, old []diffBlock, dark bool) {
	if len(ps) == 0 {
		msg.raw = noChanges
		msg.lines, msg.plain, msg.meta, msg.numW = render(pvAll, "", msg.raw, dark)

		return
	}

	had := map[git.Patch]diffBlock{}
	for _, b := range old {
		had[b.Patch] = b
	}

	var raw strings.Builder

	for _, patch := range ps {
		limit := min(maxPreviewLines, max(maxDiffRows-len(msg.meta), 0))

		b, ok := had[patch]
		if !ok || b.limit != limit {
			b = renderPatch(patch, limit, dark)
		}

		raw.WriteString(patch.Text)

		msg.blocks = append(msg.blocks, b)
		msg.files = append(msg.files, diffFile{entry: b.Entry, adds: b.adds, dels: b.dels})
		msg.numW = max(msg.numW, b.numW)
		msg.lines = append(msg.lines, b.rows.lines...)
		msg.plain = append(msg.plain, b.rows.plain...)
		msg.meta = append(msg.meta, b.rows.meta...)
	}

	msg.raw = raw.String()
}

func patchLines(ps []git.Patch) (n int) {
	for i := range ps {
		n += strings.Count(ps[i].Text, "\n")
	}

	return n
}

// renderPatch is a patch's heading and at most limit rows under it, a last
// one saying when there are more.
func renderPatch(patch git.Patch, limit int, dark bool) diffBlock {
	b := diffBlock{Patch: patch, limit: limit}
	lines := parseDiff(expandTabs(strings.ReplaceAll(patch.Text, "\r", "")), "")
	lines[0].text = patch.Path

	for _, l := range lines {
		b.adds, b.dels = b.adds+b2i(l.kind == 'a'), b.dels+b2i(l.kind == 'd')
	}

	if len(lines) > limit+1 {
		lines = append(lines[:limit+1:limit+1], diffLine{lineMeta{kind: 'p'}, fmt.Sprintf("[%d more lines]", len(lines)-limit-1)})
	}

	b.rows.lines, b.rows.plain, b.rows.meta, b.numW = renderDiff(lines, "", dark)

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

// moveGaps keeps the unfolded gaps with their files when a reload brings
// others among them: a gap knows its file by the names above it.
func (p *preview) moveGaps(files []diffFile) {
	open := p.open[:0:0]

	for _, g := range p.open {
		if g.file < 1 || g.file > len(p.files) {
			continue
		}

		key := p.files[g.file-1].key()
		if i := slices.IndexFunc(files, func(f diffFile) bool { return f.key() == key }); i >= 0 {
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
	return n >= 0 && n < len(p.meta) && p.meta[n].kind == 'f'
}

// fileRow draws the heading on row n, w cells wide, lit under the mouse: the
// file's name before its folder, which side of the index its changes are on,
// and how many lines they add and delete.
func (p *preview) fileRow(n, w int, hot bool) string {
	f := &p.files[p.fileAt(n)]
	dir, name := path.Split(printable(f.entry.Path))

	note := strings.TrimSuffix(" "+dir, "/")
	if p.kind == pvAll {
		note = strings.TrimSuffix(note, " ") + " · " + sideOf(f.entry)
	}

	return row(w, ifElse(hot, pal.hoverBg, pal.sectionBg),
		[]seg{sg(" ", plain), iconSeg(name, false, false), sg(name, bold), sg(note, dim)},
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
