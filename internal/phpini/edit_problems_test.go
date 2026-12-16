package phpini

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

const (
	// brokenCopy breaks a rule of the layer format: a setting is not an
	// array.
	brokenCopy = "[settings]\nmemory_limit = []\n"
	// fixedCopy is what the user writes after brokenCopy.
	fixedCopy = "[settings]\nmemory_limit = \"512M\"\n"
	// startupCopy is a layer that PHP does not start with.
	startupCopy = "[settings]\n\"phpv_test.startup_error\" = \"broken on purpose\"\n"
)

// editFails runs Edit and returns its error, which the test expects.
func editFails(t *testing.T, s *Service, editor Editor, req EditRequest) error {
	t.Helper()

	_, err := editKeeps(t, s, editor, req)

	return err
}

// editKeeps runs Edit and returns the path of the copy that it kept and its
// error, which the test expects. It removes that copy when the test ends.
func editKeeps(t *testing.T, s *Service, editor Editor, req EditRequest) (string, error) {
	t.Helper()

	result, err := s.WithEditor(editor).Edit(t.Context(), req)
	if err == nil {
		t.Fatalf("Edit(%+v) = %+v, want an error", req, result)
	}

	if result.Kept != "" {
		t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(result.Kept)) })
	}

	return result.Kept, err
}

// assertShownBrokenCopy fails the test unless user was shown one problem:
// the array that brokenCopy holds, in the copy at path.
func assertShownBrokenCopy(t *testing.T, user *scriptedDialogue, path string) {
	t.Helper()

	if len(user.problems) != 1 {
		t.Fatalf("the user was shown %d problems, want 1", len(user.problems))
	}

	problem, ok := errors.AsType[*LayerError](user.problems[0])
	if !ok || problem.Path != path || problem.Key != "memory_limit" || !errors.Is(problem, ErrArray) {
		t.Errorf("the problem shown = %v, want a *LayerError on the copy, at memory_limit, for an array", user.problems[0])
	}
}

func TestEdit_ABrokenCopyAnsweredYesOpensTheSameCopyAgain(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	fake := platformtest.NewFakeEditor(t, brokenCopy, fixedCopy)
	user := asksAgain(true)

	got := editOK(t, s, waitingEditor(fake), "", user)

	if fake.Runs() != 2 || fake.Saw(t, 2) != brokenCopy || fake.Opened(t, 2) != fake.Opened(t, 1) {
		t.Errorf("the editor ran %d times and saw %q the second time on %s, want 2 runs on the same copy, with its broken text",
			fake.Runs(), fake.Saw(t, 2), fake.Opened(t, 2))
	}

	assertShownBrokenCopy(t, user, fake.Opened(t, 1))

	if got.Outcome != EditApplied || string(readFile(t, h.GlobalLayerPath())) != fixedCopy {
		t.Errorf("Edit() = %+v, global layer %q, want the fixed copy applied", got, readFile(t, h.GlobalLayerPath()))
	}
}

func TestEdit_ABrokenCopyNobodyAnswersYesToStopsWithItsErrorAndWritesNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		dialogue *scriptedDialogue
		asked    int
	}{
		{name: "answered_no", dialogue: asksAgain(false), asked: 1},
		{name: "no_terminal_json_or_yes", dialogue: noUser(), asked: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			withGeneratedLayers(t, h, s, handLayer)

			before := snapshot(t, h.Root())
			fake := platformtest.NewFakeEditor(t, brokenCopy, fixedCopy)

			err := editFails(t, s, waitingEditor(fake), EditRequest{Dialogue: tc.dialogue})

			layerErr, ok := errors.AsType[*LayerError](err)
			if !ok || layerErr.Path != fake.Opened(t, 1) || layerErr.Key != "memory_limit" {
				t.Errorf("Edit() error = %v, want a *LayerError on the copy, at memory_limit", err)
			}

			// An editor that changes nothing, or a user who says no, never
			// loops: the editor runs once.
			if fake.Runs() != 1 || len(tc.dialogue.problems) != tc.asked {
				t.Errorf("the editor ran %d times and the user was shown %d problems, want 1 run and %d", fake.Runs(), len(tc.dialogue.problems), tc.asked)
			}

			assertNothingWritten(t, h, before)
		})
	}
}

