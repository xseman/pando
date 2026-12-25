package ui

import (
	"cmp"
	"context"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/proto"
)

type exNode struct {
	path, name string
	depth      int
	dir        bool
}

type explorer struct {
	root     string
	expanded map[string]bool
	nodes    []exNode
	tree     outline // nodes by their parents
	// open and found are what nodes were last made from: the unfolded folders
	// in tree order, or what the filter found. A rebuild that comes to the same
	// leaves nodes alone.
	open  []*folder
	found *fileFilter
	read  map[string]*folder // open by path
	l     list
	deco  map[string]byte
	// clip is what Cut or Copy took for Paste, VS Code's explorer clipboard:
	// pando's own, not the system's, and kept across workspaces.
	clip []string
	cut  bool
	// marked are the rows selected with the cursor's, VS Code's
	// multi-selection: ctrl+click adds or drops one, shift+click and
	// shift+↑↓ mark a run from anchor. Empty, the cursor's row is the
	// selection.
	marked map[string]bool
	anchor string
	rows   memo[exRow, string] // the rows drawn in this frame and the last
	// remote is a host's folders as its pando listed them, read again each
	// tick off the UI loop (relist); gen counts the changes made here that
	// drop it, so a relist begun before one is not taken.
	remote  map[string][]proto.DirEntry
	gen     int
	listing bool // a relist is under way
}

// exRow is what a row of Files is drawn from: a row drawn from the same is
// the one drawn last.
type exRow struct {
	n                 exNode
	open, faded       bool // a folder unfolded; a file cut, faded until pasted
	letter            byte // its git status's
	pc                ink
	pn                string // its problems' color and count
	sel, focus, hover bool
	lit               int // the active guide's level on the row, -1 off its run
	rw, gen           int // the row's width; lookGen, the palette and icons
}

// folder is what an unfolded folder shows: its folders first, then its files.
type folder struct {
	path   string
	nodes  []exNode
	dirs   int       // the first of nodes that are folders
	mod    time.Time // settled
	hidden bool      // read with the hidden files
}

// fileFilter is what a filter found in the index: the files whose name
// matches, or whose path does when the query has a slash.
type fileFilter struct {
	q      string
	files  []string // the index
	hidden bool
	paths  []string
	next   int         // the index is searched up to here
	nodes  []exNode    // paths under their directories, once shown
	wider  *fileFilter // what a shorter query found, for the letter taken back
}

// ponytail: filter matches stop here; a narrower query shows the rest.
const maxFilterMatches = 2000

func (e *explorer) setRoot(m *Model, root string) {
	*e = explorer{root: root, expanded: map[string]bool{}, l: list{sel: -1}, clip: e.clip, cut: e.cut}
	e.rebuild(m)
}

// rebuild reads every expanded directory that changed, keeping the selection
// by path. With a Ctrl+F query it shows the matching files of the whole
// workspace under their directories instead.
func (e *explorer) rebuild(m *Model) {
	var (
		open []*folder
		hits *fileFilter
	)

	switch q := m.query(viewFiles); {
	case !m.viewOn(viewFiles): // no tree to read the folders for
	case q != "":
		hits = e.filtered(m, q)
	default:
		open = e.unfold(m, make([]*folder, 0, len(e.open)+1), e.root, 0)
	}

	if hits != e.found || !slices.Equal(open, e.open) {
		e.open, e.found = open, hits
		e.relay()
	}

	e.l.clamp(len(e.nodes), m.bodyH(viewFiles))
}

// relay lays nodes out anew from open or found.
func (e *explorer) relay() {
	selPath := ""
	if n := e.selected(); n != nil {
		selPath = n.path
	}

	e.nodes = e.nodes[:0]
	e.read = make(map[string]*folder, len(e.open))

	switch {
	case e.found != nil:
		if e.found.nodes == nil {
			e.found.lay(e.root)
		}

		e.nodes = append(e.nodes, e.found.nodes...)

	case len(e.open) > 0:
		e.lay(e.open)
	}

	e.tree = outlineOf(e.tree, len(e.nodes), e.depth)

	if selPath != "" {
		e.l.sel = slices.IndexFunc(e.nodes, func(n exNode) bool { return n.path == selPath })
	}
}

// depth is how deep row i is in the tree.
func (e *explorer) depth(i int) int { return e.nodes[i].depth }

// unfold appends folder dir and the unfolded ones in it to open, in the order
// the tree shows them.
func (e *explorer) unfold(m *Model, open []*folder, dir string, depth int) []*folder {
	f := e.folder(m, dir, depth)
	open = append(open, f)

	for _, n := range f.nodes[:f.dirs] {
		if e.expanded[n.path] {
			open = e.unfold(m, open, n.path, depth+1)
		}
	}

	return open
}

// lay appends the rows of the first of open, the folders unfolded in it under
// their own, and is the ones left.
func (e *explorer) lay(open []*folder) []*folder {
	f, open := open[0], open[1:]
	e.read[f.path] = f
	from := 0

	for i, n := range f.nodes[:f.dirs] {
		if e.expanded[n.path] {
			e.nodes = append(e.nodes, f.nodes[from:i+1]...)
			from = i + 1
			open = e.lay(open)
		}
	}

	e.nodes = append(e.nodes, f.nodes[from:]...)

	return open
}

// modGrain is how coarse a file system may keep a folder's time.
const modGrain = 2 * time.Second

// settled is mod, the time of a folder read at now, if what is in the folder
// stays as it was as long as the time does; else zero: one changed that
// recently may change again without another time.
func settled(mod, now time.Time) time.Time {
	if now.Sub(mod) <= modGrain {
		return time.Time{}
	}

	return mod
}

