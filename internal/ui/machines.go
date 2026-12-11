package ui

import (
	"cmp"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// pvMachines is the Machines page: a tab of its own in the main area, as
// Settings is, with every machine, what runs on it, and those that can be
// added.
const pvMachines = "machines"

// machine is this one or a host, as the Machines tab and page list it.
type machine struct {
	host string // "" for this machine
	h    proto.Host
	ss   []proto.Session
}

// machines are this machine, then the hosts in their order, each with the
// sessions that run on it.
func (m *Model) machines() []machine {
	here, _ := os.Hostname()
	out := []machine{{h: proto.Host{Name: here, State: "connected", System: runtime.GOOS + "/" + runtime.GOARCH, Version: m.upd.Current}}}

	for _, h := range m.hosts {
		out = append(out, machine{host: h.Name, h: h})
	}

	for _, s := range m.listedSessions() {
		host, _ := proto.SplitHost(s.ID)
		if i := slices.IndexFunc(out, func(mc machine) bool { return mc.host == host }); i >= 0 {
			out[i].ss = append(out[i].ss, s)
		}
	}

	return out
}

// hasMachines reports hosts to show: Sessions' header has the Machines tab then.
func (m *Model) hasMachines() bool { return len(m.st.Settings.Hosts) > 0 }

// machineName is mc's name as Sessions' heading has it: a host's after the
// remote glyph in its color, greyed while it is not reached.
func (m *Model) machineName(mc machine) seg {
	if mc.host == "" {
		return sg(thisMachine, plain.Bold(true))
	}

	st := fg(m.hostColor(mc.host)).Bold(true)
	if mc.h.State != "connected" {
		st = fg(pal.ignored).Bold(true)
	}

	return sg(icRemote.s()+" "+mc.host, st)
}

// machineGlyph is mc's state: its sessions' as a heading's, × while it is
// not reached.
func (m *Model) machineGlyph(mc machine) seg {
	switch mc.h.State {
	case "unreachable":
		return sg("× ", fg(pal.deleted))
	case "connecting":
		return sg("… ", dim)
	}

	g, c := groupGlyph(mc.ss)

	return sg(m.spin(g, mc.ss...), fg(c))
}

// machineState is mc's sessions, how many run, or why there are none to see.
func machineState(mc machine) seg {
	if mc.h.State != "connected" {
		return sg(mc.h.State, ifElse(mc.h.State == "unreachable", fg(pal.deleted), dim))
	}

	running := 0

	for _, s := range mc.ss {
		if s.Status == "running" {
			running++
		}
	}

	if running > 0 {
		return sg(fmt.Sprintf("%s · %d running", plural(len(mc.ss), "session"), running), dim)
	}

	return sg(plural(len(mc.ss), "session"), dim)
}

// reason is why h is not reached, without what its row says already: ssh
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
	m.adding[name] = ifElse(install, "installing…", "checking…")

	return func() tea.Msg {
		err := proto.Call("host.add", proto.HostAddParams{Name: name, Install: install}, nil)

		return addedMsg{name, install, err}
	}
}

// onAdded marks how adding a machine went: a machine with no pando offers
// Install and Add next.
func (m *Model) onAdded(msg addedMsg) tea.Cmd {
	switch {
	case msg.err == nil:
		delete(m.adding, msg.name)
		m.found = slices.DeleteFunc(m.found, func(c proto.HostCandidate) bool { return c.Name == msg.name })

		if m.pv.mach != nil && m.pv.mach.sel == "c:"+msg.name { // the page follows it up into the table
			m.pv.mach.sel = "m:" + msg.name
		}

		return tea.Batch(flash(msg.name+" added", false), loadHosts())

	case !msg.install && strings.Contains(msg.err.Error(), proto.NoPando):
		m.adding[msg.name] = proto.NoPando

		return nil
	}

	m.adding[msg.name] = msg.err.Error()

	return nil
}

