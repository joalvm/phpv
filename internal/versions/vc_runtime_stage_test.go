package versions

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/platform"
)

// noOffer is the offer of the VC++ runtime of an install or an update that
// must offer nothing.
func noOffer(t *testing.T) runtimeOffer {
	t.Helper()

	return func(_ context.Context, vc vcRuntimeResult) (vcRuntimeResult, error) {
		t.Errorf("phpv offers the VC++ runtime of PHP %s, want no offer", vc.minor)

		return vc, nil
	}
}

// stageOf85 stages the build of 8.5 that server publishes with s, and
// serves its runtime with offer.
func stageOf85(t *testing.T, s *Service, offer runtimeOffer) (stagedDir string, vc vcRuntimeResult, err error) {
	t.Helper()

	index, err := s.fetchIndex(t.Context())
	if err != nil {
		t.Fatalf("fetchIndex error = %v", err)
	}

	build, err := index.Find("8.5")
	if err != nil {
		t.Fatalf("Find(8.5) error = %v", err)
	}

	staging, vc, err := s.stageServed(t.Context(), "8.5", build, func(string, string) error { return nil }, offer)

	return staging.Dir(), vc, err
}

// stagingMachine returns an empty phpv folder and the Service of the
// Windows w, where downloads.php.net publishes a build of 8.5 that does
// not start without the runtime that w lacks, and where the installer of
// the runtime is for download.
func stagingMachine(t *testing.T, w *fakeWindows) (home.Home, *Service) {
	t.Helper()

	h := newFolder(t, nil)
	server := phpbuildtest.NewServer(t, refusingBuild(t, "8.5.13"))
	url, _ := installerServer(t)

	opts := w.options(url)
	opts.Sources = phpbuild.Sources{Downloads: server.URL}

	return h, New(h, opts)
}

// installerOffer returns the offer that installs the runtime with s, and
// notes in offered the php.exe of each offer.
func installerOffer(s *Service, offered *[]string) runtimeOffer {
	return func(ctx context.Context, vc vcRuntimeResult) (vcRuntimeResult, error) {
		*offered = append(*offered, vc.phpExe)

		return s.installVCRuntime(ctx, vc, func(string, string) error { return nil })
	}
}

func TestStageServed_ChecksTheStagedPHPBeforeAnythingStartsIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		installed platform.LinkerVersion
		exitCode  int

		// offers is the number of offers that the runtime makes necessary.
		offers  int
		enough  bool
		outcome vcOutcome
	}{
		{name: "runtime_serves_the_build", installed: platform.LinkerVersion{Major: 14, Minor: 44}, enough: true},
		{name: "offer_installs_the_runtime", installed: platform.LinkerVersion{Major: 14, Minor: 38}, offers: 1, enough: true, outcome: vcInstalled},
		{name: "offer_comes_to_nothing", installed: platform.LinkerVersion{Major: 14, Minor: 38}, exitCode: 1, offers: 1, outcome: vcFailed},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			w := &fakeWindows{installed: tc.installed, exitCode: tc.exitCode}
			h, s := stagingMachine(t, w)

			var offered []string

			dir, vc, err := stageOf85(t, s, installerOffer(s, &offered))
			if err != nil {
				t.Fatalf("stageServed error = %v", err)
			}

			// The staging folder stays for the caller, whatever the offer
			// came to.
			staged := filepath.Join(h.VersionsDir(), ".tmp-8.5")
			if vc.Enough != tc.enough || vc.Outcome != tc.outcome || dir != staged {
				t.Errorf("stageServed = %q, %+v, want %q, enough %t, outcome %q", dir, vc, staged, tc.enough, tc.outcome)
			}

			// Every check reads the staged php.exe, never the folder of the
			// version, and one more follows an installer.
			php := []string{filepath.Join(staged, "php.exe")}
			want := []any{slices.Repeat(php, tc.offers+1), slices.Repeat(php, tc.offers)}

			if diff := cmp.Diff(want, []any{w.checked, offered}, cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("stageServed checked the runtime of, and offered it for (-want +got):\n%s", diff)
			}
		})
	}
}

func TestStageServed_RemovesTheStagingFolderWhenAStepFails(t *testing.T) {
	t.Parallel()

	broken := errors.New("the offer broke")

	tests := []struct {
		name  string
		check error
		offer runtimeOffer
		want  error
	}{
		{name: "check_fails", check: errors.New("php.exe is not a PE file"), offer: nil},
		{name: "offer_fails", offer: func(context.Context, vcRuntimeResult) (vcRuntimeResult, error) {
			return vcRuntimeResult{}, broken
		}, want: broken},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			w := &fakeWindows{installed: platform.LinkerVersion{Major: 14, Minor: 38}, checkErr: tc.check}
			h, s := stagingMachine(t, w)

			offer := tc.offer
			if offer == nil {
				offer = noOffer(t)
			}

			_, _, err := stageOf85(t, s, offer)

			want := tc.want
			if want == nil {
				want = tc.check
			}

			if !errors.Is(err, want) {
				t.Errorf("stageServed error = %v, want %v", err, want)
			}

			assertNothingLeft(t, h)
		})
	}
}

