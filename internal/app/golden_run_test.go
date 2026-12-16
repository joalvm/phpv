package app_test

import "testing"

// assertPrintedGolden fails unless got exited with 0, printed nothing on
// stderr, and printed on stdout what the golden file of the test holds.
func assertPrintedGolden(t *testing.T, got run) {
	t.Helper()

	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv = exit %d, stderr %q, want exit 0 and no stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}
