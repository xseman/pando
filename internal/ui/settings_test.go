package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/proto"
)

// shownSettings is the Settings page in front, nil for another tab.
func shownSettings(m *Model) *settingsPage {
	if !m.showsPage(pvSettings) {
		return nil
	}

	return &m.set
}

// bodyRows are the main area's rows as text, checked to the screen's width.
func bodyRows(t *testing.T, m *Model) []string {
	t.Helper()

	lines := strings.Split(checkWidths(t, m), "\n")[m.mainY() : m.mainY()+m.mainH()]
	for i, l := range lines {
		lines[i] = ansi.Cut(l, m.mainX(), m.mainX()+m.mainW())
	}

	return lines
}

// bodyAt is the screen cell text starts at in the main area.
func bodyAt(t *testing.T, m *Model, text string) (x, y int) {
	t.Helper()

	lines := bodyRows(t, m)
	for i, l := range lines {
		if at := strings.Index(l, text); at >= 0 {
			return m.mainX() + ansi.StringWidth(l[:at]), m.mainY() + i
		}
	}

	t.Fatalf("no %q in the main area:\n%s", text, strings.Join(lines, "\n"))

	return 0, 0
}

// clickOn is a left click on text in the main area.
func clickOn(t *testing.T, m *Model, text string) {
	t.Helper()

	x, y := bodyAt(t, m, text)
	click(m, x, y, tea.MouseLeft)
}

// Settings is a tab: its sections on top beside the search, a line under
// them, groups under their headings, every control in one column.
func TestSettingsPage(t *testing.T) {
	m := testModelSized(t, 120, 30)
	press(m, "ctrl+,")

	if shownSettings(m) == nil || m.focus != onMain || m.modal != nil {
		t.Fatalf("ctrl+, shows %q, focus %d, modal %+v", m.pv.kind, m.focus, m.modal)
	}

	lines := bodyRows(t, m)
	if !strings.HasPrefix(lines[0], " Appearance   Files   Git   Sessions   Usage   Modules  ") || !strings.HasSuffix(lines[0], " / ") ||
		lines[1] != strings.Repeat(frameLine, m.mainW()) || strings.TrimSpace(lines[2]) != "" || !strings.HasPrefix(lines[3], " Theme ──") {
		t.Fatalf("the page:\n%s", strings.Join(lines, "\n"))
	}

	if out := checkWidths(t, m); !strings.Contains(out, "/ search   esc close") {
		t.Fatalf("no keys in the bottom row:\n%s", out)
	}

	press(m, "tab") // Files

	hidden, y := bodyAt(t, m, "[ ]")
	theme, ty := bodyAt(t, m, "❯ 4")
	_, row := bodyAt(t, m, "Hidden files")

	if hidden != theme || hidden != m.mainX()+settingsCtlX || row != y || ty <= y {
		t.Fatalf("the controls at %d,%d and %d,%d", hidden, y, theme, ty)
	}

	press(m, "enter")

	if !m.st.Settings.Hidden || !strings.Contains(bodyRows(t, m)[row-m.mainY()], "[x]") {
		t.Fatalf("⏎ on Hidden files: %v", m.st.Settings.Hidden)
	}

	press(m, "down", "space")

	if !m.st.Settings.Wrap {
		t.Fatal("space on Word wrap leaves it off")
	}

	press(m, "space", "down", "right") // Tab size: 4 → 8

	if m.st.Settings.TabSize != 8 {
		t.Fatalf("→ on a dropdown: %d", m.st.Settings.TabSize)
	}

	press(m, "right", "left", "left") // round the end and back

	if m.st.Settings.TabSize != 4 {
		t.Fatalf("← on a dropdown: %d", m.st.Settings.TabSize)
	}

	clickOn(t, m, "Git")
	clickOn(t, m, "Diffs") // a heading does nothing
	clickOn(t, m, "Files")
	clickOn(t, m, "Format on save")

	if !m.st.Settings.FmtSave || m.set.sel != "Format on save" {
		t.Fatalf("a click on Format on save: %v, selected %q", m.st.Settings.FmtSave, m.set.sel)
	}

	x, y := bodyAt(t, m, "Diagnostics")
	click(m, x, y, tea.MouseRight)

	if m.st.Settings.Diags {
		t.Fatal("a right click sets Diagnostics")
	}

	press(m, "[", "[") // round the start

	if m.set.sec != len(settingsSections())-1 {
		t.Fatalf("[ from the first section: %d", m.set.sec)
	}
}

