package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// powerShellExtensions are the extensions that the block of the PowerShell
// phpv turns on, each when the build has its DLL.
func powerShellExtensions() []string {
	return []string{"curl", "fileinfo", "intl", "mbstring", "openssl", "pdo_pgsql", "pgsql", "sodium", "zip"}
}

// writePowerShellIni rewrites the php.ini of the version folder dir as the
// PowerShell phpv wrote it: php.ini-development, then a block with a comment
// line that starts with "; phpv:", extension_dir as the absolute path of
// ext, memory_limit = -1, and extension=<name> for each extension that the
// build has as a DLL. It has no phpv-hash line.
func writePowerShellIni(t *testing.T, dir string) {
	t.Helper()

	base, err := os.ReadFile(filepath.Join(dir, "php.ini-development"))
	if err != nil {
		t.Fatalf("read the base php.ini of %s: %v", dir, err)
	}

	var block strings.Builder

	block.WriteString("\n; phpv: settings written by the PowerShell phpv\n")
	fmt.Fprintf(&block, "extension_dir = \"%s\"\nmemory_limit = -1\n", filepath.Join(dir, "ext"))

	for _, name := range powerShellExtensions() {
		if _, err := os.Stat(filepath.Join(dir, "ext", "php_"+name+".dll")); err == nil {
			fmt.Fprintf(&block, "extension=%s\n", name)
		}
	}

	if err := os.WriteFile(filepath.Join(dir, "php.ini"), append(base, block.String()...), 0o600); err != nil {
		t.Fatalf("write the php.ini of %s: %v", dir, err)
	}
}

