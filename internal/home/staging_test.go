package home

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestHome_NewStagingStartsEmpty(t *testing.T) {
	t.Parallel()

	h := New(filepath.Join(t.TempDir(), "phpv"), Options{})

	staging := mustStage(t, h, "8.5")

	if want := filepath.Join(h.VersionsDir(), ".tmp-8.5"); staging.Dir() != want {
		t.Errorf("NewStaging(%q).Dir() = %q, want %q", "8.5", staging.Dir(), want)
	}

	if want := filepath.Join(h.VersionsDir(), ".tmp-8.5.zip"); staging.ZipPath() != want {
		t.Errorf("NewStaging(%q).ZipPath() = %q, want %q", "8.5", staging.ZipPath(), want)
	}

	assertEntries(t, staging.Dir())
	assertEntries(t, h.VersionsDir(), ".tmp-8.5")
}

func TestHome_NewStagingRemovesWhatAnInterruptedRunLeft(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	makeFolders(t, h.VersionsDir(), ".tmp-8.5", ".tmp-8.4", "8.5")
	writeTestFile(t, filepath.Join(h.VersionsDir(), ".tmp-8.5", "php.exe"), "half extracted")
	writeTestFile(t, filepath.Join(h.VersionsDir(), ".tmp-8.5.zip"), "a cut download")
	writeTestFile(t, filepath.Join(h.VersionsDir(), ".tmp-8.4", "php.exe"), "another version")
	writeTestFile(t, filepath.Join(h.VersionsDir(), "8.5", "php.exe"), "installed")

	staging := mustStage(t, h, "8.5")

	assertEntries(t, staging.Dir())
	assertEntries(t, h.VersionsDir(), ".tmp-8.4", ".tmp-8.5", "8.5")
	assertContent(t, filepath.Join(h.VersionsDir(), ".tmp-8.4", "php.exe"), "another version")
	assertContent(t, filepath.Join(h.VersionsDir(), "8.5", "php.exe"), "installed")
}

func TestStaging_CommitPutsTheVersionInPlace(t *testing.T) {
	t.Parallel()

	h := New(filepath.Join(t.TempDir(), "Program Files", "phpv ñandú"), Options{})
	staging := mustStage(t, h, "8.5")
	fillStaging(t, staging, "8.5.13")

	if err := staging.Commit(); err != nil {
		t.Fatalf("Commit() of %s error = %v", staging.Dir(), err)
	}

	assertEntries(t, h.VersionsDir(), "8.5")
	assertContent(t, filepath.Join(h.VersionsDir(), "8.5", "php.exe"), "8.5.13")
	assertInstalled(t, h, "8.5")
}

func TestStaging_CommitRefusesAVersionFolderThatExists(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// old is the php.exe already in the version folder, or "" for an
		// empty folder, which a POSIX rename would silently replace.
		old string
	}{
		{name: "installed_version", old: "8.5.12"},
		{name: "empty_version_folder"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(t.TempDir(), Options{})
			version := filepath.Join(h.VersionsDir(), "8.5")
			makeFolders(t, version)

			if tc.old != "" {
				writeTestFile(t, filepath.Join(version, "php.exe"), tc.old)
			}

			staging := mustStage(t, h, "8.5")
			fillStaging(t, staging, "8.5.13")

			err := staging.Commit()
			if !errors.Is(err, fs.ErrExist) {
				t.Fatalf("Commit() with %s in place error = %v, want one that matches fs.ErrExist", version, err)
			}

			assertNamesPath(t, err, version)
			assertEntries(t, h.VersionsDir(), ".tmp-8.5", ".tmp-8.5.zip", "8.5")
			assertContent(t, filepath.Join(staging.Dir(), "php.exe"), "8.5.13")
			assertContent(t, staging.ZipPath(), "zip of 8.5.13")

			if tc.old != "" {
				assertContent(t, filepath.Join(version, "php.exe"), tc.old)
			}
		})
	}
}

