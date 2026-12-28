package project

import (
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
		{name: "yes_and_check", php: "<8.5", args: []string{"sync", "--yes", "--check"}, active: "8.5"},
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

func TestSync_StopsWhenNoVersionMeetsTheProject(t *testing.T) {
	t.Parallel()

	for _, php := range []string{">=9.0", "<7.0"} {
		t.Run(php, func(t *testing.T) {
			t.Parallel()

			m, _ := keepFixture(t)
			got := m.run(t, english(), projectThatAsks(t, php), "sync", "--yes")
			_, active := installedAndActive(t, m)
			shown := consoletest.Collapsed(got.shown())

			if want := "WARNING No PHP version meets " + php + "."; got.code != 1 || active != "8.5" || !strings.Contains(shown, want) {
				t.Errorf("phpv sync --yes for php %s: exit code %d, active %q, showed:\n%s\nwant 1, 8.5 and %q", php, got.code, active, consoletest.Shown(got.shown()), want)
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
		{name: "no_version_is_a_row_and_one_is_active", php: ">=9.0", code: 1, active: "8.5", says: unread + "and no installed one meets the project."},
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

			if tc.empty {
				return
			}

			// The document says it too. The PHP may have changed already, so the
			// project asks for one that no version meets.
			document := decoded(t, m.run(t, english(), projectThatAsks(t, ">=9.0"), "sync", "--yes", "--json"))
			if want := []any{map[string]any{"code": "releases_unreadable", "name": "", "version": ""}}; !cmp.Equal(document["notices"], want) {
				t.Errorf("notices of phpv sync --yes --json with the index down = %v, want %v", document["notices"], want)
			}
		})
	}
}

// publishedAll returns the builds of the patches as downloads.php.net serves
// them, each with the DLLs.
func publishedAll(t *testing.T, dlls []string, patches ...string) []phpbuildtest.Build {
	t.Helper()

	builds := make([]phpbuildtest.Build, 0, len(patches))
	for _, patch := range patches {
		builds = append(builds, published(t, patch, build{dlls: dlls}))
	}

	return builds
}

// installedAndActive returns the installed minor versions, sorted, and the
// active one.
func installedAndActive(t *testing.T, m machine) ([]string, string) {
	t.Helper()

	installed, err := m.home.Installed()
	if err != nil {
		t.Fatalf("list the installed versions: %v", err)
	}

	active, err := m.home.Active()
	if err != nil {
		t.Fatalf("read the active version: %v", err)
	}

	return installed, active
}
