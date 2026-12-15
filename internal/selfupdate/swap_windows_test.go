package selfupdate

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
)

func TestSwap_ANewFileThatIsBusyAtFirstIsPutInPlaceOnceItIsFree(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "phpv.exe"), oldPhpv)
	fresh := writeFile(t, filepath.Join(dir, ".tmp-fresh"), "the new phpv")
	release := holdOpen(t, fresh)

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
	release := holdOpen(t, exe)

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

func TestSwap_ANewFileThatStaysBusyEndsAfterTheTotalWithTheOldFileInPlace(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "phpv.exe"), oldPhpv)
	fresh := writeFile(t, filepath.Join(dir, ".tmp-fresh"), "the new phpv")
	holdOpen(t, fresh)

	// This run sleeps for real, a few milliseconds where production waits
	// platform.BusyWait: the total of the waits is what ends the tries.
	w := waits{interval: 5 * time.Millisecond, total: 30 * time.Millisecond, sleep: time.Sleep}
	start := time.Now()

	err := swap(exe, fresh, w)

	if elapsed := time.Since(start); elapsed >= platform.BusyWait/2 {
		t.Errorf("swap of a file that stays busy took %v, want about the total of %v", elapsed, w.total)
	}

	if err == nil || !platform.IsBusy(err) {
		t.Errorf("swap of a file that stays busy = %v, want the busy error of the rename", err)
	}

	assertContent(t, exe, oldPhpv)
	assertEntries(t, dir, ".tmp-fresh", "phpv.exe")
}

func TestSwap_ABusyNewFileMakesOnlyTheWaitsOfTheTotal(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "phpv.exe"), oldPhpv)
	fresh := writeFile(t, filepath.Join(dir, ".tmp-fresh"), "the new phpv")
	holdOpen(t, fresh)

	w, seen := watchWaits(t, exe, func(int) {})
	start := time.Now()

	if err := swap(exe, fresh, w); err == nil {
		t.Fatal("swap of a file that stays busy = nil, want an error")
	}

	// The waits of this test do not sleep, so a swap that takes time waited
	// somewhere else: with the old file aside, where no wait sees it.
	if elapsed := time.Since(start); elapsed >= w.interval {
		t.Errorf("swap with waits that do not sleep took %v, want far less than %v", elapsed, w.interval)
	}

	// Four waits of a second make the four seconds of the total.
	if diff := cmp.Diff([]string{oldPhpv, oldPhpv, oldPhpv, oldPhpv}, *seen); diff != "" {
		t.Errorf("what the file of the executable held at each wait (-want +got):\n%s", diff)
	}
}
