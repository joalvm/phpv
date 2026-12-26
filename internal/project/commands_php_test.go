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

// What the English box of PHP says, which a test waits for before it presses a
// key, and what the box of extensions says that the box of PHP does not.
const (
	phpBoxKeys    = "esc back"
	changePHPKeys = "v change PHP"
)

// phpFixture is a machine whose 8.5 is active, with 8.4 installed and 8.2
// installed with a patch that is too old for a project of >=8.2.10, over a
// downloads.php.net that publishes 8.6 down to 8.2. Every build has the DLL of
// gd.
func phpFixture(t *testing.T) (machine, *phpbuildtest.Server) {
	t.Helper()

	dlls := []string{"gd"}
	m := newMachine(t, "8.5", map[string]build{
		"8.5": {patch: "8.5.13", dlls: dlls},
		"8.4": {patch: "8.4.28", dlls: dlls},
		"8.2": {patch: "8.2.1", dlls: dlls},
	})

	return m.serve(t, publishedAll(t, dlls, "8.6.0", "8.5.13", "8.4.28", "8.3.37", "8.2.36")...)
}

// phpProject is a project that asks for PHP 8.2.10 or later and for gd.
func phpProject(t *testing.T) string {
	t.Helper()

	return projectIn(t, "app", composerWith("acme/app", ">=8.2.10", "gd"), "")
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

// chosenPHP is a row that a user takes in the box of PHP of phpFixture, and
// what the run leaves.
type chosenPHP struct {
	name string
	// ups are the rows that the cursor goes up from the lowest one, where it
	// starts: 8.2, 8.3, 8.4, 8.5 and 8.6.
	ups   int
	minor string
	patch string
	// done is what the run says that it did, and "" when the PHP stays.
	done string
	// installed are the minor versions that the machine has afterwards.
	installed []string
}

// assertChange fails the test unless the run that took the row of want left
// the machine as want says, and said what it did.
func assertChange(t *testing.T, m machine, want chosenPHP, got result) {
	t.Helper()

	installed, active := installedAndActive(t, m)

	if !slices.Equal(installed, want.installed) || active != want.minor || got.code != 0 {
		t.Errorf("after choosing %s: installed %v, active %q, exit code %d, want %v, %q, 0", want.minor, installed, active, got.code, want.installed, want.minor)
	}

	if patch, _ := m.home.Patch(want.minor); patch.String() != want.patch {
		t.Errorf("the patch of %s after choosing it = %s, want %s", want.minor, patch, want.patch)
	}

	assertSaid(t, want, got)
}

// assertSaid fails the test unless the run that took the row of want said what
// it did, with the header of the new PHP, and offered no Composer.
func assertSaid(t *testing.T, want chosenPHP, got result) {
	t.Helper()

	shown := consoletest.Collapsed(consoletest.Shown(got.stdout))
	said := strings.Contains(shown, " active.")

	if want.done != "" && !strings.Contains(shown, want.done) || want.done == "" && said {
		t.Errorf("phpv sync after choosing %s showed:\n%s\nwant it to say %q, and not that something is active when the PHP stays", want.minor, consoletest.Shown(got.stdout), want.done)
	}

	if header := "Active PHP " + want.patch + " MEETS"; want.done != "" && !strings.Contains(shown, header) {
		t.Errorf("phpv sync after choosing %s showed:\n%s\nwant the header of the new PHP, %q", want.minor, consoletest.Shown(got.stdout), header)
	}

	if strings.Contains(shown, "Composer is not installed") {
		t.Errorf("phpv sync after choosing %s offered Composer:\n%s", want.minor, consoletest.Shown(got.stdout))
	}
}

func TestSync_ChangesToTheVersionThatTheUserChoosesWithEnter(t *testing.T) {
	t.Parallel()

	tests := []chosenPHP{
		{name: "to_be_updated", ups: 0, minor: "8.2", patch: "8.2.36", done: "PHP 8.2.36 updated and active.", installed: []string{"8.2", "8.4", "8.5"}},
		{name: "to_be_installed", ups: 1, minor: "8.3", patch: "8.3.37", done: "PHP 8.3.37 installed and active.", installed: []string{"8.2", "8.3", "8.4", "8.5"}},
		{name: "installed", ups: 2, minor: "8.4", patch: "8.4.28", done: "PHP 8.4.28 active.", installed: []string{"8.2", "8.4", "8.5"}},
		{name: "active", ups: 3, minor: "8.5", patch: "8.5.13", installed: []string{"8.2", "8.4", "8.5"}},
		{name: "the_newest_to_be_installed", ups: 4, minor: "8.6", patch: "8.6.0", done: "PHP 8.6.0 installed and active.", installed: []string{"8.2", "8.4", "8.5", "8.6"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, _ := phpFixture(t)
			user := m.sit(t, english(), phpProject(t), "sync")

			user.waitFor(changePHPKeys)
			user.press("v")
			user.waitFor(phpBoxKeys)
			user.press(slices.Repeat([]string{keyUp}, tc.ups)...)
			user.press(keyEnter)

			// The box of extensions comes back, after the steps and the header of the
			// change when there is one.
			user.waitFor(changePHPKeys)
			user.press(keyEsc)

			assertChange(t, m, tc, user.finish())
		})
	}
}

func TestSync_TheBoxOfExtensionsAfterAChangeIsTheOneOfTheNewPHP(t *testing.T) {
	t.Parallel()

	// gd is a DLL of 8.5, and 8.3 builds it in.
	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl"}}})
	m, _ = m.serve(t,
		published(t, "8.5.13", build{dlls: []string{"gd", "intl"}}),
		published(t, "8.3.37", build{dlls: []string{"intl"}, builtIn: []string{"gd"}}),
	)

	user := m.sit(t, english(), projectIn(t, "app", composerWith("acme/app", "^8.3", "gd", "intl"), ""), "sync")

	user.waitFor(changePHPKeys)

	before := consoletest.Shown(user.out.String())
	row := regexp.MustCompile(`■ gd\b`)

	if !row.MatchString(before) {
		t.Fatalf("the box of extensions of 8.5 showed:\n%s\nwant a row for gd, which 8.5 has as a DLL", before)
	}

	user.press("v")
	user.waitFor(phpBoxKeys)
	user.press(keyEnter)
	user.waitFor("PHP 8.3.37 installed and active.")
	user.waitFor("esc leave")

	if after := user.screen(); row.MatchString(after) || !strings.Contains(after, "intl") {
		t.Errorf("the box of extensions of 8.3 showed:\n%s\nwant gd gone, since 8.3 builds it in, and intl", after)
	}

	user.press(keyEsc)
	user.finish()
}

func TestSync_AFailedInstallLeavesTheActivePHPAndTheLayersAsTheyWere(t *testing.T) {
	t.Parallel()

	m, server := phpFixture(t)
	server.Fail(phpbuildtest.Build{Version: "8.3.37", Compiler: "vs17"}.Path(), phpbuildtest.WrongChecksum)

	user := m.sit(t, english(), phpProject(t), "sync")

	user.waitFor(changePHPKeys)

	before := filesUnder(t, m.home.Root())

	user.press("v")
	user.waitFor(phpBoxKeys)
	user.press(keyUp, keyEnter)

	got := user.finish()
	installed, active := installedAndActive(t, m)

	if got.code != 1 || active != "8.5" || !slices.Equal(installed, []string{"8.2", "8.4", "8.5"}) {
		t.Errorf("phpv sync with 8.3 failing its checksum: exit code %d, installed %v, active %q, want 1, [8.2 8.4 8.5], 8.5\n%s", got.code, installed, active, consoletest.Shown(got.stdout+got.stderr))
	}

	if diff := cmp.Diff(before, filesUnder(t, m.home.Root())); diff != "" {
		t.Errorf("the layers after an install that failed (-before +after):\n%s", diff)
	}
}
