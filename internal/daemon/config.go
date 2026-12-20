package daemon

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/xseman/pando/internal/proto"
)

// config.toml holds what a user configures: settings and agent presets.
// state.json keeps what pando remembers: projects, drafts and sessions.
type config struct {
	proto.Settings
	Agents map[string][]string `toml:"agents"`
	Resume map[string][]string `toml:"resume"`
	// ResumeID continues the very conversation a session had open, when its
	// agent says which; {id} in an argument becomes the conversation's id.
	ResumeID map[string][]string `toml:"resume_id"`
	// ResumeJob attaches to the background job a session was attached to,
	// while it still runs; {id} becomes the job's id.
	ResumeJob map[string][]string `toml:"resume_job"`
	// StopJob stops the background job a session is attached to when the
	// session is killed or put to sleep; {id} becomes the job's id.
	StopJob map[string][]string `toml:"stop_job"`
	// ResumeEnv names, per program, the variables that pick where it keeps
	// its config and conversations: they go before the command that
	// continues it, so it looks where it was started to.
	ResumeEnv map[string][]string `toml:"resume_env"`
	// QuickTree is the bool before quick_open_view: read as "tree", never written.
	QuickTree bool `toml:"quick_open_tree"`
}

func defaultConfig() config {
	shell := defaultShell()
	// The desktop's own event sounds, so nothing ships with pando.
	done, req := "/usr/share/sounds/freedesktop/stereo/complete.oga", "/usr/share/sounds/freedesktop/stereo/dialog-information.oga"
	if runtime.GOOS == "darwin" {
		done, req = "/System/Library/Sounds/Glass.aiff", "/System/Library/Sounds/Ping.aiff"
	}

	return config{
		Settings: proto.Settings{
			Hidden: true, Icons: "ascii", Width: 40, WidthR: 32, GitDeco: true, GitTree: true, Crumbs: true, Reveal: true,
			Theme: "vscode", DiffView: "inline", Borders: true, FmtSave: true, Diags: true, MsgAgent: "auto", MsgStyle: "conventional", QuickView: "name",
			TermPos: "bottom", TermH: 12, SessHi: "tint",
			SpSort: "created", SpGroup: "workspace", SpProj: "manual", ExSort: "name",
			Sounds: true, SoundDone: done, SoundReq: req, Updates: true, FontOffer: true, Anim: true, Tips: true, GroupHov: true, Blanks: "selection", ClaudeBg: true, TabSize: 4, MDWidth: 80, Sleep: 60, Upload: 10,
			Usage: true, Switch: "notify", SwitchAt: 95, USort: "profiles",
			Drawers: []string{"Commits", "Graph", "Branches", "Stashes", "Remotes"},
			Right:   proto.Columns{{Views: []string{"agents"}}},
		},
		Agents: map[string][]string{
			"claude": {"claude"}, "codex": {"codex"}, "gemini": {"gemini"}, "agy": {"agy"}, "grok": {"grok"},
			"opencode": {"opencode"}, "shell": {shell}, "terminal": {shell},
		},
		Resume: map[string][]string{
			"claude": {"claude", "--continue"}, "codex": {"codex", "resume", "--last"},
			"opencode": {"opencode", "--continue"}, "grok": {"grok", "--continue"}, "agy": {"agy", "--continue"},
		},
		ResumeID:  map[string][]string{"claude": {"claude", "--resume", "{id}"}},
		ResumeJob: map[string][]string{"claude": {"claude", "attach", "{id}"}},
		StopJob:   map[string][]string{"claude": {"claude", "stop", "{id}"}},
		ResumeEnv: map[string][]string{
			"claude": {"CLAUDE_CONFIG_DIR"}, "codex": {"CODEX_HOME"}, "grok": {"GROK_HOME"},
			"opencode": {"OPENCODE_CONFIG_DIR", "OPENCODE_DATA_DIR"},
		},
	}
}

