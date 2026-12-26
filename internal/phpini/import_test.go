package phpini

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/home"
)

// importOK runs Import, and stops the test when it fails.
func importOK(t *testing.T, s *Service, version string) ImportResult {
	t.Helper()

	result, err := s.Import(t.Context(), ImportRequest{Version: version})
	if err != nil {
		t.Fatalf("Import(%q) error = %v", version, err)
	}

	return result
}

// ignoreLooked leaves out of a comparison of results the versions that the
// import looked at, which the tests of the command cover.
func ignoreLooked() cmp.Option { return cmpopts.IgnoreFields(ImportResult{}, "Looked") }

// handEdit rewrites the php.ini of minor in h with edit, as a user would by
// hand, and returns the text it wrote.
func handEdit(t *testing.T, h home.Home, minor string, edit func(string) string) string {
	t.Helper()

	path := iniPath(t, h, minor)
	text := edit(string(readFile(t, path)))
	writeFile(t, path, []byte(text))

	return text
}

// appendLines returns an edit that adds lines at the end of a php.ini.
func appendLines(lines string) func(string) string {
	return func(text string) string { return text + lines }
}

// backupOf returns the path of the backup of the php.ini of minor in h.
func backupOf(t *testing.T, h home.Home, minor string) string {
	t.Helper()

	return filepath.Join(versionFolder(t, h, minor), backupName)
}

// backupNameOf returns the backup of the php.ini of minor as phpv names it.
func backupNameOf(minor string) string {
	return filepath.Join("versions", minor, backupName)
}

// layerOf reads the version layer of minor in h.
func layerOf(t *testing.T, h home.Home, minor string) Layer {
	t.Helper()

	path, err := h.LayerPath(minor)
	if err != nil {
		t.Fatalf("LayerPath(%q) error = %v", minor, err)
	}

	layer, err := ReadLayer(path)
	if err != nil {
		t.Fatalf("ReadLayer(%s) error = %v", path, err)
	}

	return layer
}

func TestImport_MovesEditsOfTheBaseIntoTheVersionLayer(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	other := readFile(t, iniPath(t, h, "8.5"))
	edited := handEdit(t, h, "8.4", func(text string) string {
		text = strings.Replace(text, ";extension=gd", "extension=gd", 1)

		return strings.Replace(text, "error_reporting = E_ALL", "error_reporting = E_ALL & ~E_NOTICE", 1)
	})

	got := importOK(t, s, "")

	backup := backupOf(t, h, "8.4")
	want := ImportResult{Versions: []ImportedVersion{{
		Version: "8.4",
		Imported: []ChangedName{
			{Kind: KindExtension, Name: "gd", Value: new("on")},
			{Kind: KindSetting, Name: "error_reporting", Value: new("E_ALL & ~E_NOTICE")},
		},
		LeftOut: []LeftOut{},
		Backup:  &backup, BackupName: backupNameOf("8.4"),
		Written: true,
	}}}

	if diff := cmp.Diff(want, got, ignoreLooked()); diff != "" {
		t.Errorf("Import(everything) result (-want +got):\n%s", diff)
	}

	wantLayer := Layer{Extensions: map[string]bool{"gd": true}, Settings: map[string]string{"error_reporting": "E_ALL & ~E_NOTICE"}}
	if diff := cmp.Diff(wantLayer, layerOf(t, h, "8.4")); diff != "" {
		t.Errorf("layer of 8.4 after Import (-want +got):\n%s", diff)
	}

	if text := readFile(t, backup); string(text) != edited {
		t.Errorf("backup = %q, want the php.ini as it was edited", text)
	}

	ini := readFile(t, iniPath(t, h, "8.4"))

	file := readIni(ini)
	if Edited(ini) || !file.extensions["gd"] || file.directives["error_reporting"] != "E_ALL & ~E_NOTICE" || file.directives["memory_limit"] != "512M" {
		t.Errorf("php.ini of 8.4 after Import = %q, want it written by phpv with the edits and the global memory_limit", ini)
	}

	if text := readFile(t, iniPath(t, h, "8.5")); string(text) != string(other) {
		t.Errorf("php.ini of 8.5 changed, but it had no hand edit")
	}

	assertNoTempFiles(t, versionFolder(t, h, "8.4"))
}

