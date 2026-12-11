package platformtest

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// within is how long a test waits for a trap that must release: a bound
// that only a trap that never releases reaches.
const within = 30 * time.Second

// shortDelay is the delay of the traps of these tests.
const shortDelay = 20 * time.Millisecond

func TestBusyTrapDelay_IsShorterThanTheProductionWaitForABusyFile(t *testing.T) {
	t.Parallel()

	// A program that waits the 2 seconds of production must find the file
	// free before it gives up.
	if BusyTrapDelay >= 2*time.Second {
		t.Errorf("BusyTrapDelay = %v, want less than the 2s that production waits for a busy file", BusyTrapDelay)
	}
}

func TestStartTrap_ReleasesOnceTheDelayPassesAfterReady(t *testing.T) {
	t.Parallel()

	released := make(chan struct{})
	readyAt := make(chan time.Time, 1)

	disarm := startTrap(func() { close(released) }, shortDelay, func(<-chan struct{}) bool {
		readyAt <- time.Now()

		return true
	})
	defer disarm()

	select {
	case <-released:
	case <-time.After(within):
		t.Fatalf("the trap released nothing in %v, want the file released after its delay", within)
	}

	if waited := time.Since(<-readyAt); waited < shortDelay {
		t.Errorf("the trap released %v after it was ready, want at least its delay %v", waited, shortDelay)
	}
}

func TestStartTrap_DisarmedBeforeTheDelayReleasesNothing(t *testing.T) {
	t.Parallel()

	var released atomic.Bool

	disarm := startTrap(func() { released.Store(true) }, time.Hour, func(<-chan struct{}) bool { return true })
	disarm()
	disarm() // a second call is no harm

	if released.Load() {
		t.Error("a disarmed trap released the file, want it held")
	}
}

func TestStartTrap_DisarmedBeforeItIsReadyReleasesNothingAndStopsWaiting(t *testing.T) {
	t.Parallel()

	var released atomic.Bool

	waiting := make(chan struct{})

	disarm := startTrap(func() { released.Store(true) }, shortDelay, func(stop <-chan struct{}) bool {
		close(waiting)
		<-stop

		return false
	})

	<-waiting
	disarm()

	if released.Load() {
		t.Error("a trap that never got ready released the file, want it held")
	}
}

