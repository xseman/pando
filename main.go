// pando: a terminal sidebar (files, git, agent sessions per worktree) with a
// daemon-backed CLI API.
package main

import (
	"bytes"
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/x/term"

	"github.com/xseman/pando/internal/daemon"
	"github.com/xseman/pando/internal/proto"
	"github.com/xseman/pando/internal/ui"
	"github.com/xseman/pando/internal/update"
)

const usage = `pando — terminal sidebar with agent sessions

  pando [--instance NAME] ...   run any command below in instance NAME: its own daemon,
                                projects and sessions, config.toml shared (PANDO_INSTANCE)
  pando instance ls             list the instances, running or stopped

  pando                         open the TUI in the project opened last
  pando DIR                     add DIR to the projects and open it
  pando FILE[:LINE[:COL]]       open FILE at LINE and COL in the project holding it
  pando serve                   run the daemon in the foreground
  pando stop                    stop the daemon (sessions are respawned next start, asleep ones stay so)
  pando doctor                  show the config path, the UI icons and the fonts that draw them
  pando version                 print the version this binary was built from
  pando update                  install the latest release over this binary
  pando call METHOD [JSON]      raw API call, prints the JSON result
  pando skill                   print the guide to driving pando from an agent
  pando claude [ARGS...]        claude as a background session, attached here: it outlives a pando restart

  pando project add|rm [DIR] | move DIR INDEX | ls
  pando ws ls | new [BRANCH] [--project DIR] | rm PATH | switch PATH | move PATH INDEX
  pando session new [--agent NAME] [--ws PATH] [--name NAME] [--parent ID] [--wait] [-- CMD...]
  pando session ls | get ID | kill ID | switch ID | rename ID [NAME...] | move ID OTHER
  pando session sleep ID | wake ID   stop its process to free memory | bring its agent back
  pando session continue [ID...]     tell agents a pando restart cut off to go on, all that
                                were in a turn when no ID is given
  pando session flag ID | unflag ID  keep it tinted in Sessions to come back to | stop
  pando session profile ID NAME [--send TEXT]   move its agent to profile NAME, then submit TEXT
  pando session host ID HOST|local [--copy] [--check]
                                move it to a machine in hosts, or back here, with its
                                worktree's changes and its claude conversation; --copy
                                leaves it and forks a copy there; --check says what the
                                move would meet and moves nothing
  pando host ls                 the machines in hosts: reached or why not
  pando host find               machines Tailscale and ~/.ssh/config know, not in hosts yet,
                                with their system and pando
  pando host load [NAME]        how busy NAME is, or this machine: processor, GPU, memory, disk
  pando host add NAME [--install]   add NAME to hosts once ssh reaches it; --install puts
                                this pando in its ~/.local/bin when it has none: copied
                                on the same system, else this release by install.sh
  pando host rm NAME | reconnect NAME
  pando host update NAME        its pando becomes this one (same system) or the newest
                                release, and restarts: its sessions restart with it
                                add and update with no NAME, in a terminal, ask which
  pando project host DIR HOST|local the project on that machine, made there from its branch
  pando session send ID TEXT... [--enter] [--wait]
  pando session keys ID KEY...  named keys, e.g. esc ctrl+c shift+tab
  pando session wait ID [--until idle|blocked|running|asleep|exited] [--match RE] [--timeout MS]
  pando session read ID [--scrollback] [--lines N]
  pando open FILE[:LINE[:COL]]  show FILE in every attached TUI
  pando set KEY VALUE           change a setting from config.toml, e.g. pando set icons ascii

ID is a session id, the name "session new --name" or "session rename" gave it,
or an unambiguous prefix of either. A session on a machine in hosts is HOST:ID,
its worktree HOST:/path.

Driving pando from an agent: "pando skill" prints skills/pando/SKILL.md, the
guide to doing it well. Read it before the first call.

API methods: ping state.get state.set draft.list draft.set project.add
project.remove project.move workspace.list workspace.new workspace.remove
workspace.move focus session.new session.get session.list session.kill
session.rename session.flag session.move session.sleep session.wake
session.continue session.profile session.host session.input session.screen
session.read session.wait usage.get usage.refresh update.status update.check
update.install host.list host.find host.load host.add host.remove host.reconnect
host.update project.host fs.list fs.read fs.write fs.change subscribe shutdown

The API covers sessions, workspaces, projects and settings — everything a
script needs to drive pando. Files, Changes, Search and the editor
are TUI surfaces over git and the filesystem; use git and your own tools for
those.
`