// folder is what folder dir shows, the one shown now unless it changed.
func (e *explorer) folder(m *Model, dir string, depth int) *folder {
	was := e.read[dir]
	f := &folder{path: dir, hidden: m.st.Settings.Hidden}

	if host, _ := proto.SplitHost(dir); host != "" {
		f.nodes = e.hostNodes(m, dir, depth)
	} else {
		now := time.Now()

		st, err := os.Stat(dir)
		if err == nil && was != nil && was.hidden == f.hidden && !was.mod.IsZero() && was.mod.Equal(st.ModTime()) {
			return was
		}

		var links bool // to a folder or a file, which may change on its own

		f.nodes, links = localNodes(m, dir, depth)
		if err == nil && !links {
			f.mod = settled(st.ModTime(), now)
		}
	}

	slices.SortFunc(f.nodes, func(a, b exNode) int {
		return cmp.Or(b2i(b.dir)-b2i(a.dir), compareFold(a.name, b.name))
	})

	if was != nil && slices.Equal(was.nodes, f.nodes) {
		was.mod, was.hidden = f.mod, f.hidden
		return was
	}

	for f.dirs < len(f.nodes) && f.nodes[f.dirs].dir {
		f.dirs++
	}

	return f
}

// hostWait is how long a host's folder is waited for before Files
// draws without it.
const hostWait = 3 * time.Second

// hostNodes are host folder dir's files and folders, read through its pando
// the first time it shows (remote), then by relist.
// shortcut: the read holds the frame for a round trip to the host, hostWait
// at most; a folder that took longer shows empty until the next relist.
func (e *explorer) hostNodes(m *Model, dir string, depth int) []exNode {
	ents, ok := e.remote[dir]
	if !ok {
		if err := callHost(dir, "fs.list", map[string]string{"path": dir}, &ents); err != nil {
			m.flash(err.Error(), true)
		}

		if e.remote == nil {
			e.remote = map[string][]proto.DirEntry{}
		}

		e.remote[dir] = ents
	}

	nodes := make([]exNode, 0, len(ents))
	for _, ent := range ents {
		if ent.Name == ".git" || (!m.st.Settings.Hidden && strings.HasPrefix(ent.Name, ".")) {
			continue
		}

		nodes = append(nodes, exNode{path: dir + "/" + ent.Name, name: ent.Name, depth: depth, dir: ent.Dir})
	}

	return nodes
}

// forget drops what a host's folders were read as: a change made here
// shows at once, not at the next relist. Local ones are read again as well.
func (e *explorer) forget() {
	e.remote, e.read = nil, nil
	e.gen++
}

// relist reads again the host folders on screen and those of the host
// files open, off the UI loop: what an agent there changes shows as a
// change here does, within a tick.
func (e *explorer) relist(m *Model) tea.Cmd {
	var dirs []string

	if host, _ := proto.SplitHost(e.root); host != "" {
		for _, f := range e.open {
			dirs = append(dirs, f.path)
		}
	}

	m.eachGroup(func() {
		if m.pv.kind == pvFile && onHost(m.pv.path) {
			dirs = append(dirs, filepath.Dir(m.pv.path))
		}
	})

	if e.listing || len(dirs) == 0 {
		return nil
	}

	slices.Sort(dirs)

	dirs = slices.Compact(dirs)
	gen := e.gen
	e.listing = true

	return func() tea.Msg {
		got := relistedMsg{gen: gen, dirs: map[string][]proto.DirEntry{}}

		for _, d := range dirs {
			var ents []proto.DirEntry
			if proto.Call("fs.list", map[string]string{"path": d}, &ents) == nil { // one that failed keeps what it was
				got.dirs[d] = ents
			}
		}

		return got
	}
}

// relistedMsg is what relist read, begun at Files' gen.
type relistedMsg struct {
	gen  int
	dirs map[string][]proto.DirEntry
}

// relisted takes what relist read, unless a change here came after it.
func (e *explorer) relisted(m *Model, msg relistedMsg) {
	e.listing = false
	if msg.gen != e.gen {
		return
	}

	if e.remote == nil {
		e.remote = map[string][]proto.DirEntry{}
	}

	maps.Copy(e.remote, msg.dirs)
	e.rebuild(m)
}

// hostStamp is a host file's time and size as its folder was last listed.
func (e *explorer) hostStamp(path string) (time.Time, int64) {
	for _, ent := range e.remote[filepath.Dir(path)] {
		if ent.Name == filepath.Base(path) {
			return ent.Mod.UTC(), ent.Size // a +05:30 decoded twice is two zones: == would never hold
		}
	}

	return time.Time{}, 0
}

// reread is Refresh: the folders read again, a host's too, and git asked.
func (e *explorer) reread(m *Model) tea.Cmd {
	e.forget()
	e.rebuild(m)

	return m.refreshGit()
}

// localNodes are folder dir's files and folders on this machine; links reports
// symbolic links among them.
func localNodes(m *Model, dir string, depth int) (nodes []exNode, links bool) {
	ents, _ := os.ReadDir(dir)

	nodes = make([]exNode, 0, len(ents))
	for _, ent := range ents {
		name := ent.Name()
		if name == ".git" || (!m.st.Settings.Hidden && strings.HasPrefix(name, ".")) {
			continue
		}

		p := filepath.Join(dir, name)

		isDir := ent.IsDir()
		if ent.Type()&os.ModeSymlink != 0 {
			links = true

			if st, err := os.Stat(p); err == nil {
				isDir = st.IsDir()
			}
		}

		nodes = append(nodes, exNode{path: p, name: name, depth: depth, dir: isDir})
	}

	return nodes, links
}

