package ui

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/xseman/pando/internal/proto"
)

// machine is this one or a host, as Machines lists it.
type machine struct {
	host string // "" for this machine
	h    proto.Host
}

// machines are this machine, then the hosts in their order.
func (m *Model) machines() []machine {
	out := []machine{{h: proto.Host{State: "connected", System: runtime.GOOS + "/" + runtime.GOARCH, Version: m.upd.Current}}}

	for _, h := range m.hosts {
		out = append(out, machine{host: h.Name, h: h})
	}

	return out
}

// reason is why h is not reached, without the address the page says: ssh
// says "ssh: connect to host ADDRESS port 22: …".
func reason(h proto.Host) string {
	if rest, ok := strings.CutPrefix(h.Error, "ssh: connect to host "); ok {
		if _, port, ok := strings.Cut(rest, " "); ok {
			return port
		}
	}

	return h.Error
}

// loadFound asks the daemon for the machines that can be added.
func loadFound() tea.Cmd {
	return load("host.find", func(v []proto.HostCandidate) tea.Msg { return foundMsg(v) })
}

// foundMsg is host.find's answer.
type foundMsg []proto.HostCandidate

// addedMsg ends host.add for a machine found: err is why it is not in hosts.
type addedMsg struct {
	name    string
	install bool
	err     error
}

// madeThereMsg is project.host's answer for a new session on another
// machine: the project there, where the session starts.
type madeThereMsg struct {
	path, agent string
	cmd         []string
	err         error
}

// addHost adds name to hosts, copying this pando there with install.
func (m *Model) addHost(name string, install bool) tea.Cmd {
	return func() tea.Msg {
		err := proto.Call("host.add", proto.HostAddParams{Name: name, Install: install}, nil)

		return addedMsg{name, install, err}
	}
}

// addFound adds machine name, saying so: ssh may take a while to answer.
func (m *Model) addFound(name string) tea.Cmd {
	return tea.Batch(flash("adding "+name+"…", false), m.addHost(name, false))
}

// onAdded marks how adding a machine went: a machine with no pando offers
// Install and Add next.
func (m *Model) onAdded(msg addedMsg) tea.Cmd {
	switch {
	case msg.err == nil:
		m.found = slices.DeleteFunc(m.found, func(c proto.HostCandidate) bool { return c.Name == msg.name })

		if !slices.ContainsFunc(m.hosts, func(h proto.Host) bool { return h.Name == msg.name }) { // on the page before host.list says so
			m.hosts = append(m.hosts, proto.Host{Name: msg.name, State: "connecting"})
		}

		m.mp.show(msg.name)

		return tea.Batch(flash(msg.name+" added", false), loadHosts())

	case !msg.install && strings.Contains(msg.err.Error(), proto.NoPando):
		return m.installHost(msg.name)
	}

	return flash(msg.name+": "+msg.err.Error(), true)
}

// installHost asks before putting pando on name.
func (m *Model) installHost(name string) tea.Cmd {
	m.modal = newDialog("Install pando in "+name+":~/.local/bin and add "+name+"?",
		item{label: "Install and Add", run: func(m *Model) tea.Cmd { return m.addHost(name, true) }},
		item{label: "Cancel"})

	return nil
}

// FoundPando is what a machine host.find found says of its pando: "pando 1.2.3",
// "no pando", or "" when ssh did not reach it.
func FoundPando(c proto.HostCandidate) string {
	switch c.Version {
	case "":
		return ""
	case proto.NoVersion:
		return "no pando"
	}

	return "pando " + c.Version
}

const addMachineTitle = "Add Machine"

// addMachine asks which machine to add: one Tailscale or ~/.ssh/config
// knows, or any ssh destination typed in its filter. One without pando asks
// to install it next (onAdded).
func (m *Model) addMachine() tea.Cmd {
	var md *modal

	other := item{label: "Other ssh destination…", hint: "what is typed, as user@host", always: true, run: func(m *Model) tea.Cmd {
		q := strings.TrimSpace(md.input.Value())
		if q == "" {
			return m.promptHost()
		}

		if !slices.ContainsFunc(m.found, func(c proto.HostCandidate) bool { return c.Name == q }) {
			m.found = append(m.found, proto.HostCandidate{Name: q, From: "typed"})
		}

		return m.addFound(q)
	}}

	build := func(m *Model) []item {
		items := []item{other}

		for _, c := range m.found {
			hint := strings.TrimPrefix(c.Addr+" · "+c.From, " · ")
			if c.Offline {
				hint += ", offline"
			}

			if p := FoundPando(c); p != "" {
				hint += " · " + p
			}

			items = append(items, item{label: c.Name, hint: hint, run: func(m *Model) tea.Cmd { return m.addFound(c.Name) }})
		}

		return items
	}

	md = newPicker(addMachineTitle, build(m))
	md.build = build
	m.modal = md

	return loadFound()
}

