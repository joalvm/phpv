package home

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestHome_DamagedVersions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T, h Home)
		// path is the Path of the damaged 8.4 below versions before Clean, or
		// "" when 8.4 is not damaged, and installed what Installed answers
		// then.
		path      string
		installed []string
		// after are the entries of versions once Clean ran.
		after []string
	}{
		{
			name: "empty_folder",
			setup: func(t *testing.T, h Home) {
				t.Helper()
				makeFolders(t, h.VersionsDir(), "8.4")
			},
			path: "8.4", installed: []string{"8.5"}, after: []string{"8.4", "8.5"},
		},
		{
			name: "folder_without_php_exe",
			setup: func(t *testing.T, h Home) {
				t.Helper()
				writeVersion(t, h, "8.4", "")
			},
			path: "8.4", installed: []string{"8.5"}, after: []string{"8.4", "8.5"},
		},
		{
			name: "php_exe_is_a_folder",
			setup: func(t *testing.T, h Home) {
				t.Helper()
				makeFolders(t, h.VersionsDir(), filepath.Join("8.4", "php.exe"))
			},
			path: "8.4", installed: []string{"8.5"}, after: []string{"8.4", "8.5"},
		},
		{
			name: "php_exe_is_a_link_to_a_file",
			setup: func(t *testing.T, h Home) {
				t.Helper()
				makeFolders(t, h.VersionsDir(), "8.4")

				target := filepath.Join(h.VersionsDir(), "8.5", "php.exe")
				if err := os.Symlink(target, filepath.Join(h.VersionsDir(), "8.4", "php.exe")); err != nil {
					t.Skipf("this system does not let the test make a link to a file: %v", err)
				}
			},
			installed: []string{"8.4", "8.5"}, after: []string{"8.4", "8.5"},
		},
		{
			name: "no_folder_and_a_previous_one",
			setup: func(t *testing.T, h Home) {
				t.Helper()
				writeVersion(t, h, ".prev-8.4-AAAA", "8.4.15")
			},
			path: ".prev-8.4-AAAA", installed: []string{"8.5"}, after: []string{"8.4", "8.5"},
		},
		{
			name: "empty_folder_and_a_previous_one",
			setup: func(t *testing.T, h Home) {
				t.Helper()
				makeFolders(t, h.VersionsDir(), "8.4")
				writeVersion(t, h, ".prev-8.4-AAAA", "8.4.15")
			},
			path: "8.4", installed: []string{"8.5"}, after: []string{"8.4", "8.5"},
		},
		{
			name: "folder_with_files_and_a_previous_one",
			setup: func(t *testing.T, h Home) {
				t.Helper()
				writeVersion(t, h, "8.4", "")
				writeVersion(t, h, ".prev-8.4-AAAA", "8.4.15")
			},
			path: "8.4", installed: []string{"8.5"}, after: []string{".prev-8.4-AAAA", "8.4", "8.5"},
		},
		{
			name: "previous_folder_without_php_exe",
			setup: func(t *testing.T, h Home) {
				t.Helper()
				writeVersion(t, h, ".prev-8.4-AAAA", "")
			},
			installed: []string{"8.5"}, after: []string{"8.5"},
		},
		{
			name: "two_previous_folders",
			setup: func(t *testing.T, h Home) {
				t.Helper()
				writeVersion(t, h, ".prev-8.4-AAAA", "8.4.9")
				writeVersion(t, h, ".prev-8.4-BBBB", "8.4.12")
			},
			path: ".prev-8.4-BBBB", installed: []string{"8.5"}, after: []string{"8.4", "8.5"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			writeVersion(t, h, "8.5", "8.5.1")
			tc.setup(t, h)

			var want []DamagedVersion
			if tc.path != "" {
				want = []DamagedVersion{{Minor: "8.4", Path: filepath.Join(h.VersionsDir(), tc.path)}}
			}

			assertInstalled(t, h, tc.installed...)
			assertDamaged(t, h, want...)

			if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
				t.Fatalf("Clean() of %s = %q, %v, want no folder in use and no error", h.Root(), inUse, err)
			}

			assertEntries(t, h.VersionsDir(), tc.after...)
		})
	}
}

func TestHome_CleanPutsBackThePreviousFolderWithTheHighestPatchOverAnEmptyOne(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	makeFolders(t, h.VersionsDir(), "8.4")
	writeVersion(t, h, ".prev-8.4-AAAA", "8.4.9")
	writeVersion(t, h, ".prev-8.4-BBBB", "8.4.12")

	if _, err := h.Clean(); err != nil {
		t.Fatalf("Clean() error = %v", err)
	}

	assertEntries(t, h.VersionsDir(), "8.4")
	assertContent(t, filepath.Join(h.VersionsDir(), "8.4", "php.exe"), "8.4.12")
	assertDamaged(t, h)
}

func TestHome_CheckDamagedNamesOnlyADamagedVersion(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	writeVersion(t, h, "8.5", "8.5.1")
	makeFolders(t, h.VersionsDir(), "8.4")

	for _, minor := range []string{"8.5", "8.3"} {
		if err := h.CheckDamaged(minor); err != nil {
			t.Errorf("CheckDamaged(%q) = %v, want no error", minor, err)
		}
	}

	err := h.CheckDamaged("8.4")

	damaged, ok := errors.AsType[*DamagedError](err)
	if !ok || damaged.Minor != "8.4" || !strings.Contains(err.Error(), "8.4") {
		t.Errorf("CheckDamaged(%q) = %v, want a *DamagedError of 8.4 that names it", "8.4", err)
	}
}

func assertDamaged(t *testing.T, h Home, want ...DamagedVersion) {
	t.Helper()

	got, err := h.Damaged()
	if err != nil {
		t.Fatalf("Damaged() of %s error = %v", h.Root(), err)
	}

	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("Damaged() of %s (-want +got):\n%s", h.Root(), diff)
	}
}
