package phpini

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
)

// powerShellIni writes the php.ini that the PowerShell phpv left in minor:
// the base, then its block, with no phpv-hash line. The block turns on gd
// and sets memory_limit, as the PowerShell phpv does, and holds extra, the
// lines of a hand edit, after them.
func powerShellIni(t *testing.T, h home.Home, minor, extra string) string {
	t.Helper()

	block := "\n; phpv: settings written by the PowerShell phpv\n" +
		"extension_dir = \"" + filepath.Join(versionFolder(t, h, minor), "ext") + "\"\n" +
		"memory_limit = -1\n" +
		"extension=gd\n" + extra

	text := string(readBase(t)) + block
	writeFile(t, iniPath(t, h, minor), []byte(text))

	return text
}

// reservedExtensionDir is what Import says of the extension_dir that the
// block of the PowerShell phpv sets: phpv sets that directive itself.
func reservedExtensionDir() LeftOut {
	return LeftOut{Name: "extension_dir", Reason: LeftOutReserved}
}

// twoPowerShellVersions leaves both versions with the php.ini of the
// PowerShell phpv. 8.4 also loads opcache, which 8.5 lacks, and each sets
// date.timezone to another value.
func twoPowerShellVersions(t *testing.T, h home.Home) (old, current string) {
	t.Helper()

	old = powerShellIni(t, h, "8.4", "zend_extension=opcache\ndate.timezone = UTC\n")
	current = powerShellIni(t, h, "8.5", "date.timezone = America/Lima\n")

	return old, current
}

func migrateOK(t *testing.T, s *Service) MigrateResult {
	t.Helper()

	result, err := s.Migrate(t.Context())
	if err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}

	return result
}

func TestMigrate_SendsWhatEveryVersionHasToTheGlobalLayerAndKeepsTheRestInEach(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	old, current := twoPowerShellVersions(t, h)

	got := migrateOK(t, s)

	backup84, backup85 := backupOf(t, h, "8.4"), backupOf(t, h, "8.5")
	want := MigrateResult{
		Global: []ChangedName{
			{Kind: KindExtension, Name: "gd", Value: new("on")},
			{Kind: KindSetting, Name: "memory_limit", Value: new("-1")},
		},
		Versions: []ImportedVersion{
			{
				Version: "8.4",
				Imported: []ChangedName{
					{Kind: KindExtension, Name: "opcache", Value: new("on")},
					{Kind: KindSetting, Name: "date.timezone", Value: new("UTC")},
				},
				LeftOut: []LeftOut{reservedExtensionDir()}, Backup: &backup84, BackupName: backupNameOf("8.4"), Written: true,
			},
			{
				Version:  "8.5",
				Imported: []ChangedName{{Kind: KindSetting, Name: "date.timezone", Value: new("America/Lima")}},
				LeftOut:  []LeftOut{reservedExtensionDir()}, Backup: &backup85, BackupName: backupNameOf("8.5"), Written: true,
			},
		},
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Migrate() (-want +got):\n%s", diff)
	}

	layers := map[string]Layer{
		"global": {Extensions: map[string]bool{"gd": true}, Settings: map[string]string{"memory_limit": "-1"}},
		"8.4":    {Extensions: map[string]bool{"opcache": true}, Settings: map[string]string{"date.timezone": "UTC"}},
		"8.5":    {Settings: map[string]string{"date.timezone": "America/Lima"}},
	}

	for name, wantLayer := range layers {
		path := h.GlobalLayerPath()
		if name != "global" {
			path = mustLayerPath(t, h, name)
		}

		gotLayer, err := ReadLayer(path)
		if err != nil {
			t.Fatalf("ReadLayer(%s) error = %v", path, err)
		}

		if diff := cmp.Diff(wantLayer, gotLayer); diff != "" {
			t.Errorf("layer %s after Migrate() (-want +got):\n%s", name, diff)
		}
	}

	for minor, original := range map[string]string{"8.4": old, "8.5": current} {
		if text := readFile(t, backupOf(t, h, minor)); string(text) != original {
			t.Errorf("backup of %s = %q, want the php.ini of the PowerShell phpv", minor, text)
		}

		assertNoTempFiles(t, versionFolder(t, h, minor))
	}

	assertMigratedIni(t, h, "8.4")
	assertMigratedIni(t, h, "8.5")

	if !loadsOpcache(t, h, "8.4") || loadsOpcache(t, h, "8.5") {
		t.Errorf("after Migrate(), 8.4 loads opcache = %v and 8.5 = %v, want true and false", loadsOpcache(t, h, "8.4"), loadsOpcache(t, h, "8.5"))
	}
}

