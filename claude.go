package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
)

// claudeBackground is `pando claude ARGS`: claude as a background session,
// which Claude Code's own daemon runs, with this terminal attached to it. A
// pando restart then stops only the attach, and the conversation runs on with
// its subagents; pando attaches to it again ([resume_job]). A claude too old
// for --bg, or one refusing it in a workspace its config has not trusted yet,
// runs as it is: in the foreground it asks for that trust.
func claudeBackground(args []string) error {
	bin, err := exec.LookPath("claude")
	if err != nil {
		return err
	}

	out, err := exec.Command(bin, append(backgroundFlags(args), args...)...).CombinedOutput()

	id := backgroundID(out)
	if id == "" {
		if bytes.Contains(out, []byte("unknown option")) || bytes.Contains(out, []byte("Workspace not trusted")) {
			return execv(bin, append([]string{"claude"}, args...))
		}

		_, _ = os.Stderr.Write(out) // what claude said instead of an id

		if err == nil {
			err = errors.New("claude --bg printed no session id")
		}

		return err
	}

	return execv(bin, []string{"claude", "attach", id})
}

// backgroundFlags are the flags that start claude with args in the background.
// Its worker gets the environment of Claude Code's service, which may run
// since before this session, so the variables that make claude draw images and
// lead dictation to the sound server go in as settings, unless args bring
// settings of their own.
func backgroundFlags(args []string) []string {
	flags, env := []string{"--bg"}, map[string]string{}

	for _, name := range []string{"CLAUDE_CODE_FORCE_TERMINAL_IMAGES", "XDG_RUNTIME_DIR"} {
		if value, set := os.LookupEnv(name); set {
			env[name] = value
		}
	}

	own := slices.ContainsFunc(args, func(arg string) bool { return arg == "--settings" || strings.HasPrefix(arg, "--settings=") })
	if len(env) == 0 || own {
		return flags
	}

	settings, _ := json.Marshal(map[string]any{"env": env}) // strings always marshal

	return append(flags, "--settings", string(settings))
}

var (
	ansiSeq = regexp.MustCompile(`\x1b\[[0-9;?]*[\x20-\x2f]*[\x40-\x7e]`) // a CSI sequence: parameters, intermediates, final byte
	// bgStarted is the line `claude --bg` prints first; bgAttach its hint,
	// the fallback should the first line change.
	bgStarted = regexp.MustCompile(`(?m)^backgrounded\s*·\s*([0-9a-f]+)\b`)
	bgAttach  = regexp.MustCompile(`(?m)^\s*claude attach ([0-9a-f]+)\s+open in this terminal`)
)

// backgroundID is the short id `claude --bg` printed for the session it
// started, "" when it printed none. A note about the copy it started of a
// session already running names the original too; the id is the new one's.
func backgroundID(out []byte) string {
	plain := ansiSeq.ReplaceAll(out, nil)

	for _, re := range []*regexp.Regexp{bgStarted, bgAttach} {
		if m := re.FindSubmatch(plain); m != nil {
			return string(m[1])
		}
	}

	return ""
}
