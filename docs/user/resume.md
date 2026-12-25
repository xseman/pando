# Resume

After a daemon restart pando types into each session's shell what resumes its
agent: `claude --resume` with its conversation id (`claude --continue` without
one), `codex resume --last`, `opencode --continue`, `grok --continue`,
`agy --continue`. Others take one line:

```toml
[resume]
aider = ["aider", "--restore-chat-history"]
```

- A conversation still open elsewhere is not opened twice.
- A custom config dir (`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GROK_HOME`) comes
  back with it.
- Scrollback is not kept, and what ran in the terminal stops, subagents
  included.
- `pando claude` starts claude as a Claude Code background session, which
  outlives the restart. With `claude_background` (the default) every resumed
  claude comes back that way.
- By hand: `↺` on a project or worktree in Sessions, or _Resume_ in its menu,
  lists that worktree's claude conversations; `esc` in the list closes the
  session. An agent without such a list continues its last.

![pando closed and its daemon stopped; the next pando continues the same claude conversation](../demo/resume.gif)
