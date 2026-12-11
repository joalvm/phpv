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
const BusyTrapDelay = 1800 * time.Millisecond

// busyTrapPoll is how often a trap looks for the temporary file that tells
// it a program is about to rename over the held file.
const busyTrapPoll = 5 * time.Millisecond

// TrapLongWait releases a held file BusyTrapDelay from now, unless disarm
// runs first. A test of a held file puts it round the call that must give
// up on the file after the short wait the test set, and expects the call
// to fail: a call that ignores the wait and tries for 2 seconds succeeds
// once the file is free, and the test finds it.
//
// The trap frees the file before the call tries it only when the work that
// comes before the first try takes BusyTrapDelay, which is why a call that
// starts a program first takes TrapLongWaitOnRun. A call that is slow after
// its first try still gives up when its own wait ends, so no assertion of a
// test depends on how long the call took.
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

// TrapLongWaitOnRun is TrapLongWaitOnTemp for a call that starts a program
// between it writes the temporary file and renames it, like the check that
// PHP starts with a new php.ini. A slow machine takes as long as it wants
// to start that program, and the delay of TrapLongWaitOnTemp runs from the
// temporary file, so it could pass before the call tries the rename. This
// delay starts when the program runs: when log, the file that the program
// appends a line to for each run, grows after dir holds the temporary
// file. Only the end of the program stands between that line and the rename.
func TrapLongWaitOnRun(dir, log string, release func()) (disarm func()) {
	return startTrap(release, BusyTrapDelay, func(stop <-chan struct{}) bool { return waitForRun(dir, log, stop) })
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
	return waitUntil(stop, func() bool { return hasTemp(dir) })
}

// waitForRun returns true once log grows after dir holds an entry named
// .tmp-*, and false when stop closes first. A line that the log gets before
// the entry shows, or while this function looks away, is no run that it can
// tell from the one it waits for: it then waits for the next, which may
// never come, and the trap releases nothing.
func waitForRun(dir, log string, stop <-chan struct{}) bool {
	if !waitForTemp(dir, stop) {
		return false
	}

	seen := sizeOf(log)

	return waitUntil(stop, func() bool { return sizeOf(log) > seen })
}

// waitUntil returns true once done returns true, which it asks every
// busyTrapPoll, and false when stop closes first.
func waitUntil(stop <-chan struct{}, done func() bool) bool {
	ticker := time.NewTicker(busyTrapPoll)
	defer ticker.Stop()

	for {
		if done() {
			return true
		}

		select {
		case <-ticker.C:
		case <-stop:
			return false
		}
	}
}

// sizeOf returns the size of the file at path, or 0 when it is not there.
func sizeOf(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}

	return info.Size()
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
