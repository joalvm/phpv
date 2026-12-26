package composer

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// writeProject writes each of files, by name and content, into a new
// folder, and returns the folder.
func writeProject(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	return dir
}

func TestReadProject_ReadsTheExtensionsOfEachFileOfTheProject(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{
			name: "only_composer_json",
			files: map[string]string{"composer.json": `{
				"require": {"php": "^8.2", "ext-mbstring": "*", "laravel/framework": "^12.0"},
				"require-dev": {"ext-xdebug": "*", "phpunit/phpunit": "^11"}
			}`},
			want: []string{"mbstring", "xdebug"},
		},
		{
			name: "only_composer_lock",
			files: map[string]string{"composer.lock": `{
				"packages": [
					{"name": "a/a", "require": {"php": ">=8.1", "ext-curl": "*", "ext-json": "*"}},
					{"name": "b/b", "require": {"ext-openssl": "*"}}
				],
				"packages-dev": [
					{"name": "c/c", "require": {"ext-pcov": "*"}}
				],
				"platform": {"php": "^8.2", "ext-gd": "*"},
				"platform-dev": {"ext-intl": "*"}
			}`},
			want: []string{"curl", "gd", "intl", "json", "openssl", "pcov"},
		},
		{
			name: "both_files_with_a_name_in_each",
			files: map[string]string{
				"composer.json": `{"require": {"ext-json": "*", "ext-redis": "*"}}`,
				"composer.lock": `{"packages": [{"require": {"ext-json": "*", "ext-ctype": "*"}}], "platform": {"ext-redis": "*"}}`,
			},
			want: []string{"ctype", "json", "redis"},
		},
		{
			name:  "a_name_that_repeats_in_one_file",
			files: map[string]string{"composer.lock": `{"packages": [{"require": {"ext-json": "*"}}, {"require": {"ext-json": "^1"}}]}`},
			want:  []string{"json"},
		},
		{
			name:  "the_prefix_in_any_case",
			files: map[string]string{"composer.json": `{"require": {"EXT-gd": "*", "Ext-Curl": "*", "eXt-ZIP": "*"}}`},
			want:  []string{"curl", "gd", "zip"},
		},
		{
			name:  "zend_opcache_is_opcache_the_name_of_its_dll",
			files: map[string]string{"composer.json": `{"require": {"ext-zend-opcache": "*"}}`},
			want:  []string{"opcache"},
		},
		{
			name: "what_is_no_extension",
			files: map[string]string{"composer.json": `{"require": {
				"php": "^8.2", "php-64bit": "*", "lib-icu": "*", "lib-ext-fake": "*", "vendor/ext-json": "*",
				"vendor/package": "*", "ext-": "*", "extension-json": "*"
			}}`},
			want: []string{},
		},
		{
			name: "a_key_that_is_no_extension_name_is_skipped_in_every_section",
			files: map[string]string{
				"composer.json": `{
					"require": {"ext-gd": "*", "ext-x\u001b]0;OWNED\u0007\u001b[31mRED": "*"},
					"require-dev": {"ext-mbstring": "*", "ext-a\u0000b": "*"}
				}`,
				"composer.lock": `{
					"packages": [{"require": {"ext-curl": "*", "ext-line\nbreak": "*"}}],
					"packages-dev": [{"require": {"ext-zip": "*", "ext-del\u007f": "*"}}],
					"platform": {"ext-intl": "*", "ext-c1\u009b": "*"},
					"platform-dev": {"ext-pcov": "*", "ext-tab\tname": "*"}
				}`,
			},
			want: []string{"curl", "gd", "intl", "mbstring", "pcov", "zip"},
		},
		{
			name: "a_name_with_a_character_other_than_ascii_letters_digits_underscore_dot_and_dash",
			files: map[string]string{"composer.json": `{"require": {
				"ext-zend opcache": "*", "ext-ñandú": "*", "ext-a/b": "*", "ext-a b": "*", "ext-a:b": "*",
				"ext-a*": "*", "ext-a\\b": "*", "ext-\u212a": "*", "ext-a\u200bb": "*", "ext-a\ud83d\ude00": "*"
			}}`},
			want: []string{},
		},
		{
			name:  "a_name_with_every_character_that_an_extension_name_may_hold",
			files: map[string]string{"composer.json": `{"require": {"ext-Pdo_My.sql-2": "*"}}`},
			want:  []string{"pdo_my.sql-2"},
		},
		{
			name:  "extensions_with_underscore_and_digit",
			files: map[string]string{"composer.json": `{"require": {"ext-pdo_mysql": "*", "ext-sqlite3": "*"}}`},
			want:  []string{"pdo_mysql", "sqlite3"},
		},
		{
			name: "empty_sections_as_php_writes_them",
			files: map[string]string{
				"composer.json": `{"require": [], "require-dev": null}`,
				"composer.lock": `{"packages": [], "packages-dev": null, "platform": [], "platform-dev": []}`,
			},
			want: []string{},
		},
		{
			name:  "sections_of_the_other_file_do_not_count",
			files: map[string]string{"composer.json": `{"platform": {"ext-gd": "*"}, "packages": [{"require": {"ext-curl": "*"}}]}`},
			want:  []string{},
		},
		{
			name:  "a_package_without_requirements",
			files: map[string]string{"composer.lock": `{"packages": [{"name": "a/a"}, "text", {"require": {"ext-zip": "*"}}]}`},
			want:  []string{"zip"},
		},
		{
			name:  "a_file_that_is_null",
			files: map[string]string{"composer.json": `null`, "composer.lock": `{"platform": {"ext-gd": "*"}}`},
			want:  []string{"gd"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			project, err := ReadProject(writeProject(t, tc.files), "")
			if err != nil {
				t.Fatalf("ReadProject() error = %v, want none", err)
			}

			if diff := cmp.Diff(tc.want, extensionNames(project)); diff != "" {
				t.Errorf("the extensions of ReadProject() (-want +got):\n%s", diff)
			}
		})
	}
}

