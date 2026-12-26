# Usage and limits

The Usage tab of the side panel, or a click on the limits in the bottom row,
shows the plan limits of every sign-in; drag the tab into the editor area for
[more room](screen.md#panels). It needs `usage` on and `claude`, `codex`,
`agy`, `copilot` or `grok` installed.

![Usage with claude's two profiles and codex, then the profile picker with each one's room](../demo/usage.gif)

- **A line per limit window**, such as claude's `5h` and `7d`: how much is used
  and when it resets, yellow from 75% and red from 90%.
- **`┃` on a meter** is one model's own allowance; the line's tooltip names it.
- **Numbers not current:** the last ones stay, with why and how old they are.
  With none known it says why (`paused`, `signed out`).

| Key      | Does                                                                |
| -------- | ------------------------------------------------------------------- |
| `⏎`      | new sessions of that agent start with this profile (_active_)       |
| `alt+↑↓` | move the profile among its provider's; with `shift` the whole group |
| `a`      | `profile_switch`: `auto`, or from it back to `notify`               |
| `r`      | ask again; the daemon asks every 15 minutes on its own              |

## Where the limits come from

pando asks each agent's own service with the sign-in the agent keeps
([01_architecture.md](../internals/01_architecture.md#usage)).

- **Lapsed:** pando never renews a sign-in. One that lapsed shows its last
  limits as _paused_ until its agent runs again. codex renews its own.
- **copilot** is asked with a GitHub token from the environment (`GH_TOKEN`) or
  `gh`'s sign-in, so every copilot
  config shows gh's account. Its own is in the keyring, where pando does not
  look.
- **macOS:** Claude Code and agy keep their sign-ins in the Keychain, where
  pando does not look. They read _signed out_ there.
