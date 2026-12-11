package phpexectest

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// placeFake puts the fake PHP in dir as php.exe, with a hard link or else
// a copy, and returns its path.
func placeFake(t *testing.T, dir string) string {
	t.Helper()

	fake := Build(t)
	placed := filepath.Join(dir, executable)

	if err := os.Link(fake, placed); err == nil {
		return placed
	}

	data, err := os.ReadFile(fake)
	if err != nil {
		t.Fatalf("read the fake PHP %s: %v", fake, err)
	}

	if err := os.WriteFile(placed, data, 0o700); err != nil {
		t.Fatalf("copy the fake PHP to %s: %v", placed, err)
	}

	return placed
}

// runFake runs the fake PHP at exe with args, and stops the test when it
// fails.
func runFake(t *testing.T, exe string, args ...string) {
	t.Helper()

	if output, err := exec.CommandContext(t.Context(), exe, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s %q = %v, output %q; want no error", exe, args, err, output)
	}
}

func TestWatchRuns_TellsWhatRanSinceItStarted(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := placeFake(t, dir)

	// A run before the watch has no log to join.
	runFake(t, exe, "-n", "-m")

	runs := WatchRuns(t, dir)

	if got := runs(); len(got) != 0 {
		t.Errorf("runs of the fake before any run = %q, want none", got)
	}

	runFake(t, exe, "-n", "-r", "echo 1;")
	runFake(t, exe, "-n", "-m")

	want := []string{"-n -r echo 1;", "-n -m"}
	if diff := cmp.Diff(want, runs()); diff != "" {
		t.Errorf("runs of the fake after two runs (-want +got):\n%s", diff)
	}
}

func TestWatchRuns_KeepsTheRunsOfEachFolderApart(t *testing.T) {
	t.Parallel()

	first, second := t.TempDir(), t.TempDir()
	firstRuns, secondRuns := WatchRuns(t, first), WatchRuns(t, second)

	runFake(t, placeFake(t, first), "-n", "-m")
	runFake(t, placeFake(t, second), "-n", "-r", "echo 1;")

	if diff := cmp.Diff([]string{"-n -m"}, firstRuns()); diff != "" {
		t.Errorf("runs of the fake in the first folder (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff([]string{"-n -r echo 1;"}, secondRuns()); diff != "" {
		t.Errorf("runs of the fake in the second folder (-want +got):\n%s", diff)
	}
}
