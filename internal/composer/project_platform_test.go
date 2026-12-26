package composer

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// readWith reads the project of files with a config.json of Composer that holds
// config, or with none when config is "".
func readWith(t *testing.T, files map[string]string, config string) Project {
	t.Helper()

	composerDir := t.TempDir()
	if config != "" {
		if err := os.WriteFile(filepath.Join(composerDir, "config.json"), []byte(config), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	project, err := ReadProject(writeProject(t, files), composerDir)
	if err != nil {
		t.Fatalf("ReadProject() error = %v, want none", err)
	}

	return project
}

func TestReadProject_ReadsEveryRequirementOfThePlatform(t *testing.T) {
	t.Parallel()

	manifest := []string{"composer.json"}
	lock := []string{"composer.lock"}

	tests := []struct {
		name  string
		files map[string]string
		want  []Requirement
	}{
		{
			name:  "require_dev_counts_as_require",
			files: map[string]string{"composer.json": `{"require-dev": {"php": "^7.4", "ext-gd": "*", "lib-curl": ">=7.0"}}`},
			want: []Requirement{
				{Package: "ext-gd", Constraint: "*", RequiredBy: manifest},
				{Package: "lib-curl", Constraint: ">=7.0", RequiredBy: manifest},
				{Package: "php", Constraint: "^7.4", RequiredBy: manifest},
			},
		},
		{
			name: "composer_lock_without_composer_json",
			files: map[string]string{"composer.lock": `{
				"platform": {"ext-gd": "*", "php": "^8.1"}, "platform-dev": {"ext-intl": "*"},
				"packages": [{"name": "a/a", "require": {"ext-curl": "*"}}],
				"packages-dev": [{"require": {"lib-icu": "^70"}, "conflict": {"ext-psr": "<1.0"}}]
			}`},
			want: []Requirement{
				{Package: "ext-curl", Constraint: "*", RequiredBy: []string{"a/a"}},
				{Package: "ext-gd", Constraint: "*", RequiredBy: lock},
				{Package: "ext-intl", Constraint: "*", RequiredBy: lock},
				{Package: "ext-psr", Constraint: "<1.0", Conflict: true, RequiredBy: lock},
				{Package: "lib-icu", Constraint: "^70", RequiredBy: lock},
				{Package: "php", Constraint: "^8.1", RequiredBy: lock},
			},
		},
		{
			name: "a_key_of_platform_that_composer_json_asks_is_not_repeated",
			files: map[string]string{
				"composer.json": `{"require": {"EXT-GD": "*"}, "require-dev": {"php": "^8.2"}}`,
				"composer.lock": `{"platform": {"ext-gd": "^1", "php": "^8.0", "ext-zip": "*"}, "platform-dev": {"PHP": "^8.1"}}`,
			},
			want: []Requirement{
				{Package: "ext-gd", Constraint: "*", RequiredBy: manifest},
				{Package: "ext-zip", Constraint: "*", RequiredBy: lock},
				{Package: "php", Constraint: "^8.2", RequiredBy: manifest},
			},
		},
		{
			name: "one_requirement_per_constraint_with_all_who_ask_in_their_order",
			files: map[string]string{
				"composer.json": `{"require": {"ext-json": "*", "zed/last": "^1"}, "conflict": {"ext-psr": "*"}}`,
				"composer.lock": `{"packages": [
					{"name": "acme/first", "require": {"ext-json": "*"}},
					{"name": "acme/other", "require": {"ext-json": "^1"}},
					{"name": "zed/last", "require": {"EXT-JSON": "*"}},
					{"require": {"ext-json": "*"}},
					{"require": {"ext-json": "*"}}
				]}`,
			},
			want: []Requirement{
				{Package: "ext-json", Constraint: "*", RequiredBy: []string{"composer.json", "zed/last", "acme/first", "composer.lock"}},
				{Package: "ext-json", Constraint: "^1", RequiredBy: []string{"acme/other"}},
				{Package: "ext-psr", Constraint: "*", Conflict: true, RequiredBy: manifest},
			},
		},
		{
			name: "the_keys_of_the_platform_and_no_other",
			files: map[string]string{"composer.json": `{"require": {
				"ext-zend-opcache": "*", "PHP-64bit": "*", "php-ipv6": "*", "php-zts": "*", "php-debug": "*", "hhvm": "*",
				"composer": "^2", "Composer-Plugin-API": "^2", "composer-runtime-api": "^2",
				"php-foo": "*", "ext-<script>": "*", "ext-": "*", "ext-a b": "*", "ext-\u212a": "*", "lib-": "*",
				"acme/shop": "*", "composer/installers": "*", "composer-foo": "*",
				"ext-gd": "^8 \u00f1", "ext-zip": "\u001b[31m", "ext-curl": 8, "ext-intl": null
			}}`},
			want: []Requirement{
				{Package: "composer", Constraint: "^2", RequiredBy: manifest},
				{Package: "composer-plugin-api", Constraint: "^2", RequiredBy: manifest},
				{Package: "composer-runtime-api", Constraint: "^2", RequiredBy: manifest},
				{Package: "ext-zend-opcache", Constraint: "*", RequiredBy: manifest},
				{Package: "hhvm", Constraint: "*", RequiredBy: manifest},
				{Package: "php-64bit", Constraint: "*", RequiredBy: manifest},
				{Package: "php-debug", Constraint: "*", RequiredBy: manifest},
				{Package: "php-ipv6", Constraint: "*", RequiredBy: manifest},
				{Package: "php-zts", Constraint: "*", RequiredBy: manifest},
			},
		},
		{name: "a_project_that_asks_nothing", files: map[string]string{"composer.json": `{}`}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, readWith(t, tc.files, "").Requirements); diff != "" {
				t.Errorf("ReadProject().Requirements (-want +got):\n%s", diff)
			}
		})
	}
}

