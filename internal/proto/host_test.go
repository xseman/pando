package proto

import "testing"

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