func TestEdit_APHPThatDoesNotStartWithTheCopyIsAProblemToFix(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	before := snapshot(t, h.Root())
	fake := platformtest.NewFakeEditor(t, startupCopy, fixedCopy)
	user := asksAgain(true)

	got := editOK(t, s, waitingEditor(fake), "", user)

	check, ok := errors.AsType[*CheckError](user.problems[0])
	isBroken := func(line string) bool { return strings.Contains(line, "PHP Startup: broken on purpose") }

	if !ok || check.Version != "8.4" || !slices.ContainsFunc(check.Err.Lines, isBroken) {
		t.Errorf("the problem shown = %v, want a *CheckError of 8.4 with the line of PHP", user.problems[0])
	}

	if got.Outcome != EditApplied || fake.Runs() != 2 || fake.Saw(t, 2) != startupCopy {
		t.Errorf("Edit() = %+v after %d runs, want the second run to open the same copy", got.Outcome, fake.Runs())
	}

	if diff := cmp.Diff([]string{"config/global.toml", "versions/8.4/php.ini", "versions/8.5/php.ini"}, changedFiles(before, snapshot(t, h.Root()))); diff != "" {
		t.Errorf("Edit() changed these files (-want +got):\n%s", diff)
	}
}

func TestEdit_APHPThatDoesNotStartAnsweredNoStopsAndWritesNothing(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	before := snapshot(t, h.Root())
	fake := platformtest.NewFakeEditor(t, startupCopy)

	err := editFails(t, s, waitingEditor(fake), EditRequest{Dialogue: asksAgain(false)})

	if check, ok := errors.AsType[*CheckError](err); !ok || check.Version != "8.4" {
		t.Errorf("Edit() error = %v, want a *CheckError of 8.4", err)
	}

	assertNothingWritten(t, h, before)
}

func TestEdit_AnotherLayerThatCannotBeReadStopsBeforeTheEditorOpens(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version string
		broken  string
	}{
		{name: "the_global_one_for_a_version", version: "8.4", broken: "global.toml"},
		{name: "the_one_of_a_version_for_the_global_one", version: "", broken: "8.5.toml"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			brokenLayer(tc.broken)(t, h)

			user := asksAgain(true)
			fake := platformtest.NewFakeEditor(t, fixedCopy)

			err := editFails(t, s, waitingEditor(fake), EditRequest{Version: tc.version, Dialogue: user})

			want := filepath.Join(filepath.Dir(h.GlobalLayerPath()), tc.broken)
			if layerErr, ok := errors.AsType[*LayerError](err); !ok || layerErr.Path != want {
				t.Errorf("Edit(%q) error = %v, want a *LayerError on %s", tc.version, err, want)
			}

			if fake.Runs() != 0 || len(user.problems) != 0 {
				t.Errorf("Edit(%q) opened the editor %d times and showed %d problems, want neither: no copy could be applied", tc.version, fake.Runs(), len(user.problems))
			}
		})
	}
}

func TestEdit_KeepsWhatTheUserWroteWhenAnErrorStopsIt(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	// Someone edits a php.ini by hand while the copy is open, after the
	// checks that come before the editor.
	editor := editorFunc(func(path string) error {
		_ = editByHand(t, h, map[string]func([]byte) []byte{
			"8.5": func(text []byte) []byte { return append(text, "memory_limit = 1G\n"...) },
		})

		return os.WriteFile(path, []byte(fixedCopy), 0o600)
	})

	kept, err := editKeeps(t, s, editor, EditRequest{Dialogue: noUser()})
	if _, ok := errors.AsType[*EditedError](err); !ok {
		t.Fatalf("Edit() error = %v, want an *EditedError", err)
	}

	assertKept(t, kept, fixedCopy)

	if got := string(readFile(t, h.GlobalLayerPath())); got == fixedCopy {
		t.Errorf("the global layer holds the copy, want it as it was")
	}
}

