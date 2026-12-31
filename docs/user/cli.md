# Command line

Every command talks to the daemon and prints JSON, except `session read` (text)
and `project ls` (paths); `pando help` lists them.

```sh
wt=$(pando ws new feat-x --project . | jq -r .path)  # a new worktree
pando session new --agent claude --ws "$wt" --name fix --wait
pando session send fix 'fix the failing test' --wait
pando session wait fix --until blocked --timeout 60000
pando session read fix --lines 120
pando call METHOD '{"json":"params"}'                # raw API
```

- `pando FILE:LINE:COL` opens the project holding FILE with the file at that
  place. `pando open FILE:LINE:COL` shows it in the TUIs already open.
- `--wait` blocks until the session is idle, blocked or exited, so nothing
  polls.
- The API covers sessions, workspaces, projects and settings; diffs and commits
  are git's.
- An agent inside a session can drive pando too: `pando skill` prints
  [the agent guide](../../skills/pando/SKILL.md).
- Whoever can open the daemon's socket acts as you: it runs commands, reads and
  deletes files. Do not hand it, or its runtime directory, to a sandboxed agent.
- Inside a session, or a pando terminal's shell, `pando` and `pando DIR` refuse
  to open a second TUI; `pando FILE[:LINE]` opens the file in the first.

## Instances

`pando --instance work` opens a separate pando: a daemon, projects and
sessions of its own, the same `config.toml` and data directory. The first
start creates it; the bottom row names it.

```sh
pando --instance work session ls     # any command, in instance work
pando instance ls                    # every instance, running or stopped
pando --instance work stop
```

- A session's own `pando` commands reach the instance it runs in;
  `--instance default` reaches the default one.
- `PANDO_INSTANCE=work` does what `--instance work` does, except inside a
  session, whose `PANDO_RUNTIME_DIR` wins.
- To forget an instance, stop it and remove `~/.config/pando/instances/work`.