// installHost asks before copying this pando to name.
func (m *Model) installHost(name string) tea.Cmd {
	m.modal = newDialog("Copy this pando to "+name+":~/.local/bin and add "+name+"?",
		item{label: "Install and Add", run: func(m *Model) tea.Cmd { return m.addHost(name, true) }},
		item{label: "Cancel"})

	return nil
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

// reconnectHost tries name again now.
func reconnectHost(name string) tea.Cmd {
	return func() tea.Msg {
		if err := proto.Call("host.reconnect", map[string]string{"name": name}, nil); err != nil {
			return flashMsg{err.Error(), true}
		}

		return flashMsg{"connecting to " + name + "…", false}
	}
}

// newSessionOn asks what a new session runs on host, in the worktree
// Sessions has selected, at the same place there.
func (m *Model) newSessionOn(host string) tea.Cmd {
	ws := m.workspaceFor(m.ag.selected(m))
	if ws == "" {
		return flash("select a worktree in Sessions first", true)
	}

	return m.harnessPickerOn(ws, host)
}

// newSessionFromPage is New Session on the Machines page: in the project
// selected there, else as newSessionOn.
func (m *Model) newSessionFromPage(host string) tea.Cmd {
	if path, ok := strings.CutPrefix(m.pv.mach.sel, "p:"); ok {
		return m.harnessPickerOn(path, host)
	}

	return m.newSessionOn(host)
}

// openMachines shows the Machines tab with the keyboard on host's row, ""
// for this machine's.
func (m *Model) openMachines(host string) tea.Cmd {
	m.modal = nil

	var cmd tea.Cmd

	if i := slices.IndexFunc(m.editors, func(e preview) bool { return e.kind == pvMachines }); i >= 0 {
		if i != m.edIdx || m.pv.kind != pvMachines {
			cmd = m.showEditor(i)
		}
	} else {
		cmd = m.setPreview(preview{kind: pvMachines, name: "Machines", mach: &machinesPage{}})
	}

	m.focus = onMain
	if m.pv.mach != nil {
		m.pv.mach.sel = "m:" + host
	}

	return tea.Batch(cmd, loadFound())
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

	return "", "not on " + where + " yet: pando makes it there" // after the worktree's name in the picker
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

	return tea.Batch(flash("making "+filepath.Base(project)+" on "+cmp.Or(host, "this machine")+"…", false), func() tea.Msg {
		var p string

		err := proto.Call("project.host", proto.ProjectHostParams{Path: project, Host: host}, &p)

		return madeThereMsg{p, agent, cmd, err}
	})
}

// machineTabs are the machines a new session can start on, as a picker's
// tabs: this one, then each host reached.
func (m *Model) machineTabs() (tabs, hosts []string) {
	tabs, hosts = []string{thisMachine}, []string{""}

	for _, h := range m.hosts {
		if h.State == "connected" {
			tabs, hosts = append(tabs, icRemote.s()+" "+h.Name), append(hosts, h.Name)
		}
	}

	return tabs, hosts
}

// mcKind is what a row of the Machines tab is.
type mcKind int

const (
	mcMachine mcKind = iota
	mcReason         // why the machine above is not reached
	mcGap
	mcAdd   // + Add Machine…
	mcFound // the machines that can be added, by name
)

type mcRow struct {
	kind mcKind
	mc   machine
	text string
}

func (r mcRow) inert() bool { return r.kind == mcReason || r.kind == mcGap }

// machinesView is the Machines tab of Sessions' header: each machine's
// state at a glance, the page (pvMachines) a ⏎ away.
type machinesView struct{ l list }

func (v *machinesView) rows(m *Model) []mcRow {
	var out []mcRow

	for _, mc := range m.machines() {
		out = append(out, mcRow{kind: mcMachine, mc: mc})
		if mc.h.State == "unreachable" && mc.h.Error != "" {
			out = append(out, mcRow{kind: mcReason, mc: mc, text: reason(mc.h)})
		}
	}

	out = append(out, mcRow{kind: mcGap}, mcRow{kind: mcAdd})

	var names []string
	for _, c := range m.found {
		names = append(names, c.Name)
	}

	if len(names) > 0 {
		out = append(out, mcRow{kind: mcFound, text: strings.Join(names, " · ") + " can be added"})
	}

	return out
}

func (v *machinesView) selected(m *Model) *mcRow {
	if rows := v.rows(m); v.l.sel >= 0 && v.l.sel < len(rows) && !rows[v.l.sel].inert() {
		return &rows[v.l.sel]
	}

	return nil
}

func (v *machinesView) lines(m *Model, w, h int) []string {
	rows := v.rows(m)
	hover := m.hoverRow(viewMachines)

	if v.l.sel < 0 || v.l.sel >= len(rows) || rows[v.l.sel].inert() {
		v.move(m, 1, len(rows), h)
	}

	return v.l.render(w, h, len(rows), func(i, rw int) string {
		r := rows[i]
		bg, name := m.rowColors(viewMachines, i == v.l.sel, i == v.l.top+hover && !r.inert())

		// A cell of air at either edge, as Customizations' rows have.
		switch r.kind {
		case mcGap:
			return blank(rw)
		case mcReason:
			return row(rw, nil, []seg{sg("   "+ansi.Truncate(r.text, max(rw-5, 1), "…"), dim)})
		case mcAdd:
			return row(rw, bg, []seg{sg(" + Add Machine…", ifElse(bg == nil, fg(pal.highlightFg), name))})
		case mcFound:
			return row(rw, bg, []seg{sg("   "+ansi.Truncate(r.text, max(rw-5, 1), "…"), dim)})
		case mcMachine:
		}

		mark := m.machineName(r.mc)
		if bg != nil {
			mark.st = name.Bold(true)
		}

		state := machineState(r.mc)
		state.s += " "

		return row(rw, bg, []seg{sg(" ", plain), m.machineGlyph(r.mc), mark}, state)
	})
}

func (v *machinesView) move(m *Model, d, n, h int) {
	v.l.move(d, n, h)

	rows, s := v.rows(m), min(max(d, -1), 1)
	for range n {
		if v.l.sel < 0 || v.l.sel >= len(rows) || !rows[v.l.sel].inert() {
			return
		}

		if v.l.sel+s < 0 || v.l.sel+s >= n {
			s = -s
		}

		v.l.move(s, n, h)
	}
}

// open is ⏎ on r: the page on its machine, or on those that can be added.
func (v *machinesView) open(m *Model, r *mcRow) tea.Cmd {
	if r == nil {
		return nil
	}

	if r.kind == mcMachine {
		return m.openMachines(r.mc.host)
	}

	cmd := m.openMachines("")
	m.pv.mach.sel = m.pv.mach.addKey(m)

	return cmd
}

func (v *machinesView) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	h, n := m.bodyH(viewMachines), len(v.rows(m))
	r := v.selected(m)

	switch k.String() {
	case "up", "k":
		v.move(m, -1, n, h)
	case "down", "j":
		v.move(m, 1, n, h)
	case "g", "home":
		v.move(m, -n, n, h)
	case "G", "end":
		v.move(m, n, n, h)
	case "enter", "space":
		return v.open(m, r)
	case "a":
		return v.open(m, &mcRow{kind: mcAdd})
	case "r", "ctrl+r":
		if r != nil && r.kind == mcMachine && r.mc.host != "" {
			return reconnectHost(r.mc.host)
		}

		return tea.Batch(loadHosts(), loadFound())

	case "n":
		if r != nil && r.kind == mcMachine && r.mc.h.State == "connected" {
			return m.newSessionOn(r.mc.host)
		}

	case "delete", "x":
		if r != nil && r.kind == mcMachine && r.mc.host != "" {
			return m.removeHost(r.mc.host)
		}

	case "m":
		return m.menuOf(v.items(m), 0, h/2)
	}

	return nil
}

