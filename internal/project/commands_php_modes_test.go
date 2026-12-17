package project

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// keepFixture is a machine whose 8.5 is active and whose 8.4 is installed, over
// a downloads.php.net that publishes 8.5, 8.4 and 8.3. Every build has the DLL
// of gd.
func keepFixture(t *testing.T) (machine, *phpbuildtest.Server) {
	t.Helper()

	dlls := []string{"gd"}
	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: dlls}, "8.4": {patch: "8.4.28", dlls: dlls}})
	m, server := m.serve(t, publishedAll(t, dlls, "8.5.13", "8.4.28", "8.3.37")...)
	server.SetSupport(t, map[string]string{"8.5": "stable", "8.4": "stable", "8.3": "stable"})

	return m, server
}

// projectThatAsks returns a project that asks for php and for gd.
func projectThatAsks(t *testing.T, php string) string {
	t.Helper()

	return projectIn(t, "app", composerWith("acme/app", php, "gd"), "")
}

func TestSync_ChangesThePHPWithoutAUserOnlyWhenYesAsksForIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		php  string
		args []string
		// active is the PHP that is active after the run, and done what the run
		// says that it did, when it did.
		active string
		done   string
	}{
		{name: "yes_with_a_php_that_meets_the_project", php: "^8.3", args: []string{"sync", "--yes"}, active: "8.5"},
		{name: "yes_with_a_php_that_does_not", php: "<8.5", args: []string{"sync", "--yes"}, active: "8.4", done: "DONE PHP 8.4.28 active."},
		{name: "yes_and_json_with_a_php_that_does_not", php: "<8.5", args: []string{"sync", "--yes", "--json"}, active: "8.4"},
		{name: "yes_and_dry_run", php: "<8.5", args: []string{"sync", "--yes", "--dry-run"}, active: "8.5"},
		{name: "yes_and_the_version_of_the_flag", php: "<8.5", args: []string{"sync", "--yes", "--php", "8.4"}, active: "8.5"},
		{name: "json_without_yes", php: "<8.5", args: []string{"sync", "--json"}, active: "8.5"},
		{name: "no_one_to_ask", php: "<8.5", args: []string{"sync"}, active: "8.5"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, _ := keepFixture(t)
			got := m.run(t, english(), projectThatAsks(t, tc.php), tc.args...)
			installed, active := installedAndActive(t, m)

			if active != tc.active || !slices.Equal(installed, []string{"8.4", "8.5"}) {
				t.Errorf("phpv %v: active %q, installed %v, want %q and 8.4 and 8.5\n%s", tc.args, active, installed, tc.active, consoletest.Shown(got.shown()))
			}

			if says := consoletest.Collapsed(got.shown()); tc.done != "" && !strings.Contains(says, tc.done) {
				t.Errorf("phpv %v showed:\n%s\nwant it to say %q", tc.args, consoletest.Shown(got.shown()), tc.done)
			}
		})
	}
}

func TestSync_GoesOnWithTheActivePHPWhenNoVersionMeetsTheProject(t *testing.T) {
	t.Parallel()

	for _, php := range []string{">=9.0", "<7.0"} {
		t.Run(php, func(t *testing.T) {
			t.Parallel()

			m, _ := keepFixture(t)
			got := m.run(t, english(), projectThatAsks(t, php), "sync", "--yes")
			_, active := installedAndActive(t, m)
			shown := consoletest.Collapsed(got.shown())

			if want := "WARNING No PHP version meets " + php + "."; got.code != 0 || active != "8.5" || !strings.Contains(shown, want) {
				t.Errorf("phpv sync --yes for php %s: exit code %d, active %q, showed:\n%s\nwant 0, 8.5 and %q", php, got.code, active, consoletest.Shown(got.shown()), want)
			}
		})
	}
}

