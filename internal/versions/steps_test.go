package versions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// sourceSteps hears only the sources that a download is tried from, as the
// tests of install and update need to watch or to stop a download.
type sourceSteps struct {
	quiet

	heard announcer
}

func (st sourceSteps) source(url, failed string) error {
	return st.heard(url, failed)
}

// hearing returns steps that call heard for each source and hear nothing else.
func hearing(heard announcer) steps {
	return sourceSteps{heard: heard}
}

// stepTime is how long a step takes on the clock of steppingClock.
const stepTime = 100 * time.Millisecond

// steppingClock returns a clock that advances by stepTime with each call, so
// a step that reads it at its start and at its end takes stepTime, and the
// times that a command prints are the same on every run.
func steppingClock() func() time.Time {
	var calls atomic.Int64

	return func() time.Time {
		return clockStart().Add(time.Duration(calls.Add(1)) * stepTime)
	}
}

// clockStart is the time that steppingClock starts from: its first call
// is stepTime after it.
func clockStart() time.Time {
	return time.Date(2026, time.December, 15, 10, 0, 0, 0, time.UTC)
}

// recorder is the steps that note what they hear, each step as one text with
// its data, in the order that they come.
type recorder struct {
	heard []string

	// failOn is the step that returns errStep, by its name.
	failOn string
}

var errStep = errors.New("a step failed")

func (r *recorder) hear(step string, data ...any) error {
	text := step
	for _, d := range data {
		text += fmt.Sprintf(" %v", d)
	}

	r.heard = append(r.heard, text)

	if r.failOn == step {
		return errStep
	}

	return nil
}

func (r *recorder) installing(patch string) error { return r.hear("installing", patch) }
func (r *recorder) looking() error                { return r.hear("looking") }
func (r *recorder) source(url, failed string) error {
	return r.hear("source", url, failed)
}
func (r *recorder) downloaded(size int64, took time.Duration) error {
	return r.hear("downloaded", size, took)
}
func (r *recorder) checked() error { return r.hear("checked") }
func (r *recorder) mismatched(size int64, took time.Duration) error {
	return r.hear("mismatched", size, took)
}
func (r *recorder) served(vc vcRuntimeResult) error { return r.hear("served", vc.Installed) }
func (r *recorder) written(took time.Duration) error {
	return r.hear("written", took)
}
func (r *recorder) ended(update versionUpdate) error {
	return r.hear("ended", update.Minor, update.Status)
}

// zipOf writes a file of size bytes in a new folder, and returns its path.
func zipOf(t *testing.T, size int) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "php.zip")
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestFetched_TellsTheSizeOfTheZipAndHowLongItTookThenItsChecksum(t *testing.T) {
	t.Parallel()

	s := New(newFolder(t, nil), Options{Now: steppingClock()})
	st := &recorder{}

	// fetched reads the clock once, a step after the download started.
	if err := s.fetched(st, zipOf(t, 2048), clockStart(), phpbuild.Build{SHA256: "abc"}); err != nil {
		t.Fatal(err)
	}

	want := []string{"downloaded 2048 100ms", "checked"}
	if diff := cmp.Diff(want, st.heard); diff != "" {
		t.Errorf("fetched told (-want +got):\n%s", diff)
	}
}

func TestFetched_ABuildWithoutAChecksumTellsNoCheck(t *testing.T) {
	t.Parallel()

	s := New(newFolder(t, nil), Options{Now: steppingClock()})
	st := &recorder{}

	if err := s.fetched(st, zipOf(t, 10), clockStart(), phpbuild.Build{}); err != nil {
		t.Fatal(err)
	}

	if want := []string{"downloaded 10 100ms"}; !cmp.Equal(want, st.heard) {
		t.Errorf("fetched of a build with no SHA-256 told %q, want %q", st.heard, want)
	}
}

func TestFetched_AStepThatFailsStopsTheOnesAfterIt(t *testing.T) {
	t.Parallel()

	s := New(newFolder(t, nil), Options{Now: steppingClock()})
	st := &recorder{failOn: "downloaded"}

	err := s.fetched(st, zipOf(t, 10), clockStart(), phpbuild.Build{SHA256: "abc"})
	if !errors.Is(err, errStep) || len(st.heard) != 1 {
		t.Errorf("fetched with a failing step = %v after hearing %q, want the error and no check after it", err, st.heard)
	}
}

func TestFetched_AZipThatIsGoneIsAnErrorAndTellsNothing(t *testing.T) {
	t.Parallel()

	s := New(newFolder(t, nil), Options{Now: steppingClock()})
	st := &recorder{}

	err := s.fetched(st, filepath.Join(t.TempDir(), "gone.zip"), clockStart(), phpbuild.Build{SHA256: "abc"})
	if !errors.Is(err, os.ErrNotExist) || len(st.heard) != 0 {
		t.Errorf("fetched of a zip that is gone = %v after hearing %q, want the error and nothing told", err, st.heard)
	}
}