// promptHost asks for an ssh destination to add.
func (m *Model) promptHost() tea.Cmd {
	m.modal = newPrompt("Add a machine: its ssh destination", "", func(m *Model, v string) tea.Cmd {
		v = strings.TrimSpace(v)
		if v == "" {
			return nil
		}

		if !slices.ContainsFunc(m.found, func(c proto.HostCandidate) bool { return c.Name == v }) {
			m.found = append(m.found, proto.HostCandidate{Name: v, From: "typed"})
		}

		return m.addHost(v, false)
	})

	return nil
}

// addProjectOn asks for a folder on host to list as a project there: a
// checkout pando would not find by its origin or its place.
func (m *Model) addProjectOn(host string) tea.Cmd {
	m.modal = newPrompt("Add a project on "+host+": its folder there", "~/", func(m *Model, dir string) tea.Cmd {
		dir = strings.TrimSpace(dir)
		if rest, ok := strings.CutPrefix(dir, "~"); ok && m.homeOf(host) != "" {
			dir = m.homeOf(host) + rest
		}

		return func() tea.Msg {
			if err := proto.Call("project.add", map[string]string{"path": proto.OnHost(host, dir)}, nil); err != nil {
				return flashMsg{err.Error(), true}
			}

			return flashMsg{"added " + dir + " on " + host, false}
		}
	})

	return nil
}

// removeHost asks before name leaves hosts.
func (m *Model) removeHost(name string) tea.Cmd {
	m.modal = newDialog("Remove "+name+" from hosts? Its sessions keep running there.",
		item{label: "Remove", run: func(*Model) tea.Cmd {
			remove := func() tea.Msg {
				if err := proto.Call("host.remove", map[string]string{"name": name}, nil); err != nil {
					return flashMsg{err.Error(), true}
				}

				return flashMsg{name + " removed from hosts", false}
			}

			return tea.Sequence(remove, loadFound()) // out of hosts, it can be added again
		}},
		item{label: "Cancel"})

	return nil
}

// updatable reports a host whose pando can be brought up to this one's: one
// refused for its age, or any reached, as a dev build answers the same
// version, older or not.
func updatable(mc machine) bool { return mc.h.Old || mc.host != "" && mc.h.State == "connected" }

// behind are the hosts whose pando is older than what host.update brings.
func (m *Model) behind() []string {
	var names []string

	for _, h := range m.hosts {
		if h.Behind {
			names = append(names, h.Name)
		}
	}

	return names
}

// updateHosts asks before the pando on each of names becomes this one (or its
// newest release) and restarts there: its sessions restart with it. They
// update at once, and one message says how all of them went.
func (m *Model) updateHosts(names ...string) tea.Cmd {
	on := strings.Join(names, ", ")
	m.modal = newDialog("Update pando on "+on+"?",
		item{label: "Update and restart", hint: "the sessions there restart: their programs are stopped and resumed, scrollback is lost", run: func(*Model) tea.Cmd {
			update := func() tea.Msg {
				errs := make([]error, len(names))

				var wg sync.WaitGroup

				for i, name := range names {
					wg.Go(func() {
						errs[i] = proto.Call("host.update", map[string]string{"name": name}, nil)
					})
				}

				wg.Wait()

				if err := errors.Join(errs...); err != nil {
					return flashMsg{"not updated: " + strings.ReplaceAll(err.Error(), "\n", " · "), true}
				}

				return flashMsg{"pando on " + on + " updated, connecting…", false}
			}

			return tea.Batch(flash("updating pando on "+on+"…", false), update)
		}},
		item{label: "Cancel"})

	return nil
}

// shareMic asks before host may use this machine's microphone, or takes it back.
func (m *Model) shareMic(host string) tea.Cmd {
	set := func(mic []string) tea.Cmd { return m.setSettings(map[string]any{"microphone": mic}) }

	if mic := m.st.Settings.Mic; slices.Contains(mic, host) {
		return set(slices.DeleteFunc(slices.Clone(mic), func(name string) bool { return name == host }))
	}

	m.modal = newDialog("Share this machine's microphone with "+host+"?",
		item{label: "Share", hint: "dictation in a session there hears you; any program of yours there can record you and what plays here", run: func(m *Model) tea.Cmd {
			return set(append(slices.Clone(m.st.Settings.Mic), host))
		}},
		item{label: "Cancel"})

	return nil
}

