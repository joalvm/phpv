package selfupdate

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/joalvm/phpv/internal/platform"
)

// swapInterval is how long swap waits between two tries, as Rename of
// internal/platform does.
const swapInterval = 20 * time.Millisecond

// waits says how swap tries again while Windows holds a file busy.
type waits struct {
	// interval is how long one wait lasts, and is longer than zero.
	interval time.Duration

	// total is how much waiting swap does before it gives up: the sum of
	// all its waits.
	total time.Duration

	// sleep waits for one interval.
	sleep func(time.Duration)
}

// busyWaits returns the waits of phpv self-update: platform.BusyWait in all,
// the wait that every other rename of phpv gives a busy file.
func busyWaits() waits {
	return waits{interval: swapInterval, total: platform.BusyWait, sleep: time.Sleep}
}

// swap puts the file at fresh in place of the running phpv at exe, which
// becomes exe.old. When a rename fails the old file is back at exe, so a
// failure leaves the phpv where it was.
//
// Windows refuses a rename as busy while another program holds a file, as
// an antivirus does while it scans a new phpv.exe. swap tries again after
// each wait, until the waits make w.total, with the old file back at exe:
// the path of the executable holds a file at every wait. Only an old file
// that becomes busy while it is aside keeps the path empty, until Windows
// lets it go back. Any other refusal ends swap at once.
func swap(exe, fresh string, w waits) error {
	for waited := time.Duration(0); ; waited += w.interval {
		busy, err := attempt(exe, fresh, w.total)
		if !busy || waited >= w.total {
			return err
		}

		w.sleep(w.interval)
	}
}

// attempt moves exe aside as exe.old and puts fresh at exe, once. It
// reports whether Windows refused a rename as busy and the old file is
// back at exe, which is when swap may try again. A rename that fails moves
// the old file back, for up to total.
func attempt(exe, fresh string, total time.Duration) (busy bool, err error) {
	old := oldPath(exe)

	if err := os.Rename(exe, old); err != nil {
		return platform.IsBusy(err), fmt.Errorf("move %s aside as %s: %w", exe, old, err)
	}

	err = os.Rename(fresh, exe)
	if err == nil {
		return false, nil
	}

	undo := platform.RenameWithin(old, exe, total)

	return platform.IsBusy(err) && undo == nil, fmt.Errorf("put %s in place of %s: %w", fresh, exe, errors.Join(err, undo))
}