// A page opened over a tab or a session goes back there with the keyboard:
// esc, q and ctrl+, close it; the palette opens it and lists every setting.
func TestSettingsCloses(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.openFile(filepath.Join(m.ws, "README.md"), false)
	m.openFile(filepath.Join(m.ws, ".env"), false)
	m.showEditor(0)
	m.focus = onMain

	for _, k := range []string{"esc", "q", "ctrl+,"} {
		press(m, "ctrl+,", k)

		if m.showsPage(pvSettings) || filepath.Base(m.pv.path) != "README.md" || m.focus != onMain || len(m.editors) != 2 {
			t.Fatalf("%s goes back to %q, focus %d, %d tabs", k, m.pv.path, m.focus, len(m.editors))
		}
	}

	m.showView(viewAgents)
	m.sess, m.preview = m.sessions[0].ID, false

	press(m, ",", "esc")

	if !m.showsSession() || m.focus != onSide {
		t.Fatalf("back on %q, session %v, focus %d", m.pv.kind, m.showsSession(), m.focus)
	}

	// Behind another tab it keeps its place; opened again after a close it does not.
	runCommand(t, m, "view.openSettings")
	press(m, "tab")
	m.showEditor(0)
	press(m, "ctrl+,")

	if shownSettings(m) == nil || m.set.sec != 1 || len(m.editors) != 3 {
		t.Fatalf("its tab picked again: section %d, %d tabs", m.set.sec, len(m.editors))
	}

	press(m, "ctrl+,", "ctrl+,")

	if shownSettings(m) == nil || m.set.sec != 0 {
		t.Fatalf("opened anew at section %d", m.set.sec)
	}

	runCommand(t, m, "preferences.wordWrap")

	if !m.st.Settings.Wrap {
		t.Fatal("Preferences: Word wrap from the palette")
	}
}

// Settings is not kept in state.json, as no page is, and Go Back opens it
// again.
func TestSettingsHistory(t *testing.T) {
	m := testModelSized(t, 120, 30)
	press(m, "ctrl+,")
	m.saveEditors()

	if e := m.st.Editors[m.ws]; len(e.Open) != 0 {
		t.Fatalf("kept as %+v", e.Open)
	}

	m.openFile(filepath.Join(m.ws, "README.md"), false)
	press(m, "alt+,")

	if shownSettings(m) == nil || !strings.Contains(checkWidths(t, m), "Color theme") {
		t.Fatalf("Go Back shows %q", m.pv.kind)
	}
}

// A dropdown opens under its control on the value it has, ticked: ⏎ or a click
// takes one, esc or a click elsewhere closes it alone, and it stays in the page
// however small that is.
func TestSettingsDropdown(t *testing.T) {
	m := testModelSized(t, 120, 30)
	press(m, "ctrl+,", "enter")

	picked := func() string { return m.modal.row(m.modal.l.sel).label }

	sp := shownSettings(m)
	if sp == nil || m.modal == nil || picked() != "✓ vscode" {
		t.Fatalf("the theme's dropdown: %+v", m.modal)
	}

	lines := bodyRows(t, m)
	r := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "Color theme") })

	if ansi.Cut(lines[r+1], settingsCtlX, settingsCtlX+1) != "╭" || !strings.Contains(lines[r+2], "│ ✓ vscode ") {
		t.Fatalf("opened under row %d:\n%s", r, strings.Join(lines, "\n"))
	}

	for picked() != "  vscode-light" {
		press(m, "down")
	}

	press(m, "enter")

	if m.st.Settings.Theme != "vscode-light" || m.modal != nil || !strings.Contains(checkWidths(t, m), "❯ vscode-light ") {
		t.Fatalf("theme %q, dropdown %+v", m.st.Settings.Theme, m.modal)
	}

	press(m, "enter", "esc")

	if shownSettings(m) == nil || m.modal != nil {
		t.Fatal("esc on a dropdown closes the page")
	}

	press(m, "enter")
	clickOn(t, m, "vscode-dark")

	if m.st.Settings.Theme != "vscode-dark" || m.modal != nil {
		t.Fatalf("a click on vscode-dark sets %q", m.st.Settings.Theme)
	}

	press(m, "enter")
	clickOn(t, m, "Files")

	if m.modal != nil || sp.sec != 0 || m.st.Settings.Theme != "vscode-dark" {
		t.Fatalf("a click off the dropdown: section %d, theme %q", sp.sec, m.st.Settings.Theme)
	}

	m.st.Settings.Sleep = sleepAfters[len(sleepAfters)-1]
	press(m, "tab", "tab", "tab", "down", "down") // Sleep after

	for _, size := range [][2]int{{120, 16}, {60, 12}, {40, 10}, {24, 20}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		press(m, "enter")

		if out := checkWidths(t, m); !strings.Contains(out, "✓ 480 min") {
			t.Fatalf("at %v the value it has is out of sight:\n%s", size, out)
		}

		press(m, "esc")
	}

	// Scrolled with the wheel since, the menu is still under its row.
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 16})
	checkWidths(t, m)
	m.Update(tea.MouseWheelMsg{X: m.mainX() + 5, Y: m.mainY() + 5, Button: tea.MouseWheelDown})
	checkWidths(t, m)
	press(m, "enter")

	lines = bodyRows(t, m)
	r = slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "Sleep after") })

	if r < 0 || m.modal.y != m.mainY()+r+1 {
		t.Fatalf("the menu at %d, its row at %d:\n%s", m.modal.y, m.mainY()+r, strings.Join(lines, "\n"))
	}
}

