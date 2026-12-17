package screen

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/i18n"
)

// readyScene is the machine of the project where nothing is left to turn on: the
// global layer has gd and intl too.
func readyScene() scene {
	s := projectScene()
	s.global = append(slices.Clone(s.global), "gd", "intl")

	return s
}

// refusedScene is the machine of a project that asks for a PHP that the active
// one is not: 8.6, which is published and not installed.
func refusedScene() scene {
	s := projectScene()
	s.manifest = `{"name": "acme/tienda-api", "require": {"php": "^8.6", "ext-gd": "*", "ext-intl": "*"}}`
	s.lock = ""

	return s
}

// offScene is the machine where the layer of 8.5 turns off gd, which the global
// layer turns on.
func offScene() scene {
	s := readyScene()
	s.offIn = map[string][]string{"8.5": {"gd"}}

	return s
}

// bareScene is the machine of a project with no PHP installed at all.
func bareScene() scene {
	s := projectScene()
	s.installed = map[string]string{}
	s.active = ""

	return s
}

// manyScene is the machine of a project that asks for thirty extensions, all of
// which have a DLL and none of which is on.
func manyScene() scene {
	s := projectScene()
	s.global, s.lock = nil, ""
	s.dlls = nil

	asks := make([]string, 0, 30)
	for i := range 30 {
		name := fmt.Sprintf("ext%02d", i)
		s.dlls = append(s.dlls, name)
		asks = append(asks, fmt.Sprintf("%q: \"*\"", "ext-"+name))
	}

	s.manifest = `{"name": "acme/tienda-api", "require": {"php": "^8.3", ` + strings.Join(asks, ", ") + `}}`

	return s
}

// withNoProject gives the machine a working folder with no composer.json and no
// composer.lock.
func withNoProject(t *testing.T, m *machine) {
	t.Helper()

	m.options.Dir = t.TempDir()
}

// withBrokenProject gives the machine a working folder whose composer.json is
// not JSON.
func withBrokenProject(t *testing.T, m *machine) {
	t.Helper()

	m.options.Dir = projectFolder(t, `{"name": `)
}

// projectRows is how many rows the terminal of the goldens of the tab Project has.
const projectRows = 24

// projectLooksOf compares the tab Project in a terminal of width columns and
// projectRows rows, after keys, with the golden file of each look, on the machine
// of s that with changes.
func projectLooksOf(t *testing.T, s scene, width int, keys []string, with ...func(*testing.T, *machine)) {
	t.Helper()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
		t.Helper()

		m := newMachine(t, look.Lang, s)
		m.options.Color = look.Color

		for _, change := range with {
			change(t, &m)
		}

		return pressed(t, projectOpen(t, m, width, projectRows), keys...).View().Content
	})
}

func TestProject_ShowsEveryKindOfMachine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		scene scene
		with  []func(*testing.T, *machine)
	}{
		{name: "something_to_turn_on", scene: projectScene()},
		{name: "nothing_to_turn_on", scene: readyScene()},
		{name: "an_extension_off_in_the_version", scene: offScene()},
		{name: "php_that_the_project_does_not_admit", scene: refusedScene()},
		{name: "no_php_installed", scene: bareScene()},
		{name: "no_project", scene: projectScene(), with: []func(*testing.T, *machine){withNoProject}},
		{name: "a_composer_json_that_is_not_json", scene: projectScene(), with: []func(*testing.T, *machine){withBrokenProject}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			projectLooksOf(t, tt.scene, 80, nil, tt.with...)
		})
	}
}

func TestProject_ShowsWhatTheKeysDoToTheBox(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		scene scene
		keys  []string
	}{
		{name: "one_extension_unmarked", scene: projectScene(), keys: []string{"space"}},
		{name: "every_one_unmarked", scene: projectScene(), keys: []string{"space", "down", "space"}},
		{name: "all_marked_again", scene: projectScene(), keys: []string{"space", "down", "space", "a"}},
		{name: "the_cursor_on_one_that_is_in_pecl", scene: projectScene(), keys: []string{"end"}},
		{name: "the_choice_of_php_left_with_esc", scene: projectScene(), keys: []string{"space", "v", "esc"}},
		{name: "the_choice_of_php_of_a_project_that_refuses_the_php", scene: refusedScene(), keys: []string{"esc"}},
		{name: "the_list_of_keys", scene: projectScene(), keys: []string{"?"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			projectLooksOf(t, tt.scene, 80, tt.keys)
		})
	}
}

