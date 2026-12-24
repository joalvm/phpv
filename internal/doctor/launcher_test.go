package doctor

import (
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// putLauncher writes the launcher in the bin folder of the fixture, and its
// version file when version is not empty.
func (f fixture) putLauncher(t *testing.T, version string) {
	t.Helper()

	writeFiles(t, f.home.BinDir(), "composer.exe")

	if version == "" {
		return
	}

	if err := os.WriteFile(f.home.LauncherVersionPath(), []byte(version), 0o600); err != nil {
		t.Fatal(err)
	}
}

// putComposer writes composer.phar in the folder of Composer of the fixture,
// which is what makes Composer installed: only then is the launcher checked.
func (f fixture) putComposer(t *testing.T) {
	t.Helper()

	writeFiles(t, f.home.ComposerDir(), "composer.phar")
}

func TestLauncher_IsOkWhenTheCopyIsTheOneOfThisPhpv(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.putComposer(t)
	f.putLauncher(t, phpvVersion)

	want := Result{ID: "launcher", Status: StatusOK, Message: Text{Key: "doctor.launcher_ok", Args: []any{phpvVersion}}}
	if diff := cmp.Diff(want, f.service().launcher(), ignoringTheScreen()); diff != "" {
		t.Errorf("launcher over a current copy (-want +got):\n%s", diff)
	}
}

func TestLauncher_NamesAMissingLauncher(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.putComposer(t)

	path := f.home.LauncherPath()

	want := Result{
		ID: "launcher", Status: StatusProblem,
		Message: Text{Key: "doctor.launcher_missing", Args: []any{path}},
		Hint:    Text{Key: "doctor.launcher_hint"},
		Items:   []string{path},
	}
	if diff := cmp.Diff(want, f.service().launcher(), ignoringTheScreen()); diff != "" {
		t.Errorf("launcher without composer.exe (-want +got):\n%s", diff)
	}
}

func TestLauncher_NamesAStaleLauncher(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		held string
	}{
		{name: "an_older_phpv", held: "v0.1.0"},
		{name: "a_newer_phpv", held: "v0.3.0"},
		{name: "no_version_file", held: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			f.putComposer(t)
			f.putLauncher(t, tc.held)

			want := Result{
				ID: "launcher", Status: StatusProblem,
				Message: Text{Key: "doctor.launcher_stale", Args: []any{f.home.LauncherVersionPath(), tc.held, phpvVersion}},
				Hint:    Text{Key: "doctor.launcher_hint"},
				Items:   []string{f.home.LauncherPath()},
			}
			if diff := cmp.Diff(want, f.service().launcher(), ignoringTheScreen()); diff != "" {
				t.Errorf("launcher over a copy of %q (-want +got):\n%s", tc.held, diff)
			}
		})
	}
}

func TestLauncher_IsSkippedForAPhpvThatIsNoRelease(t *testing.T) {
	t.Parallel()

	versions := []string{"(devel)", "v0.2.1-0.20261211093000-3f2a9c1d4e5b", "v0.2.0-rc.1", ""}

	for _, version := range versions {
		t.Run("version_"+version, func(t *testing.T) {
			t.Parallel()

			// Neither a missing copy nor a stale one is a problem of a build
			// that has no release to compare.
			for _, held := range []string{"", "v0.1.0"} {
				f := newFixture(t)
				f.options.Version = version

				if held != "" {
					f.putLauncher(t, held)
				}

				want := Result{ID: "launcher", Status: StatusSkipped, Message: Text{Key: "doctor.not_a_release", Args: []any{version}}}
				if diff := cmp.Diff(want, f.service().launcher(), ignoringTheScreen()); diff != "" {
					t.Errorf("launcher of phpv %q over a copy of %q (-want +got):\n%s", version, held, diff)
				}
			}
		})
	}
}

func TestLauncher_IsSkippedWithoutComposerWhateverTheCopyIs(t *testing.T) {
	t.Parallel()

	// Without composer.phar there is no Composer to start, so a missing
	// launcher is no problem, and a copy that a removal left, or that
	// someone put there, is no one's to judge.
	for _, held := range []string{"", "v0.1.0", phpvVersion} {
		t.Run("held_"+held, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)

			if held != "" {
				f.putLauncher(t, held)
			}

			want := Result{ID: "launcher", Status: StatusSkipped, Message: Text{Key: "doctor.no_composer"}}
			if diff := cmp.Diff(want, f.service().launcher(), ignoringTheScreen()); diff != "" {
				t.Errorf("launcher without composer.phar over a copy of %q (-want +got):\n%s", held, diff)
			}
		})
	}
}

func TestLauncher_ComposerIsOnlyAskedAboutWhenTheVersionIsARelease(t *testing.T) {
	t.Parallel()

	// A build that is no release says so first, whether Composer is there
	// or not.
	for _, composer := range []bool{false, true} {
		f := newFixture(t)
		f.options.Version = "(devel)"

		if composer {
			f.putComposer(t)
		}

		want := Result{ID: "launcher", Status: StatusSkipped, Message: Text{Key: "doctor.not_a_release", Args: []any{"(devel)"}}}
		if diff := cmp.Diff(want, f.service().launcher(), ignoringTheScreen()); diff != "" {
			t.Errorf("launcher of a build that is no release, with composer.phar = %v (-want +got):\n%s", composer, diff)
		}
	}
}

func TestLauncher_ACopyThatCannotBeReadIsAProblemAndTheNextCheckStillRuns(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.putComposer(t)
	f.putLauncher(t, "")

	// A folder where the version file belongs: reading it fails for another
	// reason than a missing file.
	if err := os.Mkdir(f.home.LauncherVersionPath(), 0o750); err != nil {
		t.Fatal(err)
	}

	// The fake PHP is a program: Run starts the php.exe of the active
	// version, and never a text file (pathCheck says why).
	f.activateFake(t, "8.5")

	got := f.service().Run(t.Context())

	check := result(t, got, "launcher")
	if check.Status != StatusProblem || check.Err == nil {
		t.Errorf("launcher over an unreadable version file = %+v, want a problem with its error", check)
	}

	if next := result(t, got, "vc_runtime"); next.Status != StatusOK {
		t.Errorf("vc_runtime after a launcher that failed = %+v, want it to run and be ok", next)
	}
}

func TestLauncher_IsSkippedWithOnlyTheCredentialsOfComposer(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFiles(t, f.home.ComposerDir(), "auth.json")

	want := Result{ID: "launcher", Status: StatusSkipped, Message: Text{Key: "doctor.no_composer"}}
	if diff := cmp.Diff(want, f.service().launcher(), ignoringTheScreen()); diff != "" {
		t.Errorf("launcher with only auth.json (-want +got):\n%s", diff)
	}
}
