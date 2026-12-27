package config

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/screen/config/configtest"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// versionsFrom returns count versions, 8.0 and on.
func versionsFrom(count int) []string {
	versions := make([]string, count)
	for i := range versions {
		versions[i] = fmt.Sprintf("8.%d", i)
	}

	return versions
}

// builtInEverywhere returns the extension core of each version of versions.
func builtInEverywhere(versions []string) phpini.LoadedExtensions {
	row := phpini.LoadedRow{Name: "core", States: map[string]phpini.LoadState{}, SetBy: map[string]string{}}
	for _, version := range versions {
		row.States[version], row.SetBy[version] = phpini.LoadBuiltIn, phpini.SettingFromBase
	}

	return phpini.LoadedExtensions{Versions: versions, Extensions: []phpini.LoadedRow{row}}
}

func TestScope_MovesWithoutGoingAroundAndIsSharedByBothTabs(t *testing.T) {
	t.Parallel()

	m := read(t, newModel(t, i18n.English), configtest.Extensions(), configtest.Settings())

	tests := []struct {
		keys []string
		want string
	}{
		{want: "  Scope   ● Every version   ○ 8.4   ○ 8.5"},
		{keys: []string{"left"}, want: "  Scope   ● Every version   ○ 8.4   ○ 8.5"},
		{keys: []string{"right"}, want: "  Scope   ○ Every version   ● 8.4   ○ 8.5"},
		{keys: []string{"right", "right", "right"}, want: "  Scope   ○ Every version   ○ 8.4   ● 8.5"},
		{keys: []string{"right", "right", "left"}, want: "  Scope   ○ Every version   ● 8.4   ○ 8.5"},
	}

	for _, tc := range tests {
		moved := press(m, tc.keys...)

		for _, tab := range []Face{Extensions, Settings} {
			if got := shown(moved.Show(tab))[0]; got != tc.want {
				t.Errorf("after %q the scope line is %q, want %q", tc.keys, got, tc.want)
			}
		}
	}

	if got := shown(press(m, "/", "right"))[0]; got != tests[0].want {
		t.Errorf("an arrow of the search moved the scope: %q", got)
	}
}

func TestScope_GoesBackToEveryVersionWhenTheChosenOneIsGone(t *testing.T) {
	t.Parallel()

	m := press(read(t, newModel(t, i18n.English), configtest.Extensions(), configtest.Settings()), "right")
	m = read(t, m, builtInEverywhere([]string{"8.5"}), phpini.SettingList{Versions: []string{"8.5"}})

	if got, want := shown(m)[0], "  Scope   ● Every version   ○ 8.5"; got != want {
		t.Errorf("the scope line is %q, want %q", got, want)
	}

	m = read(t, press(m, "right"), builtInEverywhere([]string{"8.4", "8.5"}), phpini.SettingList{})

	if got, want := shown(m)[0], "  Scope   ○ Every version   ○ 8.4   ● 8.5"; got != want {
		t.Errorf("the chosen version is not kept: %q, want %q", got, want)
	}
}

func TestScope_ShowsTheVersionsAroundTheChosenOneThatFit(t *testing.T) {
	t.Parallel()

	versions := versionsFrom(13)
	m := read(t, newModel(t, i18n.English), builtInEverywhere(versions), phpini.SettingList{Versions: versions})
	m = press(m, slices.Repeat([]string{"right"}, 7)...)

	want := "  Scope   …   ● 8.6   ○ 8.7   …"
	if got := shown(m.Resize(34, 10))[0]; got != want {
		t.Errorf("at 34 columns the scope line is %q, want %q", got, want)
	}
}

func TestScope_FitsAnyWindowAndShowsTheChosenOneWhole(t *testing.T) {
	t.Parallel()

	for _, count := range []int{1, 2, 13} {
		versions := versionsFrom(count)
		m := read(t, newModel(t, i18n.Lang("es")), builtInEverywhere(versions), phpini.SettingList{Versions: versions})

		for step := range count + 1 {
			chosen := "● Todas las versiones"
			if step > 0 {
				chosen = "● " + versions[step-1]
			}

			for width := 20; width <= 200; width++ {
				checkScope(t, m.Resize(width, 10), chosen, width)
			}

			m = press(m, "right")
		}
	}
}

// checkScope fails when a line of m is wider than width, or when the scope line
// does not show chosen whole in a window that can hold it.
func checkScope(t *testing.T, m Model, chosen string, width int) {
	t.Helper()

	lines := shown(m)
	for _, line := range lines {
		if console.Width(line) > width {
			t.Fatalf("%d columns: a line of %d: %q", width, console.Width(line), line)
		}
	}

	if width >= len("  ")+console.Width(chosen) && !strings.Contains(lines[0], chosen) {
		t.Fatalf("%d columns: the scope line %q does not show %q", width, lines[0], chosen)
	}

	if !strings.Contains(strings.Join(lines, "\n"), "› ●") {
		t.Fatalf("%d columns: the row is out of sight:\n%s", width, strings.Join(lines, "\n"))
	}
}
