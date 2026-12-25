package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// settingsBox is the Settings box open, nil for none.
func settingsBox(m *Model) *settingsPage {
	if m.modal == nil {
		return nil
	}

	sp, _ := m.modal.form.(*settingsPage)

	return sp
}

// Settings is a box in the middle of the screen over the frame dimmed:
// sections down the left, groups under their headings, on/off and
// dropdowns, each change applied at once. It opens no tab.
func TestSettingsBox(t *testing.T) {
	m := testModelSized(t, 120, 30)
	n := len(m.editors)
	press(m, "ctrl+,")

	out := checkWidths(t, m)
	for _, want := range []string{"╭  Settings  ─", "Appearance", "Files", "Git", "Sessions", "Usage", "Theme", "Color theme", "vscode", "esc close"} {
		if settingsBox(m) == nil || !strings.Contains(out, want) {
			t.Fatalf("no %q in the Settings box:\n%s", want, out)
		}
	}

	if len(m.editors) != n || !m.modal.dims() {
		t.Fatalf("Settings opened a tab (%d, was %d) or left the frame lit", len(m.editors), n)
	}

	// Centered, and as tall in every section.
	x, y, w, h, _ := m.modal.rect(m)
	if x != (m.w-w)/2 || y != (m.h-h)/2 {
		t.Fatalf("box at %d,%d size %dx%d on %dx%d", x, y, w, h, m.w, m.h)
	}

	// The keyboard: tab to Files, ⏎ flips Hidden files, space Word wrap, twice.
	press(m, "tab", "enter")

	if !strings.Contains(checkWidths(t, m), "  off  ") {
		t.Fatal("no setting that reads off")
	}

	if _, _, _, h2, _ := m.modal.rect(m); !m.st.Settings.Hidden || h2 != h {
		t.Fatalf("⏎ on Hidden files: hidden %v, height %d was %d", m.st.Settings.Hidden, h2, h)
	}

	press(m, "down", "space")

	if !m.st.Settings.Wrap {
		t.Fatal("space on Word wrap leaves it off")
	}

	press(m, "space", "down", "right") // Tab size: 4 → 8

	if m.st.Settings.TabSize != 8 {
		t.Fatalf("→ on a dropdown: %d", m.st.Settings.TabSize)
	}

	// The mouse: the Git section and back, then Format on save's row.
	at := func(text string) (int, int) {
		t.Helper()

		for i, l := range strings.Split(checkWidths(t, m), "\n") {
			if at := strings.Index(l, text); at >= 0 && i >= y && i < y+h {
				return ansi.StringWidth(l[:at]), i
			}
		}

		t.Fatalf("%q is not on screen", text)

		return 0, 0
	}
	for _, name := range []string{"Git", "Files"} {
		tx, ty := at(name)
		click(m, tx, ty, tea.MouseLeft)
	}

	fx, fy := at("Format on save")
	click(m, fx, fy, tea.MouseLeft)

	if !m.st.Settings.FmtSave {
		t.Fatal("a click on Format on save's row leaves it off")
	}

	// A dropdown opens its values under its row, on the current one, ticked.
	press(m, "shift+tab", "enter") // Appearance, Color theme

	sp := settingsBox(m)
	if sp == nil || sp.drop == nil || sp.drop.s.opts[sp.drop.sel] != "vscode" || !strings.Contains(checkWidths(t, m), "vscode-light") {
		t.Fatalf("the theme's dropdown: %+v", sp)
	}

	for sp.drop.s.opts[sp.drop.sel] != "vscode-light" {
		press(m, "down")
	}

	press(m, "enter")

	if out = checkWidths(t, m); m.st.Settings.Theme != "vscode-light" || sp.drop != nil || !strings.Contains(out, " vscode-light  ") {
		t.Fatalf("theme %q:\n%s", m.st.Settings.Theme, out)
	}

	// Opened again, right under its row, on the value it has; esc closes the dropdown alone.
	press(m, "enter")

	lines := strings.Split(checkWidths(t, m), "\n")
	r := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, "Color theme") })

	if sp.drop == nil || !strings.Contains(lines[r+1], "╭") || !strings.Contains(lines[r+4], "vscode-light       ✓") {
		t.Fatalf("reopened under row %d:\n%s", r, strings.Join(lines, "\n"))
	}

	press(m, "esc")

	if settingsBox(m) == nil || sp.drop != nil {
		t.Fatal("esc on a dropdown closes the box")
	}

	// A click takes a value as ⏎ does.
	press(m, "enter")

	vx, vy := at("vscode ")
	click(m, vx, vy, tea.MouseLeft)

	if m.st.Settings.Theme != "vscode" || sp.drop != nil {
		t.Fatalf("a click on vscode sets %q", m.st.Settings.Theme)
	}

	press(m, "enter", "down", "enter")

	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	checkWidths(t, m)

	press(m, "enter")
	m.Update(tea.WindowSizeMsg{Width: 24, Height: 20}) // narrower than the dropdown
	checkWidths(t, m)
	press(m, "esc")

	// ctrl+, again closes it; the palette still lists every setting.
	press(m, "ctrl+,")

	if m.modal != nil {
		t.Fatal("ctrl+, again leaves Settings open")
	}

	runCommand(t, m, "preferences.wordWrap")

	if !m.st.Settings.Wrap {
		t.Fatal("Preferences: Word wrap from the palette")
	}

	press(m, "ctrl+,", "q")

	if m.modal != nil {
		t.Fatal("q leaves Settings open")
	}
}

