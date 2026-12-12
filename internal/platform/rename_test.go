package platform

import (
	"testing"
	"time"
)

func TestBusyWait_IsTwoSeconds(t *testing.T) {
	t.Parallel()

	// The spec's Busy files gives a held file two seconds, so a test that
	// shortens the wait does it with RenameWithin and never by this value.
	if BusyWait != 2*time.Second {
		t.Errorf("BusyWait = %v, want 2s", BusyWait)
	}
}
