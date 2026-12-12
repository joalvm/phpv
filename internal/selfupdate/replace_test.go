package selfupdate

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

// writeFile writes content into path and returns path.
func writeFile(t *testing.T, path, content string) string {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

// assertContent fails unless the file at path holds want.
func assertContent(t *testing.T, path, want string) {
	t.Helper()

	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Errorf("%s holds %q, %v, want %q", path, got, err, want)
	}
}

// assertEntries fails unless dir holds exactly the entries named.
func assertEntries(t *testing.T, dir string, want ...string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("list %s: %v", dir, err)
	}

	got := make([]string, 0, len(entries))
	for _, entry := range entries {
		got = append(got, entry.Name())
	}

	if want == nil {
		want = []string{}
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("entries of %s (-want +got):\n%s", dir, diff)
	}
}

func TestOldPath_IsTheExecutableWithOldAdded(t *testing.T) {
	t.Parallel()

	exe := filepath.Join("bin", "phpv.exe")

	if got, want := oldPath(exe), exe+".old"; got != want {
		t.Errorf("oldPath(%q) = %q, want %q", exe, got, want)
	}
}

func TestExtractExecutable_WritesPhpvExeOutOfTheZip(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	zip := writeFile(t, filepath.Join(dir, "release.zip"), string(selfupdatetest.PhpvZip(t, "the new phpv")))
	dest := filepath.Join(dir, "fresh")

	if err := extractExecutable(zip, dest, 0o700); err != nil {
		t.Fatalf("extractExecutable(%s) = %v, want nil", zip, err)
	}

	assertContent(t, dest, "the new phpv")
	assertEntries(t, dir, "fresh", "release.zip")
}

func TestExtractExecutable_AZipWithoutPhpvExeHoldsNoExecutable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		zip  []byte
	}{
		{name: "other_files_only", zip: selfupdatetest.Zip(t, map[string]string{"LICENSE": "license", "NOTICE": "notice"})},
		{name: "phpv_exe_in_a_folder", zip: selfupdatetest.Zip(t, map[string]string{"bin/phpv.exe": "phpv"})},
		{name: "another_name", zip: selfupdatetest.Zip(t, map[string]string{"phpv-new.exe": "phpv", "phpv.exe.old": "old"})},
		{name: "an_empty_zip", zip: selfupdatetest.Zip(t, nil)},
		{name: "no_zip_at_all", zip: []byte("not a zip")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			zip := writeFile(t, filepath.Join(dir, "release.zip"), string(tc.zip))

			err := extractExecutable(zip, filepath.Join(dir, "fresh"), 0o700)
			if !errors.Is(err, errNoExecutable) {
				t.Errorf("extractExecutable(%s) = %v, want errNoExecutable", tc.name, err)
			}

			assertEntries(t, dir, "release.zip")
		})
	}
}

func TestExtractExecutable_AFileThatCannotBeWrittenIsNoMissingExecutable(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	zip := writeFile(t, filepath.Join(dir, "release.zip"), string(selfupdatetest.PhpvZip(t, "the new phpv")))
	taken := writeFile(t, filepath.Join(dir, "fresh"), "already there")

	for name, tc := range map[string]struct{ zip, dest string }{
		"a_destination_that_exists": {zip: zip, dest: taken},
		"a_zip_that_is_not_there":   {zip: filepath.Join(dir, "missing.zip"), dest: filepath.Join(dir, "other")},
	} {
		err := extractExecutable(tc.zip, tc.dest, 0o700)
		if err == nil || errors.Is(err, errNoExecutable) {
			t.Errorf("extractExecutable with %s = %v, want an error that is not errNoExecutable", name, err)
		}
	}

	assertContent(t, taken, "already there")
}

func TestSwap_PutsTheNewFileInPlaceAndKeepsTheOldOneAsOld(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "phpv.exe"), "the old phpv")
	fresh := writeFile(t, filepath.Join(dir, ".tmp-fresh"), "the new phpv")

	if err := swap(exe, fresh); err != nil {
		t.Fatalf("swap(%s, %s) = %v, want nil", exe, fresh, err)
	}

	assertContent(t, exe, "the new phpv")
	assertContent(t, oldPath(exe), "the old phpv")
	assertEntries(t, dir, "phpv.exe", "phpv.exe.old")
}

func TestSwap_AFailureLeavesTheOldFileWhereItWas(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "phpv.exe"), "the old phpv")

	err := swap(exe, filepath.Join(dir, ".tmp-missing"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("swap with a new file that is not there = %v, want an error of fs.ErrNotExist", err)
	}

	assertContent(t, exe, "the old phpv")
	assertEntries(t, dir, "phpv.exe")
}

func TestSwap_AnExecutableThatIsNotThereMovesNothing(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	fresh := writeFile(t, filepath.Join(dir, ".tmp-fresh"), "the new phpv")

	if err := swap(filepath.Join(dir, "phpv.exe"), fresh); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("swap of an executable that is not there = %v, want an error of fs.ErrNotExist", err)
	}

	assertContent(t, fresh, "the new phpv")
	assertEntries(t, dir, ".tmp-fresh")
}
