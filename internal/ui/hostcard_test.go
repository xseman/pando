package ui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// hostCardModel is machinesModel with the pointer resting on box's name in
// Sessions, docked on side ("left" or "right"), and box as h.
func hostCardModel(t *testing.T, side string, h proto.Host) (m *Model, x, y int) {
	t.Helper()

	m = machinesModel(t)
	m.st.Left, m.st.Right = []string{"files"}, []string{"agents"}

	if side == "left" {
		m.st.Left, m.st.Right = m.st.Right, m.st.Left
	}

	m.showView(viewAgents)

	for _, id := range []string{"s7", "s8", "s9", "s99"} { // room over box's heading for the card
		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: id, Workspace: m.wss[0].Path, Agent: "claude"}, Status: "idle"})
	}

	h.Name, h.Home = "box", m.hosts[0].Home
	m.hosts[0] = h
	m.st.Settings.HostHover, m.st.Settings.HostCard = true, proto.HostFigures()

	const gb = 1 << 30

	gpu := 41.0

	m.mp.onLoad(loadMsg{host: "box", load: proto.Load{CPU: 23, GPU: &gpu, MemUsed: 26 * gb, MemTotal: 64 * gb, DiskFree: 212 * gb, DiskTotal: 960 * gb}})

	x, y = restOnBox(t, m)

	return m, x, y
}

// restOnBox rests the pointer on box's name in Sessions.
func restOnBox(t *testing.T, m *Model) (x, y int) {
	t.Helper()

	x, y = at(t, m, "│ box")
	x += 3

	pointAt(m, x, y)
	m.View() // finds where the name is
	elapse(m, tipDelay)
	m.Update(tipWakeMsg{})

	return x, y
}

var boxUp = proto.Host{State: "connected", System: "linux/arm64", Version: "v1.2.0"}

// TestHostCard: a card comes up right over a host's name the pointer rests on,
// stays on the way up to its buttons with the name's row alone lit, and one
// clicked opens the host's page.
func TestHostCard(t *testing.T) {
	for _, side := range []string{"left", "right"} {
		t.Run(side, func(t *testing.T) {
			m, x, y := hostCardModel(t, side, boxUp)

			screen := checkWidths(t, m)
			for _, want := range []string{"linux/arm64 · v1.2.0", "23%", "41%", "26 / 64 GB", "212.0 GB free"} {
				if !strings.Contains(screen, want) {
					t.Fatalf("no %q in the card:\n%s", want, screen)
				}
			}

			card, _ := m.hostCardAt()
			if card.y+card.h != y || x < card.x || x >= card.x+card.w {
				t.Fatalf("the card at %+v is not over the name at %d,%d", card, x, y)
			}

			bx, by := at(t, m, "Machine Details")
			for ; y != by; y-- {
				pointAt(m, x, y)
			}

			for step := ifElse(bx < x, -1, 1); x != bx; x += step {
				pointAt(m, x, y)
				m.View()

				if m.tip != "" {
					t.Fatalf("the card lets the pointer through to %q", m.tip)
				}
			}

			elapse(m, 2*tipLinger) // on the card it waits for the click
			pointAt(m, bx, by)

			if m.pointerShape() != "pointer" || !strings.Contains(m.View().Content, "Machine Details") {
				t.Fatal("the card went from under the pointer")
			}

			m.Update(tea.MouseClickMsg{X: bx, Y: by, Button: tea.MouseLeft})

			if m.hostCard != nil || !m.shown(viewMachines) || m.mp.sel != "m:box" {
				t.Fatalf("Machines on screen %v at %q, the card still up %v", m.shown(viewMachines), m.mp.sel, m.hostCard != nil)
			}
		})
	}
}

