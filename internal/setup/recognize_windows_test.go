package setup

import (
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestRecognize_ExpandsTheVariablesOfPATHEntries(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")
	script, command := oldScript(t)

	f.env["OLD_PHPV"] = script

	// PHPV_HOME is not set in the process, as in a terminal that was open
	// before the old setup saved it: its entry still names the phpv folder.
	entries := []string{`%OLD_PHPV%\bin`, `%PHPV_HOME%\composer`, `%UNKNOWN%\bin`}

	got, err := f.service().recognize(entries)
	if err != nil {
		t.Fatalf("recognize() error = %v", err)
	}

	want := artifacts{
		commandEntries:  []string{`%OLD_PHPV%\bin`},
		script:          script,
		composerEntries: []string{`%PHPV_HOME%\composer`},
	}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(artifacts{})); diff != "" {
		t.Errorf("recognize(%q) over the command folder %s (-want +got):\n%s", entries, command, diff)
	}
}

// TestRecognize_NeverCallsThePhpvFolderDeletableUnderAnotherSpelling reads PATH
// entries that name the folder of the old command as Windows lets an installer
// or a hand write them, while the phpv folder sits inside that of the script.
func TestRecognize_NeverCallsThePhpvFolderDeletableUnderAnotherSpelling(t *testing.T) {
	t.Parallel()

	spellings := []struct {
		name  string
		entry func(t *testing.T, command string) string
	}{
		{name: "its_short_name", entry: func(t *testing.T, command string) string {
			t.Helper()

			return platformtest.ShortPath(t, command)
		}},
		{name: "quotes", entry: func(_ *testing.T, command string) string { return `"` + command + `"` }},
		{name: "a_final_separator", entry: func(_ *testing.T, command string) string { return command + `\` }},
	}

	for _, tc := range spellings {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			script, command := oldScript(t)
			f := newFixtureAt(t, filepath.Join(script, "data", "phpv"), "")
			entry := tc.entry(t, command)

			got, err := f.service().recognize([]string{entry})
			if err != nil {
				t.Fatalf("recognize(%q) error = %v", entry, err)
			}

			if got.script != "" || len(got.files) != 2 {
				t.Errorf("recognize(%q) script %q and files %q, want no folder to delete and the two files", entry, got.script, got.files)
			}

			if diff := cmp.Diff([]string{entry}, got.commandEntries); diff != "" {
				t.Errorf("recognize(%q) entries of the old command (-want +got):\n%s", entry, diff)
			}
		})
	}
}

func TestRecognize_KeepsTheBinFolderOfPhpvUnderAnotherSpelling(t *testing.T) {
	t.Parallel()

	f := newFixture(t, "")
	writeText(t, filepath.Join(f.home.Root(), "phpv.ps1"), "# the old script\n")
	writeText(t, filepath.Join(f.home.BinDir(), "phpv.cmd"), "@echo off\n")

	entry := filepath.Join(platformtest.ShortPath(t, f.home.Root()), "bin")

	got, err := f.service().recognize([]string{entry})
	if err != nil {
		t.Fatalf("recognize(%q) error = %v", entry, err)
	}

	if got.found() || got.script != "" {
		t.Errorf("recognize(%q) = %+v, want no artifact: it is the bin folder of phpv", entry, got)
	}
}
