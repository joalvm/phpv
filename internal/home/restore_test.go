package home

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/platform"
)

// fileVersion reads the product version of a fake php.exe whose content is
// its version, like 8.5.12.
func fileVersion(path string) (string, error) {
	content, err := os.ReadFile(path)

	return string(content), err
}

// newHome returns a Home on a temporary folder, whose fake php.exe files
// hold their version.
func newHome(t *testing.T) Home {
	t.Helper()

	return New(t.TempDir(), Options{ProductVersion: fileVersion})
}

// writeVersion makes the folder name of versions with a php.exe that
// holds patch, and returns its path. An empty patch makes a folder with a
// php.ini and no php.exe, like what a removal left half way.
func writeVersion(t *testing.T, h Home, name, patch string) string {
	t.Helper()

	dir := filepath.Join(h.VersionsDir(), name)
	makeFolders(t, dir, "ext")
	writeTestFile(t, filepath.Join(dir, "php.ini"), "memory_limit = -1\n")
	writeTestFile(t, filepath.Join(dir, "ext", "php_curl.dll"), "curl")

	if patch != "" {
		writeTestFile(t, filepath.Join(dir, "php.exe"), patch)
	}

	return dir
}

// TestHome_CleanPutsBackTheFolderThatAnInterruptedUpdateSetAside builds the
// state that phpv update leaves when it is killed between setting the old
// folder aside and moving the new one in.
func TestHome_CleanPutsBackTheFolderThatAnInterruptedUpdateSetAside(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	version := writeVersion(t, h, "8.5", "8.5.12")
	pointCurrent(t, h, version)

	if _, err := h.SetAsidePrevious("8.5"); err != nil {
		t.Fatalf("SetAsidePrevious(%q) error = %v", "8.5", err)
	}

	makeFolders(t, h.VersionsDir(), ".tmp-8.5")
	writeTestFile(t, filepath.Join(h.VersionsDir(), ".tmp-8.5", "php.exe"), "8.5.13")
	writeTestFile(t, filepath.Join(h.VersionsDir(), ".tmp-8.5.zip"), "a download")

	inUse, err := h.Clean()
	if err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() of %s = %q, %v, want no folder in use and no error", h.Root(), inUse, err)
	}

	assertEntries(t, h.VersionsDir(), "8.5")
	assertContent(t, filepath.Join(version, "php.exe"), "8.5.12")
	assertContent(t, filepath.Join(version, "php.ini"), "memory_limit = -1\n")
	assertContent(t, filepath.Join(version, "ext", "php_curl.dll"), "curl")
	assertInstalled(t, h, "8.5")
	assertActive(t, h, "8.5")
}

func TestHome_CleanPutsBackOneFolderOfEachMinorVersion(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	writeVersion(t, h, ".prev-8.4-AAAA", "8.4.15")
	writeVersion(t, h, ".prev-8.5-AAAA", "8.5.12")
	writeVersion(t, h, ".prev-8.5-BBBB", "8.5.9")
	writeVersion(t, h, "8.3", "8.3.29")
	writeVersion(t, h, ".prev-8.3-AAAA", "8.3.28")

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() of %s = %q, %v, want no folder in use and no error", h.Root(), inUse, err)
	}

	assertEntries(t, h.VersionsDir(), "8.3", "8.4", "8.5")
	assertContent(t, filepath.Join(h.VersionsDir(), "8.3", "php.exe"), "8.3.29")
	assertContent(t, filepath.Join(h.VersionsDir(), "8.4", "php.exe"), "8.4.15")
	assertContent(t, filepath.Join(h.VersionsDir(), "8.5", "php.exe"), "8.5.12")
}

