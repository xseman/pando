// Package ui is pando's Bubble Tea client: views (Files, Git, Agents) docked
// in a left and a right sidebar around a main area showing the active agent
// session or a file preview, drawn like VS Code.
package ui

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
	"github.com/xseman/pando/internal/lsp"
	"github.com/xseman/pando/internal/proto"
)

type view int

const (
	viewAgents view = iota
	viewFiles
	viewGit
	viewSearch // the Files tab while a search has its tree's place
)

var (
	viewTitles = []string{"Sessions", "Explorer", "Source Control", "Search"}
	viewKeys   = []string{"agents", "files", "git", "search"} // the ids their lists' scrollbars go by
	// showKeys show each view from anywhere; one with none shows from its tab
	// or the palette.
	showKeys = []string{"", "alt+e", "alt+g", "^⇧f"}
)

// The parts of the screen the keyboard can be in: the panel on the left, the
// main area, the terminal panel under it.
const (
	onSide  = 0
	onMain  = -1
	onPanel = -2
)

const (
	dragDivider = iota + 1
	dragSelect
	dragTerm
	dragRow
	dragScroll
	dragMsgSel
	dragStrip
	dragGrid
	dragOpen
)

// actH is the height of the panel's activity bar: the icons, then the row
// carrying the active border under them.
const actH = 2

// drag is a mouse gesture from a click until its release.
type drag struct {
	kind    int
	proj    string // dragRow: the project being moved in the Sessions list
	to      string // dragRow: the one whose place it would take on release, "" none
	strip   int    // dragStrip: the tab strip, stripEditor and on
	tab     string // dragStrip: the tab being moved, an editor's or a session's id; dragOpen: the file's held from Explorer, or the session's from Sessions
	org     int    // dragStrip: the screen column of the strip's first cell
	slot    int    // dragStrip: where the tab would land, an index in stripOrder; -1 nowhere
	x0      int    // dragStrip: where it was picked up; dragRow: the row's column pressed; dragMsgSel: the message text's screen origin, with y0
	drop    *dropTarget
	split   *pane // dragGrid: the split whose divider moves
	dst     *pane // dragStrip, dragOpen: the group the tab would go to, or beside on side
	side    int
	y0, h0  int
	moved   bool
	bar     *scrollDrag // dragScroll: the scrollbar and where its slider was picked up
	chip    string      // dragStrip, dragOpen: the tab the pointer carries (dragGhost), "" until it moves
	chipOff int         // the chip's column under the pointer
}

// dropTarget is where a dragged tab would land: the group, or the half of it
// the tab would split off, with what letting go does.
type dropTarget struct {
	rc    rect
	y, h  int
	label string
}

type rect struct{ x, w int }

// frame is layout as it stands for one View: drawing does not change it.
type frame struct{ side, main rect }

// Model is the whole client: the daemon's state, the panel with the views,
// and the main area's editors and agent sessions.
type Model struct {
	w, h      int // h excludes the panel border rows
	termH     int
	st        proto.State
	wss       []proto.Workspace
	sessions  []proto.Session
	profileOn map[string]string // per session ID, the profile its row and title name (profileOf); nil since state or sessions last came
	ws, sess  string
	focus     int            // onSide, onMain or onPanel
	side      view           // the view the panel shows
	hidden    bool           // the panel is folded away (⌃b)
	visit     *visit         // the panel before alt+e or alt+g; nil when neither brought its view
	savedWs   string         // the workspace the daemon was last told about
	savedEds  proto.Editors  // the open editors the daemon was last told about
	savedTerm proto.Terminal // the workspace's Terminal panel, as this TUI last told the daemon

	savedDrafts map[string]string // per draft key: the unsaved text the daemon was last told about
	branchSeen  string            // the open worktree's branch the worktree list was last reloaded for
	ticks       int
	files       []string // files opened, most recent first, for quick open
	opened      []string // the ids of the sessions shown, most recent first, for quick open (noteOpened)
	open        string   // the FILE[:LINE[:COL]] pando was started on, which Init opens
	preview     bool     // main shows the preview instead of the session
	dark        bool
	fg, bg      string // host terminal colors as #rrggbb, passed to new sessions
	msg         string
	msgErr      bool
	up          *upload // the drop on its way to a host
	msgAt       time.Time
	soundAt     time.Time         // when the last sound cue played
	seen        map[string]string // session to the state it was last clicked or shown in
	blinkOn     bool              // a pulsing tint is at its full shade
	blinking    bool              // its ticker runs
	waking      map[string]bool   // sessions a session.wake is on its way for
	carrying    map[string]string // sessions session.host moves now: the machine each goes to
	events      <-chan proto.Event
	inputs      chan proto.InputParams
	gitBusy     bool
	frameN      int  // counts Views: what is worked out once per frame (tabsAt)
	drawing     bool // View is running
	tabsAt      tabsMemo
	flights     int       // takeoff's screens so far
	kitty       kittyOut  // the images of sessions, in a terminal that draws them
	gitNext     time.Time // when the tick may refresh git again
	gitIdle     int       // refreshes in a row that found what the one before did: the tick backs off
	gitGen      int       // counts the refreshes that found a change: an open file reads again on one
	gitLast     map[string]git.Status
	gitIndex    map[string]string // each repository's IndexStamp at the last refresh
	gitRepos    []string          // the workspace's repositories, found at gitReposAt
	gitReposAt  time.Time
	gitReposWs  string
	clicks      clicks
	drag        *drag
	// ambiguous marks a terminal that cannot tell ⌃` from ⌃space: both
	// arrive as NUL, so an editor's suggestions swallow the one that would
	// have opened the terminal panel. saidCtrlJ keeps the hint to once.
	ambiguous bool
	// spill is what a mouse report tmux typed out may go on with, see unspill.
	spill     string
	saidCtrlJ bool
	graphemes bool      // the terminal answered mode 2027: Bubble Tea measures the frame as it is laid out (wcSafe)
	tv        termPanel // the Terminal panel's shell
	termMax   bool      // the panel fills the editor area (⌃⇧↑)
	grid      *pane     // the editor groups, VS Code's grid: one group, or splits of them
	cur       *pane     // the group with the keyboard, its state in Model; a leaf of grid
	maxed     bool      // the active group fills the editor area, the others waiting

	filters   [viewSearch + 1]filter // per view
	us        usagePage
	mp        machinesPage
	pageBacks map[string]pageBack   // by page, what each opened over
	usage     proto.Usage           // the agents' limits as the daemon last asked
	hosts     []proto.Host          // the hosts the daemon follows, as host.list last said
	found     []proto.HostCandidate // the machines that can be added, as host.find last said
	boxDrag   *boxDrag              // a drag selecting in a text box
	pointer   tea.Mouse             // the mouse event being handled
	mouseX    int                   // last mouse position (content rows) for hover
	mouseY    int
	overBar   barPoint  // the scrollbar cell under the mouse: its slider hovers
	overTab   string    // the tab under the mouse, in any strip: its chip hovers
	overX     string    // the tab whose ✕ is under the mouse: the ✕ raises
	sashAt    sash      // the divider under the mouse, noSash for none
	sashSince time.Time // when the mouse came onto it
	mouseAt   time.Time
	tip       string               // the name and key of the button under the mouse in the frame being drawn
	sessTabs  map[string][]string  // each workspace's sessions opened over the editor area, their tabs in its strip: roots, in the order opened
	sessAfter map[string][]string  // a session tab moved among the files: the files' ids before it then (sessPos)
	tipDue    time.Time            // when the tipWakeMsg on its way comes, zero for none
	tipSeen   time.Time            // when a tip was last drawn: moving on, the next one shows at once
	tipOff    time.Time            // a key or a click puts the tip away until the pointer moves
	frame     *frame               // the layout while View draws, which asks for it row by row; nil otherwise
	drawn     *tea.View            // the last frame View drew, which a still message gets again
	drawnAt   time.Time            // when View drew it
	base      *base                // the frame under a drag's overlays (baseKey)
	safeIn    []string             // the last frame's lines (wcSafeLines)
	safes     memo[string, string] // the rows of the frame kept under a modal, made wcSafe
	safeOut   []string             // and each made wcSafe
	still     bool                 // the last message changed nothing on screen (stillEvent), or a motion waits for the next frame
	redrawDue bool                 // a redrawMsg is on its way for the motion View skipped
	index     struct {             // workspace file list for quick open and the Files filter
		ws    string
		files []string
		at    time.Time
	}

	// fits and cuts are the rows fitted in this frame and the last, and cut
	// around an overlay (overlayBox); bar is the activity bar as last drawn.
	fits memo[fitKey, string]
	cuts memo[cutKey, [2]string]
	dims memo[[3]string, string] // pieces of rows under a centered modal by the terminal's colors, dimmed: this dimmed frame's and the last's (dimmer)
	// halves are dimmed's colors halfway to the background, for the
	// terminal's colors they were blended with.
	halves struct {
		to   [2]string
		dark bool
		of   map[color.Color]string
	}
	bar barDrawn

	ex  explorer
	scm scmView
	ag  agents
	sr  searchView

	failed      *failure // the last error in full, nil before the first
	lastCommand string   // the command palette entry run last, listed first next time
	pv          preview
	ptab        panelTab // the bottom panel's tab: Terminal, Problems
	probs, refs *peek    // the panel's Problems and References; nil for none
	lsps        lspPool
	// lsp_diagnostics: the servers' readers leave diagnostics in diagIn;
	// diags are each file's, probDeco the colors they give Explorer and
	// Source Control. diagSeen and diagSeq time the shown editor's sync,
	// diagBusy is a sync of the changed files running, diagWarned a server
	// that would not start, said once.
	diagIn     *diagBox
	diags      map[string][]lsp.Diagnostic
	probDeco   map[string]probDeco
	diagSeen   editSeen
	diagSeq    int
	diagBusy   bool
	diagWarned map[string]bool
	diagOn     bool                   // lsp_diagnostics as noteDiags last saw it
	diagFailed map[string]diagFailMsg // a file whose server would not start, which the status bar says
	// Open editors: the tab strip in main, and where navigation has been.
	editors   []preview
	edIdx     int
	nav       []preview
	navAt     int
	restoring bool

	upd   proto.Update // what the daemon's last update check found
	term  term
	modal *modal
}

type (
	eventMsg        proto.Event
	disconnectedMsg struct{}
	reconnectMsg    struct {
		ch  <-chan proto.Event
		err error
	}
	stateMsg      proto.State
	workspacesMsg []proto.Workspace
	hostsMsg      []proto.Host
	sessionsMsg   []proto.Session
	tickMsg       struct{}
	blinkMsg      struct{}
	flashMsg      struct {
		text string
		err  bool
	}
	gitMsg struct {
		ws     string
		repos  []string
		found  bool // repos were looked for, not the ones found before
		status map[string]git.Status
		index  map[string]string // IndexStamp by repository
		deco   map[string]byte
		took   time.Duration // how long git took: the tick waits ten times that before the next
	}
	indexMsg struct {
		ws    string
		files []string
		query string // a terminal link's path, which quick open looks for (openQuery)
		// line and col are the link's position, 1-based, 0 for none.
		line, col int
	}
)

// Run connects to (or starts) the daemon and runs the TUI. dir is the
// directory pando was started with; empty means none was given, and the
// workspace shown last opens instead.
func Run(dir, open string) error {
	if err := proto.EnsureDaemon(); err != nil {
		return err
	}
	// A daemon from an older build drops settings and calls it doesn't know.
	// Replace it silently when nothing runs in it, otherwise ask.
	stale := proto.DaemonBuild() != proto.BuildID()
	if stale {
		var running []proto.Session

		_ = proto.Call("session.list", nil, &running) // on error nothing is known to run
		if len(running) == 0 {
			if err := proto.RestartDaemon(); err != nil {
				return err
			}

			stale = false
		}
	}

	var (
		st  proto.State
		wss []proto.Workspace
		ss  []proto.Session
	)

	if err := proto.Call("state.get", nil, &st); err != nil {
		return err
	}

	_ = proto.Call("workspace.list", nil, &wss) // an empty list still opens dir

	ws, last := lastWorkspace(dir, st, wss)
	if !last {
		var err error
		if ws, wss, err = addWorkspace(dir); err != nil {
			return err
		}
	}

	_ = proto.Call("session.list", nil, &ss) // pando opens with no sessions listed

	events, err := proto.Subscribe()
	if err != nil {
		return err
	}

	m := New(st, wss, ss, ws, events)
	m.open = open

	if stale {
		m.modal = staleModal(len(ss))
	}

	go func() { // one ordered writer, so keystrokes never reorder
		for p := range m.inputs {
			_ = proto.Call("session.input", p, nil) // a dead session drops its keystrokes
		}
	}()

	_, err = tea.NewProgram(m, tea.WithEnvironment(proto.WithoutNoColor(os.Environ())), tea.WithOutput(defaultCursor{os.Stdout})).Run()
	m.kitty.forgetSent(time.Now()) // the terminal read those it ever will
	m.kitty.forgetProbe()

	return err
}

// appCursor is a session's cursor at x, y in the style its app asked for
// with DECSCUSR n; 0 and 1 leave it to the terminal (defaultCursor).
func appCursor(x, y, n int) *tea.Cursor {
	c := tea.NewCursor(x, y)
	if n > 1 {
		c.Shape, c.Blink = tea.CursorShape((n-1)/2), n%2 == 1
	}

	return c
}

// defaultCursor is stdout with the terminal's own cursor. Bubble Tea has no
// way to ask for none: its plain cursor is a blinking block (DECSCUSR 1), so
// that becomes DECSCUSR 0, the shape and blink the terminal is set to. It also
// leaves the terminal at its default when pando exits.
type defaultCursor struct{ *os.File }

func (o defaultCursor) Write(b []byte) (int, error) { return o.WriteString(string(b)) }

// WriteString replaces the file's own, which io.WriteString would call.
func (o defaultCursor) WriteString(s string) (int, error) {
	return o.File.WriteString(strings.ReplaceAll(s, "\x1b[1 q", "\x1b[0 q"))
}

// addWorkspace makes dir a project of its own and returns the workspace to
// open in it, the innermost one holding dir, with the workspace list the
// project was added to. An empty dir is where pando was started.
func addWorkspace(dir string) (string, []proto.Workspace, error) {
	if dir == "" { // nothing to reopen: the first run starts where it was called
		var err error
		if dir, err = os.Getwd(); err != nil {
			return "", nil, err
		}
	}

	if r, err := filepath.EvalSymlinks(dir); err == nil { // as git prints it, as the workspaces are
		dir = r
	}

	var ws string
	if err := proto.Call("project.add", map[string]string{"path": dir}, &ws); err != nil {
		return "", nil, err
	}

	var wss []proto.Workspace

	_ = proto.Call("workspace.list", nil, &wss) // the project was just added
	for _, w := range wss {
		if (dir == w.Path || strings.HasPrefix(dir, w.Path+string(filepath.Separator))) && len(w.Path) >= len(ws) {
			ws = w.Path
		}
	}

	return ws, wss, nil
}

// lastWorkspace is the workspace pando opens when it is started with no
// directory, as VS Code reopens its last folder; ok is false when there is
// none left to reopen and a directory is added as a project instead.
func lastWorkspace(dir string, st proto.State, wss []proto.Workspace) (ws string, ok bool) {
	if dir != "" || st.LastWorkspace == "" {
		return "", false
	}

	return st.LastWorkspace, slices.ContainsFunc(wss, func(w proto.Workspace) bool { return w.Path == st.LastWorkspace })
}

// saveWorkspace tells the daemon which workspace is open, for lastWorkspace.
func (m *Model) saveWorkspace() tea.Cmd {
	if m.ws == "" || m.ws == m.savedWs {
		return nil
	}

	m.savedWs = m.ws

	return do("state.set", map[string]any{"last_workspace": m.ws})
}

// New builds the model for one workspace out of the state the daemon handed
// over, reading its events from events.
func New(st proto.State, wss []proto.Workspace, ss []proto.Session, ws string, events <-chan proto.Event) *Model {
	m := &Model{
		st: st, wss: wss, sessions: ss, dark: true, events: events,
		inputs: make(chan proto.InputParams, 512), mouseY: -1, edIdx: -1, navAt: -1,
		ambiguous:  true, // until the terminal answers that it disambiguates keys
		diagIn:     newDiagBox(),
		diags:      map[string][]lsp.Diagnostic{},
		diagFailed: map[string]diagFailMsg{}, diagWarned: map[string]bool{},
	}

	m.grid = newPane()
	m.cur = m.grid

	m.lsps.sink = m.diagIn.put
	for i := range m.filters {
		m.filters[i] = newFilter()
	}

	m.look()
	tabW = m.tabWidth()
	m.ag.l.sel = -1
	m.scm.init()
	m.sr.init()
	m.switchWorkspace(ws) // attaches the Terminal panel too; Init starts a shell when it found none

	m.ag.collapsed, m.ag.folded = map[string]bool{}, nil // after the switch: its reveal must not unfold what was left folded
	for _, k := range slices.Backward(st.Folded) {
		m.ag.fold(k, true)
	}

	m.ag.l.sel = slices.IndexFunc(m.ag.rows(m), func(r agRow) bool { return r.shows(ws) })

	return m
}

func (m *Model) look() {
	applyLook(m.st.Settings.Theme, m.dark, m.st.Settings.Icons, m.st.Settings.Colors)
}

// Init asks for the terminal's colours and starts the clock, the event
// stream and the first loads.
func (m *Model) Init() tea.Cmd {
	// m.pv is the editor New restored for the workspace; its content loads here.
	cmds := []tea.Cmd{
		waitEvent(m.events), tick(), tea.RequestBackgroundColor, tea.RequestForegroundColor, m.kitty.ask(),
		m.refreshGit(), m.pv.load(m), m.loadDrafts(), loadUpdate(), loadUsage(), loadHosts(), m.ensureTerm(), m.diagIn.waitDiags(),
	}
	if m.st.Settings.Icons == "nerd" {
		cmds = append(cmds, checkFont())
	}

	if m.open != "" { // over the restored editor, whose answer is then for another
		cmds = append(cmds, m.openSpec(m.open))
	}

	return tea.Batch(cmds...)
}

func hexColor(c color.Color) string {
	if c == nil {
		return ""
	}

	r, g, b, _ := c.RGBA()

	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}

func waitEvent(ch <-chan proto.Event) tea.Cmd {
	if ch == nil {
		return nil
	}

	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return disconnectedMsg{}
		}

		return eventMsg(ev)
	}
}

func tick() tea.Cmd { return tea.Tick(2*time.Second, func(time.Time) tea.Msg { return tickMsg{} }) }

// do runs a daemon call in the background, flashing failures.
func do(method string, params any) tea.Cmd {
	return func() tea.Msg {
		if err := proto.Call(method, params, nil); err != nil {
			return flashMsg{method + ": " + err.Error(), true}
		}

		return nil
	}
}

func load[T any](method string, wrap func(T) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		var v T
		if err := proto.Call(method, nil, &v); err != nil {
			return flashMsg{method + ": " + err.Error(), true}
		}

		return wrap(v)
	}
}

func loadState() tea.Cmd {
	return load("state.get", func(v proto.State) tea.Msg { return stateMsg(v) })
}

