package versions

import (
	"errors"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// unpackedSize returns the bytes that the files of build hold, which is
// what its zip unpacks to.
func unpackedSize(build phpbuildtest.Build) int64 {
	var total int64

	for _, content := range build.Files {
		total += int64(len(content))
	}

	return total
}

func TestInstall_RefusesABuildThatUnpacksPastTheBoundAndLeavesNothing(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	opts := installOptions(phpbuildtest.NewServer(t, build))
	opts.MaxBuildSize = unpackedSize(build) - 1

	_, err := New(h, opts).install(t.Context(), "8.5", func(string, string) error { return nil }, noOffer(t))

	if tooLarge, ok := errors.AsType[*buildTooLargeError](err); !ok || tooLarge.bound != opts.MaxBuildSize {
		t.Fatalf("install(8.5) of a build one byte over the bound %d error = %v, want a *buildTooLargeError of that bound", opts.MaxBuildSize, err)
	}

	assertNotInstalled(t, h, "8.5")
	assertNothingLeft(t, h)
}

func TestInstall_InstallsABuildThatUnpacksToExactlyTheBound(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	opts := installOptions(phpbuildtest.NewServer(t, build))
	opts.MaxBuildSize = unpackedSize(build)

	installOK(t, New(h, opts), "8.5")

	assertPatch(t, h, "8.5", "8.5.13")
	assertNothingLeft(t, h)
}

func TestCommands_InstallNamesTheZipAndTheBoundOfABuildThatIsTooLarge(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)
	build := fakeBuild(t, "8.5.13", "", commonDLLs())
	opts := installOptions(phpbuildtest.NewServer(t, build))
	opts.MaxBuildSize = 1 << 10

	tests := []struct {
		lang i18n.Lang
		want string
	}{
		{
			lang: i18n.English,
			want: consoletest.ErrorBlock("The zip "+build.File()+" unpacks to more than 1024 bytes", "No real PHP build is that large. Report it as an issue of phpv on GitHub"),
		},
		{
			lang: "es",
			want: consoletest.ErrorBlock("El zip "+build.File()+" se descomprime en más de 1024 bytes", "Ninguna compilación real de PHP es tan grande. "+"Reporta el problema como un issue de phpv en GitHub"),
		},
	}

	for _, tc := range tests {
		got := runCommand(t, tc.lang, serviceOf(h, opts), "install", "8.5")
		if got.code != 1 || !strings.HasSuffix(got.stderr, tc.want) {
			t.Errorf("phpv install 8.5 with a bound of 1 KiB in %s = exit %d, stderr %q, want exit 1 and it ending in %q", tc.lang, got.code, got.stderr, tc.want)
		}
	}

	assertNothingLeft(t, h)
}
