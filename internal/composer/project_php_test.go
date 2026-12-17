package composer

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpbuild"
)

// withRequire returns a composer.json whose require is body.
func withRequire(body string) map[string]string {
	return map[string]string{"composer.json": `{"require": {` + body + `}}`}
}

func TestReadProject_ThePHPThatAPackageOrTheProjectConflictsWith(t *testing.T) {
	t.Parallel()

	project, err := ReadProject(writeProject(t, map[string]string{
		"composer.json": `{"name": "acme/shop-api", "conflict": {"php": ">=9", "acme/other": "*"}}`,
		"composer.lock": `{"packages": [{"name": "acme/old", "require": {"php": ">=8.1"}, "conflict": {"php": ">=8.5"}}]}`,
	}))
	if err != nil {
		t.Fatalf("ReadProject() error = %v, want none", err)
	}

	want := []PHPRequirement{
		{Package: "acme/old", Constraint: ">=8.1"},
		{Package: "acme/old", Constraint: ">=8.5", Conflict: true},
		{Package: "acme/shop-api", Constraint: ">=9", Conflict: true},
	}

	if diff := cmp.Diff(want, project.Packages); diff != "" {
		t.Errorf("ReadProject().Packages (-want +got):\n%s", diff)
	}
}

func TestReadProject_TheConstraintsOfPHPOfTheProjectItself(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{name: "composer_json_with_php", files: withRequire(`"php": "^8.3"`), want: []string{"^8.3"}},
		{name: "composer_json_that_says_nothing_about_php", files: withRequire(`"ext-gd": "*"`), want: nil},
		{name: "composer_json_without_require", files: map[string]string{"composer.json": `{}`}, want: nil},
		{
			name:  "composer_lock_alone_gives_the_php_of_platform",
			files: map[string]string{"composer.lock": `{"platform": {"php": ">=8.1", "ext-gd": "*"}}`},
			want:  []string{">=8.1"},
		},
		{
			name: "platform_is_ignored_when_there_is_a_composer_json",
			files: map[string]string{
				"composer.json": `{"require": {"ext-gd": "*"}}`,
				"composer.lock": `{"platform": {"php": "^8.1"}}`,
			},
			want: nil,
		},
		{
			name: "composer_json_wins_over_platform",
			files: map[string]string{
				"composer.json": `{"require": {"php": "^8.3"}}`,
				"composer.lock": `{"platform": {"php": "^8.1"}}`,
			},
			want: []string{"^8.3"},
		},
		{
			name:  "only_the_require_counts_not_the_require_dev",
			files: map[string]string{"composer.json": `{"require-dev": {"php": "^8.3"}}`},
			want:  nil,
		},
		{name: "php_and_php_64bit_both_count_with_php_first", files: withRequire(`"php-64bit": ">=8.3", "php": "^8.3"`), want: []string{"^8.3", ">=8.3"}},
		{name: "php_64bit_alone_counts_as_php", files: withRequire(`"php-64bit": ">=8.3"`), want: []string{">=8.3"}},
		{name: "php_zts_alone_is_skipped", files: withRequire(`"php-zts": "*"`), want: nil},
		{name: "every_other_php_key_is_skipped", files: withRequire(`"php-debug": "*", "php-ipv6": "*", "php-zts": "*", "php-32bit": "*"`), want: nil},
		{name: "a_key_in_any_case_is_the_same_requirement", files: withRequire(`"PHP": "^8.3", "Php-64BIT": ">=8.3"`), want: []string{"^8.3", ">=8.3"}},
		{name: "a_number_is_no_constraint", files: withRequire(`"php": 8.3`), want: nil},
		{name: "a_list_is_no_constraint", files: withRequire(`"php": ["^8.3"]`), want: nil},
		{name: "null_is_no_constraint", files: withRequire(`"php": null`), want: nil},
		{name: "an_object_is_no_constraint", files: withRequire(`"php": {"v": "^8.3"}`), want: nil},
		{name: "an_empty_text_stays_as_text", files: withRequire(`"php": ""`), want: []string{""}},
		{name: "spaces_are_printable", files: withRequire(`"php": "  "`), want: []string{"  "}},
		{name: "every_form_of_a_constraint_stays_as_text", files: withRequire(`"php": ">=8.1 <8.3 || ~8.4.1, !=8.4.3 || 8.5.* || ^9.0@dev"`), want: []string{">=8.1 <8.3 || ~8.4.1, !=8.4.3 || 8.5.* || ^9.0@dev"}},
		{name: "a_line_break_is_skipped", files: withRequire(`"php": "^8.3\n"`), want: nil},
		{name: "a_tab_is_skipped", files: withRequire(`"php": "^8.3\t"`), want: nil},
		{name: "an_escape_sequence_is_skipped", files: withRequire(`"php": "^8.3\u001b]0;OWNED\u0007\u001b[31m"`), want: nil},
		{name: "delete_is_skipped", files: withRequire(`"php": "^8.3\u007f"`), want: nil},
		{name: "a_control_of_the_c1_range_is_skipped", files: withRequire(`"php": "^8.3\u009b"`), want: nil},
		{name: "a_letter_outside_ascii_is_skipped", files: withRequire(`"php": "^8.3ñ"`), want: nil},
		{name: "one_skipped_does_not_hide_the_other", files: withRequire(`"php": "^8.3\n", "php-64bit": ">=8.3"`), want: []string{">=8.3"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			project, err := ReadProject(writeProject(t, tc.files))
			if err != nil {
				t.Fatalf("ReadProject() error = %v, want none", err)
			}

			if diff := cmp.Diff(tc.want, project.PHP); diff != "" {
				t.Errorf("ReadProject().PHP (-want +got):\n%s", diff)
			}
		})
	}
}

