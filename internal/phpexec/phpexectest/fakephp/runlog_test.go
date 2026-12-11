package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestRun_LogsEachRunWhereALogExists(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	log := filepath.Join(dir, runLogName)

	if err := os.WriteFile(log, nil, 0o600); err != nil {
		t.Fatalf("create %s: %v", log, err)
	}

	for _, args := range [][]string{{"-n", "-r", "echo 1;"}, {"-n", "-m"}} {
		var stdout, stderr strings.Builder

		if code := run(args, process{dir: dir}, &stdout, &stderr); code != 0 {
			t.Fatalf("php %q exit %d, stderr %q; want exit 0", args, code, stderr.String())
		}
	}

	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("read %s: %v", log, err)
	}

	want := []string{"-n -r echo 1;", "-n -m", ""}
	if diff := cmp.Diff(want, strings.Split(string(data), "\n")); diff != "" {
		t.Errorf("the run log of two runs (-want +got):\n%s", diff)
	}
}

func TestRun_WritesNoLogWhereNoneExists(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	var stdout, stderr strings.Builder

	if code := run([]string{"-n", "-r", "echo 1;"}, process{dir: dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("php -n -r exit %d, stderr %q; want exit 0", code, stderr.String())
	}

	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("the folder of a run without a log = %v, %v; want it empty", entries, err)
	}
}

func TestRun_FailsWhereTheLogCannotBeWritten(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// A folder under the name of the log: it exists, and nothing opens it
	// for writing.
	if err := os.Mkdir(filepath.Join(dir, runLogName), 0o750); err != nil {
		t.Fatalf("create the folder %s: %v", runLogName, err)
	}

	var stdout, stderr strings.Builder

	code := run([]string{"-n", "-r", "echo 1;"}, process{dir: dir}, &stdout, &stderr)
	if code != 1 || stdout.String() != "" || !strings.HasPrefix(stderr.String(), "fakephp: ") {
		t.Errorf("php -n -r with a log it cannot write = %q, stderr %q, exit %d; want no output, a fakephp error, exit 1", stdout.String(), stderr.String(), code)
	}
}
