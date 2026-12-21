// Package proto is the wire format and client side of pando's unix socket API:
// one JSON request line per connection, one JSON response line back.
// `subscribe` keeps its connection open and streams Event lines instead.
package proto

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Request is one call: a method name and the params that method expects,
// sent as a single JSON line.
type Request struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Response is the JSON line answering a Request: Result or Error, never both.
type Response struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// Ping is ping's reply: the daemon's build, the socket it listens on, its
// machine's home directory and the agents' config variables set in its
// environment, which the agents it starts inherit. A daemon on another
// machine forwards that socket, maps paths through that home and finds those
// agents' configs through those variables.
type Ping struct {
	Build   string            `json:"build"`
	Socket  string            `json:"socket"`
	Home    string            `json:"home"`
	Env     map[string]string `json:"env,omitempty"`
	System  string            `json:"system,omitempty"` // GOOS/GOARCH
	Version string            `json:"version,omitempty"`
}

// Event is pushed to subscribers. Kind is one of: state, workspaces,
// sessions, screen (ID = session), focus (Data = FocusParams),
// update (Data = Update), usage (Data = Usage), hosts (host.list changed).
type Event struct {
	Kind string          `json:"event"`
	ID   string          `json:"id,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

// Settings live in config.toml; the JSON names are the same as the TOML keys.
type Settings struct {
	Hidden    bool            `json:"hidden" toml:"hidden"`
	ExSort    string          `json:"explorer_sort" toml:"explorer_sort"` // Explorer files by "name" or "type" (extension, then name), folders first
	Reveal    bool            `json:"auto_reveal" toml:"auto_reveal"`     // Explorer selects the file the editor shows, its folders unfolded
	Icons     string          `json:"icons" toml:"icons"`                 // "nerd" | "emoji" | "ascii"
	Width     int             `json:"width" toml:"width"`                 // left sidebar
	WidthR    int             `json:"width_right" toml:"width_right"`
	GitDeco   bool            `json:"git_deco" toml:"git_deco"`
	Left      Columns         `json:"left" toml:"left"` // sidebar columns from the screen edge to main; unlisted views dock left
	Right     Columns         `json:"right" toml:"right"`
	GitTree   bool            `json:"git_tree" toml:"git_tree"`
	Drawers   []string        `json:"git_drawers" toml:"git_drawers"`               // visible Source Control drawers
	GitPanes  map[string]Pane `json:"git_panes" toml:"git_panes"`                   // Git drawers by title
	GitFold   bool            `json:"git_drawers_folded" toml:"git_drawers_folded"` // the drawers folded into one Tools row
	MsgAgent  string          `json:"commit_agent" toml:"commit_agent"`             // the agent that writes a commit message: "auto" (the first installed) | "claude" | "codex" | "gemini" | "opencode"
	MsgStyle  string          `json:"commit_style" toml:"commit_style"`             // "conventional" (Conventional Commits, worded as recent subjects) | "repository" (their convention) | "plain"
	QuickView string          `json:"quick_open_view" toml:"quick_open_view"`       // quick open's files: "path" | "name" (before its folder) | "tree" (in Files)
	Theme     string          `json:"color_theme" toml:"color_theme"`               // "vscode" (dark or light by background) | "vscode-dark" | "vscode-light" | "terminal"
	DiffView  string          `json:"diff_view" toml:"diff_view"`                   // "inline" | "split"
	DiffFull  bool            `json:"diff_full" toml:"diff_full"`                   // a file's diff shows the whole file, not only the changes and three lines around them
	Borders   bool            `json:"panel_borders" toml:"panel_borders"`           // frame each panel with a titled border
	TermPos   string          `json:"terminal_position" toml:"terminal_position"`   // "bottom" (a panel under the editor) | "left" | "right"
	TermH     int             `json:"terminal_height" toml:"terminal_height"`       // rows of the bottom panel
	TermOpen  bool            `json:"terminal_open" toml:"terminal_open"`           // the panel's state for a workspace without one in State.Terminals: the last one set

	SessHi    string              `json:"session_highlight" toml:"session_highlight"` // a session waiting, done unseen or failed: "tint" its row and tab, pulsing until clicked | "steady" | "off"
	LSP       map[string][]string `json:"lsp" toml:"lsp"`                             // language to server command
	Format    map[string][]string `json:"format" toml:"format"`                       // language to formatter command, the file on stdin
	FmtSave   bool                `json:"format_on_save" toml:"format_on_save"`       // run that formatter when a file is saved
	Diags     bool                `json:"lsp_diagnostics" toml:"lsp_diagnostics"`     // language servers run as files open and report their problems
	Crumbs    bool                `json:"breadcrumbs" toml:"breadcrumbs"`             // a file's path under its tab; click a folder to browse it
	Wrap      bool                `json:"word_wrap" toml:"word_wrap"`                 // editors wrap long lines instead of scrolling them sideways
	TabSize   int                 `json:"tab_size" toml:"tab_size"`                   // cells a tab takes in editors, and the spaces one indent is with insert_spaces
	Spaces    bool                `json:"insert_spaces" toml:"insert_spaces"`         // tab indents with tab_size spaces instead of a tab
	MDWidth   int                 `json:"markdown_width" toml:"markdown_width"`       // most cells rendered Markdown lays out in, margins included; 0 = the panel's width
	Blanks    string              `json:"render_whitespace" toml:"render_whitespace"` // spaces and tabs drawn as · and →: "none" | "boundary" | "selection" | "trailing" | "all"
	EdLimit   int                 `json:"editor_limit" toml:"editor_limit"`           // most editor tabs open, the least recently used closing first; 0 = no limit
	ClaudeBg  bool                `json:"claude_background" toml:"claude_background"` // a claude pando resumes runs as a background session, which outlives a restart
	Keys      map[string]string   `json:"keys" toml:"keys"`                           // key to command id, "" unbinds; see pando doctor
	Colors    map[string]string   `json:"colors" toml:"colors"`                       // palette overrides for the active theme, keys in pando doctor
	Shell     string              `json:"shell" toml:"shell"`                         // the shell a terminal opens, "zsh -l"; "" for the [agents] shell preset, else the login shell
	Sounds    bool                `json:"sounds" toml:"sounds"`                       // play a sound when a background session finishes or blocks
	Updates   bool                `json:"update_check" toml:"update_check"`           // ask GitHub once a day whether a newer pando was released
	Anim      bool                `json:"animations" toml:"animations"`               // text effects: names morph, counts roll, busy labels shimmer
	Tips      bool                `json:"tooltips" toml:"tooltips"`                   // an icon button the pointer rests on names itself and its key in a box
	GroupHov  bool                `json:"group_hover" toml:"group_hover"`             // in a split, the editor group under the pointer is framed thin
	FontOffer bool                `json:"nerd_font_offer" toml:"nerd_font_offer"`     // the status bar offers to install Symbols Nerd Font Mono while no Nerd Font is installed
	SoundDone string              `json:"sound_done" toml:"sound_done"`               // the files played, "" for the terminal bell
	SoundReq  string              `json:"sound_request" toml:"sound_request"`
	SpSort    string              `json:"spaces_sort" toml:"spaces_sort"`                 // sessions by "created" or "updated"
	SpGroup   string              `json:"spaces_group" toml:"spaces_group"`               // Sessions rows: "workspace" (the project tree), "project" (a project's sessions in one list), "time" (Today, Yesterday, …) or "state" (Blocked, Working, …)
	SpProj    string              `json:"spaces_project_sort" toml:"spaces_project_sort"` // Sessions projects in their "manual" order or by "updated" (their sessions' last output)
	SpHide    []string            `json:"spaces_hide" toml:"spaces_hide"`                 // session states Sessions leaves out: blocked, limit, running, done, flag, watch, idle, asleep, exited
	Sleep     int                 `json:"sleep_after" toml:"sleep_after"`                 // minutes an idle session goes unused before it is put to sleep; 0 never
	// Profiles is per agent preset what a new session of it can run with:
	// profile name to KEY=VALUE, such as CLAUDE_CONFIG_DIR=~/.claude-work.
	Profiles map[string]map[string][]string `json:"profiles" toml:"profiles"`
	Usage    bool                           `json:"usage" toml:"usage"`                         // ask each agent's service for its plan limits, with the sign-in its CLI keeps
	Switch   string                         `json:"profile_switch" toml:"profile_switch"`       // the active profile over profile_switch_at: "off" | "notify" (offer one with room) | "auto" (new sessions start on it)
	SwitchAt int                            `json:"profile_switch_at" toml:"profile_switch_at"` // percent used of its fullest limit, 50 to 100
	Initial  bool                           `json:"profile_initial" toml:"profile_initial"`     // a session's row in Sessions names its profile by its first letter only
	USort    string                         `json:"usage_sort" toml:"usage_sort"`               // Usage's rows in a window: "profiles" (their order) or "use" (the fullest first)
	// Hosts are other machines whose daemons this one follows, by the name
	// ssh knows them by: their sessions list as host:id, their worktrees as
	// host:/path, and session.host moves a session between the machines.
	Hosts  []string `json:"hosts" toml:"hosts"`
	Upload int      `json:"upload_limit" toml:"upload_limit"` // most MB a drop sends to a host, the files together; 0 = no limit
}

// Column is one sidebar column: views shown as tabs, and its width in cells
// (0 = the side's default width).
type Column struct {
	Views []string `json:"views" toml:"views"`
	Width int      `json:"width,omitempty" toml:"width,omitempty"`
}

// Columns are one side's sidebar columns. A flat list of views, the format
// before columns, reads as a single column.
type Columns []Column

// UnmarshalJSON decodes either shape; a flat list of views becomes one column.
func (c *Columns) UnmarshalJSON(b []byte) error {
	var flat []string
	if json.Unmarshal(b, &flat) == nil {
		*c = nil
		if len(flat) > 0 {
			*c = Columns{{Views: flat}}
		}

		return nil
	}

	var cols []Column

	err := json.Unmarshal(b, &cols)
	*c = cols

	return err
}

// UnmarshalTOML accepts `["files", "git"]` and `[{ views = ["files"], width = 40 }]`,
// the same two shapes as JSON, so one decoder does both.
func (c *Columns) UnmarshalTOML(data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("columns: %w", err)
	}

	return c.UnmarshalJSON(b)
}

// Pane is a Source Control drawer's remembered geometry: whether it is open,
// and how many rows tall.
type Pane struct {
	Open bool `json:"open" toml:"open"`
	H    int  `json:"h" toml:"h"`
}

// State is everything a client sees, the reply to state.get: the settings
// from config.toml plus what state.json remembers.
type State struct {
	Settings  Settings            `json:"settings"`
	Projects  []string            `json:"projects"`
	Agents    map[string][]string `json:"agents"`
	Resume    map[string][]string `json:"resume"`     // agent to the command that continues its last conversation
	ResumeID  map[string][]string `json:"resume_id"`  // agent to the command that continues conversation {id}
	ResumeJob map[string][]string `json:"resume_job"` // agent to the command that attaches to background job {id}
	StopJob   map[string][]string `json:"stop_job"`   // agent to the command that stops background job {id}
	ResumeEnv map[string][]string `json:"resume_env"` // agent to the variables that pick its config, carried into the command that continues it
	Drafts    map[string]string   `json:"drafts"`
	Editors   map[string]Editors  `json:"editors"` // per workspace: its editor groups and what each had open
	// Terminals is per workspace: whether its Terminal panel was open, and
	// the shell it showed.
	Terminals map[string]Terminal `json:"terminals"`
	Sessions  []SessionSpec       `json:"sessions"`
	// Worktrees is each project's worktree paths in the order workspace.move
	// left them; git's order for any it does not name, after these.
	Worktrees map[string][]string `json:"worktrees,omitempty"`
	// LastWorkspace is the workspace the TUI showed last; pando started
	// outside a repository opens it again.
	LastWorkspace string `json:"last_workspace,omitempty"`
	// Folded is the Sessions headings folded: project paths, and "time:" plus
	// a time heading, so a restart keeps them shut. Its order is the folded
	// projects', the one folded last first.
	Folded []string `json:"spaces_folded,omitempty"`
	// Pinned is the projects Sessions shows under Pinned, in the order they
	// were pinned.
	Pinned []string `json:"spaces_pinned,omitempty"`

	// Seen is per program the [resume_env] variables pando saw it run with or
	// found a config for, KEY=VALUE: a new session of it offers them after
	// its Profiles.
	Seen map[string][][]string `json:"seen_env,omitempty"`
	// Active is per agent the profile a new session of it starts with when
	// session.new names no env, and the one a TUI's profile picker opens on:
	// its KEY=VALUE as Seen keeps them; none for its default.
	Active map[string][]string `json:"active_profile,omitempty"`
	// Order is per agent its accounts in the order Usage left them, each its
	// KEY=VALUE as Active keeps them, none for its default; the accounts it
	// does not name follow in the daemon's order.
	Order map[string][][]string `json:"profile_order,omitempty"`
	// AgentOrder is the agents in the order Usage left them; the ones it does
	// not name follow A–Z.
	AgentOrder []string `json:"agent_order,omitempty"`
	// Names is per agent the names Usage gave its accounts, by their KEY=VALUE
	// as Active keeps them joined with a blank, "" for its default.
	Names map[string]map[string]string `json:"profile_names,omitempty"`
	// Instance is the daemon's instance, "" for the default one; state.json
	// does not keep it.
	Instance string `json:"instance,omitempty"`
}

// Editors is a workspace's editor group as state.json keeps it, VS Code's
// workbench.editors: the files open, the one showing, and where each was,
// and the sessions with a tab beside them. Split, it holds two groups
// instead, VS Code's editor grid: A left of B, or over it.
type Editors struct {
	Open     []Editor `json:"open"`
	Active   int      `json:"active"`             // index into Open
	Sessions []string `json:"sessions,omitempty"` // the sessions' tabs
	Session  string   `json:"session,omitempty"`  // the session shown in front of the files
	Focus    bool     `json:"focus,omitempty"`    // the group with the keyboard
	Row      bool     `json:"row,omitempty"`      // A and B side by side, else stacked
	Ratio    float64  `json:"ratio,omitempty"`    // A's share of the room
	A        *Editors `json:"a,omitempty"`
	B        *Editors `json:"b,omitempty"`
	Max      bool     `json:"max,omitempty"` // the grid's: the focused group fills the editor area
	// SessionAt is a session tab moved among the files: how many of Open
	// come before it. The others follow the files.
	SessionAt map[string]int `json:"session_at,omitempty"`
}

// Empty reports nothing to keep: no tab, and no split.
func (e Editors) Empty() bool { return len(e.Open) == 0 && len(e.Sessions) == 0 && e.A == nil }

// Terminal is a workspace's Terminal panel as state.json keeps it, so every
// workspace opens and shuts its own.
type Terminal struct {
	Open  bool   `json:"open"`
	Tab   string `json:"tab,omitempty"`   // the shell it showed
	Max   bool   `json:"max,omitempty"`   // it filled the editor area (⌃⇧↑)
	Panel string `json:"panel,omitempty"` // the panel's tab: "problems", "output"; "" the Terminal
}

// Editor is one open file with its cursor (0-based) and scroll. An untitled
// buffer has no path; Name is what the tab shows until it is saved.
type Editor struct {
	Path string `json:"path"`
	Name string `json:"name,omitempty"` // untitled buffer: "Untitled-1", path empty
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Top  int    `json:"top,omitempty"` // first visible screen row
	MD   int    `json:"md,omitempty"`  // Markdown: 0 source, 1 rendered, 2 both
}

// Draft is an editor's unsaved text. Drafts live as files in the data
// directory, not in state.json, so a buffer's size never bloats the state.
// Path is empty for an untitled buffer, which Name identifies instead.
type Draft struct {
	WS   string    `json:"ws"`
	Path string    `json:"path,omitempty"`
	Name string    `json:"name,omitempty"` // untitled: "Untitled-1"
	Text string    `json:"text"`
	Mod  time.Time `json:"mod"` // the file's mtime when the editor read it
}

// Key names the draft within its workspace: the file's path, or the untitled
// buffer's name. Both sides of the socket derive the storage id from it.
func (d Draft) Key() string {
	if d.Path != "" {
		return d.Path
	}

	return "untitled:" + d.Name
}

// SessionSpec is a session as state.json stores it: what a restarted daemon
// needs to respawn it.
type SessionSpec struct {
	ID        string   `json:"id"`
	Workspace string   `json:"workspace"`
	Agent     string   `json:"agent"`
	Cmd       []string `json:"cmd"`
	Env       []string `json:"env,omitempty"`    // KEY=VALUE over the daemon's environment, e.g. CLAUDE_CONFIG_DIR for another claude config
	Resume    []string `json:"resume,omitempty"` // what a restarted daemon types to bring the agent back
	// ResumeExec is an agent that was the session's own process, no shell
	// under it to type Resume into: a restart runs Resume in place of Cmd.
	ResumeExec bool `json:"resume_exec,omitempty"`
	// Conversation is the agent conversation the session had open, when the
	// agent says which: a restart continues it once, not the latest one.
	Conversation *Conversation `json:"conversation,omitempty"`
	Name         string        `json:"name,omitempty"` // snake_case, from --name, a rename, or its agent's conversation
	// NameAuto is a Name its agent gave the conversation itself, which the
	// session follows until someone names it.
	NameAuto bool      `json:"name_auto,omitempty"`
	Parent   string    `json:"parent,omitempty"` // the session this shell is killed with
	FG       string    `json:"fg,omitempty"`     // host terminal colors, #rrggbb
	BG       string    `json:"bg,omitempty"`
	Created  time.Time `json:"created,omitzero"` // when session.new made it; zero for sessions older than the field
	// Active is the last time anyone typed into it, looked at it or saw its
	// status change, kept over a restart: what sleep_after counts from.
	Active time.Time `json:"active,omitzero"`
	// Asleep is a session put to sleep: its process stopped to free what it
	// held, the spec kept so session.wake brings its agent back, as a restart
	// would. A restarted daemon leaves it asleep.
	Asleep bool `json:"asleep,omitempty"`
	// Flagged is a session the user marked to come back to: Sessions tints
	// it as one that needs them until the flag is taken off, opened or not.
	Flagged bool `json:"flagged,omitempty"`
	// Title and Program are Session's, as they were when it went to sleep:
	// nothing runs to say them again after a restart, and they name it.
	// Session's own fields hide these on the wire.
	Title   string `json:"title,omitempty"`
	Program string `json:"program,omitempty"`
}

// Conversation is an agent's conversation by the agent's own id.
type Conversation struct {
	Agent string `json:"agent"` // the program, a [resume_id] key
	ID    string `json:"id"`
	Job   string `json:"job,omitempty"` // the background job it runs in, which outlives pando: attach to it
	// Env is KEY=VALUE the agent ran with that its shell does not set, such
	// as CLAUDE_CONFIG_DIR: the command that brings it back sets them again.
	Env []string `json:"env,omitempty"`
}

// Workspace is one git worktree of a project, as workspace.list reports it.
type Workspace struct {
	Path    string `json:"path"`
	Project string `json:"project"`
	Branch  string `json:"branch"`
	Main    bool   `json:"main"`
	// Parent is the linked worktree of the same project its branch was made
	// from (git.Forks), "" for one made from the main branch.
	Parent string `json:"parent,omitempty"`
}

// Session is a live session: its spec plus what the daemon sees of the
// process running in it.
type Session struct {
	SessionSpec
	Status    string `json:"status"` // blocked | running | idle | asleep | exited
	ExitCode  int    `json:"exit_code"`
	Attention bool   `json:"attention"`
	Shell     bool   `json:"shell,omitempty"` // running on a shell command under it, not on its screen's word
	Title     string `json:"title"`
	Program   string `json:"program,omitempty"` // what runs in its foreground: the shell, or claude started in it
	// Updated is its last input, question, exit or burst of output that
	// lasted, Created before any; a flip of status a redraw makes is none;
	// a restarted daemon keeps its last use (Active), and the changes of its
	// first 30 s, the agent coming back, do not count.
	Updated time.Time `json:"updated,omitzero"`
	// Subagents are the subagents its agent runs now, oldest first, where
	// the agent records them (claude, codex, agy, grok), and the agents its
	// shell commands run (any agent under any other, Linux only); they live
	// inside its process or under it, so they are seen, not attached to.
	Subagents []Subagent `json:"subagents,omitempty"`
	// Schedules are the recurring jobs its agent set up for itself and has
	// not cancelled, oldest first, where the agent records them (claude,
	// copilot, grok, agy; all but claude on Linux only). They fire inside
	// its process, so they stop with it.
	Schedules []Schedule `json:"schedules,omitempty"`
	// Model and Effort are what its agent's last turn ran on, where the
	// agent records them (claude, codex, grok, copilot, agy, gemini; all
	// but claude on Linux only); "" before its first.
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
	// HitLimit is the plan limit its agent's last turn stopped at, until
	// the limit resets or a new turn starts (claude); nil otherwise. The
	// agent sits at its prompt, idle, and goes on only when told to.
	HitLimit *HitLimit `json:"hit_limit,omitempty"`
	// Mode is the permission mode its agent runs in when that is not the
	// one its profile starts in (claude): bypass, edits, plan, auto or ask;
	// "" when it is, or unknown.
	Mode string `json:"mode,omitempty"`
}

// HitLimit is a plan limit an agent stopped at: the message it printed and
// when the limit resets, zero when the message names no time.
type HitLimit struct {
	Message string    `json:"message"`
	Resets  time.Time `json:"resets,omitzero"`
}

// Subagent is one a session's agent runs, as the agent describes it.
type Subagent struct {
	Type        string    `json:"type"` // the kind the agent ran: Explore, a custom agent's name, fork
	Description string    `json:"description"`
	Started     time.Time `json:"started"`
	Model       string    `json:"model,omitempty"` // of its last turn, as Session's
	Effort      string    `json:"effort,omitempty"`
	// Agent is the agent program one is that a shell command of the
	// session's agent runs, a `grok -p …` under claude: its Type too, its
	// Description the prompt it started with, its longest argument that is
	// no option. "" for one inside the agent.
	Agent string `json:"agent,omitempty"`
}

// Schedule is one recurring job a session's agent set up for itself.
type Schedule struct {
	// Every is its cadence as the agent keeps it: a cron expression, an
	// interval ("5m", "10 minutes"), or "self-paced" where the agent picks
	// each delay.
	Every  string `json:"every"`
	Prompt string `json:"prompt"` // what each run is given
}

// Update is what the daemon knows about a newer pando: the reply to
// update.status and update.check, and the data of every `update` event.
type Update struct {
	Current string `json:"current"` // the version this binary was built from
	Latest  string `json:"latest,omitempty"`
	Notes   string `json:"notes,omitempty"`
	// State is "" (nothing known yet), "checking", "available",
	// "downloading" (Done of Total bytes), "ready" (installed, restart to
	// run it) or "error".
	State string `json:"state"`
	Done  int64  `json:"done,omitempty"`
	Total int64  `json:"total,omitempty"`
	Error string `json:"error,omitempty"`
}

// Usage is what the daemon knows of the agents' plan limits: the reply to
// usage.get and usage.refresh, and the data of every `usage` event.
type Usage struct {
	Accounts []Account `json:"accounts"`
	// Offer is per agent the profile worth switching to, as State.Active
	// names one: the active one is over profile_switch_at and this one has
	// the most room. Set while profile_switch is "notify".
	Offer map[string][]string `json:"offer,omitempty"`
}

// Account is one sign-in of an agent: its default config, a profile's, or
// one pando saw it run in or found.
type Account struct {
	Agent  string   `json:"agent"`
	Name   string   `json:"name"`          // "default", the profile's, or a seen config's directory
	Env    []string `json:"env,omitempty"` // KEY=VALUE that picks its config; none for the default
	Plan   string   `json:"plan,omitempty"`
	Limits []Limit  `json:"limits,omitempty"`
	// Checked is when Limits were measured, zero for never.
	Checked time.Time `json:"checked,omitzero"`
	// Note is why Limits are not current, "" when they are: Limits are then
	// the last ones measured, a window that has reset since back at zero.
	Note string `json:"note,omitempty"`
}

// ConfigName is what agent's config directory dir goes by where no profile
// names it: its name without the leading dot and the agent's name before a
// dash, "work" for ~/.claude-work; the directory's name when that leaves none
// or one of taken, the names its other accounts go by, so a name picks one.
func ConfigName(agent, dir string, taken []string) string {
	base := filepath.Base(dir)
	if name := strings.TrimPrefix(strings.TrimPrefix(base, "."), agent+"-"); name != "" && !slices.Contains(taken, name) {
		return name
	}

	return base
}

// ProfileName is what agent's account that runs with env goes by: the name
// Usage gave it, else name, the one its config or [profiles] gives it.
func (s *State) ProfileName(agent string, env []string, name string) string {
	if given := s.Names[agent][strings.Join(env, " ")]; given != "" {
		return given
	}

	return name
}

// Peak is how spent the account is, in percent: its fullest limit every
// model draws from, as a model's own or a pool's at its end leaves the others
// room; the fullest of those where it has none, as agy's pools. False when no
// limit is known.
func (a Account) Peak() (float64, bool) {
	shared, own, hasShared := 0.0, 0.0, false

	for _, l := range a.Limits {
		if l.Model != "" || l.Pool != "" {
			own = max(own, l.Percent)
			continue
		}

		shared, hasShared = max(shared, l.Percent), true
	}

	if !hasShared {
		return own, len(a.Limits) > 0
	}

	return shared, true
}

// Limit is one window of a plan's allowance. Each agent's usage source says
// whose it is, so Usage draws every agent alike: a pool is a block of its
// own, a model's own allowance a tick on its pool's limit of the window.
type Limit struct {
	Window  string    `json:"window"`          // its span: "5h", "7d", "30d", "1mo" for a calendar month
	Pool    string    `json:"pool,omitempty"`  // the models of an allowance apart, whose use no other limit counts ("Claude and GPT", "chat"); "" for the plan's own
	Model   string    `json:"model,omitempty"` // the model whose own allowance it is within its pool's limit of the window ("Fable"), "" for every model's
	Percent float64   `json:"percent"`         // used, 0 to 100
	Resets  time.Time `json:"resets,omitzero"` // zero where the service does not say
}

// SessionProfileParams is session.profile: session ID's agent ends and
// continues the same conversation under profile Env, KEY=VALUE as
// State.Active names one; none for the agent's default.
type SessionProfileParams struct {
	ID  string   `json:"id"`
	Env []string `json:"env"`
	// Name picks the profile in place of Env, as Account names it:
	// "default" for the agent's default.
	Name string `json:"name,omitempty"`
	// Send is typed and submitted once the agent is back at its prompt, a
	// session asleep woken for it: a session that moves itself has no caller
	// left to say what comes next.
	Send string `json:"send,omitempty"`
}

// Percent is how much of the download is in, 0 while the size is unknown.
func (u Update) Percent() int {
	if u.Total <= 0 {
		return 0
	}

	return int(min(u.Done*100/u.Total, 100))
}

// Screen is a session's rendered terminal, the reply to session.screen.
type Screen struct {
	Lines         []string `json:"lines"`
	CursorX       int      `json:"cursor_x"`
	CursorY       int      `json:"cursor_y"`
	CursorVisible bool     `json:"cursor_visible"`
	CursorStyle   int      `json:"cursor_style,omitempty"` // DECSCUSR the app asked for: 0 the terminal's own, 1-6 block, underline, bar, each blinking then steady
	Mouse         bool     `json:"mouse"`                  // app enabled mouse reporting
	// Scrollback is the lines Scroll can page back into; 0 while the app
	// draws on the alternate screen, which has none and scrolls itself.
	Scrollback int  `json:"scrollback"`
	AltScreen  bool `json:"alt_screen,omitempty"` // the app is on the alternate screen, as vim, less and a fullscreen claude are
	// Cols is the emulator's width: a line as wide as it may run on into the
	// next one, as soft-wrapped text does.
	Cols int `json:"cols,omitempty"`
	// Cwd is the directory the program in front is in, which the relative
	// paths it prints start from; "" where the system does not say (Linux
	// tells).
	Cwd string `json:"cwd,omitempty"`
	// Pushed counts the lines scrolled into scrollback since the session
	// started; ScreenParams.Pushed sends it back.
	Pushed int `json:"pushed,omitempty"`
	// Graphics is the kitty graphics commands that give the client's own
	// terminal the images the session's app drew or deleted since
	// ScreenParams.GraphicsFrom, for a client that asked with Graphics. The
	// client writes them out as they are; the Lines hold a placeholder cell
	// (U+10EEEE) wherever an image shows, which its terminal fills in.
	// GraphicsNext is the GraphicsFrom of the next call.
	Graphics     string `json:"graphics,omitempty"`
	GraphicsNext int    `json:"graphics_next,omitempty"`
}

// Key mirrors uv.Key so the daemon's emulator can encode it for the PTY
// according to the app's current terminal modes.
type Key struct {
	Code rune   `json:"code"`
	Mod  int    `json:"mod,omitempty"`
	Text string `json:"text,omitempty"`
}

// Mouse is a mouse event to replay into a session's terminal.
type Mouse struct {
	Kind   string `json:"kind"` // click | release | motion | wheel
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Button int    `json:"button"`
	Mod    int    `json:"mod,omitempty"`
}

// InputParams is session.input. Every field that is set is delivered, in
// field order: Text goes straight to the PTY, the rest through the emulator
// so the app's terminal modes decide the encoding.
type InputParams struct {
	ID    string `json:"id"`
	Text  string `json:"text,omitempty"` // raw bytes to the PTY
	Keys  []Key  `json:"keys,omitempty"`
	Paste string `json:"paste,omitempty"`
	Mouse *Mouse `json:"mouse,omitempty"`
	Wake  bool   `json:"wake,omitempty"` // an asleep session wakes first, and the call waits for it; without it the input is refused
}

// ReadParams is session.read: the session's screen as plain text. Scrollback
// prepends everything the emulator still holds; Lines keeps only the last N
// of what that selects, which is how a caller asks for a tail without
// pulling ten thousand lines through the socket.
type ReadParams struct {
	ID         string `json:"id"`
	Scrollback bool   `json:"scrollback,omitempty"`
	Lines      int    `json:"lines,omitempty"`
}

// WaitParams is session.wait: block until the session's status is one of
// Until, or its screen matches Match, whichever happens first. It is the call
// that lets a script drive an agent without polling.
type WaitParams struct {
	ID string `json:"id"`
	// Until is any of idle, blocked, running, asleep, exited. Empty waits for
	// the settled states: idle, blocked, asleep, exited.
	Until []string `json:"until,omitempty"`
	// Match is a Go regular expression tested against the screen text. Set on
	// its own it is the only condition; with Until, either one returns.
	Match string `json:"match,omitempty"`
	// Timeout in milliseconds. 0 waits forever.
	Timeout int `json:"timeout_ms,omitempty"`
}

// Settled are the statuses session.wait stops at when Until says nothing:
// every state in which the session is no longer working on its own.
var Settled = []string{"idle", "blocked", "asleep", "exited"}

// ScreenParams is session.screen. Cols and Rows resize the session when both
// are set; Scroll pages back into scrollback.
type ScreenParams struct {
	ID     string `json:"id"`
	Cols   int    `json:"cols,omitempty"`
	Rows   int    `json:"rows,omitempty"`
	Scroll int    `json:"scroll,omitempty"` // lines back into scrollback
	// Pushed is the Screen.Pushed Scroll was taken against: the lines
	// pushed since move the page up with them, so it stays on its text.
	Pushed int `json:"pushed,omitempty"`
	// Graphics is set by a client whose terminal draws kitty images, with
	// its cell in pixels, which apps size their images by. The reply then
	// has the session's images from GraphicsFrom on: the Screen.GraphicsNext
	// the client drew up to, 0 for all of them.
	Graphics     bool `json:"graphics,omitempty"`
	CellWidth    int  `json:"cell_width,omitempty"`
	CellHeight   int  `json:"cell_height,omitempty"`
	GraphicsFrom int  `json:"graphics_from,omitempty"`
}

// MoveParams is project.move and workspace.move: Path takes the place To
// holds now, among the projects or among its project's worktrees, and the
// ones after it shift up. An index outside the list is clamped to it.
type MoveParams struct {
	Path string `json:"path"`
	To   int    `json:"to"`
}

// SessionMoveParams is session.move: session ID takes the place session To
// holds now, in the order session.list and the Sessions tree list sessions.
// Both are sessions of the same workspace, and ID's tabs move with it; or
// both are tabs of one session, reordering its tab strip.
type SessionMoveParams struct {
	ID string `json:"id"`
	To string `json:"to"`
}

// FocusParams is focus: the daemon broadcasts it unchanged so every attached
// TUI shows the same workspace, session or file.
type FocusParams struct {
	Workspace string `json:"workspace,omitempty"`
	Session   string `json:"session,omitempty"`
	Open      string `json:"open,omitempty"`
}

// Instance names the pando instance this process belongs to, from
// PANDO_INSTANCE: "" for the default one. A named instance runs a daemon of
// its own, with its own socket and state.json; config.toml and the data
// directory are shared.
func Instance() string {
	if n := os.Getenv("PANDO_INSTANCE"); n != "default" {
		return n
	}

	return ""
}

// ConfigDir is where config.toml and state.json live:
// PANDO_CONFIG_DIR, else the user's config directory.
func ConfigDir() string {
	if d := os.Getenv("PANDO_CONFIG_DIR"); d != "" {
		return d
	}

	d, _ := os.UserConfigDir()

	return filepath.Join(d, "pando")
}

// Dir is pando's runtime directory, holding the socket, the lock and the
// daemon log: PANDO_RUNTIME_DIR, which a session's own pando commands
// inherit, else the instance's.
func Dir() string {
	if d := os.Getenv("PANDO_RUNTIME_DIR"); d != "" {
		return d
	}

	return InstanceDir(Instance())
}

// InstanceDir is the runtime directory of instance name, "" for the default
// one; a named one lives inside the default's.
func InstanceDir(name string) string {
	d := filepath.Join(os.TempDir(), fmt.Sprintf("pando-%d", os.Getuid()))
	if x := os.Getenv("XDG_RUNTIME_DIR"); x != "" {
		d = filepath.Join(x, "pando")
	}

	if name == "" {
		return d
	}

	return filepath.Join(d, "instances", name)
}

// SocketPath is the unix socket every client dials.
func SocketPath() string { return filepath.Join(Dir(), "pando.sock") }

// Call sends one request and decodes the reply into result, which may be nil;
// a *json.RawMessage keeps it raw. The one-second timeout covers the dial
// only: a daemon that accepts the connection and then wedges blocks the
// caller, so the TUI makes its calls from a tea.Cmd.
func Call(method string, params, result any) error {
	return CallAt(SocketPath(), method, params, result)
}

// CallAt is Call to the daemon listening on sock.
func CallAt(sock, method string, params, result any) error {
	conn, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	req := Request{Method: method}
	if params != nil {
		if req.Params, err = json.Marshal(params); err != nil {
			return err
		}
	}

	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return err
	}

	var resp Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return err
	}

	if resp.Error != "" {
		return errors.New(resp.Error)
	}

	if result != nil && resp.Result != nil {
		return json.Unmarshal(resp.Result, result)
	}

	return nil
}

// Subscribe streams events until the connection drops, then closes the
// channel. Sends block on a 64-deep buffer, so the caller must keep receiving
// until the close; abandoning the channel strands the goroutine and the
// connection for the life of the process.
func Subscribe() (<-chan Event, error) { return SubscribeAt(SocketPath()) }

// SubscribeAt is Subscribe to the daemon listening on sock.
func SubscribeAt(sock string) (<-chan Event, error) {
	conn, err := net.DialTimeout("unix", sock, time.Second)
	if err != nil {
		return nil, err
	}

	if err := json.NewEncoder(conn).Encode(Request{Method: "subscribe"}); err != nil {
		_ = conn.Close()
		return nil, err
	}

	ch := make(chan Event, 64)

	go func() {
		defer func() { _ = conn.Close() }()
		defer close(ch)

		dec := json.NewDecoder(conn)

		for {
			var ev Event
			if dec.Decode(&ev) != nil {
				return
			}

			ch <- ev
		}
	}()

	return ch, nil
}

// EnsureDaemon starts `pando serve` in the background unless one answers.
func EnsureDaemon() error {
	if Call("ping", nil, nil) == nil {
		return nil
	}

	exe, err := os.Executable()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}

	logf, err := os.OpenFile(filepath.Join(Dir(), "daemon.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}

	defer func() { _ = logf.Close() }() // the daemon keeps its own descriptor

	argv := daemonArgv(exe)

	var cmd *exec.Cmd
	for _, attr := range daemonAttrs() {
		cmd = exec.Command(argv[0], argv[1:]...)
		cmd.Stdout, cmd.Stderr = logf, logf
		cmd.Env = WithoutNoColor(os.Environ())
		cmd.SysProcAttr = attr

		if err = cmd.Start(); err == nil {
			break
		}
	}

	if err != nil {
		return err
	}

	go func() { _ = cmd.Wait() }() // reap it if it exits while we run

	for range 50 {
		time.Sleep(40 * time.Millisecond)

		if Call("ping", nil, nil) == nil {
			return nil
		}
	}

	return fmt.Errorf("daemon did not start, see %s", filepath.Join(Dir(), "daemon.log"))
}

// BuildID identifies this pando binary; a daemon reports its own from ping.
// ponytail: size and mtime of the executable, not a content hash.
var BuildID = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}

	st, err := os.Stat(exe)
	if err != nil {
		return ""
	}

	return fmt.Sprintf("%d-%d", st.Size(), st.ModTime().UnixNano())
})

// DaemonBuild is the running daemon's BuildID, "" for daemons that predate it.
func DaemonBuild() string {
	var r struct {
		Build string `json:"build"`
	}
	if Call("ping", nil, &r) != nil {
		return ""
	}

	return r.Build
}

// RestartDaemon replaces the running daemon with this binary's. Sessions
// are respawned from their saved specs; their scrollback is lost.
func RestartDaemon() error {
	_ = Call("shutdown", nil, nil) // no daemon answering is the state we want
	for i := 0; i < 100 && Call("ping", nil, nil) == nil; i++ {
		time.Sleep(50 * time.Millisecond)
	}

	var err error
	for range 10 { // the old process keeps the lock until its sessions are gone
		if err = EnsureDaemon(); err == nil {
			return nil
		}
	}

	return err
}

// WithoutNoColor drops NO_COLOR: agent shells set it, and a daemon or TUI
// inheriting it would render every session and the UI monochrome.
func WithoutNoColor(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		return strings.HasPrefix(kv, "NO_COLOR=")
	})
}
