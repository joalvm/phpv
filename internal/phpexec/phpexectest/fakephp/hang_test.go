package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRun_HangsWhereTheHangFileIsUntilItsPatienceRunsOut(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, hangFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr strings.Builder

	start := time.Now()
	code := run([]string{"-n", "-m"}, process{dir: dir, patience: 50 * time.Millisecond}, &stdout, &stderr)

	if elapsed := time.Since(start); elapsed < 50*time.Millisecond {
		t.Errorf("php -n -m beside the hang file ended after %s, want it to hold on for its patience of 50ms", elapsed)
	}

	if code != 1 || stdout.String() != "" || !strings.Contains(stderr.String(), hangFile) {
		t.Errorf("php -n -m beside the hang file = exit %d, stdout %q, stderr %q; want exit 1, no stdout and the name of the hang file on stderr", code, stdout.String(), stderr.String())
	}
}

func TestRun_AnswersWhereThereIsNoHangFile(t *testing.T) {
	t.Parallel()

	stdout, _, code := php(t, "", "-n", "-m")
	if code != 0 || !strings.Contains(stdout, "[PHP Modules]") {
		t.Errorf("php -n -m with no hang file = exit %d, stdout %q; want it to answer", code, stdout)
	}
}
