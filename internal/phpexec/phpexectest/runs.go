package phpexectest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// RunLog is the name of the file beside the fake PHP that makes it note
// each run, as fakephp reads it: one line of arguments for each run.
const RunLog = "phpv-fakephp-runs.log"

// WatchRuns makes the fake PHP that sits in dir, as php.exe, note each run
// from now on, and returns a function that gives the arguments of each run
// so far, one string each, in order. A test counts with it what a phpv
// command starts, where the command gives no other sign of it. The log is
// in dir, so the runs of other folders never mix in.
func WatchRuns(tb testing.TB, dir string) func() []string {
	tb.Helper()

	path := filepath.Join(dir, RunLog)

	if err := os.WriteFile(path, nil, 0o600); err != nil {
		tb.Fatalf("create the run log %s: %v", path, err)
	}

	return func() []string {
		tb.Helper()

		data, err := os.ReadFile(path)
		if err != nil {
			tb.Fatalf("read the run log %s: %v", path, err)
		}

		if len(data) == 0 {
			return nil
		}

		return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}
}
