package home

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/platform"
)

// The junction cases run on every system: platform gives the others a
// symbolic link with the same contract.

func TestHome_ReadsTheFolderOfThePowerShellPhpv(t *testing.T) {
	t.Parallel()

	h := New(filepath.Join(t.TempDir(), "AppData", "Local", "phpv"), Options{})
	makeFolders(t, h.Root(), filepath.Join("versions", "8.4"), filepath.Join("versions", "8.5"), "composer")

	for _, name := range []string{
		filepath.Join("versions", "8.4", "php.exe"),
		filepath.Join("versions", "8.5", "php.exe"),
		filepath.Join("composer", "composer.phar"),
		filepath.Join("composer", "composer.bat"),
		filepath.Join("composer", "composer"),
	} {
		writeTestFile(t, filepath.Join(h.Root(), name), name)
	}

	pointCurrent(t, h, filepath.Join(h.VersionsDir(), "8.5"))

	assertInstalled(t, h, "8.4", "8.5")
	assertActive(t, h, "8.5")
}

func TestHome_InstalledSortsAsNumbers(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	for _, minor := range []string{"8.10", "8.9", "10.0", "7.4"} {
		makeInstalled(t, h, minor)
	}

	assertInstalled(t, h, "7.4", "8.9", "8.10", "10.0")
}

func TestHome_InstalledIgnoresWhatIsNotAVersion(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	for _, name := range []string{"8.5", ".tmp-8.5", ".old-8.4-abc", "latest", "08.5"} {
		makeInstalled(t, h, name)
	}

	writeTestFile(t, filepath.Join(h.VersionsDir(), "8.3"), "a file, not a folder")
	writeTestFile(t, filepath.Join(h.VersionsDir(), ".tmp-8.5.zip"), "a cut download")

	assertInstalled(t, h, "8.5")
}

func TestHome_InstalledWithoutAVersionsFolderIsNoVersion(t *testing.T) {
	t.Parallel()

	assertInstalled(t, New(filepath.Join(t.TempDir(), "missing"), Options{}))
	assertInstalled(t, New(t.TempDir(), Options{}))
}

func TestHome_ActiveWithoutCurrentIsNoVersion(t *testing.T) {
	t.Parallel()

	assertActive(t, New(filepath.Join(t.TempDir(), "missing"), Options{}), "")

	h := New(t.TempDir(), Options{})
	makeFolders(t, h.Root(), filepath.Join("versions", "8.5"))

	assertActive(t, h, "")
}

func TestHome_ActiveRefusesACurrentThatIsNotAJunction(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		build func(t *testing.T, current string)
	}{
		{name: "real_folder", build: func(t *testing.T, current string) {
			t.Helper()
			makeFolders(t, current)
			writeTestFile(t, filepath.Join(current, "php.exe"), "a copy, not a link")
		}},
		{name: "file", build: func(t *testing.T, current string) {
			t.Helper()
			writeTestFile(t, current, "not a link")
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(t.TempDir(), Options{})
			makeFolders(t, h.Root(), filepath.Join("versions", "8.5"))
			tc.build(t, h.CurrentPath())

			got, err := h.Active()

			notJunction, ok := errors.AsType[*platform.NotJunctionError](err)
			if !ok || notJunction.Path != h.CurrentPath() || got != "" {
				t.Errorf("Active() with current a %s = %q, %v, want \"\" and a *platform.NotJunctionError for %s",
					tc.name, got, err, h.CurrentPath())
			}
		})
	}
}

func TestHome_ActiveRefusesATargetThatIsNotAVersionFolder(t *testing.T) {
	t.Parallel()

	elsewhere := filepath.Join(t.TempDir(), "phpv", "versions", "8.5")

	tests := []struct {
		name string
		// target returns the folder current points to, below the root of h
		// or elsewhere.
		target func(h Home) string
	}{
		{name: "minor_version_outside_versions", target: func(h Home) string { return filepath.Join(h.Root(), "8.5") }},
		{name: "versions_of_another_root", target: func(Home) string { return elsewhere }},
		{name: "versions_latest", target: func(h Home) string { return filepath.Join(h.VersionsDir(), "latest") }},
		{name: "set_aside_folder", target: func(h Home) string { return filepath.Join(h.VersionsDir(), ".old-8.5-abc") }},
		{name: "versions_itself", target: Home.VersionsDir},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(t.TempDir(), Options{})
			makeFolders(t, h.Root(), filepath.Join("versions", "8.5"))

			target := tc.target(h)
			makeFolders(t, target)
			pointCurrent(t, h, target)

			got, err := h.Active()

			targetErr, ok := errors.AsType[*TargetError](err)
			if !ok || targetErr.Link != h.CurrentPath() || targetErr.Target != target || got != "" {
				t.Errorf("Active() with current at %s = %q, %v, want \"\" and a *TargetError for %s and %s",
					target, got, err, h.CurrentPath(), target)
			}
		})
	}
}

func TestTargetError_NamesTheLinkAndItsTarget(t *testing.T) {
	t.Parallel()

	link, target := filepath.Join("phpv", "current"), filepath.Join("elsewhere", "8.5")
	err := &TargetError{Link: link, Target: target}

	for _, name := range []string{link, target} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("TargetError.Error() = %q, want it to name %s", err.Error(), name)
		}
	}
}

// makeFolders creates each folder of rels below root, and root itself.
func makeFolders(t *testing.T, root string, rels ...string) {
	t.Helper()

	for _, rel := range append([]string{""}, rels...) {
		if err := os.MkdirAll(filepath.Join(root, rel), 0o750); err != nil {
			t.Fatalf("create %s: %v", filepath.Join(root, rel), err)
		}
	}
}

// makeInstalled makes the folder name of versions with a php.exe.
func makeInstalled(t *testing.T, h Home, name string) {
	t.Helper()

	makeFolders(t, h.Root(), filepath.Join("versions", name))
	writeTestFile(t, filepath.Join(h.VersionsDir(), name, "php.exe"), "php")
}

func pointCurrent(t *testing.T, h Home, target string) {
	t.Helper()

	if err := platform.SetJunction(h.CurrentPath(), target); err != nil {
		t.Fatalf("SetJunction(%q, %q) error = %v", h.CurrentPath(), target, err)
	}
}

func assertInstalled(t *testing.T, h Home, want ...string) {
	t.Helper()

	got, err := h.Installed()
	if err != nil {
		t.Fatalf("Installed() of %s error = %v", h.Root(), err)
	}

	if diff := cmp.Diff(want, got, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("Installed() of %s (-want +got):\n%s", h.Root(), diff)
	}
}

func assertActive(t *testing.T, h Home, want string) {
	t.Helper()

	if got, err := h.Active(); err != nil || got != want {
		t.Errorf("Active() of %s = %q, %v, want %q", h.Root(), got, err, want)
	}
}
