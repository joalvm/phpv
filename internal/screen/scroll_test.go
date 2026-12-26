package screen

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
)

// keyList returns the rows of the list of keys that show, above the rule and
// the empty row before it.
func keyList(m Model) []string {
	lines := shown(m)

	return lines[4 : ruleOf(lines)-1]
}

func TestScroll_TheListOfKeysReachesEveryRowOfALowWindow(t *testing.T) {
	t.Parallel()

	for _, width := range []int{80, 50} {
		t.Run(fmt.Sprintf("%d_columns", width), func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, i18n.English)
			want := rowsOfTheList(t, f, width)
			top := pressed(t, f.opened(t, width, 14), "?")
			room := len(keyList(top))
			m, got := scrolledDown(t, top, len(want)-room)

			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("the rows that down shows differ from the list (-want +got):\n%s", diff)
			}

			if diff := diffViews(m, pressed(t, m, "down")); diff != "" {
				t.Errorf("down at the bottom changes the screen:\n%s", diff)
			}

			if diff := cmp.Diff(keyList(m), keyList(pressed(t, m, "home", "end"))); diff != "" {
				t.Errorf("home and end do not go to the top and back to the bottom (-before +after):\n%s", diff)
			}

			again := pressed(t, m, "?", "?")
			if diff := cmp.Diff(want[:room], keyList(again)); diff != "" {
				t.Errorf("the list opens again away from its top (-want +got):\n%s", diff)
			}
		})
	}
}

// rowsOfTheList returns every row of the list of keys of f in width columns,
// read in a window that is high enough for all of them.
func rowsOfTheList(t *testing.T, f fixture, width int) []string {
	t.Helper()

	rows := keyList(pressed(t, f.opened(t, width, 200), "?"))
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}

	return rows
}

// scrolledDown presses down times times on the list of keys that m shows, and
// returns the screen that it ends on and every row that showed, one after
// another.
func scrolledDown(t *testing.T, m Model, times int) (Model, []string) {
	t.Helper()

	got := keyList(m)
	room := len(got)

	for range times {
		m = pressed(t, m, "down")
		assertScrolls(t, m)

		got = append(got, keyList(m)[room-1])
	}

	return m, got
}

// assertScrolls fails when the footer of m does not start with the keys that
// scroll.
func assertScrolls(t *testing.T, m Model) {
	t.Helper()

	lines := shown(m)
	if foot := lines[ruleOf(lines)+1]; !strings.HasPrefix(foot, "  ↑↓ move  ? close") {
		t.Errorf("the footer is %q, want the keys that scroll first", foot)
	}
}

func TestScroll_AListOfKeysThatFitsHasNoKeysThatScroll(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	lines := shown(pressed(t, f.opened(t, 80, 60), "?"))
	if foot := lines[len(lines)-1]; strings.Contains(foot, "↑↓") {
		t.Errorf("the footer is %q, want no keys that scroll", foot)
	}
}

func TestScroll_TheFooterStaysLastAndNoLineIsWiderAtAnySize(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, extensionsScene())
	writeGlobals(t, m, threeRequired, threeInstalled)

	for _, tab := range []struct {
		name  string
		model Model
	}{
		{"versions", versionsOpen(t, m, 80, 24)},
		{"extensions", extensionsOpen(t, m, 80, 24)},
		{"settings", settingsOpen(t, m, 80, 24)},
		{"composer", composerOpen(t, m, 80, 24)},
		{"diagnosis", pressed(t, m.on(t, Diagnosis), "5")},
		{"keys", pressed(t, m.on(t, Extensions), "?")},
	} {
		t.Run(tab.name, func(t *testing.T) {
			t.Parallel()

			for _, width := range []int{20, 33, 50, 80, 120, 200} {
				for _, height := range []int{5, 8, 12, 24, 60} {
					assertFits(t, resized(tab.model, width, height), width, height)
				}
			}
		})
	}
}
