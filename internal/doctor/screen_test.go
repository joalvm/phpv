package doctor

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
)

// folderOf returns the phpv folder of the machine that the reports of these
// tests stand for.
const folderOf = `C:\Users\ana\AppData\Local\phpv`

// soundReport is a machine where every check passes but the project one,
// which has nothing to read.
func soundReport() Report {
	return Report{Checks: []Result{
		pass("php_in_path", say("php_in_path_ok", folderOf+`\current\php.exe`)).withDatum(value(`phpv\current\php.exe`)),
		pass("composer_in_path", say("composer_in_path_ok", folderOf+`\bin\composer.exe`)).withDatum(value(`phpv\bin\composer.exe`)),
		pass("launcher", say("launcher_ok", "v0.3.0")),
		pass("vc_runtime", say("vc_runtime_ok", "14.50")).withDatum(value("14.50")),
		pass("php_ini_read", say("php_ini_read_ok", folderOf+`\versions\8.5\php.ini`)).withDatum(value(`versions\8.5\php.ini`)),
		pass("php_ini_current", say("php_ini_current_ok")),
		pass("php_ini_edited", say("php_ini_edited_ok")),
		skip("project_extensions", say("no_project")),
		pass("home_access", say("home_access_ok")),
		pass("versions", say("versions_ok")).withDatum(counted("versions_ok_count", 2, 2)),
	}}
}

// otherPHPReport is soundReport with another PHP before the one of phpv.
func otherPHPReport() Report {
	report := soundReport()
	report.Checks[0] = problem("php_in_path", say("php_in_path_other", `C:\xampp\php\php.exe`), say("php_in_path_other_hint"), []string{`C:\xampp\php\php.exe`}).
		withSteps(say("php_in_path_other_fix_program", `C:\xampp\php`, "XAMPP"))

	return report
}

// brokenReport has a problem in every section, and a check that could not run.
func brokenReport() Report {
	report := otherPHPReport()
	report.Checks[1] = problem("composer_in_path", say("composer_in_path_none", folderOf+`\bin\composer.exe`), say("composer_in_path_none_setup"), nil)
	report.Checks[2] = problem("launcher", say("launcher_stale", folderOf+`\bin\composer.version`, "v0.2.0", "v0.3.0"), say("launcher_hint"), nil)
	report.Checks[3] = problem("vc_runtime", say("vc_runtime_old", "14.38", "14.40", "8.4, 8.5"), say("vc_runtime_hint", "https://aka.ms/vs/17/release/vc_redist.x64.exe"), nil).
		withDatum(say("vc_runtime_old_datum", "14.38"))
	report.Checks[4] = failed("php_ini_read", errors.New("the registry is unreadable"))
	report.Checks[6] = problem("php_ini_edited", say("php_ini_edited", "8.4, 8.5"), say("php_ini_edited_hint"), nil).withDatum(value("8.4, 8.5"))
	report.Checks[7] = judgeExtensions("project_extensions", "8.5", []string{"gd", "intl"}, []string{"redis"})
	report.Checks[8] = problem("home_access", say("home_access_open", folderOf, "Everyone (S-1-1-0)"), say("home_access_open_hint", folderOf, folderOf, "S-1-5-21-1"), nil).
		withSteps(say("home_access_open_reset", folderOf), say("home_access_open_inherit", folderOf, "S-1-5-21-1"))
	report.Checks[9] = damagedVersions("versions", []home.DamagedVersion{{Minor: "8.3"}, {Minor: "8.4"}})

	return report
}

// peclReport is soundReport with a project that asks for two extensions that
// have no DLL.
func peclReport() Report {
	report := soundReport()
	report.Checks[7] = judgeExtensions("project_extensions", "8.5", nil, []string{"redis", "xdebug"})

	return report
}

// skippedReport is a machine with no PHP, no launcher and no project.
func skippedReport() Report {
	return Report{Checks: []Result{
		skip("php_in_path", say("no_active_version")),
		skip("composer_in_path", say("no_launcher")),
		skip("launcher", say("not_a_release", "(devel)")),
		skip("vc_runtime", say("no_versions")),
		skip("php_ini_read", say("no_active_version")),
		skip("php_ini_current", say("no_versions")),
		skip("php_ini_edited", say("no_versions")),
		skip("project_extensions", say("no_project")),
		skip("home_access", say("no_home")),
		skip("versions", say("no_versions")),
	}}
}

