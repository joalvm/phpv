package home

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestHome_CleanKeepsASetAsideFolderUntilItsProgramEnds(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	aside := filepath.Join(h.VersionsDir(), ".old-8.5-K3LQ7A")
	makeFolders(t, aside, "ext")
	makeFolders(t, h.VersionsDir(), "8.5", ".tmp-8.4")
	writeTestFile(t, filepath.Join(aside, "ext", "php_curl.dll"), "curl")

	php := filepath.Join(aside, "php.exe")
	copyProgram(t, php)
	helper := startHelper(t, php, h.Root())

	inUse, err := h.Clean()
	if diff := cmp.Diff([]string{aside}, inUse); err != nil || diff != "" {
		t.Fatalf("Clean() while a php.exe runs from %s error = %v, folders in use (-want +got):\n%s", aside, err, diff)
	}

	assertEntries(t, h.VersionsDir(), ".old-8.5-K3LQ7A", "8.5")
	assertEntries(t, aside, "ext", "php.exe")

	stopHelper(helper)
	waitForClean(t, h)

	assertEntries(t, h.VersionsDir(), "8.5")
}

func TestHome_CleanKeepsAPreviousFolderUntilItsProgramEnds(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	previous := filepath.Join(h.VersionsDir(), ".prev-8.5-K3LQ7A")
	makeFolders(t, previous, "ext")
	makeFolders(t, h.VersionsDir(), "8.5", ".tmp-8.4")
	writeTestFile(t, filepath.Join(h.VersionsDir(), "8.5", "php.exe"), "8.5.13")
	writeTestFile(t, filepath.Join(previous, "ext", "php_curl.dll"), "curl")

	php := filepath.Join(previous, "php.exe")
	copyProgram(t, php)
	helper := startHelper(t, php, h.Root())

	inUse, err := h.Clean()
	if diff := cmp.Diff([]string{previous}, inUse); err != nil || diff != "" {
		t.Fatalf("Clean() while a php.exe runs from %s error = %v, folders in use (-want +got):\n%s", previous, err, diff)
	}

	assertEntries(t, h.VersionsDir(), ".prev-8.5-K3LQ7A", "8.5")
	assertEntries(t, previous, "ext", "php.exe")

	stopHelper(helper)
	waitForClean(t, h)

	assertEntries(t, h.VersionsDir(), "8.5")
}

func TestHome_CleanPutsBackAPreviousFolderWhileItsProgramRuns(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	previous := filepath.Join(h.VersionsDir(), ".prev-8.5-K3LQ7A")
	makeFolders(t, previous)

	// A php -S started before the update runs from the folder that the
	// update set aside, and the rename must not stop it.
	php := filepath.Join(previous, "php.exe")
	copyProgram(t, php)
	startHelper(t, php, h.Root())

	inUse, err := h.Clean()
	if err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() of %s = %q, %v, want no folder in use and no error", h.Root(), inUse, err)
	}

	assertEntries(t, h.VersionsDir(), "8.5")
	assertEntries(t, filepath.Join(h.VersionsDir(), "8.5"), "php.exe")
	assertInstalled(t, h, "8.5")
}

func TestHome_CleanLeavesAPreviousFolderThatCannotBePutBackAndGoesOn(t *testing.T) {
	t.Parallel()

	var log leftLog

	h := New(t.TempDir(), Options{BusyWait: 20 * time.Millisecond, ProductVersion: fileVersion, Left: log.add})
	previous := writeVersion(t, h, ".prev-8.5-K3LQ7A", "8.5.12")
	other := writeVersion(t, h, ".prev-8.5-ZZZZZZ", "8.5.9")
	makeFolders(t, h.VersionsDir(), ".tmp-8.4", ".old-8.4-ABC")

	// A terminal open in the folder holds it, so Windows refuses its rename.
	startHelper(t, os.Args[0], previous)

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() while a terminal works in %s = %q, %v, want no folder in use and no error", previous, inUse, err)
	}

	// The folders are the only copies of 8.5: they stay, and the rest goes.
	assertEntries(t, h.VersionsDir(), ".prev-8.5-K3LQ7A", ".prev-8.5-ZZZZZZ")
	assertContent(t, filepath.Join(previous, "php.exe"), "8.5.12")
	assertContent(t, filepath.Join(other, "php.exe"), "8.5.9")
	assertDamaged(t, h, DamagedVersion{Minor: "8.5", Path: previous})

	if diff := cmp.Diff([]string{previous, other}, log.paths()); diff != "" {
		t.Errorf("paths that Clean told Left (-want +got):\n%s", diff)
	}
}