func (v *machinesView) items(m *Model) []item {
	var items []item

	if r := v.selected(m); r != nil && r.kind == mcMachine {
		host := r.mc.host

		items = append(items, item{label: "Machine Details", hint: "⏎", run: func(m *Model) tea.Cmd { return m.openMachines(host) }})
		if r.mc.h.State == "connected" {
			items = append(items, item{label: "New Session…", hint: "n", run: func(m *Model) tea.Cmd { return m.newSessionOn(host) }})
		}

		if host != "" {
			items = append(items,
				item{label: "Reconnect", hint: "r", run: func(*Model) tea.Cmd { return reconnectHost(host) }},
				item{label: "Remove " + host + "…", hint: "del", run: func(m *Model) tea.Cmd { return m.removeHost(host) }})
		}

		items = append(items, separator())
	}

	return append(items, item{label: "Add Machine…", hint: "a", run: func(m *Model) tea.Cmd { return v.open(m, &mcRow{kind: mcAdd}) }})
}

func (v *machinesView) mouse(m *Model, msg tea.MouseMsg, _, y int) tea.Cmd {
	mo, rows := msg.Mouse(), v.rows(m)

	switch msg.(type) {
	case tea.MouseWheelMsg:
		v.l.wheel(wheelDelta(mo), len(rows), m.bodyH(viewMachines))
	case tea.MouseClickMsg:
		i := v.l.at(y, len(rows))
		if i < 0 || rows[i].inert() {
			return nil
		}

		v.l.sel = i

		switch {
		case mo.Button == tea.MouseRight:
			return m.menuOf(v.items(m), mo.X, mo.Y)
		case mo.Button == tea.MouseLeft && rows[i].kind != mcMachine:
			return v.open(m, &rows[i])
		}
	}

	return nil
}