func TestPrint_ShowsEachSectionAndTheProblemOfThePath(t *testing.T) {
	t.Parallel()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, l consoletest.Look) string {
		t.Helper()

		return printed(t, l, otherPHPReport())
	})
}

func TestScreen_Doctor(t *testing.T) {
	t.Parallel()

	consoletest.Screen(t, "doctor", printed(t, consoletest.Look{Lang: "es", Color: true}, otherPHPReport()))
}

func TestPrint_ShowsTheReportOfEveryKindOfMachineInEnglish(t *testing.T) {
	t.Parallel()

	tests := map[string]Report{
		"no_problem":          soundReport(),
		"every_problem":       brokenReport(),
		"every_check_skipped": skippedReport(),
		"one_problem":         otherPHPReport(),
	}

	for name, report := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			consoletest.EachLook(t, consoletest.Looks()[:1], func(t *testing.T, l consoletest.Look) string {
				t.Helper()

				return printed(t, l, report)
			})
		})
	}
}

func TestPrint_ShowsEveryProblemInSpanish(t *testing.T) {
	t.Parallel()

	consoletest.EachLook(t, consoletest.Looks()[2:], func(t *testing.T, l consoletest.Look) string {
		t.Helper()

		return printed(t, l, brokenReport())
	})
}

func TestSections_HoldEveryCheckOfARunOnceAndInTheOrderOfTheScreen(t *testing.T) {
	t.Parallel()

	report := newFixture(t).service().Run(context.Background())

	var ran []string
	for _, check := range report.Checks {
		ran = append(ran, check.ID)
	}

	var shown []string
	for _, section := range sections() {
		shown = append(shown, section.ids...)
	}

	slices.Sort(ran)
	slices.Sort(shown)

	if diff := cmp.Diff(ran, shown); diff != "" {
		t.Errorf("the sections of the screen differ from the checks of Run (-run +screen):\n%s", diff)
	}
}

func TestLeader_NoLineOfFixedTextsIsWiderThanTheTerminal(t *testing.T) {
	t.Parallel()

	const columns = 79

	for _, l := range consoletest.Looks() {
		if l.Color {
			continue
		}

		t.Run(string(l.Lang), func(t *testing.T) {
			t.Parallel()

			for _, result := range everyLineOfFixedTexts() {
				c, stdout, _ := commandsIn(t, l)
				if err := c.out.Leader(c.leader(result)); err != nil {
					t.Fatal(err)
				}

				line := strings.TrimSpace(stdout.String())
				if width := utf8.RuneCountInString(line); width > columns {
					t.Errorf("the line of %s with %s as %v is %d columns wide, want at most %d:\n%s",
						result.ID, result.Datum.Key, result.Status, width, columns, line)
				}
			}
		})
	}
}

// everyLineOfFixedTexts returns a result for each name of a check, each
// datum of a fixed text and each status: the lines that phpv doctor can print
// with no value of the machine in them.
func everyLineOfFixedTexts() []Result {
	var results []Result

	for _, section := range sections() {
		for _, id := range section.ids {
			for _, stem := range datumStems() {
				datum := say(stem + "_datum")
				if stem == "vc_runtime_old" {
					datum = say(stem+"_datum", "14.38")
				}

				for _, status := range []Status{StatusOK, StatusProblem, StatusSkipped} {
					results = append(results, Result{ID: id, Status: status, Datum: datum})
				}
			}
		}
	}

	return results
}

// shownOnScreen returns what the tab of diagnosis shows of report in look l.
func shownOnScreen(t *testing.T, l consoletest.Look, report Report) string {
	t.Helper()

	c, stdout, _ := commandsIn(t, l)
	if err := Screen(c.out, c.texts, c.errors, report); err != nil {
		t.Fatalf("Screen(%+v) error = %v", report, err)
	}

	return stdout.String()
}

// blocksOf returns the blocks that out prints, which an empty line separates.
func blocksOf(out string) []string {
	return strings.Split(strings.Trim(out, "\n"), "\n\n")
}