// reconnectHost tries name again now.
func reconnectHost(name string) tea.Cmd {
	return func() tea.Msg {
		if err := proto.Call("host.reconnect", map[string]string{"name": name}, nil); err != nil {
			return flashMsg{err.Error(), true}
		}

		return flashMsg{"connecting to " + name + "…", false}
	}
}

// sessionWorkspace is where New Session on machine host from Machines goes: ws,
// a project or worktree of it, else its busiest project, so never one the
// machine does not show; with none there, the worktree Sessions has selected,
// at the same place there.
func (m *Model) sessionWorkspace(host, ws string) string {
	if ws == "" {
		ms := m.machines()
		if i := slices.IndexFunc(ms, func(mc machine) bool { return mc.host == host }); i >= 0 {
			ws = cmp.Or(append(m.machineProjects(ms[i], m.sessionsByProject()), "")...)
		}
	}

	return cmp.Or(ws, m.workspaceFor(m.ag.selected(m)))
}

// pageWorkspace is sessionWorkspace for the project selected in Machines.
func (m *Model) pageWorkspace(host string) string {
	ws, ok := strings.CutPrefix(m.mp.sel, "p:")
	if !ok {
		ws = ""
	}

	return m.sessionWorkspace(host, ws)
}

// newSessionFromPage is New Session in Machines: in the project
// selected there.
func (m *Model) newSessionFromPage(host string) tea.Cmd {
	ws := m.pageWorkspace(host)
	if ws == "" {
		return flash("select a worktree in Sessions first", true)
	}

	return m.harnessPickerOn(ws, host)
}

// openMachines shows Machines at host, "" for this machine, with the
// keyboard on it.
func (m *Model) openMachines(host string) tea.Cmd {
	m.mp.show(host)

	return m.visitView(viewMachines)
}

// homeOf is host's home directory, "" for this machine's: paths map
// through it, as the daemon's do.
func (m *Model) homeOf(host string) string {
	if host == "" {
		home, _ := os.UserHomeDir()

		return home
	}

	for _, h := range m.hosts {
		if h.Name == host {
			return h.Home
		}
	}

	return ""
}

// movedHome is path p under home from at the same place under home to.
func movedHome(p, from, to string) (string, bool) {
	rest, ok := strings.CutPrefix(p, from)
	if !ok || from == "" || to == "" || rest != "" && rest[0] != '/' {
		return "", false
	}

	return to + rest, true
}

// wsOn is where a new session for worktree ws starts on host: the same
// worktree there, else its project's checkout there; "" when the project is
// not there yet, which project.host makes. note says which.
func (m *Model) wsOn(ws, host string) (path, note string) {
	from, rest := proto.SplitHost(ws)
	if from == host {
		return ws, ""
	}

	where := cmp.Or(host, "this machine")

	if p, ok := movedHome(rest, m.homeOf(from), m.homeOf(host)); ok && m.workspace(proto.OnHost(host, p)) != nil {
		return proto.OnHost(host, p), "on " + where
	}

	w := m.workspace(ws)
	if w == nil {
		return "", "on " + where
	}

	_, proj := proto.SplitHost(w.Project)

	p, ok := movedHome(proj, m.homeOf(from), m.homeOf(host))
	switch {
	case !ok:
		return "", "outside the home directory"
	case m.workspace(proto.OnHost(host, p)) != nil:
		return proto.OnHost(host, p), "in its checkout on " + where + ": " + cmp.Or(w.Branch, "this worktree") + " is not there"
	}

	if from != "" && host != "" {
		return "", "not on " + where + ": make it on this machine first"
	}

	return "", "not on " + where + " yet: pando finds it there by its origin, or makes it" // after the worktree's name in the picker
}

// startOn starts agent in ws's place on host (wsOn), making its project
// there first when it is not.
func (m *Model) startOn(ws, host, agent string, cmd []string) tea.Cmd {
	path, note := m.wsOn(ws, host)
	if path != "" {
		return m.newSession(path, agent, cmd)
	}

	if from, _ := proto.SplitHost(ws); from != "" && host != "" {
		return flash(note, true)
	}

	w := m.workspace(ws)
	if w == nil {
		return flash(ws+" is no worktree", true)
	}

	project := w.Project

	return tea.Batch(flash("looking for "+filepath.Base(project)+" on "+cmp.Or(host, "this machine")+"…", false), func() tea.Msg {
		var p string

		err := proto.Call("project.host", proto.ProjectHostParams{Path: project, Host: host}, &p)

		return madeThereMsg{p, agent, cmd, err}
	})
}