func TestStaging_DiscardLeavesNothingBehind(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	makeFolders(t, h.VersionsDir(), "8.4")

	staging := mustStage(t, h, "8.5")
	fillStaging(t, staging, "8.5.13")

	if err := staging.Discard(); err != nil {
		t.Fatalf("Discard() of %s error = %v", staging.Dir(), err)
	}

	assertEntries(t, h.VersionsDir(), "8.4")

	if err := staging.Discard(); err != nil {
		t.Errorf("second Discard() of %s error = %v, want nil", staging.Dir(), err)
	}
}

func TestStaging_SecureLetsARepairThatIsCutShortEnd(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	damaged := writeVersion(t, h, "8.5", "")

	staging := mustStage(t, h, "8.5")
	fillStaging(t, staging, "8.5.13")

	secured, err := staging.Secure()
	if err != nil {
		t.Fatalf("Secure() of %s error = %v", staging.Dir(), err)
	}

	// A run that ends here leaves the damaged folder and the new build.
	mustClean(t, h)
	assertContent(t, filepath.Join(damaged, "ext", "php_curl.dll"), "curl")
	assertContent(t, filepath.Join(secured.Dir(), "php.exe"), "8.5.13")
	assertDamaged(t, h, DamagedVersion{Minor: "8.5", Path: damaged})

	// One that ends after the damaged folder went aside leaves the new build
	// alone, and the next clean-up puts it in place.
	mustSetAside(t, h, "8.5")
	mustClean(t, h)
	assertInstalled(t, h, "8.5")
	assertContent(t, filepath.Join(damaged, "php.exe"), "8.5.13")
	assertEntries(t, h.VersionsDir(), "8.5")
}

func TestStaging_CommitAndDiscardWorkOnASecuredFolder(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(Staging) error{"8.5": Staging.Commit, "": Staging.Discard} {
		t.Run("leaves "+name, func(t *testing.T) {
			t.Parallel()

			h := New(t.TempDir(), Options{})
			staging := mustStage(t, h, "8.5")
			fillStaging(t, staging, "8.5.13")

			secured, err := staging.Secure()
			if err != nil {
				t.Fatalf("Secure() of %s error = %v", staging.Dir(), err)
			}

			if err := end(secured); err != nil {
				t.Fatalf("the end of the secured %s error = %v", secured.Dir(), err)
			}

			if name == "" {
				assertEntries(t, h.VersionsDir())
			} else {
				assertEntries(t, h.VersionsDir(), name)
			}
		})
	}
}

func mustClean(t *testing.T, h Home) {
	t.Helper()

	if _, err := h.Clean(); err != nil {
		t.Fatalf("Clean() error = %v", err)
	}
}

func TestHome_NewStagingRefusesWhatIsNotAMinorVersion(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})

	if _, err := h.NewStaging(""); !errors.Is(err, ErrEmptyVersion) {
		t.Errorf("NewStaging(\"\") error = %v, want ErrEmptyVersion", err)
	}

	for _, value := range []string{"../8.5", "8.5/../../x", ".tmp-8.5", "8"} {
		if _, err := h.NewStaging(value); !isVersionError(err, value) {
			t.Errorf("NewStaging(%q) error = %v, want a *VersionError with the value", value, err)
		}
	}

	if _, err := os.Stat(h.VersionsDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(%q) after refused stagings error = %v, want versions still missing", h.VersionsDir(), err)
	}
}

func mustStage(t *testing.T, h Home, minor string) Staging {
	t.Helper()

	staging, err := h.NewStaging(minor)
	if err != nil {
		t.Fatalf("NewStaging(%q) in %s error = %v", minor, h.Root(), err)
	}

	return staging
}

// fillStaging puts a php.exe that holds patch in the staging folder, and a
// zip beside it, as a download and its extraction would.
func fillStaging(t *testing.T, staging Staging, patch string) {
	t.Helper()

	writeTestFile(t, filepath.Join(staging.Dir(), "php.exe"), patch)
	writeTestFile(t, staging.ZipPath(), "zip of "+patch)
}

func isVersionError(err error, value string) bool {
	versionErr, ok := errors.AsType[*VersionError](err)

	return ok && versionErr.Value == value
}
