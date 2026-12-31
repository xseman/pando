package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/proto"
)

// barModel is testModel with the menu row on, in a terminal of 100 by 30.
func barModel(t *testing.T) *Model {
	t.Helper()

	m := testModelSized(t, 100, 30)
	m.setSettings(map[string]any{"menu": menuRow})

	return m
}

func pointAt(m *Model, x, y int) { m.Update(tea.MouseMotionMsg{X: x, Y: y}) }

func TestMenuRowTakesALine(t *testing.T) {
	m := barModel(t)
	if out := checkWidths(t, m); m.h != 29 || !strings.HasPrefix(out, "  Session   File   Edit   Go   Git   View ") {
		t.Fatalf("height %d:\n%s", m.h, out)
	}

	// What is under the row answers where it is drawn.
	x, y := at(t, m, "Sessions")
	click(m, x+1, y, tea.MouseLeft)

	if m.side != viewAgents {
		t.Fatalf("a click on Sessions at %d,%d: view %v", x, y, m.side)
	}

	m.Update(tea.WindowSizeMsg{Width: 100, Height: 12}) // too low for it

	if out := checkWidths(t, m); m.h != 12 || strings.Contains(out, "Edit   Go") {
		t.Fatalf("height %d of 12:\n%s", m.h, out)
	}

	m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	m.setSettings(map[string]any{"menu": "off"})

	checkWidths(t, m)

	if m.h != 30 || m.barH != 0 {
		t.Fatalf("switched off: height %d, row %d", m.h, m.barH)
	}
}

// A state from a daemon of before the setting has the button.
func TestMenuOldDaemon(t *testing.T) {
	if menu := proto.NewState().Settings.Menu; menu != menuButton {
		t.Fatalf("%q by default", menu)
	}
}

func TestMenuRowMouse(t *testing.T) {
	m := barModel(t)

	click(m, 11, 0, tea.MouseLeft)

	if m.modal == nil || labels(m)[0] != "New Untitled File" {
		t.Fatalf("a click on File: %+v", m.modal)
	}

	if out := checkWidths(t, m); !strings.HasPrefix(strings.Split(out, "\n")[1][11:], "╭") && !strings.Contains(strings.Split(out, "\n")[1], "╭─") {
		t.Fatalf("not right under the row:\n%s", out)
	}

	x, _ := at(t, m, "View")
	pointAt(m, x, 0)

	if m.modal == nil || !strings.HasSuffix(labels(m)[0], "Sessions") {
		t.Fatalf("the pointer on View: %+v", labels(m))
	}

	click(m, x, 0, tea.MouseLeft)

	if m.modal != nil {
		t.Fatal("a second click left it open")
	}

	// Outside every title it shuts too, and opens nothing by itself.
	click(m, 11, 0, tea.MouseLeft)
	click(m, 90, 0, tea.MouseLeft)
	pointAt(m, x, 0)

	if m.modal != nil {
		t.Fatal("open after a click beside the titles")
	}
}

// The button before the tabs has every menu behind it, each beside its row.
func TestMenuButton(t *testing.T) {
	m := testModelSized(t, 100, 40)
	m.setSettings(map[string]any{"menu": menuButton})

	x, y := at(t, m, "≡")
	click(m, x, y, tea.MouseLeft)

	l := labels(m)
	if m.modal.items[5].sub == nil || l[0] != "Session" || !slices.Contains(l, "Open Settings") || l[len(l)-1] != "Quit" {
		t.Fatalf("a click on ≡: %q", l)
	}

	if slices.ContainsFunc(m.barSession(), func(it item) bool { return it.label == "Quit" }) {
		t.Fatal("Quit in Session too")
	}

	x, y = at(t, m, "Edit  ")
	pointAt(m, x, y)

	if m.modal.under == nil || labels(m)[0] != "Undo" {
		t.Fatalf("the pointer on Edit: %q", labels(m))
	}

	if _, y2 := at(t, m, "Undo"); y2 != y {
		t.Fatalf("Undo in row %d, Edit in %d", y2, y)
	}

	// Along the row into the menu beside it nothing changes; another row has its own.
	edit := m.modal
	pointAt(m, x+3, y)

	if m.modal != edit {
		t.Fatal("the same row opened it again")
	}

	pointAt(m, x, y+1)

	if m.modal.under == nil || labels(m)[0] != "Go to Session…" {
		t.Fatalf("the pointer on Go: %q", labels(m))
	}

	// The keyboard: ← back to the list, → in again, F10 shuts both.
	press(m, "left")

	if m.modal.under != nil {
		t.Fatal("← left the menu open")
	}

	press(m, "up", "right")

	if m.modal.under == nil || labels(m)[0] != "Undo" {
		t.Fatalf("→ on Edit: %q", labels(m))
	}

	press(m, "f10")

	if m.modal != nil {
		t.Fatal("F10 left them open")
	}

	press(m, "f10")
	pointAt(m, x, y)
	click(m, 90, 35, tea.MouseLeft)

	if m.modal != nil {
		t.Fatal("a click outside both left them open")
	}
}

// ≡ stays before the tabs: none is dropped before it, and » never hides it.
func TestMenuButtonStaysFirst(t *testing.T) {
	m := testModelSized(t, 160, 30)
	m.setSettings(map[string]any{"menu": menuButton})

	m.st.Width = 60
	dragTo(t, m, "git", firstTab, tabsAt)

	tabs, _ := m.layTools(m.side)
	if tabs[0].id != menuTab || m.docked()[0][0] != "git" {
		t.Fatalf("Changes let go on ≡: %+v, %v", tabs, m.docked())
	}

	m.st.Width = shutSideW
	if tabs, _ = m.layTools(m.side); tabs[0].id != menuTab {
		t.Fatalf("in a narrow panel: %+v", tabs)
	}
}

