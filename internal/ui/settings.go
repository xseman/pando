package ui

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"sync"

	tea "charm.land/bubbletea/v2"
)

// setting is one row of Settings: its section and group, its label (the
// palette's "Preferences: label" too), the values a dropdown offers (nil
// for a checkbox), its value as shown ("on" or "off" for a checkbox), and
// how a value is set.
type setting struct {
	section, group, label string
	opts                  []string
	get                   func(m *Model) string
	set                   func(m *Model, v string) tea.Cmd
}

// checkbox is a setting that is on or off, written as key.
func checkbox(section, group, label, key string, get func(m *Model) bool) setting {
	return setting{
		section: section, group: group, label: label,
		get: func(m *Model) string { return onOff(get(m)) },
		set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{key: v == "on"}) },
	}
}

func onOff(b bool) string { return ifElse(b, "on", "off") }

// settingsMade are settingsTable and settingsSections, made on first use.
var settingsMade struct {
	sync.Once

	table    []setting
	sections []string
}

// settingsTable is every setting Settings shows, in order.
func settingsTable() []setting {
	settingsMade.Do(func() {
		settingsMade.table = newSettings()

		for _, s := range settingsMade.table {
			if !slices.Contains(settingsMade.sections, s.section) {
				settingsMade.sections = append(settingsMade.sections, s.section)
			}
		}
	})

	return settingsMade.table
}

// settingsSections are the sections in the order the table has them.
func settingsSections() []string {
	_ = settingsTable() // makes them

	return settingsMade.sections
}