func loadWorkspaces() tea.Cmd {
	return load("workspace.list", func(v []proto.Workspace) tea.Msg { return workspacesMsg(v) })
}

func loadHosts() tea.Cmd {
	return load("host.list", func(v []proto.Host) tea.Msg { return hostsMsg(v) })
}

func loadSessions() tea.Cmd {
	return load("session.list", func(v []proto.Session) tea.Msg { return sessionsMsg(v) })
}

func flash(text string, err bool) tea.Cmd {
	return func() tea.Msg { return flashMsg{text, err} }
}

// setSettings applies a settings patch locally and persists it in the daemon.
func (m *Model) setSettings(patch map[string]any) tea.Cmd {
	b, _ := json.Marshal(patch)
	_ = json.Unmarshal(b, &m.st.Settings) // optimistic: the daemon sends the settings back
	m.look()
	m.resize()
	m.syncWrap()
	m.fixFocus()
	m.ex.rebuild(m)
	m.scm.build(m)

	cmds := []tea.Cmd{do("state.set", map[string]any{"settings": patch})}

	if _, ok := patch["color_theme"]; ok {
		m.pv.raw = "" // re-render the tints in the new palette
		cmds = append(cmds, m.pv.load(m))
	}

	cmds = append(cmds, m.syncTabs())

	return tea.Batch(cmds...)
}

// tickGit is the tick's refresh: git at most a tenth of the time, so a
// worktree whose status takes a second is read every ten, not every two.
// What changes it here (a save, a stage, a commit) refreshes at once.
func (m *Model) tickGit() tea.Cmd {
	if m.gitIdle > 0 && m.indexMoved() { // a stage or commit from a shell pando does not run
		m.gitAwake()
	}

	if time.Now().Before(m.gitNext) {
		return nil
	}

	return m.refreshGit()
}

// indexMoved reports an index of the workspace's repositories changed since
// the last refresh: a stat each, what lets the backed-off tick stay cheap.
func (m *Model) indexMoved() bool {
	if m.gitReposWs != m.ws {
		return false
	}

	return slices.ContainsFunc(m.gitRepos, func(r string) bool { return git.IndexStamp(r) != m.gitIndex[r] })
}

func (m *Model) refreshGit() tea.Cmd {
	if m.gitBusy {
		return nil
	}

	m.gitBusy = true
	ws := m.ws

	repos := m.gitRepos // a repository cloned or removed shows within reposEvery
	if m.gitReposWs != ws || time.Since(m.gitReposAt) > reposEvery {
		repos = nil
	}

	return func() tea.Msg {
		start := time.Now()

		msg := gitMsg{ws: ws, repos: repos, status: map[string]git.Status{}, index: map[string]string{}, deco: map[string]byte{}}
		if msg.repos == nil {
			msg.repos, msg.found = git.Discover(ws), true
		}

		for _, r := range msg.repos {
			if st, err := git.Stat(r); err == nil {
				msg.status[r], msg.index[r] = st, git.IndexStamp(r)
				maps.Copy(msg.deco, git.Decorations(r, st))
			}
		}

		msg.took = time.Since(start)

		return msg
	}
}

// reposEvery is how long refreshes keep the repositories Discover found: it
// costs a git call per repository, and they come and go rarely.
const reposEvery = 30 * time.Second

// gitWait is how long the tick leaves git be after a refresh. Each refresh
// in a row that finds what the one before found doubles it, up to 16 s; what
// may change the worktree wakes it again (gitAwake).
func gitWait(idle int) time.Duration { return time.Second << min(idle, 4) }

// gitAwake brings the refreshes back to every tick after something that may
// have changed the worktree: input here, or output of a session in it.
func (m *Model) gitAwake() {
	if m.gitIdle > 0 {
		m.gitIdle, m.gitNext = 0, time.Time{}
	}
}

// onGitSeen counts a refresh's findings: a change bumps gitGen and keeps the
// tick refreshing, the same status and indexes again back it off. It reports
// a change.
func (m *Model) onGitSeen(msg gitMsg) bool {
	if msg.found {
		m.gitRepos, m.gitReposWs, m.gitReposAt = msg.repos, msg.ws, time.Now()
	}

	same := reflect.DeepEqual(msg.status, m.gitLast) && maps.Equal(msg.index, m.gitIndex)
	if same {
		m.gitIdle++
	} else {
		m.gitIdle, m.gitGen = 0, m.gitGen+1
	}

	m.gitLast, m.gitIndex = msg.status, msg.index
	m.gitNext = time.Now().Add(max(10*msg.took, gitWait(m.gitIdle)))

	return !same
}

func (m *Model) loadIndex() tea.Cmd {
	ws := m.ws
	return func() tea.Msg { return indexMsg{ws: ws, files: git.ListFiles(ws, 20000)} }
}

// onIndex keeps the files listed for the worktree in view.
func (m *Model) onIndex(msg indexMsg) {
	if msg.ws == m.ws {
		m.index.ws, m.index.files, m.index.at = msg.ws, msg.files, time.Now()
		m.ex.rebuild(m)
	}
}

// sideW is the panel's width until it is resized, minSideW its least; under
// narrowW columns it has no place of its own.
const (
	sideW    = 40
	minSideW = 20
	narrowW  = 80
)

// narrow reports a screen with no room for the panel beside the main area: it
// is drawn over that then, while it has the keyboard.
func (m *Model) narrow() bool { return m.w < narrowW }

// layout places the panel and the main area right of it, a divider between
// them; the panel narrows before the main area goes under minEditor.
func (m *Model) layout() (side, main rect) {
	if m.frame != nil {
		return m.frame.side, m.frame.main
	}

	w := max(cmp.Or(m.st.Width, sideW), minSideW)

	switch {
	case m.narrow() && m.focus == onSide:
		return rect{0, min(w, m.w)}, rect{0, m.w}
	case m.narrow(), m.hidden:
		return rect{}, rect{0, m.w}
	}

	w = max(min(w, m.w-1-minEditor), minSideW)

	return rect{0, w}, rect{w + 1, m.w - w - 1}
}

// sideRect is the panel's columns, none while it is not on screen.
func (m *Model) sideRect() rect {
	side, _ := m.layout()
	return side
}

// setWidth makes the panel w cells wide, as far as the main area lets it.
func (m *Model) setWidth(w int) {
	m.st.Width = max(w, minSideW)
	m.st.Width = m.sideRect().w
}

// saveWidth has the daemon keep the panel's width.
func (m *Model) saveWidth() tea.Cmd {
	return tea.Batch(do("state.set", map[string]any{"panel_width": m.st.Width}), m.fetchScreen())
}

// shown reports whether v is the view the panel shows.
func (m *Model) shown(v view) bool { return m.side == v && m.sideRect().w > 0 }

func (m *Model) focused(v view) bool { return m.focus == onSide && m.shown(v) }

// bord is 1 when panels are framed with borders, which cost a row above and below.
func (m *Model) bord() int { return 0 }

func (m *Model) resize() { m.h = max(m.termH-2*m.bord(), 1) }

// panelH is a panel's height: everything above the status bar.
func (m *Model) panelH() int { return max(m.h-1-m.ruled(), 1) }

// ruled is 1 when a rule parts the panels from the status bar, VS Code's
// statusBar.border: an underlined row, the frame's
// bottom edge doing it when panel_borders draws one.
func (m *Model) ruled() int { return b2i(m.bord() == 0 && m.h > 2) }

// termOpen reports the Terminal showing in this workspace: each has its own.
func (m *Model) termOpen() bool { return m.st.Terminals[m.ws].Open }

// setTermOpen opens or shuts the Terminal in this workspace alone.
func (m *Model) setTermOpen(open bool) tea.Cmd {
	return m.putTerm(proto.Terminal{Open: open, Tab: m.tv.id, Panel: panelIDs[m.ptab]})
}

// saveTerm tells the daemon the workspace's panel and the shell it shows when
// that changed since the last save.
func (m *Model) saveTerm() tea.Cmd {
	t := proto.Terminal{Open: m.termOpen(), Tab: m.tv.id, Max: m.termMax, Panel: panelIDs[m.ptab]}
	if m.ws == "" || t == m.savedTerm {
		return nil
	}

	return m.putTerm(t)
}

// putTerm keeps t as the workspace's panel, ahead of the daemon's echo.
func (m *Model) putTerm(t proto.Terminal) tea.Cmd {
	if m.st.Terminals == nil {
		m.st.Terminals = map[string]proto.Terminal{}
	}

	m.st.Terminals[m.ws], m.savedTerm = t, t

	return do("state.set", map[string]any{"terminals": map[string]proto.Terminal{m.ws: t}})
}

// termH is the terminal panel's height until it is resized.
const termH = 12

// termRows is the height of the terminal panel, 0 while it is shut.
func (m *Model) termRows() int {
	switch {
	case !m.termOpen():
		return 0
	case m.termMax:
		return m.panelH()
	}

	return max(min(cmp.Or(m.st.TermH, termH), m.panelH()-3), m.panelTop()+2)
}

// bodyTop is the first list row of view v, below the activity bar, the view
// header and the filter line.
func (m *Model) bodyTop(v view) int { return actH + 1 + 3*b2i(m.filters[v].on) }

// bodyH is view v's list height.
func (m *Model) bodyH(v view) int { return max(m.panelH()-m.bodyTop(v), 1) }

// query is view v's active Ctrl+F filter text.
func (m *Model) query(v view) string {
	if !m.filters[v].on {
		return ""
	}

	return strings.TrimSpace(m.filters[v].input.Value())
}

// hoverRow is the list row of view v under the mouse, -1 when elsewhere.
func (m *Model) hoverRow(v view) int {
	if !m.shown(v) {
		return -1
	}

	rc := m.sideRect()
	if m.mouseX < rc.x || m.mouseX >= rc.x+rc.w {
		return -1
	}

	y := m.mouseY - m.bodyTop(v)
	if y < 0 || y >= m.bodyH(v) {
		return -1
	}

	if _, ok := m.listBar(v, y); ok && m.mouseX == rc.x+rc.w-1 { // the scrollbar is not the row
		return -1
	}

	return y
}

// listBar is a sidebar list's scrollbar, draggable as the editor's is: the id
// its drag goes by, the bar row a view row is, its geometry as it is now, and
// how it scrolls. The rows it covers are drawn by list.renderBar.
type listBar struct {
	id  string
	row int
	geo func() vbar
	to  func(top int) tea.Cmd
}

// listBar is the scrollbar beside row y of view v's body, counted as
// hoverRow counts; false where the list has none, or not beside that row.
func (m *Model) listBar(v view, y int) (listBar, bool) {
	var b listBar

	switch v {
	case viewFiles:
		b = listBar{geo: func() vbar { return vbar{len(m.ex.nodes), m.bodyH(viewFiles), m.ex.l.top} }, to: func(top int) tea.Cmd { m.ex.l.top = top; return nil }}
	case viewAgents:
		return m.ag.bar(m, y)
	case viewSearch:
		hh := m.sr.headH()
		b = listBar{row: -hh, geo: func() vbar { return vbar{len(m.sr.rows()), max(m.bodyH(viewSearch)-hh, 0), m.sr.l.top} }, to: func(top int) tea.Cmd { m.sr.l.top = top; return nil }}

	case viewGit:
		return m.scm.bar(m, y)
	default:
		return b, false
	}

	b.id, b.row = "list:"+viewKeys[v], b.row+y
	g := b.geo()

	return b, g.on() && b.row >= 0 && b.row < g.h
}

// rowColors are a list row's background and default text style.
func (m *Model) rowColors(v view, selected, hovered bool) (color.Color, lipgloss.Style) {
	base := plain
	if pal.selFg != nil {
		base = fg(pal.selFg)
	}

	switch {
	case selected && m.focused(v):
		return pal.selBg, base
	case selected:
		return pal.selUnfocusedBg, base
	case hovered:
		return pal.hoverBg, plain
	}

	return nil, plain
}

// fixFocus moves the keyboard off a panel that is no longer on screen.
func (m *Model) fixFocus() {
	if m.focus == onPanel && m.termRows() == 0 || m.focus == onSide && m.sideRect().w == 0 {
		m.focus = onMain
	}
}

// cycleFocus is ctrl+]: the panel, unhidden on the way, each editor group,
// then the terminal.
func (m *Model) cycleFocus() tea.Cmd {
	groups := []*pane{m.cur}
	if m.tiled() {
		groups = m.grid.leaves()
	}

	switch next := slices.Index(groups, m.cur) + 1; {
	case m.focus == onSide:
		return tea.Batch(m.focusGroup(groups[0]), m.fetchScreen())
	case m.focus == onMain && next < len(groups):
		return tea.Batch(m.focusGroup(groups[next]), m.fetchScreen())
	case m.focus == onMain && m.termRows() > 0:
		m.focus = onPanel
		return m.fetchScreen()
	}

	return m.focusSidebar()
}

// showView shows view v with the keyboard in it.
func (m *Model) showView(v view) tea.Cmd {
	m.side, m.visit = v, nil

	return m.focusSidebar()
}

// visit is the panel as alt+e or alt+g found it, and the part of the screen
// that had the keyboard.
type visit struct {
	side   view
	hidden bool
	focus  int
}

// toggleView is alt+e and alt+g: view v with the keyboard in it, and from
// there the way back.
func (m *Model) toggleView(v view) tea.Cmd {
	if m.focused(v) {
		return m.back()
	}

	return m.visitView(v)
}

// visitView shows view v until back gives the screen its panel and its
// keyboard as they were.
func (m *Model) visitView(v view) tea.Cmd {
	from := m.visit
	if from == nil {
		from = &visit{side: m.side, hidden: m.hidden, focus: m.focus}
	}

	cmd := m.showView(v)
	m.visit = from

	return cmd
}

// openSearch is ⌃⇧f: a search in the place of the Files tab's tree.
func (m *Model) openSearch() tea.Cmd { return tea.Batch(m.visitView(viewSearch), m.sr.focus()) }

// back is esc in a list: a search gives its place back to the tree, any other
// view the keyboard to where it was before alt+e or alt+g, else to the main
// area.
func (m *Model) back() tea.Cmd {
	if m.side == viewSearch {
		m.side = viewFiles
		return nil
	}

	m.focus = onMain
	if m.visit != nil {
		m.focus = m.visit.focus
	}

	m.endVisit()

	return m.fetchScreen()
}

// endVisit puts the panel back as alt+e or alt+g found it.
func (m *Model) endVisit() {
	if m.visit == nil {
		return
	}

	m.side, m.hidden, m.visit = m.visit.side, m.visit.hidden, nil
	m.fixFocus()
}

// ifElse is a when c holds, else b.
func ifElse[T any](c bool, a, b T) T {
	if c {
		return a
	}

	return b
}

// hideSession takes the session off the screen; it runs on in the background
// and comes back from Agents or its tab.
func (m *Model) hideSession() tea.Cmd {
	if m.sessTabs != nil { // its tab goes with it
		m.sessTabs[m.ws] = slices.DeleteFunc(slices.Clone(m.sessTabs[m.ws]), func(id string) bool { return id == m.sess })
	}

	m.sess, m.term = "", term{}
	m.fixFocus()

	return m.fetchScreen()
}

// sessionTitleMenu is the session title's right click menu.
func (m *Model) sessionTitleMenu() tea.Cmd {
	id := m.sess

	s := m.session(id)
	if s == nil {
		return nil
	}

	end := []item{{label: "Close (keeps running)", run: func(m *Model) tea.Cmd { return m.hideSession() }}}
	if !m.harness(*s) {
		end = []item{{label: "Close", run: func(m *Model) tea.Cmd { return tea.Batch(m.endTerm(id), m.hideSession()) }}}
	}

	if canSleep(*s) {
		end = append(end, item{label: "Sleep Session", run: func(m *Model) tea.Cmd { return m.sleepSession(id) }})
	}

	return m.menuOf(menuGroups(
		[]item{
			{label: "Rename…", run: func(m *Model) tea.Cmd { return m.renameSession(id) }},
			{label: flagLabel(*s), run: func(m *Model) tea.Cmd { return m.flagSession(id) }},
		},
		append(end,
			item{label: "Kill Session…", run: func(m *Model) tea.Cmd { return m.confirmKill(id) }},
		)), m.mouseX, m.mouseY)
}

// menuOf opens items as a context menu at x, y.
func (m *Model) menuOf(items []item, x, y int) tea.Cmd {
	m.modal = newMenu("", x, y, items...)
	return nil
}

// terminalItems are what the terminal panel offers.
func (m *Model) terminalItems() []item {
	var items []item

	if m.termOpen() {
		items = append(items, item{
			label: "Toggle Terminal Maximized", hint: "^⇧↑",
			run: func(m *Model) tea.Cmd { return m.maximizeTerminal(!m.termMax) },
		})
	}

	items = append(items, item{label: "Focus Terminal", run: func(m *Model) tea.Cmd { return m.focusTerminal() }},
		item{label: "New Terminal", hint: "^⇧`", run: func(m *Model) tea.Cmd { return tea.Batch(m.openTerminalPanel(), m.newTerm()) }})
	if m.session(m.tv.id) != nil {
		items = append(items, item{label: "Kill Terminal…", run: func(m *Model) tea.Cmd { return m.confirmKill(m.tv.id) }})
	}

	if len(m.termSessions()) > 1 {
		items = append(items, item{label: "Next Terminal", run: func(m *Model) tea.Cmd { return m.cycleTerm(1) }},
			item{label: "Previous Terminal", run: func(m *Model) tea.Cmd { return m.cycleTerm(-1) }})
	}

	return append(items, item{label: "Close Terminal", hint: "^`", run: func(m *Model) tea.Cmd {
		if !m.termOpen() {
			return nil
		}

		return m.toggleTerminal()
	}})
}

// dirtyEditors counts the open editors with unsaved text, in every group.
func (m *Model) dirtyEditors() (n int) {
	m.eachGroup(func() {
		n += b2i(m.pv.dirty())
		for _, e := range m.editors {
			if e.dirty() && e.id() != m.pv.id() {
				n++
			}
		}
	})

	return n
}

// saveAll writes every editor that has unsaved text, the open one included.
// Untitled buffers are skipped — a bulk save cannot stop to ask where each
// one goes — and stay safe as drafts.
func (m *Model) saveAll() {
	m.eachGroup(func() {
		if m.pv.dirty() && !m.pv.untitled() && m.pv.buf != nil {
			_ = m.pv.buf.save(m.pv.path, false) // best effort on the way out
		}

		for _, e := range m.editors {
			if e.dirty() && !e.untitled() && e.buf != nil {
				_ = e.buf.save(e.path, false) // best effort on the way out
			}
		}
	})
}

// toggleSidebar is ⌃b: the panel folded away, or back; on a narrow screen,
// where it lies over the main area, it opens with the keyboard in it.
func (m *Model) toggleSidebar() tea.Cmd {
	switch {
	case !m.narrow():
		m.hidden = !m.hidden
		m.fixFocus()

	case m.focus == onSide:
		m.focus = onMain
	default:
		m.focus = onSide
	}

	return m.fetchScreen()
}

// focusSidebar puts the keyboard in the panel, unhidden.
func (m *Model) focusSidebar() tea.Cmd {
	m.hidden, m.focus = false, onSide

	return m.fetchScreen()
}

