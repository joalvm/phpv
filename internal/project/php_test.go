package project

import (
	"fmt"
	"slices"
	"testing"

	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/versions"
)

// release returns the newest build of a minor version, as downloads.php.net
// publishes it.
func release(t *testing.T, patch string, support map[string]phpbuild.Support) versions.Release {
	t.Helper()

	version, err := phpbuild.ParseVersion(patch)
	if err != nil {
		t.Fatal(err)
	}

	state, named := support[minorOf(version)]
	if !named {
		state = phpbuild.SupportSupported
	}

	return versions.Release{Minor: minorOf(version), Patch: version, Support: state}
}

// described returns the rows as a test reads them: the minor version, the
// patch, what Enter does, and the note, and the row where the cursor starts.
func described(choice phpChoice) ([]string, int) {
	enters := map[phpState]string{phpActive: "stay", phpInstalled: "use", phpUpdated: "update", phpNotInstalled: "install"}
	rows := make([]string, 0, len(choice.rows))

	for _, row := range choice.rows {
		rows = append(rows, fmt.Sprintf("%s %s %s %s", row.minor, row.patch, enters[row.state], row.note))
	}

	return rows, choice.cursor
}

// phpCase is a machine, a project and what downloads.php.net publishes, and the
// box of PHP that phpChoice must make of them.
type phpCase struct {
	name      string
	constrain string
	platform  string
	installed map[string]build
	published []string
	// support is the state of a minor version, and supported when none.
	support  map[string]phpbuild.Support
	byItself bool
	want     []string
	cursor   int
}

// choice returns the box that phpChoice makes of the case.
func (tc phpCase) choice(t *testing.T) phpChoice {
	t.Helper()

	m := newMachine(t, "8.5", tc.installed)
	manifest := composerWith("acme/app", tc.constrain)

	if tc.platform != "" {
		manifest = `{"name": "acme/app", "require": {"php": "` + tc.constrain + `"}, "config": {"platform": {"php": "` + tc.platform + `"}}}`
	}

	report, err := m.service.Inspect(t.Context(), Request{Dir: projectIn(t, "app", manifest, "")})
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}

	releases := make([]versions.Release, 0, len(tc.published))
	for _, patch := range tc.published {
		releases = append(releases, release(t, patch, tc.support))
	}

	choice, err := m.service.phpChoice(report, releases, tc.byItself)
	if err != nil {
		t.Fatalf("phpChoice() error = %v", err)
	}

	return choice
}

