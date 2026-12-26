package screen

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/doctor"
	"github.com/joalvm/phpv/internal/i18n"
)

// spanish is the language of the screens that the owner approved.
const spanish = i18n.Lang("es")

// doctorFunc is a Doctor that finds what its function returns.
type doctorFunc func(ctx context.Context) doctor.Report

// Run returns what the function finds.
func (f doctorFunc) Run(ctx context.Context) doctor.Report {
	return f(ctx)
}

// finding returns a Doctor that always finds report.
func finding(report doctor.Report) doctorFunc {
	return func(context.Context) doctor.Report { return report }
}

// said returns the text doctor.<name> with its arguments.
func said(name string, args ...any) doctor.Text {
	return doctor.Text{Key: "doctor." + name, Args: args}
}

// counting returns the text doctor.<name> that counts n things.
func counting(name string, n int, args ...any) doctor.Text {
	return doctor.Text{Key: "doctor." + name, Args: args, Counted: true, Count: n}
}

// valueOf returns the datum that shows v, a path or a number of the machine.
func valueOf(v string) doctor.Text {
	text := console.Value(v)

	return doctor.Text{Key: text.Key, Args: text.Args}
}

// passed returns the result of a check that found nothing wrong.
func passed(id string, datum doctor.Text) doctor.Result {
	return doctor.Result{ID: id, Status: doctor.StatusOK, Datum: datum}
}

// reportWith returns the report of a machine where every check passes but the
// project one, which is project.
func reportWith(project doctor.Result) doctor.Report {
	return doctor.Report{Checks: []doctor.Result{
		passed("php_in_path", valueOf(`phpv\current\php.exe`)),
		passed("composer_in_path", valueOf(`phpv\bin\composer.exe`)),
		passed("launcher", said("launcher_ok_datum")),
		passed("versions", counting("versions_ok_count", 2, 2)),
		passed("vc_runtime", valueOf("14.50")),
		passed("php_ini_read", valueOf(`versions\8.5\php.ini`)),
		passed("php_ini_current", said("php_ini_current_ok_datum")),
		passed("php_ini_edited", said("php_ini_edited_ok_datum")),
		project,
		passed("home_access", said("home_access_ok_datum")),
	}}
}

// soundReport is a machine with no problem, in a folder with no project.
func soundReport() doctor.Report {
	return reportWith(doctor.Result{ID: "project_extensions", Status: doctor.StatusSkipped, Datum: said("no_project_datum")})
}

// missingExtensions is the check of a project that asks for gd, intl and
// redis, where redis has no DLL.
func missingExtensions() doctor.Result {
	project := console.Text{Key: "screen.tab_project"}

	return doctor.Result{
		ID: "project_extensions", Status: doctor.StatusProblem,
		Datum: counting("project_extensions_names", 3, console.Names([]string{"gd", "intl", "redis"})),
		Short: counting("project_extensions_count", 3, 3),
		Ways:  []doctor.Text{counting("way_turn_on", 2, project), counting("way_pecl", 1, "redis")},
	}
}

// brokenReport has two problems whose way out wraps in 79 columns.
func brokenReport() doctor.Report {
	project := console.Text{Key: "screen.tab_project"}
	report := reportWith(doctor.Result{
		ID: "project_extensions", Status: doctor.StatusProblem,
		Datum: counting("project_extensions_names", 2, console.Names([]string{"redis", "xdebug"})),
		Short: counting("project_extensions_count", 2, 2),
		Ways:  []doctor.Text{counting("way_pecl", 2, "redis and xdebug"), counting("way_dll", 2, "8.5", project)},
	})

	report.Checks[0] = doctor.Result{
		ID: "php_in_path", Status: doctor.StatusProblem,
		Datum: said("php_in_path_other_datum"),
		Hint:  said("php_in_path_other_hint"),
	}

	return report
}

// unfinishedReport is a machine where a check could not run.
func unfinishedReport() doctor.Report {
	report := soundReport()
	report.Checks[4] = doctor.Result{
		ID: "php_ini_read", Status: doctor.StatusProblem,
		Datum: said("could_not_check"), Err: errors.New("the registry is unreadable"),
	}

	return report
}

// bodyOf returns the rows between the tabs and the footer, which starts with
// an empty row and the rule.
func bodyOf(m Model) []string {
	lines := shown(m)

	return lines[4 : ruleOf(lines)-1]
}

// ruleOf returns the index of the rule of the footer in the lines of the
// screen.
func ruleOf(lines []string) int {
	return slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "  ─") })
}

// reportOf returns the rows that the tab fills in a terminal as tall as it
// needs: the rows of bodyOf without the empty ones at the end.
func reportOf(m Model) []string {
	body := bodyOf(m)

	for len(body) > 0 && body[len(body)-1] == "" {
		body = body[:len(body)-1]
	}

	return body
}

func TestDiagnosis_ShowsTheScreenThatTheOwnerApproved(t *testing.T) {
	t.Parallel()

	f := newFixture(t, spanish)
	f.options.Color = true
	f.options.Dir = projectFolder(t, `{"name": "acme/tienda-api"}`)
	f.options.Doctor = finding(reportWith(missingExtensions()))

	// The drawing is 26 rows tall.
	consoletest.Screen(t, "screen-diagnosis", pressed(t, f.opened(t, 80, 26), "5").View().Content)
}

func TestDiagnosis_ShowsTheReportOfEveryKindOfMachine(t *testing.T) {
	t.Parallel()

	reports := map[string]doctor.Report{
		"no_problem":                   soundReport(),
		"two_problems_whose_ways_wrap": brokenReport(),
		"a_check_that_could_not_run":   unfinishedReport(),
	}

	for name, report := range reports {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
				t.Helper()

				f := newFixture(t, look.Lang)
				f.options.Color = look.Color
				f.options.Doctor = finding(report)

				return pressed(t, f.opened(t, 80, 40), "5").View().Content
			})
		})
	}
}