// TestHostCardPlaces: the card is over the name, beside it where the rows above
// are too few, and under it only on a screen too narrow for that; it turns
// to the left where the right has no room.
func TestHostCardPlaces(t *testing.T) {
	for name, tc := range map[string]struct {
		side  string
		top   bool // the name is near the top of the screen
		width int
		want  func(c *hostCard, h int) (x, y int)
	}{
		"over":        {"left", false, 140, func(c *hostCard, h int) (x, y int) { return c.from - 2, c.y - h }},
		"over, left":  {"right", false, 140, func(c *hostCard, h int) (x, y int) { return c.to + 2 - hostCardW, c.y - h }},
		"right of it": {"left", true, 140, func(c *hostCard, _ int) (x, y int) { return c.to + 1, c.y - 1 }},
		"left of it":  {"right", true, 140, func(c *hostCard, _ int) (x, y int) { return c.from - 1 - hostCardW, c.y - 1 }},
		"under":       {"left", true, 54, func(c *hostCard, _ int) (x, y int) { return c.from - 2, c.y + 1 }},
	} {
		t.Run(name, func(t *testing.T) {
			m, _, _ := hostCardModel(t, tc.side, boxUp)
			m.focus = onSide // a narrow screen shows the panel with the keyboard

			if tc.top {
				m.sessions = slices.DeleteFunc(m.sessions, func(s proto.Session) bool { return s.ID > "s6" })
			}

			m.Update(tea.WindowSizeMsg{Width: tc.width, Height: m.h})
			m.hostCard = nil
			restOnBox(t, m)

			if got := checkWidths(t, m); !strings.Contains(got, "Machine Details") {
				t.Fatalf("no card:\n%s", got)
			}

			at, _ := m.hostCardAt()
			if x, y := tc.want(m.hostCard, at.h); at.x != x || at.y != y {
				t.Fatalf("the card is at %d,%d, want %d,%d:\n%s", at.x, at.y, x, y, checkWidths(t, m))
			}
		})
	}
}

// TestHostCardSays: what the card has for a host that needs something first.
func TestHostCardSays(t *testing.T) {
	for name, tc := range map[string]struct {
		host         proto.Host
		says, button string
	}{
		"offline": {proto.Host{State: "unreachable", Error: "ssh: connect to host box port 22: timed out"}, "port 22: timed out", "│ Machine Details │ Reconnect "},
		"behind":  {proto.Host{State: "connected", Version: "v1.1.0", Behind: true, Brings: "v1.2.0"}, "v1.1.0", "│ Machine Details │ Update to v1.2.0… "},
		"long":    {proto.Host{State: "connected", Version: "v1.1.0", Behind: true, Brings: "v1.2.0-rc.1+build.5"}, "v1.1.0", "│ Machine Details │ Update to v1.2.0-rc.… "},
		"too old": {proto.Host{State: "unreachable", Error: "too old", Old: true}, "too old", "│ Machine Details │ Update… "},
	} {
		t.Run(name, func(t *testing.T) {
			m, _, _ := hostCardModel(t, "right", tc.host)

			screen := checkWidths(t, m)
			if !strings.Contains(screen, tc.says) || !strings.Contains(screen, tc.button) {
				t.Fatalf("no %q over %q:\n%s", tc.says, tc.button, screen)
			}
		})
	}
}

// TestHostCardFigures: the card has the figures host_card names, in the order
// of Machines. With none it is the name over its buttons, about a pando too old
// to measure too, and no machine is asked how busy it is.
func TestHostCardFigures(t *testing.T) {
	m, _, _ := hostCardModel(t, "right", boxUp)
	pick := func(figures ...string) (rows []string) {
		m.setSettings(map[string]any{"host_card": figures})

		at, _ := m.hostCardAt()
		for _, l := range strings.Split(checkWidths(t, m), "\n")[at.y+1 : at.y+at.h-1] {
			rows = append(rows, strings.Fields(ansi.Cut(l, at.x+1, at.x+at.w-1))[0])
		}

		return rows
	}

	rule := strings.Repeat(frameLine, hostCardW-2)

	if got := pick("disk", "gpu"); !slices.Equal(got, []string{"box", "GPU", "Disk", rule, "Machine"}) {
		t.Fatalf("the card's rows with disk and gpu: %q", got)
	}

	for name, msg := range map[string]loadMsg{"measured": {host: "box"}, "too old": {host: "box", err: errors.New(`unknown method "host.load"`)}} {
		m.mp.onLoad(msg)

		if got := pick(); !slices.Equal(got, []string{"box", rule, "Machine"}) {
			t.Fatalf("%s: the card's rows with no figure: %q", name, got)
		}
	}

	m.mp.measuring = false
	if m.measure() != nil {
		t.Fatal("measured for a card that does not say it")
	}
}