// machinesPage is the Machines tab in the main area: the machines in a
// table, the selected one's projects and buttons under it, then the
// machines that can be added. sel is the selected row's key, which a list
// that changes under it keeps: "m:HOST", "p:PATH", "c:NAME" or "other".
type machinesPage struct {
	sel  string
	top  int
	hits []pageHit // what a click on the body as last drawn does
}

// pageHit is a click target of the page: cells x0 to x1 of body row y.
type pageHit struct {
	y, x0, x1 int
	key       string               // the row it selects, "" for none
	run       func(*Model) tea.Cmd // what it does, nil for nothing more
}

// pgRow is a body row of the page; key is set on a row the keyboard stops at.
type pgRow struct {
	key         string
	left, right []seg
	hits        []pageHit // x ranges and actions; y is filled when drawn
	act         func(*Model) tea.Cmd
}

const (
	pgNameW   = 18
	pgSystemW = 14
	pgPandoW  = 10
)

// addKey is the key of the first row that adds a machine.
func (mp *machinesPage) addKey(m *Model) string {
	if len(m.found) > 0 {
		return "c:" + m.found[0].Name
	}

	return "other"
}

// machine is the machine whose details the page shows: the one selected,
// else the one whose project is, else this one.
func (mp *machinesPage) machine(ms []machine) machine {
	host := ""

	switch {
	case strings.HasPrefix(mp.sel, "m:"):
		host = strings.TrimPrefix(mp.sel, "m:")
	case strings.HasPrefix(mp.sel, "p:"):
		host, _ = proto.SplitHost(strings.TrimPrefix(mp.sel, "p:"))
	}

	if i := slices.IndexFunc(ms, func(mc machine) bool { return mc.host == host }); i >= 0 {
		return ms[i]
	}

	return ms[0]
}