// skill is the guide to driving pando from an agent, printed by `pando skill`
// so the binary carries it wherever it is installed.
//
//go:embed skills/pando/SKILL.md
var skill string

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pando:", err)
		os.Exit(1)
	}
}

// tui opens the TUI on dir, with file open. Inside a session pando runs, a
// pando terminal's shell among them, it would draw itself inside its own
// screen: it hands file to that pando instead, else refuses.
func tui(dir, file string) error {
	id := os.Getenv("PANDO_SESSION")

	switch {
	case id == "":
		return ui.Run(dir, file)
	case file != "":
		return proto.Call("focus", proto.FocusParams{Open: file}, nil)
	}

	return fmt.Errorf("already inside pando (session %s): pando open FILE opens a file in it", id)
}

func run(args []string) error {
	args, err := instance(args)
	if err != nil {
		return err
	}

	if len(args) == 0 {
		return tui("", "") // no directory: the workspace shown last reopens
	}

	cmd, rest := args[0], args[1:]
	switch cmd {
	case "serve":
		return serve()
	case "version", "--version", "-v":
		fmt.Println("pando", update.Version)
		return nil

	case "doctor":
		fmt.Printf("pando %s\nconfig: %s\n\n", update.Version, filepath.Join(proto.ConfigDir(), "config.toml"))
		ui.Doctor(os.Stdout)

		cwd, _ := os.Getwd()
		ui.CommandIDs(os.Stdout, cwd)

		return nil

	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil

	case "skill":
		fmt.Print(skill)
		return nil

	case "claude":
		return claudeBackground(rest)
	case "instance":
		return instances(os.Stdout, rest)
	}

	if err := proto.EnsureDaemon(); err != nil {
		return err
	}

	switch cmd {
	case "call":
		if len(rest) == 0 {
			return errors.New("call METHOD [JSON]")
		}

		var params any
		if len(rest) > 1 {
			params = json.RawMessage(rest[1])
		}

		return printJSON(rest[0], params)

	case "stop":
		return stop()
	case "update":
		return selfUpdate()
	case "open":
		if len(rest) != 1 {
			return errors.New("open FILE[:LINE[:COL]]")
		}

		return proto.Call("focus", proto.FocusParams{Open: abs(rest[0])}, nil)

	case "set":
		if len(rest) != 2 {
			return errors.New("set KEY VALUE")
		}

		var v any = rest[1]

		_ = json.Unmarshal([]byte(rest[1]), &v) // numbers and booleans, else the string

		return proto.Call("state.set", map[string]any{"settings": map[string]any{rest[0]: v}}, nil)

	case "project":
		return project(rest)
	case "ws", "workspace":
		return workspace(rest)
	case "session", "s":
		return session(rest)
	case "host":
		return host(rest)
	}

	// Not a command: pando DIR adds DIR to the projects and opens it, pando
	// FILE[:LINE[:COL]] the directory holding FILE, with FILE open; inside a
	// session the pando it runs in opens FILE.
	if len(rest) == 0 {
		if st, err := os.Stat(cmd); err == nil && st.IsDir() {
			return tui(abs(cmd), "")
		}

		if path := ui.FileOf(cmd); path != "" {
			return tui(filepath.Dir(abs(path)), abs(cmd))
		}

		if strings.ContainsRune(cmd, filepath.Separator) || cmd == "." || cmd == ".." {
			return fmt.Errorf("%s is not a directory", cmd)
		}
	}

	return fmt.Errorf("unknown command %q (see pando help)", cmd)
}