// assertMigratedIni fails unless the php.ini of minor is now one that phpv
// generated, with what the PowerShell phpv turned on.
func assertMigratedIni(t *testing.T, h home.Home, minor string) {
	t.Helper()

	text := readFile(t, iniPath(t, h, minor))
	file := readIni(text)

	if Edited(text) || !file.extensions["gd"] || file.directives["memory_limit"] != "-1" {
		t.Errorf("php.ini of %s after Migrate() = %q, want one that phpv generated, with gd and memory_limit -1", minor, text)
	}
}

// loadsOpcache reports whether the php.ini of minor loads opcache.
func loadsOpcache(t *testing.T, h home.Home, minor string) bool {
	t.Helper()

	return readIni(readFile(t, iniPath(t, h, minor))).extensions["opcache"]
}

func TestMigrate_KeepsEveryValueInItsVersionLayerWhenTheGlobalLayerExists(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	const globalText = "[settings]\nmax_execution_time = \"30\"\n"

	putLayer(t, h.GlobalLayerPath(), globalText)
	twoPowerShellVersions(t, h)

	got := migrateOK(t, s)

	if len(got.Global) != 0 || got.Global == nil {
		t.Errorf("Migrate() global = %v, want an empty list that stays a list: the global layer existed", got.Global)
	}

	if text := string(readFile(t, h.GlobalLayerPath())); text != globalText {
		t.Errorf("global layer after Migrate() = %q, want it as it was", text)
	}

	wantLayer := Layer{Extensions: map[string]bool{"gd": true}, Settings: map[string]string{"memory_limit": "-1", "date.timezone": "America/Lima"}}
	if diff := cmp.Diff(wantLayer, layerOf(t, h, "8.5")); diff != "" {
		t.Errorf("layer of 8.5 after Migrate() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"8.4", "8.5"}, importedVersions(got)); diff != "" {
		t.Errorf("Migrate() imported versions (-want +got):\n%s", diff)
	}
}

// importedVersions returns the versions that result imported.
func importedVersions(result MigrateResult) []string {
	versions := make([]string, 0, len(result.Versions))
	for _, version := range result.Versions {
		versions = append(versions, version.Version)
	}

	return versions
}

func TestMigrate_AVersionWithoutPHPIniGetsOneFromTheLayers(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	powerShellIni(t, h, "8.4", "")

	got := migrateOK(t, s)

	if diff := cmp.Diff([]string{"8.4"}, importedVersions(got)); diff != "" {
		t.Errorf("Migrate() imported versions (-want +got):\n%s", diff)
	}

	assertMigratedIni(t, h, "8.5")

	if _, err := os.Stat(backupOf(t, h, "8.5")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("backup of 8.5 after Migrate() error = %v, want none: it had no php.ini", err)
	}
}

func TestMigrate_WritesNothingWhenPHPDoesNotStartWithANewPHPIni(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	powerShellIni(t, h, "8.4", "")
	powerShellIni(t, h, "8.5", "phpv_test.startup_error = broken on purpose\n")

	before := snapshot(t, h.Root())

	got, err := s.Migrate(t.Context())

	failed, ok := errors.AsType[*ImportCheckError](err)
	if !ok || failed.Check.Version != "8.5" || failed.Path != iniPath(t, h, "8.5") {
		t.Fatalf("Migrate() error = %v, want an *ImportCheckError with the php.ini of 8.5", err)
	}

	if len(got.Versions) != 0 || len(got.Global) != 0 {
		t.Errorf("Migrate() = %+v with an error that wrote nothing, want no result", got)
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("Migrate() changed the files (-before +after):\n%s", diff)
	}

	assertNoTempFiles(t, versionFolder(t, h, "8.4"))
	assertNoTempFiles(t, versionFolder(t, h, "8.5"))
}

func TestMigrate_WritesNothingWhenABackupCannotBeWritten(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	twoPowerShellVersions(t, h)

	// The backup of 8.4 is there already, with the same text, so it is not
	// one that the migration takes away when it stops.
	writeFile(t, backupOf(t, h, "8.4"), readFile(t, iniPath(t, h, "8.4")))

	// A folder where the backup of 8.5 goes: the backup cannot replace it.
	if err := os.MkdirAll(filepath.Join(backupOf(t, h, "8.5"), "inside"), 0o750); err != nil {
		t.Fatal(err)
	}

	before := snapshot(t, h.Root())

	if _, err := s.Migrate(t.Context()); err == nil {
		t.Fatalf("Migrate() error = nil, want the error of the backup")
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("Migrate() changed the files (-before +after):\n%s", diff)
	}

	assertNoTempFiles(t, versionFolder(t, h, "8.4"))
	assertNoTempFiles(t, versionFolder(t, h, "8.5"))
}

func TestMigrate_StopsAtAVersionWhosePHPIniPhpvGeneratedAndSomeoneEdited(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})
	handEdit(t, h, "8.5", appendLines("display_errors = Off\n"))
	powerShellIni(t, h, "8.4", "")

	before := snapshot(t, h.Root())

	_, err := s.Migrate(t.Context())

	editedErr, ok := errors.AsType[*EditedError](err)
	if !ok || len(editedErr.Files) != 1 || editedErr.Files[0].Version != "8.5" {
		t.Fatalf("Migrate() error = %v, want an *EditedError that names 8.5 alone", err)
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("Migrate() changed the files (-before +after):\n%s", diff)
	}
}

