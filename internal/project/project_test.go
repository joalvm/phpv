package project

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"testing"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/phpini"
)

// pointer returns a pointer to v.
func pointer[T any](v T) *T { return &v }

// describe returns php as a line that a failed test reads, with the answer
// that Meets points to.
func describe(php PHP) string {
	meets := "null"
	if php.Meets != nil {
		meets = strconv.FormatBool(*php.Meets)
	}

	php.Meets = nil

	return fmt.Sprintf("%+v with meets %s", php, meets)
}

func TestInspect_ComparesThePHPWithTheProject(t *testing.T) {
	t.Parallel()

	refuses := []Refusal{{Package: "acme/old", Requires: "<8.5"}}
	oldPackage := `{"packages": [{"name": "acme/old", "require": {"php": "<8.5"}}]}`

	tests := []struct {
		name     string
		manifest string
		lock     string
		patch    string
		want     PHP
	}{
		{
			name:     "a_php_that_meets_it",
			manifest: composerWith("acme/app", "^8.3"),
			patch:    "8.5.13",
			want:     PHP{Requires: "^8.3", Version: "8.5.13", Meets: pointer(true), RefusedBy: []Refusal{}},
		},
		{
			name:     "a_php_newer_than_the_project_admits",
			manifest: composerWith("acme/app", ">=8.1 <8.5"),
			patch:    "8.5.13",
			want:     PHP{Requires: ">=8.1 <8.5", Version: "8.5.13", Meets: pointer(false), RefusedBy: []Refusal{}, Why: WhyNewer},
		},
		{
			name:     "a_php_older_than_the_project_asks_for",
			manifest: composerWith("acme/app", "^8.6"),
			patch:    "8.5.13",
			want:     PHP{Requires: "^8.6", Version: "8.5.13", Meets: pointer(false), RefusedBy: []Refusal{}, Why: WhyOlder},
		},
		{
			name:     "a_php_between_the_ones_that_the_project_admits",
			manifest: composerWith("acme/app", "^7.4 || ^8.6"),
			patch:    "8.5.13",
			want:     PHP{Requires: "^7.4 || ^8.6", Version: "8.5.13", Meets: pointer(false), RefusedBy: []Refusal{}, Why: WhyNotAdmitted},
		},
		{
			name:     "a_php_that_only_a_package_refuses",
			manifest: composerWith("acme/app", "^8.3"),
			lock:     oldPackage,
			patch:    "8.5.13",
			want:     PHP{Requires: "^8.3", Version: "8.5.13", Meets: pointer(false), RefusedBy: refuses, Why: WhyPackages},
		},
		{
			name:     "a_php_that_the_project_and_a_package_refuse_so_that_none_meets_both",
			manifest: composerWith("acme/app", "^8.6"),
			lock:     oldPackage,
			patch:    "8.5.13",
			want:     PHP{Requires: "^8.6", Version: "8.5.13", Meets: pointer(false), RefusedBy: refuses, Why: WhyNotAdmitted},
		},
		{
			name:     "a_constraint_that_phpv_cannot_read",
			manifest: composerWith("acme/app", "this is no constraint"),
			patch:    "8.5.13",
			want:     PHP{Requires: "this is no constraint", Version: "8.5.13", RefusedBy: []Refusal{}},
		},
		{
			name:     "a_project_that_says_nothing_about_php",
			manifest: composerWith("acme/app", "", "gd"),
			patch:    "8.5.13",
			want:     PHP{Version: "8.5.13", RefusedBy: []Refusal{}},
		},
		{
			name:     "a_project_that_says_nothing_about_php_and_a_package_that_refuses_it",
			manifest: composerWith("acme/app", "", "gd"),
			lock:     oldPackage,
			patch:    "8.5.13",
			want:     PHP{Version: "8.5.13", Meets: pointer(false), RefusedBy: refuses, Why: WhyPackages},
		},
		{
			name:     "a_constraint_that_phpv_cannot_read_and_a_package_that_refuses_it",
			manifest: composerWith("acme/app", "this is no constraint"),
			lock:     oldPackage,
			patch:    "8.5.13",
			want:     PHP{Requires: "this is no constraint", Version: "8.5.13", Meets: pointer(false), RefusedBy: refuses, Why: WhyPackages},
		},
		{
			name:     "a_php_whose_patch_phpv_cannot_read",
			manifest: composerWith("acme/app", "^8.3"),
			want:     PHP{Requires: "^8.3", Version: "8.5", RefusedBy: []Refusal{}},
		},
		{
			name:     "a_project_made_for_another_php",
			manifest: `{"name": "acme/app", "require": {"php": "^8.3"}, "config": {"platform": {"php": "8.3.10"}}}`,
			patch:    "8.5.13",
			want:     PHP{Requires: "^8.3", Platform: "8.3.10", Version: "8.5.13", Meets: pointer(true), RefusedBy: []Refusal{}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, "8.5", map[string]build{"8.5": {patch: tc.patch}})
			dir := projectIn(t, "app", tc.manifest, tc.lock)

			report, err := m.service.Inspect(t.Context(), Request{Dir: dir})
			if err != nil {
				t.Fatalf("Inspect() error = %v", err)
			}

			tc.want.Minor = "8.5"

			if !reflect.DeepEqual(report.PHP, tc.want) {
				t.Errorf("Inspect().PHP = %s, want %s", describe(report.PHP), describe(tc.want))
			}
		})
	}
}

