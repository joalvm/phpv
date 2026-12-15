package selfupdate

import (
	"runtime"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

func TestRun_APhpvExeThatIsNoProgramOfThisMachineLeavesTheFolderAsItWas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		phpvExe string
	}{
		{name: "a_text_file", phpvExe: "the new phpv"},
		{name: "a_file_that_starts_like_a_program", phpvExe: "MZ"},
		{name: "a_program_of_another_architecture", phpvExe: selfupdatetest.PhpvExe(t, otherArch(), "the new phpv")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			release := selfupdatetest.Release{
				Version: "v0.1.1",
				Zips:    map[string][]byte{runtime.GOARCH: selfupdatetest.PhpvZip(t, tc.phpvExe)},
			}
			u := withRelease(t, "v0.1.0", release).withLauncher(t, "v0.1.0")

			got, err := u.run(t)

			if build, ok := asNoReleaseBuild(err); !ok || build.arch != runtime.GOARCH {
				t.Errorf("Run() = %+v, %v, want a *noReleaseBuildError for %s", got, err, runtime.GOARCH)
			}

			if got.Updated {
				t.Errorf("Run() = %+v, want no update", got)
			}

			if diff := cmp.Diff([]string{release.ZipPath(runtime.GOARCH)}, u.zipRequests()); diff != "" {
				t.Errorf("zips the run asked for (-want +got):\n%s", diff)
			}

			u.assertUntouched(t)
			assertContent(t, u.home.LauncherPath(), "the old launcher")
			assertContent(t, u.home.LauncherVersionPath(), "v0.1.0")
		})
	}
}