func newSettings() []setting {
	ints := func(ns []int, hint func(int) string) []string {
		out := make([]string, len(ns))
		for i, n := range ns {
			out[i] = hint(n)
		}

		return out
	}
	pick := func(ns []int, hint func(int) string, v string) int {
		return ns[max(slices.Index(ints(ns, hint), v), 0)]
	}

	return []setting{
		{
			section: "Appearance", group: "Theme", label: "Color theme", opts: themeNames,
			get: func(m *Model) string { return cmp.Or(m.st.Settings.Theme, "vscode") },
			set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"color_theme": v}) },
		},

		{
			section: "Appearance", group: "Layout", label: "Menu", opts: []string{menuButton, menuRow, "off"},
			get: func(m *Model) string { return cmp.Or(m.st.Settings.Menu, "off") },
			set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"menu": v}) },
		},

		checkbox("Files", "Tree", "Hidden files", "hidden", func(m *Model) bool { return m.st.Settings.Hidden }),
		checkbox("Files", "Editor", "Word wrap", "word_wrap", func(m *Model) bool { return m.st.Settings.Wrap }),
		{
			section: "Files", group: "Editor", label: "Tab size", opts: ints(tabSizes, strconv.Itoa),
			get: func(m *Model) string { return strconv.Itoa(tabSize(m.st.Settings.TabSize)) },
			set: func(m *Model, v string) tea.Cmd {
				return m.setSettings(map[string]any{"tab_size": pick(tabSizes, strconv.Itoa, v)})
			},
		},
		checkbox("Files", "Editor", "Insert spaces", "insert_spaces", func(m *Model) bool { return m.st.Settings.Spaces }),
		{
			section: "Files", group: "Editor", label: "Markdown width", opts: ints(mdWidths, mdWidthHint),
			get: func(m *Model) string { return mdWidthHint(m.st.Settings.MDWidth) },
			set: func(m *Model, v string) tea.Cmd {
				return m.setSettings(map[string]any{"markdown_width": pick(mdWidths, mdWidthHint, v)})
			},
		},
		checkbox("Files", "Language", "Format on save", "format_on_save", func(m *Model) bool { return m.st.Settings.FmtSave }),
		checkbox("Files", "Language", "Diagnostics", "lsp_diagnostics", func(m *Model) bool { return m.st.Settings.Diags }),

		{
			section: "Git", group: "Diffs", label: "Diff view", opts: []string{"inline", "split"},
			get: func(m *Model) string { return ifElse(m.st.Settings.DiffView == "split", "split", "inline") },
			set: func(m *Model, v string) tea.Cmd {
				if v == ifElse(m.st.Settings.DiffView == "split", "split", "inline") {
					return nil
				}

				return m.toggleDiffView()
			},
		},

		{
			section: "Sessions", group: "Waiting", label: "Session highlight", opts: []string{"tint", "steady", "off"},
			get: func(m *Model) string { return cmp.Or(m.st.Settings.SessHi, "tint") },
			set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"session_highlight": v}) },
		},
		checkbox("Sessions", "Waiting", "Sounds", "sounds", func(m *Model) bool { return m.st.Settings.Sounds }),
		{
			section: "Sessions", group: "Agents", label: "Sleep after", opts: ints(sleepAfters, sleepHint),
			get: func(m *Model) string { return sleepHint(m.st.Settings.Sleep) },
			set: func(m *Model, v string) tea.Cmd {
				return m.setSettings(map[string]any{"sleep_after": pick(sleepAfters, sleepHint, v)})
			},
		},
		checkbox("Sessions", "Agents", "Claude in background", "claude_background", func(m *Model) bool { return m.st.Settings.ClaudeBg }),
		{
			section: "Sessions", group: "Machines", label: "Upload limit", opts: ints(uploadLimits, uploadHint),
			get: func(m *Model) string { return uploadHint(m.st.Settings.Upload) },
			set: func(m *Model, v string) tea.Cmd {
				return m.setSettings(map[string]any{"upload_limit": pick(uploadLimits, uploadHint, v)})
			},
		},

		{
			section: "Usage", group: "Profiles", label: "Switch profile", opts: []string{"off", "notify", "auto"},
			get: func(m *Model) string { return cmp.Or(m.st.Settings.Switch, "off") },
			set: func(m *Model, v string) tea.Cmd { return m.setSettings(map[string]any{"profile_switch": v}) },
		},
		{
			section: "Usage", group: "Profiles", label: "Switch at", opts: ints(switchAts, switchHint),
			get: func(m *Model) string { return switchHint(m.st.Settings.SwitchAt) },
			set: func(m *Model, v string) tea.Cmd {
				return m.setSettings(map[string]any{"profile_switch_at": pick(switchAts, switchHint, v)})
			},
		},

		checkbox("Modules", "Side panels", "Files", "files", func(m *Model) bool { return m.st.Settings.Files }),
		checkbox("Modules", "Side panels", "Changes", "changes", func(m *Model) bool { return m.st.Settings.Changes }),
		checkbox("Modules", "Pages", "Usage", "usage", func(m *Model) bool { return m.st.Settings.Usage }),
		checkbox("Modules", "Pages", "Machines", "machines", func(m *Model) bool { return m.st.Settings.Machines }),
	}
}

// tabSizes are the widths Settings cycles tab_size through.
var tabSizes = []int{2, 4, 8}

// switchAts are the shares of a limit Settings cycles profile_switch_at through.
var switchAts = []int{80, 90, 95, 100}

func switchHint(n int) string { return strconv.Itoa(n) + "%" }

// uploadLimits are the megabytes Settings cycles upload_limit through; 0 none.
var uploadLimits = []int{0, 5, 10, 50, 100}

func uploadHint(n int) string {
	if n <= 0 {
		return "off"
	}

	return strconv.Itoa(n) + " MB"
}

// sleepAfters are the minutes Settings cycles sleep_after through; 0 never.
var sleepAfters = []int{0, 30, 60, 120, 240, 480}

func sleepHint(n int) string {
	if n <= 0 {
		return "off"
	}

	return strconv.Itoa(n) + " min"
}

// next is the value after the setting's current one: on and off flip, a
// dropdown's go round.
func (s setting) next(m *Model) string {
	if s.opts == nil {
		return ifElse(s.get(m) == "on", "off", "on")
	}

	return s.opts[(slices.Index(s.opts, s.get(m))+1)%len(s.opts)]
}