func TestProject_ShowsTheInstallOfThePHPInEveryLook(t *testing.T) {
	t.Parallel()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
		t.Helper()

		m := newMachine(t, look.Lang, projectScene())
		m.options.Color = look.Color

		started, _ := pressed(t, projectOpen(t, m, 80, 24), "v").step(press("enter"))
		m.feed.Report(download.Progress{URL: "php-8.3.37-nts-Win32-vs17-x64.zip", Received: 35, Total: 100})

		for _, msg := range messagesOf(started.work.job.listen()) {
			started = updated(started, msg)
		}

		return started.View().Content
	})
}

func TestProject_FitsTheTerminalAtEveryWidth(t *testing.T) {
	t.Parallel()

	for _, width := range []int{50, 80, 160} {
		for name, keys := range map[string][]string{
			"the_extensions":    nil,
			"the_choice_of_php": {"v"},
			"the_list_of_keys":  {"?"},
		} {
			t.Run(fmt.Sprintf("%d_columns_%s", width, name), func(t *testing.T) {
				t.Parallel()

				projectLooksOf(t, projectScene(), width, keys)
			})
		}

		t.Run(fmt.Sprintf("%d_columns_no_project", width), func(t *testing.T) {
			t.Parallel()

			projectLooksOf(t, projectScene(), width, nil, withNoProject)
		})

		t.Run(fmt.Sprintf("%d_columns_a_composer_json_that_is_not_json", width), func(t *testing.T) {
			t.Parallel()

			projectLooksOf(t, projectScene(), width, nil, withBrokenProject)
		})
	}
}

func TestProject_NoLineIsWiderThanTheTerminal(t *testing.T) {
	t.Parallel()

	for _, width := range []int{50, 80, 160} {
		for _, lang := range []i18n.Lang{spanish, i18n.English} {
			t.Run(fmt.Sprintf("%d_columns_%s", width, lang), func(t *testing.T) {
				t.Parallel()

				for _, s := range []scene{projectScene(), readyScene(), offScene(), refusedScene(), bareScene()} {
					open := projectOpen(t, newMachine(t, lang, s), width, 24)

					for _, keys := range [][]string{nil, {"down"}, {"end"}, {"space"}, {"v"}, {"v", "down"}, {"?"}} {
						assertFits(t, pressed(t, open, keys...), width, 24)
					}
				}
			})
		}
	}
}

func TestProject_FollowsTheTerminalWhileItIsOpen(t *testing.T) {
	t.Parallel()

	for _, keys := range [][]string{{"down", "space"}, {"v"}} {
		for _, to := range []int{50, 160, 80} {
			t.Run(fmt.Sprintf("%s_to_%d_columns", strings.Join(keys, "_"), to), func(t *testing.T) {
				t.Parallel()

				open := pressed(t, projectOpen(t, newMachine(t, spanish, projectScene()), 100, 24), keys...)
				fresh := pressed(t, projectOpen(t, newMachine(t, spanish, projectScene()), to, 24), keys...)

				if got, want := resized(open, to, 24).View().Content, fresh.View().Content; got != want {
					t.Errorf("the screen resized to %d columns differs from one opened there:\n%s\n--- opened there:\n%s", to, got, want)
				}
			})
		}
	}
}

func TestProject_TheBarFollowsTheTerminalWhileAChangeRuns(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, projectScene())
	started, _ := pressed(t, projectOpen(t, m, 100, 24), "v").step(press("enter"))
	m.feed.Report(download.Progress{URL: "php-8.3.37-nts-Win32-vs17-x64.zip", Received: 35, Total: 100})

	for _, msg := range messagesOf(started.work.job.listen()) {
		started = updated(started, msg)
	}

	for _, width := range []int{50, 160, 100} {
		got := resized(started, width, 24)

		assertFits(t, got, width, 24)
		mustSay(t, got, "35 %")

		// At 50 columns the column of the state has no room for a cell, and says
		// the percentage alone.
		if bar := strings.Contains(on(got), "█"); bar != (width > 50) {
			t.Errorf("at %d columns the screen has a bar = %v, want %v:\n%s", width, bar, width > 50, got.View().Content)
		}
	}
}

func TestProject_KeepsTheCursorInSightWithThirtyExtensions(t *testing.T) {
	t.Parallel()

	open := projectOpen(t, newMachine(t, spanish, manyScene()), 80, 24)

	for _, keys := range [][]string{nil, {"end"}, {"pgdown"}, {"pgdown", "pgdown"}, {"end", "home"}, {"end", "up", "up"}, {"down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down", "down"}} {
		got := pressed(t, open, keys...)
		lines := shown(got)

		if !strings.Contains(strings.Join(lines, "\n"), "›") {
			t.Errorf("after %v the cursor is not in sight:\n%s", keys, got.View().Content)
		}

		assertFits(t, got, 80, 24)
	}
}