// filtered are the index files whose name matches q (the whole path when q
// contains a slash), nil while the index is still loading.
func (e *explorer) filtered(m *Model, q string) *fileFilter {
	if m.index.ws != e.root {
		return nil
	}

	f := &fileFilter{q: q, files: m.index.files, hidden: m.st.Settings.Hidden}
	from := e.found

	for from != nil && !from.narrows(f) {
		from = from.wider
	}

	if from != nil {
		if from.q == q {
			return from
		}

		f.wider, f.next = from, from.next
		f.take(from.paths)
	}

	f.next += f.take(f.files[f.next:])

	return f
}

// narrows reports that o finds nothing in the same index that f does not.
func (f *fileFilter) narrows(o *fileFilter) bool {
	return sameSlice(f.files, o.files) && f.hidden == o.hidden &&
		(f.q == o.q || strings.HasPrefix(o.q, f.q) && strings.Trim(f.q, fuzzySeps) != "" && // separators alone match themselves
			strings.Contains(f.q, "/") == strings.Contains(o.q, "/"))
}

// take adds what matches of files until there are maxFilterMatches, and is how
// many of them it looked at.
func (f *fileFilter) take(files []string) int {
	byPath := strings.Contains(f.q, "/")

	for i, p := range files {
		if len(f.paths) == maxFilterMatches {
			return i
		}

		if fuzzy(f.q, ifElse(byPath, p, filepath.Base(p))) < 0 {
			continue
		}

		if f.hidden || !strings.HasPrefix(p, ".") && !strings.Contains(p, "/.") {
			f.paths = append(f.paths, p)
		}
	}

	return len(files)
}

// lay makes nodes of the paths found in folder root.
func (f *fileFilter) lay(root string) {
	files, root := f.paths, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator)

	size := 0
	for _, p := range files {
		size += len(root) + len(p)
	}

	var b strings.Builder // the paths' text, in one piece

	b.Grow(size)

	for _, p := range files {
		b.WriteString(root)
		b.WriteString(p)
	}

	text := filepath.FromSlash(b.String())

	paths := make([]string, len(files))
	for i, p := range files {
		paths[i], text = text[:len(root)+len(p)], text[len(root)+len(p):]
	}

	f.nodes = make([]exNode, 0, len(files)+len(files)/8) // and some directories

	var walk func(t *ptree, depth int)

	walk = func(t *ptree, depth int) {
		for _, d := range t.dirs {
			path := paths[d.first()][:len(root)+len(d.path)]
			f.nodes = append(f.nodes, exNode{path: path, name: t.name(d.path), depth: depth, dir: true})
			walk(d, depth+1)
		}

		for _, i := range t.files {
			f.nodes = append(f.nodes, exNode{path: paths[i], name: t.name(files[i]), depth: depth})
		}
	}
	walk(buildTree(len(files), func(i int) string { return files[i] }), 0)
}

func (e *explorer) selected() *exNode {
	if e.l.sel >= 0 && e.l.sel < len(e.nodes) {
		return &e.nodes[e.l.sel]
	}

	return nil
}

// picks are the selected paths in tree order, the marked rows or else the
// cursor's; one under a picked folder goes with it, so it is left out.
func (e *explorer) picks() []string {
	var paths []string

	for _, n := range e.nodes {
		if !e.marked[n.path] {
			continue
		}

		if len(paths) > 0 && strings.HasPrefix(n.path, paths[len(paths)-1]+string(filepath.Separator)) {
			continue
		}

		paths = append(paths, n.path)
	}

	if n := e.selected(); len(paths) == 0 && n != nil {
		paths = []string{n.path}
	}

	return paths
}

// mark adds row i to the selection or drops it from it, ctrl+click's; the
// cursor goes there.
func (e *explorer) mark(i int) {
	if len(e.marked) == 0 && e.l.sel >= 0 && e.l.sel < len(e.nodes) {
		e.marked = map[string]bool{e.nodes[e.l.sel].path: true}
	}

	if e.marked == nil {
		e.marked = map[string]bool{}
	}

	p := e.nodes[i].path
	if e.marked[p] {
		delete(e.marked, p)
	} else {
		e.marked[p] = true
	}

	e.l.sel, e.anchor = i, p
}

// markRun selects the rows from the anchor's to i, shift's, and puts the
// cursor on i. With no selection yet the run starts at the cursor.
func (e *explorer) markRun(i int) {
	if n := e.selected(); len(e.marked) == 0 && n != nil {
		e.anchor = n.path
	}

	a := slices.IndexFunc(e.nodes, func(n exNode) bool { return n.path == e.anchor })
	if a < 0 {
		a = i
	}

	e.marked = map[string]bool{}
	for j := min(a, i); j <= max(a, i); j++ {
		e.marked[e.nodes[j].path] = true
	}

	e.l.sel = i
}

// pickedName names paths in a message: the one's name, or how many.
func pickedName(paths []string) string {
	if len(paths) == 1 {
		return filepath.Base(paths[0])
	}

	return plural(len(paths), "item")
}

// copyEach puts paths on the clipboard as f gives each, one a line.
func copyEach(paths []string, f func(string) string) tea.Cmd {
	lines := make([]string, len(paths))
	for i, p := range paths {
		lines[i] = f(p)
	}

	text := strings.Join(lines, "\n")

	done := "copied " + text
	if len(lines) > 1 {
		done = "copied " + plural(len(lines), "path")
	}

	return setClipboard(text, done)
}