func TestMenuRowKeys(t *testing.T) {
	m := barModel(t)

	press(m, "f10")

	if m.modal == nil || m.modal.bar != 1 {
		t.Fatalf("F10: %+v", m.modal)
	}

	press(m, "right") // New Session has a menu beside it: into that, not along the row

	if m.modal.under == nil || m.openedBar() != 0 {
		t.Fatalf("→ on New Session: %q", labels(m))
	}

	press(m, "left", "left") // out of it, then round to the last

	if n := len(m.barMenus()); m.modal.bar != n {
		t.Fatalf("← from the first: menu %d of %d", m.modal.bar, n)
	}

	for !strings.HasSuffix(m.modal.disp[m.modal.l.sel].label, "Word Wrap") {
		press(m, "down")
	}

	press(m, "enter")

	if !m.st.Settings.Wrap || m.modal != nil {
		t.Fatalf("Word Wrap: %v, open %v", m.st.Settings.Wrap, m.modal != nil)
	}

	// The check stands before what is on.
	m.openBar(len(m.barMenus()) - 1)

	if l := labels(m); !slices.Contains(l, "✓ Word Wrap") || !slices.Contains(l, "✓ Files") || !slices.Contains(l, "  Changes") {
		t.Fatalf("checks: %q", l)
	}
}

// Every label the menus pick is a command: one misspelt would stay grey for good.
func TestMenusPickCommands(t *testing.T) {
	m, _ := diagModel(t)
	m.st.Settings.Menu = menuRow

	mustWrite(t, filepath.Join(m.ws, "other.go"), "package x\n")
	fire(m, m.openFile(filepath.Join(m.ws, "other.go"), true))
	fire(m, m.showEditor(0))

	for _, b := range m.barMenus() {
		for _, it := range b.items(m) {
			if it.run == nil && !it.sep && it.label != "Close Other Editors" && !strings.HasSuffix(it.label, "Maximized Editor Group") {
				t.Errorf("%s: no command %q", b.title, it.label)
			}
		}
	}
}

// TestNewSessionCascade is + on a project with two worktrees by mouse: each
// step opens beside the last one's row, all stay on screen, and a click on the
// agent under its profiles starts it at once.
func TestNewSessionCascade(t *testing.T) {
	m := usageModel(t)
	m.st.Agents = map[string][]string{"claude": {"sh"}, "codex": {"sh"}} // installed on CI too
	m.st.Active = map[string][]string{"claude": workEnv}
	m.clicked, m.mouseX, m.mouseY = true, 5, 3
	m.wss = append(m.wss, proto.Workspace{Path: t.TempDir(), Project: m.ws, Branch: "feat"})

	_ = m.drop(m.worktreeMenu(m.ws))
	first := m.modal

	x, y := at(t, m, "⌂ main  ")
	if first.x != 4 || first.y != 4 {
		t.Fatalf("the menu opens at %d,%d, not under the pointer", first.x, first.y)
	}

	pointAt(m, x, y) // the row it opens on, too

	x, y = at(t, m, "claude ")
	pointAt(m, x, y)

	if m.modal.under == nil || m.modal.under.under != first || !slices.Equal(itemLabels(m.modal.items), []string{"default", "work"}) || !m.modal.items[1].lead {
		t.Fatalf("claude's profiles: %+v", m.modal)
	}

	at(t, m, "New Worktree…") // the first menu is still there
	at(t, m, "work ›")
	at(t, m, "Max 5x")

	// Back on the first menu, past the one between.
	fx, fy := at(t, m, "⑂ feat")
	pointAt(m, fx, fy)

	if m.modal.under != first || first.l.sel != 1 {
		t.Fatalf("the pointer on feat: %q", labels(m))
	}

	x, y = at(t, m, "claude ")
	pointAt(m, x, y)
	click(m, x, y, tea.MouseLeft)

	if m.modal != nil {
		t.Fatalf("a click on claude did not start it: %q", labels(m))
	}

	// Short of room the profiles go under claude's row, never over it.
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 30})

	m.clicked = true
	_ = m.harnessPicker(m.ws)
	x, y = at(t, m, "claude ")
	pointAt(m, x, y)

	if _, top, _, _, _ := m.modal.rect(m); m.modal.under == nil || top != y+1 {
		t.Fatalf("the profiles open at row %d, claude is on %d", top, y)
	}
}

// Menus opened at the right edge, as from a panel there, go to the left one
// after another, so every row of each stays under the pointer's reach.
func TestMenusOpenToTheLeft(t *testing.T) {
	m := testModelSized(t, 100, 30)
	run := func(*Model) tea.Cmd { return nil }
	last := listed("Second", []item{{label: "Third", run: run}})
	first := newMenu("", 80, 5, item{label: "Above", run: run}, listed("First", []item{last}), item{label: "Below", run: run})
	m.modal = first

	press(m, "down", "right")

	second := m.modal
	x1, y1, _, _, _ := first.rect(m)
	x2, y2, w2, _, _ := second.rect(m)

	if second.under != first || x2+w2 != x1 || y2 != y1+1 {
		t.Fatalf("the second menu is at %d,%d, %d wide, the first at %d,%d", x2, y2, w2, x1, y1)
	}

	press(m, "right")

	x3, _, w3, _, _ := m.modal.rect(m)

	if m.modal.under != second || x3+w3 != x2 {
		t.Fatalf("the third menu is at %d, %d wide, the second at %d", x3, w3, x2)
	}

	x, y := at(t, m, "Below")
	pointAt(m, x, y)

	if m.modal != first || first.l.sel != 2 {
		t.Fatalf("the pointer on Below: %q", labels(m))
	}
}