// openTerminalPanel shows the terminal, without closing it when it is
// already there.
func (m *Model) openTerminalPanel() tea.Cmd {
	if m.termOpen() {
		return nil
	}

	return m.toggleTerminal()
}

// toggleRendered is ⌃⇧v: Markdown as source or rendered.
func (m *Model) toggleRendered() tea.Cmd {
	if !m.showsPreview() || m.pv.kind != pvFile || !isMarkdown(m.pv.path) {
		return flash("open a Markdown file first", true)
	}

	return m.pv.toggleMarkdown(m, 1)
}

// tab is one view chip of the activity bar.
type tab struct {
	v            view
	x, w, chipW  int
	label, badge string
}

// barPad is the air on each side of an activity bar icon, so the icon is
// centered in a chip an odd number of cells wide; a word label, without
// icons, is wide enough with less.
func barPad() string {
	if iconsNerd {
		return "  "
	}

	return " "
}

// tabs are the panel's views as its activity bar shows them; Search has no
// chip of its own, it is in the Files one.
func (m *Model) tabs() []tab {
	build := func(short bool, pad string, gap int) []tab {
		var out []tab

		x := 1

		for _, v := range []view{viewAgents, viewFiles, viewGit} {
			label := viewIcon(v).s()
			if short {
				label = viewIcon(v).short()
			}

			t := tab{v: v, x: x, label: pad + label + pad}
			if c := m.attentionCount(); v == viewAgents && c > 0 {
				t.badge = fmt.Sprintf("•%d", c)
			}

			t.chipW = ansi.StringWidth(t.label)
			t.w = t.chipW + ansi.StringWidth(t.badge)
			x += t.w + gap
			out = append(out, t)
		}

		return out
	}
	// Chips tighten, one cell of air, then none between them, then none
	// around the icon, and text labels shrink to their initials: every view
	// keeps its chip down to the narrowest panel.
	var out []tab

	for i, l := range []struct {
		pad string
		gap int
	}{{barPad(), 1}, {" ", 1}, {" ", 0}, {"", 1}} {
		out = build(i > 0, l.pad, l.gap)
		if n := len(out); out[n-1].x+out[n-1].w <= m.sideRect().w {
			break
		}
	}

	return out
}

// titleAction is a hover button at the right end of a view header; its tip
// names it and its key.
type titleAction struct {
	label, tip string
	x, w       int
	hot        bool // under the mouse
	run        func(m *Model) tea.Cmd
}

// ponytail: terminals send no "mouse left" event, so header actions show for
// a few seconds after mouse activity over the sidebar, like herdr-sidebar.
const actionsLinger = 3 * time.Second

// headerActions lays the buttons out over the view's body width and
// hit-tests the mouse in the same space.
func (m *Model) headerActions(v view, w int) []titleAction {
	rc := m.sideRect()
	if time.Since(m.mouseAt) > actionsLinger || m.mouseX < rc.x || m.mouseX >= rc.x+rc.w {
		return nil
	}

	w = min(w, rc.w)
	mx := m.mouseX - rc.x

	var acts []titleAction

	add := func(g glyph, tip string, run func(*Model) tea.Cmd) {
		acts = append(acts, titleAction{label: " " + g.s() + " ", tip: tip, run: run})
	}

	switch v {
	case viewFiles:
		add(icNewFile, "New File…  n", func(m *Model) tea.Cmd { return m.ex.action("n")(m) })
		add(icNewDir, "New Folder…  N", func(m *Model) tea.Cmd { return m.ex.action("N")(m) })
		add(icRefresh, "Refresh  r", func(m *Model) tea.Cmd { return m.ex.reread(m) })
		add(icCollapse, "Collapse All  C", func(m *Model) tea.Cmd { m.ex.collapseAll(m); return nil })

	case viewGit:
		add(icBranch, "Checkout to…  B", m.scm.branchPicker)
		add(icCheck, "Commit  C", m.scm.commit)
		add(icRefresh, "Refresh  r", func(m *Model) tea.Cmd { return m.refreshGit() })
		add(icCollapse, "Collapse All", m.scm.collapseAll)

	case viewSearch:
		add(icRefresh, "Rerun Search  ^r", m.sr.restart)
		add(icClearAll, "Clear Results  x", func(m *Model) tea.Cmd { m.sr.query.Reset(); m.sr.clear(); return nil })
		add(icCollapse, "Collapse All  C", func(m *Model) tea.Cmd { m.sr.collapseAll(); return nil })

	case viewAgents:
		add(icAdd, "New Session…  n", func(m *Model) tea.Cmd { return m.ag.newSession(m, m.ag.selected(m)) })
		add(icResume, "Resume Session…", func(m *Model) tea.Cmd { return m.ag.resume(m, m.ag.selected(m)) })
		add(icWorktree, "New Worktree…  w", func(m *Model) tea.Cmd { return m.ag.newWorktree(m, m.ag.selected(m)) })
		add(icFind, "Search  ^f", func(m *Model) tea.Cmd { return m.startFilter(viewAgents) })
		add(icRefresh, "Refresh  r", func(*Model) tea.Cmd { return tea.Batch(loadState(), loadWorkspaces(), loadSessions()) })
	}

	x := w
	for i := len(acts) - 1; i >= 0; i-- {
		acts[i].w = ansi.StringWidth(acts[i].label)
		x -= acts[i].w
		acts[i].x = x
		acts[i].hot = m.mouseY == actH && mx >= x && mx < x+acts[i].w
	}

	return acts
}

// viewTip names view v and its key, for its activity bar chip.
func viewTip(v view) string { return strings.TrimSpace(viewTitles[v] + "  " + showKeys[v]) }

// tipWakeMsg wakes View once the pointer has rested tipDelay, for the tip of
// the button under it, and again at actionsLinger, when the tip goes with
// the header actions; due is when it was sent for.
type tipWakeMsg struct{ due time.Time }

// motionGap is the least time between the frames mouse motion draws. Bubble
// Tea draws after every message but puts at most 60 frames a second on the
// terminal, and a pointer dragged fast sends a motion per cell crossed, so
// drawing each one queues them up and the drag trails the pointer. Tests set
// it to 0: every motion draws.
var motionGap = time.Second / 60

// redrawMsg draws the frame motion skipped, the pointer where it stopped.
type redrawMsg struct{}

// tipShown reports whether the pointer has rested long enough for a tip, or
// just moved on from one, as VS Code's toolbars show the next at once; and
// not so long that it should be gone, nor since a key or a click: a tip
// never sits over what is typed.
func (m *Model) tipShown() bool {
	d := time.Since(m.mouseAt)

	return m.mouseAt.After(m.tipOff) && d < actionsLinger && (d >= tipDelay || time.Since(m.tipSeen) < tipDelay)
}

// tipLater wakes View at the next of those moments, unless a wake on its way
// comes first: one moving on to another button comes sooner than the one
// taking the last tip down.
func (m *Model) tipLater() tea.Cmd {
	var due time.Time

	switch d := time.Since(m.mouseAt); {
	case !m.mouseAt.After(m.tipOff): // put away until the pointer moves
		return nil
	case d < tipDelay:
		due = m.mouseAt.Add(tipDelay)
	case d < actionsLinger:
		due = m.mouseAt.Add(actionsLinger)
	default:
		return nil
	}

	if !m.tipDue.IsZero() && !due.Before(m.tipDue) {
		return nil
	}

	m.tipDue = due

	return tea.Tick(time.Until(due), func(time.Time) tea.Msg { return tipWakeMsg{due} })
}

// switchWorkspace opens path: the sidebar views, the session and the
// editors it had open follow. The command saves the editors of the workspace
// left behind and loads the one that was active in the new one.
func (m *Model) switchWorkspace(path string) tea.Cmd {
	if path == m.ws {
		return m.ag.reveal(m, path)
	}

	saved := tea.Batch(m.saveEditors(), m.saveTerm(), m.saveDrafts()) // the panel's too
	m.savedDrafts = nil
	open := m.termOpen()

	m.ws = path
	m.ex.setRoot(m, path)
	m.scm.reset()
	m.sr.clear()
	m.probs, m.refs = nil, nil
	m.lsps.reset(path) // the servers belong to the workspace they indexed
	m.dropDiags()
	m.editors, m.edIdx, m.nav, m.navAt = nil, -1, nil, -1 // editors of another worktree
	m.pv.close(m)                                         // a preview from another worktree would be misleading

	if s := m.session(m.sess); s == nil || s.Workspace != path {
		m.sess = ""
		for _, s := range m.mainSessions() {
			if s.Workspace == path {
				m.sess = s.ID
				break
			}
		}

		m.term = term{}
	}

	unfolded := m.ag.reveal(m, path) // once the session it shows is on screen: an asleep one takes its project on top

	restored := m.restoreEditors()
	// A session over the editor is what shows, the tabs waiting in the strip.
	m.preview = m.preview && m.sess == ""
	// The panel as this workspace left it: open or shut, maximized or not,
	// on the tab and the shell it showed.
	m.savedTerm, m.tv.id, m.tv.term = m.st.Terminals[path], "", term{}
	m.termMax = m.savedTerm.Max && m.termOpen()
	m.ptab = panelTab(max(slices.Index(panelIDs, m.savedTerm.Panel), 0))

	if open != m.termOpen() && m.w > 0 { // New switches before the window has a size
		m.resize()
		m.fixFocus()
	}

	return tea.Batch(saved, unfolded, restored, m.loadDrafts(), m.ensureTerm())
}

// nextTab is the session a closed tab hands its focus to: the tab left of it,
// else the one right of it, in the strip it was in; "" when it was the last
// one, which closes the strip with it. left is the session list that remains.
func nextTab(tabs []proto.Session, id string, left []proto.Session) string {
	alive := func(s proto.Session) bool {
		return slices.ContainsFunc(left, func(o proto.Session) bool { return o.ID == s.ID })
	}

	i := slices.IndexFunc(tabs, func(s proto.Session) bool { return s.ID == id })
	if i < 0 {
		return ""
	}

	for j := i - 1; j >= 0; j-- {
		if alive(tabs[j]) {
			return tabs[j].ID
		}
	}

	for j := i + 1; j < len(tabs); j++ {
		if alive(tabs[j]) {
			return tabs[j].ID
		}
	}

	return ""
}

func (m *Model) switchSession(id string) tea.Cmd {
	s := m.session(id)
	if s == nil {
		return nil
	}

	m.acknowledge(id) // clicked: its state is seen

	if m.showsSession() { // shown without a tab, as a worktree or a restart brings one back: it keeps one
		m.openSessTab(m.sess)
	}

	switched := m.switchWorkspace(s.Workspace)
	if p := m.holder(id); p != nil { // its tab is in another group: that one shows it
		switched = tea.Batch(switched, m.focusGroup(p))
	}

	for _, p := range m.grid.leaves() {
		if p != m.cur && p.g.sess == id { // behind another group's files, tabless: it comes here
			p.g.sess, p.g.term = "", term{}
		}
	}

	if m.sess != id { // the workspace's groups came back with another in front
		m.term = term{}
	}

	m.sess, m.preview = id, false
	m.openSessTab(id)

	return tea.Batch(switched, m.ensureTerm(), m.fetchScreen(), m.refreshGit(), m.wake(id))
}

func (m *Model) session(id string) *proto.Session {
	for i := range m.sessions {
		if m.sessions[i].ID == id {
			return &m.sessions[i]
		}
	}

	return nil
}

func (m *Model) workspace(path string) *proto.Workspace {
	for i := range m.wss {
		if m.wss[i].Path == path {
			return &m.wss[i]
		}
	}

	return nil
}

// showsPreview reports whether the main area draws the preview.
func (m *Model) showsPreview() bool {
	return m.pv.kind != "" && (m.sess == "" || m.preview)
}

// showsSession reports a session filling the main area.
func (m *Model) showsSession() bool { return m.sess != "" && !m.preview }

// Update owns every message: keys and mouse, the daemon's events, and what
// the commands it started send back.
// Update handles msg, then starts a text effect on whatever it changed.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseMsg, tea.PasteMsg: // someone is looking: git is read every tick again
		m.gitAwake()
	}

	if _, ok := msg.(tea.KeyPressMsg); ok { // what a key changed, the user saw change
		m.ag.before.at = time.Time{}
	}

	_, cmd := m.update(msg)
	cmd = tea.Batch(cmd, m.prune())

	m.ag.hold(m)

	m.noteDiags()
	m.noteOpened()

	m.still = stillEvent(msg)

	_, motion := msg.(tea.MouseMotionMsg)
	_, redraw := msg.(redrawMsg)

	keep := motion || redraw // what lies under a drag changes with anything but its motion
	if m.base != nil && m.base.key.md != nil {
		_, keep = msg.(tea.KeyPressMsg) // under a modal, with anything but a key it takes
	}

	if !keep {
		m.base = nil
	}

	return m, tea.Batch(cmd, m.noteEdits(), m.noteGutter(), m.motionFrame(msg))
}

// noteOpened puts the session on screen first in opened, however it got
// there: a switch, a worktree entered, a tab moved, a group focused.
func (m *Model) noteOpened() {
	if !m.showsSession() || len(m.opened) > 0 && m.opened[0] == m.sess {
		return
	}

	m.opened = slices.Insert(slices.DeleteFunc(m.opened, func(id string) bool { return id == m.sess }), 0, m.sess)
}

// motionFrame keeps mouse motion to a frame per motionGap: a motion sooner
// than that after the last frame gets it again, and the frame after it
// comes once the gap is over.
func (m *Model) motionFrame(msg tea.Msg) tea.Cmd {
	wait := motionGap - time.Since(m.drawnAt)
	if _, ok := msg.(tea.MouseMotionMsg); !ok || m.drawn == nil || wait <= 0 {
		return nil
	}

	m.still = true
	if m.redrawDue {
		return nil
	}

	m.redrawDue = true

	return tea.Tick(wait, func(time.Time) tea.Msg { return redrawMsg{} })
}

