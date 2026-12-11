package platformtest

import (
	"os"
	"strings"
	"sync"
	"time"
)

// BusyTrapDelay is how long a trap lets a program wait for a held file
// before it releases the file. A test gives the programs that it runs a
// wait of milliseconds, so one that gives up in that time never reaches
// the delay, and one that waits as long as production does, 2 seconds,
// finds the file free in time and succeeds.
const BusyTrapDelay = 1500 * time.Millisecond

// busyTrapPoll is how often a trap looks for the temporary file that tells
// it a program is about to rename over the held file.
const busyTrapPoll = 5 * time.Millisecond

// TrapLongWait releases a held file BusyTrapDelay from now, unless disarm
// runs first. A test of a held file puts it round the call that must give
// up on the file after the short wait the test set, and expects the call
// to fail: a call that ignores the wait and tries for 2 seconds succeeds
// once the file is free, and the test finds it.
//
// The trap never frees the file before the call tries it, however slow the
// machine is, unless the call stalls for BusyTrapDelay before its first
// try. A call that is slow after its first try still gives up when its own
// wait ends, so no assertion of a test depends on how long the call took.
func TrapLongWait(release func()) (disarm func()) {
	return startTrap(release, BusyTrapDelay, func(<-chan struct{}) bool { return true })
}

// TrapLongWaitOnTemp is TrapLongWait that starts the delay when dir holds
// an entry whose name starts with .tmp-, the file that a run writes before
// it renames it over the held file. A run that does other work first, like
// installing a PHP, spends none of the delay on it.
func TrapLongWaitOnTemp(dir string, release func()) (disarm func()) {
	return startTrap(release, BusyTrapDelay, func(stop <-chan struct{}) bool { return waitForTemp(dir, stop) })
}

// startTrap runs release delay after ready says so, and returns what stops
// it. ready returns false when stop closes first.
func startTrap(release func(), delay time.Duration, ready func(stop <-chan struct{}) bool) (disarm func()) {
	stop := make(chan struct{})
	done := make(chan struct{})

	go func() {
		defer close(done)

		if !ready(stop) {
			return
		}

		timer := time.NewTimer(delay)
		defer timer.Stop()

		select {
		case <-timer.C:
			release()
		case <-stop:
		}
	}()

	return sync.OnceFunc(func() {
		close(stop)
		<-done
	})
}

// waitForTemp returns true once dir holds an entry named .tmp-*, and false
// when stop closes first.
func waitForTemp(dir string, stop <-chan struct{}) bool {
	ticker := time.NewTicker(busyTrapPoll)
	defer ticker.Stop()

	for {
		if hasTemp(dir) {
			return true
		}

		select {
		case <-ticker.C:
		case <-stop:
			return false
		}
	}
}

// hasTemp reports whether dir holds an entry named .tmp-*. A folder that
// is not there yet holds none.
func hasTemp(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}

	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tmp-") {
			return true
		}
	}

	return false
}