// The section and the row under the mouse light in the hover tint, alone.
func TestSettingsHover(t *testing.T) {
	m := testModelSized(t, 120, 30)
	press(m, "ctrl+,")

	x, y, _, _, _ := m.modal.rect(m)
	box := func() []string {
		lines, _, _ := m.modal.lines(m)
		return lines
	}

	m.Update(tea.MouseMotionMsg{X: x + 3, Y: y + 1 + settingsSecY + 1}) // Files

	if b := box(); !strings.Contains(ansi.Cut(b[1+settingsSecY+1], 0, settingsNavW), bgParams(pal.hoverBg)) {
		t.Fatalf("the section under the mouse is not lit: %q", b[1+settingsSecY+1])
	}

	click(m, x+3, y+1+settingsSecY+1, tea.MouseLeft)

	r := 1 + settingsTopH + 4                                           // Word wrap, under its group
	m.Update(tea.MouseMotionMsg{X: x + 1 + settingsNavW + 4, Y: y + r}) // in the rows

	if b := box(); !strings.Contains(b[r], bgParams(pal.hoverBg)) || strings.Contains(b[r+1], bgParams(pal.hoverBg)) {
		t.Fatalf("the row under the mouse, alone:\n%s", strings.Join(b, "\n"))
	}
}

// The search finds settings in every section by the words of their label,
// each under its section, its words lit; tab takes the keyboard to them,
// esc empties it, a section clicked leaves it.
func TestSettingsSearch(t *testing.T) {
	m := testModelSized(t, 120, 30)
	press(m, "ctrl+,", "/")

	sp := settingsBox(m)
	if sp == nil || !sp.q.Focused() || !strings.Contains(checkWidths(t, m), "tab settings") {
		t.Fatal("/ does not go to the search")
	}

	for _, r := range "wrap" {
		press(m, string(r))
	}

	out := checkWidths(t, m)
	_, y := at(t, m, "Word wrap")

	lines, _, _ := m.modal.lines(m)
	_, by, _, _, _ := m.modal.rect(m)
	above := ansi.Strip(ansi.Cut(lines[y-by-1], settingsNavW+1, ansi.StringWidth(lines[0])))

	if !strings.HasPrefix(strings.TrimSpace(above), "Files") || strings.Contains(out, "Color theme") {
		t.Fatalf("search for wrap:\n%s", out)
	}

	press(m, "enter") // ⏎ flips what it found, the search keeps the keyboard

	if !m.st.Settings.Wrap || !sp.q.Focused() {
		t.Fatalf("⏎ on Word wrap: %v, focused %v", m.st.Settings.Wrap, sp.q.Focused())
	}

	press(m, "tab", "space") // tab to the rows, space flips it back

	if m.st.Settings.Wrap || sp.q.Focused() || sp.q.Value() != "wrap" {
		t.Fatalf("tab and space: wrap %v, focused %v, query %q", m.st.Settings.Wrap, sp.q.Focused(), sp.q.Value())
	}

	press(m, "/", "z", "z", "z")

	if out = checkWidths(t, m); !strings.Contains(out, "No settings found") {
		t.Fatalf("no match:\n%s", out)
	}

	press(m, "tab", "G", "j") // no row to go to
	checkWidths(t, m)
	press(m, "/", "esc")

	if sp.q.Value() != "" || sp.q.Focused() || settingsBox(m) == nil || !strings.Contains(checkWidths(t, m), "Color theme") {
		t.Fatal("esc in the search closes it or keeps its words")
	}

	// A section clicked leaves the search.
	press(m, "/", "t", "a", "b")

	x, y, _, _, _ := m.modal.rect(m)
	click(m, x+3, y+1+settingsSecY+1, tea.MouseLeft) // Files

	if sp.q.Value() != "" || sp.sec != 1 || !strings.Contains(checkWidths(t, m), "Hidden files") {
		t.Fatalf("a section clicked: query %q section %d", sp.q.Value(), sp.sec)
	}
}