func TestDiagnosis_TheListOfKeysNamesTheKeysOfTheTab(t *testing.T) {
	t.Parallel()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
		t.Helper()

		f := newFixture(t, look.Lang)
		f.options.Color = look.Color

		return pressed(t, f.on(t, Diagnosis), "?").View().Content
	})
}

func TestDiagnosis_TheBodyHasTheLinesThatDoctorScreenPrints(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		report doctor.Report

		// columns are those of the terminal.
		columns int
	}{
		"no_problem":               {report: soundReport(), columns: 100},
		"problems":                 {report: brokenReport(), columns: 100},
		"problems_in_a_narrow_one": {report: brokenReport(), columns: 64},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, i18n.English)
			f.options.Doctor = finding(tc.report)

			var out bytes.Buffer

			texts := console.New(console.Options{Stdout: &out, Stderr: io.Discard, Translator: f.options.Translator, Width: func() int { return tc.columns }})
			if err := doctor.Screen(texts, f.options.Translator, f.options.Errors, tc.report); err != nil {
				t.Fatalf("doctor.Screen() error = %v", err)
			}

			want := strings.Split(strings.TrimSuffix(strings.TrimPrefix(out.String(), "\n"), "\n"), "\n")
			for i, line := range want {
				want[i] = strings.TrimRight(line, " ")
			}

			if diff := cmp.Diff(want, reportOf(pressed(t, f.opened(t, tc.columns, 60), "5"))); diff != "" {
				t.Errorf("the tab differs from what doctor.Screen prints (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDiagnosis_EveryRowCanBeReachedAndNoRowIsDrawnOverTheFooter(t *testing.T) {
	t.Parallel()

	const height = 10

	for _, width := range []int{80, 50} {
		t.Run(fmt.Sprintf("%d_columns", width), func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, i18n.English)
			f.options.Doctor = finding(brokenReport())

			want := reportOf(pressed(t, f.opened(t, width, 200), "5"))
			m := pressed(t, f.opened(t, width, height), "5")
			got := bodyOf(m)
			room := len(got)

			if len(want) <= room {
				t.Fatalf("the report has %d rows and the room is %d: it does not need to scroll", len(want), room)
			}

			assertFooter(t, m, height)

			for range len(want) - room {
				m = pressed(t, m, "down")
				assertFooter(t, m, height)

				got = append(got, shown(m)[4+room-1])
			}

			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("the rows that down shows, one after another, differ from the report (-want +got):\n%s", diff)
			}
		})
	}
}

// assertFooter fails when the screen does not have height rows, the last of
// them the empty row, the rule and the keys, which name the ones that scroll.
func assertFooter(t *testing.T, m Model, height int) {
	t.Helper()

	lines := shown(m)
	if len(lines) != height {
		t.Fatalf("the screen has %d rows, want %d", len(lines), height)
	}

	rule := ruleOf(lines)
	if rule < 1 || lines[rule-1] != "" || rule+1 >= height || !strings.HasPrefix(lines[rule+1], "  ↑↓ move  r check again") {
		t.Errorf("the last rows are not the empty row, the rule and the footer:\n%s", strings.Join(lines, "\n"))
	}
}

func TestDiagnosis_TheKeysOfScrollingGoToTheTopTheBottomAndAPage(t *testing.T) {
	t.Parallel()

	const height = 10

	f := newFixture(t, i18n.English)
	f.options.Doctor = finding(brokenReport())

	want := reportOf(pressed(t, f.opened(t, 80, 200), "5"))
	room := height - 4 - 3
	last := len(want) - room
	page := room - 1

	tests := []struct {
		name string
		keys []string
		top  int
	}{
		{"up at the top stays", []string{"up"}, 0},
		{"end goes to the last row", []string{"end"}, last},
		{"down at the bottom stays", []string{"end", "down"}, last},
		{"home goes back to the first row", []string{"end", "home"}, 0},
		{"pgdown goes a page down", []string{"pgdown"}, page},
		{"pgdown at the bottom stays", []string{"end", "pgdown"}, last},
		{"pgup goes a page up", []string{"end", "pgup"}, last - page},
		{"pgup at the top stays", []string{"pgup"}, 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			m := pressed(t, f.opened(t, 80, height), append([]string{"5"}, test.keys...)...)
			if diff := cmp.Diff(want[test.top:test.top+room], bodyOf(m)); diff != "" {
				t.Errorf("after %v the rows differ from those from row %d (-want +got):\n%s", test.keys, test.top, diff)
			}
		})
	}
}

func TestDiagnosis_NoKeyOfTheTabReachesTheMatrix(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	m := pressed(t, f.on(t, Extensions), "space", "5", "space", "ctrl+s", "down", "enter")
	if got := m.pending(); got != 1 || m.working() {
		t.Errorf("after space, 5, space, ctrl+s, down and enter: pending = %d, busy = %v, want 1 and false", got, m.working())
	}
}

func TestDiagnosis_TheListOfKeysIsWhatTheTabHas(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)
	m := pressed(t, f.on(t, Diagnosis), "?")

	got := text(m)

	for _, want := range []string{"↑ ↓", "pgup pgdown", "home end", "check this machine again"} {
		if !strings.Contains(got, want) {
			t.Errorf("the list of keys of the diagnosis lacks %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "search by name") {
		t.Errorf("the list of keys of the diagnosis holds a key of the matrix:\n%s", got)
	}
}