func (mp *machinesPage) rows(m *Model, w int) []pgRow {
	ms := m.machines()
	head := []seg{sg(" ", plain), sg("Machines", bold)}
	add := " + Add Machine… "
	rows := []pgRow{
		{left: head, right: []seg{sg(add, fg(pal.highlightFg)), sg(" ", plain)}, hits: []pageHit{{x0: w - 1 - ansi.StringWidth(add), x1: w - 1, run: func(m *Model) tea.Cmd { m.pv.mach.sel = m.pv.mach.addKey(m); return nil }}}},
		{},
		{left: []seg{sg("   "+pad("MACHINE", pgNameW, false)+pad("SYSTEM", pgSystemW, false)+pad("PANDO", pgPandoW, false)+"SESSIONS", dim.Bold(true))}},
	}

	for _, mc := range ms {
		name := m.machineName(mc)
		name.s = pad(ansi.Truncate(name.s, pgNameW-1, "…"), pgNameW, false)
		host := mc.host

		rows = append(rows, pgRow{
			key:  "m:" + host,
			left: []seg{sg(" ", plain), m.machineGlyph(mc), name, sg(pad(cmp.Or(mc.h.System, "–"), pgSystemW, false), plain), sg(pad(cmp.Or(mc.h.Version, "–"), pgPandoW, false), plain), machineState(mc)},
			act: func(m *Model) tea.Cmd {
				if mc.h.State != "connected" {
					return reconnectHost(host)
				}

				return m.newSessionOn(host)
			},
		})

		if mc.h.State == "unreachable" && mc.h.Error != "" {
			rows = append(rows, pgRow{left: []seg{sg(blank(3+pgNameW)+ansi.Truncate(reason(mc.h), max(w-pgNameW-5, 1), "…"), dim)}})
		}
	}

	rows = append(rows, pgRow{left: []seg{sg(" ", plain), sg(strings.Repeat("─", max(w-2, 0)), fg(pal.inputBorder))}})
	rows = append(rows, mp.details(m, mp.machine(ms), w)...)
	rows = append(rows, pgRow{left: []seg{sg(" ", plain), sg(strings.Repeat("─", max(w-2, 0)), fg(pal.inputBorder))}})

	from := "Tailscale · ~/.ssh/config"
	if m.found == nil {
		from = "looking…"
	}

	rows = append(rows, pgRow{left: []seg{sg(" ", plain), sg("Can be added", bold)}, right: []seg{sg(from+" ", dim)}})

	for _, c := range m.found {
		rows = append(rows, mp.candidate(m, c))
	}

	return append(rows, pgRow{key: "other", left: []seg{sg("   + Other ssh destination…", dim)}, act: (*Model).promptHost})
}

// details are machine mc's rows under the table: its name and where it is,
// its projects, and its buttons.
func (mp *machinesPage) details(m *Model, mc machine, w int) []pgRow {
	meta := mc.h.State
	switch {
	case mc.host == "":
		meta = mc.h.Name + " · " + m.homeOf("")
	case mc.h.State == "connected":
		meta = "connected · " + mc.h.Home
	}

	name := m.machineName(mc)
	rows := []pgRow{{left: []seg{sg(" ", plain), name, sg("  "+meta, dim)}}}

	var projects []string

	if mc.host == "" {
		projects = slices.Clone(m.st.Projects)
	}

	for _, ws := range m.wss {
		if h, _ := proto.SplitHost(ws.Project); h == mc.host && mc.host != "" && !slices.Contains(projects, ws.Project) {
			projects = append(projects, ws.Project)
		}
	}

	for i, p := range projects {
		path := p
		_, rest := proto.SplitHost(p)

		short := rest
		if home := m.homeOf(mc.host); home != "" && strings.HasPrefix(rest, home+"/") {
			short = "~" + strings.TrimPrefix(rest, home)
		}

		label := ifElse(i == 0, "   Projects  ", blank(13))
		rows = append(rows, pgRow{
			key:   "p:" + path,
			left:  []seg{sg(label, dim), sg(pad(ansi.Truncate(filepath.Base(rest), 16, "…"), 18, false), plain.Bold(true)), sg(ansi.Truncate(short, max(w-3-13-18-12, 10), "…"), plain)},
			right: []seg{sg(plural(m.projectSessions(path), "session")+" ", dim)},
			act:   func(m *Model) tea.Cmd { return m.switchWorkspace(path) },
		})
	}

	if len(projects) == 0 && mc.h.State == "connected" {
		rows = append(rows, pgRow{left: []seg{sg("   Projects  ", dim), sg("none yet: a session moved or started there makes one", dim)}})
	}

	host := mc.host
	btns := []struct {
		label string
		run   func(*Model) tea.Cmd
		on    bool
	}{
		{"New Session  n", func(m *Model) tea.Cmd { return m.newSessionFromPage(host) }, mc.h.State == "connected"},
		{"Reconnect  r", func(*Model) tea.Cmd { return reconnectHost(host) }, host != ""},
		{"Remove…  del", func(m *Model) tea.Cmd { return m.removeHost(host) }, host != ""},
	}

	b := pgRow{left: []seg{sg("   ", plain)}}
	x := 3

	for _, bt := range btns {
		if !bt.on {
			continue
		}

		label := " " + bt.label + " "
		b.left = append(b.left, sgOwn(label, buttonStyle()), sg("  ", plain))
		b.hits = append(b.hits, pageHit{x0: x, x1: x + ansi.StringWidth(label), run: bt.run})
		x += ansi.StringWidth(label) + 2
	}

	return append(rows, pgRow{}, b)
}

