package doctor

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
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
		pass("php_ini_edited", say("php_ini_edited_ok")),
		skip("project_extensions", say("no_project")),
		pass("home_access", say("home_access_ok")),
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
	report.Checks[5] = problem("php_ini_edited", say("php_ini_edited", "8.4, 8.5"), say("php_ini_edited_hint"), nil).withDatum(value("8.4, 8.5"))
	report.Checks[6] = problem("project_extensions", say("project_extensions_both", "8.5", "gd, intl", "redis"), say("project_extensions_both_hint"), nil)
	report.Checks[7] = problem("home_access", say("home_access_open", folderOf, "Everyone (S-1-1-0)"), say("home_access_open_hint", folderOf, folderOf, "S-1-5-21-1"), nil).
		withSteps(say("home_access_open_reset", folderOf), say("home_access_open_inherit", folderOf, "S-1-5-21-1"))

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
		skip("php_ini_edited", say("no_versions")),
		skip("project_extensions", say("no_project")),
		skip("home_access", say("no_home")),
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