func TestTracking_RemembersTheLastSourceAndPassesEveryStepOn(t *testing.T) {
	t.Parallel()

	inner := &recorder{}
	tracked := &tracking{steps: inner}

	for _, source := range [][2]string{{"https://one.example/php.zip", ""}, {"https://two.example/php.zip", "https://one.example/php.zip"}} {
		if err := tracked.source(source[0], source[1]); err != nil {
			t.Fatal(err)
		}
	}

	if err := tracked.checked(); err != nil {
		t.Fatal(err)
	}

	want := []string{"source https://one.example/php.zip ", "source https://two.example/php.zip https://one.example/php.zip", "checked"}
	if tracked.url != "https://two.example/php.zip" || !cmp.Equal(want, inner.heard) {
		t.Errorf("tracking remembers %q and passed %q on, want the last source and %q", tracked.url, inner.heard, want)
	}
}

func TestTracking_AFailingStepStillRemembersItsSource(t *testing.T) {
	t.Parallel()

	tracked := &tracking{steps: &recorder{failOn: "source"}}

	if err := tracked.source("https://one.example/php.zip", ""); !errors.Is(err, errStep) || tracked.url != "https://one.example/php.zip" {
		t.Errorf("source = %v and remembered %q, want the error of the step and the source", err, tracked.url)
	}
}

func TestQuiet_HearsNothingAndFailsNoStep(t *testing.T) {
	t.Parallel()

	var st steps = quiet{}

	errs := []error{
		st.installing("8.5.13"), st.looking(), st.source("https://example.test/php.zip", ""), st.downloaded(1, time.Second),
		st.checked(), st.served(vcRuntimeResult{}), st.written(time.Second), st.ended(versionUpdate{}),
	}

	for i, err := range errs {
		if err != nil {
			t.Errorf("step %d of quiet = %v, want nil", i, err)
		}
	}
}

func TestGenerate_TellsHowLongThePHPIniTook(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	s := installer(h, phpbuildtest.NewServer(t, fakeBuild(t, "8.5.13", "", commonDLLs())))
	installOK(t, s, "8.5")

	st := &recorder{}

	if _, err := s.generate(t.Context(), st, "8.5", filepath.Join(h.VersionsDir(), "8.5")); err != nil {
		t.Fatal(err)
	}

	if want := []string{"written 100ms"}; !cmp.Equal(want, st.heard) {
		t.Errorf("generate told %q, want %q", st.heard, want)
	}
}

func TestGenerate_AFailureOfThePHPIniTellsNothing(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	s := New(h, Options{ProductVersion: readPatch, Now: steppingClock()})
	st := &recorder{}

	_, err := s.generate(t.Context(), st, "8.5", filepath.Join(h.VersionsDir(), "8.5"))
	if err == nil || len(st.heard) != 0 {
		t.Errorf("generate of a folder with no PHP = %v after hearing %q, want an error and nothing told", err, st.heard)
	}
}

func TestInstall_TellsItsStepsInTheOrderThatTheyHappen(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	server := phpbuildtest.NewServer(t, build)
	st := &recorder{}

	if _, err := installer(h, server).install(t.Context(), "8.5", st, noOffer(t)); err != nil {
		t.Fatal(err)
	}

	size := len(st.heard)
	if size != 6 {
		t.Fatalf("install told %q, want six steps", st.heard)
	}

	want := []string{"installing 8.5.13", "source " + server.URL + build.Path() + " ", "downloaded", "checked", "served 14.44", "written 100ms"}
	for i, step := range want {
		if !strings.HasPrefix(st.heard[i], step) {
			t.Errorf("step %d of install = %q, want it to start with %q", i, st.heard[i], step)
		}
	}
}

func TestInstall_AStepThatFailsStopsTheInstallAndLeavesNothing(t *testing.T) {
	t.Parallel()

	for _, step := range []string{"installing", "source", "downloaded", "checked", "served", "written"} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, nil)
			server := phpbuildtest.NewServer(t, fakeBuild(t, "8.5.13", "", commonDLLs()))

			if _, err := installer(h, server).install(t.Context(), "8.5", &recorder{failOn: step}, noOffer(t)); !errors.Is(err, errStep) {
				t.Errorf("install with a failing %s = %v, want the error of the step", step, err)
			}

			assertNotInstalled(t, h, "8.5")
		})
	}
}

func TestUpdate_TellsLookingFirstAndEachVersionOldestFirstWhenItEnds(t *testing.T) {
	t.Parallel()

	builds := latestBuilds(t)
	_, s, _ := outdatedFolder(t, builds...)
	st := &recorder{}

	updateOK(t, s, updateOptions{steps: st})

	var order []string

	for _, heard := range st.heard {
		if heard == "looking" || strings.HasPrefix(heard, "ended") {
			order = append(order, heard)
		}
	}

	want := []string{"looking", "ended 8.4 updated", "ended 8.5 updated"}
	if diff := cmp.Diff(want, order); diff != "" {
		t.Errorf("update told (-want +got):\n%s", diff)
	}
}

func TestUpdate_AStepThatFailsStopsTheUpdate(t *testing.T) {
	t.Parallel()

	for _, step := range []string{"looking", "ended"} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()

			h, s, _ := outdatedFolder(t, latestBuilds(t)...)

			if _, err := s.update(t.Context(), updateOptions{steps: &recorder{failOn: step}}); !errors.Is(err, errStep) {
				t.Errorf("update with a failing %s = %v, want the error of the step", step, err)
			}

			if _, err := os.Stat(filepath.Join(h.VersionsDir(), "8.5")); err != nil {
				t.Errorf("the folder of 8.5 after the update that stopped: %v", err)
			}
		})
	}
}