// candidate is the row of a machine that can be added, its button saying
// what ⏎ does: Add, or Install and Add once its lack of pando is known.
func (mp *machinesPage) candidate(m *Model, c proto.HostCandidate) pgRow {
	name := c.Name

	from := c.From
	if c.Offline {
		from += ", offline"
	}

	label, run := " Add ", func(m *Model) tea.Cmd { return m.addHost(name, false) }

	// What became of an add stands where the source was, the button alone on
	// the right, so neither cuts the other.
	note := sg(from, dim)

	switch state := m.adding[name]; {
	case state == proto.NoPando:
		label, run = " Install and Add ", func(m *Model) tea.Cmd { return m.installHost(name) }
		note = sg("no pando", fg(pal.attention))

	case strings.HasSuffix(state, "…"):
		label, run = "", nil
		note = sg(state, dim)

	case state != "":
		note = sg(state, fg(pal.deleted))
	}

	var right []seg
	if label != "" {
		right = []seg{sgOwn(label, buttonStyle()), sg(" ", plain)}
	}

	st := plain
	if c.Offline {
		st = fg(pal.ignored)
	}

	// The address column as wide as the longest address, so where it came
	// from keeps its words on a narrow page.
	addrW := 0
	for _, f := range m.found {
		addrW = max(addrW, min(ansi.StringWidth(f.Addr), 24))
	}

	r := pgRow{
		key:   "c:" + name,
		left:  []seg{sg("   "+pad(ansi.Truncate(name, pgNameW-1, "…"), pgNameW, false), st), sg(pad(ansi.Truncate(c.Addr, addrW, "…"), addrW+2, false), st), note},
		right: right,
		act:   run,
	}

	if run != nil {
		r.hits = []pageHit{{x0: -ansi.StringWidth(label) - 1, x1: -1, run: run}} // from the right edge
	}

	return r
}

// buttonStyle is a button's: the accent plate the Settings' controls lack,
// as a dialog's primary button.
func buttonStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(pal.buttonFg).Background(pal.buttonBg)
}

// projectSessions counts the sessions in project's worktrees.
func (m *Model) projectSessions(project string) int {
	n := 0

	for _, w := range m.wss {
		if w.Project == project {
			n += m.sessionCount(w.Path)
		}
	}

	return n
}

// keys are the keys of the rows the keyboard stops at, in order.
func keys(rows []pgRow) []string {
	var out []string

	for _, r := range rows {
		if r.key != "" {
			out = append(out, r.key)
		}
	}

	return out
}

// hover is the tab's cell under the mouse; ok is false while it is
// elsewhere, or a modal is over it.
func (mp *machinesPage) hover(m *Model) (x, y int, ok bool) {
	x, y = m.mouseX-m.mainX(), m.mouseY-m.mainY()-m.headH()-m.stripH()

	return x, y, m.modal == nil && m.pv.kind == pvMachines && x >= 0 && x < m.mainW() && y >= 0 && y < m.pvH()
}