// reached are the machines a new session can start on: this one, "", then
// each host connected.
func (m *Model) reached() []string {
	names := []string{""}

	for _, h := range m.hosts {
		if h.State == "connected" {
			names = append(names, h.Name)
		}
	}

	return names
}

// machinesPage is Machines: a table of the machines
// and how busy each is, then the projects of the one selected. Its rows' keys
// name their machine (host): "m:HOST" its row in the table, "p:PATH" a
// project, "f:HOST" the caption over those folded, "r:HOST" what brings one
// out of reach back, "a:HOST" Add Project; "add" is Add Machine, "update"
// Update pando on all those behind.
type machinesPage struct {
	pageList

	at        string             // the machine whose projects show, which Add Machine and Update pando keep
	unfolded  bool               // the projects with nothing awake list too
	loads     map[string]loadMsg // by host, its last answer; none until the first
	asked     map[string]bool    // the hosts whose answer is on its way
	measuring bool               // the next measureMsg is on its way

	laid  []pgRow // the rows laidW cells wide, until a message may change them (Update)
	laidW int
}

// show selects host's row in the table.
func (mp *machinesPage) show(host string) {
	mp.sel, mp.follow = "m:"+host, true
}

// host is the machine of the row selected, "" for this one.
func (mp *machinesPage) host() string {
	kind, rest, ok := strings.Cut(mp.sel, ":")

	switch {
	case !ok: // Add Machine, Update pando
		return mp.at
	case kind == "p":
		host, _ := proto.SplitHost(rest)

		return host
	}

	return rest
}

// machine is the machine of the row selected, else this one.
func (mp *machinesPage) machine(ms []machine) machine {
	if i := slices.IndexFunc(ms, func(mc machine) bool { return mc.host == mp.host() }); i >= 0 {
		return ms[i]
	}

	return ms[0]
}

// loadEvery is how often the page on screen has the machines measured.
const loadEvery = 5 * time.Second

// loadMsg is host.load's answer for host, measureMsg the time to ask again.
type (
	loadMsg struct {
		host string
		load proto.Load
		err  error
	}
	measureMsg struct{}
)

// measure asks each machine reached how busy it is, while Machines or a host's
// card that says it is on screen. One that has not answered yet is not asked
// again.
func (m *Model) measure() tea.Cmd {
	_, card := m.hostCardAt()
	if m.mp.measuring || !m.shown(viewMachines) && (!card || len(m.st.Settings.HostCard) == 0) {
		return nil
	}

	m.mp.measuring = true
	cmds := []tea.Cmd{tea.Tick(loadEvery, func(time.Time) tea.Msg { return measureMsg{} })}

	for _, mc := range m.machines() {
		if mc.h.State != "connected" || m.mp.asked[mc.host] {
			continue
		}

		if m.mp.asked == nil {
			m.mp.asked = map[string]bool{}
		}

		m.mp.asked[mc.host] = true

		cmds = append(cmds, func() tea.Msg {
			msg := loadMsg{host: mc.host}
			msg.err = proto.Call("host.load", map[string]string{"name": mc.host}, &msg.load)

			return msg
		})
	}

	return tea.Batch(cmds...)
}

// onLoad takes a machine's answer, an error too: its row says why it has no
// meters.
func (mp *machinesPage) onLoad(msg loadMsg) {
	delete(mp.asked, msg.host)

	if mp.loads == nil {
		mp.loads = map[string]loadMsg{}
	}

	mp.loads[msg.host] = msg
}

// unmeasured is why a machine reached has no meters.
func unmeasured(msg loadMsg) string {
	switch {
	case !strings.Contains(msg.err.Error(), "unknown method"):
		return msg.err.Error()
	case msg.host == "":
		return "the pando running is older and cannot measure · pando stop restarts it"
	}

	return "its pando is older and cannot measure · u updates it"
}

// The table's columns that keep their width; the meters of the load share the
// rest.
const (
	mcNameW  = 18
	mcGap    = 3 // after a column of the load
	mcMeterW = 4 // the shortest meter while there is another column to drop
	mcCountW = 25
)

// mcCols are the widths of the table's columns that depend on the page's, 0
// for one it has no room for. A column of the load has a meter, its figure's
// value and a gap.
type mcCols struct {
	name, about, meter, counts int
	value, gap                 [4]int
}

// load is how wide the column of the load's figure i is.
func (c mcCols) load(i int) int { return c.meter + c.value[i] + c.gap[i] }

