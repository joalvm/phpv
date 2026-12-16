package versions

import (
	"fmt"
	"os"
	"testing"

	"github.com/joalvm/phpv/internal/home"
)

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
			service: serviceOf(h, Options{ProductVersion: readPatch, SearchPath: path(h, other)}),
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

func TestCommands_UseOfAVersionWithoutAPatchNamesItsMinorVersion(t *testing.T) {
	t.Parallel()

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		h := newFolder(t, map[string]string{"8.5": "8.5.13"})
		noVersionResource := func(path string) (string, error) {
			return "", fmt.Errorf("read the product version of %s: no version resource", path)
		}

		return scene{service: serviceOf(h, Options{ProductVersion: noVersionResource, SearchPath: h.CurrentPath()})}
	}, "use", "8.5")
}