// selfUpdate installs the newest release over this binary, through the
// daemon, so the TUI's chip and this command follow the same download.
func selfUpdate() error {
	var u proto.Update
	if err := proto.Call("update.check", nil, &u); err != nil {
		return err
	}

	switch {
	case u.State == "ready":
		fmt.Printf("pando %s is installed already, restart pando to run it\n", u.Latest)
		return nil

	// A build without a version installs the latest release: it is the way
	// back from a local `make install` to a released pando.
	case u.State == "current" && u.Current != update.Dev:
		fmt.Printf("pando %s is the latest release\n", u.Current)
		return nil
	}
	// Subscribed before the install starts, so no progress is missed. The
	// stream is abandoned on the way out; the process exits with it.
	events, err := proto.Subscribe()
	if err != nil {
		return err
	}

	fmt.Printf("pando %s → %s\n", u.Current, u.Latest)

	if err := proto.Call("update.install", nil, nil); err != nil {
		return err
	}

	for ev := range events {
		if ev.Kind != "update" {
			continue
		}

		var p proto.Update
		if json.Unmarshal(ev.Data, &p) != nil {
			continue
		}

		switch p.State {
		case "downloading":
			fmt.Printf("\r  %3d%%", p.Percent())
		case "ready":
			fmt.Printf("\r  installed, restart pando to run %s\n", p.Latest)
			return nil

		case "error":
			fmt.Println()
			return errors.New(p.Error)
		}
	}

	return errors.New("the daemon closed the connection")
}

// printJSON makes one call and prints its result, indented.
func printJSON(method string, params any) error {
	var out json.RawMessage
	if err := proto.Call(method, params, &out); err != nil {
		return err
	}

	var b bytes.Buffer

	_ = json.Indent(&b, out, "", "  ") // the daemon answers JSON
	fmt.Println(b.String())

	return nil
}

// out prints a value as the indented JSON the API commands answer with.
func out(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}

	fmt.Println(string(b))

	return nil
}

func abs(p string) string {
	if host, rest := proto.SplitHost(p); host != "" && rest[0] == '/' { // another machine's, host:/path; main.go:7 is a file here
		return p
	}

	if a, err := filepath.Abs(p); err == nil {
		return a
	}

	return p
}

func arg(rest []string, i int, def string) string {
	if i < len(rest) {
		return rest[i]
	}

	return def
}

// instanceName is what --instance and PANDO_INSTANCE take: one path segment,
// short enough for the socket path under it.
var instanceName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// instance takes a leading --instance NAME off args, for the command after it
// and the daemon and sessions that command starts. Given, it beats the
// runtime directory a session's own pando commands inherit.
func instance(args []string) ([]string, error) {
	if len(args) > 1 && args[0] == "--instance" {
		_ = os.Unsetenv("PANDO_RUNTIME_DIR")
		_ = os.Setenv("PANDO_INSTANCE", args[1])
		args = args[2:]
	}

	if n := os.Getenv("PANDO_INSTANCE"); n != "" && !instanceName.MatchString(n) {
		return nil, fmt.Errorf("instance %q: letters, digits, - and _, at most 32", n)
	}

	return args, nil
}

// instances lists to w the default instance and every named one that has run,
// each running or stopped.
func instances(w io.Writer, rest []string) error {
	if arg(rest, 0, "ls") != "ls" {
		return errors.New("instance ls")
	}

	names := []string{""} // the default

	entries, _ := os.ReadDir(filepath.Join(proto.ConfigDir(), "instances")) // none yet: the default alone
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}

	for _, n := range names {
		state := "stopped"

		if c, err := net.DialTimeout("unix", filepath.Join(proto.InstanceDir(n), "pando.sock"), time.Second); err == nil {
			_ = c.Close()
			state = "running"
		}

		_, _ = fmt.Fprintf(w, "%s\t%s\n", cmp.Or(n, "default"), state)
	}

	return nil
}

// ifLocal is the host a command names, "" for local, this machine.
func ifLocal(host string) string {
	if host == "local" {
		return ""
	}

	return host
}

func host(rest []string) error {
	name := arg(rest, 1, "")
	install := slices.Contains(rest, "--install")

	switch arg(rest, 0, "ls") {
	case "ls":
		return printJSON("host.list", nil)
	case "find":
		return printJSON("host.find", nil)
	case "load":
		return printJSON("host.load", map[string]string{"name": name})
	case "add":
		if name == "--install" {
			name = arg(rest, 2, "")
		}

		switch {
		case name != "":
			return proto.Call("host.add", proto.HostAddParams{Name: name, Install: install}, nil)
		case terminal():
			return pickHostsToAdd(install)
		}

	case "update":
		switch {
		case name != "":
			return proto.Call("host.update", map[string]string{"name": name}, nil)
		case terminal():
			return pickHostsToUpdate()
		}

	case "rm", "reconnect":
		if name != "" {
			return proto.Call(map[string]string{"rm": "host.remove", "reconnect": "host.reconnect"}[rest[0]], map[string]string{"name": name}, nil)
		}
	}

	return errors.New("host ls | find | load [NAME] | add NAME [--install] | rm NAME | reconnect NAME | update NAME")
}

