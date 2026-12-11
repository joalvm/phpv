package setup

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// powerShellIni is the end of the php.ini of a version that the PowerShell
// phpv set up: a comment line that starts with "; phpv:", and no
// phpv-hash line.
const powerShellIni = "memory_limit = 128M\n\n; phpv: settings written by the PowerShell phpv\nmemory_limit = -1\n"

// writeText writes text at path, and creates its folder first.
func writeText(t *testing.T, path, text string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("create the folder of %s: %v", path, err)
	}

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// installVersion makes the folder of the minor version in the phpv folder
// of f, with a php.ini that holds ini.
func (f fixture) installVersion(t *testing.T, minor, ini string) {
	t.Helper()

	dir, err := f.home.VersionPath(minor)
	if err != nil {
		t.Fatalf("VersionPath(%q) error = %v", minor, err)
	}

	writeText(t, filepath.Join(dir, "php.ini"), ini)
}

// oldScript lays out the folder of the PowerShell phpv script in a folder
// of its own: phpv.ps1 in the folder script, and phpv.cmd in its subfolder
// bin, which is the folder the user PATH names.
func oldScript(t *testing.T) (script, command string) {
	t.Helper()

	script = filepath.Join(t.TempDir(), "old phpv ñandú")
	command = filepath.Join(script, "bin")

	writeText(t, filepath.Join(script, "phpv.ps1"), "# the old script\n")
	writeText(t, filepath.Join(command, "phpv.cmd"), "@echo off\n")

	return script, command
}

func TestRecognize_FindsEachArtifactOfAPowerShellPhpvAlone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func(t *testing.T, f fixture) (entries []string, want artifacts)
	}{
		{
			name: "php_ini_with_the_block",
			build: func(t *testing.T, f fixture) ([]string, artifacts) {
				t.Helper()

				f.installVersion(t, "8.4", powerShellIni)

				return nil, artifacts{phpIni: true}
			},
		},
		{
			name: "composer_bat",
			build: func(t *testing.T, f fixture) ([]string, artifacts) {
				t.Helper()

				path := filepath.Join(f.home.ComposerDir(), "composer.bat")
				writeText(t, path, "@echo off\n")

				return nil, artifacts{launchers: []string{path}}
			},
		},
		{
			name: "composer_without_extension",
			build: func(t *testing.T, f fixture) ([]string, artifacts) {
				t.Helper()

				path := filepath.Join(f.home.ComposerDir(), "composer")
				writeText(t, path, "#!/bin/sh\n")

				return nil, artifacts{launchers: []string{path}}
			},
		},
		{
			name: "both_composer_launchers",
			build: func(t *testing.T, f fixture) ([]string, artifacts) {
				t.Helper()

				bat := filepath.Join(f.home.ComposerDir(), "composer.bat")
				bare := filepath.Join(f.home.ComposerDir(), "composer")
				writeText(t, bat, "@echo off\n")
				writeText(t, bare, "#!/bin/sh\n")

				return nil, artifacts{launchers: []string{bat, bare}}
			},
		},
		{
			name: "folder_of_the_old_command_on_the_path",
			build: func(t *testing.T, _ fixture) ([]string, artifacts) {
				t.Helper()

				script, command := oldScript(t)

				return []string{`C:\Windows`, command}, artifacts{commandEntries: []string{command}, script: script}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, "")
			entries, want := tc.build(t, f)

			got, err := f.service().recognize(entries)
			if err != nil {
				t.Fatalf("recognize() error = %v", err)
			}

			if diff := cmp.Diff(want, got, cmp.AllowUnexported(artifacts{})); diff != "" {
				t.Errorf("recognize() (-want +got):\n%s", diff)
			}

			if !got.found() {
				t.Errorf("recognize().found() = false, want true")
			}
		})
	}
}

func TestRecognize_FindsNothingInAMachineThatPhpvSetUp(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")

	// A php.ini that phpv generated, and one that nobody wrote a block into,
	// are not what the PowerShell phpv leaves.
	f.installVersion(t, "8.4", powerShellIni+"; phpv-hash: 0123\n")
	f.installVersion(t, "8.5", "memory_limit = 256M\n")

	// A folder that holds phpv.cmd is the old command only when its parent
	// holds phpv.ps1, and the folder of the script itself holds no phpv.cmd.
	lonely := filepath.Join(t.TempDir(), "tools", "bin")
	writeText(t, filepath.Join(lonely, "phpv.cmd"), "@echo off\n")

	script, _ := oldScript(t)

	got, err := f.service().recognize([]string{lonely, script, `C:\missing\bin`, f.home.BinDir()})
	if err != nil {
		t.Fatalf("recognize() error = %v", err)
	}

	if got.found() {
		t.Errorf("recognize() = %+v, want no artifact", got)
	}
}

func TestRecognize_AFolderOfComposerOnThePathIsNoArtifactAlone(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")

	got, err := f.service().recognize([]string{f.home.ComposerDir()})
	if err != nil {
		t.Fatalf("recognize() error = %v", err)
	}

	if diff := cmp.Diff(artifacts{composerEntries: []string{f.home.ComposerDir()}}, got, cmp.AllowUnexported(artifacts{})); diff != "" || got.found() {
		t.Errorf("recognize() = %+v, want the entry listed and no artifact (-want +got):\n%s", got, diff)
	}
}

func TestRecognize_StopsAtAPHPIniThatCannotBeRead(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")

	// A folder in place of the php.ini: no system reads it as a file.
	dir, err := f.home.VersionPath("8.4")
	if err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(dir, "php.ini"), 0o750); err != nil {
		t.Fatal(err)
	}

	if _, err := f.service().recognize(nil); err == nil {
		t.Errorf("recognize() with a folder named php.ini error = nil, want the error of the read")
	}
}