// stillEvent reports a daemon event whose handling only asks for what
// changed: the screen stays as it was until the answer arrives, so View
// gives the last frame again. Bubble Tea draws after every message, and a
// busy session sends one of these before each of its screens.
func stillEvent(msg tea.Msg) bool {
	e, ok := msg.(eventMsg)

	return ok && (e.Kind == "screen" || e.Kind == "state" || e.Kind == "sessions" || e.Kind == "workspaces")
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.termH = msg.Width, msg.Height
		m.resize()
		m.fixFocus()

		if md := m.modal; md != nil && md.setTab != nil { // quick open cuts its lines of text to the box anew
			_ = md.setTab(m, md.tab) // the same query: nothing to search
		}

		return m, tea.Batch(m.fetchScreen(), m.kitty.ask()) // a new font size resizes the window too

	case uv.KittyGraphicsEvent, uv.CellSizeEvent:
		askFile := m.kitty.askFile(msg)
		if m.kitty.answered(msg) {
			cmd := tea.Batch(askFile, m.fetchScreen())
			m.eachGroup(func() { cmd = tea.Batch(cmd, m.pv.showImage(m)) }) // an image file opened before the terminal answered

			return m, cmd
		}

		return m, askFile

	case tea.KeyboardEnhancementsMsg:
		m.ambiguous = !msg.SupportsKeyDisambiguation()
		return m, nil

	case tea.ModeReportMsg: // what Bubble Tea switches its width method on
		if msg.Mode == ansi.ModeUnicodeCore && (msg.Value == ansi.ModeSet || msg.Value == ansi.ModeReset || msg.Value == ansi.ModePermanentlySet) {
			m.graphemes = true
		}

		return m, nil

	case tea.BackgroundColorMsg:
		m.dark, m.bg = msg.IsDark(), hexColor(msg.Color) // the palette follows it
		m.look()
		m.scm.styleInput(m.dark)
		m.pv.raw = ""

		return m, m.pv.load(m)

	case tea.ForegroundColorMsg:
		m.fg = hexColor(msg.Color)
		return m, nil

	case blinkMsg:
		if !m.wantsBlink() {
			m.blinking, m.blinkOn = false, false
			return m, nil
		}

		m.blinkOn = !m.blinkOn

		return m, blinkTick()

	case redrawMsg:
		m.redrawDue = false
		return m, nil

	case relistedMsg:
		m.ex.relisted(m, msg)

		return m, nil

	case tickMsg:
		m.ex.rebuild(m)
		m.scm.fit(m) // the box learns its width when drawn: a resize rewraps it
		cmds := []tea.Cmd{tick(), m.blink(), m.tickGit(), m.ex.relist(m), m.scm.saveDraft(m), m.saveWorkspace(), m.saveEditors(), m.saveTerm(), m.saveDrafts()}
		m.eachGroup(func() { cmds = append(cmds, m.pv.reloadIfLive(m)) }) // what every group shows
		// ponytail: other projects' branches come back every 30 s, one git call
		// per project, three with two linked branches or more (git.Forks);
		// watch their HEADs if that lags.
		m.ticks++
		if m.ticks%15 == 0 {
			cmds = append(cmds, loadWorkspaces())
		}
		// A session on screen is in use though it prints nothing: asked for
		// now and then, the daemon sees it viewed and leaves it awake, and
		// tells an app that starts that its images are drawn.
		if m.ticks%15 == 0 && (m.st.Settings.Sleep > 0 || m.kitty.on) {
			cmds = append(cmds, m.fetchScreen())
		}

		if m.filters[viewFiles].on && time.Since(m.index.at) > 10*time.Second {
			cmds = append(cmds, m.loadIndex())
		}

		return m, tea.Batch(cmds...)

	case eventMsg:
		if s := m.session(msg.ID); msg.Kind == "screen" && s != nil && s.Workspace == m.ws { // it may be editing the worktree
			m.gitAwake()
		}

		return m, tea.Batch(waitEvent(m.events), m.onEvent(proto.Event(msg)))

	case disconnectedMsg:
		m.events = nil
		m.flash("daemon disconnected, reconnecting…", true)

		return m, reconnect()

	case reconnectMsg:
		if msg.err != nil {
			return m, reconnect()
		}

		m.events = msg.ch
		m.flash("reconnected", false)

		return m, tea.Batch(waitEvent(m.events), loadState(), loadWorkspaces(), loadSessions(), loadHosts(), m.fetchScreen())

	case draftsMsg:
		return m, m.onDrafts(msg)
	case stateMsg:
		still, active := m.ag.anchor(m), m.st.Active
		m.st, m.profileOn = proto.State(msg), nil

		still() // another TUI's pin adds rows above it
		m.look()
		m.resize()
		m.syncWrap()
		m.ex.rebuild(m)
		m.scm.build(m)
		m.fixFocus()

		return m, tea.Batch(m.syncTabs(), m.movedProfile(active))

	case updateMsg:
		return m, m.onUpdate(proto.Update(msg))

	case usageMsg:
		return m, m.onUsage(proto.Usage(msg))
	case workspacesMsg:
		still := m.ag.anchor(m)
		m.wss = msg

		still()

		return m, nil

	case hostsMsg:
		for _, h := range msg { // one lost says so: its sessions leave the list until it is back
			if h.State == "unreachable" && slices.ContainsFunc(m.hosts, func(was proto.Host) bool { return was.Name == h.Name && was.State == "connected" }) {
				m.flash(h.Name+" unreachable: "+h.Error, true)
			}
		}

		m.hosts = msg

		return m, nil

	case foundMsg:
		m.found = msg

		if m.modal != nil && m.modal.title == addMachineTitle { // the picker lists what was found since it opened
			m.modal.items = m.modal.build(m)
			m.modal.refilter()
		}

		return m, nil

	case addedMsg:
		return m, m.onAdded(msg)
	case madeThereMsg:
		if msg.err != nil {
			return m, flash(msg.err.Error(), true)
		}

		return m, m.newSession(msg.path, msg.agent, msg.cmd)

	case sessionsMsg:
		var next string

		alive := func(id string) bool {
			return slices.ContainsFunc(msg, func(s proto.Session) bool { return s.ID == id })
		}

		for _, p := range m.grid.leaves() {
			if p != m.cur {
				p.g.forget(alive)
			}
		}

		switch prev := m.session(m.sess); {
		case prev == nil || alive(prev.ID):
		case m.carrying[prev.ID] != "": // gone here as it arrives there: onHostCarried shows it where it runs
			m.sess, m.term = "", term{}
		default:
			m.flash(sessionName(*prev)+" session closed", false)
			// Before the list is replaced: a closed session hands over to one
			// of the space.
			next = nextTab(m.spaceSessions(), m.sess, msg)

			m.sess, m.term = "", term{}
		}

		termNext := ""
		if m.tv.id != "" {
			termNext = nextTab(m.termSessions(), m.tv.id, msg)
		}

		cmd := m.sound(m.soundFor(msg))
		still, prev := m.ag.anchor(m), m.sessions

		if slices.ContainsFunc(m.ag.killed, func(id string) bool { return m.session(id) != nil && !alive(id) }) {
			m.ag.kept, m.ag.killed = nil, nil
		}

		m.sessions, m.profileOn = msg, nil
		m.ag.noteWoken(m, prev)

		still()

		if m.showsSession() { // what the focused group shows is seen as it changes; another group's pulses on its frame
			m.acknowledge(m.sess)
		}

		cmd = tea.Batch(cmd, m.blink())
		if next != "" && m.holder(next) == nil { // a tab closed with others left: the neighbour takes over
			cmd = tea.Batch(cmd, m.switchSession(next))
		}

		if m.tv.id != "" && m.session(m.tv.id) == nil { // the panel's shell is gone
			m.tv.id, m.tv.term = "", term{}
			if termNext != "" {
				m.tv.id = termNext
			} else if m.termOpen() && m.ptab == ptTerm { // the last shell closed: so does the panel showing it
				return m, tea.Batch(cmd, m.toggleTerminal())
			}
		}

		return m, cmd

	case screenMsg:
		return m, tea.Batch(m.kitty.draw(&msg), m.onScreen(msg))
	case wokeMsg:
		delete(m.waking, msg.id)

		if msg.err != nil {
			return m, flash("session.wake: "+msg.err.Error(), true)
		}

		return m, tea.Batch(loadSessions(), m.fetchScreen())

	case termTextMsg:
		return m, m.onTermText(msg)
	case gitMsg:
		m.gitBusy, m.gitNext = false, time.Now().Add(10*msg.took)
		if msg.ws != m.ws {
			return m, m.refreshGit()
		}

		var cmd tea.Cmd

		if m.onGitSeen(msg) { // what every group shows may read differently now
			m.eachGroup(func() { cmd = tea.Batch(cmd, m.pv.reloadIfLive(m)) })
		}

		m.ex.deco = msg.deco
		m.scm.onGit(m, msg)

		if w := m.workspace(m.ws); w != nil {
			// A checkout in a shell leaves the worktree list behind: the tree,
			// the tabs and the session header would name the old branch.
			if st, ok := msg.status[m.ws]; ok && st.Branch != w.Branch && st.Branch != m.branchSeen {
				m.branchSeen = st.Branch
				cmd = tea.Batch(cmd, loadWorkspaces())
			}
		}

		return m, tea.Batch(cmd, m.syncDiags())

	case diagMsg:
		return m, m.onDiags(msg)
	case diagTickMsg:
		return m, m.onDiagTick(int(msg))
	case diagFailMsg:
		m.warnDiag(msg)
		return m, nil

	case diagOKMsg:
		delete(m.diagFailed, string(msg))
		return m, nil

	case diagSyncedMsg:
		return m, m.onDiagSynced(msg)

	case changeStagedMsg:
		return m, m.onChangeStaged(msg)

	case gutterMsg:
		if p := &m.pv; p.path == msg.path && p.chgKey == msg.key {
			p.changes, p.chg = msg.changes, msg.chg

			m.followQuickDiff()
		}

		return m, nil

	case problemsMsg:
		if msg.live {
			if m.problemsOpen() {
				if m.probs != nil {
					msg.pk.follow(m.probs)
				} else { // the tab shown with no list yet: built as showPeek builds it
					msg.pk.build()
					msg.pk.l.sel = min(1, len(msg.pk.rows)-1)
				}

				m.probs = msg.pk
			}

			return m, nil
		}

		return m, m.showPeek(msg.pk)

	case searchTickMsg:
		return m, m.sr.onTick(m, int(msg))
	case searchMsg:
		return m, m.sr.onResult(msg)
	case quickTickMsg:
		return m, msg.q.onTick(m, msg.gen)
	case quickTextMsg:
		return m, msg.q.onText(m, msg.searchMsg)

	case refsMsg:
		m.scm.onRefs(m, msg)

		return m, nil

	case remotesMsg:
		return m, m.scm.onRemotes(m, msg)
	case lspMsg:
		return m, m.onLSP(msg)
	case symbolsMsg:
		return m, m.openSymbols(msg)
	case compTickMsg:
		return m, m.onCompTick(msg)
	case compMsg:
		m.pv.onComp(msg)
		return m, nil

	case hoverTickMsg:
		return m, m.askHover(msg.seq)
	case hoverMsg:
		return m, m.onHover(msg)
	case sigMsg:
		m.pv.onSig(msg)
		return m, nil

	case actionsMsg:
		return m, m.onActions(msg)
	case appliedMsg:
		return m, m.onApplied(msg)
	case scmMsg, modalMsg, stageMsg, pastMsg:
		return m, m.scm.onMsg(m, msg)
	case previewMsg:
		var image tea.Cmd

		m.eachGroup(func() { // the group showing it, which need not have the keyboard
			if m.pv.id() == msg.key {
				m.pv.onLoad(m, msg)
				image = tea.Batch(image, m.pv.showImage(m))
			}
		})

		return m, tea.Batch(m.syncTabs(), image) // a file opened for the first time tells its indentation now

	case imageMsg:
		m.eachGroup(func() {
			if m.pv.kind == pvFile && m.pv.path == msg.path && m.pv.bin {
				m.pv.img = msg.img
			}
		})

		return m, tea.Raw(m.kitty.write(msg.commands))

	case indexMsg:
		m.onIndex(msg)

		if msg.query != "" {
			return m, m.openQuery(msg)
		}

		return m, nil

	case quickFilesMsg:
		m.onIndex(msg.indexMsg)
		msg.q.onFiles(m, msg.files)

		return m, nil

	case newSessionMsg:
		return m, m.onNewSession(proto.Session(msg))
	case besideMsg:
		return m, m.showBeside(proto.Session(msg))
	case newWorkspaceMsg:
		return m, m.onNewWorkspace(proto.Workspace(msg))
	case sessionWorktreeMsg: // switched there first, then the harness of its session
		return m, tea.Batch(m.onNewWorkspace(proto.Workspace(msg)), m.harnessPicker(msg.Path))
	case focusSessionMsg:
		m.focus = onMain
		return m, m.switchSession(string(msg))

	case hostCheckedMsg:
		return m, m.onHostChecked(msg)
	case hostCarriedMsg:
		return m, m.onHostCarried(msg)

	case pasteMsg:
		m.inputs <- proto.InputParams{ID: msg.id, Paste: msg.text}

		return m, nil

	case flashMsg:
		m.flash(msg.text, msg.err)
		return m, nil

	case fileOpMsg:
		if i := slices.Index(m.ex.clip, msg.moved); msg.moved != "" && i >= 0 { // a moved entry is pasted once, as in VS Code
			m.ex.clip = slices.Delete(m.ex.clip, i, i+1)
			m.ex.cut = len(m.ex.clip) > 0
		}

		m.ex.forget() // a host's folders show it
		m.ex.reveal(m, msg.path)

		return m, tea.Batch(flash(msg.text, false), m.refreshGit())

	case sendMsg:
		return m, m.askSend(msg.host, msg.paths, msg.start)

	case uploadTickMsg:
		if m.up == nil {
			return m, nil
		}

		return m, uploadTick()

	case uploadedMsg:
		if m.up == msg.up {
			m.up = nil
		}

		if msg.up.cancelled {
			return m, flash(msg.up.what+" not sent to "+msg.up.host+": cancelled", false)
		}

		return m, func() tea.Msg { return msg.msg }

	case tea.KeyPressMsg:
		m.tipOff = time.Now()

		k, ok := m.unspill(msg)
		if !ok {
			return m, nil
		}

		return m, m.key(k)

	case tea.PasteMsg:
		return m, m.paste(msg)
	case tea.MouseMsg:
		cmd := m.mouse(msg)
		if _, moved := msg.(tea.MouseMotionMsg); !moved { // a click's release, or the wheel, too
			m.tipOff = time.Now()
		}

		return m, tea.Batch(cmd, m.trackSash(), m.tipLater())

	case sashMsg: // the pointer has rested: View lights the sash
		return m, nil
	case tipWakeMsg: // the pointer has rested: View shows the tip under it, or takes it down
		if msg.due.Equal(m.tipDue) {
			m.tipDue = time.Time{}
		}

		return m, m.tipLater()
	}
	// Other input messages.
	var cmds []tea.Cmd

	if m.modal != nil && m.modal.hasInput() {
		cmd := m.modal.input.Update(msg)
		cmds = append(cmds, cmd)
	}

	if m.scm.input.Focused() {
		var cmd tea.Cmd

		m.scm.input, cmd = m.scm.input.Update(msg)
		cmds = append(cmds, cmd)
	}

	for _, in := range []*textBox{&m.sr.query, &m.sr.include} {
		if in.Focused() {
			cmd := in.Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	for i := range m.filters {
		if m.filters[i].editing {
			cmd := m.filters[i].input.Update(msg)
			cmds = append(cmds, cmd)
		}
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) paste(msg tea.PasteMsg) tea.Cmd {
	var cmd tea.Cmd

	t, id := m.focusedTerm()

	switch {
	case m.modal != nil && m.modal.form != nil:
		cmd = m.modal.form.paste(msg)
	case m.modal != nil && m.modal.hasInput():
		md, before := m.modal, m.modal.input.Value()
		cmd = md.input.Update(msg)
		cmd = tea.Batch(cmd, md.typed(m, before)) // as typed: quick open searches a pasted query

	case t != nil && t.find.editing: // the terminal's find, not its shell, nor a file's find left open
		cmd = t.find.input.Update(msg)
		cmd = tea.Batch(cmd, t.search(m, id, 2))

	case m.pv.find.editing && m.pv.repl.Focused():
		cmd = m.pv.repl.Update(msg)
	case m.pv.find.editing:
		cmd = m.pv.find.input.Update(msg)
		m.pv.refind(m)

	case m.focus == onMain && m.showsPreview() && m.pv.editable():
		a, z, ok := m.pv.selection()
		if !ok {
			a, z = m.pv.at(), m.pv.at()
		}

		cmd = m.pv.edit(m, a, z, msg.Content)

	case m.scm.input.Focused():
		m.scm.input, cmd = m.scm.input.Update(msg)
		m.scm.fit(m)

	case m.sr.editing():
		in := &m.sr.query
		if m.sr.include.Focused() {
			in = &m.sr.include
		}

		cmd = in.Update(msg)
		cmd = tea.Batch(cmd, m.sr.restart(m))

	case m.focus == onMain && m.showsSession():
		m.term.scroll, m.term.sized = 0, termSize{}
		cmd = m.pasteTo(m.sess, msg.Content)

	case m.termFocused() && m.tv.id != "":
		m.tv.scroll, m.tv.sized = 0, termSize{}
		cmd = m.pasteTo(m.tv.id, msg.Content)

	case m.focus != onMain:
		v, ok := m.side, m.focus == onSide
		dropped := droppedPaths(msg.Content)

		switch {
		case ok && m.filters[v].editing:
			cmd = m.filters[v].input.Update(msg)
			m.refilter(v)

		case ok && v == viewFiles && dropped != nil: // a terminal drops files as their paths
			cmd = m.ex.drop(m, dropped)

		case ok && v == viewFiles: // a terminal that turns ^v into a paste
			if a := m.ex.action("ctrl+v"); a != nil {
				cmd = a(m)
			}
		}
	}

	return cmd
}

// pasteTo pastes text into session id. Into a host's, a drop of local
// files goes there first: a terminal drops a file as its path, which the
// host would not find. Its paths are then pasted as the host has them.
func (m *Model) pasteTo(id, text string) tea.Cmd {
	host, rid := proto.SplitHost(id)
	paths := droppedPaths(text)

	if host == "" || paths == nil {
		m.inputs <- proto.InputParams{ID: id, Paste: text}

		return nil
	}

	home := ""

	for _, h := range m.hosts {
		if h.Name == host {
			home = h.Home
		}
	}

	if home == "" {
		return flash(host+" is not reached: its files cannot go there", true)
	}

	dir := home + "/.cache/pando/drop/" + rid // its home, not /tmp another user there can take first
	upload := func(ctx context.Context, sent *atomic.Int64) tea.Msg {
		if err := sendFiles(ctx, host, dir, paths, sent); err != nil {
			return flashMsg{"drop to " + host + ": " + err.Error(), true}
		}

		there := make([]string, len(paths))
		for i, p := range paths {
			there[i] = shellWord(dir + "/" + filepath.Base(p))
		}

		return pasteMsg{id: id, text: strings.Join(there, " ")}
	}

	return func() tea.Msg {
		// A path the host has too is its own: one copied from its screen
		// and pasted back, the same project at the same place after a move.
		tests := make([]string, len(paths))
		for i, p := range paths {
			tests[i] = "test -e " + proto.Quote(p)
		}

		if proto.SSH(host, strings.Join(tests, " && ")).Run() == nil {
			return pasteMsg{id: id, text: text}
		}

		return sendMsg{host: host, paths: paths, start: func(m *Model) tea.Cmd { return m.send(host, paths, upload) }}
	}
}

// pasteMsg is text to paste into session id, once what it names is there.
type pasteMsg struct{ id, text string }

// droppedPaths are the files a terminal's drop pasted as text: absolute
// paths of regular files here, each shell-quoted or a file:// URL, and
// nothing else; nil for any other text.
func droppedPaths(text string) []string {
	words, ok := shellWords(text)
	if !ok || len(words) == 0 {
		return nil
	}

	for i, w := range words {
		if u, ok := strings.CutPrefix(w, "file://"); ok {
			w, _ = url.PathUnescape(u)
		}

		if !filepath.IsAbs(w) {
			return nil
		}

		// A folder is no drop: a path pasted as text, / or a whole
		// repository, would otherwise go to the host entire.
		if fi, err := os.Stat(w); err != nil || !fi.Mode().IsRegular() {
			return nil
		}

		words[i] = w
	}

	return words
}

// shellWords splits s into words as a POSIX shell would, quotes and
// backslashes taken away; false for a quote left open.
func shellWords(s string) ([]string, bool) {
	var (
		out   []string
		word  strings.Builder
		in    bool // a word is open, maybe still empty: ''
		quote rune
		esc   bool
	)

	for _, c := range s {
		switch {
		case esc:
			word.WriteRune(c)

			esc = false

		case quote != 0 && c == quote:
			quote = 0
		case quote == '\'':
			word.WriteRune(c)
		case c == '\\':
			esc, in = true, true
		case quote != 0:
			word.WriteRune(c)
		case c == '\'' || c == '"':
			quote, in = c, true

		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if in {
				out = append(out, word.String())
				word.Reset()
			}

			in = false

		default:
			word.WriteRune(c)

			in = true
		}
	}

	if quote != 0 || esc {
		return nil, false
	}

	if in {
		out = append(out, word.String())
	}

	return out, true
}

// shellWord is path as a shell word: as it is when nothing in it needs
// quoting, else single-quoted.
func shellWord(path string) string {
	if path != "" && !strings.ContainsFunc(path, func(c rune) bool {
		return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && !strings.ContainsRune("/._-+@%,:=", c)
	}) {
		return path
	}

	return proto.Quote(path)
}

func reconnect() tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg {
		if err := proto.EnsureDaemon(); err != nil {
			return reconnectMsg{err: err}
		}

		ch, err := proto.Subscribe()

		return reconnectMsg{ch, err}
	})
}

// errLine is the line of a message worth a flash, which is one row: git's
// fatal: line when there is one, then its error: line, else the first.
func errLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for _, prefix := range []string{"fatal: ", "error: "} {
		for _, l := range lines {
			if strings.HasPrefix(l, prefix) {
				return l
			}
		}
	}

	return lines[0]
}

// flash shows text in the status bar for a while: the line of it worth
// reading (errLine), as a git error's stderr would break the bar into rows.
func (m *Model) flash(text string, isErr bool) {
	m.msg, m.msgErr, m.msgAt = errLine(text), isErr, time.Now()
	if isErr { // the whole of it, which the status bar cuts to a line
		m.failed = &failure{title: "Error", out: text}
	}
}

func (m *Model) onEvent(ev proto.Event) tea.Cmd {
	switch ev.Kind {
	case "state":
		return loadState()
	case "workspaces": // a project added or removed changes the state's project list too
		return tea.Batch(loadState(), loadWorkspaces())
	case "sessions":
		return loadSessions()
	case "hosts":
		return loadHosts()
	case "screen":
		return m.fetchSession(ev.ID)

	case "update":
		if u, ok := updateEvent(ev.Data); ok {
			return m.onUpdate(u)
		}

	case "usage":
		var u proto.Usage
		if json.Unmarshal(ev.Data, &u) == nil {
			return m.onUsage(u)
		}

	case "focus":
		var f proto.FocusParams
		if json.Unmarshal(ev.Data, &f) != nil {
			return nil
		}

		var cmds []tea.Cmd
		if f.Workspace != "" && m.workspace(f.Workspace) != nil {
			cmds = append(cmds, m.switchWorkspace(f.Workspace), m.refreshGit())
		}

		if f.Session != "" {
			cmds = append(cmds, loadSessions(), func() tea.Msg { return focusSessionMsg(f.Session) })
		}

		if f.Open != "" {
			cmds = append(cmds, m.openSpec(f.Open))
		}

		return tea.Batch(cmds...)
	}

	return nil
}

type focusSessionMsg string

// unspill undoes what tmux with extended keys makes of an esc a mouse report
// lands behind within escape-time: ⌥esc, then the report as typed text, each
// character running its key. It gives back the esc and says false for the text.
func (m *Model) unspill(k tea.KeyPressMsg) (tea.KeyPressMsg, bool) {
	s := k.String()
	if s == "alt+esc" {
		m.spill = "["
		return tea.KeyPressMsg{Code: tea.KeyEscape}, true
	}

	if len(s) != 1 || !strings.Contains(m.spill, s) {
		m.spill = ""
		return k, true
	}

	switch s {
	case "[":
		m.spill = "<"
	case "<":
		m.spill = "0123456789;Mm"
	case "M", "m":
		m.spill = ""
	}

	return k, false
}

