package composer

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
)

// writeInstalled writes content as the installed.json of the global packages
// of h, and returns its path.
func writeInstalled(t *testing.T, h home.Home, content string) string {
	t.Helper()

	path := filepath.Join(h.ComposerDir(), "vendor", "composer", "installed.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

const twoRequired = `{"require": {"laravel/installer": "^5.0", "phpstan/phpstan": "^2"}}`

func TestGlobalInstalled_TellsWhatComposerWroteOfEachPackage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		installed string
		want      []GlobalPackage
	}{
		{
			name: "in_the_order_of_composer_json",
			installed: `{"packages": [
				{"name": "phpstan/phpstan", "version": "2.1.31", "description": "PHPStan", "bin": ["phpstan", "phpstan.phar"]},
				{"name": "Laravel/Installer", "version": "v5.14.0", "description": "Laravel application installer.", "bin": ["bin/laravel"]},
				{"name": "symfony/console", "version": "v7.0.0"}
			], "dev": true}`,
			want: []GlobalPackage{
				{Name: "laravel/installer", Version: "5.14.0", Description: "Laravel application installer.", Commands: []string{"laravel"}, Installed: true},
				{Name: "phpstan/phpstan", Version: "2.1.31", Description: "PHPStan", Commands: []string{"phpstan"}, Installed: true},
			},
		},
		{
			name: "what_is_not_to_be_trusted_is_cleaned_or_left_out",
			installed: `{"packages": [
				{"name": "laravel/installer", "version": "1.0\u001b[31m", "description": "  Instalación\n\n de\tLaravel \u001b[2J\u202e  ", "bin": ["bin/bién", "bin\\ok.bat", "a/..", "", "bin/ok"]},
				{"name": "phpstan/phpstan", "version": "vx"}
			]}`,
			want: []GlobalPackage{
				{Name: "laravel/installer", Description: "Instalación de Laravel [2J", Commands: []string{"ok"}, Installed: true},
				{Name: "phpstan/phpstan", Version: "vx", Installed: true},
			},
		},
		{
			name:      "a_package_that_is_not_there_and_one_with_no_version",
			installed: `{"packages": [{"name": "phpstan/phpstan"}]}`,
			want:      []GlobalPackage{{Name: "laravel/installer"}, {Name: "phpstan/phpstan", Installed: true}},
		},
		{
			name: "no_installed_json",
			want: []GlobalPackage{{Name: "laravel/installer"}, {Name: "phpstan/phpstan"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)

			writeGlobalManifest(t, h, twoRequired)

			if tc.installed != "" {
				writeInstalled(t, h, tc.installed)
			}

			got, err := newService(h, "").GlobalInstalled()
			if err != nil {
				t.Fatalf("GlobalInstalled() error = %v", err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("GlobalInstalled() (-want +got):\n%s", diff)
			}
		})
	}
}

func TestGlobalInstalled_AnInstalledJSONThatIsNotOfComposer2IsAnErrorBesideTheNames(t *testing.T) {
	t.Parallel()

	for name, installed := range map[string]string{
		"cut_in_half":            `{"packages": [{"name": "laravel/inst`,
		"a_list":                 `[{"name": "laravel/installer", "version": "1.0.0"}]`,
		"no_list_of_packages":    `{"dev": true}`,
		"a_version_that_is_none": `{"packages": [{"name": "laravel/installer", "version": 5}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)

			writeGlobalManifest(t, h, twoRequired)
			path := writeInstalled(t, h, installed)

			got, err := newService(h, "").GlobalInstalled()

			if _, ok := errors.AsType[*installedError](err); !ok || !strings.Contains(err.Error(), path) {
				t.Errorf("GlobalInstalled() error = %v, want an installedError that names %s", err, path)
			}

			if diff := cmp.Diff([]GlobalPackage{{Name: "laravel/installer"}, {Name: "phpstan/phpstan"}}, got); diff != "" {
				t.Errorf("GlobalInstalled() (-want +got):\n%s", diff)
			}
		})
	}
}

func FuzzParseInstalled(f *testing.F) {
	f.Add(`{"packages": [{"name": "a/b", "version": "v1.2.3", "description": "x\ny", "bin": ["bin/a", "a.phar"]}]}`)
	f.Add(`{"packages": [{"name": "a/b", "version": "v\u001b", "description": "\u202e\u0000", "bin": ["..", "/", "\\"]}]}`)
	f.Add(`{"packages": null}`)
	f.Add(`[]`)
	f.Add(`{"packages": [{"bin": "a"}]}`)

	f.Fuzz(func(t *testing.T, document string) {
		installed, err := parseInstalled([]byte(document))
		if err != nil {
			return
		}

		for name, entry := range installed {
			checkDescribed(t, document, described(name, entry))
		}
	})
}

// checkDescribed fails when p holds something that the terminal must not get.
func checkDescribed(t *testing.T, document string, p GlobalPackage) {
	t.Helper()

	plain := func(text string) bool {
		return !strings.ContainsFunc(text, func(r rune) bool { return r < ' ' || r > '~' })
	}

	if !plain(p.Version) || strings.ContainsFunc(p.Description, func(r rune) bool { return !unicode.IsPrint(r) }) {
		t.Errorf("parseInstalled(%q) gives the version %q and the description %q", document, p.Version, p.Description)
	}

	for _, command := range p.Commands {
		if command == "" || !plain(command) || strings.ContainsAny(command, `/\`) {
			t.Errorf("parseInstalled(%q) gives the command %q", document, command)
		}
	}

	if len(slices.Compact(slices.Sorted(slices.Values(p.Commands)))) != len(p.Commands) {
		t.Errorf("parseInstalled(%q) gives %q, want no command twice", document, p.Commands)
	}
}