// terminal is whether stdin and stdout are both a terminal, where a picker
// can ask.
func terminal() bool {
	return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
}

// pickHostsToAdd is pando host add with no name in a terminal: the machines
// host.find knows, each ticked added, pando installed where it is missing
// when that is ticked too.
func pickHostsToAdd(install bool) error {
	var found []proto.HostCandidate
	if err := proto.Call("host.find", nil, &found); err != nil {
		return err
	}

	if len(found) == 0 {
		return errors.New("no machine Tailscale or ~/.ssh/config knows is outside hosts: pando host add NAME")
	}

	rows := make([]ui.HostRow, 0, len(found))

	for _, c := range found {
		pando := ui.FoundPando(c)
		if c.Offline {
			pando = "offline"
		}

		rows = append(rows, ui.HostRow{Name: c.Name, System: c.System, Pando: pando})
	}

	names, err := ui.PickHosts("Add Machines", rows, &install)
	if err != nil {
		return err
	}

	return eachHost(names, "added", func(name string) error {
		return proto.Call("host.add", proto.HostAddParams{Name: name, Install: install}, nil)
	})
}

// pickHostsToUpdate is pando host update with no name in a terminal: the
// hosts whose pando is older than this one, each ticked updated.
func pickHostsToUpdate() error {
	var hosts []proto.Host
	if err := proto.Call("host.list", nil, &hosts); err != nil {
		return err
	}

	var rows []ui.HostRow

	for _, h := range hosts {
		if h.Behind {
			rows = append(rows, ui.HostRow{Name: h.Name, System: h.System, Pando: "pando " + cmp.Or(h.Version, "–")})
		}
	}

	if len(rows) == 0 {
		fmt.Println("no host has an older pando than this one:", update.Version)

		return nil
	}

	names, err := ui.PickHosts("Update pando", rows, nil)
	if err != nil {
		return err
	}

	return eachHost(names, "updated", func(name string) error {
		return proto.Call("host.update", map[string]string{"name": name}, nil)
	})
}

// eachHost runs do on each of names in turn, saying how each went.
func eachHost(names []string, done string, do func(string) error) error {
	var errs []error

	for _, name := range names {
		if err := do(name); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))

			continue
		}

		fmt.Println(name, done)
	}

	return errors.Join(errs...)
}

func project(rest []string) error {
	switch arg(rest, 0, "ls") {
	case "ls":
		var st proto.State
		if err := proto.Call("state.get", nil, &st); err != nil {
			return err
		}

		for _, p := range st.Projects {
			fmt.Println(p)
		}

		return nil

	case "add":
		return printJSON("project.add", map[string]string{"path": abs(arg(rest, 1, "."))})
	case "rm":
		return proto.Call("project.remove", map[string]string{"path": abs(arg(rest, 1, "."))}, nil)
	case "host":
		to := arg(rest, 2, "")
		if to == "" {
			return errors.New("project host DIR HOST|local")
		}

		path := arg(rest, 1, ".")
		if h, _ := proto.SplitHost(path); h == "" {
			path = abs(path)
		}

		return printJSON("project.host", proto.ProjectHostParams{Path: path, Host: ifLocal(to)})

	case "move", "mv":
		to, err := strconv.Atoi(arg(rest, 2, ""))
		if err != nil {
			return errors.New("project move DIR INDEX (0 is the top of the list)")
		}

		return proto.Call("project.move", proto.MoveParams{Path: abs(arg(rest, 1, ".")), To: to}, nil)
	}

	return errors.New("project add|rm [DIR] | move DIR INDEX | host DIR HOST | ls")
}