func (m *Model) key(k tea.KeyPressMsg) tea.Cmd {
	if m.modal != nil {
		// The palette and Quick Open replace any modal; a list keeps ⌃p as ↑.
		switch s := k.String(); {
		case s == "ctrl+shift+p" && m.modal.setTab != nil: // quick open: its Actions tab
			return m.modal.setTab(m, qoActions)

		case s == "ctrl+shift+p":
			m.modal.dismiss(m)
			return m.openQuick(qoActions)

		case s == "ctrl+p" && (m.modal.form != nil || m.modal.dialog || m.modal.items == nil):
			m.modal.dismiss(m)
			return m.openQuick(qoAll)
		}

		return m.modal.key(m, k)
	}

	m.fixFocus()

	s, c := k.String(), m.keyContext()
	b, bound := m.bindingFor(c, s)

	// [keys] goes first, so every chord pando takes can be rebound or unbound.
	// A terminal and a text box keep the rest of theirs, as VS Code's do, and
	// get an unbound one back.
	if id, ok := m.st.Settings.Keys[s]; ok && (bound || c&ctxPanels != 0) {
		if id != "" || c&ctxPanels != 0 {
			return m.runCommand(id)
		}

		bound = false
	}

	if bound {
		return b.run(m, s)
	}

	if t, id := m.focusedTerm(); t != nil && t.find.editing {
		return t.findKey(m, id, k)
	}

	if m.focus == onPanel { // a terminal takes every other key, a list its own
		return m.panelKey(k)
	}

	if m.focus == onMain {
		switch {
		case m.showsSession():
			return m.term.key(m, m.sess, k)
		case m.peekH() > 0:
			return m.refs.key(m, k)
		}

		return m.pv.key(m, k)
	}

	v := m.side
	if m.filters[v].editing {
		return m.filterKey(v, k)
	}

	if v == viewGit && m.scm.input.Focused() {
		return m.scm.inputKey(m, k)
	}

	if v == viewSearch && m.sr.editing() {
		return m.sr.inputKey(m, k)
	}

	switch s {
	case "q":
		return m.confirmQuit()
	case "ctrl+c":
		if v != viewFiles { // Explorer's Copy, as VS Code's; q and esc still quit
			return tea.Sequence(m.saveEditors(), m.saveTerm(), m.saveDrafts(), tea.Quit)
		}

	case "ctrl+f":
		if v == viewSearch {
			return m.sr.focus()
		}

		return m.startFilter(v)

	case ",":
		return m.openSettings()

	case "?":
		m.modal = m.helpModal()
		return nil

	case "b":
		return m.toggleSidebar()
	case "<", ">":
		d := 4
		if s == "<" {
			d = -4
		}

		m.setWidth(m.sideRect().w + d)

		return m.saveWidth()

	case "tab":
		if m.sess != "" || m.pv.kind != "" {
			m.focus = onMain
		}

		return nil

	case "esc":
		if m.filters[v].on {
			m.clearFilter(v)
			return nil
		}

		if v == viewFiles && len(m.ex.marked) > 0 {
			m.ex.marked = nil
			return nil
		}

		if m.up != nil { // a drop on its way to a host; a terminal's esc goes to it
			m.up.stop()
			return nil
		}

		return m.back()
	}

	return m.viewKey(v, k)
}

func (m *Model) viewKey(v view, k tea.KeyPressMsg) tea.Cmd {
	switch v {
	case viewFiles:
		return m.ex.key(m, k)
	case viewGit:
		return m.scm.key(m, k)
	case viewSearch:
		return m.sr.key(m, k)
	default:
		return m.ag.key(m, k)
	}
}

func (m *Model) startFilter(v view) tea.Cmd {
	f := &m.filters[v]
	f.on, f.editing = true, true
	cmd := f.input.Focus()

	m.refilter(v)

	if v == viewFiles && (m.index.ws != m.ws || time.Since(m.index.at) > 10*time.Second) {
		return tea.Batch(cmd, m.loadIndex())
	}

	return cmd
}

func (m *Model) clearFilter(v view) {
	var found *agRow // Sessions' row found stays selected in the whole tree
	if v == viewAgents {
		found = m.ag.selected(m)
	}

	f := &m.filters[v]
	f.input.Reset()
	f.input.Blur()
	f.on, f.editing = false, false

	m.refilter(v)

	if found != nil {
		m.ag.follow(m, found)
		m.ag.snap(m)
	}
}

// refilter re-applies view v's query after it changed.
func (m *Model) refilter(v view) {
	switch v {
	case viewFiles:
		m.ex.l.top = 0
		m.ex.rebuild(m)

	case viewGit:
		m.scm.top = 0
		m.scm.build(m)

	default:
		m.ag.l.top = 0
		m.ag.firstHit(m)
	}
}

func (m *Model) filterKey(v view, k tea.KeyPressMsg) tea.Cmd {
	f := &m.filters[v]

	switch k.String() {
	case "esc":
		m.clearFilter(v)
		return nil

	case "enter":
		if v == viewAgents && strings.TrimSpace(f.input.Value()) != "" { // the row found opens
			return m.ag.openHit(m)
		}

		f.editing = false
		f.input.Blur()

		if strings.TrimSpace(f.input.Value()) == "" {
			m.clearFilter(v)
		}

		return nil

	case "up", "down":
		return m.viewKey(v, k)
	}

	before := f.input.Value()

	cmd := f.input.Update(k)
	if f.input.Value() != before {
		m.refilter(v)
	}

	return cmd
}

// stopEditing ends typing in every filter line; the filters stay applied.
func (m *Model) stopEditing() {
	for i := range m.filters {
		m.filters[i].editing = false
		m.filters[i].input.Blur()
	}

	m.sr.blur()
}

// closeEmptyFilters closes every filter line left empty and not typed in: a
// click away dismisses it.
func (m *Model) closeEmptyFilters() {
	for i := range m.filters {
		if f := &m.filters[i]; f.on && !f.editing && f.input.Value() == "" {
			m.clearFilter(view(i))
		}
	}
}

// shiftMouse moves a mouse event's row by dy (the border row above the content).
func shiftMouse(msg tea.MouseMsg, dy int) tea.MouseMsg {
	if dy == 0 {
		return msg
	}

	switch e := msg.(type) {
	case tea.MouseClickMsg:
		e.Y += dy
		return e

	case tea.MouseReleaseMsg:
		e.Y += dy
		return e

	case tea.MouseMotionMsg:
		e.Y += dy
		return e

	case tea.MouseWheelMsg:
		e.Y += dy
		return e
	}

	return msg
}

func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	msg = shiftMouse(msg, -m.bord())
	mo := msg.Mouse()

	m.pointer = mo
	if m.dragBox(msg) {
		return nil
	}

	// A modal owns the pointer: what lies under it keeps the hover it had,
	// the row a right click opened a menu on, as VS Code's context menu does.
	if m.modal != nil {
		return m.modal.mouse(m, msg)
	}

	m.mouseX, m.mouseY, m.mouseAt = mo.X, mo.Y, time.Now()
	m.overBar = barPoint{} // the bar under it, if any, notes it again below
	m.overTab = ""         // so does the tab
	m.overX = ""

	_, click := msg.(tea.MouseClickMsg)
	if m.drag != nil {
		if !click {
			return m.dragMouse(msg)
		}

		m.drag = nil // its release never arrived
	}

	if mo.Y == m.h-1+m.bord() { // the status bar, under the frame
		if click && mo.Button == tea.MouseLeft {
			return m.statusMouse(mo.X)
		}

		return nil
	}

	if m.ruled() == 1 && mo.Y == m.panelH() { // the rule over it
		return nil
	}

	if mo.Y < 0 || mo.Y >= m.h {
		return nil // border rows
	}

	if click {
		defer m.closeEmptyFilters() // after the click lands in the layout it was aimed at

		m.stopEditing()
	}

	side, c := m.layout()

	switch {
	case mo.X < side.w:
		return m.sideMouse(side, msg)
	case mo.X < c.x: // the divider resizes the panel
		if click && mo.Button == tea.MouseLeft {
			m.drag = &drag{kind: dragDivider}
		}

		return nil
	}

	if n := m.termRows(); n > 0 && mo.Y >= m.areaH() {
		if click {
			m.focus = onPanel
			m.scm.input.Blur()
		}
		// y == 0 is its strip, with its tabs and buttons, y == 1 the rule
		// under it, the rest its body; above it the border, the sash.
		switch y := mo.Y - m.panelStripY(); {
		case y < 0:
			if click && mo.Button == tea.MouseLeft {
				m.drag = &drag{kind: dragTerm, y0: mo.Y, h0: m.termRows()}
			}

			return nil

		case y > 1:
			return m.panelMouse(msg, mo.X-c.x, y-termStripH)
		case y == 1, !click, mo.Button != tea.MouseLeft:
			return nil
		}

		return m.panelStripClick(mo.X-c.x, c.w)
	}

	return m.groupMouse(msg, click)
}

// groupMouse is the mouse over the editor groups: a divider between two
// drags, a click gives the group under it the keyboard, the wheel scrolls
// the group under it where it is, and the rest is the active group's.
func (m *Model) groupMouse(msg tea.MouseMsg, click bool) tea.Cmd {
	mo := msg.Mouse()

	var focus tea.Cmd

	if m.tiled() {
		if p := m.splitAt(mo.X, mo.Y); p != nil {
			switch {
			case !click || mo.Button != tea.MouseLeft:
			case m.clicks.double(mo.X, mo.Y):
				return m.evenPair(p)
			default:
				m.drag = &drag{kind: dragGrid, split: p}
			}

			return nil
		}

		switch p := m.paneAt(mo.X, mo.Y); {
		case p == nil || p == m.cur:
		case click:
			focus = m.focusGroup(p)
		case mo.Button == tea.MouseWheelUp || mo.Button == tea.MouseWheelDown:
			var cmd tea.Cmd

			m.within(p, func() { cmd = m.groupMouse(msg, false) })

			return cmd

		default: // hovering another group lights its tab, not the active one's
			m.within(p, func() {
				if m.stripH() > 0 && mo.Y == m.mainY() {
					m.setOver(stripEditor, mo.X-m.mainX())
				}
			})

			return nil
		}
	}

	if click {
		m.focus = onMain
		m.scm.input.Blur()
	}

	x, y0, strip := mo.X-m.mainX(), m.mainY(), m.stripH()
	if strip > 0 && mo.Y == y0 {
		m.setOver(stripEditor, x)
	}

	if strip > 0 && click && mo.Y == y0 && (mo.Button == tea.MouseLeft || mo.Button == tea.MouseMiddle || mo.Button == tea.MouseRight) {
		return tea.Batch(focus, m.stripMouse(x, mo))
	}

	if m.showsSession() {
		return tea.Batch(focus, m.sessionMouse(msg, x, mo.Y-y0-m.headH()-strip, m.mainW()))
	}

	y := mo.Y - y0 - m.headH() - strip
	if ph := m.peekH(); ph > 0 { // the References inline: the text under them is past them
		m.refs.hov = -1

		switch r := m.peekRow(); {
		case y > r && y <= r+ph:
			return tea.Batch(focus, m.refs.mouse(m, msg, x, y-r-1))
		case y > r+ph && y < m.pvH():
			y -= ph
		}
	}

	return tea.Batch(focus, m.pv.mouse(m, msg, x, y))
}

// sessionMouse is the session's screen at body cell (x, y), w cells wide in
// the editor area: the find widget, the scrollbar in the last column, then
// the app.
func (m *Model) sessionMouse(msg tea.MouseMsg, x, y, w int) tea.Cmd {
	if cmd, ok := m.term.findMouse(m, m.sess, msg, x, y, w); ok {
		return cmd
	}

	if x == w-1 && y >= 0 { // the scrollbar
		m.overBar = barPoint{"session", y}

		if _, click := msg.(tea.MouseClickMsg); click && msg.Mouse().Button == tea.MouseLeft {
			return m.barMouse(&m.term, "session", y, msg.Mouse().Y)
		}

		return nil
	}

	return m.term.mouse(m, m.sess, msg, x, y)
}

// sideMouse is the mouse over the panel, at rc: its activity bar, the view's
// header and filter, then the list.
func (m *Model) sideMouse(rc rect, msg tea.MouseMsg) tea.Cmd {
	mo, v := msg.Mouse(), m.side
	_, click := msg.(tea.MouseClickMsg)

	if click {
		m.focus = onSide
	}

	x, y := mo.X-rc.x, mo.Y

	switch {
	case y < actH:
		if !click || mo.Button != tea.MouseLeft {
			return nil
		}

		for _, t := range m.tabs() {
			if x >= t.x && x < t.x+t.w {
				return m.showView(t.v)
			}
		}

		return nil

	case y == actH:
		if !click {
			return nil
		}

		for _, a := range m.headerActions(v, rc.w) {
			if x >= a.x && x < a.x+a.w {
				return a.run(m)
			}
		}

		return nil
	}

	y -= actH + 1
	if m.filters[v].on {
		if y < 3 { // the box and its frame
			if click {
				m.filters[v].editing = true
				cmd := m.filters[v].input.Focus()
				m.clickBox(&m.filters[v].input, x-framedBoxText)

				return cmd
			}

			return nil
		}

		y -= 3
	}

	if v != viewGit && click {
		m.scm.input.Blur()
	}

	if b, ok := m.listBar(v, y); ok && x == rc.w-1 { // the wheel over it scrolls the list, below
		m.overBar = barPoint{b.id, b.row}

		switch {
		case !click:
		case mo.Button != tea.MouseLeft:
			return nil
		default:
			return m.barClick(b.id, b.row, mo.Y-b.row, b.geo, b.to)
		}
	}

	return m.viewMouse(v, msg, x, y)
}

// viewMouse routes a mouse event to view v's body, y counted from its first
// list row.
func (m *Model) viewMouse(v view, msg tea.MouseMsg, x, y int) tea.Cmd {
	switch v {
	case viewFiles:
		return m.ex.mouse(m, msg, y)
	case viewGit:
		return m.scm.mouse(m, msg, x, y)
	case viewSearch:
		return m.sr.mouse(m, msg, x, y)
	default:
		return m.ag.mouse(m, msg, x, y)
	}
}

func (m *Model) dragMouse(msg tea.MouseMsg) tea.Cmd {
	d, mo := m.drag, msg.Mouse()

	_, release := msg.(tea.MouseReleaseMsg)
	if _, motion := msg.(tea.MouseMotionMsg); !motion && !release {
		return nil
	}

	switch d.kind {
	case dragSelect:
		return m.pv.dragTo(m, mo.X, mo.Y, release)
	case dragTerm:
		return m.dragTerm(d, mo.Y, release)
	case dragRow:
		return m.ag.dragRowTo(m, d, mo.Y, release)
	case dragScroll:
		return m.barDragTo(d.bar, mo.X, mo.Y, release)
	case dragStrip:
		return m.dragStripTo(d, mo.X, mo.Y, release)
	case dragGrid:
		return m.dragSplit(d, mo.X, mo.Y, release)
	case dragOpen:
		return m.dragOpenTo(d, mo.X, mo.Y, release)
	case dragMsgSel:
		m.scm.input.ExtendSelection(mo.X-d.x0, mo.Y-d.y0)

		if release {
			m.scm.input.EndSelection()
			m.drag = nil
		}

		return nil
	}

	if !release {
		m.setWidth(mo.X)

		d.moved = true

		return nil
	}

	m.drag = nil

	if !d.moved {
		return nil
	}

	return m.saveWidth()
}

// dragTerm resizes the bottom panel by the border over it, as VS Code's sash does;
// the height is saved when the row is let go.
func (m *Model) dragTerm(d *drag, y int, release bool) tea.Cmd {
	if release {
		m.drag = nil

		if !d.moved {
			return nil
		}

		return tea.Batch(do("state.set", map[string]any{"terminal_height": m.st.TermH}), m.fetchScreen())
	}

	m.termMax, d.moved = false, true
	m.st.TermH = max(m.panelTop()+2, min(d.h0+d.y0-y, m.panelH()-3))

	return m.fetchScreen()
}

// minEditor is the least width the editor area keeps beside the panel.
const minEditor = 40

// View draws the panel and the main area side by side, then the status bar,
// the overlays and the cursor.
func (m *Model) View() tea.View {
	m.frameN, m.drawing = m.frameN+1, true
	defer func() { m.drawing = false }()

	if m.still && m.drawn != nil {
		return *m.drawn
	}

	v := tea.NewView("")
	v.AltScreen = true

	v.MouseMode = tea.MouseModeAllMotion // hover rows and header actions
	if m.w == 0 || m.h == 0 {
		return v
	}

	m.tip = "" // the frame notes the button under the mouse again
	m.fits.frame()
	m.cuts.frame()

	side, c := m.layout()
	m.frame = &frame{side, c}

	defer func() { m.frame = nil }()

	b := m.bord()

	if k := m.baseKey(); k == (baseKey{}) || m.base == nil || m.base.key != k {
		var soften func(string) string
		if m.modal != nil && m.modal.dims() {
			soften = m.dimmer()
		}

		ls, top, bot := m.baseFrame(side, c, b, soften)
		if m.modal != nil { // the box has the keyboard: the panels' caret goes, once for the frame kept
			takeCaret(ls)

			if !m.graphemes { // made safe here and in the box, not in the rows the box covers for each key
				m.safes.frame()

				safe := func(l string) string { return m.safes.get(l, func() string { return wcSafe(l) }) }
				for i := range ls {
					ls[i] = safe(ls[i])
				}

				top, bot = safe(top), safe(bot)
			}
		}

		m.base = &base{key: k, lines: ls, top: top, bot: bot}
	}

	lines, top, bot := m.base.lines, m.base.top, m.base.bot
	if d := m.drag; d != nil && d.drop != nil {
		if m.base.drop == nil || *m.base.drop != *d.drop { // the pointer went on to another target
			t := *d.drop
			m.base.drop, m.base.boxed = &t, slices.Clone(lines)
			m.dropBox(m.base.boxed, t)
		}

		lines = m.base.boxed
	}

	lines = slices.Clone(lines)

	if box, x, y, ok := m.dragGhost(); ok {
		m.overlayBox(lines, box, x, y)
	}

	if box, x, y, ok := m.pv.findBox(m); ok && m.modal == nil {
		m.overlayBox(lines, box, x, y)
	}

	if box, x, y, ok := m.pv.sigBox(m); ok && m.modal == nil {
		m.overlayBox(lines, box, x, y)
	}

	if box, x, y, ok := m.pv.compBox(m); ok && m.modal == nil {
		m.overlayBox(lines, box, x, y)
	}

	if box, x, y, ok := m.pv.hoverBox(m); ok && m.modal == nil {
		m.overlayBox(lines, box, x, y)
	}

	if boxes, xs, ys := m.termFindBoxes(); m.modal == nil {
		for i, box := range boxes {
			m.overlayBox(lines, box, xs[i], ys[i])
		}
	}

	if m.tip != "" && m.tipShown() && m.modal == nil && m.drag == nil {
		box, x, y := m.hoverBox(strings.Split(m.tip, "\n"))
		m.overlayBox(lines, box, x, y)
		m.tipSeen = time.Now()
	}

	var (
		cx, cy int
		caret  bool
		over   *boxOver // the modal's box, joined into the rows at the end
	)

	if m.modal == nil { // under a modal the frame kept has none
		cx, cy, caret = takeCaret(lines)
	}

	switch {
	case m.modal != nil:
		d, x, y, w := m.modal.box(m)
		if x+w <= m.w { // joined into the frame's rows as the frame is written: no row built twice
			over = &boxOver{d.lines, x, y, w}
		} else { // a screen too narrow for it cuts it at the edge
			m.overlayBox(lines, d.lines, x, y)
		}

		if d.caret {
			v.Cursor = tea.NewCursor(x+d.cx, b+y+d.cy)
		}

	case caret: // a text box has the keyboard
		v.Cursor = tea.NewCursor(cx, b+cy)

	case m.termFocused() && m.termOpen():
		x, y, _, h, _ := m.panelOrigin()
		if h > 0 && m.tv.scr.CursorVisible && !m.tv.find.editing && m.tv.term.id == m.tv.id && m.tv.scr.CursorX >= m.tv.left {
			v.Cursor = appCursor(x+m.tv.scr.CursorX-m.tv.left, b+y+m.tv.scr.CursorY, m.tv.scr.CursorStyle)
		}

	case m.focus == onMain && m.showsSession():
		if m.term.scr.CursorVisible && m.term.id == m.sess && !m.term.find.editing {
			v.Cursor = appCursor(m.mainX()+m.term.scr.CursorX, b+m.mainY()+m.headH()+m.stripH()+m.term.scr.CursorY, m.term.scr.CursorStyle)
		}

	case m.focus == onMain && m.showsPreview() && !m.pv.scrollOnly(m) && m.peekH() == 0: // the References inline have the keys
		if x, y, ok := m.pv.cursor(m.pvW(), m.pvH()); ok {
			v.Cursor = tea.NewCursor(m.mainX()+x, b+m.mainY()+m.headH()+m.stripH()+y)
		}
	}

	if b == 1 { // the status bar sits under the frame, as VS Code's sits under the workbench
		status, panels := lines[len(lines)-1], lines[:len(lines)-1]
		lines = append(append(append([]string{top}, panels...), bot), status)

		if over != nil {
			over.y++
		}
	}

	if !m.graphemes && m.modal == nil { // under a modal the frame and the box are safe already
		lines = m.wcSafeLines(lines)
	}

	v.SetContent(m.joinRows(lines, over))
	m.drawn, m.drawnAt = &v, time.Now()

	return v
}