// A host's card has each figure on its own checkbox, and one that takes them
// all off or puts them all on.
func TestSettingsHostCard(t *testing.T) {
	m := testModelSized(t, 120, 30)
	m.st.Settings.HostCard = proto.HostFigures()
	press(m, "ctrl+,", "tab", "tab", "tab") // Sessions

	for _, step := range []struct {
		click string
		want  []string
		load  string // what Machine load says of it
	}{
		{"GPU", []string{"cpu", "memory", "disk"}, "[x]"},
		{"Machine load", []string{}, "[ ]"},
		{"Memory", []string{"memory"}, "[x]"},
		{"Memory", []string{}, "[ ]"},
		{"Machine load", proto.HostFigures(), "[x]"},
	} {
		clickOn(t, m, step.click)

		_, y := bodyAt(t, m, "Machine load")
		if got := m.st.Settings.HostCard; !slices.Equal(got, step.want) || !strings.Contains(bodyRows(t, m)[y-m.mainY()], step.load) {
			t.Fatalf("a click on %s leaves %q, want %q and Machine load %s:\n%s", step.click, got, step.want, step.load, strings.Join(bodyRows(t, m), "\n"))
		}
	}
}

// The section and the row under the mouse light alone; under an open dropdown
// only its values do.
func TestSettingsHover(t *testing.T) {
	m := testModelSized(t, 120, 30)
	press(m, "ctrl+,", "tab")

	before := bodyRows(t, m)
	x, y := bodyAt(t, m, "Git")
	m.Update(tea.MouseMotionMsg{X: x, Y: y})

	tabs, _ := m.set.tabs(m.mainW())
	want := (&panelBar{}).segs(&tabs[2], true, false)

	if head := m.set.head(m, m.mainW())[0]; !strings.Contains(head, want[1].st.Render("Git")) || !strings.Contains(head, dim.Render("Usage")) {
		t.Fatalf("the section under the mouse: %q", head)
	}

	row := func(text string) string {
		_, y := bodyAt(t, m, text)
		return strings.Split(m.View().Content, "\n")[y]
	}

	x, y = bodyAt(t, m, "Word wrap")
	m.Update(tea.MouseMotionMsg{X: x, Y: y})

	if !strings.Contains(row("Word wrap"), bgParams(pal.hoverBg)) || strings.Contains(row("Tab size"), bgParams(pal.hoverBg)) || !slices.Equal(bodyRows(t, m), before) {
		t.Fatalf("the row under the mouse, alone:\n%s", strings.Join(bodyRows(t, m), "\n"))
	}
}

// The search finds settings in every section by the words of their label,
// each under its section; tab takes the keyboard to them, esc empties it, a
// section clicked leaves it.
func TestSettingsSearch(t *testing.T) {
	m := testModelSized(t, 120, 30)
	press(m, "ctrl+,", "/")

	sp := shownSettings(m)
	if sp == nil || !sp.q.Focused() || !strings.Contains(checkWidths(t, m), "tab settings") || m.View().Cursor == nil {
		t.Fatal("/ does not go to the search")
	}

	press(m, "w", "r", "a", "p", "enter") // ⏎ flips what it found, the search keeps the keyboard

	_, y := bodyAt(t, m, "Word wrap")
	if lines := bodyRows(t, m); !strings.HasPrefix(lines[y-m.mainY()-1], " Files ─") || strings.Contains(strings.Join(lines, "\n"), "Color theme") {
		t.Fatalf("search for wrap:\n%s", strings.Join(lines, "\n"))
	}

	if !m.st.Settings.Wrap || !sp.q.Focused() {
		t.Fatalf("⏎ on Word wrap: %v, focused %v", m.st.Settings.Wrap, sp.q.Focused())
	}

	press(m, "tab", "space") // tab to the rows, space flips it back

	if m.st.Settings.Wrap || sp.q.Focused() || sp.query() != "wrap" {
		t.Fatalf("tab and space: wrap %v, focused %v, query %q", m.st.Settings.Wrap, sp.q.Focused(), sp.query())
	}

	press(m, "/", "z", "z", "z")

	if out := checkWidths(t, m); !strings.Contains(out, "No settings found") {
		t.Fatalf("no match:\n%s", out)
	}

	press(m, "enter", "tab", "G", "j", "right", "enter") // no row to go to
	press(m, "esc")

	if sp.query() != "" || shownSettings(m) == nil || !strings.Contains(checkWidths(t, m), "Color theme") {
		t.Fatal("esc after a search closes the page or keeps its words")
	}

	clickOn(t, m, "Search") // a click goes to it as / does
	m.Update(tea.PasteMsg{Content: "tab size"})
	clickOn(t, m, "Files") // the tab, over the heading of what it found

	if sp.query() != "" || sp.q.Focused() || sp.sec != 1 || !strings.Contains(checkWidths(t, m), "Hidden files") {
		t.Fatalf("a section clicked: query %q section %d", sp.query(), sp.sec)
	}

	press(m, "/", "s", "i", "z", "e", "ctrl+,")

	if shownSettings(m) != nil {
		t.Fatal("ctrl+, in the search leaves the page open")
	}
}