func TestReadProject_ExtensionNamesAreSortedWhateverTheOrderOfTheFiles(t *testing.T) {
	t.Parallel()

	dir := writeProject(t, map[string]string{
		"composer.json": `{"require": {"ext-zip": "*", "ext-bcmath": "*", "ext-mbstring": "*"}}`,
		"composer.lock": `{"packages": [{"require": {"ext-curl": "*"}}], "platform": {"ext-apcu": "*"}}`,
	})

	project, err := ReadProject(dir, "")

	want := []string{"apcu", "bcmath", "curl", "mbstring", "zip"}
	if diff := cmp.Diff(want, extensionNames(project)); err != nil || diff != "" {
		t.Errorf("the extensions of ReadProject() = %v, %v, want the names sorted (-want +got):\n%s", extensionNames(project), err, diff)
	}
}

func TestReadProject_NeitherFileIsAnErrorThatNamesTheFolder(t *testing.T) {
	t.Parallel()

	dir := writeProject(t, map[string]string{"package.json": `{}`})

	_, err := ReadProject(dir, "")

	missing, ok := errors.AsType[*ProjectMissingError](err)
	if !ok || missing.dir != dir {
		t.Errorf("ReadProject(a folder with neither file) error = %v, want a *ProjectMissingError for %s", err, dir)
	}
}

func TestReadProject_AFileThatIsNotJSONIsAnErrorThatNamesIt(t *testing.T) {
	t.Parallel()

	valid := `{"require": {"ext-gd": "*"}}`

	tests := []struct {
		name  string
		files map[string]string
		file  string
	}{
		{name: "composer_json", files: map[string]string{"composer.json": `{"require": `, "composer.lock": valid}, file: "composer.json"},
		{name: "composer_lock", files: map[string]string{"composer.json": valid, "composer.lock": `not json`}, file: "composer.lock"},
		{name: "only_composer_json", files: map[string]string{"composer.json": ``}, file: "composer.json"},
		{name: "json_that_is_no_object", files: map[string]string{"composer.lock": `["ext-gd"]`}, file: "composer.lock"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := ReadProject(writeProject(t, tc.files), "")

			invalid, ok := errors.AsType[*projectInvalidError](err)
			if !ok || invalid.file != tc.file || cmp.Diff(Project{}, got, cmp.AllowUnexported(Project{})) != "" {
				t.Errorf("ReadProject() = %v, %v, want no project and a *projectInvalidError for %s", got, err, tc.file)
			}
		})
	}
}