func TestWaitForTemp_SeesATempEntryWhenItAppearsAndNoOtherEntry(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	found := make(chan bool, 1)

	go func() { found <- waitForTemp(dir, make(chan struct{})) }()

	// Entries that are no temporary files, and a folder that is not there.
	if err := os.WriteFile(filepath.Join(dir, "composer.exe"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	time.Sleep(4 * busyTrapPoll)

	select {
	case <-found:
		t.Fatal("waitForTemp returned for a folder with no .tmp- entry, want it to keep waiting")
	default:
	}

	if err := os.WriteFile(filepath.Join(dir, ".tmp-composer.exe-K3LQ7A"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	select {
	case got := <-found:
		if !got {
			t.Error("waitForTemp = false after a .tmp- entry appeared, want true")
		}
	case <-time.After(within):
		t.Fatalf("waitForTemp saw no .tmp- entry in %v", within)
	}
}

func TestWaitForTemp_AFolderThatIsNotThereHoldsNoTempAndStopsWhenAsked(t *testing.T) {
	t.Parallel()

	stop := make(chan struct{})
	found := make(chan bool, 1)

	go func() { found <- waitForTemp(filepath.Join(t.TempDir(), "missing"), stop) }()

	close(stop)

	select {
	case got := <-found:
		if got {
			t.Error("waitForTemp of a missing folder = true, want false")
		}
	case <-time.After(within):
		t.Fatalf("waitForTemp did not stop in %v after stop closed", within)
	}
}

func TestTrapLongWaitOnTemp_ReleasesNothingWhileNoTempEntryAppears(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	var released atomic.Bool

	disarm := TrapLongWaitOnTemp(dir, func() { released.Store(true) })
	defer disarm()

	// No temporary file, so the delay has not begun.
	time.Sleep(4 * busyTrapPoll)

	if released.Load() {
		t.Error("TrapLongWaitOnTemp released the file with no .tmp- entry in its folder, want it held")
	}
}

func TestTrapLongWaitOnTemp_ReleasesBusyTrapDelayAfterATempEntryAppears(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	released := make(chan time.Time, 1)

	disarm := TrapLongWaitOnTemp(dir, func() { released <- time.Now() })
	defer disarm()

	start := time.Now()
	if err := os.WriteFile(filepath.Join(dir, ".tmp-composer.exe-K3LQ7A"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	select {
	case at := <-released:
		if at.Sub(start) < BusyTrapDelay {
			t.Errorf("the trap released %v after the temporary file, want at least %v", at.Sub(start), BusyTrapDelay)
		}
	case <-time.After(within):
		t.Fatalf("the trap released nothing in %v after the temporary file appeared", within)
	}
}

func TestTrapLongWait_ReleasesBusyTrapDelayAfterItStarts(t *testing.T) {
	t.Parallel()

	released := make(chan time.Time, 1)
	start := time.Now()

	disarm := TrapLongWait(func() { released <- time.Now() })
	defer disarm()

	select {
	case at := <-released:
		if at.Sub(start) < BusyTrapDelay {
			t.Errorf("the trap released %v after it started, want at least %v", at.Sub(start), BusyTrapDelay)
		}
	case <-time.After(within):
		t.Fatalf("the trap released nothing in %v", within)
	}
}

func TestTrapLongWait_DisarmedAtOnceReleasesNothing(t *testing.T) {
	t.Parallel()

	var released atomic.Bool

	TrapLongWait(func() { released.Store(true) })()

	if released.Load() {
		t.Error("a TrapLongWait disarmed at once released the file, want it held")
	}
}

func TestTrapLongWaitOnRun_StartsItsDelayWhenTheProgramRunsAfterTheTempEntry(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	log := filepath.Join(dir, "runs.log")
	released := make(chan time.Time, 1)

	if err := os.WriteFile(log, []byte("a run before the temporary file\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	disarm := TrapLongWaitOnRun(dir, log, func() { released <- time.Now() })
	defer disarm()

	// The temporary file alone does not start the delay: the program that
	// the call runs next may take as long as it wants to start.
	if err := os.WriteFile(filepath.Join(dir, ".tmp-php.ini-K3LQ7A"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	time.Sleep(BusyTrapDelay + 4*busyTrapPoll)

	select {
	case <-released:
		t.Fatal("the trap released the file before the program ran, want it held")
	default:
	}

	start := time.Now()
	appendTo(t, log, "-c .tmp-php.ini-K3LQ7A\n")

	select {
	case at := <-released:
		if at.Sub(start) < BusyTrapDelay {
			t.Errorf("the trap released %v after the run, want at least %v", at.Sub(start), BusyTrapDelay)
		}
	case <-time.After(within):
		t.Fatalf("the trap released nothing in %v after the program ran", within)
	}
}

func TestTrapLongWaitOnRun_ReleasesNothingForARunThatCameBeforeTheTempEntry(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	log := filepath.Join(dir, "runs.log")

	var released atomic.Bool

	disarm := TrapLongWaitOnRun(dir, log, func() { released.Store(true) })

	// A program that ran before the call wrote its temporary file is not the
	// program that the call runs after it.
	appendTo(t, log, "-m\n")
	time.Sleep(4 * busyTrapPoll)

	if err := os.WriteFile(filepath.Join(dir, ".tmp-php.ini-K3LQ7A"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	time.Sleep(4 * busyTrapPoll)
	disarm()

	if released.Load() {
		t.Error("the trap released the file for a run that came before the temporary file, want it held")
	}
}

func TestWaitForRun_StopsWhenAskedBeforeAndAfterTheTempEntry(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	log := filepath.Join(dir, "runs.log")

	for _, temp := range []bool{false, true} {
		if temp {
			if err := os.WriteFile(filepath.Join(dir, ".tmp-php.ini-K3LQ7A"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}

		stop := make(chan struct{})
		found := make(chan bool, 1)

		go func() { found <- waitForRun(dir, log, stop) }()

		time.Sleep(4 * busyTrapPoll)
		close(stop)

		select {
		case got := <-found:
			if got {
				t.Errorf("waitForRun with a temporary file = %v and no run, want false after stop", temp)
			}
		case <-time.After(within):
			t.Fatalf("waitForRun did not stop in %v after stop closed, with a temporary file = %v", within, temp)
		}
	}
}

// appendTo appends text to the file at path, which it creates when it is not
// there.
func appendTo(t *testing.T, path, text string) {
	t.Helper()

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := file.WriteString(text); err != nil {
		t.Fatal(err)
	}

	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
