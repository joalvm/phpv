package phpini

import (
	"testing"
	"time"
)

// assertWithinBusyWait fails the test when what, which began at start, took
// as long as the production wait for a busy file, 2 seconds. A Service whose
// Home gives a busy file testBusyWait gives up in milliseconds, so a longer
// wait means the Service ignores its parameter.
func assertWithinBusyWait(t *testing.T, start time.Time, what string) {
	t.Helper()

	if elapsed := time.Since(start); elapsed >= time.Second {
		t.Errorf("%s took %v, want milliseconds: a busy file gets %v in a test, not the production wait", what, elapsed, testBusyWait)
	}
}