func TestReadProject_AFileThatCannotBeReadIsNeitherMissingNorInvalid(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "composer.json"), 0o750); err != nil {
		t.Fatal(err)
	}

	_, err := ReadProject(dir, "")
	if _, missing := errors.AsType[*ProjectMissingError](err); err == nil || missing {
		t.Errorf("ReadProject(composer.json is a folder) error = %v, want an error that is not a missing project", err)
	}

	if _, invalid := errors.AsType[*projectInvalidError](err); invalid {
		t.Errorf("ReadProject(composer.json is a folder) error = %v, want an error that is not an invalid file", err)
	}
}

func FuzzReadProject(f *testing.F) {
	f.Add(`{"require": {"php": "^8.2", "ext-mbstring": "*", "laravel/framework": "^12.0"}, "require-dev": {"ext-xdebug": "*"}}`, ``)
	f.Add(`{"require": {"ext-json": "*", "ext-redis": "*"}}`, `{"packages": [{"require": {"ext-json": "*", "ext-ctype": "*"}}], "platform": {"ext-redis": "*"}}`)
	f.Add(`{}`, `{"packages": [{"name": "a/a", "require": {"php": ">=8.1", "ext-curl": "*"}}], "packages-dev": [{"require": {"ext-pcov": "*"}}], "platform": {"ext-gd": "*"}, "platform-dev": {"ext-intl": "*"}}`)
	f.Add(`{"require": {"EXT-GD": "*", "ext-Zend OPcache": "*", "ext-zend-opcache": "*", "ext-": "*", "ext-a b": "*"}}`, `{"packages": null, "platform": []}`)
	f.Add(`{"require": {"ext-ext-gd": "*", "eXt-eXt-0": "*", "ext-\u212a": "*", "ext-g\u00e9": "*"}}`, ``)
	f.Add(`{"require": {"ext-gd": "*"}}`, `[]`)
	f.Add(`{"require": `, `not json`)
	f.Add(`null`, `{"require": {"ext-gd": "*"}}`)

	f.Fuzz(func(t *testing.T, manifest, lock string) {
		dir := writeProject(t, map[string]string{"composer.json": manifest, "composer.lock": lock})

		project, err := ReadProject(dir, "")
		if err != nil {
			return
		}

		names := extensionNames(project)

		if !slices.IsSorted(names) || len(slices.Compact(slices.Clone(names))) != len(names) {
			t.Errorf("ReadProject(%q, %q) asks for the extensions %q, want the names sorted and without repeats", manifest, lock, names)
		}

		for _, name := range names {
			if name == "" || name != strings.ToLower(name) || !isName(name) {
				t.Errorf("ReadProject(%q, %q) asks for %q, want a name in lowercase, of ASCII letters, digits, _, . and -", manifest, lock, name)
			}
		}
	})
}

func TestHasProject_IsTrueForAFolderWithEitherFileWhateverTheyHold(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{name: "manifest", files: map[string]string{"composer.json": `{}`}, want: true},
		{name: "lock", files: map[string]string{"composer.lock": `{}`}, want: true},
		{name: "a_manifest_that_is_not_json", files: map[string]string{"composer.json": `{`}, want: true},
		{name: "neither", files: map[string]string{"package.json": `{}`}, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := HasProject(writeProject(t, test.files)); got != test.want {
				t.Errorf("HasProject() = %v, want %v", got, test.want)
			}
		})
	}

	if HasProject(filepath.Join(t.TempDir(), "gone")) {
		t.Error("HasProject() of a folder that is not there = true, want false")
	}
}

// extensionNames returns the names of the extensions of p, in its order.
func extensionNames(p Project) []string {
	names := make([]string, 0, len(p.Extensions))

	for _, extension := range p.Extensions {
		names = append(names, extension.Name)
	}

	return names
}