// relative is path from the worktree in view, as Copy Relative Path has it.
func (m *Model) relative(path string) string {
	rel, _ := filepath.Rel(m.ws, path)
	return rel
}

// reveal expands the ancestors of path and selects it.
func (e *explorer) reveal(m *Model, path string) {
	if !strings.HasPrefix(path, e.root+string(filepath.Separator)) {
		return
	}

	for d := filepath.Dir(path); len(d) > len(e.root); d = filepath.Dir(d) {
		e.expanded[d] = true
	}

	e.rebuild(m)

	e.marked = nil

	for i, n := range e.nodes {
		if n.path == path {
			e.l.sel = i
			e.snap(m)
		}
	}
}

// autoReveal selects path in Files, its folders unfolded, as VS Code's
// explorer.autoReveal. The view in front stays:
// alt+e finds the file selected.
func (m *Model) autoReveal(path string) {
	if n := m.ex.selected(); n == nil || n.path != path { // shown already: arrowing through previews rebuilds nothing
		m.ex.reveal(m, path)
	}
}

// rootRow heads the file tree: the project, and the checkout the tree is of.
func (m *Model) rootRow(w int) string {
	name := m.projectName()
	left := []seg{sg(" "+name, bold)}

	ws, room := m.workspace(m.ws), w-strWidth(name)-6 // as headRow's
	if ws == nil || ws.Branch == "" || room < 4 {
		return row(w, 0, left)
	}

	return row(w, 0, left, sg(wtGlyph(*ws).s()+" "+truncate(ws.Branch, room, "…")+" ", dim))
}

// sticky is the folder drawn over the tree's first line once the tree scrolls
// into it, as Sessions' heading is: the one the row on the line below is in, -1
// when that is in view, at the top or in a short view. The row it covers
// scrolls on unseen.
func (e *explorer) sticky(h int) int {
	top := e.l.top
	if top == 0 || h < 4 || top+1 >= len(e.nodes) {
		return -1
	}

	up := int(e.tree[top+1])

	return ifElse(up < top, up, -1)
}

// snap scrolls the selection into view, not under the sticky folder either.
func (e *explorer) snap(m *Model) {
	h := m.bodyH(viewFiles)
	e.l.snap(h)

	if e.l.top == e.l.sel && e.sticky(h) >= 0 {
		e.l.top--
	}
}

func (e *explorer) lines(m *Model, w, h int) []string {
	filtering := m.query(viewFiles) != ""
	hover := m.hoverRow(viewFiles)
	e.l.bar = m.barState("list:files")
	focused := m.focused(viewFiles)

	e.l.clamp(len(e.nodes), h)
	e.rows.frame()

	top, stick := e.l.top, e.sticky(h)
	ag := e.tree.guide(e.l.sel, top, h, e.depth)

	return e.l.render(w, h, len(e.nodes), func(i, rw int) string {
		y := i - top
		if y == 0 && stick >= 0 {
			i = stick
		}

		n := e.nodes[i]
		k := exRow{
			n: n, open: filtering || e.expanded[n.path], faded: e.cut && slices.Contains(e.clip, n.path), letter: e.deco[n.path],
			sel: e.marked[n.path] || i == e.l.sel && len(e.marked) == 0, hover: y == hover, lit: ag.level(i), rw: rw, gen: lookGen,
		}
		k.focus = k.sel && focused // a selected row's color: every marked row's, not the cursor's alone
		k.pc, k.pn = m.probDecoFor(n.path)

		return e.rows.get(k, func() string { return m.drawExRow(k) })
	})
}

// drawExRow draws a row of Files from k.
func (m *Model) drawExRow(k exRow) string {
	n := k.n
	bg, name := m.rowColors(viewFiles, k.sel, k.hover)

	chev := "  "
	if n.dir {
		chev = chevron(k.open)
	}

	var right []seg

	switch letter := k.letter; {
	case letter == 'I':
		name = name.Foreground(pal.ignored)
	case letter == '*' || (n.dir && letter != 0):
		name = name.Foreground(pal.modified)
		right = []seg{sg("● ", fg(pal.modified))}

	case letter != 0:
		name = name.Foreground(statusColor(letter))
		right = []seg{sg(string(letter)+" ", fg(statusColor(letter)))}
	}

	if k.pc != 0 { // VS Code's problems: the name in their color, a file's count
		name = name.Foreground(k.pc)

		if k.pn != "" {
			right = append([]seg{sg(k.pn+" ", fg(k.pc))}, right...)
		}
	}

	if k.faded { // faded until it is pasted, as VS Code's
		name = name.Foreground(pal.ignored)
	}

	// VS Code's indent guides, one under each open folder's chevron, the
	// active one lit.
	if right != nil { // a cut name stays clear of the letter
		right = append([]seg{sg(" ", plain)}, right...)
	}

	left := appendGuides(append(make([]seg, 0, 8), sg(" ", dim)), n.depth, k.lit)
	left = append(left, sg(chev, dim), iconSeg(n.name, n.dir, k.open), sg(n.name, name))

	return row(k.rw, bg, left, right...)
}

// collapseAll folds every directory and scrolls to the top.
func (e *explorer) collapseAll(m *Model) {
	e.expanded, e.l.top = map[string]bool{}, 0
	e.rebuild(m)
}

// toggle folds a directory; a filtered tree always shows every match.
func (e *explorer) toggle(m *Model, n *exNode) {
	if m.query(viewFiles) != "" {
		return
	}

	e.expanded[n.path] = !e.expanded[n.path]
	e.rebuild(m)
}