func TestMigrate_ASecondRunImportsAndWritesNothing(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	twoPowerShellVersions(t, h)
	migrateOK(t, s)

	before := snapshot(t, h.Root())

	got := migrateOK(t, s)

	want := MigrateResult{Versions: []ImportedVersion{}, Global: []ChangedName{}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("second Migrate() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("second Migrate() changed the files (-before +after):\n%s", diff)
	}
}

func TestMigrate_LeavesPHPIniFilesThatPhpvGeneratedAlone(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	before := snapshot(t, h.Root())

	got := migrateOK(t, s)

	if len(got.Versions) != 0 || len(got.Global) != 0 {
		t.Errorf("Migrate() = %+v, want nothing imported", got)
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("Migrate() changed the files (-before +after):\n%s", diff)
	}
}

func TestMigrate_WritesNothingWhileAnotherWriterHoldsTheLock(t *testing.T) {
	t.Parallel()

	h, _ := newTestService(t)
	twoPowerShellVersions(t, h)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatalf("Lock error = %v", err)
	}

	t.Cleanup(func() { _ = holder.Release() })

	s := New(home.New(h.Root(), home.Options{LockWait: 10 * time.Millisecond})).WithClock(frozenClock())
	before := snapshot(t, h.Root())

	if _, err := s.Migrate(t.Context()); !isLocked(err) {
		t.Errorf("Migrate() while another writer holds the lock error = %v, want a *home.LockedError", err)
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("Migrate() changed the files without the lock (-before +after):\n%s", diff)
	}
}

func TestPowerShellBlock_RecognizesTheBlockWithNoHash(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want bool
	}{
		{name: "block_with_its_comment_line", text: "memory_limit = 128M\n\n; phpv: block\nmemory_limit = -1\n", want: true},
		{name: "comment_line_with_windows_line_breaks", text: "x = 1\r\n; phpv: block\r\nmemory_limit = -1\r\n", want: true},
		{name: "comment_line_at_the_end_with_no_line_break", text: "x = 1\n; phpv: block", want: true},
		{name: "no_comment_line", text: "memory_limit = -1\nextension=gd\n", want: false},
		{name: "a_comment_of_the_base_that_names_phpv_elsewhere", text: "; see phpv: later\n; phpv is great\n", want: false},
		{name: "indented_comment_line", text: "  ; phpv: block\n", want: false},
		{name: "block_and_a_hash_line", text: "x = 1\n; phpv: block\n; phpv-hash: 0\n", want: false},
		{name: "generated_by_phpv", text: "; ---- Generated by phpv. Do not edit: use phpv ext, phpv ini or phpv config.\n; phpv-hash: 0\n", want: false},
		{name: "empty", text: "", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := PowerShellBlock([]byte(tc.text)); got != tc.want {
				t.Errorf("PowerShellBlock(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}