func TestScreen_ShowsTheWayOutOfEveryProblemOnItsOwnLine(t *testing.T) {
	t.Parallel()

	tests := map[string]Report{
		"every_problem":                  brokenReport(),
		"extensions_that_have_no_dll":    peclReport(),
		"one_problem_a_command_fixes":    otherPHPReport(),
		"no_problem_and_a_skipped_check": skippedReport(),
	}

	for name, report := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, l consoletest.Look) string {
				t.Helper()

				return shownOnScreen(t, l, report)
			})
		})
	}
}

func TestScreen_PrintsTheSectionsAndTheLastBlockOfPhpvDoctorLineForLine(t *testing.T) {
	t.Parallel()

	reports := map[string]Report{"every_problem": brokenReport(), "one_problem": otherPHPReport(), "no_problem": soundReport(), "skipped": skippedReport()}

	for name, report := range reports {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for _, l := range consoletest.Looks() {
				assertSameBlocks(t, l, report)
			}
		})
	}
}

// assertSameBlocks fails when phpv doctor and the screen do not print the
// same sections of report in look l, and, for a report with no problem, the
// same last block.
func assertSameBlocks(t *testing.T, l consoletest.Look, report Report) {
	t.Helper()

	c, stdout, _ := commandsIn(t, l)
	if err := c.screen(report); err != nil {
		t.Fatalf("screen() error = %v", err)
	}

	command, onScreen := blocksOf(stdout.String()), blocksOf(shownOnScreen(t, l, report))
	count := len(sections())

	// The command opens with its topic, which the screen leaves out.
	if diff := cmp.Diff(command[1:1+count], onScreen[:count]); diff != "" {
		t.Errorf("the sections of the screen and of phpv doctor in %s (-command +screen):\n%s", l.Name, diff)
	}

	if report.Problems() == 0 && command[len(command)-1] != onScreen[len(onScreen)-1] {
		t.Errorf("the last block with no problem in %s: the screen has %q, phpv doctor %q", l.Name, onScreen[len(onScreen)-1], command[len(command)-1])
	}
}

func TestLeader_NamesTheExtensionsThatPHPDoesNotLoadOrCountsThemWhenTheLineHasNoRoom(t *testing.T) {
	t.Parallel()

	names := []string{"redis", "gd", "intl"}

	tests := []struct {
		name    string
		names   []string
		columns int
		en      string
		es      string
	}{
		{name: "one", names: names[:1], columns: 80, en: "redis is missing PROBLEM", es: "falta redis PROBLEMA"},
		{name: "in_the_order_of_their_names", names: names, columns: 80, en: "gd, intl and redis are missing PROBLEM", es: "faltan gd, intl y redis PROBLEMA"},
		{name: "in_a_narrow_terminal", names: names, columns: 44, en: "3 missing PROBLEM", es: "faltan 3 PROBLEMA"},
		{name: "too_many_for_80_columns", names: slices.Repeat(names, 4), columns: 80, en: "12 missing PROBLEM", es: "faltan 12 PROBLEMA"},
		{
			name: "that_a_wide_terminal_holds", names: slices.Repeat(names, 4), columns: 120,
			en: "gd, gd, gd, gd, intl, intl, intl, intl, redis, redis, redis and redis are missing PROBLEM",
			es: "faltan gd, gd, gd, gd, intl, intl, intl, intl, redis, redis, redis y redis PROBLEMA",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for lang, want := range map[i18n.Lang]string{i18n.English: tc.en, "es": tc.es} {
				c, _, _ := commandsIn(t, consoletest.Look{Lang: lang})

				var stdout bytes.Buffer

				c.out = console.New(console.Options{Stdout: &stdout, Translator: c.texts, Width: func() int { return tc.columns }})

				result := Result{ID: "project_extensions", Status: StatusProblem}.naming(tc.names)
				if err := c.out.Leader(c.leader(result)); err != nil {
					t.Fatal(err)
				}

				line := strings.Trim(stdout.String(), "\n")
				if !strings.HasSuffix(line, ". "+want) || console.Width(line) != tc.columns-1 {
					t.Errorf("the line in a terminal of %d columns in %s = %q, want %d columns that end in %q", tc.columns, lang, line, tc.columns-1, want)
				}
			}
		})
	}
}
