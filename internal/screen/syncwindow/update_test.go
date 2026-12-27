package syncwindow

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/screen/config"
	"github.com/joalvm/phpv/internal/screen/window"
)

// everyKind is a machine whose project asks for one extension of each row of
// the table: off, on, built in, without a DLL and in another version.
func everyKind() machine {
	return machine{
		dlls: []string{"gd", "intl"}, builtIn: []string{"ctype"}, on: []string{"intl"}, seen: []string{"intl", "ctype"},
		manifest: `{"name": "acme/app", "require": {"ext-ctype": "*", "ext-gd": "*", "ext-intl": "^99", ` +
			`"ext-redis": "*"}}`,
	}
}

func TestModel_AnswersSpaceOnEveryKindOfRow(t *testing.T) {
	t.Parallel()

	start := open(t, everyKind(), plain())

	// The rows in the order of the list: gd, intl, redis and ctype.
	want := []struct {
		name, told string
		pending    int
	}{
		{name: "gd", pending: 0},
		{name: "intl", told: "and PHP 8.5 has 8.5.13", pending: 1},
		{name: "redis", told: "does not come in the PHP builds", pending: 1},
		{name: "ctype", told: "built in", pending: 1},
	}

	m := start
	for i, tt := range want {
		if i > 0 {
			m = press(start, slices.Repeat([]string{"down"}, i)...)
		}

		got := press(m, "space")

		if got.config.Pending() != tt.pending {
			t.Errorf("after space on %s, changes that wait = %d, want %d", tt.name, got.config.Pending(), tt.pending)
		}

		if said := consoletest.Collapsed(shown(got)); tt.told != "" && !strings.Contains(said, tt.told) {
			t.Errorf("after space on %s the window does not say %q:\n%s", tt.name, tt.told, shown(got))
		}
	}
}

func TestModel_GoesBackToTheProposedMarksWithEsc(t *testing.T) {
	t.Parallel()

	m := open(t, shop(t, "gd", "intl"), plain())
	proposed := m.config.Pending()

	// Unmark gd, and change a setting.
	m = press(m, "space", "2", "/", "memory_limit", "enter", "enter", "1G", "enter")
	if m.config.Pending() != proposed {
		t.Fatalf("after one change of each tab, changes that wait = %d, want %d", m.config.Pending(), proposed)
	}

	// The first esc closes the search, and the second drops the changes.
	m = press(m, "esc", "esc")

	if got := shown(press(m, "1")); m.config.Pending() != proposed || !strings.Contains(got, "ctrl+s save 2") {
		t.Errorf("after esc, changes that wait = %d, want the %d proposed:\n%s", m.config.Pending(), proposed, got)
	}
}

func TestModel_SearchesTheOtherExtensionsToo(t *testing.T) {
	t.Parallel()

	got := shown(press(open(t, shop(t, "gd", "intl"), plain()), "/", "bcmath", "enter"))

	if !strings.Contains(got, "The others") || strings.Contains(got, "Asked for by the project") {
		t.Errorf("a search that finds no asked extension shows:\n%s", got)
	}
}

