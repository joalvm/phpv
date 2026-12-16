package selfupdate

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestSwap_ANewFileThatIsBusyAtFirstIsPutInPlaceOnceItIsFree(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "phpv.exe"), oldPhpv)
	fresh := writeFile(t, filepath.Join(dir, ".tmp-fresh"), "the new phpv")
	release := platformtest.HoldOpen(t, fresh)

	// Windows refuses to rename an open file, as it does while an antivirus
	// scans the new phpv.exe. The third wait lets go of it.
	w, seen := watchWaits(t, exe, func(n int) {
		if n == 3 {
			release()
		}
	})

	if err := swap(exe, fresh, w); err != nil {
		t.Fatalf("swap(%s, %s) = %v, want nil", exe, fresh, err)
	}

	if diff := cmp.Diff([]string{oldPhpv, oldPhpv, oldPhpv}, *seen); diff != "" {
		t.Errorf("what the file of the executable held at each wait (-want +got):\n%s", diff)
	}

	assertContent(t, exe, "the new phpv")
	assertContent(t, oldPath(exe), oldPhpv)
	assertEntries(t, dir, "phpv.exe", "phpv.exe.old")
}

func TestSwap_AnExecutableThatIsBusyAtFirstIsMovedAsideOnceItIsFree(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "phpv.exe"), oldPhpv)
	fresh := writeFile(t, filepath.Join(dir, ".tmp-fresh"), "the new phpv")
	release := platformtest.HoldOpen(t, exe)

	w, seen := watchWaits(t, exe, func(n int) {
		if n == 2 {
			release()
		}
	})

	if err := swap(exe, fresh, w); err != nil {
		t.Fatalf("swap(%s, %s) = %v, want nil", exe, fresh, err)
	}

	if diff := cmp.Diff([]string{oldPhpv, oldPhpv}, *seen); diff != "" {
		t.Errorf("what the file of the executable held at each wait (-want +got):\n%s", diff)
	}

	assertContent(t, exe, "the new phpv")
	assertContent(t, oldPath(exe), oldPhpv)
	assertEntries(t, dir, "phpv.exe", "phpv.exe.old")
}

func TestSwap_ANewFileThatStaysBusyEndsAfterTheWaitsOfTheTotalWithTheOldFileInPlace(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "phpv.exe"), oldPhpv)
	fresh := writeFile(t, filepath.Join(dir, ".tmp-fresh"), "the new phpv")
	platformtest.HoldOpen(t, fresh)

	w, seen := watchWaits(t, exe, func(int) {})
	start := time.Now()

	if err := swap(exe, fresh, w); err == nil || !platform.IsBusy(err) {
		t.Errorf("swap of a file that stays busy = %v, want the busy error of the rename", err)
	}

	elapsed := time.Since(start)

	// Four waits of a second make the four seconds of the total.
	if diff := cmp.Diff([]string{oldPhpv, oldPhpv, oldPhpv, oldPhpv}, *seen); diff != "" {
		t.Errorf("what the file of the executable held at each wait (-want +got):\n%s", diff)
	}

	// The waits of this test do not sleep. A swap that waited out the busy
	// file at each try, with the old file aside, where no wait sees it,
	// takes longer than this, and a slow computer takes far less.
	if hidden := time.Duration(len(*seen)) * platform.BusyWait; elapsed >= hidden {
		t.Errorf("swap with waits that do not sleep took %v, want far less than %v", elapsed, hidden)
	}

	assertContent(t, exe, oldPhpv)
	assertEntries(t, dir, ".tmp-fresh", "phpv.exe")
}
