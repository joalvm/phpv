package setup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// base is the php.ini-development of the fake builds.
const base = "; base php.ini\nmemory_limit = 128M\nerror_reporting = E_ALL\n"

// linkFakePHP puts the fake PHP at path: as a hard link, which copies
// nothing, or else as a copy.
func linkFakePHP(t *testing.T, fake, path string) {
	t.Helper()

	if err := os.Link(fake, path); err == nil {
		return
	}

	data, err := os.ReadFile(fake)
	if err != nil {
		t.Fatalf("read the fake PHP %s: %v", fake, err)
	}

	if err := platform.CreateFile(path, 0o700, bytes.NewReader(data)); err != nil {
		t.Fatalf("copy the fake PHP to %s: %v", path, err)
	}
}

// powerShellVersion installs the fake build of minor, with gd, and the
// php.ini that the PowerShell phpv wrote: the base, then its block, which
// turns on gd and sets memory_limit, then extra. It returns that php.ini.
func (f fixture) powerShellVersion(t *testing.T, minor, extra string) string {
	t.Helper()

	dir, err := f.home.VersionPath(minor)
	if err != nil {
		t.Fatalf("VersionPath(%q) error = %v", minor, err)
	}

	ext := filepath.Join(dir, "ext")
	if err := os.MkdirAll(ext, 0o750); err != nil {
		t.Fatalf("create %s: %v", ext, err)
	}

	linkFakePHP(t, phpexectest.Build(t), filepath.Join(dir, "php.exe"))
	platformtest.WritePE(t, filepath.Join(ext, "php_gd.dll"), platformtest.PE{Exports: []string{"get_module"}})
	writeText(t, filepath.Join(dir, "php.ini-development"), base)

	text := base + "\n; phpv: settings written by the PowerShell phpv\n" +
		"extension_dir = \"" + ext + "\"\nmemory_limit = -1\nextension=gd\n" + extra
	writeText(t, filepath.Join(dir, "php.ini"), text)

	return text
}

// powerShellMachine is a machine that the PowerShell phpv set up: versions
// 8.4 and 8.5, the launchers and the PATH entries of Composer, and the old
// command, whose script folder is script.
type powerShellMachine struct {
	fixture
	key     *platformtest.UserEnvKey
	script  string
	command string
	// ini is the php.ini of each version, before the migration.
	ini map[string]string
}

// newPowerShellMachine sets a PowerShell phpv up in a new phpv folder and
// user environment.
func newPowerShellMachine(t *testing.T) powerShellMachine {
	t.Helper()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)
	script, command := oldScript(t)

	key.Set("Path", strings.Join([]string{`C:\Windows`, command, `%PHPV_HOME%\composer`, `%USERPROFILE%\bin`}, ";"))

	writeText(t, filepath.Join(f.home.ComposerDir(), "composer.phar"), "the phar")
	writeText(t, filepath.Join(f.home.ComposerDir(), "composer.bat"), "@echo off\n")
	writeText(t, filepath.Join(f.home.ComposerDir(), "composer"), "#!/bin/sh\n")

	return powerShellMachine{
		fixture: f, key: key, script: script, command: command,
		ini: map[string]string{
			"8.4": f.powerShellVersion(t, "8.4", "date.timezone = UTC\n"),
			"8.5": f.powerShellVersion(t, "8.5", "date.timezone = America/Lima\n"),
		},
	}
}

// backupOf returns the path where the migration backs up the php.ini of
// minor.
func (m powerShellMachine) backupOf(t *testing.T, minor string) string {
	t.Helper()

	dir, err := m.home.VersionPath(minor)
	if err != nil {
		t.Fatal(err)
	}

	return filepath.Join(dir, "php.ini.phpv-bak")
}

// exists reports whether a file or folder is at path.
func exists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

