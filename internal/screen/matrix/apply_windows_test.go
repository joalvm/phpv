package matrix

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestApply_AFailedRenameClearsTheChangesAndCtrlSAgainFinishesIt(t *testing.T) {
	t.Parallel()

	h, m := applyFixture(t)

	// The first apply, with nothing pending, writes the php.ini of both.
	m, _ = playAndSettle(t, m, "ctrl+s")
	ini := filepath.Join(phpinitest.VersionFolder(t, h, "8.4"), "php.ini")

	// A program that reads php.ini, like PHP at startup, opens it without
	// delete sharing, and Windows refuses to replace a file open that way.
	release := platformtest.HoldOpen(t, ini)

	key, change := gdOnGlobally()
	m.pending[key] = change

	m, notes := playAndSettle(t, m, "ctrl+s")

	printed := said(t, i18n.English, notes)
	if !strings.Contains(printed, "The php.ini of PHP 8.4 could not be replaced") || !strings.Contains(printed, "press ctrl+s again") {
		t.Errorf("the notice of a failed rename lacks the version or the hint of the screen:\n%s", printed)
	}

	if got := cellsOf(m.View().Content, "gd"); len(m.pending) != 0 || len(got) == 0 || got[0] != "on" {
		t.Errorf("after the failed rename %d changes are pending and gd reads %q, want none and on: the layers were written and read again", len(m.pending), got)
	}

	release()

	_, notes = playAndSettle(t, m, "ctrl+s")
	if printed := said(t, i18n.English, notes); !strings.Contains(printed, "Applied. php.ini regenerated: 8.4") {
		t.Errorf("ctrl+s with nothing pending did not regenerate the php.ini of 8.4:\n%s", printed)
	}

	if text, err := os.ReadFile(ini); err != nil || !strings.Contains(string(text), "\nextension=php_gd.dll\n") {
		t.Errorf("the php.ini of 8.4 = %q, %v; want gd on", text, err)
	}
}

func TestApply_AFailedRenameSaysWhatWasWrittenBeforeItsError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		pending func() (cellKey, pendingCell)
		held    []string
		done    string
	}{
		{"an_extension_with_one_held", gdOnGlobally, []string{"8.4"}, "Applied. php.ini regenerated: 8.5"},
		{
			"a_setting_with_one_held",
			func() (cellKey, pendingCell) { return memoryLimitIn(globalLayer, "1G") },
			[]string{"8.4"}, "Applied. php.ini regenerated: 8.5",
		},
		{"an_extension_with_both_held", gdOnGlobally, []string{"8.4", "8.5"}, "Applied to the layers. No php.ini was regenerated"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			h, m := applyFixture(t)
			m, _ = playAndSettle(t, m, "ctrl+s")

			for _, minor := range test.held {
				platformtest.HoldOpen(t, filepath.Join(phpinitest.VersionFolder(t, h, minor), "php.ini"))
			}

			key, change := test.pending()
			m.pending[key] = change

			m, notes := playAndSettle(t, m, "ctrl+s")

			printed := said(t, i18n.English, notes)
			done, problem := strings.Index(printed, test.done), strings.Index(printed, "ERROR")

			if done < 0 || problem < done || !strings.Contains(printed, "could not be replaced") {
				t.Errorf("the notice of a failed rename = %q, want %q before the error", printed, test.done)
			}

			if len(m.pending) != 0 {
				t.Errorf("after the failed rename %d changes are pending, want none: the layers hold them", len(m.pending))
			}
		})
	}
}
