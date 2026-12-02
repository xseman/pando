<h1 align="center">
    🌳 pando
</h1>

<p align="center">
    <b>A terminal workspace for AI agent sessions.</b><br>
    Run Claude, Codex or any shell across several projects and git worktrees at once,<br>
    and review what they changed with VS Code's diffs, all in one TUI.
</p>

<p align="center">
    <a href="https://github.com/xseman/pando/releases/latest"><img src="https://img.shields.io/github/v/release/xseman/pando?style=flat&amp;label=release" alt="Latest release" height="20"></a>
    <a href="https://github.com/xseman/pando/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/xseman/pando/ci.yml?branch=master&amp;style=flat&amp;label=ci" alt="CI status" height="20"></a>
    <a href="#install"><img src="https://img.shields.io/badge/Linux%20%C2%B7%20macOS-555555?style=flat" alt="Runs on Linux and macOS" height="20"></a>
    <a href="LICENSE"><img src="https://img.shields.io/github/license/xseman/pando?style=flat" alt="Apache 2.0 license" height="20"></a>
</p>

<p align="center">
    <a href="#install">Install</a> · <a href="#quick-start">Quick start</a> · <a href="docs/usage.md">Usage</a> ·
    <a href="docs/09-keys.md">Keys</a> · <a href="#docs">Docs</a>
</p>

<p align="center">
    <img src="docs/demo/hero.png" alt="pando with Explorer on the left and Sessions on the right, two projects and their claude sessions in it, one working, one waiting for a yes, one done; between them two editor groups side by side, store.go and the claude session that just changed it">
</p>

---

## Why pando

I wanted to run several coding agents at once, each on its own branch, and
review what they changed without leaving the terminal. pando takes one idea
from each of three tools:

- **[Zed](https://zed.dev)**: its agent panel runs agent sessions beside the
  code; pando runs them side by side over many projects, each in a git worktree.
- **[herdr](https://github.com/herdrdev/herdr)**: a terminal multiplexer
  for coding agents; pando borrows its design, not its code: a daemon that
  holds the sessions and a socket API that drives them.
- **[VS Code](https://code.visualstudio.com)**: Source Control, its diffs and
  an editor, right next to the session.

Named after [Pando](https://en.wikipedia.org/wiki/Pando_%28tree%29), the aspen
colony with thousands of trunks on one root: many sessions, one daemon.

Every GIF below is pando itself, recorded by `make demo`.

## Agents in worktrees

Projects → worktrees → sessions, one agent per branch. Sessions shows each
one's state as it changes: working, waiting for a yes, done. Subagents and
recurring jobs list under their session; an unused one sleeps until opened.
[More](docs/usage.md#sessions)

<p align="center"><img src="docs/demo/tui.gif" alt="three claude sessions, each in a worktree of its own, come to life; one finishes (✓), one waits for a yes (×, pulsing), and the finished one's diff is reviewed and committed without leaving pando" width="820"></p>

## Pick up where you left off

`q` closes the TUI and leaves every agent running. Stop the daemon, start pando
again: every session comes back and its agent continues the same conversation.
[More](docs/usage.md#resume)

<p align="center"><img src="docs/demo/resume.gif" alt="a claude conversation, pando closed and its daemon stopped; the next pando brings the session back and claude continues the same conversation" width="820"></p>

## Review and commit in place

VS Code's Source Control beside the session: diffs inline or side by side with
word-level highlights, line-level staging, AI commit messages, GitLens-style
history, merge conflicts with VS Code's accept actions.
[More](docs/usage.md#review-and-commit)

<p align="center"><img src="docs/demo/diff.gif" alt="a diff inline and side by side, staging part of it, then a conflicting merge continued with git's message" width="820"></p>

## GitHub without the browser

Pull requests with their checks, issues and notifications through `gh`. A pull
request opens as its rendered description or a diff, or checks out in a
worktree of its own. [More](docs/usage.md#github)

<p align="center"><img src="docs/demo/github.gif" alt="pull requests with their checks, one opened as its rendered description and as a diff, then checked out in a worktree of its own" width="820"></p>

## An editor, not a pager

Find & replace, format on save, folding, git blame, drafts that survive a
restart, and any language server you configure. [More](docs/usage.md#editor)

<table>
    <tr>
        <td><strong>Language servers</strong><br><img src="docs/demo/lsp.gif" alt="the references peek, a code action, rename and completion, answered by gopls"></td>
        <td><strong>Untitled buffers</strong><br><img src="docs/demo/edit.gif" alt="a sloppy Go file typed into an untitled buffer, saved with path completion, and tidied by gofmt on the way to disk"></td>
    </tr>
    <tr>
        <td><strong>Vim mode · <code>vim_mode = true</code></strong><br><img src="docs/demo/vim.gif" alt="a method yanked in V-LINE, put above itself, and changed into another one in INSERT"></td>
        <td><strong>Markdown</strong><br><img src="docs/demo/markdown.gif" alt="a README as source, rendered in place, then both side by side scrolling together"></td>
    </tr>
</table>

## Tables in a grid

SQLite, Postgres, MariaDB and MySQL: filter, sort, edit, then submit the
pending SQL in one transaction. [More](docs/usage.md#databases)

<p align="center"><img src="docs/demo/databases.gif" alt="a SQLite table sorted, filtered and edited in a grid, the pending SQL submitted in one transaction, then sqlite3 in the terminal and the form that adds a server" width="820"></p>

## Never hit a limit blind

Plan limits of every claude and codex sign-in, a meter per limit window. Near a
limit pando offers the profile with the most room. [More](docs/usage.md#usage)

<p align="center"><img src="docs/demo/usage.gif" alt="the Usage tab with claude's default and work profiles and codex, a section per limit window; the default near its weekly limit, work made the profile new sessions start with, each window sorted by use, then the profile picker with each one's room" width="820"></p>

## Laid out like VS Code

Editor groups, a bottom panel, draggable views, VS Code's themes and
remappable keys. [More](docs/usage.md#the-screen)

<table>
    <tr>
        <td><strong>Editor groups</strong><br><img src="docs/demo/groups.gif" alt="store.go split off into an editor group on the right, maximized and restored, then a shell session moved into a group under it, beside main.go"></td>
        <td><strong>Quick open · <code>ctrl+p</code></strong><br><img src="docs/demo/quickopen.gif" alt="quick open listing changed files, then files and lines for a word, the lines under their files on the Text tab, the Sessions tree and the commands"></td>
    </tr>
</table>

## Everything else

|                    |                                                                                     |
| ------------------ | ----------------------------------------------------------------------------------- |
| **Explorer**       | the worktree's files with git decorations                                           |
| **Search**         | workspace search & replace through `rg`                                             |
| **Revisions**      | a file's history stepped through as diffs                                           |
| **Customizations** | an agent's skills, instructions, hooks, MCP servers and plugins in this worktree    |
| **Saved prompts**  | `alt+i` picks one from `~/.config/pando/prompts/`                                   |
| **CLI and API**    | JSON over a unix socket; `pando skill` prints the guide an agent reads first        |
| **Instances**      | `pando --instance work` runs a separate pando                                       |
| **Self-update**    | verified against the release's checksums, on Linux and macOS                        |

## How it works

```text
pando (TUI) ──┐
pando (CLI) ──┼── unix socket, JSON ──▶ daemon ──▶ sessions (PTY) in worktrees
agents      ──┘
```

One daemon owns the sessions; the TUI and the CLI are its clients, so closing
the TUI leaves every agent running, and every attached TUI follows a change
made anywhere.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/xseman/pando/master/install.sh | sh
```

Linux and macOS. The script verifies the binary against `CHECKSUMS.txt` and
installs it to `~/.local/bin` (`PANDO_VERSION` pins a release,
`PANDO_INSTALL_DIR` moves it). From source: `make install` (Go 1.26).

Needs git, and the agents you run in sessions (`claude`, `codex`, `gemini`,
`agy`, `grok`, `opencode`) or a shell. Optional, each for one feature:

| Tool                                            | For             |
| ----------------------------------------------- | --------------- |
| `gh`                                            | GitHub          |
| `rg`                                            | search          |
| `sqlite3` (3.37+), `psql`, `mariadb` or `mysql` | databases       |
| `gopls` or another language server              | the editor      |
| `claude`, `codex`, `gemini` or `opencode`       | commit messages |
| a Nerd Font; _Symbols Nerd Font Mono_ is enough | icons           |

## Quick start

```sh
pando ~/code/app   # add a project and open it; plain `pando` reopens the last
pando main.go:42:5 # the project holding main.go, the file open at line 42
```

| Key      | Does                                                           |
| -------- | -------------------------------------------------------------- |
| `3`      | Sessions: your projects, worktrees and sessions                |
| `w`      | a new worktree for the selected project                        |
| `n`      | a new session in the worktree: an installed agent or a shell   |
| `ctrl+]` | move focus out of the session; inside it every key goes to it  |
| `2`      | Source Control for the session's worktree: review and commit   |
| `?`      | every key of every view                                        |
| `q`      | close pando, asking first; the sessions keep running           |

`pando` again brings the TUI back where it was. `pando stop` stops the daemon
and every session in it; the next `pando` starts them again.

## Docs

| Doc                                      | For                                                  |
| ---------------------------------------- | ---------------------------------------------------- |
| [Usage](docs/usage.md)                   | the user guide: sessions, review, editor, CLI, files |
| [Settings](docs/06-config.md)            | `config.toml`, every setting, colors, keys           |
| [Keys](docs/09-keys.md)                  | every key, per view and in a file                    |
| [Agent guide](skills/pando/SKILL.md)     | driving pando from an agent; `pando skill` prints it |
| [Architecture](docs/01-architecture.md)  | daemon, socket protocol, sessions, packages          |

Contributors: [UI layout](docs/02-ui-layout.md) ·
[views](docs/03-views.md) · [preview](docs/04-preview.md) ·
[git](docs/05-git.md) · [testing](docs/07-testing.md) ·
[release](docs/08-release.md).

## Development

`make build` builds `./pando`, `make test` and `make lint` check it as CI
does; [AGENTS.md](AGENTS.md) and the contributor docs above describe the code.

## Related

Other readers of the same agent files, worth a look when an agent changes its
format:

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