func (m *Model) divider() string {
	if st, ok := m.sashStyle(sideSash); ok {
		return renderText(st, "┃")
	}

	return renderText(fg(pal.panelBorder), "│")
}

// sash is a divider the mouse drags to resize, by the kind of that drag: the
// panel's edge, the terminal's, or the one of a split between editor groups;
// zero for none.
type sash struct {
	kind int
	grid *pane
}

var (
	sideSash = sash{kind: dragDivider}
	termSash = sash{kind: dragTerm}
)

// gridSash is the divider of split p between editor groups.
func gridSash(p *pane) sash { return sash{kind: dragGrid, grid: p} }

// sashDelay is how long the pointer rests on a sash before it lights, VS
// Code's workbench.sash.hoverDelay default.
const sashDelay = 300 * time.Millisecond

// sashMsg wakes View once a sash may have waited out sashDelay.
type sashMsg struct{}

// sashUnder is the sash at content cell (x, y).
func (m *Model) sashUnder(x, y int) sash {
	side, c := m.layout()

	switch {
	case y < 0, y >= m.panelH(), x < side.w:
		return sash{}
	case x < c.x:
		return sideSash
	}

	if p := m.splitAt(x, y); p != nil && m.tiled() {
		return gridSash(p)
	}

	if m.termRows() == 0 || y < m.areaH() || y >= m.panelStripY() {
		return sash{}
	}

	return termSash
}

// trackSash notes the sash the mouse is on and wakes View after sashDelay
// to light it, as long as the mouse stays.
func (m *Model) trackSash() tea.Cmd {
	s := m.sashUnder(m.mouseX, m.mouseY)
	if s == m.sashAt {
		return nil
	}

	m.sashAt, m.sashSince = s, time.Now()
	if s == (sash{}) {
		return nil
	}

	return tea.Tick(sashDelay, func(time.Time) tea.Msg { return sashMsg{} })
}

// sashStyle is how sash s draws when it is more than a plain divider: the
// accent while it is dragged, sash_hover once the pointer has rested on it,
// VS Code's sash.activeBorder and sash.hoverBorder. ok is false otherwise.
func (m *Model) sashStyle(s sash) (lipgloss.Style, bool) {
	if d := m.drag; d != nil {
		return fg(pal.accent), s == sash{d.kind, d.split}
	}

	return fg(pal.sashHover), m.modal == nil && s == m.sashAt && time.Since(m.sashSince) >= sashDelay
}

// mainTitle is the editor area's frame title: where it is, the project and
// worktree, for a session a profile other than its agent's default, since
// the tab says what it shows, and the machine it runs on when that is a
// host.
func (m *Model) mainTitle() string {
	switch {
	case m.showsSession():
		if s := m.session(m.sess); s != nil {
			title := m.wsTitle(s.Workspace)
			if p := m.profileOf(s); p != "" {
				title += " · " + p
			}

			if host, _ := proto.SplitHost(s.ID); host != "" {
				title += " · " + icRemote.s() + " " + host
			}

			return title
		}

	case m.pv.kind != "":
		return m.wsTitle(m.ws)
	}

	return "pando"
}

// wsTitle is "project · branch" for the workspace at path.
func (m *Model) wsTitle(path string) string {
	w := m.workspace(path)
	if w == nil {
		return filepath.Base(path)
	}

	if proj := filepath.Base(cmp.Or(w.Project, w.Path)); proj != wsName(*w) {
		return proj + " · " + wsName(*w)
	}

	return wsName(*w)
}

// sidebar is the panel, w cells wide: its activity bar, then the view.
func (m *Model) sidebar(w int) []string {
	v := m.side

	out := append(m.activityBar(w), m.viewHeader(v, w))
	if f := &m.filters[v]; f.on { // a framed box, as Search's
		out = append(out, framedBox(&f.input, w, f.editing, m.dark)...)
	}

	h := m.bodyH(v)
	switch v {
	case viewFiles:
		out = append(out, m.ex.lines(m, w, h)...)
	case viewGit:
		out = append(out, m.scm.lines(m, w, h)...)
	case viewSearch:
		out = append(out, m.sr.lines(m, w, h)...)
	default:
		out = append(out, m.ag.lines(m, w, h)...)
	}

	for len(out) < m.panelH() {
		out = append(out, blank(w))
	}

	return out[:m.panelH()]
}

// activityBar is the view switcher: an icon chip per view, marked the way VS
// Code marks them, with no fill behind them. The active one takes the accent
// color and activityBarTop.activeBorder under it, a bar on the row below, the
// one under the mouse a tint of both. Under the rest runs VS Code's
// sideBarActivityBarTop.border, a faint line through the middle of the row,
// air above it under the icons and below it before the view; a mark is that
// line in its own color.
func (m *Model) activityBar(w int) []string {
	rc := m.sideRect()

	active := m.side
	if active == viewSearch {
		active = viewFiles
	}

	// Under the mouse a chip takes a tint of the accent, icon and mark both.
	hot := func(x, w int) bool {
		return m.mouseY < actH && time.Since(m.mouseAt) < actionsLinger && m.mouseX >= rc.x+x && m.mouseX < rc.x+x+w
	}

	tabs := m.tabs()
	k := barKey{w: w, active: active, hot: -1, gen: lookGen}

	for i, t := range tabs {
		if hot(t.x, t.chipW) {
			k.hot = i
		}
	}

	if m.bar.key != k || !slices.Equal(m.bar.tabs, tabs) {
		m.bar = barDrawn{k, tabs, drawBar(k, tabs)}
	}

	if k.hot >= 0 {
		m.tip = viewTip(tabs[k.hot].v)
	}

	return slices.Clone(m.bar.lines)
}

// barKey is what the activity bar is drawn from besides its chips: a bar
// drawn from the same is the one drawn last (Model.bar).
type barKey struct {
	w      int
	active view
	hot    int // the chip under the mouse, -1 for none
	gen    int // lookGen: the palette and icons it is drawn in
}

// barDrawn is an activity bar as drawn from key and tabs.
type barDrawn struct {
	key   barKey
	tabs  []tab
	lines []string
}

// drawBar draws an activity bar, its chips on a row, the active chip's and
// the hot one's marks on the row under it.
func drawBar(k barKey, tabs []tab) []string {
	idle := func(hot bool) lipgloss.Style {
		if hot {
			return fg(pal.sashHover)
		}

		return dim
	}

	var segs, marks []seg

	rule := func(n int) seg { return sg(strings.Repeat("─", max(n, 0)), fg(pal.rulerBorder)) }

	x, cx := 0, 0
	for i, t := range tabs {
		segs = append(segs, sg(blank(t.x-x), plain))

		st := idle(i == k.hot)
		if t.v == k.active { // the open view, in the accent color
			st = fg(pal.headerAccent).Bold(true)
		}

		if c := markColor(t.v == k.active, i == k.hot); c != nil {
			marks = append(marks, rule(t.x-cx), sg(strings.Repeat("─", t.chipW), fg(c)))
			cx = t.x + t.chipW
		}

		segs = append(segs, sgOwn(t.label, st))
		if t.badge != "" {
			segs = append(segs, sg(t.badge, fg(pal.attention)))
		}

		x = t.x + t.w
	}

	return []string{row(k.w, nil, segs), row(k.w, nil, append(marks, rule(k.w-cx)))}
}

// markColor is the active border's color for a chip: the accent for the open
// view, a tint of it under the mouse (sash_hover), nothing otherwise.
func markColor(active, hovered bool) color.Color {
	switch {
	case active:
		return pal.headerAccent
	case hovered:
		return pal.sashHover
	}

	return nil
}

func (m *Model) viewHeader(v view, w int) string {
	title := []string{"SESSIONS", strings.ToUpper(filepath.Base(m.ws)), "SOURCE CONTROL", "SEARCH"}[v]

	var right []seg

	if acts := m.headerActions(v, w); len(acts) > 0 {
		for _, a := range acts {
			st := dim
			if a.hot {
				st, m.tip = keycapHot(), a.tip
			}

			right = append(right, sg(a.label, st))
		}
	} else if sum := m.scm.summary(max(w-ansi.StringWidth(title)-3, 0)); v == viewGit && sum != "" {
		right = []seg{sg(sum+" ", dim)}
	}

	left := []seg{sg(" "+title, accent)}

	return row(w, nil, left, right...)
}

// dropBox paints where a dragged tab would land: an empty frame with what
// letting go does.
func (m *Model) dropBox(lines []string, t dropTarget) {
	w, y0, h := t.rc.w, t.y, t.h
	if w < 3 || h < 2 || y0+h > len(lines) {
		return
	}

	st := fg(pal.accent)
	label := ansi.Truncate(t.label, max(w-4, 0), "…")
	badge := renderText(lipgloss.NewStyle().Background(pal.buttonBg).Foreground(pal.buttonFg), " "+label+" ")
	pad := (w - 2 - ansi.StringWidth(badge)) / 2

	bar := renderText(st, "│")
	fill := bar + blank(w-2) + bar

	for y := y0; y < y0+h; y++ {
		var box string

		switch y {
		case y0:
			box = renderText(st, "┌"+strings.Repeat("─", w-2)+"┐")
		case y0 + h - 1:
			box = renderText(st, "└"+strings.Repeat("─", w-2)+"┘")
		case y0 + h/2:
			box = bar + blank(pad) + badge + blank(w-2-pad-ansi.StringWidth(badge)) + bar
		default:
			box = fill
		}

		// Each cut reads the row once, as far as it needs; a session's link the
		// box cuts through stops at it and goes on past it.
		lines[y] = cutHead(lines[y], t.rc.x) + "\x1b[m" + ansi.ResetHyperlink() + box + "\x1b[m" + cutTail(lines[y], t.rc.x+w)
	}
}

// wcSafeLines is wcSafe line by line, a line the last frame had in its row
// taking the answer it got there: most of a frame's lines are the last one's.
func (m *Model) wcSafeLines(lines []string) []string {
	out := make([]string, len(lines))

	for i, l := range lines {
		if i < len(m.safeIn) && m.safeIn[i] == l {
			out[i] = m.safeOut[i]
			continue
		}

		out[i] = wcSafe(l)
	}

	m.safeIn, m.safeOut = lines, out

	return out
}

// base is the frame under the overlays, drawn once for a drag or a modal
// (baseKey).
type base struct {
	key      baseKey
	lines    []string // the panel rows, the rule, the status bar
	top, bot string   // the frame's rules with borders on
	drop     *dropTarget
	boxed    []string // lines with drop's box over them, drawn once for it
}

// baseKey is what the frame under a drag's overlays hangs on while only its
// motions arrive: the drag, the slot it marks on its strip, the Sessions row
// it would take. Under a modal it is the modal while it takes keys, unless
// a key may change what is under it (modal.still). Zero for anything else,
// whose every frame draws it anew. Update drops the base on any other
// message.
type baseKey struct {
	d    *drag
	slot int
	to   string
	md   *modal
}

func (m *Model) baseKey() baseKey {
	if md := m.modal; m.drag == nil && md != nil && md.still() {
		return baseKey{md: md}
	}

	d := m.drag
	if d == nil || d.kind != dragStrip && d.kind != dragOpen && d.kind != dragRow {
		return baseKey{}
	}

	return baseKey{d: d, slot: d.slot, to: d.to}
}

// baseFrame draws the panel and the main area side by side, then the rule
// and the status bar, and with borders on (b) the frame's top and bottom
// rules.
func (m *Model) baseFrame(side, c rect, b int, soften func(string) string) (lines []string, top, bot string) {
	if soften == nil { // no modal dims the frame
		soften = func(s string) string { return s }
	}

	type panel struct {
		rc    rect
		lines []string
		title string
		focus int
		lit   int // the focus that lights its edges, the panel's on a maximized one
	}

	var ps []panel

	if side.w > 0 && c.x > 0 {
		ps = append(ps, panel{side, m.sidebar(side.w), viewTitles[m.side], onSide, onSide})
	}

	p := panel{c, m.mainLines(c.w), m.mainTitle(), onMain, onMain}
	if m.termMax && m.termRows() > 0 {
		p.title, p.lit = "", onPanel
	}

	ps = append(ps, p)

	edge := func(p panel) lipgloss.Style { return m.frameStyle(p.lit) }
	status, _ := m.statusLine(m.w)

	// The edges either side of each panel, the same on every row.
	ls, rs := make([]string, len(ps)), make([]string, len(ps))
	for j, p := range ps {
		switch {
		case b == 1: // the divider is the two frame edges either side of it
			ls[j], rs[j] = renderText(edge(p), "│"), renderText(edge(p), "│")

			if j > 0 {
				if st, ok := m.sashStyle(sideSash); ok {
					ls[j] = renderText(st, "┃")
				}
			}

			if j+1 < len(ps) {
				if st, ok := m.sashStyle(sideSash); ok {
					rs[j] = renderText(st, "┃")
				}
			}

		case j > 0:
			ls[j] = m.divider()
		}

		ls[j], rs[j] = soften(ls[j]), soften(rs[j])
	}

	// The edges of the editor area beside a group's frame, unless they light
	// as a sash: main's frame edges, or the dividers before and after it.
	mj := slices.IndexFunc(ps, func(p panel) bool { return p.focus == onMain })
	lit := func(int) bool { _, ok := m.sashStyle(sideSash); return ok }
	hasL := (b == 1 || mj > 0) && (mj == 0 || !lit(mj))
	hasR := (b == 1 || mj+1 < len(ps)) && (mj+1 == len(ps) || !lit(mj+1))
	fs := m.frames()

	// frameEdge is main's edge at column x on row i in the frame of the group
	// beside it, "" for none.
	frameEdge := func(x, i int, has bool) string {
		if !has {
			return ""
		}

		if at := frameAt(fs, x, i); at >= 0 {
			return soften(renderText(fs[at].st, frameGlyph(fs, at, x, i)))
		}

		return ""
	}

	// boxEdges are main's edges on row i of a framed bottom panel, none above
	// it: the editor's corners, the panel's, then its sides.
	boxEdges := func(i int) (string, string) {
		if b == 0 || m.termMax || m.termRows() == 0 || i < m.areaH() {
			return "", ""
		}

		l, r, st := "│", "│", m.frameStyle(onPanel)

		switch i - m.areaH() {
		case 0:
			l, r, st = "└", "┘", m.frameStyle(onMain)
		case 1:
			l, r = "┌", "┐"
		}

		return soften(renderText(st, l)), soften(renderText(st, r))
	}

	lines = make([]string, m.panelH()+m.ruled()+1) // the panel rows, the rule, then the status bar
	pls := make([]string, len(ps))                 // the panels' pieces of a row

	for i := range m.panelH() {
		var sb strings.Builder

		n := 0

		for j := range ps {
			pls[j] = soften(ps[j].lines[i]) // a panel's piece on its own: what a session under a modal moves, the rest stays
			n += len(ls[j]) + len(pls[j]) + len(rs[j])
		}

		sb.Grow(n)

		el, er := frameEdge(c.x-1, i, hasL), frameEdge(c.x+c.w, i, hasR)
		bl, br := boxEdges(i)

		if el == "" && hasL {
			el = bl
		}

		if er == "" && hasR {
			er = br
		}

		for j := range ps {
			l, r := ls[j], rs[j]

			switch {
			case j == mj && el != "":
				l = el
			case j == mj+1 && b == 0 && er != "":
				l = er
			}

			if j == mj && b == 1 && er != "" {
				r = er
			}

			sb.WriteString(l)
			sb.WriteString(pls[j])
			sb.WriteString(r)
		}

		lines[i] = sb.String()
	}

	if side.w > 0 && c.x == 0 { // over the main area
		m.overlayBox(lines, m.sidebar(side.w), 0, 0)
	}

	if m.ruled() == 1 {
		lines[len(lines)-2] = soften(m.statusRule(fs))
	}

	lines[len(lines)-1] = soften(status)

	if b == 0 {
		return lines, "", ""
	}

	var tb, bb strings.Builder

	for _, p := range ps {
		t := ""
		if p.title != "" {
			t = ansi.Truncate(" "+p.title+" ", max(p.rc.w-2, 0), "…")
		}

		// The title keeps the text's shade, the lines go soft.
		line, title := edge(p), ifElse(m.focus == p.lit, edge(p).Bold(true), dim)
		if p.focus == onMain && m.tabBox() { // the strip's band runs up over it: the active tab is cut out of it, its top showing
			line, title = line.Background(pal.barBg), title.Background(pal.barBg)
		}

		top := renderText(edge(p), "┌") + renderText(line, "─") + renderText(title, t) +
			renderText(line, strings.Repeat("─", max(p.rc.w-1-ansi.StringWidth(t), 0))) + renderText(edge(p), "┐")

		st := edge(p)
		if p.focus == onMain && m.termRows() > 0 { // the panel's frame ends the row
			st = m.frameStyle(onPanel)
		}

		x0, n := p.rc.x-1, p.rc.w
		bot := frameRun(fs, x0, m.panelH(), 1, "└", st) +
			frameRun(fs, x0+1, m.panelH(), n, "─", st) +
			frameRun(fs, x0+1+n, m.panelH(), 1, "┘", st)

		tb.WriteString(top)
		bb.WriteString(bot)
	}

	return lines, soften(tb.String()), soften(bb.String())
}

