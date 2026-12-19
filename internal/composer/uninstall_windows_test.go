package composer

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestUninstall_AComposerThatRunsKeepsItsFolderAndNothingChanges(t *testing.T) {
	t.Parallel()

	h := home.New(filepath.Join(t.TempDir(), "phpv ñandú"), home.Options{LockWait: 20 * time.Millisecond, BusyWait: 50 * time.Millisecond})
	appData := installedFolder(t, h, `{"require": {"laravel/installer": "^5"}}`)

	// A Composer that runs holds composer.phar open, and Windows refuses to
	// rename the folder that holds it.
	release := platformtest.HoldOpen(t, h.ComposerPharPath())

	_, err := newService(h, "").Uninstall(t.Context())

	_, ok := errors.AsType[*runningError](err)
	if !ok || !platform.IsBusy(err) {
		t.Fatalf("Uninstall() while composer.phar is open error = %v, want a *runningError with the refusal of Windows", err)
	}

	// Composer is whole: the launcher is back, and the file that names its
	// version stays.
	if diff := cmp.Diff([]string{".launcher-version", "composer.exe", "phpv.exe"}, entries(t, h.BinDir())); diff != "" {
		t.Errorf("entries of bin after a refused Uninstall() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{".lock", "bin", "composer", "config"}, entries(t, h.Root())); diff != "" {
		t.Errorf("entries of the phpv folder after a refused Uninstall() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{manifestFile}, entries(t, appData)); diff != "" {
		t.Errorf("entries of the folder outside the phpv folder (-want +got):\n%s", diff)
	}

	// Once Composer ends, the same command goes through.
	release()

	got, err := newService(h, "").Uninstall(t.Context())
	if err != nil || len(got.GlobalPackages) != 1 {
		t.Errorf("Uninstall() once composer.phar was free = %+v, %v, want its one package and no error", got, err)
	}
}

func TestUninstall_AProgramThatRunsFromTheLauncherStaysForALaterClean(t *testing.T) {
	t.Parallel()

	var log []string

	h := home.New(t.TempDir(), home.Options{Left: func(path string, _ error) { log = append(log, path) }})
	installedFolder(t, h, "")

	// Windows lets composer.exe be renamed while a Composer runs from it,
	// and refuses to delete it.
	release := platformtest.LoadDLL(t, h.LauncherPath())

	got, err := newService(h, "").Uninstall(t.Context())
	if err != nil || len(got.GlobalPackages) != 0 {
		t.Fatalf("Uninstall() while a program runs from composer.exe = %+v, %v, want no error: Composer is removed all the same", got, err)
	}

	if len(log) != 1 {
		t.Errorf("Uninstall() told Left of %q, want the launcher that stays, once", log)
	}

	assertGone(t, h.LauncherPath(), h.ComposerDir())

	inUse, err := h.Clean()
	if err != nil || len(inUse) != 1 {
		t.Errorf("Clean() while the program still runs = %q, %v, want the launcher in use and no error", inUse, err)
	}

	release()

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Errorf("Clean() once the program ended = %q, %v, want no entry in use and no error", inUse, err)
	}

	if diff := cmp.Diff([]string{"phpv.exe"}, entries(t, h.BinDir())); diff != "" {
		t.Errorf("entries of bin after the last Clean() (-want +got):\n%s", diff)
	}
}

// assertGone fails for each path that exists.
func assertGone(t *testing.T, paths ...string) {
	t.Helper()

	for _, path := range paths {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s after Uninstall(): %v, want it gone", path, err)
		}
	}
}