func TestImport_MovesEditsOfTheBlockIntoTheVersionLayer(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, gdOn(), ApplyOptions{})
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	handEdit(t, h, "8.4", func(text string) string {
		text = strings.Replace(text, "\nextension=php_gd.dll\n", "\n", 1)

		return strings.Replace(text, "memory_limit = 512M", "memory_limit = 1G", 1)
	})

	got := importOK(t, s, "")

	wantImported := []ChangedName{
		{Kind: KindExtension, Name: "gd", Value: new("off")},
		{Kind: KindSetting, Name: "memory_limit", Value: new("1G")},
	}
	if len(got.Versions) != 1 || got.Versions[0].Version != "8.4" || !got.Versions[0].Written {
		t.Fatalf("Import(everything) = %+v, want 8.4 written, alone", got)
	}

	if diff := cmp.Diff(wantImported, got.Versions[0].Imported); diff != "" {
		t.Errorf("Import(everything) imported (-want +got):\n%s", diff)
	}

	wantLayer := Layer{Extensions: map[string]bool{"gd": false}, Settings: map[string]string{"memory_limit": "1G"}}
	if diff := cmp.Diff(wantLayer, layerOf(t, h, "8.4")); diff != "" {
		t.Errorf("layer of 8.4 after Import (-want +got):\n%s", diff)
	}

	file := readIni(readFile(t, iniPath(t, h, "8.4")))
	if file.extensions["gd"] || file.directives["memory_limit"] != "1G" {
		t.Errorf("php.ini of 8.4 after Import = %+v, want gd off and memory_limit 1G", file)
	}

	assertGlobalLayer(t, h, Layer{Extensions: map[string]bool{"gd": true}, Settings: map[string]string{"memory_limit": "512M"}})
}

// assertGlobalLayer fails the test unless the global layer of h is want.
func assertGlobalLayer(t *testing.T, h home.Home, want Layer) {
	t.Helper()

	got, err := ReadLayer(h.GlobalLayerPath())
	if err != nil {
		t.Fatalf("ReadLayer(global) error = %v", err)
	}

	if diff := cmp.Diff(want, got, ignoreLooked()); diff != "" {
		t.Errorf("global layer after Import (-want +got):\n%s", diff)
	}
}

func TestImport_ComparesAPHPIniWithoutHashAgainstTheBase(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	writeFile(t, iniPath(t, h, "8.5"), append(readBase(t), "extension=gd\nmemory_limit = 256M\n"...))

	got := importOK(t, s, "")

	backup := backupOf(t, h, "8.5")
	// 8.4 has no php.ini, which is late: it gets one, and nothing is
	// imported.
	want := ImportResult{Versions: []ImportedVersion{{
		Version: "8.4", Imported: []ChangedName{}, LeftOut: []LeftOut{}, Written: true,
	}, {
		Version: "8.5",
		Imported: []ChangedName{
			{Kind: KindExtension, Name: "gd", Value: new("on")},
			{Kind: KindSetting, Name: "memory_limit", Value: new("256M")},
		},
		LeftOut: []LeftOut{},
		Backup:  &backup, BackupName: backupNameOf("8.5"),
		Written: true,
	}}}

	if diff := cmp.Diff(want, got, ignoreLooked()); diff != "" {
		t.Errorf("Import(everything) result (-want +got):\n%s", diff)
	}

	if Edited(readFile(t, iniPath(t, h, "8.5"))) {
		t.Errorf("php.ini of 8.5 after Import is still edited, want it written by phpv")
	}
}

func TestImport_LeavesAnUneditedPHPIniAlone(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	before := snapshot(t, h.Root())

	tests := []struct {
		name    string
		version string
		want    ImportResult
	}{
		{name: "no_version_takes_none", want: ImportResult{Versions: []ImportedVersion{}}},
		{name: "one_version_takes_it_and_writes_nothing", version: "8.5", want: ImportResult{Versions: []ImportedVersion{{Version: "8.5", Imported: []ChangedName{}, LeftOut: []LeftOut{}}}}},
	}

	for _, tc := range tests {
		got := importOK(t, s, tc.version)

		if diff := cmp.Diff(tc.want, got, ignoreLooked()); diff != "" {
			t.Errorf("Import(%q) result, %s (-want +got):\n%s", tc.version, tc.name, diff)
		}

		if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
			t.Errorf("Import(%q) changed the files, %s (-before +after):\n%s", tc.version, tc.name, diff)
		}
	}
}

func TestImport_BacksUpAndRegeneratesAnEditedPHPIniWithNoDifference(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"", "8.5"} {
		t.Run("version_"+version, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})

			edited := handEdit(t, h, "8.5", appendLines("; a note of mine\n"))

			got := importOK(t, s, version)

			backup := backupOf(t, h, "8.5")
			want := ImportResult{Versions: []ImportedVersion{{Version: "8.5", Imported: []ChangedName{}, LeftOut: []LeftOut{}, Backup: &backup, BackupName: backupNameOf("8.5"), Written: true}}}

			if diff := cmp.Diff(want, got, ignoreLooked()); diff != "" {
				t.Errorf("Import(%q) result (-want +got):\n%s", version, diff)
			}

			if text := readFile(t, backup); string(text) != edited {
				t.Errorf("backup = %q, want the edited php.ini", text)
			}

			if Edited(readFile(t, iniPath(t, h, "8.5"))) {
				t.Errorf("php.ini after Import(%q) is still edited, want it written by phpv", version)
			}
		})
	}
}