// target is the directory new entries are created in.
func (e *explorer) target() string {
	n := e.selected()
	switch {
	case n == nil:
		return e.root
	case n.dir:
		return n.path
	}

	return filepath.Dir(n.path)
}

// move moves the selection d rows and scrolls to it.
func (e *explorer) move(m *Model, d int) {
	e.l.move(d, len(e.nodes), m.bodyH(viewFiles))
	e.snap(m)
}

func (e *explorer) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	h, cnt := m.bodyH(viewFiles), len(e.nodes)
	n := e.selected()

	if slices.Contains([]string{"up", "k", "down", "j", "pgup", "pgdown", "g", "home", "G", "end"}, k.String()) {
		e.marked = nil
	}

	switch k.String() {
	case "shift+up", "shift+down":
		if n == nil {
			return nil
		}

		e.markRun(max(0, min(cnt-1, e.l.sel+map[bool]int{true: -1, false: 1}[k.String() == "shift+up"])))
		e.snap(m)

	case "up", "k":
		e.move(m, -1)
	case "down", "j":
		e.move(m, 1)
	case "pgup":
		e.move(m, -h)
	case "pgdown":
		e.move(m, h)
	case "g", "home":
		e.move(m, -cnt)
	case "G", "end":
		e.move(m, cnt)
	case "enter", "space": // ⏎ goes into the file, space shows it and stays here
		if n != nil && n.dir {
			e.toggle(m, n)
		} else if n != nil {
			cmd := m.openFile(n.path, true)
			if k.String() == "enter" && m.showsPreview() {
				m.focus = onMain
			}

			return cmd
		}

	case "l", "right":
		if n != nil && n.dir && !e.expanded[n.path] {
			e.toggle(m, n)
		} else if n != nil && !n.dir {
			return m.openFile(n.path, true)
		}

	case "h", "left":
		if n == nil {
			return nil
		}

		if n.dir && e.expanded[n.path] && m.query(viewFiles) == "" {
			e.toggle(m, n)
			return nil
		}

		if up := int(e.tree[e.l.sel]); up >= 0 {
			e.l.sel = up
			e.snap(m)
		}

	case "r":
		return e.reread(m)

	case "C":
		e.collapseAll(m)
	case ".":
		return m.setSettings(map[string]any{"hidden": !m.st.Settings.Hidden})
	case "m":
		return e.menu(m, 0, h/2)
	default:
		if a := e.action(k.String()); a != nil {
			return a(m)
		}
	}

	return nil
}

// hostActions are Files' actions on a host's files, through its
// pando (hostfs.go); the rest say they are not there yet.
var hostActions = []string{"n", "N", "R", "f2", "D", "delete", "c", "y", "Y"}