func TestRun_MigratesAPowerShellPhpvInstallation(t *testing.T) {
	t.Parallel()

	m := newPowerShellMachine(t)

	got, err := m.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	reserved := phpini.LeftOut{Name: "extension_dir", Reason: phpini.LeftOutReserved}
	backup84, backup85 := m.backupOf(t, "8.4"), m.backupOf(t, "8.5")
	want := &Migration{
		Versions: []phpini.ImportedVersion{
			{
				Version:  "8.4",
				Imported: []phpini.ChangedName{{Kind: phpini.KindSetting, Name: "date.timezone", Value: new("UTC")}},
				LeftOut:  []phpini.LeftOut{reserved}, Backup: &backup84, BackupName: `versions\8.4\php.ini.phpv-bak`, Written: true,
			},
			{
				Version:  "8.5",
				Imported: []phpini.ChangedName{{Kind: phpini.KindSetting, Name: "date.timezone", Value: new("America/Lima")}},
				LeftOut:  []phpini.LeftOut{reserved}, Backup: &backup85, BackupName: `versions\8.5\php.ini.phpv-bak`, Written: true,
			},
		},
		Global: []phpini.ChangedName{
			{Kind: phpini.KindExtension, Name: "gd", Value: new("on")},
			{Kind: phpini.KindSetting, Name: "memory_limit", Value: new("-1")},
		},
		Deleted: []string{
			filepath.Join(m.home.ComposerDir(), "composer.bat"),
			filepath.Join(m.home.ComposerDir(), "composer"),
		},
		OldScript: &m.script,
		OldFiles:  []string{},
	}

	// How long PHP took to start with each php.ini is not part of what setup
	// says, and it is not the same twice.
	if diff := cmp.Diff(want, got.Migration, cmpopts.IgnoreFields(phpini.ImportedVersion{}, "Took")); diff != "" {
		t.Errorf("Run() migration (-want +got):\n%s", diff)
	}

	if want := []string{m.command, `%PHPV_HOME%\composer`}; cmp.Diff(want, got.Path.Removed) != "" {
		t.Errorf("Run() removed %q from the PATH, want %q", got.Path.Removed, want)
	}

	wantPath := phpvPath(m.home) + `;C:\Windows;%USERPROFILE%\bin`
	if path, _ := m.key.Value("Path"); path != wantPath {
		t.Errorf("user PATH after Run() = %q, want %q", path, wantPath)
	}

	if *m.broadcasts != 1 {
		t.Errorf("Run() broadcast %d times, want once for the added and the removed entries", *m.broadcasts)
	}

	for minor, original := range m.ini {
		text, err := os.ReadFile(filepath.Join(filepath.Dir(m.backupOf(t, minor)), "php.ini"))
		if err != nil || phpini.Edited(text) {
			t.Errorf("php.ini of %s after Run() = %q, %v, want one that phpv generated", minor, text, err)
		}

		if backup, _ := os.ReadFile(m.backupOf(t, minor)); string(backup) != original {
			t.Errorf("backup of %s = %q, want the php.ini of the PowerShell phpv", minor, backup)
		}
	}

	assertKept(t, m)
}

// assertKept fails the test when the migration touched what it keeps:
// composer.phar, the old script and its command, and no old launcher is
// left.
func assertKept(t *testing.T, m powerShellMachine) {
	t.Helper()

	for _, path := range []string{
		m.home.ComposerPharPath(), filepath.Join(m.script, "phpv.ps1"), filepath.Join(m.command, "phpv.cmd"),
	} {
		if !exists(path) {
			t.Errorf("%s is gone after the migration, want it kept", path)
		}
	}

	for _, name := range []string{"composer.bat", "composer"} {
		if exists(filepath.Join(m.home.ComposerDir(), name)) {
			t.Errorf("composer\\%s is left after the migration, want it deleted", name)
		}
	}
}

func TestRun_AMigrationWhosePHPNeverEndsStopsAfterTheWait(t *testing.T) {
	t.Parallel()

	const wait = 300 * time.Millisecond

	m := newPowerShellMachine(t)
	m.options.PHPWait = wait

	dir := filepath.Dir(m.backupOf(t, "8.4"))
	phpexectest.Hang(t, dir)

	_, err := m.service().Run(t.Context())
	if timeout, ok := errors.AsType[*phpexec.TimeoutError](err); !ok || timeout.Wait != wait || timeout.Exe != filepath.Join(dir, "php.exe") {
		t.Errorf("Run() with a PHP 8.4 that never ends error = %v, want a *phpexec.TimeoutError of it after %s", err, wait)
	}

	if exists(m.backupOf(t, "8.4")) || !exists(filepath.Join(m.home.ComposerDir(), "composer.bat")) {
		t.Errorf("Run() that stopped in the layers wrote a backup or deleted a launcher, want neither")
	}
}

func TestRun_ASecondRunRecognizesNothingAndMigratesNothing(t *testing.T) {
	t.Parallel()

	m := newPowerShellMachine(t)

	if _, err := m.service().Run(t.Context()); err != nil {
		t.Fatalf("first Run() error = %v", err)
	}

	before := m.key.Snapshot()

	got, err := m.service().Run(t.Context())
	if err != nil {
		t.Fatalf("second Run() error = %v", err)
	}

	if got.Migration != nil || len(got.Path.Removed) != 0 {
		t.Errorf("second Run() migrated %+v and removed %q, want nothing", got.Migration, got.Path.Removed)
	}

	if diff := cmp.Diff(before, m.key.Snapshot()); diff != "" {
		t.Errorf("the user environment after a second Run() (-first +second):\n%s", diff)
	}

	if *m.broadcasts != 1 {
		t.Errorf("two Run() broadcast %d times, want once, for the first alone", *m.broadcasts)
	}
}

