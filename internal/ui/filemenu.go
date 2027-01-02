package ui

import (
	"os"
	"path/filepath"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/proto"
)

// barButton is a button beside a group's tabs, x cells from firstTab.
type barButton struct {
	label, tip string
	x          int
	lead       bool // it is before the tabs, the others are after them
	on         bool // what it switches is on
	run        func(m *Model) tea.Cmd
}

func (b *barButton) width() int { return strWidth(b.label) }

// minPreviewBtn is the narrowest group with the Preview button: in one under it
// the tabs need the room, and the key and the palette are left.
const minPreviewBtn = 40

// barButtons are the buttons over the group in Model: a Markdown file's Preview,
// then the menu of the file, the diff or the page in front, a session's being
// on its tab, and in a top corner of the screen the panel folded away there.
func (m *Model) barButtons() []barButton {
	var out []barButton

	b := m.boxOf(m.cur)
	w := b.w

	if m.showsPreview() {
		if m.pv.kind == pvFile && isMarkdown(m.pv.path) && w >= minPreviewBtn {
			out = append(out, barButton{label: " Preview ", tip: "Toggle rendered Markdown  ^⇧v", on: m.pv.md == 1, run: (*Model).toggleRendered})
		}

		out = append(out, barButton{label: " ⋮ ", tip: "More actions…", run: (*Model).fileMenu})
	}

	if b.y == 0 && b.x+b.w == m.w && m.folded(1) {
		out = append(out, m.unfoldButton(1))
	}

	x := tabRoom(w)
	for i := len(out) - 1; i >= 0; i-- {
		x -= out[i].width()
		out[i].x = x
	}

	if b.y == 0 && b.x == 0 && m.folded(0) {
		out = slices.Insert(out, 0, m.unfoldButton(0))
	}

	return out
}

// unfoldButton brings back the panel folded away at side, from the end of the
// tabs nearest to it.
//
// ponytail: a terminal over the whole middle has none among its tabs, there the
// edge of the screen and ⌃b do it.
func (m *Model) unfoldButton(side int) barButton {
	v := m.side
	if m.sideOf(v) != side {
		v = m.otherView()
	}

	return barButton{
		label: " " + []glyph{icSideL, icSideR}[side].s() + " ", tip: "Show " + viewTip(v), lead: side == 0,
		run: func(m *Model) tea.Cmd {
			m.hidden[side], m.visit = false, nil

			return m.saveSides()
		},
	}
}

// stripRoom is the room for the tabs of the group in Model, from the button
// before them to the one after.
func (m *Model) stripRoom() (from, end int) {
	b := m.barButtons()
	if len(b) > 0 && b[0].lead {
		from, b = b[0].width()+tabGap, b[1:]
	}

	if len(b) > 0 {
		return from, b[0].x
	}

	return from, m.boxOf(m.cur).tabRoom()
}

// fileMenu opens fileItems under the pointer: on ⋮, or on a file's tab.
func (m *Model) fileMenu() tea.Cmd { return m.menuOf(m.fileItems(), m.mouseX, m.mouseY+1) }

// fileItems are what can be done with the file, the diff or the page in front,
// in groups: the commands the palette has, one with nothing to do left out;
// nil with a session or nothing in front.
func (m *Model) fileItems() []item {
	if !m.showsPreview() {
		return nil
	}

	var tabs, split, find, code []item

	view := m.viewItems()
	tabs = pick(view, "Close editor", "Close")

	if len(m.editors) > 1 {
		tabs = append(tabs, pick(view, "Close other editors", "Close others", "Close all editors", "Close all")...)
	}

	if m.lastClosed() >= 0 {
		tabs = append(tabs, pick(view, "Reopen closed file", "")...)
	}

	if len(m.editors)+len(m.stripSessions()) > 1 {
		split = pick(view, "Split editor right", "Split right", "Split editor down", "Split down")
	}

	p := m.pv
	if !p.ready { // a tab just brought to the front: its menu is the one it has once loaded
		p.ready = true
		if p.buf == nil {
			p.buf = &buffer{}
		}
	}

	if p.editable() {
		edit := p.items(m)
		find = pick(edit, "Go to symbol…", "", "Go to line…", "", "Find", "", "Replace", "")
		code = pick(edit, "Format document", "", "Rename symbol…", "", "Quick fix…", "")
	}

	return m.pv.own(menuGroups(tabs, m.pathItems(), split, find, code))
}