// In a narrow area the section shown stays on its row, the search beside it,
// and every setting is within reach of the keyboard.
func TestSettingsNarrow(t *testing.T) {
	m := testModelSized(t, 120, 30)
	press(m, "ctrl+,")

	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.set.section(1)

	if head := bodyRows(t, m)[0]; !strings.HasPrefix(head, " Appearance   Files   Git   Sessions   Usage   Modules  ") {
		t.Fatalf("not every section at 100 columns: %q", head)
	}

	for _, size := range [][2]int{{100, 20}, {70, 12}, {40, 12}, {30, 9}, {24, 20}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})

		for i, name := range settingsSections() {
			m.set.section(i)

			if head := bodyRows(t, m)[0]; !strings.Contains(head, " "+name+" ") && size[0] >= 30 || !strings.Contains(head, icFind.s()) {
				t.Fatalf("at %v %s is not on its row: %q", size, name, head)
			}

			ks := keys(m.set.rows(m, m.mainW()))

			for _, k := range ks {
				if out := strings.Join(bodyRows(t, m), "\n"); m.set.sel != k || !strings.Contains(out, ansi.Truncate(k, 12, "")) {
					t.Fatalf("at %v %q is out of sight, on %q:\n%s", size, k, m.set.sel, out)
				}

				press(m, "down")
			}
		}
	}
}

// A theme set on the page recolors the file in the group beside it, and word
// wrap reaches it.
func TestSettingsBesideFile(t *testing.T) {
	m := testModelSized(t, 160, 30)
	fireAll(m, m.openFile(filepath.Join(m.ws, "src", "deep", "x.go"), false))
	m.openFile(filepath.Join(m.ws, ".env"), false)
	fireAll(m, m.splitEditor(sideRight)) // x.go stays in the group behind
	press(m, "ctrl+,")

	file := func() (p preview) {
		m.eachGroup(func() {
			if m.pv.kind == pvFile {
				p = m.pv
			}
		})

		return p
	}
	was := slices.Clone(file().lines)

	fireAll(m, m.setSettings(map[string]any{"color_theme": "vscode-light", "word_wrap": true}))

	if now := file(); !now.wrap || len(was) == 0 || slices.Equal(now.lines, was) {
		t.Fatalf("beside the page: wrap %v, lines %q, were %q", now.wrap, now.lines, was)
	}
}

// Another page switched off under Settings leaves Settings in front with the
// keyboard, wherever that page was.
func TestSettingsStaysOverModules(t *testing.T) {
	m := testModelSized(t, 160, 30)
	m.usage = proto.Usage{Accounts: []proto.Account{{Agent: "codex"}}}
	m.st.Settings.Usage = true
	machinesTab(m, "")
	m.viewToTab(viewUsage, m.cur, sideInto)
	press(m, "ctrl+,", "shift+tab", "G", "enter", "up", "enter") // Modules: Machines, Usage

	if m.st.Settings.Usage || m.st.Settings.Machines || shownSettings(m) == nil || m.focus != onMain || len(m.editors) != 1 {
		t.Fatalf("on %q, focus %d, %d tabs, settings %+v", m.pv.kind, m.focus, len(m.editors), m.st.Settings)
	}

	checkWidths(t, m)
	press(m, "esc") // what it opened over is gone

	if m.showsPage(pvSettings) || len(m.editors) != 0 {
		t.Fatalf("esc leaves %q", m.pv.kind)
	}
}
