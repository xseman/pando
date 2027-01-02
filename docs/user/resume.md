# Resume

After a daemon restart pando types into each session's shell what resumes its
agent: `claude --resume` with its conversation id (`claude --continue` without
one), `codex resume --last`, `opencode --continue`, `grok --continue`,
`agy --continue`. Others take one line:

```toml
[resume]
aider = ["aider", "--restore-chat-history"]
```

- The line is a shell's: an argument with a space in it needs quotes of its own,
  `"'fix the bug'"`. On Windows no shell reads it, and each stays as it is.
- A conversation still open elsewhere is not opened twice.
- A custom config dir (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GROK_HOME`) comes
  back with it.
- Scrollback is not kept, and what ran in the terminal stops, subagents
  included.
- `pando claude` starts claude as a Claude Code background session, which
  outlives the restart. With `claude_background` (the default) every resumed
  claude comes back that way; new ones start so with
  `claude = ["pando", "claude"]` in `[agents]`.
- By hand: `↺` on a project or worktree in Sessions, or _Resume_ in its menu,
  lists that worktree's claude conversations; `esc` in the list closes the
  session. An agent without such a list continues its last.

![pando closed and its daemon stopped; the next pando continues the same claude conversation](../demo/resume.gif)

## Turns a restart cut off

An agent that was working is back at its prompt, waiting. pando asks which of
them go on:

- **Ticked** are the ones that were in a turn. One that waited for an answer,
  had only a background command running or is at its plan limit is listed, not
  ticked.
- **Continue** tells each, once it is at its prompt, to go on where it stopped
  and to check first what the interrupted command already did.
- **Not now** asks no more until the next restart; _Sessions: Continue
  interrupted…_ in the palette opens the list again. What you type into a session
  takes it off.
- **Without the TUI,** `pando session continue` tells all that were in a turn,
  `pando session continue ID…` the ones you name. `interrupted` in
  `pando session ls` says what each was at.

A claude in the background works through a restart of pando; a reboot cuts it
off too. What ran in a plain shell, such as a server, does not come back.