func TestHome_CleanPutsBackTheFolderWithTheHighestProductVersion(t *testing.T) {
	t.Parallel()

	// A folder is a name and the patch of its php.exe, or no php.exe when
	// the patch is empty.
	type folder struct{ name, patch string }

	tests := []struct {
		name    string
		folders []folder
		want    string
	}{
		{
			name:    "the_higher_number_wins_over_the_higher_name",
			folders: []folder{{".prev-8.5-AAAA", "8.5.12"}, {".prev-8.5-ZZZZ", "8.5.9"}},
			want:    "8.5.12",
		},
		{
			name:    "the_higher_number_wins_over_the_lower_name",
			folders: []folder{{".prev-8.5-AAAA", "8.5.9"}, {".prev-8.5-ZZZZ", "8.5.12"}},
			want:    "8.5.12",
		},
		{
			name:    "an_unreadable_version_ranks_lowest",
			folders: []folder{{".prev-8.5-AAAA", "not a version"}, {".prev-8.5-ZZZZ", "8.5.1"}},
			want:    "8.5.1",
		},
		{
			name:    "the_only_folder_comes_back_whatever_its_version_reads",
			folders: []folder{{".prev-8.5-AAAA", "not a version"}},
			want:    "not a version",
		},
		{
			name:    "a_folder_without_php_exe_never_beats_one_with_it",
			folders: []folder{{".prev-8.5-AAAA", ""}, {".prev-8.5-ZZZZ", "8.5.1"}},
			want:    "8.5.1",
		},
		{
			name:    "a_folder_without_php_exe_is_never_put_back",
			folders: []folder{{".prev-8.5-AAAA", ""}, {".prev-8.5-ZZZZ", ""}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			makeFolders(t, h.VersionsDir())

			for _, f := range tc.folders {
				writeVersion(t, h, f.name, f.patch)
			}

			if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
				t.Fatalf("Clean() of %s = %q, %v, want no folder in use and no error", h.Root(), inUse, err)
			}

			if tc.want == "" {
				assertEntries(t, h.VersionsDir())

				return
			}

			assertEntries(t, h.VersionsDir(), "8.5")
			assertContent(t, filepath.Join(h.VersionsDir(), "8.5", "php.exe"), tc.want)
		})
	}
}

func TestHome_CleanNeverPutsBackAFolderOfAnotherKindOrAnInstalledVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T, h Home)
		want  map[string]string
	}{
		{
			name: "a_folder_of_an_uninstall",
			setup: func(t *testing.T, h Home) {
				t.Helper()

				writeVersion(t, h, ".old-8.5-AAAA", "8.5.12")
			},
		},
		{
			name: "a_version_that_is_installed",
			setup: func(t *testing.T, h Home) {
				t.Helper()

				writeVersion(t, h, "8.5", "8.5.13")
				writeVersion(t, h, ".prev-8.5-AAAA", "8.5.12")
			},
			want: map[string]string{"8.5": "8.5.13"},
		},
		{
			name: "a_name_that_is_no_minor_version",
			setup: func(t *testing.T, h Home) {
				t.Helper()

				writeVersion(t, h, ".prev-AAAA", "8.5.12")
				writeVersion(t, h, ".prev-8.5.1-AAAA", "8.5.12")
				writeVersion(t, h, ".prev-..-AAAA", "8.5.12")
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			makeFolders(t, h.VersionsDir())
			tc.setup(t, h)

			if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
				t.Fatalf("Clean() of %s = %q, %v, want no folder in use and no error", h.Root(), inUse, err)
			}

			got := map[string]string{}

			entries, err := os.ReadDir(h.VersionsDir())
			if err != nil {
				t.Fatalf("ReadDir(%q) error = %v", h.VersionsDir(), err)
			}

			for _, entry := range entries {
				content, _ := os.ReadFile(filepath.Join(h.VersionsDir(), entry.Name(), "php.exe"))
				got[entry.Name()] = string(content)
			}

			if diff := cmp.Diff(tc.want, got, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("versions after Clean (-want +got):\n%s", diff)
			}
		})
	}
}

func TestHome_CleanNeverPutsBackOrFollowsALinkInTheNameOfAPreviousFolder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string

		// real is the patch of a real .prev- folder beside the link, or
		// empty for none, and want the patch that comes back, or empty
		// for none.
		real, want string
	}{
		{name: "alone"},
		{name: "beside_a_real_folder", real: "8.5.1", want: "8.5.1"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			makeFolders(t, h.VersionsDir())

			// The link points at a folder of someone else, with a php.exe
			// that outranks the one of the real folder.
			elsewhere := filepath.Join(t.TempDir(), "php-8.5-custom")
			makeFolders(t, elsewhere)
			writeTestFile(t, filepath.Join(elsewhere, "php.exe"), "8.5.99")
			writeTestFile(t, filepath.Join(elsewhere, "notes.txt"), "not phpv's")

			link := filepath.Join(h.VersionsDir(), ".prev-8.5-AAAA")
			if err := platform.SetJunction(link, elsewhere); err != nil {
				t.Fatalf("link %s to %s: %v", link, elsewhere, err)
			}

			if tc.real != "" {
				writeVersion(t, h, ".prev-8.5-BBBB", tc.real)
			}

			if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
				t.Fatalf("Clean() of %s = %q, %v, want no folder in use and no error", h.Root(), inUse, err)
			}

			// The link goes with the leftovers, and what it points to stays.
			assertEntries(t, elsewhere, "notes.txt", "php.exe")
			assertContent(t, filepath.Join(elsewhere, "php.exe"), "8.5.99")

			if tc.want == "" {
				assertEntries(t, h.VersionsDir())

				return
			}

			assertEntries(t, h.VersionsDir(), "8.5")
			assertContent(t, filepath.Join(h.VersionsDir(), "8.5", "php.exe"), tc.want)
		})
	}
}