func TestImport_KeepsTheBackupOfAnEarlierImport(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	writeFile(t, backupOf(t, h, "8.4"), []byte("an older backup\n"))

	edited := handEdit(t, h, "8.4", appendLines("display_errors = Off\n"))

	got := importOK(t, s, "")

	if text := readFile(t, backupOf(t, h, "8.4")); string(text) != "an older backup\n" {
		t.Errorf("the older backup = %q, want it as it was: it may be the only copy of what that import left out", text)
	}

	second := backupOf(t, h, "8.4") + ".2"
	if text := readFile(t, second); string(text) != edited {
		t.Errorf("%s = %q, want the php.ini that the import replaced", second, text)
	}

	if backup := got.Versions[0].Backup; backup == nil || *backup != second {
		t.Errorf("Import() names the backup %v, want %s", backup, second)
	}
}

func TestImport_KeepsTheCommentsAndOrderOfTheVersionLayer(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	layer := "# my notes on 8.4\n[settings]\n# the limit\nmemory_limit = \"1G\"\n"
	putLayer(t, filepath.Join(h.ConfigDir(), "8.4.toml"), layer)
	applyOK(t, s, Change{Version: "8.4"}, ApplyOptions{})

	handEdit(t, h, "8.4", appendLines("display_errors = Off\n"))

	importOK(t, s, "")

	text := string(readFile(t, filepath.Join(h.ConfigDir(), "8.4.toml")))
	for _, want := range []string{"# my notes on 8.4", "# the limit", "memory_limit = \"1G\"", "display_errors = \"Off\""} {
		if !strings.Contains(text, want) {
			t.Errorf("layer of 8.4 after Import = %q, want it to hold %q", text, want)
		}
	}

	if strings.Index(text, "memory_limit") > strings.Index(text, "display_errors") {
		t.Errorf("layer of 8.4 after Import = %q, want memory_limit before display_errors", text)
	}
}

func TestImport_TakesNothingTwice(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})
	handEdit(t, h, "8.4", appendLines("display_errors = Off\n"))

	importOK(t, s, "")

	if got := importOK(t, s, ""); len(got.Versions) != 0 {
		t.Errorf("Import(everything) after an import = %+v, want no version", got)
	}
}

func TestImport_FailsWithoutChangingAFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version string
		setup   func(*testing.T, home.Home)
		match   func(error) bool
	}{
		{
			name:    "version_that_is_not_installed",
			version: "8.3",
			match:   func(err error) bool { _, ok := errors.AsType[*NotInstalledError](err); return ok },
		},
		{
			name:  "global_layer_that_is_not_toml",
			setup: brokenLayer("global.toml"),
			match: func(err error) bool { return errors.Is(err, ErrSyntax) },
		},
		{
			name:  "version_layer_that_is_not_toml",
			setup: brokenLayer("8.4.toml"),
			match: func(err error) bool { return errors.Is(err, ErrSyntax) },
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})
			handEdit(t, h, "8.4", appendLines("display_errors = Off\n"))

			if tc.setup != nil {
				tc.setup(t, h)
			}

			before := snapshot(t, h.Root())

			if _, err := s.Import(t.Context(), ImportRequest{Version: tc.version}); !tc.match(err) {
				t.Errorf("Import(%q) error = %v, want the %s error", tc.version, err, tc.name)
			}

			if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
				t.Errorf("Import(%q) changed the files (-before +after):\n%s", tc.version, diff)
			}
		})
	}
}

func TestImport_WaitsForTheLockAndGivesUp(t *testing.T) {
	t.Parallel()

	h, _ := newTestService(t)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatalf("Lock error = %v", err)
	}

	t.Cleanup(func() { _ = holder.Release() })

	s := New(home.New(h.Root(), home.Options{LockWait: 10 * time.Millisecond})).WithClock(frozenClock())

	if _, err := s.Import(t.Context(), ImportRequest{}); !isLocked(err) {
		t.Errorf("Import() error = %v, want the lock error", err)
	}
}

func TestImport_ResultIsAValueWithNoNilList(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	got := importOK(t, s, "")
	if diff := cmp.Diff(ImportResult{Versions: []ImportedVersion{}}, got, cmpopts.EquateEmpty(), ignoreLooked()); diff != "" || got.Versions == nil {
		t.Errorf("Import(everything) with every php.ini current = %#v, want an empty list that is not nil", got)
	}
}