func workspace(rest []string) error {
	fs := flag.NewFlagSet("ws", flag.ContinueOnError)
	projectDir := fs.String("project", ".", "project directory")

	pos, err := parse(fs, rest[min(1, len(rest)):])
	if err != nil {
		return err
	}

	switch arg(rest, 0, "ls") {
	case "ls":
		return printJSON("workspace.list", nil)
	case "new":
		var root string
		if err := proto.Call("project.add", map[string]string{"path": abs(*projectDir)}, &root); err != nil {
			return err
		}

		if len(pos) > 1 {
			return errors.New("ws new [BRANCH] [--project DIR]")
		}

		return printJSON("workspace.new", map[string]string{"project": root, "branch": arg(pos, 0, "")}) // "": a random one

	case "rm":
		return proto.Call("workspace.remove", map[string]string{"path": abs(arg(pos, 0, ""))}, nil)
	case "move", "mv":
		to, err := strconv.Atoi(arg(pos, 1, ""))
		if err != nil {
			return errors.New("ws move PATH INDEX (0 is the top of its project)")
		}

		return proto.Call("workspace.move", proto.MoveParams{Path: abs(arg(pos, 0, "")), To: to}, nil)

	case "switch":
		return proto.Call("focus", proto.FocusParams{Workspace: abs(arg(pos, 0, ""))}, nil)
	}

	return errors.New("ws ls | new [BRANCH] | rm PATH | switch PATH | move PATH INDEX")
}

// parse reads flags from anywhere among the positionals, so `new feat --project x`
// works; `--` ends the flags and everything after it is positional.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string

	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}

		rest := fs.Args()
		if n := len(args) - len(rest); len(rest) == 0 || (n > 0 && args[n-1] == "--") {
			return append(pos, rest...), nil
		}

		pos, args = append(pos, rest[0]), rest[1:]
	}

	return pos, nil
}

// waitFor blocks on session.wait; until is the comma-separated list the flag
// takes, empty for the settled statuses.
func waitFor(id, until, match string, timeout int) (proto.Session, error) {
	p := proto.WaitParams{ID: id, Match: match, Timeout: timeout}
	if until != "" {
		p.Until = strings.Split(until, ",")
	}

	var s proto.Session

	err := proto.Call("session.wait", p, &s)

	return s, err
}