func TestSync_EndsWithTheNoPHPForProjectErrorWhenNoVersionMeetsItAndNoneIsActive(t *testing.T) {
	t.Parallel()

	dlls := []string{"gd"}
	none, _ := newMachine(t, "", map[string]build{"8.4": {patch: "8.4.28", dlls: dlls}}).serve(t, publishedAll(t, dlls, "8.4.28")...)

	for _, php := range []string{">=9.0", "<7.0"} {
		t.Run(php, func(t *testing.T) {
			t.Parallel()

			got := none.run(t, english(), projectThatAsks(t, php), "sync", "--yes")
			shown := consoletest.Collapsed(got.shown())

			// The error says it, and no warning says it before.
			if want := "ERROR No PHP version meets " + php; got.code != 1 || !strings.Contains(shown, want) || strings.Count(shown, "No PHP version meets") != 1 {
				t.Errorf("phpv sync --yes for php %s with no active PHP: exit code %d, showed:\n%s\nwant 1 and %q once", php, got.code, consoletest.Shown(got.shown()), want)
			}
		})
	}
}

func TestSync_OffersTheInstalledVersionsWhenTheIndexCannotBeRead(t *testing.T) {
	t.Parallel()

	const unread = "WARNING phpv could not read the list of PHP versions that downloads.php.net publishes, "

	tests := []struct {
		name string
		// empty is a machine with no version installed, and none active.
		empty  bool
		php    string
		code   int
		active string
		says   string
	}{
		{name: "an_installed_version_meets_the_project", php: "<8.5", active: "8.4", says: unread + "so only the installed ones are offered."},
		{name: "no_version_is_a_row_and_one_is_active", php: ">=9.0", active: "8.5", says: unread + "and no installed one meets the project."},
		{name: "no_version_is_installed", empty: true, php: "^8.3", code: 1, says: "ERROR"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, _ := keepFixture(t)
			if tc.empty {
				m = newMachine(t, "", nil)
			}

			// Whatever the machine publishes, the list of releases is what fails.
			server := phpbuildtest.NewServer(t)
			server.Fail("releases/", phpbuildtest.ServerError)
			server.Fail("releases/releases.json", phpbuildtest.ServerError)
			m.versions = versionsOf(m.home, sourcesOf(server))

			got := m.run(t, english(), projectThatAsks(t, tc.php), "sync", "--yes")
			_, active := installedAndActive(t, m)

			if shown := consoletest.Collapsed(got.shown()); got.code != tc.code || active != tc.active || !strings.Contains(shown, tc.says) {
				t.Errorf("phpv sync --yes with the index down: exit code %d, active %q, showed:\n%s\nwant %d, %q and %q", got.code, active, consoletest.Shown(got.shown()), tc.code, tc.active, tc.says)
			}

			if tc.code != 0 {
				return
			}

			// The document says it too. The PHP already changed, so the project
			// asks for one that no version meets.
			document := decoded(t, m.run(t, english(), projectThatAsks(t, ">=9.0"), "sync", "--yes", "--json"))
			if want := []any{map[string]any{"code": "releases_unreadable", "name": "", "version": ""}}; !cmp.Equal(document["notices"], want) {
				t.Errorf("notices of phpv sync --yes --json with the index down = %v, want %v", document["notices"], want)
			}
		})
	}
}

func TestSync_TheBoxOfPHPSaysNothingOfSupportWhenThePHPProjectDoesNotSayIt(t *testing.T) {
	t.Parallel()

	m, server := keepFixture(t)
	server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

	user := m.sit(t, english(), projectThatAsks(t, "^8.3"), "sync")

	user.waitFor(changePHPKeys)
	user.press("v")
	user.waitFor(phpBoxKeys)

	if shown := user.screen(); !strings.Contains(shown, "PHP 8.3") || !strings.Contains(shown, "the lowest it asks for") || strings.Contains(shown, "WARNING") {
		t.Errorf("the box of PHP with the support document down showed:\n%s\nwant its three rows, the note of the lowest one, and no warning", shown)
	}

	user.press(keyEsc)
	user.waitFor(changePHPKeys)
	user.press(keyEsc)
	user.finish()
}

func TestSync_NeverOpensTheBoxOfPHPForAVersionThatTheFlagNames(t *testing.T) {
	t.Parallel()

	m, _ := keepFixture(t)
	user := m.sit(t, english(), projectThatAsks(t, "^8.5"), "sync", "--php", "8.4")

	user.waitFor(boxKeys)

	if shown := user.screen(); strings.Contains(shown, "change PHP") {
		t.Errorf("phpv sync --php 8.4 showed:\n%s\nwant no key that changes the PHP", shown)
	}

	user.press(keyEsc)
	user.finish()

	if _, active := installedAndActive(t, m); active != "8.5" {
		t.Errorf("the active PHP after phpv sync --php 8.4 = %q, want 8.5", active)
	}
}

