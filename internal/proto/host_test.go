package proto

import (
	"os/exec"
	"testing"
)

func TestSplitHost(t *testing.T) {
	for _, c := range []struct{ in, host, rest string }{
		{"beast:a1b2c3", "beast", "a1b2c3"},
		{"beast:/home/f/src", "beast", "/home/f/src"},
		{"filip@box.lan:/srv", "filip@box.lan", "/srv"},
		{"a1b2c3", "", "a1b2c3"},
		{"/home/f/a:b", "", "/home/f/a:b"},
		{`C:\Users\f`, "", `C:\Users\f`},
		{"fix: the bug", "", "fix: the bug"},
		{":x", "", ":x"},
	} {
		if h, r := SplitHost(c.in); h != c.host || r != c.rest {
			t.Errorf("SplitHost(%q) = %q, %q; want %q, %q", c.in, h, r, c.host, c.rest)
		}

		if c.host != "" && OnHost(c.host, c.rest) != c.in {
			t.Errorf("OnHost(%q, %q) = %q", c.host, c.rest, OnHost(c.host, c.rest))
		}
	}
}

// TestQuoteTwice: a word with a quote in it, quoted for sh -c and quoted
// again for the login shell ssh hands it to, comes out whole in sh, and in
// fish when there is one.
func TestQuoteTwice(t *testing.T) {
	word := `/home/u/it's "a" $x \n`
	inner := "printf %s " + Quote(word)

	for _, shell := range []string{"sh", "fish"} {
		if _, err := exec.LookPath(shell); err != nil {
			continue
		}

		out, err := exec.Command(shell, "-c", "sh -c "+Quote(inner)).Output()
		if err != nil || string(out) != word {
			t.Errorf("%s: %q, %v", shell, out, err)
		}
	}
}

// FuzzSplitHost: what splits into a host and the rest is the two joined, and
// splits so again.
func FuzzSplitHost(f *testing.F) {
	for _, s := range []string{"box:/srv/x", "me@box.lan:7", "C:/x", "fix: the bug", ":x", "a:b:c", "box:"} {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, s string) {
		host, rest := SplitHost(s)
		if got := OnHost(host, rest); got != s {
			t.Fatalf("%q splits into %q and %q, which are %q", s, host, rest, got)
		}

		if h, r := SplitHost(OnHost("box", s)); s != "" && s[0] != ' ' && (h != "box" || r != s) {
			t.Fatalf("%q on box splits into %q and %q", s, h, r)
		}
	})
}
