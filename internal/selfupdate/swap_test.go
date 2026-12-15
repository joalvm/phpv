package selfupdate

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/platform"
)

// watchWaits returns the waits of a test: four of 10ms that do not sleep.
// Each wait reads the file at path and keeps what it saw, its content or
// the error of the read, then calls onWait with its number, from 1. A test
// that holds the new file releases it from onWait.
func watchWaits(t *testing.T, path string, onWait func(n int)) (w waits, seen *[]string) {
	t.Helper()

	seen = new([]string)

	return waits{
		interval: 10 * time.Millisecond,
		total:    40 * time.Millisecond,
		sleep: func(time.Duration) {
			data, err := os.ReadFile(path)
			if err != nil {
				*seen = append(*seen, err.Error())
			} else {
				*seen = append(*seen, string(data))
			}

			onWait(len(*seen))
		},
	}, seen
}

func TestSwap_PutsTheNewFileInPlaceAndKeepsTheOldOneAsOld(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "phpv.exe"), oldPhpv)
	fresh := writeFile(t, filepath.Join(dir, ".tmp-fresh"), "the new phpv")
	w, seen := watchWaits(t, exe, func(int) {})

	if err := swap(exe, fresh, w); err != nil {
		t.Fatalf("swap(%s, %s) = %v, want nil", exe, fresh, err)
	}

	assertContent(t, exe, "the new phpv")
	assertContent(t, oldPath(exe), oldPhpv)
	assertEntries(t, dir, "phpv.exe", "phpv.exe.old")

	if len(*seen) != 0 {
		t.Errorf("swap of a file that is free waited %d times, want none", len(*seen))
	}
}

func TestSwap_AFailureLeavesTheOldFileWhereItWasAtOnce(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := writeFile(t, filepath.Join(dir, "phpv.exe"), oldPhpv)
	missing := filepath.Join(dir, ".tmp-missing")
	w, seen := watchWaits(t, exe, func(int) {})

	err := swap(exe, missing, w)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("swap with a new file that is not there = %v, want an error of fs.ErrNotExist", err)
	}

	if err == nil || !strings.Contains(err.Error(), missing) || !strings.Contains(err.Error(), exe) {
		t.Errorf("swap with a new file that is not there = %v, want an error that names %s and %s", err, missing, exe)
	}

	assertContent(t, exe, oldPhpv)
	assertEntries(t, dir, "phpv.exe")

	if len(*seen) != 0 {
		t.Errorf("a refusal that is not busy made swap wait %d times, want none", len(*seen))
	}
}

func TestSwap_AnExecutableThatIsNotThereMovesNothing(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	fresh := writeFile(t, filepath.Join(dir, ".tmp-fresh"), "the new phpv")
	exe := filepath.Join(dir, "phpv.exe")
	w, seen := watchWaits(t, exe, func(int) {})

	if err := swap(exe, fresh, w); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("swap of an executable that is not there = %v, want an error of fs.ErrNotExist", err)
	}

	assertContent(t, fresh, "the new phpv")
	assertEntries(t, dir, ".tmp-fresh")

	if len(*seen) != 0 {
		t.Errorf("swap of an executable that is not there waited %d times, want none", len(*seen))
	}
}

func TestBusyWaits_AreTheBusyWaitOfPhpv(t *testing.T) {
	t.Parallel()

	w := busyWaits()

	if w.total != platform.BusyWait || w.interval <= 0 || w.interval > w.total || w.sleep == nil {
		t.Errorf("busyWaits() = %+v, want platform.BusyWait in all, in positive steps, and a sleep", w)
	}
}