// waitForClean calls Clean until it reports no folder in use: Windows may
// hold the program of a process for a moment after the process ends.
func waitForClean(t *testing.T, h Home) {
	t.Helper()

	// The deadline only ends the test when the folder is never freed.
	deadline := time.Now().Add(5 * time.Second)

	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()

	for {
		inUse, err := h.Clean()
		if err != nil {
			t.Fatalf("Clean() of %s error = %v", h.Root(), err)
		}

		if len(inUse) == 0 {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("Clean() of %s = %q after their programs ended, want no folder in use", h.Root(), inUse)
		}

		<-ticker.C
	}
}

func TestHome_CleanSkipsATemporaryEntryThatAnotherProgramHoldsOpen(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})

	// The first is the copy of a launcher, which another phpv writes into
	// bin. The others are what any run writes before a rename.
	held := map[string]string{
		"launcher_copy":  filepath.Join(h.BinDir(), ".tmp-composer.exe-K3LQ7A"),
		"config_file":    filepath.Join(h.ConfigDir(), ".tmp-global.toml-K3LQ7A"),
		"composer_file":  filepath.Join(h.ComposerDir(), ".tmp-composer.phar-K3LQ7A"),
		"version_file":   filepath.Join(h.VersionsDir(), "8.5", ".tmp-php.ini-K3LQ7A"),
		"staging_folder": filepath.Join(h.VersionsDir(), ".tmp-8.4", "php.exe"),
	}

	releases := holdAll(t, held)

	inUse, err := h.Clean()
	if err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() while another program holds temporary files = %v, %v, want no error and no folder in use", inUse, err)
	}

	for name, path := range held {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("stat the %s %s after Clean: %v, want it kept for the program that holds it", name, path, err)
		}

		releases[name]()
	}

	// Once the programs let go, the next Clean removes them.
	if _, err := h.Clean(); err != nil {
		t.Fatalf("Clean() once the files are free error = %v", err)
	}

	for name, path := range held {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("stat the %s %s after a Clean of free files = %v, want it removed", name, path, err)
		}
	}
}

// holdAll writes each file of held, old enough for Clean to remove it, and
// holds it open. It returns what releases each, by the name that held gives
// it.
func holdAll(t *testing.T, held map[string]string) map[string]func() {
	t.Helper()

	releases := map[string]func(){}

	for name, path := range held {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatalf("create the folder of the %s: %v", name, err)
		}

		writeTestFile(t, path, "being written")
		makeOld(t, path, time.Hour)

		releases[name] = platformtest.HoldOpen(t, path)
	}

	return releases
}

func TestHome_CleanTellsWhichTemporaryFilesItLeftWhenAnotherProgramHoldsThem(t *testing.T) {
	t.Parallel()

	var log leftLog

	h := New(t.TempDir(), Options{Left: log.add})
	held := map[string]string{
		"config_file":   filepath.Join(h.ConfigDir(), ".tmp-global.toml-K3LQ7A"),
		"launcher_copy": filepath.Join(h.BinDir(), ".tmp-composer.exe-K3LQ7A"),
	}

	holdAll(t, held)

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() while another program holds temporary files = %q, %v, want no folder in use and no error", inUse, err)
	}

	want := slices.Sorted(maps.Values(held))
	if diff := cmp.Diff(want, slices.Sorted(slices.Values(log.paths()))); diff != "" {
		t.Errorf("paths that Clean told Left (-want +got):\n%s", diff)
	}

	for _, call := range log.calls {
		if !platform.IsBusy(call.reason) || !strings.Contains(call.reason.Error(), call.path) {
			t.Errorf("reason that Clean gave Left for %s = %v, want the busy error of its removal, which names it", call.path, call.reason)
		}
	}
}
