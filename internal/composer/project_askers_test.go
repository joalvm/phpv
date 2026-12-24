package composer

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestReadProject_NamesWhoAsksForEachExtension(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"composer.json": `{
			"require": {"ext-gd": "*", "ext-mbstring": "*", "Zed/Last": "^1.0"},
			"require-dev": {"ext-xdebug": "*", "ext-gd": "*", "dev/tool": "^2.0"}
		}`,
		"composer.lock": `{
			"packages": [
				{"name": "zed/last", "require": {"ext-gd": "*", "ext-curl": "*"}},
				{"name": "acme/first", "require": {"ext-gd": "*", "ext-mbstring": "*"}},
				{"name": "Acme/UPPER", "require": {"ext-redis": "*", "ext-gd": "*"}},
				{"require": {"ext-ldap": "*"}}
			],
			"packages-dev": [
				{"name": "dev/tool", "require": {"ext-gd": "*", "ext-pcov": "*"}},
				{"name": "acme/first", "require": {"ext-gd": "*"}}
			],
			"platform": {"ext-gd": "*", "ext-intl": "*"},
			"platform-dev": {"ext-gd": "*", "ext-sodium": "*", "ext-intl": "*"}
		}`,
	}

	project, err := ReadProject(writeProject(t, files), "")
	if err != nil {
		t.Fatalf("ReadProject() error = %v, want none", err)
	}

	want := []Extension{
		{Name: "curl", RequiredBy: []string{"zed/last"}},
		{Name: "gd", RequiredBy: []string{"composer.json", "dev/tool", "zed/last", "acme/first", "composer.lock"}},
		{Name: "intl", RequiredBy: []string{"composer.lock"}},
		{Name: "ldap", RequiredBy: []string{"composer.lock"}},
		{Name: "mbstring", RequiredBy: []string{"composer.json", "acme/first"}},
		{Name: "pcov", RequiredBy: []string{"dev/tool"}},
		{Name: "redis", RequiredBy: []string{"composer.lock"}},
		{Name: "sodium", RequiredBy: []string{"composer.lock"}},
		{Name: "xdebug", RequiredBy: []string{"composer.json"}},
	}

	if diff := cmp.Diff(want, project.Extensions); diff != "" {
		t.Errorf("ReadProject().Extensions (-want +got):\n%s", diff)
	}
}

func TestReadProject_AnExtensionOnlyTheLockNamesIsAskedForByTheLock(t *testing.T) {
	t.Parallel()

	gd := []Extension{{Name: "gd", RequiredBy: []string{"composer.lock"}}}

	tests := []struct {
		name  string
		files map[string]string
		want  []Extension
	}{
		{name: "platform", files: map[string]string{"composer.lock": `{"platform": {"ext-gd": "*"}}`}, want: gd},
		{name: "platform_dev", files: map[string]string{"composer.lock": `{"platform-dev": {"ext-gd": "*"}}`}, want: gd},
		{
			name:  "a_package_whose_name_composer_refuses",
			files: map[string]string{"composer.lock": `{"packages": [{"name": "Acme/UPPER", "require": {"ext-gd": "*"}}]}`},
			want:  gd,
		},
		{
			name:  "a_package_without_a_name",
			files: map[string]string{"composer.lock": `{"packages": [{"require": {"ext-gd": "*"}}]}`},
			want:  gd,
		},
		{
			name: "next_to_a_composer_json_that_does_not_ask_for_it",
			files: map[string]string{
				"composer.json": `{"require": {"ext-curl": "*"}}`,
				"composer.lock": `{"platform-dev": {"ext-gd": "*"}}`,
			},
			want: []Extension{{Name: "curl", RequiredBy: []string{"composer.json"}}, gd[0]},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			project, err := ReadProject(writeProject(t, tc.files), "")
			if err != nil {
				t.Fatalf("ReadProject() error = %v, want none", err)
			}

			if diff := cmp.Diff(tc.want, project.Extensions); diff != "" {
				t.Errorf("ReadProject().Extensions (-want +got):\n%s", diff)
			}
		})
	}
}

func TestReadProject_SaysWhichExtensionsComposerTakesAsThere(t *testing.T) {
	t.Parallel()

	project, err := ReadProject(writeProject(t, map[string]string{
		"composer.json": `{
			"require": {"ext-ctype": "*", "ext-gd": "*", "ext-mcrypt": "*", "ext-pcntl": "*", "ext-posix": "*"},
			"config": {"platform": {"ext-pcntl": "8.0", "ext-posix": false, "php": "8.3"}}
		}`,
		"composer.lock": `{"packages": [
			{"name": "phpseclib/mcrypt_compat", "provide": {"ext-mcrypt": "*"}},
			{"name": "acme/polyfill", "replace": {"EXT-Ctype": "*"}}
		]}`,
	}), "")
	if err != nil {
		t.Fatalf("ReadProject() error = %v, want none", err)
	}

	var provided []string

	for _, extension := range project.Extensions {
		if extension.Provided {
			provided = append(provided, extension.Name)
		}
	}

	if diff := cmp.Diff([]string{"ctype", "mcrypt", "pcntl"}, provided); diff != "" {
		t.Errorf("the extensions that ReadProject() says are provided (-want +got):\n%s", diff)
	}
}

func TestReadProject_ExtensionNamesNeverNil(t *testing.T) {
	t.Parallel()

	project, err := ReadProject(writeProject(t, map[string]string{"composer.json": `{}`}), "")
	if err != nil {
		t.Fatalf("ReadProject() error = %v, want none", err)
	}

	if names := project.ExtensionNames(); names == nil || len(names) != 0 {
		t.Errorf("ReadProject(a project with no extension).ExtensionNames() = %#v, want an empty list that is not nil", names)
	}
}
