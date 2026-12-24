package ui

import (
	"cmp"
	"fmt"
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

// machine is this one or a host, as the Machines page lists it.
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

	for _, s := range m.sorted(m.mainSessions()) {
		host, _ := proto.SplitHost(s.ID)
		if i := slices.IndexFunc(out, func(mc machine) bool { return mc.host == host }); i >= 0 {
			out[i].ss = append(out[i].ss, s)
		}
	}

	return out
}

// machineName is mc's name as Machines' strip has it: a host's after the remote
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

	return sg(g, fg(c))
}

// machineState is mc's sessions and how many run.
func machineState(mc machine) string {
	running := 0

	for _, s := range mc.ss {
		if s.Status == "running" {
			running++
		}
	}

	if running > 0 {
		return fmt.Sprintf("%s · %d running", plural(len(mc.ss), "session"), running)
	}

	return plural(len(mc.ss), "session")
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
	ws, _ := strings.CutPrefix(m.mp.sel, "p:")
	if id, ok := strings.CutPrefix(m.mp.sel, "s:"); ok {
		ws = ""
		if i := slices.IndexFunc(m.sessions, func(s proto.Session) bool { return s.ID == id }); i >= 0 {
			ws = m.sessions[i].Workspace
		}
	}

	if ws == m.mp.sel { // "add", or nothing selected
		ws = ""
	}

	return m.newSessionIn(host, ws)
}

// openMachines shows the page of host, "" for this machine, with the
// keyboard on it.
func (m *Model) openMachines(host string) tea.Cmd {
	cmd := m.openPage(pvMachines, "Machines")
	m.mp.show(host)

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

// machinesPage is the Machines page in the main area: one machine, its
// buttons, projects and their sessions, their rows' keys "p:PATH", "s:ID" and
// "add".
type machinesPage struct {
	pageList

	host string // the machine shown, "" for this one
}

// show turns the page to host, from its top.
func (mp *machinesPage) show(host string) {
	if mp.host != host {
		mp.pageList, mp.host = pageList{}, host
	}
}

// machine is the machine the page shows: host's, else this one.
func (mp *machinesPage) machine(ms []machine) machine {
	if i := slices.IndexFunc(ms, func(mc machine) bool { return mc.host == mp.host }); i >= 0 {
		return ms[i]
	}

	return ms[0]
}

// strip is the page's top: every machine with its state and how many sessions
// it has, the one shown underlined, and + add, over as many rows as they take.
func (mp *machinesPage) strip(m *Model, ms []machine, w int) []pgRow {
	const margin = "   "

	var rows []pgRow

	x := w

	add := func(run func(*Model) tea.Cmd, segs ...seg) {
		n := segsWidth(segs)
		if x+n > w {
			rows, x = append(rows, pgRow{left: []seg{sg(margin, plain)}}), len(margin)
		}

		r := &rows[len(rows)-1]
		r.left = append(append(r.left, segs...), sg(margin, plain))
		r.hits = append(r.hits, pageHit{x0: x, x1: x + n, run: run})
		x += n + len(margin)
	}

	shown := mp.machine(ms).host

	for _, mc := range ms {
		host, name, count := mc.host, m.machineName(mc), ""
		if host == shown {
			name.st = accent.Underline(true)
		}

		if len(mc.ss) > 0 {
			count = " " + strconv.Itoa(len(mc.ss))
		}

		add(func(*Model) tea.Cmd { mp.show(host); return nil }, m.machineGlyph(mc), name, sg(count, dim))
	}

	add((*Model).addMachine, sg("+ add", fg(pal.highlightFg)))

	return rows
}

// rows are the page's: the machines, then the one shown with its buttons and
// its projects with their sessions.
func (mp *machinesPage) rows(m *Model, w int) []pgRow {
	ms := m.machines()
	mc := mp.machine(ms)

	meta := []string{cmp.Or(mc.h.System, "–"), "pando " + cmp.Or(mc.h.Version, "–")}
	if mc.h.Home != "" {
		meta = append(meta, mc.h.Home)
	}

	if mc.h.State == "connected" {
		meta = append(meta, machineState(mc))
	}

	rows := append(mp.strip(m, ms, w),
		pgRow{left: []seg{sg("   "+ansi.Truncate(strings.Join(meta, " · "), max(w-4, 1), "…"), dim)}},
		pgRow{}, mp.buttons(m, mc), pgRow{})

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

	for _, s := range m.sorted(m.mainSessions()) {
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

	if mc.h.State != "connected" {
		why := ansi.Truncate(strings.TrimSuffix(mc.h.State+" · "+reason(mc.h), " · "), max(w-4, 1), "…")
		rows = append(rows, pgRow{left: []seg{sg("   "+why, ifElse(mc.h.State == "unreachable", fg(pal.deleted), dim))}})
	}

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
				left:  []seg{sg("     "+guide, dim), sg(g, fg(c)), sg(ansi.Truncate(sessionName(s), max(w-24, 10), "…"), plain)},
				right: []seg{sg(shortAgo(s.Updated, time.Now())+" ", dim)},
				act:   func(m *Model) tea.Cmd { return m.switchSession(id) },
			})
		}

		if len(ss) > 0 {
			rows = append(rows, pgRow{})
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
	}

	return b
}

// more opens ⋯'s menu under its button.
func (mp *machinesPage) more(m *Model) tea.Cmd {
	items := m.moreItems(mp.machine(m.machines()))
	if len(items) == 0 {
		return nil
	}

	var at pageHit // the last button drawn, a row's hits having its key

	for _, h := range mp.hits {
		if h.key == "" {
			at = h
		}
	}

	m.modal = newMenu("", m.mainX()+at.x0, m.mainY()+m.headH()+m.stripH()+at.y+1, items...)

	return nil
}

// buttonStyle is a button's: the accent plate the Settings' controls lack,
// as a dialog's primary button.
func buttonStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(pal.buttonFg).Background(pal.buttonBg)
}

// pgMaxW is as wide as the page's content gets, as Settings' rows: on a wide
// editor a row's counts stay near its names.
const pgMaxW = 96

func (mp *machinesPage) body(m *Model, w, h int) []string {
	cw := min(w, pgMaxW)

	return mp.draw(m, mp.rows(m, cw), w, cw, h)
}

func (mp *machinesPage) key(m *Model, k tea.KeyPressMsg) tea.Cmd {
	rows := mp.rows(m, m.mainW())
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
		return mp.more(m)
	case "enter", "space":
		return mp.act(m, rows)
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

	case "esc", "q", "ctrl+w":
		return m.closePage()
	}

	return nil
}

// mouse is a click on a button, which acts, or on a row, which does its ⏎ as
// in Sessions.
func (mp *machinesPage) mouse(m *Model, msg tea.MouseMsg, x, y int) tea.Cmd {
	run, onRow := mp.press(m, msg, x, y)

	switch {
	case run != nil:
		return run(m)
	case onRow:
		return mp.act(m, mp.rows(m, m.mainW()))
	}

	return nil
}

func (mp *machinesPage) hints() string {
	return " ⏎ open  ←→ machine  n new session  a add machine  m more  esc close"
}