func TestRun_DeletesTheOldLaunchersWhenTheyAreTheOnlyArtifact(t *testing.T) {
	t.Parallel()

	f := newFixture(t, platformtest.NewUserEnvKey(t).Subkey)
	writeText(t, filepath.Join(f.home.ComposerDir(), "composer.bat"), "@echo off\n")

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := &Migration{
		Versions: []phpini.ImportedVersion{}, Global: []phpini.ChangedName{},
		Deleted: []string{filepath.Join(f.home.ComposerDir(), "composer.bat")}, OldFiles: []string{},
	}
	if diff := cmp.Diff(want, got.Migration); diff != "" {
		t.Errorf("Run() migration (-want +got):\n%s", diff)
	}

	if exists(filepath.Join(f.home.ComposerDir(), "composer.bat")) {
		t.Errorf("composer.bat is left after Run(), want it deleted")
	}

	if len(got.Path.Removed) != 0 {
		t.Errorf("Run() removed %q from a PATH without the old entries, want nothing", got.Path.Removed)
	}
}

func TestRun_RemovesTheOldCommandFromThePathWhenItIsTheOnlyArtifact(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)
	script, command := oldScript(t)

	// The folder of composer is on the PATH with the old command.
	key.Set("Path", strings.Join([]string{command, f.home.ComposerDir(), `C:\Windows`}, ";"))

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := &Migration{Versions: []phpini.ImportedVersion{}, Global: []phpini.ChangedName{}, Deleted: []string{}, OldFiles: []string{}, OldScript: &script}
	if diff := cmp.Diff(want, got.Migration); diff != "" {
		t.Errorf("Run() migration (-want +got):\n%s", diff)
	}

	if want := []string{command, f.home.ComposerDir()}; cmp.Diff(want, got.Path.Removed) != "" {
		t.Errorf("Run() removed %q from the PATH, want %q", got.Path.Removed, want)
	}

	if path, _ := key.Value("Path"); path != phpvPath(f.home)+`;C:\Windows` {
		t.Errorf("user PATH after Run() = %q, want the old entries gone and the folders of phpv in front", path)
	}

	if !exists(filepath.Join(script, "phpv.ps1")) || !exists(filepath.Join(command, "phpv.cmd")) {
		t.Errorf("the old script or its command is gone after Run(), want the folder of the old script untouched")
	}
}

func TestRun_AMigrationThatFailsLeavesThePathAndTheOldLaunchersAsTheyWere(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)
	_, command := oldScript(t)

	// PHP does not start with the new php.ini of 8.5, so nothing is written.
	f.powerShellVersion(t, "8.4", "")
	broken := f.powerShellVersion(t, "8.5", "phpv_test.startup_error = broken on purpose\n")

	original := strings.Join([]string{`C:\Windows`, command, `%PHPV_HOME%\composer`}, ";")
	key.Set("Path", original)
	writeText(t, filepath.Join(f.home.ComposerDir(), "composer.bat"), "@echo off\n")

	got, err := f.service().Run(t.Context())

	if checkErr, ok := errors.AsType[*phpini.CheckError](err); !ok || checkErr.Version != "8.5" {
		t.Fatalf("Run() error = %v, want the *phpini.CheckError of 8.5", err)
	}

	if got.Migration != nil || len(got.Path.Removed) != 0 {
		t.Errorf("Run() = migration %+v and removed %q, want neither", got.Migration, got.Path.Removed)
	}

	if path, _ := key.Value("Path"); path != phpvPath(f.home)+";"+original {
		t.Errorf("user PATH after a Run() that failed = %q, want the old entries kept behind the folders of phpv", path)
	}

	if !exists(filepath.Join(f.home.ComposerDir(), "composer.bat")) {
		t.Errorf("composer.bat is gone after a Run() whose migration failed, want it kept")
	}

	dir, _ := f.home.VersionPath("8.5")
	if text, _ := os.ReadFile(filepath.Join(dir, "php.ini")); string(text) != broken {
		t.Errorf("php.ini of 8.5 after a Run() that failed = %q, want the old one", text)
	}

	if *f.broadcasts != 1 {
		t.Errorf("Run() broadcast %d times, want once, for the folders it put on the PATH", *f.broadcasts)
	}
}

func TestRun_AnOldLauncherThatStaysInUseStopsAfterThePathAndTheNextRunDeletesIt(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)
	_, command := oldScript(t)

	key.Set("Path", command)

	bat := filepath.Join(f.home.ComposerDir(), "composer.bat")
	writeText(t, bat, "@echo off\n")

	release := platformtest.HoldOpen(t, bat)

	got, err := f.service().Run(t.Context())
	if err == nil {
		t.Fatalf("Run() with composer.bat in use error = nil, want an error")
	}

	if want := []string{command}; cmp.Diff(want, got.Path.Removed) != "" || *f.broadcasts != 1 {
		t.Errorf("Run() removed %q and broadcast %d times, want %q removed and announced once", got.Path.Removed, *f.broadcasts, want)
	}

	release()

	again, err := f.service().Run(t.Context())
	if err != nil || again.Migration == nil || cmp.Diff([]string{bat}, again.Migration.Deleted) != "" {
		t.Fatalf("second Run() = %+v, %v, want composer.bat deleted", again.Migration, err)
	}
}