func (mp *machinesPage) body(m *Model, w, h int) []string {
	rows := mp.rows(m, w)
	ks := keys(rows)

	if !slices.Contains(ks, mp.sel) && len(ks) > 0 {
		mp.sel = ks[min(1, len(ks)-1)] // this machine's row: the page's first is the header's
		if strings.HasPrefix(mp.sel, "m:") || len(ks) == 1 {
			mp.sel = ks[0]
		}
	}

	at := slices.IndexFunc(rows, func(r pgRow) bool { return r.key == mp.sel })
	if at >= 0 {
		mp.top = max(min(mp.top, at), at-h+1)
	}

	mp.top = max(min(mp.top, len(rows)-h), 0)

	_, hy, in := mp.hover(m)
	out := make([]string, 0, h)
	mp.hits = mp.hits[:0]

	for k := mp.top; k < len(rows) && len(out) < h; k++ {
		r, y := rows[k], len(out)

		var bg color.Color

		switch {
		case r.key != "" && r.key == mp.sel && m.focus == onMain:
			bg = pal.selBg
		case r.key != "" && in && hy == y:
			bg = pal.hoverBg
		}

		out = append(out, row(w, bg, r.left, r.right...))

		if r.key != "" {
			mp.hits = append(mp.hits, pageHit{y: y, x0: 0, x1: w, key: r.key})
		}

		for _, h := range r.hits {
			if h.x0 < 0 { // from the right edge
				h.x0, h.x1 = w+h.x0, w+h.x1
			}

			h.y, h.key = y, r.key
			mp.hits = append(mp.hits, h)
		}
	}

	for len(out) < h {
		out = append(out, blank(w))
	}

	return out
}

// act runs the selected row's ⏎.
func (mp *machinesPage) act(m *Model) tea.Cmd {
	for _, r := range mp.rows(m, m.mainW()) {
		if r.key == mp.sel && r.act != nil {
			return r.act(m)
		}
	}

	return nil
}

func (mp *machinesPage) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	ks := keys(mp.rows(m, m.mainW()))
	i := slices.Index(ks, mp.sel)
	mc := mp.machine(m.machines())

	switch k.String() {
	case "up", "k":
		mp.sel = ks[max(i-1, 0)]
	case "down", "j":
		mp.sel = ks[min(i+1, len(ks)-1)]
	case "home", "g":
		mp.sel = ks[0]
	case "end", "G":
		mp.sel = ks[len(ks)-1]
	case "enter", "space":
		return mp.act(m)
	case "a":
		mp.sel = mp.addKey(m)
	case "n":
		if mc.h.State == "connected" {
			return m.newSessionFromPage(mc.host)
		}

	case "r", "ctrl+r":
		if mc.host != "" {
			return reconnectHost(mc.host)
		}

		return tea.Batch(loadHosts(), loadFound())

	case "delete", "x":
		if mc.host != "" && strings.HasPrefix(mp.sel, "m:") {
			return m.removeHost(mc.host)
		}

	case "q", "esc", "ctrl+w":
		return m.closeEditor(m.edIdx)
	}

	return nil
}

// mouse takes a click on a row (it selects it) or a button (it acts), and
// the wheel; x and y count from the tab's body.
func (mp *machinesPage) mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd {
	mo := msg.Mouse()
	if _, wheel := msg.(tea.MouseWheelMsg); wheel {
		mp.top = max(mp.top+wheelDelta(mo), 0)

		return nil
	}

	if c, click := msg.(tea.MouseClickMsg); !click || c.Button != tea.MouseLeft {
		return nil
	}

	m.focus = onMain

	var run func(*Model) tea.Cmd

	for _, h := range mp.hits {
		if h.y != y || x < h.x0 || x >= h.x1 {
			continue
		}

		if h.key != "" {
			mp.sel = h.key
		}

		if h.run != nil {
			run = h.run
		}
	}

	if run != nil {
		return run(m)
	}

	return nil
}

// machinesHints is the Machines tab's footer.
func machinesHints() string {
	return " ↑↓ move  ⏎ open · add  n new session  r reconnect  del remove  a add  q close"
}
