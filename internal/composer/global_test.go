package composer

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
)

// writeGlobalManifest writes content as the composer.json that Composer
// keeps in the folder of Composer in h.
func writeGlobalManifest(t *testing.T, h home.Home, content string) {
	t.Helper()

	if err := os.MkdirAll(h.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(h.ComposerDir(), manifestFile), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGlobalPackages_ListsTheRequiredPackagesInTheOrderOfTheFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file string
		want []string
	}{
		{
			name: "the_order_of_the_file_and_not_the_alphabet",
			file: `{"require": {"b/tool": "^1.0", "a/tool": "^2.0"}}`,
			want: []string{"b/tool", "a/tool"},
		},
		{
			name: "no_dev_packages_and_no_platform_names",
			file: `{
				"require": {
					"php": ">=8.2", "ext-gd": "*", "lib-icu": "*", "composer-plugin-api": "^2",
					"laravel/installer": "^5.0", "symfony/cli": "*"
				},
				"require-dev": {"phpunit/phpunit": "^11"}
			}`,
			want: []string{"laravel/installer", "symfony/cli"},
		},
		{
			name: "require_after_other_keys_whose_values_are_nested",
			file: `{"config": {"require": {"x/y": "1"}}, "repositories": [{"require": {"z/w": "1"}}], "require": {"a/b": "1"}}`,
			want: []string{"a/b"},
		},
		{
			name: "a_package_named_twice_keeps_its_first_place",
			file: `{"require": {"a/a": "1", "b/b": "1", "a/a": "2"}}`,
			want: []string{"a/a", "b/b"},
		},
		{
			name: "the_last_require_of_the_file_is_the_one_of_composer",
			file: `{"require": {"a/a": "1"}, "require": {"b/b": "1"}}`,
			want: []string{"b/b"},
		},
		{name: "an_empty_object", file: `{}`, want: []string{}},
		{name: "an_empty_require", file: `{"require": {}}`, want: []string{}},
		{name: "only_dev_packages", file: `{"require-dev": {"a/a": "1"}}`, want: []string{}},
		{name: "a_require_that_is_a_list", file: `{"require": ["a/a", "b/b"]}`, want: []string{}},
		{name: "a_require_that_is_null", file: `{"require": null}`, want: []string{}},
		{name: "a_file_that_is_a_list", file: `["a/a"]`, want: []string{}},
		{name: "a_file_that_is_not_json", file: `{"require": {"a/a": "1"`, want: []string{}},
		{name: "an_empty_file", file: ``, want: []string{}},
		{name: "text_after_the_document", file: `{"require": {"a/a": "1"}} x`, want: []string{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)

			writeGlobalManifest(t, h, tc.file)

			got, err := newService(h, "").GlobalPackages()
			if err != nil {
				t.Fatalf("GlobalPackages() error = %v, want none", err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("GlobalPackages() of %s (-want +got):\n%s", tc.file, diff)
			}
		})
	}
}

func TestGlobalPackages_HasNoneWithoutTheFile(t *testing.T) {
	t.Parallel()

	got, err := newService(newHome(t), "").GlobalPackages()
	if err != nil {
		t.Fatalf("GlobalPackages() with no composer folder error = %v, want none", err)
	}

	if diff := cmp.Diff([]string{}, got); diff != "" {
		t.Errorf("GlobalPackages() with no composer folder (-want +got):\n%s", diff)
	}
}

func TestGlobalPackages_NamesThePathOfAFileThatCannotBeRead(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	manifest := filepath.Join(h.ComposerDir(), manifestFile)

	if err := os.MkdirAll(manifest, 0o750); err != nil {
		t.Fatal(err)
	}

	got, err := newService(h, "").GlobalPackages()
	if err == nil || !strings.Contains(err.Error(), manifest) || got != nil {
		t.Errorf("GlobalPackages() with composer.json as a folder = %q, %v, want no names and an error that names %s", got, err, manifest)
	}
}

func FuzzRequiredPackages(f *testing.F) {
	f.Add(`{"require": {"b/tool": "^1.0", "a/tool": "^2.0", "php": ">=8.2", "ext-gd": "*"}, "require-dev": {"c/c": "1"}}`)
	f.Add(`{"require": {"a/a": "1", "a/a": "2"}, "require": {"b/b": "1"}}`)
	f.Add(`{"config": {"require": {"x/y": "1"}}, "repositories": [{"require": []}], "require": {"a/b": "1"}}`)
	f.Add(`{"require": ["a/a"]}`)
	f.Add(`{"require": {"a/a": {"nested": [1, null, true, {"b/b": 1}]}}}`)
	f.Add(`{"require": {"": "1", "/": "1", "\u00e9/\u212a": "1"}}`)
	f.Add(`{"require": `)
	f.Add(`null`)

	f.Fuzz(func(t *testing.T, document string) {
		names := requiredPackages([]byte(document))

		if len(slices.Compact(slices.Sorted(slices.Values(names)))) != len(names) {
			t.Errorf("requiredPackages(%q) = %q, want no name twice", document, names)
		}

		for _, name := range names {
			if !strings.Contains(name, "/") {
				t.Errorf("requiredPackages(%q) holds %q, want only names with a /", document, name)
			}
		}
	})
}
