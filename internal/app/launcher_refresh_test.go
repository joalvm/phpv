package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// staleLauncher writes the composer.exe of the phpv folder of m, with the
// version file that says version, and the binary of phpv that runs: a file
// of its own, which another size than the old copy tells apart.
func staleLauncher(t *testing.T, m machine, version string) (binary string) {
	t.Helper()

	bin := filepath.Join(m.root, "bin")
	if err := os.MkdirAll(bin, 0o750); err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		filepath.Join(bin, "composer.exe"):      "old launcher",
		filepath.Join(bin, ".launcher-version"): version,
		filepath.Join(t.TempDir(), "phpv.exe"):  "the phpv binary that runs",
	}

	for path, content := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}

		if filepath.Base(path) == "phpv.exe" {
			binary = path
		}
	}

	return binary
}

// launcherState returns the content of the composer.exe of m and the
// content of its version file, "" for a file that is not there.
func launcherState(m machine) (launcher, version string) {
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(m.root, "bin", name))
		if err != nil {
			return ""
		}

		return string(data)
	}

	return read("composer.exe"), read(".launcher-version")
}

func assertLauncherState(t *testing.T, m machine, wantLauncher, wantVersion string) {
	t.Helper()

	gotLauncher, gotVersion := launcherState(m)
	if gotLauncher != wantLauncher || gotVersion != wantVersion {
		t.Errorf("composer.exe holds %q and .launcher-version %q, want %q and %q", gotLauncher, gotVersion, wantLauncher, wantVersion)
	}
}

func TestRefreshLauncher_ACommandCopiesTheBinaryOverAStaleLauncher(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	binary := staleLauncher(t, m, "v0.0.9")
	m = m.runningFrom(binary, "v0.1.0")

	got := m.run("list")
	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv list = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
	}

	assertLauncherState(t, m, "the phpv binary that runs", "v0.1.0")
}

func TestRefreshLauncher_ACommandLeavesTheLauncherOfAnotherBuildAlone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version string
	}{
		{name: "devel_build", version: ""},
		{name: "pseudo_version", version: "v0.1.1-0.20261211093000-3f2a9c1d4e5b"},
		{name: "same_version", version: "v0.0.9"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, map[string]string{"8.5": "8.5.13"})
			binary := staleLauncher(t, m, "v0.0.9")

			got := m.runningFrom(binary, tc.version).run("list")
			if got.code != 0 || got.stderr != "" {
				t.Fatalf("phpv list = exit %d, stderr %q, want exit 0 and nothing on stderr", got.code, got.stderr)
			}

			assertLauncherState(t, m, "old launcher", "v0.0.9")
		})
	}
}

func TestRefreshLauncher_ACommandWithoutALauncherCreatesNone(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	binary := filepath.Join(t.TempDir(), "phpv.exe")

	if err := os.WriteFile(binary, []byte("the phpv binary that runs"), 0o700); err != nil {
		t.Fatal(err)
	}

	m.runningFrom(binary, "v0.1.0").succeed(t, "list")

	if _, err := os.Stat(filepath.Join(m.root, "bin")); !os.IsNotExist(err) {
		t.Errorf("stat of the bin folder after a command without composer.exe = %v, want no folder", err)
	}
}

func TestRefreshLauncher_OnlyARunThatGetsToItsCommandRefreshesTheLauncher(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		args      []string
		refreshed bool
	}{
		{name: "command", args: []string{"list"}, refreshed: true},
		{name: "version_flag", args: []string{"--version"}, refreshed: true},
		{name: "help_command", args: []string{"help", "list"}, refreshed: true},
		{name: "help_flag", args: []string{"list", "--help"}, refreshed: false},
		{name: "flag_error", args: []string{"list", "--bogus"}, refreshed: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, map[string]string{"8.5": "8.5.13"})
			binary := staleLauncher(t, m, "v0.0.9")

			m.runningFrom(binary, "v0.1.0").run(tc.args...)

			if tc.refreshed {
				assertLauncherState(t, m, "the phpv binary that runs", "v0.1.0")

				return
			}

			assertLauncherState(t, m, "old launcher", "v0.0.9")
		})
	}
}

func TestRefreshLauncher_TheLauncherNeverRefreshesItself(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	staleLauncher(t, m, "v0.0.9")

	launcher := filepath.Join(m.root, "bin", "composer.exe")
	m.runningFrom(launcher, "v0.1.0").run("--version")

	assertLauncherState(t, m, "old launcher", "v0.0.9")
}

func TestRefreshLauncher_AFailedCopyKeepsTheResultOfTheCommand(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	staleLauncher(t, m, "v0.0.9")

	gone := filepath.Join(t.TempDir(), "gone", "phpv.exe")
	control := m.runningFrom("", "")
	broken := m.runningFrom(gone, "v0.1.0")

	for _, args := range [][]string{{"list"}, {"current"}, {"use", "8.1"}} {
		want, got := control.run(args...), broken.run(args...)
		if want.code == 0 && args[0] == "use" {
			t.Fatalf("phpv use 8.1 exits with %d, want a failing command in this test", want.code)
		}

		if got != want {
			t.Errorf("phpv %v with a refresh that fails = %+v, want what it gives without one, %+v", args, got, want)
		}
	}

	assertLauncherState(t, m, "old launcher", "v0.0.9")
}

func TestRefreshLauncher_VerboseShowsAFailedCopyOnStderr(t *testing.T) {
	t.Parallel()

	m := newMachine(t, map[string]string{"8.5": "8.5.13"})
	staleLauncher(t, m, "v0.0.9")

	gone := filepath.Join(t.TempDir(), "gone", "phpv.exe")
	got := m.runningFrom(gone, "v0.1.0").run("list", "--verbose")

	if got.code != 0 || !strings.HasPrefix(got.stderr, "phpv: could not refresh the launcher: ") || !strings.Contains(got.stderr, gone) {
		t.Errorf("phpv list --verbose with a refresh that fails = exit %d, stderr %q, want exit 0 and a line on stderr that names %s", got.code, got.stderr, gone)
	}

	json := m.runningFrom(gone, "v0.1.0").run("list", "--verbose", "--json")
	if json.code != 0 || strings.Contains(json.stdout, "refresh") {
		t.Errorf("phpv list --verbose --json with a refresh that fails = exit %d, stdout %q, want exit 0 and no refresh on stdout", json.code, json.stdout)
	}
}

func TestVersion_PrintsTheVersionOfTheRun(t *testing.T) {
	t.Parallel()

	m := newMachine(t, nil)

	assertOutput(t, []string{"--version"}, m.run("--version"), printed("phpv (devel)\n"))
	assertOutput(t, []string{"--version"}, m.runningFrom("", "v0.1.0").run("--version"), printed("phpv v0.1.0\n"))
}
