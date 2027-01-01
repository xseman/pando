package proto

import (
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestParseKey(t *testing.T) {
	for _, tc := range []struct {
		name string
		want Key
	}{
		{"esc", Key{Code: uv.KeyEscape}},
		{"ESC", Key{Code: uv.KeyEscape}},
		{"enter", Key{Code: uv.KeyEnter}},
		{"f7", Key{Code: uv.KeyF7}},
		// A printable key with no ctrl or alt carries its text: session.input
		// sends that through the emulator unencoded.
		{"c", Key{Code: 'c', Text: "c"}},
		{"+", Key{Code: '+', Text: "+"}},
		{"ctrl+c", Key{Code: 'c', Mod: int(uv.ModCtrl)}},
		{"ctrl++", Key{Code: '+', Mod: int(uv.ModCtrl)}},
		{"shift+tab", Key{Code: uv.KeyTab, Mod: int(uv.ModShift)}},
		{"ctrl+alt+delete", Key{Code: uv.KeyDelete, Mod: int(uv.ModCtrl | uv.ModAlt)}},
		{" ctrl+c ", Key{Code: 'c', Mod: int(uv.ModCtrl)}},
	} {
		got, err := ParseKey(tc.name)
		if err != nil {
			t.Errorf("ParseKey(%q): %v", tc.name, err)
			continue
		}

		if got != tc.want {
			t.Errorf("ParseKey(%q) = %+v, want %+v", tc.name, got, tc.want)
		}
	}

	for _, bad := range []string{"", "  ", "nope", "ctrl+nope", "ctrl"} {
		if k, err := ParseKey(bad); err == nil {
			t.Errorf("ParseKey(%q) = %+v, want an error", bad, k)
		}
	}
}

// FuzzParseKey: a key's name with ctrl before it is that key with ctrl, and
// only a character alone is typed as text.
func FuzzParseKey(f *testing.F) {
	for _, name := range []string{"a", "+", "ctrl++", "shift+TAB", "Alt+č", "f12", "ctrl+", "space", " "} {
		f.Add(name)
	}

	f.Fuzz(func(t *testing.T, name string) {
		k, err := ParseKey(name)
		if err != nil {
			return
		}

		if k.Text != "" && (k.Text != string(k.Code) || k.Mod&^int(uv.ModShift) != 0) {
			t.Fatalf("%q types %q: %+v", name, k.Text, k)
		}

		held, err := ParseKey("ctrl+" + strings.TrimSpace(name))
		if err != nil || held.Code != k.Code || held.Mod != k.Mod|int(uv.ModCtrl) || held.Text != "" {
			t.Fatalf("ctrl+%q is %+v (%v), alone %+v", name, held, err, k)
		}
	})
}

// The Android app has these keys by number (Input.kt in android), so a uv that
// numbers its keys anew would break them without a word.
func TestKeyNumbers(t *testing.T) {
	for name, want := range map[string]rune{
		"up":     0x110001,
		"down":   0x110002,
		"right":  0x110003,
		"left":   0x110004,
		"delete": 0x110008,
		"pgup":   0x11000a,
		"pgdown": 0x11000b,
		"home":   0x11000c,
		"end":    0x11000d,
	} {
		if got := keyNames[name]; got != want {
			t.Errorf("%s is %#x, the app sends %#x", name, got, want)
		}
	}
}