func TestPHPChoice_OffersEachMinorVersionThatMeetsTheProject(t *testing.T) {
	t.Parallel()

	tests := []phpCase{
		{
			name:      "an_installed_version_is_used_and_a_published_one_is_installed",
			constrain: "^8.3",
			installed: map[string]build{"8.5": {patch: "8.5.13"}, "8.4": {patch: "8.4.28"}},
			published: []string{"8.6.0", "8.5.13", "8.4.28", "8.3.37"},
			want:      []string{"8.6 8.6.0 install ", "8.5 8.5.13 stay ", "8.4 8.4.28 use ", "8.3 8.3.37 install lowest"},
			cursor:    3,
		},
		{
			name:      "an_installed_patch_that_is_too_old_is_updated",
			constrain: ">=8.4.10 <8.6",
			installed: map[string]build{"8.5": {patch: "8.5.13"}, "8.4": {patch: "8.4.2"}},
			published: []string{"8.5.13", "8.4.28"},
			want:      []string{"8.5 8.5.13 stay ", "8.4 8.4.28 update lowest"},
			cursor:    1,
		},
		{
			name:      "a_patch_that_cannot_be_read_meets_the_project_through_the_published_one",
			constrain: "^8.3",
			installed: map[string]build{"8.5": {patch: "8.5.13"}, "8.4": {}},
			published: []string{"8.5.13", "8.4.28"},
			want:      []string{"8.5 8.5.13 stay ", "8.4 8.4.28 update lowest"},
			cursor:    1,
		},
		{
			name:      "an_installed_version_that_is_not_published_is_still_offered",
			constrain: ">=8.0",
			installed: map[string]build{"8.5": {patch: "8.5.13"}, "8.0": {patch: "8.0.30"}},
			published: []string{"8.5.13"},
			support:   map[string]phpbuild.Support{"8.5": phpbuild.SupportSecurity},
			want:      []string{"8.5 8.5.13 stay security", "8.0 8.0.30 use lowest"},
			cursor:    1,
		},
		{
			name:      "without_the_index_only_the_installed_ones_are_offered",
			constrain: "^8.3",
			installed: map[string]build{"8.5": {patch: "8.5.13"}, "8.4": {patch: "8.4.28"}, "8.2": {patch: "8.2.30"}},
			want:      []string{"8.5 8.5.13 stay ", "8.4 8.4.28 use lowest"},
			cursor:    1,
		},
		{
			name:      "a_version_whose_support_ended_says_so_and_the_cursor_skips_it",
			constrain: ">=8.1",
			installed: map[string]build{"8.5": {patch: "8.5.13"}},
			published: []string{"8.5.13", "8.2.30", "8.1.34"},
			support:   map[string]phpbuild.Support{"8.2": phpbuild.SupportEOL, "8.1": phpbuild.SupportEOL},
			want:      []string{"8.5 8.5.13 stay ", "8.2 8.2.30 install ended", "8.1 8.1.34 install lowest_ended"},
			cursor:    0,
		},
		{
			name:      "the_version_that_the_project_is_made_for_is_a_row_and_the_cursor_starts_there",
			constrain: "^8.2",
			platform:  "8.3.0",
			installed: map[string]build{"8.5": {patch: "8.5.13"}},
			published: []string{"8.5.13", "8.4.28", "8.3.37", "8.2.36"},
			want:      []string{"8.5 8.5.13 stay ", "8.4 8.4.28 install ", "8.3 8.3.37 install platform", "8.2 8.2.36 install lowest"},
			cursor:    2,
		},
		{
			name:      "a_version_that_is_not_a_row_is_no_place_for_the_cursor",
			constrain: "^8.3",
			platform:  "8.1.0",
			installed: map[string]build{"8.5": {patch: "8.5.13"}},
			published: []string{"8.5.13", "8.4.28", "8.3.37"},
			want:      []string{"8.5 8.5.13 stay ", "8.4 8.4.28 install ", "8.3 8.3.37 install lowest"},
			cursor:    2,
		},
		{
			name:      "a_box_that_opens_by_itself_starts_on_the_newest_installed_version",
			constrain: ">=8.1 <8.5",
			installed: map[string]build{"8.5": {patch: "8.5.13"}, "8.2": {patch: "8.2.30"}},
			published: []string{"8.5.13", "8.4.28", "8.3.37", "8.2.30", "8.1.34"},
			byItself:  true,
			want:      []string{"8.4 8.4.28 install ", "8.3 8.3.37 install ", "8.2 8.2.30 use ", "8.1 8.1.34 install lowest"},
			cursor:    2,
		},
		{
			name:      "no_version_meets_a_project_that_asks_for_a_php_that_does_not_exist_yet",
			constrain: ">=9.0",
			installed: map[string]build{"8.5": {patch: "8.5.13"}},
			published: []string{"8.5.13", "8.4.28"},
			want:      []string{},
		},
		{
			name:      "no_version_meets_a_project_that_asks_for_a_php_that_is_gone",
			constrain: "<7.0",
			installed: map[string]build{"8.5": {patch: "8.5.13"}},
			published: []string{"8.5.13", "8.4.28"},
			want:      []string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, cursor := described(tc.choice(t))
			if !slices.Equal(got, tc.want) || len(got) > 0 && cursor != tc.cursor {
				t.Errorf("phpChoice() = rows %q, cursor %d, want rows %q, cursor %d", got, cursor, tc.want, tc.cursor)
			}
		})
	}
}
