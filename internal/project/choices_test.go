package project

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/versions"
)

// boxCase is a machine, a project and what downloads.php.net publishes, and the
// box of PHP of the window that they must give.
type boxCase struct {
	name           string
	active         string
	manifest, lock string
	installed      map[string]build
	damaged        string
	published      []string
	byItself       bool
	want           []string
	cursor         int
	count          string

	// refused is part of why the choice at refusedRow is refused, or "" when
	// it is not.
	refused    string
	refusedRow int
}

// box returns the box of the case, with the texts in English.
func (tc boxCase) box(t *testing.T) (PHPBox, *i18n.Translator) {
	t.Helper()

	m := newMachine(t, tc.active, tc.installed)

	if tc.damaged != "" {
		dir, err := m.home.VersionPath(tc.damaged)
		if err != nil {
			t.Fatalf("VersionPath() error = %v", err)
		}

		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}
	}

	report, err := m.service.Inspect(t.Context(), Request{Dir: projectIn(t, "app", tc.manifest, tc.lock), AllowNone: true})
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}

	releases := make([]versions.Release, 0, len(tc.published))
	for _, patch := range tc.published {
		releases = append(releases, release(t, patch, map[string]phpbuild.Support{}))
	}

	texts, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	box, err := m.service.PHPBox(texts, report, releases, tc.byItself)
	if err != nil {
		t.Fatalf("PHPBox() error = %v", err)
	}

	return box, texts
}

// listed returns the choices as a test reads them: the patch, what Enter does
// and the note.
func listed(box PHPBox) []string {
	steps := map[PHPStep]string{StepStay: "stay", StepUse: "use", StepUpdate: "update", StepInstall: "install"}
	rows := make([]string, 0, len(box.Choices))

	for _, choice := range box.Choices {
		rows = append(rows, strings.TrimSpace(fmt.Sprintf("%s %s %s", choice.Cells[1].Text, steps[choice.Step], choice.Cells[2].Text)))
	}

	return rows
}

// textOf returns text in the language of texts, or "" for none.
func textOf(texts *i18n.Translator, key string, args []any) string {
	if key == "" {
		return ""
	}

	return texts.Text(key, args...)
}