func TestEdit_KeepsABrokenCopyThatTheUserDoesNotOpenAgain(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	kept, _ := editKeeps(t, s, waitingEditor(platformtest.NewFakeEditor(t, brokenCopy)), EditRequest{Dialogue: asksAgain(false)})

	assertKept(t, kept, brokenCopy)
}

func TestEdit_KeepsNoCopyThatHoldsNothingOfTheUser(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	var opened string

	failure := errors.New("the editor broke")

	kept, err := editKeeps(t, s, editorFunc(func(path string) error {
		opened = path

		return failure
	}), EditRequest{Dialogue: noUser()})

	if !errors.Is(err, failure) || kept != "" {
		t.Errorf("Edit() kept %q with the error %v, want no copy and the error of the editor", kept, err)
	}

	if _, err := os.Stat(filepath.Dir(opened)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder of the copy after Edit: %v, want it removed", err)
	}
}

// editorFunc is an Editor that waits, and that does in the test what the
// user does with the file.
type editorFunc func(path string) error

func (editorFunc) Waits() bool { return true }

func (f editorFunc) Open(_ context.Context, path string) error { return f(path) }

// assertKept fails the test unless the copy at path holds text.
func assertKept(t *testing.T, path, text string) {
	t.Helper()

	if path == "" {
		t.Fatal("Edit kept no copy, want the one with what the user wrote")
	}

	if got := string(readFile(t, path)); got != text {
		t.Errorf("the copy kept in %s holds %q, want %q", path, got, text)
	}
}

func TestEdit_AHandEditedPHPIniStopsBeforeTheEditorOpensUnlessForced(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	want := editByHand(t, h, map[string]func([]byte) []byte{
		"8.5": func(text []byte) []byte { return append(text, "memory_limit = 1G\n"...) },
	})
	before := snapshot(t, h.Root())
	fake := platformtest.NewFakeEditor(t, fixedCopy)

	err := editFails(t, s, waitingEditor(fake), EditRequest{Dialogue: noUser()})

	if edited, ok := errors.AsType[*EditedError](err); !ok || !cmp.Equal(edited, want) {
		t.Errorf("Edit() error = %v, want %v", err, want)
	}

	if fake.Runs() != 0 {
		t.Errorf("the editor ran %d times, want 0: the user never edits in vain", fake.Runs())
	}

	assertNothingWritten(t, h, before)

	got, err := s.WithEditor(waitingEditor(fake)).Edit(t.Context(), EditRequest{Force: true, Dialogue: noUser()})
	if err != nil || got.Outcome != EditApplied {
		t.Fatalf("Edit(force) = %+v, %v, want the copy applied over the php.ini edited by hand", got, err)
	}

	assertWrittenWithMemoryLimit(t, iniPath(t, h, "8.5"))
}

// assertWrittenWithMemoryLimit fails the test unless phpv wrote the php.ini
// at path, with a memory limit of 512M.
func assertWrittenWithMemoryLimit(t *testing.T, path string) {
	t.Helper()

	if text := readFile(t, path); Edited(text) || !strings.Contains(string(text), "\nmemory_limit = 512M\n") {
		t.Errorf("php.ini %s = %q, want it written by phpv with memory_limit 512M", path, text)
	}
}

func TestEdit_ASecondWriterWaitsForTheLockWhileTheEditorIsOpen(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	fake := platformtest.NewFakeEditor(t, fixedCopy)
	fake.Hold(t)

	var (
		wg      sync.WaitGroup
		edited  EditResult
		editErr error
	)

	wg.Go(func() {
		edited, editErr = s.WithEditor(waitingEditor(fake)).Edit(t.Context(), EditRequest{Dialogue: noUser()})
	})

	fake.WaitStarted(t, 1)

	second := New(home.New(h.Root(), home.Options{LockWait: 10 * time.Millisecond, BusyWait: testBusyWait})).WithClock(frozenClock())
	if _, err := second.SetDirective(t.Context(), directive("", "post_max_size", "9M")); !isLocked(err) {
		t.Errorf("SetDirective while the editor is open error = %v, want a *home.LockedError", err)
	}

	if layer := string(readFile(t, h.GlobalLayerPath())); layer != handLayer {
		t.Errorf("global layer while the editor is open = %q, want it as it was", layer)
	}

	fake.Release(t)
	wg.Wait()

	if editErr != nil || edited.Outcome != EditApplied {
		t.Fatalf("Edit() = %+v, %v after the editor was released, want the copy applied", edited, editErr)
	}
}