// settingsItems are the settings for the palette and [keys], grouped under
// their sections' headings: running one moves it to its next value.
func settingsItems(m *Model) []item {
	var (
		items   []item
		section string
	)

	for _, s := range settingsTable() {
		if s.section != section {
			if section != "" {
				items = append(items, item{})
			}

			section = s.section
			items = append(items, heading(section))
		}

		items = append(items, item{label: s.label, hint: s.get(m), run: func(m *Model) tea.Cmd { return s.set(m, s.next(m)) }})
	}

	return items
}

// settingsPage is the Settings page in the main area: its sections as words on
// top with a search over every setting beside them, then the section's groups,
// or what the search finds under its sections, each setting with a checkbox or
// a dropdown in one column, its row's key its label. A change applies at once,
// through the daemon.
type settingsPage struct {
	pageList

	sec  int // the section shown
	drop *settingsDrop
	q    textBox // the search; focused while it has the keyboard

	listed settingsRows
	header settingsHeader
}

// settingsRows are the page's rows, made once while what they show stays.
type settingsRows struct {
	key    settingsKey
	values []string // each setting's, as the table lists them
	rows   []pgRow
}

type settingsKey struct {
	query        string
	sec, w, look int
}

// settingsDrop is a dropdown's values open under its control, sel with the
// keyboard. The rest is where body last drew it: its frame's corner and width
// and the values it had room for, n from the one at from.
type settingsDrop struct {
	s                setting
	sel              int
	x, y, w, from, n int
}

// Layout of the page, in cells of its body.
const (
	settingsHead  = 2  // the sections and the line under them
	settingsCtlX  = 28 // the controls' column
	settingsDropW = 24 // a dropdown's control, and its values under it
	settingsFindW = 24 // the search, less where the sections need the room
	settingsFind0 = 11 // and at least: "⌕ Search", with every section beside it at 100 columns
)

// settingsTab is the tab of the Settings page.
var settingsTab = preview{kind: pvSettings, name: "Settings"}

// openSettings shows the Settings page, from its first section unless its tab
// is open already.
func (m *Model) openSettings() tea.Cmd {
	if m.holder(settingsTab.id()) == nil && m.tabNow(-1, settingsTab.id()) < 0 {
		m.set = settingsPage{q: newTextBox()}
		m.set.q.Prompt, m.set.q.Placeholder = "", "Search"
	}

	return m.openPage(settingsTab.kind, settingsTab.name)
}

// toggleSettings opens the Settings page, or closes the one shown.
func (m *Model) toggleSettings() tea.Cmd {
	if m.showsPage(pvSettings) {
		return m.closePage()
	}

	return m.openSettings()
}

// searchesSettings reports the Settings page in front, its search with the
// page's keys.
func (m *Model) searchesSettings() bool { return m.showsPage(pvSettings) && m.set.q.Focused() }

// query is the search typed, "" for none.
func (sp *settingsPage) query() string { return strings.TrimSpace(sp.q.Value()) }

// rows are the section's in w cells: each group's heading over its settings, a
// blank before it. Under a search they are what it finds, each under its
// section's heading; a section's name finds all of it.
func (sp *settingsPage) rows(m *Model, w int) []pgRow {
	was, same := &sp.listed, true

	for i, s := range settingsTable() {
		v := s.get(m)

		if i == len(was.values) {
			was.values = append(was.values, "")
		}

		same = same && was.values[i] == v
		was.values[i] = v
	}

	if k := (settingsKey{sp.query(), sp.sec, w, lookGen}); !same || was.key != k || was.rows == nil {
		was.key, was.rows = k, sp.newRows(m, w)
	}

	return was.rows
}