// action maps the shared key/menu actions on the selected node.
func (e *explorer) action(key string) func(m *Model) tea.Cmd {
	// A host's worktree is box:/path: as a local path it would make files
	// in this machine's working directory.
	if host, _ := proto.SplitHost(e.root); host != "" && !slices.Contains(hostActions, key) {
		return func(*Model) tea.Cmd { return flash("not on "+host+"'s files yet", true) }
	}

	n, dir := e.selected(), e.target()

	switch key {
	case "n", "N":
		folder := key == "N"

		title := "New file in "
		if folder {
			title = "New folder in "
		}

		return func(m *Model) tea.Cmd {
			rel, _ := filepath.Rel(m.ws, dir)
			m.modal = newPrompt(title+rel, "", func(m *Model, v string) tea.Cmd {
				if v == "" {
					return nil
				}

				p := filepath.Join(dir, v)

				create := createFile
				if folder {
					create = mkdirAll
				}

				if err := create(p); err != nil {
					return flash(err.Error(), true)
				}

				e.forget() // a host's folders show it
				e.expanded[dir] = true
				e.reveal(m, p)

				if !folder {
					return m.enterPreview(m.openFile(p, false))
				}

				return nil
			})

			return nil
		}

	case "F":
		return func(m *Model) tea.Cmd { return m.findInFolder(dir) }
	case "ctrl+v":
		if len(e.clip) == 0 {
			return nil
		}

		from, cut := e.clip, e.cut

		return func(*Model) tea.Cmd {
			pastes := make([]tea.Cmd, len(from))
			for i, p := range from {
				pastes[i] = pasteFile(p, dir, cut)
			}

			return tea.Sequence(pastes...) // one after another: two of one name take copyName's in turn
		}
	}

	// With nothing selected the root answers what can apply to it.
	path, name, isDir := e.root, filepath.Base(e.root), true
	if n != nil {
		path, name, isDir = n.path, n.name, n.dir
	}

	paths := e.picks()
	if len(paths) == 0 {
		paths = []string{e.root}
	}

	switch key {
	case "c":
		return func(*Model) tea.Cmd { return copyEach(paths, filepath.Base) }
	case "y":
		return func(*Model) tea.Cmd { return copyEach(paths, func(p string) string { return p }) }
	case "O":
		// The root opens itself: the parent would hide it among its siblings.
		// ponytail: opens the folder without selecting the entry in it;
		// org.freedesktop.FileManager1.ShowItems (open -R on macOS) would.
		folder := filepath.Dir(path)
		if n == nil {
			folder = path
		}

		return func(*Model) tea.Cmd {
			if err := openExternal(folder); err != nil {
				return flash("open: "+err.Error(), true)
			}

			return nil
		}
	}

	if n == nil {
		return nil
	}

	switch key {
	case "R", "f2":
		return func(m *Model) tea.Cmd {
			m.modal = newPrompt("Rename", filepath.Base(path), func(m *Model, v string) tea.Cmd {
				if v == "" || v == filepath.Base(path) {
					return nil
				}

				to := filepath.Join(filepath.Dir(path), v)
				there, err := exists(to)

				switch {
				case err != nil:
					return flash(err.Error(), true)
				case there:
					return flash(v+" already exists", true)
				}

				if err := rename(path, to); err != nil {
					return flash(err.Error(), true)
				}

				e.forget()
				e.reveal(m, to)

				return tea.Batch(m.followMove(path, to), m.refreshGit())
			})

			// VS Code's rename selects the name up to its extension, a dotfile's whole.
			name := filepath.Base(path)

			stem := strings.TrimSuffix(name, filepath.Ext(name))
			if stem == "" {
				stem = name
			}

			m.modal.input.selected = true
			m.modal.input.SetCursor(len([]rune(stem)))

			return nil
		}

	case "D", "delete":
		return func(m *Model) tea.Cmd {
			m.modal = newDialog("Delete "+pickedName(paths)+"?",
				item{label: "Delete permanently", run: func(m *Model) tea.Cmd {
					var err error

					for _, p := range paths {
						if err = removeAll(p); err != nil {
							break
						}
					}

					e.marked = nil
					e.forget()
					e.rebuild(m)

					if err != nil { // the ones before it are gone: the tree shows which
						return tea.Batch(flash(err.Error(), true), m.refreshGit())
					}

					return tea.Batch(flash("deleted "+pickedName(paths), false), m.refreshGit())
				}},
				cancelItem())

			return nil
		}

	case "d":
		return func(m *Model) tea.Cmd {
			m.modal = newPrompt("Duplicate "+name+" as", copyName(path, isDir), func(_ *Model, v string) tea.Cmd {
				if v == "" {
					return nil
				}

				to := filepath.Join(filepath.Dir(path), v)
				if to == path || strings.HasPrefix(to, path+string(filepath.Separator)) {
					return flash("cannot duplicate "+name+" into itself", true)
				}

				if _, err := os.Lstat(to); err == nil {
					return flash(v+" already exists", true)
				}

				return func() tea.Msg {
					if err := duplicate(path, to); err != nil {
						return flashMsg{"duplicate: " + err.Error(), true}
					}

					return fileOpMsg{to, "duplicated as " + filepath.Base(to), ""}
				}
			})

			return nil
		}

	case "ctrl+x", "ctrl+c":
		cut := key == "ctrl+x"
		verb := map[bool]string{true: "cut ", false: "copied "}[cut]

		return func(*Model) tea.Cmd {
			e.clip, e.cut = paths, cut
			return flash(verb+pickedName(paths)+" · ^v pastes", false)
		}

	case "Y":
		return func(m *Model) tea.Cmd {
			return copyEach(paths, m.relative)
		}

	case "o":
		return func(*Model) tea.Cmd {
			if err := openExternal(path); err != nil {
				return flash("open: "+err.Error(), true)
			}

			return nil
		}

	case "s":
		return func(*Model) tea.Cmd {
			return func() tea.Msg {
				root, err := git.Root(filepath.Dir(path))
				if err == nil {
					err = git.StageFiles(root, paths)
				}

				return scmMsg{root: root, text: "staged " + pickedName(paths), err: err}
			}
		}

	case "e":
		if n.dir {
			return nil
		}

		return func(m *Model) tea.Cmd { return m.edit(path) }
	}

	return nil
}

// items are Files commands for the selection, in VS Code's groups;
// with nothing selected (a right click below the tree) they act on the root.
func (e *explorer) items(m *Model) []item {
	n := e.selected()
	mk := func(label, hint, key string) item {
		a := e.action(key)

		return item{label: label, hint: hint, run: func(m *Model) tea.Cmd {
			if a == nil {
				return nil
			}

			return a(m)
		}}
	}

	groups := [][]item{{mk("New File…", "n", "n"), mk("New Folder…", "N", "N")}}

	paste := mk("Paste", "^v", "ctrl+v")
	if len(e.clip) == 0 {
		paste.run = nil // greyed out, as VS Code's, until Cut or Copy
	}

	switch {
	case n == nil:
		groups = append(groups,
			[]item{mk("Open Containing Folder", "O", "O"), mk("Find in Folder…", "F", "F")},
			[]item{paste},
			[]item{mk("Copy Name", "c", "c"), mk("Copy Path", "y", "y")},
			[]item{
				{label: "Refresh", hint: "r", run: func(m *Model) tea.Cmd { return m.ex.reread(m) }},
				{label: hiddenLabel(m), hint: ".", run: func(m *Model) tea.Cmd {
					return m.setSettings(map[string]any{"hidden": !m.st.Settings.Hidden})
				}},
			})

	case n.dir:
		groups = append(groups, []item{mk("Open Containing Folder", "O", "O"), mk("Find in Folder…", "F", "F")})
	default:
		groups = append(groups, []item{
			mk("Open Containing Folder", "O", "O"), mk("Open with Default App", "o", "o"), mk("Edit in $EDITOR", "e", "e"),
		})
	}

	if n != nil {
		groups = append(groups,
			[]item{mk("Cut", "^x", "ctrl+x"), mk("Copy", "^c", "ctrl+c"), paste},
			[]item{mk("Copy Name", "c", "c"), mk("Copy Path", "y", "y"), mk("Copy Relative Path", "Y", "Y")},
			[]item{mk("Duplicate…", "d", "d"), mk("Rename…", "R", "R"), mk("Delete…", "D", "D")},
			[]item{mk("Stage Changes", "s", "s")})
	}

	last := &groups[len(groups)-1]
	*last = append(*last, item{label: "Collapse All", hint: "C", run: func(m *Model) tea.Cmd { m.ex.collapseAll(m); return nil }})

	var items []item

	for i, g := range groups {
		if i > 0 {
			items = append(items, separator())
		}

		items = append(items, g...)
	}

	return items
}