func TestEdit_NotepadAsksWhetherTheCopyIsSavedAndAppliesItOnYes(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	fake := platformtest.NewFakeEditor(t, fixedCopy)
	user := &scriptedDialogue{interactive: true, saved: []bool{true}}

	got := editOK(t, s, notepadEditor(fake), "", user)

	if got.Outcome != EditApplied || user.asked != 1 || string(readFile(t, h.GlobalLayerPath())) != fixedCopy {
		t.Errorf("Edit() = %+v after %d questions, global layer %q, want the copy applied after one question",
			got.Outcome, user.asked, readFile(t, h.GlobalLayerPath()))
	}
}

func TestEdit_NotepadAnsweredNoWritesNothing(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	before := snapshot(t, h.Root())
	fake := platformtest.NewFakeEditor(t, fixedCopy)

	got := editOK(t, s, notepadEditor(fake), "", &scriptedDialogue{interactive: true, saved: []bool{false}})

	want := EditResult{Outcome: EditDeclined, Writing: newWriting("")}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Edit() result (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)
}

func TestEdit_NotepadAskedAgainOpensTheCopyAndAsksAgainWhetherItIsSaved(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	fake := platformtest.NewFakeEditor(t, brokenCopy, fixedCopy)
	user := &scriptedDialogue{interactive: true, saved: []bool{true, true}, again: []bool{true}}

	got := editOK(t, s, notepadEditor(fake), "", user)

	if got.Outcome != EditApplied || user.asked != 2 || fake.Runs() != 2 {
		t.Errorf("Edit() = %+v after %d questions and %d runs, want the copy applied after 2 of each", got.Outcome, user.asked, fake.Runs())
	}
}

func TestEdit_WithoutAnEditorThatWaitsAndNobodyToAskStopsBeforeItOpensAnything(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	before := snapshot(t, h.Root())
	fake := platformtest.NewFakeEditor(t, fixedCopy)

	err := editFails(t, s, notepadEditor(fake), EditRequest{Dialogue: noUser()})

	if !errors.Is(err, platform.ErrNoEditor) || fake.Runs() != 0 {
		t.Errorf("Edit() error = %v after %d runs, want platform.ErrNoEditor and no run", err, fake.Runs())
	}

	assertNothingWritten(t, h, before)
}

func TestEdit_RefusesWhatItCannotEditBeforeTheEditorOpens(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	fake := platformtest.NewFakeEditor(t, fixedCopy)

	err := editFails(t, s, waitingEditor(fake), EditRequest{Version: "8.3", Dialogue: noUser()})

	if _, ok := errors.AsType[*NotInstalledError](err); !ok || fake.Runs() != 0 {
		t.Errorf("Edit(8.3) error = %v after %d runs, want a *NotInstalledError and no run", err, fake.Runs())
	}

	locked := New(home.New(h.Root(), home.Options{LockWait: 10 * time.Millisecond, BusyWait: testBusyWait})).WithClock(frozenClock())

	holder, lockErr := h.Lock(t.Context())
	if lockErr != nil {
		t.Fatalf("Lock error = %v", lockErr)
	}

	t.Cleanup(func() { _ = holder.Release() })

	err = editFails(t, locked, waitingEditor(fake), EditRequest{Dialogue: noUser()})

	if !isLocked(err) || fake.Runs() != 0 {
		t.Errorf("Edit() while another writer holds the lock error = %v after %d runs, want a *home.LockedError and no run", err, fake.Runs())
	}
}

func TestEdit_AnEditorThatFailsStopsTheEditAndRemovesTheCopy(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	before := snapshot(t, h.Root())

	err := editFails(t, s, missingEditor(), EditRequest{Dialogue: noUser()})

	if failure, ok := errors.AsType[*platform.EditorError](err); !ok || failure.Program != "phpv-no-such-editor" {
		t.Errorf("Edit() error = %v, want a *platform.EditorError for the program", err)
	}

	assertNothingWritten(t, h, before)
}