func TestReadProject_TheConstraintsOfPHPOfEachPackage(t *testing.T) {
	t.Parallel()

	lock := `{
		"packages": [
			{"name": "zed/last", "require": {"php": ">=8.0"}},
			{"name": "acme/both", "require": {"php-64bit": "<9", "php": ">=8.1", "php-zts": "*"}},
			{"name": "acme/silent", "require": {"ext-gd": "*"}},
			{"name": "acme/number", "require": {"php": 8}},
			{"name": "acme/newline", "require": {"php": "^8\n"}},
			{"name": "Acme/UPPER", "require": {"php": "<7"}},
			{"require": {"php": "<7"}},
			{"name": "acme/upper-key", "require": {"PHP": "^8.2"}}
		],
		"packages-dev": [
			{"name": "dev/tool", "require": {"php": "^8.4"}},
			{"name": "acme/empty", "require": []}
		]
	}`

	project, err := ReadProject(writeProject(t, map[string]string{"composer.lock": lock}))
	if err != nil {
		t.Fatalf("ReadProject() error = %v, want none", err)
	}

	want := []PHPRequirement{
		{Package: "acme/both", Constraint: ">=8.1"},
		{Package: "acme/both", Constraint: "<9"},
		{Package: "acme/upper-key", Constraint: "^8.2"},
		{Package: "dev/tool", Constraint: "^8.4"},
		{Package: "zed/last", Constraint: ">=8.0"},
	}

	if diff := cmp.Diff(want, project.Packages); diff != "" {
		t.Errorf("ReadProject().Packages (-want +got):\n%s", diff)
	}
}

func TestReadProject_TheConstraintsOfAPackageAreNotThoseOfTheProject(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"composer.json": `{"require": {"php": "^8.3"}}`,
		"composer.lock": `{"packages": [{"name": "acme/old", "require": {"php": "<8.5"}}]}`,
	}

	project, err := ReadProject(writeProject(t, files))
	if err != nil {
		t.Fatalf("ReadProject() error = %v, want none", err)
	}

	if diff := cmp.Diff([]string{"^8.3"}, project.PHP); diff != "" {
		t.Errorf("ReadProject().PHP (-want +got):\n%s", diff)
	}

	want := []PHPRequirement{{Package: "acme/old", Constraint: "<8.5"}}
	if diff := cmp.Diff(want, project.Packages); diff != "" {
		t.Errorf("ReadProject().Packages (-want +got):\n%s", diff)
	}
}

func TestReadProject_ThePackagesOfAFileThatIsNotTheLockAreNotRead(t *testing.T) {
	t.Parallel()

	files := map[string]string{"composer.json": `{"packages": [{"name": "acme/old", "require": {"php": "<8.5"}}]}`}

	project, err := ReadProject(writeProject(t, files))
	if err != nil {
		t.Fatalf("ReadProject() error = %v, want none", err)
	}

	if len(project.Packages) != 0 {
		t.Errorf("ReadProject(packages in composer.json).Packages = %v, want none", project.Packages)
	}
}