func TestReadProject_ThePHPOfRequireDevCountsAfterTheOneOfRequire(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name:  "both",
			files: map[string]string{"composer.json": `{"require": {"php": "^8.1"}, "require-dev": {"php-64bit": "^8.3", "php": "^8.2"}}`},
			want:  []string{"^8.1", "^8.2", "^8.3"},
		},
		{name: "require_dev_alone", files: map[string]string{"composer.json": `{"require-dev": {"php": "^7.4"}}`}, want: []string{"^7.4"}},
		{
			name:  "the_platform_of_the_lock_without_composer_json",
			files: map[string]string{"composer.lock": `{"platform": {"php": "^8.1"}, "platform-dev": {"php": "^8.2"}}`},
			want:  []string{"^8.1", "^8.2"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, readWith(t, tc.files, "").PHP); diff != "" {
				t.Errorf("ReadProject().PHP (-want +got):\n%s", diff)
			}
		})
	}
}

func TestReadProject_ReadsThePlatformThatComposerInstallSimulates(t *testing.T) {
	t.Parallel()

	config := `{"config": {"platform": {"php": "7.0.0", "ext-ldap": "1.0"}}}`
	ofConfig := map[string]Simulated{
		"php": {Version: "7.0.0", By: SimulatedByConfig}, "ext-ldap": {Version: "1.0", By: SimulatedByConfig},
	}

	tests := []struct {
		name   string
		files  map[string]string
		config string
		want   map[string]Simulated
		php    string
	}{
		{
			name: "the_lock_before_composer_json_and_config",
			files: map[string]string{
				"composer.json": `{"config": {"platform": {"php": "8.1", "ext-gd": "1.0"}}}`,
				"composer.lock": `{"platform-overrides": {"PHP": "8.2.1", "ext-json": false}}`,
			},
			config: config,
			want: map[string]Simulated{
				"php": {Version: "8.2.1", By: SimulatedByLock}, "ext-json": {Hidden: true, By: SimulatedByLock},
			},
			php: "8.2.1",
		},
		{
			name: "a_lock_that_keeps_what_composer_json_says",
			files: map[string]string{
				"composer.json": `{"config": {"platform": {"php": "8.1", "ext-gd": "1.0"}}}`,
				"composer.lock": `{"platform-overrides": {"php": "8.1", "ext-gd": "1.1"}}`,
			},
			want: map[string]Simulated{
				"php": {Version: "8.1", By: SimulatedByManifest}, "ext-gd": {Version: "1.1", By: SimulatedByLock},
			},
			php: "8.1.0",
		},
		{
			name: "a_lock_without_overrides_simulates_nothing",
			files: map[string]string{
				"composer.json": `{"config": {"platform": {"php": "8.1"}}}`,
				"composer.lock": `{}`,
			},
			config: config,
		},
		{
			name:   "composer_json_replaces_the_whole_block_of_config",
			files:  map[string]string{"composer.json": `{"config": {"platform": {"ext-json": false}}}`},
			config: config,
			want:   map[string]Simulated{"ext-json": {Hidden: true, By: SimulatedByManifest}},
		},
		{
			name:   "an_empty_block_of_composer_json_replaces_it_too",
			files:  map[string]string{"composer.json": `{"config": {"platform": []}}`},
			config: config,
		},
		{
			name:   "config_json_for_a_project_without_a_block",
			files:  map[string]string{"composer.json": `{"config": {"sort-packages": true}}`},
			config: config,
			want:   ofConfig,
			php:    "7.0.0",
		},
		{name: "a_config_json_that_is_not_json", files: map[string]string{"composer.json": `{}`}, config: `{`},
		{
			name: "what_is_neither_text_nor_false_is_left_out",
			files: map[string]string{"composer.json": `{"config": {"platform": {
				"php": true, "ext-a": 8, "ext-b": null, "ext-c": {}, "ext-d": "\u001b[31m", "ext-<x>": "1", "php-foo": "1", "ext-e": "not a version"
			}}}`},
			want: map[string]Simulated{"ext-e": {Version: "not a version", By: SimulatedByManifest}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := readWith(t, tc.files, tc.config)

			if diff := cmp.Diff(tc.want, got.Simulated); diff != "" {
				t.Errorf("ReadProject().Simulated (-want +got):\n%s", diff)
			}

			platform := ""
			if got.Platform != nil {
				platform = got.Platform.String()
			}

			if platform != tc.php {
				t.Errorf("ReadProject().Platform = %q, want %q", platform, tc.php)
			}
		})
	}
}

