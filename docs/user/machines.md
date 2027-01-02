# Other machines

pando follows the pando of other machines, its hosts, over ssh. Add one with
`pando host add box`, or in the Machines tab. Each needs:

- pando on its `PATH` or in `~/.local/bin`
- ssh that asks nothing: a key, a known host key
- with systemd there, `loginctl enable-linger`; without it, its pando would
  stop with the last ssh session

Sessions lists a project you have on several machines once: under it the
sessions of this machine, then a dashed line to each host, `pando │ beast`,
with the sessions there, its lines in the host's color. A host folds on its
own. The same project is one with the same `origin`, or at the same place under
the home directory when one of them has none. A host's other projects list among
this machine's, the host's name after theirs. A host says `offline` while it is
not reached.

Rest the mouse on a host's name, underlined under it, and a card by it says how
busy the machine is, or why it is not reached. _Machine details_ on it opens the
host in the [Machines tab](#the-machines-tab), _Add project…_ lists another of
its folders. For a host with an older pando that is _Update to …_ with the
version it gets, for one out of reach _Reconnect_. _Host card_ in
[Settings](settings.md) picks what it shows of CPU, GPU, memory and disk; with
_Machine load_ off it is the name over the buttons, with _Card on hover_ off it
does not come up.

## The Machines tab

Machines in the side panel is a table of your machines, this one first; drag the
tab into the editor area for [more room](screen.md#panels):

- **How busy each is:** its processor, GPU, memory and disk, measured every 5
  seconds while the table is on screen. A meter turns yellow from 75% and red from
  90%. A machine whose pando is older than this one says so instead: update it, or
  on this machine run `pando stop`.
- **Its GPU** is the busiest one it has: NVIDIA's where `nvidia-smi` is, AMD's on
  Linux, any on a Mac. `–` is none that pando can read, or an older pando there.
- **Its sessions:** how many wait for you (`×`), work (`⠴`), idle (`○`) and sleep
  (`◌`). One out of reach says why.

Under the table are the projects of the machine selected, those with a session
awake first; _N more projects_ opens the rest. `⏎` on a machine goes to its
projects, `⏎` on a project opens it and `n` starts a session in it. `←` and `→`
go from machine to machine; `m` or a right click opens a machine's menu.

- **Add** (`a`) lists the machines Tailscale and `~/.ssh/config` know, or takes
  `user@host`. Where pando is missing, _Install and add_ copies this one to
  `~/.local/bin`. Another system gets this release from `install.sh` (Linux and
  macOS); a build of your own installs nothing there.
- **Update** (`u`): a machine with an older pando has `↑` after its name, and
  _Update pando on N machines…_ under the table does them all. The pando there
  becomes this one, or on another system the newest release. It restarts, its
  sessions with it. One too old to follow needs this first.
- **From a shell:** `pando host ls`, `find`, `load`, `add`, `rm`, `reconnect` and
  `update`. In a terminal, `add` and `update` with no name ask which.

## Start a session on another machine

A new session's menu ends with a menu per other machine. The session starts in the
same worktree there, else in the project's checkout there: one with the same
`origin`, wherever it is, or one made at the same place under the home
directory from this one's history. pando finds or makes such a checkout only
between this machine and a host. One it does not find you add with _Add
project…_ in the host's menu in the Machines tab.

Text you type there shows at once, before the host has it, and is put right
should the program make something else of it. The first character of a prompt,
`⏎`, menus and a program without the terminal's cursor wait for the host.

## Dictate on a host

An agent on a host records that machine's microphone. To be heard from here,
pick _Share microphone…_ in the host's menu in the Machines tab. While the host
is connected, its default input is then this machine's microphone, and
dictation such as Claude Code's `/voice` works in a session there as it does
here.

- **Off by default**, and set for each host: what it gets is this machine's sound
  server. Any program of yours there, an agent that asks for no permission
  included, can record you and what plays here. The microphone is on only while
  something there records.
- **Both machines** need Linux with PipeWire, the host also `pactl` and
  PipeWire's ALSA plugin (`pipewire-alsa`).
- **Claude Code** needs `/voice` on in its profile there. One that runs since
  before the pando there could do this does not hear you yet: put its session to
  sleep (`z`) and open it again.
- **When it stops**, as after a restart of either sound server, pando shares it
  again within some 10 seconds. The bottom row says why when it cannot.
- With two machines sharing theirs with one host, it hears the one connected last.

## Files on a host

- Files lists a host's worktree; its files open, edit and save as files here
  do. New file, New folder, Rename and Delete work there too. What changes there
  shows within two seconds.
- Files dropped from the desktop on Files are copied into the selected folder,
  here or on the host. Over `upload_limit` (10 MB) a drop to a host asks first.
  The bottom row shows the copy on its way; a click there cancels it.
- A file dropped into a host's session is copied to
  `~/.cache/pando/drop/<id>/` there, and that path is pasted.
- An image there (PNG, JPEG, GIF) is drawn [as one here](terminal.md#images),
  read over ssh into memory, with no copy saved. A video is not played, its card
  says so, and an animated PNG shows its first picture.
- A host's pando older than this one has none of it: use _Update pando_ on
  Machines.
- **Not there yet:** Changes does not show a host's files, ctrl+click on a path
  in its session opens nothing, Save as writes under this machine's home, and
  Edit in $EDITOR and Open with default app stay off.

## Move or copy a session

- **_Move to machine › box_** in a session's menu takes it there. The session here ends;
  its worktree stays.
- **_Copy to machine › box_** leaves it running and starts a copy there on a branch of its
  own, `feat-box`, with a fork of the conversation.
- **Back:** a host's session has _This machine_ in both.
- **From a shell:** `pando session host ID box [--copy]`, with `local` for this
  machine. `--check` prints what the move would meet.

The branch goes along, with staged and unstaged changes, untracked files and
the claude conversation. Ignored files (`.env`, `node_modules`) stay here.
Other agents start afresh, without their conversation. The project goes to the
same place under the home directory there, made from this one's history when it
is missing.

Before anything stops, pando checks the other machine:

- **It refuses** when the agent is not on pando's `PATH` there, the folder is no
  git worktree or is mid-merge or mid-rebase, the project is outside the home
  directory, or its place there holds other work. It also refuses a move back over
  a worktree changed since the session left, or over an ignored file the
  session brings its own of.
- **It asks first**, listing what applies: no sign-in is found there, ignored
  files stay here, the project has to be made there, a session from a host makes
  a new folder here, the conversation cannot go along, the agent's current turn
  stops, shells opened from the session stop with it, other sessions go on in
  its worktree, or its profile gives way to the default config there. For a
  session that runs a command of its own, no agent pando knows, it names the
  command that goes along.

A session you move here goes on as yours, with the files, commits and
conversation its host sends: move one only from a machine you trust.
