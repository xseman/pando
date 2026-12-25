# Glossary

The words the code and these docs share. How the parts work is in the
[architecture](01_architecture.md).

## Processes

| Term     | Meaning                                                                          |
| -------- | -------------------------------------------------------------------------------- |
| Daemon   | the process that owns every session and all state, one per runtime directory     |
| Client   | what talks to the daemon's socket: the TUI, the CLI, a script                    |
| Instance | a daemon with a socket and `state.json` of its own; `config.toml` is shared      |
| Host     | another machine whose daemon this one follows over ssh                           |

## Work

| Term         | Meaning                                                                         |
| ------------ | ------------------------------------------------------------------------------- |
| Project      | a repository's main worktree, or a plain folder, kept in `state.json`           |
| Workspace    | one worktree of a project, the main one too; the UI says worktree               |
| Session      | a terminal in a workspace; its spec outlives the process and starts it again    |
| Preset       | a named command under `[agents]` that a new session runs                        |
| Harness      | the agent program in a session: claude, codex, …; a plain shell is none         |
| Profile      | the variables that point a harness at one config directory, so at one sign-in   |
| Conversation | the harness's own chat, which resume continues; claude's is known by its id     |
| Job          | a Claude Code background session (`claude --bg`), which outlives pando's daemon |

## Screen

| Term           | Meaning                                                                       |
| -------------- | ----------------------------------------------------------------------------- |
| View           | Sessions, Files, Changes or Search, docked in the left or the right panel     |
| Editor group   | a set of tabs in the main area: sessions, files, diffs, pages                 |
| Page           | a tab with no file behind it: Usage, Machines, Settings                       |
| Terminal panel | the panel under the groups: a workspace's shells and Problems                 |
| Module         | a view or page that Settings can switch off: Files, Changes, Usage, Machines  |
