package window

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"
)

// pressed is the press of the key of code.
func pressed(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Text: string(code)}
}

func TestHelp_ScrollsWhatDoesNotFitAndClosesOnItsKeys(t *testing.T) {
	t.Parallel()

	look := lookOf(t, "en")
	lines := []string{"one", "two", "three", "four"}
	help := Help{}.Opened().Fit(2, len(lines))

	if got := help.Hints(look, len(lines)); got[0].Key != "↑↓" || len(got) != 3 {
		t.Errorf("Hints() of a list that does not fit = %v, want the keys that scroll first", got)
	}

	down := help.Press(tea.KeyPressMsg{Code: tea.KeyEnd}, len(lines))
	if diff := cmp.Diff(lines[2:], down.Shown(lines)); diff != "" {
		t.Errorf("end shows (-want +got):\n%s", diff)
	}

	if !down.Press(pressed('x'), len(lines)).Open || down.Press(pressed('?'), len(lines)).Open {
		t.Error("? does not close the list, or another key does")
	}

	if got := down.Opened().Fit(2, len(lines)).Shown(lines); got[0] != "one" {
		t.Errorf("the list opens again at %q, want its top", got[0])
	}
}

func TestHelpLines_ATextThatIsTooLongGoesOnUnderItself(t *testing.T) {
	t.Parallel()

	got := lookOf(t, "en").HelpLines([]Hint{{Key: "?", Word: "one two three"}, {Key: "esc", Word: "go"}}, 16)
	want := []string{"  keys", "", "  ?     one two", "        three", "  esc   go"}

	if diff := cmp.Diff(want[1:], got[1:]); diff != "" {
		t.Errorf("HelpLines() mismatch (-want +got):\n%s", diff)
	}
}