func TestInspect_ComparesTheProjectWithTheVersionThatIsNamed(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.4": {patch: "8.4.9"}, "8.5": {patch: "8.5.13"}})
	dir := projectIn(t, "app", composerWith("acme/app", "^8.5"), "")

	report, err := m.service.Inspect(t.Context(), Request{Dir: dir, Version: "8.4"})
	if err != nil {
		t.Fatalf("Inspect(8.4) error = %v", err)
	}

	want := PHP{Requires: "^8.5", Version: "8.4.9", Minor: "8.4", Meets: pointer(false), RefusedBy: []Refusal{}, Why: WhyOlder}
	if !reflect.DeepEqual(report.PHP, want) {
		t.Errorf("Inspect(8.4).PHP = %s, want %s", describe(report.PHP), describe(want))
	}
}

func TestInspect_NamesTheProjectAsItsFileDoes(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})

	named, err := m.service.Inspect(t.Context(), Request{Dir: projectIn(t, "folder", composerWith("acme/app", "^8.3"), "")})
	if err != nil || named.Project != "acme/app" {
		t.Errorf("Inspect() of a project with a name = %q, %v, want acme/app", named.Project, err)
	}

	unnamed, err := m.service.Inspect(t.Context(), Request{Dir: projectIn(t, "folder", `{"require": {"php": "^8.3"}}`, "")})
	if err != nil || unnamed.Project != "folder" {
		t.Errorf("Inspect() of a project with no name = %q, %v, want the name of its folder", unnamed.Project, err)
	}
}

func TestInspect_FailsWhereThereIsNothingToCompare(t *testing.T) {
	t.Parallel()

	one := map[string]build{"8.5": {patch: "8.5.13"}}
	dir := projectIn(t, "app", composerWith("acme/app", "^8.3"), "")

	tests := []struct {
		name    string
		active  string
		builds  map[string]build
		dir     string
		version string
		target  any
	}{
		{name: "no_version_installed", builds: nil, dir: dir, target: new(*phpini.NoVersionsError)},
		{name: "none_active", builds: one, dir: dir, target: new(*phpini.NoActiveVersionError)},
		{name: "a_version_not_installed", active: "8.5", builds: one, dir: dir, version: "8.3", target: new(*phpini.NotInstalledError)},
		{name: "no_project", active: "8.5", builds: one, dir: t.TempDir(), target: new(*composer.ProjectMissingError)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, tc.active, tc.builds)

			_, err := m.service.Inspect(t.Context(), Request{Dir: tc.dir, Version: tc.version})
			if !errors.As(err, tc.target) {
				t.Errorf("Inspect() error = %v, want %T", err, tc.target)
			}
		})
	}
}