// loadConfig reads path over the defaults. An [agents] table replaces the
// default presets, so a preset can be removed by leaving it out.
func loadConfig(path string) (config, error) {
	c := defaultConfig()
	agents, resume, resumeID, resumeJob, stopJob, resumeEnv := c.Agents, c.Resume, c.ResumeID, c.ResumeJob, c.StopJob, c.ResumeEnv
	c.Agents, c.Resume, c.ResumeID, c.ResumeJob, c.StopJob, c.ResumeEnv = nil, nil, nil, nil, nil, nil

	md, err := toml.DecodeFile(path, &c)
	if err != nil {
		return defaultConfig(), err
	}

	for _, k := range md.Undecoded() {
		// session_position went with the session's column, vim_mode,
		// activity_bar and [databases] with their features: a config from
		// before still has them. left and right decode themselves (Columns),
		// so toml counts their keys as undecoded.
		if !slices.Contains([]string{"session_position", "vim_mode", "activity_bar"}, k.String()) && k[0] != "databases" && k[0] != "left" && k[0] != "right" {
			fmt.Fprintf(os.Stderr, "%s: unknown key %s\n", path, k)
		}
	}

	if c.Agents == nil {
		c.Agents = agents
	}

	if c.Resume == nil {
		c.Resume = resume
	}

	if c.ResumeID == nil {
		c.ResumeID = resumeID
	}

	if c.ResumeJob == nil {
		c.ResumeJob = resumeJob
	}

	if c.StopJob == nil {
		c.StopJob = stopJob
	}

	if c.ResumeEnv == nil {
		c.ResumeEnv = resumeEnv
	}

	if c.Icons == "" {
		c.Icons = "ascii"
	}

	if c.QuickTree && !md.IsDefined("quick_open_view") { // a config from before quick_open_view
		c.QuickView = "tree"
	}

	c.QuickTree = false

	return c, nil
}

func tomlValue(v any) string {
	b, err := toml.Marshal(map[string]any{"v": v})
	if err != nil {
		return `""`
	}

	return strings.TrimSpace(strings.TrimPrefix(string(b), "v = "))
}

func list(l []string) []string {
	if l == nil {
		return []string{}
	}

	return l
}

func tomlColumns(cs proto.Columns) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		views := c.Views
		if views == nil {
			views = []string{}
		}

		parts[i] = "{ views = " + tomlValue(views)
		if c.Width > 0 {
			parts[i] += fmt.Sprintf(", width = %d", c.Width)
		}

		parts[i] += " }"
	}

	return "[" + strings.Join(parts, ", ") + "]"
}

// table writes a settings map under the heading already in b; toml sorts the
// keys and quotes the ones that are not bare.
func table[V any](b *strings.Builder, m map[string]V) {
	out, err := toml.Marshal(m)
	if err != nil {
		return // the settings maps are string keys to strings or string slices
	}

	b.Write(out) // a Builder never fails
}