// TestHostCardOff: without host_hover a host's name is as the rest of its row,
// with no line under it and no card.
func TestHostCardOff(t *testing.T) {
	m, x, y := hostCardModel(t, "right", boxUp)
	pointAt(m, x, y+2) // the card goes
	m.setSettings(map[string]any{"host_hover": false})
	restOnBox(t, m)

	if screen := m.View().Content; m.hostCard != nil || strings.Contains(strings.Split(screen, "\n")[y], "\x1b[1;4;") {
		t.Fatalf("resting on the name still does something:\n%s", ansi.Strip(screen))
	}
}

// TestHostNameUnderlined: a host's name in Sessions is underlined while the
// pointer is on it, before its card is up, and while it is on the card.
func TestHostNameUnderlined(t *testing.T) {
	m, x, y := hostCardModel(t, "right", boxUp)
	underlined := func() bool {
		before, _, _ := strings.Cut(strings.Split(m.View().Content, "\n")[y], "box")

		return strings.HasPrefix(before[strings.LastIndex(before, "\x1b["):], "\x1b[1;4;") // bold and underlined
	}

	card, _ := m.hostCardAt()
	pointAt(m, card.x+3, card.y+1)

	if !underlined() {
		t.Error("not underlined with the pointer on the card")
	}

	pointAt(m, x, y+2)

	if underlined() {
		t.Error("underlined with the pointer off the name")
	}

	pointAt(m, x, y)

	if !underlined() || m.hostCard != nil {
		t.Error("not underlined at once under the pointer")
	}

	pointAt(m, x-6, y)

	if underlined() {
		t.Error("underlined with the pointer on the project's name")
	}
}

// TestHostCardGoes: what puts the card away, on screen too.
func TestHostCardGoes(t *testing.T) {
	for name, do := range map[string]func(m *Model, x, y int){
		"off the name":  func(m *Model, x, y int) { pointAt(m, x, y+2) },
		"a click":       func(m *Model, x, y int) { m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}) },
		"a key":         func(m *Model, _, _ int) { m.Update(tea.KeyPressMsg{Code: tea.KeyDown}) },
		"its host gone": func(m *Model, _, _ int) { m.hosts = m.hosts[1:]; m.Update(tipWakeMsg{}) },
		"a rest": func(m *Model, _, _ int) {
			elapse(m, tipLinger)
			m.Update(tipWakeMsg{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			m, x, y := hostCardModel(t, "right", boxUp)
			if !strings.Contains(m.View().Content, "Add Project…") {
				t.Fatal("no card for the host")
			}

			do(m, x, y)

			if strings.Contains(ansi.Strip(m.View().Content), "Add Project…") {
				t.Fatal("the card is still up")
			}
		})
	}
}

// TestHostCardMeasures: a card alone has the machines measured, as Machines on
// screen does.
func TestHostCardMeasures(t *testing.T) {
	m, _, _ := hostCardModel(t, "right", boxUp)
	if !m.mp.asked["box"] {
		t.Fatal("the card is up and box was not asked how busy it is")
	}

	m.hostCard, m.mp.measuring = nil, false
	if m.measure() != nil {
		t.Fatal("measured with neither the card nor Machines on screen")
	}
}
