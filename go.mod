module github.com/xseman/pando

go 1.26.12

require (
	charm.land/bubbles/v2 v2.2.2
	charm.land/bubbletea/v2 v2.4.1
	charm.land/cvt v1.0.1
	charm.land/lipgloss/v2 v2.0.6
	github.com/BurntSushi/toml v1.6.0
	github.com/alecthomas/chroma/v3 v3.1.1
	github.com/charmbracelet/ultraviolet v0.0.0-20261216112014-4a8c41abade1
	github.com/charmbracelet/x/ansi v0.12.1
	github.com/charmbracelet/x/term v0.2.2
	github.com/creack/pty v1.1.24
	github.com/shirou/gopsutil/v4 v4.26.11
	github.com/yuin/goldmark v1.8.8
	golang.org/x/sys v0.50.0
	golang.org/x/text v0.41.0
)

require (
	github.com/atotto/clipboard v0.1.4 // indirect
	github.com/bits-and-blooms/bitset v1.24.6 // indirect
	github.com/charmbracelet/colorprofile v0.4.3 // indirect
	github.com/charmbracelet/x/exp/ordered v0.1.0 // indirect
	github.com/charmbracelet/x/termios v0.1.1 // indirect
	github.com/charmbracelet/x/windows v0.2.2 // indirect
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/dlclark/regexp2/v2 v2.10.1 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/go-ole/go-ole v1.2.6 // indirect
	github.com/lucasb-eyer/go-colorful v1.4.1 // indirect
	github.com/lufia/plan9stats v0.0.0-20211012122336-39d0f177ccd0 // indirect
	github.com/mattn/go-runewidth v0.0.31 // indirect
	github.com/muesli/cancelreader v0.2.2 // indirect
	github.com/power-devops/perfstat v0.0.0-20260916203055-22a1a467d9f0 // indirect
	github.com/rivo/uniseg v0.4.8-0.20261110175422-3a370411ca06 // indirect
	github.com/tklauser/go-sysconf v0.4.0 // indirect
	github.com/tklauser/numcpus v0.12.0 // indirect
	github.com/xo/terminfo v1.0.0 // indirect
	github.com/yusufpapurcu/wmi v1.2.4 // indirect
	golang.org/x/sync v0.22.0 // indirect
)

// Forks until upstream takes them, for what a frame costs
// (docs/internals/01_architecture.md, Emulator and scrollback). Pinned to the versions
// required above, so a go.work using local clones still wins.
replace (
	charm.land/bubbletea/v2 v2.4.1 => github.com/xseman/bubbletea/v2 v2.4.2-0.20261225220311-36f3d7fc1dbf
	charm.land/cvt v1.0.1 => github.com/xseman/cvt v1.0.2-0.20261225193402-675044e20b21
	github.com/alecthomas/chroma/v3 v3.1.1 => github.com/xseman/chroma/v3 v3.1.2-0.20261225200847-2a32f5227370
	github.com/charmbracelet/ultraviolet v0.0.0-20261216112014-4a8c41abade1 => github.com/xseman/ultraviolet v0.0.0-20261225224514-0bbf3bd27b58
	github.com/dlclark/regexp2/v2 v2.10.1 => github.com/xseman/regexp2/v2 v2.10.2-0.20261225195657-144e74d76649
)