// encode writes every key with its documentation. ponytail: comments the
// user adds are lost on the next write; keep a line-level patcher if that bites.
func (c *config) encode() []byte {
	s := c.Settings

	var b strings.Builder

	kv := func(comment, key string, v any) {
		if comment != "" {
			b.WriteString("\n# " + strings.ReplaceAll(comment, "\n", "\n# ") + "\n")
		}

		fmt.Fprintf(&b, "%s = %s\n", key, tomlValue(v))
	}

	b.WriteString("# pando settings. pando rewrites this file when a setting changes in the TUI\n" +
		"# or through `pando set KEY VALUE`; comments other than these are not kept.\n" +
		"# Edits made here apply to running pando windows within a few seconds.\n")
	kv("Color theme: \"vscode\" follows the terminal background, \"vscode-dark\",\n\"vscode-light\", or \"terminal\" for the terminal profile's ANSI colors.", "color_theme", s.Theme)
	kv("Icons: \"nerd\" needs a Nerd Font as the terminal font, \"emoji\" and \"ascii\" work everywhere.", "icons", s.Icons)
	kv("Diffs: \"inline\" or \"split\" (side by side when the main area has 90 columns).", "diff_view", s.DiffView)
	kv("A file's diff shows the whole file, not only the changes and three lines around\nthem. z in a diff toggles it.", "diff_full", s.DiffFull)
	kv("Show dotfiles in Files.", "hidden", s.Hidden)
	kv("Files sorts by \"name\" or by \"type\" (extension, then name), folders first,\nas VS Code's explorer.sortOrder.", "explorer_sort", s.ExSort)
	kv("Files selects the file the editor shows, unfolding its folders, as VS Code's\nexplorer.autoReveal, and comes to the front of its column: a file or a change opened,\nits tab picked or a session switched to. Opened from Search or Source Control in Files'\nown column, that view stays.", "auto_reveal", s.Reveal)
	kv("Color Files entries by their git status.", "git_deco", s.GitDeco)
	kv("Show Source Control changes as a tree instead of a flat list.", "git_tree", s.GitTree)
	kv("Quick open (ctrl+p) lists a file by its \"path\", its \"name\" before its folder, or in a \"tree\"\nof folders (in its Files tab). ctrl+t in it switches.", "quick_open_view", s.QuickView)
	kv("Source Control history drawers to show: Graph, Commits, File History, Branches,\nWorktrees, Remotes, Stashes, Tags.", "git_drawers", list(s.Drawers))
	kv("Fold those drawers into one Tools row.", "git_drawers_folded", s.GitFold)
	kv("The agent that writes a commit message (A, or the message box's menu): \"auto\", the first\n"+
		"installed of \"claude\", \"codex\", \"gemini\" and \"opencode\", or one of them.", "commit_agent", s.MsgAgent)
	kv("Its style: \"conventional\" (Conventional Commits, worded as the repository's recent\n"+
		"subjects), \"repository\" (whatever convention those follow) or \"plain\" (an imperative subject).", "commit_style", s.MsgStyle)
	kv("Frame each panel with a titled border.", "panel_borders", s.Borders)
	kv("Default widths of left and right sidebar columns without their own width.", "width", s.Width)
	kv("", "width_right", s.WidthR)
	kv("Format a file with its [format] tool when it is saved.", "format_on_save", s.FmtSave)
	kv("Start a file's [lsp] server when it opens, and show the errors and warnings it reports\n"+
		"in editors, diffs, the status bar, Explorer and Source Control.", "lsp_diagnostics", s.Diags)
	kv("Draw spaces as · and tabs as → in editors, as VS Code's editor.renderWhitespace: \"none\",\n"+
		"\"boundary\" (all but single spaces between words), \"selection\" (inside the selection),\n"+
		"\"trailing\" (at line ends) or \"all\".", "render_whitespace", s.Blanks)
	kv("Most editor tabs open at once, as VS Code's workbench.editor.limit: opening one more\n"+
		"closes the least recently used. Unsaved editors count but are never closed. 0: no limit.", "editor_limit", s.EdLimit)
	kv("Resume claude as a background session (`pando claude`, claude --bg): Claude Code runs\n"+
		"it, not pando's terminal, so a pando restart does not stop it or its subagents, and\n"+
		"pando attaches to it again. Type `pando claude` in a shell to start one that way.", "claude_background", s.ClaudeBg)
	kv("Show a file's path under its tab, as VS Code's breadcrumbs.enabled; clicking a folder\nbrowses it.", "breadcrumbs", s.Crumbs)
	kv("Editors wrap long lines at the edge; off, they scroll sideways under a horizontal\nscrollbar. alt+z toggles it.", "word_wrap", s.Wrap)
	kv("A tab's width in editors, VS Code's editor.tabSize, and whether the tab key indents\n"+
		"with that many spaces instead (editor.insertSpaces): the defaults for a file whose\n"+
		".editorconfig and lines say nothing. The status bar's Tab Size sets the file's own.", "tab_size", s.TabSize)
	kv("", "insert_spaces", s.Spaces)
	kv("Rendered Markdown lays out at most this many cells wide, its margins included, as glow's\n"+
		"-w does; a wider panel leaves the rest blank. 0 fills the panel.", "markdown_width", s.MDWidth)
	kv("Play a sound when a session out of view finishes a run or waits for an answer:\nthe files played by paplay, pw-play, afplay, ffplay or mpv; \"\" rings the terminal bell.", "sounds", s.Sounds)
	kv("", "sound_done", s.SoundDone)
	kv("", "sound_request", s.SoundReq)
	kv("Check GitHub once a day for a newer pando and offer it in the status bar.\nThe update replaces the pando binary; restart pando to run it.", "update_check", s.Updates)
	kv("Offer Symbols Nerd Font Mono, the icons alone, in the status bar while no Nerd Font is\n"+
		"installed, for icons = \"nerd\"; not over SSH, nor in kitty, WezTerm or Ghostty, which bring them.", "nerd_font_offer", s.FontOffer)
	kv("Text effects: a renamed session or a switched branch morphs through noise, a new one\n"+
		"decodes in, counts roll and busy labels shimmer.", "animations", s.Anim)
	kv("An icon button the pointer rests on names itself and its key in a box by the pointer,\n"+
		"as VS Code's hovers do.", "tooltips", s.Tips)
	kv("In a split, the editor group under the pointer is framed thin, the focused one heavy.", "group_hover", s.GroupHov)
	kv("Terminal panel: \"bottom\" (under the editor), \"left\" or \"right\" (a tab of that\nsidebar), its height in rows, and whether it is open.", "terminal_position", s.TermPos)
	kv("", "terminal_height", s.TermH)
	kv("", "terminal_open", s.TermOpen)
	kv("The shell every terminal opens - a session, a session's tab, the Terminal panel - as a\n"+
		"command with its arguments, e.g. \"fish\" or \"zsh -l\". \"\" opens the [agents] shell preset,\n"+
		"else your login shell. One that is missing or fails at once falls back on bash.", "shell", s.Shell)

	kv("A session that waits for an answer, finished unseen or ended with an error: \"tint\"\n"+
		"its tab, and color its status in Sessions, in its symbol's color and pulse until it is clicked\n"+
		"(colors blocked_bg, done_bg and their _soft_bg), \"steady\" to tint without the pulse, or \"off\".", "session_highlight", s.SessHi)
	kv("Sessions view: sessions sorted by \"created\" or \"updated\" (last input or change of state),\n"+
		"grouped by \"workspace\" (project and worktree) or \"time\" (Today, Yesterday, …), and\n"+
		"the states left out: blocked, running, done, flag, watch, idle, asleep, exited.", "spaces_sort", s.SpSort)
	kv("", "spaces_group", s.SpGroup)
	kv("", "spaces_hide", list(s.SpHide))
	kv("Put an agent's session to sleep once it has been idle and unused - nobody typed into it,\n"+
		"looked at it or saw it change - for this many minutes: its process, and a claude's background\n"+
		"job, stop to free their memory; opening it brings the agent back. 0: never.", "sleep_after", s.Sleep)
	kv("Sessions view: projects in their \"manual\" order (drag, alt+up/down) or by \"updated\",\n"+
		"the one whose sessions changed last first.", "spaces_project_sort", s.SpProj)
	kv("Ask each agent's service for its plan limits, shown in Sessions' Usage tab and the status\n"+
		"bar: claude's with the sign-in each profile's Claude Code keeps, codex's through its own\n"+
		"app-server. Nothing is asked while it is off.", "usage", s.Usage)
	kv("The profile new sessions of an agent start with has used profile_switch_at percent of a\n"+
		"limit (50 to 100): \"notify\" offers the profile with the most room, \"auto\" makes it the one\n"+
		"new sessions start with, \"off\" does neither. Running sessions stay where they are.", "profile_switch", s.Switch)
	kv("", "profile_switch_at", s.SwitchAt)
	kv("A session's profile in Sessions by its first letter only; its tip names it whole.", "profile_initial", s.Initial)
	kv("Usage lists its profiles in the \"profiles\" order (drag, alt+up/down), by \"use\" the\n"+
		"fullest first, \"room\" the emptiest first, \"recent\" the one a session ran on last first,\n"+
		"or \"reset\" the one whose fullest limit resets soonest first; a \"-\" before one, \"-room\",\n"+
		"reverses it.", "usage_sort", s.USort)
	kv("Other machines whose pando this one follows, by the name ssh knows them by (~/.ssh/config,\n"+
		"Tailscale), e.g. [\"beast\"]: their sessions list beside this machine's, marked with the\n"+
		"machine, and a session moves between them with its worktree and its claude conversation.\n"+
		"ssh must log in without asking, and pando must be installed there.", "hosts", list(s.Hosts))
	kv("Most megabytes a drop of files sends to a host without asking, all of them together:\n"+
		"a bigger one asks first, a video may be a mistake. 0: no limit.", "upload_limit", s.Upload)
	b.WriteString("\n# Sidebar columns per side, from the screen edge toward main, each with its tabs\n" +
		"# and optional width. Views: \"files\", \"git\", \"agents\", \"search\", \"machines\", \"session\"; unlisted\n" +
		"# views join the left column next to main.\n")
	fmt.Fprintf(&b, "left = %s\nright = %s\n", tomlColumns(s.Left), tomlColumns(s.Right))

	if len(s.GitPanes) > 0 {
		b.WriteString("\n# Source Control drawers: open state and height in rows.\n")
		table(&b, map[string]any{"git_panes": s.GitPanes})
	}

	b.WriteString("\n# Language servers, keyed by file extension or LSP language id; pando starts one\n" +
		"# on the first F12 in a matching file, e.g. zig = [\"zls\"] or python = [\"pyright-langserver\", \"--stdio\"].\n" +
		"# go and typescript/javascript work out of the box when their server is installed.\n[lsp]\n")
	table(&b, s.LSP)
	b.WriteString("\n# Formatters, keyed the same way; the file goes in on stdin and the formatted\n" +
		"# text comes back on stdout, $FILE in an argument becomes the file's path, e.g.\n" +
		"# ts = [\"prettier\", \"--stdin-filepath\", \"$FILE\"] or python = [\"black\", \"-q\", \"-\"].\n" +
		"# go uses gofmt out of the box. format_on_save runs them on ctrl+s.\n[format]\n")
	table(&b, s.Format)
	b.WriteString("\n# Key bindings: a key to a command id from `pando doctor`, \"\" unbinds it,\n" +
		"# e.g. \"ctrl+g\" = \"view.showSearch\".\n[keys]\n")
	table(&b, s.Keys)
	b.WriteString("\n# Color overrides for the active theme: palette keys from `pando doctor` as\n" +
		"# \"#rrggbb\" or an ANSI color number, e.g. accent = \"#ff8800\".\n[colors]\n")
	table(&b, s.Colors)
	b.WriteString("\n# Agent presets: the command a new session of that agent runs.\n[agents]\n")
	table(&b, c.Agents)
	b.WriteString("\n# Profiles: what a new session of an agent can run with besides its default, each\n" +
		"# KEY=VALUE set on it, e.g. [profiles.claude] work = [\"CLAUDE_CONFIG_DIR=~/.claude-work\"].\n" +
		"# The configs pando saw an agent run in ([resume_env]) are offered after these.\n")
	table(&b, map[string]any{"profiles": s.Profiles})
	b.WriteString("\n# Continuing an agent: when pando restarts it types this into the session's\n" +
		"# shell instead of leaving an empty prompt, keyed by the program it saw running.\n[resume]\n")
	table(&b, c.Resume)
	b.WriteString("\n# Continuing the very conversation a session had open, when the agent says which\n" +
		"# (claude does); {id} becomes its id. Two sessions never continue the same one.\n[resume_id]\n")
	table(&b, c.ResumeID)
	b.WriteString("\n# Attaching again to the background job a session was attached to (claude attach),\n" +
		"# which outlives pando; {id} becomes the job's id. A job that ended is resumed instead.\n[resume_job]\n")
	table(&b, c.ResumeJob)
	b.WriteString("\n# Stopping the background job a session is attached to when the session is killed\n" +
		"# or put to sleep (claude stop); {id} becomes the job's id. Its conversation is kept.\n[stop_job]\n")
	table(&b, c.StopJob)
	b.WriteString("\n# The variables that pick where a program keeps its config and conversations,\n" +
		"# e.g. CLAUDE_CONFIG_DIR: set on the program when pando saw it, they go before the\n" +
		"# command that continues it, so it resumes from the same place.\n[resume_env]\n")
	table(&b, c.ResumeEnv)

	return []byte(b.String())
}
