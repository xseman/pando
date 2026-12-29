package ui

import (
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

	for _, id := range []string{"s7", "s8", "s9"} { // room over box's heading for the card
		m.sessions = append(m.sessions, proto.Session{SessionSpec: proto.SessionSpec{ID: id, Workspace: m.wss[0].Path, Agent: "claude"}, Status: "idle"})
	}

	h.Name, h.Home = "box", m.hosts[0].Home
	m.hosts[0] = h

	const gb = 1 << 30

	m.mp.onLoad(loadMsg{host: "box", load: proto.Load{CPU: 23, MemUsed: 26 * gb, MemTotal: 64 * gb, DiskFree: 212 * gb, DiskTotal: 960 * gb}})

	x, y = at(t, m, "│ box")
	x += 3

	pointAt(m, x, y)
	m.View() // finds where the name is
	elapse(m, tipDelay)
	m.Update(tipWakeMsg{})

	return m, x, y
}

var boxUp = proto.Host{State: "connected", System: "linux/arm64", Version: "v1.2.0"}

// TestHostCard: a card comes up beside the panel for a host's name the pointer
// rests on, stays on the way to its buttons, which are on the name's row, and
// one clicked opens the host's page.
func TestHostCard(t *testing.T) {
	for _, side := range []string{"left", "right"} {
		t.Run(side, func(t *testing.T) {
			m, x, y := hostCardModel(t, side, boxUp)

			screen := checkWidths(t, m)
			for _, want := range []string{"linux/arm64 · v1.2.0", "23%", "26 / 64 GB", "212.0 GB free"} {
				if !strings.Contains(screen, want) {
					t.Fatalf("no %q in the card:\n%s", want, screen)
				}
			}

			card, _ := m.hostCardAt()
			rc := m.viewRect(viewAgents)

			if card.x < rc.x+rc.w && rc.x < card.x+card.w {
				t.Fatalf("the card at %+v covers Sessions at %+v", card, rc)
			}

			bx, by := at(t, m, "Machine Details")
			if by != y {
				t.Fatalf("the buttons are on row %d, the name on %d", by, y)
			}

			for step := ifElse(bx < x, -1, 1); x != bx; x += step {
				pointAt(m, x, y)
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

// TestHostCardSays: what the card has for a host that needs something first.
func TestHostCardSays(t *testing.T) {
	for name, tc := range map[string]struct {
		host         proto.Host
		says, button string
	}{
		"offline": {proto.Host{State: "unreachable", Error: "ssh: connect to host box port 22: timed out"}, "port 22: timed out", "│ Reconnect │ Machine Details"},
		"behind":  {proto.Host{State: "connected", Version: "v1.1.0", Behind: true}, "v1.1.0", "│ Update pando… │ Machine Details"},
		"too old": {proto.Host{State: "unreachable", Error: "too old", Old: true}, "too old", "│ Update pando… │ Machine Details"},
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

// TestHostCardGoes: what puts the card away, on screen too.
func TestHostCardGoes(t *testing.T) {
	for name, do := range map[string]func(m *Model, x, y int){
		"off the name":  func(m *Model, x, y int) { pointAt(m, x, y-2) },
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