// tabBox reports the editor strip right under the main column's frame, on
// a band that its top edge takes too (baseFrame), as VS Code's tab bar.
func (m *Model) tabBox() bool {
	return m.bord() == 1 && !m.tiled() && pal.barBg != nil && m.stripH() > 0
}

// frameStyle is the edge of the frame focus lights.
func (m *Model) frameStyle(focus int) lipgloss.Style {
	if m.focus == focus {
		return fg(pal.accent)
	}

	return fg(pal.panelBorder)
}

// statusLine is the bottom row, VS Code's status bar: on its
// statusBar.background (`bar_bg`), in its grey, the branch, sync, the
// problems and flash messages on the left; search, the editor's items, the
// project, the palette and the bell for the agents waiting on the right.
func (m *Model) statusLine(w int) (string, []rowAction) {
	var (
		left, right []seg
		zones       []rowAction
	)

	ink := fg(pal.descFg) // VS Code's statusBar.foreground
	// The branch and the project are buttons: lit under the mouse, as VS Code's
	// status bar items are, and named by a tip.
	over := func(x, w int) bool { return m.mouseY == m.h-1+m.bord() && m.mouseX >= x && m.mouseX < x+w }
	button := func(text, tip string, st lipgloss.Style, run func(*Model) tea.Cmd) {
		x, w := 0, ansi.StringWidth(text)
		for _, sg := range left {
			x += ansi.StringWidth(sg.s)
		}

		seg := sg(text, st)
		if over(x, w) {
			seg, m.tip = sgOwn(text, st.Background(pal.keycapBg)), tip // over the bar's own background
		}

		left = append(left, seg)
		zones = append(zones, rowAction{x: x, w: w, run: run})
	}

	// A named instance leads, as VS Code's remote indicator does; its tip says
	// how to open it again.
	if n := m.st.Instance; n != "" {
		text := " " + n + " "
		if over(0, ansi.StringWidth(text)) {
			m.tip = "Instance  pando --instance " + n
		}

		left = append(left, sgOwn(text, lipgloss.NewStyle().Foreground(pal.badgeFg).Background(pal.badgeBg)))
	}

	name := filepath.Base(m.ws)
	if root := m.scm.root(); root != "" {
		st := m.scm.status[root]

		button(" "+icBranch.s()+" "+headLabel(st)+" ", "Checkout Branch/Tag…", ink, func(m *Model) tea.Cmd { return m.scm.branchPicker(m) })

		// VS Code's sync item: the counts behind and ahead once there are
		// any, Publish Branch's cloud without an upstream, nothing without a
		// remote.
		switch {
		case st.Upstream != "" && st.Ahead+st.Behind > 0:
			button(" "+icSync.s()+" "+strconv.Itoa(st.Behind)+"↓ "+strconv.Itoa(st.Ahead)+"↑"+" ", "Synchronize Changes", ink, func(m *Model) tea.Cmd { return m.scm.sync(m) })
		case st.Upstream != "":
			button(" "+icSync.s()+" ", "Synchronize Changes", ink, func(m *Model) tea.Cmd { return m.scm.sync(m) })
		case st.Branch != "" && !st.NoRemote:
			button(" "+icPublish.s()+" ", "Publish Branch", ink, func(m *Model) tea.Cmd { return m.scm.publish(m) })
		}

		name = filepath.Base(root)
	}

	if m.st.Settings.Diags { // VS Code's problems item, there with none too: a click lists them
		errs, warns := m.diagCounts()
		button(fmt.Sprintf(" %s %d %s %d ", icError.s(), errs, icWarning.s(), warns), "Problems  ^⇧m", ink, (*Model).showProblems)
	}

	x := segsWidth(left)

	if m.msg != "" && time.Since(m.msgAt) < 5*time.Second {
		st := fg(pal.ok)
		if m.msgErr {
			st = fg(pal.errc)
		}

		left = append(left, sg(" ", st), sg(m.msg, st))
	}

	if w := segsWidth(left) - x; w > 0 && m.msgErr { // an error on show: a click opens the whole of it
		zones = append(zones, rowAction{x: x, w: w, run: (*Model).showFailure})

		if over(x, w) {
			m.tip = "Show Last Error"
		}
	}

	if up := m.up; up != nil { // a drop on its way to a host; a click cancels it
		done := min(up.sent.Load(), up.total)
		bar := 10 * done / max(up.total, 1)
		text := fmt.Sprintf(" sending %s to %s %s%s %.1f / %.1f MB ✕ ", up.what, up.host, strings.Repeat("▰", int(bar)), strings.Repeat("▱", 10-int(bar)), float64(done)/(1<<20), float64(up.total)/(1<<20))
		button(text, "Cancel", ink, func(*Model) tea.Cmd {
			up.stop()

			return nil
		})
	}

	// Each right-hand item carries the action its click runs and its tip; they
	// are laid out from the edge inwards once the list is complete.
	var (
		runs []func(m *Model) tea.Cmd
		tips []string
	)

	// An item is one or more segments.
	var items [][]seg

	addSegs := func(tip string, run func(m *Model) tea.Cmd, ss ...seg) {
		items, runs, tips = append(items, ss), append(runs, run), append(tips, tip)
	}
	add := func(text string, st lipgloss.Style, tip string, run func(m *Model) tea.Cmd) {
		addSegs(tip, run, sg(text, st))
	}

	switch n := m.sr.matches(); {
	case m.sr.busy:
		add(" searching… ", dim, "Show Search  ^⇧f", (*Model).openSearch)
	case n > 0:
		add(" "+plural(n, "result")+" ", ink, "Show Search  ^⇧f", (*Model).openSearch)
	}

	if f, ok := m.diagFailed[m.pv.path]; ok && m.showsPreview() && m.pv.kind == pvFile { // no problems shown is not none
		add(" ⚠ no diagnostics ", fg(pal.warn), f.server+": "+firstLine(f.err.Error()), func(m *Model) tea.Cmd {
			m.failed = &failure{f.server + " failed", "", f.err.Error()}
			return m.showFailure()
		})
	}

	if m.showsPreview() && m.pv.ready && m.pv.md != 1 && !m.pv.side(m) && !m.pv.page() { // a side-by-side diff keeps its cursor line
		// VS Code's editor items: the cursor, going to a line; a file's
		// indentation. A rendering has no cursor to show, nor a tab still
		// loading.
		if pos, ln := m.cursorPos(); ln > 0 { // a hunk gap or a commit message has no line of the file
			add(pos, ink, "Go to Line…  ^g", func(m *Model) tea.Cmd { return m.gotoLineQuery(":") })
		}

		if m.pv.kind == pvFile || m.pv.kind == pvRev {
			add(" "+m.indentLabel()+" ", ink, "", nil)
		}
	}

	add(" "+name+" ", ink, "Open Project…", func(m *Model) tea.Cmd { return m.projectPicker() })
	add(" ^⇧p ", ink, "Show All Commands", func(m *Model) tea.Cmd { return m.openQuick(qoActions) })

	if chip, agent := m.usageChip(); chip != nil {
		addSegs("Usage", (*Model).toggleUsage, chip...)

		if to, ok := m.offerChip(agent); ok {
			add("· use "+to.Name+" ", fg(pal.attention), "Use "+agent+" "+to.Name+" for new sessions", func(m *Model) tea.Cmd { return m.useProfile(to) })
		}
	}

	if chip, run := m.updateChip(); chip != nil {
		addSegs(map[string]string{"available": "Install pando v" + m.upd.Latest, "ready": "Restart to Update"}[m.upd.State], run, chip...)
	}

	// VS Code's bell at the right end: the agents waiting on you, its dot and
	// count in the attention color while any is.
	navigate := func(m *Model) tea.Cmd { return m.openQuick(qoSessions) }
	if n := m.attentionCount(); n > 0 {
		add(" "+icBellDot.s()+" "+strconv.Itoa(n)+" ", fg(pal.attention), "Go to Agent or Worktree…  alt+t", navigate)
	} else {
		add(" "+icBell.s()+" ", ink, "Go to Agent or Worktree…  alt+t", navigate)
	}

	x, hot := w, -1

	for i := len(items) - 1; i >= 0; i-- {
		rw := 0
		for _, s := range items[i] {
			rw += ansi.StringWidth(s.s)
		}

		x -= rw
		if runs[i] != nil {
			zones = append(zones, rowAction{x: x, w: rw, run: runs[i]})

			if over(x, rw) {
				hot, m.tip = i, tips[i]
			}
		}
	}

	for i, it := range items {
		for _, s := range it {
			if i == hot { // lit as the branch and the project are
				s = sgOwn(s.s, s.st.Background(pal.keycapBg))
			}

			right = append(right, s)
		}
	}

	return row(w, statusBg(), left, right...), zones
}

// statusRule is the row over the status bar, VS Code's statusBar.border: a
// thin underline in panel_border, right on top of the bar.
func (m *Model) statusRule(fs []groupFrame) string {
	var b strings.Builder

	y := m.panelH()
	for x := 0; x < m.w; {
		if frameAt(fs, x, y) >= 0 { // the bottom of a group's frame
			j := x + 1
			for j < m.w && frameAt(fs, j, y) >= 0 {
				j++
			}

			b.WriteString(frameRun(fs, x, y, j-x, "━", fg(pal.panelBorder)))
			x = j

			continue
		}

		j := x + 1
		for j < m.w && frameAt(fs, j, y) < 0 {
			j++
		}

		st := lipgloss.NewStyle().Underline(true).UnderlineColor(pal.panelBorder) // thinner than a ▁
		// Render underlines a cell at a time: style the run once.
		pre, suf, _ := strings.Cut(st.Render("\x00"), "\x00")
		b.WriteString(pre + strings.Repeat(" ", j-x) + suf)

		x = j
	}

	return b.String()
}

// statusBg is the status bar's background: bar_bg, section_bg for a theme
// without one.
func statusBg() color.Color { return cmp.Or[color.Color](pal.barBg, pal.sectionBg) }

// projectPicker is the status bar's project switcher: every project, the one
// on screen marked, choosing one opens its main worktree; the first row adds
// another, and moves below the matches of a typed name.
func (m *Model) projectPicker() tea.Cmd {
	var items []item

	current := m.ws
	if w := m.workspace(m.ws); w != nil {
		current = w.Project
	}

	for _, p := range m.st.Projects {
		path, n := p, 0
		for _, w := range m.wss {
			if w.Project == p && w.Main {
				path = w.Path
			}
		}

		for _, s := range m.mainSessions() {
			if w := m.workspace(s.Workspace); w != nil && w.Project == p {
				n++
			}
		}

		hint := plural(n, "session")
		if p == current {
			hint = "open · " + hint
		}

		items = append(items, item{label: filepath.Base(p), hint: hint, search: p, run: func(m *Model) tea.Cmd {
			switched := m.switchWorkspace(path)
			if m.sess != "" { // a session of that project is on screen now: talk to it
				m.focus = onMain
			}

			return tea.Batch(switched, m.refreshGit(), m.fetchScreen())
		}})
	}

	items = append(items, item{label: "+ Add Project…", always: true, run: func(m *Model) tea.Cmd { return m.addProjectPrompt() }})
	m.modal = newPicker("Open Project", items)

	return nil
}

// statusMouse runs the status bar action under x.
func (m *Model) statusMouse(x int) tea.Cmd {
	_, zones := m.statusLine(m.w)
	if z, ok := hit(zones, x); ok {
		return z.run(m)
	}

	return nil
}

func (m *Model) attentionCount() int {
	n := 0

	for _, s := range m.sessions {
		if s.Attention && !watching(s) && s.ID != m.sess {
			n++
		}
	}

	return n
}

// cursorPos is the status bar's cursor item, Ln and Col, the selection's
// size too, and the file's line it names: a diff's, not the row's; a split
// diff's cursor is a whole line.
func (m *Model) cursorPos() (pos string, ln int) {
	c := m.pv.at()
	ln = m.pv.lineNo(c.line)

	pos = fmt.Sprintf(" Ln %d, Col %d ", ln, c.col+1)
	if m.pv.split(m) {
		pos = fmt.Sprintf(" Ln %d ", ln)
	}

	n := m.pv.selCount()
	if m.pv.split(m) {
		n = utf8.RuneCountInString(m.pv.halfText())
	}

	if n > 0 {
		pos = fmt.Sprintf(" Ln %d, Col %d (%d selected) ", ln, c.col+1, n)
	}

	return pos, ln
}

// pvW is the editor's text width: the main area less the scrollbar's column.
func (m *Model) pvW() int { return max(m.mainW()-1, 1) }

// pvH is the preview body height: the main area less the editor strip, the
// header, the footer and the horizontal scrollbar's row.
func (m *Model) pvH() int {
	return max(m.mainH()-1-m.headH()-m.stripH()-m.hbarH(), 1)
}

// hbarH is the row the editor's horizontal scrollbar takes under the text:
// 1 while a line runs past the right edge.
func (m *Model) hbarH() int { return b2i(m.pv.hbar(m, m.pvW()).on()) }

// stripH is the rows of tab strip over the main area: a session always has
// one (it carries the + that opens another), and so do any open editor and
// the empty main area, with its rule under it.
func (m *Model) stripH() int {
	if m.showsSession() {
		return sessStripH
	}

	return 2 * b2i(m.pv.kind == "" || len(m.editors) > 0)
}

// headH is the rows of header under the tab strip: none for a session, whose
// name is its tab's, nor for a file with breadcrumbs off, whose buttons are in
// the strip, nor for the Settings, named by their tab; else 1.
func (m *Model) headH() int {
	if m.showsSession() || m.stripH() > 0 && m.pv.page() { // the tab names it
		return 0
	}

	return 1
}

// buttonsUp reports the preview's buttons in the tab strip's row, as VS Code
// puts an editor's actions; without a strip they stay in the header.
func (m *Model) buttonsUp() bool { return !m.showsSession() && m.stripH() > 0 && m.pv.kind != "" }

// stripBtnW is the width the buttons take at the right end of the strip.
func (m *Model) stripBtnW() int {
	if !m.buttonsUp() {
		return 0
	}

	n := 1

	for _, a := range m.pv.buttons(m, m.mainW()) {
		n += a.w
	}

	return n
}

// sessH is the terminal body: the main area minus its strip and rule.
func (m *Model) sessH() int { return max(m.mainH()-sessStripH, 1) }

func (m *Model) mainLines(w int) []string {
	if n := m.termRows(); n > 0 { // the editor area, then the panel under it
		out := m.areaLines(w)[:m.areaH()]
		return append(out, m.termPanelLines(w, n)...)
	}

	return m.areaLines(w)
}

func (m *Model) editorLines(w int) []string {
	h := m.mainH() - 1

	var (
		header, footer string
		body           []string
	)

	switch {
	case m.showsSession():
		h = m.sessH()
		body = m.term.view(m, w, h)

	case m.pv.kind != "":
		h = m.pvH()

		header, body, footer = m.pv.view(m, w, h)
		if m.peekH() > 0 {
			body = append(m.withPeek(body, w, h), body[min(h, len(body)):]...)
		}

		h += m.hbarH() // the horizontal bar's row, which view puts under the text

	default:
		ws := m.ws // cut from its start, as the breadcrumbs are: the end names the worktree
		if over := ansi.StringWidth(ws) - (w - 8); over > 0 {
			ws = "…" + ansi.TruncateLeft(ws, over+1, "")
		}

		header = row(w, nil, []seg{sg(" pando", accent), sg("  "+ws, dim)})
		h -= m.stripH()
		body = welcome(w, h, m.sess != "", len(m.editors) > 0, m.focus == onMain)
	}

	out := make([]string, 0, m.h)
	if m.stripH() > 0 { // the files' and the sessions' tabs, one strip
		out = append(out, m.editorStrip(w), m.editorRule(w))
	}

	if m.headH() > 0 {
		out = append(out, header)
	}

	for i := range max(h, 0) {
		if i < len(body) {
			out = append(out, m.fit(body[i], w, ""))
		} else {
			out = append(out, blank(w))
		}
	}

	if footer != "" {
		out = append(out, footer)
	}

	for len(out) < m.mainH() {
		out = append(out, blank(w))
	}

	return out[:m.mainH()]
}

// unfocusedHint heads welcome's second key group until the main area has focus.
const unfocusedHint = "In this area, click it or ^] first:"

// welcome fills the empty main area. With a session behind its tab the first
// line names what is missing here — an editor — rather than claiming the
// workspace has no session; with files behind their tabs it points at those.
// The keys are split by where they work: Explorer and the other lists take n,
// w and a for themselves, so focused says whether the second group works yet.
func welcome(w, h int, sess, files, focused bool) []string {
	first := "No session in this workspace."
	if sess {
		first = "No editor open."
	}

	if files {
		first = "Pick a tab above, or:"
	}

	text := []string{
		first,
		"",
		"Anywhere:",
		"alt+s  new session",
		"alt+n  new tab, as the + above",
		"^p     quick open",
		"^]     next panel",
		"^,     settings",
		"",
		ifElse(focused, "In this area:", unfocusedHint),
		"n      new session",
		"w      new worktree",
		"a      add project",
		"^n     new file, or double click",
	}
	out := make([]string, max(h, 0))

	wide := lipgloss.Width(unfocusedHint) // measured either way, so focus does not shift the block
	for _, t := range text {
		wide = max(wide, lipgloss.Width(t))
	}

	top, left := max((h-len(text))/2, 0), blank((w-wide)/2)
	for i, t := range text {
		if top+i < h {
			out[top+i] = left + renderText(dim, t)
		}
	}

	return out
}

var hotkeys = map[view][][2]string{
	viewFiles:  {{"↑↓", "move"}, {"←→", "fold"}, {"⏎", "open"}, {"n N", "new"}, {"R", "rename"}, {"D", "delete"}, {"s", "stage"}, {"e", "edit"}, {"^x ^c ^v", "cut/copy/paste"}, {".", "dotfiles"}, {"^f", "filter"}},
	viewGit:    {{"↑↓", "move"}, {"⏎", "stage"}, {"o", "diff"}, {"c", "message"}, {"C", "commit"}, {"S", "sync/publish"}, {"a u", "stage/unstage all"}, {"U", "stage untracked"}, {"O", "open file"}, {"B", "branch"}, {"H", "commits"}, {"d", "discard"}, {"^f", "filter"}},
	viewSearch: {{"^f /", "query"}, {"⏎", "open"}, {"↑↓", "move"}, {"←→", "fold"}, {"alt+c", "case"}, {"alt+w", "word"}, {"alt+r", "regex"}, {"^r", "rerun"}, {"x", "clear"}, {"C", "collapse"}},
	viewAgents: {{"↑↓", "move"}, {"alt+↑↓", "reorder"}, {"⏎", "switch"}, {"n", "session"}, {"w", "worktree"}, {"a", "project"}, {"x", "kill"}, {"z", "sleep"}, {"^f", "filter"}},
}

