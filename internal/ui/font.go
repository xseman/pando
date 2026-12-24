package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/xseman/pando/internal/font"
)

// checkFont adds pando's icons to the user's fonts where nothing else draws
// them, and says so: a terminal already open may need a restart to see them.
// A command, for the walk over the fonts to stay off the first frame.
func checkFont() tea.Cmd {
	return func() tea.Msg {
		wrote, err := font.Ensure()

		switch fam := terminalFont(); {
		case err != nil:
			return flashMsg{"icons: " + err.Error(), true}
		case wrote:
			return flashMsg{"pando's icons are among your fonts now · restart the terminal if they show as boxes", false}
		case fam != "" && !nerdFamily(fam) && !font.Installed(): // an installed one is the fallback
			return flashMsg{"terminal font lacks Nerd Font icons · pando doctor", true}
		}

		return nil
	}
}