func TestProvided_SaysWhetherAPackageStandsForTheRequirement(t *testing.T) {
	t.Parallel()

	project := readWith(t, map[string]string{
		"composer.json": `{"replace": {"ext-own": "*"}}`,
		"composer.lock": `{"packages": [
			{"name": "a/any", "provide": {"EXT-Ctype": "*"}},
			{"name": "a/version", "replace": {"ext-mbstring": "1.6.14"}},
			{"name": "a/constraint", "provide": {"ext-iconv": "^1.6"}},
			{"name": "a/number", "provide": {"ext-number": 1}},
			{"name": "a/first", "provide": {"ext-two": "^1"}},
			{"name": "a/second", "provide": {"ext-two": "2.0"}}
		]}`,
	}, "")

	tests := []struct {
		pkg        string
		constraint string
		met        bool
		known      bool
	}{
		{pkg: "ext-own", constraint: "^9", met: true, known: true},
		{pkg: "ext-ctype", constraint: "^9", met: true, known: true},
		{pkg: "ext-mbstring", constraint: "^1.6", met: true, known: true},
		{pkg: "ext-mbstring", constraint: "^2.0", known: true},
		{pkg: "ext-mbstring", constraint: "not a constraint"},
		{pkg: "ext-iconv", constraint: "*"},
		{pkg: "ext-number", constraint: "*"},
		{pkg: "ext-two", constraint: "^2.0", met: true, known: true},
		{pkg: "ext-two", constraint: "^3.0"},
		{pkg: "ext-nobody", constraint: "*", known: true},
	}

	for _, tc := range tests {
		if met, known := project.Provided(tc.pkg, tc.constraint); met != tc.met || known != tc.known {
			t.Errorf("Provided(%q, %q) = %v, %v, want %v, %v", tc.pkg, tc.constraint, met, known, tc.met, tc.known)
		}
	}
}

func FuzzReadProjectPlatform(f *testing.F) {
	f.Add(`{"require": {"PHP": "^8", "ext-gd": "*"}, "conflict": {"ext-psr": "*"}}`, `{"platform-overrides": {"ext-json": false}}`)
	f.Add(`{"config": {"platform": {"php": "8.1"}}, "require-dev": {"lib-curl": "*"}}`, ``)
	f.Add(`{"require": {"ext-\u212a": "*", "php-foo": "*"}}`, `{"packages": [{"require": {"ext-a": "\u001b"}, "provide": {"ext-a": "1"}}]}`)

	f.Fuzz(func(t *testing.T, manifest, lock string) {
		files := map[string]string{"composer.json": manifest}
		if lock != "" {
			files["composer.lock"] = lock
		}

		project, err := ReadProject(writeProject(t, files), "")
		if err != nil {
			return
		}

		assertPlatformOnly(t, project)
	})
}

// assertPlatformOnly fails t when project holds, of what it asks of the platform
// or simulates, anything that is not a package of the platform in printable
// text.
func assertPlatformOnly(t *testing.T, project Project) {
	t.Helper()

	if !slices.IsSortedFunc(project.Requirements, func(a, b Requirement) int { return strings.Compare(a.Package, b.Package) }) {
		t.Errorf("ReadProject().Requirements = %v, want them sorted by package", project.Requirements)
	}

	for _, r := range project.Requirements {
		if !platformName.MatchString(r.Package) || !isPrintable(r.Constraint) || len(r.RequiredBy) == 0 {
			t.Errorf("ReadProject() requires %v, want a name of the platform, a printable constraint and who asks", r)
		}
	}

	for name, simulated := range project.Simulated {
		if !platformName.MatchString(name) || !isPrintable(simulated.Version) {
			t.Errorf("ReadProject() simulates %q as %v, want a name of the platform and printable text", name, simulated)
		}
	}
}
