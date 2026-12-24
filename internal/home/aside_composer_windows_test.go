package home

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestHome_SetAsideComposerPutsTheLauncherBackWhenWindowsRefusesTheFolder(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{BusyWait: testBusyWait})
	installedComposerFolder(t, h)

	// A Composer that runs holds composer.phar open, and with it the folder
	// that Windows is asked to rename.
	platformtest.HoldOpen(t, h.ComposerPharPath())

	aside, err := h.SetAsideComposer()
	if err == nil || !platform.IsBusy(err) || !strings.Contains(err.Error(), h.ComposerDir()) {
		t.Fatalf("SetAsideComposer() while composer.phar is open = %+v, %v, want the refusal of Windows for %s", aside, err, h.ComposerDir())
	}

	assertContent(t, h.LauncherPath(), "launcher")
	assertContent(t, h.ComposerPharPath(), "phar")
	assertContent(t, filepath.Join(h.ComposerBinDir(), "laravel.bat"), "laravel")
	assertEntries(t, h.BinDir(), "composer.exe", "phpv.exe")
	assertEntries(t, h.Root(), "bin", "composer")
}

func TestHome_SetAsideComposerStopsAtTheLauncherWhenWindowsRefusesIt(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{BusyWait: testBusyWait})
	installedComposerFolder(t, h)

	// A reader of composer.exe without share-delete: Windows refuses to
	// rename it, so the folder is never asked.
	platformtest.HoldOpen(t, h.LauncherPath())

	_, err := h.SetAsideComposer()
	if err == nil || !platform.IsBusy(err) || !strings.Contains(err.Error(), h.LauncherPath()) {
		t.Fatalf("SetAsideComposer() while composer.exe is open error = %v, want the refusal of Windows for %s", err, h.LauncherPath())
	}

	assertEntries(t, h.BinDir(), "composer.exe", "phpv.exe")
	assertEntries(t, h.Root(), "bin", "composer")
}

func TestComposerAside_RemoveKeepsTheLauncherAProgramRunsFrom(t *testing.T) {
	t.Parallel()

	var log leftLog

	h := New(t.TempDir(), Options{Left: log.add})
	installedComposerFolder(t, h)

	// composer.exe runs, as while composer global require works: Windows
	// lets it be renamed, but not deleted.
	copyProgram(t, h.LauncherPath())
	helper := startHelper(t, h.LauncherPath(), h.Root())

	aside := mustSetAsideComposer(t, h)

	if aside.Remove() {
		t.Fatalf("Remove() while composer.exe runs = true, want it kept")
	}

	// The folder, which no program holds, goes all the same.
	assertLeftOnce(t, &log, aside.launcher)
	assertEntries(t, h.Root(), "bin")

	// The next command cleans up first: the launcher is still held.
	inUse, err := h.Clean()
	if diff := cmp.Diff([]string{aside.launcher}, inUse); err != nil || diff != "" {
		t.Errorf("Clean() while composer.exe runs error = %v, entries in use (-want +got):\n%s", err, diff)
	}

	assertEntries(t, h.Root(), "bin")

	stopHelper(helper)

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Errorf("Clean() once composer.exe ended = %q, %v, want no entry in use and no error", inUse, err)
	}

	assertEntries(t, h.BinDir(), "phpv.exe")
}

func TestComposerAside_RemoveKeepsAFolderWhoseFileAProgramHolds(t *testing.T) {
	t.Parallel()

	var log leftLog

	h := New(t.TempDir(), Options{Left: log.add})
	installedComposerFolder(t, h)

	aside := mustSetAsideComposer(t, h)

	// A PHP that still reads composer.phar, which Windows let be renamed
	// with its folder, keeps the file.
	release := platformtest.HoldOpen(t, filepath.Join(aside.folder, "composer.phar"))

	if aside.Remove() {
		t.Fatalf("Remove() while composer.phar is open = true, want it kept")
	}

	assertLeftOnce(t, &log, aside.folder)

	inUse, err := h.Clean()
	if diff := cmp.Diff([]string{aside.folder}, inUse); err != nil || diff != "" {
		t.Errorf("Clean() while composer.phar is open error = %v, entries in use (-want +got):\n%s", err, diff)
	}

	if paths := log.paths(); !slices.Equal(paths, []string{aside.folder, aside.folder}) {
		t.Errorf("Remove() and then Clean() told Left of %q, want %s from each", paths, aside.folder)
	}

	release()

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Errorf("Clean() once composer.phar was free = %q, %v, want no entry in use and no error", inUse, err)
	}

	assertEntries(t, h.Root(), "bin")
}

func TestHome_SetAsideComposerPutsEverythingBackWhenAFileOfVendorIsHeld(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{BusyWait: testBusyWait})
	installedComposerFolder(t, h)
	writeTestFile(t, filepath.Join(h.ComposerDir(), "auth.json"), "invented token")

	// A global command that runs holds a file of vendor, which leaves after
	// composer.json and composer.phar.
	platformtest.HoldOpen(t, filepath.Join(h.ComposerBinDir(), "laravel.bat"))

	aside, err := h.SetAsideComposer()
	if err == nil || !platform.IsBusy(err) || !strings.Contains(err.Error(), filepath.Join(h.ComposerDir(), "vendor")) {
		t.Fatalf("SetAsideComposer() while a file of vendor is open = %+v, %v, want the refusal of Windows for vendor", aside, err)
	}

	assertEntries(t, h.BinDir(), "composer.exe", "phpv.exe")
	assertEntries(t, h.Root(), "bin", "composer")
	assertEntries(t, h.ComposerDir(), "auth.json", "composer.json", "composer.phar", "vendor")
}
