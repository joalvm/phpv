package syncwindow

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/screen/config"
)

func TestModel_FitsEveryTerminal(t *testing.T) {
	t.Parallel()

	s := refused().build(t)

	for _, lang := range []i18n.Lang{"es", i18n.English} {
		box := openSite(t, s, look{lang: lang, color: true, width: 80, height: 24})

		// The box of PHP opens by itself; esc leaves the tabs under it.
		for _, m := range []Model{box, press(box, "esc")} {
			for _, width := range []int{50, 80, 160} {
				for height := 5; height <= 60; height++ {
					checkFits(t, send(m, tea.WindowSizeMsg{Width: width, Height: height}), width, height)
				}
			}
		}
	}
}

// checkFits checks that m draws height lines of width columns at most, and
// that the title, the row of the cursor and the keys are among them.
func checkFits(t *testing.T, m Model, width, height int) {
	t.Helper()

	got := ansi.Strip(shown(m))
	lines := strings.Split(got, "\n")

	if len(lines) != height {
		t.Fatalf("%d by %d has %d lines:\n%s", width, height, len(lines), got)
	}

	for _, line := range lines {
		if ansi.StringWidth(line) > width {
			t.Fatalf("%d by %d has a line of %d columns:\n%s", width, height, ansi.StringWidth(line), got)
		}
	}

	if !strings.Contains(got, "SYNC") || !strings.Contains(got, "›") || !strings.Contains(got, "q ") {
		t.Fatalf("%d by %d lost its title, its cursor or its keys:\n%s", width, height, got)
	}
}

func TestModel_ShowsASpinnerUntilTheLayersAreRead(t *testing.T) {
	t.Parallel()

	s := shop(t).build(t)
	m := unread(t, s, plain())

	if got := shown(m); !strings.Contains(got, "Reading your settings") {
		t.Errorf("before the read the window shows no spinner:\n%s", got)
	}

	view := m.View()
	if !view.AltScreen || view.MouseMode != tea.MouseModeCellMotion {
		t.Errorf("View() = alternate screen %v, mouse %v, want both", view.AltScreen, view.MouseMode)
	}
}

func TestModel_SaysWhyWhenTheLayersCannotBeRead(t *testing.T) {
	t.Parallel()

	s := shop(t).build(t)

	got := shown(send(unread(t, s, plain()), config.LoadedMsg{Err: errors.New("the disk is gone")}))

	if !strings.Contains(got, "Something went wrong") || strings.Contains(got, "/ search") {
		t.Errorf("a failed read shows:\n%s", got)
	}
}
