# Android

An app for the phone with [Sessions](sessions.md) of a machine and of its
[hosts](machines.md): start a session in a project, move it, put it to sleep or
end it. Open one to read its screen, look at its images, answer its question and
type or dictate into it.

## Let the phone in

The app speaks to the daemon itself, through [Tailscale](https://tailscale.com)
and nothing else: with Tailscale off it talks to no machine, whatever answers to
the name. The phone and the machine, with pando 0.21 or newer, are in one
tailnet, and on the machine something passes port 7337 on to the daemon's socket.

> [!WARNING]
> What reaches that port runs any command as you, and nobody asks it for a
> password. Let in the phone alone; every app on it gets in too.

**On Linux**, with `socat` and no root. Write the phone's name in Tailscale for
`pixel`:

```ini
# ~/.config/systemd/user/pando-phone.service
[Service]
ExecStart=sh -c 'exec socat TCP-LISTEN:7337,bind=$(tailscale ip -4),range=$(tailscale ip -4 pixel)/32,fork,reuseaddr,nodelay,keepalive,keepidle=60,backlog=64 UNIX-CONNECT:%t/pando/pando.sock'
SuccessExitStatus=143
Restart=always
RestartSec=5

[Install]
WantedBy=default.target
```

```sh
systemctl --user enable --now pando-phone   # disable --now shuts the phone out
```

**With Tailscale 1.102 or newer** and root. This lets in every device the
tailnet's policy does, so it is for a tailnet of your own devices. The socket's
path is the runtime one in [settings](settings.md):

```sh
sudo tailscale serve --bg --tcp=7337 unix:$XDG_RUNTIME_DIR/pando/pando.sock
```

## The app

It is not on Google Play yet. Open `pando-android.apk` of the
[latest release](https://github.com/xseman/pando/releases/latest) on the phone,
and a newer one over it to update.

`make android` builds it from source, with a JDK, 21 or newer, and the Android
SDK, and names the APK to install:
`adb install android/build/outputs/apk/release/pando-release.apk`. Its key is
your machine's own, so switching between the two takes an uninstall.

The app asks for the name of a machine once, as the phone's Tailscale tells other
apps of none. A tap on that name lists the machines that let the phone in, of
those this one knows: its [hosts](machines.md) and the rest of the tailnet.

- **The list** has the tree, the marks, the words and the tints of Sessions, and
  the plain shells too. A tap opens a session and folds a project: what is folded
  on the PC starts folded, and what you fold here stays on the phone. The button
  at the bottom opens the session that waits for you the longest.
- **Search** over the list leaves the rows with every word in them or in what they
  hang under, whatever is folded, as `/` does in Sessions: a project brings all it
  has. The keyboard's `→` opens the first session found.
- **`+`** starts a session in that project: an agent or a terminal. It asks for the
  worktree first, where there is more than one, and can make a new one. An agent
  starts in its active [profile](profiles.md), named at the end of its row; a tap
  on that name has them all, with what is used of their limits.
- **Hold a finger on a row** for what else there is: rename a session, flag it,
  put it to sleep, wake it, move it to another profile or machine, kill it; pin a
  project, move it up and down, close it. A worktree has its menu on a tap too:
  start or resume a session there, or delete it.
- **Typing** goes straight into the session: a tap on its screen opens the
  keyboard, which corrects, predicts and dictates there as in any other app. To
  edit what is there, move along it with the arrows, which go on while you hold
  them, or with a finger over the space bar; claude and codex take a tap where the
  cursor is to go.
- **The keys** a phone's keyboard lacks are over it, and `1` to `5` while an agent
  asks. `ctrl` is held for the next key, and with `⏎` it makes a new line in a
  message to an agent.
- **Size:** a session you only read keeps its size, made small enough for the
  phone. The tap that opens the keyboard gives it the phone's, and a PC that shows
  it sees it as narrow until you leave it or tap the phone in the top bar.
  Somebody who works in it at the PC takes it back.
- **Scroll** goes back in a shell's history, with a button to its end, and
  scrolls claude or vim as the wheel does.
- **Images** an agent shows [in its session](terminal.md#images) show here too. A
  tap opens one over the whole phone, where two fingers or a double tap zoom it
  and a tap closes it. An agent that started while no client drew images sends
  none until it is restarted.
- **Copy:** hold a finger on a word, and the screen stands still until you are
  done. **Paste** is in the menu. A tap on a web address opens it.
- **Not there yet:** a notification when a session waits for you, adding a
  project, and Files, Changes and the search in files.