var globalKeys = [][2]string{{"^]", "focus"}, {"^0 ^1", "side/editor"}, {"alt+e", "files"}, {"alt+g", "changes"}, {"^p", "open file"}, {"^⇧p", "commands"}, {"alt+t", "agents"}, {"alt+a", "next alarm"}, {"alt+n", "new tab"}, {"alt+s", "new session"}, {"^tab", "editors"}, {"^⇧pgup ^⇧pgdn", "move tab"}, {"^f", "find"}, {"^⇧m", "problems"}, {"alt+, alt+.", "back/forward"}, {"^`", "terminal"}, {"^b", "hide"}, {"< >", "width"}, {"^,", "settings"}, {"esc", "back"}, {"q", "quit"}}

var previewKeys = [][2]string{{"↑↓", "move"}, {"⇧↑↓", "select"}, {"^a", "all"}, {"y", "copy"}, {"s", "split diff"}, {"m", "stage/revert lines"}, {"] [", "next, prev change"}, {"} {", "next, prev file"}, {"F8 ⇧F8", "next, prev problem"}, {"^⇧[ ^⇧]", "fold, unfold"}, {"w", "wrap"}, {"^f", "find"}, {"^h", "replace"}, {"^g", "go to line"}, {"f12", "definition"}, {"⇧f12", "references"}, {"^k", "hover"}, {"^.", "code action"}, {"e", "edit"}, {"q", "close"}}

// keyRows lays key/description pairs out in two keycap columns.
func keyRows(pairs [][2]string) []item {
	kw, dw := 5, 10 // the widest key and the widest left-column description
	for i, p := range pairs {
		kw = max(kw, ansi.StringWidth(p[0]))
		if i%2 == 0 {
			dw = max(dw, ansi.StringWidth(p[1]))
		}
	}

	cell := func(p [2]string, dw int) string {
		return keycap(p[0]+blank(kw-ansi.StringWidth(p[0]))) + " " + renderText(dim, p[1]+blank(dw-ansi.StringWidth(p[1])))
	}

	var out []item

	for i := 0; i < len(pairs); i += 2 {
		label := cell(pairs[i], dw)
		if i+1 < len(pairs) {
			label += " " + cell(pairs[i+1], 0)
		}

		out = append(out, item{label: label, styled: true})
	}

	return out
}

func heading(s string) item { return item{label: renderText(bold, s), styled: true} }

// viewItems are the commands that belong to no view.
func (m *Model) viewItems() []item {
	show := func(v view) func(*Model) tea.Cmd {
		return func(m *Model) tea.Cmd { return m.showView(v) }
	}

	items := []item{
		{label: "New Untitled File", hint: "^n", run: func(m *Model) tea.Cmd { return m.newUntitled() }},
		{label: "Quick Open…", hint: "^p", run: func(m *Model) tea.Cmd { return m.openQuick(qoAll) }},
		{label: "Open in a New Tab…", hint: "alt+n", run: (*Model).newTabMenu},
		{label: "Show Problems", hint: "^⇧m", run: (*Model).showProblems},
		{label: "Show Last Error", run: (*Model).showFailure},
		{label: "Show Explorer", hint: showKeys[viewFiles], run: show(viewFiles)},
		{label: "Show Source Control", hint: showKeys[viewGit], run: show(viewGit)},
		{label: "Show Sessions", hint: showKeys[viewAgents], run: show(viewAgents)},
		{label: "Show Search", hint: showKeys[viewSearch], run: (*Model).openSearch},
		{label: "Toggle Terminal", hint: "^`", run: func(m *Model) tea.Cmd { return m.toggleTerminal() }},
	}

	for _, it := range m.terminalItems() {
		if it.label != "Close Terminal" {
			items = append(items, it)
		}
	}

	if m.sess != "" {
		items = append(items, item{label: "Close Session View", run: func(m *Model) tea.Cmd { return tea.Batch(m.endTerm(m.sess), m.hideSession()) }})
	}
	// VS Code's editor groups: a tab moves, a group splits off.
	items = append(items,
		item{label: "Split Editor Right", hint: `^\`, run: func(m *Model) tea.Cmd { return m.splitEditor(sideRight) }},
		item{label: "Split Editor Down", run: func(m *Model) tea.Cmd { return m.splitEditor(sideDown) }},
		item{label: "Move Editor into Left Group", run: func(m *Model) tea.Cmd { return m.moveEditor(sideLeft) }},
		item{label: "Move Editor into Right Group", run: func(m *Model) tea.Cmd { return m.moveEditor(sideRight) }},
		item{label: "Move Editor into Group Above", run: func(m *Model) tea.Cmd { return m.moveEditor(sideUp) }},
		item{label: "Move Editor into Group Below", run: func(m *Model) tea.Cmd { return m.moveEditor(sideDown) }})

	if m.grid.g == nil {
		items = append(items, item{label: "Toggle Maximized Editor Group", run: func(m *Model) tea.Cmd { return m.toggleMaxGroup() }})
	}

	items = append(items, []item{
		{label: "Focus Next Panel", hint: "^]", run: (*Model).cycleFocus},
		{label: "Focus Sidebar", hint: "^0", run: (*Model).focusSidebar},
		{label: "Toggle Sidebar", hint: "^b", run: (*Model).toggleSidebar},
		{label: "Open Settings", hint: "^,", run: func(m *Model) tea.Cmd { return m.openSettings() }},
		{label: "Open Machines", run: func(m *Model) tea.Cmd { return m.openMachines("") }},
		{label: "Keyboard Shortcuts", hint: "?", run: func(m *Model) tea.Cmd { m.modal = m.helpModal(); return nil }},
		{label: "Quit", hint: "q", run: func(m *Model) tea.Cmd { return m.confirmQuit() }},
	}...)
	if m.hasUsage() {
		items = append(items, item{label: "Open Usage", run: (*Model).openUsage})
	}

	if m.pv.kind != "" || m.sess != "" {
		items = append(items, item{label: "Focus Editor", hint: "^1", run: func(m *Model) tea.Cmd { m.focus = onMain; return m.fetchScreen() }})
	}

	if m.pv.kind != "" {
		items = append(items,
			item{label: "Go Back", hint: "alt+,", run: func(m *Model) tea.Cmd { return m.navGo(-1) }},
			item{label: "Go Forward", hint: "alt+.", run: func(m *Model) tea.Cmd { return m.navGo(1) }},
			item{label: "Next Editor", hint: "^tab", run: func(m *Model) tea.Cmd { return m.cycleEditor(1) }},
			item{label: "Previous Editor", hint: "^⇧tab", run: func(m *Model) tea.Cmd { return m.cycleEditor(-1) }},
			item{label: "Close Editor", hint: "^w", run: func(m *Model) tea.Cmd { return m.closeEditor(m.edIdx) }},
			item{label: "Close All Editors", run: func(m *Model) tea.Cmd { return m.closeEditors() }})
	}

	if len(m.editors) > 1 && m.pv.kind != "" {
		items = append(items, item{label: "Close Other Editors", run: func(m *Model) tea.Cmd { return m.closeOtherEditors() }})
	}

	if s := m.focusedStrip(); len(m.stripOrder(s)) > 1 && m.stripActive(s) != "" {
		items = append(items, item{label: "Move Tab Left", hint: "^⇧pgup", run: func(m *Model) tea.Cmd { return m.moveTab(-1) }},
			item{label: "Move Tab Right", hint: "^⇧pgdn", run: func(m *Model) tea.Cmd { return m.moveTab(1) }})
	}

	return items
}

// commands are every command available now, named "Category: Command"; the
// palette, the context menus and the [keys] config all read this one list.
func (m *Model) commands() []item {
	var items []item

	for _, c := range m.categories() {
		for _, it := range c.items {
			if it.run == nil || it.styled {
				continue
			}

			label, run := c.name+": "+it.label, it.run
			it.label, it.detail = label, ""
			it.run = func(m *Model) tea.Cmd { m.lastCommand = label; return run(m) }
			items = append(items, it)
		}
	}

	return items
}

// category is one of the palette's groups of commands.
type category struct {
	name  string
	items []item
}

// categories are the palette's commands by group, in its order.
func (m *Model) categories() []category {
	cs := []category{
		{"View", m.viewItems()},
		{"Explorer", m.ex.items(m)},
		{"Git", m.scm.items()},
		{"Agents", m.ag.items(m)},
		{"Search", m.sr.items(m)},
	}

	if m.hasUsage() {
		cs = append(cs, category{"Usage", m.usageItems()})
	}

	if m.showsPreview() {
		cs = append(cs, category{"Editor", append(m.pv.items(m), m.pv.keyItems(m)...)})
	}

	return append(cs, category{"Preferences", settingsItems(m)}, category{"Pando", m.updateItems()})
}

// boxOver is a modal's box over the frame: its rows at x, y, w cells wide.
type boxOver struct {
	box     []string
	x, y, w int
}

// joinRows is the frame's content: its rows, the box's over those it covers,
// written once into one string.
func (m *Model) joinRows(lines []string, over *boxOver) string {
	if over == nil {
		return strings.Join(lines, "\n")
	}

	var cuts [][2]string

	n := len(lines)
	for i, l := range lines {
		n += len(l)
		if j := i - over.y; j >= 0 && j < len(over.box) {
			c := m.cutAround(l, over.x, over.w)
			cuts = append(cuts, c)
			n += len(c[0]) + len(c[1]) + len(over.box[j]) + 16 - len(l)
		}
	}

	var b strings.Builder

	b.Grow(n)

	for i, l := range lines {
		if i > 0 {
			b.WriteByte('\n')
		}

		j := i - over.y
		if j < 0 || j >= len(over.box) {
			b.WriteString(l)
			continue
		}

		c := cuts[j]
		b.WriteString(c[0])
		b.WriteString("\x1b[m" + ansi.ResetHyperlink()) // a link the box covers stops at it
		b.WriteString(over.box[j])
		b.WriteString("\x1b[m")
		b.WriteString(c[1])
	}

	return b.String()
}

// overlayBox draws a box over the screen's lines at x, y.
func (m *Model) overlayBox(lines, box []string, x, y int) {
	for i, bl := range box {
		if y+i >= len(lines) {
			continue
		}

		bl = ansi.Truncate(bl, max(m.w-x, 0), "") // a box wider than the room left is cut at the edge
		cut := m.cutAround(lines[y+i], x, strWidth(bl))
		lines[y+i] = cut[0] + "\x1b[m" + ansi.ResetHyperlink() + bl + "\x1b[m" + cut[1] // a link the box covers stops at it
	}
}

// cutKey is what cutAround cuts: row ln around a box bw cells wide at x, on
// a screen w cells wide.
type cutKey struct {
	ln       string
	x, bw, w int
}

// cutAround is what of row ln shows either side of a box bw cells wide at
// x, remembered for the frame and the next: an overlay is mostly drawn over
// the rows it covered last.
func (m *Model) cutAround(ln string, x, bw int) [2]string {
	return m.cuts.get(cutKey{ln, x, bw, m.w}, func() [2]string {
		// A wide rune the box's edge cuts in half: the head drops it on the
		// left and the tail keeps it whole on the right, so its cell goes
		// blank. Each reads the row once, as far as it needs.
		left := cutHead(ln, x)
		left += strings.Repeat(" ", max(x-strWidth(left), 0))

		right := cutTail(ln, x+bw)
		if strWidth(right) > m.w-x-bw {
			right = " " + cutTail(ln, x+bw+1)
		}

		return [2]string{left, right}
	})
}

// commandID is a command's name in config.toml: "Git: Checkout to…" is git.checkoutTo.
func commandID(label string) string {
	cat, name, ok := strings.Cut(label, ": ")
	if !ok {
		return ""
	}

	var id strings.Builder
	id.WriteString(strings.ToLower(cat))

	for i, w := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		w = strings.ToLower(w)
		if i > 0 {
			w = strings.ToUpper(w[:1]) + w[1:]
		} else {
			id.WriteString(".")
		}

		id.WriteString(w)
	}

	return id.String()
}

// renamedCommands are the ids of renamed commands, old to new, so a binding
// to the old one keeps working.
var renamedCommands = map[string]string{"git.switchBranch": "git.checkoutTo", "view.showUsage": "view.openUsage", "view.showMachines": "view.openMachines", "view.toggleSidebars": "view.toggleSidebar"}

// runCommand runs the command [keys] names; "" is a key unbound on purpose.
func (m *Model) runCommand(id string) tea.Cmd {
	if id == "" {
		return nil
	}

	id = cmp.Or(renamedCommands[id], id)

	for _, it := range m.commands() {
		if commandID(it.label) == id {
			return it.run(m)
		}
	}

	return flash("no command "+id, true)
}

// typing reports a focused text input, where keys are text, not commands.
func (m *Model) typing() bool {
	return m.scm.input.Focused() || m.sr.editing() || m.pv.find.editing ||
		slices.ContainsFunc(m.filters[:], func(f filter) bool { return f.editing })
}

// CommandIDs lists every command with the name config.toml binds keys to.
func CommandIDs(w io.Writer, cwd string) {
	m := New(proto.State{}, nil, nil, cwd, nil)
	m.w, m.termH = 100, 30
	m.resize()
	// A file stands open so the editor and language server commands are listed.
	m.pv = preview{
		kind: pvFile, path: filepath.Join(cwd, "file.go"), ready: true,
		plain: [][]rune{[]rune("x")}, buf: newBuffer("x\n", time.Time{}),
	}
	m.preview = true
	_, _ = fmt.Fprintln(w, "\ncommands for [keys] in config.toml:")
	seen := map[string]bool{}

	for _, path := range []string{"file.go", "file.md"} { // a language server and Markdown each add their own
		m.pv.path = filepath.Join(cwd, path)
		for _, it := range m.commands() {
			if id := commandID(it.label); !seen[id] {
				seen[id] = true
				_, _ = fmt.Fprintf(w, "  %-26s %-34s %s\n", id, it.label, it.hint)
			}
		}
	}
}

// confirmQuit is the popup q goes through, so it closes nothing by accident.
// ⌃c quits at once.
func (m *Model) confirmQuit() tea.Cmd {
	title := "Close pando?"
	if n := m.dirtyEditors(); n > 0 { // unsaved text would go with it
		title = fmt.Sprintf("Close pando? %s unsaved", plural(n, "file"))
	}

	m.modal = newDialog(title,
		item{label: "Close", hint: "unsaved text is kept", run: func(m *Model) tea.Cmd {
			return tea.Sequence(m.saveEditors(), m.saveTerm(), m.saveDrafts(), tea.Quit)
		}},
		item{label: "Save all and close", run: func(m *Model) tea.Cmd {
			m.saveAll()
			return tea.Sequence(m.saveEditors(), m.saveTerm(), m.saveDrafts(), tea.Quit)
		}},
		cancelItem())

	return nil
}

// paletteItems are the commands, the one run last first.
func (m *Model) paletteItems() []item {
	items := m.commands()
	if i := slices.IndexFunc(items, func(it item) bool { return it.label == m.lastCommand }); i > 0 {
		items = append([]item{items[i]}, slices.Delete(slices.Clone(items), i, i+1)...)
	}

	return items
}

// toggleDiffView switches diffs between inline and side by side.
func (m *Model) toggleDiffView() tea.Cmd {
	next := "split"
	if m.st.Settings.DiffView == "split" {
		next = "inline"
	}

	off := m.pv.row(m) - m.pv.top // the cursor's line keeps its place on screen
	cmd := m.setSettings(map[string]any{"diff_view": next})
	m.pv.scrollTo(m, off)

	return cmd
}

func staleModal(sessions int) *modal {
	return newDialog("The pando daemon runs an older build",
		item{label: "Restart it now", hint: fmt.Sprintf("%d sessions restart: their programs are stopped and resumed, scrollback and work in flight are lost", sessions), run: func(*Model) tea.Cmd {
			return func() tea.Msg {
				if err := proto.RestartDaemon(); err != nil {
					return flashMsg{"restart: " + err.Error(), true}
				}

				return flashMsg{"daemon restarted", false}
			}
		}},
		item{label: "Keep it", hint: "settings and layout will not be saved", run: func(*Model) tea.Cmd {
			return flash("old daemon kept · pando stop restarts it", true)
		}})
}

// helpModal is the keys of every view.
func (m *Model) helpModal() *modal {
	items := []item{heading("Everywhere")}

	items = append(items, keyRows(globalKeys)...)
	for v := range viewTitles {
		items = append(items, item{}, heading(viewTitles[v]))
		items = append(items, keyRows(hotkeys[view(v)])...)
	}

	items = append(items, item{}, heading("Preview"))
	items = append(items, keyRows(previewKeys)...)

	return newMenu("Keys", -1, 0, items...)
}

// indentation is how the active editor indents.
func (m *Model) indentation() (spaces bool, size int) { return m.indentOf(&m.pv) }

// indentOf is how editor p indents: a file's own, what its .editorconfig or
// its lines say, over insert_spaces and tab_size.
func (m *Model) indentOf(p *preview) (spaces bool, size int) {
	spaces, size = m.st.Settings.Spaces, tabSize(m.st.Settings.TabSize)
	if p.kind != pvFile {
		return spaces, size
	}

	if p.ind.style != "" {
		spaces = p.ind.style == "space"
	}

	if p.ind.size > 0 {
		size = tabSize(p.ind.size)
	}

	return spaces, size
}

// tabWidth is the cells a tab takes in the active editor.
func (m *Model) tabWidth() int {
	_, size := m.indentation()
	return size
}

// indentLabel is the status bar's indentation item, VS Code's: the width a
// tab takes, or the spaces an indent is.
func (m *Model) indentLabel() string {
	spaces, size := m.indentation()
	if spaces {
		return fmt.Sprintf("Spaces: %d", size)
	}

	return fmt.Sprintf("Tab Size: %d", size)
}

// syncTabs makes the active editor's tab width (tabWidth) the width of a
// tab, redrawing the editor with the cursor and the selection on the
// characters they were on.
func (m *Model) syncTabs() tea.Cmd {
	n := m.tabWidth()
	if n == tabW {
		return nil
	}

	p := &m.pv
	if p.buf == nil { // a diff or a file too big to edit: drawn again from its source
		tabW = n
		p.raw = ""

		return p.load(m)
	}

	cur, anchor := p.rawPos(p.cur), p.anchor
	if anchor != nil {
		a := p.rawPos(*anchor)
		anchor = &a
	}

	tabW = n

	p.refreshAll(m)

	p.cur = p.dispPos(cur)
	if anchor != nil {
		a := p.dispPos(*anchor)
		p.anchor = &a
	}

	return nil
}

// mdWidths are the values Settings cycles markdown_width through; 0 fills
// the panel.
var mdWidths = []int{80, 100, 120, 0}

func mdWidthHint(n int) string {
	if n <= 0 {
		return "panel"
	}

	return strconv.Itoa(n)
}
