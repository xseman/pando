package ui

import (
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
	"github.com/xseman/pando/internal/update"
)

// hostCard is what a host's name in Sessions tells once the pointer rested on
// it: how busy the machine is, as much as host_card names, or why it is not
// reached, over buttons that go on to it.
type hostCard struct {
	row      agRow // the heading with the name
	host     string
	y        int // the heading's row on the screen
	from, to int // the name's cells in it
}

// The card's width, and of a figure in it the label and the meter.
const (
	hostCardW  = 43
	hostLabelW = 8
	hostMeterW = 16
)

// hostUnder is the card of the host whose name the pointer is on, nil for none
// and without host_hover.
func (m *Model) hostUnder() *hostCard {
	if !m.st.Settings.HostHover {
		return nil
	}

	rows := m.ag.rows(m)

	i := m.ag.rowAt(m, rows, m.hoverRow(viewAgents))
	if i < 0 || !rows[i].heads() || rows[i].many {
		return nil
	}

	host, _ := proto.SplitHost(rows[i].project)
	from := m.viewRect(viewAgents).x + m.ag.hostX

	to := from + strWidth(host)
	if m.mouseX < from || m.mouseX >= to {
		return nil
	}

	return &hostCard{row: rows[i], host: host, y: m.mouseY, from: from, to: to}
}

// machine is the card's host; ok is false once it left hosts.
func (c *hostCard) machine(m *Model) (h proto.Host, ok bool) {
	i := slices.IndexFunc(m.hosts, func(h proto.Host) bool { return h.Name == c.host })
	if i < 0 {
		return h, false
	}

	return m.hosts[i], true
}

// hostActs are the card's buttons: h's page, then what h needs before anything
// else works there, if it does.
func (m *Model) hostActs(h proto.Host) []linkAct {
	act := func(label string, run func(*Model) tea.Cmd) linkAct {
		return linkAct{item{label: label, run: run}, label}
	}

	var acts []linkAct
	if m.viewOn(viewMachines) {
		acts = append(acts, act("Machine details", func(m *Model) tea.Cmd { return m.openMachines(h.Name) }))
	}

	switch {
	case h.Old || h.Behind:
		label := "Update"
		if h.Brings != "" && h.Brings != update.Dev {
			label = truncate("Update to "+h.Brings, 20, "") // what the card has room for
		}

		return append(acts, act(label+"…", func(m *Model) tea.Cmd { return m.updateHosts(h.Name) }))

	case h.State != "connected":
		return append(acts, act("Reconnect", func(*Model) tea.Cmd { return reconnectHost(h.Name) }))
	}

	return append(acts, act("Add project…", func(m *Model) tea.Cmd { return m.addProjectOn(h.Name) }))
}

// hostLines are the card's rows over its buttons, their left and right end.
func (m *Model) hostLines(h proto.Host) [][2][]seg {
	name := []seg{sg(h.Name, fg(m.hostColor(h.Name)).Bold(true))}

	says := func(head, why string) [][2][]seg {
		lines := [][2][]seg{{name, {sg(head, dim)}}}
		if why == "" {
			return lines
		}

		for l := range strings.SplitSeq(ansi.Wrap(why, hostCardW-4, ""), "\n") {
			lines = append(lines, [2][]seg{{sg(l, dim)}})
		}

		return lines
	}

	if h.State != "connected" {
		return says(ifElse(h.State == "unreachable", "offline", h.State), reason(h))
	}

	about := strings.Trim(h.System+" · "+h.Version, " ·")
	shown := m.st.Settings.HostCard

	msg, answered := m.mp.loads[h.Name]
	if msg.err != nil && len(shown) > 0 {
		why, _, _ := strings.Cut(unmeasured(msg), " · ") // then the key for it, which is the page's

		return says(about, why)
	}

	lines := says(about, "")

	for _, f := range loadFigures(msg.load) {
		if !slices.Contains(shown, strings.ToLower(f.label)) {
			continue
		}

		value := ifElse(answered, f.value, "–")
		left := append([]seg{sg(pad(f.label, hostLabelW, false), dim)}, limitMeter(hostMeterW, f.pct, nil, plain)...)
		lines = append(lines, [2][]seg{left, {sg(value, levelStyle(f.pct, plain))}})
	}

	return lines
}

