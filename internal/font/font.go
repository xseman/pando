// Package font finds a Nerd Font among the installed fonts and adds pando's
// own icons when there is none.
package font

import (
	"bytes"
	_ "embed"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// icons are the icons internal/ui draws, cut out of Symbols Nerd Font Mono by
// icons.py: a terminal falls back on them whatever font it is set to.
//
//go:embed PandoIcons.ttf
var icons []byte

// Installed reports whether a Nerd Font, or pando's icons, are installed
// where the system and the user keep fonts.
func Installed() bool {
	_, err := os.Stat(own())

	return err == nil || nerdFontIn(dirs()...)
}

// Ready reports whether the icons show here: installed, brought by the
// terminal, or for Ensure to add.
func Ready() bool { return Installed() || bundled() || local() }

// Ensure writes pando's icons among the user's fonts, or the newer ones of
// this version, and reports that it did. It leaves alone a machine with a Nerd
// Font, a terminal that brings the icons, and a server reached over SSH, where
// the terminal would not see them.
func Ensure() (bool, error) {
	if !local() || bundled() || nerdFontIn(dirs()...) {
		return false, nil
	}

	have, err := os.ReadFile(own())
	if err == nil && bytes.Equal(have, icons) {
		return false, nil
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}

	dir := filepath.Dir(own())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}

	// Renamed into place: a running terminal has the old file mapped, and
	// writing over that one would crash it.
	tmp := own() + ".new"
	if err := os.WriteFile(tmp, icons, 0o644); err != nil {
		return false, err
	}

	if err := os.Rename(tmp, own()); err != nil {
		return false, err
	}

	if runtime.GOOS == "linux" {
		_ = exec.Command("fc-cache", dir).Run() // without fontconfig there is no cache to refresh
	}

	return true, nil
}

// own is where pando keeps its icons: among the user's fonts.
func own() string { return filepath.Join(dirs()[0], "PandoIcons.ttf") }

// local reports a terminal on this machine, of a system that takes a font
// from a file in a directory: Windows wants it in the registry too.
func local() bool {
	return (runtime.GOOS == "linux" || runtime.GOOS == "darwin") && os.Getenv("SSH_CONNECTION") == "" && os.Getenv("SSH_TTY") == ""
}

// bundled reports a terminal that brings the icons itself: kitty, WezTerm or
// Ghostty.
func bundled() bool {
	return os.Getenv("KITTY_WINDOW_ID") != "" || os.Getenv("WEZTERM_PANE") != "" || os.Getenv("GHOSTTY_RESOURCES_DIR") != ""
}

// dirs are where the system and the user install fonts; the user's own comes
// first.
func dirs() []string {
	h, _ := os.UserHomeDir()

	switch runtime.GOOS {
	case "darwin":
		return []string{filepath.Join(h, "Library", "Fonts"), "/Library/Fonts"}
	case "windows":
		return []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "Windows", "Fonts"), filepath.Join(os.Getenv("WINDIR"), "Fonts")}
	}

	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		data = filepath.Join(h, ".local", "share")
	}

	return []string{filepath.Join(data, "fonts"), filepath.Join(h, ".fonts"), "/usr/local/share/fonts", "/usr/share/fonts"}
}

// nerdFontIn reports whether a font file under dirs is a Nerd Font, by its
// name: JetBrainsMonoNerdFont-Regular.ttf, "Hack Nerd Font Complete.ttf".
func nerdFontIn(dirs ...string) bool {
	found := false

	for _, dir := range dirs {
		_ = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return nil //nolint:nilerr // an unreadable directory is skipped, not fatal
			}

			if strings.Contains(strings.ToLower(strings.ReplaceAll(e.Name(), " ", "")), "nerdfont") {
				found = true

				return fs.SkipAll
			}

			return nil
		})

		if found {
			return true
		}
	}

	return false
}
