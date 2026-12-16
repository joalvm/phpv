package versions

import (
	"fmt"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
)

// phpv finds the php of the PATH by the extensions of PATHEXT, which only
// Windows has.

func TestCommands_UseAsJSONKeepsTheWarningInTheResult(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	other := phpFolder(t)

	cases := []struct {
		path string
		want map[string]any
	}{
		{path: "", want: map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "php_not_in_path", "other_php": ""}},
		{path: other, want: map[string]any{"minor": "8.5", "patch": "8.5.13", "path_warning": "other_php_first", "other_php": other}},
	}

	for _, tc := range cases {
		service := serviceOf(h, Options{ProductVersion: readPatch, Getenv: pathOf(tc.path)})

		got := runCommand(t, i18n.English, service, "use", "8.5", "--json")
		if diff := cmp.Diff(tc.want, decodeJSON(t, got)); diff != "" || got.stderr != "" || got.code != 0 {
			t.Errorf("phpv use 8.5 --json with PATH %q = exit %d, stderr %q, (-want +got):\n%s", tc.path, got.code, got.stderr, diff)
		}
	}
}

// useScene returns the setup of a golden test of phpv use 8.5, over a phpv
// folder where 8.4 is active, and where the PATH is what path builds from
// the folder of current and of another PHP.
func useScene(path func(h home.Home, other string) string) func(t *testing.T) scene {
	return func(t *testing.T) scene {
		t.Helper()

		h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
		activate(t, h, "8.4")
		other := phpFolder(t)

		return scene{
			service: serviceOf(h, Options{ProductVersion: readPatch, Getenv: pathOf(path(h, other))}),
			names:   map[string]string{other: "<another php>"},
		}
	}
}

func TestCommands_UseSaysWhichPHPIsActiveAndWhatThatReaches(t *testing.T) {
	t.Parallel()

	assertLooks(t, useScene(func(h home.Home, other string) string {
		return h.CurrentPath() + string(os.PathListSeparator) + other
	}), "use", "8.5")
}

func TestCommands_UseWarnsWhenNoPHPIsInThePathAndSaysWhatToDo(t *testing.T) {
	t.Parallel()

	assertLooks(t, useScene(func(home.Home, string) string { return "" }), "use", "8.5")
}

func TestCommands_UseWarnsWhenAnotherPHPComesFirstAndSaysWhatToDo(t *testing.T) {
	t.Parallel()

	assertLooks(t, useScene(func(h home.Home, other string) string {
		return other + string(os.PathListSeparator) + h.CurrentPath()
	}), "use", "8.5")
}

func noVersionResource(path string) (string, error) {
	return "", fmt.Errorf("read the product version of %s: no version resource", path)
}

func TestCommands_UseOfAVersionWithoutAPatchNamesItsMinorVersion(t *testing.T) {
	t.Parallel()

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		h := newFolder(t, map[string]string{"8.5": "8.5.13"})

		return scene{service: serviceOf(h, Options{ProductVersion: noVersionResource, Getenv: pathOf(h.CurrentPath())})}
	}, "use", "8.5")
}

func TestCommands_UseOfAVersionWithoutAPatchHasNoPatchInItsDocument(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	service := serviceOf(h, Options{ProductVersion: noVersionResource, Getenv: pathOf(h.CurrentPath())})

	want := map[string]any{"minor": "8.5", "patch": "", "path_warning": "", "other_php": ""}
	if diff := cmp.Diff(want, decodeJSON(t, runCommand(t, i18n.English, service, "use", "8.5", "--json"))); diff != "" {
		t.Errorf("phpv use 8.5 --json of a php.exe without a version resource (-want +got):\n%s", diff)
	}
}
