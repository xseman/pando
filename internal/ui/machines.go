package ui

import (
	"cmp"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/xseman/pando/internal/proto"
)

// pvMachines is a machine's page: a tab of its own in the main area,
// opened from the Machines view.
const pvMachines = "machines"

// machine is this one or a host, as the Machines view and page list it.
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

// machineName is mc's name as Machines lists it: a host's after the remote
// glyph in its color, greyed while it is not reached.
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

// machineBrief is mc's state in a word for its row in Machines: how many
// sessions are in the state its glyph shows, idle where that asks for nothing.
func machineBrief(mc machine) seg {
	if mc.h.State != "connected" {
		return machineState(mc)
	}

	if len(mc.ss) == 0 {
		return sg("idle", dim)
	}

	top := slices.MinFunc(mc.ss, func(a, b proto.Session) int { return sessionRank(a) - sessionRank(b) })
	state, n := sessionState(top), 0

	for _, s := range mc.ss {
		n += b2i(sessionState(s) == state)
	}

	switch state {
	case "blocked", "running", "limit", "done", "flag":
		_, c := sessionGlyph(top)
		return sg(strconv.Itoa(n)+" "+state, fg(c))
	}

	return sg("idle", dim)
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

		if m.pv.mach != nil { // the page shows it
			m.pv.mach.host, m.pv.mach.sel = msg.name, ""
		}

		return tea.Batch(flash(msg.name+" added", false), loadHosts())

	case !msg.install && strings.Contains(msg.err.Error(), proto.NoPando):
		return m.installHost(msg.name)
	}

	return flash(msg.name+": "+msg.err.Error(), true)
}

