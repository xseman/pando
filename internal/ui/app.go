// Package ui is pando's Bubble Tea client: a panel on the left with the views
// (Sessions, Files, Changes), the main area with the active session, a file, a
// diff or a page, and the terminal under it, each in a frame of its own.
package ui

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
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
	viewSearch
	viewUsage
	viewMachines
)

// noView is the view of a panel that is not there.
const noView view = -1

var (
	viewTitles = []string{"Sessions", "Files", "Changes", "Search", "Usage", "Machines"}
	viewKeys   = []string{"agents", "files", "git", "search", "usage", "machines"} // the ids of their tabs and their lists' scrollbars
	// showKeys show each view from anywhere; one with none shows from its tab
	// or the palette.
	showKeys = []string{"", "alt+e", "alt+g", "^⇧f", "", ""}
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
	dragDividerR
	dragTool
	dragSelect
	dragTerm
	dragRow
	dragScroll
	dragMsgSel
	dragStrip
	dragGrid
	dragOpen
	dragProfile
)

// drag is a mouse gesture from a click until its release.
type drag struct {
	kind    int
	proj    string // dragRow: the project being moved in the Sessions list; dragProfile: the agent whose group moves, "" for one account
	to      string // dragRow: the one whose place it would take on release, "" none
	strip   int    // dragStrip: the tab strip, stripEditor and on
	tab     string // dragStrip: the tab being moved, an editor's or a session's id; dragOpen: the file's held from Files, or the session's from Sessions; dragTool: the panel's; dragProfile: the account's key in Usage
	org     int    // dragStrip: the screen column of the strip's first cell
	slot    int    // dragStrip: where the tab would land, an index in stripOrder; -1 nowhere
	scrolls bool   // dragStrip: held on an arrow, the strip scrolls on with the next stripTickMsg
	x0      int    // dragStrip: where it was picked up; dragRow: the row's column pressed; dragMsgSel: the message text's screen origin, with y0
	before  string // dragTool: the tab it would go before, "" for the end
	front   view   // dragTool: what its panel had in front, which comes back once the tab is out
	drop    *dropTarget
	split   *pane // dragGrid: the split whose divider moves
	dst     *pane // dragStrip, dragOpen, dragTool: the group the tab would go to, or beside on side
	side    int
	y0, h0  int
	w       int // dragDivider, dragDividerR: how wide the panel is to be inside its frame, under 1 for gone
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
type frame struct{ side, main, right rect }

// Model is the whole client: the daemon's state, the panel with the views,
// and the main area's editors and agent sessions.
type Model struct {
	w, h      int    // the terminal, in cells, less the menu row
	barH      int    // the rows of the menu row over it, 0 where it does not show
	shape     string // the mouse pointer's, as last set
	st        proto.State
	wss       []proto.Workspace
	wsAt      map[string]int // by path, where in wss a worktree was found last (workspaceAt)
	sessions  []proto.Session
	profileOn map[string]string // per session ID, the profile its row and title name (profileOf); nil since state, sessions or hosts last came
	ws, sess  string
	focus     int            // onSide, onMain or onPanel
	side      view           // the view in front of the panel the keyboard is in, or was last
	other     view           // the one in front of the panel across from it, as otherView has it
	hidden    [2]bool        // the panels folded away, left and right (⌃b, or dragged shut)
	unhide    [2]bool        // hidden as ⌃b found it, which the next one brings back
	visit     *visit         // the panel before alt+e or alt+g; nil when neither brought its view
	savedWs   string         // the workspace the daemon was last told about
	savedEds  proto.Editors  // the open editors the daemon was last told about
	savedTerm proto.Terminal // the workspace's Terminal panel, as this TUI last told the daemon

	noteRaw     string // the notes on diffs as the state keeps them, and read (notes)
	noteList    []note
	savedDrafts map[string]string          // per draft key: the unsaved text last queued for the daemon
	unsent      map[[2]string]*proto.Draft // by workspace and draft key: what the daemon has not taken yet, the drafts to forget too
	lastSend    chan struct{}              // closes when the last sendDrafts is through
	branchSeen  string                     // the open worktree's branch the worktree list was last reloaded for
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
	spinWake    bool              // a spinMsg is on its way
	spun        int               // the frame of spinFrames every spinner shows
	spins       bool              // a spinner was drawn since the last spinMsg
	pulsed      bool              // a pulsing tint was drawn since the last blinkMsg
	turned      bool              // the last spinMsg or blinkMsg had one of them to turn
	waking      map[string]bool   // sessions a session.wake is on its way for
	carrying    map[string]string // sessions session.host moves now: the machine each goes to
	events      <-chan proto.Event
	inputs      chan proto.InputParams
	lines       map[string]*proto.Conn // what the screens of hosts' sessions in view come on, by session
	gitBusy     bool
	gitAhead    chan gitMsg // the first refresh, which Run started (gitAhead)
	frameN      int         // counts Views: what is worked out once per frame (tabsAt)
	drawing     bool        // View is running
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
	dotJoins  bool      // the terminal has a dot with a line down to the next row: a tree's lines run into it (askTerminal)
	tv        termPanel // the Terminal panel's shell
	termMax   bool      // the panel fills the editor area (⌃⇧↑)
	grid      *pane     // the editor groups, VS Code's grid: one group, or splits of them
	cur       *pane     // the group with the keyboard, its state in Model; a leaf of grid
	maxed     bool      // the active group fills the editor area, the others waiting
	bigImage  imageSpot // the image a click gave the editor area, the other groups waiting; zero for none

	filters   [viewMachines + 1]filter // per view
	us        usagePage
	mp        machinesPage
	set       settingsPage
	pageBack  pageBack              // what Settings opened over
	usage     proto.Usage           // the agents' limits as the daemon last asked
	hosts     []proto.Host          // the hosts the daemon follows, as host.list last said
	found     []proto.HostCandidate // the machines that can be added, as host.find last said
	boxDrag   *boxDrag              // a drag selecting in a text box
	pointer   tea.Mouse             // the mouse event being handled
	mouseX    int                   // last mouse position (content rows) for hover
	clicked   bool                  // the last input was a click, not a key: a menu opens at the pointer (drop)
	mouseY    int
	overBar   barPoint  // the scrollbar cell under the mouse: its slider hovers
	overTab   string    // the tab under the mouse, in any frame: it hovers
	overX     string    // the tab whose ✕ is under the mouse: the ✕ raises
	sashAt    sash      // the divider under the mouse, zero for none
	sashSince time.Time // when the mouse came onto it
	mouseAt   time.Time
	tip       string              // the name and key of the button under the mouse in the frame being drawn
	sessTabs  map[string][]string // each workspace's sessions opened over the editor area, their tabs in its strip: roots, in the order opened
	sessAfter map[string][]string // a session tab moved among the files: the files' ids before it then (sessPos)
	tipDue    time.Time           // when the tipWakeMsg on its way comes, zero for none
	tipOver   bool                // the tip goes over its row, not under: it would hide the rows the pointer goes on to
	tipSeen   time.Time           // when a tip was last drawn: moving on, the next one shows at once
	linkBar   *linkBar            // the buttons over a terminal link, nil for none
	hostCard  *hostCard           // the card of the host under the pointer in Sessions, nil for none
	tipOff    time.Time           // a key or a click puts the tip away until the pointer moves
	wires     wires               // the lines between the panels of the frame being drawn
	frame     *frame              // the layout while View draws, which asks for it row by row; nil otherwise
	drawn     *tea.View           // the last frame View drew, which a still message gets again
	drawnAt   time.Time           // when View drew it
	base      *base               // the frame under a drag's overlays (baseKey)
	covered   bool                // the last frame had boxes over its panels
	written   []string            // the last frame's rows as written, under the menu bar
	did       frameChange         // what the message being handled changed, set by what handles it
	owed      frameChange         // what changed since the last frame, all messages together
	due       frameChange         // what the next frame draws: owed, or nothing while a motion waits for it
	redrawDue bool                // a redrawMsg is on its way for the motion View skipped
	index     struct {            // workspace file list for quick open and the Files filter
		ws    string
		files []string
		at    time.Time
	}

	// fits and cuts are the rows fitted in this frame and the last, and cut
	// around an overlay (overlayBox).
	fits     memo[fitKey, string]
	cuts     memo[cutKey, [2]string]
	bars     memo[box, *barDrawn] // the panels by where they are, as drawn last
	joined   kept[[3]string]      // the frame's rows, each of the left panel's, the main area's and the right one's
	carets   []caretRow           // the last frame's rows, without the caret
	around   []besideBox          // what shows beside the modal's box, by the box's row
	content  joinedRows           // the last frame with no modal over it
	hairs    hairs                // the lines between the panels, and those of the divider under the pointer
	litHairs hairs
	status   statusDrawn
	// segBuf and headBuf hold the pieces of a frame's edge or of the status
	// row, and the lines in the way of a panel's head, while it is put
	// together.
	segBuf  []seg
	headBuf []byte
	dims    memo[[3]string, string] // pieces of rows under a centered modal by the terminal's colors, dimmed: this dimmed frame's and the last's (dimmer)
	// halves are dimmed's colors halfway to the background, for the
	// terminal's colors they were blended with.
	halves struct {
		to   [2]string
		dark bool
		of   map[ink]string
	}

	ex  explorer
	scm scmView
	ag  agents
	sr  searchView

	failed      *failure // the last error in full, nil before the first
	lastCommand string   // the command palette entry run last, listed first next time
	pv          preview
	ptab        panelTab // the bottom panel's tab: Terminal, Problems
	termScroll  tabScroll
	probs, refs *peek // the panel's Problems, and the References inline; nil for none
	lsps        lspPool
	// lsp_diagnostics: the servers' readers leave diagnostics in diagIn;
	// diags are each file's, probDeco the colors they give Files and
	// Changes. diagSeen and diagSeq time the shown editor's sync,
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
	closed    map[string][]preview // each workspace's files closed, the last one last (reopenClosed)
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
	spinMsg       struct{} // turns every working session's ⠴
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
		wss []proto.Workspace
		ss  []proto.Session
	)

	st, err := fetchState()
	if err != nil {
		return err
	}

	ahead, asked := gitAhead(cmp.Or(dir, st.LastWorkspace))

	if dir == "" { // else the list comes once dir is on it
		_ = proto.Call("workspace.list", nil, &wss) // an empty list opens the directory pando starts in
	}

	ws, last := lastWorkspace(dir, st, wss)
	if !last {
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

	if ws == asked {
		m.gitAhead = ahead
	}

	if stale {
		m.modal = staleModal(len(ss))
	}

	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(200) // the next frame makes garbage of the last one: half the collections for a few MB
	}

	prog := tea.NewProgram(m, tea.WithEnvironment(proto.WithoutNoColor(os.Environ())), tea.WithOutput(defaultCursor{os.Stdout}))

	go sendInputs(m.inputs, prog.Send) // one ordered writer, so keystrokes never reorder

	_, err = prog.Run()

	m.kitty.forgetSent(time.Now()) // the terminal read those it ever will
	m.kitty.forgetProbe()

	if m.shape != "" {
		_, _ = os.Stdout.WriteString(passthrough(ansi.SetPointerShape("default"))) // the terminal's own again; it is gone or it listens
	}

	return err
}

// sendInputs sends what is typed to its sessions, in order and without
// waiting for the answers: a key is a trip to a host and back. A dead session
// drops its keystrokes; one whose program reads none says so once, not at
// every key. It is shown without waiting: Update, blocked on a full inputs,
// takes no message until this has read on.
func sendInputs(inputs <-chan proto.InputParams, show func(tea.Msg)) {
	conn := proto.NewConn(proto.SocketPath())
	defer conn.Close()

	answers, read := make(chan func(any) error, cap(inputs)), make(chan struct{})

	go func() {
		defer close(read)

		full := false

		for answer := range answers {
			err := answer(nil)
			was := full

			full = err != nil && strings.Contains(err.Error(), proto.ErrInputFull)
			if full && !was {
				go show(flashMsg{err.Error(), true})
			}
		}
	}()

	for p := range inputs {
		answers <- conn.Start("session.input", p)
	}

	close(answers)
	<-read
}