func TestModel_TellsTheFirstWarningAndHowManyMoreThereAre(t *testing.T) {
	t.Parallel()

	packages := make([]string, 5)
	for i := range packages {
		packages[i] = `{"name": "acme/p` + string(rune('1'+i)) + `", "require": {"lib-zz` + string(rune('1'+i)) + `": "*"}}`
	}

	m := machine{manifest: `{"name": "acme/app"}`, lock: `{"packages": [` + strings.Join(packages, ",") + `]}`}

	got := consoletest.Collapsed(shown(open(t, m, plain())))

	for _, want := range []string{"acme/p1", "4 more warnings: phpv sync --check gives them all."} {
		if !strings.Contains(got, want) {
			t.Errorf("five warnings show no %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "acme/p2") {
		t.Errorf("five warnings show more than the first one:\n%s", got)
	}
}

func TestModel_KeepsTheResultOfAChangeAboveTheWarningsOfARead(t *testing.T) {
	t.Parallel()

	m := open(t, machine{
		manifest: `{"name": "acme/app"}`, lock: `{"packages": [{"name": "acme/dep", "require": {"lib-zzz": "*"}}]}`,
	}, plain())

	done := window.NoticeMsg{Text: console.Text{Key: "console.value", Args: []any{console.Name("Saved.")}}}
	m = send(press(m, "down"), done)
	// A change reads the report again, so its warnings are told again.
	m.told = false
	m = drain(m, m.config.Reload())

	if got := shown(m); !strings.Contains(got, "Saved.") || strings.Contains(got, "acme/dep") {
		t.Errorf("a read covers the result of a change:\n%s", got)
	}

	if got := shown(press(m, "down")); !strings.Contains(got, "acme/dep") {
		t.Errorf("the warning of the read does not show after the result:\n%s", got)
	}
}

func TestModel_NeverSendsTheSequencesOfAProjectToTheTerminal(t *testing.T) {
	t.Parallel()

	const attack = `\u001b]0;taken\u0007\u001b[2J`

	m := machine{
		manifest: `{"name": "acme/` + attack + `app", "require": {"ext-redis": "*"}}`,
		lock:     `{"packages": [{"name": "acme/` + attack + `dep", "require": {"ext-redis": "*", "lib-zzz": "*"}}]}`,
	}

	got := shown(open(t, m, plain()))

	if strings.Contains(got, "\x1b]") || strings.Contains(got, "\x1b[2J") || strings.Contains(got, "\a") {
		t.Errorf("the window sends the sequences of the project to the terminal: %q", got)
	}
}

func TestModel_ChangesTabAndListsItsKeys(t *testing.T) {
	t.Parallel()

	m := open(t, shop(t, "gd", "intl"), plain())

	for _, keys := range [][]string{{"tab"}, {"shift+tab"}, {"2"}, {"2", "1", "tab"}} {
		if got := press(m, keys...); got.tab != config.Settings {
			t.Errorf("after %q the open tab is %d, want Settings", keys, got.tab)
		}
	}

	if got := shown(press(m, "?")); !strings.Contains(got, "change the active PHP") {
		t.Errorf("? shows no list of keys:\n%s", got)
	}
}

func TestModel_QuitsOnItsKeys(t *testing.T) {
	t.Parallel()

	m := open(t, shop(t, "gd", "intl"), plain())

	tests := map[string]struct {
		before []string
		key    string
	}{
		"q":                    {key: "q"},
		"ctrl+c":               {key: "ctrl+c"},
		"q in the keys":        {before: []string{"?"}, key: "q"},
		"ctrl+c in the search": {before: []string{"/"}, key: "ctrl+c"},
	}
	for name, tt := range tests {
		_, cmd := press(m, tt.before...).Update(keyOf(tt.key))
		if cmd == nil {
			t.Errorf("%s does not quit", name)

			continue
		}

		if _, quit := cmd().(tea.QuitMsg); !quit {
			t.Errorf("%s sends %T, want tea.QuitMsg", name, cmd())
		}
	}

	if got := press(m, "/", "q"); !got.config.Typing() {
		t.Errorf("q in the search is no text:\n%s", shown(got))
	}
}

func TestModel_ScrollsWithTheWheelButNotWhileAValueIsEdited(t *testing.T) {
	t.Parallel()

	m := open(t, shop(t, "gd", "intl"), plain())
	down := tea.MouseWheelMsg{Button: tea.MouseWheelDown}

	if got := send(m, down); shown(got) != shown(press(m, "down", "down", "down")) {
		t.Errorf("a step of the wheel down moves other than three rows:\n%s", shown(got))
	}

	editing := press(m, "2", "/", "memory_limit", "enter", "enter")
	if !editing.config.Editing() {
		t.Fatalf("no value is edited:\n%s", shown(editing))
	}

	if got := send(editing, down); shown(got) != shown(editing) {
		t.Errorf("the wheel changes the editor:\n%s", shown(got))
	}
}
