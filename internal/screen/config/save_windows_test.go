package config

import (
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// assertFailedRename checks that got holds done, what was regenerated, before
// the error of the rename and its hint.
func assertFailedRename(t *testing.T, got, done string) {
	t.Helper()

	if at, problem := strings.Index(got, done), strings.Index(got, "ERROR"); at != 0 || problem < at ||
		!strings.Contains(got, "could not be replaced") || !strings.Contains(got, "press ctrl+s again") {
		t.Errorf("the notice of a failed rename = %q, want %q before the error and its hint", got, done)
	}
}

// assertFinishes lets go of the held files, and checks that ctrl+s on m then
// writes the php.ini of 8.4 with gd.
func assertFinishes(t *testing.T, h home.Home, m Model, release []func()) {
	t.Helper()

	for _, done := range release {
		done()
	}

	_, told := play(t, m, "ctrl+s")
	if got := said(t, i18n.English, told.notices); !strings.HasPrefix(got, "DONE Applied. php.ini regenerated: 8.4") {
		t.Errorf("ctrl+s with nothing pending did not finish the save: %q", got)
	}

	if ini := textAt(t, iniOf(t, h, "8.4")); !strings.Contains(ini, "\nextension=php_gd.dll\n") {
		t.Errorf("the php.ini of 8.4 has no gd:\n%s", ini)
	}
}

func TestSave_AFailedRenameKeepsNoChangeAndCtrlSAgainFinishesIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		held []string
		done string
	}{
		{"one_held", []string{"8.4"}, "DONE Applied. php.ini regenerated: 8.5"},
		{"both_held", []string{"8.4", "8.5"}, "DONE Applied to the layers. No php.ini was regenerated"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			h, m := saveFixture(t)

			// A program that reads php.ini, like PHP at startup, opens it
			// without delete sharing, and Windows refuses to replace a file
			// open that way.
			var release []func()
			for _, minor := range test.held {
				release = append(release, platformtest.HoldOpen(t, iniOf(t, h, minor)))
			}

			m, _ = play(t, m, gdOn()...)

			m, told := play(t, m, "ctrl+s")
			assertFailedRename(t, said(t, i18n.English, told.notices), test.done)

			if row := rowOf(m, "gd"); m.Pending() != 0 || !told.changed {
				t.Errorf("after the failed rename %d changes are pending, changed = %t, gd reads %q: the layers hold them", m.Pending(), told.changed, row)
			}

			assertFinishes(t, h, m, release)
		})
	}
}
