package phpini

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// missingDLLCopy is a layer that turns on opcache, which 8.5 has no DLL
// for.
const missingDLLCopy = "[extensions]\nopcache = true\n"

func TestEdit_ACopyThatTurnsOnAMissingDLLIsAProblemToFix(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	before := snapshot(t, h.Root())
	fake := platformtest.NewFakeEditor(t, missingDLLCopy, fixedCopy)
	user := asksAgain(true)

	got := editOK(t, s, waitingEditor(fake), "8.5", user)

	if len(user.problems) != 1 {
		t.Fatalf("the user was shown %d problems, want 1", len(user.problems))
	}

	if missing, ok := errors.AsType[*MissingDLLError](user.problems[0]); !ok || missing.Version != "8.5" || missing.Extension != "opcache" {
		t.Errorf("the problem shown = %v, want a *MissingDLLError for opcache in 8.5", user.problems[0])
	}

	if got.Outcome != EditApplied || fake.Runs() != 2 || fake.Saw(t, 2) != missingDLLCopy {
		t.Errorf("Edit(8.5) = %+v after %d runs, want the second run to open the same copy", got.Outcome, fake.Runs())
	}

	if diff := cmp.Diff([]string{"config/8.5.toml", "versions/8.5/php.ini"}, changedFiles(before, snapshot(t, h.Root()))); diff != "" {
		t.Errorf("Edit(8.5) changed these files (-want +got):\n%s", diff)
	}
}

func TestEdit_ACopyThatTurnsOnAMissingDLLStopsWithItsErrorAndWritesNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		user *scriptedDialogue
	}{
		{name: "answered_no", user: asksAgain(false)},
		{name: "no_question_reaches_the_user", user: noUser()},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			withGeneratedLayers(t, h, s, handLayer)

			before := snapshot(t, h.Root())
			fake := platformtest.NewFakeEditor(t, missingDLLCopy)

			got, err := s.WithEditor(waitingEditor(fake)).Edit(t.Context(), EditRequest{Version: "8.5", Dialogue: tc.user})

			if missing, ok := errors.AsType[*MissingDLLError](err); !ok || missing.Version != "8.5" || missing.Extension != "opcache" {
				t.Errorf("Edit(8.5) error = %v, want a *MissingDLLError for opcache in 8.5", err)
			}

			// Nothing was written, so the edit does not say it applied,
			// and the copy stays.
			if diff := cmp.Diff(EditResult{Kept: fake.Opened(t, 1)}, got); diff != "" {
				t.Errorf("Edit(8.5) result (-want +got):\n%s", diff)
			}

			if fake.Runs() != 1 {
				t.Errorf("the editor ran %d times, want 1", fake.Runs())
			}

			assertNothingWritten(t, h, before)
		})
	}
}

func TestEdit_AMissingDLLOfAnotherLayerIsNotAProblemOfTheCopy(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	putLayer(t, filepath.Join(h.ConfigDir(), "8.5.toml"), missingDLLCopy)

	user := asksAgain(true)
	fake := platformtest.NewFakeEditor(t, fixedCopy)

	got, err := s.WithEditor(waitingEditor(fake)).Edit(t.Context(), EditRequest{Dialogue: user})

	if missing, ok := errors.AsType[*MissingDLLError](err); !ok || missing.Version != "8.5" {
		t.Errorf("Edit() error = %v, want a *MissingDLLError of 8.5", err)
	}

	if len(user.problems) != 0 || fake.Runs() != 1 {
		t.Errorf("Edit() showed %d problems in %d runs, want none in 1: the copy is not at fault", len(user.problems), fake.Runs())
	}

	if diff := cmp.Diff(EditResult{Kept: fake.Opened(t, 1)}, got); diff != "" {
		t.Errorf("Edit() result (-want +got):\n%s", diff)
	}
}

func TestEdit_APHPThatDoesNotStartWithTheCopyNeverReportsApplied(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	fake := platformtest.NewFakeEditor(t, startupCopy)

	got, err := s.WithEditor(waitingEditor(fake)).Edit(t.Context(), EditRequest{Dialogue: asksAgain(false)})

	if _, ok := errors.AsType[*CheckError](err); !ok {
		t.Errorf("Edit() error = %v, want a *CheckError", err)
	}

	if diff := cmp.Diff(EditResult{Kept: fake.Opened(t, 1)}, got); diff != "" {
		t.Errorf("Edit() result (-want +got):\n%s", diff)
	}
}
