package phpini

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestImport_LeavesOutWhatNoLayerHolds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		edit func(string) string
		want []LeftOut
	}{
		{
			name: "extension_dir",
			edit: func(text string) string {
				return strings.Replace(text, `extension_dir = "ext"`, `extension_dir = "D:\other"`, 1)
			},
			want: []LeftOut{{Name: "extension_dir", Reason: LeftOutReserved}},
		},
		{
			name: "a_directive_that_disappears",
			edit: func(text string) string { return strings.Replace(text, "error_reporting = E_ALL\n", "", 1) },
			want: []LeftOut{{Name: "error_reporting", Reason: LeftOutRemoved}},
		},
		{
			name: "an_extension_by_its_path",
			edit: appendLines("extension=C:\\tools\\php_x.dll\n"),
			want: []LeftOut{{Name: `C:\tools\php_x.dll`, Reason: LeftOutPath}},
		},
		{
			name: "a_conditional_section",
			edit: appendLines("[PATH=C:\\www]\nmemory_limit = 1G\nextension=gd\n"),
			want: []LeftOut{{Name: "extension=gd", Reason: LeftOutSection}, {Name: "memory_limit", Reason: LeftOutSection}},
		},
		{
			name: "a_value_with_a_double_quote",
			edit: appendLines("error_log = \"a\\\"b\"\n"),
			want: []LeftOut{{Name: "error_log", Reason: LeftOutValue}},
		},
		{
			name: "a_value_that_is_not_utf_8",
			edit: appendLines("error_log = \"C:\\caf\xe9\\php.log\"\n"),
			want: []LeftOut{{Name: "error_log", Reason: LeftOutValue}},
		},
		{
			name: "a_text_that_php_reads_as_a_constant_without_its_quotes",
			edit: appendLines("error_log = \"None\"\n"),
			want: []LeftOut{{Name: "error_log", Reason: LeftOutQuoted}},
		},
		{
			name: "a_value_with_a_variable",
			edit: appendLines("error_log = \"${HOME}\\php.log\"\n"),
			want: []LeftOut{{Name: "error_log", Reason: LeftOutValue}},
		},
		{
			name: "a_text_with_an_operator",
			edit: appendLines("error_log = C:\\php (old)\\php.log\n"),
			want: []LeftOut{{Name: "error_log", Reason: LeftOutValue}},
		},
		{
			name: "a_text_that_a_single_quote_ends",
			edit: appendLines("error_log = it's\n"),
			want: []LeftOut{{Name: "error_log", Reason: LeftOutValue}},
		},
		{
			name: "a_text_with_a_constant_between_spaces",
			edit: appendLines("user_agent = PHP_VERSION bot\n"),
			want: []LeftOut{{Name: "user_agent", Reason: LeftOutValue}},
		},
		{
			name: "a_name_the_layer_refuses",
			edit: appendLines("a name = 1\n"),
			want: []LeftOut{{Name: "a name", Reason: LeftOutName}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			applyOK(t, s, memoryLimit(), ApplyOptions{})
			handEdit(t, h, "8.5", tc.edit)

			assertLeftOut(t, importOK(t, s, ""), tc.want)

			if diff := cmp.Diff(Layer{}, layerOf(t, h, "8.5"), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("layer of 8.5 after Import (-want +got):\n%s", diff)
			}

			if Edited(readFile(t, iniPath(t, h, "8.5"))) {
				t.Errorf("php.ini of 8.5 after Import is still edited, want it written by phpv")
			}
		})
	}
}

// assertLeftOut fails the test unless got took 8.5 alone, wrote it with a
// backup, imported nothing, and left out want.
func assertLeftOut(t *testing.T, got ImportResult, want []LeftOut) {
	t.Helper()

	if len(got.Versions) != 1 || got.Versions[0].Version != "8.5" || !got.Versions[0].Written || got.Versions[0].Backup == nil {
		t.Fatalf("Import(everything) = %+v, want 8.5 written with a backup, alone", got)
	}

	if len(got.Versions[0].Imported) != 0 {
		t.Errorf("Import(everything) imported %+v, want nothing", got.Versions[0].Imported)
	}

	if diff := cmp.Diff(want, got.Versions[0].LeftOut); diff != "" {
		t.Errorf("Import(everything) left out (-want +got):\n%s", diff)
	}
}

func TestImport_ChecksEveryPHPIniBeforeWritingAny(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	handEdit(t, h, "8.4", appendLines("display_errors = Off\n"))
	handEdit(t, h, "8.5", appendLines("phpv_test.startup_error = broken on purpose\n"))

	before := snapshot(t, h.Root())

	_, err := s.Import(t.Context(), ImportRequest{})

	if failed, ok := errors.AsType[*ImportCheckError](err); !ok || failed.Path != iniPath(t, h, "8.5") {
		t.Errorf("Import(everything) error = %v, want an *ImportCheckError with the php.ini of 8.5", err)
	}

	checkErr, ok := errors.AsType[*CheckError](err)
	if !ok {
		t.Fatalf("Import(everything) error = %v, want a *CheckError", err)
	}

	isBroken := func(line string) bool { return strings.Contains(line, "PHP Startup: broken on purpose") }
	if checkErr.Version != "8.5" || !slices.ContainsFunc(checkErr.Err.Lines, isBroken) {
		t.Errorf("Import(everything) error = %v, want 8.5 and the line of its startup error", err)
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("Import(everything) changed the files (-before +after):\n%s", diff)
	}
}

func TestImport_LeavesOutAnExtensionWhoseDLLTheVersionLacks(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	// 8.5 has no php_opcache.dll and no php_nothing.dll, and its php.ini
	// loads both, as a user can, one with each line.
	handEdit(t, h, "8.5", appendLines("zend_extension=opcache\nextension=nothing\ndisplay_errors = Off\n"))

	got := importOK(t, s, "")

	backup := backupOf(t, h, "8.5")
	want := ImportResult{Versions: []ImportedVersion{{
		Version:  "8.5",
		Imported: []ChangedName{{Kind: KindSetting, Name: "display_errors", Value: new("Off")}},
		LeftOut:  []LeftOut{{Name: "nothing", Reason: LeftOutDLLMissing}, {Name: "opcache", Reason: LeftOutDLLMissing}},
		Backup:   &backup, BackupName: backupNameOf("8.5"),
		Written: true,
	}}}

	if diff := cmp.Diff(want, got, ignoreLooked()); diff != "" {
		t.Errorf("Import(everything) result (-want +got):\n%s", diff)
	}

	file := readIni(readFile(t, iniPath(t, h, "8.5")))
	if Edited(readFile(t, iniPath(t, h, "8.5"))) || file.extensions["opcache"] || file.extensions["nothing"] || file.directives["display_errors"] != "Off" {
		t.Errorf("php.ini of 8.5 after Import = %+v, want it written by phpv with display_errors and no extension that has no DLL", file)
	}
}

func TestImport_StopsWhenTheBackupCannotBeWritten(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})
	handEdit(t, h, "8.4", appendLines("display_errors = Off\n"))

	// A folder where the backup goes: the backup cannot replace it.
	if err := os.MkdirAll(filepath.Join(backupOf(t, h, "8.4"), "inside"), 0o750); err != nil {
		t.Fatal(err)
	}

	before := snapshot(t, h.Root())

	if _, err := s.Import(t.Context(), ImportRequest{}); err == nil {
		t.Fatalf("Import(everything) error = nil, want the error of the backup")
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("Import(everything) changed the files (-before +after):\n%s", diff)
	}

	assertNoTempFiles(t, versionFolder(t, h, "8.4"))
}