// hiddenLabel names the dotfile toggle by what it will do.
func hiddenLabel(m *Model) string {
	if m.st.Settings.Hidden {
		return "Hide Hidden Files"
	}

	return "Show Hidden Files"
}

func (e *explorer) menu(m *Model, x, y int) tea.Cmd { return m.menuOf(e.items(m), x, y) }

func (e *explorer) mouse(m *Model, msg tea.MouseMsg, y int) tea.Cmd {
	mo := msg.Mouse()
	h := m.bodyH(viewFiles)

	switch msg.(type) {
	case tea.MouseWheelMsg:
		e.l.wheel(wheelDelta(mo), len(e.nodes), h)
	case tea.MouseClickMsg:
		i := e.l.at(y, len(e.nodes))
		if s := e.sticky(h); y == 0 && s >= 0 {
			i = s
		}

		if i < 0 {
			if mo.Button == tea.MouseRight { // below the tree: the root's menu
				e.l.sel, e.marked = -1, nil
				return e.menu(m, mo.X, mo.Y)
			}

			return nil
		}

		n := &e.nodes[i]

		switch {
		case mo.Button == tea.MouseRight:
			if !e.marked[n.path] { // off the selection it selects its row alone
				e.marked = nil
			}

			e.l.sel = i

			return e.menu(m, mo.X, mo.Y)

		case mo.Mod&(tea.ModCtrl|tea.ModSuper) != 0:
			e.mark(i)
			return nil

		case mo.Mod&tea.ModShift != 0:
			e.markRun(i)
			return nil
		}

		e.l.sel, e.marked = i, nil

		if n.dir {
			e.toggle(m, n)
			e.snap(m) // folded from the sticky row it is above the view

			return nil
		}

		cmd := m.openFile(n.path, true)
		if m.clicks.double(mo.X, mo.Y) {
			m.pin()
		}

		if m.edIdx >= 0 && m.edIdx < len(m.editors) && m.editors[m.edIdx].path == n.path { // held, it drags out to a group
			m.drag = &drag{kind: dragOpen, tab: m.editors[m.edIdx].id()}
		}

		return cmd
	}

	return nil
}

// drop copies files dropped on Files into the selected folder, a
// host's in one tar stream over ssh (sendFiles), as VS Code's drop from the
// desktop.
func (e *explorer) drop(m *Model, paths []string) tea.Cmd {
	dir := e.target()
	host, remote := proto.SplitHost(dir)

	for _, p := range paths {
		there, err := exists(dir + "/" + filepath.Base(p))

		switch {
		case err != nil:
			return flash(err.Error(), true)
		case there:
			return flash(filepath.Base(p)+" is in "+filepath.Base(dir)+" already", true)
		}
	}

	to := dir + "/" + filepath.Base(paths[len(paths)-1])
	done := "copied " + plural(len(paths), "file") + " to " + filepath.Base(dir)

	if host != "" {
		upload := func(ctx context.Context, sent *atomic.Int64) tea.Msg {
			if err := sendFiles(ctx, host, remote, paths, sent); err != nil {
				return flashMsg{"drop to " + host + ": " + err.Error(), true}
			}

			return fileOpMsg{to, done, ""}
		}

		return m.askSend(host, paths, func(m *Model) tea.Cmd { return m.send(host, paths, upload) })
	}

	return func() tea.Msg {
		for _, p := range paths {
			if err := duplicate(p, dir+"/"+filepath.Base(p)); err != nil {
				return flashMsg{"drop: " + err.Error(), true}
			}
		}

		return fileOpMsg{to, done, ""}
	}
}

// fileOpMsg is the path a Duplicate or a Paste wrote, to reveal in the tree,
// and what to say about it; moved is where a pasted Cut came from.
type fileOpMsg struct{ path, text, moved string }

// pasteFile copies or moves from into dir off the UI loop. A copy onto a
// taken name gets copyName's; a move never replaces anything, and one onto
// itself does nothing.
func pasteFile(from, dir string, cut bool) tea.Cmd {
	return func() tea.Msg {
		name := filepath.Base(from)

		st, err := os.Lstat(from)
		if err != nil {
			return flashMsg{"paste: " + err.Error(), true}
		}

		if dir == from || strings.HasPrefix(dir, from+string(filepath.Separator)) {
			return flashMsg{"cannot paste " + name + " into itself", true}
		}

		to := filepath.Join(dir, name)

		if cut {
			if to == from {
				return nil
			}

			if _, err := os.Lstat(to); err == nil {
				return flashMsg{name + " already exists in " + filepath.Base(dir), true}
			}

			if err := move(from, to); err != nil {
				return flashMsg{"move: " + err.Error(), true}
			}

			return fileOpMsg{to, "moved " + name, from}
		}

		if _, err := os.Lstat(to); err == nil {
			to = filepath.Join(dir, copyName(to, st.IsDir()))
		}

		if err := duplicate(from, to); err != nil {
			return flashMsg{"paste: " + err.Error(), true}
		}

		return fileOpMsg{to, "pasted " + filepath.Base(to), ""}
	}
}