// machineCols lays the table out in w cells. Without room it drops what a
// machine runs, then has its load in percent, then drops the sessions, and in a
// panel the meters. Where even This Machine would be cut, a name goes on a row
// of its own, over the load.
func machineCols(w int) mcCols {
	c := mcCols{name: mcNameW, about: 26, counts: mcCountW, value: [...]int{4, 4, 14, 14}, gap: [...]int{mcGap, mcGap, mcGap, mcGap}} // "linux/amd64 · v0.20.0", "100%", "1023.9 GB free"

	// fits gives the meters what the rest leaves, and says whether each has least.
	fits := func(least int) bool {
		room := w - len(rowMargin) - mcNameW - c.about - c.counts - 1
		for _, v := range c.value {
			room -= v
		}

		c.meter = room/len(c.value) - mcGap

		return c.meter >= least
	}

	if !fits(mcMeterW) {
		c.about = 0
	}

	if !fits(mcMeterW) {
		c.value = [...]int{4, 4, 4, 4}
	}

	if !fits(0) {
		c.counts = 0
		c.name = min(mcNameW, w-len(rowMargin)-1-len(c.value)*(4+1))

		if c.name < len(thisMachine)+2 {
			c.name = 0
		}

		room := max((w-len(rowMargin)-c.name-1)/len(c.value)-4, 1) // beside a value
		gap := min(mcGap, room)
		c.gap = [...]int{gap, gap, gap, 0} // the row ends with the last
		c.meter = room - gap
	}

	return c
}

// loadFigure is one of the four a machine's load has: value is what it says,
// pct how much of it is used.
type loadFigure struct {
	label string
	pct   float64
	value string
}

func loadFigures(l proto.Load) [4]loadFigure {
	const gb = 1 << 30

	share := func(part, whole uint64) float64 { return float64(part) / float64(max(whole, 1)) * 100 }

	gpu := loadFigure{"GPU", 0, "–"}
	if l.GPU != nil {
		gpu = loadFigure{"GPU", *l.GPU, fmt.Sprintf("%.0f%%", *l.GPU)}
	}

	return [...]loadFigure{
		{"CPU", l.CPU, fmt.Sprintf("%.0f%%", l.CPU)},
		gpu,
		{"Memory", share(l.MemUsed, l.MemTotal), fmt.Sprintf("%.0f / %.0f GB", float64(l.MemUsed)/gb, float64(l.MemTotal)/gb)},
		{"Disk", share(l.DiskTotal-l.DiskFree, l.DiskTotal), fileSize(int64(l.DiskFree)) + " free"},
	}
}

// loadSegs adds to left the columns of how busy a machine is, a meter each for
// its processor, GPU, memory and disk, empty beside a – until it says.
func (c mcCols) loadSegs(left []seg, l proto.Load, measured bool) []seg {
	for i, f := range loadFigures(l) {
		value := f.value

		switch {
		case !measured:
			value = "–"
		case strWidth(value) > c.value[i]:
			value = fmt.Sprintf("%.0f%%", f.pct)
		}

		left = append(left, limitMeter(c.meter, f.pct, nil, plain)...)
		left = append(left, sg(pad(value, c.value[i], true), levelStyle(f.pct, plain)), sg(blank(c.gap[i]), plain))
	}

	return left
}

// machineName is mc's name in w cells, marked when its pando is behind.
func machineName(mc machine, w int) []seg {
	mark := ifElse(mc.h.Behind, " "+icUp.s(), "")
	name := truncate(cmp.Or(mc.host, thisMachine), w-2-strWidth(mark), "…")

	return []seg{sg(name, bold), sg(pad(mark, w-strWidth(name), false), fg(pal.headerAccent))}
}