// appCursor is the cursor of a session whose screen is drawn in in from its
// column left, in the style its app asked for with DECSCUSR; 0 and 1 leave it
// to the terminal (defaultCursor). nil while it is hidden, or past in: the
// screen is of another size until the session has the new one.
func appCursor(in box, scr proto.Screen, left int) *tea.Cursor {
	x, y, n := scr.CursorX-left, scr.CursorY, scr.CursorStyle
	if !scr.CursorVisible || x < 0 || x >= in.w || y >= in.h {
		return nil
	}

	c := tea.NewCursor(in.x+x, in.y+y)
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
		st: st, wss: wss, sessions: ss, dark: true, events: events, hidden: [2]bool{st.Hidden, st.HiddenR},
		inputs: make(chan proto.InputParams, 512), mouseY: -1, edIdx: -1, navAt: -1,
		ambiguous:  true, // until the terminal answers that it disambiguates keys
		diagIn:     newDiagBox(),
		diags:      map[string][]lsp.Diagnostic{},
		diagFailed: map[string]diagFailMsg{}, diagWarned: map[string]bool{},
		lines:  map[string]*proto.Conn{},
		unsent: map[[2]string]*proto.Draft{},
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
	m.us.v, m.mp.v = viewUsage, viewMachines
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
	m.askContinue()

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

func hexColor(c ink) string {
	if c == 0 {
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
	return func() tea.Msg {
		st, err := fetchState()
		if err != nil {
			return flashMsg{"state.get: " + err.Error(), true}
		}

		return stateMsg(st)
	}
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
	m.fitBar()
	m.eachGroup(m.syncWrap)
	m.fixFocus()
	m.ex.rebuild(m)
	m.scm.build(m)

	cmds := []tea.Cmd{do("state.set", map[string]any{"settings": patch}), m.leaveModules()}

	if _, ok := patch["menu"]; ok {
		cmds = append(cmds, m.fetchScreen())
	}

	if _, ok := patch["color_theme"]; ok {
		cmds = append(cmds, m.recolor())
	}

	cmds = append(cmds, m.syncTabs())

	return tea.Batch(cmds...)
}

// recolor renders what each group shows again in the new palette: Settings,
// where the theme is picked, may stand beside a file.
func (m *Model) recolor() tea.Cmd {
	var cmds []tea.Cmd

	m.eachGroup(func() {
		m.pv.raw = ""
		cmds = append(cmds, m.pv.load(m))
	})

	return tea.Batch(cmds...)
}

// tickGit is the tick's refresh: git at most a tenth of the time, so a
// worktree whose status takes a second is read every ten, not every two.
// What changes it here (a save, a stage, a commit) refreshes at once.
func (m *Model) tickGit() tea.Cmd {
	if m.gitIdle > 0 && m.indexMoved() { // a stage or commit from a shell pando does not run
		m.gitAwake()
	}

	if time.Now().Before(m.gitNext) || !m.polledGit() {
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

	if ahead := m.gitAhead; ahead != nil {
		m.gitAhead = nil

		return func() tea.Msg { return <-ahead }
	}

	ws := m.ws

	repos := m.gitRepos // a repository cloned or removed shows within reposEvery
	if m.gitReposWs != ws || time.Since(m.gitReposAt) > reposEvery {
		repos = nil
	}

	return func() tea.Msg { return readGit(ws, repos) }
}

// readGit asks git for the status of ws's repositories, for which it looks
// first where repos is nil.
func readGit(ws string, repos []string) gitMsg {
	start := time.Now()

	msg := gitMsg{ws: ws, repos: repos, status: map[string]git.Status{}, index: map[string]string{}, deco: map[string]byte{}}
	if msg.repos == nil {
		msg.repos, msg.found = git.Discover(ws), true
	}

	stats := make([]struct {
		git.Status
		index string
		err   error
	}, len(msg.repos))

	git.Each(len(stats), func(i int) {
		stats[i].index = git.IndexStamp(msg.repos[i]) // before the status: one that moves meanwhile is read again
		stats[i].Status, stats[i].err = git.Stat(msg.repos[i])
	})

	for i, r := range msg.repos {
		if stats[i].err == nil {
			msg.status[r], msg.index[r] = stats[i].Status, stats[i].index
			maps.Copy(msg.deco, git.Decorations(r, stats[i].Status))
		}
	}

	msg.took = time.Since(start)

	return msg
}

// gitAhead starts the first refresh for dir while the daemon still lists the
// workspaces, and returns the directory as git names it; "" when dir is not a
// worktree's own, as no workspace is it then.
func gitAhead(dir string) (chan gitMsg, string) {
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil || dir == "" {
		return nil, ""
	}

	if _, err := os.Lstat(filepath.Join(dir, ".git")); err != nil {
		return nil, ""
	}

	ahead := make(chan gitMsg, 1)
	go func() { ahead <- readGit(dir, nil) }()

	return ahead, dir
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

	same := m.gitLast != nil && maps.EqualFunc(msg.status, m.gitLast, git.Status.Equal) && maps.Equal(msg.index, m.gitIndex)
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

// sideW is a panel's width until it is resized, minSideW what it narrows to
// for the main area, where every view still says what it has to, and shutSideW
// the least it is dragged to, where ≡, the tab in front and » still fit: let go
// narrower, it folds away. Under narrowW columns it has no place of its own.
const (
	sideW     = 40
	minSideW  = 26
	shutSideW = 22
	narrowW   = 80
)

// narrow reports a screen with no room for the panel beside the main area: it
// is drawn over that then, while it has the keyboard.
func (m *Model) narrow() bool { return m.w < narrowW }

// panels places the panels and the main area between them, their frames
// included; a panel narrows before the main area goes under minEditor.
func (m *Model) panels() frame {
	if m.frame != nil {
		return *m.frame
	}

	switch {
	case m.narrow() && m.focus == onSide:
		return frame{side: rect{0, min(m.sideWidth(0)+2, m.w)}, main: rect{0, m.w}}
	case m.narrow():
		return frame{main: rect{0, m.w}}
	}

	var at [2]int // the panels' columns, 0 for one folded away

	for side := range at {
		if w := m.sideWidth(side); w > 0 && m.hasPanel(side) {
			at[side] = w + 2
		}
	}

	left := max(min(at[0], m.w-minEditor-at[1]), min(at[0], minSideW+2))
	right := max(min(at[1], m.w-minEditor-left), min(at[1], minSideW+2))

	return frame{side: rect{0, left}, main: rect{left, m.w - left - right}, right: rect{m.w - right, right}}
}

// hasPanel reports views docked at side, on screen or folded away.
func (m *Model) hasPanel(side int) bool { return m.sideOf(m.side) == side || m.otherView() != noView }

// folded reports a panel at side folded away: the edge of the screen pulls it
// out again.
func (m *Model) folded(side int) bool {
	return !m.narrow() && m.hasPanel(side) && m.sideWidth(side) == 0
}

// dragged reports the edge of the panel at side held.
func (m *Model) dragged(side int) bool {
	return m.drag != nil && m.drag.moved && m.drag.kind == []int{dragDivider, dragDividerR}[side]
}

// shutting reports the panel at side dragged so narrow that letting go folds it
// away: it dims.
func (m *Model) shutting(side int) bool { return m.dragged(side) && m.drag.w < shutSideW }

// sideWidth is how wide the panel at side is to be inside its frame: where its
// edge is dragged to, down to nothing, else as it was left, 0 for folded away.
func (m *Model) sideWidth(side int) int {
	switch {
	case m.dragged(side):
		return max(m.drag.w, 0)
	case m.hidden[side] && !m.narrow():
		return 0
	}

	return m.keptWidth(side)
}

// keptWidth is how wide the panel at side was left, folded away or not.
func (m *Model) keptWidth(side int) int {
	return max(cmp.Or([]int{m.st.Width, m.st.WidthR}[side], sideW), shutSideW)
}

// layout is the left panel and the main area.
func (m *Model) layout() (side, main rect) {
	f := m.panels()

	return f.side, f.main
}

// viewRect is the columns inside the frame of the panel view v is docked in,
// none while it is not on screen, or of the group it is a tab in.
func (m *Model) viewRect(v view) rect {
	if p := m.tabPane(v); p != nil {
		in := m.boxOf(p).main()
		return rect{in.x, in.w}
	}

	f := m.panels()

	r := f.side
	if m.sideOf(v) == 1 {
		r = f.right
	}

	if r.w == 0 {
		return rect{}
	}

	return rect{r.x + 1, r.w - 2}
}

// sideRect is viewRect of the panel that has the keyboard, or had it last.
func (m *Model) sideRect() rect { return m.viewRect(m.side) }

// setWidth makes the panel that has the keyboard w cells wide.
func (m *Model) setWidth(w int) { m.setSideWidth(m.sideOf(m.side), w) }

// setSideWidth makes the left panel, side 0, or the right one w cells wide
// inside, as far as the main area lets it: wider than there is room for keeps
// the width set on a wider screen.
func (m *Model) setSideWidth(side, w int) {
	width := &m.st.Width
	drawn := func() int { return m.panels().side.w }

	if side == 1 {
		width = &m.st.WidthR
		drawn = func() int { return m.panels().right.w }
	}

	was, before := *width, drawn()
	*width = max(w, shutSideW)

	if now := drawn(); now != before {
		was = now - 2
	}

	*width = was
}

// saveSides has the daemon keep the panels' widths and which are folded away,
// one on screen for a visit as it will be after it.
func (m *Model) saveSides() tea.Cmd {
	hidden := m.hidden
	if m.visit != nil {
		hidden = m.visit.hidden
	}

	return tea.Batch(do("state.set", map[string]any{
		"panel_width": m.st.Width, "panel_width_right": m.st.WidthR,
		"panel_hidden": hidden[0], "panel_hidden_right": hidden[1],
	}), m.fetchScreen())
}

// shown reports whether v is the view a panel shows, or a tab in front of its
// group.
func (m *Model) shown(v view) bool {
	if p := m.tabPane(v); p == m.cur {
		return m.showsPage(viewKeys[v])
	} else if p != nil {
		return m.tiled() && p.g.pv.kind == viewKeys[v] && (p.g.sess == "" || p.g.preview)
	}

	return (v == m.side || v == m.otherView()) && m.viewRect(v).w > 0
}

// focused reports the keyboard in view v.
func (m *Model) focused(v view) bool {
	return m.keyView() == v && (m.focus == onMain || m.sideRect().w > 0)
}

// keyView is the view with the keyboard, in its panel or its tab, noView for
// anything else.
func (m *Model) keyView() view {
	switch {
	case m.focus == onSide:
		return m.side
	case m.focus == onMain && m.showsPreview():
		return viewOf(m.pv.kind)
	}

	return noView
}

// panelH is the panels' rows: the line under them all and the status bar are
// below.
func (m *Model) panelH() int { return max(m.h-2, 1) }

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

// termRows is the height of the terminal panel in its frame, 0 while it is
// shut. Where it and the editor do not fit one over the other, the one with
// the keyboard has the room.
func (m *Model) termRows() int {
	switch {
	case !m.termOpen():
		return 0
	case m.termMax:
		return m.panelH()
	case m.panelH() < 2*minGroupH:
		return ifElse(m.focus == onPanel, m.panelH(), 0)
	}

	return max(min(cmp.Or(m.st.TermH, termH), m.panelH()-minGroupH), minGroupH)
}

// viewRows are the first row of view v, below its panel's tabs or its group's,
// and the one past its last.
func (m *Model) viewRows(v view) (top, end int) {
	if p := m.tabPane(v); p != nil {
		in := m.boxOf(p).main()
		return in.y, in.y + in.h
	}

	return frameTop, m.panelH()
}

// bodyTop is the first list row of view v, below the filter and the blank
// under it, and in Files the row that heads the tree.
func (m *Model) bodyTop(v view) int {
	top, _ := m.viewRows(v)

	return top + 2*b2i(m.filters[v].on) + b2i(v == viewFiles)
}

// bodyH is view v's list height.
func (m *Model) bodyH(v view) int {
	_, end := m.viewRows(v)

	return max(end-m.bodyTop(v), 1)
}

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

	rc := m.viewRect(v)
	if m.mouseX < rc.x || m.mouseX >= rc.x+rc.w {
		return -1
	}

	y := m.mouseY - m.bodyTop(v)
	if y < 0 || y >= m.bodyH(v) {
		return -1
	}

	if m.mouseX < rc.x+rc.w-1 { // asked first: whether there is a bar takes the whole list
		return y
	}

	if _, ok := m.listBar(v, y); ok { // the scrollbar is not the row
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
func (m *Model) rowColors(v view, selected, hovered bool) (ink, style) {
	base := plain
	if pal.selFg != 0 {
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

	return 0, plain
}

// fixFocus moves the keyboard off a panel that is no longer on screen.
func (m *Model) fixFocus() {
	if m.focus == onPanel && m.termRows() == 0 || m.focus == onSide && m.sideRect().w == 0 {
		m.focus = onMain
	}
}

// cycleFocus is ctrl+]: the left panel, each editor group, the terminal, then
// the right panel. One folded away is passed by while the other shows.
func (m *Model) cycleFocus() tea.Cmd {
	groups := []*pane{m.cur}
	if m.tiled() {
		groups = m.grid.leaves()
	}

	other := m.otherView()

	switch next := slices.Index(groups, m.cur) + 1; {
	case m.focus == onSide && other != noView && m.sideOf(m.side) == 1 && !m.hidden[0]:
		m.front(other)
		return m.focusSidebar()

	case m.focus == onSide:
		return tea.Batch(m.focusGroup(groups[0]), m.fetchScreen())
	case m.focus == onMain && next < len(groups):
		return tea.Batch(m.focusGroup(groups[next]), m.fetchScreen())
	case m.focus == onMain && m.termOpen():
		m.focus = onPanel
		return m.fetchScreen()
	}

	to := b2i(!m.hidden[1] || m.hidden[0])
	if other != noView && m.sideOf(m.side) != to {
		m.front(other)
	}

	return m.focusSidebar()
}

// showView shows view v with the keyboard in it, in its panel or, once it is
// out, its tab.
func (m *Model) showView(v view) tea.Cmd {
	m.visit = nil

	if p := m.tabPane(v); p != nil {
		return tea.Batch(m.focusGroup(p), m.showEditor(m.tabNow(-1, viewTabID(v))), refreshView(v), m.fetchScreen())
	}

	m.front(v)

	return tea.Batch(m.focusSidebar(), refreshView(v))
}

// refreshView asks for what view v shows that no tick brings.
func refreshView(v view) tea.Cmd {
	if v == viewUsage {
		return refreshUsage()
	}

	if v == viewMachines {
		return loadFound()
	}

	return nil
}

// visit is the panel as alt+e or alt+g found it, and the part of the screen
// that had the keyboard.
type visit struct {
	side   view
	other  view
	hidden [2]bool
	focus  int
}

// toggleView is alt+e and alt+g: view v with the keyboard in it, and from
// there the way back; a tab stays where it was put.
func (m *Model) toggleView(v view) tea.Cmd {
	if m.focused(v) && m.focus == onSide {
		return m.back()
	}

	return m.visitView(v)
}

// visitView shows view v until back gives the screen its panel and its
// keyboard as they were: with a file open from an earlier visit, the panel as
// that one found it.
func (m *Model) visitView(v view) tea.Cmd {
	if m.tabPane(v) != nil {
		return m.showView(v)
	}

	from := &visit{side: m.side, other: m.other, hidden: m.hidden, focus: m.focus}
	if m.visit != nil {
		from.side, from.other, from.hidden = m.visit.side, m.visit.other, m.visit.hidden
		if m.focus == onSide {
			from.focus = m.visit.focus
		}
	}

	cmd := m.showView(v)
	m.visit = from

	return cmd
}

// openSearch is ⌃⇧f: Search with the cursor in its query.
func (m *Model) openSearch() tea.Cmd { return tea.Batch(m.visitView(viewSearch), m.sr.focus()) }

// back is esc in a list: the keyboard goes to where it was before alt+e,
// alt+g or ⌃⇧f, else to the main area. A view's tab closes, as a file's.
func (m *Model) back() tea.Cmd {
	if m.focus == onMain && m.keyView() != noView {
		return m.leaveEditor(m.edIdx)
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

	m.side, m.other, m.hidden, m.visit = m.visit.side, m.visit.other, m.visit.hidden, nil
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

	end := []item{{label: "Close (keeps running)", run: func(m *Model) tea.Cmd { return m.closeSessTab(id) }}}
	if !m.harness(s) {
		end = []item{{label: "Close", run: func(m *Model) tea.Cmd { return tea.Batch(m.endTerm(id), m.closeSessTab(id)) }}}
	}

	if canSleep(*s) {
		end = append(end, item{label: "Sleep Session", run: func(m *Model) tea.Cmd { return m.sleepSession(id) }})
	}

	return m.menuOf(menuGroups(
		[]item{
			{label: "Rename…", run: func(m *Model) tea.Cmd { return m.renameSession(id) }},
			{label: flagLabel(*s), run: flagSession(*s)},
		},
		m.moveItems(id),
		append(end,
			item{label: "Kill Session…", run: func(m *Model) tea.Cmd { return m.confirmKill(id) }},
		)), m.mouseX, m.mouseY)
}

// drop opens md at what asked for it: under the pointer after a click, which
// so stays where it is, else under the row selected in Sessions while that has
// the keyboard, else under the last tab. Nil, nothing to ask, opens nothing.
func (m *Model) drop(md *modal) tea.Cmd {
	if md == nil {
		return nil
	}

	switch {
	case m.clicked:
		md.x, md.y = max(m.mouseX-1, 0), m.mouseY+1
	case m.focus == onSide && m.side == viewAgents:
		md.x, md.y = m.viewRect(viewAgents).x+1, m.bodyTop(viewAgents)+m.ag.l.sel-m.ag.l.top+1
	default:
		md.x, md.y = m.afterTabs(), m.stripY()+1
	}

	m.modal = md

	return nil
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
		item{label: "New Terminal", hint: "^⇧`", run: (*Model).openNewTerm})
	if id := m.tv.id; m.session(id) != nil {
		items = append(items, item{label: "Kill Terminal…", run: func(m *Model) tea.Cmd { return m.confirmKill(id) }})
	}

	if len(m.termSessions()) > 1 {
		items = append(items, item{label: "Next Terminal", run: func(m *Model) tea.Cmd { return m.cycleTerm(1) }},
			item{label: "Previous Terminal", run: func(m *Model) tea.Cmd { return m.cycleTerm(-1) }})
	}

	return append(items, item{label: "Close Terminal", hint: "^`", run: func(m *Model) tea.Cmd {
		if !m.termOpen() {
			return nil
		}

		return m.closeTerminal()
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

// toggleSidebar is ⌃b: the panels on screen folded away, or those back; on a
// narrow screen, where one lies over the main area, it opens with the keyboard
// in it.
func (m *Model) toggleSidebar() tea.Cmd {
	m.visit = nil // hidden or shown by hand, it stays so

	switch {
	case !m.narrow():
		if m.sidesShown() {
			m.unhide, m.hidden = m.hidden, [2]bool{true, true}
		} else if m.hidden = m.unhide; !m.sidesShown() {
			m.hidden = [2]bool{}
		}

		m.fixFocus()

		return m.saveSides()

	case m.focus == onSide:
		m.focus = onMain
	default:
		m.focus = onSide
	}

	return m.fetchScreen()
}

// sidesShown reports a panel beside the main area.
func (m *Model) sidesShown() bool {
	f := m.panels()

	return f.side.w > 0 || f.right.w > 0
}

// focusSidebar puts the keyboard in the panel, unhidden.
func (m *Model) focusSidebar() tea.Cmd {
	m.focus = onSide
	if !m.narrow() {
		m.hidden[m.sideOf(m.side)] = false
	}

	return m.fetchScreen()
}

// toggleRendered is ⌃⇧v: Markdown as source or rendered.
func (m *Model) toggleRendered() tea.Cmd {
	if !m.showsPreview() || m.pv.kind != pvFile || !isMarkdown(m.pv.path) {
		return flash("open a Markdown file first", true)
	}

	return m.pv.toggleMarkdown(m, 1)
}

// viewTip names view v and its key, for its tab.
func viewTip(v view) string { return strings.TrimSpace(viewTitles[v] + "  " + showKeys[v]) }

// tipWakeMsg wakes View once the pointer has rested tipDelay, for the tip of
// what is under it, and again at tipLinger, when the tip goes; due is when it
// was sent for.
type tipWakeMsg struct{ due time.Time }

// motionGap is the least time between the frames mouse motion draws. Bubble
// Tea draws after every message but puts at most 60 frames a second on the
// terminal, and a pointer dragged fast sends a motion per cell crossed, so
// drawing each one queues them up and the drag trails the pointer. Tests set
// it to 0: every motion draws.
var motionGap = time.Second / 60

// redrawMsg draws the frame motion skipped, the pointer where it stopped.
type redrawMsg struct{}

// tipLinger is how long after the pointer stopped its tip stays: terminals
// send no event for a mouse that left.
const tipLinger = 3 * time.Second

// tipShown reports whether the pointer has rested long enough for a tip, or
// just moved on from one, as VS Code's toolbars show the next at once; and
// not so long that it should be gone, nor since a key or a click: a tip
// never sits over what is typed.
func (m *Model) tipShown() bool {
	d := time.Since(m.mouseAt)

	return m.mouseAt.After(m.tipOff) && d < tipLinger && (d >= tipDelay || time.Since(m.tipSeen) < tipDelay)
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
	case d < tipLinger:
		due = m.mouseAt.Add(tipLinger)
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
	from := m.ag.selected(m) // before the session on screen changes the tree's order
	if path == m.ws {
		return m.ag.reveal(m, from, path)
	}

	saved := tea.Batch(m.saveEditors(), m.saveTerm(), m.saveDrafts()) // the panel's too
	m.savedDrafts = map[string]string{}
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

	unfolded := m.ag.reveal(m, from, path) // once the session it shows is on screen: an asleep one takes its project on top

	restored := tea.Batch(m.restoreEditors(), m.onDrafts(nil)) // with the text not taken yet, before the daemon lists what it has
	// A session over the editor is what shows, the tabs waiting in the strip.
	m.preview = m.preview && m.sess == ""
	// The panel as this workspace left it: open or shut, maximized or not,
	// on the tab and the shell it showed.
	m.savedTerm, m.tv.id, m.tv.term = m.st.Terminals[path], "", term{}
	m.termMax = m.savedTerm.Max && m.termOpen()
	m.ptab = panelTab(max(slices.Index(panelIDs, m.savedTerm.Panel), 0))

	if open != m.termOpen() && m.w > 0 { // New switches before the window has a size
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

	m.sess, m.preview, m.termMax = id, false, false
	m.cur.scroll.loose = false
	m.openSessTab(id)

	return tea.Batch(switched, m.ensureTerm(), m.fetchScreen(), m.refreshGit(), m.wake(id))
}

func (m *Model) session(id string) *proto.Session {
	if i := sessionAt(m.sessions, id); i >= 0 {
		return &m.sessions[i]
	}

	return nil
}

// sessionAt is the place of session id in ss, -1 for none.
func sessionAt(ss []proto.Session, id string) int {
	for i := range ss { // in place: IndexFunc copies half a kilobyte for each
		if ss[i].ID == id {
			return i
		}
	}

	return -1
}

func (m *Model) workspace(path string) *proto.Workspace {
	if i := m.workspaceAt(path); i >= 0 {
		return &m.wss[i]
	}

	return nil
}

// workspaceAt is the place of worktree path in wss, -1 for none. Where it was
// found last is looked at first: Sessions asks for each of its own.
func (m *Model) workspaceAt(path string) int {
	if i, ok := m.wsAt[path]; ok && i < len(m.wss) && m.wss[i].Path == path {
		return i
	}

	i := slices.IndexFunc(m.wss, func(w proto.Workspace) bool { return w.Path == path })
	if i < 0 {
		return -1
	}

	if m.wsAt == nil || len(m.wsAt) > len(m.wss) { // worktrees gone since are in it
		m.wsAt = make(map[string]int, len(m.wss))
	}

	m.wsAt[path] = i

	return i
}

// showsPreview reports whether the main area draws the preview.
func (m *Model) showsPreview() bool {
	return m.pv.kind != "" && (m.sess == "" || m.preview)
}

// showsSession reports a session filling the main area.
func (m *Model) showsSession() bool { return m.sess != "" && !m.preview }

// Update owns every message: keys and mouse, the daemon's events, and what
// the commands it started send back.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseMsg, tea.PasteMsg: // someone is looking: git is read every tick again
		m.gitAwake()
	}

	if _, ok := msg.(tea.KeyPressMsg); ok { // what a key changed, the user saw change
		m.ag.before.at = time.Time{}
	}

	was := m.pointed(msg)
	m.did = everything

	_, cmd := m.update(msg)
	cmd = tea.Batch(cmd, m.prune())
	m.settle()

	if m.modal != nil && m.drag != nil { // the box has the pointer now, the button's release too
		cmd = tea.Batch(cmd, m.endDrag())
	}

	if m.bigImage != (imageSpot{}) && !m.bigInFront() { // left for another tab or group: the grid comes back
		m.bigImage = imageSpot{}
		cmd = tea.Batch(cmd, m.fetchScreen())
	}

	for id, c := range m.lines {
		if !m.inView(id) && (id != m.tv.id || !m.termOpen()) { // a screen still waited for would count as a view
			c.Close()
			delete(m.lines, id)
		}
	}

	if m.focus == onMain { // nothing covers what has the keyboard
		m.termMax = false
	}

	if m.focus != onSide && !m.showsPreview() { // left for a session or a shell, nothing opened: the view stays
		m.visit = nil
	}

	m.ag.hold(m)

	m.noteDiags()
	m.noteOpened()

	change := m.changed(msg, was)
	m.owed = m.owed.and(change)
	m.due = m.owed

	_, motion := msg.(tea.MouseMotionMsg)
	_, redraw := msg.(redrawMsg)
	_, spin := msg.(spinMsg)
	_, blink := msg.(blinkMsg)
	_, play := msg.(playMsg)

	if !motion && !redraw && !spin && !blink && !play { // none of these changes what Sessions lists
		m.ag.laid = nil
	}

	if !motion && !redraw && !blink && !play { // nor what Machines says, whose rows have the ⠴ a spin turns
		m.mp.laid = nil
	}

	keep := motion || redraw // what lies under a drag changes with anything but its motion
	if m.base != nil && m.base.key.md != nil {
		keep = keep || forBox(msg) // under a modal, with anything it does not take
	}

	if !keep && change != (frameChange{}) {
		m.base = nil
	}

	if !spin || m.turned { // else the next message may bring a spinner on screen
		cmd = tea.Batch(cmd, m.spinLater())
	}

	return m, tea.Batch(cmd, m.noteEdits(), m.noteGutter(), m.placeImages(), m.measure(), m.motionFrame(msg))
}

// forBox reports a message only the modal's box draws: a key, the pointer
// over it or the text quick open found.
func forBox(msg tea.Msg) bool {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseWheelMsg, quickTextMsg:
		return true
	}

	return false
}

// noteOpened puts the session on screen first in opened, and Sessions'
// selection on its row, however it got there: a switch, a worktree entered, a
// tab moved, a group focused.
func (m *Model) noteOpened() {
	if !m.showsSession() || len(m.opened) > 0 && m.opened[0] == m.sess {
		return
	}

	m.opened = slices.Insert(slices.DeleteFunc(m.opened, func(id string) bool { return id == m.sess }), 0, m.sess)

	if s := m.session(m.sess); s != nil {
		m.ag.follow(m, &agRow{kind: agSession, project: m.projectOf(s.Workspace), s: s})
		m.ag.snap(m)
	}
}

// motionFrame keeps mouse motion to a frame per motionGap: a motion sooner
// than that after the last frame gets it again, and the frame after it
// comes once the gap is over.
func (m *Model) motionFrame(msg tea.Msg) tea.Cmd {
	wait := motionGap - time.Since(m.drawnAt)
	if _, ok := msg.(tea.MouseMotionMsg); !ok || m.drawn == nil || wait <= 0 {
		return nil
	}

	m.due = frameChange{}
	if m.redrawDue {
		return nil
	}

	m.redrawDue = true

	return tea.Tick(wait, func(time.Time) tea.Msg { return redrawMsg{} })
}

func (m *Model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h, m.barH = msg.Width, msg.Height, 0
		m.fitBar()
		m.fixFocus()

		if md := m.modal; md != nil && md.setTab != nil { // quick open cuts its lines of text to the box anew
			_ = md.setTab(m, md.tab) // the same query: nothing to search
		}

		// A new font size resizes the window too, as does a tmux client in another terminal.
		return m, tea.Batch(m.fetchScreen(), m.kitty.ask(), askTerminal)

	case uv.KittyGraphicsEvent, uv.CellSizeEvent:
		askFile := m.kitty.askFile(msg)
		if m.kitty.answered(msg) {
			cmd := tea.Batch(askFile, m.fetchScreen())
			m.eachGroup(func() { cmd = tea.Batch(cmd, m.pv.showImage(m)) }) // an image file opened before the terminal answered

			return m, cmd
		}

		return m, askFile

	case tea.TerminalVersionMsg, terminalMsg:
		// ponytail: kitty since 0.36 draws the dot too, WezTerm only in its nightly builds.
		m.dotJoins = strings.HasPrefix(fmt.Sprint(msg), "ghostty")
		return m, nil

	case tea.KeyboardEnhancementsMsg:
		m.ambiguous = !msg.SupportsKeyDisambiguation()
		return m, nil

	case tea.ModeReportMsg: // what Bubble Tea switches its width method on
		if msg.Mode == ansi.ModeUnicodeCore && (msg.Value == ansi.ModeSet || msg.Value == ansi.ModeReset || msg.Value == ansi.ModePermanentlySet) {
			m.graphemes = true
			m.forgetRows() // they were made for a terminal that does not
		}

		return m, nil

	case tea.BackgroundColorMsg:
		m.dark, m.bg = msg.IsDark(), hexColor(inkOf(msg.Color)) // the palette follows it
		m.look()
		m.scm.styleInput(lookDark)
		m.pv.raw = ""

		return m, m.pv.load(m)

	case tea.ForegroundColorMsg:
		m.fg = hexColor(inkOf(msg.Color))
		return m, nil

	case blinkMsg:
		m.turned, m.pulsed = m.pulsed, false

		if !m.wantsBlink() {
			m.blinking, m.blinkOn = false, false
			return m, nil
		}

		m.blinkOn = !m.blinkOn

		return m, blinkTick()

	case echoMsg:
		m.did = frameChange{}
		m.tv.lapse(m, msg)
		m.eachGroup(func() { m.term.lapse(m, msg) })

		return m, nil

	case spinMsg: // Update's spinLater sends the next
		m.spinWake, m.spun = false, (m.spun+1)%len(spinFrames)
		m.turned, m.spins = m.spins, false

		return m, nil

	case redrawMsg:
		m.redrawDue = false
		return m, nil

	case relistedMsg:
		m.ex.relisted(m, msg)

		return m, nil

	case tickMsg:
		m.ex.rebuild(m)
		m.scm.fit(m) // the box learns its width when drawn: a resize rewraps it
		cmds := []tea.Cmd{tick(), m.blink(), m.tickGit(), m.ex.relist(m), m.saveWorkspace(), m.saveEditors(), m.saveTerm(), m.saveDrafts()}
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

		if m.viewOn(viewFiles) && m.filters[viewFiles].on && time.Since(m.index.at) > 10*time.Second {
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
	case draftsSentMsg:
		m.onDraftsSent(msg)
		return m, nil

	case quitMsg:
		return m, m.onQuit()
	case stateMsg:
		still, active := m.ag.anchor(m), m.st.Active
		was, barH := m.st, m.barH
		m.st, m.profileOn = proto.State(msg), nil
		// An older daemon leaves the panels out: they hold until this TUI ends.
		m.st.Width, m.st.WidthR, m.st.TermH = cmp.Or(m.st.Width, was.Width), cmp.Or(m.st.WidthR, was.WidthR), cmp.Or(m.st.TermH, was.TermH)
		if len(m.st.Left)+len(m.st.Right) == 0 {
			m.st.Left, m.st.Right = was.Left, was.Right
		}

		m.askContinue()

		still() // another TUI's pin adds rows above it
		m.look()
		m.fitBar()
		m.eachGroup(m.syncWrap)
		m.ex.rebuild(m)
		m.scm.build(m)
		m.fixFocus()

		var resized tea.Cmd
		if m.barH != barH { // the sessions get their row back, or give it
			resized = m.fetchScreen()
		}

		var recolored tea.Cmd

		if m.st.Settings.Theme != was.Settings.Theme { // set by another TUI, or the CLI
			recolored = m.recolor()
		}

		return m, tea.Batch(m.leaveModules(), m.syncTabs(), m.movedProfile(active), resized, recolored)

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

			if h.MicErr != "" && !slices.ContainsFunc(m.hosts, func(was proto.Host) bool { return was.Name == h.Name && was.MicErr == h.MicErr }) {
				m.flash(h.Name+" gets no microphone: "+h.MicErr, true)
			}
		}

		still := m.ag.anchor(m) // a machine's home decides which projects are one
		m.hosts, m.profileOn = msg, nil

		still()

		return m, nil

	case loadMsg:
		m.mp.onLoad(msg)
		return m, nil

	case measureMsg: // Update's measure sends the next
		m.mp.measuring = false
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

		alive := func(id string) bool { return sessionAt(msg, id) >= 0 }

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
			if m.showsPreview() && m.holder(next) == nil { // it ended behind a file, which stays: the neighbour waits there now
				m.sess, next = next, ""
			}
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
		m.askContinue()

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
				cmd = tea.Batch(cmd, m.fetchTerm(0))
			} else if m.termOpen() && m.ptab == ptTerm { // the last shell closed: so does the panel showing it
				return m, tea.Batch(cmd, m.closeTerminal())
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
		if msg.ws != m.ws { // the worktree left meanwhile
			return m, nil
		}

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
				image = tea.Batch(image, m.pv.showImage(m), m.pv.typeAhead(m))
			}
		})

		return m, tea.Batch(m.syncTabs(), image) // a file opened for the first time tells its indentation now

	case imageMsg:
		commands := ""

		m.eachGroup(func() {
			if m.pv.img.id == msg.img.id {
				m.pv.img = msg.img
				commands = msg.commands + m.pv.placeImage(m) // its editor may have another size by now
			}
		})

		play := msg.img.play

		switch {
		case commands == "" && play != nil: // its editor left
			return m, play.end("")
		case commands == "":
			return m, nil
		case play != nil:
			return m, tea.Batch(tea.Raw(m.kitty.write(commands)), m.onPlay(playMsg{from: play}))
		}

		return m, tea.Raw(m.kitty.write(commands))

	case playMsg:
		m.did = frameChange{} // the terminal draws the picture, the cells it fills stay
		return m, m.onPlay(msg)

	case indexMsg:
		m.onIndex(msg)

		if msg.query != "" && msg.ws == m.ws { // a link of the worktree left meanwhile opens nothing here
			return m, m.openQuery(msg)
		}

		return m, nil

	case quickFilesMsg:
		m.onIndex(msg.indexMsg)

		if msg.ws == msg.q.ws { // of the worktree its rows open in
			msg.q.onFiles(m, msg.files)
		}

		return m, nil

	case notesSentMsg:
		return m, m.onNotesSent(msg)
	case newSessionMsg:
		return m, m.onNewSession(proto.Session(msg))
	case besideMsg:
		return m, m.showBeside(proto.Session(msg))
	case newWorkspaceMsg:
		return m, m.onNewWorkspace(proto.Workspace(msg))
	case sessionWorktreeMsg: // switched there first, then the harness of its session
		return m, tea.Batch(m.onNewWorkspace(proto.Workspace(msg)), m.harnessPicker(msg.Path))
	case focusSessionMsg:
		if m.session(string(msg)) == nil { // gone meanwhile: the keyboard stays
			return m, nil
		}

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
		var follow tea.Cmd

		if msg.moved != "" {
			follow = m.followMove(msg.moved, msg.path)

			if i := slices.Index(m.ex.clip, msg.moved); i >= 0 { // pasted once, as in VS Code
				m.ex.clip = slices.Delete(m.ex.clip, i, i+1)
				m.ex.cut = len(m.ex.clip) > 0
			}
		}

		m.ex.forget() // a host's folders show it
		m.ex.reveal(m, msg.path)

		return m, tea.Batch(flash(msg.text, false), follow, m.refreshGit())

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
		if answer, ok := m.kitty.typedAnswer(msg); answer != nil {
			return m.Update(answer)
		} else if ok {
			return m, nil
		}

		m.tipOff, m.clicked = time.Now(), false
		m.linkBar, m.hostCard = nil, nil

		k, ok := m.unspill(msg)
		if !ok {
			return m, nil
		}

		return m, m.key(k)

	case tea.PasteMsg:
		return m, m.paste(msg)
	case clipMsg:
		if msg.to != m.pasteTarget() { // the keyboard went elsewhere while the clipboard was read
			return m, nil
		}

		return m, m.paste(tea.PasteMsg{Content: msg.text})

	case tea.MouseMsg:
		msg = m.underBar(msg)
		if _, click := msg.(tea.MouseClickMsg); click {
			m.clicked = true
		}

		cmd := m.mouse(msg)
		if _, moved := msg.(tea.MouseMotionMsg); !moved { // a click's release, or the wheel, too
			m.tipOff = time.Now()
		}

		return m, tea.Batch(cmd, m.trackSash(), m.tipLater(), m.setPointer(m.pointerShape()))

	case tea.BlurMsg:
		m.linkBar, m.hostCard = nil, nil

		return m, m.setPointer("default")

	case sashMsg: // the pointer has rested: View lights the sash
		return m, nil
	case stripTickMsg:
		return m, m.stripTick(msg)
	case tipWakeMsg: // the pointer has rested: View shows the tip under it, or takes it down
		if msg.due.Equal(m.tipDue) {
			m.tipDue = time.Time{}
		}

		m.restLink()
		m.restHost()

		return m, tea.Batch(m.tipLater(), m.setPointer(m.pointerShape())) // over a button, as the frame since found out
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

	for _, in := range m.sr.boxes() {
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

// lineBreaks are the line ends a paste comes with: most terminals send a
// line feed as \r, the clipboard may hold \r\n.
var lineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// paste puts a paste where the keyboard is: into a session with the bytes the
// terminal sent, into pando's own text with its lines ended by \n.
func (m *Model) paste(msg tea.PasteMsg) tea.Cmd {
	var cmd tea.Cmd

	raw := msg.Content
	msg.Content = lineBreaks.Replace(raw)

	t, id := m.focusedTerm()

	switch {
	case m.modal != nil && m.modal.form != nil:
		cmd = m.modal.form.paste(msg)
	case m.modal != nil && m.modal.hasInput():
		md, before := m.modal, m.modal.input.Value()
		cmd = md.input.Update(msg)
		cmd = tea.Batch(cmd, md.typed(m, before)) // as typed: quick open searches a pasted query

	case m.modal != nil: // a question or a menu takes none, nor does what is under it

	case t != nil && t.find.editing: // the terminal's find, not its shell, nor a file's find left open
		cmd = t.find.input.Update(msg)
		cmd = tea.Batch(cmd, t.search(m, id, 2))

	case m.focus == onMain && m.searchesSettings():
		cmd = m.set.find(msg)
	case m.focused(viewGit) && m.scm.input.Focused(): // the box keeps its caret while the keyboard is elsewhere
		m.scm.input, cmd = m.scm.input.Update(msg)
		m.scm.fit(m)

	case m.focused(viewSearch) && m.sr.editing():
		boxes := m.sr.boxes()
		in := boxes[max(slices.IndexFunc(boxes, (*textBox).Focused), 0)]

		cmd = in.Update(msg)
		cmd = tea.Batch(cmd, m.sr.restart(m))

	case m.focus == onMain && m.showsSession():
		m.term.scroll, m.term.sized = 0, termSize{}
		cmd = tea.Batch(m.closeImage(), m.pasteTo(m.sess, raw))

	case m.termFocused() && m.tv.id != "":
		m.tv.scroll, m.tv.sized = 0, termSize{}
		cmd = m.pasteTo(m.tv.id, raw)

	case m.keyView() != noView:
		v := m.keyView()
		dropped := droppedPaths(msg.Content)

		switch {
		case m.filters[v].editing:
			cmd = m.filters[v].input.Update(msg)
			m.refilter(v)

		case v == viewFiles && dropped != nil: // a terminal drops files as their paths
			cmd = m.ex.drop(m, dropped)

		case v == viewFiles: // a terminal that turns ^v into a paste
			if a := m.ex.action("ctrl+v"); a != nil {
				cmd = a(m)
			}
		}

	case m.focus == onMain && m.showsPreview(): // a find left open under a session takes nothing
		cmd = m.pv.paste(m, msg)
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
			// Listed before it is switched to: one just made is in no list yet.
			cmds = append(cmds, tea.Sequence(loadSessions(), func() tea.Msg { return focusSessionMsg(f.Session) }))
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
	if d := m.drag; d != nil && k.String() == "esc" {
		if cmd := m.endDrag(); d.moved { // the key was for the drag, not for what is under it
			return cmd
		}
	}

	if m.modal != nil {
		// The palette and Quick Open replace any modal; a list keeps ⌃p as ↑.
		switch s := k.String(); {
		case s == "ctrl+shift+p" && slices.Equal(m.modal.tabs, qoTabs): // quick open: its Actions tab
			return m.modal.setTab(m, qoActions)

		case s == "ctrl+shift+p":
			m.modal.dismiss(m)
			return m.openQuick(qoActions)

		case s == "ctrl+p" && (m.modal.form != nil || m.modal.dialog || m.modal.items == nil):
			m.modal.dismiss(m)
			return m.openQuick(qoAll)

		case s == "ctrl+v":
			return m.pasteClipboard()
		}

		return m.modal.key(m, k)
	}

	m.fixFocus()

	if m.bigImage.img != 0 && m.focus == onMain { // any key takes the image back, and all but esc go on to what it covers
		back := m.closeImage()
		if k.String() == "esc" {
			return back
		}

		return tea.Batch(back, m.key(k))
	}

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
	if cmd, taken := m.boxKey(v, k); taken {
		return cmd
	}

	switch s {
	case "q":
		return m.confirmQuit()
	case "ctrl+c":
		if v != viewFiles { // Files' Copy, as VS Code's; q and esc still quit
			return m.quit()
		}

	case ",":
		return m.openSettings()

	case "b":
		return m.toggleSidebar()
	case "<", ">":
		d := 4
		if s == "<" {
			d = -4
		}

		m.setWidth(m.sideRect().w + d)

		return m.saveSides()

	case "tab":
		if m.sess != "" || m.pv.kind != "" {
			m.focus = onMain
		}

		return nil

	case "esc":
		return m.leaveView(v)
	}

	return m.viewKey(v, k)
}

// boxKey is a key in view v for the text box with the keyboard, or one that
// opens its filter; false for any other.
func (m *Model) boxKey(v view, k tea.KeyPressMsg) (cmd tea.Cmd, taken bool) {
	switch s := k.String(); {
	case m.filters[v].editing:
		return m.filterKey(v, k), true
	case v == viewGit && m.scm.input.Focused():
		return m.scm.inputKey(m, k), true
	case v == viewSearch && m.sr.editing():
		return m.sr.inputKey(m, k), true
	case s != "ctrl+f" && s != "/" || v == viewUsage || v == viewMachines: // short enough to do without
		return nil, false
	case v == viewSearch:
		return m.sr.focus(), true
	}

	return m.startFilter(v), true
}

// leaveView is esc in view v: its filter goes first, then what is marked in
// Files, then a drop on its way to a host, else the keyboard goes back.
func (m *Model) leaveView(v view) tea.Cmd {
	switch {
	case m.filters[v].on:
		m.clearFilter(v)
	case v == viewFiles && len(m.ex.marked) > 0:
		m.ex.marked = nil
	case m.up != nil: // a terminal's esc goes to it
		m.up.stop()
	default:
		return m.back()
	}

	return nil
}

func (m *Model) viewKey(v view, k tea.KeyPressMsg) tea.Cmd {
	switch v {
	case viewFiles:
		return m.ex.key(m, k)
	case viewGit:
		return m.scm.key(m, k)
	case viewSearch:
		return m.sr.key(m, k)
	case viewUsage:
		return m.us.key(m, k)
	case viewMachines:
		return m.mp.key(m, k)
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

func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	mo := msg.Mouse()

	m.pointer = mo
	if m.dragBox(msg) {
		return nil
	}

	// A modal owns the pointer: what lies under it keeps the hover it had,
	// the row a right click opened a menu on, as VS Code's context menu does.
	if m.modal != nil {
		if m.modal.bar == 0 || mo.Y >= 0 {
			return m.modal.mouse(m, msg)
		}

		if m.mouseY >= 0 { // off that row onto the menu row, the hover goes
			m.base = nil
		}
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

	if cmd, ok := m.linkBarMouse(msg); ok {
		return cmd
	}

	if cmd, ok := m.hostCardMouse(msg); ok {
		return cmd
	}

	if mo.Y == m.h-1 { // the status bar
		if click && mo.Button == tea.MouseLeft {
			return m.statusMouse(mo.X)
		}

		return nil
	}

	if mo.Y < 0 {
		return m.menuMouse(msg)
	}

	if mo.Y >= m.panelH() { // the line over the status bar too
		return nil
	}

	if click {
		defer m.closeEmptyFilters() // after the click lands in the layout it was aimed at

		m.stopEditing()
	}

	if s := m.sashUnder(mo.X, mo.Y); s != (sash{}) {
		if click && mo.Button == tea.MouseLeft {
			return m.grabSash(s, mo)
		}

		return nil
	}

	switch m.partAt(mo.X, mo.Y) {
	case onSide:
		return m.sideMouse(m.frontAt(mo.X), msg)
	case onPanel:
		return m.termMouse(msg, click)
	}

	return m.groupMouse(msg, click)
}

// keyAt reports cell x, y in the panel or the group with the keyboard.
func (m *Model) keyAt(x, y int) bool {
	switch {
	case m.partAt(x, y) != m.focus:
		return false
	case m.focus == onSide:
		return m.frontAt(x) == m.side
	case m.focus == onMain && m.tiled():
		return m.paneAt(x, y) == m.cur
	}

	return true
}

// partAt is the part of the screen cell x, y is in, as focus names them.
func (m *Model) partAt(x, y int) int {
	switch f := m.panels(); {
	case x < f.side.w, f.right.w > 0 && x >= f.right.x:
		return onSide
	case m.termRows() > 0 && y >= m.areaH():
		return onPanel
	}

	return onMain
}

// termMouse is the mouse over the bottom panel: its tabs, then the body.
func (m *Model) termMouse(msg tea.MouseMsg, click bool) tea.Cmd {
	mo, b, in := msg.Mouse(), m.termBox(), m.panelInner()

	if click {
		m.focus = onPanel
		m.scm.input.Blur()
	}

	if mo.Y < b.y+frameTop-1 {
		x, tabs := mo.X-b.x-firstTab, m.termTabs()
		m.setOver(tabs, x)

		if m.termScroll.mouse(tabs, x, mo, click) || !click {
			return nil
		}

		return m.panelStripMouse(x, mo)
	}

	x, y := mo.X-in.x, mo.Y-in.y
	if x < 0 || x >= in.w || y < 0 || y >= in.h { // the frame and its air
		return nil
	}

	return m.panelMouse(msg, x, y)
}

// groupMouse is the mouse over the editor groups: a click gives the group
// under it the keyboard, the wheel scrolls the group under it where it is,
// and the rest is the active group's.
func (m *Model) groupMouse(msg tea.MouseMsg, click bool) tea.Cmd {
	mo := msg.Mouse()

	var focus tea.Cmd

	if m.tiled() {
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
				if mo.Y <= m.stripY() {
					m.setOver(m.editorTabs(), mo.X-m.stripX())
				}
			})

			return nil
		}
	}

	if click {
		m.focus = onMain
		m.scm.input.Blur()
	}

	if mo.Y <= m.stripY() {
		x, tabs := mo.X-m.stripX(), m.editorTabs()
		m.setOver(tabs, x)

		if m.cur.scroll.mouse(tabs, x, mo, click) {
			return focus
		}

		if click {
			return tea.Batch(focus, m.stripMouse(x, mo))
		}

		return focus
	}

	in := m.inner()
	x, y := mo.X-in.x, mo.Y-in.y

	if x < 0 || x >= in.w || y < 0 || y >= in.h { // the frame and its air
		return focus
	}

	if m.showsSession() {
		return tea.Batch(focus, m.sessionMouse(msg, x, y, in.w))
	}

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
// the editor area: the find widget, the scrollbar in the last column, an
// image, then the app.
func (m *Model) sessionMouse(msg tea.MouseMsg, x, y, w int) tea.Cmd {
	if m.bigImage.img != 0 {
		return m.bigMouse(msg)
	}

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

	if m.clickImage(msg, x, y) {
		return nil
	}

	return m.term.mouse(m, m.sess, msg, x, y)
}

// sideMouse is the mouse over the panel with view v in front: its tabs, the
// filter, then the list.
func (m *Model) sideMouse(v view, msg tea.MouseMsg) tea.Cmd {
	mo, rc := msg.Mouse(), m.viewRect(v)
	_, click := msg.(tea.MouseClickMsg)

	if click {
		m.front(v)
		m.focus = onSide
	}

	x, y := mo.X-rc.x, mo.Y
	if y <= tabsAt {
		tabs, _ := m.layTools(v)
		m.setOver(tabs, x+1-firstTab)

		if t, _ := tabAt(tabs, x+1-firstTab); t != nil && click {
			return m.pressTool(t.id, mo)
		}

		return nil
	}

	if x < 0 || x >= rc.w || y < frameTop { // the frame and its air
		return nil
	}

	return m.bodyMouse(v, msg)
}

// bodyMouse is the mouse over view v inside its frame, in a panel or a tab:
// the filter, then the list.
func (m *Model) bodyMouse(v view, msg tea.MouseMsg) tea.Cmd {
	mo, rc := msg.Mouse(), m.viewRect(v)
	_, click := msg.(tea.MouseClickMsg)
	top, _ := m.viewRows(v)
	x, y := mo.X-rc.x, mo.Y

	if f := &m.filters[v]; f.on && y < top+2 { // the filter and the blank under it
		if !click {
			return nil
		}

		f.editing = true
		cmd := f.input.Focus()
		m.clickBox(&f.input, x-fieldText(filterLead))

		return cmd
	}

	y -= m.bodyTop(v)

	if v != viewGit && click {
		m.scm.input.Blur()
	}

	if x < rc.w-1 {
		return m.viewMouse(v, msg, x, y)
	}

	if b, ok := m.listBar(v, y); ok { // the wheel over it scrolls the list, below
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
// list row, -1 for the row that heads the file tree.
func (m *Model) viewMouse(v view, msg tea.MouseMsg, x, y int) tea.Cmd {
	switch v {
	case viewFiles:
		return m.ex.mouse(m, msg, y)
	case viewGit:
		return m.scm.mouse(m, msg, x, y)
	case viewSearch:
		return m.sr.mouse(m, msg, x, y)
	case viewUsage:
		return m.us.mouse(m, msg, x, y)
	case viewMachines:
		return m.mp.mouse(m, msg, x, y)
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
	case dragProfile:
		return m.us.dragTo(m, d, mo.Y, release)
	case dragTool:
		return m.dragToolTo(d, mo.X, mo.Y, release)
	case dragMsgSel:
		m.scm.input.ExtendSelection(mo.X-d.x0, mo.Y-d.y0)

		if release {
			m.scm.input.EndSelection()
			m.drag = nil
		}

		return nil
	}

	return m.dragSide(d, mo.X, release)
}

// dragSide resizes a panel by its edge, all the way until it is gone: let go
// under shutSideW it folds away and keeps the width it had for when it is back.
func (m *Model) dragSide(d *drag, x int, release bool) tea.Cmd {
	side := b2i(d.kind == dragDividerR)

	if !release {
		d.w, d.moved = x+d.x0-2, true
		if side == 1 {
			d.w = m.w - x - d.x0 - 2
		}

		return nil
	}

	m.drag = nil

	if !d.moved {
		return nil
	}

	if shut := d.w < shutSideW; shut != m.hidden[side] {
		m.hidden[side], m.unhide, m.visit = shut, [2]bool{}, nil // by hand, it stays so
	}

	if !m.hidden[side] {
		m.setSideWidth(side, d.w)
	}

	m.fixFocus()

	return m.saveSides()
}

// carries reports a drag of a thing to another place, with the button's
// release what puts it there; the others act as the pointer moves.
func (d *drag) carries() bool {
	return slices.Contains([]int{dragStrip, dragOpen, dragTool, dragRow, dragProfile}, d.kind)
}

// endDrag ends the drag before its button is let go: what it carries stays
// where it was, an edge or a selection where the pointer brought it.
func (m *Model) endDrag() tea.Cmd {
	if m.drag.carries() {
		m.drag = nil
		return nil
	}

	return m.dragMouse(tea.MouseReleaseMsg(m.pointer))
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
	m.st.TermH = max(minGroupH, min(d.h0+d.y0-y, m.panelH()-minGroupH))

	return m.fetchScreen()
}

// minEditor is the least width the editor area keeps beside the panel.
const minEditor = 20

// minFrameW and minFrameH are the least screen a panel's lines fit in: its
// sides around a cell and its blank, a row over the frame's bottom line and
// the status row.
const minFrameW, minFrameH = 4, 3

// View draws the panel and the main area side by side, then the status bar,
// the overlays and the cursor.
func (m *Model) View() tea.View {
	m.frameN, m.drawing = m.frameN+1, true
	defer func() { m.drawing = false }()

	due := m.due
	m.due = everything // asked again with no message between: whatever changed, nobody said

	if m.drawn != nil && (due == frameChange{} || !due.all && m.patchFrame(due.at)) {
		return *m.drawn
	}

	v := tea.NewView("")
	v.AltScreen = true

	v.MouseMode = tea.MouseModeAllMotion // hover rows and header actions
	v.ReportFocus = true                 // the pointer's shape is for this window alone

	if m.w == 0 || m.h == 0 {
		return v
	}

	if m.w < minFrameW || m.h < minFrameH { // the panels' lines alone would not fit
		v.SetContent(strings.Repeat(blank(m.w)+"\n", m.h+m.barH-1) + blank(m.w))
		m.drawn = &v

		return v
	}

	m.tip, m.tipOver = "", false // the frame notes the button under the mouse again
	m.fits.frame()
	m.cuts.frame()
	m.bars.frame()

	side, c := m.layout()
	f := m.panels()
	m.frame = &f

	defer func() { m.frame = nil }()

	if k := m.baseKey(); k == (baseKey{}) || m.base == nil || m.base.key != k {
		var soften func(string) string
		if m.modal != nil && m.modal.dims() {
			soften = m.dimmer()
		}

		ls := m.baseFrame(side, c, soften)
		if m.modal != nil { // the box has the keyboard: the panels' caret goes, once for the frame kept
			m.takeCaret(ls, nil)
		}

		m.base = &base{key: k, lines: ls}
	}

	lines := m.base.lines
	if d := m.drag; d != nil && d.drop != nil {
		if m.base.drop == nil || *m.base.drop != *d.drop { // the pointer went on to another target
			t := *d.drop
			m.base.drop, m.base.boxed = &t, slices.Clone(lines)
			m.dropBox(m.base.boxed, t)
		}

		lines = m.base.boxed
	}

	lines = slices.Clone(lines)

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

	if box, ok := m.linkBox(); ok {
		m.overlayBox(lines, box, m.linkBar.x, m.linkBar.y)
	}

	m.covered = !slices.Equal(lines, m.base.lines)

	if m.modal == nil && side.w > c.x { // on a narrow screen the panel lies over the main area, its boxes too
		for i, l := range m.base.lines {
			if lines[i] != l {
				lines[i] = m.cutAround(cutKey{l, side.w, 0})[0] + m.cutAround(cutKey{lines[i], side.w, 0})[1]
			}
		}
	}

	if card, at, ok := m.hostBox(); ok { // over the panel, on a narrow screen too
		m.overlayBox(lines, card, at.x, at.y)
		m.covered = true
	}

	if box, x, y, ok := m.dragGhost(); ok {
		m.overlayBox(lines, box, x, y)
	}

	if m.tip != "" && m.tipShown() && m.modal == nil && m.drag == nil {
		box, x, y := m.hoverBox(strings.Split(m.tip, "\n"))
		if m.overTab != "" && y > m.mouseY && y+len(box) < m.panelH() {
			y++ // clear of the line under the tabs, the outline's bottom
		}

		if over := m.mouseY - len(box); m.tipOver && over >= 0 {
			y = over
		}

		m.overlayBox(lines, box, x, y)
		m.tipSeen = time.Now()
	}

	var (
		cx, cy int
		caret  bool
		over   *boxOver // the modal's box, joined into the rows at the end
	)

	for md := m.modal; md != nil && md.under != nil; md = md.under {
		d, x, y, _ := md.under.box(m)
		m.overlayBox(lines, d.lines, x, y)
	}

	if m.modal == nil { // under a modal the frame kept has none
		cx, cy, caret = m.takeCaret(lines, m.keyAt)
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
			v.Cursor = tea.NewCursor(x+d.cx, y+d.cy)
		}

	case caret: // a text box has the keyboard
		v.Cursor = tea.NewCursor(cx, cy)

	case m.inTerm():
		v.Cursor = m.termCursor()

	case m.focus == onMain && m.showsPreview() && !m.pv.scrollOnly(m) && m.peekH() == 0: // the References inline have the keys
		if x, y, ok := m.pv.cursor(m.pvW(), m.pvH()); ok {
			v.Cursor = tea.NewCursor(m.mainX()+x, m.mainY()+y)
		}
	}

	m.written = lines

	if m.barH > 0 {
		lines = slices.Insert(slices.Clip(lines), 0, m.barRow())

		if over != nil {
			over.y++
		}

		if v.Cursor != nil {
			v.Cursor.Y++
		}
	}

	v.SetContent(m.joinRows(lines, over))
	m.drawn, m.drawnAt, m.owed = &v, time.Now(), frameChange{}

	return v
}

// sash is where the mouse drags to resize, by the kind of that drag: the
// panel's edge, the terminal's, or the one of a split between editor groups;
// zero for none.
type sash struct {
	kind int
	grid *pane
}

var (
	sideSash  = sash{kind: dragDivider}
	rightSash = sash{kind: dragDividerR}
	termSash  = sash{kind: dragTerm}
)

// gridSash is the sash of split p between editor groups.
func gridSash(p *pane) sash { return sash{kind: dragGrid, grid: p} }

// sashDelay is how long the pointer rests on a sash before it lights, VS
// Code's workbench.sash.hoverDelay default.
const sashDelay = 300 * time.Millisecond

// sashMsg wakes View once a sash may have waited out sashDelay.
type sashMsg struct{}

// sashUnder is the sash at screen cell (x, y): the edges that face each other
// across two panels side by side, or the top edge over a panel's tabs.
func (m *Model) sashUnder(x, y int) sash {
	f := m.panels()

	switch c, r := f.main, f.right; {
	case y < 0, y >= m.panelH(), m.overMark(x, y), m.overHostCard(x, y):
		return sash{}
	case c.x > 0 && (x == c.x-1 || x == c.x), x == 0 && m.folded(0):
		return sideSash
	case r.w > 0 && (x == r.x-1 || x == r.x), x == m.w-1 && m.folded(1):
		return rightSash
	case x < f.side.w, r.w > 0 && x > r.x:
		return sash{}
	case m.termRows() > 0 && y == m.areaH() && y > 0:
		return termSash
	}

	if m.tiled() {
		if p := m.splitAt(x, y); p != nil {
			return gridSash(p)
		}
	}

	return sash{}
}

// grabSash picks sash s up under the pointer: a drag resizes, a double click
// on the one of a split shares its room evenly.
func (m *Model) grabSash(s sash, mo tea.Mouse) tea.Cmd {
	d := &drag{kind: s.kind, split: s.grid}

	switch s.kind {
	case dragDivider:
		_, c := m.layout()
		d.x0 = max(c.x, 1) - mo.X

	case dragDividerR:
		d.x0 = min(m.panels().right.x, m.w-1) - mo.X

	case dragTerm:
		d.y0, d.h0 = mo.Y, m.termRows()

	case dragGrid:
		if m.clicks.double(mo.X, mo.Y) {
			return m.evenPair(s.grid)
		}

		_, second := s.grid.halves(s.grid.boxIn(m.area()))
		d.x0, d.y0 = second.x-mo.X, second.y-mo.Y
	}

	m.drag = d

	return nil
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
func (m *Model) sashStyle(s sash) (style, bool) {
	if d := m.drag; d != nil {
		return fg(pal.accent), s == sash{d.kind, d.split}
	}

	return fg(pal.sashHover), m.modal == nil && s == m.sashAt && time.Since(m.sashSince) >= sashDelay
}

// viewLines draws view v w cells wide, its filter over it.
func (m *Model) viewLines(v view, w int) []string {
	h := m.bodyH(v)

	var rows []string
	if flt := &m.filters[v]; flt.on {
		rows = append(rows, field(&flt.input, w, filterLead, lookDark), blank(w))
	}

	switch v {
	case viewFiles:
		return append(append(rows, m.rootRow(w)), m.ex.lines(m, w, h)...)
	case viewGit:
		return append(rows, m.scm.lines(m, w, h)...)
	case viewSearch:
		return append(rows, m.sr.lines(m, w, h)...)
	case viewUsage:
		return append(rows, m.us.body(m, w, h)...)
	case viewMachines:
		return append(rows, m.mp.body(m, w, h)...)
	default:
		return append(rows, m.ag.lines(m, w, h)...)
	}
}

// sidebar is the panel in at with view v in front: its tabs, then the view.
func (m *Model) sidebar(v view, at rect) []string {
	rows := m.viewLines(v, max(at.w-2, 1))
	b := panelBar{lit: m.focus == onSide && v == m.side}
	tabs, _ := m.layTools(v)

	out := b.rows(m, box{at.x, 0, at.w, m.panelH()}, tabs, seg{}, 0, rows)
	if d := m.drag; d != nil && d.kind == dragTool && d.slot >= 0 && d.side == m.sideOf(v) && len(out) > tabsAt {
		out[tabsAt] = dropMark(out[tabsAt], d.slot+firstTab)
	}

	return out
}

// dropBox paints where a dragged tab would land: an empty frame with what
// letting go does.
func (m *Model) dropBox(lines []string, t dropTarget) {
	w, y0, h := t.rc.w, t.y, t.h
	if w < 3 || h < 2 || y0+h > len(lines) {
		return
	}

	st := fg(pal.accent)
	label := truncate(t.label, max(w-4, 0), "…")
	badge := plain.Background(pal.buttonBg).Foreground(pal.buttonFg).Render(" " + label + " ")
	pad := (w - 2 - strWidth(badge)) / 2

	bar := st.Render("│")
	box := make([]string, h)

	for i := range box {
		switch i {
		case 0:
			box[i] = st.Render("┌" + strings.Repeat("─", w-2) + "┐")
		case h - 1:
			box[i] = st.Render("└" + strings.Repeat("─", w-2) + "┘")
		case h / 2:
			box[i] = bar + blank(pad) + badge + blank(w-2-pad-strWidth(badge)) + bar
		default:
			box[i] = bar + blank(w-2) + bar
		}
	}

	m.overlayBox(lines, box, t.rc.x, y0)
}

// forgetRows drops all the rows kept from the frames drawn before.
func (m *Model) forgetRows() {
	m.fits, m.cuts, m.joined, m.carets = memo[fitKey, string]{}, memo[cutKey, [2]string]{}, kept[[3]string]{}, nil
	m.bars, m.status, m.base, m.around, m.content = memo[box, *barDrawn]{}, statusDrawn{}, nil, nil, joinedRows{}
	m.term.drawn, m.tv.drawn = nil, nil

	for _, p := range m.grid.leaves() {
		p.g.term.drawn = nil
	}
}

// base is the frame under the overlays, drawn once for a drag or a modal
// (baseKey).
type base struct {
	key   baseKey
	lines []string // the panels' rows, the line under them, the status bar
	drop  *dropTarget
	boxed []string // lines with drop's box over them, drawn once for it
}

// baseKey is what the frame under a drag's overlays hangs on while only its
// motions arrive: the drag, whether it has moved, which marks what it carries
// as picked up, the slot it marks on its strip, the Sessions row it would
// take, the tab hovered, which the first motion leaves. Under a modal it is
// the modal, of menus that open one another the first (modal.first), while it
// takes keys, unless a key may change what is under it (modal.still). Zero for
// anything else, whose every frame draws it anew. Update drops the base on any
// other message.
type baseKey struct {
	d     *drag
	moved bool
	slot  int
	to    string
	over  string
	md    *modal
}

func (m *Model) baseKey() baseKey {
	if md := m.modal; m.drag == nil && md != nil && md.still() {
		return baseKey{md: cmp.Or(md.first, md)}
	}

	d := m.drag
	if d == nil || d.kind != dragStrip && d.kind != dragOpen && d.kind != dragRow {
		return baseKey{}
	}

	return baseKey{d: d, moved: d.moved, slot: d.slot, to: d.to, over: m.overTab}
}

// baseFrame draws the panels and the main area side by side, or the panel over
// it on a narrow screen, then the status bar.
func (m *Model) baseFrame(side, c rect, soften func(string) string) []string {
	if soften == nil { // no modal dims the frame
		soften = func(s string) string { return s }
	}

	m.wireMain()

	if !m.narrow() {
		m.wireSide()
	}

	lines := append(make([]string, 0, m.panelH()+2), m.mainLines()...)
	for i, l := range lines { // a panel's piece on its own: what a session under a modal moves, the rest stays
		lines[i] = soften(l)
	}

	if m.narrow() {
		m.wireSide()
	}

	var left, right []string

	if side.w > 0 {
		left = m.sidebar(m.frontAt(0), side)
		for i, l := range left {
			left[i] = soften(l)
		}

		if m.shutting(0) {
			dim := m.dimmer()
			for i, l := range left { // its edge stays lit
				left[i] = dim(cutHead(l, side.w-1)) + cutTail(l, side.w-1)
			}
		}

		if c.x == 0 {
			m.overlayBox(lines, left, 0, 0)

			left = nil
		}
	}

	if r := m.panels().right; r.w > 0 {
		right = m.sidebar(m.frontAt(r.x), r)
		for i, l := range right {
			right[i] = soften(l)
		}

		if m.shutting(1) {
			dim := m.dimmer()
			for i, l := range right {
				right[i] = dim(l)
			}
		}
	}

	if left != nil || right != nil {
		for i, l := range lines {
			k := [3]string{1: l}
			if left != nil {
				k[0] = left[i]
			}

			if right != nil {
				k[2] = right[i]
			}

			lines[i] = m.joined.row(i, k, func(k [3]string) string { return k[0] + k[1] + k[2] })
		}
	}

	m.drawSash(lines)

	status, _ := m.statusLine(m.w)

	return append(lines, soften(m.bottomLine()), soften(status))
}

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

// pvW is the editor's text width: the main area less the scrollbar's column.
func (m *Model) pvW() int { return max(m.mainW()-1, 1) }

// pvH is the preview body height: the main area less the horizontal
// scrollbar's row.
func (m *Model) pvH() int { return max(m.mainH()-m.hbarH(), 1) }

// hbarH is the row the editor's horizontal scrollbar takes under the text:
// 1 while a line runs past the right edge.
func (m *Model) hbarH() int { return b2i(m.pv.hbar(m, m.pvW()).on()) }

// mainLines is the main area: the editor groups, then the
// terminal under them.
func (m *Model) mainLines() []string {
	n := m.termRows()
	if n == m.panelH() { // maximized
		return m.termPanelLines()
	}

	out := m.areaLines()
	if n > 0 {
		out = append(out, m.termPanelLines()...)
	}

	return out
}

// editorLines is the active group: its tabs, then what it shows.
func (m *Model) editorLines() []string {
	b, in, bar := m.boxOf(m.cur), m.inner(), m.groupBar()

	var (
		rows  []string
		right seg
	)

	switch {
	case m.bigImage.img != 0:
		rows, right = m.bigSession().cells(in.w, in.h), m.sessionHint()

	case m.showsSession():
		rows, right, bar.fitted = m.term.view(m, in.w, in.h), m.sessionHint(), true

	case m.pv.kind != "":
		m.pv.syncMarkdown(m) // the height counts on the widest line
		h := m.pvH()

		rows, bar.fitted = m.pv.view(m, in.w, h)
		if m.peekH() > 0 {
			rows, bar.fitted = append(m.withPeek(rows, in.w, h), rows[min(h, len(rows)):]...), false
		}

		right = m.pv.title(m)

	default:
		rows = welcome(m.keysOn(welcomeKeys), in.w, in.h)
	}

	out := bar.rows(m, b, m.editorTabs(), right, in.x-b.x-1, rows)

	if m.focus != offMain && len(out) > tabsAt { // a tab drags in its own group
		out[tabsAt] = m.stripMark(out[tabsAt], stripEditor)
	}

	return out
}

// welcomeKeys are what an empty main area offers.
var welcomeKeys = [][2]string{{"n", "New session"}, {"w", "New worktree"}, {"a", "Add project"}, {"alt+e", "Files"}, {"alt+g", "Changes"}, {"^p", "Anything"}, {"?", "Keys"}}

// welcome fills the empty main area, w by h, with keys in its middle.
func welcome(keys [][2]string, w, h int) []string {
	const keyW, blockW = 9, 22

	above := max((h-len(keys))/2, 0)
	out := make([]string, above, above+len(keys))
	left := sg(blank((w-blockW)/2), plain)

	for _, k := range keys {
		out = append(out, row(w, 0, []seg{left, sg(pad(k[0], keyW, false), bold), sg(k[1], dim)}))
	}

	return out
}

// hotkeys are the keys ? lists for each view.
var hotkeys = map[view][][2]string{
	viewFiles:    {{"↑↓", "move"}, {"←→", "fold"}, {"⏎", "open"}, {"n N", "new file, folder"}, {"R", "rename"}, {"D", "delete"}, {"^x ^c ^v", "cut, copy, paste"}, {"s", "stage"}, {"e", "$EDITOR"}, {".", "dotfiles"}, {"/", "filter"}, {"m", "menu"}},
	viewGit:      {{"↑↓", "move"}, {"⏎", "stage, unstage"}, {"o", "diff"}, {"v", "all changes"}, {"O", "open file"}, {"a u", "stage, unstage all"}, {"U", "stage untracked"}, {"c", "message"}, {"C", "commit"}, {"d", "discard"}, {"S", "push and pull"}, {"B", "branches"}, {"H", "history"}, {"/", "filter"}, {"m", "menu"}},
	viewSearch:   {{"/", "query"}, {"⏎", "open"}, {"↑↓", "move"}, {"←→", "fold"}, {"alt+c", "case"}, {"alt+w", "word"}, {"alt+r", "regex"}, {"^i", "files to include"}, {"t", "tree"}, {"^r", "search again"}, {"x", "clear"}, {"C", "collapse"}},
	viewAgents:   {{"↑↓", "move"}, {"←→", "fold"}, {"⏎", "open"}, {"n", "new session"}, {"w", "new worktree"}, {"a", "add project"}, {"R", "rename"}, {"f", "flag"}, {"z", "sleep"}, {"x", "kill, delete"}, {"p", "pin project"}, {"alt+↑↓", "move project"}, {"/", "filter"}, {"m", "menu"}},
	viewUsage:    {{"↑↓", "move"}, {"⏎", "use for new sessions"}, {"alt+↑↓", "move profile"}, {"alt+⇧↑↓", "move agent"}, {"a", "switch automatically"}, {"r", "refresh"}},
	viewMachines: {{"↑↓", "move"}, {"←→", "machine"}, {"⏎", "open"}, {"n", "new session"}, {"a", "add machine"}, {"u", "update pando"}, {"r", "reconnect"}, {"x", "remove"}, {"m", "menu"}},
}

var globalKeys = [][2]string{{"alt+e", "files"}, {"alt+g", "changes"}, {"alt+t", "sessions"}, {"alt+a", "next waiting"}, {"alt+s", "new session"}, {"alt+n", "new tab"}, {"^p", "anything"}, {"^⇧p", "actions"}, {"^⇧f", "search"}, {"^f", "find"}, {"^`", "terminal"}, {"^]", "next panel"}, {"^0 ^1", "panel, editor"}, {"^tab", "next tab"}, {"^⇧pgup ^⇧pgdn", "move tab"}, {"^⇧t", "reopen file"}, {"^⇧m", "problems"}, {"alt+, alt+.", "back, forward"}, {"^b", "hide panel"}, {"< >", "panel width"}, {"^,", "settings"}, {"esc", "back"}, {"q", "quit"}}

var previewKeys = [][2]string{{"↑↓", "move"}, {"⇧↑↓", "select"}, {"^a", "all"}, {"y", "copy"}, {"] [", "next, prev change"}, {"} {", "next, prev file"}, {"m", "stage, revert lines"}, {"c", "note to the agent"}, {"C", "send notes"}, {"s", "side by side"}, {"H", "history"}, {"O", "open file"}, {"F8 ⇧F8", "next, prev problem"}, {"^⇧[ ^⇧]", "fold, unfold"}, {"^f", "find"}, {"^h", "replace"}, {"^g", "go to line"}, {"w", "wrap"}, {"F12", "definition"}, {"⇧F12", "references"}, {"F2", "rename"}, {"^.", "quick fix"}, {"^k", "hover"}, {"e", "$EDITOR"}, {"esc", "close"}}

// keyRows lays key and description pairs out in two columns, in one where w
// cells do not hold them.
func keyRows(pairs [][2]string, w int) []item {
	kw, dw := 5, 10 // the widest key and the widest left-column description
	for i, p := range pairs {
		kw = max(kw, strWidth(p[0]))
		if i%2 == 0 {
			dw = max(dw, strWidth(p[1]))
		}
	}

	cell := func(p [2]string, dw int) string {
		return bold.Render(pad(p[0], kw+2, false)) + dim.Render(pad(p[1], dw, false))
	}

	cols := 1
	if 2*(kw+2+dw)+3 <= w {
		cols = 2
	}

	var out []item

	for i := 0; i < len(pairs); i += cols {
		label := cell(pairs[i], dw)
		if cols == 2 && i+1 < len(pairs) {
			label += "   " + cell(pairs[i+1], strWidth(pairs[i+1][1]))
		}

		out = append(out, item{label: label, styled: true})
	}

	return out
}

func heading(s string) item { return item{label: bold.Render(s), styled: true} }

// viewItems are the commands that belong to no view.
func (m *Model) viewItems() []item {
	show := func(v view) func(*Model) tea.Cmd {
		return func(m *Model) tea.Cmd { return m.showView(v) }
	}

	items := []item{
		{label: "New Untitled File", hint: "^n", run: func(m *Model) tea.Cmd { return m.newUntitled() }},
		{label: "Quick Open…", hint: "^p", run: func(m *Model) tea.Cmd { return m.openQuick(qoAll) }},
		{label: "Open in a New Tab…", hint: "alt+n", run: (*Model).newTabMenu},
		{label: "Reopen Closed File", hint: "^⇧t", run: (*Model).reopenClosed},
		{label: "Show Problems", hint: "^⇧m", run: (*Model).showProblems},
		{label: "Show Last Error", run: (*Model).showFailure},
		{label: "Show Sessions", hint: showKeys[viewAgents], run: show(viewAgents)},
		{label: "Show Search", hint: showKeys[viewSearch], run: (*Model).openSearch},
		{label: "Toggle Terminal", hint: "^`", run: func(m *Model) tea.Cmd { return m.toggleTerminal() }},
	}

	for _, v := range []view{viewFiles, viewGit} {
		if m.viewOn(v) {
			items = append(items, item{label: "Show " + viewTitles[v], hint: showKeys[v], run: show(v)})
		}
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
		{label: "Move View to the Other Side", run: func(m *Model) tea.Cmd {
			return m.moveTool(viewKeys[m.side], 1-m.sideOf(m.side), "")
		}},
		{label: "Open Menu", hint: "F10", run: (*Model).openMenus},
		{label: "Open Settings", hint: "^,", run: func(m *Model) tea.Cmd { return m.openSettings() }},
		{label: "Keyboard Shortcuts", hint: "?", run: func(m *Model) tea.Cmd { m.modal = m.helpModal(); return nil }},
		{label: "Quit", hint: "q", run: func(m *Model) tea.Cmd { return m.confirmQuit() }},
	}...)

	if m.viewOn(viewMachines) {
		items = append(items, item{label: "Open Machines", run: func(m *Model) tea.Cmd { return m.openMachines("") }})
	}

	if m.hasUsage() {
		items = append(items, item{label: "Open Usage", run: func(m *Model) tea.Cmd { return m.visitView(viewUsage) }})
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
	cs := []category{{"View", m.viewItems()}}
	if m.viewOn(viewFiles) {
		cs = append(cs, category{"Files", m.ex.items(m)})
	}

	if m.viewOn(viewGit) {
		cs = append(cs, category{"Git", m.scm.items()})
	}

	cs = append(cs, category{"Sessions", m.ag.items(m)}, category{"Search", m.sr.items(m)})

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
// written once into one string; the last frame's again where no row differs.
func (m *Model) joinRows(lines []string, over *boxOver) string {
	if over == nil {
		if !slices.Equal(lines, m.content.rows) {
			m.content = joinedRows{slices.Clone(lines), strings.Join(lines, "\n")}
		}

		return m.content.s
	}

	for len(m.around) < len(over.box) {
		m.around = append(m.around, besideBox{})
	}

	n := len(lines)
	for i, l := range lines {
		j := i - over.y
		if j < 0 || j >= len(over.box) {
			n += len(l)
			continue
		}

		if k := (cutKey{l, over.x, over.w}); m.around[j].of != k {
			m.around[j] = besideBox{k, m.cutAround(k)}
		}

		cut := m.around[j].cut
		n += len(cut[0]) + len(over.box[j]) + len(cut[1])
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

		b.WriteString(m.around[j].cut[0])
		b.WriteString(over.box[j])
		b.WriteString(m.around[j].cut[1])
	}

	return b.String()
}

// joinedRows are a frame's rows and their join.
type joinedRows struct {
	rows []string
	s    string
}

// linkEnd stands before a box: a link it covers stops at it, and so does a
// style.
var linkEnd = "\x1b[m" + ansi.ResetHyperlink()

// overlayBox draws a box over the screen's lines at x, y.
func (m *Model) overlayBox(lines, box []string, x, y int) {
	for i, bl := range box {
		if y+i < 0 || y+i >= len(lines) {
			continue
		}

		bl = m.safe(truncate(bl, max(m.w-x, 0), "")) // a box wider than the room left is cut at the edge
		cut := m.cutAround(cutKey{lines[y+i], x, strWidth(bl)})
		lines[y+i] = cut[0] + bl + cut[1]
	}
}

// cutKey is what cutAround cuts: row ln around a box bw cells wide at x.
type cutKey struct {
	ln    string
	x, bw int
}

// besideBox is a row under a box and what cutAround cut of it.
type besideBox struct {
	of  cutKey
	cut [2]string
}

// cutAround is what of row k.ln shows either side of a box k.bw cells wide at
// k.x, ready to join with the box, remembered for the frame and the next: an
// overlay is mostly drawn over the rows it covered last.
func (m *Model) cutAround(k cutKey) [2]string {
	return m.cuts.get(k, func() [2]string {
		// A wide rune the box's edge cuts in half: the head drops it on the
		// left and the tail keeps it whole on the right, so its cell goes
		// blank. Each reads the row once, as far as it needs.
		left, w := cutHeadAt(k.ln, k.x)

		right, at := cutTailAt(k.ln, k.x+k.bw)
		if at < k.x+k.bw {
			right = " " + cutTail(k.ln, k.x+k.bw+1)
		}

		return [2]string{left + blank(k.x-w) + linkEnd, "\x1b[m" + right}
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
var renamedCommands = map[string]string{"git.switchBranch": "git.checkoutTo", "git.commitSync": "git.commitPush", "git.publishBranch": "git.sync", "preferences.planLimits": "preferences.usage", "view.showUsage": "view.openUsage", "view.showMachines": "view.openMachines", "view.toggleSidebars": "view.toggleSidebar", "view.showExplorer": "view.showFiles", "view.showSourceControl": "view.showChanges", "git.stageAllMergeChanges": "git.stageAllConflicts", "agents.goToAgentOrWorktree": "sessions.goToSession", "agents.goToNextAlarm": "sessions.goToNextWaiting"}

// runCommand runs the command [keys] names; "" is a key unbound on purpose.
func (m *Model) runCommand(id string) tea.Cmd {
	if id == "" {
		return nil
	}

	id = cmp.Or(renamedCommands[id], id)

	for was, is := range map[string]string{"explorer.": "files.", "agents.": "sessions."} { // the views' old names
		if rest, ok := strings.CutPrefix(id, was); ok {
			id = is + rest
		}
	}

	for _, it := range m.commands() {
		if commandID(it.label) == id {
			return it.run(m)
		}
	}

	return flash("no command "+id, true)
}

// typing reports a text box with the keyboard, where keys are text, not
// commands. One left by a key keeps its caret for when the keyboard is back.
func (m *Model) typing() bool {
	if v := m.keyView(); v != noView {
		return v == viewGit && m.scm.input.Focused() || v == viewSearch && m.sr.editing() || m.filters[v].editing
	}

	return m.focus == onMain && (m.showsPreview() && m.pv.find.editing || m.searchesSettings())
}

// CommandIDs lists every command with the name config.toml binds keys to.
func CommandIDs(w io.Writer, cwd string) {
	m := New(proto.NewState(), nil, nil, cwd, nil)
	m.w, m.h = 100, 30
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
			return m.quit()
		}},
		item{label: "Save all and close", run: func(m *Model) tea.Cmd {
			m.saveAll()
			return m.quit()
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
	items, w := []item{heading("Everywhere")}, m.w-6 // the box's gap, its sides and a blank in them

	items = append(items, keyRows(m.keysOn(globalKeys), w)...)
	for v := range viewTitles {
		if !m.viewOn(view(v)) {
			continue
		}

		items = append(items, item{}, heading(viewTitles[v]))
		items = append(items, keyRows(hotkeys[view(v)], w)...)
	}

	items = append(items, item{}, heading("A file"))
	items = append(items, keyRows(previewKeys, w)...)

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

	p.refreshAll()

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
