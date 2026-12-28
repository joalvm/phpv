package syncwindow

import (
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// footer returns the keys of the footer of m, as the window writes them.
func footer(m Model) string {
	words := make([]string, 0, len(m.footerHints()))
	for _, hint := range m.footerHints() {
		words = append(words, hint.Key+" "+hint.Word)
	}

	return strings.Join(words, "  ")
}

func TestModel_ShowsTheKeysThatWorkNow(t *testing.T) {
	t.Parallel()

	m := open(t, shop(t, "gd", "intl"), plain())

	tests := []struct {
		name         string
		keys         []string
		has, lacking string
	}{
		{name: "a list", has: "v change PHP  ? help  q quit", lacking: "scope"},
		{name: "a search", keys: []string{"/"}, has: "ctrl+c quit", lacking: "change PHP"},
		{
			name: "an editor", keys: []string{"2", "/", "memory_limit", "enter", "enter"},
			has: "enter", lacking: "quit",
		},
		{name: "the keys", keys: []string{"?"}, has: "quit", lacking: "change PHP"},
	}
	for _, tt := range tests {
		got := footer(press(m, tt.keys...))

		if !strings.Contains(got, tt.has) || strings.Contains(got, tt.lacking) {
			t.Errorf("footer of %s = %q, want %q and no %q", tt.name, got, tt.has, tt.lacking)
		}
	}
}

func TestModel_ListsWhatEscDoesForAProject(t *testing.T) {
	t.Parallel()

	m := open(t, shop(t, "gd", "intl"), plain())

	got := consoletest.Collapsed(strings.Join(m.helpLines(79), " "))

	for _, want := range []string{"proposed marks", "change the active PHP", "1 2"} {
		if !strings.Contains(got, want) {
			t.Errorf("the list of keys has no %q:\n%s", want, got)
		}
	}
}
