module github.com/xseman/pando

go 1.26.7

require (
	charm.land/bubbles/v2 v2.2.1
	charm.land/bubbletea/v2 v2.3.0
	charm.land/cvt v1.0.0
	charm.land/lipgloss/v2 v2.0.6
	github.com/BurntSushi/toml v1.6.0
	github.com/alecthomas/chroma/v2 v2.27.0
	github.com/charmbracelet/ultraviolet v0.0.0-20261204153200-39a299002c94
	github.com/charmbracelet/x/ansi v0.12.0
	github.com/creack/pty v1.1.24
	github.com/yuin/goldmark v1.8.2
	golang.org/x/sys v0.47.0
)

require (
	github.com/atotto/clipboard v0.1.4 // indirect
	github.com/bits-and-blooms/bitset v1.24.6 // indirect
	github.com/charmbracelet/colorprofile v0.4.3 // indirect
	github.com/charmbracelet/x/exp/ordered v0.1.0 // indirect
	github.com/charmbracelet/x/term v0.2.2 // indirect
	github.com/charmbracelet/x/termios v0.1.1 // indirect
	github.com/charmbracelet/x/windows v0.2.2 // indirect
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/dlclark/regexp2/v2 v2.2.1 // indirect
	github.com/lucasb-eyer/go-colorful v1.4.1 // indirect
	github.com/mattn/go-runewidth v0.0.30 // indirect
	github.com/muesli/cancelreader v0.2.2 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/xo/terminfo v1.0.0 // indirect
	golang.org/x/sync v0.22.0 // indirect
)

// ultraviolet: a fork until upstream takes it, it moves whole lines on a
// scroll (docs/01-architecture.md). Pinned to the version required above, so a
// go.work using local clones still wins.
// cvt: main, which has the scrollback sink. Its v1.0.0 tag is off main, so a
// pseudo-version of main sorts below it; drop this once a release has the sink.
replace (
	charm.land/cvt v1.0.0 => charm.land/cvt v0.0.0-20261211112236-b3bea771ae12
	github.com/charmbracelet/ultraviolet v0.0.0-20261204153200-39a299002c94 => github.com/xseman/ultraviolet v0.0.0-20261211113119-dab6c2df76dd
)
