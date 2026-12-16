package doctor

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/versions"
)

// runtimeURL is the installer that the fixture gives as its link.
const runtimeURL = "https://example.test/vc_redist.x64.exe"

// runtimes is a fake Windows: the VC++ runtime it has installed, the runtime
// that the php.exe of each minor version needs, and the php.exe that it was
// asked about, in order.
type runtimes struct {
	installed platform.LinkerVersion
	needs     map[string]platform.LinkerVersion
	failing   string
	asked     []string
}

// check stands in for platform.CheckSystemVCRuntime.
func (r *runtimes) check(phpExe string) (platform.VCRuntime, error) {
	r.asked = append(r.asked, phpExe)

	minor := filepath.Base(filepath.Dir(phpExe))
	if minor == r.failing {
		return platform.VCRuntime{}, errors.New("read the linker version of " + phpExe)
	}

	needed := r.needs[minor]

	return platform.VCRuntime{
		Needed:    needed,
		Installed: r.installed,
		Enough:    r.installed.Major == needed.Major && r.installed.Minor >= needed.Minor,
	}, nil
}

// withRuntimes returns the fixture whose Windows is r, with every minor of
// installed an installed version.
func (f fixture) withRuntimes(t *testing.T, r *runtimes, installed ...string) fixture {
	t.Helper()

	f.options.CheckVCRuntime = r.check
	f.options.VCRuntimeURL = runtimeURL

	for _, minor := range installed {
		dir, err := f.home.VersionPath(minor)
		if err != nil {
			t.Fatal(err)
		}

		writeFiles(t, dir, "php.exe")
	}

	return f
}

func linker(major, minor int) platform.LinkerVersion {
	return platform.LinkerVersion{Major: major, Minor: minor}
}

func TestVCRuntime_IsOkWhenTheRuntimeServesEveryInstalledVersion(t *testing.T) {
	t.Parallel()

	r := &runtimes{
		installed: linker(14, 44),
		needs:     map[string]platform.LinkerVersion{"8.4": linker(14, 40), "8.5": linker(14, 40), "8.10": linker(14, 40)},
	}
	f := newFixture(t).withRuntimes(t, r, "8.10", "8.4", "8.5")

	want := Result{ID: "vc_runtime", Status: StatusOK, Message: Text{Key: "doctor.vc_runtime_ok", Args: []any{"14.44"}}}
	if diff := cmp.Diff(want, f.service().vcRuntime(), ignoringTheScreen()); diff != "" {
		t.Errorf("vc_runtime over a runtime that serves every version (-want +got):\n%s", diff)
	}

	// Every version is asked, as numbers sort them, through its own php.exe.
	var wantAsked []string
	for _, minor := range []string{"8.4", "8.5", "8.10"} {
		wantAsked = append(wantAsked, filepath.Join(f.home.VersionsDir(), minor, "php.exe"))
	}

	if diff := cmp.Diff(wantAsked, r.asked); diff != "" {
		t.Errorf("the php.exe that vc_runtime asked about (-want +got):\n%s", diff)
	}
}

func TestVCRuntime_NamesTheVersionsThatNeedANewerRuntime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		installed platform.LinkerVersion
		needs     map[string]platform.LinkerVersion
		want      Result
	}{
		{
			name:      "one_version",
			installed: linker(14, 44),
			needs:     map[string]platform.LinkerVersion{"8.4": linker(14, 40), "8.5": linker(14, 50)},
			want: Result{
				ID: "vc_runtime", Status: StatusProblem,
				Message: Text{Key: "doctor.vc_runtime_old", Args: []any{"14.44", "14.50", "8.5"}},
				Hint:    Text{Key: "doctor.vc_runtime_hint", Args: []any{runtimeURL}},
				Items:   []string{"8.5"},
			},
		},
		{
			// The runtime that the message names is the newest of those that
			// the versions need.
			name:      "two_versions_that_need_different_runtimes",
			installed: linker(14, 30),
			needs:     map[string]platform.LinkerVersion{"8.4": linker(14, 40), "8.5": linker(14, 50)},
			want: Result{
				ID: "vc_runtime", Status: StatusProblem,
				Message: Text{Key: "doctor.vc_runtime_old", Args: []any{"14.30", "14.50", "8.4, 8.5"}},
				Hint:    Text{Key: "doctor.vc_runtime_hint", Args: []any{runtimeURL}},
				Items:   []string{"8.4", "8.5"},
			},
		},
		{
			name:      "a_runtime_of_another_major_version",
			installed: linker(13, 90),
			needs:     map[string]platform.LinkerVersion{"8.4": linker(14, 40), "8.5": linker(14, 40)},
			want: Result{
				ID: "vc_runtime", Status: StatusProblem,
				Message: Text{Key: "doctor.vc_runtime_old", Args: []any{"13.90", "14.40", "8.4, 8.5"}},
				Hint:    Text{Key: "doctor.vc_runtime_hint", Args: []any{runtimeURL}},
				Items:   []string{"8.4", "8.5"},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := &runtimes{installed: tc.installed, needs: tc.needs}
			f := newFixture(t).withRuntimes(t, r, "8.5", "8.4")

			if diff := cmp.Diff(tc.want, f.service().vcRuntime(), ignoringTheScreen()); diff != "" {
				t.Errorf("vc_runtime (-want +got):\n%s", diff)
			}
		})
	}
}

