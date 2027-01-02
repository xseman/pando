# pando user guide

## How pando works

A background process, the daemon, holds the sessions; the screen you see is one
of its clients. Closing pando leaves the sessions running, `pando stop` stops
them, and the next `pando` [resumes](resume.md) them.

- **Project:** a repository you added.
- **Worktree:** a checkout of a project on a branch of its own, so agents work
  side by side without touching each other's files.
- **Session:** an agent or a shell running in a worktree. A project has as many
  as you start.
- **Profile:** one config of an agent, with its own sign-in and plan limits.
- **Host:** another machine whose projects and sessions list among yours.

pando runs the agents you have installed and signed in to, or just a shell;
worktrees and diffs need git. [Install](../../README.md#install) and
[Quick start](../../README.md#quick-start) are in the README.

## Pages

### Every day

- [Projects and worktrees](projects.md): the Sessions tree, its order, starting
  a session.
- [The screen](screen.md): getting around, editor groups, panels.
- [Sessions](sessions.md): what each state means, tabs, names, subagents and
  recurring jobs.
- [Terminal](terminal.md): copy, find, links and images.
- [Resume](resume.md): what comes back after a restart.
- [Sleep](sleep.md): how an unused session frees its memory.

### Review and edit

- [Review and commit](review.md): staging, reading a diff, history, notes to the
  agent.
- [Editor](editor.md): quick open, drafts, Markdown, changes in the gutter.
- [Language servers](language-servers.md): definitions, references, rename,
  errors and warnings.

### Accounts and machines

- [Agent profiles](profiles.md): several sign-ins of one agent, and moving a
  session between them.
- [Usage and limits](usage.md): the plan limits of every sign-in.
- [Other machines](machines.md): sessions and files over ssh, moving a session.
- [Android](android.md): the sessions on your phone, over Tailscale.

### Reference

- [Settings](settings.md): files, every setting, colors, updates and icons.
- [Keyboard shortcuts](keybindings.md): every key, per view and in a file.
- [Command line](cli.md): the CLI, scripting, separate instances.