// machineRow is mc in the table: its name where that has a column, what runs
// there, how busy it is and its sessions ss counted by state, or why it is not
// reached.
func (mp *machinesPage) machineRow(m *Model, mc machine, ss []*proto.Session, c mcCols, w int) pgRow {
	left := append(make([]seg, 0, 25), sg(rowMargin, plain)) // room for all its pieces
	if c.name > 0 {
		left = append(left, machineName(mc, c.name)...)
	}

	older := ifElse(mc.h.Behind, " · an older pando: u updates it", "")

	if mc.h.State != "connected" {
		why := strings.TrimSuffix(mc.h.State+" · "+reason(mc.h), " · ")

		return pgRow{key: "m:" + mc.host, left: append(left, sg(truncate(why, max(w-segsWidth(left)-1, 0), "…"), dim)), tip: why + older}
	}

	system, version := cmp.Or(mc.h.System, "–"), cmp.Or(mc.h.Version, "–")
	left = append(left, sg(pad(system+" · "+version, c.about, false), dim))

	tip := system + " · pando " + version + older
	if mc.h.MicErr != "" {
		tip += " · no microphone: " + mc.h.MicErr
	}

	if msg, answered := mp.loads[mc.host]; msg.err != nil {
		why := unmeasured(msg)
		tip += " · " + why
		room := c.load(0) + c.load(1) + c.load(2) + c.load(3)
		left = append(left, sg(pad(truncate(why, room-c.gap[3], "…"), room, false), dim))
	} else {
		left = c.loadSegs(left, msg.load, answered)
	}

	if c.counts > 0 {
		left = append(left, m.stateCounts(ss)...)
	}

	return pgRow{key: "m:" + mc.host, left: left, tip: tip}
}

// rows are the table of the machines with Add Machine last, then the projects
// of the one selected.
func (mp *machinesPage) rows(m *Model, w int) []pgRow {
	mp.at = mp.host()

	if mp.laid == nil || mp.laidW != w {
		mp.laid, mp.laidW = mp.layRows(m, w), w
	}

	if !slices.Contains(keys(mp.laid), mp.sel) { // its row is gone: it stays on its machine
		mp.sel = "m:" + mp.at
	}

	return mp.laid
}

func (mp *machinesPage) layRows(m *Model, w int) []pgRow {
	by := m.sessionsByProject()
	ms := m.machines()
	c := machineCols(w)

	head := blank(len(rowMargin)+c.name+c.about) + pad("CPU", c.load(0), false) + pad("GPU", c.load(1), false) +
		pad(ifElse(c.load(2) > len("Memory"), "Memory", "Mem"), c.load(2), false) + pad("Disk", c.load(3), false)
	if c.counts > 0 {
		head += "  Sessions"
	}

	rows := []pgRow{
		{left: []seg{sg(head, dim)}},
		{left: []seg{sg(" "+strings.Repeat(frameLine, max(w-2, 0)), fg(pal.panelBorder))}},
	}

	for _, mc := range ms {
		var ss []*proto.Session
		for _, p := range m.machineProjects(mc, by) {
			ss = append(ss, by[p]...)
		}

		row := mp.machineRow(m, mc, ss, c, w)
		if c.name == 0 {
			name := append([]seg{sg(rowMargin, plain)}, machineName(mc, w-len(rowMargin))...)
			rows = append(rows, pgRow{key: row.key, left: name, tip: row.tip})
		}

		rows = append(rows, row)
	}

	rows = append(rows, pgRow{key: "add", left: []seg{sg(rowMargin+"+ Add Machine…", dim)}, act: (*Model).addMachine})

	if names := m.behind(); len(names) > 0 {
		rows = append(rows, pgRow{
			key:  "update",
			left: []seg{sg(rowMargin+icUp.s()+" Update pando on "+ifElse(len(names) == 1, names[0], plural(len(names), "machine"))+"…", fg(pal.headerAccent))},
			tip:  "with an older pando: " + strings.Join(names, ", "),
			act:  func(m *Model) tea.Cmd { return m.updateHosts(names...) },
		})
	}

	rows = append(rows, pgRow{})

	return append(rows, mp.projectRows(m, mp.machine(ms), by, w)...)
}

// projectRows are mc's projects under a heading: those with a session awake,
// then a caption that counts the rest and unfolds them.
func (mp *machinesPage) projectRows(m *Model, mc machine, by map[string][]*proto.Session, w int) []pgRow {
	head := truncate(" Projects on "+cmp.Or(mc.host, thisMachine), max(w-2, 0), "…") + " "
	rows := []pgRow{{left: []seg{sg(head, dim), sg(strings.Repeat(frameLine, max(w-strWidth(head)-1, 0)), fg(pal.panelBorder))}}}

	action := func(key, label string, act func(*Model) tea.Cmd) {
		rows = append(rows, pgRow{key: key + mc.host, left: []seg{sg(rowMargin+label, plain)}, act: act})
	}

	switch {
	case mc.h.Old:
		action("r:", "Update pando…", func(m *Model) tea.Cmd { return m.updateHosts(mc.host) })
	case mc.h.State != "connected":
		action("r:", "Reconnect", func(*Model) tea.Cmd { return reconnectHost(mc.host) })
	}

	projects := m.machineProjects(mc, by)
	if len(projects) == 0 && mc.host != "" && mc.h.State == "connected" {
		action("a:", "+ Add Project…", func(m *Model) tea.Cmd { return m.addProjectOn(mc.host) })
	}

	var folded []pgRow

	for _, p := range projects {
		row := m.projectRow(p, by[p], w)

		if slices.ContainsFunc(by[p], func(s *proto.Session) bool { return !dozing(s) }) {
			rows = append(rows, row)
		} else {
			folded = append(folded, row)
		}
	}

	if len(folded) == 0 {
		return rows
	}

	rows = append(rows, pgRow{
		key:  "f:" + mc.host,
		left: []seg{sg(rowMargin+plural(len(folded), "more project"), dim)},
		act: func(*Model) tea.Cmd {
			mp.unfolded = !mp.unfolded

			return nil
		},
	})

	if mp.unfolded {
		rows = append(rows, folded...)
	}

	return rows
}

