package ui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/xseman/pando/internal/git"
)

// failure is an error as its window shows it: what failed, what happened in
// a sentence ("" when out says it all), and everything it printed.
type failure struct{ title, what, out string }

// failTitles are the commands whose own name does not say what failed: a
// rebase going on is "git -c core.editor=true rebase", publishing to GitHub
// "gh repo create".
var failTitles = map[string]string{"-c": "Rebase", "repo": "Publish", "switch": "Checkout"}

// gitFailed says a git command the user ran failed: in the status bar, and
// in the window when it printed more than that line, or a hook stopped it.
// note is a sentence to add. A box that is open stays: the palette's Show
// Last Error has the rest.
func (m *Model) gitFailed(err error, note string) {
	m.flash(err.Error(), true)

	var e *git.Error
	if !errors.As(err, &e) {
		return
	}

	cmd := e.Args[0]
	title, ok := failTitles[cmd]

	if !ok {
		title = strings.ToUpper(cmd[:1]) + cmd[1:]
	}

	what := fmt.Sprintf("The command ended with exit %d.", e.Code)

	switch {
	case e.Hook != "":
		what = fmt.Sprintf("The %s hook ended with exit %d.", e.Hook, e.HookCode)
	case errors.Is(err, context.DeadlineExceeded):
		what = "The command took too long and was stopped."
	case e.Code < 0:
		what = "The command did not finish."
	}

	if cmd == "commit" && e.Code > 0 { // one stopped halfway may have committed
		what += " Nothing was committed" + ifElse(slices.Contains(e.Args, "-m"), ", your message is kept.", ".")
	}

	m.failed = &failure{title + " failed", strings.TrimSpace(what + " " + note), cmp.Or(e.Output(), err.Error())}

	if m.modal == nil && (e.Hook != "" || strings.Contains(e.Output(), "\n")) {
		m.showFailure()
	}
}

// showFailure opens the last error in full, as wide as its lines: one wider
// than the screen wraps.
func (m *Model) showFailure() tea.Cmd {
	f := m.failed
	if f == nil {
		return flash("no error so far", false)
	}

	var (
		items      []item
		out, block []string
	)

	w := max(min(m.w, 120)-10, 20)

	if f.what != "" {
		for l := range strings.SplitSeq(ansi.Wrap(f.what, w, ""), "\n") {
			items = append(items, item{label: l, styled: true})
		}

		items = append(items, item{styled: true})
	}

	for l := range strings.SplitSeq(f.out, "\n") {
		l = printable(l)
		out = append(out, l)
		block = append(block, strings.Split(ansi.Hardwrap(l, w, true), "\n")...)
	}

	wide := min(ansi.StringWidth(f.what), w) // the block is as wide as the box
	for _, l := range block {
		wide = max(wide, ansi.StringWidth(l)+4)
	}

	st := plain.Background(pal.mdCodeBg)
	for _, l := range block {
		items = append(items, item{label: st.Render(pad("  "+l, wide, false)), styled: true})
	}

	items = append(items, item{styled: true})

	m.modal = newMenu(f.title, -1, 0, items...)
	m.modal.copies, m.modal.hints = strings.Join(out, "\n"), "y copy  esc close"

	return nil
}

// printable is a line as one row shows it: no escapes, a tab as spaces, no
// other control characters, and of a line written over, as a progress bar
// is, what it ended as.
func printable(s string) string {
	s = strings.ReplaceAll(ansi.Strip(s), "\t", "    ")
	s = strings.TrimRight(s, "\r")
	s = s[strings.LastIndexByte(s, '\r')+1:]

	return strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}

		return r
	}, s)
}