func session(rest []string) error {
	fs := flag.NewFlagSet("session", flag.ContinueOnError)
	agent := fs.String("agent", "", "agent preset (claude, codex, gemini, agy, grok, opencode, shell)")
	ws := fs.String("ws", ".", "workspace directory")
	name := fs.String("name", "", "name the session answers to")
	parent := fs.String("parent", "", "the session a --agent terminal shell is killed with")
	enter := fs.Bool("enter", false, "press enter after the text")
	wait := fs.Bool("wait", false, "block until the session settles; send implies --enter")
	until := fs.String("until", "", "statuses to wait for, comma separated (default idle,blocked,asleep,exited)")
	match := fs.String("match", "", "regular expression the screen must match")
	timeout := fs.Int("timeout", 0, "milliseconds before a wait gives up, 0 waits forever")
	scrollback := fs.Bool("scrollback", false, "include scrollback")
	lines := fs.Int("lines", 0, "keep only the last N lines")
	send := fs.String("send", "", "text profile submits once the agent is back at its prompt")
	copySession := fs.Bool("copy", false, "host: leave the session running and start a copy there")
	checkHost := fs.Bool("check", false, "host: say what the move would meet, and move nothing")

	pos, err := parse(fs, rest[min(1, len(rest)):])
	if err != nil {
		return err
	}

	switch arg(rest, 0, "ls") {
	case "ls":
		return printJSON("session.list", nil)
	case "get":
		return printJSON("session.get", map[string]string{"id": arg(pos, 0, "")})
	case "new":
		if *agent == "" && len(pos) == 0 {
			*agent = "shell"
		}

		var s proto.Session

		p := map[string]any{"workspace": abs(*ws), "agent": *agent, "name": *name, "parent": *parent, "cmd": pos}
		if err := proto.Call("session.new", p, &s); err != nil {
			return err
		}

		if !*wait {
			return out(s)
		}
		// An agent's TUI is not ready for a prompt until it has drawn itself;
		// a session starts busy, so the settled wait needs no activity gate.
		if s, err = waitFor(s.ID, *until, *match, *timeout); err != nil {
			return err
		}

		return out(s)

	case "kill":
		return proto.Call("session.kill", map[string]string{"id": arg(pos, 0, "")}, nil)
	case "sleep":
		return proto.Call("session.sleep", map[string]string{"id": arg(pos, 0, "")}, nil)
	case "wake":
		return printJSON("session.wake", map[string]string{"id": arg(pos, 0, "")})
	case "continue":
		return continueSessions(pos)
	case "profile":
		if len(pos) != 2 {
			return errors.New("session profile ID NAME [--send TEXT] (NAME as usage.get lists it, default for the agent's own)")
		}

		return printJSON("session.profile", proto.SessionProfileParams{ID: pos[0], Name: pos[1], Send: *send})

	case "host":
		if len(pos) != 2 {
			return errors.New("session host ID HOST [--copy] [--check] (a machine in hosts, or local for this one)")
		}

		return printJSON("session.host", proto.SessionHostParams{ID: pos[0], Host: pos[1], Copy: *copySession, Check: *checkHost})

	case "flag", "unflag":
		return proto.Call("session.flag", map[string]any{"id": arg(pos, 0, ""), "flagged": rest[0] == "flag"}, nil)
	case "rename": // no name: named by what runs in it again
		return proto.Call("session.rename", map[string]string{"id": arg(pos, 0, ""), "name": strings.Join(pos[min(1, len(pos)):], " ")}, nil)
	case "move", "mv":
		if len(pos) != 2 {
			return errors.New("session move ID OTHER (ID takes OTHER's place in its worktree, or among its session's tabs)")
		}

		return proto.Call("session.move", proto.SessionMoveParams{ID: pos[0], To: pos[1]}, nil)

	case "switch":
		return proto.Call("focus", proto.FocusParams{Session: arg(pos, 0, "")}, nil)
	case "send":
		if len(pos) < 2 {
			return errors.New("session send ID TEXT... [--enter] [--wait]")
		}

		id, text := pos[0], strings.Join(pos[1:], " ")

		in := proto.InputParams{ID: id, Text: text, Wake: true}
		if strings.Contains(text, "\n") {
			// Typed line by line a multi-line prompt submits at its first
			// newline; a paste arrives as one block wherever the app brackets it.
			in = proto.InputParams{ID: id, Paste: text, Wake: true}
		}

		if err := proto.Call("session.input", in, nil); err != nil {
			return err
		}

		if !*enter && !*wait { // waiting for a prompt never submitted only times out
			return nil
		}
		// A separate, slightly later Enter: line editors (ble.sh, some agent
		// prompts) treat "\r" inside a fast burst as a pasted newline.
		time.Sleep(50 * time.Millisecond)

		if err := proto.Call("session.input", proto.InputParams{ID: id, Text: "\r"}, nil); err != nil || !*wait {
			return err
		}
		// A turn takes a moment to start, and the settled wait would otherwise
		// return the idle the prompt was typed into. Give the session a window
		// to pick the work up; a turn that finishes inside it settles anyway,
		// so a timeout here is not an error.
		_, _ = waitFor(id, "running,blocked,exited", "", 3000)

		s, err := waitFor(id, *until, *match, *timeout)
		if err != nil {
			return err
		}

		return out(s)

	case "keys":
		if len(pos) < 2 {
			return fmt.Errorf("session keys ID KEY...\nkeys: %s\nprefixes: alt+ ctrl+ meta+ shift+ super+, any other character is itself",
				strings.Join(proto.KeyNames(), " "))
		}

		keys := make([]proto.Key, 0, len(pos)-1)
		for _, n := range pos[1:] {
			k, err := proto.ParseKey(n)
			if err != nil {
				return err // parsed before any is sent: a typo late in the list delivers nothing
			}

			keys = append(keys, k)
		}

		return proto.Call("session.input", proto.InputParams{ID: pos[0], Keys: keys, Wake: true}, nil)

	case "wait":
		s, err := waitFor(arg(pos, 0, ""), *until, *match, *timeout)
		if err != nil {
			return err
		}

		return out(s)

	case "read":
		var text string

		p := proto.ReadParams{ID: arg(pos, 0, ""), Scrollback: *scrollback, Lines: *lines}
		if err := proto.Call("session.read", p, &text); err != nil {
			return err
		}

		fmt.Println(text)

		return nil
	}

	return errors.New("session new | ls | get | kill | sleep | wake | continue | switch | rename | flag | unflag | profile | host | move | send | keys | wait | read")
}

