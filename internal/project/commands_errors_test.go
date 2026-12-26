package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

func TestSync_EachErrorHasItsExitCodeAndText(t *testing.T) {
	t.Parallel()

	one := map[string]build{"8.5": {patch: "8.5.13"}}
	project := projectIn(t, "shop", composerWith("acme/shop-api", "^8.2", "gd"), "")

	tests := []struct {
		name   string
		active string
		builds map[string]build
		dir    string
		args   []string
		code   int
		want   string
	}{
		{
			name:   "no_project",
			active: "8.5",
			builds: one,
			dir:    t.TempDir(),
			args:   []string{"sync"},
			code:   1,
			want: consoletest.ErrorBlock("There is no composer.json or composer.lock here.",
				"Go to the folder of your project and run phpv sync again"),
		},
		{
			name:   "invalid_json",
			active: "8.5",
			builds: one,
			dir:    projectIn(t, "shop", "", "{"),
			args:   []string{"sync"},
			code:   1,
			want:   consoletest.ErrorBlock("composer.lock is not valid JSON", "Fix the file, or run composer validate to see what is wrong with it"),
		},
		{
			name:   "no_version_installed",
			builds: nil,
			dir:    project,
			args:   []string{"sync"},
			code:   1,
			want:   consoletest.ErrorBlock("No PHP version is installed", "Install one with phpv install, like phpv install 8.5"),
		},
		{
			name:   "no_version_active",
			builds: one,
			dir:    project,
			args:   []string{"sync"},
			code:   1,
			want: consoletest.ErrorBlock("No PHP version is active",
				"Choose one with phpv use, like phpv use 8.5, or name a version with --php"),
		},
		{
			name:   "a_version_that_is_not_installed",
			active: "8.5",
			builds: one,
			dir:    project,
			args:   []string{"sync", "--php", "8.3"},
			code:   1,
			want:   consoletest.ErrorBlock("PHP 8.3 is not installed", "Install it with phpv install 8.3"),
		},
		{
			name:   "a_version_that_is_no_minor_version",
			active: "8.5",
			builds: one,
			dir:    project,
			args:   []string{"sync", "--php", "8"},
			code:   2,
			want:   consoletest.ErrorBlock("\"8\" is not a minor version of PHP", "Give a minor version, like 8.5"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, tc.active, tc.builds)

			got := m.run(t, english(), tc.dir, tc.args...)
			if got.code != tc.code || got.stdout != "" || got.stderr != tc.want {
				t.Errorf("phpv %v = exit %d, stdout %q, stderr %q, want exit %d, nothing on stdout and %q",
					tc.args, got.code, got.stdout, got.stderr, tc.code, tc.want)
			}
		})
	}
}

func TestSync_WritesNothingWhenNoVersionIsInstalled(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "", nil)

	got := m.run(t, english(), projectIn(t, "shop", composerWith("acme/shop-api", "^8.2", "gd"), ""), "sync")
	if got.code != 1 {
		t.Errorf("phpv sync with no version installed = exit %d, want 1", got.code)
	}

	if _, err := os.Stat(filepath.Join(m.home.Root(), "config")); err == nil {
		t.Errorf("phpv sync with no version installed wrote the config folder, want nothing written")
	}
}

func TestSync_ADryRunWritesNothingAndAHandEditedPHPIniStopsItUnlessForced(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", laravelBuilds())
	m.turnOn(t, "curl")

	dir, err := m.home.VersionPath("8.4")
	if err != nil {
		t.Fatal(err)
	}

	ini := filepath.Join(dir, "php.ini")
	if err := os.WriteFile(ini, []byte("; my own php.ini\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	global := m.home.GlobalLayerPath()
	before := snapshot(t, m, global)
	project := projectIn(t, "shop", laravelLike(), "")

	stopped := m.run(t, english(), project, "sync", "--dry-run")
	want := consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.4 by hand",
		"Keep the edits with phpv ini import, or run the command again with --force, which replaces the php.ini and keeps a copy of it")

	if stopped.code != 1 || !strings.HasSuffix(stopped.stderr, want) {
		t.Errorf("phpv sync --dry-run over a hand-edited php.ini = exit %d, stderr %q, want exit 1 and %q", stopped.code, stopped.stderr, want)
	}

	if forced := m.run(t, english(), project, "sync", "--dry-run", "--force"); forced.code != 0 {
		t.Errorf("phpv sync --dry-run --force = exit %d, stderr %q, want exit 0", forced.code, forced.stderr)
	}

	if after := snapshot(t, m, global); after != before {
		t.Errorf("the files after phpv sync --dry-run = %q, want them as they were: %q", after, before)
	}
}

func TestSync_ForceSaysWhereItKeptTheHandEditedPHPIni(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", laravelBuilds())
	m.turnOn(t, "curl")

	dir, err := m.home.VersionPath("8.4")
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "php.ini"), []byte("; my own php.ini\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := m.run(t, english(), projectIn(t, "shop", laravelLike(), ""), "sync", "--force")

	want := "The old php.ini is saved as " + filepath.Join("versions", "8.4", "php.ini.phpv-bak")
	if got.code != 0 || !strings.Contains(consoletest.Collapsed(got.shown()), want) {
		t.Errorf("phpv sync --force over a hand-edited php.ini = exit %d, %q, want exit 0 and %q", got.code, got.shown(), want)
	}
}

// snapshot returns the text of the global layer at path, and of the php.ini of
// each version, as one text, so a test can tell that none changed.
func snapshot(t *testing.T, m machine, path string) string {
	t.Helper()

	var all strings.Builder

	layer, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	all.Write(layer)

	for _, minor := range []string{"8.4", "8.5"} {
		dir, err := m.home.VersionPath(minor)
		if err != nil {
			t.Fatal(err)
		}

		data, err := os.ReadFile(filepath.Join(dir, "php.ini"))
		if err != nil {
			t.Fatalf("read the php.ini of %s: %v", minor, err)
		}

		all.Write(data)
	}

	return all.String()
}
