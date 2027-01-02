# Demo recordings

Each GIF in `docs/demo` is its `*.tape` run by
[VHS](https://github.com/charmbracelet/vhs) v2 (`go install
charm.land/vhs/v2@latest`). Also needs `ffmpeg`, `jq`, `gopls`, `claude`.

```text
make demo ─▶ make install          overwrites $(PREFIX)/bin/pando
   └─ every tape at once           with bwrap (Linux); without it, one at a time
        own /tmp, bound from /tmp/pando-rec/<tape>: each has the
        /tmp/pando-demo claude trusts and the GIF shows, and /tmp/pando-state
   after each tape: pando stop
```

- `make demo-lsp` records one tape.
- On a busy machine vhs drops frames and a GIF comes out short: `make demo
  JOBS=3`.
- Private build: `env PATH=$P/bin:$PATH make demo PREFIX=$P`, with `$P`
  outside `/tmp`, because a tape does not see the real one.
- The pictures of the Android app, `phone-*.png`, are of the sessions `hero.tape`
  leaves running: after it `phone.sh` walks the APK of `make android` through them
  on an emulator of 1080x2400 whose image has root (without the Play Store). With
  no emulator on adb they stay as they are.

A tape sources `settings.tape` (the terminal and its palette), then `setup.tape`
(the hidden start), and calls `cfg` for its config; the presets are listed in
`cfg.sh`. `usage/` makes up the plan limits of `usage.tape`.

## Tape rules

- **Palette:** `Set Theme` and `mode` in `cfg.sh` paint terminal and pando:
  change both together.
- **Still:** `hero.tape` writes `hero.png` with `Screenshot`, then `Sleep`. vhs
  grabs the next frame, which already shows the next key, and only a shown one.
- **Scrolling:** by page (`PageDown`); by line it costs a frame per line.
- **Hidden steps** are typed at `TypingSpeed 0ms`, so wait on the screen, never
  on how long a line took to type. Set the speed again before `Show`.
- **Waiting:** before the first key wait on pando's menu button (`/≡/`), after
  it on CLI output or claude's answer; never on the welcome screen or a fixed
  sleep. In quick open wait for the result's row before `Enter`, which does
  nothing on an empty list. `Wait+Screen` matches the whole screen: `^` is its start.
- **Keys** vhs cannot send: `F12`, `ctrl+.`, `ctrl+s`, `ctrl+\`, `ctrl+space`,
  `alt+shift`, `alt+s` (its parser reads the `s` as seconds). Bind the command
  to a ctrl letter (`cfg 26 ctrl+k=editor.saveFile`).
- **Inside a session** only pando's own chords work (T in
  [keybindings.md](../user/keybindings.md)); a ctrl letter a tape binds goes to the agent.
- **Agents** start from the CLI, hidden; `Hide`/`Show` cuts the awaited turn.
  Send the prompt once the session stands in its group: it starts 120 cells wide
  and claude does not rewrap what it wrote.
- **Cleanup:** tapes leave TUIs, daemons and claude jobs behind. Stop those
  whose environment has `PANDO_RUNTIME_DIR=/tmp/pando-state/run`, then delete
  `/tmp/pando-rec`, which holds a copy of claude's login.