// followMove keeps the files open at from, or under that folder, open at to:
// what is saved there goes to the file moved, not to a new one at its old path.
func (m *Model) followMove(from, to string) tea.Cmd {
	follow := func(p *preview) bool {
		if p.kind != pvFile || !within(p.path, from) {
			return false
		}

		p.path = to + strings.TrimPrefix(p.path, from)

		return true
	}

	var cmds []tea.Cmd

	m.eachGroup(func() {
		for i := range m.editors {
			was := m.editors[i].id()
			if follow(&m.editors[i]) {
				m.renameTab(was, m.editors[i].id())
			}
		}

		if follow(&m.pv) {
			cmds = append(cmds, m.pv.load(m))
		}
	})

	for i := range m.nav {
		follow(&m.nav[i])
	}

	return tea.Batch(cmds...)
}

// move renames from to to, copying and deleting across file systems where a
// rename cannot go.
func move(from, to string) error {
	err := os.Rename(from, to)
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}

	if err := duplicate(from, to); err != nil {
		return err
	}

	return os.RemoveAll(from)
}

// copyName is VS Code's name for a copy beside path: "main copy.go", then
// "main copy 2.go" while that one is taken. A directory or a dotfile keeps its
// whole name as the stem.
func copyName(path string, dir bool) string {
	name := filepath.Base(path)

	ext := filepath.Ext(name)
	if dir || ext == name {
		ext = ""
	}

	stem := strings.TrimSuffix(name, ext)

	for i := 1; ; i++ {
		c := stem + " copy" + ext
		if i > 1 {
			c = stem + " copy " + strconv.Itoa(i) + ext
		}

		if _, err := os.Lstat(filepath.Join(filepath.Dir(path), c)); err != nil {
			return c
		}
	}
}

// duplicate copies a file, a symlink or a directory tree to a path that does
// not exist yet; a file keeps its permissions.
func duplicate(from, to string) error {
	st, err := os.Lstat(from)
	if err != nil {
		return err
	}

	switch {
	case st.IsDir():
		return os.CopyFS(to, os.DirFS(from))
	case st.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(from)
		if err != nil {
			return err
		}

		return os.Symlink(target, to)
	}

	src, err := os.Open(from)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }() // read only: nothing to lose

	dst, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, st.Mode().Perm())
	if err != nil {
		return err
	}

	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close() // the copy failed already; that error is the one to report
		return err
	}

	return dst.Close()
}

// edit opens path in $EDITOR as a session in the active workspace.
func (m *Model) edit(path string) tea.Cmd {
	if host, _ := proto.SplitHost(m.ws); host != "" { // path is this machine's: a session on host would open host's file at it
		return flash(filepath.Base(path)+" is on this machine, not on "+host, true)
	}

	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}

	return m.newSession(m.ws, "editor", append(strings.Fields(editor), path))
}

// sessionColors are the colours a new session's emulator answers OSC 10/11
// with. A terminal that never answered pando's own query (tmux and ttyd
// swallow it) would otherwise leave the emulator on its white default, and
// agents like claude would pick a light theme inside a dark pando.
func (m *Model) sessionColors() (fg, bg string) {
	fg, bg = m.fg, m.bg
	if fg == "" {
		fg = map[bool]string{true: "#d4d4d4", false: "#1f2328"}[m.dark]
	}

	if bg == "" {
		bg = map[bool]string{true: "#1e1e1e", false: "#ffffff"}[m.dark]
	}

	return fg, bg
}

// newSession starts a session sized to the main area with the host's colors.
func (m *Model) newSession(ws, agent string, cmd []string) tea.Cmd {
	return m.spawn(ws, agent, cmd, "", nil)
}

// spawn starts a session. typed, when set, is a line typed into it once its
// shell settles at the prompt; env is KEY=VALUE its process gets over the
// daemon's environment. It always goes as a list, an empty one for none: a
// call that names no env at all gets the agent's active profile, which the
// profile picker has asked about already.
func (m *Model) spawn(ws, agent string, cmd []string, typed string, env []string) tea.Cmd {
	fg, bg := m.sessionColors()

	env = append([]string{}, env...)
	p := map[string]any{"workspace": ws, "agent": agent, "cmd": cmd, "env": env, "cols": max(m.mainW()-1, 1), "rows": m.mainH(), "fg": fg, "bg": bg}

	return func() tea.Msg {
		var s proto.Session
		if err := proto.Call("session.new", p, &s); err != nil {
			return flashMsg{agent + ": " + err.Error(), true}
		}

		if typed == "" {
			return newSessionMsg(s)
		}

		return tea.BatchMsg{
			func() tea.Msg { return newSessionMsg(s) },
			func() tea.Msg { // a shell may drop what arrives before its prompt
				_ = proto.Call("session.wait", proto.WaitParams{ID: s.ID, Until: []string{"idle"}, Timeout: 5000}, nil) // typed anyway when it never settles
				if err := proto.Call("session.input", proto.InputParams{ID: s.ID, Text: typed + "\r"}, nil); err != nil {
					return flashMsg{agent + ": " + err.Error(), true}
				}

				return nil
			},
		}
	}
}

// lineSuffix is the ":12:5" part of a quick open query.
func lineSuffix(q string) string {
	_, after, ok := strings.Cut(q, ":")
	if !ok {
		return ""
	}

	return after
}

// parseLineCol reads "12" or "12:5"; a line of 0 means there is none.
func parseLineCol(v string) (line, col int) {
	l, c, _ := strings.Cut(strings.TrimSpace(v), ":")
	line, _ = strconv.Atoi(l)
	col, _ = strconv.Atoi(c)

	return line, col
}