func (sp *settingsPage) newRows(m *Model, w int) []pgRow {
	var rows []pgRow

	q, section, heading := sp.query(), settingsSections()[sp.sec], ""

	named, whole := "", false // a section and whether the search finds its name

	for _, s := range settingsTable() {
		over, shown := s.group, s.section == section
		if q != "" {
			if s.section != named {
				named, whole = s.section, hits(q, s.section)
			}

			over, shown = s.section, whole || hits(q, s.label)
		}

		if !shown {
			continue
		}

		if over != heading {
			heading = over
			line := strings.Repeat(frameLine, max(w-strWidth(heading)-3, 0))
			rows = append(rows, pgRow{}, pgRow{left: []seg{sg(" "+heading+" ", dim), sg(line, fg(pal.panelBorder))}})
		}

		left := appendRuns([]seg{sg("   ", plain)}, s.label, wordRuns(q, s.label), plain)
		left = append(left, sg(blank(settingsCtlX-segsWidth(left)), plain))

		rows = append(rows, pgRow{
			key:  s.label,
			left: append(left, s.control(m, w-settingsCtlX-1)...),
			act:  func(m *Model) tea.Cmd { return sp.use(m, s) },
		})
	}

	if len(rows) == 0 {
		rows = []pgRow{{}, {left: []seg{sg(" No settings found", dim)}}}
	}

	return rows
}

// control is what sets s, w cells at most: a checkbox, or a dropdown's value.
func (s setting) control(m *Model, w int) []seg {
	v := s.get(m)
	if s.opts == nil {
		return []seg{sg("[", dim), sg(ifElse(v == "on", "x", " "), plain), sg("]", dim)}
	}

	return []seg{sg("❯ "+pad(v, max(min(w, settingsDropW)-4, 1), false)+" ⌄", dim)}
}

// tabs are the sections in a body w cells wide, the one shown in front, and
// how wide that leaves the search. Where they do not all fit, those on the left
// give way until the one shown does, as a panel's tabs.
func (sp *settingsPage) tabs(w int) (tabs []frameTab, find int) {
	total := 0 // each with the blank after it

	for i, name := range settingsSections() {
		t := frameTab{id: name, i: i, name: name, active: i == sp.sec}
		total += t.width() + tabGap
		tabs = append(tabs, t)
	}

	find = min(max(w-total, settingsFind0), settingsFindW, w)

	return layTabsOut(tabs, w-find), find
}

// settingsHeader is the page's sections as drawn last and the line under them.
type settingsHeader struct {
	key        headerKey
	tabs, line string
	find       int // what they leave the search
}

type headerKey struct {
	w, sec, look int
	over         int // the cell of the row under the mouse, -1 for none
	found        bool
}

// head is the page's first row, the sections, none in front under a search,
// and the search at its far end, and the line under it.
func (sp *settingsPage) head(m *Model, w int) []string {
	k := headerKey{w, sp.sec, lookGen, -1, sp.query() != ""}
	if mx := m.mouseX - m.mainX(); m.modal == nil && sp.drop == nil && m.mouseY == m.mainY() && mx >= 0 && mx < w {
		k.over = mx
	}

	if sp.header.key != k {
		sp.header = sp.newHeader(k)
	}

	return []string{sp.header.tabs + sp.field(sp.header.find), sp.header.line}
}

func (sp *settingsPage) newHeader(k headerKey) settingsHeader {
	tabs, find := sp.tabs(k.w)

	var (
		segs []seg
		bar  panelBar
		x    int
	)

	for i := range tabs {
		t := &tabs[i]
		t.active = t.active && !k.found
		segs = append(append(segs, sg(blank(t.x-x), plain)), bar.segs(t, k.over >= t.x && k.over < t.x+t.w, false)...)
		x = t.x + t.w
	}

	line := fg(pal.panelBorder).Render(strings.Repeat(frameLine, k.w))

	return settingsHeader{k, row(k.w-find, 0, segs), line, find}
}

// field is the search w cells wide: its caret while it has the keyboard,
// else "/" at its right end while empty, the key that goes to it.
func (sp *settingsPage) field(w int) string {
	icon := sg(" "+icFind.s()+" ", fg(pal.descFg))

	if sp.q.Focused() {
		return row(w, pal.inputBg, []seg{icon, sgOwn(findInput(&sp.q, w-settingsFindText-1), plain)})
	}

	if v := sp.q.Value(); v != "" {
		return row(w, pal.inputBg, []seg{icon, sg(v, plain)})
	}

	return row(w, pal.inputBg, []seg{icon, sg("Search", fg(pal.descFg))}, sg(ifElse(w > settingsFind0, "/ ", ""), fg(pal.descFg)))
}