// installHost asks before copying this pando to name.
func (m *Model) installHost(name string) tea.Cmd {
	m.modal = newDialog("Copy this pando to "+name+":~/.local/bin and add "+name+"?",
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

// updateHost asks before name's pando becomes this one (or its newest
// release) and restarts there: its sessions restart with it.
func (m *Model) updateHost(name string) tea.Cmd {
	m.modal = newDialog("Update pando on "+name+"?",
		item{label: "Update and restart it", hint: "its sessions restart: their programs are stopped and resumed, scrollback is lost", run: func(*Model) tea.Cmd {
			update := func() tea.Msg {
				if err := proto.Call("host.update", map[string]string{"name": name}, nil); err != nil {
					return flashMsg{err.Error(), true}
				}

				return flashMsg{"pando on " + name + " updated, connecting…", false}
			}

			return tea.Batch(flash("updating pando on "+name+"…", false), update)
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

// newSessionIn is New Session on machine host from Machines: in ws, a
// project or worktree of it, else in its busiest project, so never in one
// the machine does not show; with none there, as newSessionOn.
func (m *Model) newSessionIn(host, ws string) tea.Cmd {
	if ws == "" {
		ms := m.machines()
		if i := slices.IndexFunc(ms, func(mc machine) bool { return mc.host == host }); i >= 0 {
			ws = cmp.Or(append(m.machineProjects(ms[i], m.sessionsByProject()), "")...)
		}
	}

	if ws == "" {
		return m.newSessionOn(host)
	}

	return m.harnessPickerOn(ws, host)
}

// newSessionFromPage is New Session on the Machines page: in the project
// selected there, or the worktree of the session selected.
func (m *Model) newSessionFromPage(host string) tea.Cmd {
	ws, _ := strings.CutPrefix(m.pv.mach.sel, "p:")
	if id, ok := strings.CutPrefix(m.pv.mach.sel, "s:"); ok {
		ws = ""
		if i := slices.IndexFunc(m.sessions, func(s proto.Session) bool { return s.ID == id }); i >= 0 {
			ws = m.sessions[i].Workspace
		}
	}

	if ws == m.pv.mach.sel { // "add", or nothing selected
		ws = ""
	}

	return m.newSessionIn(host, ws)
}

// openMachines shows the page of host, "" for this machine, with the
// keyboard on it.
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
	if m.pv.mach != nil && m.pv.mach.host != host {
		m.pv.mach.host, m.pv.mach.sel = host, ""
	}

	m.mc.reveal(m, host)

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

// mcKind is what a row of the Machines view is.
type mcKind int

const (
	mcMachine mcKind = iota
	mcProject        // a project on the machine above
	mcIdle           // its projects with no session, in one row: it opens on them
	mcReason         // why the machine above is not reached
	mcGap
	mcAdd       // + Add Machine…, with none found
	mcFoundHead // FOUND, over the machines that can be added
	mcFound     // a machine that can be added
)

// foundAdd ends a found machine's row: a click on it adds the machine.
const foundAdd = " + Add "

type mcRow struct {
	kind mcKind
	mc   machine
	text string // a reason's, or the name found; a project's path
	note string // a machine found's pando (FoundPando)
	n    int    // a project's sessions; mcIdle: how many projects it stands for
}

func (r mcRow) inert() bool { return r.kind == mcReason || r.kind == mcGap || r.kind == mcFoundHead }

// machinesView is Machines in a column, as VS Code's Remote Explorer: each
// machine with its projects under it, folded by hand; a machine's page
// (pvMachines) in the main area a click away.
type machinesView struct {
	l    list
	shut map[string]bool // the machines folded, by host
	idle map[string]bool // the mcIdle rows opened, by host
}

func (v *machinesView) rows(m *Model) []mcRow {
	var out []mcRow

	by := m.sessionsByProject()
	for i, mc := range m.machines() {
		if i > 0 {
			out = append(out, mcRow{kind: mcGap})
		}

		out = append(out, mcRow{kind: mcMachine, mc: mc})
		if mc.h.State == "unreachable" && mc.h.Error != "" {
			out = append(out, mcRow{kind: mcReason, mc: mc, text: reason(mc.h)})
		}

		if v.shut[mc.host] {
			continue
		}

		projects := m.machineProjects(mc, by) // those with no session last

		idle := len(projects)
		for idle > 0 && len(by[projects[idle-1]]) == 0 {
			idle--
		}

		for i, p := range projects {
			if i == idle {
				out = append(out, mcRow{kind: mcIdle, mc: mc, n: len(projects) - idle})
			}

			if i < idle || v.idle[mc.host] {
				out = append(out, mcRow{kind: mcProject, mc: mc, text: p, n: len(by[p])})
			}
		}
	}

	if len(m.found) == 0 {
		return append(out, mcRow{kind: mcGap}, mcRow{kind: mcAdd})
	}

	out = append(out, mcRow{kind: mcGap}, mcRow{kind: mcFoundHead})
	for _, c := range m.found {
		out = append(out, mcRow{kind: mcFound, text: c.Name, note: FoundPando(c)})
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
		text := func(s string, st lipgloss.Style) seg {
			if bg != nil {
				st = name
			}

			return sg(s, st)
		}

		// A cell of air at either edge.
		switch r.kind {
		case mcGap:
			return blank(rw)
		case mcReason:
			return row(rw, nil, []seg{sg("     "+ansi.Truncate(r.text, max(rw-7, 1), "…"), dim)})
		case mcAdd:
			return row(rw, bg, []seg{text(" + Add Machine…", fg(pal.highlightFg))})
		case mcFoundHead:
			return row(rw, nil, []seg{sg(" FOUND", dim.Bold(true))})
		case mcFound:
			return row(rw, bg, []seg{text("     "+r.text, plain), text(strings.TrimRight("  "+r.note, " "), dim)}, text(foundAdd, fg(pal.highlightFg)))
		case mcIdle:
			return row(rw, bg, []seg{sg("   "+chevron(v.idle[r.mc.host]), dim), text(plural(r.n, "project")+", no session", dim)})
		case mcProject:
			_, rest := proto.SplitHost(r.text)
			st := ifElse(r.n > 0, plain, dim)

			return row(rw, bg, []seg{text("     "+filepath.Base(rest), st)}, text(ifElse(r.n > 0, strconv.Itoa(r.n)+" ", ""), dim))

		case mcMachine:
		}

		mark := m.machineName(r.mc)
		if bg != nil {
			mark.st = name.Bold(true)
		}

		state := machineBrief(r.mc)
		state.s = " " + state.s + " "
		left := []seg{sg(" "+chevron(!v.shut[r.mc.host]), dim), m.machineGlyph(r.mc), mark}

		if segsWidth(left)+strWidth(state.s) > rw { // the name shows whole; the glyph says the state too
			state.s = ""
		}

		if i == v.l.top+hover { // a host's pando may be another release than this one's
			m.tip = mark.s + "\n" + strings.TrimSuffix(machineState(r.mc).s+" · "+r.mc.h.Version, " · ")
		}

		return row(rw, bg, left, state)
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

// foldIdle opens or shuts host's row of projects with no session.
func (v *machinesView) foldIdle(host string, open bool) {
	if v.idle == nil {
		v.idle = map[string]bool{}
	}

	v.idle[host] = open
}

// fold folds or unfolds host's projects, the keyboard on its row.
func (v *machinesView) fold(m *Model, host string, shut bool) {
	if v.shut == nil {
		v.shut = map[string]bool{}
	}

	v.shut[host] = shut
	v.reveal(m, host)
}

// reveal selects host's row, as Explorer selects the file shown: the page
// and the list say the same machine.
func (v *machinesView) reveal(m *Model, host string) {
	v.l.sel = slices.IndexFunc(v.rows(m), func(r mcRow) bool { return r.kind == mcMachine && r.mc.host == host })
}

// open is ⏎ on r: the page on its machine, or on those that can be added.
func (v *machinesView) open(m *Model, r *mcRow) tea.Cmd {
	if r == nil {
		return nil
	}

	switch r.kind {
	case mcMachine: // the keyboard stays here, as on a file Explorer opens
		focus := m.focus
		cmd := m.openMachines(r.mc.host)
		m.focus = focus

		return cmd

	case mcProject:
		return m.switchWorkspace(r.text)
	case mcIdle:
		v.foldIdle(r.mc.host, !v.idle[r.mc.host])
		return nil

	case mcFound:
		return m.addFound(r.text)
	case mcReason, mcGap, mcAdd, mcFoundHead:
	}

	return m.addMachine()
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
	case "left", "h", "right", "l":
		left := k.String() == "left" || k.String() == "h"
		if r != nil && (r.kind == mcMachine || r.kind == mcProject && left) { // ← on a project folds its machine, as a tree's
			v.fold(m, r.mc.host, left)
		} else if r != nil && r.kind == mcIdle {
			v.foldIdle(r.mc.host, !left)
		}

	case "a":
		return v.open(m, &mcRow{kind: mcAdd})
	case "r", "ctrl+r":
		if r != nil && r.kind == mcMachine && r.mc.host != "" {
			return reconnectHost(r.mc.host)
		}

		return tea.Batch(loadHosts(), loadFound())

	case "n":
		if r != nil && (r.kind == mcMachine || r.kind == mcProject) && r.mc.h.State == "connected" {
			return m.newSessionIn(r.mc.host, ifElse(r.kind == mcProject, r.text, ""))
		}

	case "u":
		if r != nil && r.kind == mcMachine && updatable(r.mc) {
			return m.updateHost(r.mc.host)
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
			items = append(items, item{label: "New Session…", hint: "n", run: func(m *Model) tea.Cmd { return m.newSessionIn(host, "") }})
		}

		if updatable(r.mc) {
			items = append(items, item{label: "Update pando…", hint: "u", run: func(m *Model) tea.Cmd { return m.updateHost(host) }})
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

func (v *machinesView) mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd {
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
		case mo.Button == tea.MouseLeft && rows[i].kind == mcMachine && x < 3: // its chevron
			v.fold(m, rows[i].mc.host, !v.shut[rows[i].mc.host])
		case rows[i].kind == mcFound && x < m.colRect(m.colOf(viewMachines)).w-strWidth(foundAdd): // only its + Add adds it
		case mo.Button == tea.MouseLeft:
			return v.open(m, &rows[i])
		}
	}

	return nil
}

// machinesPage is the Machines page in the main area: one machine, its
// buttons, projects and their sessions. sel is the selected row's key,
// which a list that changes under it keeps: "p:PATH", "s:ID" or "add".
type machinesPage struct {
	host         string // the machine shown, "" for this one
	sel          string
	top          int
	hits         []pageHit // what a click on the body as last drawn does
	moreX, moreY int       // where ⋯ was drawn: its menu opens under it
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
	more        bool // the row with ⋯
}

// machine is the machine the page shows: host's, else this one.
func (mp *machinesPage) machine(ms []machine) machine {
	if i := slices.IndexFunc(ms, func(mc machine) bool { return mc.host == mp.host }); i >= 0 {
		return ms[i]
	}

	return ms[0]
}

// rows are the page's: one machine, the one the Machines view opened (←→
// here), with its state, its buttons and its projects with their sessions.
// The view lists every machine, so the page does not again.
func (mp *machinesPage) rows(m *Model, w int) []pgRow {
	mc := mp.machine(m.machines())

	var state seg // this machine's goes without saying

	switch {
	case mc.host == "":
	case mc.h.State == "connected":
		state = sg("● connected ", fg(pal.added))
	default:
		state = sg(mc.h.State+" ", ifElse(mc.h.State == "unreachable", fg(pal.deleted), dim))
	}

	meta := []string{cmp.Or(mc.h.System, "–"), "pando " + cmp.Or(mc.h.Version, "–"), mc.h.Home, machineState(mc).s}
	rows := []pgRow{
		{left: []seg{sg(" ", plain), m.machineGlyph(mc), m.machineName(mc)}, right: []seg{state}},
		{left: []seg{sg("   "+ansi.Truncate(strings.Join(slices.DeleteFunc(meta, func(s string) bool { return s == "" }), " · "), max(w-4, 1), "…"), dim)}},
	}

	if mc.h.State == "unreachable" && mc.h.Error != "" {
		rows = append(rows, pgRow{left: []seg{sg("   "+ansi.Truncate(reason(mc.h), max(w-4, 1), "…"), fg(pal.deleted))}})
	}

	rows = append(rows, pgRow{}, mp.buttons(m, mc), pgRow{})

	return append(rows, mp.projects(m, mc, w)...)
}

// machineProjects are mc's projects, the busy ones first.
func (m *Model) machineProjects(mc machine, by map[string][]proto.Session) []string {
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
// of their worktree: one pass, as Machines redraws on each mouse motion.
func (m *Model) sessionsByProject() map[string][]proto.Session {
	project := make(map[string]string, len(m.wss))
	for _, w := range m.wss {
		project[w.Path] = w.Project
	}

	by := map[string][]proto.Session{}

	for _, s := range m.listedSessions() {
		if p, ok := project[s.Workspace]; ok {
			by[p] = append(by[p], s)
		}
	}

	return by
}

// projects are mc's projects, the busy ones first, each with its sessions
// under it, and Add Project on a host.
func (mp *machinesPage) projects(m *Model, mc machine, w int) []pgRow {
	by := m.sessionsByProject()
	projects := m.machineProjects(mc, by)
	rows := []pgRow{{left: []seg{sg("   PROJECTS", dim.Bold(true))}, right: []seg{sg("SESSIONS ", dim.Bold(true))}}}

	for _, p := range projects {
		path := p
		_, rest := proto.SplitHost(p)

		short := rest
		if home := m.homeOf(mc.host); home != "" && strings.HasPrefix(rest, home+"/") {
			short = "~" + strings.TrimPrefix(rest, home)
		}

		ss := by[path]
		rows = append(rows, pgRow{
			key:   "p:" + path,
			left:  []seg{sg("   "+pad(ansi.Truncate(filepath.Base(rest), 16, "…"), 18, false), plain.Bold(true)), sg(ansi.Truncate(short, max(w-3-18-12, 10), "…"), dim)},
			right: []seg{sg(strconv.Itoa(len(ss))+" ", ifElse(len(ss) > 0, plain, dim))},
			act:   func(m *Model) tea.Cmd { return m.switchWorkspace(path) },
		})

		for k, s := range ss {
			id, guide := s.ID, ifElse(k == len(ss)-1, "└─ ", "├─ ")
			g, c := sessionGlyph(s)
			rows = append(rows, pgRow{
				key:   "s:" + id,
				left:  []seg{sg("     "+guide, dim), sg(m.spin(g, s), fg(c)), sg(ansi.Truncate(sessionName(s), max(w-24, 10), "…"), plain)},
				right: []seg{sg(shortAgo(s.Updated, time.Now())+" ", dim)},
				act:   func(m *Model) tea.Cmd { return m.switchSession(id) },
			})
		}
	}

	if mc.host == "" || mc.h.State != "connected" {
		return rows
	}

	if len(projects) == 0 {
		rows = append(rows, pgRow{left: []seg{sg("   none yet: a session moved or started there makes one", dim)}})
	}

	host := mc.host

	return append(rows, pgRow{
		key:  "add",
		left: []seg{sg("   + Add Project…", fg(pal.highlightFg))},
		act:  func(m *Model) tea.Cmd { return m.addProjectOn(host) },
	})
}

// moreItems are what ⋯ offers for mc, those that apply now.
func (m *Model) moreItems(mc machine) []item {
	host := mc.host
	all := []struct {
		item
		on bool
	}{
		{item{label: "Update pando", hint: "u", run: func(m *Model) tea.Cmd { return m.updateHost(host) }}, updatable(mc)},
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

// buttons are New Session, the one thing done on a machine most, and ⋯ for
// the rest, so the row fits a narrow editor.
func (mp *machinesPage) buttons(m *Model, mc machine) pgRow {
	host := mc.host
	b := pgRow{left: []seg{sg("   ", plain)}}
	x := 3

	if mc.h.State == "connected" {
		label := " New Session  n "
		b.left = append(b.left, sgOwn(label, buttonStyle()), sg("   ", plain))
		b.hits = append(b.hits, pageHit{x0: x, x1: x + ansi.StringWidth(label), run: func(m *Model) tea.Cmd { return m.newSessionFromPage(host) }})
		x += ansi.StringWidth(label) + 3
	}

	if more := m.moreItems(mc); len(more) > 0 {
		label, names := " ⋯ ", make([]string, len(more))
		for i, it := range more {
			names[i] = it.label
		}

		b.left = append(b.left, sgOwn(label, lipgloss.NewStyle().Foreground(pal.mutedButtonFg).Background(pal.mutedButtonBg)), sg("  "+strings.Join(names, " · "), fg(pal.ignored)))
		b.hits = append(b.hits, pageHit{x0: x, x1: x + ansi.StringWidth(label), run: func(m *Model) tea.Cmd { return mp.more(m) }})
		mp.moreX, b.more = x, true
	}

	return b
}

// more opens ⋯'s menu under its button.
func (mp *machinesPage) more(m *Model) tea.Cmd {
	mc := mp.machine(m.machines())
	if items := m.moreItems(mc); len(items) > 0 {
		m.modal = newMenu("", m.mainX()+mp.moreX, mp.moreY+1, items...)
	}

	return nil
}

// buttonStyle is a button's: the accent plate the Settings' controls lack,
// as a dialog's primary button.
func buttonStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(pal.buttonFg).Background(pal.buttonBg)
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

// pgMaxW is as wide as the page's content gets, as Settings' rows: on a wide
// editor a row's counts stay near its names.
const pgMaxW = 96

func (mp *machinesPage) body(m *Model, w, h int) []string {
	cw := min(w, pgMaxW)
	rows := mp.rows(m, cw)
	ks := keys(rows)

	if !slices.Contains(ks, mp.sel) {
		mp.sel = ""
		if len(ks) > 0 {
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

		out = append(out, row(cw, bg, r.left, r.right...)+blank(w-cw))

		if r.more {
			mp.moreY = m.mainY() + m.headH() + m.stripH() + y
		}

		if r.key != "" {
			mp.hits = append(mp.hits, pageHit{y: y, x0: 0, x1: cw, key: r.key})
		}

		for _, h := range r.hits {
			h.y, h.key = y, r.key
			mp.hits = append(mp.hits, h)
		}
	}

	for len(out) < h {
		out = append(out, blank(w))
	}

	return out
}

// selectAt selects ks[i], the nearest end past either; a machine with no
// projects has no row to select.
func (mp *machinesPage) selectAt(ks []string, i int) {
	if len(ks) > 0 {
		mp.sel = ks[max(min(i, len(ks)-1), 0)]
	}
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
	ms := m.machines()
	mc := mp.machine(ms)
	at := slices.IndexFunc(ms, func(x machine) bool { return x.host == mc.host })

	switch k.String() {
	case "up", "k":
		mp.selectAt(ks, i-1)
	case "down", "j":
		mp.selectAt(ks, i+1)
	case "home", "g":
		mp.selectAt(ks, 0)
	case "end", "G":
		mp.selectAt(ks, len(ks)-1)

	case "left", "h":
		mp.host, mp.sel = ms[(at-1+len(ms))%len(ms)].host, ""
		m.mc.reveal(m, mp.host)

	case "right", "l":
		mp.host, mp.sel = ms[(at+1)%len(ms)].host, ""
		m.mc.reveal(m, mp.host)

	case "m", ".":
		return mp.more(m)
	case "enter", "space":
		return mp.act(m)
	case "a":
		return m.addMachine()
	case "n":
		if mc.h.State == "connected" {
			return m.newSessionFromPage(mc.host)
		}

	case "u":
		if updatable(mc) {
			return m.updateHost(mc.host)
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

	case "q", "ctrl+w": // not esc: it backs out of what is open on the page, never the page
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

	var (
		run   func(*Model) tea.Cmd
		onRow bool
	)

	for _, h := range mp.hits {
		if h.y != y || x < h.x0 || x >= h.x1 {
			continue
		}

		if h.key != "" {
			mp.sel, onRow = h.key, true
		}

		if h.run != nil {
			run = h.run
		}
	}

	if run != nil {
		return run(m)
	}

	if !onRow {
		return nil
	}

	return mp.act(m) // a row's click is its ⏎, as in Machines and Sessions
}

// machinesHints is the Machines page's footer.
func machinesHints() string {
	return " ←→ machine  ↑↓ move  ⏎ open  n new session  m more  a add machine  q close"
}