// projectRow is project path with its sessions ss counted by state beside its
// name, then the directory it is in when there is room.
func (m *Model) projectRow(path string, ss []*proto.Session, w int) pgRow {
	host, rest := proto.SplitHost(path)

	dir := filepath.Dir(rest)
	if home := m.homeOf(host); home != "" && (dir == home || strings.HasPrefix(dir, home+"/")) {
		dir = "~" + strings.TrimPrefix(dir, home)
	}

	nameW := max(min(w-len(rowMargin)-mcCountW, 28), 3)
	name := truncate(filepath.Base(rest), nameW-2, "…")
	left := []seg{sg(rowMargin+pad(name, nameW, false), ifElse(len(ss) > 0, plain, dim))}
	left = append(left, m.stateCounts(ss)...)

	if room := w - segsWidth(left) - mcGap - 1; room > 8 {
		left = append(left, sg(blank(mcGap)+truncate(dir, room, "…"), dim))
	}

	return pgRow{
		key:  "p:" + path,
		left: left,
		act: func(m *Model) tea.Cmd {
			m.focus = onMain

			if path == m.ws { // there already, under a tab of the page's
				m.preview = m.preview && m.sess == ""
				return m.fetchScreen()
			}

			return tea.Batch(m.switchWorkspace(path), m.refreshGit(), m.fetchScreen())
		},
	}
}

// stateCounts are how many of ss wait on the user, work, idle and sleep, a
// column each; the first with the symbol of the one that waits hardest.
func (m *Model) stateCounts(ss []*proto.Session) []seg {
	cols := [...]struct {
		n int
		s *proto.Session // whose symbol the column has
	}{{}, {}, {s: &proto.Session{}}, {s: &proto.Session{Status: "asleep"}}}

	for _, s := range ss {
		i := 2

		switch {
		case dozing(s):
			i = 3
		case waitRank(s) < 0:
			i = 0
		case s.Status == "running":
			i = 1
		}

		if i < 2 && (cols[i].n == 0 || waitRank(s) < waitRank(cols[i].s)) {
			cols[i].s = s
		}

		cols[i].n++
	}

	out := make([]seg, 0, len(cols)+1)

	for i := range cols {
		c := &cols[i]
		if c.n == 0 {
			out = append(out, sg(blank(6), plain))
			continue
		}

		g, tone := m.stateGlyph(*c.s)

		st := fg(tone)
		if i == 2 {
			st = plain
		}

		out = append(out, sg("  "+g+pad(strconv.Itoa(c.n), 2, false), st))
	}

	return append(out, sg(" ", plain))
}

// machineProjects are mc's projects, the busy ones first.
func (m *Model) machineProjects(mc machine, by map[string][]*proto.Session) []string {
	var projects []string

	if mc.host == "" {
		projects = slices.Clone(m.st.Projects)
	}

	for _, ws := range m.wss {
		if h, _ := proto.SplitHost(ws.Project); h == mc.host && mc.host != "" && !slices.Contains(projects, ws.Project) {
			projects = append(projects, ws.Project)
		}
	}

	slices.SortStableFunc(projects, func(a, b string) int { return len(by[b]) - len(by[a]) })

	return projects
}

// sessionsByProject are the sessions as Sessions lists them, by the project
// of their worktree, in one pass.
func (m *Model) sessionsByProject() map[string][]*proto.Session {
	project := make(map[string]string, len(m.wss))
	for _, w := range m.wss {
		project[w.Path] = w.Project
	}

	by := map[string][]*proto.Session{}

	for _, s := range sorted(m.mainSessions()) {
		if p, ok := project[s.Workspace]; ok {
			by[p] = append(by[p], s)
		}
	}

	return by
}

