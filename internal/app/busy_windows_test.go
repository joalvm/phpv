package app_test

import (
	"testing"
	"time"
)

// assertWithinBusyWait fails the test when what, which began at start, took
// as long as the production wait for a busy file, 2 seconds. A run that
// gives a busy file busyWait gives up in milliseconds, so a longer wait
// means some service of the run ignores Deps.BusyWait.
func assertWithinBusyWait(t *testing.T, start time.Time, what string) {
	t.Helper()

	if elapsed := time.Since(start); elapsed >= time.Second {
		t.Errorf("%s took %v, want milliseconds: a busy file gets %v in a test, not the production wait", what, elapsed, busyWait)
	}
}