func TestReadProject_ThePHPItIsMadeFor(t *testing.T) {
	t.Parallel()

	platform := func(php string) map[string]string {
		return map[string]string{"composer.json": `{"config": {"platform": {"php": ` + php + `}}}`}
	}

	tests := []struct {
		name  string
		files map[string]string
		want  *phpbuild.Version
	}{
		{name: "three_numbers", files: platform(`"8.3.10"`), want: &phpbuild.Version{Major: 8, Minor: 3, Patch: 10}},
		{name: "two_numbers_and_a_missing_one_is_0", files: platform(`"8.3"`), want: &phpbuild.Version{Major: 8, Minor: 3}},
		{name: "one_number", files: platform(`"8"`), want: &phpbuild.Version{Major: 8}},
		{name: "false", files: platform(`false`), want: nil},
		{name: "a_number", files: platform(`8.3`), want: nil},
		{name: "null", files: platform(`null`), want: nil},
		{name: "a_stability_suffix", files: platform(`"8.3.10-dev"`), want: nil},
		{name: "a_path", files: platform(`"../8.3"`), want: nil},
		{name: "four_numbers", files: platform(`"8.3.10.1"`), want: nil},
		{name: "empty", files: platform(`""`), want: nil},
		{name: "a_space_around", files: platform(`" 8.3"`), want: nil},
		{name: "a_dot_at_the_end", files: platform(`"8.3."`), want: nil},
		{name: "a_dot_at_the_start", files: platform(`".8.3"`), want: nil},
		{name: "a_v", files: platform(`"v8.3"`), want: nil},
		{name: "a_wildcard", files: platform(`"8.3.*"`), want: nil},
		{name: "a_number_that_does_not_fit_an_int", files: platform(`"8.99999999999999999999"`), want: nil},
		{name: "a_digit_outside_ascii", files: platform(`"8.٣"`), want: nil},
		{name: "a_line_break", files: platform(`"8.3\n"`), want: nil},
		{name: "a_key_in_any_case", files: map[string]string{"composer.json": `{"config": {"platform": {"PHP": "8.2"}}}`}, want: &phpbuild.Version{Major: 8, Minor: 2}},
		{name: "another_platform_package", files: map[string]string{"composer.json": `{"config": {"platform": {"ext-gd": "1.0"}}}`}, want: nil},
		{name: "platform_as_the_empty_array_php_writes", files: map[string]string{"composer.json": `{"config": {"platform": []}}`}, want: nil},
		{name: "config_as_the_empty_array_php_writes", files: map[string]string{"composer.json": `{"config": []}`}, want: nil},
		{name: "no_config", files: map[string]string{"composer.json": `{}`}, want: nil},
		{name: "the_lock_has_no_config", files: map[string]string{"composer.lock": `{"config": {"platform": {"php": "8.3"}}}`}, want: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			project, err := ReadProject(writeProject(t, tc.files))
			if err != nil {
				t.Fatalf("ReadProject() error = %v, want none", err)
			}

			if diff := cmp.Diff(tc.want, project.Platform); diff != "" {
				t.Errorf("ReadProject().Platform (-want +got):\n%s", diff)
			}
		})
	}
}

func TestReadProject_ALockOf2000PackagesAndAConstraintOf10000Characters(t *testing.T) {
	t.Parallel()

	var lock strings.Builder

	lock.WriteString(`{"packages": [`)

	for i := range 2000 {
		if i > 0 {
			lock.WriteString(",")
		}

		fmt.Fprintf(&lock, `{"name": "vendor/package-%04d", "require": {"php": ">=8.1", "ext-ext%d": "*"}}`, i, i%50)
	}

	lock.WriteString(`]}`)

	long := ">=8.1" + strings.Repeat(" ", 10_000)
	files := map[string]string{"composer.lock": lock.String(), "composer.json": `{"require": {"php": "` + long + `"}}`}

	project, err := ReadProject(writeProject(t, files))
	if err != nil {
		t.Fatalf("ReadProject() error = %v, want none", err)
	}

	if len(project.Packages) != 2000 || len(project.Extensions) != 50 || project.PHP[0] != long {
		t.Errorf("ReadProject(2000 packages) holds %d packages and %d extensions, and a constraint of %d characters, want 2000, 50 and %d",
			len(project.Packages), len(project.Extensions), len(project.PHP[0]), len(long))
	}

	if project.Extensions[0].Name != "ext0" || len(project.Extensions[0].RequiredBy) != 40 {
		t.Errorf("ReadProject(2000 packages).Extensions[0] = %v, want ext0 asked for by 40 packages", project.Extensions[0])
	}
}
