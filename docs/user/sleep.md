# Sleep

An unused session can stop to free its memory: a claude takes 300–600 MB.

- **By hand:** `z` in Sessions, which asks first when the session is working, or
  `pando session sleep ID`, which does not ask.
- **On its own:** an agent's session sleeps after an hour idle in which nobody
  typed into it, looked at it or saw it change. `sleep_after` sets the minutes;
  `0` turns it off.
- **Stays awake:** a session that is blocked, working, finished but not looked
  at yet (`✓`), or has a background command or a recurring job (`∞`). Also a
  claude with unsent text in its input box, a plain shell, and one running
  something pando would not bring back.
- **Terminal panel:** its shells sleep with the session. One that was used as
  recently, or has a server, an editor or a background job in it, keeps the
  session awake; so does any shell on macOS, where pando cannot see what runs in
  it. Sleep by hand stops a busy shell without asking.
- **Asleep** (`◌`), the session keeps its last screen, and stays asleep over a
  daemon restart.
- **Waking:** open it or type a key into it. The conversation is resumed as
  after a restart. A shell wakes to a new shell; a server or an editor that ran
  in it does not come back.
- **Not installed:** an agent missing from the daemon's `PATH` at a restart
  leaves its session asleep, the conversation kept. Install it, then open the
  session.
- **codex and opencode** continue the latest conversation in the worktree, so
  two sessions of one of them there can swap.
- An agent with nothing in `[resume]`, such as gemini, is not put to sleep.
