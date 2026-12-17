package screen

import (
	"fmt"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// emptyScene is a machine with nothing installed and no Composer.
func emptyScene() scene {
	s := approvedScene()
	s.installed = map[string]string{}
	s.active = ""
	s.composer = ""

	return s
}

// mixedScene is a machine with three versions installed: 8.5 active, 8.4 one
// patch behind, and 8.1, which nobody supports any more.
func mixedScene() scene {
	s := behindScene()
	s.installed["8.1"] = "8.1.34"

	return s
}

// crowdedScene is a machine with thirty published versions and one installed.
func crowdedScene() scene {
	s := approvedScene()
	s.installed = map[string]string{"9.3": "9.3.1"}
	s.active = "9.3"
	s.published = nil

	for minor := 29; minor >= 0; minor-- {
		s.published = append(s.published, release{patch: fmt.Sprintf("9.%d.1", minor), state: "stable"})
	}

	return s
}

// looksOf compares the screen of Versions in a terminal of width by height,
// after keys, with the golden file of each look.
func looksOf(t *testing.T, s scene, width, height int, keys []string) {
	t.Helper()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
		t.Helper()

		m := newMachine(t, look.Lang, s)
		m.options.Color = look.Color

		return onWindows(pressed(t, versionsOpen(t, m, width, height), keys...).View().Content)
	})
}

func TestVersions_ShowsEveryKindOfMachine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		scene scene
		keys  []string
	}{
		{name: "nothing_installed", scene: emptyScene()},
		{name: "one_to_update_and_one_nobody_supports", scene: mixedScene()},
		{name: "the_others_with_o", scene: mixedScene(), keys: []string{"o"}},
		{name: "composer_missing", scene: emptyScene(), keys: []string{"end"}},
		{name: "composer_up_to_date", scene: approvedScene(), keys: []string{"end"}},
		{name: "composer_behind", scene: behindScene(), keys: []string{"end"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			looksOf(t, tt.scene, 80, 30, tt.keys)
		})
	}
}

func TestVersions_TheBoxSaysWhatTheRowUnderTheCursorDoes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		scene scene
		keys  []string
	}{
		{name: "not_installed", scene: approvedScene()},
		{name: "not_installed_and_ended", scene: mixedScene(), keys: []string{"o", "end", "up"}},
		{name: "installed", scene: approvedScene(), keys: []string{"down", "down"}},
		{name: "installed_and_behind", scene: behindScene(), keys: []string{"down", "down"}},
		{name: "active", scene: approvedScene(), keys: []string{"down"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			looksOf(t, tt.scene, 80, 30, tt.keys)
		})
	}
}

func TestVersions_ShowsTheInstallAt35PercentInEveryLook(t *testing.T) {
	t.Parallel()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
		t.Helper()

		m := newMachine(t, look.Lang, approvedScene())
		m.options.Color = look.Color

		started, _ := versionsOpen(t, m, 80, 24).step(press("enter"))
		m.feed.Report(download.Progress{URL: "php-8.6.0-nts-Win32-vs17-x64.zip", Received: 35, Total: 100})

		for _, msg := range messagesOf(started.work.job.listen()) {
			started = updated(started, msg)
		}

		return started.View().Content
	})
}

func TestVersions_FitsTheTerminalAtEveryWidth(t *testing.T) {
	t.Parallel()

	for _, width := range []int{50, 80, 160} {
		for name, keys := range map[string][]string{
			"the_list":             nil,
			"the_others":           {"o"},
			"a_version_box":        {"down", "down"},
			"the_composer_box":     {"end"},
			"the_list_of_keys":     {"?"},
			"a_question_to_remove": {"down", "down", "x"},
		} {
			t.Run(fmt.Sprintf("%d_columns_%s", width, name), func(t *testing.T) {
				t.Parallel()

				looksOf(t, mixedScene(), width, 30, keys)
			})
		}
	}
}

func TestVersions_NoLineIsWiderThanTheTerminal(t *testing.T) {
	t.Parallel()

	for _, width := range []int{50, 80, 160} {
		for _, lang := range []i18n.Lang{spanish, i18n.English} {
			t.Run(fmt.Sprintf("%d_columns_%s", width, lang), func(t *testing.T) {
				t.Parallel()

				m := newMachine(t, lang, mixedScene())
				open := versionsOpen(t, m, width, 30)

				for _, keys := range [][]string{nil, {"o"}, {"down"}, {"down", "down"}, {"end"}, {"o", "end", "up"}, {"x"}} {
					assertFits(t, pressed(t, open, keys...), width, 30)
				}
			})
		}
	}
}

func TestVersions_FollowsTheTerminalWhileItIsOpen(t *testing.T) {
	t.Parallel()

	for _, to := range []int{50, 160, 80} {
		t.Run(fmt.Sprintf("to_%d_columns", to), func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, spanish, mixedScene())
			open := pressed(t, versionsOpen(t, m, 100, 30), "o", "down", "down")

			fresh := pressed(t, versionsOpen(t, newMachine(t, spanish, mixedScene()), to, 30), "o", "down", "down")

			if got, want := resized(open, to, 30).View().Content, fresh.View().Content; got != want {
				t.Errorf("the screen resized to %d columns differs from one opened there:\n%s\n--- opened there:\n%s", to, got, want)
			}
		})
	}
}

func TestVersions_TheBarFollowsTheTerminalWhileAChangeRuns(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	started, _ := versionsOpen(t, m, 100, 24).step(press("enter"))
	m.feed.Report(download.Progress{URL: "php-8.6.0-nts-Win32-vs17-x64.zip", Received: 35, Total: 100})

	for _, msg := range messagesOf(started.work.job.listen()) {
		started = updated(started, msg)
	}

	for _, width := range []int{50, 160, 100} {
		got := resized(started, width, 24)

		assertFits(t, got, width, 24)
		mustSay(t, got, "35 %", "█")
	}
}

func TestVersions_KeepsTheCursorInSightWithThirtyVersions(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, crowdedScene())
	open := versionsOpen(t, m, 80, 24)

	for _, keys := range [][]string{nil, {"end"}, {"pgdown"}, {"pgdown", "pgdown"}, {"down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down"}, {"end", "home"}, {"end", "up", "up"}} {
		got := pressed(t, open, keys...)
		lines := shown(got)

		if !strings.Contains(strings.Join(lines, "\n"), "›") {
			t.Errorf("after %v the cursor is not in sight:\n%s", keys, got.View().Content)
		}

		// The footer takes a second row at 80 columns when it names the keys that
		// scroll, so the rule is what holds the end of the screen.
		if rule := ruleOf(lines); len(lines) != 24 || rule < 1 || lines[rule-1] != "" || lines[len(lines)-1] == "" {
			t.Errorf("after %v the screen does not end with an empty row, the rule and the footer in 24 rows:\n%s", keys, got.View().Content)
		}
	}
}

func TestVersions_ListsWhatIsInstalledWhenTheIndexIsDown(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	m.server.Fail("releases/", phpbuildtest.ServerError)

	got := versionsOpen(t, m, 80, 24)

	mustSay(t, got, "› ● 8.5", "ACTIVA", "● 8.4", "instalada", "No se pudo descargar", "Revisa la conexión a internet")
}