func TestUpdateRuntime_AsksOnceAndKeepsTheAnswer(t *testing.T) {
	t.Parallel()

	var asked []string

	runtimes := &updateRuntime{offer: func(_ context.Context, vc vcRuntimeResult) (vcRuntimeResult, error) {
		asked = append(asked, vc.minor)
		vc.Outcome = vcRefused

		return vc, nil
	}}

	first, err := runtimes.offerOnce(t.Context(), vcRuntimeResult{minor: "8.4", Needed: "14.50"})
	if err != nil || first.Outcome != vcRefused {
		t.Fatalf("offerOnce(8.4) = %+v, %v, want the answer of the offer", first, err)
	}

	second, err := runtimes.offerOnce(t.Context(), vcRuntimeResult{minor: "8.5", Needed: "14.50"})
	if err != nil || second.Outcome != vcNothing || second.minor != "8.5" || second.Enough {
		t.Errorf("offerOnce(8.5) after a no = %+v, %v, want its own check, not enough, and no second offer", second, err)
	}

	if diff := cmp.Diff([]string{"8.4"}, asked); diff != "" {
		t.Errorf("the offer was made for (-want +got):\n%s", diff)
	}

	if got := runtimes.result(); got.minor != "8.4" || got.Outcome != vcRefused {
		t.Errorf("result() after an offer = %+v, want the answer of the offer", got)
	}
}

func TestUpdateRuntime_OfferFailureStopsAndIsNotRemembered(t *testing.T) {
	t.Parallel()

	broken := errors.New("stderr is closed")
	runtimes := &updateRuntime{offer: func(context.Context, vcRuntimeResult) (vcRuntimeResult, error) {
		return vcRuntimeResult{}, broken
	}}

	if got, err := runtimes.offerOnce(t.Context(), vcRuntimeResult{minor: "8.4"}); !errors.Is(err, broken) {
		t.Errorf("offerOnce error = %+v, %v, want %v", got, err, broken)
	}

	if runtimes.asked {
		t.Error("an offer that failed counts as made, want it to stay open")
	}
}

func TestUpdateRuntime_ResultIsTheCheckThatTheRuntimeServesWorst(t *testing.T) {
	t.Parallel()

	v := func(major, minor int) platform.LinkerVersion {
		return platform.LinkerVersion{Major: major, Minor: minor}
	}

	check := func(minor string, enough bool, needed platform.LinkerVersion) vcRuntimeResult {
		return vcRuntimeResult{minor: minor, Enough: enough, needed: needed}
	}

	tests := []struct {
		name   string
		checks []vcRuntimeResult
		want   string
	}{
		{name: "both_served", checks: []vcRuntimeResult{check("8.4", true, v(14, 30)), check("8.5", true, v(14, 40))}, want: "8.5"},
		{name: "both_served_in_the_other_order", checks: []vcRuntimeResult{check("8.5", true, v(14, 40)), check("8.4", true, v(14, 30))}, want: "8.5"},
		{name: "one_not_served", checks: []vcRuntimeResult{check("8.4", true, v(14, 40)), check("8.5", false, v(14, 50))}, want: "8.5"},
		{name: "not_served_before_a_newer_need", checks: []vcRuntimeResult{check("8.5", true, v(15, 0)), check("8.4", false, v(14, 40))}, want: "8.4"},
		{name: "none_served_newer_major", checks: []vcRuntimeResult{check("8.5", false, v(14, 50)), check("8.4", false, v(15, 0))}, want: "8.4"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			runtimes := &updateRuntime{}
			for _, vc := range tc.checks {
				runtimes.note(vc)
			}

			if got := runtimes.result(); got.minor != tc.want {
				t.Errorf("result() after %+v = %+v, want the check of %s", tc.checks, got, tc.want)
			}
		})
	}
}

func TestUpdateRuntime_ResultServesEveryVersionWhenNothingWasStaged(t *testing.T) {
	t.Parallel()

	want := vcRuntimeResult{Enough: true}
	if got := (&updateRuntime{}).result(); got != want {
		t.Errorf("result() with no version staged = %+v, want %+v", got, want)
	}
}