func TestVCRuntime_NamesTheVersionsWhenNoRuntimeIsInstalled(t *testing.T) {
	t.Parallel()

	r := &runtimes{needs: map[string]platform.LinkerVersion{"8.4": linker(14, 40), "8.5": linker(14, 40)}}
	f := newFixture(t).withRuntimes(t, r, "8.4", "8.5")

	want := Result{
		ID: "vc_runtime", Status: StatusProblem,
		Message: Text{Key: "doctor.vc_runtime_missing", Args: []any{"14.40", "8.4, 8.5"}},
		Hint:    Text{Key: "doctor.vc_runtime_hint", Args: []any{runtimeURL}},
		Items:   []string{"8.4", "8.5"},
	}
	if diff := cmp.Diff(want, f.service().vcRuntime(), ignoringTheScreen()); diff != "" {
		t.Errorf("vc_runtime without a runtime (-want +got):\n%s", diff)
	}
}

func TestVCRuntime_GivesTheLinkOfMicrosoftWhenNoneIsGiven(t *testing.T) {
	t.Parallel()

	r := &runtimes{needs: map[string]platform.LinkerVersion{"8.5": linker(14, 40)}}
	f := newFixture(t).withRuntimes(t, r, "8.5")
	f.options.VCRuntimeURL = ""

	got := f.service().vcRuntime()

	want := Text{Key: "doctor.vc_runtime_hint", Args: []any{versions.VCRedistURL}}
	if diff := cmp.Diff(want, got.Hint); diff != "" {
		t.Errorf("the hint of vc_runtime with no link given (-want +got):\n%s", diff)
	}
}

func TestVCRuntime_IsSkippedWithoutAnInstalledVersion(t *testing.T) {
	t.Parallel()

	r := &runtimes{}
	f := newFixture(t).withRuntimes(t, r)

	want := Result{ID: "vc_runtime", Status: StatusSkipped, Message: Text{Key: "doctor.no_versions"}}
	if diff := cmp.Diff(want, f.service().vcRuntime(), ignoringTheScreen()); diff != "" {
		t.Errorf("vc_runtime with no version (-want +got):\n%s", diff)
	}

	if len(r.asked) != 0 {
		t.Errorf("vc_runtime with no version asked about %v, want nothing", r.asked)
	}
}

func TestVCRuntime_ACheckThatFailsIsAProblemWithItsError(t *testing.T) {
	t.Parallel()

	r := &runtimes{
		installed: linker(14, 44),
		needs:     map[string]platform.LinkerVersion{"8.4": linker(14, 40), "8.5": linker(14, 40)},
		failing:   "8.5",
	}
	f := newFixture(t).withRuntimes(t, r, "8.4", "8.5")

	got := f.service().vcRuntime()
	if got.Status != StatusProblem || got.Err == nil || got.Message.Key != "" || got.Hint.Key != "" {
		t.Errorf("vc_runtime over a php.exe that cannot be read = %+v, want a problem with its error alone", got)
	}
}

func TestVCRuntime_AVersionFolderThatHoldsNoPHPIsAProblemWithItsError(t *testing.T) {
	t.Parallel()

	// An installed version is a folder named as one: with no php.exe in it,
	// the real check cannot read the runtime that it needs.
	f := newFixture(t)
	f.options.CheckVCRuntime = func(phpExe string) (platform.VCRuntime, error) {
		return platform.CheckVCRuntime(phpExe, f.home.Root())
	}

	dir, err := f.home.VersionPath("8.5")
	if err != nil {
		t.Fatal(err)
	}

	writeFiles(t, dir, "readme.txt")

	got := f.service().vcRuntime()
	if got.Status != StatusProblem || got.Err == nil {
		t.Errorf("vc_runtime over a version with no php.exe = %+v, want a problem with its error", got)
	}
}