func TestService_PHPBoxListsEveryVersionWithWhetherItMeetsTheProject(t *testing.T) {
	t.Parallel()

	active := map[string]build{"8.5": {patch: "8.5.13"}}
	tests := []boxCase{
		{
			name: "the_active_php_is_too_new", active: "8.5", manifest: composerWith("acme/app", ">=8.1 <8.5"),
			installed: map[string]build{"8.5": {patch: "8.5.13"}, "8.4": {patch: "8.4.28"}},
			published: []string{"8.5.13", "8.4.28", "8.1.34"}, byItself: true,
			want:   []string{"8.5.13 stay does not meet >=8.1 <8.5", "8.4.28 use", "8.1.34 install the lowest it asks for"},
			cursor: 1, count: "2 of 3 meet >=8.1 <8.5", refused: "PHP 8.5 does not meet >=8.1 <8.5",
		},
		{
			name: "the_active_php_is_too_old_and_no_version_is_installed_for_it", active: "8.5",
			manifest: composerWith("acme/app", "^8.6"), installed: active,
			published: []string{"8.6.0", "8.5.13"},
			want:      []string{"8.6.0 install the lowest it asks for", "8.5.13 stay does not meet ^8.6"},
			cursor:    0, count: "1 of 2 meets ^8.6",
		},
		{
			name: "a_package_refuses_what_the_project_admits", active: "8.5", manifest: composerWith("acme/app", "^8.3"),
			lock:      `{"packages": [{"name": "acme/legacy", "require": {"php": "<8.5"}, "version": "1.0.0"}]}`,
			installed: active, published: []string{"8.5.13", "8.4.28"},
			want:   []string{"8.5.13 stay a package refuses it", "8.4.28 install the lowest it asks for"},
			cursor: 1, count: "1 of 2 meets ^8.3", refused: "acme/legacy asks for PHP <8.5",
		},
		{
			name: "no_version_meets_so_the_cursor_is_on_the_active_one", active: "8.5",
			manifest: composerWith("acme/app", ">=9.0"), installed: active,
			published: []string{"8.6.0", "8.5.13"},
			want:      []string{"8.6.0 install does not meet >=9.0", "8.5.13 stay does not meet >=9.0"},
			cursor:    1, count: "0 of 2 meet >=9.0", refused: "PHP 8.5 does not meet >=9.0", refusedRow: 1,
		},
		{
			name: "a_project_that_asks_for_no_php_has_no_count_and_no_lowest_one", active: "8.5",
			manifest: composerWith("acme/app", ""), installed: active,
			published: []string{"8.5.13", "8.4.28"},
			want:      []string{"8.5.13 stay", "8.4.28 install"},
			cursor:    1,
		},
		{
			name: "a_constraint_that_phpv_cannot_read_has_no_count_and_no_lowest_one", active: "8.5",
			manifest: composerWith("acme/app", "dev-main"), installed: active,
			published: []string{"8.5.13", "8.4.28"},
			want:      []string{"8.5.13 stay", "8.4.28 install"},
			cursor:    1,
		},
		{
			name: "an_old_patch_is_updated_to_one_that_meets", active: "8.5", manifest: composerWith("acme/app", ">=8.4.10"),
			installed: map[string]build{"8.5": {patch: "8.5.13"}, "8.4": {patch: "8.4.2"}},
			published: []string{"8.5.13", "8.4.28"},
			want:      []string{"8.5.13 stay", "8.4.28 update the lowest it asks for"},
			cursor:    1, count: "2 of 2 meet >=8.4.10",
		},
		{
			name: "a_damaged_version_is_installed_again", active: "8.5", manifest: composerWith("acme/app", "^8.4"),
			installed: active, damaged: "8.4", published: []string{"8.5.13", "8.4.28"},
			want:   []string{"8.5.13 stay", "8.4.28 install the lowest it asks for"},
			cursor: 1, count: "2 of 2 meet ^8.4",
		},
		{
			name: "the_cursor_starts_on_the_version_that_the_project_is_made_for", active: "8.5",
			manifest:  `{"name": "acme/app", "require": {"php": "^8.2"}, "config": {"platform": {"php": "8.3.0"}}}`,
			installed: active, published: []string{"8.5.13", "8.3.37", "8.2.36"},
			want:   []string{"8.5.13 stay", "8.3.37 install the one composer.json sets", "8.2.36 install the lowest it asks for"},
			cursor: 1, count: "3 of 3 meet ^8.2",
		},
		{
			name: "with_no_active_php_and_none_that_meets_the_cursor_is_on_the_first", manifest: composerWith("acme/app", ">=9.0"),
			installed: active, published: []string{"8.5.13", "8.4.28"}, byItself: true,
			want:  []string{"8.5.13 use does not meet >=9.0", "8.4.28 install does not meet >=9.0"},
			count: "0 of 2 meet >=9.0", refused: "PHP 8.5 does not meet >=9.0",
		},
		{
			name: "without_the_index_the_installed_ones_are_listed", active: "8.5", manifest: composerWith("acme/app", "^8.4"),
			installed: map[string]build{"8.5": {patch: "8.5.13"}, "8.2": {patch: "8.2.30"}},
			want:      []string{"8.5.13 stay the lowest it asks for", "8.2.30 use does not meet ^8.4"},
			cursor:    0, count: "1 of 2 meets ^8.4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			box, texts := tt.box(t)

			if got := listed(box); !slices.Equal(got, tt.want) || box.Cursor != tt.cursor {
				t.Errorf("PHPBox() = %q, cursor %d, want %q, cursor %d", got, box.Cursor, tt.want, tt.cursor)
			}

			if got := textOf(texts, box.Count.Key, box.Count.Args); got != tt.count {
				t.Errorf("count = %q, want %q", got, tt.count)
			}

			refused := box.Choices[tt.refusedRow].Refused
			if got := textOf(texts, refused.Key, refused.Args); !strings.Contains(got, tt.refused) || (got == "") != (tt.refused == "") {
				t.Errorf("why row %d is refused = %q, want %q", tt.refusedRow, got, tt.refused)
			}
		})
	}
}