// settingsFindText is the cell of the search its text starts at.
const settingsFindText = 3

func (sp *settingsPage) body(m *Model, w, h int) []string {
	rows := sp.rows(m, w)
	sp.above, sp.covered = settingsHead, sp.drop != nil
	sp.follow = sp.follow || sp.drop != nil // the row of an open dropdown stays in view

	out := append(sp.head(m, w), sp.draw(m, rows, w, w, max(h-settingsHead, 0))...)
	out = out[:min(len(out), h)]

	if sp.drop != nil {
		at := slices.IndexFunc(rows, func(r pgRow) bool { return r.key == sp.sel })
		sp.drawDrop(m, out, w, settingsHead+at-sp.top)
	}

	return out
}

// drawDrop lays the open dropdown over lines, the page's body, under its
// control on row y, or over it where there is no room below. Where neither has
// room for all its values it shows those around the one with the keyboard.
func (sp *settingsPage) drawDrop(m *Model, lines []string, w, y int) {
	d, h := sp.drop, len(lines)
	d.n = max(min(len(d.s.opts), h-2), 0)
	d.from = min(max(d.sel-d.n+1, 0), len(d.s.opts)-d.n)
	d.w = min(settingsDropW, w)
	d.x = min(settingsCtlX, w-d.w)

	box := d.n + 2

	switch {
	case y+1+box <= h:
		d.y = y + 1
	case y >= box:
		d.y = y - box
	default:
		d.y = max(h-box, 0)
	}

	cur, f := d.s.get(m), frameOf()
	side := f.st.Render(frameSide)
	over := d.valueAt(m.mouseX-m.mainX(), m.mouseY-m.mainY())

	out := []string{f.titled(m, d.w, "", seg{})}

	for i := d.from; i < d.from+d.n; i++ {
		var bg ink

		switch i {
		case d.sel:
			bg = pal.selBg
		case over:
			bg = pal.hoverBg
		}

		v := d.s.opts[i]
		out = append(out, side+row(d.w-2, bg, []seg{sg(" "+v, plain)}, sg(ifElse(v == cur, "✓ ", "  "), plain))+side)
	}

	out = append(out, f.bottom(d.w))

	for i, l := range out {
		if r := d.y + i; r < h {
			lines[r] = cutHead(lines[r], d.x) + "\x1b[m" + l + "\x1b[m" + cutTail(lines[r], d.x+d.w)
		}
	}
}

// valueAt is the dropdown's value at cell x, y of the body, -1 for none.
func (d *settingsDrop) valueAt(x, y int) int {
	if i := y - d.y - 1; x > d.x && x < d.x+d.w-1 && i >= 0 && i < d.n {
		return d.from + i
	}

	return -1
}

// use is ⏎ or a click on a setting: a checkbox flips, a dropdown opens its
// values under the control, on the one it has, as VS Code's select.
func (sp *settingsPage) use(m *Model, s setting) tea.Cmd {
	if s.opts == nil {
		return s.set(m, s.next(m))
	}

	sp.drop = &settingsDrop{s: s, sel: max(slices.Index(s.opts, s.get(m)), 0)}

	return nil
}

// section shows section i from its first setting, the search left.
func (sp *settingsPage) section(i int) {
	n := len(settingsSections())
	sp.sec, sp.pageList, sp.drop = (i+n)%n, pageList{follow: true}, nil
	sp.q.SetValue("")
	sp.q.Blur()
}

// change is ← or → on the selected setting: a checkbox flips, a dropdown takes
// its value before or after.
func (sp *settingsPage) change(m *Model, d int) tea.Cmd {
	table := settingsTable()

	i := slices.IndexFunc(table, func(s setting) bool { return s.label == sp.sel })
	if i < 0 {
		return nil
	}

	s := table[i]
	if s.opts == nil {
		return s.set(m, s.next(m))
	}

	n := len(s.opts)

	return s.set(m, s.opts[(slices.Index(s.opts, s.get(m))+d+n)%n])
}

