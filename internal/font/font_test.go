package font

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func mustWrite(t *testing.T, path, content string) {
	t.Helper()

	_ = os.MkdirAll(filepath.Dir(path), 0o755) // a failing WriteFile names the path
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestNerdFontIn(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "Hack", "Hack-Regular.ttf"), "")

	if nerdFontIn(dir, filepath.Join(dir, "missing")) {
		t.Fatal("Hack-Regular.ttf counted as a Nerd Font")
	}

	for _, name := range []string{"JetBrainsMonoNerdFontMono-Regular.ttf", "Hack Regular Nerd Font Complete.ttf"} {
		other := t.TempDir()
		mustWrite(t, filepath.Join(other, "nerd", name), "")

		if !nerdFontIn(dir, other) {
			t.Errorf("%s not found", name)
		}
	}
}

// TestEnsure writes the icons once, again when they are another version's,
// and nowhere the terminal would not use them.
func TestEnsure(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("Ensure is for Linux and macOS")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))

	for _, v := range []string{"SSH_CONNECTION", "SSH_TTY", "KITTY_WINDOW_ID", "WEZTERM_PANE", "GHOSTTY_RESOURCES_DIR"} {
		t.Setenv(v, "")
	}

	if Installed() {
		t.Skip("this machine has a Nerd Font installed system-wide")
	}

	ensure := func(want bool, when string) {
		t.Helper()

		if wrote, err := Ensure(); err != nil || wrote != want {
			t.Errorf("%s: wrote %v, %v, want %v", when, wrote, err, want)
		}
	}

	t.Setenv("SSH_TTY", "/dev/pts/1")
	ensure(false, "over SSH")

	if Ready() {
		t.Error("the icons are ready over SSH, without a font")
	}

	t.Setenv("SSH_TTY", "")
	t.Setenv("KITTY_WINDOW_ID", "1")
	ensure(false, "in kitty")

	if !Ready() {
		t.Error("kitty brings the icons")
	}

	t.Setenv("KITTY_WINDOW_ID", "")
	ensure(true, "a local terminal without a Nerd Font")
	ensure(false, "the icons are there")
	mustWrite(t, own(), "an older version's")
	ensure(true, "another version's icons")

	if b, err := os.ReadFile(own()); err != nil || !bytes.Equal(b, icons) || !Installed() {
		t.Errorf("%s: %d bytes, %v", own(), len(b), err)
	}

	mustWrite(t, own(), "an older version's")
	mustWrite(t, filepath.Join(dirs()[0], "SymbolsNerdFontMono-Regular.ttf"), "")
	ensure(false, "with a Nerd Font installed")
}