// writeOldLaunchers leaves in the phpv folder root what the PowerShell phpv
// kept in its composer folder: composer.phar and the two launchers.
func writeOldLaunchers(t *testing.T, root string) {
	t.Helper()

	dir := filepath.Join(root, "composer")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	for name, text := range map[string]string{"composer.phar": "the phar", "composer.bat": "@echo off\n", "composer": "#!/bin/sh\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// writeOldScript lays out the folder of the PowerShell phpv script beside
// the phpv folder: phpv.ps1 in it, and phpv.cmd in its bin folder, which is
// the folder that the user PATH names. It returns both folders.
func writeOldScript(t *testing.T, root string) (script, command string) {
	t.Helper()

	script = filepath.Join(filepath.Dir(root), "old phpv")
	command = filepath.Join(script, "bin")

	writeOldScriptAt(t, script, command)

	return script, command
}

// writeOldScriptAt writes phpv.ps1 in the folder script and phpv.cmd in the
// folder command, each as the PowerShell phpv left it.
func writeOldScriptAt(t *testing.T, script, command string) {
	t.Helper()

	if err := os.MkdirAll(command, 0o750); err != nil {
		t.Fatal(err)
	}

	for path, text := range map[string]string{
		filepath.Join(script, "phpv.ps1"):  "# the old script\n",
		filepath.Join(command, "phpv.cmd"): "@echo off\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// powerShell is a machine that the PowerShell phpv set up, with the user
// environment of its run, the count of the broadcasts, the folder of the old
// script and the one of its command.
type powerShell struct {
	machine
	key        *platformtest.UserEnvKey
	broadcasts *atomic.Int32
	script     string
	command    string
}

// powerShellMachine returns a machine that the PowerShell phpv set up and
// that phpv setup can run on: PHP 8.4 and 8.5 from fake builds, each with
// the php.ini that the PowerShell phpv wrote and no config folder, the
// launchers of Composer, and a user PATH that holds the old command and the
// composer folder.
func powerShellMachine(t *testing.T) powerShell {
	t.Helper()

	m := extMachine(t)

	for _, minor := range []string{"8.4", "8.5"} {
		writePowerShellIni(t, m.version(minor))
	}

	if err := os.RemoveAll(filepath.Join(m.root, "config")); err != nil {
		t.Fatal(err)
	}

	writeOldLaunchers(t, m.root)

	script, command := writeOldScript(t, m.root)

	key := platformtest.NewUserEnvKey(t)
	key.Set("Path", strings.Join([]string{`C:\Windows`, command, `%PHPV_HOME%\composer`, `%USERPROFILE%\bin`}, ";"))

	binary := filepath.Join(t.TempDir(), "phpv.exe")
	if err := os.WriteFile(binary, []byte("the phpv binary that runs"), 0o700); err != nil {
		t.Fatal(err)
	}

	broadcasts := new(atomic.Int32)
	m = m.runningFrom(binary, "v0.1.0")
	m.userEnvKey = key.Subkey
	m.broadcast = func() error {
		broadcasts.Add(1)

		return nil
	}

	return powerShell{machine: m, key: key, broadcasts: broadcasts, script: script, command: command}
}

func TestSetup_PrintsWhatItMigrated(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"en": {
			"The php.ini of PHP 8.4 now comes from the layers of phpv. The old php.ini is saved as <root>/versions/8.4/php.ini.phpv-bak.",
			"Moved to the global layer, for every version: curl, fileinfo, intl, mbstring, openssl, sodium, zip, memory_limit.",
			"Removed from the user PATH: <tmp>/old phpv/bin, %PHPV_HOME%/composer.",
			"Deleted the old Composer launchers: <root>/composer/composer.bat, <root>/composer/composer.",
			"The old PowerShell phpv is still in <tmp>/old phpv. phpv no longer uses it, and you can delete that folder.",
			"DONE Open a new terminal to use phpv.",
		},
		"es": {
			"El php.ini de PHP 8.4 ahora sale de las capas de phpv. El php.ini anterior se guardó como <root>/versions/8.4/php.ini.phpv-bak.",
			"Pasó a la capa global, para todas las versiones: curl, fileinfo, intl, mbstring, openssl, sodium, zip, memory_limit.",
			"Se quitó del PATH del usuario: <tmp>/old phpv/bin, %PHPV_HOME%/composer.",
			"Se borraron los lanzadores antiguos de Composer: <root>/composer/composer.bat, <root>/composer/composer.",
			"El phpv de PowerShell sigue en <tmp>/old phpv. phpv ya no lo usa, y puedes borrar esa carpeta.",
			"LISTO Abre una terminal nueva para usar phpv.",
		},
	}

	for lang, lines := range tests {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			m := powerShellMachine(t)
			m.machine = m.in(lang)

			got := m.run("setup")
			got.stdout = m.withoutTemp(got.stdout)

			assertShowsWithStderr(t, []string{"setup"}, got, run{}, lines...)
		})
	}
}

func TestSetup_PrintsTheDocumentOfAMigrationAndNullOnTheSecondRun(t *testing.T) {
	t.Parallel()

	m := powerShellMachine(t)

	first := m.run("setup", "--json")
	if first.code != 0 || first.stderr != "" {
		t.Fatalf("phpv setup --json = exit %d, stderr %q, want exit 0 and nothing on stderr", first.code, first.stderr)
	}

	second := m.run("setup", "--json")
	if second.code != 0 || second.stderr != "" {
		t.Fatalf("second phpv setup --json = exit %d, stderr %q, want exit 0 and nothing on stderr", second.code, second.stderr)
	}

	assertGolden(t, m.withoutTemp(first.stdout)+m.withoutTemp(second.stdout))
}

func TestSetup_AMigrationLeavesTheOldScriptAndTheOldPathEntriesGoOnce(t *testing.T) {
	t.Parallel()

	m := powerShellMachine(t)

	m.succeed(t, "setup")

	for _, path := range []string{filepath.Join(m.script, "phpv.ps1"), filepath.Join(m.command, "phpv.cmd")} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s after phpv setup: %v, want the old script untouched", path, err)
		}
	}

	wantPath := filepath.Join(m.root, "bin") + ";" + m.current() + ";" + m.composerBin() + `;C:\Windows;%USERPROFILE%\bin`
	if path, _ := m.key.Value("Path"); path != wantPath || m.broadcasts.Load() != 1 {
		t.Errorf("after phpv setup, the user PATH is %q with %d broadcasts, want %q and one broadcast", path, m.broadcasts.Load(), wantPath)
	}

	for _, minor := range []string{"8.4", "8.5"} {
		if ini := m.iniOf(t, minor); !strings.Contains(ini, "; phpv-hash: ") {
			t.Errorf("the php.ini of %s after phpv setup = %q, want one that phpv generated", minor, ini)
		}
	}
}

// composerBin is the folder of the commands of the global packages of
// Composer, which phpv setup puts in the user PATH after current.
func (m machine) composerBin() string {
	return filepath.Join(m.root, "composer", "vendor", "bin")
}
