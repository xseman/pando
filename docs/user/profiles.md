# Agent profiles

An agent with several configs, its profiles, starts with the active one, or with
the one you pick in the menu beside it, which shows how much of each plan is used
([Usage](usage.md)). They are _default_, the
`[profiles]` in `config.toml`, and every config pando finds.

```toml
[profiles.claude]
work = ["CLAUDE_CONFIG_DIR=~/.claude-work"]
```

pando finds a config by its account file, signed in to an account no other
profile has:

| Agent   | Variable            | Account file in that directory |
| ------- | ------------------- | ------------------------------ |
| claude  | `CLAUDE_CONFIG_DIR` | `.claude.json`                 |
| codex   | `CODEX_HOME`        | `auth.json`                    |
| grok    | `GROK_HOME`         | `auth.json`                    |
| copilot | `COPILOT_HOME`      | `config.json`                  |
| gemini  | `GEMINI_CLI_HOME`   | `.gemini/google_accounts.json` |

- **Under the home directory** it looks up to three deep (gemini's two), but
  not in dependencies, caches and your own folders (`Documents`, `Downloads`,
  `go`, …). Name a config kept elsewhere in `[profiles]`.
- **On Linux** it also finds one that a running program has in the variable,
  unless it is under the temporary directory.
- The agent must be installed and have a preset in `[agents]`, which copilot
  has only once you add it.

## Names and the active profile

- **Name:** the one `[profiles]` gives it, else its directory without the
  agent's name: `~/.claude-work` is _work_, or _.claude-work_ when a profile
  already goes by _work_.
- **Not listed:** a profile that does not set its agent's config directory, as
  it runs on the default's sign-in.
- **Active:** a new session starts with it when you choose the agent itself, `pando session new` starts an
  agent with it, and the bottom row shows its limits.
- **In Sessions** a claude session's row names its profile when that is not the
  default, the session is awake and there is room; its tooltip always does.
  Other agents' rows do not say theirs.

## Near a limit

Once the active profile has used `profile_switch_at` percent of a limit (95),
pando looks for the one with the most room. `profile_switch` says what then:
`notify` offers it in the bottom row, `auto` makes it the active one, `off`
does neither.

Sessions already running stay on their profile. Under `auto` a profile over the
limit that you pick by hand stands until the limits are next asked for: opening
Usage, `r`, the 15-minute check, or a change of either setting.

## Move a session to another profile

_Move to Profile ›_ in a session's menu, or a click on the profile in its row,
moves a running claude session. `●` marks the one it runs in. The agent ends and continues the same conversation under the other profile, whose
settings, skills and MCP servers it loads from then on.

- The transcript stays where it was written, linked into the other profile's
  `projects/`.
- A profile that has not seen the worktree asks once whether to trust it.
- A profile signed in to another organization cannot reuse the conversation's
  earlier thinking: claude says so, and its next answers are slower and use
  more tokens.

_Move Sessions to Profile…_ in a project's menu, or `⇆` on its row under the
pointer, moves every claude session awake in it, worktrees included. One that
is working stops its turn: the menu's title says how many are. Sessions asleep
stay on their profile, and so does the one new sessions start with. A project on
several machines has it on each machine's row.

A host's session moves to the profiles its own machine has, with their limits as
that machine last measured them. With the `usage` setting off there from the
start, pando knows none and the menu does not offer the move.

`pando session profile ID NAME [--send TEXT]` does the same from a script, and
submits TEXT once the agent is back at its prompt. That is how an agent moves
itself and goes on with its work.
