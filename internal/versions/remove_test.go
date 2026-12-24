package versions

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/home"
)

func TestUninstall_RemovesTheVersionAndKeepsItsLayer(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.5")
	writeLayer(t, h, "8.4", "[settings]\nmemory_limit = \"512M\"\n")

	got, err := New(h, Options{ProductVersion: readPatch}).uninstall(t.Context(), "8.4")
	if want := (uninstallResult{Minor: "8.4", Removed: true, layerKept: true}); err != nil || got != want {
		t.Errorf("uninstall(8.4) = %+v, %v, want %+v", got, err, want)
	}

	if _, err := os.Lstat(filepath.Join(h.VersionsDir(), "8.4")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of 8.4 after uninstall: %v, want it gone", err)
	}

	layer, err := h.LayerPath("8.4")
	if err != nil {
		t.Fatal(err)
	}

	if text := readText(t, layer); text != "[settings]\nmemory_limit = \"512M\"\n" {
		t.Errorf("the layer of 8.4 after uninstall = %q, want it as it was", text)
	}

	assertPatch(t, h, "8.5", "8.5.13")
	assertCurrent(t, h, "8.5")
	assertNothingLeft(t, h)
}

func TestUninstall_TellsWhenTheVersionHasNoLayerToKeep(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.5")

	got, err := New(h, Options{ProductVersion: readPatch}).uninstall(t.Context(), "8.4")
	if want := (uninstallResult{Minor: "8.4", Removed: true}); err != nil || got != want {
		t.Errorf("uninstall(8.4) of a version without a layer = %+v, %v, want %+v", got, err, want)
	}
}

func TestUninstall_RemovesAVersionWhenNoneIsActive(t *testing.T) {
	t.Parallel()

	for _, broken := range brokenCurrents() {
		t.Run(broken.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, map[string]string{"8.3": "8.3.29", "8.4": "8.4.16"})
			broken.apply(t, h)

			if _, err := New(h, Options{ProductVersion: readPatch}).uninstall(t.Context(), "8.4"); err != nil {
				t.Errorf("uninstall(8.4) with current broken as %s error = %v", broken.name, err)
			}
		})
	}
}

func TestUninstall_RefusesWhatItCannotRemove(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		minor string
		match func(err error) bool
	}{
		{name: "active", minor: "8.5", match: func(err error) bool {
			e, ok := errors.AsType[*activeVersionError](err)

			return ok && e.minor == "8.5"
		}},
		{name: "not_installed", minor: "8.3", match: func(err error) bool {
			e, ok := errors.AsType[*notInstalledError](err)

			return ok && e.minor == "8.3"
		}},
		{name: "not_a_minor_version", minor: "8.4.16", match: func(err error) bool {
			_, ok := errors.AsType[*home.VersionError](err)

			return ok
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
			activate(t, h, "8.5")

			if _, err := New(h, Options{ProductVersion: readPatch}).uninstall(t.Context(), tc.minor); !tc.match(err) {
				t.Errorf("uninstall(%q) error = %v", tc.minor, err)
			}

			assertPatch(t, h, "8.4", "8.4.16")
			assertPatch(t, h, "8.5", "8.5.13")
		})
	}
}

func TestUninstall_ChangesNothingWhileTheLockStaysTaken(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16"})

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = holder.Release() })

	if _, err := New(h, Options{ProductVersion: readPatch}).uninstall(t.Context(), "8.4"); !isLocked(err) {
		t.Errorf("uninstall(8.4) while another writer holds the lock error = %v, want a *home.LockedError", err)
	}

	assertPatch(t, h, "8.4", "8.4.16")
}

func TestUninstall_RemovesADamagedVersion(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// damage leaves 8.4 damaged in h.
		damage func(t *testing.T, h home.Home)
	}{
		{name: "empty_folder", damage: func(t *testing.T, h home.Home) {
			t.Helper()

			if err := os.MkdirAll(filepath.Join(h.VersionsDir(), "8.4"), 0o750); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "only_set_aside", damage: func(t *testing.T, h home.Home) {
			t.Helper()

			dir := filepath.Join(h.VersionsDir(), ".prev-8.4-AAAAAA")
			if err := os.MkdirAll(dir, 0o750); err != nil {
				t.Fatal(err)
			}

			writeFile(t, filepath.Join(dir, "php.exe"), "")
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, map[string]string{"8.5": "8.5.13"})
			activate(t, h, "8.5")
			tc.damage(t, h)

			got, err := New(h, Options{ProductVersion: readPatch}).uninstall(t.Context(), "8.4")
			if want := (uninstallResult{Minor: "8.4", Removed: true}); err != nil || got != want {
				t.Errorf("uninstall(8.4) of a damaged version = %+v, %v, want %+v", got, err, want)
			}

			if damaged, err := h.Damaged(); err != nil || len(damaged) != 0 {
				t.Errorf("Damaged() after uninstall(8.4) = %v, %v, want none", damaged, err)
			}

			assertNothingLeft(t, h)
		})
	}
}

func TestUninstall_RefusesADamagedVersionThatCurrentPointsAt(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.4")

	if err := os.Remove(filepath.Join(h.VersionsDir(), "8.4", "php.exe")); err != nil {
		t.Fatal(err)
	}

	_, err := New(h, Options{ProductVersion: readPatch}).uninstall(t.Context(), "8.4")
	if _, ok := errors.AsType[*activeVersionError](err); !ok {
		t.Errorf("uninstall(8.4) of the damaged version that current points at error = %v, want the active version refused", err)
	}
}
