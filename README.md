<h1 align="center">
    🌳 pando
</h1>

<p align="center">
    <b>A terminal workspace for AI agent sessions.</b><br>
    Run Claude, Codex or any shell across several projects and git worktrees at once,<br>
    and review what they changed with VS Code's diffs, all in one TUI.
</p>

<p align="center">
    <a href="#install">Install</a> · <a href="#quick-start">Quick start</a> · <a href="docs/user/README.md">User guide</a> ·
    <a href="docs/user/android.md">Android</a> · <a href="docs/user/keybindings.md">Keys</a> · <a href="docs/README.md">Docs</a>
</p>

<p align="center">
    <img src="docs/demo/hero.png" width="77.5%" alt="pando: Files on the left, the claude session that just added a method in the middle, Sessions on the right with three projects, two sessions running, one waiting for a yes and one done">
    <img src="docs/demo/phone-sessions.png" width="21.5%" alt="the same sessions in pando's app on a phone">
</p>

---

## Why pando

I wanted to run several coding agents at once, each on its own branch, and
review what they changed without leaving the terminal. pando takes one idea
from each of three tools:

- **[Zed](https://zed.dev)**: agent sessions beside the code; pando runs them
  side by side over many projects, each in a git worktree.
- **[herdr](https://github.com/herdrdev/herdr)**, a terminal multiplexer for
  coding agents: a daemon that holds the sessions and a socket API that drives
  them. pando borrows the design, not the code.
- **[VS Code](https://code.visualstudio.com)**: Source Control, its diffs and
  an editor, right next to the session.

Named after [Pando](https://en.wikipedia.org/wiki/Pando_%28tree%29), the aspen
colony with thousands of trunks on one root: many sessions, one daemon.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/xseman/pando/master/install.sh | sh
```

Linux and macOS. The script verifies the binary against `CHECKSUMS.txt` and
installs it to `~/.local/bin` (`PANDO_VERSION` pins a release,
`PANDO_INSTALL_DIR` moves it). From source: `make install` (Go 1.26).

Needs git, and the agents you run in sessions (`claude`, `codex`, `gemini`,
`agy`, `grok`, `opencode`) or a shell. Optional, each for one feature:

| Tool                               | For        |
| ---------------------------------- | ---------- |
| `rg`                               | search     |
| `gopls` or another language server | the editor |
| `ffmpeg`                           | video      |

## Quick start

```sh
pando ~/code/app   # add a project and open it; plain `pando` reopens the last
pando main.go:42:5 # the project holding main.go, the file open at line 42
```

`pando` again brings the TUI back where it was. `pando stop` stops the daemon
and every session; the next `pando` starts them again.

## How it connects

```text
  phone                this machine                   another machine

┌───────┐          ┌───────┐    ┌───────┐                ┌───────┐
│  app  │          │  TUI  │    │  CLI  │                │  TUI  │
└───┬───┘          └───┬───┘    └───┬───┘                └───┬───┘
    │                  ▼            ▼                        ▼
    │              ┌────────────────────┐                ┌────────┐
    └─ Tailscale ─>│       daemon       ├───── ssh ─────>│ daemon │
                   └───┬────────────┬───┘                └───┬────┘
                       ▼            ▼                        ▼
                   ┌────────┐   ┌───────┐                ┌───────┐
                   │ claude │   │ shell │                │ codex │
                   └────────┘   └───────┘                └───────┘
```

What you type goes down to the agent. Its screen, and whether it waits for you,
come back up to every client at once. The [phone](docs/user/android.md) talks to
one machine, which passes on [those it follows](docs/user/machines.md) over ssh.

## Features

Every picture below is pando itself, recorded by `make demo`.

<table>
<tr>
<td width="50%" valign="middle">

### Agents in worktrees

Projects hold worktrees, worktrees hold sessions: one agent per branch. Sessions shows each one's state: working, waiting for a yes, done. Subagents and recurring jobs list under their session; an unused session sleeps until opened.

Machines you reach over ssh, found on Tailscale or in `~/.ssh/config`, list their sessions too. Start a session on any of them, or move one there with its changes and its claude conversation.

[Docs →](docs/user/sessions.md) · [Other machines →](docs/user/machines.md)

</td>
<td width="50%">
    <img src="docs/demo/tui.gif" alt="three claude sessions in worktrees of their own: one finishes, one waits for a yes, and a note on a diff goes back to its agent" width="100%">
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Pick up where you left off

`q` closes the TUI and leaves every agent running. Even after the daemon stops, the next `pando` brings every session back and its agent continues the same conversation.

[Docs →](docs/user/resume.md)

</td>
<td width="50%">
    <img src="docs/demo/resume.gif" alt="pando closed and its daemon stopped; the next pando continues the same claude conversation" width="100%">
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Review and commit in place

The changes of the session's worktree, VS Code's way: diffs inline or side by side with word-level highlights, staging by line, a file's history, accept actions on merge conflicts. Write notes on lines and send them to the agent.

[Docs →](docs/user/review.md)

</td>
<td width="50%">
    <img src="docs/demo/diff.gif" alt="a diff inline and side by side, a line reverted, the rest committed, then a merge conflict resolved" width="100%">
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Language servers

An editor, not a pager: references, code actions, rename and completion from any language server you configure. Find &amp; replace, format on save, folding, and drafts that survive a restart.

[Docs →](docs/user/language-servers.md)

</td>
<td width="50%">
    <img src="docs/demo/lsp.gif" alt="the references peek, a code action, rename and completion, answered by gopls" width="100%">
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Markdown

A README as source, rendered in place, or both side by side scrolling together.

[Docs →](docs/user/editor.md)

</td>
<td width="50%">
    <img src="docs/demo/markdown.gif" alt="a README as source, rendered in place, then both side by side" width="100%">
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Never hit a limit blind

Plan limits of every claude, codex, agy, copilot and grok sign-in, a meter per limit window. Near a limit pando offers the profile with the most room.

[Docs →](docs/user/usage.md)

</td>
<td width="50%">
    <img src="docs/demo/usage.gif" alt="Usage with claude's two profiles and codex, then the profile menu with each one's room" width="100%">
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Editor groups

Sessions and files side by side in editor groups, shells in a panel under them. Everything has a key, and every key can be remapped.

[Docs →](docs/user/screen.md#editor-groups)

</td>
<td width="50%">
    <img src="docs/demo/groups.gif" alt="a file split off into an editor group on the right, maximized and restored, then the Terminal panel under them" width="100%">
</td>
</tr>
<tr>
<td width="50%" valign="middle">

### Quick open

`ctrl+p` finds changed files, files and lines for a word, the Sessions tree and every command.

[Docs →](docs/user/editor.md)

</td>
<td width="50%">
    <img src="docs/demo/quickopen.gif" alt="quick open listing files, lines for a word, the Sessions tree and the commands" width="100%">
</td>
</tr>
</table>

### On your phone

The same sessions in an Android app, which reaches your machine over Tailscale. `make android` builds it.

[Docs →](docs/user/android.md)

<table>
<tr>
<td width="25%" valign="top">
    <img src="docs/demo/phone-new.png" alt="a new session in a worktree: claude in one of two profiles, codex, gemini, opencode or a terminal" width="100%"><br>
    <b>Start</b> an agent or a terminal in any project or worktree.
</td>
<td width="25%" valign="top">
    <img src="docs/demo/phone-type.png" alt="a claude session fitted to the phone, its next prompt being typed on the phone's keyboard" width="100%"><br>
    <b>Type</b> or dictate straight into the session.
</td>
<td width="25%" valign="top">
    <img src="docs/demo/phone-image.png" alt="a claude session showing the picture of a menu it read, and the table it made of it" width="100%"><br>
    <b>See</b> the images an agent shows; a tap opens one full screen.
</td>
<td width="25%" valign="top">
    <img src="docs/demo/phone-answer.png" alt="claude asking whether it may run a command, with the keys 1 to 5 under it" width="100%"><br>
    <b>Answer</b> with one key when an agent asks.
</td>
</tr>
</table>

## Docs

- [User guide](docs/user/README.md)
- [Settings](docs/user/settings.md)
- [Keys](docs/user/keybindings.md)
- [Command line](docs/user/cli.md)
- [Agent guide](skills/pando/SKILL.md), which `pando skill` prints
- [Architecture](docs/internals/01_architecture.md)

[All docs](docs/README.md) has the full list.

## Related

Other readers of the same agent files, for when an agent changes its format:

- [microsoft/copilot-sdk](https://github.com/microsoft/copilot-sdk): copilot's session events
- [xai-org/grok-build](https://github.com/xai-org/grok-build): grok's own source
- [nwverse/persona](https://github.com/nwverse/persona): claude's background tasks and loops
- [agent-ecosystem/agentminutes](https://github.com/agent-ecosystem/agentminutes),
  [kenn-io/agentsview](https://github.com/kenn-io/agentsview),
  [nihen/ah](https://github.com/nihen/ah),
  [codealong/codealong](https://github.com/codealong/codealong),
  [jazzyalex/agent-sessions](https://github.com/jazzyalex/agent-sessions),
  [majiayu000/agent-sessions](https://github.com/majiayu000/agent-sessions):
  session logs of many agents
- [three-feathers/agent-durbar](https://github.com/three-feathers/agent-durbar),
  [Arithmomaniac/copilot-session-tools](https://github.com/Arithmomaniac/copilot-session-tools):
  copilot's schedules
- [asheshgoplani/agent-deck](https://github.com/asheshgoplani/agent-deck): a session manager TUI
- [steipete/CodexBar](https://github.com/steipete/CodexBar),
  [ccusage/ccusage](https://github.com/ccusage/ccusage),
  [omacom/omarchy](https://github.com/omacom/omarchy): plan limits and token use

---

<p align="center">
    Found a bug or have an idea? <a href="https://github.com/xseman/pando/issues">Open an issue</a>.
</p>