func TestSync_AProjectThatAPackageRefusesOpensTheBoxOfPHPByItself(t *testing.T) {
	t.Parallel()

	m, _ := keepFixture(t)
	lock := `{"packages": [{"name": "acme/legacy", "require": {"php": "<8.5"}, "version": "1.0.0"}]}`
	dir := projectIn(t, "app", composerWith("acme/app", "^8.3", "gd"), lock)

	user := m.sit(t, english(), dir, "sync")

	user.waitFor("esc go on with PHP 8.5")

	shown := consoletest.Collapsed(user.screen())
	if want := "Active PHP 8.5.13 DOES NOT MEET"; !strings.Contains(shown, want) || !strings.Contains(shown, "acme/legacy asks for PHP <8.5") || regexp.MustCompile(`PHP 8\.5 8\.5\.13`).MatchString(shown) {
		t.Errorf("phpv sync with a package that refuses 8.5 showed:\n%s\nwant %q, the package, and 8.5 left out of the rows", user.screen(), want)
	}

	user.press(keyEnter)
	user.waitFor(boxKeys)
	user.press(keyEsc)
	user.finish()

	if _, active := installedAndActive(t, m); active != "8.4" {
		t.Errorf("the active PHP after taking the row where the cursor starts = %q, want 8.4, the newest that is installed", active)
	}
}

func TestSync_EscAtTheBoxOfPHPThatOpenedByItselfGoesOnWithTheActivePHP(t *testing.T) {
	t.Parallel()

	m, _ := keepFixture(t)
	user := m.sit(t, english(), projectThatAsks(t, "<8.5"), "sync")

	user.waitFor("esc go on with PHP 8.5")
	user.press(keyEsc)
	user.waitFor(boxKeys)
	user.press(keyEsc)

	if got := user.finish(); got.code != 0 {
		t.Errorf("phpv sync after esc at the box of PHP exit code = %d, want 0", got.code)
	}

	if _, active := installedAndActive(t, m); active != "8.5" {
		t.Errorf("the active PHP after esc at the box of PHP = %q, want 8.5", active)
	}
}

func TestSync_EscAtTheBoxOfPHPThatVOpenedGoesBackToTheMarks(t *testing.T) {
	t.Parallel()

	m, _ := keepFixture(t)
	user := m.sit(t, english(), projectIn(t, "app", composerWith("acme/app", "^8.3", "gd"), ""), "sync")

	user.waitFor(changePHPKeys)
	user.press(keySpace)
	user.waitFor("0 marked")
	user.press("v")
	user.waitFor(phpBoxKeys)
	user.press(keyEsc)
	user.waitFor("0 marked")
	user.press(keyEsc)
	user.finish()
}

func TestSync_AKeyThatEndsTheRunAtTheBoxOfPHPWritesNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		key  string
		// none is a machine with no PHP active.
		none   bool
		active string
	}{
		{name: "ctrl_c", key: keyCtrlC, active: "8.5"},
		{name: "esc_with_no_PHP_active", key: keyEsc, none: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, _ := keepFixture(t)
			if tc.none {
				m = newMachine(t, "", map[string]build{"8.4": {patch: "8.4.28", dlls: []string{"gd"}}})
			}

			user := m.sit(t, english(), projectThatAsks(t, "<8.5"), "sync")

			user.waitFor("Which PHP do you use in this project?")
			user.waitFor("enter use PHP 8.4")

			before := filesUnder(t, m.home.Root())

			user.press(tc.key)

			got := user.finish()
			_, active := installedAndActive(t, m)

			if got.code != 1 || active != tc.active {
				t.Errorf("phpv sync after %q at the box of PHP: exit code %d, active %q, want 1 and %q", tc.key, got.code, active, tc.active)
			}

			if diff := cmp.Diff(before, filesUnder(t, m.home.Root())); diff != "" {
				t.Errorf("the files of the phpv folder after %q at the box of PHP (-before +after):\n%s", tc.key, diff)
			}
		})
	}
}
