package phpini

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec"
)

func TestApplyChanges_ChecksEveryVersionEvenWhenAnEarlierOneFails(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	broken := Change{Edits: []Edit{SetSetting{Directive: "phpv_test.startup_error", Value: "broken on purpose"}}}
	checks := watchChecks(t, h, "8.4", "8.5")
	before := snapshot(t, h.Root())

	_, err := s.ApplyChanges(t.Context(), []Change{broken}, ApplyOptions{})

	failures, ok := errors.AsType[checkFailures](err)
	if !ok {
		t.Fatalf("ApplyChanges(startup error in the global layer) error = %v, want the failed checks of both versions", err)
	}

	var versions []string
	for _, check := range failures.checks() {
		versions = append(versions, check.Version)
	}

	if diff := cmp.Diff([]string{"8.4", "8.5"}, versions); diff != "" {
		t.Errorf("ApplyChanges(startup error in the global layer) failed checks of versions (-want +got):\n%s", diff)
	}

	if first, _ := errors.AsType[*CheckError](err); first == nil || first.Version != "8.4" {
		t.Errorf("ApplyChanges(startup error in the global layer) first *CheckError = %+v, want the one of 8.4", first)
	}

	if diff := cmp.Diff(map[string]int{"8.4": 1, "8.5": 1}, checks()); diff != "" {
		t.Errorf("startup checks of each PHP after a change that breaks both versions (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(before, snapshot(t, h.Root())); diff != "" {
		t.Errorf("ApplyChanges(startup error in the global layer) changed the files (-before +after):\n%s", diff)
	}
}

func TestCheckFailures_ErrorSaysEveryFailure(t *testing.T) {
	t.Parallel()

	failures := checkFailures{
		&CheckError{Version: "8.4", Err: &phpexec.StartupError{Lines: []string{"one"}}},
		&CheckError{Version: "8.5", Err: &phpexec.StartupError{Lines: []string{"two"}}},
	}

	got := failures.Error()
	for _, want := range []string{"8.4", "one", "8.5", "two"} {
		if !strings.Contains(got, want) {
			t.Errorf("checkFailures.Error() = %q, want it to hold %q", got, want)
		}
	}
}