// hostCardAt is where the card lies (hostCard.place). ok is false while there
// is none: like a tip it goes once the pointer stopped (tipLinger), unless it
// stopped on the card.
func (m *Model) hostCardAt() (at box, ok bool) {
	c := m.hostCard
	if c == nil || m.modal != nil || m.drag != nil || !m.shown(viewAgents) {
		return at, false
	}

	h, ok := c.machine(m)
	if !ok {
		return at, false
	}

	rows := m.ag.rows(m)
	if i := m.ag.rowAt(m, rows, c.y-m.bodyTop(viewAgents)); i < 0 || !rows[i].same(c.row) { // the list went on under it
		return at, false
	}

	at = c.place(m, len(m.hostLines(h))+4) // two edges, a rule and the buttons

	return at, at.has(m.mouseX, m.mouseY) || time.Since(m.mouseAt) < tipLinger
}

// place puts a card h rows high by the name where the screen has room: over it,
// else beside it, and only then under it, where it hides what the pointer
// goes on to. Over and under it goes on to the right from the name, else to
// the left.
func (c *hostCard) place(m *Model, h int) box {
	const edge = 2 // the card's side and its margin

	at := box{x: max(c.from-edge, 0), y: c.y - h, w: hostCardW, h: h}
	if at.x+at.w > m.w {
		at.x = max(c.to+edge-at.w, 0)
	}

	if at.y >= 0 {
		return at
	}

	beside := at
	beside.y = max(min(c.y-1, m.panelH()-h), 0) // its name on the row of the name

	if beside.x = c.to + 1; beside.x+at.w <= m.w {
		return beside
	}

	if beside.x = c.from - 1 - at.w; beside.x >= 0 {
		return beside
	}

	at.y = c.y + 1

	return at
}

// has reports screen cell (x, y) in the box.
func (b box) has(x, y int) bool { return x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h }

// overHostCard reports screen cell (x, y) on the card.
func (m *Model) overHostCard(x, y int) bool {
	at, ok := m.hostCardAt()

	return ok && at.has(x, y)
}

// hostButtons are the buttons of the card on screen, hot the one under the
// pointer, -1 for none.
func (m *Model) hostButtons() (acts []linkAct, hot int) {
	at, ok := m.hostCardAt()
	if !ok {
		return nil, -1
	}

	h, _ := m.hostCard.machine(m)

	acts = m.hostActs(h)
	if m.mouseY != at.y+at.h-2 {
		return acts, -1
	}

	return acts, buttonAt(acts, m.mouseX-at.x-1)
}

// restHost puts the card up once the pointer has rested on a host's name, and
// drops one that is gone.
func (m *Model) restHost() {
	if _, ok := m.hostCardAt(); ok {
		return
	}

	m.hostCard = nil
	if m.tipShown() {
		m.hostCard = m.hostUnder()
	}
}

// hostCardMouse is the mouse while the card is up; ok is false off it, where
// anything but moving along the name puts it away.
func (m *Model) hostCardMouse(msg tea.MouseMsg) (cmd tea.Cmd, ok bool) {
	c, mo := m.hostCard, msg.Mouse()
	if c == nil {
		return nil, false
	}

	at, up := m.hostCardAt()
	if !up || !at.has(mo.X, mo.Y) {
		onName := mo.Y == c.y && mo.X >= c.from-1 && mo.X <= c.to // and the cell between it and a card beside it
		if _, motion := msg.(tea.MouseMotionMsg); !up || !motion || !onName {
			m.hostCard = nil
		}

		return nil, false
	}

	acts, hot := m.hostButtons()
	if _, click := msg.(tea.MouseClickMsg); !click || mo.Button != tea.MouseLeft || hot < 0 {
		return nil, true
	}

	m.hostCard = nil
	m.termOf(m.overText(mo.X, mo.Y)).followed = true // the release is not the app's

	return acts[hot].run(m), true
}

// hostBox draws the card; ok is false while there is none.
func (m *Model) hostBox() (lines []string, at box, ok bool) {
	at, ok = m.hostCardAt()
	if !ok {
		return nil, at, false
	}

	h, _ := m.hostCard.machine(m)
	f := frameOf()
	side := f.st.Render(frameSide)
	margin := sg(" ", plain)
	lines = []string{f.titled(m, at.w, "", seg{})}

	for _, l := range m.hostLines(h) {
		lines = append(lines, side+row(at.w-2, 0, append([]seg{margin}, l[0]...), append(l[1], margin)...)+side)
	}

	buttons := drawButtons(m.hostButtons())

	return append(lines, f.rule(at.w), side+buttons+blank(at.w-2-strWidth(buttons))+side, f.bottom(at.w)), at, true
}