// dropKey is a key while a dropdown is open.
func (sp *settingsPage) dropKey(m *Model, k tea.KeyPressMsg) tea.Cmd {
	d := sp.drop

	switch k.String() {
	case "up", "k":
		d.sel = max(d.sel-1, 0)
	case "down", "j":
		d.sel = min(d.sel+1, len(d.s.opts)-1)
	case "enter", "space":
		sp.drop = nil
		return d.s.set(m, d.s.opts[d.sel])

	case "esc", "q":
		sp.drop = nil
	}

	return nil
}

// findKey is a key while the search has the keyboard: ↑ ↓ ⏎ go to what it
// found, tab and esc leave it (esc emptied), the rest edit it.
func (sp *settingsPage) findKey(m *Model, k tea.KeyPressMsg, rows []pgRow) tea.Cmd {
	switch s := k.String(); s {
	case "up", "down":
		sp.step(rows, s)
	case "enter":
		return sp.act(m, rows)
	case "tab", "shift+tab":
		sp.q.Blur()
	case "esc":
		sp.section(sp.sec)
	default:
		return sp.find(k)
	}

	return nil
}

// find is a key or a paste into the search: other words start from the first
// setting they find.
func (sp *settingsPage) find(msg tea.Msg) tea.Cmd {
	before := sp.q.Value()

	cmd := sp.q.Update(msg)
	if sp.q.Value() != before {
		sp.pageList = pageList{follow: true}
	}

	return cmd
}

func (sp *settingsPage) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	if sp.drop != nil {
		return sp.dropKey(m, k)
	}

	rows := sp.rows(m, m.mainW())
	sp.hold(rows)

	if sp.q.Focused() {
		return sp.findKey(m, k, rows)
	}

	if sp.step(rows, k.String()) {
		return nil
	}

	switch k.String() {
	case "/":
		return sp.q.Focus()
	case "tab", "]":
		sp.section(sp.sec + 1)
	case "shift+tab", "[":
		sp.section(sp.sec - 1)
	case "enter", "space":
		return sp.act(m, rows)
	case "left", "h":
		return sp.change(m, -1)
	case "right", "l":
		return sp.change(m, 1)
	case "esc":
		if sp.q.Value() != "" { // what was found goes first
			sp.section(sp.sec)
			return nil
		}

		return m.closePage()

	case "q", "ctrl+w":
		return m.closePage()
	}

	return nil
}

// mouse is a click on a section, on the search or on a setting, which does its
// ⏎. While a dropdown is open the wheel moves in it and a click takes a value
// or closes it.
func (sp *settingsPage) mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd {
	c, click := msg.(tea.MouseClickMsg)
	click = click && c.Button == tea.MouseLeft

	if d := sp.drop; d != nil {
		if _, wheel := msg.(tea.MouseWheelMsg); wheel {
			d.sel = max(min(d.sel+wheelDelta(msg.Mouse()), len(d.s.opts)-1), 0)
		}

		if !click {
			return nil
		}

		sp.drop = nil

		if i := d.valueAt(x, y); i >= 0 {
			return d.s.set(m, d.s.opts[i])
		}

		return nil
	}

	w := m.mainW()

	if click && y == 0 {
		tabs, find := sp.tabs(w)
		if at := w - find; x >= at {
			cmd := sp.q.Focus()
			m.clickBox(&sp.q, x-at-settingsFindText)

			return cmd
		}

		if t, _ := tabAt(tabs, x); t != nil {
			sp.section(t.i)
		}

		return nil
	}

	if _, onRow := sp.press(m, msg, x, y); onRow {
		sp.q.Blur() // the keyboard goes where the click does
		return sp.act(m, sp.rows(m, w))
	}

	return nil
}

func (sp *settingsPage) title(*Model) string { return "" }

// hints are the page's keys: a dropdown's while one is open, the search's
// while it has the keyboard.
func (sp *settingsPage) hints() string {
	switch {
	case sp.drop != nil:
		return "↑↓ move  ⏎ set  esc back"
	case sp.q.Focused():
		return "↑↓ move  ⏎ set  tab settings  esc clear"
	}

	return "⏎ set  ←→ change  tab section  / search  esc close"
}