// continueSessions tells the agents of sessions ids, with none given of each
// that was in a turn, to go on where a restart cut them off, and prints the
// sessions told. One that cannot be told does not keep the others from it.
func continueSessions(ids []string) error {
	if len(ids) == 0 {
		var ss []proto.Session
		if err := proto.Call("session.list", nil, &ss); err != nil {
			return err
		}

		for _, s := range ss {
			if s.CutOff() {
				ids = append(ids, s.ID)
			}
		}
	}

	told := []proto.Session{} // [], not null

	var errs []error

	for _, id := range ids {
		var s proto.Session
		if err := proto.Call("session.continue", map[string]string{"id": id}, &s); err != nil {
			errs = append(errs, err)
			continue
		}

		told = append(told, s)
	}

	return errors.Join(append(errs, out(told))...)
}

// stop shuts the daemon down and returns once it has let go of its lock, after
// its sessions: a pando started before that gets no daemon.
func stop() error {
	if err := proto.Call("shutdown", nil, nil); err != nil {
		return err
	}

	lock, err := os.OpenFile(lockPath(), os.O_RDWR, 0o600)
	if err != nil {
		return err
	}

	defer func() { _ = lock.Close() }()

	for range 300 {
		if lockFile(lock) == nil {
			return nil
		}

		time.Sleep(50 * time.Millisecond)
	}

	return errors.New("the daemon is still ending its sessions")
}

// lockPath is the file a daemon holds locked while it runs.
func lockPath() string { return filepath.Join(proto.Dir(), "pando.lock") }

// lockState takes the lock on the state.json in stateDir for the daemon whose
// runtime directory is dir, until the file it returns is closed. Two daemons
// with runtime directories of their own would each write its sessions over the
// other's. The file names dir, for the one refused to say where the other is.
func lockState(stateDir, dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(stateDir, "state.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}

	if lockFile(f) != nil {
		holder, _ := io.ReadAll(f) // Windows does not let a locked file be read
		_ = f.Close()

		return nil, fmt.Errorf("another pando daemon keeps %s, its PANDO_RUNTIME_DIR is %s",
			filepath.Join(stateDir, "state.json"), cmp.Or(string(holder), "another"))
	}

	err = f.Truncate(0)
	if err == nil {
		_, err = f.WriteString(dir)
	}

	if err != nil {
		_ = f.Close()
		return nil, err
	}

	return f, nil
}

func serve() error {
	if u := proto.UserDir(); u != "" { // else what an agent here records with finds no sound server
		_ = os.Setenv("XDG_RUNTIME_DIR", u) // fails only for a bad name
	}

	dir := proto.Dir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	// An instance's state directory is how pando instance ls finds it, even
	// before its first save.
	if err := os.MkdirAll(daemon.StateDir(), 0o755); err != nil {
		return err
	}

	lock, err := os.OpenFile(lockPath(), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}

	defer func() { _ = lock.Close() }()

	if err := lockFile(lock); err != nil {
		return errors.New("another pando daemon is running")
	}

	state, err := lockState(daemon.StateDir(), dir)
	if err != nil {
		return err
	}

	defer func() { _ = state.Close() }()

	if len(proto.SocketPath()) > 104 { // sun_path limit (104 on darwin, 108 on linux)
		return fmt.Errorf("socket path %s is too long, set PANDO_RUNTIME_DIR to a shorter directory", proto.SocketPath())
	}

	_ = os.Remove(proto.SocketPath()) // a socket left behind by a crash

	ln, err := net.Listen("unix", proto.SocketPath())
	if err != nil {
		return err
	}

	d, err := daemon.New(proto.ConfigDir(), daemon.StateDir(), daemon.DataDir())
	if err != nil {
		_ = ln.Close()
		return err
	}

	go d.WatchUpdates()
	go d.WatchUsage()
	go d.WatchHosts()

	sig := make(chan os.Signal, 1)

	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sig
		d.Close()
	}()

	err = d.Serve(ln)
	d.Close()

	return err
}