// pathItems are what can be done with the path of the file in front, nil with
// none.
func (m *Model) pathItems() []item {
	path := m.pv.filePath()
	if !m.showsPreview() || path == "" {
		return nil
	}

	paths := []item{
		{label: "Copy path", run: func(*Model) tea.Cmd { return copyEach([]string{path}, filepath.Clean) }},
		{label: "Copy relative path", run: func(m *Model) tea.Cmd { return copyEach([]string{path}, m.relative) }},
	}

	if m.viewOn(viewFiles) && within(path, m.ex.root) {
		paths = append(paths, item{label: "Reveal in Files", run: func(m *Model) tea.Cmd { return m.revealInFiles(path) }})
	}

	return paths
}

// pick are the items named, in the order of names: pairs of an item's label
// and the shorter one it goes by here, "" for the same. One items lacks is left
// out.
func pick(items []item, names ...string) []item {
	var out []item

	for i := 0; i < len(names); i += 2 {
		if k := slices.IndexFunc(items, func(it item) bool { return it.label == names[i] }); k >= 0 {
			it := items[k]
			if names[i+1] != "" {
				it.label = names[i+1]
			}

			out = append(out, it)
		}
	}

	return out
}

// filePath is the whole path of the file p is or is a diff of, in a diff of
// several the one the cursor is in; "" for none: a page, an untitled buffer.
func (p *preview) filePath() string {
	path := p.path
	if i := p.fileAt(p.at().line); i >= 0 {
		path = p.files[i].entry.Path
	}

	if path == "" || filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(p.root, path)
}

// revealInFiles selects path in Files, the keyboard there; a filter that would
// hide it goes.
func (m *Model) revealInFiles(path string) tea.Cmd {
	cmd := m.showView(viewFiles)
	m.clearFilter(viewFiles)
	m.ex.reveal(m, path)

	return cmd
}

// maxClosed is how many closed files reopenClosed goes back through.
const maxClosed = 20

// noteClosed remembers editor e as its tab closes, its cursor and scroll with
// it, not its text: closed with unsaved edits, they were discarded.
func (m *Model) noteClosed(e preview) {
	if e.kind != pvFile || e.untitled() {
		return
	}

	if e.id() == m.pv.id() { // ahead of its snapshot in the strip
		e = m.pv.snapshot()
	}

	e.buf, e.draft, e.transient = nil, "", false

	if m.closed == nil {
		m.closed = map[string][]preview{}
	}

	was := slices.DeleteFunc(m.closed[m.ws], func(p preview) bool { return p.id() == e.id() })
	m.closed[m.ws] = append(was[max(len(was)+1-maxClosed, 0):], e)
}

// lastClosed is the index of the file reopenClosed opens, -1 for none: the last
// one closed that has no tab again and is still on disk.
func (m *Model) lastClosed() int {
	files := m.closed[m.ws]

	for i := len(files) - 1; i >= 0; i-- {
		if id := files[i].id(); m.tabNow(-1, id) >= 0 || m.holder(id) != nil {
			continue
		}

		if host, _ := proto.SplitHost(files[i].path); host != "" { // whether it is still there shows as it loads
			return i
		}

		if _, err := os.Stat(files[i].path); err == nil {
			return i
		}
	}

	return -1
}

// reopenClosed is VS Code's Reopen Closed Editor: the last file closed comes
// back where its cursor was, the one closed before it the next time.
func (m *Model) reopenClosed() tea.Cmd {
	i := m.lastClosed()
	if i < 0 {
		return flash("no closed file to reopen", false)
	}

	p := m.closed[m.ws][i]
	m.closed[m.ws] = m.closed[m.ws][:i]
	m.focus = onMain

	return m.setPreview(p)
}