// moreItems are what the page's menu offers for mc, those that apply now.
func (m *Model) moreItems(mc machine) []item {
	host, sel := mc.host, m.mp.sel
	shared := slices.Contains(m.st.Settings.Mic, host)
	linux := func(system string) bool { return strings.HasPrefix(system, "linux") } // the microphone goes between two of them

	all := []struct {
		item
		on bool
	}{
		{item{label: "New Session…", hint: "n", run: func(m *Model) tea.Cmd {
			if m.mp.sel != sel { // its project left under the menu: not in another
				return flash("the project selected is gone", true)
			}

			return m.newSessionFromPage(host)
		}}, mc.h.State == "connected"},
		{item{label: "Add Project…", run: func(m *Model) tea.Cmd { return m.addProjectOn(host) }}, host != "" && mc.h.State == "connected"},
		{item{label: "Update pando", hint: "u", run: func(m *Model) tea.Cmd { return m.updateHosts(host) }}, updatable(mc)},
		{item{label: ifElse(shared, "Stop Sharing Microphone", "Share Microphone…"), run: func(m *Model) tea.Cmd { return m.shareMic(host) }}, shared || host != "" && linux(mc.h.System) && linux(runtime.GOOS)},
		{item{label: "Reconnect", hint: "r", run: func(*Model) tea.Cmd { return reconnectHost(host) }}, host != ""},
		{item{label: "Remove…", hint: "del", run: func(m *Model) tea.Cmd { return m.removeHost(host) }}, host != ""},
	}

	var out []item

	for _, a := range all {
		if a.on {
			out = append(out, a.item)
		}
	}

	return out
}

// more opens the menu of the machine selected at cell x, y of the page.
func (mp *machinesPage) more(m *Model, x, y int) tea.Cmd {
	mc := mp.machine(m.machines())
	if items := m.moreItems(mc); len(items) > 0 {
		if ws := m.pageWorkspace(mc.host); ws != "" {
			beside(items, "New Session…", func(m *Model) *modal { return m.harnessTitled(ws, mc.host) })
		}

		m.modal = newMenu("", m.viewRect(viewMachines).x+x, m.bodyTop(viewMachines)+y, items...)
	}

	return nil
}

// rowMargin is left of the page's rows, under what its headings start with.
const rowMargin = "   "

func (mp *machinesPage) body(m *Model, w, h int) []string {
	return mp.draw(m, mp.rows(m, w), w, w, h)
}

func (mp *machinesPage) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	rows := mp.rows(m, m.viewRect(viewMachines).w)
	if mp.step(rows, k.String()) {
		return nil
	}

	ms := m.machines()
	mc := mp.machine(ms)
	at := slices.IndexFunc(ms, func(x machine) bool { return x.host == mc.host })

	switch k.String() {
	case "left", "h":
		mp.show(ms[(at-1+len(ms))%len(ms)].host)
	case "right", "l":
		mp.show(ms[(at+1)%len(ms)].host)
	case "m", ".":
		y := 0 // under the last of its rows

		for _, h := range mp.hits {
			if h.key == mp.sel {
				y = h.y + 1
			}
		}

		return mp.more(m, len(rowMargin), y)

	case "enter", "space":
		if strings.HasPrefix(mp.sel, "m:") { // on to what is under the table
			ks := keys(rows)
			table := max(slices.Index(ks, "add"), slices.Index(ks, "update")) // its last row
			mp.sel, mp.follow = ks[min(table+1, len(ks)-1)], true

			return nil
		}

		return mp.act(m, rows)

	case "a":
		return m.addMachine()
	case "n":
		if mc.h.State == "connected" {
			return m.newSessionFromPage(mc.host)
		}

	case "u":
		if updatable(mc) {
			return m.updateHosts(mc.host)
		}

	case "r", "ctrl+r":
		if mc.host != "" {
			return reconnectHost(mc.host)
		}

		return tea.Batch(loadHosts(), loadFound())

	case "delete", "x":
		if mc.host != "" {
			return m.removeHost(mc.host)
		}
	}

	return nil
}

// mouse is a click on a row, which selects a machine and does the ⏎ of any
// other; a right click opens the menu of its machine.
func (mp *machinesPage) mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd {
	c, menu := msg.(tea.MouseClickMsg)
	if menu = menu && c.Button == tea.MouseRight; menu {
		c.Button = tea.MouseLeft
		msg = c
	}

	_, onRow := mp.press(msg, x, y)

	switch {
	case menu:
		return mp.more(m, x, y)
	case onRow:
		return mp.act(m, mp.rows(m, m.viewRect(viewMachines).w))
	}

	return nil
}
